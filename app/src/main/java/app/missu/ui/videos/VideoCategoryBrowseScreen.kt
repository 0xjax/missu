@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.videos

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.aspectRatio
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.data.video.VideoCardAspect
import app.missu.data.video.VideoCardItem
import app.missu.data.video.VideoFilterGroup
import app.missu.data.video.VideoSource
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.CoverShimmerPlaceholder
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.components.LoadMoreFooter
import app.missu.ui.components.LoadMoreOnScroll
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.LocalVideoListColumns
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.ScrollableCategoryHost
import app.missu.ui.components.adaptivePosterColumns
import app.missu.ui.components.adaptiveVideoColumns
import app.missu.ui.components.coverRim
import app.missu.ui.components.heroKeyFor
import app.missu.ui.components.pressScale
import app.missu.ui.components.videoHero
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.RecentSearches
import app.missu.ui.search.SearchHostShell
import app.missu.ui.search.searchGlassSource
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

/**
 * 非 MissAV 影片多源二级浏览页：与小说/漫画三级浏览页完全同构。
 * - 顶栏左侧：玻璃返回 + L3 源站下拉菜单
 * - 顶栏右侧：搜索 + 可选 Tune（次级筛选）+ 内容库
 * - 列表顶部：L4 随滚单行主分类条（`CategoryFilterBar`）
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VideoSourceBrowseScreen(
    sources: List<VideoSource>,
    source: VideoSource,
    state: VideoSourceListUiState,
    refreshing: Boolean,
    browseFilters: List<VideoFilterGroup>,
    searchState: VideoSourceListUiState,
    searchFilters: List<VideoFilterGroup>,
    aggregateSearchState: Map<VideoSource, VideoSourceListUiState>,
    searchScope: VideoSearchScope,
    keyword: String,
    recent: List<String>,
    onSourceChange: (VideoSource) -> Unit,
    onBrowseFilterChange: (String, String) -> Unit,
    onSearchFilterChange: (String, String) -> Unit,
    onLoad: () -> Unit,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onSearch: (String) -> Unit,
    onClearSearch: () -> Unit,
    onClearSearchHistory: () -> Unit,
    onSearchScopeChange: (VideoSearchScope) -> Unit,
    onOpenSourceSearch: (VideoSource) -> Unit,
    onRetrySourceSearch: (VideoSource) -> Unit,
    onSearchLoadMore: () -> Unit,
    onOpen: (VideoSource, VideoCardItem) -> Unit,
    libraryAction: @Composable () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    LaunchedEffect(source) { onLoad() }
    val searchableSources = remember(sources) {
        sources.filter { it.supportsSearch && it != VideoSource.MISSAV }
    }
    SearchHostShell(
        searching = keyword.isNotBlank(),
        onSearch = onSearch,
        onClear = onClearSearch,
        modifier = modifier,
        initialKeyword = keyword,
        placeholder = stringResource(R.string.search_placeholder),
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
            val primaryFilter = browseFilters.firstOrNull { it.primary } ?: browseFilters.firstOrNull()
            val secondaryFilters = if (primaryFilter != null) {
                browseFilters.filterNot { it.id == primaryFilter.id }
            } else {
                browseFilters
            }
            Box(Modifier.fillMaxSize()) {
                PullToRefreshBox(
                    isRefreshing = refreshing,
                    onRefresh = onRefresh,
                    modifier = Modifier.fillMaxSize().searchGlassSource(),
                ) {
                    VideoSourceListBody(
                        source = source,
                        state = state,
                        onRetry = onRefresh,
                        onLoadMore = onLoadMore,
                        onOpen = { item -> onOpen(source, item) },
                        topHeader = primaryFilter?.takeIf { it.options.size > 1 }?.let { group ->
                            {
                                VideoPrimaryFilterBar(
                                    source = source,
                                    group = group,
                                    onSelect = { optionId -> onBrowseFilterChange(group.id, optionId) },
                                )
                            }
                        },
                    )
                }

                val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
                FloatingPageHeader(
                    statusTop = statusTop,
                    onBack = onBack,
                    titleSlot = {
                        if (sources.size > 1) {
                            VideoOptionMenu(
                                text = source.displayName,
                                options = sources,
                                selected = source,
                                onSelect = onSourceChange,
                                optionLabel = { it.displayName },
                                titleStyle = true,
                            )
                        } else {
                            Text(
                                text = source.displayName,
                                style = app.missu.ui.components.PageTitleTextStyle,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    },
                    actions = {
                        if (source.supportsSearch) {
                            LiquidGlassIsland { searchAction() }
                        }
                        LiquidGlassIsland {
                            Row {
                                if (secondaryFilters.isNotEmpty()) {
                                    VideoSecondaryFiltersButton(
                                        source = source,
                                        groups = secondaryFilters,
                                        onFilterChange = onBrowseFilterChange,
                                    )
                                }
                                libraryAction()
                            }
                        }
                    },
                )
            }
        } else {
            VideoSourceSearchResults(
                sources = searchableSources,
                source = source,
                state = searchState,
                filters = searchFilters,
                aggregateState = aggregateSearchState,
                scope = searchScope,
                onSourceChange = { next ->
                    onSourceChange(next)
                },
                onFilterChange = onSearchFilterChange,
                onScopeChange = onSearchScopeChange,
                onOpenSourceSearch = onOpenSourceSearch,
                onRetrySourceSearch = onRetrySourceSearch,
                onRetry = { onSearch(keyword) },
                onLoadMore = onSearchLoadMore,
                onOpen = onOpen,
                searchAction = searchAction,
            )
        }
    }
}

@Composable
internal fun VideoSourceListBody(
    source: VideoSource,
    state: VideoSourceListUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (VideoCardItem) -> Unit,
    modifier: Modifier = Modifier,
    topHeader: (@Composable () -> Unit)? = null,
    useFloatingTopInset: Boolean = true,
) {
    val scrollOffsetPx = remember { mutableFloatStateOf(0f) }
    val baseTop = if (useFloatingTopInset) LocalSearchBarInset.current + 12.dp else 12.dp
    ScrollableCategoryHost(
        hasHeader = topHeader != null,
        topInset = baseTop,
        scrollOffsetPx = { scrollOffsetPx.floatValue },
        header = { topHeader?.invoke() },
        modifier = modifier,
    ) { extraTop ->
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                VideoSourceListUiState.Loading -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    LoadingHint()
                }

                VideoSourceListUiState.Empty -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    EmptyHint(
                        icon = Icons.Outlined.Movie,
                        title = stringResource(R.string.list_empty_title),
                    )
                }

                is VideoSourceListUiState.Error -> {
                    LaunchedEffect(Unit) { scrollOffsetPx.floatValue = 0f }
                    ErrorHint(current.message.text(), onRetry)
                }

                is VideoSourceListUiState.Content -> {
                    val gridState = rememberLazyGridState()
                    LaunchedEffect(gridState) {
                        snapshotFlow {
                            if (gridState.firstVisibleItemIndex == 0) {
                                gridState.firstVisibleItemScrollOffset.toFloat()
                            } else {
                                Float.MAX_VALUE
                            }
                        }.collect { scrollOffsetPx.floatValue = it }
                    }
                    LoadMoreOnScroll(
                        state = gridState,
                        enabled = current.more == LoadMoreState.Idle,
                        onLoadMore = onLoadMore,
                    )
                    BoxWithConstraints(Modifier.fillMaxSize()) {
                        val adaptive = LocalAdaptiveLayout.current
                        val preferred = LocalVideoListColumns.current
                        val columns = if (current.cardAspect == VideoCardAspect.POSTER_2_3) {
                            adaptivePosterColumns(maxWidth, if (preferred == 1) 2 else 3)
                        } else {
                            adaptiveVideoColumns(maxWidth, preferred)
                        }
                        LazyVerticalGrid(
                            state = gridState,
                            modifier = Modifier.fillMaxSize(),
                            columns = GridCells.Fixed(columns),
                            contentPadding = PaddingValues(
                                start = adaptive.horizontalPadding,
                                end = adaptive.horizontalPadding,
                                top = baseTop + extraTop,
                                bottom = LocalFloatingNavigationBarInset.current + 28.dp,
                            ),
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalArrangement = Arrangement.spacedBy(16.dp),
                        ) {
                            items(current.items, key = { it.id }) { item ->
                                VideoSourceCard(
                                    source = source,
                                    item = item,
                                    cardAspect = current.cardAspect,
                                    singleColumn = columns == 1 && current.cardAspect == VideoCardAspect.LANDSCAPE_16_9,
                                    onClick = { onOpen(item) },
                                )
                            }
                            item(key = "more", span = { GridItemSpan(maxLineSpan) }) {
                                LoadMoreFooter(current.nextPage, current.more, onLoadMore)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun VideoPrimaryFilterBar(
    source: VideoSource,
    group: VideoFilterGroup,
    onSelect: (String) -> Unit,
) {
    val barItems = group.options.map { option ->
        CategoryBarItem(
            id = option.id,
            label = localizedFilterOptionTitle(source, group.id, option),
        )
    }
    CategoryFilterBar(
        items = barItems,
        selectedId = group.selected,
        onSelect = onSelect,
    )
}

@Composable
internal fun VideoSecondaryFiltersButton(
    source: VideoSource,
    groups: List<VideoFilterGroup>,
    onFilterChange: (String, String) -> Unit,
) {
    ToolbarOptionsButton { dismiss ->
        ToolbarOptionsSheet {
            groups.forEach { group ->
                ToolbarRadioGroup(
                    title = localizedFilterGroupTitle(group),
                    options = group.options,
                    selected = group.options.firstOrNull { it.id == group.selected },
                    onSelect = { value ->
                        value?.let { onFilterChange(group.id, it.id) }
                        dismiss()
                    },
                    optionLabel = { option ->
                        localizedFilterOptionTitle(source, group.id, option)
                    },
                )
            }
        }
    }
}

@Composable
private fun VideoSourceSearchResults(
    sources: List<VideoSource>,
    source: VideoSource,
    state: VideoSourceListUiState,
    filters: List<VideoFilterGroup>,
    aggregateState: Map<VideoSource, VideoSourceListUiState>,
    scope: VideoSearchScope,
    onSourceChange: (VideoSource) -> Unit,
    onFilterChange: (String, String) -> Unit,
    onScopeChange: (VideoSearchScope) -> Unit,
    onOpenSourceSearch: (VideoSource) -> Unit,
    onRetrySourceSearch: (VideoSource) -> Unit,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (VideoSource, VideoCardItem) -> Unit,
    searchAction: @Composable () -> Unit,
) {
    val preferredColumns = LocalVideoListColumns.current
    val adaptive = LocalAdaptiveLayout.current
    val singleSourceMode = scope != VideoSearchScope.ALL || sources.size <= 1
    val primaryFilter = if (singleSourceMode) {
        filters.firstOrNull { it.primary } ?: filters.firstOrNull()
    } else {
        null
    }
    val secondaryFilters = if (singleSourceMode && primaryFilter != null) {
        filters.filterNot { it.id == primaryFilter.id }
    } else if (singleSourceMode) {
        filters
    } else {
        emptyList()
    }
    Box(Modifier.fillMaxSize()) {
        if (!singleSourceMode) {
            BoxWithConstraints(Modifier.fillMaxSize()) {
                val columns = adaptiveVideoColumns(maxWidth, preferredColumns)
                LazyVerticalGrid(
                    modifier = Modifier.fillMaxSize().searchGlassSource(),
                    columns = GridCells.Fixed(columns),
                    contentPadding = PaddingValues(
                        start = adaptive.horizontalPadding,
                        end = adaptive.horizontalPadding,
                        top = LocalSearchBarInset.current + 12.dp,
                        bottom = LocalFloatingNavigationBarInset.current + 24.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    sources.forEach { src ->
                        val srcState = aggregateState[src] ?: VideoSourceListUiState.Loading
                        item(key = "header-${src.id}", span = { GridItemSpan(maxLineSpan) }) {
                            Row(
                                Modifier.fillMaxWidth().padding(top = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = src.displayName,
                                    style = MaterialTheme.typography.titleMedium,
                                    modifier = Modifier.weight(1f),
                                )
                                if (srcState is VideoSourceListUiState.Content) {
                                    TextButton(onClick = { onOpenSourceSearch(src) }) {
                                        Text(stringResource(R.string.comic_search_view_all))
                                    }
                                }
                            }
                        }
                        when (srcState) {
                            VideoSourceListUiState.Loading -> item(key = "loading-${src.id}", span = { GridItemSpan(maxLineSpan) }) {
                                Box(Modifier.fillMaxWidth().height(72.dp), contentAlignment = Alignment.Center) {
                                    LoadingIndicator(Modifier.size(36.dp))
                                }
                            }
                            VideoSourceListUiState.Empty -> item(key = "empty-${src.id}", span = { GridItemSpan(maxLineSpan) }) {
                                Text(
                                    text = stringResource(R.string.list_empty_title),
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            is VideoSourceListUiState.Error -> item(key = "error-${src.id}", span = { GridItemSpan(maxLineSpan) }) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        text = srcState.message.text(),
                                        style = MaterialTheme.typography.bodyMedium,
                                        color = MaterialTheme.colorScheme.error,
                                        modifier = Modifier.weight(1f),
                                    )
                                    TextButton(onClick = { onRetrySourceSearch(src) }) {
                                        Text(stringResource(R.string.common_retry))
                                    }
                                }
                            }
                            is VideoSourceListUiState.Content -> items(
                                items = srcState.items.take(columns * 2),
                                key = { "${src.id}:${it.id}" },
                            ) { item ->
                                VideoSourceCard(
                                    source = src,
                                    item = item,
                                    singleColumn = columns == 1,
                                    onClick = { onOpen(src, item) },
                                )
                            }
                        }
                    }
                }
            }
        } else {
            VideoSourceListBody(
                source = source,
                state = state,
                onRetry = onRetry,
                onLoadMore = onLoadMore,
                onOpen = { item -> onOpen(source, item) },
                topHeader = primaryFilter?.takeIf { it.options.size > 1 }?.let { group ->
                    {
                        VideoPrimaryFilterBar(
                            source = source,
                            group = group,
                            onSelect = { optionId -> onFilterChange(group.id, optionId) },
                        )
                    }
                },
                modifier = Modifier.searchGlassSource(),
            )
        }

        val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        FloatingPageHeader(
            statusTop = statusTop,
            titleSlot = {
                LiquidGlassIsland { searchAction() }
                Spacer(Modifier.width(10.dp))
                Row(
                    Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (sources.size > 1) {
                        VideoOptionMenu(
                            text = stringResource(
                                if (scope == VideoSearchScope.CURRENT) {
                                    R.string.comic_search_current_source
                                } else {
                                    R.string.comic_search_all_sources
                                },
                            ),
                            options = VideoSearchScope.entries,
                            selected = scope,
                            onSelect = onScopeChange,
                            optionLabel = {
                                stringResource(
                                    if (it == VideoSearchScope.CURRENT) {
                                        R.string.comic_search_current_source
                                    } else {
                                        R.string.comic_search_all_sources
                                    },
                                )
                            },
                            titleStyle = true,
                        )
                    }
                    if (scope == VideoSearchScope.CURRENT && sources.size > 1) {
                        VideoOptionMenu(
                            text = source.displayName,
                            options = sources,
                            selected = source,
                            onSelect = onSourceChange,
                            optionLabel = { it.displayName },
                        )
                    }
                }
            },
            actions = if (secondaryFilters.isNotEmpty()) {
                {
                    LiquidGlassIsland {
                        VideoSecondaryFiltersButton(
                            source = source,
                            groups = secondaryFilters,
                            onFilterChange = onFilterChange,
                        )
                    }
                }
            } else {
                null
            },
        )
    }
}

@Composable
private fun VideoSourceCard(
    source: VideoSource,
    item: VideoCardItem,
    cardAspect: VideoCardAspect = VideoCardAspect.LANDSCAPE_16_9,
    singleColumn: Boolean = LocalVideoListColumns.current == 1,
    onClick: () -> Unit,
) {
    val context = LocalContext.current
    val interactionSource = remember { MutableInteractionSource() }
    val shape = MaterialTheme.shapes.medium
    val coverAspectRatio = if (cardAspect == VideoCardAspect.POSTER_2_3) 2f / 3f else 16f / 9f
    val request = remember(item.coverUrl, item.coverReferer) {
        ImageRequest.Builder(context)
            .data(item.coverUrl)
            .httpHeaders(
                NetworkHeaders.Builder()
                    .set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                    .apply { item.coverReferer?.let { set("Referer", it) } }
                    .build(),
            )
            .build()
    }
    var loaded by remember(item.coverUrl) { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .pressScale(interactionSource, pressedScale = 0.965f)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(coverAspectRatio)
                .videoHero(heroKeyFor("", "${source.id}:${item.id}"), shape)
                .clip(shape)
                .coverRim(shape)
                .background(MaterialTheme.colorScheme.surfaceContainer),
        ) {
            if (!loaded) {
                CoverShimmerPlaceholder(modifier = Modifier.fillMaxSize(), icon = Icons.Outlined.Movie)
            }
            if (item.coverUrl != null) {
                AsyncImage(
                    model = request,
                    contentDescription = item.title,
                    contentScale = ContentScale.Crop,
                    onState = { state -> loaded = state is AsyncImagePainter.State.Success },
                    modifier = Modifier.fillMaxSize(),
                )
            }
            val tagText = item.duration ?: item.badge
            if (!tagText.isNullOrBlank()) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .height(34.dp)
                        .background(
                            Brush.verticalGradient(
                                listOf(Color.Transparent, Color.Black.copy(alpha = 0.45f)),
                            ),
                        ),
                )
                Surface(
                    shape = RoundedCornerShape(6.dp),
                    color = Color.Black.copy(alpha = 0.72f),
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(6.dp),
                ) {
                    Text(
                        text = tagText,
                        style = MaterialTheme.typography.labelSmall,
                        color = Color.White,
                        maxLines = 1,
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                    )
                }
            }
        }
        Text(
            text = item.title,
            style = if (singleColumn) {
                MaterialTheme.typography.bodyLarge
            } else {
                MaterialTheme.typography.bodySmall
            },
            color = MaterialTheme.colorScheme.onBackground,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 6.dp),
        )
        item.subtitle?.takeIf { it.isNotBlank() }?.let { subtitle ->
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
    }
}
