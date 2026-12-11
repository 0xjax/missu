package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 全站只有 HTML；作品 ID 使用真实相对路径，所有作品均按网站分页读取，不锁名单。
class Shuku52NovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.SHUKU52

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val category = filters[BROWSE_CATEGORY]?.takeIf { id ->
            BROWSE_CATEGORIES.any { it.id == id }
        } ?: "nan"
        val filterGroup = NovelFilterGroup(
            id = BROWSE_CATEGORY,
            title = "栏目",
            selected = category,
            options = BROWSE_CATEGORIES,
        )
        if (category == "nan" && feed == NovelFeed.POPULAR) {
            if (page != 1) return NovelListPage(emptyList(), filterGroups = listOf(filterGroup))
            val url = source.baseUrl + "/nan/TuiJian.html"
            val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
            val anchors = document.select(".content h3 a[href$=.html]")
            return NovelListPage(
                items = anchors.mapNotNull { summary(it) }.distinctBy { it.id },
                filterGroups = listOf(filterGroup),
            )
        }
        val url = if (page <= 1) {
            "${source.baseUrl}/$category/"
        } else {
            "${source.baseUrl}/$category/index_$page.html"
        }
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val articleItems = document.select("article.excerpt").mapNotNull { row ->
            val anchor = row.selectFirst("header h2 a[href$=.html], h2 a[href$=.html]") ?: return@mapNotNull null
            val item = summary(anchor) ?: return@mapNotNull null
            item.copy(
                subtitle = listOfNotNull(
                    row.selectFirst(".cat")?.text()?.trim(),
                    row.selectFirst(".time")?.text()?.trim(),
                ).joinToString(" · ").ifEmpty { null },
            )
        }.distinctBy { it.id }
        val items = articleItems.ifEmpty {
            document.select(".content .hot-posts a[href$=.html], .content .relates a[href$=.html], .content h3 a[href$=.html]")
                .mapNotNull { summary(it) }
                .distinctBy { it.id }
        }
        val nextMarker = "index_${page + 1}.html"
        val hasNext = document.select(".pagination a[href], .xs-pagination a[href]")
            .any { it.attr("href").contains(nextMarker) || "下一页" in it.text() }
        return NovelListPage(
            items = items,
            nextPage = if (items.isNotEmpty() && hasNext) page + 1 else null,
            filterGroups = listOf(filterGroup),
        )
    }

    override suspend fun search(query: String, page: Int): NovelListPage = search(query, page, emptyMap())

    override suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val category = filters["category"].orEmpty()
        val sort = filters["sort"].orEmpty()
        val filtered = page > 1 || category.isNotEmpty() || sort.isNotEmpty()
        val url = (source.baseUrl + "/so/search.php").toHttpUrl().newBuilder()
            .addQueryParameter("q", query)
            .apply {
                if (filtered) {
                    addQueryParameter("m", "no")
                    addQueryParameter("f", "_all")
                    addQueryParameter("syn", "no")
                }
                if (category.isNotEmpty()) addQueryParameter("c", category)
                if (sort.isNotEmpty()) addQueryParameter("s", sort)
                if (page > 1) addQueryParameter("p", page.toString())
            }
            .build().toString()
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val items = document.select("article.excerpt").mapNotNull { row ->
            val anchor = row.selectFirst("header h2 a[href$=.html]") ?: return@mapNotNull null
            val item = summary(anchor) ?: return@mapNotNull null
            item.copy(
                title = item.title.replace(SEARCH_INDEX, ""),
                subtitle = listOfNotNull(
                    row.selectFirst(".cat")?.text()?.trim(),
                    row.selectFirst(".time")?.text()?.trim(),
                    row.selectFirst(".views")?.text()?.trim(),
                ).joinToString(" · "),
            )
        }.distinctBy { it.id }
        val hasNext = document.select(".xs-pagination a[href]").any { "下一页" in it.text() }
        return NovelListPage(
            items = items,
            nextPage = if (hasNext) page + 1 else null,
            filterGroups = searchFilters(document, category, sort),
        )
    }

    private fun searchFilters(
        document: Document,
        category: String,
        sort: String,
    ): List<NovelFilterGroup> = document.select(".search-filter .filter-item").take(2).mapIndexed { index, row ->
        val id = if (index == 0) "category" else "sort"
        val parameter = if (index == 0) "c" else "s"
        val selected = if (index == 0) category else sort
        val options = mutableListOf<NovelFilterOption>()
        row.selectFirst(".filter-links > span.current")?.text()?.trim()?.takeIf { it.isNotEmpty() }?.let {
            options += NovelFilterOption(selected, it)
        }
        row.select(".filter-links > a[href]").forEach { anchor ->
            val value = anchor.absUrl("href").toHttpUrlOrNull()?.queryParameter(parameter).orEmpty()
            val title = anchor.text().trim()
            if (title.isNotEmpty()) options += NovelFilterOption(value, title)
        }
        NovelFilterGroup(
            id = id,
            title = row.selectFirst(".filter-label")?.text()?.trim()?.trimEnd(':', '：').orEmpty(),
            selected = selected,
            options = options.distinctBy { it.id },
        )
    }.filter { it.options.isNotEmpty() }

    override suspend fun getDetail(id: String): NovelDetail {
        requireValidId(id)
        val url = bookUrl(id)
        val document = Jsoup.parse(client.get(url, referer = source.baseUrl), url)
        val heading = document.selectFirst("h1.article-title")?.text()?.trim().orEmpty()
        val chapters = document.select("article.article-content li.mulu > a[href$=.html]").mapNotNull { anchor ->
            val path = anchor.absUrl("href").toHttpUrlOrNull()?.encodedPath?.removePrefix("/")
                ?: return@mapNotNull null
            val match = PAGE_PATH.find(path) ?: return@mapNotNull null
            if (match.groupValues[1] != id) return@mapNotNull null
            val pageId = match.groupValues[2]
            val title = anchor.text().trim()
            if (title.isEmpty()) null else NovelChapter(pageId, title)
        }.distinctBy { it.id }.sortedBy { it.id.toIntOrNull() ?: 0 }
        val author = heading.substringAfter('_', "").substringBefore('【').trim()
        return NovelDetail(
            id = id,
            title = heading.substringBefore('_').trim(),
            authors = listOfNotNull(author.takeIf { it.isNotEmpty() }),
            description = document.select("article.article-content > p")
                .firstOrNull { "内容简介" in it.text() }?.text()?.trim(),
            status = if ("【完结" in heading) "完结" else null,
            chapters = chapters,
            contentUnit = NovelContentUnit.PAGES,
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        requireValidId(novelId)
        require(chapterId.matches(Regex("[0-9]+"))) { "Invalid 52shuku page" }
        val url = "${baseBookUrl(novelId)}_$chapterId.html"
        val document = Jsoup.parse(client.get(url, referer = bookUrl(novelId)), url)
        val article = document.selectFirst("article.article-content")
        article?.select(".pagination2")?.remove()
        val paragraphs = article?.select(":scope > p")?.map { it.text().trim() }
            ?.filter {
                it.isNotEmpty() && !it.startsWith("哦豁") && !it.startsWith("传送门") &&
                    !it.startsWith("Tips：")
            }
            .orEmpty()
        val heading = paragraphs.firstOrNull { CHAPTER_HEADING.containsMatchIn(it) }
            ?: document.selectFirst("h1.article-title")?.text()?.trim().orEmpty()
        return NovelContent(heading, paragraphs)
    }

    private fun summary(anchor: Element): NovelSummary? {
        val id = bookId(anchor) ?: return null
        val title = anchor.text().trim()
        if (title.isEmpty()) return null
        return NovelSummary(id = id, title = title)
    }

    private fun bookId(anchor: Element): String? {
        val url = anchor.absUrl("href").toHttpUrlOrNull() ?: return null
        if (url.host != "www.52shuku.net" && url.host != "52shuku.net") return null
        val path = url.encodedPath.removePrefix("/")
        if (!path.endsWith(".html") || PAGE_PATH.containsMatchIn(path)) return null
        val id = path.removeSuffix(".html")
        val section = id.substringBefore('/')
        if (section in EXCLUDED_SECTIONS || ".." in id) return null
        return id.takeIf { ID_PATH.matches(it) }
    }

    private fun requireValidId(id: String) {
        require(ID_PATH.matches(id) && ".." !in id && id.substringBefore('/') !in EXCLUDED_SECTIONS) {
            "Invalid 52shuku novel"
        }
    }

    private fun baseBookUrl(id: String) = "${source.baseUrl}/$id"

    private fun bookUrl(id: String) = "${baseBookUrl(id)}.html"

    private companion object {
        const val BROWSE_CATEGORY = "category"
        val BROWSE_CATEGORIES = listOf(
            NovelFilterOption("nan", "男频"),
            NovelFilterOption("wuxia", "武侠玄幻"),
            NovelFilterOption("chuanyue", "穿越重生"),
            NovelFilterOption("jiakonglishi", "军事历史"),
            NovelFilterOption("yanqing", "言情"),
            NovelFilterOption("bl", "综漫同人"),
            NovelFilterOption("xiandaidushi", "现代耽美"),
            NovelFilterOption("chongsheng", "穿越耽美"),
            NovelFilterOption("jiakong", "古架耽美"),
            NovelFilterOption("gl", "GL百合"),
        )
        val ID_PATH = Regex("[A-Za-z0-9]+(?:/[A-Za-z0-9_]+)+")
        val PAGE_PATH = Regex("(.+)_([0-9]+)\\.html$")
        val SEARCH_INDEX = Regex("^[0-9]+[.、]\\s*")
        val CHAPTER_HEADING = Regex("^(第[一二三四五六七八九十百千万零〇0-9]+章|后记|【全书完】)")
        val EXCLUDED_SECTIONS = setOf(
            "Top", "Tags", "Tags_Nan", "e", "nan", "so", "tuijian", "zuozhe",
        )
    }
}
