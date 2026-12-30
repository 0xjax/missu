package webviewhost

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakeStep struct {
	probe *probePayload
	url   string
}

type fakeChallengeSession struct {
	mu           sync.Mutex
	steps        []fakeStep
	stepIdx      int
	html         string
	ua           string
	cookiesSet   []contract.CookieDTO
	cookiesOut   []contract.CookieDTO
	loadedURLs   []string
	shownCount   int
	focusedCount int
	closed       bool
	domReadyFn   func()
	closedFn     func()
	domReadyDone bool
	events       []string
}

func (f *fakeChallengeSession) OnDOMReady(fn func()) func() {
	f.mu.Lock()
	f.domReadyFn = fn
	shouldFire := !f.domReadyDone
	f.domReadyDone = true
	f.mu.Unlock()
	if shouldFire && fn != nil {
		go func() {
			f.mu.Lock()
			f.events = append(f.events, "dom_ready")
			f.mu.Unlock()
			fn()
		}()
	}
	return func() {}
}

func (f *fakeChallengeSession) OnClosed(fn func()) func() {
	f.mu.Lock()
	f.closedFn = fn
	f.mu.Unlock()
	return func() {}
}

func (f *fakeChallengeSession) SetCookies(cookies []contract.CookieDTO) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "set_cookies")
	f.cookiesSet = append(f.cookiesSet, cookies...)
	return nil
}

func (f *fakeChallengeSession) ListCookies(string) ([]contract.CookieDTO, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return cloneCookies(f.cookiesOut), nil
}

func (f *fakeChallengeSession) LoadURL(rawURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "load_url")
	f.loadedURLs = append(f.loadedURLs, rawURL)
	return nil
}

func (f *fakeChallengeSession) Eval(_ context.Context, script string) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if strings.Contains(script, "outerHTML") {
		return f.html, nil
	}
	if strings.Contains(script, "missu-theme") {
		return float64(4), nil
	}
	if len(f.steps) == 0 {
		return nil, nil
	}
	idx := f.stepIdx
	if idx >= len(f.steps) {
		idx = len(f.steps) - 1
	} else {
		f.stepIdx++
	}
	st := f.steps[idx]
	if st.probe == nil {
		return nil, nil
	}
	b, _ := json.Marshal(st.probe)
	return string(b), nil
}

func (f *fakeChallengeSession) URL() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.steps) == 0 {
		return ""
	}
	idx := f.stepIdx - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(f.steps) {
		idx = len(f.steps) - 1
	}
	return f.steps[idx].url
}

func (f *fakeChallengeSession) UserAgent() string { return f.ua }

func (f *fakeChallengeSession) Show() {
	f.mu.Lock()
	f.shownCount++
	f.mu.Unlock()
}

func (f *fakeChallengeSession) Focus() {
	f.mu.Lock()
	f.focusedCount++
	f.mu.Unlock()
}

func (f *fakeChallengeSession) Close() {
	f.mu.Lock()
	f.closed = true
	fn := f.closedFn
	f.mu.Unlock()
	if fn != nil {
		fn()
	}
}

type fakeChallengeDriver struct {
	mu       sync.Mutex
	sessions []*fakeChallengeSession
	configs  []ChallengeWindowConfig
	openIdx  int
}

func (d *fakeChallengeDriver) Available() bool { return true }

func (d *fakeChallengeDriver) Open(_ context.Context, cfg ChallengeWindowConfig) (ChallengeSession, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.configs = append(d.configs, cfg)
	sess := d.sessions[d.openIdx]
	if d.openIdx < len(d.sessions)-1 {
		d.openIdx++
	}
	return sess, nil
}

func TestChallengeSilentPassStaysHiddenAndSerializesCookiesAfterDOMReady(t *testing.T) {
	sess := &fakeChallengeSession{
		ua:   "Mozilla/5.0 MissuTest/1.0",
		html: "<html><body><h1>MissAV Home</h1></body></html>",
		cookiesOut: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "clear123", Domain: ".missav.ai", Path: "/", HTTPOnly: true, Secure: true},
		},
		steps: []fakeStep{
			{
				url:   "https://missav.ai/cn/new",
				probe: &probePayload{Title: "MissAV", ReadyState: "complete", ContentLength: 180, URL: "https://missav.ai/cn/new"},
			},
		},
	}
	drv := &fakeChallengeDriver{sessions: []*fakeChallengeSession{sess}}
	host := NewChallengeHost(ChallengeConfig{
		Driver:          drv,
		FirstCheckDelay: time.Millisecond,
		PollInterval:    time.Millisecond,
		GiveUpAttempts:  4,
		MaxAttempts:     10,
	})

	res, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:            "https://missav.ai/dm247/cn/new",
		Kind:           contract.ChallengeCloudflare,
		UserAgent:      "TestUA",
		AcceptLanguage: "zh-CN,zh;q=0.9",
		Cookies:        []contract.CookieDTO{{Name: "session", Value: "abc", Domain: "missav.ai"}},
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed {
		t.Fatal("expected Passed=true")
	}
	if res.HTML != sess.html {
		t.Fatalf("unexpected HTML: got %q", res.HTML)
	}
	if res.FinalUA != sess.ua {
		t.Fatalf("FinalUA = %q, want %q", res.FinalUA, sess.ua)
	}
	if len(res.Cookies) != 1 || res.Cookies[0].Name != "cf_clearance" || !res.Cookies[0].HTTPOnly {
		t.Fatalf("unexpected cookies returned: %+v", res.Cookies)
	}
	if sess.shownCount != 0 {
		t.Fatalf("silent pass should NEVER reveal window, shownCount=%d", sess.shownCount)
	}
	if len(sess.events) < 3 || sess.events[0] != "dom_ready" || sess.events[1] != "set_cookies" || sess.events[2] != "load_url" {
		t.Fatalf("expected strict dom_ready -> set_cookies -> load_url ordering, got %v", sess.events)
	}
}

func TestChallengeRevealsOnCloudflareLocalizedTitleAndKalamAccessButton(t *testing.T) {
	// 1. 本地化标题“请稍候…”立即显形，通过后返回正文
	cfSess := &fakeChallengeSession{
		ua:   "EdgeUA",
		html: "<html><body>OK</body></html>",
		steps: []fakeStep{
			{
				url:   "https://missav.ai/cn",
				probe: &probePayload{Title: "请稍候…", ReadyState: "interactive", HasCFChlOpt: false, ContentLength: 10},
			},
			{
				url:   "https://missav.ai/cn",
				probe: &probePayload{Title: "MissAV", ReadyState: "complete", HasCFChlOpt: false, ContentLength: 120},
			},
		},
	}
	// 2. Kalam ACCESS_BUTTON (#vb) 立即显形
	vbSess := &fakeChallengeSession{
		ua:   "EdgeUA",
		html: "<html><body>Comic Page</body></html>",
		steps: []fakeStep{
			{
				url:   "https://kalam.example/chapter/1",
				probe: &probePayload{Title: "安全验证", ReadyState: "complete", HasAccessBtn: true, ContentLength: 20},
			},
			{
				url:   "https://kalam.example/chapter/1",
				probe: &probePayload{Title: "Chapter 1", ReadyState: "complete", HasAccessBtn: false, ContentLength: 90},
			},
		},
	}

	drv := &fakeChallengeDriver{sessions: []*fakeChallengeSession{cfSess, vbSess}}
	host := NewChallengeHost(ChallengeConfig{
		Driver:          drv,
		IsDarkTheme:     func() bool { return true },
		FirstCheckDelay: time.Millisecond,
		PollInterval:    time.Millisecond,
		GiveUpAttempts:  6,
	})

	res1, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://missav.ai/cn",
		Kind: contract.ChallengeCloudflare,
	})
	if err != nil || !res1.Passed || cfSess.shownCount != 1 {
		t.Fatalf("CF reveal test failed: res=%+v err=%v shown=%d", res1, err, cfSess.shownCount)
	}

	res2, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://kalam.example/chapter/1",
		Kind: contract.ChallengeAccessButton,
	})
	if err != nil || !res2.Passed || vbSess.shownCount != 1 {
		t.Fatalf("Kalam #vb reveal test failed: res=%+v err=%v shown=%d", res2, err, vbSess.shownCount)
	}
}

func TestShouldRevealChallengeGracePeriod(t *testing.T) {
	if ShouldRevealChallenge(false, true, true, 11, 12) {
		t.Fatal("blank page before 6s grace period should NOT reveal")
	}
	if !ShouldRevealChallenge(false, true, true, 12, 12) {
		t.Fatal("blank page at 6s grace period MUST reveal")
	}
	if !ShouldRevealChallenge(false, false, false, 12, 12) {
		t.Fatal("unidentified page at 6s grace period MUST reveal")
	}
	if !ShouldRevealChallenge(true, false, true, 1, 12) {
		t.Fatal("confirmed challenge page MUST reveal immediately")
	}
}

func TestChallengeSequentialRequestsWithinLeaseBothReturnHTMLSilently(t *testing.T) {
	sess1 := &fakeChallengeSession{
		ua:   "Mozilla/5.0 MissuTest/1.0",
		html: "<html><body><h1>Today Hot</h1></body></html>",
		cookiesOut: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "clear-1", Domain: ".missav.ai", Path: "/", HTTPOnly: true, Secure: true},
		},
		steps: []fakeStep{
			{
				url:   "https://missav.ai/dm247/cn/today-hot/",
				probe: &probePayload{Title: "Today Hot", ReadyState: "complete", ContentLength: 200, URL: "https://missav.ai/dm247/cn/today-hot/"},
			},
		},
	}
	sess2 := &fakeChallengeSession{
		ua:   "Mozilla/5.0 MissuTest/1.0",
		html: "<html><body><h1>Weekly Hot</h1></body></html>",
		cookiesOut: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "clear-2", Domain: ".missav.ai", Path: "/", HTTPOnly: true, Secure: true},
		},
		steps: []fakeStep{
			{
				url:   "https://missav.ai/dm247/cn/weekly-hot/",
				probe: &probePayload{Title: "Weekly Hot", ReadyState: "complete", ContentLength: 220, URL: "https://missav.ai/dm247/cn/weekly-hot/"},
			},
		},
	}

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	drv := &fakeChallengeDriver{sessions: []*fakeChallengeSession{sess1, sess2}}
	host := NewChallengeHost(ChallengeConfig{
		Driver:          drv,
		FirstCheckDelay: time.Millisecond,
		PollInterval:    time.Millisecond,
		GiveUpAttempts:  4,
		MaxAttempts:     10,
		Now:             func() time.Time { return now },
	})

	res1, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://missav.ai/cn/today-hot",
		Kind: contract.ChallengeCloudflare,
	})
	if err != nil {
		t.Fatalf("first Verify failed: %v", err)
	}
	if !res1.Passed || res1.HTML != sess1.html {
		t.Fatalf("first Verify unexpected result: %+v", res1)
	}

	// 3 秒后（原 15 秒租约窗口内）切换筛选条件再次触发验证，必须继续静默渲染返回新页面 HTML。
	now = now.Add(3 * time.Second)
	res2, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:     "https://missav.ai/cn/weekly-hot",
		Kind:    contract.ChallengeCloudflare,
		Cookies: res1.Cookies,
	})
	if err != nil {
		t.Fatalf("second Verify failed: %v", err)
	}
	if !res2.Passed || res2.HTML != sess2.html {
		t.Fatalf("second Verify unexpected result: %+v", res2)
	}
	if len(drv.configs) != 2 {
		t.Fatalf("expected 2 silent WebView sessions opened, got %d", len(drv.configs))
	}
	if sess1.shownCount != 0 || sess2.shownCount != 0 {
		t.Fatalf("sequential silent passes must stay hidden: shown1=%d shown2=%d", sess1.shownCount, sess2.shownCount)
	}
}

func TestChallengeConcurrentSingleFlightDeduplicates(t *testing.T) {
	sess := &fakeChallengeSession{
		ua:   "EdgeUA",
		html: "<html><body>Owner Page</body></html>",
		cookiesOut: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "shared", Domain: ".missav.ai", Path: "/"},
		},
		steps: []fakeStep{
			{
				url:   "https://missav.ai/cn/today-hot",
				probe: &probePayload{Title: "Today Hot", ReadyState: "complete", ContentLength: 180},
			},
		},
	}
	drv := &fakeChallengeDriver{sessions: []*fakeChallengeSession{sess}}
	host := NewChallengeHost(ChallengeConfig{
		Driver:          drv,
		FirstCheckDelay: 30 * time.Millisecond,
		PollInterval:    time.Millisecond,
	})

	var wg sync.WaitGroup
	results := make([]contract.ChallengeResult, 2)
	errs := make([]error, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		results[0], errs[0] = host.Verify(context.Background(), contract.ChallengeRequest{
			URL:  "https://missav.ai/cn/today-hot",
			Kind: contract.ChallengeCloudflare,
		})
	}()
	time.Sleep(5 * time.Millisecond)
	go func() {
		defer wg.Done()
		results[1], errs[1] = host.Verify(context.Background(), contract.ChallengeRequest{
			URL:  "https://missav.ai/cn/weekly-hot",
			Kind: contract.ChallengeCloudflare,
		})
	}()
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("unexpected errs: %v, %v", errs[0], errs[1])
	}
	if len(drv.configs) != 1 {
		t.Fatalf("concurrent calls should share 1 session, opened=%d", len(drv.configs))
	}
	if !results[0].Passed || !results[1].Passed {
		t.Fatalf("both callers should pass: %+v", results)
	}
	if results[0].HTML != sess.html || results[1].HTML != "" {
		t.Fatalf("concurrent HTML isolation broken: owner=%q waiter=%q", results[0].HTML, results[1].HTML)
	}
}

func TestInjectCookiesBestEffortContinuesOnFailure(t *testing.T) {
	var seen []string
	injectCookiesBestEffort([]contract.CookieDTO{
		{Name: "bad_cookie", Value: "1", Domain: ".missav.ai", SameSite: "None"},
		{Name: "cf_clearance", Value: "ok", Domain: ".missav.ai", Path: "/", Secure: true, HTTPOnly: true},
		{Name: "", Value: "skip", Domain: ".missav.ai"},
		{Name: "session", Value: "s2", Domain: "MISSAV.AI"},
	}, func(c mygo.Cookie) error {
		seen = append(seen, c.Name+":"+c.Domain+":"+c.Path)
		if c.Name == "bad_cookie" {
			return errors.New("simulated SameSite quirk")
		}
		return nil
	})
	want := []string{
		"bad_cookie:.missav.ai:/",
		"cf_clearance:.missav.ai:/",
		"session:missav.ai:/",
	}
	if strings.Join(seen, ",") != strings.Join(want, ",") {
		t.Fatalf("injected cookies = %v, want %v", seen, want)
	}
}

func TestChallengeInteractiveLongWaitDoesNotBailBeforeComplete(t *testing.T) {
	// 模拟用户花超过 GiveUpAttempts（4 轮）完成交互验证，随后目标页先 interactive 再 complete，
	// 必须等到 complete 并返回完整 HTML，不能因总 attempts >= GiveUpAttempts 提前交回空 HTML。
	sess := &fakeChallengeSession{
		ua:   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/135.0.0.0 Safari/537.36 Edg/135.0.0.0",
		html: "<html><body><h1>Verified Content</h1></body></html>",
		cookiesOut: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "fresh", Domain: ".missav.ai", Path: "/", HTTPOnly: true, Secure: true},
		},
		steps: []fakeStep{
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "Just a moment...", ReadyState: "complete", HasCFChlOpt: true, ContentLength: 20}},
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "Just a moment...", ReadyState: "complete", HasCFChlOpt: true, ContentLength: 20}},
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "Just a moment...", ReadyState: "complete", HasCFChlOpt: true, ContentLength: 20}},
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "Just a moment...", ReadyState: "complete", HasCFChlOpt: true, ContentLength: 20}},
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "Just a moment...", ReadyState: "complete", HasCFChlOpt: true, ContentLength: 20}},
			{url: "https://missav.ai/cn/new", probe: nil}, // 跳转过渡态
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "MissAV", ReadyState: "interactive", HasCFChlOpt: false, ContentLength: 15}},
			{url: "https://missav.ai/cn/new", probe: &probePayload{Title: "MissAV", ReadyState: "complete", HasCFChlOpt: false, ContentLength: 260}},
		},
	}
	drv := &fakeChallengeDriver{sessions: []*fakeChallengeSession{sess}}
	host := NewChallengeHost(ChallengeConfig{
		Driver:          drv,
		FirstCheckDelay: time.Millisecond,
		PollInterval:    time.Millisecond,
		GiveUpAttempts:  4,
		MaxAttempts:     20,
	})

	res, err := host.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://missav.ai/cn/new",
		Kind: contract.ChallengeCloudflare,
		Cookies: []contract.CookieDTO{
			{Name: "cf_clearance", Value: "stale", Domain: ".missav.ai", Path: "/"},
			{Name: "missav_session", Value: "sess1", Domain: ".missav.ai", Path: "/"},
		},
	})
	if err != nil {
		t.Fatalf("Verify error: %v", err)
	}
	if !res.Passed || res.HTML != sess.html {
		t.Fatalf("expected full HTML after long interactive challenge, got passed=%v html=%q", res.Passed, res.HTML)
	}
	if sess.shownCount != 1 {
		t.Fatalf("expected challenge window revealed once, got %d", sess.shownCount)
	}
	if len(sess.cookiesSet) != 1 || sess.cookiesSet[0].Name != "missav_session" {
		t.Fatalf("expected stale cf_clearance skipped and session cookie preserved, got %+v", sess.cookiesSet)
	}
	if strings.Contains(buildChallengePreloadJS(true), "navigator") {
		t.Fatal("preload script must not monkey-patch navigator properties")
	}
}

func TestSameChallengePathNormalization(t *testing.T) {
	cases := []struct {
		actual   string
		expected string
		want     bool
	}{
		{"https://missav.ai/dm247/cn/today-hot", "https://missav.ai/cn/today-hot", true},
		{"https://missav.ai/cn/today-hot/", "https://missav.ai/dm247/cn/today-hot", true},
		{"https://missav.ai/DM247/CN/Today-Hot/", "https://missav.ai/cn/today-hot", true},
		{"https://missav.ai/dm247/en/today-hot", "https://missav.ai/cn/today-hot", true},
		{"https://missav.ai/dm247/today-hot", "https://missav.ai/cn/today-hot", true},
		{"https://missav.ai/", "https://missav.ai/cn/saved", false},
		{"about:blank", "https://missav.ai/cn", false},
		{"about:blank", "https://missav.ai/", false},
	}
	for _, tc := range cases {
		if got := sameChallengePath(tc.actual, tc.expected); got != tc.want {
			t.Errorf("sameChallengePath(%q, %q) = %v, want %v", tc.actual, tc.expected, got, tc.want)
		}
	}
}

func TestPlayerHostBridgeEventsAndHeadlessMount(t *testing.T) {
	// 确认嵌入式 player.html 包含离线 hls.js 及核心控制点
	doc := resources.PlayerHTMLDocument()
	if !strings.Contains(doc, "window.__missuPlayer") {
		t.Fatal("player HTML missing window.__missuPlayer API")
	}
	if len(resources.HLSJS) == 0 || strings.Contains(doc, "<!--MISSU_HLS_JS-->") {
		t.Fatal("expected offline hls.min.js to be embedded into PlayerHTMLDocument()")
	}
	if len(resources.IconPNG) < 1000 {
		t.Fatalf("expected embedded 256x256 icon.png, got %d bytes", len(resources.IconPNG))
	}

	var gotProgress atomic.Int64
	var gotCodecErr atomic.Bool
	var gotExternal atomic.Value
	var gotFullscreen atomic.Bool

	host := NewPlayerHost(PlayerCallbacks{
		OnProgress: func(posMs, durMs int64, playing bool) {
			if durMs == 120000 && playing {
				gotProgress.Store(posMs)
			}
		},
		OnToggleFullscreen: func(fs bool) {
			gotFullscreen.Store(fs)
		},
		OnCodecError: func(err PlayerError) {
			if err.CodecSuspected && err.Code == "HEVC_UNSUPPORTED" {
				gotCodecErr.Store(true)
			}
		},
		OnOpenExternalPlayer: func(mediaURL string) {
			gotExternal.Store(mediaURL)
		},
	}, PlayerHostOptions{DisableKeepAwake: true})

	if err := host.Load(PlayerConfig{
		SourceURL:   "http://127.0.0.1:9999/proxy/media?url=test.m3u8",
		OriginalURL: "https://cdn.example/video.m3u8",
		Autoplay:    true,
	}); err != nil {
		t.Fatalf("Load queued before attach failed: %v", err)
	}

	if !host.HandleBridgeMessage(playerBridgePrefix + `{"type":"progress","positionMs":35000,"durationMs":120000,"playing":true}`) {
		t.Fatal("expected progress event handled")
	}
	if gotProgress.Load() != 35000 {
		t.Fatalf("gotProgress = %d, want 35000", gotProgress.Load())
	}

	if !host.HandleBridgeMessage(playerBridgePrefix + `{"type":"toggle_fullscreen","fullscreen":true}`) {
		t.Fatal("expected fullscreen event handled")
	}
	if !gotFullscreen.Load() {
		t.Fatal("expected fullscreen callback true")
	}

	if !host.HandleBridgeMessage(playerBridgePrefix + `{"type":"codec_error","code":"HEVC_UNSUPPORTED","message":"hevc","mediaUrl":"https://cdn.example/video.m3u8"}`) {
		t.Fatal("expected codec_error event handled")
	}
	if !gotCodecErr.Load() {
		t.Fatal("expected OnCodecError invoked")
	}

	if !host.HandleBridgeMessage(playerBridgePrefix + `{"type":"open_external_player","mediaUrl":""}`) {
		t.Fatal("expected open_external_player event handled")
	}
	if got, _ := gotExternal.Load().(string); got != "https://cdn.example/video.m3u8" {
		t.Fatalf("external media URL = %q, want originalUrl fallback", got)
	}

	// 验证在无头 ui.NewTester 中挂载 Element(nil) 不会 panic 且无 Untracked/StaticEffects 告警
	tt := ui.NewTester(func() {
		host.Element(nil)
	}, 640, 360)
	defer tt.Close()
	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signals: %v", untracked)
	}
	if staticEff := tt.StaticEffects(); len(staticEff) > 0 {
		t.Fatalf("unexpected static effects: %v", staticEff)
	}
}
