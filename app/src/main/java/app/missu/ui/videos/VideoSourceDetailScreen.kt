package app.missu.ui.videos

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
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
import app.missu.ui.components.PageStateTransition
import app.missu.ui.player.ExoVideoPlayer
import app.missu.ui.player.FullscreenEffect
import coil3.compose.AsyncImage
import kotlin.math.roundToInt

/**
 * 通用多源视频详情与播放页（影视剧集 / 番剧动画 / 纪录与公开课 / Hanime1）。
 *
 * 复用 Missu 无顶栏 16:9 顶部播放器 + 全屏切换 + M3E `GroupSurface` 信息块，并在多集作品时提供选集行。
 */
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
        val videoHeight = maxWidth * 9f / 16f

        if (!fullscreen) {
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
                                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                        Text(
                                            text = current.detail.title.ifBlank { fallbackTitle },
                                            style = MaterialTheme.typography.titleLarge,
                                        )
                                        Text(
                                            text = buildString {
                                                append(current.detail.source.displayName)
                                                current.activeEpisode?.title?.let {
                                                    append(" · ")
                                                    append(it)
                                                }
                                            },
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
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
                                        GroupSurface {
                                            current.detail.metadata.forEachIndexed { index, (label, value) ->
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

        Box(
            modifier = Modifier
                .align(Alignment.TopCenter)
                .then(
                    if (fullscreen) {
                        Modifier.fillMaxSize()
                    } else {
                        Modifier.fillMaxWidth().height(videoHeight)
                    },
                )
                .offset {
                    val top = if (fullscreen) 0.dp else statusBarInset
                    IntOffset(0, top.toPx().roundToInt())
                }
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
