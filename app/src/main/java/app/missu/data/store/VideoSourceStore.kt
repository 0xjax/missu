package app.missu.data.store

import android.content.Context
import androidx.core.content.edit
import app.missu.data.video.VideoCategory
import app.missu.data.video.VideoSource

/** 按影片 L2 定位大类记住用户上次选中的 L3 内容源。 */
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

    private fun key(category: VideoCategory): String = "source_${category.id}"
}
