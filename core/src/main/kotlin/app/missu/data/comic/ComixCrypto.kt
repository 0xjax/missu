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
    private var material = ComixMaterial(Base64.getDecoder().decode(MATERIAL), "ctp")
    private val refreshMutex = Mutex()

    /**
     * 尝试在线刷新 Comix 域名与签名材料；当站点改用 VM 混淆（secure-*.js）无法在纯 JVM 静态解析时
     * 返回 false，由调用方保留原始 HTTP 403 状态语义，不抛出模糊异常。
     */
    suspend fun tryRefresh(client: ComicHttpClient): Boolean = runCatching {
        refresh(client)
        true
    }.getOrDefault(false)

    suspend fun refresh(client: ComicHttpClient) = refreshMutex.withLock {
        val base = resolveBaseUrl(client)
        val home = client.get("$base/", referer = base)
        val mainPath = (MAIN_SCRIPT.find(home) ?: error("Missing Comix main script")).groupValues[1]
        val mainUrl = URI("$base/").resolve(mainPath).toString()
        val main = client.get(mainUrl, referer = "$base/")
        val apiPath = (API_SCRIPT.find(main) ?: error("Missing Comix API script")).groupValues[1]
        val apiUrl = URI(mainUrl).resolve(apiPath).toString()
        val updated = ComixMaterialParser.parse(client.get(apiUrl, referer = mainUrl))
        activeBaseUrl = base
        material = updated
    }

    private suspend fun resolveBaseUrl(client: ComicHttpClient): String {
        val current = activeBaseUrl
        val currentHome = runCatching { client.get("$current/", referer = current) }.getOrNull()
        if (currentHome != null && MAIN_SCRIPT.containsMatchIn(currentHome)) return current
        val portal = runCatching { client.get(PORTAL_URL, referer = PORTAL_URL) }.getOrNull().orEmpty()
        val discovered = PORTAL_DOMAIN.findAll(portal)
            .map { it.value.trimEnd('/') }
            .distinct()
            .firstOrNull { candidate ->
                val html = runCatching { client.get("$candidate/", referer = candidate) }.getOrNull()
                html != null && MAIN_SCRIPT.containsMatchIn(html)
            }
        if (discovered != null) {
            activeBaseUrl = discovered
            return discovered
        }
        return current
    }

    fun sign(path: String, params: List<Pair<String, String>>): String {
        val canonical = params.sortedBy { it.first }
            .joinToString("&") { (name, value) -> "$name=$value" }
        val input = if (canonical.isEmpty()) path else "$path?$canonical"
        val current = material
        val inner = sha256(current.bytes.copyOfRange(0, 32), input.toByteArray())
        val hash = Base64.getUrlEncoder().withoutPadding()
            .encodeToString(sha256(current.bytes.copyOfRange(32, 64), inner))
        return "${current.keyId}.${hash.take(16)}"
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
    private val MAIN_SCRIPT = Regex("<script[^>]+src=\"([^\"]*main-[^\"]+\\.js)\"")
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
    // NOTE: 2026-12 实测 comix.li 的 secure-tpuzcu 导出 1088 字节材料（kid=ctp），与旧版双 SHA-256 + 1024B XOR 算法兼容。
    private const val MATERIAL = "DG726WF2LPMVbFQlIsASzVPp7JtnS0zCM5SfvMafUIDiCEoSi2a6gIAZyUQ+TJgqTnzPtbn7qMV5a/Og06NIAQ5wJXz9Vz2VUV0f3Pne0EoeV0RDK4m1opo6sFNezmYKkp8BU6sfrr4DPtv6N1qPkl5NF6Z2mM9BV51TN8ZzPeXyBUfZNrFpBeDRgWgYFmb8xE3k6N7/dWp3+zNZUjekuJ5a3u1StBvaUGRywQtLkVTcnqVX4wqy2YxCQALZIOyEnt8vBX+JirsXCXmE6wbBi3vOmsjcFFoF4MGt8NTPjthcBc/PQwHNL+j8v4plO462os7mqO6myvc33g3y3UJjwQ4CKbMG2VPDWmyfUMg95URFz8Vam7rz/RVmy8NRPUh6KMH/n5CpTqN9z/d5XWa4OJUXMytF03jxO6aXX1XjxffSxRAQ6C7v1girZIiiinIjouh73ZaJERPeyzY7WBXuP9LLiEyfX+MePCZUndPM5atNPj3SZbdMaGnaSutX4ZEYLaxhGhdDpq9DfBo/gfPMKFKXWLuxhMA0oSoyUbuLtyQIxAPvCyONxRAoiZw8zXG4S8A/n2/O3NY7XIFuxmR7ToHzkach9+pnrEjPcrKkYDKLkDjIakX3zyipitTq8a1tG8wHkWKvboHfwNESATH7YU/96CjHNcBgI/rhZEgAD54lWAtgGM4dYmVqTBLxUE+0d6rkkh48kYaJbzd0kUj6ekRt9Cef9Ta90GeUgfmvltpoqP2sx3noTzFdA2RfulhaHrJClfWmL+gu9j2So7McgLpCr7kgfPtH0cyf9WWgXPqJfptcs570ZaWzso3+DJGxZj4ZpPDfEoPIQQVtj2yF2b0TqAoXML4hqSucNTds5yRgIQaFiEFeRJ5YgoT6DwHEoAlX3s+HSGyP5rlFyjIf6lRtHcy6Omc22EeHOZDB3DmA8C8NsUc9gVeLLs+pFou7ycFJc0n2LHCKS//q+xU4UyJftD1kitc/q1f/Q6gm4OUQLF7qlZfSLNBA4f1LOj02BYYUE8NY8BUKx+MgXqFbmBBW9mS8VcnIBmHWBqfiABM45Rqtrzn0tYA/ffdNJ4kaJino21UMA5O5jG/KktOAw+LcU0242D/pTzsKxZoetfyY5Y2ixvPXaKWEYT9Zv3513oQmGBoa8qGCRb61di80gRQtKxHVqGMhpFrwZcZHHUBDlTGjrL/+Vr/QZygMIbifzLB4quw7V7EFMACpFODStEIOhNxONzniS//i9TdZeZ3svptKYsQjpvy263ARkG03LU++INqNj+yMqgSgc/YVKchDof9SkWJ/IN2NkVl1AxUgnvptIbqI0seNQoDqdiXOWn337MXg6G5lBuUz5i4A/jvGtvH+avuN3fftUvtgg9ynQXSe7Mk7apLEOVSQ66XHqgmm9Nul7zxUf0/fbKbj7cwZzHnLpkwgQPTJuyBIJsY="
}
