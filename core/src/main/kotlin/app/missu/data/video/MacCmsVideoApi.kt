package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup

/**
 * 标准 MacCMS V10 公开 JSON 接口适配器。
 *
 * 契约实测（2026-12-12）：
 * - `?ac=list&pg=1` 返回 `class` 分类树，但不总是包含封面 `vod_pic`；
 * - `?ac=detail&pg=N(&t=typeId|&wd=keyword)` 返回完整封面 `vod_pic`、`vod_remarks` 与 `vod_play_from` / `vod_play_url`；
 * - 优先选取直出 `.m3u8` 线路，不落入外链网页播放器。
 */
class MacCmsVideoApi(
    override val source: VideoSource,
    private val client: ComicHttpClient,
    private val allowedClassIds: Set<String>? = null,
    private val excludedClassKeywords: Set<String> = emptySet(),
    private val preferredPlayFromKeywords: List<String> = listOf("m3u8"),
) : VideoSourceApi {
    private val classMutex = Mutex()
    @Volatile
    private var cachedClasses: List<VideoFilterOption>? = null

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val classes = loadClasses()
        val selectedType = filters[FILTER_CATEGORY].orEmpty().takeIf { id ->
            id.isNotEmpty() && classes.any { it.id == id }
        }
        val queryType = selectedType ?: allowedClassIds?.firstOrNull().orEmpty()
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addQueryParameter("ac", "detail")
            .addQueryParameter("pg", page.toString())
            .apply {
                if (queryType.isNotEmpty()) addQueryParameter("t", queryType)
            }
            .build()
            .toString()
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val items = parseItems(root)
        val pageCount = root?.get("pagecount").novelInt() ?: page
        val nextPage = if (items.isNotEmpty() && page < pageCount) page + 1 else null
        val filterGroups = if (classes.isNotEmpty()) {
            val options = if (allowedClassIds == null) {
                listOf(VideoFilterOption("", "全部")) + classes
            } else {
                classes
            }
            listOf(
                VideoFilterGroup(
                    id = FILTER_CATEGORY,
                    title = "分类",
                    selected = selectedType ?: if (allowedClassIds == null) "" else queryType,
                    options = options,
                    primary = true,
                ),
            )
        } else {
            emptyList()
        }
        return VideoSourcePage(
            items = items,
            nextPage = nextPage,
            filterGroups = filterGroups,
        )
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage {
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addQueryParameter("ac", "detail")
            .addQueryParameter("wd", query)
            .addQueryParameter("pg", page.toString())
            .build()
            .toString()
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val items = parseItems(root, applyScopeFilter = true)
        val pageCount = root?.get("pagecount").novelInt() ?: page
        val nextPage = if (items.isNotEmpty() && page < pageCount) page + 1 else null
        return VideoSourcePage(items = items, nextPage = nextPage)
    }

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addQueryParameter("ac", "detail")
            .addQueryParameter("ids", id)
            .build()
            .toString()
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val item = root?.get("list").novelArray()?.firstOrNull()?.novelObject()
            ?: error("Video not found: ${source.id}:$id")
        val title = item["vod_name"].novelText()?.trim().orEmpty()
        val cover = item["vod_pic"].novelText()?.trim()?.takeIf { it.startsWith("http") }
        val rawDesc = item["vod_content"].novelText()?.takeIf { it.isNotBlank() }
            ?: item["vod_blurb"].novelText()
        val description = rawDesc?.let { Jsoup.parse(it).text().trim() }?.takeIf { it.isNotEmpty() }

        val metadata = buildList {
            item["type_name"].novelText()?.takeIf { it.isNotBlank() }?.let { add("分类" to it) }
            item["vod_year"].novelText()?.takeIf { it.isNotBlank() && it != "0" }?.let { add("年份" to it) }
            item["vod_area"].novelText()?.takeIf { it.isNotBlank() }?.let { add("地区" to it) }
            item["vod_lang"].novelText()?.takeIf { it.isNotBlank() }?.let { add("语言" to it) }
            item["vod_remarks"].novelText()?.takeIf { it.isNotBlank() }?.let { add("状态" to it) }
            item["vod_director"].novelText()?.takeIf { it.isNotBlank() }?.let { add("导演" to it) }
            item["vod_actor"].novelText()?.takeIf { it.isNotBlank() }?.let { add("演员" to it) }
        }

        val episodes = parseEpisodes(
            playFrom = item["vod_play_from"].novelText().orEmpty(),
            playUrl = item["vod_play_url"].novelText().orEmpty(),
        )
        val firstPlayback = episodes.firstOrNull()?.playbackUrl?.let { VideoPlayback(url = it) }

        return VideoSourceDetail(
            source = source,
            id = id,
            title = title,
            coverUrl = cover,
            description = description,
            metadata = metadata,
            episodes = episodes,
            playback = firstPlayback,
        )
    }

    private suspend fun loadClasses(): List<VideoFilterOption> {
        cachedClasses?.let { return it }
        return classMutex.withLock {
            cachedClasses?.let { return@withLock it }
            val url = source.baseUrl.toHttpUrl().newBuilder()
                .addQueryParameter("ac", "list")
                .addQueryParameter("pg", "1")
                .build()
                .toString()
            val root = runCatching {
                client.get(url, referer = source.baseUrl, accept = "application/json")
                    .toNovelJson().novelObject()
            }.getOrNull()
            val parsed = root?.get("class").novelArray().orEmpty().mapNotNull { el ->
                val obj = el.novelObject() ?: return@mapNotNull null
                val id = obj["type_id"].novelText()?.trim() ?: return@mapNotNull null
                val name = obj["type_name"].novelText()?.trim() ?: return@mapNotNull null
                if (id.isEmpty() || name.isEmpty()) return@mapNotNull null
                if (allowedClassIds != null && id !in allowedClassIds) return@mapNotNull null
                if (excludedClassKeywords.any { kw -> name.contains(kw, ignoreCase = true) }) {
                    return@mapNotNull null
                }
                VideoFilterOption(id = id, title = name)
            }.distinctBy { it.id }
            cachedClasses = parsed
            parsed
        }
    }

    private fun parseItems(
        root: kotlinx.serialization.json.JsonObject?,
        applyScopeFilter: Boolean = false,
    ): List<VideoCardItem> = root?.get("list").novelArray().orEmpty().mapNotNull { el ->
        val item = el.novelObject() ?: return@mapNotNull null
        val id = item["vod_id"].novelText()?.trim() ?: return@mapNotNull null
        val title = item["vod_name"].novelText()?.trim() ?: return@mapNotNull null
        if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
        val typeId = item["type_id"].novelText()?.trim().orEmpty()
        val typeName = item["type_name"].novelText()?.trim().orEmpty()
        if (applyScopeFilter) {
            if (allowedClassIds != null && typeId.isNotEmpty() && typeId !in allowedClassIds) {
                return@mapNotNull null
            }
            if (excludedClassKeywords.any { kw -> typeName.contains(kw, ignoreCase = true) }) {
                return@mapNotNull null
            }
        }
        val cover = item["vod_pic"].novelText()?.trim()?.takeIf { it.startsWith("http") }
        val remarks = item["vod_remarks"].novelText()?.trim()?.takeIf { it.isNotEmpty() }
        VideoCardItem(
            id = id,
            title = title,
            coverUrl = cover,
            badge = remarks,
            subtitle = typeName.takeIf { it.isNotEmpty() },
        )
    }.distinctBy { it.id }

    private fun parseEpisodes(playFrom: String, playUrl: String): List<VideoEpisode> {
        if (playUrl.isBlank()) return emptyList()
        val fromGroups = playFrom.split("$$$")
        val urlGroups = playUrl.split("$$$")
        val candidates = urlGroups.mapIndexed { index, group ->
            val from = fromGroups.getOrNull(index).orEmpty()
            val episodes = parseEpisodeGroup(group)
            Triple(from, episodes, episodes.count { isDirectStream(it.playbackUrl.orEmpty()) })
        }.filter { it.second.isNotEmpty() }

        val chosen = candidates
            .sortedWith(
                compareByDescending<Triple<String, List<VideoEpisode>, Int>> { it.third }
                    .thenByDescending { triple ->
                        preferredPlayFromKeywords.any { kw -> triple.first.contains(kw, ignoreCase = true) }
                    },
            )
            .firstOrNull()
            ?: return emptyList()
        return chosen.second
    }

    private fun parseEpisodeGroup(group: String): List<VideoEpisode> =
        group.split('#').mapIndexedNotNull { index, entry ->
            val trimmed = entry.trim()
            if (trimmed.isEmpty()) return@mapIndexedNotNull null
            val parts = trimmed.split('$', limit = 2)
            val label = if (parts.size == 2) parts[0].trim().ifEmpty { "第${index + 1}集" } else "第${index + 1}集"
            val url = (if (parts.size == 2) parts[1] else parts[0]).trim()
            if (!url.startsWith("http")) return@mapIndexedNotNull null
            VideoEpisode(
                id = "${index + 1}",
                title = label,
                playbackUrl = url,
            )
        }

    private fun isDirectStream(url: String): Boolean {
        val lower = url.lowercase()
        return lower.contains(".m3u8") || lower.contains(".mp4")
    }

    private companion object {
        const val FILTER_CATEGORY = "category"
    }
}
