package uiapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
	"app.missu/core/pkg/netx"
	"app.missu/core/pkg/sources/comic"
	"app.missu/core/pkg/sources/missav"
	"app.missu/core/pkg/sources/novel"
	"app.missu/core/pkg/sources/video"
	"app.missu/core/pkg/store"
	"app.missu/core/pkg/syncdata"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/theme"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo/ui"
)

// --- 离线内存桩（零 Socket / 零外部进程 / 零真实网络） ---

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type stubVideoSource struct {
	meta contract.VideoSourceMeta

	mu        sync.Mutex
	failNext  bool
	lastPage  int
	lastQuery string
	lastFilt  map[string]string
	callCount int
}

func (s *stubVideoSource) Meta() contract.VideoSourceMeta { return s.meta }

func (s *stubVideoSource) GetVideos(_ context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lastPage = page
	s.lastQuery = ""
	s.lastFilt = cloneStringMap(filters)
	if s.failNext {
		return nil, contract.NewNetworkError(string(s.meta.ID), errors.New("offline stub failure"))
	}
	next := page + 1
	return &contract.VideoSourcePage{
		Items: []contract.VideoCardItem{
			{ID: "v1", Title: "离线测试影片 A", Duration: "42:10", Badge: "HD"},
		},
		NextPage: &next,
		FilterGroups: []contract.VideoFilterGroup{
			{
				ID:       "class",
				Title:    "类型",
				Selected: "all",
				Primary:  true,
				Options: []contract.VideoFilterOption{
					{ID: "all", Title: "全部分类"},
					{ID: "action", Title: "动作片"},
					{ID: "sci_fi", Title: "科幻片"},
				},
			},
		},
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (s *stubVideoSource) Search(_ context.Context, query string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lastPage = page
	s.lastQuery = query
	s.lastFilt = cloneStringMap(filters)
	if s.failNext {
		return nil, contract.NewNetworkError(string(s.meta.ID), errors.New("offline stub search failure"))
	}
	return &contract.VideoSourcePage{
		Items:      []contract.VideoCardItem{{ID: "sv1", Title: "搜索结果 " + query}},
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (s *stubVideoSource) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return s.Search(ctx, tag, page, filters)
}

func (s *stubVideoSource) GetDetail(_ context.Context, id string) (*contract.VideoSourceDetail, error) {
	return &contract.VideoSourceDetail{Source: s.meta.ID, ID: id, Title: "离线测试影片详情"}, nil
}

func (s *stubVideoSource) ResolveEpisode(_ context.Context, _ string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return &contract.VideoPlayback{URL: ep.PlaybackURL}, nil
}

func (s *stubVideoSource) snapshot() (calls int, filters map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callCount, cloneStringMap(s.lastFilt)
}

func (s *stubVideoSource) setFail(fail bool) {
	s.mu.Lock()
	s.failNext = fail
	s.mu.Unlock()
}

type stubNovelSource struct {
	meta contract.NovelSourceMeta

	mu        sync.Mutex
	failNext  bool
	lastFeed  contract.NovelFeed
	lastFilt  map[string]string
	callCount int
}

func (s *stubNovelSource) Meta() contract.NovelSourceMeta { return s.meta }

func (s *stubNovelSource) GetNovels(_ context.Context, feed contract.NovelFeed, page int, filters map[string]string) (*contract.NovelListPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lastFeed = feed
	s.lastFilt = cloneStringMap(filters)
	if s.failNext {
		return nil, contract.NewNetworkError(string(s.meta.ID), errors.New("offline novel failure"))
	}
	next := page + 1
	return &contract.NovelListPage{
		Items: []contract.NovelSummary{
			{ID: "n1", Title: "离线测试小说甲", Subtitle: "作者甲"},
		},
		NextPage: &next,
		FilterGroups: []contract.NovelFilterGroup{
			{
				ID:       "genre",
				Title:    "频道",
				Selected: "all",
				Options: []contract.NovelFilterOption{
					{ID: "all", Title: "全部频道"},
					{ID: "xuanhuan", Title: "玄幻奇幻"},
				},
			},
		},
	}, nil
}

func (s *stubNovelSource) Search(_ context.Context, query string, _ int, filters map[string]string) (*contract.NovelListPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lastFilt = cloneStringMap(filters)
	return &contract.NovelListPage{
		Items: []contract.NovelSummary{{ID: "sn1", Title: "小说搜索 " + query}},
	}, nil
}

func (s *stubNovelSource) GetDetail(_ context.Context, id string) (*contract.NovelDetail, error) {
	return &contract.NovelDetail{ID: id, Title: "离线测试小说详情"}, nil
}

func (s *stubNovelSource) GetChapter(_ context.Context, _, _ string) (*contract.NovelContent, error) {
	return &contract.NovelContent{Title: "第一章", Paragraphs: []string{"正文内容"}}, nil
}

func (s *stubNovelSource) snapshot() (calls int, feed contract.NovelFeed, filters map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callCount, s.lastFeed, cloneStringMap(s.lastFilt)
}

func (s *stubNovelSource) setFail(fail bool) {
	s.mu.Lock()
	s.failNext = fail
	s.mu.Unlock()
}

type stubComicSource struct {
	meta contract.ComicSourceMeta

	mu        sync.Mutex
	failNext  bool
	lastFeed  contract.ComicFeed
	lastFilt  map[string]string
	callCount int
}

func (s *stubComicSource) Meta() contract.ComicSourceMeta { return s.meta }

func (s *stubComicSource) GetComics(_ context.Context, feed contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	s.lastFeed = feed
	s.lastFilt = cloneStringMap(filters)
	if s.failNext {
		return nil, contract.NewNetworkError(string(s.meta.ID), errors.New("offline comic failure"))
	}
	next := page + 1
	return &contract.ComicListPage{
		Items: []contract.ComicSummary{
			{ID: "c1", Title: "离线测试漫画一", Subtitle: "第 12 话"},
		},
		NextPage: &next,
		FilterGroups: []contract.ComicFilterGroup{
			{
				ID:       "status",
				Title:    "连载状态",
				Selected: "all",
				Options: []contract.ComicFilterOption{
					{ID: "all", Title: "全部状态"},
					{ID: "completed", Title: "已完结"},
				},
			},
		},
	}, nil
}

func (s *stubComicSource) Search(_ context.Context, query string, _ int) (*contract.ComicListPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callCount++
	return &contract.ComicListPage{
		Items: []contract.ComicSummary{{ID: "sc1", Title: "漫画搜索 " + query}},
	}, nil
}

func (s *stubComicSource) GetDetail(_ context.Context, id string) (*contract.ComicDetail, error) {
	return &contract.ComicDetail{ID: id, Title: "离线测试漫画详情"}, nil
}

func (s *stubComicSource) GetChapterPages(_ context.Context, _, _ string) ([]contract.ComicImage, error) {
	return nil, nil
}

func (s *stubComicSource) snapshot() (calls int, feed contract.ComicFeed, filters map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callCount, s.lastFeed, cloneStringMap(s.lastFilt)
}

func (s *stubComicSource) setFail(fail bool) {
	s.mu.Lock()
	s.failNext = fail
	s.mu.Unlock()
}

type stubMissavTransport struct {
	mu       sync.Mutex
	failNext bool
	urls     []*url.URL
}

func (m *stubMissavTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	uCopy := *req.URL
	m.urls = append(m.urls, &uCopy)
	fail := m.failNext
	m.mu.Unlock()

	if fail {
		return nil, errors.New("offline missav stub failure")
	}

	// 返回可供 ParseVideoList / ParseListSort 解析的真实结构 HTML（含今日热门排序与下一页链接）
	body := `<!doctype html><html><body>
		<button><span>排序：今日浏览数</span><svg x-show="showDropdown !== 'sort'"></svg></button>
		<div x-show="showDropdown === 'sort'">
			<a href="https://missav.ai/cn/today-hot?sort=today_views">今日浏览数</a>
			<a href="https://missav.ai/cn/today-hot?sort=views">总浏览数</a>
		</div>
		<div class="thumbnail group">
			<a href="https://missav.ai/cn/abp-123">
				<img alt="离线测试影片 MissAV" data-src="" />
				<span class="right-1">1:02:30</span>
			</a>
			<div class="my-2 text-sm"><a href="https://missav.ai/cn/abp-123">离线测试影片 MissAV</a></div>
		</div>
		<nav><a href="https://missav.ai/cn/today-hot?page=2">2</a></nav>
	</body></html>`

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func (m *stubMissavTransport) lastURL() (int, *url.URL) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.urls) == 0 {
		return 0, nil
	}
	return len(m.urls), m.urls[len(m.urls)-1]
}

func (m *stubMissavTransport) setFail(fail bool) {
	m.mu.Lock()
	m.failNext = fail
	m.mu.Unlock()
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

type offlineStubs struct {
	missav *stubMissavTransport
	video  *stubVideoSource
	novel  *stubNovelSource
	comic  *stubComicSource
	kalam  *stubComicSource
}

// newOfflineTestApp 构建零 Socket（不调用 eng.Start）、零外部进程、全内存桩的离线测试 App。
func newOfflineTestApp(t *testing.T) (*App, *engine.Engine, *offlineStubs) {
	t.Helper()
	tmp := t.TempDir()
	paths := platform.NewPaths(tmp, "", "")
	if err := paths.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	litDB := createTestLiteratureDB(t)
	artJSON := createTestArticlesJSON(t)

	eng, err := engine.New(engine.Options{
		DataDir:              paths.DataDir(),
		LiteratureCoreDBPath: litDB,
		ArticlesJSONPath:     artJSON,
		DisableUTLS:          true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	// NOTE: 故意不调用 eng.Start()，保证测试期间零回环端口监听、零 Socket。
	t.Cleanup(func() { _ = eng.Close() })

	missavTr := &stubMissavTransport{}
	missavClient := netx.NewMissavHTTPClient(netx.MissavClientOptions{
		HTTPClient: &http.Client{Transport: missavTr},
		Config:     eng.Config,
	})
	eng.Missav = missav.NewAPI(missav.APIOptions{Client: missavClient})

	baofengMeta, _ := contract.VideoSourceByID(contract.VideoSourceBaofeng)
	videoStub := &stubVideoSource{meta: baofengMeta}
	videoSources := []contract.VideoSourceAPI{videoStub}
	for _, m := range contract.AllVideoSources {
		if m.ID == contract.VideoSourceBaofeng || m.ID == contract.VideoSourceMissAV {
			continue
		}
		videoSources = append(videoSources, &stubVideoSource{meta: m})
	}
	eng.Videos = video.NewRepositoryWithSources(videoSources)

	banMeta, _ := contract.NovelSourceByID(contract.NovelSourceBanshanren)
	novelStub := &stubNovelSource{meta: banMeta}
	novelSources := []contract.NovelSourceAPI{novelStub}
	for _, m := range contract.AllNovelSources {
		if m.ID == contract.NovelSourceBanshanren {
			continue
		}
		novelSources = append(novelSources, &stubNovelSource{meta: m})
	}
	eng.Novels = novel.NewRepositoryWithSources(novelSources...)

	copyMeta, _ := contract.ComicSourceByID(contract.ComicSourceCopy)
	kalamMeta, _ := contract.ComicSourceByID(contract.ComicSourceKalam)
	comicStub := &stubComicSource{meta: copyMeta}
	kalamStub := &stubComicSource{meta: kalamMeta}
	comicSources := []contract.ComicSourceAPI{comicStub, kalamStub}
	for _, m := range contract.AllComicSources {
		if m.ID == contract.ComicSourceCopy || m.ID == contract.ComicSourceKalam {
			continue
		}
		comicSources = append(comicSources, &stubComicSource{meta: m})
	}
	eng.Comics = comic.NewRepository(comicSources)

	app := New(eng, paths, resources.IconPNG)
	app.UpdateSettingsForTest(func(st *store.AppSettings) {
		st.AppLanguage = "ZH_HANS"
		st.ThemeMode = string(theme.ThemeModeLight)
		st.ColorSource = string(theme.ColorSourceBrand)
		st.PureBlack = false
	})

	return app, eng, &offlineStubs{
		missav: missavTr,
		video:  videoStub,
		novel:  novelStub,
		comic:  comicStub,
		kalam:  kalamStub,
	}
}

func pumpUntil(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(8 * time.Millisecond)
	}
	tt.Frame()
	if !cond() {
		t.Fatalf("timed out waiting for %s; visible texts=%v", desc, tt.Texts())
	}
}

// findMineRightPaneHeader 定位「我的」右侧内容区页头标题的精确坐标（跳过左侧导航轨与菜单区，并与 tt.Find 交叉校验）。
func findMineRightPaneHeader(t *testing.T, tt *ui.Tester, title string) ui.Rect {
	t.Helper()
	// 先确认 tt.Find 能在当前视图树中解析到目标文案
	if _, ok := tt.Find(title); !ok {
		t.Fatalf("tt.Find(%q) returned false; texts=%v", title, tt.Texts())
	}
	// 在无障碍树中定位右侧内容区（X >= 460，跳过 200px NavigationRail + 260px Mine 左侧菜单）且位于顶栏下方（Y >= 44）的标题节点
	var matches []ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == title && !a.Offscreen && a.Bounds.W > 0 && a.Bounds.H > 0 && a.Bounds.X >= 460 && a.Bounds.Y >= 44 {
			matches = append(matches, a.Bounds)
		}
	}
	if len(matches) == 0 {
		t.Fatalf("right-pane header %q not found in AccessAll() at X>=460, Y>=44", title)
	}
	// 取最靠上的页头标题
	best := matches[0]
	for _, r := range matches[1:] {
		if r.Y < best.Y {
			best = r
		}
	}
	return best
}

func saveAndVerifyOffscreenPNG(t *testing.T, tt *ui.Tester, outDir, filename string) string {
	t.Helper()
	tt.Frame()
	tt.Frame()
	img := tt.Image()
	if img == nil {
		t.Fatalf("tt.Image() returned nil for %s", filename)
	}
	bounds := img.Bounds()
	if bounds.Dx() != 1280 || bounds.Dy() != 840 {
		t.Fatalf("%s image size = %dx%d, want 1280x840", filename, bounds.Dx(), bounds.Dy())
	}
	if !imageHasVisualContent(img) {
		t.Fatalf("%s rendered blank/uniform frame", filename)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode(%s): %v", filename, err)
	}
	if buf.Len() < 1024 {
		t.Fatalf("%s PNG unexpectedly small: %d bytes", filename, buf.Len())
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("png.DecodeConfig(%s): %v", filename, err)
	} else if cfg.Width != 1280 || cfg.Height != 840 {
		t.Fatalf("%s decoded PNG size = %dx%d, want 1280x840", filename, cfg.Width, cfg.Height)
	}

	outPath := filepath.Join(outDir, filename)
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", outPath, err)
	}
	t.Logf("offscreen snapshot saved: %s (%d bytes)", outPath, buf.Len())
	return outPath
}

func imageHasVisualContent(img *image.RGBA) bool {
	b := img.Bounds()
	colors := make(map[uint32]struct{}, 64)
	for y := b.Min.Y; y < b.Max.Y; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			off := img.PixOffset(x, y)
			c := uint32(img.Pix[off])<<24 | uint32(img.Pix[off+1])<<16 | uint32(img.Pix[off+2])<<8 | uint32(img.Pix[off+3])
			colors[c] = struct{}{}
			if len(colors) >= 12 {
				return true
			}
		}
	}
	return len(colors) >= 12
}

func TestMineHeaderAlignmentAndOffscreenVisualQA(t *testing.T) {
	app, eng, stubs := newOfflineTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// =========================================================================
	// 1. 数学断言：「我的」5 个右侧子页标题的 Y / X 坐标完全一致（误差 <= 0.5px）
	// =========================================================================
	app.NavigateForTest(Route{Kind: RouteMine})
	tt.Frame()

	mineSections := []struct {
		secID    string
		titleKey string
	}{
		{"settings", "settings_title"},
		{"stats", "usage_title"},
		{"favorites", "saved_title"},
		{"history", "history_title"},
		{"missav_account", "account_title"},
	}

	var refTitle string
	var refRect ui.Rect
	for i, ms := range mineSections {
		app.mineSection.Set(ms.secID)
		if ms.secID == "favorites" || ms.secID == "history" {
			app.libTab.Set(ms.secID)
			app.bumpLibrary()
		}
		tt.Frame()
		tt.Frame()

		title := i18n.T(i18n.LangZhHans, ms.titleKey)
		rect := findMineRightPaneHeader(t, tt, title)
		t.Logf("Mine[%s] header %q rect=(X=%.2f, Y=%.2f, W=%.2f, H=%.2f)", ms.secID, title, rect.X, rect.Y, rect.W, rect.H)

		if i == 0 {
			refTitle = title
			refRect = rect
			continue
		}
		dy := math.Abs(float64(rect.Y - refRect.Y))
		dx := math.Abs(float64(rect.X - refRect.X))
		if dy > 0.5 {
			t.Errorf("Mine[%s] header %q Y=%.2f differs from %q Y=%.2f (dy=%.2f > 0.5px)", ms.secID, title, rect.Y, refTitle, refRect.Y, dy)
		}
		if dx > 0.5 {
			t.Errorf("Mine[%s] header %q X=%.2f differs from %q X=%.2f (dx=%.2f > 0.5px)", ms.secID, title, rect.X, refTitle, refRect.X, dx)
		}
	}

	// =========================================================================
	// 2. 验证 missavCurrentPath 规范路径口径
	// =========================================================================
	pathCases := []struct {
		sec, custom string
		inSearch    bool
		q           string
		want        string
	}{
		{"hot", "", false, "", "/today-hot"},
		{"new", "", false, "", "/new"},
		{"release", "", false, "", "/release"},
		{"uncensored", "", false, "", "/uncensored-leak"},
		{"custom", "/genres/VR", false, "", "/genres/VR"},
		{"hot", "", true, "abp", "/search"},
	}
	for _, tc := range pathCases {
		if got := missavCurrentPath(tc.sec, tc.custom, tc.inSearch, tc.q); got != tc.want {
			t.Errorf("missavCurrentPath(%q,%q,%v,%q) = %q, want %q", tc.sec, tc.custom, tc.inSearch, tc.q, got, tc.want)
		}
	}

	// =========================================================================
	// 3. 验证筛选与排序记忆在重新挂载 VideoBrowse / NovelBrowse / ComicBrowse 后完整恢复
	//    并验证分页按钮在错误态/空态下永不残留
	// =========================================================================

	// 3a. MissAV: 默认排序学习 + Tune 排序/筛选持久化 + 重挂恢复 + 错误态隐藏下一页
	app.NavigateForTest(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAdult)})
	pumpUntil(t, tt, "missav initial page load", func() bool {
		return tt.HasText("abp-123")
	})
	if learned, ok, err := eng.Store.GetListSort("/today-hot"); err != nil || !ok || learned != contract.SortTodayViews {
		t.Fatalf("expected learned default sort=%q for /today-hot, got=(%q, ok=%v, err=%v)", contract.SortTodayViews, learned, ok, err)
	}
	nextPageLabel := fmt.Sprintf("%s (2)", i18n.T(i18n.LangZhHans, "novel_next_page"))
	if !tt.HasText(nextPageLabel) {
		t.Fatalf("expected pagination button %q on valid MissAV page 1", nextPageLabel)
	}

	// 打开 Tune 抽屉修改排序与筛选并持久化
	if err := tt.Click(i18n.T(i18n.LangZhHans, "video_filter")); err != nil {
		t.Fatalf("click Tune button: %v", err)
	}
	tt.Frame()
	if err := tt.Click(i18n.T(i18n.LangZhHans, "list_sort_views")); err != nil {
		t.Fatalf("click MissAV sort views: %v", err)
	}
	pumpUntil(t, tt, "missav sort persisted", func() bool {
		q, err := eng.Store.GetListQuery("/today-hot")
		return err == nil && q.Sort == contract.SortViews
	})
	if err := tt.Click(i18n.T(i18n.LangZhHans, "video_filter")); err != nil {
		t.Fatalf("reopen Tune button: %v", err)
	}
	tt.Frame()
	if err := tt.Click(i18n.T(i18n.LangZhHans, "list_filter_chinese_subtitle")); err != nil {
		t.Fatalf("click MissAV filter chinese-subtitle: %v", err)
	}
	pumpUntil(t, tt, "missav filter persisted", func() bool {
		q, err := eng.Store.GetListQuery("/today-hot")
		return err == nil && q.Sort == contract.SortViews && q.Filter == contract.FilterChineseSubtitle
	})

	// 离开并重新挂载 Adult VideoBrowse，确认自动恢复已保存排序与筛选
	callsBefore, _ := stubs.missav.lastURL()
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAdult)})
	pumpUntil(t, tt, "missav remount fetch", func() bool {
		n, _ := stubs.missav.lastURL()
		return n > callsBefore && tt.HasText("abp-123")
	})
	_, remountURL := stubs.missav.lastURL()
	if remountURL == nil || remountURL.Query().Get("sort") != string(contract.SortViews) || remountURL.Query().Get("filters") != string(contract.FilterChineseSubtitle) {
		t.Fatalf("MissAV remount did not restore persisted sort/filter: url=%v", remountURL)
	}

	// 触发错误态，验证下一页按钮绝不显示
	stubs.missav.setFail(true)
	if err := tt.Click(app.missavSectionLabel("new")); err != nil {
		t.Fatalf("click MissAV new section: %v", err)
	}
	pumpUntil(t, tt, "missav error state", func() bool {
		return tt.HasText(i18n.T(i18n.LangZhHans, "common_retry"))
	})
	if tt.HasText(nextPageLabel) {
		t.Fatalf("pagination button %q must NOT appear during MissAV error state", nextPageLabel)
	}
	stubs.missav.setFail(false)

	// 3b. 非 MissAV 视频源（影视剧集）：L4 筛选记忆与重挂恢复 + 错误态隐藏下一页
	app.NavigateForTest(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryMoviesTV)})
	pumpUntil(t, tt, "movies_tv initial load", func() bool {
		return tt.HasText("动作片")
	})
	if err := tt.Click("动作片"); err != nil {
		t.Fatalf("click video filter 动作片: %v", err)
	}
	pumpUntil(t, tt, "video filter persisted", func() bool {
		saved, err := eng.Store.GetVideoFilters(contract.VideoSourceBaofeng, store.VideoFilterScopeBrowse)
		return err == nil && saved["class"] == "action"
	})

	vCallsBefore, _ := stubs.video.snapshot()
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryMoviesTV)})
	pumpUntil(t, tt, "movies_tv remount fetch", func() bool {
		c, _ := stubs.video.snapshot()
		return c > vCallsBefore && tt.HasText("离线测试影片 A")
	})
	_, vRestored := stubs.video.snapshot()
	if vRestored["class"] != "action" {
		t.Fatalf("non-MissAV VideoBrowse remount did not restore filter: got=%v", vRestored)
	}

	// 3c. NovelBrowse：feed 与每源 filters 持久化、重挂恢复与错误态分页隐藏
	app.NavigateForTest(Route{Kind: RouteNovelBrowse})
	pumpUntil(t, tt, "novel initial load", func() bool {
		return tt.HasText("玄幻奇幻")
	})
	if err := tt.Click(i18n.T(i18n.LangZhHans, "list_filter_all")); err != nil {
		t.Fatalf("click novel latest (banshanren=all): %v", err)
	}
	pumpUntil(t, tt, "novel feed persisted", func() bool {
		v, ok, err := eng.Store.GetKV(store.NamespaceNovelSource, "feed_"+string(contract.NovelSourceBanshanren))
		return err == nil && ok && v == string(contract.NovelFeedLatest)
	})
	if err := tt.Click("玄幻奇幻"); err != nil {
		t.Fatalf("click novel genre filter: %v", err)
	}
	pumpUntil(t, tt, "novel filter persisted", func() bool {
		var saved map[string]string
		ok, err := eng.Store.GetJSON(store.NamespaceNovelSource, "filters_"+string(contract.NovelSourceBanshanren), &saved)
		return err == nil && ok && saved["genre"] == "xuanhuan"
	})

	nCallsBefore, _, _ := stubs.novel.snapshot()
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteNovelBrowse})
	pumpUntil(t, tt, "novel remount fetch", func() bool {
		c, _, _ := stubs.novel.snapshot()
		return c > nCallsBefore && tt.HasText("离线测试小说甲")
	})
	_, nFeed, nFilt := stubs.novel.snapshot()
	if nFeed != contract.NovelFeedLatest || nFilt["genre"] != "xuanhuan" {
		t.Fatalf("NovelBrowse remount did not restore feed/filters: feed=%q filters=%v", nFeed, nFilt)
	}

	stubs.novel.setFail(true)
	if err := tt.Click(i18n.T(i18n.LangZhHans, "comic_popular")); err != nil {
		t.Fatalf("click novel popular to trigger error: %v", err)
	}
	pumpUntil(t, tt, "novel error state", func() bool {
		return tt.HasText(i18n.T(i18n.LangZhHans, "common_retry"))
	})
	if tt.HasText(nextPageLabel) {
		t.Fatalf("pagination button %q must NOT appear during NovelBrowse error state", nextPageLabel)
	}
	stubs.novel.setFail(false)

	// 3d. ComicBrowse：feed、filters 与 kalam_cat 持久化、重挂恢复与错误态分页隐藏
	app.NavigateForTest(Route{Kind: RouteComicBrowse})
	pumpUntil(t, tt, "comic initial load", func() bool {
		return tt.HasText("离线测试漫画一")
	})
	if err := tt.Click(i18n.T(i18n.LangZhHans, "comic_latest")); err != nil {
		t.Fatalf("click comic latest: %v", err)
	}
	pumpUntil(t, tt, "comic feed persisted", func() bool {
		v, ok, err := eng.Store.GetKV(store.NamespaceComicSource, "feed_"+string(contract.ComicSourceCopy))
		return err == nil && ok && v == string(contract.ComicFeedLatest)
	})
	if err := tt.Click(i18n.T(i18n.LangZhHans, "video_filter")); err != nil {
		t.Fatalf("click comic Tune: %v", err)
	}
	tt.Frame()
	if err := tt.Click("已完结"); err != nil {
		t.Fatalf("click comic filter 已完结: %v", err)
	}
	pumpUntil(t, tt, "comic filter persisted", func() bool {
		var saved map[string]string
		ok, err := eng.Store.GetJSON(store.NamespaceComicSource, "filters_"+string(contract.ComicSourceCopy), &saved)
		return err == nil && ok && saved["status"] == "completed"
	})

	cCallsBefore, _, _ := stubs.comic.snapshot()
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteComicBrowse})
	pumpUntil(t, tt, "comic remount fetch", func() bool {
		c, _, _ := stubs.comic.snapshot()
		return c > cCallsBefore && tt.HasText("离线测试漫画一")
	})
	_, cFeed, cFilt := stubs.comic.snapshot()
	if cFeed != contract.ComicFeedLatest || cFilt["status"] != "completed" {
		t.Fatalf("ComicBrowse remount did not restore feed/filters: feed=%q filters=%v", cFeed, cFilt)
	}

	// 验证卡拉漫画分类 kalam_cat 持久化与重挂恢复
	_ = eng.Store.SetComicSource(string(contract.ComicSourceKalam))
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteComicBrowse})
	pumpUntil(t, tt, "kalam comic load", func() bool {
		return tt.HasText(i18n.T(i18n.LangZhHans, "comic_category_korean"))
	})
	if err := tt.Click(i18n.T(i18n.LangZhHans, "comic_category_korean")); err != nil {
		t.Fatalf("click kalam korean category: %v", err)
	}
	pumpUntil(t, tt, "kalam_cat persisted", func() bool {
		v, ok, err := eng.Store.GetKV(store.NamespaceComicSource, "kalam_cat")
		return err == nil && ok && v == "Kc"
	})

	kCallsBefore, _, _ := stubs.kalam.snapshot()
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	app.NavigateForTest(Route{Kind: RouteComicBrowse})
	pumpUntil(t, tt, "kalam remount fetch", func() bool {
		c, _, _ := stubs.kalam.snapshot()
		return c > kCallsBefore && tt.HasText("离线测试漫画一")
	})
	_, _, kFilt := stubs.kalam.snapshot()
	if kFilt["category"] != "Kc" {
		t.Fatalf("Kalam remount did not restore kalam_cat: got=%v", kFilt)
	}

	stubs.kalam.setFail(true)
	if err := tt.Click(i18n.T(i18n.LangZhHans, "comic_category_japanese")); err != nil {
		t.Fatalf("click kalam japanese to trigger error: %v", err)
	}
	pumpUntil(t, tt, "comic error state", func() bool {
		return tt.HasText(i18n.T(i18n.LangZhHans, "common_retry"))
	})
	if tt.HasText(nextPageLabel) {
		t.Fatalf("pagination button %q must NOT appear during ComicBrowse error state", nextPageLabel)
	}
	stubs.kalam.setFail(false)

	// =========================================================================
	// 4. 纯进程内离屏 PNG 快照渲染（零系统窗口，仅在 MISSU_RENDER_SNAPSHOTS=1 时落盘）
	// =========================================================================
	if os.Getenv("MISSU_RENDER_SNAPSHOTS") == "1" {
		outDir, err := filepath.Abs(filepath.Join("..", "..", "..", ".local", "qa-screenshots"))
		if err != nil {
			t.Fatalf("resolve snapshot dir: %v", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatalf("mkdir snapshot dir: %v", err)
		}

		// Home Light
		app.UpdateSettingsForTest(func(st *store.AppSettings) {
			st.ThemeMode = string(theme.ThemeModeLight)
		})
		app.NavigateForTest(Route{Kind: RouteHome})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-home-light.png")

		// Home Dark
		app.UpdateSettingsForTest(func(st *store.AppSettings) {
			st.ThemeMode = string(theme.ThemeModeDark)
		})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-home-dark.png")

		// Explore Dark
		app.NavigateForTest(Route{Kind: RouteExplore})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-explore-dark.png")

		// Explore Light
		app.UpdateSettingsForTest(func(st *store.AppSettings) {
			st.ThemeMode = string(theme.ThemeModeLight)
		})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-explore-light.png")

		// Mine Favorites
		app.mineSection.Set("favorites")
		app.libTab.Set("favorites")
		app.bumpLibrary()
		app.NavigateForTest(Route{Kind: RouteMine})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-mine-favorites.png")

		// Mine Settings
		app.mineSection.Set("settings")
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-mine-settings.png")

		// Literature (同步预载静夜思，保证双栏排版完整)
		if page, err := eng.Literature.List(bgCtx(), "", "", "李白", nil, false, 0, 50); err == nil && len(page.Items) > 0 {
			if work, err := eng.Literature.GetByID(bgCtx(), page.Items[0].ID); err == nil && work != nil {
				app.litItems.Set(page.Items)
				app.litSelectedID.Set(work.ID)
				app.litSelected.Set(work)
			}
		}
		app.NavigateForTest(Route{Kind: RouteLiterature})
		saveAndVerifyOffscreenPNG(t, tt, outDir, "offscreen-literature.png")
	}

	assertNoReactiveLeaks(t, tt)
}

func TestStartupTabAndDataSyncSettingsUI(t *testing.T) {
	// 1. 验证 StartupTab == "EXPLORE" 冷启动直接落在 RouteExplore
	t.Run("StartupTabExplore", func(t *testing.T) {
		tmp := t.TempDir()
		paths := platform.NewPaths(tmp, "", "")
		if err := paths.EnsureDirs(); err != nil {
			t.Fatal(err)
		}
		eng, err := engine.New(engine.Options{
			DataDir:              paths.DataDir(),
			LiteratureCoreDBPath: createTestLiteratureDB(t),
			ArticlesJSONPath:     createTestArticlesJSON(t),
			DisableUTLS:          true,
		})
		if err != nil {
			t.Fatalf("engine.New: %v", err)
		}
		defer eng.Close()

		st := store.DefaultSettings()
		st.AppLanguage = "ZH_HANS"
		st.StartupTab = "EXPLORE"
		if err := eng.Store.SetSettings(st); err != nil {
			t.Fatalf("SetSettings: %v", err)
		}

		app := New(eng, paths, resources.IconPNG)
		if got := app.activeTab.Peek(); got != RouteExplore {
			t.Fatalf("activeTab = %v, want RouteExplore", got)
		}
		if stack := app.routeStack.Peek(); len(stack) != 1 || stack[0].Kind != RouteExplore {
			t.Fatalf("routeStack = %+v, want single RouteExplore", stack)
		}

		tt := ui.NewTester(app.View, 1280, 840)
		defer tt.Close()
		if !tt.HasText(i18n.T(i18n.LangZhHans, "explore_subtitle")) {
			t.Fatalf("expected Explore view on startup, texts=%v", tt.Texts())
		}
		assertNoReactiveLeaks(t, tt)
	})

	// 2. 验证 StartupTab == "HOME" / 默认值冷启动落在 RouteHome
	t.Run("StartupTabHomeAndDefault", func(t *testing.T) {
		for _, startupTab := range []string{"", "HOME"} {
			tmp := t.TempDir()
			paths := platform.NewPaths(tmp, "", "")
			if err := paths.EnsureDirs(); err != nil {
				t.Fatal(err)
			}
			eng, err := engine.New(engine.Options{
				DataDir:              paths.DataDir(),
				LiteratureCoreDBPath: createTestLiteratureDB(t),
				ArticlesJSONPath:     createTestArticlesJSON(t),
				DisableUTLS:          true,
			})
			if err != nil {
				t.Fatalf("engine.New: %v", err)
			}
			st := store.DefaultSettings()
			st.AppLanguage = "ZH_HANS"
			st.StartupTab = startupTab
			if err := eng.Store.SetSettings(st); err != nil {
				_ = eng.Close()
				t.Fatalf("SetSettings: %v", err)
			}

			app := New(eng, paths, resources.IconPNG)
			if got := app.activeTab.Peek(); got != RouteHome {
				_ = eng.Close()
				t.Fatalf("StartupTab=%q: activeTab = %v, want RouteHome", startupTab, got)
			}
			if stack := app.routeStack.Peek(); len(stack) != 1 || stack[0].Kind != RouteHome {
				_ = eng.Close()
				t.Fatalf("StartupTab=%q: routeStack = %+v, want single RouteHome", startupTab, stack)
			}

			tt := ui.NewTester(app.View, 1280, 840)
			if !tt.HasText(i18n.T(i18n.LangZhHans, "support_title")) {
				tt.Close()
				_ = eng.Close()
				t.Fatalf("StartupTab=%q: expected Home view on startup", startupTab)
			}
			assertNoReactiveLeaks(t, tt)
			tt.Close()
			_ = eng.Close()
		}
	})

	// 3. 验证设置页启动页卡片 + 数据与同步卡片渲染、交互与零响应式泄漏
	t.Run("SettingsStartupAndDataSyncCards", func(t *testing.T) {
		app, eng, _ := newOfflineTestApp(t)
		tt := ui.NewTester(app.View, 1280, 840)
		defer tt.Close()

		app.NavigateForTest(Route{Kind: RouteMine})
		app.mineSection.Set("settings")
		tt.Frame()
		tt.Frame()

		requiredKeys := []string{
			"settings_startup_tab",
			"settings_startup_tab_note",
			"settings_data_sync",
			"settings_data_sync_note",
			"sync_local_backup",
			"sync_export",
			"sync_import",
			"sync_lan_title",
			"sync_lan_note",
			"sync_lan_idle",
			"sync_lan_start_host",
			"sync_lan_auto_listen",
			"sync_scope_title",
			"sync_scope_library",
			"sync_scope_usage",
			"sync_scope_preferences",
		}
		for _, k := range requiredKeys {
			want := i18n.T(i18n.LangZhHans, k)
			if !tt.HasText(want) {
				t.Errorf("Settings missing localized text for %q (%q)", k, want)
			}
		}
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "%[1]") {
				t.Errorf("Settings contains unexpanded format placeholder: %q", txt)
			}
		}

		// 验证本地备份导出/导入往返以及无效文件错误处理
		backupPath := filepath.Join(t.TempDir(), "missu-backup-test.json")
		if _, err := app.exportBackupToFile(backupPath); err != nil {
			t.Fatalf("exportBackupToFile: %v", err)
		}
		if _, _, err := app.importBackupFromFile(backupPath); err != nil {
			t.Fatalf("importBackupFromFile: %v", err)
		}
		badPath := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(badPath, []byte("{not-json"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := app.importBackupFromFile(badPath); !contract.HasCode(err, contract.ErrInvalidArgument) {
			t.Fatalf("expected ErrInvalidArgument for corrupt backup, got: %v", err)
		}

		// 验证局域网同步开启态显示配对码、局域网地址、停止按钮与上次同步摘要
		app.syncLANStatus.Set(syncdata.LANHostStatus{
			Running:    true,
			DeviceName: "Test-Desktop",
			Port:       47830,
			Addresses:  []string{"192.168.1.5:47830"},
			PairCode:   "482910",
			Scope:      syncdata.DefaultSyncScope(),
			LastSyncAt: time.Date(2026, 12, 26, 14, 30, 0, 0, time.Local).UnixMilli(),
		})
		tt.Frame()
		for _, k := range []string{"sync_lan_hosting", "sync_lan_pair_code", "sync_lan_address_label", "sync_lan_stop_host", "sync_lan_refresh_code"} {
			want := i18n.T(i18n.LangZhHans, k)
			if !tt.HasText(want) {
				t.Errorf("Hosting state missing %q (%q)", k, want)
			}
		}
		if !tt.HasText("482 910") {
			t.Errorf("Hosting state missing formatted 6-digit pair code")
		}
		wantLastSync := i18n.T(i18n.LangZhHans, "sync_lan_last_sync", "2026-12-26 14:30") + " · " + i18n.T(i18n.LangZhHans, "sync_lan_up_to_date")
		if !tt.HasText(wantLastSync) {
			t.Errorf("Hosting state missing last sync text %q", wantLastSync)
		}

		// 切换 StartupTab 并校验持久化
		app.UpdateSettingsForTest(func(st *store.AppSettings) {
			st.StartupTab = "EXPLORE"
		})
		tt.Frame()
		if persisted, err := eng.Store.GetSettings(); err != nil || persisted.StartupTab != "EXPLORE" {
			t.Fatalf("persisted StartupTab = %q (err=%v), want EXPLORE", persisted.StartupTab, err)
		}

		assertNoReactiveLeaks(t, tt)
	})
}
