package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.novel.NovelImage
import app.missu.data.novel.NovelSource
import app.missu.data.sync.SyncMetaStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject

data class NovelHistoryEntry(
    val source: NovelSource,
    val novelId: String,
    val title: String,
    val cover: NovelImage?,
    val chapterId: String,
    val chapterTitle: String,
    val paragraph: Int,
    val updatedAt: Long,
)

class NovelHistoryStore(context: Context) {
    private val appContext = context.applicationContext
    private val preferences = appContext.getSharedPreferences("missu:novel-history", Context.MODE_PRIVATE)
    private val _entries = MutableStateFlow(readAll())
    val entries: StateFlow<List<NovelHistoryEntry>> = _entries.asStateFlow()

    fun record(entry: NovelHistoryEntry) {
        val next = (listOf(entry) + _entries.value.filterNot {
            it.source == entry.source && it.novelId == entry.novelId
        }).sortedByDescending { it.updatedAt }.take(MAX_ENTRIES)
        write(next)
    }

    fun updatePosition(
        source: NovelSource,
        novelId: String,
        chapterId: String,
        chapterTitle: String,
        paragraph: Int,
    ) {
        val current = _entries.value.firstOrNull { it.source == source && it.novelId == novelId } ?: return
        record(
            current.copy(
                chapterId = chapterId,
                chapterTitle = chapterTitle,
                paragraph = paragraph.coerceAtLeast(0),
                updatedAt = System.currentTimeMillis(),
            ),
        )
    }

    fun clear() {
        val keys = _entries.value.map { "nhist:${it.source.id}:${it.novelId}" }
        preferences.edit { remove(KEY) }
        _entries.value = emptyList()
        SyncMetaStore.recordTombstones(appContext, keys)
    }

    private fun readAll(): List<NovelHistoryEntry> {
        val raw = preferences.getString(KEY, null) ?: return emptyList()
        return runCatching {
            val array = JSONArray(raw)
            (0 until array.length()).mapNotNull { index ->
                val json = array.optJSONObject(index) ?: return@mapNotNull null
                val source = NovelSource.fromIdOrNull(json.optString("source")) ?: return@mapNotNull null
                val novelId = json.optString("novelId").ifEmpty { return@mapNotNull null }
                val chapterId = json.optString("chapterId").ifEmpty { return@mapNotNull null }
                val coverUrl = json.optString("coverUrl").ifEmpty { null }
                NovelHistoryEntry(
                    source = source,
                    novelId = novelId,
                    title = json.optString("title"),
                    cover = coverUrl?.let {
                        NovelImage(it, json.optString("coverReferer").ifEmpty { null })
                    },
                    chapterId = chapterId,
                    chapterTitle = json.optString("chapterTitle"),
                    paragraph = json.optInt("paragraph"),
                    updatedAt = json.optLong("updatedAt"),
                )
            }
        }.getOrDefault(emptyList())
    }

    private fun write(entries: List<NovelHistoryEntry>) {
        val array = JSONArray()
        entries.forEach { entry ->
            array.put(
                JSONObject().apply {
                    put("source", entry.source.id)
                    put("novelId", entry.novelId)
                    put("title", entry.title)
                    put("coverUrl", entry.cover?.url.orEmpty())
                    put("coverReferer", entry.cover?.referer.orEmpty())
                    put("chapterId", entry.chapterId)
                    put("chapterTitle", entry.chapterTitle)
                    put("paragraph", entry.paragraph)
                    put("updatedAt", entry.updatedAt)
                },
            )
        }
        preferences.edit { putString(KEY, array.toString()) }
        _entries.value = entries
    }

    private companion object {
        const val KEY = "entries"
        const val MAX_ENTRIES = 200
    }
}
