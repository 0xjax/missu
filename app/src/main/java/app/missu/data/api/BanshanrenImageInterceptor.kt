package app.missu.data.api

import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import javax.crypto.Cipher
import javax.crypto.spec.IvParameterSpec
import javax.crypto.spec.SecretKeySpec

/**
 * 搬山人加密封面（`b.swiftpipe.net/image/cover/`）的 OkHttp 解密拦截器。
 *
 * NOTE: 站点脚本 `decrypt.worker.js` 对 `<img class="encrypted-image">` 使用 AES-128-CBC/PKCS7：
 * 前 16 字节为 IV，其余字节为密文，明文是标准 WebP/JPEG/PNG；需携带 `https://www.banshanren.com/` Referer。
 */
class BanshanrenImageInterceptor : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val url = original.url
        if (!url.host.endsWith("swiftpipe.net") || !url.encodedPath.startsWith("/image/")) {
            return chain.proceed(original)
        }
        val request = if (original.header("Referer").isNullOrBlank()) {
            original.newBuilder()
                .header("Referer", BANSHANREN_REFERER)
                .build()
        } else {
            original
        }
        val response = chain.proceed(request)
        if (!response.isSuccessful) return response
        val contentType = response.body.contentType() ?: "image/webp".toMediaType()
        val rawBytes = response.use { it.body.bytes() }
        if (rawBytes.size <= IV_SIZE || isPlainImage(rawBytes) || (rawBytes.size - IV_SIZE) % BLOCK_SIZE != 0) {
            return response.newBuilder()
                .removeHeader("Content-Length")
                .header("Content-Length", rawBytes.size.toString())
                .body(rawBytes.toResponseBody(contentType))
                .build()
        }
        val decrypted = runCatching {
            val iv = rawBytes.copyOfRange(0, IV_SIZE)
            val cipherText = rawBytes.copyOfRange(IV_SIZE, rawBytes.size)
            val cipher = Cipher.getInstance("AES/CBC/PKCS5Padding")
            cipher.init(Cipher.DECRYPT_MODE, SECRET_KEY, IvParameterSpec(iv))
            cipher.doFinal(cipherText)
        }.getOrNull() ?: rawBytes
        return response.newBuilder()
            .removeHeader("Content-Length")
            .header("Content-Length", decrypted.size.toString())
            .body(decrypted.toResponseBody(contentType))
            .build()
    }

    private fun isPlainImage(bytes: ByteArray): Boolean {
        if (bytes.size < 12) return false
        val isWebp = bytes[0] == 'R'.code.toByte() &&
            bytes[1] == 'I'.code.toByte() &&
            bytes[2] == 'F'.code.toByte() &&
            bytes[3] == 'F'.code.toByte() &&
            bytes[8] == 'W'.code.toByte() &&
            bytes[9] == 'E'.code.toByte() &&
            bytes[10] == 'B'.code.toByte() &&
            bytes[11] == 'P'.code.toByte()
        val isJpeg = bytes[0] == 0xFF.toByte() && bytes[1] == 0xD8.toByte() && bytes[2] == 0xFF.toByte()
        val isPng = bytes[0] == 0x89.toByte() &&
            bytes[1] == 0x50.toByte() &&
            bytes[2] == 0x4E.toByte() &&
            bytes[3] == 0x47.toByte()
        return isWebp || isJpeg || isPng
    }

    private companion object {
        const val BANSHANREN_REFERER = "https://www.banshanren.com/"
        const val IV_SIZE = 16
        const val BLOCK_SIZE = 16
        val SECRET_KEY = SecretKeySpec("V4@.Tx+uXZn)AiH>".toByteArray(Charsets.UTF_8), "AES")
    }
}
