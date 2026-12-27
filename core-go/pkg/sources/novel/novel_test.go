package novel

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

// 编译期接口断言：确保七个小说源适配器均实现 contract.NovelSourceAPI。
var (
	_ contract.NovelSourceAPI = (*BanshanrenAPI)(nil)
	_ contract.NovelSourceAPI = (*Cool18API)(nil)
	_ contract.NovelSourceAPI = (*AsuraNovelAPI)(nil)
	_ contract.NovelSourceAPI = (*IxdzsAPI)(nil)
	_ contract.NovelSourceAPI = (*Qb5API)(nil)
	_ contract.NovelSourceAPI = (*CzbooksAPI)(nil)
	_ contract.NovelSourceAPI = (*Shuku52API)(nil)
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func mockClient(responder func(req *http.Request) string) *netx.SourceHTTPClient {
	httpClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := responder(req)
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		}),
	}
	return netx.NewSourceHTTPClient(netx.SourceClientOptions{
		HTTPClient: httpClient,
	})
}

func mockStaticClient(body string) *netx.SourceHTTPClient {
	return mockClient(func(_ *http.Request) string { return body })
}

func TestRepositoryFixedSevenSourceOrder(t *testing.T) {
	repo := NewRepository(mockStaticClient(""))
	gotIDs := make([]contract.NovelSourceID, 0, len(repo.Available()))
	for _, api := range repo.Available() {
		gotIDs = append(gotIDs, api.Meta().ID)
	}
	wantIDs := []contract.NovelSourceID{
		contract.NovelSourceBanshanren,
		contract.NovelSourceCool18,
		contract.NovelSourceAsura,
		contract.NovelSourceIxdzs,
		contract.NovelSourceQb5,
		contract.NovelSourceCzbooks,
		contract.NovelSourceShuku52,
	}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("repository source order = %v, want %v", gotIDs, wantIDs)
	}
	for _, id := range wantIDs {
		api, ok := repo.Get(id)
		if !ok || api == nil || api.Meta().ID != id {
			t.Fatalf("repo.Get(%q) failed", id)
		}
		resolved, err := repo.Resolve(id)
		if err != nil || resolved.Meta().ID != id {
			t.Fatalf("repo.Resolve(%q) = (%v, %v)", id, resolved, err)
		}
	}
	if _, err := repo.Resolve("unknown"); !contract.HasCode(err, contract.ErrNotFound) {
		t.Fatalf("repo.Resolve(unknown) err = %v, want NOT_FOUND", err)
	}
}

func TestBanshanrenReadsJsonSearch(t *testing.T) {
	api := NewBanshanrenAPI(mockStaticClient(banshanrenSearchFixture))
	page, err := api.Search(context.Background(), "妖刀记", 1, nil)
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(page.Items))
	}
	item := page.Items[0]
	if item.ID != "yaodaojiyi" || item.Title != "妖刀记（一）" {
		t.Fatalf("item = %+v", item)
	}
	if item.Cover == nil || item.Cover.URL != "https://n.swiftpipe.net/image/cover/book.webp#bsr-v1" {
		t.Fatalf("cover = %+v, want #bsr-v1 fragment", item.Cover)
	}
	if item.Subtitle != "默默猴 · 后记" {
		t.Fatalf("subtitle = %q, want %q", item.Subtitle, "默默猴 · 后记")
	}
	if page.NextPage != nil {
		t.Fatalf("nextPage = %v, want nil", *page.NextPage)
	}
}

func TestBanshanrenExcludesHotSearchesFromHtmlLists(t *testing.T) {
	var requested []string
	api := NewBanshanrenAPI(mockClient(func(req *http.Request) string {
		requested = append(requested, req.URL.String())
		return banshanrenListFixture
	}))
	page, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 1, nil)
	if err != nil {
		t.Fatalf("GetNovels error: %v", err)
	}
	if len(requested) != 1 || !strings.Contains(requested[0], "/all/0-0-0-0-0-0-2-1/") {
		t.Fatalf("requested = %v, want default latest sort=2", requested)
	}
	ids := summaryIDs(page.Items)
	if !slices.Equal(ids, []string{"yaodaojiyi"}) {
		t.Fatalf("ids = %v, want [yaodaojiyi]", ids)
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("nextPage = %v, want 2", page.NextPage)
	}
	if page.Items[0].Cover == nil || !strings.HasSuffix(page.Items[0].Cover.URL, "#bsr-v1") {
		t.Fatalf("cover = %+v, want #bsr-v1", page.Items[0].Cover)
	}
}

func TestBanshanrenBuildsRealBrowseFiltersIntoAllPath(t *testing.T) {
	var urls []string
	api := NewBanshanrenAPI(mockClient(func(req *http.Request) string {
		urls = append(urls, req.URL.String())
		return banshanrenFiltersFixture
	}))
	page, err := api.GetNovels(
		context.Background(),
		contract.NovelFeedLatest,
		1,
		map[string]string{"category": "4", "sort": "4"},
	)
	if err != nil {
		t.Fatalf("GetNovels error: %v", err)
	}
	if len(urls) != 1 || !strings.Contains(urls[0], "/all/0-4-0-0-0-0-4-1/") {
		t.Fatalf("urls = %v, want /all/0-4-0-0-0-0-4-1/", urls)
	}
	if len(page.FilterGroups) != 7 {
		t.Fatalf("len(filterGroups) = %d, want 7", len(page.FilterGroups))
	}
	catGroup := findFilterGroup(t, page.FilterGroups, "category")
	if catGroup.Selected != "4" {
		t.Fatalf("category.selected = %q, want 4", catGroup.Selected)
	}
	sortGroup := findFilterGroup(t, page.FilterGroups, "sort")
	if got := sortGroup.Options[len(sortGroup.Options)-1].Title; got != "收藏量" {
		t.Fatalf("sort last option = %q, want 收藏量", got)
	}
}

func TestBanshanrenReadsRealDetailAndCleansCommentCounters(t *testing.T) {
	api := NewBanshanrenAPI(mockClient(func(req *http.Request) string {
		if strings.HasSuffix(req.URL.Path, "/17772225520003") {
			return banshanrenChapterFixture
		}
		return banshanrenDetailFixture
	}))
	detail, err := api.GetDetail(context.Background(), "yaodaojiyi")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	chapter, err := api.GetChapter(context.Background(), "yaodaojiyi", "17772225520003")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}
	if !slices.Equal(detail.Authors, []string{"默默猴"}) {
		t.Fatalf("authors = %v, want [默默猴]", detail.Authors)
	}
	if detail.ContentUnit != contract.NovelUnitChapters {
		t.Fatalf("contentUnit = %q, want CHAPTERS", detail.ContentUnit)
	}
	wantTitles := []string{"序言", "卷简介", "第1章 寄魂妖刀，四大剑门"}
	if got := chapterTitles(detail.Chapters); !slices.Equal(got, wantTitles) {
		t.Fatalf("chapter titles = %v, want %v", got, wantTitles)
	}
	wantParas := []string{"东海湖阴城郊，断肠湖南岸", "檐前雨瀑飞泄。"}
	if !slices.Equal(chapter.Paragraphs, wantParas) {
		t.Fatalf("paragraphs = %v, want %v", chapter.Paragraphs, wantParas)
	}
	if slices.Contains(chapter.Paragraphs, "0") {
		t.Fatalf("comment counter 0 leaked into paragraphs: %v", chapter.Paragraphs)
	}
}

func TestCool18ReadsOnlyRootThreadsFromPageData(t *testing.T) {
	api := NewCool18API(mockStaticClient(cool18LatestFixture))
	page, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 1, nil)
	if err != nil {
		t.Fatalf("GetNovels error: %v", err)
	}
	if got := summaryIDs(page.Items); !slices.Equal(got, []string{"14639288"}) {
		t.Fatalf("ids = %v, want [14639288]", got)
	}
	if page.Items[0].Title != "【妖刀记 第二部】（133）作者：默默猴『玄幻』" {
		t.Fatalf("title = %q", page.Items[0].Title)
	}
	page2, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 2, nil)
	if err != nil || len(page2.Items) != 0 {
		t.Fatalf("page 2 = (%+v, %v), want empty", page2, err)
	}
}

func TestCool18ReadsPopularSearchAndDeduplicatesRepeatedThread(t *testing.T) {
	api := NewCool18API(mockClient(func(req *http.Request) string {
		raw := req.URL.String()
		switch {
		case strings.Contains(raw, "act=hot"):
			return cool18PopularFixture
		case strings.Contains(raw, "threadview"):
			return cool18ThreadFixture
		default:
			return cool18SearchFixture
		}
	}))
	pop, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("popular error: %v", err)
	}
	if got := summaryIDs(pop.Items); !slices.Equal(got, []string{"14639288"}) {
		t.Fatalf("popular ids = %v, want [14639288]", got)
	}
	page, err := api.Search(context.Background(), "妖刀记", 1, nil)
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "14639288" {
		t.Fatalf("search items = %+v", page.Items)
	}
	detail, err := api.GetDetail(context.Background(), "14639288")
	if err != nil {
		t.Fatalf("detail error: %v", err)
	}
	if !slices.Equal(detail.Authors, []string{"默默猴"}) {
		t.Fatalf("detail authors = %v, want [默默猴]", detail.Authors)
	}
	content, err := api.GetChapter(context.Background(), "14639288", "14639288")
	if err != nil {
		t.Fatalf("chapter error: %v", err)
	}
	if !slices.Equal(content.Paragraphs, []string{"第一段", "第二段"}) {
		t.Fatalf("paragraphs = %v, want [第一段 第二段]", content.Paragraphs)
	}
	// 验证非对称或奇数段落不会被误删。
	nonDup := []string{"甲", "乙", "丙", "丁"}
	if got := cool18DeduplicatedHalf(nonDup); !slices.Equal(got, nonDup) {
		t.Fatalf("nonDup changed: %v", got)
	}
}

func TestAsuraReadsNovelSeriesGenresAndUnlockedChapters(t *testing.T) {
	var genreCalls int
	api := NewAsuraNovelAPI(mockClient(func(req *http.Request) string {
		switch {
		case strings.HasSuffix(req.URL.Path, "/api/genres"):
			genreCalls++
			return asuraGenresFixture
		case strings.HasSuffix(req.URL.Path, "/api/novel-series/shadow-slave"):
			return asuraChaptersFixture
		default:
			return asuraListFixture
		}
	}))
	page, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 1, map[string]string{"category": "action"})
	if err != nil {
		t.Fatalf("GetNovels error: %v", err)
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("nextPage = %v, want 2", page.NextPage)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "shadow-slave" {
		t.Fatalf("items = %+v", page.Items)
	}
	if len(page.FilterGroups) != 1 || page.FilterGroups[0].Selected != "action" {
		t.Fatalf("filterGroups = %+v", page.FilterGroups)
	}
	// 二次调用应命中缓存，不再请求 /api/genres。
	if _, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 1, nil); err != nil {
		t.Fatalf("second GetNovels error: %v", err)
	}
	if genreCalls != 1 {
		t.Fatalf("genreCalls = %d, want 1 (cached)", genreCalls)
	}

	detail, err := api.GetDetail(context.Background(), "shadow-slave")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	if got := chapterIDs(detail.Chapters); !slices.Equal(got, []string{"1", "1.5"}) {
		t.Fatalf("chapters = %v, want [1 1.5]", got)
	}
	if !slices.Equal(detail.Authors, []string{"Guiltythree"}) {
		t.Fatalf("authors = %v, want [Guiltythree]", detail.Authors)
	}
	if detail.Description != "Sunny survives." {
		t.Fatalf("description = %q", detail.Description)
	}
}

func TestAsuraReadsChapterContentHtml(t *testing.T) {
	api := NewAsuraNovelAPI(mockStaticClient(asuraContentFixture))
	content, err := api.GetChapter(context.Background(), "shadow-slave", "1")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}
	if content.Title != "Chapter 1 · Nightmare Begins" {
		t.Fatalf("title = %q", content.Title)
	}
	if !slices.Equal(content.Paragraphs, []string{"First paragraph.", "Second paragraph."}) {
		t.Fatalf("paragraphs = %v", content.Paragraphs)
	}
}

func TestIxdzsReadsSearchJsonChapterListAndFallback(t *testing.T) {
	var gotAjaxHeader string
	var gotBid string
	api := NewIxdzsAPI(mockClient(func(req *http.Request) string {
		raw := req.URL.String()
		switch {
		case strings.Contains(raw, "bsearch"):
			return ixdzsSearchFixture
		case strings.Contains(raw, "/novel/clist/"):
			gotAjaxHeader = req.Header.Get("X-Requested-With")
			bodyBytes, _ := io.ReadAll(req.Body)
			vals, _ := url.ParseQuery(string(bodyBytes))
			gotBid = vals.Get("bid")
			return ixdzsChaptersFixture
		default:
			return ixdzsDetailFixture
		}
	}))
	page, err := api.Search(context.Background(), "娱乐春秋", 1, nil)
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "171331" {
		t.Fatalf("items = %+v", page.Items)
	}
	if page.Items[0].Cover == nil || page.Items[0].Cover.URL != "https://img22.ixdzs.com/171331.jpg" {
		t.Fatalf("cover = %+v", page.Items[0].Cover)
	}
	detail, err := api.GetDetail(context.Background(), "171331")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	if gotAjaxHeader != "XMLHttpRequest" || gotBid != "171331" {
		t.Fatalf("clist request header=%q bid=%q", gotAjaxHeader, gotBid)
	}
	if !slices.Equal(detail.Authors, []string{"姬叉"}) {
		t.Fatalf("authors = %v", detail.Authors)
	}
	if got := chapterIDs(detail.Chapters); !slices.Equal(got, []string{"1", "2"}) {
		t.Fatalf("chapters = %v, want [1 2]", got)
	}

	// 验证 clist 返回空数据时回退 HTML 目录提取。
	fallbackAPI := NewIxdzsAPI(mockClient(func(req *http.Request) string {
		if strings.Contains(req.URL.String(), "/novel/clist/") {
			return `{"data":[]}`
		}
		return ixdzsDetailWithHTMLChaptersFixture
	}))
	fbDetail, err := fallbackAPI.GetDetail(context.Background(), "171331")
	if err != nil {
		t.Fatalf("fallback GetDetail error: %v", err)
	}
	if got := chapterIDs(fbDetail.Chapters); !slices.Equal(got, []string{"2", "10"}) {
		t.Fatalf("fallback chapters = %v, want [2 10]", got)
	}
	if _, err := api.GetDetail(context.Background(), "bad-id"); !contract.HasCode(err, contract.ErrInvalidArgument) {
		t.Fatalf("invalid id err = %v, want INVALID_ARGUMENT", err)
	}
}

func TestIxdzsFollowsChapterTokenOnce(t *testing.T) {
	var reqURLs []string
	api := NewIxdzsAPI(mockClient(func(req *http.Request) string {
		reqURLs = append(reqURLs, req.URL.String())
		if strings.Contains(req.URL.String(), "challenge=") {
			return ixdzsContentFixture
		}
		return `<script>var token = "abc";</script>`
	}))
	content, err := api.GetChapter(context.Background(), "171331", "1")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}
	if len(reqURLs) != 2 || !strings.Contains(reqURLs[1], "challenge=abc") {
		t.Fatalf("reqURLs = %v, want retry with challenge=abc", reqURLs)
	}
	if content.Title != "第1章 落鼎" {
		t.Fatalf("title = %q", content.Title)
	}
	if !slices.Equal(content.Paragraphs, []string{"第一段正文"}) {
		t.Fatalf("paragraphs = %v", content.Paragraphs)
	}
}

func TestQb5CipherAndSearchAndCatalogJsonp(t *testing.T) {
	// 验证 qb5 固定替代表编码器精确输出（"6a8474" -> "PPP1QQDpxSobG1nyow"），含未在字母表中字符原样透传。
	if got := EncodeQb5Callback("6a8474"); got != "PPP1QQDpxSobG1nyow" {
		t.Fatalf("EncodeQb5Callback(6a8474) = %q, want %q", got, "PPP1QQDpxSobG1nyow")
	}
	if got := EncodeQb5Callback("-"); got != "P-P" {
		t.Fatalf("EncodeQb5Callback(-) = %q, want P-P", got)
	}

	var shukuURLs []string
	browseAPI := NewQb5API(mockClient(func(req *http.Request) string {
		shukuURLs = append(shukuURLs, req.URL.String())
		return qb5BrowseFixture
	}))
	browsePage, err := browseAPI.GetNovels(context.Background(), contract.NovelFeedPopular, 2, map[string]string{"category": "99"})
	if err != nil {
		t.Fatalf("GetNovels error: %v", err)
	}
	if len(shukuURLs) != 1 || !strings.HasSuffix(shukuURLs[0], "/shuku-11-2.html") {
		t.Fatalf("shukuURLs = %v, want clamped /shuku-11-2.html", shukuURLs)
	}
	if browsePage.NextPage == nil || *browsePage.NextPage != 3 {
		t.Fatalf("browsePage.NextPage = %v, want 3", browsePage.NextPage)
	}
	if len(browsePage.FilterGroups) != 1 || browsePage.FilterGroups[0].Selected != "11" {
		t.Fatalf("browsePage.FilterGroups = %+v", browsePage.FilterGroups)
	}

	searchPage, err := NewQb5API(mockStaticClient(qb5SearchFixture)).Search(context.Background(), "英雄志", 1, nil)
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	if len(searchPage.Items) != 1 || searchPage.Items[0].ID != "60764" {
		t.Fatalf("items = %+v", searchPage.Items)
	}
	if searchPage.Items[0].Cover == nil || searchPage.Items[0].Cover.URL != "https://img.c0m.io/book_60764.jpg" {
		t.Fatalf("cover = %+v", searchPage.Items[0].Cover)
	}
	if searchPage.NextPage != nil {
		t.Fatalf("nextPage = %v, want nil", *searchPage.NextPage)
	}

	var gotBParam string
	api := NewQb5API(mockClient(func(req *http.Request) string {
		raw := req.URL.String()
		switch {
		case strings.Contains(raw, "list.json"):
			gotBParam = req.URL.Query().Get("b")
			return qb5ListJSONPFixture
		case strings.HasSuffix(req.URL.Path, "/du-1.html"):
			return qb5ContentFixture
		case strings.HasSuffix(req.URL.Path, "/xs-60764/"):
			return qb5CatalogFixture
		default:
			return qb5DetailFixture
		}
	}))
	detail, err := api.GetDetail(context.Background(), "60764")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	if gotBParam != EncodeQb5Callback("6a8474") {
		t.Fatalf("list.json b=%q, want %q", gotBParam, EncodeQb5Callback("6a8474"))
	}
	if !slices.Equal(detail.Authors, []string{"孙晓"}) {
		t.Fatalf("authors = %v", detail.Authors)
	}
	if got := chapterIDs(detail.Chapters); !slices.Equal(got, []string{"1", "24", "37", "228"}) {
		t.Fatalf("chapters = %v, want [1 24 37 228]", got)
	}
	content, err := api.GetChapter(context.Background(), "60764", "1")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}
	if !slices.Equal(content.Paragraphs, []string{"第一段正文", "第二段正文"}) {
		t.Fatalf("paragraphs = %v", content.Paragraphs)
	}
}

func TestCzbooksReadsPagedSearchDetailAndContent(t *testing.T) {
	api := NewCzbooksAPI(mockClient(func(req *http.Request) string {
		switch {
		case strings.HasSuffix(req.URL.Path, "/n/u94f4/u2e1h"):
			return czbooksContentFixture
		case strings.HasSuffix(req.URL.Path, "/n/u94f4"):
			return czbooksDetailFixture
		default:
			return czbooksSearchFixture
		}
	}))
	page, err := api.Search(context.Background(), "英雄志", 1, nil)
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	detail, err := api.GetDetail(context.Background(), "u94f4")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	content, err := api.GetChapter(context.Background(), "u94f4", "u2e1h")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}

	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("nextPage = %v, want 2", page.NextPage)
	}
	if page.Items[0].Cover == nil || page.Items[0].Cover.URL != "https://img.czbooks.net/cover.jpg" || page.Items[0].Cover.Referer != "" {
		t.Fatalf("list cover = %+v, want Referer == \"\"", page.Items[0].Cover)
	}
	if detail.Cover == nil || detail.Cover.Referer != "" {
		t.Fatalf("detail cover = %+v, want Referer == \"\"", detail.Cover)
	}
	if detail.Title != "山河英雄志" {
		t.Fatalf("title = %q, want 山河英雄志", detail.Title)
	}
	if detail.Status != "連載中" {
		t.Fatalf("status = %q, want 連載中", detail.Status)
	}
	if got := chapterIDs(detail.Chapters); !slices.Equal(got, []string{"u2e1h"}) {
		t.Fatalf("chapters = %v, want [u2e1h]", got)
	}
	if content.Title != "楔子 宛陵冬" {
		t.Fatalf("chapter title = %q, want 楔子 宛陵冬", content.Title)
	}
	if !slices.Equal(content.Paragraphs, []string{"第一段正文", "第二段正文"}) {
		t.Fatalf("paragraphs = %v", content.Paragraphs)
	}
}

func TestShuku52SearchesBrowseAndReadsAnyBookPath(t *testing.T) {
	var requested []string
	api := NewShuku52API(mockClient(func(req *http.Request) string {
		requested = append(requested, req.URL.String())
		switch {
		case strings.Contains(req.URL.Path, "/so/search.php"):
			return shuku52SearchFixture
		case strings.HasSuffix(req.URL.Path, "/nan/TuiJian.html"):
			return shuku52RecommendFixture
		case strings.HasSuffix(req.URL.Path, "/wuxia/h5D4_2.html"):
			return shuku52PageFixture
		default:
			return shuku52CatalogFixture
		}
	}))

	pop, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetNovels popular error: %v", err)
	}
	if got := summaryIDs(pop.Items); !slices.Equal(got, []string{"wuxia/h5D4"}) {
		t.Fatalf("popular ids = %v, want [wuxia/h5D4]", got)
	}
	if len(pop.FilterGroups) != 1 || pop.FilterGroups[0].ID != "category" {
		t.Fatalf("popular filterGroups = %+v", pop.FilterGroups)
	}

	page, err := api.Search(context.Background(), "英雄志", 1, nil)
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	detail, err := api.GetDetail(context.Background(), "wuxia/h5D4")
	if err != nil {
		t.Fatalf("GetDetail error: %v", err)
	}
	content, err := api.GetChapter(context.Background(), "wuxia/h5D4", "2")
	if err != nil {
		t.Fatalf("GetChapter error: %v", err)
	}

	if got := summaryIDs(page.Items); !slices.Equal(got, []string{"wuxia/h5D4"}) {
		t.Fatalf("search ids = %v, want [wuxia/h5D4]", got)
	}
	if page.Items[0].Title != "山河英雄志_更俗【完结】" {
		t.Fatalf("search title = %q, want stripped index prefix", page.Items[0].Title)
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("nextPage = %v, want 2", page.NextPage)
	}
	if got := filterGroupIDs(page.FilterGroups); !slices.Equal(got, []string{"category", "sort"}) {
		t.Fatalf("filterGroup ids = %v, want [category sort]", got)
	}
	if detail.Title != "山河英雄志" {
		t.Fatalf("detail title = %q", detail.Title)
	}
	if !slices.Equal(detail.Authors, []string{"更俗"}) {
		t.Fatalf("authors = %v", detail.Authors)
	}
	if detail.ContentUnit != contract.NovelUnitPages {
		t.Fatalf("contentUnit = %q, want PAGES", detail.ContentUnit)
	}
	if got := chapterIDs(detail.Chapters); !slices.Equal(got, []string{"2"}) {
		t.Fatalf("chapters = %v, want [2]", got)
	}
	if content.Title != "第一章 巨人的诞生" {
		t.Fatalf("content title = %q", content.Title)
	}
	if !slices.Equal(content.Paragraphs, []string{"第一章 巨人的诞生", "正文"}) {
		t.Fatalf("content paragraphs = %v, want ads/tips filtered", content.Paragraphs)
	}

	// 验证筛选搜索携带 m/f/syn/c/s/p 参数。
	if _, err := api.Search(context.Background(), "英雄志", 2, map[string]string{"category": "10", "sort": "time"}); err != nil {
		t.Fatalf("filtered search error: %v", err)
	}
	lastURL := requested[len(requested)-1]
	for _, want := range []string{"m=no", "f=_all", "syn=no", "c=10", "s=time", "p=2"} {
		if !strings.Contains(lastURL, want) {
			t.Fatalf("filtered search URL %q missing %q", lastURL, want)
		}
	}
	if _, err := api.GetDetail(context.Background(), "nan/TuiJian"); !contract.HasCode(err, contract.ErrInvalidArgument) {
		t.Fatalf("excluded section err = %v, want INVALID_ARGUMENT", err)
	}
}

func TestCzbooksGetNovelsCategoryAndExcludedFilters(t *testing.T) {
	var requested []string
	api := NewCzbooksAPI(mockClient(func(req *http.Request) string {
		requested = append(requested, req.URL.Path)
		return czbooksBrowseFixture
	}))
	page1, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("popular p1 error: %v", err)
	}
	if _, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 2, map[string]string{"category": "xuanhuan"}); err != nil {
		t.Fatalf("popular p2 error: %v", err)
	}
	if _, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 1, map[string]string{"category": "xuanhuan"}); err != nil {
		t.Fatalf("latest p1 error: %v", err)
	}
	wantPaths := []string{"/c/xianxia/total", "/c/xuanhuan/total/2", "/c/xuanhuan"}
	if !slices.Equal(requested, wantPaths) {
		t.Fatalf("requested = %v, want %v", requested, wantPaths)
	}
	if len(page1.FilterGroups) != 1 {
		t.Fatalf("filterGroups = %+v, want 1", page1.FilterGroups)
	}
	optIDs := make([]string, len(page1.FilterGroups[0].Options))
	for i, o := range page1.FilterGroups[0].Options {
		optIDs[i] = o.ID
	}
	if !slices.Equal(optIDs, []string{"xianxia", "xuanhuan"}) {
		t.Fatalf("option IDs = %v, want [xianxia xuanhuan] (excluded categories stripped)", optIDs)
	}
}

func TestIxdzsGetNovelsPopularAndLatestPaths(t *testing.T) {
	var requested []string
	api := NewIxdzsAPI(mockClient(func(req *http.Request) string {
		requested = append(requested, req.URL.String())
		return ixdzsSearchFixture
	}))
	if _, err := api.GetNovels(context.Background(), contract.NovelFeedPopular, 1, nil); err != nil {
		t.Fatalf("popular error: %v", err)
	}
	if _, err := api.GetNovels(context.Background(), contract.NovelFeedLatest, 2, nil); err != nil {
		t.Fatalf("latest error: %v", err)
	}
	if len(requested) != 2 ||
		!strings.HasSuffix(requested[0], "/hot/month/?page=1") ||
		!strings.HasSuffix(requested[1], "/new/?page=2") {
		t.Fatalf("requested = %v", requested)
	}
}

func TestNormalizeDecimalNumber(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1", "1"},
		{"1.0", "1"},
		{"1.50", "1.5"},
		{"10", "10"},
		{"0.00", "0"},
		{"0.050", "0.05"},
		{"1e2", "100"},
	}
	for _, tc := range cases {
		got, _, ok := normalizeDecimalNumber(tc.in)
		if !ok || got != tc.want {
			t.Fatalf("normalizeDecimalNumber(%q) = (%q, %v), want (%q, true)", tc.in, got, ok, tc.want)
		}
	}
}

func summaryIDs(items []contract.NovelSummary) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func chapterIDs(chapters []contract.NovelChapter) []string {
	out := make([]string, len(chapters))
	for i, c := range chapters {
		out[i] = c.ID
	}
	return out
}

func chapterTitles(chapters []contract.NovelChapter) []string {
	out := make([]string, len(chapters))
	for i, c := range chapters {
		out[i] = c.Title
	}
	return out
}

func filterGroupIDs(groups []contract.NovelFilterGroup) []string {
	out := make([]string, len(groups))
	for i, g := range groups {
		out[i] = g.ID
	}
	return out
}

func findFilterGroup(t *testing.T, groups []contract.NovelFilterGroup, id string) contract.NovelFilterGroup {
	t.Helper()
	for _, g := range groups {
		if g.ID == id {
			return g
		}
	}
	t.Fatalf("filter group %q not found in %+v", id, groups)
	return contract.NovelFilterGroup{}
}

const (
	ixdzsSearchFixture = `<ul class="u-list"><li><a class="cover" href="/read/171331/"><img src="https://img22.ixdzs.com/171331.jpg"></a>
  <h3><a href="/read/171331/" title="娱乐春秋">娱乐春秋</a></h3>
  <div class="bauthor"><a>姬叉</a></div><div class="l-chapter">第765章 后记</div><div class="size">275万字</div></li></ul>`

	ixdzsDetailFixture = `<div class="n-img"><img src="https://img22.ixdzs.com/171331.jpg"></div><div class="n-text"><h1>娱乐春秋</h1>
  <div class="bauthor"><a>姬叉</a></div><span>已完结</span><div class="tags"><a>玄幻</a></div></div>
<div id="intro">架空异界，武道百家。</div>`

	ixdzsDetailWithHTMLChaptersFixture = ixdzsDetailFixture + `
<div class="clist"><a href="/read/171331/p10.html">第10章</a><a href="/read/171331/p2.html">第2章</a></div>`

	ixdzsChaptersFixture = `{"data":[{"ctype":1,"title":"卷一"},{"ctype":0,"title":"第1章 落鼎","ordernum":1},
  {"ctype":0,"title":"第2章 魔女","ordernum":2}]}`

	ixdzsContentFixture = `<h1>第1章 落鼎</h1><section><p>第一段正文</p><div class="ad">广告</div></section>`

	qb5SearchFixture = `<dl class="hot"><dd><a href="xs-60764.html"><img src="https://img.c0m.io/book_60764.jpg"></a>
  <h4><a href="xs-60764.html">英雄志</a></h4><p>作者: <span>孙晓</span></p></dd></dl>
<div class="list_page"><span>1/1</span></div>`

	qb5BrowseFixture = `<div class="nav w"><a href="/shuku-2-1.html">武侠仙侠</a><a href="/shuku-11-1.html">科幻</a></div>
<dl class="hot"><dd><a href="xs-60764.html"><img src="https://img.c0m.io/book_60764.jpg"></a>
  <h4><a href="xs-60764.html">英雄志</a></h4><p>作者: <span>孙晓</span></p></dd></dl>
<div class="list_page"><a href="/shuku-11-3.html">下一页</a></div>`

	czbooksBrowseFixture = `<div class="site-desktop-menu">
  <a href="/c/all">全部</a><a href="/c/hot">熱門</a><a href="/c/xianxia">仙俠</a><a href="/c/xuanhuan">玄幻</a>
</div>` + czbooksSearchFixture

	qb5DetailFixture = `<div class="book"><img src="https://img.c0m.io/book_60764.jpg"><h1>英雄志</h1>
  <p>作者: <span>孙晓</span></p><p>类别: <span>武侠仙侠</span></p><p>状态: <span>完结</span></p></div>
<div class="description"><p>亡命天涯的捕快。</p></div>`

	qb5CatalogFixture = `<script>var callback='6a8474';</script><ul class="list">
  <li><a href="/xs-60764/du-1.html">楔子 一</a></li><li><a href="/xs-60764/du-24.html">第六章 火贪一刀</a></li>
  <li><a href="/xs-60764/du-228.html">最末篇</a></li></ul>`

	qb5ListJSONPFixture = `d6a8474({"id":"60764","content":"<ul class='list'><li><a href='/xs-60764/du-37.html'>第三章 昭君出塞</a></li></ul>"});`

	qb5ContentFixture = `<div id="content"><h1>楔子 一</h1><p>第一段正文</p><p>第二段正文</p></div>`

	czbooksSearchFixture = `<ul class="novel-list"><li class="novel-item-wrapper"><a href="//czbooks.net/n/u94f4">
  <div class="novel-item-thumbnail"><img src="https://img.czbooks.net/cover.jpg"></div>
  <div class="novel-item-title" title="山河英雄志">山河英雄志</div></a>
  <div class="novel-item-author">作者: <a>更俗</a></div></li></ul>
<ul class="paginate"><li><a href="/s/英雄志/2">2</a></li></ul>`

	czbooksDetailFixture = `<div class="novel-detail"><div class="thumbnail"><img src="https://img.czbooks.net/cover.jpg"></div>
  <div class="state"><table><tr><td>連載狀態</td><td>連載中</td></tr></table></div>
  <div class="info"><h1 class="title">《山河英雄志》</h1><span class="author"><a>更俗</a></span></div>
  <div class="description">支持更俗的朋友。</div></div><a id="novel-category">軍事歷史</a>
<ul id="chapter-list"><li><a href="//czbooks.net/n/u94f4/u2e1h">楔子 宛陵冬</a></li></ul>`

	czbooksContentFixture = `<div class="chapter-detail"><h1 class="name">《山河英雄志》楔子 宛陵冬</h1>
  <div class="content">第一段正文<br><br>第二段正文</div></div>`

	shuku52RecommendFixture = `<div class="content"><h3><a href="https://www.52shuku.net/wuxia/h5D4.html">山河英雄志</a></h3>
  <h3><a href="https://www.52shuku.net/nan/TuiJian.html">跳过栏目</a></h3></div>`

	shuku52SearchFixture = `<div class="search-filter"><div class="filter-item"><span class="filter-label">栏目：</span><span class="filter-links">
  <span class="current">全部</span><a href="/so/search.php?q=英雄志&amp;c=10">言情</a></span></div>
  <div class="filter-item"><span class="filter-label">排序：</span><span class="filter-links">
  <span class="current">相关性</span><a href="/so/search.php?q=英雄志&amp;s=time">最新发布</a></span></div></div>
<article class="excerpt"><header><h2><a href="https://www.52shuku.net/wuxia/h5D4.html"><h4>1. 山河英雄志_更俗【完结】</h4></a></h2></header>
  <span class="cat">所属栏目：武侠玄幻</span><span class="time">发布时间：2021-09-29</span><span class="views">浏览量：239</span></article>
<div class="xs-pagination"><a href="/so/search.php?q=英雄志&amp;p=2">下一页</a></div>`

	shuku52CatalogFixture = `<h1 class="article-title">山河英雄志_更俗【完结】</h1><article class="article-content">
  <p>《山河英雄志》作者：更俗【完结】内容简介：天下郡国林立。</p><ul><li class="mulu">
  <a href="https://www.52shuku.net/wuxia/h5D4_2.html">第1页</a></li></ul>
</article>`

	shuku52PageFixture = `<h1 class="article-title">山河英雄志_更俗【完结】(2)</h1><article class="article-content">
  <p>第一章 巨人的诞生</p><p>正文</p><p>哦豁，章节加载失败提示</p><p>传送门：回目录</p><p>Tips：书签提示</p><div class="pagination2">下一页</div>
</article>`

	asuraGenresFixture = `{"data":[{"slug":"action","name":"Action"},{"slug":"fantasy","name":"Fantasy"}]}`

	asuraListFixture = `{"data":[{"slug":"shadow-slave","title":"Shadow Slave","author":"Guiltythree",
  "description":"<p>Sunny survives.</p>","status":"ongoing","genres":["Action"],
  "cover_url":"https://cdn.asurascans.com/covers/shadow.webp",
  "recent_chapters":[{"number":2,"title":"Slave Caravan"}]}],"meta":{"total":21}}`

	asuraChaptersFixture = `{"chapters":[{"number":1.50,"title":"Interlude","is_locked":false},
  {"number":1,"title":"Nightmare Begins","is_locked":false},
  {"number":2,"title":"Locked","is_locked":true}]}`

	asuraContentFixture = `{"number":1,"title":"Nightmare Begins","content_html":"<p>First paragraph.</p><p>Second paragraph.</p>"}`

	cool18PopularFixture = `<table class="rank-table"><tbody><tr><td class="title-col">
  <a href="index.php?app=forum&amp;act=threadview&amp;tid=14639288">【妖刀记 第二部】</a><i>热度999</i>
</td></tr></tbody></table>`

	cool18LatestFixture = `<script>const _PageData = [
  {"tid":"14639288","rootid":"0","username":"红魔留名","dateline":"11/03/26","type":"玄幻",
   "subject":"【妖刀记 第二部】（133）作者：默默猴<span>『玄幻』<\/span>"},
  {"tid":"14639289","rootid":"14639288","username":"读者","subject":"点赞"}
];</script>`

	cool18SearchFixture = `<section class="section"><ul class="thread-list"><li><a href="index.php?app=forum&amp;act=threadview&amp;tid=14639288">
  【<span>妖刀记</span> 第二部】（133）作者：默默猴</a>- <font>红魔留名</font><i>11/03/26</i></li></ul></section>`

	cool18ThreadFixture = `<h1 class="main-title">【妖刀记 第二部】（133）作者：默默猴</h1>
<div id="content-section"><pre>第一段<p></p>第二段<p></p>第一段<p></p>第二段<p></p></pre></div>`

	banshanrenSearchFixture = `{"result":"success","code":0,"model":{"currentPage":1,"totalPage":1,"data":[{
  "slug":"yaodaojiyi","title":"妖刀记（一）","authors":"默默猴",
  "latestUpdate":"后记","coverUrl":"https://n.swiftpipe.net/image/cover/book.webp"
}]}}`

	banshanrenFiltersFixture = `<div class="tag_box">
  <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/1-4-0-0-0-0-4-1/">男频</a></li></ul></div>
  <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-0-0-0-4-1/">奇幻玄幻</a></li></ul></div>
  <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-2-0-0-0-4-1/">大人系</a></li></ul></div>
  <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-2-0-0-4-1/">完结</a></li></ul></div>
  <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-0-5-0-4-1/">50万字以上</a></li></ul></div>
</div>
<div class="filter_box"><ul class="select_box"><li><a href="/all/0-4-0-0-0-0-1-1/">新上架</a></li>
  <li><a href="/all/0-4-0-0-0-0-4-1/">收藏量</a></li></ul></div>
<div class="tag_filter_box"><div class="tag_box"><ul><li><a href="/all/0-4-0-0-0-0-4-1/">全部</a></li>
  <li><a href="/all/0-4-0-0-0-12-4-1/">H</a></li></ul></div></div>`

	banshanrenListFixture = `<ul class="search_hot_box novel_list"><li class="novel_li"><a class="title" href="/novel/hot">热搜</a></li></ul>
<ul class="novel_list"><li class="novel_li">
  <a class="cover_box" href="/novel/yaodaojiyi"><img data-src="https://n.swiftpipe.net/image/cover/book.webp"></a>
  <a class="title" href="/novel/yaodaojiyi">妖刀记（一）</a><div class="info_box">默默猴</div>
</li></ul><div class="pagination_box"><a title="下一页" href="/all/0-0-0-0-0-0-1-2/">下一页</a></div>`

	banshanrenDetailFixture = `<div class="novel_box"><div class="novel_brief_box"><div class="cover_box"><img data-src="https://n.swiftpipe.net/image/cover/book.webp"></div>
  <div class="novel_title_box"><h1>妖刀记（一）</h1><div class="info_box"><span title="作者">默默猴</span></div>
  <div class="novel_summary_box pc"><p class="serializing">已完结</p></div>
  <div class="novel_intro_box pc"><p>简介</p><p class="hl">显示更多</p></div>
  <ul class="novel_tag_list pc"><li><a>后宫</a></li></ul></div></div></div>
<div class="catalog_box"><ul class="chapter_list">
  <li><a href="/novel/yaodaojiyi/17772225520001" title="序言">序言</a></li>
  <li><a href="/novel/yaodaojiyi/17772225520002" title="卷简介">卷简介</a></li>
  <li><a href="/novel/yaodaojiyi/17772225520003" title="第1章 寄魂妖刀，四大剑门">第1章</a></li>
</ul></div>`

	banshanrenChapterFixture = `<div class="chapter_content_box"><h2>第一卷 第1章</h2>
  <p>东海湖阴城郊，断肠湖南岸<span class="z count_0">0</span></p>
  <p>檐前雨瀑飞泄。<span class="z count_1">0</span></p>
</div>`
)
