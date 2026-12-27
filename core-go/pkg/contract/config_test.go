package contract

import "testing"

func TestLocalizedPathAndContentPath(t *testing.T) {
	cases := []struct {
		raw, lang, want string
	}{
		{"/new", "cn", "/cn/new"},
		{"/dm247/cn/new?sort=views", "cn", "/cn/new?sort=views"},
		{"/cn/new", "tw", "/new"},
		{"/", "cn", "/cn"},
		{"/", "tw", "/"},
		{"/en/actresses/abc", "ja", "/ja/actresses/abc"},
	}
	for _, tc := range cases {
		if got := LocalizedPathFor(tc.raw, tc.lang); got != tc.want {
			t.Errorf("LocalizedPathFor(%q, %q) = %q, want %q", tc.raw, tc.lang, got, tc.want)
		}
	}
	if got := ContentPath("/dm12/cn/playlists/9?page=2"); got != "/playlists/9" {
		t.Errorf("ContentPath = %q, want /playlists/9", got)
	}
}

func TestVideoListPathAndSortGroup(t *testing.T) {
	if got := VideoListPath("/today-hot", 1, SortDefault, FilterAll); got != "/today-hot" {
		t.Errorf("got %q", got)
	}
	if got := VideoListPath("/today-hot", 2, SortWeeklyViews, FilterChineseSubtitle); got != "/today-hot?sort=weekly_views&filters=chinese-subtitle&page=2" {
		t.Errorf("got %q", got)
	}
	if got := VideoListPath("/search/abc?foo=1", 3, SortViews, FilterAll); got != "/search/abc?foo=1&sort=views&page=3" {
		t.Errorf("got %q", got)
	}
	if got := VideoListSortGroup("/dm9/cn/actresses/RARA"); got != "/actresses/…" {
		t.Errorf("got %q", got)
	}
	if got := VideoListSortGroup("/cn/today-hot"); got != "/today-hot" {
		t.Errorf("got %q", got)
	}
}

func TestSeekPreviewFrameAt(t *testing.T) {
	spec := &SeekPreviewSpec{
		FrameCount:  3575,
		FrameWidth:  160,
		FrameHeight: 90,
		Columns:     5,
		Rows:        5,
		SpriteURLs:  make([]string, 143),
	}
	spec.SpriteURLs[0] = "s0.jpg"
	spec.SpriteURLs[1] = "s1.jpg"
	f0 := spec.FrameAt(0, 3575_000)
	if f0 == nil || f0.URL != "s0.jpg" || f0.X != 0 || f0.Y != 0 {
		t.Fatalf("unexpected frame 0: %+v", f0)
	}
	f26 := spec.FrameAt(26_000, 3575_000)
	if f26 == nil || f26.URL != "s1.jpg" || f26.X != 160 || f26.Y != 0 {
		t.Fatalf("unexpected frame 26: %+v", f26)
	}
}
