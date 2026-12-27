package novel

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	czbooksCategoryRe      = regexp.MustCompile(`/c/([A-Za-z0-9]+)`)
	czbooksBookPathRe      = regexp.MustCompile(`/n/([A-Za-z0-9]+)`)
	czbooksChapterPathRe   = regexp.MustCompile(`/n/[A-Za-z0-9]+/([A-Za-z0-9]+)`)
	czbooksChapterPrefixRe = regexp.MustCompile(`^《[^》]+》\s*`)
	czbooksExcludedCats    = map[string]bool{
		"normal": true, "all": true, "favorite": true,
		"finish": true, "hot": true, "creator": true,
	}
)

// CzbooksAPI 实现小说狂人小说源（与 Android CzbooksNovelApi.kt 1:1 同构）。
// NOTE: 列表、搜索、详情与正文均为服务端直出 HTML；封面按站点 referrerpolicy 不带 Referer。
type CzbooksAPI struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewCzbooksAPI 创建小说狂人小说源适配器。
func NewCzbooksAPI(client *netx.SourceHTTPClient) *CzbooksAPI {
	return &CzbooksAPI{
		meta:   mustNovelMeta(contract.NovelSourceCzbooks),
		client: client,
	}
}

func (a *CzbooksAPI) Meta() contract.NovelSourceMeta { return a.meta }

func (a *CzbooksAPI) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	category := filters["category"]
	if category == "" {
		category = "xianxia"
	}
	var path string
	if feed == contract.NovelFeedPopular {
		if page == 1 {
			path = fmt.Sprintf("/c/%s/total", category)
		} else {
			path = fmt.Sprintf("/c/%s/total/%d", category, page)
		}
	} else {
		if page == 1 {
			path = fmt.Sprintf("/c/%s", category)
		} else {
			path = fmt.Sprintf("/c/%s/%d", category, page)
		}
	}
	reqURL := a.meta.BaseURL + path
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	options := make([]contract.NovelFilterOption, 0)
	seenOpt := make(map[string]struct{})
	doc.Find(`.site-desktop-menu a[href*="/c/"]`).Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		m := czbooksCategoryRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		if czbooksExcludedCats[id] {
			return
		}
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		if _, dup := seenOpt[id]; dup {
			return
		}
		seenOpt[id] = struct{}{}
		options = append(options, contract.NovelFilterOption{ID: id, Title: title})
	})

	listPage := czbooksListPage(doc, page)
	if len(options) > 0 {
		listPage.FilterGroups = []contract.NovelFilterGroup{
			{
				ID:       "category",
				Title:    "分類",
				Selected: category,
				Options:  options,
			},
		}
	}
	return listPage, nil
}

func (a *CzbooksAPI) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	reqURL := fmt.Sprintf("%s/s/%s/%d", a.meta.BaseURL, url.PathEscape(query), page)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	return czbooksListPage(doc, page), nil
}

func (a *CzbooksAPI) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	if !alnumOnlyRe.MatchString(id) {
		return nil, invalidArgErr(a.meta.ID, "Invalid czbooks novel")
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

	title := removeSurrounding(htmlx.CleanText(doc.Find(".novel-detail .info h1.title").First()), "《", "》")

	marker := "/n/" + id + "/"
	chapters := make([]contract.NovelChapter, 0)
	seenCh := make(map[string]struct{})
	doc.Find("#chapter-list a[href]").Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		if !strings.Contains(href, marker) {
			return
		}
		m := czbooksChapterPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		chID := m[1]
		chTitle := htmlx.CleanText(anchor)
		if chTitle == "" {
			return
		}
		if _, dup := seenCh[chID]; dup {
			return
		}
		seenCh[chID] = struct{}{}
		chapters = append(chapters, contract.NovelChapter{ID: chID, Title: chTitle})
	})

	descEl := doc.Find(".novel-detail .description").First()
	description := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(htmlx.WholeTextWithBreaks(descEl)), ";"))

	var status string
	doc.Find(".novel-detail .state tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		tds := tr.Find("td")
		if tds.Length() >= 2 && htmlx.CleanText(tds.Eq(0)) == "連載狀態" {
			status = htmlx.CleanText(tds.Eq(1))
			return false
		}
		return true
	})

	var authors []string
	if author := htmlx.CleanText(doc.Find(".novel-detail .author a").First()); author != "" {
		authors = []string{author}
	}
	var tags []string
	if tag := htmlx.CleanText(doc.Find("#novel-category").First()); tag != "" {
		tags = []string{tag}
	}

	return &contract.NovelDetail{
		ID:          id,
		Title:       title,
		Cover:       czbooksImage(doc, doc.Find(".novel-detail .thumbnail img").First()),
		Authors:     authors,
		Description: description,
		Status:      status,
		Tags:        tags,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *CzbooksAPI) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	if !alnumOnlyRe.MatchString(novelID) || !alnumOnlyRe.MatchString(chapterID) {
		return nil, invalidArgErr(a.meta.ID, "Invalid czbooks chapter")
	}
	reqURL := fmt.Sprintf("%s/%s", a.bookURL(novelID), chapterID)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.bookURL(novelID)))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	content := doc.Find(".chapter-detail .content").First().Clone()
	content.Find("script, style").Remove()

	title := czbooksChapterPrefixRe.ReplaceAllString(
		htmlx.CleanText(doc.Find(".chapter-detail h1.name").First()),
		"",
	)
	return &contract.NovelContent{
		Title:      title,
		Paragraphs: extractParagraphs(content),
	}, nil
}

func (a *CzbooksAPI) bookURL(id string) string {
	return fmt.Sprintf("%s/n/%s", a.meta.BaseURL, id)
}

func czbooksListPage(doc *goquery.Document, page int) *contract.NovelListPage {
	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	doc.Find("ul.novel-list > li.novel-item-wrapper").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`a[href*="/n/"]`).First()
		if anchor.Length() == 0 {
			return
		}
		href, _ := anchor.Attr("href")
		m := czbooksBookPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		titleEl := row.Find(".novel-item-title").First()
		title := htmlx.UnescapeAttr(titleEl, "title")
		if title == "" {
			title = htmlx.CleanText(titleEl)
		}
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		author := strings.TrimSpace(strings.TrimPrefix(htmlx.CleanText(row.Find(".novel-item-author").First()), "作者:"))
		newest := htmlx.CleanText(row.Find(".novel-item-newest-chapter").First())
		items = append(items, contract.NovelSummary{
			ID:       id,
			Title:    title,
			Cover:    czbooksImage(doc, row.Find(".novel-item-thumbnail img").First()),
			Subtitle: joinTrimmedNonEmpty(" · ", author, newest),
		})
	})

	nextSuffix := fmt.Sprintf("/%d", page+1)
	hasNext := false
	doc.Find("ul.paginate a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		if strings.HasSuffix(strings.TrimRight(href, "/"), nextSuffix) {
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

func czbooksImage(doc *goquery.Document, el *goquery.Selection) *contract.NovelImage {
	if el == nil || el.Length() == 0 {
		return nil
	}
	imgURL := htmlx.AbsURLFromDoc(doc, el, "src")
	if !strings.HasPrefix(imgURL, "https://") ||
		strings.Contains(imgURL, "default_no_thumbnail") ||
		strings.Contains(imgURL, "nocover") {
		return nil
	}
	return &contract.NovelImage{URL: imgURL}
}
