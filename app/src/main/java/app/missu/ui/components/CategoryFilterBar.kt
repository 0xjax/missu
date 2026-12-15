package app.missu.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** L4 随滚单行主分类/目录条的通用选项模型。 */
data class CategoryBarItem(
    val id: String,
    val label: String,
)

/**
 * 将 L4 随滚单行分类条托管在 [PageStateTransition] 之外，避免 Loading/Content 切换时分类条随旧态淡出又重入闪烁；
 * 仅在图层阶段读取 [scrollOffsetPx]，随列表首项 1:1 滚入顶栏下方且不触发滚动期重组。
 */
@Composable
fun ScrollableCategoryHost(
    hasHeader: Boolean,
    topInset: Dp,
    scrollOffsetPx: () -> Float,
    header: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    horizontalPadding: Dp = LocalAdaptiveLayout.current.horizontalPadding,
    content: @Composable (extraTopPadding: Dp) -> Unit,
) {
    val density = LocalDensity.current
    var measuredHeightPx by remember { mutableIntStateOf(0) }
    val extraTop = if (hasHeader) {
        if (measuredHeightPx > 0) with(density) { measuredHeightPx.toDp() } + 12.dp else 48.dp
    } else {
        0.dp
    }
    Box(modifier.fillMaxSize()) {
        content(extraTop)
        if (hasHeader) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = horizontalPadding, end = horizontalPadding, top = topInset)
                    .onSizeChanged { measuredHeightPx = it.height }
                    .graphicsLayer {
                        val maxShift = (measuredHeightPx + 12.dp.toPx()).coerceAtLeast(1f)
                        val offset = scrollOffsetPx().coerceIn(0f, maxShift)
                        translationY = -offset
                        alpha = (1f - (offset / maxShift) * 1.15f).coerceIn(0f, 1f)
                    },
            ) {
                header()
            }
        }
    }
}

/**
 * 阅读与影片二级浏览页共用的 L4 随滚单行主分类/目录条。
 *
 * NOTE: 按 DESIGN.md 使用普通 M3E 语义表面（不套液态玻璃），作为列表首项随正文一起滚出视口，
 * 避免常驻高度挤压内容；仅承载当前源最高频的单个主维度，其余细粒度筛选留在右上 Tune 抽屉。
 */
@Composable
fun CategoryFilterBar(
    items: List<CategoryBarItem>,
    selectedId: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
    contentPadding: PaddingValues = PaddingValues(0.dp),
) {
    if (items.size <= 1) return
    val listState = rememberLazyListState()
    val selectedIndex = items.indexOfFirst { it.id == selectedId }
    LaunchedEffect(selectedIndex) {
        if (selectedIndex >= 0) {
            val visible = listState.layoutInfo.visibleItemsInfo
            val isVisible = visible.any { it.index == selectedIndex }
            if (!isVisible) {
                listState.animateScrollToItem((selectedIndex - 1).coerceAtLeast(0))
            }
        }
    }

    LazyRow(
        state = listState,
        modifier = modifier
            .fillMaxWidth()
            .selectableGroup(),
        contentPadding = contentPadding,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        itemsIndexed(items, key = { _, item -> item.id }) { _, item ->
            val selected = item.id == selectedId
            val containerColor by animateColorAsState(
                targetValue = if (selected) {
                    MaterialTheme.colorScheme.secondaryContainer
                } else {
                    MaterialTheme.colorScheme.surfaceContainerHigh
                },
                animationSpec = tween(durationMillis = 160),
                label = "l4-pill-bg",
            )
            val contentColor by animateColorAsState(
                targetValue = if (selected) {
                    MaterialTheme.colorScheme.onSecondaryContainer
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
                animationSpec = tween(durationMillis = 160),
                label = "l4-pill-fg",
            )
            val interactionSource = remember { MutableInteractionSource() }
            Surface(
                shape = CircleShape,
                color = containerColor,
                modifier = Modifier
                    .height(36.dp)
                    .pressScale(interactionSource, pressedScale = 0.96f)
                    .selectable(
                        selected = selected,
                        interactionSource = interactionSource,
                        indication = null,
                        role = Role.Tab,
                        onClick = { if (!selected) onSelect(item.id) },
                    ),
            ) {
                Box(
                    modifier = Modifier.padding(horizontal = 14.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = item.label,
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        color = contentColor,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}
