package app.missu.data.comic

import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 搜索 JSON 没有封面字段，需从作品详情 HTML 补取；列表和阅读也解析直出 HTML，章节走 ajax/chapters。
class ManhwaDenApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.MANHWADEN

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage =
        getComics(feed, page, category?.let { mapOf(FILTER_GENRE to it) }.orEmpty())

    override suspend fun getComics(
        feed: ComicFeed,
        page: Int,
        filters: Map<String, String>,
    ): ComicListPage {
        val genre = filters[FILTER_GENRE].orEmpty().takeIf { id ->
            id.isNotEmpty() && GENRES.any { it.id == id }
        }.orEmpty()
        val order = if (feed == ComicFeed.POPULAR) "views" else "latest"
        val url = if (genre.isEmpty()) {
            listUrl(page, "m_orderby" to order)
        } else {
            val base = if (page <= 1) {
                "${source.baseUrl}/manga-genre/$genre/"
            } else {
                "${source.baseUrl}/manga-genre/$genre/page/$page/"
            }
            base.toHttpUrl().newBuilder()
                .addQueryParameter("m_orderby", order)
                .build()
                .toString()
        }
        val filterGroups = listOf(
            ComicFilterGroup(
                id = FILTER_GENRE,
                title = "Genre",
                selected = genre,
                options = GENRES,
                primary = true,
            ),
        )
        return parseList(document(url), page).copy(filterGroups = filterGroups)
    }

    override suspend fun search(query: String, page: Int): ComicListPage {
        if (page > 1) return ComicListPage(emptyList())
        val body = client.postForm(
            AJAX_URL,
            mapOf("action" to "wp-manga-search-manga", "title" to query),
            referer = source.baseUrl,
            accept = "application/json",
        )
        val items = body.toJsonElement().obj()?.get("data").array()?.mapNotNull { item ->
            val result = item.obj() ?: return@mapNotNull null
            val path = result["url"].text() ?: return@mapNotNull null
            val id = MANGA_PATH.find(path)?.groupValues?.get(1) ?: return@mapNotNull null
            ComicSummary(id = id, title = result["title"].text().orEmpty())
        }.orEmpty()
        val itemsWithCovers = coroutineScope {
            items.map { item ->
                async {
                    val detailUrl = absolute("/manga/${item.id}/")
                    val cover = document(detailUrl).selectFirst(".summary_image img")?.imageUrl()
                    item.copy(cover = cover?.let { ComicImage(it, detailUrl) })
                }
            }.awaitAll()
        }
        return ComicListPage(itemsWithCovers)
    }

    override suspend fun getDetail(id: String): ComicDetail {
        val detailUrl = absolute("/manga/$id/")
        val document = document(detailUrl)
        val chapters = Jsoup.parse(
            client.postForm("$detailUrl$CHAPTER_ENDPOINT", emptyMap(), referer = detailUrl),
            detailUrl,
        ).select("li.wp-manga-chapter a[href]").mapNotNull { link ->
            val path = link.absUrl("href").toHttpUrl().encodedPath
            ComicChapter(path, link.text().trim())
        }.asReversed()
        return ComicDetail(
            id = id,
            title = document.selectFirst(".profile-manga .post-title h1")?.text().orEmpty(),
            cover = document.selectFirst(".summary_image img")?.imageUrl()?.let { ComicImage(it, detailUrl) },
            authors = metadata(document, "Author"),
            description = document.selectFirst(".description-summary .summary__content")?.text(),
            status = document.selectFirst(".post-status .post-content_item:last-child .summary-content")?.text(),
            tags = document.select(".genres-content a, .tags-content a").map { it.text() }.distinct(),
            chapters = chapters,
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = absolute(chapterId)
        return document(chapterUrl).select(".reading-content img").mapNotNull { image ->
            image.imageUrl()?.let { ComicImage(it, chapterUrl) }
        }
    }

    private fun parseList(document: Document, page: Int): ComicListPage {
        val items = linkedMapOf<String, ComicSummary>()
        document.select(".page-content-listing .page-item-detail, .search-wrap .c-blog_item").forEach { card ->
            val link = card.selectFirst(".post-title a[href*=/manga/], .item-thumb a[href*=/manga/], .c-blog__thumbnail a[href*=/manga/]")
                ?: return@forEach
            val id = MANGA_PATH.find(link.attr("href"))?.groupValues?.get(1) ?: return@forEach
            val image = card.selectFirst("img")
            val title = card.selectFirst(".post-title")?.text()?.trim()
                ?: image?.attr("alt")?.trim()
                ?: link.attr("title").trim()
            if (title.isEmpty() || id in items) return@forEach
            items[id] = ComicSummary(
                id = id,
                title = title,
                cover = image?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = card.selectFirst(".list-chapter .chapter a")?.text()?.trim(),
            )
        }
        val hasNext = document.selectFirst(".wp-pagenavi a[rel=next], .navigation a[rel=next]") != null
        return ComicListPage(items.values.toList(), if (hasNext) page + 1 else null)
    }

    private fun metadata(document: Document, heading: String): List<String> =
        document.select(".post-content_item").firstOrNull { item ->
            item.selectFirst(".summary-heading")?.text()?.contains(heading, ignoreCase = true) == true
        }?.select(".summary-content a")?.map { it.text() }.orEmpty()

    private fun listUrl(page: Int, query: Pair<String, String>): String = source.baseUrl.toHttpUrl().newBuilder()
        .apply { if (page > 1) addPathSegment("page").addPathSegment(page.toString()).addPathSegment("") }
        .addQueryParameter(query.first, query.second)
        .build()
        .toString()

    private suspend fun document(url: String): Document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)

    private fun absolute(path: String): String = if (path.startsWith("https://")) path else source.baseUrl + path

    private fun Element.imageUrl(): String? = sequenceOf("data-src", "src")
        .map { absUrl(it).trim() }
        .firstOrNull { it.startsWith("https://") && !it.endsWith("/dflazy.jpg") }

    private companion object {
        const val FILTER_GENRE = "genre"
        val GENRES = listOf(
            ComicFilterOption("", "All"),
            ComicFilterOption("manhwa", "Manhwa"),
            ComicFilterOption("action", "Action"),
            ComicFilterOption("fantasy", "Fantasy"),
            ComicFilterOption("romance", "Romance"),
            ComicFilterOption("drama", "Drama"),
            ComicFilterOption("supernatural", "Supernatural"),
            ComicFilterOption("mature", "Mature"),
            ComicFilterOption("adult", "Adult"),
        )
        const val CHAPTER_ENDPOINT = "ajax/chapters/"
        const val AJAX_URL = "https://www.manhwaden.com/wp-admin/admin-ajax.php"
        val MANGA_PATH = Regex("/manga/([^/]+)/")
    }
}
