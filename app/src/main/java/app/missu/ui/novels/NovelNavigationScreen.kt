package app.missu.ui.novels

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBars
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import app.missu.R
import app.missu.data.novel.NovelFeed
import app.missu.data.novel.NovelFilterGroup
import app.missu.data.novel.NovelSource
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.components.LocalAdditionalContentInset
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.search.InlineSearchBlock
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.RecentSearches
import app.missu.ui.search.SearchHostShell
import app.missu.ui.search.searchGlassSource

@Composable
fun NovelNavigationScreen(
    sources: List<NovelSource>,
    source: NovelSource,
    feed: NovelFeed,
    state: NovelListUiState,
    searchState: NovelListUiState,
    aggregateSearchState: Map<NovelSource, NovelListUiState>,
    searchScope: NovelSearchScope,
    keyword: String,
    recent: List<String>,
    browseFilters: List<NovelFilterGroup>,
    searchFilters: List<NovelFilterGroup>,
    onBrowseFilterChange: (String, String) -> Unit,
    onSearchFilterChange: (String, String) -> Unit,
    onSourceChange: (NovelSource) -> Unit,
    onFeedChange: (NovelFeed) -> Unit,
    onLoad: () -> Unit,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
    onSearch: (String) -> Unit,
    onClearSearch: () -> Unit,
    onClearSearchHistory: () -> Unit,
    onSearchScopeChange: (NovelSearchScope) -> Unit,
    onOpenSourceSearch: (NovelSource) -> Unit,
    onRetrySourceSearch: (NovelSource) -> Unit,
    onSearchLoadMore: () -> Unit,
    onOpen: (NovelSource, String) -> Unit,
    libraryAction: @Composable () -> Unit,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
) {
    LaunchedEffect(source, feed) { onLoad() }
    if (source.supportsSearch) {
        SearchHostShell(
            searching = keyword.isNotBlank(),
            onSearch = onSearch,
            onClear = onClearSearch,
            modifier = modifier,
            initialKeyword = keyword,
            placeholder = stringResource(R.string.novel_search_placeholder),
            inlineTrigger = true,
            idleContent = { pick ->
                RecentSearches(keywords = recent, onPick = pick, onClear = onClearSearchHistory)
            },
        ) { searchAction ->
            if (keyword.isBlank()) {
                NovelBrowseContent(
                    scrollToTopSignal = scrollToTopSignal,
                    sources = sources,
                    source = source,
                    feed = feed,
                    state = state,
                    filters = browseFilters,
                    onFilterChange = onBrowseFilterChange,
                    onSourceChange = onSourceChange,
                    onFeedChange = onFeedChange,
                    onRetry = onRetry,
                    onLoadMore = onLoadMore,
                    onOpen = onOpen,
                    libraryAction = libraryAction,
                    searchAction = searchAction,
                    onColumnsChange = onColumnsChange,
                    onBack = onBack,
                )
            } else {
                Box(Modifier.fillMaxSize()) {
                    if (searchScope == NovelSearchScope.ALL) {
                        NovelAggregateResults(
                            states = aggregateSearchState,
                            scrollToTopSignal = scrollToTopSignal,
                            onOpen = onOpen,
                            onViewAll = onOpenSourceSearch,
                            onRetry = onRetrySourceSearch,
                        )
                    } else {
                        NovelListBody(
                            state = searchState,
                            onRetry = { onSearch(keyword) },
                            onLoadMore = onSearchLoadMore,
                            onOpen = { onOpen(source, it.id) },
                            modifier = Modifier.searchGlassSource(),
                            contentTopInset = LocalSearchBarInset.current,
                            scrollToTopSignal = scrollToTopSignal,
                        )
                    }
                    NovelSearchToolbar(
                        sources = sources,
                        source = source,
                        scope = searchScope,
                        filters = searchFilters,
                        onSourceChange = onSourceChange,
                        onScopeChange = onSearchScopeChange,
                        onFilterChange = onSearchFilterChange,
                        searchAction = searchAction,
                    )
                }
            }
        }
    } else {
        NovelBrowseContent(
            scrollToTopSignal = scrollToTopSignal,
            sources = sources,
            source = source,
            feed = feed,
            state = state,
            filters = browseFilters,
            onFilterChange = onBrowseFilterChange,
            onSourceChange = onSourceChange,
            onFeedChange = onFeedChange,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = onOpen,
            libraryAction = libraryAction,
            searchAction = null,
            onColumnsChange = onColumnsChange,
            onBack = onBack,
            modifier = modifier,
        )
    }
}

@Composable
private fun NovelBrowseContent(
    scrollToTopSignal: Int,
    sources: List<NovelSource>,
    source: NovelSource,
    feed: NovelFeed,
    state: NovelListUiState,
    filters: List<NovelFilterGroup>,
    onFilterChange: (String, String) -> Unit,
    onSourceChange: (NovelSource) -> Unit,
    onFeedChange: (NovelFeed) -> Unit,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (NovelSource, String) -> Unit,
    libraryAction: @Composable () -> Unit,
    searchAction: (@Composable () -> Unit)?,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val primaryFilter = filters.firstOrNull { it.id == "category" } ?: filters.firstOrNull()
    val secondaryFilters = if (primaryFilter != null) {
        filters.filterNot { it.id == primaryFilter.id }
    } else {
        filters
    }
    Box(modifier.fillMaxSize()) {
        NovelListBody(
            state = state,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = { onOpen(source, it.id) },
            modifier = Modifier.searchGlassSource(),
            contentTopInset = if (searchAction == null) {
                WindowInsets.statusBars.asPaddingValues().calculateTopPadding() +
                    LocalAdditionalContentInset.current + InlineSearchBlock
            } else {
                LocalSearchBarInset.current
            },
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
        NovelToolbar(
            sources = sources,
            source = source,
            feed = feed,
            filters = secondaryFilters,
            onFilterChange = onFilterChange,
            onSourceChange = onSourceChange,
            onFeedChange = onFeedChange,
            libraryAction = libraryAction,
            searchAction = searchAction,
            onColumnsChange = onColumnsChange,
            onBack = onBack,
        )
    }
}

@Composable
private fun BoxScope.NovelToolbar(
    sources: List<NovelSource>,
    source: NovelSource,
    feed: NovelFeed,
    filters: List<NovelFilterGroup>,
    onFilterChange: (String, String) -> Unit,
    onSourceChange: (NovelSource) -> Unit,
    onFeedChange: (NovelFeed) -> Unit,
    libraryAction: @Composable () -> Unit,
    searchAction: (@Composable () -> Unit)?,
    onColumnsChange: ((Int) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    showFeed: Boolean = true,
    showLibrary: Boolean = true,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val currentColumns = LocalNovelGridColumns.current
    FloatingPageHeader(
        statusTop = statusTop,
        extraScrimHeight = LocalAdditionalContentInset.current,
        onBack = onBack,
        titleSlot = {
            VideoOptionMenu(
                text = source.displayName,
                options = sources,
                selected = source,
                onSelect = onSourceChange,
                optionLabel = { it.displayName },
                titleStyle = true,
            )
        },
        actions = {
            searchAction?.let { action ->
                LiquidGlassIsland { action() }
            }
            val hasOptions = (showFeed && source.supportsFeeds) || filters.isNotEmpty() || onColumnsChange != null
            if (hasOptions || showLibrary) {
                LiquidGlassIsland {
                    Row {
                        if (hasOptions) {
                            ToolbarOptionsButton { dismiss ->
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
                                    if (showFeed && source.supportsFeeds) ToolbarRadioGroup(
                                        title = stringResource(R.string.comic_feed_title),
                                        options = NovelFeed.entries,
                                        selected = feed,
                                        onSelect = { value ->
                                            value?.let(onFeedChange)
                                            dismiss()
                                        },
                                        optionLabel = {
                                            stringResource(
                                                when {
                                                    source == NovelSource.BANSHANREN && it == NovelFeed.LATEST ->
                                                        R.string.comic_category_all
                                                    it == NovelFeed.LATEST -> R.string.comic_latest
                                                    source == NovelSource.IXDZS -> R.string.novel_feed_monthly
                                                    else -> R.string.comic_popular
                                                },
                                            )
                                        },
                                    )
                                    if (onColumnsChange != null) ToolbarRadioGroup(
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
                        if (showLibrary) libraryAction()
                    }
                }
            }
        },
    )
}
