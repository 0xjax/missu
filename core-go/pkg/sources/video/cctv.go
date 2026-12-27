package video

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

const (
	cctvFilterColumn = "column"
	cctvPageSize     = 20
	cctvURLIDPrefix  = "url:"
	cctvReferer      = "https://tv.cctv.com/"
	cctvSearchRef    = "https://search.cctv.com/"
)

var (
	cctvGUIDRe    = regexp.MustCompile(`(?:guid|videoCenterId)\s*[:=]\s*["']([0-9a-fA-F]{32})["']`)
	cctvImgGUIDRe = regexp.MustCompile(`/([0-9a-fA-F]{32})-\d+\.`)

	cctvColumns = []contract.VideoFilterOption{
		{ID: "TOPC1451378967257534", Title: "动物世界"},
		{ID: "TOPC1451525103989666", Title: "人与自然"},
		{ID: "TOPC1554187056533820", Title: "秘境之眼"},
		{ID: "TOPC1451469288523874", Title: "人文地理"},
		{ID: "TOPC1451557421544786", Title: "地理·中国"},
		{ID: "TOPC1451469241240836", Title: "寰宇视野"},
		{ID: "TOPC1451469617360656", Title: "故事·中国"},
		{ID: "TOPC1451557893544236", Title: "探索·发现"},
		{ID: "TOPC1451557052519584", Title: "百家讲坛"},
		{ID: "TOPC1575253587571324", Title: "跟着书本去旅行"},
	}
)

// CctvVideoAPI 适配央视纪录与科教公开 JSON 源（CCTV-9 纪录 / CCTV-10 科教）。
type CctvVideoAPI struct {
	meta   contract.VideoSourceMeta
	client *netx.SourceHTTPClient
}

// NewCctvVideoAPI 创建央视纪录与科教视频源实例。
func NewCctvVideoAPI(client *netx.SourceHTTPClient) *CctvVideoAPI {
	return &CctvVideoAPI{
		meta:   mustMeta(contract.VideoSourceCCTVDoc),
		client: client,
	}
}

func (a *CctvVideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *CctvVideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	selectedColumn := cctvColumns[0].ID
	if filters != nil {
		if col := filters[cctvFilterColumn]; col != "" && filterOptionExists(cctvColumns, col) {
			selectedColumn = col
		}
	}

	reqURL := buildOrderedURL("https://api.cntv.cn/NewVideo/getVideoListByColumn", []queryParam{
		{key: "id", value: selectedColumn},
		{key: "n", value: strconv.Itoa(cctvPageSize)},
		{key: "sort", value: "desc"},
		{key: "p", value: strconv.Itoa(page)},
		{key: "mode", value: "0"},
		{key: "serviceId", value: "tvcctv"},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(cctvReferer), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	data := asObject(root["data"])
	total, _ := asInt(data["total"])

	columnName := ""
	for _, opt := range cctvColumns {
		if opt.ID == selectedColumn {
			columnName = opt.Title
			break
		}
	}

	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(data["list"]) {
		obj := asObject(el)
		if obj == nil {
			continue
		}
		guid := trimmedTextOf(obj, "guid")
		title := trimmedTextOf(obj, "title")
		if guid == "" || title == "" || seen[guid] {
			continue
		}
		image := trimmedTextOf(obj, "image")
		if !strings.HasPrefix(image, "http") {
			image = ""
		}
		duration := trimmedTextOf(obj, "length")
		seen[guid] = true
		items = append(items, contract.VideoCardItem{
			ID:       guid,
			Title:    title,
			CoverURL: image,
			Duration: duration,
			Subtitle: columnName,
		})
	}

	var nextPage *int
	if len(items) > 0 && page*cctvPageSize < total {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:    items,
		NextPage: nextPage,
		FilterGroups: []contract.VideoFilterGroup{
			{
				ID:       cctvFilterColumn,
				Title:    "栏目",
				Selected: selectedColumn,
				Options:  append([]contract.VideoFilterOption(nil), cctvColumns...),
				Primary:  true,
			},
		},
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *CctvVideoAPI) Search(ctx context.Context, query string, page int, _ map[string]string) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	reqURL := buildOrderedURL("https://search.cctv.com/ifsearch.php", []queryParam{
		{key: "page", value: strconv.Itoa(page)},
		{key: "qtext", value: query},
		{key: "sort", value: "relevance"},
		{key: "pageSize", value: strconv.Itoa(cctvPageSize)},
		{key: "type", value: "video"},
		{key: "vtime", value: "-1"},
		{key: "datepid", value: "1"},
		{key: "channel", value: ""},
		{key: "pageflag", value: "0"},
		{key: "qtext_str", value: query},
	})
	body, err := a.client.Get(ctx, reqURL, netx.WithReferer(cctvSearchRef), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)

	seen := make(map[string]bool)
	items := make([]contract.VideoCardItem, 0)
	for _, el := range asArray(root["list"]) {
		obj := asObject(el)
		if obj == nil {
			continue
		}
		link := trimmedTextOf(obj, "urllink")
		rawTitle := textOf(obj, "all_title")
		if rawTitle == "" {
			rawTitle = textOf(obj, "title")
		}
		if rawTitle == "" {
			continue
		}
		title := htmlToText(rawTitle)
		if title == "" || !strings.HasPrefix(link, "http") {
			continue
		}
		image := trimmedTextOf(obj, "imglink")
		if !strings.HasPrefix(image, "http") {
			image = ""
		}
		duration := ""
		if sec, ok := asInt(obj["durations"]); ok && sec > 0 {
			duration = formatMinuteSecond(sec)
		}
		channel := trimmedTextOf(obj, "channel")
		itemID := cctvURLIDPrefix + link
		if image != "" {
			if m := cctvImgGUIDRe.FindStringSubmatch(image); len(m) >= 2 {
				itemID = m[1]
			}
		}
		if seen[itemID] {
			continue
		}
		seen[itemID] = true
		items = append(items, contract.VideoCardItem{
			ID:       itemID,
			Title:    title,
			CoverURL: image,
			Duration: duration,
			Subtitle: channel,
		})
	}

	var nextPage *int
	if len(items) >= cctvPageSize {
		nextPage = nextPagePtr(page + 1)
	}
	return &contract.VideoSourcePage{
		Items:      items,
		NextPage:   nextPage,
		CardAspect: contract.AspectLandscape16x9,
	}, nil
}

func (a *CctvVideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.Search(ctx, tag, page, filters)
}

func (a *CctvVideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	guid := id
	if strings.HasPrefix(id, cctvURLIDPrefix) {
		resolved, err := a.resolveGUIDFromPage(ctx, strings.TrimPrefix(id, cctvURLIDPrefix))
		if err != nil {
			return nil, err
		}
		guid = resolved
	}

	infoURL := buildOrderedURL("https://vdn.apps.cntv.cn/api/getHttpVideoInfo.do", []queryParam{
		{key: "pid", value: guid},
	})
	body, err := a.client.Get(ctx, infoURL, netx.WithReferer(cctvReferer), netx.WithAccept("application/json"))
	if err != nil {
		return nil, err
	}
	root := parseJSONObject(body)
	if root == nil {
		return nil, contract.NewParseEmptyError(string(a.meta.ID), fmt.Sprintf("unable to resolve CCTV video info for %s", guid))
	}

	title := trimmedTextOf(root, "title")
	if title == "" {
		title = guid
	}
	hlsURL := trimmedTextOf(root, "hls_url")
	if !strings.HasPrefix(hlsURL, "http") {
		hlsURL = ""
	}

	videoObj := asObject(root["video"])
	chapters := asArray(videoObj["chapters4"])
	if len(chapters) == 0 {
		chapters = asArray(videoObj["chapters2"])
	}
	if len(chapters) == 0 {
		chapters = asArray(videoObj["chapters"])
	}
	var firstChapter map[string]any
	if len(chapters) > 0 {
		firstChapter = asObject(chapters[0])
	}
	cover := trimmedTextOf(firstChapter, "image")
	if !strings.HasPrefix(cover, "http") {
		cover = ""
	}
	fallbackMP4 := trimmedTextOf(firstChapter, "url")
	if !strings.HasPrefix(fallbackMP4, "http") {
		fallbackMP4 = ""
	}
	streamURL := hlsURL
	if streamURL == "" {
		streamURL = fallbackMP4
	}

	metadata := make([]contract.MetadataPair, 0, 3)
	if v := textOf(root, "play_channel"); strings.TrimSpace(v) != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "频道", Value: v})
	}
	if v := textOf(root, "f_pgmtime"); strings.TrimSpace(v) != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "播出时间", Value: v})
	}
	if v := textOf(root, "tag"); strings.TrimSpace(v) != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "标签", Value: v})
	}

	var playback *contract.VideoPlayback
	if streamURL != "" {
		playback = &contract.VideoPlayback{URL: streamURL, Referer: cctvReferer}
	}

	return &contract.VideoSourceDetail{
		Source:   a.meta.ID,
		ID:       id,
		Title:    title,
		CoverURL: cover,
		Metadata: metadata,
		Playback: playback,
	}, nil
}

func (a *CctvVideoAPI) ResolveEpisode(_ context.Context, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	return defaultResolveEpisode(a.meta, videoID, ep)
}

func (a *CctvVideoAPI) resolveGUIDFromPage(ctx context.Context, pageURL string) (string, error) {
	rawHTML, err := a.client.Get(ctx, pageURL, netx.WithReferer(cctvReferer))
	if err != nil {
		return "", err
	}
	m := cctvGUIDRe.FindStringSubmatch(rawHTML)
	if len(m) < 2 {
		return "", contract.NewParseEmptyError(string(a.meta.ID), fmt.Sprintf("unable to locate CCTV video guid in %s", pageURL))
	}
	return m[1], nil
}
