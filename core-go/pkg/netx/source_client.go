package netx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
)

const (
	sourceRequestAttempts = 2
	defaultSourceAccept   = "text/html,application/xhtml+xml,application/json"
	maxErrorBodySnippet   = 512
)

var (
	sourceChallengeTitleRe = regexp.MustCompile(`(?i)<title>\s*(?:Just a moment\.{0,3}|请稍候[….]*|請稍候[….]*)\s*</title>`)
	sourceAccessTitleRe    = regexp.MustCompile(`<title>\s*安全验证\s*</title>`)
	comixWAFPathRe         = regexp.MustCompile(`"challenge"\s*:\s*"([^"]+)"`)
)

// SourceClientOptions 配置通用多源站点客户端（对齐 ComicHttpClient.kt）。
type SourceClientOptions struct {
	HTTPClient    *http.Client
	Config        *contract.RuntimeConfig
	Challenge     contract.ChallengeHandler
	Source        string
	UserAgent     string
	ChallengeKind contract.ChallengeKind
}

// RequestOption 为单次请求附加 Referer、Accept 或自定义请求头。
type RequestOption func(*requestOptions)

type requestOptions struct {
	referer string
	accept  string
	headers map[string]string
}

func WithReferer(referer string) RequestOption {
	return func(o *requestOptions) { o.referer = referer }
}

func WithAccept(accept string) RequestOption {
	return func(o *requestOptions) { o.accept = accept }
}

func WithHeader(key, value string) RequestOption {
	return func(o *requestOptions) {
		if o.headers == nil {
			o.headers = make(map[string]string)
		}
		o.headers[key] = value
	}
}

func WithHeaders(headers map[string]string) RequestOption {
	return func(o *requestOptions) {
		if len(headers) == 0 {
			return
		}
		if o.headers == nil {
			o.headers = make(map[string]string, len(headers))
		}
		for k, v := range headers {
			o.headers[k] = v
		}
	}
}

// SourceHTTPClient 实现与 Android ComicHttpClient 1:1 对齐的请求、验证识别与重试语义。
type SourceHTTPClient struct {
	client            *http.Client
	cfg               *contract.RuntimeConfig
	challenge         contract.ChallengeHandler
	source            string
	userAgentOverride string
	challengeKind     contract.ChallengeKind
}

// NewSourceHTTPClient 创建通用多源站点客户端。
func NewSourceHTTPClient(opts SourceClientOptions) *SourceHTTPClient {
	cfg := opts.Config
	if cfg == nil {
		cfg = contract.NewRuntimeConfig()
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout:   30 * time.Second,
			Transport: NewUTLSTransport(UTLSConfig{}),
		}
	}
	kind := opts.ChallengeKind
	if kind == "" {
		kind = contract.ChallengeCloudflare
	}
	return &SourceHTTPClient{
		client:            client,
		cfg:               cfg,
		challenge:         opts.Challenge,
		source:            opts.Source,
		userAgentOverride: strings.TrimSpace(opts.UserAgent),
		challengeKind:     kind,
	}
}

// Get 发起 GET 请求。
func (c *SourceHTTPClient) Get(ctx context.Context, rawURL string, opts ...RequestOption) (string, error) {
	ro := applyRequestOptions(defaultSourceAccept, opts)
	return c.execute(ctx, http.MethodGet, rawURL, nil, "", ro)
}

// PostForm 发起 application/x-www-form-urlencoded 表单 POST。
func (c *SourceHTTPClient) PostForm(ctx context.Context, rawURL string, fields map[string]string, opts ...RequestOption) (string, error) {
	ro := applyRequestOptions(defaultSourceAccept, opts)
	form := url.Values{}
	for k, v := range fields {
		form.Set(k, v)
	}
	encoded := form.Encode()
	return c.execute(ctx, http.MethodPost, rawURL, func() io.Reader {
		return strings.NewReader(encoded)
	}, "application/x-www-form-urlencoded", ro)
}

// PostJSON 发起 application/json POST，默认 body 为 "{}"。
func (c *SourceHTTPClient) PostJSON(ctx context.Context, rawURL string, jsonBody string, opts ...RequestOption) (string, error) {
	if jsonBody == "" {
		jsonBody = "{}"
	}
	ro := applyRequestOptions("application/json", opts)
	return c.execute(ctx, http.MethodPost, rawURL, func() io.Reader {
		return strings.NewReader(jsonBody)
	}, "application/json", ro)
}

func (c *SourceHTTPClient) execute(
	ctx context.Context,
	method string,
	rawURL string,
	bodyFactory func() io.Reader,
	contentType string,
	ro requestOptions,
) (string, error) {
	verified := false
	for attempt := 0; attempt < sourceRequestAttempts; attempt++ {
		var bodyReader io.Reader
		if bodyFactory != nil {
			bodyReader = bodyFactory()
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
		if err != nil {
			return "", contract.NewNetworkError(c.source, err)
		}
		req.Header.Set("User-Agent", c.userAgent())
		req.Header.Set("Accept", ro.accept)
		req.Header.Set("Accept-Language", c.cfg.AcceptLanguage())
		if ro.referer != "" {
			req.Header.Set("Referer", ro.referer)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range ro.headers {
			req.Header.Set(k, v)
		}

		resp, err := c.client.Do(req)
		if err != nil {
			return "", contract.NewNetworkError(c.source, err)
		}
		rawBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return "", contract.NewNetworkError(c.source, readErr)
		}
		body := string(rawBytes)

		challengeReq := c.challengeFor(rawURL, resp, body)
		if challengeReq != nil {
			if verified {
				return "", contract.NewChallengeError(c.source, rawURL)
			}
			if c.challenge == nil {
				return "", contract.NewChallengeError(c.source, rawURL)
			}
			challengeReq.UserAgent = c.userAgent()
			challengeReq.AcceptLanguage = c.cfg.AcceptLanguage()
			result, verifyErr := c.challenge.Verify(ctx, *challengeReq)
			if verifyErr != nil {
				var ae *contract.APIError
				if errors.As(verifyErr, &ae) {
					return "", ae
				}
				return "", contract.NewChallengeError(c.source, verifyErr.Error())
			}
			if !result.Passed {
				return "", contract.NewChallengeError(c.source, rawURL)
			}
			// WARNING: COMIX_WAF 验证页跳转回站点首页 HTML，绝不能当作原 API 的 JSON 返回，必须带新 Cookie 重试原请求。
			if challengeReq.Kind != contract.ChallengeComixWAF {
				if strings.TrimSpace(result.HTML) != "" {
					return result.HTML, nil
				}
			}
			verified = true
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", contract.NewHTTPStatusError(c.source, resp.StatusCode, bodySnippet(body))
		}
		return body, nil
	}
	return "", contract.NewChallengeError(c.source, rawURL)
}

func (c *SourceHTTPClient) userAgent() string {
	if c.userAgentOverride != "" {
		return c.userAgentOverride
	}
	return c.cfg.UserAgent()
}

func (c *SourceHTTPClient) challengeFor(rawURL string, resp *http.Response, body string) *contract.ChallengeRequest {
	if resp.StatusCode == http.StatusForbidden && strings.Contains(body, `"captcha_required"`) {
		path := "/@waf/challenge"
		if m := comixWAFPathRe.FindStringSubmatch(body); len(m) >= 2 && strings.HasPrefix(m[1], "/") {
			path = m[1]
		}
		challengeURL := rawURL
		if base, err := url.Parse(rawURL); err == nil && base.Scheme != "" && base.Hostname() != "" {
			portSuffix := ""
			if p := base.Port(); p != "" && p != "443" && p != "80" {
				portSuffix = ":" + p
			}
			challengeURL = base.Scheme + "://" + base.Hostname() + portSuffix + path
		}
		return &contract.ChallengeRequest{
			URL:  challengeURL,
			Kind: contract.ChallengeComixWAF,
		}
	}
	if c.isChallenge(resp, body) {
		return &contract.ChallengeRequest{
			URL:  rawURL,
			Kind: c.challengeKind,
		}
	}
	return nil
}

func (c *SourceHTTPClient) isChallenge(resp *http.Response, body string) bool {
	if strings.EqualFold(resp.Header.Get("cf-mitigated"), "challenge") {
		return true
	}
	if sourceChallengeTitleRe.MatchString(body) {
		return true
	}
	if strings.Contains(body, "window._cf_chl_opt") {
		return true
	}
	if c.challengeKind == contract.ChallengeAccessButton && sourceAccessTitleRe.MatchString(body) {
		return true
	}
	return false
}

func applyRequestOptions(defaultAccept string, opts []RequestOption) requestOptions {
	ro := requestOptions{accept: defaultAccept}
	for _, fn := range opts {
		if fn != nil {
			fn(&ro)
		}
	}
	return ro
}

func bodySnippet(body string) string {
	s := strings.TrimSpace(body)
	if len(s) > maxErrorBodySnippet {
		return s[:maxErrorBodySnippet]
	}
	return s
}
