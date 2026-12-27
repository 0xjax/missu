package video

import (
	"context"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	nasaFilterTopic = "topic"
	nasaPageSize    = 20
)

var nasaTopics = []contract.VideoFilterOption{
	{ID: "earth", Title: "俯瞰地球"},
	{ID: "nature", Title: "地球生态"},
	{ID: "ocean", Title: "海洋冰川"},
	{ID: "aurora", Title: "极光大气"},
	{ID: "deep_space", Title: "深空星云"},
	{ID: "planets", Title: "月球火星"},
}

// NasaVideoAPI 适配 NASA 官方影像与地球自然观测 JSON 源（直出 `.mp4`）。
type NasaVideoAPI struct {
	meta   contract.VideoSourceMeta
	client *netx.SourceHTTPClient
}

// NewNasaVideoAPI 创建 NASA 影像源实例。
func NewNasaVideoAPI(client *netx.SourceHTTPClient) *NasaVideoAPI {
	return &NasaVideoAPI{
		meta:   mustMeta(contract.VideoSourceNASADoc),
		client: client,
	}
}

func (a *NasaVideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *NasaVideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	topic := nasaTopics[0].ID
	if filters != nil {
		if cand := filters[nasaFilterTopic]; cand != "" && filterOptionExists(nasaTopics, cand) {
			topic = cand
		}
	}
	query := "earth"
	switch topic {
	case "earth":
		query = "earth from orbit"
	case "ocean":
		query = "ocean glacier climate"
	case "nature":
		query = "earth forest wildlife"
	case "aurora":
		query = "aurora atmosphere"
	case "deep_space":
		query = "nebula james webb"
	case "planets":
		query = "mars moon"
	}
	return a.queryNasa(ctx, query, page, []contract.VideoFilterGroup{
		{
			ID:       nasaFilterTopic,
			Title:    "主题",
			Selected: topic,
			Options:  append([]contract.VideoFilterOption(nil), nasaTopics...),
			Primary:  true,
		},
	})
}

func (a *NasaVideoAPI) Search(ctx context.Context, query string, page int, _ map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	return a.queryNasa(ctx, query, page, nil)
}

func (a *NasaVideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.Search(ctx, tag, page, filters)
}

func (a *NasaVideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	metaURL := buildOrderedURL(a.meta.BaseURL+"/search", []queryParam{
		{key: "nasa_id", value: id},
		{key: "media_type", value: "video"},
	})
	body, err := a.client.Get(ctx, metaURL, netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	collection := asObject(root["collection"])
	var firstItem map[string]any
	if items := asArray(collection["items"]); len(items) > 0 {
		firstItem = asObject(items[0])
	}
	var data map[string]any
	if dataArr := asArray(firstItem["data"]); len(dataArr) > 0 {
		data = asObject(dataArr[0])
	}

	title := trimmedTextOf(data, "title")
	if title == "" {
		title = id
	}
	description := trimmedTextOf(data, "description")
	dateCreated := ""
	if rawDate := textOf(data, "date_created"); rawDate != "" {
		dateCreated, _, _ = strings.Cut(rawDate, "T")
	}
	center := strings.TrimSpace(textOf(data, "center"))
	cover := nasaPreviewCover(firstItem)

	collectionURL := strings.Replace(textOf(firstItem, "href"), "http://", "https://", 1)
	if strings.TrimSpace(collectionURL) == "" {
		collectionURL = "https://images-assets.nasa.gov/video/" + id + "/collection.json"
	}

	var mp4s []string
	if assetsBody, assetErr := a.client.Get(ctx, collectionURL, netx.WithAccept("application/json")); assetErr == nil {
		for _, el := range parseJSONArray(assetsBody) {
			if asset, ok := asText(el); ok {
				trimmed := strings.TrimSpace(asset)
				if strings.HasSuffix(strings.ToLower(trimmed), ".mp4") {
					mp4s = append(mp4s, trimmed)
				}
			}
		}
	}

	chosen := pickNasaMP4(mp4s)
	var playback *contract.VideoPlayback
	if chosen != "" {
		playback = &contract.VideoPlayback{
			URL: strings.Replace(chosen, "http://", "https://", 1),
		}
	}

	metadata := make([]contract.MetadataPair, 0, 2)
	if center != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "机构", Value: "NASA · " + center})
	} else {
		metadata = append(metadata, contract.MetadataPair{Key: "机构", Value: "NASA"})
	}
	if dateCreated != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "日期", Value: dateCreated})
	}

	return &contract.VideoSourceDetail{
		Source:      a.meta.ID,
		ID:          id,
		Title:       title,
		CoverURL:    cover,
		Description: description,
		Metadata:    metadata,
		Playback:    playback,
	}, nil
}

func (a *NasaVideoAPI) ResolveEpisode(_ context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return defaultResolveEpisode(a.meta, videoID, ep)
}

func (a *NasaVideoAPI) queryNasa(ctx context.Context, query string, page int, filterGroups []contract.VideoFilterGroup) (*contract.VideoSourcePage, error) {
	reqURL := buildOrderedURL(a.meta.BaseURL+"/search", []queryParam{
		{key: "media_type", value: "video"},
		{key: "q", value: query},
		{key: "page", value: strconv.Itoa(page)},
		{key: "page_size", value: strconv.Itoa(nasaPageSize)},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	collection := asObject(root["collection"])
	total, _ := asInt(asObject(collection["metadata"])["total_hits"])

	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(collection["items"]) {
		obj := asObject(el)
		if obj == nil {
			continue
		}
		dataArr := asArray(obj["data"])
		if len(dataArr) == 0 {
			continue
		}
		data := asObject(dataArr[0])
		if data == nil {
			continue
		}
		id := trimmedTextOf(data, "nasa_id")
		title := trimmedTextOf(data, "title")
		if id == "" || title == "" || seen[id] {
			continue
		}
		cover := nasaPreviewCover(obj)
		date := ""
		if rawDate := textOf(data, "date_created"); rawDate != "" {
			date, _, _ = strings.Cut(rawDate, "T")
		}
		center := strings.TrimSpace(textOf(data, "center"))
		var subParts []string
		if center != "" {
			subParts = append(subParts, center)
		}
		if date != "" {
			subParts = append(subParts, date)
		}
		seen[id] = true
		items = append(items, contract.VideoCardItem{
			ID:       id,
			Title:    title,
			CoverURL: cover,
			Subtitle: strings.Join(subParts, " · "),
		})
	}

	var nextPage *int
	if len(items) > 0 && page*nasaPageSize < total {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: filterGroups,
		CardAspect:   contract.AspectLandscape16x9,
	}, nil
}

func nasaPreviewCover(item map[string]any) string {
	for _, el := range asArray(item["links"]) {
		link := asObject(el)
		if link != nil && textOf(link, "rel") == "preview" {
			if href := textOf(link, "href"); href != "" {
				return strings.Replace(href, "http://", "https://", 1)
			}
		}
	}
	return ""
}

func pickNasaMP4(mp4s []string) string {
	for _, marker := range []string{"~medium", "~mobile", "~small"} {
		for _, u := range mp4s {
			if strings.Contains(strings.ToLower(u), marker) {
				return u
			}
		}
	}
	if len(mp4s) > 0 {
		return mp4s[0]
	}
	return ""
}
