package app.missu.ui.comics

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.data.comic.ComicImage
import app.missu.data.comic.ComicRepository
import app.missu.data.comic.ComicSource
import app.missu.data.store.ComicPreferencesStore
import app.missu.ui.common.UiMessage
import app.missu.ui.common.toUiMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

sealed interface ComicDetailUiState {
    data object Loading : ComicDetailUiState
    data class Error(val message: UiMessage) : ComicDetailUiState
    data class Content(val detail: ComicDetail) : ComicDetailUiState
}

class ComicDetailViewModel(
    private val repository: ComicRepository,
    private val source: ComicSource,
    private val id: String,
    private val preferences: ComicPreferencesStore,
) : ViewModel() {
    private val _state = MutableStateFlow<ComicDetailUiState>(ComicDetailUiState.Loading)
    val state: StateFlow<ComicDetailUiState> = _state.asStateFlow()

    private val _chapterDescending = MutableStateFlow(preferences.chapterDescending())
    val chapterDescending: StateFlow<Boolean> = _chapterDescending.asStateFlow()

    fun toggleChapterOrder() {
        val value = !_chapterDescending.value
        preferences.setChapterDescending(value)
        _chapterDescending.value = value
    }

    fun loadIfNeeded() {
        if (_state.value !is ComicDetailUiState.Loading) return
        load()
    }

    fun load() {
        _state.value = ComicDetailUiState.Loading
        viewModelScope.launch {
            _state.value = try {
                ComicDetailUiState.Content(repository[source].getDetail(id))
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                ComicDetailUiState.Error(error.toUiMessage())
            }
        }
    }
}

sealed interface ComicReaderUiState {
    data object Loading : ComicReaderUiState
    data class Error(val message: UiMessage) : ComicReaderUiState
    data class Content(
        val detail: ComicDetail,
        val chapter: ComicChapter,
        val pages: List<ComicImage>,
        val previousChapter: ComicChapter?,
        val nextChapter: ComicChapter?,
        val initialPage: Int,
        val switchTarget: ComicChapter? = null,
        val switchError: UiMessage? = null,
    ) : ComicReaderUiState
}

class ComicReaderViewModel(
    private val repository: ComicRepository,
    private val source: ComicSource,
    private val mangaId: String,
    private val initialChapterId: String,
    private val initialChapterTitle: String,
    private val initialPage: Int,
) : ViewModel() {
    private val _state = MutableStateFlow<ComicReaderUiState>(ComicReaderUiState.Loading)
    val state: StateFlow<ComicReaderUiState> = _state.asStateFlow()
    private var detail: ComicDetail? = null
    private var currentChapterId = initialChapterId
    private var prefetchJob: Job? = null
    /** 章节图集列表内存缓存（最多 6 话），配合静默预拉取实现下一话秒切。 */
    private val chapterCache = object : LinkedHashMap<String, List<ComicImage>>(8, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, List<ComicImage>>?): Boolean =
            size > 6
    }

    fun loadIfNeeded() {
        if (_state.value !is ComicReaderUiState.Loading) return
        load()
    }

    fun load() {
        _state.value = ComicReaderUiState.Loading
        viewModelScope.launch {
            _state.value = try {
                loadContent(currentChapterId, initialPage)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                ComicReaderUiState.Error(error.toUiMessage())
            }
        }
    }

    fun openChapter(chapter: ComicChapter) {
        val current = _state.value as? ComicReaderUiState.Content ?: return
        if (current.switchTarget != null && current.switchError == null) return
        val cached = synchronized(chapterCache) { chapterCache[chapter.id] }
        if (cached != null) {
            currentChapterId = chapter.id
            val nextState = contentState(current.detail, chapter, cached, initialPage = 0)
            _state.value = nextState
            schedulePrefetchNext(nextState.nextChapter)
            return
        }
        _state.value = current.copy(switchTarget = chapter, switchError = null)
        viewModelScope.launch {
            _state.value = try {
                val pages = repository[source].getChapterPages(mangaId, chapter.id)
                synchronized(chapterCache) { chapterCache[chapter.id] = pages }
                currentChapterId = chapter.id
                contentState(current.detail, chapter, pages, initialPage = 0).also {
                    schedulePrefetchNext(it.nextChapter)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                current.copy(switchTarget = chapter, switchError = error.toUiMessage())
            }
        }
    }

    private fun schedulePrefetchNext(nextChapter: ComicChapter?) {
        prefetchJob?.cancel()
        if (nextChapter == null || nextChapter.id.isEmpty()) return
        val alreadyCached = synchronized(chapterCache) { chapterCache.containsKey(nextChapter.id) }
        if (alreadyCached) return
        prefetchJob = viewModelScope.launch {
            runCatching {
                val pages = repository[source].getChapterPages(mangaId, nextChapter.id)
                synchronized(chapterCache) { chapterCache[nextChapter.id] = pages }
            }
        }
    }

    override fun onCleared() {
        prefetchJob?.cancel()
        super.onCleared()
    }

    private suspend fun loadContent(chapterId: String, initialPage: Int): ComicReaderUiState.Content =
        coroutineScope {
            val detailRequest = async {
                detail ?: repository[source].getDetail(mangaId).also { detail = it }
            }
            val pagesRequest = if (chapterId.isNotEmpty()) {
                async { repository[source].getChapterPages(mangaId, chapterId) }
            } else {
                null
            }
            val loadedDetail = detailRequest.await()
            val chapter = if (chapterId.isEmpty()) {
                loadedDetail.chapters.firstOrNull()
            } else {
                loadedDetail.chapters.firstOrNull { it.id == chapterId }
                    ?: ComicChapter(chapterId, initialChapterTitle)
            }
            val pages = when {
                chapter == null -> emptyList()
                pagesRequest != null -> pagesRequest.await()
                else -> repository[source].getChapterPages(mangaId, chapter.id)
            }
            currentChapterId = chapter?.id.orEmpty()
            if (chapter != null && chapter.id.isNotEmpty()) {
                synchronized(chapterCache) { chapterCache[chapter.id] = pages }
            }
            contentState(
                loadedDetail,
                chapter ?: ComicChapter(id = "", title = loadedDetail.title),
                pages,
                initialPage,
            ).also {
                schedulePrefetchNext(it.nextChapter)
            }
        }

    private fun contentState(
        detail: ComicDetail,
        chapter: ComicChapter,
        pages: List<ComicImage>,
        initialPage: Int,
    ): ComicReaderUiState.Content {
        val index = detail.chapters.indexOfFirst { it.id == chapter.id }
        return ComicReaderUiState.Content(
            detail = detail,
            chapter = chapter,
            pages = pages,
            previousChapter = detail.chapters.getOrNull(index - 1).takeIf { index > 0 },
            nextChapter = detail.chapters.getOrNull(index + 1).takeIf { index >= 0 },
            initialPage = initialPage,
        )
    }
}
