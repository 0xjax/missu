@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.novels

import android.view.KeyEvent
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.Brightness6
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.FormatListBulleted
import androidx.compose.material.icons.outlined.FormatSize
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SwapVert
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import app.missu.R
import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelContentUnit
import app.missu.data.novel.NovelDetail
import app.missu.data.store.NovelPageMode
import app.missu.data.store.NovelReaderPrefs
import app.missu.data.store.NovelReaderTheme
import app.missu.data.store.ReaderOrientation
import app.missu.ui.common.text
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.HardwareKeyHandler
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.MissuBottomSheet
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.ReaderWindowEffects
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import java.time.LocalTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

internal data class NovelReaderPalette(
    val background: Color,
    val text: Color,
    val secondaryText: Color,
    val barBackground: Color,
    val barBorder: Color,
    val accent: Color,
    val isLight: Boolean,
)

@Composable
private fun rememberNovelPalette(theme: NovelReaderTheme): NovelReaderPalette {
    val scheme = MaterialTheme.colorScheme
    return remember(theme, scheme) {
        when (theme) {
            NovelReaderTheme.FOLLOW_APP -> NovelReaderPalette(
                background = scheme.background,
                text = scheme.onBackground,
                secondaryText = scheme.onSurfaceVariant,
                barBackground = scheme.surfaceContainerLow,
                barBorder = scheme.outlineVariant.copy(alpha = 0.5f),
                accent = scheme.primary,
                isLight = scheme.background.luminance() > 0.5f,
            )
            NovelReaderTheme.PAPER -> NovelReaderPalette(
                background = Color(0xFFF7F3EA),
                text = Color(0xFF2B2620),
                secondaryText = Color(0xFF6E6457),
                barBackground = Color(0xFFEEE8DA),
                barBorder = Color(0xFFD6CCBA),
                accent = Color(0xFF8C5327),
                isLight = true,
            )
            NovelReaderTheme.SEPIA -> NovelReaderPalette(
                background = Color(0xFFEFE4CE),
                text = Color(0xFF3A2D1E),
                secondaryText = Color(0xFF736049),
                barBackground = Color(0xFFE5D7BC),
                barBorder = Color(0xFFCEBE9E),
                accent = Color(0xFF8A4E1E),
                isLight = true,
            )
            NovelReaderTheme.SAGE -> NovelReaderPalette(
                background = Color(0xFFE2EFE4),
                text = Color(0xFF1E3324),
                secondaryText = Color(0xFF4F6B57),
                barBackground = Color(0xFFD5E6D8),
                barBorder = Color(0xFFB7CEBC),
                accent = Color(0xFF256B3D),
                isLight = true,
            )
            NovelReaderTheme.CHARCOAL -> NovelReaderPalette(
                background = Color(0xFF17191E),
                text = Color(0xFFCDD2DC),
                secondaryText = Color(0xFF8991A0),
                barBackground = Color(0xFF21242B),
                barBorder = Color(0xFF313641),
                accent = scheme.primary,
                isLight = false,
            )
            NovelReaderTheme.AMOLED -> NovelReaderPalette(
                background = Color(0xFF000000),
                text = Color(0xFFA7ADB8),
                secondaryText = Color(0xFF6E7582),
                barBackground = Color(0xFF111215),
                barBorder = Color(0xFF23262D),
                accent = scheme.primary,
                isLight = false,
            )
        }
    }
}

private enum class NovelReaderSheet {
    NONE,
    DIRECTORY,
    TYPOGRAPHY,
    DISPLAY,
}

@Composable
fun NovelReaderScreen(
    title: String,
    state: NovelReaderUiState,
    prefs: NovelReaderPrefs,
    onUpdatePrefs: ((NovelReaderPrefs) -> NovelReaderPrefs) -> Unit,
    wordLookupEnabled: Boolean,
    wordLookup: WordLookupUiState?,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onRetry: () -> Unit,
    onBack: () -> Unit,
    onOpenChapter: (NovelChapter, Boolean) -> Unit,
    onChapterChange: (NovelDetail, NovelChapter, Int) -> Unit,
    onParagraphChange: (Int) -> Unit,
    onLookupWord: (String) -> Unit,
    onDownloadWordTranslationModels: () -> Unit,
    onRetryWordLookup: () -> Unit,
    onDismissWordLookup: () -> Unit,
    onOpenDetail: ((NovelDetail) -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    var controlsVisible by remember { mutableStateOf(false) }
    var activeSheet by remember { mutableStateOf(NovelReaderSheet.NONE) }
    var lookupAnchor by remember { mutableStateOf<Rect?>(null) }
    var containerHeightPx by remember { mutableIntStateOf(0) }
    var pageTurnAction by remember { mutableStateOf<((Int) -> Unit)?>(null) }
    var seekParagraphAction by remember { mutableStateOf<((Int) -> Unit)?>(null) }
    var seekPagedIndexAction by remember { mutableStateOf<((Int) -> Unit)?>(null) }
    var readingProgress by remember { mutableFloatStateOf(0f) }
    var pagedCurrent by remember { mutableIntStateOf(1) }
    var pagedTotal by remember { mutableIntStateOf(1) }
    var scrubbingProgress by remember { mutableStateOf<Float?>(null) }
    var scrubbingPage by remember { mutableStateOf<Int?>(null) }

    val content = state as? NovelReaderUiState.Content
    val palette = rememberNovelPalette(prefs.theme)
    val focusRequester = remember { FocusRequester() }
    val clockText = rememberClockText()
    val isPagedMode = prefs.pageMode != NovelPageMode.SCROLL

    val dismissLookup = {
        lookupAnchor = null
        onDismissWordLookup()
    }

    ReaderWindowEffects(
        keepScreenOn = prefs.keepScreenOn,
        brightnessPercent = prefs.brightnessPercent,
        orientation = prefs.orientation,
        lightCanvas = palette.isLight,
        immersiveSystemBars = !controlsVisible && activeSheet == NovelReaderSheet.NONE && content != null,
    )

    LaunchedEffect(content?.chapter?.id, activeSheet, wordLookup == null) {
        if (activeSheet == NovelReaderSheet.NONE) {
            runCatching { focusRequester.requestFocus() }
        }
    }

    HardwareKeyHandler(enabled = activeSheet == NovelReaderSheet.NONE) { event ->
        if (event.action != KeyEvent.ACTION_DOWN) return@HardwareKeyHandler false
        if (event.isCtrlPressed || event.isAltPressed || event.isMetaPressed) return@HardwareKeyHandler false
        when (event.keyCode) {
            KeyEvent.KEYCODE_ESCAPE -> when {
                wordLookup != null -> {
                    dismissLookup()
                    true
                }
                controlsVisible -> {
                    controlsVisible = false
                    true
                }
                else -> false
            }

            KeyEvent.KEYCODE_VOLUME_DOWN -> if (prefs.volumeKeyTurn) {
                pageTurnAction?.invoke(1)
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_VOLUME_UP -> if (prefs.volumeKeyTurn) {
                pageTurnAction?.invoke(-1)
                true
            } else {
                false
            }

            KeyEvent.KEYCODE_SPACE -> {
                pageTurnAction?.invoke(if (event.isShiftPressed) -1 else 1)
                true
            }

            KeyEvent.KEYCODE_PAGE_DOWN,
            KeyEvent.KEYCODE_DPAD_RIGHT,
            KeyEvent.KEYCODE_DPAD_DOWN -> {
                pageTurnAction?.invoke(1)
                true
            }

            KeyEvent.KEYCODE_PAGE_UP,
            KeyEvent.KEYCODE_DPAD_LEFT,
            KeyEvent.KEYCODE_DPAD_UP -> {
                pageTurnAction?.invoke(-1)
                true
            }

            KeyEvent.KEYCODE_LEFT_BRACKET -> {
                if (event.repeatCount == 0) {
                    content?.previousChapter?.let { onOpenChapter(it, false) }
                }
                true
            }

            KeyEvent.KEYCODE_RIGHT_BRACKET -> {
                if (event.repeatCount == 0) {
                    content?.nextChapter?.let { onOpenChapter(it, false) }
                }
                true
            }

            else -> false
        }
    }

    BackHandler(enabled = wordLookup != null || controlsVisible) {
        when {
            wordLookup != null -> dismissLookup()
            controlsVisible -> controlsVisible = false
        }
    }

    val handleReaderTap: (Float) -> Unit = remember(prefs.tapTurnPage, containerHeightPx, controlsVisible, wordLookup) {
        { yInContainer ->
            when {
                wordLookup != null -> dismissLookup()
                controlsVisible -> controlsVisible = false
                prefs.tapTurnPage && containerHeightPx > 0 -> {
                    val ratio = yInContainer / containerHeightPx.toFloat()
                    when {
                        ratio < 0.28f -> pageTurnAction?.invoke(-1)
                        ratio > 0.72f -> pageTurnAction?.invoke(1)
                        else -> controlsVisible = true
                    }
                }
                else -> controlsVisible = true
            }
        }
    }

    Box(
        modifier
            .fillMaxSize()
            .background(palette.background)
            .onSizeChanged { containerHeightPx = it.height }
            .focusRequester(focusRequester)
            .focusable(),
    ) {
        PageStateTransition(state = state, modifier = Modifier.fillMaxSize()) { current ->
            when (current) {
                NovelReaderUiState.Loading -> LoadingHint()
                is NovelReaderUiState.Error -> ErrorHint(current.message.text(), onRetry)
                is NovelReaderUiState.Content -> key(current.chapter.id, prefs.pageMode == NovelPageMode.SCROLL) {
                    LaunchedEffect(current.chapter.id) {
                        dismissLookup()
                        controlsVisible = false
                        scrubbingProgress = null
                        scrubbingPage = null
                        if (current.chapter.id.isNotEmpty()) {
                            onChapterChange(current.detail, current.chapter, current.initialParagraph)
                        }
                    }

                    if (isPagedMode) {
                        NovelPagedCanvas(
                            current = current,
                            prefs = prefs,
                            palette = palette,
                            wordLookupEnabled = wordLookupEnabled,
                            controlsVisible = controlsVisible,
                            hasActiveLookup = wordLookup != null,
                            onDismissLookup = dismissLookup,
                            onControlsVisibleChange = { controlsVisible = it },
                            onWordClick = { word, bounds ->
                                lookupAnchor = bounds
                                onLookupWord(word)
                            },
                            onParagraphChange = onParagraphChange,
                            onPageStatsChange = { curPage, total ->
                                pagedCurrent = curPage
                                pagedTotal = total
                                readingProgress = if (total <= 1) 1f else curPage.toFloat() / total.toFloat()
                            },
                            onRegisterTurn = { pageTurnAction = it },
                            onRegisterSeekPage = { seekPagedIndexAction = it },
                            onOpenChapter = onOpenChapter,
                            modifier = Modifier.fillMaxSize(),
                        )
                    } else {
                        val lastParagraph = current.content.paragraphs.lastIndex.coerceAtLeast(0)
                        val listState = rememberLazyListState(
                            initialFirstVisibleItemIndex = if (current.initialParagraph <= 0) {
                                0
                            } else {
                                (current.initialParagraph + 1).coerceIn(1, current.content.paragraphs.size.coerceAtLeast(1))
                            },
                        )
                        val scope = rememberCoroutineScope()
                        val chapterIndex = remember(current.detail.chapters, current.chapter.id) {
                            current.detail.chapters.indexOfFirst { it.id == current.chapter.id }
                        }

                        LaunchedEffect(listState, containerHeightPx) {
                            pageTurnAction = { direction ->
                                val step = (containerHeightPx * 0.84f).coerceAtLeast(240f)
                                scope.launch {
                                    listState.animateScrollBy(step * direction)
                                }
                            }
                            seekParagraphAction = { paragraph ->
                                scope.launch {
                                    listState.scrollToItem(
                                        if (paragraph <= 0) 0 else (paragraph + 1).coerceIn(1, lastParagraph + 1),
                                    )
                                }
                            }
                        }
                        LaunchedEffect(listState.isScrollInProgress) {
                            if (listState.isScrollInProgress) {
                                dismissLookup()
                                if (controlsVisible) controlsVisible = false
                            }
                        }
                        LaunchedEffect(listState) {
                            snapshotFlow { listState.firstVisibleItemIndex }
                                .distinctUntilChanged()
                                .collect { index ->
                                    val para = (index - 1).coerceIn(0, lastParagraph)
                                    onParagraphChange(para)
                                }
                        }
                        val computedProgress by remember(current.chapter.id) {
                            derivedStateOf {
                                val total = listState.layoutInfo.totalItemsCount
                                val lastVisible = listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
                                if (total <= 1) 1f else (lastVisible.toFloat() / (total - 1).toFloat()).coerceIn(0f, 1f)
                            }
                        }
                        LaunchedEffect(computedProgress) {
                            readingProgress = computedProgress
                        }

                        val bodyFont = if (prefs.serifFont) FontFamily.Serif else FontFamily.Default
                        val bodyStyle = MaterialTheme.typography.bodyLarge.copy(
                            fontSize = prefs.fontSizeSp.sp,
                            lineHeight = (prefs.fontSizeSp * prefs.lineHeightMultiplier).sp,
                            fontFamily = bodyFont,
                            color = palette.text,
                        )
                        val currentHandleTap by rememberUpdatedState(handleReaderTap)
                        var listTopInWindow by remember { mutableFloatStateOf(0f) }

                        BoxWithConstraints(
                            modifier = Modifier.fillMaxSize(),
                        ) {
                            val horizontalPad = adaptiveHorizontalPadding(
                                availableWidth = maxWidth,
                                maxContentWidth = 760.dp,
                                minPadding = prefs.horizontalPaddingDp.dp,
                            )
                            LazyColumn(
                                state = listState,
                                modifier = Modifier
                                    .fillMaxSize()
                                    .onGloballyPositioned { listTopInWindow = it.positionInWindow().y }
                                    .pointerInput(current.chapter.id) {
                                        detectTapGestures { offset ->
                                            currentHandleTap(offset.y)
                                        }
                                    },
                                contentPadding = PaddingValues(
                                    start = horizontalPad,
                                    end = horizontalPad,
                                    top = 36.dp,
                                    bottom = 64.dp,
                                ),
                            ) {
                                item(key = "title") {
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .statusBarsPadding()
                                            .padding(top = 12.dp, bottom = 26.dp),
                                        verticalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        if (chapterIndex >= 0 && current.detail.chapters.isNotEmpty()) {
                                            Text(
                                                text = stringResource(
                                                    R.string.reader_progress_chapter_ratio,
                                                    chapterIndex + 1,
                                                    current.detail.chapters.size,
                                                ),
                                                style = MaterialTheme.typography.labelMedium,
                                                color = palette.secondaryText,
                                            )
                                        }
                                        Text(
                                            text = current.content.title.ifBlank { current.chapter.title },
                                            style = MaterialTheme.typography.headlineSmall.copy(
                                                fontFamily = bodyFont,
                                                fontWeight = FontWeight.SemiBold,
                                                lineHeight = 32.sp,
                                            ),
                                            color = palette.text,
                                        )
                                        HorizontalDivider(
                                            modifier = Modifier.padding(top = 6.dp).width(44.dp),
                                            thickness = 2.dp,
                                            color = palette.accent.copy(alpha = 0.55f),
                                        )
                                    }
                                }
                                if (current.content.paragraphs.isEmpty()) {
                                    item(key = "empty") {
                                        EmptyHint(
                                            icon = Icons.Outlined.Book,
                                            title = stringResource(R.string.novel_reader_empty),
                                            modifier = Modifier.fillMaxWidth().height(280.dp),
                                        )
                                    }
                                }
                                itemsIndexed(
                                    items = current.content.paragraphs,
                                    key = { index, _ -> "${current.chapter.id}:$index" },
                                ) { _, rawParagraph ->
                                    val displayText = remember(rawParagraph, prefs.firstLineIndent, wordLookupEnabled) {
                                        formatNovelParagraph(
                                            raw = rawParagraph,
                                            indent = prefs.firstLineIndent && !wordLookupEnabled,
                                        )
                                    }
                                    LookupParagraphText(
                                        text = displayText,
                                        style = bodyStyle,
                                        lookupEnabled = wordLookupEnabled,
                                        onWordClick = { word, bounds ->
                                            lookupAnchor = bounds
                                            onLookupWord(word)
                                        },
                                        onBlankTapInWindow = { windowPos ->
                                            currentHandleTap((windowPos.y - listTopInWindow).coerceAtLeast(0f))
                                        },
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(bottom = prefs.paragraphSpacingDp.dp),
                                    )
                                }
                                if (current.chapter.id.isNotEmpty()) {
                                    item(key = "chapter-end") {
                                        NovelChapterEnd(
                                            current = current,
                                            palette = palette,
                                            onOpenChapter = { chapter -> onOpenChapter(chapter, false) },
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // 沉浸阅读底部极简状态条：仅在控制栏收起时静默呈现，绝不抢正文视线。
        if (content != null && prefs.showStatusBarInfo && !controlsVisible) {
            Row(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .background(palette.background.copy(alpha = 0.92f))
                    .navigationBarsPadding()
                    .padding(horizontal = prefs.horizontalPaddingDp.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = content.chapter.title.ifBlank { title },
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                    color = palette.secondaryText.copy(alpha = 0.72f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = if (isPagedMode) {
                        "$pagedCurrent / $pagedTotal  ·  $clockText"
                    } else {
                        "${(readingProgress * 100f).roundToInt()}%  ·  $clockText"
                    },
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                    color = palette.secondaryText.copy(alpha = 0.72f),
                    maxLines = 1,
                )
            }
        }

        // 拖动进度条时的居中实时页码/百分比气泡
        val scrubLabel = when {
            isPagedMode && scrubbingPage != null -> "${scrubbingPage!! + 1} / $pagedTotal"
            !isPagedMode && scrubbingProgress != null -> "${(scrubbingProgress!! * 100f).roundToInt()}%"
            else -> null
        }
        scrubLabel?.let { label ->
            Surface(
                modifier = Modifier.align(Alignment.Center),
                shape = CircleShape,
                color = palette.barBackground.copy(alpha = 0.96f),
                border = BorderStroke(0.8.dp, palette.barBorder),
                shadowElevation = 4.dp,
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                    color = palette.text,
                    modifier = Modifier.padding(horizontal = 22.dp, vertical = 10.dp),
                )
            }
        }

        // 沉浸顶部浮层
        AnimatedVisibility(
            visible = controlsVisible || content == null,
            modifier = Modifier.align(Alignment.TopCenter),
            enter = slideInVertically(tween(200)) { -it } + fadeIn(tween(180)),
            exit = slideOutVertically(tween(180)) { -it } + fadeOut(tween(150)),
        ) {
            Surface(
                color = palette.barBackground.copy(alpha = 0.96f),
                border = BorderStroke(0.5.dp, palette.barBorder),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .statusBarsPadding()
                        .height(58.dp)
                        .padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TooltipIconButton(
                        icon = Icons.AutoMirrored.Outlined.ArrowBack,
                        contentDescription = stringResource(R.string.common_back),
                        onClick = { if (wordLookup != null) dismissLookup() else onBack() },
                        tint = palette.text,
                    )
                    Column(
                        modifier = Modifier.weight(1f).padding(horizontal = 4.dp),
                        verticalArrangement = Arrangement.spacedBy(1.dp),
                    ) {
                        Text(
                            text = content?.chapter?.title?.ifBlank { title } ?: title,
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                            color = palette.text,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (content != null) {
                            Text(
                                text = content.detail.title,
                                style = MaterialTheme.typography.labelSmall,
                                color = palette.secondaryText,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    if (content != null) {
                        TooltipIconButton(
                            icon = if (isFavorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                            contentDescription = stringResource(
                                if (isFavorite) R.string.comic_favorite_remove else R.string.comic_favorite_add,
                            ),
                            onClick = onToggleFavorite,
                            tint = if (isFavorite) palette.accent else palette.text,
                        )
                        if (onOpenDetail != null) {
                            TooltipIconButton(
                                icon = Icons.Outlined.Info,
                                contentDescription = stringResource(R.string.comic_view_detail),
                                onClick = {
                                    controlsVisible = false
                                    onOpenDetail(content.detail)
                                },
                                tint = palette.text,
                            )
                        }
                    }
                }
            }
        }

        // 沉浸底部控制台
        AnimatedVisibility(
            visible = controlsVisible && content != null,
            modifier = Modifier.align(Alignment.BottomCenter),
            enter = slideInVertically(tween(220)) { it } + fadeIn(tween(180)),
            exit = slideOutVertically(tween(180)) { it } + fadeOut(tween(150)),
        ) {
            if (content != null) {
                val totalParagraphs = content.content.paragraphs.size.coerceAtLeast(1)
                val sliderValue = scrubbingProgress ?: readingProgress
                val switching = content.switchTarget != null && content.switchError == null
                Surface(
                    color = palette.barBackground.copy(alpha = 0.97f),
                    shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
                    border = BorderStroke(0.5.dp, palette.barBorder),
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
                                onClick = { content.previousChapter?.let { onOpenChapter(it, false) } },
                                enabled = content.previousChapter != null && !switching,
                            ) {
                                Icon(
                                    Icons.AutoMirrored.Outlined.KeyboardArrowLeft,
                                    contentDescription = stringResource(R.string.comic_previous_chapter),
                                    tint = if (content.previousChapter != null) {
                                        palette.text
                                    } else {
                                        palette.secondaryText.copy(alpha = 0.35f)
                                    },
                                )
                            }
                            if (isPagedMode && pagedTotal > 1) {
                                val pageSliderValue = (scrubbingPage ?: (pagedCurrent - 1))
                                    .coerceIn(0, pagedTotal - 1)
                                Slider(
                                    value = pageSliderValue.toFloat(),
                                    onValueChange = { value -> scrubbingPage = value.roundToInt() },
                                    onValueChangeFinished = {
                                        val target = scrubbingPage ?: return@Slider
                                        scrubbingPage = null
                                        seekPagedIndexAction?.invoke(target.coerceIn(0, pagedTotal - 1))
                                    },
                                    valueRange = 0f..(pagedTotal - 1).toFloat(),
                                    modifier = Modifier.weight(1f),
                                )
                            } else {
                                Slider(
                                    value = sliderValue.coerceIn(0f, 1f),
                                    onValueChange = { value -> scrubbingProgress = value },
                                    onValueChangeFinished = {
                                        val target = scrubbingProgress ?: return@Slider
                                        scrubbingProgress = null
                                        val para = ((totalParagraphs - 1) * target).roundToInt()
                                            .coerceIn(0, (totalParagraphs - 1).coerceAtLeast(0))
                                        seekParagraphAction?.invoke(para)
                                    },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            IconButton(
                                onClick = { content.nextChapter?.let { onOpenChapter(it, false) } },
                                enabled = content.nextChapter != null && !switching,
                            ) {
                                Icon(
                                    Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                    contentDescription = stringResource(R.string.comic_next_chapter),
                                    tint = if (content.nextChapter != null) {
                                        palette.text
                                    } else {
                                        palette.secondaryText.copy(alpha = 0.35f)
                                    },
                                )
                            }
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceEvenly,
                        ) {
                            ReaderActionItem(
                                icon = Icons.Outlined.FormatListBulleted,
                                label = stringResource(R.string.comic_chapter_directory),
                                tint = palette.text,
                                onClick = {
                                    dismissLookup()
                                    controlsVisible = false
                                    activeSheet = NovelReaderSheet.DIRECTORY
                                },
                            )
                            ReaderActionItem(
                                icon = if (palette.isLight) Icons.Outlined.DarkMode else Icons.Outlined.LightMode,
                                label = stringResource(
                                    if (palette.isLight) R.string.reader_quick_night else R.string.reader_quick_day,
                                ),
                                tint = palette.text,
                                onClick = {
                                    onUpdatePrefs {
                                        it.copy(
                                            theme = if (palette.isLight) {
                                                NovelReaderTheme.CHARCOAL
                                            } else {
                                                NovelReaderTheme.PAPER
                                            },
                                        )
                                    }
                                },
                            )
                            ReaderActionItem(
                                icon = Icons.Outlined.FormatSize,
                                label = stringResource(R.string.reader_typography_action),
                                tint = palette.text,
                                onClick = {
                                    controlsVisible = false
                                    activeSheet = NovelReaderSheet.TYPOGRAPHY
                                },
                            )
                            ReaderActionItem(
                                icon = Icons.Outlined.Brightness6,
                                label = stringResource(R.string.reader_display_action),
                                tint = palette.text,
                                onClick = {
                                    controlsVisible = false
                                    activeSheet = NovelReaderSheet.DISPLAY
                                },
                            )
                        }
                    }
                }
            }
        }

        val anchor = lookupAnchor
        if (anchor != null && wordLookup != null) {
            WordLookupPopup(
                anchor = anchor,
                state = wordLookup,
                onDownload = onDownloadWordTranslationModels,
                onRetry = onRetryWordLookup,
                onDismiss = dismissLookup,
            )
        }
    }

    when (activeSheet) {
        NovelReaderSheet.DIRECTORY -> if (content != null) {
            NovelChapterDirectory(
                detail = content.detail,
                currentChapter = content.chapter,
                onDismiss = { activeSheet = NovelReaderSheet.NONE },
                onOpenChapter = { chapter -> onOpenChapter(chapter, false) },
                onOpenDetail = onOpenDetail?.let { handler -> { handler(content.detail) } },
            )
        }
        NovelReaderSheet.TYPOGRAPHY -> NovelTypographySheet(
            prefs = prefs,
            onUpdatePrefs = onUpdatePrefs,
            onDismiss = { activeSheet = NovelReaderSheet.NONE },
        )
        NovelReaderSheet.DISPLAY -> NovelDisplaySheet(
            prefs = prefs,
            onUpdatePrefs = onUpdatePrefs,
            onDismiss = { activeSheet = NovelReaderSheet.NONE },
        )
        NovelReaderSheet.NONE -> Unit
    }
}

@Composable
private fun ReaderActionItem(
    icon: ImageVector,
    label: String,
    tint: Color,
    onClick: () -> Unit,
) {
    Column(
        modifier = Modifier
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(icon, contentDescription = label, tint = tint, modifier = Modifier.size(22.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = tint.copy(alpha = 0.86f),
            maxLines = 1,
        )
    }
}

@Composable
private fun NovelTypographySheet(
    prefs: NovelReaderPrefs,
    onUpdatePrefs: ((NovelReaderPrefs) -> NovelReaderPrefs) -> Unit,
    onDismiss: () -> Unit,
) {
    MissuBottomSheet(onDismissRequest = onDismiss, skipPartiallyExpanded = true) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            Text(
                text = stringResource(R.string.reader_typography_title),
                style = MaterialTheme.typography.titleLarge,
            )

            // 6 套阅读画布主题
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = stringResource(R.string.reader_theme_label),
                    style = MaterialTheme.typography.labelLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    NovelReaderTheme.entries.forEach { theme ->
                        val selected = prefs.theme == theme
                        val swatchBg = when (theme) {
                            NovelReaderTheme.FOLLOW_APP -> MaterialTheme.colorScheme.surfaceContainerHigh
                            NovelReaderTheme.PAPER -> Color(0xFFF7F3EA)
                            NovelReaderTheme.SEPIA -> Color(0xFFEFE4CE)
                            NovelReaderTheme.SAGE -> Color(0xFFE2EFE4)
                            NovelReaderTheme.CHARCOAL -> Color(0xFF17191E)
                            NovelReaderTheme.AMOLED -> Color(0xFF000000)
                        }
                        val swatchFg = when (theme) {
                            NovelReaderTheme.FOLLOW_APP -> MaterialTheme.colorScheme.onSurface
                            NovelReaderTheme.PAPER -> Color(0xFF2B2620)
                            NovelReaderTheme.SEPIA -> Color(0xFF3A2D1E)
                            NovelReaderTheme.SAGE -> Color(0xFF1E3324)
                            NovelReaderTheme.CHARCOAL -> Color(0xFFCDD2DC)
                            NovelReaderTheme.AMOLED -> Color(0xFFA7ADB8)
                        }
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier
                                .clip(RoundedCornerShape(14.dp))
                                .clickable { onUpdatePrefs { it.copy(theme = theme) } }
                                .padding(4.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(width = 58.dp, height = 40.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(swatchBg)
                                    .border(
                                        width = if (selected) 2.dp else 1.dp,
                                        color = if (selected) {
                                            MaterialTheme.colorScheme.primary
                                        } else {
                                            MaterialTheme.colorScheme.outlineVariant
                                        },
                                        shape = RoundedCornerShape(12.dp),
                                    ),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (selected) {
                                    Icon(
                                        Icons.Outlined.Check,
                                        contentDescription = null,
                                        tint = swatchFg,
                                        modifier = Modifier.size(18.dp),
                                    )
                                } else {
                                    Text(
                                        text = "Aa",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = swatchFg,
                                    )
                                }
                            }
                            Text(
                                text = stringResource(theme.labelRes),
                                style = MaterialTheme.typography.labelSmall,
                                color = if (selected) {
                                    MaterialTheme.colorScheme.primary
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                            )
                        }
                    }
                }
            }

            // 换页方式（覆盖 / 平移 / 滚屏 / 无动画）
            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_page_mode_label),
                options = listOf(
                    NovelPageMode.COVER to stringResource(R.string.reader_page_mode_cover),
                    NovelPageMode.SLIDE to stringResource(R.string.reader_page_mode_slide),
                    NovelPageMode.SCROLL to stringResource(R.string.reader_page_mode_scroll),
                    NovelPageMode.NONE to stringResource(R.string.reader_page_mode_none),
                ),
                selected = prefs.pageMode,
                onSelect = { mode -> onUpdatePrefs { it.copy(pageMode = mode) } },
            )

            // 字号调节
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.reader_font_size_label),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = "${prefs.fontSizeSp} sp",
                        style = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.SemiBold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    FilledTonalButton(
                        onClick = { onUpdatePrefs { it.copy(fontSizeSp = it.fontSizeSp - 1) } },
                        enabled = prefs.fontSizeSp > 14,
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                    ) {
                        Text("A-")
                    }
                    Slider(
                        value = prefs.fontSizeSp.toFloat(),
                        onValueChange = { v -> onUpdatePrefs { it.copy(fontSizeSp = v.roundToInt()) } },
                        valueRange = 14f..28f,
                        steps = 13,
                        modifier = Modifier.weight(1f),
                    )
                    FilledTonalButton(
                        onClick = { onUpdatePrefs { it.copy(fontSizeSp = it.fontSizeSp + 1) } },
                        enabled = prefs.fontSizeSp < 28,
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                    ) {
                        Text("A+")
                    }
                }
            }

            // 行距三档
            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_line_height_label),
                options = listOf(
                    150 to stringResource(R.string.reader_density_compact),
                    175 to stringResource(R.string.reader_density_comfort),
                    205 to stringResource(R.string.reader_density_relaxed),
                ),
                selected = when {
                    prefs.lineHeightPercent <= 160 -> 150
                    prefs.lineHeightPercent <= 190 -> 175
                    else -> 205
                },
                onSelect = { value -> onUpdatePrefs { it.copy(lineHeightPercent = value) } },
            )

            // 页边距三档
            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_margin_label),
                options = listOf(
                    16 to stringResource(R.string.reader_margin_narrow),
                    22 to stringResource(R.string.reader_margin_normal),
                    30 to stringResource(R.string.reader_margin_wide),
                ),
                selected = when {
                    prefs.horizontalPaddingDp <= 18 -> 16
                    prefs.horizontalPaddingDp <= 25 -> 22
                    else -> 30
                },
                onSelect = { value -> onUpdatePrefs { it.copy(horizontalPaddingDp = value) } },
            )

            // 字体风格
            ReaderPillSelectorRow(
                title = stringResource(R.string.reader_font_family_label),
                options = listOf(
                    false to stringResource(R.string.reader_font_sans),
                    true to stringResource(R.string.reader_font_serif),
                ),
                selected = prefs.serifFont,
                onSelect = { serif -> onUpdatePrefs { it.copy(serifFont = serif) } },
            )

            ReaderSwitchRow(
                title = stringResource(R.string.reader_first_line_indent),
                subtitle = stringResource(R.string.reader_first_line_indent_note),
                checked = prefs.firstLineIndent,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(firstLineIndent = enabled) } },
            )

            // 屏幕方向与横屏双栏排版归属于版面设置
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

            if (prefs.pageMode != NovelPageMode.SCROLL) {
                ReaderSwitchRow(
                    title = stringResource(R.string.reader_two_col_landscape),
                    subtitle = stringResource(R.string.reader_two_col_landscape_note),
                    checked = prefs.twoColumnInLandscape,
                    onCheckedChange = { enabled -> onUpdatePrefs { it.copy(twoColumnInLandscape = enabled) } },
                )
            }
        }
    }
}

@Composable
private fun NovelDisplaySheet(
    prefs: NovelReaderPrefs,
    onUpdatePrefs: ((NovelReaderPrefs) -> NovelReaderPrefs) -> Unit,
    onDismiss: () -> Unit,
) {
    MissuBottomSheet(onDismissRequest = onDismiss, skipPartiallyExpanded = true) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Text(
                text = stringResource(R.string.reader_display_title),
                style = MaterialTheme.typography.titleLarge,
            )

            // 应用内亮度覆盖
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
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
                subtitle = stringResource(R.string.reader_tap_turn_page_novel_note),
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
                title = stringResource(R.string.reader_status_bar_info),
                subtitle = stringResource(R.string.reader_status_bar_info_note),
                checked = prefs.showStatusBarInfo,
                onCheckedChange = { enabled -> onUpdatePrefs { it.copy(showStatusBarInfo = enabled) } },
            )
        }
    }
}

@Composable
internal fun <T> ReaderPillSelectorRow(
    title: String,
    options: List<Pair<T, String>>,
    selected: T,
    onSelect: (T) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            text = title,
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            options.forEach { (value, label) ->
                val active = value == selected
                Surface(
                    onClick = { onSelect(value) },
                    shape = MaterialTheme.shapes.large,
                    color = if (active) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerHigh
                    },
                    modifier = Modifier.weight(1f).height(42.dp),
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.labelLarge.copy(
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                            ),
                            color = if (active) {
                                MaterialTheme.colorScheme.onSecondaryContainer
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(horizontal = 8.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
internal fun ReaderSwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.large)
            .clickable { onCheckedChange(!checked) }
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(text = title, style = MaterialTheme.typography.bodyLarge)
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
internal fun rememberClockText(): String {
    var time by remember { mutableStateOf(formatCurrentTime()) }
    LaunchedEffect(Unit) {
        while (true) {
            time = formatCurrentTime()
            delay(30_000L)
        }
    }
    return time
}

private val CLOCK_FORMATTER: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm")

private fun formatCurrentTime(): String = LocalTime.now().format(CLOCK_FORMATTER)

private val CjkCharPattern = Regex("[\\u4E00-\\u9FFF]")

internal fun formatNovelParagraph(raw: String, indent: Boolean): String {
    val trimmed = raw.trim()
    if (!indent || trimmed.isEmpty()) return trimmed
    if (trimmed.startsWith("\u3000") || !CjkCharPattern.containsMatchIn(trimmed)) return trimmed
    return "\u3000\u3000$trimmed"
}

private val NovelReaderTheme.labelRes: Int
    get() = when (this) {
        NovelReaderTheme.FOLLOW_APP -> R.string.reader_theme_follow
        NovelReaderTheme.PAPER -> R.string.reader_theme_paper
        NovelReaderTheme.SEPIA -> R.string.reader_theme_sepia
        NovelReaderTheme.SAGE -> R.string.reader_theme_sage
        NovelReaderTheme.CHARCOAL -> R.string.reader_theme_charcoal
        NovelReaderTheme.AMOLED -> R.string.reader_theme_amoled
    }

private val EnglishWordPattern = Regex("[A-Za-z]+(?:['’-][A-Za-z]+)*")

@Composable
internal fun LookupParagraphText(
    text: String,
    style: androidx.compose.ui.text.TextStyle,
    lookupEnabled: Boolean,
    onWordClick: (String, Rect) -> Unit,
    onBlankTapInWindow: (Offset) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (!lookupEnabled) {
        Text(text = text, style = style, modifier = modifier)
        return
    }
    var textLayout by remember(text) { mutableStateOf<TextLayoutResult?>(null) }
    var textPosition by remember { mutableStateOf(Offset.Zero) }
    val words = remember(text) { EnglishWordPattern.findAll(text).toList() }
    val currentOnWordClick by rememberUpdatedState(onWordClick)
    val currentOnBlankTap by rememberUpdatedState(onBlankTapInWindow)
    Text(
        text = text,
        style = style,
        onTextLayout = { textLayout = it },
        modifier = modifier
            .onGloballyPositioned { textPosition = it.positionInWindow() }
            .pointerInput(text) {
                detectTapGestures { tap ->
                    val layout = textLayout ?: return@detectTapGestures
                    val offset = layout.getOffsetForPosition(tap)
                    val word = words.firstOrNull { offset in it.range }
                    if (word == null) {
                        currentOnBlankTap(textPosition + tap)
                    } else {
                        val bounds = layout.getBoundingBox(word.range.first).translate(textPosition)
                        currentOnWordClick(word.value, bounds)
                    }
                }
            },
    )
}

@Composable
private fun WordLookupPopup(
    anchor: Rect,
    state: WordLookupUiState,
    onDownload: () -> Unit,
    onRetry: () -> Unit,
    onDismiss: () -> Unit,
) {
    val density = LocalDensity.current
    val margin = with(density) { 12.dp.roundToPx() }
    val gap = with(density) { 8.dp.roundToPx() }
    val positionProvider = remember(anchor, margin, gap) {
        WordPopupPositionProvider(anchor, margin, gap)
    }
    Popup(
        popupPositionProvider = positionProvider,
        properties = PopupProperties(focusable = false),
    ) {
        Surface(
            modifier = Modifier.widthIn(max = 320.dp),
            shape = MaterialTheme.shapes.largeIncreased,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f)),
            tonalElevation = 2.dp,
            shadowElevation = 8.dp,
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = state.word,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.primary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f))
                when (state) {
                    is WordLookupUiState.Content -> Text(
                        text = state.translation,
                        style = MaterialTheme.typography.bodyLarge,
                    )
                    is WordLookupUiState.Loading -> Row(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        LoadingIndicator(Modifier.size(24.dp))
                        Text(
                            text = stringResource(
                                if (state.downloading) {
                                    R.string.novel_word_model_downloading
                                } else {
                                    R.string.novel_word_translating
                                },
                            ),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                    is WordLookupUiState.DownloadRequired -> {
                        Text(
                            text = stringResource(R.string.novel_word_model_download_notice),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            TextButton(onClick = onDismiss, modifier = Modifier.weight(1f)) {
                                Text(stringResource(R.string.common_cancel))
                            }
                            FilledTonalButton(onClick = onDownload, modifier = Modifier.weight(1f)) {
                                Text(stringResource(R.string.novel_word_model_download))
                            }
                        }
                    }
                    is WordLookupUiState.Error -> {
                        Text(
                            text = state.message.text(),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                        TextButton(onClick = onRetry) {
                            Text(stringResource(R.string.common_retry))
                        }
                    }
                }
            }
        }
    }
}

private class WordPopupPositionProvider(
    private val anchor: Rect,
    private val margin: Int,
    private val gap: Int,
) : PopupPositionProvider {
    override fun calculatePosition(
        anchorBounds: IntRect,
        windowSize: IntSize,
        layoutDirection: LayoutDirection,
        popupContentSize: IntSize,
    ): IntOffset {
        val maxX = (windowSize.width - popupContentSize.width - margin).coerceAtLeast(margin)
        val maxY = (windowSize.height - popupContentSize.height - margin).coerceAtLeast(margin)
        val x = (anchor.center.x.roundToInt() - popupContentSize.width / 2).coerceIn(margin, maxX)
        val above = anchor.top.roundToInt() - popupContentSize.height - gap
        val y = if (above >= margin) {
            above
        } else {
            (anchor.bottom.roundToInt() + gap).coerceIn(margin, maxY)
        }
        return IntOffset(x, y)
    }
}

@Composable
private fun NovelChapterDirectory(
    detail: NovelDetail,
    currentChapter: NovelChapter,
    onDismiss: () -> Unit,
    onOpenChapter: (NovelChapter) -> Unit,
    onOpenDetail: (() -> Unit)? = null,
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
                        text = stringResource(
                            if (detail.contentUnit == NovelContentUnit.PAGES) {
                                R.string.novel_pages
                            } else {
                                R.string.novel_chapters
                            },
                            detail.chapters.size,
                        ),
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
            if (onOpenDetail != null) {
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
                                chapter.title,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                color = if (selected) {
                                    MaterialTheme.colorScheme.onSecondaryContainer
                                } else {
                                    MaterialTheme.colorScheme.onSurface
                                },
                            )
                        },
                        trailingContent = if (selected) {
                            {
                                Icon(
                                    Icons.Outlined.Check,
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
private fun NovelChapterEnd(
    current: NovelReaderUiState.Content,
    palette: NovelReaderPalette,
    onOpenChapter: (NovelChapter) -> Unit,
) {
    val switching = current.switchTarget != null && current.switchError == null
    Surface(
        shape = MaterialTheme.shapes.extraLarge,
        color = palette.barBackground,
        border = BorderStroke(0.5.dp, palette.barBorder),
        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Text(
                text = stringResource(
                    if (current.detail.contentUnit == NovelContentUnit.PAGES) {
                        R.string.novel_page_finished
                    } else {
                        R.string.comic_chapter_finished
                    },
                    current.chapter.title,
                ),
                style = MaterialTheme.typography.titleMedium,
                color = palette.text,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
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
                            Text(
                                stringResource(
                                    if (current.detail.contentUnit == NovelContentUnit.PAGES) {
                                        R.string.novel_previous_page
                                    } else {
                                        R.string.comic_previous_chapter
                                    },
                                ),
                            )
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
                            if (current.detail.contentUnit == NovelContentUnit.PAGES) {
                                Text(stringResource(R.string.novel_next_page))
                            } else {
                                Text(
                                    stringResource(R.string.comic_next_chapter_title, chapter.title),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
            }
            current.switchError?.let { message ->
                Text(
                    text = message.text(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth(),
                )
                current.switchTarget?.let { chapter ->
                    TextButton(onClick = { onOpenChapter(chapter) }) {
                        Text(stringResource(R.string.common_retry))
                    }
                }
            }
        }
    }
}
