package app.missu.data.comic

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 目录与详情元数据直出 HTML；加载更多按钮的脚本使用 JSON POST 一次返回全量章节，阅读页只消费 num/pasd 配置。
class DingManhuaApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.DINGMANHUA

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage =
        getComics(feed, page, category?.let { mapOf(FILTER_CATEGORY to it) }.orEmpty())

    override suspend fun getComics(
        feed: ComicFeed,
        page: Int,
        filters: Map<String, String>,
    ): ComicListPage {
        val selectedCat = filters[FILTER_CATEGORY]?.takeIf { id ->
            CATEGORIES.any { it.id == id }
        } ?: "0"
        val selectedTag = filters[FILTER_TAG]?.takeIf { id ->
            TAGS.any { it.id == id }
        } ?: "0"
        val filterGroups = listOf(
            ComicFilterGroup(
                id = FILTER_CATEGORY,
                title = "地区",
                selected = selectedCat,
                options = CATEGORIES,
                primary = true,
            ),
            ComicFilterGroup(
                id = FILTER_TAG,
                title = "题材",
                selected = selectedTag,
                options = TAGS,
                primary = false,
            ),
        )
        if (selectedCat != "0" || selectedTag != "0") {
            val url = source.baseUrl.toHttpUrl().newBuilder()
                .addPathSegment("sort")
                .addQueryParameter("category", selectedCat)
                .addQueryParameter("tag", selectedTag)
                .apply { if (page > 1) addQueryParameter("page", page.toString()) }
                .build()
            val document = document(url.toString())
            val items = document.select(".manga-grid .manga-card").mapNotNull { card ->
                val link = card.selectFirst("a[href*=/comic/]") ?: return@mapNotNull null
                val id = COMIC_PATH.find(link.attr("href"))?.groupValues?.get(1) ?: return@mapNotNull null
                val title = card.selectFirst(".manga-title")?.text()?.trim()
                    ?: card.selectFirst("img")?.attr("alt")?.trim().orEmpty()
                if (title.isEmpty()) return@mapNotNull null
                ComicSummary(
                    id = id,
                    title = title,
                    cover = card.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                    subtitle = card.selectFirst(".chapter-badge")?.text(),
                )
            }.distinctBy { it.id }
            return ComicListPage(items, if (hasNext(document)) page + 1 else null, filterGroups)
        }
        if (feed == ComicFeed.POPULAR) {
            if (page > 1) return ComicListPage(emptyList(), filterGroups = filterGroups)
            val document = document(source.baseUrl)
            val popular = document.select("section.section").firstOrNull { section ->
                section.selectFirst(".section-head h2")?.text()?.trim() == "本周热门"
            }
            val items = popular?.select(".manga-grid .manga-card").orEmpty().mapNotNull { card ->
                val link = card.selectFirst("a[href*=/comic/]") ?: return@mapNotNull null
                val id = COMIC_PATH.find(link.attr("href"))?.groupValues?.get(1) ?: return@mapNotNull null
                val title = card.selectFirst(".manga-title")?.text()?.trim().orEmpty()
                if (title.isEmpty()) return@mapNotNull null
                ComicSummary(
                    id = id,
                    title = title,
                    cover = card.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                    subtitle = card.selectFirst(".chapter-badge")?.text(),
                )
            }.distinctBy { it.id }
            return ComicListPage(items, filterGroups = filterGroups)
        }
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addPathSegment("new")
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
        val document = document(url.toString())
        val items = document.select(".update-columns a.update-item").mapNotNull { card ->
            val id = COMIC_PATH.find(card.attr("href"))?.groupValues?.get(1) ?: return@mapNotNull null
            val title = card.selectFirst(".update-copy strong")?.text()?.trim().orEmpty()
            if (title.isEmpty()) return@mapNotNull null
            ComicSummary(
                id = id,
                title = title,
                cover = card.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = card.selectFirst(".update-copy span")?.text(),
            )
        }.distinctBy { it.id }
        return ComicListPage(items, if (hasNext(document)) page + 1 else null, filterGroups)
    }

    override suspend fun search(query: String, page: Int): ComicListPage {
        val url = source.baseUrl.toHttpUrl().newBuilder()
            .addPathSegment("search")
            .addQueryParameter("query", query)
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
        val document = document(url.toString())
        val items = document.select(".manga-grid .manga-card").mapNotNull { card ->
            val link = card.selectFirst("a[href*=/comic/]") ?: return@mapNotNull null
            val id = COMIC_PATH.find(link.attr("href"))?.groupValues?.get(1) ?: return@mapNotNull null
            val title = card.selectFirst(".manga-title")?.text()?.trim()
                ?: card.selectFirst("img")?.attr("alt")?.trim().orEmpty()
            if (title.isEmpty()) return@mapNotNull null
            ComicSummary(
                id = id,
                title = title,
                cover = card.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = card.selectFirst(".chapter-badge")?.text(),
            )
        }.distinctBy { it.id }
        return ComicListPage(items, if (hasNext(document)) page + 1 else null)
    }

    override suspend fun getDetail(id: String): ComicDetail {
        val document = document("${source.baseUrl}/comic/$id.html")
        val initialChapters = document.select("#chaptersGrid > a[href*=/chapter/]").mapNotNull { link ->
            val path = link.attr("href").takeIf { it.isNotBlank() } ?: return@mapNotNull null
            ComicChapter(path, link.selectFirst(".chapter-title")?.text()?.trim().orEmpty())
        }.distinctBy { it.id }.asReversed()
        val chapters = if (document.selectFirst("#loadMoreBtn") != null) {
            val body = client.postJson(
                "${source.baseUrl}/comic/$id",
                referer = "${source.baseUrl}/comic/$id.html",
            )
            val complete = body.toJsonElement().obj()?.at("data", "chapters").array()?.mapNotNull { item ->
                val chapter = item.obj() ?: return@mapNotNull null
                val chapterId = chapter["id"].text() ?: return@mapNotNull null
                ComicChapter(
                    id = "/chapter/$id-$chapterId.html",
                    title = chapter["chapterName"].text()?.trim().orEmpty(),
                )
            }.orEmpty().distinctBy { it.id }.asReversed()
            complete.ifEmpty { initialChapters }
        } else {
            initialChapters
        }
        return ComicDetail(
            id = id,
            title = document.selectFirst("#mangaTitle")?.text().orEmpty(),
            cover = document.selectFirst("#mangaCover")?.imageUrl()?.let {
                ComicImage(it, "${source.baseUrl}/comic/$id.html")
            },
            authors = listOfNotNull(document.selectFirst("#mangaAuthor")?.text()?.trim())
                .filter { it.isNotEmpty() },
            description = document.selectFirst("#mangaDescription")?.text(),
            status = document.selectFirst(".meta-status .meta-label + span")?.text(),
            tags = document.select("#mangaTags .tag").map { it.text() }.filter { it.isNotBlank() }.distinct(),
            chapters = chapters,
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = if (chapterId.startsWith("https://")) chapterId else source.baseUrl + chapterId
        val body = client.get(chapterUrl, referer = "${source.baseUrl}/comic/$mangaId.html")
        val count = PAGE_COUNT.find(body)?.groupValues?.get(1)?.toIntOrNull() ?: return emptyList()
        val base = PAGE_BASE.find(body)?.groupValues?.get(1) ?: return emptyList()
        return (1..count).map { index -> ComicImage("$base$index.webp", chapterUrl) }
    }

    private fun hasNext(document: Document): Boolean =
        document.selectFirst("link[rel=next], .pagination a.next-page, .pagination a[rel=next]") != null ||
            document.select(".pagination a[href]").any { it.text().contains("下一页") && !it.hasClass("disable") }

    private suspend fun document(url: String): Document =
        Jsoup.parse(client.get(url, referer = source.baseUrl), url)

    private fun Element.imageUrl(): String? = sequenceOf("data-src", "src")
        .map { absUrl(it).trim() }
        .firstOrNull { it.startsWith("https://") && !it.endsWith("/loading.svg") }

    private companion object {
        const val FILTER_CATEGORY = "category"
        const val FILTER_TAG = "tag"
        val CATEGORIES = listOf(
            ComicFilterOption("0", "全部"),
            ComicFilterOption("1", "日本漫画"),
            ComicFilterOption("3", "大陆漫画"),
            ComicFilterOption("4", "韩国漫画"),
            ComicFilterOption("14", "港台漫画"),
        )
        val TAGS = listOf(
            ComicFilterOption("0", "全部"),
            ComicFilterOption("1", "悬疑"),
            ComicFilterOption("2", "欢乐"),
            ComicFilterOption("3", "搞笑"),
            ComicFilterOption("4", "玄幻"),
            ComicFilterOption("5", "冒险"),
        )
        val COMIC_PATH = Regex("/comic/(\\d+)\\.html")
        val PAGE_COUNT = Regex("var\\s+num\\s*=\\s*eval\\(\\s*\"(\\d+)\"\\s*\\)")
        val PAGE_BASE = Regex("var\\s+pasd\\s*=\\s*\"([^\"]+)\"")
    }
}
