package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app.missu/core/pkg/mediaproxy"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/bmp"
)

// 1x1 有效无损 WebP（VP8L）测试夹具。
const tinyWebPBase64 = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="

func encodeSolidPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeSolidGIF(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	pal := color.Palette{c}
	img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeSolidBMP(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, img); err != nil {
		t.Fatalf("bmp.Encode: %v", err)
	}
	return buf.Bytes()
}

func decodeTinyWebP(t *testing.T) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(tinyWebPBase64)
	if err != nil {
		t.Fatalf("decode tiny webp base64: %v", err)
	}
	return raw
}

func TestLoaderFetchFormatsScalingAndCacheHit(t *testing.T) {
	pngBytes := encodeSolidPNG(t, 160, 80, color.NRGBA{R: 151, G: 67, B: 86, A: 255})
	jpgBytes := encodeSolidJPEG(t, 24, 16, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	gifBytes := encodeSolidGIF(t, 12, 12, color.RGBA{R: 30, G: 160, B: 90, A: 255})
	bmpBytes := encodeSolidBMP(t, 14, 10, color.RGBA{R: 200, G: 140, B: 40, A: 255})
	webpBytes := decodeTinyWebP(t)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/proxy/image/png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/proxy/image/jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpgBytes)
		case "/proxy/image/gif":
			w.Header().Set("Content-Type", "image/gif")
			_, _ = w.Write(gifBytes)
		case "/proxy/image/bmp":
			w.Header().Set("Content-Type", "image/bmp")
			_, _ = w.Write(bmpBytes)
		case "/proxy/image/webp":
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write(webpBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	loader := NewLoader(LoaderOptions{
		HTTPClient: srv.Client(),
		CacheDir:   t.TempDir(),
	})
	defer loader.Close()

	ctx := context.Background()

	// 1. 测试全部 5 种注册格式（PNG / JPEG / GIF / BMP / WebP）。
	cases := []struct {
		path    string
		maxSide int
		wantW   int
		wantH   int
	}{
		{"/proxy/image/png", 40, 40, 20}, // 160x80 等比缩放到 maxSide=40 -> 40x20
		{"/proxy/image/jpg", 0, 24, 16},
		{"/proxy/image/gif", 0, 12, 12},
		{"/proxy/image/bmp", 0, 14, 10},
		{"/proxy/image/webp", 0, 1, 1},
	}

	for _, tc := range cases {
		urlStr := srv.URL + tc.path
		done := make(chan struct{})
		var gotBmp *ui.Bitmap
		var gotErr error

		immediate := loader.FetchBitmap(ctx, urlStr, tc.maxSide, func(b *ui.Bitmap, err error) {
			gotBmp = b
			gotErr = err
			close(done)
		})
		if immediate != nil {
			t.Fatalf("%s first fetch should miss cache", tc.path)
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s timed out", tc.path)
		}
		if gotErr != nil {
			t.Fatalf("%s fetch err: %v", tc.path, gotErr)
		}
		w, h := gotBmp.Size()
		if w != tc.wantW || h != tc.wantH {
			t.Errorf("%s bitmap size = %dx%d, want %dx%d", tc.path, w, h, tc.wantW, tc.wantH)
		}

		// 2. 再次 FetchBitmap 必须立即同步返回同一 *ui.Bitmap 且不触发异步回调。
		cbCalled := false
		cached := loader.FetchBitmap(ctx, urlStr, tc.maxSide, func(*ui.Bitmap, error) {
			cbCalled = true
		})
		if cached != gotBmp {
			t.Errorf("%s cache hit returned different bitmap", tc.path)
		}
		if cbCalled {
			t.Errorf("%s cache hit must not invoke onReady callback", tc.path)
		}
	}

	if hits.Load() != int32(len(cases)) {
		t.Errorf("HTTP hits = %d, want %d", hits.Load(), len(cases))
	}
}

func TestLoaderSingleFlightAndWorkerLimit(t *testing.T) {
	pngBytes := encodeSolidPNG(t, 16, 16, color.NRGBA{R: 10, G: 200, B: 180, A: 255})

	var sameURLRequests atomic.Int32
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sameURLRequests.Add(1)
		<-gate
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	loader := NewLoader(LoaderOptions{HTTPClient: srv.Client(), MaxWorkers: 6})
	defer loader.Close()

	// 12 个并发调用请求同一个 URL，应合并为 1 次 HTTP 请求。
	const callers = 12
	var wg sync.WaitGroup
	results := make([]*ui.Bitmap, callers)
	errs := make([]error, callers)

	for i := 0; i < callers; i++ {
		i := i
		wg.Add(1)
		loader.FetchBitmap(context.Background(), srv.URL+"/proxy/image?u=same", 0, func(b *ui.Bitmap, err error) {
			defer wg.Done()
			results[i] = b
			errs[i] = err
		})
	}
	// 等待请求进入服务端后放行。
	time.Sleep(40 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := sameURLRequests.Load(); got != 1 {
		t.Fatalf("single-flight HTTP count = %d, want 1", got)
	}
	for i := 0; i < callers; i++ {
		if errs[i] != nil || results[i] == nil {
			t.Fatalf("caller %d failed: bmp=%v err=%v", i, results[i], errs[i])
		}
		if results[i] != results[0] {
			t.Fatalf("caller %d received distinct *ui.Bitmap instance", i)
		}
	}

	// 验证工作池并发上限（MaxWorkers=6）对 18 个不同 URL 生效。
	var active atomic.Int32
	var peak atomic.Int32
	srvCap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := active.Add(1)
		for {
			old := peak.Load()
			if cur <= old || peak.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		active.Add(-1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srvCap.Close()

	capLoader := NewLoader(LoaderOptions{HTTPClient: srvCap.Client(), MaxWorkers: 6})
	defer capLoader.Close()

	const distinct = 18
	var wg2 sync.WaitGroup
	for i := 0; i < distinct; i++ {
		i := i
		wg2.Add(1)
		capLoader.FetchBitmap(context.Background(), fmt.Sprintf("%s/proxy/image?u=%d", srvCap.URL, i), 0, func(b *ui.Bitmap, err error) {
			defer wg2.Done()
			if err != nil || b == nil {
				t.Errorf("distinct %d failed: %v", i, err)
			}
		})
	}
	wg2.Wait()

	if peak.Load() > 6 {
		t.Fatalf("peak concurrent workers = %d, exceeds MaxWorkers=6", peak.Load())
	}
	if peak.Load() < 2 {
		t.Fatalf("expected concurrent worker execution, peak = %d", peak.Load())
	}
}

func TestLoaderLRUEviction(t *testing.T) {
	pngBytes := encodeSolidPNG(t, 10, 10, color.NRGBA{R: 50, G: 80, B: 190, A: 255})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	loader := NewLoader(LoaderOptions{
		HTTPClient: srv.Client(),
		MaxEntries: 3,
	})
	defer loader.Close()

	ctx := context.Background()
	u1 := srv.URL + "/proxy/image?u=1"
	u2 := srv.URL + "/proxy/image?u=2"
	u3 := srv.URL + "/proxy/image?u=3"
	u4 := srv.URL + "/proxy/image?u=4"

	for _, u := range []string{u1, u2, u3} {
		if _, err := loader.LoadBitmap(ctx, u, 0); err != nil {
			t.Fatalf("load %s: %v", u, err)
		}
	}
	// 访问 u1 使其成为最新，接下来淘汰的应是 u2。
	if _, ok := loader.Lookup(u1, 0); !ok {
		t.Fatalf("u1 should be cached")
	}
	if _, err := loader.LoadBitmap(ctx, u4, 0); err != nil {
		t.Fatalf("load u4: %v", err)
	}

	if _, ok := loader.Lookup(u2, 0); ok {
		t.Errorf("u2 should have been evicted by LRU")
	}
	for _, u := range []string{u1, u3, u4} {
		if _, ok := loader.Lookup(u, 0); !ok {
			t.Errorf("%s should remain in LRU cache", u)
		}
	}
	stats := loader.Stats()
	if stats.Entries != 3 || stats.Evictions < 1 {
		t.Errorf("unexpected LRU stats: %+v", stats)
	}
}

func TestLoaderReleasePixelsWithRestore(t *testing.T) {
	wantColor := color.NRGBA{R: 220, G: 40, B: 90, A: 255}
	pngBytes := encodeSolidPNG(t, 32, 32, wantColor)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))

	loader := NewLoader(LoaderOptions{
		HTTPClient: srv.Client(),
		CacheDir:   t.TempDir(),
	})
	defer loader.Close()

	imgURL := srv.URL + "/proxy/image?u=page42"
	bmp, err := loader.LoadBitmap(context.Background(), imgURL, 0)
	if err != nil {
		t.Fatalf("LoadBitmap: %v", err)
	}
	// 关闭服务端，证明后续恢复完全依赖本地缓存而非重新下载。
	srv.Close()

	if !loader.ReleasePixels(imgURL, 0) {
		t.Fatalf("ReleasePixels returned false")
	}
	if loader.ReleasePixels(imgURL, 0) {
		t.Fatalf("second ReleasePixels should be a no-op")
	}
	stats := loader.Stats()
	if stats.ReleasedEntries != 1 || stats.ActivePixelBytes != 0 {
		t.Fatalf("after ReleasePixels stats = %+v, want ReleasedEntries=1 ActivePixelBytes=0", stats)
	}

	// 使用 MyGo 无头 Tester 绘制已释放像素的位图，验证 ReleasePixelsWith(restore) 在绘制时无网自动恢复像素。
	tester := ui.NewTester(func() {
		ui.Image(bmp).Style(s.Of(s.Width(32), s.Height(32)))
	}, 32, 32)
	defer tester.Close()

	rendered := tester.Image()
	px := rendered.RGBAAt(16, 16)
	if absDiff(px.R, wantColor.R) > 3 || absDiff(px.G, wantColor.G) > 3 || absDiff(px.B, wantColor.B) > 3 {
		t.Fatalf("restored pixel = %+v, want near %+v", px, wantColor)
	}
}

func TestComicPageLoaderVerticalSlicingAndPrefetch(t *testing.T) {
	// 1. 验证超长条漫（720×14927，maxSliceHeight=4096）规划为 4 片且高度严格求和。
	var metaCalls atomic.Int32
	metaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != mediaproxy.RouteImageMeta {
			http.NotFound(w, r)
			return
		}
		metaCalls.Add(1)
		if got := r.URL.Query().Get("maxSliceHeight"); got != "4096" {
			t.Errorf("maxSliceHeight query = %q, want 4096", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mediaproxy.ImageMeta{
			Width:       720,
			Height:      14927,
			SliceHeight: 4096,
			SliceCount:  4,
		})
	}))
	defer metaSrv.Close()

	comicLoader := NewComicPageLoader(NewLoader(LoaderOptions{HTTPClient: metaSrv.Client()}), ComicPageLoaderOptions{
		HTTPClient: metaSrv.Client(),
	})
	defer comicLoader.Loader().Close()

	longPageURL := mediaproxy.BuildImageURL(metaSrv.URL, "tok1", "https://cdn.example.com/long.webp", "https://example.com/", "webtoons")
	slices, err := comicLoader.PlanSlices(context.Background(), longPageURL)
	if err != nil {
		t.Fatalf("PlanSlices: %v", err)
	}
	if len(slices) != 4 {
		t.Fatalf("len(slices) = %d, want 4", len(slices))
	}
	wantHeights := []int{4096, 4096, 4096, 2639}
	wantOffsets := []int{0, 4096, 8192, 12288}
	totalH := 0
	for i, sl := range slices {
		if sl.SliceIndex != i || sl.Width != 720 || sl.Height != wantHeights[i] || sl.OffsetY != wantOffsets[i] {
			t.Errorf("slice[%d] = %+v, want w=720 h=%d off=%d", i, sl, wantHeights[i], wantOffsets[i])
		}
		if sl.ProxyURL == longPageURL {
			t.Errorf("multi-slice %d should include slice query param", i)
		}
		totalH += sl.Height
	}
	if totalH != 14927 {
		t.Errorf("total slice height = %d, want 14927", totalH)
	}
	// 再次查询同一页应命中计划缓存，不重复请求 /proxy/image-meta。
	if _, err := comicLoader.PlanSlices(context.Background(), longPageURL); err != nil {
		t.Fatalf("second PlanSlices: %v", err)
	}
	if metaCalls.Load() != 1 {
		t.Errorf("image-meta calls = %d, want 1 (cached)", metaCalls.Load())
	}

	// 2. 与真实 core-go mediaproxy.Handler 端到端集成：切分 16×50 条漫为 3 片并验证预取（默认后 3 页）与离屏释放。
	tallImg := image.NewNRGBA(image.Rect(0, 0, 16, 50))
	bandColors := []color.NRGBA{
		{R: 220, G: 30, B: 30, A: 255}, // y: 0..19
		{R: 30, G: 200, B: 50, A: 255}, // y: 20..39
		{R: 40, G: 70, B: 230, A: 255}, // y: 40..49
	}
	for y := 0; y < 50; y++ {
		c := bandColors[y/20]
		for x := 0; x < 16; x++ {
			tallImg.SetNRGBA(x, y, c)
		}
	}
	var tallBuf bytes.Buffer
	if err := png.Encode(&tallBuf, tallImg); err != nil {
		t.Fatalf("encode tall png: %v", err)
	}
	tallPNG := tallBuf.Bytes()

	upstreamClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(tallPNG)),
				Request:    req,
			}, nil
		}),
	}
	proxyHandler := mediaproxy.NewHandler(mediaproxy.Options{
		HTTPClient:     upstreamClient,
		Token:          "secret",
		MaxSliceHeight: 20,
	})
	proxySrv := httptest.NewServer(proxyHandler)
	defer proxySrv.Close()

	baseLoader := NewLoader(LoaderOptions{
		HTTPClient: proxySrv.Client(),
		CacheDir:   t.TempDir(),
	})
	defer baseLoader.Close()

	e2eComic := NewComicPageLoader(baseLoader, ComicPageLoaderOptions{
		HTTPClient:     proxySrv.Client(),
		MaxSliceHeight: 20,
		PrefetchLimit:  3,
	})

	pages := make([]string, 5)
	for i := range pages {
		pages[i] = mediaproxy.BuildImageURL(proxySrv.URL, "secret", fmt.Sprintf("https://cdn.example.com/ch1/p%d.png", i), "", "copymanga")
	}

	plan0, err := e2eComic.PlanPage(context.Background(), pages[0])
	if err != nil {
		t.Fatalf("e2e PlanPage: %v", err)
	}
	if plan0.TotalWidth != 16 || plan0.TotalHeight != 50 || len(plan0.Slices) != 3 {
		t.Fatalf("e2e plan0 = %+v", plan0)
	}
	wantSliceH := []int{20, 20, 10}
	for i, sl := range plan0.Slices {
		bmp, err := baseLoader.LoadBitmap(context.Background(), sl.ProxyURL, 0)
		if err != nil {
			t.Fatalf("load slice %d: %v", i, err)
		}
		w, h := bmp.Size()
		if w != 16 || h != wantSliceH[i] {
			t.Errorf("slice %d size = %dx%d, want 16x%d", i, w, h, wantSliceH[i])
		}
	}

	// 预取 pages[1:]（共 4 页），受 PrefetchLimit=3 限制应恰好预取 pages[1], pages[2], pages[3]。
	e2eComic.PrefetchPages(context.Background(), pages[1:])

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ready := true
		for _, p := range pages[1:4] {
			plan, err := e2eComic.PlanPage(context.Background(), p)
			if err != nil || len(plan.Slices) != 3 {
				ready = false
				break
			}
			for _, sl := range plan.Slices {
				if _, ok := baseLoader.Lookup(sl.ProxyURL, 0); !ok {
					ready = false
					break
				}
			}
			if !ready {
				break
			}
		}
		if ready {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	for idx, p := range pages[1:4] {
		plan, err := e2eComic.PlanPage(context.Background(), p)
		if err != nil {
			t.Fatalf("prefetched page %d plan error: %v", idx+1, err)
		}
		for _, sl := range plan.Slices {
			if _, ok := baseLoader.Lookup(sl.ProxyURL, 0); !ok {
				t.Errorf("prefetched page %d slice %d not in cache", idx+1, sl.SliceIndex)
			}
		}
	}

	// 仅保留 pages[2] 为可视页，其余页（pages[0], pages[1], pages[3] 共 9 个分片）应通过 ReleasePixelsWith 释放。
	released := e2eComic.ReleaseOffscreenPages([]string{pages[2]})
	if released != 9 {
		t.Errorf("ReleaseOffscreenPages released = %d, want 9", released)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
