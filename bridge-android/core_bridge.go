package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
)

// StartConfig 是 Android 宿主启动 Go 核心引擎时传入的 JSON 配置。
type StartConfig struct {
	DataDir                  string `json:"dataDir"`
	ContentLanguage          string `json:"contentLanguage,omitempty"`
	UserAgent                string `json:"userAgent,omitempty"`
	DisableUTLS              bool   `json:"disableUtls,omitempty"`
	LiteratureCoreDBPath     string `json:"literatureCoreDbPath,omitempty"`
	LiteraturePackJSONPath   string `json:"literaturePackJsonPath,omitempty"`
	LiteratureReleaseBaseURL string `json:"literatureReleaseBaseUrl,omitempty"`
	ArticlesJSONPath         string `json:"articlesJsonPath,omitempty"`
	ECDICTDBPath             string `json:"ecdictDbPath,omitempty"`
}

// StartInfo 是 Go 核心引擎启动后回传给 Android 宿主的回环连接信息。
type StartInfo struct {
	BaseURL string `json:"baseUrl"`
	Token   string `json:"token"`
}

// HostCallbacks 抽象 Android 宿主侧（Kotlin / JNI）提供的人机验证、凭据与 Cookie 同步回调。
type HostCallbacks interface {
	VerifyChallenge(reqJSON string) (string, error)
	LoadCredentials() (string, error)
	ClearCredentials() error
	SyncCookiesToWebView(cookiesJSON string) error
}

// Controller 管理单例 engine.Engine 的启动、配置更新、Cookie 同步与关闭生命周期。
type Controller struct {
	mu     sync.Mutex
	engine *engine.Engine
	cb     HostCallbacks
}

// defaultController 供 Android cgo 导出函数复用。
var defaultController = NewController()

// NewController 创建一个新的桥接控制器实例。
func NewController() *Controller {
	return &Controller{}
}

// Start 解析 cfgJSON 并启动本地回环 Go 核心引擎；若已有运行中实例则先优雅关闭再重启。
func (c *Controller) Start(cfgJSON string, cb HostCallbacks) (string, error) {
	var cfg StartConfig
	trimmed := strings.TrimSpace(cfgJSON)
	if trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &cfg); err != nil {
			return "", fmt.Errorf("bridge: invalid start config json: %w", err)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.engine != nil {
		_ = c.engine.Close()
		c.engine = nil
		c.cb = nil
	}

	var (
		challengeHandler *bridgeChallengeHandler
		credsProvider    contract.CredentialsProvider
	)
	if cb != nil {
		challengeHandler = &bridgeChallengeHandler{cb: cb}
		credsProvider = &bridgeCredentialsProvider{cb: cb}
	}

	opts := engine.Options{
		DataDir:                  cfg.DataDir,
		LiteratureCoreDBPath:     cfg.LiteratureCoreDBPath,
		LiteraturePackJSONPath:   cfg.LiteraturePackJSONPath,
		LiteratureReleaseBaseURL: cfg.LiteratureReleaseBaseURL,
		ArticlesJSONPath:         cfg.ArticlesJSONPath,
		ECDICTDBPath:             cfg.ECDICTDBPath,
		ContentLanguage:          cfg.ContentLanguage,
		UserAgent:                cfg.UserAgent,
		DisableUTLS:              cfg.DisableUTLS,
		Credentials:              credsProvider,
	}
	if challengeHandler != nil {
		opts.ChallengeHandler = challengeHandler
	}

	eng, err := engine.New(opts)
	if err != nil {
		return "", fmt.Errorf("bridge: create engine: %w", err)
	}
	if challengeHandler != nil {
		challengeHandler.setEngine(eng)
	}

	if err := eng.Start(); err != nil {
		_ = eng.Close()
		return "", fmt.Errorf("bridge: start engine: %w", err)
	}

	c.engine = eng
	c.cb = cb

	info := StartInfo{
		BaseURL: eng.BaseURL(),
		Token:   eng.Token(),
	}
	payload, err := json.Marshal(info)
	if err != nil {
		_ = eng.Close()
		c.engine = nil
		c.cb = nil
		return "", fmt.Errorf("bridge: encode start info: %w", err)
	}
	return string(payload), nil
}

// Stop 优雅关闭当前运行中的核心引擎；若未启动则静默返回。
func (c *Controller) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.engine != nil {
		_ = c.engine.Close()
		c.engine = nil
	}
	c.cb = nil
}

// SetContentLanguage 热更新引擎运行时站点语言（如 "cn"、"tw"、"en"、"ja"）。
func (c *Controller) SetContentLanguage(lang string) {
	c.mu.Lock()
	eng := c.engine
	c.mu.Unlock()

	if eng != nil && eng.Config != nil {
		eng.Config.SetContentLanguage(lang)
	}
}

// SyncCookiesFromWebView 将 Android WebView / CookieManager 导出的 CookieDTO JSON 数组导入 Go CookieJar。
func (c *Controller) SyncCookiesFromWebView(cookiesJSON string) error {
	c.mu.Lock()
	eng := c.engine
	c.mu.Unlock()

	if eng == nil {
		return errors.New("bridge: core engine not started")
	}
	trimmed := strings.TrimSpace(cookiesJSON)
	if trimmed == "" {
		return nil
	}
	var cookies []contract.CookieDTO
	if err := json.Unmarshal([]byte(trimmed), &cookies); err != nil {
		return fmt.Errorf("bridge: invalid cookies json: %w", err)
	}
	eng.SyncCookies(cookies)
	return nil
}

// ExportCookies 导出匹配 rawURL 的 Go CookieJar 有效 Cookie，返回 CookieDTO JSON 数组。
func (c *Controller) ExportCookies(rawURL string) (string, error) {
	c.mu.Lock()
	eng := c.engine
	c.mu.Unlock()

	if eng == nil {
		return "", errors.New("bridge: core engine not started")
	}
	cookies := eng.ExportCookies(rawURL)
	if cookies == nil {
		cookies = []contract.CookieDTO{}
	}
	payload, err := json.Marshal(cookies)
	if err != nil {
		return "", fmt.Errorf("bridge: encode exported cookies: %w", err)
	}
	return string(payload), nil
}

// bridgeChallengeHandler 将 core-go 的 ChallengeHandler 转发给宿主回调，并维持 Cookie 双向同步。
type bridgeChallengeHandler struct {
	cb HostCallbacks

	mu  sync.RWMutex
	eng *engine.Engine
}

func (h *bridgeChallengeHandler) setEngine(eng *engine.Engine) {
	h.mu.Lock()
	h.eng = eng
	h.mu.Unlock()
}

func (h *bridgeChallengeHandler) getEngine() *engine.Engine {
	h.mu.RLock()
	eng := h.eng
	h.mu.RUnlock()
	return eng
}

func (h *bridgeChallengeHandler) Verify(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	if err := ctx.Err(); err != nil {
		return contract.ChallengeResult{}, err
	}
	if h.cb == nil {
		return contract.ChallengeResult{}, contract.NewChallengeError("", "host challenge callback not registered")
	}

	eng := h.getEngine()
	if eng != nil {
		if req.UserAgent == "" && eng.Config != nil {
			req.UserAgent = eng.Config.UserAgent()
		}
		if req.AcceptLanguage == "" && eng.Config != nil {
			req.AcceptLanguage = eng.Config.AcceptLanguage()
		}
		if len(req.Cookies) == 0 && eng.CookieJar != nil {
			req.Cookies = eng.CookieJar.Export(req.URL)
		}
	}

	reqBytes, err := json.Marshal(req)
	if err != nil {
		return contract.ChallengeResult{}, fmt.Errorf("bridge: encode challenge request: %w", err)
	}

	respJSON, err := h.cb.VerifyChallenge(string(reqBytes))
	if err != nil {
		return contract.ChallengeResult{}, err
	}
	if strings.TrimSpace(respJSON) == "" {
		return contract.ChallengeResult{Passed: false}, nil
	}

	var res contract.ChallengeResult
	if err := json.Unmarshal([]byte(respJSON), &res); err != nil {
		return contract.ChallengeResult{}, fmt.Errorf("bridge: decode challenge result: %w", err)
	}

	if res.Passed {
		// NOTE: 先合并回传 Cookie 到 Go CookieJar，再按目标 URL 回写到 Android WebView，
		// 确保两侧会话与 cf_clearance 始终一致。
		var toSync []contract.CookieDTO
		if eng != nil && eng.CookieJar != nil {
			if len(res.Cookies) > 0 {
				eng.CookieJar.Import(res.Cookies)
			}
			toSync = eng.CookieJar.Export(req.URL)
		}
		if len(toSync) == 0 && len(res.Cookies) > 0 {
			toSync = res.Cookies
		}
		if len(toSync) > 0 {
			if syncBytes, marshalErr := json.Marshal(toSync); marshalErr == nil {
				_ = h.cb.SyncCookiesToWebView(string(syncBytes))
			}
		}
	}

	return res, nil
}

// bridgeCredentialsProvider 将 core-go 的安全凭据读取/清理转发给 Android 宿主 Keystore 存储。
type bridgeCredentialsProvider struct {
	cb HostCallbacks
}

func (p *bridgeCredentialsProvider) Load() (*contract.Credentials, error) {
	if p.cb == nil {
		return nil, nil
	}
	raw, err := p.cb.LoadCredentials()
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var creds contract.Credentials
	if err := json.Unmarshal([]byte(trimmed), &creds); err != nil {
		return nil, fmt.Errorf("bridge: decode credentials: %w", err)
	}
	if strings.TrimSpace(creds.Email) == "" && strings.TrimSpace(creds.Password) == "" {
		return nil, nil
	}
	return &creds, nil
}

func (p *bridgeCredentialsProvider) Save(_ contract.Credentials) error {
	// NOTE: Android 侧由 Kotlin CredentialStore 直接持久化凭据，Go 桥接层仅按需 Load / Clear。
	return nil
}

func (p *bridgeCredentialsProvider) Clear() error {
	if p.cb == nil {
		return nil
	}
	return p.cb.ClearCredentials()
}

// main 为 c-shared 构建模式所需的空入口。
func main() {}
