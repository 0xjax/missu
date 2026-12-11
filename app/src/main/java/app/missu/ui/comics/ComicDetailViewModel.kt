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
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

sealed interface ComicDetailUiState {
    data object Loading : ComicDetailUiState
    data class Error(val message: UiMessage) : ComicDetailUiState
    data class Content(
        val detail: ComicDetail,
        val chaptersLoading: Boolean = false,
    ) : ComicDetailUiState
}

class ComicDetailViewModel(
    private val repository: ComicRepository,
    private val source: ComicSource,
    private val id: String,
    private val preferences: ComicPreferencesStore,
) : ViewModel() {
    private val _state = MutableStateFlow<ComicDetailUiState>(ComicDetailUiState.Loading)
    val state: StateFlow<ComicDetailUiState> = _state.asStateFlow()
    private var loadJob: Job? = null

    private val _chapterDescending = MutableStateFlow(preferences.chapterDescending())
    val chapterDescending: StateFlow<Boolean> = _chapterDescending.asStateFlow()

    fun toggleChapterOrder() {
        val value = !_chapterDescending.value
        preferences.setChapterDescending(value)
        _chapterDescending.value = value
    }

    fun loadIfNeeded() {
        if (_state.value !is ComicDetailUiState.Loading || loadJob?.isActive == true) return
        load(forceRefresh = false)
    }

    fun load(forceRefresh: Boolean = true) {
        if (!forceRefresh) {
            val cached = repository.cachedDetail(source, id)
            if (cached != null) {
                _state.value = ComicDetailUiState.Content(cached, chaptersLoading = false)
                return
            }
        }
        loadJob?.cancel()
        _state.value = ComicDetailUiState.Loading
        loadJob = viewModelScope.launch {
            if (forceRefresh) repository.invalidateDetail(source, id)
            var latest: ComicDetail? = null
            try {
                repository[source].observeDetail(id).collect { detail ->
                    latest = detail
                    _state.value = ComicDetailUiState.Content(detail, chaptersLoading = true)
                }
                val finished = latest
                if (finished != null) {
                    repository.cacheDetail(source, finished)
                    _state.value = ComicDetailUiState.Content(finished, chaptersLoading = false)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                val partial = latest
                _state.value = if (partial != null) {
                    // 首批章节与封面已呈现时，后续分页偶发失败不清空已加载内容。
                    ComicDetailUiState.Content(partial, chaptersLoading = false)
                } else {
                    ComicDetailUiState.Error(error.toUiMessage())
                }
            }
        }
    }

    override fun onCleared() {
        loadJob?.cancel()
        super.onCleared()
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
    private var detailSyncJob: Job? = null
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
        detailSyncJob?.cancel()
        super.onCleared()
    }

    private suspend fun loadContent(chapterId: String, initialPage: Int): ComicReaderUiState.Content {
        val cached = detail ?: repository.cachedDetail(source, mangaId)?.also { detail = it }
        if (cached != null) {
            val chapter = if (chapterId.isEmpty()) {
                cached.chapters.firstOrNull()
            } else {
                cached.chapters.firstOrNull { it.id == chapterId }
                    ?: ComicChapter(chapterId, initialChapterTitle)
            }
            val pages = if (chapter == null) {
                emptyList()
            } else {
                repository[source].getChapterPages(mangaId, chapter.id)
            }
            currentChapterId = chapter?.id.orEmpty()
            if (chapter != null && chapter.id.isNotEmpty()) {
                synchronized(chapterCache) { chapterCache[chapter.id] = pages }
            }
            return contentState(
                cached,
                chapter ?: ComicChapter(id = "", title = cached.title),
                pages,
                initialPage,
            ).also {
                schedulePrefetchNext(it.nextChapter)
            }
        }

        // 未命中详情缓存且已知章节 ID 时（如从历史直达或详情目录尚未拉完）：先立即加载当前话画面，
        // 目录与上下话切换在后台异步补齐，避免 Comix 等大章节源阻塞首屏出图。
        if (chapterId.isNotEmpty()) {
            val pages = repository[source].getChapterPages(mangaId, chapterId)
            val chapter = ComicChapter(chapterId, initialChapterTitle)
            currentChapterId = chapter.id
            synchronized(chapterCache) { chapterCache[chapter.id] = pages }
            scheduleDetailSync()
            return contentState(
                detail = ComicDetail(id = mangaId, title = ""),
                chapter = chapter,
                pages = pages,
                initialPage = initialPage,
            )
        }

        val firstDetail = repository[source].observeDetail(mangaId).first()
        detail = firstDetail
        val chapter = firstDetail.chapters.firstOrNull()
        val pages = if (chapter == null) {
            emptyList()
        } else {
            repository[source].getChapterPages(mangaId, chapter.id)
        }
        currentChapterId = chapter?.id.orEmpty()
        if (chapter != null && chapter.id.isNotEmpty()) {
            synchronized(chapterCache) { chapterCache[chapter.id] = pages }
        }
        scheduleDetailSync()
        return contentState(
            firstDetail,
            chapter ?: ComicChapter(id = "", title = firstDetail.title),
            pages,
            initialPage,
        ).also {
            schedulePrefetchNext(it.nextChapter)
        }
    }

    private fun scheduleDetailSync() {
        if (detailSyncJob?.isActive == true) return
        detailSyncJob = viewModelScope.launch {
            var latest: ComicDetail? = null
            runCatching {
                repository[source].observeDetail(mangaId).collect { loaded ->
                    latest = loaded
                    detail = loaded
                    applySyncedDetail(loaded)
                }
                latest?.let { repository.cacheDetail(source, it) }
            }
        }
    }

    private fun applySyncedDetail(loaded: ComicDetail) {
        val current = _state.value as? ComicReaderUiState.Content ?: return
        val index = loaded.chapters.indexOfFirst { it.id == current.chapter.id }
        val resolvedChapter = if (index >= 0) loaded.chapters[index] else current.chapter
        val nextChapter = loaded.chapters.getOrNull(index + 1).takeIf { index >= 0 }
        _state.value = current.copy(
            detail = loaded,
            chapter = resolvedChapter,
            previousChapter = loaded.chapters.getOrNull(index - 1).takeIf { index > 0 },
            nextChapter = nextChapter,
        )
        if (nextChapter != null && current.nextChapter?.id != nextChapter.id) {
            schedulePrefetchNext(nextChapter)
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
