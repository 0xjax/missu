package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup
import org.jsoup.nodes.Document

/**
 * Hanime1（成人动画 / 里番 / 3DCG）HTML 视频源。
 *
 * NOTE: 站点无公开 JSON 接口，列表、筛选、标签与详情均消费服务端直出 HTML。
 * 契约实测（2026-12-21，经真实浏览器 DOM 核验）：
 * - `https://hanime1.me/search?genre=...&sort=...&duration=...&page=N` 返回直出视频卡与分页；
 *   「裏番」「泡麵番」直出 `.home-rows-videos-div` 竖版 2:3 封面（268×394），其余类目直出 `.video-item-container` 横版 16:9 卡片；
 * - 服务端 `search?query=...` 原生兼容简繁互通；标签精确筛选参数为 `tags[]={tag}`；
 *   两者与默认浏览页共享同一 `/search` 端点，可组合 `genre` / `sort` / `duration` / `page`；
 * - `https://hanime1.me/watch?v={id}` 内联 `<source src="https://vdownload.hembed.com/...mp4?secure=..." size="1080|720|480">`、
 *   发布方 `a#video-artist-name`、正文 `.video-description-panel .video-caption-text`、标签 `.single-video-tag a`（带 `(N)` 计数后缀）
 *   以及同系列播放清单 `.video-playlist-wrapper .video-title a[href*="/watch?v="]`。
 */
class Hanime1VideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.HANIME1

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage = fetchSearchPage(
        page = page,
        filters = filters,
        defaultGenre = "裏番",
        genresOrder = GENRES,
    )

    override suspend fun search(query: String, page: Int): VideoSourcePage =
        search(query, page, emptyMap())

    override suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage = fetchSearchPage(
        page = page,
        filters = filters,
        defaultGenre = "全部",
        genresOrder = SEARCH_GENRES,
        query = query,
    )

    override suspend fun searchTag(
        tag: String,
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage = fetchSearchPage(
        page = page,
        filters = filters,
        defaultGenre = "全部",
        genresOrder = SEARCH_GENRES,
        tag = normalizeTag(tag),
    )

    private suspend fun fetchSearchPage(
        page: Int,
        filters: Map<String, String>,
        defaultGenre: String,
        genresOrder: List<VideoFilterOption>,
        query: String? = null,
        tag: String? = null,
    ): VideoSourcePage {
        val genre = filters[FILTER_GENRE].orEmpty().takeIf { id ->
            GENRES.any { it.id == id }
        } ?: defaultGenre
        val sort = filters[FILTER_SORT].orEmpty().takeIf { id ->
            SORTS.any { it.id == id }
        } ?: "最新上市"
        val duration = filters[FILTER_DURATION].orEmpty().takeIf { id ->
            DURATIONS.any { it.id == id }
        } ?: ""
        val url = buildSearchUrl(
            page = page,
            genre = genre,
            sort = sort,
            duration = duration,
            query = query,
            tag = tag,
        )
        val html = client.get(url, referer = source.baseUrl)
        val parsed = withContext(Dispatchers.Default) {
            parseListHtml(html, url, page)
        }
        return VideoSourcePage(
            items = parsed.items,
            nextPage = parsed.nextPage,
            filterGroups = listOf(
                VideoFilterGroup(
                    id = FILTER_GENRE,
                    title = "genre",
                    selected = genre,
                    options = genresOrder,
                    primary = true,
                ),
                VideoFilterGroup(
                    id = FILTER_SORT,
                    title = "sort",
                    selected = sort,
                    options = SORTS,
                    primary = false,
                ),
                VideoFilterGroup(
                    id = FILTER_DURATION,
                    title = "duration",
                    selected = duration,
                    options = DURATIONS,
                    primary = false,
                ),
            ),
            cardAspect = parsed.cardAspect,
        )
    }

    internal fun buildSearchUrl(
        page: Int,
        genre: String,
        sort: String,
        duration: String,
        query: String? = null,
        tag: String? = null,
    ): String = "${source.baseUrl}/search".toHttpUrl().newBuilder()
        .apply {
            if (!query.isNullOrEmpty()) addQueryParameter("query", query)
            if (!tag.isNullOrEmpty()) addQueryParameter("tags[]", tag)
            addQueryParameter("genre", genre)
            addQueryParameter("sort", sort)
            if (duration.isNotEmpty()) addQueryParameter("duration", duration)
            if (page > 1) addQueryParameter("page", page.toString())
        }
        .build()
        .toString()

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val watchUrl = "${source.baseUrl}/watch?v=$id"
        val html = client.get(watchUrl, referer = source.baseUrl)
        return withContext(Dispatchers.Default) {
            parseDetailHtml(html, watchUrl, id)
        }
    }

    override suspend fun resolveEpisode(videoId: String, episode: VideoEpisode): VideoPlayback {
        val detail = getDetail(episode.id)
        return detail.playback ?: error("Missing playback URL for ${source.id}:${episode.id}")
    }

    internal data class ParsedList(
        val items: List<VideoCardItem>,
        val nextPage: Int?,
        val cardAspect: VideoCardAspect,
    )

    internal fun parseListHtml(html: String, baseUrl: String, page: Int): ParsedList {
        val doc = Jsoup.parse(html, baseUrl)
        val items = parseCards(doc)
        val hasNext = doc.selectFirst("a[rel=next], .pagination a[href*=page=${page + 1}]") != null
        val cardAspect = if (doc.selectFirst(".home-rows-videos-div") != null) {
            VideoCardAspect.POSTER_2_3
        } else {
            VideoCardAspect.LANDSCAPE_16_9
        }
        return ParsedList(
            items = items,
            nextPage = if (items.isNotEmpty() && hasNext) page + 1 else null,
            cardAspect = cardAspect,
        )
    }

    internal fun parseDetailHtml(html: String, watchUrl: String, id: String): VideoSourceDetail {
        val doc = Jsoup.parse(html, watchUrl)
        val titleEl = doc.selectFirst("h3#shareBtn-title, h1, meta[property=og:title]")
        val title = when {
            titleEl == null -> id
            titleEl.tagName() == "meta" -> titleEl.attr("content")
            else -> titleEl.text()
        }.trim().ifBlank { id }
        val cover = doc.selectFirst("video#player")?.attr("poster")?.takeIf { it.startsWith("http") }
            ?: doc.selectFirst("meta[property=og:image]")?.attr("content")?.takeIf { it.startsWith("http") }
        val descEl = doc.selectFirst(
            ".video-description-panel .video-caption-text, .video-description-panel .caption, meta[property=og:description]",
        )
        val description = when {
            descEl == null -> null
            descEl.tagName() == "meta" -> descEl.attr("content")
            else -> descEl.text()
        }?.trim()?.takeIf { it.isNotEmpty() }

        val publisher = doc.selectFirst("a#video-artist-name")
            ?.text()?.trim()?.takeIf { it.isNotEmpty() }

        val statsText = doc.selectFirst(".video-description-panel .hidden-xs")?.text().orEmpty()
        val releaseDate = RELEASE_DATE_REGEX.find(statsText)?.value
        val views = VIEWS_REGEX.find(statsText)?.groupValues?.getOrNull(1)?.trim()?.takeIf { it.isNotEmpty() }

        val sources = doc.select("video source[src]").mapNotNull { el ->
            val src = el.attr("src").trim()
            if (!src.startsWith("http")) return@mapNotNull null
            val quality = el.attr("size").toIntOrNull() ?: 0
            src to quality
        }.sortedByDescending { it.second }
            .distinctBy { (src, size) -> if (size > 0) "${size}p" else src }
        val qualities = sources.mapNotNull { (src, size) ->
            val label = size.takeIf { it > 0 }?.let { "${it}p" } ?: return@mapNotNull null
            VideoQualityOption(label = label, url = src)
        }
        val streamUrl = sources.firstOrNull()?.first
            ?: MP4_FALLBACK_REGEX.find(html)?.value

        val tags = doc.select("a.single-video-tag, .single-video-tag a")
            .map { normalizeTag(it.text()) }
            .filter { it.isNotEmpty() }
            .distinct()
            .take(15)

        val episodes = parsePlaylistEpisodes(doc)
        val duration = parsePlaylistDuration(doc, id)

        val metadata = buildList {
            if (qualities.isNotEmpty()) {
                add("quality" to qualities.joinToString(" / ") { it.label })
            }
            releaseDate?.let { add("release_date" to it) }
            views?.let { add("views" to it) }
            add("source" to "Hanime1")
        }

        return VideoSourceDetail(
            source = source,
            id = id,
            title = title,
            coverUrl = cover,
            coverReferer = source.baseUrl,
            duration = duration,
            publisher = publisher,
            description = description,
            tags = tags,
            metadata = metadata,
            episodes = episodes,
            playback = streamUrl?.let {
                VideoPlayback(
                    url = it,
                    referer = watchUrl,
                    qualities = qualities,
                )
            },
        )
    }

    private fun parsePlaylistEpisodes(doc: Document): List<VideoEpisode> {
        val seen = linkedMapOf<String, VideoEpisode>()
        doc.select(".video-playlist-wrapper .video-title a[href*=/watch?v=]").forEach { link ->
            val href = link.attr("abs:href").ifEmpty { link.attr("href") }
            val epId = WATCH_ID_REGEX.find(href)?.groupValues?.getOrNull(1) ?: return@forEach
            val epTitle = link.text().trim()
            if (epTitle.isNotEmpty() && epId !in seen) {
                seen[epId] = VideoEpisode(id = epId, title = epTitle, isStandaloneVideo = true)
            }
        }
        // NOTE: 原站播放清单按最新集倒序排列（如第2话在前、第1话在后），仅多集时反转为正序便于连看。
        return if (seen.size > 1) seen.values.toList().reversed() else emptyList()
    }

    private fun parsePlaylistDuration(doc: Document, currentId: String): String? {
        doc.select(".video-playlist-wrapper .thumb-container a[href*=/watch?v=]").forEach { link ->
            val href = link.attr("abs:href").ifEmpty { link.attr("href") }
            val epId = WATCH_ID_REGEX.find(href)?.groupValues?.getOrNull(1)
            if (epId == currentId) {
                val explicit = link.selectFirst(".duration")?.text()?.trim()?.takeIf { it.isNotEmpty() }
                if (explicit != null) return explicit
                val matched = DURATION_REGEX.find(link.text())?.value
                if (matched != null) return matched
            }
        }
        return null
    }

    private fun parseCards(doc: Document): List<VideoCardItem> {
        val seen = linkedMapOf<String, VideoCardItem>()
        doc.select("a[href*=/watch?v=]").forEach { link ->
            val href = link.attr("abs:href").ifEmpty { link.attr("href") }
            val id = WATCH_ID_REGEX.find(href)?.groupValues?.getOrNull(1) ?: return@forEach
            val container = link.closest(".video-item-container, .home-rows-videos-div, .card-mobile-panel, .col-xs-6") ?: link
            val title = container.selectFirst(".home-rows-videos-title, .title, .card-mobile-title")
                ?.text()?.trim()?.takeIf { it.isNotEmpty() }
                ?: link.attr("title").trim().ifEmpty { link.text().trim() }
            if (title.isEmpty()) return@forEach
            val img = container.selectFirst("img.main-thumb")
                ?: container.select("img").lastOrNull { el ->
                    val src = el.attr("src").ifEmpty { el.attr("data-src") }
                    src.startsWith("http") && !src.contains("background", ignoreCase = true)
                }
                ?: container.selectFirst("img")
            val cover = if (img != null) {
                img.attr("data-src").ifEmpty { img.attr("src") }.takeIf { it.startsWith("http") }
            } else {
                null
            }
            val duration = container.selectFirst(".duration, .card-mobile-duration")
                ?.text()?.trim()?.takeIf { it.isNotEmpty() }
            val subtitle = container.selectFirst(".subtitle a")
                ?.text()?.trim()?.takeIf { it.isNotEmpty() }
            val existing = seen[id]
            if (existing == null || (existing.coverUrl == null && cover != null)) {
                seen[id] = VideoCardItem(
                    id = id,
                    title = title,
                    coverUrl = cover ?: existing?.coverUrl,
                    coverReferer = source.baseUrl,
                    duration = duration ?: existing?.duration,
                    subtitle = subtitle ?: existing?.subtitle,
                )
            }
        }
        return seen.values.toList()
    }

    private fun normalizeTag(raw: String): String =
        raw.replace('\u00a0', ' ').trim().replace(TAG_COUNT_SUFFIX_REGEX, "").trim()

    private companion object {
        const val FILTER_GENRE = "genre"
        const val FILTER_SORT = "sort"
        const val FILTER_DURATION = "duration"
        val WATCH_ID_REGEX = Regex("""watch\?v=(\d+)""")
        val MP4_FALLBACK_REGEX = Regex("""https://[^"'\s]+\.mp4[^"'\s]*""")
        val TAG_COUNT_SUFFIX_REGEX = Regex("""\s*\(\d+\)\s*$""")
        val RELEASE_DATE_REGEX = Regex("""\b\d{4}-\d{2}-\d{2}\b""")
        val VIEWS_REGEX = Regex("""觀看次數[：:]\s*([^\s]+)""")
        val DURATION_REGEX = Regex("""\b\d{1,2}:\d{2}(?::\d{2})?\b""")

        val GENRES = listOf(
            VideoFilterOption("裏番", "裏番"),
            VideoFilterOption("泡麵番", "泡麵番"),
            VideoFilterOption("Motion Anime", "Motion Anime"),
            VideoFilterOption("3DCG", "3DCG"),
            VideoFilterOption("2.5D", "2.5D"),
            VideoFilterOption("2D動畫", "2D動畫"),
            VideoFilterOption("AI生成", "AI生成"),
            VideoFilterOption("MMD", "MMD"),
            VideoFilterOption("Cosplay", "Cosplay"),
            VideoFilterOption("新番預告", "新番預告"),
            VideoFilterOption("全部", "全部"),
        )

        // 标签与关键词搜索页默认不限定分类，将「全部」置首避免默认选中项落于分类条末端。
        val SEARCH_GENRES = listOf(GENRES.last()) + GENRES.dropLast(1)

        val SORTS = listOf(
            VideoFilterOption("最新上市", "最新上市"),
            VideoFilterOption("最新上傳", "最新上傳"),
            VideoFilterOption("本日排行", "本日排行"),
            VideoFilterOption("本週排行", "本週排行"),
            VideoFilterOption("本月排行", "本月排行"),
            VideoFilterOption("觀看次數", "觀看次數"),
            VideoFilterOption("讚好比例", "讚好比例"),
            VideoFilterOption("時長最長", "時長最長"),
            VideoFilterOption("他們在看", "他們在看"),
        )

        val DURATIONS = listOf(
            VideoFilterOption("", "全部"),
            VideoFilterOption("1 分鐘 +", "1 分鐘 +"),
            VideoFilterOption("5 分鐘 +", "5 分鐘 +"),
            VideoFilterOption("10 分鐘 +", "10 分鐘 +"),
            VideoFilterOption("20 分鐘 +", "20 分鐘 +"),
            VideoFilterOption("30 分鐘 +", "30 分鐘 +"),
            VideoFilterOption("60 分鐘 +", "60 分鐘 +"),
            VideoFilterOption("0 - 10 分鐘", "0 - 10 分鐘"),
            VideoFilterOption("0 - 20 分鐘", "0 - 20 分鐘"),
        )
    }
}
