package app.missu.ui.literature

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.List
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.missu.R
import app.missu.data.literature.LiteraryKind
import app.missu.data.literature.LiteraryWork
import app.missu.data.literature.LiteraryWorkSummary
import app.missu.data.literature.LiteratureFilter
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.text
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.EditorialSectionHeader
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadMoreFooter
import app.missu.ui.components.LoadMoreOnScroll
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.ReadingProgressBar
import app.missu.ui.components.ScrollableCategoryHost
import app.missu.ui.components.TonalMetaPill
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.adaptiveLiteratureColumns
import app.missu.ui.components.pressScale
import kotlinx.coroutines.launch

@Composable
fun LiteratureList(
    state: LiteratureUiState,
    favorites: Set<String>,
    onToggleFavorite: (String) -> Unit,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
    onOpen: (String) -> Unit,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
    contentTopInset: androidx.compose.ui.unit.Dp = 0.dp,
    topHeader: (@Composable () -> Unit)? = null,
    selectedWorkId: String? = null,
    forceSingleColumn: Boolean = false,
) {
    val scrollOffsetPx = remember { mutableFloatStateOf(0f) }
    val baseTop = contentTopInset + 12.dp
    val horizontalPad = if (forceSingleColumn) 16.dp else LocalAdaptiveLayout.current.horizontalPadding
    ScrollableCategoryHost(
        hasHeader = topHeader != null,
        topInset = baseTop,
        scrollOffsetPx = { scrollOffsetPx.floatValue },
        header = { topHeader?.invoke() },
        modifier = modifier,
        horizontalPadding = horizontalPad,
    ) { extraTop ->
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                LiteratureUiState.Loading -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    LoadingHint()
                }
                is LiteratureUiState.Error -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    ErrorHint(current.message.text(), onRetry)
                }
                is LiteratureUiState.Content -> LiteratureContent(
                    state = current,
                    favorites = favorites,
                    onToggleFavorite = onToggleFavorite,
                    onLoadMore = onLoadMore,
                    onOpen = onOpen,
                    scrollToTopSignal = scrollToTopSignal,
                    contentTopInset = baseTop + extraTop,
                    onScrollOffsetChange = { scrollOffsetPx.floatValue = it },
                    selectedWorkId = selectedWorkId,
                    forceSingleColumn = forceSingleColumn,
                )
            }
        }
    }
}

@Composable
private fun LiteratureContent(
    state: LiteratureUiState.Content,
    favorites: Set<String>,
    onToggleFavorite: (String) -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (String) -> Unit,
    scrollToTopSignal: Int,
    contentTopInset: androidx.compose.ui.unit.Dp,
    onScrollOffsetChange: (Float) -> Unit,
    selectedWorkId: String?,
    forceSingleColumn: Boolean,
) {
    val focusManager = LocalFocusManager.current
    val gridState = rememberLazyGridState()
    val adaptive = LocalAdaptiveLayout.current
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
        }.collect(onScrollOffsetChange)
    }
    LaunchedEffect(gridState.isScrollInProgress) {
        if (gridState.isScrollInProgress) focusManager.clearFocus()
    }
    LoadMoreOnScroll(
        state = gridState,
        enabled = state.nextOffset != null && state.more == LoadMoreState.Idle,
        onLoadMore = onLoadMore,
    )
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val columns = if (forceSingleColumn) 1 else adaptiveLiteratureColumns(maxWidth)
        val horizontalPad = if (forceSingleColumn) 16.dp else adaptive.horizontalPadding
        LazyVerticalGrid(
            state = gridState,
            columns = GridCells.Fixed(columns),
            modifier = Modifier.fillMaxSize().pointerInput(Unit) {
                detectTapGestures { focusManager.clearFocus() }
            },
            contentPadding = PaddingValues(
                start = horizontalPad,
                end = horizontalPad,
                top = contentTopInset,
                bottom = LocalFloatingNavigationBarInset.current + 16.dp,
            ),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (state.works.isEmpty()) {
                item(span = { GridItemSpan(maxLineSpan) }) {
                    EmptyHint(
                        icon = Icons.Outlined.MenuBook,
                        title = stringResource(R.string.literature_empty_title),
                        subtitle = stringResource(R.string.literature_empty_subtitle),
                    )
                }
            } else {
                items(state.works, key = { it.id }) { work ->
                    LiteratureCard(
                        work = work,
                        favorite = work.id in favorites,
                        selected = selectedWorkId == work.id,
                        onToggleFavorite = {
                            focusManager.clearFocus()
                            onToggleFavorite(work.id)
                        },
                        onClick = {
                            focusManager.clearFocus()
                            onOpen(work.id)
                        },
                    )
                }
                item(span = { GridItemSpan(maxLineSpan) }) {
                    LoadMoreFooter(
                        nextPage = state.nextOffset,
                        state = state.more,
                        onRetry = onLoadMore,
                    )
                }
            }
        }
    }
}

@Composable
internal fun LiteratureCard(
    work: LiteraryWorkSummary,
    favorite: Boolean,
    onToggleFavorite: () -> Unit,
    onClick: () -> Unit,
    selected: Boolean = false,
) {
    val locale = literatureLocale()
    val interactionSource = remember { MutableInteractionSource() }
    val titleColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }
    val secondaryColor = if (selected) {
        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Surface(
        onClick = onClick,
        interactionSource = interactionSource,
        shape = MaterialTheme.shapes.largeIncreased,
        color = if (selected) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainer
        },
        border = if (selected) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
        modifier = Modifier.fillMaxWidth().pressScale(interactionSource),
    ) {
        Row(
            modifier = Modifier.padding(start = 18.dp, top = 16.dp, bottom = 16.dp, end = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TonalMetaPill(
                        text = stringResource(work.kind.labelRes()),
                        containerColor = if (selected) {
                            MaterialTheme.colorScheme.surfaceContainerHigh
                        } else {
                            MaterialTheme.colorScheme.secondaryContainer
                        },
                        contentColor = if (selected) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            MaterialTheme.colorScheme.onSecondaryContainer
                        },
                    )
                    if (work.theme(locale).isNotEmpty()) {
                        Text(
                            text = work.theme(locale),
                            style = MaterialTheme.typography.labelSmall,
                            color = secondaryColor,
                        )
                    }
                }
                Text(
                    text = work.title,
                    style = MaterialTheme.typography.titleLarge,
                    color = titleColor,
                )
                Text(
                    text = work.author,
                    style = MaterialTheme.typography.bodySmall,
                    color = secondaryColor,
                )
            }
            FavoriteButton(favorite = favorite, onClick = onToggleFavorite)
        }
    }
}

@Composable
fun LiteratureScreen(
    work: LiteraryWork,
    favorite: Boolean,
    onToggleFavorite: () -> Unit,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val locale = literatureLocale()
    val listState = rememberLazyListState()
    val coroutineScope = rememberCoroutineScope()
    var contentsOpen by rememberSaveable { mutableStateOf(false) }
    val progress by remember {
        derivedStateOf {
            val total = listState.layoutInfo.totalItemsCount
            val lastVisible = listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
            if (total <= 1) 0f else (lastVisible.toFloat() / (total - 1).toFloat()).coerceIn(0f, 1f)
        }
    }
    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = work.title,
            onBack = onBack,
            actions = {
                if (work.chapters.size > 1) {
                    TooltipIconButton(
                        icon = Icons.Outlined.List,
                        contentDescription = stringResource(R.string.literature_chapters),
                        onClick = { contentsOpen = true },
                    )
                }
                FavoriteButton(favorite = favorite, onClick = onToggleFavorite)
            },
        )
        ReadingProgressBar(progress = progress)
        BoxWithConstraints(Modifier.weight(1f).fillMaxWidth()) {
            val horizontalPad = adaptiveHorizontalPadding(maxWidth, AdaptiveWidths.ReadableMaxWidth, 18.dp)
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = horizontalPad, end = horizontalPad, top = 14.dp, bottom = 48.dp),
                verticalArrangement = Arrangement.spacedBy(22.dp),
            ) {
            item(key = "work-hero") {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        TonalMetaPill(
                            text = stringResource(work.kind.labelRes()),
                            containerColor = MaterialTheme.colorScheme.secondaryContainer,
                            contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                        if (work.theme(locale).isNotEmpty()) {
                            TonalMetaPill(
                                text = work.theme(locale),
                                containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
                                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Text(
                        text = work.author,
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    if (work.text.isNotBlank()) {
                        Surface(
                            modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                            shape = MaterialTheme.shapes.extraLarge,
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                        ) {
                            Text(
                                text = work.text,
                                style = MaterialTheme.typography.bodyLarge.copy(lineHeight = 32.sp),
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.padding(horizontal = 22.dp, vertical = 22.dp),
                            )
                        }
                    }
                }
            }
            items(work.chapters, key = { it.id }) { chapter ->
                LiteratureSection(title = chapter.title, body = chapter.text)
            }
            if (work.notes(locale).isEmpty() && work.translation(locale).isEmpty() && work.appreciation(locale).isEmpty()) {
                item {
                    Text(
                        text = stringResource(R.string.literature_content_pending),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 4.dp),
                    )
                }
            }
            if (work.notes(locale).isNotEmpty()) {
                item {
                    LiteratureSection(title = stringResource(R.string.poetry_notes)) {
                        Surface(
                            shape = MaterialTheme.shapes.largeIncreased,
                            color = MaterialTheme.colorScheme.surfaceContainer,
                        ) {
                            Column(
                                modifier = Modifier.padding(18.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                work.notes(locale).forEach { note ->
                                    Text(
                                        text = note,
                                        style = MaterialTheme.typography.bodyMedium,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                }
            }
            if (work.translation(locale).isNotEmpty()) {
                item {
                    LiteratureSection(
                        title = stringResource(R.string.poetry_translation),
                        body = work.translation(locale),
                    )
                }
            }
            if (work.appreciation(locale).isNotEmpty()) {
                item {
                    LiteratureSection(
                        title = stringResource(R.string.poetry_appreciation),
                        body = work.appreciation(locale),
                    )
                }
            }
        }
        }
    }
    if (contentsOpen) {
        MissuBottomSheet(onDismissRequest = { contentsOpen = false }) {
            Text(
                text = stringResource(R.string.literature_chapters),
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.padding(horizontal = 24.dp, vertical = 12.dp),
            )
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 560.dp),
                contentPadding = PaddingValues(bottom = 24.dp),
            ) {
                itemsIndexed(work.chapters, key = { _, chapter -> chapter.id }) { index, chapter ->
                    ListItem(
                        headlineContent = { Text(chapter.title) },
                        modifier = Modifier.clickable {
                            contentsOpen = false
                            coroutineScope.launch { listState.scrollToItem(index + 1) }
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun FavoriteButton(favorite: Boolean, onClick: () -> Unit) {
    TooltipIconButton(
        icon = if (favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
        contentDescription = stringResource(
            if (favorite) R.string.literature_favorite_remove else R.string.literature_favorite_add,
        ),
        onClick = onClick,
        tint = if (favorite) MaterialTheme.colorScheme.primary else null,
    )
}

@Composable
private fun LiteratureSection(
    title: String,
    body: String? = null,
    content: @Composable () -> Unit = {},
) {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        EditorialSectionHeader(title = title)
        body?.let {
            Text(
                text = it,
                style = MaterialTheme.typography.bodyLarge.copy(lineHeight = 29.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        content()
    }
}

@Composable
private fun literatureLocale(): String {
    val locale = LocalConfiguration.current.locales[0]
    return when {
        locale.language == "zh" && locale.script.equals("Hant", ignoreCase = true) -> "zh-Hant"
        locale.language == "zh" -> "zh"
        locale.language == "ja" -> "ja"
        else -> "en"
    }
}

internal fun LiteraryKind.labelRes(): Int = when (this) {
    LiteraryKind.POEM -> R.string.literature_kind_poem
    LiteraryKind.CI -> R.string.literature_kind_ci
    LiteraryKind.QU -> R.string.literature_kind_qu
    LiteraryKind.PROSE -> R.string.literature_kind_prose
    LiteraryKind.BOOK -> R.string.literature_kind_book
}

internal fun LiteratureFilter.labelRes(): Int = when (this) {
    LiteratureFilter.ALL -> R.string.literature_filter_all
    LiteratureFilter.POEM -> R.string.literature_kind_poem
    LiteratureFilter.CI -> R.string.literature_kind_ci
    LiteratureFilter.QU -> R.string.literature_kind_qu
    LiteratureFilter.PROSE -> R.string.literature_kind_prose
    LiteratureFilter.BOOK -> R.string.literature_kind_book
    LiteratureFilter.FAVORITES -> R.string.literature_filter_favorites
}
