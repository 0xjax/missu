package uiapp

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dictText(kind string) string {
	lang := a.currentLang()
	switch kind {
	case "title":
		switch lang {
		case i18n.LangZhHans:
			return "离线词典"
		case i18n.LangZhHant:
			return "離線詞典"
		case i18n.LangJA:
			return "オフライン辞書"
		default:
			return "Offline Dictionary"
		}
	case "subtitle":
		switch lang {
		case i18n.LangZhHans:
			return "本地 ECDICT 查词 · 不保存查词记录"
		case i18n.LangZhHant:
			return "本機 ECDICT 查詞 · 不儲存查詞紀錄"
		case i18n.LangJA:
			return "ローカル ECDICT 辞書 · 履歴は保存しません"
		default:
			return "Local ECDICT lookup · Zero history saved"
		}
	case "placeholder":
		switch lang {
		case i18n.LangZhHans:
			return "输入英文单词…"
		case i18n.LangZhHant:
			return "輸入英文單字…"
		case i18n.LangJA:
			return "英単語を入力…"
		default:
			return "Type English word…"
		}
	case "clipboard":
		switch lang {
		case i18n.LangZhHans:
			return "查剪贴板"
		case i18n.LangZhHant:
			return "查剪貼簿"
		case i18n.LangJA:
			return "クリップボード検索"
		default:
			return "From clipboard"
		}
	default:
		switch lang {
		case i18n.LangZhHans:
			return "离线词典中未找到该词条"
		case i18n.LangZhHant:
			return "離線詞典中找不到該詞條"
		case i18n.LangJA:
			return "オフライン辞書に見つかりませんでした"
		default:
			return "Word not found in offline dictionary"
		}
	}
}

type novelIndexedChapter struct {
	OrigIdx int
	Chapter contract.NovelChapter
}

type novelBookPage struct {
	Index      int
	StartPara  int
	EndPara    int
	IsFirst    bool
	Title      string
	Paragraphs []string
}

// paginateNovelChapter 按真实画布宽高、字号、行距、页边距与单/双栏宽度计算每栏可容纳行数与字符宽并切分自然书页。
func paginateNovelChapter(title string, paragraphs []string, fontSize, lineHeight float64, marginMode string, twoCol bool, viewW, viewH float32) []novelBookPage {
	if len(paragraphs) == 0 {
		return []novelBookPage{{Index: 0, StartPara: 0, EndPara: 0, IsFirst: true, Title: title}}
	}
	if viewW < 360 {
		viewW = 920
	}
	if viewH < 260 {
		viewH = 680
	}

	maxW := float64(760)
	switch marginMode {
	case "NARROW":
		maxW = 900
	case "WIDE":
		maxW = 620
	}
	if twoCol {
		maxW = 1140
	}
	usableW := min(maxW, max(280.0, float64(viewW)-64.0))
	colW := usableW
	if twoCol {
		colW = max(240.0, (usableW-33.0)/2.0)
	}
	// 扣除上下内边距与翻页底栏高度，留出少量安全余量避免末行溢出
	usableH := max(180.0, float64(viewH)-96.0)
	fs := max(12.0, fontSize)
	lh := max(1.2, lineHeight)
	linePx := fs * lh
	// 中文按 2 个半角单位计，平均半角字宽约 0.54 * fontSize
	unitsPerLine := max(16, int(math.Floor(colW/(fs*0.54))))
	maxLinesPerPage := max(5, int(math.Floor(usableH/linePx)))

	// 每段估算占用的视觉行数（含段间距 14px 折算行高）
	paraGapLines := 14.0 / linePx
	paraLines := func(p string) float64 {
		units := 4 // 预留段首缩进宽度
		for _, r := range p {
			if r >= 128 {
				units += 2
			} else {
				units++
			}
		}
		lines := math.Ceil(float64(max(1, units)) / float64(unitsPerLine))
		return lines + paraGapLines
	}

	var pages []novelBookPage
	curParas := make([]string, 0, 16)
	curStart := 0
	// 首页标题占用约 2.6 行高度
	usedLines := 2.6
	isFirst := true

	flush := func(endPara int) {
		pg := novelBookPage{
			Index:      len(pages),
			StartPara:  curStart,
			EndPara:    max(curStart, endPara),
			IsFirst:    isFirst,
			Paragraphs: append([]string(nil), curParas...),
		}
		if isFirst {
			pg.Title = title
		}
		pages = append(pages, pg)
		curParas = curParas[:0]
		usedLines = 0
		isFirst = false
	}

	pageBudget := float64(maxLinesPerPage)
	for i, p := range paragraphs {
		pl := paraLines(p)
		if len(curParas) > 0 && usedLines+pl > pageBudget {
			flush(i - 1)
			curStart = i
		}
		// 超长单段按本栏剩余行数拆成自然片段，避免单页溢出
		if pl > pageBudget && utf8.RuneCountInString(p) > unitsPerLine {
			rs := []rune(p)
			step := max(40, int(math.Floor(max(3.0, pageBudget-1.0)*float64(unitsPerLine)/2.0)))
			for off := 0; off < len(rs); off += step {
				end := min(len(rs), off+step)
				chunk := string(rs[off:end])
				cl := paraLines(chunk)
				if len(curParas) > 0 && usedLines+cl > pageBudget {
					flush(i)
					curStart = i
				}
				curParas = append(curParas, chunk)
				usedLines += cl
			}
			continue
		}
		curParas = append(curParas, p)
		usedLines += pl
	}
	if len(curParas) > 0 {
		flush(len(paragraphs) - 1)
	}
	if len(pages) == 0 {
		return []novelBookPage{{Index: 0, StartPara: 0, EndPara: 0, IsFirst: true, Title: title}}
	}
	return pages
}

func findPageForParagraph(pages []novelBookPage, paraIdx int) int {
	if len(pages) == 0 || paraIdx <= 0 {
		return 0
	}
	for i, pg := range pages {
		if paraIdx >= pg.StartPara && paraIdx <= pg.EndPara {
			return i
		}
	}
	return len(pages) - 1
}

// novelChapterCache 维护最多 8 章内存 LRU 缓存，支持瞬切上下章与后台静默预取下一章。
type novelChapterCache struct {
	mu    sync.Mutex
	order []string
	data  map[string]*contract.NovelContent
}

func newNovelChapterCache() *novelChapterCache {
	return &novelChapterCache{data: make(map[string]*contract.NovelContent, 8)}
}

func (c *novelChapterCache) Get(id string) (*contract.NovelContent, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.data[id]
	return v, ok
}

func (c *novelChapterCache) Put(id string, content *contract.NovelContent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.data[id]; !exists {
		c.order = append(c.order, id)
	}
	c.data[id] = content
	for len(c.order) > 8 {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.data, evict)
	}
}

// renderNovelReaderView 渲染沉浸式小说阅读器：
// - 支持「滚屏」与「分页（含真左右双栏摊开书页）」双模式、段落进度实时追踪与断点恢复；
// - 6 套画布主题 + 快捷日夜切换、字号 14–28（带 A-/A+ 步进）、行距 140–220%、无衬线/衬线字体、窄/标准/宽页边距、中文段首缩进；
// - 8 章内存 LRU 缓存 + 下一章后台预加载、可搜索可排序目录、收藏与详情跳转、非破坏性切章错误提示，以及离线 ECDICT 查词面板。
func (a *App) renderNovelReaderView(route Route) {
	c := ui.Current()
	sourceID := contract.NovelSourceID(route.SourceID)
	novelID := route.ItemID
	initChapterID := route.ChapterID
	fallbackTitle := route.Title
	initParaFromRoute := max(0, route.Paragraph)
	cache := newNovelChapterCache()

	detailSig := ui.NewSignalFunc[*contract.NovelDetail](nil, func(x, y *contract.NovelDetail) bool { return x == y })
	chaptersSig := ui.NewSignalFunc([]contract.NovelChapter{}, func(_, _ []contract.NovelChapter) bool { return false })
	curChapIdx := ui.NewSignal(0)
	contentSig := ui.NewSignalFunc[*contract.NovelContent](nil, func(x, y *contract.NovelContent) bool { return x == y })
	curParaSig := ui.NewSignal(initParaFromRoute)
	curBookPage := ui.NewSignal(0)
	scrollPctSig := ui.NewSignal(0)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	chapSwitchErr := ui.NewSignal("")
	failedChapIdx := ui.NewSignal(-1)
	var failedChapPara int
	var failedChapAtEnd bool
	tocOpen := ui.NewSignal(false)
	tocSearch := ui.NewSignal("")
	tocDesc := ui.NewSignal(a.getNovelChapterDescending())
	typoOpen := ui.NewSignal(false)
	chromeVisible := ui.NewSignal(true)

	// 实时跟踪阅读区真实宽高（按 16px 量化防拖拽窗口抖动），用于精准分页
	canvasW := ui.NewSignal[float32](920)
	canvasH := ui.NewSignal[float32](680)
	progressSliderSig := ui.NewSignal(0.0)
	var syncingSlider bool
	var tocList *ui.ListElement[novelIndexedChapter, string]
	var lastWheelTurn time.Time
	var ptrDownX, ptrDownY float32
	var ptrDownActive bool

	initFav := false
	if a.eng != nil && a.eng.Store != nil {
		initFav, _ = a.eng.Store.IsNovelFavorite(string(sourceID), novelID)
	}
	favSig := ui.NewSignal(initFav)

	// 离线英文查词面板（默认收起，避免自动占掉 300px 阅读宽度，随时一键展开）
	dictOpen := ui.NewSignal(false)
	dictQuery := ui.NewSignal("")
	dictResult := ui.NewSignalFunc[*contract.DictEntry](nil, func(x, y *contract.DictEntry) bool { return x == y })
	dictNotFound := ui.NewSignal(false)

	novelScroll := ui.NewScrollState()
	var lastSavedPara = -1

	reqCtx, cancelReq := context.WithCancel(context.Background())
	ui.OnCleanup(cancelReq)

	isPagesUnit := func() bool {
		det := detailSig.Get()
		return det != nil && det.ContentUnit == contract.NovelUnitPages
	}

	pagesMemo := ui.NewMemoFunc(func() []novelBookPage {
		nc := contentSig.Get()
		if nc == nil {
			return nil
		}
		return paginateNovelChapter(
			nc.Title,
			nc.Paragraphs,
			a.novelFontSize.Get(),
			a.novelLineHeight.Get(),
			a.novelMargin.Get(),
			a.novelTwoCol.Get(),
			canvasW.Get(),
			canvasH.Get(),
		)
	}, func(_, _ []novelBookPage) bool { return false })

	// 排版参数变化时自动保持当前段落锚点，不丢阅读位置
	ui.Watch(func() int { return len(pagesMemo.Get()) }, func(n, prev int) {
		if n > 0 && prev > 0 && a.novelPageMode.Peek() == "PAGED" {
			pg := findPageForParagraph(pagesMemo.Peek(), curParaSig.Peek())
			if a.novelTwoCol.Peek() {
				pg = (pg / 2) * 2
			}
			curBookPage.Set(pg)
			if n > 1 {
				syncingSlider = true
				progressSliderSig.Set(float64(pg) * 100.0 / float64(n-1))
				syncingSlider = false
			}
		}
	})

	// 持久化字号与行距偏好（放在视图顶层而非 Dialog 内，避免重复注册监听）
	ui.Watch(a.novelFontSize.Get, func(v, prev float64) {
		if v != prev {
			a.saveReaderPrefs()
		}
	})
	ui.Watch(a.novelLineHeight.Get, func(v, prev float64) {
		if v != prev {
			a.saveReaderPrefs()
		}
	})

	saveProgress := func(paraIdx int) {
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
		_ = a.eng.Store.RecordNovelHistory(contract.NovelHistoryEntry{
			Source: string(sourceID), NovelID: novelID, Title: title,
			CoverURL: coverURL, CoverReferer: coverRef,
			ChapterID: ch.ID, ChapterTitle: ch.Title, Paragraph: max(0, paraIdx),
		})
		a.postUI(func() { a.bumpLibrary() })
	}

	// 滚屏模式实时追踪阅读进度并保存段落位置
	ui.Watch(novelScroll.Y, func(y, _ float32) {
		if a.novelPageMode.Peek() != "SCROLL" {
			return
		}
		nc := contentSig.Peek()
		if nc == nil || len(nc.Paragraphs) == 0 {
			return
		}
		maxY := novelScroll.MaxY()
		frac := float32(0)
		if maxY > 1 {
			frac = y / maxY
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
		}
		pct := int(math.Round(float64(frac) * 100))
		if pct != scrollPctSig.Peek() {
			scrollPctSig.Set(pct)
			if !syncingSlider {
				syncingSlider = true
				progressSliderSig.Set(float64(pct))
				syncingSlider = false
			}
		}
		paraIdx := int(math.Round(float64(frac) * float64(len(nc.Paragraphs)-1)))
		if paraIdx != curParaSig.Peek() {
			curParaSig.Set(paraIdx)
			if absInt(paraIdx-lastSavedPara) >= 2 || paraIdx == 0 || paraIdx == len(nc.Paragraphs)-1 {
				lastSavedPara = paraIdx
				go saveProgress(paraIdx)
			}
		}
	})

	lookupWord := func(raw string) {
		w := strings.TrimSpace(raw)
		if w == "" || a.eng == nil || a.eng.Dict == nil {
			return
		}
		dictQuery.Set(w)
		if entry, ok := a.eng.Dict.Lookup(w); ok {
			dictResult.Set(entry)
			dictNotFound.Set(false)
		} else {
			dictResult.Set(nil)
			dictNotFound.Set(true)
		}
		dictOpen.Set(true)
	}

	var loadChapterByIndex func(idx int, startPara int, startAtEnd bool)
	loadChapterByIndex = func(idx int, startPara int, startAtEnd bool) {
		chaps := chaptersSig.Peek()
		if idx < 0 || idx >= len(chaps) || a.eng == nil || a.eng.Novels == nil {
			return
		}
		api, ok := a.eng.Novels.Get(sourceID)
		if !ok {
			return
		}
		ch := chaps[idx]
		hasExisting := contentSig.Peek() != nil

		prefetchNext := func() {
			if idx+1 < len(chaps) {
				nextCh := chaps[idx+1]
				if _, hit := cache.Get(nextCh.ID); !hit {
					go func() {
						if nc, err := api.GetChapter(reqCtx, novelID, nextCh.ID); err == nil && nc != nil {
							cache.Put(nextCh.ID, nc)
						}
					}()
				}
			}
		}

		applyContent := func(nc *contract.NovelContent) {
			curChapIdx.Set(idx)
			loading.Set(false)
			errMsg.Set("")
			chapSwitchErr.Set("")
			failedChapIdx.Set(-1)
			contentSig.Set(nc)

			totalParas := len(nc.Paragraphs)
			targetPara := clampInt(startPara, 0, max(0, totalParas-1))
			if startAtEnd && totalParas > 0 {
				targetPara = totalParas - 1
			}
			curParaSig.Set(targetPara)
			lastSavedPara = targetPara

			pages := paginateNovelChapter(
				nc.Title, nc.Paragraphs,
				a.novelFontSize.Peek(), a.novelLineHeight.Peek(),
				a.novelMargin.Peek(), a.novelTwoCol.Peek(),
				canvasW.Peek(), canvasH.Peek(),
			)
			pg := findPageForParagraph(pages, targetPara)
			if startAtEnd && len(pages) > 0 {
				pg = len(pages) - 1
			}
			if a.novelTwoCol.Peek() {
				pg = (pg / 2) * 2
			}
			curBookPage.Set(pg)

			if a.novelPageMode.Peek() == "PAGED" {
				syncingSlider = true
				if len(pages) > 1 {
					progressSliderSig.Set(float64(pg) * 100.0 / float64(len(pages)-1))
				} else {
					progressSliderSig.Set(100)
				}
				syncingSlider = false
			} else {
				if targetPara == 0 {
					scrollPctSig.Set(0)
					syncingSlider = true
					progressSliderSig.Set(0)
					syncingSlider = false
					novelScroll.ScrollTo(0, 0)
				} else if totalParas > 1 {
					frac := float32(targetPara) / float32(totalParas-1)
					pct := int(math.Round(float64(frac) * 100))
					scrollPctSig.Set(pct)
					syncingSlider = true
					progressSliderSig.Set(float64(pct))
					syncingSlider = false
					a.postUI(func() {
						if maxY := novelScroll.MaxY(); maxY > 0 {
							novelScroll.ScrollTo(0, maxY*frac)
						}
					})
				}
			}

			go saveProgress(targetPara)
			prefetchNext()
		}

		if cached, hit := cache.Get(ch.ID); hit {
			applyContent(cached)
			return
		}

		if !hasExisting {
			loading.Set(true)
			errMsg.Set("")
		} else {
			chapSwitchErr.Set("")
		}
		go func() {
			nc, err := api.GetChapter(reqCtx, novelID, ch.ID)
			if reqCtx.Err() != nil {
				return
			}
			if err != nil {
				a.postUI(func() {
					loading.Set(false)
					msg := a.formatUserErrorPeek(err)
					if contentSig.Peek() != nil {
						// 保留当前正在阅读的正文，记录失败目标章节以便精准重试
						failedChapIdx.Set(idx)
						failedChapPara = startPara
						failedChapAtEnd = startAtEnd
						chapSwitchErr.Set(msg)
					} else {
						errMsg.Set(msg)
					}
				})
				return
			}
			cache.Put(ch.ID, nc)
			a.postUI(func() { applyContent(nc) })
		}()
	}

	// 翻页 / 滚屏与章节切换动作（修复快捷键不再粗暴跳整章）
	goPrevChapter := func() {
		if i := curChapIdx.Peek(); i > 0 {
			loadChapterByIndex(i-1, 0, false)
		}
	}
	goNextChapter := func() {
		chaps := chaptersSig.Peek()
		if i := curChapIdx.Peek(); i+1 < len(chaps) {
			loadChapterByIndex(i+1, 0, false)
		}
	}
	stepNextPage := func() {
		if a.novelPageMode.Peek() == "PAGED" {
			pages := pagesMemo.Peek()
			step := 1
			if a.novelTwoCol.Peek() {
				step = 2
			}
			nextPg := curBookPage.Peek() + step
			if nextPg < len(pages) {
				curBookPage.Set(nextPg)
				if len(pages) > 1 {
					syncingSlider = true
					progressSliderSig.Set(float64(nextPg) * 100.0 / float64(len(pages)-1))
					syncingSlider = false
				}
				para := pages[nextPg].StartPara
				curParaSig.Set(para)
				lastSavedPara = para
				go saveProgress(para)
				return
			}
			goNextChapter()
			return
		}
		// SCROLL 模式：平滑向下翻 1 屏，滚到底后再切下一章
		maxY := novelScroll.MaxY()
		curY := novelScroll.Y()
		if maxY > 0 && curY < maxY-12 {
			novelScroll.ScrollTo(0, min(maxY, curY+520))
			return
		}
		goNextChapter()
	}
	stepPrevPage := func() {
		if a.novelPageMode.Peek() == "PAGED" {
			pages := pagesMemo.Peek()
			step := 1
			if a.novelTwoCol.Peek() {
				step = 2
			}
			prevPg := curBookPage.Peek() - step
			if prevPg >= 0 && prevPg < len(pages) {
				curBookPage.Set(prevPg)
				if len(pages) > 1 {
					syncingSlider = true
					progressSliderSig.Set(float64(prevPg) * 100.0 / float64(len(pages)-1))
					syncingSlider = false
				}
				para := pages[prevPg].StartPara
				curParaSig.Set(para)
				lastSavedPara = para
				go saveProgress(para)
				return
			}
			if i := curChapIdx.Peek(); i > 0 {
				loadChapterByIndex(i-1, 0, true)
			}
			return
		}
		// SCROLL 模式：向上翻 1 屏，滚到顶后再切上一章
		curY := novelScroll.Y()
		if curY > 12 {
			novelScroll.ScrollTo(0, max(float32(0), curY-520))
			return
		}
		goPrevChapter()
	}

	// 底部章内进度滑块拖动跳转（同时支持滚屏与分页模式）
	ui.Watch(progressSliderSig.Get, func(val, _ float64) {
		if syncingSlider {
			return
		}
		pct := max(0.0, min(100.0, val))
		if a.novelPageMode.Peek() == "PAGED" {
			pages := pagesMemo.Peek()
			if len(pages) == 0 {
				return
			}
			targetPg := int(math.Round(pct / 100.0 * float64(len(pages)-1)))
			if a.novelTwoCol.Peek() {
				targetPg = (targetPg / 2) * 2
			}
			targetPg = clampInt(targetPg, 0, len(pages)-1)
			if targetPg != curBookPage.Peek() {
				curBookPage.Set(targetPg)
				para := pages[targetPg].StartPara
				curParaSig.Set(para)
				lastSavedPara = para
				go saveProgress(para)
			}
			return
		}
		maxY := novelScroll.MaxY()
		if maxY > 0 {
			novelScroll.ScrollTo(0, maxY*float32(pct/100.0))
		}
	})

	unhookPrev := a.setKeyHook("prev", stepPrevPage)
	unhookNext := a.setKeyHook("next", stepNextPage)
	unhookSpace := a.setKeyHook("space", stepNextPage)
	unhookPrevCh := a.setKeyHook("prev_chapter", goPrevChapter)
	unhookNextCh := a.setKeyHook("next_chapter", goNextChapter)
	ui.OnCleanup(func() {
		unhookPrev()
		unhookNext()
		unhookSpace()
		unhookPrevCh()
		unhookNextCh()
	})

	// 优先命中 5 分钟详情缓存，再加载首章正文并恢复断点段落
	go func() {
		if a.eng == nil || a.eng.Novels == nil {
			return
		}
		det := a.getCachedNovelDetail(sourceID, novelID)
		if det == nil {
			api, ok := a.eng.Novels.Get(sourceID)
			if !ok {
				return
			}
			var err error
			det, err = api.GetDetail(reqCtx, novelID)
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
			a.putCachedNovelDetail(sourceID, novelID, det)
		}
		targetIdx := 0
		resumePara := initParaFromRoute
		if initChapterID != "" {
			for i, ch := range det.Chapters {
				if ch.ID == initChapterID {
					targetIdx = i
					break
				}
			}
		} else if a.eng.Store != nil {
			if h, ok, _ := a.eng.Store.GetNovelHistory(string(sourceID), novelID); ok && h != nil {
				for i, ch := range det.Chapters {
					if ch.ID == h.ChapterID {
						targetIdx = i
						if resumePara == 0 {
							resumePara = h.Paragraph
						}
						break
					}
				}
			}
		}
		a.postUI(func() {
			detailSig.Set(det)
			chaptersSig.Set(append([]contract.NovelChapter(nil), det.Chapters...))
			if len(det.Chapters) > 0 {
				loadChapterByIndex(targetIdx, resumePara, false)
			} else {
				loading.Set(false)
				errMsg.Set(a.trPeek("novel_no_chapters"))
			}
		})
	}()

	paletteMemo := ui.NewMemo(func() theme.NovelPalette {
		tok := theme.TokensFromContext(c)
		return theme.NovelCanvasPalette(a.novelTheme.Get(), c.Theme().Dark, tok)
	})

	// TOC 过滤 + 正倒序派生
	filteredTOCMemo := ui.NewMemoFunc(func() []novelIndexedChapter {
		chaps := chaptersSig.Get()
		q := strings.ToLower(strings.TrimSpace(tocSearch.Get()))
		desc := tocDesc.Get()
		out := make([]novelIndexedChapter, 0, len(chaps))
		for i, ch := range chaps {
			if q != "" {
				numStr := fmt.Sprintf("%d", i+1)
				if !strings.Contains(strings.ToLower(ch.Title), q) && !strings.Contains(numStr, q) {
					continue
				}
			}
			out = append(out, novelIndexedChapter{OrigIdx: i, Chapter: ch})
		}
		if desc {
			for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
				out[i], out[j] = out[j], out[i]
			}
		}
		return out
	}, func(_, _ []novelIndexedChapter) bool { return false })

	proseFontAttr := func() s.Attr {
		if a.novelFontFamily.Get() == "SERIF" {
			return s.Font("Georgia, SimSun, serif")
		}
		return s.Of()
	}

	renderParagraphs := func(paras []string) {
		for _, p := range paras {
			para := p
			ui.Text(func() string {
				if a.novelIndent.Get() && !isASCIIParagraph(para) {
					return "　　" + para
				}
				return para
			}).Style(
				s.FontSize(func() float32 { return float32(a.novelFontSize.Get()) }),
				s.LineHeight(func() float32 { return float32(a.novelLineHeight.Get()) }),
				s.TextColor(func() s.Color { return paletteMemo.Get().Foreground }),
				s.Dynamic(proseFontAttr),
			).Selectable()
		}
	}

	isNightTheme := func() bool {
		t := a.novelTheme.Get()
		if t == theme.NovelThemeCharcoal || t == theme.NovelThemeAMOLED {
			return true
		}
		return t == theme.NovelThemeFollowApp && c.Theme().Dark
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Background(func() s.Color { return paletteMemo.Get().Background }),
		s.TextColor(func() s.Color { return paletteMemo.Get().Foreground }),
	).Children(func() {
		// 1. 顶部极简阅读器栏（点击正文中央可收起/展开实现纯沉浸阅读）
		ui.Show(func() bool { return chromeVisible.Get() || tocOpen.Get() || typoOpen.Get() || dictOpen.Get() || loading.Get() || errMsg.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(46), s.Padding(0, 16), s.Gap(8), s.Align(s.Center), s.Shrink(0),
				s.Background(func() s.Color { return paletteMemo.Get().BarBackground }),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(func() s.Color { return paletteMemo.Get().BarBorder }),
			).Children(func() {
			renderIconBtn(icons.ArrowBack(), 18, a.trBind("common_back"), a.trBind("common_back"), func() { a.popRoute() })
			ui.Text(func() string {
				if nc := contentSig.Get(); nc != nil && nc.Title != "" {
					return nc.Title
				}
				return fallbackTitle
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))

			ui.Text(func() string {
				total := len(chaptersSig.Get())
				if total == 0 {
					return ""
				}
				return fmt.Sprintf("%d / %d", curChapIdx.Get()+1, total)
			}).Style(s.FontSize(12), s.TextColor(func() s.Color { return paletteMemo.Get().Muted }), s.Shrink(0))

			// 收藏
			renderIconBtn(
				func() *ui.SVG {
					if favSig.Get() {
						return icons.Favorite()
					}
					return icons.FavoriteBorder()
				},
				18,
				a.trBind("detail_save"),
				a.trBind("detail_save"),
				func() {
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
					next, _ := a.eng.Store.ToggleNovelFavorite(contract.NovelFavoriteEntry{
						Source: string(sourceID), NovelID: novelID, Title: title,
						CoverURL: coverURL, CoverReferer: coverRef,
					})
					favSig.Set(next)
					a.bumpLibrary()
				},
				s.TextColor(func() s.Color {
					if favSig.Get() {
						return s.Palette.Accent
					}
					return s.Palette.TextMuted
				}),
			)

			// 快捷日/夜画布切换（纸感 <-> 夜间炭灰）
			renderIconBtn(
				func() *ui.SVG {
					if isNightTheme() {
						return icons.LightMode()
					}
					return icons.DarkMode()
				},
				18,
				func() string {
					if isNightTheme() {
						return a.tr("reader_quick_day")
					}
					return a.tr("reader_quick_night")
				},
				func() string {
					if isNightTheme() {
						return a.tr("reader_quick_day")
					}
					return a.tr("reader_quick_night")
				},
				func() {
					if isNightTheme() {
						a.novelTheme.Set(theme.NovelThemePaper)
					} else {
						a.novelTheme.Set(theme.NovelThemeCharcoal)
					}
					a.saveReaderPrefs()
				},
			)

			// 查看详情
			renderIconBtn(
				icons.Info(),
				18,
				a.trBind("nav_novels"),
				a.trBind("nav_novels"),
				func() {
					title := fallbackTitle
					if det := detailSig.Peek(); det != nil && det.Title != "" {
						title = det.Title
					}
					a.pushRoute(Route{
						Kind:     RouteNovelDetail,
						SourceID: string(sourceID),
						ItemID:   novelID,
						Title:    title,
					})
				},
			)

			// 离线查词切换
			renderIconBtn(
				icons.Translate(),
				18,
				func() string { return a.dictText("title") },
				func() string { return a.dictText("title") },
				func() { dictOpen.Set(!dictOpen.Peek()) },
			)

			// 目录按钮（打开时自动滚动定位到当前章节）
			renderIconBtn(
				icons.LibraryBooks(),
				18,
				a.trBind("comic_chapter_directory"),
				a.trBind("comic_chapter_directory"),
				func() {
					next := !tocOpen.Peek()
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

			// 排版与主题按钮
			renderIconBtn(
				icons.FormatSize(),
				18,
				a.trBind("reader_typography_title"),
				a.trBind("reader_typography_title"),
				func() { typoOpen.Set(!typoOpen.Peek()) },
			)
			})
		})

		// 非破坏性切章错误提示条（保留正在阅读的正文，精准重试失败的目标章节）
		ui.Show(func() bool { return chapSwitchErr.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(8, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
				s.Background(s.Palette.SurfaceHover),
			).Children(func() {
				ui.Text(chapSwitchErr).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger), s.Grow(1))
				renderTonalBtn(a.trBind("common_retry"), icons.Refresh(), func() {
					chapSwitchErr.Set("")
					if target := failedChapIdx.Peek(); target >= 0 {
						loadChapterByIndex(target, failedChapPara, failedChapAtEnd)
					} else {
						goNextChapter()
					}
				}, s.Height(28), s.Padding(0, 10))
			})
		})

		// 2. 主体阅读区 + 可选侧边目录 / 查词面板
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// 左侧可搜索可排序章节目录
			ui.Show(tocOpen, func() {
				ui.Column().Style(
					s.Width(290), s.Height(s.Fill), s.Shrink(0), s.Padding(12), s.Gap(8),
					s.Background(func() s.Color { return paletteMemo.Get().BarBackground }),
					s.BorderWidth(0, 1, 0, 0),
					s.BorderColor(func() s.Color { return paletteMemo.Get().BarBorder }),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(a.trBind("comic_chapter_directory")).Style(stSectionTitle)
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
								a.setNovelChapterDescending(next)
							},
							s.Height(26), s.Padding(0, 10),
						)
					})
					ui.TextInput(tocSearch).
						Placeholder(a.trBind("reader_search_chapters_hint")).
						Style(stInput, s.Width(s.Fill), s.Height(32))

					ui.Show(func() bool { return len(filteredTOCMemo.Get()) == 0 }, func() {
						ui.Text(a.trBind("reader_chapter_search_empty")).Style(stMuted, s.Padding(10, 4))
					}, func() {
						tocList = ui.List(filteredTOCMemo, func(it novelIndexedChapter) string { return it.Chapter.ID }, func(it novelIndexedChapter, _ ui.ListRow) {
							item := it
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
								s.Dynamic(func() s.Attr {
									if curChapIdx.Get() == item.OrigIdx {
										return s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
									}
									return s.Of()
								}),
							).OnClick(func() {
								loadChapterByIndex(item.OrigIdx, 0, false)
								tocOpen.Set(false)
							}).Children(func() {
								ui.Text(fmt.Sprintf("%02d", item.OrigIdx+1)).Style(stMuted, s.FontSize(11.5), s.Shrink(0))
								ui.Text(item.Chapter.Title).Style(s.FontSize(13), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
							})
						}).EstimatedRowHeight(38).Style(s.Width(s.Fill), s.Grow(1))
					})
				})
			})

			// 中间正文画布（滚屏模式 / 按真实窗口尺寸动态分页的书页模式 + 点击/滚轮翻页 + 双击/右键离线查词）
			canvasBox := ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip))
			canvasSize := canvasBox.Size()
			ui.Watch(canvasSize.Get, func(sz, _ ui.Size) {
				if sz.Width <= 100 || sz.Height <= 100 {
					return
				}
				qw := float32(int(sz.Width/16) * 16)
				qh := float32(int(sz.Height/16) * 16)
				if qw > 0 && qw != canvasW.Peek() {
					canvasW.Set(qw)
				}
				if qh > 0 && qh != canvasH.Peek() {
					canvasH.Set(qh)
				}
			})
			extractSelectedEnglishWord := func() string {
				parts := canvasBox.SelectedTexts()
				if len(parts) == 0 {
					return ""
				}
				var sb strings.Builder
				for _, pt := range parts {
					rs := []rune(pt.Text)
					st, ed := clampInt(pt.Start, 0, len(rs)), clampInt(pt.End, 0, len(rs))
					if ed > st {
						sb.WriteString(string(rs[st:ed]))
					}
				}
				return cleanEnglishLookupWord(sb.String())
			}
			canvasBox.ContextMenu(func(m *ui.Menu) {
				if word := extractSelectedEnglishWord(); word != "" {
					m.Item(a.dictText("title") + ": " + word).OnClick(func() {
						lookupWord(word)
					})
				}
			}).OnScroll(func(ev ui.ScrollEvent) bool {
				if a.novelPageMode.Peek() == "PAGED" && math.Abs(float64(ev.DY)) >= 10 {
					now := time.Now()
					if now.Sub(lastWheelTurn) >= 180*time.Millisecond {
						lastWheelTurn = now
						if ev.DY > 0 {
							stepNextPage()
						} else {
							stepPrevPage()
						}
					}
					return true
				}
				return false
			}).OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 || loading.Peek() || errMsg.Peek() != "" || contentSig.Peek() == nil {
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
					// 双击英文单词：等待原生选词落定后自动查离线词典
					if ev.Clicks == 2 {
						a.postUI(func() {
							if word := extractSelectedEnglishWord(); word != "" {
								lookupWord(word)
							}
						})
						return
					}
					// 正在选中文本时不误触发翻页或收栏
					if canvasBox.Selecting() || len(canvasBox.SelectedTexts()) > 0 {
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
					if a.novelPageMode.Peek() == "PAGED" {
						if relX < 0.25 {
							stepPrevPage()
							return
						}
						if relX > 0.75 {
							stepNextPage()
							return
						}
					}
					if relX >= 0.25 && relX <= 0.75 {
						chromeVisible.Set(!chromeVisible.Peek())
					}
				case ui.PointerCancel:
					ptrDownActive = false
				}
			}).Children(func() {
				ui.Show(func() bool { return errMsg.Get() != "" }, func() {
					renderErrorState(errMsg.Get, a.trBind("common_retry"), func() {
						loadChapterByIndex(curChapIdx.Peek(), curParaSig.Peek(), false)
					})
				}, func() {
					ui.Show(loading, func() {
						renderLoadingState(a.loadingTextBind())
					}, func() {
						ui.DynamicOn(a.novelPageMode.Get, func(mode string) {
							if mode == "PAGED" {
								// 真视口分页模式：按实际画布尺寸排版，直接完整呈现书页（无需再套滚动容器）
								ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Padding(22, 32, 14, 32), s.Gap(10)).Children(func() {
									ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
										ui.DynamicOn(func() string {
											pages := pagesMemo.Get()
											idx := curBookPage.Get()
											return fmt.Sprintf("%d|%d|%v|%s", len(pages), idx, a.novelTwoCol.Get(), a.novelMargin.Get())
										}, func(_ string) {
											pages := pagesMemo.Peek()
											if len(pages) == 0 {
												renderEmptyState(icons.MenuBook(), a.trBind("novel_reader_empty"), nil, nil, nil)
												return
											}
											idx := clampInt(curBookPage.Peek(), 0, len(pages)-1)
											two := a.novelTwoCol.Peek()
											margin := a.novelMargin.Peek()
											maxW := float32(760)
											switch margin {
											case "NARROW":
												maxW = 900
											case "WIDE":
												maxW = 620
											}
											if two {
												maxW = 1140
											}

											renderOnePage := func(pg novelBookPage) {
												ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(14)).Children(func() {
													if pg.IsFirst && pg.Title != "" {
														ui.Text(pg.Title).Style(
															s.FontSize(func() float32 { return float32(a.novelFontSize.Get()) + 5 }),
															s.FontWeight(s.Bold),
															s.TextColor(func() s.Color { return paletteMemo.Get().Foreground }),
															s.Dynamic(proseFontAttr),
														)
													}
													renderParagraphs(pg.Paragraphs)
												})
											}

											ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
												ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Gap(18)).Children(func() {
													if two {
														leftIdx := (idx / 2) * 2
														ui.Row().Style(s.Width(s.Fill), s.Gap(32), s.Align(s.Start)).Children(func() {
															renderOnePage(pages[leftIdx])
															ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(func() s.Color { return paletteMemo.Get().BarBorder }), s.Shrink(0))
															if leftIdx+1 < len(pages) {
																renderOnePage(pages[leftIdx+1])
															} else {
																ui.Box().Style(s.Grow(1))
															}
														})
													} else {
														renderOnePage(pages[idx])
													}
												})
											})
										})
									})

									// 极简分页页码提示条（沉浸收起栏时仅留一行柔和页码，展开时展示上下页按钮）
									ui.Row().Style(s.Width(s.Fill), s.MaxWidth(760), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Shrink(0)).Children(func() {
										ui.Show(chromeVisible, func() {
											renderTonalBtn(a.trBind("novel_previous_page"), icons.ArrowBack(), stepPrevPage, s.Height(32))
										}, func() {
											ui.Spacer()
										})
										ui.Text(func() string {
											pages := pagesMemo.Get()
											if len(pages) == 0 {
												return "0 / 0"
											}
											cur := clampInt(curBookPage.Get(), 0, len(pages)-1)
											if a.novelTwoCol.Get() {
												left := (cur/2)*2 + 1
												right := min(len(pages), left+1)
												if right > left {
													return fmt.Sprintf("%d-%d / %d", left, right, len(pages))
												}
												return fmt.Sprintf("%d / %d", left, len(pages))
											}
											return fmt.Sprintf("%d / %d", cur+1, len(pages))
										}).Style(s.FontSize(12), s.TextColor(func() s.Color { return paletteMemo.Get().Muted }))
										ui.Show(chromeVisible, func() {
											renderPrimaryBtn(a.trBind("novel_next_page"), icons.ArrowForward(), stepNextPage, s.Height(32))
										}, func() {
											ui.Spacer()
										})
									})
								})
								return
							}

							// SCROLL 滚屏模式（单栏居中按页边距设置，绑定 ScrollState 实时追踪段落进度）
							ui.ScrollView().TrackScroll(novelScroll).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(28, 36), s.Gap(18)).Children(func() {
									ui.DynamicOn(func() string {
										nc := contentSig.Get()
										if nc == nil {
											return ""
										}
										return fmt.Sprintf("%s|%d|%s", nc.Title, len(nc.Paragraphs), a.novelMargin.Get())
									}, func(_ string) {
										nc := contentSig.Peek()
										if nc == nil {
											return
										}
										maxW := float32(760)
										switch a.novelMargin.Peek() {
										case "NARROW":
											maxW = 920
										case "WIDE":
											maxW = 620
										}
										ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Gap(14)).Children(func() {
											ui.Text(nc.Title).Style(
												s.FontSize(func() float32 { return float32(a.novelFontSize.Get()) + 5 }),
												s.FontWeight(s.Bold),
												s.TextColor(func() s.Color { return paletteMemo.Get().Foreground }),
												s.Dynamic(proseFontAttr),
											)

											if len(nc.Paragraphs) == 0 {
												renderEmptyState(icons.MenuBook(), a.trBind("novel_reader_empty"), nil, nil, nil)
											} else {
												renderParagraphs(nc.Paragraphs)
											}

											// 章末卡 + 上下章/页切换条（遵循 ContentUnit）
											ui.Column().Style(
												s.Width(s.Fill), s.Padding(24, 0, 12, 0), s.Gap(12), s.Align(s.Center),
											).Children(func() {
												ui.Text(func() string {
													if isPagesUnit() {
														return a.tr("novel_page_finished", nc.Title)
													}
													return a.tr("comic_chapter_finished", nc.Title)
												}).Style(s.FontSize(13), s.TextColor(func() s.Color { return paletteMemo.Get().Muted }))

												ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
													renderTonalBtn(
														func() string {
															if isPagesUnit() {
																return a.tr("novel_previous_page")
															}
															return a.tr("comic_previous_chapter")
														},
														nil,
														goPrevChapter,
													).Disabled(func() bool { return curChapIdx.Get() <= 0 })

													renderPrimaryBtn(
														func() string {
															chaps := chaptersSig.Get()
															nextIdx := curChapIdx.Get() + 1
															if nextIdx >= 0 && nextIdx < len(chaps) && !isPagesUnit() {
																return a.tr("comic_next_chapter_title", chaps[nextIdx].Title)
															}
															if isPagesUnit() {
																return a.tr("novel_next_page")
															}
															return a.tr("comic_next_chapter")
														},
														nil,
														goNextChapter,
													).Disabled(func() bool { return curChapIdx.Get()+1 >= len(chaptersSig.Get()) })
												})
											})
										})
									})
								})
							})
						})
					})
				})
			})

			// 右侧可折叠离线英文查词面板（调用 engine.Dict.Lookup，支持一键查剪贴板，零记录）
			ui.Show(dictOpen, func() {
				ui.Column().Style(
					s.Width(300), s.Height(s.Fill), s.Shrink(0), s.Padding(16), s.Gap(12),
					s.Background(func() s.Color { return paletteMemo.Get().BarBackground }),
					s.BorderWidth(0, 0, 0, 1),
					s.BorderColor(func() s.Color { return paletteMemo.Get().BarBorder }),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(func() string { return a.dictText("title") }).Style(stCardTitle)
						renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { dictOpen.Set(false) })
					})
					ui.Text(func() string { return a.dictText("subtitle") }).Style(stMuted)
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.TextInput(dictQuery).
							Placeholder(func() string { return a.dictText("placeholder") }).
							OnSubmit(func() { lookupWord(dictQuery.Peek()) }).
							Style(stInput, s.Grow(1))
						renderPrimaryBtn(a.trBind("search_open"), nil, func() { lookupWord(dictQuery.Peek()) }, s.Height(36), s.Padding(0, 12))
					})
					renderTonalBtn(
						func() string { return a.dictText("clipboard") },
						icons.Translate(),
						func() {
							if txt := c.Clipboard().Text(); txt != "" {
								word := strings.TrimSpace(txt)
								if fields := strings.Fields(word); len(fields) > 0 {
									word = strings.Trim(fields[0], ".,;:!?\"'()[]{}")
								}
								if word != "" {
									lookupWord(word)
								}
							}
						},
						s.Width(s.Fill), s.Height(32),
					)

					ui.Show(func() bool { return dictResult.Get() != nil }, func() {
						ui.Column().Style(stCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Text(func() string {
								if e := dictResult.Get(); e != nil {
									return e.Word
								}
								return ""
							}).Style(s.FontSize(18), s.FontWeight(s.Bold))
							ui.Show(func() bool {
								e := dictResult.Get()
								return e != nil && e.Phonetic != ""
							}, func() {
								ui.Text(func() string {
									if e := dictResult.Get(); e != nil {
										return "/" + e.Phonetic + "/"
									}
									return ""
								}).Style(stMuted)
							})
							ui.Text(func() string {
								if e := dictResult.Get(); e != nil {
									return e.Translation
								}
								return ""
							}).Style(s.FontSize(14), s.LineHeight(1.6)).Selectable()
							ui.Show(func() bool {
								e := dictResult.Get()
								return e != nil && e.Definition != ""
							}, func() {
								ui.Text(func() string {
									if e := dictResult.Get(); e != nil {
										return e.Definition
									}
									return ""
								}).Style(stMuted, s.LineHeight(1.5)).Selectable()
							})
						})
					})

					ui.Show(dictNotFound, func() {
						ui.Text(func() string { return a.dictText("not_found") }).Style(stMuted)
					})
				})
			})
		})

		// 3. 底部章内进度控制栏（含实时细进度条 + 可拖动进度滑块，沉浸模式可收起）
		ui.Show(func() bool { return chromeVisible.Get() || tocOpen.Get() || typoOpen.Get() || dictOpen.Get() }, func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Shrink(0),
				s.Background(func() s.Color { return paletteMemo.Get().BarBackground }),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(func() s.Color { return paletteMemo.Get().BarBorder }),
			).Children(func() {
				// 2px 顶部细进度条
				ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(func() s.Color { return paletteMemo.Get().BarBorder })).Children(func() {
					ui.Box().Style(
						s.Height(s.Fill),
						s.Background(s.Palette.Accent),
						s.Dynamic(func() s.Attr {
							if a.novelPageMode.Get() == "PAGED" {
								pages := pagesMemo.Get()
								if len(pages) <= 1 {
									return s.Width(s.Percent(100))
								}
								cur := clampInt(curBookPage.Get(), 0, len(pages)-1)
								return s.Width(s.Percent(float32(cur+1) * 100 / float32(len(pages))))
							}
							return s.Width(s.Percent(float32(scrollPctSig.Get())))
						}),
					)
				})
				ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						if nc := contentSig.Get(); nc != nil {
							return nc.Title
						}
						return fallbackTitle
					}).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return paletteMemo.Get().Muted }), s.SingleLine(true), s.MaxWidth(240), s.Shrink(1))

					ui.Box().Style(s.Grow(1), s.MinWidth(120)).Children(func() {
						ui.Slider(progressSliderSig, 0, 100).Style(s.Width(s.Fill))
					})

					ui.Text(func() string {
						if a.novelPageMode.Get() == "PAGED" {
							pages := pagesMemo.Get()
							if len(pages) == 0 {
								return ""
							}
							cur := clampInt(curBookPage.Get(), 0, len(pages)-1)
							return fmt.Sprintf("P%d / %d", cur+1, len(pages))
						}
						return fmt.Sprintf("%d%%", scrollPctSig.Get())
					}).Style(s.FontSize(11.5), s.TextColor(func() s.Color { return paletteMemo.Get().Muted }), s.Shrink(0))
				})
			})
		})
	})

	// 排版与 6 套画布主题弹窗（支持换页方式、A-/A+ 字号、行距、字体风格、页边距、双栏书页、段首缩进）
	ui.Dialog(typoOpen, func(panel ui.Element) {
		panel.Style(stModalPanel, s.Width(500), s.MaxWidth(s.Percent(92)), s.MaxHeight(640))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.trBind("reader_typography_title")).Style(stCardTitle)
			renderIconBtn(icons.Close(), 18, a.trBind("common_cancel"), a.trBind("common_cancel"), func() { typoOpen.Set(false) })
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(540)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				// 换页方式（滚屏 / 分页）
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.trBind("reader_page_mode_label")).Style(stSectionTitle)
					ui.Row().Style(s.Gap(8)).Children(func() {
						renderTonalOption(
							a.trBind("reader_page_mode_scroll"),
							func() bool { return a.novelPageMode.Get() == "SCROLL" },
							func() {
								a.novelPageMode.Set("SCROLL")
								a.saveReaderPrefs()
							},
						)
						renderTonalOption(
							a.trBind("reader_page_mode_slide"),
							func() bool { return a.novelPageMode.Get() == "PAGED" },
							func() {
								a.novelPageMode.Set("PAGED")
								pages := pagesMemo.Peek()
								pg := findPageForParagraph(pages, curParaSig.Peek())
								if a.novelTwoCol.Peek() {
									pg = (pg / 2) * 2
								}
								curBookPage.Set(pg)
								a.saveReaderPrefs()
							},
						)
					})
				})

				// 6 套阅读器画布主题
				themes := []struct {
					id       string
					labelKey string
				}{
					{theme.NovelThemeFollowApp, "reader_theme_follow"},
					{theme.NovelThemePaper, "reader_theme_paper"},
					{theme.NovelThemeSepia, "reader_theme_sepia"},
					{theme.NovelThemeSage, "reader_theme_sage"},
					{theme.NovelThemeCharcoal, "reader_theme_charcoal"},
					{theme.NovelThemeAMOLED, "reader_theme_amoled"},
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.trBind("reader_theme_label")).Style(stSectionTitle)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
						for _, tm := range themes {
							tm := tm
							renderTonalOption(
								a.trBind(tm.labelKey),
								func() bool { return a.novelTheme.Get() == tm.id },
								func() {
									a.novelTheme.Set(tm.id)
									a.saveReaderPrefs()
								},
							)
						}
					})
				})

				// 字号 (14–28，带 A- / A+ 快捷步进)
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(a.trBind("reader_font_size_label")).Style(stSectionTitle)
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							renderTonalBtn("A-", nil, func() {
								a.novelFontSize.Set(max(14.0, a.novelFontSize.Peek()-1))
							}, s.Height(28), s.Padding(0, 10))
							ui.Text(func() string { return fmt.Sprintf("%.0f px", a.novelFontSize.Get()) }).Style(stBadge)
							renderTonalBtn("A+", nil, func() {
								a.novelFontSize.Set(min(28.0, a.novelFontSize.Peek()+1))
							}, s.Height(28), s.Padding(0, 10))
						})
					})
					ui.Slider(a.novelFontSize, 14, 28).Style(s.Width(s.Fill))
				})

				// 行距 (140–220%)
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(a.trBind("reader_line_height_label")).Style(stSectionTitle)
						ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.novelLineHeight.Get()*100) }).Style(stBadge)
					})
					ui.Slider(a.novelLineHeight, 1.4, 2.2).Style(s.Width(s.Fill))
				})

				// 字体风格（无衬线 / 书刊衬线）
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.trBind("reader_font_family_label")).Style(stSectionTitle)
					ui.Row().Style(s.Gap(8)).Children(func() {
						renderTonalOption(
							a.trBind("reader_font_sans"),
							func() bool { return a.novelFontFamily.Get() != "SERIF" },
							func() {
								a.novelFontFamily.Set("SANS")
								a.saveReaderPrefs()
							},
						)
						renderTonalOption(
							a.trBind("reader_font_serif"),
							func() bool { return a.novelFontFamily.Get() == "SERIF" },
							func() {
								a.novelFontFamily.Set("SERIF")
								a.saveReaderPrefs()
							},
						)
					})
				})

				// 页边距（窄 / 标准 / 宽）
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.trBind("reader_margin_label")).Style(stSectionTitle)
					ui.Row().Style(s.Gap(8)).Children(func() {
						for _, mg := range []struct {
							id, labelKey string
						}{
							{"NARROW", "reader_margin_narrow"},
							{"NORMAL", "reader_margin_normal"},
							{"WIDE", "reader_margin_wide"},
						} {
							mg := mg
							renderTonalOption(
								a.trBind(mg.labelKey),
								func() bool { return a.novelMargin.Get() == mg.id },
								func() {
									a.novelMargin.Set(mg.id)
									a.saveReaderPrefs()
								},
							)
						}
					})
				})

				// 双栏书页（分页模式生效）& 段首缩进
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(a.trBind("reader_two_col_landscape")).Style(s.FontSize(13.5))
						ui.Text(a.trBind("reader_two_col_landscape_note")).Style(stMuted, s.FontSize(11.5))
					})
					renderM3Switch(
						a.novelTwoCol.Get,
						a.trBind("reader_two_col_landscape"),
						func() {
							next := !a.novelTwoCol.Peek()
							a.novelTwoCol.Set(next)
							if next && a.novelPageMode.Peek() != "PAGED" {
								a.novelPageMode.Set("PAGED")
							}
							a.saveReaderPrefs()
						},
					)
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text(a.trBind("reader_first_line_indent")).Style(s.FontSize(13.5))
					renderM3Switch(
						a.novelIndent.Get,
						a.trBind("reader_first_line_indent"),
						func() {
							a.novelIndent.Set(!a.novelIndent.Peek())
							a.saveReaderPrefs()
						},
					)
				})
			})
		})
	})
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func cleanEnglishLookupWord(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 1 {
		return ""
	}
	word := strings.Trim(fields[0], ".,;:!?\"'()[]{}“”‘’—–-")
	if len(word) < 2 || len(word) > 40 {
		return ""
	}
	for _, r := range word {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '\'') {
			return ""
		}
	}
	return word
}

func isASCIIParagraph(p string) bool {
	if len(p) == 0 {
		return true
	}
	asciiCount := 0
	total := 0
	for _, r := range p {
		total++
		if r < 128 {
			asciiCount++
		}
		if total >= 40 {
			break
		}
	}
	return asciiCount*10 >= total*8
}
