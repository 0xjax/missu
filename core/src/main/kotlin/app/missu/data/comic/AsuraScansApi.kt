package app.missu.data.comic

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document
import java.math.BigDecimal
import java.time.Instant

// NOTE: 列表与搜索使用页面组件的 series JSON；完整章节和阅读页只在 Astro props 直出，不伪造未公开的分页接口。
class AsuraScansApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.ASURA
    private val genreMutex = Mutex()
    @Volatile
    private var cachedGenres: List<ComicFilterOption>? = null

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage =
        getComics(feed, page, category?.let { mapOf(FILTER_GENRE to it) }.orEmpty())

    override suspend fun getComics(
        feed: ComicFeed,
        page: Int,
        filters: Map<String, String>,
    ): ComicListPage {
        val genres = loadGenres()
        val selectedGenre = filters[FILTER_GENRE].orEmpty().takeIf { id ->
            id.isNotEmpty() && genres.any { it.id == id }
        }.orEmpty()
        val listPage = browse(null, feed, page, selectedGenre.ifEmpty { null })
        val filterGroups = if (genres.isNotEmpty()) {
            listOf(
                ComicFilterGroup(
                    id = FILTER_GENRE,
                    title = "Genre",
                    selected = selectedGenre,
                    options = listOf(ComicFilterOption("", "All")) + genres,
                    primary = true,
                ),
            )
        } else {
            emptyList()
        }
        return listPage.copy(filterGroups = filterGroups)
    }

    override suspend fun search(query: String, page: Int): ComicListPage =
        browse(query, ComicFeed.LATEST, page, null)

    override suspend fun getDetail(id: String): ComicDetail {
        val detailUrl = "${source.baseUrl}/comics/$id"
        val document = Jsoup.parse(client.get(detailUrl, referer = source.baseUrl), detailUrl)
        val props = astroProps(document, "title", "description") ?: JsonObject(emptyMap())
        val chapters = astroProps(document, "chapters")?.get("chapters").array()
            ?.mapNotNull { item -> chapter(item.obj()) }
            .orEmpty()
            .distinctBy { it.id }
            .sortedBy { it.id.toBigDecimalOrNull() ?: BigDecimal.ZERO }
        return ComicDetail(
            id = id,
            title = props["title"].text().orEmpty(),
            cover = props["coverUrl"].text()?.let { ComicImage(it, detailUrl) },
            authors = listOfNotNull(props["author"].text(), props["artist"].text())
                .flatMap { it.split(',') }.map { it.trim() }.filter { it.isNotEmpty() }.distinct(),
            description = props["description"].text()?.let { Jsoup.parseBodyFragment(it).text() },
            status = props["status"].text(),
            tags = buildList {
                props["type"].text()?.takeIf { it.isNotBlank() }?.let { add(it) }
                props["genres"].array()?.forEach { genre ->
                    genre.obj()?.get("name").text()?.takeIf { it.isNotBlank() }?.let(::add)
                }
            }.distinct(),
            chapters = chapters,
        )
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val chapterUrl = "${source.baseUrl}/comics/$mangaId/chapter/$chapterId"
        val document = Jsoup.parse(client.get(chapterUrl, referer = "${source.baseUrl}/comics/$mangaId"), chapterUrl)
        return astroProps(document, "pages")?.get("pages").array()?.mapNotNull { item ->
            val page = item.obj() ?: return@mapNotNull null
            val url = page["url"].text()?.takeIf { it.startsWith("https://") } ?: return@mapNotNull null
            val tiles = page["tiles"].array()?.mapNotNull { it.int() }.orEmpty()
            val columns = page["tile_cols"].int() ?: 0
            val rows = page["tile_rows"].int() ?: 0
            val imageUrl = if (tiles.isNotEmpty() && columns > 0 && rows > 0 && tiles.size == columns * rows) {
                val data = "{\"tiles\":[${tiles.joinToString(",")}],\"tile_cols\":$columns,\"tile_rows\":$rows}"
                url.toHttpUrl().newBuilder().fragment(data).build().toString()
            } else {
                url
            }
            ComicImage(imageUrl, chapterUrl)
        }.orEmpty()
    }

    private suspend fun browse(
        query: String?,
        feed: ComicFeed,
        page: Int,
        genre: String? = null,
    ): ComicListPage {
        val url = API_URL.toHttpUrl().newBuilder()
            .addQueryParameter("sort", if (feed == ComicFeed.POPULAR) "popular" else "latest")
            .addQueryParameter("order", "desc")
            .addQueryParameter("limit", PAGE_SIZE.toString())
            .addQueryParameter("offset", ((page - 1) * PAGE_SIZE).toString())
            .apply {
                query?.takeIf { it.isNotBlank() }?.let { addQueryParameter("search", it) }
                genre?.takeIf { it.isNotBlank() }?.let { addQueryParameter("genres", it) }
            }
            .build()
        val root = client.get(url.toString(), referer = source.baseUrl, accept = "application/json")
            .toJsonElement().obj() ?: return ComicListPage(emptyList())
        val items = root["data"].array()?.mapNotNull { item ->
            val series = item.obj() ?: return@mapNotNull null
            val id = series["slug"].text()?.trim().orEmpty()
            val title = series["title"].text()?.trim().orEmpty()
            if (id.isEmpty() || title.isEmpty()) return@mapNotNull null
            val latest = series["latest_chapters"].array()?.firstOrNull().obj()
            val subtitle = latest?.get("number").text()?.let { number ->
                val normalized = number.toBigDecimalOrNull()?.stripTrailingZeros()?.toPlainString() ?: number
                listOf("Chapter $normalized", latest?.get("title").text().orEmpty())
                    .filter { it.isNotBlank() }.joinToString(" · ")
            }
            ComicSummary(
                id = id,
                title = title,
                cover = series["cover"].text()?.let { ComicImage(it, source.baseUrl) },
                subtitle = subtitle,
                tags = series["genres"].array()
                    ?.mapNotNull { el ->
                        el.obj()?.get("name").text()?.trim()?.ifEmpty { null }
                            ?: el.text()?.trim()?.ifEmpty { null }
                    }
                    ?.distinct()
                    ?.take(4)
                    .orEmpty(),
                badge = series["status"].text()?.trim()?.ifEmpty { null },
            )
        }.orEmpty()
        val hasNext = root.at("meta", "has_more").bool() == true
        return ComicListPage(items, if (hasNext) page + 1 else null)
    }

    private suspend fun loadGenres(): List<ComicFilterOption> {
        cachedGenres?.let { return it }
        return genreMutex.withLock {
            cachedGenres?.let { return@withLock it }
            val parsed = runCatching {
                val root = client.get(GENRES_URL, referer = source.baseUrl, accept = "application/json")
                    .toJsonElement().obj()
                root?.get("data").array().orEmpty().mapNotNull { el ->
                    val obj = el.obj() ?: return@mapNotNull null
                    val slug = obj["slug"].text()?.trim() ?: return@mapNotNull null
                    val name = obj["name"].text()?.trim() ?: return@mapNotNull null
                    if (slug.isEmpty() || name.isEmpty()) null else ComicFilterOption(slug, name)
                }.distinctBy { it.id }.take(24)
            }.getOrDefault(emptyList())
            if (parsed.isNotEmpty()) cachedGenres = parsed
            parsed
        }
    }

    private fun chapter(item: JsonObject?): ComicChapter? {
        item ?: return null
        if (item["is_premium"].bool() == true || item["is_locked"].bool() == true) return null
        val earlyAccess = item["early_access_until"].text()
        if (earlyAccess != null && runCatching { Instant.parse(earlyAccess).isAfter(Instant.now()) }.getOrDefault(false)) {
            return null
        }
        val rawNumber = item["number"].text() ?: return null
        val number = rawNumber.toBigDecimalOrNull()?.stripTrailingZeros()?.toPlainString() ?: rawNumber
        val title = item["title"].text()?.trim().orEmpty()
        return ComicChapter(
            id = number,
            title = listOf("Chapter $number", title).filter { it.isNotBlank() }.joinToString(" · "),
        )
    }

    private fun astroProps(document: Document, vararg keys: String): JsonObject? {
        val selector = keys.joinToString(separator = "", prefix = "astro-island") { "[props*=$it]" }
        val encoded = document.selectFirst(selector)?.attr("props") ?: return null
        return runCatching { encoded.toJsonElement().unwrapAstro() as? JsonObject }.getOrNull()
    }

    private fun JsonElement.unwrapAstro(): JsonElement = when (this) {
        is JsonArray -> when {
            isEmpty() -> JsonNull
            size == 1 && (this[0] as? JsonPrimitive)?.int() != null -> JsonNull
            size == 2 && (this[0] as? JsonPrimitive)?.int() != null -> this[1].unwrapAstro()
            else -> JsonArray(map { it.unwrapAstro() })
        }
        is JsonObject -> JsonObject(mapValues { it.value.unwrapAstro() })
        else -> this
    }

    private fun JsonPrimitive.int(): Int? = runCatching { content.toInt() }.getOrNull()

    private companion object {
        const val API_URL = "https://api.asurascans.com/api/series"
        const val GENRES_URL = "https://api.asurascans.com/api/genres"
        const val FILTER_GENRE = "genre"
        const val PAGE_SIZE = 20
    }
}
