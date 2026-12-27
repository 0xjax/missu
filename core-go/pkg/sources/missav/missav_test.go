package missav

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

func loadFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "fixtures", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return string(data)
}

func TestApiJson(t *testing.T) {
	if !ParseSavedState(`{"saved":true}`) {
		t.Fatal("expected saved=true")
	}
	if ParseSavedState(`{"saved":false}`) {
		t.Fatal("expected saved=false")
	}
	for _, raw := range []string{`{}`, `{"saved":"yes"}`, `<html>challenge</html>`, ``} {
		if ParseSavedState(raw) {
			t.Fatalf("expected false for %q", raw)
		}
	}

	plJSON := `{"data":[{"key":"k1","name":"精选","is_added":true},{"key":"k2","name":"想看","is_added":false}]}`
	pls := ParseVideoPlaylists(plJSON)
	if len(pls) != 2 || pls[0].Key != "k1" || pls[0].Name != "精选" || !pls[0].Added || pls[1].Added {
		t.Fatalf("unexpected playlists: %+v", pls)
	}

	onlyKey := ParseVideoPlaylists(`{"data":[{"key":"only-key"}]}`)
	if len(onlyKey) != 1 || onlyKey[0].Name != "only-key" || onlyKey[0].Added {
		t.Fatalf("unexpected only-key playlist: %+v", onlyKey)
	}

	dropped := ParseVideoPlaylists(`{"data":[{"name":"没有 key"},{"key":"ok","name":"有 key"}]}`)
	if len(dropped) != 1 || dropped[0].Key != "ok" {
		t.Fatalf("expected entry without key dropped, got %+v", dropped)
	}

	for _, raw := range []string{`{"data":null}`, `{}`, `not json`} {
		if got := ParseVideoPlaylists(raw); len(got) != 0 {
			t.Fatalf("expected empty for %q, got %+v", raw, got)
		}
	}
}

func TestHomeFixture(t *testing.T) {
	rawHTML := loadFixture(t, "home-cn.html")
	sections := ParseHome(rawHTML)
	if len(sections) == 0 {
		t.Fatal("expected at least one section from home-cn.html")
	}

	var videos []contract.VideoSummary
	for _, s := range sections {
		if len(s.Videos) == 0 {
			t.Fatalf("section %s has no videos", s.ID)
		}
		videos = append(videos, s.Videos...)
	}
	if len(videos) < 10 {
		t.Fatalf("expected >= 10 videos, got %d", len(videos))
	}

	durRe := regexp.MustCompile(`^\d+:\d{2}(:\d{2})?$`)
	durCount := 0
	withPreview := 0
	foundJimmy := false
	for _, v := range videos {
		if strings.HasPrefix(v.ID, "dm") {
			t.Fatalf("expected dm prefix stripped, got id=%q", v.ID)
		}
		if !strings.HasPrefix(v.PageURL, "https://missav.ai/") {
			t.Fatalf("expected absolute pageUrl, got %q", v.PageURL)
		}
		if v.ThumbnailURL != "" && !strings.HasPrefix(v.ThumbnailURL, "https://") {
			t.Fatalf("expected https thumbnailUrl, got %q", v.ThumbnailURL)
		}
		if v.Duration != "" {
			durCount++
			if !durRe.MatchString(v.Duration) {
				t.Fatalf("invalid duration format: %q", v.Duration)
			}
		}
		if v.PreviewURL != "" {
			withPreview++
			if !strings.HasPrefix(v.PreviewURL, "https://") {
				t.Fatalf("expected https previewUrl, got %q", v.PreviewURL)
			}
			beforeQ, _, _ := strings.Cut(v.PreviewURL, "?")
			if !strings.HasSuffix(beforeQ, "/preview.mp4") {
				t.Fatalf("expected /preview.mp4 suffix, got %q", v.PreviewURL)
			}
			if !strings.Contains(v.PreviewURL, "/"+v.ID+"/") {
				t.Fatalf("previewUrl %q does not contain card id %q", v.PreviewURL, v.ID)
			}
		}
		if v.ID == "jimmy-015" {
			foundJimmy = true
			want := "https://fourhoi.com/jimmy-015/preview.mp4"
			if v.PreviewURL != want {
				t.Fatalf("jimmy-015 previewUrl = %q, want %q", v.PreviewURL, want)
			}
		}
	}
	if durCount == 0 {
		t.Fatal("expected at least one video with duration")
	}
	if withPreview < 10 {
		t.Fatalf("expected >= 10 videos with previewUrl, got %d", withPreview)
	}
	if !foundJimmy {
		t.Fatal("expected jimmy-015 card in home-cn.html")
	}
	if got := ParseListSort(rawHTML); got != contract.SortDefault {
		t.Fatalf("expected empty sort on home page, got %q", got)
	}
}

func TestNavFixture(t *testing.T) {
	rawHTML := loadFixture(t, "home-cn.html")
	groups := ParseNav(rawHTML)
	if len(groups) == 0 {
		t.Fatal("expected nav groups from home-cn.html")
	}

	titles := make(map[string][]string, len(groups))
	dmPathRe := regexp.MustCompile(`^dm\d+`)
	for _, g := range groups {
		if _, dup := titles[g.Title]; dup {
			t.Fatalf("duplicate nav group title %q", g.Title)
		}
		seenPath := make(map[string]bool)
		var paths []string
		for _, item := range g.Items {
			if strings.TrimSpace(item.Name) == "" {
				t.Fatalf("blank nav item name in group %q", g.Title)
			}
			if !strings.HasPrefix(item.Path, "/") || dmPathRe.MatchString(strings.TrimPrefix(item.Path, "/")) {
				t.Fatalf("unnormalized nav path %q", item.Path)
			}
			if strings.Contains(item.Path, "bit.ly") || strings.HasPrefix(item.Path, "http") {
				t.Fatalf("external link leaked into nav: %q", item.Path)
			}
			if seenPath[item.Path] {
				t.Fatalf("duplicate nav path %q in group %q", item.Path, g.Title)
			}
			seenPath[item.Path] = true
			paths = append(paths, item.Path)
		}
		titles[g.Title] = paths
	}

	for _, expected := range []string{"觀看日本 AV", "素人", "無碼影片", "亞洲 AV"} {
		if _, ok := titles[expected]; !ok {
			t.Fatalf("missing nav group %q", expected)
		}
	}

	assertContains := func(groupTitle string, want ...string) {
		t.Helper()
		set := make(map[string]bool)
		for _, p := range titles[groupTitle] {
			set[p] = true
		}
		for _, w := range want {
			if !set[w] {
				t.Fatalf("group %q missing path %q (have %v)", groupTitle, w, titles[groupTitle])
			}
		}
	}
	assertContains("觀看日本 AV", "/new", "/actresses/ranking")
	assertContains("素人", "/siro")
	assertContains("無碼影片", "/fc2", "/heyzo")
	assertContains("亞洲 AV", "/klive", "/clive")
}

func TestHomeParserSyntheticAndGhostCardFilter(t *testing.T) {
	fixture := `
		<html><body>
		  <div class="section">
		    <div class="row">
		      <div class="title-row"><h2>最近更新</h2></div>
		      <a href="/cn/new">更多</a>
		    </div>
		    <div class="card">
		      <div class="thumbnail group">
		        <a href="/cn/abc-123"><img data-src="//img.example.com/a.jpg"></a>
		        <span class="absolute bottom-1 left-1">中文字幕</span>
		        <span class="absolute bottom-1 right-1">1:23</span>
		      </div>
		      <a class="text-secondary">Title A</a>
		    </div>
		    <div class="card">
		      <div class="thumbnail group">
		        <a href="/cn/def-456"><img src="https://img.example.com/b.jpg"></a>
		        <span class="absolute bottom-1 right-1">2:00:00</span>
		      </div>
		      <a class="text-secondary">Title B</a>
		    </div>
		  </div>
		</body></html>`

	sections := ParseHome(fixture)
	if len(sections) != 1 || sections[0].ID != "new" || sections[0].MorePath != "/cn/new" || len(sections[0].Videos) != 2 {
		t.Fatalf("unexpected sections: %+v", sections)
	}
	first := sections[0].Videos[0]
	if first.ID != "abc-123" || first.Title != "Title A" || first.ThumbnailURL != "https://img.example.com/a.jpg" ||
		first.Duration != "1:23" || len(first.Badges) != 1 || first.Badges[0] != "中文字幕" {
		t.Fatalf("unexpected first card: %+v", first)
	}

	// 空结果页幽灵卡片过滤
	ghostHTML := `
		<html><body>
		  <div class="card">
		    <div class="thumbnail group"><a href="https://missav.ai/#"></a></div>
		    <a class="text-secondary">missav.ai</a>
		  </div>
		  <div class="card">
		    <div class="thumbnail group"><a href="/cn/hublk-105"></a></div>
		    <a class="text-secondary">HUBLK-105</a>
		  </div>
		  <div class="card">
		    <div class="thumbnail group">
		      <a href="/cn/sone-001"><img data-src="//i/sone.jpg"></a>
		    </div>
		    <a class="text-secondary">SONE-001</a>
		  </div>
		</body></html>`
	cards := ParseVideoCardsHTML(ghostHTML)
	if len(cards) != 1 || cards[0].ID != "sone-001" {
		t.Fatalf("expected only sone-001, got %+v", cards)
	}
}

func TestListSortParsing(t *testing.T) {
	makeItem := func(val, label string) string {
		return "<a\n    href=\"https://missav.ai/cn/siro?sort=" + val + "\"\n    class=\"text-nord0 block px-4 py-2 text-sm leading-5 hover:bg-nord4\"\n>\n    " + label + "\n</a>"
	}
	makePage := func(header string, items []string) string {
		return "<div>\n<span>" + header + "</span>\n<svg x-show=\"showDropdown !== 'sort'\" class=\"ml-1 h-5 w-5\"></svg>\n</div>\n<div x-cloak x-show=\"showDropdown === 'sort'\">\n" + strings.Join(items, "\n") + "\n</div>"
	}

	zhItems := []string{
		makeItem("released_at", "发行日期"),
		makeItem("published_at", "最近更新"),
		makeItem("saved", "收藏数"),
		makeItem("today_views", "今日浏览数"),
		makeItem("weekly_views", "本週浏览数"),
		makeItem("monthly_views", "本月浏览数"),
		makeItem("views", "总浏览数"),
	}

	if got := ParseListSort(makePage("排序: 发行日期", zhItems)); got != contract.SortReleasedAt {
		t.Fatalf("got %q, want %q", got, contract.SortReleasedAt)
	}
	if got := ParseListSort(makePage("排序: 本週浏览数", zhItems)); got != contract.SortWeeklyViews {
		t.Fatalf("got %q, want %q", got, contract.SortWeeklyViews)
	}
	if got := ParseListSort(makePage("並び替え: 本月浏览数", zhItems)); got != contract.SortMonthlyViews {
		t.Fatalf("got %q, want %q", got, contract.SortMonthlyViews)
	}

	// 筛选生效时 `&amp;sort=` 解析
	filtered := make([]string, len(zhItems))
	for i, it := range zhItems {
		filtered[i] = strings.ReplaceAll(it, "?sort=", "?filters=chinese-subtitle&amp;sort=")
	}
	if got := ParseListSort(makePage("排序: 今日浏览数", filtered)); got != contract.SortTodayViews {
		t.Fatalf("got %q, want %q for &amp;sort=", got, contract.SortTodayViews)
	}

	if got := ParseListSort(makePage("排序: 不存在的档", zhItems)); got != contract.SortDefault {
		t.Fatalf("expected empty sort for unknown label, got %q", got)
	}
	if got := ParseListSort("<div><span>排序: 发行日期</span></div>"); got != contract.SortDefault {
		t.Fatalf("expected empty sort without dropdown, got %q", got)
	}
}

func TestDetailFixture(t *testing.T) {
	rawHTML := loadFixture(t, "detail.html")
	detail := ParseDetail(rawHTML, "sone-955")

	if detail.Title == "" || detail.Title == "sone-955" {
		t.Fatalf("expected parsed title, got %q", detail.Title)
	}
	wantM3U8 := "https://surrit.com/99c34382-0963-4113-89ab-58dc7c3ea346/playlist.m3u8"
	if detail.PlaybackURL != wantM3U8 {
		t.Fatalf("playbackUrl = %q, want %q", detail.PlaybackURL, wantM3U8)
	}
	if len(detail.Info) < 5 {
		t.Fatalf("expected >= 5 info rows, got %d", len(detail.Info))
	}
	if detail.InternalID == "" {
		t.Fatal("expected internalId from detail.html")
	}
	if !strings.HasPrefix(detail.ThumbnailURL, "https://") {
		t.Fatalf("expected https thumbnailUrl, got %q", detail.ThumbnailURL)
	}

	preview := detail.SeekPreview
	if preview == nil {
		t.Fatal("expected SeekPreviewSpec from detail.html")
	}
	if preview.FrameCount != 3575 || preview.FrameWidth != 300 || preview.FrameHeight != 168 ||
		preview.Columns != 6 || preview.Rows != 6 || len(preview.SpriteURLs) != 100 {
		t.Fatalf("unexpected SeekPreviewSpec: %+v", preview)
	}
	wantFirstSprite := "https://surrit.com/99c34382-0963-4113-89ab-58dc7c3ea346/seek/_0.jpg"
	if preview.SpriteURLs[0] != wantFirstSprite {
		t.Fatalf("first sprite = %q, want %q", preview.SpriteURLs[0], wantFirstSprite)
	}

	// 验证 FrameAt 映射与 Kotlin 一致
	spec := &contract.SeekPreviewSpec{
		FrameCount:  100,
		FrameWidth:  300,
		FrameHeight: 168,
		Columns:     2,
		Rows:        2,
		SpriteURLs:  make([]string, 25),
	}
	for i := range spec.SpriteURLs {
		spec.SpriteURLs[i] = "https://example.com/_" + string(rune('0'+i/10)) + string(rune('0'+i%10)) + ".jpg"
	}
	spec.SpriteURLs[0] = "https://example.com/_0.jpg"
	spec.SpriteURLs[3] = "https://example.com/_3.jpg"
	spec.SpriteURLs[24] = "https://example.com/_24.jpg"

	if f := spec.FrameAt(0, 100_000); f == nil || f.URL != "https://example.com/_0.jpg" {
		t.Fatalf("frameAt(0) = %+v", f)
	}
	if f := spec.FrameAt(12_500, 100_000); f == nil || f.URL != "https://example.com/_3.jpg" || f.X != 0 || f.Y != 0 {
		t.Fatalf("frameAt(12500) = %+v", f)
	}
	if f := spec.FrameAt(100_000, 100_000); f == nil || f.URL != "https://example.com/_24.jpg" || f.X != 300 || f.Y != 168 {
		t.Fatalf("frameAt(100000) = %+v", f)
	}
}

func TestSearchFixture(t *testing.T) {
	rawHTML := loadFixture(t, "search.html")
	list := ParseVideoList(rawHTML, 1)
	if len(list.Videos) == 0 {
		t.Fatal("expected non-empty search results")
	}
	if list.NextPage == nil || *list.NextPage != 2 {
		t.Fatalf("expected nextPage=2, got %v", list.NextPage)
	}
	for _, v := range list.Videos {
		if strings.Contains(v.ID, "/") {
			t.Fatalf("video id contains slash: %q", v.ID)
		}
		if !strings.HasPrefix(v.PageURL, "https://missav.ai/") {
			t.Fatalf("non-absolute pageUrl: %q", v.PageURL)
		}
	}

	last := ParseVideoList(rawHTML, 99)
	if last.NextPage != nil {
		t.Fatalf("expected nil nextPage for page 99, got %d", *last.NextPage)
	}
}

func TestDirectoryParserAndFixture(t *testing.T) {
	actressesHTML := `
		<html><body>
		  <div class="grid">
		    <div class="card">
		      <a class="text-nord13" href="/cn/actresses/波多野结衣">
		        <img data-src="//fourhoi.com/actress/hatano.jpg">
		        波多野结衣 5714 条影片 2008 出道
		      </a>
		    </div>
		    <div class="card">
		      <a class="text-nord13" href="/cn/actresses/大槻响">大槻响 3616 条影片 2009 出道</a>
		    </div>
		    <div class="card">
		      <a class="text-nord13" href="/cn/actresses/unknown">未 22 条影片</a>
		    </div>
		    <div class="card">
		      <a class="text-nord13" href="/cn/actresses/ranking">女优排行</a>
		    </div>
		    <div class="card">
		      <a class="text-nord13" href="/cn/genres/高清">高清 292552 条影片</a>
		    </div>
		    <div class="card">
		      <a href="/cn/actresses/波多野结衣?page=2">下一页</a>
		    </div>
		  </div>
		</body></html>`

	res := ParseDirectory(actressesHTML, "actresses", 1)
	if len(res.Items) != 3 || res.Items[0].Name != "波多野结衣" || res.Items[1].Name != "大槻响" || res.Items[2].Name != "未" {
		t.Fatalf("unexpected actress items: %+v", res.Items)
	}
	if res.Items[0].CountText != "5714 条影片" || res.Items[0].DebutText != "2008 出道" {
		t.Fatalf("unexpected count/debut: %+v", res.Items[0])
	}
	if res.Items[0].ImageURL != "https://fourhoi.com/actress/hatano.jpg" {
		t.Fatalf("unexpected imageUrl: %q", res.Items[0].ImageURL)
	}
	if res.NextPage == nil || *res.NextPage != 2 {
		t.Fatalf("expected nextPage=2, got %v", res.NextPage)
	}

	// 父元素条数兜底
	genreHTML := `<html><body><div class="card"><a class="text-nord13" href="/cn/genres/高清">高清</a><span>292596 条影片</span></div></body></html>`
	genreRes := ParseDirectory(genreHTML, "genres", 1)
	if len(genreRes.Items) != 1 || genreRes.Items[0].CountText != "292596 条影片" || genreRes.Items[0].DebutText != "" {
		t.Fatalf("unexpected genre fallback: %+v", genreRes.Items)
	}

	// 同路径最长名字胜出
	dupHTML := `<html><body><a class="text-nord13" href="/cn/actresses/abc">某</a><a class="text-nord13" href="/cn/actresses/abc">某女优全名 12 条影片</a></body></html>`
	dupRes := ParseDirectory(dupHTML, "actresses", 1)
	if len(dupRes.Items) != 1 || dupRes.Items[0].Name != "某女优全名" {
		t.Fatalf("unexpected dedup: %+v", dupRes.Items)
	}

	// 多语言计数后缀
	i18nHTML := `<html><body>
		<a class="text-nord13" href="/actresses/a">Aoi 123 條影片</a>
		<a class="text-nord13" href="/ja/actresses/b">葵 45 本の動画</a>
		<a class="text-nord13" href="/en/actresses/c">Aoi 67 videos</a>
	</body></html>`
	i18nRes := ParseDirectory(i18nHTML, "actresses", 1)
	if len(i18nRes.Items) != 3 || i18nRes.Items[0].Name != "Aoi" || i18nRes.Items[1].Name != "葵" || i18nRes.Items[2].Name != "Aoi" {
		t.Fatalf("unexpected i18n names: %+v", i18nRes.Items)
	}

	// 真实厂商目录 fixture
	makersHTML := loadFixture(t, "directory-makers.html")
	makers := ParseDirectory(makersHTML, "makers", 1)
	if len(makers.Items) < 10 {
		t.Fatalf("expected >= 10 makers, got %d", len(makers.Items))
	}
	for _, it := range makers.Items {
		if !strings.HasPrefix(it.Path, "/makers/") || strings.TrimSpace(it.Name) == "" {
			t.Fatalf("invalid maker item: %+v", it)
		}
	}
}

func TestPlaylistAndFormFixtures(t *testing.T) {
	playlistsHTML := loadFixture(t, "playlists.html")
	playlists := ParsePlaylists(playlistsHTML)
	if len(playlists) == 0 {
		t.Fatal("expected playlists from playlists.html")
	}
	dateRe := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	for _, p := range playlists {
		if !strings.HasPrefix(p.Path, "/playlists/") || p.Path == "/playlists/create" || strings.Contains(p.ID, "/") || p.Name == "" {
			t.Fatalf("invalid playlist summary: %+v", p)
		}
	}
	first := playlists[0]
	if first.Visibility == "" || !dateRe.MatchString(first.UpdatedAt) || strings.Contains(first.Name, first.Visibility) {
		t.Fatalf("unexpected first playlist metadata: %+v", first)
	}

	detailHTML := `
		<html><body>
		  <h1>片单：我的精选</h1>
		  <div>
		    <div class="thumbnail group">
		      <a href="/cn/sone-955">
		        <img data-src="//fourhoi.com/sone-955/cover-n.jpg">
		        <span class="bottom-1 left-1">中文字幕</span>
		        <span class="bottom-1 right-1">1:58:57</span>
		      </a>
		    </div>
		    <a class="text-secondary" href="/cn/sone-955">SONE-955 示例标题</a>
		  </div>
		</body></html>`
	pd := ParsePlaylistDetail(detailHTML)
	if pd.Name != "我的精选" || len(pd.Videos) != 1 || pd.Videos[0].ID != "sone-955" || pd.Videos[0].Duration != "1:58:57" {
		t.Fatalf("unexpected playlist detail: %+v", pd)
	}

	createHTML := loadFixture(t, "playlist-create.html")
	createForm := ParseCreateForm(createHTML)
	if createForm == nil {
		t.Fatal("expected create form from playlist-create.html")
	}
	if createForm.NameField != "name" || strings.TrimSpace(createForm.Fields["_token"]) == "" || createForm.Fields["is_public"] != "0" {
		t.Fatalf("unexpected create form: nameField=%q is_public=%q hasToken=%v", createForm.NameField, createForm.Fields["is_public"], createForm.Fields["_token"] != "")
	}
	if _, ok := createForm.Fields["description"]; !ok {
		t.Fatal("expected description key in create form fields")
	}

	editHTML := loadFixture(t, "playlist-edit.html")
	editPage := ParseEditForm(editHTML)
	if editPage == nil {
		t.Fatal("expected edit page from playlist-edit.html")
	}
	if editPage.Name != "test" || editPage.IsPublic {
		t.Fatalf("unexpected edit current values: name=%q isPublic=%v", editPage.Name, editPage.IsPublic)
	}
	if editPage.Update.NameField != "name" || editPage.Update.Fields["_token"] == "" || editPage.Update.Action != "" {
		t.Fatalf("unexpected update form: nameField=%q action=%q", editPage.Update.NameField, editPage.Update.Action)
	}
	if _, hasMethod := editPage.Update.Fields["_method"]; hasMethod {
		t.Fatal("update form must not contain _method")
	}
	if editPage.DeleteFields["_method"] != "delete" || editPage.DeleteFields["_token"] == "" || !strings.Contains(editPage.DeleteAction, "/playlists/") {
		t.Fatalf("unexpected delete form: action=%q method=%q", editPage.DeleteAction, editPage.DeleteFields["_method"])
	}
	dto := editPage.ToContract()
	if dto.Name != "test" || dto.Token == "" || dto.DeleteToken == "" || dto.DeleteURL == "" {
		t.Fatalf("unexpected contract DTO: %+v", dto)
	}

	if ParseCreateForm("<html><body>no form</body></html>") != nil || ParseEditForm("<html><body>no form</body></html>") != nil {
		t.Fatal("expected nil when page has no form")
	}
}

type fakeChallenge struct {
	calls []contract.ChallengeRequest
	fn    func(req contract.ChallengeRequest) (contract.ChallengeResult, error)
}

func (f *fakeChallenge) Verify(_ context.Context, req contract.ChallengeRequest) (contract.ChallengeResult, error) {
	f.calls = append(f.calls, req)
	return f.fn(req)
}

type memCredentials struct {
	creds   *contract.Credentials
	cleared bool
}

func (m *memCredentials) Load() (*contract.Credentials, error) { return m.creds, nil }
func (m *memCredentials) Save(c contract.Credentials) error    { cp := c; m.creds = &cp; return nil }
func (m *memCredentials) Clear() error                         { m.creds = nil; m.cleared = true; return nil }

func TestMissavAPIAuthChallengeAndEndpoints(t *testing.T) {
	ctx := context.Background()
	jar, err := netx.NewDiskCookieJar("")
	if err != nil {
		t.Fatal(err)
	}

	var (
		loginCount      int
		savedViewCalls  int
		createdFormBody url.Values
		deletedFormBody url.Values
		removedPath     string
		searchPath      string
		actressQuery    string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/cn/api/login":
			loginCount++
			if len(r.Cookies()) > 0 {
				t.Errorf("login must clear cookies before POST, got %v", r.Cookies())
			}
			raw, _ := io.ReadAll(r.Body)
			var payload map[string]any
			_ = json.Unmarshal(raw, &payload)
			if payload["password"] == "wrong" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "missav_session", Value: "valid", Path: "/"})
			_, _ = w.Write([]byte(`{"user":{"name":"tester"}}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/items/999/view":
			savedViewCalls++
			cookie, err := r.Cookie("missav_session")
			if err != nil || cookie.Value != "valid" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"saved":true}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api/items/999/save":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))

		case r.Method == http.MethodDelete && r.URL.Path == "/api/playlists/pl1/sone-955":
			removedPath = r.URL.Path
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodGet && r.URL.Path == "/cn/challenge-page":
			w.Header().Set("cf-mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<title>Just a moment...</title>`))

		case r.Method == http.MethodGet && r.URL.Path == "/cn/playlists/create":
			_, _ = w.Write([]byte(`<form action=""><input type="hidden" name="_token" value="tok1"><input type="text" name="name"><textarea name="description"></textarea><input type="radio" name="is_public" value="0" checked></form>`))

		case r.Method == http.MethodPost && r.URL.Path == "/cn/playlists/create":
			_ = r.ParseForm()
			createdFormBody = r.PostForm
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodGet && r.URL.Path == "/cn/playlists/pl1/edit":
			_, _ = w.Write([]byte(`<form action=""><input type="hidden" name="_token" value="tokU"><input type="text" name="name" value="old"><textarea name="description">desc</textarea></form><form action="/cn/playlists/pl1"><input type="hidden" name="_method" value="delete"><input type="hidden" name="_token" value="tokD"></form>`))

		case r.Method == http.MethodPost && r.URL.Path == "/cn/playlists/pl1":
			_ = r.ParseForm()
			deletedFormBody = r.PostForm
			w.WriteHeader(http.StatusOK)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/cn/search/"):
			searchPath = r.URL.RequestURI()
			_, _ = w.Write([]byte(`<html><body></body></html>`))

		case r.Method == http.MethodGet && r.URL.Path == "/cn/actresses":
			actressQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`<html><body></body></html>`))

		case r.Method == http.MethodGet && r.URL.Path == "/cn/logout":
			http.Redirect(w, r, "/", http.StatusFound)

		case r.URL.Path == "/":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<html>home</html>`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := contract.NewRuntimeConfig()
	client := netx.NewMissavHTTPClient(netx.MissavClientOptions{
		HTTPClient: srv.Client(),
		CookieJar:  jar,
		Config:     cfg,
		BaseURL:    srv.URL,
	})
	challenge := &fakeChallenge{
		fn: func(req contract.ChallengeRequest) (contract.ChallengeResult, error) {
			return contract.ChallengeResult{Passed: true, HTML: "<html>recovered</html>"}, nil
		},
	}
	creds := &memCredentials{creds: &contract.Credentials{Email: "u@example.com", Password: "secret"}}
	api := NewAPI(APIOptions{Client: client, Challenge: challenge, Credentials: creds})

	// 1. Login 401 -> ErrInvalidCredentials
	jar.Import([]contract.CookieDTO{{Name: "stale", Value: "1", Domain: "127.0.0.1", Path: "/"}})
	if _, err := api.Login(ctx, "u@example.com", "wrong"); !contract.HasCode(err, contract.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// 2. withAuthRetry: IsSaved 首次 401 -> 自动重登 -> 二次成功
	saved, err := api.IsSaved(ctx, "999")
	if err != nil || !saved {
		t.Fatalf("expected saved=true after auto relogin, got saved=%v err=%v", saved, err)
	}
	if savedViewCalls != 2 || loginCount != 2 {
		t.Fatalf("expected 2 view calls and 2 login attempts, got view=%d login=%d", savedViewCalls, loginCount)
	}

	// 3. Challenge page 返回 HTML 直接消费
	htmlStr, err := api.HTML(ctx, "/challenge-page")
	if err != nil || htmlStr != "<html>recovered</html>" {
		t.Fatalf("expected recovered HTML, got %q err=%v", htmlStr, err)
	}
	if len(challenge.calls) != 1 || !strings.HasSuffix(challenge.calls[0].URL, "/cn/challenge-page") {
		t.Fatalf("unexpected challenge calls: %+v", challenge.calls)
	}

	// 4. Blade 表单新建与删除片单
	desc := "my desc"
	if err := api.CreatePlaylist(ctx, "favs", true, &desc); err != nil {
		t.Fatalf("CreatePlaylist failed: %v", err)
	}
	if createdFormBody.Get("_token") != "tok1" || createdFormBody.Get("name") != "favs" ||
		createdFormBody.Get("is_public") != "1" || createdFormBody.Get("description") != "my desc" {
		t.Fatalf("unexpected create form body: %v", createdFormBody)
	}

	if err := api.DeletePlaylist(ctx, "pl1"); err != nil {
		t.Fatalf("DeletePlaylist failed: %v", err)
	}
	if deletedFormBody.Get("_method") != "delete" || deletedFormBody.Get("_token") != "tokD" {
		t.Fatalf("unexpected delete form body: %v", deletedFormBody)
	}

	// 5. RemovePlaylistItem / SearchVideos / GetActresses
	if err := api.RemovePlaylistItem(ctx, "pl1", "sone-955"); err != nil || removedPath != "/api/playlists/pl1/sone-955" {
		t.Fatalf("RemovePlaylistItem failed: path=%q err=%v", removedPath, err)
	}
	if _, err := api.SearchVideos(ctx, "SONE 955", 2, contract.SortSaved, contract.FilterChineseSubtitle); err != nil {
		t.Fatalf("SearchVideos failed: %v", err)
	}
	if searchPath != "/cn/search/SONE%20955?sort=saved&filters=chinese-subtitle&page=2" {
		t.Fatalf("unexpected search URI: %q", searchPath)
	}
	if _, err := api.GetActresses(ctx, 2, contract.ActressSortVideos, map[string]string{"age": "0-20", "cup": ""}); err != nil {
		t.Fatalf("GetActresses failed: %v", err)
	}
	if actressQuery != "sort=videos&age=0-20&page=2" {
		t.Fatalf("unexpected actress query: %q", actressQuery)
	}

	// 6. Logout 清空 cookies，ReloginWithRemembered 密码失效时清理凭据
	api.Logout(ctx)
	creds.creds = &contract.Credentials{Email: "u@example.com", Password: "wrong"}
	if api.ReloginWithRemembered(ctx) {
		t.Fatal("expected relogin failure for wrong password")
	}
	if !creds.cleared {
		t.Fatal("expected credentials cleared after ErrInvalidCredentials")
	}
}
