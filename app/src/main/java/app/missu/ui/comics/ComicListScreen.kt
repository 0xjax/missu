package app.missu.ui.comics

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
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.comic.ComicImage
import app.missu.data.comic.ComicSummary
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
import coil3.request.ImageRequest

/** 全局漫画卡片列数，浏览与内容库共用。 */
val LocalComicGridColumns = compositionLocalOf { 3 }

@Composable
fun ComicCover(
    image: ComicImage?,
    contentDescription: String?,
    modifier: Modifier = Modifier,
    contentScale: ContentScale = ContentScale.Crop,
) {
    val context = LocalContext.current
    val request = remember(image) {
        ImageRequest.Builder(context).comicImage(image).build()
    }
    var loaded by remember(image) { mutableStateOf(false) }
    Box(modifier = modifier.background(MaterialTheme.colorScheme.surfaceContainer)) {
        if (!loaded) {
            CoverShimmerPlaceholder(modifier = Modifier.fillMaxSize(), icon = Icons.Outlined.MenuBook)
        }
        AsyncImage(
            model = request,
            contentDescription = contentDescription,
            contentScale = contentScale,
            onState = { state -> loaded = state is AsyncImagePainter.State.Success },
            modifier = Modifier.fillMaxSize(),
        )
    }
}

@Composable
fun ComicListBody(
    state: ComicListUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (ComicSummary) -> Unit,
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
                ComicListUiState.Loading -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    LoadingHint()
                }
                ComicListUiState.Empty -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    EmptyHint(
                        icon = Icons.Outlined.MenuBook,
                        title = stringResource(R.string.comic_empty),
                    )
                }
                is ComicListUiState.Error -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    ErrorHint(current.message.text(), onRetry)
                }
                is ComicListUiState.Content -> {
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
                        enabled = current.more == app.missu.ui.common.LoadMoreState.Idle,
                        onLoadMore = onLoadMore,
                    )
                    LazyVerticalGrid(
                        state = gridState,
                        modifier = Modifier.fillMaxSize(),
                        columns = GridCells.Fixed(LocalComicGridColumns.current),
                        contentPadding = PaddingValues(
                            start = 16.dp,
                            end = 16.dp,
                            top = baseTop + extraTop,
                            bottom = LocalFloatingNavigationBarInset.current + 24.dp,
                        ),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        items(current.items, key = { it.id }) { comic ->
                            ComicGridCard(comic, onClick = { onOpen(comic) })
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
internal fun ComicGridCard(comic: ComicSummary, onClick: () -> Unit) {
    val interactionSource = remember { MutableInteractionSource() }
    val shape = MaterialTheme.shapes.medium
    Column(
        Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.965f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        ComicCover(
            image = comic.cover,
            contentDescription = comic.title,
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(2f / 3f)
                .clip(shape)
                .coverRim(shape),
        )
        Text(
            text = comic.title,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        comic.subtitle?.takeIf { it.isNotBlank() }?.let { subtitle ->
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
    }
}
