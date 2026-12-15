package app.missu.ui.components

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** 窗口可用宽度分级，对应 Material 3 断点（<600 / 600–839 / >=840dp）。 */
enum class WindowWidthClass {
    Compact,
    Medium,
    Expanded,
}

/** 窗口可用高度分级，用于区分手机横屏等低矮宽屏与真实平板/折叠屏展开态。 */
enum class WindowHeightClass {
    Compact,
    Medium,
    Expanded,
}

/**
 * 当前可用视口的自适应布局指标。
 *
 * NOTE: 根部提供整窗尺寸决定是否显示侧边导航轨，内容区内部再按扣除导航轨后的真实可用宽度重新提供，
 * 防止 840dp 窗口展开导航轨后内容区被错误判定为可双栏。
 */
@Immutable
data class AdaptiveLayout(
    val widthDp: Dp,
    val heightDp: Dp,
    val widthClass: WindowWidthClass,
    val heightClass: WindowHeightClass,
) {
    val isCompactWidth: Boolean
        get() = widthClass == WindowWidthClass.Compact

    val isMediumWidth: Boolean
        get() = widthClass == WindowWidthClass.Medium

    val isExpandedWidth: Boolean
        get() = widthClass == WindowWidthClass.Expanded

    val isCompactHeight: Boolean
        get() = heightClass == WindowHeightClass.Compact

    /** Medium 及以上宽度隐藏底部液态玻璃导航栏，改用左侧 M3E 导航轨。 */
    val useNavigationRail: Boolean
        get() = widthClass != WindowWidthClass.Compact

    /** 仅大屏非低矮窗口默认展开宽导航轨，其余宽度保持收起节省内容空间。 */
    val expandRailByDefault: Boolean
        get() = widthDp >= 840.dp && !isCompactHeight

    /** 是否启用主从双栏布局（排除低矮横屏手机，避免纵深不足导致双栏都无法舒适滚动）。 */
    val useTwoPane: Boolean
        get() = widthDp >= 720.dp && !isCompactHeight

    /** 视频详情页是否启用左播放、右信息的双栏格局（横屏手机或平板均可并排看片与查信息）。 */
    val useTwoPanePlayer: Boolean
        get() = widthDp >= 600.dp && (widthDp > heightDp || widthDp >= 720.dp)

    /** 随窗口宽度递增的基础水平留白。 */
    val horizontalPadding: Dp
        get() = when (widthClass) {
            WindowWidthClass.Compact -> 16.dp
            WindowWidthClass.Medium -> 24.dp
            WindowWidthClass.Expanded -> 28.dp
        }

    companion object {
        /** 按给定可用宽高构造 [AdaptiveLayout]。 */
        fun from(widthDp: Dp, heightDp: Dp): AdaptiveLayout {
            val widthClass = when {
                widthDp < 600.dp -> WindowWidthClass.Compact
                widthDp < 840.dp -> WindowWidthClass.Medium
                else -> WindowWidthClass.Expanded
            }
            val heightClass = when {
                heightDp < 480.dp -> WindowHeightClass.Compact
                heightDp < 900.dp -> WindowHeightClass.Medium
                else -> WindowHeightClass.Expanded
            }
            return AdaptiveLayout(
                widthDp = widthDp,
                heightDp = heightDp,
                widthClass = widthClass,
                heightClass = heightClass,
            )
        }
    }
}

/** 各内容场景的舒适阅读与浏览最大宽度约束。 */
object AdaptiveWidths {
    val ReadableMaxWidth = 740.dp
    val FormMaxWidth = 540.dp
    val SettingsMaxWidth = 780.dp
    val FeedMaxWidth = 1080.dp
    val TabBarMaxWidth = 480.dp
    val WebtoonMaxWidth = 760.dp
}

/** 当前容器可用的自适应布局指标；默认按常见竖屏手机规格兜底。 */
val LocalAdaptiveLayout = staticCompositionLocalOf { AdaptiveLayout.from(390.dp, 844.dp) }

/** 外层是否已呈现侧边导航轨；开启时底部无需再保留浮岛导航栏高度。 */
val LocalNavigationRailVisible = staticCompositionLocalOf { false }

/** 视频详情页向上报告全屏状态的回调，用于在全屏播放时收起侧边导航轨。 */
val LocalVideoFullscreenReporter = staticCompositionLocalOf<(Boolean) -> Unit> { {} }

/** 计算居中限宽内容所需的单侧水平内边距，保持列表边缘空白仍可触控滚动。 */
fun adaptiveHorizontalPadding(
    availableWidth: Dp,
    maxContentWidth: Dp,
    minPadding: Dp = 16.dp,
): Dp = ((availableWidth - maxContentWidth) / 2f).coerceAtLeast(minPadding)

/** 根据可用宽度与用户偏好计算 16:9 影片网格实际列数。 */
fun adaptiveVideoColumns(
    availableWidth: Dp,
    preferredCompactColumns: Int,
): Int = if (preferredCompactColumns <= 1) {
    when {
        availableWidth < 600.dp -> 1
        availableWidth < 960.dp -> 2
        else -> 3
    }
} else {
    if (availableWidth < 600.dp) {
        2
    } else {
        ((availableWidth - 32.dp) / 230.dp).toInt().coerceIn(3, 5)
    }
}

/** 根据可用宽度与用户偏好（详情卡 / 双列 / 三列）计算竖版封面或书刊卡片列数。 */
fun adaptivePosterColumns(
    availableWidth: Dp,
    preferredCompactColumns: Int,
): Int = when {
    preferredCompactColumns <= 1 -> when {
        availableWidth < 680.dp -> 1
        availableWidth < 1120.dp -> 2
        else -> 3
    }
    preferredCompactColumns == 2 -> if (availableWidth < 600.dp) {
        2
    } else {
        ((availableWidth - 32.dp) / 172.dp).toInt().coerceIn(3, 6)
    }
    else -> if (availableWidth < 600.dp) {
        3
    } else {
        ((availableWidth - 32.dp) / 138.dp).toInt().coerceIn(4, 7)
    }
}

/** 计算女优/类型/厂商目录网格的自适应列数。 */
fun adaptiveDirectoryColumns(
    availableWidth: Dp,
    actresses: Boolean,
): Int = if (actresses) {
    if (availableWidth < 600.dp) 2 else ((availableWidth - 32.dp) / 210.dp).toInt().coerceIn(3, 5)
} else {
    if (availableWidth < 600.dp) 3 else ((availableWidth - 32.dp) / 140.dp).toInt().coerceIn(4, 7)
}

/** 计算诗文卡片列表在当前可用宽度下的列数。 */
fun adaptiveLiteratureColumns(availableWidth: Dp): Int = when {
    availableWidth < 640.dp -> 1
    availableWidth < 1040.dp -> 2
    else -> 3
}

/** 双栏主从界面或导航轨与内容区之间的统一垂直分隔线。 */
@Composable
fun PaneDivider(modifier: Modifier = Modifier) {
    VerticalDivider(
        modifier = modifier,
        thickness = 1.dp,
        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f),
    )
}
