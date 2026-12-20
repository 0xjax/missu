package app.missu.ui.videos

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.store.HistoryEntry
import app.missu.data.store.HistoryStore
import app.missu.data.video.VideoEpisode
import app.missu.data.video.VideoPlayback
import app.missu.data.video.VideoRepository
import app.missu.data.video.VideoSource
import app.missu.data.video.VideoSourceDetail
import app.missu.ui.common.UiMessage
import app.missu.ui.common.toUiMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

sealed interface VideoSourceDetailUiState {
    data object Loading : VideoSourceDetailUiState
    data class Error(val message: UiMessage) : VideoSourceDetailUiState
    data class Content(
        val detail: VideoSourceDetail,
        val activeEpisode: VideoEpisode?,
        val playback: VideoPlayback?,
        val startPositionMs: Long,
    ) : VideoSourceDetailUiState
}

class VideoSourceDetailViewModel(
    private val repository: VideoRepository,
    private val history: HistoryStore,
    private val source: VideoSource,
    private val videoId: String,
    fallbackDuration: String? = null,
) : ViewModel() {
    private val _state = MutableStateFlow<VideoSourceDetailUiState>(VideoSourceDetailUiState.Loading)
    val state: StateFlow<VideoSourceDetailUiState> = _state.asStateFlow()

    private var knownDuration: String? = fallbackDuration?.takeIf { it.isNotBlank() }
    private var lastReportedPositionMs: Long = 0L
    private var episodeJob: Job? = null
    private val loadedDetails = mutableMapOf<String, VideoSourceDetail>()

    init {
        load()
    }

    fun load() {
        val api = repository.getOrNull(source) ?: return
        episodeJob?.cancel()
        _state.value = VideoSourceDetailUiState.Loading
        viewModelScope.launch {
            runCatching { api.getDetail(videoId) }
                .onSuccess { detail ->
                    detail.duration?.takeIf { it.isNotBlank() }?.let { knownDuration = it }
                    loadedDetails[detail.id] = detail
                    val saved = history.get(detail.id, source.id)
                    val activeEpisode = detail.episodes.firstOrNull { it.id == detail.id }
                        ?: detail.episodes.firstOrNull { it.id == saved?.episodeId }
                        ?: detail.episodes.firstOrNull()
                    val playback = activeEpisode?.playbackUrl?.let { VideoPlayback(it, detail.playback?.referer) }
                        ?: detail.playback
                    val startMs = if (saved != null &&
                        (activeEpisode?.isStandaloneVideo == true || saved.episodeId == activeEpisode?.id)
                    ) {
                        saved.positionMs
                    } else {
                        0L
                    }
                    lastReportedPositionMs = startMs
                    _state.value = VideoSourceDetailUiState.Content(
                        detail = detail,
                        activeEpisode = activeEpisode,
                        playback = playback,
                        startPositionMs = startMs,
                    )
                }
                .onFailure { error ->
                    if (error is CancellationException) throw error
                    _state.value = VideoSourceDetailUiState.Error(error.toUiMessage())
                }
        }
    }

    fun selectEpisode(episode: VideoEpisode) {
        val current = _state.value as? VideoSourceDetailUiState.Content ?: return
        if (current.activeEpisode?.id == episode.id) return
        val api = repository.getOrNull(source) ?: return
        episodeJob?.cancel()
        episodeJob = viewModelScope.launch {
            if (episode.isStandaloneVideo) {
                // NOTE: 如 Hanime1 播放清单，每集本身是独立视频，切集需整体替换为目标集详情、收藏身份与独立观看进度。
                val nextDetail = runCatching { api.getDetail(episode.id) }.getOrNull() ?: return@launch
                val nextPlayback = nextDetail.playback ?: return@launch
                loadedDetails[nextDetail.id] = nextDetail
                val nextActive = nextDetail.episodes.firstOrNull { it.id == episode.id } ?: episode
                val saved = history.get(nextDetail.id, source.id)
                val startMs = saved?.positionMs ?: 0L
                knownDuration = nextDetail.duration?.takeIf { it.isNotBlank() }
                lastReportedPositionMs = startMs
                _state.value = VideoSourceDetailUiState.Content(
                    detail = nextDetail,
                    activeEpisode = nextActive,
                    playback = nextPlayback,
                    startPositionMs = startMs,
                )
                return@launch
            }
            val resolved = runCatching { api.resolveEpisode(videoId, episode) }.getOrNull()
                ?: episode.playbackUrl?.let { VideoPlayback(it, current.playback?.referer) }
                ?: return@launch
            knownDuration = null
            lastReportedPositionMs = 0L
            _state.value = current.copy(
                activeEpisode = episode,
                playback = resolved,
                startPositionMs = 0L,
            )
        }
    }

    fun reportDuration(durationMs: Long) {
        if (durationMs <= 0L) return
        val formatted = formatDurationMs(durationMs)
        if (knownDuration == formatted) return
        knownDuration = formatted
        val current = _state.value as? VideoSourceDetailUiState.Content ?: return
        if (lastReportedPositionMs > 0L) {
            recordHistory(current.detail, current.activeEpisode, lastReportedPositionMs)
        }
    }

    fun reportPosition(targetVideoId: String, positionMs: Long) {
        if (positionMs <= 0L) return
        val current = _state.value as? VideoSourceDetailUiState.Content
        if (current != null && current.detail.id == targetVideoId) {
            lastReportedPositionMs = positionMs
            recordHistory(current.detail, current.activeEpisode, positionMs)
            return
        }
        val previous = loadedDetails[targetVideoId] ?: return
        history.record(
            HistoryEntry(
                id = previous.id,
                title = previous.title,
                thumbnailUrl = previous.coverUrl,
                duration = previous.duration,
                positionMs = positionMs,
                updatedAt = System.currentTimeMillis(),
                sourceId = source.id,
                episodeId = null,
            ),
        )
    }

    private fun recordHistory(detail: VideoSourceDetail, episode: VideoEpisode?, positionMs: Long) {
        val standalone = episode?.isStandaloneVideo == true
        history.record(
            HistoryEntry(
                id = detail.id,
                title = detail.title,
                thumbnailUrl = detail.coverUrl,
                duration = knownDuration ?: episode?.title.takeUnless { standalone },
                positionMs = positionMs,
                updatedAt = System.currentTimeMillis(),
                sourceId = source.id,
                episodeId = if (standalone) null else episode?.id,
            ),
        )
    }

    private fun formatDurationMs(durationMs: Long): String {
        val totalSeconds = (durationMs / 1000L).coerceAtLeast(0L)
        val hours = totalSeconds / 3600L
        val minutes = (totalSeconds % 3600L) / 60L
        val seconds = totalSeconds % 60L
        return if (hours > 0L) {
            "%d:%02d:%02d".format(hours, minutes, seconds)
        } else {
            "%02d:%02d".format(minutes, seconds)
        }
    }
}
