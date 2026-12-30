package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
)

const (
	// HeaderSessionToken 是 `/api/*` 接口校验用的会话令牌请求头。
	HeaderSessionToken = "X-Missu-Token"
	// QuerySessionToken 是 `/proxy/*` 代理路由校验用的查询参数名。
	QuerySessionToken = "t"
	// SessionTokenBytes 为 32 字节（64 字符十六进制）。
	SessionTokenBytes = 32
)

// RouteRegistrar 供 Phase 1/2 数据源与本地存储模块接入自定义 HTTP 路由。
type RouteRegistrar interface {
	RegisterRoutes(mux *http.ServeMux)
}

// RouteRegistrarFunc 允许用函数实现 RouteRegistrar。
type RouteRegistrarFunc func(mux *http.ServeMux)

func (f RouteRegistrarFunc) RegisterRoutes(mux *http.ServeMux) { f(mux) }

// APIHandlerFunc 返回业务数据或错误，由服务端统一封装为 JSON 信封响应。
type APIHandlerFunc func(w http.ResponseWriter, r *http.Request) (any, error)

// Options 配置本地回环 HTTP 服务。
type Options struct {
	Config       *contract.RuntimeConfig
	ProxyHandler http.Handler
	// Token 可选（仅供单测固定值）；留空时自动生成 32 字节随机十六进制 SessionToken。
	Token string
	// ReadHeaderTimeout 默认 10s，防止本地慢连接占用。
	ReadHeaderTimeout time.Duration
}

// Server 严格监听 `127.0.0.1:0`，以随机 32 字节十六进制令牌保护 `/api/*` 与 `/proxy/*`。
type Server struct {
	cfg          *contract.RuntimeConfig
	token        string
	mux          *http.ServeMux
	proxyHandler http.Handler
	httpServer   *http.Server

	mu       sync.RWMutex
	listener net.Listener
	addr     string
	baseURL  string
}

// GenerateSessionToken 生成 32 字节密码学随机十六进制令牌（64 字符）。
func GenerateSessionToken() (string, error) {
	buf := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// New 创建本地回环服务实例，并注册内置 `/api/health` 与 `/api/config/language`。
func New(opts Options) (*Server, error) {
	cfg := opts.Config
	if cfg == nil {
		cfg = contract.NewRuntimeConfig()
	}
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		var err error
		token, err = GenerateSessionToken()
		if err != nil {
			return nil, fmt.Errorf("server: generate session token: %w", err)
		}
	}
	readHeaderTimeout := opts.ReadHeaderTimeout
	if readHeaderTimeout <= 0 {
		readHeaderTimeout = 10 * time.Second
	}

	s := &Server{
		cfg:          cfg,
		token:        token,
		mux:          http.NewServeMux(),
		proxyHandler: opts.ProxyHandler,
	}
	s.registerBuiltinRoutes()
	if opts.ProxyHandler != nil {
		s.MountProxy(opts.ProxyHandler)
	}

	s.httpServer = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return s, nil
}

// Token 返回当前会话令牌。
func (s *Server) Token() string { return s.token }

// Config 返回运行时配置。
func (s *Server) Config() *contract.RuntimeConfig { return s.cfg }

// Mux 返回底层路由表，便于模块化注册。
func (s *Server) Mux() *http.ServeMux { return s.mux }

// Addr 返回 Start 后实际监听的 `127.0.0.1:<port>` 地址。
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.addr
}

// BaseURL 返回 `http://127.0.0.1:<port>` 格式的基址。
func (s *Server) BaseURL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.baseURL
}

// Register 通过 RouteRegistrar 挂载一组路由。
func (s *Server) Register(r RouteRegistrar) {
	if r != nil {
		r.RegisterRoutes(s.mux)
	}
}

// RegisterRoutes 直接向底层 http.ServeMux 注册路由。
func (s *Server) RegisterRoutes(fn func(mux *http.ServeMux)) {
	if fn != nil {
		fn(s.mux)
	}
}

// HandleAPI 注册返回 `(any, error)` 的接口处理器并自动包装统一 JSON 信封。
func (s *Server) HandleAPI(pattern string, fn APIHandlerFunc) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		data, err := fn(w, r)
		if err != nil {
			WriteError(w, err)
			return
		}
		WriteOK(w, data)
	})
}

// MountProxy 将图片/媒体代理处理器挂载到 `/proxy/` 前缀下。
func (s *Server) MountProxy(h http.Handler) {
	if h == nil {
		return
	}
	s.proxyHandler = h
	s.mux.Handle("/proxy/", h)
}

// Handler 返回挂接了 panic 恢复与令牌校验中间件的完整 http.Handler。
func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.authMiddleware(s.mux))
}

// Start 严格绑定 `127.0.0.1:0` 并在后台协程开始服务。
func (s *Server) Start() error {
	s.mu.Lock()
	if s.listener != nil {
		s.mu.Unlock()
		return errors.New("server: already started")
	}
	// CRITICAL: 必须仅绑定 IPv4 回环地址 `127.0.0.1:0`，禁止暴露到局域网接口。
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.listener = ln
	s.addr = ln.Addr().String()
	s.baseURL = "http://" + s.addr
	s.mu.Unlock()

	go func() {
		_ = s.httpServer.Serve(ln)
	}()
	return nil
}

// Shutdown 优雅关闭 HTTP 服务。
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

// Close 立即关闭 HTTP 服务与监听端口。
func (s *Server) Close() error {
	return s.httpServer.Close()
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasPrefix(path, "/api/"):
			if !s.validToken(r.Header.Get(HeaderSessionToken)) {
				WriteError(w, &contract.APIError{
					Code:       contract.ErrInvalidCredentials,
					HTTPStatus: http.StatusUnauthorized,
					Detail:     "invalid or missing X-Missu-Token",
					Retryable:  false,
				})
				return
			}
			next.ServeHTTP(w, r)
		case strings.HasPrefix(path, "/proxy/"):
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Range, If-Range, X-Missu-Token")
				w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if !s.validToken(r.URL.Query().Get(QuerySessionToken)) {
				WriteError(w, &contract.APIError{
					Code:       contract.ErrInvalidCredentials,
					HTTPStatus: http.StatusUnauthorized,
					Detail:     "invalid or missing proxy token",
					Retryable:  false,
				})
				return
			}
			next.ServeHTTP(w, r)
		default:
			WriteError(w, &contract.APIError{
				Code:       contract.ErrNotFound,
				HTTPStatus: http.StatusNotFound,
				Detail:     "route not found",
				Retryable:  false,
			})
		}
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				WriteError(w, &contract.APIError{
					Code:       contract.ErrInternal,
					HTTPStatus: http.StatusInternalServerError,
					Detail:     fmt.Sprintf("panic: %v", rec),
					Retryable:  false,
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validToken(candidate string) bool {
	if candidate == "" || s.token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(s.token)) == 1
}

type healthPayload struct {
	Status   string `json:"status"`
	Language string `json:"language"`
}

type languagePayload struct {
	Language       string `json:"language"`
	AcceptLanguage string `json:"acceptLanguage"`
}

type updateLanguageRequest struct {
	Language string `json:"language"`
}

func (s *Server) registerBuiltinRoutes() {
	s.HandleAPI("/api/health", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if r.Method != http.MethodGet {
			return nil, &contract.APIError{
				Code:      contract.ErrInvalidArgument,
				Detail:    "method not allowed",
				Retryable: false,
			}
		}
		return healthPayload{
			Status:   "ok",
			Language: s.cfg.ContentLanguage(),
		}, nil
	})

	s.HandleAPI("/api/config/language", func(w http.ResponseWriter, r *http.Request) (any, error) {
		switch r.Method {
		case http.MethodGet:
			return languagePayload{
				Language:       s.cfg.ContentLanguage(),
				AcceptLanguage: s.cfg.AcceptLanguage(),
			}, nil
		case http.MethodPost, http.MethodPut:
			var req updateLanguageRequest
			if err := DecodeJSON(r, &req); err != nil {
				return nil, err
			}
			if strings.TrimSpace(req.Language) == "" {
				return nil, &contract.APIError{
					Code:      contract.ErrInvalidArgument,
					Detail:    "language is required",
					Retryable: false,
				}
			}
			s.cfg.SetContentLanguage(req.Language)
			return languagePayload{
				Language:       s.cfg.ContentLanguage(),
				AcceptLanguage: s.cfg.AcceptLanguage(),
			}, nil
		default:
			return nil, &contract.APIError{
				Code:      contract.ErrInvalidArgument,
				Detail:    "method not allowed",
				Retryable: false,
			}
		}
	})
}
