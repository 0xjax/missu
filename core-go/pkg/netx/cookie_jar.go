package netx

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
)

// ClearableCookieJar 表示支持一键清空会话与验证 Cookie 的 CookieJar。
type ClearableCookieJar interface {
	http.CookieJar
	Clear()
}

// SessionClearableCookieJar 支持仅清空指定站点域的会话 Cookie，保留 Cloudflare 验证通行证与其他站点 Cookie。
type SessionClearableCookieJar interface {
	ClearHostSessionCookies(host string)
}

func isCloudflareCookieName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "cf_clearance" ||
		lower == "__cf_bm" ||
		lower == "_cfuvid" ||
		lower == "__cfwaitingroom" ||
		strings.HasPrefix(lower, "cf_chl_")
}

type storedCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	HostOnly bool      `json:"hostOnly,omitempty"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	SameSite string    `json:"sameSite,omitempty"`
}

func (c storedCookie) key() string {
	return c.Domain + "\x00" + c.Path + "\x00" + c.Name
}

func (c storedCookie) isExpired(now time.Time) bool {
	return !c.Expires.IsZero() && !c.Expires.After(now)
}

func (c storedCookie) matchesHost(host string) bool {
	host = strings.ToLower(host)
	if c.HostOnly {
		return host == c.Domain
	}
	return host == c.Domain || strings.HasSuffix(host, "."+c.Domain)
}

func (c storedCookie) matchesPath(reqPath string) bool {
	if reqPath == "" {
		reqPath = "/"
	}
	if reqPath == c.Path {
		return true
	}
	if !strings.HasPrefix(reqPath, c.Path) {
		return false
	}
	if strings.HasSuffix(c.Path, "/") {
		return true
	}
	return len(reqPath) > len(c.Path) && reqPath[len(c.Path)] == '/'
}

func (c storedCookie) toDTO() contract.CookieDTO {
	domain := c.Domain
	if !c.HostOnly && domain != "" && !strings.HasPrefix(domain, ".") {
		domain = "." + domain
	}
	return contract.CookieDTO{
		Name:     c.Name,
		Value:    c.Value,
		Domain:   domain,
		Path:     c.Path,
		Expires:  c.Expires,
		Secure:   c.Secure,
		HTTPOnly: c.HTTPOnly,
		SameSite: c.SameSite,
	}
}

func (c storedCookie) toHTTPCookie() *http.Cookie {
	return &http.Cookie{
		Name:     c.Name,
		Value:    c.Value,
		Domain:   c.Domain,
		Path:     c.Path,
		Expires:  c.Expires,
		Secure:   c.Secure,
		HttpOnly: c.HTTPOnly,
		SameSite: parseSameSite(c.SameSite),
	}
}

// DiskCookieJar 是线程安全的 http.CookieJar，支持可选 JSON 文件持久化与跨端 CookieDTO 导入导出。
type DiskCookieJar struct {
	mu       sync.RWMutex
	filePath string
	entries  map[string]storedCookie
	now      func() time.Time
}

// NewDiskCookieJar 创建 CookieJar；filePath 为空时仅存内存，非空时启动即尝试加载已有 JSON 文件。
func NewDiskCookieJar(filePath string) (*DiskCookieJar, error) {
	j := &DiskCookieJar{
		filePath: strings.TrimSpace(filePath),
		entries:  make(map[string]storedCookie),
		now:      time.Now,
	}
	if j.filePath != "" {
		if err := j.Load(); err != nil {
			return nil, err
		}
	}
	return j, nil
}

// SetCookies 实现 http.CookieJar，保存响应头中的 Cookie 并在启用磁盘持久化时落盘。
func (j *DiskCookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	if u == nil || len(cookies) == 0 {
		return
	}
	reqHost := strings.ToLower(u.Hostname())
	if reqHost == "" {
		return
	}
	defaultPath := defaultCookiePath(u.Path)
	now := j.now()

	j.mu.Lock()
	changed := false
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		sc, ok := normalizeHTTPCookie(c, reqHost, defaultPath, now)
		if !ok {
			continue
		}
		k := sc.key()
		if c.MaxAge < 0 || sc.isExpired(now) {
			if _, exists := j.entries[k]; exists {
				delete(j.entries, k)
				changed = true
			}
			continue
		}
		j.entries[k] = sc
		changed = true
	}
	var snapshot []storedCookie
	if changed && j.filePath != "" {
		snapshot = j.snapshotLocked(now)
	}
	j.mu.Unlock()

	if changed && j.filePath != "" {
		_ = j.writeSnapshot(snapshot)
	}
}

// Cookies 实现 http.CookieJar，返回匹配目标 URL 的所有有效 Cookie（按路径长度降序）。
func (j *DiskCookieJar) Cookies(u *url.URL) []*http.Cookie {
	matched := j.matchURL(u)
	if len(matched) == 0 {
		return nil
	}
	out := make([]*http.Cookie, len(matched))
	for i, sc := range matched {
		out[i] = sc.toHTTPCookie()
	}
	return out
}

// Clear 清空所有 Cookie 并在启用磁盘持久化时清空落盘文件。
func (j *DiskCookieJar) Clear() {
	j.mu.Lock()
	j.entries = make(map[string]storedCookie)
	filePath := j.filePath
	j.mu.Unlock()

	if filePath != "" {
		_ = j.writeSnapshot(nil)
	}
}

// ClearHostSessionCookies 仅清空指定站点域的会话 Cookie，保留 Cloudflare 通行证与其他源站 Cookie。
func (j *DiskCookieJar) ClearHostSessionCookies(host string) {
	target := strings.ToLower(strings.TrimSpace(host))
	if target == "" {
		return
	}
	now := j.now()
	j.mu.Lock()
	changed := false
	for k, sc := range j.entries {
		if isCloudflareCookieName(sc.Name) {
			continue
		}
		if sc.matchesHost(target) || sc.Domain == target || strings.HasSuffix(sc.Domain, "."+target) {
			delete(j.entries, k)
			changed = true
		}
	}
	var snapshot []storedCookie
	if changed && j.filePath != "" {
		snapshot = j.snapshotLocked(now)
	}
	j.mu.Unlock()

	if changed && j.filePath != "" {
		_ = j.writeSnapshot(snapshot)
	}
}

// Export 导出匹配 urlStr 的全部有效 CookieDTO（供平台 WebView 同步）。
func (j *DiskCookieJar) Export(urlStr string) []contract.CookieDTO {
	u, err := url.Parse(strings.TrimSpace(urlStr))
	if err != nil || u == nil || u.Hostname() == "" {
		return nil
	}
	matched := j.matchURL(u)
	out := make([]contract.CookieDTO, len(matched))
	for i, sc := range matched {
		out[i] = sc.toDTO()
	}
	return out
}

// ExportAll 导出罐内所有未过期的 CookieDTO。
func (j *DiskCookieJar) ExportAll() []contract.CookieDTO {
	now := j.now()
	j.mu.RLock()
	list := j.snapshotLocked(now)
	j.mu.RUnlock()

	out := make([]contract.CookieDTO, len(list))
	for i, sc := range list {
		out[i] = sc.toDTO()
	}
	return out
}

// Import 导入平台 WebView 回传的 CookieDTO 并持久化。
// NOTE: WebView2 与 Android CookieManager 返回的 Domain 常省略前导点，
// 这里按域匹配（HostOnly=false）存储，确保 cf_clearance 等子域 Cookie 生效。
func (j *DiskCookieJar) Import(cookies []contract.CookieDTO) {
	if len(cookies) == 0 {
		return
	}
	now := j.now()

	j.mu.Lock()
	changed := false
	for _, dto := range cookies {
		name := strings.TrimSpace(dto.Name)
		domain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(dto.Domain)), ".")
		if name == "" || domain == "" {
			continue
		}
		p := strings.TrimSpace(dto.Path)
		if p == "" || !strings.HasPrefix(p, "/") {
			p = "/"
		}
		sc := storedCookie{
			Name:     name,
			Value:    dto.Value,
			Domain:   domain,
			HostOnly: false,
			Path:     p,
			Expires:  dto.Expires,
			Secure:   dto.Secure,
			HTTPOnly: dto.HTTPOnly,
			SameSite: dto.SameSite,
		}
		k := sc.key()
		if sc.isExpired(now) {
			if _, exists := j.entries[k]; exists {
				delete(j.entries, k)
				changed = true
			}
			continue
		}
		j.entries[k] = sc
		changed = true
	}
	var snapshot []storedCookie
	if changed && j.filePath != "" {
		snapshot = j.snapshotLocked(now)
	}
	j.mu.Unlock()

	if changed && j.filePath != "" {
		_ = j.writeSnapshot(snapshot)
	}
}

// Load 从磁盘 JSON 文件加载未过期的 Cookie；文件不存在时静默返回 nil。
func (j *DiskCookieJar) Load() error {
	if j.filePath == "" {
		return nil
	}
	data, err := os.ReadFile(j.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var list []storedCookie
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	now := j.now()
	j.mu.Lock()
	j.entries = make(map[string]storedCookie, len(list))
	for _, sc := range list {
		if sc.Name == "" || sc.Domain == "" || sc.isExpired(now) {
			continue
		}
		if sc.Path == "" {
			sc.Path = "/"
		}
		j.entries[sc.key()] = sc
	}
	j.mu.Unlock()
	return nil
}

// Save 显式将当前罐内未过期 Cookie 原子写入磁盘文件。
func (j *DiskCookieJar) Save() error {
	if j.filePath == "" {
		return nil
	}
	now := j.now()
	j.mu.RLock()
	snapshot := j.snapshotLocked(now)
	j.mu.RUnlock()
	return j.writeSnapshot(snapshot)
}

func (j *DiskCookieJar) matchURL(u *url.URL) []storedCookie {
	if u == nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}
	isHTTPS := strings.EqualFold(u.Scheme, "https")
	reqPath := u.Path
	if reqPath == "" {
		reqPath = "/"
	}
	now := j.now()

	j.mu.RLock()
	var matched []storedCookie
	for _, sc := range j.entries {
		if sc.isExpired(now) {
			continue
		}
		if sc.Secure && !isHTTPS {
			continue
		}
		if !sc.matchesHost(host) || !sc.matchesPath(reqPath) {
			continue
		}
		matched = append(matched, sc)
	}
	j.mu.RUnlock()

	sort.Slice(matched, func(i, k int) bool {
		if len(matched[i].Path) != len(matched[k].Path) {
			return len(matched[i].Path) > len(matched[k].Path)
		}
		return matched[i].Name < matched[k].Name
	})
	return matched
}

func (j *DiskCookieJar) snapshotLocked(now time.Time) []storedCookie {
	out := make([]storedCookie, 0, len(j.entries))
	for _, sc := range j.entries {
		if sc.isExpired(now) {
			continue
		}
		out = append(out, sc)
	}
	sort.Slice(out, func(i, k int) bool {
		return out[i].key() < out[k].key()
	})
	return out
}

func (j *DiskCookieJar) writeSnapshot(snapshot []storedCookie) error {
	if j.filePath == "" {
		return nil
	}
	if snapshot == nil {
		snapshot = []storedCookie{}
	}
	dir := filepath.Dir(j.filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	payload, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := j.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, j.filePath)
}

func normalizeHTTPCookie(c *http.Cookie, reqHost, defaultPath string, now time.Time) (storedCookie, bool) {
	domain := strings.ToLower(strings.TrimSpace(c.Domain))
	hostOnly := false
	if domain == "" {
		domain = reqHost
		hostOnly = true
	} else {
		domain = strings.TrimPrefix(domain, ".")
		// RFC 6265 域校验：禁止跨顶级域种 Cookie。
		if reqHost != domain && !strings.HasSuffix(reqHost, "."+domain) {
			return storedCookie{}, false
		}
	}

	p := strings.TrimSpace(c.Path)
	if p == "" || !strings.HasPrefix(p, "/") {
		p = defaultPath
	}

	var expires time.Time
	if c.MaxAge > 0 {
		expires = now.Add(time.Duration(c.MaxAge) * time.Second)
	} else if c.MaxAge < 0 {
		expires = time.Unix(1, 0)
	} else if !c.Expires.IsZero() {
		expires = c.Expires
	}

	return storedCookie{
		Name:     c.Name,
		Value:    c.Value,
		Domain:   domain,
		HostOnly: hostOnly,
		Path:     p,
		Expires:  expires,
		Secure:   c.Secure,
		HTTPOnly: c.HttpOnly,
		SameSite: formatSameSite(c.SameSite),
	}, true
}

func defaultCookiePath(reqPath string) string {
	if reqPath == "" || !strings.HasPrefix(reqPath, "/") {
		return "/"
	}
	idx := strings.LastIndex(reqPath, "/")
	if idx <= 0 {
		return "/"
	}
	return reqPath[:idx]
}

func formatSameSite(s http.SameSite) string {
	switch s {
	case http.SameSiteLaxMode:
		return "Lax"
	case http.SameSiteStrictMode:
		return "Strict"
	case http.SameSiteNoneMode:
		return "None"
	default:
		return ""
	}
}

func parseSameSite(s string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lax":
		return http.SameSiteLaxMode
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteDefaultMode
	}
}
