package app.missu.ui.videos

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.store.SearchHistory
import app.missu.data.store.VideoFilterScope
import app.missu.data.store.VideoSourceStore
import app.missu.data.video.VideoCardAspect
import app.missu.data.video.VideoCardItem
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoFilterGroup
import app.missu.data.video.VideoRepository
import app.missu.data.video.VideoSource
import app.missu.data.video.VideoSourcePage
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.UiMessage
import app.missu.ui.common.toUiMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

sealed interface VideoSourceListUiState {
    data object Loading : VideoSourceListUiState
    data object Empty : VideoSourceListUiState
    data class Error(val message: UiMessage) : VideoSourceListUiState
    data class Content(
        val items: List<VideoCardItem>,
        val nextPage: Int?,
        val more: LoadMoreState = LoadMoreState.Idle,
        val cardAspect: VideoCardAspect = VideoCardAspect.LANDSCAPE_16_9,
    ) : VideoSourceListUiState
}

enum class VideoSearchScope {
    CURRENT,
    ALL,
}

class VideoCategoryViewModel(
    val category: VideoCategory,
    private val repository: VideoRepository,
    private val store: VideoSourceStore,
    private val history: SearchHistory,
) : ViewModel() {
    val sources: List<VideoSource> = VideoSource.forCategory(category)

    private val _source = MutableStateFlow(store.sourceFor(category))
    val source: StateFlow<VideoSource> = _source.asStateFlow()

    private val _listState = MutableStateFlow<VideoSourceListUiState>(VideoSourceListUiState.Loading)
    val listState: StateFlow<VideoSourceListUiState> = _listState.asStateFlow()

    private val _refreshing = MutableStateFlow(false)
    val refreshing: StateFlow<Boolean> = _refreshing.asStateFlow()

    private val _browseFilters = MutableStateFlow<List<VideoFilterGroup>>(emptyList())
    val browseFilters: StateFlow<List<VideoFilterGroup>> = _browseFilters.asStateFlow()
    private var browseSelection = store.filtersFor(_source.value)

    private val _searchState = MutableStateFlow<VideoSourceListUiState>(VideoSourceListUiState.Empty)
    val searchState: StateFlow<VideoSourceListUiState> = _searchState.asStateFlow()

    private val _searchFilters = MutableStateFlow<List<VideoFilterGroup>>(emptyList())
    val searchFilters: StateFlow<List<VideoFilterGroup>> = _searchFilters.asStateFlow()
    private var searchSelection = store.filtersFor(_source.value, VideoFilterScope.SEARCH)

    private val _aggregateSearchState = MutableStateFlow<Map<VideoSource, VideoSourceListUiState>>(emptyMap())
    val aggregateSearchState: StateFlow<Map<VideoSource, VideoSourceListUiState>> = _aggregateSearchState.asStateFlow()

    private val _searchScope = MutableStateFlow(VideoSearchScope.CURRENT)
    val searchScope: StateFlow<VideoSearchScope> = _searchScope.asStateFlow()

    private val _keyword = MutableStateFlow("")
    val keyword: StateFlow<String> = _keyword.asStateFlow()

    private val _recent = MutableStateFlow(history.recent())
    val recent: StateFlow<List<String>> = _recent.asStateFlow()

    private var listJob: Job? = null
    private var searchJob: Job? = null
    private val aggregateJobs = mutableMapOf<VideoSource, Job>()

    fun load() {
        val current = _source.value
        if (current == VideoSource.MISSAV) return
        if (_listState.value !is VideoSourceListUiState.Loading) return
        loadList(page = 1, append = false, refresh = false)
    }

    fun refresh() {
        val current = _source.value
        if (current == VideoSource.MISSAV) return
        if (_listState.value is VideoSourceListUiState.Loading) {
            loadList(page = 1, append = false, refresh = false)
        } else {
            loadList(page = 1, append = false, refresh = true)
        }
    }

    fun setSource(value: VideoSource) {
        if (_source.value == value || value !in sources) return
        listJob?.cancel()
        cancelSearch()
        store.setSource(category, value)
        _source.value = value
        browseSelection = store.filtersFor(value)
        searchSelection = store.filtersFor(value, VideoFilterScope.SEARCH)
        _browseFilters.value = emptyList()
        _refreshing.value = false
        _listState.value = VideoSourceListUiState.Loading
        clearSearchState()
        if (value != VideoSource.MISSAV) {
            load()
        }
    }

    fun setBrowseFilter(group: String, option: String) {
        if (browseSelection[group].orEmpty() == option) return
        browseSelection = if (option.isEmpty()) browseSelection - group else browseSelection + (group to option)
        store.setFilters(_source.value, browseSelection)
        _browseFilters.value = _browseFilters.value.map {
            if (it.id == group) it.copy(selected = option) else it
        }
        _listState.value = VideoSourceListUiState.Loading
        loadList(page = 1, append = false, refresh = false)
    }

    fun search(query: String) {
        val trimmed = query.trim()
        if (trimmed.isEmpty()) return
        searchSelection = store.filtersFor(_source.value, VideoFilterScope.SEARCH)
        if (trimmed != _keyword.value) {
            _searchFilters.value = emptyList()
        }
        _keyword.value = trimmed
        loadSearch(trimmed, page = 1, append = false)
    }

    fun setSearchFilter(group: String, option: String) {
        val query = _keyword.value.takeIf { it.isNotBlank() } ?: return
        if (searchSelection[group].orEmpty() == option) return
        searchSelection = if (option.isEmpty()) searchSelection - group else searchSelection + (group to option)
        store.setFilters(_source.value, searchSelection, VideoFilterScope.SEARCH)
        _searchFilters.value = _searchFilters.value.map {
            if (it.id == group) it.copy(selected = option) else it
        }
        loadCurrentSearch(query, page = 1, append = false)
    }

    fun setSearchScope(value: VideoSearchScope) {
        if (_searchScope.value == value) return
        _searchScope.value = value
        _keyword.value.takeIf { it.isNotBlank() }?.let { loadSearch(it, page = 1, append = false) }
    }

    fun openSourceSearch(value: VideoSource) {
        if (value !in sources || value == VideoSource.MISSAV) return
        cancelSearch()
        store.setSource(category, value)
        _source.value = value
        browseSelection = store.filtersFor(value)
        _browseFilters.value = emptyList()
        searchSelection = store.filtersFor(value, VideoFilterScope.SEARCH)
        _searchFilters.value = emptyList()
        _listState.value = VideoSourceListUiState.Loading
        _searchScope.value = VideoSearchScope.CURRENT
        loadList(page = 1, append = false, refresh = false)
        _keyword.value.takeIf { it.isNotBlank() }?.let { loadSearch(it, page = 1, append = false) }
    }

    fun retrySourceSearch(value: VideoSource) {
        val query = _keyword.value.takeIf { it.isNotBlank() } ?: return
        if (repository.getOrNull(value) == null) return
        aggregateJobs.remove(value)?.cancel()
        _aggregateSearchState.value = _aggregateSearchState.value + (value to VideoSourceListUiState.Loading)
        aggregateJobs[value] = viewModelScope.launch { loadAggregateSource(value, query) }
    }

    fun clearSearch() {
        cancelSearch()
        clearSearchState()
    }

    fun clearSearchHistory() {
        history.clear()
        _recent.value = emptyList()
    }

    fun loadMore(search: Boolean = false) {
        if (search && _searchScope.value == VideoSearchScope.ALL) return
        val state = if (search) _searchState.value else _listState.value
        val content = state as? VideoSourceListUiState.Content ?: return
        val next = content.nextPage ?: return
        if (content.more == LoadMoreState.Loading) return
        if (search) {
            loadSearch(_keyword.value, next, append = true)
        } else {
            loadList(next, append = true, refresh = false)
        }
    }

    private fun clearSearchState() {
        _keyword.value = ""
        _searchState.value = VideoSourceListUiState.Empty
        _searchFilters.value = emptyList()
        _aggregateSearchState.value = emptyMap()
        _searchScope.value = VideoSearchScope.CURRENT
    }

    private fun cancelSearch() {
        searchJob?.cancel()
        aggregateJobs.values.forEach { it.cancel() }
        aggregateJobs.clear()
    }

    private fun loadList(page: Int, append: Boolean, refresh: Boolean) {
        val currentSource = _source.value
        val api = repository.getOrNull(currentSource) ?: return
        listJob?.cancel()
        val previous = _listState.value as? VideoSourceListUiState.Content
        if (append && previous != null) {
            _listState.value = previous.copy(more = LoadMoreState.Loading)
        }
        if (refresh) _refreshing.value = true
        val selection = browseSelection
        listJob = viewModelScope.launch {
            runCatching {
                api.getVideos(page = page, filters = selection)
            }.onSuccess { result ->
                _refreshing.value = false
                if (!append) _browseFilters.value = result.filterGroups
                _listState.value = result.toState(previous, append, keepPreviousOnEmpty = refresh)
            }.onFailure { error ->
                _refreshing.value = false
                if (error is CancellationException) throw error
                _listState.value = if (previous != null) {
                    previous.copy(more = if (append) LoadMoreState.Failed else LoadMoreState.Idle)
                } else {
                    VideoSourceListUiState.Error(error.toUiMessage())
                }
            }
        }
    }

    private fun loadSearch(query: String, page: Int, append: Boolean) {
        cancelSearch()
        val searchable = sources.filter { it.supportsSearch && repository.getOrNull(it) != null }
        if (_searchScope.value == VideoSearchScope.ALL && searchable.size > 1) {
            _aggregateSearchState.value = searchable.associateWith { VideoSourceListUiState.Loading }
            searchable.forEach { src ->
                aggregateJobs[src] = viewModelScope.launch { loadAggregateSource(src, query) }
            }
            return
        }
        loadCurrentSearch(query, page, append)
    }

    private fun loadCurrentSearch(query: String, page: Int, append: Boolean) {
        val api = repository.getOrNull(_source.value) ?: return
        val previous = _searchState.value as? VideoSourceListUiState.Content
        _searchState.value = if (append && previous != null) {
            previous.copy(more = LoadMoreState.Loading)
        } else {
            VideoSourceListUiState.Loading
        }
        val selection = searchSelection
        searchJob = viewModelScope.launch {
            runCatching {
                api.search(query, page, selection)
            }.onSuccess { result ->
                recordSearch(query)
                if (!append) _searchFilters.value = result.filterGroups
                _searchState.value = result.toState(previous, append, keepPreviousOnEmpty = false)
            }.onFailure { error ->
                if (error is CancellationException) throw error
                _searchState.value = if (append && previous != null) {
                    previous.copy(more = LoadMoreState.Failed)
                } else {
                    VideoSourceListUiState.Error(error.toUiMessage())
                }
            }
        }
    }

    private suspend fun loadAggregateSource(src: VideoSource, query: String) {
        val api = repository.getOrNull(src) ?: return
        runCatching { api.search(query, 1) }
            .onSuccess { page ->
                recordSearch(query)
                _aggregateSearchState.value = _aggregateSearchState.value +
                    (src to page.toState(previous = null, append = false, keepPreviousOnEmpty = false))
            }
            .onFailure { error ->
                if (error is CancellationException) throw error
                _aggregateSearchState.value = _aggregateSearchState.value +
                    (src to VideoSourceListUiState.Error(error.toUiMessage()))
            }
    }

    private fun recordSearch(query: String) {
        history.record(query)
        _recent.value = history.recent()
    }

    private fun VideoSourcePage.toState(
        previous: VideoSourceListUiState.Content?,
        append: Boolean,
        keepPreviousOnEmpty: Boolean,
    ): VideoSourceListUiState {
        val merged = if (append && previous != null) {
            (previous.items + items).distinctBy { it.id }
        } else {
            items
        }
        return when {
            merged.isNotEmpty() -> VideoSourceListUiState.Content(
                items = merged,
                nextPage = nextPage,
                cardAspect = cardAspect,
            )
            keepPreviousOnEmpty && previous != null -> previous
            else -> VideoSourceListUiState.Empty
        }
    }
}
