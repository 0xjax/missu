package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelBoolean
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

/**
 * TED Talks 官方 GraphQL JSON 视频源。
 *
 * 契约实测（2026-12-12）：
 * - 列表：`POST https://www.ted.com/graphql` 查询 `videos(first: 20, after: ..., language: "zh-cn")`，
 *   直出中文化标题、讲者、封面、时长与 `pageInfo { endCursor hasNextPage }`（游标为整数偏移字符串）；
 * - 详情：`POST https://www.ted.com/graphql` 查询 `video(slug: ..., language: ...)`，
 *   从 `playerData` JSON 中直接读取 `resources.hls.stream`（`https://hls.ted.com/.../manifest.m3u8`）。
 */
class TedVideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.TED

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val lang = filters[FILTER_LANG]?.takeIf { id -> LANGUAGES.any { it.id == id } } ?: "zh-cn"
        val offset = ((page - 1).coerceAtLeast(0)) * PAGE_SIZE
        val afterClause = if (offset > 0) """, after: "$offset"""" else ""
        val query = """
            query {
              videos(first: $PAGE_SIZE$afterClause, language: "$lang") {
                pageInfo { endCursor hasNextPage }
                edges {
                  node {
                    slug
                    title
                    duration
                    presenterDisplayName
                    primaryImageSet { url }
                  }
                }
              }
            }
        """.trimIndent()
        val root = executeGraphQl(query)
        val videosObj = root?.get("data").novelObject()?.get("videos").novelObject()
        val hasNext = videosObj?.get("pageInfo").novelObject()?.get("hasNextPage").novelBoolean() == true
        val items = parseEdges(videosObj)
        return VideoSourcePage(
            items = items,
            nextPage = if (items.isNotEmpty() && hasNext) page + 1 else null,
            filterGroups = listOf(
                VideoFilterGroup(
                    id = FILTER_LANG,
                    title = "语言",
                    selected = lang,
                    options = LANGUAGES,
                    primary = true,
                ),
            ),
        )
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage {
        // NOTE: TED GraphQL 的 Query.videos 不开放自由词参数，搜索页通过拉取近期中文演讲并在本地匹配标题/讲者/slug。
        if (page > 1) return VideoSourcePage(emptyList())
        val gql = """
            query {
              videos(first: 60, language: "zh-cn") {
                edges {
                  node {
                    slug
                    title
                    duration
                    presenterDisplayName
                    primaryImageSet { url }
                  }
                }
              }
            }
        """.trimIndent()
        val root = executeGraphQl(gql)
        val videosObj = root?.get("data").novelObject()?.get("videos").novelObject()
        val needle = query.trim().lowercase()
        val matched = parseEdges(videosObj).filter { item ->
            item.title.lowercase().contains(needle) ||
                item.subtitle?.lowercase()?.contains(needle) == true ||
                item.id.lowercase().contains(needle)
        }
        return VideoSourcePage(items = matched, nextPage = null)
    }

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val slug = id.trimStart('/').removePrefix("talks/").replace("\"", "")
        val query = """
            query {
              video(slug: "$slug", language: "zh-cn") {
                title
                description
                duration
                presenterDisplayName
                playerData
              }
            }
        """.trimIndent()
        val root = executeGraphQl(query)
        val videoObj = root?.get("data").novelObject()?.get("video").novelObject()
            ?: error("Unable to load TED talk: $slug")
        val playerData = videoObj["playerData"].novelText()?.toNovelJson()?.novelObject()
        val hlsUrl = playerData?.get("resources").novelObject()
            ?.get("hls").novelObject()
            ?.get("stream").novelText()
            ?.takeIf { it.startsWith("http") }
        val thumb = playerData?.get("thumb").novelText()?.takeIf { it.startsWith("http") }
        val targeting = playerData?.get("targeting").novelObject()
        val tags = targeting?.get("tag").novelText()?.takeIf { it.isNotBlank() }
        val event = targeting?.get("event").novelText()?.takeIf { it.isNotBlank() }
        val year = targeting?.get("year").novelText()?.takeIf { it.isNotBlank() }
        val title = videoObj["title"].novelText()?.trim().orEmpty()
            .ifBlank { playerData?.get("title").novelText()?.trim().orEmpty() }
            .ifBlank { slug }
        val speaker = videoObj["presenterDisplayName"].novelText()?.trim()
            ?: playerData?.get("speaker").novelText()?.trim()
        val description = videoObj["description"].novelText()?.trim()?.takeIf { it.isNotEmpty() }

        val metadata = buildList {
            speaker?.takeIf { it.isNotEmpty() }?.let { add("讲者" to it) }
            event?.let { add("活动" to it) }
            year?.let { add("年份" to it) }
            tags?.let { add("标签" to it.replace(",", " · ")) }
        }
        return VideoSourceDetail(
            source = source,
            id = slug,
            title = title,
            coverUrl = thumb,
            description = description,
            metadata = metadata,
            playback = hlsUrl?.let { VideoPlayback(url = it, referer = null) },
        )
    }

    private suspend fun executeGraphQl(query: String): JsonObject? {
        val payload = buildJsonObject {
            put("query", JsonPrimitive(query))
        }.toString()
        val body = client.postJson(
            url = GRAPHQL_URL,
            json = payload,
            referer = "${source.baseUrl}/talks",
        )
        return body.toNovelJson().novelObject()
    }

    private fun parseEdges(videosObj: JsonObject?): List<VideoCardItem> =
        videosObj?.get("edges").novelArray().orEmpty().mapNotNull { edge ->
            val node = edge.novelObject()?.get("node").novelObject() ?: return@mapNotNull null
            val slug = node["slug"].novelText()?.trim() ?: return@mapNotNull null
            val title = node["title"].novelText()?.trim() ?: return@mapNotNull null
            if (slug.isEmpty() || title.isEmpty()) return@mapNotNull null
            val images = node["primaryImageSet"].novelArray().orEmpty()
            val cover = images.lastOrNull()?.novelObject()?.get("url").novelText()
                ?: images.firstOrNull()?.novelObject()?.get("url").novelText()
            val durationSec = node["duration"].novelInt()
            val speaker = node["presenterDisplayName"].novelText()?.trim()?.takeIf { it.isNotEmpty() }
            VideoCardItem(
                id = slug,
                title = title,
                coverUrl = cover?.takeIf { it.startsWith("http") },
                duration = durationSec?.takeIf { it > 0 }?.let(::formatSeconds),
                subtitle = speaker,
            )
        }.distinctBy { it.id }

    private fun formatSeconds(seconds: Int): String = "%d:%02d".format(seconds / 60, seconds % 60)

    private companion object {
        const val GRAPHQL_URL = "https://www.ted.com/graphql"
        const val FILTER_LANG = "language"
        const val PAGE_SIZE = 20

        val LANGUAGES = listOf(
            VideoFilterOption("zh-cn", "简体中文"),
            VideoFilterOption("zh-tw", "繁體中文"),
            VideoFilterOption("en", "English"),
            VideoFilterOption("ja", "日本語"),
        )
    }
}
