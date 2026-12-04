@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.novels

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.FormatListBulleted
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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.missu.R
import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelDetail
import app.missu.ui.common.text
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.TooltipIconButton
import kotlinx.coroutines.flow.distinctUntilChanged

@Composable
fun NovelReaderScreen(
    title: String,
    state: NovelReaderUiState,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (NovelChapter) -> Unit,
    onChapterChange: (NovelDetail, NovelChapter, Int) -> Unit,
    onParagraphChange: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    var directoryOpen by remember { mutableStateOf(false) }
    val content = state as? NovelReaderUiState.Content
    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = content?.chapter?.title ?: title,
            onBack = onBack,
            actions = {
                if (content != null) {
                    TooltipIconButton(
                        icon = if (isFavorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = stringResource(
                            if (isFavorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                        ),
                        onClick = onToggleFavorite,
                    )
                    TooltipIconButton(
                        icon = Icons.Outlined.FormatListBulleted,
                        contentDescription = stringResource(R.string.comic_chapter_directory),
                        onClick = { directoryOpen = true },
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
                        if (current.chapter.id.isNotEmpty()) {
                            onChapterChange(current.detail, current.chapter, current.initialParagraph)
                        }
                    }
                    LaunchedEffect(listState) {
                        snapshotFlow { listState.firstVisibleItemIndex }
                            .distinctUntilChanged()
                            .collect { index -> onParagraphChange((index - 1).coerceIn(0, lastParagraph)) }
                    }
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 24.dp),
                    ) {
                        item(key = "title") {
                            Text(
                                text = current.content.title.ifBlank { current.chapter.title },
                                style = MaterialTheme.typography.headlineSmall,
                                modifier = Modifier.padding(top = 16.dp, bottom = 24.dp),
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
                            Text(
                                text = paragraph,
                                style = MaterialTheme.typography.bodyLarge.copy(lineHeight = 30.sp),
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
    if (directoryOpen && content != null) {
        NovelChapterDirectory(
            detail = content.detail,
            currentChapter = content.chapter,
            onDismiss = { directoryOpen = false },
            onOpenChapter = onOpenChapter,
        )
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
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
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
