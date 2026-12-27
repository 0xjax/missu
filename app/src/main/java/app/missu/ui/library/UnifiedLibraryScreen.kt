@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.library

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.staggeredgrid.LazyVerticalStaggeredGrid
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridCells
import androidx.compose.foundation.lazy.staggeredgrid.items as staggeredItems
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.VideoLibrary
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
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.CoverShimmerPlaceholder
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.ExpressiveTabBar
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.adaptivePosterColumns
import app.missu.ui.components.adaptiveVideoColumns
import app.missu.ui.components.coverRim
import app.missu.ui.components.pressScale
import app.missu.ui.saved.SavedUiState
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

enum class LibraryMedia(val labelRes: Int) {
    ALL(R.string.comic_category_all),
    NOVELS(R.string.nav_novels),
    COMICS(R.string.nav_comics),
    LITERATURE(R.string.nav_literature),
    VIDEOS(R.string.nav_videos),
}

data class LibraryItem(
    val key: String,
    val media: LibraryMedia,
    val title: String,
    val subtitle: String,
    val imageUrl: String? = null,
    val referer: String? = null,
    val route: String,
    val updatedAt: Long,
    val sourceId: String? = null,
    val sourceLabel: String? = null,
)

@Composable
fun UnifiedLibraryScreen(
    initialTab: Int,
    favorites: List<LibraryItem>,
    history: List<LibraryItem>,
    videoState: SavedUiState,
    onRequestVideo: () -> Unit,
    onRetryVideo: () -> Unit,
    onOpen: (String) -> Unit,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    var selectedTab by rememberSaveable { mutableIntStateOf(initialTab.coerceIn(0, 1)) }
    LaunchedEffect(initialTab) { selectedTab = initialTab.coerceIn(0, 1) }
    var media by rememberSaveable { mutableStateOf(LibraryMedia.ALL) }
    var selectedSourceId by rememberSaveable(selectedTab, media) { mutableStateOf("") }
    LaunchedEffect(selectedTab, media) {
        if (selectedTab == 0 && media in setOf(LibraryMedia.ALL, LibraryMedia.VIDEOS)) onRequestVideo()
    }
    val currentSourceItems = if (selectedTab == 0) favorites else history
    val availableSources = remember(currentSourceItems, media) {
        if (media == LibraryMedia.ALL) {
            emptyList()
        } else {
            buildList {
                val seen = hashSetOf<String>()
                currentSourceItems.forEach { item ->
                    val id = item.sourceId
                    val label = item.sourceLabel
                    if (item.media == media && !id.isNullOrBlank() && !label.isNullOrBlank() && seen.add(id)) {
                        add(id to label)
                    }
                }
            }
        }
    }
    val activeSourceId = selectedSourceId.takeIf { id ->
        id.isNotEmpty() && availableSources.any { it.first == id }
    }.orEmpty()
    Column(modifier.fillMaxSize()) {
        PageTopBar(title = stringResource(R.string.library_title), onBack = onBack)
        ExpressiveTabBar(
            tabs = listOf(
                stringResource(R.string.comic_favorites_tab),
                stringResource(R.string.comic_reading_history_tab),
            ),
            selectedIndex = selectedTab,
            onSelect = { selectedTab = it },
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
        )
        LazyRow(
            modifier = Modifier.fillMaxWidth(),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            items(LibraryMedia.entries, key = { it.name }) { option ->
                val selected = option == media
                val bg by animateColorAsState(
                    targetValue = if (selected) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainer
                    },
                    animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
                    label = "media-pill-bg",
                )
                val fg by animateColorAsState(
                    targetValue = if (selected) {
                        MaterialTheme.colorScheme.onSecondaryContainer
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
                    label = "media-pill-fg",
                )
                Surface(
                    shape = CircleShape,
                    color = bg,
                    modifier = Modifier
                        .clip(CircleShape)
                        .selectable(selected = selected, role = Role.Tab, onClick = { media = option }),
                ) {
                    Text(
                        text = stringResource(option.labelRes),
                        style = MaterialTheme.typography.labelLarge,
                        color = fg,
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
                    )
                }
            }
        }
        if (availableSources.size > 1) {
            val allLabel = stringResource(R.string.list_filter_all)
            val barItems = remember(availableSources, allLabel) {
                listOf(CategoryBarItem("", allLabel)) +
                    availableSources.map { (id, label) -> CategoryBarItem(id, label) }
            }
            CategoryFilterBar(
                items = barItems,
                selectedId = activeSourceId,
                onSelect = { selectedSourceId = it },
                contentPadding = PaddingValues(horizontal = 16.dp),
                modifier = Modifier.padding(bottom = 8.dp),
            )
        }
        AnimatedContent(
            targetState = Triple(selectedTab, media, activeSourceId),
            modifier = Modifier.weight(1f).fillMaxWidth(),
            transitionSpec = {
                (fadeIn(tween(210, delayMillis = 70)) + scaleIn(tween(210, delayMillis = 70), initialScale = 0.98f))
                    .togetherWith(fadeOut(tween(70)))
            },
            label = "unified-library-content",
        ) { (tab, filter, sourceFilter) ->
            val sourceItems = if (tab == 0) favorites else history
            val items = sourceItems.filter {
                (filter == LibraryMedia.ALL || it.media == filter) &&
                    (sourceFilter.isEmpty() || it.sourceId == sourceFilter)
            }.sortedByDescending { it.updatedAt }
            when {
                items.isEmpty() && tab == 0 && filter in setOf(LibraryMedia.ALL, LibraryMedia.VIDEOS) &&
                    videoState is SavedUiState.Loading -> LoadingHint()
                items.isEmpty() && tab == 0 && videoState is SavedUiState.Error ->
                    ErrorHint(videoState.message.text(), onRetryVideo)
                items.isEmpty() -> EmptyHint(
                    icon = Icons.Outlined.Book,
                    title = stringResource(R.string.library_empty),
                )
                else -> BoxWithConstraints(Modifier.fillMaxSize()) {
                    val adaptive = LocalAdaptiveLayout.current
                    val videoGridMode = filter == LibraryMedia.VIDEOS || items.all { it.media == LibraryMedia.VIDEOS }
                    val hasMixedVideos = !videoGridMode && items.any { it.media == LibraryMedia.VIDEOS }
                    val contentPadding = PaddingValues(
                        start = adaptive.horizontalPadding,
                        end = adaptive.horizontalPadding,
                        top = 4.dp,
                        bottom = 32.dp,
                    )
                    if (hasMixedVideos) {
                        // 全部页签混排影片（16:9）与阅读类（2:3）时采用瀑布网格，避免影片被裁成竖屏或行间留白
                        val columns = adaptivePosterColumns(maxWidth, 3)
                        LazyVerticalStaggeredGrid(
                            columns = StaggeredGridCells.Fixed(columns),
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = contentPadding,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalItemSpacing = 16.dp,
                        ) {
                            staggeredItems(items, key = { it.key }) { item ->
                                LibraryCard(
                                    item = item,
                                    showMediaBadge = filter == LibraryMedia.ALL,
                                    onClick = { onOpen(item.route) },
                                )
                            }
                        }
                    } else {
                        val columns = if (videoGridMode) {
                            adaptiveVideoColumns(maxWidth, 2)
                        } else {
                            adaptivePosterColumns(maxWidth, 3)
                        }
                        LazyVerticalGrid(
                            columns = GridCells.Fixed(columns),
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = contentPadding,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalArrangement = Arrangement.spacedBy(16.dp),
                        ) {
                            items(items, key = { it.key }) { item ->
                                LibraryCard(
                                    item = item,
                                    showMediaBadge = filter == LibraryMedia.ALL,
                                    onClick = { onOpen(item.route) },
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun LibraryCard(
    item: LibraryItem,
    showMediaBadge: Boolean,
    onClick: () -> Unit,
) {
    val context = LocalContext.current
    val request = remember(item) {
        ImageRequest.Builder(context).data(item.imageUrl).httpHeaders(
            NetworkHeaders.Builder().set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                .apply { item.referer?.let { set("Referer", it) } }.build(),
        ).build()
    }
    var loaded by remember(item.imageUrl) { mutableStateOf(false) }
    val interactionSource = remember { MutableInteractionSource() }
    val shape = MaterialTheme.shapes.medium
    val coverAspect = if (item.media == LibraryMedia.VIDEOS) 16f / 9f else 2f / 3f
    Column(
        Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.965f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(coverAspect)
                .clip(shape)
                .coverRim(shape)
                .background(MaterialTheme.colorScheme.surfaceContainer),
            contentAlignment = Alignment.Center,
        ) {
            if (item.imageUrl == null) {
                // 诗文等无封面文本作品使用排版书封，避免单调大图标占位。
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.55f)),
                ) {
                    Row(Modifier.fillMaxSize()) {
                        Box(
                            Modifier
                                .width(6.dp)
                                .fillMaxHeight()
                                .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.28f)),
                        )
                        Column(
                            modifier = Modifier.fillMaxSize().padding(10.dp),
                            verticalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Icon(
                                imageVector = when (item.media) {
                                    LibraryMedia.LITERATURE -> Icons.Outlined.AutoStories
                                    LibraryMedia.COMICS -> Icons.Outlined.MenuBook
                                    LibraryMedia.VIDEOS -> Icons.Outlined.VideoLibrary
                                    else -> Icons.Outlined.Book
                                },
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.7f),
                                modifier = Modifier.size(18.dp),
                            )
                            Text(
                                text = item.title,
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                                maxLines = 3,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            } else {
                if (!loaded) {
                    CoverShimmerPlaceholder(
                        modifier = Modifier.fillMaxSize(),
                        icon = when (item.media) {
                            LibraryMedia.COMICS -> Icons.Outlined.MenuBook
                            LibraryMedia.VIDEOS -> Icons.Outlined.VideoLibrary
                            else -> Icons.Outlined.Book
                        },
                    )
                }
                AsyncImage(
                    model = request,
                    contentDescription = item.title,
                    contentScale = ContentScale.Crop,
                    onState = { state -> loaded = state is AsyncImagePainter.State.Success },
                    modifier = Modifier.fillMaxSize(),
                )
            }
            if (showMediaBadge) {
                Text(
                    text = stringResource(item.media.labelRes),
                    style = MaterialTheme.typography.labelSmall,
                    color = Color.White,
                    modifier = Modifier
                        .align(Alignment.TopStart)
                        .padding(6.dp)
                        .background(Color.Black.copy(alpha = 0.58f), MaterialTheme.shapes.extraSmall)
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
        }
        Text(
            text = item.title,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        if (item.subtitle.isNotBlank()) {
            Text(
                text = item.subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
    }
}
