package uiapp

import (
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type builtInGuide struct {
	ID          string
	CategoryKey string
	TitleKey    string
	SummaryKey  string
	BodyKey     string
	Icon        func() *ui.SVG
}

var builtInGuides = []builtInGuide{
	{
		ID:          "desire",
		CategoryKey: "guide_desire_category",
		TitleKey:    "guide_desire_title",
		SummaryKey:  "guide_desire_summary",
		BodyKey:     "guide_desire_body",
		Icon:        icons.Brightness6,
	},
	{
		ID:          "intimacy",
		CategoryKey: "guide_intimacy_category",
		TitleKey:    "guide_intimacy_title",
		SummaryKey:  "guide_intimacy_summary",
		BodyKey:     "guide_intimacy_body",
		Icon:        icons.FavoriteBorder,
	},
	{
		ID:          "attention",
		CategoryKey: "guide_attention_category",
		TitleKey:    "guide_attention_title",
		SummaryKey:  "guide_attention_summary",
		BodyKey:     "guide_attention_body",
		Icon:        icons.AutoStories,
	},
}

func guideByID(id string) builtInGuide {
	for _, g := range builtInGuides {
		if g.ID == id {
			return g
		}
	}
	return builtInGuides[0]
}

// selectHomeIntroKeys 与 Android HomeIntroContent.kt 100% 同构：本地规则决定标题与导语键。
func selectHomeIntroKeys(now time.Time, sum *contract.UsageSummary) (titleKey, bodyKey string) {
	scenario := ""
	scenarioOrd := 0
	if sum != nil && sum.ContentActiveDays7 >= 3 && sum.ContentTotalMs7 >= 30*60_000 {
		switch sum.DominantCategory7 {
		case contract.UsageLiterature:
			scenario, scenarioOrd = "literature", 4
		case contract.UsageVideos:
			scenario, scenarioOrd = "videos", 5
		case contract.UsageComics, contract.UsageNovels:
			scenario, scenarioOrd = "comics", 6
		default:
			scenario, scenarioOrd = "balanced", 7
		}
	} else {
		h := now.Hour()
		switch {
		case h >= 5 && h <= 10:
			scenario, scenarioOrd = "morning", 0
		case h >= 11 && h <= 17:
			scenario, scenarioOrd = "daytime", 1
		case h >= 18 && h <= 22:
			scenario, scenarioOrd = "evening", 2
		default:
			scenario, scenarioOrd = "night", 3
		}
	}
	epochDay := now.Unix() / 86400
	variant := int((epochDay + int64(scenarioOrd)) % 2)
	if variant < 0 {
		variant = -variant
	}
	switch scenario {
	case "morning":
		if variant == 0 {
			return "home_intro_title", "home_intro_body"
		}
		return "home_intro_morning_2_title", "home_intro_morning_2_body"
	case "daytime":
		if variant == 0 {
			return "home_intro_daytime_1_title", "home_intro_daytime_1_body"
		}
		return "home_intro_daytime_2_title", "home_intro_daytime_2_body"
	case "evening":
		if variant == 0 {
			return "home_intro_evening_1_title", "home_intro_evening_1_body"
		}
		return "home_intro_evening_2_title", "home_intro_evening_2_body"
	case "night":
		if variant == 0 {
			return "home_intro_night_1_title", "home_intro_night_1_body"
		}
		return "home_intro_night_2_title", "home_intro_night_2_body"
	case "literature":
		if variant == 0 {
			return "home_intro_literature_1_title", "home_intro_literature_1_body"
		}
		return "home_intro_literature_2_title", "home_intro_literature_2_body"
	case "videos":
		if variant == 0 {
			return "home_intro_videos_1_title", "home_intro_videos_1_body"
		}
		return "home_intro_videos_2_title", "home_intro_videos_2_body"
	case "comics":
		if variant == 0 {
			return "home_intro_comics_1_title", "home_intro_comics_1_body"
		}
		return "home_intro_comics_2_title", "home_intro_comics_2_body"
	default:
		if variant == 0 {
			return "home_intro_balanced_1_title", "home_intro_balanced_1_body"
		}
		return "home_intro_balanced_2_title", "home_intro_balanced_2_body"
	}
}

func (a *App) shuffleHomeArticle() {
	if a.eng == nil || a.eng.Articles == nil {
		return
	}
	curID := ""
	if cur := a.homeArticle.Peek(); cur != nil {
		curID = cur.ID
	}
	a.articleMu.Lock()
	next := a.eng.Articles.SelectNext(curID, a.articleRecent, a.articleRng)
	if next != nil {
		a.articleRecent = append(a.articleRecent, next.ID)
		if len(a.articleRecent) > 32 {
			a.articleRecent = a.articleRecent[len(a.articleRecent)-16:]
		}
	}
	a.articleMu.Unlock()
	if next != nil {
		a.homeArticle.Set(next)
	}
}

// renderHomeView 渲染首页宽屏主从双栏（零远程请求、零成人封面）。
func (a *App) renderHomeView() {
	c := ui.Current()
	bootTime := time.Now()
	usageCats := []contract.UsageCategory{
		contract.UsageVideos,
		contract.UsageNovels,
		contract.UsageComics,
		contract.UsageLiterature,
		contract.UsageOther,
	}

	activeCardAttr := func(active bool) s.Attr {
		if active {
			return s.Of(
				s.Background(s.Palette.Selection),
				s.Hover(s.Background(s.Palette.Selection)),
				s.Pressed(s.Background(s.Palette.Selection)),
			)
		}
		return s.Of()
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// 左侧主栏：导语 + 压力出口 + 今日使用（含今日分类构成条）+ 三指南 + 随机本地文章
		ui.ScrollView().Style(
			s.Width(412),
			s.MinWidth(352),
			s.MaxWidth(420),
			s.Height(s.Fill),
			s.Background(s.Palette.Background),
			s.Shrink(0),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 20), s.Gap(14)).Children(func() {
				// 1. 本地时间/使用感知导语卡
				ui.Column().Style(stCard, s.Width(s.Fill), s.Padding(20), s.Gap(8)).Children(func() {
					ui.Text(a.trBind("home_intro_kicker")).Style(
						s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent),
					)
					ui.Text(func() string {
						tk, _ := selectHomeIntroKeys(bootTime, a.usageSummary.Get())
						return a.tr(tk)
					}).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.LineHeight(1.35))
					ui.Text(func() string {
						_, bk := selectHomeIntroKeys(bootTime, a.usageSummary.Get())
						return a.tr(bk)
					}).Style(s.FontSize(13.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.65))
				})

				// 2. 压力出口入口卡（不追踪、不记录）
				ui.Box().Style(stInteractiveCard, s.Width(s.Fill), s.Padding(16, 18), s.Dynamic(func() s.Attr {
					return activeCardAttr(a.homeRightMode.Get() == "pressure")
				})).OnClick(func() {
					a.homeRightMode.Set("pressure")
				}).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(a.trBind("support_title")).Style(stCardTitle)
							ui.Text(a.trBind("support_home_body")).Style(stMuted, s.LineHeight(1.45))
						})
						ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
					})
				})

				// 3. 今日/近7日使用摘要卡（含今日分类构成细条）
				ui.Column().Style(stInteractiveCard, s.Width(s.Fill), s.Padding(16, 18), s.Gap(10), s.Dynamic(func() s.Attr {
					return activeCardAttr(a.homeRightMode.Get() == "stats")
				})).OnClick(func() {
					a.homeRightMode.Set("stats")
					a.refreshUsageSummaryAsync()
				}).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Icon(icons.BarChart()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent), s.Shrink(0))
								ui.Text(func() string {
									lang := a.currentLang()
									sum := a.usageSummary.Get()
									var todayMs int64
									if sum != nil {
										todayMs = sum.TodayTotalMs
									}
									return a.trLang(lang, "usage_home_title", a.formatDurationHuman(todayMs, lang))
								}).Style(stCardTitle)
							})
							ui.Text(func() string {
								lang := a.currentLang()
								sum := a.usageSummary.Get()
								var avgMs int64
								if sum != nil {
									avgMs = sum.Last7DaysAvgMs
								}
								return a.trLang(lang, "usage_home_body", a.formatDurationHuman(avgMs, lang))
							}).Style(stMuted)
						})
						ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
					})

					// 固定渲染 5px 构成条底槽（使用 SurfaceHover 确保浅色纯白卡片上清晰可见，0 CLS）。
					ui.Row().Style(
						s.Width(s.Fill), s.Height(5), s.Radius(3),
						s.Background(s.Palette.SurfaceHover), s.Overflow(s.Clip), s.Gap(2),
					).Children(func() {
						for _, cat := range usageCats {
							cat := cat
							ui.Box().Style(
								s.Height(s.Fill),
								s.Dynamic(func() s.Attr {
									sum := a.usageSummary.Get()
									if sum == nil || sum.TodayTotalMs <= 0 {
										return s.Width(0)
									}
									ms := sum.TodayByCategory[cat]
									if ms <= 0 {
										return s.Width(0)
									}
									pct := float32(ms) * 100 / float32(sum.TodayTotalMs)
									return s.Of(s.Width(s.Percent(pct)), s.Background(theme.UsageChartFor(c.Theme().Dark).ColorForCategory(string(cat))))
								}),
							)
						}
					})
				})

				// 4. 三篇内置指南（等宽等高三列小卡，柔和图标徽章 + 精简标题，无边框抖动）
				ui.Text(a.trBind("home_guides_title")).Style(stSectionTitle, s.Padding(2, 4, 0, 4))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(10)).Children(func() {
					for _, g := range builtInGuides {
						g := g
						isActive := func() bool {
							return a.homeRightMode.Get() == "guide" && a.homeGuideID.Get() == g.ID
						}
						ui.Column().Style(
							stInteractiveCard,
							s.Grow(1), s.Width(0), s.MinHeight(86), s.Padding(12, 10), s.Radius(14),
							s.Gap(8), s.Align(s.Start), s.Justify(s.SpaceBetween),
							s.Dynamic(func() s.Attr {
								return activeCardAttr(isActive())
							}),
						).OnClick(func() {
							a.homeGuideID.Set(g.ID)
							a.homeRightMode.Set("guide")
						}).Children(func() {
							ui.Box().Style(
								s.Width(32), s.Height(32), s.Radius(10),
								s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
								s.Dynamic(func() s.Attr {
									if isActive() {
										return s.Background(s.Palette.Surface)
									}
									return s.Background(s.Palette.Selection)
								}),
							).Children(func() {
								ui.Icon(g.Icon()).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
							})
							ui.Text(a.trBind(g.CategoryKey)).Style(
								s.FontSize(12.5), s.FontWeight(s.Semibold), s.LineHeight(1.35),
								s.TextColor(func() s.Color {
									if isActive() {
										return s.Palette.Accent
									}
									return s.Palette.Text
								}),
							)
						})
					}
				})

				// 5. 随机公开文章卡（显式「换一篇」才切换）
				ui.Show(func() bool { return a.homeArticle.Get() != nil }, func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(2, 0, 0, 4)).Children(func() {
						ui.Text(a.trBind("home_articles_title")).Style(stSectionTitle)
						renderTonalBtn(a.trBind("article_shuffle"), icons.Refresh(), func() { a.shuffleHomeArticle() }, s.Height(30), s.Padding(0, 12))
					})

					ui.Column().Style(stInteractiveCard, s.Width(s.Fill), s.Padding(16, 18), s.Gap(8), s.Dynamic(func() s.Attr {
						return activeCardAttr(a.homeRightMode.Get() == "article")
					})).OnClick(func() {
						a.homeRightMode.Set("article")
					}).Children(func() {
						ui.Text(func() string {
							if art := a.homeArticle.Get(); art != nil {
								return art.Category
							}
							return ""
						}).Style(stBadge, s.AlignSelf(s.Start))
						ui.Text(func() string {
							if art := a.homeArticle.Get(); art != nil {
								return art.Title
							}
							return ""
						}).Style(stCardTitle, s.LineHeight(1.35))
						ui.Text(func() string {
							if art := a.homeArticle.Get(); art != nil {
								return art.Summary
							}
							return ""
						}).Style(stMuted, s.LineHeight(1.55))
					})
				})
			})
		})

		// 右侧详情阅读窗格（无刷新、无缝切换指南 / 文章 / 压力出口 / 使用统计）
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(a.homeRightMode.Get, func(mode string) {
				switch mode {
				case "article":
					a.renderHomeArticlePane()
				case "pressure":
					a.renderPressureExitView(true)
				case "stats":
					a.renderUsageStatsView(true)
				default:
					a.renderHomeGuidePane()
				}
			})
		})
	})
}

func (a *App) renderHomeGuidePane() {
	scroll := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(s.Palette.SurfaceHover), s.Shrink(0)).Children(func() {
			ui.Box().Style(s.Height(s.Fill), s.Background(s.Palette.Accent), s.Dynamic(func() s.Attr {
				maxY := scroll.MaxY()
				if maxY <= 1 {
					return s.Width(s.Percent(0))
				}
				frac := max(float32(0), min(float32(1), scroll.Y()/maxY))
				return s.Width(s.Percent(frac * 100))
			}))
		})
		renderCenteredScrollPageWithTrack(scroll, 740, 32, 40, 18, func() {
			ui.DynamicOn(a.homeGuideID.Get, func(id string) {
				g := guideByID(id)
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Box().Style(
						s.Width(30), s.Height(30), s.Radius(9),
						s.Background(s.Palette.Selection),
						s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
					).Children(func() {
						ui.Icon(g.Icon()).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
					})
					renderTagPill(a.trBind(g.CategoryKey), nil)
					renderTagPill(a.trBind("guide_read_time"), nil)
				})
				ui.Text(a.trBind(g.TitleKey)).Style(
					s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.LineHeight(1.3),
				)
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch)).Children(func() {
					ui.Box().Style(s.Width(3), s.Radius(2), s.Background(s.Palette.Accent), s.Shrink(0))
					ui.Text(a.trBind(g.SummaryKey)).Style(
						s.FontSize(15), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.7), s.Grow(1),
					)
				})
				ui.Box().Style(stDivider)

				// 从统一四语 i18n string-array 读取正文（完整支持 en / zh-Hans / zh-Hant / ja）
				ui.DynamicOn(a.currentLang, func(lang string) {
					for _, p := range i18n.Array(lang, g.BodyKey) {
						ui.Text(p).Style(s.FontSize(15.5), s.TextColor(s.Palette.Text), s.LineHeight(1.9)).Selectable()
					}
				})
			})
		})
	})
}

func (a *App) renderHomeArticlePane() {
	scroll := ui.NewScrollState()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(s.Palette.SurfaceHover), s.Shrink(0)).Children(func() {
			ui.Box().Style(s.Height(s.Fill), s.Background(s.Palette.Accent), s.Dynamic(func() s.Attr {
				maxY := scroll.MaxY()
				if maxY <= 1 {
					return s.Width(s.Percent(0))
				}
				frac := max(float32(0), min(float32(1), scroll.Y()/maxY))
				return s.Width(s.Percent(frac * 100))
			}))
		})
		renderCenteredScrollPageWithTrack(scroll, 740, 32, 40, 18, func() {
			ui.DynamicOn(func() string {
				if art := a.homeArticle.Get(); art != nil {
					return art.ID
				}
				return ""
			}, func(_ string) {
				art := a.homeArticle.Peek()
				if art == nil {
					renderEmptyState(icons.AutoStories(), a.trBind("home_articles_title"), a.trBind("library_empty"), nil, nil)
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					renderTagPill(art.Category, nil)
					renderTonalBtn(a.trBind("article_shuffle"), icons.Refresh(), func() { a.shuffleHomeArticle() }, s.Height(32), s.Padding(0, 12))
				})
				ui.Text(art.Title).Style(
					s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.LineHeight(1.3),
				).Selectable()
				if art.Summary != "" {
					// 导语引言竖条（对齐 ArticleScreen.kt）
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch)).Children(func() {
						ui.Box().Style(s.Width(3), s.Radius(2), s.Background(s.Palette.Accent), s.Shrink(0))
						ui.Text(art.Summary).Style(
							s.FontSize(15), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.7), s.Grow(1),
						).Selectable()
					})
				}
				ui.Box().Style(stDivider)
				for _, p := range art.Paragraphs {
					ui.Text(p).Style(s.FontSize(15.5), s.TextColor(s.Palette.Text), s.LineHeight(1.9)).Selectable()
				}
			})
		})
	})
}

// renderPressureExitView 渲染压力出口页（宽屏 2×2 网格四种平级选择，零记录、零评判、不拦截任何入口）。
func (a *App) renderPressureExitView(embedded bool) {
	type choice struct {
		titleKey string
		bodyKey  string
		icon     func() *ui.SVG
		isRead   bool
	}
	choices := []choice{
		{"support_body_title", "support_body_text", icons.Brightness6, false},
		{"support_environment_title", "support_environment_text", icons.Explore, false},
		{"support_contact_title", "support_contact_text", icons.Person, false},
		{"support_read_title", "support_read_text", icons.AutoStories, true},
	}

	renderCenteredScrollPage(840, 32, 40, 20, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("support_page_title")).Style(
				s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.LineHeight(1.3),
			)
			ui.Text(a.trBind("support_intro")).Style(
				s.FontSize(14.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.65),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(14), s.Align(s.Stretch)).Children(func() {
			for _, ch := range choices {
				ch := ch
				cardStyle := stCard
				if ch.isRead {
					cardStyle = stInteractiveCard
				}
				box := ui.Column().Style(cardStyle, s.Grow(1), s.MinWidth(320), s.Padding(20), s.Gap(12))
				if ch.isRead {
					box.OnClick(func() {
						if a.homeArticle.Peek() == nil {
							a.shuffleHomeArticle()
						}
						if embedded {
							a.homeRightMode.Set("article")
						} else {
							a.switchTopTab(RouteHome)
							a.homeRightMode.Set("article")
						}
					})
				}
				box.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Box().Style(
								s.Width(36), s.Height(36), s.Radius(11),
								s.Background(s.Palette.Selection),
								s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
							).Children(func() {
								ui.Icon(ch.icon()).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Accent))
							})
							ui.Text(a.trBind(ch.titleKey)).Style(stCardTitle)
						})
						if ch.isRead {
							ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
						}
					})
					ui.Text(a.trBind(ch.bodyKey)).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.65))
				})
			}
		})

		ui.Text(a.trBind("support_note")).Style(stMuted, s.Padding(4, 2), s.LineHeight(1.55))
	})
}
