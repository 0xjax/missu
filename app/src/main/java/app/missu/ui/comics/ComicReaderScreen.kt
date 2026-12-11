@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.comics

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.FormatListBulleted
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.data.comic.ComicImage
import app.missu.ui.common.text
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.TooltipIconButton
import coil3.compose.AsyncImagePainter
import coil3.compose.rememberAsyncImagePainter
import coil3.request.ImageRequest
import coil3.request.maxBitmapSize
import coil3.size.Size
import kotlinx.coroutines.flow.distinctUntilChanged

@Composable
fun ComicReaderScreen(
    title: String,
    state: ComicReaderUiState,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onChapterChange: (ComicDetail, ComicChapter, Int) -> Unit,
    favorite: Boolean,
    onToggleFavorite: (ComicDetail) -> Unit,
    onOpenDetail: (ComicDetail) -> Unit,
    onPageChange: (Int) -> Unit = {},
    modifier: Modifier = Modifier,
) {
    var controlsVisible by remember { mutableStateOf(true) }
    var directoryOpen by remember { mutableStateOf(false) }
    var currentPageIndex by remember { mutableIntStateOf(0) }
    val content = state as? ComicReaderUiState.Content
    Box(modifier.fillMaxSize()) {
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                ComicReaderUiState.Loading -> LoadingHint()
                is ComicReaderUiState.Error -> ErrorHint(current.message.text(), onRetry)
                is ComicReaderUiState.Content -> key(current.chapter.id) {
                    val listState = rememberLazyListState(
                        initialFirstVisibleItemIndex = current.initialPage.coerceIn(
                            0,
                            current.pages.lastIndex.coerceAtLeast(0),
                        ),
                    )
                    LaunchedEffect(current.chapter.id) {
                        controlsVisible = true
                        currentPageIndex = current.initialPage.coerceIn(0, current.pages.lastIndex.coerceAtLeast(0))
                        if (current.chapter.id.isNotEmpty()) {
                            onChapterChange(current.detail, current.chapter, current.initialPage)
                        }
                    }
                    LaunchedEffect(listState) {
                        snapshotFlow { listState.firstVisibleItemIndex }
                            .distinctUntilChanged()
                            .collect { index ->
                                val clamped = index.coerceIn(0, current.pages.lastIndex.coerceAtLeast(0))
                                currentPageIndex = clamped
                                onPageChange(clamped)
                            }
                    }
                    LaunchedEffect(listState) {
                        snapshotFlow { listState.isScrollInProgress }.collect { scrolling ->
                            if (scrolling) controlsVisible = false
                        }
                    }
                    LazyColumn(
                        state = listState,
                        modifier = Modifier
                            .fillMaxSize()
                            .pointerInput(current.chapter.id) {
                                detectTapGestures { controlsVisible = !controlsVisible }
                            },
                    ) {
                        if (current.pages.isEmpty()) {
                            item(key = "empty") {
                                Box(Modifier.fillMaxWidth().height(320.dp)) {
                                    EmptyHint(
                                        icon = Icons.Outlined.MenuBook,
                                        title = stringResource(
                                            if (current.chapter.id.isEmpty()) R.string.comic_no_chapters
                                            else R.string.comic_reader_empty,
                                        ),
                                    )
                                }
                            }
                        }
                        itemsIndexed(
                            items = current.pages,
                            key = { _, page -> "${current.chapter.id}:${page.url}" },
                        ) { index, page ->
                            ComicReaderImage(page = page, index = index)
                        }
                        if (current.chapter.id.isNotEmpty()) {
                            item(key = "chapter-end") {
                                ChapterEnd(current = current, onOpenChapter = onOpenChapter)
                            }
                        }
                    }
                }
            }
        }
        AnimatedVisibility(
            visible = controlsVisible,
            modifier = Modifier.align(Alignment.TopCenter),
            enter = fadeIn(tween(150)),
            exit = fadeOut(tween(150)),
        ) {
            ReaderTopBar(
                title = content?.chapter?.title ?: title,
                pageBadge = content?.takeIf { it.pages.isNotEmpty() }?.let {
                    "${(currentPageIndex + 1).coerceAtMost(it.pages.size)} / ${it.pages.size}"
                },
                onBack = onBack,
            ) {
                if (content != null) {
                    TooltipIconButton(
                        icon = if (favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = stringResource(
                            if (favorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                        ),
                        onClick = { onToggleFavorite(content.detail) },
                        tint = if (favorite) MaterialTheme.colorScheme.primary else Color.White,
                    )
                    TooltipIconButton(
                        icon = Icons.Outlined.FormatListBulleted,
                        contentDescription = stringResource(R.string.comic_chapter_directory),
                        onClick = { directoryOpen = true },
                        tint = Color.White,
                    )
                }
            }
        }
    }
    if (directoryOpen && content != null) {
        ChapterDirectorySheet(
            detail = content.detail,
            currentChapter = content.chapter,
            onDismiss = { directoryOpen = false },
            onOpenChapter = onOpenChapter,
            onOpenDetail = { onOpenDetail(content.detail) },
        )
    }
}

@Composable
private fun ReaderTopBar(
    title: String,
    pageBadge: String? = null,
    onBack: () -> Unit,
    actions: @Composable RowScope.() -> Unit = {},
) {
    Column(
        Modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    listOf(
                        Color.Black.copy(alpha = 0.72f),
                        Color.Black.copy(alpha = 0.38f),
                        Color.Transparent,
                    ),
                ),
            )
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().height(56.dp).padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TooltipIconButton(
                icon = Icons.AutoMirrored.Outlined.ArrowBack,
                contentDescription = stringResource(R.string.common_back),
                onClick = onBack,
                tint = Color.White,
            )
            Text(
                text = title,
                color = Color.White,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f).padding(end = 8.dp),
            )
            if (pageBadge != null) {
                Text(
                    text = pageBadge,
                    color = Color.White.copy(alpha = 0.92f),
                    style = MaterialTheme.typography.labelMedium,
                    modifier = Modifier
                        .padding(end = 4.dp)
                        .background(Color.Black.copy(alpha = 0.42f), CircleShape)
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                )
            }
            actions()
        }
    }
}

@Composable
private fun ChapterDirectorySheet(
    detail: ComicDetail,
    currentChapter: ComicChapter,
    onDismiss: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onOpenDetail: () -> Unit,
) {
    val currentIndex = detail.chapters.indexOfFirst { it.id == currentChapter.id }
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = currentIndex.coerceAtLeast(0))
    MissuBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = detail.title,
                style = MaterialTheme.typography.titleLarge,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (detail.authors.isNotEmpty()) {
                Text(
                    text = detail.authors.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Surface(
                onClick = {
                    onDismiss()
                    onOpenDetail()
                },
                modifier = Modifier.fillMaxWidth(),
                shape = MaterialTheme.shapes.medium,
                color = MaterialTheme.colorScheme.surfaceContainerHigh,
            ) {
                Row(
                    modifier = Modifier.padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.comic_view_detail),
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, contentDescription = null)
                }
            }
        }
        Text(
            text = stringResource(R.string.comic_chapters, detail.chapters.size),
            style = MaterialTheme.typography.titleMedium,
            modifier = Modifier.padding(horizontal = 24.dp, vertical = 8.dp),
        )
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxWidth().heightIn(max = 480.dp),
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            itemsIndexed(detail.chapters, key = { _, chapter -> chapter.id }) { _, chapter ->
                val selected = chapter.id == currentChapter.id
                Surface(
                    onClick = {
                        onDismiss()
                        if (!selected) onOpenChapter(chapter)
                    },
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp),
                    shape = MaterialTheme.shapes.medium,
                    color = if (selected) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent,
                ) {
                    ListItem(
                        headlineContent = {
                            Text(
                                text = chapter.title,
                                color = if (selected) MaterialTheme.colorScheme.onSecondaryContainer
                                else MaterialTheme.colorScheme.onSurface,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        },
                        trailingContent = if (selected) {
                            {
                                Icon(
                                    imageVector = Icons.Outlined.Check,
                                    contentDescription = stringResource(R.string.comic_current_chapter),
                                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                            }
                        } else {
                            null
                        },
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    )
                }
            }
        }
    }
}

@Composable
private fun ChapterEnd(
    current: ComicReaderUiState.Content,
    onOpenChapter: (ComicChapter) -> Unit,
) {
    val switching = current.switchTarget != null && current.switchError == null
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.background)
            .navigationBarsPadding()
            .padding(horizontal = 16.dp, vertical = 24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = stringResource(R.string.comic_chapter_finished, current.chapter.title),
            style = MaterialTheme.typography.titleMedium,
            textAlign = TextAlign.Center,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            current.previousChapter?.let { chapter ->
                OutlinedButton(
                    onClick = { onOpenChapter(chapter) },
                    shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                    enabled = !switching,
                    modifier = Modifier.weight(1f),
                ) {
                    if (switching && current.switchTarget?.id == chapter.id) {
                        LoadingIndicator(Modifier.size(18.dp))
                    } else {
                        Text(stringResource(R.string.comic_previous_chapter))
                    }
                }
            }
            current.nextChapter?.let { chapter ->
                FilledTonalButton(
                    onClick = { onOpenChapter(chapter) },
                    shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                    enabled = !switching,
                    modifier = Modifier.weight(1f),
                ) {
                    if (switching && current.switchTarget?.id == chapter.id) {
                        LoadingIndicator(Modifier.size(18.dp))
                    } else {
                        Text(
                            text = stringResource(R.string.comic_next_chapter_title, chapter.title),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
        if (current.detail.chapters.lastOrNull()?.id == current.chapter.id) {
            Text(
                text = stringResource(R.string.comic_last_chapter),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        current.switchError?.let { message ->
            Text(
                text = message.text(),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                textAlign = TextAlign.Center,
            )
            current.switchTarget?.let { chapter ->
                TextButton(onClick = { onOpenChapter(chapter) }) {
                    Text(stringResource(R.string.common_retry))
                }
            }
        }
    }
}

@Composable
private fun ComicReaderImage(page: ComicImage, index: Int) {
    var pageRatio by remember(page.url) { mutableFloatStateOf(1f) }
    var retryCount by remember(page.url) { mutableIntStateOf(0) }
    val url = page.url
    val context = LocalContext.current
    key(retryCount) {
        val request = remember(page) {
            ImageRequest.Builder(context)
                .comicImage(page)
                .maxBitmapSize(Size.ORIGINAL)
                .build()
        }
        val painter = rememberAsyncImagePainter(
            model = request,
            contentScale = ContentScale.FillWidth,
            onSuccess = { state ->
                val size = state.painter.intrinsicSize
                if (size.width.isFinite() && size.height.isFinite() && size.width > 0f && size.height > 0f) {
                    pageRatio = size.width / size.height
                }
            },
        )
        val painterState by painter.state.collectAsState()
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(pageRatio)
                .background(Color(0xFF121212)),
            contentAlignment = Alignment.Center,
        ) {
            Image(
                painter = painter,
                contentDescription = stringResource(R.string.comic_page_number, index + 1),
                contentScale = ContentScale.FillWidth,
                modifier = Modifier.fillMaxSize(),
            )
            when (painterState) {
                is AsyncImagePainter.State.Success -> Unit
                is AsyncImagePainter.State.Error -> Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    modifier = Modifier.padding(32.dp),
                ) {
                    Text(
                        text = stringResource(R.string.comic_page_load_failed, index + 1),
                        color = Color.White,
                        style = MaterialTheme.typography.bodyMedium,
                        textAlign = TextAlign.Center,
                    )
                    FilledTonalButton(
                        onClick = { retryCount += 1 },
                        modifier = Modifier.padding(top = 16.dp),
                    ) {
                        Text(stringResource(R.string.common_retry))
                    }
                }
                else -> LoadingIndicator()
            }
        }
    }
}
