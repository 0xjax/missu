package app.missu.data.comic

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 公开列表、详情与阅读由 Next.js 直出 HTML；完整章节使用页面组件实际调用的 comics JSON 接口。
class ToonzApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.TOONZ

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage {
        val sort = if (feed == ComicFeed.POPULAR) "popular" else "latest"
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addPathSegment("manhwa")
            .addPathSegment("browse")
            .addQueryParameter("sort", sort)
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
            .toString()
        return parseList(document(url), page)
    }

    override suspend fun search(query: String, page: Int): ComicListPage {
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addPathSegment("search")
            .addQueryParameter("q", query)
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
            .toString()
        return parseList(document(url), page)
    }

    override suspend fun getDetail(id: String): ComicDetail {
        val detailUrl = absolute("/manhwa/$id")
        val document = document(detailUrl)
        val title = document.selectFirst("h1")?.text().orEmpty()
        val numericId = document.selectFirst("[data-report-context][data-comic-id]")
            ?.attr("data-comic-id")?.takeIf { it.isNotBlank() }
        val chapters = numericId?.let { comicId ->
            client.get(absolute("/api/comics/$comicId/chapters"), referer = detailUrl, accept = "application/json")
                .toJsonElement().obj()?.get("chapters").array()?.mapNotNull { item ->
                    val chapter = item.obj() ?: return@mapNotNull null
                    val slug = chapter["slug"].text()?.removePrefix("chapter-") ?: return@mapNotNull null
                    val number = chapterNumber(chapter["chapterNumber"].text())
                    val name = chapter["title"].text()?.trim().orEmpty()
                    Triple(number, chapter["id"].int() ?: 0, ComicChapter(
                        id = "/manhwa/$id/chapter/$slug",
                        title = listOf("Ch. $number", name).filter { it.isNotBlank() }.joinToString(" · "),
                    ))
                }.orEmpty().sortedWith(
                    compareBy<Triple<String, Int, ComicChapter>> {
                        it.first.toBigDecimalOrNull() ?: java.math.BigDecimal.ZERO
                    }.thenBy { it.second },
                ).map { it.third }
        }.orEmpty()
        val normalized = chapters.ifEmpty { parseChapters(document, id) }
        return ComicDetail(
            id = id,
            title = title,
            cover = document.select("img[data-cover]").firstOrNull { image ->
                image.attr("alt").isBlank() || image.attr("alt") == title
            }?.imageUrl()?.let { ComicImage(it, detailUrl) },
            authors = document.select("a[href^=/author/]").map { it.text() }.filter { it.isNotBlank() }.distinct(),
            description = document.selectFirst("meta[name=description]")?.attr("content"),
            status = document.select("dt, th").firstOrNull { it.text().equals("Status", ignoreCase = true) }
                ?.nextElementSibling()?.text(),
            tags = document.select("a[href^=/genre/]").map { it.text() }.filter { it.isNotBlank() }.distinct(),
            chapters = normalized,
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = absolute(chapterId)
        val body = client.get(chapterUrl, referer = source.baseUrl)
        val images = linkedMapOf<String, ComicImage>()
        READER_IMAGES.findAll(body).forEach { match ->
            val url = absolute("/uploads/${match.groupValues[1]}")
            images.putIfAbsent(url, ComicImage(url, chapterUrl))
        }
        Jsoup.parse(body, chapterUrl).select("img").forEach { image ->
            if (image.hasAttr("data-cover")) return@forEach
            val url = image.imageUrl() ?: return@forEach
            if ("/covers/" in url || "/branding/" in url) return@forEach
            if ("/uploads/" !in url && !image.hasAttr("data-page") && !image.hasAttr("data-reader-page")) {
                return@forEach
            }
            images.putIfAbsent(url, ComicImage(url, chapterUrl))
        }
        return images.values.toList()
    }

    private fun parseList(document: Document, page: Int): ComicListPage {
        val items = linkedMapOf<String, ComicSummary>()
        document.select("a[href^=/manhwa/], a[href^=https://toonz.to/manhwa/]").forEach { link ->
            val path = link.absUrl("href").toHttpUrl().encodedPath
            val id = COMIC_PATH.matchEntire(path)?.groupValues?.get(1) ?: return@forEach
            if (id in CATALOG_SLUGS || id in items) return@forEach
            val parent: Element? = link.parent()
            val cardParent: Element? = if (parent != null && parent.tagName() !in CONTAINER_TAGS) parent else null
            val image = link.selectFirst("img[data-cover]") ?: cardParent?.selectFirst("img[data-cover]")
            val heading = link.selectFirst("h3")
            if (image == null && heading == null) return@forEach
            val title = heading?.text()?.trim()
                ?: image?.attr("alt")?.trim()
                ?: link.text().trim()
            if (title.isEmpty()) return@forEach
            items[id] = ComicSummary(
                id = id,
                title = title,
                cover = image?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = link.select("div").firstOrNull { it.text().trim().startsWith("Ch.") }?.text(),
            )
        }
        val hasNext = document.select("a[href]").any { link ->
            val url = runCatching { link.absUrl("href").toHttpUrl() }.getOrNull()
            url?.queryParameter("page")?.toIntOrNull() == page + 1 &&
                (link.attr("rel").contains("next") || link.text().contains("Next", ignoreCase = true))
        }
        return ComicListPage(items.values.toList(), if (hasNext) page + 1 else null)
    }

    private fun parseChapters(document: Document, id: String): List<ComicChapter> {
        val chapters = document.select("a[href]").mapNotNull { link ->
            val path = link.absUrl("href").toHttpUrl().encodedPath
            val match = CHAPTER_PATH.matchEntire(path) ?: return@mapNotNull null
            if (match.groupValues[1] != id) return@mapNotNull null
            val number = match.groupValues[2]
            val title = link.text().trim().ifEmpty { "Ch. $number" }
            Triple(number, path, ComicChapter(path, title))
        }.distinctBy { it.second }
        return if (chapters.firstOrNull()?.first?.toBigDecimalOrNull() != null &&
            chapters.last().first.toBigDecimalOrNull() != null &&
            chapters.first().first.toBigDecimal() > chapters.last().first.toBigDecimal()
        ) {
            chapters.map { it.third }.asReversed()
        } else {
            chapters.map { it.third }
        }
    }

    private fun chapterNumber(value: String?): String = value?.toBigDecimalOrNull()
        ?.stripTrailingZeros()?.toPlainString().orEmpty()

    private suspend fun document(url: String): Document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)

    private fun absolute(path: String): String = if (path.startsWith("https://")) path else source.baseUrl + path

    private fun Element.imageUrl(): String? = sequenceOf("data-src", "src")
        .map { absUrl(it).trim() }
        .firstOrNull { it.startsWith("https://") }

    private companion object {
        val COMIC_PATH = Regex("/manhwa/([^/]+)")
        val CHAPTER_PATH = Regex("/manhwa/([^/]+)/chapter/([^/]+)")
        val READER_IMAGES = Regex("\\\\\"filename\\\\\":\\\\\"([^\\\\\"]+)\\\\\"")
        val CATALOG_SLUGS = setOf("browse", "top-rated", "most-popular", "trending", "most-favorited")
        val CONTAINER_TAGS = setOf("body", "main", "section", "nav")
    }
}
