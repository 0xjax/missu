package video

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func mockSourceClient(fn func(*http.Request) (int, string)) *netx.SourceHTTPClient {
	hc := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			code, body := fn(req)
			return &http.Response{
				StatusCode: code,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}),
	}
	return netx.NewSourceHTTPClient(netx.SourceClientOptions{HTTPClient: hc})
}

func TestHanime1Parity(t *testing.T) {
	api := NewHanime1VideoAPI(netx.NewSourceHTTPClient(netx.SourceClientOptions{}))

	// 1. 竖版 2:3 封面列表 + 广告过滤 + 分页
	posterHTML := `
		<html><body>
		  <div class="home-rows-videos-wrapper">
		    <a href="https://ads.example.com/promo">
		      <div class="home-rows-videos-div"><img src="https://vdownload.hembed.com/image/icon/ad.jpg"></div>
		    </a>
		    <a href="https://hanime1.me/watch?v=409202">
		      <div class="home-rows-videos-div search-videos">
		        <div class="video-card-inner">
		          <img loading="lazy" src="https://vdownload.hembed.com/image/cover/409202.jpg?secure=abc">
		          <div class="home-rows-videos-title">個性認真的你與令人沉溺的身體</div>
		        </div>
		      </div>
		    </a>
		    <a href="https://hanime1.me/watch?v=409205">
		      <div class="home-rows-videos-div search-videos">
		        <div class="video-card-inner">
		          <img loading="lazy" src="https://vdownload.hembed.com/image/cover/409205.jpg?secure=def">
		          <div class="home-rows-videos-title">NTR騎士 2</div>
		        </div>
		      </div>
		    </a>
		  </div>
		  <ul class="pagination"><a rel="next" href="/search?genre=%E8%A3%8F%E7%95%AA&page=2">›</a></ul>
		</body></html>`

	parsed := api.ParseListHTML(posterHTML, "https://hanime1.me/search?genre=%E8%A3%8F%E7%95%AA", 1)
	if parsed.CardAspect != contract.AspectPoster2x3 {
		t.Fatalf("aspect = %q, want POSTER_2_3", parsed.CardAspect)
	}
	if parsed.NextPage == nil || *parsed.NextPage != 2 {
		t.Fatalf("nextPage = %v, want 2", parsed.NextPage)
	}
	if len(parsed.Items) != 2 || parsed.Items[0].ID != "409202" ||
		parsed.Items[0].Title != "個性認真的你與令人沉溺的身體" ||
		parsed.Items[0].CoverURL != "https://vdownload.hembed.com/image/cover/409202.jpg?secure=abc" ||
		parsed.Items[1].ID != "409205" {
		t.Fatalf("unexpected poster items: %+v", parsed.Items)
	}

	// 2. 横版 16:9 卡片 + 时长 + 发布方副标题
	horizontalHTML := `
		<html><body>
		  <div title="Remielle&amp;Eldreda01 1440p" class="video-item-container">
		    <div class="horizontal-card">
		      <a href="https://hanime1.me/watch?v=409913" class="video-link">
		        <div class="thumb-container">
		          <img class="main-thumb" src="https://vdownload.hembed.com/image/thumbnail/409913l.jpg?secure=xyz" loading="lazy">
		          <div class="duration">03:01</div>
		        </div>
		        <div class="title">Remielle&amp;Eldreda01 1440p</div>
		      </a>
		      <div class="subtitle">
		        <a href="https://hanime1.me/search?query=lmsk">lmsk</a>
		        <span class="subtitle-time">&nbsp;• 3小時前</span>
		      </div>
		    </div>
		  </div>
		</body></html>`

	hParsed := api.ParseListHTML(horizontalHTML, "https://hanime1.me/search?genre=3DCG", 1)
	if hParsed.CardAspect != contract.AspectLandscape16x9 || hParsed.NextPage != nil || len(hParsed.Items) != 1 {
		t.Fatalf("unexpected horizontal result: %+v", hParsed)
	}
	it := hParsed.Items[0]
	if it.ID != "409913" || it.Title != "Remielle&Eldreda01 1440p" || it.Duration != "03:01" || it.Subtitle != "lmsk" {
		t.Fatalf("unexpected horizontal item: %+v", it)
	}

	// 3. 详情页多画质 MP4 / 发布方 / 正文 / 标签去计数 / 正序选集 / 元数据
	detailHTML := `
		<html><body>
		  <video id="player" poster="https://vdownload.hembed.com/image/thumbnail/409205h.jpg?secure=p">
		    <source src="https://vdownload.hembed.com/409205-720p.mp4?secure=a" size="720" type="video/mp4">
		    <source src="https://vdownload.hembed.com/409205-480p.mp4?secure=b" size="480" type="video/mp4">
		    <source src="https://vdownload.hembed.com/409205-1080p.mp4?secure=c" size="1080" type="video/mp4">
		  </video>
		  <h3 id="shareBtn-title">NTR騎士 第2話 [中文字幕]</h3>
		  <div class="video-details-wrapper">
		    <a id="video-artist-name" href="https://hanime1.me/search?query=%E9%AD%94%E4%BA%BA&amp;genre=%E8%A3%8F%E7%95%AA">魔人</a>
		  </div>
		  <div class="video-description-panel">
		    <div class="hidden-xs">觀看次數：229.3萬次&nbsp;&nbsp;2026-11-30</div>
		    <div>NTR騎士 2</div>
		    <div class="video-caption-text caption-ellipsis">騎士見習いのコリウスの前に現れたのは幼馴染。</div>
		  </div>
		  <div class="single-video-tag"><a href="/search?tags%5B%5D=%E5%95%A6%E5%95%A6%E9%9A%8A">啦啦隊&nbsp;(3)</a></div>
		  <div class="single-video-tag"><a href="/search?tags%5B%5D=NTR">NTR (2)</a></div>
		  <div class="video-playlist-wrapper">
		    <div class="thumb-container"><a href="https://hanime1.me/watch?v=409205">15:53 thumb_up 98%</a></div>
		    <div class="video-title"><a href="https://hanime1.me/watch?v=409205">NTR騎士 2</a></div>
		    <div class="thumb-container"><a href="https://hanime1.me/watch?v=408313">15:53 thumb_up 98%</a></div>
		    <div class="video-title"><a href="https://hanime1.me/watch?v=408313">NTR騎士 1</a></div>
		    <div class="video-title"><a href="https://hanime1.me/watch?v=409205">NTR騎士 2</a></div>
		  </div>
		</body></html>`

	detail := api.ParseDetailHTML(detailHTML, "https://hanime1.me/watch?v=409205", "409205")
	if detail.Title != "NTR騎士 第2話 [中文字幕]" || detail.Publisher != "魔人" || detail.Duration != "15:53" ||
		detail.Description != "騎士見習いのコリウスの前に現れたのは幼馴染。" {
		t.Fatalf("unexpected detail basics: %+v", detail)
	}
	if !reflect.DeepEqual(detail.Tags, []string{"啦啦隊", "NTR"}) {
		t.Fatalf("unexpected tags: %+v", detail.Tags)
	}
	wantEps := []contract.VideoEpisode{
		{ID: "408313", Title: "NTR騎士 1", IsStandaloneVideo: true},
		{ID: "409205", Title: "NTR騎士 2", IsStandaloneVideo: true},
	}
	if !reflect.DeepEqual(detail.Episodes, wantEps) {
		t.Fatalf("unexpected episodes: %+v", detail.Episodes)
	}
	if detail.Playback == nil || detail.Playback.URL != "https://vdownload.hembed.com/409205-1080p.mp4?secure=c" {
		t.Fatalf("unexpected playback: %+v", detail.Playback)
	}
	wantQuals := []contract.VideoQualityOption{
		{Label: "1080p", URL: "https://vdownload.hembed.com/409205-1080p.mp4?secure=c"},
		{Label: "720p", URL: "https://vdownload.hembed.com/409205-720p.mp4?secure=a"},
		{Label: "480p", URL: "https://vdownload.hembed.com/409205-480p.mp4?secure=b"},
	}
	if !reflect.DeepEqual(detail.Playback.Qualities, wantQuals) {
		t.Fatalf("unexpected qualities: %+v", detail.Playback.Qualities)
	}
	wantMeta := []contract.MetadataPair{
		{Key: "quality", Value: "1080p / 720p / 480p"},
		{Key: "release_date", Value: "2026-11-30"},
		{Key: "views", Value: "229.3萬次"},
		{Key: "source", Value: "Hanime1"},
	}
	if !reflect.DeepEqual(detail.Metadata, wantMeta) {
		t.Fatalf("unexpected metadata: %+v", detail.Metadata)
	}

	// 4. BuildSearchURL 字节级对齐 OkHttp
	tagURL := api.BuildSearchURL(2, "裏番", "觀看次數", "10 分鐘 +", "", "NTR")
	wantTagURL := "https://hanime1.me/search?tags%5B%5D=NTR&genre=%E8%A3%8F%E7%95%AA&sort=%E8%A7%80%E7%9C%8B%E6%AC%A1%E6%95%B8&duration=10%20%E5%88%86%E9%90%98%20%2B&page=2"
	if tagURL != wantTagURL {
		t.Fatalf("tagURL =\n%s\nwant:\n%s", tagURL, wantTagURL)
	}
	queryURL := api.BuildSearchURL(1, "全部", "最新上市", "", "魔人", "")
	wantQueryURL := "https://hanime1.me/search?query=%E9%AD%94%E4%BA%BA&genre=%E5%85%A8%E9%83%A8&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%B8%82"
	if queryURL != wantQueryURL {
		t.Fatalf("queryURL =\n%s\nwant:\n%s", queryURL, wantQueryURL)
	}

	// 5. ResolveEpisode 经网络请求目标集 watch 页
	var requestedURL string
	netAPI := NewHanime1VideoAPI(mockSourceClient(func(r *http.Request) (int, string) {
		requestedURL = r.URL.String()
		return 200, detailHTML
	}))
	pb, err := netAPI.ResolveEpisode(context.Background(), "408313", contract.VideoEpisode{ID: "409205", Title: "NTR騎士 2", IsStandaloneVideo: true})
	if err != nil || pb.URL != "https://vdownload.hembed.com/409205-1080p.mp4?secure=c" || requestedURL != "https://hanime1.me/watch?v=409205" {
		t.Fatalf("ResolveEpisode failed: pb=%+v url=%q err=%v", pb, requestedURL, err)
	}
}

func TestMacCmsVideoAPI(t *testing.T) {
	ctx := context.Background()
	var listCalls int
	client := mockSourceClient(func(r *http.Request) (int, string) {
		q := r.URL.Query()
		switch {
		case q.Get("ac") == "list":
			listCalls++
			return 200, `{"class":[{"type_id":1,"type_name":"动作片"},{"type_id":2,"type_name":"福利片"},{"type_id":3,"type_name":"科幻片"}]}`
		case q.Get("ac") == "detail" && q.Get("ids") == "101":
			return 200, `{"list":[{"vod_id":101,"vod_name":"星际穿越","vod_pic":"https://img.example/1.jpg","vod_content":"<p>经典<b>科幻</b></p>","type_name":"科幻片","vod_year":"2014","vod_area":"美国","vod_lang":"英语","vod_remarks":"HD","vod_director":"诺兰","vod_actor":"马修","vod_play_from":"webplayer$$$lzm3u8","vod_play_url":"正片$https://web.example/play/1$$$第1集$https://cdn.example/1.m3u8#第2集$https://cdn.example/2.m3u8"}]}`
		case q.Get("ac") == "detail" && q.Get("wd") != "":
			return 200, `{"pagecount":2,"list":[{"vod_id":101,"vod_name":"星际穿越","type_id":3,"type_name":"科幻片","vod_pic":"https://img.example/1.jpg","vod_remarks":"HD"},{"vod_id":102,"vod_name":"排除项","type_id":2,"type_name":"福利片"}]}`
		default:
			return 200, `{"pagecount":3,"list":[{"vod_id":101,"vod_name":"星际穿越","type_id":3,"type_name":"科幻片","vod_pic":"https://img.example/1.jpg","vod_remarks":"HD"}]}`
		}
	})

	api := NewMacCmsVideoAPI(mustMeta(contract.VideoSourceBaofeng), client, MacCmsOptions{
		ExcludedClassKeywords: []string{"福利"},
	})

	page, err := api.GetVideos(ctx, 1, map[string]string{"category": "3"})
	if err != nil {
		t.Fatalf("GetVideos failed: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "101" || page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if len(page.FilterGroups) != 1 || len(page.FilterGroups[0].Options) != 3 || page.FilterGroups[0].Selected != "3" {
		t.Fatalf("unexpected filterGroups: %+v", page.FilterGroups)
	}
	// 第二次调用命中类目缓存
	_, _ = api.GetVideos(ctx, 2, nil)
	if listCalls != 1 {
		t.Fatalf("expected cached class list (1 call), got %d", listCalls)
	}

	searchRes, err := api.Search(ctx, "星际", 1, nil)
	if err != nil || len(searchRes.Items) != 1 || searchRes.Items[0].ID != "101" {
		t.Fatalf("search should filter excluded keyword, got %+v err=%v", searchRes, err)
	}

	detail, err := api.GetDetail(ctx, "101")
	if err != nil {
		t.Fatalf("GetDetail failed: %v", err)
	}
	if detail.Description != "经典科幻" || len(detail.Episodes) != 2 || detail.Playback == nil || detail.Playback.URL != "https://cdn.example/1.m3u8" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	pb, err := api.ResolveEpisode(ctx, "101", detail.Episodes[1])
	if err != nil || pb.URL != "https://cdn.example/2.m3u8" {
		t.Fatalf("unexpected ResolveEpisode: %+v err=%v", pb, err)
	}
}

func TestCctvNatureNasaTedArchiveAPIs(t *testing.T) {
	ctx := context.Background()

	// CCTV
	cctvClient := mockSourceClient(func(r *http.Request) (int, string) {
		switch {
		case strings.Contains(r.URL.Host, "api.cntv.cn"):
			return 200, `{"data":{"total":40,"list":[{"guid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","title":"非洲草原","image":"https://img.cntv.cn/1.jpg","length":"00:45:00"}]}}`
		case strings.Contains(r.URL.Host, "search.cctv.com"):
			return 200, `{"list":[{"urllink":"https://tv.cctv.com/2026/a.shtml","all_title":"<em>动物</em>世界","imglink":"https://p1.img.cctvpic.com/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb-180.jpg","durations":2705,"channel":"CCTV-9"},{"urllink":"https://tv.cctv.com/2026/b.shtml","title":"页面解析","imglink":"https://p1.img.cctvpic.com/plain.jpg"}]}`
		case r.URL.Path == "/2026/b.shtml":
			return 200, `<script>var guid = "cccccccccccccccccccccccccccccccc";</script>`
		case strings.Contains(r.URL.Host, "vdn.apps.cntv.cn"):
			return 200, `{"title":"详情标题","hls_url":"https://hls.cntv.myhwcdn.cn/asp/hls/main/0303000a/3/default/` + r.URL.Query().Get("pid") + `/main.m3u8","play_channel":"CCTV-9","video":{"chapters4":[{"image":"https://img.cntv.cn/c.jpg"}]}}`
		default:
			return 404, ""
		}
	})
	cctv := NewCctvVideoAPI(cctvClient)
	cPage, err := cctv.GetVideos(ctx, 1, nil)
	if err != nil || len(cPage.Items) != 1 || cPage.NextPage == nil || *cPage.NextPage != 2 {
		t.Fatalf("CCTV GetVideos: %+v err=%v", cPage, err)
	}
	cSearch, err := cctv.Search(ctx, "动物", 1, nil)
	if err != nil || len(cSearch.Items) != 2 || cSearch.Items[0].ID != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" ||
		cSearch.Items[0].Title != "动物世界" || cSearch.Items[0].Duration != "45:05" ||
		!strings.HasPrefix(cSearch.Items[1].ID, "url:") {
		t.Fatalf("CCTV Search: %+v err=%v", cSearch, err)
	}
	cDetail, err := cctv.GetDetail(ctx, cSearch.Items[1].ID)
	if err != nil || cDetail.Playback == nil || !strings.Contains(cDetail.Playback.URL, "cccccccccccccccccccccccccccccccc") || cDetail.Playback.Referer != "https://tv.cctv.com/" {
		t.Fatalf("CCTV GetDetail: %+v err=%v", cDetail, err)
	}

	// NatureDocumentary (curated_doc)
	natureClient := mockSourceClient(func(r *http.Request) (int, string) {
		return 200, `{"pagecount":2,"list":[{"vod_id":1,"vod_name":"蓝色星球","type_id":20,"type_name":"纪录片","vod_pic":"https://img/doc.jpg","vod_year":"2020","vod_area":"英国"},{"vod_id":2,"vod_name":"无关电影","type_id":6,"type_name":"动作片"}]}`
	})
	nature := NewNatureDocumentaryAPI(mustMeta(contract.VideoSourceCuratedDoc), natureClient, "20")
	nPage, err := nature.GetVideos(ctx, 1, map[string]string{"topic": "海洋"})
	if err != nil || len(nPage.Items) != 1 || nPage.Items[0].ID != "1" || nPage.Items[0].Subtitle != "2020 · 英国" {
		t.Fatalf("NatureDocumentary GetVideos: %+v err=%v", nPage, err)
	}

	// NASA
	nasaClient := mockSourceClient(func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "collection.json") {
			return 200, `["http://images-assets.nasa.gov/video/N1/N1~orig.mp4","http://images-assets.nasa.gov/video/N1/N1~medium.mp4"]`
		}
		return 200, `{"collection":{"metadata":{"total_hits":30},"items":[{"href":"http://images-assets.nasa.gov/video/N1/collection.json","data":[{"nasa_id":"N1","title":"Earth Orbit","description":"View","date_created":"2026-01-02T00:00:00Z","center":"JSC"}],"links":[{"rel":"preview","href":"http://images-assets.nasa.gov/video/N1/thumb.jpg"}]}]}}`
	})
	nasa := NewNasaVideoAPI(nasaClient)
	nasaPage, err := nasa.GetVideos(ctx, 1, map[string]string{"topic": "earth"})
	if err != nil || len(nasaPage.Items) != 1 || nasaPage.Items[0].CoverURL != "https://images-assets.nasa.gov/video/N1/thumb.jpg" || nasaPage.NextPage == nil {
		t.Fatalf("NASA GetVideos: %+v err=%v", nasaPage, err)
	}
	nasaDetail, err := nasa.GetDetail(ctx, "N1")
	if err != nil || nasaDetail.Playback == nil || nasaDetail.Playback.URL != "https://images-assets.nasa.gov/video/N1/N1~medium.mp4" {
		t.Fatalf("NASA GetDetail: %+v err=%v", nasaDetail, err)
	}

	// TED (GraphQL)
	var lastTedGQL string
	tedClient := mockSourceClient(func(r *http.Request) (int, string) {
		raw, _ := io.ReadAll(r.Body)
		var req map[string]string
		_ = json.Unmarshal(raw, &req)
		lastTedGQL = req["query"]
		if strings.Contains(lastTedGQL, "video(slug:") {
			playerData := `{"resources":{"hls":{"stream":"https://hls.ted.com/talks/1.m3u8"}},"thumb":"https://pi.tedcdn.com/t.jpg","targeting":{"tag":"science,ai","event":"TED2026","year":"2026"}}`
			b, _ := json.Marshal(map[string]any{
				"data": map[string]any{
					"video": map[string]any{
						"title":                "How AI Works",
						"description":          "A talk",
						"duration":             615,
						"presenterDisplayName": "Ada",
						"playerData":           playerData,
					},
				},
			})
			return 200, string(b)
		}
		return 200, `{"data":{"videos":{"pageInfo":{"endCursor":"40","hasNextPage":true},"edges":[{"node":{"slug":"how_ai_works","title":"How AI Works","duration":615,"presenterDisplayName":"Ada","primaryImageSet":[{"url":"https://pi.tedcdn.com/small.jpg"},{"url":"https://pi.tedcdn.com/large.jpg"}]}}]}}}`
	})
	ted := NewTedVideoAPI(tedClient)
	tedPage, err := ted.GetVideos(ctx, 2, map[string]string{"language": "en"})
	if err != nil || !strings.Contains(lastTedGQL, `after: "20"`) || !strings.Contains(lastTedGQL, `language: "en"`) ||
		len(tedPage.Items) != 1 || tedPage.Items[0].Duration != "10:15" || tedPage.Items[0].CoverURL != "https://pi.tedcdn.com/large.jpg" ||
		tedPage.NextPage == nil || *tedPage.NextPage != 3 {
		t.Fatalf("TED GetVideos: %+v gql=%s err=%v", tedPage, lastTedGQL, err)
	}
	tedSearch2, err := ted.Search(ctx, "ai", 2, nil)
	if err != nil || len(tedSearch2.Items) != 0 {
		t.Fatalf("TED Search page>1 should be empty: %+v err=%v", tedSearch2, err)
	}
	tedDetail, err := ted.GetDetail(ctx, "/talks/how_ai_works")
	if err != nil || tedDetail.ID != "how_ai_works" || tedDetail.Playback == nil || tedDetail.Playback.URL != "https://hls.ted.com/talks/1.m3u8" {
		t.Fatalf("TED GetDetail: %+v err=%v", tedDetail, err)
	}

	// Internet Archive
	archiveClient := mockSourceClient(func(r *http.Request) (int, string) {
		if strings.HasPrefix(r.URL.Path, "/metadata/") {
			return 200, `{"metadata":{"title":"Ocean Life","description":"<p>Deep <i>sea</i></p>","creator":["NOAA"],"year":"2022"},"files":[{"name":"raw.mp4","size":"9999999","source":"original"},{"name":"sub/small.mp4","size":"100","source":"derivative"},{"name":"sub/hd video.mp4","size":"500000","source":"derivative"}]}`
		}
		return 200, `{"response":{"numFound":50,"docs":[{"identifier":"ocean_2022","title":"Ocean Life","creator":"NOAA","year":"2022"}]}}`
	})
	archive := NewArchiveVideoAPI(archiveClient)
	arcPage, err := archive.GetVideos(ctx, 1, map[string]string{"collection": "mit_ocw"})
	if err != nil || len(arcPage.Items) != 1 || arcPage.Items[0].ID != "ocean_2022" || arcPage.NextPage == nil {
		t.Fatalf("Archive GetVideos: %+v err=%v", arcPage, err)
	}
	arcDetail, err := archive.GetDetail(ctx, "ocean_2022")
	if err != nil || arcDetail.Description != "Deep sea" || arcDetail.Playback == nil ||
		arcDetail.Playback.URL != "https://archive.org/download/ocean_2022/sub/hd%20video.mp4" {
		t.Fatalf("Archive GetDetail: %+v err=%v", arcDetail, err)
	}
}

func TestRepositoryWiring(t *testing.T) {
	repo := NewRepository(nil)
	if len(repo.Available()) != 12 {
		t.Fatalf("expected 12 non-MissAV sources, got %d", len(repo.Available()))
	}
	if _, ok := repo.Get(contract.VideoSourceMissAV); ok {
		t.Fatal("MissAV must not be registered inside non-MissAV VideoRepository")
	}

	wantCounts := map[contract.VideoCategory]int{
		contract.VideoCategoryMoviesTV:        4,
		contract.VideoCategoryAnime:           2,
		contract.VideoCategoryDocumentaryOpen: 5,
		contract.VideoCategoryAdult:           1,
	}
	for cat, want := range wantCounts {
		if got := len(repo.SourcesFor(cat)); got != want {
			t.Fatalf("category %s sources = %d, want %d", cat, got, want)
		}
	}

	expectedIDs := []contract.VideoSourceID{
		contract.VideoSourceBaofeng,
		contract.VideoSourceLiangzi,
		contract.VideoSourceFeifan,
		contract.VideoSourceZY360,
		contract.VideoSourceModuAnime,
		contract.VideoSourceZY360Anime,
		contract.VideoSourceCCTVDoc,
		contract.VideoSourceCuratedDoc,
		contract.VideoSourceNASADoc,
		contract.VideoSourceTED,
		contract.VideoSourceArchiveDoc,
		contract.VideoSourceHanime1,
	}
	for _, id := range expectedIDs {
		if _, ok := repo.Get(id); !ok {
			t.Fatalf("missing source %s in repository", id)
		}
	}
}
