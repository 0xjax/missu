package app.missu.ui.novels

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.novel.NovelFeed
import app.missu.data.novel.NovelFilterGroup
import app.missu.data.novel.NovelSource
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.components.LocalAdditionalContentInset
import app.missu.ui.components.LiquidToolbar
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.RecentSearches
import app.missu.ui.search.SearchHostShell
import app.missu.ui.search.SearchTopVeil
import app.missu.ui.search.SearchToolbarChromeHeight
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
                    NovelTopVeil()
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
    modifier: Modifier = Modifier,
) {
    Box(modifier.fillMaxSize()) {
        NovelListBody(
            state = state,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = { onOpen(source, it.id) },
            modifier = Modifier.searchGlassSource(),
            contentTopInset = if (searchAction == null) {
                WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + LocalAdditionalContentInset.current +
                    SearchToolbarChromeHeight
            } else {
                LocalSearchBarInset.current
            },
            scrollToTopSignal = scrollToTopSignal,
        )
        NovelTopVeil()
        NovelToolbar(
            sources = sources,
            source = source,
            feed = feed,
            filters = filters,
            onFilterChange = onFilterChange,
            onSourceChange = onSourceChange,
            onFeedChange = onFeedChange,
            libraryAction = libraryAction,
            searchAction = searchAction,
        )
    }
}

@Composable
private fun NovelToolbar(
    sources: List<NovelSource>,
    source: NovelSource,
    feed: NovelFeed,
    filters: List<NovelFilterGroup>,
    onFilterChange: (String, String) -> Unit,
    onSourceChange: (NovelSource) -> Unit,
    onFeedChange: (NovelFeed) -> Unit,
    libraryAction: @Composable () -> Unit,
    searchAction: (@Composable () -> Unit)?,
    showFeed: Boolean = true,
    showLibrary: Boolean = true,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() +
        LocalAdditionalContentInset.current
    Box(Modifier.fillMaxWidth().padding(top = statusTop)) {
        LiquidToolbar {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 8.dp),
            ) {
                searchAction?.let { action ->
                    LiquidGlassIsland { action() }
                    Spacer(Modifier.width(12.dp))
                }
                Row(Modifier.weight(1f).horizontalScroll(rememberScrollState())) {
                    VideoOptionMenu(
                        text = source.displayName,
                        options = sources,
                        selected = source,
                        onSelect = onSourceChange,
                        optionLabel = { it.displayName },
                    )
                }
                Spacer(Modifier.width(12.dp))
                LiquidGlassIsland {
                    Row {
                        if ((showFeed && source.supportsFeeds) || filters.isNotEmpty()) {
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
                                }
                            }
                        }
                        if (showLibrary) libraryAction()
                    }
                }
            }
        }
    }
}

@Composable
private fun BoxScope.NovelTopVeil() {
    SearchTopVeil(
        statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() +
            LocalAdditionalContentInset.current,
        veil = MaterialTheme.colorScheme.background.copy(alpha = 0.7f),
        triggerHeight = SearchToolbarChromeHeight,
    )
}
