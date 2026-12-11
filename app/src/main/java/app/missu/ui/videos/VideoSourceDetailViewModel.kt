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
) : ViewModel() {
    private val _state = MutableStateFlow<VideoSourceDetailUiState>(VideoSourceDetailUiState.Loading)
    val state: StateFlow<VideoSourceDetailUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        val api = repository.getOrNull(source) ?: return
        _state.value = VideoSourceDetailUiState.Loading
        viewModelScope.launch {
            runCatching { api.getDetail(videoId) }
                .onSuccess { detail ->
                    val saved = history.get(videoId, source.id)
                    val activeEpisode = detail.episodes.firstOrNull { it.id == saved?.episodeId }
                        ?: detail.episodes.firstOrNull()
                    val playback = activeEpisode?.playbackUrl?.let { VideoPlayback(it, detail.playback?.referer) }
                        ?: detail.playback
                    val startMs = if (saved != null && saved.episodeId == activeEpisode?.id) {
                        saved.positionMs
                    } else {
                        0L
                    }
                    _state.value = VideoSourceDetailUiState.Content(
                        detail = detail,
                        activeEpisode = activeEpisode,
                        playback = playback,
                        startPositionMs = startMs,
                    )
                    recordHistory(detail, activeEpisode, startMs)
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
        viewModelScope.launch {
            val resolved = runCatching { api.resolveEpisode(videoId, episode) }.getOrNull()
                ?: episode.playbackUrl?.let { VideoPlayback(it, current.playback?.referer) }
            _state.value = current.copy(
                activeEpisode = episode,
                playback = resolved,
                startPositionMs = 0L,
            )
            recordHistory(current.detail, episode, 0L)
        }
    }

    fun reportPosition(positionMs: Long) {
        val current = _state.value as? VideoSourceDetailUiState.Content ?: return
        recordHistory(current.detail, current.activeEpisode, positionMs)
    }

    private fun recordHistory(detail: VideoSourceDetail, episode: VideoEpisode?, positionMs: Long) {
        history.record(
            HistoryEntry(
                id = detail.id,
                title = detail.title,
                thumbnailUrl = detail.coverUrl,
                duration = episode?.title,
                positionMs = positionMs,
                updatedAt = System.currentTimeMillis(),
                sourceId = source.id,
                episodeId = episode?.id,
            ),
        )
    }
}
