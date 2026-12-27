package netx

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
)

func TestUTLSTransportPlainHTTPAndTLS(t *testing.T) {
	// 1. 明文 HTTP 回退标准传输层。
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("plain-ok"))
	}))
	defer plainSrv.Close()

	tr := NewUTLSTransport(UTLSConfig{})
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	resp, err := client.Get(plainSrv.URL)
	if err != nil {
		t.Fatalf("plain HTTP failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "plain-ok" {
		t.Fatalf("plain body = %q, want plain-ok", string(body))
	}

	// 2. HTTPS HTTP/1.1 走 uTLS（信任 httptest 证书）。
	tlsH1 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("h1:" + r.Proto))
	}))
	defer tlsH1.Close()

	pool := x509.NewCertPool()
	pool.AddCert(tlsH1.Certificate())
	trH1 := NewUTLSTransport(UTLSConfig{RootCAs: pool})
	defer trH1.CloseIdleConnections()
	cH1 := &http.Client{Transport: trH1}

	for i := 0; i < 2; i++ {
		r, err := cH1.Get(tlsH1.URL)
		if err != nil {
			t.Fatalf("uTLS H1 request %d failed: %v", i, err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if !strings.HasPrefix(string(b), "h1:HTTP/1.1") {
			t.Fatalf("uTLS H1 body = %q", string(b))
		}
	}

	// 3. HTTPS HTTP/2 走 uTLS + x/net/http2。
	tlsH2 := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("h2:" + r.Proto))
	}))
	tlsH2.EnableHTTP2 = true
	tlsH2.StartTLS()
	defer tlsH2.Close()

	poolH2 := x509.NewCertPool()
	poolH2.AddCert(tlsH2.Certificate())
	trH2 := NewUTLSTransport(UTLSConfig{RootCAs: poolH2})
	defer trH2.CloseIdleConnections()
	cH2 := &http.Client{Transport: trH2}

	for i := 0; i < 2; i++ {
		r, err := cH2.Get(tlsH2.URL)
		if err != nil {
			t.Fatalf("uTLS H2 request %d failed: %v", i, err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if string(b) != "h2:HTTP/2.0" {
			t.Fatalf("uTLS H2 body = %q, want h2:HTTP/2.0", string(b))
		}
	}

	// 4. Disabled 模式强制回退标准传输层。
	trDisabled := NewUTLSTransport(UTLSConfig{Disabled: true, RootCAs: poolH2})
	defer trDisabled.CloseIdleConnections()
	r, err := (&http.Client{Transport: trDisabled}).Get(tlsH2.URL)
	if err != nil {
		t.Fatalf("disabled transport failed: %v", err)
	}
	_ = r.Body.Close()
}

func TestDiskCookieJarPersistenceAndDTO(t *testing.T) {
	cookiePath := filepath.Join(t.TempDir(), "cookies.json")
	jar, err := NewDiskCookieJar(cookiePath)
	if err != nil {
		t.Fatalf("NewDiskCookieJar failed: %v", err)
	}

	u, _ := url.Parse("https://www.missav.ai/cn/saved")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "session", Value: "abc", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode},
		{Name: "cf_clearance", Value: "pass1", Domain: ".missav.ai", Path: "/", Expires: time.Now().Add(time.Hour)},
		{Name: "expired", Value: "old", Path: "/", Expires: time.Now().Add(-time.Minute)},
	})

	exported := jar.Export("https://www.missav.ai/cn/saved")
	if len(exported) != 2 {
		t.Fatalf("Export count = %d, want 2 (%+v)", len(exported), exported)
	}
	// Secure Cookie 不应出现在 http:// 请求中。
	httpExport := jar.Export("http://www.missav.ai/cn/saved")
	if len(httpExport) != 1 || httpExport[0].Name != "cf_clearance" {
		t.Fatalf("http Export = %+v, want only cf_clearance", httpExport)
	}

	// 重新从磁盘加载，确认持久化一致。
	reloaded, err := NewDiskCookieJar(cookiePath)
	if err != nil {
		t.Fatalf("reload jar failed: %v", err)
	}
	if all := reloaded.ExportAll(); len(all) != 2 {
		t.Fatalf("reloaded ExportAll = %d, want 2", len(all))
	}

	// 测试 Import 覆盖与跨子域匹配。
	reloaded.Import([]contract.CookieDTO{
		{Name: "cf_clearance", Value: "pass2", Domain: "missav.ai", Path: "/", Expires: time.Now().Add(time.Hour)},
	})
	subURL, _ := url.Parse("https://sub.missav.ai/")
	cookies := reloaded.Cookies(subURL)
	if len(cookies) != 1 || cookies[0].Value != "pass2" {
		t.Fatalf("imported subdomain cookies = %+v", cookies)
	}

	// 测试 Clear 清空内存与磁盘。
	reloaded.Clear()
	if len(reloaded.ExportAll()) != 0 {
		t.Fatalf("expected empty after Clear")
	}
	reloaded2, err := NewDiskCookieJar(cookiePath)
	if err != nil {
		t.Fatalf("reload after Clear failed: %v", err)
	}
	if len(reloaded2.ExportAll()) != 0 {
		t.Fatalf("expected empty on disk after Clear")
	}
}

type stubChallengeHandler struct {
	calls atomic.Int32
	fn    func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error)
}

func (s *stubChallengeHandler) Verify(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	s.calls.Add(1)
	return s.fn(ctx, req)
}

func TestChallengeCoordinatorSingleFlightAndLease(t *testing.T) {
	jar, _ := NewDiskCookieJar("")
	cfg := contract.NewRuntimeConfig()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var lastReqCookies []contract.CookieDTO

	started := make(chan struct{})
	release := make(chan struct{})
	handler := &stubChallengeHandler{
		fn: func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
			mu.Lock()
			lastReqCookies = append([]contract.CookieDTO(nil), req.Cookies...)
			mu.Unlock()
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			return contract.ChallengeResult{
				Passed:  true,
				HTML:    "<html>" + req.URL + "</html>",
				FinalUA: "CustomWebViewUA/2.0",
				Cookies: []contract.CookieDTO{
					{Name: "cf_clearance", Value: "xyz", Domain: "example.com", Path: "/", Expires: now.Add(time.Hour)},
				},
			}, nil
		},
	}

	coord := NewChallengeCoordinator(handler, jar, cfg)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	jar.now = clock

	var wg sync.WaitGroup
	results := make([]contract.ChallengeResult, 2)
	errs := make([]error, 2)

	wg.Add(1)
	go func() {
		defer wg.Done()
		results[0], errs[0] = coord.Verify(context.Background(), contract.ChallengeRequest{
			URL:  "https://example.com/page1",
			Kind: contract.ChallengeCloudflare,
		})
	}()
	<-started

	wg.Add(1)
	go func() {
		defer wg.Done()
		results[1], errs[1] = coord.Verify(context.Background(), contract.ChallengeRequest{
			URL:  "https://example.com/page2",
			Kind: contract.ChallengeCloudflare,
		})
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("unexpected errs: %v, %v", errs[0], errs[1])
	}
	if handler.calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1 (single-flight)", handler.calls.Load())
	}
	if !results[0].Passed || !results[1].Passed {
		t.Fatalf("both callers should pass: %+v", results)
	}
	// 仅发起者得到 HTML，跟随者 HTML 必须置空。
	if results[0].HTML != "<html>https://example.com/page1</html>" || results[1].HTML != "" {
		t.Fatalf("HTML isolation broken: owner=%q waiter=%q", results[0].HTML, results[1].HTML)
	}
	// FinalUA 应同步到 RuntimeConfig。
	if cfg.UserAgent() != "CustomWebViewUA/2.0" {
		t.Fatalf("RuntimeConfig.UserAgent = %q, want CustomWebViewUA/2.0", cfg.UserAgent())
	}
	// Cookies 应导入到 DiskCookieJar。
	if exported := jar.Export("https://example.com/page2"); len(exported) != 1 || exported[0].Value != "xyz" {
		t.Fatalf("jar cookies = %+v", exported)
	}

	// 顺序请求（即使在 15 秒内）若再次触发挑战，必须继续调用 handler 获取新页面 HTML，不得返回空 HTML 短路。
	mu.Lock()
	now = now.Add(3 * time.Second)
	mu.Unlock()
	resSeq, err := coord.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://example.com/page3",
		Kind: contract.ChallengeCloudflare,
	})
	if err != nil {
		t.Fatalf("sequential verify err: %v", err)
	}
	if !resSeq.Passed || resSeq.HTML != "<html>https://example.com/page3</html>" {
		t.Fatalf("sequential verify = %+v, want fresh HTML", resSeq)
	}
	if handler.calls.Load() != 2 {
		t.Fatalf("sequential verify must invoke handler again, calls=%d, want 2", handler.calls.Load())
	}
	mu.Lock()
	gotCookies := append([]contract.CookieDTO(nil), lastReqCookies...)
	mu.Unlock()
	if len(gotCookies) != 1 || gotCookies[0].Name != "cf_clearance" || gotCookies[0].Value != "xyz" {
		t.Fatalf("sequential verify did not carry imported cookies: %+v", gotCookies)
	}

	// ClearLeases 保留为安全空操作。
	coord.ClearLeases()
}

func TestSourceHTTPClientChallenges(t *testing.T) {
	t.Run("COMIX_WAF never returns HTML as JSON and retries with cookie", func(t *testing.T) {
		jar, _ := NewDiskCookieJar("")
		cfg := contract.NewRuntimeConfig()
		var gotChallengeURL string
		var gotKind contract.ChallengeKind

		var srvURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c, err := r.Cookie("waf_pass"); err == nil && c.Value == "1" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
				return
			}
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"captcha_required","challenge":"/@waf/custom"}`))
		}))
		defer srv.Close()
		srvURL = srv.URL

		u, _ := url.Parse(srvURL)
		handler := &stubChallengeHandler{
			fn: func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
				gotChallengeURL = req.URL
				gotKind = req.Kind
				return contract.ChallengeResult{
					Passed: true,
					HTML:   "<html>homepage-not-json</html>",
					Cookies: []contract.CookieDTO{
						{Name: "waf_pass", Value: "1", Domain: u.Hostname(), Path: "/"},
					},
				}, nil
			},
		}
		coord := NewChallengeCoordinator(handler, jar, cfg)
		client := NewSourceHTTPClient(SourceClientOptions{
			HTTPClient: &http.Client{Jar: jar},
			Config:     cfg,
			Challenge:  coord,
			Source:     "comix",
		})

		body, err := client.Get(context.Background(), srvURL+"/api/manga")
		if err != nil {
			t.Fatalf("COMIX_WAF Get failed: %v", err)
		}
		if body != `{"ok":true}` {
			t.Fatalf("COMIX_WAF returned %q, must NOT return HTML", body)
		}
		if gotKind != contract.ChallengeComixWAF {
			t.Fatalf("kind = %s, want COMIX_WAF", gotKind)
		}
		if !strings.HasSuffix(gotChallengeURL, "/@waf/custom") {
			t.Fatalf("challengeURL = %q", gotChallengeURL)
		}
	})

	t.Run("CLOUDFLARE returns non-empty HTML directly", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("cf-mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<title>请稍候…</title>`))
		}))
		defer srv.Close()

		handler := &stubChallengeHandler{
			fn: func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
				return contract.ChallengeResult{Passed: true, HTML: "<html>rendered-ok</html>"}, nil
			},
		}
		client := NewSourceHTTPClient(SourceClientOptions{
			HTTPClient: srv.Client(),
			Challenge:  handler,
			Source:     "asura",
		})
		body, err := client.Get(context.Background(), srv.URL+"/novels")
		if err != nil {
			t.Fatalf("CF Get failed: %v", err)
		}
		if body != "<html>rendered-ok</html>" {
			t.Fatalf("CF body = %q", body)
		}
	})

	t.Run("ACCESS_BUTTON detects 安全验证 and PostForm/PostJSON work", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/verify" {
				if attempts.Add(1) == 1 {
					_, _ = w.Write([]byte(`<html><head><title>安全验证</title></head></html>`))
					return
				}
				_, _ = w.Write([]byte("verified-page"))
				return
			}
			if r.URL.Path == "/form" {
				_ = r.ParseForm()
				_, _ = fmt.Fprintf(w, "k=%s", r.FormValue("k"))
				return
			}
			if r.URL.Path == "/json" {
				b, _ := io.ReadAll(r.Body)
				_, _ = w.Write(b)
				return
			}
		}))
		defer srv.Close()

		var seenKind contract.ChallengeKind
		handler := &stubChallengeHandler{
			fn: func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
				seenKind = req.Kind
				return contract.ChallengeResult{Passed: true}, nil
			},
		}
		client := NewSourceHTTPClient(SourceClientOptions{
			HTTPClient:    srv.Client(),
			Challenge:     handler,
			Source:        "banshanren",
			ChallengeKind: contract.ChallengeAccessButton,
		})

		body, err := client.Get(context.Background(), srv.URL+"/verify")
		if err != nil || body != "verified-page" || seenKind != contract.ChallengeAccessButton {
			t.Fatalf("ACCESS_BUTTON failed: body=%q kind=%s err=%v", body, seenKind, err)
		}

		formResp, err := client.PostForm(context.Background(), srv.URL+"/form", map[string]string{"k": "v1"})
		if err != nil || formResp != "k=v1" {
			t.Fatalf("PostForm = %q, err=%v", formResp, err)
		}

		jsonResp, err := client.PostJSON(context.Background(), srv.URL+"/json", `{"a":1}`)
		if err != nil || jsonResp != `{"a":1}` {
			t.Fatalf("PostJSON = %q, err=%v", jsonResp, err)
		}
	})
}

func TestMissavHTTPClientParity(t *testing.T) {
	jar, _ := NewDiskCookieJar("")
	cfg := contract.NewRuntimeConfig()
	cfg.SetContentLanguage("cn")

	var lastReqPath, lastReferer, lastMethod string
	var lastCookie string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastReqPath = r.URL.Path
		lastReferer = r.Header.Get("Referer")
		lastMethod = r.Method
		lastCookie = r.Header.Get("Cookie")

		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte("<html>home</html>"))
		case "/cn/saved":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/cn/bare403":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("forbidden without cf signals"))
		case "/cn/cf":
			w.Header().Set("cf-mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<title>Just a moment...</title>"))
		case "/api/items/42/save":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]bool{"saved": true})
		case "/cn/api/login":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauth"}`))
		case "/en/playlists/delete":
			_ = r.ParseForm()
			if r.FormValue("_token") == "expired" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("deleted:" + r.FormValue("_token")))
		default:
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "123", Path: "/"})
			_, _ = w.Write([]byte("ok:" + r.URL.Path))
		}
	}))
	defer srv.Close()

	mc := NewMissavHTTPClient(MissavClientOptions{
		HTTPClient: srv.Client(),
		CookieJar:  jar,
		Config:     cfg,
		BaseURL:    srv.URL,
	})

	// 1. 裸 403 不是挑战，应返回 ErrHTTPStatus(403)。
	_, err := mc.FetchHTML(context.Background(), "/bare403")
	if !contract.HasCode(err, contract.ErrHTTPStatus) {
		t.Fatalf("bare 403 err = %v, want ErrHTTPStatus", err)
	}

	// 2. CF 挑战返回 ErrChallengeRequired。
	_, err = mc.FetchHTML(context.Background(), "/cf")
	if !contract.HasCode(err, contract.ErrChallengeRequired) {
		t.Fatalf("cf err = %v, want ErrChallengeRequired", err)
	}

	// 3. 受保护页面 302 回 `/` 判定为 ErrSessionExpired。
	_, err = mc.FetchHTML(context.Background(), "/saved")
	if !contract.HasCode(err, contract.ErrSessionExpired) {
		t.Fatalf("redirect to / err = %v, want ErrSessionExpired", err)
	}

	// 4. rawPath=true 不拼语言段。
	body, err := mc.RequestJSON(context.Background(), http.MethodPost, "/api/items/42/save", "", true)
	if err != nil || !strings.Contains(body, `"saved":true`) {
		t.Fatalf("RequestJSON rawPath failed: body=%q err=%v", body, err)
	}
	if lastReqPath != "/api/items/42/save" || lastMethod != http.MethodPost || lastReferer != srv.URL+"/cn/" {
		t.Fatalf("unexpected rawPath request: path=%q method=%q referer=%q", lastReqPath, lastMethod, lastReferer)
	}

	// 5. JSON 401 -> ErrSessionExpired。
	_, err = mc.PostJSON(context.Background(), "/api/login", `{"email":"a"}`)
	if !contract.HasCode(err, contract.ErrSessionExpired) {
		t.Fatalf("JSON 401 err = %v, want ErrSessionExpired", err)
	}

	// 6. PostForm 支持绝对 URL action，且 401 -> ErrSessionExpired。
	absAction := srv.URL + "/en/playlists/delete"
	formBody, err := mc.PostForm(context.Background(), absAction, map[string]string{"_token": "ok"})
	if err != nil || formBody != "deleted:ok" || lastReqPath != "/en/playlists/delete" {
		t.Fatalf("PostForm abs failed: body=%q path=%q err=%v", formBody, lastReqPath, err)
	}
	_, err = mc.PostForm(context.Background(), absAction, map[string]string{"_token": "expired"})
	if !contract.HasCode(err, contract.ErrSessionExpired) {
		t.Fatalf("PostForm 401 err = %v, want ErrSessionExpired", err)
	}

	// 7. ClearCookies 清空 Cookie。
	_, err = mc.FetchHTML(context.Background(), "/set-cookie")
	if err != nil {
		t.Fatalf("set-cookie failed: %v", err)
	}
	_, _ = mc.FetchHTML(context.Background(), "/check-cookie")
	if !strings.Contains(lastCookie, "sid=123") {
		t.Fatalf("expected sid=123 cookie, got %q", lastCookie)
	}
	mc.ClearCookies()
	_, _ = mc.FetchHTML(context.Background(), "/check-cookie-after-clear")
	if strings.Contains(lastCookie, "sid=123") {
		t.Fatalf("expected cookies cleared, got %q", lastCookie)
	}
}
