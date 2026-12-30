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

// videoSourceFilterRank 定义影片库来源筛选条排序优先级：MissAV 最前，其次按 contract.AllVideoSources 顺序（确保 MissAV 在 Hanime1 前）。
func videoSourceFilterRank(id string) int {
	if id == string(contract.VideoSourceMissAV) {
		return 0
	}
	for i, meta := range contract.AllVideoSources {
		if string(meta.ID) == id {
			return i + 1
		}
	}
	return len(contract.AllVideoSources) + 1
}

func sortVideoSourceOptions(opts []sourceFilterOption) {
	sort.SliceStable(opts, func(i, j int) bool {
		return videoSourceFilterRank(opts[i].ID) < videoSourceFilterRank(opts[j].ID)
	})
}

type libraryDisplayMode int

const (
	libModeReadingOnly libraryDisplayMode = iota
	libModeVideosOnly
	libModeMixed
)

// mixedLibrarySectionLimit 控制「全部」混排总览下单个比例分组展示的最近条目上限，
// 超出时一键跳转至对应纯域虚拟化 GridView，避免混排页出现大量节点卡顿。
const mixedLibrarySectionLimit = 20

type librarySplit struct {
	Mode              libraryDisplayMode
	Videos            []libraryRowItem
	Reading           []libraryRowItem
	ReadingDomains    []string
	ReadingDomainCnts map[string]int
	VideosFirst       bool
}

// renderLibraryView 作为独立二级页渲染统一内容库（收藏 / 历史可自由切换）。
func (a *App) renderLibraryView(initialTab string) {
	a.renderLibraryContent("", initialTab)
}

// renderLibraryContent 渲染对齐 UnifiedLibraryScreen 的统一内容库：
// - embeddedTab 非空时嵌入「我的」顶部 Bento 下方的全宽内容区（省去重复大标题，工具条单行合排）；
// - embeddedTab 为空时作为独立二级页展示可自由切换的「收藏 / 历史」页签。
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
		if dom == "videos" {
			sortVideoSourceOptions(out)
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
	splitItemsMemo := ui.NewMemoFunc(func() librarySplit {
		dom := a.libFilter.Get()
		items := visibleItemsMemo.Get()
		var videos, reading []libraryRowItem
		readCnts := make(map[string]int, 3)
		for _, it := range items {
			if it.Domain == "videos" {
				videos = append(videos, it)
			} else {
				reading = append(reading, it)
				readCnts[it.Domain]++
			}
		}
		var readDomains []string
		for _, d := range []string{"novels", "comics", "literature"} {
			if readCnts[d] > 0 {
				readDomains = append(readDomains, d)
			}
		}

		mode := libModeReadingOnly
		switch dom {
		case "videos":
			mode = libModeVideosOnly
		case "all":
			if len(videos) > 0 && len(reading) > 0 {
				mode = libModeMixed
			} else if len(videos) > 0 {
				mode = libModeVideosOnly
			} else {
				mode = libModeReadingOnly
			}
		default:
			mode = libModeReadingOnly
		}

		videosFirst := len(videos) > 0 && (len(reading) == 0 || videos[0].UpdatedAt >= reading[0].UpdatedAt)
		return librarySplit{
			Mode:              mode,
			Videos:            videos,
			Reading:           reading,
			ReadingDomains:    readDomains,
			ReadingDomainCnts: readCnts,
			VideosFirst:       videosFirst,
		}
	}, func(_, _ librarySplit) bool { return false })

	displayModeMemo := ui.NewMemo(func() libraryDisplayMode {
		return splitItemsMemo.Get().Mode
	})

	padX := float32(24)
	topPad := float32(16)
	if embeddedTab != "" {
		padX = 28
		topPad = 6
	}
	videoMetricsMemo := ui.NewMemo(func() gridMetrics {
		return calcVideoGridMetrics(a.contentWidth(padX), false, false, false)
	})
	readingMetricsMemo := ui.NewMemo(func() gridMetrics {
		return calcPosterGridMetrics(a.contentWidth(padX), 3)
	})
	libMetricsMemo := ui.NewMemo(func() gridMetrics {
		if displayModeMemo.Get() == libModeVideosOnly {
			return videoMetricsMemo.Get()
		}
		return readingMetricsMemo.Get()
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

	renderClearHistoryBtn := func() {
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
				s.Height(32), s.Padding(0, 12),
			)
		})
	}

	renderDomainFilterTabs := func() {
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
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(topPad, padX, 18, padX), s.Gap(12)).Children(func() {
		if embeddedTab != "" {
			// 嵌入「我的」顶部 Bento 下方：省去重复大标题，领域筛选条与清空按钮收拢到单一清爽工具行
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Shrink(0)).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(34), s.Align(s.Center), s.Gap(4), s.Overflow(s.ScrollX)).Children(renderDomainFilterTabs)
				renderClearHistoryBtn()
			})
		} else {
			// 独立内容库二级页：顶部「收藏 / 历史」切换 + 清空按钮
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Shrink(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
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
				})
				renderClearHistoryBtn()
			})

			// 一级领域筛选条（单行横向可滚，杜绝折行）
			ui.Row().Style(stHorizontalStrip).Children(renderDomainFilterTabs)
		}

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

		// 封面网格内容区：
		// - 纯影片态：16:9 横屏虚拟化 GridView，无冗余「影片」角标；
		// - 纯阅读态：2:3 竖版虚拟化 GridView，仅在「全部」且混含多种阅读域时展示微标；
		// - 「全部」混排态：按影片（16:9）与阅读（2:3）独立原生比例分区展示，彻底消除底部留白空洞与比例裁剪。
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
						ui.DynamicOn(displayModeMemo.Get, func(mode libraryDisplayMode) {
							switch mode {
							case libModeVideosOnly:
								ui.DynamicOn(videoMetricsMemo.Get, func(m gridMetrics) {
									ui.GridView(visibleItemsMemo, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
										a.renderUnifiedLibraryCardWithHeight(it, true, m.CoverH, nil)
									}).CellSize(m.MinW, m.CellH).TrackScroll(libPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
								})

							case libModeReadingOnly:
								showReadingBadge := func() bool {
									return a.libFilter.Get() == "all" && len(splitItemsMemo.Get().ReadingDomains) > 1
								}
								ui.DynamicOn(readingMetricsMemo.Get, func(m gridMetrics) {
									ui.GridView(visibleItemsMemo, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
										a.renderUnifiedLibraryCardWithHeight(it, false, m.CoverH, showReadingBadge)
									}).CellSize(m.MinW, m.CellH).TrackScroll(libPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
								})

							case libModeMixed:
								mixedKeyMemo := ui.NewMemo(func() string {
									sp := splitItemsMemo.Get()
									vm := videoMetricsMemo.Get()
									rm := readingMetricsMemo.Get()
									firstV, firstR := "", ""
									if len(sp.Videos) > 0 {
										firstV = sp.Videos[0].Key
									}
									if len(sp.Reading) > 0 {
										firstR = sp.Reading[0].Key
									}
									return fmt.Sprintf(
										"%v|%d|%d|%d|%d|%.0f|%.0f|%d|%d|%v|%s|%s",
										sp.VideosFirst, len(sp.Videos), len(sp.Reading),
										vm.Cols, rm.Cols, vm.CoverH, rm.CoverH,
										a.libVer.Get(), len(a.litFavMeta.Get()),
										canLoadMoreRemoteSaved(), firstV, firstR,
									)
								})
								ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
									ui.DynamicOn(mixedKeyMemo.Get, func(_ string) {
										sp := splitItemsMemo.Peek()
										vm := videoMetricsMemo.Peek()
										rm := readingMetricsMemo.Peek()
										a.renderMixedLibrarySections(sp, vm, rm, canLoadMoreRemoteSaved(), func(targetDomain string) {
											a.libFilter.Set(targetDomain)
											sourceFilter.Set("")
										})
									})
								})
							}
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

// renderMixedLibrarySections 在「全部」混排模式下按影片（16:9）与阅读（2:3）独立原生比例分区渲染，
// 按最近更新时间决定优先分区，并提供快捷筛选跳转至纯域完整虚拟化网格。
func (a *App) renderMixedLibrarySections(
	sp librarySplit,
	vm gridMetrics,
	rm gridMetrics,
	hasMoreRemoteVideos bool,
	onJumpDomain func(domain string),
) {
	renderGridRows := func(items []libraryRowItem, cols int, coverH, cellH float32, videoGrid bool, showBadge func() bool) {
		if cols < 1 {
			cols = 1
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			for i := 0; i < len(items); i += cols {
				start := i
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch)).Children(func() {
					for c := 0; c < cols; c++ {
						idx := start + c
						if idx < len(items) {
							it := items[idx]
							ui.Box().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(cellH)).Children(func() {
								a.renderUnifiedLibraryCardWithHeight(it, videoGrid, coverH, showBadge)
							})
						} else {
							// 尾行空槽占位，维持与满行卡片严格等宽，不拉宽最后一张封面
							ui.Box().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(cellH))
						}
					}
				})
			}
		})
	}

	renderVideosSection := func() {
		total := len(sp.Videos)
		shown := sp.Videos
		if len(shown) > mixedLibrarySectionLimit {
			shown = shown[:mixedLibrarySectionLimit]
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			renderSectionHeader(
				func() string {
					if hasMoreRemoteVideos {
						return fmt.Sprintf("%s · %d+", a.tr("nav_videos"), total)
					}
					return fmt.Sprintf("%s · %d", a.tr("nav_videos"), total)
				},
				nil,
				func() {
					renderTonalBtn(
						a.trBind("comic_search_view_all"),
						icons.ArrowForward(),
						func() { onJumpDomain("videos") },
						s.Height(30), s.Padding(0, 12),
					)
				},
			)

			renderGridRows(shown, vm.Cols, vm.CoverH, vm.CellH, true, nil)

			if total > mixedLibrarySectionLimit || hasMoreRemoteVideos {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
					renderTonalBtn(
						func() string {
							if hasMoreRemoteVideos {
								return fmt.Sprintf("%s (%d+)", a.tr("comic_search_view_all"), total)
							}
							return fmt.Sprintf("%s (%d)", a.tr("comic_search_view_all"), total)
						},
						icons.ArrowForward(),
						func() { onJumpDomain("videos") },
						s.Height(34), s.Padding(0, 16),
					)
				})
			}
		})
	}

	renderReadingSection := func() {
		total := len(sp.Reading)
		shown := sp.Reading
		if len(shown) > mixedLibrarySectionLimit {
			shown = shown[:mixedLibrarySectionLimit]
		}
		singleDom := ""
		if len(sp.ReadingDomains) == 1 {
			singleDom = sp.ReadingDomains[0]
		}
		var badgeFn func() bool
		if singleDom == "" {
			badgeFn = func() bool { return true }
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			renderSectionHeader(
				func() string {
					if singleDom != "" {
						return fmt.Sprintf("%s · %d", a.domainShortLabel(singleDom), total)
					}
					return fmt.Sprintf("%s · %d", a.tr("nav_reading"), total)
				},
				nil,
				func() {
					if singleDom != "" {
						renderTonalBtn(
							a.trBind("comic_search_view_all"),
							icons.ArrowForward(),
							func() { onJumpDomain(singleDom) },
							s.Height(30), s.Padding(0, 12),
						)
						return
					}
					for _, d := range sp.ReadingDomains {
						dom := d
						cnt := sp.ReadingDomainCnts[dom]
						renderTonalBtn(
							func() string { return fmt.Sprintf("%s (%d)", a.domainShortLabel(dom), cnt) },
							icons.ChevronRight(),
							func() { onJumpDomain(dom) },
							s.Height(30), s.Padding(0, 10),
						)
					}
				},
			)

			renderGridRows(shown, rm.Cols, rm.CoverH, rm.CellH, false, badgeFn)

			if total > mixedLibrarySectionLimit {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.Center), s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
					if singleDom != "" {
						renderTonalBtn(
							func() string { return fmt.Sprintf("%s (%d)", a.tr("comic_search_view_all"), total) },
							icons.ArrowForward(),
							func() { onJumpDomain(singleDom) },
							s.Height(34), s.Padding(0, 16),
						)
						return
					}
					for _, d := range sp.ReadingDomains {
						dom := d
						cnt := sp.ReadingDomainCnts[dom]
						renderTonalBtn(
							func() string {
								return fmt.Sprintf("%s · %s (%d)", a.tr("comic_search_view_all"), a.domainShortLabel(dom), cnt)
							},
							icons.ArrowForward(),
							func() { onJumpDomain(dom) },
							s.Height(34), s.Padding(0, 14),
						)
					}
				})
			}
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(24), s.Padding(4, 0, 24, 0)).Children(func() {
		if sp.VideosFirst {
			renderVideosSection()
			renderReadingSection()
		} else {
			renderReadingSection()
			renderVideosSection()
		}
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

		// 封面区（仅在多阅读域混排时按需叠放轻量介质微标；纯影片或单域不重复叠加）
		if proxyURL != "" {
			var ov coverOverlaySpec
			if showMediaBadge != nil {
				ov.TopLeftBadge = func() string { return a.domainShortLabel(it.Domain) }
				ov.TopLeftShow = showMediaBadge
			}
			a.renderCoverWithOverlays(proxyURL, decodeW, 0, coverH, domainIcon(it.Domain), ov)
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
			var maxLocalVideoTS int64
			if list, err := a.eng.Store.ListVideoFavorites(); err == nil {
				for _, e := range list {
					if e.Source == string(contract.VideoSourceMissAV) {
						seenMissav[e.VideoID] = struct{}{}
					}
					if e.UpdatedAt > maxLocalVideoTS {
						maxLocalVideoTS = e.UpdatedAt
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
			// 合并 MissAV 远端收藏（远端接口无时间戳但按最新收藏倒序返回，基准置于本地影片收藏之前以优先呈现 MissAV）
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
					UpdatedAt:   maxLocalVideoTS + int64(len(remoteSaved)-idx),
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
