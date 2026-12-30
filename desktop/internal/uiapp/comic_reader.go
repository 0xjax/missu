package uiapp

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/media"
	"app.missu/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 漫画章节目录抽屉列表行静态样式（避免在 s.Dynamic 内联 s.Hover）。
var (
	stComicTocRowBase = s.Of(
		s.Width(s.Fill),
		s.Padding(9, 12),
		s.Radius(10),
		s.Gap(8),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
	)
	stComicTocRowUnselected = s.Of(
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	stComicTocRowSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)
)

type comicPageRow struct {
	Index     int
	ProxyURL  string
	IsEndCard bool
}

type comicIndexedChapter struct {
	OrigIdx int
	Chapter contract.ComicChapter
}

// comicChapterCache 维护最多 6 话内存 LRU 缓存，支持瞬切上下话与后台静默预取下一话。
type comicChapterCache struct {
	mu    sync.Mutex
	order []string
	data  map[string][]contract.ComicImage
}

func newComicChapterCache() *comicChapterCache {
	return &comicChapterCache{data: make(map[string][]contract.ComicImage, 6)}
}

func (c *comicChapterCache) Get(id string) ([]contract.ComicImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.data[id]
	return v, ok
}

func (c *comicChapterCache) Put(id string, imgs []contract.ComicImage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.data[id]; !exists {
		c.order = append(c.order, id)
	}
	c.data[id] = imgs
	for len(c.order) > 6 {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.data, evict)
	}
}

// renderComicReaderView 渲染沉浸式漫画阅读器：
//   - 隐藏导航轨；支持 WEBTOON（条漫无缝/留白竖滚，实时追踪可视页、进度落盘、滑块跳页、离屏显存回收与章末下一话卡）、
//     LTR / RTL 单页翻页；
//   - 支持断点 initialPage 恢复、6 话内存 LRU + 后台预取下一话、单图错误重试、顶栏收藏与详情跳转、可搜正倒序目录与缩放持久化。
func (a *App) renderComicReaderView(route Route) {
	sourceID := contract.ComicSourceID(route.SourceID)
	mangaID := route.ItemID
	initChapterID := route.ChapterID
	fallbackTitle := route.Title
	initPageFromRoute := max(0, route.Page)
	cache := newComicChapterCache()

	detailSig := ui.NewSignalFunc[*contract.ComicDetail](nil, func(x, y *contract.ComicDetail) bool { return x == y })
	chaptersSig := ui.NewSignalFunc([]contract.ComicChapter{}, func(_, _ []contract.ComicChapter) bool { return false })
	curChapIdx := ui.NewSignal(0)
	pagesSig := ui.NewSignalFunc([]comicPageRow{}, func(_, _ []comicPageRow) bool { return false })
	pageCountSig := ui.NewSignal(0)
	curPageSig := ui.NewSignal(0)
	pageSliderSig := ui.NewSignal(0.0)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	settingsOpen := ui.NewSignal(false)
	tocOpen := ui.NewSignal(false)
	tocSearch := ui.NewSignal("")
	chromeVisible := ui.NewSignal(true)

	initFav := false
	initDesc := false
	if a.eng != nil && a.eng.Store != nil {
		initFav, _ = a.eng.Store.IsComicFavorite(string(sourceID), mangaID)
		if desc, err := a.eng.Store.GetComicChapterDescending(); err == nil {
			initDesc = desc
		}
	}
	tocDesc := ui.NewSignal(initDesc)
	favSig := ui.NewSignal(initFav)

	webtoonScroll := ui.NewScrollState()
	var webtoonList *ui.ListElement[comicPageRow, int]
	var tocList *ui.ListElement[comicIndexedChapter, string]
	var syncingFromScroll bool
	var lastSavedPage = -1
	var lastWheelPageTurn time.Time
	var ptrDownX, ptrDownY float32
	var ptrDownActive bool

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ui.OnCleanup(cancelReq)

	// 保持后 3 页预加载 + 离屏 CPU 像素释放（降低长条漫内存常驻）
	syncPrefetchAndRelease := func(pageIdx int) {
		pages := pagesSig.Peek()
		total := pageCountSig.Peek()
		if total == 0 || a.comicLoader == nil {
			return
		}
		visible := make([]string, 0, 5)
		for i := max(0, pageIdx-1); i <= min(total-1, pageIdx+2); i++ {
			if i < len(pages) && !pages[i].IsEndCard {
				visible = append(visible, pages[i].ProxyURL)
			}
		}
		a.comicLoader.ReleaseOffscreenPages(visible)

		nextURLs := make([]string, 0, 3)
		for i := pageIdx + 1; i < total && len(nextURLs) < 3; i++ {
			if i < len(pages) && !pages[i].IsEndCard {
				nextURLs = append(nextURLs, pages[i].ProxyURL)
			}
		}
		if len(nextURLs) > 0 {
			a.comicLoader.PrefetchPages(reqCtx, nextURLs)
		}
	}

	saveProgress := func(pageIdx int) {
		if a.eng == nil || a.eng.Store == nil {
			return
		}
		chaps := chaptersSig.Peek()
		idx := curChapIdx.Peek()
		if idx < 0 || idx >= len(chaps) {
			return
		}
		ch := chaps[idx]
		det := detailSig.Peek()
		title := fallbackTitle
		coverURL, coverRef := "", ""
		if det != nil {
			title = det.Title
			if det.Cover != nil {
				coverURL, coverRef = det.Cover.URL, det.Cover.Referer
			}
		}
		_ = a.eng.Store.RecordComicHistory(contract.ComicHistoryEntry{
			Source: string(sourceID), MangaID: mangaID, Title: title,
			CoverURL: coverURL, CoverReferer: coverRef,
			ChapterID: ch.ID, ChapterTitle: ch.Title, Page: pageIdx,
		})
		a.postUI(func() { a.bumpLibrary() })
	}

	setPage := func(idx int, scrollWebtoon bool) {
		total := pageCountSig.Peek()
		if total == 0 {
			return
		}
		idx = clampInt(idx, 0, total-1)
		curPageSig.Set(idx)
		if !syncingFromScroll {
			pageSliderSig.Set(float64(idx))
		}
		if scrollWebtoon && a.comicMode.Peek() == "WEBTOON" && webtoonList != nil && webtoonList.Valid() {
			webtoonList.ScrollTo(idx, s.Start)
		}
		syncPrefetchAndRelease(idx)
		if idx != lastSavedPage {
			lastSavedPage = idx
			go saveProgress(idx)
		}
	}

	var loadChapter func(idx int, startPage int)
	loadChapter = func(idx int, startPage int) {
		chaps := chaptersSig.Peek()
		if idx < 0 || idx >= len(chaps) || a.eng == nil || a.eng.Comics == nil {
			return
		}
		api, ok := a.eng.Comics.Get(sourceID)
		if !ok {
			return
		}
		ch := chaps[idx]
		curChapIdx.Set(idx)
		lastSavedPage = -1

		prefetchNextChapter := func() {
			if idx+1 < len(chaps) {
				nextCh := chaps[idx+1]
				if _, hit := cache.Get(nextCh.ID); !hit {
					go func() {
						if imgs, err := api.GetChapterPages(reqCtx, mangaID, nextCh.ID); err == nil && len(imgs) > 0 {
							cache.Put(nextCh.ID, imgs)
						}
					}()
				}
			}
		}

		applyImages := func(imgs []contract.ComicImage) {
			rows := make([]comicPageRow, 0, len(imgs)+1)
			for i, im := range imgs {
				proxyURL := a.eng.ImageProxyURL(im.URL, im.Referer, string(sourceID))
				rows = append(rows, comicPageRow{Index: i, ProxyURL: proxyURL})
			}
			// 末尾附带章末「下一话」卡片（供 WEBTOON 模式滚到底部无缝续读）
			rows = append(rows, comicPageRow{Index: len(imgs), IsEndCard: true})

			targetPage := 0
			if len(imgs) > 0 {
				targetPage = clampInt(startPage, 0, len(imgs)-1)
			}
			loading.Set(false)
			errMsg.Set("")
			pageCountSig.Set(len(imgs))
			pagesSig.Set(rows)
			curPageSig.Set(targetPage)
			pageSliderSig.Set(float64(targetPage))
			lastSavedPage = targetPage
			syncPrefetchAndRelease(targetPage)
			go saveProgress(targetPage)
			if a.comicMode.Peek() == "WEBTOON" {
				a.postUI(func() {
					if webtoonList != nil && webtoonList.Valid() {
						webtoonList.ScrollTo(targetPage, s.Start)
					}
				})
			}
			prefetchNextChapter()
		}

		if cached, hit := cache.Get(ch.ID); hit {
			applyImages(cached)
			return
		}

		curPageSig.Set(0)
		pageSliderSig.Set(0)
		loading.Set(true)
		errMsg.Set("")

		go func() {
			imgs, err := api.GetChapterPages(reqCtx, mangaID, ch.ID)
			if reqCtx.Err() != nil {
				return
			}
			if err != nil {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.formatUserErrorPeek(err))
				})
				return
			}
			cache.Put(ch.ID, imgs)
			a.postUI(func() { applyImages(imgs) })
		}()
	}

	// WEBTOON 模式实时追踪可视页：自动更新页码、滑块、预取与离屏像素释放、并落盘阅读位置
	ui.Watch(webtoonScroll.Y, func(_, _ float32) {
		if a.comicMode.Peek() != "WEBTOON" || webtoonList == nil || !webtoonList.Valid() {
			return
		}
		total := pageCountSig.Peek()
		if total <= 0 {
			return
		}
		first, _ := webtoonList.Visible()
		first = clampInt(first, 0, total-1)
		if first != curPageSig.Peek() {
			syncingFromScroll = true
			curPageSig.Set(first)
			pageSliderSig.Set(float64(first))
			syncingFromScroll = false
			syncPrefetchAndRelease(first)
			if first != lastSavedPage {
				lastSavedPage = first
				go saveProgress(first)
			}
		}
	})

	// 滑块主动拖动跳页（单页模式切页，WEBTOON 模式立即滚至目标页）
	ui.Watch(pageSliderSig.Get, func(val, _ float64) {
		if syncingFromScroll {
			return
		}
		target := int(val)
		if target != curPageSig.Peek() {
			setPage(target, true)
		}
	})

	// 快捷键：WEBTOON 滚屏（到底切下一话），LTR/RTL 翻页（支持反向与章节跳转）
	stepForward := func() {
		if a.comicMode.Peek() == "WEBTOON" {
			if webtoonList != nil && webtoonList.Valid() {
				if webtoonScroll.Y() >= webtoonScroll.MaxY()-8 && webtoonScroll.MaxY() > 0 {
					if curChapIdx.Peek()+1 < len(chaptersSig.Peek()) {
						loadChapter(curChapIdx.Peek()+1, 0)
					}
					return
				}
				webtoonList.ScrollBy(620)
				return
			}
		}
		total := pageCountSig.Peek()
		if curPageSig.Peek()+1 < total {
			setPage(curPageSig.Peek()+1, false)
		} else if curChapIdx.Peek()+1 < len(chaptersSig.Peek()) {
			loadChapter(curChapIdx.Peek()+1, 0)
		}
	}
	stepBackward := func() {
		if a.comicMode.Peek() == "WEBTOON" {
			if webtoonList != nil && webtoonList.Valid() {
				if webtoonScroll.Y() <= 4 && curChapIdx.Peek() > 0 {
					loadChapter(curChapIdx.Peek()-1, 0)
					return
				}
				webtoonList.ScrollBy(-620)
				return
			}
		}
		if curPageSig.Peek() > 0 {
			setPage(curPageSig.Peek()-1, false)
		} else if curChapIdx.Peek() > 0 {
			loadChapter(curChapIdx.Peek()-1, 0)
		}
	}
	unhookNext := a.setKeyHook("next", func() {
		if a.comicMode.Peek() == "RTL" {
			stepBackward()
		} else {
			stepForward()
		}
	})
	unhookPrev := a.setKeyHook("prev", func() {
		if a.comicMode.Peek() == "RTL" {
			stepForward()
		} else {
			stepBackward()
		}
	})
	unhookSpace := a.setKeyHook("space", stepForward)
	unhookPrevCh := a.setKeyHook("prev_chapter", func() {
		if curChapIdx.Peek() > 0 {
			loadChapter(curChapIdx.Peek()-1, 0)
		}
	})
	unhookNextCh := a.setKeyHook("next_chapter", func() {
		if curChapIdx.Peek()+1 < len(chaptersSig.Peek()) {
			loadChapter(curChapIdx.Peek()+1, 0)
		}
	})
	ui.OnCleanup(func() {
		unhookNext()
		unhookPrev()
		unhookSpace()
		unhookPrevCh()
		unhookNextCh()
	})

	// 首次加载详情并定位到目标话 + 断点页码（优先命中 5 分钟详情缓存）
	go func() {
		if a.eng == nil || a.eng.Comics == nil {
			return
		}
		det := a.getCachedComicDetail(sourceID, mangaID)
		if det == nil {
			var err error
			det, err = a.eng.Comics.GetDetail(reqCtx, sourceID, mangaID)
			if reqCtx.Err() != nil {
				return
			}
			if err != nil {
				a.postUI(func() {
					loading.Set(false)
					errMsg.Set(a.formatUserErrorPeek(err))
				})
				return
			}
			a.putCachedComicDetail(sourceID, mangaID, det)
		}
		targetIdx := 0
		resumePage := initPageFromRoute
		if initChapterID != "" {
			for i, ch := range det.Chapters {
				if ch.ID == initChapterID {
					targetIdx = i
					break
				}
			}
		} else if a.eng.Store != nil {
			if h, ok, _ := a.eng.Store.GetComicHistory(string(sourceID), mangaID); ok && h != nil {
				for i, ch := range det.Chapters {
					if ch.ID == h.ChapterID {
						targetIdx = i
						if resumePage == 0 {
							resumePage = h.Page
						}
						break
					}
				}
			}
		}
		a.postUI(func() {
			detailSig.Set(det)
			chaptersSig.Set(append([]contract.ComicChapter(nil), det.Chapters...))
			if len(det.Chapters) > 0 {
				loadChapter(targetIdx, resumePage)
			} else {
				loading.Set(false)
				errMsg.Set(a.trPeek("comic_no_chapters"))
			}
		})
	}()

	// TOC 目录过滤 + 正倒序派生
	filteredTOCMemo := ui.NewMemoFunc(func() []comicIndexedChapter {
		chaps := chaptersSig.Get()
		q := strings.ToLower(strings.TrimSpace(tocSearch.Get()))
		desc := tocDesc.Get()
		out := make([]comicIndexedChapter, 0, len(chaps))
		for i, ch := range chaps {
			if q != "" {
				numStr := fmt.Sprintf("%d", i+1)
				if !strings.Contains(strings.ToLower(ch.Title), q) && !strings.Contains(numStr, q) {
					continue
				}
			}
			out = append(out, comicIndexedChapter{OrigIdx: i, Chapter: ch})
		}
		if desc {
			for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
				out[i], out[j] = out[j], out[i]
			}
		}
		return out
	}, func(_, _ []comicIndexedChapter) bool { return false })

	renderChapterEndCard := func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(40, 24, 92, 24), s.Gap(12), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			// 深色半透明媒体卡片底衬（在纯黑 / 深灰 / 浅白三种画布下均保持高对比度清晰可读）
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(480), s.Padding(24, 26), s.Gap(14), s.Radius(20),
				s.Background(s.RGBA(14, 14, 18, 0.86)),
				s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.28)}),
				s.Align(s.Center),
			).Children(func() {
				ui.Text(func() string {
					chaps := chaptersSig.Get()
					idx := curChapIdx.Get()
					title := ""
					if idx >= 0 && idx < len(chaps) {
						title = chaps[idx].Title
					}
					return a.tr("comic_chapter_finished", title)
				}).Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(theme.AdaptiveMediaOnOverlay))

				ui.Show(func() bool { return curChapIdx.Get()+1 < len(chaptersSig.Get()) }, func() {
					renderPrimaryBtn(
						func() string {
							chaps := chaptersSig.Get()
							nextIdx := curChapIdx.Get() + 1
							if nextIdx >= 0 && nextIdx < len(chaps) {
								return a.tr("comic_next_chapter_title", chaps[nextIdx].Title)
							}
							return a.tr("comic_next_chapter")
						},
						icons.ArrowForward(),
						func() { loadChapter(curChapIdx.Peek()+1, 0) },
					)
				}, func() {
					ui.Text(a.trBind("comic_last_chapter")).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.70)))
				})
			})
		})
	}

	chromeShown := func() bool {
		return chromeVisible.Get() || tocOpen.Get() || settingsOpen.Get() || loading.Get() || errMsg.Get() != ""
	}

	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Background(func() s.Color { return theme.ComicCanvasBackground(a.comicBg.Get()) }),
	).Children(func() {
		// 1. 全出血漫画画布主区域（显隐顶底浮层与开关右抽屉均零跳动）
		canvasBox := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip))
		canvasSize := canvasBox.Size()
		canvasBox.OnScroll(func(ev ui.ScrollEvent) bool {
			// Ctrl + 滚轮缩放画布
			if ev.Mods&ui.Ctrl != 0 && ev.DY != 0 {
				step := 0.15
				if ev.DY > 0 {
					step = -0.15
				}
				next := math.Round(max(0.5, min(2.0, a.comicZoom.Peek()+step))*100) / 100
				a.comicZoom.Set(next)
				a.saveReaderPrefs()
				return true
			}
			// 单页模式未放大时支持滚轮翻页（180ms 节流防触控板连跳）
			if a.comicMode.Peek() != "WEBTOON" && a.comicZoom.Peek() <= 1.05 && math.Abs(float64(ev.DY)) >= 10 {
				now := time.Now()
				if now.Sub(lastWheelPageTurn) >= 180*time.Millisecond {
					lastWheelPageTurn = now
					if ev.DY > 0 {
						stepForward()
					} else {
						stepBackward()
					}
				}
				return true
			}
			return false
		}).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 || loading.Peek() || errMsg.Peek() != "" || pageCountSig.Peek() == 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				ptrDownX, ptrDownY = ev.X, ev.Y
				ptrDownActive = true
			case ui.PointerRelease:
				if !ptrDownActive {
					return
				}
				ptrDownActive = false
				if math.Hypot(float64(ev.X-ptrDownX), float64(ev.Y-ptrDownY)) > 8 {
					return
				}
				// 双击在 100% <-> 150% 间快捷缩放
				if ev.Clicks == 2 {
					if a.comicZoom.Peek() > 1.05 {
						a.comicZoom.Set(1.0)
					} else {
						a.comicZoom.Set(1.5)
					}
					a.saveReaderPrefs()
					return
				}
				w := canvasSize.Peek().Width
				if w <= 1 {
					w = canvasBox.Bounds().W
				}
				if w <= 1 {
					return
				}
				relX := ev.X / w
				mode := a.comicMode.Peek()
				if mode != "WEBTOON" {
					if relX < 0.28 {
						if mode == "RTL" {
							stepForward()
						} else {
							stepBackward()
						}
						return
					}
					if relX > 0.72 {
						if mode == "RTL" {
							stepBackward()
						} else {
							stepForward()
						}
						return
					}
				}
				// 点画布中央显隐顶底浮层控制栏
				if relX >= 0.28 && relX <= 0.72 {
					chromeVisible.Set(!chromeVisible.Peek())
				}
			case ui.PointerCancel:
				ptrDownActive = false
			}
		}).Children(func() {
			ui.Show(func() bool { return errMsg.Get() != "" }, func() {
				renderErrorState(errMsg.Get, a.trBind("common_retry"), func() { loadChapter(curChapIdx.Peek(), curPageSig.Peek()) })
			}, func() {
				ui.Show(loading, func() {
					renderLoadingState(a.loadingTextBind())
				}, func() {
					ui.Show(func() bool { return pageCountSig.Get() == 0 }, func() {
						renderEmptyState(icons.AutoStories(), a.trBind("comic_reader_empty"), nil, a.trBind("common_retry"), func() {
							loadChapter(curChapIdx.Peek(), 0)
						})
					}, func() {
						ui.DynamicOn(a.comicMode.Get, func(mode string) {
							if mode == "WEBTOON" {
								// 条漫垂直滚动（绑定 ScrollState 实时同步页码、进度与显存释放，末尾附章末下一话卡）
								webtoonList = ui.List(pagesSig, func(p comicPageRow) int { return p.Index }, func(p comicPageRow, _ ui.ListRow) {
									if p.IsEndCard {
										renderChapterEndCard()
										return
									}
									a.renderSlicedComicPage(reqCtx, p.Index+1, p.ProxyURL, canvasSize)
								}).EstimatedRowHeight(900)
								webtoonList.TrackScroll(webtoonScroll)
								webtoonList.Style(
									s.Width(s.Fill), s.Height(s.Fill),
									s.Dynamic(func() s.Attr { return s.Gap(float32(a.comicGapDp.Get())) }),
								)
							} else {
								// 单页翻页模式（LTR / RTL，上下留出浮层安全距）
								ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
									ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(72, 20, 88, 20), s.Gap(12)).Children(func() {
										ui.DynamicOn(func() string {
											pages := pagesSig.Get()
											idx := curPageSig.Get()
											if idx < 0 || idx >= pageCountSig.Get() || idx >= len(pages) {
												return ""
											}
											return fmt.Sprintf("%d|%s", idx, pages[idx].ProxyURL)
										}, func(_ string) {
											pages := pagesSig.Peek()
											idx := curPageSig.Peek()
											if idx < 0 || idx >= pageCountSig.Peek() || idx >= len(pages) {
												return
											}
											a.renderSlicedComicPage(reqCtx, idx+1, pages[idx].ProxyURL, canvasSize)
										})
										// 末页底部显示章末下一话卡
										ui.Show(func() bool {
											total := pageCountSig.Get()
											return total > 0 && curPageSig.Get() >= total-1
										}, func() {
											renderChapterEndCard()
										})
									})
								})
							}
						})
					})
				})
			})
		})

		// 2. 顶部悬浮深黑半透明媒体挡板栏（遵循 DESIGN.md 媒体可读性规则：黑色半透明挡板 + 纯白内容）
		ui.Show(chromeShown, func() {
			ui.Row().Style(
				s.Position(s.Absolute), s.Top(12), s.Left(16), s.Right(16),
				s.Height(48), s.Padding(0, 12), s.Gap(8), s.Align(s.Center),
				s.Radius(16),
				s.Background(s.RGBA(10, 10, 12, 0.82)),
				s.TextColor(theme.AdaptiveMediaOnOverlay),
				s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Color: s.RGBA(0, 0, 0, 0.34)}),
			).Children(func() {
				renderMediaIconBtn(icons.ArrowBack(), 18, a.trBind("common_back"), a.trBind("common_back"), func() { a.popRoute() })
				ui.Text(func() string {
					title := fallbackTitle
					if det := detailSig.Get(); det != nil && det.Title != "" {
						title = det.Title
					}
					chaps := chaptersSig.Get()
					idx := curChapIdx.Get()
					if idx >= 0 && idx < len(chaps) {
						return title + " · " + chaps[idx].Title
					}
					return title
				}).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.AdaptiveMediaOnOverlay), s.SingleLine(true), s.Grow(1), s.MinWidth(0))

				// 紧凑圆角缩放胶囊组（点击百分比复位 100% 并持久化）
				ui.Row().Style(
					s.Align(s.Center), s.Gap(2), s.Padding(2, 4), s.Radius(16),
					s.Background(s.RGBA(255, 255, 255, 0.10)), s.Shrink(0),
				).Children(func() {
					renderMediaPillBtn("-", func() {
						z := math.Round(max(0.5, a.comicZoom.Peek()-0.15)*100) / 100
						a.comicZoom.Set(z)
						a.saveReaderPrefs()
					}, s.Width(28), s.Height(26), s.Padding(0), s.Background(s.Transparent))
					renderMediaPillBtn(
						func() string { return fmt.Sprintf("%.0f%%", a.comicZoom.Get()*100) },
						func() {
							a.comicZoom.Set(1.0)
							a.saveReaderPrefs()
						},
						s.Height(26), s.Padding(0, 8), s.Background(s.Transparent),
					)
					renderMediaPillBtn("+", func() {
						z := math.Round(min(2.0, a.comicZoom.Peek()+0.15)*100) / 100
						a.comicZoom.Set(z)
						a.saveReaderPrefs()
					}, s.Width(28), s.Height(26), s.Padding(0), s.Background(s.Transparent))
				})

				// 收藏切换
				ui.ButtonBase().
					Style(stMediaIconBtn).
					Label(a.trBind("detail_save")).
					Tooltip(a.trBind("detail_save")).
					OnClick(func() {
						if a.eng == nil || a.eng.Store == nil {
							return
						}
						det := detailSig.Peek()
						title := fallbackTitle
						coverURL, coverRef := "", ""
						if det != nil {
							title = det.Title
							if det.Cover != nil {
								coverURL, coverRef = det.Cover.URL, det.Cover.Referer
							}
						}
						next, _ := a.eng.Store.ToggleComicFavorite(contract.ComicFavoriteEntry{
							Source: string(sourceID), MangaID: mangaID, Title: title,
							CoverURL: coverURL, CoverReferer: coverRef,
						})
						favSig.Set(next)
						a.bumpLibrary()
					}).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							if favSig.Get() {
								return icons.Favorite()
							}
							return icons.FavoriteBorder()
						}).Style(s.Width(18), s.Height(18), s.Shrink(0), s.TextColor(func() s.Color {
							if favSig.Get() {
								return s.Hex("#FF7A98")
							}
							return theme.AdaptiveMediaOnOverlay
						}))
					})

				// 查看详情页
				renderMediaIconBtn(
					icons.Info(),
					18,
					a.trBind("nav_comics"),
					a.trBind("nav_comics"),
					func() {
						title := fallbackTitle
						if det := detailSig.Peek(); det != nil && det.Title != "" {
							title = det.Title
						}
						a.pushRoute(Route{
							Kind:     RouteComicDetail,
							SourceID: string(sourceID),
							ItemID:   mangaID,
							Title:    title,
						})
					},
				)

				// 章节目录右抽屉
				renderMediaIconBtn(
					icons.LibraryBooks(),
					18,
					a.trBind("comic_chapter_directory"),
					a.trBind("comic_chapter_directory"),
					func() {
						next := !tocOpen.Peek()
						settingsOpen.Set(false)
						tocOpen.Set(next)
						if next {
							a.postUI(func() {
								if tocList != nil && tocList.Valid() {
									curIdx := curChapIdx.Peek()
									for i, item := range filteredTOCMemo.Peek() {
										if item.OrigIdx == curIdx {
											tocList.ScrollTo(i, s.Center)
											break
										}
									}
								}
							})
						}
					},
				)

				// 漫画设置右抽屉
				renderMediaIconBtn(
					icons.Tune(),
					18,
					a.trBind("reader_comic_settings_title"),
					a.trBind("reader_comic_settings_title"),
					func() {
						next := !settingsOpen.Peek()
						tocOpen.Set(false)
						settingsOpen.Set(next)
					},
				)
			})
		})

		// 3. 底部悬浮进度滑块与上下话切换栏（沉浸收起时自动切换为右下角极简页码微标）
		ui.Show(func() bool { return chromeVisible.Get() || tocOpen.Get() || settingsOpen.Get() }, func() {
			ui.Row().Style(
				s.Position(s.Absolute), s.Bottom(14), s.Left(16), s.Right(16),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill), s.MaxWidth(820), s.Height(50), s.Padding(0, 14), s.Gap(12), s.Align(s.Center),
					s.Radius(18),
					s.Background(s.RGBA(10, 10, 12, 0.82)),
					s.TextColor(theme.AdaptiveMediaOnOverlay),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 24, Color: s.RGBA(0, 0, 0, 0.36)}),
				).Children(func() {
					renderMediaPillBtn(a.trBind("comic_previous_chapter"), func() { loadChapter(curChapIdx.Peek()-1, 0) }).
						Disabled(func() bool { return curChapIdx.Get() <= 0 })

					ui.Show(func() bool { return pageCountSig.Get() > 1 }, func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(100)).Children(func() {
							ui.DynamicOn(func() int { return max(1, pageCountSig.Get()-1) }, func(maxIdx int) {
								ui.Slider(pageSliderSig, 0, float64(maxIdx)).Style(s.Width(s.Fill))
							})
						})
					}, func() {
						ui.Spacer()
					})

					ui.Text(func() string {
						n := pageCountSig.Get()
						if n == 0 {
							return "0 / 0"
						}
						return fmt.Sprintf("%d / %d", curPageSig.Get()+1, n)
					}).Style(
						s.Padding(3, 10), s.Radius(10),
						s.Background(s.RGBA(255, 255, 255, 0.14)),
						s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.AdaptiveMediaOnOverlay), s.Shrink(0),
					)

					renderMediaPillBtn(a.trBind("comic_next_chapter"), func() { loadChapter(curChapIdx.Peek()+1, 0) }).
						Disabled(func() bool { return curChapIdx.Get()+1 >= len(chaptersSig.Get()) })
				})
			})
		}, func() {
			// 沉浸态角落极简页码微标（对齐 DESIGN.md）
			ui.Show(func() bool { return pageCountSig.Get() > 0 && !loading.Get() && errMsg.Get() == "" }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("%d / %d", curPageSig.Get()+1, pageCountSig.Get())
				}).Style(
					s.Position(s.Absolute), s.Bottom(14), s.Right(16),
					s.Padding(4, 10), s.Radius(12),
					s.Background(s.RGBA(0, 0, 0, 0.66)),
					s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(theme.AdaptiveMediaOnOverlay),
				)
			})
		})
	})

	// 章节目录右侧浮层抽屉（与 renderSideDrawer 几何一致，固定搜索与正倒序头 + 虚拟化目录列表）
	ui.DialogBase(tocOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(stDrawerBackdrop)
		panel.Style(stDrawerPanel, s.Width(360))

		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(18, 16, 14, 22),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(8),
			s.Shrink(0),
		).Children(func() {
			ui.Text(func() string {
				if n := len(chaptersSig.Get()); n > 0 {
					return fmt.Sprintf("%s (%d)", a.tr("comic_chapter_directory"), n)
				}
				return a.tr("comic_chapter_directory")
			}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))

			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(func() {
				renderTonalBtn(
					func() string {
						if tocDesc.Get() {
							return a.tr("comic_order_descending")
						}
						return a.tr("comic_order_ascending")
					},
					nil,
					func() {
						next := !tocDesc.Peek()
						tocDesc.Set(next)
						if a.eng != nil && a.eng.Store != nil {
							_ = a.eng.Store.SetComicChapterDescending(next)
						}
					},
					s.Height(28), s.Padding(0, 10),
				)
				renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), "Esc", func() { tocOpen.Set(false) })
			})
		})

		ui.Box().Style(stDivider)

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12, 16, 16, 18), s.Gap(10)).Children(func() {
			ui.TextInput(tocSearch).
				Placeholder(a.trBind("reader_search_chapters_hint")).
				Style(stInput, s.Width(s.Fill), s.Height(34), s.Shrink(0))

			ui.Show(func() bool { return len(filteredTOCMemo.Get()) == 0 }, func() {
				ui.Text(a.trBind("reader_chapter_search_empty")).Style(stMuted, s.Padding(12, 4))
			}, func() {
				tocList = ui.List(filteredTOCMemo, func(it comicIndexedChapter) string { return it.Chapter.ID }, func(it comicIndexedChapter, _ ui.ListRow) {
					item := it
					ui.Row().Style(
						stComicTocRowBase,
						s.Dynamic(func() s.Attr {
							if curChapIdx.Get() == item.OrigIdx {
								return stComicTocRowSelected
							}
							return stComicTocRowUnselected
						}),
					).OnClick(func() {
						loadChapter(item.OrigIdx, 0)
						tocOpen.Set(false)
					}).Children(func() {
						ui.Text(fmt.Sprintf("%02d", item.OrigIdx+1)).Style(stMuted, s.FontSize(11.5), s.Shrink(0))
						ui.Text(item.Chapter.Title).Style(
							s.FontSize(13.5), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
							s.TextColor(func() s.Color {
								if curChapIdx.Get() == item.OrigIdx {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
					})
				}).EstimatedRowHeight(40).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(2))
			})
		})
	})

	// 漫画阅读设置右侧浮层抽屉（实时预览左侧漫画画布，不遮挡页面）
	renderSideDrawer(
		settingsOpen,
		360,
		a.trBind("reader_comic_settings_title"),
		func() {
			// 阅读模式（条漫 / 左到右 / 右到左）
			ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
				ui.Text(a.trBind("reader_comic_mode_label")).Style(stSectionTitle)
				ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
					for _, m := range []struct {
						id, labelKey string
					}{
						{"WEBTOON", "reader_comic_mode_webtoon"},
						{"LTR", "reader_comic_mode_ltr"},
						{"RTL", "reader_comic_mode_rtl"},
					} {
						m := m
						renderTonalOption(
							a.trBind(m.labelKey),
							func() bool { return a.comicMode.Get() == m.id },
							func() {
								a.comicMode.Set(m.id)
								a.saveReaderPrefs()
							},
						)
					}
				})
			})

			// 条漫页间距（仅 WEBTOON 模式可见）
			ui.Show(func() bool { return a.comicMode.Get() == "WEBTOON" }, func() {
				ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
					ui.Text(a.trBind("reader_comic_gap_label")).Style(stSectionTitle)
					ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
						renderTonalOption(
							a.trBind("reader_comic_gap_seamless"),
							func() bool { return a.comicGapDp.Get() == 0 },
							func() {
								a.comicGapDp.Set(0)
								a.saveReaderPrefs()
							},
						)
						renderTonalOption(
							a.trBind("reader_comic_gap_spaced"),
							func() bool { return a.comicGapDp.Get() > 0 },
							func() {
								a.comicGapDp.Set(8)
								a.saveReaderPrefs()
							},
						)
					})
				})
			})

			// 画布缩放快捷调节
			ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.comicZoom.Get()*100) }).Style(stCardTitle)
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						renderTonalBtn("-", nil, func() {
							z := math.Round(max(0.5, a.comicZoom.Peek()-0.15)*100) / 100
							a.comicZoom.Set(z)
							a.saveReaderPrefs()
						}, s.Height(30), s.Width(34), s.Padding(0))
						renderTonalBtn("100%", nil, func() {
							a.comicZoom.Set(1.0)
							a.saveReaderPrefs()
						}, s.Height(30), s.Padding(0, 12))
						renderTonalBtn("+", nil, func() {
							z := math.Round(min(2.0, a.comicZoom.Peek()+0.15)*100) / 100
							a.comicZoom.Set(z)
							a.saveReaderPrefs()
						}, s.Height(30), s.Width(34), s.Padding(0))
					})
				})
			})

			// 画布底色（纯黑 / 深灰 / 浅白 + 色块预览）
			ui.Column().Style(stModalInset, s.Gap(10)).Children(func() {
				ui.Text(a.trBind("reader_comic_bg_label")).Style(stSectionTitle)
				ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
					for _, bg := range []struct {
						id, labelKey string
					}{
						{theme.ComicBgPureBlack, "reader_comic_bg_black"},
						{theme.ComicBgDarkGray, "reader_comic_bg_gray"},
						{theme.ComicBgWhite, "reader_comic_bg_white"},
					} {
						bg := bg
						ui.ButtonBase().
							Style(stTonalOption, s.Dynamic(func() s.Attr {
								return tonalOptionActiveAttr(a.comicBg.Get() == bg.id)
							})).
							OnClick(func() {
								a.comicBg.Set(bg.id)
								a.saveReaderPrefs()
							}).
							Children(func() {
								ui.Box().Style(
									s.Width(12), s.Height(12), s.Radius(6),
									s.BorderWidth(1), s.BorderColor(s.Palette.Border),
									s.Background(theme.ComicCanvasBackground(bg.id)),
									s.Shrink(0),
								)
								ui.Text(a.trBind(bg.labelKey)).Style(s.FontSize(12.5), s.SingleLine(true))
							})
					}
				})
			})
		},
	)
}

// renderSlicedComicPage 使用 media.ComicPageLoader 自动规划超长条漫的 4096px 垂直分片，
// 每片以无损原始清晰度加载为独立 GPU 位图无缝拼接，按真实画布宽度自适应缩放，且单图/单片加载失败支持就地重试。
func (a *App) renderSlicedComicPage(ctx context.Context, pageNum int, pageProxyURL string, canvasSize ui.Reader[ui.Size]) {
	c := ui.Current()
	slicesSig := ui.NewSignalFunc([]media.ComicSlice{}, func(_, _ []media.ComicSlice) bool { return false })

	pageCtx, cancel := context.WithCancel(ctx)
	ui.OnCleanup(cancel)

	if a.comicLoader != nil && pageProxyURL != "" {
		go func() {
			plan, err := a.comicLoader.PlanPage(pageCtx, pageProxyURL)
			if pageCtx.Err() != nil {
				return
			}
			if err != nil {
				// 元数据不可用时回退单张原图加载
				c.Post(func() {
					if pageCtx.Err() == nil {
						slicesSig.Set([]media.ComicSlice{{SliceIndex: 0, ProxyURL: pageProxyURL}})
					}
				})
				return
			}
			c.Post(func() {
				if pageCtx.Err() == nil {
					slicesSig.Set(plan.Slices)
				}
			})
		}()
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(0),
	).Children(func() {
		ui.For(slicesSig, func(sl media.ComicSlice) string {
			return fmt.Sprintf("%s#%d", sl.ProxyURL, sl.SliceIndex)
		}, func(sl media.ComicSlice) {
			slice := sl
			bmpSig := ui.NewSignal[*ui.Bitmap](nil)
			errSig := ui.NewSignal(false)

			var fetchSlice func()
			fetchSlice = func() {
				if a.comicLoader == nil {
					return
				}
				errSig.Set(false)
				if cached := a.comicLoader.FetchSliceBitmap(pageCtx, slice, func(b *ui.Bitmap, err error) {
					c.Post(func() {
						if pageCtx.Err() != nil {
							return
						}
						if err != nil || b == nil {
							errSig.Set(true)
							return
						}
						errSig.Set(false)
						bmpSig.Set(b)
					})
				}); cached != nil {
					bmpSig.Set(cached)
				}
			}

			// 命中内存缓存时直接初始化，避免视图体写信号；未命中则排入异步拉取
			if a.comicLoader != nil {
				if cached := a.comicLoader.FetchSliceBitmap(pageCtx, slice, func(b *ui.Bitmap, err error) {
					c.Post(func() {
						if pageCtx.Err() != nil {
							return
						}
						if err != nil || b == nil {
							errSig.Set(true)
							return
						}
						errSig.Set(false)
						bmpSig.Set(b)
					})
				}); cached != nil {
					bmpSig = ui.NewSignal[*ui.Bitmap](cached)
				}
			}

			ui.Box().Style(
				s.Dynamic(func() s.Attr {
					baseW := float32(780)
					if canvasSize != nil {
						if cw := canvasSize.Get().Width; cw > 80 {
							baseW = max(float32(320), min(float32(960), cw-32))
						}
					}
					w := baseW * float32(a.comicZoom.Get())
					if slice.Width > 0 && slice.Height > 0 {
						h := w * float32(slice.Height) / float32(slice.Width)
						return s.Of(s.Width(w), s.Height(h))
					}
					return s.Of(s.Width(w), s.MinHeight(420))
				}),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Show(func() bool { return bmpSig.Get() != nil }, func() {
					ui.Image(func() ui.ImageSource { return bmpSig.Get() }).
						Fit(ui.Contain).
						Style(s.Width(s.Fill), s.Height(s.Fill))
				}, func() {
					ui.Show(errSig, func() {
						ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
							ui.Icon(icons.Warning()).Style(s.Width(28), s.Height(28), s.TextColor(s.Hex("#9CA3AF")))
							ui.Text(a.trBind("comic_page_load_failed", pageNum)).Style(s.FontSize(13), s.TextColor(s.Hex("#D4D4D8")))
							renderMediaPillBtn(a.trBind("common_retry"), fetchSlice)
						})
					}, func() {
						ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Spinner().Style(s.FontSize(18), s.TextColor(s.Palette.TextMuted))
							ui.Text(a.trBind("comic_page_number", pageNum)).Style(s.FontSize(11.5), s.TextColor(s.Hex("#9CA3AF")))
						})
					})
				})
			})
		})
	})
}
