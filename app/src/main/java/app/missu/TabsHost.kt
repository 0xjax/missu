package app.missu


import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentScope
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoStories as FilledAutoStories
import androidx.compose.material.icons.filled.Book as FilledBook
import androidx.compose.material.icons.filled.Home as FilledHome
import androidx.compose.material.icons.filled.MenuBook as FilledMenuBook
import androidx.compose.material.icons.filled.Person as FilledPerson
import androidx.compose.material.icons.filled.VideoLibrary as FilledVideoLibrary
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavHostController
import app.missu.data.api.MissavApi
import app.missu.data.api.VideoListOptions
import app.missu.data.article.Article
import app.missu.data.comic.ComicRepository
import app.missu.data.literature.LiteratureRepository
import app.missu.data.novel.NovelRepository
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.ComicSourceStore
import app.missu.data.store.HistoryStore
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.NovelSourceStore
import app.missu.data.store.ListQueryStore
import app.missu.data.store.ListSortStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.UsageStatsStore
import app.missu.ui.account.MyHomeScreen
import app.missu.ui.components.ContentLibraryButton
import app.missu.ui.components.ExpressiveTabBar
import app.missu.ui.components.LocalAdditionalContentInset
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.LocalTabAnimatedVisibilityScope
import app.missu.ui.components.liquidGlass
import app.missu.ui.components.rememberLiquidBackdrop
import app.missu.ui.components.PageSurface
import app.missu.ui.components.ProvideHeroVisibility
import app.missu.ui.components.rememberLiquidGlassStyle
import app.missu.ui.components.underScrim
import app.missu.ui.comics.ComicNavigationScreen
import app.missu.ui.comics.ComicNavigationViewModel
import app.missu.ui.videos.VideoNavigationScreen
import app.missu.ui.videos.VideoNavigationViewModel
import app.missu.ui.videos.HOT_PATH
import app.missu.ui.home.HomeIntroContent
import app.missu.ui.home.HomeScreen
import app.missu.data.model.VideoListQuery
import app.missu.ui.list.VideoListViewModel
import app.missu.ui.search.SearchBarTopGap
import app.missu.ui.search.SearchBody
import app.missu.ui.search.SearchHost
import app.missu.ui.search.SearchUiState
import app.missu.ui.search.SearchViewModel
import app.missu.ui.literature.LiteratureViewModel
import app.missu.ui.literature.LiteratureNavigationScreen
import app.missu.ui.novels.NovelNavigationScreen
import app.missu.ui.novels.NovelNavigationViewModel
import com.kyant.backdrop.backdrops.layerBackdrop
import kotlin.math.abs
import kotlin.math.min
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

internal const val TABS_ROUTE = "tabs"

internal data class TopLevel(
    val route: String,
    @param:StringRes val labelRes: Int,
    val icon: ImageVector,
    val selectedIcon: ImageVector,
)

internal val topLevels = listOf(
    TopLevel("home", R.string.nav_home, Icons.Outlined.Home, Icons.Filled.FilledHome),
    TopLevel("reading", R.string.nav_reading, Icons.Outlined.AutoStories, Icons.Filled.FilledAutoStories),
    TopLevel("videos", R.string.nav_videos, Icons.Outlined.VideoLibrary, Icons.Filled.FilledVideoLibrary),
    TopLevel("account", R.string.nav_account, Icons.Outlined.Person, Icons.Filled.FilledPerson),
)

private val readingTabs = listOf(
    TopLevel("novels", R.string.nav_novels, Icons.Outlined.Book, Icons.Filled.FilledBook),
    // NOTE: 当前图标库的 MenuBook 两种字形路径相同，保留映射只为统一状态规则。
    TopLevel("comics", R.string.nav_comics, Icons.Outlined.MenuBook, Icons.Filled.FilledMenuBook),
    TopLevel("literature", R.string.nav_literature, Icons.Outlined.AutoStories, Icons.Filled.FilledAutoStories),
)

private val readingRoutes = readingTabs.map { it.route }

private fun topLevelRoute(route: String): String = if (route in readingRoutes) "reading" else route

private fun routePosition(route: String): Float = when (route) {
    "home" -> 0f
    "novels" -> 1f
    "comics" -> 1.1f
    "literature" -> 1.2f
    "videos" -> 2f
    "account" -> 3f
    else -> 0f
}

@Composable
internal fun TabsHost(
    homeIntro: HomeIntroContent,
    homeArticle: Article?,
    onShuffleArticle: () -> Unit,
    navScope: AnimatedContentScope,
    buttonReturn: Boolean,
    returningFromDetail: Boolean,
    navController: NavHostController,
    tabRoute: String,
    onTabChange: (String) -> Unit,
    api: MissavApi,
    comicRepository: ComicRepository,
    novelRepository: NovelRepository,
    literatureRepository: LiteratureRepository,
    searchHistory: SearchHistoryStore,
    comicSearchHistory: SearchHistoryStore,
    novelSearchHistory: SearchHistoryStore,
    listSortStore: ListSortStore,
    listQueryStore: ListQueryStore,
    literatureStore: LiteratureStore,
    literatureHistoryStore: LiteratureHistoryStore,
    novelFavoriteStore: NovelFavoriteStore,
    novelHistoryStore: NovelHistoryStore,
    comicFavoriteStore: ComicFavoriteStore,
    comicHistoryStore: ComicHistoryStore,
    videoHistoryStore: HistoryStore,
    usageStats: UsageStatsStore,
    onOpenDetail: (String, String?, String) -> Unit,
    onOpenList: (String, String) -> Unit,
    onOpenComic: (app.missu.data.comic.ComicSource, String) -> Unit,
    onOpenNovel: (app.missu.data.novel.NovelSource, String) -> Unit,
) {
    val videoNavigationViewModel: VideoNavigationViewModel = viewModel(factory = missuViewModelFactory { VideoNavigationViewModel(api) })
    val searchViewModel: SearchViewModel = viewModel(
        factory = missuViewModelFactory { SearchViewModel(api, searchHistory, listQueryStore) },
    )
    val context = LocalContext.current
    val comicSourceStore = remember { ComicSourceStore(context.applicationContext) }
    val comicNavigationViewModel: ComicNavigationViewModel = viewModel(
        factory = missuViewModelFactory {
            ComicNavigationViewModel(comicRepository, comicSourceStore, comicSearchHistory)
        },
    )
    val novelSourceStore = remember { NovelSourceStore(context.applicationContext) }
    val novelNavigationViewModel: NovelNavigationViewModel = viewModel(
        factory = missuViewModelFactory {
            NovelNavigationViewModel(novelRepository, novelSourceStore, novelSearchHistory)
        },
    )
    var tabReselectVersion by remember { mutableIntStateOf(0) }
    var readingRoute by rememberSaveable { mutableStateOf("novels") }
    LaunchedEffect(tabRoute) {
        if (tabRoute in readingRoutes) readingRoute = tabRoute
    }
    val selectedTopRoute = topLevelRoute(tabRoute)

    val startTab = topLevels.first().route
    BackHandler(enabled = tabRoute != startTab) { onTabChange(startTab) }

    val glassState = rememberLiquidBackdrop()
    val navigationShape = RoundedCornerShape(32.dp)
    val navigationHeight = 60.dp
    val navigationStyle = rememberLiquidGlassStyle(navigationShape)
    val navigationBottomInset = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    val navigationInset = 68.dp + navigationBottomInset
    CompositionLocalProvider(LocalFloatingNavigationBarInset provides navigationInset) {
        Box(
            Modifier.fillMaxSize().underScrim(
                scope = navScope,
                button = buttonReturn,
                fadingIn = returningFromDetail,
            ),
        ) {
            CompositionLocalProvider(
                LocalAdditionalContentInset provides if (tabRoute in readingRoutes) ReadingTabHeight else 0.dp,
            ) {
            AnimatedContent(
                targetState = tabRoute,
                modifier = Modifier.fillMaxSize().layerBackdrop(glassState).pointerInput(tabRoute) {
                    if (tabRoute !in readingRoutes) return@pointerInput
                    var distance = 0f
                    detectHorizontalDragGestures(
                        onDragStart = { distance = 0f },
                        onDragEnd = {
                            val index = readingRoutes.indexOf(tabRoute)
                            val target = when {
                                distance <= -80f -> (index + 1).coerceAtMost(readingRoutes.lastIndex)
                                distance >= 80f -> (index - 1).coerceAtLeast(0)
                                else -> index
                            }
                            if (target != index) onTabChange(readingRoutes[target])
                        },
                        onHorizontalDrag = { _, amount -> distance += amount },
                    )
                },
                transitionSpec = {
                    val forward = routePosition(targetState) > routePosition(initialState)
                    slideInHorizontally(animationSpec = tween(durationMillis = 300)) {
                        if (forward) it else -it
                    } togetherWith slideOutHorizontally(animationSpec = tween(durationMillis = 300)) {
                        if (forward) -it else it
                    }
                },
                label = "tab",
            ) { current ->
                CompositionLocalProvider(LocalTabAnimatedVisibilityScope provides this) {
                when (current) {
                "home" -> {
                    ProvideHeroVisibility(navScope, namespace = "home") {
                        PageSurface(card = false, contentInset = false) {
                            val usageDays by usageStats.days.collectAsStateWithLifecycle()
                            HomeScreen(
                                intro = homeIntro,
                                usageDays = usageDays,
                                article = homeArticle,
                                scrollToTopSignal = tabReselectVersion,
                                onOpenGuide = { navController.navigate("guide/$it") },
                                onOpenArticle = { navController.navigate("article/$it") },
                                onShuffleArticle = onShuffleArticle,
                                onOpenUsage = { navController.navigate("usage") },
                                onOpenSupport = { navController.navigate("support") },
                                onOpenSettings = { navController.navigate("settings") },
                            )
                        }
                    }
                }

                "literature" -> {
                    val literatureViewModel: LiteratureViewModel = viewModel(
                        factory = missuViewModelFactory {
                            LiteratureViewModel(literatureRepository, literatureStore)
                        },
                    )
                    val literatureState by literatureViewModel.state.collectAsStateWithLifecycle()
                    val query by literatureViewModel.query.collectAsStateWithLifecycle()
                    val filter by literatureViewModel.filter.collectAsStateWithLifecycle()
                    val sort by literatureViewModel.sort.collectAsStateWithLifecycle()
                    val favorites by literatureStore.favorites.collectAsStateWithLifecycle()
                    PageSurface(card = false, contentInset = false) {
                        LiteratureNavigationScreen(
                            scrollToTopSignal = tabReselectVersion,
                            literatureState = literatureState,
                            query = query,
                            filter = filter,
                            sort = sort,
                            favorites = favorites,
                            onQueryChange = literatureViewModel::setQuery,
                            onFilterChange = literatureViewModel::setFilter,
                            onSortChange = literatureViewModel::setSort,
                            onToggleFavorite = literatureStore::toggleFavorite,
                            onLoadMore = literatureViewModel::loadMore,
                            onRetry = literatureViewModel::refresh,
                            onOpenLiterature = { navController.navigate("literature/$it") },
                            libraryAction = {
                                ContentLibraryButton(
                                    contentDescription = stringResource(R.string.literature_library_title),
                                    onClick = { navController.navigate("literature-library") },
                                )
                            },
                        )
                    }
                }

                "novels" -> {
                    val source by novelNavigationViewModel.source.collectAsStateWithLifecycle()
                    val feed by novelNavigationViewModel.feed.collectAsStateWithLifecycle()
                    val novelState by novelNavigationViewModel.listState.collectAsStateWithLifecycle()
                    val novelSearchState by novelNavigationViewModel.searchState.collectAsStateWithLifecycle()
                    val novelAggregateState by novelNavigationViewModel.aggregateSearchState.collectAsStateWithLifecycle()
                    val novelSearchScope by novelNavigationViewModel.searchScope.collectAsStateWithLifecycle()
                    val novelKeyword by novelNavigationViewModel.keyword.collectAsStateWithLifecycle()
                    val novelRecent by novelNavigationViewModel.recent.collectAsStateWithLifecycle()
                    val novelBrowseFilters by novelNavigationViewModel.browseFilters.collectAsStateWithLifecycle()
                    val novelSearchFilters by novelNavigationViewModel.searchFilters.collectAsStateWithLifecycle()
                    PageSurface(card = false, contentInset = false) {
                        NovelNavigationScreen(
                            scrollToTopSignal = tabReselectVersion,
                            sources = novelNavigationViewModel.sources,
                            source = source,
                            feed = feed,
                            state = novelState,
                            searchState = novelSearchState,
                            aggregateSearchState = novelAggregateState,
                            searchScope = novelSearchScope,
                            keyword = novelKeyword,
                            recent = novelRecent,
                            browseFilters = novelBrowseFilters,
                            searchFilters = novelSearchFilters,
                            onBrowseFilterChange = novelNavigationViewModel::setBrowseFilter,
                            onSearchFilterChange = novelNavigationViewModel::setSearchFilter,
                            onSourceChange = novelNavigationViewModel::setSource,
                            onFeedChange = novelNavigationViewModel::setFeed,
                            onLoad = novelNavigationViewModel::load,
                            onLoadMore = { novelNavigationViewModel.loadMore() },
                            onRetry = novelNavigationViewModel::refresh,
                            onSearch = novelNavigationViewModel::search,
                            onClearSearch = novelNavigationViewModel::clearSearch,
                            onClearSearchHistory = novelNavigationViewModel::clearSearchHistory,
                            onSearchScopeChange = novelNavigationViewModel::setSearchScope,
                            onOpenSourceSearch = novelNavigationViewModel::openSourceSearch,
                            onRetrySourceSearch = novelNavigationViewModel::retrySourceSearch,
                            onSearchLoadMore = { novelNavigationViewModel.loadMore(search = true) },
                            onOpen = onOpenNovel,
                            libraryAction = {
                                ContentLibraryButton(
                                    contentDescription = stringResource(R.string.novel_history_title),
                                    onClick = { navController.navigate("novel-library") },
                                )
                            },
                        )
                    }
                }

                "videos" -> {
                    ProvideHeroVisibility(navScope, namespace = "videos") {
                        val states by videoNavigationViewModel.states.collectAsStateWithLifecycle()
                        val sort by videoNavigationViewModel.sort.collectAsStateWithLifecycle()
                        val filters by videoNavigationViewModel.filters.collectAsStateWithLifecycle()
                        val refreshingKinds by videoNavigationViewModel.refreshing.collectAsStateWithLifecycle()
                        val channels by videoNavigationViewModel.channels.collectAsStateWithLifecycle()
                        var hotSort by rememberSaveable { mutableStateOf(listQueryStore.get(HOT_PATH).sort) }
                        var hotFilter by rememberSaveable { mutableStateOf(listQueryStore.get(HOT_PATH).filter) }
                        val hotQuery = remember(hotSort, hotFilter) {
                            VideoListQuery(HOT_PATH, sort = hotSort, filter = hotFilter)
                        }
                        val hotViewModel: VideoListViewModel = viewModel(
                            key = "hot-${hotQuery.cacheKey}",
                            factory = missuViewModelFactory { VideoListViewModel(api, hotQuery, listSortStore) },
                        )
                        val hotState by hotViewModel.state.collectAsStateWithLifecycle()
                        val hotDetectedSort by hotViewModel.detectedSort.collectAsStateWithLifecycle()

                        val searchState by searchViewModel.state.collectAsStateWithLifecycle()
                        val searchSort by searchViewModel.sort.collectAsStateWithLifecycle()
                        val searchFilter by searchViewModel.filter.collectAsStateWithLifecycle()
                        val searchDetectedSort by searchViewModel.detectedSort.collectAsStateWithLifecycle()
                        val recent by searchViewModel.recent.collectAsStateWithLifecycle()
                        PageSurface(card = false, contentInset = false) {
                            SearchHost(
                                state = searchState,
                                recent = recent,
                                onSearch = searchViewModel::search,
                                onLoadMore = searchViewModel::loadMore,
                                onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                                onClearHistory = searchViewModel::clearHistory,
                                onClear = searchViewModel::clear,
                                inlineTrigger = true,
                            ) { searchAction ->
                                if (searchState is SearchUiState.Idle) {
                                    VideoNavigationScreen(
                                        scrollToTopSignal = tabReselectVersion,
                                        states = states,
                                        searchAction = searchAction,
                                        libraryAction = {
                                            ContentLibraryButton(
                                                contentDescription = stringResource(R.string.video_library_title),
                                                onClick = { navController.navigate("video-library") },
                                            )
                                        },
                                        sort = sort,
                                        filters = filters,
                                        refreshingKinds = refreshingKinds,
                                        hotSort = hotSort,
                                        hotFilter = hotFilter,
                                        hotDetectedSort = hotDetectedSort,
                                        hotState = hotState,
                                        channels = channels,
                                        onLoad = videoNavigationViewModel::load,
                                        onLoadMore = videoNavigationViewModel::loadMore,
                                        onRefresh = videoNavigationViewModel::refresh,
                                        onChannelsLoad = { videoNavigationViewModel.loadChannels() },
                                        onChannelsRetry = { videoNavigationViewModel.loadChannels(force = true) },
                                        onHotSortChange = {
                                            listQueryStore.put(hotQuery.copy(sort = it))
                                            hotSort = it
                                        },
                                        onHotFilterChange = {
                                            listQueryStore.put(hotQuery.copy(filter = it))
                                            hotFilter = it
                                        },
                                        onHotLoadMore = hotViewModel::loadMore,
                                        onHotRetry = hotViewModel::load,
                                        onOpen = onOpenList,
                                        onOpenVideo = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                                        onSortChange = videoNavigationViewModel::setSort,
                                        onFilterChange = videoNavigationViewModel::setFilter,
                                        onResetFilters = videoNavigationViewModel::resetFilters,
                                    )
                                } else {
                                    SearchBody(
                                        scrollToTopSignal = tabReselectVersion,
                                        state = searchState,
                                        keyword = (searchState as? SearchUiState.Content)?.keyword.orEmpty(),
                                        sort = searchSort,
                                        filter = searchFilter,
                                        detectedSort = searchDetectedSort,
                                        onSortChange = searchViewModel::setSort,
                                        onFilterChange = searchViewModel::setFilter,
                                        onRetry = searchViewModel::search,
                                        onLoadMore = searchViewModel::loadMore,
                                        onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                                        searchAction = searchAction,
                                    )
                                }
                            }
                        }
                    }
                }

                "comics" -> {
                    val source by comicNavigationViewModel.source.collectAsStateWithLifecycle()
                    val feed by comicNavigationViewModel.feed.collectAsStateWithLifecycle()
                    val category by comicNavigationViewModel.category.collectAsStateWithLifecycle()
                    val comicState by comicNavigationViewModel.listState.collectAsStateWithLifecycle()
                    val comicSearchState by comicNavigationViewModel.searchState.collectAsStateWithLifecycle()
                    val comicAggregateState by comicNavigationViewModel.aggregateSearchState.collectAsStateWithLifecycle()
                    val comicSearchScope by comicNavigationViewModel.searchScope.collectAsStateWithLifecycle()
                    val comicKeyword by comicNavigationViewModel.keyword.collectAsStateWithLifecycle()
                    val comicRecent by comicNavigationViewModel.recent.collectAsStateWithLifecycle()
                    PageSurface(card = false, contentInset = false) {
                        ComicNavigationScreen(
                            scrollToTopSignal = tabReselectVersion,
                            source = source,
                            feed = feed,
                            category = category,
                            state = comicState,
                            searchState = comicSearchState,
                            aggregateSearchState = comicAggregateState,
                            searchScope = comicSearchScope,
                            keyword = comicKeyword,
                            recent = comicRecent,
                            onSourceChange = comicNavigationViewModel::setSource,
                            onFeedChange = comicNavigationViewModel::setFeed,
                            onCategoryChange = comicNavigationViewModel::setCategory,
                            onLoad = comicNavigationViewModel::load,
                            onLoadMore = { comicNavigationViewModel.loadMore() },
                            onRetry = comicNavigationViewModel::refresh,
                            onSearch = comicNavigationViewModel::search,
                            onClearSearch = comicNavigationViewModel::clearSearch,
                            onClearSearchHistory = comicNavigationViewModel::clearSearchHistory,
                            onSearchScopeChange = comicNavigationViewModel::setSearchScope,
                            onOpenSourceSearch = comicNavigationViewModel::openSourceSearch,
                            onRetrySourceSearch = comicNavigationViewModel::retrySourceSearch,
                            onSearchLoadMore = { comicNavigationViewModel.loadMore(search = true) },
                            onOpen = onOpenComic,
                            libraryAction = {
                                ContentLibraryButton(
                                    contentDescription = stringResource(R.string.comic_history_title),
                                    onClick = { navController.navigate("comic-library") },
                                )
                            },
                        )
                    }
                }

                "account" -> PageSurface(card = false, contentInset = false) {
                    val novelFavs by novelFavoriteStore.entries.collectAsStateWithLifecycle()
                    val comicFavs by comicFavoriteStore.entries.collectAsStateWithLifecycle()
                    val litFavs by literatureStore.favorites.collectAsStateWithLifecycle()
                    val novelHist by novelHistoryStore.entries.collectAsStateWithLifecycle()
                    val comicHist by comicHistoryStore.entries.collectAsStateWithLifecycle()
                    val litHist by literatureHistoryStore.entries.collectAsStateWithLifecycle()
                    val usageDays by usageStats.days.collectAsStateWithLifecycle()
                    val videoHistCount = remember(current) { videoHistoryStore.recent().size }
                    MyHomeScreen(
                        favoritesCount = novelFavs.size + comicFavs.size + litFavs.size,
                        historyCount = novelHist.size + comicHist.size + litHist.size + videoHistCount,
                        usageDays = usageDays,
                        scrollToTopSignal = tabReselectVersion,
                        onOpenFavorites = { navController.navigate("library?tab=0") },
                        onOpenHistory = { navController.navigate("library?tab=1") },
                        onOpenUsage = { navController.navigate("usage") },
                        onOpenSettings = { navController.navigate("settings") },
                    )
                }
            }
            }
            }
            }
            if (tabRoute in readingRoutes) {
                ReadingSubTabs(
                    selectedRoute = tabRoute,
                    onSelect = onTabChange,
                    modifier = Modifier.align(Alignment.TopCenter),
                )
            }

            val veil = MaterialTheme.colorScheme.background.copy(alpha = 0.7f)
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .height(navigationBottomInset)
                    .background(veil),
            )
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = navigationBottomInset)
                    .fillMaxWidth()
                    .height(SearchBarTopGap + navigationHeight + 8.dp)
                    .background(
                        Brush.verticalGradient(
                            colorStops = arrayOf(
                                0f to Color.Transparent,
                                0.25f to veil.copy(alpha = 0.24f),
                                0.55f to veil.copy(alpha = 0.52f),
                                1f to veil,
                            ),
                        ),
                    ),
            )
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
                    .padding(start = 16.dp, end = 16.dp, bottom = 8.dp)
                    .liquidGlass(glassState, navigationStyle)
                    .clip(navigationShape),
                contentAlignment = Alignment.Center,
            ) {
                BoxWithConstraints(Modifier.fillMaxWidth().height(navigationHeight).selectableGroup()) {
                    val selectedIndex = topLevels.indexOfFirst { it.route == selectedTopRoute }.coerceAtLeast(0)
                    val itemWidth = maxWidth / topLevels.size
                    val itemWidthPx = with(LocalDensity.current) { itemWidth.toPx() }
                    val indicatorIndex = remember { Animatable(selectedIndex.toFloat()) }
                    val coroutineScope = rememberCoroutineScope()
                    var dragging by remember { mutableStateOf(false) }
                    var pressedRoute by remember { mutableStateOf<String?>(null) }
                    val pressed = pressedRoute == selectedTopRoute
                    LaunchedEffect(selectedIndex) {
                        indicatorIndex.animateTo(
                            targetValue = selectedIndex.toFloat(),
                            animationSpec = spring(dampingRatio = 0.72f, stiffness = 500f),
                        )
                    }
                    val travel = abs(selectedIndex.toFloat() - indicatorIndex.value)
                    val stretch = if (dragging) 0.12f else min(0.16f, travel * 0.16f)
                    val pressScale by animateFloatAsState(
                        targetValue = if (pressed && !dragging) 1.06f else 1f,
                        animationSpec = spring(dampingRatio = 0.68f, stiffness = 600f),
                        label = "navigation-press",
                    )
                    val indicatorColor = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.72f)
                    Box(
                        Modifier
                            .offset {
                                IntOffset((itemWidthPx * indicatorIndex.value).roundToInt(), 0)
                            }
                            .width(itemWidth)
                            .fillMaxHeight()
                            .padding(horizontal = 6.dp, vertical = 6.dp)
                            .graphicsLayer {
                                scaleX = pressScale * (1f + stretch)
                                scaleY = pressScale * (1f - stretch * 0.35f)
                            }
                            .background(indicatorColor, CircleShape),
                    )
                    Row(
                        Modifier.fillMaxSize(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        topLevels.forEach { item ->
                            LiquidNavigationItem(
                                item = item,
                                selected = selectedTopRoute == item.route,
                                onClick = {
                                    if (selectedTopRoute == item.route) {
                                        tabReselectVersion++
                                    } else {
                                        onTabChange(if (item.route == "reading") readingRoute else item.route)
                                    }
                                },
                                onPressChange = { isPressed ->
                                    if (isPressed) {
                                        pressedRoute = item.route
                                    } else if (pressedRoute == item.route) {
                                        pressedRoute = null
                                    }
                                },
                                onDragStart = {
                                    dragging = true
                                    coroutineScope.launch { indicatorIndex.stop() }
                                },
                                onDrag = { amount ->
                                    coroutineScope.launch {
                                        indicatorIndex.snapTo(
                                            (indicatorIndex.value + amount / itemWidthPx)
                                                .coerceIn(0f, (topLevels.size - 1).toFloat()),
                                        )
                                    }
                                },
                                onDragEnd = {
                                    dragging = false
                                    val target = indicatorIndex.value.roundToInt().coerceIn(topLevels.indices)
                                    if (target == selectedIndex) {
                                        coroutineScope.launch {
                                            indicatorIndex.animateTo(
                                                targetValue = target.toFloat(),
                                                animationSpec = spring(dampingRatio = 0.72f, stiffness = 500f),
                                            )
                                        }
                                    } else {
                                        onTabChange(
                                            topLevels[target].route.let { route ->
                                                if (route == "reading") readingRoute else route
                                            },
                                        )
                                    }
                                },
                                onDragCancel = {
                                    dragging = false
                                    coroutineScope.launch {
                                        indicatorIndex.animateTo(
                                            targetValue = selectedIndex.toFloat(),
                                            animationSpec = spring(dampingRatio = 0.72f, stiffness = 500f),
                                        )
                                    }
                                },
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }
        }
    }
}
private val ReadingTabHeight = 52.dp

@Composable
private fun ReadingSubTabs(
    selectedRoute: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val background = MaterialTheme.colorScheme.background
    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    colorStops = arrayOf(
                        0f to background.copy(alpha = 0.96f),
                        0.72f to background.copy(alpha = 0.84f),
                        1f to Color.Transparent,
                    ),
                ),
            )
            .padding(start = 16.dp, end = 16.dp, top = statusTop + 6.dp, bottom = 2.dp),
    ) {
        ExpressiveTabBar(
            tabs = readingTabs.map { stringResource(it.labelRes) },
            selectedIndex = readingRoutes.indexOf(selectedRoute).coerceAtLeast(0),
            onSelect = { index -> onSelect(readingRoutes[index]) },
            containerColor = MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.92f),
        )
    }
}


@Composable
private fun LiquidNavigationItem(
    item: TopLevel,
    selected: Boolean,
    onClick: () -> Unit,
    onPressChange: (Boolean) -> Unit,
    onDragStart: () -> Unit,
    onDrag: (Float) -> Unit,
    onDragEnd: () -> Unit,
    onDragCancel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val contentColor by animateColorAsState(
        targetValue = if (selected) {
            MaterialTheme.colorScheme.onSecondaryContainer
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = tween(durationMillis = 150),
        label = "navigation-content",
    )
    val interactionSource = remember { MutableInteractionSource() }
    val interactionPressed by interactionSource.collectIsPressedAsState()
    LaunchedEffect(selected, interactionPressed) {
        onPressChange(selected && interactionPressed)
    }
    val iconScale by animateFloatAsState(
        targetValue = if (selected) 1.06f else 1f,
        animationSpec = spring(dampingRatio = 0.62f, stiffness = 520f),
        label = "navigation-icon-scale",
    )
    Column(
        modifier = modifier
            .fillMaxSize()
            .clip(CircleShape)
            .selectable(
                selected = selected,
                onClick = onClick,
                role = Role.Tab,
                interactionSource = interactionSource,
                indication = null,
            )
            .pointerInput(selected) {
                if (selected) {
                    detectHorizontalDragGestures(
                        onDragStart = { onDragStart() },
                        onDragEnd = onDragEnd,
                        onDragCancel = onDragCancel,
                        onHorizontalDrag = { _, amount -> onDrag(amount) },
                    )
                }
            },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(
            imageVector = if (selected) item.selectedIcon else item.icon,
            contentDescription = null,
            tint = contentColor,
            modifier = Modifier.size(24.dp).graphicsLayer {
                scaleX = iconScale
                if (item.route == "reading") {
                    if (selected) {
                        // NOTE: Filled.AutoStories 外框为 y=1…20.65，Outlined 为 y=0.5…20，校正高度与中心。
                        scaleY = iconScale * (130f / 131f)
                        translationY = -0.584.dp.toPx()
                    } else {
                        // NOTE: Outlined 的主体书页视觉基线较高，以书页顶端为锚点拉高，避免切换时底部缩短。
                        transformOrigin = TransformOrigin(0.5f, 1f / 6f)
                        scaleY = iconScale * 1.08f
                    }
                } else {
                    scaleY = iconScale
                }
            },
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = stringResource(item.labelRes),
            color = contentColor,
            style = MaterialTheme.typography.labelMedium.copy(
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            ),
        )
    }
}
