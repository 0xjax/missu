package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element
import org.jsoup.nodes.TextNode

// NOTE: 搜索必须带 page；完整目录使用目录页脚本声明的 JSONP，不能只读首屏与末尾章节。
class Qb5NovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.QB5

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val category = filters["category"]?.toIntOrNull()?.coerceIn(0, 11) ?: 2
        val url = "${source.baseUrl}/shuku-$category-$page.html"
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val items = document.select("dl.hot > dd").mapNotNull { summary(it, url) }.distinctBy { it.id }
        val hasNext = document.select(".list_page a[href]").any { it.text().trim() == "下一页" }
        val filterOptions = document.select(".nav.w a[href^=/shuku-]").mapNotNull { anchor ->
            val id = Regex("/shuku-([0-9]+)").find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelFilterOption(id, title)
        }.distinctBy { it.id }
        val groups = if (filterOptions.isEmpty()) emptyList() else listOf(
            NovelFilterGroup("category", "分类", category.toString(), filterOptions),
        )
        return NovelListPage(items, if (hasNext) page + 1 else null, groups)
    }

    override suspend fun search(query: String, page: Int): NovelListPage {
        val url = (source.baseUrl + "/").toHttpUrl().newBuilder()
            .addQueryParameter("c", "xs")
            .addQueryParameter("a", "sou")
            .addQueryParameter("q", query)
            .addQueryParameter("page", page.toString())
            .build().toString()
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val items = document.select("dl.hot > dd").mapNotNull { summary(it, url) }.distinctBy { it.id }
        val hasNext = document.select(".list_page a[href]").any { it.text().trim() == "下一页" }
        return NovelListPage(items, if (hasNext) page + 1 else null)
    }

    override suspend fun getDetail(id: String): NovelDetail {
        require(id.matches(Regex("[0-9]+"))) { "Invalid qb5 novel" }
        val infoUrl = "${source.baseUrl}/xs-$id.html"
        val catalogUrl = "${source.baseUrl}/xs-$id/"
        val info = Jsoup.parse(client.get(infoUrl, referer = source.baseUrl), infoUrl)
        val catalog = Jsoup.parse(client.get(catalogUrl, referer = infoUrl), catalogUrl)
        val chapters = chapterElements(catalog, id).toMutableList()
        val callback = CALLBACK.find(catalog.html())?.groupValues?.get(1)
        if (callback != null) {
            val url = (source.baseUrl + "/").toHttpUrl().newBuilder()
                .addQueryParameter("c", "xs")
                .addQueryParameter("a", "list.json")
                .addQueryParameter("callback", callback)
                .addQueryParameter("book_id", id)
                .addQueryParameter("b", encodeCallback(callback))
                .build().toString()
            val response = client.get(url, referer = catalogUrl)
            val start = response.indexOf('(')
            val end = response.lastIndexOf(')')
            if (start >= 0 && end > start) {
                val content = response.substring(start + 1, end).toNovelJson().novelObject()
                    ?.get("content").novelText().orEmpty()
                val document = Jsoup.parseBodyFragment(content, catalogUrl)
                chapters += chapterElements(document, id)
            }
        }
        val book = info.selectFirst(".book")
        val metadata = book?.select("p").orEmpty().associate { element ->
            element.ownText().trim().trimEnd(':', '：') to element.selectFirst("span")?.text()?.trim().orEmpty()
        }
        return NovelDetail(
            id = id,
            title = book?.selectFirst("h1")?.text()?.trim().orEmpty(),
            cover = book?.selectFirst("img")?.let { element: Element -> image(element, infoUrl) },
            authors = listOfNotNull(metadata["作者"]).filter { it.isNotBlank() },
            description = info.selectFirst(".description")?.text()?.trim(),
            status = metadata["状态"],
            tags = listOfNotNull(metadata["类别"]).filter { it.isNotBlank() },
            chapters = chapters.distinctBy { it.id }.sortedBy { it.id.toIntOrNull() ?: 0 },
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        require(novelId.matches(Regex("[0-9]+")) && chapterId.matches(Regex("[0-9]+"))) {
            "Invalid qb5 chapter"
        }
        val url = "${source.baseUrl}/xs-$novelId/du-$chapterId.html"
        val document = Jsoup.parse(client.get(url, referer = "${source.baseUrl}/xs-$novelId/"), url)
        val content = document.selectFirst("#content")?.clone()
        val title = content?.selectFirst("h1")?.text()?.trim().orEmpty()
        content?.select("h1, script, style, #banner")?.remove()
        val paragraphs = if (content == null) {
            emptyList()
        } else if (content.select("p").isNotEmpty()) {
            content.select("p").map { it.text().trim() }.filter { it.isNotEmpty() }
        } else {
            content.select("br").forEach { it.replaceWith(TextNode("\n")) }
            content.wholeText().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        }
        return NovelContent(title, paragraphs)
    }

    private fun chapterElements(document: Document, id: String): List<NovelChapter> =
        document.select("ul.list a[href*=/xs-$id/du-]").mapNotNull { anchor ->
            val chapterId = CHAPTER_PATH.find(anchor.attr("href"))?.groupValues?.get(1)
                ?: return@mapNotNull null
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelChapter(chapterId, title)
        }

    private fun summary(row: Element, referer: String): NovelSummary? {
        val anchor = row.selectFirst("h4 a[href*=xs-]") ?: return null
        val id = BOOK_PATH.find(anchor.attr("href"))?.groupValues?.get(1) ?: return null
        val title = anchor.text().trim()
        if (title.isEmpty()) return null
        return NovelSummary(
            id = id,
            title = title,
            cover = row.selectFirst("img")?.let { element: Element -> image(element, referer) },
            subtitle = row.selectFirst("p span")?.text()?.trim(),
        )
    }

    private fun image(element: Element, referer: String): NovelImage? {
        val url = element.absUrl("src")
        return if (url.startsWith("https://")) NovelImage(url, referer) else null
    }

    private fun encodeCallback(value: String): String = buildString(value.length * 3) {
        value.forEachIndexed { index, character ->
            val code = CALLBACK_ALPHABET.indexOf(character).takeIf { it >= 0 }
                ?.let { CALLBACK_ALPHABET[(it + 3) % CALLBACK_ALPHABET.length] }
                ?: character
            append(CALLBACK_ALPHABET[(index * 7) % CALLBACK_ALPHABET.length])
            append(code)
            append(CALLBACK_ALPHABET[(index * 13) % CALLBACK_ALPHABET.length])
        }
    }

    private companion object {
        const val CALLBACK_ALPHABET = "PXhw7UT1B0a9kQDKZsjIASmOezxYG4CHo5Jyfg2b8FLpEvRr3WtVnlqMidu6cN"
        val BOOK_PATH = Regex("xs-([0-9]+)\\.html")
        val CHAPTER_PATH = Regex("du-([0-9]+)\\.html")
        val CALLBACK = Regex("var\\s+callback\\s*=\\s*['\"]([^'\"]+)['\"]")
    }
}
