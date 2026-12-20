package app.missu.data.comic

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.net.URI
import java.util.Base64

internal object ComixCrypto {
    @Volatile
    var activeBaseUrl: String = DEFAULT_BASE_URL
        private set

    @Volatile
    private var material = ComixMaterial(Base64.getDecoder().decode(MATERIAL), "s3e")
    private val refreshMutex = Mutex()

    internal fun currentMaterial(): ComixMaterial = material

    internal fun setMaterialForTest(updated: ComixMaterial) {
        material = updated
    }

    /**
     * 尝试在线刷新 Comix 域名与签名材料；当刷新过程中仍失败（例如网络异常或站方结构变更）时
     * 返回 false，由调用方保留原始 HTTP 403 状态语义，不抛出模糊异常。
     */
    suspend fun tryRefresh(client: ComicHttpClient, failedKeyId: String? = null): Boolean = runCatching {
        refresh(client, failedKeyId)
        true
    }.getOrDefault(false)

    suspend fun refresh(client: ComicHttpClient, failedKeyId: String? = null) = refreshMutex.withLock {
        if (failedKeyId != null && material.keyId != failedKeyId) return@withLock
        val (base, home) = resolveBaseAndHome(client)
        val scriptSource = fetchKeyScript(client, base, home)
        val updated = ComixMaterialParser.parse(scriptSource)
        activeBaseUrl = base
        material = updated
    }

    private suspend fun fetchKeyScript(client: ComicHttpClient, base: String, home: String): String {
        val securePath = SECURE_SCRIPT.find(home)?.groupValues?.get(1)
        if (securePath != null) {
            val secureUrl = URI("$base/").resolve(securePath).toString()
            return client.get(secureUrl, referer = "$base/")
        }
        val mainPath = (MAIN_SCRIPT.find(home) ?: error("Missing Comix main script")).groupValues[1]
        val mainUrl = URI("$base/").resolve(mainPath).toString()
        val main = client.get(mainUrl, referer = "$base/")
        val mainSecurePath = SECURE_IMPORT.find(main)?.groupValues?.get(1)
        if (mainSecurePath != null) {
            val secureUrl = URI(mainUrl).resolve(mainSecurePath).toString()
            return client.get(secureUrl, referer = mainUrl)
        }
        val apiPath = (API_SCRIPT.find(main) ?: error("Missing Comix API script")).groupValues[1]
        val apiUrl = URI(mainUrl).resolve(apiPath).toString()
        val apiSource = client.get(apiUrl, referer = mainUrl)
        val apiSecurePath = SECURE_IMPORT.find(apiSource)?.groupValues?.get(1)
        if (apiSecurePath != null) {
            val secureUrl = URI(apiUrl).resolve(apiSecurePath).toString()
            return client.get(secureUrl, referer = apiUrl)
        }
        return apiSource
    }

    private suspend fun resolveBaseAndHome(client: ComicHttpClient): Pair<String, String> {
        val current = activeBaseUrl
        val currentHome = runCatching { client.get("$current/", referer = current) }.getOrNull()
        if (currentHome != null && hasComixScripts(currentHome)) return current to currentHome
        val portal = runCatching { client.get(PORTAL_URL, referer = PORTAL_URL) }.getOrNull().orEmpty()
        val discovered = PORTAL_DOMAIN.findAll(portal)
            .map { it.value.trimEnd('/') }
            .distinct()
            .firstNotNullOfOrNull { candidate ->
                val html = runCatching { client.get("$candidate/", referer = candidate) }.getOrNull()
                if (html != null && hasComixScripts(html)) candidate to html else null
            }
        if (discovered != null) {
            activeBaseUrl = discovered.first
            return discovered
        }
        return current to (currentHome ?: client.get("$current/", referer = current))
    }

    private fun hasComixScripts(html: String): Boolean =
        SECURE_SCRIPT.containsMatchIn(html) || MAIN_SCRIPT.containsMatchIn(html)

    fun sign(
        path: String,
        params: List<Pair<String, String>>,
        keyMaterial: ComixMaterial = material,
    ): String {
        val canonical = params.sortedBy { it.first }
            .joinToString("&") { (name, value) -> "$name=$value" }
        val input = if (canonical.isEmpty()) path else "$path?$canonical"
        val inner = sha256(keyMaterial.bytes.copyOfRange(0, 32), input.toByteArray())
        val hash = Base64.getUrlEncoder().withoutPadding()
            .encodeToString(sha256(keyMaterial.bytes.copyOfRange(32, 64), inner))
        return "${keyMaterial.keyId}.${hash.take(16)}"
    }

    fun decrypt(value: String): String = decrypt(value, material)

    internal fun decrypt(value: String, keyMaterial: ComixMaterial): String {
        val encrypted = Base64.getDecoder().decode(value.replace('-', '+').replace('_', '/'))
        require(encrypted.size >= 2) { "Invalid Comix payload" }
        val rotation = ((encrypted[0].toInt() and 0xff shl 8) or (encrypted[1].toInt() and 0xff)) % KEY_SIZE
        val key = keyMaterial.bytes.copyOfRange(64, keyMaterial.bytes.size)
        require(key.size == KEY_SIZE) { "Invalid Comix key material" }
        return String(
            encrypted.copyOfRange(2, encrypted.size).mapIndexed { index, byte ->
                (byte.toInt() xor key[(index + rotation) % KEY_SIZE].toInt()).toByte()
            }.toByteArray(),
            Charsets.UTF_8,
        )
    }

    internal fun encryptForTest(plain: String, rotation: Int = 7): String {
        val key = material.bytes.copyOfRange(64, material.bytes.size)
        val raw = plain.toByteArray(Charsets.UTF_8)
        val out = ByteArray(raw.size + 2)
        out[0] = ((rotation ushr 8) and 0xff).toByte()
        out[1] = (rotation and 0xff).toByte()
        raw.forEachIndexed { index, byte ->
            out[index + 2] = (byte.toInt() xor key[(index + rotation) % KEY_SIZE].toInt()).toByte()
        }
        return Base64.getEncoder().encodeToString(out)
    }

    private fun sha256(initial: ByteArray, message: ByteArray): ByteArray {
        val state = IntArray(8) { index -> initial.uint(index * 4) }
        val padded = ByteArray((message.size + 9 + 63) / 64 * 64)
        message.copyInto(padded)
        padded[message.size] = 0x80.toByte()
        val bits = (message.size.toLong() + 64) * 8
        repeat(8) { index -> padded[padded.lastIndex - index] = (bits ushr (index * 8)).toByte() }
        val schedule = IntArray(64)
        padded.asList().chunked(64).forEach { block ->
            repeat(16) { index -> schedule[index] = block.toByteArray().uint(index * 4) }
            for (index in 16 until 64) {
                val x = schedule[index - 15]
                val y = schedule[index - 2]
                val s0 = x.rotateRight(7) xor x.rotateRight(18) xor (x ushr 3)
                val s1 = y.rotateRight(17) xor y.rotateRight(19) xor (y ushr 10)
                schedule[index] = schedule[index - 16] + s0 + schedule[index - 7] + s1
            }
            var a = state[0]
            var b = state[1]
            var c = state[2]
            var d = state[3]
            var e = state[4]
            var f = state[5]
            var g = state[6]
            var h = state[7]
            repeat(64) { index ->
                val choice = e and f xor (e.inv() and g)
                val majority = a and b xor (a and c) xor (b and c)
                val sum1 = e.rotateRight(6) xor e.rotateRight(11) xor e.rotateRight(25)
                val sum0 = a.rotateRight(2) xor a.rotateRight(13) xor a.rotateRight(22)
                val first = h + sum1 + choice + SHA256_K[index] + schedule[index]
                val second = sum0 + majority
                h = g
                g = f
                f = e
                e = d + first
                d = c
                c = b
                b = a
                a = first + second
            }
            state[0] += a
            state[1] += b
            state[2] += c
            state[3] += d
            state[4] += e
            state[5] += f
            state[6] += g
            state[7] += h
        }
        return ByteArray(32) { index -> (state[index / 4] ushr (24 - index % 4 * 8)).toByte() }
    }

    private fun ByteArray.uint(offset: Int): Int =
        (this[offset].toInt() and 0xff shl 24) or
            (this[offset + 1].toInt() and 0xff shl 16) or
            (this[offset + 2].toInt() and 0xff shl 8) or
            (this[offset + 3].toInt() and 0xff)

    private const val DEFAULT_BASE_URL = "https://comix.li"
    private const val PORTAL_URL = "https://mycomix.info/"
    private const val KEY_SIZE = 1024
    private val PORTAL_DOMAIN = Regex("https://comix\\.[a-z]{2,6}(?=/|\"|')")
    private val SECURE_SCRIPT = Regex("(?:href|src)=\"([^\"]*secure-[^\"]+\\.js)\"")
    private val MAIN_SCRIPT = Regex("<script[^>]+src=\"([^\"]*main-[^\"]+\\.js)\"")
    private val SECURE_IMPORT = Regex("from\"\\./(secure-[^\"]+\\.js)\"")
    private val API_SCRIPT = Regex("from\"\\./(apicore-[^\"]+\\.js)\"")
    private val SHA256_K = intArrayOf(
        0x428a2f98, 0x71374491, 0xb5c0fbcf.toInt(), 0xe9b5dba5.toInt(),
        0x3956c25b, 0x59f111f1, 0x923f82a4.toInt(), 0xab1c5ed5.toInt(),
        0xd807aa98.toInt(), 0x12835b01, 0x243185be, 0x550c7dc3,
        0x72be5d74, 0x80deb1fe.toInt(), 0x9bdc06a7.toInt(), 0xc19bf174.toInt(),
        0xe49b69c1.toInt(), 0xefbe4786.toInt(), 0x0fc19dc6, 0x240ca1cc,
        0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
        0x983e5152.toInt(), 0xa831c66d.toInt(), 0xb00327c8.toInt(), 0xbf597fc7.toInt(),
        0xc6e00bf3.toInt(), 0xd5a79147.toInt(), 0x06ca6351, 0x14292967,
        0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
        0x650a7354, 0x766a0abb, 0x81c2c92e.toInt(), 0x92722c85.toInt(),
        0xa2bfe8a1.toInt(), 0xa81a664b.toInt(), 0xc24b8b70.toInt(), 0xc76c51a3.toInt(),
        0xd192e819.toInt(), 0xd6990624.toInt(), 0xf40e3585.toInt(), 0x106aa070,
        0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
        0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814.toInt(), 0x8cc70208.toInt(),
        0x90befffa.toInt(), 0xa4506ceb.toInt(), 0xbef9a3f7.toInt(), 0xc67178f2.toInt(),
    )
    // NOTE: 2026-12-20 实测 comix.li (build: tqblsl) 的 secure-tqblsl 导出 1088 字节材料（kid=s3e），与双 SHA-256 + 1024B XOR 算法兼容。
    private const val MATERIAL = "wSaeweMYWHY1ng6i7zZqBlV4zslpIYTzPPC/LL8UYXA4aXS+6Naj0Rw9qKBTpn5AW8UT6dKQpdGpAZXB3DH+Iqwitn5OVKX8dDxmFEuIe5UvJwLpCUDhHs4KmDpG634/8FACjNw6KnYhA1uzYt6OmDtWiwUkRWnwWIvhsGN7oLeWsznqevcfrNlD4xz+pJ9Mkv2Vkn4oOqajElhaZSAmfe4rv3axABTEWPNLre+vQ9pBiuypcTSzC9Rg41o6cqgFeJAm4wMO0bnDJQgYd/S1zHADNFWzv83UPwBbmww1YFz5ZNtKSE5d6noABAmv1SxnW9Gw3jCYPwp6vM2bv8Dg2O6HRk5CUaqUEOXFmDTMCCG8ozZT7sdmqRTmGPC1IbDDVcusxuumFpitxGM8uICcRduoOhkVr70zqFr6RaY43K2s19QAUmx3IScjup9fn/KjqRH/pRJNkpoCLFTDVNow73OSKxX/CVRt9tItUEi/1NhOUoSNEiNi86COAXWtU8xULfVPKW6IyBJu4yRGSukk60UEAhPcDaJU6rL6ghAi/YoWb86ylGH1Z5g/d6HbqBwmgHCR9m8bjqR/eTjPZcA7gelc2AoALuJ69kOErZQt5ZRQrgWIs0IRyaNSLMYyB2tSOVvm3jmDnZYeArBXQRFWLT17qj8Z4jp5CPGJl9UYg6p0XGF7B5OPMFNWcD+wGWvFvJioQjZSXm5tN21z5Y08VvLoI5R6tY76RxcopKywPAm5N8IkRI4/hCcQp5pWyKXugiayIuh79pzY6wdRWIRYOga6sOPLP+1SNOq6YpqGA5Z7GN91fpYDUtmQjFj9oDZs75v2ly8aMbv97QsdY7EeMGWYAQ8SUmYTyOvLqAiLM0Ih0gfi6Dho+u7Ync04sZqjtjLX6Sshewgol7sfioGow/M71E8Hu5A+wKH/vV1xH3e7/nNEyTch2ezncKlsATdyn1rvEib/xKRwCUUoO/VeJgookW1V1tpoCd+JVJnb1hcHlrWA/nkIZE2+vGg1yM47e2Z2KNoHcELlR6zTdqh/WLturnO3q6NCo3adgBmG6c5vNGchxjrD2R4wWsDmYqZ5OzQdK/dlgUcMberoND2rnUNoBz0fSAdvQuL6ik+1EVQIFH1BSk3UZ4hujAtv+hcPeXOkIpPIZhTl80qcGnrND4YuK+qgYTFfTgQA0SRg9o1dMojPJ1Xzm9TU6HRKqxfHl8wkSgADw7oQirYYhduYF8QRYk0Tn8tYBST3cn/S1RpMdfCO2/j8AxYk1tHy/ZzGoTIuXk2CV4FsbxzRwrugtzKLHHYE2WCqdypsNAys6QQdO7icnmttUhXMTDYUbGvgcHMQy5x7EV3L7I5zCiUb4wDUAegYmOYqG+hy+P3yChaCQavzpsoJhnT3q0xAtLjcsVH/kiLPHt6mWSTmgf0d+MwiZZ2L2xaBzuQ1SEv2ekA="
}
