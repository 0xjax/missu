package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Element
import org.jsoup.nodes.TextNode

// NOTE: 最新列表使用页面直出 JSON；人气榜与搜索没有 JSON 接口，使用站点实际 HTML。
class Cool18NovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.COOL18

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage {
        if (page != 1) return NovelListPage(emptyList())
        return when (feed) {
            NovelFeed.POPULAR -> popular()
            NovelFeed.LATEST -> latest()
        }
    }

    override suspend fun search(query: String, page: Int): NovelListPage {
        if (page != 1) return NovelListPage(emptyList())
        val url = (source.baseUrl + "/index.php").toHttpUrl().newBuilder()
            .addQueryParameter("action", "search")
            .addQueryParameter("bbsdr", "bbs4")
            .addQueryParameter("act", "threadsearch")
            .addQueryParameter("app", "forum")
            .addQueryParameter("keywords", query)
            .build()
        val document = Jsoup.parse(client.get(url.toString(), referer = source.baseUrl), url.toString())
        val items = document.select("section.section ul.thread-list > li").mapNotNull { row ->
            val anchor = row.selectFirst("a[href*=threadview][href*=tid=]") ?: return@mapNotNull null
            summary(anchor, listOfNotNull(row.selectFirst("font")?.text(), row.selectFirst("i")?.text()))
        }.distinctBy { it.id }
        return NovelListPage(items)
    }

    override suspend fun getDetail(id: String): NovelDetail {
        val url = threadUrl(id)
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val title = document.selectFirst("h1.main-title")?.text()?.trim()
            ?: document.selectFirst("meta[property=og:title]")?.attr("content")?.trim().orEmpty()
        val author = AUTHOR.find(title)?.groupValues?.get(1)?.trim()
        return NovelDetail(
            id = id,
            title = title,
            authors = listOfNotNull(author),
            chapters = listOf(NovelChapter(id, title.ifBlank { id })),
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        val url = threadUrl(chapterId.ifBlank { novelId })
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val title = document.selectFirst("h1.main-title")?.text()?.trim().orEmpty()
        val pre = document.selectFirst("#content-section pre")
        val paragraphs = pre?.let(::paragraphs).orEmpty().deduplicatedHalf()
        return NovelContent(title, paragraphs)
    }

    private suspend fun popular(): NovelListPage {
        val url = source.baseUrl + "/index.php?app=forum&act=hot"
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val items = document.select(".rank-table tbody tr").mapNotNull { row ->
            val anchor = row.selectFirst("td.title-col a[href*=threadview]") ?: return@mapNotNull null
            summary(anchor, listOfNotNull(row.selectFirst("td.title-col i")?.text()))
        }.distinctBy { it.id }
        return NovelListPage(items)
    }

    private suspend fun latest(): NovelListPage {
        val url = source.baseUrl + "/"
        val html = client.get(url, referer = source.baseUrl)
        val marker = "const _PageData = "
        val start = html.indexOf(marker).takeIf { it >= 0 }?.plus(marker.length) ?: return NovelListPage(emptyList())
        val end = html.indexOf("];", start).takeIf { it >= start } ?: return NovelListPage(emptyList())
        val array = html.substring(start, end + 1).toNovelJson().novelArray()
        val items = array?.mapNotNull { element ->
            val item = element.novelObject() ?: return@mapNotNull null
            if (item["rootid"].novelText() != "0") return@mapNotNull null
            val id = item["tid"].novelText()?.trim().orEmpty()
            val title = item["subject"].novelText()?.let { Jsoup.parseBodyFragment(it).text() }?.trim().orEmpty()
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            NovelSummary(
                id = id,
                title = title,
                subtitle = listOfNotNull(
                    item["username"].novelText(),
                    item["dateline"].novelText(),
                    item["type"].novelText()?.takeIf { it.isNotBlank() },
                ).joinToString(" · "),
            )
        }.orEmpty()
        return NovelListPage(items)
    }

    private fun summary(anchor: Element, metadata: List<String>): NovelSummary? {
        val id = TID.find(anchor.attr("href"))?.groupValues?.get(1) ?: return null
        val title = anchor.text().trim()
        if (title.isEmpty()) return null
        return NovelSummary(id, title, subtitle = metadata.filter { it.isNotBlank() }.joinToString(" · "))
    }

    private fun paragraphs(pre: Element): List<String> {
        val copy = pre.clone()
        copy.select("br").forEach { it.replaceWith(TextNode("\n")) }
        copy.select("p").forEach { it.replaceWith(TextNode("\n")) }
        return copy.wholeText().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
    }

    private fun List<String>.deduplicatedHalf(): List<String> {
        if (size < 2 || size % 2 != 0) return this
        val half = size / 2
        return if (take(half) == drop(half)) take(half) else this
    }

    private fun threadUrl(id: String) = source.baseUrl + "/index.php?app=forum&act=threadview&tid=$id"

    private companion object {
        val TID = Regex("[?&]tid=(\\d+)")
        val AUTHOR = Regex("作者\\s*[:：]\\s*([^】（(\\[·]+)")
    }
}
