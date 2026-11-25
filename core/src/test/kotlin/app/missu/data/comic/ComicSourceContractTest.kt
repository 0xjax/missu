package app.missu.data.comic

import app.missu.data.api.MemoryCookieJar
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.util.Base64

class ComicSourceContractTest {
    @Test
    fun copyReadsRealJsonList() = runBlocking {
        val api = CopyComicApi(client(COPY_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals(2, page.items.size)
        assertEquals(2, page.nextPage)
        assertEquals("yiquanchaoren", page.items[1].id)
        assertEquals("村田雄介 / ONE", page.items[1].subtitle)
    }

    @Test
    fun roumanReadsRealCardsAndPagination() = runBlocking {
        val api = RoumanComicApi(client(ROUMAN_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("cmvvbj1kw01mib407zapem6t2", page.items.single().id)
        assertEquals("姨見鍾情", page.items.single().title)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun roumanReadsHydratedImagePaths() = runBlocking {
        val api = RoumanComicApi(client(ROUMAN_READER))
        val pages = api.getChapterPages("book", "/books/book/0")

        assertEquals(2, pages.size)
        assertTrue(pages[1].url.contains("/sr:1/"))
    }

    @Test
    fun roumanKeepsSiteAscendingChapters() = runBlocking {
        val api = RoumanComicApi(client(ROUMAN_DETAIL))
        val detail = api.getDetail("cmvvbj1kw01mib407zapem6t2")

        assertEquals(listOf("第1話", "第2話", "第3話"), detail.chapters.map { it.title })
        assertEquals("/books/cmvvbj1kw01mib407zapem6t2/0", detail.chapters.first().id)
    }

    @Test
    fun myComicReadsRealCards() = runBlocking {
        val api = MyComicApi(client(MYCOMIC_LIST))
        val page = api.search("一拳", 1)

        assertEquals("123", page.items.single().id)
        assertEquals("一拳超人", page.items.single().title)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun myComicReadsChaptersInAscendingOrder() = runBlocking {
        val api = MyComicApi(client(MYCOMIC_DETAIL))
        val detail = api.getDetail("123")

        assertEquals(listOf("第1话", "第2话", "第3话"), detail.chapters.map { it.title })
        assertEquals("1", detail.chapters.first().id)
    }

    @Test
    fun myComicSeparatesAuthorsFromTags() = runBlocking {
        val api = MyComicApi(client(MYCOMIC_DETAIL))
        val detail = api.getDetail("123")

        assertEquals(listOf("作者甲", "作者乙"), detail.authors)
        assertEquals(listOf("热血", "冒险"), detail.tags)
    }

    @Test
    fun jmicReadsRealAlbumCards() = runBlocking {
        val api = JmicComicApi(client(JMIC_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("123456", page.items.single().id)
        assertEquals("示例漫画", page.items.single().title)
        assertEquals("JM123456", page.items.single().subtitle)
        assertTrue(page.items.single().cover?.url?.startsWith("https://cdn-msp3.18comic.ink/") == true)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun jmicIgnoresUserAddedDetailMetadata() = runBlocking {
        val api = JmicComicApi(client(JMIC_DETAIL))
        val detail = api.getDetail("123456")

        assertEquals(listOf("美娜讚", "钢铁王"), detail.authors)
        assertEquals(listOf("韓漫", "連載中"), detail.tags)
        assertEquals("真实简介", detail.description)
    }

    @Test
    fun jmicFallsBackToAnotherOfficialMirrorAfterNetworkFailure() = runBlocking {
        val api = JmicComicApi(client { url ->
            if (url.contains("18comic.ink")) throw IOException("offline") else JMIC_LIST
        })
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("123456", page.items.single().id)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun kalamReadsDedicatedListAndNextPage() = runBlocking {
        val api = KalamComicApi(client(KALAM_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("122410", page.items.single().id)
        assertEquals("漆黑魔法师", page.items.single().title)
        assertEquals(2, page.nextPage)
        assertTrue(page.items.single().cover?.url?.startsWith("https://image.kalaimg.top/image/cover/") == true)
    }

    @Test
    fun kalamReadsSelectedCategory() = runBlocking {
        var requestedUrl = ""
        val api = KalamComicApi(client { url ->
            requestedUrl = url
            KALAM_LIST
        })

        api.getComics(ComicFeed.POPULAR, 1, KalamCategory.KOREAN.value)

        assertEquals("https://www.kalamhw.com/list/Kc/page/1.html", requestedUrl)
    }

    @Test
    fun kalamUnwrapsRealRawHtmlAndReadsChapters() = runBlocking {
        val wrapped = "<script>var rawHtml = ${JsonPrimitive(KALAM_DETAIL)}; " +
            "var cleanHtml = rawHtml; doc.write(cleanHtml);</script>"
        val api = KalamComicApi(client(wrapped))
        val detail = api.getDetail("67213")

        assertEquals("海贼王", detail.title)
        assertEquals(listOf("1卷", "2卷"), detail.chapters.map { it.title })
        assertEquals("/chapter/67213-2-1.html", detail.chapters.first().id)
    }

    @Test
    fun comixSignsCanonicalRequest() {
        val token = ComixCrypto.sign(
            "/manga",
            listOf(
                "page" to "1",
                "limit" to "28",
                "order[views_total]" to "desc",
                "content_rating[0]" to "safe",
                "content_rating[1]" to "suggestive",
            ),
        )

        assertEquals("x58.AVu8gQNYZD0qfn70", token)
    }

    @Test
    fun comixParsesCurrentMaterialAndKeyId() {
        val source = checkNotNull(javaClass.getResource("/comix-apicore-current.js")).readText()
        val material = ComixMaterialParser.parse(source)

        assertEquals("x58", material.keyId)
        assertEquals(1088, material.bytes.size)
        assertEquals(
            "PY6noHo3255nSLZMNLZQjiiKzcgA8mzzpo8brkCcsw=",
            Base64.getEncoder().encodeToString(material.bytes.copyOfRange(0, 32)),
        )
    }

    @Test
    fun comixReadsRealJsonList() = runBlocking {
        val api = ComixApi(client(COMIX_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("9nej6", page.items.single().id)
        assertEquals("Return of the Blossoming Blade", page.items.single().title)
        assertEquals("https://comix.to/images/covers/52/5b/cover.jpg", page.items.single().cover?.url)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun comixSearchesAllContentRatingsWithoutChangingBrowseDefaults() = runBlocking {
        val requestedUrls = mutableListOf<String>()
        val api = ComixApi(client { url ->
            requestedUrls += url
            COMIX_LIST
        })

        api.getComics(ComicFeed.POPULAR, 1)
        api.search("the maid", 1)

        val browseUrl = requestedUrls[0].toHttpUrl()
        assertEquals(listOf("safe", "suggestive"), List(2) { browseUrl.queryParameter("content_rating[$it]") })
        assertEquals(null, browseUrl.queryParameter("content_rating[2]"))
        val searchUrl = requestedUrls[1].toHttpUrl()
        assertEquals(
            listOf("safe", "suggestive", "erotica", "pornographic"),
            List(4) { searchUrl.queryParameter("content_rating[$it]") },
        )
        assertEquals(null, searchUrl.queryParameter("content_rating[4]"))
    }

    @Test
    fun comixReadsDetailAndSortsChapters() = runBlocking {
        val api = ComixApi(client { url ->
            if ("/chapters?" in url) COMIX_CHAPTERS else COMIX_DETAIL
        })
        val detail = api.getDetail("9nej6")

        assertEquals(listOf("Biga (비가)"), detail.authors)
        assertEquals(listOf("Action", "Adventure"), detail.tags)
        assertEquals(listOf("Ch. 1", "Ch. 2", "Ch. 189.2"), detail.chapters.map { it.title })
    }

    @Test
    fun comixDecryptsRealChapterPages() = runBlocking {
        val body = checkNotNull(javaClass.getResource("/comix-chapter.json")).readText()
        val api = ComixApi(client(body))
        val pages = api.getChapterPages("9nej6", "11836211")

        assertEquals(153, pages.size)
        assertTrue(pages.first().url.startsWith("https://pq4.mindfuldailylife.site/hi/"))
    }

    @Test
    fun manhwaDenReadsCardsAndPagination() = runBlocking {
        val api = ManhwaDenApi(client(MANHWADEN_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("our-sunny-days", page.items.single().id)
        assertEquals("Our Sunny Days", page.items.single().title)
        assertEquals("Chapter 84", page.items.single().subtitle)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun manhwaDenReadsJsonSearch() = runBlocking {
        val api = ManhwaDenApi(client { url ->
            if ("/wp-admin/admin-ajax.php" in url) MANHWADEN_SEARCH else MANHWADEN_DETAIL
        })
        val page = api.search("jinx", 1)

        assertEquals(5, page.items.size)
        assertEquals("jinx-animation", page.items.first().id)
        assertEquals("Jinx Animation", page.items.first().title)
        assertEquals("https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days.jpg", page.items.first().cover?.url)
        assertEquals("jinx", page.items[3].id)
        assertEquals(null, page.nextPage)
    }

    @Test
    fun manhwaDenLoadsAsyncChapters() = runBlocking {
        val api = ManhwaDenApi(client { url ->
            if (url.endsWith("ajax/chapters/")) MANHWADEN_CHAPTERS else MANHWADEN_DETAIL
        })
        val detail = api.getDetail("our-sunny-days")

        assertEquals("Our Sunny Days", detail.title)
        assertEquals("OnGoing", detail.status)
        assertEquals(listOf("Chapter 0", "Chapter 1"), detail.chapters.map { it.title })
        assertEquals("/manga/our-sunny-days/chapter-0/", detail.chapters.first().id)
    }

    @Test
    fun manhwaDenReadsOnlyReaderImages() = runBlocking {
        val api = ManhwaDenApi(client(MANHWADEN_READER))
        val pages = api.getChapterPages("our-sunny-days", "/manga/our-sunny-days/chapter-1/")

        assertEquals(2, pages.size)
        assertEquals("https://imgpile.com/images/CXLL7a.jpg", pages.first().url)
        assertEquals("https://www.manhwaden.com/manga/our-sunny-days/chapter-1/", pages.first().referer)
    }

    @Test
    fun toonzReadsRealCardsAndSkipsCatalogNavigation() = runBlocking {
        val api = ToonzApi(client(TOONZ_LIST))
        val page = api.search("painter", 1)

        assertEquals("tianchun", page.items.single().id)
        assertEquals("Tianchun", page.items.single().title)
        assertEquals("https://toonz.to/uploads/covers/tianchun-509be99cc8_thumb.webp", page.items.single().cover?.url)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun toonzReadsCompleteChapterJson() = runBlocking {
        val api = ToonzApi(client { url ->
            if ("/api/comics/42/chapters" in url) TOONZ_CHAPTERS else TOONZ_DETAIL
        })
        val detail = api.getDetail("painter")

        assertEquals("The Painter", detail.title)
        assertEquals(listOf("Painter Author"), detail.authors)
        assertEquals(listOf("Ch. 1", "Ch. 2", "Ch. 35"), detail.chapters.map { it.title })
        assertEquals("/manhwa/painter/chapter/1", detail.chapters.first().id)
    }

    @Test
    fun toonzReadsAllHydratedReaderImages() = runBlocking {
        val api = ToonzApi(client(TOONZ_READER))
        val pages = api.getChapterPages("painter", "/manhwa/painter/chapter/1")

        assertEquals(
            listOf(
                "https://toonz.to/uploads/chapters/42/3.jpg",
                "https://toonz.to/uploads/chapters/42/1.jpg",
                "https://toonz.to/uploads/pages/2.jpg",
            ),
            pages.map { it.url },
        )
    }

    private fun client(body: String): ComicHttpClient = client { body }

    private fun client(responder: (String) -> String): ComicHttpClient {
        val http = OkHttpClient.Builder().addInterceptor { chain ->
            val body = responder(chain.request().url.toString())
            Response.Builder()
                .request(chain.request())
                .protocol(Protocol.HTTP_1_1)
                .code(200)
                .message("OK")
                .body(body.toResponseBody("text/html; charset=utf-8".toMediaType()))
                .build()
        }.build()
        return ComicHttpClient(http, MemoryCookieJar())
    }

    private companion object {
        val COPY_LIST = """
            {"code":200,"results":{"total":30,"limit":18,"offset":0,"list":[
              {"name":"魔都精兵的奴隸","path_word":"modujingbingdenuli","author":[{"name":"竹村洋平"}],"cover":"https://sm.mangafunb.fun/cover.jpg"},
              {"name":"一拳超人","path_word":"yiquanchaoren","author":[{"name":"村田雄介"},{"name":"ONE"}],"cover":"https://sy.mangafunb.fun/cover.jpg"}
            ]}}
        """.trimIndent()

        val ROUMAN_LIST = """
            <div class="site-comic-grid"><a class="site-comic" href="/books/cmvvbj1kw01mib407zapem6t2">
              <div class="site-comic-cover"><img src="https://towm85.xyz/cover.jpg" alt="姨見鍾情"></div>
              <h3 title="姨見鍾情">姨見鍾情</h3><span class="site-comic-chapter">第11話</span>
            </a></div><span class="site-pagination-mobile">1<!-- --> / <!-- -->2</span>
        """.trimIndent()

        val ROUMAN_READER = """
            <script>imagePaths:${'$'}R[25]=["https://v1.kelv47.xyz/m/a/wm:0/sr:0/a.jpg",
              "https://v2.kelv47.xyz/m/b/wm:2/sr:1/b.jpg"]</script>
        """.trimIndent()

        val ROUMAN_DETAIL = """
            <div class="site-book-info"><h1>姨見鍾情</h1></div>
            <div class="site-chapters">
              <a href="/books/cmvvbj1kw01mib407zapem6t2/0" class="site-chapter-link"><span title="第1話">第1話</span></a>
              <a href="/books/cmvvbj1kw01mib407zapem6t2/1" class="site-chapter-link"><span title="第2話">第2話</span></a>
              <a href="/books/cmvvbj1kw01mib407zapem6t2/2" class="site-chapter-link"><span title="第3話">第3話</span></a>
            </div>
        """.trimIndent()

        val MYCOMIC_LIST = """
            <div class="grid"><div class="group"><a href="/cn/comics/123">
              <img data-src="https://mycomic.com/cover.jpg" alt="一拳超人">
            </a></div></div><nav role="navigation"><a rel="next" href="/cn/comics?page=2">下一页</a></nav>
        """.trimIndent()

        val MYCOMIC_DETAIL = """
            <div data-flux-card><div data-flux-heading>一拳超人</div>
              <div data-flux-badge>连载中</div>
              <div>
                <div><a>作者甲</a><a>作者乙</a></div>
                <div><a>热血</a></div>
                <div><a>冒险</a></div>
              </div>
            </div>
            <div><div x-data="{chapters: [
              {&quot;id&quot;: 3, &quot;title&quot;: &quot;第3话&quot;},
              {&quot;id&quot;: 2, &quot;title&quot;: &quot;第2话&quot;},
              {&quot;id&quot;: 1, &quot;title&quot;: &quot;第1话&quot;}
            ]}"></div></div>
        """.trimIndent()

        val JMIC_LIST = """
            <html><head><link rel="next" href="https://18comic.ink/albums?o=mv&amp;page=2"></head><body>
              <div class="list-col"><div class="thumb-overlay-albums">
                <a href="/album/123456/示例漫画">
                  <img src="https://cdn-msp3.18comic.ink/media/albums/123456_3x4.jpg?u=1795188452"
                    title="示例漫画" alt="示例漫画" class="lazy_img img-responsive img-rounded">
                </a>
              </div>
              <span class="video-title title-truncate m-t-5">示例漫画</span></div>
            </body></html>
        """.trimIndent()

        val JMIC_DETAIL = """
            <h1 id="book-name">秘密教学</h1>
            <h2>敘述：真实简介</h2>
            <span itemprop="author" data-type="author">
              <a name="vote_" class="phone-author-tag">美娜讚</a>
              <a name="vote_" class="phone-author-tag">钢铁王</a>
              <a name="vote_267050" class="phone-author-tag">用户追加的作者评论</a>
            </span>
            <span itemprop="genre" data-type="tags">
              <a name="vote_" class="phone-tags-tag">韓漫</a>
              <a name="vote_" class="phone-tags-tag">連載中</a>
              <a name="vote_229910" class="phone-tags-tag">用户追加的分类评论</a>
            </span>
        """.trimIndent()

        val KALAM_LIST = """
            <ul class="stui-vodlist clearfix"><li><div class="stui-vodlist__box">
              <a class="stui-vodlist__thumb lazyload" href="/comic/122410.html" title="漆黑魔法师"
                data-original="https://image.kalaimg.top/image/cover/63fb4d30.jpg">
                <span class="pic-text">连载中,第21话</span>
              </a>
            </div></li></ul>
            <ul class="stui-page__item"><li><a href="/list/All/page/2.html">下一页</a></li></ul>
        """.trimIndent()

        val KALAM_DETAIL = """
            <html><body><h1 class="title">海贼王</h1>
              <div class="stui-content__thumb"><img data-original="https://image.kalaimg.top/image/cover/a.jpg"></div>
              <span class="detail-content">简介</span>
              <div id="playlist2"><ul class="stui-content__playlist">
                <li><a href="/chapter/67213-2-1.html">1卷</a></li>
                <li><a href="/chapter/67213-2-2.html">2卷</a></li>
              </ul></div>
            </body></html>
        """.trimIndent()

        val COMIX_LIST = """
            {"status":"ok","result":{"items":[{
              "id":50370,"hid":"9nej6","title":"Return of the Blossoming Blade","latestChapter":189.2,
              "poster":{"medium":"/images/covers/52/5b/cover.jpg"}
            }],"meta":{"page":1,"hasNext":true}}}
        """.trimIndent()

        val COMIX_DETAIL = """
            {"status":"ok","result":{"hid":"9nej6","title":"Return of the Blossoming Blade",
              "poster":{"medium":"/images/covers/52/5b/cover.jpg"},"authors":[{"title":"Biga (비가)"}],
              "genres":[{"title":"Action"},{"title":"Adventure"}],"status":"releasing","synopsis":"Chung Myung returns."}}
        """.trimIndent()

        val COMIX_CHAPTERS = """
            {"status":"ok","result":{"items":[
              {"id":2,"number":2,"name":""},{"id":1,"number":1,"name":""},{"id":3,"number":189.2,"name":""}
            ],"meta":{"page":1,"hasNext":false}}}
        """.trimIndent()

        val MANHWADEN_LIST = """
            <div class="page-content-listing item-default"><div class="page-item-detail">
              <div class="item-thumb"><a href="https://www.manhwaden.com/manga/our-sunny-days/">
                <img data-src="https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days-110x150.jpg"
                  src="https://www.manhwaden.com/wp-content/themes/madara/images/dflazy.jpg" alt="Our Sunny Days">
              </a></div><div class="post-title"><h3><a href="/manga/our-sunny-days/">Our Sunny Days</a></h3></div>
              <div class="list-chapter"><span class="chapter"><a>Chapter 84</a></span></div>
            </div></div><div class="wp-pagenavi"><a rel="next" href="/page/2/?m_orderby=views">Next</a></div>
        """.trimIndent()

        val MANHWADEN_SEARCH = """
            {"success":true,"data":[
              {"title":"Jinx Animation","url":"https:\/\/www.manhwaden.com\/manga\/jinx-animation\/","type":"text"},
              {"title":"Jinx Season 2","url":"https:\/\/www.manhwaden.com\/manga\/jinx-season-2\/","type":"text"},
              {"title":"Jinx Doujinshi Unfiltered","url":"https:\/\/www.manhwaden.com\/manga\/jinx-doujinshi-unfiltered\/","type":"text"},
              {"title":"Jinx","url":"https:\/\/www.manhwaden.com\/manga\/jinx\/","type":"text"},
              {"title":"Flex Appeal","url":"https:\/\/www.manhwaden.com\/manga\/flex-appeal\/","type":"text"}
            ]}
        """.trimIndent()

        val MANHWADEN_DETAIL = """
            <div class="profile-manga"><div class="post-title"><h1>Our Sunny Days</h1></div>
              <div class="summary_image"><img data-src="https://www.manhwaden.com/wp-content/uploads/2023/08/Our-Sunny-Days.jpg"></div>
              <div class="post-status"><div class="post-content_item"><div class="summary-content">OnGoing</div></div></div>
            </div><div class="description-summary"><div class="summary__content">Sung Ho moves to a village.</div></div>
            <div class="genres-content"><a>Romance</a></div><div class="tags-content"><a>Slice of Life</a></div>
        """.trimIndent()

        val MANHWADEN_CHAPTERS = """
            <ul><li class="wp-manga-chapter"><a href="https://www.manhwaden.com/manga/our-sunny-days/chapter-1/">Chapter 1</a></li>
            <li class="wp-manga-chapter"><a href="https://www.manhwaden.com/manga/our-sunny-days/chapter-0/">Chapter 0</a></li></ul>
        """.trimIndent()

        val MANHWADEN_READER = """
            <div class="reading-content"><p><img src="https://imgpile.com/images/CXLL7a.jpg"></p>
              <p><img src="https://imgpile.com/images/CXLOPX.jpg"></p><p><img></p></div>
            <div class="related-reading-img"><img src="https://www.manhwaden.com/wp-content/uploads/other.jpg"></div>
        """.trimIndent()

        val TOONZ_LIST = """
            <nav><a href="/manhwa/top-rated">Top Rated</a><a href="/manhwa/most-popular">Most Popular</a>
              <a href="/manhwa/trending">Trending</a><a href="/manhwa/most-favorited">Most Favorited</a>
              <a href="/manhwa/browse">Browse all Manhwa</a></nav>
            <div class="group relative"><a class="block" href="/manhwa/tianchun">
              <div><img data-cover src="/uploads/covers/tianchun-509be99cc8_thumb.webp" alt="Tianchun"></div>
              <div>Ch.<!-- -->0.01</div><h3>Tianchun</h3></a></div>
            <a rel="next" href="/manhwa/browse?sort=popular&amp;page=2">Next</a>
        """.trimIndent()

        val TOONZ_DETAIL = """
            <html><head><meta name="description" content="A painter enters another world."></head><body>
              <h1>The Painter</h1><img data-cover src="/uploads/covers/painter_thumb.webp" alt="The Painter">
              <div data-report-context data-comic-id="42"></div><a href="/author/painter-author">Painter Author</a>
              <a href="/genre/fantasy">Fantasy</a><dl><dt>Status</dt><dd>Ongoing</dd></dl>
            </body></html>
        """.trimIndent()

        val TOONZ_CHAPTERS = """
            {"chapters":[
              {"id":2,"slug":"chapter-2","chapterNumber":"2.00","title":null},
              {"id":35,"slug":"chapter-35","chapterNumber":"35.00","title":null},
              {"id":1,"slug":"chapter-1","chapterNumber":"1.00","title":null}
            ]}
        """.trimIndent()

        val TOONZ_READER = """
            <main><img data-cover src="/uploads/covers/painter_thumb.webp">
              <img src="/branding/toonz/icon.svg"><img src="/uploads/chapters/42/1.jpg">
              <img data-src="/uploads/pages/2.jpg"><img src="https://example.com/avatar.jpg"></main>
            <script>{\"chapter\":{\"images\":[{\"filename\":\"chapters/42/3.jpg\"}]}}</script>
        """.trimIndent()
    }
}
