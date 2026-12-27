package video

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const macCmsFilterCategory = "category"

// MacCmsOptions 配置标准 MacCMS V10 源的类目白名单、关键词黑名单与线路偏好。
type MacCmsOptions struct {
	AllowedClassIDs           []string
	ExcludedClassKeywords     []string
	PreferredPlayFromKeywords []string
}

// MacCmsVideoAPI 适配标准 MacCMS V10 公开 JSON 接口（影视剧集与番剧动画多源共用）。
type MacCmsVideoAPI struct {
	meta                      contract.VideoSourceMeta
	client                    *netx.SourceHTTPClient
	allowedClassIDs           []string
	allowedClassSet           map[string]bool
	excludedClassKeywords     []string
	preferredPlayFromKeywords []string

	classMu       sync.Mutex
	cachedClasses []contract.VideoFilterOption
	classesLoaded bool
}

// NewMacCmsVideoAPI 创建 MacCMS V10 视频源实例。
func NewMacCmsVideoAPI(meta contract.VideoSourceMeta, client *netx.SourceHTTPClient, opts MacCmsOptions) *MacCmsVideoAPI {
	var allowedSet map[string]bool
	if len(opts.AllowedClassIDs) > 0 {
		allowedSet = make(map[string]bool, len(opts.AllowedClassIDs))
		for _, id := range opts.AllowedClassIDs {
			allowedSet[id] = true
		}
	}
	preferred := opts.PreferredPlayFromKeywords
	if len(preferred) == 0 {
		preferred = []string{"m3u8"}
	}
	return &MacCmsVideoAPI{
		meta:                      meta,
		client:                    client,
		allowedClassIDs:           append([]string(nil), opts.AllowedClassIDs...),
		allowedClassSet:           allowedSet,
		excludedClassKeywords:     append([]string(nil), opts.ExcludedClassKeywords...),
		preferredPlayFromKeywords: append([]string(nil), preferred...),
	}
}

func (a *MacCmsVideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *MacCmsVideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	classes := a.loadClasses(ctx)
	selectedType := ""
	if filters != nil {
		if cand := filters[macCmsFilterCategory]; cand != "" && filterOptionExists(classes, cand) {
			selectedType = cand
		}
	}
	queryType := selectedType
	if queryType == "" && len(a.allowedClassIDs) > 0 {
		queryType = a.allowedClassIDs[0]
	}

	params := []queryParam{
		{key: "ac", value: "detail"},
		{key: "pg", value: strconv.Itoa(page)},
	}
	if queryType != "" {
		params = append(params, queryParam{key: "t", value: queryType})
	}
	reqURL := buildOrderedURL(a.meta.BaseURL, params)
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	items := a.parseItems(root, false)
	pageCount := page
	if root != nil {
		if pc, ok := asInt(root["pagecount"]); ok {
			pageCount = pc
		}
	}
	var nextPage *int
	if len(items) > 0 && page < pageCount {
		nextPage = nextPagePtr(page + 1)
	}

	var filterGroups []contract.VideoFilterGroup
	if len(classes) > 0 {
		options := classes
		selected := selectedType
		if a.allowedClassSet == nil {
			options = append([]contract.VideoFilterOption{{ID: "", Title: "全部"}}, classes...)
		} else if selected == "" {
			selected = queryType
		}
		filterGroups = []contract.VideoFilterGroup{
			{
				ID:       macCmsFilterCategory,
				Title:    "分类",
				Selected: selected,
				Options:  options,
				Primary:  true,
			},
		}
	}

	return &contract.VideoSourcePage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: filterGroups,
		CardAspect:   contract.AspectLandscape16x9,
	}, nil
}

func (a *MacCmsVideoAPI) Search(ctx context.Context, query string, page int, _ map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	reqURL := buildOrderedURL(a.meta.BaseURL, []queryParam{
		{key: "ac", value: "detail"},
		{key: "wd", value: query},
		{key: "pg", value: strconv.Itoa(page)},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	items := a.parseItems(root, true)
	pageCount := page
	if root != nil {
		if pc, ok := asInt(root["pagecount"]); ok {
			pageCount = pc
		}
	}
	var nextPage *int
	if len(items) > 0 && page < pageCount {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:      items,
		NextPage:   nextPage,
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *MacCmsVideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.Search(ctx, tag, page, filters)
}

func (a *MacCmsVideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	reqURL := buildOrderedURL(a.meta.BaseURL, []queryParam{
		{key: "ac", value: "detail"},
		{key: "ids", value: id},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	list := asArray(root["list"])
	var item map[string]any
	if len(list) > 0 {
		item = asObject(list[0])
	}
	if item == nil {
		return nil, &contract.APIError{
			Code:      contract.ErrNotFound,
			Source:    string(a.meta.ID),
			Detail:    fmt.Sprintf("video not found: %s:%s", a.meta.ID, id),
			Retryable: false,
		}
	}

	title := trimmedTextOf(item, "vod_name")
	cover := trimmedTextOf(item, "vod_pic")
	if !strings.HasPrefix(cover, "http") {
		cover = ""
	}
	rawDesc := textOf(item, "vod_content")
	if strings.TrimSpace(rawDesc) == "" {
		rawDesc = textOf(item, "vod_blurb")
	}
	description := ""
	if strings.TrimSpace(rawDesc) != "" {
		description = htmlToText(rawDesc)
	}

	metadata := make([]contract.MetadataPair, 0, 7)
	addMeta := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			metadata = append(metadata, contract.MetadataPair{Key: k, Value: v})
		}
	}
	addMeta("分类", textOf(item, "type_name"))
	if year := textOf(item, "vod_year"); strings.TrimSpace(year) != "" && year != "0" {
		metadata = append(metadata, contract.MetadataPair{Key: "年份", Value: year})
	}
	addMeta("地区", textOf(item, "vod_area"))
	addMeta("语言", textOf(item, "vod_lang"))
	addMeta("状态", textOf(item, "vod_remarks"))
	addMeta("导演", textOf(item, "vod_director"))
	addMeta("演员", textOf(item, "vod_actor"))

	episodes := a.parseEpisodes(textOf(item, "vod_play_from"), textOf(item, "vod_play_url"))
	var playback *contract.VideoPlayback
	if len(episodes) > 0 && episodes[0].PlaybackURL != "" {
		playback = &contract.VideoPlayback{URL: episodes[0].PlaybackURL}
	}

	return &contract.VideoSourceDetail{
		Source:      a.meta.ID,
		ID:          id,
		Title:       title,
		CoverURL:    cover,
		Description: description,
		Metadata:    metadata,
		Episodes:    episodes,
		Playback:    playback,
	}, nil
}

func (a *MacCmsVideoAPI) ResolveEpisode(_ context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return defaultResolveEpisode(a.meta, videoID, ep)
}

func (a *MacCmsVideoAPI) loadClasses(ctx context.Context) []contract.VideoFilterOption {
	a.classMu.Lock()
	defer a.classMu.Unlock()
	if a.classesLoaded {
		return a.cachedClasses
	}

	reqURL := buildOrderedURL(a.meta.BaseURL, []queryParam{
		{key: "ac", value: "list"},
		{key: "pg", value: "1"},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		a.cachedClasses = nil
		a.classesLoaded = true
		return nil
	}
	root := parseJSONObject(body)
	seen := make(map[string]bool)
	parsed := make([]contract.VideoFilterOption, 0)
	for _, el := range asArray(root["class"]) {
		obj := asObject(el)
		if obj == nil {
			continue
		}
		id := trimmedTextOf(obj, "type_id")
		name := trimmedTextOf(obj, "type_name")
		if id == "" || name == "" || seen[id] {
			continue
		}
		if a.allowedClassSet != nil && !a.allowedClassSet[id] {
			continue
		}
		if a.isExcludedClassName(name) {
			continue
		}
		seen[id] = true
		parsed = append(parsed, contract.VideoFilterOption{ID: id, Title: name})
	}
	a.cachedClasses = parsed
	a.classesLoaded = true
	return parsed
}

func (a *MacCmsVideoAPI) parseItems(root map[string]any, applyScopeFilter bool) []contract.VideoCardItem {
	if root == nil {
		return []contract.VideoCardItem{}
	}
	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(root["list"]) {
		item := asObject(el)
		if item == nil {
			continue
		}
		id := trimmedTextOf(item, "vod_id")
		title := trimmedTextOf(item, "vod_name")
		if id == "" || title == "" || seen[id] {
			continue
		}
		typeID := trimmedTextOf(item, "type_id")
		typeName := trimmedTextOf(item, "type_name")
		if applyScopeFilter {
			if a.allowedClassSet != nil && typeID != "" && !a.allowedClassSet[typeID] {
				continue
			}
			if a.isExcludedClassName(typeName) {
				continue
			}
		}
		cover := trimmedTextOf(item, "vod_pic")
		if !strings.HasPrefix(cover, "http") {
			cover = ""
		}
		badge := trimmedTextOf(item, "vod_remarks")
		seen[id] = true
		items = append(items, contract.VideoCardItem{
			ID:       id,
			Title:    title,
			CoverURL: cover,
			Badge:    badge,
			Subtitle: typeName,
		})
	}
	return items
}

func (a *MacCmsVideoAPI) isExcludedClassName(name string) bool {
	lowerName := strings.ToLower(name)
	for _, kw := range a.excludedClassKeywords {
		if kw != "" && strings.Contains(lowerName, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func (a *MacCmsVideoAPI) parseEpisodes(playFrom, playURL string) []contract.VideoEpisode {
	if strings.TrimSpace(playURL) == "" {
		return nil
	}
	fromGroups := strings.Split(playFrom, "$$$")
	urlGroups := strings.Split(playURL, "$$$")

	type candidate struct {
		from        string
		episodes    []contract.VideoEpisode
		directCount int
	}
	candidates := make([]candidate, 0, len(urlGroups))
	for i, group := range urlGroups {
		from := ""
		if i < len(fromGroups) {
			from = fromGroups[i]
		}
		eps := parseMacCmsEpisodeGroup(group)
		if len(eps) == 0 {
			continue
		}
		direct := 0
		for _, ep := range eps {
			if isDirectStreamURL(ep.PlaybackURL) {
				direct++
			}
		}
		candidates = append(candidates, candidate{from: from, episodes: eps, directCount: direct})
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].directCount != candidates[j].directCount {
			return candidates[i].directCount > candidates[j].directCount
		}
		pi := a.isPreferredPlayFrom(candidates[i].from)
		pj := a.isPreferredPlayFrom(candidates[j].from)
		return pi && !pj
	})
	return candidates[0].episodes
}

func (a *MacCmsVideoAPI) isPreferredPlayFrom(from string) bool {
	lowerFrom := strings.ToLower(from)
	for _, kw := range a.preferredPlayFromKeywords {
		if kw != "" && strings.Contains(lowerFrom, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func parseMacCmsEpisodeGroup(group string) []contract.VideoEpisode {
	entries := strings.Split(group, "#")
	out := make([]contract.VideoEpisode, 0, len(entries))
	for idx, entry := range entries {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, "$", 2)
		label := fmt.Sprintf("第%d集", idx+1)
		rawURL := parts[0]
		if len(parts) == 2 {
			if l := strings.TrimSpace(parts[0]); l != "" {
				label = l
			}
			rawURL = parts[1]
		}
		rawURL = strings.TrimSpace(rawURL)
		if !strings.HasPrefix(rawURL, "http") {
			continue
		}
		out = append(out, contract.VideoEpisode{
			ID:          strconv.Itoa(idx + 1),
			Title:       label,
			PlaybackURL: rawURL,
		})
	}
	return out
}

func isDirectStreamURL(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	return strings.Contains(lower, ".m3u8") || strings.Contains(lower, ".mp4")
}
