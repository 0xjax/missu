package app.missu.data.store

import android.content.Context
import app.missu.data.novel.NovelSource

class NovelSourceStore(context: Context) {
    private val preferences = context.applicationContext.getSharedPreferences("novels", Context.MODE_PRIVATE)

    fun source(): NovelSource = NovelSource.fromId(preferences.getString(KEY_SOURCE, null).orEmpty())

    fun setSource(source: NovelSource) {
        preferences.edit().putString(KEY_SOURCE, source.id).apply()
    }

    private companion object {
        const val KEY_SOURCE = "source"
    }
}
