package app.missu.ui.list

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.changedToUpIgnoreConsumed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionOnScreen
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.toSize
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import app.missu.ui.components.PageTitleTextStyle
import app.missu.ui.components.elasticPress
import app.missu.ui.theme.LocalDarkTheme

private val PopoverOuterRadius = 22.dp
private val PopoverCardInset = 8.dp
private val PopoverItemRadius = 14.dp
private val PopoverAnchorGap = 6.dp
private val PopoverScreenMargin = 16.dp

/**
 * 切源与主选项弹层，参考 FlClash `prism_ui/lib/popup.dart` 的同心圆角悬浮卡片与弹簧绽放动效，
 * 同时保留「按住不放 → 下滑划选 → 松手生效」的连贯手势与轻触觉刻度反馈。
 */
@Composable
internal fun <T> VideoOptionMenu(
    text: String,
    options: List<T>,
    selected: T?,
    onSelect: (T) -> Unit,
    optionLabel: @Composable (T) -> String,
    modifier: Modifier = Modifier,
    titleStyle: Boolean = false,
) {
    var menuOpen by remember { mutableStateOf(false) }
    var popupMounted by remember { mutableStateOf(false) }
    var highlightedIndex by remember { mutableIntStateOf(-1) }
    var anchorTopLeft by remember { mutableStateOf(Offset.Zero) }
    val itemBounds = remember { mutableMapOf<Int, Rect>() }
    val currentOptions by rememberUpdatedState(options)
    val currentOnSelect by rememberUpdatedState(onSelect)
    val haptics = LocalHapticFeedback.current
    val progress = remember { Animatable(0f) }

    LaunchedEffect(menuOpen) {
        if (menuOpen) {
            popupMounted = true
            progress.animateTo(
                targetValue = 1f,
                animationSpec = spring(dampingRatio = 0.78f, stiffness = 420f),
            )
        } else if (popupMounted) {
            progress.animateTo(
                targetValue = 0f,
                animationSpec = tween(durationMillis = 135, easing = FastOutLinearInEasing),
            )
            popupMounted = false
            itemBounds.clear()
        }
    }

    LaunchedEffect(highlightedIndex) {
        if (highlightedIndex >= 0 && menuOpen) {
            haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        }
    }

    val density = LocalDensity.current
    val positionProvider = remember(density) {
        val gapPx = with(density) { PopoverAnchorGap.roundToPx() }
        val marginPx = with(density) { PopoverScreenMargin.roundToPx() }
        object : PopupPositionProvider {
            override fun calculatePosition(
                anchorBounds: IntRect,
                windowSize: IntSize,
                layoutDirection: LayoutDirection,
                popupContentSize: IntSize,
            ): IntOffset {
                val rawX = if (layoutDirection == LayoutDirection.Ltr) {
                    anchorBounds.left - with(density) { 4.dp.roundToPx() }
                } else {
                    anchorBounds.right - popupContentSize.width + with(density) { 4.dp.roundToPx() }
                }
                val x = rawX.coerceIn(marginPx, (windowSize.width - popupContentSize.width - marginPx).coerceAtLeast(marginPx))
                val belowY = anchorBounds.bottom + gapPx
                val aboveY = anchorBounds.top - popupContentSize.height - gapPx
                val y = if (belowY + popupContentSize.height + marginPx <= windowSize.height) {
                    belowY
                } else {
                    aboveY.coerceAtLeast(marginPx)
                }
                return IntOffset(x, y)
            }
        }
    }

    Box(
        modifier
            .onGloballyPositioned { anchorTopLeft = it.positionOnScreen() }
            .pointerInput(Unit) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                    val wasOpen = menuOpen
                    var dragged = false
                    menuOpen = true
                    while (true) {
                        val event = awaitPointerEvent(PointerEventPass.Initial)
                        val change = event.changes.firstOrNull { it.id == down.id } ?: continue
                        if ((change.position - down.position).getDistance() > viewConfiguration.touchSlop) {
                            dragged = true
                        }
                        val optionIndex = itemBounds.entries.firstOrNull { (_, bounds) ->
                            bounds.contains(anchorTopLeft + change.position)
                        }?.key ?: -1
                        if (change.changedToUpIgnoreConsumed()) {
                            change.consume()
                            menuOpen = if (optionIndex >= 0 || dragged) false else !wasOpen
                            highlightedIndex = -1
                            currentOptions.getOrNull(optionIndex)?.let(currentOnSelect)
                            break
                        }
                        if (!change.pressed) {
                            menuOpen = false
                            break
                        }
                        highlightedIndex = optionIndex
                    }
                    highlightedIndex = -1
                }
            },
    ) {
        if (titleStyle) {
            val chevronRotation by animateFloatAsState(
                targetValue = if (menuOpen) 180f else 0f,
                animationSpec = spring(dampingRatio = 0.82f, stiffness = 460f),
                label = "title-menu-chevron",
            )
            Row(
                modifier = Modifier
                    .elasticPress(swellScale = 1.03f)
                    .clip(RoundedCornerShape(10.dp))
                    .clickable { menuOpen = !menuOpen }
                    .padding(vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = text,
                    style = PageTitleTextStyle,
                    color = MaterialTheme.colorScheme.onBackground,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Icon(
                    imageVector = Icons.Outlined.KeyboardArrowDown,
                    contentDescription = null,
                    tint = if (menuOpen) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.size(20.dp).rotate(chevronRotation),
                )
            }
        } else {
            VideoControlButton(
                text = text,
                expanded = menuOpen,
                onClick = { menuOpen = !menuOpen },
            )
        }

        if (popupMounted) {
            val isDark = LocalDarkTheme.current
            val surfaceColor = MaterialTheme.colorScheme.surfaceContainerHigh.copy(
                alpha = if (isDark) 0.96f else 0.98f,
            )
            val rimColor = if (isDark) {
                Color.White.copy(alpha = 0.14f)
            } else {
                Color.Black.copy(alpha = 0.08f)
            }

            Popup(
                popupPositionProvider = positionProvider,
                onDismissRequest = {
                    menuOpen = false
                    highlightedIndex = -1
                },
                properties = PopupProperties(focusable = true),
            ) {
                val p = progress.value
                val clampedAlpha = p.coerceIn(0f, 1f)
                val scale = 0.86f + 0.14f * p
                val liftPx = with(density) { (1f - clampedAlpha) * (-6.dp.toPx()) }

                Surface(
                    shape = RoundedCornerShape(PopoverOuterRadius),
                    color = surfaceColor,
                    border = BorderStroke(0.8.dp, rimColor),
                    shadowElevation = 14.dp,
                    modifier = Modifier
                        .graphicsLayer {
                            transformOrigin = TransformOrigin(0.08f, 0f)
                            scaleX = scale
                            scaleY = scale
                            alpha = clampedAlpha
                            translationY = liftPx
                        }
                        .widthIn(min = 196.dp, max = 264.dp)
                        .heightIn(max = 360.dp),
                ) {
                    Column(
                        modifier = Modifier
                            .verticalScroll(rememberScrollState())
                            .padding(PopoverCardInset),
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        options.forEachIndexed { index, option ->
                            val isSelected = option == selected
                            val isHighlighted = index == highlightedIndex
                            val itemBg by animateColorAsState(
                                targetValue = when {
                                    isHighlighted -> MaterialTheme.colorScheme.secondaryContainer
                                    isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.14f else 0.10f)
                                    else -> Color.Transparent
                                },
                                animationSpec = tween(durationMillis = 120),
                                label = "popover-item-bg",
                            )
                            val itemFg = when {
                                isHighlighted -> MaterialTheme.colorScheme.onSecondaryContainer
                                isSelected -> MaterialTheme.colorScheme.primary
                                else -> MaterialTheme.colorScheme.onSurface
                            }
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .onGloballyPositioned {
                                        itemBounds[index] = Rect(it.positionOnScreen(), it.size.toSize())
                                    }
                                    .clip(RoundedCornerShape(PopoverItemRadius))
                                    .background(itemBg)
                                    .clickable {
                                        menuOpen = false
                                        highlightedIndex = -1
                                        onSelect(option)
                                    }
                                    .padding(horizontal = 12.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = optionLabel(option),
                                    style = MaterialTheme.typography.bodyLarge,
                                    fontWeight = if (isSelected || isHighlighted) FontWeight.SemiBold else FontWeight.Normal,
                                    color = itemFg,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                if (isSelected) {
                                    Spacer(Modifier.width(8.dp))
                                    Icon(
                                        imageVector = Icons.Outlined.Check,
                                        contentDescription = null,
                                        tint = itemFg,
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
