package app.missu.ui.novels

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.data.novel.NovelImage
import app.missu.data.novel.NovelSummary
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.text
import app.missu.ui.components.CoverShimmerPlaceholder
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadMoreFooter
import app.missu.ui.components.LoadMoreOnScroll
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.ScrollableCategoryHost
import app.missu.ui.components.coverRim
import app.missu.ui.components.pressScale
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

val LocalNovelGridColumns = compositionLocalOf { 3 }

@Composable
fun NovelCover(
    image: NovelImage?,
    contentDescription: String?,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val request = remember(image) {
        ImageRequest.Builder(context)
            .data(image?.url)
            .httpHeaders(
                NetworkHeaders.Builder()
                    .set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                    .apply { image?.referer?.let { set("Referer", it) } }
                    .build(),
            )
            .build()
    }
    var showPlaceholder by remember(image) { mutableStateOf(true) }
    var failed by remember(image) { mutableStateOf(false) }
    Box(
        modifier = modifier.background(MaterialTheme.colorScheme.surfaceContainer),
        contentAlignment = Alignment.Center,
    ) {
        if (image != null && showPlaceholder && !failed) {
            CoverShimmerPlaceholder(modifier = Modifier.fillMaxSize(), icon = Icons.Outlined.Book)
        }
        if (image != null) {
            AsyncImage(
                model = request,
                contentDescription = contentDescription,
                contentScale = ContentScale.Crop,
                onState = { state ->
                    showPlaceholder = state !is AsyncImagePainter.State.Success
                    failed = state is AsyncImagePainter.State.Error
                },
                modifier = Modifier.fillMaxSize(),
            )
        }
        if (image == null || failed) {
            Icon(
                Icons.Outlined.Book,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                modifier = Modifier.size(34.dp),
            )
        }
    }
}

@Composable
fun NovelListBody(
    state: NovelListUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (NovelSummary) -> Unit,
    modifier: Modifier = Modifier,
    contentTopInset: Dp = 0.dp,
    scrollToTopSignal: Int = 0,
    topHeader: (@Composable () -> Unit)? = null,
) {
    val scrollOffsetPx = remember { mutableFloatStateOf(0f) }
    val baseTop = contentTopInset + 12.dp
    ScrollableCategoryHost(
        hasHeader = topHeader != null,
        topInset = baseTop,
        scrollOffsetPx = { scrollOffsetPx.floatValue },
        header = { topHeader?.invoke() },
        modifier = modifier,
    ) { extraTop ->
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                NovelListUiState.Loading -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    LoadingHint()
                }
                NovelListUiState.Empty -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    EmptyHint(
                        icon = Icons.Outlined.Book,
                        title = stringResource(R.string.novel_empty),
                    )
                }
                is NovelListUiState.Error -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    ErrorHint(current.message.text(), onRetry)
                }
                is NovelListUiState.Content -> {
                    val gridState = rememberLazyGridState()
                    LaunchedEffect(scrollToTopSignal) {
                        if (scrollToTopSignal > 0) gridState.animateScrollToItem(0)
                    }
                    LaunchedEffect(gridState) {
                        snapshotFlow {
                            if (gridState.firstVisibleItemIndex == 0) {
                                gridState.firstVisibleItemScrollOffset.toFloat()
                            } else {
                                Float.MAX_VALUE
                            }
                        }.collect { scrollOffsetPx.floatValue = it }
                    }
                    LoadMoreOnScroll(
                        state = gridState,
                        enabled = current.more == LoadMoreState.Idle,
                        onLoadMore = onLoadMore,
                    )
                    LazyVerticalGrid(
                        state = gridState,
                        modifier = Modifier.fillMaxSize(),
                        columns = GridCells.Fixed(LocalNovelGridColumns.current),
                        contentPadding = PaddingValues(
                            start = 16.dp,
                            end = 16.dp,
                            top = baseTop + extraTop,
                            bottom = LocalFloatingNavigationBarInset.current + 24.dp,
                        ),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        items(current.items, key = { it.id }) { novel ->
                            NovelGridCard(novel, onClick = { onOpen(novel) })
                        }
                        item(key = "more", span = { GridItemSpan(maxLineSpan) }) {
                            LoadMoreFooter(current.nextPage, current.more, onLoadMore)
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun NovelGridCard(novel: NovelSummary, onClick: () -> Unit) {
    val interactionSource = remember { MutableInteractionSource() }
    val shape = MaterialTheme.shapes.medium
    Column(
        Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.965f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        NovelCover(
            image = novel.cover,
            contentDescription = novel.title,
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(2f / 3f)
                .clip(shape)
                .coverRim(shape),
        )
        Text(
            text = novel.title,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        novel.subtitle?.takeIf { it.isNotBlank() }?.let { subtitle ->
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
    }
}
