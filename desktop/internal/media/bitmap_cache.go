// Package media 提供 Missu 桌面端 GPU 位图加载缓存、单飞去重、有界内存/磁盘 LRU、
// 离屏像素释放（ReleasePixelsWith）以及超长条漫垂直分片加载与预取管线。
package media

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	defaultMaxWorkers       = 6
	defaultMaxEntries       = 128
	defaultMaxMemoryBytes   = 128 << 20 // 128 MiB 估算 RGBA 像素上限
	defaultMaxDiskBytes     = 256 << 20 // 256 MiB 磁盘编码缓存上限
	defaultMaxRawCacheBytes = 32 << 20  // 32 MiB 无磁盘目录时的内存编码字节兜底上限
	defaultMaxImageBytes    = 64 << 20  // 64 MiB 单图读取安全上限
	defaultHTTPTimeout      = 30 * time.Second
)

// ErrEmptyURL 表示传入的图片代理地址为空。
var ErrEmptyURL = errors.New("media: empty proxy image URL")

// LoaderOptions 配置图片位图加载器与 LRU 缓存策略。
type LoaderOptions struct {
	HTTPClient       *http.Client
	MaxWorkers       int
	MaxEntries       int
	MaxMemoryBytes   int64
	MaxDiskBytes     int64
	MaxRawCacheBytes int64
	// CacheDir 为可选本地磁盘缓存目录；设置后原始编码字节落盘，
	// 离屏页调用 ReleasePixelsWith 后可在无网络条件下直接由本地重新解码恢复。
	CacheDir string
	// Dispatch 为可选回调派发器（例如派发至 UI 主线程）；nil 时在工作协程直接调用 onReady。
	Dispatch func(func())
}

// CacheStats 报告位图加载器的实时内存、磁盘与命中指标。
type CacheStats struct {
	Entries          int
	ActivePixelBytes int64
	ReleasedEntries  int
	RawCacheBytes    int64
	DiskBytes        int64
	Inflight         int
	Hits             int64
	Misses           int64
	Evictions        int64
}

type cacheKey struct {
	url     string
	maxSide int
}

type cacheEntry struct {
	key            cacheKey
	bmp            *ui.Bitmap
	width          int
	height         int
	pixelBytes     int64
	pixelsReleased bool
	diskKey        string
	elem           *list.Element
}

type rawMemEntry struct {
	key  string
	data []byte
	elem *list.Element
}

type diskEntry struct {
	name string
	size int64
	elem *list.Element
}

type waiter struct {
	ctx     context.Context
	onReady func(*ui.Bitmap, error)
}

type inflightJob struct {
	key     cacheKey
	cancel  context.CancelFunc
	waiters []*waiter
	done    chan struct{}
	bmp     *ui.Bitmap
	err     error
}

// Loader 是线程安全的有界 LRU *ui.Bitmap 加载与缓存管理器。
// 支持同 URL 单飞去重、固定并发工作池（默认 6）、磁盘/内存编码字节持久化，
// 以及针对超长漫画阅读的显式 ReleasePixelsWith 离屏像素释放与按需无网恢复。
type Loader struct {
	client           *http.Client
	maxWorkers       int
	maxEntries       int
	maxMemoryBytes   int64
	maxDiskBytes     int64
	maxRawCacheBytes int64
	cacheDir         string
	dispatch         func(func())

	sem chan struct{}

	mu               sync.Mutex
	entries          map[cacheKey]*cacheEntry
	lru              *list.List
	activePixelBytes int64
	releasedEntries  int
	inflight         map[cacheKey]*inflightJob

	rawEntries map[string]*rawMemEntry
	rawLRU     *list.List
	rawBytes   int64

	diskEntries map[string]*diskEntry
	diskLRU     *list.List
	diskBytes   int64

	hits      int64
	misses    int64
	evictions int64

	baseCtx    context.Context
	baseCancel context.CancelFunc
}

// NewLoader 创建位图加载器；未指定的配置项自动填充安全默认值。
func NewLoader(opts LoaderOptions) *Loader {
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	maxWorkers := opts.MaxWorkers
	if maxWorkers <= 0 {
		maxWorkers = defaultMaxWorkers
	}
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	maxMem := opts.MaxMemoryBytes
	if maxMem <= 0 {
		maxMem = defaultMaxMemoryBytes
	}
	maxDisk := opts.MaxDiskBytes
	if maxDisk <= 0 {
		maxDisk = defaultMaxDiskBytes
	}
	maxRaw := opts.MaxRawCacheBytes
	if maxRaw <= 0 {
		maxRaw = defaultMaxRawCacheBytes
	}
	cacheDir := strings.TrimSpace(opts.CacheDir)
	if cacheDir != "" {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			cacheDir = ""
		}
	}

	baseCtx, baseCancel := context.WithCancel(context.Background())
	l := &Loader{
		client:           client,
		maxWorkers:       maxWorkers,
		maxEntries:       maxEntries,
		maxMemoryBytes:   maxMem,
		maxDiskBytes:     maxDisk,
		maxRawCacheBytes: maxRaw,
		cacheDir:         cacheDir,
		dispatch:         opts.Dispatch,
		sem:              make(chan struct{}, maxWorkers),
		entries:          make(map[cacheKey]*cacheEntry),
		lru:              list.New(),
		inflight:         make(map[cacheKey]*inflightJob),
		rawEntries:       make(map[string]*rawMemEntry),
		rawLRU:           list.New(),
		diskEntries:      make(map[string]*diskEntry),
		diskLRU:          list.New(),
		baseCtx:          baseCtx,
		baseCancel:       baseCancel,
	}
	if cacheDir != "" {
		l.scanDiskCacheLocked()
	}
	return l
}

// Close 取消所有正在进行的加载任务。
func (l *Loader) Close() {
	l.baseCancel()
}

// Lookup 仅查询内存缓存，命中时刷新 LRU 并返回 *ui.Bitmap，不触发网络请求。
func (l *Loader) Lookup(proxyURL string, maxSide int) (*ui.Bitmap, bool) {
	urlStr := strings.TrimSpace(proxyURL)
	if urlStr == "" {
		return nil, false
	}
	if maxSide < 0 {
		maxSide = 0
	}
	key := cacheKey{url: urlStr, maxSide: maxSide}

	l.mu.Lock()
	defer l.mu.Unlock()
	if entry, ok := l.entries[key]; ok {
		l.lru.MoveToFront(entry.elem)
		l.hits++
		return entry.bmp, true
	}
	return nil, false
}

// FetchBitmap 异步获取指定代理地址的 GPU 位图：
//   - 命中缓存时立即返回非 nil *ui.Bitmap（不触发 onReady，避免在视图构建期写信号）；
//   - 未命中时返回 nil，在后台工作池执行单飞去重拉取与解码，完成后调用 onReady。
func (l *Loader) FetchBitmap(
	ctx context.Context,
	proxyURL string,
	maxSide int,
	onReady func(*ui.Bitmap, error),
) *ui.Bitmap {
	urlStr := strings.TrimSpace(proxyURL)
	if urlStr == "" {
		if onReady != nil {
			l.invokeCallback(ctx, onReady, nil, ErrEmptyURL)
		}
		return nil
	}
	if maxSide < 0 {
		maxSide = 0
	}
	if ctx == nil {
		ctx = context.Background()
	}

	key := cacheKey{url: urlStr, maxSide: maxSide}

	l.mu.Lock()
	if entry, ok := l.entries[key]; ok {
		l.lru.MoveToFront(entry.elem)
		l.hits++
		bmp := entry.bmp
		l.mu.Unlock()
		return bmp
	}
	l.misses++

	w := &waiter{ctx: ctx, onReady: onReady}
	if job, exists := l.inflight[key]; exists {
		job.waiters = append(job.waiters, w)
		l.mu.Unlock()
		l.watchWaiterCancel(ctx, job, w)
		return nil
	}

	jobCtx, jobCancel := context.WithCancel(l.baseCtx)
	job := &inflightJob{
		key:     key,
		cancel:  jobCancel,
		waiters: []*waiter{w},
		done:    make(chan struct{}),
	}
	l.inflight[key] = job
	l.mu.Unlock()

	l.watchWaiterCancel(ctx, job, w)
	go l.runJob(jobCtx, job)
	return nil
}

// LoadBitmap 同步等待并返回位图，适合预取器与测试调用。
func (l *Loader) LoadBitmap(ctx context.Context, proxyURL string, maxSide int) (*ui.Bitmap, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	type result struct {
		bmp *ui.Bitmap
		err error
	}
	ch := make(chan result, 1)
	if bmp := l.FetchBitmap(ctx, proxyURL, maxSide, func(b *ui.Bitmap, err error) {
		ch <- result{bmp: b, err: err}
	}); bmp != nil {
		return bmp, nil
	}
	select {
	case res := <-ch:
		return res.bmp, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *Loader) watchWaiterCancel(ctx context.Context, job *inflightJob, w *waiter) {
	if ctx == nil || ctx.Done() == nil {
		return
	}
	go func() {
		select {
		case <-job.done:
			return
		case <-ctx.Done():
		}

		l.mu.Lock()
		// 仅当该任务仍在运行且所有等待者均已取消时，才中止底层 HTTP 请求。
		if current, ok := l.inflight[job.key]; ok && current == job {
			remaining := job.waiters[:0]
			found := false
			for _, candidate := range job.waiters {
				if candidate == w {
					found = true
					continue
				}
				if candidate.ctx == nil || candidate.ctx.Err() == nil {
					remaining = append(remaining, candidate)
				}
			}
			job.waiters = remaining
			if len(job.waiters) == 0 {
				job.cancel()
			}
			l.mu.Unlock()
			if found && w.onReady != nil {
				l.invokeCallback(context.Background(), w.onReady, nil, ctx.Err())
			}
			return
		}
		l.mu.Unlock()
	}()
}

func (l *Loader) runJob(jobCtx context.Context, job *inflightJob) {
	defer job.cancel()

	var bmp *ui.Bitmap
	var err error

	// 获取有界并发工作槽（默认 6 并发）。
	select {
	case l.sem <- struct{}{}:
		defer func() { <-l.sem }()
		bmp, err = l.fetchAndDecode(jobCtx, job.key)
	case <-jobCtx.Done():
		err = jobCtx.Err()
	}

	l.mu.Lock()
	job.bmp = bmp
	job.err = err
	delete(l.inflight, job.key)
	waiters := append([]*waiter(nil), job.waiters...)
	close(job.done)
	l.mu.Unlock()

	for _, w := range waiters {
		if w.onReady == nil {
			continue
		}
		if w.ctx != nil && w.ctx.Err() != nil {
			continue
		}
		l.invokeCallback(w.ctx, w.onReady, bmp, err)
	}
}

func (l *Loader) invokeCallback(ctx context.Context, fn func(*ui.Bitmap, error), bmp *ui.Bitmap, err error) {
	if fn == nil {
		return
	}
	if ctx != nil && ctx.Err() != nil && err == nil {
		return
	}
	if l.dispatch != nil {
		l.dispatch(func() {
			if ctx != nil && ctx.Err() != nil && err == nil {
				return
			}
			fn(bmp, err)
		})
		return
	}
	fn(bmp, err)
}

func (l *Loader) fetchAndDecode(ctx context.Context, key cacheKey) (*ui.Bitmap, error) {
	diskKey := hashURLKey(key.url)

	// 1. 优先尝试从本地编码缓存（磁盘或压缩内存）直接解码，避免重复走 HTTP。
	raw, ok := l.readRawBytes(diskKey)
	if !ok {
		var err error
		raw, err = l.downloadImage(ctx, key.url)
		if err != nil {
			return nil, err
		}
		l.storeRawBytes(diskKey, raw)
	}

	bmp, err := decodeToBitmap(raw, key.maxSide)
	if err != nil {
		// 若旧本地缓存损坏则清掉后直接回源重拉一次。
		if ok {
			l.deleteRawBytes(diskKey)
			raw, dlErr := l.downloadImage(ctx, key.url)
			if dlErr != nil {
				return nil, dlErr
			}
			l.storeRawBytes(diskKey, raw)
			bmp, err = decodeToBitmap(raw, key.maxSide)
		}
		if err != nil {
			return nil, fmt.Errorf("media: decode image %q: %w", key.url, err)
		}
	}

	w, h := bmp.Size()
	pixelBytes := int64(w) * int64(h) * 4
	if pixelBytes < 0 {
		pixelBytes = 0
	}

	l.mu.Lock()
	if existing, found := l.entries[key]; found {
		l.lru.MoveToFront(existing.elem)
		bmp = existing.bmp
	} else {
		entry := &cacheEntry{
			key:        key,
			bmp:        bmp,
			width:      w,
			height:     h,
			pixelBytes: pixelBytes,
			diskKey:    diskKey,
		}
		entry.elem = l.lru.PushFront(entry)
		l.entries[key] = entry
		l.activePixelBytes += pixelBytes
		l.evictOverflowLocked()
	}
	l.mu.Unlock()

	return bmp, nil
}

func decodeToBitmap(raw []byte, maxSide int) (*ui.Bitmap, error) {
	// NOTE: DecodeBitmapScaled 内部不长期持有原始压缩字节，
	// 原始字节统一由 Loader 的磁盘/压缩 LRU 托管，并供 ReleasePixelsWith 恢复使用。
	if maxSide > 0 {
		return ui.DecodeBitmapScaled(raw, maxSide)
	}
	return ui.DecodeBitmapScaled(raw, 0)
}

func (l *Loader) downloadImage(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("media: build request: %w", err)
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("media: unexpected HTTP %d for %s", resp.StatusCode, rawURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > defaultMaxImageBytes {
		return nil, fmt.Errorf("media: image exceeds %d bytes limit", defaultMaxImageBytes)
	}
	if len(data) == 0 {
		return nil, errors.New("media: empty image response body")
	}
	return data, nil
}

// ReleasePixels 显式释放指定缓存位图的 CPU 像素缓冲，并注册本地无网恢复回调。
// 应在 UI 主线程中对已离开可视区的漫画页调用，以便滚动 200+ 页时保持极低常驻内存。
func (l *Loader) ReleasePixels(proxyURL string, maxSide int) bool {
	urlStr := strings.TrimSpace(proxyURL)
	if urlStr == "" {
		return false
	}
	if maxSide < 0 {
		maxSide = 0
	}
	key := cacheKey{url: urlStr, maxSide: maxSide}

	l.mu.Lock()
	entry, ok := l.entries[key]
	if !ok || entry.pixelsReleased {
		l.mu.Unlock()
		return false
	}
	bmp := entry.bmp
	diskKey := entry.diskKey
	entry.pixelsReleased = true
	l.activePixelBytes -= entry.pixelBytes
	if l.activePixelBytes < 0 {
		l.activePixelBytes = 0
	}
	l.releasedEntries++
	l.mu.Unlock()

	bmp.ReleasePixelsWith(l.makeRestoreFunc(diskKey))
	return true
}

// ReleaseOutside 释放所有不在 keepURLs 集合中的缓存位图 CPU 像素，返回本次释放的条目数。
// 适用于漫画阅读器在滚动时仅保留当前页前后窗口的热像素，其余离屏页全部交由 ReleasePixelsWith 托管。
func (l *Loader) ReleaseOutside(keepURLs map[string]struct{}) int {
	type target struct {
		bmp     *ui.Bitmap
		diskKey string
	}
	var targets []target

	l.mu.Lock()
	for _, entry := range l.entries {
		if entry.pixelsReleased {
			continue
		}
		if _, keep := keepURLs[entry.key.url]; keep {
			continue
		}
		entry.pixelsReleased = true
		l.activePixelBytes -= entry.pixelBytes
		if l.activePixelBytes < 0 {
			l.activePixelBytes = 0
		}
		l.releasedEntries++
		targets = append(targets, target{bmp: entry.bmp, diskKey: entry.diskKey})
	}
	l.mu.Unlock()

	for _, t := range targets {
		t.bmp.ReleasePixelsWith(l.makeRestoreFunc(t.diskKey))
	}
	return len(targets)
}

// ReleaseAll 释放所有已缓存位图的 CPU 像素并挂载本地恢复闭包，返回释放数量。
func (l *Loader) ReleaseAll() int {
	return l.ReleaseOutside(nil)
}

// RestoreFunc 为给定的代理地址构造本地解码恢复函数（可供外部手工持有 *ui.Bitmap 时配合 ReleasePixelsWith 使用）。
func (l *Loader) RestoreFunc(proxyURL string) func() (image.Image, error) {
	return l.makeRestoreFunc(hashURLKey(strings.TrimSpace(proxyURL)))
}

func (l *Loader) makeRestoreFunc(diskKey string) func() (image.Image, error) {
	return func() (image.Image, error) {
		raw, ok := l.readRawBytes(diskKey)
		if !ok {
			return nil, fmt.Errorf("media: cached raw bytes evicted for key %s", diskKey)
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("media: restore decode failed: %w", err)
		}
		return img, nil
	}
}

func (l *Loader) evictOverflowLocked() {
	for l.lru.Len() > 0 && (len(l.entries) > l.maxEntries || l.activePixelBytes > l.maxMemoryBytes) {
		oldest := l.lru.Back()
		if oldest == nil {
			break
		}
		entry := oldest.Value.(*cacheEntry)
		l.lru.Remove(oldest)
		delete(l.entries, entry.key)
		if entry.pixelsReleased {
			l.releasedEntries--
			if l.releasedEntries < 0 {
				l.releasedEntries = 0
			}
		} else {
			l.activePixelBytes -= entry.pixelBytes
			if l.activePixelBytes < 0 {
				l.activePixelBytes = 0
			}
		}
		l.evictions++
	}
}

// Clear 清空内存位图 LRU 索引与原始压缩内存缓存（保留磁盘文件以便重启后继续命中，若需清空磁盘请使用 ClearDisk）。
func (l *Loader) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = make(map[cacheKey]*cacheEntry)
	l.lru.Init()
	l.activePixelBytes = 0
	l.releasedEntries = 0
	l.rawEntries = make(map[string]*rawMemEntry)
	l.rawLRU.Init()
	l.rawBytes = 0
}

// ClearDisk 删除本地磁盘缓存目录中的全部缓存文件。
func (l *Loader) ClearDisk() {
	l.mu.Lock()
	dir := l.cacheDir
	names := make([]string, 0, len(l.diskEntries))
	for name := range l.diskEntries {
		names = append(names, name)
	}
	l.diskEntries = make(map[string]*diskEntry)
	l.diskLRU.Init()
	l.diskBytes = 0
	l.mu.Unlock()

	if dir == "" {
		return
	}
	for _, name := range names {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// Stats 返回加载器当前缓存状态快照。
func (l *Loader) Stats() CacheStats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return CacheStats{
		Entries:          len(l.entries),
		ActivePixelBytes: l.activePixelBytes,
		ReleasedEntries:  l.releasedEntries,
		RawCacheBytes:    l.rawBytes,
		DiskBytes:        l.diskBytes,
		Inflight:         len(l.inflight),
		Hits:             l.hits,
		Misses:           l.misses,
		Evictions:        l.evictions,
	}
}

// --- 原始编码字节缓存（磁盘优先，无 CacheDir 时回退至有界内存压缩缓存） ---

func hashURLKey(u string) string {
	sum := sha256.Sum256([]byte(u))
	return hex.EncodeToString(sum[:]) + ".img"
}

func (l *Loader) readRawBytes(diskKey string) ([]byte, bool) {
	if l.cacheDir != "" {
		path := filepath.Join(l.cacheDir, diskKey)
		data, err := os.ReadFile(path)
		if err == nil && len(data) > 0 {
			l.mu.Lock()
			if de, ok := l.diskEntries[diskKey]; ok {
				l.diskLRU.MoveToFront(de.elem)
			}
			l.mu.Unlock()
			return data, true
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if re, ok := l.rawEntries[diskKey]; ok {
		l.rawLRU.MoveToFront(re.elem)
		return re.data, true
	}
	return nil, false
}

func (l *Loader) storeRawBytes(diskKey string, data []byte) {
	if len(data) == 0 {
		return
	}
	if l.cacheDir != "" {
		if l.writeDiskCache(diskKey, data) {
			return
		}
	}

	if int64(len(data)) > l.maxRawCacheBytes {
		return
	}
	copied := append([]byte(nil), data...)

	l.mu.Lock()
	defer l.mu.Unlock()
	if existing, ok := l.rawEntries[diskKey]; ok {
		l.rawBytes -= int64(len(existing.data))
		existing.data = copied
		l.rawBytes += int64(len(copied))
		l.rawLRU.MoveToFront(existing.elem)
	} else {
		re := &rawMemEntry{key: diskKey, data: copied}
		re.elem = l.rawLRU.PushFront(re)
		l.rawEntries[diskKey] = re
		l.rawBytes += int64(len(copied))
	}
	for l.rawBytes > l.maxRawCacheBytes && l.rawLRU.Len() > 0 {
		oldest := l.rawLRU.Back()
		re := oldest.Value.(*rawMemEntry)
		l.rawLRU.Remove(oldest)
		delete(l.rawEntries, re.key)
		l.rawBytes -= int64(len(re.data))
	}
}

func (l *Loader) deleteRawBytes(diskKey string) {
	if l.cacheDir != "" {
		_ = os.Remove(filepath.Join(l.cacheDir, diskKey))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if re, ok := l.rawEntries[diskKey]; ok {
		l.rawLRU.Remove(re.elem)
		delete(l.rawEntries, diskKey)
		l.rawBytes -= int64(len(re.data))
	}
	if de, ok := l.diskEntries[diskKey]; ok {
		l.diskLRU.Remove(de.elem)
		delete(l.diskEntries, diskKey)
		l.diskBytes -= de.size
	}
}

func (l *Loader) writeDiskCache(diskKey string, data []byte) bool {
	if int64(len(data)) > l.maxDiskBytes {
		return false
	}
	finalPath := filepath.Join(l.cacheDir, diskKey)
	tmpFile, err := os.CreateTemp(l.cacheDir, "missu-img-*.tmp")
	if err != nil {
		return false
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return false
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return false
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		// Windows 上目标文件已存在时 Rename 可能失败，尝试移除后重试一次。
		_ = os.Remove(finalPath)
		if err2 := os.Rename(tmpPath, finalPath); err2 != nil {
			_ = os.Remove(tmpPath)
			return false
		}
	}

	var toRemove []string
	l.mu.Lock()
	if existing, ok := l.diskEntries[diskKey]; ok {
		l.diskBytes -= existing.size
		existing.size = int64(len(data))
		l.diskBytes += existing.size
		l.diskLRU.MoveToFront(existing.elem)
	} else {
		de := &diskEntry{name: diskKey, size: int64(len(data))}
		de.elem = l.diskLRU.PushFront(de)
		l.diskEntries[diskKey] = de
		l.diskBytes += de.size
	}
	for l.diskBytes > l.maxDiskBytes && l.diskLRU.Len() > 0 {
		oldest := l.diskLRU.Back()
		de := oldest.Value.(*diskEntry)
		l.diskLRU.Remove(oldest)
		delete(l.diskEntries, de.name)
		l.diskBytes -= de.size
		toRemove = append(toRemove, de.name)
	}
	l.mu.Unlock()

	for _, name := range toRemove {
		_ = os.Remove(filepath.Join(l.cacheDir, name))
	}
	return true
}

func (l *Loader) scanDiskCacheLocked() {
	entries, err := os.ReadDir(l.cacheDir)
	if err != nil {
		return
	}
	type diskItem struct {
		name    string
		size    int64
		modTime time.Time
	}
	var items []diskItem
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".img") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, diskItem{
			name:    e.Name(),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	// 最旧的排在前面，按序 PushFront 后最新的位于队头。
	sort.Slice(items, func(i, j int) bool {
		return items[i].modTime.Before(items[j].modTime)
	})
	for _, it := range items {
		de := &diskEntry{name: it.name, size: it.size}
		de.elem = l.diskLRU.PushFront(de)
		l.diskEntries[it.name] = de
		l.diskBytes += it.size
	}
	for l.diskBytes > l.maxDiskBytes && l.diskLRU.Len() > 0 {
		oldest := l.diskLRU.Back()
		de := oldest.Value.(*diskEntry)
		l.diskLRU.Remove(oldest)
		delete(l.diskEntries, de.name)
		l.diskBytes -= de.size
		_ = os.Remove(filepath.Join(l.cacheDir, de.name))
	}
}
