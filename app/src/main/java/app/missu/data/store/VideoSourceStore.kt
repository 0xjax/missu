package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoSource
import org.json.JSONObject

/** 按影片 L2 定位大类记住上次选中的 L3 内容源，并按源记住上次浏览筛选口径。 */
class VideoSourceStore(context: Context) {
    private val prefs = context.getSharedPreferences("missu:video_sources", Context.MODE_PRIVATE)

    fun sourceFor(category: VideoCategory): VideoSource {
        val saved = prefs.getString(key(category), null)?.let(VideoSource::fromId)
        return if (saved != null && saved.category == category) {
            saved
        } else {
            VideoSource.defaultFor(category)
        }
    }

    fun setSource(category: VideoCategory, source: VideoSource) {
        if (source.category != category) return
        prefs.edit { putString(key(category), source.id) }
    }

    fun filtersFor(source: VideoSource): Map<String, String> {
        val raw = prefs.getString(filterKey(source), null) ?: return emptyMap()
        return runCatching {
            val json = JSONObject(raw)
            buildMap {
                val keys = json.keys()
                while (keys.hasNext()) {
                    val key = keys.next()
                    val value = json.optString(key)
                    if (key.isNotBlank() && value.isNotBlank()) put(key, value)
                }
            }
        }.getOrDefault(emptyMap())
    }

    fun setFilters(source: VideoSource, filters: Map<String, String>) {
        if (filters.isEmpty()) {
            prefs.edit { remove(filterKey(source)) }
            return
        }
        val json = JSONObject().apply {
            filters.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) put(k, v) }
        }
        prefs.edit { putString(filterKey(source), json.toString()) }
    }

    private fun key(category: VideoCategory): String = "source_${category.id}"

    private fun filterKey(source: VideoSource): String = "filters_${source.id}"
}
