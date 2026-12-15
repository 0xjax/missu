package app.missu.data.comic

import app.missu.data.api.HttpStatusException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.last
import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl.Companion.toHttpUrl
import java.math.BigDecimal

class ComixApi(
    private val client: ComicHttpClient,
) : ComicSourceApi {
    override val source = ComicSource.COMIX

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage {
        val order = if (feed == ComicFeed.POPULAR) "views_total" else "chapter_updated_at"
        return parseList(request("/manga", listParams(page, "keyword" to null, "order" to order)))
    }

    override suspend fun search(query: String, page: Int): ComicListPage = parseList(
        request(
            "/manga",
            listParams(
                page,
                "keyword" to query,
                "order" to "relevance",
                contentRatings = SEARCH_CONTENT_RATINGS,
            ),
        ),
    )

    override suspend fun getDetail(id: String): ComicDetail = observeDetail(id).last()

    override fun observeDetail(id: String): Flow<ComicDetail> = flow {
        val (detail, firstPage) = coroutineScope {
            val detailRequest = async { request("/manga/$id") }
            val firstChaptersRequest = async { requestChaptersPage(id, page = 1) }
            detailRequest.await() to firstChaptersRequest.await()
        }
        // NOTE: Comix 为多汉化组/多语言聚合源，同一章节号会返回多个不同 id 的版本。
        // 按归一化章节号去重并择优保留 1 条（英文/未标语言 > 官方版 > 非单行本 > 高票 > 带标题），避免同话重复出现。
        val chaptersByKey = LinkedHashMap<String, ComixChapterCandidate>()
        val firstItems = parseChapters(firstPage)
        mergeChapterCandidates(chaptersByKey, firstItems)
        emit(buildDetail(id, detail, chaptersByKey.values))

        val hasNext = firstPage.at("meta", "hasNext").bool() == true
        if (!hasNext || firstItems.isEmpty()) return@flow

        // NOTE: Comix 分页接口 meta 携带 lastPage；按每批 5 页（对齐 OkHttp 单 host 并发度）分批并发补齐，
        // 既避免几十页纯串行等待，也不一次性倾泻请求触发 WAF 限流；缺省 lastPage 时回落到顺序翻页兼容旧 fixture。
        val lastPage = firstPage.at("meta", "lastPage").int()
        if (lastPage != null && lastPage > 1) {
            for (batch in (2..lastPage).chunked(CHAPTER_CONCURRENCY)) {
                val pages = coroutineScope {
                    batch.map { pageNum -> async { parseChapters(requestChaptersPage(id, pageNum)) } }.awaitAll()
                }
                var changed = false
                pages.forEach { pageItems ->
                    if (mergeChapterCandidates(chaptersByKey, pageItems)) changed = true
                }
                if (changed) emit(buildDetail(id, detail, chaptersByKey.values))
            }
        } else {
            var page = 2
            var next = true
            while (next) {
                val result = requestChaptersPage(id, page)
                val items = parseChapters(result)
                if (mergeChapterCandidates(chaptersByKey, items)) {
                    emit(buildDetail(id, detail, chaptersByKey.values))
                }
                next = result.at("meta", "hasNext").bool() == true && items.isNotEmpty()
                page += 1
            }
        }
    }

    private suspend fun requestChaptersPage(id: String, page: Int): JsonObject = request(
        "/manga/$id/chapters",
        listOf(
            "page" to page.toString(),
            "limit" to CHAPTER_PAGE_SIZE.toString(),
            "order[number]" to "asc",
            "v" to "0",
            "w" to "0",
        ),
    )

    private fun parseChapters(result: JsonObject): List<ComixChapterCandidate> =
        result["items"].array().orEmpty().mapNotNull { item ->
            val chapter = item.obj() ?: return@mapNotNull null
            val chapterId = chapter["id"].text() ?: return@mapNotNull null
            val rawNumber = chapter["number"].text()?.trim().orEmpty()
            val number = rawNumber.toBigDecimalOrNull()?.let { normalized ->
                if (normalized.compareTo(BigDecimal.ZERO) == 0) BigDecimal.ZERO else normalized.stripTrailingZeros()
            }
            val name = chapter["name"].text()?.trim().orEmpty()
            val language = chapter["language"].text()?.trim().orEmpty()
            val displayNumber = number?.toPlainString() ?: rawNumber
            val dedupeKey = if (number != null) "num:$displayNumber" else "id:$chapterId"
            ComixChapterCandidate(
                dedupeKey = dedupeKey,
                number = number ?: BigDecimal.ZERO,
                chapter = ComicChapter(
                    id = chapterId,
                    title = listOf("Ch. $displayNumber", name).filter { it.isNotBlank() }.joinToString(" · "),
                ),
                englishOrUnset = language.isEmpty() || language.equals("en", ignoreCase = true),
                official = chapter["isOfficial"].bool() == true || chapter["isOfficial"].int() == 1,
                volumeRelease = chapter["isVolumeRelease"].bool() == true || chapter["isVolumeRelease"].int() == 1,
                votes = chapter["votes"].int() ?: 0,
                hasName = name.isNotBlank(),
                numericId = chapterId.toLongOrNull() ?: 0L,
            )
        }

    private fun mergeChapterCandidates(
        target: LinkedHashMap<String, ComixChapterCandidate>,
        incoming: List<ComixChapterCandidate>,
    ): Boolean {
        var changed = false
        incoming.forEach { candidate ->
            val existing = target[candidate.dedupeKey]
            if (existing == null || candidate.isBetterThan(existing)) {
                target[candidate.dedupeKey] = candidate
                changed = true
            }
        }
        return changed
    }

    private fun buildDetail(
        id: String,
        detail: JsonObject,
        chapters: Collection<ComixChapterCandidate>,
    ): ComicDetail = ComicDetail(
        id = id,
        title = detail["title"].text().orEmpty(),
        cover = detail.at("poster", "medium").text()?.let { image(it) },
        authors = detail["authors"].array()?.mapNotNull { it.obj()?.get("title").text() }.orEmpty(),
        description = detail["synopsis"].text(),
        status = detail["status"].text(),
        tags = detail["genres"].array()?.mapNotNull { it.obj()?.get("title").text() }.orEmpty(),
        chapters = chapters.sortedWith(compareBy<ComixChapterCandidate> { it.number }.thenBy { it.numericId })
            .map { it.chapter },
    )

    private data class ComixChapterCandidate(
        val dedupeKey: String,
        val number: BigDecimal,
        val chapter: ComicChapter,
        val englishOrUnset: Boolean,
        val official: Boolean,
        val volumeRelease: Boolean,
        val votes: Int,
        val hasName: Boolean,
        val numericId: Long,
    ) {
        fun isBetterThan(other: ComixChapterCandidate): Boolean {
            if (englishOrUnset != other.englishOrUnset) return englishOrUnset
            if (official != other.official) return official
            if (volumeRelease != other.volumeRelease) return !volumeRelease
            if (votes != other.votes) return votes > other.votes
            if (hasName != other.hasName) return hasName
            return numericId > other.numericId
        }
    }

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> {
        val result = request("/chapters/$chapterId", listOf("v" to "0", "w" to "0"))
        return result.at("pages", "items").array()?.mapNotNull { item ->
            // NOTE: Comix 图床（如 blogofanna.site）要求无 Referer（网页 img 带 referrerpolicy="no-referrer"），带 Referer 会返回 403。
            item.obj()?.get("url").text()?.let { ComicImage(it, referer = null) }
        }.orEmpty()
    }

    private fun parseList(result: JsonObject): ComicListPage {
        val items = result["items"].array()?.mapNotNull { item ->
            val comic = item.obj() ?: return@mapNotNull null
            val id = comic["hid"].text() ?: return@mapNotNull null
            ComicSummary(
                id = id,
                title = comic["title"].text().orEmpty(),
                cover = comic.at("poster", "medium").text()?.let { image(it) },
                subtitle = comic["latestChapter"].text()?.let { "Ch. $it" },
                badge = comic["status"].text()?.trim()?.ifEmpty { null },
            )
        }.orEmpty()
        val hasNext = result.at("meta", "hasNext").bool() == true
        val page = result.at("meta", "page").int() ?: 1
        return ComicListPage(items, if (hasNext) page + 1 else null)
    }

    private fun listParams(
        page: Int,
        keyword: Pair<String, String?>,
        order: Pair<String, String>,
        contentRatings: List<String> = BROWSE_CONTENT_RATINGS,
    ): List<Pair<String, String>> = buildList {
        add("page" to page.toString())
        add("limit" to PAGE_SIZE.toString())
        keyword.second?.let { add(keyword.first to it) }
        add("order[${order.second}]" to "desc")
        contentRatings.forEachIndexed { index, rating -> add("content_rating[$index]" to rating) }
    }

    private suspend fun request(path: String, params: List<Pair<String, String>> = emptyList()): JsonObject {
        var refreshed = false
        while (true) {
            val keyMaterial = ComixCrypto.currentMaterial()
            try {
                val base = ComixCrypto.activeBaseUrl
                val token = ComixCrypto.sign(path, params, keyMaterial)
                val url = "$base/api/v1$path".toHttpUrl().newBuilder()
                    .apply {
                        params.forEach { (name, value) -> addQueryParameter(name, value) }
                        addQueryParameter("_", token)
                    }
                    .build()
                    .toString()
                val root = client.get(
                    url = url,
                    referer = "$base/",
                    accept = "application/json",
                    headers = mapOf("X-Requested-With" to "XMLHttpRequest"),
                )
                    .toJsonElement().obj() ?: JsonObject(emptyMap())
                val decoded = root["e"].text()?.let { ComixCrypto.decrypt(it, keyMaterial).toJsonElement().obj() } ?: root
                return decoded["result"].obj() ?: decoded
            } catch (error: HttpStatusException) {
                if (refreshed || !shouldRefreshKey(error)) throw error
                if (!ComixCrypto.tryRefresh(client, failedKeyId = keyMaterial.keyId)) throw error
                refreshed = true
            }
        }
    }

    private fun shouldRefreshKey(error: HttpStatusException): Boolean {
        if (error.status != 403) return false
        val body = error.body ?: return false
        if (body.contains("\"captcha_required\"")) return false
        return body.contains("key_retired") || body.contains("Invalid token")
    }

    private fun image(path: String): ComicImage = ComicImage(
        if (path.startsWith("https://")) path else ComixCrypto.activeBaseUrl + path,
        referer = null,
    )

    private companion object {
        const val PAGE_SIZE = 28
        // NOTE: Comix 官网前端章节面板实测使用 limit=30；配合分批并发可大幅削减长篇漫画详情页 RTT。
        const val CHAPTER_PAGE_SIZE = 30
        const val CHAPTER_CONCURRENCY = 5
        val BROWSE_CONTENT_RATINGS = listOf("safe", "suggestive")
        val SEARCH_CONTENT_RATINGS = listOf("safe", "suggestive", "erotica", "pornographic")
    }
}
