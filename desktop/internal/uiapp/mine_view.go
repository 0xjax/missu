package uiapp

import (
	"fmt"

	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 「我的」顶部横向 Bento 目的地卡片静态样式（无边框 M3E 色调分层，悬停选中项不掉色）。
var (
	stMineTabBase = s.Of(
		s.Grow(1),
		s.MinWidth(140),
		s.MinHeight(58),
		s.Padding(12, 16),
		s.Gap(12),
		s.Radius(16),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
	)

	stMineTabUnselected = s.Of(
		s.Background(s.Palette.Surface),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	stMineTabSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)
)

// renderMineView 渲染「我的」全宽垂直工作区：
// 顶部为紧凑横向 4 卡 M3E Bento 导航条（收藏 / 历史 / 使用时间 / 设置），消除旧版 276px 空旷次级侧栏与重复标题；
// 下方为铺满全宽的内容区，默认停留在本地「设置」（零远程预拉，对齐 DESIGN.md）。
// MissAV 源站账号入口归位于「影片库 → 影片设置」。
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

	renderMineTab := func(
		labelKey string,
		isSelected func() bool,
		iconFn func() *ui.SVG,
		subtitleFn func() string,
		badgeFn func() string,
		onClick func(),
	) {
		ui.ButtonBase().
			Label(a.trBind(labelKey)).
			Style(stMineTabBase, s.Dynamic(func() s.Attr {
				if isSelected() {
					return stMineTabSelected
				}
				return stMineTabUnselected
			})).
			OnClick(onClick).
			Children(func() {
				ui.Icon(iconFn).Style(
					s.Width(20), s.Height(20), s.Shrink(0),
					s.TextColor(func() s.Color {
						if isSelected() {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}),
				)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(a.trBind(labelKey)).Style(
						s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true),
						s.TextColor(func() s.Color {
							if isSelected() {
								return s.Palette.Accent
							}
							return s.Palette.Text
						}),
					)
					if subtitleFn != nil {
						ui.Text(subtitleFn).Style(
							s.FontSize(11.5), s.SingleLine(true),
							s.TextColor(func() s.Color {
								if isSelected() {
									return s.Palette.Accent
								}
								return s.Palette.TextMuted
							}),
						)
					}
				})
				if badgeFn != nil {
					ui.Text(badgeFn).Style(
						s.Padding(3, 9),
						s.Radius(10),
						s.FontSize(12.5),
						s.FontWeight(s.Semibold),
						s.SingleLine(true),
						s.Shrink(0),
						s.Dynamic(func() s.Attr {
							if isSelected() {
								return s.Of(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Accent))
							}
							return s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
						}),
					)
				}
			})
	}

	favSelected := func() bool { return a.mineSection.Get() == "favorites" }
	histSelected := func() bool { return a.mineSection.Get() == "history" }
	statsSelected := func() bool { return a.mineSection.Get() == "stats" }
	settingsSelected := func() bool {
		sec := a.mineSection.Get()
		return sec == "settings" || sec == ""
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 1. 顶部紧凑横向 4 卡 Bento 目的地条
		ui.Box().Style(s.Width(s.Fill), s.Padding(16, 28, 12, 28), s.Shrink(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Stretch)).Children(func() {
				// 我的收藏
				renderMineTab(
					"saved_title",
					favSelected,
					func() *ui.SVG {
						if favSelected() {
							return icons.BookmarksFilled()
						}
						return icons.Bookmarks()
					},
					nil,
					func() string { return formatCount(countsMemo.Get()[0]) },
					func() {
						a.mineSection.Set("favorites")
						a.libTab.Set("favorites")
						a.bumpLibrary()
					},
				)

				// 历史记录
				renderMineTab(
					"history_title",
					histSelected,
					icons.History,
					nil,
					func() string { return formatCount(countsMemo.Get()[1]) },
					func() {
						a.mineSection.Set("history")
						a.libTab.Set("history")
						a.bumpLibrary()
					},
				)

				// 使用时间
				renderMineTab(
					"usage_title",
					statsSelected,
					icons.BarChart,
					func() string {
						var ms int64
						if sum := a.usageSummary.Get(); sum != nil {
							ms = sum.TodayTotalMs
						}
						return a.formatDurationHuman(ms, a.currentLang())
					},
					nil,
					func() {
						a.mineSection.Set("stats")
						a.refreshUsageSummaryAsync()
					},
				)

				// 设置
				renderMineTab(
					"settings_title",
					settingsSelected,
					icons.Settings,
					func() string {
						return a.tr("settings_appearance") + " · " + a.tr("settings_language")
					},
					nil,
					func() {
						a.mineSection.Set("settings")
					},
				)
			})
		})

		// 2. 下方全宽内容工作区（默认停留在本地设置，零远程预拉）
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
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
