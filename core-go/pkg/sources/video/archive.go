package video

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	archiveFilterCollection = "collection"
	archivePageSize         = 20
)

var archiveCollections = []contract.VideoFilterOption{
	{ID: "wildlife_nature", Title: "自然野生动物"},
	{ID: "documentaries", Title: "纪录片"},
	{ID: "mit_ocw", Title: "MIT 公开课"},
	{ID: "nasa", Title: "NASA 影像"},
	{ID: "prelinger", Title: "历史档案"},
	{ID: "classic_films", Title: "公版经典"},
}

// ArchiveVideoAPI 适配 Internet Archive 公开影像与公开课 JSON 源。
type ArchiveVideoAPI struct {
	meta   contract.VideoSourceMeta
	client *netx.SourceHTTPClient
}

// NewArchiveVideoAPI 创建 Internet Archive 视频源实例。
func NewArchiveVideoAPI(client *netx.SourceHTTPClient) *ArchiveVideoAPI {
	return &ArchiveVideoAPI{
		meta:   mustMeta(contract.VideoSourceArchiveDoc),
		client: client,
	}
}

func (a *ArchiveVideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *ArchiveVideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	selected := archiveCollections[0].ID
	if filters != nil {
		if cand := filters[archiveFilterCollection]; cand != "" && filterOptionExists(archiveCollections, cand) {
			selected = cand
		}
	}
	query := "mediatype:movies AND subject:documentary"
	switch selected {
	case "wildlife_nature":
		query = "mediatype:movies AND (subject:wildlife OR subject:nature OR subject:animals)"
	case "mit_ocw":
		query = `mediatype:movies AND (collection:mit_ocw OR creator:"MIT OpenCourseWare")`
	case "nasa":
		query = "mediatype:movies AND collection:nasa"
	case "prelinger":
		query = "mediatype:movies AND collection:prelinger"
	case "classic_films":
		query = "mediatype:movies AND collection:feature_films"
	}
	return a.queryArchive(ctx, query, page, []contract.VideoFilterGroup{
		{
			ID:       archiveFilterCollection,
			Title:    "馆藏",
			Selected: selected,
			Options:  append([]contract.VideoFilterOption(nil), archiveCollections...),
			Primary:  true,
		},
	})
}

func (a *ArchiveVideoAPI) Search(ctx context.Context, query string, page int, _ map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	escaped := strings.TrimSpace(strings.ReplaceAll(query, `"`, ""))
	return a.queryArchive(ctx, fmt.Sprintf("mediatype:movies AND (%s)", escaped), page, nil)
}

func (a *ArchiveVideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.Search(ctx, tag, page, filters)
}

func (a *ArchiveVideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	reqURL := a.meta.BaseURL + "/metadata/" + id
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	if root == nil {
		return nil, contract.NewParseEmptyError(string(a.meta.ID), fmt.Sprintf("unable to load archive.org metadata for %s", id))
	}
	meta := asObject(root["metadata"])
	title := trimmedTextOf(meta, "title")
	if title == "" {
		title = id
	}
	rawDesc := firstTextOrArrayFirst(meta["description"])
	description := ""
	if strings.TrimSpace(rawDesc) != "" {
		description = htmlToText(rawDesc)
	}
	creator := strings.TrimSpace(firstTextOrArrayFirst(meta["creator"]))
	year := strings.TrimSpace(textOf(meta, "year"))
	if year == "" {
		year = strings.TrimSpace(textOf(meta, "date"))
	}

	metadata := make([]contract.MetadataPair, 0, 3)
	if creator != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "出品", Value: creator})
	}
	if year != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "年代", Value: year})
	}
	metadata = append(metadata, contract.MetadataPair{Key: "馆藏", Value: "Internet Archive"})

	type mp4File struct {
		name       string
		size       int64
		sourceType string
	}
	mp4Files := make([]mp4File, 0)
	for _, el := range asArray(root["files"]) {
		fileObj := asObject(el)
		if fileObj == nil {
			continue
		}
		name := trimmedTextOf(fileObj, "name")
		if !strings.HasSuffix(strings.ToLower(name), ".mp4") {
			continue
		}
		size, _ := asInt64(fileObj["size"])
		sourceType := textOf(fileObj, "source")
		mp4Files = append(mp4Files, mp4File{name: name, size: size, sourceType: sourceType})
	}

	// 优先选择 derivative H.264 mp4 并按体积降序（兼顾兼容性与清晰度）。
	sort.SliceStable(mp4Files, func(i, j int) bool {
		di := mp4Files[i].sourceType == "derivative"
		dj := mp4Files[j].sourceType == "derivative"
		if di != dj {
			return di && !dj
		}
		return mp4Files[i].size > mp4Files[j].size
	})

	var playback *contract.VideoPlayback
	if len(mp4Files) > 0 {
		playbackURL := appendPathSegments(a.meta.BaseURL+"/download/"+id, mp4Files[0].name)
		playback = &contract.VideoPlayback{URL: playbackURL}
	}

	return &contract.VideoSourceDetail{
		Source:      a.meta.ID,
		ID:          id,
		Title:       title,
		CoverURL:    a.meta.BaseURL + "/services/img/" + id,
		Description: description,
		Metadata:    metadata,
		Playback:    playback,
	}, nil
}

func (a *ArchiveVideoAPI) ResolveEpisode(_ context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return defaultResolveEpisode(a.meta, videoID, ep)
}

func (a *ArchiveVideoAPI) queryArchive(ctx context.Context, query string, page int, filterGroups []contract.VideoFilterGroup) (*contract.VideoSourcePage, error) {
	reqURL := buildOrderedURL(a.meta.BaseURL+"/advancedsearch.php", []queryParam{
		{key: "q", value: query},
		{key: "fl[]", value: "identifier"},
		{key: "fl[]", value: "title"},
		{key: "fl[]", value: "creator"},
		{key: "fl[]", value: "year"},
		{key: "sort[]", value: "downloads desc"},
		{key: "rows", value: strconv.Itoa(archivePageSize)},
		{key: "page", value: strconv.Itoa(page)},
		{key: "output", value: "json"},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	response := asObject(root["response"])
	numFound, _ := asInt(response["numFound"])

	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(response["docs"]) {
		doc := asObject(el)
		if doc == nil {
			continue
		}
		id := trimmedTextOf(doc, "identifier")
		title := trimmedTextOf(doc, "title")
		if id == "" || title == "" || seen[id] {
			continue
		}
		creator := strings.TrimSpace(firstTextOrArrayFirst(doc["creator"]))
		year := trimmedTextOf(doc, "year")
		var subParts []string
		if creator != "" {
			subParts = append(subParts, creator)
		}
		if year != "" {
			subParts = append(subParts, year)
		}
		seen[id] = true
		items = append(items, contract.VideoCardItem{
			ID:       id,
			Title:    title,
			CoverURL: a.meta.BaseURL + "/services/img/" + id,
			Subtitle: strings.Join(subParts, " · "),
		})
	}

	var nextPage *int
	if len(items) > 0 && page*archivePageSize < numFound {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:        items,
		NextPage:     nextPage,
		FilterGroups: filterGroups,
		CardAspect:   contract.AspectLandscape16x9,
	}, nil
}

func firstTextOrArrayFirst(v any) string {
	if s, ok := asText(v); ok {
		return s
	}
	if arr := asArray(v); len(arr) > 0 {
		if s, ok := asText(arr[0]); ok {
			return s
		}
	}
	return ""
}
