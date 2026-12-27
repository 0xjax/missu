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
		ui.Column().Style(stCard, s.Grow(1), s.MinWidth(320), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(a.trBind(titleKey)).Style(stCardTitle)
				ui.Text(func() string {
					lang := a.currentLang()
					sum := a.usageSummary.Get()
					scope := scopeSig.Get()
					if sum == nil {
						return a.trLang(lang, "usage_period_summary", a.formatDurationHuman(0, lang), a.formatDurationHuman(0, lang))
					}
					recs := sum.Last7Days
					if days == 30 {
						recs = sum.Last30Days
					}
					var total int64
					for _, r := range recs {
						total += dayMsForScope(r, scope)
					}
					denom := int64(len(recs))
					if denom <= 0 {
						denom = int64(days)
					}
					avg := total / denom
					return a.trLang(lang, "usage_period_summary", a.formatDurationHuman(total, lang), a.formatDurationHuman(avg, lang))
				}).Style(stMuted, s.FontSize(12))
			})

			// 柱状图 + 均值参考线
			ui.Box().Style(s.Width(s.Fill), s.Height(156), s.Padding(8, 0, 0, 0)).Children(func() {
				// 均值水平参考线（区间总时长 > 0 时展示）
				ui.Show(func() bool {
					sum := a.usageSummary.Get()
					if sum == nil {
						return false
					}
					recs := sum.Last7Days
					if days == 30 {
						recs = sum.Last30Days
					}
					scope := scopeSig.Get()
					for _, r := range recs {
						if dayMsForScope(r, scope) > 0 {
							return true
						}
					}
					return false
				}, func() {
					ui.Box().Style(
						s.Width(s.Fill), s.Height(1),
						s.Background(s.Palette.Border),
						s.Dynamic(func() s.Attr {
							sum := a.usageSummary.Get()
							if sum == nil {
								return s.Margin(0)
							}
							recs := sum.Last7Days
							if days == 30 {
								recs = sum.Last30Days
							}
							scope := scopeSig.Get()
							var total, maxMs int64
							for _, r := range recs {
								v := dayMsForScope(r, scope)
								total += v
								if v > maxMs {
									maxMs = v
								}
							}
							if maxMs <= 0 || len(recs) == 0 {
								return s.Margin(0)
							}
							avg := float32(total) / float32(len(recs))
							ratio := avg / float32(maxMs)
							topOffset := (1 - ratio) * 112
							return s.Margin(topOffset, 0, 0, 0)
						}),
					)
				})

				ui.Row().Style(
					s.Width(s.Fill), s.Height(s.Fill), s.Align(s.End), s.Gap(func() float32 {
						if days == 30 {
							return 3
						}
						return 8
					}()),
				).Children(func() {
					for i := 0; i < days; i++ {
						idx := i
						isToday := idx == days-1
						ui.Column().Style(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Box().Style(
								s.Width(s.Fill),
								s.MaxWidth(func() float32 {
									if days == 30 {
										return 12
									}
									return 28
								}()),
								s.Radius(4),
								s.Dynamic(func() s.Attr {
									sum := a.usageSummary.Get()
									scope := scopeSig.Get()
									if sum == nil {
										return s.Height(0)
									}
									recs := sum.Last7Days
									if days == 30 {
										recs = sum.Last30Days
									}
									if idx >= len(recs) {
										return s.Height(0)
									}
									val := dayMsForScope(recs[idx], scope)
									if val <= 0 {
										// 零使用日绝不画假柱，仅留 2px 低对比度基线点
										return s.Of(s.Height(2), s.Background(s.Palette.Border), s.Opacity(0.5))
									}
									var maxMs int64 = 60_000
									for _, r := range recs {
										if v := dayMsForScope(r, scope); v > maxMs {
											maxMs = v
										}
									}
									h := float32(val) / float32(maxMs) * 112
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

							if days == 7 || idx == 0 || idx == days/2 || idx == days-1 {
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
								}).Style(s.FontSize(10.5), s.TextColor(func() s.Color {
									if isToday {
										return s.Palette.Text
									}
									return s.Palette.TextMuted
								}))
							}
						})
					}
				})
			})
		})
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(960), s.Padding(24, 32), s.Gap(18)).Children(func() {
			// 页头与清空按钮（无记录时禁用）
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(a.trBind("usage_title")).Style(stPageTitle)
					ui.Text(a.trBind("usage_privacy_note")).Style(stMuted)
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
			ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(14)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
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

				// 分类占比条
				ui.Row().Style(
					s.Width(s.Fill), s.Height(14), s.Radius(7),
					s.Background(s.Palette.Background), s.Overflow(s.Clip), s.Gap(2),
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
				ui.Text(a.trBind("usage_trend_scope")).Style(stSectionTitle)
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
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(14)).Children(func() {
				renderTrendCard("usage_last_7_days", 7)
				renderTrendCard("usage_last_30_days", 30)
			})
		})
	})
}
