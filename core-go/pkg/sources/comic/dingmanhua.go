package comic

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const (
	dingFilterCategory = "category"
	dingFilterTag      = "tag"
)

var (
	dingCategories = []contract.ComicFilterOption{
		{ID: "0", Title: "全部"},
		{ID: "1", Title: "日本漫画"},
		{ID: "3", Title: "大陆漫画"},
		{ID: "4", Title: "韩国漫画"},
		{ID: "14", Title: "港台漫画"},
	}
	dingTags = []contract.ComicFilterOption{
		{ID: "0", Title: "全部"},
		{ID: "1", Title: "悬疑"},
		{ID: "2", Title: "欢乐"},
		{ID: "3", Title: "搞笑"},
		{ID: "4", Title: "玄幻"},
		{ID: "5", Title: "冒险"},
	}
	dingComicPathRe = regexp.MustCompile(`/comic/(\d+)\.html`)
	dingPageCountRe = regexp.MustCompile(`var\s+num\s*=\s*eval\(\s*"(\d+)"\s*\)`)
	dingPageBaseRe  = regexp.MustCompile(`var\s+pasd\s*=\s*"([^"]+)"`)
)

// NOTE: 目录与详情元数据直出 HTML；加载更多按钮的脚本使用 JSON POST 一次返回全量章节，阅读页只消费 num/pasd 配置。
type DingManhuaAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewDingManhuaAPI 创建顶漫画源实例。
func NewDingManhuaAPI(client *netx.SourceHTTPClient) *DingManhuaAPI {
	return &DingManhuaAPI{
		meta:   mustMeta(contract.ComicSourceDingManhua),
		client: client,
	}
}

func (a *DingManhuaAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *DingManhuaAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	selectedCat := "0"
	if v := filters[dingFilterCategory]; v != "" && hasFilterOption(dingCategories, v) {
		selectedCat = v
	}
	selectedTag := "0"
	if v := filters[dingFilterTag]; v != "" && hasFilterOption(dingTags, v) {
		selectedTag = v
	}
	filterGroups := []contract.ComicFilterGroup{
		{
			ID:       dingFilterCategory,
			Title:    "地区",
			Selected: selectedCat,
			Options:  dingCategories,
			Primary:  true,
		},
		{
			ID:       dingFilterTag,
			Title:    "题材",
			Selected: selectedTag,
			Options:  dingTags,
			Primary:  false,
		},
	}

	if selectedCat != "0" || selectedTag != "0" {
		params := [][2]string{
			{"category", selectedCat},
			{"tag", selectedTag},
		}
		if page > 1 {
			params = append(params, [2]string{"page", strconv.Itoa(page)})
		}
		doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/sort?"+buildOrderedQuery(params))
		if err != nil {
			return nil, err
		}
		items := a.parseMangaCards(doc, true)
		return &contract.ComicListPage{
			Items:        items,
			NextPage:     dingNextPage(doc, page),
			FilterGroups: filterGroups,
		}, nil
	}

	if feed == contract.ComicFeedPopular {
		if page > 1 {
			return &contract.ComicListPage{Items: []contract.ComicSummary{}, FilterGroups: filterGroups}, nil
		}
		doc, err := a.fetchDoc(ctx, a.meta.BaseURL)
		if err != nil {
			return nil, err
		}
		var popularSection *goquery.Selection
		doc.Find("section.section").EachWithBreak(func(_ int, sec *goquery.Selection) bool {
			if htmlx.CleanText(sec.Find(".section-head h2").First()) == "本周热门" {
				popularSection = sec
				return false
			}
			return true
		})
		items := make([]contract.ComicSummary, 0)
		if popularSection != nil {
			items = a.parseCardsFromSelection(doc, popularSection.Find(".manga-grid .manga-card"), false)
		}
		return &contract.ComicListPage{
			Items:        items,
			FilterGroups: filterGroups,
		}, nil
	}

	reqURL := a.meta.BaseURL + "/new"
	if page > 1 {
		reqURL += "?" + buildOrderedQuery([][2]string{{"page", strconv.Itoa(page)}})
	}
	doc, err := a.fetchDoc(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find(".update-columns a.update-item").Each(func(_ int, card *goquery.Selection) {
		href, _ := card.Attr("href")
		m := dingComicPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		if _, dup := seen[id]; dup {
			return
		}
		title := htmlx.CleanText(card.Find(".update-copy strong").First())
		if title == "" {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if u := dingImageURL(doc, card.Find("img").First()); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: htmlx.CleanText(card.Find(".update-copy span").First()),
		})
	})
	return &contract.ComicListPage{
		Items:        items,
		NextPage:     dingNextPage(doc, page),
		FilterGroups: filterGroups,
	}, nil
}

func (a *DingManhuaAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	params := [][2]string{{"query", query}}
	if page > 1 {
		params = append(params, [2]string{"page", strconv.Itoa(page)})
	}
	doc, err := a.fetchDoc(ctx, a.meta.BaseURL+"/search?"+buildOrderedQuery(params))
	if err != nil {
		return nil, err
	}
	return &contract.ComicListPage{
		Items:    a.parseMangaCards(doc, true),
		NextPage: dingNextPage(doc, page),
	}, nil
}

func (a *DingManhuaAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := a.meta.BaseURL + "/comic/" + id + ".html"
	doc, err := a.fetchDoc(ctx, detailURL)
	if err != nil {
		return nil, err
	}

	seenInit := make(map[string]struct{})
	var initialChapters []contract.ComicChapter
	doc.Find("#chaptersGrid > a[href*='/chapter/']").Each(func(_ int, link *goquery.Selection) {
		path := strings.TrimSpace(htmlx.UnescapeAttr(link, "href"))
		if path == "" {
			return
		}
		if _, dup := seenInit[path]; dup {
			return
		}
		seenInit[path] = struct{}{}
		initialChapters = append(initialChapters, contract.ComicChapter{
			ID:    path,
			Title: htmlx.CleanText(link.Find(".chapter-title").First()),
		})
	})
	reverseSlice(initialChapters)

	chapters := initialChapters
	if doc.Find("#loadMoreBtn").Length() > 0 {
		body, postErr := a.client.PostJSON(ctx, a.meta.BaseURL+"/comic/"+id, "{}", netx.WithReferer(detailURL))
		if postErr != nil {
			return nil, postErr
		}
		root := parseJSONObj(body)
		seenFull := make(map[string]struct{})
		var complete []contract.ComicChapter
		for _, raw := range jsonListAt(root, "data", "chapters") {
			ch := jsonObj(raw)
			if ch == nil {
				continue
			}
			chID, ok := jsonText(ch["id"])
			if !ok || chID == "" {
				continue
			}
			chPath := "/chapter/" + id + "-" + chID + ".html"
			if _, dup := seenFull[chPath]; dup {
				continue
			}
			seenFull[chPath] = struct{}{}
			complete = append(complete, contract.ComicChapter{
				ID:    chPath,
				Title: strings.TrimSpace(jsonTextOrEmpty(ch["chapterName"])),
			})
		}
		reverseSlice(complete)
		if len(complete) > 0 {
			chapters = complete
		}
	}

	var cover *contract.ComicImage
	if u := dingImageURL(doc, doc.Find("#mangaCover").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: detailURL}
	}
	var authors []string
	if author := htmlx.CleanText(doc.Find("#mangaAuthor").First()); author != "" {
		authors = []string{author}
	}
	var tags []string
	doc.Find("#mangaTags .tag").Each(func(_ int, s *goquery.Selection) {
		tags = append(tags, htmlx.CleanText(s))
	})

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(doc.Find("#mangaTitle").First()),
		Cover:       cover,
		Authors:     authors,
		Description: htmlx.CleanText(doc.Find("#mangaDescription").First()),
		Status:      htmlx.CleanText(doc.Find(".meta-status .meta-label + span").First()),
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *DingManhuaAPI) GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := chapterID
	if !strings.HasPrefix(chapterID, "https://") {
		chapterURL = a.meta.BaseURL + chapterID
	}
	body, err := a.client.Get(ctx, chapterURL, netx.WithReferer(a.meta.BaseURL+"/comic/"+mangaID+".html"))
	if err != nil {
		return nil, err
	}
	countMatch := dingPageCountRe.FindStringSubmatch(body)
	baseMatch := dingPageBaseRe.FindStringSubmatch(body)
	if len(countMatch) < 2 || len(baseMatch) < 2 {
		return []contract.ComicImage{}, nil
	}
	count, err := strconv.Atoi(countMatch[1])
	if err != nil || count <= 0 {
		return []contract.ComicImage{}, nil
	}
	base := baseMatch[1]
	pages := make([]contract.ComicImage, 0, count)
	for i := 1; i <= count; i++ {
		pages = append(pages, contract.ComicImage{
			URL:     fmt.Sprintf("%s%d.webp", base, i),
			Referer: chapterURL,
		})
	}
	return pages, nil
}

func (a *DingManhuaAPI) parseMangaCards(doc *goquery.Document, fallbackAlt bool) []contract.ComicSummary {
	return a.parseCardsFromSelection(doc, doc.Find(".manga-grid .manga-card"), fallbackAlt)
}

func (a *DingManhuaAPI) parseCardsFromSelection(doc *goquery.Document, sel *goquery.Selection, fallbackAlt bool) []contract.ComicSummary {
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	sel.Each(func(_ int, card *goquery.Selection) {
		link := card.Find("a[href*='/comic/']").First()
		if link.Length() == 0 {
			return
		}
		href, _ := link.Attr("href")
		m := dingComicPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		if _, dup := seen[id]; dup {
			return
		}
		title := htmlx.CleanText(card.Find(".manga-title").First())
		if title == "" && fallbackAlt {
			title = htmlx.UnescapeAttr(card.Find("img").First(), "alt")
		}
		if title == "" {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if u := dingImageURL(doc, card.Find("img").First()); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: htmlx.CleanText(card.Find(".chapter-badge").First()),
		})
	})
	return items
}

func (a *DingManhuaAPI) fetchDoc(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, err := a.client.Get(ctx, rawURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, rawURL)
}

func dingNextPage(doc *goquery.Document, page int) *int {
	if doc.Find("link[rel=next], .pagination a.next-page, .pagination a[rel=next]").Length() > 0 {
		return intPtr(page + 1)
	}
	found := false
	doc.Find(".pagination a[href]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if strings.Contains(htmlx.CleanText(s), "下一页") && !s.HasClass("disable") {
			found = true
			return false
		}
		return true
	})
	if found {
		return intPtr(page + 1)
	}
	return nil
}

func dingImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-src", "src"} {
		u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr))
		if strings.HasPrefix(u, "https://") && !strings.HasSuffix(u, "/loading.svg") {
			return u
		}
	}
	return ""
}

func hasFilterOption(options []contract.ComicFilterOption, id string) bool {
	for _, opt := range options {
		if opt.ID == id {
			return true
		}
	}
	return false
}
