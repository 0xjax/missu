@file:OptIn(androidx.compose.animation.ExperimentalSharedTransitionApi::class)

package app.missu

import android.app.Activity
import android.content.res.Configuration
import android.net.Uri
import android.os.Bundle
import android.util.Log
import android.view.KeyEvent
import androidx.activity.ComponentActivity
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.LocalActivityResultRegistryOwner
import androidx.activity.compose.LocalOnBackPressedDispatcherOwner
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.core.graphics.drawable.toDrawable
import androidx.compose.animation.SharedTransitionLayout
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.systemBars
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuOpen
import androidx.compose.material.icons.outlined.Menu
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.WideNavigationRail
import androidx.compose.material3.WideNavigationRailDefaults
import androidx.compose.material3.WideNavigationRailItem
import androidx.compose.material3.WideNavigationRailValue
import androidx.compose.material3.rememberWideNavigationRailState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.ProcessLifecycleOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import app.missu.data.api.AppDependencies
import app.missu.data.api.LocalAppDependencies
import app.missu.data.api.SourceConfig
import app.missu.data.article.selectNextArticle
import app.missu.data.comic.ComicSource
import app.missu.data.model.VideoListQuery
import app.missu.data.novel.NovelSource
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoSource
import app.missu.data.store.AppLanguage
import app.missu.data.store.ColorSource
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.CredentialStore
import app.missu.data.store.HistoryStore
import app.missu.data.store.ListHistoryStore
import app.missu.data.store.ListQueryStore
import app.missu.data.store.ListSortStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.ProfileStore
import app.missu.data.store.ReaderPreferencesStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.SettingsStore
import app.missu.data.store.StartupTab
import app.missu.data.store.ThemeMode
import app.missu.data.store.UsageCategory
import app.missu.data.store.VideoFavoriteStore
import app.missu.data.store.contentLanguage
import app.missu.data.store.uiLocale
import app.missu.data.sync.AndroidBackupBridge
import app.missu.data.sync.DataSyncHost
import app.missu.data.sync.LanSyncClient
import app.missu.data.sync.LocalDataSyncHost
import app.missu.ui.account.AuthViewModel
import app.missu.ui.challenge.ChallengeDiagnostics
import app.missu.ui.challenge.ChallengeOverlayHost
import app.missu.ui.challenge.ChallengeState
import app.missu.ui.comics.LocalComicGridColumns
import app.missu.ui.novels.LocalNovelGridColumns
import app.missu.ui.components.AdaptiveLayout
import app.missu.ui.components.HardwareKeyDispatcher
import app.missu.ui.components.HardwareKeyHandler
import app.missu.ui.components.KeyboardShortcutsSheet
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalHardwareKeyDispatcher
import app.missu.ui.components.LocalNavigationRailVisible
import app.missu.ui.components.LocalSharedTransitionScope
import app.missu.ui.components.LocalVideoFullscreenReporter
import app.missu.ui.components.LocalVideoListColumns
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.ShortcutScope
import app.missu.ui.home.HomeIntroContent
import app.missu.ui.reminder.ContinuousUsageReminder
import app.missu.ui.reminder.ContinuousUsageReminderViewModel
import app.missu.ui.home.selectHomeIntro
import app.missu.ui.preview.LocalVideoPreview
import app.missu.ui.preview.VideoPreviewHost
import app.missu.ui.preview.VideoPreviewState
import app.missu.ui.theme.MissuTheme
import app.missu.ui.theme.themeBackgroundColor
import coil3.ImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.compose.setSingletonImageLoaderFactory
import coil3.request.crossfade
import com.github.awxkee.avifcoil.decoder.HeifDecoder
import java.time.LocalDate
import java.time.LocalTime
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val hardwareKeyDispatcher = HardwareKeyDispatcher()
    private var canHandleEscapeBack: () -> Boolean = { false }

    override fun onCreate(savedInstanceState: Bundle?) {
        // 窗口底色必须在第一帧之前就跟上主题，之后由 MissuTheme 持续同步。
        applyWindowBackground()
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        setContent {
            MissuRoot(
                hardwareKeyDispatcher = hardwareKeyDispatcher,
                onRegisterEscapeBackGuard = { guard -> canHandleEscapeBack = guard },
            )
        }
    }

    @android.annotation.SuppressLint("RestrictedApi")
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (hardwareKeyDispatcher.dispatch(event)) return true
        if (super.dispatchKeyEvent(event)) return true
        // Android 不会把主窗口的 KEYCODE_ESCAPE 自动转为返回；未被页面或输入法消费时路由给 OnBackPressedDispatcher。
        if (event.action == KeyEvent.ACTION_DOWN &&
            event.keyCode == KeyEvent.KEYCODE_ESCAPE &&
            event.repeatCount == 0 &&
            canHandleEscapeBack()
        ) {
            onBackPressedDispatcher.onBackPressed()
            return true
        }
        return false
    }

    private fun applyWindowBackground() {
        val settings = SettingsStore(applicationContext)
        val nightMask = resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK
        val darkTheme = when (settings.themeMode()) {
            ThemeMode.SYSTEM -> nightMask == Configuration.UI_MODE_NIGHT_YES
            ThemeMode.LIGHT -> false
            ThemeMode.DARK -> true
        }
        val color = themeBackgroundColor(applicationContext, darkTheme, settings.colorSource())
        window.setBackgroundDrawable(color.toArgb().toDrawable())
    }
}

/** 主题、语言和全局浮层的唯一持有者。 */
@Composable
private fun MissuRoot(
    hardwareKeyDispatcher: HardwareKeyDispatcher,
    onRegisterEscapeBackGuard: (() -> Boolean) -> Unit,
) {
    val context = LocalContext.current
    val settings = remember { SettingsStore(context.applicationContext) }
    val previewState = remember { VideoPreviewState() }
    val challengeState = remember { ChallengeState() }
    val dependencies = remember { AppDependencies(context.applicationContext, challengeState) }
    LaunchedEffect(dependencies) {
        try {
            dependencies.literaturePackManager.warmUp()
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            Log.w("Literature", "Warm-up failed", error)
        }
    }
    setSingletonImageLoaderFactory { imageContext ->
        ImageLoader.Builder(imageContext)
            .components {
                add(HeifDecoder.Factory())
                add(OkHttpNetworkFetcherFactory(callFactory = { dependencies.httpClient }))
            }
            .crossfade(true)
            .build()
    }
    LaunchedEffect(challengeState) {
        if (!ChallengeDiagnostics.enabled(context)) return@LaunchedEffect
        val activity = context as? Activity ?: return@LaunchedEffect
        val url = activity.intent?.getStringExtra("challenge_preview") ?: return@LaunchedEffect
        challengeState.preview(url)
    }
    var appLanguage by remember { mutableStateOf(settings.appLanguage()) }
    var themeMode by remember { mutableStateOf(settings.themeMode()) }
    var colorSource by remember { mutableStateOf(settings.colorSource()) }
    var pureBlack by remember { mutableStateOf(settings.pureBlack()) }
    var startupTab by remember { mutableStateOf(settings.startupTab()) }
    var singleColumnVideos by remember { mutableStateOf(settings.singleColumnVideos()) }
    var comicColumns by remember { mutableStateOf(settings.comicColumns()) }
    var novelColumns by remember { mutableStateOf(settings.novelColumns()) }
    var continuousReminderEnabled by remember { mutableStateOf(settings.continuousReminderEnabled()) }
    var continuousReminderMinutes by remember { mutableStateOf(settings.continuousReminderMinutes()) }
    fun refreshSettingsFromStore() {
        appLanguage = settings.appLanguage()
        themeMode = settings.themeMode()
        colorSource = settings.colorSource()
        pureBlack = settings.pureBlack()
        startupTab = settings.startupTab()
        singleColumnVideos = settings.singleColumnVideos()
        comicColumns = settings.comicColumns()
        novelColumns = settings.novelColumns()
        continuousReminderEnabled = settings.continuousReminderEnabled()
        continuousReminderMinutes = settings.continuousReminderMinutes()
    }
    val darkTheme = when (themeMode) {
        ThemeMode.SYSTEM -> isSystemInDarkTheme()
        ThemeMode.LIGHT -> false
        ThemeMode.DARK -> true
    }

    // 在第一次请求前同步内容语言；localizedContext 同时跟踪系统配置与全屏旋转。
    val systemConfiguration = LocalConfiguration.current
    remember(appLanguage) {
        appLanguage.contentLanguage(systemConfiguration).also { SourceConfig.contentLanguage = it }
    }
    val localizedContext = remember(appLanguage, systemConfiguration) {
        val locale = appLanguage.uiLocale(systemConfiguration)
        val configuration = Configuration(systemConfiguration).apply { setLocale(locale) }
        context.createConfigurationContext(configuration)
    }

    val appContext = context.applicationContext
    DisposableEffect(appContext, dependencies.usageStats) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> dependencies.usageStats.startSession()
                Lifecycle.Event.ON_STOP -> dependencies.usageStats.endSession()
                else -> Unit
            }
        }
        ProcessLifecycleOwner.get().lifecycle.addObserver(observer)
        if (ProcessLifecycleOwner.get().lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) {
            dependencies.usageStats.startSession()
        }
        onDispose {
            dependencies.usageStats.endSession()
            ProcessLifecycleOwner.get().lifecycle.removeObserver(observer)
        }
    }
    LaunchedEffect(dependencies.usageStats) {
        while (true) {
            delay(60_000L)
            dependencies.usageStats.checkpoint()
        }
    }

    // NOTE: createConfigurationContext 返回的 ContextImpl 不再包装 ComponentActivity，
    // 覆写 LocalContext 之前先保留 Activity 宿主，避免下游 rememberLauncherForActivityResult 闪退。
    val hostActivity = LocalActivity.current
    val activityResultRegistryOwner = LocalActivityResultRegistryOwner.current
    val onBackPressedDispatcherOwner = LocalOnBackPressedDispatcherOwner.current

    MissuTheme(darkTheme = darkTheme, colorSource = colorSource, pureBlack = pureBlack) {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            SharedTransitionLayout {
                BoxWithConstraints(Modifier.fillMaxSize()) {
                    val windowAdaptive = AdaptiveLayout.from(maxWidth, maxHeight)
                    val providers = buildList {
                        add(LocalSharedTransitionScope provides this@SharedTransitionLayout)
                        add(LocalHardwareKeyDispatcher provides hardwareKeyDispatcher)
                        add(LocalAdaptiveLayout provides windowAdaptive)
                        add(LocalContext provides localizedContext)
                        add(LocalConfiguration provides localizedContext.resources.configuration)
                        add(LocalResources provides localizedContext.resources)
                        hostActivity?.let { add(LocalActivity provides it) }
                        activityResultRegistryOwner?.let { add(LocalActivityResultRegistryOwner provides it) }
                        onBackPressedDispatcherOwner?.let { add(LocalOnBackPressedDispatcherOwner provides it) }
                        add(LocalVideoPreview provides previewState)
                        add(LocalAppDependencies provides dependencies)
                        add(LocalVideoListColumns provides if (singleColumnVideos) 1 else 2)
                        add(LocalComicGridColumns provides comicColumns)
                        add(LocalNovelGridColumns provides novelColumns)
                    }.toTypedArray()
                    CompositionLocalProvider(*providers) {
                        MissuApp(
                            windowAdaptive = windowAdaptive,
                            onRegisterEscapeBackGuard = onRegisterEscapeBackGuard,
                            settings = settings,
                            challengeState = challengeState,
                            appLanguage = appLanguage,
                            themeMode = themeMode,
                            colorSource = colorSource,
                            pureBlack = pureBlack,
                            startupTab = startupTab,
                            singleColumnVideos = singleColumnVideos,
                            comicColumns = comicColumns,
                            novelColumns = novelColumns,
                            continuousReminderEnabled = continuousReminderEnabled,
                            continuousReminderMinutes = continuousReminderMinutes,
                            onAppLanguageChange = { value ->
                                settings.setAppLanguage(value)
                                appLanguage = value
                            },
                            onThemeModeChange = { mode ->
                                settings.setThemeMode(mode)
                                themeMode = mode
                            },
                            onColorSourceChange = { source ->
                                settings.setColorSource(source)
                                colorSource = source
                            },
                            onPureBlackChange = { enabled ->
                                settings.setPureBlack(enabled)
                                pureBlack = enabled
                            },
                            onStartupTabChange = { tab ->
                                settings.setStartupTab(tab)
                                startupTab = tab
                            },
                            onRefreshSettings = ::refreshSettingsFromStore,
                            onSingleColumnVideosChange = { enabled ->
                                settings.setSingleColumnVideos(enabled)
                                singleColumnVideos = enabled
                            },
                            onComicColumnsChange = { value ->
                                settings.setComicColumns(value)
                                comicColumns = value
                            },
                            onNovelColumnsChange = { value ->
                                settings.setNovelColumns(value)
                                novelColumns = value
                            },
                            onContinuousReminderEnabledChange = { value ->
                                settings.setContinuousReminderEnabled(value)
                                continuousReminderEnabled = value
                            },
                            onContinuousReminderMinutesChange = { value ->
                                settings.setContinuousReminderMinutes(value)
                                continuousReminderMinutes = value
                            },
                        )
                        VideoPreviewHost(state = previewState)
                        ChallengeOverlayHost(state = challengeState)
                    }
                }
            }
        }
    }
}

@Composable
private fun MissuApp(
    windowAdaptive: AdaptiveLayout,
    onRegisterEscapeBackGuard: (() -> Boolean) -> Unit,
    settings: SettingsStore,
    challengeState: ChallengeState,
    themeMode: ThemeMode,
    colorSource: ColorSource,
    pureBlack: Boolean,
    startupTab: StartupTab,
    singleColumnVideos: Boolean,
    comicColumns: Int,
    novelColumns: Int,
    continuousReminderEnabled: Boolean,
    continuousReminderMinutes: Int,
    onThemeModeChange: (ThemeMode) -> Unit,
    onColorSourceChange: (ColorSource) -> Unit,
    onPureBlackChange: (Boolean) -> Unit,
    onStartupTabChange: (StartupTab) -> Unit,
    onRefreshSettings: () -> Unit,
    onSingleColumnVideosChange: (Boolean) -> Unit,
    onComicColumnsChange: (Int) -> Unit,
    onNovelColumnsChange: (Int) -> Unit,
    onContinuousReminderEnabledChange: (Boolean) -> Unit,
    onContinuousReminderMinutesChange: (Int) -> Unit,
    appLanguage: AppLanguage,
    onAppLanguageChange: (AppLanguage) -> Unit,
) {
    val navController = rememberNavController()
    var buttonPopId by remember { mutableStateOf<String?>(null) }
    var tabRoute by rememberSaveable {
        mutableStateOf(
            when (startupTab) {
                StartupTab.EXPLORE -> "explore"
                StartupTab.HOME -> "home"
            },
        )
    }
    var syncGeneration by remember { mutableIntStateOf(0) }
    val dependencies = LocalAppDependencies.current
    val api = dependencies.api
    val literatureRepository = dependencies.literatureRepository
    val articles = dependencies.articleRepository.articles
    var homeArticleId by remember {
        mutableStateOf(selectNextArticle(articles, currentId = null, recentIds = emptyList())?.id)
    }
    val recentArticleIds = remember { mutableListOf<String>() }
    val homeArticle = articles.firstOrNull { it.id == homeArticleId } ?: articles.firstOrNull()
    fun shuffleHomeArticle() {
        homeArticleId?.let(recentArticleIds::add)
        homeArticleId = selectNextArticle(articles, homeArticleId, recentArticleIds)?.id
    }
    val context = LocalContext.current
    val listQueryStore = remember { ListQueryStore(context.applicationContext) }
    val homeIntro = rememberSaveable {
        selectHomeIntro(LocalDate.now(), LocalTime.now(), dependencies.usageStats.days.value)
            .let { intArrayOf(it.titleRes, it.bodyRes) }
    }

    fun openDetail(id: String, thumbnail: String?, heroTag: String) {
        navController.navigate(
            "detail/$id?img=${Uri.encode(thumbnail.orEmpty())}&h=${Uri.encode(heroTag)}",
        )
    }

    fun openListQuery(query: VideoListQuery, title: String) {
        navController.navigate(
            "list?p=${Uri.encode(query.path)}&t=${Uri.encode(title)}" +
                "&s=${query.sort?.name.orEmpty()}&f=${query.filter?.name.orEmpty()}",
        )
    }

    fun openList(path: String, title: String) {
        openListQuery(listQueryStore.get(path), title)
    }

    fun openComic(source: ComicSource, id: String) {
        navController.navigate("comic/detail?s=${Uri.encode(source.id)}&id=${Uri.encode(id)}")
    }

    fun openNovel(source: NovelSource, id: String) {
        navController.navigate("novel/detail?s=${Uri.encode(source.id)}&id=${Uri.encode(id)}")
    }

    fun goBack() {
        buttonPopId = navController.currentBackStackEntry?.id
        navController.popBackStack()
    }

    val auth: AuthViewModel = viewModel(
        factory = missuViewModelFactory {
            AuthViewModel(
                api,
                ProfileStore(context.applicationContext),
                CredentialStore(context.applicationContext),
            )
        },
    )
    val historyStore = remember { HistoryStore(context.applicationContext) }
    val listHistoryStore = remember { ListHistoryStore(context.applicationContext) }
    val searchHistory = remember { SearchHistoryStore(context.applicationContext) }
    val comicSearchHistory = remember {
        SearchHistoryStore(context.applicationContext, "missu:comic-search-history")
    }
    val novelSearchHistory = remember {
        SearchHistoryStore(context.applicationContext, "missu:novel-search-history")
    }
    val comicHistoryStore = remember(syncGeneration) { ComicHistoryStore(context.applicationContext) }
    val readerPreferencesStore = remember { ReaderPreferencesStore(context.applicationContext) }
    val comicFavoriteStore = remember(syncGeneration) { ComicFavoriteStore(context.applicationContext) }
    val novelHistoryStore = remember(syncGeneration) { NovelHistoryStore(context.applicationContext) }
    val novelFavoriteStore = remember(syncGeneration) { NovelFavoriteStore(context.applicationContext) }
    val videoFavoriteStore = remember(syncGeneration) { VideoFavoriteStore(context.applicationContext) }
    val literatureHistoryStore = remember(syncGeneration) { LiteratureHistoryStore(context.applicationContext) }
    val listSortStore = remember { ListSortStore(context.applicationContext) }
    val literatureStore = remember(syncGeneration) { LiteratureStore(context.applicationContext) }
    val backupBridge = remember(context.applicationContext) { AndroidBackupBridge(context.applicationContext) }
    val lanClient = remember(context.applicationContext, dependencies.goCore) {
        LanSyncClient(context.applicationContext, dependencies.goCore)
    }
    val dataSyncHost = remember(startupTab, backupBridge, lanClient, dependencies.usageStats) {
        DataSyncHost(
            startupTab = startupTab,
            onStartupTabChange = onStartupTabChange,
            bridge = backupBridge,
            lanClient = lanClient,
            onBeforeExport = { dependencies.usageStats.checkpoint() },
            onSyncApplied = {
                onRefreshSettings()
                syncGeneration++
            },
        )
    }
    val backStackEntry = navController.currentBackStackEntryAsState()
    val currentRoute = backStackEntry.value?.destination?.route
    val reminderViewModel: ContinuousUsageReminderViewModel = viewModel()
    var reminderForeground by remember { mutableStateOf(true) }
    DisposableEffect(reminderViewModel) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> reminderForeground = true
                Lifecycle.Event.ON_STOP -> reminderForeground = false
                else -> Unit
            }
        }
        val lifecycle = ProcessLifecycleOwner.get().lifecycle
        lifecycle.addObserver(observer)
        reminderForeground = lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)
        onDispose { lifecycle.removeObserver(observer) }
    }
    LaunchedEffect(continuousReminderEnabled, continuousReminderMinutes) {
        reminderViewModel.configure(continuousReminderEnabled, continuousReminderMinutes)
    }
    LaunchedEffect(
        backStackEntry.value,
        tabRoute,
        reminderForeground,
        continuousReminderEnabled,
        continuousReminderMinutes,
    ) {
        val entry = backStackEntry.value
        reminderViewModel.update(
            inVideo = isAdultVideoFlow(
                route = entry?.destination?.route,
                categoryId = entry?.arguments?.getString("categoryId"),
                sourceId = entry?.arguments?.getString("sourceId"),
            ),
            foreground = reminderForeground,
        )
    }
    val lastComposedRoute = remember { mutableStateOf(currentRoute) }
    val lastComposedEntryId = remember { mutableStateOf(backStackEntry.value?.id) }
    val returningFromDetail = currentRoute?.startsWith("detail/") == true ||
        (currentRoute == TABS_ROUTE && lastComposedRoute.value?.startsWith("detail/") == true)
    val returningByButton = buttonPopId != null &&
        (currentRoute == TABS_ROUTE || lastComposedEntryId.value == buttonPopId)
    SideEffect {
        lastComposedRoute.value = currentRoute
        lastComposedEntryId.value = backStackEntry.value?.id
    }
    LaunchedEffect(currentRoute, tabRoute, dependencies.usageStats) {
        dependencies.usageStats.setCategory(usageCategory(currentRoute, tabRoute))
    }
    val tabRouteState = remember { derivedStateOf { tabRoute } }
    val settingsState = AppSettingsState(
        appLanguage = appLanguage,
        themeMode = themeMode,
        colorSource = colorSource,
        pureBlack = pureBlack,
        singleColumnVideos = singleColumnVideos,
        comicColumns = comicColumns,
        novelColumns = novelColumns,
        continuousReminderEnabled = continuousReminderEnabled,
        continuousReminderMinutes = continuousReminderMinutes,
    )
    val settingsActions = AppSettingsActions(
        onAppLanguageChange = onAppLanguageChange,
        onThemeModeChange = onThemeModeChange,
        onColorSourceChange = onColorSourceChange,
        onPureBlackChange = onPureBlackChange,
        onSingleColumnVideosChange = onSingleColumnVideosChange,
        onComicColumnsChange = onComicColumnsChange,
        onNovelColumnsChange = onNovelColumnsChange,
        onContinuousReminderEnabledChange = onContinuousReminderEnabledChange,
        onContinuousReminderMinutesChange = onContinuousReminderMinutesChange,
    )

    val reminderState by reminderViewModel.state.collectAsStateWithLifecycle()
    var tabReselectVersion by remember { mutableIntStateOf(0) }
    var videoFullscreen by remember { mutableStateOf(false) }
    var globalShortcutsOpen by remember { mutableStateOf(false) }
    LaunchedEffect(currentRoute) {
        if (!isVideoDetailRoute(currentRoute)) videoFullscreen = false
    }
    val backDispatcher = androidx.activity.compose.LocalOnBackPressedDispatcherOwner.current?.onBackPressedDispatcher
    DisposableEffect(navController, backDispatcher) {
        onRegisterEscapeBackGuard {
            backDispatcher?.hasEnabledCallbacks() == true || navController.previousBackStackEntry != null
        }
        onDispose { onRegisterEscapeBackGuard { false } }
    }
    val isImmersiveRoute = currentRoute?.startsWith("novel/reader") == true ||
        currentRoute?.startsWith("comic/reader") == true
    val isInlineTextFormRoute = currentRoute == "login" ||
        currentRoute?.startsWith("playlist/edit/") == true ||
        currentRoute?.startsWith("novel/detail") == true
    HardwareKeyHandler(enabled = !isInlineTextFormRoute) { event ->
        if (event.action == KeyEvent.ACTION_DOWN &&
            event.keyCode == KeyEvent.KEYCODE_SLASH &&
            event.isShiftPressed &&
            !event.isCtrlPressed &&
            !event.isAltPressed &&
            !event.isMetaPressed &&
            event.repeatCount == 0
        ) {
            globalShortcutsOpen = !globalShortcutsOpen
            true
        } else {
            false
        }
    }
    val showNavigationRail = windowAdaptive.useNavigationRail && !isImmersiveRoute && !videoFullscreen
    val selectedRailRoute = topLevelRouteFor(currentRoute, tabRoute)

    Scaffold(
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        val tabOrder = topLevels.map { it.route }
        Row(Modifier.fillMaxSize().padding(innerPadding)) {
            if (showNavigationRail) {
                MissuNavigationRail(
                    selectedRoute = selectedRailRoute,
                    expandByDefault = windowAdaptive.expandRailByDefault,
                    onSelect = { targetRoute ->
                        if (currentRoute == TABS_ROUTE) {
                            if (tabRoute == targetRoute) {
                                tabReselectVersion++
                            } else {
                                tabRoute = targetRoute
                            }
                        } else {
                            tabRoute = targetRoute
                            navController.popBackStack(TABS_ROUTE, inclusive = false)
                        }
                    },
                )
                PaneDivider()
            }
            BoxWithConstraints(Modifier.weight(1f).fillMaxHeight()) {
                val contentAdaptive = AdaptiveLayout.from(maxWidth, maxHeight)
                CompositionLocalProvider(
                    LocalAdaptiveLayout provides contentAdaptive,
                    LocalNavigationRailVisible provides showNavigationRail,
                    LocalVideoFullscreenReporter provides { videoFullscreen = it },
                    LocalDataSyncHost provides dataSyncHost,
                ) {
                    NavHost(
                        navController = navController,
                        startDestination = TABS_ROUTE,
                        modifier = Modifier.fillMaxSize(),
                        enterTransition = {
                            if (involvesDetail(initialState, targetState)) {
                                app.missu.ui.components.heroEnter()
                            } else {
                                val forward = isForward(initialState, targetState, tabOrder)
                                slideInHorizontally(animationSpec = tween(durationMillis = 300)) {
                                    if (forward) it else -it
                                }
                            }
                        },
                        exitTransition = {
                            if (involvesDetail(initialState, targetState)) {
                                app.missu.ui.components.heroExit()
                            } else {
                                val forward = isForward(initialState, targetState, tabOrder)
                                slideOutHorizontally(animationSpec = tween(durationMillis = 300)) {
                                    if (forward) -it else it
                                }
                            }
                        },
                        popEnterTransition = { missuPopEnter() },
                        popExitTransition = { missuPopExit(button = initialState.id == buttonPopId) },
                        predictivePopEnterTransition = { missuPopEnter() },
                        predictivePopExitTransition = { missuPopExit(button = false) },
                    ) {
                        composable(TABS_ROUTE) {
                            TabsHost(
                                homeIntro = HomeIntroContent(homeIntro[0], homeIntro[1]),
                                homeArticle = homeArticle,
                                onShuffleArticle = ::shuffleHomeArticle,
                                navScope = this,
                                buttonReturn = returningByButton,
                                returningFromDetail = returningFromDetail,
                                navController = navController,
                                tabRoute = tabRoute,
                                onTabChange = { tabRoute = it },
                                tabReselectVersion = tabReselectVersion,
                                onTabReselect = { tabReselectVersion++ },
                                api = api,
                                literatureRepository = literatureRepository,
                                searchHistory = searchHistory,
                                listQueryStore = listQueryStore,
                                literatureStore = literatureStore,
                                literatureHistoryStore = literatureHistoryStore,
                                novelFavoriteStore = novelFavoriteStore,
                                novelHistoryStore = novelHistoryStore,
                                comicFavoriteStore = comicFavoriteStore,
                                comicHistoryStore = comicHistoryStore,
                                videoFavoriteStore = videoFavoriteStore,
                                videoHistoryStore = historyStore,
                                usageStats = dependencies.usageStats,
                                settingsState = settingsState,
                                settingsActions = settingsActions,
                            )
                        }
                        secondaryDestinations(
                            navController = navController,
                            backStackEntry = backStackEntry,
                            tabRoute = tabRouteState,
                            api = api,
                            videoRepository = dependencies.videoRepository,
                            comicRepository = dependencies.comicRepository,
                            novelRepository = dependencies.novelRepository,
                            literatureRepository = literatureRepository,
                            literaturePackManager = dependencies.literaturePackManager,
                            settings = settings,
                            settingsState = settingsState,
                            settingsActions = settingsActions,
                            historyStore = historyStore,
                            listHistoryStore = listHistoryStore,
                            searchHistory = searchHistory,
                            comicSearchHistory = comicSearchHistory,
                            novelSearchHistory = novelSearchHistory,
                            comicHistoryStore = comicHistoryStore,
                            comicFavoriteStore = comicFavoriteStore,
                            novelFavoriteStore = novelFavoriteStore,
                            novelHistoryStore = novelHistoryStore,
                            videoFavoriteStore = videoFavoriteStore,
                            readerPreferencesStore = readerPreferencesStore,
                            literatureHistoryStore = literatureHistoryStore,
                            listSortStore = listSortStore,
                            listQueryStore = listQueryStore,
                            literatureStore = literatureStore,
                            usageStats = dependencies.usageStats,
                            auth = auth,
                            onGoBack = ::goBack,
                            onOpenDetail = ::openDetail,
                            onOpenList = ::openList,
                            onOpenListQuery = ::openListQuery,
                            onOpenComic = ::openComic,
                            onOpenNovel = ::openNovel,
                        )
                    }
                }
            }
        }
        ContinuousUsageReminder(
            state = reminderState,
            intro = HomeIntroContent(homeIntro[0], homeIntro[1]),
            onContinue = reminderViewModel::continueLater,
            onDismissSession = reminderViewModel::dismissSession,
            onHome = {
                reminderViewModel.leaveAndReset()
                navController.popBackStack(TABS_ROUTE, inclusive = false)
                tabRoute = "home"
            },
        )
        if (globalShortcutsOpen) {
            val shortcutScope = when {
                isVideoDetailRoute(currentRoute) -> ShortcutScope.PLAYER
                isImmersiveRoute -> ShortcutScope.READER
                else -> ShortcutScope.ALL
            }
            KeyboardShortcutsSheet(
                scope = shortcutScope,
                onDismiss = { globalShortcutsOpen = false },
            )
        }
    }
}

/** 连续使用提醒默认仅作用于成人影片流程，避免观看纪录片、公开课、影视或番剧时被提醒打断。 */
private fun isAdultVideoFlow(
    route: String?,
    categoryId: String?,
    sourceId: String?,
): Boolean = when {
    route.isNullOrEmpty() || route == TABS_ROUTE -> false
    route.startsWith("video-category/") -> categoryId == VideoCategory.ADULT.id
    route.startsWith("video-source-detail/") || route.startsWith("video-source-search/") ->
        sourceId?.let(VideoSource::fromId)?.category == VideoCategory.ADULT
    route == "login" || route.startsWith("list") ||
        route.startsWith("playlist/") || route.startsWith("search/") ||
        route.startsWith("detail/") -> true
    else -> false
}

private fun usageCategory(route: String?, tabRoute: String): UsageCategory = when {
    route.isNullOrEmpty() || route == TABS_ROUTE -> UsageCategory.OTHER
    route.startsWith("literature") -> UsageCategory.LITERATURE
    route.startsWith("novel") -> UsageCategory.NOVELS
    route.startsWith("comic") -> UsageCategory.COMICS
    route.startsWith("video") || route == "login" || route.startsWith("list") ||
        route.startsWith("playlist/") || route.startsWith("search/") ||
        route.startsWith("detail/") -> UsageCategory.VIDEOS
    else -> UsageCategory.OTHER
}

private fun isVideoDetailRoute(route: String?): Boolean =
    route?.startsWith("detail/") == true || route?.startsWith("video-source-detail/") == true

private fun topLevelRouteFor(route: String?, tabRoute: String): String = when {
    route.isNullOrEmpty() || route == TABS_ROUTE -> tabRoute
    route.startsWith("guide/") || route.startsWith("article/") || route == "support" -> "home"
    route.startsWith("library") || route == "usage" || route == "settings" -> "account"
    else -> "explore"
}

/** 宽屏与折叠屏展开态下的左侧 M3E 宽导航轨。 */
@Composable
private fun MissuNavigationRail(
    selectedRoute: String,
    expandByDefault: Boolean,
    onSelect: (String) -> Unit,
) {
    val railState = rememberWideNavigationRailState(
        initialValue = if (expandByDefault) WideNavigationRailValue.Expanded else WideNavigationRailValue.Collapsed,
    )
    LaunchedEffect(expandByDefault) {
        if (expandByDefault && railState.targetValue != WideNavigationRailValue.Expanded) {
            railState.expand()
        } else if (!expandByDefault && railState.targetValue != WideNavigationRailValue.Collapsed) {
            railState.collapse()
        }
    }
    val expanded = railState.targetValue == WideNavigationRailValue.Expanded
    val toggleLabel = stringResource(if (expanded) R.string.nav_rail_collapse else R.string.nav_rail_expand)
    val scope = rememberCoroutineScope()

    WideNavigationRail(
        state = railState,
        colors = WideNavigationRailDefaults.colors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
        ),
        // NOTE: 外层 Scaffold 已处理左右系统栏安全区，这里只让出上下安全区避免重复留白。
        windowInsets = WindowInsets.safeDrawing.only(WindowInsetsSides.Vertical),
        header = {
            IconButton(
                modifier = Modifier.padding(start = 24.dp),
                onClick = {
                    scope.launch {
                        if (expanded) railState.collapse() else railState.expand()
                    }
                },
            ) {
                Icon(
                    imageVector = if (expanded) Icons.AutoMirrored.Outlined.MenuOpen else Icons.Outlined.Menu,
                    contentDescription = toggleLabel,
                )
            }
        },
    ) {
        topLevels.forEach { item ->
            val selected = selectedRoute == item.route
            val label = stringResource(item.labelRes)
            WideNavigationRailItem(
                railExpanded = expanded,
                icon = {
                    Icon(
                        imageVector = if (selected) item.selectedIcon else item.icon,
                        contentDescription = null,
                    )
                },
                label = { Text(label) },
                selected = selected,
                onClick = { onSelect(item.route) },
            )
        }
    }
}
