package novel

import (
	"context"
	"fmt"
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

const shuku52BrowseCategoryKey = "category"

var (
	shuku52BrowseCategories = []contract.NovelFilterOption{
		{ID: "nan", Title: "男频"},
		{ID: "wuxia", Title: "武侠玄幻"},
		{ID: "chuanyue", Title: "穿越重生"},
		{ID: "jiakonglishi", Title: "军事历史"},
		{ID: "yanqing", Title: "言情"},
		{ID: "bl", Title: "综漫同人"},
		{ID: "xiandaidushi", Title: "现代耽美"},
		{ID: "chongsheng", Title: "穿越耽美"},
		{ID: "jiakong", Title: "古架耽美"},
		{ID: "gl", Title: "GL百合"},
	}
	shuku52IDPathRe         = regexp.MustCompile(`^[A-Za-z0-9]+(?:/[A-Za-z0-9_]+)+$`)
	shuku52PagePathRe       = regexp.MustCompile(`(.+)_([0-9]+)\.html$`)
	shuku52SearchIndexRe    = regexp.MustCompile(`^[0-9]+[.、]\s*`)
	shuku52ChapterHeadingRe = regexp.MustCompile(`^(第[一二三四五六七八九十百千万零〇0-9]+章|后记|【全书完】)`)
	shuku52ExcludedSections = map[string]bool{
		"Top": true, "Tags": true, "Tags_Nan": true,
		"e": true, "nan": true, "so": true, "tuijian": true, "zuozhe": true,
	}
)

// Shuku52API 实现 52书库小说源（与 Android Shuku52NovelApi.kt 1:1 同构）。
// NOTE: 全站只有 HTML；作品 ID 使用真实相对路径，所有作品均按网站分页读取，不锁名单。
type Shuku52API struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewShuku52API 创建 52书库小说源适配器。
func NewShuku52API(client *netx.SourceHTTPClient) *Shuku52API {
	return &Shuku52API{
		meta:   mustNovelMeta(contract.NovelSourceShuku52),
		client: client,
	}
}

func (a *Shuku52API) Meta() contract.NovelSourceMeta { return a.meta }

func (a *Shuku52API) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	category := "nan"
	if candidate := filters[shuku52BrowseCategoryKey]; candidate != "" {
		for _, opt := range shuku52BrowseCategories {
			if opt.ID == candidate {
				category = candidate
				break
			}
		}
	}
	options := make([]contract.NovelFilterOption, len(shuku52BrowseCategories))
	copy(options, shuku52BrowseCategories)
	filterGroup := contract.NovelFilterGroup{
		ID:       shuku52BrowseCategoryKey,
		Title:    "栏目",
		Selected: category,
		Options:  options,
	}

	if category == "nan" && feed == contract.NovelFeedPopular {
		if page != 1 {
			return &contract.NovelListPage{
				Items:        []contract.NovelSummary{},
				FilterGroups: []contract.NovelFilterGroup{filterGroup},
			}, nil
		}
		reqURL := a.meta.BaseURL + "/nan/TuiJian.html"
		rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
		if err != nil {
			return nil, err
		}
		doc, err := htmlx.ParseHTML(rawHTML, reqURL)
		if err != nil {
			return nil, err
		}
		items := shuku52AnchorSummaries(doc, doc.Find(`.content h3 a[href$=".html"]`))
		return &contract.NovelListPage{
			Items:        items,
			FilterGroups: []contract.NovelFilterGroup{filterGroup},
		}, nil
	}

	var reqURL string
	if page <= 1 {
		reqURL = fmt.Sprintf("%s/%s/", a.meta.BaseURL, category)
	} else {
		reqURL = fmt.Sprintf("%s/%s/index_%d.html", a.meta.BaseURL, category, page)
	}
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	doc.Find("article.excerpt").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`header h2 a[href$=".html"], h2 a[href$=".html"]`).First()
		item, ok := shuku52Summary(doc, anchor)
		if !ok {
			return
		}
		if _, dup := seen[item.ID]; dup {
			return
		}
		seen[item.ID] = struct{}{}
		item.Subtitle = joinTrimmedNonEmpty(
			" · ",
			htmlx.CleanText(row.Find(".cat").First()),
			htmlx.CleanText(row.Find(".time").First()),
		)
		items = append(items, item)
	})
	if len(items) == 0 {
		items = shuku52AnchorSummaries(
			doc,
			doc.Find(`.content .hot-posts a[href$=".html"], .content .relates a[href$=".html"], .content h3 a[href$=".html"]`),
		)
	}

	nextMarker := fmt.Sprintf("index_%d.html", page+1)
	hasNext := false
	doc.Find(".pagination a[href], .xs-pagination a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		href, _ := anchor.Attr("href")
		if strings.Contains(href, nextMarker) || strings.Contains(htmlx.CleanText(anchor), "下一页") {
			hasNext = true
			return false
		}
		return true
	})
	var nextPage *int
	if len(items) > 0 && hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: []contract.NovelFilterGroup{filterGroup},
	}, nil
}

func (a *Shuku52API) Search(
	ctx context.Context,
	query string,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	category := filters["category"]
	sortVal := filters["sort"]
	filtered := page > 1 || category != "" || sortVal != ""

	pairs := []string{"q", query}
	if filtered {
		pairs = append(pairs, "m", "no", "f", "_all", "syn", "no")
	}
	if category != "" {
		pairs = append(pairs, "c", category)
	}
	if sortVal != "" {
		pairs = append(pairs, "s", sortVal)
	}
	if page > 1 {
		pairs = append(pairs, "p", strconv.Itoa(page))
	}
	reqURL := buildURL(a.meta.BaseURL+"/so/search.php", pairs...)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	doc.Find("article.excerpt").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`header h2 a[href$=".html"]`).First()
		item, ok := shuku52Summary(doc, anchor)
		if !ok {
			return
		}
		if _, dup := seen[item.ID]; dup {
			return
		}
		seen[item.ID] = struct{}{}
		item.Title = shuku52SearchIndexRe.ReplaceAllString(item.Title, "")
		item.Subtitle = joinTrimmedNonEmpty(
			" · ",
			htmlx.CleanText(row.Find(".cat").First()),
			htmlx.CleanText(row.Find(".time").First()),
			htmlx.CleanText(row.Find(".views").First()),
		)
		items = append(items, item)
	})

	hasNext := false
	doc.Find(".xs-pagination a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		if strings.Contains(htmlx.CleanText(anchor), "下一页") {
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
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: shuku52SearchFilters(doc, category, sortVal),
	}, nil
}

func (a *Shuku52API) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	if !shuku52ValidID(id) {
		return nil, invalidArgErr(a.meta.ID, "Invalid 52shuku novel")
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

	heading := htmlx.CleanText(doc.Find("h1.article-title").First())
	chapters := make([]contract.NovelChapter, 0)
	seenCh := make(map[string]struct{})
	doc.Find(`article.article-content li.mulu > a[href$=".html"]`).Each(func(_ int, anchor *goquery.Selection) {
		abs := htmlx.AbsURLFromDoc(doc, anchor, "href")
		u, parseErr := url.Parse(abs)
		if parseErr != nil {
			return
		}
		path := strings.TrimPrefix(u.EscapedPath(), "/")
		m := shuku52PagePathRe.FindStringSubmatch(path)
		if len(m) < 3 || m[1] != id {
			return
		}
		pageID := m[2]
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		if _, dup := seenCh[pageID]; dup {
			return
		}
		seenCh[pageID] = struct{}{}
		chapters = append(chapters, contract.NovelChapter{ID: pageID, Title: title})
	})
	sort.SliceStable(chapters, func(i, j int) bool {
		lhs, _ := strconv.Atoi(chapters[i].ID)
		rhs, _ := strconv.Atoi(chapters[j].ID)
		return lhs < rhs
	})

	titlePart, afterUnderscore, hasUnderscore := strings.Cut(heading, "_")
	var authors []string
	if hasUnderscore {
		authorPart, _, _ := strings.Cut(afterUnderscore, "【")
		if author := strings.TrimSpace(authorPart); author != "" {
			authors = []string{author}
		}
	}

	var description string
	doc.Find("article.article-content > p").EachWithBreak(func(_ int, p *goquery.Selection) bool {
		text := htmlx.CleanText(p)
		if strings.Contains(text, "内容简介") {
			description = text
			return false
		}
		return true
	})

	var status string
	if strings.Contains(heading, "【完结") {
		status = "完结"
	}

	return &contract.NovelDetail{
		ID:          id,
		Title:       strings.TrimSpace(titlePart),
		Authors:     authors,
		Description: description,
		Status:      status,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitPages,
	}, nil
}

func (a *Shuku52API) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	if !shuku52ValidID(novelID) {
		return nil, invalidArgErr(a.meta.ID, "Invalid 52shuku novel")
	}
	if !digitsOnlyRe.MatchString(chapterID) {
		return nil, invalidArgErr(a.meta.ID, "Invalid 52shuku page")
	}
	reqURL := fmt.Sprintf("%s_%s.html", a.baseBookURL(novelID), chapterID)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.bookURL(novelID)))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	article := doc.Find("article.article-content").First()
	article.Find(".pagination2").Remove()
	paragraphs := make([]string, 0)
	htmlx.DirectChildren(article, "p").Each(func(_ int, p *goquery.Selection) {
		text := htmlx.CleanText(p)
		if text == "" ||
			strings.HasPrefix(text, "哦豁") ||
			strings.HasPrefix(text, "传送门") ||
			strings.HasPrefix(text, "Tips：") {
			return
		}
		paragraphs = append(paragraphs, text)
	})

	var heading string
	for _, p := range paragraphs {
		if shuku52ChapterHeadingRe.MatchString(p) {
			heading = p
			break
		}
	}
	if heading == "" {
		heading = htmlx.CleanText(doc.Find("h1.article-title").First())
	}
	return &contract.NovelContent{
		Title:      heading,
		Paragraphs: paragraphs,
	}, nil
}

func (a *Shuku52API) baseBookURL(id string) string {
	return a.meta.BaseURL + "/" + id
}

func (a *Shuku52API) bookURL(id string) string {
	return a.baseBookURL(id) + ".html"
}

func shuku52SearchFilters(doc *goquery.Document, category, sortVal string) []contract.NovelFilterGroup {
	rows := doc.Find(".search-filter .filter-item")
	limit := rows.Length()
	if limit > 2 {
		limit = 2
	}
	groups := make([]contract.NovelFilterGroup, 0, limit)
	for i := 0; i < limit; i++ {
		row := rows.Eq(i)
		id := "category"
		param := "c"
		selected := category
		if i == 1 {
			id = "sort"
			param = "s"
			selected = sortVal
		}
		options := make([]contract.NovelFilterOption, 0)
		seen := make(map[string]struct{})
		if cur := htmlx.CleanText(row.Find(".filter-links > span.current").First()); cur != "" {
			seen[selected] = struct{}{}
			options = append(options, contract.NovelFilterOption{ID: selected, Title: cur})
		}
		row.Find(".filter-links > a[href]").Each(func(_ int, anchor *goquery.Selection) {
			abs := htmlx.AbsURLFromDoc(doc, anchor, "href")
			val := ""
			if u, err := url.Parse(abs); err == nil {
				val = u.Query().Get(param)
			}
			title := htmlx.CleanText(anchor)
			if title == "" {
				return
			}
			if _, dup := seen[val]; dup {
				return
			}
			seen[val] = struct{}{}
			options = append(options, contract.NovelFilterOption{ID: val, Title: title})
		})
		if len(options) == 0 {
			continue
		}
		label := strings.TrimRight(htmlx.CleanText(row.Find(".filter-label").First()), ":：")
		groups = append(groups, contract.NovelFilterGroup{
			ID:       id,
			Title:    label,
			Selected: selected,
			Options:  options,
		})
	}
	return groups
}

func shuku52AnchorSummaries(doc *goquery.Document, anchors *goquery.Selection) []contract.NovelSummary {
	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	anchors.Each(func(_ int, anchor *goquery.Selection) {
		item, ok := shuku52Summary(doc, anchor)
		if !ok {
			return
		}
		if _, dup := seen[item.ID]; dup {
			return
		}
		seen[item.ID] = struct{}{}
		items = append(items, item)
	})
	return items
}

func shuku52Summary(doc *goquery.Document, anchor *goquery.Selection) (contract.NovelSummary, bool) {
	if anchor == nil || anchor.Length() == 0 {
		return contract.NovelSummary{}, false
	}
	id := shuku52BookID(doc, anchor)
	if id == "" {
		return contract.NovelSummary{}, false
	}
	title := htmlx.CleanText(anchor)
	if title == "" {
		return contract.NovelSummary{}, false
	}
	return contract.NovelSummary{ID: id, Title: title}, true
}

func shuku52BookID(doc *goquery.Document, anchor *goquery.Selection) string {
	abs := htmlx.AbsURLFromDoc(doc, anchor, "href")
	u, err := url.Parse(abs)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if host != "www.52shuku.net" && host != "52shuku.net" {
		return ""
	}
	path := strings.TrimPrefix(u.EscapedPath(), "/")
	if !strings.HasSuffix(path, ".html") || shuku52PagePathRe.MatchString(path) {
		return ""
	}
	id := strings.TrimSuffix(path, ".html")
	if !shuku52ValidID(id) {
		return ""
	}
	return id
}

func shuku52ValidID(id string) bool {
	if !shuku52IDPathRe.MatchString(id) || strings.Contains(id, "..") {
		return false
	}
	section, _, _ := strings.Cut(id, "/")
	return !shuku52ExcludedSections[section]
}
