package app.missu.data.comic

import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: MangaReader 目录、详情与阅读均无公开 JSON 列表接口；阅读图片从 ts_reader.run 的真实 JSON 参数读取，不执行脚本。
class LagoonScansApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.LAGOON

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage {
        val order = if (feed == ComicFeed.POPULAR) "popular" else "update"
        return parseList(document(listUrl(page, "order" to order)), page)
    }

    override suspend fun search(query: String, page: Int): ComicListPage =
        parseList(document(listUrl(page, "s" to query)), page)

    override suspend fun getDetail(id: String): ComicDetail {
        val detailUrl = "${source.baseUrl}/manga/$id/"
        val document = document(detailUrl)
        val chapters = document.select("#chapterlist li[data-num] .eph-num a[href]").mapNotNull { link ->
            val url = link.absUrl("href").takeIf { it.isNotBlank() } ?: return@mapNotNull null
            val path = url.toHttpUrl().encodedPath
            ComicChapter(path, link.selectFirst(".chapternum")?.text()?.trim().orEmpty())
        }.distinctBy { it.id }.asReversed()
        return ComicDetail(
            id = id,
            title = document.selectFirst("h1.entry-title")?.text().orEmpty(),
            cover = document.selectFirst(".seriestucontl .thumb img")?.imageUrl()?.let { ComicImage(it, detailUrl) },
            authors = listOfNotNull(metadata(document, "Author")?.split(Regex("\\s*,\\s*")))
                .flatten().map { it.trim() }.filter { it.isNotEmpty() }.distinct(),
            description = document.selectFirst(".entry-content-single[itemprop=description]")?.text(),
            status = metadata(document, "Status"),
            tags = document.select(".seriestugenre a").map { it.text() }.filter { it.isNotBlank() }.distinct(),
            chapters = chapters,
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = if (chapterId.startsWith("https://")) chapterId else source.baseUrl + chapterId
        val body = client.get(chapterUrl, referer = "${source.baseUrl}/manga/$mangaId/")
        val config = parseReaderConfig(body)
        val sources = config?.get("sources").array().orEmpty()
        val default = config?.get("defaultSource").text()
        val selected = sources.firstOrNull { it.obj()?.get("source").text() == default } ?: sources.firstOrNull()
        val configured = selected.obj()?.get("images").array()?.mapNotNull { image ->
            image.text()?.takeIf { it.startsWith("https://") }?.let { ComicImage(it, chapterUrl) }
        }.orEmpty()
        if (configured.isNotEmpty()) return configured
        return Jsoup.parse(body, chapterUrl).select("#readerarea img").mapNotNull { image ->
            image.imageUrl()?.let { ComicImage(it, chapterUrl) }
        }
    }

    private fun parseList(document: Document, page: Int): ComicListPage {
        val items = linkedMapOf<String, ComicSummary>()
        document.select(".listupd .bs").forEach { card ->
            val link = card.selectFirst(".bsx > a[href*=/manga/]") ?: return@forEach
            val id = MANGA_PATH.find(link.absUrl("href"))?.groupValues?.get(1) ?: return@forEach
            val title = card.selectFirst(".tt")?.text()?.trim()
                ?: link.attr("title").trim()
            if (title.isEmpty() || id in items) return@forEach
            items[id] = ComicSummary(
                id = id,
                title = title,
                cover = card.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = card.selectFirst(".epxs")?.text(),
            )
        }
        val hasNext = document.selectFirst(".pagination a.next.page-numbers, .pagination a[rel=next]") != null
        return ComicListPage(items.values.toList(), if (hasNext) page + 1 else null)
    }

    private fun metadata(document: Document, heading: String): String? =
        document.select(".infotable tr").firstOrNull { row ->
            row.selectFirst("td:first-child")?.text()?.trim()?.equals(heading, ignoreCase = true) == true
        }?.selectFirst("td:last-child")?.text()?.trim()

    private fun listUrl(page: Int, query: Pair<String, String>): String = source.baseUrl.toHttpUrl().newBuilder()
        .addPathSegment("manga")
        .addPathSegment("")
        .addQueryParameter(query.first, query.second)
        .apply { if (page > 1) addQueryParameter("page", page.toString()) }
        .build()
        .toString()

    private fun parseReaderConfig(body: String): JsonObject? {
        val marker = body.indexOf("ts_reader.run(")
        if (marker < 0) return null
        val start = body.indexOf('{', marker)
        if (start < 0) return null
        var depth = 0
        var quoted = false
        var escaped = false
        for (index in start until body.length) {
            val char = body[index]
            if (quoted) {
                if (char == '"' && !escaped) quoted = false
                escaped = char == '\\' && !escaped
                if (char != '\\') escaped = false
                continue
            }
            when (char) {
                '"' -> quoted = true
                '{' -> depth += 1
                '}' -> {
                    depth -= 1
                    if (depth == 0) return body.substring(start, index + 1).toJsonElement().obj()
                }
            }
        }
        return null
    }

    private suspend fun document(url: String): Document =
        Jsoup.parse(client.get(url, referer = source.baseUrl), url)

    private fun Element.imageUrl(): String? = sequenceOf("data-src", "src")
        .map { absUrl(it).trim() }
        .firstOrNull { it.startsWith("https://") }

    private companion object {
        val MANGA_PATH = Regex("/manga/([^/]+)/")
    }
}
