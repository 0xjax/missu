package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element
import org.jsoup.nodes.TextNode

// NOTE: 搜索、榜单与详情没有公开 JSON；目录优先使用页面实际调用的 clist JSON，正文消费 HTML。
class IxdzsNovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.IXDZS

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage {
        val path = when (feed) {
            NovelFeed.POPULAR -> "/hot/month/"
            NovelFeed.LATEST -> "/new/"
        }
        val url = (source.baseUrl + path).toHttpUrl().newBuilder()
            .addQueryParameter("page", page.toString())
            .build().toString()
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        return listPage(document, url, page)
    }

    override suspend fun search(query: String, page: Int): NovelListPage {
        val url = (source.baseUrl + "/bsearch").toHttpUrl().newBuilder()
            .addQueryParameter("q", query)
            .addQueryParameter("page", page.toString())
            .build().toString()
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        return listPage(document, url, page)
    }

    override suspend fun getDetail(id: String): NovelDetail {
        require(id.matches(Regex("[0-9]+"))) { "Invalid ixdzs novel" }
        val url = bookUrl(id)
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val response = client.postForm(
            url = source.baseUrl + "/novel/clist/",
            fields = mapOf("bid" to id),
            referer = url,
            accept = "application/json",
            headers = mapOf("X-Requested-With" to "XMLHttpRequest"),
        )
        val root = response.toNovelJson().novelObject()
        val chapters = root?.get("data").novelArray()?.mapNotNull { element ->
            val item = element.novelObject() ?: return@mapNotNull null
            if (item["ctype"].novelInt() == 1) return@mapNotNull null
            val order = item["ordernum"].novelInt() ?: return@mapNotNull null
            val title = item["title"].novelText()?.trim().orEmpty()
            if (title.isEmpty()) null else NovelChapter(order.toString(), title)
        }.orEmpty().distinctBy { it.id }.ifEmpty {
            htmlChapters(document, id)
        }
        val title = document.selectFirst(".n-text h1")?.text()?.trim().orEmpty()
            .ifBlank { document.title().substringBefore('-').removeSuffix("封面").trim() }
        return NovelDetail(
            id = id,
            title = title,
            cover = detailCover(document, url),
            authors = document.select(".bauthor a").map { it.text().trim() }
                .filter { it.isNotEmpty() }.distinct(),
            description = document.selectFirst("#intro")?.text()?.trim(),
            status = STATUS.find(document.select(".n-text, .book-info").text())?.value,
            tags = document.select(".tags a").map { it.text().trim() }.filter { it.isNotEmpty() },
            chapters = chapters,
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        require(novelId.matches(Regex("[0-9]+")) && chapterId.matches(Regex("[0-9]+"))) {
            "Invalid ixdzs chapter"
        }
        val url = "${bookUrl(novelId)}p$chapterId.html"
        var html = client.get(url, referer = bookUrl(novelId))
        val token = TOKEN.find(html)?.groupValues?.get(1)
        if (token != null) {
            val challengeUrl = url.toHttpUrl().newBuilder().addQueryParameter("challenge", token).build()
            html = client.get(challengeUrl.toString(), referer = url)
        }
        val document = Jsoup.parse(html, url)
        val content = document.select("section").maxByOrNull { it.text().length }?.clone()
        content?.select("script, style, .ad, .ads")?.remove()
        val paragraphs = if (content == null) {
            emptyList()
        } else if (content.select("p").isNotEmpty()) {
            content.select("p").map { it.text().trim() }.filter { it.isNotEmpty() }
        } else {
            content.select("br").forEach { it.replaceWith(TextNode("\n")) }
            content.wholeText().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        }
        val title = document.selectFirst("h1")?.text()?.trim().orEmpty()
            .ifBlank { document.title().substringBefore('_').trim() }
        return NovelContent(title, paragraphs)
    }

    private fun listPage(document: Document, referer: String, page: Int): NovelListPage {
        val items = document.select(".u-list li").mapNotNull { row ->
            val anchor = row.select("a[href*=/read/]").firstOrNull {
                it.attr("title").isNotBlank() || it.text().isNotBlank()
            } ?: return@mapNotNull null
            val id = BOOK_PATH.find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            val title = anchor.attr("title").ifBlank { anchor.text() }.trim()
            if (title.isEmpty()) return@mapNotNull null
            NovelSummary(
                id = id,
                title = title,
                cover = row.selectFirst("img")?.let { element: Element -> image(element, referer) },
                subtitle = listOfNotNull(
                    row.selectFirst(".bauthor a")?.text()?.trim(),
                    row.selectFirst(".l-chapter")?.text()?.trim(),
                    row.selectFirst(".size")?.text()?.trim(),
                ).filter { it.isNotEmpty() }.joinToString(" · "),
            )
        }.distinctBy { it.id }
        val hasNext = document.select(".pagination a, .pages a, .page a")
            .any { it.text().trim() == "下一页" }
        return NovelListPage(items, if (hasNext) page + 1 else null)
    }

    private fun htmlChapters(document: Document, id: String): List<NovelChapter> =
        document.select("a[href*=/read/$id/p]").mapNotNull { anchor ->
            val order = CHAPTER_PATH.find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelChapter(order, title)
        }.distinctBy { it.id }.sortedBy { it.id.toIntOrNull() ?: 0 }

    private fun detailCover(document: Document, referer: String): NovelImage? {
        document.selectFirst("meta[property=og:image]")?.attr("content")?.let { raw ->
            if (raw.isNotBlank() && "nopic" !in raw) return NovelImage(raw, referer)
        }
        val element = document.selectFirst(".n-img img, .book-img img, .cover img, .bimage img")
            ?: document.select("img").firstOrNull { "ixdzs" in it.absUrl("src") }
        return element?.let { imageElement: Element -> image(imageElement, referer) }
    }

    private fun image(element: Element, referer: String): NovelImage? {
        val url = element.absUrl("data-src").ifBlank { element.absUrl("src") }
        if (!url.startsWith("https://") || "nopic" in url || "nocover" in url) return null
        return NovelImage(url, referer)
    }

    private fun bookUrl(id: String) = "${source.baseUrl}/read/$id/"

    private companion object {
        val BOOK_PATH = Regex("/read/([0-9]+)/?")
        val CHAPTER_PATH = Regex("/p([0-9]+)\\.html")
        val STATUS = Regex("已完结|连载中")
        val TOKEN = Regex("token\\s*=\\s*[\"']([^\"']+)[\"']")
    }
}
