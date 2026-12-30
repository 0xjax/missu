package mediaproxy

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
)

// Options 配置本地图片与流媒体代理处理器。
type Options struct {
	HTTPClient     *http.Client
	Config         *contract.RuntimeConfig
	Token          string
	BaseURL        string
	MaxSliceHeight int
}

// Handler 实现 http.Handler，统一承接 `/proxy/image`、`/proxy/image-meta` 与 `/proxy/media`。
type Handler struct {
	client         *http.Client
	cfg            *contract.RuntimeConfig
	token          string
	baseURL        string
	maxSliceHeight int
}

// NewHandler 创建本地代理处理器。
func NewHandler(opts Options) *Handler {
	cfg := opts.Config
	if cfg == nil {
		cfg = contract.NewRuntimeConfig()
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	maxSlice := opts.MaxSliceHeight
	if maxSlice <= 0 {
		maxSlice = defaultMaxSliceHeight
	}
	return &Handler{
		client:         client,
		cfg:            cfg,
		token:          opts.Token,
		baseURL:        strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/"),
		maxSliceHeight: maxSlice,
	}
}

// ServeHTTP 校验令牌后分发图片代理、图片分片元数据与流媒体代理路由。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// NOTE: 本地回环代理仅监听 127.0.0.1 且由随机 64 位十六进制令牌保护；
	// 放行 CORS 响应头以支持桌面端 WebView2 嵌入式 hls.js XHR 拉取 m3u8 / ts 分片。
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Range, If-Range, X-Missu-Token")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if h.token != "" {
		provided := r.URL.Query().Get("t")
		if provided == "" {
			provided = r.Header.Get("X-Missu-Token")
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(h.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}

	switch r.URL.Path {
	case RouteImage:
		h.handleImage(w, r)
	case RouteImageMeta:
		h.handleImageMeta(w, r)
	case RouteMedia:
		h.handleMedia(w, r)
	default:
		http.NotFound(w, r)
	}
}

func parseTargetURL(w http.ResponseWriter, r *http.Request) (*url.URL, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("u"))
	if raw == "" {
		http.Error(w, "missing u parameter", http.StatusBadRequest)
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		http.Error(w, "invalid target url", http.StatusBadRequest)
		return nil, false
	}
	return u, true
}
