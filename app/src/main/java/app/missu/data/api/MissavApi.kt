package app.missu.data.api

import app.missu.data.model.AccountUser
import app.missu.data.model.DirectoryList
import app.missu.data.model.HomeSection
import app.missu.data.model.NavGroup
import app.missu.data.model.PlaylistDetail
import app.missu.data.model.PlaylistSummary
import app.missu.data.model.VideoDetail
import app.missu.data.model.VideoList
import app.missu.data.model.VideoPlaylist

/** 「修改片单」页当前值（由 Go 核心引擎解析表单并返回）。 */
data class PlaylistEditForm(
    val name: String,
    val description: String,
    val isPublic: Boolean,
)

/**
 * MissAV 站点接口契约。实现由 `app.missu.data.go.GoMissavApi` 统一转发至本地 Go 核心引擎。
 */
interface MissavApi {
    suspend fun getHome(): List<HomeSection>

    suspend fun getNavGroups(): List<NavGroup>

    suspend fun getVideoDetail(id: String): VideoDetail

    suspend fun isSaved(internalId: String): Boolean

    suspend fun setSaved(internalId: String, saved: Boolean)

    suspend fun login(email: String, password: String): AccountUser

    suspend fun checkSession(): Boolean

    suspend fun logout()

    suspend fun getVideoPlaylists(dvdId: String): List<VideoPlaylist>

    suspend fun setPlaylistMembership(dvdId: String, key: String, added: Boolean)

    suspend fun removePlaylistItem(playlistId: String, dvdId: String)

    suspend fun reloginWithRemembered(): Boolean

    suspend fun createPlaylist(name: String, isPublic: Boolean = false, description: String? = null)

    suspend fun getPlaylistEdit(id: String): PlaylistEditForm

    suspend fun updatePlaylist(id: String, name: String, description: String, isPublic: Boolean)

    suspend fun deletePlaylist(id: String)

    suspend fun getPlaylists(): List<PlaylistSummary>

    suspend fun getPlaylistDetail(id: String): PlaylistDetail

    suspend fun getDirectory(kind: String, page: Int = 1, sort: String? = null): DirectoryList

    suspend fun getActressRanking(page: Int = 1): DirectoryList

    suspend fun getActresses(
        page: Int = 1,
        sort: String? = null,
        filters: Map<String, String> = emptyMap(),
    ): DirectoryList

    suspend fun getVideos(
        path: String,
        page: Int = 1,
        sort: VideoListOptions.Sort? = null,
        filter: VideoListOptions.Filter? = null,
    ): VideoList

    suspend fun getSaved(page: Int = 1): VideoList

    suspend fun searchVideos(
        keyword: String,
        page: Int = 1,
        sort: VideoListOptions.Sort? = null,
        filter: VideoListOptions.Filter? = null,
    ): VideoList
}
