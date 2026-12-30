// Package theme 提供 Missu 桌面端（MyGo GPU Native UI）的 Material 3 Expressive
// 色板令牌、主题构造、窗口应用、使用统计图表色板与小说阅读器六套画布配色。
package theme

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ColorSource 对应 Missu 全局色源设置（与 Android ColorSource / store.AppSettings 同构）。
type ColorSource string

const (
	ColorSourceBrand     ColorSource = "BRAND"
	ColorSourceViolet    ColorSource = "VIOLET"
	ColorSourceBlue      ColorSource = "BLUE"
	ColorSourceTeal      ColorSource = "TEAL"
	ColorSourceAmber     ColorSource = "AMBER"
	ColorSourceWallpaper ColorSource = "WALLPAPER"
)

// ThemeMode 对应 Missu 全局明暗设置（与 Android ThemeMode / store.AppSettings 同构）。
type ThemeMode string

const (
	ThemeModeSystem ThemeMode = "SYSTEM"
	ThemeModeLight  ThemeMode = "LIGHT"
	ThemeModeDark   ThemeMode = "DARK"
)

// 小说阅读器 6 套画布主题标识（与 Android NovelReaderTheme 一致）。
const (
	NovelThemeFollowApp = "FOLLOW_APP"
	NovelThemePaper     = "PAPER"
	NovelThemeSepia     = "SEPIA"
	NovelThemeSage      = "SAGE"
	NovelThemeCharcoal  = "CHARCOAL"
	NovelThemeAMOLED    = "AMOLED"
)

// 漫画阅读器画布背景标识（与 Android ComicReaderBackground 一致）。
const (
	ComicBgPureBlack = "PURE_BLACK"
	ComicBgDarkGray  = "DARK_GRAY"
	ComicBgWhite     = "WHITE"
)

// AllColorSources 按设置页展示顺序返回全部 6 个色源选项。
func AllColorSources() []ColorSource {
	return []ColorSource{
		ColorSourceBrand,
		ColorSourceViolet,
		ColorSourceBlue,
		ColorSourceTeal,
		ColorSourceAmber,
		ColorSourceWallpaper,
	}
}

// ParseColorSource 规范化色源字符串，未知值回落至默认暮绯（BRAND）。
func ParseColorSource(raw string) ColorSource {
	switch ColorSource(strings.ToUpper(strings.TrimSpace(raw))) {
	case ColorSourceBrand:
		return ColorSourceBrand
	case ColorSourceViolet:
		return ColorSourceViolet
	case ColorSourceBlue:
		return ColorSourceBlue
	case ColorSourceTeal:
		return ColorSourceTeal
	case ColorSourceAmber:
		return ColorSourceAmber
	case ColorSourceWallpaper:
		return ColorSourceWallpaper
	default:
		return ColorSourceBrand
	}
}

// PaletteKey 将 ColorSource 映射为 palettes_gen.go 中的静态色板键。
// WALLPAPER 在静态查找时回落至默认暮绯（动态系统强调色由 BuildMyGoTheme 从 Preferences.Accent 注入）。
func (cs ColorSource) PaletteKey() PaletteKey {
	switch cs {
	case ColorSourceViolet:
		return PaletteViolet
	case ColorSourceBlue:
		return PaletteBlue
	case ColorSourceTeal:
		return PaletteTeal
	case ColorSourceAmber:
		return PaletteAmber
	default:
		return PaletteBrand
	}
}

// ParseThemeMode 规范化明暗模式字符串，未知值回落至 SYSTEM。
func ParseThemeMode(raw string) ThemeMode {
	switch ThemeMode(strings.ToUpper(strings.TrimSpace(raw))) {
	case ThemeModeLight:
		return ThemeModeLight
	case ThemeModeDark:
		return ThemeModeDark
	case ThemeModeSystem:
		return ThemeModeSystem
	default:
		return ThemeModeSystem
	}
}

// ToMyGoThemeSource 将 Missu ThemeMode 转换为 MyGo 应用/窗口级 ThemeSource。
func ToMyGoThemeSource(mode ThemeMode) mygo.ThemeSource {
	switch ParseThemeMode(string(mode)) {
	case ThemeModeLight:
		return mygo.ThemeLight
	case ThemeModeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// UsageChartTokens 定义 Missu 使用统计独立图表色板（与 Android UsageStatsScreen.kt 逐色对齐）。
// 独立于主题 secondary/tertiary，避免暗色下低饱和粉棕难以区分。
type UsageChartTokens struct {
	Videos     s.Color // 影片：蓝
	Novels     s.Color // 小说：青绿
	Comics     s.Color // 漫画：琥珀金
	Literature s.Color // 诗文：暮绯主调
	Other      s.Color // 其他：中性灰
}

// ColorForCategory 按统计类别名返回对应图表色（不区分大小写）。
func (u UsageChartTokens) ColorForCategory(category string) s.Color {
	switch strings.ToUpper(strings.TrimSpace(category)) {
	case "VIDEOS", "VIDEO":
		return u.Videos
	case "NOVELS", "NOVEL":
		return u.Novels
	case "COMICS", "COMIC":
		return u.Comics
	case "LITERATURE":
		return u.Literature
	default:
		return u.Other
	}
}

var (
	usageChartLight = UsageChartTokens{
		Videos:     s.Hex("#00629E"),
		Novels:     s.Hex("#00644E"),
		Comics:     s.Hex("#805900"),
		Literature: s.Hex("#9B2C4D"),
		Other:      s.Hex("#666A72"),
	}
	usageChartDark = UsageChartTokens{
		Videos:     s.Hex("#7AB8FF"),
		Novels:     s.Hex("#86DDBD"),
		Comics:     s.Hex("#F2C14E"),
		Literature: s.Hex("#FF8CA5"),
		Other:      s.Hex("#A9ABB3"),
	}

	// AdaptiveUsageChart 使用 s.LightDark 预分配全局图表自适应色对（仅占 5 个配对槽位），
	// 可直接用于静态样式定义，随窗口明暗自动切换。
	AdaptiveUsageChart = UsageChartTokens{
		Videos:     s.LightDark(usageChartLight.Videos, usageChartDark.Videos),
		Novels:     s.LightDark(usageChartLight.Novels, usageChartDark.Novels),
		Comics:     s.LightDark(usageChartLight.Comics, usageChartDark.Comics),
		Literature: s.LightDark(usageChartLight.Literature, usageChartDark.Literature),
		Other:      s.LightDark(usageChartLight.Other, usageChartDark.Other),
	}

	// AdaptiveMediaOverlay 为播放器与漫画浮层提供固定黑色半透明挡板（媒体可读性规则，不套主题色）。
	AdaptiveMediaOverlay = s.RGBA(0, 0, 0, 0.72)
	// AdaptiveMediaOnOverlay 为媒体挡板上的纯白前景。
	AdaptiveMediaOnOverlay = s.Hex("#FFFFFF")
	// AdaptiveHairline 为不依赖具体色板的通用微弱分隔线（占 1 个 s.LightDark 槽位）。
	AdaptiveHairline = s.LightDark(s.RGBA(34, 31, 31, 0.10), s.RGBA(229, 226, 226, 0.10))
)

// UsageChartFor 返回指定明暗模式下的具体使用统计图表色值。
func UsageChartFor(dark bool) UsageChartTokens {
	if dark {
		return usageChartDark
	}
	return usageChartLight
}

// SemanticTokens 暴露完整的 47 个 Material 3 Expressive 色角色及桌面端派生语义色。
// NOTE: 所有槽位为具体 s.Color（仅 UsageAdaptive 共享预分配的 5 个 s.LightDark 槽位），
// 避免动态切换 5 套色板 × 纯黑时耗尽 MyGo 224 对全局 s.LightDark 配额。
type SemanticTokens struct {
	Source    ColorSource
	Dark      bool
	PureBlack bool

	// M3E Primary / Secondary / Tertiary 角色
	Primary              s.Color
	OnPrimary            s.Color
	PrimaryContainer     s.Color
	OnPrimaryContainer   s.Color
	InversePrimary       s.Color
	Secondary            s.Color
	OnSecondary          s.Color
	SecondaryContainer   s.Color
	OnSecondaryContainer s.Color
	Tertiary             s.Color
	OnTertiary           s.Color
	TertiaryContainer    s.Color
	OnTertiaryContainer  s.Color

	// M3E Background / Surface / Container 阶梯
	Background              s.Color
	OnBackground            s.Color
	Surface                 s.Color
	OnSurface               s.Color
	SurfaceVariant          s.Color
	OnSurfaceVariant        s.Color
	InverseSurface          s.Color
	InverseOnSurface        s.Color
	SurfaceBright           s.Color
	SurfaceDim              s.Color
	SurfaceContainerLowest  s.Color
	SurfaceContainerLow     s.Color
	SurfaceContainer        s.Color
	SurfaceContainerHigh    s.Color
	SurfaceContainerHighest s.Color

	// M3E Error / Outline / Scrim
	Error            s.Color
	OnError          s.Color
	ErrorContainer   s.Color
	OnErrorContainer s.Color
	Outline          s.Color
	OutlineVariant   s.Color
	Scrim            s.Color

	// M3E Fixed 角色
	PrimaryFixed            s.Color
	PrimaryFixedDim         s.Color
	OnPrimaryFixed          s.Color
	OnPrimaryFixedVariant   s.Color
	SecondaryFixed          s.Color
	SecondaryFixedDim       s.Color
	OnSecondaryFixed        s.Color
	OnSecondaryFixedVariant s.Color
	TertiaryFixed           s.Color
	TertiaryFixedDim        s.Color
	OnTertiaryFixed         s.Color
	OnTertiaryFixedVariant  s.Color

	// 桌面端交互与浮层派生色
	SurfaceHover   s.Color
	SurfacePressed s.Color
	AccentHover    s.Color
	AccentPressed  s.Color
	Hairline       s.Color
	GlassTint      s.Color
	MediaOverlay   s.Color
	MediaOnOverlay s.Color

	// 使用统计独立图表色板（resolved + s.LightDark 双形态）
	Usage         UsageChartTokens
	UsageAdaptive UsageChartTokens
}

// TokensKey 将 SemanticTokens 挂载到 *ui.Theme 上，供视图通过 TokensFromTheme / TokensFromContext 直接读取。
var TokensKey = ui.NewThemeKey[SemanticTokens]()

// TokensFor 根据色源、明暗与纯黑开关构造完整 M3E SemanticTokens。
func TokensFor(source ColorSource, dark bool, pureBlack bool) SemanticTokens {
	src := ParseColorSource(string(source))
	effectivePureBlack := dark && pureBlack
	cs := Scheme(src.PaletteKey(), dark, effectivePureBlack)
	return tokensFromScheme(src, dark, effectivePureBlack, cs)
}

func tokensFromScheme(source ColorSource, dark bool, pureBlack bool, cs ColorScheme) SemanticTokens {
	t := SemanticTokens{
		Source:    source,
		Dark:      dark,
		PureBlack: pureBlack,

		Primary:              s.Hex(cs.Primary),
		OnPrimary:            s.Hex(cs.OnPrimary),
		PrimaryContainer:     s.Hex(cs.PrimaryContainer),
		OnPrimaryContainer:   s.Hex(cs.OnPrimaryContainer),
		InversePrimary:       s.Hex(cs.InversePrimary),
		Secondary:            s.Hex(cs.Secondary),
		OnSecondary:          s.Hex(cs.OnSecondary),
		SecondaryContainer:   s.Hex(cs.SecondaryContainer),
		OnSecondaryContainer: s.Hex(cs.OnSecondaryContainer),
		Tertiary:             s.Hex(cs.Tertiary),
		OnTertiary:           s.Hex(cs.OnTertiary),
		TertiaryContainer:    s.Hex(cs.TertiaryContainer),
		OnTertiaryContainer:  s.Hex(cs.OnTertiaryContainer),

		Background:              s.Hex(cs.Background),
		OnBackground:            s.Hex(cs.OnBackground),
		Surface:                 s.Hex(cs.Surface),
		OnSurface:               s.Hex(cs.OnSurface),
		SurfaceVariant:          s.Hex(cs.SurfaceVariant),
		OnSurfaceVariant:        s.Hex(cs.OnSurfaceVariant),
		InverseSurface:          s.Hex(cs.InverseSurface),
		InverseOnSurface:        s.Hex(cs.InverseOnSurface),
		SurfaceBright:           s.Hex(cs.SurfaceBright),
		SurfaceDim:              s.Hex(cs.SurfaceDim),
		SurfaceContainerLowest:  s.Hex(cs.SurfaceContainerLowest),
		SurfaceContainerLow:     s.Hex(cs.SurfaceContainerLow),
		SurfaceContainer:        s.Hex(cs.SurfaceContainer),
		SurfaceContainerHigh:    s.Hex(cs.SurfaceContainerHigh),
		SurfaceContainerHighest: s.Hex(cs.SurfaceContainerHighest),

		Error:            s.Hex(cs.Error),
		OnError:          s.Hex(cs.OnError),
		ErrorContainer:   s.Hex(cs.ErrorContainer),
		OnErrorContainer: s.Hex(cs.OnErrorContainer),
		Outline:          s.Hex(cs.Outline),
		OutlineVariant:   s.Hex(cs.OutlineVariant),
		Scrim:            s.Hex(cs.Scrim),

		PrimaryFixed:            s.Hex(cs.PrimaryFixed),
		PrimaryFixedDim:         s.Hex(cs.PrimaryFixedDim),
		OnPrimaryFixed:          s.Hex(cs.OnPrimaryFixed),
		OnPrimaryFixedVariant:   s.Hex(cs.OnPrimaryFixedVariant),
		SecondaryFixed:          s.Hex(cs.SecondaryFixed),
		SecondaryFixedDim:       s.Hex(cs.SecondaryFixedDim),
		OnSecondaryFixed:        s.Hex(cs.OnSecondaryFixed),
		OnSecondaryFixedVariant: s.Hex(cs.OnSecondaryFixedVariant),
		TertiaryFixed:           s.Hex(cs.TertiaryFixed),
		TertiaryFixedDim:        s.Hex(cs.TertiaryFixedDim),
		OnTertiaryFixed:         s.Hex(cs.OnTertiaryFixed),
		OnTertiaryFixedVariant:  s.Hex(cs.OnTertiaryFixedVariant),

		MediaOverlay:   AdaptiveMediaOverlay,
		MediaOnOverlay: AdaptiveMediaOnOverlay,
		Usage:          UsageChartFor(dark),
		UsageAdaptive:  AdaptiveUsageChart,
	}

	if dark {
		t.SurfaceHover = t.SurfaceContainerHigh
		t.SurfacePressed = t.SurfaceContainerHighest
		t.AccentHover = t.Primary.Mix(s.Hex("#FFFFFF"), 0.14)
		t.AccentPressed = t.Primary.Mix(t.PrimaryContainer, 0.25)
		t.Hairline = t.OutlineVariant.Alpha(0.55)
	} else {
		// 浅色下画布使用 SurfaceContainerLow、卡片使用 SurfaceContainerLowest（纯白），
		// 交互与色调按钮抬升至 SurfaceContainerHigh / Highest，保证在纯白卡片与暖灰画布上均清晰可辨。
		t.SurfaceHover = t.SurfaceContainerHigh
		t.SurfacePressed = t.SurfaceContainerHighest
		t.AccentHover = t.Primary.Mix(s.Hex("#000000"), 0.10)
		t.AccentPressed = t.Primary.Mix(s.Hex("#000000"), 0.20)
		t.Hairline = t.OutlineVariant.Alpha(0.55)
	}
	// 对齐 DESIGN.md：悬浮材质叠 32% surfaceContainerHigh tint。
	t.GlassTint = t.SurfaceContainerHigh.Alpha(0.32)
	return t
}

// TokensFromTheme 从 *ui.Theme 取出挂载的 SemanticTokens；若非 BuildMyGoTheme 构造则回落至默认暮绯。
func TokensFromTheme(t *ui.Theme) SemanticTokens {
	if t != nil {
		if tok, ok := TokensKey.Lookup(t); ok {
			return tok
		}
		return TokensFor(ColorSourceBrand, t.Dark, false)
	}
	return TokensFor(ColorSourceBrand, false, false)
}

// TokensFromContext 从当前窗口 *ui.Context 读取实时 SemanticTokens（自动跟随深浅切换）。
func TokensFromContext(c *ui.Context) SemanticTokens {
	if c == nil {
		return TokensFor(ColorSourceBrand, false, false)
	}
	return TokensFromTheme(c.Theme())
}

// IsPureBlack 报告当前窗口主题是否处于纯黑（AMOLED）深色模式。
func IsPureBlack(c *ui.Context) bool {
	return TokensFromContext(c).PureBlack
}

// BuildMyGoTheme 基于 palettes_gen.go 与系统偏好构造完整 *ui.Theme，并将 SemanticTokens 挂载至 ThemeKey。
//
// - 静态色源（BRAND/VIOLET/BLUE/TEAL/AMBER）保持 OKLCH 精确强调色，同时响应 HighContrast / TextScale；
// - WALLPAPER 色源在系统提供 prefs.Accent 时由系统强调色驱动，否则回落至默认暮绯；
// - 始终清空 InactiveAccent，避免弹出对话框或浮层时底层主按钮与高亮失色。
func BuildMyGoTheme(source ColorSource, dark bool, pureBlack bool, prefs ui.Preferences) *ui.Theme {
	src := ParseColorSource(string(source))
	tok := TokensFor(src, dark, pureBlack)

	var base *ui.Theme
	if dark {
		base = ui.DarkTheme()
		base.Background = tok.Background
		base.Surface = tok.SurfaceContainerLow
	} else {
		base = ui.LightTheme()
		// 浅色画布使用 SurfaceContainerLow，卡片使用 SurfaceContainerLowest（纯白），无边框即可自然拉开层级。
		base.Background = tok.SurfaceContainerLow
		base.Surface = tok.SurfaceContainerLowest
	}

	base.SurfaceHover = tok.SurfaceHover
	base.SurfacePressed = tok.SurfacePressed
	base.Border = tok.OutlineVariant.Alpha(0.55)
	base.BorderStrong = tok.Outline
	base.Text = tok.OnSurface
	base.TextMuted = tok.OnSurfaceVariant

	base.Accent = tok.Primary
	base.AccentHover = tok.AccentHover
	base.AccentPressed = tok.AccentPressed
	base.AccentText = tok.OnPrimary

	base.Danger = tok.Error
	base.Warning = tok.Usage.Comics
	base.Success = tok.Usage.Novels

	// 选中容器统一采用 M3E SecondaryContainer（全 5 套色板浅色 Primary/SecC >= 5.30:1、深色 >= 6.85:1）。
	base.Selection = tok.SecondaryContainer
	if dark {
		base.Focus = tok.Primary.Alpha(0.60)
		base.Scrollbar = tok.OnSurfaceVariant.Alpha(0.24)
		base.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: 9,
			ThumbWidth: 6,
			Thumb:      tok.OnSurfaceVariant.Alpha(0.24),
			Hover:      tok.OnSurfaceVariant.Alpha(0.42),
			Active:     tok.OnSurfaceVariant.Alpha(0.60),
		}
	} else {
		base.Focus = tok.Primary.Alpha(0.52)
		base.Scrollbar = tok.OnSurfaceVariant.Alpha(0.26)
		base.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: 9,
			ThumbWidth: 6,
			Thumb:      tok.OnSurfaceVariant.Alpha(0.26),
			Hover:      tok.OnSurfaceVariant.Alpha(0.44),
			Active:     tok.OnSurfaceVariant.Alpha(0.62),
		}
	}

	base.Inverse = tok.InverseSurface
	base.InverseText = tok.InverseOnSurface
	base.Radius = 10
	base.FontSize = 13.5
	base.Spacing = 4
	base.ScrollbarWidth = 6

	effectivePrefs := prefs
	useSystemAccent := src == ColorSourceWallpaper && prefs.Accent.IsSet()
	if !useSystemAccent {
		// 防止系统强调色覆盖用户显式选定的 Missu OKLCH 静态色板。
		effectivePrefs.Accent = s.Color{}
	}

	themed := base.WithPreferences(effectivePrefs)

	if useSystemAccent {
		tok.Primary = themed.Accent
		tok.OnPrimary = themed.AccentText
		tok.AccentHover = themed.AccentHover
		tok.AccentPressed = themed.AccentPressed
		if dark {
			tok.PrimaryContainer = themed.Accent.Mix(tok.SurfaceContainerHigh, 0.72)
			tok.OnPrimaryContainer = themed.Accent.Mix(s.Hex("#FFFFFF"), 0.82)
		} else {
			tok.PrimaryContainer = themed.Accent.Mix(s.Hex("#FFFFFF"), 0.82)
			tok.OnPrimaryContainer = themed.Accent.Mix(s.Hex("#000000"), 0.65)
		}
	}

	// CRITICAL: 弹窗/浮层抢占窗口焦点时保持主色与高亮鲜明，避免控件变灰（对齐 devbench/theme.go）。
	themed.InactiveAccent = s.Color{}

	return TokensKey.With(themed, tok)
}

// ApplyWindowTheme 按用户选择的 ThemeMode / ColorSource / PureBlack 刷新 MyGo 窗口主题。
func ApplyWindowTheme(c *ui.Context, mode ThemeMode, source ColorSource, pureBlack bool) {
	if c == nil {
		return
	}
	prefs := c.Preferences()
	switch ParseThemeMode(string(mode)) {
	case ThemeModeLight:
		c.SetTheme(BuildMyGoTheme(source, false, false, prefs))
	case ThemeModeDark:
		c.SetTheme(BuildMyGoTheme(source, true, pureBlack, prefs))
	default:
		light := BuildMyGoTheme(source, false, false, prefs)
		dark := BuildMyGoTheme(source, true, pureBlack, prefs)
		c.SetThemes(light, dark)
	}
}

// NovelPalette 描述小说阅读器画布与工具栏配色（与 Android NovelReaderScreen.kt 逐色对齐）。
type NovelPalette struct {
	ID            string
	Background    s.Color
	Foreground    s.Color
	Muted         s.Color
	BarBackground s.Color
	BarBorder     s.Color
	Accent        s.Color
	IsLight       bool
}

// NovelCanvasPalette 返回 6 套 Missu 小说阅读器主题画布的精确背景、正文、次级文字与工具栏色值。
func NovelCanvasPalette(themeID string, dark bool, tokens SemanticTokens) NovelPalette {
	if !tokens.Background.IsSet() {
		tokens = TokensFor(ColorSourceBrand, dark, false)
	}
	switch strings.ToUpper(strings.TrimSpace(themeID)) {
	case NovelThemePaper:
		return NovelPalette{
			ID:            NovelThemePaper,
			Background:    s.Hex("#F7F3EA"),
			Foreground:    s.Hex("#2B2620"),
			Muted:         s.Hex("#6E6457"),
			BarBackground: s.Hex("#EEE8DA"),
			BarBorder:     s.Hex("#D6CCBA"),
			Accent:        s.Hex("#8C5327"),
			IsLight:       true,
		}
	case NovelThemeSepia:
		return NovelPalette{
			ID:            NovelThemeSepia,
			Background:    s.Hex("#EFE4CE"),
			Foreground:    s.Hex("#3A2D1E"),
			Muted:         s.Hex("#736049"),
			BarBackground: s.Hex("#E5D7BC"),
			BarBorder:     s.Hex("#CEBE9E"),
			Accent:        s.Hex("#8A4E1E"),
			IsLight:       true,
		}
	case NovelThemeSage:
		return NovelPalette{
			ID:            NovelThemeSage,
			Background:    s.Hex("#E2EFE4"),
			Foreground:    s.Hex("#1E3324"),
			Muted:         s.Hex("#4F6B57"),
			BarBackground: s.Hex("#D5E6D8"),
			BarBorder:     s.Hex("#B7CEBC"),
			Accent:        s.Hex("#256B3D"),
			IsLight:       true,
		}
	case NovelThemeCharcoal:
		return NovelPalette{
			ID:            NovelThemeCharcoal,
			Background:    s.Hex("#17191E"),
			Foreground:    s.Hex("#CDD2DC"),
			Muted:         s.Hex("#8991A0"),
			BarBackground: s.Hex("#21242B"),
			BarBorder:     s.Hex("#313641"),
			Accent:        tokens.Primary,
			IsLight:       false,
		}
	case NovelThemeAMOLED:
		return NovelPalette{
			ID:            NovelThemeAMOLED,
			Background:    s.Hex("#000000"),
			Foreground:    s.Hex("#A7ADB8"),
			Muted:         s.Hex("#6E7582"),
			BarBackground: s.Hex("#111215"),
			BarBorder:     s.Hex("#23262D"),
			Accent:        tokens.Primary,
			IsLight:       false,
		}
	default:
		return NovelPalette{
			ID:            NovelThemeFollowApp,
			Background:    tokens.Background,
			Foreground:    tokens.OnBackground,
			Muted:         tokens.OnSurfaceVariant,
			BarBackground: tokens.SurfaceContainerLow,
			BarBorder:     tokens.OutlineVariant.Alpha(0.5),
			Accent:        tokens.Primary,
			IsLight:       !dark,
		}
	}
}

// ComicCanvasBackground 返回漫画阅读器三种画布底色（PURE_BLACK / DARK_GRAY / WHITE）。
func ComicCanvasBackground(bgID string) s.Color {
	switch strings.ToUpper(strings.TrimSpace(bgID)) {
	case ComicBgDarkGray:
		return s.Hex("#18181B")
	case ComicBgWhite:
		return s.Hex("#FFFFFF")
	default:
		return s.Hex("#000000")
	}
}
