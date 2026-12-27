package novel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	banshanrenFilterIDs      = []string{"channel", "category", "age", "status", "length", "tag", "sort"}
	banshanrenFilterTitles   = []string{"频道", "分类", "年龄", "状态", "字数", "标签", "排序"}
	banshanrenFilterDefaults = []string{"0", "0", "0", "0", "0", "0", "1"}
)

// BanshanrenAPI 实现搬山人小说源（与 Android BanshanrenNovelApi.kt 1:1 同构）。
// NOTE: 搜索使用站点 search.js 声明的 JSON；其余页面没有对应 JSON，消费服务端直出 HTML。
type BanshanrenAPI struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewBanshanrenAPI 创建搬山人小说源适配器。
func NewBanshanrenAPI(client *netx.SourceHTTPClient) *BanshanrenAPI {
	return &BanshanrenAPI{
		meta:   mustNovelMeta(contract.NovelSourceBanshanren),
		client: client,
	}
}

func (a *BanshanrenAPI) Meta() contract.NovelSourceMeta { return a.meta }

func (a *BanshanrenAPI) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	effective := make(map[string]string, len(filters)+1)
	for k, v := range filters {
		effective[k] = v
	}
	if _, ok := effective["sort"]; !ok {
		if feed == contract.NovelFeedPopular {
			effective["sort"] = "3"
		} else {
			effective["sort"] = "2"
		}
	}
	path := banshanrenBrowsePath(page, effective)
	reqURL := a.meta.BaseURL + path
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
	doc.Find("ul.novel_list").Each(func(_ int, ul *goquery.Selection) {
		if ul.HasClass("search_hot_box") {
			return
		}
		htmlx.DirectChildren(ul, "li.novel_li").Each(func(_ int, li *goquery.Selection) {
			s, ok := a.summary(li)
			if !ok {
				return
			}
			if _, dup := seen[s.ID]; dup {
				return
			}
			seen[s.ID] = struct{}{}
			items = append(items, s)
		})
	})

	var nextPage *int
	if doc.Find(`.pagination_box a[title="下一页"]`).Length() > 0 {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: banshanrenParseFilters(doc, path),
	}, nil
}

func (a *BanshanrenAPI) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	reqURL := buildURL(a.meta.BaseURL+"/api/search", "keyword", query, "page", strconv.Itoa(page))
	rawJSON, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	parsed, err := parseJSON(rawJSON)
	if err != nil {
		return nil, err
	}
	root := jsonObject(parsed)
	model := jsonObject(root["model"])
	items := make([]contract.NovelSummary, 0)
	for _, el := range jsonArray(model["data"]) {
		item := jsonObject(el)
		if item == nil {
			continue
		}
		id := strings.TrimSpace(jsonText(item["slug"]))
		title := strings.TrimSpace(jsonText(item["title"]))
		if id == "" || title == "" {
			continue
		}
		var cover *contract.NovelImage
		if coverURL, ok := jsonTextOK(item["coverUrl"]); ok && strings.TrimSpace(coverURL) != "" {
			cover = banshanrenCoverImage(coverURL, reqURL)
		}
		subtitle := joinNonBlank(" · ", jsonText(item["authors"]), jsonText(item["latestUpdate"]))
		items = append(items, contract.NovelSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: subtitle,
		})
	}
	current := page
	if c, ok := jsonIntOK(model["currentPage"]); ok {
		current = c
	}
	total := current
	if t, ok := jsonIntOK(model["totalPage"]); ok {
		total = t
	}
	var nextPage *int
	if current < total {
		nextPage = intPtr(current + 1)
	}
	return &contract.NovelListPage{
		Items:    items,
		NextPage: nextPage,
	}, nil
}

func (a *BanshanrenAPI) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	reqURL := fmt.Sprintf("%s/novel/%s", a.meta.BaseURL, id)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	box := doc.Find("div.novel_box").First()
	title := htmlx.CleanText(box.Find(".novel_title_box h1").First())

	prefix := "/novel/" + id + "/"
	chapters := make([]contract.NovelChapter, 0)
	seenCh := make(map[string]struct{})
	doc.Find(".catalog_box ul.chapter_list a[href]").Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		if !strings.HasPrefix(href, prefix) {
			return
		}
		chapterID := strings.TrimSpace(href[strings.LastIndexByte(href, '/')+1:])
		chapterTitle := htmlx.UnescapeAttr(anchor, "title")
		if chapterTitle == "" {
			chapterTitle = htmlx.CleanText(anchor)
		}
		if chapterID == "" || chapterTitle == "" {
			return
		}
		if _, dup := seenCh[chapterID]; dup {
			return
		}
		seenCh[chapterID] = struct{}{}
		chapters = append(chapters, contract.NovelChapter{ID: chapterID, Title: chapterTitle})
	})

	var authors []string
	if author := htmlx.CleanText(box.Find(`.novel_title_box .info_box span[title="作者"]`).First()); author != "" {
		authors = []string{author}
	}

	var tags []string
	box.Find(".novel_tag_list.pc a").Each(func(_ int, el *goquery.Selection) {
		if t := htmlx.CleanText(el); t != "" {
			tags = append(tags, t)
		}
	})

	return &contract.NovelDetail{
		ID:          id,
		Title:       title,
		Cover:       banshanrenElementImage(box.Find(".novel_brief_box .cover_box img").First(), reqURL),
		Authors:     authors,
		Description: htmlx.CleanText(box.Find(".novel_intro_box.pc > p:not(.hl)").First()),
		Status:      htmlx.CleanText(box.Find(".novel_summary_box.pc .serializing").First()),
		Tags:        tags,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *BanshanrenAPI) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	reqURL := fmt.Sprintf("%s/novel/%s/%s", a.meta.BaseURL, novelID, chapterID)
	referer := fmt.Sprintf("%s/novel/%s", a.meta.BaseURL, novelID)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(referer))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	content := doc.Find(".chapter_content_box").First()
	content.Find(".z").Remove()

	title := htmlx.CleanText(htmlx.DirectChildren(content, "h2").First())
	paragraphs := make([]string, 0)
	htmlx.DirectChildren(content, "p").Each(func(_ int, p *goquery.Selection) {
		if text := htmlx.CleanText(p); text != "" {
			paragraphs = append(paragraphs, text)
		}
	})
	return &contract.NovelContent{
		Title:      title,
		Paragraphs: paragraphs,
	}, nil
}

func banshanrenBrowsePath(page int, filters map[string]string) string {
	values := make([]string, len(banshanrenFilterIDs))
	for i, id := range banshanrenFilterIDs {
		if v, ok := filters[id]; ok {
			values[i] = v
		} else {
			values[i] = banshanrenFilterDefaults[i]
		}
	}
	return fmt.Sprintf("/all/%s-%d/", strings.Join(values, "-"), page)
}

func banshanrenParseFilters(doc *goquery.Document, path string) []contract.NovelFilterGroup {
	selected := banshanrenPathValues(path)
	groups := make([]contract.NovelFilterGroup, 0, 7)

	var tagBox *goquery.Selection
	doc.Find(".tag_box").EachWithBreak(func(_ int, el *goquery.Selection) bool {
		if htmlx.DirectChildren(el, "div").Length() > 0 {
			tagBox = el
			return false
		}
		return true
	})
	if tagBox != nil {
		rows := htmlx.DirectChildren(tagBox, "div")
		limit := rows.Length()
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			row := rows.Eq(i)
			anchors := htmlx.DirectChildren(row, "span, ul").Find(`a[href^="/all/"]`)
			sel := "0"
			if i < len(selected) {
				sel = selected[i]
			}
			groups = append(groups, contract.NovelFilterGroup{
				ID:       banshanrenFilterIDs[i],
				Title:    banshanrenFilterTitles[i],
				Selected: sel,
				Options:  banshanrenFilterOptions(anchors, i),
			})
		}
	}

	sortSel := "1"
	if 6 < len(selected) {
		sortSel = selected[6]
	}
	groups = append(groups, contract.NovelFilterGroup{
		ID:       "sort",
		Title:    "排序",
		Selected: sortSel,
		Options:  banshanrenFilterOptions(doc.Find(`.filter_box .select_box a[href^="/all/"]`), 6),
	})

	tagSel := "0"
	if 5 < len(selected) {
		tagSel = selected[5]
	}
	groups = append(groups, contract.NovelFilterGroup{
		ID:       "tag",
		Title:    "标签",
		Selected: tagSel,
		Options:  banshanrenFilterOptions(doc.Find(`.tag_filter_box .tag_box a[href^="/all/"]`), 5),
	})

	filtered := make([]contract.NovelFilterGroup, 0, len(groups))
	for _, g := range groups {
		if len(g.Options) > 0 {
			filtered = append(filtered, g)
		}
	}
	return filtered
}

func banshanrenFilterOptions(anchors *goquery.Selection, index int) []contract.NovelFilterOption {
	options := make([]contract.NovelFilterOption, 0)
	seen := make(map[string]struct{})
	anchors.Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		vals := banshanrenPathValues(href)
		if index >= len(vals) {
			return
		}
		id := vals[index]
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		options = append(options, contract.NovelFilterOption{ID: id, Title: title})
	})
	return options
}

func banshanrenPathValues(path string) []string {
	idx := strings.Index(path, "/all/")
	if idx < 0 {
		return nil
	}
	rest := strings.Trim(path[idx+len("/all/"):], "/")
	if rest == "" {
		return nil
	}
	parts := strings.Split(rest, "-")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *BanshanrenAPI) summary(item *goquery.Selection) (contract.NovelSummary, bool) {
	anchor := item.Find(`a.title[href^="/novel/"]`).First()
	if anchor.Length() == 0 {
		return contract.NovelSummary{}, false
	}
	href, _ := anchor.Attr("href")
	id := strings.Trim(strings.TrimPrefix(href, "/novel/"), "/")
	title := htmlx.CleanText(anchor)
	if id == "" || title == "" {
		return contract.NovelSummary{}, false
	}
	itemURL := a.meta.BaseURL + href

	var rating string
	subtitleParts := make([]string, 0)
	item.Find(".info_box").Each(func(_ int, info *goquery.Selection) {
		line := htmlx.CleanText(info)
		if line == "" {
			return
		}
		if strings.HasPrefix(line, "推荐度") {
			if rating == "" {
				rating = line
			}
			return
		}
		subtitleParts = append(subtitleParts, line)
	})

	tags := make([]string, 0, 5)
	seenTag := make(map[string]struct{})
	item.Find("ul.category_list li a").Each(func(_ int, el *goquery.Selection) {
		if len(tags) >= 5 {
			return
		}
		t := htmlx.CleanText(el)
		if t == "" {
			return
		}
		if _, dup := seenTag[t]; dup {
			return
		}
		seenTag[t] = struct{}{}
		tags = append(tags, t)
	})

	return contract.NovelSummary{
		ID:          id,
		Title:       title,
		Cover:       banshanrenElementImage(item.Find(".cover_box img").First(), itemURL),
		Subtitle:    strings.Join(subtitleParts, " · "),
		Tags:        tags,
		Description: htmlx.CleanText(item.Find(".novel_intro_box p").First()),
		Badge:       rating,
	}, true
}

func banshanrenElementImage(el *goquery.Selection, referer string) *contract.NovelImage {
	if el == nil || el.Length() == 0 {
		return nil
	}
	var imgURL string
	if ds := htmlx.UnescapeAttr(el, "data-src"); strings.HasPrefix(ds, "https://") {
		imgURL = ds
	} else if src := htmlx.UnescapeAttr(el, "src"); strings.HasPrefix(src, "https://") && !strings.HasSuffix(src, "/loading.jpg") {
		imgURL = src
	}
	if imgURL == "" {
		return nil
	}
	return banshanrenCoverImage(imgURL, referer)
}

// banshanrenCoverImage 为加密封面追加 `#bsr-v1` 缓存键版本片段：
// HTTP 请求自动忽略 fragment，但图片缓存据此绕过旧版遗留的未解密密文缓存。
func banshanrenCoverImage(rawURL, referer string) *contract.NovelImage {
	tagged := rawURL
	if strings.Contains(rawURL, "swiftpipe.net/image/") && !strings.ContainsRune(rawURL, '#') {
		tagged = rawURL + "#bsr-v1"
	}
	return &contract.NovelImage{URL: tagged, Referer: referer}
}
