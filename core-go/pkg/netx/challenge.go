package netx

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
)

// DefaultChallengePassLease 保留导出常量以兼容既有调用方；
// NOTE: 顺序请求不再启用空 HTML 短路租约（仅保留并发单飞合并），避免 TLS 指纹拦截场景下立即重放 403。
const DefaultChallengePassLease = 15 * time.Second

type inflightChallenge struct {
	done chan struct{}
	res  contract.ChallengeResult
	err  error
}

// ChallengeCoordinator 协调跨并发请求的人机验证：
// 按 `scheme://host:port:kind` 维度做并发单飞合并（single-flight），
// 自动将回传 Cookies 导入 CookieJar 并在返回 FinalUA 时更新 RuntimeConfig。
// NOTE: 不对顺序请求做空 HTML 租约短路：若顺序请求在 CookieJar 已有 Cookie 时仍命中挑战，
// 说明仅靠旧 Cookie 无法通过 Go TLS 指纹放行，必须继续调用 handler 获取目标页 HTML 或触发交互验证。
type ChallengeCoordinator struct {
	handler contract.ChallengeHandler
	jar     *DiskCookieJar
	cfg     *contract.RuntimeConfig

	mu       sync.Mutex
	inflight map[string]*inflightChallenge
}

// NewChallengeCoordinator 创建验证协调器。
func NewChallengeCoordinator(
	handler contract.ChallengeHandler,
	jar *DiskCookieJar,
	cfg *contract.RuntimeConfig,
) *ChallengeCoordinator {
	if cfg == nil {
		cfg = contract.NewRuntimeConfig()
	}
	return &ChallengeCoordinator{
		handler:  handler,
		jar:      jar,
		cfg:      cfg,
		inflight: make(map[string]*inflightChallenge),
	}
}

// CoordinationKey 返回 `scheme://host:port:kind` 格式的协调键，对齐 Android ChallengeState。
func CoordinationKey(rawURL string, kind contract.ChallengeKind) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil {
		return fmt.Sprintf("://:%s", kind)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		default:
			port = "-1"
		}
	}
	return fmt.Sprintf("%s://%s:%s:%s", scheme, host, port, kind)
}

// Verify 实现 contract.ChallengeHandler：并发同键单飞合并，顺序请求始终透传 handler。
func (c *ChallengeCoordinator) Verify(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	if req.Kind == "" {
		req.Kind = contract.ChallengeCloudflare
	}
	key := CoordinationKey(req.URL, req.Kind)

	c.mu.Lock()
	if existing, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-existing.done:
			// NOTE: 跟随者与发起者的请求路径可能不同，不得复用发起者的 HTML（对齐 ChallengeOverlay.kt）。
			res := existing.res
			res.HTML = ""
			return res, existing.err
		case <-ctx.Done():
			return contract.ChallengeResult{}, ctx.Err()
		}
	}
	call := &inflightChallenge{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	var (
		res contract.ChallengeResult
		err error
	)
	if c.handler == nil {
		err = contract.NewChallengeError("", "challenge handler not configured")
	} else {
		if req.UserAgent == "" {
			req.UserAgent = c.cfg.UserAgent()
		}
		if req.AcceptLanguage == "" {
			req.AcceptLanguage = c.cfg.AcceptLanguage()
		}
		if len(req.Cookies) == 0 && c.jar != nil {
			req.Cookies = c.jar.Export(req.URL)
		}
		res, err = c.handler.Verify(ctx, req)
		if err == nil && res.Passed {
			if c.jar != nil && len(res.Cookies) > 0 {
				c.jar.Import(res.Cookies)
			}
			if strings.TrimSpace(res.FinalUA) != "" {
				c.cfg.SetUserAgent(res.FinalUA)
			}
		}
	}

	c.mu.Lock()
	delete(c.inflight, key)
	call.res = res
	call.err = err
	close(call.done)
	c.mu.Unlock()

	return res, err
}

// ClearLeases 保留为空操作以兼容既有调用方（顺序请求不再持有空 HTML 租约）。
func (c *ChallengeCoordinator) ClearLeases() {}
