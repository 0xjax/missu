package uiapp

import (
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
	RouteHome               RouteKind = "home"
	RouteExplore            RouteKind = "explore"
	RouteMine               RouteKind = "account"
	RouteVideoBrowse        RouteKind = "video_browse"
	RouteVideoDetail        RouteKind = "video_detail"
	RouteVideoLibrary       RouteKind = "video_library"
	RoutePlaylistDetail     RouteKind = "playlist_detail"
	RouteNovelBrowse        RouteKind = "novel_browse"
	RouteNovelDetail        RouteKind = "novel_detail"
	RouteNovelReader        RouteKind = "novel_reader"
	RouteNovelLibrary       RouteKind = "novel_library"
	RouteComicBrowse        RouteKind = "comic_browse"
	RouteComicDetail        RouteKind = "comic_detail"
	RouteComicReader        RouteKind = "comic_reader"
	RouteComicLibrary       RouteKind = "comic_library"
	RouteLiterature         RouteKind = "literature"
	RouteLiteratureLibrary  RouteKind = "literature_library"
	RouteLibrary            RouteKind = "library"
	RouteUsageStats         RouteKind = "usage_stats"
	RouteMissavAccount      RouteKind = "missav_account"
	RoutePressureExit       RouteKind = "pressure_exit"
)

// Route 表示导航栈中的单个页面状态（可比较，便于 ui.DynamicOn 精确判重）。
type Route struct {
	Kind       RouteKind
	Category   string // 视频大类 movies_tv / anime / documentary_open / adult
	SourceID   string // 源标识
	ItemID     string // 作品/视频/片单 ID
	ChapterID  string // 阅读器章节 ID
	Page       int    // 漫画初始页码（0-based）
	Paragraph  int    // 小说初始段落索引（0-based）
	Title      string // 面包屑显示标题
	Query      string // 可选初始搜索词
	Tag        string // 可选非 MissAV 源标签检索词（绑定 SourceID）
	ListPath   string // 可选 MissAV 列表路径（用于列表历史恢复或目录跳转）
	ListSort   string // 可选 MissAV 列表排序口径
	ListFilter string // 可选 MissAV 列表过滤口径
	SubTab     string // 可选子页签（如 favorites / history / playlists）
}

// RouteKey 返回用于 DynamicOn 的稳定结构键，避免同页签内小状态变化重建整棵视图。
func (r Route) RouteKey() string {
	switch r.Kind {
	case RouteHome, RouteExplore, RouteMine, RouteLiterature, RouteLiteratureLibrary,
		RouteLibrary, RouteVideoLibrary, RouteComicLibrary, RouteNovelLibrary,
		RouteUsageStats, RouteMissavAccount, RoutePressureExit:
		return string(r.Kind)
	case RouteVideoBrowse:
		return string(r.Kind) + ":" + r.Category + ":" + r.SourceID + ":" + r.Query + ":" + r.Tag + ":" + r.ListPath + ":" + r.ListSort + ":" + r.ListFilter
	case RouteVideoDetail, RoutePlaylistDetail:
		return string(r.Kind) + ":" + r.SourceID + ":" + r.ItemID
	case RouteNovelBrowse, RouteComicBrowse:
		return string(r.Kind) + ":" + r.Query
	case RouteNovelDetail, RouteComicDetail:
		return string(r.Kind) + ":" + r.SourceID + ":" + r.ItemID
	case RouteNovelReader, RouteComicReader:
		return string(r.Kind) + ":" + r.SourceID + ":" + r.ItemID
	default:
		return string(r.Kind)
	}
}

func routesEqual(a, b []Route) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// currentRoute 返回当前栈顶路由（读取信号，须在响应式上下文中调用）。
func (a *App) currentRoute() Route {
	stack := a.routeStack.Get()
	if len(stack) == 0 {
		return Route{Kind: RouteHome}
	}
	return stack[len(stack)-1]
}

// peekCurrentRoute 非响应式读取当前栈顶路由（用于事件处理与后台任务）。
func (a *App) peekCurrentRoute() Route {
	stack := a.routeStack.Peek()
	if len(stack) == 0 {
		return Route{Kind: RouteHome}
	}
	return stack[len(stack)-1]
}

// isSecondaryRoute 报告当前是否位于二级/深层页面。
func (a *App) isSecondaryRoute() bool {
	return len(a.routeStack.Get()) > 1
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

// switchTopTab 切换 3 个固定一级目的地（首页 / 探索 / 我的），清空二级栈并刷新使用归属。
func (a *App) switchTopTab(kind RouteKind) {
	if kind != RouteHome && kind != RouteExplore && kind != RouteMine {
		kind = RouteHome
	}
	a.FlushUsageNow()
	a.videoFullscreen.Set(false)
	a.activeTab.Set(kind)
	a.routeStack.Set([]Route{{Kind: kind}})
	a.onRouteChanged(Route{Kind: kind})
}

// pushRoute 推入二级或深层页面，同时落盘上一页面前台时长。
func (a *App) pushRoute(r Route) {
	a.FlushUsageNow()
	prev := a.routeStack.Peek()
	next := make([]Route, len(prev)+1)
	copy(next, prev)
	next[len(prev)] = r
	a.routeStack.Set(next)
	a.onRouteChanged(r)
}

// popRoute 返回上一级页面；若已在顶层且不在首页，则回到首页。
func (a *App) popRoute() {
	if a.videoFullscreen.Peek() {
		a.setVideoFullscreen(false)
		return
	}
	a.FlushUsageNow()
	prev := a.routeStack.Peek()
	if len(prev) > 1 {
		next := make([]Route, len(prev)-1)
		copy(next, prev[:len(prev)-1])
		a.routeStack.Set(next)
		a.onRouteChanged(next[len(next)-1])
		return
	}
	if a.activeTab.Peek() != RouteHome {
		a.switchTopTab(RouteHome)
	}
}

// onRouteChanged 处理路由切换后的会话统计状态更新（含成人连续使用提醒重置逻辑）。
func (a *App) onRouteChanged(r Route) {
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

// renderShell 渲染主窗口外框：自定义隐藏标题栏 + 左侧可折叠 NavigationRail + 主内容区。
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
				// 二级页面返回按钮（无边框居中圆形图标按钮）
				ui.Show(func() bool { return a.isSecondaryRoute() }, func() {
					renderHeaderIconBtn(
						icons.ArrowBack(),
						18,
						a.trBind("common_back"),
						a.trBind("common_back"),
						func() { a.popRoute() },
					)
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

		// 2. 主体区域：左侧 M3E NavigationRail + 右侧主内容区
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// 沉浸式阅读器与全屏视频自动隐藏左侧导航轨
			ui.Show(func() bool { return !a.isImmersiveRoute() }, func() {
				a.renderNavigationRail()
			})

			// 主路由内容容器
			ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.DynamicOn(func() string { return a.currentRoute().RouteKey() }, func(_ string) {
					r := a.peekCurrentRoute()
					a.renderRouteContent(r)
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
		if a.railExpanded.Get() {
			return s.Width(200)
		}
		return s.Width(68)
	})).Children(func() {
		for _, d := range dests {
			d := d
			isSelected := func() bool {
				return a.activeTab.Get() == d.kind
			}
			renderRailItem(
				a.railExpanded.Get,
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

		// 底部折叠/展开按钮（无边框 M3E 胶囊）
		renderRailItem(
			a.railExpanded.Get,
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
}

// routeBreadcrumb 返回顶部标题栏面包屑标题（随界面语言响应）。
func (a *App) routeBreadcrumb(r Route) string {
	switch r.Kind {
	case RouteHome:
		return a.tr("nav_home")
	case RouteExplore:
		return a.tr("nav_explore")
	case RouteMine:
		return a.tr("nav_account")
	case RouteLiterature:
		return a.tr("nav_literature")
	case RouteLiteratureLibrary:
		return a.tr("literature_library_title")
	case RouteLibrary:
		return a.tr("library_title")
	case RouteVideoLibrary:
		return a.tr("video_library_title")
	case RouteComicLibrary:
		return a.tr("comic_history_title")
	case RouteNovelLibrary:
		return a.tr("novel_history_title")
	case RoutePlaylistDetail:
		if strings.TrimSpace(r.Title) != "" {
			return r.Title
		}
		return a.tr("playlists_title")
	case RouteUsageStats:
		return a.tr("usage_title")
	case RouteMissavAccount:
		return a.tr("account_title")
	case RoutePressureExit:
		return a.tr("support_page_title")
	case RouteVideoBrowse:
		return a.videoCategoryTitle(contract.VideoCategory(r.Category))
	case RouteVideoDetail:
		if strings.TrimSpace(r.Title) != "" {
			return r.Title
		}
		return a.tr("nav_videos")
	case RouteNovelBrowse:
		return a.tr("nav_novels")
	case RouteNovelDetail, RouteNovelReader:
		if strings.TrimSpace(r.Title) != "" {
			return r.Title
		}
		return a.tr("nav_novels")
	case RouteComicBrowse:
		return a.tr("nav_comics")
	case RouteComicDetail, RouteComicReader:
		if strings.TrimSpace(r.Title) != "" {
			return r.Title
		}
		return a.tr("nav_comics")
	default:
		return "Missu"
	}
}

// renderRouteContent 按当前路由分发至对应主页面组件。
func (a *App) renderRouteContent(r Route) {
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
		a.renderVideoBrowseView(contract.VideoCategory(r.Category))
	case RouteVideoDetail:
		a.renderVideoDetailView(contract.VideoSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteVideoLibrary:
		a.renderVideoLibraryView(r.SubTab)
	case RoutePlaylistDetail:
		a.renderPlaylistDetailView(r.ItemID, r.Title)
	case RouteNovelBrowse:
		a.renderNovelBrowseView()
	case RouteNovelDetail:
		a.renderNovelDetailView(contract.NovelSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteNovelReader:
		a.renderNovelReaderView(contract.NovelSourceID(r.SourceID), r.ItemID, r.ChapterID, r.Title)
	case RouteNovelLibrary:
		a.renderNovelLibraryView()
	case RouteComicBrowse:
		a.renderComicBrowseView()
	case RouteComicDetail:
		a.renderComicDetailView(contract.ComicSourceID(r.SourceID), r.ItemID, r.Title)
	case RouteComicReader:
		a.renderComicReaderView(contract.ComicSourceID(r.SourceID), r.ItemID, r.ChapterID, r.Title)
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
