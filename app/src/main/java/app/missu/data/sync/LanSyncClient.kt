package app.missu.data.sync

import android.content.Context
import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.core.content.edit
import app.missu.data.go.GoCoreManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** 极简 3 项同步范围开关（默认全开；跨端同步时取双方交集，关闭项绝不读写）。 */
data class SyncScope(
    val library: Boolean = true,
    val usage: Boolean = true,
    val preferences: Boolean = true,
) {
    fun toJson(): JsonObject = buildJsonObject {
        put("library", library)
        put("usage", usage)
        put("preferences", preferences)
    }

    companion object {
        fun fromJson(obj: JsonObject?): SyncScope {
            if (obj == null) return SyncScope()
            return SyncScope(
                library = (obj["library"] as? JsonPrimitive)?.booleanOrNull ?: true,
                usage = (obj["usage"] as? JsonPrimitive)?.booleanOrNull ?: true,
                preferences = (obj["preferences"] as? JsonPrimitive)?.booleanOrNull ?: true,
            )
        }
    }
}

data class LanSyncPeer(
    val name: String,
    val device: String,
    val address: String,
    val port: Int,
    val fingerprint: String = "",
    val hostDeviceId: String = "",
)

/** 已配对电脑端信息（`trustToken` 通过 Android Keystore AES-256-GCM 加密持久化）。 */
data class PairedLanHost(
    val hostDeviceId: String,
    val hostName: String,
    val address: String,
    val port: Int,
    val fingerprint: String,
    val trustToken: String,
    val lastSyncAt: Long = 0L,
    val lastChangedCount: Int = 0,
)

data class LanPingResult(
    val online: Boolean,
    val hostDeviceId: String = "",
    val hostName: String = "",
    val fingerprint: String = "",
)

data class LanSyncOutcome(
    val syncedAt: Long,
    val peerName: String,
    val mergedCount: Int,
    val changedCount: Int,
    val clockSkewMs: Long,
    val clockSkewWarning: Boolean,
)

/**
 * Android 端局域网直连双向同步客户端。
 *
 * 仅与本机 `127.0.0.1` Go 核心通信（`/api/sync/lan/...`），由 Go 核心负责 TLS 1.3 加密传输与证书指纹校验，
 * 无需放宽 Android `network_security_config.xml`。首次 6 位码配对后持久化长期信任令牌，后续一键直连同步。
 */
class LanSyncClient(
    context: Context,
    internal val goCoreManager: GoCoreManager,
) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun lastAddress(): String = prefs.getString(KEY_LAST_ADDRESS, "").orEmpty()

    fun lastSyncAt(): Long = prefs.getLong(KEY_LAST_SYNC_AT, 0L)

    fun syncScope(): SyncScope = SyncScope(
        library = prefs.getBoolean(KEY_SCOPE_LIBRARY, true),
        usage = prefs.getBoolean(KEY_SCOPE_USAGE, true),
        preferences = prefs.getBoolean(KEY_SCOPE_PREFERENCES, true),
    )

    fun setSyncScope(scope: SyncScope) {
        prefs.edit {
            putBoolean(KEY_SCOPE_LIBRARY, scope.library)
            putBoolean(KEY_SCOPE_USAGE, scope.usage)
            putBoolean(KEY_SCOPE_PREFERENCES, scope.preferences)
        }
    }

    fun pairedHost(): PairedLanHost? {
        val encToken = prefs.getString(KEY_PAIRED_TOKEN, "").orEmpty()
        if (encToken.isBlank()) return null
        val token = LanTokenCipher.decrypt(encToken).orEmpty()
        if (token.isBlank()) return null
        val address = prefs.getString(KEY_PAIRED_ADDRESS, "").orEmpty()
        if (address.isBlank()) return null
        return PairedLanHost(
            hostDeviceId = prefs.getString(KEY_PAIRED_HOST_ID, "").orEmpty(),
            hostName = prefs.getString(KEY_PAIRED_HOST_NAME, "").orEmpty().ifBlank { address },
            address = address,
            port = prefs.getInt(KEY_PAIRED_PORT, 0),
            fingerprint = prefs.getString(KEY_PAIRED_FINGERPRINT, "").orEmpty(),
            trustToken = token,
            lastSyncAt = prefs.getLong(KEY_LAST_SYNC_AT, 0L),
            lastChangedCount = prefs.getInt(KEY_LAST_CHANGED_COUNT, 0),
        )
    }

    fun updatePairedHostAddress(
        address: String,
        port: Int,
        hostName: String = "",
        fingerprint: String = "",
    ) {
        val cleanAddr = address.trim()
        if (cleanAddr.isEmpty()) return
        prefs.edit {
            putString(KEY_PAIRED_ADDRESS, cleanAddr)
            putString(KEY_LAST_ADDRESS, cleanAddr)
            if (port > 0) putInt(KEY_PAIRED_PORT, port)
            if (hostName.isNotBlank()) putString(KEY_PAIRED_HOST_NAME, hostName.trim())
            if (fingerprint.isNotBlank()) putString(KEY_PAIRED_FINGERPRINT, fingerprint.trim())
        }
    }

    fun unpair() {
        prefs.edit {
            remove(KEY_PAIRED_HOST_ID)
            remove(KEY_PAIRED_HOST_NAME)
            remove(KEY_PAIRED_ADDRESS)
            remove(KEY_PAIRED_PORT)
            remove(KEY_PAIRED_FINGERPRINT)
            remove(KEY_PAIRED_TOKEN)
        }
    }

    suspend fun discoverPeers(timeoutMs: Int = 1500): List<LanSyncPeer> = withContext(Dispatchers.IO) {
        val raw = goCoreManager.getJson(
            pathSegments = listOf("api", "sync", "lan", "discover"),
            query = listOf("timeoutMs" to timeoutMs.toString()),
        ) as? JsonArray ?: return@withContext emptyList()

        raw.mapNotNull { el ->
            val obj = el as? JsonObject ?: return@mapNotNull null
            val addr = obj.str("address").trim()
            if (addr.isEmpty()) return@mapNotNull null
            LanSyncPeer(
                name = obj.str("name").ifBlank { addr },
                device = obj.str("device"),
                address = addr,
                port = obj.int("port", 0),
                fingerprint = obj.str("fingerprint"),
                hostDeviceId = obj.str("hostDeviceId"),
            )
        }
    }

    suspend fun pingHost(address: String, fingerprint: String = ""): LanPingResult = withContext(Dispatchers.IO) {
        val cleanAddr = address.trim()
        if (cleanAddr.isEmpty()) return@withContext LanPingResult(online = false)
        val query = buildList {
            add("address" to cleanAddr)
            if (fingerprint.isNotBlank()) add("fingerprint" to fingerprint.trim())
        }
        val obj = runCatching {
            goCoreManager.getJson(
                pathSegments = listOf("api", "sync", "lan", "ping"),
                query = query,
            ) as? JsonObject
        }.getOrNull() ?: return@withContext LanPingResult(online = false)

        LanPingResult(
            online = obj.bool("online", false),
            hostDeviceId = obj.str("hostDeviceId"),
            hostName = obj.str("hostName"),
            fingerprint = obj.str("fingerprint"),
        )
    }

    /** 首次通过 6 位配对码完成配对并持久化长期信任令牌，随即执行首次双向同步。 */
    suspend fun pairAndSync(
        address: String,
        pairCode: String,
        fingerprint: String,
        bridge: AndroidBackupBridge,
        onBeforeExport: () -> Unit,
        onSettingsUpdated: () -> Unit,
    ): LanSyncOutcome {
        val cleanAddress = address.trim()
        val cleanCode = pairCode.trim().replace(" ", "")
        val deviceId = SyncMetaStore.getOrCreateDeviceId(appContext, "android")
        val deviceName = Build.MODEL?.trim().orEmpty().ifBlank { "Android" }

        withContext(Dispatchers.IO) {
            val pairObj = goCoreManager.postJson(
                pathSegments = listOf("api", "sync", "lan", "pair"),
                body = buildJsonObject {
                    put("address", cleanAddress)
                    put("pairCode", cleanCode)
                    if (fingerprint.isNotBlank()) put("fingerprint", fingerprint.trim())
                    put("deviceId", deviceId)
                    put("deviceName", deviceName)
                },
            ) as? JsonObject ?: error("Empty LAN pair response")

            val token = pairObj.str("trustToken").trim()
            if (token.isEmpty()) error("Missing trustToken from LAN pair response")
            val encToken = LanTokenCipher.encrypt(token)
            val hostId = pairObj.str("hostDeviceId")
            val hostName = pairObj.str("hostName").ifBlank { cleanAddress }
            val hostFp = pairObj.str("fingerprint").ifBlank { fingerprint.trim() }
            val hostPort = pairObj.int("port", 0)

            prefs.edit {
                putString(KEY_PAIRED_HOST_ID, hostId)
                putString(KEY_PAIRED_HOST_NAME, hostName)
                putString(KEY_PAIRED_ADDRESS, cleanAddress)
                putString(KEY_LAST_ADDRESS, cleanAddress)
                putInt(KEY_PAIRED_PORT, hostPort)
                putString(KEY_PAIRED_FINGERPRINT, hostFp)
                putString(KEY_PAIRED_TOKEN, encToken)
            }
        }

        return syncPaired(
            bridge = bridge,
            overrideAddress = cleanAddress,
            onBeforeExport = onBeforeExport,
            onSettingsUpdated = onSettingsUpdated,
        )
    }

    /** 使用已配对设备的长期信任令牌免码一键双向同步（遵循当前 3 项同步范围交集）。 */
    suspend fun syncPaired(
        bridge: AndroidBackupBridge,
        overrideAddress: String? = null,
        onBeforeExport: () -> Unit,
        onSettingsUpdated: () -> Unit,
    ): LanSyncOutcome {
        val host = pairedHost() ?: error("No paired LAN host")
        onBeforeExport()
        val targetAddress = overrideAddress?.trim().orEmpty().ifBlank { host.address }
        val deviceId = SyncMetaStore.getOrCreateDeviceId(appContext, "android")
        val deviceName = Build.MODEL?.trim().orEmpty().ifBlank { "Android" }
        val localScope = syncScope()

        val outcome = withContext(Dispatchers.IO) {
            val localSnap = bridge.exportSnapshot()
            val resp = goCoreManager.postJson(
                pathSegments = listOf("api", "sync", "lan", "sync-snapshot"),
                body = buildJsonObject {
                    put("address", targetAddress)
                    put("trustToken", host.trustToken)
                    put("deviceId", deviceId)
                    put("clientName", deviceName)
                    if (host.fingerprint.isNotBlank()) put("fingerprint", host.fingerprint)
                    put("scope", localScope.toJson())
                    put("snapshot", localSnap)
                },
            ) as? JsonObject ?: error("Empty LAN sync response")

            val mergedObj = resp["merged"] as? JsonObject ?: error("Missing merged snapshot")
            val resultObj = resp["result"] as? JsonObject
            val effectiveScope = SyncScope.fromJson(resultObj?.get("effectiveScope") as? JsonObject)
            val res = LanSyncOutcome(
                syncedAt = resultObj?.long("syncedAt", System.currentTimeMillis()) ?: System.currentTimeMillis(),
                peerName = resultObj?.str("peerName").orEmpty().ifBlank { host.hostName },
                mergedCount = resultObj?.int("mergedCount", AndroidBackupBridge.countRecords(mergedObj))
                    ?: AndroidBackupBridge.countRecords(mergedObj),
                changedCount = resultObj?.int("changedCount", 0) ?: 0,
                clockSkewMs = resultObj?.long("clockSkewMs", 0L) ?: 0L,
                clockSkewWarning = resultObj?.bool("clockSkewWarning", false) ?: false,
            )
            bridge.applyMergedSnapshot(mergedObj, scope = effectiveScope, onSettingsUpdated = null)
            prefs.edit {
                putString(KEY_PAIRED_ADDRESS, targetAddress)
                putString(KEY_LAST_ADDRESS, targetAddress)
                if (res.peerName.isNotBlank()) putString(KEY_PAIRED_HOST_NAME, res.peerName)
                putLong(KEY_LAST_SYNC_AT, res.syncedAt)
                putInt(KEY_LAST_CHANGED_COUNT, res.changedCount)
            }
            res
        }
        onSettingsUpdated()
        return outcome
    }

    private fun JsonObject.str(key: String): String =
        (this[key] as? JsonPrimitive)?.contentOrNull.orEmpty()

    private fun JsonObject.int(key: String, default: Int = 0): Int =
        (this[key] as? JsonPrimitive)?.intOrNull ?: default

    private fun JsonObject.long(key: String, default: Long = 0L): Long =
        (this[key] as? JsonPrimitive)?.longOrNull ?: default

    private fun JsonObject.bool(key: String, default: Boolean = false): Boolean =
        (this[key] as? JsonPrimitive)?.booleanOrNull ?: default

    private companion object {
        const val PREFS = "missu:lan-sync"
        const val KEY_LAST_ADDRESS = "last_address"
        const val KEY_LAST_SYNC_AT = "last_sync_at"
        const val KEY_LAST_CHANGED_COUNT = "last_changed_count"
        const val KEY_PAIRED_HOST_ID = "paired_host_id"
        const val KEY_PAIRED_HOST_NAME = "paired_host_name"
        const val KEY_PAIRED_ADDRESS = "paired_address"
        const val KEY_PAIRED_PORT = "paired_port"
        const val KEY_PAIRED_FINGERPRINT = "paired_fingerprint"
        const val KEY_PAIRED_TOKEN = "paired_token"
        const val KEY_SCOPE_LIBRARY = "scope_library"
        const val KEY_SCOPE_USAGE = "scope_usage"
        const val KEY_SCOPE_PREFERENCES = "scope_preferences"
    }
}

/** 使用 Android Keystore AES-256-GCM 保护长期局域网配对令牌。 */
private object LanTokenCipher {
    private const val KEYSTORE_PROVIDER = "AndroidKeyStore"
    private const val KEY_ALIAS = "missu_lan_sync_token_v1"
    private const val TRANSFORMATION = "AES/GCM/NoPadding"
    private const val PREFIX_ENC = "enc:"
    private const val PREFIX_PLAIN = "plain:"

    fun encrypt(plainText: String): String {
        val key = getOrCreateKey() ?: return PREFIX_PLAIN + plainText
        return runCatching {
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.ENCRYPT_MODE, key)
            val iv = cipher.iv
            val ciphertext = cipher.doFinal(plainText.toByteArray(Charsets.UTF_8))
            val combined = ByteArray(iv.size + ciphertext.size)
            System.arraycopy(iv, 0, combined, 0, iv.size)
            System.arraycopy(ciphertext, 0, combined, iv.size, ciphertext.size)
            PREFIX_ENC + Base64.encodeToString(combined, Base64.NO_WRAP)
        }.getOrElse {
            PREFIX_PLAIN + plainText
        }
    }

    fun decrypt(stored: String): String? {
        if (stored.startsWith(PREFIX_PLAIN)) {
            return stored.removePrefix(PREFIX_PLAIN)
        }
        if (!stored.startsWith(PREFIX_ENC)) return null
        val key = getOrCreateKey() ?: return null
        return runCatching {
            val raw = Base64.decode(stored.removePrefix(PREFIX_ENC), Base64.NO_WRAP)
            if (raw.size <= 12) return null
            val iv = raw.copyOfRange(0, 12)
            val ciphertext = raw.copyOfRange(12, raw.size)
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, iv))
            String(cipher.doFinal(ciphertext), Charsets.UTF_8)
        }.getOrNull()
    }

    private fun getOrCreateKey(): SecretKey? = runCatching {
        val ks = KeyStore.getInstance(KEYSTORE_PROVIDER).apply { load(null) }
        val existing = ks.getKey(KEY_ALIAS, null) as? SecretKey
        if (existing != null) return existing
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE_PROVIDER)
        gen.init(
            KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        gen.generateKey()
    }.getOrNull()
}
