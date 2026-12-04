package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element
import org.jsoup.nodes.TextNode

// NOTE: 列表、搜索、详情与正文均为服务端直出 HTML；封面按站点 referrerpolicy 不带 Referer。
class CzbooksNovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.CZBOOKS

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val category = filters["category"].orEmpty().ifEmpty { "xianxia" }
        val path = when (feed) {
            NovelFeed.POPULAR -> if (page == 1) "/c/$category/total" else "/c/$category/total/$page"
            NovelFeed.LATEST -> if (page == 1) "/c/$category" else "/c/$category/$page"
        }
        val url = source.baseUrl + path
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val filterOptions = document.select(".site-desktop-menu a[href*=/c/]").mapNotNull { anchor ->
            val id = Regex("/c/([A-Za-z0-9]+)").find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            if (id in EXCLUDED_CATEGORIES) return@mapNotNull null
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelFilterOption(id, title)
        }.distinctBy { it.id }
        val groups = if (filterOptions.isEmpty()) emptyList() else listOf(
            NovelFilterGroup("category", "分類", category, filterOptions),
        )
        return listPage(document, page).copy(filterGroups = groups)
    }

    override suspend fun search(query: String, page: Int): NovelListPage {
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addPathSegment("s")
            .addPathSegment(query)
            .addPathSegment(page.toString())
            .build().toString()
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        return listPage(document, page)
    }

    override suspend fun getDetail(id: String): NovelDetail {
        require(id.matches(Regex("[A-Za-z0-9]+"))) { "Invalid czbooks novel" }
        val url = bookUrl(id)
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val title = document.selectFirst(".novel-detail .info h1.title")?.text()?.trim().orEmpty()
            .removeSurrounding("《", "》")
        val chapters = document.select("#chapter-list a[href*=/n/$id/]").mapNotNull { anchor ->
            val chapterId = CHAPTER_PATH.find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            val chapterTitle = anchor.text().trim()
            if (chapterTitle.isEmpty()) null else NovelChapter(chapterId, chapterTitle)
        }.distinctBy { it.id }
        val descriptionElement = document.selectFirst(".novel-detail .description")?.clone()
        descriptionElement?.select("br")?.forEach { it.replaceWith(TextNode("\n")) }
        val description = descriptionElement?.wholeText()?.trim()?.removePrefix(";")?.trim()
        val status = document.select(".novel-detail .state tr").firstOrNull {
            it.selectFirst("td")?.text()?.trim() == "連載狀態"
        }?.select("td")?.getOrNull(1)?.text()?.trim()
        return NovelDetail(
            id = id,
            title = title,
            cover = document.selectFirst(".novel-detail .thumbnail img")?.let { element: Element -> image(element) },
            authors = listOfNotNull(document.selectFirst(".novel-detail .author a")?.text()?.trim())
                .filter { it.isNotEmpty() },
            description = description,
            status = status,
            tags = listOfNotNull(document.selectFirst("#novel-category")?.text()?.trim()).filter { it.isNotEmpty() },
            chapters = chapters,
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        require(novelId.matches(Regex("[A-Za-z0-9]+")) && chapterId.matches(Regex("[A-Za-z0-9]+"))) {
            "Invalid czbooks chapter"
        }
        val url = "${bookUrl(novelId)}/$chapterId"
        val document = Jsoup.parse(client.get(url, referer = bookUrl(novelId)), url)
        val content = document.selectFirst(".chapter-detail .content")?.clone()
        content?.select("script, style")?.remove()
        val paragraphs = if (content == null) {
            emptyList()
        } else if (content.select("p").isNotEmpty()) {
            content.select("p").map { it.text().trim() }.filter { it.isNotEmpty() }
        } else {
            content.select("br").forEach { it.replaceWith(TextNode("\n")) }
            content.wholeText().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        }
        val title = document.selectFirst(".chapter-detail h1.name")?.text()?.trim().orEmpty()
            .replace(CHAPTER_BOOK_PREFIX, "")
        return NovelContent(title, paragraphs)
    }

    private fun listPage(document: Document, page: Int): NovelListPage {
        val items = document.select("ul.novel-list > li.novel-item-wrapper").mapNotNull { row ->
            val anchor = row.selectFirst("a[href*=/n/]") ?: return@mapNotNull null
            val id = BOOK_PATH.find(anchor.attr("href"))?.groupValues?.get(1) ?: return@mapNotNull null
            val title = row.selectFirst(".novel-item-title")?.let { element: Element ->
                element.attr("title").ifBlank { element.text() }.trim()
            }.orEmpty()
            if (title.isEmpty()) return@mapNotNull null
            NovelSummary(
                id = id,
                title = title,
                cover = row.selectFirst(".novel-item-thumbnail img")?.let { element: Element -> image(element) },
                subtitle = listOfNotNull(
                    row.selectFirst(".novel-item-author")?.text()?.trim()?.removePrefix("作者:")?.trim(),
                    row.selectFirst(".novel-item-newest-chapter")?.text()?.trim(),
                ).filter { it.isNotEmpty() }.joinToString(" · "),
            )
        }.distinctBy { it.id }
        val hasNext = document.select("ul.paginate a[href]").any {
            it.attr("href").trimEnd('/').endsWith("/${page + 1}")
        }
        return NovelListPage(items, if (hasNext) page + 1 else null)
    }

    private fun image(element: Element): NovelImage? {
        val url = element.absUrl("src")
        if (!url.startsWith("https://") || "default_no_thumbnail" in url || "nocover" in url) return null
        return NovelImage(url)
    }

    private fun bookUrl(id: String) = "${source.baseUrl}/n/$id"

    private companion object {
        val BOOK_PATH = Regex("/n/([A-Za-z0-9]+)")
        val CHAPTER_PATH = Regex("/n/[A-Za-z0-9]+/([A-Za-z0-9]+)")
        val CHAPTER_BOOK_PREFIX = Regex("^《[^》]+》\\s*")
        val EXCLUDED_CATEGORIES = setOf("normal", "all", "favorite", "finish", "hot", "creator")
    }
}
