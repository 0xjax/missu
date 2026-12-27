package novel

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

var (
	cool18TIDRe    = regexp.MustCompile(`[?&]tid=(\d+)`)
	cool18AuthorRe = regexp.MustCompile(`作者\s*[:：]\s*([^】（(\[·]+)`)
)

// Cool18API 实现禁忌书屋小说源（与 Android Cool18NovelApi.kt 1:1 同构）。
// NOTE: 最新列表使用页面直出 JSON；人气榜与搜索没有 JSON 接口，使用站点实际 HTML。
type Cool18API struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewCool18API 创建禁忌书屋小说源适配器。
func NewCool18API(client *netx.SourceHTTPClient) *Cool18API {
	return &Cool18API{
		meta:   mustNovelMeta(contract.NovelSourceCool18),
		client: client,
	}
}

func (a *Cool18API) Meta() contract.NovelSourceMeta { return a.meta }

func (a *Cool18API) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	if page != 1 {
		return &contract.NovelListPage{Items: []contract.NovelSummary{}}, nil
	}
	if feed == contract.NovelFeedPopular {
		return a.popular(ctx)
	}
	return a.latest(ctx)
}

func (a *Cool18API) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	if page != 1 {
		return &contract.NovelListPage{Items: []contract.NovelSummary{}}, nil
	}
	reqURL := buildURL(
		a.meta.BaseURL+"/index.php",
		"action", "search",
		"bbsdr", "bbs4",
		"act", "threadsearch",
		"app", "forum",
		"keywords", query,
	)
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
	doc.Find("section.section ul.thread-list > li").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`a[href*="threadview"][href*="tid="]`).First()
		if anchor.Length() == 0 {
			return
		}
		meta := []string{
			htmlx.CleanText(row.Find("font").First()),
			htmlx.CleanText(row.Find("i").First()),
		}
		s, ok := cool18Summary(anchor, meta)
		if !ok {
			return
		}
		if _, dup := seen[s.ID]; dup {
			return
		}
		seen[s.ID] = struct{}{}
		items = append(items, s)
	})
	return &contract.NovelListPage{Items: items}, nil
}

func (a *Cool18API) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	reqURL := a.threadURL(id)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	title := htmlx.CleanText(doc.Find("h1.main-title").First())
	if title == "" {
		title = htmlx.UnescapeAttr(doc.Find(`meta[property="og:title"]`).First(), "content")
	}
	var authors []string
	if m := cool18AuthorRe.FindStringSubmatch(title); len(m) >= 2 {
		if author := strings.TrimSpace(m[1]); author != "" {
			authors = []string{author}
		}
	}
	chapterTitle := title
	if strings.TrimSpace(chapterTitle) == "" {
		chapterTitle = id
	}
	return &contract.NovelDetail{
		ID:          id,
		Title:       title,
		Authors:     authors,
		Chapters:    []contract.NovelChapter{{ID: id, Title: chapterTitle}},
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *Cool18API) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	tid := chapterID
	if strings.TrimSpace(tid) == "" {
		tid = novelID
	}
	reqURL := a.threadURL(tid)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	title := htmlx.CleanText(doc.Find("h1.main-title").First())
	pre := doc.Find("#content-section pre").First()
	paragraphs := cool18DeduplicatedHalf(cool18Paragraphs(pre))
	return &contract.NovelContent{
		Title:      title,
		Paragraphs: paragraphs,
	}, nil
}

func (a *Cool18API) popular(ctx context.Context) (*contract.NovelListPage, error) {
	reqURL := a.meta.BaseURL + "/index.php?app=forum&act=hot"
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
	doc.Find(".rank-table tbody tr").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`td.title-col a[href*="threadview"]`).First()
		if anchor.Length() == 0 {
			return
		}
		meta := []string{htmlx.CleanText(row.Find("td.title-col i").First())}
		s, ok := cool18Summary(anchor, meta)
		if !ok {
			return
		}
		if _, dup := seen[s.ID]; dup {
			return
		}
		seen[s.ID] = struct{}{}
		items = append(items, s)
	})
	return &contract.NovelListPage{Items: items}, nil
}

func (a *Cool18API) latest(ctx context.Context) (*contract.NovelListPage, error) {
	reqURL := a.meta.BaseURL + "/"
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	const marker = "const _PageData = "
	idx := strings.Index(rawHTML, marker)
	if idx < 0 {
		return &contract.NovelListPage{Items: []contract.NovelSummary{}}, nil
	}
	start := idx + len(marker)
	relEnd := strings.Index(rawHTML[start:], "];")
	if relEnd < 0 {
		return &contract.NovelListPage{Items: []contract.NovelSummary{}}, nil
	}
	parsed, err := parseJSON(rawHTML[start : start+relEnd+1])
	if err != nil {
		return nil, err
	}
	items := make([]contract.NovelSummary, 0)
	for _, el := range jsonArray(parsed) {
		item := jsonObject(el)
		if item == nil {
			continue
		}
		if jsonText(item["rootid"]) != "0" {
			continue
		}
		id := strings.TrimSpace(jsonText(item["tid"]))
		title := strings.TrimSpace(htmlFragmentText(jsonText(item["subject"])))
		if id == "" || title == "" {
			continue
		}
		subtitle := joinNonBlank(
			" · ",
			jsonText(item["username"]),
			jsonText(item["dateline"]),
			strings.TrimSpace(jsonText(item["type"])),
		)
		items = append(items, contract.NovelSummary{
			ID:       id,
			Title:    title,
			Subtitle: subtitle,
		})
	}
	return &contract.NovelListPage{Items: items}, nil
}

func (a *Cool18API) threadURL(id string) string {
	return a.meta.BaseURL + "/index.php?app=forum&act=threadview&tid=" + id
}

func cool18Summary(anchor *goquery.Selection, metadata []string) (contract.NovelSummary, bool) {
	href, _ := anchor.Attr("href")
	m := cool18TIDRe.FindStringSubmatch(href)
	if len(m) < 2 {
		return contract.NovelSummary{}, false
	}
	id := m[1]
	title := htmlx.CleanText(anchor)
	if title == "" {
		return contract.NovelSummary{}, false
	}
	return contract.NovelSummary{
		ID:       id,
		Title:    title,
		Subtitle: joinNonBlank(" · ", metadata...),
	}, true
}

func cool18Paragraphs(pre *goquery.Selection) []string {
	if pre == nil || pre.Length() == 0 {
		return []string{}
	}
	var b strings.Builder
	for _, n := range pre.Nodes {
		collectCool18Text(&b, n)
	}
	return splitTrimNonEmpty(b.String())
}

// collectCool18Text 将 <br> 和 <p> 替换为换行符并提取原始文本（与 Jsoup replaceWith(TextNode("\n")) 同构）。
func collectCool18Text(b *strings.Builder, n *html.Node) {
	if n == nil {
		return
	}
	switch n.Type {
	case html.TextNode:
		b.WriteString(n.Data)
		return
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if tag == "script" || tag == "style" {
			return
		}
		if tag == "br" || tag == "p" {
			b.WriteByte('\n')
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectCool18Text(b, c)
	}
}

func cool18DeduplicatedHalf(paragraphs []string) []string {
	if len(paragraphs) < 2 || len(paragraphs)%2 != 0 {
		return paragraphs
	}
	half := len(paragraphs) / 2
	if slices.Equal(paragraphs[:half], paragraphs[half:]) {
		return paragraphs[:half]
	}
	return paragraphs
}
