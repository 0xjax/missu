package app.missu.ui.novels

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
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
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.ScrollableCategoryHost
import app.missu.ui.components.adaptivePosterColumns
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
    val preferredColumns = LocalNovelGridColumns.current.coerceIn(1, 3)
    val isEditorial = preferredColumns == 1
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
                    BoxWithConstraints(Modifier.fillMaxSize()) {
                        val adaptive = LocalAdaptiveLayout.current
                        val columns = adaptivePosterColumns(maxWidth, preferredColumns)
                        LazyVerticalGrid(
                            state = gridState,
                            modifier = Modifier.fillMaxSize(),
                            columns = GridCells.Fixed(columns),
                            contentPadding = PaddingValues(
                                start = adaptive.horizontalPadding,
                                end = adaptive.horizontalPadding,
                                top = baseTop + extraTop,
                                bottom = LocalFloatingNavigationBarInset.current + 24.dp,
                            ),
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalArrangement = Arrangement.spacedBy(if (isEditorial) 12.dp else 16.dp),
                        ) {
                            items(current.items, key = { it.id }) { novel ->
                                if (isEditorial) {
                                    NovelEditorialCard(novel, onClick = { onOpen(novel) })
                                } else {
                                    NovelGridCard(novel, onClick = { onOpen(novel) })
                                }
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
}

/**
 * 单列书刊详情卡：呈现完整封面、标题、评分/状态、元信息、标签胶囊与简介预览，
 * 便于用户在不点进详情页的前提下快速判断选书。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun NovelEditorialCard(novel: NovelSummary, onClick: () -> Unit) {
    val interactionSource = remember { MutableInteractionSource() }
    val coverShape = MaterialTheme.shapes.medium
    Surface(
        shape = MaterialTheme.shapes.extraLarge,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
        modifier = Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.985f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalAlignment = Alignment.Top,
        ) {
            Box(
                modifier = Modifier
                    .width(86.dp)
                    .height(124.dp)
                    .clip(coverShape)
                    .coverRim(coverShape),
            ) {
                NovelCover(
                    image = novel.cover,
                    contentDescription = novel.title,
                    modifier = Modifier.fillMaxSize(),
                )
                novel.badge?.takeIf { it.isNotBlank() }?.let { badge ->
                    CoverCornerBadge(
                        text = badge,
                        modifier = Modifier.align(Alignment.BottomEnd).padding(6.dp),
                    )
                }
            }
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = novel.title,
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                novel.subtitle?.takeIf { it.isNotBlank() }?.let { subtitle ->
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (novel.tags.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        novel.tags.take(4).forEach { tag ->
                            Box(
                                modifier = Modifier
                                    .background(
                                        MaterialTheme.colorScheme.surfaceContainerHigh,
                                        RoundedCornerShape(8.dp),
                                    )
                                    .padding(horizontal = 8.dp, vertical = 2.dp),
                            ) {
                                Text(
                                    text = tag,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
                novel.description?.takeIf { it.isNotBlank() }?.let { desc ->
                    Text(
                        text = desc,
                        style = MaterialTheme.typography.bodySmall.copy(lineHeight = 18.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.88f),
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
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
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(2f / 3f)
                .clip(shape)
                .coverRim(shape),
        ) {
            NovelCover(
                image = novel.cover,
                contentDescription = novel.title,
                modifier = Modifier.fillMaxSize(),
            )
            novel.badge?.takeIf { it.isNotBlank() }?.let { badge ->
                CoverCornerBadge(
                    text = badge,
                    modifier = Modifier.align(Alignment.BottomEnd).padding(6.dp),
                )
            }
        }
        Text(
            text = novel.title,
            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Medium),
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        novel.subtitle?.takeIf { it.isNotBlank() }?.let { subtitle ->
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

@Composable
internal fun CoverCornerBadge(
    text: String,
    modifier: Modifier = Modifier,
) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Medium),
        color = Color.White.copy(alpha = 0.94f),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        modifier = modifier
            .background(Color.Black.copy(alpha = 0.62f), RoundedCornerShape(6.dp))
            .padding(horizontal = 6.dp, vertical = 2.dp),
    )
}
