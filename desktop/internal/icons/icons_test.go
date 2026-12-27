package icons

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAllIconsParseCleanly(t *testing.T) {
	names := AllNames()
	if len(names) < 50 {
		t.Fatalf("expected full Missu icon catalog, got only %d icons", len(names))
	}

	for _, name := range names {
		raw, ok := RawSVG(name)
		if !ok || raw == "" {
			t.Fatalf("icon %q returned empty RawSVG", name)
		}
		parsed, err := ui.ParseSVG([]byte(raw))
		if err != nil {
			t.Fatalf("ui.ParseSVG(%q) failed: %v", name, err)
		}
		if parsed == nil {
			t.Fatalf("ui.ParseSVG(%q) returned nil", name)
		}
		if unsup := parsed.Unsupported(); len(unsup) > 0 {
			t.Fatalf("icon %q uses unsupported SVG features: %v", name, unsup)
		}
		w, h := parsed.Size()
		if w != 24 || h != 24 {
			t.Fatalf("icon %q canvas size = %.1fx%.1f, want 24x24", name, w, h)
		}
		cached := ByName(name)
		if cached == nil {
			t.Fatalf("ByName(%q) returned nil", name)
		}
		if ByName(name) != cached {
			t.Fatalf("ByName(%q) did not reuse cached *ui.SVG", name)
		}
	}
}

func TestRequiredGettersAndFallback(t *testing.T) {
	getters := []struct {
		name string
		fn   func() *ui.SVG
	}{
		{"Home", Home},
		{"HomeFilled", HomeFilled},
		{"Explore", Explore},
		{"ExploreFilled", ExploreFilled},
		{"Person", Person},
		{"PersonFilled", PersonFilled},
		{"Book", Book},
		{"MenuBook", MenuBook},
		{"AutoStories", AutoStories},
		{"Movie", Movie},
		{"LiveTv", LiveTv},
		{"Animation", Animation},
		{"School", School},
		{"Explicit", Explicit},
		{"Lock", Lock},
		{"Search", Search},
		{"Tune", Tune},
		{"LibraryBooks", LibraryBooks},
		{"Bookmarks", Bookmarks},
		{"BookmarksFilled", BookmarksFilled},
		{"History", History},
		{"Favorite", Favorite},
		{"FavoriteBorder", FavoriteBorder},
		{"PlaylistAdd", PlaylistAdd},
		{"PlaylistPlay", PlaylistPlay},
		{"Settings", Settings},
		{"BarChart", BarChart},
		{"ArrowBack", ArrowBack},
		{"Close", Close},
		{"Refresh", Refresh},
		{"ExpandMore", ExpandMore},
		{"ExpandLess", ExpandLess},
		{"PlayArrow", PlayArrow},
		{"Pause", Pause},
		{"Fullscreen", Fullscreen},
		{"FullscreenExit", FullscreenExit},
		{"VolumeUp", VolumeUp},
		{"VolumeOff", VolumeOff},
		{"SkipNext", SkipNext},
		{"SkipPrevious", SkipPrevious},
		{"Brightness6", Brightness6},
		{"FormatSize", FormatSize},
		{"ViewColumn", ViewColumn},
		{"Pin", Pin},
		{"PinFilled", PinFilled},
		{"Delete", Delete},
		{"Edit", Edit},
		{"Add", Add},
		{"Check", Check},
		{"Warning", Warning},
		{"Info", Info},
		{"Keyboard", Keyboard},
		{"DarkMode", DarkMode},
		{"LightMode", LightMode},
		{"Translate", Translate},
		{"OpenInNew", OpenInNew},
	}

	for _, g := range getters {
		if got := g.fn(); got == nil {
			t.Fatalf("getter %s() returned nil", g.name)
		}
	}

	if got := ByName("nonexistent_icon_xyz"); got == nil {
		t.Fatal("unknown icon name should return non-nil fallback SVG")
	}
}
