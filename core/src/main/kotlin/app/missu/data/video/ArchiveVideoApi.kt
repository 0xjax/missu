package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup

/**
 * Internet Archive 公开影像与公开课 JSON 源。
 *
 * 契约实测（2026-12-12）：
 * - 搜索/馆藏：`https://archive.org/advancedsearch.php?q=...&output=json`
 * - 文件与元数据：`https://archive.org/metadata/{identifier}` -> `https://archive.org/download/{identifier}/{mp4}`
 */
class ArchiveVideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.ARCHIVE_DOC

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val selected = filters[FILTER_COLLECTION]?.takeIf { id ->
            COLLECTIONS.any { it.id == id }
        } ?: COLLECTIONS.first().id
        val query = when (selected) {
            "wildlife_nature" -> "mediatype:movies AND (subject:wildlife OR subject:nature OR subject:animals)"
            "mit_ocw" -> "mediatype:movies AND (collection:mit_ocw OR creator:\"MIT OpenCourseWare\")"
            "nasa" -> "mediatype:movies AND collection:nasa"
            "prelinger" -> "mediatype:movies AND collection:prelinger"
            "classic_films" -> "mediatype:movies AND collection:feature_films"
            else -> "mediatype:movies AND subject:documentary"
        }
        return queryArchive(
            query = query,
            page = page,
            filterGroups = listOf(
                VideoFilterGroup(
                    id = FILTER_COLLECTION,
                    title = "馆藏",
                    selected = selected,
                    options = COLLECTIONS,
                    primary = true,
                ),
            ),
        )
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage {
        val escaped = query.replace("\"", "").trim()
        return queryArchive(
            query = "mediatype:movies AND ($escaped)",
            page = page,
            filterGroups = emptyList(),
        )
    }

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val url = "${source.baseUrl}/metadata/$id"
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
            ?: error("Unable to load archive.org metadata for $id")
        val meta = root["metadata"].novelObject()
        val title = meta?.get("title").novelText()?.trim().orEmpty().ifBlank { id }
        val rawDesc = meta?.get("description").novelText()
            ?: meta?.get("description").novelArray()?.firstOrNull()?.novelText()
        val description = rawDesc?.let { Jsoup.parse(it).text().trim() }?.takeIf { it.isNotEmpty() }
        val creator = meta?.get("creator").novelText()
            ?: meta?.get("creator").novelArray()?.firstOrNull()?.novelText()
        val year = meta?.get("year").novelText() ?: meta?.get("date").novelText()
        val metadata = buildList {
            creator?.takeIf { it.isNotBlank() }?.let { add("出品" to it) }
            year?.takeIf { it.isNotBlank() }?.let { add("年代" to it) }
            add("馆藏" to "Internet Archive")
        }

        val mp4Files = root["files"].novelArray().orEmpty().mapNotNull { el ->
            val file = el.novelObject() ?: return@mapNotNull null
            val name = file["name"].novelText()?.trim() ?: return@mapNotNull null
            if (!name.endsWith(".mp4", ignoreCase = true)) return@mapNotNull null
            val size = file["size"].novelText()?.toLongOrNull() ?: 0L
            val sourceType = file["source"].novelText().orEmpty()
            Triple(name, size, sourceType)
        }
        // 优先选择带 H.264 兼容性好的标准 mp4（避免超大无压缩原始母带，也避开过小缩略片）。
        val chosenFile = mp4Files
            .sortedWith(
                compareByDescending<Triple<String, Long, String>> { it.third == "derivative" }
                    .thenByDescending { it.second },
            )
            .firstOrNull()
        val playbackUrl = chosenFile?.let { (fileName, _, _) ->
            "${source.baseUrl}/download/$id".toHttpUrl().newBuilder()
                .addPathSegments(fileName)
                .build()
                .toString()
        }

        return VideoSourceDetail(
            source = source,
            id = id,
            title = title,
            coverUrl = "${source.baseUrl}/services/img/$id",
            description = description,
            metadata = metadata,
            playback = playbackUrl?.let { VideoPlayback(url = it, referer = null) },
        )
    }

    private suspend fun queryArchive(
        query: String,
        page: Int,
        filterGroups: List<VideoFilterGroup>,
    ): VideoSourcePage {
        val url = "${source.baseUrl}/advancedsearch.php".toHttpUrl().newBuilder()
            .addQueryParameter("q", query)
            .addQueryParameter("fl[]", "identifier")
            .addQueryParameter("fl[]", "title")
            .addQueryParameter("fl[]", "creator")
            .addQueryParameter("fl[]", "year")
            .addQueryParameter("sort[]", "downloads desc")
            .addQueryParameter("rows", PAGE_SIZE.toString())
            .addQueryParameter("page", page.toString())
            .addQueryParameter("output", "json")
            .build()
            .toString()
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val response = root?.get("response").novelObject()
        val numFound = response?.get("numFound").novelInt() ?: 0
        val items = response?.get("docs").novelArray().orEmpty().mapNotNull { el ->
            val doc = el.novelObject() ?: return@mapNotNull null
            val id = doc["identifier"].novelText()?.trim() ?: return@mapNotNull null
            val title = doc["title"].novelText()?.trim() ?: return@mapNotNull null
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            val creator = doc["creator"].novelText()?.trim()
            val year = doc["year"].novelText()?.trim()
            val subtitle = listOfNotNull(creator, year).filter { it.isNotEmpty() }.joinToString(" · ")
                .ifEmpty { null }
            VideoCardItem(
                id = id,
                title = title,
                coverUrl = "${source.baseUrl}/services/img/$id",
                subtitle = subtitle,
            )
        }.distinctBy { it.id }
        val nextPage = if (items.isNotEmpty() && page * PAGE_SIZE < numFound) page + 1 else null
        return VideoSourcePage(items = items, nextPage = nextPage, filterGroups = filterGroups)
    }

    private companion object {
        const val FILTER_COLLECTION = "collection"
        const val PAGE_SIZE = 20

        val COLLECTIONS = listOf(
            VideoFilterOption("wildlife_nature", "自然野生动物"),
            VideoFilterOption("documentaries", "纪录片"),
            VideoFilterOption("mit_ocw", "MIT 公开课"),
            VideoFilterOption("nasa", "NASA 影像"),
            VideoFilterOption("prelinger", "历史档案"),
            VideoFilterOption("classic_films", "公版经典"),
        )
    }
}
