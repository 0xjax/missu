package app.missu.data.novel

import app.missu.data.comic.ComicHttpClient
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import java.math.BigDecimal

class AsuraNovelApi(
    private val client: ComicHttpClient,
) : NovelSourceApi {
    override val source = NovelSource.ASURA
    private val genreMutex = Mutex()
    @Volatile
    private var cachedGenres: List<NovelFilterOption>? = null

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val genres = loadGenres()
        val selectedGenre = filters[FILTER_CATEGORY].orEmpty().takeIf { id ->
            id.isNotEmpty() && genres.any { it.id == id }
        }.orEmpty()
        val listPage = browse(null, feed, page, selectedGenre.ifEmpty { null })
        val filterGroups = if (genres.isNotEmpty()) {
            listOf(
                NovelFilterGroup(
                    id = FILTER_CATEGORY,
                    title = "Genre",
                    selected = selectedGenre,
                    options = listOf(NovelFilterOption("", "All")) + genres,
                ),
            )
        } else {
            emptyList()
        }
        return listPage.copy(filterGroups = filterGroups)
    }

    override suspend fun search(query: String, page: Int): NovelListPage =
        browse(query, NovelFeed.LATEST, page, null)

    override suspend fun getDetail(id: String): NovelDetail {
        val listUrl = apiUrl("/api/novel-series", page = 1, search = id, sort = "popular")
        val listRoot = client.get(listUrl, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val metadata = listRoot?.get("data").novelArray()
            ?.mapNotNull { it.novelObject() }
            ?.firstOrNull { it["slug"].novelText() == id }
        val chaptersUrl = API_BASE + "/api/novel-series/$id"
        val chaptersRoot = client.get(chaptersUrl, referer = "${source.baseUrl}/$id", accept = "application/json")
            .toNovelJson().novelObject()
        val chapters = chaptersRoot?.get("chapters").novelArray()?.mapNotNull { element ->
            val chapter = element.novelObject() ?: return@mapNotNull null
            if (chapter["is_locked"].novelBoolean() == true) return@mapNotNull null
            val number = chapter["number"].novelText()?.toBigDecimalOrNull()
                ?.stripTrailingZeros()?.toPlainString()
                ?: chapter["number"].novelText()
                ?: return@mapNotNull null
            val title = chapter["title"].novelText()?.trim().orEmpty()
            NovelChapter(
                id = number,
                title = listOf("Chapter $number", title).filter { it.isNotBlank() }.joinToString(" · "),
            ) to (number.toBigDecimalOrNull() ?: BigDecimal.ZERO)
        }.orEmpty()
            .sortedBy { it.second }
            .map { it.first }
            .distinctBy { it.id }
        return NovelDetail(
            id = id,
            title = metadata?.get("title").novelText().orEmpty().ifBlank { id },
            cover = metadata?.get("cover_url").novelText()?.let { NovelImage(it, "${source.baseUrl}/$id") },
            authors = listOfNotNull(metadata?.get("author").novelText()).filter { it.isNotBlank() },
            description = metadata?.get("description").novelText()?.let { Jsoup.parseBodyFragment(it).text() },
            status = metadata?.get("status").novelText(),
            tags = metadata?.get("genres").novelArray()?.mapNotNull { it.novelText() }.orEmpty(),
            chapters = chapters,
        )
    }

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        val url = API_BASE + "/api/novel-series/$novelId/chapter/$chapterId"
        val root = client.get(url, referer = "${source.baseUrl}/$novelId/chapter/$chapterId", accept = "application/json")
            .toNovelJson().novelObject()
        val number = root?.get("number").novelText()?.toBigDecimalOrNull()?.stripTrailingZeros()?.toPlainString()
            ?: chapterId
        val title = root?.get("title").novelText()?.trim().orEmpty()
        val contentHtml = root?.get("content_html").novelText().orEmpty()
        val body = Jsoup.parseBodyFragment(contentHtml).body()
        body.select("script, style").remove()
        val paragraphs = if (body.select("p").isNotEmpty()) {
            body.select("p").map { it.text().trim() }.filter { it.isNotEmpty() }
        } else {
            body.text().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        }
        return NovelContent(
            title = listOf("Chapter $number", title).filter { it.isNotBlank() }.joinToString(" · "),
            paragraphs = paragraphs,
        )
    }

    private suspend fun browse(
        query: String?,
        feed: NovelFeed,
        page: Int,
        genre: String? = null,
    ): NovelListPage {
        val sort = if (feed == NovelFeed.POPULAR) "popular" else "latest"
        val url = apiUrl("/api/novel-series", page, query, sort, genre)
        val root = client.get(url, referer = source.baseUrl, accept = "application/json")
            .toNovelJson().novelObject()
        val items = root?.get("data").novelArray()?.mapNotNull { element ->
            val item = element.novelObject() ?: return@mapNotNull null
            summary(item)
        }.orEmpty()
        val total = root?.get("meta").novelObject()?.get("total").novelInt() ?: items.size
        val consumed = page * PAGE_SIZE
        return NovelListPage(items, if (consumed < total && items.isNotEmpty()) page + 1 else null)
    }

    private suspend fun loadGenres(): List<NovelFilterOption> {
        cachedGenres?.let { return it }
        return genreMutex.withLock {
            cachedGenres?.let { return@withLock it }
            val parsed = runCatching {
                val root = client.get("$API_BASE/api/genres", referer = source.baseUrl, accept = "application/json")
                    .toNovelJson().novelObject()
                root?.get("data").novelArray().orEmpty().mapNotNull { el ->
                    val obj = el.novelObject() ?: return@mapNotNull null
                    val slug = obj["slug"].novelText()?.trim() ?: return@mapNotNull null
                    val name = obj["name"].novelText()?.trim() ?: return@mapNotNull null
                    if (slug.isEmpty() || name.isEmpty()) null else NovelFilterOption(slug, name)
                }.distinctBy { it.id }.take(24)
            }.getOrDefault(emptyList())
            if (parsed.isNotEmpty()) cachedGenres = parsed
            parsed
        }
    }

    private fun summary(item: JsonObject): NovelSummary? {
        val id = item["slug"].novelText()?.trim().orEmpty()
        val title = item["title"].novelText()?.trim().orEmpty()
        if (id.isEmpty() || title.isEmpty()) return null
        val latest = item["recent_chapters"].novelArray()?.firstOrNull().novelObject()
        val latestTitle = latest?.get("number").novelText()?.let { number ->
            listOf("Chapter $number", latest?.get("title").novelText().orEmpty())
                .filter { it.isNotBlank() }.joinToString(" · ")
        }
        return NovelSummary(
            id = id,
            title = title,
            cover = item["cover_url"].novelText()?.let { NovelImage(it, "${source.baseUrl}/$id") },
            subtitle = listOfNotNull(item["author"].novelText(), latestTitle)
                .filter { it.isNotBlank() }.joinToString(" · ").ifEmpty { null },
            tags = item["genres"].novelArray()?.mapNotNull { it.novelText()?.trim()?.ifEmpty { null } }
                ?.distinct()?.take(4).orEmpty(),
            description = item["description"].novelText()?.let { Jsoup.parseBodyFragment(it).text().trim() }
                ?.ifEmpty { null },
            badge = item["status"].novelText()?.trim()?.ifEmpty { null },
        )
    }

    private fun apiUrl(
        path: String,
        page: Int,
        search: String?,
        sort: String,
        genre: String? = null,
    ): String =
        (API_BASE + path).toHttpUrl().newBuilder()
            .addQueryParameter("sort", sort)
            .addQueryParameter("order", "desc")
            .addQueryParameter("limit", PAGE_SIZE.toString())
            .addQueryParameter("offset", ((page - 1) * PAGE_SIZE).toString())
            .apply {
                search?.takeIf { it.isNotBlank() }?.let { addQueryParameter("search", it) }
                genre?.takeIf { it.isNotBlank() }?.let { addQueryParameter("genres", it) }
            }
            .build().toString()

    private companion object {
        const val API_BASE = "https://api.asurascans.com"
        const val FILTER_CATEGORY = "category"
        const val PAGE_SIZE = 20
    }
}
