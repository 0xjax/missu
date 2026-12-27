package app.missu.data.sync

import android.content.Context
import androidx.core.content.edit
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import java.security.SecureRandom

/**
 * 跨端同步元数据本地存储（删除墓碑、稳定设备 ID、诗文收藏时间戳与分设备使用时长桶）。
 * 独立放在 `data.sync` 供各 Store 在删除/清空时轻量写入，避免循环依赖。
 */
object SyncMetaStore {

    private const val PREFS = "missu:sync-meta"
    private const val KEY_TOMBSTONES = "tombstones"
    private const val KEY_DEVICE_ID = "device_id"
    private const val KEY_LIT_FAV_TIMES = "lit_fav_times"
    private const val KEY_USAGE_BY_DEVICE = "usage_by_device"
    private const val MAX_TOMBSTONES = 2000

    fun getOrCreateDeviceId(context: Context, prefix: String = "android"): String {
        val prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val existing = prefs.getString(KEY_DEVICE_ID, null)?.trim().orEmpty()
        if (existing.isNotEmpty()) return existing
        val bytes = ByteArray(6)
        SecureRandom().nextBytes(bytes)
        val hex = bytes.joinToString("") { "%02x".format(it) }
        val created = "$prefix-$hex"
        prefs.edit { putString(KEY_DEVICE_ID, created) }
        return created
    }

    fun loadTombstones(context: Context): Map<String, Long> {
        val raw = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_TOMBSTONES, null) ?: return emptyMap()
        return parseLongMap(raw)
    }

    fun saveTombstones(context: Context, tombstones: Map<String, Long>) {
        val prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val trimmed = trimTombstones(tombstones)
        if (trimmed.isEmpty()) {
            prefs.edit { remove(KEY_TOMBSTONES) }
            return
        }
        prefs.edit { putString(KEY_TOMBSTONES, encodeLongMap(trimmed)) }
    }

    fun recordTombstone(context: Context, key: String, deletedAt: Long = System.currentTimeMillis()) {
        if (key.isBlank()) return
        recordTombstones(context, listOf(key), deletedAt)
    }

    fun recordTombstones(context: Context, keys: Collection<String>, deletedAt: Long = System.currentTimeMillis()) {
        if (keys.isEmpty()) return
        val ts = if (deletedAt > 0L) deletedAt else System.currentTimeMillis()
        val current = loadTombstones(context).toMutableMap()
        var changed = false
        for (rawKey in keys) {
            val k = rawKey.trim()
            if (k.isEmpty()) continue
            if (ts > (current[k] ?: 0L)) {
                current[k] = ts
                changed = true
            }
        }
        if (changed) {
            saveTombstones(context, current)
        }
    }

    fun loadLiteratureFavoriteTimes(context: Context): Map<String, Long> {
        val raw = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_LIT_FAV_TIMES, null) ?: return emptyMap()
        return parseLongMap(raw)
    }

    fun saveLiteratureFavoriteTimes(context: Context, times: Map<String, Long>) {
        val prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val clean = times.filter { (k, ts) -> k.isNotBlank() && ts > 0L }
        if (clean.isEmpty()) {
            prefs.edit { remove(KEY_LIT_FAV_TIMES) }
            return
        }
        prefs.edit { putString(KEY_LIT_FAV_TIMES, encodeLongMap(clean)) }
    }

    fun recordLiteratureFavoriteTime(context: Context, id: String, addedAt: Long = System.currentTimeMillis()) {
        val k = id.trim()
        if (k.isEmpty()) return
        val current = loadLiteratureFavoriteTimes(context).toMutableMap()
        current[k] = if (addedAt > 0L) addedAt else System.currentTimeMillis()
        saveLiteratureFavoriteTimes(context, current)
    }

    fun removeLiteratureFavoriteTime(context: Context, id: String) {
        val k = id.trim()
        if (k.isEmpty()) return
        val current = loadLiteratureFavoriteTimes(context).toMutableMap()
        if (current.remove(k) != null) {
            saveLiteratureFavoriteTimes(context, current)
        }
    }

    fun loadUsageByDevice(context: Context): Map<String, Map<String, Map<String, Long>>> {
        val raw = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_USAGE_BY_DEVICE, null) ?: return emptyMap()
        val obj = runCatching { Json.parseToJsonElement(raw) as? JsonObject }.getOrNull() ?: return emptyMap()
        val out = LinkedHashMap<String, Map<String, Map<String, Long>>>()
        obj.forEach { (dev, daysEl) ->
            val daysObj = daysEl as? JsonObject ?: return@forEach
            val dayMap = LinkedHashMap<String, Map<String, Long>>()
            daysObj.forEach { (date, catsEl) ->
                val catsObj = catsEl as? JsonObject ?: return@forEach
                val catMap = LinkedHashMap<String, Long>()
                catsObj.forEach { (cat, msEl) ->
                    val ms = (msEl as? JsonPrimitive)?.longOrNull ?: 0L
                    if (ms > 0L) catMap[cat] = ms
                }
                if (catMap.isNotEmpty()) dayMap[date] = catMap
            }
            if (dayMap.isNotEmpty()) out[dev] = dayMap
        }
        return out
    }

    fun saveUsageByDevice(context: Context, byDev: Map<String, Map<String, Map<String, Long>>>) {
        val prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (byDev.isEmpty()) {
            prefs.edit { remove(KEY_USAGE_BY_DEVICE) }
            return
        }
        val obj = buildJsonObject {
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
        prefs.edit { putString(KEY_USAGE_BY_DEVICE, obj.toString()) }
    }

    fun clearUsageByDevice(context: Context) {
        context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit { remove(KEY_USAGE_BY_DEVICE) }
    }

    private fun trimTombstones(tombstones: Map<String, Long>): Map<String, Long> {
        val clean = tombstones.filter { (k, ts) -> k.isNotBlank() && ts > 0L }
        if (clean.size <= MAX_TOMBSTONES) return clean
        return clean.entries
            .sortedWith(compareByDescending<Map.Entry<String, Long>> { it.value }.thenBy { it.key })
            .take(MAX_TOMBSTONES)
            .associate { it.key to it.value }
    }

    private fun parseLongMap(raw: String): Map<String, Long> {
        val obj = runCatching { Json.parseToJsonElement(raw) as? JsonObject }.getOrNull() ?: return emptyMap()
        val out = LinkedHashMap<String, Long>()
        obj.forEach { (k, v) ->
            val ts = (v as? JsonPrimitive)?.longOrNull ?: 0L
            if (k.isNotBlank() && ts > 0L) out[k] = ts
        }
        return out
    }

    private fun encodeLongMap(map: Map<String, Long>): String =
        buildJsonObject {
            map.entries.sortedBy { it.key }.forEach { (k, ts) ->
                if (k.isNotBlank() && ts > 0L) put(k, ts)
            }
        }.toString()
}
