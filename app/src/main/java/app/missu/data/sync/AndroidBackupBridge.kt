package app.missu.data.sync

import android.content.Context
import androidx.core.content.edit
import app.missu.data.api.SourceConfig
import app.missu.data.api.VideoListOptions
import app.missu.data.comic.ComicSource
import app.missu.data.go.GoCoreManager
import app.missu.data.literature.LiteraryKind
import app.missu.data.novel.NovelSource
import app.missu.data.store.AppLanguage
import app.missu.data.store.ColorSource
import app.missu.data.store.ComicFavoriteStore
import app.missu.data.store.ComicHistoryStore
import app.missu.data.store.HistoryStore
import app.missu.data.store.ListHistoryStore
import app.missu.data.store.LiteratureHistoryStore
import app.missu.data.store.LiteratureStore
import app.missu.data.store.NovelFavoriteStore
import app.missu.data.store.NovelHistoryStore
import app.missu.data.store.SearchHistoryStore
import app.missu.data.store.SettingsStore
import app.missu.data.store.StartupTab
import app.missu.data.store.ThemeMode
import app.missu.data.store.UsageCategory
import app.missu.data.store.UsageStatsStore
import app.missu.data.store.VideoFavoriteStore
import app.missu.data.video.VideoSource
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import org.json.JSONArray
import org.json.JSONObject
import java.time.LocalDate
import kotlin.math.roundToLong

/** 导入或同步的备份快照格式损坏、缺失必填版本号或版本不受支持时抛出。 */
class InvalidBackupException(message: String, cause: Throwable? = null) : IllegalArgumentException(message, cause)

data class BackupMergeResult(
    val merged: JsonObject,
    val changedCount: Int,
)

/**
 * Android 端统一备份与跨端同步桥接层。
 *
 * 严格对齐 `core-go/pkg/syncdata.BackupSnapshot`（`schemaVersion = 1`）：
 * - 导出：读取现有 Android `SharedPreferences` 存储生成标准快照，明确排除 `pureBlack`、站点凭据与 Cookie；
 * - 合并：优先调用本地 Go 核心 `POST /api/sync/merge`，在单测等无原生库环境下回退到同构纯 Kotlin 合并实现；
 * - 回写：原子更新全部本地存储并保留本机 `pureBlack`，通过回调触发界面即时刷新。
 */
class AndroidBackupBridge(context: Context) {

    private val appContext = context.applicationContext

    /** 从现有 Android SharedPreferences 存储导出完整 `schemaVersion = 1` 快照。 */
    fun exportSnapshot(exportedAt: Long = System.currentTimeMillis()): JsonObject {
        val settings = SettingsStore(appContext)
        val videoFavorites = VideoFavoriteStore(appContext).entries.value
        val videoHistory = HistoryStore(appContext).recent(MAX_VIDEO_HISTORY)
        val comicFavorites = ComicFavoriteStore(appContext).entries.value
        val comicHistory = ComicHistoryStore(appContext).entries.value
        val novelFavorites = NovelFavoriteStore(appContext).entries.value
        val novelHistory = NovelHistoryStore(appContext).entries.value
        val literatureFavorites = LiteratureStore(appContext).favorites.value.sorted()
        val literatureFavoriteTimes = SyncMetaStore.loadLiteratureFavoriteTimes(appContext)
        val literatureHistory = LiteratureHistoryStore(appContext).entries.value
        val listHistory = ListHistoryStore(appContext).recent()
        val videoSearch = SearchHistoryStore(appContext, PREFS_VIDEO_SEARCH).recent()
        val comicSearch = SearchHistoryStore(appContext, PREFS_COMIC_SEARCH).recent()
        val novelSearch = SearchHistoryStore(appContext, PREFS_NOVEL_SEARCH).recent()
        val usageDays = UsageStatsStore(appContext).days.value
        val tombstones = loadTombstones()

        val deviceId = SyncMetaStore.getOrCreateDeviceId(appContext, DEVICE_ANDROID)
        val localUsageTotal = buildUsageMapFromDays(usageDays)
        val usageByDevice = computeLocalUsageByDevice(appContext, deviceId, localUsageTotal)
        val usageByDay = aggregateUsageByDevice(usageByDevice, localUsageTotal)

        return buildJsonObject {
            put("schemaVersion", CURRENT_SCHEMA_VERSION)
            put("exportedAt", exportedAt)
            put("device", DEVICE_ANDROID)
            put("deviceId", deviceId)
            put(
                "settings",
                buildJsonObject {
                    put("appLanguage", settings.appLanguage().name)
                    put("themeMode", settings.themeMode().name)
                    put("colorSource", settings.colorSource().name)
                    put("startupTab", settings.startupTab().name)
                    put("singleColumnVideos", settings.singleColumnVideos())
                    put("comicColumns", settings.comicColumns())
                    put("novelColumns", settings.novelColumns())
                    put("continuousReminderEnabled", settings.continuousReminderEnabled())
                    put("continuousReminderMinutes", settings.continuousReminderMinutes())
                    put("playbackSpeed", roundPlaybackSpeed(settings.playbackSpeed().toDouble()))
                    put("autoplay", settings.autoplay())
                    put("fillScreen", settings.fillScreen())
                    put("updatedAt", settings.settingsUpdatedAt())
                },
            )
            put(
                "videoFavorites",
                buildJsonArray {
                    videoFavorites.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("source", entry.source.id)
                                put("videoId", entry.videoId)
                                put("title", entry.title)
                                entry.coverUrl?.takeIf { it.isNotEmpty() }?.let { put("coverUrl", it) }
                                entry.coverReferer?.takeIf { it.isNotEmpty() }?.let { put("coverReferer", it) }
                                entry.duration?.takeIf { it.isNotEmpty() }?.let { put("duration", it) }
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "videoHistory",
                buildJsonArray {
                    videoHistory.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("id", entry.id)
                                put("sourceId", entry.sourceId.ifBlank { VideoSource.MISSAV.id })
                                put("title", entry.title)
                                entry.thumbnailUrl?.takeIf { it.isNotEmpty() }?.let { put("thumbnailUrl", it) }
                                entry.duration?.takeIf { it.isNotEmpty() }?.let { put("duration", it) }
                                put("positionMs", entry.positionMs)
                                entry.episodeId?.takeIf { it.isNotEmpty() }?.let { put("episodeId", it) }
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "comicFavorites",
                buildJsonArray {
                    comicFavorites.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("source", entry.source.id)
                                put("mangaId", entry.mangaId)
                                put("title", entry.title)
                                entry.cover?.url?.takeIf { it.isNotEmpty() }?.let { put("coverUrl", it) }
                                entry.cover?.referer?.takeIf { it.isNotEmpty() }?.let { put("coverReferer", it) }
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "comicHistory",
                buildJsonArray {
                    comicHistory.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("source", entry.source.id)
                                put("mangaId", entry.mangaId)
                                put("title", entry.title)
                                entry.cover?.url?.takeIf { it.isNotEmpty() }?.let { put("coverUrl", it) }
                                entry.cover?.referer?.takeIf { it.isNotEmpty() }?.let { put("coverReferer", it) }
                                put("chapterId", entry.chapterId)
                                put("chapterTitle", entry.chapterTitle)
                                put("page", entry.page.coerceAtLeast(0))
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "novelFavorites",
                buildJsonArray {
                    novelFavorites.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("source", entry.source.id)
                                put("novelId", entry.novelId)
                                put("title", entry.title)
                                entry.cover?.url?.takeIf { it.isNotEmpty() }?.let { put("coverUrl", it) }
                                entry.cover?.referer?.takeIf { it.isNotEmpty() }?.let { put("coverReferer", it) }
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "novelHistory",
                buildJsonArray {
                    novelHistory.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("source", entry.source.id)
                                put("novelId", entry.novelId)
                                put("title", entry.title)
                                entry.cover?.url?.takeIf { it.isNotEmpty() }?.let { put("coverUrl", it) }
                                entry.cover?.referer?.takeIf { it.isNotEmpty() }?.let { put("coverReferer", it) }
                                put("chapterId", entry.chapterId)
                                put("chapterTitle", entry.chapterTitle)
                                put("paragraph", entry.paragraph.coerceAtLeast(0))
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "literatureFavorites",
                buildJsonArray {
                    literatureFavorites.forEach { id -> add(JsonPrimitive(id)) }
                },
            )
            put(
                "literatureHistory",
                buildJsonArray {
                    literatureHistory.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("id", entry.id)
                                put("title", entry.title)
                                put("author", entry.author)
                                put("kind", entry.kind.name)
                                put("updatedAt", entry.updatedAt)
                            },
                        )
                    }
                },
            )
            put(
                "listHistory",
                buildJsonArray {
                    listHistory.forEach { entry ->
                        add(
                            buildJsonObject {
                                put("title", entry.title)
                                put(
                                    "query",
                                    buildJsonObject {
                                        put("path", entry.query.path)
                                        entry.query.sort?.value?.let { put("sort", it) }
                                        entry.query.filter?.value?.let { put("filter", it) }
                                    },
                                )
                                put("updatedAt", entry.updatedAt)
                                put("pinned", entry.pinned)
                            },
                        )
                    }
                },
            )
            put(
                "searchHistory",
                buildJsonObject {
                    if (videoSearch.isNotEmpty()) {
                        put(SEARCH_NS_VIDEO, buildJsonArray { videoSearch.forEach { add(JsonPrimitive(it)) } })
                    }
                    if (comicSearch.isNotEmpty()) {
                        put(SEARCH_NS_COMIC, buildJsonArray { comicSearch.forEach { add(JsonPrimitive(it)) } })
                    }
                    if (novelSearch.isNotEmpty()) {
                        put(SEARCH_NS_NOVEL, buildJsonArray { novelSearch.forEach { add(JsonPrimitive(it)) } })
                    }
                },
            )
            put(
                "usageByDay",
                buildJsonObject {
                    usageByDay.forEach { (date, cats) ->
                        put(
                            date,
                            buildJsonObject {
                                cats.forEach { (cat, ms) -> put(cat, ms) }
                            },
                        )
                    }
                },
            )
            if (literatureFavoriteTimes.isNotEmpty()) {
                put(
                    "literatureFavoriteTimes",
                    buildJsonObject {
                        literatureFavoriteTimes.entries.sortedBy { it.key }.forEach { (id, ts) ->
                            if (id.isNotBlank() && ts > 0L) put(id, ts)
                        }
                    },
                )
            }
            if (usageByDevice.isNotEmpty()) {
                put(
                    "usageByDevice",
                    encodeUsageByDevice(usageByDevice),
                )
            }
            if (tombstones.isNotEmpty()) {
                put(
                    "tombstones",
                    buildJsonObject {
                        tombstones.entries.sortedBy { it.key }.forEach { (k, ts) -> put(k, ts) }
                    },
                )
            }
        }
    }

    /**
     * 将合并后的快照按指定同步范围回写到 Android SharedPreferences 存储中。
     * 明确保留本机专属的 `pureBlack` 与列数密度，关闭的同步项绝不覆盖本地数据。
     */
    fun applyMergedSnapshot(
        json: JsonObject,
        scope: SyncScope = SyncScope(),
        onSettingsUpdated: (() -> Unit)? = null,
    ) {
        validateSnapshot(json)

        if (scope.preferences) {
            json.objOrNull("settings")?.let { settingsObj ->
                val settingsStore = SettingsStore(appContext)
                val remoteUpdatedAt = settingsObj.long("updatedAt", 0L).coerceAtLeast(0L)
                val localUpdatedAt = settingsStore.settingsUpdatedAt()
                if (remoteUpdatedAt > 0L || localUpdatedAt == 0L) {
                    // NOTE: 屏幕列数密度（singleColumnVideos / comicColumns / novelColumns）与 pureBlack 均属本机偏好，不跨端覆盖。
                    val localPureBlack = settingsStore.pureBlack()
                    settingsStore.setAppLanguage(AppLanguage.fromKey(settingsObj.str("appLanguage")))
                    settingsStore.setThemeMode(ThemeMode.fromKey(settingsObj.str("themeMode")))
                    settingsStore.setColorSource(ColorSource.fromKey(settingsObj.str("colorSource")) ?: ColorSource.BRAND)
                    settingsStore.setStartupTab(StartupTab.fromKey(settingsObj.str("startupTab").uppercase()))
                    settingsStore.setContinuousReminderEnabled(settingsObj.bool("continuousReminderEnabled", false))
                    settingsStore.setContinuousReminderMinutes(settingsObj.int("continuousReminderMinutes", 25))
                    val speed = roundPlaybackSpeed(settingsObj.double("playbackSpeed", 1.0)).toFloat()
                    settingsStore.setPlaybackSpeed(speed)
                    settingsStore.setAutoplay(settingsObj.bool("autoplay", true))
                    settingsStore.setFillScreen(settingsObj.bool("fillScreen", false))
                    settingsStore.setPureBlack(localPureBlack)
                    settingsStore.setSettingsUpdatedAt(remoteUpdatedAt)
                }
            }
        }

        if (scope.library) {
            writeVideoFavorites(json.arr("videoFavorites"))
            writeVideoHistory(json.arr("videoHistory"))
            writeComicFavorites(json.arr("comicFavorites"))
            writeComicHistory(json.arr("comicHistory"))
            writeNovelFavorites(json.arr("novelFavorites"))
            writeNovelHistory(json.arr("novelHistory"))
            writeLiteratureFavorites(json.arr("literatureFavorites"))
            SyncMetaStore.saveLiteratureFavoriteTimes(appContext, parseTombstones(json.objOrNull("literatureFavoriteTimes")))
            writeLiteratureHistory(json.arr("literatureHistory"))
            writeListHistory(json.arr("listHistory"))
            writeSearchHistory(json.objOrNull("searchHistory"))
            saveTombstones(parseTombstones(json.objOrNull("tombstones")))
        }

        if (scope.usage) {
            val mergedByDev = parseUsageByDevice(json.objOrNull("usageByDevice"))
            SyncMetaStore.saveUsageByDevice(appContext, mergedByDev)
            writeUsageByDay(json.objOrNull("usageByDay"))
        }

        onSettingsUpdated?.invoke()
    }

    /**
     * 合并本地与远端快照：优先委托 Go 核心 `/api/sync/merge`；在未加载原生库的 JVM/Robolectric
     * 环境下自动降级为同构纯 Kotlin 合并实现。
     */
    suspend fun mergeLocallyOrViaGo(
        localJson: JsonObject,
        remoteJson: JsonObject,
        goCoreManager: GoCoreManager? = null,
    ): BackupMergeResult {
        validateSnapshot(localJson)
        validateSnapshot(remoteJson)

        if (goCoreManager != null) {
            try {
                val resp = goCoreManager.postJson(
                    pathSegments = listOf("api", "sync", "merge"),
                    body = buildJsonObject {
                        put("local", localJson)
                        put("remote", remoteJson)
                    },
                ) as? JsonObject
                val mergedObj = resp?.objOrNull("merged")
                if (mergedObj != null) {
                    val changedCount = resp.int("changedCount", 0)
                    return BackupMergeResult(merged = mergedObj, changedCount = changedCount)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: IllegalArgumentException) {
                throw InvalidBackupException(error.message ?: "Invalid backup snapshot", error)
            } catch (_: LinkageError) {
                // NOTE: JVM / Robolectric 单测未加载 libmissucore.so，回退纯 Kotlin 合并。
            } catch (_: Throwable) {
                // NOTE: Go 核心不可用时降级纯 Kotlin 合并，保证离线导入仍可用。
            }
        }

        return mergeSnapshotsFallback(localJson, remoteJson)
    }

    private fun writeVideoFavorites(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_VIDEO_FAVORITES).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val source = VideoSource.fromId(obj.str("source")) ?: return@forEach
            val videoId = obj.str("videoId").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("source", source.id)
                    put("videoId", videoId)
                    put("title", obj.str("title"))
                    put("coverUrl", obj.str("coverUrl"))
                    put("coverReferer", obj.str("coverReferer"))
                    put("duration", obj.str("duration"))
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_VIDEO_FAVORITES, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeVideoHistory(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_VIDEO_HISTORY).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val id = obj.str("id").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("id", id)
                    put("title", obj.str("title"))
                    put("thumbnailUrl", obj.str("thumbnailUrl"))
                    put("duration", obj.str("duration"))
                    put("positionMs", obj.long("positionMs", 0L))
                    put("updatedAt", obj.long("updatedAt", 0L))
                    put("sourceId", obj.str("sourceId").ifBlank { VideoSource.MISSAV.id })
                    put("episodeId", obj.str("episodeId"))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_VIDEO_HISTORY, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeComicFavorites(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_COMIC_FAVORITES).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val source = ComicSource.fromIdOrNull(obj.str("source")) ?: return@forEach
            val mangaId = obj.str("mangaId").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("source", source.id)
                    put("mangaId", mangaId)
                    put("title", obj.str("title"))
                    put("coverUrl", obj.str("coverUrl"))
                    put("coverReferer", obj.str("coverReferer"))
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_COMIC_FAVORITES, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeComicHistory(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_COMIC_HISTORY).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val source = ComicSource.fromIdOrNull(obj.str("source")) ?: return@forEach
            val mangaId = obj.str("mangaId").ifBlank { return@forEach }
            val chapterId = obj.str("chapterId").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("source", source.id)
                    put("mangaId", mangaId)
                    put("title", obj.str("title"))
                    put("coverUrl", obj.str("coverUrl"))
                    put("coverReferer", obj.str("coverReferer"))
                    put("chapterId", chapterId)
                    put("chapterTitle", obj.str("chapterTitle"))
                    put("page", obj.int("page", 0).coerceAtLeast(0))
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_COMIC_HISTORY, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeNovelFavorites(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_NOVEL_FAVORITES).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val source = NovelSource.fromIdOrNull(obj.str("source")) ?: return@forEach
            val novelId = obj.str("novelId").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("source", source.id)
                    put("novelId", novelId)
                    put("title", obj.str("title"))
                    put("coverUrl", obj.str("coverUrl"))
                    put("coverReferer", obj.str("coverReferer"))
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_NOVEL_FAVORITES, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeNovelHistory(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_NOVEL_HISTORY).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val source = NovelSource.fromIdOrNull(obj.str("source")) ?: return@forEach
            val novelId = obj.str("novelId").ifBlank { return@forEach }
            val chapterId = obj.str("chapterId").ifBlank { return@forEach }
            out.put(
                JSONObject().apply {
                    put("source", source.id)
                    put("novelId", novelId)
                    put("title", obj.str("title"))
                    put("coverUrl", obj.str("coverUrl"))
                    put("coverReferer", obj.str("coverReferer"))
                    put("chapterId", chapterId)
                    put("chapterTitle", obj.str("chapterTitle"))
                    put("paragraph", obj.int("paragraph", 0).coerceAtLeast(0))
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_NOVEL_HISTORY, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeLiteratureFavorites(array: JsonArray) {
        val ids = array.mapNotNull { (it as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf(String::isNotEmpty) }.toSet()
        appContext.getSharedPreferences(PREFS_LITERATURE, Context.MODE_PRIVATE)
            .edit { putStringSet("favorites", ids) }
    }

    private fun writeLiteratureHistory(array: JsonArray) {
        val out = JSONArray()
        array.take(MAX_LITERATURE_HISTORY).forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val id = obj.str("id").ifBlank { return@forEach }
            val kind = runCatching { LiteraryKind.valueOf(obj.str("kind")) }.getOrDefault(LiteraryKind.POEM)
            out.put(
                JSONObject().apply {
                    put("id", id)
                    put("title", obj.str("title"))
                    put("author", obj.str("author"))
                    put("kind", kind.name)
                    put("updatedAt", obj.long("updatedAt", 0L))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_LITERATURE_HISTORY, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeListHistory(array: JsonArray) {
        val out = JSONArray()
        array.forEach { el ->
            val obj = el as? JsonObject ?: return@forEach
            val title = obj.str("title").ifBlank { return@forEach }
            val queryObj = obj.objOrNull("query") ?: return@forEach
            val path = queryObj.str("path").ifBlank { return@forEach }
            val rawSort = queryObj.str("sort").ifBlank { null }
            val rawFilter = queryObj.str("filter").ifBlank { null }
            val sort = VideoListOptions.Sort.fromValue(rawSort) ?: VideoListOptions.Sort.fromKey(rawSort)
            val filter = VideoListOptions.Filter.fromValue(rawFilter) ?: VideoListOptions.Filter.fromKey(rawFilter)
            out.put(
                JSONObject().apply {
                    put("title", title)
                    put("path", path)
                    put("sort", sort?.name.orEmpty())
                    put("filter", filter?.name.orEmpty())
                    put("updatedAt", obj.long("updatedAt", 0L))
                    put("pinned", obj.bool("pinned", false))
                },
            )
        }
        appContext.getSharedPreferences(PREFS_LIST_HISTORY, Context.MODE_PRIVATE)
            .edit { putString("entries", out.toString()) }
    }

    private fun writeSearchHistory(obj: JsonObject?) {
        writeSearchNamespace(PREFS_VIDEO_SEARCH, obj?.arr(SEARCH_NS_VIDEO))
        writeSearchNamespace(PREFS_COMIC_SEARCH, obj?.arr(SEARCH_NS_COMIC))
        writeSearchNamespace(PREFS_NOVEL_SEARCH, obj?.arr(SEARCH_NS_NOVEL))
    }

    private fun writeSearchNamespace(prefsName: String, array: JsonArray?) {
        val keywords = array.orEmpty()
            .mapNotNull { (it as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf(String::isNotEmpty) }
            .distinctBy { it.lowercase() }
            .take(MAX_SEARCH_HISTORY)
        val out = JSONArray()
        keywords.forEach { out.put(it) }
        appContext.getSharedPreferences(prefsName, Context.MODE_PRIVATE).edit {
            if (keywords.isEmpty()) remove("keywords") else putString("keywords", out.toString())
        }
    }

    private fun writeUsageByDay(usageObj: JsonObject?) {
        val trimmed = trimUsageToRetainedWindow(parseUsageMap(usageObj))
        val prefs = appContext.getSharedPreferences(PREFS_USAGE_STATS, Context.MODE_PRIVATE)
        prefs.edit {
            prefs.all.keys.filter { it.startsWith(USAGE_DAY_PREFIX) }.forEach(::remove)
            trimmed.forEach { (date, cats) ->
                cats.forEach { (cat, ms) ->
                    if (ms > 0L) putLong("$USAGE_DAY_PREFIX$date.$cat", ms)
                }
            }
        }
    }

    private fun loadTombstones(): Map<String, Long> = SyncMetaStore.loadTombstones(appContext)

    private fun saveTombstones(tombstones: Map<String, Long>) = SyncMetaStore.saveTombstones(appContext, tombstones)

    companion object {
        const val CURRENT_SCHEMA_VERSION = 1
        private const val DEVICE_ANDROID = "android"

        private const val PREFS_VIDEO_FAVORITES = "missu:video-favorites"
        private const val PREFS_VIDEO_HISTORY = "missu:history"
        private const val PREFS_COMIC_FAVORITES = "missu:comic-favorites"
        private const val PREFS_COMIC_HISTORY = "missu:comic-history"
        private const val PREFS_NOVEL_FAVORITES = "missu:novel-favorites"
        private const val PREFS_NOVEL_HISTORY = "missu:novel-history"
        private const val PREFS_LITERATURE = "literature"
        private const val PREFS_LITERATURE_HISTORY = "missu:literature-history"
        private const val PREFS_LIST_HISTORY = "missu:list-history"
        private const val PREFS_VIDEO_SEARCH = "missu:search-history"
        private const val PREFS_COMIC_SEARCH = "missu:comic-search-history"
        private const val PREFS_NOVEL_SEARCH = "missu:novel-search-history"
        private const val PREFS_USAGE_STATS = "missu:usage-stats"
        private const val PREFS_SYNC_META = "missu:sync-meta"
        private const val KEY_TOMBSTONES = "tombstones"
        private const val USAGE_DAY_PREFIX = "day."

        private const val SEARCH_NS_VIDEO = "video"
        private const val SEARCH_NS_COMIC = "comic"
        private const val SEARCH_NS_NOVEL = "novel"

        private const val MAX_VIDEO_HISTORY = 200
        private const val MAX_VIDEO_FAVORITES = 500
        private const val MAX_COMIC_FAVORITES = 500
        private const val MAX_COMIC_HISTORY = 200
        private const val MAX_NOVEL_FAVORITES = 500
        private const val MAX_NOVEL_HISTORY = 200
        private const val MAX_LITERATURE_HISTORY = 200
        private const val MAX_UNPINNED_LIST_HISTORY = 20
        private const val MAX_SEARCH_HISTORY = 20
        private const val USAGE_RETAINED_DAYS = 90L

        private val prettyJson = Json { prettyPrint = true }

        /** 将快照格式化为便于人工检查和跨端交换的 UTF-8 JSON 文本。 */
        fun encodePretty(snapshot: JsonObject): String = prettyJson.encodeToString(JsonObject.serializer(), snapshot)

        /** 解析并校验外部导入的 JSON 字符串，版本不受支持或损坏时抛出 [InvalidBackupException]。 */
        fun parseAndValidate(rawJson: String): JsonObject {
            val trimmed = rawJson.trim()
            if (trimmed.isEmpty()) throw InvalidBackupException("Empty backup JSON")
            val element = try {
                Json.parseToJsonElement(trimmed)
            } catch (error: Exception) {
                throw InvalidBackupException("Malformed backup JSON", error)
            }
            val obj = element as? JsonObject ?: throw InvalidBackupException("Backup root must be a JSON object")
            validateSnapshot(obj)
            return obj
        }

        fun validateSnapshot(snapshot: JsonObject) {
            val version = snapshot.int("schemaVersion", 0)
            if (version < 1 || version > CURRENT_SCHEMA_VERSION) {
                throw InvalidBackupException("Unsupported backup schemaVersion: $version")
            }
        }

        /** 统计快照中的有效记录总数，口径与 Go `syncdata.CountRecords` 保持完全一致。 */
        fun countRecords(snapshot: JsonObject): Int {
            var total = snapshot.arr("videoFavorites").size +
                snapshot.arr("videoHistory").size +
                snapshot.arr("comicFavorites").size +
                snapshot.arr("comicHistory").size +
                snapshot.arr("novelFavorites").size +
                snapshot.arr("novelHistory").size +
                snapshot.arr("literatureFavorites").size +
                snapshot.arr("literatureHistory").size +
                snapshot.arr("listHistory").size

            snapshot.objOrNull("searchHistory")?.values?.forEach { el ->
                total += (el as? JsonArray)?.size ?: 0
            }
            snapshot.objOrNull("usageByDay")?.values?.forEach { dayEl ->
                val dayObj = dayEl as? JsonObject ?: return@forEach
                dayObj.values.forEach { msEl ->
                    val ms = (msEl as? JsonPrimitive)?.longOrNull ?: 0L
                    if (ms > 0L) total++
                }
            }
            return total
        }

        /** 纯 Kotlin 确定性幂等合并（与 `core-go/pkg/syncdata/merge.go` 保持同构）。 */
        internal fun mergeSnapshotsFallback(local: JsonObject, remote: JsonObject): BackupMergeResult {
            val tombstones = mergeTombstones(
                parseTombstones(local.objOrNull("tombstones")),
                parseTombstones(remote.objOrNull("tombstones")),
            )

            val localExportedAt = local.long("exportedAt", 0L)
            val remoteExportedAt = remote.long("exportedAt", 0L)
            val exportedAt = maxOf(localExportedAt, remoteExportedAt)
            val device = local.str("device").trim().ifEmpty { remote.str("device").trim() }

            val (settings, settingsChanged) = mergeSettings(local.objOrNull("settings"), remote.objOrNull("settings"))
            val (videoFavorites, vFavChanged) = mergeKeyedEntries(
                local = local.arr("videoFavorites"),
                remote = remote.arr("videoFavorites"),
                tombstones = tombstones,
                limit = MAX_VIDEO_FAVORITES,
                keyOf = { o ->
                    val s = o.str("source")
                    val id = o.str("videoId")
                    if (s.isEmpty() || id.isEmpty()) null else "$s\u0000$id"
                },
                tombstoneKeyOf = { o -> "vfav:${o.str("source")}:${o.str("videoId")}" },
            )
            val (videoHistory, vHistChanged) = mergeKeyedEntries(
                local = local.arr("videoHistory"),
                remote = remote.arr("videoHistory"),
                tombstones = tombstones,
                limit = MAX_VIDEO_HISTORY,
                normalize = { o ->
                    if (o.str("sourceId").isEmpty()) {
                        JsonObject(o + ("sourceId" to JsonPrimitive(VideoSource.MISSAV.id)))
                    } else {
                        o
                    }
                },
                keyOf = { o ->
                    val id = o.str("id")
                    if (id.isEmpty()) null else "${o.str("sourceId").ifEmpty { VideoSource.MISSAV.id }}\u0000$id"
                },
                tombstoneKeyOf = { o ->
                    "vhist:${o.str("sourceId").ifEmpty { VideoSource.MISSAV.id }}:${o.str("id")}"
                },
            )
            val (comicFavorites, cFavChanged) = mergeKeyedEntries(
                local = local.arr("comicFavorites"),
                remote = remote.arr("comicFavorites"),
                tombstones = tombstones,
                limit = MAX_COMIC_FAVORITES,
                keyOf = { o ->
                    val s = o.str("source")
                    val id = o.str("mangaId")
                    if (s.isEmpty() || id.isEmpty()) null else "$s\u0000$id"
                },
                tombstoneKeyOf = { o -> "cfav:${o.str("source")}:${o.str("mangaId")}" },
            )
            val (comicHistory, cHistChanged) = mergeKeyedEntries(
                local = local.arr("comicHistory"),
                remote = remote.arr("comicHistory"),
                tombstones = tombstones,
                limit = MAX_COMIC_HISTORY,
                keyOf = { o ->
                    val s = o.str("source")
                    val id = o.str("mangaId")
                    if (s.isEmpty() || id.isEmpty()) null else "$s\u0000$id"
                },
                tombstoneKeyOf = { o -> "chist:${o.str("source")}:${o.str("mangaId")}" },
            )
            val (novelFavorites, nFavChanged) = mergeKeyedEntries(
                local = local.arr("novelFavorites"),
                remote = remote.arr("novelFavorites"),
                tombstones = tombstones,
                limit = MAX_NOVEL_FAVORITES,
                keyOf = { o ->
                    val s = o.str("source")
                    val id = o.str("novelId")
                    if (s.isEmpty() || id.isEmpty()) null else "$s\u0000$id"
                },
                tombstoneKeyOf = { o -> "nfav:${o.str("source")}:${o.str("novelId")}" },
            )
            val (novelHistory, nHistChanged) = mergeKeyedEntries(
                local = local.arr("novelHistory"),
                remote = remote.arr("novelHistory"),
                tombstones = tombstones,
                limit = MAX_NOVEL_HISTORY,
                keyOf = { o ->
                    val s = o.str("source")
                    val id = o.str("novelId")
                    if (s.isEmpty() || id.isEmpty()) null else "$s\u0000$id"
                },
                tombstoneKeyOf = { o -> "nhist:${o.str("source")}:${o.str("novelId")}" },
            )
            val (litFavorites, litFavTimes, lFavChanged) = mergeLiteratureFavorites(
                local.arr("literatureFavorites"),
                parseTombstones(local.objOrNull("literatureFavoriteTimes")),
                remote.arr("literatureFavorites"),
                parseTombstones(remote.objOrNull("literatureFavoriteTimes")),
                tombstones,
            )
            val (litHistory, lHistChanged) = mergeKeyedEntries(
                local = local.arr("literatureHistory"),
                remote = remote.arr("literatureHistory"),
                tombstones = tombstones,
                limit = MAX_LITERATURE_HISTORY,
                keyOf = { o -> o.str("id").ifEmpty { null } },
                tombstoneKeyOf = { o -> "lhist:${o.str("id")}" },
            )
            val (listHistory, listChanged) = mergeListHistory(
                local.arr("listHistory"),
                remote.arr("listHistory"),
                tombstones,
            )
            val (searchHistory, searchChanged) = mergeSearchHistory(
                local.objOrNull("searchHistory"),
                remote.objOrNull("searchHistory"),
                remoteNewer = remoteExportedAt > localExportedAt,
            )
            val (usageByDevice, usageByDay, usageChanged) = mergeUsage(
                parseUsageByDevice(local.objOrNull("usageByDevice")),
                parseUsageByDevice(remote.objOrNull("usageByDevice")),
                parseUsageMap(local.objOrNull("usageByDay")),
                parseUsageMap(remote.objOrNull("usageByDay")),
            )

            val changedTotal = settingsChanged + vFavChanged + vHistChanged + cFavChanged + cHistChanged +
                nFavChanged + nHistChanged + lFavChanged + lHistChanged + listChanged + searchChanged + usageChanged

            val deviceId = local.str("deviceId").trim().ifEmpty { remote.str("deviceId").trim() }
            val merged = buildJsonObject {
                put("schemaVersion", CURRENT_SCHEMA_VERSION)
                put("exportedAt", exportedAt)
                if (device.isNotEmpty()) put("device", device)
                if (deviceId.isNotEmpty()) put("deviceId", deviceId)
                if (settings != null) put("settings", settings)
                put("videoFavorites", videoFavorites)
                put("videoHistory", videoHistory)
                put("comicFavorites", comicFavorites)
                put("comicHistory", comicHistory)
                put("novelFavorites", novelFavorites)
                put("novelHistory", novelHistory)
                put("literatureFavorites", litFavorites)
                if (litFavTimes.isNotEmpty()) {
                    put(
                        "literatureFavoriteTimes",
                        buildJsonObject {
                            litFavTimes.entries.sortedBy { it.key }.forEach { (k, ts) -> put(k, ts) }
                        },
                    )
                }
                put("literatureHistory", litHistory)
                put("listHistory", listHistory)
                put("searchHistory", searchHistory)
                put(
                    "usageByDay",
                    buildJsonObject {
                        usageByDay.forEach { (date, cats) ->
                            put(date, buildJsonObject { cats.forEach { (c, ms) -> put(c, ms) } })
                        }
                    },
                )
                if (usageByDevice.isNotEmpty()) {
                    put("usageByDevice", encodeUsageByDevice(usageByDevice))
                }
                if (tombstones.isNotEmpty()) {
                    put(
                        "tombstones",
                        buildJsonObject {
                            tombstones.entries.sortedBy { it.key }.forEach { (k, ts) -> put(k, ts) }
                        },
                    )
                }
            }
            return BackupMergeResult(merged = merged, changedCount = changedTotal)
        }

        private fun roundPlaybackSpeed(speed: Double): Double {
            if (speed <= 0.0 || speed.isNaN() || speed.isInfinite()) return 1.0
            return (speed * 100.0).roundToLong() / 100.0
        }

        private fun mergeTombstones(a: Map<String, Long>, b: Map<String, Long>): Map<String, Long> {
            val out = LinkedHashMap<String, Long>()
            a.forEach { (k, ts) -> if (k.isNotEmpty() && ts > 0L) out[k] = ts }
            b.forEach { (k, ts) -> if (k.isNotEmpty() && ts > 0L && ts > (out[k] ?: 0L)) out[k] = ts }
            return out
        }

        private fun mergeSettings(local: JsonObject?, remote: JsonObject?): Pair<JsonObject?, Int> {
            if (local == null && remote == null) return null to 0
            if (local == null) return normalizeSettingsObject(remote!!) to 1
            if (remote == null) return normalizeSettingsObject(local) to 0
            val lNorm = normalizeSettingsObject(local)
            val rNorm = normalizeSettingsObject(remote)
            val lTs = lNorm.long("updatedAt", 0L)
            val rTs = rNorm.long("updatedAt", 0L)
            if (rTs > lTs) {
                val same = settingsValuesEqual(lNorm, rNorm)
                return rNorm to if (same) 0 else 1
            }
            return lNorm to 0
        }

        private fun normalizeSettingsObject(obj: JsonObject): JsonObject {
            val startup = if (obj.str("startupTab").trim().equals("EXPLORE", ignoreCase = true)) "EXPLORE" else "HOME"
            val reminder = obj.int("continuousReminderMinutes", 25).takeIf { it in setOf(15, 25, 45, 60) } ?: 25
            return buildJsonObject {
                put("appLanguage", obj.str("appLanguage").ifBlank { AppLanguage.SYSTEM.name })
                put("themeMode", obj.str("themeMode").ifBlank { ThemeMode.SYSTEM.name })
                put("colorSource", obj.str("colorSource").ifBlank { ColorSource.BRAND.name })
                put("startupTab", startup)
                put("singleColumnVideos", obj.bool("singleColumnVideos", false))
                put("comicColumns", obj.int("comicColumns", 3).coerceIn(1, 3))
                put("novelColumns", obj.int("novelColumns", 3).coerceIn(1, 3))
                put("continuousReminderEnabled", obj.bool("continuousReminderEnabled", false))
                put("continuousReminderMinutes", reminder)
                put("playbackSpeed", roundPlaybackSpeed(obj.double("playbackSpeed", 1.0)))
                put("autoplay", obj.bool("autoplay", true))
                put("fillScreen", obj.bool("fillScreen", false))
                put("updatedAt", obj.long("updatedAt", 0L).coerceAtLeast(0L))
            }
        }

        private fun settingsValuesEqual(a: JsonObject, b: JsonObject): Boolean =
            a.str("appLanguage") == b.str("appLanguage") &&
                a.str("themeMode") == b.str("themeMode") &&
                a.str("colorSource") == b.str("colorSource") &&
                a.str("startupTab") == b.str("startupTab") &&
                a.bool("continuousReminderEnabled") == b.bool("continuousReminderEnabled") &&
                a.int("continuousReminderMinutes") == b.int("continuousReminderMinutes") &&
                (a.double("playbackSpeed", 1.0) * 100.0).roundToLong() ==
                (b.double("playbackSpeed", 1.0) * 100.0).roundToLong() &&
                a.bool("autoplay", true) == b.bool("autoplay", true) &&
                a.bool("fillScreen") == b.bool("fillScreen")

        private fun mergeKeyedEntries(
            local: JsonArray,
            remote: JsonArray,
            tombstones: Map<String, Long>,
            limit: Int,
            normalize: (JsonObject) -> JsonObject = { it },
            keyOf: (JsonObject) -> String?,
            tombstoneKeyOf: (JsonObject) -> String,
        ): Pair<JsonArray, Int> {
            val localMap = LinkedHashMap<String, JsonObject>()
            local.forEach { el ->
                val obj = (el as? JsonObject)?.let(normalize) ?: return@forEach
                val key = keyOf(obj) ?: return@forEach
                val existing = localMap[key]
                if (existing == null || obj.long("updatedAt") > existing.long("updatedAt")) {
                    localMap[key] = obj
                }
            }
            val mergedMap = LinkedHashMap(localMap)
            remote.forEach { el ->
                val obj = (el as? JsonObject)?.let(normalize) ?: return@forEach
                val key = keyOf(obj) ?: return@forEach
                val existing = mergedMap[key]
                if (existing == null || obj.long("updatedAt") > existing.long("updatedAt")) {
                    mergedMap[key] = obj
                }
            }
            val kept = mergedMap.entries
                .filter { (_, obj) -> (tombstones[tombstoneKeyOf(obj)] ?: 0L) <= obj.long("updatedAt") }
                .sortedWith(compareByDescending<Map.Entry<String, JsonObject>> { it.value.long("updatedAt") }.thenBy { it.key })
                .take(limit)

            val finalMap = kept.associate { it.key to it.value }
            var changed = 0
            finalMap.forEach { (k, v) -> if (localMap[k] != v) changed++ }
            localMap.keys.forEach { k -> if (k !in finalMap) changed++ }
            return JsonArray(kept.map { it.value }) to changed
        }

        private fun mergeLiteratureFavorites(
            local: JsonArray,
            localTimes: Map<String, Long>,
            remote: JsonArray,
            remoteTimes: Map<String, Long>,
            tombstones: Map<String, Long>,
        ): Triple<JsonArray, Map<String, Long>, Int> {
            val localSet = local.mapNotNull { (it as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf(String::isNotEmpty) }.toSet()
            val allIds = localSet + remote.mapNotNull {
                (it as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf(String::isNotEmpty)
            }
            val mergedTimes = LinkedHashMap<String, Long>()
            allIds.forEach { id ->
                val ts = maxOf(localTimes[id] ?: 0L, remoteTimes[id] ?: 0L)
                if (ts > 0L) mergedTimes[id] = ts
            }
            val keptIds = allIds.filter { id ->
                val delAt = tombstones["lfav:$id"] ?: 0L
                val favAt = mergedTimes[id] ?: 0L
                if (delAt <= 0L) true else (favAt > 0L && delAt <= favAt)
            }.toSet()
            val finalTimes = keptIds.mapNotNull { id -> mergedTimes[id]?.let { id to it } }.toMap()
            val changed = keptIds.count { it !in localSet } + localSet.count { it !in keptIds }
            return Triple(JsonArray(keptIds.sorted().map { JsonPrimitive(it) }), finalTimes, changed)
        }

        private fun normalizeUsageCat(cat: String): String =
            UsageCategory.entries.firstOrNull { it.name == cat }?.name ?: UsageCategory.OTHER.name

        private fun computeLocalUsageByDevice(
            context: Context,
            selfDeviceId: String,
            localTotal: Map<String, Map<String, Long>>,
        ): Map<String, Map<String, Map<String, Long>>> {
            val stored = SyncMetaStore.loadUsageByDevice(context)
            val out = LinkedHashMap<String, MutableMap<String, MutableMap<String, Long>>>()
            val otherSum = LinkedHashMap<String, MutableMap<String, Long>>()

            stored.forEach { (dev, days) ->
                if (dev.isBlank()) return@forEach
                days.forEach { (date, cats) ->
                    cats.forEach { (cat, ms) ->
                        if (ms <= 0L) return@forEach
                        val normCat = normalizeUsageCat(cat)
                        val devDays = out.getOrPut(dev) { LinkedHashMap() }
                        val catMap = devDays.getOrPut(date) { LinkedHashMap() }
                        catMap[normCat] = maxOf(catMap[normCat] ?: 0L, ms)
                        if (dev != selfDeviceId) {
                            val oMap = otherSum.getOrPut(date) { LinkedHashMap() }
                            oMap[normCat] = (oMap[normCat] ?: 0L) + ms
                        }
                    }
                }
            }

            if (selfDeviceId.isNotBlank()) {
                val selfDays = out.getOrPut(selfDeviceId) { LinkedHashMap() }
                localTotal.forEach { (date, cats) ->
                    cats.forEach { (cat, totalMs) ->
                        if (totalMs <= 0L) return@forEach
                        val normCat = normalizeUsageCat(cat)
                        val otherMs = otherSum[date]?.get(normCat) ?: 0L
                        val ownMs = (totalMs - otherMs).coerceAtLeast(0L)
                        val dayMap = selfDays.getOrPut(date) { LinkedHashMap() }
                        dayMap[normCat] = maxOf(dayMap[normCat] ?: 0L, ownMs)
                    }
                }
            }
            return out.filterValues { it.isNotEmpty() }
        }

        private fun parseUsageByDevice(obj: JsonObject?): Map<String, Map<String, Map<String, Long>>> {
            if (obj == null) return emptyMap()
            val out = LinkedHashMap<String, Map<String, Map<String, Long>>>()
            obj.forEach { (dev, daysEl) ->
                val daysObj = daysEl as? JsonObject ?: return@forEach
                val parsedDays = parseUsageMap(daysObj)
                if (dev.isNotBlank() && parsedDays.isNotEmpty()) {
                    out[dev] = parsedDays
                }
            }
            return out
        }

        private fun encodeUsageByDevice(byDev: Map<String, Map<String, Map<String, Long>>>): JsonObject =
            buildJsonObject {
                byDev.entries.sortedBy { it.key }.forEach { (dev, days) ->
                    if (dev.isBlank() || days.isEmpty()) return@forEach
                    put(
                        dev,
                        buildJsonObject {
                            days.entries.sortedBy { it.key }.forEach { (date, cats) ->
                                if (cats.isEmpty()) return@forEach
                                put(
                                    date,
                                    buildJsonObject {
                                        cats.entries.sortedBy { it.key }.forEach { (cat, ms) ->
                                            if (ms > 0L) put(cat, ms)
                                        }
                                    },
                                )
                            }
                        },
                    )
                }
            }

        private fun aggregateUsageByDevice(
            byDev: Map<String, Map<String, Map<String, Long>>>,
            fallback: Map<String, Map<String, Long>>,
        ): Map<String, Map<String, Long>> {
            val summed = LinkedHashMap<String, MutableMap<String, Long>>()
            byDev.values.forEach { days ->
                days.forEach { (date, cats) ->
                    cats.forEach { (cat, ms) ->
                        if (ms <= 0L) return@forEach
                        val normCat = normalizeUsageCat(cat)
                        val dayMap = summed.getOrPut(date) { LinkedHashMap() }
                        dayMap[normCat] = (dayMap[normCat] ?: 0L) + ms
                    }
                }
            }
            fallback.forEach { (date, cats) ->
                cats.forEach { (cat, ms) ->
                    if (ms <= 0L) return@forEach
                    val normCat = normalizeUsageCat(cat)
                    val dayMap = summed.getOrPut(date) { LinkedHashMap() }
                    dayMap[normCat] = maxOf(dayMap[normCat] ?: 0L, ms)
                }
            }
            return trimUsageToRetainedWindow(summed)
        }

        private fun mergeUsage(
            localByDev: Map<String, Map<String, Map<String, Long>>>,
            remoteByDev: Map<String, Map<String, Map<String, Long>>>,
            localDay: Map<String, Map<String, Long>>,
            remoteDay: Map<String, Map<String, Long>>,
        ): Triple<Map<String, Map<String, Map<String, Long>>>, Map<String, Map<String, Long>>, Int> {
            val combinedDev = LinkedHashMap<String, MutableMap<String, MutableMap<String, Long>>>()
            fun addAll(src: Map<String, Map<String, Map<String, Long>>>) {
                src.forEach { (dev, days) ->
                    if (dev.isBlank()) return@forEach
                    days.forEach { (date, cats) ->
                        cats.forEach { (cat, ms) ->
                            if (ms <= 0L) return@forEach
                            val normCat = normalizeUsageCat(cat)
                            val dMap = combinedDev.getOrPut(dev) { LinkedHashMap() }
                            val cMap = dMap.getOrPut(date) { LinkedHashMap() }
                            cMap[normCat] = maxOf(cMap[normCat] ?: 0L, ms)
                        }
                    }
                }
            }
            addAll(localByDev)
            addAll(remoteByDev)
            val (legacyMax, _) = mergeUsageByDay(localDay, remoteDay)
            val mergedDay = aggregateUsageByDevice(combinedDev, legacyMax)
            val localNorm = trimUsageToRetainedWindow(localDay)
            var changed = 0
            mergedDay.forEach { (date, cats) ->
                val lCats = localNorm[date].orEmpty()
                cats.forEach { (cat, ms) -> if (lCats[cat] != ms) changed++ }
            }
            localNorm.forEach { (date, lCats) ->
                val mCats = mergedDay[date].orEmpty()
                lCats.forEach { (cat, ms) -> if (ms > 0L && (mCats[cat] ?: 0L) == 0L) changed++ }
            }
            return Triple(combinedDev, mergedDay, changed)
        }

        private fun mergeListHistory(
            local: JsonArray,
            remote: JsonArray,
            tombstones: Map<String, Long>,
        ): Pair<JsonArray, Int> {
            fun canonicalKey(obj: JsonObject): String? {
                if (obj.str("title").isBlank()) return null
                val q = obj.objOrNull("query") ?: return null
                val path = q.str("path").ifBlank { return null }
                val normPath = SourceConfig.contentPath(path.substringBefore('?'))
                return "$normPath|${q.str("sort")}|${q.str("filter")}"
            }

            val localMap = LinkedHashMap<String, JsonObject>()
            local.forEach { el ->
                val obj = el as? JsonObject ?: return@forEach
                val key = canonicalKey(obj) ?: return@forEach
                val cur = localMap[key]
                if (cur == null || obj.long("updatedAt") > cur.long("updatedAt")) localMap[key] = obj
            }
            val mergedMap = LinkedHashMap(localMap)
            remote.forEach { el ->
                val obj = el as? JsonObject ?: return@forEach
                val key = canonicalKey(obj) ?: return@forEach
                val cur = mergedMap[key]
                if (cur == null || obj.long("updatedAt") > cur.long("updatedAt")) mergedMap[key] = obj
            }
            val surviving = mergedMap.entries.filter { (key, obj) ->
                (tombstones["list:$key"] ?: 0L) <= obj.long("updatedAt")
            }
            val order = compareByDescending<Map.Entry<String, JsonObject>> { it.value.long("updatedAt") }.thenBy { it.key }
            val pinned = surviving.filter { it.value.bool("pinned") }.sortedWith(order)
            val unpinned = surviving.filterNot { it.value.bool("pinned") }.sortedWith(order).take(MAX_UNPINNED_LIST_HISTORY)
            val combined = pinned + unpinned
            val finalMap = combined.associate { it.key to it.value }
            var changed = 0
            finalMap.forEach { (k, v) -> if (localMap[k] != v) changed++ }
            localMap.keys.forEach { k -> if (k !in finalMap) changed++ }
            return JsonArray(combined.map { it.value }) to changed
        }

        private fun mergeSearchHistory(
            local: JsonObject?,
            remote: JsonObject?,
            remoteNewer: Boolean,
        ): Pair<JsonObject, Int> {
            val namespaces = ((local?.keys ?: emptySet()) + (remote?.keys ?: emptySet()))
                .map { it.trim().ifEmpty { SEARCH_NS_VIDEO } }
                .toSortedSet()
            var changed = 0
            val out = buildJsonObject {
                namespaces.forEach { ns ->
                    val lList = dedupeSearchList(local?.arr(ns))
                    val rList = dedupeSearchList(remote?.arr(ns))
                    val (primary, secondary) = if (remoteNewer) rList to lList else lList to rList
                    val seen = HashSet<String>()
                    val merged = mutableListOf<String>()
                    (primary + secondary).forEach { kw ->
                        if (merged.size < MAX_SEARCH_HISTORY && seen.add(kw.lowercase())) {
                            merged += kw
                        }
                    }
                    if (merged.isNotEmpty()) {
                        put(ns, JsonArray(merged.map { JsonPrimitive(it) }))
                    }
                    if (lList != merged) {
                        val localLower = lList.map { it.lowercase() }.toSet()
                        val newItems = merged.count { it.lowercase() !in localLower }
                        changed += if (newItems > 0) newItems else 1
                    }
                }
            }
            return out to changed
        }

        private fun dedupeSearchList(array: JsonArray?): List<String> {
            if (array == null) return emptyList()
            val seen = HashSet<String>()
            val out = mutableListOf<String>()
            array.forEach { el ->
                val kw = (el as? JsonPrimitive)?.contentOrNull?.trim().orEmpty()
                if (kw.isNotEmpty() && out.size < MAX_SEARCH_HISTORY && seen.add(kw.lowercase())) {
                    out += kw
                }
            }
            return out
        }

        private fun buildUsageMapFromDays(days: List<app.missu.data.store.UsageDay>): Map<String, Map<String, Long>> {
            val raw = LinkedHashMap<String, MutableMap<String, Long>>()
            days.forEach { day ->
                if (day.durationMillis <= 0L) return@forEach
                val dateKey = day.date.toString()
                val dayMap = raw.getOrPut(dateKey) { LinkedHashMap() }
                val catKey = day.category.name
                dayMap[catKey] = maxOf(dayMap[catKey] ?: 0L, day.durationMillis)
            }
            return trimUsageToRetainedWindow(raw)
        }

        private fun parseUsageMap(obj: JsonObject?): Map<String, Map<String, Long>> {
            if (obj == null) return emptyMap()
            val out = LinkedHashMap<String, MutableMap<String, Long>>()
            obj.forEach { (date, dayEl) ->
                val dayObj = dayEl as? JsonObject ?: return@forEach
                val cats = LinkedHashMap<String, Long>()
                dayObj.forEach { (cat, msEl) ->
                    val ms = (msEl as? JsonPrimitive)?.longOrNull ?: return@forEach
                    if (ms <= 0L) return@forEach
                    val normCat = UsageCategory.entries.firstOrNull { it.name == cat }?.name ?: UsageCategory.OTHER.name
                    cats[normCat] = maxOf(cats[normCat] ?: 0L, ms)
                }
                if (cats.isNotEmpty()) out[date] = cats
            }
            return out
        }

        private fun trimUsageToRetainedWindow(raw: Map<String, Map<String, Long>>): Map<String, Map<String, Long>> {
            val parsed = raw.entries.mapNotNull { (dateStr, cats) ->
                val date = runCatching { LocalDate.parse(dateStr) }.getOrNull() ?: return@mapNotNull null
                val positive = cats.filterValues { it > 0L }
                if (positive.isEmpty()) return@mapNotNull null
                date to (dateStr to positive)
            }
            val maxDate = parsed.maxOfOrNull { it.first } ?: return emptyMap()
            val cutoff = maxDate.minusDays(USAGE_RETAINED_DAYS - 1L)
            val out = LinkedHashMap<String, Map<String, Long>>()
            parsed
                .filter { !it.first.isBefore(cutoff) }
                .sortedBy { it.first }
                .forEach { (_, pair) ->
                    out[pair.first] = pair.second.toSortedMap()
                }
            return out
        }

        private fun mergeUsageByDay(
            local: Map<String, Map<String, Long>>,
            remote: Map<String, Map<String, Long>>,
        ): Pair<Map<String, Map<String, Long>>, Int> {
            val combined = LinkedHashMap<String, MutableMap<String, Long>>()
            fun addAll(src: Map<String, Map<String, Long>>) {
                src.forEach { (date, cats) ->
                    val target = combined.getOrPut(date) { LinkedHashMap() }
                    cats.forEach { (cat, ms) ->
                        if (ms > 0L) target[cat] = maxOf(target[cat] ?: 0L, ms)
                    }
                }
            }
            addAll(local)
            addAll(remote)
            val merged = trimUsageToRetainedWindow(combined)
            val localNorm = trimUsageToRetainedWindow(local)
            var changed = 0
            merged.forEach { (date, cats) ->
                val lCats = localNorm[date].orEmpty()
                cats.forEach { (cat, ms) -> if (lCats[cat] != ms) changed++ }
            }
            localNorm.forEach { (date, lCats) ->
                val mCats = merged[date].orEmpty()
                lCats.forEach { (cat, ms) -> if (ms > 0L && (mCats[cat] ?: 0L) == 0L) changed++ }
            }
            return merged to changed
        }

        private fun parseTombstones(obj: JsonObject?): Map<String, Long> {
            if (obj == null) return emptyMap()
            val out = LinkedHashMap<String, Long>()
            obj.forEach { (k, v) ->
                val ts = (v as? JsonPrimitive)?.longOrNull ?: return@forEach
                if (k.isNotBlank() && ts > 0L) out[k] = ts
            }
            return out
        }

        private fun JsonObject.str(key: String): String =
            (this[key] as? JsonPrimitive)?.contentOrNull.orEmpty()

        private fun JsonObject.bool(key: String, default: Boolean = false): Boolean =
            (this[key] as? JsonPrimitive)?.booleanOrNull ?: default

        private fun JsonObject.int(key: String, default: Int = 0): Int =
            (this[key] as? JsonPrimitive)?.intOrNull ?: default

        private fun JsonObject.long(key: String, default: Long = 0L): Long =
            (this[key] as? JsonPrimitive)?.longOrNull ?: default

        private fun JsonObject.double(key: String, default: Double = 0.0): Double =
            (this[key] as? JsonPrimitive)?.doubleOrNull ?: default

        private fun JsonObject.objOrNull(key: String): JsonObject? {
            val el = this[key] ?: return null
            return if (el is JsonNull) null else el as? JsonObject
        }

        private fun JsonObject.arr(key: String): JsonArray {
            val el = this[key] ?: return JsonArray(emptyList())
            return if (el is JsonNull) JsonArray(emptyList()) else (el as? JsonArray ?: JsonArray(emptyList()))
        }
    }
}
