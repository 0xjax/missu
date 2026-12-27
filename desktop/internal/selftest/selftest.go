// Package selftest 实现 Missu 桌面端 `--self-test` 全栈离线自检与无头 UI 质量门禁。
package selftest

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
	"app.missu/core/pkg/server"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/theme"
	"app.missu/desktop/internal/uiapp"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo/ui"
)

// Run 执行完整离线端到端自检：引擎启动、/api/health、/proxy/image、诗文 FTS5、文章、ECDICT、
// SQLite Store 往返、全量图标/色板/多语言校验，以及 MyGo ui.NewTester 无头 UI 零泄漏门禁。
func Run() int {
	failures := 0
	check := func(name string, ok bool, detail string) {
		status := "PASS"
		if !ok {
			status = "FAIL"
			failures++
		}
		if detail != "" {
			fmt.Printf("[%s] %s: %s\n", status, name, detail)
		} else {
			fmt.Printf("[%s] %s\n", status, name)
		}
	}

	tmpDir, err := os.MkdirTemp("", "missu-selftest-*")
	if err != nil {
		// NOTE: 低完整性级别工作区（Low IL）下默认 %TEMP% 可能拒绝写入，自动回落至当前目录临时文件夹。
		tmpDir, err = os.MkdirTemp(".", ".missu-selftest-*")
		if err != nil {
			fmt.Println("[FAIL] create temp dir:", err)
			return 1
		}
	}
	defer os.RemoveAll(tmpDir)

	resolved := platform.Resolve()
	litCorePath, hasLitCore := resolved.LiteratureCoreDBPath()
	litPackPath, _ := resolved.ResolveAsset("literature-pack.json")
	articlesPath, hasArticles := resolved.ArticlesJSONPath()
	ecdictPath, _ := resolved.ResolveAsset("ecdict.db")

	testPaths := platform.NewPaths(tmpDir, "", "")
	if err := testPaths.EnsureDirs(); err != nil {
		fmt.Println("[FAIL] ensure temp dirs:", err)
		return 1
	}

	eng, err := engine.New(engine.Options{
		DataDir:                testPaths.DataDir(),
		LiteratureCoreDBPath:   litCorePath,
		LiteraturePackJSONPath: litPackPath,
		ArticlesJSONPath:       articlesPath,
		ECDICTDBPath:           ecdictPath,
		DisableUTLS:            true,
	})
	if err != nil {
		fmt.Println("[FAIL] engine.New:", err)
		return 1
	}
	defer eng.Close()

	if err := eng.Start(); err != nil {
		fmt.Println("[FAIL] engine.Start:", err)
		return 1
	}
	check("engine.Start", eng.BaseURL() != "" && len(eng.Token()) == 64, eng.BaseURL())

	// 1. /api/health
	client := &http.Client{Timeout: 5 * time.Second}
	healthReq, _ := http.NewRequest(http.MethodGet, eng.BaseURL()+"/api/health", nil)
	healthReq.Header.Set(server.HeaderSessionToken, eng.Token())
	healthResp, healthErr := client.Do(healthReq)
	healthOK := false
	healthDetail := ""
	if healthErr == nil {
		body, _ := io.ReadAll(healthResp.Body)
		healthResp.Body.Close()
		healthOK = healthResp.StatusCode == http.StatusOK && strings.Contains(string(body), `"ok"`)
		healthDetail = fmt.Sprintf("HTTP %d", healthResp.StatusCode)
	} else {
		healthDetail = healthErr.Error()
	}
	check("/api/health", healthOK, healthDetail)

	// 2. /proxy/image（本地 PNG 测试源验证完整代理链路）
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 169, G: 81, B: 100, A: 255})
		}
	}
	_ = png.Encode(&pngBuf, img)
	pngBytes := pngBuf.Bytes()
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer imgSrv.Close()

	proxyURL := eng.ImageProxyURL(imgSrv.URL+"/sample.png", imgSrv.URL, "selftest")
	proxyResp, proxyErr := client.Get(proxyURL)
	proxyOK := false
	proxyDetail := ""
	if proxyErr == nil {
		got, _ := io.ReadAll(proxyResp.Body)
		proxyResp.Body.Close()
		proxyOK = proxyResp.StatusCode == http.StatusOK && bytes.Equal(got, pngBytes)
		proxyDetail = fmt.Sprintf("HTTP %d, %d bytes", proxyResp.StatusCode, len(got))
	} else {
		proxyDetail = proxyErr.Error()
	}
	check("/proxy/image", proxyOK, proxyDetail)

	// 3. Literature FTS5 search
	if hasLitCore && eng.Literature != nil {
		cnt, cntErr := eng.Literature.Count(context.Background())
		pg, searchErr := eng.Literature.List(context.Background(), contract.LiteratureKindAll, contract.LiteratureSortProminence, "李白", nil, false, 0, 10)
		ok := cntErr == nil && cnt > 0 && searchErr == nil && pg != nil && len(pg.Items) > 0
		detail := fmt.Sprintf("count=%d, fts('李白')=%d", cnt, func() int {
			if pg == nil {
				return 0
			}
			return len(pg.Items)
		}())
		check("literature.FTS5", ok, detail)
	} else {
		check("literature.FTS5", true, "skipped (literature-core.db not present in search path)")
	}

	// 4. Articles load
	artList := eng.Articles.List()
	if hasArticles {
		check("articles.Load", len(artList) > 0, fmt.Sprintf("%d articles", len(artList)))
	} else {
		check("articles.Load", eng.Articles != nil, fmt.Sprintf("%d articles (optional asset)", len(artList)))
	}

	// 5. ECDICT lookup (验证词形归并 awakened -> awaken 与内置核心词表)
	entry, dictOK := eng.Dict.Lookup("awakened")
	dictDetail := ""
	if dictOK && entry != nil {
		dictDetail = entry.Word + " -> " + entry.Translation
	}
	check("ecdict.Lookup", dictOK && entry != nil && entry.Translation != "", dictDetail)

	// 6. Store round-trip (settings, favorites, history, usage)
	stCfg := store.DefaultSettings()
	stCfg.ColorSource = string(theme.ColorSourceTeal)
	stCfg.PureBlack = true
	setErr := eng.Store.SetSettings(stCfg)
	gotCfg, getErr := eng.Store.GetSettings()
	_, favErr := eng.Store.ToggleNovelFavorite(contract.NovelFavoriteEntry{
		Source: string(contract.NovelSourceBanshanren), NovelID: "selftest-1", Title: "Test Novel",
	})
	usageErr := eng.Store.RecordDuration(time.Now().Local().Format("2006-01-02"), contract.UsageLiterature, 120_000)
	sum, sumErr := eng.Store.GetSummary(time.Now().Local().Format("2006-01-02"))
	storeOK := setErr == nil && getErr == nil && gotCfg.ColorSource == string(theme.ColorSourceTeal) &&
		gotCfg.PureBlack && favErr == nil && usageErr == nil && sumErr == nil && sum != nil && sum.TodayTotalMs >= 120_000
	check("store.RoundTrip", storeOK, fmt.Sprintf("color=%s, todayMs=%d", gotCfg.ColorSource, func() int64 {
		if sum == nil {
			return 0
		}
		return sum.TodayTotalMs
	}()))

	// 7. All 62+ icons
	iconNames := icons.AllNames()
	iconsOK := len(iconNames) >= 62
	for _, name := range iconNames {
		if svg := icons.ByName(name); svg == nil {
			iconsOK = false
			break
		}
	}
	check("icons.Catalog", iconsOK, fmt.Sprintf("%d icons", len(iconNames)))

	// 8. All 5 static palettes
	palOK := len(theme.AllPalettes) == 5
	for _, p := range theme.AllPalettes {
		l := theme.Scheme(p.Key, false, false)
		d := theme.Scheme(p.Key, true, false)
		pb := theme.Scheme(p.Key, true, true)
		if l.Primary == "" || d.Primary == "" || pb.Background != "#000000" {
			palOK = false
		}
	}
	check("theme.Palettes", palOK, fmt.Sprintf("%d palettes", len(theme.AllPalettes)))

	// 9. All 4 i18n locales
	locales := []string{i18n.LangEN, i18n.LangZhHans, i18n.LangZhHant, i18n.LangJA}
	i18nOK := true
	for _, loc := range locales {
		if i18n.T(loc, "nav_home") == "nav_home" || i18n.T(loc, "nav_explore") == "nav_explore" {
			i18nOK = false
		}
	}
	check("i18n.Locales", i18nOK, strings.Join(locales, ", "))

	// 10. Headless ui.NewTester render of Home / Explore / Mine / Literature / Settings
	app := uiapp.New(eng, testPaths, resources.IconPNG)
	tt := ui.NewTester(app.View, 1280, 840)
	defer tt.Close()

	// Home -> Explore -> Mine (Settings default) -> Literature -> Home
	tt.Frame()
	app.NavigateForTest(uiapp.Route{Kind: uiapp.RouteExplore})
	tt.Frame()
	app.NavigateForTest(uiapp.Route{Kind: uiapp.RouteMine})
	tt.Frame()
	app.NavigateForTest(uiapp.Route{Kind: uiapp.RouteLiterature})
	tt.Frame()
	app.NavigateForTest(uiapp.Route{Kind: uiapp.RouteUsageStats})
	tt.Frame()
	app.NavigateForTest(uiapp.Route{Kind: uiapp.RouteHome})
	tt.Frame()

	untracked := tt.Untracked()
	ownedWrites := tt.OwnedWrites()
	disposedMemos := tt.DisposedMemos()
	uiOK := len(untracked) == 0 && len(ownedWrites) == 0 && len(disposedMemos) == 0
	check("ui.Tester.QualityGate", uiOK, fmt.Sprintf(
		"untracked=%d ownedWrites=%d disposedMemos=%d",
		len(untracked), len(ownedWrites), len(disposedMemos),
	))
	if !uiOK {
		if len(untracked) > 0 {
			fmt.Println("  Untracked:", strings.Join(untracked, "; "))
		}
		if len(ownedWrites) > 0 {
			fmt.Println("  OwnedWrites:", strings.Join(ownedWrites, "; "))
		}
		if len(disposedMemos) > 0 {
			fmt.Println("  DisposedMemos:", strings.Join(disposedMemos, "; "))
		}
	}

	fmt.Printf("Self-test completed: failures=%d\n", failures)
	if failures > 0 {
		return 1
	}
	return 0
}
