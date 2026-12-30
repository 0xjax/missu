@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.components

import android.os.SystemClock
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentScope
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.ui.common.LoadMoreState
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged

/**
 * 页面级三态（加载 / 空 / 错误）的统一表达。
 *
 * NOTE: 以前每个页面各写一份 `CenteredHint`，字号、间距、图标、重试按钮的形状都不一致；
 * 统一到这里后，M3E 的 `LoadingIndicator` 与 `FilledTonalButton` 只在一个地方改。
 * 细节态（详情页正文内的行内错误等）仍在各自页面内处理，不走这里。
 */

/**
 * 页面状态之间的过渡：M3 的 **fade through**。
 *
 * NOTE: 之前「转圈」到「内容」是一次硬切——加载指示一消失，整页内容就"啪"地出现。M3 对
 * 这种**表面级变化**给的动效就是 fade through：旧内容 90ms 淡出，新内容等 90ms 再 210ms 淡入，
 * 并伴随极轻微的放大（0.96 → 1）。两段不重叠，所以看不到两块内容同时存在的重影。
 * NOTE: `contentKey` 用状态的**类型**——分页时 Content→Content 只是数据变了，不该整页重放动画。
 */
@Composable
fun <S : Any> PageStateTransition(
    state: S,
    modifier: Modifier = Modifier,
    content: @Composable AnimatedContentScope.(S) -> Unit,
) {
    AnimatedContent(
        targetState = state,
        modifier = modifier,
        contentKey = { it::class },
        transitionSpec = {
            (
                fadeIn(animationSpec = tween(durationMillis = 210, delayMillis = 90)) +
                    scaleIn(animationSpec = tween(durationMillis = 210, delayMillis = 90), initialScale = 0.96f)
                ).togetherWith(
                fadeOut(animationSpec = tween(durationMillis = 90)),
            )
        },
        label = "page-state",
        content = content,
    )
}

/** 加载态：居中的 M3E `LoadingIndicator`。 */
@Composable
fun LoadingHint(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        LoadingIndicator()
    }
}

/**
 * 空态：图标 + 标题 + 说明，可选一个主行动。
 *
 * NOTE: 空态不是 M3E 的官方组件（官方只有加载与进度），所以按 feedback 规范自绘：
 * 图标降一档对比度（onSurfaceVariant），行动用 `FilledTonalButton`——空态的行动是"建议"而非主操作。
 */
@Composable
fun EmptyHint(
    icon: ImageVector,
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(horizontal = 32.dp),
        ) {
            ExpressiveIconBadge(
                icon = icon,
                shape = MaterialShapes.Cookie9Sided.toShape(),
                containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                size = 72.dp,
                iconSize = 32.dp,
            )
            Spacer(Modifier.height(18.dp))
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
                textAlign = TextAlign.Center,
            )
            if (subtitle != null) {
                Spacer(Modifier.height(6.dp))
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
            }
            if (actionLabel != null && onAction != null) {
                Spacer(Modifier.height(20.dp))
                FilledTonalButton(
                    onClick = onAction,
                    shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                ) { Text(actionLabel) }
            }
        }
    }
}

/** 错误态：M3E 要求错误必须可重试，所以重试按钮不是可选项。 */
@Composable
fun ErrorHint(message: String, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(horizontal = 32.dp),
        ) {
            ExpressiveIconBadge(
                icon = Icons.Outlined.Warning,
                shape = MaterialShapes.SoftBurst.toShape(),
                containerColor = MaterialTheme.colorScheme.errorContainer,
                contentColor = MaterialTheme.colorScheme.onErrorContainer,
                size = 72.dp,
                iconSize = 30.dp,
            )
            Spacer(Modifier.height(16.dp))
            Text(
                text = message,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(18.dp))
            FilledTonalButton(
                onClick = onRetry,
                shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
            ) { Text(stringResource(R.string.common_retry)) }
        }
    }
}

/** 脚注的固定高度：三态之间切换时列表底部不跟着抖。 */
private val LoadMoreFooterHeight = 56.dp

/**
 * 自动加载的提前量，单位是**格**。
 *
 * NOTE: 列表末尾通常挂载 1 格 [LoadMoreFooter]（索引为 `total - 1`），实际最后一个内容项索引为
 * `total - 2`。设阈值为 1 格即等价于「可视窗口最后一行的下一行（视口外）已无内容项，最后一个内容项
 * 已进入视口」才触发下一页：
 * - 首屏若不满一屏（最后一行数量不足或视口外无下一行），自动补载 1 页至视口外至少有下一行即停；
 * - 只要视口外还有下一行内容，绝不提前偷跑多余页面。
 */
private const val LoadMorePrefetchItems = 1

/** 相邻两次自动翻页之间的最小冷却间隔（毫秒），防止快速连滚短时间内连续触碰源站限流。 */
private const val LoadMoreCooldownMs = 1500L

/**
 * 分页列表的脚注：加载中 / 没取到可重试 / 还有下一页（冷却中或兜底手动点击） / 已经到底。
 *
 * NOTE: 各状态共用固定高度，切态时列表底部不跳动。
 */
@Composable
fun LoadMoreFooter(
    nextPage: Int?,
    state: LoadMoreState,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier.fillMaxWidth().height(LoadMoreFooterHeight),
        contentAlignment = Alignment.Center,
    ) {
        when {
            nextPage == null -> Text(
                text = stringResource(R.string.common_load_end),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            state == LoadMoreState.Loading -> LoadingIndicator()

            state == LoadMoreState.Failed -> TextButton(onClick = onRetry) {
                Text(stringResource(R.string.common_load_failed))
            }

            // LoadMoreState.Idle：视口外无下一行时由 LoadMoreOnScroll 自动触发，保持安静占位避免闪烁。
        }
    }
}

/**
 * 当视口外不再存在「可视窗口最后一行的下一行」（即最后一个内容项已进入视口）时自动取下一页，
 * 并以 1.5s 冷却间隔防止高频翻页触发限流。
 *
 * NOTE: 若首屏内容不足一屏（含最后一行未铺满），条件成立会自动补载 1 页，补至视口外有下一行即停；
 * 不会再像旧阈值（6 格）那样在视口外已有 1–2 行时额外多拉一页。
 * WARNING: `enabled` 必须在 Loading / Failed 时为 false，否则失败之后用户每滚一下就是一次
 * 偷偷的重试，而界面还停在「失败了」的样子。
 */
@Composable
fun LoadMoreOnScroll(
    state: LazyGridState,
    enabled: Boolean,
    onLoadMore: () -> Unit,
) {
    val canLoad by rememberUpdatedState(enabled)
    val load by rememberUpdatedState(onLoadMore)
    LaunchedEffect(state) {
        var lastTriggerAt = 0L
        snapshotFlow {
            val layout = state.layoutInfo
            layout.totalItemsCount to (layout.visibleItemsInfo.lastOrNull()?.index ?: -1)
        }
            .distinctUntilChanged()
            .collectLatest { (total, last) ->
                if (!canLoad || total <= 0 || last < 0) return@collectLatest
                if (total - 1 - last > LoadMorePrefetchItems) return@collectLatest
                val now = SystemClock.elapsedRealtime()
                val waitMs = if (lastTriggerAt > 0L) LoadMoreCooldownMs - (now - lastTriggerAt) else 0L
                if (waitMs > 0L) delay(waitMs)
                if (!canLoad) return@collectLatest
                lastTriggerAt = SystemClock.elapsedRealtime()
                load()
            }
    }
}


/** LazyColumn 与网格共用同一套末尾判据与冷却防限流语义。 */
@Composable
fun LoadMoreOnScroll(
    state: LazyListState,
    enabled: Boolean,
    onLoadMore: () -> Unit,
) {
    val canLoad by rememberUpdatedState(enabled)
    val load by rememberUpdatedState(onLoadMore)
    LaunchedEffect(state) {
        var lastTriggerAt = 0L
        snapshotFlow {
            val layout = state.layoutInfo
            layout.totalItemsCount to (layout.visibleItemsInfo.lastOrNull()?.index ?: -1)
        }
            .distinctUntilChanged()
            .collectLatest { (total, last) ->
                if (!canLoad || total <= 0 || last < 0) return@collectLatest
                if (total - 1 - last > LoadMorePrefetchItems) return@collectLatest
                val now = SystemClock.elapsedRealtime()
                val waitMs = if (lastTriggerAt > 0L) LoadMoreCooldownMs - (now - lastTriggerAt) else 0L
                if (waitMs > 0L) delay(waitMs)
                if (!canLoad) return@collectLatest
                lastTriggerAt = SystemClock.elapsedRealtime()
                load()
            }
    }
}
