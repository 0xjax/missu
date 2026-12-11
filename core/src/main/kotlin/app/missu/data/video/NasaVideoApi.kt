package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import okhttp3.HttpUrl.Companion.toHttpUrl

/**
 * NASA 官方影像与地球自然观测 JSON 源（免费无反爬，直出高清 `.mp4`）。
 *
 * 契约实测（2026-12-12）：
 * - 列表与搜索：`https://images-api.nasa.gov/search?media_type=video&q=...&page=N&page_size=20`
 * - 播放流：`https://images-assets.nasa.gov/video/{nasa_id}/collection.json` 返回各码率 `.mp4` 直链。
 */
class NasaVideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.NASA_DOC

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val topic = filters[FILTER_TOPIC]?.takeIf { id -> TOPICS.any { it.id == id } }
            ?: TOPICS.first().id
        val query = when (topic) {
            "earth" -> "earth from orbit"
            "ocean" -> "ocean glacier climate"
            "nature" -> "earth forest wildlife"
            "aurora" -> "aurora atmosphere"
            "deep_space" -> "nebula james webb"
            "planets" -> "mars moon"
            else -> "earth"
        }
        return queryNasa(
            query = query,
            page = page,
            filterGroups = listOf(
                VideoFilterGroup(
                    id = FILTER_TOPIC,
                    title = "主题",
                    selected = topic,
                    options = TOPICS,
                    primary = true,
                ),
            ),
        )
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage =
        queryNasa(query = query, page = page, filterGroups = emptyList())

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val metaUrl = "${source.baseUrl}/search".toHttpUrl().newBuilder()
            .addQueryParameter("nasa_id", id)
            .addQueryParameter("media_type", "video")
            .build()
            .toString()
        val root = client.get(metaUrl, accept = "application/json").toNovelJson().novelObject()
        val firstItem = root?.get("collection").novelObject()?.get("items").novelArray()?.firstOrNull()?.novelObject()
        val data = firstItem?.get("data").novelArray()?.firstOrNull()?.novelObject()
        val title = data?.get("title").novelText()?.trim().orEmpty().ifBlank { id }
        val description = data?.get("description").novelText()?.trim()?.takeIf { it.isNotEmpty() }
        val dateCreated = data?.get("date_created").novelText()?.substringBefore('T')?.takeIf { it.isNotEmpty() }
        val center = data?.get("center").novelText()?.takeIf { it.isNotBlank() }
        val cover = firstItem?.get("links").novelArray().orEmpty()
            .firstOrNull { it.novelObject()?.get("rel").novelText() == "preview" }
            ?.novelObject()?.get("href").novelText()
            ?.replace("http://", "https://")

        val collectionUrl = firstItem?.get("href").novelText()
            ?.replace("http://", "https://")
            ?: "https://images-assets.nasa.gov/video/$id/collection.json"
        val assets = runCatching {
            client.get(collectionUrl, accept = "application/json").toNovelJson().novelArray()
        }.getOrNull().orEmpty().mapNotNull { it.novelText()?.trim() }

        val mp4s = assets.filter { it.endsWith(".mp4", ignoreCase = true) }
        val chosen = mp4s.firstOrNull { it.contains("~medium", ignoreCase = true) }
            ?: mp4s.firstOrNull { it.contains("~mobile", ignoreCase = true) }
            ?: mp4s.firstOrNull { it.contains("~small", ignoreCase = true) }
            ?: mp4s.firstOrNull()
        val streamUrl = chosen?.replace("http://", "https://")

        val metadata = buildList {
            center?.let { add("机构" to "NASA · $it") } ?: add("机构" to "NASA")
            dateCreated?.let { add("日期" to it) }
        }
        return VideoSourceDetail(
            source = source,
            id = id,
            title = title,
            coverUrl = cover,
            description = description,
            metadata = metadata,
            playback = streamUrl?.let { VideoPlayback(url = it, referer = null) },
        )
    }

    private suspend fun queryNasa(
        query: String,
        page: Int,
        filterGroups: List<VideoFilterGroup>,
    ): VideoSourcePage {
        val url = "${source.baseUrl}/search".toHttpUrl().newBuilder()
            .addQueryParameter("media_type", "video")
            .addQueryParameter("q", query)
            .addQueryParameter("page", page.toString())
            .addQueryParameter("page_size", PAGE_SIZE.toString())
            .build()
            .toString()
        val root = client.get(url, accept = "application/json").toNovelJson().novelObject()
        val collection = root?.get("collection").novelObject()
        val total = collection?.get("metadata").novelObject()?.get("total_hits").novelInt() ?: 0
        val items = collection?.get("items").novelArray().orEmpty().mapNotNull { el ->
            val obj = el.novelObject() ?: return@mapNotNull null
            val data = obj["data"].novelArray()?.firstOrNull()?.novelObject() ?: return@mapNotNull null
            val id = data["nasa_id"].novelText()?.trim() ?: return@mapNotNull null
            val title = data["title"].novelText()?.trim() ?: return@mapNotNull null
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            val cover = obj["links"].novelArray().orEmpty()
                .firstOrNull { it.novelObject()?.get("rel").novelText() == "preview" }
                ?.novelObject()?.get("href").novelText()
                ?.replace("http://", "https://")
            val date = data["date_created"].novelText()?.substringBefore('T')
            val center = data["center"].novelText()
            val subtitle = listOfNotNull(center, date).filter { it.isNotBlank() }.joinToString(" · ")
                .ifEmpty { null }
            VideoCardItem(
                id = id,
                title = title,
                coverUrl = cover,
                subtitle = subtitle,
            )
        }.distinctBy { it.id }
        val nextPage = if (items.isNotEmpty() && page * PAGE_SIZE < total) page + 1 else null
        return VideoSourcePage(items = items, nextPage = nextPage, filterGroups = filterGroups)
    }

    private companion object {
        const val FILTER_TOPIC = "topic"
        const val PAGE_SIZE = 20

        val TOPICS = listOf(
            VideoFilterOption("earth", "俯瞰地球"),
            VideoFilterOption("nature", "地球生态"),
            VideoFilterOption("ocean", "海洋冰川"),
            VideoFilterOption("aurora", "极光大气"),
            VideoFilterOption("deep_space", "深空星云"),
            VideoFilterOption("planets", "月球火星"),
        )
    }
}
