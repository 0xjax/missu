package app.missu.ui.components

import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.ui.search.FloatingHeaderScrim
import app.missu.ui.search.LocalSearchGlassState
import app.missu.ui.search.PageToolbarHeight
import app.missu.ui.search.SearchGlassIslandPadding
import app.missu.ui.search.SearchTriggerHeight

val LocalTabAnimatedVisibilityScope = compositionLocalOf<AnimatedVisibilityScope?> { null }

@Composable
fun LiquidToolbar(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxWidth().padding(horizontal = 20.dp)) {
        content()
    }
}

/**
 * 全站一级页与悬浮二级页统一的 72dp 顶栏：8 步缓动渐隐底衬 + 可选返回玻璃按钮 + 左侧 24sp 标题（或下拉）+ 右侧 44dp 玻璃按钮组。
 */
@Composable
fun BoxScope.FloatingPageHeader(
    statusTop: Dp,
    title: String? = null,
    extraScrimHeight: Dp = 0.dp,
    onBack: (() -> Unit)? = null,
    titleSlot: (@Composable RowScope.() -> Unit)? = null,
    actions: (@Composable RowScope.() -> Unit)? = null,
) {
    FloatingHeaderScrim(
        statusTop = statusTop,
        contentHeight = PageToolbarHeight + extraScrimHeight,
    )
    Row(
        modifier = Modifier
            .align(Alignment.TopCenter)
            .fillMaxWidth()
            .padding(top = statusTop, start = 20.dp, end = 20.dp)
            .height(PageToolbarHeight),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (onBack != null) {
            LiquidGlassIsland {
                FilledTonalButton(
                    onClick = onBack,
                    modifier = Modifier.size(SearchTriggerHeight),
                    shape = CircleShape,
                    colors = ButtonDefaults.filledTonalButtonColors(
                        containerColor = if (LocalSearchGlassState.current == null) {
                            MaterialTheme.colorScheme.surfaceContainerHigh
                        } else {
                            Color.Transparent
                        },
                        contentColor = MaterialTheme.colorScheme.onSurface,
                    ),
                    contentPadding = PaddingValues(0.dp),
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Outlined.ArrowBack,
                        contentDescription = stringResource(R.string.common_back),
                        modifier = Modifier.size(22.dp),
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
        }
        Row(
            modifier = Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (titleSlot != null) {
                titleSlot()
            } else if (title != null) {
                Text(
                    text = title,
                    style = PageTitleTextStyle,
                    color = MaterialTheme.colorScheme.onBackground,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (actions != null) {
            Spacer(Modifier.width(12.dp))
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
                content = actions,
            )
        }
    }
}

@Composable
fun LiquidGlassIsland(
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val glassState = LocalSearchGlassState.current
    if (glassState == null) {
        Surface(
            modifier = modifier.elasticPress(),
            shape = CircleShape,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
        ) {
            Box(Modifier.padding(SearchGlassIslandPadding)) { content() }
        }
        return
    }

    val style = rememberLiquidGlassStyle(CircleShape)
    Box(
        modifier
            .elasticPress()
            .liquidGlass(
                backdrop = glassState,
                style = style,
            ),
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.padding(SearchGlassIslandPadding)) { content() }
    }
}
