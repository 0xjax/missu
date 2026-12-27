package comic

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const (
	manhwaDenFilterGenre     = "genre"
	manhwaDenChapterEndpoint = "ajax/chapters/"
	manhwaDenAjaxURL         = "https://www.manhwaden.com/wp-admin/admin-ajax.php"
)

var (
	manhwaDenGenres = []contract.ComicFilterOption{
		{ID: "", Title: "All"},
		{ID: "manhwa", Title: "Manhwa"},
		{ID: "action", Title: "Action"},
		{ID: "fantasy", Title: "Fantasy"},
		{ID: "romance", Title: "Romance"},
		{ID: "drama", Title: "Drama"},
		{ID: "supernatural", Title: "Supernatural"},
		{ID: "mature", Title: "Mature"},
		{ID: "adult", Title: "Adult"},
	}
	manhwaDenMangaPathRe = regexp.MustCompile(`/manga/([^/]+)/`)
)

// NOTE: 搜索 JSON 没有封面字段，需从作品详情 HTML 补取；列表和阅读也解析直出 HTML，章节走 ajax/chapters。
type ManhwaDenAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewManhwaDenAPI 创建 ManhwaDen 源实例。
func NewManhwaDenAPI(client *netx.SourceHTTPClient) *ManhwaDenAPI {
	return &ManhwaDenAPI{
		meta:   mustMeta(contract.ComicSourceManhwaDen),
		client: client,
	}
}

func (a *ManhwaDenAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *ManhwaDenAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	rawGenre := filters[manhwaDenFilterGenre]
	if rawGenre == "" {
		rawGenre = filters["category"]
	}
	genre := ""
	if rawGenre != "" && hasFilterOption(manhwaDenGenres, rawGenre) {
		genre = rawGenre
	}
	order := "latest"
	if feed == contract.ComicFeedPopular {
		order = "views"
	}
	var reqURL string
	if genre == "" {
		reqURL = a.listURL(page, "m_orderby", order)
	} else {
		base := fmt.Sprintf("%s/manga-genre/%s/", a.meta.BaseURL, genre)
		if page > 1 {
			base = fmt.Sprintf("%s/manga-genre/%s/page/%d/", a.meta.BaseURL, genre, page)
		}
		reqURL = base + "?" + buildOrderedQuery([][2]string{{"m_orderby", order}})
	}
	doc, err := a.fetchDoc(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	listPage := a.parseList(doc, page)
	listPage.FilterGroups = []contract.ComicFilterGroup{{
		ID:       manhwaDenFilterGenre,
		Title:    "Genre",
		Selected: genre,
		Options:  manhwaDenGenres,
		Primary:  true,
	}}
	return listPage, nil
}

func (a *ManhwaDenAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	if page > 1 {
		return &contract.ComicListPage{Items: []contract.ComicSummary{}}, nil
	}
	body, err := a.client.PostForm(
		ctx,
		manhwaDenAjaxURL,
		map[string]string{
			"action": "wp-manga-search-manga",
			"title":  query,
		},
		netx.WithReferer(a.meta.BaseURL),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil, err
	}
	rawData := jsonArr(parseJSONObj(body)["data"])
	items := make([]contract.ComicSummary, 0, len(rawData))
	for _, raw := range rawData {
		res := jsonObj(raw)
		if res == nil {
			continue
		}
		path, ok := jsonText(res["url"])
		if !ok {
			continue
		}
		m := manhwaDenMangaPathRe.FindStringSubmatch(path)
		if len(m) < 2 {
			continue
		}
		items = append(items, contract.ComicSummary{
			ID:    m[1],
			Title: jsonTextOrEmpty(res["title"]),
		})
	}

	if len(items) == 0 {
		return &contract.ComicListPage{Items: items}, nil
	}

	errs := make([]error, len(items))
	var wg sync.WaitGroup
	wg.Add(len(items))
	for i := range items {
		idx := i
		go func() {
			defer wg.Done()
			detailURL := a.absolute("/manga/" + items[idx].ID + "/")
			doc, dErr := a.fetchDoc(ctx, detailURL)
			if dErr != nil {
				errs[idx] = dErr
				return
			}
			if u := manhwaDenImageURL(doc, doc.Find(".summary_image img").First()); u != "" {
				items[idx].Cover = &contract.ComicImage{URL: u, Referer: detailURL}
			}
		}()
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return nil, e
		}
	}
	return &contract.ComicListPage{Items: items}, nil
}

func (a *ManhwaDenAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := a.absolute("/manga/" + id + "/")
	doc, err := a.fetchDoc(ctx, detailURL)
	if err != nil {
		return nil, err
	}
	chapBody, err := a.client.PostForm(ctx, detailURL+manhwaDenChapterEndpoint, map[string]string{}, netx.WithReferer(detailURL))
	if err != nil {
		return nil, err
	}
	chapDoc, err := htmlx.ParseHTML(chapBody, detailURL)
	if err != nil {
		return nil, err
	}
	var chapters []contract.ComicChapter
	chapDoc.Find("li.wp-manga-chapter a[href]").Each(func(_ int, link *goquery.Selection) {
		abs := htmlx.AbsURLFromDoc(chapDoc, link, "href")
		u, pErr := url.Parse(abs)
		if pErr != nil || u.Path == "" {
			return
		}
		chapters = append(chapters, contract.ComicChapter{
			ID:    u.EscapedPath(),
			Title: htmlx.CleanText(link),
		})
	})
	reverseSlice(chapters)

	var cover *contract.ComicImage
	if u := manhwaDenImageURL(doc, doc.Find(".summary_image img").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: detailURL}
	}
	var tags []string
	doc.Find(".genres-content a, .tags-content a").Each(func(_ int, s *goquery.Selection) {
		tags = append(tags, htmlx.CleanText(s))
	})

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(doc.Find(".profile-manga .post-title h1").First()),
		Cover:       cover,
		Authors:     manhwaDenMetadata(doc, "Author"),
		Description: htmlx.CleanText(doc.Find(".description-summary .summary__content").First()),
		Status:      htmlx.CleanText(doc.Find(".post-status .post-content_item:last-child .summary-content").First()),
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *ManhwaDenAPI) GetChapterPages(ctx context.Context, _, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := a.absolute(chapterID)
	doc, err := a.fetchDoc(ctx, chapterURL)
	if err != nil {
		return nil, err
	}
	pages := make([]contract.ComicImage, 0)
	doc.Find(".reading-content img").Each(func(_ int, img *goquery.Selection) {
		if u := manhwaDenImageURL(doc, img); u != "" {
			pages = append(pages, contract.ComicImage{URL: u, Referer: chapterURL})
		}
	})
	return pages, nil
}

func (a *ManhwaDenAPI) parseList(doc *goquery.Document, page int) *contract.ComicListPage {
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find(".page-content-listing .page-item-detail, .search-wrap .c-blog_item").Each(func(_ int, card *goquery.Selection) {
		link := card.Find(".post-title a[href*='/manga/'], .item-thumb a[href*='/manga/'], .c-blog__thumbnail a[href*='/manga/']").First()
		if link.Length() == 0 {
			return
		}
		href, _ := link.Attr("href")
		m := manhwaDenMangaPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		img := card.Find("img").First()
		title := htmlx.CleanText(card.Find(".post-title").First())
		if title == "" {
			title = htmlx.UnescapeAttr(img, "alt")
		}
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
		if u := manhwaDenImageURL(doc, img); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: htmlx.CleanText(card.Find(".list-chapter .chapter a").First()),
		})
	})
	var nextPage *int
	if doc.Find(".wp-pagenavi a[rel=next], .navigation a[rel=next]").Length() > 0 {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}
}

func manhwaDenMetadata(doc *goquery.Document, heading string) []string {
	var authors []string
	doc.Find(".post-content_item").EachWithBreak(func(_ int, item *goquery.Selection) bool {
		h := htmlx.CleanText(item.Find(".summary-heading").First())
		if strings.Contains(strings.ToLower(h), strings.ToLower(heading)) {
			item.Find(".summary-content a").Each(func(_ int, a *goquery.Selection) {
				authors = append(authors, htmlx.CleanText(a))
			})
			return false
		}
		return true
	})
	return authors
}

func (a *ManhwaDenAPI) listURL(page int, key, val string) string {
	base := a.meta.BaseURL
	if page > 1 {
		base = fmt.Sprintf("%s/page/%d/", a.meta.BaseURL, page)
	}
	return base + "?" + buildOrderedQuery([][2]string{{key, val}})
}

func (a *ManhwaDenAPI) fetchDoc(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, err := a.client.Get(ctx, rawURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, rawURL)
}

func (a *ManhwaDenAPI) absolute(path string) string {
	if strings.HasPrefix(path, "https://") {
		return path
	}
	return a.meta.BaseURL + path
}

func manhwaDenImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-src", "src"} {
		u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr))
		if strings.HasPrefix(u, "https://") && !strings.HasSuffix(u, "/dflazy.jpg") {
			return u
		}
	}
	return ""
}
