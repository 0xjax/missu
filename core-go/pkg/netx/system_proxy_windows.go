//go:build windows

package netx

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
	"golang.org/x/sys/windows/registry"
)

const (
	windowsProxyCacheTTL   = 3 * time.Second
	internetSettingsSubkey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
)

type windowsProxyConfig struct {
	enabled  bool
	server   string
	override string
}

type windowsProxyCache struct {
	mu        sync.RWMutex
	ttl       time.Duration
	now       func() time.Time
	readFn    func() windowsProxyConfig
	cached    windowsProxyConfig
	fetchedAt time.Time
	loaded    bool
}

func newWindowsProxyCache(ttl time.Duration, readFn func() windowsProxyConfig) *windowsProxyCache {
	if ttl <= 0 {
		ttl = windowsProxyCacheTTL
	}
	if readFn == nil {
		readFn = readWindowsProxyFromRegistry
	}
	return &windowsProxyCache{
		ttl:    ttl,
		now:    time.Now,
		readFn: readFn,
	}
}

func (c *windowsProxyCache) get() windowsProxyConfig {
	now := c.now()
	c.mu.RLock()
	if c.loaded && now.Sub(c.fetchedAt) < c.ttl {
		cfg := c.cached
		c.mu.RUnlock()
		return cfg
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	now = c.now()
	if c.loaded && now.Sub(c.fetchedAt) < c.ttl {
		return c.cached
	}
	cfg := c.readFn()
	c.cached = cfg
	c.fetchedAt = now
	c.loaded = true
	return cfg
}

var defaultWindowsProxyCache = newWindowsProxyCache(windowsProxyCacheTTL, readWindowsProxyFromRegistry)

// DefaultProxy 返回当前请求应使用的代理地址：
// 1. 始终放行本机回环地址（127.0.0.1 / ::1 / localhost），防止回环接口自循环；
// 2. 优先读取显式环境变量（HTTP_PROXY / HTTPS_PROXY / NO_PROXY）；
// 3. 若未命中环境变量，则按 3 秒短期缓存动态读取 Windows 注册表系统代理。
func DefaultProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if isLoopbackHost(req.URL.Hostname()) {
		return nil, nil
	}

	envProxy, err := envProxyForURL(req.URL)
	if err != nil {
		return nil, err
	}
	if envProxy != nil {
		return envProxy, nil
	}

	cfg := defaultWindowsProxyCache.get()
	return resolveWindowsProxy(req.URL, cfg)
}

func envProxyForURL(target *url.URL) (*url.URL, error) {
	// NOTE: 直接使用 httpproxy.FromEnvironment 而非 http.ProxyFromEnvironment，
	// 避免标准库 sync.Once 锁死进程初值导致运行时覆盖代理环境变量失效。
	return httpproxy.FromEnvironment().ProxyFunc()(target)
}

func readWindowsProxyFromRegistry() windowsProxyConfig {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsSubkey, registry.QUERY_VALUE)
	if err != nil {
		return windowsProxyConfig{}
	}
	defer key.Close()

	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled != 1 {
		return windowsProxyConfig{}
	}
	server, _, err := key.GetStringValue("ProxyServer")
	if err != nil {
		return windowsProxyConfig{}
	}
	server = strings.TrimSpace(server)
	if server == "" {
		return windowsProxyConfig{}
	}
	override, _, _ := key.GetStringValue("ProxyOverride")
	return windowsProxyConfig{
		enabled:  true,
		server:   server,
		override: strings.TrimSpace(override),
	}
}

func resolveWindowsProxy(target *url.URL, cfg windowsProxyConfig) (*url.URL, error) {
	if target == nil || !cfg.enabled || strings.TrimSpace(cfg.server) == "" {
		return nil, nil
	}
	if isLoopbackHost(target.Hostname()) {
		return nil, nil
	}
	if shouldBypassProxy(target, cfg.override) {
		return nil, nil
	}
	return parseWindowsProxyServer(cfg.server, target.Scheme)
}

// parseWindowsProxyServer 解析单值与分协议两种 Windows 注册表 ProxyServer 格式。
func parseWindowsProxyServer(rawServer, targetScheme string) (*url.URL, error) {
	s := strings.TrimSpace(rawServer)
	if s == "" {
		return nil, nil
	}
	reqScheme := strings.ToLower(strings.TrimSpace(targetScheme))
	if reqScheme == "" {
		reqScheme = "http"
	}

	if !strings.Contains(s, "=") {
		return normalizeProxyURL(s, "http")
	}

	entries := make(map[string]string, 4)
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	for _, part := range parts {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			entries[k] = v
		}
	}

	// NOTE: Windows 注册表 `https=127.0.0.1:7890` 表示 HTTPS 目标经由明文 HTTP 代理的
	// CONNECT 隧道转发，而非与代理本身做 TLS 握手，因此缺省协议固定为 http。
	if val, ok := entries[reqScheme]; ok {
		return normalizeProxyURL(val, "http")
	}
	for _, socksKey := range []string{"socks5h", "socks5", "socks"} {
		if val, ok := entries[socksKey]; ok {
			defaultScheme := socksKey
			if defaultScheme == "socks" {
				defaultScheme = "socks5"
			}
			return normalizeProxyURL(val, defaultScheme)
		}
	}
	return nil, nil
}

func normalizeProxyURL(raw, defaultScheme string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	if !strings.Contains(s, "://") {
		s = defaultScheme + "://" + s
	} else if len(s) >= 8 && strings.EqualFold(s[:8], "socks://") {
		s = "socks5://" + s[8:]
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("netx: invalid proxy URL %q: %w", raw, err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("netx: proxy URL %q missing host", raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	return u, nil
}

// shouldBypassProxy 判断目标 URL 是否命中 Windows 注册表 ProxyOverride 规则。
func shouldBypassProxy(target *url.URL, override string) bool {
	if target == nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(target.Hostname()))
	if host == "" || isLoopbackHost(host) {
		return true
	}
	override = strings.TrimSpace(override)
	if override == "" {
		return false
	}

	targetScheme := strings.ToLower(target.Scheme)
	targetPort := effectivePort(target)
	targetIP := net.ParseIP(host)

	rules := strings.Split(override, ";")
	for _, rawRule := range rules {
		rule := strings.ToLower(strings.TrimSpace(rawRule))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(host, ".") || isLoopbackHost(host) {
				return true
			}
			continue
		}
		if idx := strings.Index(rule, "://"); idx >= 0 {
			if rule[:idx] != targetScheme {
				continue
			}
			rule = rule[idx+3:]
		}
		if strings.Contains(rule, "/") {
			if _, ipNet, err := net.ParseCIDR(rule); err == nil {
				if targetIP != nil && ipNet.Contains(targetIP) {
					return true
				}
				continue
			}
			if slash := strings.IndexByte(rule, '/'); slash >= 0 {
				rule = rule[:slash]
			}
		}

		ruleHost, rulePort, hasPort := splitRuleHostPort(rule)
		if hasPort {
			if matchRuleHost(ruleHost, host) && wildcardMatch(rulePort, targetPort) {
				return true
			}
			continue
		}
		if matchRuleHost(rule, host) {
			return true
		}
	}
	return false
}

func matchRuleHost(ruleHost, host string) bool {
	if ruleHost == "" {
		return false
	}
	if strings.HasPrefix(ruleHost, ".") && !strings.ContainsAny(ruleHost, "*?") {
		bare := ruleHost[1:]
		return host == bare || strings.HasSuffix(host, ruleHost)
	}
	return wildcardMatch(ruleHost, host)
}

func splitRuleHostPort(rule string) (host, port string, hasPort bool) {
	if strings.HasPrefix(rule, "[") {
		end := strings.IndexByte(rule, ']')
		if end < 0 {
			return rule, "", false
		}
		inner := rule[1:end]
		rest := rule[end+1:]
		if strings.HasPrefix(rest, ":") && len(rest) > 1 {
			return inner, rest[1:], true
		}
		return inner, "", false
	}
	// IPv6 字面量含多个冒号且无括号，不拆分端口。
	if strings.Count(rule, ":") == 1 {
		idx := strings.LastIndexByte(rule, ':')
		if idx > 0 && idx < len(rule)-1 {
			return rule[:idx], rule[idx+1:], true
		}
	}
	return rule, "", false
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimSuffix(h, ".")
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// wildcardMatch 执行不区分大小写的 `*` / `?` 通配匹配（零回溯、零额外分配）。
func wildcardMatch(pattern, s string) bool {
	pi, si := 0, 0
	starIdx := -1
	matchIdx := 0

	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}
