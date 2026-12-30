package webviewhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
	"github.com/egoist/mygo"
)

const (
	// DefaultDesktopUserAgent 是 Windows 桌面端首次同步真实 WebView2 UA 前的默认桌面 Chrome UA，
	// 避免 core-go 默认 Android Mobile UA 在桌面端触发额外风控拦截。
	DefaultDesktopUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

	defaultFirstCheckDelay = 300 * time.Millisecond
	defaultPollInterval    = 500 * time.Millisecond
	defaultDOMReadyTimeout = 1 * time.Second
	defaultProbeTimeout    = 2 * time.Second
	defaultHTMLReadTimeout = 10 * time.Second
	defaultGiveUpAttempts  = 12  // 12 × 500ms = 6 秒宽限期
	defaultMaxAttempts     = 120 // 隐藏探针最多等待 60 秒
)

// localizedChallengeTitles 覆盖 Cloudflare / Turnstile 常见本地化挑战页标题（英文/简中/繁中/日文/韩文）。
var localizedChallengeTitles = []string{
	"just a moment",
	"请稍候",
	"請稍候",
	"しばらくお待ちください",
	"잠시만 기다려",
	"attention required",
	"checking your browser",
	"verify you are human",
	"verifying you are human",
	"one more step",
	"security check",
	"ddos-guard",
}

// challengeProbeJS 在目标页内探测 Cloudflare / Turnstile / Kalam(#vb) 与正文状态。
// NOTE: 使用 JSON 序列化避免标题中 `|` 干扰解析，并同时检查 Turnstile iframe 与挑战表单标记。
const challengeProbeJS = `JSON.stringify({
	t: document.title || "",
	r: document.readyState || "",
	c: (typeof window._cf_chl_opt !== "undefined") ||
		!!document.getElementById("challenge-form") ||
		!!document.getElementById("cf-challenge-running") ||
		!!document.getElementById("turnstile-wrapper") ||
		!!document.querySelector('iframe[src*="challenges.cloudflare.com"], .cf-turnstile, input[name="cf-turnstile-response"]'),
	v: (!!document.getElementById("vb")),
	u: (location && location.href) ? location.href : "",
	n: (document.body && document.body.innerText) ? document.body.innerText.trim().length : 0
})`

const readOuterHTMLJS = `(function(){ return document.documentElement ? document.documentElement.outerHTML : ""; })()`

// challengeDarkThemeJS 仅在 WebView2 未原生激活 prefers-color-scheme: dark 时解包挑战页深色规则，
// 避免无谓改写挑战页 DOM 或把浅色验证页文字改成白字白底。
const challengeDarkThemeJS = `(function(){
	var doc=document, root=doc.documentElement;
	if(!root){return -1;}
	if(window.matchMedia&&window.matchMedia("(prefers-color-scheme: dark)").matches){return 1;}
	var st=doc.getElementById("missu-theme");
	if(!st){
		st=doc.createElement("style");
		st.id="missu-theme";
		(doc.head||root).appendChild(st);
	}
	if(st.dataset.rules==="1"){return Number(st.dataset.count||0);}
	var collected=[];
	var walk=function(list){
		for(var i=0;i<list.length;i++){
			var r=list[i];
			if(r.type===4&&/prefers-color-scheme:\s*dark/i.test(r.conditionText||"")){
				for(var j=0;j<r.cssRules.length;j++){collected.push(r.cssRules[j].cssText);}
			}else if(r.cssRules){
				try{walk(r.cssRules);}catch(e){}
			}
		}
	};
	for(var k=0;k<doc.styleSheets.length;k++){
		var rules=null;
		try{rules=doc.styleSheets[k].cssRules;}catch(e){continue;}
		if(rules){walk(rules);}
	}
	if(!collected.length){return 0;}
	var css=collected.join("\n");
	css+="\nhtml,body{background-color:transparent!important}\nhtml{color:#F2F2F2!important}";
	st.textContent=css;
	st.dataset.rules="1";
	st.dataset.count=String(collected.length);
	return collected.length;
})()`

// ChallengeWindowConfig 描述验证窗口创建时的参数。
type ChallengeWindowConfig struct {
	Title          string
	Kind           contract.ChallengeKind
	UserAgent      string
	AcceptLanguage string
	DarkTheme      bool
	Parent         *mygo.Window
}

// ChallengeSession 抽象单次验证窗口会话，使静默探针协议可在无头单元测试中完整验证。
type ChallengeSession interface {
	OnDOMReady(fn func()) (off func())
	OnClosed(fn func()) (off func())
	SetCookies(cookies []contract.CookieDTO) error
	ListCookies(rawURL string) ([]contract.CookieDTO, error)
	LoadURL(rawURL string) error
	Eval(ctx context.Context, script string) (any, error)
	URL() string
	UserAgent() string
	Show()
	Focus()
	Close()
}

// ChallengeDriver 负责判断 WebView2 可用性并按需创建隐藏验证窗口会话。
type ChallengeDriver interface {
	Available() bool
	Open(ctx context.Context, cfg ChallengeWindowConfig) (ChallengeSession, error)
}

// ChallengeConfig 配置 ChallengeHost 的轮询节拍、超时、窗口归属与驱动。
type ChallengeConfig struct {
	Driver          ChallengeDriver
	ParentWindow    func() *mygo.Window
	IsDarkTheme     func() bool
	WindowTitle     string
	WindowTitleFunc func() string
	FirstCheckDelay time.Duration
	PollInterval    time.Duration
	DOMReadyTimeout time.Duration
	ProbeTimeout    time.Duration
	HTMLReadTimeout time.Duration
	PassLease       time.Duration
	GiveUpAttempts  int
	MaxAttempts     int
	Now             func() time.Time
}

type probePayload struct {
	Title         string `json:"t"`
	ReadyState    string `json:"r"`
	HasCFChlOpt   bool   `json:"c"`
	HasAccessBtn  bool   `json:"v"`
	URL           string `json:"u"`
	ContentLength int    `json:"n"`
}

func (p *probePayload) isCloudflareChallenge() bool {
	if p == nil {
		return false
	}
	if p.HasCFChlOpt {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(p.Title))
	for _, token := range localizedChallengeTitles {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// ShouldRevealChallenge 按 Missu 实测静默探针规则决定是否将隐藏窗口显形：
// 确认遇到交互式挑战立即显形；空白页或无法识别页持续满宽限期（默认 6 秒）后才显形。
func ShouldRevealChallenge(challengePage, blankPage, identifiedPage bool, attempts, giveUpAttempts int) bool {
	if giveUpAttempts <= 0 {
		giveUpAttempts = defaultGiveUpAttempts
	}
	return challengePage || ((blankPage || !identifiedPage) && attempts >= giveUpAttempts)
}

type inflightChallenge struct {
	done   chan struct{}
	result contract.ChallengeResult
	err    error
}

var _ contract.ChallengeHandler = (*ChallengeHost)(nil)

// ChallengeHost 在 Windows 桌面端实现 contract.ChallengeHandler。
// 默认保持隐藏窗口执行静默探针；仅在确认交互式挑战或 6 秒空白超时时显形。
// NOTE: 保留并发单飞合并（inflight），不对顺序请求做空 HTML 租约短路，
// 避免 Cloudflare 仅因 Go TLS 指纹拦截时短时间切换筛选条件立刻报错。
type ChallengeHost struct {
	cfg ChallengeConfig

	mu       sync.Mutex
	inflight map[string]*inflightChallenge
	// serialMu 确保同一时刻最多打开一个验证窗口，避免多源并发请求互相覆盖焦点。
	serialMu sync.Mutex
}

// NewChallengeHost 创建人机验证宿主；若未传入 Driver，默认使用 MyGo WebView2 驱动。
func NewChallengeHost(cfg ChallengeConfig) *ChallengeHost {
	if cfg.Driver == nil {
		cfg.Driver = MyGoChallengeDriver{}
	}
	if cfg.WindowTitle == "" {
		cfg.WindowTitle = "Missu — 安全验证"
	}
	if cfg.FirstCheckDelay <= 0 {
		cfg.FirstCheckDelay = defaultFirstCheckDelay
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaultPollInterval
	}
	if cfg.DOMReadyTimeout <= 0 {
		cfg.DOMReadyTimeout = defaultDOMReadyTimeout
	}
	if cfg.ProbeTimeout <= 0 {
		cfg.ProbeTimeout = defaultProbeTimeout
	}
	if cfg.HTMLReadTimeout <= 0 {
		cfg.HTMLReadTimeout = defaultHTMLReadTimeout
	}
	if cfg.GiveUpAttempts <= 0 {
		cfg.GiveUpAttempts = defaultGiveUpAttempts
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultMaxAttempts
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &ChallengeHost{
		cfg:      cfg,
		inflight: make(map[string]*inflightChallenge),
	}
}

// Verify 执行 Missu 静默探针与人机验证流程，返回最新 Cookies、FinalUA 与目标页 HTML。
func (h *ChallengeHost) Verify(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	if strings.TrimSpace(req.URL) == "" {
		return contract.ChallengeResult{}, &contract.APIError{
			Code:   contract.ErrInvalidArgument,
			Detail: "challenge request URL is empty",
		}
	}
	if !h.cfg.Driver.Available() {
		return contract.ChallengeResult{}, &contract.APIError{
			Code:   contract.ErrUnsupported,
			Detail: "WebView2 runtime is not available",
		}
	}

	key := challengeCoordinationKey(req)

	h.mu.Lock()
	if existing, ok := h.inflight[key]; ok {
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return contract.ChallengeResult{}, ctx.Err()
		case <-existing.done:
			res := existing.result
			// NOTE: 非发起者共享的是同源通行证，不得复用发起者 URL 的 HTML 正文。
			res.HTML = ""
			res.Cookies = cloneCookies(res.Cookies)
			return res, existing.err
		}
	}

	flight := &inflightChallenge{done: make(chan struct{})}
	h.inflight[key] = flight
	h.mu.Unlock()

	res, err := h.runSerialized(ctx, req)

	h.mu.Lock()
	delete(h.inflight, key)
	flight.result = res
	flight.err = err
	close(flight.done)
	h.mu.Unlock()

	return res, err
}

func (h *ChallengeHost) runSerialized(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	h.serialMu.Lock()
	defer h.serialMu.Unlock()

	if err := ctx.Err(); err != nil {
		return contract.ChallengeResult{}, err
	}

	dark := false
	if h.cfg.IsDarkTheme != nil {
		dark = h.cfg.IsDarkTheme()
	}
	var parent *mygo.Window
	if h.cfg.ParentWindow != nil {
		parent = h.cfg.ParentWindow()
	}

	title := h.cfg.WindowTitle
	if h.cfg.WindowTitleFunc != nil {
		if dynamicTitle := strings.TrimSpace(h.cfg.WindowTitleFunc()); dynamicTitle != "" {
			title = dynamicTitle
		}
	}

	sess, err := h.cfg.Driver.Open(ctx, ChallengeWindowConfig{
		Title:          title,
		Kind:           req.Kind,
		UserAgent:      req.UserAgent,
		AcceptLanguage: req.AcceptLanguage,
		DarkTheme:      dark,
		Parent:         parent,
	})
	if err != nil {
		return contract.ChallengeResult{}, err
	}
	defer sess.Close()

	domReadyCh := make(chan struct{}, 1)
	offReady := sess.OnDOMReady(func() {
		select {
		case domReadyCh <- struct{}{}:
		default:
		}
	})
	defer offReady()

	closedCh := make(chan struct{})
	var closeOnce sync.Once
	offClosed := sess.OnClosed(func() {
		closeOnce.Do(func() { close(closedCh) })
	})
	defer offClosed()

	// CRITICAL: 等待初始 about:blank 触发 OnDOMReady 后再串行注入 Cookies，
	// 规避 Windows WebView2 CookieManager 尚未就绪时的竞态丢 Cookie 问题。
	select {
	case <-domReadyCh:
	case <-closedCh:
		return contract.ChallengeResult{Passed: false}, nil
	case <-ctx.Done():
		return contract.ChallengeResult{}, ctx.Err()
	case <-time.After(h.cfg.DOMReadyTimeout):
	}

	if inject := filterCookiesForInjection(req.Cookies, h.cfg.Now()); len(inject) > 0 {
		if err := sess.SetCookies(inject); err != nil {
			return contract.ChallengeResult{}, fmt.Errorf("webviewhost/challenge: inject cookies: %w", err)
		}
	}

	if err := sess.LoadURL(req.URL); err != nil {
		return contract.ChallengeResult{}, fmt.Errorf("webviewhost/challenge: load target URL: %w", err)
	}

	if err := sleepWithCancel(ctx, closedCh, h.cfg.FirstCheckDelay); err != nil {
		if errors.Is(err, errSessionClosed) {
			return contract.ChallengeResult{Passed: false}, nil
		}
		return contract.ChallengeResult{}, err
	}

	isAccessButton := req.Kind == contract.ChallengeAccessButton
	revealed := false
	sawInteractiveChallenge := false
	darkRulesApplied := false
	nonChallengeAttempts := 0

	for attempts := 1; ; attempts++ {
		select {
		case <-closedCh:
			return contract.ChallengeResult{Passed: false}, nil
		case <-ctx.Done():
			return contract.ChallengeResult{}, ctx.Err()
		default:
		}

		probe := h.evalProbe(ctx, sess)
		currentURL := strings.TrimSpace(sess.URL())
		if currentURL == "" && probe != nil {
			currentURL = strings.TrimSpace(probe.URL)
		}
		ready := ""
		contentLen := 0
		if probe != nil {
			ready = probe.ReadyState
			contentLen = probe.ContentLength
		}

		onTarget := sameChallengePath(currentURL, req.URL)
		challengePage := (probe != nil && probe.isCloudflareChallenge()) ||
			(isAccessButton && probe != nil && probe.HasAccessBtn)

		if challengePage {
			sawInteractiveChallenge = true
			nonChallengeAttempts = 0
		} else if probe != nil {
			nonChallengeAttempts++
		}

		blankPage := probe != nil && ready == "complete" && contentLen == 0
		identifiedPage := probe != nil

		if !revealed && ShouldRevealChallenge(challengePage, blankPage, identifiedPage, attempts, h.cfg.GiveUpAttempts) {
			revealed = true
			sess.Show()
			sess.Focus()
		}

		if challengePage && dark && !darkRulesApplied {
			if n := h.applyDarkTheme(ctx, sess); n > 0 {
				darkRulesApplied = true
			}
		}

		switch {
		// 首选结局：目标页已完整渲染出非空正文，直接带回 outerHTML + Cookies + UA。
		case !challengePage && ready == "complete" && onTarget && contentLen > 0:
			html := strings.TrimSpace(h.readOuterHTML(ctx, sess))
			if looksLikeChallengeHTML(html) {
				// 页面仍在挑战页（或刚进入二次校验跳转）：视为交互挑战继续等待。
				sawInteractiveChallenge = true
				nonChallengeAttempts = 0
				if !revealed {
					revealed = true
					sess.Show()
					sess.Focus()
				}
				break
			}
			return h.buildSuccessResult(sess, req.Kind, req.URL, currentURL, html)

		// 通过交互验证后跳转到规范路径或首页：交回最新 Cookies 与 UA 让 Go 重试，
		// 避免把“刚过完人机验证后的 302 跳转（如登录失效回首页）”误判为验证失败。
		case !challengePage && ready == "complete" && !onTarget && sawInteractiveChallenge && nonChallengeAttempts >= min(4, h.cfg.GiveUpAttempts):
			return h.buildSuccessResult(sess, req.Kind, req.URL, currentURL, "")

		// 未触发挑战就重定向去其他页面满宽限期：不再空等。
		case !challengePage && ready == "complete" && !onTarget && !sawInteractiveChallenge && nonChallengeAttempts >= h.cfg.GiveUpAttempts:
			return contract.ChallengeResult{Passed: false}, nil

		// 已识别非空普通页但长期未 complete（例如第三方资源卡住 onload）：
		// 使用离开挑战页后的 nonChallengeAttempts 计数，宽限期后优先尝试提取已渲染正文，否则交回 Cookies 重试。
		case !challengePage && !blankPage && identifiedPage && nonChallengeAttempts >= h.cfg.GiveUpAttempts:
			html := ""
			if onTarget && contentLen > 0 {
				candidate := strings.TrimSpace(h.readOuterHTML(ctx, sess))
				if candidate != "" && !looksLikeChallengeHTML(candidate) {
					html = candidate
				}
			}
			return h.buildSuccessResult(sess, req.Kind, req.URL, currentURL, html)

		// 隐藏探针从未出现交互挑战且超过总超时：判负退出。
		case attempts >= h.cfg.MaxAttempts && !sawInteractiveChallenge:
			return contract.ChallengeResult{Passed: false}, nil
		}

		if err := sleepWithCancel(ctx, closedCh, h.cfg.PollInterval); err != nil {
			if errors.Is(err, errSessionClosed) {
				return contract.ChallengeResult{Passed: false}, nil
			}
			return contract.ChallengeResult{}, err
		}
	}
}

func (h *ChallengeHost) buildSuccessResult(sess ChallengeSession, kind contract.ChallengeKind, targetURL, currentURL, html string) (contract.ChallengeResult, error) {
	cookies, err := sess.ListCookies(targetURL)
	if err != nil {
		// NOTE: 读取 Cookie 失败不丢弃已渲染 HTML，但尽量回传已拿到的 UA。
		cookies = nil
	}
	if currentURL != "" && differentCookieHost(targetURL, currentURL) {
		if extra, extraErr := sess.ListCookies(currentURL); extraErr == nil && len(extra) > 0 {
			cookies = mergeCookies(cookies, extra)
		}
	}
	finalUA := strings.TrimSpace(sess.UserAgent())
	// NOTE: Kalam 使用源站专属移动端 UA 门禁，不得覆盖桌面端全局 RuntimeConfig.UserAgent。
	if kind == contract.ChallengeAccessButton {
		finalUA = ""
	}
	return contract.ChallengeResult{
		Passed:  true,
		HTML:    html,
		Cookies: cookies,
		FinalUA: finalUA,
	}, nil
}

func (h *ChallengeHost) evalProbe(ctx context.Context, sess ChallengeSession) *probePayload {
	evalCtx, cancel := context.WithTimeout(ctx, h.cfg.ProbeTimeout)
	defer cancel()

	raw, err := sess.Eval(evalCtx, challengeProbeJS)
	if err != nil || raw == nil {
		return nil
	}
	str, ok := raw.(string)
	if !ok || strings.TrimSpace(str) == "" {
		return nil
	}
	var p probePayload
	if err := json.Unmarshal([]byte(str), &p); err != nil {
		return nil
	}
	return &p
}

func (h *ChallengeHost) readOuterHTML(ctx context.Context, sess ChallengeSession) string {
	evalCtx, cancel := context.WithTimeout(ctx, h.cfg.HTMLReadTimeout)
	defer cancel()

	raw, err := sess.Eval(evalCtx, readOuterHTMLJS)
	if err != nil || raw == nil {
		return ""
	}
	s, _ := raw.(string)
	return s
}

func (h *ChallengeHost) applyDarkTheme(ctx context.Context, sess ChallengeSession) int {
	evalCtx, cancel := context.WithTimeout(ctx, h.cfg.ProbeTimeout)
	defer cancel()

	raw, err := sess.Eval(evalCtx, challengeDarkThemeJS)
	if err != nil || raw == nil {
		return 0
	}
	switch v := raw.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

var errSessionClosed = errors.New("challenge session closed")

func sleepWithCancel(ctx context.Context, closedCh <-chan struct{}, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-closedCh:
		return errSessionClosed
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func challengeCoordinationKey(req contract.ChallengeRequest) string {
	u, err := url.Parse(req.URL)
	if err != nil || u.Host == "" {
		return strings.ToLower(req.URL) + ":" + string(req.Kind)
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + ":" + string(req.Kind)
}

func normalizeChallengePath(rawPath string) string {
	lower := strings.ToLower(strings.TrimSpace(rawPath))
	p := contract.ContentPath(lower)
	return strings.TrimRight(p, "/")
}

func sameChallengePath(actual, expected string) bool {
	if strings.TrimSpace(actual) == "" || strings.TrimSpace(expected) == "" {
		return false
	}
	ua, errA := url.Parse(actual)
	ub, errB := url.Parse(expected)
	if errA != nil || errB != nil {
		return false
	}
	if ua.Opaque != "" || ub.Opaque != "" {
		return false
	}
	if ua.Scheme != "" && !strings.EqualFold(ua.Scheme, "http") && !strings.EqualFold(ua.Scheme, "https") {
		return false
	}
	if ub.Scheme != "" && !strings.EqualFold(ub.Scheme, "http") && !strings.EqualFold(ub.Scheme, "https") {
		return false
	}
	return normalizeChallengePath(ua.Path) == normalizeChallengePath(ub.Path)
}

func cloneCookies(in []contract.CookieDTO) []contract.CookieDTO {
	if len(in) == 0 {
		return nil
	}
	out := make([]contract.CookieDTO, len(in))
	copy(out, in)
	return out
}

// isCloudflareChallengeCookie 识别 Cloudflare 自身签发的验证/风控 Cookie。
// NOTE: 当 Go 请求被拦截拉起 WebView2 时，CookieJar 中旧的 cf_clearance / __cf_bm 已失效或绑定旧指纹，
// 不应反灌回 WebView2，以免覆盖 WebView2 自身更鲜活的通行证或触发 2 秒 settle 空转。
func isCloudflareChallengeCookie(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "cf_clearance" ||
		lower == "__cf_bm" ||
		lower == "__cfwaitingroom" ||
		strings.HasPrefix(lower, "cf_chl_")
}

func filterCookiesForInjection(cookies []contract.CookieDTO, now time.Time) []contract.CookieDTO {
	if len(cookies) == 0 {
		return nil
	}
	out := make([]contract.CookieDTO, 0, len(cookies))
	for _, c := range cookies {
		if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.Domain) == "" {
			continue
		}
		if isCloudflareChallengeCookie(c.Name) {
			continue
		}
		if !c.Expires.IsZero() && !c.Expires.After(now) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func differentCookieHost(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil || ua == nil || ub == nil {
		return false
	}
	if !strings.EqualFold(ub.Scheme, "http") && !strings.EqualFold(ub.Scheme, "https") {
		return false
	}
	ha := strings.ToLower(ua.Hostname())
	hb := strings.ToLower(ub.Hostname())
	return ha != "" && hb != "" && ha != hb
}

func mergeCookies(primary, extra []contract.CookieDTO) []contract.CookieDTO {
	if len(extra) == 0 {
		return primary
	}
	seen := make(map[string]int, len(primary)+len(extra))
	out := make([]contract.CookieDTO, 0, len(primary)+len(extra))
	add := func(c contract.CookieDTO) {
		k := strings.ToLower(strings.TrimSpace(c.Domain)) + "\x00" + strings.TrimSpace(c.Path) + "\x00" + strings.TrimSpace(c.Name)
		if idx, ok := seen[k]; ok {
			out[idx] = c
			return
		}
		seen[k] = len(out)
		out = append(out, c)
	}
	for _, c := range primary {
		add(c)
	}
	for _, c := range extra {
		add(c)
	}
	return out
}

// looksLikeChallengeHTML 二次防线：拦截竞态下读到的 Cloudflare 挑战页 HTML，防止被误当作正文消费。
func looksLikeChallengeHTML(rawHTML string) bool {
	trimmed := strings.TrimSpace(rawHTML)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "window._cf_chl_opt") ||
		strings.Contains(lower, `id="challenge-form"`) ||
		strings.Contains(lower, `id="cf-challenge-running"`) ||
		strings.Contains(lower, "challenges.cloudflare.com/turnstile") {
		return true
	}
	if idx := strings.Index(lower, "<title>"); idx >= 0 {
		rest := lower[idx+len("<title>"):]
		if end := strings.Index(rest, "</title>"); end >= 0 {
			title := strings.TrimSpace(rest[:end])
			for _, token := range localizedChallengeTitles {
				if strings.Contains(title, token) {
					return true
				}
			}
		}
	}
	return false
}

// buildChallengePreloadJS 仅同步无害的 color-scheme 提示；
// CRITICAL: 绝不对 navigator.language / navigator.languages 做 Object.defineProperty 劫持，
// 否则 Cloudflare Turnstile 反机器人检测会判定 navigator 被篡改并导致验证循环失败。
func buildChallengePreloadJS(darkTheme bool) string {
	scheme := "light"
	if darkTheme {
		scheme = "dark"
	}
	return fmt.Sprintf(`(function(){
	try {
		var applyScheme = function(){ if (document.documentElement) document.documentElement.style.colorScheme = %q; };
		applyScheme();
		document.addEventListener("DOMContentLoaded", applyScheme, { once: true });
	} catch (_) {}
})();`, scheme)
}

// MyGoChallengeDriver 使用 MyGo 隐藏窗口 + Windows WebView2 实现真实 ChallengeDriver。
type MyGoChallengeDriver struct{}

func (MyGoChallengeDriver) Available() bool {
	return mygo.WebViewAvailable()
}

func (MyGoChallengeDriver) Open(_ context.Context, cfg ChallengeWindowConfig) (ChallengeSession, error) {
	if !mygo.WebViewAvailable() {
		return nil, &contract.APIError{
			Code:   contract.ErrUnsupported,
			Detail: "WebView2 runtime is not available",
		}
	}
	// CRITICAL: Cloudflare 挑战页必须使用 Windows WebView2 原生真实 UA（留空不覆盖），
	// 使 HTTP User-Agent 与 Sec-CH-UA-Platform("Windows")、navigator.platform("Win32") 和 TLS 指纹一致；
	// 仅 Kalam 专属移动端门禁（ChallengeAccessButton）按需保留其源站 UA。
	pageUA := ""
	if cfg.Kind == contract.ChallengeAccessButton {
		pageUA = strings.TrimSpace(cfg.UserAgent)
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           cfg.Title,
		URL:             "about:blank",
		Width:           520,
		Height:          680,
		MinWidth:        420,
		MinHeight:       520,
		Hidden:          true,
		Parent:          cfg.Parent,
		BackgroundColor: "light-dark(#f8f4f5, #181214)",
		Page: mygo.PageOptions{
			UserAgent:            pageUA,
			PreloadScript:        buildChallengePreloadJS(cfg.DarkTheme),
			BackgroundThrottling: mygo.ThrottlingOff,
		},
	})
	if win == nil || win.Page() == nil {
		return nil, errors.New("webviewhost/challenge: failed to create MyGo challenge window")
	}
	return &mygoChallengeSession{win: win, page: win.Page()}, nil
}

type mygoChallengeSession struct {
	win  *mygo.Window
	page *mygo.Page
}

func (s *mygoChallengeSession) OnDOMReady(fn func()) func() {
	return s.page.OnDOMReady(fn)
}

func (s *mygoChallengeSession) OnClosed(fn func()) func() {
	return s.win.OnClosed(fn)
}

func (s *mygoChallengeSession) SetCookies(cookies []contract.CookieDTO) error {
	injectCookiesBestEffort(cookies, mygo.Cookies.Set)
	return nil
}

func injectCookiesBestEffort(cookies []contract.CookieDTO, setFn func(mygo.Cookie) error) {
	for _, c := range cookies {
		name := strings.TrimSpace(c.Name)
		domain := strings.ToLower(strings.TrimSpace(c.Domain))
		if name == "" || domain == "" {
			continue
		}
		path := strings.TrimSpace(c.Path)
		if path == "" || !strings.HasPrefix(path, "/") {
			path = "/"
		}
		sameSite := toMyGoSameSite(c.SameSite)
		if sameSite == mygo.CookieSameSiteNone && !c.Secure {
			sameSite = ""
		}
		if strings.HasPrefix(name, "__Host-") {
			if !c.Secure {
				continue
			}
			domain = strings.TrimPrefix(domain, ".")
			path = "/"
		}
		if strings.HasPrefix(name, "__Secure-") && !c.Secure {
			continue
		}
		// NOTE: 单个 Cookie 因 Domain/SameSite 差异写入失败不应阻断整次验证，按条目尽力注入。
		_ = setFn(mygo.Cookie{
			Name:     name,
			Value:    c.Value,
			Domain:   domain,
			Path:     path,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: sameSite,
		})
	}
}

func (s *mygoChallengeSession) ListCookies(rawURL string) ([]contract.CookieDTO, error) {
	list, err := mygo.Cookies.List(mygo.CookieFilter{URL: rawURL})
	if err != nil {
		return nil, err
	}
	out := make([]contract.CookieDTO, 0, len(list))
	for _, c := range list {
		out = append(out, contract.CookieDTO{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: string(c.SameSite),
		})
	}
	return out, nil
}

func (s *mygoChallengeSession) LoadURL(rawURL string) error {
	return s.page.LoadURL(rawURL)
}

func (s *mygoChallengeSession) Eval(ctx context.Context, script string) (any, error) {
	return s.page.EvalContext(ctx, script)
}

func (s *mygoChallengeSession) URL() string {
	return s.page.URL()
}

func (s *mygoChallengeSession) UserAgent() string {
	return s.page.UserAgent()
}

func (s *mygoChallengeSession) Show() {
	if !s.win.IsDestroyed() {
		s.win.Show()
	}
}

func (s *mygoChallengeSession) Focus() {
	if !s.win.IsDestroyed() {
		s.win.Focus()
	}
}

func (s *mygoChallengeSession) Close() {
	if !s.win.IsDestroyed() {
		s.win.Close()
	}
}

func toMyGoSameSite(raw string) mygo.CookieSameSite {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "strict":
		return mygo.CookieSameSiteStrict
	case "none":
		return mygo.CookieSameSiteNone
	case "lax":
		return mygo.CookieSameSiteLax
	default:
		return ""
	}
}
