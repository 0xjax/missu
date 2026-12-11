package app.missu.data.comic

import app.missu.data.api.ChallengeException
import app.missu.data.api.ChallengeHandler
import app.missu.data.api.ChallengeKind
import app.missu.data.api.ChallengeRequest
import app.missu.data.api.HttpStatusException
import app.missu.data.api.SourceConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.CookieJar
import okhttp3.FormBody
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.util.concurrent.TimeUnit

class ComicHttpClient(
    baseClient: OkHttpClient,
    cookieJar: CookieJar,
    private val challenge: ChallengeHandler? = null,
    private val userAgent: String = SourceConfig.DEFAULT_USER_AGENT,
    private val challengeKind: ChallengeKind = ChallengeKind.CLOUDFLARE,
) {
    private val client = baseClient.newBuilder()
        .cookieJar(cookieJar)
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .followRedirects(true)
        .build()

    suspend fun get(
        url: String,
        referer: String? = null,
        accept: String = "text/html,application/xhtml+xml,application/json",
        headers: Map<String, String> = emptyMap(),
    ): String = execute(url, referer, accept) { builder ->
        builder.apply { headers.forEach { (name, value) -> header(name, value) } }
    }

    suspend fun postForm(
        url: String,
        fields: Map<String, String>,
        referer: String? = null,
        accept: String = "text/html,application/xhtml+xml,application/json",
        headers: Map<String, String> = emptyMap(),
    ): String = execute(url, referer, accept) { builder ->
        val body = FormBody.Builder()
            .apply { fields.forEach { (name, value) -> add(name, value) } }
            .build()
        builder.apply { headers.forEach { (name, value) -> header(name, value) } }.post(body)
    }

    suspend fun postJson(
        url: String,
        json: String = "{}",
        referer: String? = null,
    ): String = execute(url, referer, "application/json") { builder ->
        builder.post(json.toRequestBody("application/json".toMediaType()))
    }

    private suspend fun execute(
        url: String,
        referer: String?,
        accept: String,
        method: (Request.Builder) -> Request.Builder,
    ): String = withContext(Dispatchers.IO) {
        var verified = false
        repeat(REQUEST_ATTEMPTS) {
            val request = method(
                Request.Builder()
                    .url(url)
                    .header("User-Agent", userAgent)
                    .header("Accept", accept)
                    .header("Accept-Language", SourceConfig.acceptLanguage())
                    .apply { referer?.let { header("Referer", it) } },
            ).build()
            client.newCall(request).execute().use { response ->
                val body = response.body.string()
                val challengeRequest = challengeFor(url, response, body)
                if (challengeRequest != null) {
                    if (verified) throw ChallengeException()
                    val handler = challenge ?: throw ChallengeException()
                    val result = handler.verify(challengeRequest)
                    if (!result.passed) throw ChallengeException()
                    // COMIX_WAF 验证页跳转回站点首页 HTML，不能当作原 API 的 JSON 返回，必须带新 Cookie 重试原请求。
                    if (challengeRequest.kind != ChallengeKind.COMIX_WAF) {
                        result.html?.takeIf { it.isNotBlank() }?.let { return@withContext it }
                    }
                    verified = true
                } else {
                    if (!response.isSuccessful) throw HttpStatusException(response.code, body)
                    return@withContext body
                }
            }
        }
        throw ChallengeException()
    }

    private fun challengeFor(url: String, response: okhttp3.Response, body: String): ChallengeRequest? {
        if (response.code == 403 && body.contains("\"captcha_required\"")) {
            val base = url.toHttpUrlOrNull()
            val path = COMIX_WAF_PATH.find(body)?.groupValues?.get(1)?.takeIf { it.startsWith("/") }
                ?: "/@waf/challenge"
            val challengeUrl = if (base != null) {
                "${base.scheme}://${base.host}${if (base.port != 443 && base.port != 80) ":${base.port}" else ""}$path"
            } else {
                url
            }
            return ChallengeRequest(challengeUrl, ChallengeKind.COMIX_WAF)
        }
        if (response.isChallenge(body)) {
            return ChallengeRequest(url, challengeKind)
        }
        return null
    }

    private fun okhttp3.Response.isChallenge(body: String): Boolean =
        header("cf-mitigated") == "challenge" ||
            CHALLENGE_TITLE.containsMatchIn(body) ||
            body.contains("window._cf_chl_opt") ||
            (challengeKind == ChallengeKind.ACCESS_BUTTON && ACCESS_TITLE.containsMatchIn(body))

    private companion object {
        const val REQUEST_ATTEMPTS = 2
        val CHALLENGE_TITLE = Regex(
            "<title>\\s*(?:Just a moment\\.{0,3}|请稍候[….]*|請稍候[….]*)\\s*</title>",
            RegexOption.IGNORE_CASE,
        )
        val ACCESS_TITLE = Regex("<title>\\s*安全验证\\s*</title>")
        val COMIX_WAF_PATH = Regex("\"challenge\"\\s*:\\s*\"([^\"]+)\"")
    }
}
