package comic

import (
	"context"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	toonzComicPathRe    = regexp.MustCompile(`^/manhwa/([^/]+)$`)
	toonzChapterPathRe  = regexp.MustCompile(`^/manhwa/([^/]+)/chapter/([^/]+)$`)
	toonzReaderImagesRe = regexp.MustCompile(`\\"filename\\":\\"([^\\"]+)\\"`)
	toonzCatalogSlugs   = map[string]bool{
		"browse": true, "top-rated": true, "most-popular": true, "trending": true, "most-favorited": true,
	}
	toonzContainerTags = map[string]bool{
		"body": true, "main": true, "section": true, "nav": true,
	}
)

// NOTE: 公开列表、详情与阅读由 Next.js 直出 HTML；完整章节使用页面组件实际调用的 comics JSON 接口。
type ToonzAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewToonzAPI 创建 Toonz 源实例。
func NewToonzAPI(client *netx.SourceHTTPClient) *ToonzAPI {
	return &ToonzAPI{
		meta:   mustMeta(contract.ComicSourceToonz),
		client: client,
	}
}

func (a *ToonzAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *ToonzAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, _ map[string]string) (*contract.ComicListPage, error) {
	sortParam := "latest"
	if feed == contract.ComicFeedPopular {
		sortParam = "popular"
	}
	params := [][2]string{{"sort", sortParam}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/manhwa/browse?"+buildOrderedQuery(params))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *ToonzAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	params := [][2]string{{"q", query}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/search?"+buildOrderedQuery(params))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *ToonzAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := a.absolute("/manhwa/" + id)
	doc, err := a.fetchDoc(ctx, detailURL)
	if err != nil {
		return nil, err
	}
	title := htmlx.CleanText(doc.Find("h1").First())
	numericID := strings.TrimSpace(htmlx.UnescapeAttr(doc.Find("[data-report-context][data-comic-id]").First(), "data-comic-id"))

	var chapters []contract.ComicChapter
	if numericID != "" {
		body, chErr := a.client.Get(
			ctx,
			a.absolute("/api/comics/"+numericID+"/chapters"),
			netx.WithReferer(detailURL),
			netx.WithAccept("application/json"),
		)
		if chErr != nil {
			return nil, chErr
		}
		type chEntry struct {
			number  string
			idNum   int
			chapter contract.ComicChapter
		}
		var entries []chEntry
		for _, raw := range jsonArr(parseJSONObj(body)["chapters"]) {
			ch := jsonObj(raw)
			if ch == nil {
				continue
			}
			slug, ok := jsonText(ch["slug"])
			if !ok || slug == "" {
				continue
			}
			slug = strings.TrimPrefix(slug, "chapter-")
			num := toonzChapterNumber(jsonTextOrEmpty(ch["chapterNumber"]))
			name := strings.TrimSpace(jsonTextOrEmpty(ch["title"]))
			cid, _ := jsonInt(ch["id"])
			entries = append(entries, chEntry{
				number: num,
				idNum:  cid,
				chapter: contract.ComicChapter{
					ID:    "/manhwa/" + id + "/chapter/" + slug,
					Title: joinNonEmpty(" · ", "Ch. "+num, name),
				},
			})
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if cmp := parseDecimalRatOrZero(entries[i].number).Cmp(parseDecimalRatOrZero(entries[j].number)); cmp != 0 {
				return cmp < 0
			}
			return entries[i].idNum < entries[j].idNum
		})
		chapters = make([]contract.ComicChapter, 0, len(entries))
		for _, e := range entries {
			chapters = append(chapters, e.chapter)
		}
	}
	if len(chapters) == 0 {
		chapters = toonzParseChapters(doc, id)
	}

	var cover *contract.ComicImage
	doc.Find("img[data-cover]").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		alt := htmlx.UnescapeAttr(img, "alt")
		if alt == "" || alt == title {
			if u := toonzImageURL(doc, img); u != "" {
				cover = &contract.ComicImage{URL: u, Referer: detailURL}
				return false
			}
		}
		return true
	})

	var authors []string
	doc.Find(`a[href^="/author/"]`).Each(func(_ int, s *goquery.Selection) {
		authors = append(authors, htmlx.CleanText(s))
	})
	status := ""
	doc.Find("dt, th").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if strings.EqualFold(htmlx.CleanText(s), "Status") {
			status = htmlx.CleanText(s.Next())
			return false
		}
		return true
	})
	var tags []string
	doc.Find(`a[href^="/genre/"]`).Each(func(_ int, s *goquery.Selection) {
		tags = append(tags, htmlx.CleanText(s))
	})

	return &contract.ComicDetail{
		ID:          id,
		Title:       title,
		Cover:       cover,
		Authors:     distinctNonEmpty(authors),
		Description: htmlx.UnescapeAttr(doc.Find("meta[name=description]").First(), "content"),
		Status:      status,
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *ToonzAPI) GetChapterPages(ctx context.Context, _, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := a.absolute(chapterID)
	body, err := a.client.Get(ctx, chapterURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	pages := make([]contract.ComicImage, 0)
	addImage := func(u string) {
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		pages = append(pages, contract.ComicImage{URL: u, Referer: chapterURL})
	}

	for _, m := range toonzReaderImagesRe.FindAllStringSubmatch(body, -1) {
		addImage(a.absolute("/uploads/" + m[1]))
	}
	doc, err := htmlx.ParseHTML(body, chapterURL)
	if err != nil {
		return pages, nil
	}
	doc.Find("img").Each(func(_ int, img *goquery.Selection) {
		if _, hasCover := img.Attr("data-cover"); hasCover {
			return
		}
		u := toonzImageURL(doc, img)
		if u == "" {
			return
		}
		if strings.Contains(u, "/covers/") || strings.Contains(u, "/branding/") {
			return
		}
		_, hasPage := img.Attr("data-page")
		_, hasReaderPage := img.Attr("data-reader-page")
		if !strings.Contains(u, "/uploads/") && !hasPage && !hasReaderPage {
			return
		}
		addImage(u)
	})
	return pages, nil
}

func (a *ToonzAPI) parseList(doc *goquery.Document, page int) *contract.ComicListPage {
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find(`a[href^="/manhwa/"], a[href^="https://toonz.to/manhwa/"]`).Each(func(_ int, link *goquery.Selection) {
		abs := htmlx.AbsURLFromDoc(doc, link, "href")
		u, err := url.Parse(abs)
		if err != nil {
			return
		}
		m := toonzComicPathRe.FindStringSubmatch(u.EscapedPath())
		if len(m) < 2 {
			return
		}
		id := m[1]
		if toonzCatalogSlugs[id] {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		parent := link.Parent()
		var cardParent *goquery.Selection
		if parent != nil && parent.Length() > 0 && !toonzContainerTags[goquery.NodeName(parent)] {
			cardParent = parent
		}
		img := link.Find("img[data-cover]").First()
		if img.Length() == 0 && cardParent != nil {
			img = cardParent.Find("img[data-cover]").First()
		}
		heading := link.Find("h3").First()
		if img.Length() == 0 && heading.Length() == 0 {
			return
		}
		title := htmlx.CleanText(heading)
		if title == "" {
			title = htmlx.UnescapeAttr(img, "alt")
		}
		if title == "" {
			title = htmlx.CleanText(link)
		}
		if title == "" {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if cu := toonzImageURL(doc, img); cu != "" {
			cover = &contract.ComicImage{URL: cu, Referer: a.meta.BaseURL}
		}
		subtitle := ""
		link.Find("div").EachWithBreak(func(_ int, d *goquery.Selection) bool {
			t := htmlx.CleanText(d)
			if strings.HasPrefix(t, "Ch.") {
				subtitle = t
				return false
			}
			return true
		})
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: subtitle,
		})
	})

	hasNext := false
	doc.Find("a[href]").EachWithBreak(func(_ int, link *goquery.Selection) bool {
		abs := htmlx.AbsURLFromDoc(doc, link, "href")
		u, err := url.Parse(abs)
		if err != nil {
			return true
		}
		p, err := strconv.Atoi(u.Query().Get("page"))
		if err != nil || p != page+1 {
			return true
		}
		rel, _ := link.Attr("rel")
		if strings.Contains(rel, "next") || strings.Contains(strings.ToLower(htmlx.CleanText(link)), "next") {
			hasNext = true
			return false
		}
		return true
	})
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}
}

func toonzParseChapters(doc *goquery.Document, id string) []contract.ComicChapter {
	type chItem struct {
		num     string
		path    string
		chapter contract.ComicChapter
	}
	seen := make(map[string]struct{})
	var list []chItem
	doc.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		abs := htmlx.AbsURLFromDoc(doc, link, "href")
		u, err := url.Parse(abs)
		if err != nil {
			return
		}
		path := u.EscapedPath()
		m := toonzChapterPathRe.FindStringSubmatch(path)
		if len(m) < 3 || m[1] != id {
			return
		}
		if _, dup := seen[path]; dup {
			return
		}
		seen[path] = struct{}{}
		num := m[2]
		title := htmlx.CleanText(link)
		if title == "" {
			title = "Ch. " + num
		}
		list = append(list, chItem{num: num, path: path, chapter: contract.ComicChapter{ID: path, Title: title}})
	})
	chapters := make([]contract.ComicChapter, len(list))
	for i, item := range list {
		chapters[i] = item.chapter
	}
	if len(list) >= 2 {
		_, firstRat, ok1 := normalizeDecimal(list[0].num)
		_, lastRat, ok2 := normalizeDecimal(list[len(list)-1].num)
		if ok1 && ok2 && firstRat.Cmp(lastRat) > 0 {
			reverseSlice(chapters)
		}
	}
	return chapters
}

func toonzChapterNumber(value string) string {
	if norm, _, ok := normalizeDecimal(value); ok {
		return norm
	}
	return ""
}

func (a *ToonzAPI) fetchDoc(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, err := a.client.Get(ctx, rawURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, rawURL)
}

func (a *ToonzAPI) absolute(path string) string {
	if strings.HasPrefix(path, "https://") {
		return path
	}
	return a.meta.BaseURL + path
}

func toonzImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-src", "src"} {
		if u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr)); strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}
