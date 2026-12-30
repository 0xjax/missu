package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
	"app.missu/core/pkg/syncdata"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/theme"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderSettingsView 渲染本地设置页（语言 / 启动页 / 外观 / 数据与同步 / 播放密度 / 可选提醒 / 诗文库与快捷键）。
func (a *App) renderSettingsView() {
	c := ui.Current()

	langs := []struct {
		code  string
		label func() string
	}{
		{"SYSTEM", a.trBind("settings_language_system")},
		{"ZH_HANS", func() string { return "简体中文" }},
		{"ZH_HANT", func() string { return "繁體中文" }},
		{"EN", func() string { return "English" }},
		{"JA", func() string { return "日本語" }},
	}

	themes := []struct {
		mode     theme.ThemeMode
		labelKey string
	}{
		{theme.ThemeModeSystem, "settings_theme_system"},
		{theme.ThemeModeLight, "settings_theme_light"},
		{theme.ThemeModeDark, "settings_theme_dark"},
	}

	colorSources := []struct {
		src      theme.ColorSource
		labelKey string
	}{
		{theme.ColorSourceBrand, "color_source_brand"},
		{theme.ColorSourceViolet, "color_source_violet"},
		{theme.ColorSourceBlue, "color_source_blue"},
		{theme.ColorSourceTeal, "color_source_teal"},
		{theme.ColorSourceAmber, "color_source_amber"},
		{theme.ColorSourceWallpaper, "color_source_wallpaper"},
	}

	reminderIntervals := []int{15, 25, 45, 60}

	renderCenteredScrollPage(780, 24, 36, 20, func() {
		// 1. 语言与启动页
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_language")).Style(stSectionTitle, s.Padding(0, 4))

			ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
				// 语言设置（实时切换 UI 文案并同步引擎内容语言）
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(icons.Translate()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
						ui.Text(a.trBind("settings_language")).Style(stCardTitle)
					})
					ui.Text(a.trBind("settings_language_note")).Style(stMuted, s.LineHeight(1.45))
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
						for _, opt := range langs {
							opt := opt
							renderTonalOption(
								opt.label,
								func() bool { return a.settings.Get().AppLanguage == opt.code },
								func() {
									a.updateSettings(func(st *store.AppSettings) {
										st.AppLanguage = opt.code
									})
								},
							)
						}
					})
				})

				ui.Box().Style(stDivider)

				// 启动页（冷启动默认进入首页或探索）
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(icons.Home()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
							ui.Text(a.trBind("settings_startup_tab")).Style(stCardTitle)
						})
						ui.Text(a.trBind("settings_startup_tab_note")).Style(stMuted, s.LineHeight(1.45))
					})
					ui.Row().Style(s.Gap(8), s.Shrink(0)).Children(func() {
						renderTonalOption(
							a.trBind("nav_home"),
							func() bool { return !strings.EqualFold(strings.TrimSpace(a.settings.Get().StartupTab), "EXPLORE") },
							func() {
								a.updateSettings(func(st *store.AppSettings) {
									st.StartupTab = "HOME"
								})
							},
						)
						renderTonalOption(
							a.trBind("nav_explore"),
							func() bool { return strings.EqualFold(strings.TrimSpace(a.settings.Get().StartupTab), "EXPLORE") },
							func() {
								a.updateSettings(func(st *store.AppSettings) {
									st.StartupTab = "EXPLORE"
								})
							},
						)
					})
				})
			})
		})

		// 2. 外观与 M3E 6 套色源
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_appearance")).Style(stSectionTitle, s.Padding(0, 4))

			ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
				// 明暗模式
				ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
					for _, tm := range themes {
						tm := tm
						renderTonalOption(
							a.trBind(tm.labelKey),
							func() bool { return theme.ParseThemeMode(a.settings.Get().ThemeMode) == tm.mode },
							func() {
								a.updateSettings(func(st *store.AppSettings) {
									st.ThemeMode = string(tm.mode)
								})
							},
						)
					}
				})

				// 6 色源色块按钮（无 1px 灰框）
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text(a.trBind("settings_color_source")).Style(stCardTitle)
						ui.Text(a.trBind("settings_color_source_note")).Style(stMuted, s.LineHeight(1.45))
					})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
						for _, cs := range colorSources {
							cs := cs
							swatch := colorSourceSwatch(cs.src)
							active := func() bool { return theme.ParseColorSource(a.settings.Get().ColorSource) == cs.src }
							ui.ButtonBase().
								Style(stTonalOption, s.Dynamic(func() s.Attr {
									return tonalOptionActiveAttr(active())
								})).
								OnClick(func() {
									a.updateSettings(func(st *store.AppSettings) {
										st.ColorSource = string(cs.src)
									})
								}).
								Children(func() {
									ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(swatch), s.Shrink(0))
									ui.Text(a.trBind(cs.labelKey)).Style(
										s.FontSize(12.5),
										s.Dynamic(func() s.Attr {
											if active() {
												return s.FontWeight(s.Semibold)
											}
											return s.FontWeight(s.Medium)
										}),
									)
								})
						}
					})
				})

				ui.Box().Style(stDivider)

				// 纯黑深色开关（M3E 滑动开关）
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_pure_black")).Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text(a.trBind("settings_pure_black_note")).Style(stMuted, s.LineHeight(1.45))
					})
					renderM3Switch(
						func() bool { return a.settings.Get().PureBlack },
						a.trBind("settings_pure_black"),
						func() {
							a.updateSettings(func(st *store.AppSettings) {
								st.PureBlack = !st.PureBlack
							})
						},
					)
				})
			})
		})

		// 3. 数据与同步（本地 JSON 备份导出/导入 + 局域网 TLS 1.3 直连双向同步）
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_data_sync")).Style(stSectionTitle, s.Padding(0, 4))
			a.renderDataSyncCard(c)
		})

		// 4. 浏览密度与播放设置
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_playback")).Style(stSectionTitle, s.Padding(0, 4))

			ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
				// 视频列数
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
					ui.Text(a.trBind("settings_video_columns")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
					ui.Row().Style(s.Gap(8)).Children(func() {
						renderTonalOption(
							a.trBind("settings_video_list_single"),
							func() bool { return a.settings.Get().SingleColumnVideos },
							func() { a.updateSettings(func(st *store.AppSettings) { st.SingleColumnVideos = true }) },
						)
						renderTonalOption(
							a.trBind("settings_video_list_double"),
							func() bool { return !a.settings.Get().SingleColumnVideos },
							func() { a.updateSettings(func(st *store.AppSettings) { st.SingleColumnVideos = false }) },
						)
					})
				})

				ui.Box().Style(stDivider)

				// 自动播放
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Text(a.trBind("settings_autoplay")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
					renderM3Switch(
						func() bool { return a.settings.Get().Autoplay },
						a.trBind("settings_autoplay"),
						func() { a.updateSettings(func(st *store.AppSettings) { st.Autoplay = !st.Autoplay }) },
					)
				})

				ui.Box().Style(stDivider)

				// 漫画列数 (1/2/3)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
					ui.Text(a.trBind("settings_comic_columns")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
					ui.Row().Style(s.Gap(8)).Children(func() {
						for _, cols := range []int{1, 2, 3} {
							cols := cols
							renderTonalOption(
								func() string { return a.localizedColumnLabel(cols) },
								func() bool { return a.settings.Get().ComicColumns == cols },
								func() { a.updateSettings(func(st *store.AppSettings) { st.ComicColumns = cols }) },
							)
						}
					})
				})

				ui.Box().Style(stDivider)

				// 小说列数 (1/2/3)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
					ui.Text(a.trBind("settings_novel_list")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
					ui.Row().Style(s.Gap(8)).Children(func() {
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
			})
		})

		// 5. 可选非惩罚性成人影片连续使用提醒（默认关闭）
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_continuous_reminder")).Style(stSectionTitle, s.Padding(0, 4))

			ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_continuous_reminder")).Style(stCardTitle)
						ui.Text(a.trBind("settings_continuous_reminder_note")).Style(stMuted, s.LineHeight(1.45))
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

				ui.Show(func() bool { return a.settings.Get().ContinuousReminderEnabled }, func() {
					ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
						for _, mins := range reminderIntervals {
							mins := mins
							renderTonalOption(
								func() string { return a.tr("reminder_minutes", mins) },
								func() bool { return a.settings.Get().ContinuousReminderMinutes == mins },
								func() {
									a.updateSettings(func(st *store.AppSettings) {
										st.ContinuousReminderMinutes = mins
									})
									a.resetAdultReminderSession()
								},
							)
						}
					})
				})
			})
		})

		// 6. 诗文离线库与快捷键快捷入口
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("settings_literature_pack")).Style(stSectionTitle, s.Padding(0, 4))

			ui.Column().Style(stGroupSurface).Children(func() {
				ui.Row().Style(stGroupRow, s.Padding(15, 18), s.Gap(14)).OnClick(func() {
					if a.eng != nil && a.eng.PackManager != nil {
						a.litPackStatus.Set(a.eng.PackManager.Status())
					}
					a.packModalOpen.Set(true)
				}).Children(func() {
					ui.Box().Style(
						s.Width(36), s.Height(36), s.Radius(11),
						s.Background(s.Palette.Selection),
						s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
					).Children(func() {
						ui.Icon(icons.Download()).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_literature_pack")).Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text(func() string {
							st := a.litPackStatus.Get()
							if st.UsingFull {
								return a.tr("settings_literature_pack_full", st.FullWorkCount)
							}
							return a.tr("settings_literature_pack_core", st.CoreWorkCount, st.FullWorkCount, litPackArchiveMiB(st.FullArchiveBytes))
						}).Style(stMuted)
					})
					ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
				})
				ui.Box().Style(s.Width(s.Fill), s.Padding(0, 18)).Children(func() {
					ui.Box().Style(stDivider)
				})
				ui.Row().Style(stGroupRow, s.Padding(15, 18), s.Gap(14)).OnClick(func() {
					a.shortcutsOpen.Set(true)
				}).Children(func() {
					ui.Box().Style(
						s.Width(36), s.Height(36), s.Radius(11),
						s.Background(s.Palette.SurfaceHover),
						s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
					).Children(func() {
						ui.Icon(icons.Keyboard()).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_keyboard_shortcuts")).Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text(a.trBind("settings_keyboard_shortcuts_note")).Style(stMuted)
					})
					ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
				})
			})
		})
	})
}

func (a *App) renderDataSyncCard(c *ui.Context) {
	onExport := func() {
		if a.syncBusy.Peek() || a.eng == nil || a.eng.Sync == nil {
			return
		}
		a.FlushUsageNow()
		a.syncBusy.Set(true)
		a.syncMessage.Set("")
		a.syncMessageIsErr.Set(false)
		defaultName := fmt.Sprintf("missu-backup-%s.json", time.Now().Format("20060102"))
		title := a.trPeek("sync_export")
		parentWin := a.Window()

		go func() {
			chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      parentWin,
				Title:       title,
				DefaultPath: defaultName,
				Filters: []mygo.FileFilter{
					{Name: "JSON", Extensions: []string{"json"}},
				},
			})
			if err != nil {
				if errors.Is(err, mygo.ErrCanceled) {
					a.postUI(func() { a.syncBusy.Set(false) })
					return
				}
				a.postUI(func() {
					a.syncBusy.Set(false)
					a.syncMessage.Set(a.trPeek("sync_error_failed"))
					a.syncMessageIsErr.Set(true)
				})
				return
			}
			if strings.TrimSpace(chosen) == "" {
				a.postUI(func() { a.syncBusy.Set(false) })
				return
			}
			count, expErr := a.exportBackupToFile(chosen)
			a.postUI(func() {
				a.syncBusy.Set(false)
				if expErr != nil {
					a.syncMessage.Set(a.trPeek("sync_error_failed"))
					a.syncMessageIsErr.Set(true)
					return
				}
				a.syncMessage.Set(a.trPeek("sync_export_success", count))
				a.syncMessageIsErr.Set(false)
			})
		}()
	}

	onImport := func() {
		if a.syncBusy.Peek() || a.eng == nil || a.eng.Sync == nil {
			return
		}
		a.FlushUsageNow()
		a.syncBusy.Set(true)
		a.syncMessage.Set("")
		a.syncMessageIsErr.Set(false)
		title := a.trPeek("sync_import")
		parentWin := a.Window()

		go func() {
			chosen, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: parentWin,
				Title:  title,
				Filters: []mygo.FileFilter{
					{Name: "JSON", Extensions: []string{"json"}},
				},
			})
			if err != nil {
				if errors.Is(err, mygo.ErrCanceled) {
					a.postUI(func() { a.syncBusy.Set(false) })
					return
				}
				a.postUI(func() {
					a.syncBusy.Set(false)
					a.syncMessage.Set(a.trPeek("sync_error_failed"))
					a.syncMessageIsErr.Set(true)
				})
				return
			}
			if len(chosen) == 0 || strings.TrimSpace(chosen[0]) == "" {
				a.postUI(func() { a.syncBusy.Set(false) })
				return
			}
			res, reloaded, impErr := a.importBackupFromFile(chosen[0])
			a.postUI(func() {
				a.syncBusy.Set(false)
				if impErr != nil {
					if contract.HasCode(impErr, contract.ErrInvalidArgument) {
						a.syncMessage.Set(a.trPeek("sync_error_invalid_file"))
					} else {
						a.syncMessage.Set(a.trPeek("sync_error_failed"))
					}
					a.syncMessageIsErr.Set(true)
					return
				}
				if reloaded != nil {
					a.applyReloadedSettings(*reloaded)
				}
				a.bumpLibrary()
				a.refreshUsageSummaryAsync()
				a.syncLANStatus.Set(a.eng.Sync.LANStatus())
				a.syncMessage.Set(a.trPeek("sync_import_success", res.ChangedCount))
				a.syncMessageIsErr.Set(false)
			})
		}()
	}

	onStartLANHost := func() {
		a.startLANHostAsync(true)
	}

	onStopLANHost := func() {
		if a.eng == nil || a.eng.Sync == nil {
			return
		}
		st := a.eng.Sync.StopLANHost()
		a.syncLANStatus.Set(st)
		a.syncShowPairCode.Set(false)
	}

	onRefreshPairCode := func() {
		if a.eng == nil || a.eng.Sync == nil {
			return
		}
		if st, err := a.eng.Sync.RefreshLANPairCode(); err == nil {
			a.syncLANStatus.Set(st)
			a.syncShowPairCode.Set(true)
		}
	}

	onToggleAutoListen := func() {
		if a.eng == nil || a.eng.Sync == nil {
			return
		}
		cur := a.syncLANStatus.Peek()
		next := !cur.AutoStart
		_ = a.eng.Sync.SetLANAutoStart(next)
		a.syncLANStatus.Set(a.eng.Sync.LANStatus())
		if next && !cur.Running {
			a.startLANHostAsync(false)
		}
	}

	updateScope := func(mutate func(*syncdata.SyncScope)) {
		if a.eng == nil || a.eng.Sync == nil {
			return
		}
		sc := a.eng.Sync.SyncScope()
		mutate(&sc)
		_ = a.eng.Sync.SetSyncScope(sc)
		a.syncLANStatus.Set(a.eng.Sync.LANStatus())
	}

	trustedPeersMemo := ui.NewMemoFunc(func() []syncdata.TrustedPeer {
		return a.syncLANStatus.Get().TrustedPeers
	}, func(_, _ []syncdata.TrustedPeer) bool { return false })

	ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
		// 卡片标题与说明
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.Refresh()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
				ui.Text(a.trBind("settings_data_sync")).Style(stCardTitle)
			})
			ui.Text(a.trBind("settings_data_sync_note")).Style(stMuted, s.LineHeight(1.45))
		})

		// 1. 局域网直连双向同步（标准 mDNS + 一次配对持久信任，TLS 1.3 加密）
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Text(a.trBind("sync_lan_title")).Style(stSectionTitle)
				ui.Box().Style(
					s.Padding(4, 10),
					s.Radius(12),
					s.Shrink(0),
					s.Dynamic(func() s.Attr {
						if a.syncLANStatus.Get().Running {
							return s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
						}
						return s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
					}),
				).Children(func() {
					ui.Text(func() string {
						if a.syncLANStatus.Get().Running {
							return a.tr("sync_lan_hosting")
						}
						return a.tr("sync_lan_idle")
					}).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.SingleLine(true))
				})
			})
			ui.Text(a.trBind("sync_lan_note")).Style(stMuted, s.LineHeight(1.45))

			// 克制的一行最近同步摘要
			ui.Show(func() bool { return a.syncLANStatus.Get().LastSyncAt > 0 }, func() {
				ui.Text(func() string {
					st := a.syncLANStatus.Get()
					if st.LastSyncAt <= 0 {
						return ""
					}
					timeStr := time.UnixMilli(st.LastSyncAt).Local().Format("2006-01-02 15:04")
					base := a.tr("sync_lan_last_sync", timeStr)
					if st.LastChanged > 0 {
						return base + " · " + a.tr("sync_lan_summary_updated", st.LastChanged)
					}
					return base + " · " + a.tr("sync_lan_up_to_date")
				}).Style(stMuted)
			})

			// 启动时自动等待同步开关
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(a.trBind("sync_lan_auto_listen")).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
					ui.Text(a.trBind("sync_lan_auto_listen_note")).Style(stMuted, s.LineHeight(1.45))
				})
				renderM3Switch(
					func() bool { return a.syncLANStatus.Get().AutoStart },
					a.trBind("sync_lan_auto_listen"),
					onToggleAutoListen,
				)
			})

			// 启动 / 停止 / 配对新设备操作行
			ui.Show(func() bool { return !a.syncLANStatus.Get().Running }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
					renderPrimaryBtn(a.trBind("sync_lan_start_host"), icons.Refresh(), onStartLANHost).Disabled(a.syncBusy.Get)
				})
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
					ui.Show(func() bool { return len(a.syncLANStatus.Get().TrustedPeers) > 0 }, func() {
						renderTonalBtn(a.trBind("sync_lan_pair_new"), icons.Add(), func() {
							if a.syncShowPairCode.Peek() {
								a.syncShowPairCode.Set(false)
							} else {
								onRefreshPairCode()
							}
						})
					})
					renderTonalBtn(a.trBind("sync_lan_stop_host"), icons.Close(), onStopLANHost)
				})
			})

			// 6 位一次性配对码与本机地址（采用 stModalInset 柔和凹陷面，无已配对设备时默认展开，已有配对设备时按需展开）
			ui.Show(func() bool {
				st := a.syncLANStatus.Get()
				return st.Running && (len(st.TrustedPeers) == 0 || a.syncShowPairCode.Get())
			}, func() {
				ui.Column().Style(stModalInset).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(a.trBind("sync_lan_pair_code")).Style(stMuted, s.FontSize(12))
							ui.Text(func() string {
								code := a.syncLANStatus.Get().PairCode
								if len(code) == 6 {
									return code[:3] + " " + code[3:]
								}
								return code
							}).Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)).Selectable()
						})
						renderTonalBtn(a.trBind("sync_lan_refresh_code"), icons.Refresh(), onRefreshPairCode)
					})

					ui.Show(func() bool { return len(a.syncLANStatus.Get().Addresses) > 0 }, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.Text(a.trBind("sync_lan_address_label")).Style(stMuted, s.FontSize(12))
							ui.Text(func() string {
								return strings.Join(a.syncLANStatus.Get().Addresses, "  ·  ")
							}).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text)).Selectable()
						})
					})
				})
			})

			// 已配对设备列表（采用 stModalInset 凹陷行，免配对码直连，可随时解除信任）
			ui.Show(func() bool { return len(a.syncLANStatus.Get().TrustedPeers) > 0 }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Text(a.trBind("sync_lan_paired_devices")).Style(stMuted, s.FontSize(12))
					ui.For(trustedPeersMemo, func(p syncdata.TrustedPeer) string {
						return p.DeviceID
					}, func(p syncdata.TrustedPeer) {
						peerID := p.DeviceID
						peerName := strings.TrimSpace(p.Name)
						if peerName == "" {
							peerName = "Android"
						}
						peerLast := p.LastSyncAt
						ui.Row().Style(
							stModalInset, s.Padding(12, 14), s.Radius(14),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
						).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(peerName).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
								if peerLast > 0 {
									ui.Text(func() string {
										return a.tr("sync_lan_last_sync", time.UnixMilli(peerLast).Local().Format("2006-01-02 15:04"))
									}).Style(stMuted, s.FontSize(11.5))
								}
							})
							renderTonalBtn(a.trBind("sync_lan_unpair"), icons.Delete(), func() {
								if a.eng == nil || a.eng.Sync == nil {
									return
								}
								_ = a.eng.Sync.RemoveTrustedPeer(peerID)
								a.syncLANStatus.Set(a.eng.Sync.LANStatus())
							})
						})
					})
				})
			})
		})

		ui.Box().Style(stDivider)

		// 2. 极简 3 项同步范围开关（默认全开；两端取交集，关闭项绝不触碰）
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Text(a.trBind("sync_scope_title")).Style(stSectionTitle)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("sync_scope_library")).Style(s.FontSize(13.5))
				renderM3Switch(
					func() bool { return a.syncLANStatus.Get().Scope.Library },
					a.trBind("sync_scope_library"),
					func() { updateScope(func(sc *syncdata.SyncScope) { sc.Library = !sc.Library }) },
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("sync_scope_usage")).Style(s.FontSize(13.5))
				renderM3Switch(
					func() bool { return a.syncLANStatus.Get().Scope.Usage },
					a.trBind("sync_scope_usage"),
					func() { updateScope(func(sc *syncdata.SyncScope) { sc.Usage = !sc.Usage }) },
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("sync_scope_preferences")).Style(s.FontSize(13.5))
				renderM3Switch(
					func() bool { return a.syncLANStatus.Get().Scope.Preferences },
					a.trBind("sync_scope_preferences"),
					func() { updateScope(func(sc *syncdata.SyncScope) { sc.Preferences = !sc.Preferences }) },
				)
			})
		})

		ui.Box().Style(stDivider)

		// 3. 本地备份（导出 / 导入并合并）
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Text(a.trBind("sync_local_backup")).Style(stSectionTitle)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
				renderTonalBtn(a.trBind("sync_export"), icons.Download(), onExport).Disabled(a.syncBusy.Get)
				renderTonalBtn(a.trBind("sync_import"), icons.Add(), onImport).Disabled(a.syncBusy.Get)
			})
		})

		// 同步与备份结果反馈条
		ui.Show(func() bool { return a.syncMessage.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 14),
				s.Radius(12),
				s.Align(s.Center),
				s.Gap(8),
				s.Dynamic(func() s.Attr {
					if a.syncMessageIsErr.Get() {
						return s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Danger))
					}
					return s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
				}),
			).Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.syncMessageIsErr.Get() {
						return icons.Warning()
					}
					return icons.Check()
				}).Style(s.Width(16), s.Height(16), s.Shrink(0))
				ui.Text(a.syncMessage).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.Grow(1))
			})
		})
	})
}

func (a *App) startLANHostAsync(userInitiated bool) {
	if a.syncBusy.Peek() || a.eng == nil || a.eng.Sync == nil {
		return
	}
	a.FlushUsageNow()
	if userInitiated {
		a.syncBusy.Set(true)
		a.syncMessage.Set("")
		a.syncMessageIsErr.Set(false)
	}

	go func() {
		st, err := a.eng.Sync.StartLANHost(syncdata.LANHostOptions{
			Device: "windows",
			OnBeforeMerge: func() {
				a.FlushUsageNow()
			},
			OnPaired: func(_ syncdata.TrustedPeer) {
				nextSt := a.eng.Sync.LANStatus()
				a.postUI(func() {
					a.syncLANStatus.Set(nextSt)
					a.syncShowPairCode.Set(false)
				})
			},
			OnMerged: func(res syncdata.LANSyncResult) {
				var reloaded *store.AppSettings
				if a.eng != nil && a.eng.Store != nil {
					if loaded, loadErr := a.eng.Store.GetSettings(); loadErr == nil {
						reloaded = &loaded
					}
				}
				nextSt := a.eng.Sync.LANStatus()
				a.postUI(func() {
					if reloaded != nil {
						a.applyReloadedSettings(*reloaded)
					}
					a.bumpLibrary()
					a.refreshUsageSummaryAsync()
					a.syncLANStatus.Set(nextSt)
					peer := strings.TrimSpace(res.PeerName)
					if peer == "" {
						peer = "Android"
					}
					if res.ClockSkewWarning {
						a.syncMessage.Set(a.trPeek("sync_lan_clock_skew_warn", res.MergedCount))
					} else {
						a.syncMessage.Set(a.trPeek("sync_lan_peer_synced", peer, res.ChangedCount))
					}
					a.syncMessageIsErr.Set(false)
				})
			},
		})
		a.postUI(func() {
			if userInitiated {
				a.syncBusy.Set(false)
			}
			if err != nil {
				if userInitiated {
					a.syncMessage.Set(a.formatSyncErrorPeek(err))
					a.syncMessageIsErr.Set(true)
				}
				return
			}
			a.syncLANStatus.Set(st)
		})
	}()
}

func (a *App) exportBackupToFile(path string) (int, error) {
	if a.eng == nil || a.eng.Sync == nil {
		return 0, errors.New("sync manager unavailable")
	}
	snap, err := a.eng.Sync.Export("windows")
	if err != nil {
		return 0, err
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return 0, err
	}
	raw = append(raw, '\n')
	if err := writeFileAtomic(path, raw, 0o600); err != nil {
		return 0, err
	}
	return syncdata.CountRecords(snap), nil
}

const maxImportBackupBytes = 16 << 20 // 16 MiB 单次导入上限，对齐 Android

func (a *App) importBackupFromFile(path string) (syncdata.ImportResult, *store.AppSettings, error) {
	if a.eng == nil || a.eng.Sync == nil {
		return syncdata.ImportResult{}, nil, errors.New("sync manager unavailable")
	}
	cleanPath := filepath.Clean(path)
	if info, err := os.Stat(cleanPath); err == nil && info.Size() > maxImportBackupBytes {
		return syncdata.ImportResult{}, nil, &contract.APIError{
			Code:   contract.ErrInvalidArgument,
			Detail: "backup file exceeds 16 MiB limit",
		}
	}
	f, err := os.Open(cleanPath)
	if err != nil {
		return syncdata.ImportResult{}, nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxImportBackupBytes+1))
	if err != nil {
		return syncdata.ImportResult{}, nil, err
	}
	if len(raw) > maxImportBackupBytes {
		return syncdata.ImportResult{}, nil, &contract.APIError{
			Code:   contract.ErrInvalidArgument,
			Detail: "backup file exceeds 16 MiB limit",
		}
	}
	res, err := a.eng.Sync.ImportJSON(raw)
	if err != nil {
		return syncdata.ImportResult{}, nil, err
	}
	var reloaded *store.AppSettings
	if a.eng.Store != nil {
		if loaded, loadErr := a.eng.Store.GetSettings(); loadErr == nil {
			reloaded = &loaded
		}
	}
	return res, reloaded, nil
}

func (a *App) formatSyncErrorPeek(err error) string {
	if err == nil {
		return ""
	}
	if contract.HasCode(err, contract.ErrSessionExpired) {
		return a.trPeek("error_session_expired")
	}
	if contract.HasCode(err, contract.ErrInvalidCredentials) {
		return a.trPeek("sync_lan_wrong_code")
	}
	if contract.HasCode(err, contract.ErrNetwork) {
		return a.formatUserErrorPeek(err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return a.formatUserErrorPeek(err)
	}
	return a.trPeek("sync_error_failed")
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	clean := filepath.Clean(path)
	dir := filepath.Dir(clean)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, ".missu-backup-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpPath, perm)
	if err := os.Rename(tmpPath, clean); err != nil {
		return err
	}
	cleanup = false
	return nil
}
