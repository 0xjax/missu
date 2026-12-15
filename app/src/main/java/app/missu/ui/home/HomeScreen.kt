@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.home

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.SelfImprovement
import androidx.compose.material.icons.outlined.Shuffle
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.article.Article
import app.missu.data.store.UsageCategory
import app.missu.data.store.UsageDay
import app.missu.data.store.usageAverage
import app.missu.data.store.usageTotal
import app.missu.ui.components.EditorialSectionHeader
import app.missu.ui.components.ExpressiveIconBadge
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.TonalMetaPill
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.pressScale
import app.missu.ui.search.PageToolbarHeight
import app.missu.ui.usage.formatUsageDuration
import app.missu.ui.usage.usageCategoryColor
import java.time.LocalDate

@Composable
fun HomeScreen(
    intro: HomeIntroContent,
    usageDays: List<UsageDay>,
    article: Article?,
    onOpenGuide: (String) -> Unit,
    onOpenArticle: (String) -> Unit,
    onShuffleArticle: () -> Unit,
    onOpenUsage: () -> Unit,
    onOpenSupport: () -> Unit,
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
    Box(modifier.fillMaxSize()) {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val twoColumnCards = !adaptive.useTwoPane && maxWidth >= 600.dp
            val horizontalPad = if (maxWidth >= 600.dp) {
                adaptiveHorizontalPadding(maxWidth, 800.dp, adaptive.horizontalPadding)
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
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                item(key = "intro") { HomeIntro(intro) }
                if (twoColumnCards) {
                    item(key = "support-usage-row") {
                        val today = LocalDate.now()
                        Row(
                            modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                        ) {
                            HomeEntryCard(
                                icon = Icons.Outlined.SelfImprovement,
                                badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                                title = stringResource(R.string.support_title),
                                body = stringResource(R.string.support_home_body),
                                onClick = onOpenSupport,
                                selected = selectedItemKey == "support",
                                modifier = Modifier.weight(1f).fillMaxHeight(),
                            )
                            HomeUsageCard(
                                usageDays = usageDays,
                                today = today,
                                onClick = onOpenUsage,
                                selected = selectedItemKey == "usage",
                                modifier = Modifier.weight(1f).fillMaxHeight(),
                            )
                        }
                    }
                } else {
                    item(key = "support") {
                        HomeEntryCard(
                            icon = Icons.Outlined.SelfImprovement,
                            badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                            badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                            badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                            title = stringResource(R.string.support_title),
                            body = stringResource(R.string.support_home_body),
                            onClick = onOpenSupport,
                            selected = selectedItemKey == "support",
                        )
                    }
                    item(key = "usage") {
                        val today = LocalDate.now()
                        HomeUsageCard(
                            usageDays = usageDays,
                            today = today,
                            onClick = onOpenUsage,
                            selected = selectedItemKey == "usage",
                        )
                    }
                }
                item(key = "guides-title") {
                    EditorialSectionHeader(
                        title = stringResource(R.string.home_guides_title),
                        modifier = Modifier.padding(start = 4.dp, top = 8.dp, bottom = 2.dp),
                    )
                }
                item(key = "guides") {
                    val shapes = listOf(
                        MaterialShapes.Cookie9Sided.toShape(),
                        MaterialShapes.Clover4Leaf.toShape(),
                        MaterialShapes.Sunny.toShape(),
                    )
                    val containers = listOf(
                        MaterialTheme.colorScheme.primaryContainer to MaterialTheme.colorScheme.onPrimaryContainer,
                        MaterialTheme.colorScheme.secondaryContainer to MaterialTheme.colorScheme.onSecondaryContainer,
                        MaterialTheme.colorScheme.tertiaryContainer to MaterialTheme.colorScheme.onTertiaryContainer,
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        guideCatalog.forEachIndexed { index, guide ->
                            val (container, content) = containers[index % containers.size]
                            GuideCard(
                                guide = guide,
                                badgeShape = shapes[index % shapes.size],
                                badgeContainer = container,
                                badgeContent = content,
                                onClick = { onOpenGuide(guide.id) },
                                selected = selectedItemKey == "guide:${guide.id}",
                                modifier = Modifier.weight(1f).fillMaxHeight(),
                            )
                        }
                    }
                }
                article?.let { current ->
                    item(key = "article") {
                        ArticleCard(
                            article = current,
                            onClick = { onOpenArticle(current.id) },
                            onShuffle = onShuffleArticle,
                            selected = selectedItemKey == "article",
                        )
                    }
                }
            }
        }
        FloatingPageHeader(
            statusTop = statusTop,
            title = stringResource(R.string.nav_home),
        )
    }
}

@Composable
private fun HomeIntro(intro: HomeIntroContent) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.extraLarge,
        color = MaterialTheme.colorScheme.secondaryContainer,
    ) {
        Box(Modifier.fillMaxWidth()) {
            // 柔和几何水印：在右上角增加克制的层次感，不干扰阅读。
            Box(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .offset(x = 28.dp, y = (-24).dp)
                    .size(136.dp)
                    .clip(MaterialShapes.SoftBurst.toShape())
                    .background(MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.06f)),
            )
            Column(
                modifier = Modifier.padding(horizontal = 22.dp, vertical = 22.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Surface(
                    shape = CircleShape,
                    color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.09f),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.AutoStories,
                            contentDescription = null,
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                        Text(
                            text = stringResource(R.string.home_intro_kicker),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                    }
                }
                Text(
                    text = stringResource(intro.titleRes),
                    style = MaterialTheme.typography.headlineMedium,
                    color = MaterialTheme.colorScheme.onSecondaryContainer,
                )
                Text(
                    text = stringResource(intro.bodyRes),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.86f),
                )
            }
        }
    }
}

@Composable
private fun HomeUsageCard(
    usageDays: List<UsageDay>,
    today: LocalDate,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    selected: Boolean = false,
) {
    val todayTotal = usageTotal(usageDays, today, 1)
    val breakdown = UsageCategory.entries
        .map { it to usageTotal(usageDays, today, 1, it) }
        .filter { it.second > 0L }
    val interactionSource = remember { MutableInteractionSource() }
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
        interactionSource = interactionSource,
        modifier = modifier.fillMaxWidth().pressScale(interactionSource),
        shape = MaterialTheme.shapes.largeIncreased,
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surfaceContainer,
        border = if (selected) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
    ) {
        Column(
            modifier = Modifier.padding(18.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ExpressiveIconBadge(
                    icon = Icons.Outlined.Schedule,
                    shape = MaterialShapes.Cookie9Sided.toShape(),
                    containerColor = MaterialTheme.colorScheme.primaryContainer,
                    contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                )
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        text = stringResource(
                            R.string.usage_home_title,
                            formatUsageDuration(todayTotal),
                        ),
                        style = MaterialTheme.typography.titleMedium,
                        color = titleColor,
                    )
                    Text(
                        text = stringResource(
                            R.string.usage_home_body,
                            formatUsageDuration(usageAverage(usageDays, today, 7)),
                        ),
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
            // 今日内容构成微条：一眼看见结构，不做评价或目标对比。
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(6.dp)
                    .clip(CircleShape)
                    .background(MaterialTheme.colorScheme.surfaceContainerHighest),
                horizontalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                if (todayTotal > 0L && breakdown.isNotEmpty()) {
                    breakdown.forEach { (category, duration) ->
                        val weight = (duration.toFloat() / todayTotal.toFloat()).coerceAtLeast(0.03f)
                        Box(
                            modifier = Modifier
                                .weight(weight)
                                .fillMaxHeight()
                                .clip(CircleShape)
                                .background(usageCategoryColor(category)),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun GuideCard(
    guide: Guide,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    selected: Boolean = false,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        modifier = modifier.pressScale(interactionSource, pressedScale = 0.96f),
        shape = MaterialTheme.shapes.largeIncreased,
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surfaceContainer,
        border = if (selected) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            ExpressiveIconBadge(
                icon = guide.icon,
                shape = badgeShape,
                containerColor = badgeContainer,
                contentColor = badgeContent,
                size = 44.dp,
                iconSize = 21.dp,
            )
            Text(
                text = stringResource(guide.categoryRes),
                style = MaterialTheme.typography.titleSmall,
                color = if (selected) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun ArticleCard(
    article: Article,
    onClick: () -> Unit,
    onShuffle: () -> Unit,
    selected: Boolean = false,
) {
    var shuffleSpins by remember { mutableIntStateOf(0) }
    val shuffleRotation by animateFloatAsState(
        targetValue = shuffleSpins * 180f,
        animationSpec = MaterialTheme.motionScheme.defaultSpatialSpec(),
        label = "article-shuffle-spin",
    )
    val interactionSource = remember { MutableInteractionSource() }
    val titleColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    val bodyColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.82f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        modifier = Modifier.fillMaxWidth().pressScale(interactionSource),
        shape = MaterialTheme.shapes.extraLarge,
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surfaceContainerLow,
        border = if (selected) {
            BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f))
        } else {
            BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f))
        },
    ) {
        Column(
            modifier = Modifier.padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ExpressiveIconBadge(
                    icon = Icons.Outlined.MenuBook,
                    shape = MaterialShapes.Arch.toShape(),
                    containerColor = if (selected) {
                        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.12f)
                    } else {
                        MaterialTheme.colorScheme.secondaryContainer
                    },
                    contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
                    size = 44.dp,
                    iconSize = 21.dp,
                )
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        text = stringResource(R.string.home_articles_title),
                        style = MaterialTheme.typography.titleMedium,
                        color = titleColor,
                    )
                    TonalMetaPill(
                        text = article.category,
                        containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                TooltipIconButton(
                    icon = Icons.Outlined.Shuffle,
                    contentDescription = stringResource(R.string.article_shuffle),
                    onClick = {
                        shuffleSpins += 1
                        onShuffle()
                    },
                    tonal = true,
                    modifier = Modifier
                        .size(40.dp)
                        .graphicsLayer { rotationZ = shuffleRotation },
                )
            }
            AnimatedContent(
                targetState = article,
                contentKey = { it.id },
                transitionSpec = {
                    (fadeIn(tween(220, delayMillis = 60)) + slideInVertically(tween(220, delayMillis = 60)) { it / 8 })
                        .togetherWith(fadeOut(tween(100)))
                },
                label = "home-article-swap",
            ) { current ->
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = current.title,
                        style = MaterialTheme.typography.titleLarge,
                        color = titleColor,
                    )
                    Text(
                        text = current.summary,
                        style = MaterialTheme.typography.bodyMedium,
                        color = bodyColor,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

@Composable
private fun HomeEntryCard(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    body: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    selected: Boolean = false,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val titleColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    val bodyColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        modifier = modifier.fillMaxWidth().pressScale(interactionSource),
        shape = MaterialTheme.shapes.largeIncreased,
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surfaceContainer,
        border = if (selected) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
    ) {
        Row(
            modifier = Modifier.padding(18.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ExpressiveIconBadge(
                icon = icon,
                shape = badgeShape,
                containerColor = badgeContainer,
                contentColor = badgeContent,
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleMedium,
                    color = titleColor,
                )
                Text(
                    text = body,
                    style = MaterialTheme.typography.bodySmall,
                    color = bodyColor,
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = bodyColor,
            )
        }
    }
}
