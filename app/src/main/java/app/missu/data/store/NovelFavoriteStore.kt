package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.novel.NovelDetail
import app.missu.data.novel.NovelImage
import app.missu.data.novel.NovelSource
import app.missu.data.sync.SyncMetaStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject

data class NovelFavoriteEntry(
    val source: NovelSource,
    val novelId: String,
    val title: String,
    val cover: NovelImage?,
    val updatedAt: Long,
)

class NovelFavoriteStore(context: Context) {
    private val appContext = context.applicationContext
    private val preferences = appContext.getSharedPreferences("missu:novel-favorites", Context.MODE_PRIVATE)
    private val _entries = MutableStateFlow(readAll())
    val entries: StateFlow<List<NovelFavoriteEntry>> = _entries.asStateFlow()

    fun contains(source: NovelSource, novelId: String): Boolean =
        _entries.value.any { it.source == source && it.novelId == novelId }

    fun toggle(source: NovelSource, detail: NovelDetail) {
        if (contains(source, detail.id)) {
            write(_entries.value.filterNot { it.source == source && it.novelId == detail.id })
            SyncMetaStore.recordTombstone(appContext, "nfav:${source.id}:${detail.id}")
            return
        }
        val entry = NovelFavoriteEntry(
            source = source,
            novelId = detail.id,
            title = detail.title,
            cover = detail.cover,
            updatedAt = System.currentTimeMillis(),
        )
        write((listOf(entry) + _entries.value).take(MAX_ENTRIES))
    }

    private fun readAll(): List<NovelFavoriteEntry> {
        val raw = preferences.getString(KEY, null) ?: return emptyList()
        return runCatching {
            val array = JSONArray(raw)
            (0 until array.length()).mapNotNull { index ->
                val json = array.optJSONObject(index) ?: return@mapNotNull null
                val source = NovelSource.fromIdOrNull(json.optString("source")) ?: return@mapNotNull null
                val novelId = json.optString("novelId").ifEmpty { return@mapNotNull null }
                val coverUrl = json.optString("coverUrl").ifEmpty { null }
                NovelFavoriteEntry(
                    source = source,
                    novelId = novelId,
                    title = json.optString("title"),
                    cover = coverUrl?.let {
                        NovelImage(it, json.optString("coverReferer").ifEmpty { null })
                    },
                    updatedAt = json.optLong("updatedAt"),
                )
            }
        }.getOrDefault(emptyList())
    }

    private fun write(entries: List<NovelFavoriteEntry>) {
        val array = JSONArray()
        entries.forEach { entry ->
            array.put(
                JSONObject().apply {
                    put("source", entry.source.id)
                    put("novelId", entry.novelId)
                    put("title", entry.title)
                    put("coverUrl", entry.cover?.url.orEmpty())
                    put("coverReferer", entry.cover?.referer.orEmpty())
                    put("updatedAt", entry.updatedAt)
                },
            )
        }
        preferences.edit { putString(KEY, array.toString()) }
        _entries.value = entries
    }

    private companion object {
        const val KEY = "entries"
        const val MAX_ENTRIES = 500
    }
}
