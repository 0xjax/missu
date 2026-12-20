package app.missu.ui.videos

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.video.VideoCardItem
import app.missu.data.video.VideoRepository
import app.missu.data.video.VideoSource
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.toUiMessage
import app.missu.ui.components.PageTopBar
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** 多源影片详情页点标签进入的二级单源搜索状态，返回即回到原详情页。 */
class VideoSourceTagSearchViewModel(
    private val repository: VideoRepository,
    private val source: VideoSource,
    private val query: String,
    private val isTag: Boolean = false,
) : ViewModel() {
    private val _state = MutableStateFlow<VideoSourceListUiState>(VideoSourceListUiState.Loading)
    val state: StateFlow<VideoSourceListUiState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        load(page = 1, append = false)
    }

    fun retry() {
        load(page = 1, append = false)
    }

    fun loadMore() {
        val current = _state.value as? VideoSourceListUiState.Content ?: return
        val next = current.nextPage ?: return
        if (current.more == LoadMoreState.Loading) return
        load(page = next, append = true)
    }

    private fun load(page: Int, append: Boolean) {
        val api = repository.getOrNull(source) ?: run {
            _state.value = VideoSourceListUiState.Empty
            return
        }
        job?.cancel()
        val previous = _state.value as? VideoSourceListUiState.Content
        _state.value = if (append && previous != null) {
            previous.copy(more = LoadMoreState.Loading)
        } else {
            VideoSourceListUiState.Loading
        }
        job = viewModelScope.launch {
            runCatching {
                if (isTag) api.searchTag(query, page) else api.search(query, page)
            }
                .onSuccess { result ->
                    val merged = if (append && previous != null) {
                        (previous.items + result.items).distinctBy { it.id }
                    } else {
                        result.items
                    }
                    _state.value = if (merged.isEmpty()) {
                        VideoSourceListUiState.Empty
                    } else {
                        VideoSourceListUiState.Content(
                            items = merged,
                            nextPage = result.nextPage,
                            cardAspect = result.cardAspect,
                        )
                    }
                }
                .onFailure { error ->
                    if (error is CancellationException) throw error
                    _state.value = if (append && previous != null) {
                        previous.copy(more = LoadMoreState.Failed)
                    } else {
                        VideoSourceListUiState.Error(error.toUiMessage())
                    }
                }
        }
    }
}

@Composable
fun VideoSourceTagSearchScreen(
    source: VideoSource,
    query: String,
    state: VideoSourceListUiState,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (VideoCardItem) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = query,
            onBack = onBack,
        )
        VideoSourceListBody(
            source = source,
            state = state,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = onOpen,
            useFloatingTopInset = false,
            modifier = Modifier.weight(1f),
        )
    }
}
