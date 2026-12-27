package netx

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http2"
)

// UTLSConfig 配置 UTLSTransport 的浏览器指纹与回退行为。
type UTLSConfig struct {
	// Disabled 为 true 时完全回退到标准 net/http.Transport（便于单测或禁用指纹模拟）。
	Disabled bool
	// ClientHelloID 指定 uTLS 模拟的浏览器指纹，默认 utls.HelloChrome_Auto。
	ClientHelloID utls.ClientHelloID
	// DialTimeout 控制 TCP 建连超时，默认 15s。
	DialTimeout time.Duration
	// TLSHandshakeTimeout 控制 TLS 握手超时，默认 15s。
	TLSHandshakeTimeout time.Duration
	// ResponseHeaderTimeout 控制等待响应头超时，默认 30s。
	ResponseHeaderTimeout time.Duration
	// Proxy 代理选择函数，默认 DefaultProxy（环境变量优先，Windows 回退系统注册表代理）。
	Proxy func(*http.Request) (*url.URL, error)
	// RootCAs 可选自定义根证书池（测试 httptest.NewTLSServer 时可注入）。
	RootCAs *x509.CertPool
	// InsecureSkipVerify 仅用于本地调试或测试，默认 false。
	InsecureSkipVerify bool
	// Fallback 可选自定义标准传输层，用于明文 HTTP 或 Disabled 状态。
	Fallback *http.Transport
}

// UTLSTransport 实现基于 uTLS（HelloChrome_Auto）的 http.RoundTripper，
// 按服务端 ALPN 协商结果自动路由到 HTTP/2 或 HTTP/1.1 连接池；
// 明文 HTTP 与 Disabled 模式自动回退标准 http.Transport。
type UTLSTransport struct {
	disabled              bool
	clientHelloID         utls.ClientHelloID
	dialTimeout           time.Duration
	tlsHandshakeTimeout   time.Duration
	responseHeaderTimeout time.Duration
	proxyFunc             func(*http.Request) (*url.URL, error)
	rootCAs               *x509.CertPool
	insecureSkipVerify    bool

	stdTransport *http.Transport
	dialer       *net.Dialer

	mu         sync.RWMutex
	transports map[string]http.RoundTripper
	addrLocks  map[string]*sync.Mutex
}

// NewUTLSTransport 创建 UTLSTransport，未填写的字段自动应用默认超时与 HelloChrome_Auto 指纹。
func NewUTLSTransport(cfg UTLSConfig) *UTLSTransport {
	helloID := cfg.ClientHelloID
	if helloID.Client == "" {
		helloID = utls.HelloChrome_Auto
	}
	dialTimeout := cfg.DialTimeout
	if dialTimeout <= 0 {
		dialTimeout = 15 * time.Second
	}
	handshakeTimeout := cfg.TLSHandshakeTimeout
	if handshakeTimeout <= 0 {
		handshakeTimeout = 15 * time.Second
	}
	headerTimeout := cfg.ResponseHeaderTimeout
	if headerTimeout <= 0 {
		headerTimeout = 30 * time.Second
	}
	proxyFn := cfg.Proxy
	if proxyFn == nil {
		proxyFn = DefaultProxy
	}

	dialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
	}

	var stdTr *http.Transport
	if cfg.Fallback != nil {
		stdTr = cfg.Fallback.Clone()
	} else {
		stdTr = &http.Transport{
			Proxy:                 proxyFn,
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   handshakeTimeout,
			ResponseHeaderTimeout: headerTimeout,
			ExpectContinueTimeout: 1 * time.Second,
			TLSClientConfig: &tls.Config{
				RootCAs:            cfg.RootCAs,
				InsecureSkipVerify: cfg.InsecureSkipVerify,
			},
		}
	}

	return &UTLSTransport{
		disabled:              cfg.Disabled,
		clientHelloID:         helloID,
		dialTimeout:           dialTimeout,
		tlsHandshakeTimeout:   handshakeTimeout,
		responseHeaderTimeout: headerTimeout,
		proxyFunc:             proxyFn,
		rootCAs:               cfg.RootCAs,
		insecureSkipVerify:    cfg.InsecureSkipVerify,
		stdTransport:          stdTr,
		dialer:                dialer,
		transports:            make(map[string]http.RoundTripper),
		addrLocks:             make(map[string]*sync.Mutex),
	}
}

// RoundTrip 执行一次 HTTP 请求；明文 HTTP 或禁用 uTLS 时直接走标准 http.Transport。
func (t *UTLSTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("netx: nil request or URL")
	}
	if t.disabled || !strings.EqualFold(req.URL.Scheme, "https") {
		return t.stdTransport.RoundTrip(req)
	}

	addr := authorityAddr(req.URL)
	tr, err := t.getOrCreateTransport(req, addr)
	if err != nil {
		return nil, err
	}
	return tr.RoundTrip(req)
}

// CloseIdleConnections 关闭所有缓存传输层中的空闲连接。
func (t *UTLSTransport) CloseIdleConnections() {
	if t.stdTransport != nil {
		t.stdTransport.CloseIdleConnections()
	}
	t.mu.RLock()
	list := make([]http.RoundTripper, 0, len(t.transports))
	for _, tr := range t.transports {
		list = append(list, tr)
	}
	t.mu.RUnlock()

	type idleCloser interface {
		CloseIdleConnections()
	}
	for _, tr := range list {
		if ic, ok := tr.(idleCloser); ok {
			ic.CloseIdleConnections()
		}
	}
}

func (t *UTLSTransport) getOrCreateTransport(req *http.Request, addr string) (http.RoundTripper, error) {
	// NOTE: 每次路由先解析当前代理地址并编入连接池键，确保 Windows 切换系统代理后
	// 在 3 秒缓存过期即刻生效，不沿用旧直连或旧代理连接池。
	proxyURL, err := t.proxyFunc(req)
	if err != nil {
		return nil, err
	}
	// 非 HTTP/HTTPS 代理（如 socks5）回退标准传输层。
	if proxyURL != nil && !strings.EqualFold(proxyURL.Scheme, "http") && !strings.EqualFold(proxyURL.Scheme, "https") {
		return t.stdTransport, nil
	}

	cacheKey := transportCacheKey(addr, proxyURL)
	t.mu.RLock()
	tr, ok := t.transports[cacheKey]
	t.mu.RUnlock()
	if ok {
		return tr, nil
	}

	addrMu := t.lockForAddr(cacheKey)
	addrMu.Lock()
	defer addrMu.Unlock()

	t.mu.RLock()
	tr, ok = t.transports[cacheKey]
	t.mu.RUnlock()
	if ok {
		return tr, nil
	}

	// NOTE: 首连通过 uTLS 探测服务端实际协商的 ALPN（h2 或 http/1.1），
	// 再把已握手的连接交给对应的连接池复用，避免首请求重复握手。
	uConn, err := t.dialUTLS(req.Context(), addr, proxyURL, "")
	if err != nil {
		return nil, err
	}

	proto := uConn.ConnectionState().NegotiatedProtocol
	var initialMu sync.Mutex
	initialConn := net.Conn(uConn)
	takeInitial := func() net.Conn {
		initialMu.Lock()
		defer initialMu.Unlock()
		c := initialConn
		initialConn = nil
		return c
	}

	if proto == http2.NextProtoTLS {
		h2Tr := &http2.Transport{
			AllowHTTP: false,
			DialTLSContext: func(ctx context.Context, network, dialAddr string, _ *tls.Config) (net.Conn, error) {
				if c := takeInitial(); c != nil {
					return c, nil
				}
				return t.dialUTLS(ctx, dialAddr, proxyURL, "")
			},
			ReadIdleTimeout: 30 * time.Second,
			PingTimeout:     15 * time.Second,
		}
		tr = h2Tr
	} else {
		h1Tr := &http.Transport{
			DialTLSContext: func(ctx context.Context, network, dialAddr string) (net.Conn, error) {
				if c := takeInitial(); c != nil {
					return c, nil
				}
				return t.dialUTLS(ctx, dialAddr, proxyURL, "http/1.1")
			},
			ForceAttemptHTTP2:     false,
			MaxIdleConns:          16,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: t.responseHeaderTimeout,
			ExpectContinueTimeout: 1 * time.Second,
		}
		tr = h1Tr
	}

	t.mu.Lock()
	t.transports[cacheKey] = tr
	t.mu.Unlock()
	return tr, nil
}

func transportCacheKey(addr string, proxyURL *url.URL) string {
	if proxyURL == nil {
		return addr
	}
	return addr + "|" + proxyURL.String()
}

func (t *UTLSTransport) lockForAddr(addr string) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()
	m, ok := t.addrLocks[addr]
	if !ok {
		m = &sync.Mutex{}
		t.addrLocks[addr] = m
	}
	return m
}

func (t *UTLSTransport) dialUTLS(ctx context.Context, addr string, proxyURL *url.URL, forceALPN string) (*utls.UConn, error) {
	rawConn, err := t.dialRawConn(ctx, addr, proxyURL)
	if err != nil {
		return nil, err
	}

	serverName, _, splitErr := net.SplitHostPort(addr)
	if splitErr != nil {
		serverName = addr
	}

	tlsCfg := &utls.Config{
		ServerName:         serverName,
		RootCAs:            t.rootCAs,
		InsecureSkipVerify: t.insecureSkipVerify,
		MinVersion:         utls.VersionTLS12,
	}

	var uConn *utls.UConn
	if forceALPN != "" {
		// 当源站已确认仅支持 HTTP/1.1 时，重拨改写 ALPN 列表为单一 http/1.1，
		// 防止 http.Transport 意外收到 h2 流。
		spec, specErr := utls.UTLSIdToSpec(t.clientHelloID)
		if specErr == nil {
			patchALPN(&spec, []string{forceALPN})
			uConn = utls.UClient(rawConn, tlsCfg, utls.HelloCustom)
			if applyErr := uConn.ApplyPreset(&spec); applyErr != nil {
				_ = rawConn.Close()
				return nil, applyErr
			}
		}
	}
	if uConn == nil {
		uConn = utls.UClient(rawConn, tlsCfg, t.clientHelloID)
	}

	handshakeCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline && t.tlsHandshakeTimeout > 0 {
		handshakeCtx, cancel = context.WithTimeout(ctx, t.tlsHandshakeTimeout)
		defer cancel()
	}

	if err := uConn.HandshakeContext(handshakeCtx); err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	return uConn, nil
}

func (t *UTLSTransport) dialRawConn(ctx context.Context, targetAddr string, proxyURL *url.URL) (net.Conn, error) {
	if proxyURL == nil {
		return t.dialer.DialContext(ctx, "tcp", targetAddr)
	}

	proxyAddr := authorityAddr(proxyURL)
	conn, err := t.dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}

	if strings.EqualFold(proxyURL.Scheme, "https") {
		pHost, _, _ := net.SplitHostPort(proxyAddr)
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName:         pHost,
			RootCAs:            t.rootCAs,
			InsecureSkipVerify: t.insecureSkipVerify,
		})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tlsConn
	}

	connectReq := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: targetAddr},
		Host:   targetAddr,
		Header: make(http.Header),
	}
	if proxyURL.User != nil {
		// 保留标准 Basic 代理认证。
		connectReq.SetBasicAuth("", "")
		auth := connectReq.Header.Get("Authorization")
		connectReq.Header.Del("Authorization")
		u := proxyURL.User.Username()
		p, _ := proxyURL.User.Password()
		reqTmp := &http.Request{Header: make(http.Header)}
		reqTmp.SetBasicAuth(u, p)
		auth = reqTmp.Header.Get("Authorization")
		if auth != "" {
			connectReq.Header.Set("Proxy-Authorization", auth)
		}
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else if t.dialTimeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(t.dialTimeout))
	}
	if err := connectReq.Write(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, connectReq)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf("netx: proxy CONNECT %s failed: %s", targetAddr, resp.Status)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func patchALPN(spec *utls.ClientHelloSpec, protos []string) {
	for _, ext := range spec.Extensions {
		if alpn, ok := ext.(*utls.ALPNExtension); ok {
			alpn.AlpnProtocols = protos
			return
		}
	}
}

func authorityAddr(u *url.URL) string {
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(host, port)
}
