package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// =============================================================================
// 1. 影片库（对齐 VideoLibraryScreen.kt：收藏 / 视频 / 列表 / 片单 4 平级页签 + 影片设置）
// =============================================================================

func (a *App) renderVideoLibraryView(ur *ui.Route, initialSubTab, initialSourceID string) {
	initIdx := 0
	switch initialSubTab {
	case "history", "videos":
		initIdx = 1
	case "lists":
		initIdx = 2
	case "playlists":
		initIdx = 3
	}

	initSrc := strings.TrimSpace(initialSourceID)
	if initSrc == "" {
		initSrc = a.getLastVideoSource()
	}

	tabSig := ui.NewSignal(initIdx) // 0: saved | 1: videos | 2: lists | 3: playlists
	savedSourceFilter := ui.NewSignal(initSrc)
	histSourceFilter := ui.NewSignal(initSrc)
	settingsOpen := ui.NewSignal(false)

	// 片单页签状态
	playlistsSig := ui.NewSignalFunc([]contract.PlaylistSummary{}, func(_, _ []contract.PlaylistSummary) bool { return false })
	playlistsLoading := ui.NewSignal(false)
	playlistsLoaded := ui.NewSignal(false)
	playlistsErr := ui.NewSignal("")
	createOpen := ui.NewSignal(false)
	createName := ui.NewSignal("")
	createPublic := ui.NewSignal(false)
	createBusy := ui.NewSignal(false)
	createErr := ui.NewSignal("")

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ui.OnCleanup(cancelReq)

	loadPlaylists := func(force bool) {
		if a.eng == nil || a.eng.Missav == nil || a.missavUser.Peek() == nil {
			return
		}
		if playlistsLoading.Peek() || (!force && playlistsLoaded.Peek()) {
			return
		}
		playlistsLoading.Set(true)
		playlistsErr.Set("")
		go func() {
			var list []contract.PlaylistSummary
			err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
				var callErr error
				list, callErr = a.eng.Missav.GetPlaylists(reqCtx)
				return callErr
			})
			// WARNING: 站点对游客/过期会话的 /playlists 返回 200 + 空列表；
			// 对齐 Android PlaylistsViewModel：空列表时先用记住的凭据确认一次会话再重取。
			if err == nil && len(list) == 0 && a.eng.Missav.ReloginWithRemembered(reqCtx) {
				list, err = a.eng.Missav.GetPlaylists(reqCtx)
			}
			if reqCtx.Err() != nil {
				return
			}
			a.postUI(func() {
				playlistsLoading.Set(false)
				if err != nil {
					playlistsErr.Set(a.formatUserErrorPeek(err))
					return
				}
				playlistsLoaded.Set(true)
				playlistsSig.Set(list)
			})
		}()
	}

	lastPlaylistsVer := a.playlistsVer.Peek()

	// 按当前页签懒拉远端数据（仅在页面处于激活态、已登录 MissAV 且切到对应页签时触发；
	// 从片单详情普通返回不重拉，仅在片单被修改/删除或账号状态变化时自动刷新）
	ui.Effect(func() {
		active := ur == nil || ur.Active()
		tab := tabSig.Get()
		user := a.missavUser.Get()
		plVer := a.playlistsVer.Get()
		if !active || user == nil {
			return
		}
		if tab == 0 {
			a.postUI(func() { a.ensureRemoteSavedLoaded() })
		} else if tab == 3 {
			force := plVer != lastPlaylistsVer
			lastPlaylistsVer = plVer
			a.postUI(func() { loadPlaylists(force) })
		}
	})

	localFavsMemo := ui.NewMemoFunc(func() []contract.VideoFavoriteEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListVideoFavorites()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.VideoFavoriteEntry) bool { return false })

	videoHistMemo := ui.NewMemoFunc(func() []contract.VideoHistoryEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListVideoHistory(200)
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.VideoHistoryEntry) bool { return false })

	listHistMemo := ui.NewMemoFunc(func() []contract.ListHistoryEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListListHistory()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.ListHistoryEntry) bool { return false })

	savedSourcesMemo := ui.NewMemoFunc(func() []sourceFilterOption {
		local := localFavsMemo.Get()
		remote := a.remoteSavedVideos.Get()
		seen := make(map[string]struct{}, 8)
		out := make([]sourceFilterOption, 0, 8)
		for _, e := range local {
			if _, ok := seen[e.Source]; ok {
				continue
			}
			seen[e.Source] = struct{}{}
			out = append(out, sourceFilterOption{ID: e.Source, Label: domainBadgeText("videos", e.Source)})
		}
		// 已登录 MissAV 时始终常驻 MissAV 来源分组，避免远端回包为空或失败时分组消失并触发 40px 垂直 CLS。
		if len(remote) > 0 || a.missavUser.Get() != nil {
			mid := string(contract.VideoSourceMissAV)
			if _, ok := seen[mid]; !ok {
				out = append(out, sourceFilterOption{ID: mid, Label: domainBadgeText("videos", mid)})
			}
		}
		sortVideoSourceOptions(out)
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

	activeSavedSrc := ui.NewMemo(func() string {
		sel := savedSourceFilter.Get()
		for _, opt := range savedSourcesMemo.Get() {
			if opt.ID == sel {
				return sel
			}
		}
		return ""
	})

	savedCardsMemo := ui.NewMemoFunc(func() []videoBrowseItem {
		local := localFavsMemo.Get()
		remote := a.remoteSavedVideos.Get()
		src := activeSavedSrc.Get()

		out := make([]videoBrowseItem, 0, len(local)+len(remote))
		seenMissav := make(map[string]struct{})
		// 优先呈现 MissAV（常用源置前，位于 Hanime1 等本地收藏之前）
		if src == "" || src == string(contract.VideoSourceMissAV) {
			for _, v := range remote {
				seenMissav[v.ID] = struct{}{}
				out = append(out, videoBrowseItem{
					Key:          "remote:missav:" + v.ID,
					SourceID:     contract.VideoSourceMissAV,
					ID:           v.ID,
					Title:        v.Title,
					CoverURL:     v.ThumbnailURL,
					CoverReferer: "https://missav.ws",
					Duration:     v.Duration,
					Badge:        strings.Join(v.Badges, " · "),
					Subtitle:     domainBadgeText("videos", string(contract.VideoSourceMissAV)),
				})
			}
		}
		for _, e := range local {
			if src != "" && e.Source != src {
				continue
			}
			if e.Source == string(contract.VideoSourceMissAV) {
				if _, dup := seenMissav[e.VideoID]; dup {
					continue
				}
				seenMissav[e.VideoID] = struct{}{}
			}
			referer := e.CoverReferer
			if referer == "" {
				if meta, ok := contract.VideoSourceByID(contract.VideoSourceID(e.Source)); ok {
					referer = meta.BaseURL
				}
			}
			out = append(out, videoBrowseItem{
				Key:          "local:" + e.Source + ":" + e.VideoID,
				SourceID:     contract.VideoSourceID(e.Source),
				ID:           e.VideoID,
				Title:        e.Title,
				CoverURL:     e.CoverURL,
				CoverReferer: referer,
				Duration:     e.Duration,
				Subtitle:     domainBadgeText("videos", e.Source),
			})
		}
		return out
	}, func(_, _ []videoBrowseItem) bool { return false })

	histSourcesMemo := ui.NewMemoFunc(func() []sourceFilterOption {
		entries := videoHistMemo.Get()
		seen := make(map[string]struct{}, 8)
		out := make([]sourceFilterOption, 0, 8)
		for _, e := range entries {
			if _, ok := seen[e.SourceID]; ok {
				continue
			}
			seen[e.SourceID] = struct{}{}
			out = append(out, sourceFilterOption{ID: e.SourceID, Label: domainBadgeText("videos", e.SourceID)})
		}
		sortVideoSourceOptions(out)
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

	activeHistSrc := ui.NewMemo(func() string {
		sel := histSourceFilter.Get()
		for _, opt := range histSourcesMemo.Get() {
			if opt.ID == sel {
				return sel
			}
		}
		return ""
	})

	filteredVideoHistMemo := ui.NewMemoFunc(func() []contract.VideoHistoryEntry {
		entries := videoHistMemo.Get()
		src := activeHistSrc.Get()
		if src == "" {
			return entries
		}
		out := make([]contract.VideoHistoryEntry, 0, len(entries))
		for _, e := range entries {
			if e.SourceID == src {
				out = append(out, e)
			}
		}
		return out
	}, func(_, _ []contract.VideoHistoryEntry) bool { return false })

	videoLibMetricsMemo := ui.NewMemo(func() gridMetrics {
		return calcVideoGridMetrics(a.contentWidth(24), a.settings.Get().SingleColumnVideos, false, false)
	})

	savedPager := newScrollAutoPager(autoPagerOptions{
		RowHeight: func() float32 { return videoLibMetricsMemo.Get().CellH },
		CanLoadMore: func() bool {
			if tabSig.Get() != 0 {
				return false
			}
			src := activeSavedSrc.Get()
			return a.remoteSavedNextPage.Get() > 0 && a.remoteSavedErr.Get() == "" && (src == "" || src == string(contract.VideoSourceMissAV))
		},
		IsLoading: a.remoteSavedLoading.Get,
		ItemCount: func() int { return len(savedCardsMemo.Get()) },
		OnLoadMore: func() {
			if np := a.remoteSavedNextPage.Peek(); np > 0 && !a.remoteSavedLoading.Peek() {
				a.loadRemoteSavedPage(np, false)
			}
		},
	})
	histScroll := ui.NewScrollState()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 24), s.Gap(12)).Children(func() {
		// 1. 单行顶部栏（去重窗口标题栏已显示的「影片库」）：左侧四平级页签 + 右侧上下文操作
		tabs := []struct {
			idx      int
			labelKey string
		}{
			{0, "saved_title"},
			{1, "history_videos_tab"},
			{2, "history_lists_tab"},
			{3, "playlists_title"},
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0)).Children(func() {
				for _, t := range tabs {
					t := t
					renderSegmentTab(
						a.trBind(t.labelKey),
						func() bool { return tabSig.Get() == t.idx },
						func() { tabSig.Set(t.idx) },
					)
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
				// 视频历史 / 列表历史页签非空时显示清空按钮
				ui.Show(func() bool {
					t := tabSig.Get()
					return (t == 1 && len(videoHistMemo.Get()) > 0) || (t == 2 && len(listHistMemo.Get()) > 0)
				}, func() {
					renderTonalBtn(a.trBind("common_clear"), icons.Delete(), func() {
						t := tabSig.Peek()
						if t == 1 {
							a.openConfirm(ConfirmSpec{
								Title:        a.trPeek("common_clear"),
								Description:  a.trPeek("history_videos_tab"),
								ConfirmLabel: a.trPeek("common_clear"),
								IsDanger:     true,
								OnConfirm: func() {
									if a.eng != nil && a.eng.Store != nil {
										_ = a.eng.Store.ClearVideoHistory()
										a.bumpLibrary()
									}
								},
							})
						} else if t == 2 {
							a.openConfirm(ConfirmSpec{
								Title:        a.trPeek("common_clear"),
								Description:  a.trPeek("history_lists_tab"),
								ConfirmLabel: a.trPeek("common_clear"),
								IsDanger:     true,
								OnConfirm: func() {
									if a.eng != nil && a.eng.Store != nil {
										_ = a.eng.Store.ClearListHistory()
										a.bumpLibrary()
									}
								},
							})
						}
					})
				})

				// 收藏页签操作：已登录 MissAV 时提供手动刷新按钮
				ui.Show(func() bool { return tabSig.Get() == 0 && a.missavUser.Get() != nil }, func() {
					renderIconBtn(
						icons.Refresh(), 18,
						a.trBind("playlists_refresh"), a.trBind("playlists_refresh"),
						func() { a.loadRemoteSavedPage(1, true) },
					)
				})

				// 片单页签操作：新建片单 + 刷新
				ui.Show(func() bool { return tabSig.Get() == 3 && a.missavUser.Get() != nil }, func() {
					renderPrimaryBtn(a.trBind("playlists_create"), icons.Add(), func() {
						createName.Set("")
						createPublic.Set(false)
						createErr.Set("")
						createOpen.Set(true)
					}, s.Height(34), s.Padding(0, 14))

					renderIconBtn(
						icons.Refresh(), 18,
						a.trBind("playlists_refresh"), a.trBind("playlists_refresh"),
						func() { loadPlaylists(true) },
					)
				})

				// 影片设置齿轮按钮（对齐 VideoLibraryScreen.kt ContentSettingsButton）
				renderIconBtn(
					icons.Settings(), 19,
					a.trBind("settings_video"), a.trBind("settings_video"),
					func() { settingsOpen.Set(true) },
				)
			})
		})

		// 2. 页签主体
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(tabSig.Get, func(tab int) {
				switch tab {
				case 0:
					// Tab 0：收藏（本地多源影片收藏 + 分页 MissAV 远端收藏 + 常驻单行 0-CLS 来源筛选条）
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
						ui.Show(func() bool { return len(savedSourcesMemo.Get()) > 0 }, func() {
							ui.Row().Style(stHorizontalSubStrip).Children(func() {
								renderSegmentTab(
									a.trBind("list_filter_all"),
									func() bool { return activeSavedSrc.Get() == "" },
									func() { savedSourceFilter.Set("") },
									s.Height(28), s.Padding(0, 11),
								)
								ui.For(savedSourcesMemo, func(opt sourceFilterOption) string { return opt.ID }, func(opt sourceFilterOption) {
									renderSegmentTab(
										opt.Label,
										func() bool { return activeSavedSrc.Get() == opt.ID },
										func() { savedSourceFilter.Set(opt.ID) },
										s.Height(28), s.Padding(0, 11),
									)
								})
							})
						})

						isMissavScope := func() bool {
							src := activeSavedSrc.Get()
							return src == "" || src == string(contract.VideoSourceMissAV)
						}

						ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
							ui.Show(func() bool { return len(savedCardsMemo.Get()) == 0 && isMissavScope() && a.remoteSavedLoading.Get() }, func() {
								renderLoadingState(a.loadingTextBind())
							}, func() {
								ui.Show(func() bool { return len(savedCardsMemo.Get()) == 0 && isMissavScope() && a.remoteSavedErr.Get() != "" }, func() {
									renderErrorState(a.remoteSavedErr.Get, a.trBind("common_retry"), func() {
										a.loadRemoteSavedPage(1, true)
									})
								}, func() {
									ui.Show(func() bool { return len(savedCardsMemo.Get()) == 0 }, func() {
										ui.Show(func() bool { return a.missavUser.Get() != nil && isMissavScope() }, func() {
											renderEmptyState(
												icons.FavoriteBorder(),
												a.trBind("saved_empty_title"),
												a.trBind("saved_empty_subtitle"),
												a.trBind("playlists_refresh"),
												func() { a.loadRemoteSavedPage(1, true) },
											)
										}, func() {
											renderEmptyState(icons.FavoriteBorder(), a.trBind("saved_empty_title"), a.trBind("saved_empty_subtitle"), nil, nil)
										})
									}, func() {
										ui.DynamicOn(videoLibMetricsMemo.Get, func(m gridMetrics) {
											ui.GridView(savedCardsMemo, func(v videoBrowseItem) string { return v.Key }, func(v videoBrowseItem, _ ui.ListRow) {
												a.renderVideoCardTileWithHeight(v, 0, m.CoverH)
											}).CellSize(m.MinW, m.CellH).TrackScroll(savedPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
										})
									})
								})
							})

							// MissAV 远端收藏 0-CLS 悬浮加载状态胶囊
							a.renderAutoPageFooter(
								a.remoteSavedLoading.Get,
								func() bool { return len(savedCardsMemo.Get()) > 0 },
								a.remoteSavedErr.Get,
								isMissavScope,
								func() {
									savedPager.ResetAttempt()
									if np := a.remoteSavedNextPage.Peek(); np > 0 && !a.remoteSavedLoading.Peek() {
										a.loadRemoteSavedPage(np, false)
									} else if !a.remoteSavedLoading.Peek() {
										a.loadRemoteSavedPage(1, true)
									}
								},
							)
						})
					})

				case 1:
					// Tab 1：视频观看历史（16:9 自适应封面网格 + 播放进度条 + 单行来源筛选）
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
						ui.Show(func() bool { return len(histSourcesMemo.Get()) > 0 }, func() {
							ui.Row().Style(stHorizontalSubStrip).Children(func() {
								renderSegmentTab(
									a.trBind("list_filter_all"),
									func() bool { return activeHistSrc.Get() == "" },
									func() { histSourceFilter.Set("") },
									s.Height(28), s.Padding(0, 11),
								)
								ui.For(histSourcesMemo, func(opt sourceFilterOption) string { return opt.ID }, func(opt sourceFilterOption) {
									renderSegmentTab(
										opt.Label,
										func() bool { return activeHistSrc.Get() == opt.ID },
										func() { histSourceFilter.Set(opt.ID) },
										s.Height(28), s.Padding(0, 11),
									)
								})
							})
						})

						ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
							ui.Show(func() bool { return len(filteredVideoHistMemo.Get()) == 0 }, func() {
								renderEmptyState(icons.PlayArrow(), a.trBind("history_empty_title"), a.trBind("history_empty_subtitle"), nil, nil)
							}, func() {
								ui.DynamicOn(videoLibMetricsMemo.Get, func(m gridMetrics) {
									ui.GridView(filteredVideoHistMemo, func(e contract.VideoHistoryEntry) string { return e.SourceID + ":" + e.ID }, func(e contract.VideoHistoryEntry, _ ui.ListRow) {
										a.renderVideoHistoryCard(e, m.CoverH)
									}).CellSize(m.MinW, m.CellH).TrackScroll(histScroll).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
								})
							})
						})
					})

				case 2:
					// Tab 2：列表历史（无边框色调卡片 + 置顶图钉 + 点击恢复完整筛选口径）
					ui.Show(func() bool { return len(listHistMemo.Get()) == 0 }, func() {
						renderEmptyState(icons.LibraryBooks(), a.trBind("history_lists_empty_title"), a.trBind("history_lists_empty_subtitle"), nil, nil)
					}, func() {
						ui.List(listHistMemo, func(e contract.ListHistoryEntry) string {
							return fmt.Sprintf("%s|%s|%s|%v", e.Query.Path, e.Query.Sort, e.Query.Filter, e.Pinned)
						}, func(e contract.ListHistoryEntry, _ ui.ListRow) {
							entry := e
							ui.Row().Style(
								stInteractiveCard,
								s.Width(s.Fill), s.Padding(14, 18), s.Gap(14), s.Align(s.Center),
							).OnClick(func() {
								a.pushRoute(Route{
									Kind:       RouteVideoBrowse,
									Category:   string(contract.VideoCategoryAdult),
									Title:      entry.Title,
									ListPath:   entry.Query.Path,
									ListSort:   string(entry.Query.Sort),
									ListFilter: string(entry.Query.Filter),
								})
							}).Children(func() {
								iconBg := s.Palette.SurfaceHover
								iconFg := s.Palette.TextMuted
								if entry.Pinned {
									iconBg = s.Palette.Selection
									iconFg = s.Palette.Accent
								}
								ui.Box().Style(
									s.Width(36), s.Height(36), s.Radius(11),
									s.Background(iconBg), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
								).Children(func() {
									ui.Icon(icons.LibraryBooks()).Style(s.Width(18), s.Height(18), s.TextColor(iconFg))
								})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
									ui.Text(entry.Title).Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.SingleLine(true))
									metaText := a.formatListQueryMeta(entry.Query)
									if metaText != "" {
										ui.Text(metaText).Style(stMuted, s.FontSize(12), s.SingleLine(true))
									}
								})
								renderIconBtn(
									func() *ui.SVG {
										if entry.Pinned {
											return icons.PinFilled()
										}
										return icons.Pin()
									},
									18,
									func() string {
										if entry.Pinned {
											return a.tr("history_unpin_list")
										}
										return a.tr("history_pin_list")
									},
									func() string {
										if entry.Pinned {
											return a.tr("history_unpin_list")
										}
										return a.tr("history_pin_list")
									},
									func() {
										if a.eng != nil && a.eng.Store != nil {
											_, _ = a.eng.Store.ToggleListHistoryPin(entry.Query)
											a.bumpLibrary()
										}
									},
									s.Dynamic(func() s.Attr {
										if entry.Pinned {
											return s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
										}
										return s.Of()
									}),
								)
							})
						}).EstimatedRowHeight(74).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10))
					})

				default:
					// Tab 3：片单（需 MissAV 登录；无行内删除按钮，点击进入片单详情页管理）
					ui.Show(func() bool { return a.missavUser.Get() == nil }, func() {
						renderEmptyState(
							icons.Lock(),
							a.trBind("settings_missav_account_login"),
							a.trBind("settings_missav_account_note"),
							a.trBind("login_submit"),
							func() { a.pushRoute(Route{Kind: RouteMissavAccount}) },
						)
					}, func() {
						ui.Show(func() bool { return playlistsLoading.Get() && len(playlistsSig.Get()) == 0 }, func() {
							renderLoadingState(a.loadingTextBind())
						}, func() {
							ui.Show(func() bool { return playlistsErr.Get() != "" && len(playlistsSig.Get()) == 0 }, func() {
								renderErrorState(playlistsErr.Get, a.trBind("common_retry"), func() { loadPlaylists(true) })
							}, func() {
								ui.Show(func() bool { return len(playlistsSig.Get()) == 0 }, func() {
									renderEmptyState(
										icons.PlaylistPlay(),
										a.trBind("playlists_empty_title"),
										a.trBind("playlists_empty_subtitle"),
										a.trBind("playlists_create"),
										func() {
											createName.Set("")
											createPublic.Set(false)
											createErr.Set("")
											createOpen.Set(true)
										},
									)
								}, func() {
									ui.GridView(playlistsSig, func(p contract.PlaylistSummary) string { return p.ID + "|" + p.Path }, func(p contract.PlaylistSummary, _ ui.ListRow) {
										pl := p
										ui.Row().Style(
											stInteractiveCard,
											s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 18), s.Gap(14), s.Align(s.Center),
										).OnClick(func() {
											a.pushRoute(Route{
												Kind:   RoutePlaylistDetail,
												ItemID: pl.ID,
												Title:  pl.Name,
											})
										}).Children(func() {
											ui.Box().Style(
												s.Width(40), s.Height(40), s.Radius(12),
												s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
											).Children(func() {
												ui.Icon(icons.PlaylistPlay()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
											})
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
												ui.Text(pl.Name).Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.SingleLine(true))
												var parts []string
												if strings.TrimSpace(pl.Visibility) != "" {
													parts = append(parts, pl.Visibility)
												}
												if strings.TrimSpace(pl.UpdatedAt) != "" {
													parts = append(parts, a.trPeek("playlists_updated", pl.UpdatedAt))
												}
												if len(parts) > 0 {
													ui.Text(strings.Join(parts, " · ")).Style(stMuted, s.FontSize(12), s.SingleLine(true))
												}
											})
											ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
										})
									}).CellSize(320, 82).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
								})
							})
						})
					})
				}
			})
		})
	})

	// 新建片单对话框（无边框色调凹陷表单区，含公开性开关、忙状态与错误提示）
	ui.Dialog(createOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(430), s.MaxWidth(s.Percent(92)))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.trBind("playlists_create")).Style(stCardTitle)
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() {
				if !createBusy.Peek() {
					createOpen.Set(false)
				}
			})
		})
		ui.Column().Style(stModalInset, s.Gap(12)).Children(func() {
			ui.Text(a.trBind("playlist_name")).Style(stSectionTitle)
			ui.TextInput(createName).Placeholder(a.trBind("playlist_name")).Style(stInput, s.Width(s.Fill))
			ui.Box().Style(stDivider)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(a.trBind("playlists_public")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
				renderM3Switch(createPublic.Get, a.trBind("playlists_public"), func() {
					if !createBusy.Peek() {
						createPublic.Set(!createPublic.Peek())
					}
				})
			})
		})
		ui.Show(func() bool { return createErr.Get() != "" }, func() {
			ui.Text(createErr).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			renderTonalBtn(a.trBind("common_cancel"), nil, func() {
				if !createBusy.Peek() {
					createOpen.Set(false)
				}
			}).Disabled(createBusy.Get)
			renderPrimaryBtn(
				func() string {
					if createBusy.Get() {
						return a.tr("playlists_creating")
					}
					return a.tr("playlists_create_action")
				},
				nil,
				func() {
					name := strings.TrimSpace(createName.Peek())
					if name == "" || createBusy.Peek() || a.eng == nil || a.eng.Missav == nil {
						return
					}
					createBusy.Set(true)
					createErr.Set("")
					isPub := createPublic.Peek()
					go func() {
						err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
							return a.eng.Missav.CreatePlaylist(reqCtx, name, isPub, nil)
						})
						a.postUI(func() {
							createBusy.Set(false)
							if err != nil {
								createErr.Set(a.formatUserErrorPeek(err))
								return
							}
							createOpen.Set(false)
							loadPlaylists(true)
						})
					}()
				},
			).Disabled(createBusy.Get)
		})
	})

	// 影片库专属设置右侧浮层抽屉（对齐 VideoLibraryScreen.kt ContentSettingsButton）
	renderSideDrawer(settingsOpen, 400, a.trBind("settings_video"), func() {
		// 显示密度
		ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
			ui.Text(a.trBind("settings_video_columns")).Style(stSectionTitle)
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				renderTonalOption(
					a.trBind("settings_video_list_single"),
					func() bool { return a.settings.Get().SingleColumnVideos },
					func() { a.updateSettings(func(st *store.AppSettings) { st.SingleColumnVideos = true }) },
					s.Grow(1),
				)
				renderTonalOption(
					a.trBind("settings_video_list_double"),
					func() bool { return !a.settings.Get().SingleColumnVideos },
					func() { a.updateSettings(func(st *store.AppSettings) { st.SingleColumnVideos = false }) },
					s.Grow(1),
				)
			})
		})

		// 播放与连续使用提醒
		ui.Column().Style(stModalInset, s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("settings_autoplay")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
				renderM3Switch(
					func() bool { return a.settings.Get().Autoplay },
					a.trBind("settings_autoplay"),
					func() { a.updateSettings(func(st *store.AppSettings) { st.Autoplay = !st.Autoplay }) },
				)
			})

			ui.Box().Style(stDivider)

			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_continuous_reminder")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
						ui.Text(a.trBind("settings_continuous_reminder_note")).Style(stMuted, s.LineHeight(1.4))
					})
					renderM3Switch(
						func() bool { return a.settings.Get().ContinuousReminderEnabled },
						a.trBind("settings_continuous_reminder"),
						func() {
							a.updateSettings(func(st *store.AppSettings) {
								st.ContinuousReminderEnabled = !st.ContinuousReminderEnabled
							})
							a.resetAdultReminderSession()
						},
					)
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, mins := range []int{15, 25, 45, 60} {
						mins := mins
						renderTonalOption(
							a.trBind("reminder_minutes", mins),
							func() bool { return a.settings.Get().ContinuousReminderMinutes == mins },
							func() {
								a.updateSettings(func(st *store.AppSettings) { st.ContinuousReminderMinutes = mins })
								a.resetAdultReminderSession()
							},
						)
					}
				})
			})
		})

		// MissAV 源站账号入口（从「我的」收敛至影片库设置，对齐 DESIGN.md）
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_missav_section")).Style(stSectionTitle)
			ui.Column().Style(stModalInsetList).Children(func() {
				ui.Row().Style(
					stGroupRow,
					s.Padding(14, 16), s.Justify(s.SpaceBetween), s.Gap(12),
				).OnClick(func() {
					settingsOpen.Set(false)
					a.pushRoute(Route{Kind: RouteMissavAccount})
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Box().Style(
							s.Width(36), s.Height(36), s.Radius(11),
							s.Background(s.Palette.Selection), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
						).Children(func() {
							ui.Icon(icons.Person()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(a.trBind("settings_missav_account_login")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true))
							ui.Text(func() string {
								if a.missavUser.Get() != nil {
									return a.tr("settings_missav_account_logged_in")
								}
								return a.tr("settings_missav_account_note")
							}).Style(stMuted, s.FontSize(12), s.SingleLine(true))
						})
					})
					ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
				})
			})
		})
	})
}

func (a *App) renderVideoHistoryCard(entry contract.VideoHistoryEntry, coverH float32) {
	referer := ""
	if meta, ok := contract.VideoSourceByID(contract.VideoSourceID(entry.SourceID)); ok {
		referer = meta.BaseURL
	}
	proxyURL := ""
	if entry.ThumbnailURL != "" && a.eng != nil {
		proxyURL = a.eng.ImageProxyURL(entry.ThumbnailURL, referer, entry.SourceID)
	}
	totalMs := parseDurationMs(entry.Duration)
	progress := 0.0
	if totalMs > 0 && entry.PositionMs > 0 {
		progress = float64(entry.PositionMs) / float64(totalMs)
		if progress > 1 {
			progress = 1
		}
	}
	clockText := formatPlaybackClock(entry.PositionMs)
	if strings.TrimSpace(entry.Duration) != "" {
		clockText += " / " + entry.Duration
	}

	ui.Column().Style(
		stMediaCard,
		s.Width(s.Fill), s.Height(s.Fill),
	).OnClick(func() {
		a.pushRoute(Route{
			Kind:     RouteVideoDetail,
			SourceID: entry.SourceID,
			ItemID:   entry.ID,
			Title:    entry.Title,
		})
	}).Children(func() {
		a.renderCoverWithOverlays(proxyURL, 384, 0, coverH, icons.Movie(), coverOverlaySpec{
			BottomRightBadge: clockText,
			Progress:         progress,
		})

		ui.Text(entry.Title).Tooltip(entry.Title).Style(
			s.Width(s.Fill), s.MinWidth(0),
			s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
			s.LineHeight(1.35), s.MaxLines(2),
		)
		ui.Text(domainBadgeText("videos", entry.SourceID)).Style(stMuted, s.Width(s.Fill), s.FontSize(11.5), s.SingleLine(true))
	})
}

func (a *App) formatListQueryMeta(q contract.VideoListQuery) string {
	var parts []string
	if q.Sort != "" && q.Sort != contract.SortDefault {
		if k := missavSortLabelKey(q.Sort); k != "" {
			parts = append(parts, a.trPeek(k))
		}
	}
	if q.Filter != "" && q.Filter != contract.FilterAll {
		if k := missavFilterLabelKey(q.Filter); k != "" {
			parts = append(parts, a.trPeek(k))
		}
	}
	return strings.Join(parts, " · ")
}

func missavSortLabelKey(sort contract.VideoListSort) string {
	switch sort {
	case contract.SortReleasedAt:
		return "list_sort_released_at"
	case contract.SortPublishedAt:
		return "list_sort_published_at"
	case contract.SortSaved:
		return "list_sort_saved"
	case contract.SortTodayViews:
		return "list_sort_today_views"
	case contract.SortWeeklyViews:
		return "list_sort_weekly_views"
	case contract.SortMonthlyViews:
		return "list_sort_monthly_views"
	case contract.SortViews:
		return "list_sort_views"
	default:
		return ""
	}
}

func missavFilterLabelKey(f contract.VideoListFilter) string {
	switch f {
	case contract.FilterIndividual:
		return "list_filter_individual"
	case contract.FilterMultiple:
		return "list_filter_multiple"
	case contract.FilterChineseSubtitle:
		return "list_filter_chinese_subtitle"
	default:
		return ""
	}
}

// =============================================================================
// 2. MissAV 片单详情与编辑（对齐 PlaylistDetailScreen.kt + PlaylistEditScreen.kt）
// =============================================================================

func (a *App) renderPlaylistDetailView(playlistID, fallbackTitle string) {
	nameSig := ui.NewSignal(fallbackTitle)
	videosSig := ui.NewSignalFunc([]contract.VideoSummary{}, func(_, _ []contract.VideoSummary) bool { return false })
	loadingSig := ui.NewSignal(true)
	errSig := ui.NewSignal("")
	noticeSig := ui.NewSignal("")

	// 整理（批量选择移出）状态
	managingSig := ui.NewSignal(false)
	selectedIDs := ui.NewSignalFunc(map[string]bool{}, func(_, _ map[string]bool) bool { return false })
	removingSig := ui.NewSignal(false)

	// 编辑片单弹窗状态
	editOpen := ui.NewSignal(false)
	editLoading := ui.NewSignal(false)
	editSaving := ui.NewSignal(false)
	editName := ui.NewSignal(fallbackTitle)
	editDesc := ui.NewSignal("")
	editPublic := ui.NewSignal(false)
	editErr := ui.NewSignal("")

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ui.OnCleanup(cancelReq)

	loadDetail := func() {
		if a.eng == nil || a.eng.Missav == nil {
			loadingSig.Set(false)
			errSig.Set(a.trPeek("common_load_failed"))
			return
		}
		loadingSig.Set(true)
		errSig.Set("")
		noticeSig.Set("")
		go func() {
			var detail *contract.PlaylistDetail
			err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
				var callErr error
				detail, callErr = a.eng.Missav.GetPlaylistDetail(reqCtx, playlistID)
				return callErr
			})
			if reqCtx.Err() != nil {
				return
			}
			a.postUI(func() {
				loadingSig.Set(false)
				if err != nil {
					errSig.Set(a.formatUserErrorPeek(err))
					return
				}
				if detail != nil {
					if strings.TrimSpace(detail.Name) != "" {
						nameSig.Set(detail.Name)
					}
					videosSig.Set(append([]contract.VideoSummary(nil), detail.Videos...))
				}
			})
		}()
	}

	openEditDialog := func() {
		editOpen.Set(true)
		editErr.Set("")
		editLoading.Set(true)
		editName.Set(nameSig.Peek())
		editDesc.Set("")
		go func() {
			var form contract.PlaylistEditForm
			err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
				page, callErr := a.eng.Missav.GetPlaylistEdit(reqCtx, playlistID)
				if callErr != nil {
					return callErr
				}
				form = page.ToContract()
				return nil
			})
			if reqCtx.Err() != nil {
				return
			}
			a.postUI(func() {
				editLoading.Set(false)
				if err != nil {
					editErr.Set(a.formatUserErrorPeek(err))
					return
				}
				editName.Set(form.Name)
				editDesc.Set(form.Description)
				editPublic.Set(form.Public)
			})
		}()
	}

	removeSelected := func(ids []string) {
		if len(ids) == 0 || removingSig.Peek() || a.eng == nil || a.eng.Missav == nil {
			return
		}
		removingSig.Set(true)
		noticeSig.Set("")
		go func() {
			removed := make(map[string]bool, len(ids))
			var firstErr error
			for _, id := range ids {
				if reqCtx.Err() != nil {
					break
				}
				err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
					return a.eng.Missav.RemovePlaylistItem(reqCtx, playlistID, id)
				})
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
				} else {
					removed[id] = true
				}
			}
			if reqCtx.Err() != nil {
				return
			}
			a.postUI(func() {
				removingSig.Set(false)
				if len(removed) > 0 {
					prev := videosSig.Peek()
					kept := make([]contract.VideoSummary, 0, len(prev))
					for _, v := range prev {
						if !removed[v.ID] {
							kept = append(kept, v)
						}
					}
					videosSig.Set(kept)
					if len(kept) == 0 {
						managingSig.Set(false)
					}
				}
				selectedIDs.Set(map[string]bool{})
				if firstErr != nil {
					noticeSig.Set(a.formatUserErrorPeek(firstErr))
				}
			})
		}()
	}

	// 挂载后拉取详情（通过 postUI 调度避免在视图体同步写信号）
	a.postUI(loadDetail)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 28), s.Gap(14)).Children(func() {
		// 顶部标题与操作栏（整理 + 编辑）
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Text(nameSig).Style(stPageTitle, s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return len(videosSig.Get()) > 0 }, func() {
					renderTonalBtn(
						func() string {
							if managingSig.Get() {
								return a.tr("common_done")
							}
							return a.tr("playlist_manage")
						},
						icons.Edit(),
						func() {
							next := !managingSig.Peek()
							managingSig.Set(next)
							if !next {
								selectedIDs.Set(map[string]bool{})
							}
						},
					)
				})
				renderTonalBtn(a.trBind("playlist_edit"), icons.Settings(), openEditDialog)
			})
		})

		// 整理模式批量操作条（全选 / 取消选择 / 移出 N 部）
		ui.Show(func() bool { return managingSig.Get() && len(videosSig.Get()) > 0 }, func() {
			ui.Row().Style(
				stCard, s.Width(s.Fill), s.Padding(12, 16), s.Radius(16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					renderTonalBtn(
						func() string {
							vids := videosSig.Get()
							sel := selectedIDs.Get()
							if len(vids) > 0 && len(sel) == len(vids) {
								return a.tr("playlist_unselect_all")
							}
							return a.tr("playlist_select_all")
						},
						nil,
						func() {
							vids := videosSig.Peek()
							sel := selectedIDs.Peek()
							if len(vids) > 0 && len(sel) == len(vids) {
								selectedIDs.Set(map[string]bool{})
								return
							}
							all := make(map[string]bool, len(vids))
							for _, v := range vids {
								all[v.ID] = true
							}
							selectedIDs.Set(all)
						},
						s.Height(32),
					)
					renderTonalBtn(
						a.trBind("playlist_deselect"),
						icons.Close(),
						func() { selectedIDs.Set(map[string]bool{}) },
						s.Height(32),
					).Disabled(func() bool { return len(selectedIDs.Get()) == 0 || removingSig.Get() })
				})

				renderDangerBtn(
					func() string {
						n := len(selectedIDs.Get())
						if n == 0 {
							return a.tr("playlist_remove")
						}
						return a.tr("playlist_remove_n", n)
					},
					icons.Delete(),
					func() {
						sel := selectedIDs.Peek()
						if len(sel) == 0 {
							return
						}
						ids := make([]string, 0, len(sel))
						for id, ok := range sel {
							if ok {
								ids = append(ids, id)
							}
						}
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("playlist_remove_dialog_title"),
							Description:  fmt.Sprintf("%s (%d)", nameSig.Peek(), len(ids)),
							ConfirmLabel: a.trPeek("playlist_remove_action"),
							IsDanger:     true,
							OnConfirm:    func() { removeSelected(ids) },
						})
					},
					s.Height(32),
				).Disabled(func() bool { return len(selectedIDs.Get()) == 0 || removingSig.Get() })
			})
		})

		ui.Show(func() bool { return noticeSig.Get() != "" }, func() {
			ui.Text(noticeSig).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
		})

		// 片单内影片网格
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(loadingSig, func() {
				renderLoadingState(a.loadingTextBind())
			}, func() {
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					renderErrorState(errSig.Get, a.trBind("common_retry"), loadDetail)
				}, func() {
					ui.Show(func() bool { return len(videosSig.Get()) == 0 }, func() {
						renderEmptyState(icons.PlaylistPlay(), a.trBind("playlist_empty_title"), a.trBind("playlist_empty_subtitle"), nil, nil)
					}, func() {
						playlistMetricsMemo := ui.NewMemo(func() gridMetrics {
							return calcVideoGridMetrics(a.contentWidth(28), a.settings.Get().SingleColumnVideos, false, true)
						})
						ui.DynamicOn(playlistMetricsMemo.Get, func(m gridMetrics) {
							ui.GridView(videosSig, func(v contract.VideoSummary) string { return v.ID + "|" + v.PageURL }, func(v contract.VideoSummary, _ ui.ListRow) {
								vid := v
								toggleSelect := func() {
									prev := selectedIDs.Peek()
									next := make(map[string]bool, len(prev)+1)
									for k, ok := range prev {
										if ok {
											next[k] = true
										}
									}
									if next[vid.ID] {
										delete(next, vid.ID)
									} else {
										next[vid.ID] = true
									}
									selectedIDs.Set(next)
								}

								ui.Column().Style(
									stMediaCard,
									s.Width(s.Fill), s.Height(s.Fill),
									s.Dynamic(func() s.Attr {
										if managingSig.Get() && selectedIDs.Get()[vid.ID] {
											return s.Background(s.Palette.Selection)
										}
										return s.Of()
									}),
								).OnClick(func() {
									if managingSig.Peek() {
										toggleSelect()
										return
									}
									a.pushRoute(Route{
										Kind:     RouteVideoDetail,
										SourceID: string(contract.VideoSourceMissAV),
										ItemID:   vid.ID,
										Title:    vid.Title,
									})
								}).Children(func() {
									proxyURL := ""
									if vid.ThumbnailURL != "" && a.eng != nil {
										proxyURL = a.eng.ImageProxyURL(vid.ThumbnailURL, "https://missav.ws", "missav")
									}
									ov := coverOverlaySpec{BottomRightBadge: strings.TrimSpace(vid.Duration)}
									if len(vid.Badges) > 0 {
										ov.BottomLeftBadge = firstVideoBadge(vid.Badges[0])
										ov.BottomLeftBg = videoBadgeBgColor(ov.BottomLeftBadge)
									}
									a.renderCoverWithOverlays(proxyURL, 384, 0, m.CoverH, icons.Movie(), ov)
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
										ui.Text(vid.Title).Tooltip(vid.Title).Style(
											s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
											s.LineHeight(1.35), s.MaxLines(2), s.Grow(1), s.MinWidth(0),
										)
										ui.Show(managingSig, func() {
											ui.Box().Style(
												s.Width(20), s.Height(20), s.Radius(10),
												s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
												s.Dynamic(func() s.Attr {
													if selectedIDs.Get()[vid.ID] {
														return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
													}
													return s.Background(s.Palette.SurfaceHover)
												}),
											).Children(func() {
												ui.Show(func() bool { return selectedIDs.Get()[vid.ID] }, func() {
													ui.Icon(icons.Check()).Style(s.Width(13), s.Height(13))
												})
											})
										})
									})
								})
							}).CellSize(m.MinW, m.CellH).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
						})
					})
				})
			})
		})
	})

	// 编辑片单对话框（无边框色调凹陷表单区：名称 + 描述 + 公开性 + 底部破坏性删除）
	ui.Dialog(editOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(460), s.MaxWidth(s.Percent(92)))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.trBind("playlist_edit")).Style(stCardTitle)
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() {
				if !editSaving.Peek() {
					editOpen.Set(false)
				}
			})
		})

		ui.Show(editLoading, func() {
			renderLoadingState(a.loadingTextBind())
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
					ui.Text(a.trBind("playlist_name")).Style(stSectionTitle)
					ui.TextInput(editName).Placeholder(a.trBind("playlist_name")).Style(stInput, s.Width(s.Fill))

					ui.Text(a.trBind("playlist_description")).Style(stSectionTitle)
					ui.TextInput(editDesc).Placeholder(a.trBind("playlist_description")).Style(stInput, s.Width(s.Fill))

					ui.Box().Style(stDivider)

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(a.trBind("playlists_public")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
						renderM3Switch(editPublic.Get, a.trBind("playlists_public"), func() {
							if !editSaving.Peek() {
								editPublic.Set(!editPublic.Peek())
							}
						})
					})
				})

				ui.Show(func() bool { return editErr.Get() != "" }, func() {
					ui.Text(editErr).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
					renderDangerBtn(a.trBind("playlist_delete_action"), icons.Delete(), func() {
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("playlist_delete_dialog_title"),
							Description:  a.trPeek("playlist_delete_dialog_body"),
							ConfirmLabel: a.trPeek("playlist_delete_action"),
							IsDanger:     true,
							OnConfirm: func() {
								editSaving.Set(true)
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
									defer cancel()
									err := a.eng.Missav.WithAuthRetry(ctx, func() error {
										return a.eng.Missav.DeletePlaylist(ctx, playlistID)
									})
									a.postUI(func() {
										editSaving.Set(false)
										if err != nil {
											editErr.Set(a.formatUserErrorPeek(err))
											return
										}
										editOpen.Set(false)
										a.bumpPlaylists()
										a.popRoute()
									})
								}()
							},
						})
					}).Disabled(editSaving.Get)

					ui.Row().Style(s.Gap(8)).Children(func() {
						renderTonalBtn(a.trBind("common_cancel"), nil, func() {
							if !editSaving.Peek() {
								editOpen.Set(false)
							}
						}).Disabled(editSaving.Get)
						renderPrimaryBtn(
							func() string {
								if editSaving.Get() {
									return a.tr("playlist_saving")
								}
								return a.tr("playlist_save")
							},
							nil,
							func() {
								nm := strings.TrimSpace(editName.Peek())
								if nm == "" || editSaving.Peek() {
									return
								}
								editSaving.Set(true)
								editErr.Set("")
								desc := editDesc.Peek()
								pub := editPublic.Peek()
								go func() {
									err := a.eng.Missav.WithAuthRetry(reqCtx, func() error {
										return a.eng.Missav.UpdatePlaylist(reqCtx, playlistID, nm, desc, pub)
									})
									a.postUI(func() {
										editSaving.Set(false)
										if err != nil {
											editErr.Set(a.formatUserErrorPeek(err))
											return
										}
										nameSig.Set(nm)
										a.bumpPlaylists()
										editOpen.Set(false)
									})
								}()
							},
						).Disabled(editSaving.Get)
					})
				})
			})
		})
	})
}

// =============================================================================
// 3. 漫画库（对齐 ComicLibraryScreen.kt：收藏 / 阅读历史双页签 + 按源站筛选 + 列数设置）
// =============================================================================

func (a *App) renderComicLibraryView() {
	tabSig := ui.NewSignal(0) // 0: favorites (default) | 1: history
	sourceFilter := ui.NewSignal("")
	settingsOpen := ui.NewSignal(false)

	favsMemo := ui.NewMemoFunc(func() []contract.ComicFavoriteEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListComicFavorites()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.ComicFavoriteEntry) bool { return false })

	histMemo := ui.NewMemoFunc(func() []contract.ComicHistoryEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListComicHistory()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.ComicHistoryEntry) bool { return false })

	sourcesMemo := ui.NewMemoFunc(func() []sourceFilterOption {
		seen := make(map[string]struct{}, 8)
		out := make([]sourceFilterOption, 0, 8)
		if tabSig.Get() == 0 {
			for _, e := range favsMemo.Get() {
				if _, ok := seen[e.Source]; ok {
					continue
				}
				seen[e.Source] = struct{}{}
				out = append(out, sourceFilterOption{ID: e.Source, Label: domainBadgeText("comics", e.Source)})
			}
		} else {
			for _, e := range histMemo.Get() {
				if _, ok := seen[e.Source]; ok {
					continue
				}
				seen[e.Source] = struct{}{}
				out = append(out, sourceFilterOption{ID: e.Source, Label: domainBadgeText("comics", e.Source)})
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

	activeSrc := ui.NewMemo(func() string {
		sel := sourceFilter.Get()
		for _, opt := range sourcesMemo.Get() {
			if opt.ID == sel {
				return sel
			}
		}
		return ""
	})

	cardsMemo := ui.NewMemoFunc(func() []libraryRowItem {
		src := activeSrc.Get()
		if tabSig.Get() == 0 {
			favs := favsMemo.Get()
			out := make([]libraryRowItem, 0, len(favs))
			for _, e := range favs {
				if src != "" && e.Source != src {
					continue
				}
				label := domainBadgeText("comics", e.Source)
				out = append(out, libraryRowItem{
					Key:         "cf:" + e.Source + ":" + e.MangaID,
					Domain:      "comics",
					SourceID:    e.Source,
					SourceLabel: label,
					ItemID:      e.MangaID,
					Title:       e.Title,
					Subtitle:    label,
					CoverURL:    e.CoverURL,
					Referer:     e.CoverReferer,
					UpdatedAt:   e.UpdatedAt,
					IsFavorite:  true,
				})
			}
			return out
		}
		entries := histMemo.Get()
		out := make([]libraryRowItem, 0, len(entries))
		for _, e := range entries {
			if src != "" && e.Source != src {
				continue
			}
			label := domainBadgeText("comics", e.Source)
			sub := fmt.Sprintf("%s · %s · P%d", label, e.ChapterTitle, e.Page+1)
			out = append(out, libraryRowItem{
				Key:         "ch:" + e.Source + ":" + e.MangaID,
				Domain:      "comics",
				SourceID:    e.Source,
				SourceLabel: label,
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
		return out
	}, func(_, _ []libraryRowItem) bool { return false })

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				renderSegmentTab(a.trBind("comic_favorites_tab"), func() bool { return tabSig.Get() == 0 }, func() {
					tabSig.Set(0)
					sourceFilter.Set("")
				})
				renderSegmentTab(a.trBind("comic_reading_history_tab"), func() bool { return tabSig.Get() == 1 }, func() {
					tabSig.Set(1)
					sourceFilter.Set("")
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
				ui.Show(func() bool { return tabSig.Get() == 1 && len(histMemo.Get()) > 0 }, func() {
					renderTonalBtn(a.trBind("common_clear"), icons.Delete(), func() {
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("common_clear"),
							Description:  a.trPeek("comic_reading_history_tab"),
							ConfirmLabel: a.trPeek("common_clear"),
							IsDanger:     true,
							OnConfirm: func() {
								if a.eng != nil && a.eng.Store != nil {
									_ = a.eng.Store.ClearComicHistory()
									a.bumpLibrary()
								}
							},
						})
					})
				})
				renderIconBtn(
					icons.Settings(), 19,
					a.trBind("settings_comic"), a.trBind("settings_comic"),
					func() { settingsOpen.Set(true) },
				)
			})
		})

		ui.Show(func() bool { return len(sourcesMemo.Get()) > 0 }, func() {
			ui.Row().Style(stHorizontalSubStrip).Children(func() {
				renderSegmentTab(
					a.trBind("list_filter_all"),
					func() bool { return activeSrc.Get() == "" },
					func() { sourceFilter.Set("") },
					s.Height(28), s.Padding(0, 11),
				)
				ui.For(sourcesMemo, func(opt sourceFilterOption) string { return opt.ID }, func(opt sourceFilterOption) {
					renderSegmentTab(
						opt.Label,
						func() bool { return activeSrc.Get() == opt.ID },
						func() { sourceFilter.Set(opt.ID) },
						s.Height(28), s.Padding(0, 11),
					)
				})
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(cardsMemo.Get()) == 0 }, func() {
				renderEmptyState(
					icons.AutoStories(),
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_title")
						}
						return a.tr("comic_history_empty_title")
					},
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_subtitle")
						}
						return a.tr("comic_history_empty_subtitle")
					},
					nil, nil,
				)
			}, func() {
				ui.DynamicOn(func() int { return a.settings.Get().ComicColumns }, func(cols int) {
					a.renderPosterOrEditorialLibraryGrid(cardsMemo, cols)
				})
			})
		})
	})

	// 漫画库列数设置右侧浮层抽屉
	renderSideDrawer(settingsOpen, 380, a.trBind("settings_comic"), func() {
		ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
			ui.Text(a.trBind("settings_comic_columns")).Style(stSectionTitle)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for _, cols := range []int{1, 2, 3} {
					cols := cols
					renderTonalOption(
						func() string { return a.localizedColumnLabel(cols) },
						func() bool { return a.settings.Get().ComicColumns == cols },
						func() {
							a.updateSettings(func(st *store.AppSettings) { st.ComicColumns = cols })
							settingsOpen.Set(false)
						},
					)
				}
			})
		})
	})
}

// =============================================================================
// 4. 小说库（对齐 NovelHistoryScreen.kt：收藏 / 阅读历史双页签 + 按源站筛选 + 列数设置）
// =============================================================================

func (a *App) renderNovelLibraryView() {
	tabSig := ui.NewSignal(0) // 0: favorites (default) | 1: history
	sourceFilter := ui.NewSignal("")
	settingsOpen := ui.NewSignal(false)

	favsMemo := ui.NewMemoFunc(func() []contract.NovelFavoriteEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListNovelFavorites()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.NovelFavoriteEntry) bool { return false })

	histMemo := ui.NewMemoFunc(func() []contract.NovelHistoryEntry {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListNovelHistory()
		if err != nil {
			return nil
		}
		return list
	}, func(_, _ []contract.NovelHistoryEntry) bool { return false })

	sourcesMemo := ui.NewMemoFunc(func() []sourceFilterOption {
		seen := make(map[string]struct{}, 8)
		out := make([]sourceFilterOption, 0, 8)
		if tabSig.Get() == 0 {
			for _, e := range favsMemo.Get() {
				if _, ok := seen[e.Source]; ok {
					continue
				}
				seen[e.Source] = struct{}{}
				out = append(out, sourceFilterOption{ID: e.Source, Label: domainBadgeText("novels", e.Source)})
			}
		} else {
			for _, e := range histMemo.Get() {
				if _, ok := seen[e.Source]; ok {
					continue
				}
				seen[e.Source] = struct{}{}
				out = append(out, sourceFilterOption{ID: e.Source, Label: domainBadgeText("novels", e.Source)})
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

	activeSrc := ui.NewMemo(func() string {
		sel := sourceFilter.Get()
		for _, opt := range sourcesMemo.Get() {
			if opt.ID == sel {
				return sel
			}
		}
		return ""
	})

	cardsMemo := ui.NewMemoFunc(func() []libraryRowItem {
		src := activeSrc.Get()
		if tabSig.Get() == 0 {
			favs := favsMemo.Get()
			out := make([]libraryRowItem, 0, len(favs))
			for _, e := range favs {
				if src != "" && e.Source != src {
					continue
				}
				label := domainBadgeText("novels", e.Source)
				out = append(out, libraryRowItem{
					Key:         "nf:" + e.Source + ":" + e.NovelID,
					Domain:      "novels",
					SourceID:    e.Source,
					SourceLabel: label,
					ItemID:      e.NovelID,
					Title:       e.Title,
					Subtitle:    label,
					CoverURL:    e.CoverURL,
					Referer:     e.CoverReferer,
					UpdatedAt:   e.UpdatedAt,
					IsFavorite:  true,
				})
			}
			return out
		}
		entries := histMemo.Get()
		out := make([]libraryRowItem, 0, len(entries))
		for _, e := range entries {
			if src != "" && e.Source != src {
				continue
			}
			label := domainBadgeText("novels", e.Source)
			sub := label
			if strings.TrimSpace(e.ChapterTitle) != "" {
				sub = label + " · " + e.ChapterTitle
			}
			out = append(out, libraryRowItem{
				Key:         "nh:" + e.Source + ":" + e.NovelID,
				Domain:      "novels",
				SourceID:    e.Source,
				SourceLabel: label,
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
		return out
	}, func(_, _ []libraryRowItem) bool { return false })

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				renderSegmentTab(a.trBind("comic_favorites_tab"), func() bool { return tabSig.Get() == 0 }, func() {
					tabSig.Set(0)
					sourceFilter.Set("")
				})
				renderSegmentTab(a.trBind("comic_reading_history_tab"), func() bool { return tabSig.Get() == 1 }, func() {
					tabSig.Set(1)
					sourceFilter.Set("")
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
				ui.Show(func() bool { return tabSig.Get() == 1 && len(histMemo.Get()) > 0 }, func() {
					renderTonalBtn(a.trBind("common_clear"), icons.Delete(), func() {
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("common_clear"),
							Description:  a.trPeek("comic_reading_history_tab"),
							ConfirmLabel: a.trPeek("common_clear"),
							IsDanger:     true,
							OnConfirm: func() {
								if a.eng != nil && a.eng.Store != nil {
									_ = a.eng.Store.ClearNovelHistory()
									a.bumpLibrary()
								}
							},
						})
					})
				})
				renderIconBtn(
					icons.Settings(), 19,
					a.trBind("settings_novel"), a.trBind("settings_novel"),
					func() { settingsOpen.Set(true) },
				)
			})
		})

		ui.Show(func() bool { return len(sourcesMemo.Get()) > 0 }, func() {
			ui.Row().Style(stHorizontalSubStrip).Children(func() {
				renderSegmentTab(
					a.trBind("list_filter_all"),
					func() bool { return activeSrc.Get() == "" },
					func() { sourceFilter.Set("") },
					s.Height(28), s.Padding(0, 11),
				)
				ui.For(sourcesMemo, func(opt sourceFilterOption) string { return opt.ID }, func(opt sourceFilterOption) {
					renderSegmentTab(
						opt.Label,
						func() bool { return activeSrc.Get() == opt.ID },
						func() { sourceFilter.Set(opt.ID) },
						s.Height(28), s.Padding(0, 11),
					)
				})
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(cardsMemo.Get()) == 0 }, func() {
				renderEmptyState(
					icons.MenuBook(),
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_title")
						}
						return a.tr("novel_history_empty_title")
					},
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_subtitle")
						}
						return a.tr("novel_history_empty_subtitle")
					},
					nil, nil,
				)
			}, func() {
				ui.DynamicOn(func() int { return a.settings.Get().NovelColumns }, func(cols int) {
					a.renderPosterOrEditorialLibraryGrid(cardsMemo, cols)
				})
			})
		})
	})

	// 小说库列数设置右侧浮层抽屉
	renderSideDrawer(settingsOpen, 380, a.trBind("settings_novel"), func() {
		ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
			ui.Text(a.trBind("settings_comic_columns")).Style(stSectionTitle)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for _, cols := range []int{1, 2, 3} {
					cols := cols
					renderTonalOption(
						func() string { return a.localizedColumnLabel(cols) },
						func() bool { return a.settings.Get().NovelColumns == cols },
						func() {
							a.updateSettings(func(st *store.AppSettings) { st.NovelColumns = cols })
							settingsOpen.Set(false)
						},
					)
				}
			})
		})
	})
}

// renderPosterOrEditorialLibraryGrid 按本域列数偏好（1 详情卡 / 2 舒适 / 3 紧凑）渲染漫画或小说库网格。
func (a *App) renderPosterOrEditorialLibraryGrid(items *ui.Memo[[]libraryRowItem], cols int) {
	if cols == 1 {
		ui.GridView(items, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
			ui.Row().Style(
				stInteractiveCard,
				s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14), s.Gap(14), s.Align(s.Center),
			).OnClick(func() {
				a.openLibraryItem(it)
			}).Children(func() {
				proxyURL := ""
				if it.CoverURL != "" && a.eng != nil {
					proxyURL = a.eng.ImageProxyURL(it.CoverURL, it.Referer, it.SourceID)
				}
				a.renderCoverBitmap(proxyURL, 200, 68, 96, domainIcon(it.Domain))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Text(it.Title).Tooltip(it.Title).Style(s.Width(s.Fill), s.FontSize(14.5), s.FontWeight(s.Semibold), s.LineHeight(1.35), s.MaxLines(2))
					if it.Subtitle != "" {
						ui.Text(it.Subtitle).Style(stMuted, s.FontSize(12), s.Width(s.Fill), s.SingleLine(true))
					}
					if it.UpdatedAt > 0 {
						ui.Text(formatRelativeDate(it.UpdatedAt)).Style(stMuted, s.FontSize(11.5))
					}
				})
				ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
			})
		}).CellSize(380, 124).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
		return
	}

	metricsMemo := ui.NewMemo(func() gridMetrics {
		return calcPosterGridMetrics(a.contentWidth(24), cols)
	})
	ui.DynamicOn(metricsMemo.Get, func(m gridMetrics) {
		ui.GridView(items, func(it libraryRowItem) string { return it.Key }, func(it libraryRowItem, _ ui.ListRow) {
			a.renderUnifiedLibraryCardWithHeight(it, false, m.CoverH, func() bool { return false })
		}).CellSize(m.MinW, m.CellH).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
	})
}

// =============================================================================
// 5. 诗文库（对齐 LiteratureLibraryScreen.kt：收藏 / 阅读历史双页签 + 文库包管理）
// =============================================================================

type litLibraryCard struct {
	ID        string
	Title     string
	Author    string
	Kind      contract.LiteratureKind
	UpdatedAt int64
}

func (a *App) renderLiteratureLibraryView() {
	tabSig := ui.NewSignal(0) // 0: favorites | 1: history

	favSetMemo := ui.NewMemoFunc(func() map[string]bool {
		_ = a.libVer.Get()
		_ = a.litFavSetVer.Get()
		out := make(map[string]bool)
		if a.eng == nil || a.eng.Store == nil {
			return out
		}
		if ids, err := a.eng.Store.ListLiteratureFavorites(); err == nil {
			for _, id := range ids {
				out[id] = true
			}
		}
		return out
	}, func(_, _ map[string]bool) bool { return false })

	favCardsMemo := ui.NewMemoFunc(func() []litLibraryCard {
		_ = a.libVer.Get()
		_ = a.litFavSetVer.Get()
		metaMap := a.litFavMeta.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		ids, err := a.eng.Store.ListLiteratureFavorites()
		if err != nil {
			return nil
		}
		out := make([]litLibraryCard, 0, len(ids))
		var missing []string
		for _, id := range ids {
			card := litLibraryCard{ID: id, Title: id, Kind: contract.LiteratureKindPoem}
			if meta, ok := metaMap[id]; ok {
				card.Title = meta.Title
				card.Author = meta.Author
				card.Kind = meta.Kind
			} else {
				missing = append(missing, id)
			}
			out = append(out, card)
		}
		if len(missing) > 0 {
			a.ensureLitFavMetaLoaded(missing)
		}
		return out
	}, func(_, _ []litLibraryCard) bool { return false })

	histCardsMemo := ui.NewMemoFunc(func() []litLibraryCard {
		_ = a.libVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return nil
		}
		list, err := a.eng.Store.ListLiteratureHistory()
		if err != nil {
			return nil
		}
		out := make([]litLibraryCard, 0, len(list))
		for _, e := range list {
			out = append(out, litLibraryCard{
				ID:        e.ID,
				Title:     e.Title,
				Author:    e.Author,
				Kind:      e.Kind,
				UpdatedAt: e.UpdatedAt,
			})
		}
		return out
	}, func(_, _ []litLibraryCard) bool { return false })

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				renderSegmentTab(a.trBind("literature_favorites_tab"), func() bool { return tabSig.Get() == 0 }, func() { tabSig.Set(0) })
				renderSegmentTab(a.trBind("literature_history_tab"), func() bool { return tabSig.Get() == 1 }, func() { tabSig.Set(1) })
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
				ui.Show(func() bool { return tabSig.Get() == 1 && len(histCardsMemo.Get()) > 0 }, func() {
					renderTonalBtn(a.trBind("common_clear"), icons.Delete(), func() {
						a.openConfirm(ConfirmSpec{
							Title:        a.trPeek("common_clear"),
							Description:  a.trPeek("literature_history_tab"),
							ConfirmLabel: a.trPeek("common_clear"),
							IsDanger:     true,
							OnConfirm: func() {
								if a.eng != nil && a.eng.Store != nil {
									_ = a.eng.Store.ClearLiteratureHistory()
									a.bumpLibrary()
								}
							},
						})
					})
				})
				renderIconBtn(
					icons.Settings(), 19,
					a.trBind("settings_literature"), a.trBind("settings_literature"),
					func() {
						if a.eng != nil && a.eng.PackManager != nil {
							a.litPackStatus.Set(a.eng.PackManager.Status())
						}
						a.packModalOpen.Set(true)
					},
				)
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			currentCards := ui.NewMemoFunc(func() []litLibraryCard {
				if tabSig.Get() == 0 {
					return favCardsMemo.Get()
				}
				return histCardsMemo.Get()
			}, func(_, _ []litLibraryCard) bool { return false })

			ui.Show(func() bool { return len(currentCards.Get()) == 0 }, func() {
				renderEmptyState(
					icons.MenuBook(),
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_title")
						}
						return a.tr("literature_history_empty_title")
					},
					func() string {
						if tabSig.Get() == 0 {
							return a.tr("comic_favorites_empty_subtitle")
						}
						return a.tr("literature_history_empty_subtitle")
					},
					nil, nil,
				)
			}, func() {
				ui.GridView(currentCards, func(c litLibraryCard) string { return c.ID }, func(c litLibraryCard, _ ui.ListRow) {
					card := c
					ui.Row().Style(
						stInteractiveCard,
						s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 18), s.Gap(12), s.Align(s.Center),
					).OnClick(func() {
						a.litSelectedID.Set(card.ID)
						a.pushRoute(Route{Kind: RouteLiterature, ItemID: card.ID, Title: card.Title})
						a.loadLiteratureWorkAsync(card.ID)
					}).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(card.Title).Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.Shrink(1))
								ui.Text(func() string { return a.literatureKindLabel(card.Kind) }).Style(stBadge)
							})
							if card.Author != "" {
								ui.Text(card.Author).Style(stMuted, s.FontSize(12), s.SingleLine(true))
							}
						})
						renderIconBtn(
							func() *ui.SVG {
								if favSetMemo.Get()[card.ID] {
									return icons.Favorite()
								}
								return icons.FavoriteBorder()
							},
							18,
							a.trBind("literature_favorites_tab"),
							a.trBind("literature_favorites_tab"),
							func() {
								if a.eng != nil && a.eng.Store != nil {
									_, _ = a.eng.Store.ToggleLiteratureFavorite(card.ID)
									a.litFavSetVer.Set(a.litFavSetVer.Peek() + 1)
									a.bumpLibrary()
								}
							},
							s.TextColor(func() s.Color {
								if favSetMemo.Get()[card.ID] {
									return s.Palette.Accent
								}
								return s.Palette.TextMuted
							}),
						)
					})
				}).CellSize(300, 86).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
			})
		})
	})
}
