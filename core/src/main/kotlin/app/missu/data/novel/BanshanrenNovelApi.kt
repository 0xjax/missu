package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 搜索使用站点 search.js 声明的 JSON；其余页面没有对应 JSON，消费服务端直出 HTML。
class BanshanrenNovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.BANSHANREN

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val effectiveFilters = if ("sort" in filters) {
            filters
        } else {
            filters + ("sort" to if (feed == NovelFeed.POPULAR) "3" else "2")
        }
        val path = browsePath(page, effectiveFilters)
        val url = source.baseUrl + path
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val items = document.select("ul.novel_list").filterNot { it.hasClass("search_hot_box") }
            .flatMap { it.select(":scope > li.novel_li") }
            .mapNotNull(::summary)
            .distinctBy { it.id }
        val next = if (document.selectFirst(".pagination_box a[title=下一页]") != null) {
            page + 1
        } else {
            null
        }
        return NovelListPage(
            items = items,
            nextPage = next,
            filterGroups = parseFilters(document, path),
        )
    }

    override suspend fun search(query: String, page: Int): NovelListPage {
        val url = (source.baseUrl + "/api/search").toHttpUrl().newBuilder()
            .addQueryParameter("keyword", query)
            .addQueryParameter("page", page.toString())
            .build()
        val root = client.get(url.toString(), referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val model = root?.get("model").novelObject()
        val items = model?.get("data").novelArray()?.mapNotNull { element ->
            val item = element.novelObject() ?: return@mapNotNull null
            val id = item["slug"].novelText()?.trim().orEmpty()
            val title = item["title"].novelText()?.trim().orEmpty()
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            NovelSummary(
                id = id,
                title = title,
                cover = item["coverUrl"].novelText()?.let { coverImage(it, url.toString()) },
                subtitle = listOfNotNull(
                    item["authors"].novelText(),
                    item["latestUpdate"].novelText(),
                ).filter { it.isNotBlank() }.joinToString(" · "),
            )
        }.orEmpty()
        val current = model?.get("currentPage").novelInt() ?: page
        val total = model?.get("totalPage").novelInt() ?: current
        return NovelListPage(items, if (current < total) current + 1 else null)
    }

    override suspend fun getDetail(id: String): NovelDetail {
        val url = "${source.baseUrl}/novel/$id"
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val box = document.selectFirst("div.novel_box")
        val title = box?.selectFirst(".novel_title_box h1")?.text()?.trim().orEmpty()
        val chapters = document.select(".catalog_box ul.chapter_list a[href^=/novel/$id/]")
            .mapNotNull { anchor ->
                val href = anchor.attr("href")
                val chapterId = href.substringAfterLast('/').trim()
                val chapterTitle = anchor.attr("title").ifBlank { anchor.text() }.trim()
                if (chapterId.isEmpty() || chapterTitle.isEmpty()) null else NovelChapter(chapterId, chapterTitle)
            }
            .distinctBy { it.id }
        return NovelDetail(
            id = id,
            title = title,
            cover = box?.selectFirst(".novel_brief_box .cover_box img")
                ?.let { element: Element -> image(element, url) },
            authors = listOfNotNull(
                box?.selectFirst(".novel_title_box .info_box span[title=作者]")?.text()?.trim(),
            ).filter { it.isNotEmpty() },
            description = box?.selectFirst(".novel_intro_box.pc > p:not(.hl)")?.text()?.trim(),
            status = box?.selectFirst(".novel_summary_box.pc .serializing")?.text()?.trim(),
            tags = box?.select(".novel_tag_list.pc a")?.map { it.text().trim() }?.filter { it.isNotEmpty() }.orEmpty(),
            chapters = chapters,
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        val url = "${source.baseUrl}/novel/$novelId/$chapterId"
        val document = Jsoup.parse(client.get(url, referer = "${source.baseUrl}/novel/$novelId"), url)
        val content = document.selectFirst(".chapter_content_box")
        content?.select(".z")?.remove()
        return NovelContent(
            title = content?.selectFirst(":scope > h2")?.text()?.trim().orEmpty(),
            paragraphs = content?.select(":scope > p")?.map { it.text().trim() }
                ?.filter { it.isNotEmpty() }.orEmpty(),
        )
    }

    private fun browsePath(page: Int, filters: Map<String, String>): String {
        val values = FILTER_IDS.mapIndexed { index, id -> filters[id] ?: FILTER_DEFAULTS[index] }
        return "/all/${values.joinToString("-")}-$page/"
    }

    private fun parseFilters(document: Document, path: String): List<NovelFilterGroup> {
        val selected = pathValues(path)
        val groups = mutableListOf<NovelFilterGroup>()
        val tagBox = document.select(".tag_box").firstOrNull { it.select(":scope > div").isNotEmpty() }
        tagBox?.select(":scope > div").orEmpty().take(5).forEachIndexed { index, row ->
            val anchors = row.select(":scope > span a[href^=/all/], :scope > ul a[href^=/all/]")
            groups += NovelFilterGroup(
                id = FILTER_IDS[index],
                title = FILTER_TITLES[index],
                selected = selected.getOrElse(index) { "0" },
                options = filterOptions(anchors, index),
            )
        }
        groups += NovelFilterGroup(
            id = "sort",
            title = "排序",
            selected = selected.getOrElse(6) { "1" },
            options = filterOptions(document.select(".filter_box .select_box a[href^=/all/]"), 6),
        )
        groups += NovelFilterGroup(
            id = "tag",
            title = "标签",
            selected = selected.getOrElse(5) { "0" },
            options = filterOptions(document.select(".tag_filter_box .tag_box a[href^=/all/]"), 5),
        )
        return groups.filter { it.options.isNotEmpty() }
    }

    private fun filterOptions(anchors: List<Element>, index: Int): List<NovelFilterOption> =
        anchors.mapNotNull { anchor ->
            val id = pathValues(anchor.attr("href")).getOrNull(index) ?: return@mapNotNull null
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelFilterOption(id, title)
        }.distinctBy { it.id }

    private fun pathValues(path: String): List<String> =
        path.substringAfter("/all/", "").trim('/').split('-').filter { it.isNotEmpty() }

    private fun summary(item: Element): NovelSummary? {
        val anchor = item.selectFirst("a.title[href^=/novel/]") ?: return null
        val id = anchor.attr("href").removePrefix("/novel/").trim('/')
        val title = anchor.text().trim()
        if (id.isEmpty() || title.isEmpty()) return null
        val url = source.baseUrl + anchor.attr("href")
        val infoLines = item.select(".info_box").map { it.text().trim() }.filter { it.isNotEmpty() }
        val rating = infoLines.firstOrNull { it.startsWith("推荐度") }
        val subtitle = infoLines.filterNot { it.startsWith("推荐度") }
            .joinToString(" · ")
            .ifEmpty { null }
        val tags = item.select("ul.category_list li a")
            .map { it.text().trim() }
            .filter { it.isNotEmpty() }
            .distinct()
            .take(5)
        val description = item.selectFirst(".novel_intro_box p")?.text()?.trim()?.ifEmpty { null }
        return NovelSummary(
            id = id,
            title = title,
            cover = item.selectFirst(".cover_box img")?.let { element: Element -> image(element, url) },
            subtitle = subtitle,
            tags = tags,
            description = description,
            badge = rating,
        )
    }

    private fun image(element: Element, referer: String): NovelImage? {
        val url = element.attr("data-src").takeIf { it.startsWith("https://") }
            ?: element.attr("src").takeIf { it.startsWith("https://") && !it.endsWith("/loading.jpg") }
            ?: return null
        return coverImage(url, referer)
    }

    /**
     * 为加密封面追加 `#bsr-v1` 缓存键版本片段：HTTP 请求会自动忽略 fragment，
     * 但 Coil 磁盘/内存缓存会据此绕过旧版本遗留的未解密 200 密文缓存。
     */
    private fun coverImage(url: String, referer: String): NovelImage {
        val tagged = if ("swiftpipe.net/image/" in url && '#' !in url) "$url#bsr-v1" else url
        return NovelImage(tagged, referer)
    }

    private companion object {
        val FILTER_IDS = listOf("channel", "category", "age", "status", "length", "tag", "sort")
        val FILTER_TITLES = listOf("频道", "分类", "年龄", "状态", "字数", "标签", "排序")
        val FILTER_DEFAULTS = listOf("0", "0", "0", "0", "0", "0", "1")
    }
}
