package app.missu.ui.novels

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.missu.R
import app.missu.data.novel.NovelChapter
import app.missu.data.store.NovelPageMode
import app.missu.data.store.NovelReaderPrefs
import app.missu.ui.components.EmptyHint
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch

/**
 * 分页小说阅读画布：支持「覆盖翻页 / 左右平移 / 无动画瞬切」三种换页模式，
 * 以及横屏自动双栏书页排版、跨章无缝翻页和英文点词翻译兼容。
 */
@Composable
internal fun NovelPagedCanvas(
    current: NovelReaderUiState.Content,
    prefs: NovelReaderPrefs,
    palette: NovelReaderPalette,
    wordLookupEnabled: Boolean,
    controlsVisible: Boolean,
    hasActiveLookup: Boolean,
    onDismissLookup: () -> Unit,
    onControlsVisibleChange: (Boolean) -> Unit,
    onWordClick: (String, Rect) -> Unit,
    onParagraphChange: (Int) -> Unit,
    onPageStatsChange: (currentPage: Int, totalPages: Int) -> Unit,
    onRegisterTurn: ((Int) -> Unit) -> Unit,
    onRegisterSeekPage: ((Int) -> Unit) -> Unit,
    onOpenChapter: (NovelChapter, Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val density = LocalDensity.current
    val textMeasurer = rememberTextMeasurer(cacheSize = 64)
    val scope = rememberCoroutineScope()

    val bodyFont = if (prefs.serifFont) FontFamily.Serif else FontFamily.Default
    val bodyStyle = MaterialTheme.typography.bodyLarge.copy(
        fontSize = prefs.fontSizeSp.sp,
        lineHeight = (prefs.fontSizeSp * prefs.lineHeightMultiplier).sp,
        fontFamily = bodyFont,
        color = palette.text,
    )
    val titleStyle = MaterialTheme.typography.headlineSmall.copy(
        fontFamily = bodyFont,
        fontWeight = FontWeight.SemiBold,
        lineHeight = 32.sp,
        color = palette.text,
    )

    val formattedParagraphs = remember(current.chapter.id, prefs.firstLineIndent, wordLookupEnabled) {
        current.content.paragraphs.map { raw ->
            formatNovelParagraph(raw = raw, indent = prefs.firstLineIndent && !wordLookupEnabled)
        }
    }
    val chapterTitle = current.content.title.ifBlank { current.chapter.title }
    val chapterIndex = remember(current.detail.chapters, current.chapter.id) {
        current.detail.chapters.indexOfFirst { it.id == current.chapter.id }
    }
    val chapterBadge = if (chapterIndex >= 0 && current.detail.chapters.isNotEmpty()) {
        stringResource(R.string.reader_progress_chapter_ratio, chapterIndex + 1, current.detail.chapters.size)
    } else {
        null
    }

    // 记录当前阅读段落，用于在改字号、换间距或旋转横竖屏重排时自动保位。
    var anchorParagraph by remember(current.chapter.id) { mutableIntStateOf(current.initialParagraph) }
    var useEndAnchor by remember(current.chapter.id) { mutableStateOf(current.startAtEnd) }

    BoxWithConstraints(
        modifier = modifier
            .fillMaxSize()
            .background(palette.background)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        val horizontalPadDp = prefs.horizontalPaddingDp.dp
        val topPadDp = 22.dp
        val bottomPadDp = if (prefs.showStatusBarInfo) 38.dp else 22.dp
        // NOTE: 大折叠屏展开态接近正方形但宽度已超 680dp，同样按双栏书页排版提升可读性。
        val isLandscapeWide = (maxWidth > maxHeight && maxWidth >= 560.dp) || maxWidth >= 680.dp
        val twoColumn = isLandscapeWide && prefs.twoColumnInLandscape
        val spineGapDp = 36.dp

        val availableWidthDp = (maxWidth - horizontalPadDp * 2).coerceAtLeast(120.dp)
        val effectiveAvailable = if (twoColumn) availableWidthDp.coerceAtMost(1120.dp) else availableWidthDp
        val columnWidthDp = if (twoColumn) {
            ((effectiveAvailable - spineGapDp) / 2f).coerceAtLeast(120.dp)
        } else {
            effectiveAvailable.coerceAtMost(720.dp)
        }
        val columnHeightDp = (maxHeight - topPadDp - bottomPadDp).coerceAtLeast(160.dp)

        val columnWidthPx = with(density) { columnWidthDp.roundToPx() }
        val columnHeightPx = with(density) { columnHeightDp.roundToPx() }
        val paragraphSpacingPx = with(density) { prefs.paragraphSpacingDp.dp.roundToPx() }
        val headerExtraHeightPx = with(density) { (if (chapterBadge != null) 66.dp else 44.dp).roundToPx() }

        val spreads = remember(
            current.chapter.id,
            formattedParagraphs,
            columnWidthPx,
            columnHeightPx,
            prefs.fontSizeSp,
            prefs.lineHeightPercent,
            prefs.paragraphSpacingDp,
            prefs.serifFont,
            twoColumn,
        ) {
            paginateNovelChapter(
                chapterTitle = chapterTitle,
                paragraphs = formattedParagraphs,
                columnWidthPx = columnWidthPx,
                columnHeightPx = columnHeightPx,
                textMeasurer = textMeasurer,
                titleStyle = titleStyle,
                bodyStyle = bodyStyle,
                headerExtraHeightPx = headerExtraHeightPx,
                paragraphSpacingPx = paragraphSpacingPx,
                twoColumn = twoColumn,
            )
        }

        val targetSpreadIndex = remember(spreads, current.chapter.id) {
            findSpreadIndexForParagraph(spreads, anchorParagraph, useEndAnchor)
        }
        var currentPage by remember(current.chapter.id) { mutableIntStateOf(targetSpreadIndex) }

        // 当旋屏或修改字号导致 spreads 重排时，平滑锚定回当前段落所在页。
        LaunchedEffect(spreads) {
            val anchored = findSpreadIndexForParagraph(spreads, anchorParagraph, useEndAnchor)
            currentPage = anchored.coerceIn(0, (spreads.size - 1).coerceAtLeast(0))
            useEndAnchor = false
        }

        LaunchedEffect(currentPage, spreads) {
            val clamped = currentPage.coerceIn(0, (spreads.size - 1).coerceAtLeast(0))
            val spread = spreads.getOrNull(clamped)
            if (spread != null) {
                anchorParagraph = spread.firstParagraphIndex
                onParagraphChange(spread.firstParagraphIndex)
            }
            onPageStatsChange(clamped + 1, spreads.size.coerceAtLeast(1))
        }

        if (current.content.paragraphs.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .pointerInput(Unit) {
                        detectTapGestures { onControlsVisibleChange(!controlsVisible) }
                    },
                contentAlignment = Alignment.Center,
            ) {
                EmptyHint(
                    icon = Icons.Outlined.Book,
                    title = stringResource(R.string.novel_reader_empty),
                )
            }
            return@BoxWithConstraints
        }

        val pageWidthPx = with(density) { maxWidth.toPx() }.coerceAtLeast(1f)
        val latestCurrentPage by rememberUpdatedState(currentPage)
        val latestSpreads by rememberUpdatedState(spreads)
        val latestControlsVisible by rememberUpdatedState(controlsVisible)
        val latestHasLookup by rememberUpdatedState(hasActiveLookup)

        when (prefs.pageMode) {
            NovelPageMode.SLIDE -> {
                val pagerState = rememberPagerState(
                    initialPage = currentPage.coerceIn(0, (spreads.size - 1).coerceAtLeast(0)),
                    pageCount = { spreads.size },
                )
                LaunchedEffect(spreads) {
                    val target = currentPage.coerceIn(0, (spreads.size - 1).coerceAtLeast(0))
                    if (pagerState.currentPage != target) pagerState.scrollToPage(target)
                }
                LaunchedEffect(pagerState) {
                    snapshotFlow { pagerState.currentPage }
                        .distinctUntilChanged()
                        .collect { page -> currentPage = page }
                }
                LaunchedEffect(pagerState.isScrollInProgress) {
                    if (pagerState.isScrollInProgress) {
                        onDismissLookup()
                        if (latestControlsVisible) onControlsVisibleChange(false)
                    }
                }
                val stepPage: (Int) -> Unit = { delta ->
                    val next = pagerState.currentPage + delta
                    when {
                        next in 0 until spreads.size -> scope.launch { pagerState.animateScrollToPage(next) }
                        delta > 0 && current.nextChapter != null -> onOpenChapter(current.nextChapter, false)
                        delta < 0 && current.previousChapter != null -> onOpenChapter(current.previousChapter, true)
                    }
                }
                LaunchedEffect(pagerState, spreads.size, current.chapter.id) {
                    onRegisterTurn(stepPage)
                    onRegisterSeekPage { target ->
                        scope.launch {
                            pagerState.scrollToPage(target.coerceIn(0, (spreads.size - 1).coerceAtLeast(0)))
                        }
                    }
                }
                var boxLeftInWindow by remember { mutableFloatStateOf(0f) }
                val handleZoneTap: (Float) -> Unit = { localX ->
                    when {
                        latestHasLookup -> onDismissLookup()
                        latestControlsVisible -> onControlsVisibleChange(false)
                        prefs.tapTurnPage -> {
                            val ratio = localX / pageWidthPx
                            when {
                                ratio < 0.30f -> stepPage(-1)
                                ratio > 0.70f -> stepPage(1)
                                else -> onControlsVisibleChange(true)
                            }
                        }
                        else -> onControlsVisibleChange(true)
                    }
                }
                HorizontalPager(
                    state = pagerState,
                    beyondViewportPageCount = 1,
                    modifier = Modifier
                        .fillMaxSize()
                        .onGloballyPositioned { boxLeftInWindow = it.positionInWindow().x }
                        .pointerInput(current.chapter.id, prefs.tapTurnPage) {
                            detectTapGestures { offset -> handleZoneTap(offset.x) }
                        },
                ) { pageIdx ->
                    NovelSpreadContent(
                        spread = spreads[pageIdx],
                        chapterTitle = chapterTitle,
                        chapterBadge = chapterBadge,
                        titleStyle = titleStyle,
                        bodyStyle = bodyStyle,
                        palette = palette,
                        horizontalPadDp = horizontalPadDp,
                        topPadDp = topPadDp,
                        bottomPadDp = bottomPadDp,
                        spineGapDp = spineGapDp,
                        paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                        wordLookupEnabled = wordLookupEnabled,
                        onWordClick = onWordClick,
                        onBlankTapInWindowX = { windowX -> handleZoneTap(windowX - boxLeftInWindow) },
                    )
                }
            }

            NovelPageMode.COVER, NovelPageMode.NONE -> {
                val animatedCover = prefs.pageMode == NovelPageMode.COVER
                val dragOffset = remember(current.chapter.id) { Animatable(0f) }
                // direction: -1 表示向左翻下一页，+1 表示向右翻上一页，0 表示静止
                var dragDirection by remember(current.chapter.id) { mutableIntStateOf(0) }
                var animatingTurn by remember(current.chapter.id) { mutableStateOf(false) }

                fun commitTurn(delta: Int) {
                    val cur = latestCurrentPage
                    val list = latestSpreads
                    val next = cur + delta
                    if (next !in list.indices) {
                        if (delta > 0 && current.nextChapter != null) {
                            onOpenChapter(current.nextChapter, false)
                        } else if (delta < 0 && current.previousChapter != null) {
                            onOpenChapter(current.previousChapter, true)
                        }
                        return
                    }
                    if (!animatedCover) {
                        currentPage = next
                        return
                    }
                    if (animatingTurn) return
                    scope.launch {
                        animatingTurn = true
                        try {
                            if (delta > 0) {
                                dragDirection = -1
                                dragOffset.snapTo(0f)
                                dragOffset.animateTo(
                                    targetValue = -pageWidthPx,
                                    animationSpec = tween(230, easing = FastOutSlowInEasing),
                                )
                                currentPage = next
                            } else {
                                dragDirection = 1
                                dragOffset.snapTo(0f)
                                dragOffset.animateTo(
                                    targetValue = pageWidthPx,
                                    animationSpec = tween(230, easing = FastOutSlowInEasing),
                                )
                                currentPage = next
                            }
                            dragDirection = 0
                            dragOffset.snapTo(0f)
                        } finally {
                            animatingTurn = false
                        }
                    }
                }

                LaunchedEffect(current.chapter.id, spreads.size, animatedCover) {
                    onRegisterTurn { delta -> commitTurn(delta) }
                    onRegisterSeekPage { target ->
                        currentPage = target.coerceIn(0, (spreads.size - 1).coerceAtLeast(0))
                    }
                }

                var boxLeftInWindow by remember { mutableFloatStateOf(0f) }
                val handleZoneTap: (Float) -> Unit = { localX ->
                    when {
                        latestHasLookup -> onDismissLookup()
                        latestControlsVisible -> onControlsVisibleChange(false)
                        prefs.tapTurnPage -> {
                            val ratio = localX / pageWidthPx
                            when {
                                ratio < 0.30f -> commitTurn(-1)
                                ratio > 0.70f -> commitTurn(1)
                                else -> onControlsVisibleChange(true)
                            }
                        }
                        else -> onControlsVisibleChange(true)
                    }
                }

                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .onGloballyPositioned { boxLeftInWindow = it.positionInWindow().x }
                        .pointerInput(current.chapter.id, prefs.tapTurnPage, animatedCover) {
                            detectTapGestures { offset -> handleZoneTap(offset.x) }
                        }
                        .pointerInput(current.chapter.id, spreads.size, animatedCover) {
                            var accumulated = 0f
                            detectHorizontalDragGestures(
                                onDragStart = {
                                    if (animatingTurn) return@detectHorizontalDragGestures
                                    onDismissLookup()
                                    if (latestControlsVisible) onControlsVisibleChange(false)
                                    accumulated = 0f
                                    dragDirection = 0
                                },
                                onHorizontalDrag = { _, dragAmount ->
                                    if (animatingTurn) return@detectHorizontalDragGestures
                                    accumulated += dragAmount
                                    if (dragDirection == 0 && kotlin.math.abs(accumulated) > 8f) {
                                        dragDirection = if (accumulated < 0f) -1 else 1
                                    }
                                    if (animatedCover && dragDirection != 0) {
                                        val canMove = if (dragDirection < 0) {
                                            latestCurrentPage < latestSpreads.lastIndex || current.nextChapter != null
                                        } else {
                                            latestCurrentPage > 0 || current.previousChapter != null
                                        }
                                        val clamped = if (dragDirection < 0) {
                                            accumulated.coerceIn(-pageWidthPx, 0f)
                                        } else {
                                            accumulated.coerceIn(0f, pageWidthPx)
                                        }
                                        val applied = if (canMove) clamped else clamped * 0.22f
                                        scope.launch { dragOffset.snapTo(applied) }
                                    }
                                },
                                onDragEnd = {
                                    if (animatingTurn) return@detectHorizontalDragGestures
                                    val dir = dragDirection
                                    val threshold = pageWidthPx * 0.18f
                                    if (!animatedCover) {
                                        if (accumulated < -threshold) commitTurn(1)
                                        else if (accumulated > threshold) commitTurn(-1)
                                        dragDirection = 0
                                        return@detectHorizontalDragGestures
                                    }
                                    val cur = latestCurrentPage
                                    val list = latestSpreads
                                    scope.launch {
                                        animatingTurn = true
                                        try {
                                            if (dir < 0 && dragOffset.value < -threshold) {
                                                if (cur < list.lastIndex) {
                                                    dragOffset.animateTo(-pageWidthPx, tween(200, easing = FastOutSlowInEasing))
                                                    currentPage = cur + 1
                                                } else if (current.nextChapter != null) {
                                                    dragOffset.animateTo(-pageWidthPx, tween(180, easing = FastOutSlowInEasing))
                                                    onOpenChapter(current.nextChapter, false)
                                                } else {
                                                    dragOffset.animateTo(0f, tween(200, easing = FastOutSlowInEasing))
                                                }
                                            } else if (dir > 0 && dragOffset.value > threshold) {
                                                if (cur > 0) {
                                                    dragOffset.animateTo(pageWidthPx, tween(200, easing = FastOutSlowInEasing))
                                                    currentPage = cur - 1
                                                } else if (current.previousChapter != null) {
                                                    dragOffset.animateTo(pageWidthPx, tween(180, easing = FastOutSlowInEasing))
                                                    onOpenChapter(current.previousChapter, true)
                                                } else {
                                                    dragOffset.animateTo(0f, tween(200, easing = FastOutSlowInEasing))
                                                }
                                            } else {
                                                dragOffset.animateTo(0f, tween(200, easing = FastOutSlowInEasing))
                                            }
                                            dragDirection = 0
                                            dragOffset.snapTo(0f)
                                        } finally {
                                            animatingTurn = false
                                        }
                                    }
                                },
                                onDragCancel = {
                                    scope.launch {
                                        dragOffset.animateTo(0f, tween(180))
                                        dragDirection = 0
                                    }
                                },
                            )
                        },
                ) {
                    val safeCur = currentPage.coerceIn(0, spreads.lastIndex)
                    val curSpread = spreads[safeCur]

                    if (animatedCover && dragDirection < 0 && safeCur + 1 < spreads.size) {
                        // 向左掀开当前页：底层显示下一页，顶层当前页跟手左移 + 书页投影。
                        NovelSpreadContent(
                            spread = spreads[safeCur + 1],
                            chapterTitle = chapterTitle,
                            chapterBadge = chapterBadge,
                            titleStyle = titleStyle,
                            bodyStyle = bodyStyle,
                            palette = palette,
                            horizontalPadDp = horizontalPadDp,
                            topPadDp = topPadDp,
                            bottomPadDp = bottomPadDp,
                            spineGapDp = spineGapDp,
                            paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                            wordLookupEnabled = false,
                            onWordClick = onWordClick,
                            onBlankTapInWindowX = {},
                        )
                        CoverPageLayer(
                            translationX = dragOffset.value,
                            palette = palette,
                        ) {
                            NovelSpreadContent(
                                spread = curSpread,
                                chapterTitle = chapterTitle,
                                chapterBadge = chapterBadge,
                                titleStyle = titleStyle,
                                bodyStyle = bodyStyle,
                                palette = palette,
                                horizontalPadDp = horizontalPadDp,
                                topPadDp = topPadDp,
                                bottomPadDp = bottomPadDp,
                                spineGapDp = spineGapDp,
                                paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                                wordLookupEnabled = wordLookupEnabled,
                                onWordClick = onWordClick,
                                onBlankTapInWindowX = { windowX -> handleZoneTap(windowX - boxLeftInWindow) },
                            )
                        }
                    } else if (animatedCover && dragDirection > 0 && safeCur - 1 >= 0) {
                        // 向右翻回上一页：底层显示当前页，顶层上一页从左侧覆盖滑入 + 书页投影。
                        NovelSpreadContent(
                            spread = curSpread,
                            chapterTitle = chapterTitle,
                            chapterBadge = chapterBadge,
                            titleStyle = titleStyle,
                            bodyStyle = bodyStyle,
                            palette = palette,
                            horizontalPadDp = horizontalPadDp,
                            topPadDp = topPadDp,
                            bottomPadDp = bottomPadDp,
                            spineGapDp = spineGapDp,
                            paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                            wordLookupEnabled = false,
                            onWordClick = onWordClick,
                            onBlankTapInWindowX = {},
                        )
                        CoverPageLayer(
                            translationX = -pageWidthPx + dragOffset.value,
                            palette = palette,
                        ) {
                            NovelSpreadContent(
                                spread = spreads[safeCur - 1],
                                chapterTitle = chapterTitle,
                                chapterBadge = chapterBadge,
                                titleStyle = titleStyle,
                                bodyStyle = bodyStyle,
                                palette = palette,
                                horizontalPadDp = horizontalPadDp,
                                topPadDp = topPadDp,
                                bottomPadDp = bottomPadDp,
                                spineGapDp = spineGapDp,
                                paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                                wordLookupEnabled = wordLookupEnabled,
                                onWordClick = onWordClick,
                                onBlankTapInWindowX = { windowX -> handleZoneTap(windowX - boxLeftInWindow) },
                            )
                        }
                    } else {
                        // 静止或边界轻拉状态
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .graphicsLayer {
                                    translationX = if (animatedCover) dragOffset.value else 0f
                                },
                        ) {
                            NovelSpreadContent(
                                spread = curSpread,
                                chapterTitle = chapterTitle,
                                chapterBadge = chapterBadge,
                                titleStyle = titleStyle,
                                bodyStyle = bodyStyle,
                                palette = palette,
                                horizontalPadDp = horizontalPadDp,
                                topPadDp = topPadDp,
                                bottomPadDp = bottomPadDp,
                                spineGapDp = spineGapDp,
                                paragraphSpacingDp = prefs.paragraphSpacingDp.dp,
                                wordLookupEnabled = wordLookupEnabled,
                                onWordClick = onWordClick,
                                onBlankTapInWindowX = { windowX -> handleZoneTap(windowX - boxLeftInWindow) },
                            )
                        }
                    }
                }
            }

            NovelPageMode.SCROLL -> Unit
        }
    }
}

@Composable
private fun CoverPageLayer(
    translationX: Float,
    palette: NovelReaderPalette,
    content: @Composable () -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .graphicsLayer { this.translationX = translationX },
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(palette.background),
        ) {
            content()
        }
        // 纸页右缘柔和书页投影，模拟实体翻页的层叠厚度感。
        Box(
            modifier = Modifier
                .align(Alignment.CenterEnd)
                .fillMaxHeight()
                .width(18.dp)
                .graphicsLayer { this.translationX = 18.dp.toPx() }
                .background(
                    Brush.horizontalGradient(
                        listOf(
                            Color.Black.copy(alpha = if (palette.isLight) 0.16f else 0.42f),
                            Color.Transparent,
                        ),
                    ),
                ),
        )
    }
}

@Composable
private fun NovelSpreadContent(
    spread: NovelSpread,
    chapterTitle: String,
    chapterBadge: String?,
    titleStyle: TextStyle,
    bodyStyle: TextStyle,
    palette: NovelReaderPalette,
    horizontalPadDp: Dp,
    topPadDp: Dp,
    bottomPadDp: Dp,
    spineGapDp: Dp,
    paragraphSpacingDp: Dp,
    wordLookupEnabled: Boolean,
    onWordClick: (String, Rect) -> Unit,
    onBlankTapInWindowX: (Float) -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(palette.background)
            .padding(
                start = horizontalPadDp,
                end = horizontalPadDp,
                top = topPadDp,
                bottom = bottomPadDp,
            ),
        contentAlignment = Alignment.TopCenter,
    ) {
        if (spread.right != null) {
            // 横屏双栏精装书页排版，中间带极低调的书脊微线。
            Row(
                modifier = Modifier.fillMaxSize(),
                verticalAlignment = Alignment.Top,
            ) {
                NovelColumnView(
                    column = spread.left,
                    chapterTitle = chapterTitle,
                    chapterBadge = chapterBadge,
                    titleStyle = titleStyle,
                    bodyStyle = bodyStyle,
                    palette = palette,
                    paragraphSpacingDp = paragraphSpacingDp,
                    wordLookupEnabled = wordLookupEnabled,
                    onWordClick = onWordClick,
                    onBlankTapInWindowX = onBlankTapInWindowX,
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                )
                Box(
                    modifier = Modifier
                        .width(spineGapDp)
                        .fillMaxHeight(),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        modifier = Modifier
                            .width(0.8.dp)
                            .fillMaxHeight(0.88f)
                            .background(palette.barBorder.copy(alpha = 0.45f)),
                    )
                }
                NovelColumnView(
                    column = spread.right,
                    chapterTitle = chapterTitle,
                    chapterBadge = chapterBadge,
                    titleStyle = titleStyle,
                    bodyStyle = bodyStyle,
                    palette = palette,
                    paragraphSpacingDp = paragraphSpacingDp,
                    wordLookupEnabled = wordLookupEnabled,
                    onWordClick = onWordClick,
                    onBlankTapInWindowX = onBlankTapInWindowX,
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                )
            }
        } else {
            NovelColumnView(
                column = spread.left,
                chapterTitle = chapterTitle,
                chapterBadge = chapterBadge,
                titleStyle = titleStyle,
                bodyStyle = bodyStyle,
                palette = palette,
                paragraphSpacingDp = paragraphSpacingDp,
                wordLookupEnabled = wordLookupEnabled,
                onWordClick = onWordClick,
                onBlankTapInWindowX = onBlankTapInWindowX,
                modifier = Modifier.fillMaxWidth().fillMaxHeight(),
            )
        }
    }
}

@Composable
private fun NovelColumnView(
    column: NovelColumnPage,
    chapterTitle: String,
    chapterBadge: String?,
    titleStyle: TextStyle,
    bodyStyle: TextStyle,
    palette: NovelReaderPalette,
    paragraphSpacingDp: Dp,
    wordLookupEnabled: Boolean,
    onWordClick: (String, Rect) -> Unit,
    onBlankTapInWindowX: (Float) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier) {
        if (column.hasHeader) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(bottom = 18.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (chapterBadge != null) {
                    Text(
                        text = chapterBadge,
                        style = MaterialTheme.typography.labelMedium,
                        color = palette.secondaryText,
                    )
                }
                Text(text = chapterTitle, style = titleStyle)
                HorizontalDivider(
                    modifier = Modifier.padding(top = 4.dp).width(44.dp),
                    thickness = 2.dp,
                    color = palette.accent.copy(alpha = 0.55f),
                )
            }
        }
        column.blocks.forEach { block ->
            LookupParagraphText(
                text = block.text,
                style = bodyStyle,
                lookupEnabled = wordLookupEnabled,
                onWordClick = onWordClick,
                onBlankTapInWindow = { windowPos -> onBlankTapInWindowX(windowPos.x) },
                modifier = Modifier.fillMaxWidth(),
            )
            if (block.isParagraphEnd) {
                Spacer(Modifier.height(paragraphSpacingDp))
            }
        }
    }
}
