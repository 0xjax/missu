package uiapp

import (
	"context"
	"fmt"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const literaturePageSize = 50

// renderLiteratureView 渲染诗文宽屏双栏：
// 左列 FTS5 可取消检索 + 收藏/体裁/排序 + 主题微标与行内收藏 + 虚拟化分页列表；
// 右列精读正本（含顶部阅读进度条、多章典籍序言+顺序正文+目录弹窗跳转、非空注释/译文/赏析顺序展开、详情加载态与错误重试）。
func (a *App) renderLiteratureView() {
	// 挂载时若尚无数据则异步载入首页 50 篇（不阻断视图体，不写信号于视图体）
	if len(a.litItems.Peek()) == 0 && !a.litLoading.Peek() {
		a.loadLiteraturePageAsync(true)
	}

	kinds := []struct {
		kind     contract.LiteratureKind
		labelKey string
	}{
		{contract.LiteratureKindAll, "literature_filter_all"},
		{contract.LiteratureKindPoem, "literature_kind_poem"},
		{contract.LiteratureKindCi, "literature_kind_ci"},
		{contract.LiteratureKindQu, "literature_kind_qu"},
		{contract.LiteratureKindProse, "literature_kind_prose"},
		{contract.LiteratureKindBook, "literature_kind_book"},
	}

	sorts := []struct {
		sort     contract.LiteratureSort
		labelKey string
	}{
		{contract.LiteratureSortProminence, "literature_sort_prominence"},
		{contract.LiteratureSortTitle, "literature_sort_title"},
		{contract.LiteratureSortAuthor, "literature_sort_author"},
	}

	favSetMemo := ui.NewMemoFunc(func() map[string]bool {
		_ = a.litFavSetVer.Get()
		_ = a.libVer.Get()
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

	toggleLitFav := func(id string) {
		if a.eng == nil || a.eng.Store == nil {
			return
		}
		_, _ = a.eng.Store.ToggleLiteratureFavorite(id)
		a.litFavSetVer.Set(a.litFavSetVer.Peek() + 1)
		a.bumpLibrary()
		if a.litFavOnly.Peek() {
			a.loadLiteraturePageAsync(true)
		}
	}

	// 即时 FTS5 检索（监听 litQuery 变化并在后台线程查库，自动取消前次慢查询防竞态）
	ui.Watch(a.litQuery.Get, func(q, prev string) {
		if q != prev {
			a.loadLiteraturePageAsync(true)
		}
	})

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 左侧检索与作品列表
		ui.Column().Style(
			s.Width(396), s.MinWidth(320), s.MaxWidth(450), s.Height(s.Fill), s.Shrink(0),
			s.Padding(16), s.Gap(10),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
		).Children(func() {
			// 搜索框 + 诗文库 + 文库管理按钮
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.litQuery).
					Placeholder(a.trBind("literature_search_hint")).
					OnSubmit(func() { a.loadLiteraturePageAsync(true) }).
					Style(stInput, s.Grow(1), s.MinWidth(0))

				renderIconBtn(
					icons.LibraryBooks(),
					18,
					a.trBind("literature_library_title"),
					a.trBind("literature_library_title"),
					func() { a.pushRoute(Route{Kind: RouteLiteratureLibrary}) },
				)

				renderIconBtn(
					icons.Download(),
					18,
					a.trBind("settings_literature_pack"),
					a.trBind("settings_literature_pack"),
					func() {
						if a.eng != nil && a.eng.PackManager != nil {
							a.litPackStatus.Set(a.eng.PackManager.Status())
						}
						a.packModalOpen.Set(true)
					},
				)
			})

			// 体裁过滤条（全部 / 诗 / 词 / 曲 / 文 / 典籍，无 1px 灰框）
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
				for _, k := range kinds {
					k := k
					renderSegmentTab(
						a.trBind(k.labelKey),
						func() bool { return a.litKind.Get() == k.kind },
						func() {
							a.litKind.Set(k.kind)
							a.loadLiteraturePageAsync(true)
						},
						s.Height(30), s.Padding(0, 11),
					)
				}
			})

			// 排序 + 收藏筛选行
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					for _, so := range sorts {
						so := so
						renderSegmentTab(
							a.trBind(so.labelKey),
							func() bool { return a.litSort.Get() == so.sort },
							func() {
								a.litSort.Set(so.sort)
								a.loadLiteraturePageAsync(true)
							},
							s.Height(28), s.Padding(0, 10),
						)
					}
				})
				ui.ButtonBase().
					Style(stSegmentTab, s.Height(28), s.Padding(0, 10), s.Dynamic(func() s.Attr {
						return segmentTabActiveAttr(a.litFavOnly.Get())
					})).
					OnClick(func() {
						a.litFavOnly.Set(!a.litFavOnly.Peek())
						a.loadLiteraturePageAsync(true)
					}).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							if a.litFavOnly.Get() {
								return icons.Favorite()
							}
							return icons.FavoriteBorder()
						}).Style(s.Width(14), s.Height(14), s.Shrink(0))
						ui.Text(a.trBind("literature_favorites_tab")).Style(s.FontSize(12), s.SingleLine(true))
					})
			})

			// 列表主体（虚拟化 ui.List，含主题微标与行内收藏按钮）
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Show(func() bool { return a.litError.Get() != "" }, func() {
					renderErrorState(a.litError.Get, a.trBind("common_retry"), func() {
						a.loadLiteraturePageAsync(true)
					})
				}, func() {
					ui.Show(func() bool { return len(a.litItems.Get()) == 0 && a.litLoading.Get() }, func() {
						renderLoadingState(a.loadingTextBind())
					}, func() {
						ui.Show(func() bool { return len(a.litItems.Get()) == 0 }, func() {
							renderEmptyState(icons.Book(), a.trBind("literature_empty_title"), a.trBind("literature_empty_subtitle"), nil, nil)
						}, func() {
							ui.List(a.litItems, func(w contract.LiteratureWorkSummary) string { return w.ID }, func(w contract.LiteratureWorkSummary, _ ui.ListRow) {
								work := w
								ui.Row().Style(
									stInteractiveCard,
									s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(12), s.Align(s.Center),
									s.Dynamic(func() s.Attr {
										if a.litSelectedID.Get() == work.ID {
											return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Selection))
										}
										return s.Of()
									}),
								).OnClick(func() {
									a.litSelectedID.Set(work.ID)
									a.litChapterIdx.Set(0)
									a.loadLiteratureWorkAsync(work.ID)
								}).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Text(work.Title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true), s.Shrink(1))
											ui.Text(func() string { return a.literatureKindLabel(work.Kind) }).Style(stBadge)
										})
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
											if work.Author != "" {
												ui.Text(work.Author).Style(stMuted, s.SingleLine(true))
											}
											if len(work.Theme) > 0 {
												ui.Text(func() string { return pickLocalizedString(work.Theme, a.currentLang()) }).Style(stBadge, s.FontSize(10.5), s.SingleLine(true))
											}
										})
									})
									renderIconBtn(
										func() *ui.SVG {
											if favSetMemo.Get()[work.ID] {
												return icons.Favorite()
											}
											return icons.FavoriteBorder()
										},
										16,
										a.trBind("literature_favorites_tab"),
										a.trBind("literature_favorites_tab"),
										func() { toggleLitFav(work.ID) },
										s.Width(30), s.Height(30),
										s.TextColor(func() s.Color {
											if favSetMemo.Get()[work.ID] {
												return s.Palette.Accent
											}
											return s.Palette.TextMuted
										}),
									)
								})
							}).EstimatedRowHeight(68).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6))
						})
					})
				})
			})

			// 底部加载更多 / 翻页内联错误重试（失败不抹除已加载作品）
			ui.Show(func() bool { return a.litLoadMoreErr.Get() != "" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Text(a.litLoadMoreErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Shrink(1))
					renderTonalBtn(a.trBind("common_retry"), icons.Refresh(), func() {
						a.loadLiteraturePageAsync(false)
					}, s.Height(30), s.Padding(0, 10))
				})
			}, func() {
				ui.Show(func() bool { return a.litHasMore.Get() }, func() {
					ui.ButtonBase().Style(stTonalBtn, s.Width(s.Fill)).OnClick(func() {
						if !a.litLoading.Peek() {
							a.loadLiteraturePageAsync(false)
						}
					}).Children(func() {
						ui.Show(a.litLoading, func() {
							ui.Spinner().Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
						})
						ui.Text(func() string {
							if a.litLoading.Get() {
								return a.loadingText()
							}
							return a.tr("novel_next_page")
						}).Style(s.FontSize(13), s.FontWeight(s.Medium))
					})
				})
			})
		})

		// 右侧精读正本阅读区（含加载态、错误重试、阅读进度条与目录弹窗）
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
			ui.Show(a.litDetailLoading, func() {
				renderLoadingState(a.loadingTextBind())
			}, func() {
				ui.Show(func() bool { return a.litDetailError.Get() != "" }, func() {
					renderErrorState(a.litDetailError.Get, a.trBind("common_retry"), func() {
						if id := a.litSelectedID.Peek(); id != "" {
							a.loadLiteratureWorkAsync(id)
						}
					})
				}, func() {
					ui.DynamicOn(func() string {
						if w := a.litSelected.Get(); w != nil {
							return w.ID
						}
						return ""
					}, func(_ string) {
						work := a.litSelected.Peek()
						if work == nil {
							renderEmptyState(
								icons.Book(),
								a.trBind("literature_select_prompt_title"),
								a.trBind("literature_select_prompt_subtitle"),
								nil, nil,
							)
							return
						}
						a.renderLiteratureDetailPane(work, toggleLitFav)
					})
				})
			})
		})
	})
}

func (a *App) renderLiteratureDetailPane(work *contract.LiteratureWork, toggleLitFav func(id string)) {
	litScroll := ui.NewScrollState()
	tocOpen := ui.NewSignal(false)
	var scrollBox ui.Element
	chapRefs := make([]ui.Element, len(work.Chapters))

	isFav := func() bool {
		_ = a.litFavSetVer.Get()
		if a.eng == nil || a.eng.Store == nil {
			return false
		}
		ok, _ := a.eng.Store.IsLiteratureFavorite(work.ID)
		return ok
	}

	scrollToChapter := func(idx int) {
		if idx < 0 || idx >= len(chapRefs) {
			return
		}
		el := chapRefs[idx]
		if !el.Valid() || !scrollBox.Valid() {
			return
		}
		targetY := litScroll.Y() + (el.Bounds().Y - scrollBox.Bounds().Y) - 16
		if targetY < 0 {
			targetY = 0
		}
		litScroll.ScrollTo(0, targetY)
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 顶部 2px 实时阅读进度条（对齐 Android ReadingProgressBar）
		ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(s.Palette.Border), s.Shrink(0)).Children(func() {
			ui.Box().Style(
				s.Height(s.Fill),
				s.Background(s.Palette.Accent),
				s.Dynamic(func() s.Attr {
					maxY := litScroll.MaxY()
					if maxY <= 1 {
						return s.Width(s.Percent(0))
					}
					frac := litScroll.Y() / maxY
					if frac < 0 {
						frac = 0
					} else if frac > 1 {
						frac = 1
					}
					return s.Width(s.Percent(frac * 100))
				}),
			)
		})

		ui.ScrollView().Ref(&scrollBox).TrackScroll(litScroll).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(780), s.Padding(28, 36), s.Gap(16)).Children(func() {
				// 标题、体裁、主题、作者、典籍目录按钮与收藏按钮
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(func() string { return a.literatureKindLabel(work.Kind) }).Style(stBadge)
							if len(work.Theme) > 0 {
								ui.Text(func() string { return pickLocalizedString(work.Theme, a.currentLang()) }).Style(stBadge)
							}
							if work.Author != "" {
								ui.Text(work.Author).Style(stMuted)
							}
						})
						ui.Text(work.Title).Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)).Selectable()
					})

					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
						if len(work.Chapters) > 0 {
							renderTonalBtn(
								func() string { return fmt.Sprintf("%s (%d)", a.tr("literature_chapters"), len(work.Chapters)) },
								icons.LibraryBooks(),
								func() { tocOpen.Set(true) },
							)
						}

						ui.ButtonBase().Style(stTonalBtn).OnClick(func() {
							toggleLitFav(work.ID)
						}).Children(func() {
							ui.Icon(func() *ui.SVG {
								if isFav() {
									return icons.Favorite()
								}
								return icons.FavoriteBorder()
							}).Style(s.Width(18), s.Height(18), s.Shrink(0), s.TextColor(func() s.Color {
								if isFav() {
									return s.Palette.Accent
								}
								return s.Palette.TextMuted
							}))
							ui.Text(func() string {
								if isFav() {
									return a.tr("literature_favorite_remove")
								}
								return a.tr("literature_favorite_add")
							}).Style(s.FontSize(13), s.FontWeight(s.Medium))
						})
					})
				})

				ui.Box().Style(stDivider)

				// 正文内容：同时保留 work.Text（序言/正文）并顺序渲染全部 work.Chapters（带小节标题，不再丢弃序言或用按钮刷屏）
				if strings.TrimSpace(work.Text) != "" {
					ui.Text(work.Text).Style(s.FontSize(17), s.LineHeight(1.95), s.TextColor(s.Palette.Text)).Selectable()
				}
				for idx, ch := range work.Chapters {
					i := idx
					chapTitle := strings.TrimSpace(ch.Title)
					if chapTitle == "" {
						chapTitle = fmt.Sprintf("#%d", i+1)
					}
					ui.Column().Ref(&chapRefs[i]).Style(s.Width(s.Fill), s.Padding(14, 0, 4, 0), s.Gap(10)).Children(func() {
						ui.Text(chapTitle).Style(
							s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent),
						).Selectable()
						if strings.TrimSpace(ch.Text) != "" {
							ui.Text(ch.Text).Style(s.FontSize(16.5), s.LineHeight(1.95), s.TextColor(s.Palette.Text)).Selectable()
						}
					})
				}

				// 注释 / 译文 / 赏析：仅顺序渲染非空板块，彻底消灭空白面板（对齐 LiteratureScreen.kt）
				ui.DynamicOn(a.currentLang, func(lang string) {
					notes := pickLocalizedSlice(work.Notes, lang)
					trans := pickLocalizedString(work.Translation, lang)
					appr := pickLocalizedString(work.Appreciation, lang)
					if len(notes) == 0 && trans == "" && appr == "" {
						ui.Box().Style(stDivider)
						ui.Text(a.trBind("literature_content_pending")).Style(stMuted)
						return
					}
					ui.Box().Style(stDivider)
					ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
						if len(notes) > 0 {
							ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Text(a.trBind("poetry_notes")).Style(stSectionTitle)
								ui.Text(strings.Join(notes, "\n")).Style(s.FontSize(14), s.LineHeight(1.75), s.TextColor(s.Palette.TextMuted)).Selectable()
							})
						}
						if trans != "" {
							ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Text(a.trBind("poetry_translation")).Style(stSectionTitle)
								ui.Text(trans).Style(s.FontSize(14.5), s.LineHeight(1.8), s.TextColor(s.Palette.TextMuted)).Selectable()
							})
						}
						if appr != "" {
							ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Text(a.trBind("poetry_appreciation")).Style(stSectionTitle)
								ui.Text(appr).Style(s.FontSize(14.5), s.LineHeight(1.8), s.TextColor(s.Palette.TextMuted)).Selectable()
							})
						}
					})
				})
			})
		})
	})

	// 典籍多章节目录快速跳转弹窗
	if len(work.Chapters) > 0 {
		ui.Dialog(tocOpen, func(panel ui.Element) {
			panel.Style(stModalPanel, s.Width(460), s.MaxWidth(s.Percent(92)), s.MaxHeight(580))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%s (%d)", a.tr("literature_chapters"), len(work.Chapters)) }).Style(stCardTitle)
				renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { tocOpen.Set(false) })
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(480)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for idx, ch := range work.Chapters {
						i := idx
						chapTitle := strings.TrimSpace(ch.Title)
						if chapTitle == "" {
							chapTitle = fmt.Sprintf("#%d", i+1)
						}
						ui.Row().Style(
							stGroupRow, s.Padding(9, 12), s.Radius(10), s.Gap(10),
						).OnClick(func() {
							tocOpen.Set(false)
							a.postUI(func() { scrollToChapter(i) })
						}).Children(func() {
							ui.Text(fmt.Sprintf("%02d", i+1)).Style(stMuted, s.FontSize(11.5), s.Shrink(0))
							ui.Text(chapTitle).Style(s.FontSize(13.5), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						})
					}
				})
			})
		})
	}
}

func (a *App) literatureKindLabel(k contract.LiteratureKind) string {
	switch k {
	case contract.LiteratureKindPoem:
		return a.tr("literature_kind_poem")
	case contract.LiteratureKindCi:
		return a.tr("literature_kind_ci")
	case contract.LiteratureKindQu:
		return a.tr("literature_kind_qu")
	case contract.LiteratureKindProse:
		return a.tr("literature_kind_prose")
	case contract.LiteratureKindBook:
		return a.tr("literature_kind_book")
	default:
		return a.tr("literature_filter_all")
	}
}

func (a *App) loadLiteraturePageAsync(reset bool) {
	if a.eng == nil || a.eng.Literature == nil {
		a.postUI(func() {
			a.litError.Set(a.trPeek("common_load_failed"))
			a.litLoading.Set(false)
		})
		return
	}
	kind := a.litKind.Peek()
	sortBy := a.litSort.Peek()
	query := a.litQuery.Peek()
	favOnly := a.litFavOnly.Peek()
	offset := 0
	if !reset {
		offset = a.litOffset.Peek()
	}

	// 新一轮查询取消前次慢检索并递增代数，杜绝 FTS5 竞态覆盖
	a.litListMu.Lock()
	if reset {
		if a.litListCancel != nil {
			a.litListCancel()
		}
		a.litListGen++
	}
	gen := a.litListGen
	ctx, cancel := context.WithCancel(context.Background())
	if reset {
		a.litListCancel = cancel
	}
	a.litListMu.Unlock()

	a.postUI(func() {
		a.litLoading.Set(true)
		if reset {
			a.litError.Set("")
			a.litLoadMoreErr.Set("")
		} else {
			a.litLoadMoreErr.Set("")
		}
	})

	go func() {
		defer cancel()
		var favIDs []string
		if favOnly && a.eng.Store != nil {
			favIDs, _ = a.eng.Store.ListLiteratureFavorites()
		}
		page, err := a.eng.Literature.List(ctx, kind, sortBy, query, favIDs, favOnly, offset, literaturePageSize)
		if ctx.Err() != nil {
			return
		}
		a.litListMu.Lock()
		stale := gen != a.litListGen
		a.litListMu.Unlock()
		if stale {
			return
		}
		a.postUI(func() {
			a.litLoading.Set(false)
			if err != nil {
				if reset {
					a.litError.Set(a.formatUserErrorPeek(err))
				} else {
					a.litLoadMoreErr.Set(a.formatUserErrorPeek(err))
				}
				return
			}
			var next []contract.LiteratureWorkSummary
			if reset {
				next = append([]contract.LiteratureWorkSummary(nil), page.Items...)
			} else {
				prev := a.litItems.Peek()
				seen := make(map[string]struct{}, len(prev)+len(page.Items))
				next = make([]contract.LiteratureWorkSummary, 0, len(prev)+len(page.Items))
				for _, it := range prev {
					seen[it.ID] = struct{}{}
					next = append(next, it)
				}
				for _, it := range page.Items {
					if _, dup := seen[it.ID]; dup {
						continue
					}
					seen[it.ID] = struct{}{}
					next = append(next, it)
				}
			}
			a.litItems.Set(next)
			a.litHasMore.Set(page.HasMore)
			a.litOffset.Set(offset + len(page.Items))
			if reset && len(next) > 0 && a.litSelectedID.Peek() == "" {
				firstID := next[0].ID
				a.litSelectedID.Set(firstID)
				a.loadLiteratureWorkAsync(firstID)
			}
		})
	}()
}

func (a *App) loadLiteratureWorkAsync(id string) {
	if a.eng == nil || a.eng.Literature == nil || strings.TrimSpace(id) == "" {
		return
	}
	a.litDetailMu.Lock()
	a.litDetailGen++
	gen := a.litDetailGen
	a.litDetailMu.Unlock()

	a.postUI(func() {
		a.litDetailLoading.Set(true)
		a.litDetailError.Set("")
	})

	go func() {
		w, err := a.eng.Literature.GetByID(context.Background(), id)
		a.litDetailMu.Lock()
		stale := gen != a.litDetailGen
		a.litDetailMu.Unlock()
		if stale {
			return
		}
		if err != nil || w == nil {
			a.postUI(func() {
				a.litDetailLoading.Set(false)
				if err != nil {
					a.litDetailError.Set(a.formatUserErrorPeek(err))
				} else {
					a.litDetailError.Set(a.trPeek("common_load_failed"))
				}
			})
			return
		}
		if a.eng.Store != nil {
			_ = a.eng.Store.RecordLiteratureHistory(contract.LiteratureHistoryEntry{
				ID:     w.ID,
				Title:  w.Title,
				Author: w.Author,
				Kind:   w.Kind,
			})
		}
		a.postUI(func() {
			a.litDetailLoading.Set(false)
			a.litDetailError.Set("")
			a.litSelected.Set(w)
			a.bumpLibrary()
		})
	}()
}

func pickLocalizedString(m map[string]string, lang string) string {
	if len(m) == 0 {
		return ""
	}
	order := []string{lang, "zh-Hans", "zh", "en", "zh-Hant", "ja"}
	if lang == i18n.LangZhHant {
		order = []string{"zh-Hant", "zh-Hans", "zh", "en"}
	}
	for _, k := range order {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	for _, v := range m {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func pickLocalizedSlice(m map[string][]string, lang string) []string {
	if len(m) == 0 {
		return nil
	}
	order := []string{lang, "zh-Hans", "zh", "en", "zh-Hant", "ja"}
	if lang == i18n.LangZhHant {
		order = []string{"zh-Hant", "zh-Hans", "zh", "en"}
	}
	for _, k := range order {
		if v := m[k]; len(v) > 0 {
			return v
		}
	}
	for _, v := range m {
		if len(v) > 0 {
			return v
		}
	}
	return nil
}
