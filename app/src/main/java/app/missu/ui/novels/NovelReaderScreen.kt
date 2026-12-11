@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.novels

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.FormatListBulleted
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import app.missu.R
import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelDetail
import app.missu.ui.common.text
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.ReadingProgressBar
import app.missu.ui.components.TooltipIconButton
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlin.math.roundToInt

@Composable
fun NovelReaderScreen(
    title: String,
    state: NovelReaderUiState,
    wordLookupEnabled: Boolean,
    wordLookup: WordLookupUiState?,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (NovelChapter) -> Unit,
    onChapterChange: (NovelDetail, NovelChapter, Int) -> Unit,
    onParagraphChange: (Int) -> Unit,
    onLookupWord: (String) -> Unit,
    onDownloadWordTranslationModels: () -> Unit,
    onRetryWordLookup: () -> Unit,
    onDismissWordLookup: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var directoryOpen by remember { mutableStateOf(false) }
    var lookupAnchor by remember { mutableStateOf<Rect?>(null) }
    val content = state as? NovelReaderUiState.Content
    val dismissLookup = {
        lookupAnchor = null
        onDismissWordLookup()
    }
    BackHandler(enabled = wordLookup != null) { dismissLookup() }
    Box(modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize()) {
            PageTopBar(
                title = content?.chapter?.title ?: title,
                onBack = { if (wordLookup != null) dismissLookup() else onBack() },
                actions = {
                    if (content != null) {
                        TooltipIconButton(
                            icon = if (isFavorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                            contentDescription = stringResource(
                                if (isFavorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                            ),
                            onClick = onToggleFavorite,
                            tint = if (isFavorite) MaterialTheme.colorScheme.primary else null,
                        )
                        TooltipIconButton(
                            icon = Icons.Outlined.FormatListBulleted,
                            contentDescription = stringResource(R.string.comic_chapter_directory),
                            onClick = {
                                dismissLookup()
                                directoryOpen = true
                            },
                        )
                    }
                },
            )
            PageStateTransition(state = state, modifier = Modifier.weight(1f)) { current ->
                when (current) {
                    NovelReaderUiState.Loading -> LoadingHint()
                    is NovelReaderUiState.Error -> ErrorHint(current.message.text(), onRetry)
                    is NovelReaderUiState.Content -> key(current.chapter.id) {
                        val lastParagraph = current.content.paragraphs.lastIndex.coerceAtLeast(0)
                        val listState = rememberLazyListState(
                            initialFirstVisibleItemIndex = (current.initialParagraph + 1)
                                .coerceIn(1, current.content.paragraphs.size.coerceAtLeast(1)),
                        )
                        LaunchedEffect(current.chapter.id) {
                            dismissLookup()
                            if (current.chapter.id.isNotEmpty()) {
                                onChapterChange(current.detail, current.chapter, current.initialParagraph)
                            }
                        }
                        LaunchedEffect(listState.isScrollInProgress) {
                            if (listState.isScrollInProgress) dismissLookup()
                        }
                        LaunchedEffect(listState) {
                            snapshotFlow { listState.firstVisibleItemIndex }
                                .distinctUntilChanged()
                                .collect { index -> onParagraphChange((index - 1).coerceIn(0, lastParagraph)) }
                        }
                        val readingProgress by remember(current.chapter.id) {
                            derivedStateOf {
                                val total = listState.layoutInfo.totalItemsCount
                                val lastVisible = listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
                                if (total <= 1) 0f else (lastVisible.toFloat() / (total - 1).toFloat()).coerceIn(0f, 1f)
                            }
                        }
                        Column(Modifier.fillMaxSize()) {
                            ReadingProgressBar(progress = readingProgress)
                            LazyColumn(
                                state = listState,
                                modifier = Modifier.weight(1f).fillMaxWidth(),
                                contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 28.dp),
                            ) {
                                item(key = "title") {
                                    Text(
                                        text = current.content.title.ifBlank { current.chapter.title },
                                        style = MaterialTheme.typography.headlineSmall,
                                        modifier = Modifier.padding(top = 18.dp, bottom = 24.dp),
                                    )
                                }
                                if (current.content.paragraphs.isEmpty()) {
                                    item(key = "empty") {
                                        EmptyHint(
                                            icon = Icons.Outlined.Book,
                                            title = stringResource(R.string.novel_reader_empty),
                                            modifier = Modifier.fillMaxWidth().height(280.dp),
                                        )
                                    }
                                }
                                itemsIndexed(
                                    items = current.content.paragraphs,
                                    key = { index, _ -> "${current.chapter.id}:$index" },
                                ) { _, paragraph ->
                                    LookupParagraphText(
                                        text = paragraph,
                                        lookupEnabled = wordLookupEnabled,
                                        onWordClick = { word, bounds ->
                                            lookupAnchor = bounds
                                            onLookupWord(word)
                                        },
                                        onBlankClick = dismissLookup,
                                        modifier = Modifier.fillMaxWidth().padding(bottom = 18.dp),
                                    )
                                }
                                if (current.chapter.id.isNotEmpty()) {
                                    item(key = "chapter-end") {
                                        NovelChapterEnd(current = current, onOpenChapter = onOpenChapter)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        val anchor = lookupAnchor
        if (anchor != null && wordLookup != null) {
            WordLookupPopup(
                anchor = anchor,
                state = wordLookup,
                onDownload = onDownloadWordTranslationModels,
                onRetry = onRetryWordLookup,
                onDismiss = dismissLookup,
            )
        }
    }
    if (directoryOpen && content != null) {
        NovelChapterDirectory(
            detail = content.detail,
            currentChapter = content.chapter,
            onDismiss = { directoryOpen = false },
            onOpenChapter = onOpenChapter,
        )
    }
}

private val EnglishWordPattern = Regex("[A-Za-z]+(?:['’-][A-Za-z]+)*")

@Composable
private fun LookupParagraphText(
    text: String,
    lookupEnabled: Boolean,
    onWordClick: (String, Rect) -> Unit,
    onBlankClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val style = MaterialTheme.typography.bodyLarge.copy(lineHeight = 30.sp)
    if (!lookupEnabled) {
        Text(text = text, style = style, modifier = modifier)
        return
    }
    var textLayout by remember(text) { mutableStateOf<TextLayoutResult?>(null) }
    var textPosition by remember { mutableStateOf(Offset.Zero) }
    val words = remember(text) { EnglishWordPattern.findAll(text).toList() }
    val currentOnWordClick by rememberUpdatedState(onWordClick)
    val currentOnBlankClick by rememberUpdatedState(onBlankClick)
    Text(
        text = text,
        style = style,
        onTextLayout = { textLayout = it },
        modifier = modifier
            .onGloballyPositioned { textPosition = it.positionInWindow() }
            .pointerInput(text) {
                detectTapGestures { tap ->
                    val layout = textLayout ?: return@detectTapGestures
                    val offset = layout.getOffsetForPosition(tap)
                    val word = words.firstOrNull { offset in it.range }
                    if (word == null) {
                        currentOnBlankClick()
                    } else {
                        val bounds = layout.getBoundingBox(word.range.first).translate(textPosition)
                        currentOnWordClick(word.value, bounds)
                    }
                }
            },
    )
}

@Composable
private fun WordLookupPopup(
    anchor: Rect,
    state: WordLookupUiState,
    onDownload: () -> Unit,
    onRetry: () -> Unit,
    onDismiss: () -> Unit,
) {
    val density = LocalDensity.current
    val margin = with(density) { 12.dp.roundToPx() }
    val gap = with(density) { 8.dp.roundToPx() }
    val positionProvider = remember(anchor, margin, gap) {
        WordPopupPositionProvider(anchor, margin, gap)
    }
    Popup(
        popupPositionProvider = positionProvider,
        properties = PopupProperties(focusable = false),
    ) {
        Surface(
            modifier = Modifier.widthIn(max = 320.dp),
            shape = MaterialTheme.shapes.largeIncreased,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)),
            tonalElevation = 2.dp,
            shadowElevation = 8.dp,
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = state.word,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.primary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f))
                when (state) {
                    is WordLookupUiState.Content -> Text(
                        text = state.translation,
                        style = MaterialTheme.typography.bodyLarge,
                    )
                    is WordLookupUiState.Loading -> Row(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        LoadingIndicator(Modifier.size(24.dp))
                        Text(
                            text = stringResource(
                                if (state.downloading) {
                                    R.string.novel_word_model_downloading
                                } else {
                                    R.string.novel_word_translating
                                },
                            ),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                    is WordLookupUiState.DownloadRequired -> {
                        Text(
                            text = stringResource(R.string.novel_word_model_download_notice),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            TextButton(onClick = onDismiss, modifier = Modifier.weight(1f)) {
                                Text(stringResource(R.string.common_cancel))
                            }
                            FilledTonalButton(onClick = onDownload, modifier = Modifier.weight(1f)) {
                                Text(stringResource(R.string.novel_word_model_download))
                            }
                        }
                    }
                    is WordLookupUiState.Error -> {
                        Text(
                            text = state.message.text(),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                        TextButton(onClick = onRetry) {
                            Text(stringResource(R.string.common_retry))
                        }
                    }
                }
            }
        }
    }
}

private class WordPopupPositionProvider(
    private val anchor: Rect,
    private val margin: Int,
    private val gap: Int,
) : PopupPositionProvider {
    override fun calculatePosition(
        anchorBounds: IntRect,
        windowSize: IntSize,
        layoutDirection: LayoutDirection,
        popupContentSize: IntSize,
    ): IntOffset {
        val maxX = (windowSize.width - popupContentSize.width - margin).coerceAtLeast(margin)
        val maxY = (windowSize.height - popupContentSize.height - margin).coerceAtLeast(margin)
        val x = (anchor.center.x.roundToInt() - popupContentSize.width / 2).coerceIn(margin, maxX)
        val above = anchor.top.roundToInt() - popupContentSize.height - gap
        val y = if (above >= margin) {
            above
        } else {
            (anchor.bottom.roundToInt() + gap).coerceIn(margin, maxY)
        }
        return IntOffset(x, y)
    }
}

@Composable
private fun NovelChapterDirectory(
    detail: NovelDetail,
    currentChapter: NovelChapter,
    onDismiss: () -> Unit,
    onOpenChapter: (NovelChapter) -> Unit,
) {
    val currentIndex = detail.chapters.indexOfFirst { it.id == currentChapter.id }
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = currentIndex.coerceAtLeast(0))
    MissuBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 8.dp)) {
            Text(
                text = detail.title,
                style = MaterialTheme.typography.titleLarge,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = stringResource(
                    if (detail.contentUnit == app.missu.data.novel.NovelContentUnit.PAGES) {
                        R.string.novel_pages
                    } else {
                        R.string.novel_chapters
                    },
                    detail.chapters.size,
                ),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(top = 8.dp),
            )
        }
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
                                chapter.title,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                color = if (selected) MaterialTheme.colorScheme.onSecondaryContainer
                                else MaterialTheme.colorScheme.onSurface,
                            )
                        },
                        trailingContent = if (selected) {
                            {
                                Icon(
                                    Icons.Outlined.Check,
                                    contentDescription = stringResource(R.string.comic_current_chapter),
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
private fun NovelChapterEnd(
    current: NovelReaderUiState.Content,
    onOpenChapter: (NovelChapter) -> Unit,
) {
    val switching = current.switchTarget != null && current.switchError == null
    GroupSurface(modifier = Modifier.padding(vertical = 20.dp)) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(18.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(
            text = stringResource(
                if (current.detail.contentUnit == app.missu.data.novel.NovelContentUnit.PAGES) {
                    R.string.novel_page_finished
                } else {
                    R.string.comic_chapter_finished
                },
                current.chapter.title,
            ),
            style = MaterialTheme.typography.titleMedium,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
        )
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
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
                        Text(
                            stringResource(
                                if (current.detail.contentUnit == app.missu.data.novel.NovelContentUnit.PAGES) {
                                    R.string.novel_previous_page
                                } else {
                                    R.string.comic_previous_chapter
                                },
                            ),
                        )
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
                        if (current.detail.contentUnit == app.missu.data.novel.NovelContentUnit.PAGES) {
                            Text(stringResource(R.string.novel_next_page))
                        } else {
                            Text(
                                stringResource(R.string.comic_next_chapter_title, chapter.title),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        }
        current.switchError?.let { message ->
            Text(
                text = message.text(),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            current.switchTarget?.let { chapter ->
                TextButton(onClick = { onOpenChapter(chapter) }) {
                    Text(stringResource(R.string.common_retry))
                }
            }
        }
    }
    }
}
