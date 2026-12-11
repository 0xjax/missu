package app.missu.ui.novels

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.novel.EnglishWordTranslator
import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelContent
import app.missu.data.novel.NovelDetail
import app.missu.data.novel.NovelRepository
import app.missu.data.novel.NovelSource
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

sealed interface NovelDetailUiState {
    data object Loading : NovelDetailUiState
    data class Error(val message: UiMessage) : NovelDetailUiState
    data class Content(val detail: NovelDetail) : NovelDetailUiState
}

class NovelDetailViewModel(
    private val repository: NovelRepository,
    private val source: NovelSource,
    private val id: String,
) : ViewModel() {
    private val _state = MutableStateFlow<NovelDetailUiState>(NovelDetailUiState.Loading)
    val state: StateFlow<NovelDetailUiState> = _state.asStateFlow()

    fun loadIfNeeded() {
        if (_state.value !is NovelDetailUiState.Loading) return
        load()
    }

    fun load() {
        _state.value = NovelDetailUiState.Loading
        viewModelScope.launch {
            _state.value = try {
                NovelDetailUiState.Content(repository[source].getDetail(id))
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                NovelDetailUiState.Error(error.toUiMessage())
            }
        }
    }
}

sealed interface NovelReaderUiState {
    data object Loading : NovelReaderUiState
    data class Error(val message: UiMessage) : NovelReaderUiState
    data class Content(
        val detail: NovelDetail,
        val chapter: NovelChapter,
        val content: NovelContent,
        val previousChapter: NovelChapter?,
        val nextChapter: NovelChapter?,
        val initialParagraph: Int,
        val startAtEnd: Boolean = false,
        val switchTarget: NovelChapter? = null,
        val switchError: UiMessage? = null,
    ) : NovelReaderUiState
}

sealed interface WordLookupUiState {
    val word: String

    data class DownloadRequired(override val word: String) : WordLookupUiState
    data class Loading(override val word: String, val downloading: Boolean = false) : WordLookupUiState
    data class Content(override val word: String, val translation: String) : WordLookupUiState
    data class Error(
        override val word: String,
        val message: UiMessage,
        val downloading: Boolean = false,
    ) : WordLookupUiState
}

class NovelReaderViewModel(
    private val repository: NovelRepository,
    private val source: NovelSource,
    private val novelId: String,
    private val initialChapterId: String,
    private val initialChapterTitle: String,
    private val initialParagraph: Int,
    private val wordTranslator: EnglishWordTranslator,
) : ViewModel() {
    private val _state = MutableStateFlow<NovelReaderUiState>(NovelReaderUiState.Loading)
    val state: StateFlow<NovelReaderUiState> = _state.asStateFlow()
    private val _wordLookup = MutableStateFlow<WordLookupUiState?>(null)
    val wordLookup: StateFlow<WordLookupUiState?> = _wordLookup.asStateFlow()
    private var wordLookupJob: Job? = null
    private var prefetchJob: Job? = null
    private var detail: NovelDetail? = null
    private var currentChapterId = initialChapterId
    /** 章节正文内存缓存（按访问顺序保留最近 8 章），实现前后章与预加载秒切。 */
    private val chapterCache = object : LinkedHashMap<String, NovelContent>(12, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, NovelContent>?): Boolean =
            size > 8
    }

    fun loadIfNeeded() {
        if (_state.value !is NovelReaderUiState.Loading) return
        load()
    }

    fun lookupWord(word: String) {
        val value = word.trim()
        if (value.isEmpty()) return
        wordLookupJob?.cancel()
        _wordLookup.value = WordLookupUiState.Loading(value)
        wordLookupJob = viewModelScope.launch {
            try {
                if (wordTranslator.isReady()) {
                    translateWord(value)
                } else {
                    _wordLookup.value = WordLookupUiState.DownloadRequired(value)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                _wordLookup.value = WordLookupUiState.Error(value, error.toUiMessage())
            }
        }
    }

    fun downloadWordTranslationModels() {
        val word = _wordLookup.value?.word ?: return
        wordLookupJob?.cancel()
        _wordLookup.value = WordLookupUiState.Loading(word, downloading = true)
        wordLookupJob = viewModelScope.launch {
            var downloading = true
            try {
                wordTranslator.downloadModels()
                downloading = false
                translateWord(word)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                _wordLookup.value = WordLookupUiState.Error(word, error.toUiMessage(), downloading)
            }
        }
    }

    fun retryWordLookup() {
        val current = _wordLookup.value as? WordLookupUiState.Error ?: return
        if (current.downloading) downloadWordTranslationModels() else lookupWord(current.word)
    }

    fun dismissWordLookup() {
        wordLookupJob?.cancel()
        _wordLookup.value = null
    }

    private suspend fun translateWord(word: String) {
        val translation = wordTranslator.translate(word).trim()
        _wordLookup.value = if (translation.isEmpty()) {
            WordLookupUiState.Error(word, UiMessage.Unknown)
        } else {
            WordLookupUiState.Content(word, translation)
        }
    }

    fun load() {
        dismissWordLookup()
        _state.value = NovelReaderUiState.Loading
        viewModelScope.launch {
            _state.value = try {
                loadContent(currentChapterId, initialParagraph)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                NovelReaderUiState.Error(error.toUiMessage())
            }
        }
    }

    fun openChapter(chapter: NovelChapter, startAtEnd: Boolean = false) {
        dismissWordLookup()
        val current = _state.value as? NovelReaderUiState.Content ?: return
        if (current.switchTarget != null && current.switchError == null) return
        val cached = synchronized(chapterCache) { chapterCache[chapter.id] }
        if (cached != null) {
            currentChapterId = chapter.id
            val nextState = contentState(
                current.detail,
                chapter,
                cached,
                initialParagraph = if (startAtEnd) cached.paragraphs.lastIndex.coerceAtLeast(0) else 0,
                startAtEnd = startAtEnd,
            )
            _state.value = nextState
            schedulePrefetchNext(nextState.nextChapter)
            return
        }
        _state.value = current.copy(switchTarget = chapter, switchError = null)
        viewModelScope.launch {
            _state.value = try {
                val content = repository[source].getChapter(novelId, chapter.id)
                synchronized(chapterCache) { chapterCache[chapter.id] = content }
                currentChapterId = chapter.id
                contentState(
                    current.detail,
                    chapter,
                    content,
                    initialParagraph = if (startAtEnd) content.paragraphs.lastIndex.coerceAtLeast(0) else 0,
                    startAtEnd = startAtEnd,
                ).also {
                    schedulePrefetchNext(it.nextChapter)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                current.copy(switchTarget = chapter, switchError = error.toUiMessage())
            }
        }
    }

    private fun schedulePrefetchNext(nextChapter: NovelChapter?) {
        prefetchJob?.cancel()
        if (nextChapter == null || nextChapter.id.isEmpty()) return
        val alreadyCached = synchronized(chapterCache) { chapterCache.containsKey(nextChapter.id) }
        if (alreadyCached) return
        prefetchJob = viewModelScope.launch {
            runCatching {
                val content = repository[source].getChapter(novelId, nextChapter.id)
                synchronized(chapterCache) { chapterCache[nextChapter.id] = content }
            }
        }
    }

    private suspend fun loadContent(chapterId: String, paragraph: Int): NovelReaderUiState.Content = coroutineScope {
        val detailRequest = async { detail ?: repository[source].getDetail(novelId).also { detail = it } }
        val contentRequest = if (chapterId.isNotEmpty()) {
            async { repository[source].getChapter(novelId, chapterId) }
        } else {
            null
        }
        val loadedDetail = detailRequest.await()
        val chapter = if (chapterId.isEmpty()) {
            loadedDetail.chapters.firstOrNull()
        } else {
            loadedDetail.chapters.firstOrNull { it.id == chapterId }
                ?: NovelChapter(chapterId, initialChapterTitle)
        }
        val content = when {
            chapter == null -> NovelContent(loadedDetail.title, emptyList())
            contentRequest != null -> contentRequest.await()
            else -> repository[source].getChapter(novelId, chapter.id)
        }
        currentChapterId = chapter?.id.orEmpty()
        if (chapter != null && chapter.id.isNotEmpty()) {
            synchronized(chapterCache) { chapterCache[chapter.id] = content }
        }
        return@coroutineScope contentState(
            loadedDetail,
            chapter ?: NovelChapter("", loadedDetail.title),
            content,
            paragraph,
        ).also {
            schedulePrefetchNext(it.nextChapter)
        }
    }

    override fun onCleared() {
        prefetchJob?.cancel()
        wordTranslator.close()
        super.onCleared()
    }

    private fun contentState(
        detail: NovelDetail,
        chapter: NovelChapter,
        content: NovelContent,
        initialParagraph: Int,
        startAtEnd: Boolean = false,
    ): NovelReaderUiState.Content {
        val index = detail.chapters.indexOfFirst { it.id == chapter.id }
        return NovelReaderUiState.Content(
            detail = detail,
            chapter = chapter,
            content = content,
            previousChapter = detail.chapters.getOrNull(index - 1).takeIf { index > 0 },
            nextChapter = detail.chapters.getOrNull(index + 1).takeIf { index >= 0 },
            initialParagraph = initialParagraph,
            startAtEnd = startAtEnd,
        )
    }
}
