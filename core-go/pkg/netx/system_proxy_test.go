//go:build windows

package netx

import (
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseWindowsProxyServer(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		reqScheme string
		want      string
		wantErr   bool
	}{
		{
			name:      "单值无协议默认 http",
			raw:       "127.0.0.1:7890",
			reqScheme: "https",
			want:      "http://127.0.0.1:7890",
		},
		{
			name:      "单值显式 http 协议",
			raw:       "http://127.0.0.1:7890",
			reqScheme: "https",
			want:      "http://127.0.0.1:7890",
		},
		{
			name:      "单值显式 https 协议",
			raw:       "https://proxy.example.com:8443",
			reqScheme: "https",
			want:      "https://proxy.example.com:8443",
		},
		{
			name:      "单值 socks 规范化为 socks5",
			raw:       "socks://127.0.0.1:7891",
			reqScheme: "https",
			want:      "socks5://127.0.0.1:7891",
		},
		{
			name:      "单值 IPv6 代理地址",
			raw:       "[::1]:7890",
			reqScheme: "http",
			want:      "http://[::1]:7890",
		},
		{
			name:      "分协议匹配 http",
			raw:       "http=127.0.0.1:7890;https=127.0.0.1:7892;socks=127.0.0.1:7891",
			reqScheme: "http",
			want:      "http://127.0.0.1:7890",
		},
		{
			name:      "分协议匹配 https 走明文 HTTP CONNECT 代理",
			raw:       "http=127.0.0.1:7890;https=127.0.0.1:7892;socks=127.0.0.1:7891",
			reqScheme: "https",
			want:      "http://127.0.0.1:7892",
		},
		{
			name:      "分协议显式 https 代理 URL 保留 https",
			raw:       "https=https://secure-proxy.local:8443",
			reqScheme: "https",
			want:      "https://secure-proxy.local:8443",
		},
		{
			name:      "分协议缺省 https 时回退 socks",
			raw:       "http=127.0.0.1:7890;socks=127.0.0.1:7891",
			reqScheme: "https",
			want:      "socks5://127.0.0.1:7891",
		},
		{
			name:      "分协议仅配 http 时 https 不走代理",
			raw:       "http=127.0.0.1:7890",
			reqScheme: "https",
			want:      "",
		},
		{
			name:      "空白配置返回 nil",
			raw:       "   ",
			reqScheme: "https",
			want:      "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseWindowsProxyServer(tc.raw, tc.reqScheme)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (url=%v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			gotStr := ""
			if got != nil {
				gotStr = got.String()
			}
			if gotStr != tc.want {
				t.Fatalf("parseWindowsProxyServer(%q, %q) = %q, want %q", tc.raw, tc.reqScheme, gotStr, tc.want)
			}
		})
	}
}

func TestShouldBypassProxyAndLoopback(t *testing.T) {
	override := "localhost;127.*;10.*;192.168.*;*.local;.corp.internal;172.16.0.0/12;api.dev:8080;<local>"

	tests := []struct {
		name     string
		rawURL   string
		override string
		bypass   bool
	}{
		{
			name:     "127.0.0.1 即使 ProxyOverride 为空也强制直连",
			rawURL:   "http://127.0.0.1:18080/api/health",
			override: "",
			bypass:   true,
		},
		{
			name:     "127.x 回环地址强制直连",
			rawURL:   "https://127.0.0.2:443/test",
			override: "",
			bypass:   true,
		},
		{
			name:     "IPv6 回环 ::1 强制直连",
			rawURL:   "http://[::1]:8080/proxy/image",
			override: "",
			bypass:   true,
		},
		{
			name:     "localhost 与子域强制直连",
			rawURL:   "http://api.localhost:3000/v1",
			override: "",
			bypass:   true,
		},
		{
			name:     "<local> 放行无点号内网主机名",
			rawURL:   "http://nas-box:5000/video",
			override: override,
			bypass:   true,
		},
		{
			name:     "<local> 不放行公网域名",
			rawURL:   "https://example.com/path",
			override: "<local>",
			bypass:   false,
		},
		{
			name:     "通配符 *.local 命中",
			rawURL:   "https://printer.local/status",
			override: override,
			bypass:   true,
		},
		{
			name:     "通配符 *.local 不误伤后缀域名",
			rawURL:   "https://notlocal.com/",
			override: override,
			bypass:   false,
		},
		{
			name:     "通配符 192.168.* 命中",
			rawURL:   "http://192.168.1.10:8080/",
			override: override,
			bypass:   true,
		},
		{
			name:     "前导点 .corp.internal 命中根与子域",
			rawURL:   "https://git.corp.internal/repo",
			override: override,
			bypass:   true,
		},
		{
			name:     "CIDR 172.16.0.0/12 命中",
			rawURL:   "http://172.20.5.9/",
			override: override,
			bypass:   true,
		},
		{
			name:     "带端口规则仅命中匹配端口",
			rawURL:   "http://api.dev:8080/ping",
			override: override,
			bypass:   true,
		},
		{
			name:     "带端口规则不命中其他端口",
			rawURL:   "http://api.dev:9090/ping",
			override: override,
			bypass:   false,
		},
		{
			name:     "公网域名正常走代理",
			rawURL:   "https://missav.ws/cn/",
			override: override,
			bypass:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.rawURL)
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", tc.rawURL, err)
			}
			got := shouldBypassProxy(u, tc.override)
			if got != tc.bypass {
				t.Fatalf("shouldBypassProxy(%q, %q) = %v, want %v", tc.rawURL, tc.override, got, tc.bypass)
			}
		})
	}
}

func TestDefaultProxyPrecedenceAndCacheTTL(t *testing.T) {
	// 隔离环境变量，避免受宿主机代理变量影响。
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	var mu sync.Mutex
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	regCfg := windowsProxyConfig{
		enabled:  true,
		server:   "127.0.0.1:7890",
		override: "localhost;192.168.*;*.local;<local>",
	}
	var readCount atomic.Int32

	origCache := defaultWindowsProxyCache
	testCache := newWindowsProxyCache(3*time.Second, func() windowsProxyConfig {
		readCount.Add(1)
		mu.Lock()
		defer mu.Unlock()
		return regCfg
	})
	testCache.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	defaultWindowsProxyCache = testCache
	t.Cleanup(func() {
		defaultWindowsProxyCache = origCache
	})

	reqPublic, _ := http.NewRequest(http.MethodGet, "https://example.com/feed", nil)
	reqLoopback, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:19999/api/status", nil)
	reqLocalHost, _ := http.NewRequest(http.MethodGet, "http://myserver/test", nil)

	// 1. 无环境变量时命中 Windows 系统代理，且 3 秒内复用缓存。
	p1, err := DefaultProxy(reqPublic)
	if err != nil || p1 == nil || p1.String() != "http://127.0.0.1:7890" {
		t.Fatalf("first DefaultProxy = %v, err=%v, want http://127.0.0.1:7890", p1, err)
	}
	p2, err := DefaultProxy(reqPublic)
	if err != nil || p2 == nil || p2.String() != "http://127.0.0.1:7890" {
		t.Fatalf("second DefaultProxy = %v, err=%v", p2, err)
	}
	if readCount.Load() != 1 {
		t.Fatalf("registry read count within TTL = %d, want 1", readCount.Load())
	}

	// 2. 127.0.0.1 与 <local> 绝不经过代理。
	if p, err := DefaultProxy(reqLoopback); err != nil || p != nil {
		t.Fatalf("loopback DefaultProxy = %v, err=%v, want nil", p, err)
	}
	if p, err := DefaultProxy(reqLocalHost); err != nil || p != nil {
		t.Fatalf("<local> DefaultProxy = %v, err=%v, want nil", p, err)
	}

	// 3. 显式环境变量优先级高于 Windows 系统代理。
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:10809")
	pEnv, err := DefaultProxy(reqPublic)
	if err != nil || pEnv == nil || pEnv.String() != "http://127.0.0.1:10809" {
		t.Fatalf("env override DefaultProxy = %v, err=%v, want http://127.0.0.1:10809", pEnv, err)
	}
	// 即使配置了显式代理环境变量，127.0.0.1 依然直连。
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:10809")
	if p, err := DefaultProxy(reqLoopback); err != nil || p != nil {
		t.Fatalf("loopback with HTTP_PROXY = %v, err=%v, want nil", p, err)
	}

	// 4. 清除环境变量并推进时钟超过 3 秒，关闭系统代理立即生效。
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	mu.Lock()
	regCfg = windowsProxyConfig{enabled: false}
	now = now.Add(3*time.Second + 10*time.Millisecond)
	mu.Unlock()

	pOff, err := DefaultProxy(reqPublic)
	if err != nil || pOff != nil {
		t.Fatalf("after disabling proxy = %v, err=%v, want nil", pOff, err)
	}
	if readCount.Load() != 2 {
		t.Fatalf("registry read count after TTL = %d, want 2", readCount.Load())
	}
}

func TestUTLSTransportDynamicProxySwitch(t *testing.T) {
	// 启动目标 TLS 服务。
	targetSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("target-ok"))
	}))
	defer targetSrv.Close()

	// 启动简易 HTTP CONNECT 代理，记录被经由次数。
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "connect only", http.StatusMethodNotAllowed)
			return
		}
		proxyHits.Add(1)
		upConn, err := net.DialTimeout("tcp", r.Host, 5*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			_ = upConn.Close()
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		clientConn, _, err := hj.Hijack()
		if err != nil {
			_ = upConn.Close()
			return
		}
		_, _ = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		go func() {
			defer upConn.Close()
			defer clientConn.Close()
			_, _ = io.Copy(upConn, clientConn)
		}()
		go func() {
			defer upConn.Close()
			defer clientConn.Close()
			_, _ = io.Copy(clientConn, upConn)
		}()
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}

	var useProxy atomic.Bool
	pool := x509.NewCertPool()
	pool.AddCert(targetSrv.Certificate())

	tr := NewUTLSTransport(UTLSConfig{
		RootCAs: pool,
		Proxy: func(*http.Request) (*url.URL, error) {
			if useProxy.Load() {
				return proxyURL, nil
			}
			return nil, nil
		},
	})
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	// 第一次直连。
	resp1, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("direct request failed: %v", err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	if string(b1) != "target-ok" || proxyHits.Load() != 0 {
		t.Fatalf("direct request body=%q proxyHits=%d", string(b1), proxyHits.Load())
	}

	// 动态开启代理，无需重建 UTLSTransport 应立即切换到 CONNECT 代理。
	useProxy.Store(true)
	resp2, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("proxied request failed: %v", err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if string(b2) != "target-ok" || proxyHits.Load() != 1 {
		t.Fatalf("proxied request body=%q proxyHits=%d, want 1", string(b2), proxyHits.Load())
	}
}
