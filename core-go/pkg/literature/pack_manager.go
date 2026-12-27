package literature

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
)

const (
	// DefaultReleaseDownloadRoot 是完整诗文库独立数据 Release 的默认下载根路径。
	// 具体标签按 literature-pack.json 中的 databaseVersion 自动推导为 literature-v<N>，与 App 版号完全解耦。
	DefaultReleaseDownloadRoot = "https://github.com/0xjax/missu/releases/download"

	expectedArchiveName = "literature-full.db.gz"
	progressStepBytes   = 4 * 1024 * 1024
	activeMetaFileName  = "active-pack.json"
)

// ReleaseBaseURL 根据诗文库 databaseVersion 推导对应独立数据 Release 的下载基址（literature-v<N>）。
func ReleaseBaseURL(databaseVersion int) string {
	return fmt.Sprintf("%s/literature-v%d", DefaultReleaseDownloadRoot, databaseVersion)
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// FullPack 描述完整诗文库压缩包与解压后数据库的清单信息。
type FullPack struct {
	FileName        string `json:"fileName"`
	DatabaseVersion int    `json:"databaseVersion"`
	WorkCount       int    `json:"workCount"`
	Bytes           int64  `json:"bytes"`
	SHA256          string `json:"sha256"`
	DatabaseBytes   int64  `json:"databaseBytes"`
	DatabaseSHA256  string `json:"databaseSha256"`
}

// PackCatalog 对应 literature-pack.json 清单结构。
type PackCatalog struct {
	DatabaseVersion int `json:"databaseVersion"`
	Core            struct {
		WorkCount int    `json:"workCount"`
		Bytes     int64  `json:"bytes"`
		SHA256    string `json:"sha256"`
	} `json:"core"`
	Full FullPack `json:"full"`
}

// PackManagerConfig 配置诗文完整库的下载、校验与存储目录。
type PackManagerConfig struct {
	CoreDBPath   string
	CatalogPath  string
	CatalogBytes []byte
	DataDir      string
	BaseURL      string
	HTTPClient   *http.Client
}

// PackManager 管理精简库与完整库的下载、双重校验（大小 + SHA-256）、原子替换、取消与回退。
type PackManager struct {
	cfg     PackManagerConfig
	catalog PackCatalog
	packDir string
	repo    *Repository
	client  *http.Client

	opMu sync.Mutex // 串行化下载、激活与回退

	stateMu     sync.RWMutex
	status      contract.LiteraturePackStatus
	active      *FullPack
	cancelFn    context.CancelFunc
	downloading bool
}

// NewPackManager 读取 literature-pack.json 并初始化诗文库管理器。
func NewPackManager(cfg PackManagerConfig, repo *Repository) (*PackManager, error) {
	raw := cfg.CatalogBytes
	if len(raw) == 0 {
		var err error
		raw, err = os.ReadFile(cfg.CatalogPath)
		if err != nil {
			return nil, fmt.Errorf("read literature catalog: %w", err)
		}
	}
	var catalog PackCatalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, fmt.Errorf("parse literature catalog: %w", err)
	}
	if cfg.DataDir == "" {
		return nil, errors.New("literature PackManager requires DataDir")
	}
	packDir := filepath.Join(cfg.DataDir, "literature-packs")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		return nil, fmt.Errorf("create literature pack dir: %w", err)
	}
	if strings.TrimSpace(cfg.BaseURL) == "" && catalog.DatabaseVersion > 0 {
		cfg.BaseURL = ReleaseBaseURL(catalog.DatabaseVersion)
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	pm := &PackManager{
		cfg:     cfg,
		catalog: catalog,
		packDir: packDir,
		repo:    repo,
		client:  client,
	}
	pm.active = pm.loadActivePack()
	pm.status = pm.buildStatusLocked(false, 0, 0)
	return pm, nil
}

// ActiveDBPath 返回启动时应挂载的数据库路径（已激活且有效则返回完整库，否则返回精简库）。
func (pm *PackManager) ActiveDBPath() string {
	pm.stateMu.RLock()
	active := pm.active
	pm.stateMu.RUnlock()
	if active == nil {
		return pm.cfg.CoreDBPath
	}
	return pm.databaseFile(*active)
}

// Status 返回当前文库状态快照。
func (pm *PackManager) Status() contract.LiteraturePackStatus {
	pm.stateMu.RLock()
	defer pm.stateMu.RUnlock()
	return pm.status
}

// Catalog 返回解析后的 literature-pack.json 元数据。
func (pm *PackManager) Catalog() PackCatalog {
	return pm.catalog
}

// WarmUp 预热当前仓库；若完整库损坏则自动回退到内置精简库。
func (pm *PackManager) WarmUp(ctx context.Context) error {
	pm.opMu.Lock()
	defer pm.opMu.Unlock()
	if err := pm.repo.WarmUp(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		pm.stateMu.RLock()
		hasActive := pm.active != nil
		pm.stateMu.RUnlock()
		if !hasActive {
			return err
		}
		return pm.useCoreLocked()
	}
	return nil
}

// CancelDownload 取消正在进行的完整库下载。
func (pm *PackManager) CancelDownload() {
	pm.stateMu.Lock()
	cancel := pm.cancelFn
	pm.stateMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// UseCore / DeleteFull 回退到内置精简库并删除本地完整库文件。
func (pm *PackManager) UseCore(ctx context.Context) error {
	pm.CancelDownload()
	pm.opMu.Lock()
	defer pm.opMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return pm.useCoreLocked()
}

// DeleteFull 是 UseCore 的别名，语义上对应「删除完整库并恢复精简库」。
func (pm *PackManager) DeleteFull(ctx context.Context) error {
	return pm.UseCore(ctx)
}

// DownloadFull 拉取远端清单、下载压缩包、双重校验、解压校验、原子替换并热切换仓库。
func (pm *PackManager) DownloadFull(ctx context.Context, onProgress func(contract.LiteraturePackStatus)) error {
	pm.opMu.Lock()
	defer pm.opMu.Unlock()

	dlCtx, cancel := context.WithCancel(ctx)
	pm.stateMu.Lock()
	pm.cancelFn = cancel
	pm.downloading = true
	pm.status = pm.buildStatusLocked(true, 0, pm.catalog.Full.Bytes)
	startStatus := pm.status
	pm.stateMu.Unlock()
	if onProgress != nil {
		onProgress(startStatus)
	}

	pack := pm.catalog.Full
	defer func() {
		cancel()
		pm.stateMu.Lock()
		pm.cancelFn = nil
		pm.downloading = false
		pm.status = pm.buildStatusLocked(false, 0, 0)
		pm.stateMu.Unlock()
	}()

	manifest, err := pm.fetchManifest(dlCtx)
	if err != nil {
		pm.discardParts(pack)
		return err
	}
	pack = manifest
	if err := pm.validateManifest(pack); err != nil {
		return err
	}

	pm.updateDownloadProgress(pack, 0, onProgress)

	targetPath := pm.databaseFile(pack)
	if !fileMatchesSize(targetPath, pack.DatabaseBytes) {
		pm.discardParts(pack)
		if err := pm.downloadArchive(dlCtx, pack, onProgress); err != nil {
			pm.discardParts(pack)
			return err
		}
		if err := verifyFile(pm.archivePart(pack), pack.Bytes, pack.SHA256); err != nil {
			pm.discardParts(pack)
			return fmt.Errorf("verify archive: %w", err)
		}
		if err := pm.inflateArchive(dlCtx, pack); err != nil {
			pm.discardParts(pack)
			return err
		}
		if err := verifyFile(pm.databasePart(pack), pack.DatabaseBytes, pack.DatabaseSHA256); err != nil {
			pm.discardParts(pack)
			return fmt.Errorf("verify inflated db: %w", err)
		}
		if err := pm.publishDatabase(pack); err != nil {
			pm.discardParts(pack)
			return err
		}
	}

	if err := pm.activateLocked(pack); err != nil {
		pm.discardParts(pack)
		return err
	}
	pm.discardParts(pack)
	return nil
}

func (pm *PackManager) useCoreLocked() error {
	pm.stateMu.RLock()
	previous := pm.active
	pm.stateMu.RUnlock()

	if previous == nil {
		pm.cleanup(nil, nil)
		return nil
	}
	if err := pm.repo.ReplaceDB(pm.cfg.CoreDBPath); err != nil {
		return err
	}
	_ = os.Remove(pm.activeMetaPath())
	pm.stateMu.Lock()
	pm.active = nil
	pm.status = pm.buildStatusLocked(false, 0, 0)
	pm.stateMu.Unlock()
	pm.cleanup(previous, nil)
	return nil
}

func (pm *PackManager) activateLocked(pack FullPack) error {
	pm.stateMu.RLock()
	previous := pm.active
	pm.stateMu.RUnlock()

	if previous != nil && strings.EqualFold(previous.SHA256, pack.SHA256) && pm.repo.Path() == pm.databaseFile(pack) {
		pm.cleanup(previous, &pack)
		return nil
	}

	dbPath := pm.databaseFile(pack)
	if err := pm.repo.ReplaceDB(dbPath); err != nil {
		return fmt.Errorf("activate full db: %w", err)
	}
	if err := pm.saveActivePack(pack); err != nil {
		// 元数据写入失败时回滚到旧库或精简库
		fallback := pm.cfg.CoreDBPath
		if previous != nil {
			fallback = pm.databaseFile(*previous)
		}
		_ = pm.repo.ReplaceDB(fallback)
		return err
	}

	copied := pack
	pm.stateMu.Lock()
	pm.active = &copied
	pm.status = pm.buildStatusLocked(false, 0, 0)
	pm.stateMu.Unlock()
	pm.cleanup(previous, &copied)
	return nil
}

func (pm *PackManager) fetchManifest(ctx context.Context) (FullPack, error) {
	base := strings.TrimRight(pm.cfg.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/literature-manifest.json", nil)
	if err != nil {
		return FullPack{}, err
	}
	resp, err := pm.client.Do(req)
	if err != nil {
		return FullPack{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FullPack{}, fmt.Errorf("fetch literature manifest: HTTP %d", resp.StatusCode)
	}
	var pack FullPack
	if err := json.NewDecoder(resp.Body).Decode(&pack); err != nil {
		return FullPack{}, fmt.Errorf("decode literature manifest: %w", err)
	}
	return pack, nil
}

func (pm *PackManager) validateManifest(pack FullPack) error {
	if pack.DatabaseVersion != pm.catalog.DatabaseVersion {
		return fmt.Errorf("incompatible literature database version %d (want %d)", pack.DatabaseVersion, pm.catalog.DatabaseVersion)
	}
	if pack.FileName != expectedArchiveName ||
		pack.Bytes <= 0 ||
		pack.DatabaseBytes <= 0 ||
		!sha256Pattern.MatchString(pack.SHA256) ||
		!sha256Pattern.MatchString(pack.DatabaseSHA256) {
		return errors.New("invalid literature pack manifest")
	}
	return nil
}

func (pm *PackManager) downloadArchive(
	ctx context.Context,
	pack FullPack,
	onProgress func(contract.LiteraturePackStatus),
) error {
	base := strings.TrimRight(pm.cfg.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+pack.FileName, nil)
	if err != nil {
		return err
	}
	resp, err := pm.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download literature archive: HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(pm.archivePart(pack))
	if err != nil {
		return err
	}
	defer out.Close()

	buf := make([]byte, 128*1024)
	var downloaded, published int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
			downloaded += int64(n)
			if downloaded-published >= progressStepBytes || downloaded == pack.Bytes {
				published = downloaded
				pm.updateDownloadProgress(pack, downloaded, onProgress)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if downloaded != pack.Bytes {
		return fmt.Errorf("incomplete literature archive download: got %d bytes, want %d", downloaded, pack.Bytes)
	}
	return nil
}

func (pm *PackManager) inflateArchive(ctx context.Context, pack FullPack) error {
	inFile, err := os.Open(pm.archivePart(pack))
	if err != nil {
		return err
	}
	defer inFile.Close()

	gz, err := gzip.NewReader(inFile)
	if err != nil {
		return fmt.Errorf("open gzip archive: %w", err)
	}
	defer gz.Close()

	outFile, err := os.Create(pm.databasePart(pack))
	if err != nil {
		return err
	}
	defer outFile.Close()

	buf := make([]byte, 128*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := gz.Read(buf)
		if n > 0 {
			if _, writeErr := outFile.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return outFile.Sync()
}

func (pm *PackManager) publishDatabase(pack FullPack) error {
	part := pm.databasePart(pack)
	target := pm.databaseFile(pack)
	if _, err := os.Stat(target); err == nil {
		if err := os.Remove(target); err != nil {
			return fmt.Errorf("remove stale full db: %w", err)
		}
	}
	if err := os.Rename(part, target); err != nil {
		return fmt.Errorf("publish full db: %w", err)
	}
	return nil
}

func (pm *PackManager) updateDownloadProgress(
	pack FullPack,
	downloaded int64,
	onProgress func(contract.LiteraturePackStatus),
) {
	pm.stateMu.Lock()
	st := pm.buildStatusLocked(true, downloaded, pack.Bytes)
	st.FullWorkCount = pack.WorkCount
	st.FullArchiveBytes = pack.Bytes
	st.FullDBBytes = pack.DatabaseBytes
	pm.status = st
	pm.stateMu.Unlock()
	if onProgress != nil {
		onProgress(st)
	}
}

func (pm *PackManager) buildStatusLocked(downloading bool, downloadedBytes, totalBytes int64) contract.LiteraturePackStatus {
	st := contract.LiteraturePackStatus{
		UsingFull:        pm.active != nil,
		CoreWorkCount:    pm.catalog.Core.WorkCount,
		FullWorkCount:    pm.catalog.Full.WorkCount,
		FullArchiveBytes: pm.catalog.Full.Bytes,
		FullDBBytes:      pm.catalog.Full.DatabaseBytes,
		Downloading:      downloading,
		DownloadedBytes:  downloadedBytes,
		TotalBytes:       totalBytes,
	}
	if pm.active != nil {
		st.FullWorkCount = pm.active.WorkCount
		st.FullArchiveBytes = pm.active.Bytes
		st.FullDBBytes = pm.active.DatabaseBytes
		st.ActiveSHA256 = pm.active.SHA256
	}
	return st
}

func (pm *PackManager) loadActivePack() *FullPack {
	raw, err := os.ReadFile(pm.activeMetaPath())
	if err != nil {
		return nil
	}
	var pack FullPack
	if err := json.Unmarshal(raw, &pack); err != nil {
		_ = os.Remove(pm.activeMetaPath())
		return nil
	}
	if pack.DatabaseVersion != pm.catalog.DatabaseVersion ||
		!fileMatchesSize(pm.databaseFile(pack), pack.DatabaseBytes) {
		_ = os.Remove(pm.activeMetaPath())
		return nil
	}
	return &pack
}

func (pm *PackManager) saveActivePack(pack FullPack) error {
	data, err := json.MarshalIndent(pack, "", "  ")
	if err != nil {
		return err
	}
	tmp := pm.activeMetaPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	_ = os.Remove(pm.activeMetaPath())
	return os.Rename(tmp, pm.activeMetaPath())
}

func (pm *PackManager) activeMetaPath() string {
	return filepath.Join(pm.packDir, activeMetaFileName)
}

func (pm *PackManager) archivePart(pack FullPack) string {
	return filepath.Join(pm.packDir, shortSHA(pack.SHA256)+".gz.part")
}

func (pm *PackManager) databasePart(pack FullPack) string {
	return filepath.Join(pm.packDir, shortSHA(pack.SHA256)+".db.part")
}

func (pm *PackManager) databaseFile(pack FullPack) string {
	return filepath.Join(pm.packDir, "full-"+shortSHA(pack.SHA256)+".db")
}

func (pm *PackManager) discardParts(pack FullPack) {
	_ = os.Remove(pm.archivePart(pack))
	_ = os.Remove(pm.databasePart(pack))
}

func (pm *PackManager) cleanup(previous, keep *FullPack) {
	if previous != nil && (keep == nil || !strings.EqualFold(previous.SHA256, keep.SHA256)) {
		_ = os.Remove(pm.databaseFile(*previous))
	}
	entries, err := os.ReadDir(pm.packDir)
	if err != nil {
		return
	}
	keepName := ""
	if keep != nil {
		keepName = filepath.Base(pm.databaseFile(*keep))
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".part") {
			_ = os.Remove(filepath.Join(pm.packDir, name))
			continue
		}
		if strings.HasPrefix(name, "full-") && strings.HasSuffix(name, ".db") && name != keepName {
			_ = os.Remove(filepath.Join(pm.packDir, name))
		}
	}
}

func shortSHA(sha string) string {
	if len(sha) >= 16 {
		return strings.ToLower(sha[:16])
	}
	return strings.ToLower(sha)
}

func fileMatchesSize(path string, expected int64) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() == expected
}

func verifyFile(path string, expectedBytes int64, expectedSHA256 string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.CopyBuffer(h, f, make([]byte, 128*1024))
	if err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if n != expectedBytes || !strings.EqualFold(actual, expectedSHA256) {
		return fmt.Errorf("checksum mismatch: bytes=%d (want %d), sha256=%s (want %s)", n, expectedBytes, actual, expectedSHA256)
	}
	return nil
}
