package app.missu.data.comic

import app.missu.data.api.HttpStatusException
import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl.Companion.toHttpUrl

class ComixApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.COMIX

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage {
        val order = if (feed == ComicFeed.POPULAR) "views_total" else "chapter_updated_at"
        return parseList(request("/manga", listParams(page, "keyword" to null, "order" to order)))
    }

    override suspend fun search(query: String, page: Int): ComicListPage = parseList(
        request(
            "/manga",
            listParams(
                page,
                "keyword" to query,
                "order" to "relevance",
                contentRatings = SEARCH_CONTENT_RATINGS,
            ),
        ),
    )

    override suspend fun getDetail(id: String): ComicDetail {
        val detail = request("/manga/$id")
        val chapters = mutableListOf<ComicChapter>()
        var page = 1
        do {
            val result = request(
                "/manga/$id/chapters",
                listOf(
                    "page" to page.toString(),
                    "limit" to CHAPTER_PAGE_SIZE.toString(),
                    "order[number]" to "asc",
                    "v" to "0",
                    "w" to "0",
                ),
            )
            val items = result["items"].array().orEmpty()
            items.mapNotNullTo(chapters) { item ->
                val chapter = item.obj() ?: return@mapNotNullTo null
                val chapterId = chapter["id"].text() ?: return@mapNotNullTo null
                val number = chapter["number"].text().orEmpty()
                val name = chapter["name"].text()?.trim().orEmpty()
                ComicChapter(
                    id = chapterId,
                    title = listOf("Ch. $number", name).filter { it.isNotBlank() }.joinToString(" · "),
                )
            }
            val hasNext = result.at("meta", "hasNext").bool() == true
            page += 1
        } while (hasNext && items.isNotEmpty())
        return ComicDetail(
            id = id,
            title = detail["title"].text().orEmpty(),
            cover = detail.at("poster", "medium").text()?.let { image(it) },
            authors = detail["authors"].array()?.mapNotNull { it.obj()?.get("title").text() }.orEmpty(),
            description = detail["synopsis"].text(),
            status = detail["status"].text(),
            tags = detail["genres"].array()?.mapNotNull { it.obj()?.get("title").text() }.orEmpty(),
            chapters = chapters.sortedBy { chapter ->
                chapter.title.substringAfter("Ch. ").substringBefore(" ·").toBigDecimalOrNull()
                    ?: java.math.BigDecimal.ZERO
            },
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val result = request("/chapters/$chapterId", listOf("v" to "0", "w" to "0"))
        return result.at("pages", "items").array()?.mapNotNull { item ->
            // NOTE: Comix 图床（如 blogofanna.site）要求无 Referer（网页 img 带 referrerpolicy="no-referrer"），带 Referer 会返回 403。
            item.obj()?.get("url").text()?.let { ComicImage(it, referer = null) }
        }.orEmpty()
    }

    private fun parseList(result: JsonObject): ComicListPage {
        val items = result["items"].array()?.mapNotNull { item ->
            val comic = item.obj() ?: return@mapNotNull null
            val id = comic["hid"].text() ?: return@mapNotNull null
            ComicSummary(
                id = id,
                title = comic["title"].text().orEmpty(),
                cover = comic.at("poster", "medium").text()?.let { image(it) },
                subtitle = comic["latestChapter"].text()?.let { "Ch. $it" },
                badge = comic["status"].text()?.trim()?.ifEmpty { null },
            )
        }.orEmpty()
        val hasNext = result.at("meta", "hasNext").bool() == true
        val page = result.at("meta", "page").int() ?: 1
        return ComicListPage(items, if (hasNext) page + 1 else null)
    }

    private fun listParams(
        page: Int,
        keyword: Pair<String, String?>,
        order: Pair<String, String>,
        contentRatings: List<String> = BROWSE_CONTENT_RATINGS,
    ): List<Pair<String, String>> = buildList {
        add("page" to page.toString())
        add("limit" to PAGE_SIZE.toString())
        keyword.second?.let { add(keyword.first to it) }
        add("order[${order.second}]" to "desc")
        contentRatings.forEachIndexed { index, rating -> add("content_rating[$index]" to rating) }
    }

    private suspend fun request(path: String, params: List<Pair<String, String>> = emptyList()): JsonObject {
        var refreshed = false
        while (true) {
            try {
                val base = ComixCrypto.activeBaseUrl
                val token = ComixCrypto.sign(path, params)
                val url = "$base/api/v1$path".toHttpUrl().newBuilder()
                    .apply {
                        params.forEach { (name, value) -> addQueryParameter(name, value) }
                        addQueryParameter("_", token)
                    }
                    .build()
                    .toString()
                val root = client.get(
                    url = url,
                    referer = "$base/",
                    accept = "application/json",
                    headers = mapOf("X-Requested-With" to "XMLHttpRequest"),
                )
                    .toJsonElement().obj() ?: JsonObject(emptyMap())
                val decoded = root["e"].text()?.let { ComixCrypto.decrypt(it).toJsonElement().obj() } ?: root
                return decoded["result"].obj() ?: decoded
            } catch (error: HttpStatusException) {
                if (refreshed || error.status != 403 || error.body?.contains("key_retired") != true) throw error
                if (!ComixCrypto.tryRefresh(client)) throw error
                refreshed = true
            }
        }
    }

    private fun image(path: String): ComicImage = ComicImage(
        if (path.startsWith("https://")) path else ComixCrypto.activeBaseUrl + path,
        referer = null,
    )

    private companion object {
        const val PAGE_SIZE = 28
        const val CHAPTER_PAGE_SIZE = 20
        val BROWSE_CONTENT_RATINGS = listOf("safe", "suggestive")
        val SEARCH_CONTENT_RATINGS = listOf("safe", "suggestive", "erotica", "pornographic")
    }
}
