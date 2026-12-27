package comic

import (
	"context"
	"math/big"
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

const (
	webtoonsAPIBase         = "https://m.webtoons.com"
	webtoonsImageBase       = "https://webtoon-phinf.pstatic.net"
	webtoonsEpisodePageSize = 30
)

var (
	webtoonsImageListRe = regexp.MustCompile(`(?s)var\s+imageList\s*=\s*\[(.*?)]\s*;`)
	webtoonsImageURLRe  = regexp.MustCompile(`\burl\s*:\s*"([^"]+)"`)
)

// NOTE: 热门与 Trending 使用排名页直出的 30 条 HTML；搜索与章节使用页面脚本实际调用的 JSON，阅读读取图片配置。
type WebtoonsAPI struct {
	meta   contract.ComicSourceMeta
	client *netx.SourceHTTPClient
}

// NewWebtoonsAPI 创建 WEBTOON 源实例。
func NewWebtoonsAPI(client *netx.SourceHTTPClient) *WebtoonsAPI {
	return &WebtoonsAPI{
		meta:   mustMeta(contract.ComicSourceWebtoons),
		client: client,
	}
}

func (a *WebtoonsAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *WebtoonsAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, _ map[string]string) (*contract.ComicListPage, error) {
	if page > 1 {
		return &contract.ComicListPage{Items: []contract.ComicSummary{}}, nil
	}
	ranking := "trending"
	if feed == contract.ComicFeedPopular {
		ranking = "popular"
	}
	doc, err := a.fetchDoc(ctx, "https://www.webtoons.com/en/ranking/"+ranking)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	items := make([]contract.ComicSummary, 0)
	doc.Find(".webtoon_list a._ranking_title_a, .webtoon_list a._titleItem").Each(func(_ int, link *goquery.Selection) {
		absHref := htmlx.AbsURLFromDoc(doc, link, "href")
		id := webtoonsRelativeURL(absHref)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		title := htmlx.CleanText(link.Find(".title").First())
		if title == "" {
			return
		}
		seen[id] = struct{}{}
		var cover *contract.ComicImage
		if u := webtoonsImageURL(doc, link.Find("img").First()); u != "" {
			cover = &contract.ComicImage{URL: u, Referer: a.meta.BaseURL}
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: htmlx.CleanText(link.Find(".genre").First()),
		})
	})
	return &contract.ComicListPage{Items: items}, nil
}

func (a *WebtoonsAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	params := [][2]string{
		{"keyword", query},
		{"searchType", "WEBTOON"},
		{"start", strconv.Itoa(page)},
	}
	reqURL := webtoonsAPIBase + "/en/search/result?" + buildOrderedQuery(params)
	body, err := a.client.Get(
		ctx,
		reqURL,
		netx.WithReferer(webtoonsAPIBase+"/en/search"),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil, err
	}
	result := jsonObj(jsonAt(parseJSONObj(body), "result", "webtoonResult"))
	if result == nil {
		return &contract.ComicListPage{Items: []contract.ComicSummary{}}, nil
	}
	rawList := jsonArr(result["titleList"])
	items := make([]contract.ComicSummary, 0, len(rawList))
	for _, raw := range rawList {
		if item, ok := a.searchItem(jsonObj(raw)); ok {
			items = append(items, item)
		}
	}
	loaded := len(items) * page
	total, _ := jsonInt(result["totalCount"])
	var nextPage *int
	if len(items) > 0 && loaded < total {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}, nil
}

func (a *WebtoonsAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := webtoonsAbsolute(id)
	doc, err := a.fetchDoc(ctx, detailURL)
	if err != nil {
		return nil, err
	}
	parsedDetail, _ := url.Parse(detailURL)
	titleNo := ""
	if parsedDetail != nil {
		titleNo = parsedDetail.Query().Get("title_no")
	}
	if titleNo == "" {
		return &contract.ComicDetail{
			ID:    id,
			Title: htmlx.CleanText(doc.Find(".detail_info_wrap .subject").First()),
		}, nil
	}

	chapterMap := make(map[string]contract.ComicChapter)
	var chapterOrder []string
	cursor := 0
	hasCursor := false
	for {
		params := [][2]string{{"pageSize", strconv.Itoa(webtoonsEpisodePageSize)}}
		if hasCursor {
			params = append(params, [2]string{"cursor", strconv.Itoa(cursor)})
		}
		epURL := webtoonsAPIBase + "/api/v1/webtoon/" + titleNo + "/episodes?" + buildOrderedQuery(params)
		body, epErr := a.client.Get(ctx, epURL, netx.WithReferer(detailURL), netx.WithAccept("application/json"))
		if epErr != nil {
			return nil, epErr
		}
		result := jsonObj(jsonAt(parseJSONObj(body), "result"))
		if result == nil {
			break
		}
		for _, raw := range jsonArr(result["episodeList"]) {
			ep := jsonObj(raw)
			if ep == nil {
				continue
			}
			chURL, ok := jsonText(ep["viewerLink"])
			if !ok || chURL == "" {
				continue
			}
			if _, exists := chapterMap[chURL]; exists {
				continue
			}
			num := jsonTextOrEmpty(ep["episodeNo"])
			epTitle := strings.TrimSpace(jsonTextOrEmpty(ep["episodeTitle"]))
			if epTitle == "" {
				epTitle = "Chapter " + num
			}
			chapterMap[chURL] = contract.ComicChapter{ID: chURL, Title: epTitle}
			chapterOrder = append(chapterOrder, chURL)
		}
		nextCursor, ok := jsonInt(result["nextCursor"])
		if !ok || nextCursor <= 0 || (hasCursor && nextCursor == cursor) {
			break
		}
		cursor = nextCursor
		hasCursor = true
	}

	chapters := make([]contract.ComicChapter, 0, len(chapterOrder))
	for _, k := range chapterOrder {
		chapters = append(chapters, chapterMap[k])
	}
	sort.SliceStable(chapters, func(i, j int) bool {
		return webtoonsEpisodeRat(chapters[i].ID).Cmp(webtoonsEpisodeRat(chapters[j].ID)) < 0
	})

	var cover *contract.ComicImage
	if u := webtoonsImageURL(doc, doc.Find(".detail_info_wrap .img_area img").First()); u != "" {
		cover = &contract.ComicImage{URL: u, Referer: detailURL}
	}
	var authors []string
	doc.Find(".detail_info_wrap .info_area > .author a").Each(func(_ int, s *goquery.Selection) {
		authors = append(authors, htmlx.CleanText(s))
	})
	status := ""
	doc.Find(".details_area dt").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if strings.EqualFold(htmlx.CleanText(s), "Status") {
			status = htmlx.CleanText(s.Next())
			return false
		}
		return true
	})
	var tags []string
	doc.Find(".detail_info_wrap .tag_box .tag").Each(func(_ int, s *goquery.Selection) {
		tags = append(tags, htmlx.CleanText(s))
	})

	return &contract.ComicDetail{
		ID:          id,
		Title:       htmlx.CleanText(doc.Find(".detail_info_wrap .subject").First()),
		Cover:       cover,
		Authors:     distinctNonEmpty(authors),
		Description: htmlx.CleanText(doc.Find(".detail_info_wrap .summary").First()),
		Status:      status,
		Tags:        distinctNonEmpty(tags),
		Chapters:    chapters,
	}, nil
}

func (a *WebtoonsAPI) GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := webtoonsAbsolute(chapterID)
	body, err := a.client.Get(ctx, chapterURL, netx.WithReferer(webtoonsAbsolute(mangaID)))
	if err != nil {
		return nil, err
	}
	listMatch := webtoonsImageListRe.FindStringSubmatch(body)
	if len(listMatch) < 2 {
		return []contract.ComicImage{}, nil
	}
	matches := webtoonsImageURLRe.FindAllStringSubmatch(listMatch[1], -1)
	pages := make([]contract.ComicImage, 0, len(matches))
	for _, m := range matches {
		pages = append(pages, contract.ComicImage{URL: m[1], Referer: chapterURL})
	}
	return pages, nil
}

func (a *WebtoonsAPI) searchItem(item map[string]any) (contract.ComicSummary, bool) {
	if item == nil {
		return contract.ComicSummary{}, false
	}
	authors := distinctNonEmpty([]string{
		jsonTextOrEmpty(item["writingAuthorName"]),
		jsonTextOrEmpty(item["pictureAuthorName"]),
	})
	return a.summary(item, "thumbnailMobile", authors)
}

func (a *WebtoonsAPI) summary(item map[string]any, thumbnailName string, authors []string) (contract.ComicSummary, bool) {
	titleNo, ok := jsonText(item["titleNo"])
	if !ok || titleNo == "" {
		return contract.ComicSummary{}, false
	}
	title := strings.TrimSpace(jsonTextOrEmpty(item["title"]))
	group := strings.TrimSpace(jsonTextOrEmpty(item["titleGroupName"]))
	genre := strings.TrimSpace(jsonTextOrEmpty(item["representGenre"]))
	if title == "" || group == "" || genre == "" {
		return contract.ComicSummary{}, false
	}
	genrePath := strings.ReplaceAll(strings.ToLower(genre), "_", "-")
	id := "/en/" + genrePath + "/" + group + "/list?title_no=" + titleNo
	var cover *contract.ComicImage
	if thumb, ok := jsonText(item[thumbnailName]); ok && strings.HasPrefix(thumb, "/") {
		cover = &contract.ComicImage{URL: webtoonsImageBase + thumb, Referer: a.meta.BaseURL}
	}
	return contract.ComicSummary{
		ID:       id,
		Title:    title,
		Cover:    cover,
		Subtitle: strings.Join(authors, " / "),
	}, true
}

func (a *WebtoonsAPI) fetchDoc(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, err := a.client.Get(ctx, rawURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return htmlx.ParseHTML(body, rawURL)
}

func webtoonsAbsolute(path string) string {
	if strings.HasPrefix(path, "https://") {
		return path
	}
	return webtoonsAPIBase + path
}

func webtoonsRelativeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Path == "" {
		return ""
	}
	res := u.EscapedPath()
	if u.RawQuery != "" {
		res += "?" + u.RawQuery
	}
	return res
}

func webtoonsImageURL(doc *goquery.Document, sel *goquery.Selection) string {
	for _, attr := range []string{"data-src", "src"} {
		if u := strings.TrimSpace(htmlx.AbsURLFromDoc(doc, sel, attr)); strings.HasPrefix(u, "https://") {
			return u
		}
	}
	return ""
}

func webtoonsEpisodeRat(chapterID string) *big.Rat {
	u, err := url.Parse(webtoonsAbsolute(chapterID))
	if err != nil {
		return parseDecimalRatOrZero("")
	}
	return parseDecimalRatOrZero(u.Query().Get("episode_no"))
}
