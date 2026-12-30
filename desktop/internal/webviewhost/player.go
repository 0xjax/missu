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
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	playerBridgePrefix = "__MISSU_PLAYER__:"
	playerEvalTimeout  = 3 * time.Second
	playerEvalQueueCap = 32
)

// PlayerLabels 允许 UI 层传入当前界面语言的本地化播放器文案。
type PlayerLabels struct {
	Quality          string `json:"quality,omitempty"`
	Speed            string `json:"speed,omitempty"`
	Aspect           string `json:"aspect,omitempty"`
	AspectFit        string `json:"aspectFit,omitempty"`
	AspectFill       string `json:"aspectFill,omitempty"`
	Autoplay         string `json:"autoplay,omitempty"`
	AutoplayOn       string `json:"autoplayOn,omitempty"`
	AutoplayOff      string `json:"autoplayOff,omitempty"`
	Muted            string `json:"muted,omitempty"`
	Unmuted          string `json:"unmuted,omitempty"`
	OpenExternal     string `json:"openExternal,omitempty"`
	Retry            string `json:"retry,omitempty"`
	ErrorTitle       string `json:"errorTitle,omitempty"`
	CodecErrorTitle  string `json:"codecErrorTitle,omitempty"`
	CodecErrorDetail string `json:"codecErrorDetail,omitempty"`
}

// PlayerConfig 描述嵌入式 HLS/MP4 播放器的加载与视觉参数。
type PlayerConfig struct {
	SourceURL         string                        `json:"sourceUrl"`
	OriginalURL       string                        `json:"originalUrl,omitempty"`
	Referer           string                        `json:"referer,omitempty"`
	PosterURL         string                        `json:"posterUrl,omitempty"`
	ProxyImageBase    string                        `json:"proxyImageBase,omitempty"`
	InitialPositionMs int64                         `json:"initialPositionMs,omitempty"`
	Autoplay          bool                          `json:"autoplay"`
	Speed             float64                       `json:"speed,omitempty"`
	FillCrop          bool                          `json:"fillCrop,omitempty"`
	Muted             bool                          `json:"muted,omitempty"`
	AccentColor       string                        `json:"accentColor,omitempty"`
	Qualities         []contract.VideoQualityOption `json:"qualities,omitempty"`
	SeekPreview       *contract.SeekPreviewSpec     `json:"seekPreview,omitempty"`
	Labels            PlayerLabels                  `json:"labels,omitempty"`
}

// PlayerError 描述播放器播放错误或 H.265/HEVC 编解码不支持错误。
type PlayerError struct {
	Code           string `json:"code"`
	Message        string `json:"message"`
	MediaURL       string `json:"mediaUrl,omitempty"`
	CodecSuspected bool   `json:"codecSuspected,omitempty"`
}

// PlayerCallbacks 接收来自 player.html 桥接层上报的播放状态与用户交互事件。
type PlayerCallbacks struct {
	OnReady              func()
	OnFirstFrame         func(durationMs int64)
	OnProgress           func(positionMs, durationMs int64, playing bool)
	OnPlayingChanged     func(playing bool)
	OnDuration           func(durationMs int64)
	OnEnded              func()
	OnToggleFullscreen   func(fullscreen bool)
	OnSpeedChanged       func(speed float64)
	OnQualityChanged     func(url string)
	OnFillChanged        func(fill bool)
	OnAutoplayChanged    func(autoplay bool)
	OnMutedChanged       func(muted bool)
	OnToggleFavorite     func()
	OnPreviousEpisode    func()
	OnNextEpisode        func()
	OnCodecError         func(err PlayerError)
	OnOpenExternalPlayer func(mediaURL string)
	OnError              func(err PlayerError)
}

// PlayerHostOptions 控制播放器宿主行为。
type PlayerHostOptions struct {
	// DisableKeepAwake 为 true 时不调用系统 SetKeepAwake（供单元测试使用）。
	DisableKeepAwake bool
	// DevTools 开启 WebView 开发者工具（默认关闭）。
	DevTools bool
	// BaseURL 为 LoadHTML 提供基准源（默认 http://127.0.0.1/，与本地代理同源）。
	BaseURL string
}

type playerBridgeEvent struct {
	Type       string  `json:"type"`
	PositionMs int64   `json:"positionMs,omitempty"`
	DurationMs int64   `json:"durationMs,omitempty"`
	Playing    bool    `json:"playing,omitempty"`
	Fullscreen bool    `json:"fullscreen,omitempty"`
	Speed      float64 `json:"speed,omitempty"`
	URL        string  `json:"url,omitempty"`
	Fill       bool    `json:"fill,omitempty"`
	Autoplay   bool    `json:"autoplay,omitempty"`
	Muted      bool    `json:"muted,omitempty"`
	Code       any     `json:"code,omitempty"`
	Message    string  `json:"message,omitempty"`
	MediaURL   string  `json:"mediaUrl,omitempty"`
}

// PlayerHost 封装基于 MyGo 嵌入式 WebView2 的可复用 HLS/MP4 视频播放器宿主。
// 在 MyGo `ui.View` 中调用 Element(win) 挂载，并通过 `ui.OnCleanup(func() { p.Destroy() })` 自动释放资源。
type PlayerHost struct {
	opts PlayerHostOptions

	mu          sync.Mutex
	wv          *mygo.WebView
	offConsole  func()
	evalCh      chan string
	evalCancel  context.CancelFunc
	ready       bool
	destroyed   bool
	keepAwakeOn bool
	pendingCfg  *PlayerConfig
	lastCfg     *PlayerConfig
	callbacks   PlayerCallbacks
}

// NewPlayerHost 构造播放器宿主实例。
func NewPlayerHost(callbacks PlayerCallbacks, opts PlayerHostOptions) *PlayerHost {
	if strings.TrimSpace(opts.BaseURL) == "" {
		opts.BaseURL = "http://127.0.0.1/"
	}
	return &PlayerHost{
		opts:      opts,
		callbacks: callbacks,
	}
}

// SetCallbacks 运行时更新播放器回调集合。
func (p *PlayerHost) SetCallbacks(callbacks PlayerCallbacks) {
	p.mu.Lock()
	p.callbacks = callbacks
	p.mu.Unlock()
}

// Element 在当前 MyGo 视图树中创建并挂载嵌入式播放器 WebView，同时注册 ui.OnCleanup 保证卸载销毁。
// 若 win 为 nil（例如 ui.NewTester 无头测试），返回纯黑占位框以保持测试安全。
func (p *PlayerHost) Element(win *mygo.Window) ui.Element {
	if win == nil || win.IsDestroyed() || !mygo.WebViewAvailable() {
		ui.OnCleanup(func() { p.Destroy() })
		return ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#000000")))
	}

	wv, err := p.AttachWindow(win)
	if err != nil || wv == nil {
		ui.OnCleanup(func() { p.Destroy() })
		return ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#000000")))
	}
	ui.OnCleanup(func() {
		p.Destroy()
	})
	return ui.WebView(wv).Style(s.Width(s.Fill), s.Height(s.Fill))
}

// AttachWindow 在给定窗口上创建底层 *mygo.WebView 并载入内嵌的 player.html。
func (p *PlayerHost) AttachWindow(win *mygo.Window) (*mygo.WebView, error) {
	if win == nil || win.IsDestroyed() {
		return nil, errors.New("webviewhost/player: window is nil or destroyed")
	}
	if !mygo.WebViewAvailable() {
		return nil, &contract.APIError{
			Code:   contract.ErrUnsupported,
			Detail: "WebView2 runtime is not available",
		}
	}

	p.mu.Lock()
	if p.wv != nil && !p.wv.IsDestroyed() {
		existing := p.wv
		p.mu.Unlock()
		return existing, nil
	}
	p.destroyed = false
	p.ready = false
	p.mu.Unlock()

	devTools := mygo.DevToolsDisabled
	if p.opts.DevTools {
		devTools = mygo.DevToolsEnabled
	}

	wv, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: "#000000",
		Page: mygo.PageOptions{
			DevTools:             devTools,
			Autoplay:             mygo.AutoplayAllow,
			BackgroundThrottling: mygo.ThrottlingOff,
			HighRefreshRate:      true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("webviewhost/player: create WebView: %w", err)
	}

	pg := wv.Page()
	if pg == nil {
		wv.Destroy()
		return nil, errors.New("webviewhost/player: created WebView has nil Page")
	}

	offConsole := pg.OnConsoleMessage(func(m mygo.ConsoleMessage) {
		p.HandleBridgeMessage(m.Text)
	})

	evalCtx, evalCancel := context.WithCancel(context.Background())
	evalCh := make(chan string, playerEvalQueueCap)

	p.mu.Lock()
	if p.destroyed {
		p.mu.Unlock()
		evalCancel()
		offConsole()
		wv.Destroy()
		return nil, errors.New("webviewhost/player: host destroyed during attach")
	}
	p.wv = wv
	p.offConsole = offConsole
	p.evalCh = evalCh
	p.evalCancel = evalCancel
	baseURL := p.resolveBaseURLLocked()
	p.mu.Unlock()

	go runPlayerEvalWorker(evalCtx, wv, evalCh)

	pg.LoadHTML(resources.PlayerHTMLDocument(), baseURL)
	return wv, nil
}

// runPlayerEvalWorker 在独立 goroutine 上顺序执行播放器 JS 指令。
// CRITICAL: 绝不可在主 UI 线程（OnClick / ui.Watch / ui.OnCleanup）同步调用 Page.Eval，
// 否则 MyGo 的 await(ch) 会重入 Win32 消息循环（backend().Step()），在 reactive.flush()
// 或 WebView2 的 Runtime.bindingCalled COM 回调内造成路由切换卡死或重入死锁。
func runPlayerEvalWorker(ctx context.Context, wv *mygo.WebView, ch <-chan string) {
	for {
		select {
		case <-ctx.Done():
			return
		case script, ok := <-ch:
			if !ok || wv == nil || wv.IsDestroyed() {
				return
			}
			pg := wv.Page()
			if pg == nil {
				return
			}
			callCtx, cancel := context.WithTimeout(ctx, playerEvalTimeout)
			_, _ = pg.EvalContext(callCtx, script)
			cancel()
		}
	}
}

// Load 加载或切换视频播放配置；若播放器 HTML 尚未触发 ready，将自动排队并在 ready 后立即下发。
func (p *PlayerHost) Load(cfg PlayerConfig) error {
	if cfg.Speed <= 0 {
		cfg.Speed = 1.0
	}
	if strings.TrimSpace(cfg.AccentColor) == "" {
		cfg.AccentColor = "#E55A7A"
	}

	p.mu.Lock()
	copyCfg := cfg
	p.lastCfg = &copyCfg
	if !p.ready || p.wv == nil || p.wv.IsDestroyed() {
		p.pendingCfg = &copyCfg
		p.mu.Unlock()
		return nil
	}
	p.mu.Unlock()

	return p.enqueueCall("load", copyCfg)
}

// Play 开始或恢复播放。
func (p *PlayerHost) Play() error { return p.evalSimple("play") }

// Pause 暂停播放。
func (p *PlayerHost) Pause() error { return p.evalSimple("pause") }

// TogglePlay 切换播放/暂停。
func (p *PlayerHost) TogglePlay() error { return p.evalSimple("togglePlay") }

// SeekTo 跳转到指定毫秒位置。
func (p *PlayerHost) SeekTo(positionMs int64) error { return p.evalArg("seekTo", positionMs) }

// SeekBy 按相对毫秒偏移快进或快退。
func (p *PlayerHost) SeekBy(deltaMs int64) error { return p.evalArg("seekBy", deltaMs) }

// SetSpeed 设置播放倍速。
func (p *PlayerHost) SetSpeed(speed float64) error { return p.evalArg("setSpeed", speed) }

// SetMuted 设置静音状态。
func (p *PlayerHost) SetMuted(muted bool) error { return p.evalArg("setMuted", muted) }

// SetVolume 设置音量（0.0 ~ 1.0）。
func (p *PlayerHost) SetVolume(volume float64) error { return p.evalArg("setVolume", volume) }

// SetFill 设置画面填充裁切（true）或适应（false）。
func (p *PlayerHost) SetFill(fill bool) error { return p.evalArg("setFill", fill) }

// SetFullscreenState 同步宿主窗口当前全屏状态到播放器图标与样式。
func (p *PlayerHost) SetFullscreenState(fullscreen bool) error {
	return p.evalArg("setFullscreenState", fullscreen)
}

// Destroy 停止播放、释放息屏锁并异步销毁底层 WebView。
// CRITICAL: Destroy 常在 ui.OnCleanup（reactive.flush() 与 WebView2 Runtime.bindingCalled
// 回调栈内，如视频聚焦时按 Esc 返回）被调用。不得同步调用 Page.Eval（重入消息循环）或同步
// 关闭 WebView2 控制器，改为立即停止指令队列并投递到下一轮主循环执行 wv.Destroy()。
func (p *PlayerHost) Destroy() {
	p.mu.Lock()
	p.destroyed = true
	p.ready = false
	p.pendingCfg = nil
	wv := p.wv
	off := p.offConsole
	evalCancel := p.evalCancel
	p.wv = nil
	p.offConsole = nil
	p.evalCh = nil
	p.evalCancel = nil
	wasAwake := p.keepAwakeOn
	p.keepAwakeOn = false
	disableAwake := p.opts.DisableKeepAwake
	p.mu.Unlock()

	if evalCancel != nil {
		evalCancel()
	}
	if wasAwake && !disableAwake {
		_ = platform.SetKeepAwake(false)
	}
	if off != nil {
		off()
	}
	if wv != nil && !wv.IsDestroyed() {
		// NOTE: 从独立 goroutine 调用 wv.Destroy() 会经 MyGo onMain -> loop.post
		// 排到下一轮主线程事件循环执行 destroyWebView，避开当前 reactive.flush() 与 COM 回调栈。
		go wv.Destroy()
	}
}

// HandleBridgeMessage 解析来自 player.html 的桥接事件并分发给回调（公开以支持无头单测）。
func (p *PlayerHost) HandleBridgeMessage(raw string) bool {
	if !strings.HasPrefix(raw, playerBridgePrefix) {
		return false
	}
	payload := strings.TrimPrefix(raw, playerBridgePrefix)
	var ev playerBridgeEvent
	if err := json.Unmarshal([]byte(payload), &ev); err != nil {
		return false
	}

	p.mu.Lock()
	cb := p.callbacks
	lastCfg := p.lastCfg
	var flushCfg *PlayerConfig
	if ev.Type == "ready" {
		p.ready = true
		if p.pendingCfg != nil && p.wv != nil && !p.wv.IsDestroyed() {
			flushCfg = p.pendingCfg
			p.pendingCfg = nil
		}
	}
	p.mu.Unlock()

	if flushCfg != nil {
		_ = p.enqueueCall("load", *flushCfg)
	}

	switch ev.Type {
	case "ready":
		if cb.OnReady != nil {
			cb.OnReady()
		}
	case "first_frame":
		if cb.OnFirstFrame != nil {
			cb.OnFirstFrame(ev.DurationMs)
		}
	case "progress":
		if cb.OnProgress != nil {
			cb.OnProgress(ev.PositionMs, ev.DurationMs, ev.Playing)
		}
	case "playing_changed":
		p.updateKeepAwake(ev.Playing)
		if cb.OnPlayingChanged != nil {
			cb.OnPlayingChanged(ev.Playing)
		}
	case "duration":
		if cb.OnDuration != nil {
			cb.OnDuration(ev.DurationMs)
		}
	case "ended":
		p.updateKeepAwake(false)
		if cb.OnEnded != nil {
			cb.OnEnded()
		}
	case "toggle_fullscreen":
		if cb.OnToggleFullscreen != nil {
			cb.OnToggleFullscreen(ev.Fullscreen)
		}
	case "speed_changed":
		if cb.OnSpeedChanged != nil {
			cb.OnSpeedChanged(ev.Speed)
		}
	case "quality_changed":
		if cb.OnQualityChanged != nil {
			cb.OnQualityChanged(ev.URL)
		}
	case "fill_changed":
		if cb.OnFillChanged != nil {
			cb.OnFillChanged(ev.Fill)
		}
	case "autoplay_changed":
		if cb.OnAutoplayChanged != nil {
			cb.OnAutoplayChanged(ev.Autoplay)
		}
	case "muted_changed":
		if cb.OnMutedChanged != nil {
			cb.OnMutedChanged(ev.Muted)
		}
	case "toggle_favorite":
		if cb.OnToggleFavorite != nil {
			cb.OnToggleFavorite()
		}
	case "prev_episode":
		if cb.OnPreviousEpisode != nil {
			cb.OnPreviousEpisode()
		}
	case "next_episode":
		if cb.OnNextEpisode != nil {
			cb.OnNextEpisode()
		}
	case "codec_error":
		p.updateKeepAwake(false)
		perr := PlayerError{
			Code:           fmt.Sprint(ev.Code),
			Message:        ev.Message,
			MediaURL:       ev.MediaURL,
			CodecSuspected: true,
		}
		if cb.OnCodecError != nil {
			cb.OnCodecError(perr)
		}
		if cb.OnError != nil {
			cb.OnError(perr)
		}
	case "open_external_player":
		target := strings.TrimSpace(ev.MediaURL)
		referer := ""
		if lastCfg != nil {
			if target == "" {
				target = firstNonEmpty(lastCfg.OriginalURL, lastCfg.SourceURL)
			}
			referer = lastCfg.Referer
		}
		if cb.OnOpenExternalPlayer != nil {
			cb.OnOpenExternalPlayer(target)
		} else if target != "" {
			go func() {
				_ = platform.OpenExternalPlayerWithHeaders(target, referer, "")
			}()
		}
	case "error":
		p.updateKeepAwake(false)
		perr := PlayerError{
			Code:     fmt.Sprint(ev.Code),
			Message:  ev.Message,
			MediaURL: ev.MediaURL,
		}
		if cb.OnError != nil {
			cb.OnError(perr)
		}
	default:
		return false
	}
	return true
}

func (p *PlayerHost) updateKeepAwake(active bool) {
	p.mu.Lock()
	if p.opts.DisableKeepAwake || p.keepAwakeOn == active {
		p.mu.Unlock()
		return
	}
	p.keepAwakeOn = active
	p.mu.Unlock()
	_ = platform.SetKeepAwake(active)
}

func (p *PlayerHost) evalSimple(method string) error {
	p.enqueueScript(fmt.Sprintf(`window.__missuPlayer && window.__missuPlayer.%s()`, method))
	return nil
}

func (p *PlayerHost) evalArg(method string, arg any) error {
	return p.enqueueCall(method, arg)
}

func (p *PlayerHost) enqueueCall(method string, arg any) error {
	data, err := json.Marshal(arg)
	if err != nil {
		return err
	}
	p.enqueueScript(fmt.Sprintf(`window.__missuPlayer && window.__missuPlayer.%s(%s)`, method, string(data)))
	return nil
}

func (p *PlayerHost) enqueueScript(script string) {
	p.mu.Lock()
	ch := p.evalCh
	destroyed := p.destroyed
	p.mu.Unlock()
	if destroyed || ch == nil {
		return
	}
	select {
	case ch <- script:
	default:
		// 队列偶发满载时丢弃一条最旧控制指令，确保最新用户操作不阻塞主 UI 线程。
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- script:
		default:
		}
	}
}

func (p *PlayerHost) resolveBaseURLLocked() string {
	if p.lastCfg != nil {
		for _, candidate := range []string{p.lastCfg.ProxyImageBase, p.lastCfg.SourceURL} {
			if u, err := url.Parse(candidate); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
				return u.Scheme + "://" + u.Host + "/"
			}
		}
	}
	return p.opts.BaseURL
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
