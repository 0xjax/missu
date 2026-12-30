package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func bgCtx() context.Context { return context.Background() }

// renderModals 渲染全部全局对话框（快捷搜索、快捷键说明、二次确认、温和连续提醒、诗文库管理）。
func (a *App) renderModals() {
	a.renderQuickSearchModal()
	a.renderShortcutsModal()
	a.renderConfirmModal()
	a.renderContinuousReminderModal()
	a.renderLiteraturePackModal()
}

// litPackArchiveMiB 向上取整计算完整诗文包大小（MiB，与 Android LiteraturePackManager 一致）。
func litPackArchiveMiB(bytes int64) int {
	if bytes <= 0 {
		return 28
	}
	return int((bytes + 1024*1024 - 1) / (1024 * 1024))
}

func (a *App) renderQuickSearchModal() {
	type searchTarget struct {
		id          string
		labelKey    string
		subtitleKey string
		icon        func() *ui.SVG
		action      func(q string)
	}

	regularTargets := []searchTarget{
		{
			id:       "literature",
			labelKey: "nav_literature",
			icon:     icons.Book,
			action: func(q string) {
				if q != "" {
					a.litQuery.Set(q)
				}
				a.pushRoute(Route{Kind: RouteLiterature, Query: q})
				a.loadLiteraturePageAsync(true)
			},
		},
		{
			id:       "novels",
			labelKey: "nav_novels",
			icon:     icons.MenuBook,
			action: func(q string) {
				if q != "" && a.eng != nil && a.eng.Store != nil {
					_ = a.eng.Store.RecordSearchHistory("novel", q)
				}
				a.pushRoute(Route{Kind: RouteNovelBrowse, Query: q})
			},
		},
		{
			id:       "comics",
			labelKey: "nav_comics",
			icon:     icons.AutoStories,
			action: func(q string) {
				if q != "" && a.eng != nil && a.eng.Store != nil {
					_ = a.eng.Store.RecordSearchHistory("comic", q)
				}
				a.pushRoute(Route{Kind: RouteComicBrowse, Query: q})
			},
		},
		{
			id:       "movies_tv",
			labelKey: "video_category_movies_tv",
			icon:     icons.Movie,
			action: func(q string) {
				if q != "" && a.eng != nil && a.eng.Store != nil {
					_ = a.eng.Store.RecordSearchHistory("video", q)
				}
				a.pushRoute(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryMoviesTV), Query: q})
			},
		},
		{
			id:       "anime",
			labelKey: "video_category_anime",
			icon:     icons.Animation,
			action: func(q string) {
				if q != "" && a.eng != nil && a.eng.Store != nil {
					_ = a.eng.Store.RecordSearchHistory("video", q)
				}
				a.pushRoute(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAnime), Query: q})
			},
		},
		{
			id:       "documentary",
			labelKey: "video_category_documentary",
			icon:     icons.School,
			action: func(q string) {
				if q != "" && a.eng != nil && a.eng.Store != nil {
					_ = a.eng.Store.RecordSearchHistory("video", q)
				}
				a.pushRoute(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryDocumentaryOpen), Query: q})
			},
		},
	}

	adultTarget := searchTarget{
		id:          "adult",
		labelKey:    "video_category_adult",
		subtitleKey: "video_category_adult_subtitle",
		icon:        icons.VisibilityOff,
		action: func(q string) {
			if q != "" && a.eng != nil && a.eng.Store != nil {
				_ = a.eng.Store.RecordSearchHistory("video", q)
			}
			a.pushRoute(Route{Kind: RouteVideoBrowse, Category: string(contract.VideoCategoryAdult), Query: q})
		},
	}

	runTarget := func(targetID, q string) {
		for _, t := range regularTargets {
			if t.id == targetID {
				t.action(q)
				return
			}
		}
		if targetID == adultTarget.id {
			adultTarget.action(q)
			return
		}
		regularTargets[0].action(q)
	}

	ui.Dialog(a.quickSearchOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(540), s.MaxWidth(s.Percent(92)))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.Search()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
				ui.Text(a.trBind("search_open")).Style(stCardTitle)
			})
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { a.quickSearchOpen.Set(false) })
		})

		ui.TextInput(a.quickSearchQuery).
			Placeholder(a.trBind("search_placeholder")).
			OnSubmit(func() {
				q := strings.TrimSpace(a.quickSearchQuery.Peek())
				target := a.quickSearchTarget.Peek()
				a.quickSearchOpen.Set(false)
				runTarget(target, q)
			}).
			Style(stInput, s.Width(s.Fill), s.Background(s.Palette.Background))

		ui.Text(a.trBind("explore_subtitle")).Style(stMuted)

		// 常规内容入口（点击即选中并跳转；回车沿用当前选定入口）
		ui.Column().Style(stModalInsetList).Children(func() {
			for idx, t := range regularTargets {
				t := t
				isSel := func() bool { return a.quickSearchTarget.Get() == t.id }
				ui.Row().Style(
					stGroupRow,
					s.Padding(11, 16),
					s.Dynamic(func() s.Attr {
						if isSel() {
							return s.Background(s.Palette.Selection)
						}
						return s.Of()
					}),
				).OnClick(func() {
					a.quickSearchTarget.Set(t.id)
					q := strings.TrimSpace(a.quickSearchQuery.Peek())
					a.quickSearchOpen.Set(false)
					t.action(q)
				}).Children(func() {
					ui.Icon(t.icon()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
					ui.Text(a.trBind(t.labelKey)).Style(s.FontSize(13.5), s.Grow(1), s.Dynamic(func() s.Attr {
						if isSel() {
							return s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
						}
						return s.FontWeight(s.Medium)
					}))
					ui.Show(isSel, func() {
						ui.Text("↵").Style(stBadge)
					})
					ui.Icon(icons.ChevronRight()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
				})
				if idx < len(regularTargets)-1 {
					ui.Box().Style(stDivider)
				}
			}
		})

		// 底部独立分隔：成人影片（用户主动触发，无封面预览）
		ui.Box().Style(stDivider)
		isAdultSel := func() bool { return a.quickSearchTarget.Get() == adultTarget.id }
		ui.Column().Style(stModalInsetList).Children(func() {
			ui.Row().Style(
				stGroupRow,
				s.Padding(11, 16),
				s.Dynamic(func() s.Attr {
					if isAdultSel() {
						return s.Background(s.Palette.Selection)
					}
					return s.Of()
				}),
			).OnClick(func() {
				a.quickSearchTarget.Set(adultTarget.id)
				q := strings.TrimSpace(a.quickSearchQuery.Peek())
				a.quickSearchOpen.Set(false)
				adultTarget.action(q)
			}).Children(func() {
				ui.Icon(adultTarget.icon()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(a.trBind(adultTarget.labelKey)).Style(s.FontSize(13.5), s.Dynamic(func() s.Attr {
						if isAdultSel() {
							return s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
						}
						return s.FontWeight(s.Medium)
					}))
					ui.Text(a.trBind(adultTarget.subtitleKey)).Style(stMuted, s.FontSize(11.5))
				})
				ui.Show(isAdultSel, func() {
					ui.Text("↵").Style(stBadge)
				})
				ui.Icon(icons.ChevronRight()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (a *App) renderShortcutsModal() {
	type shortcutRow struct {
		keys  string
		label func() string
	}
	playerShortcuts := []shortcutRow{
		{"Space / K", a.trBind("shortcut_play_pause")},
		{"← / → / J / L", a.trBind("shortcut_seek_10s")},
		{"Shift + ← / → / [ / ]", a.trBind("shortcut_seek_1m")},
		{"↑ / ↓", a.trBind("shortcut_volume")},
		{"< / >", a.trBind("shortcut_speed")},
		{"0–9", a.trBind("shortcut_percent")},
		{"F", a.trBind("shortcut_fullscreen")},
		{"M", a.trBind("shortcut_mute")},
		{"S", a.trBind("shortcut_favorite")},
		{"Shift + P / N", a.trBind("shortcut_episodes")},
		{"Esc", a.trBind("shortcut_esc_player")},
	}
	readerShortcuts := []shortcutRow{
		{"← / PgUp", a.trBind("shortcut_reader_prev")},
		{"→ / Space / PgDn", a.trBind("shortcut_reader_next")},
		{"[ / ]", a.trBind("shortcut_reader_chapters")},
		{"Esc", a.trBind("shortcut_reader_esc")},
		{"Alt + ← / →", a.trBind("shortcut_nav_history")},
		{"Ctrl + K", a.trBind("shortcut_search")},
		{"?", a.trBind("shortcut_help")},
		{"Ctrl + 1 / 2 / 3", func() string {
			return a.tr("nav_home") + " / " + a.tr("nav_explore") + " / " + a.tr("nav_account")
		}},
		{"Ctrl + B", a.trBind("nav_rail_collapse")},
	}

	ui.Dialog(a.shortcutsOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(680), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(86)))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.Keyboard()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
				ui.Text(a.trBind("settings_keyboard_shortcuts")).Style(stCardTitle)
			})
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { a.shortcutsOpen.Set(false) })
		})

		renderGroup := func(titleKey string, rows []shortcutRow) {
			ui.Column().Style(s.Grow(1), s.MinWidth(270), s.Gap(10)).Children(func() {
				ui.Text(a.trBind(titleKey)).Style(stSectionTitle)
				ui.Column().Style(stModalInsetList).Children(func() {
					for i, r := range rows {
						r := r
						ui.Row().Style(s.Width(s.Fill), s.Padding(8, 14), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
							ui.Text(r.label).Style(s.FontSize(12.5), s.Shrink(1), s.MinWidth(0))
							ui.Text(r.keys).Style(
								stBadge,
								s.Padding(3, 9),
								s.Radius(8),
								s.Background(s.Palette.Surface),
								s.TextColor(s.Palette.Text),
								s.Shrink(0),
							)
						})
						if i < len(rows)-1 {
							ui.Box().Style(stDivider)
						}
					}
				})
			})
		}

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Start), s.Gap(16)).Children(func() {
				renderGroup("shortcuts_section_player", playerShortcuts)
				renderGroup("shortcuts_section_reader", readerShortcuts)
			})
		})
	})
}

func (a *App) renderConfirmModal() {
	ui.Dialog(a.confirmOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(420), s.MaxWidth(s.Percent(92)))

		ui.Text(func() string { return a.confirmSpec.Get().Title }).Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		ui.Text(func() string { return a.confirmSpec.Get().Description }).Style(stMuted, s.FontSize(13.5), s.LineHeight(1.6))

		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0, 0, 0), s.Justify(s.End), s.Gap(10)).Children(func() {
			renderTonalBtn(a.trBind("common_cancel"), nil, func() {
				a.confirmOpen.Set(false)
			})
			ui.ButtonBase().Style(s.Dynamic(func() s.Attr {
				if a.confirmSpec.Get().IsDanger {
					return stDangerBtn
				}
				return stPrimaryBtn
			})).OnClick(func() {
				fn := a.confirmSpec.Peek().OnConfirm
				a.confirmOpen.Set(false)
				if fn != nil {
					fn()
				}
			}).Children(func() {
				ui.Text(func() string {
					if lbl := a.confirmSpec.Get().ConfirmLabel; lbl != "" {
						return lbl
					}
					return a.tr("common_done")
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
			})
		})
	})
}

// renderContinuousReminderModal 渲染可选非惩罚性连续使用提醒（复用首页导语文案，零评判）。
func (a *App) renderContinuousReminderModal() {
	ui.Dialog(a.reminderOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(460), s.MaxWidth(s.Percent(92)))

		ui.Text(func() string {
			return a.tr("reminder_usage", a.reminderElapsedMin.Get())
		}).Style(stBadge, s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent), s.AlignSelf(s.Start))

		ui.Text(func() string {
			tk, _ := selectHomeIntroKeys(time.Now(), a.usageSummary.Get())
			return a.tr(tk)
		}).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))

		ui.Text(func() string {
			_, bk := selectHomeIntroKeys(time.Now(), a.usageSummary.Get())
			return a.tr(bk)
		}).Style(stMuted, s.FontSize(13.5), s.LineHeight(1.65))

		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0, 0, 0), s.Wrap(true), s.Justify(s.End), s.Gap(8)).Children(func() {
			renderTonalBtn(a.trBind("reminder_dismiss_session"), nil, func() {
				a.dismissAdultReminderSession()
			})
			renderTonalBtn(a.trBind("reminder_continue"), nil, func() {
				a.continueAdultReminder()
			})
			renderPrimaryBtn(a.trBind("reminder_home"), nil, func() {
				a.reminderOpen.Set(false)
				a.resetAdultReminderSession()
				a.switchTopTab(RouteHome)
			})
		})
	})
}

// renderLiteraturePackModal 渲染诗文核心库 / 完整库管理抽屉弹窗。
func (a *App) renderLiteraturePackModal() {
	ui.Dialog(a.packModalOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(480), s.MaxWidth(s.Percent(92)))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.trBind("settings_literature_pack")).Style(stCardTitle)
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { a.packModalOpen.Set(false) })
		})

		ui.Column().Style(stModalInset).Children(func() {
			ui.Text(func() string {
				st := a.litPackStatus.Get()
				if st.UsingFull {
					return a.tr("settings_literature_pack_full", st.FullWorkCount)
				}
				return a.tr("settings_literature_pack_core", st.CoreWorkCount, st.FullWorkCount, litPackArchiveMiB(st.FullArchiveBytes))
			}).Style(s.FontSize(13.5), s.LineHeight(1.55))

			ui.Text(func() string {
				st := a.litPackStatus.Get()
				if st.Downloading {
					pct := 0
					if st.TotalBytes > 0 {
						pct = int(st.DownloadedBytes * 100 / st.TotalBytes)
					}
					return fmt.Sprintf("%s (%s / %s)",
						a.tr("settings_literature_pack_downloading", pct),
						formatBytesHuman(st.DownloadedBytes),
						formatBytesHuman(st.TotalBytes),
					)
				}
				return a.tr("explore_offline_badge")
			}).Style(stMuted)

			// 下载进度条
			ui.Show(func() bool { return a.litPackStatus.Get().Downloading }, func() {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(8), s.Radius(4),
					s.Background(s.Palette.SurfaceHover), s.Overflow(s.Clip),
				).Children(func() {
					ui.Box().Style(
						s.Height(s.Fill), s.Background(s.Palette.Accent),
						s.Dynamic(func() s.Attr {
							st := a.litPackStatus.Get()
							if st.TotalBytes <= 0 {
								return s.Width(s.Percent(10))
							}
							pct := float32(st.DownloadedBytes) * 100 / float32(st.TotalBytes)
							if pct > 100 {
								pct = 100
							}
							return s.Width(s.Percent(pct))
						}),
					)
				})
			})

			ui.Show(func() bool { return a.litPackErr.Get() != "" }, func() {
				ui.Text(a.litPackErr).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return a.litPackStatus.Get().Downloading }, func() {
				renderTonalBtn(a.trBind("settings_literature_pack_cancel_download"), nil, func() {
					if a.eng != nil && a.eng.PackManager != nil {
						a.eng.PackManager.CancelDownload()
					}
				})
			}, func() {
				ui.Show(func() bool { return a.litPackStatus.Get().UsingFull }, func() {
					renderDangerBtn(a.trBind("settings_literature_pack_remove"), nil, func() {
						if a.eng == nil || a.eng.PackManager == nil {
							return
						}
						go func() {
							err := a.eng.PackManager.DeleteFull(context.Background())
							a.postUI(func() {
								if err != nil {
									a.litPackErr.Set(a.formatUserErrorPeek(err))
								} else {
									a.litPackErr.Set("")
									a.litPackStatus.Set(a.eng.PackManager.Status())
									a.loadLiteraturePageAsync(true)
								}
							})
						}()
					})
				}, func() {
					renderPrimaryBtn(func() string {
						if a.litPackErr.Get() != "" {
							return a.tr("settings_literature_pack_retry")
						}
						return a.tr("settings_literature_pack_download")
					}, icons.Download(), func() {
						if a.eng == nil || a.eng.PackManager == nil {
							st := a.litPackStatus.Peek()
							a.litPackErr.Set(a.trPeek("settings_literature_pack_error", st.CoreWorkCount, a.trPeek("common_load_failed")))
							return
						}
						a.litPackErr.Set("")
						go func() {
							err := a.eng.PackManager.DownloadFull(context.Background(), func(st contract.LiteraturePackStatus) {
								a.postUI(func() { a.litPackStatus.Set(st) })
							})
							a.postUI(func() {
								st := a.eng.PackManager.Status()
								a.litPackStatus.Set(st)
								if err != nil {
									a.litPackErr.Set(a.trPeek("settings_literature_pack_error", st.CoreWorkCount, a.formatUserErrorPeek(err)))
								} else {
									a.litPackErr.Set("")
									a.loadLiteraturePageAsync(true)
								}
							})
						}()
					})
				})
			})
		})
	})
}
