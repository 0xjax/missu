package app.missu.data.store

import android.content.Context
import app.missu.data.sync.SyncMetaStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class LiteratureStore(context: Context) {
    private val appContext = context.applicationContext
    private val preferences = appContext.getSharedPreferences("literature", Context.MODE_PRIVATE)
    private val _favorites = MutableStateFlow(loadFavorites())
    val favorites: StateFlow<Set<String>> = _favorites.asStateFlow()

    fun toggleFavorite(id: String) {
        val current = _favorites.value
        val added = id !in current
        val updated = if (added) current + id else current - id
        preferences.edit().putStringSet(KEY_FAVORITES, updated).apply()
        _favorites.value = updated
        if (added) {
            SyncMetaStore.recordLiteratureFavoriteTime(appContext, id)
        } else {
            SyncMetaStore.removeLiteratureFavoriteTime(appContext, id)
            SyncMetaStore.recordTombstone(appContext, "lfav:$id")
        }
    }

    private fun loadFavorites(): Set<String> =
        preferences.getStringSet(KEY_FAVORITES, emptySet()).orEmpty().toSet()

    private companion object {
        const val KEY_FAVORITES = "favorites"
    }
}
