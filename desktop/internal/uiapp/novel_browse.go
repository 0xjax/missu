package uiapp

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type novelBrowseCard struct {
	Key    string
	Source contract.NovelSourceID
	Item   contract.NovelSummary
}

type novelAggGroup struct {
	Source  contract.NovelSourceMeta
	Items   []novelBrowseCard
	Loading bool
	Err     string
}

// 详情页（小说/漫画共用）无边框静态样式包：收藏图标按钮与多列紧凑章节网格单元。
var (
	stDetailHeroBanner = s.Of(
		s.Width(s.Fill),
		s.Padding(18),
		s.Gap(14),
		s.Radius(18),
		s.Background(s.Palette.Selection),
		s.BorderWidth(0),
		s.Align(s.Start),
	)

	stDetailFavBase = s.Of(
		s.Width(40),
		s.Height(40),
		s.Padding(0),
		s.Radius(20),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
	)

	stDetailFavSaved = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	stDetailFavUnsaved = s.Of(
		s.Background(s.Palette.SurfaceHover),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	stChapterCellBase = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(0, 12),
		s.Gap(8),
		s.Radius(10),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Overflow(s.Clip),
	)

	stChapterCellNormal = s.Of(
		s.Background(s.Palette.Surface),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	stChapterCellActive = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)
)

// renderNovelBrowseView 渲染固定七源小说二级浏览页（顶栏切源 + L4 分类条 + 单源/全源搜索 + Tune 筛选与列数 + 虚拟化 GridView）。
func (a *App) renderNovelBrowseView(curRoute Route) {
	sources := contract.AllNovelSources
	initSource := sources[0].ID
	if a.eng != nil && a.eng.Store != nil {
		if saved, err := a.eng.Store.GetNovelSource(); err == nil && saved != "" {
			if _, ok := contract.NovelSourceByID(contract.NovelSourceID(saved)); ok {
				initSource = contract.NovelSourceID(saved)
			}
		}
	}
	initQuery := curRoute.Query

	loadNovelFeed := func(src contract.NovelSourceID) contract.NovelFeed {
		if a.eng != nil && a.eng.Store != nil {
			if raw, ok, err := a.eng.Store.GetKV(store.NamespaceNovelSource, "feed_"+string(src)); err == nil && ok {
				switch contract.NovelFeed(raw) {
				case contract.NovelFeedPopular, contract.NovelFeedLatest:
					return contract.NovelFeed(raw)
				}
			}
		}
		return contract.NovelFeedPopular
	}
	persistNovelFeed := func(src contract.NovelSourceID, feed contract.NovelFeed) {
		if a.eng != nil && a.eng.Store != nil {
			_ = a.eng.Store.SetKV(store.NamespaceNovelSource, "feed_"+string(src), string(feed))
		}
	}
	loadNovelFilters := func(src contract.NovelSourceID) map[string]string {
		if a.eng == nil || a.eng.Store == nil {
			return map[string]string{}
		}
		var raw map[string]string
		if ok, err := a.eng.Store.GetJSON(store.NamespaceNovelSource, "filters_"+string(src), &raw); err == nil && ok && raw != nil {
			clean := make(map[string]string, len(raw))
			for k, v := range raw {
				if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
					clean[k] = v
				}
			}
			return clean
		}
		return map[string]string{}
	}
	persistNovelFilters := func(src contract.NovelSourceID, filters map[string]string) {
		if a.eng == nil || a.eng.Store == nil {
			return
		}
		key := "filters_" + string(src)
		clean := make(map[string]string, len(filters))
		for k, v := range filters {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
				clean[k] = v
			}
		}
		if len(clean) == 0 {
			_ = a.eng.Store.DeleteKV(store.NamespaceNovelSource, key)
			return
		}
		_ = a.eng.Store.SetJSON(store.NamespaceNovelSource, key, clean)
	}

	sourceSig := ui.NewSignal(initSource)
	feedSig := ui.NewSignal(loadNovelFeed(initSource))
	filtersSig := ui.NewSignalFunc(loadNovelFilters(initSource), func(_, _ map[string]string) bool { return false })
	filterGroups := ui.NewSignalFunc([]contract.NovelFilterGroup{}, func(_, _ []contract.NovelFilterGroup) bool { return false })

	searchDraft := ui.NewSignal(initQuery)
	searchActive := ui.NewSignal(strings.TrimSpace(initQuery) != "")
	searchAll := ui.NewSignal(false)

	loadRecentNovels := func() []string {
		if a.eng != nil && a.eng.Store != nil {
			if list, err := a.eng.Store.ListSearchHistory("novel"); err == nil {
				return list
			}
		}
		return nil
	}
	recentSearches := ui.NewSignalFunc(loadRecentNovels(), func(_, _ []string) bool { return false })
	recordNovelSearch := func(kw string) {
		if a.eng == nil || a.eng.Store == nil || strings.TrimSpace(kw) == "" {
			return
		}
		_ = a.eng.Store.RecordSearchHistory("novel", kw)
		recentSearches.Set(loadRecentNovels())
	}

	items := ui.NewSignalFunc([]novelBrowseCard{}, func(_, _ []novelBrowseCard) bool { return false })
	aggGroups := ui.NewSignalFunc([]novelAggGroup{}, func(_, _ []novelAggGroup) bool { return false })
	nextPage := ui.NewSignal(0)
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	loadMoreErr := ui.NewSignal("")
	tuneOpen := ui.NewSignal(false)

	rootCtx, cancelRoot := context.WithCancel(context.Background())
	var reqMu sync.Mutex
	var activeCancel context.CancelFunc
	beginRequest := func() context.Context {
		reqMu.Lock()
		prev := activeCancel
		ctx, cancel := context.WithCancel(rootCtx)
		activeCancel = cancel
		reqMu.Unlock()
		if prev != nil {
			prev()
		}
		return ctx
	}
	ui.OnCleanup(func() {
		reqMu.Lock()
		prev := activeCancel
		activeCancel = nil
		reqMu.Unlock()
		if prev != nil {
			prev()
		}
		cancelRoot()
	})

	novelMetricsMemo := ui.NewMemo(func() gridMetrics {
		cols := a.settings.Get().NovelColumns
		if cols == 1 {
			return gridMetrics{Cols: 1, MinW: 440, CoverH: 128, CellH: 160}
		}
		return calcPosterGridMetrics(a.contentWidth(22), cols)
	})

	aggNovelMetricsMemo := ui.NewMemo(func() gridMetrics {
		innerW := a.contentWidth(22) - 36
		if innerW < 280 {
			innerW = 280
		}
		colsPref := a.settings.Get().NovelColumns
		if colsPref < 2 {
			colsPref = 2
		}
		return calcPosterGridMetrics(innerW, colsPref)
	})

	var loadPage func(page int, reset bool)
	pager := newScrollAutoPager(autoPagerOptions{
		RowHeight: func() float32 { return novelMetricsMemo.Get().CellH },
		CanLoadMore: func() bool {
			return nextPage.Get() > 0 && !searchAll.Get() && errMsg.Get() == "" && loadMoreErr.Get() == ""
		},
		IsLoading: loading.Get,
		ItemCount: func() int { return len(items.Get()) },
		OnLoadMore: func() {
			if np := nextPage.Peek(); np > 0 && !loading.Peek() {
				loadPage(np, false)
			}
		},
	})

	loadPage = func(page int, reset bool) {
		if a.eng == nil || a.eng.Novels == nil {
			return
		}
		reqCtx := rootCtx
		if reset {
			reqCtx = beginRequest()
			pager.Reset()
		}
		src := sourceSig.Peek()
		q := strings.TrimSpace(searchDraft.Peek())
		inSearch := searchActive.Peek() && q != ""
		agg := inSearch && searchAll.Peek()

		a.postUI(func() {
			loading.Set(true)
			if reset {
				errMsg.Set("")
				loadMoreErr.Set("")
				nextPage.Set(0)
			} else {
				loadMoreErr.Set("")
			}
		})

		go func() {
			if agg {
				var searchable []contract.NovelSourceMeta
				for _, m := range sources {
					if m.SupportsSearch {
						searchable = append(searchable, m)
					}
				}
				initial := make([]novelAggGroup, len(searchable))
				for i, meta := range searchable {
					initial[i] = novelAggGroup{Source: meta, Loading: true}
				}
				var aggMu sync.Mutex
				res := make([]novelAggGroup, len(searchable))
				copy(res, initial)
				a.postUI(func() {
					loading.Set(false)
					aggGroups.Set(append([]novelAggGroup(nil), res...))
				})
				for i, meta := range searchable {
					go func(idx int, m contract.NovelSourceMeta) {
						g := novelAggGroup{Source: m}
						if api, ok := a.eng.Novels.Get(m.ID); ok {
							pg, err := api.Search(reqCtx, q, 1, nil)
							if err != nil {
								g.Err = a.formatUserErrorPeek(err)
							} else {
								for _, it := range pg.Items {
									g.Items = append(g.Items, novelBrowseCard{Key: string(m.ID) + ":" + it.ID, Source: m.ID, Item: it})
								}
							}
						}
						if reqCtx.Err() != nil {
							return
						}
						aggMu.Lock()
						res[idx] = g
						snap := append([]novelAggGroup(nil), res...)
						aggMu.Unlock()
						a.postUI(func() { aggGroups.Set(snap) })
					}(i, meta)
				}
				return
			}

			api, ok := a.eng.Novels.Get(src)
			if !ok {
				a.postUI(func() {
					loading.Set(false)
					if reset {
						nextPage.Set(0)
						errMsg.Set(a.trPeek("common_load_failed"))
					} else {
						loadMoreErr.Set(a.trPeek("common_load_failed"))
					}
				})
				return
			}
			var (
				pg  *contract.NovelListPage
				err error
			)
			if inSearch {
				pg, err = api.Search(reqCtx, q, page, nil)
			} else {
				pg, err = api.GetNovels(reqCtx, feedSig.Peek(), page, filtersSig.Peek())
			}
			if reqCtx.Err() != nil {
				return
			}
			a.postUI(func() {
				loading.Set(false)
				if err != nil {
					if reset {
						nextPage.Set(0)
						errMsg.Set(a.formatUserErrorPeek(err))
					} else {
						loadMoreErr.Set(a.formatUserErrorPeek(err))
					}
					return
				}
				if len(pg.FilterGroups) > 0 {
					filterGroups.Set(append([]contract.NovelFilterGroup(nil), pg.FilterGroups...))
				}
				mapped := make([]novelBrowseCard, 0, len(pg.Items))
				for _, it := range pg.Items {
					mapped = append(mapped, novelBrowseCard{Key: string(src) + ":" + it.ID, Source: src, Item: it})
				}
				if reset {
					items.Set(dedupNovelCards(nil, mapped))
				} else {
					items.Set(dedupNovelCards(items.Peek(), mapped))
				}
				if pg.NextPage != nil {
					nextPage.Set(*pg.NextPage)
				} else {
					nextPage.Set(0)
				}
			})
		}()
	}

	loadPage(1, true)

	sourceNames := make([]string, len(sources))
	nameToSource := make(map[string]contract.NovelSourceID, len(sources))
	initName := sources[0].DisplayName
	for i, m := range sources {
		sourceNames[i] = m.DisplayName
		nameToSource[m.DisplayName] = m.ID
		if m.ID == initSource {
			initName = m.DisplayName
		}
	}
	selectedSourceName := ui.NewSignal(initName)
	ui.Watch(selectedSourceName.Get, func(name, prev string) {
		if name == prev {
			return
		}
		if id, ok := nameToSource[name]; ok {
			sourceSig.Set(id)
			feedSig.Set(loadNovelFeed(id))
			filtersSig.Set(loadNovelFilters(id))
			filterGroups.Set([]contract.NovelFilterGroup{})
			if a.eng != nil && a.eng.Store != nil {
				_ = a.eng.Store.SetNovelSource(string(id))
			}
			loadPage(1, true)
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 22), s.Gap(12)).Children(func() {
		// 1. 顶部工具栏：七源下拉 + 搜索框 + 范围切换 + 刷新 + Tune + 内容库（统一 36px 高度）
		ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
			ui.Select(selectedSourceName, sourceNames).
				Label(a.trBind("nav_novels")).
				Style(s.Width(176), s.Height(36))

			a.renderSearchFieldWithHistory(
				searchDraft,
				a.trBind("novel_search_placeholder"),
				recentSearches,
				func() {
					q := strings.TrimSpace(searchDraft.Peek())
					if q != "" {
						recordNovelSearch(q)
					}
					searchActive.Set(q != "")
					loadPage(1, true)
				},
				func(kw string) {
					searchDraft.Set(kw)
					recordNovelSearch(kw)
					searchActive.Set(true)
					loadPage(1, true)
				},
				func() {
					if a.eng != nil && a.eng.Store != nil {
						_ = a.eng.Store.ClearSearchHistory("novel")
					}
					recentSearches.Set(nil)
				},
			)

			ui.Show(searchActive, func() {
				renderSegmentTab(
					func() string {
						if searchAll.Get() {
							return a.tr("comic_search_all_sources")
						}
						return a.tr("comic_search_current_source")
					},
					searchAll.Get,
					func() {
						searchAll.Set(!searchAll.Peek())
						loadPage(1, true)
					},
					s.Height(36), s.Radius(18),
				)

				renderIconBtn(
					icons.Close(),
					18,
					a.trBind("search_exit"),
					a.trBind("search_exit"),
					func() {
						searchDraft.Set("")
						searchActive.Set(false)
						searchAll.Set(false)
						loadPage(1, true)
					},
				)
			})

			renderIconBtn(
				icons.Refresh(),
				18,
				a.trBind("playlists_refresh"),
				a.trBind("playlists_refresh"),
				func() { loadPage(1, true) },
			)

			renderTonalBtn(
				a.trBind("video_filter"),
				icons.Tune(),
				func() { tuneOpen.Set(true) },
			)

			renderIconBtn(
				icons.LibraryBooks(),
				18,
				a.trBind("novel_history_title"),
				a.trBind("novel_history_title"),
				func() {
					a.pushRoute(Route{Kind: RouteNovelLibrary})
				},
			)
		})

		// 2. L4 固定单行横向可滚热门 / 最新 + 主筛选条（固定 34px 槽位消除切源 CLS）
		ui.Show(func() bool { return !searchAll.Get() }, func() {
			ui.Row().Style(stHorizontalStrip).Children(func() {
				ui.Show(func() bool {
					if m, ok := contract.NovelSourceByID(sourceSig.Get()); ok {
						return m.SupportsFeeds
					}
					return true
				}, func() {
					renderSegmentTab(
						func() string {
							if sourceSig.Get() == contract.NovelSourceIxdzs {
								return a.tr("novel_feed_monthly")
							}
							return a.tr("comic_popular")
						},
						func() bool { return feedSig.Get() == contract.NovelFeedPopular && !searchActive.Get() },
						func() {
							searchActive.Set(false)
							feedSig.Set(contract.NovelFeedPopular)
							persistNovelFeed(sourceSig.Peek(), contract.NovelFeedPopular)
							loadPage(1, true)
						},
					)
					renderSegmentTab(
						func() string {
							if sourceSig.Get() == contract.NovelSourceBanshanren {
								return a.tr("list_filter_all")
							}
							return a.tr("comic_latest")
						},
						func() bool { return feedSig.Get() == contract.NovelFeedLatest && !searchActive.Get() },
						func() {
							searchActive.Set(false)
							feedSig.Set(contract.NovelFeedLatest)
							persistNovelFeed(sourceSig.Peek(), contract.NovelFeedLatest)
							loadPage(1, true)
						},
					)
				})

				ui.Show(func() bool { return !searchActive.Get() }, func() {
					ui.DynamicOn(func() int { return len(filterGroups.Get()) }, func(n int) {
						if n == 0 {
							return
						}
						groups := filterGroups.Peek()
						primary := groups[0]
						for _, g := range groups {
							if g.ID == "category" {
								primary = g
								break
							}
						}
						for _, opt := range primary.Options {
							opt := opt
							renderSegmentTab(
								opt.Title,
								func() bool {
									cur := filtersSig.Get()[primary.ID]
									if cur == "" {
										cur = primary.Selected
									}
									return cur == opt.ID
								},
								func() {
									next := cloneMap(filtersSig.Peek())
									next[primary.ID] = opt.ID
									filtersSig.Set(next)
									persistNovelFilters(sourceSig.Peek(), next)
									loadPage(1, true)
								},
							)
						}
					})
				})
			})
		})

		// 3. 主体网格
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return errMsg.Get() != "" }, func() {
				renderErrorState(errMsg.Get, a.trBind("common_retry"), func() { loadPage(1, true) })
			}, func() {
				ui.Show(func() bool { return searchActive.Get() && searchAll.Get() }, func() {
					retryAggNovel := func(meta contract.NovelSourceMeta) {
						q := strings.TrimSpace(searchDraft.Peek())
						if q == "" {
							return
						}
						cur := append([]novelAggGroup(nil), aggGroups.Peek()...)
						idx := -1
						for i := range cur {
							if cur[i].Source.ID == meta.ID {
								cur[i].Loading = true
								cur[i].Err = ""
								idx = i
								break
							}
						}
						if idx < 0 {
							return
						}
						aggGroups.Set(cur)
						go func() {
							g := novelAggGroup{Source: meta}
							if api, ok := a.eng.Novels.Get(meta.ID); ok {
								pg, err := api.Search(rootCtx, q, 1, nil)
								if err != nil {
									g.Err = a.formatUserErrorPeek(err)
								} else {
									for _, it := range pg.Items {
										g.Items = append(g.Items, novelBrowseCard{Key: string(meta.ID) + ":" + it.ID, Source: meta.ID, Item: it})
									}
								}
							}
							if rootCtx.Err() != nil {
								return
							}
							a.postUI(func() {
								next := append([]novelAggGroup(nil), aggGroups.Peek()...)
								if idx < len(next) {
									next[idx] = g
									aggGroups.Set(next)
								}
							})
						}()
					}

					ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
							ui.For(aggGroups, func(g novelAggGroup) string {
								return fmt.Sprintf("%s|%v|%d|%s", g.Source.ID, g.Loading, len(g.Items), g.Err)
							}, func(g novelAggGroup) {
								grp := g
								ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
											ui.Text(grp.Source.DisplayName).Style(stCardTitle)
											if grp.Loading {
												ui.Spinner().Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
											} else {
												ui.Text(fmt.Sprintf("%d", len(grp.Items))).Style(stBadge)
											}
										})
										if !grp.Loading && len(grp.Items) > 0 {
											renderTonalBtn(a.trBind("comic_search_view_all"), icons.ChevronRight(), func() {
												searchAll.Set(false)
												selectedSourceName.Set(grp.Source.DisplayName)
											}, s.Height(28), s.Padding(0, 10))
										}
									})
									if grp.Loading {
										ui.Text(a.loadingTextBind()).Style(stMuted)
									} else if grp.Err != "" {
										ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
											ui.Text(grp.Err).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger), s.Grow(1))
											renderTonalBtn(a.trBind("common_retry"), icons.Refresh(), func() {
												retryAggNovel(grp.Source)
											}, s.Height(28), s.Padding(0, 10))
										})
									} else if len(grp.Items) == 0 {
										ui.Text(a.trBind("novel_empty")).Style(stMuted)
									} else {
										ui.DynamicOn(aggNovelMetricsMemo.Get, func(m gridMetrics) {
											ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
												limit := min(len(grp.Items), m.Cols)
												for i := 0; i < limit; i++ {
													card := grp.Items[i]
													ui.Box().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Height(m.CellH)).Children(func() {
														a.renderNovelCardWithHeight(card, false, 0, m.CoverH)
													})
												}
												for i := limit; i < m.Cols; i++ {
													ui.Box().Style(s.Basis(0), s.Grow(1), s.MinWidth(0))
												}
											})
										})
									}
								})
							})
						})
					})
				}, func() {
					ui.Show(func() bool { return len(items.Get()) == 0 && loading.Get() }, func() {
						renderLoadingState(a.loadingTextBind())
					}, func() {
						ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
							renderEmptyState(icons.MenuBook(), a.trBind("novel_empty"), nil, a.trBind("common_retry"), func() { loadPage(1, true) })
						}, func() {
							ui.DynamicOn(novelMetricsMemo.Get, func(m gridMetrics) {
								detailCard := a.settings.Peek().NovelColumns == 1
								ui.GridView(items, func(c novelBrowseCard) string { return c.Key }, func(c novelBrowseCard, _ ui.ListRow) {
									a.renderNovelCardWithHeight(c, detailCard, 0, m.CoverH)
								}).CellSize(m.MinW, m.CellH).TrackScroll(pager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
							})
						})
					})
				})
			})

			// 4. 触底翻页 0-CLS 悬浮状态胶囊
			a.renderAutoPageFooter(
				loading.Get,
				func() bool { return len(items.Get()) > 0 },
				loadMoreErr.Get,
				func() bool { return errMsg.Get() == "" && !searchAll.Get() },
				func() {
					pager.ResetAttempt()
					if np := nextPage.Peek(); np > 0 && !loading.Peek() {
						loadPage(np, false)
					}
				},
			)
		})
	})

	// Tune 右侧抽屉（列数 1/2/3 + 源站细粒度筛选组）
	renderSideDrawer(tuneOpen, 400, a.trBind("toolbar_options"), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			renderSectionHeader(a.trBind("settings_novel_list"), nil, nil)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for _, cols := range []int{1, 2, 3} {
					cols := cols
					renderTonalOption(
						func() string { return a.localizedColumnLabel(cols) },
						func() bool { return a.settings.Get().NovelColumns == cols },
						func() { a.updateSettings(func(st *store.AppSettings) { st.NovelColumns = cols }) },
					)
				}
			})
		})

		ui.DynamicOn(func() int { return len(filterGroups.Get()) }, func(n int) {
			if n == 0 {
				return
			}
			groups := filterGroups.Peek()
			primaryID := groups[0].ID
			for _, g := range groups {
				if g.ID == "category" {
					primaryID = g.ID
					break
				}
			}
			for _, grp := range groups {
				// L4 栏已直出主筛选组，抽屉仅展示其余细粒度筛选避免重复
				if grp.ID == primaryID && len(groups) > 1 {
					continue
				}
				grp := grp
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					renderSectionHeader(func() string { return grp.Title }, nil, nil)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
						for _, opt := range grp.Options {
							opt := opt
							renderTonalOption(
								opt.Title,
								func() bool {
									cur := filtersSig.Get()[grp.ID]
									if cur == "" {
										cur = grp.Selected
									}
									return cur == opt.ID
								},
								func() {
									next := make(map[string]string, len(filtersSig.Peek())+1)
									for k, v := range filtersSig.Peek() {
										next[k] = v
									}
									next[grp.ID] = opt.ID
									filtersSig.Set(next)
									persistNovelFilters(sourceSig.Peek(), next)
									tuneOpen.Set(false)
									loadPage(1, true)
								},
								s.Height(32),
							)
						}
					})
				})
			}
		})
	})
}

func dedupNovelCards(prev, incoming []novelBrowseCard) []novelBrowseCard {
	seen := make(map[string]struct{}, len(prev)+len(incoming))
	out := make([]novelBrowseCard, 0, len(prev)+len(incoming))
	for _, it := range prev {
		if _, dup := seen[it.Key]; dup {
			continue
		}
		seen[it.Key] = struct{}{}
		out = append(out, it)
	}
	for _, it := range incoming {
		if _, dup := seen[it.Key]; dup {
			continue
		}
		seen[it.Key] = struct{}{}
		out = append(out, it)
	}
	return out
}

func (a *App) renderNovelCard(c novelBrowseCard, detailCard bool, fixedW float32) {
	a.renderNovelCardWithHeight(c, detailCard, fixedW, 176)
}

func (a *App) renderNovelCardWithHeight(c novelBrowseCard, detailCard bool, fixedW, coverH float32) {
	proxyURL := ""
	if c.Item.Cover != nil && c.Item.Cover.URL != "" && a.eng != nil {
		proxyURL = a.eng.ImageProxyURL(c.Item.Cover.URL, c.Item.Cover.Referer, string(c.Source))
	}
	onOpen := func() {
		a.pushRoute(Route{
			Kind:     RouteNovelDetail,
			SourceID: string(c.Source),
			ItemID:   c.Item.ID,
			Title:    c.Item.Title,
		})
	}

	if detailCard {
		ui.Row().Style(stInteractiveCard, s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(12), s.Overflow(s.Clip)).
			OnClick(onOpen).Children(func() {
			a.renderCoverWithOverlays(proxyURL, 220, 88, 128, icons.MenuBook(), coverOverlaySpec{
				BottomRightBadge: strings.TrimSpace(c.Item.Badge),
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(c.Item.Title).Tooltip(c.Item.Title).Style(
					stCardTitle, s.Width(s.Fill), s.MinWidth(0), s.LineHeight(1.3), s.MaxLines(2),
				)
				if c.Item.Subtitle != "" {
					ui.Text(c.Item.Subtitle).Style(stMuted, s.Width(s.Fill), s.SingleLine(true))
				}
				if len(c.Item.Tags) > 0 {
					ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
						for i := 0; i < min(len(c.Item.Tags), 4); i++ {
							ui.Text(c.Item.Tags[i]).Style(stBadge)
						}
					})
				}
				if c.Item.Description != "" {
					ui.Text(c.Item.Description).Style(stMuted, s.Width(s.Fill), s.LineHeight(1.35), s.MaxLines(2))
				}
			})
		})
		return
	}

	st := stMediaCard
	if fixedW > 0 {
		st = s.Of(st, s.Width(fixedW))
	} else {
		st = s.Of(st, s.Width(s.Fill), s.Height(s.Fill))
	}
	ui.Column().Style(st).OnClick(onOpen).Children(func() {
		a.renderCoverWithOverlays(proxyURL, 260, 0, coverH, icons.MenuBook(), coverOverlaySpec{
			BottomRightBadge: strings.TrimSpace(c.Item.Badge),
		})
		ui.Text(c.Item.Title).Tooltip(c.Item.Title).Style(
			s.Width(s.Fill), s.MinWidth(0),
			s.FontSize(13), s.FontWeight(s.Semibold), s.LineHeight(1.35), s.MaxLines(2),
		)
		if c.Item.Subtitle != "" {
			ui.Text(c.Item.Subtitle).Tooltip(c.Item.Subtitle).Style(stMuted, s.Width(s.Fill), s.SingleLine(true))
		}
	})
}

// renderNovelDetailView 渲染小说双栏详情页（左信息/封面/标签/简介/收藏/续读；右章节目录含搜章/正倒序/百章快跳）。
func (a *App) renderNovelDetailView(ur *ui.Route, sourceID contract.NovelSourceID, novelID, fallbackTitle string) {
	detailSig := ui.NewSignalFunc[*contract.NovelDetail](nil, func(x, y *contract.NovelDetail) bool { return x == y })
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	favSig := ui.NewSignal(false)
	lastChapID := ui.NewSignal("")
	lastParaSig := ui.NewSignal(0)
	chapSearch := ui.NewSignal("")
	chapDesc := ui.NewSignal(a.getNovelChapterDescending())
	chapPage := ui.NewSignal(0) // 百章分段索引
	var chapGrid *ui.GridElement[contract.NovelChapter, string]

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ui.OnCleanup(cancelReq)

	fetch := func(force bool) {
		if a.eng == nil || a.eng.Novels == nil {
			return
		}
		if !force {
			if cached := a.getCachedNovelDetail(sourceID, novelID); cached != nil {
				isFav := false
				lastCh := ""
				lastPara := 0
				if a.eng.Store != nil {
					isFav, _ = a.eng.Store.IsNovelFavorite(string(sourceID), novelID)
					if h, ok, _ := a.eng.Store.GetNovelHistory(string(sourceID), novelID); ok && h != nil {
						lastCh = h.ChapterID
						lastPara = h.Paragraph
					}
				}
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set("")
					detailSig.Set(cached)
					favSig.Set(isFav)
					lastChapID.Set(lastCh)
					lastParaSig.Set(lastPara)
				})
				return
			}
		}
		a.postUI(func() {
			loading.Set(true)
			errMsg.Set("")
		})
		go func() {
			api, ok := a.eng.Novels.Get(sourceID)
			if !ok {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.trPeek("common_load_failed"))
				})
				return
			}
			det, err := api.GetDetail(reqCtx, novelID)
			if reqCtx.Err() != nil {
				return
			}
			if err != nil {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.formatUserErrorPeek(err))
				})
				return
			}
			a.putCachedNovelDetail(sourceID, novelID, det)
			isFav := false
			lastCh := ""
			lastPara := 0
			if a.eng.Store != nil {
				isFav, _ = a.eng.Store.IsNovelFavorite(string(sourceID), novelID)
				if h, ok, _ := a.eng.Store.GetNovelHistory(string(sourceID), novelID); ok && h != nil {
					lastCh = h.ChapterID
					lastPara = h.Paragraph
				}
			}
			a.postUI(func() {
				loading.Set(false)
				detailSig.Set(det)
				favSig.Set(isFav)
				lastChapID.Set(lastCh)
				lastParaSig.Set(lastPara)
			})
		}()
	}

	fetch(false)

	// Keep-Alive 恢复激活或阅读器更新本地进度/收藏后，仅读本地 Store 同步续读与收藏状态（零网络请求）
	ui.Effect(func() {
		active := ur == nil || ur.Active()
		_ = a.libVer.Get()
		if !active || a.eng == nil || a.eng.Store == nil {
			return
		}
		isFav, _ := a.eng.Store.IsNovelFavorite(string(sourceID), novelID)
		lastCh := ""
		lastPara := 0
		if h, ok, _ := a.eng.Store.GetNovelHistory(string(sourceID), novelID); ok && h != nil {
			lastCh = h.ChapterID
			lastPara = h.Paragraph
		}
		a.postUI(func() {
			if favSig.Peek() != isFav {
				favSig.Set(isFav)
			}
			if lastChapID.Peek() != lastCh {
				lastChapID.Set(lastCh)
			}
			if lastParaSig.Peek() != lastPara {
				lastParaSig.Set(lastPara)
			}
		})
	})

	openChapter := func(ch contract.NovelChapter, para int) {
		det := detailSig.Peek()
		title := fallbackTitle
		if det != nil {
			title = det.Title
		}
		a.pushRoute(Route{
			Kind:      RouteNovelReader,
			SourceID:  string(sourceID),
			ItemID:    novelID,
			ChapterID: ch.ID,
			Paragraph: para,
			Title:     title,
		})
	}

	filteredChapters := ui.NewMemoFunc(func() []contract.NovelChapter {
		det := detailSig.Get()
		if det == nil || len(det.Chapters) == 0 {
			return nil
		}
		q := strings.ToLower(strings.TrimSpace(chapSearch.Get()))
		desc := chapDesc.Get()
		list := make([]contract.NovelChapter, 0, len(det.Chapters))
		if desc {
			for i := len(det.Chapters) - 1; i >= 0; i-- {
				ch := det.Chapters[i]
				if q == "" || strings.Contains(strings.ToLower(ch.Title), q) {
					list = append(list, ch)
				}
			}
		} else {
			for _, ch := range det.Chapters {
				if q == "" || strings.Contains(strings.ToLower(ch.Title), q) {
					list = append(list, ch)
				}
			}
		}
		if q == "" && len(list) > 100 {
			p := chapPage.Get()
			start := p * 100
			if start >= len(list) {
				start = 0
			}
			end := min(start+100, len(list))
			return list[start:end]
		}
		return list
	}, func(_, _ []contract.NovelChapter) bool { return false })

	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		renderErrorState(errMsg.Get, a.trBind("common_retry"), func() { fetch(true) })
	}, func() {
		ui.Show(loading, func() {
			renderLoadingState(a.loadingTextBind())
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
				// 左侧氛围信息面板（无边框 Surface 色调层级 + 柔和 Selection 顶栏头图 + 凹陷简介卡）
				ui.ScrollView().Style(
					s.Width(372), s.MinWidth(340), s.Height(s.Fill), s.Shrink(0),
					s.Background(s.Palette.Surface), s.BorderWidth(0),
				).Children(func() {
					ui.DynamicOn(func() string {
						if d := detailSig.Get(); d != nil {
							return d.ID
						}
						return ""
					}, func(_ string) {
						d := detailSig.Peek()
						if d == nil {
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
							// 氛围头图卡：柔和主调底衬 + 120×166 封面 + 标题/作者/来源与状态胶囊
							ui.Row().Style(stDetailHeroBanner).Children(func() {
								proxyURL := ""
								if d.Cover != nil && d.Cover.URL != "" && a.eng != nil {
									proxyURL = a.eng.ImageProxyURL(d.Cover.URL, d.Cover.Referer, string(sourceID))
								}
								a.renderCoverBitmap(proxyURL, 320, 120, 166, icons.MenuBook())
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
									ui.Text(d.Title).Tooltip(d.Title).Style(
										s.Width(s.Fill), s.FontSize(18), s.FontWeight(s.Bold),
										s.LineHeight(1.3), s.TextColor(s.Palette.Text),
									)
									if len(d.Authors) > 0 {
										ui.Text(strings.Join(d.Authors, " · ")).Style(
											stMuted, s.Width(s.Fill), s.LineHeight(1.4),
										)
									}
									ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
										renderTagPill(
											domainBadgeText("novels", string(sourceID)), nil,
											s.Height(24), s.Padding(0, 9),
											s.Background(s.Palette.Surface), s.TextColor(s.Palette.Accent),
										)
										if strings.TrimSpace(d.Status) != "" {
											renderTagPill(
												d.Status, nil,
												s.Height(24), s.Padding(0, 9),
												s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted),
											)
										}
									})
								})
							})

							// 主操作栏：通栏 40px M3E 主强调续读按钮 + 40×40 色调收藏按钮
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
								renderPrimaryBtn(
									func() string {
										if lc := lastChapID.Get(); lc != "" {
											for _, ch := range d.Chapters {
												if ch.ID == lc {
													return a.tr("reader_continue_reading", ch.Title)
												}
											}
										}
										return a.tr("comic_start_reading")
									},
									icons.MenuBook(),
									func() {
										if len(d.Chapters) == 0 {
											return
										}
										target := d.Chapters[0]
										para := 0
										if lc := lastChapID.Peek(); lc != "" {
											for _, ch := range d.Chapters {
												if ch.ID == lc {
													target = ch
													para = lastParaSig.Peek()
													break
												}
											}
										}
										openChapter(target, para)
									},
									s.Grow(1), s.Height(40), s.Radius(20),
								)

								ui.ButtonBase().
									Style(stDetailFavBase, s.Dynamic(func() s.Attr {
										if favSig.Get() {
											return stDetailFavSaved
										}
										return stDetailFavUnsaved
									})).
									Label(func() string {
										if favSig.Get() {
											return a.tr("detail_saved")
										}
										return a.tr("detail_save")
									}).
									Tooltip(func() string {
										if favSig.Get() {
											return a.tr("detail_saved")
										}
										return a.tr("detail_save")
									}).
									OnClick(func() {
										if a.eng != nil && a.eng.Store != nil {
											coverURL, coverRef := "", ""
											if d.Cover != nil {
												coverURL, coverRef = d.Cover.URL, d.Cover.Referer
											}
											next, _ := a.eng.Store.ToggleNovelFavorite(contract.NovelFavoriteEntry{
												Source: string(sourceID), NovelID: d.ID, Title: d.Title,
												CoverURL: coverURL, CoverReferer: coverRef,
											})
											favSig.Set(next)
											a.bumpLibrary()
										}
									}).Children(func() {
									ui.Icon(func() *ui.SVG {
										if favSig.Get() {
											return icons.Favorite()
										}
										return icons.FavoriteBorder()
									}).Style(s.Width(19), s.Height(19), s.Shrink(0))
								})
							})

							if len(d.Tags) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
									for _, tg := range d.Tags {
										renderTagPill(tg, nil)
									}
								})
							}

							if desc := strings.TrimSpace(d.Description); desc != "" {
								ui.Column().Style(stModalInset, s.Padding(16, 18), s.Gap(6)).Children(func() {
									ui.Text(desc).Style(
										s.Width(s.Fill), s.FontSize(13.5), s.LineHeight(1.75),
										s.TextColor(s.Palette.TextMuted),
									).Selectable()
								})
							}
						})
					})
				})

				// 右侧多列紧凑章节目录（搜章 + 定位 + 正倒序 + 单行横向百章快跳条 + 响应式多列 GridView）
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Padding(20, 22), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
						ui.Text(func() string {
							n := 0
							isPages := false
							if d := detailSig.Get(); d != nil {
								n = len(d.Chapters)
								isPages = d.ContentUnit == contract.NovelUnitPages
							}
							if isPages {
								return a.tr("novel_pages", n)
							}
							return a.tr("novel_chapters", n)
						}).Style(stCardTitle)

						ui.TextInput(chapSearch).
							Placeholder(a.trBind("reader_search_chapters_hint")).
							Style(stInput, s.Height(34), s.Grow(1), s.MaxWidth(280))

						ui.Show(func() bool { return lastChapID.Get() != "" }, func() {
							renderTonalBtn(a.trBind("reader_locate_last_chapter"), nil, func() {
								d := detailSig.Peek()
								lc := lastChapID.Peek()
								if d == nil || lc == "" {
									return
								}
								chapSearch.Set("")
								n := len(d.Chapters)
								for i, ch := range d.Chapters {
									if ch.ID == lc {
										pos := i
										if chapDesc.Peek() {
											pos = n - 1 - i
										}
										chapPage.Set(pos / 100)
										localIdx := pos % 100
										if n <= 100 {
											localIdx = pos
										}
										a.postUI(func() {
											if chapGrid != nil && chapGrid.Valid() {
												chapGrid.ScrollTo(localIdx, s.Center, ui.Smooth)
											}
										})
										break
									}
								}
							}, s.Height(34), s.Padding(0, 12))
						})

						renderTonalBtn(
							func() string {
								if chapDesc.Get() {
									return a.tr("comic_order_descending")
								}
								return a.tr("comic_order_ascending")
							},
							nil,
							func() {
								next := !chapDesc.Peek()
								chapDesc.Set(next)
								chapPage.Set(0)
								a.setNovelChapterDescending(next)
							},
							s.Height(34), s.Padding(0, 12),
						)
					})

					// 超过 100 章时使用单行横向可滚分段快跳条（杜绝多行 Chip 墙）
					ui.DynamicOn(func() string {
						d := detailSig.Get()
						if d == nil || len(d.Chapters) <= 100 || strings.TrimSpace(chapSearch.Get()) != "" {
							return ""
						}
						return fmt.Sprintf("%d|%v", len(d.Chapters), chapDesc.Get())
					}, func(key string) {
						if key == "" {
							return
						}
						d := detailSig.Peek()
						if d == nil {
							return
						}
						total := len(d.Chapters)
						buckets := (total + 99) / 100
						if buckets <= 1 {
							return
						}
						desc := chapDesc.Peek()
						ui.Row().Style(stHorizontalSubStrip).Children(func() {
							for b := 0; b < buckets; b++ {
								idx := b
								startNum := idx*100 + 1
								endNum := min((idx+1)*100, total)
								label := fmt.Sprintf("%d-%d", startNum, endNum)
								if desc {
									hi := total - idx*100
									lo := max(1, total-(idx+1)*100+1)
									label = fmt.Sprintf("%d-%d", hi, lo)
								}
								renderSegmentTab(
									label,
									func() bool { return chapPage.Get() == idx },
									func() { chapPage.Set(idx) },
									s.Height(28), s.Padding(0, 10),
								)
							}
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						chapGrid = ui.GridView(filteredChapters, func(ch contract.NovelChapter) string { return ch.ID }, func(ch contract.NovelChapter, _ ui.ListRow) {
							chap := ch
							isLast := func() bool { return lastChapID.Get() == chap.ID }
							ui.Row().
								Tooltip(chap.Title).
								Style(stChapterCellBase, s.Dynamic(func() s.Attr {
									if isLast() {
										return stChapterCellActive
									}
									return stChapterCellNormal
								})).
								OnClick(func() { openChapter(chap, 0) }).
								Children(func() {
									ui.Show(isLast, func() {
										ui.Box().Style(
											s.Width(6), s.Height(6), s.Radius(3),
											s.Background(s.Palette.Accent), s.Shrink(0),
										)
									})
									ui.Text(chap.Title).Style(
										s.FontSize(13), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
										s.Dynamic(func() s.Attr {
											if isLast() {
												return s.FontWeight(s.Semibold)
											}
											return s.FontWeight(s.Regular)
										}),
									)
									ui.Show(isLast, func() {
										ui.Text(a.trBind("reader_last_read_badge")).Style(
											s.FontSize(10.5), s.FontWeight(s.Semibold),
											s.TextColor(s.Palette.Accent), s.SingleLine(true), s.Shrink(0),
										)
									})
								})
						}).CellSize(228, 44).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8))
					})
				})
			})
		})
	})
}
