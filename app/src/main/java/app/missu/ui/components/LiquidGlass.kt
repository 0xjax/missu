package app.missu.ui.components

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.kyant.backdrop.Backdrop
import com.kyant.backdrop.backdrops.LayerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop
import com.kyant.backdrop.drawBackdrop
import com.kyant.backdrop.effects.blur
import com.kyant.backdrop.effects.lens
import com.kyant.backdrop.effects.vibrancy

@Composable
internal fun rememberLiquidBackdrop(): LayerBackdrop {
    val background = MaterialTheme.colorScheme.background
    return rememberLayerBackdrop {
        drawRect(background)
        drawContent()
    }
}

internal data class LiquidGlassStyle(
    val shape: RoundedCornerShape,
    val tint: Color,
)

@Composable
internal fun rememberLiquidGlassStyle(
    shape: RoundedCornerShape,
    tint: Color? = null,
): LiquidGlassStyle {
    val resolvedTint = tint ?: MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.32f)
    return remember(resolvedTint, shape) { LiquidGlassStyle(shape, resolvedTint) }
}

internal fun Modifier.liquidGlass(
    backdrop: Backdrop,
    style: LiquidGlassStyle,
): Modifier = drawBackdrop(
    backdrop = backdrop,
    shape = { style.shape },
    effects = {
        vibrancy()
        blur(8.dp.toPx())
        lens(16.dp.toPx(), 24.dp.toPx(), chromaticAberration = true)
    },
    onDrawSurface = { drawRect(style.tint) },
)
