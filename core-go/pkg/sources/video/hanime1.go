package video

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

const (
	hanime1FilterGenre    = "genre"
	hanime1FilterSort     = "sort"
	hanime1FilterDuration = "duration"
)

var (
	hanime1WatchIDRe        = regexp.MustCompile(`watch\?v=(\d+)`)
	hanime1MP4FallbackRe    = regexp.MustCompile(`https://[^"'\s]+\.mp4[^"'\s]*`)
	hanime1TagCountSuffixRe = regexp.MustCompile(`\s*\(\d+\)\s*$`)
	hanime1ReleaseDateRe    = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	hanime1ViewsRe          = regexp.MustCompile(`觀看次數[：:]\s*([^\s]+)`)
	hanime1DurationRe       = regexp.MustCompile(`\b\d{1,2}:\d{2}(?::\d{2})?\b`)

	hanime1Genres = []contract.VideoFilterOption{
		{ID: "裏番", Title: "裏番"},
		{ID: "泡麵番", Title: "泡麵番"},
		{ID: "Motion Anime", Title: "Motion Anime"},
		{ID: "3DCG", Title: "3DCG"},
		{ID: "2.5D", Title: "2.5D"},
		{ID: "2D動畫", Title: "2D動畫"},
		{ID: "AI生成", Title: "AI生成"},
		{ID: "MMD", Title: "MMD"},
		{ID: "Cosplay", Title: "Cosplay"},
		{ID: "新番預告", Title: "新番預告"},
		{ID: "全部", Title: "全部"},
	}

	// 标签与关键词搜索页默认不限定分类，将「全部」置首。
	hanime1SearchGenres = append(
		[]contract.VideoFilterOption{hanime1Genres[len(hanime1Genres)-1]},
		hanime1Genres[:len(hanime1Genres)-1]...,
	)

	hanime1Sorts = []contract.VideoFilterOption{
		{ID: "最新上市", Title: "最新上市"},
		{ID: "最新上傳", Title: "最新上傳"},
		{ID: "本日排行", Title: "本日排行"},
		{ID: "本週排行", Title: "本週排行"},
		{ID: "本月排行", Title: "本月排行"},
		{ID: "觀看次數", Title: "觀看次數"},
		{ID: "讚好比例", Title: "讚好比例"},
		{ID: "時長最長", Title: "時長最長"},
		{ID: "他們在看", Title: "他們在看"},
	}

	hanime1Durations = []contract.VideoFilterOption{
		{ID: "", Title: "全部"},
		{ID: "1 分鐘 +", Title: "1 分鐘 +"},
		{ID: "5 分鐘 +", Title: "5 分鐘 +"},
		{ID: "10 分鐘 +", Title: "10 分鐘 +"},
		{ID: "20 分鐘 +", Title: "20 分鐘 +"},
		{ID: "30 分鐘 +", Title: "30 分鐘 +"},
		{ID: "60 分鐘 +", Title: "60 分鐘 +"},
		{ID: "0 - 10 分鐘", Title: "0 - 10 分鐘"},
		{ID: "0 - 20 分鐘", Title: "0 - 20 分鐘"},
	}
)

// Hanime1ParsedList 表示 Hanime1 列表页解析结果（供离线单测与内部共用）。
type Hanime1ParsedList struct {
	Items      []contract.VideoCardItem
	NextPage   *int
	CardAspect contract.VideoCardAspect
}

// Hanime1VideoAPI 适配 Hanime1 HTML 视频源。
// NOTE: 站点无公开 JSON 接口，列表、筛选、标签与详情均消费服务端直出 HTML。
type Hanime1VideoAPI struct {
	meta   contract.VideoSourceMeta
	client *netx.SourceHTTPClient
}

// NewHanime1VideoAPI 创建 Hanime1 视频源实例。
func NewHanime1VideoAPI(client *netx.SourceHTTPClient) *Hanime1VideoAPI {
	return &Hanime1VideoAPI{
		meta:   mustMeta(contract.VideoSourceHanime1),
		client: client,
	}
}

func (a *Hanime1VideoAPI) Meta() contract.VideoSourceMeta { return a.meta }

func (a *Hanime1VideoAPI) GetVideos(ctx context.Context, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.fetchSearchPage(ctx, page, filters, "裏番", hanime1Genres, "", "")
}

func (a *Hanime1VideoAPI) Search(ctx context.Context, query string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.fetchSearchPage(ctx, page, filters, "全部", hanime1SearchGenres, query, "")
}

func (a *Hanime1VideoAPI) SearchTag(ctx context.Context, tag string, page int, filters map[string]string) (*contract.VideoSourcePage, error) {
	return a.fetchSearchPage(ctx, page, filters, "全部", hanime1SearchGenres, "", normalizeHanime1Tag(tag))
}

func (a *Hanime1VideoAPI) GetDetail(ctx context.Context, id string) (*contract.VideoSourceDetail, error) {
	watchURL := a.meta.BaseURL + "/watch?v=" + id
	rawHTML, err := a.client.Get(ctx, watchURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	return a.ParseDetailHTML(rawHTML, watchURL, id), nil
}

func (a *Hanime1VideoAPI) ResolveEpisode(ctx context.Context, _ string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	detail, err := a.GetDetail(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	if detail.Playback == nil {
		return nil, &contract.APIError{
			Code:      contract.ErrNotFound,
			Source:    string(a.meta.ID),
			Detail:    fmt.Sprintf("missing playback URL for %s:%s", a.meta.ID, ep.ID),
			Retryable: false,
		}
	}
	return detail.Playback, nil
}

func (a *Hanime1VideoAPI) fetchSearchPage(
	ctx context.Context,
	page int,
	filters map[string]string,
	defaultGenre string,
	genresOrder []contract.VideoFilterOption,
	query string,
	tag string,
) (*contract.VideoSourcePage, error) {
	if page <= 0 {
		page = 1
	}
	genre := defaultGenre
	sortVal := "最新上市"
	duration := ""
	if filters != nil {
		if g := filters[hanime1FilterGenre]; g != "" && filterOptionExists(hanime1Genres, g) {
			genre = g
		}
		if s := filters[hanime1FilterSort]; s != "" && filterOptionExists(hanime1Sorts, s) {
			sortVal = s
		}
		if d := filters[hanime1FilterDuration]; d != "" && filterOptionExists(hanime1Durations, d) {
			duration = d
		}
	}

	reqURL := a.BuildSearchURL(page, genre, sortVal, duration, query, tag)
	rawHTML, err := a.client.Get(ctx, reqURL, netx.WithReferer(a.meta.BaseURL))
	if err != nil {
		return nil, err
	}
	parsed := a.ParseListHTML(rawHTML, reqURL, page)

	return &contract.VideoSourcePage{
		Items:    parsed.Items,
		NextPage: parsed.NextPage,
		FilterGroups: []contract.VideoFilterGroup{
			{
				ID:       hanime1FilterGenre,
				Title:    "genre",
				Selected: genre,
				Options:  append([]contract.VideoFilterOption(nil), genresOrder...),
				Primary:  true,
			},
			{
				ID:       hanime1FilterSort,
				Title:    "sort",
				Selected: sortVal,
				Options:  append([]contract.VideoFilterOption(nil), hanime1Sorts...),
				Primary:  false,
			},
			{
				ID:       hanime1FilterDuration,
				Title:    "duration",
				Selected: duration,
				Options:  append([]contract.VideoFilterOption(nil), hanime1Durations...),
				Primary:  false,
			},
		},
		CardAspect: parsed.CardAspect,
	}, nil
}

// BuildSearchURL 构造 Hanime1 `/search` URL（保持与 OkHttp 一致的参数顺序与 `%20` 编码）。
func (a *Hanime1VideoAPI) BuildSearchURL(page int, genre, sortVal, duration, query, tag string) string {
	params := make([]queryParam, 0, 6)
	if query != "" {
		params = append(params, queryParam{key: "query", value: query})
	}
	if tag != "" {
		params = append(params, queryParam{key: "tags[]", value: tag})
	}
	params = append(params, queryParam{key: "genre", value: genre})
	params = append(params, queryParam{key: "sort", value: sortVal})
	if duration != "" {
		params = append(params, queryParam{key: "duration", value: duration})
	}
	if page > 1 {
		params = append(params, queryParam{key: "page", value: strconv.Itoa(page)})
	}
	return buildOrderedURL(a.meta.BaseURL+"/search", params)
}

// ParseListHTML 解析 Hanime1 搜索/列表页 HTML，识别竖版 2:3 封面与横版 16:9 卡片及分页信号。
func (a *Hanime1VideoAPI) ParseListHTML(rawHTML, baseURL string, page int) Hanime1ParsedList {
	doc, err := htmlx.ParseHTML(rawHTML, baseURL)
	if err != nil {
		return Hanime1ParsedList{
			Items:      []contract.VideoCardItem{},
			CardAspect: contract.AspectLandscape16x9,
		}
	}
	items := a.parseCards(doc)
	nextSel := fmt.Sprintf("a[rel='next'], .pagination a[href*='page=%d']", page+1)
	hasNext := doc.Find(nextSel).Length() > 0

	aspect := contract.AspectLandscape16x9
	if doc.Find(".home-rows-videos-div").Length() > 0 {
		aspect = contract.AspectPoster2x3
	}

	var nextPage *int
	if len(items) > 0 && hasNext {
		nextPage = nextPagePtr(page + 1)
	}
	return Hanime1ParsedList{
		Items:      items,
		NextPage:   nextPage,
		CardAspect: aspect,
	}
}

// ParseDetailHTML 解析 Hanime1 `/watch?v={id}` 详情页（多画质 MP4、发布方、简介、标签与正序选集）。
func (a *Hanime1VideoAPI) ParseDetailHTML(rawHTML, watchURL, id string) *contract.VideoSourceDetail {
	doc, err := htmlx.ParseHTML(rawHTML, watchURL)
	if err != nil {
		return &contract.VideoSourceDetail{
			Source: a.meta.ID,
			ID:     id,
			Title:  id,
		}
	}

	titleEl := doc.Find("h3#shareBtn-title, h1, meta[property='og:title']").First()
	title := id
	if titleEl.Length() > 0 {
		var raw string
		if strings.EqualFold(goquery.NodeName(titleEl), "meta") {
			raw, _ = titleEl.Attr("content")
		} else {
			raw = htmlx.CleanText(titleEl)
		}
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			title = trimmed
		}
	}

	cover := ""
	if poster, ok := doc.Find("video#player").First().Attr("poster"); ok && strings.HasPrefix(poster, "http") {
		cover = poster
	} else if ogImg, ok := doc.Find("meta[property='og:image']").First().Attr("content"); ok && strings.HasPrefix(ogImg, "http") {
		cover = ogImg
	}

	description := ""
	descEl := doc.Find(".video-description-panel .video-caption-text, .video-description-panel .caption, meta[property='og:description']").First()
	if descEl.Length() > 0 {
		var raw string
		if strings.EqualFold(goquery.NodeName(descEl), "meta") {
			raw, _ = descEl.Attr("content")
		} else {
			raw = htmlx.CleanText(descEl)
		}
		description = strings.TrimSpace(raw)
	}

	publisher := htmlx.CleanText(doc.Find("a#video-artist-name").First())
	statsText := htmlx.CleanText(doc.Find(".video-description-panel .hidden-xs").First())
	releaseDate := hanime1ReleaseDateRe.FindString(statsText)
	views := ""
	if vm := hanime1ViewsRe.FindStringSubmatch(statsText); len(vm) >= 2 {
		views = strings.TrimSpace(vm[1])
	}

	type videoSrc struct {
		url  string
		size int
	}
	rawSources := make([]videoSrc, 0)
	doc.Find("video source[src]").Each(func(_ int, el *goquery.Selection) {
		src := strings.TrimSpace(attrOrEmpty(el, "src"))
		if !strings.HasPrefix(src, "http") {
			return
		}
		size, _ := strconv.Atoi(strings.TrimSpace(attrOrEmpty(el, "size")))
		rawSources = append(rawSources, videoSrc{url: src, size: size})
	})
	sort.SliceStable(rawSources, func(i, j int) bool {
		return rawSources[i].size > rawSources[j].size
	})

	dedupSources := make([]videoSrc, 0, len(rawSources))
	seenSrcKey := make(map[string]bool)
	for _, s := range rawSources {
		key := s.url
		if s.size > 0 {
			key = fmt.Sprintf("%dp", s.size)
		}
		if seenSrcKey[key] {
			continue
		}
		seenSrcKey[key] = true
		dedupSources = append(dedupSources, s)
	}

	qualities := make([]contract.VideoQualityOption, 0, len(dedupSources))
	for _, s := range dedupSources {
		if s.size > 0 {
			qualities = append(qualities, contract.VideoQualityOption{
				Label: fmt.Sprintf("%dp", s.size),
				URL:   s.url,
			})
		}
	}

	streamURL := ""
	if len(dedupSources) > 0 {
		streamURL = dedupSources[0].url
	} else {
		streamURL = hanime1MP4FallbackRe.FindString(rawHTML)
	}

	seenTags := make(map[string]bool)
	tags := make([]string, 0, 15)
	doc.Find("a.single-video-tag, .single-video-tag a").EachWithBreak(func(_ int, el *goquery.Selection) bool {
		tag := normalizeHanime1Tag(htmlx.CleanText(el))
		if tag == "" || seenTags[tag] {
			return true
		}
		seenTags[tag] = true
		tags = append(tags, tag)
		return len(tags) < 15
	})

	episodes := parseHanime1PlaylistEpisodes(doc)
	duration := parseHanime1PlaylistDuration(doc, id)

	metadata := make([]contract.MetadataPair, 0, 4)
	if len(qualities) > 0 {
		labels := make([]string, len(qualities))
		for i, q := range qualities {
			labels[i] = q.Label
		}
		metadata = append(metadata, contract.MetadataPair{Key: "quality", Value: strings.Join(labels, " / ")})
	}
	if releaseDate != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "release_date", Value: releaseDate})
	}
	if views != "" {
		metadata = append(metadata, contract.MetadataPair{Key: "views", Value: views})
	}
	metadata = append(metadata, contract.MetadataPair{Key: "source", Value: "Hanime1"})

	var playback *contract.VideoPlayback
	if streamURL != "" {
		playback = &contract.VideoPlayback{
			URL:       streamURL,
			Referer:   watchURL,
			Qualities: qualities,
		}
	}

	return &contract.VideoSourceDetail{
		Source:       a.meta.ID,
		ID:           id,
		Title:        title,
		CoverURL:     cover,
		CoverReferer: a.meta.BaseURL,
		Duration:     duration,
		Publisher:    publisher,
		Description:  description,
		Tags:         tags,
		Metadata:     metadata,
		Episodes:     episodes,
		Playback:     playback,
	}
}

func parseHanime1PlaylistEpisodes(doc *goquery.Document) []contract.VideoEpisode {
	seen := make(map[string]bool)
	ordered := make([]contract.VideoEpisode, 0)
	doc.Find(".video-playlist-wrapper .video-title a[href*='/watch?v=']").Each(func(_ int, link *goquery.Selection) {
		href := htmlx.AbsURLFromDoc(doc, link, "href")
		if href == "" {
			href = attrOrEmpty(link, "href")
		}
		m := hanime1WatchIDRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		epID := m[1]
		epTitle := htmlx.CleanText(link)
		if epTitle == "" || seen[epID] {
			return
		}
		seen[epID] = true
		ordered = append(ordered, contract.VideoEpisode{
			ID:                epID,
			Title:             epTitle,
			IsStandaloneVideo: true,
		})
	})
	// NOTE: 原站播放清单按最新集倒序排列，仅多集时反转为正序便于连看。
	if len(ordered) <= 1 {
		return nil
	}
	for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
		ordered[i], ordered[j] = ordered[j], ordered[i]
	}
	return ordered
}

func parseHanime1PlaylistDuration(doc *goquery.Document, currentID string) string {
	duration := ""
	doc.Find(".video-playlist-wrapper .thumb-container a[href*='/watch?v=']").EachWithBreak(func(_ int, link *goquery.Selection) bool {
		href := htmlx.AbsURLFromDoc(doc, link, "href")
		if href == "" {
			href = attrOrEmpty(link, "href")
		}
		m := hanime1WatchIDRe.FindStringSubmatch(href)
		if len(m) < 2 || m[1] != currentID {
			return true
		}
		if explicit := htmlx.CleanText(link.Find(".duration").First()); explicit != "" {
			duration = explicit
			return false
		}
		if matched := hanime1DurationRe.FindString(htmlx.CleanText(link)); matched != "" {
			duration = matched
			return false
		}
		return true
	})
	return duration
}

func (a *Hanime1VideoAPI) parseCards(doc *goquery.Document) []contract.VideoCardItem {
	byID := make(map[string]contract.VideoCardItem)
	order := make([]string, 0)

	doc.Find("a[href*='/watch?v=']").Each(func(_ int, link *goquery.Selection) {
		href := htmlx.AbsURLFromDoc(doc, link, "href")
		if href == "" {
			href = attrOrEmpty(link, "href")
		}
		m := hanime1WatchIDRe.FindStringSubmatch(href)
		if len(m) < 2 {
			return
		}
		id := m[1]

		container := link.Closest(".video-item-container, .home-rows-videos-div, .card-mobile-panel, .col-xs-6")
		if container.Length() == 0 {
			container = link
		}

		title := htmlx.CleanText(container.Find(".home-rows-videos-title, .title, .card-mobile-title").First())
		if title == "" {
			title = strings.TrimSpace(attrOrEmpty(link, "title"))
		}
		if title == "" {
			title = htmlx.CleanText(link)
		}
		if title == "" {
			return
		}

		img := container.Find("img.main-thumb").First()
		if img.Length() == 0 {
			var fallback *goquery.Selection
			container.Find("img").Each(func(_ int, el *goquery.Selection) {
				src := attrOrEmpty(el, "src")
				if src == "" {
					src = attrOrEmpty(el, "data-src")
				}
				if strings.HasPrefix(src, "http") && !strings.Contains(strings.ToLower(src), "background") {
					fallback = el
				}
			})
			if fallback != nil {
				img = fallback
			} else {
				img = container.Find("img").First()
			}
		}

		cover := ""
		if img.Length() > 0 {
			raw := attrOrEmpty(img, "data-src")
			if raw == "" {
				raw = attrOrEmpty(img, "src")
			}
			if strings.HasPrefix(raw, "http") {
				cover = raw
			}
		}

		duration := htmlx.CleanText(container.Find(".duration, .card-mobile-duration").First())
		subtitle := htmlx.CleanText(container.Find(".subtitle a").First())

		existing, exists := byID[id]
		if !exists {
			order = append(order, id)
		}
		if !exists || (existing.CoverURL == "" && cover != "") {
			mergedCover := cover
			if mergedCover == "" {
				mergedCover = existing.CoverURL
			}
			mergedDur := duration
			if mergedDur == "" {
				mergedDur = existing.Duration
			}
			mergedSub := subtitle
			if mergedSub == "" {
				mergedSub = existing.Subtitle
			}
			byID[id] = contract.VideoCardItem{
				ID:           id,
				Title:        title,
				CoverURL:     mergedCover,
				CoverReferer: a.meta.BaseURL,
				Duration:     mergedDur,
				Subtitle:     mergedSub,
			}
		}
	})

	items := make([]contract.VideoCardItem, 0, len(order))
	for _, id := range order {
		items = append(items, byID[id])
	}
	return items
}

func normalizeHanime1Tag(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\u00a0", " "))
	return strings.TrimSpace(hanime1TagCountSuffixRe.ReplaceAllString(s, ""))
}

func attrOrEmpty(sel *goquery.Selection, name string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	v, _ := sel.Attr(name)
	return v
}
