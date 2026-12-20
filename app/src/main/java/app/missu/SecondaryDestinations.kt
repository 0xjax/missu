package app.missu

import android.net.Uri
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.composable
import androidx.navigation.navArgument
import app.missu.data.api.LocalAppDependencies
import app.missu.data.api.MissavApi
import app.missu.data.api.VideoListOptions
import app.missu.data.comic.ComicRepository
import app.missu.data.comic.ComicSource
import app.missu.data.literature.LiteratureFilter
import app.missu.data.literature.LiteraturePackManager
import app.missu.data.literature.LiteratureRepository
import app.missu.data.novel.EnglishWordTranslator
import app.missu.data.novel.NovelRepository
import app.missu.data.novel.NovelSource
import app.missu.data.store.VideoSourceStore
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoRepository
import app.missu.data.video.VideoSource
import app.missu.data.store.AppLanguage
import app.missu.data.store.ColorSource
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryEntry
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.ComicPreferencesStore
import app.missu.data.store.ComicSourceStore
import app.missu.data.store.HistoryStore
import app.missu.data.store.ListHistoryEntry
import app.missu.data.store.ListHistoryStore
import app.missu.data.store.ListQueryStore
import app.missu.data.store.ListSortStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.NovelHistoryEntry
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.NovelSourceStore
import app.missu.data.store.ReaderPreferencesStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.SettingsStore
import app.missu.data.store.ThemeMode
import app.missu.data.store.UsageStatsStore
import app.missu.data.store.VideoFavoriteStore
import app.missu.ui.account.AccountScreen
import app.missu.ui.account.AuthUiState
import app.missu.ui.account.AuthViewModel
import app.missu.ui.account.LoginScreen
import app.missu.R
import app.missu.ui.common.text
import app.missu.ui.components.ContentLibraryButton
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.PageSurface
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.ProvideHeroVisibility
import app.missu.ui.comics.ComicDetailScreen
import app.missu.ui.comics.ComicDetailUiState
import app.missu.ui.comics.ComicLibraryScreen
import app.missu.ui.comics.ComicDetailViewModel
import app.missu.ui.comics.ComicNavigationScreen
import app.missu.ui.comics.ComicNavigationViewModel
import app.missu.ui.comics.ComicReaderScreen
import app.missu.ui.comics.ComicReaderUiState
import app.missu.ui.comics.ComicReaderViewModel
import app.missu.ui.detail.DetailScreen
import app.missu.ui.detail.DetailViewModel
import app.missu.ui.history.VideoLibraryScreen
import app.missu.ui.history.HistoryViewModel
import app.missu.ui.home.ArticleScreen
import app.missu.ui.home.GuideScreen
import app.missu.ui.home.SupportScreen
import app.missu.ui.home.guideById
import app.missu.data.model.VideoListQuery
import app.missu.ui.list.AutoLoadVideoList
import app.missu.ui.list.VideoListScreen
import app.missu.ui.list.VideoListUiState
import app.missu.ui.list.VideoListViewModel
import app.missu.ui.playlists.PlaylistDetailScreen
import app.missu.ui.playlists.PlaylistDetailViewModel
import app.missu.ui.playlists.PlaylistEditScreen
import app.missu.ui.playlists.PlaylistEditViewModel
import app.missu.ui.playlists.PlaylistsViewModel
import app.missu.ui.playlists.PlaylistsUiState
import app.missu.ui.library.LibraryItem
import app.missu.ui.library.LibraryMedia
import app.missu.ui.library.UnifiedLibraryScreen
import app.missu.ui.saved.SavedUiState
import app.missu.ui.saved.SavedViewModel
import app.missu.ui.search.SearchBody
import app.missu.ui.search.SearchHost
import app.missu.ui.search.SearchUiState
import app.missu.ui.search.SearchViewModel
import app.missu.ui.settings.LiteraturePackViewModel
import app.missu.ui.settings.SettingsScreen
import app.missu.ui.usage.UsageStatsScreen
import app.missu.ui.videos.HOT_PATH
import app.missu.ui.videos.VideoCategoryViewModel
import app.missu.ui.videos.VideoNavigationScreen
import app.missu.ui.videos.VideoNavigationViewModel
import app.missu.ui.videos.VideoSection
import app.missu.ui.videos.VideoSourceBrowseScreen
import app.missu.ui.videos.VideoSourceDetailScreen
import app.missu.ui.videos.VideoSourceDetailUiState
import app.missu.ui.videos.VideoSourceDetailViewModel
import app.missu.ui.videos.VideoSourceTagSearchScreen
import app.missu.ui.videos.VideoSourceTagSearchViewModel
import app.missu.ui.literature.LiteratureDetailUiState
import app.missu.ui.literature.LiteratureDetailViewModel
import app.missu.ui.literature.LiteratureNavigationScreen
import app.missu.ui.literature.LiteratureScreen
import app.missu.ui.literature.LiteratureUiState
import app.missu.ui.literature.LiteratureViewModel
import app.missu.ui.literature.LiteratureLibraryScreen
import app.missu.ui.novels.NovelDetailScreen
import app.missu.ui.novels.NovelDetailUiState
import app.missu.ui.novels.NovelDetailViewModel
import app.missu.ui.novels.NovelHistoryScreen
import app.missu.ui.novels.NovelNavigationScreen
import app.missu.ui.novels.NovelNavigationViewModel
import app.missu.ui.novels.NovelReaderScreen
import app.missu.ui.novels.NovelReaderUiState
import app.missu.ui.novels.NovelReaderViewModel

internal data class AppSettingsState(
    val appLanguage: AppLanguage,
    val themeMode: ThemeMode,
    val colorSource: ColorSource,
    val pureBlack: Boolean,
    val singleColumnVideos: Boolean,
    val comicColumns: Int,
    val novelColumns: Int,
    val continuousReminderEnabled: Boolean,
    val continuousReminderMinutes: Int,
)

internal data class AppSettingsActions(
    val onAppLanguageChange: (AppLanguage) -> Unit,
    val onThemeModeChange: (ThemeMode) -> Unit,
    val onColorSourceChange: (ColorSource) -> Unit,
    val onPureBlackChange: (Boolean) -> Unit,
    val onSingleColumnVideosChange: (Boolean) -> Unit,
    val onComicColumnsChange: (Int) -> Unit,
    val onNovelColumnsChange: (Int) -> Unit,
    val onContinuousReminderEnabledChange: (Boolean) -> Unit,
    val onContinuousReminderMinutesChange: (Int) -> Unit,
)

internal fun NavGraphBuilder.secondaryDestinations(
    navController: NavHostController,
    backStackEntry: State<NavBackStackEntry?>,
    tabRoute: State<String>,
    api: MissavApi,
    videoRepository: VideoRepository,
    comicRepository: ComicRepository,
    novelRepository: NovelRepository,
    literatureRepository: LiteratureRepository,
    literaturePackManager: LiteraturePackManager,
    settings: SettingsStore,
    settingsState: AppSettingsState,
    settingsActions: AppSettingsActions,
    historyStore: HistoryStore,
    listHistoryStore: ListHistoryStore,
    searchHistory: SearchHistoryStore,
    comicSearchHistory: SearchHistoryStore,
    novelSearchHistory: SearchHistoryStore,
    comicHistoryStore: ComicHistoryStore,
    comicFavoriteStore: ComicFavoriteStore,
    novelFavoriteStore: NovelFavoriteStore,
    novelHistoryStore: NovelHistoryStore,
    videoFavoriteStore: VideoFavoriteStore,
    readerPreferencesStore: ReaderPreferencesStore,
    literatureHistoryStore: LiteratureHistoryStore,
    listSortStore: ListSortStore,
    listQueryStore: ListQueryStore,
    literatureStore: LiteratureStore,
    usageStats: UsageStatsStore,
    auth: AuthViewModel,
    onGoBack: () -> Unit,
    onOpenDetail: (String, String?, String) -> Unit,
    onOpenList: (String, String) -> Unit,
    onOpenListQuery: (VideoListQuery, String) -> Unit,
    onOpenComic: (ComicSource, String) -> Unit,
    onOpenNovel: (NovelSource, String) -> Unit,
) {
    composable("novel-browse") {
        val context = LocalContext.current
        val novelSourceStore = remember { NovelSourceStore(context.applicationContext) }
        val viewModel: NovelNavigationViewModel = viewModel(
            factory = missuViewModelFactory {
                NovelNavigationViewModel(novelRepository, novelSourceStore, novelSearchHistory)
            },
        )
        val source by viewModel.source.collectAsStateWithLifecycle()
        val feed by viewModel.feed.collectAsStateWithLifecycle()
        val novelState by viewModel.listState.collectAsStateWithLifecycle()
        val novelSearchState by viewModel.searchState.collectAsStateWithLifecycle()
        val novelAggregateState by viewModel.aggregateSearchState.collectAsStateWithLifecycle()
        val novelSearchScope by viewModel.searchScope.collectAsStateWithLifecycle()
        val novelKeyword by viewModel.keyword.collectAsStateWithLifecycle()
        val novelRecent by viewModel.recent.collectAsStateWithLifecycle()
        val novelBrowseFilters by viewModel.browseFilters.collectAsStateWithLifecycle()
        val novelSearchFilters by viewModel.searchFilters.collectAsStateWithLifecycle()
        val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        PageSurface(contentInset = false) {
            CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
                NovelNavigationScreen(
                    sources = viewModel.sources,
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
                    onBrowseFilterChange = viewModel::setBrowseFilter,
                    onSearchFilterChange = viewModel::setSearchFilter,
                    onSourceChange = viewModel::setSource,
                    onFeedChange = viewModel::setFeed,
                    onLoad = viewModel::load,
                    onLoadMore = { viewModel.loadMore() },
                    onRetry = viewModel::refresh,
                    onSearch = viewModel::search,
                    onClearSearch = viewModel::clearSearch,
                    onClearSearchHistory = viewModel::clearSearchHistory,
                    onSearchScopeChange = viewModel::setSearchScope,
                    onOpenSourceSearch = viewModel::openSourceSearch,
                    onRetrySourceSearch = viewModel::retrySourceSearch,
                    onSearchLoadMore = { viewModel.loadMore(search = true) },
                    onOpen = onOpenNovel,
                    libraryAction = {
                        ContentLibraryButton(
                            contentDescription = stringResource(R.string.novel_history_title),
                            onClick = { navController.navigate("novel-library") },
                        )
                    },
                    onColumnsChange = settingsActions.onNovelColumnsChange,
                    onBack = onGoBack,
                )
            }
        }
    }

    composable("comic-browse") {
        val context = LocalContext.current
        val comicSourceStore = remember { ComicSourceStore(context.applicationContext) }
        val viewModel: ComicNavigationViewModel = viewModel(
            factory = missuViewModelFactory {
                ComicNavigationViewModel(comicRepository, comicSourceStore, comicSearchHistory)
            },
        )
        val source by viewModel.source.collectAsStateWithLifecycle()
        val feed by viewModel.feed.collectAsStateWithLifecycle()
        val comicBrowseFilters by viewModel.browseFilters.collectAsStateWithLifecycle()
        val comicState by viewModel.listState.collectAsStateWithLifecycle()
        val comicSearchState by viewModel.searchState.collectAsStateWithLifecycle()
        val comicAggregateState by viewModel.aggregateSearchState.collectAsStateWithLifecycle()
        val comicSearchScope by viewModel.searchScope.collectAsStateWithLifecycle()
        val comicKeyword by viewModel.keyword.collectAsStateWithLifecycle()
        val comicRecent by viewModel.recent.collectAsStateWithLifecycle()
        val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        PageSurface(contentInset = false) {
            CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
                ComicNavigationScreen(
                    source = source,
                    feed = feed,
                    browseFilters = comicBrowseFilters,
                    state = comicState,
                    searchState = comicSearchState,
                    aggregateSearchState = comicAggregateState,
                    searchScope = comicSearchScope,
                    keyword = comicKeyword,
                    recent = comicRecent,
                    onSourceChange = viewModel::setSource,
                    onFeedChange = viewModel::setFeed,
                    onBrowseFilterChange = viewModel::setBrowseFilter,
                    onLoad = viewModel::load,
                    onLoadMore = { viewModel.loadMore() },
                    onRetry = viewModel::refresh,
                    onSearch = viewModel::search,
                    onClearSearch = viewModel::clearSearch,
                    onClearSearchHistory = viewModel::clearSearchHistory,
                    onSearchScopeChange = viewModel::setSearchScope,
                    onOpenSourceSearch = viewModel::openSourceSearch,
                    onRetrySourceSearch = viewModel::retrySourceSearch,
                    onSearchLoadMore = { viewModel.loadMore(search = true) },
                    onOpen = onOpenComic,
                    libraryAction = {
                        ContentLibraryButton(
                            contentDescription = stringResource(R.string.comic_history_title),
                            onClick = { navController.navigate("comic-library") },
                        )
                    },
                    onColumnsChange = settingsActions.onComicColumnsChange,
                    onBack = onGoBack,
                )
            }
        }
    }

    composable("literature-browse") {
        val viewModel: LiteratureViewModel = viewModel(
            factory = missuViewModelFactory {
                LiteratureViewModel(literatureRepository, literatureStore)
            },
        )
        val literatureState by viewModel.state.collectAsStateWithLifecycle()
        val query by viewModel.query.collectAsStateWithLifecycle()
        val filter by viewModel.filter.collectAsStateWithLifecycle()
        val sort by viewModel.sort.collectAsStateWithLifecycle()
        val favorites by literatureStore.favorites.collectAsStateWithLifecycle()
        val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        val adaptive = LocalAdaptiveLayout.current
        PageSurface(contentInset = false) {
            CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
                if (adaptive.useTwoPane) {
                    var selectedWorkId by rememberSaveable { mutableStateOf<String?>(null) }
                    Row(Modifier.fillMaxSize()) {
                        Box(
                            Modifier
                                .width((adaptive.widthDp * 0.36f).coerceIn(320.dp, 390.dp))
                                .fillMaxHeight(),
                        ) {
                            LiteratureNavigationScreen(
                                literatureState = literatureState,
                                query = query,
                                filter = filter,
                                sort = sort,
                                favorites = favorites,
                                onQueryChange = viewModel::setQuery,
                                onFilterChange = viewModel::setFilter,
                                onSortChange = viewModel::setSort,
                                onToggleFavorite = literatureStore::toggleFavorite,
                                onLoadMore = viewModel::loadMore,
                                onRetry = viewModel::refresh,
                                onOpenLiterature = { selectedWorkId = it },
                                libraryAction = {
                                    ContentLibraryButton(
                                        contentDescription = stringResource(R.string.literature_library_title),
                                        onClick = { navController.navigate("literature-library") },
                                    )
                                },
                                onBack = onGoBack,
                                selectedWorkId = selectedWorkId,
                                forceSingleColumn = true,
                                collapseSearchOnOpen = true,
                            )
                        }
                        PaneDivider()
                        Box(Modifier.weight(1f).fillMaxHeight()) {
                            PageSurface(card = false, contentInset = true) {
                                val activeId = selectedWorkId
                                if (activeId == null) {
                                    EmptyHint(
                                        icon = Icons.Outlined.AutoStories,
                                        title = stringResource(R.string.literature_select_prompt_title),
                                        subtitle = stringResource(R.string.literature_select_prompt_subtitle),
                                    )
                                } else {
                                    val detailViewModel: LiteratureDetailViewModel = viewModel(
                                        key = "literature-pane-$activeId",
                                        factory = missuViewModelFactory {
                                            LiteratureDetailViewModel(literatureRepository, activeId)
                                        },
                                    )
                                    val detailState by detailViewModel.state.collectAsStateWithLifecycle()
                                    LaunchedEffect(activeId) { detailViewModel.loadIfNeeded() }
                                    when (val current = detailState) {
                                        LiteratureDetailUiState.Loading -> LoadingHint()
                                        is LiteratureDetailUiState.Error ->
                                            ErrorHint(current.message.text(), detailViewModel::load)
                                        is LiteratureDetailUiState.Content -> {
                                            LaunchedEffect(current.work.id) {
                                                literatureHistoryStore.record(current.work)
                                            }
                                            LiteratureScreen(
                                                work = current.work,
                                                favorite = current.work.id in favorites,
                                                onToggleFavorite = {
                                                    literatureStore.toggleFavorite(current.work.id)
                                                },
                                                onBack = null,
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                } else {
                    LiteratureNavigationScreen(
                        literatureState = literatureState,
                        query = query,
                        filter = filter,
                        sort = sort,
                        favorites = favorites,
                        onQueryChange = viewModel::setQuery,
                        onFilterChange = viewModel::setFilter,
                        onSortChange = viewModel::setSort,
                        onToggleFavorite = literatureStore::toggleFavorite,
                        onLoadMore = viewModel::loadMore,
                        onRetry = viewModel::refresh,
                        onOpenLiterature = { navController.navigate("literature/$it") },
                        libraryAction = {
                            ContentLibraryButton(
                                contentDescription = stringResource(R.string.literature_library_title),
                                onClick = { navController.navigate("literature-library") },
                            )
                        },
                        onBack = onGoBack,
                    )
                }
            }
        }
    }

    composable("video-category/{categoryId}") { entry ->
        val category = VideoCategory.fromId(entry.arguments?.getString("categoryId").orEmpty())
        val context = LocalContext.current
        val videoSourceStore = remember { VideoSourceStore(context.applicationContext) }
        val categoryViewModel: VideoCategoryViewModel = viewModel(
            key = "video-category-${category.id}",
            factory = missuViewModelFactory {
                VideoCategoryViewModel(category, videoRepository, videoSourceStore, searchHistory)
            },
        )
        val currentSource by categoryViewModel.source.collectAsStateWithLifecycle()
        val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()

        if (currentSource == VideoSource.MISSAV) {
            val videoNavigationViewModel: VideoNavigationViewModel = viewModel(
                factory = missuViewModelFactory { VideoNavigationViewModel(api) },
            )
            val searchViewModel: SearchViewModel = viewModel(
                factory = missuViewModelFactory { SearchViewModel(api, searchHistory, listQueryStore) },
            )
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

            ProvideHeroVisibility(this, namespace = "video-category") {
                PageSurface(contentInset = false) {
                    CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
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
                                    sources = categoryViewModel.sources,
                                    currentSource = currentSource,
                                    onSourceChange = categoryViewModel::setSource,
                                    initialSection = VideoSection.HOT,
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
                                    onBack = onGoBack,
                                )
                            } else {
                                SearchBody(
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
        } else {
            val listState by categoryViewModel.listState.collectAsStateWithLifecycle()
            val refreshing by categoryViewModel.refreshing.collectAsStateWithLifecycle()
            val browseFilters by categoryViewModel.browseFilters.collectAsStateWithLifecycle()
            val searchState by categoryViewModel.searchState.collectAsStateWithLifecycle()
            val searchFilters by categoryViewModel.searchFilters.collectAsStateWithLifecycle()
            val aggregateState by categoryViewModel.aggregateSearchState.collectAsStateWithLifecycle()
            val searchScope by categoryViewModel.searchScope.collectAsStateWithLifecycle()
            val keyword by categoryViewModel.keyword.collectAsStateWithLifecycle()
            val recent by categoryViewModel.recent.collectAsStateWithLifecycle()

            ProvideHeroVisibility(this, namespace = "video-category") {
                PageSurface(contentInset = false) {
                    CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
                        VideoSourceBrowseScreen(
                            sources = categoryViewModel.sources,
                            source = currentSource,
                            state = listState,
                            refreshing = refreshing,
                            browseFilters = browseFilters,
                            searchState = searchState,
                            searchFilters = searchFilters,
                            aggregateSearchState = aggregateState,
                            searchScope = searchScope,
                            keyword = keyword,
                            recent = recent,
                            onSourceChange = categoryViewModel::setSource,
                            onBrowseFilterChange = categoryViewModel::setBrowseFilter,
                            onSearchFilterChange = categoryViewModel::setSearchFilter,
                            onLoad = categoryViewModel::load,
                            onRefresh = categoryViewModel::refresh,
                            onLoadMore = { categoryViewModel.loadMore(search = false) },
                            onSearch = categoryViewModel::search,
                            onClearSearch = categoryViewModel::clearSearch,
                            onClearSearchHistory = categoryViewModel::clearSearchHistory,
                            onSearchScopeChange = categoryViewModel::setSearchScope,
                            onOpenSourceSearch = categoryViewModel::openSourceSearch,
                            onRetrySourceSearch = categoryViewModel::retrySourceSearch,
                            onSearchLoadMore = { categoryViewModel.loadMore(search = true) },
                            onOpen = { src, item ->
                                navController.navigate(
                                    videoSourceDetailRoute(
                                        src.id,
                                        item.id,
                                        item.title,
                                        item.coverUrl,
                                        item.duration,
                                    ),
                                )
                            },
                            libraryAction = {
                                ContentLibraryButton(
                                    contentDescription = stringResource(R.string.video_library_title),
                                    onClick = { navController.navigate("video-library") },
                                )
                            },
                            onBack = onGoBack,
                        )
                    }
                }
            }
        }
    }

    composable(
        route = "video-source-detail/{sourceId}/{videoId}?title={title}&cover={cover}&dur={dur}",
        arguments = listOf(
            navArgument("title") { type = NavType.StringType; defaultValue = "" },
            navArgument("cover") { type = NavType.StringType; defaultValue = "" },
            navArgument("dur") { type = NavType.StringType; defaultValue = "" },
        ),
    ) { entry ->
        val sourceId = entry.arguments?.getString("sourceId").orEmpty()
        val videoId = entry.arguments?.getString("videoId").orEmpty()
        val title = entry.arguments?.getString("title").orEmpty()
        val cover = entry.arguments?.getString("cover").orEmpty().ifEmpty { null }
        val duration = entry.arguments?.getString("dur").orEmpty().ifEmpty { null }
        val source = VideoSource.fromId(sourceId) ?: VideoSource.BAOFENG
        val detailViewModel: VideoSourceDetailViewModel = viewModel(
            key = "video-source-detail-$sourceId-$videoId",
            factory = missuViewModelFactory {
                VideoSourceDetailViewModel(videoRepository, historyStore, source, videoId, duration)
            },
        )
        val detailState by detailViewModel.state.collectAsStateWithLifecycle()
        val videoFavorites by videoFavoriteStore.entries.collectAsStateWithLifecycle()
        val activeDetail = (detailState as? VideoSourceDetailUiState.Content)?.detail
        val activeVideoId = activeDetail?.id ?: videoId
        val isFavorite = videoFavorites.any { it.source == source && it.videoId == activeVideoId }
        val isCurrent = backStackEntry.value?.id == entry.id
        val previousRoute = navController.previousBackStackEntry?.destination?.route
            ?.substringBefore('?')
            ?.substringBefore('/')
        val heroSource = if (previousRoute == TABS_ROUTE || previousRoute.isNullOrEmpty()) {
            tabRoute.value
        } else {
            previousRoute
        }
        ProvideHeroVisibility(this, namespace = heroSource) {
            PageSurface(contentInset = false) {
                VideoSourceDetailScreen(
                    source = source,
                    videoId = videoId,
                    state = detailState,
                    fallbackTitle = title,
                    fallbackCover = cover,
                    isCurrent = isCurrent,
                    isFavorite = isFavorite,
                    onToggleFavorite = {
                        activeDetail?.let { detail ->
                            val sameAsEntry = detail.id == videoId
                            videoFavoriteStore.toggle(
                                source = source,
                                detail = detail,
                                fallbackCover = if (sameAsEntry) cover else detail.coverUrl,
                                duration = if (sameAsEntry) duration else detail.duration,
                            )
                        }
                    },
                    onRetry = detailViewModel::load,
                    onSelectEpisode = detailViewModel::selectEpisode,
                    onPositionReport = detailViewModel::reportPosition,
                    onDurationAvailable = detailViewModel::reportDuration,
                    onSearchTag = { tag ->
                        navController.navigate(
                            "video-source-search/${Uri.encode(source.id)}/${Uri.encode(tag)}?tag=true",
                        )
                    },
                    onSearchPublisher = { publisher ->
                        navController.navigate(
                            "video-source-search/${Uri.encode(source.id)}/${Uri.encode(publisher)}?tag=false",
                        )
                    },
                )
            }
        }
    }

    composable(
        route = "video-source-search/{sourceId}/{query}?tag={tag}",
        arguments = listOf(
            navArgument("sourceId") { type = NavType.StringType },
            navArgument("query") { type = NavType.StringType },
            navArgument("tag") { type = NavType.BoolType; defaultValue = false },
        ),
    ) { entry ->
        val sourceId = entry.arguments?.getString("sourceId").orEmpty()
        val query = Uri.decode(entry.arguments?.getString("query").orEmpty())
        val isTag = entry.arguments?.getBoolean("tag") ?: false
        val source = VideoSource.fromId(sourceId) ?: VideoSource.HANIME1
        val context = LocalContext.current
        val videoSourceStore = remember { VideoSourceStore(context.applicationContext) }
        val searchViewModel: VideoSourceTagSearchViewModel = viewModel(
            key = "video-source-search-$sourceId-$isTag-$query",
            factory = missuViewModelFactory {
                VideoSourceTagSearchViewModel(videoRepository, videoSourceStore, source, query, isTag)
            },
        )
        val searchState by searchViewModel.state.collectAsStateWithLifecycle()
        val searchFilters by searchViewModel.filters.collectAsStateWithLifecycle()
        val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        ProvideHeroVisibility(this, namespace = "video-source-search") {
            PageSurface(contentInset = false) {
                CompositionLocalProvider(LocalFloatingNavigationBarInset provides navBottom) {
                    VideoSourceTagSearchScreen(
                        source = source,
                        query = query,
                        state = searchState,
                        filters = searchFilters,
                        onFilterChange = searchViewModel::setFilter,
                        onRetry = searchViewModel::retry,
                        onLoadMore = searchViewModel::loadMore,
                        onOpen = { item ->
                            navController.navigate(
                                videoSourceDetailRoute(
                                    source.id,
                                    item.id,
                                    item.title,
                                    item.coverUrl,
                                    item.duration,
                                ),
                            )
                        },
                        onBack = onGoBack,
                    )
                }
            }
        }
    }

    composable("video-account") {
        val state by auth.state.collectAsStateWithLifecycle()
        PageSurface {
            AccountScreen(
                state = state,
                onLogin = { navController.navigate("login") },
                onLogout = auth::logout,
                onBack = onGoBack,
            )
        }
    }

    composable("login") {
        val loginState by auth.loginState.collectAsStateWithLifecycle()
        PageSurface {
            LoginScreen(
                state = loginState,
                onSubmit = { email, password -> auth.login(email, password, onGoBack) },
                onBack = {
                    auth.clearLoginError()
                    onGoBack()
                },
            )
        }
    }

    composable("literature/{id}") { entry ->
        val id = entry.arguments?.getString("id").orEmpty()
        val viewModel: LiteratureDetailViewModel = viewModel(
            key = "literature-$id",
            factory = missuViewModelFactory { LiteratureDetailViewModel(literatureRepository, id) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val favorites by literatureStore.favorites.collectAsStateWithLifecycle()
        LaunchedEffect(id) { viewModel.loadIfNeeded() }
        PageSurface {
            when (val current = state) {
                LiteratureDetailUiState.Loading -> LoadingHint()
                is LiteratureDetailUiState.Error -> ErrorHint(current.message.text(), viewModel::load)
                is LiteratureDetailUiState.Content -> {
                    LaunchedEffect(current.work.id) { literatureHistoryStore.record(current.work) }
                    LiteratureScreen(
                        work = current.work,
                        favorite = current.work.id in favorites,
                        onToggleFavorite = { literatureStore.toggleFavorite(current.work.id) },
                        onBack = onGoBack,
                    )
                }
            }
        }
    }

    composable("literature-library") {
        val favoritesViewModel: LiteratureViewModel = viewModel(
            factory = missuViewModelFactory {
                LiteratureViewModel(literatureRepository, literatureStore, LiteratureFilter.FAVORITES)
            },
        )
        val packViewModel: LiteraturePackViewModel = viewModel(
            factory = missuViewModelFactory { LiteraturePackViewModel(literaturePackManager) },
        )
        val entries by literatureHistoryStore.entries.collectAsStateWithLifecycle()
        val favoritesState by favoritesViewModel.state.collectAsStateWithLifecycle()
        val favorites by literatureStore.favorites.collectAsStateWithLifecycle()
        val packState by packViewModel.state.collectAsStateWithLifecycle()
        PageSurface {
            LiteratureLibraryScreen(
                entries = entries,
                favoritesState = favoritesState,
                favorites = favorites,
                literaturePackState = packState,
                onToggleFavorite = literatureStore::toggleFavorite,
                onLoadMoreFavorites = favoritesViewModel::loadMore,
                onRetryFavorites = favoritesViewModel::refresh,
                onOpen = { navController.navigate("literature/$it") },
                onClearHistory = literatureHistoryStore::clear,
                onLiteraturePackDownload = packViewModel::download,
                onLiteraturePackCancel = packViewModel::cancelDownload,
                onLiteraturePackRemove = packViewModel::useCore,
                onBack = onGoBack,
            )
        }
    }

    composable("support") {
        val article = LocalAppDependencies.current.articleRepository.articles.firstOrNull()
        val openArticle: (() -> Unit)? = article?.let { current ->
            { navController.navigate("article/${current.id}") }
        }
        PageSurface {
            SupportScreen(onOpenArticle = openArticle, onBack = onGoBack)
        }
    }

    composable("guide/{id}") { entry ->
        guideById(entry.arguments?.getString("id").orEmpty())?.let { guide ->
            PageSurface {
                GuideScreen(guide = guide, onBack = onGoBack)
            }
        }
    }

    composable("article/{id}") { entry ->
        val id = entry.arguments?.getString("id").orEmpty()
        LocalAppDependencies.current.articleRepository.findById(id)?.let { article ->
            PageSurface {
                ArticleScreen(article = article, onBack = onGoBack)
            }
        }
    }

    composable("comic-library") {
        val entries by comicHistoryStore.entries.collectAsStateWithLifecycle()
        val favorites by comicFavoriteStore.entries.collectAsStateWithLifecycle()
        PageSurface {
            ComicLibraryScreen(
                entries = entries,
                favorites = favorites,
                comicColumns = settingsState.comicColumns,
                onOpen = { entry ->
                    navController.navigate(
                        "comic/reader?s=${Uri.encode(entry.source.id)}&m=${Uri.encode(entry.mangaId)}" +
                            "&c=${Uri.encode(entry.chapterId)}&t=${Uri.encode(entry.chapterTitle)}&p=${entry.page}",
                    )
                },
                onOpenFavorite = { entry ->
                    val history = entries.firstOrNull {
                        it.source == entry.source && it.mangaId == entry.mangaId
                    }
                    navController.navigate(
                        "comic/reader?s=${Uri.encode(entry.source.id)}&m=${Uri.encode(entry.mangaId)}" +
                            "&c=${Uri.encode(history?.chapterId.orEmpty())}" +
                            "&t=${Uri.encode(history?.chapterTitle.orEmpty())}&p=${history?.page ?: 0}",
                    )
                },
                onClear = comicHistoryStore::clear,
                onComicColumnsChange = settingsActions.onComicColumnsChange,
                onBack = onGoBack,
            )
        }
    }

    composable(
        route = "comic/detail?s={s}&id={id}",
        arguments = listOf(
            navArgument("s") { defaultValue = ComicSource.COPY.id },
            navArgument("id") { defaultValue = "" },
        ),
    ) { entry ->
        val source = ComicSource.fromId(entry.arguments?.getString("s").orEmpty())
        val id = Uri.decode(entry.arguments?.getString("id").orEmpty())
        val comicContext = LocalContext.current
        val comicPreferences = remember { ComicPreferencesStore(comicContext.applicationContext) }
        val viewModel: ComicDetailViewModel = viewModel(
            key = "comic-detail-${source.id}-$id",
            factory = missuViewModelFactory { ComicDetailViewModel(comicRepository, source, id, comicPreferences) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val chapterDescending by viewModel.chapterDescending.collectAsStateWithLifecycle()
        val comicFavorites by comicFavoriteStore.entries.collectAsStateWithLifecycle()
        val comicHistories by comicHistoryStore.entries.collectAsStateWithLifecycle()
        val lastComicRead = remember(comicHistories, source, id) {
            comicHistories.firstOrNull { it.source == source && it.mangaId == id }
        }
        LaunchedEffect(source, id) { viewModel.loadIfNeeded() }
        PageSurface {
            ComicDetailScreen(
                sourceName = source.displayName,
                state = state,
                chapterDescending = chapterDescending,
                favorite = comicFavorites.any { it.source == source && it.mangaId == id },
                lastRead = lastComicRead,
                onToggleFavorite = {
                    (state as? ComicDetailUiState.Content)?.detail?.let { comicFavoriteStore.toggle(source, it) }
                },
                onToggleChapterOrder = viewModel::toggleChapterOrder,
                onRetry = viewModel::load,
                onBack = onGoBack,
                onResumeReading = { history ->
                    navController.navigate(
                        "comic/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
                            "&c=${Uri.encode(history.chapterId)}&t=${Uri.encode(history.chapterTitle)}&p=${history.page}",
                    )
                },
                onOpenChapter = { chapter ->
                    (state as? ComicDetailUiState.Content)?.detail?.let { detail ->
                        comicHistoryStore.record(
                            ComicHistoryEntry(
                                source = source,
                                mangaId = id,
                                title = detail.title,
                                cover = detail.cover,
                                chapterId = chapter.id,
                                chapterTitle = chapter.title,
                                page = 0,
                                updatedAt = System.currentTimeMillis(),
                            ),
                        )
                    }
                    navController.navigate(
                        "comic/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
                            "&c=${Uri.encode(chapter.id)}&t=${Uri.encode(chapter.title)}&p=0",
                    )
                },
            )
        }
    }

    composable(
        route = "comic/reader?s={s}&m={m}&c={c}&t={t}&p={p}",
        arguments = listOf(
            navArgument("s") { defaultValue = ComicSource.COPY.id },
            navArgument("m") { defaultValue = "" },
            navArgument("c") { defaultValue = "" },
            navArgument("t") { defaultValue = "" },
            navArgument("p") { type = NavType.IntType; defaultValue = 0 },
        ),
    ) { entry ->
        val source = ComicSource.fromId(entry.arguments?.getString("s").orEmpty())
        val mangaId = Uri.decode(entry.arguments?.getString("m").orEmpty())
        val chapterId = Uri.decode(entry.arguments?.getString("c").orEmpty())
        val title = Uri.decode(entry.arguments?.getString("t").orEmpty())
        val initialPage = entry.arguments?.getInt("p") ?: 0
        val viewModel: ComicReaderViewModel = viewModel(
            key = "comic-reader-${source.id}-$mangaId",
            factory = missuViewModelFactory {
                ComicReaderViewModel(comicRepository, source, mangaId, chapterId, title, initialPage)
            },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val comicFavorites by comicFavoriteStore.entries.collectAsStateWithLifecycle()
        val comicReaderPrefs by readerPreferencesStore.comicPrefs.collectAsStateWithLifecycle()
        LaunchedEffect(source, chapterId) { viewModel.loadIfNeeded() }
        PageSurface(contentInset = false) {
            ComicReaderScreen(
                title = title,
                state = state,
                prefs = comicReaderPrefs,
                onUpdatePrefs = readerPreferencesStore::updateComic,
                onRetry = viewModel::load,
                onBack = onGoBack,
                onOpenChapter = viewModel::openChapter,
                onChapterChange = { detail, chapter, page ->
                    comicHistoryStore.record(
                        ComicHistoryEntry(
                            source = source,
                            mangaId = mangaId,
                            title = detail.title,
                            cover = detail.cover,
                            chapterId = chapter.id,
                            chapterTitle = chapter.title,
                            page = page,
                            updatedAt = System.currentTimeMillis(),
                        ),
                    )
                },
                favorite = comicFavorites.any { it.source == source && it.mangaId == mangaId },
                onToggleFavorite = { detail ->
                    if (detail.title.isNotBlank()) comicFavoriteStore.toggle(source, detail)
                },
                onOpenDetail = {
                    navController.navigate(
                        "comic/detail?s=${Uri.encode(source.id)}&id=${Uri.encode(mangaId)}",
                    )
                },
                onPageChange = { page ->
                    (state as? ComicReaderUiState.Content)?.let { current ->
                        comicHistoryStore.updatePosition(
                            source,
                            mangaId,
                            current.chapter.id,
                            current.chapter.title,
                            page,
                        )
                    }
                },
            )
        }
    }

    composable("novel-library") {
        val entries by novelHistoryStore.entries.collectAsStateWithLifecycle()
        val favorites by novelFavoriteStore.entries.collectAsStateWithLifecycle()
        PageSurface {
            NovelHistoryScreen(
                entries = entries,
                favorites = favorites,
                novelColumns = settingsState.novelColumns,
                onNovelColumnsChange = settingsActions.onNovelColumnsChange,
                onOpen = { entry ->
                    navController.navigate(
                        "novel/reader?s=${Uri.encode(entry.source.id)}&m=${Uri.encode(entry.novelId)}" +
                            "&c=${Uri.encode(entry.chapterId)}&t=${Uri.encode(entry.chapterTitle)}&p=${entry.paragraph}",
                    )
                },
                onClear = novelHistoryStore::clear,
                onOpenFavorite = { favorite ->
                    val history = entries.firstOrNull {
                        it.source == favorite.source && it.novelId == favorite.novelId
                    }
                    navController.navigate(
                        "novel/reader?s=${Uri.encode(favorite.source.id)}&m=${Uri.encode(favorite.novelId)}" +
                            "&c=${Uri.encode(history?.chapterId.orEmpty())}" +
                            "&t=${Uri.encode(history?.chapterTitle.orEmpty())}&p=${history?.paragraph ?: 0}",
                    )
                },
                onBack = onGoBack,
            )
        }
    }

    composable(
        route = "novel/detail?s={s}&id={id}",
        arguments = listOf(
            navArgument("s") { defaultValue = NovelSource.BANSHANREN.id },
            navArgument("id") { defaultValue = "" },
        ),
    ) { entry ->
        val source = NovelSource.fromId(entry.arguments?.getString("s").orEmpty())
        val id = Uri.decode(entry.arguments?.getString("id").orEmpty())
        val viewModel: NovelDetailViewModel = viewModel(
            key = "novel-detail-${source.id}-$id",
            factory = missuViewModelFactory { NovelDetailViewModel(novelRepository, source, id) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val favoriteEntries by novelFavoriteStore.entries.collectAsStateWithLifecycle()
        val novelHistories by novelHistoryStore.entries.collectAsStateWithLifecycle()
        val lastNovelRead = remember(novelHistories, source, id) {
            novelHistories.firstOrNull { it.source == source && it.novelId == id }
        }
        LaunchedEffect(source, id) { viewModel.loadIfNeeded() }
        PageSurface {
            NovelDetailScreen(
                sourceName = source.displayName,
                state = state,
                isFavorite = favoriteEntries.any { it.source == source && it.novelId == id },
                lastRead = lastNovelRead,
                onToggleFavorite = {
                    (state as? NovelDetailUiState.Content)?.detail?.let { novelFavoriteStore.toggle(source, it) }
                },
                onRetry = viewModel::load,
                onBack = onGoBack,
                onResumeReading = { history ->
                    navController.navigate(
                        "novel/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
                            "&c=${Uri.encode(history.chapterId)}&t=${Uri.encode(history.chapterTitle)}&p=${history.paragraph}",
                    )
                },
                onOpenChapter = { chapter ->
                    (state as? NovelDetailUiState.Content)?.detail?.let { detail ->
                        novelHistoryStore.record(
                            NovelHistoryEntry(
                                source = source,
                                novelId = id,
                                title = detail.title,
                                cover = detail.cover,
                                chapterId = chapter.id,
                                chapterTitle = chapter.title,
                                paragraph = 0,
                                updatedAt = System.currentTimeMillis(),
                            ),
                        )
                    }
                    navController.navigate(
                        "novel/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
                            "&c=${Uri.encode(chapter.id)}&t=${Uri.encode(chapter.title)}&p=0",
                    )
                },
            )
        }
    }

    composable(
        route = "novel/reader?s={s}&m={m}&c={c}&t={t}&p={p}",
        arguments = listOf(
            navArgument("s") { defaultValue = NovelSource.BANSHANREN.id },
            navArgument("m") { defaultValue = "" },
            navArgument("c") { defaultValue = "" },
            navArgument("t") { defaultValue = "" },
            navArgument("p") { type = NavType.IntType; defaultValue = 0 },
        ),
    ) { entry ->
        val source = NovelSource.fromId(entry.arguments?.getString("s").orEmpty())
        val novelId = Uri.decode(entry.arguments?.getString("m").orEmpty())
        val chapterId = Uri.decode(entry.arguments?.getString("c").orEmpty())
        val title = Uri.decode(entry.arguments?.getString("t").orEmpty())
        val initialParagraph = entry.arguments?.getInt("p") ?: 0
        val viewModel: NovelReaderViewModel = viewModel(
            key = "novel-reader-${source.id}-$novelId",
            factory = missuViewModelFactory {
                NovelReaderViewModel(
                    novelRepository,
                    source,
                    novelId,
                    chapterId,
                    title,
                    initialParagraph,
                    EnglishWordTranslator(),
                )
            },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val wordLookup by viewModel.wordLookup.collectAsStateWithLifecycle()
        val favoriteEntries by novelFavoriteStore.entries.collectAsStateWithLifecycle()
        val novelReaderPrefs by readerPreferencesStore.novelPrefs.collectAsStateWithLifecycle()
        LaunchedEffect(source, chapterId) { viewModel.loadIfNeeded() }
        PageSurface(contentInset = false) {
            NovelReaderScreen(
                title = title,
                state = state,
                prefs = novelReaderPrefs,
                onUpdatePrefs = readerPreferencesStore::updateNovel,
                wordLookupEnabled = source == NovelSource.ASURA,
                wordLookup = wordLookup,
                isFavorite = favoriteEntries.any { it.source == source && it.novelId == novelId },
                onToggleFavorite = {
                    (state as? NovelReaderUiState.Content)?.detail?.let { novelFavoriteStore.toggle(source, it) }
                },
                onRetry = viewModel::load,
                onBack = onGoBack,
                onOpenDetail = {
                    navController.navigate(
                        "novel/detail?s=${Uri.encode(source.id)}&id=${Uri.encode(novelId)}",
                    )
                },
                onOpenChapter = viewModel::openChapter,
                onChapterChange = { detail, chapter, paragraph ->
                    novelHistoryStore.record(
                        NovelHistoryEntry(
                            source = source,
                            novelId = novelId,
                            title = detail.title,
                            cover = detail.cover,
                            chapterId = chapter.id,
                            chapterTitle = chapter.title,
                            paragraph = paragraph,
                            updatedAt = System.currentTimeMillis(),
                        ),
                    )
                },
                onParagraphChange = { paragraph ->
                    (state as? NovelReaderUiState.Content)?.let { current ->
                        novelHistoryStore.updatePosition(
                            source,
                            novelId,
                            current.chapter.id,
                            current.chapter.title,
                            paragraph,
                        )
                    }
                },
                onLookupWord = viewModel::lookupWord,
                onDownloadWordTranslationModels = viewModel::downloadWordTranslationModels,
                onRetryWordLookup = viewModel::retryWordLookup,
                onDismissWordLookup = viewModel::dismissWordLookup,
            )
        }
    }

    composable(
        route = "library?tab={tab}",
        arguments = listOf(navArgument("tab") { type = NavType.IntType; defaultValue = 0 }),
    ) { entry ->
        PageSurface {
            UnifiedLibraryRouteContent(
                initialTab = entry.arguments?.getInt("tab") ?: 0,
                api = api,
                literatureRepository = literatureRepository,
                literatureStore = literatureStore,
                literatureHistoryStore = literatureHistoryStore,
                novelFavoriteStore = novelFavoriteStore,
                novelHistoryStore = novelHistoryStore,
                comicFavoriteStore = comicFavoriteStore,
                comicHistoryStore = comicHistoryStore,
                videoFavoriteStore = videoFavoriteStore,
                historyStore = historyStore,
                onOpen = { navController.navigate(it) },
                onBack = onGoBack,
            )
        }
    }

    composable("usage") {
        val days by usageStats.days.collectAsStateWithLifecycle()
        PageSurface {
            UsageStatsScreen(
                days = days,
                onClear = usageStats::clear,
                onBack = onGoBack,
            )
        }
    }

    composable("settings") {
        val currentSettings = settingsState
        PageSurface {
            SettingsScreen(
                appLanguage = currentSettings.appLanguage,
                themeMode = currentSettings.themeMode,
                colorSource = currentSettings.colorSource,
                pureBlack = currentSettings.pureBlack,
                onAppLanguageChange = settingsActions.onAppLanguageChange,
                onThemeModeChange = settingsActions.onThemeModeChange,
                onColorSourceChange = settingsActions.onColorSourceChange,
                onPureBlackChange = settingsActions.onPureBlackChange,
                onBack = onGoBack,
            )
        }
    }

    composable(
        route = "list?p={p}&t={t}&s={s}&f={f}",
        arguments = listOf(
            navArgument("p") { defaultValue = "/latest" },
            navArgument("t") { defaultValue = "" },
            navArgument("s") { defaultValue = "" },
            navArgument("f") { defaultValue = "" },
        ),
    ) { entry ->
        val path = Uri.decode(entry.arguments?.getString("p").orEmpty())
        val title = Uri.decode(entry.arguments?.getString("t").orEmpty())
            .ifEmpty { stringResource(R.string.list_default_title) }
        var sort by rememberSaveable {
            mutableStateOf(VideoListOptions.Sort.fromKey(entry.arguments?.getString("s")))
        }
        var filter by rememberSaveable {
            mutableStateOf(VideoListOptions.Filter.fromKey(entry.arguments?.getString("f")))
        }
        val query = remember(path, sort, filter) { VideoListQuery(path, sort = sort, filter = filter) }
        LaunchedEffect(query, title) {
            listHistoryStore.record(ListHistoryEntry(title, query, System.currentTimeMillis()))
        }
        val viewModel: VideoListViewModel = viewModel(
            key = "list-${query.cacheKey}",
            factory = missuViewModelFactory { VideoListViewModel(api, query, listSortStore) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val detectedSort by viewModel.detectedSort.collectAsStateWithLifecycle()
        AutoLoadVideoList(viewModel, viewModel.state, viewModel::load)

        ProvideHeroVisibility(this, namespace = "list") {
            PageSurface {
                VideoListScreen(
                    title = title,
                    state = state,
                    sort = sort,
                    filter = filter,
                    detectedSort = detectedSort,
                    sorts = VideoListOptions.Sort.entries,
                    filters = VideoListOptions.Filter.entries,
                    onSortChange = {
                        listQueryStore.put(query.copy(sort = it))
                        sort = it
                    },
                    onFilterChange = {
                        listQueryStore.put(query.copy(filter = it))
                        filter = it
                    },
                    onRetry = viewModel::load,
                    onLoadMore = viewModel::loadMore,
                    onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                    onBack = onGoBack,
                )
            }
        }
    }

    composable("video-library") {
        val historyViewModel: HistoryViewModel = viewModel(
            factory = missuViewModelFactory { HistoryViewModel(historyStore, listHistoryStore) },
        )
        val savedViewModel: SavedViewModel = viewModel(
            factory = missuViewModelFactory { SavedViewModel(api) },
        )
        val playlistsViewModel: PlaylistsViewModel = viewModel(
            factory = missuViewModelFactory { PlaylistsViewModel(api) },
        )
        val entries by historyViewModel.entries.collectAsStateWithLifecycle()
        val listEntries by historyViewModel.listEntries.collectAsStateWithLifecycle()
        val localFavorites by videoFavoriteStore.entries.collectAsStateWithLifecycle()
        val savedState by savedViewModel.state.collectAsStateWithLifecycle()
        val playlistsState by playlistsViewModel.state.collectAsStateWithLifecycle()
        val createMessage by playlistsViewModel.createMessage.collectAsStateWithLifecycle()
        val creating by playlistsViewModel.creating.collectAsStateWithLifecycle()
        val authState by auth.state.collectAsStateWithLifecycle()
        var autoplay by remember { mutableStateOf(settings.autoplay()) }
        LaunchedEffect(Unit) { historyViewModel.load() }

        ProvideHeroVisibility(this, namespace = "video-library") {
            PageSurface {
                VideoLibraryScreen(
                    entries = entries,
                    listEntries = listEntries,
                    localFavorites = localFavorites,
                    savedState = savedState,
                    playlistsState = playlistsState,
                    createMessage = createMessage,
                    creating = creating,
                    singleColumnVideos = settingsState.singleColumnVideos,
                    autoplay = autoplay,
                    continuousReminderEnabled = settingsState.continuousReminderEnabled,
                    continuousReminderMinutes = settingsState.continuousReminderMinutes,
                    signedIn = authState is AuthUiState.LoggedIn,
                    onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                    onOpenLocalFavorite = { favorite ->
                        navController.navigate(
                            videoSourceDetailRoute(
                                favorite.source.id,
                                favorite.videoId,
                                favorite.title,
                                favorite.coverUrl,
                                favorite.duration,
                            ),
                        )
                    },
                    onOpenHistory = { historyEntry ->
                        if (historyEntry.sourceId == VideoSource.MISSAV.id) {
                            onOpenDetail(historyEntry.id, historyEntry.thumbnailUrl, "")
                        } else {
                            navController.navigate(
                                videoSourceDetailRoute(
                                    historyEntry.sourceId,
                                    historyEntry.id,
                                    historyEntry.title,
                                    historyEntry.thumbnailUrl,
                                    historyEntry.duration,
                                ),
                            )
                        }
                    },
                    onOpenList = { onOpenListQuery(it.query, it.title) },
                    onToggleListPin = historyViewModel::toggleListPin,
                    onClearVideos = historyViewModel::clearVideos,
                    onClearLists = historyViewModel::clearLists,
                    onSavedRetry = savedViewModel::load,
                    onSavedLoadMore = savedViewModel::loadMore,
                    onPlaylistsRetry = playlistsViewModel::load,
                    onOpenPlaylist = { playlist ->
                        navController.navigate("playlist/${playlist.id}?n=${Uri.encode(playlist.name)}")
                    },
                    onCreatePlaylist = playlistsViewModel::create,
                    onTabChange = { tab ->
                        when (tab) {
                            0 -> if (savedState is SavedUiState.Loading) savedViewModel.load()
                            3 -> if (playlistsState is PlaylistsUiState.Loading) playlistsViewModel.load()
                        }
                    },
                    onOpenAccount = { navController.navigate("video-account") },
                    onSingleColumnVideosChange = settingsActions.onSingleColumnVideosChange,
                    onAutoplayChange = { enabled ->
                        settings.setAutoplay(enabled)
                        autoplay = enabled
                    },
                    onContinuousReminderEnabledChange = settingsActions.onContinuousReminderEnabledChange,
                    onContinuousReminderMinutesChange = settingsActions.onContinuousReminderMinutesChange,
                    onBack = onGoBack,
                )
            }
        }
    }

    composable(
        route = "playlist/{id}?n={n}",
        arguments = listOf(
            navArgument("id") { type = NavType.StringType },
            navArgument("n") { defaultValue = "" },
        ),
    ) { entry ->
        val id = entry.arguments?.getString("id").orEmpty()
        val fallbackTitle = Uri.decode(entry.arguments?.getString("n").orEmpty())
        val viewModel: PlaylistDetailViewModel = viewModel(
            key = "playlist-$id",
            factory = missuViewModelFactory { PlaylistDetailViewModel(api, id) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val message by viewModel.message.collectAsStateWithLifecycle()
        LaunchedEffect(id) { viewModel.loadIfNeeded() }

        ProvideHeroVisibility(this, namespace = "playlist") {
            PageSurface {
                PlaylistDetailScreen(
                    fallbackTitle = fallbackTitle,
                    state = state,
                    message = message,
                    onRetry = viewModel::load,
                    onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                    onBack = onGoBack,
                    onEdit = { navController.navigate("playlist/$id/edit") },
                    onRemove = viewModel::removeAll,
                )
            }
        }
    }

    composable("playlist/{id}/edit") { entry ->
        val id = entry.arguments?.getString("id").orEmpty()
        val viewModel: PlaylistEditViewModel = viewModel(
            key = "playlist-edit-$id",
            factory = missuViewModelFactory { PlaylistEditViewModel(api, id) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val message by viewModel.message.collectAsStateWithLifecycle()
        val busy by viewModel.busy.collectAsStateWithLifecycle()
        LaunchedEffect(id) { viewModel.load() }

        fun backToList() { navController.popBackStack("video-library", inclusive = false) }

        PageSurface {
            PlaylistEditScreen(
                state = state,
                message = message,
                busy = busy,
                onSave = { name, description, isPublic ->
                    viewModel.save(name, description, isPublic) { backToList() }
                },
                onDelete = { viewModel.delete { backToList() } },
                onRetry = viewModel::load,
                onBack = onGoBack,
            )
        }
    }

    composable("search/{keyword}") { entry ->
        val keyword = Uri.decode(entry.arguments?.getString("keyword").orEmpty())
        val viewModel: SearchViewModel = viewModel(
            key = "search-$keyword",
            factory = missuViewModelFactory { SearchViewModel(api, searchHistory, listQueryStore) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val sort by viewModel.sort.collectAsStateWithLifecycle()
        val filter by viewModel.filter.collectAsStateWithLifecycle()
        val detectedSort by viewModel.detectedSort.collectAsStateWithLifecycle()
        val recent by viewModel.recent.collectAsStateWithLifecycle()
        LaunchedEffect(keyword) { viewModel.searchIfIdle(keyword) }

        ProvideHeroVisibility(this, namespace = "search") {
            PageSurface(contentInset = false) {
                SearchHost(
                    state = state,
                    initialKeyword = keyword,
                    recent = recent,
                    onSearch = viewModel::search,
                    onLoadMore = viewModel::loadMore,
                    onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                    onClearHistory = viewModel::clearHistory,
                    onClear = viewModel::clear,
                    onExit = onGoBack,
                ) {
                    SearchBody(
                        state = state,
                        keyword = keyword,
                        sort = sort,
                        filter = filter,
                        detectedSort = detectedSort,
                        onSortChange = viewModel::setSort,
                        onFilterChange = viewModel::setFilter,
                        onRetry = viewModel::search,
                        onLoadMore = viewModel::loadMore,
                        onOpen = { id, thumbnail -> onOpenDetail(id, thumbnail, "") },
                    )
                }
            }
        }
    }

    composable(
        route = "detail/{id}?img={img}&h={h}",
        arguments = listOf(
            navArgument("id") { type = NavType.StringType },
            navArgument("img") { defaultValue = "" },
            navArgument("h") { defaultValue = "" },
        ),
    ) { entry ->
        val id = entry.arguments?.getString("id").orEmpty()
        val poster = Uri.decode(entry.arguments?.getString("img").orEmpty())
        val heroTag = Uri.decode(entry.arguments?.getString("h").orEmpty())
        val viewModel: DetailViewModel = viewModel(
            key = "detail-$id",
            factory = missuViewModelFactory { DetailViewModel(api, id, historyStore) },
        )
        val state by viewModel.state.collectAsStateWithLifecycle()
        val message by viewModel.message.collectAsStateWithLifecycle()
        val playlists by viewModel.playlists.collectAsStateWithLifecycle()
        LaunchedEffect(id) { viewModel.loadIfNeeded() }

        val previousRoute = navController.previousBackStackEntry?.destination?.route
            ?.substringBefore('?')
            ?.substringBefore('/')
        val heroSource = if (previousRoute == TABS_ROUTE || previousRoute.isNullOrEmpty()) {
            tabRoute.value
        } else {
            previousRoute
        }

        ProvideHeroVisibility(this, namespace = heroSource) {
            PageSurface(contentInset = false) {
                DetailScreen(
                    state = state,
                    onRetry = viewModel::load,
                    videoId = id,
                    heroTag = heroTag,
                    posterUrl = poster.ifEmpty { null },
                    isCurrent = backStackEntry.value?.id == entry.id,
                    message = message,
                    onToggleSaved = viewModel::toggleSaved,
                    startPositionMs = viewModel.startPositionMs,
                    onPositionReport = viewModel::reportProgress,
                    playlists = playlists,
                    onOpenPlaylists = viewModel::openPlaylists,
                    onClosePlaylists = viewModel::closePlaylists,
                    onTogglePlaylist = viewModel::togglePlaylist,
                    onOpenPath = onOpenList,
                    onSearch = { keyword ->
                        navController.navigate("search/${Uri.encode(keyword)}")
                    },
                )
            }
        }
    }
}

private fun videoSourceDetailRoute(
    sourceId: String,
    videoId: String,
    title: String,
    coverUrl: String?,
    duration: String? = null,
): String = "video-source-detail/${Uri.encode(sourceId)}/${Uri.encode(videoId)}" +
    "?title=${Uri.encode(title)}&cover=${Uri.encode(coverUrl.orEmpty())}&dur=${Uri.encode(duration.orEmpty())}"

/** 统一收藏与历史内容宿主，供独立路由与宽屏「我的」双栏右面板复用。 */
@Composable
internal fun UnifiedLibraryRouteContent(
    initialTab: Int,
    api: MissavApi,
    literatureRepository: LiteratureRepository,
    literatureStore: LiteratureStore,
    literatureHistoryStore: LiteratureHistoryStore,
    novelFavoriteStore: NovelFavoriteStore,
    novelHistoryStore: NovelHistoryStore,
    comicFavoriteStore: ComicFavoriteStore,
    comicHistoryStore: ComicHistoryStore,
    videoFavoriteStore: VideoFavoriteStore,
    historyStore: HistoryStore,
    onOpen: (String) -> Unit,
    onBack: (() -> Unit)?,
) {
    val novelFavorites by novelFavoriteStore.entries.collectAsStateWithLifecycle()
    val novelHistory by novelHistoryStore.entries.collectAsStateWithLifecycle()
    val comicFavorites by comicFavoriteStore.entries.collectAsStateWithLifecycle()
    val comicHistory by comicHistoryStore.entries.collectAsStateWithLifecycle()
    val videoFavorites by videoFavoriteStore.entries.collectAsStateWithLifecycle()
    val literatureHistory by literatureHistoryStore.entries.collectAsStateWithLifecycle()
    val literatureFavoritesViewModel: LiteratureViewModel = viewModel(
        key = "unified-literature-favorites",
        factory = missuViewModelFactory {
            LiteratureViewModel(literatureRepository, literatureStore, LiteratureFilter.FAVORITES)
        },
    )
    val literatureFavoritesState by literatureFavoritesViewModel.state.collectAsStateWithLifecycle()
    val savedViewModel: SavedViewModel = viewModel(
        key = "unified-video-favorites",
        factory = missuViewModelFactory { SavedViewModel(api) },
    )
    val savedState by savedViewModel.state.collectAsStateWithLifecycle()

    fun novelReaderRoute(
        source: NovelSource,
        id: String,
        chapterId: String = "",
        chapterTitle: String = "",
        paragraph: Int = 0,
    ) = "novel/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
        "&c=${Uri.encode(chapterId)}&t=${Uri.encode(chapterTitle)}&p=$paragraph"

    fun comicReaderRoute(
        source: app.missu.data.comic.ComicSource,
        id: String,
        chapterId: String = "",
        chapterTitle: String = "",
        page: Int = 0,
    ) = "comic/reader?s=${Uri.encode(source.id)}&m=${Uri.encode(id)}" +
        "&c=${Uri.encode(chapterId)}&t=${Uri.encode(chapterTitle)}&p=$page"

    fun videoRoute(id: String, thumbnail: String?) =
        "detail/${Uri.encode(id)}?img=${Uri.encode(thumbnail.orEmpty())}&h="

    val favoriteItems = buildList {
        novelFavorites.forEach { favorite ->
            val current = novelHistory.firstOrNull {
                it.source == favorite.source && it.novelId == favorite.novelId
            }
            add(
                LibraryItem(
                    key = "novel-favorite:${favorite.source.id}:${favorite.novelId}",
                    media = LibraryMedia.NOVELS,
                    title = favorite.title,
                    subtitle = favorite.source.displayName,
                    imageUrl = favorite.cover?.url,
                    referer = favorite.cover?.referer,
                    route = novelReaderRoute(
                        favorite.source,
                        favorite.novelId,
                        current?.chapterId.orEmpty(),
                        current?.chapterTitle.orEmpty(),
                        current?.paragraph ?: 0,
                    ),
                    updatedAt = favorite.updatedAt,
                    sourceId = favorite.source.id,
                    sourceLabel = favorite.source.displayName,
                ),
            )
        }
        comicFavorites.forEach { favorite ->
            val current = comicHistory.firstOrNull {
                it.source == favorite.source && it.mangaId == favorite.mangaId
            }
            add(
                LibraryItem(
                    key = "comic-favorite:${favorite.source.id}:${favorite.mangaId}",
                    media = LibraryMedia.COMICS,
                    title = favorite.title,
                    subtitle = favorite.source.displayName,
                    imageUrl = favorite.cover?.url,
                    referer = favorite.cover?.referer,
                    route = comicReaderRoute(
                        favorite.source,
                        favorite.mangaId,
                        current?.chapterId.orEmpty(),
                        current?.chapterTitle.orEmpty(),
                        current?.page ?: 0,
                    ),
                    updatedAt = favorite.updatedAt,
                    sourceId = favorite.source.id,
                    sourceLabel = favorite.source.displayName,
                ),
            )
        }
        (literatureFavoritesState as? LiteratureUiState.Content)?.works?.forEach { work ->
            add(
                LibraryItem(
                    key = "literature-favorite:${work.id}",
                    media = LibraryMedia.LITERATURE,
                    title = work.title,
                    subtitle = work.author,
                    route = "literature/${Uri.encode(work.id)}",
                    updatedAt = 0L,
                ),
            )
        }
        videoFavorites.forEach { favorite ->
            val favSubtitle = listOfNotNull(
                favorite.source.displayName,
                favorite.duration?.takeIf { it.isNotBlank() },
            ).joinToString(" · ")
            add(
                LibraryItem(
                    key = "video-local-favorite:${favorite.source.id}:${favorite.videoId}",
                    media = LibraryMedia.VIDEOS,
                    title = favorite.title,
                    subtitle = favSubtitle,
                    imageUrl = favorite.coverUrl,
                    referer = favorite.coverReferer ?: favorite.source.baseUrl,
                    route = videoSourceDetailRoute(
                        favorite.source.id,
                        favorite.videoId,
                        favorite.title,
                        favorite.coverUrl,
                        favorite.duration,
                    ),
                    updatedAt = favorite.updatedAt,
                    sourceId = favorite.source.id,
                    sourceLabel = favorite.source.displayName,
                ),
            )
        }
        (savedState as? SavedUiState.Content)?.videos?.forEach { video ->
            val missavSubtitle = listOfNotNull(
                VideoSource.MISSAV.displayName,
                video.duration?.takeIf { it.isNotBlank() },
            ).joinToString(" · ")
            add(
                LibraryItem(
                    key = "video-favorite:${video.id}",
                    media = LibraryMedia.VIDEOS,
                    title = video.title,
                    subtitle = missavSubtitle,
                    imageUrl = video.thumbnailUrl,
                    route = videoRoute(video.id, video.thumbnailUrl),
                    updatedAt = 0L,
                    sourceId = VideoSource.MISSAV.id,
                    sourceLabel = VideoSource.MISSAV.displayName,
                ),
            )
        }
    }
    val historyItems = buildList {
        novelHistory.forEach { item ->
            add(
                LibraryItem(
                    key = "novel-history:${item.source.id}:${item.novelId}",
                    media = LibraryMedia.NOVELS,
                    title = item.title,
                    subtitle = "${item.source.displayName} · ${item.chapterTitle}",
                    imageUrl = item.cover?.url,
                    referer = item.cover?.referer,
                    route = novelReaderRoute(
                        item.source,
                        item.novelId,
                        item.chapterId,
                        item.chapterTitle,
                        item.paragraph,
                    ),
                    updatedAt = item.updatedAt,
                    sourceId = item.source.id,
                    sourceLabel = item.source.displayName,
                ),
            )
        }
        comicHistory.forEach { item ->
            add(
                LibraryItem(
                    key = "comic-history:${item.source.id}:${item.mangaId}",
                    media = LibraryMedia.COMICS,
                    title = item.title,
                    subtitle = "${item.source.displayName} · ${item.chapterTitle}",
                    imageUrl = item.cover?.url,
                    referer = item.cover?.referer,
                    route = comicReaderRoute(
                        item.source,
                        item.mangaId,
                        item.chapterId,
                        item.chapterTitle,
                        item.page,
                    ),
                    updatedAt = item.updatedAt,
                    sourceId = item.source.id,
                    sourceLabel = item.source.displayName,
                ),
            )
        }
        literatureHistory.forEach { item ->
            add(
                LibraryItem(
                    key = "literature-history:${item.id}",
                    media = LibraryMedia.LITERATURE,
                    title = item.title,
                    subtitle = item.author,
                    route = "literature/${Uri.encode(item.id)}",
                    updatedAt = item.updatedAt,
                ),
            )
        }
        historyStore.recent().forEach { item ->
            val videoSource = VideoSource.fromId(item.sourceId)
            val itemRoute = if (item.sourceId == VideoSource.MISSAV.id) {
                videoRoute(item.id, item.thumbnailUrl)
            } else {
                videoSourceDetailRoute(item.sourceId, item.id, item.title, item.thumbnailUrl, item.duration)
            }
            val sourceLabel = videoSource?.displayName
            val itemSubtitle = listOfNotNull(sourceLabel, item.duration?.takeIf { it.isNotBlank() })
                .joinToString(" · ")
            add(
                LibraryItem(
                    key = "video-history:${item.sourceId}:${item.id}",
                    media = LibraryMedia.VIDEOS,
                    title = item.title,
                    subtitle = itemSubtitle,
                    imageUrl = item.thumbnailUrl,
                    referer = videoSource?.takeIf { it != VideoSource.MISSAV }?.baseUrl,
                    route = itemRoute,
                    updatedAt = item.updatedAt,
                    sourceId = item.sourceId,
                    sourceLabel = sourceLabel ?: item.sourceId,
                ),
            )
        }
    }
    UnifiedLibraryScreen(
        initialTab = initialTab,
        favorites = favoriteItems,
        history = historyItems,
        videoState = savedState,
        onRequestVideo = {
            if (savedViewModel.state.value !is SavedUiState.Content) savedViewModel.load()
        },
        onRetryVideo = savedViewModel::load,
        onOpen = onOpen,
        onBack = onBack,
    )
}
