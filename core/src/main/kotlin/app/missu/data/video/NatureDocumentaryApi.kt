package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import okhttp3.HttpUrl.Companion.toHttpUrl

/**
 * 精选纪录片源（基于量子资源 `type_id=20` 记录片类目，共 2,841+ 部中文字幕纪录片）。
 *
 * 契约实测（2026-12-12）：
 * - 全量纪录片：`?ac=detail&t=20&pg=N`
 * - 主题筛选（自然/星球/动物/海洋/宇宙/BBC 等）：通过 `?ac=detail&wd={topic}&pg=N` 并严格过滤 `type_id == "20"`，
 *   确保仅返回纪录片条目（如 BBC《蓝色星球》《地球脉动》《冰冻星球》《航拍中国》等），直出 `.m3u8` 多集流。
 */
class NatureDocumentaryApi(
    override val source: VideoSource,
    private val client: ComicHttpClient,
    private val docClassId: String = "20",
) : VideoSourceApi {
    private val delegate = MacCmsVideoApi(
        source = source,
        client = client,
        allowedClassIds = setOf(docClassId),
    )

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val topic = filters[FILTER_TOPIC]?.takeIf { id -> TOPICS.any { it.id == id } }.orEmpty()
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addQueryParameter("ac", "detail")
            .addQueryParameter("pg", page.toString())
            .apply {
                if (topic.isEmpty()) {
                    addQueryParameter("t", docClassId)
                } else {
                    addQueryParameter("wd", topic)
                }
            }
            .build()
            .toString()
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val pageCount = root?.get("pagecount").novelInt() ?: page
        val items = root?.get("list").novelArray().orEmpty().mapNotNull { el ->
            val item = el.novelObject() ?: return@mapNotNull null
            val typeId = item["type_id"].novelText()?.trim().orEmpty()
            val typeName = item["type_name"].novelText()?.trim().orEmpty()
            if (typeId != docClassId && !typeName.contains("纪录") && !typeName.contains("记录")) {
                return@mapNotNull null
            }
            val id = item["vod_id"].novelText()?.trim() ?: return@mapNotNull null
            val title = item["vod_name"].novelText()?.trim() ?: return@mapNotNull null
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            VideoCardItem(
                id = id,
                title = title,
                coverUrl = item["vod_pic"].novelText()?.trim()?.takeIf { it.startsWith("http") },
                badge = item["vod_remarks"].novelText()?.trim()?.takeIf { it.isNotEmpty() },
                subtitle = listOfNotNull(
                    item["vod_year"].novelText()?.takeIf { it.isNotBlank() && it != "0" },
                    item["vod_area"].novelText()?.takeIf { it.isNotBlank() },
                ).joinToString(" · ").ifEmpty { typeName.ifEmpty { null } },
            )
        }.distinctBy { it.id }

        val nextPage = if (items.isNotEmpty() && page < pageCount) page + 1 else null
        return VideoSourcePage(
            items = items,
            nextPage = nextPage,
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
        delegate.search(query, page)

    override suspend fun getDetail(id: String): VideoSourceDetail =
        delegate.getDetail(id)

    private companion object {
        const val FILTER_TOPIC = "topic"

        val TOPICS = listOf(
            VideoFilterOption("", "全部纪录片"),
            VideoFilterOption("自然", "自然生态"),
            VideoFilterOption("星球", "地球星球"),
            VideoFilterOption("动物", "野生动物"),
            VideoFilterOption("海洋", "海洋奇观"),
            VideoFilterOption("宇宙", "宇宙探索"),
            VideoFilterOption("中国", "人文中国"),
            VideoFilterOption("历史", "历史文明"),
        )
    }
}
