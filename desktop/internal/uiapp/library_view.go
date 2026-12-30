package uiapp

import (
	"fmt"
	"sort"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type libraryRowItem struct {
	Key         string
	Domain      string // "novels" | "comics" | "literature" | "videos"
	SourceID    string
	SourceLabel string
	ItemID      string
	ChapterID   string
	Page        int
	Paragraph   int
	Title       string
	Subtitle    string
	CoverURL    string
	Referer     string
	UpdatedAt   int64
	IsFavorite  bool
}

type sourceFilterOption struct {
	ID    string
	Label string
}

// renderLibraryView 作为独立二级页渲染统一内容库（收藏 / 历史可自由切换）。
func (a *App) renderLibraryView(initialTab string) {
	a.renderLibraryContent("", initialTab)
}

// renderLibraryContent 渲染对齐 UnifiedLibraryScreen 的统一内容库：
// - embeddedTab 非空时用于「我的」右侧面板（由左侧 Bento 切换收藏/历史，保持与设置页一致的页头纵坐标）；
// - embeddedTab 为空时作为独立页展示可自由切换的「收藏 / 历史」页签。
func (a *App) renderLibraryContent(embeddedTab string, initialTab string) {
	initTabVal := "favorites"
	if embeddedTab == "history" || embeddedTab == "favorites" {
		initTabVal = embeddedTab
	} else if initialTab == "history" {
		initTabVal = "history"
	}

	localTab := ui.NewSignal(initTabVal)
	sourceFilter := ui.NewSignal("")

	effectiveTab := func() string {
		if embeddedTab != "" {
			return embeddedTab
		}
		return localTab.Get()
	}

	filters := []struct {
		id       string
		labelKey string
	}{
		{"all", "list_filter_all"},
		{"novels", "nav_novels"},
		{"comics", "nav_comics"},
		{"literature", "nav_literature"},
		{"videos", "nav_videos"},
	}

	// 按需懒拉 MissAV 远端收藏（仅在收藏页签查看全部/影片且已登录时触发，绝不阻塞首页/我的）。
	ui.Effect(func() {
		tab := effectiveTab()
		dom := a.libFilter.Get()
		user := a.missavUser.Get()
		if tab == "favorites" && (dom == "all" || dom == "videos") && user != nil {
			a.postUI(func() { a.ensureRemoteSavedLoaded() })
		}
	})

	// 读取当前页签与大类下的全部条目（按 updatedAt 倒序，含按需合并的 MissAV 远端收藏）。
	domainItemsMemo := ui.NewMemoFunc(func() []libraryRowItem {
		_ = a.libVer.Get()
		_ = a.litFavMeta.Get()
		tab := effectiveTab()
		dom := a.libFilter.Get()
		var remoteSaved []contract.VideoSummary
		if tab == "favorites" && (dom == "all" || dom == "videos") {
			remoteSaved = a.remoteSavedVideos.Get()
		}
		return a.loadLibraryItems(tab, dom, remoteSaved)
	}, func(_, _ []libraryRowItem) bool { return false })

	// 单域多源时派生按源站二级筛选选项（与 Android UnifiedLibraryScreen 一致）。
	availableSourcesMemo := ui.NewMemoFunc(func() []sourceFilterOption {
		dom := a.libFilter.Get()
		if dom == "all" {
			return nil
		}
		list := domainItemsMemo.Get()
		seen := make(map[string]struct{}, 8)
		out := make([]sourceFilterOption, 0, 8)
		for _, it := range list {
			if it.SourceID == "" || it.SourceLabel == "" {
				continue
			}
			if _, ok := seen[it.SourceID]; ok {
				continue
			}
			seen[it.SourceID] = struct{}{}
			out = append(out, sourceFilterOption{ID: it.SourceID, Label: it.SourceLabel})
		}
		// 影片收藏已登录 MissAV 时始终常驻 MissAV 来源分组，避免远端回包为空或失败时分组消失并触发垂直 CLS。
		if dom == "videos" && effectiveTab() == "favorites" && a.missavUser.Get() != nil {
			mid := string(contract.VideoSourceMissAV)
			if _, ok := seen[mid]; !ok {
				out = append(out, sourceFilterOption{ID: mid, Label: domainBadgeText("videos", mid)})
			}
		}
		return out
	}, func(x, y []sourceFilterOption) bool {
		if len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	})

	activeSourceID := ui.NewMemo(func() string {
		sel := sourceFilter.Get()
		if sel == "" {
			return ""
		}
		for _, opt := range availableSourcesMemo.Get() {
			if opt.ID == sel {
				return sel
			}
		}
		return ""
	})

	visibleItemsMemo := ui.NewMemoFunc(func() []libraryRowItem {
		list := domainItemsMemo.Get()
		src := activeSourceID.Get()
		if src == "" {
			return list
		}
		filtered := make([]libraryRowItem, 0, len(list))
		for _, it := range list {
			if it.SourceID == src {
				filtered = append(filtered, it)
			}
		}
		return filtered
	}, func(_, _ []libraryRowItem) bool { return false })

	canLoadMoreRemoteSaved := func() bool {
		if effectiveTab() != "favorites" {
			return false
		}
		dom := a.libFilter.Get()
		if dom != "all" && dom != "videos" {
			return false
		}
		src := activeSourceID.Get()
		if src != "" && src != string(contract.VideoSourceMissAV) {
			return false
		}
		return a.remoteSavedNextPage.Get() > 0 && a.remoteSavedErr.Get() == ""
	}
	isVideoGridMemo := ui.NewMemo(func() bool {
		if a.libFilter.Get() == "videos" {
			return true
		}
		items := visibleItemsMemo.Get()
		if len(items) == 0 {
			return false
		}
		for _, it := range items {
			if it.Domain != "videos" {
				return false
			}
		}
		return true
	})

	padX := float32(24)
	if embeddedTab != "" {
		padX = 32
	}
	libMetricsMemo := ui.NewMemo(func() gridMetrics {
		avail := a.contentWidth(padX)
		if embeddedTab != "" {
			// 嵌入「我的」双栏右侧时扣除左侧主栏宽（320px）
			avail = max(320, avail-320)
		}
		if isVideoGridMemo.Get() {
			return calcVideoGridMetrics(avail, false, false, false)
		}
		return calcPosterGridMetrics(avail, 3)
	})

	libPager := newScrollAutoPager(autoPagerOptions{
		RowHeight:   func() float32 { return libMetricsMemo.Get().CellH },
		CanLoadMore: canLoadMoreRemoteSaved,
		IsLoading:   a.remoteSavedLoading.Get,
		ItemCount:   func() int { return len(visibleItemsMemo.Get()) },
		OnLoadMore: func() {
			if np := a.remoteSavedNextPage.Peek(); np > 0 && !a.remoteSavedLoading.Peek() {
				a.loadRemoteSavedPage(np, false)
			}
		},
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18, padX), s.Gap(12)).Children(func() {
		// 顶部栏：独立路由去重窗口标题栏（直接放页签）；嵌入「我的」右侧保留小标题
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if embeddedTab != "" {
					ui.Text(func() string {
						if effectiveTab() == "history" {
							return a.tr("history_title")
						}
						return a.tr("saved_title")
					}).Style(stPageTitle)
				} else {
					renderSegmentTab(
						a.trBind("comic_favorites_tab"),
						func() bool { return localTab.Get() == "favorites" },
						func() {
							localTab.Set("favorites")
							sourceFilter.Set("")
							a.libTab.Set("favorites")
							a.bumpLibrary()
						},
					)
					renderSegmentTab(
						a.trBind("comic_reading_history_tab"),
						func() bool { return localTab.Get() == "history" },
						func() {
							localTab.Set("history")
							sourceFilter.Set("")
							a.libTab.Set("history")
							a.bumpLibrary()
						},
					)
				}
			})

			ui.Show(func() bool { return effectiveTab() == "history" && len(visibleItemsMemo.Get()) > 0 }, func() {
				renderTonalBtn(
					a.trBind("common_clear"),
					icons.Delete(),
					func() {
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("common_clear"),
							Description:  a.trPeek("history_empty_subtitle"),
							ConfirmLabel: a.trPeek("common_clear"),
							IsDanger:     true,
							OnConfirm: func() {
								a.clearCurrentDomainHistory()
							},
						})
					},
				)
			})
		})

		// 一级领域筛选条（单行横向可滚，杜绝折行）
		ui.Row().Style(stHorizontalStrip).Children(func() {
			for _, f := range filters {
				f := f
				renderSegmentTab(
					a.trBind(f.labelKey),
					func() bool { return a.libFilter.Get() == f.id },
					func() {
						a.libFilter.Set(f.id)
						sourceFilter.Set("")
					},
				)
			}
		})

		// 二级按源站筛选条（单行横向可滚，非空即常驻避免 1↔2 源切换 CLS）
		ui.Show(func() bool { return len(availableSourcesMemo.Get()) > 0 }, func() {
			ui.Row().Style(stHorizontalSubStrip).Children(func() {
				renderSegmentTab(
					a.trBind("list_filter_all"),
					func() bool { return activeSourceID.Get() == "" },
					func() { sourceFilter.Set("") },
					s.Height(28), s.Padding(0, 11),
				)
				ui.For(availableSourcesMemo, func(opt sourceFilterOption) string { return opt.ID }, func(opt sourceFilterOption) {
					renderSegmentTab(
						opt.Label,
						func() bool { return activeSourceID.Get() == opt.ID },
						func() { sourceFilter.Set(opt.ID) },
						s.Height(28), s.Padding(0, 11),
					)
				})
			})
		})

		// 封面网格内容区（纯影片态切为 16:9 横屏网格，混排/阅读态采用自适应海报网格且影片保持 16:9 不裁剪）
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			isVideoFavEmpty := func() bool {
				dom := a.libFilter.Get()
				src := activeSourceID.Get()
				return len(visibleItemsMemo.Get()) == 0 && effectiveTab() == "favorites" && (dom == "all" || dom == "videos") && (src == "" || src == string(contract.VideoSourceMissAV))
			}

			ui.Show(func() bool { return isVideoFavEmpty() && a.remoteSavedLoading.Get() }, func() {
				renderLoadingState(a.loadingTextBind())
			}, func() {
				ui.Show(func() bool { return isVideoFavEmpty() && a.remoteSavedErr.Get() != "" }, func() {
					renderErrorState(a.remoteSavedErr.Get, a.trBind("common_retry"), func() {
						a.loadRemoteSavedPage(1, true)
					})
				}, func() {
					ui.Show(func() bool { return len(visibleItemsMemo.Get()) == 0 }, func() {
						renderEmptyState(
							icons.LibraryBooks(),
							a.trBind("library_empty"),
							func() string {
								if effectiveTab() == "history" {
									return a.tr("history_empty_subtitle")
								}
								return a.tr("saved_empty_subtitle")
							},
							nil, nil,
						)
					}, func() {
						ui.DynamicOn(libMetricsMemo.Get, func(m gridMetrics) {
							videoGrid := isVideoGridMemo.Peek()
							ui.GridView(visibleItemsMemo, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
								a.renderUnifiedLibraryCardWithHeight(it, videoGrid, m.CoverH, func() bool { return a.libFilter.Get() == "all" })
							}).CellSize(m.MinW, m.CellH).TrackScroll(libPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
						})
					})
				})
			})

			// MissAV 远端收藏 0-CLS 悬浮加载状态胶囊
			a.renderAutoPageFooter(
				a.remoteSavedLoading.Get,
				func() bool { return len(visibleItemsMemo.Get()) > 0 },
				a.remoteSavedErr.Get,
				func() bool {
					if effectiveTab() != "favorites" {
						return false
					}
					dom := a.libFilter.Get()
					src := activeSourceID.Get()
					return (dom == "all" || dom == "videos") && (src == "" || src == string(contract.VideoSourceMissAV))
				},
				func() {
					libPager.ResetAttempt()
					if np := a.remoteSavedNextPage.Peek(); np > 0 && !a.remoteSavedLoading.Peek() {
						a.loadRemoteSavedPage(np, false)
					} else if !a.remoteSavedLoading.Peek() {
						a.loadRemoteSavedPage(1, true)
					}
				},
			)
		})
	})
}

// renderUnifiedLibraryCard 渲染统一内容库封面卡片（默认封面高度回退）。
func (a *App) renderUnifiedLibraryCard(it libraryRowItem, videoGrid bool, showMediaBadge func() bool) {
	coverH := float32(192)
	if it.Domain == "videos" && videoGrid {
		coverH = 128
	}
	a.renderUnifiedLibraryCardWithHeight(it, videoGrid, coverH, showMediaBadge)
}

// renderUnifiedLibraryCardWithHeight 渲染统一内容库封面卡片：影片始终保持 16:9 横屏比例，阅读类保持自适应竖版比例（无封面文本作品用排版书脊封）。
func (a *App) renderUnifiedLibraryCardWithHeight(it libraryRowItem, videoGrid bool, gridCoverH float32, showMediaBadge func() bool) {
	isVideo := it.Domain == "videos"
	coverH := gridCoverH
	decodeW := 360
	if isVideo {
		decodeW = 384
		if !videoGrid {
			// 全部混排网格中影片保持 16:9 横屏封面，避免竖版裁剪
			coverH = max(92, gridCoverH*0.52)
		}
	}

	ui.Column().Style(
		stMediaCard,
		s.Width(s.Fill), s.Height(s.Fill),
	).OnClick(func() {
		a.openLibraryItem(it)
	}).Children(func() {
		proxyURL := ""
		if it.CoverURL != "" && a.eng != nil {
			proxyURL = a.eng.ImageProxyURL(it.CoverURL, it.Referer, it.SourceID)
		}

		// 封面区（混排态左上角叠放介质微标，对齐 UnifiedLibraryScreen.kt）
		if proxyURL != "" {
			a.renderCoverWithOverlays(proxyURL, decodeW, 0, coverH, domainIcon(it.Domain), coverOverlaySpec{
				TopLeftBadge: func() string { return a.domainShortLabel(it.Domain) },
				TopLeftShow:  showMediaBadge,
			})
		} else {
			// 诗文等无封面作品：排版书脊封面（对齐 UnifiedLibraryScreen.kt）
			ui.Box().Style(
				s.Width(s.Fill), s.Height(coverH), s.Radius(10),
				s.Background(s.Palette.Selection), s.Overflow(s.Clip), s.Shrink(0),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(s.Fill), s.Background(s.Palette.Accent), s.Shrink(0))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(12, 10), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Icon(domainIcon(it.Domain)).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
						ui.Text(it.Title).Style(
							s.Width(s.Fill), s.MinWidth(0),
							s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(s.Palette.Text), s.LineHeight(1.35), s.MaxLines(3),
						)
					})
				})
				if showMediaBadge != nil {
					ui.Show(showMediaBadge, func() {
						ui.Text(func() string { return a.domainShortLabel(it.Domain) }).Style(
							s.Position(s.Absolute), s.Top(6), s.Left(6),
							s.Padding(2, 6), s.Radius(6),
							s.Background(s.RGBA(0, 0, 0, 0.62)),
							s.TextColor(s.Hex("#FFFFFF")),
							s.FontSize(10.5), s.FontWeight(s.Medium),
							s.SingleLine(true),
						)
					})
				}
			})
		}

		// 标题（原生两行省略截断，避免溢出遮挡副标题）
		ui.Text(it.Title).Tooltip(it.Title).Style(
			s.Width(s.Fill), s.MinWidth(0),
			s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
			s.LineHeight(1.35), s.MaxLines(2),
		)

		// 副标题（源站 / 进度 / 作者）
		sub := it.Subtitle
		if sub == "" {
			sub = it.SourceLabel
		}
		if sub != "" {
			ui.Text(sub).Tooltip(sub).Style(stMuted, s.Width(s.Fill), s.FontSize(11.5), s.SingleLine(true))
		}
	})
}

func (a *App) domainShortLabel(domain string) string {
	switch domain {
	case "novels":
		return a.tr("nav_novels")
	case "comics":
		return a.tr("nav_comics")
	case "literature":
		return a.tr("nav_literature")
	default:
		return a.tr("nav_videos")
	}
}

func domainIcon(domain string) *ui.SVG {
	switch domain {
	case "novels":
		return icons.MenuBook()
	case "comics":
		return icons.AutoStories()
	case "literature":
		return icons.Book()
	default:
		return icons.Movie()
	}
}

func domainBadgeText(domain, sourceID string) string {
	if sourceID != "" {
		if m, ok := contract.NovelSourceByID(contract.NovelSourceID(sourceID)); ok {
			return m.DisplayName
		}
		if m, ok := contract.ComicSourceByID(contract.ComicSourceID(sourceID)); ok {
			return m.DisplayName
		}
		if m, ok := contract.VideoSourceByID(contract.VideoSourceID(sourceID)); ok {
			return m.DisplayName
		}
	}
	return domain
}

// libraryCounts 返回当前本地收藏总数与历史总数（供「我的」Bento 卡片展示实时数量）。
func (a *App) libraryCounts() (favCount int, histCount int) {
	if a.eng == nil || a.eng.Store == nil {
		return 0, 0
	}
	if list, err := a.eng.Store.ListNovelFavorites(); err == nil {
		favCount += len(list)
	}
	if list, err := a.eng.Store.ListComicFavorites(); err == nil {
		favCount += len(list)
	}
	if ids, err := a.eng.Store.ListLiteratureFavorites(); err == nil {
		favCount += len(ids)
	}
	if list, err := a.eng.Store.ListVideoFavorites(); err == nil {
		favCount += len(list)
	}
	favCount += len(a.remoteSavedVideos.Get())

	if list, err := a.eng.Store.ListNovelHistory(); err == nil {
		histCount += len(list)
	}
	if list, err := a.eng.Store.ListComicHistory(); err == nil {
		histCount += len(list)
	}
	if list, err := a.eng.Store.ListLiteratureHistory(); err == nil {
		histCount += len(list)
	}
	if list, err := a.eng.Store.ListVideoHistory(200); err == nil {
		histCount += len(list)
	}
	return favCount, histCount
}

func (a *App) loadLibraryItems(tab, filter string, remoteSaved []contract.VideoSummary) []libraryRowItem {
	if a.eng == nil || a.eng.Store == nil {
		return nil
	}
	want := func(d string) bool { return filter == "all" || filter == d }
	var out []libraryRowItem

	if tab == "history" {
		if want("novels") {
			if list, err := a.eng.Store.ListNovelHistory(); err == nil {
				for _, e := range list {
					srcLabel := domainBadgeText("novels", e.Source)
					sub := srcLabel
					if strings.TrimSpace(e.ChapterTitle) != "" {
						sub = srcLabel + " · " + e.ChapterTitle
					}
					out = append(out, libraryRowItem{
						Key:         "nh:" + e.Source + ":" + e.NovelID,
						Domain:      "novels",
						SourceID:    e.Source,
						SourceLabel: srcLabel,
						ItemID:      e.NovelID,
						ChapterID:   e.ChapterID,
						Paragraph:   e.Paragraph,
						Title:       e.Title,
						Subtitle:    sub,
						CoverURL:    e.CoverURL,
						Referer:     e.CoverReferer,
						UpdatedAt:   e.UpdatedAt,
					})
				}
			}
		}
		if want("comics") {
			if list, err := a.eng.Store.ListComicHistory(); err == nil {
				for _, e := range list {
					srcLabel := domainBadgeText("comics", e.Source)
					sub := srcLabel
					if strings.TrimSpace(e.ChapterTitle) != "" {
						sub = fmt.Sprintf("%s · %s · P%d", srcLabel, e.ChapterTitle, e.Page+1)
					}
					out = append(out, libraryRowItem{
						Key:         "ch:" + e.Source + ":" + e.MangaID,
						Domain:      "comics",
						SourceID:    e.Source,
						SourceLabel: srcLabel,
						ItemID:      e.MangaID,
						ChapterID:   e.ChapterID,
						Page:        e.Page,
						Title:       e.Title,
						Subtitle:    sub,
						CoverURL:    e.CoverURL,
						Referer:     e.CoverReferer,
						UpdatedAt:   e.UpdatedAt,
					})
				}
			}
		}
		if want("literature") {
			if list, err := a.eng.Store.ListLiteratureHistory(); err == nil {
				for _, e := range list {
					out = append(out, libraryRowItem{
						Key:       "lh:" + e.ID,
						Domain:    "literature",
						ItemID:    e.ID,
						Title:     e.Title,
						Subtitle:  e.Author,
						UpdatedAt: e.UpdatedAt,
					})
				}
			}
		}
		if want("videos") {
			if list, err := a.eng.Store.ListVideoHistory(200); err == nil {
				for _, e := range list {
					srcLabel := domainBadgeText("videos", e.SourceID)
					sub := e.Duration
					if e.PositionMs > 0 {
						if e.Duration != "" {
							sub = formatPlaybackClock(e.PositionMs) + " / " + e.Duration
						} else {
							sub = formatPlaybackClock(e.PositionMs)
						}
					}
					if srcLabel != "" && sub != "" {
						sub = srcLabel + " · " + sub
					} else if sub == "" {
						sub = srcLabel
					}
					referer := ""
					if meta, ok := contract.VideoSourceByID(contract.VideoSourceID(e.SourceID)); ok {
						referer = meta.BaseURL
					}
					out = append(out, libraryRowItem{
						Key:         "vh:" + e.SourceID + ":" + e.ID,
						Domain:      "videos",
						SourceID:    e.SourceID,
						SourceLabel: srcLabel,
						ItemID:      e.ID,
						Title:       e.Title,
						Subtitle:    sub,
						CoverURL:    e.ThumbnailURL,
						Referer:     referer,
						UpdatedAt:   e.UpdatedAt,
					})
				}
			}
		}
	} else {
		if want("novels") {
			if list, err := a.eng.Store.ListNovelFavorites(); err == nil {
				for _, e := range list {
					srcLabel := domainBadgeText("novels", e.Source)
					out = append(out, libraryRowItem{
						Key:         "nf:" + e.Source + ":" + e.NovelID,
						Domain:      "novels",
						SourceID:    e.Source,
						SourceLabel: srcLabel,
						ItemID:      e.NovelID,
						Title:       e.Title,
						Subtitle:    srcLabel,
						CoverURL:    e.CoverURL,
						Referer:     e.CoverReferer,
						UpdatedAt:   e.UpdatedAt,
						IsFavorite:  true,
					})
				}
			}
		}
		if want("comics") {
			if list, err := a.eng.Store.ListComicFavorites(); err == nil {
				for _, e := range list {
					srcLabel := domainBadgeText("comics", e.Source)
					out = append(out, libraryRowItem{
						Key:         "cf:" + e.Source + ":" + e.MangaID,
						Domain:      "comics",
						SourceID:    e.Source,
						SourceLabel: srcLabel,
						ItemID:      e.MangaID,
						Title:       e.Title,
						Subtitle:    srcLabel,
						CoverURL:    e.CoverURL,
						Referer:     e.CoverReferer,
						UpdatedAt:   e.UpdatedAt,
						IsFavorite:  true,
					})
				}
			}
		}
		if want("literature") {
			if ids, err := a.eng.Store.ListLiteratureFavorites(); err == nil {
				metaMap := a.litFavMeta.Peek()
				var missing []string
				for idx, id := range ids {
					title := id
					author := ""
					if meta, ok := metaMap[id]; ok {
						title = meta.Title
						author = meta.Author
					} else {
						missing = append(missing, id)
					}
					out = append(out, libraryRowItem{
						Key:        "lf:" + id,
						Domain:     "literature",
						ItemID:     id,
						Title:      title,
						Subtitle:   author,
						UpdatedAt:  int64(len(ids) - idx),
						IsFavorite: true,
					})
				}
				if len(missing) > 0 {
					a.ensureLitFavMetaLoaded(missing)
				}
			}
		}
		if want("videos") {
			seenMissav := make(map[string]struct{})
			if list, err := a.eng.Store.ListVideoFavorites(); err == nil {
				for _, e := range list {
					if e.Source == string(contract.VideoSourceMissAV) {
						seenMissav[e.VideoID] = struct{}{}
					}
					srcLabel := domainBadgeText("videos", e.Source)
					sub := srcLabel
					if e.Duration != "" {
						sub = srcLabel + " · " + e.Duration
					}
					referer := e.CoverReferer
					if referer == "" {
						if meta, ok := contract.VideoSourceByID(contract.VideoSourceID(e.Source)); ok {
							referer = meta.BaseURL
						}
					}
					out = append(out, libraryRowItem{
						Key:         "vf:" + e.Source + ":" + e.VideoID,
						Domain:      "videos",
						SourceID:    e.Source,
						SourceLabel: srcLabel,
						ItemID:      e.VideoID,
						Title:       e.Title,
						Subtitle:    sub,
						CoverURL:    e.CoverURL,
						Referer:     referer,
						UpdatedAt:   e.UpdatedAt,
						IsFavorite:  true,
					})
				}
			}
			// 合并 MissAV 远端收藏（与 Android UnifiedLibraryScreen 一致）
			missavLabel := domainBadgeText("videos", string(contract.VideoSourceMissAV))
			for idx, v := range remoteSaved {
				if _, dup := seenMissav[v.ID]; dup {
					continue
				}
				sub := missavLabel
				if v.Duration != "" {
					sub = missavLabel + " · " + v.Duration
				}
				out = append(out, libraryRowItem{
					Key:         "vfr:missav:" + v.ID,
					Domain:      "videos",
					SourceID:    string(contract.VideoSourceMissAV),
					SourceLabel: missavLabel,
					ItemID:      v.ID,
					Title:       v.Title,
					Subtitle:    sub,
					CoverURL:    v.ThumbnailURL,
					Referer:     "https://missav.ws",
					UpdatedAt:   int64(len(remoteSaved) - idx),
					IsFavorite:  true,
				})
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

func (a *App) openLibraryItem(it libraryRowItem) {
	switch it.Domain {
	case "novels":
		chapID := it.ChapterID
		para := it.Paragraph
		if chapID == "" && a.eng != nil && a.eng.Store != nil {
			if h, ok, err := a.eng.Store.GetNovelHistory(it.SourceID, it.ItemID); err == nil && ok && h != nil && h.ChapterID != "" {
				chapID = h.ChapterID
				para = h.Paragraph
			}
		}
		if chapID != "" {
			a.pushRoute(Route{
				Kind:      RouteNovelReader,
				SourceID:  it.SourceID,
				ItemID:    it.ItemID,
				ChapterID: chapID,
				Paragraph: para,
				Title:     it.Title,
			})
			return
		}
		a.pushRoute(Route{
			Kind:     RouteNovelDetail,
			SourceID: it.SourceID,
			ItemID:   it.ItemID,
			Title:    it.Title,
		})
	case "comics":
		chapID := it.ChapterID
		page := it.Page
		if chapID == "" && a.eng != nil && a.eng.Store != nil {
			if h, ok, err := a.eng.Store.GetComicHistory(it.SourceID, it.ItemID); err == nil && ok && h != nil && h.ChapterID != "" {
				chapID = h.ChapterID
				page = h.Page
			}
		}
		if chapID != "" {
			a.pushRoute(Route{
				Kind:      RouteComicReader,
				SourceID:  it.SourceID,
				ItemID:    it.ItemID,
				ChapterID: chapID,
				Page:      page,
				Title:     it.Title,
			})
			return
		}
		a.pushRoute(Route{
			Kind:     RouteComicDetail,
			SourceID: it.SourceID,
			ItemID:   it.ItemID,
			Title:    it.Title,
		})
	case "literature":
		a.litSelectedID.Set(it.ItemID)
		a.pushRoute(Route{Kind: RouteLiterature, ItemID: it.ItemID, Title: it.Title})
		a.loadLiteratureWorkAsync(it.ItemID)
	case "videos":
		a.pushRoute(Route{
			Kind:     RouteVideoDetail,
			SourceID: it.SourceID,
			ItemID:   it.ItemID,
			Title:    it.Title,
		})
	}
}

func (a *App) clearCurrentDomainHistory() {
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	filter := a.libFilter.Peek()
	if filter == "all" || filter == "novels" {
		_ = a.eng.Store.ClearNovelHistory()
	}
	if filter == "all" || filter == "comics" {
		_ = a.eng.Store.ClearComicHistory()
	}
	if filter == "all" || filter == "literature" {
		_ = a.eng.Store.ClearLiteratureHistory()
	}
	if filter == "all" || filter == "videos" {
		_ = a.eng.Store.ClearVideoHistory()
	}
	a.bumpLibrary()
}
