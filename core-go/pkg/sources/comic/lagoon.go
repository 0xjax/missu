package comic

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	lagoonMangaPathRe   = regexp.MustCompile(`/manga/([^/]+)/`)
	lagoonCommaSplitRe  = regexp.MustCompile(`\s*,\s*`)
)

// NOTE: MangaReader 目录、详情与阅读均无公开 JSON 列表接口；阅读图片从 ts_reader.run 的真实 JSON 参数读取，不执行脚本。
type LagoonScansAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewLagoonScansAPI 创建 Lagoon Scans 源实例。
func NewLagoonScansAPI(client *netx.SourceHTTPClient) *LagoonScansAPI {
	return &LagoonScansAPI{
		meta:   mustMeta(contract.ComicSourceLagoon),
		client: client,
	}
}

func (a *LagoonScansAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *LagoonScansAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, _ map[string]string) (*contract.ComicListPage, error) {
	order := "update"
	if feed == contract.ComicFeedPopular {
		order = "popular"
	}
	doc, err := a.fetchDoc(ctx, a.listURL(page, "order", order))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *LagoonScansAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	doc, err := a.fetchDoc(ctx, a.listURL(page, "s", query))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *LagoonScansAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := a.meta.BaseURL + "/manga/" + id + "/"
	doc, err := a.fetchDoc(ctx, detailURL)
	if err != nil {
		return nil, err
	}
	seenChap := make(map[string]struct{})
	var chapters []contract.ComicChapter
	doc.Find("#chapterlist li[data-num] .eph-num a[href]").Each(func(_ int, link *goquery.Selection) {
		abs := htmlx.AbsURLFromDoc(doc, link, "href")
		if abs == "" {
			return
		}
		u, pErr := url.Parse(abs)
		if pErr != nil || u.Path == "" {
			return
		}
		path := u.EscapedPath()
		if _, dup := seenChap[path]; dup {
			return
		}
		seenChap[path] = struct{}{}
		chapters = append(chapters, contract.ComicChapter{
			ID:    path,
			Title: htmlx.CleanText(link.Find(".chapternum").First()),
		})
	})
	reverseSlice(chapters)

	var cover *contract.ComicImage
	if u := lagoonImageURL(doc, doc.Find(".seriestucontl .thumb img").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: detailURL}
	}
	var authors []string
	if rawAuthor := lagoonMetadata(doc, "Author"); rawAuthor != "" {
		authors = distinctNonEmpty(lagoonCommaSplitRe.Split(rawAuthor, -1))
	}
	var tags []string
	doc.Find(".seriestugenre a").Each(func(_ int, s *goquery.Selection) {
		tags = append(tags, htmlx.CleanText(s))
	})

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(doc.Find("h1.entry-title").First()),
		Cover:       cover,
		Authors:     authors,
		Description: htmlx.CleanText(doc.Find(".entry-content-single[itemprop=description]").First()),
		Status:      lagoonMetadata(doc, "Status"),
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *LagoonScansAPI) GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := chapterID
	if !strings.HasPrefix(chapterID, "https://") {
		chapterURL = a.meta.BaseURL + chapterID
	}
	body, err := a.client.Get(ctx, chapterURL, netx.WithReferer(a.meta.BaseURL+"/manga/"+mangaID+"/"))
	if err != nil {
		return nil, err
	}
	if cfg := lagoonParseReaderConfig(body); cfg != nil {
		sources := jsonArr(cfg["sources"])
		defaultSrc := jsonTextOrEmpty(cfg["defaultSource"])
		var selected map[string]any
		for _, raw := range sources {
			obj := jsonObj(raw)
			if obj != nil && jsonTextOrEmpty(obj["source"]) == defaultSrc {
				selected = obj
				break
			}
		}
		if selected == nil && len(sources) > 0 {
			selected = jsonObj(sources[0])
		}
		if selected != nil {
			var configured []contract.ComicImage
			for _, rawImg := range jsonArr(selected["images"]) {
				if u, ok := jsonText(rawImg); ok && strings.HasPrefix(u, "https://") {
					configured = append(configured, contract.ComicImage{URL: u, Referer: chapterURL})
				}
			}
			if len(configured) > 0 {
				return configured, nil
			}
		}
	}

	doc, err := htmlx.ParseHTML(body, chapterURL)
	if err != nil {
		return nil, err
	}
	pages := make([]contract.ComicImage, 0)
	doc.Find("#readerarea img").Each(func(_ int, img *goquery.Selection) {
		if u := lagoonImageURL(doc, img); u != "" {
			pages = append(pages, contract.ComicImage{URL: u, Referer: chapterURL})
		}
	})
	return pages, nil
}

func (a *LagoonScansAPI) parseList(doc *goquery.Document, page int) *contract.ComicListPage {
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find(".listupd .bs").Each(func(_ int, card *goquery.Selection) {
		link := card.Find(".bsx > a[href*='/manga/']").First()
		if link.Length() == 0 {
			return
		}
		m := lagoonMangaPathRe.FindStringSubmatch(htmlx.AbsURLFromDoc(doc, link, "href"))
		if len(m) < 2 {
			return
		}
		id := m[1]
		title := htmlx.CleanText(card.Find(".tt").First())
		if title == "" {
			title = htmlx.UnescapeAttr(link, "title")
		}
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if u := lagoonImageURL(doc, card.Find("img").First()); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: htmlx.CleanText(card.Find(".epxs").First()),
		})
	})
	var nextPage *int
	if doc.Find(".pagination a.next.page-numbers, .pagination a[rel=next]").Length() > 0 {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}
}

func lagoonMetadata(doc *goquery.Document, heading string) string {
	var result string
	doc.Find(".infotable tr").EachWithBreak(func(_ int, row *goquery.Selection) bool {
		if strings.EqualFold(htmlx.CleanText(row.Find("td:first-child").First()), heading) {
			result = htmlx.CleanText(row.Find("td:last-child").First())
			return false
		}
		return true
	})
	return result
}

func (a *LagoonScansAPI) listURL(page int, key, val string) string {
	params := [][2]string{{key, val}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	return a.meta.BaseURL + "/manga/?" + buildOrderedQuery(params)
}

func lagoonParseReaderConfig(body string) map[string]any {
	marker := strings.Index(body, "ts_reader.run(")
	if marker < 0 {
		return nil
	}
	braceRel := strings.IndexByte(body[marker:], '{')
	if braceRel < 0 {
		return nil
	}
	obj, _ := parseBalancedJSONObject(body, marker+braceRel)
	return obj
}

func (a *LagoonScansAPI) fetchDoc(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, err := a.client.Get(ctx, rawURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, rawURL)
}

func lagoonImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-src", "src"} {
		if u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr)); strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}
