// Package uiapp 实现 Missu Windows 桌面端完整 MyGo Native UI 应用壳层、导航、多源浏览与沉浸阅读器。
package uiapp

import (
	"context"
	"math/rand"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/engine"
	"app.missu/core/pkg/store"
	"app.missu/core/pkg/syncdata"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/media"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ConfirmSpec 描述通用二次确认对话框参数。
type ConfirmSpec struct {
	Title        string
	Description  string
	ConfirmLabel string
	IsDanger     bool
	OnConfirm    func()
}

// App 持有 Missu 桌面端全部响应式信号、路由状态、引擎引用与平台窗口句柄。
type App struct {
	eng         *engine.Engine
	paths       *platform.Paths
	mediaLoader *media.Loader
	comicLoader *media.ComicPageLoader
	iconPNG     []byte

	winMu    sync.Mutex
	win      *mygo.Window
	uiCtx    *ui.Context
	quitting atomic.Bool

	// 前台使用统计与成人连续使用提醒状态
	usageMu           sync.Mutex
	usageActive       bool
	usageCategory     contract.UsageCategory
	usageLastTick     time.Time
	adultActiveMs     int64
	adultNextPromptMs int64
	adultLeftAt       time.Time
	adultDismissed    bool
	adultReminderOpen atomic.Bool

	// 核心导航与设置信号（基于 MyGo 原生 ui.Router：前进/后退历史栈 + Keep-Alive 页面保活）
	router          *ui.Router
	navMu           sync.RWMutex
	navHistory      []Route
	navIdx          int
	pendingNavDelta int
	activeTab       *ui.Signal[RouteKind]
	railExpanded    *ui.Signal[bool]
	settings        *ui.Signal[store.AppSettings]
	systemLocale    *ui.Signal[string]

	// 首页状态（零网络请求）
	homeRightMode  *ui.Signal[string] // "guide" | "article" | "pressure" | "stats"
	homeGuideID    *ui.Signal[string]
	homeArticle    *ui.Signal[*contract.Article]
	articleRecent  []string
	articleRng     *rand.Rand
	articleMu      sync.Mutex
	usageSummary   *ui.Signal[*contract.UsageSummary]
	usageTrendDays *ui.Signal[int] // 7 | 30

	// 我的（主从双栏，默认停留在本地设置，零预拉）
	mineSection *ui.Signal[string] // "settings" | "favorites" | "history" | "stats" | "missav_account"

	// 统一内容库与片单同步版本号
	libTab       *ui.Signal[string] // "favorites" | "history"
	libFilter    *ui.Signal[string] // "all" | "novels" | "comics" | "literature" | "videos"
	libVer       *ui.Signal[int]
	playlistsVer *ui.Signal[int]

	// 诗文状态
	litQuery      *ui.Signal[string]
	litKind       *ui.Signal[contract.LiteratureKind]
	litSort       *ui.Signal[contract.LiteratureSort]
	litFavOnly    *ui.Signal[bool]
	litItems      *ui.Signal[[]contract.LiteratureWorkSummary]
	litHasMore    *ui.Signal[bool]
	litOffset     *ui.Signal[int]
	litLoading       *ui.Signal[bool]
	litError         *ui.Signal[string]
	litLoadMoreErr   *ui.Signal[string]
	litSelectedID    *ui.Signal[string]
	litSelected      *ui.Signal[*contract.LiteratureWork]
	litDetailLoading *ui.Signal[bool]
	litDetailError   *ui.Signal[string]
	litChapterIdx    *ui.Signal[int]
	litAuxTab        *ui.Signal[string] // "notes" | "translation" | "appreciation"
	litFavSetVer     *ui.Signal[int]
	litFavMeta       *ui.Signal[map[string]litFavSummary]
	litFavMetaMu     sync.Mutex
	litFavMetaBusy   map[string]bool
	litPackStatus    *ui.Signal[contract.LiteraturePackStatus]
	litPackErr       *ui.Signal[string]
	litListMu        sync.Mutex
	litListCancel    context.CancelFunc
	litListGen       uint64
	litDetailMu      sync.Mutex
	litDetailGen     uint64

	// 视频播放全屏、最近影片源、账号与 MissAV 远端收藏缓存状态
	lastVideoSource     string
	videoFullscreen     *ui.Signal[bool]
	missavUser          *ui.Signal[*contract.AccountUser]
	remoteSavedVideos   *ui.Signal[[]contract.VideoSummary]
	remoteSavedNextPage *ui.Signal[int]
	remoteSavedLoading  *ui.Signal[bool]
	remoteSavedLoaded   *ui.Signal[bool]
	remoteSavedErr      *ui.Signal[string]

	// 小说阅读器偏好信号
	novelTheme      *ui.Signal[string]
	novelFontSize   *ui.Signal[float64]
	novelLineHeight *ui.Signal[float64]
	novelTwoCol     *ui.Signal[bool]
	novelIndent     *ui.Signal[bool]
	novelPageMode   *ui.Signal[string] // "SCROLL" | "PAGED"
	novelMargin     *ui.Signal[string] // "NARROW" | "NORMAL" | "WIDE"
	novelFontFamily *ui.Signal[string] // "SANS" | "SERIF"

	// 漫画与小说详情 5 分钟内存 TTL 缓存（详情 -> 阅读器 -> 返回免重拉网络）
	detailCacheMu    sync.Mutex
	comicDetailCache map[string]cachedComicDetail
	novelDetailCache map[string]cachedNovelDetail

	// 漫画阅读器偏好信号
	comicMode  *ui.Signal[string] // "WEBTOON" | "LTR" | "RTL"
	comicBg    *ui.Signal[string] // "PURE_BLACK" | "DARK_GRAY" | "WHITE"
	comicZoom  *ui.Signal[float64]
	comicGapDp *ui.Signal[int] // 0 | 8

	// 全局弹窗与快捷搜索
	shortcutsOpen      *ui.Signal[bool]
	quickSearchOpen    *ui.Signal[bool]
	quickSearchQuery   *ui.Signal[string]
	quickSearchTarget  *ui.Signal[string]
	confirmOpen        *ui.Signal[bool]
	confirmSpec        *ui.Signal[ConfirmSpec]
	reminderOpen       *ui.Signal[bool]
	reminderElapsedMin *ui.Signal[int]
	packModalOpen      *ui.Signal[bool]

	// 本地备份与局域网直连同步状态
	syncLANStatus    *ui.Signal[syncdata.LANHostStatus]
	syncShowPairCode *ui.Signal[bool]
	syncBusy         *ui.Signal[bool]
	syncMessage      *ui.Signal[string]
	syncMessageIsErr *ui.Signal[bool]
	syncCancelMu     sync.Mutex
	syncCancel       context.CancelFunc

	// 阅读器与浏览页跨组件快捷键钩子（按注册序号防旧页清理误删新页钩子）
	keyHookMu  sync.Mutex
	keyHookSeq uint64
	keyHooks   map[string]keyHookEntry
}

type keyHookEntry struct {
	id uint64
	fn func()
}

// New 初始化 Missu 桌面端应用状态并从持久化 Store 载入初始偏好与离线文章。
func New(eng *engine.Engine, paths *platform.Paths, iconPNG []byte) *App {
	settings := store.DefaultSettings()
	if eng != nil && eng.Store != nil {
		if loaded, err := eng.Store.GetSettings(); err == nil {
			settings = loaded
		}
	}

	var cacheDir string
	if paths != nil {
		cacheDir = filepath.Join(paths.CacheDir(), "images")
	}
	httpClient := &http.Client{Timeout: 30 * time.Second}
	imgLoader := media.NewLoader(media.LoaderOptions{
		HTTPClient: httpClient,
		CacheDir:   cacheDir,
	})
	comicLoader := media.NewComicPageLoader(imgLoader, media.ComicPageLoaderOptions{
		HTTPClient: httpClient,
	})

	initialTab := RouteHome
	if strings.EqualFold(strings.TrimSpace(settings.StartupTab), "EXPLORE") {
		initialTab = RouteExplore
	}

	initialRoute := Route{Kind: initialTab, Tab: initialTab}
	router := ui.NewRouter(encodeRouteLocation(initialRoute))
	router.Transition = ui.PageNone
	router.MaxKeepAlive = 10

	a := &App{
		eng:         eng,
		paths:       paths,
		mediaLoader: imgLoader,
		comicLoader: comicLoader,
		iconPNG:     iconPNG,

		usageActive:   true,
		usageCategory: contract.UsageOther,
		usageLastTick: time.Now(),

		router:       router,
		navHistory:   []Route{initialRoute},
		navIdx:       0,
		activeTab:    ui.NewSignal[RouteKind](initialTab),
		railExpanded: ui.NewSignal(true),
		settings:     ui.NewSignal(settings),
		systemLocale: ui.NewSignal(i18n.LangZhHans),

		homeRightMode:  ui.NewSignal("guide"),
		homeGuideID:    ui.NewSignal("desire"),
		homeArticle:    ui.NewSignalFunc[*contract.Article](nil, func(x, y *contract.Article) bool { return x == y }),
		articleRng:     rand.New(rand.NewSource(time.Now().UnixNano())),
		usageSummary:   ui.NewSignalFunc[*contract.UsageSummary](nil, func(x, y *contract.UsageSummary) bool { return x == y }),
		usageTrendDays: ui.NewSignal(7),

		mineSection: ui.NewSignal("settings"),

		libTab:       ui.NewSignal("favorites"),
		libFilter:    ui.NewSignal("all"),
		libVer:       ui.NewSignal(0),
		playlistsVer: ui.NewSignal(0),

		litQuery:      ui.NewSignal(""),
		litKind:       ui.NewSignal(contract.LiteratureKindAll),
		litSort:       ui.NewSignal(contract.LiteratureSortProminence),
		litFavOnly:    ui.NewSignal(false),
		litItems:      ui.NewSignalFunc([]contract.LiteratureWorkSummary{}, func(x, y []contract.LiteratureWorkSummary) bool { return false }),
		litHasMore:    ui.NewSignal(false),
		litOffset:     ui.NewSignal(0),
		litLoading:       ui.NewSignal(false),
		litError:         ui.NewSignal(""),
		litLoadMoreErr:   ui.NewSignal(""),
		litSelectedID:    ui.NewSignal(""),
		litSelected:      ui.NewSignalFunc[*contract.LiteratureWork](nil, func(x, y *contract.LiteratureWork) bool { return x == y }),
		litDetailLoading: ui.NewSignal(false),
		litDetailError:   ui.NewSignal(""),
		litChapterIdx:    ui.NewSignal(0),
		litAuxTab:        ui.NewSignal("notes"),
		litFavSetVer:     ui.NewSignal(0),
		litFavMeta:       ui.NewSignalFunc(map[string]litFavSummary{}, func(_, _ map[string]litFavSummary) bool { return false }),
		litFavMetaBusy:   make(map[string]bool),
		litPackStatus:    ui.NewSignal(contract.LiteraturePackStatus{CoreWorkCount: 10011, FullWorkCount: 167212}),
		litPackErr:       ui.NewSignal(""),

		videoFullscreen:     ui.NewSignal(false),
		missavUser:          ui.NewSignalFunc[*contract.AccountUser](nil, func(x, y *contract.AccountUser) bool { return x == y }),
		remoteSavedVideos:   ui.NewSignalFunc([]contract.VideoSummary{}, func(_, _ []contract.VideoSummary) bool { return false }),
		remoteSavedNextPage: ui.NewSignal(0),
		remoteSavedLoading:  ui.NewSignal(false),
		remoteSavedLoaded:   ui.NewSignal(false),
		remoteSavedErr:      ui.NewSignal(""),

		novelTheme:      ui.NewSignal(theme.NovelThemeFollowApp),
		novelFontSize:   ui.NewSignal(18.0),
		novelLineHeight: ui.NewSignal(1.75),
		novelTwoCol:     ui.NewSignal(false),
		novelIndent:     ui.NewSignal(true),
		novelPageMode:   ui.NewSignal("SCROLL"),
		novelMargin:     ui.NewSignal("NORMAL"),
		novelFontFamily: ui.NewSignal("SANS"),

		comicDetailCache: make(map[string]cachedComicDetail),
		novelDetailCache: make(map[string]cachedNovelDetail),

		comicMode:  ui.NewSignal("WEBTOON"),
		comicBg:    ui.NewSignal(theme.ComicBgPureBlack),
		comicZoom:  ui.NewSignal(1.0),
		comicGapDp: ui.NewSignal(0),

		shortcutsOpen:      ui.NewSignal(false),
		quickSearchOpen:    ui.NewSignal(false),
		quickSearchQuery:   ui.NewSignal(""),
		quickSearchTarget:  ui.NewSignal("literature"),
		confirmOpen:        ui.NewSignal(false),
		confirmSpec:        ui.NewSignalFunc(ConfirmSpec{}, func(x, y ConfirmSpec) bool { return false }),
		reminderOpen:       ui.NewSignal(false),
		reminderElapsedMin: ui.NewSignal(25),
		packModalOpen:      ui.NewSignal(false),

		syncLANStatus:    ui.NewSignalFunc(syncdata.LANHostStatus{}, func(_, _ syncdata.LANHostStatus) bool { return false }),
		syncShowPairCode: ui.NewSignal(false),
		syncBusy:         ui.NewSignal(false),
		syncMessage:      ui.NewSignal(""),
		syncMessageIsErr: ui.NewSignal(false),

		keyHooks: make(map[string]keyHookEntry),
	}

	a.initRouterHooks()

	// 初始化本地离线数据（首页随机文章、使用统计、MissAV 账号缓存、诗文库状态、阅读器偏好）
	a.loadInitialLocalState()
	return a
}

func (a *App) loadInitialLocalState() {
	if a.eng == nil {
		return
	}
	if a.eng.Articles != nil {
		if art := a.eng.Articles.SelectNext("", nil, a.articleRng); art != nil {
			a.homeArticle.Set(art)
			a.homeRightMode.Set("article")
			a.articleRecent = append(a.articleRecent, art.ID)
		}
	}
	if a.eng.Store != nil {
		today := time.Now().Local().Format("2006-01-02")
		if sum, err := a.eng.Store.GetSummary(today); err == nil {
			a.usageSummary.Set(sum)
		}
		if prof, err := a.eng.Store.GetProfile(); err == nil && prof != nil {
			a.missavUser.Set(prof)
		}
		// 读取持久化的阅读器偏好
		var rp readerPrefsPayload
		if ok, err := a.eng.Store.GetJSON(store.NamespaceReaderPrefs, "desktop", &rp); err == nil && ok {
			if rp.NovelTheme != "" {
				a.novelTheme.Set(rp.NovelTheme)
			}
			if rp.NovelFontSize >= 14 && rp.NovelFontSize <= 28 {
				a.novelFontSize.Set(rp.NovelFontSize)
			}
			if rp.NovelLineHeight >= 1.4 && rp.NovelLineHeight <= 2.2 {
				a.novelLineHeight.Set(rp.NovelLineHeight)
			}
			a.novelTwoCol.Set(rp.NovelTwoCol)
			a.novelIndent.Set(rp.NovelIndent)
			if rp.NovelPageMode == "PAGED" || rp.NovelPageMode == "SCROLL" {
				a.novelPageMode.Set(rp.NovelPageMode)
			}
			if rp.NovelMargin == "NARROW" || rp.NovelMargin == "NORMAL" || rp.NovelMargin == "WIDE" {
				a.novelMargin.Set(rp.NovelMargin)
			}
			if rp.NovelFontFamily == "SANS" || rp.NovelFontFamily == "SERIF" {
				a.novelFontFamily.Set(rp.NovelFontFamily)
			}
			if rp.ComicMode != "" {
				a.comicMode.Set(rp.ComicMode)
			}
			if rp.ComicBg != "" {
				a.comicBg.Set(rp.ComicBg)
			}
			if rp.ComicZoom >= 0.5 && rp.ComicZoom <= 2.0 {
				a.comicZoom.Set(rp.ComicZoom)
			}
			if rp.ComicGapDp == 0 || rp.ComicGapDp == 8 {
				a.comicGapDp.Set(rp.ComicGapDp)
			}
		}
	}
	if a.eng.PackManager != nil {
		a.litPackStatus.Set(a.eng.PackManager.Status())
	}
	if a.eng.Sync != nil {
		a.syncLANStatus.Set(a.eng.Sync.LANStatus())
	}
	a.syncContentLanguage(a.settings.Peek().AppLanguage)
}

type readerPrefsPayload struct {
	NovelTheme      string  `json:"novelTheme"`
	NovelFontSize   float64 `json:"novelFontSize"`
	NovelLineHeight float64 `json:"novelLineHeight"`
	NovelTwoCol     bool    `json:"novelTwoCol"`
	NovelIndent     bool    `json:"novelIndent"`
	NovelPageMode   string  `json:"novelPageMode"`
	NovelMargin     string  `json:"novelMargin"`
	NovelFontFamily string  `json:"novelFontFamily"`
	ComicMode       string  `json:"comicMode"`
	ComicBg         string  `json:"comicBg"`
	ComicZoom       float64 `json:"comicZoom"`
	ComicGapDp      int     `json:"comicGapDp"`
}

func (a *App) saveReaderPrefs() {
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	_ = a.eng.Store.SetJSON(store.NamespaceReaderPrefs, "desktop", readerPrefsPayload{
		NovelTheme:      a.novelTheme.Peek(),
		NovelFontSize:   a.novelFontSize.Peek(),
		NovelLineHeight: a.novelLineHeight.Peek(),
		NovelTwoCol:     a.novelTwoCol.Peek(),
		NovelIndent:     a.novelIndent.Peek(),
		NovelPageMode:   a.novelPageMode.Peek(),
		NovelMargin:     a.novelMargin.Peek(),
		NovelFontFamily: a.novelFontFamily.Peek(),
		ComicMode:       a.comicMode.Peek(),
		ComicBg:         a.comicBg.Peek(),
		ComicZoom:       a.comicZoom.Peek(),
		ComicGapDp:      a.comicGapDp.Peek(),
	})
}

const detailCacheTTL = 5 * time.Minute
const detailCacheMax = 24

type cachedComicDetail struct {
	detail    *contract.ComicDetail
	expiresAt time.Time
}

type cachedNovelDetail struct {
	detail    *contract.NovelDetail
	expiresAt time.Time
}

func (a *App) getCachedComicDetail(src contract.ComicSourceID, id string) *contract.ComicDetail {
	key := string(src) + ":" + id
	now := time.Now()
	a.detailCacheMu.Lock()
	defer a.detailCacheMu.Unlock()
	if ent, ok := a.comicDetailCache[key]; ok {
		if now.Before(ent.expiresAt) && ent.detail != nil {
			return ent.detail
		}
		delete(a.comicDetailCache, key)
	}
	return nil
}

func (a *App) putCachedComicDetail(src contract.ComicSourceID, id string, det *contract.ComicDetail) {
	if det == nil {
		return
	}
	key := string(src) + ":" + id
	now := time.Now()
	a.detailCacheMu.Lock()
	defer a.detailCacheMu.Unlock()
	if len(a.comicDetailCache) >= detailCacheMax {
		for k, v := range a.comicDetailCache {
			if now.After(v.expiresAt) || len(a.comicDetailCache) >= detailCacheMax {
				delete(a.comicDetailCache, k)
				if len(a.comicDetailCache) < detailCacheMax {
					break
				}
			}
		}
	}
	a.comicDetailCache[key] = cachedComicDetail{detail: det, expiresAt: now.Add(detailCacheTTL)}
}

func (a *App) getCachedNovelDetail(src contract.NovelSourceID, id string) *contract.NovelDetail {
	key := string(src) + ":" + id
	now := time.Now()
	a.detailCacheMu.Lock()
	defer a.detailCacheMu.Unlock()
	if ent, ok := a.novelDetailCache[key]; ok {
		if now.Before(ent.expiresAt) && ent.detail != nil {
			return ent.detail
		}
		delete(a.novelDetailCache, key)
	}
	return nil
}

func (a *App) putCachedNovelDetail(src contract.NovelSourceID, id string, det *contract.NovelDetail) {
	if det == nil {
		return
	}
	key := string(src) + ":" + id
	now := time.Now()
	a.detailCacheMu.Lock()
	defer a.detailCacheMu.Unlock()
	if len(a.novelDetailCache) >= detailCacheMax {
		for k, v := range a.novelDetailCache {
			if now.After(v.expiresAt) || len(a.novelDetailCache) >= detailCacheMax {
				delete(a.novelDetailCache, k)
				if len(a.novelDetailCache) < detailCacheMax {
					break
				}
			}
		}
	}
	a.novelDetailCache[key] = cachedNovelDetail{detail: det, expiresAt: now.Add(detailCacheTTL)}
}

// View 是传给 mygo.WindowOptions.Content = ui.View(app.View) 的根视图函数（仅挂载时运行一次）。
func (a *App) View() {
	c := ui.Current()
	a.winMu.Lock()
	a.uiCtx = c
	a.winMu.Unlock()

	if loc := strings.TrimSpace(c.Locale()); loc != "" {
		// NOTE: 初始化阶段直接记录系统语言用于 SYSTEM 回落，不触发视图体内写其他信号。
		a.systemLocale = ui.NewSignal(i18n.NormalizeLang(loc))
	}

	// 响应主题设置与系统偏好变化，自动刷新 M3E 色板
	ui.Effect(func() {
		st := a.settings.Get()
		mode := theme.ParseThemeMode(st.ThemeMode)
		src := theme.ParseColorSource(st.ColorSource)
		theme.ApplyWindowTheme(c, mode, src, st.PureBlack)
	})

	// 监听窗口前台激活态以精确统计前台使用时长
	activeReader := c.WindowActive()
	ui.Watch(activeReader.Get, func(active, _ bool) {
		a.setWindowForegroundActive(active)
	})

	// 窄窗（< 960px）自动折叠左侧导航轨，跨回宽窗（>= 960px）恢复展开，不干扰同档位内手动切换
	sizeReader := c.Size()
	ui.Watch(func() bool {
		w := sizeReader.Get().Width
		return w > 0 && w < 960
	}, func(narrow, _ bool) {
		a.railExpanded.Set(!narrow)
	})

	// 启动 60 秒周期检查点计时器 + 5 秒成人连续使用提醒检查（通过 c.After 在 UI 线程调度，卸载时自动取消）
	var cancelTicker func()
	var scheduleTick func()
	scheduleTick = func() {
		cancelTicker = c.After(60*time.Second, func() {
			a.FlushUsageNow()
			scheduleTick()
		})
	}
	scheduleTick()

	var cancelReminderTick func()
	var scheduleReminderTick func()
	scheduleReminderTick = func() {
		cancelReminderTick = c.After(5*time.Second, func() {
			a.checkAdultReminderThreshold()
			scheduleReminderTick()
		})
	}
	scheduleReminderTick()

	var cancelAutoLAN func()
	if a.eng != nil && a.eng.Sync != nil && a.eng.Sync.LANAutoStart() && !a.eng.Sync.LANStatus().Running {
		cancelAutoLAN = c.After(150*time.Millisecond, func() {
			a.startLANHostAsync(false)
		})
	}

	ui.OnCleanup(func() {
		if cancelTicker != nil {
			cancelTicker()
		}
		if cancelReminderTick != nil {
			cancelReminderTick()
		}
		if cancelAutoLAN != nil {
			cancelAutoLAN()
		}
		a.FlushUsageNow()
	})

	// 注册全局与阅读器快捷键
	a.registerGlobalShortcuts()

	// 渲染窗口外壳与全局弹窗
	a.renderShell()
	a.renderModals()
}

// registerGlobalShortcuts 注册全局快捷键（Ctrl+K、?、Ctrl+1/2/3、Ctrl+B、Esc 及阅读器翻页键）。
func (a *App) registerGlobalShortcuts() {
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.openQuickSearch() })
	ui.Shortcut(ui.Shift, ui.KeySlash, func() {
		if a.quickSearchOpen.Peek() || a.confirmOpen.Peek() || a.packModalOpen.Peek() || a.reminderOpen.Peek() {
			return
		}
		if !a.shortcutsOpen.Peek() && c != nil && c.FocusTakesText() {
			return
		}
		a.shortcutsOpen.Set(!a.shortcutsOpen.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if !a.isImmersiveRoutePeek() {
			a.railExpanded.Set(!a.railExpanded.Peek())
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.switchTopTab(RouteHome) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { a.switchTopTab(RouteExplore) })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { a.switchTopTab(RouteMine) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if c != nil && c.ShortcutRepeated() {
			return
		}
		switch {
		case a.confirmOpen.Peek():
			a.confirmOpen.Set(false)
		case a.shortcutsOpen.Peek():
			a.shortcutsOpen.Set(false)
		case a.quickSearchOpen.Peek():
			a.quickSearchOpen.Set(false)
		case a.packModalOpen.Peek():
			a.packModalOpen.Set(false)
		case a.reminderOpen.Peek():
			a.continueAdultReminder()
		case a.videoFullscreen.Peek():
			a.setVideoFullscreen(false)
		default:
			a.popRoute()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() { a.invokeKeyHook("prev") })
	ui.Shortcut(0, ui.KeyRight, func() { a.invokeKeyHook("next") })
	ui.Shortcut(0, ui.KeyPageUp, func() { a.invokeKeyHook("prev") })
	ui.Shortcut(0, ui.KeyPageDown, func() { a.invokeKeyHook("next") })
	ui.Shortcut(0, ui.KeySpace, func() { a.invokeKeyHook("space") })
	ui.Shortcut(0, ui.KeyBracketLeft, func() { a.invokeKeyHook("prev_chapter") })
	ui.Shortcut(0, ui.KeyBracketRight, func() { a.invokeKeyHook("next_chapter") })
	ui.Shortcut(0, ui.KeyF, func() { a.invokeKeyHook("fullscreen") })
}

func (a *App) isImmersiveRoutePeek() bool {
	r := a.peekCurrentRoute()
	return r.Kind == RouteNovelReader || r.Kind == RouteComicReader || (r.Kind == RouteVideoDetail && a.videoFullscreen.Peek())
}

func (a *App) setKeyHook(name string, fn func()) func() {
	a.keyHookMu.Lock()
	defer a.keyHookMu.Unlock()
	if fn == nil {
		delete(a.keyHooks, name)
		return func() {}
	}
	a.keyHookSeq++
	id := a.keyHookSeq
	a.keyHooks[name] = keyHookEntry{id: id, fn: fn}
	return func() {
		a.keyHookMu.Lock()
		if cur, ok := a.keyHooks[name]; ok && cur.id == id {
			delete(a.keyHooks, name)
		}
		a.keyHookMu.Unlock()
	}
}

func (a *App) invokeKeyHook(name string) {
	a.keyHookMu.Lock()
	entry := a.keyHooks[name]
	a.keyHookMu.Unlock()
	if entry.fn != nil {
		entry.fn()
	}
}

// --- 语言与本地化辅助 ---

// currentLang 返回当前生效的 i18n 语言代码（读取 settings 信号，具备响应式追踪）。
func (a *App) currentLang() string {
	appLang := strings.ToUpper(strings.TrimSpace(a.settings.Get().AppLanguage))
	switch appLang {
	case "ZH_HANS":
		return i18n.LangZhHans
	case "ZH_HANT":
		return i18n.LangZhHant
	case "EN":
		return i18n.LangEN
	case "JA":
		return i18n.LangJA
	default:
		return a.systemLocale.Get()
	}
}

// peekLang 非响应式读取当前生效语言代码（用于事件处理与非绑定路径）。
func (a *App) peekLang() string {
	appLang := strings.ToUpper(strings.TrimSpace(a.settings.Peek().AppLanguage))
	switch appLang {
	case "ZH_HANS":
		return i18n.LangZhHans
	case "ZH_HANT":
		return i18n.LangZhHant
	case "EN":
		return i18n.LangEN
	case "JA":
		return i18n.LangJA
	default:
		return a.systemLocale.Peek()
	}
}

func (a *App) tr(key string, args ...any) string {
	return i18n.T(a.currentLang(), key, args...)
}

func (a *App) trPeek(key string, args ...any) string {
	return i18n.T(a.peekLang(), key, args...)
}

func (a *App) trLang(lang, key string, args ...any) string {
	return i18n.T(lang, key, args...)
}

func (a *App) trBind(key string, args ...any) func() string {
	return func() string {
		return a.tr(key, args...)
	}
}

// syncContentLanguage 将界面语言同步到 core-go 的内容语言配置。
func (a *App) syncContentLanguage(appLang string) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	switch strings.ToUpper(strings.TrimSpace(appLang)) {
	case "ZH_HANT":
		a.eng.Config.SetContentLanguage("tw")
	case "EN":
		a.eng.Config.SetContentLanguage("en")
	case "JA":
		a.eng.Config.SetContentLanguage("ja")
	case "ZH_HANS":
		a.eng.Config.SetContentLanguage("cn")
	default:
		switch a.systemLocale.Peek() {
		case i18n.LangZhHant:
			a.eng.Config.SetContentLanguage("tw")
		case i18n.LangEN:
			a.eng.Config.SetContentLanguage("en")
		case i18n.LangJA:
			a.eng.Config.SetContentLanguage("ja")
		default:
			a.eng.Config.SetContentLanguage("cn")
		}
	}
}

// applyReloadedSettings 将导入或云同步回写后的设置应用到内存信号、内容语言与窗口主题源。
func (a *App) applyReloadedSettings(next store.AppSettings) {
	a.settings.Set(next)
	a.syncContentLanguage(next.AppLanguage)
	// NOTE: mygo.Theme.SetSource 会调度到原生主线程循环，仅在已挂载真实窗口时调用，避免无头测试阻塞。
	if a.Window() != nil {
		mygo.Theme.SetSource(theme.ToMyGoThemeSource(theme.ParseThemeMode(next.ThemeMode)))
	}
}

// updateSettings 统一更新并持久化 AppSettings，同步主题源与内容语言。
func (a *App) updateSettings(mutate func(*store.AppSettings)) {
	next := a.settings.Peek()
	mutate(&next)
	a.applyReloadedSettings(next)
	if a.eng != nil && a.eng.Store != nil {
		_ = a.eng.Store.SetSettings(next)
	}
}

// cycleThemeMode 在 System -> Light -> Dark 之间快速轮换明暗模式。
func (a *App) cycleThemeMode() {
	a.updateSettings(func(st *store.AppSettings) {
		switch theme.ParseThemeMode(st.ThemeMode) {
		case theme.ThemeModeSystem:
			st.ThemeMode = string(theme.ThemeModeLight)
		case theme.ThemeModeLight:
			st.ThemeMode = string(theme.ThemeModeDark)
		default:
			st.ThemeMode = string(theme.ThemeModeSystem)
		}
	})
}

// --- 窗口与线程派发管理 ---

func (a *App) postUI(fn func()) {
	if fn == nil {
		return
	}
	a.winMu.Lock()
	c := a.uiCtx
	a.winMu.Unlock()
	if c != nil {
		c.Post(fn)
		return
	}
	fn()
}

// Window 返回当前主窗口（无头测试时返回 nil）。
func (a *App) Window() *mygo.Window {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	return a.win
}

// ChallengeWindowTitle 返回跟随当前界面语言的人机验证窗口标题（供 ChallengeHost 使用）。
func (a *App) ChallengeWindowTitle() string {
	return "Missu — " + a.trPeek("challenge_title")
}

// IsDarkTheme 返回当前窗口是否处于深色模式（供 ChallengeHost 使用）。
func (a *App) IsDarkTheme() bool {
	a.winMu.Lock()
	c := a.uiCtx
	a.winMu.Unlock()
	if c != nil {
		return c.Theme().Dark
	}
	return theme.ParseThemeMode(a.settings.Peek().ThemeMode) == theme.ThemeModeDark
}

// AttachWindow 绑定主窗口生命周期与图标。
func (a *App) AttachWindow(win *mygo.Window) {
	a.winMu.Lock()
	a.win = win
	a.winMu.Unlock()
	if win == nil {
		return
	}
	if len(a.iconPNG) > 0 {
		_ = win.SetIcon(a.iconPNG)
	}
	win.OnLeaveFullScreen(func() {
		a.postUI(func() { a.videoFullscreen.Set(false) })
	})
}

func (a *App) setVideoFullscreen(on bool) {
	if a.videoFullscreen.Peek() != on {
		a.videoFullscreen.Set(on)
	}
	if w := a.Window(); w != nil && !w.IsDestroyed() && w.IsFullScreen() != on {
		w.SetFullScreen(on)
	}
}

// ShowAndFocus 恢复并聚焦主窗口。
func (a *App) ShowAndFocus() {
	w := a.Window()
	if w == nil || w.IsDestroyed() {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
}

// Shutdown 优雅落盘统计、释放位图加载器，并关闭核心引擎。
func (a *App) Shutdown() {
	a.quitting.Store(true)
	a.cancelSyncOp()
	a.FlushUsageNow()
	if a.mediaLoader != nil {
		a.mediaLoader.Close()
	}
	if a.eng != nil {
		_ = a.eng.Close()
	}
}

func (a *App) setSyncCancel(cancel context.CancelFunc) {
	a.syncCancelMu.Lock()
	prev := a.syncCancel
	a.syncCancel = cancel
	a.syncCancelMu.Unlock()
	if prev != nil {
		prev()
	}
}

func (a *App) cancelSyncOp() {
	a.setSyncCancel(nil)
}

// --- 辅助刷新方法 ---

func (a *App) refreshUsageSummaryAsync() {
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	today := time.Now().Local().Format("2006-01-02")
	go func() {
		if sum, err := a.eng.Store.GetSummary(today); err == nil {
			a.postUI(func() { a.usageSummary.Set(sum) })
		}
	}()
}

type litFavSummary struct {
	Title  string
	Author string
	Kind   contract.LiteratureKind
}

// ensureLitFavMetaLoaded 异步批量补齐已收藏诗文的标题/作者/体裁缓存，避免在 UI 渲染路径同步 N+1 查询 SQLite。
func (a *App) ensureLitFavMetaLoaded(ids []string) {
	if a.eng == nil || a.eng.Literature == nil || len(ids) == 0 {
		return
	}
	cached := a.litFavMeta.Peek()
	var missing []string
	a.litFavMetaMu.Lock()
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := cached[id]; ok {
			continue
		}
		if a.litFavMetaBusy[id] {
			continue
		}
		a.litFavMetaBusy[id] = true
		missing = append(missing, id)
	}
	a.litFavMetaMu.Unlock()
	if len(missing) == 0 {
		return
	}
	go func(batch []string) {
		resolved := make(map[string]litFavSummary, len(batch))
		for _, id := range batch {
			if w, err := a.eng.Literature.GetByID(context.Background(), id); err == nil && w != nil {
				resolved[id] = litFavSummary{
					Title:  w.Title,
					Author: w.Author,
					Kind:   w.Kind,
				}
			} else {
				resolved[id] = litFavSummary{Title: id, Kind: contract.LiteratureKindPoem}
			}
		}
		a.litFavMetaMu.Lock()
		for _, id := range batch {
			delete(a.litFavMetaBusy, id)
		}
		a.litFavMetaMu.Unlock()
		a.postUI(func() {
			cur := a.litFavMeta.Peek()
			next := make(map[string]litFavSummary, len(cur)+len(resolved))
			for k, v := range cur {
				next[k] = v
			}
			for k, v := range resolved {
				next[k] = v
			}
			a.litFavMeta.Set(next)
		})
	}(missing)
}

func (a *App) getNovelChapterDescending() bool {
	if a.eng == nil || a.eng.Store == nil {
		return false
	}
	if raw, ok, err := a.eng.Store.GetKV(store.NamespaceNovelSource, "chapter_descending"); err == nil && ok {
		return raw == "1" || strings.EqualFold(raw, "true")
	}
	return false
}

func (a *App) setNovelChapterDescending(desc bool) {
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	val := "0"
	if desc {
		val = "1"
	}
	_ = a.eng.Store.SetKV(store.NamespaceNovelSource, "chapter_descending", val)
}

func (a *App) bumpLibrary() {
	a.libVer.Set(a.libVer.Peek() + 1)
}

func (a *App) bumpPlaylists() {
	a.playlistsVer.Set(a.playlistsVer.Peek() + 1)
}

// clearRemoteSavedCache 清空已缓存的 MissAV 远端收藏（用于退出登录或账号切换）。
func (a *App) clearRemoteSavedCache() {
	a.remoteSavedVideos.Set([]contract.VideoSummary{})
	a.remoteSavedNextPage.Set(0)
	a.remoteSavedLoading.Set(false)
	a.remoteSavedLoaded.Set(false)
	a.remoteSavedErr.Set("")
	a.bumpPlaylists()
}

// ensureRemoteSavedLoaded 在用户已登录 MissAV 且尚未拉取时按需加载第 1 页远端收藏。
func (a *App) ensureRemoteSavedLoaded() {
	if a.eng == nil || a.eng.Missav == nil || a.missavUser.Peek() == nil {
		return
	}
	if a.remoteSavedLoaded.Peek() || a.remoteSavedLoading.Peek() {
		return
	}
	a.loadRemoteSavedPage(1, true)
}

// loadRemoteSavedPage 异步加载或分页追加 MissAV 远端收藏影片（会话过期时尝试记住的凭据自动重登）。
func (a *App) loadRemoteSavedPage(page int, reset bool) {
	if a.eng == nil || a.eng.Missav == nil || a.missavUser.Peek() == nil {
		return
	}
	if a.remoteSavedLoading.Peek() {
		return
	}
	a.remoteSavedLoading.Set(true)
	a.remoteSavedErr.Set("")
	if reset {
		a.remoteSavedNextPage.Set(0)
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		var res *contract.VideoList
		err := a.eng.Missav.WithAuthRetry(ctx, func() error {
			var callErr error
			res, callErr = a.eng.Missav.GetSaved(ctx, page)
			return callErr
		})
		// WARNING: 站点对游客/过期会话的 /saved 返回 200 + 空列表（既不 302 也不 401）；
		// 对齐 Android SavedViewModel：第 1 页返回空时先用记住的凭据确认一次会话再重取，避免把会话过期错报成「还没有收藏」。
		if err == nil && page == 1 && (res == nil || len(res.Videos) == 0) && a.eng.Missav.ReloginWithRemembered(ctx) {
			res, err = a.eng.Missav.GetSaved(ctx, page)
		}
		a.postUI(func() {
			a.remoteSavedLoading.Set(false)
			if err != nil {
				a.remoteSavedErr.Set(a.formatUserErrorPeek(err))
				return
			}
			a.remoteSavedLoaded.Set(true)
			incoming := []contract.VideoSummary{}
			if res != nil {
				incoming = append(incoming, res.Videos...)
			}
			if reset {
				a.remoteSavedVideos.Set(incoming)
			} else {
				prev := a.remoteSavedVideos.Peek()
				seen := make(map[string]struct{}, len(prev)+len(incoming))
				combined := make([]contract.VideoSummary, 0, len(prev)+len(incoming))
				for _, v := range prev {
					seen[v.ID] = struct{}{}
					combined = append(combined, v)
				}
				for _, v := range incoming {
					if _, dup := seen[v.ID]; dup {
						continue
					}
					seen[v.ID] = struct{}{}
					combined = append(combined, v)
				}
				a.remoteSavedVideos.Set(combined)
			}
			if res != nil && res.NextPage != nil {
				a.remoteSavedNextPage.Set(*res.NextPage)
			} else {
				a.remoteSavedNextPage.Set(0)
			}
			a.bumpLibrary()
		})
	}()
}

func (a *App) openConfirm(spec ConfirmSpec) {
	a.confirmSpec.Set(spec)
	a.confirmOpen.Set(true)
}

func (a *App) openQuickSearch() {
	a.quickSearchQuery.Set("")
	a.quickSearchOpen.Set(true)
}

// Engine 暴露底层引擎以便测试与自检访问。
func (a *App) Engine() *engine.Engine { return a.eng }

// NavigateForTest 允许测试切换或查询当前路由状态。
func (a *App) NavigateForTest(r Route) {
	if r.Kind == RouteHome || r.Kind == RouteExplore || r.Kind == RouteMine {
		a.switchTopTab(r.Kind)
		return
	}
	a.pushRoute(r)
}

// UpdateSettingsForTest 供无头 UI 测试模拟设置切换。
func (a *App) UpdateSettingsForTest(mutate func(*store.AppSettings)) {
	a.updateSettings(mutate)
}
