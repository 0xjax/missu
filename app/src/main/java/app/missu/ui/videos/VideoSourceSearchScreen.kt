package app.missu.ui.videos

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.store.VideoFilterScope
import app.missu.data.store.VideoSourceStore
import app.missu.data.video.VideoCardItem
import app.missu.data.video.VideoFilterGroup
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

/** 多源影片详情页点标签/发布方进入的二级单源搜索状态，按标签组/搜索组各自记忆筛选偏好。 */
class VideoSourceTagSearchViewModel(
    private val repository: VideoRepository,
    private val store: VideoSourceStore,
    private val source: VideoSource,
    private val query: String,
    private val isTag: Boolean = false,
) : ViewModel() {
    private val scope = if (isTag) VideoFilterScope.TAG else VideoFilterScope.SEARCH

    private val _state = MutableStateFlow<VideoSourceListUiState>(VideoSourceListUiState.Loading)
    val state: StateFlow<VideoSourceListUiState> = _state.asStateFlow()

    private val _filters = MutableStateFlow<List<VideoFilterGroup>>(emptyList())
    val filters: StateFlow<List<VideoFilterGroup>> = _filters.asStateFlow()
    private var selection: Map<String, String> = store.filtersFor(source, scope)

    private var job: Job? = null

    init {
        load(page = 1, append = false)
    }

    fun retry() {
        load(page = 1, append = false)
    }

    fun setFilter(group: String, option: String) {
        if (selection[group].orEmpty() == option) return
        selection = if (option.isEmpty()) selection - group else selection + (group to option)
        store.setFilters(source, selection, scope)
        _filters.value = _filters.value.map {
            if (it.id == group) it.copy(selected = option) else it
        }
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
        val currentSelection = selection
        job = viewModelScope.launch {
            runCatching {
                if (isTag) {
                    api.searchTag(query, page, currentSelection)
                } else {
                    api.search(query, page, currentSelection)
                }
            }
                .onSuccess { result ->
                    if (!append) _filters.value = result.filterGroups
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
    filters: List<VideoFilterGroup>,
    onFilterChange: (String, String) -> Unit,
    onRetry: () -> Unit,
    onLoadMore: () -> Unit,
    onOpen: (VideoCardItem) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val primaryFilter = filters.firstOrNull { it.primary } ?: filters.firstOrNull()
    val secondaryFilters = if (primaryFilter != null) {
        filters.filterNot { it.id == primaryFilter.id }
    } else {
        filters
    }

    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = query,
            onBack = onBack,
            actions = {
                if (secondaryFilters.isNotEmpty()) {
                    Box(Modifier.padding(end = 8.dp)) {
                        VideoSecondaryFiltersButton(
                            source = source,
                            groups = secondaryFilters,
                            onFilterChange = onFilterChange,
                        )
                    }
                }
            },
        )
        VideoSourceListBody(
            source = source,
            state = state,
            onRetry = onRetry,
            onLoadMore = onLoadMore,
            onOpen = onOpen,
            topHeader = primaryFilter?.takeIf { it.options.size > 1 }?.let { group ->
                {
                    VideoPrimaryFilterBar(
                        source = source,
                        group = group,
                        onSelect = { optionId -> onFilterChange(group.id, optionId) },
                    )
                }
            },
            useFloatingTopInset = false,
            modifier = Modifier.weight(1f),
        )
    }
}
