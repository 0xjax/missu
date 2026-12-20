@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.saved

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.data.store.VideoFavoriteEntry
import app.missu.data.video.VideoSource
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.CoverShimmerPlaceholder
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadMoreFooter
import app.missu.ui.components.LoadMoreOnScroll
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalVideoListColumns
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.VideoGridCard
import app.missu.ui.components.adaptiveVideoColumns
import app.missu.ui.components.coverRim
import app.missu.ui.components.heroKeyFor
import app.missu.ui.components.pressScale
import app.missu.ui.components.videoHero
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

@Composable
fun SavedContent(
    state: SavedUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (id: String, thumbnail: String?) -> Unit,
    modifier: Modifier = Modifier,
    localFavorites: List<VideoFavoriteEntry> = emptyList(),
    onOpenLocalFavorite: (VideoFavoriteEntry) -> Unit = {},
) {
    if (localFavorites.isNotEmpty()) {
        val remoteContent = state as? SavedUiState.Content
        val hasRemote = remoteContent != null && remoteContent.videos.isNotEmpty()
        val availableSources = remember(localFavorites, hasRemote) {
            buildList {
                localFavorites.forEach { entry ->
                    if (entry.source !in this) add(entry.source)
                }
                if (hasRemote && VideoSource.MISSAV !in this) {
                    add(VideoSource.MISSAV)
                }
            }
        }
        var selectedSourceId by rememberSaveable { mutableStateOf("") }
        val activeSourceId = selectedSourceId.takeIf { id ->
            id.isNotEmpty() && availableSources.any { it.id == id }
        }.orEmpty()
        val showLocal = activeSourceId != VideoSource.MISSAV.id
        val showRemote = hasRemote && (activeSourceId.isEmpty() || activeSourceId == VideoSource.MISSAV.id)
        val filteredLocal = remember(localFavorites, activeSourceId, showLocal) {
            if (!showLocal) {
                emptyList()
            } else if (activeSourceId.isEmpty()) {
                localFavorites
            } else {
                localFavorites.filter { it.source.id == activeSourceId }
            }
        }
        val gridState = rememberLazyGridState()
        if (showRemote && remoteContent != null) {
            LoadMoreOnScroll(
                state = gridState,
                enabled = remoteContent.more == LoadMoreState.Idle,
                onLoadMore = onLoadMore,
            )
        }
        Column(modifier.fillMaxSize()) {
            if (availableSources.size > 1) {
                val allLabel = stringResource(R.string.list_filter_all)
                val barItems = remember(availableSources, allLabel) {
                    listOf(CategoryBarItem("", allLabel)) +
                        availableSources.map { CategoryBarItem(it.id, it.displayName) }
                }
                CategoryFilterBar(
                    items = barItems,
                    selectedId = activeSourceId,
                    onSelect = { selectedSourceId = it },
                    contentPadding = PaddingValues(horizontal = 16.dp),
                    modifier = Modifier.padding(top = 6.dp, bottom = 4.dp),
                )
            }
            BoxWithConstraints(Modifier.weight(1f).fillMaxWidth()) {
                val adaptive = LocalAdaptiveLayout.current
                val columns = adaptiveVideoColumns(maxWidth, LocalVideoListColumns.current)
                val showSections = activeSourceId.isEmpty() && filteredLocal.isNotEmpty() && showRemote
                LazyVerticalGrid(
                    state = gridState,
                    modifier = Modifier.fillMaxSize(),
                    columns = GridCells.Fixed(columns),
                    contentPadding = PaddingValues(
                        start = adaptive.horizontalPadding,
                        end = adaptive.horizontalPadding,
                        top = 12.dp,
                        bottom = 32.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    if (showSections) {
                        item(key = "section-local", span = { GridItemSpan(maxLineSpan) }) {
                            Text(
                                text = stringResource(R.string.saved_local_section),
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    items(
                        items = filteredLocal,
                        key = { "local:${it.source.id}:${it.videoId}" },
                    ) { entry ->
                        LocalVideoFavoriteCard(
                            entry = entry,
                            singleColumn = columns == 1,
                            onClick = { onOpenLocalFavorite(entry) },
                        )
                    }
                    if (showRemote && remoteContent != null) {
                        if (showSections) {
                            item(key = "section-missav", span = { GridItemSpan(maxLineSpan) }) {
                                Text(
                                    text = stringResource(R.string.saved_missav_section),
                                    style = MaterialTheme.typography.titleSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(top = 8.dp),
                                )
                            }
                        }
                        items(
                            items = remoteContent.videos,
                            key = { "missav:${it.id}${it.pageUrl}" },
                        ) { video ->
                            VideoGridCard(
                                video = video,
                                singleColumn = columns == 1,
                                onClick = { onOpen(video.id, video.thumbnailUrl) },
                            )
                        }
                        item(key = "more", span = { GridItemSpan(maxLineSpan) }) {
                            LoadMoreFooter(
                                nextPage = remoteContent.nextPage,
                                state = remoteContent.more,
                                onRetry = onLoadMore,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
            }
        }
        return
    }

    PageStateTransition(state = state, modifier = modifier.fillMaxSize()) { current ->
        when (current) {
            SavedUiState.Loading -> LoadingHint()

            SavedUiState.Empty -> EmptyHint(
                icon = Icons.Outlined.FavoriteBorder,
                title = stringResource(R.string.saved_empty_title),
                subtitle = stringResource(R.string.saved_empty_subtitle),
            )

            is SavedUiState.Error -> ErrorHint(current.message.text(), onRetry)

            is SavedUiState.Content -> {
                val gridState = rememberLazyGridState()
                LoadMoreOnScroll(
                    state = gridState,
                    enabled = current.more == LoadMoreState.Idle,
                    onLoadMore = onLoadMore,
                )
                BoxWithConstraints(Modifier.fillMaxSize()) {
                    val adaptive = LocalAdaptiveLayout.current
                    val columns = adaptiveVideoColumns(maxWidth, LocalVideoListColumns.current)
                    LazyVerticalGrid(
                        state = gridState,
                        modifier = Modifier.fillMaxSize(),
                        columns = GridCells.Fixed(columns),
                        contentPadding = PaddingValues(
                            start = adaptive.horizontalPadding,
                            end = adaptive.horizontalPadding,
                            top = 12.dp,
                            bottom = 32.dp,
                        ),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        items(items = current.videos, key = { it.id + it.pageUrl }) { video ->
                            VideoGridCard(
                                video = video,
                                singleColumn = columns == 1,
                                onClick = { onOpen(video.id, video.thumbnailUrl) },
                            )
                        }

                        item(key = "more", span = { GridItemSpan(maxLineSpan) }) {
                            LoadMoreFooter(
                                nextPage = current.nextPage,
                                state = current.more,
                                onRetry = onLoadMore,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun LocalVideoFavoriteCard(
    entry: VideoFavoriteEntry,
    singleColumn: Boolean,
    onClick: () -> Unit,
) {
    val context = LocalContext.current
    val interactionSource = remember { MutableInteractionSource() }
    val shape = MaterialTheme.shapes.medium
    val request = remember(entry.coverUrl, entry.coverReferer, entry.source) {
        val url = entry.coverUrl ?: return@remember null
        val referer = entry.coverReferer ?: entry.source.baseUrl
        ImageRequest.Builder(context)
            .data(url)
            .httpHeaders(
                NetworkHeaders.Builder()
                    .set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                    .set("Referer", referer)
                    .build(),
            )
            .build()
    }
    var loaded by remember(entry.coverUrl) { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.965f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(16f / 9f)
                .videoHero(heroKeyFor("", "${entry.source.id}:${entry.videoId}"), shape)
                .clip(shape)
                .coverRim(shape)
                .background(MaterialTheme.colorScheme.surfaceContainer),
        ) {
            if (!loaded) {
                CoverShimmerPlaceholder(modifier = Modifier.fillMaxSize(), icon = Icons.Outlined.Movie)
            }
            if (request != null) {
                AsyncImage(
                    model = request,
                    contentDescription = entry.title,
                    contentScale = ContentScale.Crop,
                    onState = { state -> loaded = state is AsyncImagePainter.State.Success },
                    modifier = Modifier.fillMaxSize(),
                )
            }
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .height(34.dp)
                    .background(
                        Brush.verticalGradient(
                            listOf(Color.Transparent, Color.Black.copy(alpha = 0.45f)),
                        ),
                    ),
            )
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = Color.Black.copy(alpha = 0.72f),
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .padding(6.dp),
            ) {
                Text(
                    text = entry.source.displayName,
                    style = MaterialTheme.typography.labelSmall,
                    color = Color.White,
                    maxLines = 1,
                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
            entry.duration?.takeIf { it.isNotBlank() }?.let { duration ->
                Surface(
                    shape = RoundedCornerShape(6.dp),
                    color = Color.Black.copy(alpha = 0.72f),
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(6.dp),
                ) {
                    Text(
                        text = duration,
                        style = MaterialTheme.typography.labelSmall,
                        color = Color.White,
                        maxLines = 1,
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                    )
                }
            }
        }
        Text(
            text = entry.title,
            style = if (singleColumn) {
                MaterialTheme.typography.bodyLarge
            } else {
                MaterialTheme.typography.bodySmall
            },
            color = MaterialTheme.colorScheme.onBackground,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 6.dp),
        )
    }
}
