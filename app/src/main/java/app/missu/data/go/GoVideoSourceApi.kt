package app.missu.data.go

import app.missu.data.video.VideoCardAspect
import app.missu.data.video.VideoCardItem
import app.missu.data.video.VideoEpisode
import app.missu.data.video.VideoFilterGroup
import app.missu.data.video.VideoFilterOption
import app.missu.data.video.VideoPlayback
import app.missu.data.video.VideoQualityOption
import app.missu.data.video.VideoRepository
import app.missu.data.video.VideoSource
import app.missu.data.video.VideoSourceApi
import app.missu.data.video.VideoSourceDetail
import app.missu.data.video.VideoSourcePage
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * 基于本地 Go 核心引擎（`/api/video/{source}/` 路由）实现的 [VideoSourceApi]。
 */
class GoVideoSourceApi(
    override val source: VideoSource,
    private val core: GoCoreManager,
) : VideoSourceApi {

    override suspend fun getVideos(page: Int, filters: Map<String, String>): VideoSourcePage {
        val query = buildList {
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "video", source.id, "list"), query)
            .asObjectOrNull()
            ?.toVideoSourcePage()
            ?: VideoSourcePage(emptyList())
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage =
        search(query, page, emptyMap())

    override suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val params = buildList {
            add("q" to query)
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "video", source.id, "search"), params)
            .asObjectOrNull()
            ?.toVideoSourcePage()
            ?: VideoSourcePage(emptyList())
    }

    override suspend fun searchTag(
        tag: String,
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val params = buildList {
            add("tag" to tag)
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "video", source.id, "tag"), params)
            .asObjectOrNull()
            ?.toVideoSourcePage()
            ?: VideoSourcePage(emptyList())
    }

    override suspend fun getDetail(id: String): VideoSourceDetail =
        core.getJson(listOf("api", "video", source.id, "detail"), listOf("id" to id))
            .asObjectOrNull()
            ?.toVideoSourceDetail()
            ?: VideoSourceDetail(source = source, id = id, title = "")

    override suspend fun resolveEpisode(videoId: String, episode: VideoEpisode): VideoPlayback {
        val obj = core.postJson(
            pathSegments = listOf("api", "video", source.id, "resolve-episode"),
            body = buildJsonObject {
                put("videoId", videoId)
                put(
                    "episode",
                    buildJsonObject {
                        put("id", episode.id)
                        put("title", episode.title)
                        episode.playbackUrl?.let { put("playbackUrl", it) }
                        put("isStandaloneVideo", episode.isStandaloneVideo)
                    },
                )
            },
        ).asObjectOrNull()
            ?: error("Missing playback URL for ${source.id}:$videoId/${episode.id}")
        return obj.toVideoPlayback()
    }

    private fun JsonObject.toVideoSourcePage(): VideoSourcePage {
        val items = arr("items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            VideoCardItem(
                id = obj.str("id"),
                title = obj.str("title"),
                coverUrl = obj.strOrNull("coverUrl"),
                coverReferer = obj.strOrNull("coverReferer"),
                badge = obj.strOrNull("badge"),
                duration = obj.strOrNull("duration"),
                subtitle = obj.strOrNull("subtitle"),
            )
        }
        val groups = arr("filterGroups").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            VideoFilterGroup(
                id = obj.str("id"),
                title = obj.str("title"),
                selected = obj.str("selected"),
                options = obj.arr("options").mapNotNull { optEl ->
                    val opt = optEl.asObjectOrNull() ?: return@mapNotNull null
                    VideoFilterOption(id = opt.str("id"), title = opt.str("title"))
                },
                primary = obj.bool("primary"),
            )
        }
        val aspect = when (strOrNull("cardAspect")) {
            VideoCardAspect.POSTER_2_3.name -> VideoCardAspect.POSTER_2_3
            else -> VideoCardAspect.LANDSCAPE_16_9
        }
        return VideoSourcePage(
            items = items,
            nextPage = intOrNull("nextPage"),
            filterGroups = groups,
            cardAspect = aspect,
        )
    }

    private fun JsonObject.toVideoSourceDetail(): VideoSourceDetail {
        val metadata = arr("metadata").mapNotNull { el ->
            val pair = el.asObjectOrNull() ?: return@mapNotNull null
            pair.str("key") to pair.str("value")
        }
        val episodes = arr("episodes").mapNotNull { el ->
            val ep = el.asObjectOrNull() ?: return@mapNotNull null
            VideoEpisode(
                id = ep.str("id"),
                title = ep.str("title"),
                playbackUrl = ep.strOrNull("playbackUrl"),
                isStandaloneVideo = ep.bool("isStandaloneVideo"),
            )
        }
        val playback = objOrNull("playback")?.toVideoPlayback()
        return VideoSourceDetail(
            source = strOrNull("source")?.let(VideoSource::fromId) ?: source,
            id = str("id"),
            title = str("title"),
            coverUrl = strOrNull("coverUrl"),
            coverReferer = strOrNull("coverReferer"),
            duration = strOrNull("duration"),
            publisher = strOrNull("publisher"),
            description = strOrNull("description"),
            tags = stringList("tags"),
            metadata = metadata,
            episodes = episodes,
            playback = playback,
        )
    }

    private fun JsonObject.toVideoPlayback(): VideoPlayback = VideoPlayback(
        url = str("url"),
        referer = strOrNull("referer"),
        qualities = arr("qualities").mapNotNull { el ->
            val q = el.asObjectOrNull() ?: return@mapNotNull null
            VideoQualityOption(label = q.str("label"), url = q.str("url"))
        },
    )
}

/** 构造所有非 MissAV 影片源（12 源）的 Go 代理仓库。 */
fun createGoVideoRepository(core: GoCoreManager): VideoRepository =
    VideoRepository(
        VideoSource.entries
            .filter { it != VideoSource.MISSAV }
            .map { GoVideoSourceApi(it, core) },
    )
