@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.explore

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
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.LiveTv
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.VideoLibrary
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.comic.ComicSource
import app.missu.data.novel.NovelSource
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoSource
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.EditorialSectionHeader
import app.missu.ui.components.ExpressiveIconBadge
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.TonalMetaPill
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.pressScale
import app.missu.ui.search.PageToolbarHeight

/**
 * 探索一级整合入口页：聚合「阅读（小说 / 漫画 / 诗文）」与「影片（影视 / 番剧 / 纪录与公开课 / 成人影片）」。
 *
 * 保持纯静态、零预拉请求与零封面刺激；阅读区使用 2+1 Bento 卡片，公开影片使用分组列表，
 * 成人影片独立置于底部留白分隔区，避免在日常静读场景中混排或误触。
 */
@Composable
fun ExploreScreen(
    onOpenNovels: () -> Unit,
    onOpenComics: () -> Unit,
    onOpenLiterature: () -> Unit,
    onSelectVideoCategory: (VideoCategory) -> Unit,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
) {
    val listState = rememberLazyListState()
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    LaunchedEffect(scrollToTopSignal) {
        if (scrollToTopSignal > 0) listState.animateScrollToItem(0)
    }

    val adaptive = LocalAdaptiveLayout.current
    val novelSourceCount = remember { NovelSource.entries.size }
    val comicSourceCount = remember { ComicSource.entries.size }
    val moviesSourceCount = remember { VideoSource.entries.count { it.category == VideoCategory.MOVIES_TV } }
    val animeSourceCount = remember { VideoSource.entries.count { it.category == VideoCategory.ANIME } }
    val docSourceCount = remember { VideoSource.entries.count { it.category == VideoCategory.DOCUMENTARY_OPEN } }

    Box(modifier.fillMaxSize()) {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val sideBySide = maxWidth >= 720.dp
            val horizontalPad = when {
                sideBySide -> adaptiveHorizontalPadding(
                    maxWidth,
                    AdaptiveWidths.FeedMaxWidth,
                    adaptive.horizontalPadding,
                )
                maxWidth >= 600.dp -> adaptiveHorizontalPadding(
                    maxWidth,
                    780.dp,
                    adaptive.horizontalPadding,
                )
                else -> 16.dp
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
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item(key = "subtitle") {
                    Text(
                        text = stringResource(R.string.explore_subtitle),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
                    )
                }

                if (sideBySide) {
                    item(key = "reading-video-columns") {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(20.dp),
                            verticalAlignment = Alignment.Top,
                        ) {
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                EditorialSectionHeader(
                                    title = stringResource(R.string.nav_reading),
                                    modifier = Modifier.padding(start = 4.dp, top = 4.dp),
                                )
                                Row(
                                    modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                                ) {
                                    ExploreBentoCard(
                                        icon = Icons.Outlined.Book,
                                        badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                                        badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                                        badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                                        title = stringResource(R.string.nav_novels),
                                        subtitle = stringResource(R.string.reading_novels_subtitle),
                                        meta = stringResource(R.string.explore_sources_count, novelSourceCount),
                                        onClick = onOpenNovels,
                                        modifier = Modifier.weight(1f).fillMaxHeight(),
                                    )
                                    ExploreBentoCard(
                                        icon = Icons.Outlined.MenuBook,
                                        badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                                        badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                                        badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                                        title = stringResource(R.string.nav_comics),
                                        subtitle = stringResource(R.string.reading_comics_subtitle),
                                        meta = stringResource(R.string.explore_sources_count, comicSourceCount),
                                        onClick = onOpenComics,
                                        modifier = Modifier.weight(1f).fillMaxHeight(),
                                    )
                                }
                                ExploreWideCard(
                                    icon = Icons.Outlined.AutoStories,
                                    badgeShape = MaterialShapes.Arch.toShape(),
                                    badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                                    badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                                    title = stringResource(R.string.nav_literature),
                                    subtitle = stringResource(R.string.reading_literature_subtitle),
                                    meta = stringResource(R.string.explore_offline_badge),
                                    onClick = onOpenLiterature,
                                )
                            }
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                EditorialSectionHeader(
                                    title = stringResource(R.string.nav_videos),
                                    accentColor = MaterialTheme.colorScheme.secondary,
                                    modifier = Modifier.padding(start = 4.dp, top = 4.dp),
                                )
                                GroupSurface {
                                    ExploreListRow(
                                        icon = Icons.Outlined.Movie,
                                        badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                                        badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                                        badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                                        title = stringResource(R.string.video_category_movies_tv),
                                        subtitle = stringResource(R.string.video_category_movies_tv_subtitle),
                                        meta = stringResource(R.string.explore_sources_count, moviesSourceCount),
                                        onClick = { onSelectVideoCategory(VideoCategory.MOVIES_TV) },
                                    )
                                    GroupDivider(start = 74.dp)
                                    ExploreListRow(
                                        icon = Icons.Outlined.LiveTv,
                                        badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                                        badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                                        badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                                        title = stringResource(R.string.video_category_anime),
                                        subtitle = stringResource(R.string.video_category_anime_subtitle),
                                        meta = stringResource(R.string.explore_sources_count, animeSourceCount),
                                        onClick = { onSelectVideoCategory(VideoCategory.ANIME) },
                                    )
                                    GroupDivider(start = 74.dp)
                                    ExploreListRow(
                                        icon = Icons.Outlined.School,
                                        badgeShape = MaterialShapes.Arch.toShape(),
                                        badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                                        badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                                        title = stringResource(R.string.video_category_documentary),
                                        subtitle = stringResource(R.string.video_category_documentary_subtitle),
                                        meta = stringResource(R.string.explore_sources_count, docSourceCount),
                                        onClick = { onSelectVideoCategory(VideoCategory.DOCUMENTARY_OPEN) },
                                    )
                                }
                            }
                        }
                    }
                } else {
                    item(key = "reading-header") {
                        EditorialSectionHeader(
                            title = stringResource(R.string.nav_reading),
                            modifier = Modifier.padding(start = 4.dp, top = 4.dp),
                        )
                    }

                    item(key = "reading-bento") {
                        Row(
                            modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            ExploreBentoCard(
                                icon = Icons.Outlined.Book,
                                badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                                title = stringResource(R.string.nav_novels),
                                subtitle = stringResource(R.string.reading_novels_subtitle),
                                meta = stringResource(R.string.explore_sources_count, novelSourceCount),
                                onClick = onOpenNovels,
                                modifier = Modifier.weight(1f).fillMaxHeight(),
                            )
                            ExploreBentoCard(
                                icon = Icons.Outlined.MenuBook,
                                badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                                title = stringResource(R.string.nav_comics),
                                subtitle = stringResource(R.string.reading_comics_subtitle),
                                meta = stringResource(R.string.explore_sources_count, comicSourceCount),
                                onClick = onOpenComics,
                                modifier = Modifier.weight(1f).fillMaxHeight(),
                            )
                        }
                    }

                    item(key = "reading-literature") {
                        ExploreWideCard(
                            icon = Icons.Outlined.AutoStories,
                            badgeShape = MaterialShapes.Arch.toShape(),
                            badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                            badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                            title = stringResource(R.string.nav_literature),
                            subtitle = stringResource(R.string.reading_literature_subtitle),
                            meta = stringResource(R.string.explore_offline_badge),
                            onClick = onOpenLiterature,
                        )
                    }

                    item(key = "video-header") {
                        EditorialSectionHeader(
                            title = stringResource(R.string.nav_videos),
                            accentColor = MaterialTheme.colorScheme.secondary,
                            modifier = Modifier.padding(start = 4.dp, top = 10.dp),
                        )
                    }

                    item(key = "video-public-group") {
                        GroupSurface {
                            ExploreListRow(
                                icon = Icons.Outlined.Movie,
                                badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                                title = stringResource(R.string.video_category_movies_tv),
                                subtitle = stringResource(R.string.video_category_movies_tv_subtitle),
                                meta = stringResource(R.string.explore_sources_count, moviesSourceCount),
                                onClick = { onSelectVideoCategory(VideoCategory.MOVIES_TV) },
                            )
                            GroupDivider(start = 74.dp)
                            ExploreListRow(
                                icon = Icons.Outlined.LiveTv,
                                badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                                title = stringResource(R.string.video_category_anime),
                                subtitle = stringResource(R.string.video_category_anime_subtitle),
                                meta = stringResource(R.string.explore_sources_count, animeSourceCount),
                                onClick = { onSelectVideoCategory(VideoCategory.ANIME) },
                            )
                            GroupDivider(start = 74.dp)
                            ExploreListRow(
                                icon = Icons.Outlined.School,
                                badgeShape = MaterialShapes.Arch.toShape(),
                                badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                                badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                                title = stringResource(R.string.video_category_documentary),
                                subtitle = stringResource(R.string.video_category_documentary_subtitle),
                                meta = stringResource(R.string.explore_sources_count, docSourceCount),
                                onClick = { onSelectVideoCategory(VideoCategory.DOCUMENTARY_OPEN) },
                            )
                        }
                    }
                }

                item(key = "video-adult-entry") {
                    Spacer(Modifier.height(if (sideBySide) 12.dp else 4.dp))
                    GroupSurface {
                        ExploreListRow(
                            icon = Icons.Outlined.VideoLibrary,
                            badgeShape = MaterialShapes.SoftBurst.toShape(),
                            badgeContainer = MaterialTheme.colorScheme.surfaceContainerHighest,
                            badgeContent = MaterialTheme.colorScheme.onSurfaceVariant,
                            title = stringResource(R.string.video_category_adult),
                            subtitle = stringResource(R.string.video_category_adult_subtitle),
                            onClick = { onSelectVideoCategory(VideoCategory.ADULT) },
                        )
                    }
                }
            }
        }

        FloatingPageHeader(
            statusTop = statusTop,
            title = stringResource(R.string.nav_explore),
        )
    }
}

@Composable
private fun ExploreBentoCard(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    subtitle: String,
    meta: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        shape = MaterialTheme.shapes.extraLarge,
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = modifier.pressScale(interactionSource, pressedScale = 0.97f),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                ExpressiveIconBadge(
                    icon = icon,
                    shape = badgeShape,
                    containerColor = badgeContainer,
                    contentColor = badgeContent,
                    size = 44.dp,
                    iconSize = 21.dp,
                )
                TonalMetaPill(
                    text = meta,
                    containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                    contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ExploreWideCard(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    subtitle: String,
    meta: String,
    onClick: () -> Unit,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        shape = MaterialTheme.shapes.extraLarge,
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth().pressScale(interactionSource, pressedScale = 0.985f),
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
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = title,
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    TonalMetaPill(
                        text = meta,
                        containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun ExploreListRow(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    subtitle: String,
    onClick: () -> Unit,
    meta: String? = null,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        color = Color.Transparent,
        modifier = Modifier.fillMaxWidth().pressScale(interactionSource, pressedScale = 0.985f),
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
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = title,
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (meta != null) {
                        Text(
                            text = meta,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }
                }
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
