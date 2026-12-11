package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import app.missu.data.novel.novelArray
import app.missu.data.novel.novelInt
import app.missu.data.novel.novelObject
import app.missu.data.novel.novelText
import app.missu.data.novel.toNovelJson
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.jsoup.Jsoup

/**
 * 央视纪录与科教公开 JSON 源（CCTV-9 纪录 / CCTV-10 科教）。
 *
 * 契约实测（2026-12-12）：
 * - 列表：`https://api.cntv.cn/NewVideo/getVideoListByColumn?id={TOPC}&n=20&sort=desc&p={page}&mode=0&serviceId=tvcctv`
 * - 播放流：`https://vdn.apps.cntv.cn/api/getHttpVideoInfo.do?pid={guid}` 直出 `hls_url`（`.m3u8`），无需签名或登录
 * - 搜索：`https://search.cctv.com/ifsearch.php` 返回视频结果，详情按 `urllink` 页面中的 `guid` 换取 `hls_url`
 */
class CctvVideoApi(
    private val client: ComicHttpClient,
) : VideoSourceApi {
    override val source: VideoSource = VideoSource.CCTV_DOC

    override suspend fun getVideos(
        page: Int,
        filters: Map<String, String>,
    ): VideoSourcePage {
        val selectedColumn = filters[FILTER_COLUMN]?.takeIf { id ->
            COLUMNS.any { it.id == id }
        } ?: COLUMNS.first().id
        val url = "https://api.cntv.cn/NewVideo/getVideoListByColumn".toHttpUrl().newBuilder()
            .addQueryParameter("id", selectedColumn)
            .addQueryParameter("n", PAGE_SIZE.toString())
            .addQueryParameter("sort", "desc")
            .addQueryParameter("p", page.toString())
            .addQueryParameter("mode", "0")
            .addQueryParameter("serviceId", "tvcctv")
            .build()
            .toString()
        val root = client.get(url, referer = "https://tv.cctv.com/", accept = "application/json")
            .toNovelJson().novelObject()
        val data = root?.get("data").novelObject()
        val total = data?.get("total").novelInt() ?: 0
        val columnName = COLUMNS.firstOrNull { it.id == selectedColumn }?.title
        val items = data?.get("list").novelArray().orEmpty().mapNotNull { el ->
            val obj = el.novelObject() ?: return@mapNotNull null
            val guid = obj["guid"].novelText()?.trim() ?: return@mapNotNull null
            val title = obj["title"].novelText()?.trim() ?: return@mapNotNull null
            if (guid.isEmpty() || title.isEmpty()) return@mapNotNull null
            val image = obj["image"].novelText()?.trim()?.takeIf { it.startsWith("http") }
            val duration = obj["length"].novelText()?.trim()?.takeIf { it.isNotEmpty() }
            VideoCardItem(
                id = guid,
                title = title,
                coverUrl = image,
                duration = duration,
                subtitle = columnName,
            )
        }.distinctBy { it.id }
        val nextPage = if (items.isNotEmpty() && page * PAGE_SIZE < total) page + 1 else null
        val filterGroups = listOf(
            VideoFilterGroup(
                id = FILTER_COLUMN,
                title = "栏目",
                selected = selectedColumn,
                options = COLUMNS,
                primary = true,
            ),
        )
        return VideoSourcePage(items = items, nextPage = nextPage, filterGroups = filterGroups)
    }

    override suspend fun search(query: String, page: Int): VideoSourcePage {
        val url = "https://search.cctv.com/ifsearch.php".toHttpUrl().newBuilder()
            .addQueryParameter("page", page.toString())
            .addQueryParameter("qtext", query)
            .addQueryParameter("sort", "relevance")
            .addQueryParameter("pageSize", PAGE_SIZE.toString())
            .addQueryParameter("type", "video")
            .addQueryParameter("vtime", "-1")
            .addQueryParameter("datepid", "1")
            .addQueryParameter("channel", "")
            .addQueryParameter("pageflag", "0")
            .addQueryParameter("qtext_str", query)
            .build()
            .toString()
        val root = client.get(url, referer = "https://search.cctv.com/", accept = "application/json")
            .toNovelJson().novelObject()
        val items = root?.get("list").novelArray().orEmpty().mapNotNull { el ->
            val obj = el.novelObject() ?: return@mapNotNull null
            val link = obj["urllink"].novelText()?.trim().orEmpty()
            val rawTitle = obj["all_title"].novelText() ?: obj["title"].novelText() ?: return@mapNotNull null
            val title = Jsoup.parse(rawTitle).text().trim()
            if (title.isEmpty() || !link.startsWith("http")) return@mapNotNull null
            val image = obj["imglink"].novelText()?.trim()?.takeIf { it.startsWith("http") }
            val durationSec = obj["durations"].novelInt()
            val duration = durationSec?.takeIf { it > 0 }?.let { sec -> "%d:%02d".format(sec / 60, sec % 60) }
            val channel = obj["channel"].novelText()?.trim()?.takeIf { it.isNotEmpty() }
            val imageGuid = image?.let { IMG_GUID_REGEX.find(it)?.groupValues?.getOrNull(1) }
            VideoCardItem(
                id = imageGuid ?: (URL_ID_PREFIX + link),
                title = title,
                coverUrl = image,
                duration = duration,
                subtitle = channel,
            )
        }.distinctBy { it.id }
        val nextPage = if (items.size >= PAGE_SIZE) page + 1 else null
        return VideoSourcePage(items = items, nextPage = nextPage)
    }

    override suspend fun getDetail(id: String): VideoSourceDetail {
        val guid = if (id.startsWith(URL_ID_PREFIX)) {
            resolveGuidFromPage(id.removePrefix(URL_ID_PREFIX))
        } else {
            id
        }
        val infoUrl = "https://vdn.apps.cntv.cn/api/getHttpVideoInfo.do".toHttpUrl().newBuilder()
            .addQueryParameter("pid", guid)
            .build()
            .toString()
        val root = client.get(infoUrl, referer = "https://tv.cctv.com/", accept = "application/json")
            .toNovelJson().novelObject()
            ?: error("Unable to resolve CCTV video info for $guid")
        val title = root["title"].novelText()?.trim().orEmpty().ifBlank { guid }
        val hlsUrl = root["hls_url"].novelText()?.trim()?.takeIf { it.startsWith("http") }
        val videoObj = root["video"].novelObject()
        val chapters = videoObj?.get("chapters4").novelArray()
            ?: videoObj?.get("chapters2").novelArray()
            ?: videoObj?.get("chapters").novelArray()
        val firstChapter = chapters?.firstOrNull()?.novelObject()
        val cover = firstChapter?.get("image").novelText()?.trim()?.takeIf { it.startsWith("http") }
        val fallbackMp4 = firstChapter?.get("url").novelText()?.trim()?.takeIf { it.startsWith("http") }
        val streamUrl = hlsUrl ?: fallbackMp4
        val metadata = buildList {
            root["play_channel"].novelText()?.takeIf { it.isNotBlank() }?.let { add("频道" to it) }
            root["f_pgmtime"].novelText()?.takeIf { it.isNotBlank() }?.let { add("播出时间" to it) }
            root["tag"].novelText()?.takeIf { it.isNotBlank() }?.let { add("标签" to it) }
        }
        return VideoSourceDetail(
            source = source,
            id = id,
            title = title,
            coverUrl = cover,
            metadata = metadata,
            playback = streamUrl?.let { VideoPlayback(url = it, referer = "https://tv.cctv.com/") },
        )
    }

    private suspend fun resolveGuidFromPage(pageUrl: String): String {
        val html = client.get(pageUrl, referer = "https://tv.cctv.com/")
        val match = GUID_REGEX.find(html)
            ?: error("Unable to locate CCTV video guid in $pageUrl")
        return match.groupValues[1]
    }

    private companion object {
        const val FILTER_COLUMN = "column"
        const val PAGE_SIZE = 20
        const val URL_ID_PREFIX = "url:"
        val GUID_REGEX = Regex("""(?:guid|videoCenterId)\s*[:=]\s*["']([0-9a-fA-F]{32})["']""")
        val IMG_GUID_REGEX = Regex("""/([0-9a-fA-F]{32})-\d+\.""")

        val COLUMNS = listOf(
            VideoFilterOption("TOPC1451378967257534", "动物世界"),
            VideoFilterOption("TOPC1451525103989666", "人与自然"),
            VideoFilterOption("TOPC1554187056533820", "秘境之眼"),
            VideoFilterOption("TOPC1451469288523874", "人文地理"),
            VideoFilterOption("TOPC1451557421544786", "地理·中国"),
            VideoFilterOption("TOPC1451469241240836", "寰宇视野"),
            VideoFilterOption("TOPC1451469617360656", "故事·中国"),
            VideoFilterOption("TOPC1451557893544236", "探索·发现"),
            VideoFilterOption("TOPC1451557052519584", "百家讲坛"),
            VideoFilterOption("TOPC1575253587571324", "跟着书本去旅行"),
        )
    }
}
