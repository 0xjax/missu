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

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24, 32), s.Gap(14)).Children(func() {
		// 顶部标题、独立页收藏/历史页签、清空历史按钮
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(func() string {
					if effectiveTab() == "history" {
						return a.tr("history_title")
					}
					return a.tr("saved_title")
				}).Style(stPageTitle)

				if embeddedTab == "" {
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

		// 一级领域筛选条（全部 / 小说 / 漫画 / 诗文 / 影片）
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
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

		// 二级按源站筛选条（单域且包含 2 个及以上源站时展示）
		ui.Show(func() bool { return len(availableSourcesMemo.Get()) > 1 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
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

		// 封面网格内容区（纯影片态切为 16:9 横屏网格，混排/阅读态采用 2:3 海报网格且影片仍保持 16:9 不裁剪）
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			isVideoFavEmpty := func() bool {
				dom := a.libFilter.Get()
				return len(visibleItemsMemo.Get()) == 0 && effectiveTab() == "favorites" && (dom == "all" || dom == "videos")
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
						ui.DynamicOn(isVideoGridMemo.Get, func(videoGrid bool) {
							minW, cellH := float32(166), float32(278)
							if videoGrid {
								minW, cellH = 240, 215
							}
							ui.GridView(visibleItemsMemo, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
								a.renderUnifiedLibraryCard(it, videoGrid, func() bool { return a.libFilter.Get() == "all" })
							}).CellSize(minW, cellH).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
						})
					})
				})
			})
		})
	})
}

// renderUnifiedLibraryCard 渲染统一内容库封面卡片：影片始终保持 16:9 横屏比例，阅读类保持 2:3 竖版比例（无封面文本作品用排版书脊封）。
func (a *App) renderUnifiedLibraryCard(it libraryRowItem, videoGrid bool, showMediaBadge func() bool) {
	isVideo := it.Domain == "videos"
	coverH := float32(192)
	decodeW := 360
	if isVideo {
		decodeW = 384
		if videoGrid {
			coverH = 128
		} else {
			// 全部混排网格（166px 宽卡）中影片仍保持 16:9 横屏封面，避免竖版裁剪
			coverH = 90
		}
	}

	ui.Column().Style(
		stInteractiveCard,
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(6), s.Radius(14), s.Overflow(s.Clip),
	).OnClick(func() {
		a.openLibraryItem(it)
	}).Children(func() {
		proxyURL := ""
		if it.CoverURL != "" && a.eng != nil {
			proxyURL = a.eng.ImageProxyURL(it.CoverURL, it.Referer, it.SourceID)
		}

		// 封面区
		if proxyURL != "" {
			a.renderCoverBitmap(proxyURL, decodeW, 0, coverH, domainIcon(it.Domain))
		} else {
			// 诗文等无封面作品：排版书脊封面（对齐 UnifiedLibraryScreen.kt）
			ui.Row().Style(
				s.Width(s.Fill), s.Height(coverH), s.Radius(10),
				s.Background(s.Palette.Selection), s.Overflow(s.Clip), s.Shrink(0),
			).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(s.Fill), s.Background(s.Palette.Accent), s.Shrink(0))
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(12, 10), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Icon(domainIcon(it.Domain)).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
					ui.Text(it.Title).Style(
						s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.Text), s.LineHeight(1.35),
					)
				})
			})
		}

		// 标题与介质角标
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			if isVideo && !videoGrid {
				ui.Text(it.Title).Style(
					s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
					s.LineHeight(1.3), s.MaxHeight(54), s.Overflow(s.Clip), s.Grow(1), s.MinWidth(0),
				)
			} else {
				ui.Text(it.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			}
			ui.Show(showMediaBadge, func() {
				ui.Text(func() string { return a.domainShortLabel(it.Domain) }).Style(stBadge, s.FontSize(10.5), s.Padding(1, 6), s.Shrink(0))
			})
		})

		// 副标题（源站 / 进度 / 作者）
		sub := it.Subtitle
		if sub == "" {
			sub = it.SourceLabel
		}
		if sub != "" {
			ui.Text(sub).Style(stMuted, s.FontSize(11.5), s.SingleLine(true))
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
				for idx, id := range ids {
					title := id
					author := ""
					if a.eng.Literature != nil {
						if w, wErr := a.eng.Literature.GetByID(bgCtx(), id); wErr == nil && w != nil {
							title = w.Title
							author = w.Author
						}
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
