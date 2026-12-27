package comic

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	copyAPIBase         = "https://api.2024manga.com"
	copyFilterTheme     = "theme"
	copyPageSize        = 18
	copyChapterPageSize = 100
)

// CopyComicAPI 实现拷贝漫画 JSON 接口源。
type CopyComicAPI struct {
	meta         contract.ComicSourceMeta
	client       *netx.SourceHTTPClient
	themeMu      sync.Mutex
	themesLoaded bool
	cachedThemes []contract.ComicFilterOption
}

// NewCopyComicAPI 创建拷贝漫画源实例。
func NewCopyComicAPI(client *netx.SourceHTTPClient) *CopyComicAPI {
	return &CopyComicAPI{
		meta:   mustMeta(contract.ComicSourceCopy),
		client: client,
	}
}

func (a *CopyComicAPI) Meta() contract.ComicSourceMeta { return a.meta }

func (a *CopyComicAPI) GetComics(ctx context.Context, feed contract.ComicFeed, page int, filters map[string]string) (*contract.ComicListPage, error) {
	themes := a.loadThemes(ctx)
	rawTheme := filters[copyFilterTheme]
	if rawTheme == "" {
		rawTheme = filters["category"]
	}
	selectedTheme := ""
	if rawTheme != "" {
		for _, opt := range themes {
			if opt.ID == rawTheme {
				selectedTheme = rawTheme
				break
			}
		}
	}
	ordering := "-datetime_updated"
	if feed == contract.ComicFeedPopular {
		ordering = "-popular"
	}
	extra := [][2]string{{"ordering", ordering}}
	if selectedTheme != "" {
		extra = append(extra, [2]string{"theme", selectedTheme})
	}
	reqURL := copyAPIURL("/api/v3/comics", page, extra...)
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	listPage := a.parseList(body)
	if len(themes) > 0 {
		opts := make([]contract.ComicFilterOption, 0, len(themes)+1)
		opts = append(opts, contract.ComicFilterOption{ID: "", Title: "全部"})
		opts = append(opts, themes...)
		listPage.FilterGroups = []contract.ComicFilterGroup{{
			ID:       copyFilterTheme,
			Title:    "题材",
			Selected: selectedTheme,
			Options:  opts,
			Primary:  true,
		}}
	}
	return listPage, nil
}

func (a *CopyComicAPI) Search(ctx context.Context, query string, page int) (*contract.ComicListPage, error) {
	reqURL := copyAPIURL("/api/v3/search/comic", page, [2]string{"q", query}, [2]string{"q_type", ""})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	return a.parseList(body), nil
}

func (a *CopyComicAPI) GetDetail(ctx context.Context, id string) (*contract.ComicDetail, error) {
	body, err := a.client.Get(
		ctx,
		copyAPIURL("/api/v3/comic2/"+id, 1),
		netx.WithReferer(a.meta.BaseURL),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil, err
	}
	root := parseJSONObj(body)
	results := jsonObj(jsonAt(root, "results"))
	comic := jsonObj(jsonAt(results, "comic"))
	groups := jsonObj(jsonAt(results, "groups"))

	var group map[string]any
	if groups != nil {
		group = jsonObj(groups["default"])
		if group == nil {
			maxCount := -1
			for _, raw := range groups {
				g := jsonObj(raw)
				if g == nil {
					continue
				}
				c, _ := jsonInt(g["count"])
				if c > maxCount {
					maxCount = c
					group = g
				}
			}
		}
	}

	var chapters []contract.ComicChapter
	if group != nil {
		groupPath := jsonTextOrEmpty(group["path_word"])
		count, _ := jsonInt(group["count"])
		offset := 0
		for {
			q := url.Values{}
			q.Set("limit", strconv.Itoa(copyChapterPageSize))
			q.Set("offset", strconv.Itoa(offset))
			q.Set("platform", "3")
			chURL := copyAPIBase + "/api/v3/comic/" + id + "/group/" + groupPath + "/chapters?" + q.Encode()
			chBody, chErr := a.client.Get(ctx, chURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
			if chErr != nil {
				return nil, chErr
			}
			chRoot := parseJSONObj(chBody)
			items := jsonListAt(chRoot, "results", "list")
			for _, raw := range items {
				ch := jsonObj(raw)
				if ch == nil {
					continue
				}
				uuid, ok := jsonText(ch["uuid"])
				if !ok || uuid == "" {
					continue
				}
				chapters = append(chapters, contract.ComicChapter{
					ID:    uuid,
					Title: jsonTextOrEmpty(ch["name"]),
				})
			}
			offset += len(items)
			if len(items) != copyChapterPageSize || offset >= count {
				break
			}
		}
	}

	var cover *contract.ComicImage
	if c, ok := jsonText(comic["cover"]); ok && c != "" {
		cover = &contract.ComicImage{URL: c, Referer: a.meta.BaseURL}
	}
	authors := make([]string, 0)
	for _, raw := range jsonArr(comic["author"]) {
		if n, ok := jsonText(jsonObj(raw)["name"]); ok && n != "" {
			authors = append(authors, n)
		}
	}
	tags := make([]string, 0)
	for _, raw := range jsonArr(comic["theme"]) {
		if n, ok := jsonText(jsonObj(raw)["name"]); ok && n != "" {
			tags = append(tags, n)
		}
	}

	return &contract.ComicDetail{
		ID:          id,
		Title:       jsonTextOrEmpty(comic["name"]),
		Cover:       cover,
		Authors:     authors,
		Description: jsonTextOrEmpty(comic["brief"]),
		Status:      jsonTextOrEmpty(jsonAt(comic, "status", "display")),
		Tags:        tags,
		Chapters:    chapters,
	}, nil
}

func (a *CopyComicAPI) GetChapterPages(ctx context.Context, mangaID, chapterID string) ([]contract.ComicImage, error) {
	body, err := a.client.Get(
		ctx,
		copyAPIURL("/api/v3/comic/"+mangaID+"/chapter/"+chapterID, 1),
		netx.WithReferer(a.meta.BaseURL),
		netx.WithAccept("application/json"),
	)
	if err != nil {
		return nil, err
	}
	root := parseJSONObj(body)
	chapter := jsonObj(jsonAt(root, "results", "chapter"))

	rawContents := jsonArr(chapter["contents"])
	contents := make([]string, 0, len(rawContents))
	for _, raw := range rawContents {
		if u, ok := jsonText(jsonObj(raw)["url"]); ok && u != "" {
			contents = append(contents, u)
		}
	}
	rawWords := jsonArr(chapter["words"])
	words := make([]int, 0, len(rawWords))
	for _, raw := range rawWords {
		if w, ok := jsonInt(raw); ok {
			words = append(words, w)
		}
	}

	ordered := contents
	if len(words) == len(contents) && len(contents) > 0 {
		type pair struct {
			word int
			url  string
		}
		pairs := make([]pair, len(contents))
		for i := range contents {
			pairs[i] = pair{word: words[i], url: contents[i]}
		}
		sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].word < pairs[j].word })
		ordered = make([]string, len(pairs))
		for i, p := range pairs {
			ordered[i] = p.url
		}
	}

	pages := make([]contract.ComicImage, 0, len(ordered))
	for _, u := range ordered {
		pages = append(pages, contract.ComicImage{URL: u, Referer: a.meta.BaseURL})
	}
	return pages, nil
}

func (a *CopyComicAPI) parseList(body string) *contract.ComicListPage {
	root := parseJSONObj(body)
	results := jsonObj(jsonAt(root, "results"))
	rawList := jsonArr(results["list"])
	items := make([]contract.ComicSummary, 0, len(rawList))

	for _, raw := range rawList {
		comic := jsonObj(raw)
		if comic == nil {
			continue
		}
		id, ok := jsonText(comic["path_word"])
		if !ok || id == "" {
			continue
		}
		var cover *contract.ComicImage
		if c, ok := jsonText(comic["cover"]); ok && c != "" {
			cover = &contract.ComicImage{URL: c, Referer: a.meta.BaseURL}
		}
		var authorNames []string
		for _, ar := range jsonArr(comic["author"]) {
			if n, ok := jsonText(jsonObj(ar)["name"]); ok && n != "" {
				authorNames = append(authorNames, n)
			}
		}
		subtitle := strings.Join(authorNames, " / ")
		if strings.TrimSpace(subtitle) == "" {
			subtitle = jsonTextOrEmpty(comic["datetime_updated"])
		}
		var rawTags []string
		for _, tr := range jsonArr(comic["theme"]) {
			if n, ok := jsonText(jsonObj(tr)["name"]); ok {
				if trimmed := strings.TrimSpace(n); trimmed != "" {
					rawTags = append(rawTags, trimmed)
				}
			}
		}
		tags := distinctNonEmpty(rawTags)
		if len(tags) > 4 {
			tags = tags[:4]
		}
		items = append(items, contract.ComicSummary{
			ID:       id,
			Title:    jsonTextOrEmpty(comic["name"]),
			Cover:    cover,
			Subtitle: subtitle,
			Tags:     tags,
			Badge:    strings.TrimSpace(jsonTextOrEmpty(comic["datetime_updated"])),
		})
	}

	offset, _ := jsonInt(results["offset"])
	total, hasTotal := jsonInt(results["total"])
	if !hasTotal {
		total = len(items)
	}
	var nextPage *int
	if len(items) > 0 && offset+len(items) < total {
		nextPage = intPtr(offset/copyPageSize + 2)
	}
	return &contract.ComicListPage{
		Items:    items,
		NextPage: nextPage,
	}
}

func (a *CopyComicAPI) loadThemes(ctx context.Context) []contract.ComicFilterOption {
	a.themeMu.Lock()
	defer a.themeMu.Unlock()
	if a.themesLoaded {
		return a.cachedThemes
	}
	reqURL := copyAPIBase + "/api/v3/h5/filter/comic/tags?type=1&platform=3"
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	var parsed []contract.ComicFilterOption
	if err == nil {
		root := parseJSONObj(body)
		seen := make(map[string]struct{})
		for _, raw := range jsonListAt(root, "results", "theme") {
			obj := jsonObj(raw)
			if obj == nil {
				continue
			}
			id := strings.TrimSpace(jsonTextOrEmpty(obj["path_word"]))
			name := strings.TrimSpace(jsonTextOrEmpty(obj["name"]))
			if id == "" || name == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			parsed = append(parsed, contract.ComicFilterOption{ID: id, Title: name})
			if len(parsed) >= 24 {
				break
			}
		}
	}
	a.cachedThemes = parsed
	a.themesLoaded = true
	return parsed
}

func copyAPIURL(path string, page int, extra ...[2]string) string {
	offset := 0
	if page > 1 {
		offset = (page - 1) * copyPageSize
	}
	params := make([][2]string, 0, 3+len(extra))
	params = append(params,
		[2]string{"limit", strconv.Itoa(copyPageSize)},
		[2]string{"offset", strconv.Itoa(offset)},
		[2]string{"platform", "3"},
	)
	params = append(params, extra...)
	return copyAPIBase + path + "?" + buildOrderedQuery(params)
}
