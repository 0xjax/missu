package app.missu.ui.videos

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import app.missu.R
import app.missu.data.video.VideoEpisode
import app.missu.ui.common.text
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalVideoFullscreenReporter
import app.missu.ui.components.PageStateTransition
import app.missu.ui.components.PaneDivider
import app.missu.ui.components.pressScale
import app.missu.ui.player.ExoVideoPlayer
import app.missu.ui.player.FullscreenEffect
import coil3.compose.AsyncImage
import kotlin.math.roundToInt

/**
 * 通用多源视频详情与播放页（影视剧集 / 番剧动画 / 纪录与公开课 / Hanime1）。
 *
 * 复用 Missu 无顶栏 16:9 顶部播放器 + 全屏切换 + M3E `GroupSurface` 信息块，并在多集作品时提供选集行。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun VideoSourceDetailScreen(
    state: VideoSourceDetailUiState,
    fallbackTitle: String,
    fallbackCover: String?,
    isCurrent: Boolean,
    onRetry: () -> Unit,
    onSelectEpisode: (VideoEpisode) -> Unit,
    onPositionReport: (Long) -> Unit,
    modifier: Modifier = Modifier,
) {
    var fullscreen by rememberSaveable { mutableStateOf(false) }
    FullscreenEffect(fullscreen)
    val reportFullscreen = LocalVideoFullscreenReporter.current
    LaunchedEffect(fullscreen) { reportFullscreen(fullscreen) }
    DisposableEffect(Unit) { onDispose { reportFullscreen(false) } }
    BackHandler(enabled = fullscreen) { fullscreen = false }

    val density = LocalDensity.current
    val statusBarInset = with(density) { WindowInsets.statusBars.getTop(this).toDp() }
    val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    val content = state as? VideoSourceDetailUiState.Content
    val playback = content?.playback
    val cover = content?.detail?.coverUrl ?: fallbackCover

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
            (maxHeight - statusBarInset - 140.dp).coerceAtLeast(160.dp)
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

        if (!fullscreen) {
            if (useTwoPanePlayer) {
                Row(Modifier.fillMaxSize().padding(top = statusBarInset)) {
                    Column(
                        modifier = Modifier
                            .width(leftPaneWidth)
                            .fillMaxHeight()
                            .verticalScroll(rememberScrollState())
                            .padding(horizontal = 16.dp),
                    ) {
                        Spacer(Modifier.height(8.dp + twoPanePlayerHeight + 12.dp))
                        if (!isCompactHeight && content != null) {
                            VideoSourceTitleBlock(
                                title = content.detail.title.ifBlank { fallbackTitle },
                                sourceName = content.detail.source.displayName,
                                episodeTitle = content.activeEpisode?.title,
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
                                VideoSourceDetailUiState.Loading -> LoadingHint()
                                is VideoSourceDetailUiState.Error -> ErrorHint(current.message.text(), onRetry)
                                is VideoSourceDetailUiState.Content -> LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    contentPadding = PaddingValues(
                                        start = 16.dp,
                                        end = 20.dp,
                                        top = 12.dp,
                                        bottom = navBottom + 28.dp,
                                    ),
                                    verticalArrangement = Arrangement.spacedBy(16.dp),
                                ) {
                                    if (isCompactHeight) {
                                        item(key = "title") {
                                            VideoSourceTitleBlock(
                                                title = current.detail.title.ifBlank { fallbackTitle },
                                                sourceName = current.detail.source.displayName,
                                                episodeTitle = current.activeEpisode?.title,
                                            )
                                        }
                                    }
                                    if (current.detail.episodes.size > 1) {
                                        item(key = "episodes") {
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
                                                    current.detail.episodes.forEach { ep ->
                                                        val selected = ep.id == current.activeEpisode?.id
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
                                    }
                                    if (current.detail.metadata.isNotEmpty()) {
                                        item(key = "metadata") {
                                            VideoSourceMetadataCard(current.detail.metadata)
                                        }
                                    }
                                    current.detail.description?.takeIf { it.isNotBlank() }?.let { desc ->
                                        item(key = "description") {
                                            GroupSurface {
                                                Text(
                                                    text = desc,
                                                    style = MaterialTheme.typography.bodyMedium,
                                                    color = MaterialTheme.colorScheme.onSurface,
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
                            VideoSourceDetailUiState.Loading -> LoadingHint()
                            is VideoSourceDetailUiState.Error -> ErrorHint(current.message.text(), onRetry)
                            is VideoSourceDetailUiState.Content -> {
                                LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    contentPadding = PaddingValues(
                                        start = 16.dp,
                                        end = 16.dp,
                                        top = 16.dp,
                                        bottom = navBottom + 28.dp,
                                    ),
                                    verticalArrangement = Arrangement.spacedBy(16.dp),
                                ) {
                                    item(key = "title") {
                                        VideoSourceTitleBlock(
                                            title = current.detail.title.ifBlank { fallbackTitle },
                                            sourceName = current.detail.source.displayName,
                                            episodeTitle = current.activeEpisode?.title,
                                        )
                                    }

                                    if (current.detail.episodes.size > 1) {
                                        item(key = "episodes") {
                                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                                Text(
                                                    text = stringResource(R.string.video_episodes_title),
                                                    style = MaterialTheme.typography.titleSmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                                CategoryFilterBar(
                                                    items = current.detail.episodes.map { ep ->
                                                        CategoryBarItem(id = ep.id, label = ep.title)
                                                    },
                                                    selectedId = current.activeEpisode?.id.orEmpty(),
                                                    onSelect = { epId ->
                                                        current.detail.episodes
                                                            .firstOrNull { it.id == epId }
                                                            ?.let(onSelectEpisode)
                                                    },
                                                )
                                            }
                                        }
                                    }

                                    if (current.detail.metadata.isNotEmpty()) {
                                        item(key = "metadata") {
                                            VideoSourceMetadataCard(current.detail.metadata)
                                        }
                                    }

                                    current.detail.description?.takeIf { it.isNotBlank() }?.let { desc ->
                                        item(key = "description") {
                                            GroupSurface {
                                                Text(
                                                    text = desc,
                                                    style = MaterialTheme.typography.bodyMedium,
                                                    color = MaterialTheme.colorScheme.onSurface,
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
            }
        }

        val playerPlacementModifier = when {
            fullscreen -> Modifier.fillMaxSize()
            useTwoPanePlayer -> Modifier
                .offset {
                    IntOffset(
                        ((leftPaneWidth - twoPanePlayerWidth) / 2f).toPx().roundToInt(),
                        twoPaneTopOffset.toPx().roundToInt(),
                    )
                }
                .width(twoPanePlayerWidth)
                .height(twoPanePlayerHeight)
                .clip(RoundedCornerShape(16.dp))
            else -> Modifier
                .offset { IntOffset(0, statusBarInset.toPx().roundToInt()) }
                .fillMaxWidth()
                .height(videoHeight)
        }
        Box(
            modifier = Modifier
                .align(if (useTwoPanePlayer) Alignment.TopStart else Alignment.TopCenter)
                .then(playerPlacementModifier)
                .zIndex(1f)
                .background(Color.Black),
            contentAlignment = Alignment.Center,
        ) {
            if (playback != null) {
                ExoVideoPlayer(
                    url = playback.url,
                    referer = playback.referer,
                    active = isCurrent,
                    isFullscreen = fullscreen,
                    onToggleFullscreen = { fullscreen = !fullscreen },
                    initialPositionMs = content.startPositionMs,
                    onPositionReport = onPositionReport,
                    modifier = Modifier.fillMaxSize(),
                )
            } else if (cover != null) {
                AsyncImage(
                    model = cover,
                    contentDescription = fallbackTitle,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            }
        }
    }
}

@Composable
private fun VideoSourceTitleBlock(
    title: String,
    sourceName: String,
    episodeTitle: String?,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = title,
            style = MaterialTheme.typography.titleLarge,
        )
        Text(
            text = buildString {
                append(sourceName)
                episodeTitle?.let {
                    append(" · ")
                    append(it)
                }
            },
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun VideoSourceMetadataCard(metadata: List<Pair<String, String>>) {
    GroupSurface {
        metadata.forEachIndexed { index, (label, value) ->
            if (index > 0) GroupDivider()
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = value,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}
