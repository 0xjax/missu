package uiapp

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RouteKind 标识桌面端所有一级与二级页面路由。
type RouteKind string

const (
	RouteHome              RouteKind = "home"
	RouteExplore           RouteKind = "explore"
	RouteMine              RouteKind = "account"
	RouteVideoBrowse       RouteKind = "video_browse"
	RouteVideoDetail       RouteKind = "video_detail"
	RouteVideoLibrary      RouteKind = "video_library"
	RoutePlaylistDetail    RouteKind = "playlist_detail"
	RouteNovelBrowse       RouteKind = "novel_browse"
	RouteNovelDetail       RouteKind = "novel_detail"
	RouteNovelReader       RouteKind = "novel_reader"
	RouteNovelLibrary      RouteKind = "novel_library"
	RouteComicBrowse       RouteKind = "comic_browse"
	RouteComicDetail       RouteKind = "comic_detail"
	RouteComicReader       RouteKind = "comic_reader"
	RouteComicLibrary      RouteKind = "comic_library"
	RouteLiterature        RouteKind = "literature"
	RouteLiteratureLibrary RouteKind = "literature_library"
	RouteLibrary           RouteKind = "library"
	RouteUsageStats        RouteKind = "usage_stats"
	RouteMissavAccount     RouteKind = "missav_account"
	RoutePressureExit      RouteKind = "pressure_exit"
)

// navMaxHistory 与 MyGo 桌面端 ui.Router 的 maxHistory（100）保持严格一致。
const (
	navMaxHistory             = 100
	railWidthExpanded float32 = 192
	railWidthCompact  float32 = 64
)

// Route 表示导航历史中的单个页面状态。
type Route struct {
	Kind       RouteKind
	Tab        RouteKind // 所属一级目的地（首页 / 探索 / 我的），随历史前进/后退精确同步左侧导航轨高亮
	Category   string    // 视频大类 movies_tv / anime / documentary_open / adult
	SourceID   string    // 源标识
	ItemID     string    // 作品/视频/片单 ID
	ChapterID  string    // 阅读器章节 ID
	Page       int       // 漫画初始页码（0-based）
	Paragraph  int       // 小说初始段落索引（0-based）
	Title      string    // 面包屑显示标题
	Query      string    // 可选初始搜索词
	Tag        string    // 可选非 MissAV 源标签检索词（绑定 SourceID）
	ListPath   string    // 可选 MissAV 列表路径（用于列表历史恢复或目录跳转）
	ListSort   string    // 可选 MissAV 列表排序口径
	ListFilter string    // 可选 MissAV 列表过滤口径
	SubTab     string    // 可选子页签（如 favorites / history / playlists）
}

func isTopTabKind(k RouteKind) bool {
	return k == RouteHome || k == RouteExplore || k == RouteMine
}

func effectiveTopTab(r Route) RouteKind {
	if isTopTabKind(r.Kind) {
		return r.Kind
	}
	if isTopTabKind(r.Tab) {
		return r.Tab
	}
	switch r.Kind {
	case RoutePressureExit:
		return RouteHome
	case RouteMine, RouteUsageStats, RouteLibrary, RouteMissavAccount:
		return RouteMine
	default:
		return RouteExplore
	}
}

func routeScopeHash(parts ...string) string {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

// encodeRouteLocation 将 Route 无损编码为 ui.Router 的 URL 位置字符串。
// Path 段决定 ui.Router 的 Keep-Alive 页面实例边界（仅含安全 ASCII 字符，规避路径斜杠/点号规范化歧义）；
// 完整业务字段全部安全保存在 Query 参数中。
func encodeRouteLocation(r Route) string {
	kind := r.Kind
	if kind == "" {
		kind = RouteHome
	}
	tab := effectiveTopTab(r)

	var pathStr string
	switch kind {
	case RouteHome:
		pathStr = "/home"
	case RouteExplore:
		pathStr = "/explore"
	case RouteMine:
		pathStr = "/account"
	case RouteLiterature:
		pathStr = "/literature"
	case RouteLiteratureLibrary:
		pathStr = "/literature_library"
	case RouteLibrary:
		sub := strings.TrimSpace(r.SubTab)
		if sub == "" {
			sub = "favorites"
		}
		pathStr = "/library/" + routeScopeHash(sub)
	case RouteVideoLibrary:
		sub := strings.TrimSpace(r.SubTab)
		if sub == "" {
			sub = "saved"
		}
		src := strings.TrimSpace(r.SourceID)
		pathStr = "/video_library/" + routeScopeHash(sub, src)
	case RouteComicLibrary:
		pathStr = "/comic_library"
	case RouteNovelLibrary:
		pathStr = "/novel_library"
	case RouteUsageStats:
		pathStr = "/usage_stats"
	case RouteMissavAccount:
		pathStr = "/missav_account"
	case RoutePressureExit:
		pathStr = "/pressure_exit"
	case RouteVideoBrowse:
		cat := strings.TrimSpace(r.Category)
		if cat == "" {
			cat = string(contract.VideoCategoryMoviesTV)
		}
		if strings.TrimSpace(r.SourceID) == "" &&
			strings.TrimSpace(r.Query) == "" &&
			strings.TrimSpace(r.Tag) == "" &&
			strings.TrimSpace(r.ListPath) == "" &&
			strings.TrimSpace(r.ListSort) == "" &&
			strings.TrimSpace(r.ListFilter) == "" {
			pathStr = "/video_browse/" + cat
		} else {
			pathStr = "/video_browse/" + cat + "/s/" + routeScopeHash(
				r.SourceID, r.Query, r.Tag, r.ListPath, r.ListSort, r.ListFilter,
			)
		}
	case RouteNovelBrowse:
		if strings.TrimSpace(r.Query) == "" {
			pathStr = "/novel_browse"
		} else {
			pathStr = "/novel_browse/q/" + routeScopeHash(r.Query)
		}
	case RouteComicBrowse:
		if strings.TrimSpace(r.Query) == "" {
			pathStr = "/comic_browse"
		} else {
			pathStr = "/comic_browse/q/" + routeScopeHash(r.Query)
		}
	case RouteVideoDetail:
		pathStr = "/video_detail/" + routeScopeHash(r.SourceID, r.ItemID)
	case RoutePlaylistDetail:
		pathStr = "/playlist_detail/" + routeScopeHash(r.ItemID)
	case RouteNovelDetail:
		pathStr = "/novel_detail/" + routeScopeHash(r.SourceID, r.ItemID)
	case RouteComicDetail:
		pathStr = "/comic_detail/" + routeScopeHash(r.SourceID, r.ItemID)
	case RouteNovelReader:
		pathStr = "/novel_reader/" + routeScopeHash(r.SourceID, r.ItemID, r.ChapterID)
	case RouteComicReader:
		pathStr = "/comic_reader/" + routeScopeHash(r.SourceID, r.ItemID, r.ChapterID)
	default:
		pathStr = "/home"
		kind = RouteHome
		tab = RouteHome
	}

	q := url.Values{}
	q.Set("k", string(kind))
	if tab != "" {
		q.Set("tab", string(tab))
	}
	if r.Category != "" {
		q.Set("cat", r.Category)
	}
	if r.SourceID != "" {
		q.Set("src", r.SourceID)
	}
	if r.ItemID != "" {
		q.Set("item", r.ItemID)
	}
	if r.ChapterID != "" {
		q.Set("ch", r.ChapterID)
	}
	if r.Page > 0 {
		q.Set("pg", strconv.Itoa(r.Page))
	}
	if r.Paragraph > 0 {
		q.Set("para", strconv.Itoa(r.Paragraph))
	}
	if r.Title != "" {
		q.Set("t", r.Title)
	}
	if r.Query != "" {
		q.Set("q", r.Query)
	}
	if r.Tag != "" {
		q.Set("tag", r.Tag)
	}
	if r.ListPath != "" {
		q.Set("lp", r.ListPath)
	}
	if r.ListSort != "" {
		q.Set("ls", r.ListSort)
	}
	if r.ListFilter != "" {
		q.Set("lf", r.ListFilter)
	}
	if r.SubTab != "" {
		q.Set("sub", r.SubTab)
	}
	return pathStr + "?" + q.Encode()
}

// decodeRouteLocation 将 ui.Router 的位置字符串还原为结构化 Route。
func decodeRouteLocation(loc string) Route {
	u, err := url.Parse(loc)
	if err != nil {
		return Route{Kind: RouteHome, Tab: RouteHome}
	}
	q := u.Query()
	kind := RouteKind(q.Get("k"))
	if kind == "" {
		switch {
		case strings.HasPrefix(u.Path, "/explore"):
			kind = RouteExplore
		case strings.HasPrefix(u.Path, "/account"):
			kind = RouteMine
		default:
			kind = RouteHome
		}
	}
	page, _ := strconv.Atoi(q.Get("pg"))
	para, _ := strconv.Atoi(q.Get("para"))
	r := Route{
		Kind:       kind,
		Tab:        RouteKind(q.Get("tab")),
		Category:   q.Get("cat"),
		SourceID:   q.Get("src"),
		ItemID:     q.Get("item"),
		ChapterID:  q.Get("ch"),
		Page:       max(0, page),
		Paragraph:  max(0, para),
		Title:      q.Get("t"),
		Query:      q.Get("q"),
		Tag:        q.Get("tag"),
		ListPath:   q.Get("lp"),
		ListSort:   q.Get("ls"),
		ListFilter: q.Get("lf"),
		SubTab:     q.Get("sub"),
	}
	r.Tab = effectiveTopTab(r)
	return r
}

// initRouterHooks 挂载 ui.Router 全局导航守卫：
// 1. 弹窗打开期间拦截鼠标侧键与 Alt+←/→ 历史跳页，避免底层页面被误切走；
// 2. 统一在离开旧页前落盘前台时长、退出全屏，并精确同步镜像历史游标、左侧导航轨高亮与使用分类。
func (a *App) initRouterHooks() {
	if a.router == nil {
		return
	}
	a.router.BeforeNavigate = func(ev ui.NavigationEvent) bool {
		if (ev.Kind == ui.NavigateBack || ev.Kind == ui.NavigateForward) && a.hasBlockingModalOpen() {
			a.navMu.Lock()
			a.pendingNavDelta = 0
			a.navMu.Unlock()
			return false
		}

		// 在切换前用旧路由结算前台使用时长
		a.FlushUsageNow()
		if a.videoFullscreen.Peek() {
			a.setVideoFullscreen(false)
		}

		nextRoute := decodeRouteLocation(ev.To)
		a.syncNavHistory(ev.Kind, nextRoute)
		a.activeTab.Set(effectiveTopTab(nextRoute))
		a.onRouteChanged(nextRoute)
		return true
	}
}

func (a *App) hasBlockingModalOpen() bool {
	return a.confirmOpen.Peek() ||
		a.shortcutsOpen.Peek() ||
		a.quickSearchOpen.Peek() ||
		a.packModalOpen.Peek() ||
		a.reminderOpen.Peek()
}

func (a *App) syncNavHistory(kind ui.NavigationKind, next Route) {
	a.navMu.Lock()
	defer a.navMu.Unlock()

	delta := a.pendingNavDelta
	a.pendingNavDelta = 0

	switch kind {
	case ui.NavigatePush:
		if a.navIdx < len(a.navHistory)-1 {
			a.navHistory = append([]Route(nil), a.navHistory[:a.navIdx+1]...)
		}
		a.navHistory = append(a.navHistory, next)
		if overflow := len(a.navHistory) - navMaxHistory; overflow > 0 {
			a.navHistory = append([]Route(nil), a.navHistory[overflow:]...)
		}
		a.navIdx = len(a.navHistory) - 1
	case ui.NavigateReplace:
		if len(a.navHistory) == 0 {
			a.navHistory = []Route{next}
			a.navIdx = 0
		} else {
			a.navHistory[a.navIdx] = next
		}
	case ui.NavigateBack:
		step := delta
		if step >= 0 {
			step = -1
		}
		target := max(0, min(a.navIdx+step, len(a.navHistory)-1))
		a.navIdx = target
		if target < len(a.navHistory) {
			a.navHistory[target] = next
		}
	case ui.NavigateForward:
		step := delta
		if step <= 0 {
			step = 1
		}
		target := max(0, min(a.navIdx+step, len(a.navHistory)-1))
		a.navIdx = target
		if target < len(a.navHistory) {
			a.navHistory[target] = next
		}
	}
}

// currentRoute 返回当前历史游标指向的路由（响应式读取，供绑定与视图使用）。
func (a *App) currentRoute() Route {
	if a.router == nil {
		return Route{Kind: RouteHome, Tab: RouteHome}
	}
	return decodeRouteLocation(a.router.Location())
}

// peekCurrentRoute 线程安全且非响应式地读取当前路由（供事件处理与后台任务使用）。
func (a *App) peekCurrentRoute() Route {
	a.navMu.RLock()
	defer a.navMu.RUnlock()
	if a.navIdx >= 0 && a.navIdx < len(a.navHistory) {
		return a.navHistory[a.navIdx]
	}
	return Route{Kind: RouteHome, Tab: RouteHome}
}

// canGoBack / canGoForward 响应式报告当前是否可后退或前进。
func (a *App) canGoBack() bool {
	return a.router != nil && a.router.CanGoBack()
}

func (a *App) canGoForward() bool {
	return a.router != nil && a.router.CanGoForward()
}

// isImmersiveRoute 报告当前是否应自动隐藏左侧导航轨（小说阅读器 / 漫画阅读器 / 全屏视频）。
func (a *App) isImmersiveRoute() bool {
	cur := a.currentRoute()
	if cur.Kind == RouteNovelReader || cur.Kind == RouteComicReader {
		return true
	}
	if cur.Kind == RouteVideoDetail && a.videoFullscreen.Get() {
		return true
	}
	return false
}

// isCompactRailRoute 报告当前路由是否自带双栏详情布局，应自动将导航轨收窄为 64px 图标模式。
func (a *App) isCompactRailRoute() bool {
	switch a.currentRoute().Kind {
	case RouteVideoDetail, RouteNovelDetail, RouteComicDetail:
		return true
	default:
		return false
	}
}

// effectiveRailExpanded 返回左侧导航轨当前的实际展开态（详情页自动收窄，返回常规页自动恢复用户偏好）。
func (a *App) effectiveRailExpanded() bool {
	return a.railExpanded.Get() && !a.isCompactRailRoute()
}

// switchTopTab 切换 3 个固定一级目的地（首页 / 探索 / 我的）。
// 对齐浏览器与 Obsidian 导航模型：作为新历史节点入栈而非销毁返回历史，支持后退/前进跨一级页签往返。
func (a *App) switchTopTab(kind RouteKind) {
	if !isTopTabKind(kind) {
		kind = RouteHome
	}
	if a.router == nil {
		return
	}
	a.router.Push(encodeRouteLocation(Route{Kind: kind, Tab: kind}))
}

// pushRoute 将新页面推入历史时间线（若游标不在末尾则自动截断未来历史，对齐浏览器/Obsidian 语义）。
func (a *App) pushRoute(r Route) {
	if a.router == nil {
		return
	}
	if !isTopTabKind(r.Tab) {
		if isTopTabKind(r.Kind) {
			r.Tab = r.Kind
		} else {
			r.Tab = a.activeTab.Peek()
		}
	}
	a.router.Push(encodeRouteLocation(r))
}

// goBack 后退一步历史页面（保留未来历史以供前进）。
func (a *App) goBack() {
	if a.router == nil || !a.canGoBackPeek() {
		return
	}
	a.goHistory(-1)
}

// goForward 前进一步历史页面。
func (a *App) goForward() {
	if a.router == nil || !a.canGoForwardPeek() {
		return
	}
	a.goHistory(1)
}

// goHistory 在历史时间线中前进或后退 delta 步（负数后退，正数前进）。
func (a *App) goHistory(delta int) {
	if a.router == nil || delta == 0 {
		return
	}
	a.navMu.Lock()
	a.pendingNavDelta = delta
	a.navMu.Unlock()
	a.router.Go(delta)
}

func (a *App) canGoBackPeek() bool {
	a.navMu.RLock()
	defer a.navMu.RUnlock()
	return a.navIdx > 0
}

func (a *App) canGoForwardPeek() bool {
	a.navMu.RLock()
	defer a.navMu.RUnlock()
	return a.navIdx >= 0 && a.navIdx < len(a.navHistory)-1
}

// historyEntriesInDirection 返回后退（dir < 0）或前进（dir > 0）方向最近最多 limit 条历史项，供右键菜单跳转。
func (a *App) historyEntriesInDirection(dir, limit int) []struct {
	Delta int
	Route Route
} {
	a.navMu.RLock()
	defer a.navMu.RUnlock()
	if dir == 0 || limit <= 0 || len(a.navHistory) == 0 {
		return nil
	}
	step := -1
	if dir > 0 {
		step = 1
	}
	out := make([]struct {
		Delta int
		Route Route
	}, 0, min(limit, len(a.navHistory)))
	for i, n := a.navIdx+step, 1; i >= 0 && i < len(a.navHistory) && n <= limit; i, n = i+step, n+1 {
		out = append(out, struct {
			Delta int
			Route Route
		}{
			Delta: n * step,
			Route: a.navHistory[i],
		})
	}
	return out
}

// popRoute 优先退出视频全屏，否则在历史栈中后退一步。
func (a *App) popRoute() {
	if a.videoFullscreen.Peek() {
		a.setVideoFullscreen(false)
		return
	}
	a.goBack()
}

func (a *App) setLastVideoSource(src string) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return
	}
	a.navMu.Lock()
	a.lastVideoSource = trimmed
	a.navMu.Unlock()
}

func (a *App) getLastVideoSource() string {
	a.navMu.RLock()
	defer a.navMu.RUnlock()
	return a.lastVideoSource
}

// onRouteChanged 处理路由切换后的会话统计状态更新（含成人连续使用提醒重置逻辑）。
func (a *App) onRouteChanged(r Route) {
	if (r.Kind == RouteVideoDetail || r.Kind == RouteVideoBrowse) && strings.TrimSpace(r.SourceID) != "" {
		a.setLastVideoSource(r.SourceID)
	}
	now := time.Now()
	a.usageMu.Lock()
	a.usageCategory = usageCategoryForRoute(r)
	a.usageLastTick = now

	adult := isAdultVideoRoute(r)
	if adult {
		// 离开成人流程超过 15 分钟自动重置连续计时。
		if !a.adultLeftAt.IsZero() && now.Sub(a.adultLeftAt) >= 15*time.Minute {
			a.adultActiveMs = 0
			a.adultNextPromptMs = 0
			a.adultDismissed = false
		}
		a.adultLeftAt = time.Time{}
	} else {
		if a.adultLeftAt.IsZero() && a.adultActiveMs > 0 {
			a.adultLeftAt = now
		}
	}
	a.usageMu.Unlock()
}

// usageCategoryForRoute 将路由精确映射到 5 个使用统计分类（与 DESIGN.md 对齐）。
func usageCategoryForRoute(r Route) contract.UsageCategory {
	switch r.Kind {
	case RouteLiterature, RouteLiteratureLibrary:
		return contract.UsageLiterature
	case RouteNovelBrowse, RouteNovelDetail, RouteNovelReader, RouteNovelLibrary:
		return contract.UsageNovels
	case RouteComicBrowse, RouteComicDetail, RouteComicReader, RouteComicLibrary:
		return contract.UsageComics
	case RouteVideoBrowse, RouteVideoDetail, RouteVideoLibrary, RoutePlaylistDetail, RouteMissavAccount:
		return contract.UsageVideos
	default:
		return contract.UsageOther
	}
}

// isAdultVideoRoute 仅统计成人影片流程（video-category/adult、MissAV、片单详情与 Hanime1）。
func isAdultVideoRoute(r Route) bool {
	if r.Kind == RouteMissavAccount || r.Kind == RoutePlaylistDetail {
		return true
	}
	if r.Kind == RouteVideoBrowse && r.Category == string(contract.VideoCategoryAdult) {
		return true
	}
	if r.Kind == RouteVideoDetail {
		src := contract.VideoSourceID(r.SourceID)
		return src == contract.VideoSourceMissAV || src == contract.VideoSourceHanime1
	}
	return false
}

// FlushUsageNow 将当前前台累积使用时长写入 engine.Store，并在达到可选提醒阈值时弹出温和提醒。
func (a *App) FlushUsageNow() {
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	now := time.Now()
	a.usageMu.Lock()
	if !a.usageActive || a.usageLastTick.IsZero() {
		a.usageLastTick = now
		a.usageMu.Unlock()
		return
	}
	delta := now.Sub(a.usageLastTick)
	a.usageLastTick = now
	cat := a.usageCategory
	route := a.peekCurrentRoute()

	var triggerReminder bool
	var adultMinutes int
	if delta > 0 && delta <= 5*time.Minute {
		// NOTE: 提醒弹窗展示期间暂停成人连续计时，避免弹窗停留消耗下一轮间隔。
		if isAdultVideoRoute(route) && !a.adultReminderOpen.Load() {
			a.adultActiveMs += delta.Milliseconds()
			cfg := a.settings.Peek()
			if cfg.ContinuousReminderEnabled && !a.adultDismissed {
				thresholdMs := int64(cfg.ContinuousReminderMinutes) * 60_000
				if a.adultNextPromptMs > 0 {
					thresholdMs = a.adultNextPromptMs
				}
				if thresholdMs > 0 && a.adultActiveMs >= thresholdMs {
					triggerReminder = true
					adultMinutes = int(a.adultActiveMs / 60_000)
					a.adultReminderOpen.Store(true)
				}
			}
		}
	}
	a.usageMu.Unlock()

	if delta >= time.Second && delta <= 5*time.Minute {
		today := now.Local().Format("2006-01-02")
		_ = a.eng.Store.RecordDuration(today, cat, delta.Milliseconds())
		a.refreshUsageSummaryAsync()
	}

	if triggerReminder {
		a.postUI(func() {
			a.reminderElapsedMin.Set(max(1, adultMinutes))
			a.reminderOpen.Set(true)
		})
	}
}

// checkAdultReminderThreshold 以 5 秒粒度检查是否触及成人连续使用提醒阈值；
// 未达阈值时不写库，触及阈值时再调用 FlushUsageNow 精确落盘并弹出提醒。
func (a *App) checkAdultReminderThreshold() {
	route := a.peekCurrentRoute()
	if !isAdultVideoRoute(route) || a.adultReminderOpen.Load() {
		return
	}
	cfg := a.settings.Peek()
	if !cfg.ContinuousReminderEnabled {
		return
	}
	now := time.Now()
	a.usageMu.Lock()
	if !a.usageActive || a.usageLastTick.IsZero() || a.adultDismissed {
		a.usageMu.Unlock()
		return
	}
	delta := now.Sub(a.usageLastTick)
	projectedMs := a.adultActiveMs
	if delta > 0 && delta <= 5*time.Minute {
		projectedMs += delta.Milliseconds()
	}
	thresholdMs := int64(cfg.ContinuousReminderMinutes) * 60_000
	if a.adultNextPromptMs > 0 {
		thresholdMs = a.adultNextPromptMs
	}
	reached := thresholdMs > 0 && projectedMs >= thresholdMs
	a.usageMu.Unlock()

	if reached {
		a.FlushUsageNow()
	}
}

// continueAdultReminder 在用户点击「稍后再提醒」或按 Esc 关闭提醒后，以当前时刻起算下一轮间隔。
func (a *App) continueAdultReminder() {
	cfg := a.settings.Peek()
	intervalMs := int64(cfg.ContinuousReminderMinutes) * 60_000
	if intervalMs <= 0 {
		intervalMs = 25 * 60_000
	}
	a.usageMu.Lock()
	a.adultNextPromptMs = a.adultActiveMs + intervalMs
	a.usageLastTick = time.Now()
	a.adultReminderOpen.Store(false)
	a.usageMu.Unlock()
	a.reminderOpen.Set(false)
}

// dismissAdultReminderSession 在当前会话不再弹出提醒，并恢复计时基线。
func (a *App) dismissAdultReminderSession() {
	a.usageMu.Lock()
	a.adultDismissed = true
	a.usageLastTick = time.Now()
	a.adultReminderOpen.Store(false)
	a.usageMu.Unlock()
	a.reminderOpen.Set(false)
}

// setWindowForegroundActive 由窗口激活态驱动前台统计暂停/恢复（失焦满 15 分钟返回时重置成人连续计时）。
func (a *App) setWindowForegroundActive(active bool) {
	if !active {
		a.FlushUsageNow()
	}
	now := time.Now()
	route := a.peekCurrentRoute()
	a.usageMu.Lock()
	a.usageActive = active
	a.usageLastTick = now
	if active {
		if !a.adultLeftAt.IsZero() && now.Sub(a.adultLeftAt) >= 15*time.Minute {
			a.adultActiveMs = 0
			a.adultNextPromptMs = 0
			a.adultDismissed = false
			a.adultLeftAt = time.Time{}
		} else if isAdultVideoRoute(route) {
			a.adultLeftAt = time.Time{}
		}
	} else {
		if a.adultActiveMs > 0 && a.adultLeftAt.IsZero() {
			a.adultLeftAt = now
		}
	}
	a.usageMu.Unlock()
}

// resetAdultReminderSession 重置成人连续使用计时（用于回到首页、修改提醒设置或用户重置）。
func (a *App) resetAdultReminderSession() {
	a.usageMu.Lock()
	a.adultActiveMs = 0
	a.adultNextPromptMs = 0
	a.adultLeftAt = time.Time{}
	a.adultDismissed = false
	a.adultReminderOpen.Store(false)
	a.usageMu.Unlock()
}

// routeHasInlineSearch 报告当前路由是否自带行内搜索框，用于避免顶栏重复显示搜索入口。
func (a *App) routeHasInlineSearch(r Route) bool {
	switch r.Kind {
	case RouteVideoBrowse, RouteNovelBrowse, RouteComicBrowse, RouteLiterature:
		return true
	default:
		return false
	}
}

// renderShell 渲染主窗口外框：自定义隐藏标题栏（含后退/前进历史控制）+ 左侧可折叠 NavigationRail + ui.Router 主内容区。
func (a *App) renderShell() {
	c := ui.Current()
	titleBarReader := c.TitleBar()

	ui.Column().Style(stRoot).Children(func() {
		// 1. 自定义标题栏（全屏视频时隐藏以让出完整画面）
		ui.Show(func() bool { return !a.videoFullscreen.Get() }, func() {
			ui.Row().DragWindow().Style(stTitleBar, s.Dynamic(func() s.Attr {
				tb := titleBarReader.Get()
				h := max(tb.Height, float32(44))
				leftPad := max(tb.Left, float32(14))
				rightPad := max(tb.Right+8, float32(144))
				return s.Of(s.Height(h), s.Padding(0, rightPad, 0, leftPad))
			})).Children(func() {
				// 浏览器 / Obsidian 风格常驻「后退 / 前进」历史控制（支持 Alt+←/→、鼠标侧键与右键多步历史菜单）
				ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
					renderHeaderIconBtn(
						icons.ArrowBack(),
						18,
						a.trBind("common_back"),
						func() string { return a.tr("common_back") + " (Alt+←)" },
						func() { a.goBack() },
					).Disabled(func() bool { return !a.canGoBack() }).ContextMenu(func(m *ui.Menu) {
						for _, item := range a.historyEntriesInDirection(-1, 15) {
							it := item
							m.Item(a.routeBreadcrumbPeek(it.Route)).OnClick(func() {
								a.goHistory(it.Delta)
							})
						}
					})

					renderHeaderIconBtn(
						icons.ArrowForward(),
						18,
						a.trBind("common_forward"),
						func() string { return a.tr("common_forward") + " (Alt+→)" },
						func() { a.goForward() },
					).Disabled(func() bool { return !a.canGoForward() }).ContextMenu(func(m *ui.Menu) {
						for _, item := range a.historyEntriesInDirection(1, 15) {
							it := item
							m.Item(a.routeBreadcrumbPeek(it.Route)).OnClick(func() {
								a.goHistory(it.Delta)
							})
						}
					})
				})

				// 上下文页面标题 / 面包屑（对齐 DESIGN.md，不重复拼接品牌前缀）
				ui.Text(func() string { return a.routeBreadcrumb(a.currentRoute()) }).Style(
					s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text),
					s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
				)

				ui.Spacer()

				// 快捷搜索图标按钮（已在浏览页/诗文页显示行内搜索框时隐藏，避免重复 Chrome）
				ui.Show(func() bool { return !a.routeHasInlineSearch(a.currentRoute()) }, func() {
					renderHeaderIconBtn(
						icons.Search(),
						18,
						a.trBind("search_open"),
						"Ctrl+K",
						func() { a.openQuickSearch() },
					)
				})

				// 快捷键帮助 (?)
				renderHeaderIconBtn(
					icons.Keyboard(),
					18,
					a.trBind("settings_keyboard_shortcuts"),
					"?",
					func() { a.shortcutsOpen.Set(true) },
				)

				// 快速明暗切换按钮
				renderHeaderIconBtn(
					func() *ui.SVG {
						if c.Theme().Dark {
							return icons.LightMode()
						}
						return icons.DarkMode()
					},
					18,
					a.trBind("settings_appearance"),
					a.trBind("settings_appearance"),
					func() { a.cycleThemeMode() },
				)
			})
		})

		// 2. 主体区域：左侧 M3E NavigationRail + 右侧主内容区（由 ui.Router 驱动前进后退与页面 Keep-Alive）
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// 沉浸式阅读器与全屏视频自动隐藏左侧导航轨
			ui.Show(func() bool { return !a.isImmersiveRoute() }, func() {
				a.renderNavigationRail()
			})

			// 主路由内容容器（自带 Keep-Alive，详情返回列表保留分页、搜索态与滚动位置不重拉）
			ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				a.router.View(func(ur *ui.Route) {
					route := decodeRouteLocation(ui.Untrack(ur.Location))
					ur.Title(func() string { return a.routeBreadcrumb(route) })
					a.renderRouteContent(ur, route)
				})
			})
		})
	})
}

// renderNavigationRail 渲染左侧可折叠 M3E NavigationRail（固定 3 个一级目的地：首页 / 探索 / 我的）。
func (a *App) renderNavigationRail() {
	type navDest struct {
		kind       RouteKind
		labelKey   string
		icon       func() *ui.SVG
		filledIcon func() *ui.SVG
	}
	dests := []navDest{
		{RouteHome, "nav_home", icons.Home, icons.HomeFilled},
		{RouteExplore, "nav_explore", icons.Explore, icons.ExploreFilled},
		{RouteMine, "nav_account", icons.Person, icons.PersonFilled},
	}

	ui.Column().Style(stRailBase, s.Dynamic(func() s.Attr {
		if a.effectiveRailExpanded() {
			return s.Width(railWidthExpanded)
		}
		return s.Width(railWidthCompact)
	})).Children(func() {
		for _, d := range dests {
			d := d
			isSelected := func() bool {
				return a.activeTab.Get() == d.kind
			}
			renderRailItem(
				a.effectiveRailExpanded,
				isSelected,
				func() *ui.SVG {
					if isSelected() {
						return d.filledIcon()
					}
					return d.icon()
				},
				a.trBind(d.labelKey),
				func() { a.switchTopTab(d.kind) },
			)
		}

		ui.Spacer()

		// 底部折叠/展开按钮（详情页处于自动收窄态时隐藏，避免无效点击）
		ui.Show(func() bool { return !a.isCompactRailRoute() }, func() {
			renderRailItem(
				a.effectiveRailExpanded,
				nil,
				func() *ui.SVG {
					if a.railExpanded.Get() {
						return icons.ArrowBack()
					}
					return icons.ChevronRight()
				},
				func() string {
					if a.railExpanded.Get() {
						return a.tr("nav_rail_collapse")
					}
					return a.tr("nav_rail_expand")
				},
				func() { a.railExpanded.Set(!a.railExpanded.Peek()) },
			)
		})
	})
}

// routeBreadcrumb 返回顶部标题栏面包屑标题（随界面语言响应）。
func (a *App) routeBreadcrumb(r Route) string {
	return a.routeBreadcrumbLang(a.currentLang(), r)
}

// routeBreadcrumbPeek 非响应式返回面包屑标题（供右键历史菜单等一次性构建使用）。
func (a *App) routeBreadcrumbPeek(r Route) string {
	return a.routeBreadcrumbLang(a.peekLang(), r)
}

func (a *App) routeBreadcrumbLang(lang string, r Route) string {
	switch r.Kind {
	case RouteHome:
		return a.trLang(lang, "nav_home")
	case RouteExplore:
		return a.trLang(lang, "nav_explore")
	case RouteMine:
		return a.trLang(lang, "nav_account")
	case RouteLiterature:
		return a.trLang(lang, "nav_literature")
	case RouteLiteratureLibrary:
		return a.trLang(lang, "literature_library_title")
	case RouteLibrary:
		return a.trLang(lang, "library_title")
	case RouteVideoLibrary:
		return a.trLang(lang, "video_library_title")
	case RouteComicLibrary:
		return a.trLang(lang, "comic_history_title")
	case RouteNovelLibrary:
		return a.trLang(lang, "novel_history_title")
	case RoutePlaylistDetail:
		if strings.TrimSpace(r.Title) != "" {
			return r.Title
		}
		return a.trLang(lang, "playlists_title")
	case RouteUsageStats:
		return a.trLang(lang, "usage_title")
	case RouteMissavAccount:
		return a.trLang(lang, "account_title")
	case RoutePressureExit:
		return a.trLang(lang, "support_page_title")
	case RouteVideoBrowse:
		if strings.TrimSpace(r.Title) != "" && strings.TrimSpace(r.ListPath) != "" {
			return r.Title
		}
		return a.videoCategoryTitleLang(lang, contract.VideoCategory(r.Category))
	case RouteVideoDetail:
		return a.videoDetailBreadcrumbLang(lang, r)
	case RouteNovelBrowse:
		return a.trLang(lang, "nav_novels")
	case RouteNovelDetail, RouteNovelReader:
		if title := truncateBreadcrumbTitle(r.Title, 36); title != "" {
			return title
		}
		return a.trLang(lang, "nav_novels")
	case RouteComicBrowse:
		return a.trLang(lang, "nav_comics")
	case RouteComicDetail, RouteComicReader:
		if title := truncateBreadcrumbTitle(r.Title, 36); title != "" {
			return title
		}
		return a.trLang(lang, "nav_comics")
	default:
		return "Missu"
	}
}

// videoDetailBreadcrumbLang 为影片详情生成克制的顶栏标识（源名 + 精简番号或源名），避免重复渲染冗长片名。
func (a *App) videoDetailBreadcrumbLang(lang string, r Route) string {
	srcID := contract.VideoSourceID(strings.TrimSpace(r.SourceID))
	srcName := ""
	if meta, ok := contract.VideoSourceByID(srcID); ok {
		srcName = meta.DisplayName
	}
	if srcID == contract.VideoSourceMissAV {
		if code := shortMissAVCode(r.ItemID); code != "" {
			if srcName == "" {
				srcName = "MissAV"
			}
			return srcName + " · " + code
		}
	}
	if srcName != "" {
		return srcName
	}
	return a.trLang(lang, "nav_videos")
}

func shortMissAVCode(rawID string) string {
	code := strings.TrimSpace(rawID)
	if code == "" {
		return ""
	}
	if idx := strings.LastIndex(code, "/"); idx >= 0 {
		code = strings.TrimSpace(code[idx+1:])
	}
	upper := strings.ToUpper(code)
	for _, suffix := range []string{"-CHINESE-SUBTITLE", "-UNCENSORED-LEAK", "-ENGLISH-SUBTITLE"} {
		if strings.HasSuffix(upper, suffix) {
			upper = strings.TrimSuffix(upper, suffix)
			break
		}
	}
	upper = strings.TrimSpace(upper)
	if upper == "" || len([]rune(upper)) > 24 {
		return ""
	}
	return upper
}

func truncateBreadcrumbTitle(raw string, maxRunes int) string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return ""
	}
	rs := []rune(t)
	if len(rs) <= maxRunes {
		return t
	}
	return strings.TrimSpace(string(rs[:maxRunes])) + "…"
}

// renderRouteContent 按当前路由分发至对应主页面组件，并针对重型媒体/阅读页关闭 Keep-Alive 以即时释放资源。
func (a *App) renderRouteContent(ur *ui.Route, r Route) {
	switch r.Kind {
	case RouteHome:
		a.renderHomeView()
	case RouteExplore:
		a.renderExploreView()
	case RouteMine:
		a.renderMineView()
	case RouteLiterature:
		a.renderLiteratureView()
	case RouteLiteratureLibrary:
		a.renderLiteratureLibraryView()
	case RouteVideoBrowse:
		a.renderVideoBrowseView(r)
	case RouteVideoDetail:
		// NOTE: 视频详情内嵌 WebView2 播放器，离开时立即销毁以防后台继续播放出声或占用显存。
		ur.KeepAlive(false)
		a.renderVideoDetailView(contract.VideoSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteVideoLibrary:
		a.renderVideoLibraryView(ur, r.SubTab, r.SourceID)
	case RoutePlaylistDetail:
		a.renderPlaylistDetailView(r.ItemID, r.Title)
	case RouteNovelBrowse:
		a.renderNovelBrowseView(r)
	case RouteNovelDetail:
		a.renderNovelDetailView(ur, contract.NovelSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteNovelReader:
		// NOTE: 阅读器离开时释放阅读状态与快捷键，再次进入时由本地历史无缝续读。
		ur.KeepAlive(false)
		a.renderNovelReaderView(r)
	case RouteNovelLibrary:
		a.renderNovelLibraryView()
	case RouteComicBrowse:
		a.renderComicBrowseView(r)
	case RouteComicDetail:
		a.renderComicDetailView(ur, contract.ComicSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteComicReader:
		// NOTE: 漫画阅读器离开时立即释放高清页图内存，再次进入时由 5 分钟详情缓存与本地进度续读。
		ur.KeepAlive(false)
		a.renderComicReaderView(r)
	case RouteComicLibrary:
		a.renderComicLibraryView()
	case RouteLibrary:
		a.renderLibraryView(r.SubTab)
	case RouteUsageStats:
		a.renderUsageStatsView(false)
	case RouteMissavAccount:
		a.renderMissavAccountView()
	case RoutePressureExit:
		a.renderPressureExitView(false)
	default:
		a.renderHomeView()
	}
}
