package app.missu.data.comic

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import org.jsoup.nodes.Element

// NOTE: 热门与 Trending 使用排名页直出的 30 条 HTML；搜索与章节使用页面脚本实际调用的 JSON，阅读读取图片配置。
class WebtoonsApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.WEBTOONS

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage {
        if (page > 1) return ComicListPage(emptyList())
        val ranking = if (feed == ComicFeed.POPULAR) "popular" else "trending"
        val document = document("https://www.webtoons.com/en/ranking/$ranking")
        val items = document.select(".webtoon_list a._ranking_title_a, .webtoon_list a._titleItem").mapNotNull { link ->
            val id = relativeUrl(link.absUrl("href")) ?: return@mapNotNull null
            val title = link.selectFirst(".title")?.text()?.trim().orEmpty()
            if (title.isEmpty()) return@mapNotNull null
            ComicSummary(
                id = id,
                title = title,
                cover = link.selectFirst("img")?.imageUrl()?.let { ComicImage(it, source.baseUrl) },
                subtitle = link.selectFirst(".genre")?.text(),
            )
        }.distinctBy { it.id }
        return ComicListPage(items)
    }

    override suspend fun search(query: String, page: Int): ComicListPage {
        val url = "$API_BASE/en/search/result".toHttpUrl().newBuilder()
            .addQueryParameter("keyword", query)
            .addQueryParameter("searchType", "WEBTOON")
            .addQueryParameter("start", page.toString())
            .build()
        val result = client.get(url.toString(), referer = "$API_BASE/en/search", accept = "application/json")
            .toJsonElement().obj()?.at("result", "webtoonResult").obj()
            ?: return ComicListPage(emptyList())
        val items = result["titleList"].array()?.mapNotNull { item -> searchItem(item.obj()) }.orEmpty()
        val loaded = items.size * page
        val total = result["totalCount"].int() ?: 0
        return ComicListPage(items, if (items.isNotEmpty() && loaded < total) page + 1 else null)
    }

    override suspend fun getDetail(id: String): ComicDetail {
        val detailUrl = absolute(id)
        val document = document(detailUrl)
        val titleNo = detailUrl.toHttpUrl().queryParameter("title_no")
            ?: return ComicDetail(id = id, title = document.selectFirst(".detail_info_wrap .subject")?.text().orEmpty())
        val chapters = linkedMapOf<String, ComicChapter>()
        var cursor: Int? = null
        do {
            val url = "$API_BASE/api/v1/webtoon/$titleNo/episodes".toHttpUrl().newBuilder()
                .addQueryParameter("pageSize", EPISODE_PAGE_SIZE.toString())
                .apply { cursor?.let { addQueryParameter("cursor", it.toString()) } }
                .build()
            val result = client.get(url.toString(), referer = detailUrl, accept = "application/json")
                .toJsonElement().obj()?.at("result").obj() ?: break
            result["episodeList"].array()?.forEach { item ->
                val episode = item.obj() ?: return@forEach
                val chapterUrl = episode["viewerLink"].text() ?: return@forEach
                val number = episode["episodeNo"].text().orEmpty()
                chapters.putIfAbsent(
                    chapterUrl,
                    ComicChapter(chapterUrl, episode["episodeTitle"].text()?.trim().orEmpty().ifEmpty { "Chapter $number" }),
                )
            }
            val next = result["nextCursor"].int()
            cursor = next?.takeIf { it > 0 && it != cursor }
        } while (cursor != null)
        return ComicDetail(
            id = id,
            title = document.selectFirst(".detail_info_wrap .subject")?.text().orEmpty(),
            cover = document.selectFirst(".detail_info_wrap .img_area img")?.imageUrl()
                ?.let { ComicImage(it, detailUrl) },
            authors = document.select(".detail_info_wrap .info_area > .author a").map { it.text() }
                .filter { it.isNotBlank() }.distinct(),
            description = document.selectFirst(".detail_info_wrap .summary")?.text(),
            status = document.select(".details_area dt").firstOrNull { it.text().equals("Status", ignoreCase = true) }
                ?.nextElementSibling()?.text(),
            tags = document.select(".detail_info_wrap .tag_box .tag").map { it.text() }
                .filter { it.isNotBlank() }.distinct(),
            chapters = chapters.values.sortedBy {
                absolute(it.id).toHttpUrl().queryParameter("episode_no")?.toBigDecimalOrNull()
                    ?: java.math.BigDecimal.ZERO
            },
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = absolute(chapterId)
        val body = client.get(chapterUrl, referer = absolute(mangaId))
        val list = IMAGE_LIST.find(body)?.groupValues?.get(1).orEmpty()
        return IMAGE_URL.findAll(list).map { match ->
            ComicImage(match.groupValues[1], chapterUrl)
        }.toList()
    }

    private fun searchItem(item: kotlinx.serialization.json.JsonObject?): ComicSummary? {
        item ?: return null
        val authors = listOfNotNull(item["writingAuthorName"].text(), item["pictureAuthorName"].text())
            .map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        return summary(item, "thumbnailMobile", authors)
    }

    private fun summary(
        item: kotlinx.serialization.json.JsonObject,
        thumbnailName: String,
        authors: List<String>,
    ): ComicSummary? {
        val titleNo = item["titleNo"].text() ?: return null
        val title = item["title"].text()?.trim().orEmpty()
        val group = item["titleGroupName"].text()?.trim().orEmpty()
        val genre = item["representGenre"].text()?.trim().orEmpty()
        if (title.isEmpty() || group.isEmpty() || genre.isEmpty()) return null
        val genrePath = genre.lowercase().replace('_', '-')
        val id = "/en/$genrePath/$group/list?title_no=$titleNo"
        val cover = item[thumbnailName].text()?.takeIf { it.startsWith("/") }
            ?.let { ComicImage(IMAGE_BASE + it, source.baseUrl) }
        return ComicSummary(id, title, cover, authors.joinToString(" / ").ifEmpty { null })
    }

    private suspend fun document(url: String): Document =
        Jsoup.parse(client.get(url, referer = source.baseUrl), url)

    private fun absolute(path: String): String = if (path.startsWith("https://")) path else API_BASE + path

    private fun relativeUrl(value: String): String? {
        val url = runCatching { value.toHttpUrl() }.getOrNull() ?: return null
        return url.encodedPath + url.encodedQuery?.let { "?$it" }.orEmpty()
    }

    private fun Element.imageUrl(): String? = sequenceOf("data-src", "src")
        .map { absUrl(it).trim() }
        .firstOrNull { it.startsWith("https://") }

    private companion object {
        const val API_BASE = "https://m.webtoons.com"
        const val IMAGE_BASE = "https://webtoon-phinf.pstatic.net"
        const val EPISODE_PAGE_SIZE = 30
        val IMAGE_LIST = Regex("var\\s+imageList\\s*=\\s*\\[(.*?)]\\s*;", RegexOption.DOT_MATCHES_ALL)
        val IMAGE_URL = Regex("\\burl\\s*:\\s*\"([^\"]+)\"")
    }
}
