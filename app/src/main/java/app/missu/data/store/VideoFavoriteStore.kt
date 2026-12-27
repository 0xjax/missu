package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.sync.SyncMetaStore
import app.missu.data.video.VideoSource
import app.missu.data.video.VideoSourceDetail
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject

data class VideoFavoriteEntry(
    val source: VideoSource,
    val videoId: String,
    val title: String,
    val coverUrl: String?,
    val coverReferer: String?,
    val duration: String?,
    val updatedAt: Long,
)

/**
 * 非 MissAV 多源影片的本地收藏（Hanime1、影视剧集、番剧动画、纪录与公开课）。
 *
 * NOTE: 按 `(source, videoId)` 唯一标识，不跨源合并；与 `NovelFavoriteStore` / `ComicFavoriteStore` 保持同构。
 */
class VideoFavoriteStore(context: Context) {
    private val appContext = context.applicationContext
    private val preferences = appContext.getSharedPreferences("missu:video-favorites", Context.MODE_PRIVATE)
    private val _entries = MutableStateFlow(readAll())
    val entries: StateFlow<List<VideoFavoriteEntry>> = _entries.asStateFlow()

    fun contains(source: VideoSource, videoId: String): Boolean =
        _entries.value.any { it.source == source && it.videoId == videoId }

    fun toggle(
        source: VideoSource,
        detail: VideoSourceDetail,
        fallbackCover: String? = null,
        duration: String? = null,
    ) {
        if (contains(source, detail.id)) {
            write(_entries.value.filterNot { it.source == source && it.videoId == detail.id })
            SyncMetaStore.recordTombstone(appContext, "vfav:${source.id}:${detail.id}")
            return
        }
        val entry = VideoFavoriteEntry(
            source = source,
            videoId = detail.id,
            title = detail.title,
            coverUrl = detail.coverUrl ?: fallbackCover,
            coverReferer = detail.coverReferer ?: source.baseUrl,
            duration = detail.duration ?: duration,
            updatedAt = System.currentTimeMillis(),
        )
        write((listOf(entry) + _entries.value).take(MAX_ENTRIES))
    }

    private fun readAll(): List<VideoFavoriteEntry> {
        val raw = preferences.getString(KEY, null) ?: return emptyList()
        return runCatching {
            val array = JSONArray(raw)
            (0 until array.length()).mapNotNull { index ->
                val json = array.optJSONObject(index) ?: return@mapNotNull null
                val source = VideoSource.fromId(json.optString("source")) ?: return@mapNotNull null
                val videoId = json.optString("videoId").ifEmpty { return@mapNotNull null }
                VideoFavoriteEntry(
                    source = source,
                    videoId = videoId,
                    title = json.optString("title"),
                    coverUrl = json.optString("coverUrl").ifEmpty { null },
                    coverReferer = json.optString("coverReferer").ifEmpty { null },
                    duration = json.optString("duration").ifEmpty { null },
                    updatedAt = json.optLong("updatedAt"),
                )
            }
        }.getOrDefault(emptyList())
    }

    private fun write(entries: List<VideoFavoriteEntry>) {
        val array = JSONArray()
        entries.forEach { entry ->
            array.put(
                JSONObject().apply {
                    put("source", entry.source.id)
                    put("videoId", entry.videoId)
                    put("title", entry.title)
                    put("coverUrl", entry.coverUrl.orEmpty())
                    put("coverReferer", entry.coverReferer.orEmpty())
                    put("duration", entry.duration.orEmpty())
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
