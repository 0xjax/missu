package app.missu.data.go

import app.missu.data.api.MissavApi
import app.missu.data.api.PlaylistEditForm
import app.missu.data.api.VideoListOptions
import app.missu.data.model.AccountUser
import app.missu.data.model.DetailInfoRow
import app.missu.data.model.DetailInfoValue
import app.missu.data.model.DirectoryItem
import app.missu.data.model.DirectoryList
import app.missu.data.model.HomeSection
import app.missu.data.model.NavGroup
import app.missu.data.model.NavItem
import app.missu.data.model.PlaylistDetail
import app.missu.data.model.PlaylistSummary
import app.missu.data.model.SeekPreviewSpec
import app.missu.data.model.VideoDetail
import app.missu.data.model.VideoList
import app.missu.data.model.VideoPlaylist
import app.missu.data.model.VideoSummary
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * 基于本地 Go 核心引擎（`/api/missav/` 路由）实现的 [MissavApi]。
 */
class GoMissavApi(
    private val core: GoCoreManager,
) : MissavApi {

    override suspend fun getHome(): List<HomeSection> =
        core.getJson(listOf("api", "missav", "home"))
            .asArrayOrEmpty()
            .mapNotNull { it.asObjectOrNull()?.toHomeSection() }

    override suspend fun getNavGroups(): List<NavGroup> =
        core.getJson(listOf("api", "missav", "nav"))
            .asArrayOrEmpty()
            .mapNotNull { it.asObjectOrNull()?.toNavGroup() }

    override suspend fun getVideoDetail(id: String): VideoDetail =
        core.getJson(listOf("api", "missav", "detail", id))
            .asObjectOrNull()
            ?.toVideoDetail()
            ?: VideoDetail(id = id, title = "", pageUrl = "/$id")

    override suspend fun isSaved(internalId: String): Boolean =
        core.getJson(listOf("api", "missav", "items", internalId, "saved"))
            .asObjectOrNull()
            ?.bool("saved") == true

    override suspend fun setSaved(internalId: String, saved: Boolean) {
        core.postJson(
            pathSegments = listOf("api", "missav", "items", internalId, "saved"),
            body = buildJsonObject { put("saved", saved) },
        )
    }

    override suspend fun login(email: String, password: String): AccountUser {
        val obj = core.postJson(
            pathSegments = listOf("api", "missav", "login"),
            body = buildJsonObject {
                put("email", email)
                put("password", password)
                put("remember", true)
            },
        ).asObjectOrNull()
        return AccountUser(
            email = obj?.str("email").orEmpty().ifBlank { email },
            username = obj?.strOrNull("username"),
        )
    }

    override suspend fun checkSession(): Boolean =
        core.getJson(listOf("api", "missav", "session"))
            .asObjectOrNull()
            ?.bool("authenticated") == true

    override suspend fun logout() {
        core.postJson(listOf("api", "missav", "logout"))
    }

    override suspend fun getVideoPlaylists(dvdId: String): List<VideoPlaylist> =
        core.getJson(listOf("api", "missav", "video-playlists", dvdId))
            .asArrayOrEmpty()
            .mapNotNull { element ->
                val obj = element.asObjectOrNull() ?: return@mapNotNull null
                VideoPlaylist(
                    key = obj.str("key"),
                    name = obj.str("name"),
                    added = obj.bool("added"),
                )
            }

    override suspend fun setPlaylistMembership(dvdId: String, key: String, added: Boolean) {
        core.postJson(
            pathSegments = listOf("api", "missav", "video-playlists", "membership"),
            body = buildJsonObject {
                put("dvdId", dvdId)
                put("key", key)
                put("added", added)
            },
        )
    }

    override suspend fun removePlaylistItem(playlistId: String, dvdId: String) {
        core.deleteJson(listOf("api", "missav", "playlists", playlistId, "items", dvdId))
    }

    override suspend fun reloginWithRemembered(): Boolean =
        core.postJson(listOf("api", "missav", "relogin"))
            .asObjectOrNull()
            ?.bool("authenticated") == true

    override suspend fun createPlaylist(name: String, isPublic: Boolean, description: String?) {
        core.postJson(
            pathSegments = listOf("api", "missav", "playlists"),
            body = buildJsonObject {
                put("name", name)
                put("isPublic", isPublic)
                if (description != null) put("description", description)
            },
        )
    }

    override suspend fun getPlaylistEdit(id: String): PlaylistEditForm {
        val obj = core.getJson(listOf("api", "missav", "playlists", id, "edit"))
            .asObjectOrNull()
            ?: throw IllegalStateException("Playlist edit form not found")
        return PlaylistEditForm(
            name = obj.str("name"),
            description = obj.str("description"),
            isPublic = obj.bool("public"),
        )
    }

    override suspend fun updatePlaylist(id: String, name: String, description: String, isPublic: Boolean) {
        core.putJson(
            pathSegments = listOf("api", "missav", "playlists", id),
            body = buildJsonObject {
                put("name", name)
                put("description", description)
                put("isPublic", isPublic)
            },
        )
    }

    override suspend fun deletePlaylist(id: String) {
        core.deleteJson(listOf("api", "missav", "playlists", id))
    }

    override suspend fun getPlaylists(): List<PlaylistSummary> =
        core.getJson(listOf("api", "missav", "playlists"))
            .asArrayOrEmpty()
            .mapNotNull { element ->
                val obj = element.asObjectOrNull() ?: return@mapNotNull null
                PlaylistSummary(
                    id = obj.str("id"),
                    path = obj.str("path"),
                    name = obj.str("name"),
                    visibility = obj.strOrNull("visibility"),
                    owner = obj.strOrNull("owner"),
                    updatedAt = obj.strOrNull("updatedAt"),
                )
            }

    override suspend fun getPlaylistDetail(id: String): PlaylistDetail {
        val obj = core.getJson(listOf("api", "missav", "playlists", id)).asObjectOrNull()
        return PlaylistDetail(
            name = obj?.str("name").orEmpty(),
            videos = obj?.arr("videos")?.mapNotNull { it.asObjectOrNull()?.toVideoSummary() }.orEmpty(),
        )
    }

    override suspend fun getDirectory(kind: String, page: Int, sort: String?): DirectoryList {
        val query = buildList {
            add("path" to kind)
            if (page > 1) add("page" to page.toString())
            if (!sort.isNullOrBlank()) add("sort" to sort)
        }
        return core.getJson(listOf("api", "missav", "directory"), query)
            .asObjectOrNull()
            ?.toDirectoryList()
            ?: DirectoryList(emptyList())
    }

    override suspend fun getActressRanking(page: Int): DirectoryList {
        val query = if (page > 1) listOf("page" to page.toString()) else emptyList()
        return core.getJson(listOf("api", "missav", "actresses", "ranking"), query)
            .asObjectOrNull()
            ?.toDirectoryList()
            ?: DirectoryList(emptyList())
    }

    override suspend fun getActresses(
        page: Int,
        sort: String?,
        filters: Map<String, String>,
    ): DirectoryList {
        val query = buildList {
            if (page > 1) add("page" to page.toString())
            if (!sort.isNullOrBlank()) add("sort" to sort)
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "missav", "actresses"), query)
            .asObjectOrNull()
            ?.toDirectoryList()
            ?: DirectoryList(emptyList())
    }

    override suspend fun getVideos(
        path: String,
        page: Int,
        sort: VideoListOptions.Sort?,
        filter: VideoListOptions.Filter?,
    ): VideoList {
        val query = buildList {
            add("path" to path)
            if (page > 1) add("page" to page.toString())
            if (sort != null) add("sort" to sort.value)
            if (filter != null) add("filter" to filter.value)
        }
        return core.getJson(listOf("api", "missav", "videos"), query)
            .asObjectOrNull()
            ?.toVideoList()
            ?: VideoList(emptyList())
    }

    override suspend fun getSaved(page: Int): VideoList {
        val query = if (page > 1) listOf("page" to page.toString()) else emptyList()
        return core.getJson(listOf("api", "missav", "saved"), query)
            .asObjectOrNull()
            ?.toVideoList()
            ?: VideoList(emptyList())
    }

    override suspend fun searchVideos(
        keyword: String,
        page: Int,
        sort: VideoListOptions.Sort?,
        filter: VideoListOptions.Filter?,
    ): VideoList {
        val query = buildList {
            add("q" to keyword)
            if (page > 1) add("page" to page.toString())
            if (sort != null) add("sort" to sort.value)
            if (filter != null) add("filter" to filter.value)
        }
        return core.getJson(listOf("api", "missav", "search"), query)
            .asObjectOrNull()
            ?.toVideoList()
            ?: VideoList(emptyList())
    }

    private fun JsonObject.toVideoSummary(): VideoSummary = VideoSummary(
        id = str("id"),
        title = str("title"),
        pageUrl = str("pageUrl"),
        thumbnailUrl = strOrNull("thumbnailUrl"),
        previewUrl = strOrNull("previewUrl"),
        duration = strOrNull("duration"),
        badges = stringList("badges"),
    )

    private fun JsonObject.toHomeSection(): HomeSection = HomeSection(
        id = str("id"),
        title = str("title"),
        videos = arr("videos").mapNotNull { it.asObjectOrNull()?.toVideoSummary() },
        morePath = strOrNull("morePath"),
    )

    private fun JsonObject.toNavGroup(): NavGroup = NavGroup(
        title = str("title"),
        items = arr("items").mapNotNull { item ->
            val obj = item.asObjectOrNull() ?: return@mapNotNull null
            NavItem(name = obj.str("name"), path = obj.str("path"))
        },
    )

    private fun JsonObject.toVideoList(): VideoList = VideoList(
        videos = arr("videos").mapNotNull { it.asObjectOrNull()?.toVideoSummary() },
        nextPage = intOrNull("nextPage"),
        sort = VideoListOptions.Sort.fromValue(strOrNull("sort")),
    )

    private fun JsonObject.toDirectoryList(): DirectoryList = DirectoryList(
        items = arr("items").mapNotNull { element ->
            val obj = element.asObjectOrNull() ?: return@mapNotNull null
            DirectoryItem(
                id = obj.str("id"),
                path = obj.str("path"),
                name = obj.str("name"),
                countText = obj.strOrNull("countText"),
                debutText = obj.strOrNull("debutText"),
                imageUrl = obj.strOrNull("imageUrl"),
            )
        },
        nextPage = intOrNull("nextPage"),
    )

    private fun JsonObject.toVideoDetail(): VideoDetail {
        val seekPreview = objOrNull("seekPreview")?.let { sp ->
            SeekPreviewSpec(
                frameCount = sp.int("frameCount"),
                frameWidth = sp.int("frameWidth"),
                frameHeight = sp.int("frameHeight"),
                columns = sp.int("columns"),
                rows = sp.int("rows"),
                spriteUrls = sp.stringList("spriteUrls"),
            )
        }
        val infoRows = arr("info").mapNotNull { rowEl ->
            val row = rowEl.asObjectOrNull() ?: return@mapNotNull null
            val values = row.arr("values").mapNotNull { valEl ->
                val v = valEl.asObjectOrNull() ?: return@mapNotNull null
                DetailInfoValue(text = v.str("text"), path = v.strOrNull("path"))
            }
            DetailInfoRow(label = row.str("label"), values = values)
        }
        return VideoDetail(
            id = str("id"),
            title = str("title"),
            pageUrl = str("pageUrl"),
            thumbnailUrl = strOrNull("thumbnailUrl"),
            duration = strOrNull("duration"),
            description = strOrNull("description"),
            releaseDate = strOrNull("releaseDate"),
            actors = stringList("actors"),
            playbackUrl = strOrNull("playbackUrl"),
            seekPreview = seekPreview,
            internalId = strOrNull("internalId"),
            saved = bool("saved"),
            info = infoRows,
        )
    }
}
