package comic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const (
	asuraAPIURL      = "https://api.asurascans.com/api/series"
	asuraGenresURL   = "https://api.asurascans.com/api/genres"
	asuraFilterGenre = "genre"
	asuraPageSize    = 20
)

// NOTE: 列表与搜索使用页面组件的 series JSON；完整章节和阅读页只在 Astro props 直出，不伪造未公开的分页接口。
type AsuraScansAPI struct {
	meta         contract.ComicSourceMeta
	client       *netx.SourceHTTPClient
	genreMu      sync.Mutex
	cachedGenres []contract.ComicFilterOption
}

// NewAsuraScansAPI 创建 Asura Scans 源实例。
func NewAsuraScansAPI(client *netx.SourceHTTPClient) *AsuraScansAPI {
	return &AsuraScansAPI{
		meta:   mustMeta(contract.ComicSourceAsura),
		client: client,
	}
}

func (a *AsuraScansAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *AsuraScansAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	genres := a.loadGenres(ctx)
	rawGenre := filters[asuraFilterGenre]
	if rawGenre == "" {
		rawGenre = filters["category"]
	}
	selectedGenre := ""
	if rawGenre != "" && hasFilterOption(genres, rawGenre) {
		selectedGenre = rawGenre
	}
	listPage, err := a.browse(ctx, "", feed, page, selectedGenre)
	if err != nil {
		return nil, err
	}
	if len(genres) > 0 {
		opts := make([]contract.ComicFilterOption, 0, len(genres)+1)
		opts = append(opts, contract.ComicFilterOption{ID: "", Title: "All"})
		opts = append(opts, genres...)
		listPage.FilterGroups = []contract.ComicFilterGroup{{
			ID:       asuraFilterGenre,
			Title:    "Genre",
			Selected: selectedGenre,
			Options:  opts,
			Primary:  true,
		}}
	}
	return listPage, nil
}

func (a *AsuraScansAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	return a.browse(ctx, query, contract.ComicFeedLatest, page, "")
}

func (a *AsuraScansAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	detailURL := a.meta.BaseURL + "/comics/" + id
	body, err := a.client.Get(ctx, detailURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(body, detailURL)
	if err != nil {
		return nil, err
	}
	props := asuraAstroProps(doc, "title", "description")
	if props == nil {
		props = map[string]any{}
	}

	chapterProps := asuraAstroProps(doc, "chapters")
	seenChap := make(map[string]struct{})
	var chapters []contract.ComicChapter
	for _, raw := range jsonArr(chapterProps["chapters"]) {
		ch, ok := asuraChapter(jsonObj(raw))
		if !ok {
			continue
		}
		if _, dup := seenChap[ch.ID]; dup {
			continue
		}
		seenChap[ch.ID] = struct{}{}
		chapters = append(chapters, ch)
	}
	sort.SliceStable(chapters, func(i, j int) bool {
		return parseDecimalRatOrZero(chapters[i].ID).Cmp(parseDecimalRatOrZero(chapters[j].ID)) < 0
	})

	var cover *contract.ComicImage
	if c, ok := jsonText(props["coverUrl"]); ok && c != "" {
		cover = &contract.ComicImage{URL: c, Referer: detailURL}
	}

	var rawAuthors []string
	for _, field := range []string{"author", "artist"} {
		if v, ok := jsonText(props[field]); ok {
			for _, part := range strings.Split(v, ",") {
				rawAuthors = append(rawAuthors, part)
			}
		}
	}

	description := ""
	if rawDesc, ok := jsonText(props["description"]); ok && rawDesc != "" {
		if fragDoc, pErr := htmlx.ParseHTML(rawDesc, detailURL); pErr == nil {
			description = htmlx.CleanText(fragDoc.Selection)
		} else {
			description = strings.TrimSpace(rawDesc)
		}
	}

	var rawTags []string
	if t, ok := jsonText(props["type"]); ok && strings.TrimSpace(t) != "" {
		rawTags = append(rawTags, t)
	}
	for _, rawG := range jsonArr(props["genres"]) {
		if name, ok := jsonText(jsonObj(rawG)["name"]); ok && strings.TrimSpace(name) != "" {
			rawTags = append(rawTags, name)
		}
	}

	return &contract.ComicDetail{
		ID:          id,
		Title:       jsonTextOrEmpty(props["title"]),
		Cover:       cover,
		Authors:     distinctNonEmpty(rawAuthors),
		Description: description,
		Status:      jsonTextOrEmpty(props["status"]),
		Tags:        distinctNonEmpty(rawTags),
		Chapters:    chapters,
	}, nil
}

func (a *AsuraScansAPI) GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]contract.ComicImage, error) {
	chapterURL := a.meta.BaseURL + "/comics/" + mangaID + "/chapter/" + chapterID
	body, err := a.client.Get(ctx, chapterURL, netx.WithReferer(a.meta.BaseURL+"/comics/"+mangaID))
	if err != nil {
		return nil, err
	}
	doc, err := htmlx.ParseHTML(body, chapterURL)
	if err != nil {
		return nil, err
	}
	props := asuraAstroProps(doc, "pages")
	rawPages := jsonArr(props["pages"])
	pages := make([]contract.ComicImage, 0, len(rawPages))
	for _, raw := range rawPages {
		page := jsonObj(raw)
		if page == nil {
			continue
		}
		imgURL, ok := jsonText(page["url"])
		if !ok || !strings.HasPrefix(imgURL, "https://") {
			continue
		}
		var tiles []string
		for _, t := range jsonArr(page["tiles"]) {
			if n, ok := jsonInt(t); ok {
				tiles = append(tiles, strconv.Itoa(n))
			}
		}
		cols, _ := jsonInt(page["tile_cols"])
		rows, _ := jsonInt(page["tile_rows"])
		finalURL := imgURL
		if len(tiles) > 0 && cols > 0 && rows > 0 && len(tiles) == cols*rows {
			frag := fmt.Sprintf(`{"tiles":[%s],"tile_cols":%d,"tile_rows":%d}`, strings.Join(tiles, ","), cols, rows)
			if parsed, pErr := url.Parse(imgURL); pErr == nil {
				parsed.Fragment = frag
				finalURL = parsed.String()
			}
		}
		pages = append(pages, contract.ComicImage{URL: finalURL, Referer: chapterURL})
	}
	return pages, nil
}

func (a *AsuraScansAPI) browse(ctx context.Context, query string, feed contract.ComicFeed, page int, genre string) (*contract.ComicListPage, error) {
	sortParam := "latest"
	if feed == contract.ComicFeedPopular {
		sortParam = "popular"
	}
	offset := 0
	if page > 1 {
		offset = (page - 1) * asuraPageSize
	}
	params := [][2]string{
		{"sort", sortParam},
		{"order", "desc"},
		{"limit", strconv.Itoa(asuraPageSize)},
		{"offset", strconv.Itoa(offset)},
	}
	if strings.TrimSpace(query) != "" {
		params = append(params, [2]string{"search", query})
	}
	if strings.TrimSpace(genre) != "" {
		params = append(params, [2]string{"genres", genre})
	}
	reqURL := asuraAPIURL + "?" + buildOrderedQuery(params)
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObj(body)
	if root == nil {
		return &contract.ComicListPage{Items: []contract.ComicSummary{}}, nil
	}
	rawData := jsonArr(root["data"])
	items := make([]contract.ComicSummary, 0, len(rawData))
	for _, raw := range rawData {
		series := jsonObj(raw)
		if series == nil {
			continue
		}
		id := strings.TrimSpace(jsonTextOrEmpty(series["slug"]))
		title := strings.TrimSpace(jsonTextOrEmpty(series["title"]))
		if id == "" || title == "" {
			continue
		}
		subtitle := ""
		if latestArr := jsonArr(series["latest_chapters"]); len(latestArr) > 0 {
			if latest := jsonObj(latestArr[0]); latest != nil {
				if numRaw, ok := jsonText(latest["number"]); ok && numRaw != "" {
					num := numRaw
					if norm, _, valid := normalizeDecimal(numRaw); valid {
						num = norm
					}
					subtitle = joinNonEmpty(" · ", "Chapter "+num, jsonTextOrEmpty(latest["title"]))
				}
			}
		}
		var cover *contract.ComicImage
		if c, ok := jsonText(series["cover"]); ok && c != "" {
			cover = &contract.ComicImage{URL: c, Referer: a.meta.BaseURL}
		}
		var rawTags []string
		for _, el := range jsonArr(series["genres"]) {
			if obj := jsonObj(el); obj != nil {
				if n, ok := jsonText(obj["name"]); ok && strings.TrimSpace(n) != "" {
					rawTags = append(rawTags, n)
				}
			} else if t, ok := jsonText(el); ok && strings.TrimSpace(t) != "" {
				rawTags = append(rawTags, t)
			}
		}
		tags := distinctNonEmpty(rawTags)
		if len(tags) > 4 {
			tags = tags[:4]
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Subtitle: subtitle,
			Tags:     tags,
			Badge:    strings.TrimSpace(jsonTextOrEmpty(series["status"])),
		})
	}
	hasMore, _ := jsonBool(jsonAt(root, "meta", "has_more"))
	var nextPage *int
	if hasMore {
		nextPage = intPtr(page + 1)
	}
	return &contract.ComicListPage{Items: items, NextPage: nextPage}, nil
}

func (a *AsuraScansAPI) loadGenres(ctx context.Context) []contract.ComicFilterOption {
	a.genreMu.Lock()
	defer a.genreMu.Unlock()
	if len(a.cachedGenres) > 0 {
		return a.cachedGenres
	}
	body, err := a.client.Get(ctx, asuraGenresURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil
	}
	root := parseJSONObj(body)
	seen := make(map[string]struct{})
	var parsed []contract.ComicFilterOption
	for _, raw := range jsonArr(root["data"]) {
		obj := jsonObj(raw)
		if obj == nil {
			continue
		}
		slug := strings.TrimSpace(jsonTextOrEmpty(obj["slug"]))
		name := strings.TrimSpace(jsonTextOrEmpty(obj["name"]))
		if slug == "" || name == "" {
			continue
		}
		if _, dup := seen[slug]; dup {
			continue
		}
		seen[slug] = struct{}{}
		parsed = append(parsed, contract.ComicFilterOption{ID: slug, Title: name})
		if len(parsed) >= 24 {
			break
		}
	}
	if len(parsed) > 0 {
		a.cachedGenres = parsed
	}
	return parsed
}

func asuraChapter(item map[string]any) (contract.ComicChapter, bool) {
	if item == nil {
		return contract.ComicChapter{}, false
	}
	if prem, _ := jsonBool(item["is_premium"]); prem {
		return contract.ComicChapter{}, false
	}
	if locked, _ := jsonBool(item["is_locked"]); locked {
		return contract.ComicChapter{}, false
	}
	if ea, ok := jsonText(item["early_access_until"]); ok && ea != "" {
		if t, err := time.Parse(time.RFC3339Nano, ea); err == nil && t.After(time.Now()) {
			return contract.ComicChapter{}, false
		}
	}
	rawNumber, ok := jsonText(item["number"])
	if !ok || rawNumber == "" {
		return contract.ComicChapter{}, false
	}
	number := rawNumber
	if norm, _, valid := normalizeDecimal(rawNumber); valid {
		number = norm
	}
	title := strings.TrimSpace(jsonTextOrEmpty(item["title"]))
	return contract.ComicChapter{
		ID:    number,
		Title: joinNonEmpty(" · ", "Chapter "+number, title),
	}, true
}

func asuraAstroProps(doc *goquery.Document, keys ...string) map[string]any {
	var encoded string
	doc.Find("astro-island[props]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		props, ok := s.Attr("props")
		if !ok {
			return true
		}
		for _, k := range keys {
			if !strings.Contains(props, k) {
				return true
			}
		}
		encoded = props
		return false
	})
	if encoded == "" {
		return nil
	}
	parsed, err := parseJSON(encoded)
	if err != nil {
		return nil
	}
	return jsonObj(unwrapAstro(parsed))
}

func unwrapAstro(v any) any {
	switch x := v.(type) {
	case []any:
		switch {
		case len(x) == 0:
			return nil
		case len(x) == 1 && isAstroInt(x[0]):
			return nil
		case len(x) == 2 && isAstroInt(x[0]):
			return unwrapAstro(x[1])
		default:
			out := make([]any, len(x))
			for i, elem := range x {
				out[i] = unwrapAstro(elem)
			}
			return out
		}
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = unwrapAstro(val)
		}
		return out
	default:
		return v
	}
}

func isAstroInt(v any) bool {
	switch x := v.(type) {
	case json.Number:
		_, err := strconv.Atoi(x.String())
		return err == nil
	case string:
		_, err := strconv.Atoi(x)
		return err == nil
	case int, int64:
		return true
	default:
		return false
	}
}
