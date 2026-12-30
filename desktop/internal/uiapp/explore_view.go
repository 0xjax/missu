package uiapp

import (
	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderExploreView 渲染「探索」静态入口大厅：
// 零网络请求、零封面缩略图；限宽居中呈现阅读（2+1 Bento）与公开影片，底部以留白和微弱分隔线独立隔离成人影片入口。
func (a *App) renderExploreView() {
	renderCenteredScrollPage(1040, 28, 36, 24, func() {
		// 顶部安静一行说明
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(a.trBind("nav_explore")).Style(stPageTitle)
			ui.Text(a.trBind("explore_subtitle")).Style(stMuted, s.LineHeight(1.5))
		})

		// 宽屏并排、窄窗自动单列堆叠：左侧阅读（2+1 Bento）+ 右侧公开影片（GroupSurface）
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(24), s.Align(s.Stretch)).Children(func() {
			// 阅读区（2+1 Bento）
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("nav_reading")).Style(stSectionTitle, s.Padding(0, 4))

				// 第一行：小说与漫画等宽双列柔和色调卡
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.renderBentoEntry(
						icons.MenuBook(),
						a.trBind("nav_novels"),
						a.trBind("reading_novels_subtitle"),
						func() string { return a.tr("explore_sources_count", len(contract.AllNovelSources)) },
						func() { a.pushRoute(Route{Kind: RouteNovelBrowse}) },
					)
					a.renderBentoEntry(
						icons.AutoStories(),
						a.trBind("nav_comics"),
						a.trBind("reading_comics_subtitle"),
						func() string { return a.tr("explore_sources_count", len(contract.AllComicSources)) },
						func() { a.pushRoute(Route{Kind: RouteComicBrowse}) },
					)
				})

				// 第二行：诗文通栏离线卡
				ui.Column().Label(a.trBind("nav_literature")).Style(stInteractiveCard, s.Width(s.Fill), s.Padding(18), s.Gap(12)).
					OnClick(func() { a.pushRoute(Route{Kind: RouteLiterature}) }).
					Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Box().Style(
									s.Width(38), s.Height(38), s.Radius(12),
									s.Background(s.Palette.Selection),
									s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
								).Children(func() {
									ui.Icon(icons.Book()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
								})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
									ui.Text(a.trBind("nav_literature")).Style(stCardTitle)
									ui.Text(a.trBind("reading_literature_subtitle")).Style(stMuted, s.LineHeight(1.45))
								})
							})
							ui.Text(a.trBind("explore_offline_badge")).Style(stBadge)
						})
					})
			})

			// 公开影片区（GroupSurface：影视剧集 / 番剧动画 / 纪录与公开课）
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(12)).Children(func() {
				ui.Text(a.trBind("nav_videos")).Style(stSectionTitle, s.Padding(0, 4))

				ui.Column().Style(stGroupSurface).Children(func() {
					a.renderPublicVideoRow(
						icons.Movie(),
						"video_category_movies_tv",
						"video_category_movies_tv_subtitle",
						contract.VideoCategoryMoviesTV,
						true,
					)
					a.renderPublicVideoRow(
						icons.Animation(),
						"video_category_anime",
						"video_category_anime_subtitle",
						contract.VideoCategoryAnime,
						true,
					)
					a.renderPublicVideoRow(
						icons.School(),
						"video_category_documentary",
						"video_category_documentary_subtitle",
						contract.VideoCategoryDocumentaryOpen,
						false,
					)
				})
			})
		})

		// 底部独立隔离的成人影片入口（充足留白 + 微弱分隔线，平静中性、无封面、零请求）
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 0, 8, 0), s.Gap(16)).Children(func() {
			ui.Box().Style(stDivider)

			ui.Row().Label(a.trBind("video_category_adult")).Style(
				stInteractiveCard, s.Width(s.Fill), s.Padding(16, 18),
				s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(14),
			).
				OnClick(func() {
					a.pushRoute(Route{
						Kind:     RouteVideoBrowse,
						Category: string(contract.VideoCategoryAdult),
					})
				}).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Box().Style(
							s.Width(38), s.Height(38), s.Radius(12),
							s.Background(s.Palette.SurfaceHover),
							s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
						).Children(func() {
							ui.Icon(icons.Movie()).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
						})
						ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(a.trBind("video_category_adult")).Style(stCardTitle)
							ui.Text(a.trBind("video_category_adult_subtitle")).Style(stMuted, s.LineHeight(1.45))
						})
					})
					ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
				})
		})
	})
}

func (a *App) renderBentoEntry(
	icon *ui.SVG,
	title func() string,
	subtitle func() string,
	badge func() string,
	onClick func(),
) {
	ui.Column().Label(title).Style(
		stInteractiveCard, s.Grow(1), s.Width(0), s.Padding(18), s.MinHeight(136), s.Justify(s.SpaceBetween),
	).
		OnClick(onClick).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Box().Style(
					s.Width(38), s.Height(38), s.Radius(12),
					s.Background(s.Palette.Selection),
					s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
				})
				ui.Text(badge).Style(stBadge)
			})
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(title).Style(stCardTitle)
				ui.Text(subtitle).Style(stMuted, s.LineHeight(1.45))
			})
		})
}

func (a *App) renderPublicVideoRow(
	icon *ui.SVG,
	titleKey, subtitleKey string,
	cat contract.VideoCategory,
	showDivider bool,
) {
	srcCount := len(contract.VideoSourcesForCategory(cat))
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Label(a.trBind(titleKey)).Style(stGroupRow, s.Padding(15, 18), s.Gap(14)).
			OnClick(func() {
				a.pushRoute(Route{
					Kind:     RouteVideoBrowse,
					Category: string(cat),
				})
			}).
			Children(func() {
				ui.Box().Style(
					s.Width(38), s.Height(38), s.Radius(12),
					s.Background(s.Palette.SurfaceHover),
					s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(a.trBind(titleKey)).Style(stCardTitle)
						ui.Text(func() string { return a.tr("explore_sources_count", srcCount) }).Style(stBadge)
					})
					ui.Text(a.trBind(subtitleKey)).Style(stMuted, s.LineHeight(1.45))
				})
				ui.Icon(icons.ChevronRight()).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted), s.Shrink(0))
			})
		if showDivider {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 18)).Children(func() {
				ui.Box().Style(stDivider)
			})
		}
	})
}
