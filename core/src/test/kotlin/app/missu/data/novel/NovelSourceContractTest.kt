package app.missu.data.novel

import app.missu.data.api.MemoryCookieJar
import app.missu.data.comic.ComicHttpClient
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class NovelSourceContractTest {
    @Test
    fun banshanrenReadsJsonSearch() = runBlocking {
        val page = BanshanrenNovelApi(client(BANSHANREN_SEARCH)).search("妖刀记", 1)

        assertEquals(1, page.items.size)
        assertEquals("yaodaojiyi", page.items.single().id)
        assertEquals("妖刀记（一）", page.items.single().title)
        assertEquals(null, page.nextPage)
    }

    @Test
    fun banshanrenExcludesHotSearchesFromHtmlLists() = runBlocking {
        val page = BanshanrenNovelApi(client(BANSHANREN_LIST)).getNovels(NovelFeed.LATEST, 1)

        assertEquals(listOf("yaodaojiyi"), page.items.map { it.id })
        assertEquals(2, page.nextPage)
    }

    @Test
    fun banshanrenBuildsRealBrowseFiltersIntoAllPath() = runBlocking {
        val urls = mutableListOf<String>()
        val api = BanshanrenNovelApi(client { url -> urls += url; BANSHANREN_FILTERS })
        val page = api.getNovels(
            NovelFeed.LATEST,
            1,
            mapOf("category" to "4", "sort" to "4"),
        )

        assertTrue(urls.single().contains("/all/0-4-0-0-0-0-4-1/"))
        assertEquals(7, page.filterGroups.size)
        assertEquals("4", page.filterGroups.first { it.id == "category" }.selected)
        assertEquals("收藏量", page.filterGroups.first { it.id == "sort" }.options.last().title)
    }

    @Test
    fun banshanrenReadsRealDetailAndCleansCommentCounters() = runBlocking {
        val api = BanshanrenNovelApi(client { url ->
            if (url.endsWith("/17772225520003")) BANSHANREN_CHAPTER else BANSHANREN_DETAIL
        })
        val detail = api.getDetail("yaodaojiyi")
        val chapter = api.getChapter("yaodaojiyi", "17772225520003")

        assertEquals(listOf("默默猴"), detail.authors)
        assertEquals(listOf("序言", "卷简介", "第1章 寄魂妖刀，四大剑门"), detail.chapters.map { it.title })
        assertEquals(listOf("东海湖阴城郊，断肠湖南岸", "檐前雨瀑飞泄。"), chapter.paragraphs)
        assertTrue(chapter.paragraphs.none { it == "0" })
    }

    @Test
    fun cool18ReadsOnlyRootThreadsFromPageData() = runBlocking {
        val page = Cool18NovelApi(client(COOL18_LATEST)).getNovels(NovelFeed.LATEST, 1)

        assertEquals(listOf("14639288"), page.items.map { it.id })
        assertEquals("【妖刀记 第二部】（133）作者：默默猴『玄幻』", page.items.single().title)
    }

    @Test
    fun cool18ReadsSearchAndDeduplicatesRepeatedThread() = runBlocking {
        val api = Cool18NovelApi(client { url ->
            if ("threadview" in url) COOL18_THREAD else COOL18_SEARCH
        })
        val page = api.search("妖刀记", 1)
        val content = api.getChapter("14639288", "14639288")

        assertEquals("14639288", page.items.single().id)
        assertEquals(listOf("第一段", "第二段"), content.paragraphs)
    }

    @Test
    fun asuraReadsNovelSeriesAndUnlockedChapters() = runBlocking {
        val api = AsuraNovelApi(client { url ->
            when {
                url.endsWith("/api/novel-series/shadow-slave") -> ASURA_CHAPTERS
                else -> ASURA_LIST
            }
        })
        val page = api.getNovels(NovelFeed.POPULAR, 1)
        val detail = api.getDetail("shadow-slave")

        assertEquals(2, page.nextPage)
        assertEquals("shadow-slave", page.items.single().id)
        assertEquals(listOf("1"), detail.chapters.map { it.id })
        assertEquals(listOf("Guiltythree"), detail.authors)
    }

    @Test
    fun asuraReadsChapterContentHtml() = runBlocking {
        val content = AsuraNovelApi(client(ASURA_CONTENT)).getChapter("shadow-slave", "1")

        assertEquals("Chapter 1 · Nightmare Begins", content.title)
        assertEquals(listOf("First paragraph.", "Second paragraph."), content.paragraphs)
    }

    @Test
    fun ixdzsReadsSearchAndJsonChapterList() = runBlocking {
        val api = IxdzsNovelApi(client { url ->
            when {
                "bsearch" in url -> IXDZS_SEARCH
                "/novel/clist/" in url -> IXDZS_CHAPTERS
                else -> IXDZS_DETAIL
            }
        })
        val page = api.search("娱乐春秋", 1)
        val detail = api.getDetail("171331")

        assertEquals("171331", page.items.single().id)
        assertEquals("https://img22.ixdzs.com/171331.jpg", page.items.single().cover?.url)
        assertEquals(listOf("姬叉"), detail.authors)
        assertEquals(listOf("1", "2"), detail.chapters.map { it.id })
    }

    @Test
    fun ixdzsFollowsChapterTokenOnce() = runBlocking {
        val api = IxdzsNovelApi(client { url ->
            if ("challenge=" in url) IXDZS_CONTENT else "<script>var token = \"abc\";</script>"
        })
        val content = api.getChapter("171331", "1")

        assertEquals("第1章 落鼎", content.title)
        assertEquals(listOf("第一段正文"), content.paragraphs)
    }

    @Test
    fun qb5RequiresPagedSearchAndReadsCoverCards() = runBlocking {
        val page = Qb5NovelApi(client(QB5_SEARCH)).search("英雄志", 1)

        assertEquals("60764", page.items.single().id)
        assertEquals("https://img.c0m.io/book_60764.jpg", page.items.single().cover?.url)
        assertEquals(null, page.nextPage)
    }

    @Test
    fun qb5MergesCatalogJsonpAndReadsFullChapterHtml() = runBlocking {
        val api = Qb5NovelApi(client { url ->
            when {
                "list.json" in url -> QB5_LIST_JSONP
                url.endsWith("/du-1.html") -> QB5_CONTENT
                url.endsWith("/xs-60764/") -> QB5_CATALOG
                else -> QB5_DETAIL
            }
        })
        val detail = api.getDetail("60764")
        val content = api.getChapter("60764", "1")

        assertEquals(listOf("孙晓"), detail.authors)
        assertEquals(listOf("1", "24", "37", "228"), detail.chapters.map { it.id })
        assertEquals(listOf("第一段正文", "第二段正文"), content.paragraphs)
    }

    @Test
    fun czbooksReadsPagedSearchDetailAndContent() = runBlocking {
        val api = CzbooksNovelApi(client { url ->
            when {
                url.endsWith("/n/u94f4/u2e1h") -> CZBOOKS_CONTENT
                url.endsWith("/n/u94f4") -> CZBOOKS_DETAIL
                else -> CZBOOKS_SEARCH
            }
        })
        val page = api.search("英雄志", 1)
        val detail = api.getDetail("u94f4")
        val content = api.getChapter("u94f4", "u2e1h")

        assertEquals(2, page.nextPage)
        assertEquals("https://img.czbooks.net/cover.jpg", page.items.single().cover?.url)
        assertEquals("山河英雄志", detail.title)
        assertEquals(listOf("u2e1h"), detail.chapters.map { it.id })
        assertEquals(listOf("第一段正文", "第二段正文"), content.paragraphs)
    }

    @Test
    fun shuku52SearchesAndReadsAnyBookPath() = runBlocking {
        val api = Shuku52NovelApi(client { url ->
            when {
                "/so/search.php" in url -> SHUKU52_SEARCH
                url.endsWith("/wuxia/h5D4_2.html") -> SHUKU52_PAGE
                else -> SHUKU52_CATALOG
            }
        })
        val page = api.search("英雄志", 1)
        val detail = api.getDetail("wuxia/h5D4")
        val content = api.getChapter("wuxia/h5D4", "2")

        assertEquals(listOf("wuxia/h5D4"), page.items.map { it.id })
        assertEquals(2, page.nextPage)
        assertEquals(listOf("category", "sort"), page.filterGroups.map { it.id })
        assertEquals("山河英雄志", detail.title)
        assertEquals(listOf("更俗"), detail.authors)
        assertEquals(NovelContentUnit.PAGES, detail.contentUnit)
        assertEquals(listOf("2"), detail.chapters.map { it.id })
        assertEquals("第一章 巨人的诞生", content.title)
    }

    private fun client(body: String): ComicHttpClient = client { body }

    private fun client(responder: (String) -> String): ComicHttpClient {
        val http = OkHttpClient.Builder().addInterceptor { chain ->
            Response.Builder()
                .request(chain.request())
                .protocol(Protocol.HTTP_1_1)
                .code(200)
                .message("OK")
                .body(responder(chain.request().url.toString()).toResponseBody("text/html; charset=utf-8".toMediaType()))
                .build()
        }.build()
        return ComicHttpClient(http, MemoryCookieJar())
    }

    private companion object {
        val IXDZS_SEARCH = """
            <ul class="u-list"><li><a class="cover" href="/read/171331/"><img src="https://img22.ixdzs.com/171331.jpg"></a>
              <h3><a href="/read/171331/" title="娱乐春秋">娱乐春秋</a></h3>
              <div class="bauthor"><a>姬叉</a></div><div class="l-chapter">第765章 后记</div><div class="size">275万字</div></li></ul>
        """.trimIndent()

        val IXDZS_DETAIL = """
            <div class="n-img"><img src="https://img22.ixdzs.com/171331.jpg"></div><div class="n-text"><h1>娱乐春秋</h1>
              <div class="bauthor"><a>姬叉</a></div><span>已完结</span><div class="tags"><a>玄幻</a></div></div>
            <div id="intro">架空异界，武道百家。</div>
        """.trimIndent()

        val IXDZS_CHAPTERS = """
            {"data":[{"ctype":1,"title":"卷一"},{"ctype":0,"title":"第1章 落鼎","ordernum":1},
              {"ctype":0,"title":"第2章 魔女","ordernum":2}]}
        """.trimIndent()

        val IXDZS_CONTENT = """
            <h1>第1章 落鼎</h1><section><p>第一段正文</p></section>
        """.trimIndent()

        val QB5_SEARCH = """
            <dl class="hot"><dd><a href="xs-60764.html"><img src="https://img.c0m.io/book_60764.jpg"></a>
              <h4><a href="xs-60764.html">英雄志</a></h4><p>作者: <span>孙晓</span></p></dd></dl>
            <div class="list_page"><span>1/1</span></div>
        """.trimIndent()

        val QB5_DETAIL = """
            <div class="book"><img src="https://img.c0m.io/book_60764.jpg"><h1>英雄志</h1>
              <p>作者: <span>孙晓</span></p><p>类别: <span>武侠仙侠</span></p><p>状态: <span>完结</span></p></div>
            <div class="description"><p>亡命天涯的捕快。</p></div>
        """.trimIndent()

        val QB5_CATALOG = """
            <script>var callback='6a8474';</script><ul class="list">
              <li><a href="/xs-60764/du-1.html">楔子 一</a></li><li><a href="/xs-60764/du-24.html">第六章 火贪一刀</a></li>
              <li><a href="/xs-60764/du-228.html">最末篇</a></li></ul>
        """.trimIndent()

        val QB5_LIST_JSONP = """
            d6a8474({"id":"60764","content":"<ul class='list'><li><a href='/xs-60764/du-37.html'>第三章 昭君出塞</a></li></ul>"});
        """.trimIndent()

        val QB5_CONTENT = """
            <div id="content"><h1>楔子 一</h1><p>第一段正文</p><p>第二段正文</p></div>
        """.trimIndent()

        val CZBOOKS_SEARCH = """
            <ul class="novel-list"><li class="novel-item-wrapper"><a href="//czbooks.net/n/u94f4">
              <div class="novel-item-thumbnail"><img src="https://img.czbooks.net/cover.jpg"></div>
              <div class="novel-item-title" title="山河英雄志">山河英雄志</div></a>
              <div class="novel-item-author">作者: <a>更俗</a></div></li></ul>
            <ul class="paginate"><li><a href="/s/英雄志/2">2</a></li></ul>
        """.trimIndent()

        val CZBOOKS_DETAIL = """
            <div class="novel-detail"><div class="thumbnail"><img src="https://img.czbooks.net/cover.jpg"></div>
              <div class="state"><table><tr><td>連載狀態</td><td>連載中</td></tr></table></div>
              <div class="info"><h1 class="title">《山河英雄志》</h1><span class="author"><a>更俗</a></span></div>
              <div class="description">支持更俗的朋友。</div></div><a id="novel-category">軍事歷史</a>
            <ul id="chapter-list"><li><a href="//czbooks.net/n/u94f4/u2e1h">楔子 宛陵冬</a></li></ul>
        """.trimIndent()

        val CZBOOKS_CONTENT = """
            <div class="chapter-detail"><h1 class="name">《山河英雄志》楔子 宛陵冬</h1>
              <div class="content">第一段正文<br><br>第二段正文</div></div>
        """.trimIndent()

        val SHUKU52_SEARCH = """
            <div class="search-filter"><div class="filter-item"><span class="filter-label">栏目：</span><span class="filter-links">
              <span class="current">全部</span><a href="/so/search.php?q=英雄志&amp;c=10">言情</a></span></div>
              <div class="filter-item"><span class="filter-label">排序：</span><span class="filter-links">
              <span class="current">相关性</span><a href="/so/search.php?q=英雄志&amp;s=time">最新发布</a></span></div></div>
            <article class="excerpt"><header><h2><a href="https://www.52shuku.net/wuxia/h5D4.html"><h4>1. 山河英雄志_更俗【完结】</h4></a></h2></header>
              <span class="cat">所属栏目：武侠玄幻</span><span class="time">发布时间：2021-09-29</span><span class="views">浏览量：239</span></article>
            <div class="xs-pagination"><a href="/so/search.php?q=英雄志&amp;p=2">下一页</a></div>
        """.trimIndent()

        val SHUKU52_CATALOG = """
            <h1 class="article-title">山河英雄志_更俗【完结】</h1><article class="article-content">
              <p>《山河英雄志》作者：更俗【完结】内容简介：天下郡国林立。</p><ul><li class="mulu">
              <a href="https://www.52shuku.net/wuxia/h5D4_2.html">第1页</a></li></ul>
            </article>
        """.trimIndent()

        val SHUKU52_PAGE = """
            <h1 class="article-title">山河英雄志_更俗【完结】(2)</h1><article class="article-content">
              <p>第一章 巨人的诞生</p><p>正文</p><div class="pagination2">下一页</div>
            </article>
        """.trimIndent()

        val ASURA_LIST = """
            {"data":[{"slug":"shadow-slave","title":"Shadow Slave","author":"Guiltythree",
              "description":"<p>Sunny survives.</p>","status":"ongoing","genres":["Action"],
              "cover_url":"https://cdn.asurascans.com/covers/shadow.webp",
              "recent_chapters":[{"number":2,"title":"Slave Caravan"}]}],"meta":{"total":21}}
        """.trimIndent()

        val ASURA_CHAPTERS = """
            {"chapters":[{"number":1,"title":"Nightmare Begins","is_locked":false},
              {"number":2,"title":"Locked","is_locked":true}]}
        """.trimIndent()

        val ASURA_CONTENT = """
            {"number":1,"title":"Nightmare Begins","content_html":"<p>First paragraph.</p><p>Second paragraph.</p>"}
        """.trimIndent()

        val COOL18_LATEST = """
            <script>const _PageData = [
              {"tid":"14639288","rootid":"0","username":"红魔留名","dateline":"11/03/26","type":"玄幻",
               "subject":"【妖刀记 第二部】（133）作者：默默猴<span>『玄幻』<\/span>"},
              {"tid":"14639289","rootid":"14639288","username":"读者","subject":"点赞"}
            ];</script>
        """.trimIndent()

        val COOL18_SEARCH = """
            <section class="section"><ul class="thread-list"><li><a href="index.php?app=forum&amp;act=threadview&amp;tid=14639288">
              【<span>妖刀记</span> 第二部】（133）作者：默默猴</a>- <font>红魔留名</font><i>11/03/26</i></li></ul></section>
        """.trimIndent()

        val COOL18_THREAD = """
            <h1 class="main-title">【妖刀记 第二部】（133）作者：默默猴</h1>
            <div id="content-section"><pre>第一段<p></p>第二段<p></p>第一段<p></p>第二段<p></p></pre></div>
        """.trimIndent()

        val BANSHANREN_SEARCH = """
            {"result":"success","code":0,"model":{"currentPage":1,"totalPage":1,"data":[{
              "slug":"yaodaojiyi","title":"妖刀记（一）","authors":"默默猴",
              "latestUpdate":"后记","coverUrl":"https://n.swiftpipe.net/image/cover/book.webp"
            }]}}
        """.trimIndent()

        val BANSHANREN_FILTERS = """
            <div class="tag_box">
              <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/1-4-0-0-0-0-4-1/">男频</a></li></ul></div>
              <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-0-0-0-4-1/">奇幻玄幻</a></li></ul></div>
              <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-2-0-0-0-4-1/">大人系</a></li></ul></div>
              <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-2-0-0-4-1/">完结</a></li></ul></div>
              <div><span><a href="/all/0-4-0-0-0-0-4-1/">全部</a></span><ul><li><a href="/all/0-4-0-0-5-0-4-1/">50万字以上</a></li></ul></div>
            </div>
            <div class="filter_box"><ul class="select_box"><li><a href="/all/0-4-0-0-0-0-1-1/">新上架</a></li>
              <li><a href="/all/0-4-0-0-0-0-4-1/">收藏量</a></li></ul></div>
            <div class="tag_filter_box"><div class="tag_box"><ul><li><a href="/all/0-4-0-0-0-0-4-1/">全部</a></li>
              <li><a href="/all/0-4-0-0-0-12-4-1/">H</a></li></ul></div></div>
        """.trimIndent()

        val BANSHANREN_LIST = """
            <ul class="search_hot_box novel_list"><li class="novel_li"><a class="title" href="/novel/hot">热搜</a></li></ul>
            <ul class="novel_list"><li class="novel_li">
              <a class="cover_box" href="/novel/yaodaojiyi"><img data-src="https://n.swiftpipe.net/image/cover/book.webp"></a>
              <a class="title" href="/novel/yaodaojiyi">妖刀记（一）</a><div class="info_box">默默猴</div>
            </li></ul><div class="pagination_box"><a title="下一页" href="/all/0-0-0-0-0-0-1-2/">下一页</a></div>
        """.trimIndent()

        val BANSHANREN_DETAIL = """
            <div class="novel_box"><div class="novel_brief_box"><div class="cover_box"><img data-src="https://n.swiftpipe.net/image/cover/book.webp"></div>
              <div class="novel_title_box"><h1>妖刀记（一）</h1><div class="info_box"><span title="作者">默默猴</span></div>
              <div class="novel_summary_box pc"><p class="serializing">已完结</p></div>
              <div class="novel_intro_box pc"><p>简介</p><p class="hl">显示更多</p></div>
              <ul class="novel_tag_list pc"><li><a>后宫</a></li></ul></div></div></div>
            <div class="catalog_box"><ul class="chapter_list">
              <li><a href="/novel/yaodaojiyi/17772225520001" title="序言">序言</a></li>
              <li><a href="/novel/yaodaojiyi/17772225520002" title="卷简介">卷简介</a></li>
              <li><a href="/novel/yaodaojiyi/17772225520003" title="第1章 寄魂妖刀，四大剑门">第1章</a></li>
            </ul></div>
        """.trimIndent()

        val BANSHANREN_CHAPTER = """
            <div class="chapter_content_box"><h2>第一卷 第1章</h2>
              <p>东海湖阴城郊，断肠湖南岸<span class="z count_0">0</span></p>
              <p>檐前雨瀑飞泄。<span class="z count_1">0</span></p>
            </div>
        """.trimIndent()
    }
}
