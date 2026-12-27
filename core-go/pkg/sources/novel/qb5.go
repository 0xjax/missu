package novel

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const qb5CallbackAlphabet = "PXhw7UT1B0a9kQDKZsjIASmOezxYG4CHo5Jyfg2b8FLpEvRr3WtVnlqMidu6cN"

var (
	qb5CategoryRe    = regexp.MustCompile(`/shuku-([0-9]+)`)
	qb5BookPathRe    = regexp.MustCompile(`xs-([0-9]+)\.html`)
	qb5ChapterPathRe = regexp.MustCompile(`du-([0-9]+)\.html`)
	qb5CallbackRe    = regexp.MustCompile(`var\s+callback\s*=\s*['"]([^'"]+)['"]`)
)

// Qb5API 实现全本小说 qb5 源（与 Android Qb5NovelApi.kt 1:1 同构）。
// NOTE: 搜索必须带 page；完整目录使用目录页脚本声明的 JSONP，不能只读首屏与末尾章节。
type Qb5API struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient
}

// NewQb5API 创建全本小说源适配器。
func NewQb5API(client *netx.SourceHTTPClient) *Qb5API {
	return &Qb5API{
		meta:   mustNovelMeta(contract.NovelSourceQb5),
		client: client,
	}
}

func (a *Qb5API) Meta() contract.NovelSourceMeta { return a.meta }

func (a *Qb5API) GetNovels(
	ctx context.Context,
	_ contract.NovelFeed,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	category := 2
	if raw, ok := filters["category"]; ok {
		if parsed, err := strconv.Atoi(raw); err == nil {
			if parsed < 0 {
				parsed = 0
			} else if parsed > 11 {
				parsed = 11
			}
			category = parsed
		}
	}
	reqURL := fmt.Sprintf("%s/shuku-%d-%d.html", a.meta.BaseURL, category, page)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}

	items := qb5Summaries(doc, reqURL)
	hasNext := qb5HasNext(doc)

	options := make([]contract.NovelFilterOption, 0)
	seenOpt := make(map[string]struct{})
	doc.Find(`.nav.w a[href^="/shuku-"]`).Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		m := qb5CategoryRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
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

	var groups []contract.NovelFilterGroup
	if len(options) > 0 {
		groups = []contract.NovelFilterGroup{
			{
				ID:       "category",
				Title:    "分类",
				Selected: strconv.Itoa(category),
				Options:  options,
			},
		}
	}
	var nextPage *int
	if hasNext {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: groups,
	}, nil
}

func (a *Qb5API) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	reqURL := buildURL(
		a.meta.BaseURL+"/",
		"c", "xs",
		"a", "sou",
		"q", query,
		"page", strconv.Itoa(page),
	)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	items := qb5Summaries(doc, reqURL)
	var nextPage *int
	if qb5HasNext(doc) {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:    items,
		NextPage: nextPage,
	}, nil
}

func (a *Qb5API) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	if !digitsOnlyRe.MatchString(id) {
		return nil, invalidArgErr(a.meta.ID, "Invalid qb5 novel")
	}
	infoURL := fmt.Sprintf("%s/xs-%s.html", a.meta.BaseURL, id)
	catalogURL := fmt.Sprintf("%s/xs-%s/", a.meta.BaseURL, id)

	infoHTML, err := a.client.Get(ctx, infoURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	catalogHTML, err := a.client.Get(ctx, catalogURL, netx.WithReferer(infoURL))
	if err != nil {
		return nil, err
	}
	infoDoc, err := htmlx.ParseHTML(infoHTML, infoURL)
	if err != nil {
		return nil, err
	}
	catalogDoc, err := htmlx.ParseHTML(catalogHTML, catalogURL)
	if err != nil {
		return nil, err
	}

	rawChapters := qb5ChapterElements(catalogDoc, id)
	if m := qb5CallbackRe.FindStringSubmatch(catalogHTML); len(m) >= 2 {
		callback := m[1]
		jsonpURL := buildURL(
			a.meta.BaseURL+"/",
			"c", "xs",
			"a", "list.json",
			"callback", callback,
			"book_id", id,
			"b", EncodeQb5Callback(callback),
		)
		resp, jsonpErr := a.client.Get(ctx, jsonpURL, netx.WithReferer(catalogURL))
		if jsonpErr != nil {
			return nil, jsonpErr
		}
		start := strings.IndexByte(resp, '(')
		end := strings.LastIndexByte(resp, ')')
		if start >= 0 && end > start {
			parsed, parseErr := parseJSON(resp[start+1 : end])
			if parseErr != nil {
				return nil, parseErr
			}
			contentHTML := jsonText(jsonObject(parsed)["content"])
			if contentHTML != "" {
				fragDoc, fragErr := htmlx.ParseHTML(contentHTML, catalogURL)
				if fragErr != nil {
					return nil, fragErr
				}
				rawChapters = append(rawChapters, qb5ChapterElements(fragDoc, id)...)
			}
		}
	}

	chapters := make([]contract.NovelChapter, 0, len(rawChapters))
	seenCh := make(map[string]struct{}, len(rawChapters))
	for _, ch := range rawChapters {
		if _, dup := seenCh[ch.ID]; dup {
			continue
		}
		seenCh[ch.ID] = struct{}{}
		chapters = append(chapters, ch)
	}
	sort.SliceStable(chapters, func(i, j int) bool {
		lhs, _ := strconv.Atoi(chapters[i].ID)
		rhs, _ := strconv.Atoi(chapters[j].ID)
		return lhs < rhs
	})

	book := infoDoc.Find(".book").First()
	metadata := make(map[string]string)
	book.Find("p").Each(func(_ int, p *goquery.Selection) {
		key := strings.TrimRight(strings.TrimSpace(ownText(p)), ":：")
		metadata[key] = htmlx.CleanText(p.Find("span").First())
	})

	var authors []string
	if author := metadata["作者"]; strings.TrimSpace(author) != "" {
		authors = []string{author}
	}
	var tags []string
	if tag := metadata["类别"]; strings.TrimSpace(tag) != "" {
		tags = []string{tag}
	}

	return &contract.NovelDetail{
		ID:          id,
		Title:       htmlx.CleanText(book.Find("h1").First()),
		Cover:       qb5Image(infoDoc, book.Find("img").First(), infoURL),
		Authors:     authors,
		Description: htmlx.CleanText(infoDoc.Find(".description").First()),
		Status:      metadata["状态"],
		Tags:        tags,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *Qb5API) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	if !digitsOnlyRe.MatchString(novelID) || !digitsOnlyRe.MatchString(chapterID) {
		return nil, invalidArgErr(a.meta.ID, "Invalid qb5 chapter")
	}
	reqURL := fmt.Sprintf("%s/xs-%s/du-%s.html", a.meta.BaseURL, novelID, chapterID)
	referer := fmt.Sprintf("%s/xs-%s/", a.meta.BaseURL, novelID)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(referer))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(rawHTML, reqURL)
	if err != nil {
		return nil, err
	}
	content := doc.Find("#content").First().Clone()
	title := htmlx.CleanText(content.Find("h1").First())
	content.Find("h1, script, style, #banner").Remove()
	return &contract.NovelContent{
		Title:      title,
		Paragraphs: extractParagraphs(content),
	}, nil
}

// EncodeQb5Callback 使用站点脚本固定的替代表编码 list.json 的 b 参数。
func EncodeQb5Callback(value string) string {
	const alpha = qb5CallbackAlphabet
	n := len(alpha)
	var b strings.Builder
	b.Grow(len(value) * 3)
	idx := 0
	for _, ch := range value {
		code := ch
		if pos := strings.IndexRune(alpha, ch); pos >= 0 {
			code = rune(alpha[(pos+3)%n])
		}
		b.WriteByte(alpha[(idx*7)%n])
		b.WriteRune(code)
		b.WriteByte(alpha[(idx*13)%n])
		idx++
	}
	return b.String()
}

func qb5Summaries(doc *goquery.Document, referer string) []contract.NovelSummary {
	items := make([]contract.NovelSummary, 0)
	seen := make(map[string]struct{})
	doc.Find("dl.hot > dd").Each(func(_ int, row *goquery.Selection) {
		anchor := row.Find(`h4 a[href*="xs-"]`).First()
		if anchor.Length() == 0 {
			return
		}
		href, _ := anchor.Attr("href")
		m := qb5BookPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		items = append(items, contract.NovelSummary{
			ID:       id,
			Title:    title,
			Cover:    qb5Image(doc, row.Find("img").First(), referer),
			Subtitle: htmlx.CleanText(row.Find("p span").First()),
		})
	})
	return items
}

func qb5HasNext(doc *goquery.Document) bool {
	hasNext := false
	doc.Find(".list_page a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if htmlx.CleanText(a) == "下一页" {
			hasNext = true
			return false
		}
		return true
	})
	return hasNext
}

func qb5ChapterElements(doc *goquery.Document, id string) []contract.NovelChapter {
	marker := "/xs-" + id + "/du-"
	chapters := make([]contract.NovelChapter, 0)
	doc.Find("ul.list a[href]").Each(func(_ int, anchor *goquery.Selection) {
		href, _ := anchor.Attr("href")
		if !strings.Contains(href, marker) {
			return
		}
		m := qb5ChapterPathRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		chID := m[1]
		title := htmlx.CleanText(anchor)
		if title == "" {
			return
		}
		chapters = append(chapters, contract.NovelChapter{ID: chID, Title: title})
	})
	return chapters
}

func qb5Image(doc *goquery.Document, el *goquery.Selection, referer string) *contract.NovelImage {
	if el == nil || el.Length() == 0 {
		return nil
	}
	imgURL := htmlx.AbsURLFromDoc(doc, el, "src")
	if !strings.HasPrefix(imgURL, "https://") {
		return nil
	}
	return &contract.NovelImage{URL: imgURL, Referer: referer}
}
