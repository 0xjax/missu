@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.account

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.store.UsageDay
import app.missu.data.store.usageTotal
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.ExpressiveIconBadge
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.pressScale
import app.missu.ui.search.PageToolbarHeight
import app.missu.ui.usage.formatUsageDuration
import java.time.LocalDate

@Composable
fun MyHomeScreen(
    favoritesCount: Int,
    historyCount: Int,
    usageDays: List<UsageDay>,
    onOpenFavorites: () -> Unit,
    onOpenHistory: () -> Unit,
    onOpenUsage: () -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
    selectedItemKey: String? = null,
) {
    val listState = rememberLazyListState()
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val adaptive = LocalAdaptiveLayout.current
    LaunchedEffect(scrollToTopSignal) {
        if (scrollToTopSignal > 0) listState.animateScrollToItem(0)
    }
    val todayTotal = usageTotal(usageDays, LocalDate.now(), 1)

    Box(modifier.fillMaxSize()) {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val horizontalPad = if (maxWidth >= 600.dp) {
                adaptiveHorizontalPadding(maxWidth, AdaptiveWidths.SettingsMaxWidth, adaptive.horizontalPadding)
            } else {
                16.dp
            }
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(
                    start = horizontalPad,
                    end = horizontalPad,
                    top = statusTop + PageToolbarHeight + 8.dp,
                    bottom = LocalFloatingNavigationBarInset.current + 28.dp,
                ),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                item(key = "library-bento") {
                    val historySelected = selectedItemKey == "history"
                    Row(
                        modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        LibraryBentoCard(
                            icon = Icons.Outlined.FavoriteBorder,
                            badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                            containerColor = MaterialTheme.colorScheme.secondaryContainer,
                            contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
                            badgeContainer = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.10f),
                            title = stringResource(R.string.comic_favorites_tab),
                            count = favoritesCount,
                            onClick = onOpenFavorites,
                            selected = selectedItemKey == "favorites",
                            modifier = Modifier.weight(1f).fillMaxHeight(),
                        )
                        LibraryBentoCard(
                            icon = Icons.Outlined.History,
                            badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                            containerColor = if (historySelected) {
                                MaterialTheme.colorScheme.secondaryContainer
                            } else {
                                MaterialTheme.colorScheme.surfaceContainerHigh
                            },
                            contentColor = if (historySelected) {
                                MaterialTheme.colorScheme.onSecondaryContainer
                            } else {
                                MaterialTheme.colorScheme.onSurface
                            },
                            badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                            badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                            title = stringResource(R.string.history_title),
                            count = historyCount,
                            onClick = onOpenHistory,
                            selected = historySelected,
                            modifier = Modifier.weight(1f).fillMaxHeight(),
                        )
                    }
                }
                item(key = "actions-group") {
                    GroupSurface {
                        MyHomeRow(
                            icon = Icons.Outlined.Schedule,
                            badgeShape = MaterialShapes.Sunny.toShape(),
                            badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                            badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                            title = stringResource(R.string.usage_title),
                            subtitle = stringResource(R.string.usage_home_title, formatUsageDuration(todayTotal)),
                            onClick = onOpenUsage,
                            selected = selectedItemKey == "usage",
                        )
                        GroupDivider(start = 74.dp)
                        MyHomeRow(
                            icon = Icons.Outlined.Settings,
                            badgeShape = MaterialShapes.Arch.toShape(),
                            badgeContainer = MaterialTheme.colorScheme.surfaceContainerHighest,
                            badgeContent = MaterialTheme.colorScheme.onSurfaceVariant,
                            title = stringResource(R.string.settings_title),
                            subtitle = "${stringResource(R.string.settings_appearance)} · ${stringResource(R.string.settings_language)}",
                            onClick = onOpenSettings,
                            selected = selectedItemKey == "settings",
                        )
                    }
                }
            }
        }
        FloatingPageHeader(
            statusTop = statusTop,
            title = stringResource(R.string.nav_account),
        )
    }
}

@Composable
private fun LibraryBentoCard(
    icon: ImageVector,
    badgeShape: Shape,
    containerColor: Color,
    contentColor: Color,
    badgeContainer: Color,
    title: String,
    count: Int,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    badgeContent: Color = contentColor,
    selected: Boolean = false,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        shape = MaterialTheme.shapes.extraLarge,
        color = containerColor,
        border = if (selected) BorderStroke(1.5.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)) else null,
        modifier = modifier.pressScale(interactionSource, pressedScale = 0.97f),
    ) {
        Column(
            modifier = Modifier.padding(18.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ExpressiveIconBadge(
                    icon = icon,
                    shape = badgeShape,
                    containerColor = badgeContainer,
                    contentColor = badgeContent,
                    size = 44.dp,
                    iconSize = 22.dp,
                )
                Spacer(Modifier.weight(1f))
                Icon(
                    imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                    contentDescription = null,
                    tint = contentColor.copy(alpha = 0.65f),
                )
            }
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = if (count > 0) count.toString() else "—",
                    style = MaterialTheme.typography.headlineSmall,
                    color = contentColor,
                )
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    color = contentColor.copy(alpha = 0.85f),
                )
            }
        }
    }
}

@Composable
private fun MyHomeRow(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    subtitle: String,
    onClick: () -> Unit,
    selected: Boolean = false,
) {
    val titleColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    val subtitleColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Surface(
        onClick = onClick,
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.65f) else Color.Transparent,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ExpressiveIconBadge(
                icon = icon,
                shape = badgeShape,
                containerColor = badgeContainer,
                contentColor = badgeContent,
                size = 44.dp,
                iconSize = 21.dp,
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleMedium,
                    color = titleColor,
                )
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = subtitleColor,
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = subtitleColor,
            )
        }
    }
}
