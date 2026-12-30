package uiapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// missavSectionLabel 返回 MissAV L4 分类条的四语本地化标签（响应式，供绑定路径使用）。
func (a *App) missavSectionLabel(id string) string {
	return a.missavSectionLabelLang(a.currentLang(), id)
}

func (a *App) missavSectionLabelLang(lang, id string) string {
	switch id {
	case "hot":
		return a.trLang(lang, "video_section_hot")
	case "release":
		switch lang {
		case i18n.LangZhHans:
			return "新作上市"
		case i18n.LangZhHant:
			return "新作上市"
		case i18n.LangJA:
			return "新作リリース"
		default:
			return "New releases"
		}
	case "new":
		switch lang {
		case i18n.LangZhHans:
			return "最近更新"
		case i18n.LangZhHant:
			return "最近更新"
		case i18n.LangJA:
			return "最近更新"
		default:
			return "Recent"
		}
	case "uncensored":
		switch lang {
		case i18n.LangZhHans:
			return "无码影片"
		case i18n.LangZhHant:
			return "無碼影片"
		case i18n.LangJA:
			return "無修正"
		default:
			return "Uncensored"
		}
	case "actresses":
		return a.trLang(lang, "video_section_actresses")
	case "genres":
		return a.trLang(lang, "video_section_genres")
	case "makers":
		return a.trLang(lang, "video_section_makers")
	case "channels":
		return a.trLang(lang, "video_section_channels")
	default:
		return id
	}
}

func (a *App) videoCategoryTitle(cat contract.VideoCategory) string {
	return a.videoCategoryTitleLang(a.currentLang(), cat)
}

func (a *App) videoCategoryTitleLang(lang string, cat contract.VideoCategory) string {
	switch cat {
	case contract.VideoCategoryMoviesTV:
		return a.trLang(lang, "video_category_movies_tv")
	case contract.VideoCategoryAnime:
		return a.trLang(lang, "video_category_anime")
	case contract.VideoCategoryDocumentaryOpen:
		return a.trLang(lang, "video_category_documentary")
	case contract.VideoCategoryAdult:
		return a.trLang(lang, "video_category_adult")
	default:
		return a.trLang(lang, "nav_videos")
	}
}

func (a *App) localizedVideoFilterGroupTitle(group contract.VideoFilterGroup) string {
	switch group.ID {
	case "genre":
		return a.tr("video_filter_genre")
	case "sort":
		return a.tr("video_filter_sort")
	case "duration":
		return a.tr("video_filter_duration")
	default:
		return group.Title
	}
}

func (a *App) localizedVideoFilterOptionTitle(source contract.VideoSourceID, groupID string, opt contract.VideoFilterOption) string {
	if source != contract.VideoSourceHanime1 {
		return opt.Title
	}
	switch groupID {
	case "genre":
		switch opt.ID {
		case "全部":
			return a.tr("hanime1_genre_all")
		case "裏番":
			return a.tr("hanime1_genre_hentai")
		case "泡麵番":
			return a.tr("hanime1_genre_short")
		case "2D動畫":
			return a.tr("hanime1_genre_2d")
		case "AI生成":
			return a.tr("hanime1_genre_ai")
		case "新番預告":
			return a.tr("hanime1_genre_preview")
		}
	case "sort":
		switch opt.ID {
		case "最新上市":
			return a.tr("hanime1_sort_latest_release")
		case "最新上傳":
			return a.tr("hanime1_sort_latest_upload")
		case "本日排行":
			return a.tr("hanime1_sort_daily_rank")
		case "本週排行":
			return a.tr("hanime1_sort_weekly_rank")
		case "本月排行":
			return a.tr("hanime1_sort_monthly_rank")
		case "觀看次數":
			return a.tr("hanime1_sort_views")
		case "讚好比例":
			return a.tr("hanime1_sort_likes")
		case "時長最長":
			return a.tr("hanime1_sort_longest")
		case "他們在看":
			return a.tr("hanime1_sort_watching")
		}
	case "duration":
		switch opt.ID {
		case "":
			return a.tr("video_duration_all")
		case "1 分鐘 +":
			return a.tr("video_duration_min_plus", 1)
		case "5 分鐘 +":
			return a.tr("video_duration_min_plus", 5)
		case "10 分鐘 +":
			return a.tr("video_duration_min_plus", 10)
		case "20 分鐘 +":
			return a.tr("video_duration_min_plus", 20)
		case "30 分鐘 +":
			return a.tr("video_duration_min_plus", 30)
		case "60 分鐘 +":
			return a.tr("video_duration_min_plus", 60)
		case "0 - 10 分鐘":
			return a.tr("video_duration_range", 10)
		case "0 - 20 分鐘":
			return a.tr("video_duration_range", 20)
		}
	}
	return opt.Title
}

func (a *App) actressFilterSectionLabel(key string) string {
	switch key {
	case "height":
		return a.tr("filter_height")
	case "cup":
		return a.tr("filter_cup")
	case "age":
		return a.tr("filter_age")
	case "debut":
		return a.tr("filter_debut")
	default:
		return key
	}
}

func (a *App) actressFilterOptionLabel(key, val string) string {
	switch key {
	case "cup":
		return a.tr("filter_cup_value", val)
	case "debut":
		if yr, err := strconv.Atoi(strings.TrimSpace(val)); err == nil {
			return a.tr("filter_debut_value", yr)
		}
		return val
	default:
		return val
	}
}

// filterMissavNavGroups 按 Android VideoNavigationViewModel ChannelRules 过滤非频道链接并拆分直播分组。
func filterMissavNavGroups(groups []contract.NavGroup, liveTitle string) []contract.NavGroup {
	exposed := map[string]bool{
		"/new": true, "/release": true, "/uncensored-leak": true,
		"/actresses": true, "/actresses/ranking": true,
		"/genres": true, "/genres/VR": true, "/makers": true,
		"/today-hot": true, "/weekly-hot": true, "/monthly-hot": true,
	}
	notChannels := []string{"/saved", "/playlists", "/history", "/vip", "/login", "/register"}
	livePaths := map[string]bool{"/klive": true, "/clive": true}

	isExcluded := func(p string) bool {
		cp := contract.ContentPath(p)
		if exposed[cp] {
			return true
		}
		for _, bad := range notChannels {
			if cp == bad || strings.HasPrefix(cp, bad+"/") {
				return true
			}
		}
		return false
	}

	var out []contract.NavGroup
	var liveItems []contract.NavItem
	seen := make(map[string]bool)

	for _, g := range groups {
		var kept []contract.NavItem
		for _, item := range g.Items {
			cp := contract.ContentPath(item.Path)
			if cp == "" || seen[cp] || isExcluded(cp) {
				continue
			}
			seen[cp] = true
			if livePaths[cp] {
				liveItems = append(liveItems, item)
				continue
			}
			kept = append(kept, item)
		}
		if len(kept) > 0 {
			out = append(out, contract.NavGroup{Title: g.Title, Items: kept})
		}
	}
	if len(liveItems) > 0 {
		out = append(out, contract.NavGroup{Title: liveTitle, Items: liveItems})
	}
	return out
}

type videoBrowseItem struct {
	Key          string
	SourceID     contract.VideoSourceID
	ID           string
	Title        string
	CoverURL     string
	CoverReferer string
	Duration     string
	Badge        string
	Subtitle     string
}

type videoAggGroup struct {
	Source  contract.VideoSourceMeta
	Items   []videoBrowseItem
	Loading bool
	Err     string
}

// missavCurrentPath 返回 MissAV 当前浏览或搜索对应的规范站点路径，用于排序/筛选持久化口径。
func missavCurrentPath(sec, customPath string, inSearch bool, q string) string {
	if inSearch && strings.TrimSpace(q) != "" {
		return "/search"
	}
	switch sec {
	case "new":
		return "/new"
	case "release":
		return "/release"
	case "uncensored":
		return "/uncensored-leak"
	case "custom":
		if cp := strings.TrimSpace(customPath); cp != "" {
			return cp
		}
		return "/today-hot"
	default:
		return "/today-hot"
	}
}

// renderVideoBrowseView 渲染独立全屏二级多源影片浏览页（顶栏选源 + L4 分类条 + 搜索/标签 + Tune 筛选 + 虚拟化 GridView）。
func (a *App) renderVideoBrowseView(curRoute Route) {
	cat := contract.VideoCategory(curRoute.Category)
	sources := contract.VideoSourcesForCategory(cat)
	if len(sources) == 0 {
		renderEmptyState(icons.Movie(), a.trBind("list_empty_title"), nil, nil, nil)
		return
	}

	initSource := sources[0].ID
	if a.eng != nil && a.eng.Store != nil {
		if saved, err := a.eng.Store.GetVideoSource(cat); err == nil && saved != "" {
			initSource = saved
		}
	}
	// 若路由显式指定了同大类的源（如详情页点标签/番号/女优链接），优先绑定该源
	if explicitSrc := contract.VideoSourceID(strings.TrimSpace(curRoute.SourceID)); explicitSrc != "" {
		for _, sm := range sources {
			if sm.ID == explicitSrc {
				initSource = explicitSrc
				break
			}
		}
	}

	initQuery := curRoute.Query
	initTag := strings.TrimSpace(curRoute.Tag)
	initInSearch := strings.TrimSpace(initQuery) != ""
	initListPath := strings.TrimSpace(curRoute.ListPath)
	initMissavSec := "hot"
	initCustomPath := ""
	initCustomTitle := strings.TrimSpace(curRoute.Title)
	if cat == contract.VideoCategoryAdult && initListPath != "" {
		initSource = contract.VideoSourceMissAV
		switch contract.ContentPath(initListPath) {
		case "/today-hot":
			initMissavSec = "hot"
		case "/new":
			initMissavSec = "new"
		case "/release":
			initMissavSec = "release"
		case "/uncensored-leak":
			initMissavSec = "uncensored"
		default:
			initMissavSec = "custom"
			initCustomPath = initListPath
		}
	}

	videoFilterScope := func(inSearch, inTag bool) store.VideoFilterScope {
		if inTag {
			return store.VideoFilterScopeTag
		}
		if inSearch {
			return store.VideoFilterScopeSearch
		}
		return store.VideoFilterScopeBrowse
	}
	loadSavedVideoFilters := func(src contract.VideoSourceID, inSearch, inTag bool) map[string]string {
		if a.eng == nil || a.eng.Store == nil || src == contract.VideoSourceMissAV {
			return map[string]string{}
		}
		if saved, err := a.eng.Store.GetVideoFilters(src, videoFilterScope(inSearch, inTag)); err == nil && saved != nil {
			return saved
		}
		return map[string]string{}
	}

	initMissavSort := contract.SortDefault
	initMissavFilter := contract.FilterAll
	if initSource == contract.VideoSourceMissAV {
		if strings.TrimSpace(curRoute.ListSort) != "" || strings.TrimSpace(curRoute.ListFilter) != "" {
			initMissavSort = contract.VideoListSort(curRoute.ListSort)
			initMissavFilter = contract.VideoListFilter(curRoute.ListFilter)
		} else if a.eng != nil && a.eng.Store != nil {
			initPath := missavCurrentPath(initMissavSec, initCustomPath, initInSearch, initQuery)
			if q, err := a.eng.Store.GetListQuery(initPath); err == nil {
				initMissavSort = q.Sort
				initMissavFilter = q.Filter
			}
		}
	}
	initSourceFilters := loadSavedVideoFilters(initSource, initInSearch, initTag != "")

	// 页面局部状态信号（随路由卸载自动销毁）
	a.setLastVideoSource(string(initSource))
	sourceSig := ui.NewSignal(initSource)
	missavSection := ui.NewSignal(initMissavSec) // hot | new | release | uncensored | actresses | genres | makers | channels | custom
	prevMissavSec := ui.NewSignal("")            // 从目录/频道进入 custom 前记录上一栏目，支持页内返回目录
	missavCustomPath := ui.NewSignal(initCustomPath)
	missavCustomTitle := ui.NewSignal(initCustomTitle)
	missavSort := ui.NewSignal(initMissavSort)
	missavDetectedSort := ui.NewSignal(contract.SortDefault)
	missavFilter := ui.NewSignal(initMissavFilter)
	actressSort := ui.NewSignal(contract.ActressSortVideos)
	actressFilters := ui.NewSignalFunc(map[string]string{}, func(_, _ map[string]string) bool { return false })

	sourceFilters := ui.NewSignalFunc(initSourceFilters, func(_, _ map[string]string) bool { return false })
	filterGroups := ui.NewSignalFunc([]contract.VideoFilterGroup{}, func(_, _ []contract.VideoFilterGroup) bool { return false })
	cardAspect := ui.NewSignal(contract.AspectLandscape16x9)

	searchDraft := ui.NewSignal(initQuery)
	searchActive := ui.NewSignal(initInSearch)
	searchAllSources := ui.NewSignal(false)
	activeTag := ui.NewSignal(initTag)

	loadRecentVideos := func() []string {
		if a.eng != nil && a.eng.Store != nil {
			if list, err := a.eng.Store.ListSearchHistory("video"); err == nil {
				return list
			}
		}
		return nil
	}
	recentSearches := ui.NewSignalFunc(loadRecentVideos(), func(_, _ []string) bool { return false })
	recordVideoSearch := func(kw string) {
		if a.eng == nil || a.eng.Store == nil || strings.TrimSpace(kw) == "" {
			return
		}
		_ = a.eng.Store.RecordSearchHistory("video", kw)
		recentSearches.Set(loadRecentVideos())
	}

	restoreMissavQuery := func() {
		missavDetectedSort.Set(contract.SortDefault)
		if a.eng == nil || a.eng.Store == nil {
			missavSort.Set(contract.SortDefault)
			missavFilter.Set(contract.FilterAll)
			return
		}
		path := missavCurrentPath(missavSection.Peek(), missavCustomPath.Peek(), searchActive.Peek(), searchDraft.Peek())
		if q, err := a.eng.Store.GetListQuery(path); err == nil {
			missavSort.Set(q.Sort)
			missavFilter.Set(q.Filter)
			return
		}
		missavSort.Set(contract.SortDefault)
		missavFilter.Set(contract.FilterAll)
	}
	persistVideoFilters := func(next map[string]string) {
		src := sourceSig.Peek()
		if a.eng == nil || a.eng.Store == nil || src == contract.VideoSourceMissAV {
			return
		}
		inTag := strings.TrimSpace(activeTag.Peek()) != ""
		inSearch := !inTag && searchActive.Peek() && strings.TrimSpace(searchDraft.Peek()) != ""
		_ = a.eng.Store.SetVideoFilters(src, videoFilterScope(inSearch, inTag), next)
	}

	items := ui.NewSignalFunc([]videoBrowseItem{}, func(_, _ []videoBrowseItem) bool { return false })
	dirItems := ui.NewSignalFunc([]contract.DirectoryItem{}, func(_, _ []contract.DirectoryItem) bool { return false })
	navGroups := ui.NewSignalFunc([]contract.NavGroup{}, func(_, _ []contract.NavGroup) bool { return false })
	aggGroups := ui.NewSignalFunc([]videoAggGroup{}, func(_, _ []videoAggGroup) bool { return false })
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

	var loadPage func(page int, reset bool)
	var videoPager *scrollAutoPager
	var dirPager *scrollAutoPager

	isDirMode := func() bool {
		if sourceSig.Get() != contract.VideoSourceMissAV || searchActive.Get() {
			return false
		}
		sec := missavSection.Get()
		return sec == "actresses" || sec == "genres" || sec == "makers"
	}
	isChanMode := func() bool {
		return sourceSig.Get() == contract.VideoSourceMissAV && !searchActive.Get() && missavSection.Get() == "channels"
	}

	videoMetricsMemo := ui.NewMemo(func() gridMetrics {
		return calcVideoGridMetrics(
			a.contentWidth(22),
			a.settings.Get().SingleColumnVideos,
			cardAspect.Get() == contract.AspectPoster2x3,
			false,
		)
	})

	aggVideoMetricsMemo := ui.NewMemo(func() gridMetrics {
		innerW := a.contentWidth(22) - 36
		if innerW < 280 {
			innerW = 280
		}
		return calcVideoGridMetrics(innerW, false, false, false)
	})

	videoPager = newScrollAutoPager(autoPagerOptions{
		RowHeight: func() float32 { return videoMetricsMemo.Get().CellH },
		CanLoadMore: func() bool {
			return nextPage.Get() > 0 && !searchAllSources.Get() && errMsg.Get() == "" && loadMoreErr.Get() == "" && !isDirMode() && !isChanMode()
		},
		IsLoading: loading.Get,
		ItemCount: func() int { return len(items.Get()) },
		OnLoadMore: func() {
			if np := nextPage.Peek(); np > 0 && !loading.Peek() {
				loadPage(np, false)
			}
		},
	})
	dirPager = newScrollAutoPager(autoPagerOptions{
		ThresholdPx: 82,
		CanLoadMore: func() bool {
			return nextPage.Get() > 0 && !searchAllSources.Get() && errMsg.Get() == "" && loadMoreErr.Get() == "" && isDirMode()
		},
		IsLoading: loading.Get,
		ItemCount: func() int { return len(dirItems.Get()) },
		OnLoadMore: func() {
			if np := nextPage.Peek(); np > 0 && !loading.Peek() {
				loadPage(np, false)
			}
		},
	})

	loadPage = func(page int, reset bool) {
		if a.eng == nil {
			return
		}
		var reqCtx context.Context
		if reset {
			reqCtx = beginRequest()
			videoPager.Reset()
			dirPager.Reset()
		} else {
			reqCtx = rootCtx
		}

		src := sourceSig.Peek()
		tag := strings.TrimSpace(activeTag.Peek())
		q := strings.TrimSpace(searchDraft.Peek())
		inTag := tag != "" && src != contract.VideoSourceMissAV
		inSearch := !inTag && searchActive.Peek() && q != ""
		agg := inSearch && searchAllSources.Peek()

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
				// 逐源流式聚合搜索：先初始化全部槽位为 Loading，每完成一个源立即刷新对应分组，不被慢源阻塞
				initial := make([]videoAggGroup, len(sources))
				for i, sm := range sources {
					initial[i] = videoAggGroup{Source: sm, Loading: true}
				}
				var aggMu sync.Mutex
				results := make([]videoAggGroup, len(sources))
				copy(results, initial)
				a.postUI(func() {
					loading.Set(false)
					aggGroups.Set(append([]videoAggGroup(nil), results...))
				})

				for i, sm := range sources {
					go func(idx int, meta contract.VideoSourceMeta) {
						g := videoAggGroup{Source: meta}
						if meta.ID == contract.VideoSourceMissAV {
							res, err := a.eng.Missav.SearchVideos(reqCtx, q, 1, contract.SortDefault, contract.FilterAll)
							if err != nil {
								g.Err = a.formatUserErrorPeek(err)
							} else {
								for _, v := range res.Videos {
									g.Items = append(g.Items, videoBrowseItem{
										Key: string(meta.ID) + ":" + v.ID, SourceID: meta.ID, ID: v.ID,
										Title: v.Title, CoverURL: v.ThumbnailURL, CoverReferer: meta.BaseURL,
										Duration: v.Duration, Badge: strings.Join(v.Badges, " · "),
									})
								}
							}
						} else if api, ok := a.eng.Videos.Get(meta.ID); ok {
							res, err := api.Search(reqCtx, q, 1, nil)
							if err != nil {
								g.Err = a.formatUserErrorPeek(err)
							} else {
								for _, v := range res.Items {
									g.Items = append(g.Items, videoBrowseItem{
										Key: string(meta.ID) + ":" + v.ID, SourceID: meta.ID, ID: v.ID,
										Title: v.Title, CoverURL: v.CoverURL, CoverReferer: v.CoverReferer,
										Duration: v.Duration, Badge: v.Badge, Subtitle: v.Subtitle,
									})
								}
							}
						}
						if reqCtx.Err() != nil {
							return
						}
						aggMu.Lock()
						results[idx] = g
						snap := append([]videoAggGroup(nil), results...)
						aggMu.Unlock()
						a.postUI(func() { aggGroups.Set(snap) })
					}(i, sm)
				}
				return
			}

			// 单源取数：区分 MissAV 与通用 12 源
			if src == contract.VideoSourceMissAV {
				sec := missavSection.Peek()
				if inSearch {
					reqSort := missavSort.Peek()
					reqFilter := missavFilter.Peek()
					path := missavCurrentPath(sec, missavCustomPath.Peek(), true, q)
					res, err := a.eng.Missav.SearchVideos(reqCtx, q, page, reqSort, reqFilter)
					a.finishMissavVideos(reqCtx, path, "", reqSort, reqFilter, res, err, reset, items, nextPage, loading, errMsg, loadMoreErr, missavDetectedSort, cardAspect)
					return
				}
				switch sec {
				case "actresses":
					var res *contract.DirectoryList
					var err error
					if actressSort.Peek() == contract.ActressSortRanking {
						res, err = a.eng.Missav.GetActressRanking(reqCtx, page)
					} else {
						res, err = a.eng.Missav.GetActresses(reqCtx, page, actressSort.Peek(), actressFilters.Peek())
					}
					a.finishMissavDirectory(reqCtx, res, err, reset, false, dirItems, nextPage, loading, errMsg, loadMoreErr)
				case "genres":
					res, err := a.eng.Missav.GetDirectory(reqCtx, "genres", page, "")
					a.finishMissavDirectory(reqCtx, res, err, reset, true, dirItems, nextPage, loading, errMsg, loadMoreErr)
				case "makers":
					res, err := a.eng.Missav.GetDirectory(reqCtx, "makers", page, "")
					a.finishMissavDirectory(reqCtx, res, err, reset, false, dirItems, nextPage, loading, errMsg, loadMoreErr)
				case "channels":
					groups, err := a.eng.Missav.GetNavGroups(reqCtx)
					if reqCtx.Err() != nil {
						return
					}
					liveTitle := a.trPeek("video_channels_live")
					filtered := filterMissavNavGroups(groups, liveTitle)
					a.postUI(func() {
						loading.Set(false)
						nextPage.Set(0)
						if err != nil {
							errMsg.Set(a.formatUserErrorPeek(err))
							return
						}
						navGroups.Set(filtered)
					})
				default:
					path := missavCurrentPath(sec, missavCustomPath.Peek(), false, "")
					reqSort := missavSort.Peek()
					reqFilter := missavFilter.Peek()
					listTitle := a.missavListTitlePeek(sec, missavCustomTitle.Peek(), path)
					res, err := a.eng.Missav.GetVideos(reqCtx, path, page, reqSort, reqFilter)
					a.finishMissavVideos(reqCtx, path, listTitle, reqSort, reqFilter, res, err, reset, items, nextPage, loading, errMsg, loadMoreErr, missavDetectedSort, cardAspect)
				}
				return
			}

			// 通用 12 个视频源（支持普通浏览 / 关键词搜索 / 标签检索 SearchTag）
			api, ok := a.eng.Videos.Get(src)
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
				res *contract.VideoSourcePage
				err error
			)
			if inTag {
				res, err = api.SearchTag(reqCtx, tag, page, sourceFilters.Peek())
			} else if inSearch {
				res, err = api.Search(reqCtx, q, page, sourceFilters.Peek())
			} else {
				res, err = api.GetVideos(reqCtx, page, sourceFilters.Peek())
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
				if res.CardAspect != "" {
					cardAspect.Set(res.CardAspect)
				} else {
					cardAspect.Set(contract.AspectLandscape16x9)
				}
				if len(res.FilterGroups) > 0 {
					fgCopy := append([]contract.VideoFilterGroup(nil), res.FilterGroups...)
					filterGroups.Set(fgCopy)
				}
				mapped := make([]videoBrowseItem, 0, len(res.Items))
				for _, v := range res.Items {
					mapped = append(mapped, videoBrowseItem{
						Key:          string(src) + ":" + v.ID,
						SourceID:     src,
						ID:           v.ID,
						Title:        v.Title,
						CoverURL:     v.CoverURL,
						CoverReferer: v.CoverReferer,
						Duration:     v.Duration,
						Badge:        v.Badge,
						Subtitle:     v.Subtitle,
					})
				}
				if reset {
					items.Set(dedupVideoBrowseItems(nil, mapped))
				} else {
					items.Set(dedupVideoBrowseItems(items.Peek(), mapped))
				}
				if res.NextPage != nil {
					nextPage.Set(*res.NextPage)
				} else {
					nextPage.Set(0)
				}
			})
		}()
	}

	// 首次进入主动拉取当前源首屏
	loadPage(1, true)

	// 源下拉选项
	sourceNames := make([]string, len(sources))
	nameToSource := make(map[string]contract.VideoSourceID, len(sources))
	initName := sources[0].DisplayName
	for i, sm := range sources {
		sourceNames[i] = sm.DisplayName
		nameToSource[sm.DisplayName] = sm.ID
		if sm.ID == initSource {
			initName = sm.DisplayName
		}
	}
	selectedSourceName := ui.NewSignal(initName)
	ui.Watch(selectedSourceName.Get, func(name, prev string) {
		if name == prev {
			return
		}
		if id, ok := nameToSource[name]; ok {
			a.setLastVideoSource(string(id))
			sourceSig.Set(id)
			activeTag.Set("")
			filterGroups.Set([]contract.VideoFilterGroup{})
			cardAspect.Set(contract.AspectLandscape16x9)
			if id == contract.VideoSourceMissAV {
				sourceFilters.Set(map[string]string{})
				restoreMissavQuery()
			} else {
				inSearch := searchActive.Peek() && strings.TrimSpace(searchDraft.Peek()) != ""
				sourceFilters.Set(loadSavedVideoFilters(id, inSearch, false))
			}
			if a.eng != nil && a.eng.Store != nil {
				_ = a.eng.Store.SetVideoSource(cat, id)
			}
			loadPage(1, true)
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 22), s.Gap(12)).Children(func() {
		// 1. 顶部工具栏：源站下拉 + 搜索框 + 范围切换 + 刷新 + Tune + 影片库（统一 36px 高度）
		ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
			ui.Select(selectedSourceName, sourceNames).
				Label(a.trBind("video_meta_source")).
				Style(s.Width(176), s.Height(36))

			a.renderSearchFieldWithHistory(
				searchDraft,
				a.trBind("search_placeholder"),
				recentSearches,
				func() {
					q := strings.TrimSpace(searchDraft.Peek())
					inSearch := q != ""
					if inSearch {
						recordVideoSearch(q)
					}
					activeTag.Set("")
					searchActive.Set(inSearch)
					if sourceSig.Peek() == contract.VideoSourceMissAV {
						restoreMissavQuery()
					} else {
						sourceFilters.Set(loadSavedVideoFilters(sourceSig.Peek(), inSearch, false))
					}
					loadPage(1, true)
				},
				func(kw string) {
					searchDraft.Set(kw)
					recordVideoSearch(kw)
					activeTag.Set("")
					searchActive.Set(true)
					if sourceSig.Peek() == contract.VideoSourceMissAV {
						restoreMissavQuery()
					} else {
						sourceFilters.Set(loadSavedVideoFilters(sourceSig.Peek(), true, false))
					}
					loadPage(1, true)
				},
				func() {
					if a.eng != nil && a.eng.Store != nil {
						_ = a.eng.Store.ClearSearchHistory("video")
					}
					recentSearches.Set(nil)
				},
			)

			ui.Show(func() bool { return searchActive.Get() }, func() {
				renderSegmentTab(
					func() string {
						if searchAllSources.Get() {
							return a.tr("comic_search_all_sources")
						}
						return a.tr("comic_search_current_source")
					},
					searchAllSources.Get,
					func() {
						nextAll := !searchAllSources.Peek()
						searchAllSources.Set(nextAll)
						if !nextAll {
							if sourceSig.Peek() == contract.VideoSourceMissAV {
								restoreMissavQuery()
							} else {
								inSearch := searchActive.Peek() && strings.TrimSpace(searchDraft.Peek()) != ""
								sourceFilters.Set(loadSavedVideoFilters(sourceSig.Peek(), inSearch, false))
							}
						}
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
						searchAllSources.Set(false)
						if sourceSig.Peek() == contract.VideoSourceMissAV {
							restoreMissavQuery()
						} else {
							sourceFilters.Set(loadSavedVideoFilters(sourceSig.Peek(), false, false))
						}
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
				a.trBind("video_library_title"),
				a.trBind("video_library_title"),
				func() {
					a.pushRoute(Route{
						Kind:     RouteVideoLibrary,
						SourceID: string(sourceSig.Peek()),
					})
				},
			)
		})

		// 1b. 非 MissAV 源标签检索条（可退出返回常规浏览）
		ui.Show(func() bool {
			return strings.TrimSpace(activeTag.Get()) != "" && sourceSig.Get() != contract.VideoSourceMissAV
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Row().Style(
					s.Padding(4, 12), s.Radius(16), s.Gap(6), s.Align(s.Center),
					s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent),
				).Children(func() {
					ui.Text(func() string { return "#" + activeTag.Get() }).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					renderIconBtn(
						icons.Close(), 15,
						a.trBind("search_exit"), a.trBind("search_exit"),
						func() {
							activeTag.Set("")
							sourceFilters.Set(loadSavedVideoFilters(sourceSig.Peek(), false, false))
							loadPage(1, true)
						},
						s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent),
					)
				})
			})
		})

		// 1c. MissAV 目录/频道进入的实体列表面包屑与返回目录条
		ui.Show(func() bool {
			return sourceSig.Get() == contract.VideoSourceMissAV && !searchActive.Get() && missavSection.Get() == "custom" && missavCustomPath.Get() != ""
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				renderTonalBtn(
					func() string {
						prev := prevMissavSec.Get()
						if prev != "" {
							return a.missavSectionLabel(prev)
						}
						return a.tr("common_back")
					},
					icons.ArrowBack(),
					func() {
						prev := prevMissavSec.Peek()
						if prev == "" {
							prev = "hot"
						}
						missavSection.Set(prev)
						prevMissavSec.Set("")
						restoreMissavQuery()
						loadPage(1, true)
					},
					s.Height(30), s.Padding(0, 12),
				)
				ui.Text(func() string {
					if t := strings.TrimSpace(missavCustomTitle.Get()); t != "" {
						return t
					}
					return missavCustomPath.Get()
				}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true))
			})
		})

		// 2. L4 固定单行横向可滚主分类 / 目录条（固定 34px 槽位消除切源 CLS，杜绝折行 Chip 墙）
		ui.Show(func() bool { return !searchAllSources.Get() }, func() {
			ui.Row().Style(stHorizontalStrip).Children(func() {
				ui.Show(func() bool { return sourceSig.Get() == contract.VideoSourceMissAV }, func() {
					sections := []string{
						"hot",
						"release",
						"new",
						"uncensored",
						"actresses",
						"genres",
						"makers",
						"channels",
					}
					for _, secID := range sections {
						secID := secID
						renderSegmentTab(
							func() string { return a.missavSectionLabel(secID) },
							func() bool { return missavSection.Get() == secID && !searchActive.Get() },
							func() {
								searchActive.Set(false)
								prevMissavSec.Set("")
								missavSection.Set(secID)
								restoreMissavQuery()
								loadPage(1, true)
							},
						)
					}
				}, func() {
					// 非 MissAV 源：展示主筛选组（Primary 或第 0 组），外层 34px 槽位始终占位避免切源 CLS
					ui.DynamicOn(func() int { return len(filterGroups.Get()) }, func(n int) {
						if n == 0 {
							return
						}
						groups := filterGroups.Peek()
						primary := groups[0]
						for _, g := range groups {
							if g.Primary {
								primary = g
								break
							}
						}
						src := sourceSig.Peek()
						for _, opt := range primary.Options {
							opt := opt
							renderSegmentTab(
								func() string { return a.localizedVideoFilterOptionTitle(src, primary.ID, opt) },
								func() bool {
									cur := sourceFilters.Get()[primary.ID]
									if cur == "" {
										cur = primary.Selected
									}
									return cur == opt.ID
								},
								func() {
									next := make(map[string]string, len(sourceFilters.Peek())+1)
									for k, v := range sourceFilters.Peek() {
										next[k] = v
									}
									next[primary.ID] = opt.ID
									sourceFilters.Set(next)
									persistVideoFilters(next)
									loadPage(1, true)
								},
							)
						}
					})
				})
			})
		})

		// 3. 内容主体（聚合搜索 / 目录 / 频道 / 虚拟化视频网格）
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return errMsg.Get() != "" }, func() {
				renderErrorState(errMsg.Get, a.trBind("common_retry"), func() { loadPage(1, true) })
			}, func() {
				ui.Show(func() bool { return searchActive.Get() && searchAllSources.Get() }, func() {
					// 分源流式聚合搜索视图（绝不跨源合并作品，支持单源重试与「查看全部」下钻）
					retryAggSource := func(meta contract.VideoSourceMeta) {
						q := strings.TrimSpace(searchDraft.Peek())
						if q == "" {
							return
						}
						cur := append([]videoAggGroup(nil), aggGroups.Peek()...)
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
							g := videoAggGroup{Source: meta}
							if meta.ID == contract.VideoSourceMissAV {
								res, err := a.eng.Missav.SearchVideos(rootCtx, q, 1, contract.SortDefault, contract.FilterAll)
								if err != nil {
									g.Err = a.formatUserErrorPeek(err)
								} else {
									for _, v := range res.Videos {
										g.Items = append(g.Items, videoBrowseItem{
											Key: string(meta.ID) + ":" + v.ID, SourceID: meta.ID, ID: v.ID,
											Title: v.Title, CoverURL: v.ThumbnailURL, CoverReferer: meta.BaseURL,
											Duration: v.Duration, Badge: strings.Join(v.Badges, " · "),
										})
									}
								}
							} else if api, ok := a.eng.Videos.Get(meta.ID); ok {
								res, err := api.Search(rootCtx, q, 1, nil)
								if err != nil {
									g.Err = a.formatUserErrorPeek(err)
								} else {
									for _, v := range res.Items {
										g.Items = append(g.Items, videoBrowseItem{
											Key: string(meta.ID) + ":" + v.ID, SourceID: meta.ID, ID: v.ID,
											Title: v.Title, CoverURL: v.CoverURL, CoverReferer: v.CoverReferer,
											Duration: v.Duration, Badge: v.Badge, Subtitle: v.Subtitle,
										})
									}
								}
							}
							if rootCtx.Err() != nil {
								return
							}
							a.postUI(func() {
								next := append([]videoAggGroup(nil), aggGroups.Peek()...)
								if idx < len(next) {
									next[idx] = g
									aggGroups.Set(next)
								}
							})
						}()
					}

					ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
							ui.For(aggGroups, func(g videoAggGroup) string {
								return fmt.Sprintf("%s|%v|%d|%s", g.Source.ID, g.Loading, len(g.Items), g.Err)
							}, func(g videoAggGroup) {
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
												searchAllSources.Set(false)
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
												retryAggSource(grp.Source)
											}, s.Height(28), s.Padding(0, 10))
										})
									} else if len(grp.Items) == 0 {
										ui.Text(a.trBind("search_empty_title")).Style(stMuted)
									} else {
										ui.DynamicOn(aggVideoMetricsMemo.Get, func(m gridMetrics) {
											ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
												limit := min(len(grp.Items), m.Cols)
												for i := 0; i < limit; i++ {
													it := grp.Items[i]
													ui.Box().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Height(m.CellH)).Children(func() {
														a.renderVideoCardTileWithHeight(it, 0, m.CoverH)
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
					// MissAV 目录（女优 / 类型 / 厂商）
					isDir := func() bool {
						if sourceSig.Get() != contract.VideoSourceMissAV || searchActive.Get() {
							return false
						}
						sec := missavSection.Get()
						return sec == "actresses" || sec == "genres" || sec == "makers"
					}
					isChan := func() bool {
						return sourceSig.Get() == contract.VideoSourceMissAV && !searchActive.Get() && missavSection.Get() == "channels"
					}

					ui.Show(isDir, func() {
						ui.Show(func() bool { return len(dirItems.Get()) == 0 && loading.Get() }, func() {
							renderLoadingState(a.loadingTextBind())
						}, func() {
							ui.GridView(dirItems, func(d contract.DirectoryItem) string { return d.Path + "|" + d.Name }, func(d contract.DirectoryItem, _ ui.ListRow) {
								item := d
								ui.Row().Style(
									stInteractiveCard,
									s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14), s.Gap(12),
									s.Radius(16), s.Align(s.Center),
								).
									OnClick(func() {
										prevMissavSec.Set(missavSection.Peek())
										missavCustomPath.Set(item.Path)
										missavCustomTitle.Set(item.Name)
										missavSection.Set("custom")
										restoreMissavQuery()
										loadPage(1, true)
									}).Children(func() {
									if item.ImageURL != "" && a.eng != nil {
										ui.Box().Style(
											s.Width(48), s.Height(48), s.Radius(24),
											s.Overflow(s.Clip), s.Shrink(0),
										).Children(func() {
											a.renderCoverBitmap(a.eng.ImageProxyURL(item.ImageURL, "https://missav.ws", "missav"), 128, 48, 48, icons.Person())
										})
									} else if missavSection.Peek() == "actresses" {
										initial := "?"
										if rs := []rune(strings.TrimSpace(item.Name)); len(rs) > 0 {
											initial = strings.ToUpper(string(rs[0]))
										}
										seed := item.Path + "|" + item.Name
										ui.Box().Style(
											s.Width(48), s.Height(48), s.Radius(24),
											s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
											s.Dynamic(func() s.Attr {
												_ = a.settings.Get().ThemeMode
												bg, fg := missavDirAvatarTone(seed, a.IsDarkTheme())
												return s.Of(s.Background(bg), s.TextColor(fg))
											}),
										).Children(func() {
											ui.Text(initial).Style(s.FontSize(16), s.FontWeight(s.Bold))
										})
									}
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
										ui.Text(item.Name).Tooltip(item.Name).Style(
											s.Width(s.Fill), s.FontSize(13.5), s.FontWeight(s.Semibold),
											s.TextColor(s.Palette.Text), s.LineHeight(1.3), s.MaxLines(2),
										)
										var meta []string
										if strings.TrimSpace(item.CountText) != "" {
											meta = append(meta, item.CountText)
										}
										if strings.TrimSpace(item.DebutText) != "" {
											meta = append(meta, item.DebutText)
										}
										if len(meta) > 0 {
											ui.Text(strings.Join(meta, " · ")).Style(stMuted, s.Width(s.Fill), s.SingleLine(true))
										}
									})
								})
							}).CellSize(224, 82).TrackScroll(dirPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10))
						})
					}, func() {
						ui.Show(isChan, func() {
							ui.Show(func() bool { return len(navGroups.Get()) == 0 && loading.Get() }, func() {
								renderLoadingState(a.loadingTextBind())
							}, func() {
								ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
									ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
										ui.For(navGroups, func(g contract.NavGroup) string { return g.Title }, func(g contract.NavGroup) {
											ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(12)).Children(func() {
												title := g.Title
												renderSectionHeader(func() string { return title }, nil, nil)
												ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
													for _, ni := range g.Items {
														ni := ni
														renderTonalOption(ni.Name, nil, func() {
															prevMissavSec.Set("channels")
															missavCustomPath.Set(ni.Path)
															missavCustomTitle.Set(ni.Name)
															missavSection.Set("custom")
															restoreMissavQuery()
															loadPage(1, true)
														}, s.Height(32))
													}
												})
											})
										})
									})
								})
							})
						}, func() {
							// 常规虚拟化视频网格（遵循 CardAspect：2:3 海报 vs 16:9 横图 + 单/双列密度）
							ui.Show(func() bool { return len(items.Get()) == 0 && loading.Get() }, func() {
								renderLoadingState(a.loadingTextBind())
							}, func() {
								ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
									renderEmptyState(icons.Movie(), a.trBind("list_empty_title"), nil, a.trBind("common_retry"), func() { loadPage(1, true) })
								}, func() {
									ui.DynamicOn(videoMetricsMemo.Get, func(m gridMetrics) {
										ui.GridView(items, func(v videoBrowseItem) string { return v.Key }, func(v videoBrowseItem, _ ui.ListRow) {
											a.renderVideoCardTileWithHeight(v, 0, m.CoverH)
										}).CellSize(m.MinW, m.CellH).TrackScroll(videoPager.ScrollState()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12))
									})
								})
							})
						})
					})
				})
			})

			// 4. 触底翻页 0-CLS 悬浮状态胶囊（覆于网格底端中央，不推挤列表高度）
			a.renderAutoPageFooter(
				loading.Get,
				func() bool {
					if isDirMode() {
						return len(dirItems.Get()) > 0
					}
					return len(items.Get()) > 0
				},
				loadMoreErr.Get,
				func() bool { return errMsg.Get() == "" && !searchAllSources.Get() && !isChanMode() },
				func() {
					videoPager.ResetAttempt()
					dirPager.ResetAttempt()
					if np := nextPage.Peek(); np > 0 && !loading.Peek() {
						loadPage(np, false)
					}
				},
			)
		})
	})

	// Tune 右侧筛选抽屉（按当前栏目精准切换：女优目录 3 档排序+4 组筛选 / MissAV 列表 7 档排序+3 档过滤 / 非 MissAV 次级筛选组）
	renderSideDrawer(
		tuneOpen,
		400,
		func() string {
			if sourceSig.Get() == contract.VideoSourceMissAV && !searchActive.Get() && missavSection.Get() == "actresses" {
				return a.tr("video_filter_title")
			}
			return a.tr("toolbar_options")
		},
		func() {
			// 网格显示密度（大卡片 / 标准）
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				renderSectionHeader(a.trBind("settings_video_columns"), nil, nil)
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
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

			ui.Show(func() bool { return sourceSig.Get() == contract.VideoSourceMissAV }, func() {
				// 女优目录：3 档排序 + 4 组筛选（身高/罩杯/年龄/出道年份）+ 清空按钮
				ui.Show(func() bool { return !searchActive.Get() && missavSection.Get() == "actresses" }, func() {
					actressSorts := []struct {
						val string
						key string
					}{
						{contract.ActressSortVideos, "sort_videos"},
						{contract.ActressSortDebut, "sort_debut"},
						{contract.ActressSortRanking, "sort_ranking"},
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						renderSectionHeader(a.trBind("list_sort_title"), nil, func() {
							ui.Show(func() bool { return len(actressFilters.Get()) > 0 }, func() {
								renderTonalBtn(a.trBind("common_clear"), nil, func() {
									if actressSort.Peek() == contract.ActressSortRanking {
										return
									}
									actressFilters.Set(map[string]string{})
									loadPage(1, true)
								}, s.Height(28), s.Padding(0, 10)).Disabled(func() bool { return actressSort.Get() == contract.ActressSortRanking })
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							for _, so := range actressSorts {
								so := so
								renderTonalOption(
									a.trBind(so.key),
									func() bool { return actressSort.Get() == so.val },
									func() {
										actressSort.Set(so.val)
										tuneOpen.Set(false)
										loadPage(1, true)
									},
								)
							}
						})
					})

					// 4 组女优筛选（本月排行时站点不支持筛选，置灰禁用）
					for _, sec := range contract.ActressFilterSections() {
						sec := sec
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							renderSectionHeader(func() string { return a.actressFilterSectionLabel(sec.Key) }, nil, nil)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
								renderTonalOption(
									a.trBind("list_filter_all"),
									func() bool { return actressFilters.Get()[sec.Key] == "" },
									func() {
										if actressSort.Peek() == contract.ActressSortRanking {
											return
										}
										next := cloneMap(actressFilters.Peek())
										delete(next, sec.Key)
										actressFilters.Set(next)
										loadPage(1, true)
									},
									s.Height(30), s.Padding(0, 12),
								).Disabled(func() bool { return actressSort.Get() == contract.ActressSortRanking })

								for _, opt := range sec.Options {
									opt := opt
									renderTonalOption(
										func() string { return a.actressFilterOptionLabel(sec.Key, opt.Value) },
										func() bool { return actressFilters.Get()[sec.Key] == opt.Value },
										func() {
											if actressSort.Peek() == contract.ActressSortRanking {
												return
											}
											next := cloneMap(actressFilters.Peek())
											if next[sec.Key] == opt.Value {
												delete(next, sec.Key)
											} else {
												next[sec.Key] = opt.Value
											}
											actressFilters.Set(next)
											loadPage(1, true)
										},
										s.Height(30), s.Padding(0, 12),
									).Disabled(func() bool { return actressSort.Get() == contract.ActressSortRanking })
								}
							})
						})
					}
				}, func() {
					// 常规视频列表（排除 genres / makers / channels 目录页）
					isVideoList := func() bool {
						if searchActive.Get() {
							return true
						}
						sec := missavSection.Get()
						return sec != "genres" && sec != "makers" && sec != "channels"
					}
					ui.Show(isVideoList, func() {
						// MissAV 7 档排序 + 3 档过滤（反映已探测到的默认排序）
						sorts := []struct {
							val contract.VideoListSort
							key string
						}{
							{contract.SortDefault, "list_sort_default"},
							{contract.SortReleasedAt, "list_sort_released_at"},
							{contract.SortPublishedAt, "list_sort_published_at"},
							{contract.SortSaved, "list_sort_saved"},
							{contract.SortTodayViews, "list_sort_today_views"},
							{contract.SortWeeklyViews, "list_sort_weekly_views"},
							{contract.SortMonthlyViews, "list_sort_monthly_views"},
							{contract.SortViews, "list_sort_views"},
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							renderSectionHeader(a.trBind("list_sort_title"), nil, nil)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
								for _, so := range sorts {
									so := so
									renderTonalOption(
										a.trBind(so.key),
										func() bool {
											cur := missavSort.Get()
											if cur == contract.SortDefault && missavDetectedSort.Get() != "" && so.val == missavDetectedSort.Get() {
												return true
											}
											return cur == so.val
										},
										func() {
											missavSort.Set(so.val)
											if a.eng != nil && a.eng.Store != nil {
												path := missavCurrentPath(missavSection.Peek(), missavCustomPath.Peek(), searchActive.Peek(), searchDraft.Peek())
												_ = a.eng.Store.SetListQuery(contract.VideoListQuery{
													Path:   path,
													Sort:   so.val,
													Filter: missavFilter.Peek(),
												})
											}
											tuneOpen.Set(false)
											loadPage(1, true)
										},
									)
								}
							})
						})

						filters := []struct {
							val contract.VideoListFilter
							key string
						}{
							{contract.FilterAll, "list_filter_all"},
							{contract.FilterIndividual, "list_filter_individual"},
							{contract.FilterMultiple, "list_filter_multiple"},
							{contract.FilterChineseSubtitle, "list_filter_chinese_subtitle"},
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							renderSectionHeader(a.trBind("video_filter"), nil, nil)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
								for _, f := range filters {
									f := f
									renderTonalOption(
										a.trBind(f.key),
										func() bool { return missavFilter.Get() == f.val },
										func() {
											missavFilter.Set(f.val)
											if a.eng != nil && a.eng.Store != nil {
												path := missavCurrentPath(missavSection.Peek(), missavCustomPath.Peek(), searchActive.Peek(), searchDraft.Peek())
												_ = a.eng.Store.SetListQuery(contract.VideoListQuery{
													Path:   path,
													Sort:   missavSort.Peek(),
													Filter: f.val,
												})
											}
											tuneOpen.Set(false)
											loadPage(1, true)
										},
									)
								}
							})
						})
					})
				})
			}, func() {
				// 非 MissAV 源动态筛选组（跳过已展示在 L4 条的主筛选组，避免重复）
				ui.DynamicOn(func() int { return len(filterGroups.Get()) }, func(n int) {
					if n == 0 {
						return
					}
					groups := filterGroups.Peek()
					primaryID := groups[0].ID
					for _, g := range groups {
						if g.Primary {
							primaryID = g.ID
							break
						}
					}
					src := sourceSig.Peek()
					for _, grp := range groups {
						if len(groups) > 1 && grp.ID == primaryID {
							continue
						}
						grp := grp
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							renderSectionHeader(func() string { return a.localizedVideoFilterGroupTitle(grp) }, nil, nil)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
								for _, opt := range grp.Options {
									opt := opt
									renderTonalOption(
										func() string { return a.localizedVideoFilterOptionTitle(src, grp.ID, opt) },
										func() bool {
											cur := sourceFilters.Get()[grp.ID]
											if cur == "" {
												cur = grp.Selected
											}
											return cur == opt.ID
										},
										func() {
											next := cloneMap(sourceFilters.Peek())
											next[grp.ID] = opt.ID
											sourceFilters.Set(next)
											persistVideoFilters(next)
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
		},
	)
}

// missavDirAvatarTone 按条目哈希稳定分配 4 档柔和 M3E 容器底色与前景色，避免无头像占位千篇一律。
func missavDirAvatarTone(seed string, dark bool) (bg, fg s.Color) {
	var h uint32 = 2166136261
	for i := 0; i < len(seed); i++ {
		h ^= uint32(seed[i])
		h *= 16777619
	}
	switch h % 4 {
	case 0:
		return s.Palette.Selection, s.Palette.Accent
	case 1:
		if dark {
			return s.RGBA(96, 165, 250, 0.18), s.Hex("#93C5FD")
		}
		return s.RGBA(37, 99, 235, 0.12), s.Hex("#1D4ED8")
	case 2:
		if dark {
			return s.RGBA(251, 191, 36, 0.18), s.Hex("#FCD34D")
		}
		return s.RGBA(217, 119, 6, 0.13), s.Hex("#B45309")
	default:
		if dark {
			return s.RGBA(52, 211, 153, 0.18), s.Hex("#6EE7B7")
		}
		return s.RGBA(5, 150, 105, 0.12), s.Hex("#047857")
	}
}

func cloneMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func dedupVideoBrowseItems(prev, incoming []videoBrowseItem) []videoBrowseItem {
	seen := make(map[string]struct{}, len(prev)+len(incoming))
	out := make([]videoBrowseItem, 0, len(prev)+len(incoming))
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

func dedupDirectoryItems(prev, incoming []contract.DirectoryItem) []contract.DirectoryItem {
	seen := make(map[string]struct{}, len(prev)+len(incoming))
	out := make([]contract.DirectoryItem, 0, len(prev)+len(incoming))
	keyOf := func(d contract.DirectoryItem) string {
		if cp := contract.ContentPath(d.Path); cp != "" {
			return cp
		}
		return d.Path + "|" + d.Name
	}
	for _, it := range prev {
		k := keyOf(it)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, it)
	}
	for _, it := range incoming {
		k := keyOf(it)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, it)
	}
	return out
}

func (a *App) renderVideoCardTile(v videoBrowseItem, fixedW float32) {
	a.renderVideoCardTileWithHeight(v, fixedW, 128)
}

func (a *App) renderVideoCardTileWithHeight(v videoBrowseItem, fixedW, coverH float32) {
	style := stMediaCard
	if fixedW > 0 {
		style = s.Of(style, s.Width(fixedW))
	} else {
		style = s.Of(style, s.Width(s.Fill), s.Height(s.Fill))
	}

	// 对齐移动端 VideoGridCard.kt / VideoCategoryBrowseScreen.kt：语义角标压封面左下、时长压封面右下。
	ov := coverOverlaySpec{}
	primaryBadge := firstVideoBadge(v.Badge)
	dur := strings.TrimSpace(v.Duration)
	if v.SourceID == contract.VideoSourceMissAV {
		if primaryBadge != "" {
			ov.BottomLeftBadge = primaryBadge
			ov.BottomLeftBg = videoBadgeBgColor(primaryBadge)
		}
		ov.BottomRightBadge = dur
	} else if dur != "" && primaryBadge != "" {
		ov.BottomLeftBadge = primaryBadge
		ov.BottomRightBadge = dur
	} else if dur != "" {
		ov.BottomRightBadge = dur
	} else if primaryBadge != "" {
		ov.BottomRightBadge = primaryBadge
	}

	ui.Column().Style(style).OnClick(func() {
		a.pushRoute(Route{
			Kind:     RouteVideoDetail,
			SourceID: string(v.SourceID),
			ItemID:   v.ID,
			Title:    v.Title,
		})
	}).Children(func() {
		proxyURL := ""
		if v.CoverURL != "" && a.eng != nil {
			proxyURL = a.eng.ImageProxyURL(v.CoverURL, v.CoverReferer, string(v.SourceID))
		}
		a.renderCoverWithOverlays(proxyURL, 384, 0, coverH, icons.Movie(), ov)

		ui.Text(v.Title).Tooltip(v.Title).Style(
			s.Width(s.Fill), s.MinWidth(0),
			s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
			s.LineHeight(1.35), s.MaxLines(2),
		)

		if sub := strings.TrimSpace(v.Subtitle); sub != "" {
			ui.Text(sub).Tooltip(sub).Style(stMuted, s.Width(s.Fill), s.FontSize(11.5), s.SingleLine(true))
		}
	})
}

func (a *App) missavListTitlePeek(sec, customTitle, path string) string {
	if sec == "custom" {
		if t := strings.TrimSpace(customTitle); t != "" {
			return t
		}
		return path
	}
	return a.missavSectionLabelLang(a.peekLang(), sec)
}

func (a *App) finishMissavVideos(
	ctx context.Context,
	path string,
	listTitle string,
	requestedSort contract.VideoListSort,
	requestedFilter contract.VideoListFilter,
	res *contract.VideoList,
	err error,
	reset bool,
	items *ui.Signal[[]videoBrowseItem],
	nextPage *ui.Signal[int],
	loading *ui.Signal[bool],
	errMsg *ui.Signal[string],
	loadMoreErr *ui.Signal[string],
	detectedSort *ui.Signal[contract.VideoListSort],
	cardAspect *ui.Signal[contract.VideoCardAspect],
) {
	if ctx.Err() != nil {
		return
	}
	if err == nil && res != nil && a.eng != nil && a.eng.Store != nil {
		if requestedSort == contract.SortDefault && res.Sort != "" {
			_ = a.eng.Store.SetListSort(path, res.Sort)
		}
		// 记录 MissAV 列表历史（仅常规浏览列表，不含 /search，便于在影片库「列表」页签置顶与恢复口径）
		if reset && path != "" && path != "/search" && strings.TrimSpace(listTitle) != "" {
			_ = a.eng.Store.RecordListHistory(contract.ListHistoryEntry{
				Title: listTitle,
				Query: contract.VideoListQuery{
					Path:   path,
					Sort:   requestedSort,
					Filter: requestedFilter,
				},
			})
			a.postUI(func() { a.bumpLibrary() })
		}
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
		cardAspect.Set(contract.AspectLandscape16x9)
		if res.Sort != "" {
			detectedSort.Set(res.Sort)
		}
		mapped := make([]videoBrowseItem, 0, len(res.Videos))
		for _, v := range res.Videos {
			mapped = append(mapped, videoBrowseItem{
				Key:          "missav:" + v.ID,
				SourceID:     contract.VideoSourceMissAV,
				ID:           v.ID,
				Title:        v.Title,
				CoverURL:     v.ThumbnailURL,
				CoverReferer: "https://missav.ws",
				Duration:     v.Duration,
				Badge:        strings.Join(v.Badges, " · "),
			})
		}
		if reset {
			items.Set(dedupVideoBrowseItems(nil, mapped))
		} else {
			items.Set(dedupVideoBrowseItems(items.Peek(), mapped))
		}
		if res.NextPage != nil {
			nextPage.Set(*res.NextPage)
		} else {
			nextPage.Set(0)
		}
	})
}

func (a *App) finishMissavDirectory(
	ctx context.Context,
	res *contract.DirectoryList,
	err error,
	reset bool,
	pinVR bool,
	dirItems *ui.Signal[[]contract.DirectoryItem],
	nextPage *ui.Signal[int],
	loading *ui.Signal[bool],
	errMsg *ui.Signal[string],
	loadMoreErr *ui.Signal[string],
) {
	if ctx.Err() != nil {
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
		list := append([]contract.DirectoryItem(nil), res.Items...)
		// 对齐 DESIGN.md：类型目录第 1 格钉入 VR（自动去重，防止重复条目）
		if pinVR && reset {
			list = append([]contract.DirectoryItem{{ID: "VR", Path: "/genres/VR", Name: "VR"}}, list...)
		}
		if reset {
			dirItems.Set(dedupDirectoryItems(nil, list))
		} else {
			dirItems.Set(dedupDirectoryItems(dirItems.Peek(), list))
		}
		if res.NextPage != nil {
			nextPage.Set(*res.NextPage)
		} else {
			nextPage.Set(0)
		}
	})
}
