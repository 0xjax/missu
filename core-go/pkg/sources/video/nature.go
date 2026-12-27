package video

import (
	"context"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const natureFilterTopic = "topic"

var natureTopics = []contract.VideoFilterOption{
	{ID: "", Title: "全部纪录片"},
	{ID: "自然", Title: "自然生态"},
	{ID: "星球", Title: "地球星球"},
	{ID: "动物", Title: "野生动物"},
	{ID: "海洋", Title: "海洋奇观"},
	{ID: "宇宙", Title: "宇宙探索"},
	{ID: "中国", Title: "人文中国"},
	{ID: "历史", Title: "历史文明"},
}

// NatureDocumentaryAPI 适配精选纪录片源（基于量子资源纪录片类目 `type_id=20`）。
type NatureDocumentaryAPI struct {
	meta       contract.VideoSourceMeta
	client     *netx.SourceHTTPClient
	docClassID string
	delegate   *MacCmsVideoAPI
}

// NewNatureDocumentaryAPI 创建精选纪录片源实例（默认 docClassID = "20"）。
func NewNatureDocumentaryAPI(meta contract.VideoSourceMeta, client *netx.SourceHTTPClient, docClassID string) *NatureDocumentaryAPI {
	if strings.TrimSpace(docClassID) == "" {
		docClassID = "20"
	}
	return &NatureDocumentaryAPI{
		meta:       meta,
		client:     client,
		docClassID: docClassID,
		delegate: NewMacCmsVideoAPI(meta, client, MacCmsOptions{
			AllowedClassIDs: []string{docClassID},
		}),
	}
}

func (a *NatureDocumentaryAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *NatureDocumentaryAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	topic := ""
	if filters != nil {
		if cand := filters[natureFilterTopic]; filterOptionExists(natureTopics, cand) {
			topic = cand
		}
	}

	params := []queryParam{
		{key: "ac", value: "detail"},
		{key: "pg", value: strconv.Itoa(page)},
	}
	if topic == "" {
		params = append(params, queryParam{key: "t", value: a.docClassID})
	} else {
		params = append(params, queryParam{key: "wd", value: topic})
	}
	reqURL := buildOrderedURL(a.meta.BaseURL, params)
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	pageCount := page
	if root != nil {
		if pc, ok := asInt(root["pagecount"]); ok {
			pageCount = pc
		}
	}

	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(root["list"]) {
		item := asObject(el)
		if item == nil {
			continue
		}
		typeID := trimmedTextOf(item, "type_id")
		typeName := trimmedTextOf(item, "type_name")
		if typeID != a.docClassID && !strings.Contains(typeName, "纪录") && !strings.Contains(typeName, "记录") {
			continue
		}
		id := trimmedTextOf(item, "vod_id")
		title := trimmedTextOf(item, "vod_name")
		if id == "" || title == "" || seen[id] {
			continue
		}
		cover := trimmedTextOf(item, "vod_pic")
		if !strings.HasPrefix(cover, "http") {
			cover = ""
		}
		badge := trimmedTextOf(item, "vod_remarks")

		var subParts []string
		if year := textOf(item, "vod_year"); strings.TrimSpace(year) != "" && year != "0" {
			subParts = append(subParts, year)
		}
		if area := textOf(item, "vod_area"); strings.TrimSpace(area) != "" {
			subParts = append(subParts, area)
		}
		subtitle := strings.Join(subParts, " · ")
		if subtitle == "" {
			subtitle = typeName
		}

		seen[id] = true
		items = append(items, contract.VideoCardItem{
			ID:       id,
			Title:    title,
			CoverURL: cover,
			Badge:    badge,
			Subtitle: subtitle,
		})
	}

	var nextPage *int
	if len(items) > 0 && page < pageCount {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:    items,
		NextPage: nextPage,
		FilterGroups: []contract.VideoFilterGroup{
			{
				ID:       natureFilterTopic,
				Title:    "主题",
				Selected: topic,
				Options:  append([]contract.VideoFilterOption(nil), natureTopics...),
				Primary:  true,
			},
		},
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *NatureDocumentaryAPI) Search(ctx context.Context, query string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.delegate.Search(ctx, query, page, filters)
}

func (a *NatureDocumentaryAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.delegate.SearchTag(ctx, tag, page, filters)
}

func (a *NatureDocumentaryAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	return a.delegate.GetDetail(ctx, id)
}

func (a *NatureDocumentaryAPI) ResolveEpisode(ctx context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return a.delegate.ResolveEpisode(ctx, videoID, ep)
}
