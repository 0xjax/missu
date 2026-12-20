package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoSource
import org.json.JSONObject

/** 按源持久化筛选口径的作用域：主浏览、标签二级页、关键词/发布方搜索各自成组，互不覆盖。 */
enum class VideoFilterScope {
    BROWSE,
    TAG,
    SEARCH,
}

/** 按影片 L2 定位大类记住上次选中的 L3 内容源，并按源与作用域记住上次筛选口径。 */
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

    fun filtersFor(
        source: VideoSource,
        scope: VideoFilterScope = VideoFilterScope.BROWSE,
    ): Map<String, String> {
        val raw = prefs.getString(filterKey(source, scope), null) ?: return emptyMap()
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

    fun setFilters(
        source: VideoSource,
        filters: Map<String, String>,
        scope: VideoFilterScope = VideoFilterScope.BROWSE,
    ) {
        if (filters.isEmpty()) {
            prefs.edit { remove(filterKey(source, scope)) }
            return
        }
        val json = JSONObject().apply {
            filters.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) put(k, v) }
        }
        prefs.edit { putString(filterKey(source, scope), json.toString()) }
    }

    private fun key(category: VideoCategory): String = "source_${category.id}"

    private fun filterKey(source: VideoSource, scope: VideoFilterScope): String = when (scope) {
        VideoFilterScope.BROWSE -> "filters_${source.id}"
        VideoFilterScope.TAG -> "filters_tag_${source.id}"
        VideoFilterScope.SEARCH -> "filters_search_${source.id}"
    }
}
