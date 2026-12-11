@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.comics

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.SwapVert
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.ui.common.text
import app.missu.ui.components.EditorialSectionHeader
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.TonalMetaPill
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.coverRim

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
                    detail = current.detail,
                    chapterDescending = chapterDescending,
                    onToggleChapterOrder = onToggleChapterOrder,
                    onOpenChapter = onOpenChapter,
                )
            }
        }
    }
}

@Composable
private fun ExpandableDetailText(
    text: String,
    stateKey: String,
    collapsedMaxLines: Int,
    style: TextStyle,
    modifier: Modifier = Modifier,
    color: Color = Color.Unspecified,
) {
    var expanded by rememberSaveable(stateKey) { mutableStateOf(false) }
    var overflowing by remember(stateKey) { mutableStateOf(false) }
    val label = stringResource(if (expanded) R.string.detail_collapse else R.string.detail_expand)
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = modifier.fillMaxWidth().then(
            if (overflowing) {
                Modifier.clickable(onClickLabel = label) { expanded = !expanded }
            } else {
                Modifier
            },
        ),
    ) {
        Text(
            text = text,
            style = style,
            color = color,
            maxLines = if (expanded) Int.MAX_VALUE else collapsedMaxLines,
            overflow = TextOverflow.Ellipsis,
            onTextLayout = { result ->
                if (expanded) {
                    if (result.lineCount > collapsedMaxLines) overflowing = true
                } else {
                    overflowing = result.hasVisualOverflow
                }
            },
            modifier = Modifier.weight(1f),
        )
        if (overflowing) {
            Icon(
                imageVector = if (expanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 8.dp).size(20.dp),
            )
        }
    }
}

@Composable
private fun ComicDetailContent(
    detail: ComicDetail,
    chapterDescending: Boolean,
    onToggleChapterOrder: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
) {
    val chapters = if (chapterDescending) detail.chapters.asReversed() else detail.chapters
    val coverShape = MaterialTheme.shapes.medium
    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 36.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(key = "header") {
            Surface(
                shape = MaterialTheme.shapes.extraLarge,
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(Modifier.fillMaxWidth().padding(16.dp)) {
                    ComicCover(
                        image = detail.cover,
                        contentDescription = detail.title,
                        modifier = Modifier
                            .width(108.dp)
                            .height(162.dp)
                            .clip(coverShape)
                            .coverRim(coverShape),
                    )
                    Column(
                        modifier = Modifier.weight(1f).padding(start = 16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        ExpandableDetailText(
                            text = detail.title,
                            stateKey = "${detail.id}:title",
                            collapsedMaxLines = 3,
                            style = MaterialTheme.typography.titleLarge,
                        )
                        if (detail.authors.isNotEmpty()) {
                            ExpandableDetailText(
                                text = detail.authors.joinToString(" / "),
                                stateKey = "${detail.id}:authors",
                                collapsedMaxLines = 2,
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        detail.status?.takeIf { it.isNotBlank() }?.let { status ->
                            TonalMetaPill(
                                text = status,
                                containerColor = MaterialTheme.colorScheme.primaryContainer,
                                contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                            )
                        }
                        if (detail.tags.isNotEmpty()) {
                            ExpandableDetailText(
                                text = detail.tags.joinToString(" · "),
                                stateKey = "${detail.id}:tags",
                                collapsedMaxLines = 2,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
        if (!detail.description.isNullOrBlank()) {
            item(key = "description") {
                Surface(
                    shape = MaterialTheme.shapes.largeIncreased,
                    color = MaterialTheme.colorScheme.surfaceContainer,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        detail.description.orEmpty(),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(18.dp),
                    )
                }
            }
        }
        if (detail.chapters.isNotEmpty()) {
            item(key = "read") {
                Button(
                    onClick = { onOpenChapter(detail.chapters.first()) },
                    shapes = ButtonDefaults.shapesFor(48.dp),
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                ) {
                    Icon(
                        imageVector = Icons.Outlined.MenuBook,
                        contentDescription = null,
                        modifier = Modifier.size(20.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(stringResource(R.string.comic_start_reading))
                }
            }
            item(key = "chapter-title") {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    EditorialSectionHeader(
                        title = stringResource(R.string.comic_chapters, detail.chapters.size),
                        modifier = Modifier.weight(1f),
                    )
                    FilledTonalButton(
                        onClick = onToggleChapterOrder,
                        shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                    ) {
                        Icon(
                            Icons.Outlined.SwapVert,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            stringResource(
                                if (chapterDescending) R.string.comic_order_descending else R.string.comic_order_ascending,
                            ),
                        )
                    }
                }
            }
            itemsIndexed(chapters, key = { _, chapter -> chapter.id }) { index, chapter ->
                val number = if (chapterDescending) detail.chapters.size - index else index + 1
                Surface(
                    onClick = { onOpenChapter(chapter) },
                    shape = MaterialTheme.shapes.large,
                    color = MaterialTheme.colorScheme.surfaceContainer,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = number.toString().padStart(2, '0'),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = chapter.title,
                            style = MaterialTheme.typography.bodyLarge,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }
            }
        } else {
            item(key = "empty") {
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
