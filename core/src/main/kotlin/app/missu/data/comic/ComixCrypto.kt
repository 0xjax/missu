package app.missu.data.comic

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.net.URI
import java.util.Base64

internal object ComixCrypto {
    @Volatile
    private var material = ComixMaterial(Base64.getDecoder().decode(MATERIAL), "x58")
    private val refreshMutex = Mutex()

    suspend fun refresh(client: ComicHttpClient) = refreshMutex.withLock {
        val home = client.get("https://comix.to/", referer = "https://comix.to")
        val mainPath = (MAIN_SCRIPT.find(home) ?: error("Missing Comix main script")).groupValues[1]
        val mainUrl = URI("https://comix.to/").resolve(mainPath).toString()
        val main = client.get(mainUrl, referer = "https://comix.to/")
        val apiPath = (API_SCRIPT.find(main) ?: error("Missing Comix API script")).groupValues[1]
        val apiUrl = URI(mainUrl).resolve(apiPath).toString()
        val updated = ComixMaterialParser.parse(client.get(apiUrl, referer = mainUrl))
        material = updated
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

    fun decrypt(value: String): String {
        val encrypted = Base64.getDecoder().decode(value.replace('-', '+').replace('_', '/'))
        require(encrypted.size >= 2) { "Invalid Comix payload" }
        val rotation = ((encrypted[0].toInt() and 0xff shl 8) or (encrypted[1].toInt() and 0xff)) % KEY_SIZE
        val key = material.bytes.copyOfRange(64, material.bytes.size)
        require(key.size == KEY_SIZE) { "Invalid Comix key material" }
        return String(
            encrypted.copyOfRange(2, encrypted.size).mapIndexed { index, byte ->
                (byte.toInt() xor key[(index + rotation) % KEY_SIZE].toInt()).toByte()
            }.toByteArray(),
            Charsets.UTF_8,
        )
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

    private const val KEY_SIZE = 1024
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
    private const val MATERIAL = "PY6noHo3255nSLZMNLZQjiiKzcgA8mzzpo8brkCcswfi83sDpCMGSaDDEvIYHdhI7w9B7U1kp+ssRRBLKVSjYT+O1u5WW9ONZjkKwVFFiR/mPthZ1nib7wRlRn9eIASrHoPQH9t5bo4l1nVmtjQirzWep1SHzjC9nblAKQo1doMlcfSORtns70ZJvVy+tHHpTPw/bWp8dDXek2ZMocRhbNQ3P4oigZ29EKWqpE9JWr3PSjLIleM+qGT+1/PxusP5TnFuQwokfo2D/8BMjQa/Lz7Z83b/PrtiqsuL3ILZEel9L+OWZnfb4QUoZi7Bm+XVk9Mkr/vm8dfU0QnDfYl98JGBUZPH1X321GrFNhv9R0veOyZ4ZlCsXGsVipD4Nhoa2gtjKHaQQPUzctLxgXCGF30ROVSZDoNP8YejdH/sYDRt+nz2/kN8lYgDp82cbErdomtTeEH9HZSp7lqrig3yRsG8VJ850hOIsX3md5d+DrSEZJe9H7UahNscMcs7CKhXBGqVjmy+GPvoDl9DMdWFTDNVAQXLAHvhm06WDuICTD/FIbH49BwS56CLGQVa/x9u5V7SsiGp2+rcj/+zkRXXxd3xzf3WzTVZEjvVG//Uy/ZXM8cvhrjqPQOR/LRgwKdI28MgUc20iMfR3hvJHOlrIYtYKG6cWF2VLS3QNx9bPP58EOBYkdzFGgeb8d4KS474+5xlUHOKc5rSi9sLvGKOk5CymSkz4W0frNO2iJZT7njnAaBKCBdT/TSQ2AAoXFBhzIcMT9OSh2ACmYifmGJb1v5yiBzL/H5/tPwRUcIld+n8MVvho5foAGlZ/mzBn6e3fIUOHn3Ca0AzoZIuvsnqOdAlsfcq1z9VHsJvvIVzlGV3P/8ITr7cFZ0H3QBrIclDEB6uYC+v+d5Zq+z4TmgFXkztM1GDjTRgGAs6hPePxogf5K5KzcruCWRK7gnRYqYmJTF4KrA4ixOexPJTHxnhcgc+AUXEjoE0E9SfDABFYDQLx/P1qtZg/Nwlf9M2T2NTpLv35wlQbm8t+MTGVhQzP2pspo8QWvkPZi81dsfY+6396A7rSpGRVyQ61J2Nr56tEQx47AFF7vH0+Hfeep9KDRo8KBA//6wuqdrQpcsZ8iYsV7nZxfWo9/imkmoebS8KL5E4Cu420pqFF8bzOR/89Pc0P9HML+01PuM9pd09Wiohd13JXux5/ylXNO00lwkoUauroM3+ueo9NeYRqwl4DTMkh7MuX5mmKGROOitWygPcOPeVDtWFQjSxeh3WKPrv121bDAeYsV51YtDxxjW5WmA0sf9u9BuHOZR31ZSJfGJT2DhWOywTbIJfchcoPlGct0WGXtP/exJ5p6UqdQz5GJIGbZOtvd0rnLbLd+YifRjwaFuOEFP1xeuDWQ0Ez/OID3B2oEH0RsRrW2QQlhxdkrLAx9zfqstcatPxkgN3ylE="
}
