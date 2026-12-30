package uiapp

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/sources/comic"
	"app.missu/core/pkg/sources/novel"
	"app.missu/core/pkg/sources/video"
	"app.missu/desktop/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestRouteLocationEncodeDecodeRoundTrip(t *testing.T) {
	cases := []Route{
		{Kind: RouteHome, Tab: RouteHome},
		{Kind: RouteExplore, Tab: RouteExplore},
		{Kind: RouteMine, Tab: RouteMine},
		{
			Kind:       RouteVideoBrowse,
			Tab:        RouteExplore,
			Category:   string(contract.VideoCategoryAdult),
			SourceID:   string(contract.VideoSourceMissAV),
			Title:      "中文标签 / 分类",
			ListPath:   "/genres/VR",
			ListSort:   string(contract.SortMonthlyViews),
			ListFilter: string(contract.FilterChineseSubtitle),
		},
		{
			Kind:      RouteComicReader,
			Tab:       RouteExplore,
			SourceID:  string(contract.ComicSourceCopy),
			ItemID:    "book/123/../456",
			ChapterID: "ch/01?raw=1",
			Page:      7,
			Title:     "测试漫画",
		},
		{
			Kind:      RouteNovelReader,
			Tab:       RouteMine,
			SourceID:  string(contract.NovelSourceBanshanren),
			ItemID:    "novel/99",
			ChapterID: "part-2",
			Paragraph: 15,
			Title:     "测试小说",
		},
		{
			Kind:   RouteVideoLibrary,
			Tab:    RouteExplore,
			SubTab: "playlists",
		},
	}

	for _, want := range cases {
		loc := encodeRouteLocation(want)
		got := decodeRouteLocation(loc)
		if got != want {
			t.Fatalf("roundtrip mismatch for %+v:\nloc = %q\ngot = %+v", want, loc, got)
		}
	}

	// 验证同大类下「常规浏览」与「下钻标签/女优列表」映射到不同 Path，保证 Keep-Alive 互相隔离
	plainLoc := encodeRouteLocation(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAdult)})
	scopedLoc := encodeRouteLocation(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAdult), ListPath: "/genres/VR"})
	plainPath, _, _ := strings.Cut(plainLoc, "?")
	scopedPath, _, _ := strings.Cut(scopedLoc, "?")
	if plainPath == scopedPath {
		t.Fatalf("expected distinct Keep-Alive paths for plain (%q) vs scoped (%q)", plainPath, scopedPath)
	}
}

func TestBrowserStyleBackForwardNavigation(t *testing.T) {
	app, _ := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 初始落在首页，不可后退、不可前进
	if app.canGoBackPeek() || app.canGoForwardPeek() {
		t.Fatalf("initial history should not allow back or forward")
	}

	// 首页 -> 探索 -> 诗文 -> 切一级页签「我的」
	app.switchTopTab(RouteExplore)
	tt.Frame()
	app.pushRoute(Route{Kind: RouteLiterature})
	tt.Frame()
	app.switchTopTab(RouteMine)
	tt.Frame()

	if got := app.peekCurrentRoute().Kind; got != RouteMine {
		t.Fatalf("current = %v, want RouteMine", got)
	}
	if got := app.activeTab.Peek(); got != RouteMine {
		t.Fatalf("activeTab = %v, want RouteMine", got)
	}
	if !app.canGoBackPeek() || app.canGoForwardPeek() {
		t.Fatalf("expected canGoBack=true canGoForward=false at history tail")
	}

	// 1. Alt+Left 后退：回到诗文，且左侧导航轨归属同步恢复为 RouteExplore
	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteLiterature {
		t.Fatalf("after Alt+Left current = %v, want RouteLiterature", got)
	}
	if got := app.activeTab.Peek(); got != RouteExplore {
		t.Fatalf("after Alt+Left activeTab = %v, want RouteExplore", got)
	}
	if !app.canGoForwardPeek() {
		t.Fatalf("expected canGoForward=true after Alt+Left")
	}

	// 2. 鼠标后退侧键（ui.KeyBack）继续退回探索
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteExplore {
		t.Fatalf("after KeyBack current = %v, want RouteExplore", got)
	}

	// 3. 模态弹窗开启时，鼠标侧键 / Alt+Left 必须被拦截，不能误切底层页面
	app.shortcutsOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteExplore {
		t.Fatalf("KeyBack should be blocked while modal open, got %v", got)
	}
	app.shortcutsOpen.Set(false)
	tt.Frame()

	// 4. 鼠标前进侧键（ui.KeyForward）与 Alt+Right 依次前进回诗文和「我的」
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteLiterature {
		t.Fatalf("after KeyForward current = %v, want RouteLiterature", got)
	}
	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteMine {
		t.Fatalf("after Alt+Right current = %v, want RouteMine", got)
	}
	if app.canGoForwardPeek() {
		t.Fatalf("expected canGoForward=false at history tail")
	}

	// 5. 右键历史菜单多步后退（跳 2 步直达探索）
	backItems := app.historyEntriesInDirection(-1, 15)
	if len(backItems) != 3 {
		t.Fatalf("back history entries = %d, want 3", len(backItems))
	}
	app.goHistory(-2)
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteExplore {
		t.Fatalf("after goHistory(-2) current = %v, want RouteExplore", got)
	}
	if !app.canGoForwardPeek() {
		t.Fatalf("expected canGoForward=true after multi-step back")
	}

	// 6. 在历史中间节点推入新页面（UsageStats），未来历史（诗文/我的）应被截断
	app.pushRoute(Route{Kind: RouteUsageStats})
	tt.Frame()
	if got := app.peekCurrentRoute().Kind; got != RouteUsageStats {
		t.Fatalf("after pushRoute current = %v, want RouteUsageStats", got)
	}
	if app.canGoForwardPeek() {
		t.Fatalf("expected forward history truncated after branching navigation")
	}

	assertNoReactiveLeaks(t, tt)
}

type countingComicSource struct {
	stubComicSource
	detailCalls atomic.Int32
}

func (s *countingComicSource) GetDetail(_ context.Context, id string) (*contract.ComicDetail, error) {
	s.detailCalls.Add(1)
	return &contract.ComicDetail{
		ID:    id,
		Title: "离线保活测试漫画",
		Chapters: []contract.ComicChapter{
			{ID: "ch-1", Title: "第 1 话"},
			{ID: "ch-2", Title: "第 2 话"},
		},
	}, nil
}

type countingNovelSource struct {
	stubNovelSource
	detailCalls atomic.Int32
}

func (s *countingNovelSource) GetDetail(_ context.Context, id string) (*contract.NovelDetail, error) {
	s.detailCalls.Add(1)
	return &contract.NovelDetail{
		ID:    id,
		Title: "离线保活测试小说",
		Chapters: []contract.NovelChapter{
			{ID: "nch-1", Title: "第一章"},
			{ID: "nch-2", Title: "第二章"},
		},
	}, nil
}

func TestBackFromDetailAvoidsReloadAcrossBrowseViews(t *testing.T) {
	app, eng := newTestApp(t)

	baofengMeta, _ := contract.VideoSourceByID(contract.VideoSourceBaofeng)
	videoStub := &stubVideoSource{meta: baofengMeta}
	eng.Videos = video.NewRepositoryWithSources([]contract.VideoSourceAPI{videoStub})
	_ = eng.Store.SetVideoSource(contract.VideoCategoryMoviesTV, contract.VideoSourceBaofeng)

	copyMeta, _ := contract.ComicSourceByID(contract.ComicSourceCopy)
	comicStub := &countingComicSource{
		stubComicSource: stubComicSource{meta: copyMeta},
	}
	eng.Comics = comic.NewRepository([]contract.ComicSourceAPI{comicStub})
	_ = eng.Store.SetComicSource(string(contract.ComicSourceCopy))

	banMeta, _ := contract.NovelSourceByID(contract.NovelSourceBanshanren)
	novelStub := &countingNovelSource{
		stubNovelSource: stubNovelSource{meta: banMeta},
	}
	eng.Novels = novel.NewRepositoryWithSources(novelStub)
	_ = eng.Store.SetNovelSource(string(contract.NovelSourceBanshanren))

	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 1. 影片浏览 -> 影片详情 -> 后退返回影片浏览：列表不得重复加载
	app.pushRoute(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryMoviesTV)})
	pumpUntil(t, tt, "video browse initial load", func() bool { return tt.HasText("离线测试影片 A") })
	videoCalls1, _ := videoStub.snapshot()
	if videoCalls1 != 1 {
		t.Fatalf("video browse initial calls = %d, want 1", videoCalls1)
	}

	app.pushRoute(Route{
		Kind:     RouteVideoDetail,
		SourceID: string(contract.VideoSourceBaofeng),
		ItemID:   "v1",
		Title:    "离线测试影片 A",
	})
	tt.Frame()
	app.goBack()
	tt.Frame()
	tt.Frame()

	if !tt.HasText("离线测试影片 A") {
		t.Fatalf("expected cached video list item immediately visible after back")
	}
	videoCalls2, _ := videoStub.snapshot()
	if videoCalls2 != 1 {
		t.Fatalf("video browse reloaded after returning from detail: calls = %d, want 1", videoCalls2)
	}

	// 2. 漫画浏览 -> 漫画详情 -> 阅读器记录第 2 话进度 -> 后退返回漫画详情 -> 后退返回漫画浏览
	app.pushRoute(Route{Kind: RouteComicBrowse})
	pumpUntil(t, tt, "comic browse initial load", func() bool { return tt.HasText("离线测试漫画一") })
	comicCalls1, _, _ := comicStub.snapshot()
	if comicCalls1 != 1 {
		t.Fatalf("comic browse initial calls = %d, want 1", comicCalls1)
	}

	app.pushRoute(Route{
		Kind:     RouteComicDetail,
		SourceID: string(contract.ComicSourceCopy),
		ItemID:   "c1",
		Title:    "离线测试漫画一",
	})
	pumpUntil(t, tt, "comic detail initial load", func() bool { return tt.HasText("离线保活测试漫画") })
	if got := comicStub.detailCalls.Load(); got != 1 {
		t.Fatalf("comic detail initial calls = %d, want 1", got)
	}

	app.pushRoute(Route{
		Kind:      RouteComicReader,
		SourceID:  string(contract.ComicSourceCopy),
		ItemID:    "c1",
		ChapterID: "ch-2",
		Page:      3,
		Title:     "离线保活测试漫画",
	})
	tt.Frame()
	_ = eng.Store.RecordComicHistory(contract.ComicHistoryEntry{
		Source: string(contract.ComicSourceCopy), MangaID: "c1", Title: "离线保活测试漫画",
		ChapterID: "ch-2", ChapterTitle: "第 2 话", Page: 3,
	})
	app.bumpLibrary()

	app.goBack()
	pumpUntil(t, tt, "comic detail synced continue reading label", func() bool {
		return tt.HasText(i18n.T(i18n.LangZhHans, "reader_continue_reading", "第 2 话"))
	})
	if got := comicStub.detailCalls.Load(); got != 1 {
		t.Fatalf("comic detail reloaded after returning from reader: calls = %d, want 1", got)
	}

	app.goBack()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("离线测试漫画一") {
		t.Fatalf("expected comic browse item preserved after back")
	}
	comicCalls2, _, _ := comicStub.snapshot()
	if comicCalls2 != 1 {
		t.Fatalf("comic browse reloaded after returning from detail: calls = %d, want 1", comicCalls2)
	}

	// 3. 小说浏览 -> 小说详情 -> 后退返回小说浏览：列表不得重复加载
	app.pushRoute(Route{Kind: RouteNovelBrowse})
	pumpUntil(t, tt, "novel browse initial load", func() bool { return tt.HasText("离线测试小说甲") })
	novelCalls1, _, _ := novelStub.snapshot()
	if novelCalls1 != 1 {
		t.Fatalf("novel browse initial calls = %d, want 1", novelCalls1)
	}

	app.pushRoute(Route{
		Kind:     RouteNovelDetail,
		SourceID: string(contract.NovelSourceBanshanren),
		ItemID:   "n1",
		Title:    "离线测试小说甲",
	})
	pumpUntil(t, tt, "novel detail initial load", func() bool { return tt.HasText("离线保活测试小说") })
	app.goBack()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("离线测试小说甲") {
		t.Fatalf("expected novel browse item preserved after back")
	}
	novelCalls2, _, _ := novelStub.snapshot()
	if novelCalls2 != 1 {
		t.Fatalf("novel browse reloaded after returning from detail: calls = %d, want 1", novelCalls2)
	}

	assertNoReactiveLeaks(t, tt)
}
