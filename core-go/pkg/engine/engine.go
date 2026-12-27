package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/articles"
	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/ecdict"
	"app.missu/core/pkg/literature"
	"app.missu/core/pkg/mediaproxy"
	"app.missu/core/pkg/netx"
	"app.missu/core/pkg/server"
	"app.missu/core/pkg/sources/comic"
	"app.missu/core/pkg/sources/missav"
	"app.missu/core/pkg/sources/novel"
	"app.missu/core/pkg/sources/video"
	"app.missu/core/pkg/store"
	"app.missu/core/pkg/syncdata"
)

const (
	defaultHTTPTimeout    = 30 * time.Second
	defaultMissavTimeout  = 20 * time.Second
	defaultShutdownWindow = 5 * time.Second
)

// Options 配置 Missu 核心引擎的持久化目录、离线资产、网络与平台回调。
type Options struct {
	// DataDir 存放 user.db、cookies.json 与 literature-packs/；留空时使用纯内存存储（适合测试）。
	DataDir string
	// LiteratureCoreDBPath 可选；非空且文件存在时打开只读诗文精简库。
	LiteratureCoreDBPath string
	// LiteraturePackJSONPath 可选；非空且文件存在时初始化完整诗文库 PackManager。
	LiteraturePackJSONPath string
	// LiteratureReleaseBaseURL 可选；留空时由 PackManager 按 literature-pack.json 的 databaseVersion 自动推导 literature-v<N>。
	LiteratureReleaseBaseURL string
	// ArticlesJSONPath 可选；非空且文件存在时加载离线科普文章。
	ArticlesJSONPath string
	// ECDICTDBPath 可选；非空且文件存在时挂载完整 ECDICT SQLite，否则使用内置核心词表。
	ECDICTDBPath string
	// ContentLanguage 站点语言代码，默认 "cn"。
	ContentLanguage string
	// UserAgent 可选默认 UA；留空时使用 contract.DefaultUserAgent。
	UserAgent string
	// DisableUTLS 为 true 时禁用 uTLS 指纹模拟，回退标准 net/http.Transport（便于单测）。
	DisableUTLS bool
	// ChallengeHandler 可选平台人机验证宿主回调（Windows WebView2 / Android ChallengeOverlay）。
	ChallengeHandler contract.ChallengeHandler
	// Credentials 可选平台安全凭据存储（仅 MissAV 使用）。
	Credentials contract.CredentialsProvider
}

// Engine 装配 Missu 跨端核心后端的全部子系统并对外暴露本地回环 HTTP API 与媒体代理。
type Engine struct {
	Config      *contract.RuntimeConfig
	CookieJar   *netx.DiskCookieJar
	Coordinator *netx.ChallengeCoordinator
	Proxy       *mediaproxy.Handler
	Server      *server.Server
	Missav      *missav.API
	Videos      *video.Repository
	Comics      *comic.Repository
	Novels      *novel.Repository
	Literature  *literature.Repository
	PackManager *literature.PackManager
	Articles    *articles.Repository
	Dict        *ecdict.Dictionary
	Store       *store.Store
	Sync        *syncdata.Manager

	credentials contract.CredentialsProvider
	transport   *netx.UTLSTransport
	packCtx     context.Context
	packCancel  context.CancelFunc

	closeOnce sync.Once
	closeErr  error
}

// New 按传入配置初始化所有核心子系统并注册全部 `/api/*` 与 `/proxy/*` 路由。
func New(opts Options) (*Engine, error) {
	cfg := contract.NewRuntimeConfig()
	if lang := strings.TrimSpace(opts.ContentLanguage); lang != "" {
		cfg.SetContentLanguage(lang)
	}
	if ua := strings.TrimSpace(opts.UserAgent); ua != "" {
		cfg.SetUserAgent(ua)
	}

	dataDir := strings.TrimSpace(opts.DataDir)
	cookiePath := ""
	storePath := ":memory:"
	if dataDir != "" {
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			return nil, fmt.Errorf("engine: create data dir: %w", err)
		}
		cookiePath = filepath.Join(dataDir, "cookies.json")
		storePath = filepath.Join(dataDir, "user.db")
	}

	jar, err := netx.NewDiskCookieJar(cookiePath)
	if err != nil {
		return nil, fmt.Errorf("engine: init cookie jar: %w", err)
	}

	userStore, err := store.Open(storePath)
	if err != nil {
		return nil, fmt.Errorf("engine: open user store: %w", err)
	}

	var litRepo *literature.Repository
	var packMgr *literature.PackManager
	var dict *ecdict.Dictionary

	cleanupOnError := func() {
		if litRepo != nil {
			_ = litRepo.Close()
		}
		if dict != nil {
			_ = dict.Close()
		}
		_ = userStore.Close()
	}

	transport := netx.NewUTLSTransport(netx.UTLSConfig{
		Disabled: opts.DisableUTLS,
	})
	coordinator := netx.NewChallengeCoordinator(opts.ChallengeHandler, jar, cfg)

	sourceHTTP := &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   defaultHTTPTimeout,
	}
	missavHTTP := &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   defaultMissavTimeout,
	}
	// 流媒体与完整库下载可能持续较长时间，不设总请求体超时，由 UTLSTransport 的建连与响应头超时兜底。
	streamHTTP := &http.Client{
		Transport: transport,
		Jar:       jar,
	}

	missavClient := netx.NewMissavHTTPClient(netx.MissavClientOptions{
		HTTPClient: missavHTTP,
		CookieJar:  jar,
		Config:     cfg,
	})
	missavAPI := missav.NewAPI(missav.APIOptions{
		Client:      missavClient,
		Challenge:   coordinator,
		Credentials: opts.Credentials,
	})

	sourceClient := netx.NewSourceHTTPClient(netx.SourceClientOptions{
		HTTPClient: sourceHTTP,
		Config:     cfg,
		Challenge:  coordinator,
	})
	videosRepo := video.NewRepository(sourceClient)
	comicsRepo := comic.NewDefaultRepository(comic.ClientFactoryOptions{
		HTTPClient: sourceHTTP,
		Config:     cfg,
		Challenge:  coordinator,
	})
	novelsRepo := novel.NewRepository(sourceClient)

	coreDBPath := strings.TrimSpace(opts.LiteratureCoreDBPath)
	if coreDBPath != "" && fileExists(coreDBPath) {
		litRepo, err = literature.Open(coreDBPath)
		if err != nil {
			cleanupOnError()
			return nil, fmt.Errorf("engine: open literature db: %w", err)
		}
	}

	packJSONPath := strings.TrimSpace(opts.LiteraturePackJSONPath)
	if litRepo != nil && dataDir != "" && packJSONPath != "" && fileExists(packJSONPath) {
		packMgr, err = literature.NewPackManager(literature.PackManagerConfig{
			CoreDBPath:  coreDBPath,
			CatalogPath: packJSONPath,
			DataDir:     dataDir,
			BaseURL:     strings.TrimSpace(opts.LiteratureReleaseBaseURL),
			HTTPClient:  streamHTTP,
		}, litRepo)
		if err != nil {
			cleanupOnError()
			return nil, fmt.Errorf("engine: init literature pack manager: %w", err)
		}
		if activePath := packMgr.ActiveDBPath(); activePath != "" && activePath != coreDBPath {
			if repErr := litRepo.ReplaceDB(activePath); repErr != nil {
				// 完整库文件异常时自动回退至精简库，不阻塞引擎启动。
				_ = packMgr.UseCore(context.Background())
			}
		}
	}

	var articlesRepo *articles.Repository
	articlesPath := strings.TrimSpace(opts.ArticlesJSONPath)
	if articlesPath != "" && fileExists(articlesPath) {
		articlesRepo, err = articles.LoadFile(articlesPath)
		if err != nil {
			cleanupOnError()
			return nil, fmt.Errorf("engine: load articles: %w", err)
		}
	} else {
		articlesRepo, err = articles.LoadBytes([]byte(`{"articles":[]}`))
		if err != nil {
			cleanupOnError()
			return nil, fmt.Errorf("engine: init empty articles: %w", err)
		}
	}

	dict = ecdict.New()
	dictPath := strings.TrimSpace(opts.ECDICTDBPath)
	if dictPath != "" && fileExists(dictPath) {
		if err := dict.LoadDB(dictPath); err != nil {
			cleanupOnError()
			return nil, fmt.Errorf("engine: load ecdict db: %w", err)
		}
	}

	srv, err := server.New(server.Options{
		Config: cfg,
	})
	if err != nil {
		cleanupOnError()
		return nil, fmt.Errorf("engine: create loopback server: %w", err)
	}

	proxy := mediaproxy.NewHandler(mediaproxy.Options{
		HTTPClient: streamHTTP,
		Config:     cfg,
		Token:      srv.Token(),
	})

	packCtx, packCancel := context.WithCancel(context.Background())
	syncMgr := syncdata.NewManager(userStore)

	e := &Engine{
		Config:      cfg,
		CookieJar:   jar,
		Coordinator: coordinator,
		Proxy:       proxy,
		Server:      srv,
		Missav:      missavAPI,
		Videos:      videosRepo,
		Comics:      comicsRepo,
		Novels:      novelsRepo,
		Literature:  litRepo,
		PackManager: packMgr,
		Articles:    articlesRepo,
		Dict:        dict,
		Store:       userStore,
		Sync:        syncMgr,
		credentials: opts.Credentials,
		transport:   transport,
		packCtx:     packCtx,
		packCancel:  packCancel,
	}
	e.registerRoutes()
	return e, nil
}

// Start 在 `127.0.0.1:0` 上启动本地回环 HTTP 服务。
func (e *Engine) Start() error {
	if e == nil || e.Server == nil {
		return errors.New("engine: server not initialized")
	}
	return e.Server.Start()
}

// Close 优雅关闭 HTTP 服务、取消后台任务、持久化 Cookie 并关闭全部数据库连接。
func (e *Engine) Close() error {
	if e == nil {
		return nil
	}
	e.closeOnce.Do(func() {
		var errs []error

		if e.packCancel != nil {
			e.packCancel()
		}
		if e.PackManager != nil {
			e.PackManager.CancelDownload()
		}
		if e.Sync != nil {
			e.Sync.Close()
		}
		if e.Server != nil {
			ctx, cancel := context.WithTimeout(context.Background(), defaultShutdownWindow)
			err := e.Server.Shutdown(ctx)
			cancel()
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				errs = append(errs, err)
			}
		}
		if e.transport != nil {
			e.transport.CloseIdleConnections()
		}
		if e.CookieJar != nil {
			if err := e.CookieJar.Save(); err != nil {
				errs = append(errs, err)
			}
		}
		if e.Literature != nil {
			if err := e.Literature.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if e.Dict != nil {
			if err := e.Dict.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if e.Store != nil {
			if err := e.Store.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		e.closeErr = errors.Join(errs...)
	})
	return e.closeErr
}

// BaseURL 返回已启动回环服务的 `http://127.0.0.1:<port>` 地址。
func (e *Engine) BaseURL() string {
	if e == nil || e.Server == nil {
		return ""
	}
	return e.Server.BaseURL()
}

// Token 返回本地回环服务的 64 位十六进制会话令牌。
func (e *Engine) Token() string {
	if e == nil || e.Server == nil {
		return ""
	}
	return e.Server.Token()
}

// ImageProxyURL 构造带令牌校验的本地图片代理地址。
func (e *Engine) ImageProxyURL(rawURL, referer, sourceID string) string {
	return mediaproxy.BuildImageURL(e.BaseURL(), e.Token(), rawURL, referer, sourceID)
}

// ImageMetaProxyURL 构造带令牌校验的图片尺寸与条漫分片元数据代理地址。
func (e *Engine) ImageMetaProxyURL(rawURL, referer, sourceID string, maxSliceHeight int) string {
	return mediaproxy.BuildImageMetaURL(e.BaseURL(), e.Token(), rawURL, referer, sourceID, maxSliceHeight)
}

// MediaProxyURL 构造带令牌校验的本地流媒体（HLS / MP4）代理地址。
func (e *Engine) MediaProxyURL(rawURL, referer, sourceID string) string {
	return mediaproxy.BuildMediaURL(e.BaseURL(), e.Token(), rawURL, referer, sourceID)
}

// SyncCookies 将平台 WebView 回传的 Cookie 批量导入 Go CookieJar 并落盘。
func (e *Engine) SyncCookies(cookies []contract.CookieDTO) {
	if e == nil || e.CookieJar == nil {
		return
	}
	e.CookieJar.Import(cookies)
}

// ExportCookies 导出匹配 rawURL 的全部有效 CookieDTO 供平台 WebView 同步。
func (e *Engine) ExportCookies(rawURL string) []contract.CookieDTO {
	if e == nil || e.CookieJar == nil {
		return nil
	}
	return e.CookieJar.Export(rawURL)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
