package app.missu.ui.novels

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelContent
import app.missu.data.novel.NovelDetail
import app.missu.data.novel.NovelRepository
import app.missu.data.novel.NovelSource
import app.missu.ui.common.UiMessage
import app.missu.ui.common.toUiMessage
import kotlinx.coroutines.CancellationException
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
        val switchTarget: NovelChapter? = null,
        val switchError: UiMessage? = null,
    ) : NovelReaderUiState
}

class NovelReaderViewModel(
    private val repository: NovelRepository,
    private val source: NovelSource,
    private val novelId: String,
    private val initialChapterId: String,
    private val initialChapterTitle: String,
    private val initialParagraph: Int,
) : ViewModel() {
    private val _state = MutableStateFlow<NovelReaderUiState>(NovelReaderUiState.Loading)
    val state: StateFlow<NovelReaderUiState> = _state.asStateFlow()
    private var detail: NovelDetail? = null
    private var currentChapterId = initialChapterId

    fun loadIfNeeded() {
        if (_state.value !is NovelReaderUiState.Loading) return
        load()
    }

    fun load() {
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

    fun openChapter(chapter: NovelChapter) {
        val current = _state.value as? NovelReaderUiState.Content ?: return
        if (current.switchTarget != null && current.switchError == null) return
        _state.value = current.copy(switchTarget = chapter, switchError = null)
        viewModelScope.launch {
            _state.value = try {
                val content = repository[source].getChapter(novelId, chapter.id)
                currentChapterId = chapter.id
                contentState(current.detail, chapter, content, initialParagraph = 0)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                current.copy(switchTarget = chapter, switchError = error.toUiMessage())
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
        contentState(
            loadedDetail,
            chapter ?: NovelChapter("", loadedDetail.title),
            content,
            paragraph,
        )
    }

    private fun contentState(
        detail: NovelDetail,
        chapter: NovelChapter,
        content: NovelContent,
        initialParagraph: Int,
    ): NovelReaderUiState.Content {
        val index = detail.chapters.indexOfFirst { it.id == chapter.id }
        return NovelReaderUiState.Content(
            detail = detail,
            chapter = chapter,
            content = content,
            previousChapter = detail.chapters.getOrNull(index - 1).takeIf { index > 0 },
            nextChapter = detail.chapters.getOrNull(index + 1).takeIf { index >= 0 },
            initialParagraph = initialParagraph,
        )
    }
}
