package theme

import (
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestColorSourceAndThemeModeParsing(t *testing.T) {
	wantSources := []ColorSource{
		ColorSourceBrand,
		ColorSourceViolet,
		ColorSourceBlue,
		ColorSourceTeal,
		ColorSourceAmber,
		ColorSourceWallpaper,
	}
	gotSources := AllColorSources()
	if len(gotSources) != len(wantSources) {
		t.Fatalf("AllColorSources len = %d, want %d", len(gotSources), len(wantSources))
	}
	for i, want := range wantSources {
		if gotSources[i] != want {
			t.Errorf("AllColorSources[%d] = %q, want %q", i, gotSources[i], want)
		}
		if got := ParseColorSource(string(want)); got != want {
			t.Errorf("ParseColorSource(%q) = %q, want %q", want, got, want)
		}
	}
	if ParseColorSource("teal") != ColorSourceTeal {
		t.Errorf("ParseColorSource lowercase failed")
	}
	if ParseColorSource("unknown") != ColorSourceBrand {
		t.Errorf("ParseColorSource unknown should fallback to BRAND")
	}
	if ColorSourceWallpaper.PaletteKey() != PaletteBrand {
		t.Errorf("WALLPAPER PaletteKey = %q, want %q", ColorSourceWallpaper.PaletteKey(), PaletteBrand)
	}

	modeCases := []struct {
		raw  string
		mode ThemeMode
		src  mygo.ThemeSource
	}{
		{"SYSTEM", ThemeModeSystem, mygo.ThemeSystem},
		{"light", ThemeModeLight, mygo.ThemeLight},
		{" DARK ", ThemeModeDark, mygo.ThemeDark},
		{"", ThemeModeSystem, mygo.ThemeSystem},
	}
	for _, tc := range modeCases {
		gotMode := ParseThemeMode(tc.raw)
		if gotMode != tc.mode {
			t.Errorf("ParseThemeMode(%q) = %q, want %q", tc.raw, gotMode, tc.mode)
		}
		if gotSrc := ToMyGoThemeSource(gotMode); gotSrc != tc.src {
			t.Errorf("ToMyGoThemeSource(%q) = %q, want %q", gotMode, gotSrc, tc.src)
		}
	}
}

func TestSemanticTokensAndPureBlack(t *testing.T) {
	for _, src := range []ColorSource{
		ColorSourceBrand,
		ColorSourceViolet,
		ColorSourceBlue,
		ColorSourceTeal,
		ColorSourceAmber,
	} {
		lightTok := TokensFor(src, false, true)
		lightScheme := Scheme(src.PaletteKey(), false, false)
		if lightTok.PureBlack {
			t.Errorf("%s light mode should not enable PureBlack", src)
		}
		if lightTok.Primary != s.Hex(lightScheme.Primary) {
			t.Errorf("%s light primary = %+v, want %s", src, lightTok.Primary, lightScheme.Primary)
		}
		if lightTok.Background != s.Hex(lightScheme.Background) {
			t.Errorf("%s light background = %+v, want %s", src, lightTok.Background, lightScheme.Background)
		}

		darkTok := TokensFor(src, true, false)
		darkScheme := Scheme(src.PaletteKey(), true, false)
		if darkTok.Background != s.Hex(darkScheme.Background) {
			t.Errorf("%s dark background = %+v, want %s", src, darkTok.Background, darkScheme.Background)
		}

		pbTok := TokensFor(src, true, true)
		if !pbTok.PureBlack {
			t.Errorf("%s dark pureBlack flag not set", src)
		}
		if pbTok.Background != s.Hex("#000000") || pbTok.Surface != s.Hex("#000000") {
			t.Errorf("%s pureBlack background/surface = (%+v, %+v), want #000000", src, pbTok.Background, pbTok.Surface)
		}
		if pbTok.SurfaceContainerLow != s.Hex("#151314") || pbTok.SurfaceContainerHighest != s.Hex("#312D2E") {
			t.Errorf("%s pureBlack container ramp mismatch: low=%+v highest=%+v", src, pbTok.SurfaceContainerLow, pbTok.SurfaceContainerHighest)
		}
		// 纯黑模式不得改动强调色。
		if pbTok.Primary != darkTok.Primary || pbTok.Secondary != darkTok.Secondary || pbTok.Tertiary != darkTok.Tertiary {
			t.Errorf("%s pureBlack changed accent colors", src)
		}
	}
}

func TestUsageChartPalette(t *testing.T) {
	lightTheme := BuildMyGoTheme(ColorSourceBrand, false, false, ui.Preferences{})
	darkTheme := BuildMyGoTheme(ColorSourceBrand, true, false, ui.Preferences{})

	lightChart := UsageChartFor(false)
	darkChart := UsageChartFor(true)

	// 确认 5 个分类色彼此不同且在浅/深模式都有独立高对比度色值。
	if lightChart.Videos != s.Hex("#00629E") || darkChart.Videos != s.Hex("#7AB8FF") {
		t.Errorf("Videos chart colors mismatch: light=%+v dark=%+v", lightChart.Videos, darkChart.Videos)
	}
	if lightChart.Novels != s.Hex("#00644E") || darkChart.Novels != s.Hex("#86DDBD") {
		t.Errorf("Novels chart colors mismatch")
	}
	if lightChart.Comics != s.Hex("#805900") || darkChart.Comics != s.Hex("#F2C14E") {
		t.Errorf("Comics chart colors mismatch")
	}
	if lightChart.Literature != s.Hex("#9B2C4D") || darkChart.Literature != s.Hex("#FF8CA5") {
		t.Errorf("Literature chart colors mismatch")
	}
	if lightChart.Other != s.Hex("#666A72") || darkChart.Other != s.Hex("#A9ABB3") {
		t.Errorf("Other chart colors mismatch")
	}

	// 验证 s.LightDark 形态随主题自动解析到同一套精确色值。
	if lightTheme.Resolve(AdaptiveUsageChart.Videos) != lightChart.Videos {
		t.Errorf("AdaptiveUsageChart.Videos light resolve mismatch")
	}
	if darkTheme.Resolve(AdaptiveUsageChart.Videos) != darkChart.Videos {
		t.Errorf("AdaptiveUsageChart.Videos dark resolve mismatch")
	}
	if darkTheme.Resolve(AdaptiveUsageChart.Novels) != darkChart.Novels {
		t.Errorf("AdaptiveUsageChart.Novels dark resolve mismatch")
	}
	if darkTheme.Resolve(AdaptiveUsageChart.Comics) != darkChart.Comics {
		t.Errorf("AdaptiveUsageChart.Comics dark resolve mismatch")
	}
	if darkTheme.Resolve(AdaptiveUsageChart.Literature) != darkChart.Literature {
		t.Errorf("AdaptiveUsageChart.Literature dark resolve mismatch")
	}
	if darkTheme.Resolve(AdaptiveUsageChart.Other) != darkChart.Other {
		t.Errorf("AdaptiveUsageChart.Other dark resolve mismatch")
	}

	if darkChart.ColorForCategory("videos") != darkChart.Videos ||
		darkChart.ColorForCategory("NOVELS") != darkChart.Novels ||
		darkChart.ColorForCategory("Comics") != darkChart.Comics ||
		darkChart.ColorForCategory("literature") != darkChart.Literature ||
		darkChart.ColorForCategory("unknown") != darkChart.Other {
		t.Errorf("ColorForCategory mapping mismatch")
	}
}

func TestBuildMyGoTheme(t *testing.T) {
	systemBlue := s.Hex("#0078D4")
	prefs := ui.Preferences{
		Accent:    systemBlue,
		TextScale: 1.25,
	}

	// 静态色板不应被系统 prefs.Accent 覆盖，但应保留 TextScale 且 InactiveAccent 为空。
	tealDark := BuildMyGoTheme(ColorSourceTeal, true, true, prefs)
	wantTealPrimary := s.Hex(PaletteTealSpec.PureBlack.Primary)
	if tealDark.Accent != wantTealPrimary {
		t.Errorf("static TEAL Accent = %+v, want %+v", tealDark.Accent, wantTealPrimary)
	}
	if tealDark.InactiveAccent != (s.Color{}) {
		t.Errorf("InactiveAccent = %+v, want zero color so accents stay crisp under modals", tealDark.InactiveAccent)
	}
	if tealDark.Background != s.Hex("#000000") {
		t.Errorf("teal pureBlack Background = %+v, want #000000", tealDark.Background)
	}
	if tealDark.FontSize <= 13.5 {
		t.Errorf("FontSize = %v, expected scaled > 13.5 for TextScale=1.25", tealDark.FontSize)
	}
	attached := TokensFromTheme(tealDark)
	if attached.Source != ColorSourceTeal || !attached.PureBlack || attached.Primary != wantTealPrimary {
		t.Errorf("TokensFromTheme mismatch: %+v", attached)
	}

	// WALLPAPER 在系统提供 Accent 时应采用系统强调色，且同样清空 InactiveAccent。
	wpDark := BuildMyGoTheme(ColorSourceWallpaper, true, false, prefs)
	if wpDark.Accent != systemBlue {
		t.Errorf("WALLPAPER Accent = %+v, want system accent %+v", wpDark.Accent, systemBlue)
	}
	if wpDark.InactiveAccent != (s.Color{}) {
		t.Errorf("WALLPAPER InactiveAccent = %+v, want zero color", wpDark.InactiveAccent)
	}
	wpTokens := TokensFromTheme(wpDark)
	if wpTokens.Primary != systemBlue {
		t.Errorf("WALLPAPER attached Primary = %+v, want %+v", wpTokens.Primary, systemBlue)
	}

	// WALLPAPER 在系统未提供 Accent 时回落至默认暮绯。
	wpFallback := BuildMyGoTheme(ColorSourceWallpaper, false, false, ui.Preferences{})
	if wpFallback.Accent != s.Hex(PaletteBrandSpec.Light.Primary) {
		t.Errorf("WALLPAPER fallback Accent = %+v, want brand light primary", wpFallback.Accent)
	}
}

func TestApplyWindowThemeWithTester(t *testing.T) {
	mode := ui.NewSignal(ThemeModeSystem)
	source := ui.NewSignal(ColorSourceViolet)
	pureBlack := ui.NewSignal(true)

	var observed SemanticTokens
	var observedInactive s.Color

	tester := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			ApplyWindowTheme(c, mode.Get(), source.Get(), pureBlack.Get())
		})
		ui.Effect(func() {
			observed = TokensFromContext(c)
			observedInactive = c.Theme().InactiveAccent
		})
		ui.Text("theme-probe")
	}, 320, 200)
	defer tester.Close()

	// 默认 SYSTEM + 浅色系统外观。
	if observed.Dark || observed.Source != ColorSourceViolet {
		t.Fatalf("initial SYSTEM light tokens = %+v", observed)
	}
	if observedInactive != (s.Color{}) {
		t.Fatalf("InactiveAccent should stay zero, got %+v", observedInactive)
	}

	// 切换系统为深色，应自动切至 VIOLET + PureBlack。
	tester.SetDark(true)
	tester.Frame()
	if !observed.Dark || !observed.PureBlack || observed.Background != s.Hex("#000000") {
		t.Fatalf("SYSTEM dark pureBlack tokens = %+v", observed)
	}

	// 强制切到 LIGHT 模式，即使系统为深色也应保持浅色。
	mode.Set(ThemeModeLight)
	tester.Frame()
	if observed.Dark || observed.Background != s.Hex(PaletteVioletSpec.Light.Background) {
		t.Fatalf("forced LIGHT tokens = %+v", observed)
	}

	// 强制切到 DARK 模式 + 关闭纯黑。
	pureBlack.Set(false)
	mode.Set(ThemeModeDark)
	tester.SetDark(false)
	tester.Frame()
	if !observed.Dark || observed.PureBlack || observed.Background != s.Hex(PaletteVioletSpec.Dark.Background) {
		t.Fatalf("forced DARK non-pureBlack tokens = %+v", observed)
	}
}

func TestNovelCanvasPalette(t *testing.T) {
	darkTokens := TokensFor(ColorSourceTeal, true, false)
	lightTokens := TokensFor(ColorSourceBrand, false, false)

	followLight := NovelCanvasPalette(NovelThemeFollowApp, false, lightTokens)
	if followLight.ID != NovelThemeFollowApp || !followLight.IsLight ||
		followLight.Background != lightTokens.Background ||
		followLight.Foreground != lightTokens.OnBackground ||
		followLight.Muted != lightTokens.OnSurfaceVariant {
		t.Errorf("FOLLOW_APP light mismatch: %+v", followLight)
	}

	followDark := NovelCanvasPalette("unknown_id", true, darkTokens)
	if followDark.ID != NovelThemeFollowApp || followDark.IsLight ||
		followDark.Background != darkTokens.Background ||
		followDark.Foreground != darkTokens.OnBackground {
		t.Errorf("FOLLOW_APP dark fallback mismatch: %+v", followDark)
	}

	cases := []struct {
		id      string
		bg      string
		fg      string
		muted   string
		isLight bool
	}{
		{NovelThemePaper, "#F7F3EA", "#2B2620", "#6E6457", true},
		{NovelThemeSepia, "#EFE4CE", "#3A2D1E", "#736049", true},
		{NovelThemeSage, "#E2EFE4", "#1E3324", "#4F6B57", true},
		{NovelThemeCharcoal, "#17191E", "#CDD2DC", "#8991A0", false},
		{NovelThemeAMOLED, "#000000", "#A7ADB8", "#6E7582", false},
	}
	for _, tc := range cases {
		p := NovelCanvasPalette(tc.id, true, darkTokens)
		if p.ID != tc.id || p.IsLight != tc.isLight {
			t.Errorf("%s metadata mismatch: %+v", tc.id, p)
		}
		if p.Background != s.Hex(tc.bg) || p.Foreground != s.Hex(tc.fg) || p.Muted != s.Hex(tc.muted) {
			t.Errorf("%s colors mismatch: got bg=%+v fg=%+v muted=%+v", tc.id, p.Background, p.Foreground, p.Muted)
		}
		if !tc.isLight && p.Accent != darkTokens.Primary {
			t.Errorf("%s dark canvas should inherit app Primary accent, got %+v", tc.id, p.Accent)
		}
	}

	if ComicCanvasBackground(ComicBgPureBlack) != s.Hex("#000000") ||
		ComicCanvasBackground(ComicBgDarkGray) != s.Hex("#18181B") ||
		ComicCanvasBackground(ComicBgWhite) != s.Hex("#FFFFFF") {
		t.Errorf("ComicCanvasBackground mismatch")
	}
}
