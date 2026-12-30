package uiapp

import (
	"fmt"
	"math"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderUsageStatsView 渲染本地使用统计页（对齐 UsageStatsScreen.kt）：
// - 今日构成卡含占比百分比与清晰配色条；
// - 趋势范围支持按全部 / 5 类别过滤，近 7 天与近 30 天并排呈现，带区间总量/日均摘要、均值参考线、今日高亮与 0 时长不画假柱；
// - 无评判、无打卡、无数据时禁用清空按钮。
func (a *App) renderUsageStatsView(embedded bool) {
	c := ui.Current()
	scopeSig := ui.NewSignal("") // "" = 全部使用 | videos | novels | comics | literature | other

	cats := []struct {
		cat      contract.UsageCategory
		labelKey string
	}{
		{contract.UsageVideos, "nav_videos"},
		{contract.UsageNovels, "nav_novels"},
		{contract.UsageComics, "nav_comics"},
		{contract.UsageLiterature, "nav_literature"},
		{contract.UsageOther, "usage_category_other"},
	}

	dayMsForScope := func(rec contract.UsageDayRecord, scope string) int64 {
		if scope == "" {
			return rec.TotalMs
		}
		if rec.ByCategory == nil {
			return 0
		}
		return rec.ByCategory[contract.UsageCategory(scope)]
	}

	hasAnyUsage := func() bool {
		sum := a.usageSummary.Get()
		if sum == nil {
			return false
		}
		if sum.TodayTotalMs > 0 {
			return true
		}
		for _, r := range sum.Last30Days {
			if r.TotalMs > 0 {
				return true
			}
		}
		return false
	}

	renderTrendCard := func(titleKey string, days int) {
		const (
			plotHeight   float32 = 124
			barMaxHeight float32 = 102 // 顶部预留 22px 空间，确保均值参考线与标签胶囊绝不被裁切
			labelHeight  float32 = 18
		)
		barGap := float32(8)
		barMaxW := float32(28)
		if days == 30 {
			barGap = 3
			barMaxW = 12
		}

		// 统一统计口径：柱高与均值参考线共享同一 maxMs 下限（60s）与 barMaxHeight，杜绝比例漂移。
		calcTrendMetrics := func(sum *contract.UsageSummary, scope string) (recs []contract.UsageDayRecord, totalMs, avgMs, maxMs int64, hasData bool) {
			if sum == nil {
				return nil, 0, 0, 60_000, false
			}
			recs = sum.Last7Days
			if days == 30 {
				recs = sum.Last30Days
			}
			maxMs = 60_000
			for _, r := range recs {
				v := dayMsForScope(r, scope)
				totalMs += v
				if v > 0 {
					hasData = true
				}
				if v > maxMs {
					maxMs = v
				}
			}
			denom := int64(len(recs))
			if denom <= 0 {
				denom = int64(days)
			}
			avgMs = totalMs / denom
			return recs, totalMs, avgMs, maxMs, hasData
		}

		avgLineBottom := func(avgMs, maxMs int64) float32 {
			if maxMs <= 0 || avgMs <= 0 {
				return 0
			}
			px := float32(avgMs) / float32(maxMs) * barMaxHeight
			if px < 2 {
				px = 2
			}
			if px > barMaxHeight {
				px = barMaxHeight
			}
			return px
		}

		renderDateText := func(idx int) {
			isToday := idx == days-1
			ui.Text(func() string {
				sum := a.usageSummary.Get()
				if sum == nil {
					return ""
				}
				recs := sum.Last7Days
				if days == 30 {
					recs = sum.Last30Days
				}
				if idx >= len(recs) || len(recs[idx].Date) < 10 {
					return ""
				}
				return recs[idx].Date[5:]
			}).Style(
				s.FontSize(10.5),
				s.SingleLine(true),
				s.TextColor(func() s.Color {
					if isToday {
						return s.Palette.Text
					}
					return s.Palette.TextMuted
				}),
			)
		}

		ui.Column().Style(stCard, s.Grow(1), s.MinWidth(320), s.Padding(20), s.Gap(14)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(a.trBind(titleKey)).Style(stCardTitle)
				ui.Text(func() string {
					lang := a.currentLang()
					_, total, avg, _, _ := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
					return a.trLang(lang, "usage_period_summary", a.formatDurationHuman(total, lang), a.formatDurationHuman(avg, lang))
				}).Style(stMuted, s.FontSize(12))
			})

			// 绘图区（固定 124px 高，柱子与绝对定位均值参考线共享同一基线）+ 下方独立 18px X 轴日期槽
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(plotHeight)).Children(func() {
					// 0 基线细标尺
					ui.Box().Style(
						s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1),
						s.Background(s.Palette.Border), s.Opacity(0.55),
					)

					// 均值水平参考线（绝对定位，直接按 avg / maxMs * barMaxHeight 锚定底部，不干扰正常流）
					ui.Show(func() bool {
						_, _, avg, _, hasData := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
						return hasData && avg > 0
					}, func() {
						ui.Box().Style(
							s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(1),
							s.Background(s.Palette.TextMuted), s.Opacity(0.42),
							s.Dynamic(func() s.Attr {
								_, _, avg, maxMs, _ := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
								return s.Bottom(avgLineBottom(avg, maxMs))
							}),
						)
					})

					// 柱列区：全部柱子严格在固定 plotHeight 高度内贴底对齐，彻底消除 30 天图标签推高柱体错位
					ui.Row().Style(
						s.Width(s.Fill), s.Height(plotHeight), s.Align(s.End), s.Gap(barGap),
					).Children(func() {
						for i := 0; i < days; i++ {
							idx := i
							isToday := idx == days-1
							ui.Column().Style(
								s.Grow(1), s.Width(0), s.Height(plotHeight), s.Justify(s.End), s.Align(s.Center),
							).Children(func() {
								ui.Box().Style(
									s.Width(s.Fill),
									s.MaxWidth(barMaxW),
									s.Radius(4),
									s.Dynamic(func() s.Attr {
										scope := scopeSig.Get()
										recs, _, _, maxMs, _ := calcTrendMetrics(a.usageSummary.Get(), scope)
										if idx >= len(recs) {
											return s.Height(0)
										}
										val := dayMsForScope(recs[idx], scope)
										if val <= 0 {
											// 零使用日绝不画假柱，仅留 2px 低对比度基线点
											return s.Of(s.Height(2), s.Background(s.Palette.Border), s.Opacity(0.5))
										}
										h := float32(val) / float32(maxMs) * barMaxHeight
										if h < 4 {
											h = 4
										}
										barColor := s.Palette.Accent
										if scope != "" {
											barColor = theme.UsageChartFor(c.Theme().Dark).ColorForCategory(scope)
										}
										op := float32(0.55)
										if isToday {
											op = 1.0
										}
										return s.Of(s.Height(h), s.Background(barColor), s.Opacity(op))
									}),
								).Tooltip(func() string {
									sum := a.usageSummary.Get()
									if sum == nil {
										return ""
									}
									recs := sum.Last7Days
									if days == 30 {
										recs = sum.Last30Days
									}
									if idx >= len(recs) {
										return ""
									}
									val := dayMsForScope(recs[idx], scopeSig.Get())
									return a.tr("usage_day_description", recs[idx].Date, a.formatDurationHuman(val, a.currentLang()))
								})
							})
						}
					})

					// 均值参考线右侧微小数值胶囊（随参考线高度同步定位）
					ui.Show(func() bool {
						_, _, avg, _, hasData := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
						return hasData && avg > 0
					}, func() {
						ui.Box().Style(
							s.Position(s.Absolute), s.Right(0),
							s.Padding(1, 6), s.Radius(6),
							s.Background(s.Palette.SurfaceHover),
							s.Dynamic(func() s.Attr {
								_, _, avg, maxMs, _ := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
								return s.Bottom(avgLineBottom(avg, maxMs) + 3)
							}),
						).Children(func() {
							ui.Text(func() string {
								lang := a.currentLang()
								_, _, avg, _, _ := calcTrendMetrics(a.usageSummary.Get(), scopeSig.Get())
								return a.formatDurationHuman(avg, lang)
							}).Style(
								s.FontSize(10), s.FontWeight(s.Medium),
								s.TextColor(s.Palette.TextMuted), s.SingleLine(true),
							)
						})
					})
				})

				// 固定 18px 高度的独立 X 轴日期行（7 天逐列对齐；30 天起/中/末三点完整展示不挤压换行）
				if days == 7 {
					ui.Row().Style(s.Width(s.Fill), s.Height(labelHeight), s.Gap(barGap)).Children(func() {
						for i := 0; i < days; i++ {
							idx := i
							ui.Box().Style(
								s.Grow(1), s.Width(0), s.Height(labelHeight),
								s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								renderDateText(idx)
							})
						}
					})
				} else {
					ui.Row().Style(
						s.Width(s.Fill), s.Height(labelHeight), s.Align(s.Center), s.Justify(s.SpaceBetween),
					).Children(func() {
						ui.Box().Style(s.Height(labelHeight), s.Align(s.Start), s.Justify(s.Center)).Children(func() {
							renderDateText(0)
						})
						ui.Box().Style(s.Height(labelHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							renderDateText(days / 2)
						})
						ui.Box().Style(s.Height(labelHeight), s.Align(s.End), s.Justify(s.Center)).Children(func() {
							renderDateText(days - 1)
						})
					})
				}
			})
		})
	}

	renderCenteredScrollPage(960, 28, 36, 20, func() {
		// 页头与清空按钮（无记录时禁用）
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(a.trBind("usage_title")).Style(stPageTitle)
				ui.Text(a.trBind("usage_privacy_note")).Style(stMuted, s.LineHeight(1.45))
			})
			renderTonalBtn(
				a.trBind("common_clear"),
				icons.Delete(),
				func() {
					a.openConfirm(ConfirmSpec{
						Title:        a.trPeek("usage_clear_dialog_title"),
						Description:  a.trPeek("usage_clear_dialog_body"),
						ConfirmLabel: a.trPeek("common_clear"),
						IsDanger:     true,
						OnConfirm: func() {
							if a.eng != nil && a.eng.Store != nil {
								_ = a.eng.Store.ClearUsage()
								a.refreshUsageSummaryAsync()
							}
						},
					})
				},
			).Disabled(func() bool { return !hasAnyUsage() })
		})

		// 今日总时长与分类占比卡（含精确百分比）
		ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(a.trBind("usage_today")).Style(stSectionTitle)
					ui.Text(func() string {
						sum := a.usageSummary.Get()
						if sum == nil {
							return a.formatDurationHuman(0, a.currentLang())
						}
						return a.formatDurationHuman(sum.TodayTotalMs, a.currentLang())
					}).Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				})
				ui.Column().Style(s.Gap(4), s.Align(s.End)).Children(func() {
					ui.Text(a.trBind("usage_last_7_days")).Style(stSectionTitle)
					ui.Text(func() string {
						lang := a.currentLang()
						sum := a.usageSummary.Get()
						var avgMs int64
						if sum != nil {
							avgMs = sum.Last7DaysAvgMs
						}
						return a.trLang(lang, "usage_daily_average", a.formatDurationHuman(avgMs, lang))
					}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				})
			})

			// 分类占比条（底槽使用 SurfaceHover，确保在浅色纯白卡片上清晰可辨）
			ui.Row().Style(
				s.Width(s.Fill), s.Height(14), s.Radius(7),
				s.Background(s.Palette.SurfaceHover), s.Overflow(s.Clip), s.Gap(2),
			).Children(func() {
				for _, item := range cats {
					item := item
					ui.Box().Style(
						s.Height(s.Fill),
						s.Dynamic(func() s.Attr {
							chart := theme.UsageChartFor(c.Theme().Dark)
							sum := a.usageSummary.Get()
							if sum == nil || sum.TodayTotalMs <= 0 {
								return s.Of(s.Width(0))
							}
							ms := sum.TodayByCategory[item.cat]
							if ms <= 0 {
								return s.Of(s.Width(0))
							}
							pct := float32(ms) * 100 / float32(sum.TodayTotalMs)
							return s.Of(s.Width(s.Percent(pct)), s.Background(chart.ColorForCategory(string(item.cat))))
						}),
					)
				}
			})

			// 分类图例、精确时长与百分比占比
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(14)).Children(func() {
				for _, item := range cats {
					item := item
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(
							s.Width(10), s.Height(10), s.Radius(5),
							s.Background(func() s.Color {
								return theme.UsageChartFor(c.Theme().Dark).ColorForCategory(string(item.cat))
							}),
						)
						ui.Text(a.trBind(item.labelKey)).Style(s.FontSize(12.5), s.TextColor(s.Palette.Text))
						ui.Text(func() string {
							sum := a.usageSummary.Get()
							var ms, total int64
							if sum != nil {
								ms = sum.TodayByCategory[item.cat]
								total = sum.TodayTotalMs
							}
							dur := a.formatDurationHuman(ms, a.currentLang())
							if total > 0 && ms > 0 {
								pct := int(math.Round(float64(ms) * 100 / float64(total)))
								return fmt.Sprintf("%s · %d%%", dur, pct)
							}
							return dur
						}).Style(stMuted)
					})
				}
			})
		})

		// 趋势范围分类筛选条（全部使用 + 5 分类，同时联动近 7 天与近 30 天卡片）
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("usage_trend_scope")).Style(stSectionTitle, s.Padding(0, 4))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				renderSegmentTab(
					a.trBind("usage_category_all"),
					func() bool { return scopeSig.Get() == "" },
					func() { scopeSig.Set("") },
					s.Height(30),
				)
				for _, item := range cats {
					item := item
					id := string(item.cat)
					renderSegmentTab(
						a.trBind(item.labelKey),
						func() bool { return scopeSig.Get() == id },
						func() { scopeSig.Set(id) },
						s.Height(30),
					)
				}
			})
		})

		// 近 7 天与近 30 天并排双卡（自动换行适配窄窗）
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(16)).Children(func() {
			renderTrendCard("usage_last_7_days", 7)
			renderTrendCard("usage_last_30_days", 30)
		})
	})
}
