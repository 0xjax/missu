package comic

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

const kalamImageBase = "https://image.kalaimg.top"

// KalamCategory 表示卡拉漫画的 6 档目录分类。
const (
	KalamCategoryAll     = "All"
	KalamCategoryKorean  = "Kc"
	KalamCategoryJapanese = "Jc"
	KalamCategoryChinese = "Cc"
	KalamCategoryWestern = "Ec"
	KalamCategoryOther   = "Oc"
)

var (
	kalamCategoryOptions = []contract.ComicFilterOption{
		{ID: KalamCategoryAll, Title: "全部"},
		{ID: KalamCategoryKorean, Title: "韩漫"},
		{ID: KalamCategoryJapanese, Title: "日漫"},
		{ID: KalamCategoryChinese, Title: "中漫"},
		{ID: KalamCategoryWestern, Title: "欧美"},
		{ID: KalamCategoryOther, Title: "其他"},
	}
	kalamComicPathRe   = regexp.MustCompile(`^/comic/(\d+)\.html$`)
	kalamChapterPathRe = regexp.MustCompile(`^/chapter/(\d+)-(\d+)-(\d+)\.html$`)
	kalamHexAddressRe  = regexp.MustCompile(`^[0-9a-fA-F]{32,}$`)
	kalamLoaderTokenRe = regexp.MustCompile(`\b(?:var|let|const)\s+token\s*=\s*(['"])([A-Za-z0-9._-]{1,512})(['"])`)
)

// NOTE: 该站是 MacCMS 风格 HTML，没有 JSON 列表接口；部分响应把正文放在 rawHtml JSON 字符串中。
type KalamComicAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewKalamComicAPI 创建卡拉漫画源实例（调用方需为 client 配置 contract.KalamUserAgent 与 ChallengeAccessButton）。
func NewKalamComicAPI(client *netx.SourceHTTPClient) *KalamComicAPI {
	return &KalamComicAPI{
		meta:   mustMeta(contract.ComicSourceKalam),
		client: client,
	}
}

func (a *KalamComicAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *KalamComicAPI) GetComics(ctx context.Context, _ contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	categoryPath := KalamCategoryAll
	if raw := filters["category"]; raw != "" && hasFilterOption(kalamCategoryOptions, raw) {
		categoryPath = raw
	}
	path := fmt.Sprintf("/list/%s/page/%d.html", categoryPath, page)
	referer := a.meta.BaseURL
	if page > 1 {
		referer = a.absolute(fmt.Sprintf("/list/%s/page/%d.html", categoryPath, page-1))
	}
	doc, err := a.fetchDoc(ctx, path, referer)
	if err != nil {
		return nil, err
	}
	nextPath := fmt.Sprintf("/list/%s/page/%d.html", categoryPath, page+1)
	hasNext := false
	doc.Find(".stui-page__item a[href], .stui-page__all a[href]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if href, ok := s.Attr("href"); ok && href == nextPath {
			hasNext = true
			return false
		}
		return true
	})
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{
		Items:    a.parseList(doc),
		NextPage: nextPage,
		FilterGroups: []contract.ComicFilterGroup{{
			ID:       "category",
			Title:    "分类",
			Selected: categoryPath,
			Options:  kalamCategoryOptions,
			Primary:  true,
		}},
	}, nil
}

func (a *KalamComicAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	var b strings.Builder
	b.WriteString(a.meta.BaseURL)
	b.WriteString("/search")
	if page > 1 {
		b.WriteString("/page/")
		b.WriteString(strconv.Itoa(page))
	}
	b.WriteString("/wd/")
	b.WriteString(url.PathEscape(query + ".html"))

	doc, err := a.fetchDoc(ctx, b.String(), a.meta.BaseURL)
	if err != nil {
		return nil, err
	}
	nextPath := fmt.Sprintf("/search/page/%d/wd/", page+1)
	hasNext := false
	doc.Find(".stui-page__item a[href], .stui-page__all a[href], .pagination a[href]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if href, ok := s.Attr("href"); ok && strings.HasPrefix(href, nextPath) {
			hasNext = true
			return false
		}
		return true
	})
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{
		Items:    a.parseList(doc),
		NextPage: nextPage,
	}, nil
}

func (a *KalamComicAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	doc, err := a.fetchDoc(ctx, "/comic/"+id+".html", a.meta.BaseURL)
	if err != nil {
		return nil, err
	}
	type numberedChapter struct {
		number  int
		chapter contract.ComicChapter
	}
	routeOrder := make([]int, 0)
	chapterGroups := make(map[int]map[int]numberedChapter)
	doc.Find("[id^=playlist] a[href], .stui-content__playlist a[href]").Each(func(_ int, link *goquery.Selection) {
		path, _ := link.Attr("href")
		m := kalamChapterPathRe.FindStringSubmatch(path)
		if len(m) < 4 || m[1] != id {
			return
		}
		route, err1 := strconv.Atoi(m[2])
		num, err2 := strconv.Atoi(m[3])
		if err1 != nil || err2 != nil {
			return
		}
		group, exists := chapterGroups[route]
		if !exists {
			group = make(map[int]numberedChapter)
			chapterGroups[route] = group
			routeOrder = append(routeOrder, route)
		}
		if _, dup := group[num]; dup {
			return
		}
		title := htmlx.CleanText(link)
		if title == "" {
			title = fmt.Sprintf("第%d 话", num)
		}
		group[num] = numberedChapter{
			number:  num,
			chapter: contract.ComicChapter{ID: path, Title: title},
		}
	})

	var bestGroup map[int]numberedChapter
	for _, route := range routeOrder {
		g := chapterGroups[route]
		if len(g) > len(bestGroup) {
			bestGroup = g
		}
	}
	numbered := make([]numberedChapter, 0, len(bestGroup))
	for _, nc := range bestGroup {
		numbered = append(numbered, nc)
	}
	sort.Slice(numbered, func(i, j int) bool { return numbered[i].number < numbered[j].number })
	chapters := make([]contract.ComicChapter, 0, len(numbered))
	for _, nc := range numbered {
		chapters = append(chapters, nc.chapter)
	}

	var cover *contract.ComicImage
	if u := kalamCoverURL(doc, doc.Find(".stui-content__thumb img").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
	}

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(doc.Find("h1.title").First()),
		Cover:       cover,
		Description: htmlx.CleanText(doc.Find(".detail-content, .stui-content__desc .detail-sketch, .stui-content__desc").First()),
		Chapters:    chapters,
	}, nil
}

func (a *KalamComicAPI) GetChapterPages(ctx context.Context, _, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := a.absolute(chapterID)
	rawChapter, err := a.client.Get(ctx, chapterURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	chapterHTML := kalamUnwrap(rawChapter)
	player, ok := parseJSONObjectAssignment(chapterHTML, "player_aaaa")
	if !ok {
		return []contract.ComicImage{}, nil
	}
	address := strings.TrimSpace(jsonTextOrEmpty(player["url"]))
	var playerURL string
	switch {
	case kalamHexAddressRe.MatchString(address):
		playerURL = kalamImageBase + "/play/min/" + address
	case strings.HasPrefix(address, "/play/"):
		playerURL = kalamImageBase + address
	case strings.HasPrefix(address, kalamImageBase+"/play/"):
		playerURL = address
	default:
		return []contract.ComicImage{}, nil
	}

	rawReader, err := a.client.Get(ctx, playerURL, netx.WithReferer(chapterURL))
	if err != nil {
		return nil, err
	}
	reader := kalamUnwrap(rawReader)
	token := ""
	if strings.Contains(reader, "window.location.replace(currentUrl.href)") {
		for _, m := range kalamLoaderTokenRe.FindAllStringSubmatch(reader, -1) {
			if m[1] == m[3] {
				token = m[2]
				break
			}
		}
	}
	if token != "" {
		rawVerified, vErr := a.client.Get(ctx, kalamWithToken(playerURL, token), netx.WithReferer(chapterURL))
		if vErr != nil {
			return nil, vErr
		}
		reader = kalamUnwrap(rawVerified)
	}

	doc, err := htmlx.ParseHTML(reader, playerURL)
	if err != nil {
		return nil, err
	}
	pages := make([]contract.ComicImage, 0)
	doc.Find("img.comic-img").Each(func(_ int, img *goquery.Selection) {
		var found string
		for _, attr := range []string{"data-src", "src"} {
			if u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, img, attr)); strings.HasPrefix(u, kalamImageBase+"/image/") {
				found = u
				break
			}
		}
		if found == "" {
			return
		}
		finalURL := found
		if token != "" {
			finalURL = kalamWithToken(found, token)
		}
		pages = append(pages, contract.ComicImage{URL: finalURL, Referer: kalamImageBase + "/"})
	})
	return pages, nil
}

func (a *KalamComicAPI) parseList(doc *goquery.Document) []contract.ComicSummary {
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find("ul.stui-vodlist a.stui-vodlist__thumb[href]").Each(func(_ int, card *goquery.Selection) {
		href, _ := card.Attr("href")
		m := kalamComicPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		title := htmlx.UnescapeAttr(card, "title")
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if u := kalamCoverURL(doc, card); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:    id,
			Title: title,
			Cover: cover,
		})
	})
	return items
}

func (a *KalamComicAPI) fetchDoc(ctx context.Context, path, referer string) (*goquery.Document, error) {
	reqURL := a.absolute(path)
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(referer))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(kalamUnwrap(body), reqURL)
}

func kalamUnwrap(body string) string {
	if strings.Contains(body, "var cleanHtml") && strings.Contains(body, "doc.write(") {
		if raw, ok := parseJSONStringAssignment(body, "rawHtml"); ok {
			return raw
		}
	}
	return body
}

func kalamCoverURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-original", "data-src", "src"} {
		if u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr)); strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}

func (a *KalamComicAPI) absolute(path string) string {
	if strings.HasPrefix(path, "https://") {
		return path
	}
	return a.meta.BaseURL + path
}

func kalamWithToken(rawURL, token string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	if q.Has("cf_verify") {
		return rawURL
	}
	q.Set("cf_verify", token)
	u.RawQuery = q.Encode()
	return u.String()
}
