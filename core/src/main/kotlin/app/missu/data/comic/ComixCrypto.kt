package app.missu.data.comic

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.net.URI
import java.util.Base64

internal object ComixCrypto {
    @Volatile
    private var material = ComixMaterial(Base64.getDecoder().decode(MATERIAL), "bqr")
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
    private const val MATERIAL = "GrHlf7LP+MszDnF2Tkg2RQflDesqKfIHAJfmRUgrH4mZHuVS40H/fe9Ctsu5BDiFslWQvBjZfHyWlT5mdW3IrNUExXNcMeDKbXURODEbbX19qEZteObnrQbxbup1dA3+zxeG8I/BDO0Xze5mENLWpOs7SPi+bA58kCfs0Z2ALVclLYIItNXge0SAhCN7X1IyFEHrXyaY2z0MN7vViECL9OrFtHTzfTu1ROejkRCgnMlBBW5tm+fws20Xlq3ihhzcpylEMy+KcbaYjDyZmDQX9/ntBGX0rPuo+6c1+a/xKQKnBV8ZMKKf1cdZ455AoArRjo7Wes5s2US9fn0iVSj/xrrP+8vvhQUy8Uo8tect3ZULNeUrsni0OLGvHFACyfrMbnMeDBb+SCzKcLRtnoUIsMiynmT+rbVNJMhvyPS6qAtRUR2R6hCyITvLzVEZkM+f/x7vyxkAZeOvWz2bltYTSK5DSxryJoL5mDHKyHa3gapz0CGdcCsYUcfCSgENCx3MlnfLBQLRGG6rcNVHnbkiaPVH7z7U+t736oY2wh1tNwU4da5KhwERKnzUG7ijhBTj//X/k0SRhSjgZQ/LtRcmdHx14d+p776XYpB5hPWcAkbcm8Y3pr41myJUfxTMZR8VNfH5jdg54a8D27CRNw1LnF09ZbCZwWIdetUmrucbMM5+orTNjQ3kvEzD5gG1ULMammjxomFQJ7g4fLFwcNlwg7hlHwK/8FalDnooHEDkPFkJWwhLGDX9hhJV18rFIyI8RDfgq8byAEV7rce9tzI01bqflycTg1tYKZKH3KfSnqn14crpGF5Tbk5+YsjCI7STT1HMPnm0vJB89syae1NsjYZt8Uf2a8hvgICH1M08g4+nS7rgQyiOZkvA9Jo7mEA1kToVsNy4FrKmyqICeswad1gawDjcfnkkIvEJS0IrlqK9ItEwY/alkx4VxjD2Odf9cZbQVSvOgIjt+ip/49Uc7TmXiMKA4/OuzPNbPdMW7UNzjqAq7z2+G4YkL665ztrInsAC8W40y85PoQpIl6z9jyUuL7n51OyeSOibaeo7MsVxPRQPsdyR33Btw/6OQuf40qySw2BzUBpYGjWerr3qUP2CeTQ83MB7LJwxSrTmJ8r1bO7R30Sf90iLjqpkN9eXhwxCkc7PLRXkX1rwftn0+yfqGVWagaLT1DhSEbFFrNVgOIFl26QOsNFCnpiQGpuxMUMEog8VTIBghETFonQENoMNvfwDGinMVdSx3qd0S7ZzYE+YdjM7LPQnSOODKB2QjUGuWQx+7y1Z4mRhsGy+rQbrbMaHuJwTHM3/49+T4nWJAwY/gh9lCjN85zisWAo97yCEDAMbNz68OSBxocjliwvWYAWkJHWGXnqXR38yKdIJnSb7QlMqHEoE473QhWdRsi6p7F2HkW2LjKjSOfvg8sWJ0xj8KnODCY3s0KZBigM="
}
