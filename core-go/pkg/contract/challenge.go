package contract

import (
	"context"
	"time"
)

// ChallengeKind 区分三类站点验证流程。
type ChallengeKind string

const (
	ChallengeCloudflare   ChallengeKind = "CLOUDFLARE"
	ChallengeAccessButton ChallengeKind = "ACCESS_BUTTON"
	ChallengeComixWAF     ChallengeKind = "COMIX_WAF"
)

// CookieDTO 用于跨边界（Go CookieJar <-> Android CookieManager / Windows WebView2）同步 Cookie。
type CookieDTO struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	SameSite string    `json:"sameSite,omitempty"`
}

// ChallengeRequest 携带触发验证的完整地址与上下文头，供平台 WebView 宿主拉起验证层。
type ChallengeRequest struct {
	URL            string        `json:"url"`
	Kind           ChallengeKind `json:"kind"`
	UserAgent      string        `json:"userAgent"`
	AcceptLanguage string        `json:"acceptLanguage"`
	Cookies        []CookieDTO   `json:"cookies,omitempty"`
}

// ChallengeResult 是平台 WebView 完成验证后的回传结果。
// NOTE: 对于 Cloudflare 普通页面请求，若 WebView 已渲染出完整目标页，可直接附带 HTML 避免二次 403；
// 对于 Comix WAF JSON 接口，调用方不得使用 HTML 作为 JSON，必须凭更新后的 Cookies 重试原请求。
type ChallengeResult struct {
	Passed  bool        `json:"passed"`
	HTML    string      `json:"html,omitempty"`
	Cookies []CookieDTO `json:"cookies,omitempty"`
	FinalUA string      `json:"finalUA,omitempty"`
}

// ChallengeHandler 由宿主平台（Windows WebView2 / Android ChallengeOverlay）实现。
type ChallengeHandler interface {
	Verify(ctx context.Context, req ChallengeRequest) (ChallengeResult, error)
}

// Credentials 表示源站登录凭据（仅 MissAV 使用）。
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// CredentialsProvider 由平台安全存储（Windows DPAPI / Android Keystore）实现。
type CredentialsProvider interface {
	Load() (*Credentials, error)
	Save(creds Credentials) error
	Clear() error
}
