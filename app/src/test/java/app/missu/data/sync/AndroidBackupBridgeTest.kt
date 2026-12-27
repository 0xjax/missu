package app.missu.data.sync

import android.content.Context
import app.missu.data.api.VideoListOptions
import app.missu.data.comic.ComicDetail
import app.missu.data.comic.ComicImage
import app.missu.data.comic.ComicSource
import app.missu.data.literature.LiteraryKind
import app.missu.data.literature.LiteraryWork
import app.missu.data.model.VideoListQuery
import app.missu.data.novel.NovelDetail
import app.missu.data.novel.NovelImage
import app.missu.data.novel.NovelSource
import app.missu.data.store.AppLanguage
import app.missu.data.store.ColorSource
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryEntry
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.HistoryEntry
import app.missu.data.store.HistoryStore
import app.missu.data.store.ListHistoryEntry
import app.missu.data.store.ListHistoryStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryEntry
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.SettingsStore
import app.missu.data.store.StartupTab
import app.missu.data.store.ThemeMode
import app.missu.data.store.UsageCategory
import app.missu.data.store.UsageStatsStore
import app.missu.data.store.VideoFavoriteStore
import app.missu.data.video.VideoSource
import app.missu.data.video.VideoSourceDetail
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.put
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import java.time.LocalDate

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
// Windows SAC 会拦 Robolectric 解压的未签名 Conscrypt DLL；本类不测 TLS。
@ConscryptMode(ConscryptMode.Mode.OFF)
class AndroidBackupBridgeTest {
    private val context = RuntimeEnvironment.getApplication()

    private val allPrefNames = listOf(
        "missu:settings",
        "missu:credentials",
        "missu:video-favorites",
        "missu:history",
        "missu:comic-favorites",
        "missu:comic-history",
        "missu:novel-favorites",
        "missu:novel-history",
        "literature",
        "missu:literature-history",
        "missu:list-history",
        "missu:search-history",
        "missu:comic-search-history",
        "missu:novel-search-history",
        "missu:usage-stats",
        "missu:sync-meta",
    )

    @Before
    fun setUp() {
        clearAllPrefs()
    }

    @After
    fun tearDown() {
        clearAllPrefs()
    }

    private fun clearAllPrefs() {
        allPrefNames.forEach { name ->
            context.getSharedPreferences(name, Context.MODE_PRIVATE).edit().clear().commit()
        }
    }

    @Test
    fun `export produces MissuBackupV1 schema with startupTab and excludes pureBlack credentials and cookies`() {
        val settings = SettingsStore(context)
        settings.setAppLanguage(AppLanguage.ZH_HANS)
        settings.setThemeMode(ThemeMode.DARK)
        settings.setColorSource(ColorSource.TEAL)
        settings.setStartupTab(StartupTab.EXPLORE)
        settings.setPureBlack(true)
        settings.setSingleColumnVideos(true)
        settings.setComicColumns(2)
        settings.setNovelColumns(1)
        settings.setContinuousReminderEnabled(true)
        settings.setContinuousReminderMinutes(45)
        settings.setPlaybackSpeed(1.25f)
        settings.setAutoplay(false)
        settings.setFillScreen(true)

        // 模拟存在本地凭据密文，确保不会被带入备份快照。
        context.getSharedPreferences("missu:credentials", Context.MODE_PRIVATE)
            .edit()
            .putString("credentials", "secret-email-token-never-export")
            .commit()

        VideoFavoriteStore(context).toggle(
            source = VideoSource.BAOFENG,
            detail = VideoSourceDetail(
                source = VideoSource.BAOFENG,
                id = "vid-1",
                title = "Sample Drama",
                coverUrl = "https://example.com/v1.jpg",
                coverReferer = "https://bfzyapi.com",
                duration = "45:00",
            ),
        )
        HistoryStore(context).record(
            HistoryEntry(
                id = "ssni-100",
                title = "Watch Entry",
                thumbnailUrl = "https://example.com/t1.jpg",
                duration = "01:20:00",
                positionMs = 90_000L,
                updatedAt = 1_700_000_000_000L,
                sourceId = VideoSource.MISSAV.id,
            ),
        )
        ComicFavoriteStore(context).toggle(
            source = ComicSource.COPY,
            detail = ComicDetail(
                id = "comic-1",
                title = "Sample Comic",
                cover = ComicImage("https://example.com/c1.jpg", "https://www.mangacopy.com"),
            ),
        )
        ComicHistoryStore(context).record(
            ComicHistoryEntry(
                source = ComicSource.COPY,
                mangaId = "comic-1",
                title = "Sample Comic",
                cover = ComicImage("https://example.com/c1.jpg", "https://www.mangacopy.com"),
                chapterId = "ch-2",
                chapterTitle = "Chapter 2",
                page = 7,
                updatedAt = 1_700_000_000_100L,
            ),
        )
        NovelFavoriteStore(context).toggle(
            source = NovelSource.ASURA,
            detail = NovelDetail(
                id = "novel-1",
                title = "Sample Novel",
                cover = NovelImage("https://example.com/n1.jpg", "https://asurascans.com/novels"),
            ),
        )
        NovelHistoryStore(context).record(
            NovelHistoryEntry(
                source = NovelSource.ASURA,
                novelId = "novel-1",
                title = "Sample Novel",
                cover = NovelImage("https://example.com/n1.jpg", "https://asurascans.com/novels"),
                chapterId = "nch-1",
                chapterTitle = "Prologue",
                paragraph = 12,
                updatedAt = 1_700_000_000_200L,
            ),
        )
        LiteratureStore(context).toggleFavorite("poem-001")
        LiteratureHistoryStore(context).record(
            LiteraryWork(
                id = "poem-001",
                kind = LiteraryKind.POEM,
                title = "静夜思",
                author = "李白",
                text = "床前明月光",
                source = "tang",
                prominence = 100,
                themes = emptyMap(),
                notes = emptyMap(),
                translations = emptyMap(),
                appreciations = emptyMap(),
            ),
        )
        ListHistoryStore(context).record(
            ListHistoryEntry(
                title = "Latest Releases",
                query = VideoListQuery(
                    path = "/new",
                    sort = VideoListOptions.Sort.RELEASED_AT,
                    filter = VideoListOptions.Filter.CHINESE_SUBTITLE,
                ),
                updatedAt = 1_700_000_000_300L,
                pinned = true,
            ),
        )
        SearchHistoryStore(context, "missu:search-history").record("documentary")
        SearchHistoryStore(context, "missu:comic-search-history").record("chainsaw")
        SearchHistoryStore(context, "missu:novel-search-history").record("mysteries")

        val today = LocalDate.now().toString()
        context.getSharedPreferences("missu:usage-stats", Context.MODE_PRIVATE)
            .edit()
            .putLong("day.$today.LITERATURE", 180_000L)
            .putLong("day.$today.VIDEOS", 60_000L)
            .commit()

        val bridge = AndroidBackupBridge(context)
        val snapshot = bridge.exportSnapshot(exportedAt = 1_700_000_001_000L)
        val rawJson = AndroidBackupBridge.encodePretty(snapshot)

        // Schema 与顶层字段断言
        assertEquals(1, snapshot["schemaVersion"]!!.jsonPrimitive.int)
        assertEquals("android", snapshot["device"]!!.jsonPrimitive.content)
        assertEquals(1_700_000_001_000L, snapshot["exportedAt"]!!.jsonPrimitive.long)

        val exportedSettings = snapshot["settings"]!!.jsonObject
        assertEquals("ZH_HANS", exportedSettings["appLanguage"]!!.jsonPrimitive.content)
        assertEquals("DARK", exportedSettings["themeMode"]!!.jsonPrimitive.content)
        assertEquals("TEAL", exportedSettings["colorSource"]!!.jsonPrimitive.content)
        assertEquals("EXPLORE", exportedSettings["startupTab"]!!.jsonPrimitive.content)
        assertEquals(true, exportedSettings["singleColumnVideos"]!!.jsonPrimitive.boolean)
        assertEquals(2, exportedSettings["comicColumns"]!!.jsonPrimitive.int)
        assertEquals(1, exportedSettings["novelColumns"]!!.jsonPrimitive.int)
        assertEquals(true, exportedSettings["continuousReminderEnabled"]!!.jsonPrimitive.boolean)
        assertEquals(45, exportedSettings["continuousReminderMinutes"]!!.jsonPrimitive.int)
        assertEquals(1.25, exportedSettings["playbackSpeed"]!!.jsonPrimitive.double, 0.001)
        assertEquals(false, exportedSettings["autoplay"]!!.jsonPrimitive.boolean)
        assertEquals(true, exportedSettings["fillScreen"]!!.jsonPrimitive.boolean)

        // 明确排除 pureBlack、凭据与 Cookie
        assertFalse("pureBlack must not appear in snapshot", rawJson.contains("pureBlack"))
        assertFalse("credentials must not appear in snapshot", rawJson.contains("secret-email-token"))
        assertFalse("cookies must not appear in snapshot", rawJson.contains("cf_clearance"))

        // listHistory 使用 Go 契约规范值（released_at / chinese-subtitle）
        val listQuery = snapshot["listHistory"]!!.jsonArray.single().jsonObject["query"]!!.jsonObject
        assertEquals("/new", listQuery["path"]!!.jsonPrimitive.content)
        assertEquals("released_at", listQuery["sort"]!!.jsonPrimitive.content)
        assertEquals("chinese-subtitle", listQuery["filter"]!!.jsonPrimitive.content)

        // searchHistory 三个命名空间映射正确
        val searchObj = snapshot["searchHistory"]!!.jsonObject
        assertEquals(listOf("documentary"), searchObj["video"]!!.jsonArray.map { it.jsonPrimitive.content })
        assertEquals(listOf("chainsaw"), searchObj["comic"]!!.jsonArray.map { it.jsonPrimitive.content })
        assertEquals(listOf("mysteries"), searchObj["novel"]!!.jsonArray.map { it.jsonPrimitive.content })

        // usageByDay
        val usageDayObj = snapshot["usageByDay"]!!.jsonObject[today]!!.jsonObject
        assertEquals(180_000L, usageDayObj["LITERATURE"]!!.jsonPrimitive.long)
        assertEquals(60_000L, usageDayObj["VIDEOS"]!!.jsonPrimitive.long)

        // 有效记录计数 = 9 实体 + 3 搜索词 + 2 每日分类 = 14
        assertEquals(14, AndroidBackupBridge.countRecords(snapshot))
    }

    @Test
    fun `applyMergedSnapshot restores all stores preserves local pureBlack and notifies UI`() {
        val settings = SettingsStore(context)
        settings.setPureBlack(true)
        settings.setStartupTab(StartupTab.HOME)
        settings.setThemeMode(ThemeMode.LIGHT)
        settings.setSettingsUpdatedAt(1_000L)

        val today = LocalDate.now().toString()
        val remote = buildJsonObject {
            put("schemaVersion", 1)
            put("exportedAt", 5_000L)
            put("device", "windows")
            put(
                "settings",
                buildJsonObject {
                    put("appLanguage", "EN")
                    put("themeMode", "DARK")
                    put("colorSource", "BLUE")
                    put("startupTab", "EXPLORE")
                    put("singleColumnVideos", true)
                    put("comicColumns", 2)
                    put("novelColumns", 2)
                    put("continuousReminderEnabled", true)
                    put("continuousReminderMinutes", 60)
                    put("playbackSpeed", 1.5)
                    put("autoplay", false)
                    put("fillScreen", true)
                    put("updatedAt", 5_000L)
                },
            )
            put(
                "videoFavorites",
                buildJsonArray {
                    add(
                        buildJsonObject {
                            put("source", "liangzi")
                            put("videoId", "lz-9")
                            put("title", "Desktop Fav")
                            put("updatedAt", 2_000L)
                        },
                    )
                },
            )
            put(
                "videoHistory",
                buildJsonArray {
                    add(
                        buildJsonObject {
                            put("id", "ep-9")
                            put("sourceId", "liangzi")
                            put("title", "Desktop Hist")
                            put("positionMs", 42_000L)
                            put("updatedAt", 2_100L)
                        },
                    )
                },
            )
            put("comicFavorites", JsonArray(emptyList()))
            put("comicHistory", JsonArray(emptyList()))
            put("novelFavorites", JsonArray(emptyList()))
            put("novelHistory", JsonArray(emptyList()))
            put("literatureFavorites", buildJsonArray { add(JsonPrimitive("ci-001")) })
            put("literatureHistory", JsonArray(emptyList()))
            put(
                "listHistory",
                buildJsonArray {
                    add(
                        buildJsonObject {
                            put("title", "Weekly Hot")
                            put(
                                "query",
                                buildJsonObject {
                                    put("path", "/genres/action")
                                    put("sort", "weekly_views")
                                    put("filter", "individual")
                                },
                            )
                            put("updatedAt", 2_200L)
                            put("pinned", true)
                        },
                    )
                },
            )
            put(
                "searchHistory",
                buildJsonObject {
                    put("video", buildJsonArray { add(JsonPrimitive("space")) })
                    put("novel", buildJsonArray { add(JsonPrimitive("shadow")) })
                },
            )
            put(
                "usageByDay",
                buildJsonObject {
                    put(today, buildJsonObject { put("NOVELS", 300_000L) })
                },
            )
        }

        var notified = false
        AndroidBackupBridge(context).applyMergedSnapshot(remote) { notified = true }

        assertTrue("onSettingsUpdated callback must run", notified)
        assertTrue("local pureBlack must be preserved", settings.pureBlack())
        assertEquals(AppLanguage.EN, settings.appLanguage())
        assertEquals(ThemeMode.DARK, settings.themeMode())
        assertEquals(ColorSource.BLUE, settings.colorSource())
        assertEquals(StartupTab.EXPLORE, settings.startupTab())
        // 屏幕列数密度归本机管理，不随跨端同步覆盖
        assertEquals(false, settings.singleColumnVideos())
        assertEquals(3, settings.comicColumns())
        assertEquals(3, settings.novelColumns())
        assertEquals(true, settings.continuousReminderEnabled())
        assertEquals(60, settings.continuousReminderMinutes())
        assertEquals(1.5f, settings.playbackSpeed(), 0.001f)
        assertEquals(false, settings.autoplay())
        assertEquals(true, settings.fillScreen())

        val vFavs = VideoFavoriteStore(context).entries.value
        assertEquals(1, vFavs.size)
        assertEquals("lz-9", vFavs.single().videoId)

        val vHist = HistoryStore(context).recent()
        assertEquals(1, vHist.size)
        assertEquals(42_000L, vHist.single().positionMs)

        assertEquals(setOf("ci-001"), LiteratureStore(context).favorites.value)

        val lists = ListHistoryStore(context).recent()
        assertEquals(1, lists.size)
        assertEquals(VideoListOptions.Sort.WEEKLY_VIEWS, lists.single().query.sort)
        assertEquals(VideoListOptions.Filter.INDIVIDUAL, lists.single().query.filter)
        assertTrue(lists.single().pinned)

        assertEquals(listOf("space"), SearchHistoryStore(context, "missu:search-history").recent())
        assertEquals(listOf("shadow"), SearchHistoryStore(context, "missu:novel-search-history").recent())

        val usage = UsageStatsStore(context).days.value
        assertEquals(1, usage.size)
        assertEquals(UsageCategory.NOVELS, usage.single().category)
        assertEquals(300_000L, usage.single().durationMillis)
    }

    @Test
    fun `fallback merge is idempotent takes max usage and rejects invalid schema`() = runTest {
        val bridge = AndroidBackupBridge(context)
        val today = LocalDate.now().toString()

        val local = buildJsonObject {
            put("schemaVersion", 1)
            put("exportedAt", 1_000L)
            put("device", "android")
            put("settings", buildJsonObject { put("startupTab", "HOME"); put("updatedAt", 1_000L) })
            put("videoFavorites", JsonArray(emptyList()))
            put("videoHistory", JsonArray(emptyList()))
            put("comicFavorites", JsonArray(emptyList()))
            put("comicHistory", JsonArray(emptyList()))
            put("novelFavorites", JsonArray(emptyList()))
            put("novelHistory", JsonArray(emptyList()))
            put("literatureFavorites", buildJsonArray { add(JsonPrimitive("poem-a")) })
            put("literatureHistory", JsonArray(emptyList()))
            put("listHistory", JsonArray(emptyList()))
            put("searchHistory", buildJsonObject { put("video", buildJsonArray { add(JsonPrimitive("alpha")) }) })
            put("usageByDay", buildJsonObject { put(today, buildJsonObject { put("VIDEOS", 60_000L) }) })
        }
        val remote = buildJsonObject {
            put("schemaVersion", 1)
            put("exportedAt", 2_000L)
            put("device", "windows")
            put("settings", buildJsonObject { put("startupTab", "EXPLORE"); put("updatedAt", 2_000L) })
            put("videoFavorites", JsonArray(emptyList()))
            put("videoHistory", JsonArray(emptyList()))
            put("comicFavorites", JsonArray(emptyList()))
            put("comicHistory", JsonArray(emptyList()))
            put("novelFavorites", JsonArray(emptyList()))
            put("novelHistory", JsonArray(emptyList()))
            put("literatureFavorites", buildJsonArray { add(JsonPrimitive("poem-b")) })
            put("literatureHistory", JsonArray(emptyList()))
            put("listHistory", JsonArray(emptyList()))
            put(
                "searchHistory",
                buildJsonObject {
                    put("video", buildJsonArray { add(JsonPrimitive("BETA")); add(JsonPrimitive("ALPHA")) })
                },
            )
            put(
                "usageByDay",
                buildJsonObject {
                    put(today, buildJsonObject { put("VIDEOS", 120_000L); put("COMICS", 30_000L) })
                },
            )
        }

        val first = bridge.mergeLocallyOrViaGo(local, remote, goCoreManager = null)
        assertTrue(first.changedCount > 0)
        assertEquals("EXPLORE", first.merged["settings"]!!.jsonObject["startupTab"]!!.jsonPrimitive.content)
        val mergedUsage = first.merged["usageByDay"]!!.jsonObject[today]!!.jsonObject
        assertEquals(120_000L, mergedUsage["VIDEOS"]!!.jsonPrimitive.long)
        assertEquals(30_000L, mergedUsage["COMICS"]!!.jsonPrimitive.long)
        assertEquals(
            listOf("BETA", "ALPHA"),
            first.merged["searchHistory"]!!.jsonObject["video"]!!.jsonArray.map { it.jsonPrimitive.content },
        )

        // 幂等性验证：再合并一次相同远端快照，changedCount 必须为 0
        val second = bridge.mergeLocallyOrViaGo(first.merged, remote, goCoreManager = null)
        assertEquals(0, second.changedCount)

        // 非法 schemaVersion 必须拒绝
        var rejected = false
        try {
            AndroidBackupBridge.parseAndValidate("""{"schemaVersion": 99}""")
        } catch (_: InvalidBackupException) {
            rejected = true
        }
        assertTrue("unsupported schemaVersion must throw InvalidBackupException", rejected)
    }
}
