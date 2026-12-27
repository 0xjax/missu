package comic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testHTTPResponse(req *http.Request, code int, contentType, body string) *http.Response {
	if contentType == "" {
		contentType = "text/html; charset=utf-8"
	}
	return &http.Response{
		StatusCode: code,
		Status:     fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func testClientStatic(body string) *netx.SourceHTTPClient {
	return testClientFunc(func(_ *http.Request) (int, string, string) {
		return http.StatusOK, "text/html; charset=utf-8", body
	}, nil, "", "")
}

func testClientURL(fn func(rawURL string) string) *netx.SourceHTTPClient {
	return testClientFunc(func(r *http.Request) (int, string, string) {
		return http.StatusOK, "text/html; charset=utf-8", fn(r.URL.String())
	}, nil, "", "")
}

func testClientFunc(
	responder func(r *http.Request) (code int, contentType string, body string),
	challenge contract.ChallengeHandler,
	userAgent string,
	kind contract.ChallengeKind,
) *netx.SourceHTTPClient {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			code, ct, body := responder(r)
			return testHTTPResponse(r, code, ct, body), nil
		}),
	}
	return netx.NewSourceHTTPClient(netx.SourceClientOptions{
		HTTPClient:    hc,
		Challenge:     challenge,
		UserAgent:     userAgent,
		ChallengeKind: kind,
	})
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "fixtures", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return string(raw)
}

func TestCopyReadsRealJsonListAndDetailAndPages(t *testing.T) {
	ctx := context.Background()
	api := NewCopyComicAPI(testClientURL(func(rawURL string) string {
		switch {
		case strings.Contains(rawURL, "/h5/filter/comic/tags"):
			return `{"code":200,"results":{"theme":[{"name":"热血","path_word":"rexue"}]}}`
		case strings.Contains(rawURL, "/api/v3/comics"):
			return fixtureCopyList
		case strings.Contains(rawURL, "/api/v3/comic2/yiquanchaoren"):
			return `{"code":200,"results":{"comic":{"name":"一拳超人","cover":"https://sy.mangafunb.fun/cover.jpg","brief":"光头","status":{"display":"连载中"},"author":[{"name":"ONE"}],"theme":[{"name":"热血"}]},"groups":{"default":{"path_word":"default","count":2}}}}`
		case strings.Contains(rawURL, "/group/default/chapters"):
			return `{"code":200,"results":{"list":[{"uuid":"ch-1","name":"第1话"},{"uuid":"ch-2","name":"第2话"}]}}`
		case strings.Contains(rawURL, "/chapter/ch-1"):
			return `{"code":200,"results":{"chapter":{"contents":[{"url":"https://img/2.jpg"},{"url":"https://img/1.jpg"}],"words":[1,0]}}}`
		default:
			t.Fatalf("unexpected copy url: %s", rawURL)
			return ""
		}
	}))

	page, err := api.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(page.Items))
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("expected nextPage=2, got %v", page.NextPage)
	}
	if page.Items[1].ID != "yiquanchaoren" || page.Items[1].Subtitle != "村田雄介 / ONE" {
		t.Fatalf("unexpected second item: %+v", page.Items[1])
	}
	if len(page.FilterGroups) != 1 || page.FilterGroups[0].ID != "theme" || len(page.FilterGroups[0].Options) != 2 {
		t.Fatalf("unexpected filterGroups: %+v", page.FilterGroups)
	}

	detail, err := api.GetDetail(ctx, "yiquanchaoren")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Title != "一拳超人" || len(detail.Chapters) != 2 || detail.Chapters[0].ID != "ch-1" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	pages, err := api.GetChapterPages(ctx, "yiquanchaoren", "ch-1")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 2 || pages[0].URL != "https://img/1.jpg" || pages[1].URL != "https://img/2.jpg" {
		t.Fatalf("unexpected reordered pages: %+v", pages)
	}
}

func TestMyComicReadsCardsChaptersAndAuthorsTags(t *testing.T) {
	ctx := context.Background()
	page, err := NewMyComicAPI(testClientStatic(fixtureMyComicList)).Search(ctx, "一拳", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "123" || page.Items[0].Title != "一拳超人" {
		t.Fatalf("unexpected list: %+v", page.Items)
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("expected nextPage=2, got %v", page.NextPage)
	}

	detail, err := NewMyComicAPI(testClientStatic(fixtureMyComicDetail)).GetDetail(ctx, "123")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	gotTitles := []string{}
	for _, c := range detail.Chapters {
		gotTitles = append(gotTitles, c.Title)
	}
	if !reflect.DeepEqual(gotTitles, []string{"第1话", "第2话", "第3话"}) {
		t.Fatalf("unexpected chapters: %v", gotTitles)
	}
	if detail.Chapters[0].ID != "1" {
		t.Fatalf("expected first chapter id=1, got %s", detail.Chapters[0].ID)
	}
	if !reflect.DeepEqual(detail.Authors, []string{"作者甲", "作者乙"}) {
		t.Fatalf("unexpected authors: %v", detail.Authors)
	}
	if !reflect.DeepEqual(detail.Tags, []string{"热血", "冒险"}) {
		t.Fatalf("unexpected tags: %v", detail.Tags)
	}
}

func TestKalamListCategoryRawHtmlAndCfVerify(t *testing.T) {
	ctx := context.Background()
	page, err := NewKalamComicAPI(testClientStatic(fixtureKalamList)).GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "122410" || page.Items[0].Title != "漆黑魔法师" {
		t.Fatalf("unexpected items: %+v", page.Items)
	}
	if page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("expected nextPage=2, got %v", page.NextPage)
	}
	if page.Items[0].Cover == nil || !strings.HasPrefix(page.Items[0].Cover.URL, "https://image.kalaimg.top/image/cover/") {
		t.Fatalf("unexpected cover: %+v", page.Items[0].Cover)
	}

	var requestedURL string
	catAPI := NewKalamComicAPI(testClientURL(func(rawURL string) string {
		requestedURL = rawURL
		return fixtureKalamList
	}))
	if _, err := catAPI.GetComics(ctx, contract.ComicFeedPopular, 1, map[string]string{"category": KalamCategoryKorean}); err != nil {
		t.Fatalf("GetComics category: %v", err)
	}
	if requestedURL != "https://www.kalamhw.com/list/Kc/page/1.html" {
		t.Fatalf("expected Kc list url, got %s", requestedURL)
	}

	rawJSON, _ := json.Marshal(fixtureKalamDetail)
	wrapped := `<script>var rawHtml = ` + string(rawJSON) + `; var cleanHtml = rawHtml; doc.write(cleanHtml);</script>`
	detail, err := NewKalamComicAPI(testClientStatic(wrapped)).GetDetail(ctx, "67213")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Title != "海贼王" || len(detail.Chapters) != 2 || detail.Chapters[0].ID != "/chapter/67213-2-1.html" {
		t.Fatalf("unexpected kalam detail: %+v", detail)
	}

	// 验证 player_aaaa + cf_verify 二次跳转链路
	pagesAPI := NewKalamComicAPI(testClientURL(func(rawURL string) string {
		switch {
		case strings.Contains(rawURL, "/chapter/67213-2-1.html"):
			return `<script>var player_aaaa = {"url":"0123456789abcdef0123456789abcdef"};</script>`
		case strings.Contains(rawURL, "cf_verify=tok_abc"):
			return `<img class="comic-img" data-src="/image/p1.webp"><img class="comic-img" src="https://image.kalaimg.top/image/p2.webp">`
		case strings.Contains(rawURL, "/play/min/0123456789abcdef0123456789abcdef"):
			return `<script>var token = 'tok_abc'; window.location.replace(currentUrl.href);</script>`
		default:
			t.Fatalf("unexpected kalam reader url: %s", rawURL)
			return ""
		}
	}))
	pages, err := pagesAPI.GetChapterPages(ctx, "67213", "/chapter/67213-2-1.html")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 2 ||
		pages[0].URL != "https://image.kalaimg.top/image/p1.webp?cf_verify=tok_abc" ||
		pages[0].Referer != "https://image.kalaimg.top/" {
		t.Fatalf("unexpected kalam pages: %+v", pages)
	}
}

func TestComixSignsCanonicalRequest(t *testing.T) {
	crypto := NewComixCrypto()
	token := crypto.Sign("/manga", [][2]string{
		{"page", "1"},
		{"limit", "28"},
		{"order[views_total]", "desc"},
		{"content_rating[0]", "safe"},
		{"content_rating[1]", "suggestive"},
	})
	const want = "s3e.XUTzBBU4yhc6PkNP"
	if token != want {
		t.Fatalf("signature mismatch: got %q, want %q", token, want)
	}
}

func TestComixParsesAllFourRealFixturesByteForByte(t *testing.T) {
	cases := []struct {
		fixture string
		keyID   string
		prefix  string
	}{
		{"comix-apicore-x58.js", "x58", "PY6noHo3255nSLZMNLZQjiiKzcgA8mzzpo8brkCcswc="},
		{"comix-apicore-current.js", "bqr", "GrHlf7LP+MszDnF2Tkg2RQflDesqKfIHAJfmRUgrH4k="},
		{"comix-secure-d3e.js", "d3e", "8HhLpF0umzyYB1n8cshXLYcTartOt3TR5HaboqO9yBQ="},
		{"comix-secure-s3e.js", "s3e", "wSaeweMYWHY1ng6i7zZqBlV4zslpIYTzPPC/LL8UYXA="},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			source := readFixture(t, tc.fixture)
			mat, err := ParseComixMaterial(source)
			if err != nil {
				t.Fatalf("ParseComixMaterial(%s) failed: %v", tc.fixture, err)
			}
			if mat.KeyID != tc.keyID {
				t.Fatalf("keyId mismatch: got %q, want %q", mat.KeyID, tc.keyID)
			}
			if len(mat.Bytes) != 1088 {
				t.Fatalf("material size mismatch: got %d, want 1088", len(mat.Bytes))
			}
			gotPrefix := base64.StdEncoding.EncodeToString(mat.Bytes[:32])
			if gotPrefix != tc.prefix {
				t.Fatalf("prefix mismatch: got %q, want %q", gotPrefix, tc.prefix)
			}
			if tc.keyID == "s3e" {
				builtIn := NewComixCrypto().CurrentMaterial()
				if !reflect.DeepEqual(mat.Bytes, builtIn.Bytes) {
					t.Fatalf("parsed s3e 1088-byte material differs from built-in material")
				}
				sig := SignComix("/manga", [][2]string{
					{"page", "1"},
					{"limit", "28"},
					{"order[views_total]", "desc"},
					{"content_rating[0]", "safe"},
					{"content_rating[1]", "suggestive"},
				}, mat)
				if sig != "s3e.XUTzBBU4yhc6PkNP" {
					t.Fatalf("parsed s3e signature mismatch: got %q", sig)
				}
			}
		})
	}
}

func TestComixDecryptsReal153PageChapterFixtureAndCurrentEndToEnd(t *testing.T) {
	ctx := context.Background()
	legacyMat, err := ParseComixMaterial(readFixture(t, "comix-apicore-current.js"))
	if err != nil {
		t.Fatalf("parse bqr fixture: %v", err)
	}
	chapterRoot := parseJSONObj(readFixture(t, "comix-chapter.json"))
	enc := jsonTextOrEmpty(chapterRoot["e"])
	plain, err := DecryptComix(enc, legacyMat)
	if err != nil {
		t.Fatalf("DecryptComix real chapter: %v", err)
	}
	legacyPages := jsonArr(jsonAt(parseJSONObj(plain), "result", "pages", "items"))
	if len(legacyPages) != 153 {
		t.Fatalf("expected 153 decrypted pages, got %d", len(legacyPages))
	}
	firstURL := jsonTextOrEmpty(jsonObj(legacyPages[0])["url"])
	if !strings.HasPrefix(firstURL, "https://pq4.mindfuldailylife.site/hi/") {
		t.Fatalf("unexpected first decrypted page url: %s", firstURL)
	}

	crypto := NewComixCrypto()
	currentPayload := `{"result":{"pages":{"items":[{"url":"https://pq4.mindfuldailylife.site/hi/001.webp"}]}}}`
	currentBody := `{"e":"` + crypto.encryptForTest(currentPayload, 7) + `"}`
	api := NewComixAPIWithCrypto(testClientStatic(currentBody), crypto)
	pages, err := api.GetChapterPages(ctx, "9nej6", "11836211")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 1 || pages[0].URL != "https://pq4.mindfuldailylife.site/hi/001.webp" || pages[0].Referer != "" {
		t.Fatalf("unexpected pages (expected empty referer): %+v", pages)
	}
}

func TestComixListRatingsDedupBatchedPaginationRotationAndWAF(t *testing.T) {
	ctx := context.Background()

	// 1. Browse vs Search content_rating
	var requestedURLs []string
	api := NewComixAPI(testClientURL(func(rawURL string) string {
		requestedURLs = append(requestedURLs, rawURL)
		return fixtureComixList
	}))
	page, err := api.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "9nej6" || page.Items[0].Cover == nil ||
		page.Items[0].Cover.URL != "https://comix.li/images/covers/52/5b/cover.jpg" ||
		page.Items[0].Cover.Referer != "" || page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("unexpected comix list: %+v", page)
	}
	if _, err := api.Search(ctx, "the maid", 1); err != nil {
		t.Fatalf("Search: %v", err)
	}
	browseU, _ := url.Parse(requestedURLs[0])
	if browseU.Query().Get("content_rating[0]") != "safe" ||
		browseU.Query().Get("content_rating[1]") != "suggestive" ||
		browseU.Query().Get("content_rating[2]") != "" {
		t.Fatalf("unexpected browse ratings: %s", requestedURLs[0])
	}
	searchU, _ := url.Parse(requestedURLs[1])
	for i, want := range []string{"safe", "suggestive", "erotica", "pornographic"} {
		if got := searchU.Query().Get(fmt.Sprintf("content_rating[%d]", i)); got != want {
			t.Fatalf("search rating[%d] = %q, want %q", i, got, want)
		}
	}
	if searchU.Query().Get("content_rating[4]") != "" {
		t.Fatalf("unexpected extra search rating: %s", requestedURLs[1])
	}

	// 2. Detail + 5-way batched pagination + multi-scanlator dedup
	var batchPages sync.Map
	detailAPI := NewComixAPI(testClientURL(func(rawURL string) string {
		if !strings.Contains(rawURL, "/chapters?") {
			return fixtureComixDetail
		}
		u, _ := url.Parse(rawURL)
		p := u.Query().Get("page")
		batchPages.Store(p, true)
		switch p {
		case "1":
			return `{"status":"ok","result":{"items":[
				{"id":10,"number":1,"name":"Fan ES","language":"es","isOfficial":true,"votes":99},
				{"id":11,"number":1,"name":"Fan EN","language":"en","isOfficial":false,"votes":5},
				{"id":12,"number":1,"name":"Official EN","language":"en","isOfficial":true,"votes":1}
			],"meta":{"page":1,"lastPage":7,"hasNext":true}}}`
		default:
			return fmt.Sprintf(`{"status":"ok","result":{"items":[{"id":%s00,"number":%s,"name":""}],"meta":{"page":%s,"lastPage":7,"hasNext":%t}}}`, p, p, p, p != "7")
		}
	}))
	detail, err := detailAPI.GetDetail(ctx, "9nej6")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if !reflect.DeepEqual(detail.Authors, []string{"Biga (비가)"}) || !reflect.DeepEqual(detail.Tags, []string{"Action", "Adventure"}) {
		t.Fatalf("unexpected detail meta: %+v", detail)
	}
	if len(detail.Chapters) != 7 {
		t.Fatalf("expected 7 deduplicated chapters across 7 pages, got %d: %+v", len(detail.Chapters), detail.Chapters)
	}
	if detail.Chapters[0].ID != "12" || detail.Chapters[0].Title != "Ch. 1 · Official EN" {
		t.Fatalf("expected Official EN chapter to win dedup, got %+v", detail.Chapters[0])
	}
	for p := 1; p <= 7; p++ {
		if _, ok := batchPages.Load(fmt.Sprintf("%d", p)); !ok {
			t.Fatalf("expected chapter page %d to be fetched", p)
		}
	}

	// 3. Key rotation on 403 key_retired from secure-*.js
	secureScript := readFixture(t, "comix-secure-s3e.js")
	var rotRequests int32
	rotCrypto := NewComixCrypto()
	rotCrypto.SetMaterial(ComixMaterial{Bytes: make([]byte, 1088), KeyID: "old"})
	rotAPI := NewComixAPIWithCrypto(testClientFunc(func(r *http.Request) (int, string, string) {
		atomic.AddInt32(&rotRequests, 1)
		raw := r.URL.String()
		switch {
		case raw == "https://comix.li/":
			return 200, "text/html; charset=utf-8", `<link rel="modulepreload" href="/assets/build/35595e3de3c9808fc1aa70/dist/secure-tqblsl-CmiwFvGp.js">`
		case raw == "https://comix.li/assets/build/35595e3de3c9808fc1aa70/dist/secure-tqblsl-CmiwFvGp.js":
			return 200, "application/javascript; charset=utf-8", secureScript
		case strings.Contains(raw, "/api/v1/manga"):
			tok := r.URL.Query().Get("_")
			if strings.HasPrefix(tok, "old.") {
				return 403, "application/json", `{"message":"Invalid token.","code":"key_retired"}`
			}
			if tok != "s3e.XUTzBBU4yhc6PkNP" {
				t.Errorf("unexpected rotated token: %s", tok)
			}
			return 200, "application/json", fixtureComixList
		default:
			t.Errorf("unexpected rotation url: %s", raw)
			return 404, "text/plain", "not found"
		}
	}, nil, "", ""), rotCrypto)
	rotPage, err := rotAPI.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("key rotation GetComics: %v", err)
	}
	if len(rotPage.Items) != 1 || rotPage.Items[0].ID != "9nej6" {
		t.Fatalf("unexpected rotated list: %+v", rotPage)
	}
	if rotCrypto.CurrentMaterial().KeyID != "s3e" || atomic.LoadInt32(&rotRequests) != 4 {
		t.Fatalf("expected kid=s3e and 4 requests, got kid=%s reqs=%d", rotCrypto.CurrentMaterial().KeyID, rotRequests)
	}

	// 4. COMIX_WAF 403 captcha_required -> ChallengeComixWAF -> retry without returning HTML as JSON
	var wafCalls int32
	var gotChallengeKind contract.ChallengeKind
	var gotChallengeURL string
	wafHandler := challengeFunc(func(_ context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
		gotChallengeKind = req.Kind
		gotChallengeURL = req.URL
		return contract.ChallengeResult{Passed: true, HTML: "<html>home</html>"}, nil
	})
	wafAPI := NewComixAPI(testClientFunc(func(r *http.Request) (int, string, string) {
		if atomic.AddInt32(&wafCalls, 1) == 1 {
			return 403, "application/json", `{"error":"captcha_required","challenge":"/@waf/challenge"}`
		}
		return 200, "application/json", fixtureComixList
	}, wafHandler, "", ""))
	wafPage, err := wafAPI.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("COMIX_WAF retry failed: %v", err)
	}
	if gotChallengeKind != contract.ChallengeComixWAF || gotChallengeURL != "https://comix.li/@waf/challenge" {
		t.Fatalf("unexpected WAF challenge: kind=%s url=%s", gotChallengeKind, gotChallengeURL)
	}
	if len(wafPage.Items) != 1 || wafPage.Items[0].ID != "9nej6" || atomic.LoadInt32(&wafCalls) != 2 {
		t.Fatalf("unexpected WAF retry result: %+v calls=%d", wafPage, wafCalls)
	}
}

type challengeFunc func(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error)

func (f challengeFunc) Verify(ctx context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	return f(ctx, req)
}

func TestManhwaDenListSearchDetailAndReader(t *testing.T) {
	ctx := context.Background()
	listPage, err := NewManhwaDenAPI(testClientStatic(fixtureManhwaDenList)).GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	if len(listPage.Items) != 1 || listPage.Items[0].ID != "our-sunny-days" ||
		listPage.Items[0].Title != "Our Sunny Days" || listPage.Items[0].Subtitle != "Chapter 84" ||
		listPage.NextPage == nil || *listPage.NextPage != 2 {
		t.Fatalf("unexpected listPage: %+v", listPage)
	}

	searchAPI := NewManhwaDenAPI(testClientURL(func(rawURL string) string {
		if strings.Contains(rawURL, "/wp-admin/admin-ajax.php") {
			return fixtureManhwaDenSearch
		}
		return fixtureManhwaDenDetail
	}))
	searchPage, err := searchAPI.Search(ctx, "jinx", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(searchPage.Items) != 5 || searchPage.Items[0].ID != "jinx-animation" ||
		searchPage.Items[0].Cover == nil || searchPage.Items[0].Cover.URL != "https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days.jpg" ||
		searchPage.Items[3].ID != "jinx" || searchPage.NextPage != nil {
		t.Fatalf("unexpected searchPage: %+v", searchPage)
	}

	detailAPI := NewManhwaDenAPI(testClientURL(func(rawURL string) string {
		if strings.HasSuffix(rawURL, "ajax/chapters/") {
			return fixtureManhwaDenChapters
		}
		return fixtureManhwaDenDetail
	}))
	detail, err := detailAPI.GetDetail(ctx, "our-sunny-days")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Title != "Our Sunny Days" || detail.Status != "OnGoing" || len(detail.Chapters) != 2 ||
		detail.Chapters[0].Title != "Chapter 0" || detail.Chapters[0].ID != "/manga/our-sunny-days/chapter-0/" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	pages, err := NewManhwaDenAPI(testClientStatic(fixtureManhwaDenReader)).GetChapterPages(ctx, "our-sunny-days", "/manga/our-sunny-days/chapter-1/")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 2 || pages[0].URL != "https://imgpile.com/images/CXLL7a.jpg" ||
		pages[0].Referer != "https://www.manhwaden.com/manga/our-sunny-days/chapter-1/" {
		t.Fatalf("unexpected reader pages: %+v", pages)
	}
}

func TestToonzListDetailAndReader(t *testing.T) {
	ctx := context.Background()
	page, err := NewToonzAPI(testClientStatic(fixtureToonzList)).Search(ctx, "painter", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "tianchun" || page.Items[0].Title != "Tianchun" ||
		page.Items[0].Cover == nil || page.Items[0].Cover.URL != "https://toonz.to/uploads/covers/tianchun-509be99cc8_thumb.webp" ||
		page.NextPage == nil || *page.NextPage != 2 {
		t.Fatalf("unexpected toonz list: %+v", page)
	}

	detailAPI := NewToonzAPI(testClientURL(func(rawURL string) string {
		if strings.Contains(rawURL, "/api/comics/42/chapters") {
			return fixtureToonzChapters
		}
		return fixtureToonzDetail
	}))
	detail, err := detailAPI.GetDetail(ctx, "painter")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	gotCh := []string{}
	for _, c := range detail.Chapters {
		gotCh = append(gotCh, c.Title)
	}
	if detail.Title != "The Painter" || !reflect.DeepEqual(detail.Authors, []string{"Painter Author"}) ||
		!reflect.DeepEqual(gotCh, []string{"Ch. 1", "Ch. 2", "Ch. 35"}) || detail.Chapters[0].ID != "/manhwa/painter/chapter/1" {
		t.Fatalf("unexpected toonz detail: %+v", detail)
	}

	pages, err := NewToonzAPI(testClientStatic(fixtureToonzReader)).GetChapterPages(ctx, "painter", "/manhwa/painter/chapter/1")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	gotURLs := []string{}
	for _, p := range pages {
		gotURLs = append(gotURLs, p.URL)
	}
	wantURLs := []string{
		"https://toonz.to/uploads/chapters/42/3.jpg",
		"https://toonz.to/uploads/chapters/42/1.jpg",
		"https://toonz.to/uploads/pages/2.jpg",
	}
	if !reflect.DeepEqual(gotURLs, wantURLs) {
		t.Fatalf("unexpected toonz reader urls: got %v, want %v", gotURLs, wantURLs)
	}
}

func TestWebtoonsRankingSearchDetailAndReader(t *testing.T) {
	ctx := context.Background()
	api := NewWebtoonsAPI(testClientURL(func(rawURL string) string {
		if strings.HasSuffix(rawURL, "/ranking/popular") {
			return fixtureWebtoonsPopular
		}
		return fixtureWebtoonsTrending
	}))
	popular, err := api.GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("popular: %v", err)
	}
	trending, err := api.GetComics(ctx, contract.ComicFeedLatest, 1, nil)
	if err != nil {
		t.Fatalf("trending: %v", err)
	}
	search, err := NewWebtoonsAPI(testClientStatic(fixtureWebtoonsSearch)).Search(ctx, "osora", 1)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(popular.Items) != 1 || popular.Items[0].ID != "/en/fantasy/osora/list?title_no=6202" ||
		popular.Items[0].Title != "Osora" || popular.Items[0].Cover == nil ||
		popular.Items[0].Cover.URL != "https://webtoon-phinf.pstatic.net/poster.jpg" || popular.NextPage != nil {
		t.Fatalf("unexpected popular: %+v", popular)
	}
	if len(trending.Items) != 1 || trending.Items[0].Title != "Emblem Wars" {
		t.Fatalf("unexpected trending: %+v", trending)
	}
	if len(search.Items) != 1 || search.Items[0].Subtitle != "ToniRenea" || search.NextPage == nil || *search.NextPage != 2 {
		t.Fatalf("unexpected search: %+v", search)
	}

	detailAPI := NewWebtoonsAPI(testClientURL(func(rawURL string) string {
		if strings.Contains(rawURL, "/api/v1/webtoon/6202/episodes") {
			return fixtureWebtoonsEpisodes
		}
		return fixtureWebtoonsDetail
	}))
	detail, err := detailAPI.GetDetail(ctx, "/en/fantasy/osora/list?title_no=6202")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if !reflect.DeepEqual(detail.Authors, []string{"ToniRenea"}) || detail.Status != "New Episode Every Thursday" ||
		len(detail.Chapters) != 2 || detail.Chapters[0].ID != "/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	pages, err := NewWebtoonsAPI(testClientStatic(fixtureWebtoonsReader)).GetChapterPages(
		ctx,
		"/en/fantasy/osora/list?title_no=6202",
		"/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1",
	)
	if err != nil {
		t.Fatalf("pages: %v", err)
	}
	if len(pages) != 2 || pages[0].URL != "https://webtoon-phinf.pstatic.net/1.jpg" || pages[1].URL != "https://webtoon-phinf.pstatic.net/2.jpg" {
		t.Fatalf("unexpected pages: %+v", pages)
	}
}

func TestDingManhuaSearchHotDetailLoadMoreAndReader(t *testing.T) {
	ctx := context.Background()
	searchPage, err := NewDingManhuaAPI(testClientStatic(fixtureDingSearch)).Search(ctx, "一人之下", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(searchPage.Items) != 1 || searchPage.Items[0].ID != "367" || searchPage.Items[0].Title != "一人之下" ||
		searchPage.NextPage == nil || *searchPage.NextPage != 2 {
		t.Fatalf("unexpected search: %+v", searchPage)
	}

	hotPage, err := NewDingManhuaAPI(testClientStatic(fixtureDingHot)).GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("Popular: %v", err)
	}
	if len(hotPage.Items) != 1 || hotPage.Items[0].ID != "298" || hotPage.Items[0].Title != "我！天命大反派" || hotPage.NextPage != nil {
		t.Fatalf("unexpected hot: %+v", hotPage)
	}

	detail, err := NewDingManhuaAPI(testClientStatic(fixtureDingDetail)).GetDetail(ctx, "367")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	pages, err := NewDingManhuaAPI(testClientStatic(fixtureDingReader)).GetChapterPages(ctx, "367", "/chapter/367-1.html")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if !reflect.DeepEqual(detail.Authors, []string{"米二"}) || detail.Status != "连载中" ||
		len(detail.Chapters) != 2 || detail.Chapters[0].Title != "第1话" || detail.Chapters[1].Title != "第2话" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if len(pages) != 2 || pages[0].URL != "https://image1.dingmanhua.com/mh/hash/1.webp" || pages[1].URL != "https://image1.dingmanhua.com/mh/hash/2.webp" {
		t.Fatalf("unexpected pages: %+v", pages)
	}

	loadMoreAPI := NewDingManhuaAPI(testClientURL(func(rawURL string) string {
		if strings.HasSuffix(rawURL, "/comic/298") {
			return fixtureDingChapters
		}
		return fixtureDingDetailLoadMore
	}))
	fullDetail, err := loadMoreAPI.GetDetail(ctx, "298")
	if err != nil {
		t.Fatalf("loadMore detail: %v", err)
	}
	if len(fullDetail.Chapters) != 2 || fullDetail.Chapters[0].Title != "第一话 开始" ||
		fullDetail.Chapters[0].ID != "/chapter/298-200.html" || fullDetail.Chapters[1].Title != "第374话 叙旧" {
		t.Fatalf("unexpected loadMore detail: %+v", fullDetail)
	}
}

func TestLagoonListDetailAndReader(t *testing.T) {
	ctx := context.Background()
	list, err := NewLagoonScansAPI(testClientStatic(fixtureLagoonList)).GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	detail, err := NewLagoonScansAPI(testClientStatic(fixtureLagoonDetail)).GetDetail(ctx, "omniscient-readers-viewpoint")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != "omniscient-readers-viewpoint" ||
		list.Items[0].Subtitle != "Chapter 318" || list.NextPage == nil || *list.NextPage != 2 {
		t.Fatalf("unexpected list: %+v", list)
	}
	if !reflect.DeepEqual(detail.Authors, []string{"Redice", "sing N song"}) ||
		len(detail.Chapters) != 2 || detail.Chapters[0].Title != "Chapter 1" || detail.Chapters[1].Title != "Chapter 2" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	pages, err := NewLagoonScansAPI(testClientStatic(fixtureLagoonReader)).GetChapterPages(
		ctx,
		"omniscient-readers-viewpoint",
		"/omniscient-readers-viewpoint-chapter-1/",
	)
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 2 || pages[0].URL != "https://lagoonscans.com/second-1.jpg" || pages[1].URL != "https://lagoonscans.com/second-2.jpg" {
		t.Fatalf("unexpected pages: %+v", pages)
	}
}

func TestAsuraListAstroDetailAndTiledReader(t *testing.T) {
	ctx := context.Background()
	listPage, err := NewAsuraScansAPI(testClientURL(func(rawURL string) string {
		if strings.Contains(rawURL, "/api/genres") {
			return `{"data":[{"slug":"action","name":"Action"}]}`
		}
		return fixtureAsuraList
	})).GetComics(ctx, contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("GetComics: %v", err)
	}
	if len(listPage.Items) != 1 || listPage.Items[0].ID != "omniscient-readers-viewpoint" ||
		listPage.Items[0].Subtitle != "Chapter 318 · Fable" || listPage.NextPage == nil || *listPage.NextPage != 2 {
		t.Fatalf("unexpected asura list: %+v", listPage)
	}

	detail, err := NewAsuraScansAPI(testClientStatic(fixtureAsuraDetail)).GetDetail(ctx, "omniscient-readers-viewpoint")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Title != "Omniscient Reader" ||
		!reflect.DeepEqual(detail.Authors, []string{"Sing-Shong", "3B2S"}) ||
		detail.Description != "Dokja reads." ||
		len(detail.Chapters) != 2 ||
		detail.Chapters[0].Title != "Chapter 1" ||
		detail.Chapters[1].Title != "Chapter 2 · Fable" {
		t.Fatalf("unexpected asura detail: %+v", detail)
	}

	pages, err := NewAsuraScansAPI(testClientStatic(fixtureAsuraReader)).GetChapterPages(ctx, "omniscient-readers-viewpoint", "1")
	if err != nil {
		t.Fatalf("GetChapterPages: %v", err)
	}
	if len(pages) != 2 || pages[0].URL != "https://cdn.asurascans.com/plain.webp" {
		t.Fatalf("unexpected asura pages: %+v", pages)
	}
	parsedTiled, err := url.Parse(pages[1].URL)
	if err != nil {
		t.Fatalf("parse tiled url: %v", err)
	}
	const wantFrag = `{"tiles":[1,0,3,2],"tile_cols":2,"tile_rows":2}`
	if parsedTiled.Fragment != wantFrag {
		t.Fatalf("tiled fragment mismatch: got %q, want %q", parsedTiled.Fragment, wantFrag)
	}
}

func TestRepositoryOrderAndLRUTTLCache(t *testing.T) {
	repo := NewDefaultRepository(ClientFactoryOptions{})
	avail := repo.Available()
	if len(avail) != len(contract.AllComicSources) {
		t.Fatalf("expected %d sources, got %d", len(contract.AllComicSources), len(avail))
	}
	for i, want := range contract.AllComicSources {
		if avail[i].Meta().ID != want.ID {
			t.Fatalf("source[%d] = %s, want %s", i, avail[i].Meta().ID, want.ID)
		}
		got, ok := repo.Get(want.ID)
		if !ok || got.Meta().ID != want.ID {
			t.Fatalf("Get(%s) failed", want.ID)
		}
	}

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	repo.now = func() time.Time { return now }

	// 插入 16 条，访问第 0 条提升其活跃度，再插入第 17 条时应淘汰第 1 条而非第 0 条
	for i := 0; i < 16; i++ {
		repo.CacheDetail(contract.ComicSourceComix, &contract.ComicDetail{ID: fmt.Sprintf("id-%d", i), Title: fmt.Sprintf("T%d", i)})
	}
	if _, ok := repo.CachedDetail(contract.ComicSourceComix, "id-0"); !ok {
		t.Fatalf("expected id-0 hit")
	}
	repo.CacheDetail(contract.ComicSourceComix, &contract.ComicDetail{ID: "id-16", Title: "T16"})
	if _, ok := repo.CachedDetail(contract.ComicSourceComix, "id-0"); !ok {
		t.Fatalf("expected recently accessed id-0 retained")
	}
	if _, ok := repo.CachedDetail(contract.ComicSourceComix, "id-1"); ok {
		t.Fatalf("expected least recently used id-1 evicted")
	}

	// 验证 InvalidateDetail
	repo.InvalidateDetail(contract.ComicSourceComix, "id-0")
	if _, ok := repo.CachedDetail(contract.ComicSourceComix, "id-0"); ok {
		t.Fatalf("expected id-0 invalidated")
	}

	// 验证 5 分钟 TTL 过期
	now = now.Add(5*time.Minute + time.Second)
	if _, ok := repo.CachedDetail(contract.ComicSourceComix, "id-16"); ok {
		t.Fatalf("expected id-16 expired after 5m TTL")
	}

	// 验证 NewDefaultRepository 为卡拉漫画绑定 KalamUserAgent + ChallengeAccessButton
	var gotUA string
	var gotChallenge contract.ChallengeRequest
	kalamRepo := NewDefaultRepository(ClientFactoryOptions{
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				gotUA = r.Header.Get("User-Agent")
				return testHTTPResponse(r, 200, "text/html; charset=utf-8", "<html><head><title>安全验证</title></head></html>"), nil
			}),
		},
		Challenge: challengeFunc(func(_ context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
			gotChallenge = req
			return contract.ChallengeResult{Passed: true, HTML: fixtureKalamList}, nil
		}),
	})
	kalamAPI, ok := kalamRepo.Get(contract.ComicSourceKalam)
	if !ok {
		t.Fatalf("missing kalam source")
	}
	kPage, err := kalamAPI.GetComics(context.Background(), contract.ComicFeedPopular, 1, nil)
	if err != nil {
		t.Fatalf("kalam challenge flow failed: %v", err)
	}
	if gotUA != contract.KalamUserAgent {
		t.Fatalf("kalam UA mismatch: got %q, want %q", gotUA, contract.KalamUserAgent)
	}
	if gotChallenge.Kind != contract.ChallengeAccessButton || len(kPage.Items) != 1 {
		t.Fatalf("kalam challenge mismatch: kind=%s items=%d", gotChallenge.Kind, len(kPage.Items))
	}
}

const (
	fixtureCopyList = `
{"code":200,"results":{"total":30,"limit":18,"offset":0,"list":[
  {"name":"魔都精兵的奴隸","path_word":"modujingbingdenuli","author":[{"name":"竹村洋平"}],"cover":"https://sm.mangafunb.fun/cover.jpg"},
  {"name":"一拳超人","path_word":"yiquanchaoren","author":[{"name":"村田雄介"},{"name":"ONE"}],"cover":"https://sy.mangafunb.fun/cover.jpg"}
]}}`

	fixtureMyComicList = `
<div class="grid"><div class="group"><a href="/cn/comics/123">
  <img data-src="https://mycomic.com/cover.jpg" alt="一拳超人">
</a></div></div><nav role="navigation"><a rel="next" href="/cn/comics?page=2">下一页</a></nav>`

	fixtureMyComicDetail = `
<div data-flux-card><div data-flux-heading>一拳超人</div>
  <div data-flux-badge>连载中</div>
  <div>
    <div><a>作者甲</a><a>作者乙</a></div>
    <div><a>热血</a></div>
    <div><a>冒险</a></div>
  </div>
</div>
<div><div x-data="{chapters: [
  {&quot;id&quot;: 3, &quot;title&quot;: &quot;第3话&quot;},
  {&quot;id&quot;: 2, &quot;title&quot;: &quot;第2话&quot;},
  {&quot;id&quot;: 1, &quot;title&quot;: &quot;第1话&quot;}
]}"></div></div>`

	fixtureKalamList = `
<ul class="stui-vodlist clearfix"><li><div class="stui-vodlist__box">
  <a class="stui-vodlist__thumb lazyload" href="/comic/122410.html" title="漆黑魔法师"
    data-original="https://image.kalaimg.top/image/cover/63fb4d30.jpg">
    <span class="pic-text">连载中,第21话</span>
  </a>
</div></li></ul>
<ul class="stui-page__item"><li><a href="/list/All/page/2.html">下一页</a></li></ul>`

	fixtureKalamDetail = `
<html><body><h1 class="title">海贼王</h1>
  <div class="stui-content__thumb"><img data-original="https://image.kalaimg.top/image/cover/a.jpg"></div>
  <span class="detail-content">简介</span>
  <div id="playlist2"><ul class="stui-content__playlist">
    <li><a href="/chapter/67213-2-1.html">1卷</a></li>
    <li><a href="/chapter/67213-2-2.html">2卷</a></li>
  </ul></div>
</body></html>`

	fixtureComixList = `
{"status":"ok","result":{"items":[{
  "id":50370,"hid":"9nej6","title":"Return of the Blossoming Blade","latestChapter":189.2,
  "poster":{"medium":"/images/covers/52/5b/cover.jpg"}
}],"meta":{"page":1,"hasNext":true}}}`

	fixtureComixDetail = `
{"status":"ok","result":{"hid":"9nej6","title":"Return of the Blossoming Blade",
  "poster":{"medium":"/images/covers/52/5b/cover.jpg"},"authors":[{"title":"Biga (비가)"}],
  "genres":[{"title":"Action"},{"title":"Adventure"}],"status":"releasing","synopsis":"Chung Myung returns."}}`

	fixtureManhwaDenList = `
<div class="page-content-listing item-default"><div class="page-item-detail">
  <div class="item-thumb"><a href="https://www.manhwaden.com/manga/our-sunny-days/">
    <img data-src="https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days-110x150.jpg"
      src="https://www.manhwaden.com/wp-content/themes/madara/images/dflazy.jpg" alt="Our Sunny Days">
  </a></div><div class="post-title"><h3><a href="/manga/our-sunny-days/">Our Sunny Days</a></h3></div>
  <div class="list-chapter"><span class="chapter"><a>Chapter 84</a></span></div>
</div></div><div class="wp-pagenavi"><a rel="next" href="/page/2/?m_orderby=views">Next</a></div>`

	fixtureManhwaDenSearch = `
{"success":true,"data":[
  {"title":"Jinx Animation","url":"https:\/\/www.manhwaden.com\/manga\/jinx-animation\/","type":"text"},
  {"title":"Jinx Season 2","url":"https:\/\/www.manhwaden.com\/manga\/jinx-season-2\/","type":"text"},
  {"title":"Jinx Doujinshi Unfiltered","url":"https:\/\/www.manhwaden.com\/manga\/jinx-doujinshi-unfiltered\/","type":"text"},
  {"title":"Jinx","url":"https:\/\/www.manhwaden.com\/manga\/jinx\/","type":"text"},
  {"title":"Flex Appeal","url":"https:\/\/www.manhwaden.com\/manga\/flex-appeal\/","type":"text"}
]}`

	fixtureManhwaDenDetail = `
<div class="profile-manga"><div class="post-title"><h1>Our Sunny Days</h1></div>
  <div class="summary_image"><img data-src="https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days.jpg"></div>
  <div class="post-status"><div class="post-content_item"><div class="summary-content">OnGoing</div></div></div>
</div><div class="description-summary"><div class="summary__content">Sung Ho moves to a village.</div></div>
<div class="genres-content"><a>Romance</a></div><div class="tags-content"><a>Slice of Life</a></div>`

	fixtureManhwaDenChapters = `
<ul><li class="wp-manga-chapter"><a href="https://www.manhwaden.com/manga/our-sunny-days/chapter-1/">Chapter 1</a></li>
<li class="wp-manga-chapter"><a href="https://www.manhwaden.com/manga/our-sunny-days/chapter-0/">Chapter 0</a></li></ul>`

	fixtureManhwaDenReader = `
<div class="reading-content"><p><img src="https://imgpile.com/images/CXLL7a.jpg"></p>
  <p><img src="https://imgpile.com/images/CXLOPX.jpg"></p><p><img></p></div>
<div class="related-reading-img"><img src="https://www.manhwaden.com/wp-content/uploads/other.jpg"></div>`

	fixtureToonzList = `
<nav><a href="/manhwa/top-rated">Top Rated</a><a href="/manhwa/most-popular">Most Popular</a>
  <a href="/manhwa/trending">Trending</a><a href="/manhwa/most-favorited">Most Favorited</a>
  <a href="/manhwa/browse">Browse all Manhwa</a></nav>
<div class="group relative"><a class="block" href="/manhwa/tianchun">
  <div><img data-cover src="/uploads/covers/tianchun-509be99cc8_thumb.webp" alt="Tianchun"></div>
  <div>Ch.<!-- -->0.01</div><h3>Tianchun</h3></a></div>
<a rel="next" href="/manhwa/browse?sort=popular&amp;page=2">Next</a>`

	fixtureToonzDetail = `
<html><head><meta name="description" content="A painter enters another world."></head><body>
  <h1>The Painter</h1><img data-cover src="/uploads/covers/painter_thumb.webp" alt="The Painter">
  <div data-report-context data-comic-id="42"></div><a href="/author/painter-author">Painter Author</a>
  <a href="/genre/fantasy">Fantasy</a><dl><dt>Status</dt><dd>Ongoing</dd></dl>
</body></html>`

	fixtureToonzChapters = `
{"chapters":[
  {"id":2,"slug":"chapter-2","chapterNumber":"2.00","title":null},
  {"id":35,"slug":"chapter-35","chapterNumber":"35.00","title":null},
  {"id":1,"slug":"chapter-1","chapterNumber":"1.00","title":null}
]}`

	fixtureToonzReader = `
<main><img data-cover src="/uploads/covers/painter_thumb.webp">
  <img src="/branding/toonz/icon.svg"><img src="/uploads/chapters/42/1.jpg">
  <img data-src="/uploads/pages/2.jpg"><img src="https://example.com/avatar.jpg"></main>
<script>{\"chapter\":{\"images\":[{\"filename\":\"chapters/42/3.jpg\"}]}}</script>`

	fixtureWebtoonsPopular = `
<ul class="webtoon_list"><li><a href="https://www.webtoons.com/en/fantasy/osora/list?title_no=6202" class="link _ranking_title_a">
  <div class="image_wrap"><img src="https://webtoon-phinf.pstatic.net/poster.jpg"></div>
  <div class="info_text"><strong class="title">Osora</strong><div class="genre">Fantasy</div></div>
</a></li></ul>`

	fixtureWebtoonsTrending = `
<ul class="webtoon_list type_ranking"><li class="item"><a href="https://m.webtoons.com/en/action/emblem-wars/list?title_no=9595" class="link _titleItem">
  <div class="image_wrap"><img src="https://webtoon-phinf.pstatic.net/emblem.jpg"></div>
  <div class="info_text"><strong class="title">Emblem Wars</strong><div class="genre">Action</div></div>
</a></li></ul>`

	fixtureWebtoonsSearch = `
{"success":true,"result":{"webtoonResult":{"totalCount":2,"titleList":[{
  "titleNo":6202,"title":"Osora","titleGroupName":"osora","representGenre":"FANTASY",
  "thumbnailMobile":"/poster.jpg","pictureAuthorName":"ToniRenea","writingAuthorName":"ToniRenea"
}]}}}`

	fixtureWebtoonsDetail = `
<div class="detail_info_wrap"><div class="img_area"><img src="https://webtoon-phinf.pstatic.net/poster.jpg"></div>
  <div class="info_area"><strong class="subject">Osora</strong><div class="author"><a>ToniRenea</a></div>
    <a class="summary">Prince Osora's story.</a><ul class="tag_box"><li class="tag">Fantasy</li></ul>
  </div>
</div><dl class="details_area"><dt>Status</dt><dd>New Episode Every Thursday</dd></dl>`

	fixtureWebtoonsEpisodes = `
{"success":true,"result":{"episodeList":[
  {"episodeNo":1,"episodeTitle":"Chapter 1","viewerLink":"/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1"},
  {"episodeNo":2,"episodeTitle":"Chapter 2","viewerLink":"/en/fantasy/osora/chapter-2/viewer?title_no=6202&episode_no=2"}
],"nextCursor":0}}`

	fixtureWebtoonsReader = `
<script>var unrelated = {url: "https://example.com/not-a-page.jpg"};
var imageList = [
  {url: "https://webtoon-phinf.pstatic.net/1.jpg", width: 800},
  {url: "https://webtoon-phinf.pstatic.net/2.jpg", width: 800}
];</script>`

	fixtureDingSearch = `
<div class="manga-grid"><div class="manga-card"><a href="/comic/367.html">
  <div class="manga-image"><img data-src="https://image1.dingmanhua.com/mh/hash/cover.webp" src="/resource/image/loading.svg"></div>
  <div class="manga-title">一人之下</div></a></div></div>
<div class="pagination"><a href="/search?query=一人之下&amp;page=2" class="next-page pagination-btn">下一页</a></div>`

	fixtureDingHot = `
<section class="section"><div class="section-head"><h2>本周热门</h2></div><div class="manga-grid">
  <div class="manga-card"><a href="/comic/298.html"><div class="manga-image">
    <img data-src="https://image1.dingmanhua.com/mh/hash/cover.webp"><span class="chapter-badge">第374话</span>
  </div><div class="manga-title">我！天命大反派</div></a></div>
</div></section>`

	fixtureDingDetail = `
<section class="manga-info-section"><img id="mangaCover" src="https://image1.dingmanhua.com/mh/hash/cover.webp">
  <h1 id="mangaTitle">一人之下</h1><span id="mangaAuthor">米二</span>
  <div class="meta-status"><span class="meta-label">状态:</span><span>连载中</span></div>
  <div id="mangaTags"><a><span class="tag">冒险</span></a></div><p id="mangaDescription">异人之旅</p>
</section><div id="chaptersGrid">
  <a href="/chapter/367-2.html"><div class="chapter-title">第2话</div></a>
  <a href="/chapter/367-1.html"><div class="chapter-title">第1话</div></a>
</div>`

	fixtureDingDetailLoadMore = `
<h1 id="mangaTitle">我！天命大反派</h1><div id="chaptersGrid">
  <a href="/chapter/298-201.html"><div class="chapter-title">第374话 叙旧</div></a>
</div><button id="loadMoreBtn">加载更多章节</button>`

	fixtureDingChapters = `
{"code":0,"message":"","data":{"chapters":[
  {"id":201,"contentId":298,"chapterName":"第374话 叙旧","chapterNum":139,
   "chapterPath":"3022f980-781c-4c76-b571-4148640474b1"},
  {"id":200,"contentId":298,"chapterName":"第一话 开始","chapterNum":152,
   "chapterPath":"094afd99-f0b4-4b01-a96f-437542c4caaa"}
]}}`

	fixtureDingReader = `
<script>var num =eval("2")
var pasd = "https://image1.dingmanhua.com/mh/hash/"</script>`

	fixtureLagoonList = `
<div class="listupd"><div class="bs"><div class="bsx"><a href="https://lagoonscans.com/manga/omniscient-readers-viewpoint/">
  <div class="limit"><img src="https://i1.wp.com/lagoonscans.com/cover.webp"></div>
  <div class="bigor"><div class="tt">Omniscient Reader’s Viewpoint</div><div class="epxs">Chapter 318</div></div>
</a></div></div></div><div class="pagination"><a class="next page-numbers" href="/manga/?order=popular&amp;page=2">Next</a></div>`

	fixtureLagoonDetail = `
<h1 class="entry-title">Omniscient Reader’s Viewpoint</h1><div class="seriestucontl"><div class="thumb"><img src="https://i1.wp.com/lagoonscans.com/cover.webp"></div></div>
<div class="entry-content-single" itemprop="description">Dokja reads.</div>
<table class="infotable"><tr><td>Status</td><td>Ongoing</td></tr><tr><td>Author</td><td>Redice, sing N song</td></tr></table>
<div class="seriestugenre"><a>Fantasy</a></div><div id="chapterlist"><ul>
  <li data-num="2"><div class="eph-num"><a href="https://lagoonscans.com/omniscient-readers-viewpoint-chapter-2/"><span class="chapternum">Chapter 2</span></a></div></li>
  <li data-num="1"><div class="eph-num"><a href="https://lagoonscans.com/omniscient-readers-viewpoint-chapter-1/"><span class="chapternum">Chapter 1</span></a></div></li>
</ul></div>`

	fixtureLagoonReader = `
<script>ts_reader.run({"post_id":1,"defaultSource":"Server 2","sources":[
  {"source":"Server 1","images":["https:\/\/lagoonscans.com\/first.jpg"]},
  {"source":"Server 2","images":["https:\/\/lagoonscans.com\/second-1.jpg","https:\/\/lagoonscans.com\/second-2.jpg"]}
]});</script>`

	fixtureAsuraList = `
{"data":[{"id":1998,"slug":"omniscient-readers-viewpoint","title":"Omniscient Reader",
  "cover":"https://cdn.asurascans.com/cover.webp","latest_chapters":[{"number":318,"title":"Fable"}]}],
 "meta":{"total":21,"per_page":20,"has_more":true}}`

	fixtureAsuraDetail = `
<astro-island props="{&quot;title&quot;:[0,&quot;Omniscient Reader&quot;],
  &quot;coverUrl&quot;:[0,&quot;https://cdn.asurascans.com/cover.webp&quot;],
  &quot;author&quot;:[0,&quot;Sing-Shong&quot;],&quot;artist&quot;:[0,&quot;3B2S&quot;],
  &quot;description&quot;:[0,&quot;&lt;p&gt;Dokja reads.&lt;/p&gt;&quot;],&quot;status&quot;:[0,&quot;ongoing&quot;],
  &quot;type&quot;:[0,&quot;manhwa&quot;],&quot;genres&quot;:[1,[[0,{&quot;name&quot;:[0,&quot;Fantasy&quot;]}]]],
  &quot;chapters&quot;:[1,[[0,{&quot;number&quot;:[0,2],&quot;title&quot;:[0,&quot;Fable&quot;],&quot;is_premium&quot;:[0,false]}],
    [0,{&quot;number&quot;:[0,1],&quot;title&quot;:[0],&quot;is_premium&quot;:[0,false]}],
    [0,{&quot;number&quot;:[0,3],&quot;title&quot;:[0,&quot;VIP&quot;],&quot;is_premium&quot;:[0,true]}],
    [0,{&quot;number&quot;:[0,4],&quot;title&quot;:[0,&quot;Locked&quot;],&quot;is_locked&quot;:[0,true]}],
    [0,{&quot;number&quot;:[0,5],&quot;title&quot;:[0,&quot;Early&quot;],&quot;early_access_until&quot;:[0,&quot;2099-01-01T00:00:00Z&quot;]}]]]}"></astro-island>`

	fixtureAsuraReader = `
<astro-island props="{&quot;pages&quot;:[1,[
  [0,{&quot;url&quot;:[0,&quot;https://cdn.asurascans.com/plain.webp&quot;]}],
  [0,{&quot;url&quot;:[0,&quot;https://cdn.asurascans.com/tiled.webp&quot;],
    &quot;tiles&quot;:[1,[[0,1],[0,0],[0,3],[0,2]]],&quot;tile_cols&quot;:[0,2],&quot;tile_rows&quot;:[0,2]}]
]]}"></astro-island>`
)
