package novel

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	ixdzsBookPathRe    = regexp.MustCompile(`/read/([0-9]+)/?`)
	ixdzsChapterPathRe = regexp.MustCompile(`/p([0-9]+)\.html`)
	ixdzsStatusRe      = regexp.MustCompile(`已完结|连载中`)
	ixdzsTokenRe       = regexp.MustCompile(`token\s*=\s*["']([^"']+)["']`)
)

// IxdzsAPI 实现爱下电子书小说源（与 Android IxdzsNovelApi.kt 1:1 同构）。
// NOTE: 搜索、榜单与详情没有公开 JSON；目录优先使用页面实际调用的 clist JSON，正文消费 HTML。
type IxdzsAPI struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewIxdzsAPI 创建爱下电子书小说源适配器。
func NewIxdzsAPI(client *netx.SourceHTTPClient) *IxdzsAPI {
	return &IxdzsAPI{
		meta:   mustNovelMeta(contract.NovelSourceIxdzs),
		client: client,
	}
}

func (a *IxdzsAPI) Meta() contract.NovelSourceMeta { return a.meta }

func (a *IxdzsAPI) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	path := "/new/"
	if feed == contract.NovelFeedPopular {
		path = "/hot/month/"
	}
	reqURL := buildURL(a.meta.BaseURL+path, "page", strconv.Itoa(page))
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	return ixdzsListPage(doc, reqURL, page), nil
}

func (a *IxdzsAPI) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	reqURL := buildURL(a.meta.BaseURL+"/bsearch", "q", query, "page", strconv.Itoa(page))
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	return ixdzsListPage(doc, reqURL, page), nil
}

func (a *IxdzsAPI) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	if !digitsOnlyRe.MatchString(id) {
		return nil, invalidArgErr(a.meta.ID, "Invalid ixdzs novel")
	}
	bookURL := a.bookURL(id)
	rawHTML, err := a.client.Get(ctx, bookURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, bookURL)
	if err != nil {
		return nil, err
	}

	resp, err := a.client.PostForm(
		ctx,
		a.meta.BaseURL+"/novel/clist/",
		map[string]string{"bid": id},
		netx.WithReferer(bookURL),
		netx.WithAccept("application/json"),
		netx.WithHeader("X-Requested-With", "XMLHttpRequest"),
	)
	if err != nil {
		return nil, err
	}

	chapters := make([]contract.NovelChapter, 0)
	if parsed, parseErr := parseJSON(resp); parseErr == nil {
		seen := make(map[string]struct{})
		for _, el := range jsonArray(jsonObject(parsed)["data"]) {
			item := jsonObject(el)
			if item == nil {
				continue
			}
			if ctype, ok := jsonIntOK(item["ctype"]); ok && ctype == 1 {
				continue
			}
			order, ok := jsonIntOK(item["ordernum"])
			if !ok {
				continue
			}
			chTitle := strings.TrimSpace(jsonText(item["title"]))
			if chTitle == "" {
				continue
			}
			chID := strconv.Itoa(order)
			if _, dup := seen[chID]; dup {
				continue
			}
			seen[chID] = struct{}{}
			chapters = append(chapters, contract.NovelChapter{ID: chID, Title: chTitle})
		}
	}
	if len(chapters) == 0 {
		chapters = ixdzsHTMLChapters(doc, id)
	}

	title := htmlx.CleanText(doc.Find(".n-text h1").First())
	if title == "" {
		docTitle := htmlx.CleanText(doc.Find("title").First())
		before, _, _ := strings.Cut(docTitle, "-")
		title = strings.TrimSpace(strings.TrimSuffix(before, "封面"))
	}

	authors := make([]string, 0)
	seenAuthor := make(map[string]struct{})
	doc.Find(".bauthor a").Each(func(_ int, el *goquery.Selection) {
		if author := htmlx.CleanText(el); author != "" {
			if _, dup := seenAuthor[author]; !dup {
				seenAuthor[author] = struct{}{}
				authors = append(authors, author)
			}
		}
	})

	tags := make([]string, 0)
	doc.Find(".tags a").Each(func(_ int, el *goquery.Selection) {
		if t := htmlx.CleanText(el); t != "" {
			tags = append(tags, t)
		}
	})

	status := ixdzsStatusRe.FindString(htmlx.CleanText(doc.Find(".n-text, .book-info")))

	return &contract.NovelDetail{
		ID:          id,
		Title:       title,
		Cover:       ixdzsDetailCover(doc, bookURL),
		Authors:     authors,
		Description: htmlx.CleanText(doc.Find("#intro").First()),
		Status:      status,
		Tags:        tags,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *IxdzsAPI) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	if !digitsOnlyRe.MatchString(novelID) || !digitsOnlyRe.MatchString(chapterID) {
		return nil, invalidArgErr(a.meta.ID, "Invalid ixdzs chapter")
	}
	reqURL := fmt.Sprintf("%sp%s.html", a.bookURL(novelID), chapterID)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.bookURL(novelID)))
	if err != nil {
		return nil, err
	}
	if m := ixdzsTokenRe.FindStringSubmatch(rawHTML); len(m) >= 2 {
		challengeURL := buildURL(reqURL, "challenge", m[1])
		rawHTML, err = a.client.Get(ctx, challengeURL, netx.WithReferer(reqURL))
		if err != nil {
			return nil, err
		}
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	var bestSection *goquery.Selection
	bestLen := -1
	doc.Find("section").Each(func(_ int, sec *goquery.Selection) {
		n := utf8.RuneCountInString(htmlx.CleanText(sec))
		if n > bestLen {
			bestLen = n
			bestSection = sec
		}
	})
	var paragraphs []string
	if bestSection != nil {
		cloned := bestSection.Clone()
		cloned.Find("script, style, .ad, .ads").Remove()
		paragraphs = extractParagraphs(cloned)
	} else {
		paragraphs = []string{}
	}

	title := htmlx.CleanText(doc.Find("h1").First())
	if title == "" {
		docTitle := htmlx.CleanText(doc.Find("title").First())
		before, _, _ := strings.Cut(docTitle, "_")
		title = strings.TrimSpace(before)
	}
	return &contract.NovelContent{
		Title:      title,
		Paragraphs: paragraphs,
	}, nil
}

func (a *IxdzsAPI) bookURL(id string) string {
	return fmt.Sprintf("%s/read/%s/", a.meta.BaseURL, id)
}

func ixdzsListPage(doc *goquery.Document, referer string, page int) *contract.NovelListPage {
	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	doc.Find(".u-list li").Each(func(_ int, row *goquery.Selection) {
		var anchor *goquery.Selection
		row.Find(`a[href*="/read/"]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
			if htmlx.UnescapeAttr(a, "title") != "" || htmlx.CleanText(a) != "" {
				anchor = a
				return false
			}
			return true
		})
		if anchor == nil {
			return
		}
		href, _ := anchor.Attr("href")
		m := ixdzsBookPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		title := htmlx.UnescapeAttr(anchor, "title")
		if title == "" {
			title = htmlx.CleanText(anchor)
		}
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		subtitle := joinTrimmedNonEmpty(
			" · ",
			htmlx.CleanText(row.Find(".bauthor a").First()),
			htmlx.CleanText(row.Find(".l-chapter").First()),
			htmlx.CleanText(row.Find(".size").First()),
		)
		items = append(items, contract.NovelSummary{
			ID:       id,
			Title:    title,
			Cover:    ixdzsImage(doc, row.Find("img").First(), referer),
			Subtitle: subtitle,
		})
	})

	hasNext := false
	doc.Find(".pagination a, .pages a, .page a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if htmlx.CleanText(a) == "下一页" {
			hasNext = true
			return false
		}
		return true
	})
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:    items,
		NextPage: nextPage,
	}
}

func ixdzsHTMLChapters(doc *goquery.Document, id string) []contract.NovelChapter {
	marker := "/read/" + id + "/p"
	chapters := make([]contract.NovelChapter, 0)
	seen := make(map[string]struct{})
	doc.Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		if !strings.Contains(href, marker) {
			return
		}
		m := ixdzsChapterPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		order := m[1]
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		if _, dup := seen[order]; dup {
			return
		}
		seen[order] = struct{}{}
		chapters = append(chapters, contract.NovelChapter{ID: order, Title: title})
	})
	sort.SliceStable(chapters, func(i, j int) bool {
		a, _ := strconv.Atoi(chapters[i].ID)
		b, _ := strconv.Atoi(chapters[j].ID)
		return a < b
	})
	return chapters
}

func ixdzsDetailCover(doc *goquery.Document, referer string) *contract.NovelImage {
	if raw := htmlx.UnescapeAttr(doc.Find(`meta[property="og:image"]`).First(), "content"); raw != "" && !strings.Contains(raw, "nopic") {
		return &contract.NovelImage{URL: raw, Referer: referer}
	}
	el := doc.Find(".n-img img, .book-img img, .cover img, .bimage img").First()
	if el.Length() == 0 {
		doc.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
			if strings.Contains(htmlx.AbsURLFromDoc(doc, img, "src"), "ixdzs") {
				el = img
				return false
			}
			return true
		})
	}
	return ixdzsImage(doc, el, referer)
}

func ixdzsImage(doc *goquery.Document, el *goquery.Selection, referer string) *contract.NovelImage {
	if el == nil || el.Length() == 0 {
		return nil
	}
	imgURL := htmlx.AbsURLFromDoc(doc, el, "data-src")
	if imgURL == "" {
		imgURL = htmlx.AbsURLFromDoc(doc, el, "src")
	}
	if !strings.HasPrefix(imgURL, "https://") || strings.Contains(imgURL, "nopic") || strings.Contains(imgURL, "nocover") {
		return nil
	}
	return &contract.NovelImage{URL: imgURL, Referer: referer}
}
