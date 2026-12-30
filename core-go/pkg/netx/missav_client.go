package netx

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
)

const missavSourceName = "missav"

// missavChallengeTitleRe 与 MissavClient.kt 保持一致：只认 CF 挑战页明确信号，裸 403 不算挑战。
var missavChallengeTitleRe = regexp.MustCompile(`(?i)<title>\s*Just a moment\.\.\.\s*</title>`)

// MissavClientOptions 配置 MissavHTTPClient。
type MissavClientOptions struct {
	HTTPClient *http.Client
	CookieJar  http.CookieJar
	Config     *contract.RuntimeConfig
	BaseURL    string
	UserAgent  string
}

// MissavHTTPClient 与 Android MissavClient.kt 保持 1:1 语义一致：
// - FetchHTML：302 回 `/` 判定为 ErrSessionExpired；裸 403 不是挑战。
// - RequestJSON：支持 rawPath；401 统一判定为 ErrSessionExpired。
// - PostForm：支持绝对 URL action（如片单删除表单）与相对语言路径；401 判定为 ErrSessionExpired。
// - ClearCookies：清空底层 CookieJar。
type MissavHTTPClient struct {
	client            *http.Client
	jar               http.CookieJar
	cfg               *contract.RuntimeConfig
	baseURL           string
	userAgentOverride string
}

// NewMissavHTTPClient 创建 MissAV 专用 HTTP 客户端。
func NewMissavHTTPClient(opts MissavClientOptions) *MissavHTTPClient {
	cfg := opts.Config
	if cfg == nil {
		cfg = contract.NewRuntimeConfig()
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = contract.MissavBaseURL
	}
	jar := opts.CookieJar
	if jar == nil && opts.HTTPClient != nil {
		jar = opts.HTTPClient.Jar
	}
	if jar == nil {
		jar, _ = NewDiskCookieJar("")
	}

	var client *http.Client
	if opts.HTTPClient != nil {
		cp := *opts.HTTPClient
		cp.Jar = jar
		if cp.Timeout == 0 {
			cp.Timeout = 20 * time.Second
		}
		client = &cp
	} else {
		client = &http.Client{
			Jar:       jar,
			Timeout:   20 * time.Second,
			Transport: NewUTLSTransport(UTLSConfig{}),
		}
	}

	return &MissavHTTPClient{
		client:            client,
		jar:               jar,
		cfg:               cfg,
		baseURL:           baseURL,
		userAgentOverride: strings.TrimSpace(opts.UserAgent),
	}
}

// BaseURL 返回当前客户端绑定的源站基址。
func (c *MissavHTTPClient) BaseURL() string { return c.baseURL }

// Config 返回关联的运行时配置。
func (c *MissavHTTPClient) Config() *contract.RuntimeConfig { return c.cfg }

// CookieJar 返回关联的 CookieJar。
func (c *MissavHTTPClient) CookieJar() http.CookieJar { return c.jar }

// ClearCookies 清空 CookieJar。
func (c *MissavHTTPClient) ClearCookies() {
	if clearable, ok := c.jar.(ClearableCookieJar); ok {
		clearable.Clear()
	}
}

// ClearSessionCookies 仅清空 MissAV 本域会话 Cookie，保留 cf_clearance 与其他内容源的 Cookie。
func (c *MissavHTTPClient) ClearSessionCookies() {
	if sc, ok := c.jar.(SessionClearableCookieJar); ok {
		if u, err := url.Parse(c.baseURL); err == nil && u.Hostname() != "" {
			sc.ClearHostSessionCookies(u.Hostname())
			return
		}
	}
	c.ClearCookies()
}

// FetchHTML 请求语言化后的 HTML 页面。
func (c *MissavHTTPClient) FetchHTML(ctx context.Context, path string) (string, error) {
	targetURL := c.localizedURL(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", c.cfg.AcceptLanguage())

	resp, err := c.client.Do(req)
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	rawBytes, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return "", contract.NewNetworkError(missavSourceName, readErr)
	}
	body := string(rawBytes)

	if isMissavChallenge(resp, body) {
		return "", contract.NewChallengeError(missavSourceName, targetURL)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", contract.NewHTTPStatusError(missavSourceName, resp.StatusCode, bodySnippet(body))
	}
	finalPath := "/"
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.Path != "" {
		finalPath = resp.Request.URL.Path
	}
	// NOTE: 受保护页面被 302 回首页 `/` = 登录态失效（与 MissavClient.kt 完全一致）。
	if finalPath == "/" && strings.TrimSpace(path) != "" && path != "/" {
		return "", contract.NewSessionExpiredError(missavSourceName)
	}
	return body, nil
}

// RequestJSON 发起 JSON GET / POST / DELETE 请求。
// rawPath=true 时直接拼接根路径（如 `/api/items/...`），不加语言前缀。
func (c *MissavHTTPClient) RequestJSON(ctx context.Context, method, path, body string, rawPath bool) (string, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	var bodyReader io.Reader
	switch method {
	case http.MethodGet, http.MethodDelete:
		bodyReader = nil
	case http.MethodPost:
		bodyReader = strings.NewReader(body)
	default:
		return "", &contract.APIError{
			Code:      contract.ErrInvalidArgument,
			Source:    missavSourceName,
			Detail:    "unsupported method: " + method,
			Retryable: false,
		}
	}

	targetURL := c.localizedURL(path)
	if rawPath {
		targetURL = c.baseURL + path
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", c.baseURL)
	req.Header.Set("Referer", c.referer())
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	rawBytes, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return "", contract.NewNetworkError(missavSourceName, readErr)
	}
	text := string(rawBytes)

	if isMissavChallenge(resp, text) {
		return "", contract.NewChallengeError(missavSourceName, targetURL)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return "", contract.NewSessionExpiredError(missavSourceName)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", contract.NewHTTPStatusError(missavSourceName, resp.StatusCode, bodySnippet(text))
	}
	return text, nil
}

// PostJSON 是带语言前缀的 JSON POST 快捷方式（登录等接口使用）。
func (c *MissavHTTPClient) PostJSON(ctx context.Context, path, body string) (string, error) {
	return c.RequestJSON(ctx, http.MethodPost, path, body, false)
}

// PostForm 发起 Blade 表单 POST，支持绝对 URL action（不二次拼接语言前缀）。
func (c *MissavHTTPClient) PostForm(ctx context.Context, path string, fields map[string]string) (string, error) {
	targetURL := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		targetURL = c.localizedURL(path)
	}

	form := url.Values{}
	for k, v := range fields {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Origin", c.baseURL)
	req.Header.Set("Referer", c.referer())
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", contract.NewNetworkError(missavSourceName, err)
	}
	rawBytes, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return "", contract.NewNetworkError(missavSourceName, readErr)
	}
	text := string(rawBytes)

	if isMissavChallenge(resp, text) {
		return "", contract.NewChallengeError(missavSourceName, targetURL)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return "", contract.NewSessionExpiredError(missavSourceName)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", contract.NewHTTPStatusError(missavSourceName, resp.StatusCode, bodySnippet(text))
	}
	return text, nil
}

func (c *MissavHTTPClient) localizedURL(path string) string {
	return c.baseURL + c.cfg.LocalizedPath(path)
}

func (c *MissavHTTPClient) referer() string {
	lang := c.cfg.ContentLanguage()
	if lang == "tw" {
		return c.baseURL + "/"
	}
	return c.baseURL + "/" + lang + "/"
}

func (c *MissavHTTPClient) userAgent() string {
	if c.userAgentOverride != "" {
		return c.userAgentOverride
	}
	return c.cfg.UserAgent()
}

// isMissavChallenge 严格只认 CF 明确信号；裸 403 绝不判定为挑战。
func isMissavChallenge(resp *http.Response, body string) bool {
	return strings.EqualFold(resp.Header.Get("cf-mitigated"), "challenge") ||
		missavChallengeTitleRe.MatchString(body)
}
