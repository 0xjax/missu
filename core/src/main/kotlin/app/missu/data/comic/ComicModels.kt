package app.missu.data.comic

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow

enum class ComicSource(
    val id: String,
    val displayName: String,
    val baseUrl: String,
    val supportsLatest: Boolean = true,
) {
    COPY("copy", "拷贝漫画", "https://www.mangacopy.com"),
    WEBTOONS("webtoons", "WEBTOON", "https://m.webtoons.com/en"),
    DINGMANHUA("dingmanhua", "顶漫画", "https://www.dingmanhua.com"),
    MYCOMIC("mycomic", "MyComic", "https://mycomic.com/cn"),
    KALAM("kalam", "卡拉漫画", "https://www.kalamhw.com", supportsLatest = false),
    COMIX("comix", "Comix", "https://comix.li"),
    ASURA("asura", "Asura Scans", "https://asurascans.com"),
    LAGOON("lagoon", "Lagoon Scans", "https://lagoonscans.com"),
    TOONZ("toonz", "Toonz", "https://toonz.to"),
    MANHWADEN("manhwaden", "ManhwaDen", "https://www.manhwaden.com"),
    ;

    companion object {
        fun fromId(id: String): ComicSource = fromIdOrNull(id) ?: COPY

        fun fromIdOrNull(id: String): ComicSource? = entries.firstOrNull { it.id == id }
    }
}

enum class ComicFeed(val value: String) {
    POPULAR("popular"),
    LATEST("latest"),
}

enum class KalamCategory(val value: String) {
    ALL("All"),
    KOREAN("Kc"),
    JAPANESE("Jc"),
    CHINESE("Cc"),
    WESTERN("Ec"),
    OTHER("Oc"),
}

data class ComicImage(
    val url: String,
    val referer: String? = null,
)

data class ComicSummary(
    val id: String,
    val title: String,
    val cover: ComicImage? = null,
    val subtitle: String? = null,
    val tags: List<String> = emptyList(),
    val description: String? = null,
    val badge: String? = null,
)

data class ComicFilterOption(
    val id: String,
    val title: String,
)

data class ComicFilterGroup(
    val id: String,
    val title: String,
    val selected: String,
    val options: List<ComicFilterOption>,
    val primary: Boolean = false,
)

data class ComicListPage(
    val items: List<ComicSummary>,
    val nextPage: Int? = null,
    val filterGroups: List<ComicFilterGroup> = emptyList(),
)

data class ComicChapter(
    val id: String,
    val title: String,
)

data class ComicDetail(
    val id: String,
    val title: String,
    val cover: ComicImage? = null,
    val authors: List<String> = emptyList(),
    val description: String? = null,
    val status: String? = null,
    val tags: List<String> = emptyList(),
    val chapters: List<ComicChapter> = emptyList(),
)

interface ComicSourceApi {
    val source: ComicSource

    suspend fun getComics(feed: ComicFeed, page: Int, category: String? = null): ComicListPage

    suspend fun getComics(
        feed: ComicFeed,
        page: Int,
        filters: Map<String, String>,
    ): ComicListPage = getComics(feed, page, filters["category"])

    suspend fun search(query: String, page: Int): ComicListPage

    suspend fun getDetail(id: String): ComicDetail

    /**
     * 流式加载漫画详情：支持大章节量分页源先回传封面、简介与首批章节，再分批补齐剩余目录。
     * 其余单次即可拿到完整目录的源沿用默认单次发射，不增加额外开销。
     */
    fun observeDetail(id: String): Flow<ComicDetail> = flow {
        emit(getDetail(id))
    }

    suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage>
}

class ComicRepository(sources: List<ComicSourceApi>) {
    val available: List<ComicSourceApi> = sources.distinctBy { it.source }
    private val sources = available.associateBy { it.source }
    private val detailCache = object : LinkedHashMap<Pair<ComicSource, String>, CachedDetail>(24, 0.75f, true) {
        override fun removeEldestEntry(
            eldest: MutableMap.MutableEntry<Pair<ComicSource, String>, CachedDetail>?,
        ): Boolean = size > DETAIL_CACHE_LIMIT
    }

    operator fun get(source: ComicSource): ComicSourceApi =
        sources.getValue(source)

    /** 读取短期内存详情缓存（供详情页回退复访及详情→阅读器复用，避免重复拉取完整章节目录）。 */
    fun cachedDetail(source: ComicSource, id: String): ComicDetail? = synchronized(detailCache) {
        val key = source to id
        val entry = detailCache[key] ?: return null
        if (System.nanoTime() - entry.storedAtNanos > DETAIL_CACHE_TTL_NANOS) {
            detailCache.remove(key)
            return null
        }
        entry.detail
    }

    fun cacheDetail(source: ComicSource, detail: ComicDetail) {
        synchronized(detailCache) {
            detailCache[source to detail.id] = CachedDetail(detail, System.nanoTime())
        }
    }

    fun invalidateDetail(source: ComicSource, id: String) {
        synchronized(detailCache) {
            detailCache.remove(source to id)
        }
    }

    private data class CachedDetail(
        val detail: ComicDetail,
        val storedAtNanos: Long,
    )

    private companion object {
        const val DETAIL_CACHE_LIMIT = 16
        const val DETAIL_CACHE_TTL_NANOS = 5L * 60L * 1_000_000_000L
    }
}
