@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.comics

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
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
import app.missu.data.comic.ComicFeed
import app.missu.data.comic.ComicFilterGroup
import app.missu.data.comic.ComicSource
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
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
import app.missu.ui.search.RecentSearches
import app.missu.ui.search.SearchHostShell
import app.missu.ui.search.searchGlassSource

@Composable
fun ComicNavigationScreen(
    source: ComicSource,
    feed: ComicFeed,
    browseFilters: List<ComicFilterGroup>,
    state: ComicListUiState,
    searchState: ComicListUiState,
    aggregateSearchState: Map<ComicSource, ComicListUiState>,
    searchScope: ComicSearchScope,
    keyword: String,
    recent: List<String>,
    onSourceChange: (ComicSource) -> Unit,
    onFeedChange: (ComicFeed) -> Unit,
    onBrowseFilterChange: (String, String) -> Unit,
    onLoad: () -> Unit,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
    onSearch: (String) -> Unit,
    onClearSearch: () -> Unit,
    onClearSearchHistory: () -> Unit,
    onSearchScopeChange: (ComicSearchScope) -> Unit,
    onOpenSourceSearch: (ComicSource) -> Unit,
    onRetrySourceSearch: (ComicSource) -> Unit,
    onSearchLoadMore: () -> Unit,
    onOpen: (ComicSource, String) -> Unit,
    libraryAction: @Composable () -> Unit,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
) {
    LaunchedEffect(source, feed) { onLoad() }
    SearchHostShell(
        searching = keyword.isNotBlank(),
        onSearch = onSearch,
        onClear = onClearSearch,
        modifier = modifier,
        initialKeyword = keyword,
        placeholder = stringResource(R.string.comic_search_placeholder),
        inlineTrigger = true,
        idleContent = { pick ->
            RecentSearches(
                keywords = recent,
                onPick = pick,
                onClear = onClearSearchHistory,
            )
        },
    ) { searchAction ->
        if (keyword.isBlank()) {
            ComicBrowseContent(
                scrollToTopSignal = scrollToTopSignal,
                source = source,
                feed = feed,
                filters = browseFilters,
                state = state,
                onSourceChange = onSourceChange,
                onFeedChange = onFeedChange,
                onFilterChange = onBrowseFilterChange,
                onRetry = onRetry,
                onLoadMore = onLoadMore,
                onOpen = onOpen,
                libraryAction = libraryAction,
                searchAction = searchAction,
                onColumnsChange = onColumnsChange,
                onBack = onBack,
            )
        } else {
            ComicSearchResults(
                scrollToTopSignal = scrollToTopSignal,
                source = source,
                state = searchState,
                aggregateState = aggregateSearchState,
                scope = searchScope,
                keyword = keyword,
                onSourceChange = onSourceChange,
                onScopeChange = onSearchScopeChange,
                onOpenSourceSearch = onOpenSourceSearch,
                onRetrySourceSearch = onRetrySourceSearch,
                onRetry = onSearch,
                onLoadMore = onSearchLoadMore,
                onOpen = onOpen,
                searchAction = searchAction,
            )
        }
    }
}

@Composable
private fun ComicBrowseContent(
    scrollToTopSignal: Int,
    source: ComicSource,
    feed: ComicFeed,
    filters: List<ComicFilterGroup>,
    state: ComicListUiState,
    onSourceChange: (ComicSource) -> Unit,
    onFeedChange: (ComicFeed) -> Unit,
    onFilterChange: (String, String) -> Unit,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (ComicSource, String) -> Unit,
    libraryAction: @Composable () -> Unit,
    searchAction: @Composable () -> Unit,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
) {
    val primaryFilter = filters.firstOrNull { it.primary } ?: filters.firstOrNull()
    val secondaryFilters = if (primaryFilter != null) {
        filters.filterNot { it.id == primaryFilter.id }
    } else {
        filters
    }
    Box(Modifier.fillMaxSize()) {
        ComicListBody(
            state = state,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = { onOpen(source, it.id) },
            modifier = Modifier.searchGlassSource(),
            contentTopInset = LocalSearchBarInset.current,
            scrollToTopSignal = scrollToTopSignal,
            topHeader = primaryFilter?.takeIf { it.options.size > 1 }?.let { group ->
                {
                    CategoryFilterBar(
                        items = group.options.map { CategoryBarItem(it.id, it.title) },
                        selectedId = group.selected,
                        onSelect = { optionId -> onFilterChange(group.id, optionId) },
                    )
                }
            },
        )
        ComicToolbar(
            source = source,
            feed = feed,
            filters = secondaryFilters,
            onSourceChange = onSourceChange,
            onFeedChange = onFeedChange,
            onFilterChange = onFilterChange,
            libraryAction = libraryAction,
            searchAction = searchAction,
            onColumnsChange = onColumnsChange,
            onBack = onBack,
        )
    }
}

@Composable
private fun ComicSearchResults(
    scrollToTopSignal: Int,
    source: ComicSource,
    state: ComicListUiState,
    aggregateState: Map<ComicSource, ComicListUiState>,
    scope: ComicSearchScope,
    keyword: String,
    onSourceChange: (ComicSource) -> Unit,
    onScopeChange: (ComicSearchScope) -> Unit,
    onOpenSourceSearch: (ComicSource) -> Unit,
    onRetrySourceSearch: (ComicSource) -> Unit,
    onRetry: (String) -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (ComicSource, String) -> Unit,
    searchAction: @Composable () -> Unit,
) {
    Box(Modifier.fillMaxSize()) {
        if (scope == ComicSearchScope.ALL) {
            ComicAggregateResults(
                states = aggregateState,
                scrollToTopSignal = scrollToTopSignal,
                onOpen = onOpen,
                onViewAll = onOpenSourceSearch,
                onRetry = onRetrySourceSearch,
            )
        } else {
            ComicListBody(
                state = state,
                onRetry = { onRetry(keyword) },
                onLoadMore = onLoadMore,
                onOpen = { onOpen(source, it.id) },
                modifier = Modifier.searchGlassSource(),
                contentTopInset = LocalSearchBarInset.current,
                scrollToTopSignal = scrollToTopSignal,
            )
        }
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
                    if (scope == ComicSearchScope.CURRENT) {
                        VideoOptionMenu(
                            text = source.displayName,
                            options = ComicSource.entries,
                            selected = source,
                            onSelect = onSourceChange,
                            optionLabel = { it.displayName },
                            titleStyle = true,
                        )
                    }
                    VideoOptionMenu(
                        text = stringResource(scope.labelRes),
                        options = ComicSearchScope.entries,
                        selected = scope,
                        onSelect = onScopeChange,
                        optionLabel = { stringResource(it.labelRes) },
                        titleStyle = scope != ComicSearchScope.CURRENT,
                    )
                }
            },
        )
    }
}

@Composable
private fun ComicAggregateResults(
    states: Map<ComicSource, ComicListUiState>,
    scrollToTopSignal: Int,
    onOpen: (ComicSource, String) -> Unit,
    onViewAll: (ComicSource) -> Unit,
    onRetry: (ComicSource) -> Unit,
) {
    val preferredColumns = LocalComicGridColumns.current.coerceIn(1, 3)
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
            ComicSource.entries.forEach { source ->
                val state = states[source] ?: ComicListUiState.Loading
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
                        if (state is ComicListUiState.Content) {
                            TextButton(onClick = { onViewAll(source) }) {
                                Text(stringResource(R.string.comic_search_view_all))
                            }
                        }
                    }
                }
                when (state) {
                    ComicListUiState.Loading -> item(key = "loading-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                        Box(Modifier.fillMaxWidth().height(72.dp), contentAlignment = Alignment.Center) {
                            LoadingIndicator(Modifier.size(36.dp))
                        }
                    }
                    ComicListUiState.Empty -> item(key = "empty-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
                        Text(
                            text = stringResource(R.string.comic_empty),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    is ComicListUiState.Error -> item(key = "error-${source.id}", span = { GridItemSpan(maxLineSpan) }) {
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
                    is ComicListUiState.Content -> items(
                        items = state.items.take(columns.coerceAtLeast(2)),
                        key = { "${source.id}:${it.id}" },
                    ) { comic ->
                        if (isEditorial) {
                            ComicEditorialCard(comic, onClick = { onOpen(source, comic.id) })
                        } else {
                            ComicGridCard(comic, onClick = { onOpen(source, comic.id) })
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun BoxScope.ComicToolbar(
    source: ComicSource,
    feed: ComicFeed?,
    filters: List<ComicFilterGroup>,
    onSourceChange: (ComicSource) -> Unit,
    onFeedChange: (ComicFeed) -> Unit,
    onFilterChange: (String, String) -> Unit,
    libraryAction: @Composable () -> Unit,
    searchAction: @Composable () -> Unit,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val currentColumns = LocalComicGridColumns.current
    FloatingPageHeader(
        statusTop = statusTop,
        extraScrimHeight = LocalAdditionalContentInset.current,
        onBack = onBack,
        titleSlot = {
            VideoOptionMenu(
                text = source.displayName,
                options = ComicSource.entries,
                selected = source,
                onSelect = onSourceChange,
                optionLabel = { it.displayName },
                titleStyle = true,
            )
        },
        actions = {
            LiquidGlassIsland { searchAction() }
            LiquidGlassIsland {
                Row {
                    val hasOptions = (feed != null && source.supportsLatest) || filters.isNotEmpty() || onColumnsChange != null
                    if (hasOptions) {
                        ToolbarOptionsButton { dismiss ->
                            ToolbarOptionsSheet {
                                if (feed != null && source.supportsLatest) {
                                    ToolbarRadioGroup(
                                        title = stringResource(R.string.comic_feed_title),
                                        options = ComicFeed.entries,
                                        selected = feed,
                                        onSelect = { value ->
                                            value?.let(onFeedChange)
                                            dismiss()
                                        },
                                        optionLabel = {
                                            stringResource(if (it == ComicFeed.POPULAR) R.string.comic_popular else R.string.comic_latest)
                                        },
                                    )
                                }
                                filters.forEach { group ->
                                    ToolbarRadioGroup(
                                        title = group.title,
                                        options = group.options,
                                        selected = group.options.firstOrNull { it.id == group.selected },
                                        onSelect = { value ->
                                            value?.let { onFilterChange(group.id, it.id) }
                                            dismiss()
                                        },
                                        optionLabel = { it.title },
                                    )
                                }
                                if (onColumnsChange != null) {
                                    ToolbarRadioGroup(
                                        title = stringResource(R.string.settings_comic_columns),
                                        options = listOf(1, 2, 3),
                                        selected = currentColumns,
                                        onSelect = { value ->
                                            value?.let(onColumnsChange)
                                            dismiss()
                                        },
                                        optionLabel = { value ->
                                            stringResource(
                                                when (value) {
                                                    1 -> R.string.settings_reader_layout_editorial
                                                    2 -> R.string.settings_comic_columns_double
                                                    else -> R.string.settings_comic_columns_triple
                                                },
                                            )
                                        },
                                    )
                                }
                            }
                        }
                    }
                    libraryAction()
                }
            }
        },
    )
}

private val ComicSearchScope.labelRes: Int
    get() = when (this) {
        ComicSearchScope.CURRENT -> R.string.comic_search_current_source
        ComicSearchScope.ALL -> R.string.comic_search_all_sources
    }
