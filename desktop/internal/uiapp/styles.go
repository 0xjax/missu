package uiapp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/desktop/internal/i18n"
	"app.missu/desktop/internal/icons"
	"app.missu/desktop/internal/media"
	"app.missu/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 共享静态样式包（遵循 MyGo Native UI 1.0：不含嵌套响应式属性，Hover/Pressed 仅引用静态 s.Palette）。
var (
	stRoot = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Vertical),
		s.Background(s.Palette.Background),
		s.TextColor(s.Palette.Text),
		s.Overflow(s.Clip),
	)

	stTitleBar = s.Of(
		s.Width(s.Fill),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(0),
		s.Shrink(0),
	)

	stRailBase = s.Of(
		s.Height(s.Fill),
		s.Direction(s.Vertical),
		s.Padding(8, 8, 12, 8),
		s.Gap(6),
		s.Background(s.Palette.Background),
		s.BorderWidth(0),
		s.Shrink(0),
	)

	// 无边框 M3E 导航胶囊按钮（基于 ui.ButtonBase，区分未选中与选中静态样式，悬停选中项不掉色）。
	stRailItemBase = s.Of(
		s.Width(s.Fill),
		s.Height(42),
		s.Gap(10),
		s.Radius(21),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
	)

	stRailItemUnselected = s.Of(
		s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	stRailItemSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	// 无边框 M3E 抬升卡片（通过 Surface 与 Background 色调差建立层级，消除 1px 灰框疲劳）。
	stCard = s.Of(
		s.Padding(18),
		s.Gap(10),
		s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0),
	)

	stInteractiveCard = s.Of(
		s.Padding(18),
		s.Gap(8),
		s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	// 轻量无静态边框的封面网格卡（对齐移动端通透视觉：无 1px 静态灰框，仅 Hover/Pressed 柔和提亮）。
	stMediaCard = s.Of(
		s.Padding(6),
		s.Gap(6),
		s.Radius(12),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Overflow(s.Clip),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	// 单行横向可滚胶囊条（用于 L4 主分类条与来源筛选条，固定高度杜绝折行 Chip 墙与 0→1→2 行 CLS）。
	stHorizontalStrip = s.Of(
		s.Width(s.Fill),
		s.Height(34),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Overflow(s.ScrollX),
		s.Shrink(0),
	)

	stHorizontalSubStrip = s.Of(
		s.Width(s.Fill),
		s.Height(30),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Overflow(s.ScrollX),
		s.Shrink(0),
	)

	stGroupSurface = s.Of(
		s.Width(s.Fill),
		s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0),
		s.Overflow(s.Clip),
	)

	stGroupRow = s.Of(
		s.Width(s.Fill),
		s.Padding(14, 16),
		s.Gap(12),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	// 无 1px 边框的 M3E 轻量分段标签（用于 L4 分类条、目录条与过滤条，杜绝 Chip 墙）。
	stSegmentTab = s.Of(
		s.Height(32),
		s.Padding(0, 14),
		s.Gap(6),
		s.Radius(16),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
	)

	stSegmentTabUnselected = s.Of(
		s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	stSegmentTabSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	// 无 1px 边框的 M3E 卡片内色调选项块（用于设置页、Tune 抽屉中的单选组）。
	stTonalOption = s.Of(
		s.Height(34),
		s.Padding(0, 14),
		s.Gap(6),
		s.Radius(17),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
	)

	// 未选中选项使用 SurfaceHover（即 surfaceContainerHigh），在纯白卡片与暖灰/深色画布上均有明确边界。
	stTonalOptionUnselected = s.Of(
		s.Background(s.Palette.SurfaceHover),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfacePressed)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	stTonalOptionSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Selection)),
		s.Pressed(s.Background(s.Palette.Selection)),
	)

	// 居中无边框圆形图标按钮（基于 ui.ButtonBase，零内边距、零边框，图标严格居中）。
	stIconBtn = s.Of(
		s.Width(36),
		s.Height(36),
		s.Padding(0),
		s.Radius(18),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	// 顶栏紧凑 34×34 圆形无边框图标按钮。
	stHeaderIconBtn = s.Of(
		s.Width(34),
		s.Height(34),
		s.Padding(0),
		s.Radius(17),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Disabled(s.Opacity(0.36), s.Cursor(s.CursorDefault)),
	)

	// 黑色媒体挡板上的无边框纯白图标按钮（视频播放器 / 漫画阅读器专用）。
	stMediaIconBtn = s.Of(
		s.Width(36),
		s.Height(36),
		s.Padding(0),
		s.Radius(18),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Hex("#FFFFFF")),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
		s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.24))),
	)

	// 黑色媒体挡板上的轻量半透明胶囊按钮。
	stMediaPillBtn = s.Of(
		s.Height(30),
		s.Padding(0, 12),
		s.Gap(6),
		s.Radius(15),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.14)),
		s.BorderWidth(0),
		s.TextColor(s.Hex("#FFFFFF")),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22))),
		s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.30))),
		s.Disabled(s.Opacity(0.42), s.Cursor(s.CursorDefault)),
	)

	// M3E Tonal 填充按钮（无 1px 灰框）。
	stTonalBtn = s.Of(
		s.Height(36),
		s.Padding(0, 14),
		s.Gap(6),
		s.Radius(18),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(0),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.Palette.SurfacePressed)),
		s.Pressed(s.Background(s.Palette.Selection)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)

	// M3E 主强调填充按钮（无 1px 边框，高对比度前景）。
	stPrimaryBtn = s.Of(
		s.Height(38),
		s.Padding(0, 18),
		s.Gap(8),
		s.Radius(19),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Accent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.AccentText),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)

	stDangerBtn = s.Of(
		s.Height(36),
		s.Padding(0, 16),
		s.Gap(6),
		s.Radius(18),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Danger),
		s.BorderWidth(0),
		s.TextColor(s.Hex("#FFFFFF")),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)

	stDivider = s.Of(
		s.Width(s.Fill),
		s.Height(1),
		s.Background(s.Palette.Border),
		s.Shrink(0),
	)

	stModalPanel = s.Of(
		s.Padding(24),
		s.Gap(16),
		s.Radius(24),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 14, Blur: 42, Color: s.RGBA(0, 0, 0, 0.22)}),
	)

	// 弹窗内部柔和凹陷容器（替代在弹窗内再套 1px 线框卡，保持无边框色调层级）。
	stModalInset = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(10),
		s.Radius(16),
		s.Background(s.Palette.Background),
		s.BorderWidth(0),
	)

	stModalInsetList = s.Of(
		s.Width(s.Fill),
		s.Radius(16),
		s.Background(s.Palette.Background),
		s.BorderWidth(0),
		s.Overflow(s.Clip),
	)

	// 标签 / 实体胶囊样式（区分可点跳转与纯元信息展示）。
	stTagPillInteractive = s.Of(
		s.Height(28),
		s.Padding(0, 11),
		s.Gap(5),
		s.Radius(14),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Accent),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Opacity(0.84)),
		s.Pressed(s.Opacity(0.72)),
	)

	stTagPillStatic = s.Of(
		s.Height(28),
		s.Padding(0, 11),
		s.Gap(5),
		s.Radius(14),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.SurfaceHover),
		s.TextColor(s.Palette.TextMuted),
		s.BorderWidth(0),
		s.Shrink(0),
	)

	// M3E 连体 tonal 分体按钮（对齐 DESIGN.md 详情页 secondaryContainer 动作条）。
	stSplitBtnBase = s.Of(
		s.Height(38),
		s.Padding(0, 16),
		s.Gap(8),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Selection),
		s.TextColor(s.Palette.Text),
		s.BorderWidth(0),
		s.Cursor(s.CursorPointer),
		s.Shrink(0),
		s.Hover(s.Opacity(0.86)),
		s.Pressed(s.Opacity(0.74)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)

	stSplitBtnLeft = s.Of(
		stSplitBtnBase,
		s.Radius(19, 4, 4, 19),
	)

	stSplitBtnRight = s.Of(
		stSplitBtnBase,
		s.Radius(4, 19, 19, 4),
	)

	// 右侧贴边浮层抽屉遮罩与面板（基于 ui.DialogBase 原生 Escape / 点击空白关闭与焦点管理）。
	stDrawerBackdrop = s.Of(
		s.Direction(s.Horizontal),
		s.Justify(s.End),
		s.Align(s.Stretch),
		s.Padding(0),
		s.Background(s.RGBA(0, 0, 0, 0.28)),
	)

	stDrawerPanel = s.Of(
		s.Direction(s.Vertical),
		s.Height(s.Fill),
		s.MaxWidth(s.Percent(92)),
		s.Background(s.Palette.Surface),
		s.Radius(20, 0, 0, 20),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{X: -8, Blur: 32, Color: s.RGBA(0, 0, 0, 0.20)}),
		s.Overflow(s.Clip),
	)

	stSectionTitle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
	)

	stMuted = s.Of(
		s.FontSize(12.5),
		s.TextColor(s.Palette.TextMuted),
	)

	stPageTitle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)

	stCardTitle = s.Of(
		s.FontSize(15),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)

	stBadge = s.Of(
		s.Padding(2, 8),
		s.Radius(10),
		s.FontSize(11.5),
		s.FontWeight(s.Medium),
		s.Background(s.Palette.SurfaceHover),
		s.TextColor(s.Palette.TextMuted),
		s.Shrink(0),
	)

	stInput = s.Of(
		s.Height(36),
		s.Padding(0, 14),
		s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.Text),
		s.FontSize(13),
	)
)

// colorSourceSwatch 返回 6 种色源在设置页色块圆点中使用的代表色。
func colorSourceSwatch(cs theme.ColorSource) s.Color {
	if cs == theme.ColorSourceWallpaper {
		// 跟随系统强调色使用中性自适应青灰色，避免与品牌玫瑰色（#9B2C4D）视觉撞色
		return s.Hex("#4A7C8C")
	}
	p := theme.Lookup(cs.PaletteKey())
	return s.Hex(p.SwatchHex)
}

// gridMetrics 描述当前可用宽度下网格的自适应列数与严格比例封面/格子高度。
type gridMetrics struct {
	Cols   int
	MinW   float32
	CoverH float32
	CellH  float32
}

// contentWidth 返回扣除左侧导航轨、页面左右内边距与滚动条余量后的当前内容区可用宽度（响应式）。
func (a *App) contentWidth(horizontalPadding float32) float32 {
	c := ui.Current()
	winW := float32(1280)
	if c != nil {
		if w := c.Size().Get().Width; w > 0 {
			winW = w
		}
	}
	var railW float32
	if !a.isImmersiveRoute() {
		if a.effectiveRailExpanded() {
			railW = railWidthExpanded
		} else {
			railW = railWidthCompact
		}
	}
	avail := winW - railW - horizontalPadding*2 - 14
	if avail < 320 {
		avail = 320
	}
	return avail
}

// calcVideoGridMetrics 按实际可用宽度计算 16:9（或 2:3 海报）影片网格指标：
// - 大卡片档按 minW=360 自适应（宽屏 3~4 列、中窗 2 列、窄窗 1 列），告别强行 2 列与 3.3:1 压扁封面；
// - 标准档按 minW=240 自适应（窄窗 2~3 列、中窗 4 列、宽屏 5~6 列）；
// - 封面高度按实际列宽精确计算 16:9 / 2:3 并以 16px 阶梯量化，防止拖拉窗口频繁重建。
func calcVideoGridMetrics(availW float32, single, poster, compactFooter bool) gridMetrics {
	const (
		gap      float32 = 12
		cardPadX float32 = 6
		cardPadY float32 = 6
	)
	targetMinW := float32(240)
	aspectW, aspectH := float32(16), float32(9)
	maxCoverH := float32(304)
	if poster && !single {
		targetMinW = 176
		aspectW, aspectH = 2, 3
		maxCoverH = 272
	} else if single {
		targetMinW = 360
	}

	cols := max(1, int(math.Floor(float64((availW+gap)/(targetMinW+gap)))))
	cellW := (availW - float32(cols-1)*gap) / float32(cols)
	coverW := cellW - cardPadX*2
	if coverW < 80 {
		coverW = 80
	}
	rawCoverH := coverW * aspectH / aspectW
	if rawCoverH > maxCoverH {
		rawCoverH = maxCoverH
	}
	coverH := float32(math.Round(float64(rawCoverH)/16.0)) * 16
	if coverH < 96 {
		coverH = 96
	}
	footerH := float32(72) // gap(6) + 2行CJK标题(~38) + gap(6) + 副标题(~18) + 底余量(4)
	if compactFooter {
		footerH = 48 // 无副标题（如片单视频卡）：gap(6) + 2行标题(~38) + 余量(4)
	}
	return gridMetrics{
		Cols:   cols,
		MinW:   targetMinW,
		CoverH: coverH,
		CellH:  coverH + cardPadY*2 + footerH,
	}
}

// calcPosterGridMetrics 按实际可用宽度与列数密度（2 舒适 / 3 紧凑）计算漫画/小说竖版海报网格指标。
func calcPosterGridMetrics(availW float32, colsPref int) gridMetrics {
	const (
		gap      float32 = 12
		cardPadX float32 = 6
		cardPadY float32 = 6
	)
	targetMinW := float32(172)
	maxCoverH := float32(240)
	if colsPref == 2 {
		targetMinW = 228
		maxCoverH = 272
	}
	cols := max(1, int(math.Floor(float64((availW+gap)/(targetMinW+gap)))))
	cellW := (availW - float32(cols-1)*gap) / float32(cols)
	coverW := cellW - cardPadX*2
	if coverW < 80 {
		coverW = 80
	}
	rawCoverH := coverW * 1.42
	if rawCoverH > maxCoverH {
		rawCoverH = maxCoverH
	}
	coverH := float32(math.Round(float64(rawCoverH)/16.0)) * 16
	if coverH < 144 {
		coverH = 144
	}
	return gridMetrics{
		Cols:   cols,
		MinW:   targetMinW,
		CoverH: coverH,
		CellH:  coverH + cardPadY*2 + 72,
	}
}

// renderSearchFieldWithHistory 渲染带框内清空/Esc 键与聚焦历史 Popover 的原生搜索框（零常态占位、零 CLS）。
func (a *App) renderSearchFieldWithHistory(
	draft *ui.Signal[string],
	placeholder func() string,
	recent *ui.Signal[[]string],
	onSubmit func(),
	onPick func(kw string),
	onClearHistory func(),
) {
	popOpen := ui.NewSignal(false)
	var fieldEl ui.Element

	field := ui.SearchField(draft).
		Placeholder(placeholder).
		OnChange(func() {
			// 输入非空关键词时安静收起历史浮层，清空回空串且有历史时重新展示
			if strings.TrimSpace(draft.Peek()) != "" {
				popOpen.Set(false)
			} else if len(recent.Peek()) > 0 {
				popOpen.Set(true)
			}
		}).
		OnSubmit(func() {
			popOpen.Set(false)
			if onSubmit != nil {
				onSubmit()
			}
		})
	// NOTE: 必须显式保留左右内边距（左 32px 避让放大镜图标、右 28px 避让清除按钮），防止被 stInput 的 Padding(0, 14) 覆盖导致文字重叠。
	field.Style(stInput, s.Padding(0, 28, 0, 32), s.Grow(1), s.MinWidth(180)).
		OnFocus(func(focused bool) {
			if focused && strings.TrimSpace(draft.Peek()) == "" && len(recent.Peek()) > 0 {
				popOpen.Set(true)
			}
		}).
		OnClick(func() {
			if strings.TrimSpace(draft.Peek()) == "" && len(recent.Peek()) > 0 {
				popOpen.Set(true)
			}
		}).
		Ref(&fieldEl)

	ui.Popover(fieldEl, popOpen, func(panel ui.Element) {
		panel.Style(
			stModalPanel,
			s.Width(480), s.MaxWidth(s.Percent(90)), s.Padding(12, 14), s.Gap(10), s.Radius(14),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text(a.trBind("search_recent")).Style(stSectionTitle)
			renderIconBtn(
				icons.Delete(), 15,
				a.trBind("common_clear"), a.trBind("common_clear"),
				func() {
					popOpen.Set(false)
					if onClearHistory != nil {
						onClearHistory()
					}
				},
				s.Width(26), s.Height(26),
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
			ui.For(recent, func(kw string) string { return kw }, func(kw string) {
				word := kw
				renderTonalOption(word, nil, func() {
					popOpen.Set(false)
					if onPick != nil {
						onPick(word)
					}
				}, s.Height(28), s.Padding(0, 10))
			})
		})
	})
}

// segmentTabActiveAttr 为无边框 L4 分类/目录标签提供 M3E 轻量选中态（悬停选中项保持主调色）。
func segmentTabActiveAttr(active bool) s.Attr {
	if active {
		return stSegmentTabSelected
	}
	return stSegmentTabUnselected
}

// tonalOptionActiveAttr 为卡片/抽屉内的单选块提供无 1px 边框的 M3E 柔和色调对比。
func tonalOptionActiveAttr(active bool) s.Attr {
	if active {
		return stTonalOptionSelected
	}
	return stTonalOptionUnselected
}

// renderIconBtn 基于 ui.ButtonBase 渲染无边框圆形居中图标按钮（彻底消除 ui.Button 的偏置与灰框）。
func renderIconBtn[I ui.SVGValue, L ui.StringValue, T ui.StringValue](
	icon I,
	iconSize float32,
	label L,
	tooltip T,
	onClick func(),
	extraStyles ...s.Attr,
) ui.Element {
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stIconBtn)
	styles = append(styles, extraStyles...)
	btn := ui.ButtonBase().
		Style(styles...).
		Label(label).
		Tooltip(tooltip).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize), s.Shrink(0))
		})
	return btn
}

// renderHeaderIconBtn 渲染顶栏专用 34×34 无边框圆形居中图标按钮。
func renderHeaderIconBtn[I ui.SVGValue, L ui.StringValue, T ui.StringValue](
	icon I,
	iconSize float32,
	label L,
	tooltip T,
	onClick func(),
) ui.Element {
	return ui.ButtonBase().
		Style(stHeaderIconBtn).
		Label(label).
		Tooltip(tooltip).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize), s.Shrink(0))
		})
}

// renderMediaIconBtn 渲染播放器/漫画深色挡板上的纯白居中无边框图标按钮。
func renderMediaIconBtn[I ui.SVGValue, L ui.StringValue, T ui.StringValue](
	icon I,
	iconSize float32,
	label L,
	tooltip T,
	onClick func(),
) ui.Element {
	return ui.ButtonBase().
		Style(stMediaIconBtn).
		Label(label).
		Tooltip(tooltip).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(s.Hex("#FFFFFF")), s.Shrink(0))
		})
}

// renderMediaPillBtn 渲染媒体挡板上的半透明胶囊按钮。
func renderMediaPillBtn[L ui.StringValue](label L, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stMediaPillBtn)
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Hex("#FFFFFF")), s.SingleLine(true))
		})
}

// renderRailItem 基于 ui.ButtonBase 渲染无边框 M3E 左侧导航胶囊（展开左对齐，收起严格居中）。
func renderRailItem(
	expanded func() bool,
	selected func() bool,
	icon func() *ui.SVG,
	label func() string,
	onClick func(),
) ui.Element {
	return ui.ButtonBase().
		Style(stRailItemBase, s.Dynamic(func() s.Attr {
			exp := expanded == nil || expanded()
			sel := selected != nil && selected()
			pad := s.Padding(0)
			just := s.Justify(s.Center)
			if exp {
				pad = s.Padding(0, 14)
				just = s.Justify(s.Start)
			}
			if sel {
				return s.Of(pad, just, stRailItemSelected)
			}
			return s.Of(pad, just, stRailItemUnselected)
		})).
		Label(label).
		Tooltip(label).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon).Style(s.Width(20), s.Height(20), s.Shrink(0))
			if expanded != nil {
				ui.Show(expanded, func() {
					ui.Text(label).Style(
						s.FontSize(13.5),
						s.Dynamic(func() s.Attr {
							if selected != nil && selected() {
								return s.FontWeight(s.Semibold)
							}
							return s.FontWeight(s.Medium)
						}),
						s.SingleLine(true),
					)
				})
			} else {
				ui.Text(label).Style(
					s.FontSize(13.5),
					s.Dynamic(func() s.Attr {
						if selected != nil && selected() {
							return s.FontWeight(s.Semibold)
						}
						return s.FontWeight(s.Medium)
					}),
					s.SingleLine(true),
				)
			}
		})
}

// renderSegmentTab 渲染无 1px 边框的 M3E 分段标签（用于 L4 分类/目录/排序条）。
func renderSegmentTab[L ui.StringValue](label L, active func() bool, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 2+len(extraStyles))
	styles = append(styles, stSegmentTab, s.Dynamic(func() s.Attr {
		return segmentTabActiveAttr(active != nil && active())
	}))
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(13),
				s.Dynamic(func() s.Attr {
					if active != nil && active() {
						return s.FontWeight(s.Semibold)
					}
					return s.FontWeight(s.Medium)
				}),
				s.SingleLine(true),
			)
		})
}

// renderTonalOption 渲染卡片/弹窗内的无 1px 边框 M3E 色调选项胶囊。
func renderTonalOption[L ui.StringValue](label L, active func() bool, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 2+len(extraStyles))
	styles = append(styles, stTonalOption, s.Dynamic(func() s.Attr {
		return tonalOptionActiveAttr(active != nil && active())
	}))
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(12.5),
				s.Dynamic(func() s.Attr {
					if active != nil && active() {
						return s.FontWeight(s.Semibold)
					}
					return s.FontWeight(s.Medium)
				}),
				s.SingleLine(true),
			)
		})
}

// renderPrimaryBtn 基于 ui.ButtonBase 渲染无边框 M3E 主强调按钮。
func renderPrimaryBtn[L ui.StringValue](label L, icon *ui.SVG, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stPrimaryBtn)
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(17), s.Height(17), s.Shrink(0))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
		})
}

// renderTonalBtn 基于 ui.ButtonBase 渲染无边框 M3E 色调次级按钮。
func renderTonalBtn[L ui.StringValue](label L, icon *ui.SVG, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stTonalBtn)
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.Shrink(0))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
		})
}

// renderDangerBtn 基于 ui.ButtonBase 渲染无边框破坏性操作按钮。
func renderDangerBtn[L ui.StringValue](label L, icon *ui.SVG, onClick func(), extraStyles ...s.Attr) ui.Element {
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stDangerBtn)
	styles = append(styles, extraStyles...)
	return ui.ButtonBase().
		Style(styles...).
		OnClick(onClick).
		Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.Shrink(0))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
		})
}

// renderCenteredScrollPage 渲染铺满视口、内容限宽居中的单栏滚动页（保留外缘滚动，供探索/设置/统计/支持页复用）。
func renderCenteredScrollPage(maxW float32, padY, padX, gap float32, body func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(maxW),
				s.Padding(padY, padX),
				s.Gap(gap),
			).Children(func() {
				if body != nil {
					body()
				}
			})
		})
	})
}

// renderCenteredScrollPageWithTrack 渲染带滚动进度追踪的限宽居中滚动区（适配顶部进度条下方的阅读视图）。
func renderCenteredScrollPageWithTrack(scroll *ui.ScrollState, maxW float32, padY, padX, gap float32, body func()) {
	sv := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	if scroll != nil {
		sv.TrackScroll(scroll)
	}
	sv.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(maxW),
				s.Padding(padY, padX),
				s.Gap(gap),
			).Children(func() {
				if body != nil {
					body()
				}
			})
		})
	})
}

// renderTagPill 渲染无边框色调标签/实体胶囊；onClick 非空时可点击跳转，为空时作为静态元信息胶囊。
func renderTagPill[L ui.StringValue](label L, onClick func(), extraStyles ...s.Attr) ui.Element {
	if onClick != nil {
		styles := make([]s.Attr, 0, 1+len(extraStyles))
		styles = append(styles, stTagPillInteractive)
		styles = append(styles, extraStyles...)
		return ui.ButtonBase().
			Style(styles...).
			OnClick(onClick).
			Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
			})
	}
	styles := make([]s.Attr, 0, 1+len(extraStyles))
	styles = append(styles, stTagPillStatic)
	styles = append(styles, extraStyles...)
	return ui.Row().
		Style(styles...).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
		})
}

// renderSplitActionBar 渲染 M3E 连体 tonal 分体动作栏（子项搭配 stSplitBtnLeft / stSplitBtnRight）。
func renderSplitActionBar(left func(), right func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
		if left != nil {
			left()
		}
		if right != nil {
			right()
		}
	})
}

// renderSideDrawer 基于 ui.DialogBase 渲染右侧贴边全高浮层抽屉（支持点击空白与 Esc 关闭、自动滚动内容）。
func renderSideDrawer(open *ui.Signal[bool], width float32, title func() string, body func()) {
	w := width
	if w <= 0 {
		w = 380
	}
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(stDrawerBackdrop)
		panel.Style(stDrawerPanel, s.Width(w))

		// 抽屉顶栏：标题 + 关闭按钮
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(18, 16, 14, 22),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
			s.Shrink(0),
		).Children(func() {
			if title != nil {
				ui.Text(title).Style(
					s.FontSize(16),
					s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text),
					s.SingleLine(true),
					s.Shrink(1),
					s.MinWidth(0),
				)
			} else {
				ui.Spacer()
			}
			renderIconBtn(icons.Close(), 18, "Close", "Esc", func() {
				open.Set(false)
			})
		})

		ui.Box().Style(stDivider)

		// 抽屉可滚正文区
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(16, 20, 24, 22),
				s.Gap(16),
			).Children(func() {
				if body != nil {
					body()
				}
			})
		})
	})
}

// renderSectionHeader 渲染设置/探索/内容库通用的区块标题行（支持可选副标题与尾部操作插槽）。
func renderSectionHeader(title func() string, subtitle func() string, trailing func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			if title != nil {
				ui.Text(title).Style(
					s.FontSize(14),
					s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text),
					s.SingleLine(true),
				)
			}
			if subtitle != nil {
				ui.Text(subtitle).Style(stMuted, s.FontSize(12), s.LineHeight(1.4))
			}
		})
		if trailing != nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(trailing)
		}
	})
}

// renderM3Switch 渲染无文字泄漏的 Material 3 滑动开关（基于 ui.ButtonBase，零额外 Effect）。
func renderM3Switch(checked func() bool, label func() string, onToggle func()) ui.Element {
	return ui.ButtonBase().
		Label(label).
		Style(
			s.Width(46),
			s.Height(26),
			s.Padding(3),
			s.Radius(13),
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.BorderWidth(0),
			s.Cursor(s.CursorPointer),
			s.Shrink(0),
			s.Dynamic(func() s.Attr {
				if checked() {
					return s.Of(s.Background(s.Palette.Accent), s.Justify(s.End))
				}
				return s.Of(s.Background(s.Palette.SurfacePressed), s.Justify(s.Start))
			}),
		).
		OnClick(onToggle).
		Children(func() {
			ui.Box().Style(
				s.Width(20),
				s.Height(20),
				s.Radius(10),
				s.Shrink(0),
				s.Dynamic(func() s.Attr {
					if checked() {
						return s.Background(s.Palette.AccentText)
					}
					return s.Background(s.Palette.Surface)
				}),
			)
		})
}

// loadingText 返回当前语言下的简洁加载中文案（杜绝硬编码 "..."）。
func (a *App) loadingText() string {
	switch a.currentLang() {
	case i18n.LangZhHans:
		return "正在加载…"
	case i18n.LangZhHant:
		return "正在載入…"
	case i18n.LangJA:
		return "読み込み中…"
	default:
		return "Loading…"
	}
}

func (a *App) loadingTextBind() func() string {
	return func() string { return a.loadingText() }
}

// formatUserError 将底层错误映射为友好的多语言提示（禁止向用户暴露原始 Go/HTTP 错误串）。
func (a *App) formatUserError(err error) string {
	return a.formatUserErrorLang(a.currentLang(), err)
}

func (a *App) formatUserErrorPeek(err error) string {
	return a.formatUserErrorLang(a.peekLang(), err)
}

func (a *App) formatUserErrorLang(lang string, err error) string {
	if err == nil {
		return ""
	}
	isTimeout := errors.Is(err, context.DeadlineExceeded)
	var netErr net.Error
	if !isTimeout && errors.As(err, &netErr) && netErr.Timeout() {
		isTimeout = true
	}
	lowerRaw := strings.ToLower(err.Error())
	if !isTimeout && (strings.Contains(lowerRaw, "deadline exceeded") || strings.Contains(lowerRaw, "timeout") || strings.Contains(lowerRaw, "timed out")) {
		isTimeout = true
	}

	var ae *contract.APIError
	if errors.As(err, &ae) && ae != nil {
		switch ae.Code {
		case contract.ErrChallengeRequired, contract.ErrChallengeCancelled:
			return a.trLang(lang, "error_challenge")
		case contract.ErrSessionExpired:
			return a.trLang(lang, "error_session_expired")
		case contract.ErrInvalidCredentials:
			return a.trLang(lang, "error_invalid_credentials")
		case contract.ErrHTTPStatus:
			if ae.HTTPStatus > 0 {
				return a.trLang(lang, "error_http", ae.HTTPStatus)
			}
			return a.trLang(lang, "common_load_failed")
		case contract.ErrNetwork:
			if isTimeout {
				return localizedTimeoutMessage(lang)
			}
			return a.trLang(lang, "error_network")
		case contract.ErrParseEmpty, contract.ErrNotFound, contract.ErrInvalidArgument, contract.ErrUnsupported, contract.ErrInternal:
			return a.trLang(lang, "common_load_failed")
		}
	}

	if isTimeout {
		return localizedTimeoutMessage(lang)
	}
	return a.trLang(lang, "common_load_failed")
}

func localizedTimeoutMessage(lang string) string {
	switch lang {
	case i18n.LangZhHans:
		return "网络连接超时，请检查网络或代理后重试"
	case i18n.LangZhHant:
		return "網路連線逾時，請檢查網路或代理後重試"
	case i18n.LangJA:
		return "接続がタイムアウトしました。ネットワークまたはプロキシ設定を確認して再試行してください"
	default:
		return "Connection timed out — check your network or proxy and try again"
	}
}

// localizedColumnLabel 返回本地化列数标签（1 单列详情 / 2 两列 / 3 三列）。
func (a *App) localizedColumnLabel(cols int) string {
	switch cols {
	case 1:
		return a.tr("settings_reader_layout_editorial")
	case 2:
		return a.tr("settings_comic_columns_double")
	default:
		return a.tr("settings_comic_columns_triple")
	}
}

// renderEmptyState 渲染统一空态提示（低对比度图标 + 标题 + 说明 + 可选主操作）。
func renderEmptyState(icon *ui.SVG, title func() string, subtitle func() string, actionLabel func() string, onAction func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(44, 24),
		s.Gap(10),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(36), s.Height(36), s.TextColor(s.Palette.TextMuted))
		}
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		if subtitle != nil {
			ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(420))
		}
		if actionLabel != nil && onAction != nil {
			renderTonalBtn(actionLabel, nil, onAction)
		}
	})
}

// renderErrorState 渲染统一错误态（友好本地化提示 + 清晰的 M3E 重试按钮，对齐 DESIGN.md）。
func renderErrorState(msg func() string, retryLabel func() string, onRetry func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(44, 24),
		s.Gap(14),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Box().Style(
			s.Width(48),
			s.Height(48),
			s.Radius(24),
			s.Background(s.Palette.SurfaceHover),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icons.Warning()).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Danger))
		})
		ui.Text(msg).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.MaxWidth(460))
		if onRetry != nil {
			renderPrimaryBtn(retryLabel, icons.Refresh(), onRetry)
		}
	})
}

// renderLoadingState 渲染统一加载态（使用 MyGo 原生 ui.Spinner 与柔和本地化提示，禁用 "..." 文本）。
func renderLoadingState(label func() string) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(48, 24),
		s.Gap(12),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		sp := ui.Spinner().Style(s.FontSize(22), s.TextColor(s.Palette.Accent))
		if label != nil {
			sp.Label(label)
			ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// coverOverlaySpec 定义封面容器上的绝对定位叠层（对齐 Android VideoGridCard / CoverCornerBadge / UnifiedLibraryScreen）。
type coverOverlaySpec struct {
	TopLeftBadge     func() string
	TopLeftShow      func() bool // 可选响应式显隐控制，nil 表示只要 TopLeftBadge 非 nil 即显示
	BottomLeftBadge  string
	BottomLeftBg     s.Color // 零值默认使用深灰半透明胶囊
	BottomRightBadge string
	Progress         float64 // 0..1，>0 时在封面底部贴边绘制细播放进度条
}

// videoBadgeBgColor 按移动端 VideoGridCard.kt 语义分色（字幕红 / 无码蓝 / 其他深灰）。
func videoBadgeBgColor(label string) s.Color {
	low := strings.ToLower(strings.TrimSpace(label))
	switch {
	case strings.Contains(low, "字幕") || strings.Contains(low, "subtitle"):
		return s.RGBA(153, 27, 27, 0.88)
	case strings.Contains(low, "碼") || strings.Contains(low, "码") || strings.Contains(low, "uncensored"):
		return s.RGBA(30, 64, 175, 0.88)
	default:
		return s.RGBA(31, 41, 55, 0.88)
	}
}

// firstVideoBadge 取卡片主语义角标（对齐移动端 video.badges.firstOrNull()，避免拼接过长遮挡时长）。
func firstVideoBadge(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if idx := strings.Index(trimmed, " · "); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	return trimmed
}

// renderCoverBitmap 使用共享 media.Loader 异步加载经 core-go 代理的封面位图，
// 卸载时自动取消未完成请求，保证不在视图体或后台线程直接读写信号。
func (a *App) renderCoverBitmap(proxyURL string, maxSide int, width, height float32, fallbackIcon *ui.SVG) {
	a.renderCoverWithOverlays(proxyURL, maxSide, width, height, fallbackIcon, coverOverlaySpec{})
}

// renderCoverWithOverlays 在封面容器内按需叠放左上角介质微标、左下角语义角标、右下角时长/状态胶囊与底部进度条，
// 彻底避免卡片底部文字区拥挤或长标题溢出遮盖时长。
func (a *App) renderCoverWithOverlays(proxyURL string, maxSide int, width, height float32, fallbackIcon *ui.SVG, ov coverOverlaySpec) {
	c := ui.Current()
	bmpSig := ui.NewSignal[*ui.Bitmap](nil)

	if trimmed := strings.TrimSpace(proxyURL); trimmed != "" && a.mediaLoader != nil {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		if cached := a.mediaLoader.FetchBitmap(ctx, trimmed, maxSide, func(b *ui.Bitmap, err error) {
			if err == nil && b != nil && c != nil {
				c.Post(func() {
					if ctx.Err() == nil {
						bmpSig.Set(b)
					}
				})
			}
		}); cached != nil {
			// NOTE: 命中内存缓存时直接用初始信号值展示，不在视图体调用 Set。
			bmpSig = ui.NewSignal[*ui.Bitmap](cached)
		}
	}

	boxStyle := s.Of(
		s.Radius(10),
		s.Background(s.Palette.SurfaceHover),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Overflow(s.Clip),
		s.Shrink(0),
	)
	if width > 0 {
		boxStyle = s.Of(boxStyle, s.Width(width))
	} else {
		boxStyle = s.Of(boxStyle, s.Width(s.Fill))
	}
	if height > 0 {
		boxStyle = s.Of(boxStyle, s.Height(height))
	}

	bottomLeft := strings.TrimSpace(ov.BottomLeftBadge)
	bottomRight := strings.TrimSpace(ov.BottomRightBadge)
	hasProgress := ov.Progress > 0
	prog := ov.Progress
	if prog > 1 {
		prog = 1
	}

	ui.Box().Style(boxStyle).Children(func() {
		ui.Show(func() bool { return bmpSig.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmpSig.Get() }).
				Fit(ui.Cover).
				Style(s.Width(s.Fill), s.Height(s.Fill))
		}, func() {
			if fallbackIcon != nil {
				ui.Icon(fallbackIcon).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
			}
		})

		if ov.TopLeftBadge != nil {
			renderTopLeft := func() {
				ui.Text(ov.TopLeftBadge).Style(
					s.Position(s.Absolute), s.Top(7), s.Left(7),
					s.Padding(3, 7), s.Radius(7),
					s.Background(s.RGBA(12, 12, 14, 0.72)),
					s.TextColor(s.Hex("#FFFFFF")),
					s.FontSize(10.5), s.FontWeight(s.Medium),
					s.SingleLine(true),
				)
			}
			if ov.TopLeftShow != nil {
				ui.Show(ov.TopLeftShow, renderTopLeft)
			} else {
				renderTopLeft()
			}
		}

		if bottomLeft != "" || bottomRight != "" {
			bottomInset := float32(7)
			if hasProgress {
				bottomInset = 8
			}
			ui.Row().Style(
				s.Position(s.Absolute), s.Bottom(bottomInset), s.Left(7), s.Right(7),
				s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
			).Children(func() {
				if bottomLeft != "" {
					bg := ov.BottomLeftBg
					if bg.A == 0 {
						bg = s.RGBA(12, 12, 14, 0.78)
					}
					ui.Text(bottomLeft).Style(
						s.Padding(3, 7), s.Radius(7),
						s.Background(bg),
						s.TextColor(s.Hex("#FFFFFF")),
						s.FontSize(10.5), s.FontWeight(s.Medium),
						s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
					)
				} else {
					ui.Box().Style(s.Width(0), s.Height(0))
				}
				if bottomRight != "" {
					ui.Text(bottomRight).Style(
						s.Padding(3, 7), s.Radius(7),
						s.Background(s.RGBA(12, 12, 14, 0.78)),
						s.TextColor(s.Hex("#FFFFFF")),
						s.FontSize(10.5), s.FontWeight(s.Medium),
						s.SingleLine(true), s.Shrink(0),
					)
				}
			})
		}

		if hasProgress {
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(3),
				s.Background(s.RGBA(0, 0, 0, 0.45)),
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Percent(float32(prog*100))), s.Height(s.Fill),
					s.Background(s.Palette.Accent),
				)
			})
		}
	})
}

// formatDurationHuman 将毫秒时长按当前界面语言格式化为简洁可读文案。
func (a *App) formatDurationHuman(ms int64, lang string) string {
	if ms <= 0 {
		return a.trLang(lang, "usage_duration_minutes", 0)
	}
	if ms < 60_000 {
		return a.trLang(lang, "usage_duration_less_than_minute")
	}
	totalMin := int(ms / 60_000)
	hours := totalMin / 60
	mins := totalMin % 60
	switch {
	case hours > 0 && mins > 0:
		return a.trLang(lang, "usage_duration_hours_minutes", hours, mins)
	case hours > 0:
		return a.trLang(lang, "usage_duration_hours", hours)
	default:
		return a.trLang(lang, "usage_duration_minutes", mins)
	}
}

// parseDurationMs 将 "1:59:09" 或 "12:30" 等时长文本解析为毫秒，用于播放进度条比例计算。
func parseDurationMs(duration string) int64 {
	trimmed := strings.TrimSpace(duration)
	if trimmed == "" {
		return 0
	}
	parts := strings.Split(trimmed, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	nums := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return 0
		}
		var n int64
		for _, ch := range p {
			if ch < '0' || ch > '9' {
				return 0
			}
			n = n*10 + int64(ch-'0')
		}
		nums = append(nums, n)
	}
	if len(nums) == 3 {
		return (nums[0]*3600 + nums[1]*60 + nums[2]) * 1000
	}
	return (nums[0]*60 + nums[1]) * 1000
}

// formatPlaybackClock 将播放器毫秒位置格式化为 mm:ss 或 hh:mm:ss。
func formatPlaybackClock(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := ms / 1000
	h := sec / 3600
	m := (sec % 3600) / 60
	sVal := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sVal)
	}
	return fmt.Sprintf("%02d:%02d", m, sVal)
}

// formatBytesHuman 将字节数格式化为 MB/GB 可读字符串。
func formatBytesHuman(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const (
		kb = 1024.0
		mb = 1024.0 * 1024.0
		gb = 1024.0 * 1024.0 * 1024.0
	)
	f := float64(n)
	switch {
	case f >= gb:
		return fmt.Sprintf("%.2f GB", f/gb)
	case f >= mb:
		return fmt.Sprintf("%.1f MB", f/mb)
	case f >= kb:
		return fmt.Sprintf("%.1f KB", f/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// formatRelativeDate 格式化毫秒时间戳为本地短日期。
func formatRelativeDate(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Local().Format("01-02 15:04")
}

// clampInt 将整数限制在 [lo, hi] 之间。
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ensureMediaLoaderForTest 在需要时安全返回共享加载器。
func (a *App) media() *media.Loader {
	return a.mediaLoader
}
