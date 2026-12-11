package app.missu.data.comic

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
    COMIX("comix", "Comix", "https://comix.to"),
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

    suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage>
}

class ComicRepository(sources: List<ComicSourceApi>) {
    val available: List<ComicSourceApi> = sources.distinctBy { it.source }
    private val sources = available.associateBy { it.source }

    operator fun get(source: ComicSource): ComicSourceApi =
        sources.getValue(source)
}
