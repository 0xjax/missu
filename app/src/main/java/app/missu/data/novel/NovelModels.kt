package app.missu.data.novel

enum class NovelSource(
    val id: String,
    val displayName: String,
    val baseUrl: String,
    val supportsSearch: Boolean = true,
    val supportsFeeds: Boolean = true,
) {
    BANSHANREN("banshanren", "搬山人", "https://www.banshanren.com"),
    COOL18("cool18", "禁忌书屋", "https://www.cool18.com/bbs4"),
    ASURA("asura", "Asura Novels", "https://asurascans.com/novels"),
    IXDZS("ixdzs", "爱下电子书", "https://ixdzs8.com"),
    QB5("qb5", "全本小说", "https://qb5.io", supportsFeeds = false),
    CZBOOKS("czbooks", "小说狂人", "https://czbooks.net"),
    SHUKU52("52shuku", "52书库", "https://www.52shuku.net"),
    ;

    companion object {
        fun fromId(id: String): NovelSource = fromIdOrNull(id) ?: BANSHANREN

        fun fromIdOrNull(id: String): NovelSource? = entries.firstOrNull { it.id == id }
    }
}

enum class NovelFeed {
    POPULAR,
    LATEST,
}

data class NovelImage(
    val url: String,
    val referer: String? = null,
)

data class NovelSummary(
    val id: String,
    val title: String,
    val cover: NovelImage? = null,
    val subtitle: String? = null,
    val tags: List<String> = emptyList(),
    val description: String? = null,
    val badge: String? = null,
)

data class NovelFilterOption(
    val id: String,
    val title: String,
)

data class NovelFilterGroup(
    val id: String,
    val title: String,
    val selected: String,
    val options: List<NovelFilterOption>,
)

data class NovelListPage(
    val items: List<NovelSummary>,
    val nextPage: Int? = null,
    val filterGroups: List<NovelFilterGroup> = emptyList(),
)

data class NovelChapter(
    val id: String,
    val title: String,
)

data class NovelDetail(
    val id: String,
    val title: String,
    val cover: NovelImage? = null,
    val authors: List<String> = emptyList(),
    val description: String? = null,
    val status: String? = null,
    val tags: List<String> = emptyList(),
    val chapters: List<NovelChapter> = emptyList(),
    val contentUnit: NovelContentUnit = NovelContentUnit.CHAPTERS,
)

enum class NovelContentUnit {
    CHAPTERS,
    PAGES,
}

data class NovelContent(
    val title: String,
    val paragraphs: List<String>,
)

interface NovelSourceApi {
    val source: NovelSource

    suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage

    suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage = getNovels(feed, page)

    suspend fun search(query: String, page: Int): NovelListPage

    suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage = search(query, page)

    suspend fun getDetail(id: String): NovelDetail

    suspend fun getChapter(novelId: String, chapterId: String): NovelContent
}

class NovelRepository(sources: List<NovelSourceApi>) {
    val available: List<NovelSourceApi> = sources.distinctBy { it.source }
    private val sources = available.associateBy { it.source }

    operator fun get(source: NovelSource): NovelSourceApi = sources.getValue(source)
}
