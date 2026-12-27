package novel

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
	"app.missu/core/pkg/netx"
)

const (
	asuraAPIBase        = "https://api.asurascans.com"
	asuraFilterCategory = "category"
	asuraPageSize       = 20
)

// AsuraNovelAPI 实现 Asura Novels 小说源（与 Android AsuraNovelApi.kt 1:1 同构）。
type AsuraNovelAPI struct {
	meta   contract.NovelSourceMeta
	client *netx.SourceHTTPClient

	genreMu      sync.Mutex
	cachedGenres []contract.NovelFilterOption
}

// NewAsuraNovelAPI 创建 Asura Novels 小说源适配器。
func NewAsuraNovelAPI(client *netx.SourceHTTPClient) *AsuraNovelAPI {
	return &AsuraNovelAPI{
		meta:   mustNovelMeta(contract.NovelSourceAsura),
		client: client,
	}
}

func (a *AsuraNovelAPI) Meta() contract.NovelSourceMeta { return a.meta }

func (a *AsuraNovelAPI) GetNovels(
	ctx context.Context,
	feed contract.NovelFeed,
	page int,
	filters map[string]string,
) (*contract.NovelListPage, error) {
	genres := a.loadGenres(ctx)
	selectedGenre := ""
	if raw := filters[asuraFilterCategory]; raw != "" {
		for _, g := range genres {
			if g.ID == raw {
				selectedGenre = raw
				break
			}
		}
	}
	listPage, err := a.browse(ctx, "", feed, page, selectedGenre)
	if err != nil {
		return nil, err
	}
	if len(genres) > 0 {
		options := make([]contract.NovelFilterOption, 0, len(genres)+1)
		options = append(options, contract.NovelFilterOption{ID: "", Title: "All"})
		options = append(options, genres...)
		listPage.FilterGroups = []contract.NovelFilterGroup{
			{
				ID:       asuraFilterCategory,
				Title:    "Genre",
				Selected: selectedGenre,
				Options:  options,
			},
		}
	}
	return listPage, nil
}

func (a *AsuraNovelAPI) Search(
	ctx context.Context,
	query string,
	page int,
	_ map[string]string,
) (*contract.NovelListPage, error) {
	return a.browse(ctx, query, contract.NovelFeedLatest, page, "")
}

func (a *AsuraNovelAPI) GetDetail(ctx context.Context, id string) (*contract.NovelDetail, error) {
	listURL := asuraAPIURL("/api/novel-series", 1, id, "popular", "")
	listRaw, err := a.client.Get(ctx, listURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	listParsed, err := parseJSON(listRaw)
	if err != nil {
		return nil, err
	}
	var metadata map[string]any
	for _, el := range jsonArray(jsonObject(listParsed)["data"]) {
		obj := jsonObject(el)
		if obj != nil && jsonText(obj["slug"]) == id {
			metadata = obj
			break
		}
	}

	chaptersURL := asuraAPIBase + "/api/novel-series/" + id
	chaptersRaw, err := a.client.Get(
		ctx,
		chaptersURL,
		netx.WithReferer(a.meta.BaseURL+"/"+id),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil, err
	}
	chaptersParsed, err := parseJSON(chaptersRaw)
	if err != nil {
		return nil, err
	}

	type chapterEntry struct {
		chapter contract.NovelChapter
		order   *big.Rat
	}
	entries := make([]chapterEntry, 0)
	for _, el := range jsonArray(jsonObject(chaptersParsed)["chapters"]) {
		ch := jsonObject(el)
		if ch == nil {
			continue
		}
		if jsonBool(ch["is_locked"]) {
			continue
		}
		rawNum, ok := jsonTextOK(ch["number"])
		if !ok {
			continue
		}
		number := rawNum
		order := new(big.Rat)
		if normalized, rat, parsedOK := normalizeDecimalNumber(rawNum); parsedOK {
			number = normalized
			order = rat
		}
		chTitle := strings.TrimSpace(jsonText(ch["title"]))
		entries = append(entries, chapterEntry{
			chapter: contract.NovelChapter{
				ID:    number,
				Title: joinNonBlank(" · ", "Chapter "+number, chTitle),
			},
			order: order,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].order.Cmp(entries[j].order) < 0
	})

	chapters := make([]contract.NovelChapter, 0, len(entries))
	seenCh := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if _, dup := seenCh[e.chapter.ID]; dup {
			continue
		}
		seenCh[e.chapter.ID] = struct{}{}
		chapters = append(chapters, e.chapter)
	}

	title := jsonText(metadata["title"])
	if strings.TrimSpace(title) == "" {
		title = id
	}
	var cover *contract.NovelImage
	if coverURL, ok := jsonTextOK(metadata["cover_url"]); ok && strings.TrimSpace(coverURL) != "" {
		cover = &contract.NovelImage{URL: coverURL, Referer: a.meta.BaseURL + "/" + id}
	}
	var authors []string
	if author := jsonText(metadata["author"]); strings.TrimSpace(author) != "" {
		authors = []string{author}
	}
	var description string
	if rawDesc, ok := jsonTextOK(metadata["description"]); ok {
		description = htmlFragmentText(rawDesc)
	}
	var tags []string
	for _, el := range jsonArray(metadata["genres"]) {
		if t, ok := jsonTextOK(el); ok {
			tags = append(tags, t)
		}
	}

	return &contract.NovelDetail{
		ID:          id,
		Title:       title,
		Cover:       cover,
		Authors:     authors,
		Description: description,
		Status:      jsonText(metadata["status"]),
		Tags:        tags,
		Chapters:    chapters,
		ContentUnit: contract.NovelUnitChapters,
	}, nil
}

func (a *AsuraNovelAPI) GetChapter(ctx context.Context, novelID, chapterID string) (*contract.NovelContent, error) {
	reqURL := fmt.Sprintf("%s/api/novel-series/%s/chapter/%s", asuraAPIBase, novelID, chapterID)
	referer := fmt.Sprintf("%s/%s/chapter/%s", a.meta.BaseURL, novelID, chapterID)
	rawJSON, err := a.client.Get(ctx, reqURL, netx.WithReferer(referer), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	parsed, err := parseJSON(rawJSON)
	if err != nil {
		return nil, err
	}
	root := jsonObject(parsed)
	number := chapterID
	if rawNum, ok := jsonTextOK(root["number"]); ok {
		if normalized, _, parsedOK := normalizeDecimalNumber(rawNum); parsedOK {
			number = normalized
		}
	}
	title := strings.TrimSpace(jsonText(root["title"]))
	contentHTML := jsonText(root["content_html"])

	paragraphs := make([]string, 0)
	if contentHTML != "" {
		doc, parseErr := htmlx.ParseHTML(contentHTML, "")
		if parseErr != nil {
			return nil, parseErr
		}
		body := doc.Find("body")
		body.Find("script, style").Remove()
		ps := body.Find("p")
		if ps.Length() > 0 {
			ps.Each(func(_ int, p *goquery.Selection) {
				if text := htmlx.CleanText(p); text != "" {
					paragraphs = append(paragraphs, text)
				}
			})
		} else {
			paragraphs = splitTrimNonEmpty(htmlx.CleanText(body))
		}
	}

	return &contract.NovelContent{
		Title:      joinNonBlank(" · ", "Chapter "+number, title),
		Paragraphs: paragraphs,
	}, nil
}

func (a *AsuraNovelAPI) browse(
	ctx context.Context,
	query string,
	feed contract.NovelFeed,
	page int,
	genre string,
) (*contract.NovelListPage, error) {
	sortMode := "latest"
	if feed == contract.NovelFeedPopular {
		sortMode = "popular"
	}
	reqURL := asuraAPIURL("/api/novel-series", page, query, sortMode, genre)
	rawJSON, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	parsed, err := parseJSON(rawJSON)
	if err != nil {
		return nil, err
	}
	root := jsonObject(parsed)
	items := make([]contract.NovelSummary, 0)
	for _, el := range jsonArray(root["data"]) {
		item := jsonObject(el)
		if item == nil {
			continue
		}
		if s, ok := a.summary(item); ok {
			items = append(items, s)
		}
	}
	total := len(items)
	if t, ok := jsonIntOK(jsonObject(root["meta"])["total"]); ok {
		total = t
	}
	var nextPage *int
	if page*asuraPageSize < total && len(items) > 0 {
		nextPage = intPtr(page + 1)
	}
	return &contract.NovelListPage{
		Items:    items,
		NextPage: nextPage,
	}, nil
}

func (a *AsuraNovelAPI) loadGenres(ctx context.Context) []contract.NovelFilterOption {
	a.genreMu.Lock()
	defer a.genreMu.Unlock()
	if len(a.cachedGenres) > 0 {
		out := make([]contract.NovelFilterOption, len(a.cachedGenres))
		copy(out, a.cachedGenres)
		return out
	}
	rawJSON, err := a.client.Get(
		ctx,
		asuraAPIBase+"/api/genres",
		netx.WithReferer(a.meta.BaseURL),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil
	}
	parsed, err := parseJSON(rawJSON)
	if err != nil {
		return nil
	}
	genres := make([]contract.NovelFilterOption, 0, 24)
	seen := make(map[string]struct{})
	for _, el := range jsonArray(jsonObject(parsed)["data"]) {
		if len(genres) >= 24 {
			break
		}
		obj := jsonObject(el)
		if obj == nil {
			continue
		}
		slug := strings.TrimSpace(jsonText(obj["slug"]))
		name := strings.TrimSpace(jsonText(obj["name"]))
		if slug == "" || name == "" {
			continue
		}
		if _, dup := seen[slug]; dup {
			continue
		}
		seen[slug] = struct{}{}
		genres = append(genres, contract.NovelFilterOption{ID: slug, Title: name})
	}
	if len(genres) > 0 {
		a.cachedGenres = make([]contract.NovelFilterOption, len(genres))
		copy(a.cachedGenres, genres)
	}
	return genres
}

func (a *AsuraNovelAPI) summary(item map[string]any) (contract.NovelSummary, bool) {
	id := strings.TrimSpace(jsonText(item["slug"]))
	title := strings.TrimSpace(jsonText(item["title"]))
	if id == "" || title == "" {
		return contract.NovelSummary{}, false
	}

	var latestTitle string
	if recent := jsonArray(item["recent_chapters"]); len(recent) > 0 {
		latest := jsonObject(recent[0])
		if num, ok := jsonTextOK(latest["number"]); ok {
			latestTitle = joinNonBlank(" · ", "Chapter "+num, jsonText(latest["title"]))
		}
	}
	var cover *contract.NovelImage
	if coverURL, ok := jsonTextOK(item["cover_url"]); ok && strings.TrimSpace(coverURL) != "" {
		cover = &contract.NovelImage{URL: coverURL, Referer: a.meta.BaseURL + "/" + id}
	}

	tags := make([]string, 0, 4)
	seenTag := make(map[string]struct{})
	for _, el := range jsonArray(item["genres"]) {
		if len(tags) >= 4 {
			break
		}
		t := strings.TrimSpace(jsonText(el))
		if t == "" {
			continue
		}
		if _, dup := seenTag[t]; dup {
			continue
		}
		seenTag[t] = struct{}{}
		tags = append(tags, t)
	}

	var description string
	if rawDesc, ok := jsonTextOK(item["description"]); ok {
		description = strings.TrimSpace(htmlFragmentText(rawDesc))
	}

	return contract.NovelSummary{
		ID:          id,
		Title:       title,
		Cover:       cover,
		Subtitle:    joinNonBlank(" · ", jsonText(item["author"]), latestTitle),
		Tags:        tags,
		Description: description,
		Badge:       strings.TrimSpace(jsonText(item["status"])),
	}, true
}

func asuraAPIURL(path string, page int, search, sortMode, genre string) string {
	pairs := []string{
		"sort", sortMode,
		"order", "desc",
		"limit", strconv.Itoa(asuraPageSize),
		"offset", strconv.Itoa((page - 1) * asuraPageSize),
	}
	if strings.TrimSpace(search) != "" {
		pairs = append(pairs, "search", search)
	}
	if strings.TrimSpace(genre) != "" {
		pairs = append(pairs, "genres", genre)
	}
	return buildURL(asuraAPIBase+path, pairs...)
}
