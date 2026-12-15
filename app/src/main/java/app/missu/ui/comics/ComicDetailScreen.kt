@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.comics

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.MyLocation
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SwapVert
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.missu.R
import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.data.store.ComicHistoryEntry
import app.missu.ui.common.text
import app.missu.ui.components.EditorialSectionHeader
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.TonalMetaPill
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.coverRim
import app.missu.ui.novels.ChapterRangeStrip
import kotlinx.coroutines.launch

private const val COMIC_CHAPTER_CHUNK_SIZE = 100

@Composable
fun ComicDetailScreen(
    sourceName: String,
    state: ComicDetailUiState,
    chapterDescending: Boolean,
    favorite: Boolean,
    onToggleFavorite: () -> Unit,
    onToggleChapterOrder: () -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    lastRead: ComicHistoryEntry? = null,
    onResumeReading: ((ComicHistoryEntry) -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = (state as? ComicDetailUiState.Content)?.detail?.title ?: sourceName,
            onBack = onBack,
            actions = {
                TooltipIconButton(
                    icon = if (favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                    contentDescription = stringResource(
                        if (favorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                    ),
                    onClick = onToggleFavorite,
                    tint = if (favorite) MaterialTheme.colorScheme.primary else null,
                )
            },
        )
        PageStateTransition(state = state, modifier = Modifier.weight(1f)) { current ->
            when (current) {
                ComicDetailUiState.Loading -> LoadingHint()
                is ComicDetailUiState.Error -> ErrorHint(current.message.text(), onRetry)
                is ComicDetailUiState.Content -> ComicDetailContent(
                    sourceName = sourceName,
                    detail = current.detail,
                    chaptersLoading = current.chaptersLoading,
                    chapterDescending = chapterDescending,
                    favorite = favorite,
                    lastRead = lastRead,
                    onToggleFavorite = onToggleFavorite,
                    onToggleChapterOrder = onToggleChapterOrder,
                    onOpenChapter = onOpenChapter,
                    onResumeReading = onResumeReading,
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ComicDetailContent(
    sourceName: String,
    detail: ComicDetail,
    chaptersLoading: Boolean,
    chapterDescending: Boolean,
    favorite: Boolean,
    lastRead: ComicHistoryEntry?,
    onToggleFavorite: () -> Unit,
    onToggleChapterOrder: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onResumeReading: ((ComicHistoryEntry) -> Unit)?,
) {
    var searchOpen by rememberSaveable(detail.id) { mutableStateOf(false) }
    var chapterQuery by rememberSaveable(detail.id) { mutableStateOf("") }
    var descExpanded by rememberSaveable(detail.id) { mutableStateOf(false) }
    var descOverflow by remember(detail.id) { mutableStateOf(false) }
    var selectedChunk by rememberSaveable(detail.id, chapterDescending) { mutableIntStateOf(0) }

    val scope = rememberCoroutineScope()
    val adaptive = LocalAdaptiveLayout.current

    val orderedChapters = remember(detail.chapters, chapterDescending) {
        detail.chapters.mapIndexed { index, chapter -> (index + 1) to chapter }
            .let { if (chapterDescending) it.asReversed() else it }
    }
    val useChunks = chapterQuery.isBlank() && orderedChapters.size > COMIC_CHAPTER_CHUNK_SIZE
    val chunkCount = if (useChunks) {
        (orderedChapters.size + COMIC_CHAPTER_CHUNK_SIZE - 1) / COMIC_CHAPTER_CHUNK_SIZE
    } else {
        1
    }
    val activeChunk = selectedChunk.coerceIn(0, (chunkCount - 1).coerceAtLeast(0))
    val visibleChapters = remember(orderedChapters, chapterQuery, useChunks, activeChunk) {
        val q = chapterQuery.trim()
        when {
            q.isNotEmpty() -> orderedChapters.filter { (num, chapter) ->
                chapter.title.contains(q, ignoreCase = true) || num.toString().contains(q)
            }
            useChunks -> {
                val start = activeChunk * COMIC_CHAPTER_CHUNK_SIZE
                val end = (start + COMIC_CHAPTER_CHUNK_SIZE).coerceAtMost(orderedChapters.size)
                orderedChapters.subList(start, end)
            }
            else -> orderedChapters
        }
    }
    val lastReadIndexInOrdered = remember(orderedChapters, lastRead?.chapterId) {
        val id = lastRead?.chapterId?.takeIf { it.isNotBlank() } ?: return@remember -1
        orderedChapters.indexOfFirst { it.second.id == id }
    }
    val lastReadNumber = remember(detail.chapters, lastRead?.chapterId) {
        val id = lastRead?.chapterId?.takeIf { it.isNotBlank() } ?: return@remember -1
        val idx = detail.chapters.indexOfFirst { it.id == id }
        if (idx >= 0) idx + 1 else -1
    }

    val locateTargetIndex: () -> Int = {
        chapterQuery = ""
        searchOpen = false
        val willUseChunks = orderedChapters.size > COMIC_CHAPTER_CHUNK_SIZE
        if (willUseChunks) {
            selectedChunk = lastReadIndexInOrdered / COMIC_CHAPTER_CHUNK_SIZE
            lastReadIndexInOrdered % COMIC_CHAPTER_CHUNK_SIZE
        } else {
            lastReadIndexInOrdered
        }
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        if (adaptive.useTwoPane) {
            // 宽屏双栏：左侧锁定漫画封面、标签与阅读按钮，右侧固定目录栏与 1–2 列章节列表。
            val leftWidth = (maxWidth * 0.36f).coerceIn(320.dp, 380.dp)
            Row(Modifier.fillMaxSize()) {
                Column(
                    modifier = Modifier
                        .width(leftWidth)
                        .fillMaxHeight()
                        .verticalScroll(rememberScrollState())
                        .padding(start = adaptive.horizontalPadding, end = 16.dp, top = 8.dp, bottom = 36.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    ComicDetailHeaderCard(
                        sourceName = sourceName,
                        detail = detail,
                        lastReadNumber = lastReadNumber,
                    )
                    if (detail.chapters.isNotEmpty()) {
                        ComicDetailReadActions(
                            chapters = detail.chapters,
                            lastRead = lastRead,
                            favorite = favorite,
                            onToggleFavorite = onToggleFavorite,
                            onOpenChapter = onOpenChapter,
                            onResumeReading = onResumeReading,
                        )
                    }
                    if (!detail.description.isNullOrBlank()) {
                        ComicDetailDescriptionCard(
                            description = detail.description.orEmpty(),
                            expanded = descExpanded,
                            overflow = descOverflow,
                            onToggleExpand = { descExpanded = !descExpanded },
                            onOverflowChanged = { descOverflow = it },
                        )
                    }
                }
                PaneDivider()
                BoxWithConstraints(Modifier.weight(1f).fillMaxHeight()) {
                    val chapterCols = if (maxWidth >= 520.dp) 2 else 1
                    val gridState = rememberLazyGridState()
                    Column(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(start = 16.dp, end = adaptive.horizontalPadding, top = 4.dp),
                    ) {
                        if (detail.chapters.isNotEmpty()) {
                            ComicChapterSectionHeader(
                                detail = detail,
                                totalOrdered = orderedChapters.size,
                                activeChunk = activeChunk,
                                useChunks = useChunks,
                                chaptersLoading = chaptersLoading,
                                chapterDescending = chapterDescending,
                                searchOpen = searchOpen,
                                chapterQuery = chapterQuery,
                                hasLastRead = lastReadIndexInOrdered >= 0,
                                onLocateLastRead = {
                                    val localIndex = locateTargetIndex()
                                    scope.launch {
                                        gridState.animateScrollToItem(localIndex.coerceAtLeast(0))
                                    }
                                },
                                onToggleSearch = {
                                    searchOpen = !searchOpen
                                    if (!searchOpen) chapterQuery = ""
                                },
                                onChapterQueryChange = { chapterQuery = it },
                                onToggleChapterOrder = onToggleChapterOrder,
                                onSelectChunk = { selectedChunk = it },
                            )
                            Spacer(Modifier.height(10.dp))
                            if (visibleChapters.isEmpty()) {
                                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                                    EmptyHint(
                                        icon = Icons.Outlined.Search,
                                        title = stringResource(R.string.reader_chapter_search_empty),
                                        modifier = Modifier.fillMaxWidth().height(160.dp),
                                    )
                                }
                            } else {
                                LazyVerticalGrid(
                                    state = gridState,
                                    modifier = Modifier.weight(1f).fillMaxWidth(),
                                    columns = GridCells.Fixed(chapterCols),
                                    contentPadding = PaddingValues(bottom = 36.dp),
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    verticalArrangement = Arrangement.spacedBy(10.dp),
                                ) {
                                    items(visibleChapters, key = { (_, chapter) -> chapter.id }) { (number, chapter) ->
                                        ComicChapterRow(
                                            number = number,
                                            chapter = chapter,
                                            isLastRead = lastRead?.chapterId == chapter.id,
                                            onClick = { onOpenChapter(chapter) },
                                        )
                                    }
                                }
                            }
                        } else {
                            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                EmptyHint(
                                    icon = Icons.Outlined.MenuBook,
                                    title = stringResource(R.string.comic_no_chapters),
                                    modifier = Modifier.fillMaxWidth().height(240.dp),
                                )
                            }
                        }
                    }
                }
            }
        } else {
            val isMediumGrid = maxWidth >= 600.dp
            val chapterCols = if (isMediumGrid) 2 else 1
            val horizontalPad = if (isMediumGrid) {
                adaptiveHorizontalPadding(maxWidth, 780.dp, adaptive.horizontalPadding)
            } else {
                16.dp
            }
            val gridState = rememberLazyGridState()
            val chapterStartIndex = 1 +
                (if (detail.chapters.isNotEmpty()) 1 else 0) +
                (if (!detail.description.isNullOrBlank()) 1 else 0) +
                (if (detail.chapters.isNotEmpty()) 1 else 0)

            LazyVerticalGrid(
                state = gridState,
                modifier = Modifier.fillMaxSize(),
                columns = GridCells.Fixed(chapterCols),
                contentPadding = PaddingValues(start = horizontalPad, end = horizontalPad, top = 6.dp, bottom = 36.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item(key = "header", span = { GridItemSpan(maxLineSpan) }) {
                    ComicDetailHeaderCard(
                        sourceName = sourceName,
                        detail = detail,
                        lastReadNumber = lastReadNumber,
                    )
                }
                if (detail.chapters.isNotEmpty()) {
                    item(key = "read-actions", span = { GridItemSpan(maxLineSpan) }) {
                        ComicDetailReadActions(
                            chapters = detail.chapters,
                            lastRead = lastRead,
                            favorite = favorite,
                            onToggleFavorite = onToggleFavorite,
                            onOpenChapter = onOpenChapter,
                            onResumeReading = onResumeReading,
                        )
                    }
                }
                if (!detail.description.isNullOrBlank()) {
                    item(key = "description", span = { GridItemSpan(maxLineSpan) }) {
                        ComicDetailDescriptionCard(
                            description = detail.description.orEmpty(),
                            expanded = descExpanded,
                            overflow = descOverflow,
                            onToggleExpand = { descExpanded = !descExpanded },
                            onOverflowChanged = { descOverflow = it },
                        )
                    }
                }
                if (detail.chapters.isNotEmpty()) {
                    item(key = "chapter-title", span = { GridItemSpan(maxLineSpan) }) {
                        ComicChapterSectionHeader(
                            detail = detail,
                            totalOrdered = orderedChapters.size,
                            activeChunk = activeChunk,
                            useChunks = useChunks,
                            chaptersLoading = chaptersLoading,
                            chapterDescending = chapterDescending,
                            searchOpen = searchOpen,
                            chapterQuery = chapterQuery,
                            hasLastRead = lastReadIndexInOrdered >= 0,
                            onLocateLastRead = {
                                val localIndex = locateTargetIndex()
                                scope.launch {
                                    gridState.animateScrollToItem((localIndex + chapterStartIndex).coerceAtLeast(0))
                                }
                            },
                            onToggleSearch = {
                                searchOpen = !searchOpen
                                if (!searchOpen) chapterQuery = ""
                            },
                            onChapterQueryChange = { chapterQuery = it },
                            onToggleChapterOrder = onToggleChapterOrder,
                            onSelectChunk = { selectedChunk = it },
                        )
                    }
                    if (visibleChapters.isEmpty()) {
                        item(key = "no-match", span = { GridItemSpan(maxLineSpan) }) {
                            EmptyHint(
                                icon = Icons.Outlined.Search,
                                title = stringResource(R.string.reader_chapter_search_empty),
                                modifier = Modifier.fillMaxWidth().height(160.dp),
                            )
                        }
                    } else {
                        items(visibleChapters, key = { (_, chapter) -> chapter.id }) { (number, chapter) ->
                            ComicChapterRow(
                                number = number,
                                chapter = chapter,
                                isLastRead = lastRead?.chapterId == chapter.id,
                                onClick = { onOpenChapter(chapter) },
                            )
                        }
                    }
                } else {
                    item(key = "empty", span = { GridItemSpan(maxLineSpan) }) {
                        Spacer(Modifier.height(16.dp))
                        EmptyHint(
                            icon = Icons.Outlined.MenuBook,
                            title = stringResource(R.string.comic_no_chapters),
                            modifier = Modifier.fillMaxWidth().height(240.dp),
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ComicDetailHeaderCard(
    sourceName: String,
    detail: ComicDetail,
    lastReadNumber: Int,
) {
    val headerCardColor = MaterialTheme.colorScheme.surfaceContainerLow
    val coverShape = MaterialTheme.shapes.medium
    Surface(
        shape = MaterialTheme.shapes.extraLarge,
        color = headerCardColor,
        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Box(Modifier.fillMaxWidth()) {
            if (detail.cover != null) {
                ComicCover(
                    image = detail.cover,
                    contentDescription = null,
                    modifier = Modifier
                        .matchParentSize()
                        .alpha(0.14f)
                        .blur(28.dp),
                )
                Box(
                    Modifier
                        .matchParentSize()
                        .background(
                            Brush.verticalGradient(
                                listOf(
                                    Color.Transparent,
                                    headerCardColor.copy(alpha = 0.72f),
                                    headerCardColor,
                                ),
                            ),
                        ),
                )
            }
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Row(Modifier.fillMaxWidth()) {
                    ComicCover(
                        image = detail.cover,
                        contentDescription = detail.title,
                        modifier = Modifier
                            .width(112.dp)
                            .height(168.dp)
                            .clip(coverShape)
                            .coverRim(coverShape),
                    )
                    Column(
                        modifier = Modifier.weight(1f).padding(start = 16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = detail.title,
                            style = MaterialTheme.typography.titleLarge.copy(fontWeight = FontWeight.SemiBold),
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (detail.authors.isNotEmpty()) {
                            Text(
                                text = detail.authors.joinToString(" / "),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            TonalMetaPill(
                                text = sourceName,
                                containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            detail.status?.takeIf { it.isNotBlank() }?.let { status ->
                                TonalMetaPill(
                                    text = status,
                                    containerColor = MaterialTheme.colorScheme.primaryContainer,
                                    contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                                )
                            }
                            if (lastReadNumber > 0 && detail.chapters.isNotEmpty()) {
                                TonalMetaPill(
                                    text = stringResource(
                                        R.string.reader_progress_chapter_ratio,
                                        lastReadNumber,
                                        detail.chapters.size,
                                    ),
                                    containerColor = MaterialTheme.colorScheme.secondaryContainer,
                                    contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                            }
                        }
                    }
                }
                if (detail.tags.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        detail.tags.take(12).forEach { tag ->
                            Box(
                                modifier = Modifier
                                    .background(
                                        MaterialTheme.colorScheme.surfaceContainerHigh,
                                        RoundedCornerShape(8.dp),
                                    )
                                    .padding(horizontal = 9.dp, vertical = 4.dp),
                            ) {
                                Text(
                                    text = tag,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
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
private fun ComicDetailReadActions(
    chapters: List<ComicChapter>,
    lastRead: ComicHistoryEntry?,
    favorite: Boolean,
    onToggleFavorite: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onResumeReading: ((ComicHistoryEntry) -> Unit)?,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val canResume = lastRead != null && onResumeReading != null && lastRead.chapterId.isNotBlank()
        Button(
            onClick = {
                if (canResume && lastRead != null && onResumeReading != null) {
                    onResumeReading(lastRead)
                } else {
                    onOpenChapter(chapters.first())
                }
            },
            shapes = ButtonDefaults.shapesFor(52.dp),
            modifier = Modifier.weight(1f).height(52.dp),
        ) {
            Icon(
                imageVector = Icons.Outlined.MenuBook,
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text(
                text = if (canResume && lastRead != null) {
                    stringResource(
                        R.string.reader_continue_reading,
                        lastRead.chapterTitle.ifBlank { chapters.first().title },
                    )
                } else {
                    stringResource(R.string.comic_start_reading)
                },
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        FilledTonalIconButton(
            onClick = onToggleFavorite,
            modifier = Modifier.size(52.dp),
            shape = CircleShape,
            colors = if (favorite) {
                IconButtonDefaults.filledTonalIconButtonColors(
                    containerColor = MaterialTheme.colorScheme.primaryContainer,
                    contentColor = MaterialTheme.colorScheme.primary,
                )
            } else {
                IconButtonDefaults.filledTonalIconButtonColors(
                    containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                    contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            },
        ) {
            Icon(
                imageVector = if (favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                contentDescription = stringResource(
                    if (favorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                ),
            )
        }
    }
}

@Composable
private fun ComicDetailDescriptionCard(
    description: String,
    expanded: Boolean,
    overflow: Boolean,
    onToggleExpand: () -> Unit,
    onOverflowChanged: (Boolean) -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.largeIncreased,
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier
            .fillMaxWidth()
            .animateContentSize()
            .clickable(enabled = overflow || expanded, onClick = onToggleExpand),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                text = description,
                style = MaterialTheme.typography.bodyMedium.copy(lineHeight = 22.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = if (expanded) Int.MAX_VALUE else 4,
                overflow = TextOverflow.Ellipsis,
                onTextLayout = { result ->
                    if (!expanded) onOverflowChanged(result.hasVisualOverflow)
                },
            )
            if (overflow || expanded) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(
                            if (expanded) R.string.detail_collapse else R.string.detail_expand,
                        ),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                    Icon(
                        imageVector = if (expanded) {
                            Icons.Outlined.KeyboardArrowUp
                        } else {
                            Icons.Outlined.KeyboardArrowDown
                        },
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun ComicChapterSectionHeader(
    detail: ComicDetail,
    totalOrdered: Int,
    activeChunk: Int,
    useChunks: Boolean,
    chaptersLoading: Boolean,
    chapterDescending: Boolean,
    searchOpen: Boolean,
    chapterQuery: String,
    hasLastRead: Boolean,
    onLocateLastRead: () -> Unit,
    onToggleSearch: () -> Unit,
    onChapterQueryChange: (String) -> Unit,
    onToggleChapterOrder: () -> Unit,
    onSelectChunk: (Int) -> Unit,
) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            EditorialSectionHeader(
                title = stringResource(R.string.comic_chapters, detail.chapters.size),
                modifier = Modifier.weight(1f),
            )
            if (chaptersLoading) {
                LoadingIndicator(
                    modifier = Modifier.padding(end = 4.dp).size(20.dp),
                )
            }
            if (hasLastRead) {
                TooltipIconButton(
                    icon = Icons.Outlined.MyLocation,
                    contentDescription = stringResource(R.string.reader_locate_last_chapter),
                    tonal = true,
                    onClick = onLocateLastRead,
                )
            }
            if (detail.chapters.size > 12) {
                TooltipIconButton(
                    icon = Icons.Outlined.Search,
                    contentDescription = stringResource(R.string.reader_search_chapters),
                    tonal = true,
                    active = searchOpen,
                    activeClickable = true,
                    onClick = onToggleSearch,
                )
            }
            TooltipIconButton(
                icon = Icons.Outlined.SwapVert,
                contentDescription = stringResource(
                    if (chapterDescending) R.string.comic_order_descending else R.string.comic_order_ascending,
                ),
                tonal = true,
                active = chapterDescending,
                activeClickable = true,
                onClick = onToggleChapterOrder,
            )
        }
        AnimatedVisibility(visible = searchOpen) {
            OutlinedTextField(
                value = chapterQuery,
                onValueChange = onChapterQueryChange,
                singleLine = true,
                shape = MaterialTheme.shapes.large,
                placeholder = { Text(stringResource(R.string.reader_search_chapters_hint)) },
                leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                trailingIcon = if (chapterQuery.isNotEmpty()) {
                    {
                        IconButton(onClick = { onChapterQueryChange("") }) {
                            Icon(
                                Icons.Outlined.Close,
                                contentDescription = stringResource(R.string.common_clear),
                            )
                        }
                    }
                } else {
                    null
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
        if (useChunks) {
            ChapterRangeStrip(
                totalChapters = totalOrdered,
                chunkSize = COMIC_CHAPTER_CHUNK_SIZE,
                descending = chapterDescending,
                selectedChunk = activeChunk,
                onSelectChunk = onSelectChunk,
            )
        }
    }
}

@Composable
private fun ComicChapterRow(
    number: Int,
    chapter: ComicChapter,
    isLastRead: Boolean,
    onClick: () -> Unit,
) {
    Surface(
        onClick = onClick,
        shape = MaterialTheme.shapes.large,
        color = if (isLastRead) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainer
        },
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = number.toString().padStart(2, '0'),
                style = MaterialTheme.typography.labelMedium.copy(
                    fontWeight = if (isLastRead) FontWeight.Bold else FontWeight.Medium,
                ),
                color = if (isLastRead) {
                    MaterialTheme.colorScheme.primary
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
            )
            Text(
                text = chapter.title,
                style = MaterialTheme.typography.bodyLarge.copy(
                    fontWeight = if (isLastRead) FontWeight.SemiBold else FontWeight.Normal,
                ),
                color = if (isLastRead) {
                    MaterialTheme.colorScheme.onSecondaryContainer
                } else {
                    MaterialTheme.colorScheme.onSurface
                },
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (isLastRead) {
                TonalMetaPill(
                    text = stringResource(R.string.reader_last_read_badge),
                    containerColor = MaterialTheme.colorScheme.primary,
                    contentColor = MaterialTheme.colorScheme.onPrimary,
                )
            } else {
                Icon(
                    imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}
