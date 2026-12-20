@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.videos

import androidx.activity.compose.BackHandler
import androidx.compose.animation.EnterExitState
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import androidx.media3.common.Player
import app.missu.R
import app.missu.data.video.VideoEpisode
import app.missu.data.video.VideoSource
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LocalVideoFullscreenReporter
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.heroKeyFor
import app.missu.ui.components.pressScale
import app.missu.ui.detail.ExpandableDetailTitle
import app.missu.ui.detail.SeekControlPanel
import app.missu.ui.detail.VideoPlayerHero
import app.missu.ui.player.FullscreenEffect
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

/**
 * 通用多源视频详情与播放页（影视剧集 / 番剧动画 / 纪录与公开课 / Hanime1）。
 *
 * 与 MissAV 详情页共享 `VideoPlayerHero` 首帧衔接、上滑/下滑跟手全屏、固定决策区与 ±1/±10 分钟进度调节。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun VideoSourceDetailScreen(
    source: VideoSource,
    videoId: String,
    state: VideoSourceDetailUiState,
    fallbackTitle: String,
    fallbackCover: String?,
    isCurrent: Boolean,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onRetry: () -> Unit,
    onSelectEpisode: (VideoEpisode) -> Unit,
    onPositionReport: (String, Long) -> Unit,
    onDurationAvailable: (Long) -> Unit,
    onSearchTag: (String) -> Unit,
    onSearchPublisher: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    var fullscreen by rememberSaveable { mutableStateOf(false) }
    FullscreenEffect(fullscreen)
    val reportFullscreen = LocalVideoFullscreenReporter.current
    LaunchedEffect(fullscreen) { reportFullscreen(fullscreen) }
    DisposableEffect(Unit) { onDispose { reportFullscreen(false) } }
    BackHandler(enabled = fullscreen) { fullscreen = false }

    val content = state as? VideoSourceDetailUiState.Content
    val playback = content?.playback
    var player by remember { mutableStateOf<Player?>(null) }
    val heroId = "${source.id}:$videoId"
    val titleKey = "${source.id}:${content?.detail?.id ?: videoId}"
    var seekControlsOpen by rememberSaveable(heroId) { mutableStateOf(false) }
    BackHandler(enabled = !fullscreen && seekControlsOpen) { seekControlsOpen = false }
    // NOTE: 卡片封面优先于详情封面，确保容器转场期间画面连续且直接命中 Coil 内存缓存。
    val poster = fallbackCover ?: content?.detail?.coverUrl
    val posterReferer = content?.detail?.coverReferer ?: source.baseUrl

    var dragProgress by remember { mutableFloatStateOf(0f) }
    val animationScope = rememberCoroutineScope()

    val density = LocalDensity.current
    val statusBarInset = with(density) { WindowInsets.statusBars.getTop(this).toDp() }
    val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()

    BoxWithConstraints(
        modifier
            .fillMaxSize()
            .background(if (fullscreen) Color.Black else MaterialTheme.colorScheme.background),
    ) {
        val isCompactHeight = maxHeight < 480.dp
        val useTwoPanePlayer = !fullscreen && (maxWidth >= 720.dp || (maxWidth >= 600.dp && maxWidth > maxHeight))
        val videoHeight = maxWidth * 9f / 16f
        val leftPaneWidth = maxWidth * (if (isCompactHeight) 0.56f else 0.60f)
        val maxTwoPanePlayerHeight = if (isCompactHeight) {
            (maxHeight - statusBarInset - 16.dp).coerceAtLeast(120.dp)
        } else {
            (maxHeight - statusBarInset - 196.dp).coerceAtLeast(160.dp)
        }
        val twoPanePlayerWidth = minOf(
            (leftPaneWidth - 28.dp).coerceAtLeast(200.dp),
            maxTwoPanePlayerHeight * 16f / 9f,
        )
        val twoPanePlayerHeight = twoPanePlayerWidth * 9f / 16f
        val twoPaneTopOffset = if (isCompactHeight) {
            statusBarInset + ((maxHeight - statusBarInset - twoPanePlayerHeight) / 2f).coerceAtLeast(0.dp)
        } else {
            statusBarInset + 8.dp
        }
        val screenHeightPx = with(density) { maxHeight.toPx() }
        val commitThresholdPx = screenHeightPx * if (fullscreen) DragCommitLandscape else DragCommitPortrait

        val dragModifier = Modifier.pointerInput(fullscreen, commitThresholdPx) {
            var accumulated = 0f
            fun amountOf(): Float = if (fullscreen) accumulated else -accumulated
            detectVerticalDragGestures(
                onDragStart = { accumulated = 0f },
                onVerticalDrag = { change, dy ->
                    change.consume()
                    accumulated += dy
                    val amount = amountOf()
                    dragProgress = if (amount > 0f) {
                        (amount / commitThresholdPx).coerceIn(0f, 1f)
                    } else {
                        0f
                    }
                },
                onDragEnd = {
                    if (amountOf() >= commitThresholdPx) {
                        animationScope.launch {
                            animate(
                                initialValue = dragProgress,
                                targetValue = 1f,
                                animationSpec = tween(DragCommitMs),
                            ) { value, _ -> dragProgress = value }
                            fullscreen = !fullscreen
                            dragProgress = 0f
                        }
                    } else {
                        animationScope.launch {
                            animate(
                                initialValue = dragProgress,
                                targetValue = 0f,
                                animationSpec = tween(DragCancelMs),
                            ) { value, _ -> dragProgress = value }
                        }
                    }
                },
                onDragCancel = {
                    animationScope.launch {
                        animate(
                            initialValue = dragProgress,
                            targetValue = 0f,
                            animationSpec = tween(DragCancelMs),
                        ) { value, _ -> dragProgress = value }
                    }
                },
            )
        }

        val seekByAction: ((Long) -> Unit)? = player?.let { currentPlayer ->
            { deltaMs ->
                currentPlayer.seekTo((currentPlayer.currentPosition + deltaMs).coerceAtLeast(0L))
            }
        }

        if (!fullscreen) {
            if (useTwoPanePlayer) {
                Row(Modifier.fillMaxSize().padding(top = statusBarInset)) {
                    Column(
                        modifier = Modifier
                            .width(leftPaneWidth)
                            .fillMaxHeight()
                            .verticalScroll(rememberScrollState()),
                    ) {
                        Spacer(Modifier.height(8.dp + twoPanePlayerHeight + 12.dp))
                        if (!isCompactHeight && content != null) {
                            VideoSourceActionHeader(
                                titleKey = titleKey,
                                title = content.detail.title.ifBlank { fallbackTitle },
                                sourceName = content.detail.source.displayName,
                                episodeTitle = content.activeEpisode?.title,
                                isFavorite = isFavorite,
                                onToggleFavorite = onToggleFavorite,
                                onSeekBy = seekByAction,
                                seekControlsOpen = seekControlsOpen,
                                onSeekControlsOpenChange = { seekControlsOpen = it },
                            )
                        }
                    }
                    PaneDivider()
                    Box(Modifier.weight(1f).fillMaxHeight()) {
                        PageStateTransition(
                            state = state,
                            modifier = Modifier.fillMaxSize(),
                        ) { current ->
                            when (current) {
                                VideoSourceDetailUiState.Loading -> Unit
                                is VideoSourceDetailUiState.Error -> ErrorHint(current.message.text(), onRetry)
                                is VideoSourceDetailUiState.Content -> LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    contentPadding = PaddingValues(
                                        start = 16.dp,
                                        end = 20.dp,
                                        top = 8.dp,
                                        bottom = navBottom + 28.dp,
                                    ),
                                    verticalArrangement = Arrangement.spacedBy(16.dp),
                                ) {
                                    if (isCompactHeight) {
                                        item(key = "header") {
                                            Surface(
                                                shape = MaterialTheme.shapes.largeIncreased,
                                                color = MaterialTheme.colorScheme.surfaceContainer,
                                                modifier = Modifier.fillMaxWidth(),
                                            ) {
                                                VideoSourceActionHeader(
                                                    titleKey = titleKey,
                                                    title = current.detail.title.ifBlank { fallbackTitle },
                                                    sourceName = current.detail.source.displayName,
                                                    episodeTitle = current.activeEpisode?.title,
                                                    isFavorite = isFavorite,
                                                    onToggleFavorite = onToggleFavorite,
                                                    onSeekBy = seekByAction,
                                                    seekControlsOpen = seekControlsOpen,
                                                    onSeekControlsOpenChange = { seekControlsOpen = it },
                                                )
                                            }
                                        }
                                    }
                                    if (current.detail.episodes.size > 1) {
                                        item(key = "episodes") {
                                            TwoPaneEpisodesSection(
                                                episodes = current.detail.episodes,
                                                activeEpisode = current.activeEpisode,
                                                onSelectEpisode = onSelectEpisode,
                                            )
                                        }
                                    }
                                    if (!current.detail.publisher.isNullOrBlank() ||
                                        current.detail.tags.isNotEmpty() ||
                                        current.detail.metadata.isNotEmpty()
                                    ) {
                                        item(key = "metadata") {
                                            VideoSourceMetadataCard(
                                                publisher = current.detail.publisher,
                                                tags = current.detail.tags,
                                                metadata = current.detail.metadata,
                                                onSearchPublisher = if (source.supportsSearch) onSearchPublisher else null,
                                                onSearchTag = if (source.supportsSearch) onSearchTag else null,
                                            )
                                        }
                                    }
                                    current.detail.description?.takeIf { it.isNotBlank() }?.let { desc ->
                                        item(key = "description") {
                                            GroupSurface {
                                                Text(
                                                    text = desc,
                                                    style = MaterialTheme.typography.bodyMedium,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    modifier = Modifier.padding(16.dp),
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            } else {
                Column(Modifier.fillMaxSize().padding(top = statusBarInset)) {
                    Spacer(Modifier.height(videoHeight))
                    PageStateTransition(
                        state = state,
                        modifier = Modifier.weight(1f).fillMaxWidth(),
                    ) { current ->
                        when (current) {
                            VideoSourceDetailUiState.Loading -> Unit
                            is VideoSourceDetailUiState.Error -> ErrorHint(current.message.text(), onRetry)
                            is VideoSourceDetailUiState.Content -> VideoSourcePortraitBody(
                                titleKey = titleKey,
                                content = current,
                                fallbackTitle = fallbackTitle,
                                navBottom = navBottom,
                                isFavorite = isFavorite,
                                onToggleFavorite = onToggleFavorite,
                                onSeekBy = seekByAction,
                                seekControlsOpen = seekControlsOpen,
                                onSeekControlsOpenChange = { seekControlsOpen = it },
                                onSelectEpisode = onSelectEpisode,
                                onSearchTag = if (source.supportsSearch) onSearchTag else null,
                                onSearchPublisher = if (source.supportsSearch) onSearchPublisher else null,
                            )
                        }
                    }
                }
            }
        }

        if (!fullscreen && dragProgress > 0.001f) {
            Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.55f * dragProgress)))
        }

        val currentDetailId = content?.detail?.id ?: videoId
        val episodes = content?.detail?.episodes.orEmpty()
        val activeEpisodeIndex = episodes.indexOfFirst { it.id == content?.activeEpisode?.id }
        val prevEpisodeAction: (() -> String?)? = if (episodes.size > 1 && activeEpisodeIndex > 0) {
            {
                val target = episodes[activeEpisodeIndex - 1]
                onSelectEpisode(target)
                target.title
            }
        } else {
            null
        }
        val nextEpisodeAction: (() -> String?)? = if (episodes.size > 1 && activeEpisodeIndex in 0 until episodes.lastIndex) {
            {
                val target = episodes[activeEpisodeIndex + 1]
                onSelectEpisode(target)
                target.title
            }
        } else {
            null
        }
        VideoPlayerHero(
            loaded = content != null,
            playbackUrl = playback?.url,
            playbackReferer = playback?.referer,
            qualities = playback?.qualities.orEmpty(),
            poster = poster,
            posterReferer = posterReferer,
            posterContentDescription = content?.detail?.title ?: fallbackTitle,
            heroKey = heroKeyFor("", heroId),
            isCurrent = isCurrent,
            fullscreen = fullscreen,
            startPositionMs = content?.startPositionMs ?: 0L,
            onPositionReport = { positionMs -> onPositionReport(currentDetailId, positionMs) },
            onDurationAvailable = onDurationAvailable,
            onPlayerAvailable = { player = it },
            onToggleFullscreen = { fullscreen = !fullscreen },
            isFavorite = isFavorite,
            onToggleFavorite = if (content != null) onToggleFavorite else null,
            onPreviousEpisode = prevEpisodeAction,
            onNextEpisode = nextEpisodeAction,
            dragProgress = dragProgress,
            playerWidth = if (useTwoPanePlayer) twoPanePlayerWidth else null,
            heroShape = if (useTwoPanePlayer) RoundedCornerShape(16.dp) else RectangleShape,
            modifier = Modifier
                .align(if (useTwoPanePlayer) Alignment.TopStart else Alignment.TopCenter)
                .offset {
                    if (useTwoPanePlayer) {
                        IntOffset(
                            ((leftPaneWidth - twoPanePlayerWidth) / 2f).toPx().roundToInt(),
                            twoPaneTopOffset.toPx().roundToInt(),
                        )
                    } else {
                        val top = if (fullscreen) 0.dp else statusBarInset
                        IntOffset(0, top.toPx().roundToInt())
                    }
                }
                .zIndex(1f)
                .then(dragModifier),
        )
    }
}

private const val DragCommitPortrait = 0.12f
private const val DragCommitLandscape = 0.26f
private const val DragCommitMs = 120
private const val DragCancelMs = 180

@Composable
private fun VideoSourcePortraitBody(
    titleKey: String,
    content: VideoSourceDetailUiState.Content,
    fallbackTitle: String,
    navBottom: Dp,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onSeekBy: ((Long) -> Unit)?,
    seekControlsOpen: Boolean,
    onSeekControlsOpenChange: (Boolean) -> Unit,
    onSelectEpisode: (VideoEpisode) -> Unit,
    onSearchTag: ((String) -> Unit)?,
    onSearchPublisher: ((String) -> Unit)?,
) {
    val listState = rememberLazyListState()
    val scrolled by remember { derivedStateOf { listState.canScrollBackward } }
    var headerHeightPx by remember { mutableIntStateOf(0) }
    val headerHeight = with(LocalDensity.current) { headerHeightPx.toDp() }
    val headerShadow by animateDpAsState(
        targetValue = if (scrolled) 2.dp else 0.dp,
        animationSpec = tween(durationMillis = 200),
        label = "videoSourceHeaderShadow",
    )

    Box(Modifier.fillMaxSize()) {
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = headerHeight + 16.dp,
                bottom = navBottom + 28.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            if (content.detail.episodes.size > 1) {
                item(key = "episodes") {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(
                            text = stringResource(R.string.video_episodes_title),
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        CategoryFilterBar(
                            items = content.detail.episodes.map { ep ->
                                CategoryBarItem(id = ep.id, label = ep.title)
                            },
                            selectedId = content.activeEpisode?.id.orEmpty(),
                            onSelect = { epId ->
                                content.detail.episodes
                                    .firstOrNull { it.id == epId }
                                    ?.let(onSelectEpisode)
                            },
                        )
                    }
                }
            }

            if (!content.detail.publisher.isNullOrBlank() ||
                content.detail.tags.isNotEmpty() ||
                content.detail.metadata.isNotEmpty()
            ) {
                item(key = "metadata") {
                    VideoSourceMetadataCard(
                        publisher = content.detail.publisher,
                        tags = content.detail.tags,
                        metadata = content.detail.metadata,
                        onSearchPublisher = onSearchPublisher,
                        onSearchTag = onSearchTag,
                    )
                }
            }

            content.detail.description?.takeIf { it.isNotBlank() }?.let { desc ->
                item(key = "description") {
                    GroupSurface {
                        Text(
                            text = desc,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(16.dp),
                        )
                    }
                }
            }
        }

        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .zIndex(1f)
                .onSizeChanged { headerHeightPx = it.height },
            shape = RoundedCornerShape(bottomStart = 24.dp, bottomEnd = 24.dp),
            color = MaterialTheme.colorScheme.surfaceContainer,
            shadowElevation = headerShadow,
        ) {
            VideoSourceActionHeader(
                titleKey = titleKey,
                title = content.detail.title.ifBlank { fallbackTitle },
                sourceName = content.detail.source.displayName,
                episodeTitle = content.activeEpisode?.title,
                isFavorite = isFavorite,
                onToggleFavorite = onToggleFavorite,
                onSeekBy = onSeekBy,
                seekControlsOpen = seekControlsOpen,
                onSeekControlsOpenChange = onSeekControlsOpenChange,
            )
        }
    }
}

@Composable
private fun VideoSourceActionHeader(
    titleKey: String,
    title: String,
    sourceName: String,
    episodeTitle: String?,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onSeekBy: ((Long) -> Unit)?,
    seekControlsOpen: Boolean,
    onSeekControlsOpenChange: (Boolean) -> Unit,
) {
    val haptics = LocalHapticFeedback.current
    val savedText = stringResource(R.string.detail_saved)
    val seekScaleSpec = MaterialTheme.motionScheme.defaultSpatialSpec<Float>()
    val seekEffectsSpec = MaterialTheme.motionScheme.defaultEffectsSpec<Float>()
    val titleVisibility by animateFloatAsState(
        targetValue = if (seekControlsOpen) 0f else 1f,
        animationSpec = seekEffectsSpec,
        label = "videoSourceTitleVisibility",
    )
    val titleThreeLineHeight = with(LocalDensity.current) {
        MaterialTheme.typography.titleMedium.lineHeight.toDp() * 3
    }
    val subtitle = buildString {
        append(sourceName)
        episodeTitle?.takeIf { it.isNotBlank() }?.let {
            append(" · ")
            append(it)
        }
    }

    Column(Modifier.fillMaxWidth().padding(bottom = 16.dp)) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .zIndex(1f)
                .padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            FilledTonalButton(
                onClick = {
                    haptics.performHapticFeedback(
                        if (isFavorite) HapticFeedbackType.ToggleOff else HapticFeedbackType.ToggleOn,
                    )
                    onToggleFavorite()
                },
                modifier = Modifier.weight(1f),
            ) {
                Row(
                    modifier = Modifier.semantics {
                        if (isFavorite) stateDescription = savedText
                    },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = if (isFavorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = null,
                        tint = if (isFavorite) MaterialTheme.colorScheme.primary else LocalContentColor.current,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(stringResource(R.string.detail_save))
                }
            }
            Spacer(Modifier.width(8.dp))
            FilledTonalIconButton(
                onClick = {
                    haptics.performHapticFeedback(
                        if (seekControlsOpen) HapticFeedbackType.ToggleOff else HapticFeedbackType.ToggleOn,
                    )
                    onSeekControlsOpenChange(!seekControlsOpen)
                },
                enabled = onSeekBy != null || seekControlsOpen,
                colors = if (seekControlsOpen) {
                    IconButtonDefaults.filledTonalIconButtonColors(
                        containerColor = MaterialTheme.colorScheme.primaryContainer,
                        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                } else {
                    IconButtonDefaults.filledTonalIconButtonColors()
                },
                modifier = Modifier
                    .padding(vertical = 4.dp)
                    .size(width = 64.dp, height = 40.dp),
            ) {
                Icon(
                    imageVector = Icons.Outlined.SwapHoriz,
                    contentDescription = stringResource(
                        if (seekControlsOpen) R.string.player_hide_seek_controls else R.string.player_show_seek_controls,
                    ),
                    modifier = Modifier.size(24.dp),
                )
            }
        }
        Text(
            text = subtitle,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 4.dp),
        )
        Box(Modifier.fillMaxWidth().heightIn(min = titleThreeLineHeight)) {
            Box(
                Modifier
                    .graphicsLayer {
                        alpha = titleVisibility
                        scaleX = 0.96f + 0.04f * titleVisibility
                        scaleY = 0.96f + 0.04f * titleVisibility
                        translationY = (1f - titleVisibility) * 8.dp.toPx()
                    }
                    .then(
                        if (seekControlsOpen) Modifier.clearAndSetSemantics { } else Modifier,
                    ),
            ) {
                ExpandableDetailTitle(
                    titleKey = titleKey,
                    title = title,
                    interactionEnabled = !seekControlsOpen,
                )
            }
            androidx.compose.animation.AnimatedVisibility(
                visible = seekControlsOpen,
                modifier = Modifier.matchParentSize(),
                enter = fadeIn(seekEffectsSpec) +
                    scaleIn(
                        animationSpec = seekScaleSpec,
                        initialScale = 0.85f,
                        transformOrigin = TransformOrigin(1f, 0f),
                    ),
                exit = fadeOut(seekEffectsSpec) +
                    scaleOut(
                        animationSpec = seekScaleSpec,
                        targetScale = 0.85f,
                        transformOrigin = TransformOrigin(1f, 0f),
                    ),
                label = "videoSourceSeekControlsPanel",
            ) {
                val settled = transition.currentState == EnterExitState.Visible &&
                    transition.targetState == EnterExitState.Visible
                SeekControlPanel(onSeekBy = onSeekBy, interactionsEnabled = settled)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TwoPaneEpisodesSection(
    episodes: List<VideoEpisode>,
    activeEpisode: VideoEpisode?,
    onSelectEpisode: (VideoEpisode) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            text = stringResource(R.string.video_episodes_title),
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        FlowRow(
            modifier = Modifier.fillMaxWidth().selectableGroup(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            episodes.forEach { ep ->
                val selected = ep.id == activeEpisode?.id
                val interactionSource = remember { MutableInteractionSource() }
                Surface(
                    shape = CircleShape,
                    color = if (selected) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerHigh
                    },
                    modifier = Modifier
                        .height(36.dp)
                        .pressScale(interactionSource, pressedScale = 0.96f)
                        .selectable(
                            selected = selected,
                            interactionSource = interactionSource,
                            indication = null,
                            role = Role.Tab,
                            onClick = { if (!selected) onSelectEpisode(ep) },
                        ),
                ) {
                    Box(
                        modifier = Modifier.padding(horizontal = 14.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = ep.title,
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (selected) {
                                MaterialTheme.colorScheme.onSecondaryContainer
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 1,
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun VideoSourceMetadataCard(
    publisher: String?,
    tags: List<String>,
    metadata: List<Pair<String, String>>,
    onSearchPublisher: ((String) -> Unit)?,
    onSearchTag: ((String) -> Unit)?,
) {
    GroupSurface {
        var rowIndex = 0
        if (!publisher.isNullOrBlank()) {
            rowIndex++
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    text = stringResource(R.string.video_meta_publisher),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(0.34f),
                )
                Text(
                    text = publisher,
                    style = MaterialTheme.typography.bodyMedium,
                    color = if (onSearchPublisher != null) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier
                        .weight(0.66f)
                        .then(
                            if (onSearchPublisher != null) {
                                Modifier.clickable { onSearchPublisher(publisher) }
                            } else {
                                Modifier
                            },
                        ),
                )
            }
        }
        if (tags.isNotEmpty()) {
            if (rowIndex > 0) GroupDivider()
            rowIndex++
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    text = stringResource(R.string.video_tags_label),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(0.34f),
                )
                FlowRow(
                    modifier = Modifier.weight(0.66f),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    tags.forEach { tag ->
                        Text(
                            text = tag,
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (onSearchTag != null) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            modifier = if (onSearchTag != null) {
                                Modifier.clickable { onSearchTag(tag) }
                            } else {
                                Modifier
                            },
                        )
                    }
                }
            }
        }
        metadata.forEach { (label, value) ->
            if (rowIndex > 0) GroupDivider()
            rowIndex++
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    text = localizedMetadataLabel(label),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(0.34f),
                )
                Text(
                    text = value,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.weight(0.66f),
                )
            }
        }
    }
}
