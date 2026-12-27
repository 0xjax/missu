package app.missu.data.video

/** 影片一级页签下的 L2 内容定位大类，与阅读的「小说 / 漫画 / 诗文」结构同构。 */
enum class VideoCategory(val id: String) {
    MOVIES_TV("movies_tv"),
    ANIME("anime"),
    DOCUMENTARY_OPEN("documentary_open"),
    ADULT("adult"),
    ;

    companion object {
        fun fromId(id: String): VideoCategory = fromIdOrNull(id) ?: MOVIES_TV

        fun fromIdOrNull(id: String): VideoCategory? = entries.firstOrNull { it.id == id }
    }
}

/**
 * 影片 L3 内容源定义。
 *
 * 每个源归属一个明确的 [VideoCategory]，按能力位声明搜索、多集选集、独立目录、账号片单与预览能力；
 * 跨源不合并作品，作品以 `(source, id)` 唯一标识。
 */
enum class VideoSource(
    val id: String,
    val displayName: String,
    val category: VideoCategory,
    val baseUrl: String,
    val supportsSearch: Boolean = true,
    val supportsEpisodes: Boolean = false,
    val supportsDirectories: Boolean = false,
    val supportsAccount: Boolean = false,
    val supportsHoverPreview: Boolean = false,
    val supportsSeekPreview: Boolean = false,
) {
    // L2-1：影视剧集（纯 JSON MacCMS V10 直出 m3u8）
    BAOFENG(
        id = "baofeng",
        displayName = "暴风资源",
        category = VideoCategory.MOVIES_TV,
        baseUrl = "https://bfzyapi.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),
    LIANGZI(
        id = "liangzi",
        displayName = "量子资源",
        category = VideoCategory.MOVIES_TV,
        baseUrl = "https://cj.lziapi.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),
    FEIFAN(
        id = "feifan",
        displayName = "非凡资源",
        category = VideoCategory.MOVIES_TV,
        baseUrl = "https://cj.ffzyapi.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),
    ZY360(
        id = "zy360",
        displayName = "360资源",
        category = VideoCategory.MOVIES_TV,
        baseUrl = "https://360zy.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),

    // L2-2：番剧动画
    MODU_ANIME(
        id = "modu_anime",
        displayName = "魔都动漫",
        category = VideoCategory.ANIME,
        baseUrl = "https://www.mdzyapi.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),
    ZY360_ANIME(
        id = "zy360_anime",
        displayName = "360动漫",
        category = VideoCategory.ANIME,
        baseUrl = "https://360zy.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),

    // L2-3：纪录与公开课
    CCTV_DOC(
        id = "cctv_doc",
        displayName = "央视纪录与科教",
        category = VideoCategory.DOCUMENTARY_OPEN,
        baseUrl = "https://api.cntv.cn",
    ),
    CURATED_DOC(
        id = "curated_doc",
        displayName = "精选纪录片",
        category = VideoCategory.DOCUMENTARY_OPEN,
        baseUrl = "https://cj.lziapi.com/api.php/provide/vod/",
        supportsEpisodes = true,
    ),
    NASA_DOC(
        id = "nasa_doc",
        displayName = "NASA 地球与深空",
        category = VideoCategory.DOCUMENTARY_OPEN,
        baseUrl = "https://images-api.nasa.gov",
    ),
    TED(
        id = "ted",
        displayName = "TED Talks",
        category = VideoCategory.DOCUMENTARY_OPEN,
        baseUrl = "https://www.ted.com",
    ),
    ARCHIVE_DOC(
        id = "archive_doc",
        displayName = "Internet Archive",
        category = VideoCategory.DOCUMENTARY_OPEN,
        baseUrl = "https://archive.org",
    ),

    // L2-4：成人影片
    MISSAV(
        id = "missav",
        displayName = "MissAV",
        category = VideoCategory.ADULT,
        baseUrl = "https://missav.ws",
        supportsDirectories = true,
        supportsAccount = true,
        supportsHoverPreview = true,
        supportsSeekPreview = true,
    ),
    HANIME1(
        id = "hanime1",
        displayName = "Hanime1",
        category = VideoCategory.ADULT,
        baseUrl = "https://hanime1.me",
        supportsEpisodes = true,
    ),
    ;

    companion object {
        fun forCategory(category: VideoCategory): List<VideoSource> =
            entries.filter { it.category == category }

        fun defaultFor(category: VideoCategory): VideoSource =
            forCategory(category).first()

        fun fromId(id: String): VideoSource? =
            entries.firstOrNull { it.id == id }
    }
}

data class VideoFilterOption(
    val id: String,
    val title: String,
)

/**
 * 源声明的 L4 分类/筛选维度。
 * `primary = true` 的首个维度展示在列表顶部随滚单行分类条中，其余维度进入右上 Tune 抽屉。
 */
data class VideoFilterGroup(
    val id: String,
    val title: String,
    val selected: String,
    val options: List<VideoFilterOption>,
    val primary: Boolean = false,
)

enum class VideoCardAspect {
    LANDSCAPE_16_9,
    POSTER_2_3,
}

data class VideoCardItem(
    val id: String,
    val title: String,
    val coverUrl: String? = null,
    val coverReferer: String? = null,
    val badge: String? = null,
    val duration: String? = null,
    val subtitle: String? = null,
)

data class VideoSourcePage(
    val items: List<VideoCardItem>,
    val nextPage: Int? = null,
    val filterGroups: List<VideoFilterGroup> = emptyList(),
    val cardAspect: VideoCardAspect = VideoCardAspect.LANDSCAPE_16_9,
)

data class VideoEpisode(
    val id: String,
    val title: String,
    val playbackUrl: String? = null,
    val isStandaloneVideo: Boolean = false,
)

data class VideoQualityOption(
    val label: String,
    val url: String,
)

data class VideoPlayback(
    val url: String,
    val referer: String? = null,
    val qualities: List<VideoQualityOption> = emptyList(),
)

data class VideoSourceDetail(
    val source: VideoSource,
    val id: String,
    val title: String,
    val coverUrl: String? = null,
    val coverReferer: String? = null,
    val duration: String? = null,
    val publisher: String? = null,
    val description: String? = null,
    val tags: List<String> = emptyList(),
    val metadata: List<Pair<String, String>> = emptyList(),
    val episodes: List<VideoEpisode> = emptyList(),
    val playback: VideoPlayback? = null,
)

interface VideoSourceApi {
    val source: VideoSource

    suspend fun getVideos(
        page: Int,
        filters: Map<String, String> = emptyMap(),
    ): VideoSourcePage

    suspend fun search(query: String, page: Int): VideoSourcePage

    suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage = search(query, page)

    suspend fun searchTag(
        tag: String,
        page: Int,
        filters: Map<String, String> = emptyMap(),
    ): VideoSourcePage = search(tag, page, filters)

    suspend fun getDetail(id: String): VideoSourceDetail

    suspend fun resolveEpisode(videoId: String, episode: VideoEpisode): VideoPlayback {
        val url = episode.playbackUrl?.takeIf { it.isNotBlank() }
            ?: error("Missing playback URL for ${source.id}:$videoId/${episode.id}")
        return VideoPlayback(url = url, referer = null)
    }
}

class VideoRepository(sources: List<VideoSourceApi>) {
    val available: List<VideoSourceApi> = sources.distinctBy { it.source }
    private val bySource = available.associateBy { it.source }

    fun sourcesFor(category: VideoCategory): List<VideoSource> =
        available.map { it.source }.filter { it.category == category }

    fun getOrNull(source: VideoSource): VideoSourceApi? = bySource[source]

    operator fun get(source: VideoSource): VideoSourceApi = bySource.getValue(source)
}
