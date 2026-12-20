package app.missu.data.video

import app.missu.data.comic.ComicHttpClient
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * 锁定 Hanime1 实测 HTML 契约（2026-12-21 真实浏览器 DOM 核验）：
 * - 「裏番」「泡麵番」直出 `.home-rows-videos-div` 竖版 2:3 封面；
 * - 「3DCG」及普通搜索直出 `.video-item-container` 横版 16:9 卡片（含时长与发布方副标题）；
 * - 详情页提取多画质 `<source size="...">`、发布方 `a#video-artist-name`、正文 `.video-caption-text`、
 *   去除 `(N)` 计数后缀的标签、发布日期/观看次数、以及去重正序后的同系列播放清单选集。
 */
class Hanime1VideoApiTest {

    private val api = Hanime1VideoApi(
        ComicHttpClient(
            baseClient = OkHttpClient(),
            cookieJar = object : CookieJar {
                override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) = Unit
                override fun loadForRequest(url: HttpUrl): List<Cookie> = emptyList()
            },
        ),
    )

    @Test
    fun parsePosterListHtmlDetectsVerticalAspectAndPagination() {
        val html = """
            <html><body>
              <div class="home-rows-videos-wrapper">
                <a href="https://ads.example.com/promo">
                  <div class="home-rows-videos-div"><img src="https://vdownload.hembed.com/image/icon/ad.jpg"></div>
                </a>
                <a href="https://hanime1.me/watch?v=409202">
                  <div class="home-rows-videos-div search-videos">
                    <div class="video-card-inner">
                      <img loading="lazy" src="https://vdownload.hembed.com/image/cover/409202.jpg?secure=abc">
                      <div class="home-rows-videos-title">個性認真的你與令人沉溺的身體</div>
                    </div>
                  </div>
                </a>
                <a href="https://hanime1.me/watch?v=409205">
                  <div class="home-rows-videos-div search-videos">
                    <div class="video-card-inner">
                      <img loading="lazy" src="https://vdownload.hembed.com/image/cover/409205.jpg?secure=def">
                      <div class="home-rows-videos-title">NTR騎士 2</div>
                    </div>
                  </div>
                </a>
              </div>
              <ul class="pagination"><a rel="next" href="/search?genre=%E8%A3%8F%E7%95%AA&page=2">›</a></ul>
            </body></html>
        """.trimIndent()

        val parsed = api.parseListHtml(html, "https://hanime1.me/search?genre=%E8%A3%8F%E7%95%AA", page = 1)
        assertEquals(VideoCardAspect.POSTER_2_3, parsed.cardAspect)
        assertEquals(2, parsed.nextPage)
        assertEquals(2, parsed.items.size)
        assertEquals("409202", parsed.items[0].id)
        assertEquals("個性認真的你與令人沉溺的身體", parsed.items[0].title)
        assertEquals("https://vdownload.hembed.com/image/cover/409202.jpg?secure=abc", parsed.items[0].coverUrl)
        assertEquals("409205", parsed.items[1].id)
    }

    @Test
    fun parseHorizontalListHtmlExtractsDurationAndPublisherSubtitle() {
        val html = """
            <html><body>
              <div title="Remielle&amp;Eldreda01 1440p" class="video-item-container">
                <div class="horizontal-card">
                  <a href="https://hanime1.me/watch?v=409913" class="video-link">
                    <div class="thumb-container">
                      <img class="main-thumb" src="https://vdownload.hembed.com/image/thumbnail/409913l.jpg?secure=xyz" loading="lazy">
                      <div class="duration">03:01</div>
                    </div>
                    <div class="title">Remielle&amp;Eldreda01 1440p</div>
                  </a>
                  <div class="subtitle">
                    <a href="https://hanime1.me/search?query=lmsk">lmsk</a>
                    <span class="subtitle-time">&nbsp;• 3小時前</span>
                  </div>
                </div>
              </div>
            </body></html>
        """.trimIndent()

        val parsed = api.parseListHtml(html, "https://hanime1.me/search?genre=3DCG", page = 1)
        assertEquals(VideoCardAspect.LANDSCAPE_16_9, parsed.cardAspect)
        assertNull(parsed.nextPage)
        assertEquals(1, parsed.items.size)
        val item = parsed.items.single()
        assertEquals("409913", item.id)
        assertEquals("Remielle&Eldreda01 1440p", item.title)
        assertEquals("03:01", item.duration)
        assertEquals("lmsk", item.subtitle)
    }

    @Test
    fun parseWatchDetailHtmlExtractsQualitiesPublisherTagsDescriptionAndPlaylistEpisodes() {
        val html = """
            <html><body>
              <video id="player" poster="https://vdownload.hembed.com/image/thumbnail/409205h.jpg?secure=p">
                <source src="https://vdownload.hembed.com/409205-720p.mp4?secure=a" size="720" type="video/mp4">
                <source src="https://vdownload.hembed.com/409205-480p.mp4?secure=b" size="480" type="video/mp4">
                <source src="https://vdownload.hembed.com/409205-1080p.mp4?secure=c" size="1080" type="video/mp4">
              </video>
              <h3 id="shareBtn-title">NTR騎士 第2話 [中文字幕]</h3>
              <div class="video-details-wrapper">
                <a id="video-artist-name" href="https://hanime1.me/search?query=%E9%AD%94%E4%BA%BA&amp;genre=%E8%A3%8F%E7%95%AA">魔人</a>
              </div>
              <div class="video-description-panel">
                <div class="hidden-xs">觀看次數：229.3萬次&nbsp;&nbsp;2026-11-30</div>
                <div>NTR騎士 2</div>
                <div class="video-caption-text caption-ellipsis">騎士見習いのコリウスの前に現れたのは幼馴染。</div>
              </div>
              <div class="single-video-tag"><a href="/search?tags%5B%5D=%E5%95%A6%E5%95%A6%E9%9A%8A">啦啦隊&nbsp;(3)</a></div>
              <div class="single-video-tag"><a href="/search?tags%5B%5D=NTR">NTR (2)</a></div>
              <div class="video-playlist-wrapper">
                <div class="thumb-container"><a href="https://hanime1.me/watch?v=409205">15:53 thumb_up 98%</a></div>
                <div class="video-title"><a href="https://hanime1.me/watch?v=409205">NTR騎士 2</a></div>
                <div class="thumb-container"><a href="https://hanime1.me/watch?v=408313">15:53 thumb_up 98%</a></div>
                <div class="video-title"><a href="https://hanime1.me/watch?v=408313">NTR騎士 1</a></div>
                <div class="video-title"><a href="https://hanime1.me/watch?v=409205">NTR騎士 2</a></div>
              </div>
            </body></html>
        """.trimIndent()

        val detail = api.parseDetailHtml(html, "https://hanime1.me/watch?v=409205", "409205")
        assertEquals("NTR騎士 第2話 [中文字幕]", detail.title)
        assertEquals("魔人", detail.publisher)
        assertEquals("15:53", detail.duration)
        assertEquals("騎士見習いのコリウスの前に現れたのは幼馴染。", detail.description)
        assertEquals(listOf("啦啦隊", "NTR"), detail.tags)
        assertEquals(
            listOf(
                VideoEpisode("408313", "NTR騎士 1", isStandaloneVideo = true),
                VideoEpisode("409205", "NTR騎士 2", isStandaloneVideo = true),
            ),
            detail.episodes,
        )
        assertEquals("https://vdownload.hembed.com/409205-1080p.mp4?secure=c", detail.playback?.url)
        assertEquals(
            listOf("1080p", "720p", "480p"),
            detail.playback?.qualities?.map { it.label },
        )
        assertEquals(
            listOf(
                "quality" to "1080p / 720p / 480p",
                "release_date" to "2026-11-30",
                "views" to "229.3萬次",
                "source" to "Hanime1",
            ),
            detail.metadata,
        )
    }

    @Test
    fun buildSearchUrlCombinesTagOrQueryWithFilters() {
        val tagUrl = api.buildSearchUrl(
            page = 2,
            genre = "裏番",
            sort = "觀看次數",
            duration = "10 分鐘 +",
            tag = "NTR",
        )
        assertEquals(
            "https://hanime1.me/search?tags%5B%5D=NTR&genre=%E8%A3%8F%E7%95%AA&sort=%E8%A7%80%E7%9C%8B%E6%AC%A1%E6%95%B8&duration=10%20%E5%88%86%E9%90%98%20%2B&page=2",
            tagUrl,
        )

        val queryUrl = api.buildSearchUrl(
            page = 1,
            genre = "全部",
            sort = "最新上市",
            duration = "",
            query = "魔人",
        )
        assertEquals(
            "https://hanime1.me/search?query=%E9%AD%94%E4%BA%BA&genre=%E5%85%A8%E9%83%A8&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%B8%82",
            queryUrl,
        )
    }
}
