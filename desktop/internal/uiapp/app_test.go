package uiapp

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/theme"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo/ui"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

func createTestLiteratureDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "lit-test.db")
	db, err := driver.Open(dbPath, fts5.Register)
	if err != nil {
		t.Fatalf("open test lit db: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE works (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			author TEXT NOT NULL,
			text TEXT NOT NULL,
			chapters TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT '',
			prominence INTEGER NOT NULL DEFAULT 0,
			theme TEXT NOT NULL DEFAULT '',
			notes TEXT NOT NULL DEFAULT '',
			translation TEXT NOT NULL DEFAULT '',
			appreciation TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE VIRTUAL TABLE works_search USING fts5(title, author, text, content='works', content_rowid='rowid', tokenize='unicode61')`,
		`INSERT INTO works(rowid, id, kind, title, author, text, prominence, notes, translation, appreciation) VALUES
			(1, 'poem-jingyesi', 'POEM', '静夜思', '李白', '床前明月光，疑是地上霜。举头望明月，低头思故乡。', 100, '{"zh-Hans":["明月光：明亮的月光。"]}', '{"zh-Hans":"床前洒满明亮的月光。"}', '{"zh-Hans":"语言清新朴素，意境深远。"}'),
			(2, 'ci-shuidiaogetou', 'CI', '水调歌头', '苏轼', '明月几时有？把酒问青天。', 95, '', '', '')`,
		`INSERT INTO works_search(rowid, title, author, text) VALUES
			(1, '静 夜 思 静夜 夜思', '李 白 李白', '床 前 明 月 光 静 夜 思 李 白'),
			(2, '水 调 歌 头 水调 调歌 歌头', '苏 轼 苏轼', '明 月 几 时 有 苏 轼')`,
	}
	for _, st := range stmts {
		if _, err := db.Exec(st); err != nil {
			t.Fatalf("seed test lit db (%s): %v", st, err)
		}
	}
	return dbPath
}

func createTestArticlesJSON(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "articles.json")
	content := `{"articles":[
		{"id":"art-1","category":"专注与阅读","title":"给注意力留一点空白","summary":"减少自动切换，让阅读重新变得安静。","paragraphs":["第一段：慢下来感受呼吸。","第二段：挑选真正想读的内容。"]},
		{"id":"art-2","category":"生活节奏","title":"在安静的夜晚休息","summary":"建立温和的晚间收尾习惯。","paragraphs":["合上屏幕前喝一杯温水。","让思绪自然沉静下来。"]}
	]}`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write articles.json: %v", err)
	}
	return p
}

func newTestApp(t *testing.T) (*App, *engine.Engine) {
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
	if err := eng.Start(); err != nil {
		_ = eng.Close()
		t.Fatalf("engine.Start: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := New(eng, paths, resources.IconPNG)
	// 固定为简体中文，便于精确断言文案。
	app.UpdateSettingsForTest(func(st *store.AppSettings) {
		st.AppLanguage = "ZH_HANS"
	})
	return app, eng
}

func assertNoReactiveLeaks(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Errorf("Untracked signal reads (%d): %s", len(got), strings.Join(got, "; "))
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Errorf("OwnedWrites (%d): %s", len(got), strings.Join(got, "; "))
	}
	if got := tt.DisposedMemos(); len(got) > 0 {
		t.Errorf("DisposedMemos (%d): %s", len(got), strings.Join(got, "; "))
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Errorf("StaticEffects (%d): %s", len(got), strings.Join(got, "; "))
	}
}

func TestHomeExploreMineNavigationAndZeroLeaks(t *testing.T) {
	app, _ := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 首页：应呈现内置指南与压力出口，零成人封面
	if !tt.HasText(i18n.T(i18n.LangZhHans, "support_title")) {
		t.Fatalf("expected Home to render Pressure Exit entry, texts=%v", tt.Texts())
	}
	if !tt.HasText(i18n.T(i18n.LangZhHans, "guide_desire_category")) {
		t.Fatalf("expected Home to render built-in guide")
	}

	// 切换到探索页：验证阅读（小说/漫画/诗文）、公开影片与独立隔离的成人影片入口
	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "explore_subtitle")) {
		t.Fatalf("expected Explore subtitle")
	}
	if !tt.HasText(i18n.T(i18n.LangZhHans, "video_category_movies_tv")) {
		t.Fatalf("expected Explore Movies & TV row")
	}
	if !tt.HasText(i18n.T(i18n.LangZhHans, "video_category_adult")) {
		t.Fatalf("expected Explore isolated Adult Video section")
	}
	if !tt.HasText(i18n.T(i18n.LangZhHans, "video_category_adult_subtitle")) {
		t.Fatalf("expected isolated Adult Video subtitle")
	}

	// 切换到「我的」：右侧默认停留本地设置页
	app.NavigateForTest(Route{Kind: RouteMine})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "settings_title")) {
		t.Fatalf("expected Mine right pane to default to Settings")
	}

	// 返回首页
	app.NavigateForTest(Route{Kind: RouteHome})
	tt.Frame()

	assertNoReactiveLeaks(t, tt)
}

func TestThemePaletteAndLanguageLiveSwitch(t *testing.T) {
	app, eng := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	app.NavigateForTest(Route{Kind: RouteMine})
	tt.Frame()

	// 切换语言至英文并验证界面与核心内容语言实时同步
	app.UpdateSettingsForTest(func(st *store.AppSettings) {
		st.AppLanguage = "EN"
		st.ThemeMode = string(theme.ThemeModeDark)
		st.ColorSource = string(theme.ColorSourceTeal)
		st.PureBlack = true
	})
	tt.Frame()

	if !tt.HasText(i18n.T(i18n.LangEN, "settings_title")) {
		t.Fatalf("expected live English settings title after switch, texts=%v", tt.Texts())
	}
	if got := eng.Config.ContentLanguage(); got != "en" {
		t.Fatalf("engine content language = %q, want %q", got, "en")
	}

	// 切换至日文 + 浅色 + Amber
	app.UpdateSettingsForTest(func(st *store.AppSettings) {
		st.AppLanguage = "JA"
		st.ThemeMode = string(theme.ThemeModeLight)
		st.ColorSource = string(theme.ColorSourceAmber)
		st.PureBlack = false
	})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangJA, "settings_title")) {
		t.Fatalf("expected live Japanese settings title after switch")
	}
	if got := eng.Config.ContentLanguage(); got != "ja" {
		t.Fatalf("engine content language = %q, want %q", got, "ja")
	}

	assertNoReactiveLeaks(t, tt)
}

func TestLiteratureFTS5SearchUI(t *testing.T) {
	app, eng := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 同步预加载结果，确保在无头单帧断言内稳定可见
	page, err := eng.Literature.List(bgCtx(), "", "", "李白", nil, false, 0, 50)
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("expected FTS5 search to find 李白, err=%v items=%d", err, len(page.Items))
	}
	work, err := eng.Literature.GetByID(bgCtx(), page.Items[0].ID)
	if err != nil || work == nil {
		t.Fatalf("expected GetByID to return work, err=%v", err)
	}

	app.litItems.Set(page.Items)
	app.litSelectedID.Set(work.ID)
	app.litSelected.Set(work)
	app.NavigateForTest(Route{Kind: RouteLiterature})
	tt.Frame()

	if !tt.HasText("静夜思") {
		t.Fatalf("expected Literature view to display 静夜思")
	}
	if !tt.HasText("床前明月光，疑是地上霜。举头望明月，低头思故乡。") {
		t.Fatalf("expected Literature detail pane to display full poem text")
	}

	assertNoReactiveLeaks(t, tt)
}

func TestUsageStatsAndLibraryViewsZeroLeaks(t *testing.T) {
	app, _ := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	app.NavigateForTest(Route{Kind: RouteUsageStats})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "usage_title")) {
		t.Fatalf("expected Usage Stats title")
	}

	app.NavigateForTest(Route{Kind: RouteLibrary, SubTab: "favorites"})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "saved_title")) {
		t.Fatalf("expected Library Favorites title")
	}

	app.NavigateForTest(Route{Kind: RoutePressureExit})
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "support_page_title")) {
		t.Fatalf("expected Pressure Exit title")
	}

	assertNoReactiveLeaks(t, tt)
}

func TestHomeGuideArticleShuffleAndRailToggle(t *testing.T) {
	app, _ := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 切换内置指南与文章并验证显式「换一篇」刷新
	app.homeGuideID.Set("intimacy")
	app.homeRightMode.Set("guide")
	tt.Frame()
	if !tt.HasText(i18n.T(i18n.LangZhHans, "guide_intimacy_title")) {
		t.Fatalf("expected intimacy guide title")
	}

	app.homeRightMode.Set("article")
	tt.Frame()
	first := app.homeArticle.Peek()
	if first == nil {
		t.Fatalf("expected initial home article loaded")
	}
	app.shuffleHomeArticle()
	tt.Frame()
	second := app.homeArticle.Peek()
	if second == nil || second.ID == first.ID {
		t.Fatalf("expected article shuffle to pick different article: first=%v second=%v", first, second)
	}

	// 折叠/展开左侧 NavigationRail
	app.railExpanded.Set(false)
	tt.Frame()
	app.railExpanded.Set(true)
	tt.Frame()

	assertNoReactiveLeaks(t, tt)
}

func TestFriendlyErrorFormattingAndLocalizedCopy(t *testing.T) {
	app, _ := newTestApp(t)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// 1. 验证顶栏不渲染冗余 "Missu ·"，且首页/设置/统计无未展开的 %[1] 占位符
	checkNoRawPlaceholders := func(routeName string) {
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "%[1]") {
				t.Errorf("%s contains unexpanded format placeholder: %q", routeName, txt)
			}
			if txt == "Missu" || txt == "·" {
				t.Errorf("%s contains redundant brand chrome text: %q", routeName, txt)
			}
		}
	}
	checkNoRawPlaceholders("Home")

	app.NavigateForTest(Route{Kind: RouteExplore})
	tt.Frame()
	checkNoRawPlaceholders("Explore")

	app.NavigateForTest(Route{Kind: RouteMine})
	tt.Frame()
	checkNoRawPlaceholders("Mine/Settings")

	app.NavigateForTest(Route{Kind: RouteUsageStats})
	tt.Frame()
	checkNoRawPlaceholders("UsageStats")

	// 2. 验证 MissAV L4 分类标签 100% 本地化（简体中文无 New/Release/Uncensored 泄漏）
	for _, id := range []string{"hot", "release", "new", "uncensored", "actresses", "genres", "makers", "channels"} {
		lbl := app.missavSectionLabel(id)
		if lbl == "" || lbl == "New" || lbl == "Release" || lbl == "Uncensored" {
			t.Errorf("missavSectionLabel(%q) leaked untranslated label: %q", id, lbl)
		}
	}

	// 3. 验证底层错误映射为友好本地化文案，绝不泄漏原始错误代码或 URL
	cases := []struct {
		name string
		err  error
	}{
		{"timeout", contract.NewNetworkError("missav", context.DeadlineExceeded)},
		{"network", contract.NewNetworkError("missav", errors.New(`Get "https://missav.ws/cn": EOF`))},
		{"challenge", contract.NewChallengeError("missav", "cloudflare")},
		{"session", contract.NewSessionExpiredError("missav")},
		{"http403", contract.NewHTTPStatusError("missav", 403, "<html>forbidden</html>")},
	}
	for _, tc := range cases {
		msg := app.formatUserErrorPeek(tc.err)
		if msg == "" || strings.Contains(msg, "NETWORK_ERROR") || strings.Contains(msg, "https://") || strings.Contains(msg, "deadline exceeded") {
			t.Errorf("formatUserErrorPeek(%s) leaked raw error: %q", tc.name, msg)
		}
	}

	assertNoReactiveLeaks(t, tt)
}

var _ = sql.ErrNoRows
