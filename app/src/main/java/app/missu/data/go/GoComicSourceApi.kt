package app.missu.data.go

import app.missu.data.comic.ComicChapter
import app.missu.data.comic.ComicDetail
import app.missu.data.comic.ComicFeed
import app.missu.data.comic.ComicFilterGroup
import app.missu.data.comic.ComicFilterOption
import app.missu.data.comic.ComicImage
import app.missu.data.comic.ComicListPage
import app.missu.data.comic.ComicRepository
import app.missu.data.comic.ComicSource
import app.missu.data.comic.ComicSourceApi
import app.missu.data.comic.ComicSummary
import kotlinx.serialization.json.JsonObject

/**
 * 基于本地 Go 核心引擎（`/api/comic/{source}/` 路由）实现的 [ComicSourceApi]。
 */
class GoComicSourceApi(
    override val source: ComicSource,
    private val core: GoCoreManager,
) : ComicSourceApi {

    override suspend fun getComics(feed: ComicFeed, page: Int, category: String?): ComicListPage =
        getComics(
            feed = feed,
            page = page,
            filters = category?.takeIf { it.isNotBlank() }?.let { mapOf("category" to it) } ?: emptyMap(),
        )

    override suspend fun getComics(
        feed: ComicFeed,
        page: Int,
        filters: Map<String, String>,
    ): ComicListPage {
        val query = buildList {
            add("feed" to feed.value)
            add("page" to page.toString())
            filters.forEach { (key, value) ->
                if (value.isNotEmpty()) add(key to value)
            }
        }
        return core.getJson(listOf("api", "comic", source.id, "list"), query)
            .asObjectOrNull()
            ?.toComicListPage()
            ?: ComicListPage(emptyList())
    }

    override suspend fun search(query: String, page: Int): ComicListPage =
        core.getJson(
            pathSegments = listOf("api", "comic", source.id, "search"),
            query = listOf("q" to query, "page" to page.toString()),
        )
            .asObjectOrNull()
            ?.toComicListPage()
            ?: ComicListPage(emptyList())

    override suspend fun getDetail(id: String): ComicDetail =
        core.getJson(
            pathSegments = listOf("api", "comic", source.id, "detail"),
            query = listOf("id" to id),
        )
            .asObjectOrNull()
            ?.toComicDetail()
            ?: ComicDetail(id = id, title = "")

    override suspend fun getChapterPages(mangaId: String, chapterId: String): List<ComicImage> =
        core.getJson(
            pathSegments = listOf("api", "comic", source.id, "pages"),
            query = listOf("mangaId" to mangaId, "chapterId" to chapterId),
        )
            .asArrayOrEmpty()
            .mapNotNull { it.asObjectOrNull()?.toComicImage() }

    private fun JsonObject.toComicImage(): ComicImage = ComicImage(
        url = str("url"),
        referer = strOrNull("referer"),
    )

    private fun JsonObject.toComicListPage(): ComicListPage {
        val items = arr("items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            ComicSummary(
                id = obj.str("id"),
                title = obj.str("title"),
                cover = obj.objOrNull("cover")?.toComicImage(),
                subtitle = obj.strOrNull("subtitle"),
                tags = obj.stringList("tags"),
                description = obj.strOrNull("description"),
                badge = obj.strOrNull("badge"),
            )
        }
        val groups = arr("filterGroups").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            ComicFilterGroup(
                id = obj.str("id"),
                title = obj.str("title"),
                selected = obj.str("selected"),
                options = obj.arr("options").mapNotNull { optEl ->
                    val opt = optEl.asObjectOrNull() ?: return@mapNotNull null
                    ComicFilterOption(id = opt.str("id"), title = opt.str("title"))
                },
                primary = obj.bool("primary"),
            )
        }
        return ComicListPage(
            items = items,
            nextPage = intOrNull("nextPage"),
            filterGroups = groups,
        )
    }

    private fun JsonObject.toComicDetail(): ComicDetail = ComicDetail(
        id = str("id"),
        title = str("title"),
        cover = objOrNull("cover")?.toComicImage(),
        authors = stringList("authors"),
        description = strOrNull("description"),
        status = strOrNull("status"),
        tags = stringList("tags"),
        chapters = arr("chapters").mapNotNull { el ->
            val ch = el.asObjectOrNull() ?: return@mapNotNull null
            ComicChapter(id = ch.str("id"), title = ch.str("title"))
        },
    )
}

/** 构造全部 10 个漫画源的 Go 代理仓库。 */
fun createGoComicRepository(core: GoCoreManager): ComicRepository =
    ComicRepository(ComicSource.entries.map { GoComicSourceApi(it, core) })
