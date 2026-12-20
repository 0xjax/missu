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
 * NOTE: 站点无公开 JSON 接口，列表、筛选与详情均消费服务端直出 HTML。
 * 契约实测（2026-12-12）：
 * - `https://hanime1.me/search?genre=...&sort=...&page=N` 返回直出视频卡与分页；
 * - `https://hanime1.me/watch?v={id}` 内联 `<source src="https://vdownload.hembed.com/...mp4?secure=..." size="1080|720|480">` 直出流。
 */
class Hanime1VideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.HANIME1

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val genre = filters[FILTER_GENRE].orEmpty().takeIf { id ->
            GENRES.any { it.id == id }
        } ?: "裏番"
        val sort = filters[FILTER_SORT].orEmpty().takeIf { id ->
            SORTS.any { it.id == id }
        } ?: "最新上市"
        val url = "${source.baseUrl}/search".toHttpUrl().newBuilder()
            .addQueryParameter("genre", genre)
            .addQueryParameter("sort", sort)
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
            .toString()
        val html = client.get(url, referer = source.baseUrl)
        val (items, hasNext) = withContext(Dispatchers.Default) {
            val doc = Jsoup.parse(html, url)
            val parsed = parseCards(doc)
            val next = doc.selectFirst("a[rel=next], .pagination a[href*=page=${page + 1}]") != null
            parsed to next
        }
        return VideoSourcePage(
            items = items,
            nextPage = if (items.isNotEmpty() && hasNext) page + 1 else null,
            filterGroups = listOf(
                VideoFilterGroup(
                    id = FILTER_GENRE,
                    title = "类型",
                    selected = genre,
                    options = GENRES,
                    primary = true,
                ),
                VideoFilterGroup(
                    id = FILTER_SORT,
                    title = "排序",
                    selected = sort,
                    options = SORTS,
                    primary = false,
                ),
            ),
        )
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage {
        val url = "${source.baseUrl}/search".toHttpUrl().newBuilder()
            .addQueryParameter("query", query)
            .apply { if (page > 1) addQueryParameter("page", page.toString()) }
            .build()
            .toString()
        val html = client.get(url, referer = source.baseUrl)
        val (items, hasNext) = withContext(Dispatchers.Default) {
            val doc = Jsoup.parse(html, url)
            val parsed = parseCards(doc)
            val next = doc.selectFirst("a[rel=next], .pagination a[href*=page=${page + 1}]") != null
            parsed to next
        }
        return VideoSourcePage(
            items = items,
            nextPage = if (items.isNotEmpty() && hasNext) page + 1 else null,
        )
    }

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val watchUrl = "${source.baseUrl}/watch?v=$id"
        val html = client.get(watchUrl, referer = source.baseUrl)
        return withContext(Dispatchers.Default) {
            val doc = Jsoup.parse(html, watchUrl)
            val titleEl = doc.selectFirst("h3#shareBtn-title, h1, meta[property=og:title]")
            val title = when {
                titleEl == null -> id
                titleEl.tagName() == "meta" -> titleEl.attr("content")
                else -> titleEl.text()
            }.trim().ifBlank { id }
            val cover = doc.selectFirst("video#player")?.attr("poster")?.takeIf { it.startsWith("http") }
                ?: doc.selectFirst("meta[property=og:image]")?.attr("content")?.takeIf { it.startsWith("http") }
            val descEl = doc.selectFirst(".video-description-panel .caption, meta[property=og:description]")
            val description = when {
                descEl == null -> null
                descEl.tagName() == "meta" -> descEl.attr("content")
                else -> descEl.text()
            }?.trim()?.takeIf { it.isNotEmpty() }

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
                .map { it.text().trim() }
                .filter { it.isNotEmpty() }
                .distinct()
                .take(10)
            val metadata = buildList {
                if (qualities.isNotEmpty()) {
                    add("画质" to qualities.joinToString(" / ") { it.label })
                }
                if (tags.isNotEmpty()) add("标签" to tags.joinToString(" · "))
                add("来源" to "Hanime1")
            }

            VideoSourceDetail(
                source = source,
                id = id,
                title = title,
                coverUrl = cover,
                coverReferer = source.baseUrl,
                description = description,
                metadata = metadata,
                playback = streamUrl?.let {
                    VideoPlayback(
                        url = it,
                        referer = watchUrl,
                        qualities = qualities,
                    )
                },
            )
        }
    }

    private fun parseCards(doc: Document): List<VideoCardItem> {
        val seen = linkedMapOf<String, VideoCardItem>()
        doc.select("a[href*=/watch?v=]").forEach { link ->
            val href = link.attr("abs:href").ifEmpty { link.attr("href") }
            val id = WATCH_ID_REGEX.find(href)?.groupValues?.getOrNull(1) ?: return@forEach
            val container = link.closest(".video-item-container, .home-rows-videos-div, .card-mobile-panel, .col-xs-6") ?: link
            val title = container.selectFirst(".card-mobile-title, .home-rows-videos-title, .title")
                ?.text()?.trim()?.takeIf { it.isNotEmpty() }
                ?: link.attr("title").trim().ifEmpty { link.text().trim() }
            if (title.isEmpty()) return@forEach
            val img = container.select("img").lastOrNull { el ->
                val src = el.attr("src").ifEmpty { el.attr("data-src") }
                src.startsWith("http") && !src.contains("background", ignoreCase = true)
            } ?: container.selectFirst("img")
            val cover = if (img != null) {
                img.attr("data-src").ifEmpty { img.attr("src") }.takeIf { it.startsWith("http") }
            } else {
                null
            }
            val duration = container.selectFirst(".card-mobile-duration, .duration")
                ?.text()?.trim()?.takeIf { it.isNotEmpty() }
            val existing = seen[id]
            if (existing == null || (existing.coverUrl == null && cover != null)) {
                seen[id] = VideoCardItem(
                    id = id,
                    title = title,
                    coverUrl = cover ?: existing?.coverUrl,
                    coverReferer = source.baseUrl,
                    duration = duration ?: existing?.duration,
                )
            }
        }
        return seen.values.toList()
    }

    private companion object {
        const val FILTER_GENRE = "genre"
        const val FILTER_SORT = "sort"
        val WATCH_ID_REGEX = Regex("""watch\?v=(\d+)""")
        val MP4_FALLBACK_REGEX = Regex("""https://[^"'\s]+\.mp4[^"'\s]*""")

        val GENRES = listOf(
            VideoFilterOption("裏番", "裏番"),
            VideoFilterOption("泡麵番", "泡麵番"),
            VideoFilterOption("Motion Anime", "Motion Anime"),
            VideoFilterOption("3DCG", "3DCG"),
            VideoFilterOption("2.5D", "2.5D"),
            VideoFilterOption("2D動畫", "2D動畫"),
            VideoFilterOption("MMD", "MMD"),
            VideoFilterOption("Cosplay", "Cosplay"),
            VideoFilterOption("新番預告", "新番預告"),
        )

        val SORTS = listOf(
            VideoFilterOption("最新上市", "最新上市"),
            VideoFilterOption("最新上傳", "最新上傳"),
            VideoFilterOption("本日排行", "本日排行"),
            VideoFilterOption("本週排行", "本週排行"),
            VideoFilterOption("本月排行", "本月排行"),
            VideoFilterOption("觀看次數", "觀看次數"),
        )
    }
}
