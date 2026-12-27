package app.missu.data.go

import app.missu.data.novel.NovelChapter
import app.missu.data.novel.NovelContent
import app.missu.data.novel.NovelContentUnit
import app.missu.data.novel.NovelDetail
import app.missu.data.novel.NovelFeed
import app.missu.data.novel.NovelFilterGroup
import app.missu.data.novel.NovelFilterOption
import app.missu.data.novel.NovelImage
import app.missu.data.novel.NovelListPage
import app.missu.data.novel.NovelRepository
import app.missu.data.novel.NovelSource
import app.missu.data.novel.NovelSourceApi
import app.missu.data.novel.NovelSummary
import kotlinx.serialization.json.JsonObject

/**
 * 基于本地 Go 核心引擎（`/api/novel/{source}/` 路由）实现的 [NovelSourceApi]。
 */
class GoNovelSourceApi(
    override val source: NovelSource,
    private val core: GoCoreManager,
) : NovelSourceApi {

    override suspend fun getNovels(feed: NovelFeed, page: Int): NovelListPage =
        getNovels(feed, page, emptyMap())

    override suspend fun getNovels(
        feed: NovelFeed,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val query = buildList {
            add("feed" to feed.name.lowercase())
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "novel", source.id, "list"), query)
            .asObjectOrNull()
            ?.toNovelListPage()
            ?: NovelListPage(emptyList())
    }

    override suspend fun search(query: String, page: Int): NovelListPage =
        search(query, page, emptyMap())

    override suspend fun search(
        query: String,
        page: Int,
        filters: Map<String, String>,
    ): NovelListPage {
        val params = buildList {
            add("q" to query)
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "novel", source.id, "search"), params)
            .asObjectOrNull()
            ?.toNovelListPage()
            ?: NovelListPage(emptyList())
    }

    override suspend fun getDetail(id: String): NovelDetail =
        core.getJson(
            pathSegments = listOf("api", "novel", source.id, "detail"),
            query = listOf("id" to id),
        )
            .asObjectOrNull()
            ?.toNovelDetail()
            ?: NovelDetail(id = id, title = "")

    override suspend fun getChapter(novelId: String, chapterId: String): NovelContent {
        val obj = core.getJson(
            pathSegments = listOf("api", "novel", source.id, "chapter"),
            query = listOf("novelId" to novelId, "chapterId" to chapterId),
        ).asObjectOrNull()
        return NovelContent(
            title = obj?.str("title").orEmpty(),
            paragraphs = obj?.stringList("paragraphs").orEmpty(),
        )
    }

    private fun JsonObject.toNovelImage(): NovelImage = NovelImage(
        url = str("url"),
        referer = strOrNull("referer"),
    )

    private fun JsonObject.toNovelListPage(): NovelListPage {
        val items = arr("items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            NovelSummary(
                id = obj.str("id"),
                title = obj.str("title"),
                cover = obj.objOrNull("cover")?.toNovelImage(),
                subtitle = obj.strOrNull("subtitle"),
                tags = obj.stringList("tags"),
                description = obj.strOrNull("description"),
                badge = obj.strOrNull("badge"),
            )
        }
        val groups = arr("filterGroups").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            NovelFilterGroup(
                id = obj.str("id"),
                title = obj.str("title"),
                selected = obj.str("selected"),
                options = obj.arr("options").mapNotNull { optEl ->
                    val opt = optEl.asObjectOrNull() ?: return@mapNotNull null
                    NovelFilterOption(id = opt.str("id"), title = opt.str("title"))
                },
            )
        }
        return NovelListPage(
            items = items,
            nextPage = intOrNull("nextPage"),
            filterGroups = groups,
        )
    }

    private fun JsonObject.toNovelDetail(): NovelDetail {
        val unit = when (strOrNull("contentUnit")) {
            NovelContentUnit.PAGES.name -> NovelContentUnit.PAGES
            else -> NovelContentUnit.CHAPTERS
        }
        return NovelDetail(
            id = str("id"),
            title = str("title"),
            cover = objOrNull("cover")?.toNovelImage(),
            authors = stringList("authors"),
            description = strOrNull("description"),
            status = strOrNull("status"),
            tags = stringList("tags"),
            chapters = arr("chapters").mapNotNull { el ->
                val ch = el.asObjectOrNull() ?: return@mapNotNull null
                NovelChapter(id = ch.str("id"), title = ch.str("title"))
            },
            contentUnit = unit,
        )
    }
}

/** 构造全部 7 个小说源的 Go 代理仓库。 */
fun createGoNovelRepository(core: GoCoreManager): NovelRepository =
    NovelRepository(NovelSource.entries.map { GoNovelSourceApi(it, core) })
