@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.comics

import android.view.KeyEvent
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculatePan
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.FormatListBulleted
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SwapVert
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.ViewCarousel
import androidx.compose.material.icons.outlined.ViewDay
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.missu.R
import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.data.comic.ComicImage
import app.missu.data.store.ComicReadMode
import app.missu.data.store.ComicReaderBackground
import app.missu.data.store.ComicReaderPrefs
import app.missu.data.store.ReaderOrientation
import app.missu.ui.common.text
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.HardwareKeyHandler
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.ReaderWindowEffects
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.novels.ReaderPillSelectorRow
import app.missu.ui.novels.ReaderSwitchRow
import app.missu.ui.novels.rememberClockText
import coil3.SingletonImageLoader
import coil3.compose.AsyncImagePainter
import coil3.compose.rememberAsyncImagePainter
import coil3.request.ImageRequest
import coil3.request.maxBitmapSize
import coil3.size.Size
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt

private enum class ComicReaderSheet {
    NONE,
    DIRECTORY,
    SETTINGS,
}

@Composable
fun ComicReaderScreen(
    title: String,
    state: ComicReaderUiState,
    prefs: ComicReaderPrefs,
    onUpdatePrefs: ((ComicReaderPrefs) -> ComicReaderPrefs) -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onChapterChange: (ComicDetail, ComicChapter, Int) -> Unit,
    favorite: Boolean,
    onToggleFavorite: (ComicDetail) -> Unit,
    onOpenDetail: (ComicDetail) -> Unit,
    onPageChange: (Int) -> Unit = {},
    modifier: Modifier = Modifier,
) {
    var controlsVisible by remember { mutableStateOf(false) }
    var activeSheet by remember { mutableStateOf(ComicReaderSheet.NONE) }
    var currentPageIndex by remember { mutableIntStateOf(0) }
    var scrubbingPage by remember { mutableStateOf<Int?>(null) }
    var seekPageAction by remember { mutableStateOf<((Int) -> Unit)?>(null) }
    var stepPageAction by remember { mutableStateOf<((Int) -> Unit)?>(null) }

    val content = state as? ComicReaderUiState.Content
    val context = LocalContext.current
    val focusRequester = remember { FocusRequester() }
    val clockText = rememberClockText()

    val canvasBackground = when (prefs.background) {
        ComicReaderBackground.PURE_BLACK -> Color.Black
        ComicReaderBackground.DARK_GRAY -> Color(0xFF141518)
        ComicReaderBackground.WHITE -> Color(0xFFF6F6F6)
    }
    val lightCanvas = prefs.background == ComicReaderBackground.WHITE

    ReaderWindowEffects(
        keepScreenOn = prefs.keepScreenOn,
        brightnessPercent = prefs.brightnessPercent,
        orientation = prefs.orientation,
        lightCanvas = if (controlsVisible) false else lightCanvas,
        immersiveSystemBars = !controlsVisible && activeSheet == ComicReaderSheet.NONE && content != null,
    )

    LaunchedEffect(content?.chapter?.id, activeSheet) {
        if (activeSheet == ComicReaderSheet.NONE) {
            runCatching { focusRequester.requestFocus() }
        }
    }

    HardwareKeyHandler(enabled = activeSheet == ComicReaderSheet.NONE) { event ->
        if (event.action != KeyEvent.ACTION_DOWN) return@HardwareKeyHandler false
        if (event.isCtrlPressed || event.isAltPressed || event.isMetaPressed) return@HardwareKeyHandler false
        when (event.keyCode) {
            KeyEvent.KEYCODE_VOLUME_DOWN -> if (prefs.volumeKeyTurn) {
                stepPageAction?.invoke(1)
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_VOLUME_UP -> if (prefs.volumeKeyTurn) {
                stepPageAction?.invoke(-1)
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_SPACE -> {
                stepPageAction?.invoke(if (event.isShiftPressed) -1 else 1)
                true
            }

            KeyEvent.KEYCODE_PAGE_DOWN, KeyEvent.KEYCODE_DPAD_DOWN -> {
                stepPageAction?.invoke(1)
                true
            }

            KeyEvent.KEYCODE_PAGE_UP, KeyEvent.KEYCODE_DPAD_UP -> {
                stepPageAction?.invoke(-1)
                true
            }

            KeyEvent.KEYCODE_DPAD_RIGHT -> {
                stepPageAction?.invoke(if (prefs.mode == ComicReadMode.RTL) -1 else 1)
                true
            }

            KeyEvent.KEYCODE_DPAD_LEFT -> {
                stepPageAction?.invoke(if (prefs.mode == ComicReadMode.RTL) 1 else -1)
                true
            }

            KeyEvent.KEYCODE_LEFT_BRACKET -> {
                if (event.repeatCount == 0) {
                    content?.previousChapter?.let(onOpenChapter)
                }
                true
            }

            KeyEvent.KEYCODE_RIGHT_BRACKET -> {
                if (event.repeatCount == 0) {
                    content?.nextChapter?.let(onOpenChapter)
                }
                true
            }

            KeyEvent.KEYCODE_ESCAPE -> if (controlsVisible) {
                controlsVisible = false
                true
            } else {
                false
            }

            else -> false
        }
    }

    // 自动用 Coil 后台预加载接下来 3 张高清原图，大幅降低翻页等待时间。
    LaunchedEffect(content?.chapter?.id, currentPageIndex) {
        val pages = content?.pages ?: return@LaunchedEffect
        if (pages.isEmpty()) return@LaunchedEffect
        val imageLoader = SingletonImageLoader.get(context)
        val start = (currentPageIndex + 1).coerceAtLeast(0)
        val end = (currentPageIndex + 3).coerceAtMost(pages.lastIndex)
        for (idx in start..end) {
            val req = ImageRequest.Builder(context)
                .comicImage(pages[idx])
                .maxBitmapSize(Size.ORIGINAL)
                .build()
            imageLoader.enqueue(req)
        }
    }

    BackHandler(enabled = controlsVisible) {
        controlsVisible = false
    }

    Box(
        modifier
            .fillMaxSize()
            .background(canvasBackground)
            .focusRequester(focusRequester)
            .focusable(),
    ) {
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                ComicReaderUiState.Loading -> LoadingHint()
                is ComicReaderUiState.Error -> ErrorHint(current.message.text(), onRetry)
                is ComicReaderUiState.Content -> key(current.chapter.id, prefs.mode) {
                    val pageRatios = remember(current.chapter.id) { mutableStateMapOf<String, Float>() }
                    val safeInitialPage = current.initialPage.coerceIn(0, current.pages.lastIndex.coerceAtLeast(0))

                    LaunchedEffect(current.chapter.id) {
                        controlsVisible = false
                        scrubbingPage = null
                        currentPageIndex = safeInitialPage
                    }
                    LaunchedEffect(current.chapter.id, current.detail.title) {
                        if (current.chapter.id.isNotEmpty() && current.detail.title.isNotBlank()) {
                            onChapterChange(current.detail, current.chapter, current.initialPage)
                        }
                    }

                    if (prefs.mode == ComicReadMode.WEBTOON) {
                        ComicWebtoonCanvas(
                            current = current,
                            initialPage = safeInitialPage,
                            pageGapDp = prefs.pageGapDp,
                            tapTurnPage = prefs.tapTurnPage,
                            controlsVisible = controlsVisible,
                            canvasBackground = canvasBackground,
                            pageRatios = pageRatios,
                            onControlsVisibleChange = { controlsVisible = it },
                            onPageChanged = { page ->
                                currentPageIndex = page
                                onPageChange(page)
                            },
                            onRegisterSeek = { seekPageAction = it },
                            onRegisterStep = { stepPageAction = it },
                            onOpenChapter = onOpenChapter,
                        )
                    } else {
                        ComicPagedCanvas(
                            current = current,
                            initialPage = safeInitialPage,
                            rtl = prefs.mode == ComicReadMode.RTL,
                            tapTurnPage = prefs.tapTurnPage,
                            controlsVisible = controlsVisible,
                            canvasBackground = canvasBackground,
                            onControlsVisibleChange = { controlsVisible = it },
                            onPageChanged = { page ->
                                currentPageIndex = page
                                onPageChange(page)
                            },
                            onRegisterSeek = { seekPageAction = it },
                            onRegisterStep = { stepPageAction = it },
                            onOpenChapter = onOpenChapter,
                        )
                    }
                }
            }
        }

        // 沉浸态极简右下角页码徽标（不遮挡核心画面、可关闭）
        if (content != null && content.pages.isNotEmpty() && prefs.showPageOverlay && !controlsVisible) {
            val shown = (currentPageIndex + 1).coerceIn(1, content.pages.size)
            Box(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .navigationBarsPadding()
                    .padding(end = 12.dp, bottom = 10.dp)
                    .background(Color.Black.copy(alpha = 0.56f), CircleShape)
                    .padding(horizontal = 10.dp, vertical = 4.dp),
            ) {
                Text(
                    text = "$shown / ${content.pages.size}  ·  $clockText",
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                    color = Color.White.copy(alpha = 0.88f),
                )
            }
        }

        // 拖动页码滑块时的中心预览气泡
        if (scrubbingPage != null && content != null && content.pages.isNotEmpty()) {
            Surface(
                modifier = Modifier.align(Alignment.Center),
                shape = CircleShape,
                color = Color.Black.copy(alpha = 0.84f),
                border = BorderStroke(0.8.dp, Color.White.copy(alpha = 0.18f)),
            ) {
                Text(
                    text = "${(scrubbingPage!! + 1).coerceIn(1, content.pages.size)} / ${content.pages.size}",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                    color = Color.White,
                    modifier = Modifier.padding(horizontal = 22.dp, vertical = 10.dp),
                )
            }
        }

        // 顶部黑色半透明控制栏
        AnimatedVisibility(
            visible = controlsVisible || content == null,
            modifier = Modifier.align(Alignment.TopCenter),
            enter = slideInVertically(tween(180)) { -it } + fadeIn(tween(150)),
            exit = slideOutVertically(tween(160)) { -it } + fadeOut(tween(140)),
        ) {
            ReaderTopBar(
                title = content?.chapter?.title?.ifBlank { title } ?: title,
                subtitle = content?.detail?.title,
                pageBadge = content?.takeIf { it.pages.isNotEmpty() }?.let {
                    "${(currentPageIndex + 1).coerceAtMost(it.pages.size)} / ${it.pages.size}"
                },
                onBack = onBack,
            ) {
                if (content != null) {
                    TooltipIconButton(
                        icon = if (favorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = stringResource(
                            if (favorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                        ),
                        onClick = { onToggleFavorite(content.detail) },
                        tint = if (favorite) MaterialTheme.colorScheme.primary else Color.White,
                    )
                    TooltipIconButton(
                        icon = Icons.Outlined.Info,
                        contentDescription = stringResource(R.string.comic_view_detail),
                        onClick = {
                            controlsVisible = false
                            onOpenDetail(content.detail)
                        },
                        tint = Color.White,
                    )
                }
            }
        }

        // 底部黑色半透明控制台（上下话 + 实时页码拖动条 + 目录/阅读模式快切/阅读设置）
        AnimatedVisibility(
            visible = controlsVisible && content != null,
            modifier = Modifier.align(Alignment.BottomCenter),
            enter = slideInVertically(tween(200)) { it } + fadeIn(tween(150)),
            exit = slideOutVertically(tween(160)) { it } + fadeOut(tween(140)),
        ) {
            if (content != null) {
                val totalPages = content.pages.size
                val switching = content.switchTarget != null && content.switchError == null
                val activePage = (scrubbingPage ?: currentPageIndex).coerceIn(0, (totalPages - 1).coerceAtLeast(0))
                Surface(
                    color = Color(0xEB111215),
                    shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
                    border = BorderStroke(0.5.dp, Color.White.copy(alpha = 0.12f)),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .navigationBarsPadding()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            IconButton(
                                onClick = { content.previousChapter?.let(onOpenChapter) },
                                enabled = content.previousChapter != null && !switching,
                            ) {
                                Icon(
                                    Icons.AutoMirrored.Outlined.KeyboardArrowLeft,
                                    contentDescription = stringResource(R.string.comic_previous_chapter),
                                    tint = if (content.previousChapter != null) {
                                        Color.White
                                    } else {
                                        Color.White.copy(alpha = 0.3f)
                                    },
                                )
                            }
                            if (totalPages > 1) {
                                Slider(
                                    value = activePage.toFloat(),
                                    onValueChange = { v -> scrubbingPage = v.roundToInt() },
                                    onValueChangeFinished = {
                                        val target = scrubbingPage ?: return@Slider
                                        scrubbingPage = null
                                        seekPageAction?.invoke(target.coerceIn(0, totalPages - 1))
                                    },
                                    valueRange = 0f..(totalPages - 1).toFloat(),
                                    modifier = Modifier.weight(1f),
                                )
                            } else {
                                Text(
                                    text = if (totalPages == 1) "1 / 1" else "",
                                    color = Color.White.copy(alpha = 0.72f),
                                    style = MaterialTheme.typography.labelMedium,
                                    textAlign = TextAlign.Center,
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            IconButton(
                                onClick = { content.nextChapter?.let(onOpenChapter) },
                                enabled = content.nextChapter != null && !switching,
                            ) {
                                Icon(
                                    Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                    contentDescription = stringResource(R.string.comic_next_chapter),
                                    tint = if (content.nextChapter != null) {
                                        Color.White
                                    } else {
                                        Color.White.copy(alpha = 0.3f)
                                    },
                                )
                            }
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceEvenly,
                        ) {
                            ComicControlAction(
                                icon = Icons.Outlined.FormatListBulleted,
                                label = stringResource(R.string.comic_chapter_directory),
                                onClick = {
                                    controlsVisible = false
                                    activeSheet = ComicReaderSheet.DIRECTORY
                                },
                            )
                            ComicControlAction(
                                icon = if (prefs.mode == ComicReadMode.WEBTOON) {
                                    Icons.Outlined.ViewDay
                                } else {
                                    Icons.Outlined.ViewCarousel
                                },
                                label = stringResource(prefs.mode.shortLabelRes),
                                onClick = {
                                    val nextMode = when (prefs.mode) {
                                        ComicReadMode.WEBTOON -> ComicReadMode.LTR
                                        ComicReadMode.LTR -> ComicReadMode.RTL
                                        ComicReadMode.RTL -> ComicReadMode.WEBTOON
                                    }
                                    onUpdatePrefs { it.copy(mode = nextMode) }
                                },
                            )
                            ComicControlAction(
                                icon = Icons.Outlined.Tune,
                                label = stringResource(R.string.reader_comic_settings_action),
                                onClick = {
                                    controlsVisible = false
                                    activeSheet = ComicReaderSheet.SETTINGS
                                },
                            )
                        }
                    }
                }
            }
        }
    }

    when (activeSheet) {
        ComicReaderSheet.DIRECTORY -> if (content != null) {
            ChapterDirectorySheet(
                detail = content.detail,
                currentChapter = content.chapter,
                onDismiss = { activeSheet = ComicReaderSheet.NONE },
                onOpenChapter = onOpenChapter,
                onOpenDetail = { onOpenDetail(content.detail) },
            )
        }
        ComicReaderSheet.SETTINGS -> ComicReaderSettingsSheet(
            prefs = prefs,
            onUpdatePrefs = onUpdatePrefs,
            onDismiss = { activeSheet = ComicReaderSheet.NONE },
        )
        ComicReaderSheet.NONE -> Unit
    }
}

/**
 * 条漫无缝竖滚画布：支持双指捏合缩放、双击局部放大/还原、放大态自由平移与 1x 原生流畅惯性滚动，
 * 以及点击上下边缘平滑翻屏。
 */
@Composable
private fun ComicWebtoonCanvas(
    current: ComicReaderUiState.Content,
    initialPage: Int,
    pageGapDp: Int,
    tapTurnPage: Boolean,
    controlsVisible: Boolean,
    canvasBackground: Color,
    pageRatios: MutableMap<String, Float>,
    onControlsVisibleChange: (Boolean) -> Unit,
    onPageChanged: (Int) -> Unit,
    onRegisterSeek: ((Int) -> Unit) -> Unit,
    onRegisterStep: ((Int) -> Unit) -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
) {
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = initialPage)
    val scope = rememberCoroutineScope()
    var viewportSize by remember { mutableStateOf(IntSize.Zero) }
    var targetScale by remember { mutableFloatStateOf(1f) }
    var panOffset by remember { mutableStateOf(Offset.Zero) }
    val scale by animateFloatAsState(
        targetValue = targetScale,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = 420f),
        label = "webtoon-zoom",
    )

    fun clampOffset(raw: Offset, s: Float): Offset {
        if (s <= 1.01f || viewportSize.width == 0 || viewportSize.height == 0) return Offset.Zero
        val maxX = (viewportSize.width * (s - 1f)) / 2f
        val maxY = (viewportSize.height * (s - 1f)) / 2f
        return Offset(raw.x.coerceIn(-maxX, maxX), raw.y.coerceIn(-maxY, maxY))
    }

    LaunchedEffect(listState, viewportSize) {
        onRegisterSeek { targetPage ->
            scope.launch {
                listState.scrollToItem(targetPage.coerceIn(0, current.pages.lastIndex.coerceAtLeast(0)))
            }
        }
        onRegisterStep { dir ->
            val step = (viewportSize.height * 0.82f).coerceAtLeast(240f)
            scope.launch {
                listState.animateScrollBy(step * dir)
            }
        }
    }

    LaunchedEffect(listState) {
        snapshotFlow { listState.firstVisibleItemIndex }
            .distinctUntilChanged()
            .collect { index ->
                val clamped = index.coerceIn(0, current.pages.lastIndex.coerceAtLeast(0))
                onPageChanged(clamped)
            }
    }

    LaunchedEffect(listState) {
        snapshotFlow { listState.isScrollInProgress }.collect { scrolling ->
            if (scrolling && controlsVisible) onControlsVisibleChange(false)
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .onSizeChanged { viewportSize = it }
            .pointerInput(current.chapter.id) {
                awaitEachGesture {
                    awaitFirstDown(requireUnconsumed = false)
                    do {
                        val event = awaitPointerEvent()
                        val pressedCount = event.changes.count { it.pressed }
                        if (pressedCount >= 2) {
                            val zoomChange = event.calculateZoom()
                            val panChange = event.calculatePan()
                            val nextScale = (targetScale * zoomChange).coerceIn(1f, 3f)
                            targetScale = nextScale
                            panOffset = clampOffset(panOffset + panChange, nextScale)
                            event.changes.forEach { it.consume() }
                        } else if (targetScale > 1.02f && pressedCount == 1) {
                            val panChange = event.calculatePan()
                            if (abs(panChange.x) > 0.5f || abs(panChange.y) > 0.5f) {
                                panOffset = clampOffset(panOffset + panChange, targetScale)
                                event.changes.forEach { it.consume() }
                            }
                        }
                    } while (event.changes.any { it.pressed })
                    if (targetScale < 1.04f) {
                        targetScale = 1f
                        panOffset = Offset.Zero
                    }
                }
            }
            .pointerInput(current.chapter.id, tapTurnPage, controlsVisible) {
                detectTapGestures(
                    onDoubleTap = { tap ->
                        if (targetScale > 1.05f) {
                            targetScale = 1f
                            panOffset = Offset.Zero
                        } else {
                            val next = 2.2f
                            targetScale = next
                            val center = Offset(viewportSize.width / 2f, viewportSize.height / 2f)
                            panOffset = clampOffset((center - tap) * (next - 1f), next)
                        }
                    },
                    onTap = { tap ->
                        if (controlsVisible) {
                            onControlsVisibleChange(false)
                        } else if (tapTurnPage && targetScale <= 1.02f && viewportSize.height > 0) {
                            val ratio = tap.y / viewportSize.height.toFloat()
                            when {
                                ratio < 0.25f -> scope.launch {
                                    listState.animateScrollBy(-viewportSize.height * 0.82f)
                                }
                                ratio > 0.75f -> scope.launch {
                                    listState.animateScrollBy(viewportSize.height * 0.82f)
                                }
                                else -> onControlsVisibleChange(true)
                            }
                        } else {
                            onControlsVisibleChange(!controlsVisible)
                        }
                    },
                )
            },
    ) {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val horizontalPad = adaptiveHorizontalPadding(maxWidth, AdaptiveWidths.WebtoonMaxWidth, 0.dp)
            LazyColumn(
                state = listState,
                userScrollEnabled = targetScale <= 1.02f,
                contentPadding = PaddingValues(horizontal = horizontalPad),
                verticalArrangement = Arrangement.spacedBy(pageGapDp.dp),
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        scaleX = scale
                        scaleY = scale
                        translationX = panOffset.x
                        translationY = panOffset.y
                    },
            ) {
                if (current.pages.isEmpty()) {
                    item(key = "empty") {
                        Box(Modifier.fillMaxWidth().height(320.dp)) {
                            EmptyHint(
                                icon = Icons.Outlined.MenuBook,
                                title = stringResource(
                                    if (current.chapter.id.isEmpty()) R.string.comic_no_chapters
                                    else R.string.comic_reader_empty,
                                ),
                            )
                        }
                    }
                }
                itemsIndexed(
                    items = current.pages,
                    key = { _, page -> "${current.chapter.id}:${page.url}" },
                ) { index, page ->
                    ComicWebtoonImage(
                        page = page,
                        index = index,
                        cachedRatio = pageRatios[page.url],
                        canvasBackground = canvasBackground,
                        onRatioResolved = { ratio -> pageRatios[page.url] = ratio },
                    )
                }
                if (current.chapter.id.isNotEmpty()) {
                    item(key = "chapter-end") {
                        ChapterEnd(current = current, onOpenChapter = onOpenChapter)
                    }
                }
            }
        }
    }
}

/**
 * 单页翻页画布（支持左→右与日漫右→左）：每页独立双指缩放、双击放大与边缘轻点翻页。
 */
@Composable
private fun ComicPagedCanvas(
    current: ComicReaderUiState.Content,
    initialPage: Int,
    rtl: Boolean,
    tapTurnPage: Boolean,
    controlsVisible: Boolean,
    canvasBackground: Color,
    onControlsVisibleChange: (Boolean) -> Unit,
    onPageChanged: (Int) -> Unit,
    onRegisterSeek: ((Int) -> Unit) -> Unit,
    onRegisterStep: ((Int) -> Unit) -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
) {
    val totalCount = current.pages.size + if (current.chapter.id.isNotEmpty()) 1 else 0
    val safeTotal = totalCount.coerceAtLeast(1)
    val pagerState = rememberPagerState(
        initialPage = initialPage.coerceIn(0, safeTotal - 1),
        pageCount = { safeTotal },
    )
    val scope = rememberCoroutineScope()
    var zoomed by remember { mutableStateOf(false) }

    LaunchedEffect(pagerState) {
        onRegisterSeek { target ->
            scope.launch {
                pagerState.scrollToPage(target.coerceIn(0, safeTotal - 1))
            }
        }
        onRegisterStep { dir ->
            val target = (pagerState.currentPage + dir).coerceIn(0, safeTotal - 1)
            if (target != pagerState.currentPage) {
                scope.launch { pagerState.animateScrollToPage(target) }
            }
        }
    }

    LaunchedEffect(pagerState) {
        snapshotFlow { pagerState.currentPage }
            .distinctUntilChanged()
            .collect { page ->
                zoomed = false
                if (page in current.pages.indices) {
                    onPageChanged(page)
                }
            }
    }

    LaunchedEffect(pagerState) {
        snapshotFlow { pagerState.isScrollInProgress }.collect { scrolling ->
            if (scrolling && controlsVisible) onControlsVisibleChange(false)
        }
    }

    HorizontalPager(
        state = pagerState,
        reverseLayout = rtl,
        beyondViewportPageCount = 2,
        userScrollEnabled = !zoomed,
        modifier = Modifier.fillMaxSize(),
    ) { pageIdx ->
        if (current.pages.isEmpty() && pageIdx == 0) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                EmptyHint(
                    icon = Icons.Outlined.MenuBook,
                    title = stringResource(
                        if (current.chapter.id.isEmpty()) R.string.comic_no_chapters
                        else R.string.comic_reader_empty,
                    ),
                )
            }
        } else if (pageIdx < current.pages.size) {
            ZoomableSingleComicPage(
                page = current.pages[pageIdx],
                index = pageIdx,
                rtl = rtl,
                tapTurnPage = tapTurnPage,
                controlsVisible = controlsVisible,
                canvasBackground = canvasBackground,
                onZoomStateChange = { isZoomed -> zoomed = isZoomed },
                onTapCenter = { onControlsVisibleChange(!controlsVisible) },
                onStepPage = { dir ->
                    val target = (pagerState.currentPage + dir).coerceIn(0, safeTotal - 1)
                    if (target != pagerState.currentPage) {
                        scope.launch { pagerState.animateScrollToPage(target) }
                    }
                },
            )
        } else {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(MaterialTheme.colorScheme.background)
                    .clickable { onControlsVisibleChange(!controlsVisible) },
                contentAlignment = Alignment.Center,
            ) {
                ChapterEnd(current = current, onOpenChapter = onOpenChapter)
            }
        }
    }
}

@Composable
private fun ZoomableSingleComicPage(
    page: ComicImage,
    index: Int,
    rtl: Boolean,
    tapTurnPage: Boolean,
    controlsVisible: Boolean,
    canvasBackground: Color,
    onZoomStateChange: (Boolean) -> Unit,
    onTapCenter: () -> Unit,
    onStepPage: (Int) -> Unit,
) {
    var retryCount by remember(page.url) { mutableIntStateOf(0) }
    var targetScale by remember(page.url) { mutableFloatStateOf(1f) }
    var panOffset by remember(page.url) { mutableStateOf(Offset.Zero) }
    var boxSize by remember { mutableStateOf(IntSize.Zero) }
    val scale by animateFloatAsState(
        targetValue = targetScale,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = 420f),
        label = "page-zoom",
    )

    fun clamp(raw: Offset, s: Float): Offset {
        if (s <= 1.01f || boxSize.width == 0 || boxSize.height == 0) return Offset.Zero
        val maxX = (boxSize.width * (s - 1f)) / 2f
        val maxY = (boxSize.height * (s - 1f)) / 2f
        return Offset(raw.x.coerceIn(-maxX, maxX), raw.y.coerceIn(-maxY, maxY))
    }

    LaunchedEffect(targetScale) {
        onZoomStateChange(targetScale > 1.02f)
    }

    val context = LocalContext.current
    key(retryCount) {
        val request = remember(page) {
            ImageRequest.Builder(context)
                .comicImage(page)
                .maxBitmapSize(Size.ORIGINAL)
                .build()
        }
        val painter = rememberAsyncImagePainter(model = request, contentScale = ContentScale.Fit)
        val painterState by painter.state.collectAsState()
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(canvasBackground)
                .onSizeChanged { boxSize = it }
                .pointerInput(page.url) {
                    awaitEachGesture {
                        awaitFirstDown(requireUnconsumed = false)
                        do {
                            val event = awaitPointerEvent()
                            val pressedCount = event.changes.count { it.pressed }
                            if (pressedCount >= 2) {
                                val next = (targetScale * event.calculateZoom()).coerceIn(1f, 3.5f)
                                targetScale = next
                                panOffset = clamp(panOffset + event.calculatePan(), next)
                                event.changes.forEach { it.consume() }
                            } else if (targetScale > 1.02f && pressedCount == 1) {
                                val pan = event.calculatePan()
                                if (abs(pan.x) > 0.5f || abs(pan.y) > 0.5f) {
                                    panOffset = clamp(panOffset + pan, targetScale)
                                    event.changes.forEach { it.consume() }
                                }
                            }
                        } while (event.changes.any { it.pressed })
                        if (targetScale < 1.04f) {
                            targetScale = 1f
                            panOffset = Offset.Zero
                        }
                    }
                }
                .pointerInput(page.url, rtl, tapTurnPage, controlsVisible) {
                    detectTapGestures(
                        onDoubleTap = { tap ->
                            if (targetScale > 1.05f) {
                                targetScale = 1f
                                panOffset = Offset.Zero
                            } else {
                                val next = 2.4f
                                targetScale = next
                                val center = Offset(boxSize.width / 2f, boxSize.height / 2f)
                                panOffset = clamp((center - tap) * (next - 1f), next)
                            }
                        },
                        onTap = { tap ->
                            if (controlsVisible) {
                                onTapCenter()
                            } else if (tapTurnPage && targetScale <= 1.02f && boxSize.width > 0) {
                                val ratio = tap.x / boxSize.width.toFloat()
                                when {
                                    ratio < 0.27f -> onStepPage(if (rtl) 1 else -1)
                                    ratio > 0.73f -> onStepPage(if (rtl) -1 else 1)
                                    else -> onTapCenter()
                                }
                            } else {
                                onTapCenter()
                            }
                        },
                    )
                },
            contentAlignment = Alignment.Center,
        ) {
            Image(
                painter = painter,
                contentDescription = stringResource(R.string.comic_page_number, index + 1),
                contentScale = ContentScale.Fit,
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        scaleX = scale
                        scaleY = scale
                        translationX = panOffset.x
                        translationY = panOffset.y
                    },
            )
            when (painterState) {
                is AsyncImagePainter.State.Success -> Unit
                is AsyncImagePainter.State.Error -> ComicPageErrorPlaceholder(
                    index = index,
                    onRetry = { retryCount += 1 },
                )
                else -> LoadingIndicator()
            }
        }
    }
}

@Composable
private fun ComicWebtoonImage(
    page: ComicImage,
    index: Int,
    cachedRatio: Float?,
    canvasBackground: Color,
    onRatioResolved: (Float) -> Unit,
) {
    var pageRatio by remember(page.url) { mutableFloatStateOf(cachedRatio ?: 0.72f) }
    var retryCount by remember(page.url) { mutableIntStateOf(0) }
    val context = LocalContext.current
    key(retryCount) {
        val request = remember(page) {
            ImageRequest.Builder(context)
                .comicImage(page)
                .maxBitmapSize(Size.ORIGINAL)
                .build()
        }
        val painter = rememberAsyncImagePainter(
            model = request,
            contentScale = ContentScale.FillWidth,
            onSuccess = { state ->
                val size = state.painter.intrinsicSize
                if (size.width.isFinite() && size.height.isFinite() && size.width > 0f && size.height > 0f) {
                    val ratio = size.width / size.height
                    pageRatio = ratio
                    onRatioResolved(ratio)
                }
            },
        )
        val painterState by painter.state.collectAsState()
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(pageRatio)
                .background(canvasBackground),
            contentAlignment = Alignment.Center,
        ) {
            Image(
                painter = painter,
                contentDescription = stringResource(R.string.comic_page_number, index + 1),
                contentScale = ContentScale.FillWidth,
                modifier = Modifier.fillMaxSize(),
            )
            when (painterState) {
                is AsyncImagePainter.State.Success -> Unit
                is AsyncImagePainter.State.Error -> ComicPageErrorPlaceholder(
                    index = index,
                    onRetry = { retryCount += 1 },
                )
                else -> Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    LoadingIndicator(Modifier.size(32.dp))
                    Text(
                        text = "${index + 1}",
                        style = MaterialTheme.typography.labelMedium,
                        color = Color.White.copy(alpha = 0.45f),
                    )
                }
            }
        }
    }
}

@Composable
private fun ComicPageErrorPlaceholder(
    index: Int,
    onRetry: () -> Unit,
) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.padding(32.dp),
    ) {
        Text(
            text = stringResource(R.string.comic_page_load_failed, index + 1),
            color = Color.White,
            style = MaterialTheme.typography.bodyMedium,
            textAlign = TextAlign.Center,
        )
        FilledTonalButton(
            onClick = onRetry,
            modifier = Modifier.padding(top = 16.dp),
        ) {
            Text(stringResource(R.string.common_retry))
        }
    }
}

@Composable
private fun ComicControlAction(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
) {
    Column(
        modifier = Modifier
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(icon, contentDescription = label, tint = Color.White, modifier = Modifier.size(22.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = Color.White.copy(alpha = 0.88f),
            maxLines = 1,
        )
    }
}

@Composable
private fun ComicReaderSettingsSheet(
    prefs: ComicReaderPrefs,
    onUpdatePrefs: ((ComicReaderPrefs) -> ComicReaderPrefs) -> Unit,
    onDismiss: () -> Unit,
) {
    MissuBottomSheet(onDismissRequest = onDismiss, skipPartiallyExpanded = true) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(
                text = stringResource(R.string.reader_comic_settings_title),
                style = MaterialTheme.typography.titleLarge,
            )

            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_comic_mode_label),
                options = listOf(
                    ComicReadMode.WEBTOON to stringResource(R.string.reader_comic_mode_webtoon),
                    ComicReadMode.LTR to stringResource(R.string.reader_comic_mode_ltr),
                    ComicReadMode.RTL to stringResource(R.string.reader_comic_mode_rtl),
                ),
                selected = prefs.mode,
                onSelect = { mode -> onUpdatePrefs { it.copy(mode = mode) } },
            )

            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_orientation_label),
                options = listOf(
                    ReaderOrientation.AUTO to stringResource(R.string.reader_orientation_auto),
                    ReaderOrientation.PORTRAIT to stringResource(R.string.reader_orientation_portrait),
                    ReaderOrientation.LANDSCAPE to stringResource(R.string.reader_orientation_landscape),
                ),
                selected = prefs.orientation,
                onSelect = { orientation -> onUpdatePrefs { it.copy(orientation = orientation) } },
            )

            if (prefs.mode == ComicReadMode.WEBTOON) {
                ReaderPillSelectorRow(
                    title = stringResource(R.string.reader_comic_gap_label),
                    options = listOf(
                        0 to stringResource(R.string.reader_comic_gap_seamless),
                        8 to stringResource(R.string.reader_comic_gap_spaced),
                    ),
                    selected = if (prefs.pageGapDp <= 0) 0 else 8,
                    onSelect = { gap -> onUpdatePrefs { it.copy(pageGapDp = gap) } },
                )
            }

            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_comic_bg_label),
                options = listOf(
                    ComicReaderBackground.PURE_BLACK to stringResource(R.string.reader_comic_bg_black),
                    ComicReaderBackground.DARK_GRAY to stringResource(R.string.reader_comic_bg_gray),
                    ComicReaderBackground.WHITE to stringResource(R.string.reader_comic_bg_white),
                ),
                selected = prefs.background,
                onSelect = { bg -> onUpdatePrefs { it.copy(background = bg) } },
            )

            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.reader_brightness_label),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    TextButton(
                        onClick = { onUpdatePrefs { it.copy(brightnessPercent = -1) } },
                        enabled = prefs.brightnessPercent >= 0,
                    ) {
                        Text(
                            if (prefs.brightnessPercent < 0) {
                                stringResource(R.string.reader_brightness_system)
                            } else {
                                stringResource(R.string.reader_brightness_reset)
                            },
                        )
                    }
                }
                Slider(
                    value = if (prefs.brightnessPercent < 0) 50f else prefs.brightnessPercent.toFloat(),
                    onValueChange = { v -> onUpdatePrefs { it.copy(brightnessPercent = v.roundToInt()) } },
                    valueRange = 5f..100f,
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            ReaderSwitchRow(
                title = stringResource(R.string.reader_tap_turn_page),
                subtitle = stringResource(R.string.reader_tap_turn_page_comic_note),
                checked = prefs.tapTurnPage,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(tapTurnPage = enabled) } },
            )
            ReaderSwitchRow(
                title = stringResource(R.string.reader_volume_key_turn),
                subtitle = stringResource(R.string.reader_volume_key_turn_note),
                checked = prefs.volumeKeyTurn,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(volumeKeyTurn = enabled) } },
            )
            ReaderSwitchRow(
                title = stringResource(R.string.reader_keep_screen_on),
                subtitle = stringResource(R.string.reader_keep_screen_on_note),
                checked = prefs.keepScreenOn,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(keepScreenOn = enabled) } },
            )
            ReaderSwitchRow(
                title = stringResource(R.string.reader_comic_page_overlay),
                subtitle = stringResource(R.string.reader_comic_page_overlay_note),
                checked = prefs.showPageOverlay,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(showPageOverlay = enabled) } },
            )
        }
    }
}

private val ComicReadMode.shortLabelRes: Int
    get() = when (this) {
        ComicReadMode.WEBTOON -> R.string.reader_comic_mode_webtoon
        ComicReadMode.LTR -> R.string.reader_comic_mode_ltr
        ComicReadMode.RTL -> R.string.reader_comic_mode_rtl
    }

@Composable
private fun ReaderTopBar(
    title: String,
    subtitle: String? = null,
    pageBadge: String? = null,
    onBack: () -> Unit,
    actions: @Composable RowScope.() -> Unit = {},
) {
    Column(
        Modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    listOf(
                        Color.Black.copy(alpha = 0.82f),
                        Color.Black.copy(alpha = 0.48f),
                        Color.Transparent,
                    ),
                ),
            )
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().height(58.dp).padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TooltipIconButton(
                icon = Icons.AutoMirrored.Outlined.ArrowBack,
                contentDescription = stringResource(R.string.common_back),
                onClick = onBack,
                tint = Color.White,
            )
            Column(
                modifier = Modifier.weight(1f).padding(end = 8.dp),
                verticalArrangement = Arrangement.spacedBy(1.dp),
            ) {
                Text(
                    text = title,
                    color = Color.White,
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        color = Color.White.copy(alpha = 0.72f),
                        style = MaterialTheme.typography.labelSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (pageBadge != null) {
                Text(
                    text = pageBadge,
                    color = Color.White.copy(alpha = 0.94f),
                    style = MaterialTheme.typography.labelMedium,
                    modifier = Modifier
                        .padding(end = 4.dp)
                        .background(Color.Black.copy(alpha = 0.48f), CircleShape)
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                )
            }
            actions()
        }
    }
}

@Composable
private fun ChapterDirectorySheet(
    detail: ComicDetail,
    currentChapter: ComicChapter,
    onDismiss: () -> Unit,
    onOpenChapter: (ComicChapter) -> Unit,
    onOpenDetail: () -> Unit,
) {
    var descending by remember { mutableStateOf(false) }
    var query by remember { mutableStateOf("") }
    val ordered = remember(detail.chapters, descending) {
        detail.chapters.mapIndexed { idx, chapter -> (idx + 1) to chapter }
            .let { if (descending) it.asReversed() else it }
    }
    val filtered = remember(ordered, query) {
        val q = query.trim()
        if (q.isEmpty()) ordered
        else ordered.filter { (num, chapter) ->
            chapter.title.contains(q, ignoreCase = true) || num.toString().contains(q)
        }
    }
    val currentIndex = remember(filtered, currentChapter.id) {
        filtered.indexOfFirst { it.second.id == currentChapter.id }.coerceAtLeast(0)
    }
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = currentIndex)

    MissuBottomSheet(onDismissRequest = onDismiss, skipPartiallyExpanded = true) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = detail.title,
                        style = MaterialTheme.typography.titleLarge,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = stringResource(R.string.comic_chapters, detail.chapters.size),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                TooltipIconButton(
                    icon = Icons.Outlined.SwapVert,
                    contentDescription = stringResource(
                        if (descending) R.string.comic_order_descending else R.string.comic_order_ascending,
                    ),
                    tonal = true,
                    active = descending,
                    activeClickable = true,
                    onClick = { descending = !descending },
                )
            }
            Surface(
                onClick = {
                    onDismiss()
                    onOpenDetail()
                },
                modifier = Modifier.fillMaxWidth(),
                shape = MaterialTheme.shapes.medium,
                color = MaterialTheme.colorScheme.surfaceContainerHigh,
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.comic_view_detail),
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, contentDescription = null)
                }
            }
            if (detail.chapters.size > 12) {
                OutlinedTextField(
                    value = query,
                    onValueChange = { query = it },
                    singleLine = true,
                    shape = MaterialTheme.shapes.large,
                    placeholder = { Text(stringResource(R.string.reader_search_chapters_hint)) },
                    leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                    trailingIcon = if (query.isNotEmpty()) {
                        {
                            IconButton(onClick = { query = "" }) {
                                Icon(Icons.Outlined.Close, contentDescription = stringResource(R.string.common_clear))
                            }
                        }
                    } else {
                        null
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxWidth().heightIn(max = 440.dp),
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            itemsIndexed(filtered, key = { _, (_, chapter) -> chapter.id }) { _, (number, chapter) ->
                val selected = chapter.id == currentChapter.id
                Surface(
                    onClick = {
                        onDismiss()
                        if (!selected) onOpenChapter(chapter)
                    },
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp),
                    shape = MaterialTheme.shapes.medium,
                    color = if (selected) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent,
                ) {
                    ListItem(
                        leadingContent = {
                            Text(
                                text = number.toString().padStart(2, '0'),
                                style = MaterialTheme.typography.labelMedium,
                                color = if (selected) {
                                    MaterialTheme.colorScheme.primary
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                            )
                        },
                        headlineContent = {
                            Text(
                                text = chapter.title,
                                color = if (selected) {
                                    MaterialTheme.colorScheme.onSecondaryContainer
                                } else {
                                    MaterialTheme.colorScheme.onSurface
                                },
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        },
                        trailingContent = if (selected) {
                            {
                                Icon(
                                    imageVector = Icons.Outlined.Check,
                                    contentDescription = stringResource(R.string.comic_current_chapter),
                                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                            }
                        } else {
                            null
                        },
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    )
                }
            }
        }
    }
}

@Composable
private fun ChapterEnd(
    current: ComicReaderUiState.Content,
    onOpenChapter: (ComicChapter) -> Unit,
) {
    val switching = current.switchTarget != null && current.switchError == null
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.background)
            .navigationBarsPadding()
            .padding(horizontal = 16.dp, vertical = 28.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = stringResource(R.string.comic_chapter_finished, current.chapter.title),
            style = MaterialTheme.typography.titleMedium,
            textAlign = TextAlign.Center,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            current.previousChapter?.let { chapter ->
                OutlinedButton(
                    onClick = { onOpenChapter(chapter) },
                    shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                    enabled = !switching,
                    modifier = Modifier.weight(1f),
                ) {
                    if (switching && current.switchTarget?.id == chapter.id) {
                        LoadingIndicator(Modifier.size(18.dp))
                    } else {
                        Text(stringResource(R.string.comic_previous_chapter))
                    }
                }
            }
            current.nextChapter?.let { chapter ->
                FilledTonalButton(
                    onClick = { onOpenChapter(chapter) },
                    shapes = ButtonDefaults.shapesFor(ButtonDefaults.MinHeight),
                    enabled = !switching,
                    modifier = Modifier.weight(1f),
                ) {
                    if (switching && current.switchTarget?.id == chapter.id) {
                        LoadingIndicator(Modifier.size(18.dp))
                    } else {
                        Text(
                            text = stringResource(R.string.comic_next_chapter_title, chapter.title),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
        if (current.detail.chapters.lastOrNull()?.id == current.chapter.id) {
            Text(
                text = stringResource(R.string.comic_last_chapter),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        current.switchError?.let { message ->
            Text(
                text = message.text(),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                textAlign = TextAlign.Center,
            )
            current.switchTarget?.let { chapter ->
                TextButton(onClick = { onOpenChapter(chapter) }) {
                    Text(stringResource(R.string.common_retry))
                }
            }
        }
    }
}
