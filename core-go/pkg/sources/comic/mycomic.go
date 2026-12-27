package comic

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var myComicChapterRe = regexp.MustCompile(`(?s)chapters:\s*(\[\s*\{.*?\}\s*])`)

// NOTE: 列表与详情由服务端直出 HTML；章节在 x-data 的 JSON 数组里，阅读页直出图片。
type MyComicAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewMyComicAPI 创建 MyComic 源实例。
func NewMyComicAPI(client *netx.SourceHTTPClient) *MyComicAPI {
	return &MyComicAPI{
		meta:   mustMeta(contract.ComicSourceMyComic),
		client: client,
	}
}

func (a *MyComicAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *MyComicAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, _ map[string]string) (*contract.ComicListPage, error) {
	sortParam := "-update"
	if feed == contract.ComicFeedPopular {
		sortParam = "-views"
	}
	params := [][2]string{{"sort", sortParam}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/comics?"+buildOrderedQuery(params))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *MyComicAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	params := [][2]string{{"q", query}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/comics?"+buildOrderedQuery(params))
	if err != nil {
		return nil, err
	}
	return a.parseList(doc, page), nil
}

func (a *MyComicAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	doc, err := a.fetchDoc(ctx, "/comics/"+id)
	if err != nil {
		return nil, err
	}
	detail := doc.Find("div[data-flux-card]").First()
	var chapters []contract.ComicChapter
	doc.Find("div[data-flux-card] + div div[x-data]").Each(func(_ int, s *goquery.Selection) {
		chapters = append(chapters, parseMyComicChapters(s)...)
	})
	reverseSlice(chapters)

	var authors []string
	var tags []string
	metaGroups := detail.Find("div[data-flux-badge] + div").First().Children()
	metaGroups.Each(func(idx int, group *goquery.Selection) {
		group.Find("a").Each(func(_ int, link *goquery.Selection) {
			txt := htmlx.CleanText(link)
			if idx == 0 {
				authors = append(authors, txt)
			} else {
				tags = append(tags, txt)
			}
		})
	})

	var cover *contract.ComicImage
	if u := myComicImageURL(doc, detail.Find("img.object-cover").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
	}
	description := htmlx.CleanText(detail.Find("div[data-flux-badge] + div + div div[x-show=show]").First())
	if description == "" {
		description = htmlx.UnescapeAttr(doc.Find("meta[name=description]").First(), "content")
	}

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(detail.Find("div[data-flux-heading]").First()),
		Cover:       cover,
		Authors:     distinctNonEmpty(authors),
		Description: description,
		Status:      htmlx.CleanText(detail.Find("div[data-flux-badge]").First()),
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *MyComicAPI) GetChapterPages(ctx context.Context, _, chapterID string) ([]contract.ComicImage, error) {
	doc, err := a.fetchDoc(ctx, "/chapters/"+chapterID)
	if err != nil {
		return nil, err
	}
	pages := make([]contract.ComicImage, 0)
	doc.Find("img[x-ref]").Each(func(_ int, img *goquery.Selection) {
		if u := myComicImageURL(doc, img); u != "" {
			pages = append(pages, contract.ComicImage{URL: u, Referer: a.meta.BaseURL})
		}
	})
	return pages, nil
}

func (a *MyComicAPI) parseList(doc *goquery.Document, page int) *contract.ComicListPage {
	items := make([]contract.ComicSummary, 0)
	doc.Find("div.grid > div.group").Each(func(_ int, el *goquery.Selection) {
		link := el.Find("a").First()
		if link.Length() == 0 {
			return
		}
		href, _ := link.Attr("href")
		_, after, found := strings.Cut(href, "/comics/")
		if !found {
			return
		}
		id, _, _ := strings.Cut(after, "/")
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		img := el.Find("img").First()
		title := htmlx.UnescapeAttr(img, "alt")
		if title == "" {
			title = htmlx.CleanText(link)
		}
		var cover *contract.ComicImage
		if u := myComicImageURL(doc, img); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:    id,
			Title: title,
			Cover: cover,
		})
	})
	var nextPage *int
	if doc.Find("nav[role=navigation] a[rel=next]").Length() > 0 {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}
}

func parseMyComicChapters(sel *goquery.Selection) []contract.ComicChapter {
	data, ok := sel.Attr("x-data")
	if !ok || data == "" {
		return nil
	}
	var out []contract.ComicChapter
	for _, m := range myComicChapterRe.FindAllStringSubmatch(data, -1) {
		parsed, err := parseJSON(m[1])
		if err != nil {
			continue
		}
		for _, raw := range jsonArr(parsed) {
			ch := jsonObj(raw)
			if ch == nil {
				continue
			}
			id, ok := jsonText(ch["id"])
			if !ok || id == "" {
				continue
			}
			out = append(out, contract.ComicChapter{
				ID:    id,
				Title: jsonTextOrEmpty(ch["title"]),
			})
		}
	}
	return out
}

func (a *MyComicAPI) fetchDoc(ctx context.Context, path string) (*goquery.Document, error) {
	reqURL := path
	if !strings.HasPrefix(path, "https://") {
		reqURL = a.meta.BaseURL + path
	}
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, reqURL)
}

func myComicImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	if _, hasDataSrc := sel.Attr("data-src"); hasDataSrc {
		return strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, "data-src"))
	}
	return strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, "src"))
}
