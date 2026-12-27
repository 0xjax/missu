package uiapp

import (
	"fmt"

	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderMineView 渲染「我的」宽屏主从双栏（对齐 MyHomeScreen.kt + DESIGN.md）：
// 左侧上方为 2 列实时计数 M3E Bento（收藏 / 历史），下方为分组行（使用统计含今日时长摘要 / 全局设置）；
// 右侧默认停留在本地「设置」（零远程预拉）。MissAV 源站账号入口归位于「影片库 → 影片设置」。
func (a *App) renderMineView() {
	countsMemo := ui.NewMemoFunc(func() [2]int {
		_ = a.libVer.Get()
		fav, hist := a.libraryCounts()
		return [2]int{fav, hist}
	}, func(x, y [2]int) bool { return x == y })

	formatCount := func(n int) string {
		if n <= 0 {
			return "—"
		}
		return fmt.Sprintf("%d", n)
	}

	renderBentoCard := func(secID, labelKey string, icon func() *ui.SVG, countFn func() int) {
		selected := func() bool { return a.mineSection.Get() == secID }
		ui.Column().Style(
			s.Grow(1), s.MinWidth(0), s.Padding(14), s.Gap(10), s.Radius(16),
			s.BorderWidth(1), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				if selected() {
					return s.Of(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent))
				}
				return s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border))
			}),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).OnClick(func() {
			a.mineSection.Set(secID)
			a.libTab.Set(secID)
			a.bumpLibrary()
		}).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Icon(icon()).Style(s.Width(20), s.Height(20), s.TextColor(func() s.Color {
					if selected() {
						return s.Palette.Accent
					}
					return s.Palette.TextMuted
				}))
				ui.Text(func() string { return formatCount(countFn()) }).Style(
					s.FontSize(18), s.FontWeight(s.Bold),
					s.TextColor(func() s.Color {
						if selected() {
							return s.Palette.Accent
						}
						return s.Palette.Text
					}),
				)
			})
			ui.Text(a.trBind(labelKey)).Style(
				s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true),
				s.TextColor(func() s.Color {
					if selected() {
						return s.Palette.Accent
					}
					return s.Palette.Text
				}),
			)
		})
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 左侧导航栏（276px 宽，Bento 摘要卡 + 分组设置/统计行）
		ui.Column().Style(
			s.Width(276),
			s.Height(s.Fill),
			s.Padding(20, 14),
			s.Gap(14),
			s.Shrink(0),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Text(a.trBind("nav_account")).Style(stPageTitle, s.Padding(0, 8, 2, 8))

			// 收藏 / 历史 实时计数 Bento 双卡
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				renderBentoCard("favorites", "saved_title", icons.Bookmarks, func() int { return countsMemo.Get()[0] })
				renderBentoCard("history", "history_title", icons.History, func() int { return countsMemo.Get()[1] })
			})

			// 分组导航面：使用统计（含今日使用时长）与全局设置
			ui.Column().Style(stGroupSurface).Children(func() {
				// 使用统计
				statsSelected := func() bool { return a.mineSection.Get() == "stats" }
				ui.Row().Style(
					stGroupRow,
					s.Dynamic(func() s.Attr {
						if statsSelected() {
							return s.Background(s.Palette.Selection)
						}
						return s.Of()
					}),
				).OnClick(func() {
					a.mineSection.Set("stats")
					a.refreshUsageSummaryAsync()
				}).Children(func() {
					ui.Icon(icons.BarChart()).Style(s.Width(20), s.Height(20), s.Shrink(0), s.TextColor(func() s.Color {
						if statsSelected() {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("usage_title")).Style(
							s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true),
							s.TextColor(func() s.Color {
								if statsSelected() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
						ui.Text(func() string {
							var ms int64
							if sum := a.usageSummary.Get(); sum != nil {
								ms = sum.TodayTotalMs
							}
							return a.tr("usage_home_title", a.formatDurationHuman(ms, a.currentLang()))
						}).Style(stMuted, s.FontSize(11.5), s.SingleLine(true))
					})
				})

				ui.Box().Style(stDivider)

				// 全局设置
				settingsSelected := func() bool {
					sec := a.mineSection.Get()
					return sec == "settings" || sec == ""
				}
				ui.Row().Style(
					stGroupRow,
					s.Dynamic(func() s.Attr {
						if settingsSelected() {
							return s.Background(s.Palette.Selection)
						}
						return s.Of()
					}),
				).OnClick(func() {
					a.mineSection.Set("settings")
				}).Children(func() {
					ui.Icon(icons.Settings()).Style(s.Width(20), s.Height(20), s.Shrink(0), s.TextColor(func() s.Color {
						if settingsSelected() {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("settings_title")).Style(
							s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true),
							s.TextColor(func() s.Color {
								if settingsSelected() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
						ui.Text(func() string {
							return a.tr("settings_appearance") + " · " + a.tr("settings_language")
						}).Style(stMuted, s.FontSize(11.5), s.SingleLine(true))
					})
				})
			})
		})

		// 右侧内容区（默认停留在本地设置）
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(a.mineSection.Get, func(sec string) {
				switch sec {
				case "favorites":
					a.renderLibraryContent("favorites", "favorites")
				case "history":
					a.renderLibraryContent("history", "history")
				case "stats":
					a.renderUsageStatsView(true)
				case "missav_account":
					a.renderMissavAccountView()
				default:
					a.renderSettingsView()
				}
			})
		})
	})
}
