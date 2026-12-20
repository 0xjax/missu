package app.missu

import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentScope
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Explore as FilledExplore
import androidx.compose.material.icons.filled.Home as FilledHome
import androidx.compose.material.icons.filled.Person as FilledPerson
import androidx.compose.material.icons.outlined.Explore
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavHostController
import app.missu.data.api.MissavApi
import app.missu.data.article.Article
import app.missu.data.literature.LiteratureRepository
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.HistoryStore
import app.missu.data.store.ListQueryStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.UsageStatsStore
import app.missu.data.store.VideoFavoriteStore
import app.missu.ui.account.MyHomeScreen
import app.missu.ui.components.ContentLibraryButton
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.components.LocalNavigationRailVisible
import app.missu.ui.components.LocalTabAnimatedVisibilityScope
import app.missu.ui.components.PageSurface
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.ProvideHeroVisibility
import app.missu.ui.components.liquidGlass
import app.missu.ui.components.rememberLiquidBackdrop
import app.missu.ui.components.rememberLiquidGlassStyle
import app.missu.ui.components.underScrim
import app.missu.ui.explore.ExploreScreen
import app.missu.ui.home.ArticleScreen
import app.missu.ui.home.GuideScreen
import app.missu.ui.home.HomeIntroContent
import app.missu.ui.home.HomeScreen
import app.missu.ui.home.SupportScreen
import app.missu.ui.home.guideById
import app.missu.ui.home.guideCatalog
import app.missu.ui.settings.SettingsScreen
import app.missu.ui.theme.LocalDarkTheme
import app.missu.ui.usage.UsageStatsScreen
import com.kyant.backdrop.backdrops.layerBackdrop
import kotlin.math.abs
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sign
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
    TopLevel("explore", R.string.nav_explore, Icons.Outlined.Explore, Icons.Filled.FilledExplore),
    TopLevel("account", R.string.nav_account, Icons.Outlined.Person, Icons.Filled.FilledPerson),
)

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
    tabReselectVersion: Int,
    onTabReselect: () -> Unit,
    api: MissavApi,
    literatureRepository: LiteratureRepository,
    searchHistory: SearchHistoryStore,
    listQueryStore: ListQueryStore,
    literatureStore: LiteratureStore,
    literatureHistoryStore: LiteratureHistoryStore,
    novelFavoriteStore: NovelFavoriteStore,
    novelHistoryStore: NovelHistoryStore,
    comicFavoriteStore: ComicFavoriteStore,
    comicHistoryStore: ComicHistoryStore,
    videoFavoriteStore: VideoFavoriteStore,
    videoHistoryStore: HistoryStore,
    usageStats: UsageStatsStore,
    settingsState: AppSettingsState,
    settingsActions: AppSettingsActions,
) {
    val selectedTopRoute = if (topLevels.any { it.route == tabRoute }) tabRoute else topLevels.first().route

    val startTab = topLevels.first().route
    BackHandler(enabled = selectedTopRoute != startTab) { onTabChange(startTab) }

    val glassState = rememberLiquidBackdrop()
    val navigationShape = CircleShape
    val navigationHeight = 62.dp
    val navigationStyle = rememberLiquidGlassStyle(navigationShape)
    val railVisible = LocalNavigationRailVisible.current
    val adaptive = LocalAdaptiveLayout.current
    val navigationBottomInset = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    val dockBottomMargin = maxOf(16.dp, navigationBottomInset)
    val navigationInset = if (railVisible) {
        navigationBottomInset
    } else {
        navigationHeight + dockBottomMargin + 12.dp
    }
    CompositionLocalProvider(LocalFloatingNavigationBarInset provides navigationInset) {
        Box(
            Modifier.fillMaxSize().underScrim(
                scope = navScope,
                button = buttonReturn,
                fadingIn = returningFromDetail,
            ),
        ) {
            AnimatedContent(
                targetState = selectedTopRoute,
                modifier = Modifier.fillMaxSize().layerBackdrop(glassState),
                transitionSpec = {
                    // 参考 FlClash _FadeTabPage：一级平级页签采用 220ms EaseInOut 原地交叉淡切，干净自然。
                    fadeIn(animationSpec = tween(durationMillis = 220, easing = FastOutSlowInEasing)) togetherWith
                        fadeOut(animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing))
                },
                label = "tab",
            ) { current ->
                CompositionLocalProvider(LocalTabAnimatedVisibilityScope provides this) {
                    when (current) {
                        "home" -> {
                            ProvideHeroVisibility(navScope, namespace = "home") {
                                val usageDays by usageStats.days.collectAsStateWithLifecycle()
                                if (adaptive.useTwoPane) {
                                    var activeHomePane by rememberSaveable {
                                        mutableStateOf(
                                            if (homeArticle != null) "article" else "guide:${guideCatalog.first().id}",
                                        )
                                    }
                                    Row(Modifier.fillMaxSize()) {
                                        Box(
                                            Modifier
                                                .width((adaptive.widthDp * 0.48f).coerceIn(360.dp, 460.dp))
                                                .fillMaxHeight(),
                                        ) {
                                            PageSurface(card = false, contentInset = false) {
                                                HomeScreen(
                                                    intro = homeIntro,
                                                    usageDays = usageDays,
                                                    article = homeArticle,
                                                    scrollToTopSignal = tabReselectVersion,
                                                    selectedItemKey = activeHomePane,
                                                    onOpenGuide = { activeHomePane = "guide:$it" },
                                                    onOpenArticle = { activeHomePane = "article" },
                                                    onShuffleArticle = onShuffleArticle,
                                                    onOpenUsage = { activeHomePane = "usage" },
                                                    onOpenSupport = { activeHomePane = "support" },
                                                )
                                            }
                                        }
                                        PaneDivider()
                                        Box(Modifier.weight(1f).fillMaxHeight()) {
                                            PageSurface(card = false, contentInset = true) {
                                                AnimatedContent(
                                                    targetState = activeHomePane,
                                                    transitionSpec = {
                                                        fadeIn(tween(180)) togetherWith fadeOut(tween(120))
                                                    },
                                                    label = "home-detail-pane",
                                                ) { pane ->
                                                    when {
                                                        pane == "article" && homeArticle != null -> ArticleScreen(
                                                            article = homeArticle,
                                                            onBack = null,
                                                            onShuffle = onShuffleArticle,
                                                        )
                                                        pane == "support" -> SupportScreen(
                                                            onOpenArticle = homeArticle?.let {
                                                                { activeHomePane = "article" }
                                                            },
                                                            onBack = null,
                                                        )
                                                        pane == "usage" -> UsageStatsScreen(
                                                            days = usageDays,
                                                            onClear = usageStats::clear,
                                                            onBack = null,
                                                        )
                                                        pane.startsWith("guide:") -> {
                                                            val guide = guideById(pane.removePrefix("guide:"))
                                                                ?: guideCatalog.first()
                                                            GuideScreen(guide = guide, onBack = null)
                                                        }
                                                        else -> GuideScreen(
                                                            guide = guideCatalog.first(),
                                                            onBack = null,
                                                        )
                                                    }
                                                }
                                            }
                                        }
                                    }
                                } else {
                                    PageSurface(card = false, contentInset = false) {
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
                                        )
                                    }
                                }
                            }
                        }

                        "explore" -> {
                            PageSurface(card = false, contentInset = false) {
                                ExploreScreen(
                                    scrollToTopSignal = tabReselectVersion,
                                    onOpenNovels = { navController.navigate("novel-browse") },
                                    onOpenComics = { navController.navigate("comic-browse") },
                                    onOpenLiterature = { navController.navigate("literature-browse") },
                                    onSelectVideoCategory = { category ->
                                        navController.navigate("video-category/${category.id}")
                                    },
                                )
                            }
                        }

                        "account" -> {
                            val novelFavs by novelFavoriteStore.entries.collectAsStateWithLifecycle()
                            val comicFavs by comicFavoriteStore.entries.collectAsStateWithLifecycle()
                            val litFavs by literatureStore.favorites.collectAsStateWithLifecycle()
                            val videoFavs by videoFavoriteStore.entries.collectAsStateWithLifecycle()
                            val novelHist by novelHistoryStore.entries.collectAsStateWithLifecycle()
                            val comicHist by comicHistoryStore.entries.collectAsStateWithLifecycle()
                            val litHist by literatureHistoryStore.entries.collectAsStateWithLifecycle()
                            val usageDays by usageStats.days.collectAsStateWithLifecycle()
                            val videoHistCount = remember(current) { videoHistoryStore.recent().size }
                            val favoritesCount = novelFavs.size + comicFavs.size + litFavs.size + videoFavs.size
                            val historyCount = novelHist.size + comicHist.size + litHist.size + videoHistCount

                            if (adaptive.useTwoPane) {
                                // NOTE: 宽屏「我的」默认停在本地设置，不触发远端影片收藏请求，兼顾隐私与零预拉约定。
                                var activeAccountPane by rememberSaveable { mutableStateOf("settings") }
                                Row(Modifier.fillMaxSize()) {
                                    Box(
                                        Modifier
                                            .width((adaptive.widthDp * 0.36f).coerceIn(300.dp, 360.dp))
                                            .fillMaxHeight(),
                                    ) {
                                        PageSurface(card = false, contentInset = false) {
                                            MyHomeScreen(
                                                favoritesCount = favoritesCount,
                                                historyCount = historyCount,
                                                usageDays = usageDays,
                                                scrollToTopSignal = tabReselectVersion,
                                                selectedItemKey = activeAccountPane,
                                                onOpenFavorites = { activeAccountPane = "favorites" },
                                                onOpenHistory = { activeAccountPane = "history" },
                                                onOpenUsage = { activeAccountPane = "usage" },
                                                onOpenSettings = { activeAccountPane = "settings" },
                                            )
                                        }
                                    }
                                    PaneDivider()
                                    Box(Modifier.weight(1f).fillMaxHeight()) {
                                        PageSurface(card = false, contentInset = true) {
                                            AnimatedContent(
                                                targetState = activeAccountPane,
                                                transitionSpec = {
                                                    fadeIn(tween(180)) togetherWith fadeOut(tween(120))
                                                },
                                                label = "account-detail-pane",
                                            ) { pane ->
                                                when (pane) {
                                                    "settings" -> SettingsScreen(
                                                        appLanguage = settingsState.appLanguage,
                                                        themeMode = settingsState.themeMode,
                                                        colorSource = settingsState.colorSource,
                                                        pureBlack = settingsState.pureBlack,
                                                        onAppLanguageChange = settingsActions.onAppLanguageChange,
                                                        onThemeModeChange = settingsActions.onThemeModeChange,
                                                        onColorSourceChange = settingsActions.onColorSourceChange,
                                                        onPureBlackChange = settingsActions.onPureBlackChange,
                                                        onBack = null,
                                                    )
                                                    "usage" -> UsageStatsScreen(
                                                        days = usageDays,
                                                        onClear = usageStats::clear,
                                                        onBack = null,
                                                    )
                                                    else -> UnifiedLibraryRouteContent(
                                                        initialTab = if (pane == "favorites") 0 else 1,
                                                        api = api,
                                                        literatureRepository = literatureRepository,
                                                        literatureStore = literatureStore,
                                                        literatureHistoryStore = literatureHistoryStore,
                                                        novelFavoriteStore = novelFavoriteStore,
                                                        novelHistoryStore = novelHistoryStore,
                                                        comicFavoriteStore = comicFavoriteStore,
                                                        comicHistoryStore = comicHistoryStore,
                                                        videoFavoriteStore = videoFavoriteStore,
                                                        historyStore = videoHistoryStore,
                                                        onOpen = { navController.navigate(it) },
                                                        onBack = null,
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            } else {
                                PageSurface(card = false, contentInset = false) {
                                    MyHomeScreen(
                                        favoritesCount = favoritesCount,
                                        historyCount = historyCount,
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
            }

            if (!railVisible) {
                val bg = MaterialTheme.colorScheme.background
                Box(
                    Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .height(dockBottomMargin + 28.dp)
                        .background(
                            Brush.verticalGradient(
                                colorStops = arrayOf(
                                    0f to Color.Transparent,
                                    0.55f to bg.copy(alpha = 0.24f),
                                    1f to bg.copy(alpha = 0.52f),
                                ),
                            ),
                        ),
                )

                val dark = LocalDarkTheme.current
                val selectedIndex = topLevels.indexOfFirst { it.route == selectedTopRoute }.coerceAtLeast(0)
                val indicatorIndex = remember { Animatable(selectedIndex.toFloat()) }
                val coroutineScope = rememberCoroutineScope()
                var dragging by remember { mutableStateOf(false) }
                var dragRawIndex by remember { mutableStateOf(selectedIndex.toFloat()) }
                var pressedRoute by remember { mutableStateOf<String?>(null) }
                val anyPressed = pressedRoute != null || dragging
                val selectedPressed = pressedRoute == selectedTopRoute || dragging
                LaunchedEffect(selectedIndex) {
                    if (!dragging) {
                        indicatorIndex.animateTo(
                            targetValue = selectedIndex.toFloat(),
                            animationSpec = spring(dampingRatio = 0.68f, stiffness = 420f),
                        )
                    }
                }
                val dockSwell by animateFloatAsState(
                    targetValue = if (anyPressed) 1.018f else 1f,
                    animationSpec = spring(dampingRatio = 0.60f, stiffness = 340f),
                    label = "dock-swell",
                )
                val lensLift by animateFloatAsState(
                    targetValue = if (selectedPressed) 1f else 0f,
                    animationSpec = spring(dampingRatio = 0.60f, stiffness = 340f),
                    label = "dock-lens-lift",
                )
                val travel = abs(selectedIndex.toFloat() - indicatorIndex.value)
                val stretch = if (dragging) 0.14f else min(0.18f, travel * 0.18f)
                val lensPlatterColor = if (dark) {
                    Color.White.copy(alpha = 0.10f + 0.04f * lensLift)
                } else {
                    MaterialTheme.colorScheme.primary.copy(alpha = 0.11f + 0.04f * lensLift)
                }
                val lensRimColor = if (dark) {
                    Color.White.copy(alpha = 0.16f + 0.08f * lensLift)
                } else {
                    Color.White.copy(alpha = 0.55f + 0.20f * lensLift)
                }
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .padding(start = 20.dp, end = 20.dp, bottom = dockBottomMargin)
                        .fillMaxWidth()
                        .widthIn(max = 312.dp)
                        .graphicsLayer {
                            scaleX = dockSwell
                            scaleY = dockSwell
                        }
                        .liquidGlass(glassState, navigationStyle)
                        .clip(navigationShape),
                    contentAlignment = Alignment.Center,
                ) {
                    BoxWithConstraints(
                        Modifier
                            .fillMaxWidth()
                            .height(navigationHeight)
                            .padding(4.dp)
                            .selectableGroup(),
                    ) {
                        val itemWidth = maxWidth / topLevels.size
                        val itemWidthPx = with(LocalDensity.current) { itemWidth.toPx() }
                        val maxIdx = (topLevels.size - 1).toFloat()
                        Box(
                            Modifier
                                .offset {
                                    IntOffset((itemWidthPx * indicatorIndex.value).roundToInt(), 0)
                                }
                                .width(itemWidth)
                                .fillMaxHeight()
                                .graphicsLayer {
                                    val liftScale = 1f + 0.06f * lensLift
                                    scaleX = liftScale * (1f + stretch)
                                    scaleY = liftScale * (1f - stretch * 0.42f)
                                }
                                .background(lensPlatterColor, CircleShape)
                                .border(0.5.dp, lensRimColor, CircleShape),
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
                                            onTabReselect()
                                        } else {
                                            onTabChange(item.route)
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
                                        dragRawIndex = indicatorIndex.value
                                        coroutineScope.launch { indicatorIndex.stop() }
                                    },
                                    onDrag = { amount ->
                                        dragRawIndex += amount / itemWidthPx
                                        val damped = when {
                                            dragRawIndex < 0f -> dockRubberBand(dragRawIndex, 0.24f)
                                            dragRawIndex > maxIdx -> maxIdx + dockRubberBand(dragRawIndex - maxIdx, 0.24f)
                                            else -> dragRawIndex
                                        }
                                        coroutineScope.launch { indicatorIndex.snapTo(damped) }
                                    },
                                    onDragEnd = {
                                        dragging = false
                                        val target = dragRawIndex.roundToInt().coerceIn(topLevels.indices)
                                        if (target == selectedIndex) {
                                            coroutineScope.launch {
                                                indicatorIndex.animateTo(
                                                    targetValue = target.toFloat(),
                                                    animationSpec = spring(dampingRatio = 0.68f, stiffness = 420f),
                                                )
                                            }
                                        } else {
                                            onTabChange(topLevels[target].route)
                                        }
                                    },
                                    onDragCancel = {
                                        dragging = false
                                        coroutineScope.launch {
                                            indicatorIndex.animateTo(
                                                targetValue = selectedIndex.toFloat(),
                                                animationSpec = spring(dampingRatio = 0.68f, stiffness = 420f),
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
}

private fun dockRubberBand(overshoot: Float, limit: Float): Float {
    val pull = 1f - 1f / (abs(overshoot) * 0.55f / limit + 1f)
    return limit * pull * sign(overshoot)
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
            MaterialTheme.colorScheme.primary
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant
        },
        animationSpec = tween(durationMillis = 160),
        label = "navigation-content",
    )
    val interactionSource = remember { MutableInteractionSource() }
    val interactionPressed by interactionSource.collectIsPressedAsState()
    LaunchedEffect(interactionPressed) {
        onPressChange(interactionPressed)
    }
    val iconScale by animateFloatAsState(
        targetValue = if (selected) 1.05f else 1f,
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
                scaleY = iconScale
            },
        )
        Spacer(Modifier.height(1.dp))
        Text(
            text = stringResource(item.labelRes),
            color = contentColor,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 10.sp,
                lineHeight = 12.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            ),
            maxLines = 1,
        )
    }
}
