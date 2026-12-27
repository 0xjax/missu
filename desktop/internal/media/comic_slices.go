package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"app.missu/core/pkg/mediaproxy"
	"github.com/egoist/mygo/ui"
)

const (
	// DefaultMaxSliceHeight 对齐 core-go mediaproxy 默认值，避免超长条漫突破 D3D11 单纹理高度上限或被迫降采样。
	DefaultMaxSliceHeight = 4096
	// DefaultPrefetchPages 默认后台预加载接下来 3 页漫画。
	DefaultPrefetchPages = 3
)

// ComicSlice 描述单张漫画页切分后的一个垂直渲染分片。
type ComicSlice struct {
	SliceIndex int
	Width      int
	Height     int
	OffsetY    int
	ProxyURL   string
}

// ComicPagePlan 描述整张漫画页的真实像素尺寸与完整垂直分片清单。
type ComicPagePlan struct {
	PageURL     string
	TotalWidth  int
	TotalHeight int
	SliceHeight int
	Slices      []ComicSlice
}

// ComicPageLoaderOptions 配置条漫垂直分片规划器与预取行为。
type ComicPageLoaderOptions struct {
	HTTPClient     *http.Client
	MaxSliceHeight int
	PrefetchLimit  int
}

type metaInflight struct {
	done chan struct{}
	plan ComicPagePlan
	err  error
}

// ComicPageLoader 负责查询 core-go `/proxy/image-meta`（maxSliceHeight=4096）规划垂直分片，
// 将超长条漫（如 720×14927）无缝拆分为多张无损 GPU 位图，并提供后 3 页并发预加载与离屏像素释放。
type ComicPageLoader struct {
	loader         *Loader
	client         *http.Client
	maxSliceHeight int
	prefetchLimit  int

	mu       sync.Mutex
	plans    map[string]ComicPagePlan
	inflight map[string]*metaInflight
}

// NewComicPageLoader 创建漫画分片加载器；若 loader 为 nil 则自动创建默认 Loader。
func NewComicPageLoader(loader *Loader, opts ComicPageLoaderOptions) *ComicPageLoader {
	if loader == nil {
		loader = NewLoader(LoaderOptions{HTTPClient: opts.HTTPClient})
	}
	client := opts.HTTPClient
	if client == nil {
		client = loader.client
	}
	maxH := opts.MaxSliceHeight
	if maxH <= 0 {
		maxH = DefaultMaxSliceHeight
	}
	prefetch := opts.PrefetchLimit
	if prefetch <= 0 {
		prefetch = DefaultPrefetchPages
	}
	return &ComicPageLoader{
		loader:         loader,
		client:         client,
		maxSliceHeight: maxH,
		prefetchLimit:  prefetch,
		plans:          make(map[string]ComicPagePlan),
		inflight:       make(map[string]*metaInflight),
	}
}

// Loader 返回底层共享的位图缓存加载器。
func (c *ComicPageLoader) Loader() *Loader {
	return c.loader
}

// PlanSlices 查询 `/proxy/image-meta` 并返回该漫画页的垂直分片列表（结果带单飞去重与内存缓存）。
func (c *ComicPageLoader) PlanSlices(ctx context.Context, pageProxyURL string) ([]ComicSlice, error) {
	plan, err := c.PlanPage(ctx, pageProxyURL)
	if err != nil {
		return nil, err
	}
	out := make([]ComicSlice, len(plan.Slices))
	copy(out, plan.Slices)
	return out, nil
}

// PlanPage 查询 `/proxy/image-meta` 并返回包含整页尺寸与所有分片的 ComicPagePlan。
func (c *ComicPageLoader) PlanPage(ctx context.Context, pageProxyURL string) (ComicPagePlan, error) {
	pageURL := strings.TrimSpace(pageProxyURL)
	if pageURL == "" {
		return ComicPagePlan{}, ErrEmptyURL
	}
	if ctx == nil {
		ctx = context.Background()
	}

	c.mu.Lock()
	if cached, ok := c.plans[pageURL]; ok {
		c.mu.Unlock()
		return clonePagePlan(cached), nil
	}
	if flight, ok := c.inflight[pageURL]; ok {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return ComicPagePlan{}, ctx.Err()
		case <-flight.done:
			return clonePagePlan(flight.plan), flight.err
		}
	}
	flight := &metaInflight{done: make(chan struct{})}
	c.inflight[pageURL] = flight
	c.mu.Unlock()

	plan, err := c.fetchMetaAndBuildPlan(ctx, pageURL)

	c.mu.Lock()
	delete(c.inflight, pageURL)
	if err == nil {
		c.plans[pageURL] = plan
	}
	flight.plan = plan
	flight.err = err
	close(flight.done)
	c.mu.Unlock()

	return clonePagePlan(plan), err
}

// FetchSliceBitmap 以原始清晰度（maxSide=0，不降采样）获取单个漫画分片的 GPU 位图。
func (c *ComicPageLoader) FetchSliceBitmap(
	ctx context.Context,
	slice ComicSlice,
	onReady func(*ui.Bitmap, error),
) *ui.Bitmap {
	return c.loader.FetchBitmap(ctx, slice.ProxyURL, 0, onReady)
}

// PrefetchPages 在后台预加载接下来最多 PrefetchLimit（默认 3）页的元信息与分片位图。
// 传入当前页之后的 URL 列表（例如 pages[idx+1:] 或显式 3 个 URL），静默预热缓存。
func (c *ComicPageLoader) PrefetchPages(ctx context.Context, urls []string) {
	if len(urls) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	limit := c.prefetchLimit
	if limit <= 0 {
		limit = DefaultPrefetchPages
	}
	targets := make([]string, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		targets = append(targets, u)
		if len(targets) >= limit {
			break
		}
	}

	for _, pageURL := range targets {
		pageURL := pageURL
		go func() {
			if ctx.Err() != nil {
				return
			}
			plan, err := c.PlanPage(ctx, pageURL)
			if err != nil {
				return
			}
			for _, slice := range plan.Slices {
				if ctx.Err() != nil {
					return
				}
				c.loader.FetchBitmap(ctx, slice.ProxyURL, 0, nil)
			}
		}()
	}
}

// ReleaseOffscreenPages 保留 visiblePageURLs 对应所有分片的热像素，
// 并对缓存中其余离屏页的分片位图调用 ReleasePixelsWith 释放 CPU 像素内存。
func (c *ComicPageLoader) ReleaseOffscreenPages(visiblePageURLs []string) int {
	keep := make(map[string]struct{}, len(visiblePageURLs)*2)

	c.mu.Lock()
	for _, raw := range visiblePageURLs {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		keep[u] = struct{}{}
		if plan, ok := c.plans[u]; ok {
			for _, sl := range plan.Slices {
				keep[sl.ProxyURL] = struct{}{}
			}
		}
	}
	c.mu.Unlock()

	return c.loader.ReleaseOutside(keep)
}

// ClearPlans 清空已缓存的页面分片元信息。
func (c *ComicPageLoader) ClearPlans() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.plans = make(map[string]ComicPagePlan)
}

func (c *ComicPageLoader) fetchMetaAndBuildPlan(ctx context.Context, pageProxyURL string) (ComicPagePlan, error) {
	metaURL, err := BuildImageMetaURLFromProxy(pageProxyURL, c.maxSliceHeight)
	if err != nil {
		return ComicPagePlan{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return ComicPagePlan{}, fmt.Errorf("media: build image-meta request: %w", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return ComicPagePlan{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ComicPagePlan{}, fmt.Errorf("media: image-meta HTTP %d for %s", resp.StatusCode, pageProxyURL)
	}

	var meta mediaproxy.ImageMeta
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return ComicPagePlan{}, fmt.Errorf("media: decode image-meta JSON: %w", err)
	}
	if meta.Width <= 0 || meta.Height <= 0 {
		return ComicPagePlan{}, errors.New("media: image-meta returned non-positive dimensions")
	}

	sliceHeight := meta.SliceHeight
	if sliceHeight <= 0 {
		sliceHeight = c.maxSliceHeight
	}
	sliceCount := meta.SliceCount
	if sliceCount <= 0 {
		sliceCount = (meta.Height + sliceHeight - 1) / sliceHeight
		if sliceCount < 1 {
			sliceCount = 1
		}
	}

	slices := make([]ComicSlice, 0, sliceCount)
	for i := 0; i < sliceCount; i++ {
		offsetY := i * sliceHeight
		if offsetY >= meta.Height {
			break
		}
		h := sliceHeight
		if offsetY+h > meta.Height {
			h = meta.Height - offsetY
		}

		sliceURL := pageProxyURL
		if sliceCount > 1 {
			sliceURL, err = BuildImageSliceURLFromProxy(pageProxyURL, i, sliceHeight)
			if err != nil {
				return ComicPagePlan{}, err
			}
		}

		slices = append(slices, ComicSlice{
			SliceIndex: i,
			Width:      meta.Width,
			Height:     h,
			OffsetY:    offsetY,
			ProxyURL:   sliceURL,
		})
	}

	return ComicPagePlan{
		PageURL:     pageProxyURL,
		TotalWidth:  meta.Width,
		TotalHeight: meta.Height,
		SliceHeight: sliceHeight,
		Slices:      slices,
	}, nil
}

// BuildImageMetaURLFromProxy 将 `/proxy/image?...` 转换为对应的 `/proxy/image-meta?...&maxSliceHeight=N`。
func BuildImageMetaURLFromProxy(pageProxyURL string, maxSliceHeight int) (string, error) {
	u, err := url.Parse(strings.TrimSpace(pageProxyURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("media: invalid proxy URL %q", pageProxyURL)
	}
	switch {
	case strings.HasSuffix(u.Path, mediaproxy.RouteImage):
		u.Path = strings.TrimSuffix(u.Path, mediaproxy.RouteImage) + mediaproxy.RouteImageMeta
	case strings.HasSuffix(u.Path, mediaproxy.RouteImageMeta):
		// 已经是 image-meta 路由
	default:
		u.Path = mediaproxy.RouteImageMeta
	}
	q := u.Query()
	q.Del("slice")
	if maxSliceHeight > 0 {
		q.Set("maxSliceHeight", strconv.Itoa(maxSliceHeight))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// BuildImageSliceURLFromProxy 在 `/proxy/image?...` 基础上附加 `slice` 与 `maxSliceHeight` 参数。
func BuildImageSliceURLFromProxy(pageProxyURL string, sliceIndex, maxSliceHeight int) (string, error) {
	u, err := url.Parse(strings.TrimSpace(pageProxyURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("media: invalid proxy URL %q", pageProxyURL)
	}
	if strings.HasSuffix(u.Path, mediaproxy.RouteImageMeta) {
		u.Path = strings.TrimSuffix(u.Path, mediaproxy.RouteImageMeta) + mediaproxy.RouteImage
	}
	q := u.Query()
	q.Set("slice", strconv.Itoa(sliceIndex))
	if maxSliceHeight > 0 {
		q.Set("maxSliceHeight", strconv.Itoa(maxSliceHeight))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func clonePagePlan(p ComicPagePlan) ComicPagePlan {
	if len(p.Slices) == 0 {
		return p
	}
	out := p
	out.Slices = make([]ComicSlice, len(p.Slices))
	copy(out.Slices, p.Slices)
	return out
}
