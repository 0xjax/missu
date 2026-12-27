package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/server"
	"app.missu/core/pkg/syncdata"
)

func realAssetsDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "app", "src", "main", "assets")
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("resolve assets dir: %v", err)
	}
	return abs
}

func doAPIJSON[T any](t *testing.T, client *http.Client, method, endpoint, token string, body any) (int, server.Envelope[T]) {
	t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, endpoint, bodyReader)
	if err != nil {
		t.Fatalf("create request %s %s: %v", method, endpoint, err)
	}
	if token != "" {
		req.Header.Set(server.HeaderSessionToken, token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, endpoint, err)
	}
	defer resp.Body.Close()

	var env server.Envelope[T]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode response %s %s (status %d): %v", method, endpoint, resp.StatusCode, err)
	}
	return resp.StatusCode, env
}

func makeSamplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestEngineIntegration(t *testing.T) {
	assets := realAssetsDir(t)
	dataDir := t.TempDir()

	eng, err := New(Options{
		DataDir:                dataDir,
		LiteratureCoreDBPath:   filepath.Join(assets, "literature-core.db"),
		LiteraturePackJSONPath: filepath.Join(assets, "literature-pack.json"),
		ArticlesJSONPath:       filepath.Join(assets, "articles.json"),
		ContentLanguage:        "cn",
		DisableUTLS:            true,
	})
	if err != nil {
		t.Fatalf("New engine: %v", err)
	}
	if err := eng.Start(); err != nil {
		t.Fatalf("Start engine: %v", err)
	}
	defer func() {
		if closeErr := eng.Close(); closeErr != nil {
			t.Errorf("Close engine: %v", closeErr)
		}
	}()

	base := eng.BaseURL()
	token := eng.Token()
	if base == "" || len(token) != 64 {
		t.Fatalf("unexpected base=%q tokenLen=%d", base, len(token))
	}

	client := &http.Client{Timeout: 10 * time.Second}

	// 1. /api/health (401 without token, 200 with token)
	status, healthErrEnv := doAPIJSON[map[string]any](t, client, http.MethodGet, base+"/api/health", "", nil)
	if status != http.StatusUnauthorized || healthErrEnv.OK {
		t.Fatalf("expected 401 without token, got status=%d env=%+v", status, healthErrEnv)
	}

	status, healthEnv := doAPIJSON[struct {
		Status   string `json:"status"`
		Language string `json:"language"`
	}](t, client, http.MethodGet, base+"/api/health", token, nil)
	if status != http.StatusOK || !healthEnv.OK || healthEnv.Data.Status != "ok" || healthEnv.Data.Language != "cn" {
		t.Fatalf("unexpected /api/health: status=%d env=%+v", status, healthEnv)
	}

	// 2. /api/config/language
	status, langEnv := doAPIJSON[struct {
		Language       string `json:"language"`
		AcceptLanguage string `json:"acceptLanguage"`
	}](t, client, http.MethodPost, base+"/api/config/language", token, map[string]string{"language": "ja"})
	if status != http.StatusOK || !langEnv.OK || langEnv.Data.Language != "ja" {
		t.Fatalf("unexpected POST /api/config/language: status=%d env=%+v", status, langEnv)
	}
	if eng.Config.ContentLanguage() != "ja" {
		t.Fatalf("Config language not updated: got %q", eng.Config.ContentLanguage())
	}

	// 3. /api/video/sources, /api/comic/sources, /api/novel/sources
	status, videoSourcesEnv := doAPIJSON[[]contract.VideoSourceMeta](t, client, http.MethodGet, base+"/api/video/sources", token, nil)
	if status != http.StatusOK || !videoSourcesEnv.OK || len(videoSourcesEnv.Data) != len(contract.AllVideoSources) {
		t.Fatalf("unexpected /api/video/sources: status=%d count=%d", status, len(videoSourcesEnv.Data))
	}
	status, adultSourcesEnv := doAPIJSON[[]contract.VideoSourceMeta](t, client, http.MethodGet, base+"/api/video/sources?category=adult", token, nil)
	if status != http.StatusOK || !adultSourcesEnv.OK || len(adultSourcesEnv.Data) != 2 {
		t.Fatalf("unexpected /api/video/sources?category=adult: status=%d data=%+v", status, adultSourcesEnv.Data)
	}

	status, comicSourcesEnv := doAPIJSON[[]contract.ComicSourceMeta](t, client, http.MethodGet, base+"/api/comic/sources", token, nil)
	if status != http.StatusOK || !comicSourcesEnv.OK || len(comicSourcesEnv.Data) != len(contract.AllComicSources) {
		t.Fatalf("unexpected /api/comic/sources: status=%d count=%d", status, len(comicSourcesEnv.Data))
	}

	status, novelSourcesEnv := doAPIJSON[[]contract.NovelSourceMeta](t, client, http.MethodGet, base+"/api/novel/sources", token, nil)
	if status != http.StatusOK || !novelSourcesEnv.OK || len(novelSourcesEnv.Data) != len(contract.AllNovelSources) {
		t.Fatalf("unexpected /api/novel/sources: status=%d count=%d", status, len(novelSourcesEnv.Data))
	}

	// 4. /api/literature/list?q=明月 + /api/literature/work + /api/literature/pack/status
	litURL := base + "/api/literature/list?q=" + url.QueryEscape("明月") + "&limit=10"
	status, litListEnv := doAPIJSON[contract.LiteraturePage](t, client, http.MethodGet, litURL, token, nil)
	if status != http.StatusOK || !litListEnv.OK || len(litListEnv.Data.Items) == 0 {
		t.Fatalf("unexpected /api/literature/list?q=明月: status=%d env=%+v", status, litListEnv)
	}
	firstWorkID := litListEnv.Data.Items[0].ID
	status, workEnv := doAPIJSON[contract.LiteratureWork](t, client, http.MethodGet, base+"/api/literature/work?id="+url.QueryEscape(firstWorkID), token, nil)
	if status != http.StatusOK || !workEnv.OK || workEnv.Data.ID != firstWorkID || workEnv.Data.Text == "" {
		t.Fatalf("unexpected /api/literature/work: status=%d env=%+v", status, workEnv)
	}
	status, packEnv := doAPIJSON[contract.LiteraturePackStatus](t, client, http.MethodGet, base+"/api/literature/pack/status", token, nil)
	if status != http.StatusOK || !packEnv.OK || packEnv.Data.UsingFull || packEnv.Data.CoreWorkCount <= 0 {
		t.Fatalf("unexpected /api/literature/pack/status: status=%d env=%+v", status, packEnv)
	}

	// 5. /api/articles + /api/articles/next
	status, articlesEnv := doAPIJSON[[]contract.Article](t, client, http.MethodGet, base+"/api/articles", token, nil)
	if status != http.StatusOK || !articlesEnv.OK || len(articlesEnv.Data) == 0 {
		t.Fatalf("unexpected /api/articles: status=%d count=%d", status, len(articlesEnv.Data))
	}
	status, nextArticleEnv := doAPIJSON[contract.Article](t, client, http.MethodGet, base+"/api/articles/next?currentId="+url.QueryEscape(articlesEnv.Data[0].ID), token, nil)
	if status != http.StatusOK || !nextArticleEnv.OK || nextArticleEnv.Data.ID == "" || nextArticleEnv.Data.ID == articlesEnv.Data[0].ID {
		t.Fatalf("unexpected /api/articles/next: status=%d env=%+v", status, nextArticleEnv)
	}

	// 6. /api/dict/lookup?word=dragons (plural lemmatization -> dragon)
	status, dictEnv := doAPIJSON[contract.DictEntry](t, client, http.MethodGet, base+"/api/dict/lookup?word=dragons", token, nil)
	if status != http.StatusOK || !dictEnv.OK || dictEnv.Data.Word == "" || dictEnv.Data.Translation == "" {
		t.Fatalf("unexpected /api/dict/lookup?word=dragons: status=%d env=%+v", status, dictEnv)
	}

	// 7. /api/store/usage/record & /api/store/usage/summary & /api/store/kv/{ns}/{key}
	today := "2026-12-26"
	status, recEnv := doAPIJSON[map[string]bool](t, client, http.MethodPost, base+"/api/store/usage/record", token, map[string]any{
		"date":     today,
		"category": contract.UsageLiterature,
		"deltaMs":  120000,
	})
	if status != http.StatusOK || !recEnv.OK || !recEnv.Data["recorded"] {
		t.Fatalf("unexpected /api/store/usage/record: status=%d env=%+v", status, recEnv)
	}

	status, sumEnv := doAPIJSON[contract.UsageSummary](t, client, http.MethodGet, base+"/api/store/usage/summary?today="+today, token, nil)
	if status != http.StatusOK || !sumEnv.OK || sumEnv.Data.TodayTotalMs != 120000 || sumEnv.Data.TodayByCategory[contract.UsageLiterature] != 120000 {
		t.Fatalf("unexpected /api/store/usage/summary: status=%d env=%+v", status, sumEnv)
	}

	status, kvPutEnv := doAPIJSON[map[string]string](t, client, http.MethodPut, base+"/api/store/kv/reader_prefs/font_size", token, map[string]string{"value": "18"})
	if status != http.StatusOK || !kvPutEnv.OK || kvPutEnv.Data["value"] != "18" {
		t.Fatalf("unexpected PUT /api/store/kv: status=%d env=%+v", status, kvPutEnv)
	}
	status, kvGetEnv := doAPIJSON[struct {
		Found bool   `json:"found"`
		Value string `json:"value"`
	}](t, client, http.MethodGet, base+"/api/store/kv/reader_prefs/font_size", token, nil)
	if status != http.StatusOK || !kvGetEnv.OK || !kvGetEnv.Data.Found || kvGetEnv.Data.Value != "18" {
		t.Fatalf("unexpected GET /api/store/kv: status=%d env=%+v", status, kvGetEnv)
	}

	// 8. Cookie helpers
	eng.SyncCookies([]contract.CookieDTO{{
		Name:   "cf_clearance",
		Value:  "test-clearance",
		Domain: "missav.ai",
		Path:   "/",
	}})
	exported := eng.ExportCookies("https://missav.ai/cn")
	if len(exported) != 1 || exported[0].Name != "cf_clearance" || exported[0].Value != "test-clearance" {
		t.Fatalf("unexpected ExportCookies: %+v", exported)
	}

	// 9. /proxy/image with token auth check (401 without token, 200 with token)
	samplePNG := makeSamplePNG(t)
	imgUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(samplePNG)
	}))
	defer imgUpstream.Close()

	unauthResp, err := client.Get(base + "/proxy/image?u=" + url.QueryEscape(imgUpstream.URL+"/cover.png"))
	if err != nil {
		t.Fatalf("GET /proxy/image without token: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without proxy token, got %d", unauthResp.StatusCode)
	}

	proxyURL := eng.ImageProxyURL(imgUpstream.URL+"/cover.png", "", "copy")
	authResp, err := client.Get(proxyURL)
	if err != nil {
		t.Fatalf("GET /proxy/image with token: %v", err)
	}
	gotBody, _ := io.ReadAll(authResp.Body)
	_ = authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK || !bytes.Equal(gotBody, samplePNG) {
		t.Fatalf("unexpected /proxy/image with token: status=%d len=%d wantLen=%d", authResp.StatusCode, len(gotBody), len(samplePNG))
	}

	// Verify ImageMetaProxyURL & MediaProxyURL helpers also work with token
	metaURL := eng.ImageMetaProxyURL(imgUpstream.URL+"/cover.png", "", "copy", 4096)
	metaResp, err := client.Get(metaURL)
	if err != nil {
		t.Fatalf("GET /proxy/image-meta: %v", err)
	}
	var meta struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	if err := json.NewDecoder(metaResp.Body).Decode(&meta); err != nil {
		t.Fatalf("decode image-meta: %v", err)
	}
	_ = metaResp.Body.Close()
	if metaResp.StatusCode != http.StatusOK || meta.Width != 8 || meta.Height != 8 {
		t.Fatalf("unexpected /proxy/image-meta: status=%d meta=%+v", metaResp.StatusCode, meta)
	}
}

func TestEngineStoreAndNilSafety(t *testing.T) {
	eng, err := New(Options{
		DisableUTLS: true,
	})
	if err != nil {
		t.Fatalf("New minimal engine: %v", err)
	}
	if eng.Literature != nil || eng.PackManager != nil {
		t.Fatalf("expected nil Literature/PackManager when DB path omitted")
	}
	if err := eng.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = eng.Close() }()

	base := eng.BaseURL()
	token := eng.Token()
	client := &http.Client{Timeout: 5 * time.Second}

	// Nil-safe literature endpoints
	status, litErr := doAPIJSON[any](t, client, http.MethodGet, base+"/api/literature/list", token, nil)
	if status != http.StatusNotImplemented || litErr.OK {
		t.Fatalf("expected 501 for unloaded literature db, got status=%d env=%+v", status, litErr)
	}

	// Video favorite toggle + list + delete
	status, vfToggle := doAPIJSON[map[string]bool](t, client, http.MethodPost, base+"/api/store/video/favorites", token, contract.VideoFavoriteEntry{
		Source:  "baofeng",
		VideoID: "v-1",
		Title:   "Test Video",
	})
	if status != http.StatusOK || !vfToggle.Data["favorite"] {
		t.Fatalf("video favorite toggle failed: status=%d env=%+v", status, vfToggle)
	}
	status, vfList := doAPIJSON[[]contract.VideoFavoriteEntry](t, client, http.MethodGet, base+"/api/store/video/favorites", token, nil)
	if status != http.StatusOK || len(vfList.Data) != 1 || vfList.Data[0].VideoID != "v-1" {
		t.Fatalf("video favorite list failed: status=%d env=%+v", status, vfList)
	}
	status, _ = doAPIJSON[map[string]bool](t, client, http.MethodDelete, base+"/api/store/video/favorites?source=baofeng&videoId=v-1", token, nil)
	if status != http.StatusOK {
		t.Fatalf("video favorite delete failed: status=%d", status)
	}

	// Comic & Novel history + position update
	status, _ = doAPIJSON[map[string]bool](t, client, http.MethodPost, base+"/api/store/comic/history", token, contract.ComicHistoryEntry{
		Source:    "copy",
		MangaID:   "m-1",
		Title:     "Comic 1",
		ChapterID: "ch-1",
		Page:      3,
	})
	if status != http.StatusOK {
		t.Fatalf("record comic history failed: %d", status)
	}
	status, _ = doAPIJSON[map[string]bool](t, client, http.MethodPut, base+"/api/store/comic/history/position", token, map[string]any{
		"source": "copy", "mangaId": "m-1", "chapterId": "ch-2", "chapterTitle": "Ch 2", "page": 7,
	})
	if status != http.StatusOK {
		t.Fatalf("update comic position failed: %d", status)
	}
	status, chGet := doAPIJSON[contract.ComicHistoryEntry](t, client, http.MethodGet, base+"/api/store/comic/history?source=copy&mangaId=m-1", token, nil)
	if status != http.StatusOK || chGet.Data.ChapterID != "ch-2" || chGet.Data.Page != 7 {
		t.Fatalf("get comic history failed: status=%d env=%+v", status, chGet)
	}

	// List history + pin
	status, _ = doAPIJSON[map[string]bool](t, client, http.MethodPost, base+"/api/store/list-history", token, contract.ListHistoryEntry{
		Title: "New Releases",
		Query: contract.VideoListQuery{Path: "/new"},
	})
	if status != http.StatusOK {
		t.Fatalf("record list history failed: %d", status)
	}
	status, pinEnv := doAPIJSON[map[string]bool](t, client, http.MethodPut, base+"/api/store/list-history/pin", token, contract.VideoListQuery{Path: "/new"})
	if status != http.StatusOK || !pinEnv.Data["pinned"] {
		t.Fatalf("pin list history failed: status=%d env=%+v", status, pinEnv)
	}

	// Search history
	status, _ = doAPIJSON[map[string]bool](t, client, http.MethodPost, base+"/api/store/search-history", token, map[string]string{
		"namespace": "comic", "keyword": "Solo Leveling",
	})
	if status != http.StatusOK {
		t.Fatalf("record search history failed: %d", status)
	}
	status, shList := doAPIJSON[[]string](t, client, http.MethodGet, base+"/api/store/search-history?namespace=comic", token, nil)
	if status != http.StatusOK || len(shList.Data) != 1 || shList.Data[0] != "Solo Leveling" {
		t.Fatalf("list search history failed: status=%d env=%+v", status, shList)
	}
}

func TestEngineSyncRoutesAndLANSync(t *testing.T) {
	eng, err := New(Options{
		DisableUTLS: true,
	})
	if err != nil {
		t.Fatalf("New engine: %v", err)
	}
	if err := eng.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = eng.Close() }()

	base := eng.BaseURL()
	token := eng.Token()
	client := &http.Client{Timeout: 5 * time.Second}

	// 1. 写入本地数据并调用 GET /api/sync/export
	_, _ = eng.Store.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v-100", Title: "Local Video", UpdatedAt: 1000,
	})
	status, expEnv := doAPIJSON[syncdata.BackupSnapshot](t, client, http.MethodGet, base+"/api/sync/export?device=windows", token, nil)
	if status != http.StatusOK || !expEnv.OK || expEnv.Data.Device != "windows" || len(expEnv.Data.VideoFavorites) != 1 {
		t.Fatalf("GET /api/sync/export failed: status=%d env=%+v", status, expEnv)
	}

	// 2. POST /api/sync/import 合并新数据 & 校验坏 JSON 返回 400
	importSnap := syncdata.BackupSnapshot{
		SchemaVersion: syncdata.CurrentSchemaVersion,
		ExportedAt:    2000,
		Device:        "android",
		NovelFavorites: []contract.NovelFavoriteEntry{
			{Source: "asura", NovelID: "n-1", Title: "Imported Novel", UpdatedAt: 2000},
		},
	}
	status, impEnv := doAPIJSON[syncdata.ImportResult](t, client, http.MethodPost, base+"/api/sync/import", token, importSnap)
	if status != http.StatusOK || !impEnv.OK || impEnv.Data.MergedCount != 2 || impEnv.Data.ChangedCount != 1 {
		t.Fatalf("POST /api/sync/import failed: status=%d env=%+v", status, impEnv)
	}
	status, badImp := doAPIJSON[any](t, client, http.MethodPost, base+"/api/sync/import", token, map[string]any{"schemaVersion": 99})
	if status != http.StatusBadRequest || badImp.OK {
		t.Fatalf("expected 400 on bad schemaVersion import, got status=%d env=%+v", status, badImp)
	}

	// 3. POST /api/sync/merge 无状态纯合并
	status, mergeEnv := doAPIJSON[struct {
		Merged       syncdata.BackupSnapshot `json:"merged"`
		ChangedCount int                     `json:"changedCount"`
	}](t, client, http.MethodPost, base+"/api/sync/merge", token, map[string]any{
		"local":  expEnv.Data,
		"remote": importSnap,
	})
	if status != http.StatusOK || !mergeEnv.OK || mergeEnv.Data.ChangedCount != 1 || len(mergeEnv.Data.Merged.NovelFavorites) != 1 {
		t.Fatalf("POST /api/sync/merge failed: status=%d env=%+v", status, mergeEnv)
	}

	// 4. 局域网同步路由：启动宿主 -> 查询状态 -> Android sync-snapshot 双向合并 -> 停止宿主
	status, startEnv := doAPIJSON[syncdata.LANHostStatus](t, client, http.MethodPost, base+"/api/sync/lan/start", token, map[string]any{
		"device":        "windows",
		"deviceName":    "Engine-Host",
		"listenAddr":    "127.0.0.1:0",
		"discoveryPort": -1,
	})
	if status != http.StatusOK || !startEnv.OK || !startEnv.Data.Running || len(startEnv.Data.PairCode) != 6 || startEnv.Data.Port <= 0 {
		t.Fatalf("POST /api/sync/lan/start failed: status=%d env=%+v", status, startEnv)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", startEnv.Data.Port)

	status, pingEnv := doAPIJSON[syncdata.LANPingResult](
		t,
		client,
		http.MethodGet,
		base+"/api/sync/lan/ping?address="+url.QueryEscape(addr)+"&fingerprint="+url.QueryEscape(startEnv.Data.Fingerprint),
		token,
		nil,
	)
	if status != http.StatusOK || !pingEnv.OK || !pingEnv.Data.Online || pingEnv.Data.HostName != "Engine-Host" {
		t.Fatalf("GET /api/sync/lan/ping failed: status=%d env=%+v", status, pingEnv)
	}

	status, pairEnv := doAPIJSON[syncdata.LANPairResult](t, client, http.MethodPost, base+"/api/sync/lan/pair", token, map[string]any{
		"address":     addr,
		"pairCode":    startEnv.Data.PairCode,
		"fingerprint": startEnv.Data.Fingerprint,
		"deviceId":    "android-test-dev-1",
		"deviceName":  "Pixel-Engine",
	})
	if status != http.StatusOK || !pairEnv.OK || pairEnv.Data.TrustToken == "" || pairEnv.Data.HostName != "Engine-Host" {
		t.Fatalf("POST /api/sync/lan/pair failed: status=%d env=%+v", status, pairEnv)
	}

	androidSnap := syncdata.BackupSnapshot{
		SchemaVersion: syncdata.CurrentSchemaVersion,
		ExportedAt:    3000,
		Device:        "android",
		DeviceID:      "android-test-dev-1",
		ComicFavorites: []contract.ComicFavoriteEntry{
			{Source: "copy", MangaID: "c-9", Title: "Android Manga", UpdatedAt: 3000},
		},
	}
	status, lanSyncEnv := doAPIJSON[struct {
		Merged syncdata.BackupSnapshot `json:"merged"`
		Result syncdata.LANSyncResult  `json:"result"`
	}](t, client, http.MethodPost, base+"/api/sync/lan/sync-snapshot", token, map[string]any{
		"address":     addr,
		"trustToken":  pairEnv.Data.TrustToken,
		"deviceId":    "android-test-dev-1",
		"clientName":  "Pixel-Engine",
		"fingerprint": startEnv.Data.Fingerprint,
		"scope":       syncdata.DefaultSyncScope(),
		"snapshot":    androidSnap,
	})
	if status != http.StatusOK || !lanSyncEnv.OK || lanSyncEnv.Data.Result.MergedCount != 3 || lanSyncEnv.Data.Result.PeerName != "Engine-Host" {
		t.Fatalf("POST /api/sync/lan/sync-snapshot failed: status=%d env=%+v", status, lanSyncEnv)
	}

	status, stEnv := doAPIJSON[syncdata.LANHostStatus](t, client, http.MethodGet, base+"/api/sync/lan/status", token, nil)
	if status != http.StatusOK || !stEnv.OK || !stEnv.Data.Running || stEnv.Data.LastSyncAt <= 0 {
		t.Fatalf("GET /api/sync/lan/status failed: status=%d env=%+v", status, stEnv)
	}

	status, stopEnv := doAPIJSON[syncdata.LANHostStatus](t, client, http.MethodPost, base+"/api/sync/lan/stop", token, nil)
	if status != http.StatusOK || !stopEnv.OK || stopEnv.Data.Running {
		t.Fatalf("POST /api/sync/lan/stop failed: status=%d env=%+v", status, stopEnv)
	}
}
