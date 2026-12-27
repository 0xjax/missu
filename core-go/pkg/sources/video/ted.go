package video

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	tedGraphQLURL = "https://www.ted.com/graphql"
	tedFilterLang = "language"
	tedPageSize   = 20
)

var tedLanguages = []contract.VideoFilterOption{
	{ID: "zh-cn", Title: "简体中文"},
	{ID: "zh-tw", Title: "繁體中文"},
	{ID: "en", Title: "English"},
	{ID: "ja", Title: "日本語"},
}

// TedVideoAPI 适配 TED Talks 官方 GraphQL JSON 视频源。
type TedVideoAPI struct {
	meta   contract.VideoSourceMeta
	client *netx.SourceHTTPClient
}

// NewTedVideoAPI 创建 TED Talks 视频源实例。
func NewTedVideoAPI(client *netx.SourceHTTPClient) *TedVideoAPI {
	return &TedVideoAPI{
		meta:   mustMeta(contract.VideoSourceTED),
		client: client,
	}
}

func (a *TedVideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *TedVideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	lang := "zh-cn"
	if filters != nil {
		if cand := filters[tedFilterLang]; cand != "" && filterOptionExists(tedLanguages, cand) {
			lang = cand
		}
	}
	offset := (page - 1) * tedPageSize
	afterClause := ""
	if offset > 0 {
		afterClause = fmt.Sprintf(`, after: "%d"`, offset)
	}
	gql := fmt.Sprintf(`query {
  videos(first: %d%s, language: "%s") {
    pageInfo { endCursor hasNextPage }
    edges {
      node {
        slug
        title
        duration
        presenterDisplayName
        primaryImageSet { url }
      }
    }
  }
}`, tedPageSize, afterClause, lang)

	root, err := a.executeGraphQL(ctx, gql)
	if err != nil {
		return nil, err
	}
	videosObj := asObject(asObject(root["data"])["videos"])
	hasNext, _ := asBool(asObject(videosObj["pageInfo"])["hasNextPage"])
	items := parseTedEdges(videosObj)
	var nextPage *int
	if len(items) > 0 && hasNext {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:    items,
		NextPage: nextPage,
		FilterGroups: []contract.VideoFilterGroup{
			{
				ID:       tedFilterLang,
				Title:    "语言",
				Selected: lang,
				Options:  append([]contract.VideoFilterOption(nil), tedLanguages...),
				Primary:  true,
			},
		},
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *TedVideoAPI) Search(ctx context.Context, query string, page int, _ map[string]string) (*contract.VideoSourcePage, error) {
	if page > 1 {
		return &contract.VideoSourcePage{
			Items:      []contract.VideoCardItem{},
			CardAspect: contract.AspectLandscape16x9,
		}, nil
	}
	gql := `query {
  videos(first: 60, language: "zh-cn") {
    edges {
      node {
        slug
        title
        duration
        presenterDisplayName
        primaryImageSet { url }
      }
    }
  }
}`
	root, err := a.executeGraphQL(ctx, gql)
	if err != nil {
		return nil, err
	}
	videosObj := asObject(asObject(root["data"])["videos"])
	needle := strings.ToLower(strings.TrimSpace(query))
	all := parseTedEdges(videosObj)
	matched := make([]contract.VideoCardItem, 0, len(all))
	for _, item := range all {
		if strings.Contains(strings.ToLower(item.Title), needle) ||
			strings.Contains(strings.ToLower(item.Subtitle), needle) ||
			strings.Contains(strings.ToLower(item.ID), needle) {
			matched = append(matched, item)
		}
	}
	return &contract.VideoSourcePage{
		Items:      matched,
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *TedVideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.Search(ctx, tag, page, filters)
}

func (a *TedVideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	slug := strings.TrimPrefix(strings.TrimLeft(id, "/"), "talks/")
	slug = strings.ReplaceAll(slug, `"`, "")

	gql := fmt.Sprintf(`query {
  video(slug: "%s", language: "zh-cn") {
    title
    description
    duration
    presenterDisplayName
    playerData
  }
}`, slug)
	root, err := a.executeGraphQL(ctx, gql)
	if err != nil {
		return nil, err
	}
	videoObj := asObject(asObject(root["data"])["video"])
	if videoObj == nil {
		return nil, &contract.APIError{
			Code:      contract.ErrNotFound,
			Source:    string(a.meta.ID),
			Detail:    fmt.Sprintf("unable to load TED talk: %s", slug),
			Retryable: false,
		}
	}

	var playerData map[string]any
	if rawPD := textOf(videoObj, "playerData"); rawPD != "" {
		playerData = parseJSONObject(rawPD)
	}
	hlsURL := textOf(asObject(asObject(playerData["resources"])["hls"]), "stream")
	if !strings.HasPrefix(hlsURL, "http") {
		hlsURL = ""
	}
	thumb := textOf(playerData, "thumb")
	if !strings.HasPrefix(thumb, "http") {
		thumb = ""
	}
	targeting := asObject(playerData["targeting"])
	tags := strings.TrimSpace(textOf(targeting, "tag"))
	event := strings.TrimSpace(textOf(targeting, "event"))
	year := strings.TrimSpace(textOf(targeting, "year"))

	title := trimmedTextOf(videoObj, "title")
	if title == "" {
		title = trimmedTextOf(playerData, "title")
	}
	if title == "" {
		title = slug
	}
	speaker := trimmedTextOf(videoObj, "presenterDisplayName")
	if speaker == "" {
		speaker = trimmedTextOf(playerData, "speaker")
	}
	description := trimmedTextOf(videoObj, "description")

	metadata := make([]contract.MetadataPair, 0, 4)
	if speaker != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "讲者", Value: speaker})
	}
	if event != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "活动", Value: event})
	}
	if year != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "年份", Value: year})
	}
	if tags != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "标签", Value: strings.ReplaceAll(tags, ",", " · ")})
	}

	var playback *contract.VideoPlayback
	if hlsURL != "" {
		playback = &contract.VideoPlayback{URL: hlsURL}
	}

	return &contract.VideoSourceDetail{
		Source:      a.meta.ID,
		ID:          slug,
		Title:       title,
		CoverURL:    thumb,
		Description: description,
		Metadata:    metadata,
		Playback:    playback,
	}, nil
}

func (a *TedVideoAPI) ResolveEpisode(_ context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return defaultResolveEpisode(a.meta, videoID, ep)
}

func (a *TedVideoAPI) executeGraphQL(ctx context.Context, query string) (map[string]any, error) {
	payload, err := json.Marshal(struct {
		Query string `json:"query"`
	}{Query: query})
	if err != nil {
		return nil, err
	}
	body, err := a.client.PostJSON(ctx, tedGraphQLURL, string(payload), netx.WithReferer(a.meta.BaseURL+"/talks"))
	if err != nil {
		return nil, err
	}
	return parseJSONObject(body), nil
}

func parseTedEdges(videosObj map[string]any) []contract.VideoCardItem {
	if videosObj == nil {
		return []contract.VideoCardItem{}
	}
	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, edgeEl := range asArray(videosObj["edges"]) {
		node := asObject(asObject(edgeEl)["node"])
		if node == nil {
			continue
		}
		slug := trimmedTextOf(node, "slug")
		title := trimmedTextOf(node, "title")
		if slug == "" || title == "" || seen[slug] {
			continue
		}
		images := asArray(node["primaryImageSet"])
		cover := ""
		if len(images) > 0 {
			cover = textOf(asObject(images[len(images)-1]), "url")
			if cover == "" {
				cover = textOf(asObject(images[0]), "url")
			}
		}
		if !strings.HasPrefix(cover, "http") {
			cover = ""
		}
		duration := ""
		if sec, ok := asInt(node["duration"]); ok && sec > 0 {
			duration = formatMinuteSecond(sec)
		}
		speaker := trimmedTextOf(node, "presenterDisplayName")
		seen[slug] = true
		items = append(items, contract.VideoCardItem{
			ID:       slug,
			Title:    title,
			CoverURL: cover,
			Duration: duration,
			Subtitle: speaker,
		})
	}
	return items
}
