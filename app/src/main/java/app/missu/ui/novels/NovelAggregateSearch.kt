@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.novels

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.novel.NovelFilterGroup
import app.missu.data.novel.NovelSource
import app.missu.ui.common.text
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalAdditionalContentInset
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.adaptivePosterColumns
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.searchGlassSource

@Composable
fun NovelAggregateResults(
    states: Map<NovelSource, NovelListUiState>,
    scrollToTopSignal: Int,
    onOpen: (NovelSource, String) -> Unit,
    onViewAll: (NovelSource) -> Unit,
    onRetry: (NovelSource) -> Unit,
) {
    val preferredColumns = LocalNovelGridColumns.current.coerceIn(1, 3)
    val isEditorial = preferredColumns == 1
    val gridState = rememberLazyGridState()
    LaunchedEffect(scrollToTopSignal) {
        if (scrollToTopSignal > 0) gridState.animateScrollToItem(0)
    }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val adaptive = LocalAdaptiveLayout.current
        val columns = adaptivePosterColumns(maxWidth, preferredColumns)
        LazyVerticalGrid(
            state = gridState,
            modifier = Modifier.fillMaxSize().searchGlassSource(),
            columns = GridCells.Fixed(columns),
            contentPadding = PaddingValues(
                start = adaptive.horizontalPadding,
                end = adaptive.horizontalPadding,
                top = LocalSearchBarInset.current + 12.dp,
                bottom = LocalFloatingNavigationBarInset.current + 24.dp,
            ),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(if (isEditorial) 12.dp else 16.dp),
        ) {
            NovelSource.entries.filter { it.supportsSearch }.forEach { source ->
                val state = states[source] ?: NovelListUiState.Loading
                item(key = "header-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                    Row(
                        Modifier.fillMaxWidth().padding(top = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = source.displayName,
                            style = MaterialTheme.typography.titleMedium,
                            modifier = Modifier.weight(1f),
                        )
                        if (state is NovelListUiState.Content) {
                            TextButton(onClick = { onViewAll(source) }) {
                                Text(stringResource(R.string.comic_search_view_all))
                            }
                        }
                    }
                }
                when (state) {
                    NovelListUiState.Loading -> item(key = "loading-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                        Box(Modifier.fillMaxWidth().height(72.dp), contentAlignment = Alignment.Center) {
                            LoadingIndicator(Modifier.size(36.dp))
                        }
                    }
                    NovelListUiState.Empty -> item(key = "empty-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                        Text(
                            text = stringResource(R.string.novel_empty),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    is NovelListUiState.Error -> item(key = "error-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = state.message.text(),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.error,
                                modifier = Modifier.weight(1f),
                            )
                            TextButton(onClick = { onRetry(source) }) {
                                Text(stringResource(R.string.common_retry))
                            }
                        }
                    }
                    is NovelListUiState.Content -> items(
                        items = state.items.take(columns.coerceAtLeast(2)),
                        key = { "${source.id}:${it.id}" },
                    ) { novel ->
                        if (isEditorial) {
                            NovelEditorialCard(novel, onClick = { onOpen(source, novel.id) })
                        } else {
                            NovelGridCard(novel, onClick = { onOpen(source, novel.id) })
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun BoxScope.NovelSearchToolbar(
    sources: List<NovelSource>,
    source: NovelSource,
    scope: NovelSearchScope,
    filters: List<NovelFilterGroup>,
    onSourceChange: (NovelSource) -> Unit,
    onScopeChange: (NovelSearchScope) -> Unit,
    onFilterChange: (String, String) -> Unit,
    searchAction: @Composable () -> Unit,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    FloatingPageHeader(
        statusTop = statusTop,
        extraScrimHeight = LocalAdditionalContentInset.current,
        titleSlot = {
            LiquidGlassIsland { searchAction() }
            Spacer(Modifier.width(10.dp))
            Row(
                Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (scope == NovelSearchScope.CURRENT) {
                    VideoOptionMenu(
                        text = source.displayName,
                        options = sources,
                        selected = source,
                        onSelect = onSourceChange,
                        optionLabel = { it.displayName },
                        titleStyle = true,
                    )
                }
                VideoOptionMenu(
                    text = stringResource(scope.labelRes),
                    options = NovelSearchScope.entries,
                    selected = scope,
                    onSelect = onScopeChange,
                    optionLabel = { stringResource(it.labelRes) },
                    titleStyle = scope != NovelSearchScope.CURRENT,
                )
            }
        },
        actions = if (scope == NovelSearchScope.CURRENT && filters.isNotEmpty()) {
            {
                LiquidGlassIsland {
                    ToolbarOptionsButton { _ ->
                        ToolbarOptionsSheet {
                            filters.forEach { group ->
                                ToolbarRadioGroup(
                                    title = group.title,
                                    options = group.options,
                                    selected = group.options.firstOrNull { it.id == group.selected },
                                    onSelect = { value -> value?.let { onFilterChange(group.id, it.id) } },
                                    optionLabel = { it.title },
                                )
                            }
                        }
                    }
                }
            }
        } else {
            null
        },
    )
}

private val NovelSearchScope.labelRes: Int
    get() = when (this) {
        NovelSearchScope.CURRENT -> R.string.comic_search_current_source
        NovelSearchScope.ALL -> R.string.comic_search_all_sources
    }
