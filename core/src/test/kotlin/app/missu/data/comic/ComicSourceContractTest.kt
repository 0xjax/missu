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

        assertEquals("s3e.XUTzBBU4yhc6PkNP", token)
    }

    @Test
    fun comixParsesMaterialsAcrossObfuscationRotations() {
        listOf(
            Triple("comix-apicore-x58.js", "x58", "PY6noHo3255nSLZMNLZQjiiKzcgA8mzzpo8brkCcswc="),
            Triple("comix-apicore-current.js", "bqr", "GrHlf7LP+MszDnF2Tkg2RQflDesqKfIHAJfmRUgrH4k="),
            Triple("comix-secure-d3e.js", "d3e", "8HhLpF0umzyYB1n8cshXLYcTartOt3TR5HaboqO9yBQ="),
            Triple("comix-secure-s3e.js", "s3e", "wSaeweMYWHY1ng6i7zZqBlV4zslpIYTzPPC/LL8UYXA="),
        ).forEach { (fixture, keyId, prefix) ->
            val source = checkNotNull(javaClass.getResource("/$fixture")).readText()
            val material = ComixMaterialParser.parse(source)

            assertEquals(keyId, material.keyId)
            assertEquals(1088, material.bytes.size)
            assertEquals(prefix, Base64.getEncoder().encodeToString(material.bytes.copyOfRange(0, 32)))
        }
    }

    @Test
    fun comixReadsRealJsonList() = runBlocking {
        val api = ComixApi(client(COMIX_LIST))
        val page = api.getComics(ComicFeed.POPULAR, 1)

        assertEquals("9nej6", page.items.single().id)
        assertEquals("Return of the Blossoming Blade", page.items.single().title)
        assertEquals("https://comix.li/images/covers/52/5b/cover.jpg", page.items.single().cover?.url)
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
        // 历史抓包 fixture 由 bqr 材料加密；同时验证历史真实包解密与当前 s3e 材料的 ComixApi 端到端链路。
        val legacyMaterial = ComixMaterialParser.parse(
            checkNotNull(javaClass.getResource("/comix-apicore-current.js")).readText(),
        )
        val encrypted = checkNotNull(javaClass.getResource("/comix-chapter.json")).readText()
            .toJsonElement().obj()?.get("e").text().orEmpty()
        val legacyPages = ComixCrypto.decrypt(encrypted, legacyMaterial)
            .toJsonElement().obj()?.get("result").obj()?.at("pages", "items").array().orEmpty()
        assertEquals(153, legacyPages.size)
        assertTrue(legacyPages.first().obj()?.get("url").text().orEmpty().startsWith("https://pq4.mindfuldailylife.site/hi/"))

        val currentPayload = """{"result":{"pages":{"items":[{"url":"https://pq4.mindfuldailylife.site/hi/001.webp"}]}}}"""
        val currentBody = """{"e":"${ComixCrypto.encryptForTest(currentPayload)}"}"""
        val api = ComixApi(client(currentBody))
        val pages = api.getChapterPages("9nej6", "11836211")
        assertEquals(listOf("https://pq4.mindfuldailylife.site/hi/001.webp"), pages.map { it.url })
    }

    @Test
    fun comixRefreshesRetiredKeyFromSecureScript() = runBlocking {
        val saved = ComixCrypto.currentMaterial()
        val secureScript = checkNotNull(javaClass.getResource("/comix-secure-s3e.js")).readText()
        val requestedUrls = mutableListOf<String>()
        val http = OkHttpClient.Builder().addInterceptor { chain ->
            val url = chain.request().url.toString()
            requestedUrls += url
            val (code, contentType, body) = when {
                url == "https://comix.li/" -> Triple(
                    200,
                    "text/html; charset=utf-8",
                    "<link rel=\"modulepreload\" href=\"/assets/build/35595e3de3c9808fc1aa70/dist/secure-tqblsl-CmiwFvGp.js\">",
                )
                url == "https://comix.li/assets/build/35595e3de3c9808fc1aa70/dist/secure-tqblsl-CmiwFvGp.js" -> Triple(
                    200,
                    "application/javascript; charset=utf-8",
                    secureScript,
                )
                "/api/v1/manga" in url -> {
                    val token = url.toHttpUrl().queryParameter("_").orEmpty()
                    if (token.startsWith("old.")) {
                        Triple(403, "application/json", """{"message":"Invalid token.","code":"key_retired"}""")
                    } else {
                        assertEquals("s3e.XUTzBBU4yhc6PkNP", token)
                        Triple(200, "application/json", COMIX_LIST)
                    }
                }
                else -> error("Unexpected request: $url")
            }
            Response.Builder()
                .request(chain.request())
                .protocol(Protocol.HTTP_1_1)
                .code(code)
                .message(if (code == 403) "Forbidden" else "OK")
                .body(body.toResponseBody(contentType.toMediaType()))
                .build()
        }.build()
        try {
            ComixCrypto.setMaterialForTest(ComixMaterial(ByteArray(1088), "old"))
            val api = ComixApi(ComicHttpClient(http, MemoryCookieJar()))
            val page = api.getComics(ComicFeed.POPULAR, 1)

            assertEquals("9nej6", page.items.single().id)
            assertEquals("s3e", ComixCrypto.currentMaterial().keyId)
            assertEquals(4, requestedUrls.size)
        } finally {
            ComixCrypto.setMaterialForTest(saved)
        }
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

    @Test
    fun webtoonsReadsRankingAndSearchJson() = runBlocking {
        val api = WebtoonsApi(client { url ->
            if (url.endsWith("/ranking/popular")) WEBTOONS_POPULAR else WEBTOONS_TRENDING
        })
        val popular = api.getComics(ComicFeed.POPULAR, 1)
        val trending = api.getComics(ComicFeed.LATEST, 1)
        val search = WebtoonsApi(client(WEBTOONS_SEARCH)).search("osora", 1)

        assertEquals("/en/fantasy/osora/list?title_no=6202", popular.items.single().id)
        assertEquals("Osora", popular.items.single().title)
        assertEquals("https://webtoon-phinf.pstatic.net/poster.jpg", popular.items.single().cover?.url)
        assertEquals(null, popular.nextPage)
        assertEquals("Emblem Wars", trending.items.single().title)
        assertEquals("ToniRenea", search.items.single().subtitle)
        assertEquals(2, search.nextPage)
    }

    @Test
    fun webtoonsLoadsDetailAndCursorChapters() = runBlocking {
        val api = WebtoonsApi(client { url ->
            if ("/api/v1/webtoon/6202/episodes" in url) WEBTOONS_EPISODES else WEBTOONS_DETAIL
        })
        val detail = api.getDetail("/en/fantasy/osora/list?title_no=6202")

        assertEquals(listOf("ToniRenea"), detail.authors)
        assertEquals("New Episode Every Thursday", detail.status)
        assertEquals(listOf("Chapter 1", "Chapter 2"), detail.chapters.map { it.title })
        assertEquals("/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1", detail.chapters.first().id)
    }

    @Test
    fun webtoonsReadsOnlyDeclaredReaderImages() = runBlocking {
        val pages = WebtoonsApi(client(WEBTOONS_READER)).getChapterPages(
            "/en/fantasy/osora/list?title_no=6202",
            "/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1",
        )

        assertEquals(listOf("https://webtoon-phinf.pstatic.net/1.jpg", "https://webtoon-phinf.pstatic.net/2.jpg"), pages.map { it.url })
    }

    @Test
    fun dingManhuaReadsCardsAndPagination() = runBlocking {
        val page = DingManhuaApi(client(DING_SEARCH)).search("一人之下", 1)

        assertEquals("367", page.items.single().id)
        assertEquals("一人之下", page.items.single().title)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun dingManhuaReadsHomePopular() = runBlocking {
        val page = DingManhuaApi(client(DING_HOT)).getComics(ComicFeed.POPULAR, 1)

        assertEquals("298", page.items.single().id)
        assertEquals("我！天命大反派", page.items.single().title)
        assertEquals(null, page.nextPage)
    }

    @Test
    fun dingManhuaReadsDetailAndGeneratedPages() = runBlocking {
        val detail = DingManhuaApi(client(DING_DETAIL)).getDetail("367")
        val pages = DingManhuaApi(client(DING_READER)).getChapterPages("367", "/chapter/367-1.html")

        assertEquals(listOf("米二"), detail.authors)
        assertEquals("连载中", detail.status)
        assertEquals(listOf("第1话", "第2话"), detail.chapters.map { it.title })
        assertEquals(
            listOf("https://image1.dingmanhua.com/mh/hash/1.webp", "https://image1.dingmanhua.com/mh/hash/2.webp"),
            pages.map { it.url },
        )
    }

    @Test
    fun dingManhuaLoadsAllChaptersWhenOffered() = runBlocking {
        val api = DingManhuaApi(client { url ->
            if (url.endsWith("/comic/298")) DING_CHAPTERS else DING_DETAIL_LOAD_MORE
        })
        val detail = api.getDetail("298")

        assertEquals(2, detail.chapters.size)
        assertEquals("第一话 开始", detail.chapters.first().title)
        assertEquals("/chapter/298-200.html", detail.chapters.first().id)
        assertEquals("第374话 叙旧", detail.chapters.last().title)
    }

    @Test
    fun lagoonReadsCardsAndDetail() = runBlocking {
        val list = LagoonScansApi(client(LAGOON_LIST)).getComics(ComicFeed.POPULAR, 1)
        val detail = LagoonScansApi(client(LAGOON_DETAIL)).getDetail("omniscient-readers-viewpoint")

        assertEquals("omniscient-readers-viewpoint", list.items.single().id)
        assertEquals("Chapter 318", list.items.single().subtitle)
        assertEquals(2, list.nextPage)
        assertEquals(listOf("Redice", "sing N song"), detail.authors)
        assertEquals(listOf("Chapter 1", "Chapter 2"), detail.chapters.map { it.title })
    }

    @Test
    fun lagoonReadsDefaultReaderSource() = runBlocking {
        val pages = LagoonScansApi(client(LAGOON_READER)).getChapterPages(
            "omniscient-readers-viewpoint",
            "/omniscient-readers-viewpoint-chapter-1/",
        )

        assertEquals(listOf("https://lagoonscans.com/second-1.jpg", "https://lagoonscans.com/second-2.jpg"), pages.map { it.url })
    }

    @Test
    fun asuraReadsJsonList() = runBlocking {
        val page = AsuraScansApi(client(ASURA_LIST)).getComics(ComicFeed.POPULAR, 1)

        assertEquals("omniscient-readers-viewpoint", page.items.single().id)
        assertEquals("Chapter 318 · Fable", page.items.single().subtitle)
        assertEquals(2, page.nextPage)
    }

    @Test
    fun asuraUnwrapsAstroDetailAndChapters() = runBlocking {
        val detail = AsuraScansApi(client(ASURA_DETAIL)).getDetail("omniscient-readers-viewpoint")

        assertEquals("Omniscient Reader", detail.title)
        assertEquals(listOf("Sing-Shong", "3B2S"), detail.authors)
        assertEquals("Dokja reads.", detail.description)
        assertEquals(listOf("Chapter 1", "Chapter 2 · Fable"), detail.chapters.map { it.title })
    }

    @Test
    fun asuraReadsPlainAndTiledPages() = runBlocking {
        val pages = AsuraScansApi(client(ASURA_READER)).getChapterPages("omniscient-readers-viewpoint", "1")

        assertEquals("https://cdn.asurascans.com/plain.webp", pages[0].url)
        assertEquals(
            "{\"tiles\":[1,0,3,2],\"tile_cols\":2,\"tile_rows\":2}",
            pages[1].url.toHttpUrl().fragment,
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

        val WEBTOONS_POPULAR = """
            <ul class="webtoon_list"><li><a href="https://www.webtoons.com/en/fantasy/osora/list?title_no=6202" class="link _ranking_title_a">
              <div class="image_wrap"><img src="https://webtoon-phinf.pstatic.net/poster.jpg"></div>
              <div class="info_text"><strong class="title">Osora</strong><div class="genre">Fantasy</div></div>
            </a></li></ul>
        """.trimIndent()

        val WEBTOONS_TRENDING = """
            <ul class="webtoon_list type_ranking"><li class="item"><a href="https://m.webtoons.com/en/action/emblem-wars/list?title_no=9595" class="link _titleItem">
              <div class="image_wrap"><img src="https://webtoon-phinf.pstatic.net/emblem.jpg"></div>
              <div class="info_text"><strong class="title">Emblem Wars</strong><div class="genre">Action</div></div>
            </a></li></ul>
        """.trimIndent()

        val WEBTOONS_SEARCH = """
            {"success":true,"result":{"webtoonResult":{"totalCount":2,"titleList":[{
              "titleNo":6202,"title":"Osora","titleGroupName":"osora","representGenre":"FANTASY",
              "thumbnailMobile":"/poster.jpg","pictureAuthorName":"ToniRenea","writingAuthorName":"ToniRenea"
            }]}}}
        """.trimIndent()

        val WEBTOONS_DETAIL = """
            <div class="detail_info_wrap"><div class="img_area"><img src="https://webtoon-phinf.pstatic.net/poster.jpg"></div>
              <div class="info_area"><strong class="subject">Osora</strong><div class="author"><a>ToniRenea</a></div>
                <a class="summary">Prince Osora's story.</a><ul class="tag_box"><li class="tag">Fantasy</li></ul>
              </div>
            </div><dl class="details_area"><dt>Status</dt><dd>New Episode Every Thursday</dd></dl>
        """.trimIndent()

        val WEBTOONS_EPISODES = """
            {"success":true,"result":{"episodeList":[
              {"episodeNo":1,"episodeTitle":"Chapter 1","viewerLink":"/en/fantasy/osora/chapter-1/viewer?title_no=6202&episode_no=1"},
              {"episodeNo":2,"episodeTitle":"Chapter 2","viewerLink":"/en/fantasy/osora/chapter-2/viewer?title_no=6202&episode_no=2"}
            ],"nextCursor":0}}
        """.trimIndent()

        val WEBTOONS_READER = """
            <script>var unrelated = {url: "https://example.com/not-a-page.jpg"};
            var imageList = [
              {url: "https://webtoon-phinf.pstatic.net/1.jpg", width: 800},
              {url: "https://webtoon-phinf.pstatic.net/2.jpg", width: 800}
            ];</script>
        """.trimIndent()

        val DING_SEARCH = """
            <div class="manga-grid"><div class="manga-card"><a href="/comic/367.html">
              <div class="manga-image"><img data-src="https://image1.dingmanhua.com/mh/hash/cover.webp" src="/resource/image/loading.svg"></div>
              <div class="manga-title">一人之下</div></a></div></div>
            <div class="pagination"><a href="/search?query=一人之下&amp;page=2" class="next-page pagination-btn">下一页</a></div>
        """.trimIndent()

        val DING_HOT = """
            <section class="section"><div class="section-head"><h2>本周热门</h2></div><div class="manga-grid">
              <div class="manga-card"><a href="/comic/298.html"><div class="manga-image">
                <img data-src="https://image1.dingmanhua.com/mh/hash/cover.webp"><span class="chapter-badge">第374话</span>
              </div><div class="manga-title">我！天命大反派</div></a></div>
            </div></section>
        """.trimIndent()

        val DING_DETAIL = """
            <section class="manga-info-section"><img id="mangaCover" src="https://image1.dingmanhua.com/mh/hash/cover.webp">
              <h1 id="mangaTitle">一人之下</h1><span id="mangaAuthor">米二</span>
              <div class="meta-status"><span class="meta-label">状态:</span><span>连载中</span></div>
              <div id="mangaTags"><a><span class="tag">冒险</span></a></div><p id="mangaDescription">异人之旅</p>
            </section><div id="chaptersGrid">
              <a href="/chapter/367-2.html"><div class="chapter-title">第2话</div></a>
              <a href="/chapter/367-1.html"><div class="chapter-title">第1话</div></a>
            </div>
        """.trimIndent()

        val DING_DETAIL_LOAD_MORE = """
            <h1 id="mangaTitle">我！天命大反派</h1><div id="chaptersGrid">
              <a href="/chapter/298-201.html"><div class="chapter-title">第374话 叙旧</div></a>
            </div><button id="loadMoreBtn">加载更多章节</button>
        """.trimIndent()

        val DING_CHAPTERS = """
            {"code":0,"message":"","data":{"chapters":[
              {"id":201,"contentId":298,"chapterName":"第374话 叙旧","chapterNum":139,
               "chapterPath":"3022f980-781c-4c76-b571-4148640474b1"},
              {"id":200,"contentId":298,"chapterName":"第一话 开始","chapterNum":152,
               "chapterPath":"094afd99-f0b4-4b01-a96f-437542c4caaa"}
            ]}}
        """.trimIndent()

        val DING_READER = """
            <script>var num =eval("2")
            var pasd = "https://image1.dingmanhua.com/mh/hash/"</script>
        """.trimIndent()

        val LAGOON_LIST = """
            <div class="listupd"><div class="bs"><div class="bsx"><a href="https://lagoonscans.com/manga/omniscient-readers-viewpoint/">
              <div class="limit"><img src="https://i1.wp.com/lagoonscans.com/cover.webp"></div>
              <div class="bigor"><div class="tt">Omniscient Reader’s Viewpoint</div><div class="epxs">Chapter 318</div></div>
            </a></div></div></div><div class="pagination"><a class="next page-numbers" href="/manga/?order=popular&amp;page=2">Next</a></div>
        """.trimIndent()

        val LAGOON_DETAIL = """
            <h1 class="entry-title">Omniscient Reader’s Viewpoint</h1><div class="seriestucontl"><div class="thumb"><img src="https://i1.wp.com/lagoonscans.com/cover.webp"></div></div>
            <div class="entry-content-single" itemprop="description">Dokja reads.</div>
            <table class="infotable"><tr><td>Status</td><td>Ongoing</td></tr><tr><td>Author</td><td>Redice, sing N song</td></tr></table>
            <div class="seriestugenre"><a>Fantasy</a></div><div id="chapterlist"><ul>
              <li data-num="2"><div class="eph-num"><a href="https://lagoonscans.com/omniscient-readers-viewpoint-chapter-2/"><span class="chapternum">Chapter 2</span></a></div></li>
              <li data-num="1"><div class="eph-num"><a href="https://lagoonscans.com/omniscient-readers-viewpoint-chapter-1/"><span class="chapternum">Chapter 1</span></a></div></li>
            </ul></div>
        """.trimIndent()

        val LAGOON_READER = """
            <script>ts_reader.run({"post_id":1,"defaultSource":"Server 2","sources":[
              {"source":"Server 1","images":["https:\/\/lagoonscans.com\/first.jpg"]},
              {"source":"Server 2","images":["https:\/\/lagoonscans.com\/second-1.jpg","https:\/\/lagoonscans.com\/second-2.jpg"]}
            ]});</script>
        """.trimIndent()

        val ASURA_LIST = """
            {"data":[{"id":1998,"slug":"omniscient-readers-viewpoint","title":"Omniscient Reader",
              "cover":"https://cdn.asurascans.com/cover.webp","latest_chapters":[{"number":318,"title":"Fable"}]}],
             "meta":{"total":21,"per_page":20,"has_more":true}}
        """.trimIndent()

        val ASURA_DETAIL = """
            <astro-island props="{&quot;title&quot;:[0,&quot;Omniscient Reader&quot;],
              &quot;coverUrl&quot;:[0,&quot;https://cdn.asurascans.com/cover.webp&quot;],
              &quot;author&quot;:[0,&quot;Sing-Shong&quot;],&quot;artist&quot;:[0,&quot;3B2S&quot;],
              &quot;description&quot;:[0,&quot;&lt;p&gt;Dokja reads.&lt;/p&gt;&quot;],&quot;status&quot;:[0,&quot;ongoing&quot;],
              &quot;type&quot;:[0,&quot;manhwa&quot;],&quot;genres&quot;:[1,[[0,{&quot;name&quot;:[0,&quot;Fantasy&quot;]}]]],
              &quot;chapters&quot;:[1,[[0,{&quot;number&quot;:[0,2],&quot;title&quot;:[0,&quot;Fable&quot;],&quot;is_premium&quot;:[0,false]}],
                [0,{&quot;number&quot;:[0,1],&quot;title&quot;:[0],&quot;is_premium&quot;:[0,false]}]]]}"></astro-island>
        """.trimIndent()

        val ASURA_READER = """
            <astro-island props="{&quot;pages&quot;:[1,[
              [0,{&quot;url&quot;:[0,&quot;https://cdn.asurascans.com/plain.webp&quot;]}],
              [0,{&quot;url&quot;:[0,&quot;https://cdn.asurascans.com/tiled.webp&quot;],
                &quot;tiles&quot;:[1,[[0,1],[0,0],[0,3],[0,2]]],&quot;tile_cols&quot;:[0,2],&quot;tile_rows&quot;:[0,2]}]
            ]]}"></astro-island>
        """.trimIndent()
    }
}
