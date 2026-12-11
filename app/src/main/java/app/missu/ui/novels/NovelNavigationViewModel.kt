package app.missu.ui.novels

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.novel.NovelFeed
import app.missu.data.novel.NovelFilterGroup
import app.missu.data.novel.NovelListPage
import app.missu.data.novel.NovelRepository
import app.missu.data.novel.NovelSource
import app.missu.data.novel.NovelSummary
import app.missu.data.store.NovelSourceStore
import app.missu.data.store.SearchHistory
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.UiMessage
import app.missu.ui.common.toUiMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

sealed interface NovelListUiState {
    data object Loading : NovelListUiState
    data object Empty : NovelListUiState
    data class Error(val message: UiMessage) : NovelListUiState
    data class Content(
        val items: List<NovelSummary>,
        val nextPage: Int?,
        val more: LoadMoreState = LoadMoreState.Idle,
    ) : NovelListUiState
}

enum class NovelSearchScope {
    CURRENT,
    ALL,
}

class NovelNavigationViewModel(
    private val repository: NovelRepository,
    private val store: NovelSourceStore,
    private val history: SearchHistory,
) : ViewModel() {
    val sources: List<NovelSource> = repository.available.map { it.source }

    private val _source = MutableStateFlow(store.source())
    val source: StateFlow<NovelSource> = _source.asStateFlow()

    private val _feed = MutableStateFlow(NovelFeed.POPULAR)
    val feed: StateFlow<NovelFeed> = _feed.asStateFlow()

    private val _listState = MutableStateFlow<NovelListUiState>(NovelListUiState.Loading)
    val listState: StateFlow<NovelListUiState> = _listState.asStateFlow()

    private val _searchState = MutableStateFlow<NovelListUiState>(NovelListUiState.Empty)
    val searchState: StateFlow<NovelListUiState> = _searchState.asStateFlow()

    private val _aggregateSearchState = MutableStateFlow<Map<NovelSource, NovelListUiState>>(emptyMap())
    val aggregateSearchState: StateFlow<Map<NovelSource, NovelListUiState>> = _aggregateSearchState.asStateFlow()
    private val _searchScope = MutableStateFlow(NovelSearchScope.CURRENT)
    val searchScope: StateFlow<NovelSearchScope> = _searchScope.asStateFlow()

    private val _keyword = MutableStateFlow("")
    val keyword: StateFlow<String> = _keyword.asStateFlow()

    private val _recent = MutableStateFlow(history.recent())
    val recent: StateFlow<List<String>> = _recent.asStateFlow()

    private val _browseFilters = MutableStateFlow<List<NovelFilterGroup>>(emptyList())
    val browseFilters: StateFlow<List<NovelFilterGroup>> = _browseFilters.asStateFlow()
    private val _searchFilters = MutableStateFlow<List<NovelFilterGroup>>(emptyList())
    val searchFilters: StateFlow<List<NovelFilterGroup>> = _searchFilters.asStateFlow()
    private var browseSelection = emptyMap<String, String>()
    private var searchSelection = emptyMap<String, String>()

    private var listJob: Job? = null
    private var searchJob: Job? = null
    private val aggregateJobs = mutableMapOf<NovelSource, Job>()

    fun load() {
        if (_listState.value !is NovelListUiState.Loading) return
        loadList(1, append = false)
    }

    fun refresh() {
        if (_listState.value is NovelListUiState.Loading) return
        loadList(1, append = false)
    }

    fun setSource(value: NovelSource) {
        if (_source.value == value || value !in sources) return
        listJob?.cancel()
        cancelSearch()
        store.setSource(value)
        _source.value = value
        _feed.value = NovelFeed.POPULAR
        browseSelection = emptyMap()
        searchSelection = emptyMap()
        _browseFilters.value = emptyList()
        _searchFilters.value = emptyList()
        _listState.value = NovelListUiState.Loading
        clearSearchState()
        load()
    }

    fun setFeed(value: NovelFeed) {
        if (_feed.value == value || !_source.value.supportsFeeds) return
        _feed.value = value
        browseSelection = emptyMap()
        _browseFilters.value = emptyList()
        _listState.value = NovelListUiState.Loading
        load()
    }

    fun setBrowseFilter(group: String, option: String) {
        if (browseSelection[group] == option) return
        browseSelection = browseSelection + (group to option)
        _browseFilters.value = _browseFilters.value.map {
            if (it.id == group) it.copy(selected = option) else it
        }
        _listState.value = NovelListUiState.Loading
        loadList(1, append = false)
    }

    fun setSearchFilter(group: String, option: String) {
        val query = _keyword.value
        if (query.isBlank()) return
        searchSelection = searchSelection + (group to option)
        _searchFilters.value = _searchFilters.value.map {
            if (it.id == group) it.copy(selected = option) else it
        }
        loadSearch(query, 1, append = false)
    }

    fun search(query: String) {
        val value = query.trim()
        if (value.isEmpty() || !_source.value.supportsSearch) return
        _keyword.value = value
        loadSearch(value, 1, append = false)
    }

    fun setSearchScope(value: NovelSearchScope) {
        if (_searchScope.value == value) return
        _searchScope.value = value
        _keyword.value.takeIf { it.isNotBlank() }?.let { loadSearch(it, 1, append = false) }
    }

    fun openSourceSearch(value: NovelSource) {
        if (value !in sources) return
        cancelSearch()
        store.setSource(value)
        _source.value = value
        _feed.value = NovelFeed.POPULAR
        browseSelection = emptyMap()
        searchSelection = emptyMap()
        _browseFilters.value = emptyList()
        _searchFilters.value = emptyList()
        _listState.value = NovelListUiState.Loading
        _searchScope.value = NovelSearchScope.CURRENT
        loadList(1, append = false)
        _keyword.value.takeIf { it.isNotBlank() }?.let { loadSearch(it, 1, append = false) }
    }

    fun retrySourceSearch(value: NovelSource) {
        val query = _keyword.value.takeIf { it.isNotBlank() } ?: return
        aggregateJobs.remove(value)?.cancel()
        _aggregateSearchState.value = _aggregateSearchState.value + (value to NovelListUiState.Loading)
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
        if (search && _searchScope.value == NovelSearchScope.ALL) return
        val state = if (search) _searchState.value else _listState.value
        val content = state as? NovelListUiState.Content ?: return
        val next = content.nextPage ?: return
        if (content.more == LoadMoreState.Loading) return
        if (search) loadSearch(_keyword.value, next, append = true) else loadList(next, append = true)
    }

    private fun clearSearchState() {
        _keyword.value = ""
        _searchState.value = NovelListUiState.Empty
        _aggregateSearchState.value = emptyMap()
        _searchScope.value = NovelSearchScope.CURRENT
    }

    private fun cancelSearch() {
        searchJob?.cancel()
        aggregateJobs.values.forEach { it.cancel() }
        aggregateJobs.clear()
    }

    private fun loadList(page: Int, append: Boolean) {
        listJob?.cancel()
        val previous = _listState.value as? NovelListUiState.Content
        if (append && previous != null) _listState.value = previous.copy(more = LoadMoreState.Loading)
        val source = _source.value
        val feed = _feed.value
        listJob = viewModelScope.launch {
            runCatching { repository[source].getNovels(feed, page, browseSelection) }
                .onSuccess { result ->
                    if (result.filterGroups.isNotEmpty() || !append) _browseFilters.value = result.filterGroups
                    _listState.value = result.toState(previous, append)
                }
                .onFailure { error ->
                    if (error is CancellationException) throw error
                    _listState.value = if (previous != null) {
                        previous.copy(more = if (append) LoadMoreState.Failed else LoadMoreState.Idle)
                    } else {
                        NovelListUiState.Error(error.toUiMessage())
                    }
                }
        }
    }

    private fun loadSearch(query: String, page: Int, append: Boolean) {
        cancelSearch()
        if (_searchScope.value == NovelSearchScope.ALL) {
            _aggregateSearchState.value = repository.available
                .filter { it.source.supportsSearch }
                .associate { it.source to NovelListUiState.Loading }
            repository.available.filter { it.source.supportsSearch }.forEach { api ->
                aggregateJobs[api.source] = viewModelScope.launch { loadAggregateSource(api.source, query) }
            }
            return
        }
        val previous = _searchState.value as? NovelListUiState.Content
        _searchState.value = if (append && previous != null) {
            previous.copy(more = LoadMoreState.Loading)
        } else {
            NovelListUiState.Loading
        }
        val source = _source.value
        searchJob = viewModelScope.launch {
            runCatching { repository[source].search(query, page, searchSelection) }
                .onSuccess { result ->
                    if (result.filterGroups.isNotEmpty() || !append) _searchFilters.value = result.filterGroups
                    recordSearch(query)
                    _searchState.value = result.toState(previous, append)
                }
                .onFailure { error ->
                    if (error is CancellationException) throw error
                    _searchState.value = if (append && previous != null) {
                        previous.copy(more = LoadMoreState.Failed)
                    } else {
                        NovelListUiState.Error(error.toUiMessage())
                    }
                }
        }
    }

    private suspend fun loadAggregateSource(source: NovelSource, query: String) {
        val result = runCatching { repository[source].search(query, 1) }
        result.onSuccess { page ->
            recordSearch(query)
            _aggregateSearchState.value = _aggregateSearchState.value +
                (source to page.toState(previous = null, append = false))
        }.onFailure { error ->
            if (error is CancellationException) throw error
            _aggregateSearchState.value = _aggregateSearchState.value +
                (source to NovelListUiState.Error(error.toUiMessage()))
        }
    }

    private fun recordSearch(query: String) {
        history.record(query)
        _recent.value = history.recent()
    }

    private fun NovelListPage.toState(previous: NovelListUiState.Content?, append: Boolean): NovelListUiState {
        val combined = if (append && previous != null) {
            (previous.items + items).distinctBy { it.id }
        } else {
            items
        }
        return if (combined.isEmpty()) NovelListUiState.Empty else NovelListUiState.Content(combined, nextPage)
    }
}
