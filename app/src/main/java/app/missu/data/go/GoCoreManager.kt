package app.missu.data.go

import android.content.Context
import android.util.Log
import android.webkit.CookieManager
import app.missu.data.api.ChallengeException
import app.missu.data.api.ChallengeHandler
import app.missu.data.api.ChallengeKind
import app.missu.data.api.ChallengeRequest
import app.missu.data.api.CredentialsProvider
import app.missu.data.api.HttpStatusException
import app.missu.data.api.InvalidCredentialsException
import app.missu.data.api.SessionExpiredException
import app.missu.data.api.SourceConfig
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * 本地 Go 核心引擎（`libmissucore.so`）的生命周期与回环 HTTP 客户端管理器。
 *
 * - 懒启动：首次业务请求或图片代理命中时通过 JNI 启动 `127.0.0.1:<port>` 本地服务，不阻塞应用首帧；
 * - 鉴权：所有 `/api/` 请求携带随机 `X-Missu-Token`，`/proxy/` 携带 `?t=`；
 * - 回调：承接人机验证、凭据读取/清理与 Cookie 双向同步；
 * - 错误映射：将 Go 冻结的 `ErrorCode` 1:1 映射回既有 Kotlin 异常体系。
 */
class GoCoreManager(
    context: Context,
    private val challengeHandler: ChallengeHandler,
    private val credentialsProvider: CredentialsProvider,
) {
    private val appContext = context.applicationContext
    private val startLock = Any()

    @Volatile
    private var endpoint: Endpoint? = null

    /**
     * 专用于与本机 `127.0.0.1` Go 核心通信的客户端：不挂外部图片拦截器与 WebView CookieJar，
     * 读取超时放宽至 3 分钟，避免人工完成 Cloudflare/WAF 验证或拉取大章节列表时本地连接提前超时。
     */
    private val localClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(5, TimeUnit.SECONDS)
        .writeTimeout(30, TimeUnit.SECONDS)
        .readTimeout(180, TimeUnit.SECONDS)
        .callTimeout(0, TimeUnit.SECONDS)
        .build()

    private val callback = object : GoCoreCallback {
        override fun verifyChallenge(requestJson: String): String =
            handleVerifyChallenge(requestJson)

        override fun loadCredentials(): String {
            val pair = runCatching { credentialsProvider.load() }.getOrNull() ?: return ""
            return buildJsonObject {
                put("email", pair.first)
                put("password", pair.second)
            }.toString()
        }

        override fun clearCredentials() {
            runCatching { credentialsProvider.clear() }
        }

        override fun syncCookiesToWebView(cookiesJson: String) {
            applyCookiesToWebView(cookiesJson)
        }
    }

    init {
        SourceConfig.onLanguageChanged = { lang ->
            setContentLanguage(lang)
        }
    }

    val baseUrl: String
        get() = ensureStarted().baseUrl

    val token: String
        get() = ensureStarted().token

    /** 同步站点内容语言到已启动的 Go 核心引擎；未启动或在纯 JVM 单测环境中静默跳过。 */
    fun setContentLanguage(lang: String) {
        if (endpoint == null) return
        runCatching { GoCoreNative.setContentLanguage(lang) }
            .onFailure { Log.w(TAG, "setContentLanguage ignored: ${it.message}") }
    }

    /** 构造本地图片代理 URL（对齐 `core-go/pkg/mediaproxy/url.go`）；原生库不可用时返回 null 以便安全降级。 */
    fun imageProxyUrlOrNull(
        rawUrl: String,
        referer: String = "",
        sourceId: String = "",
    ): String? {
        val ep = runCatching { ensureStarted() }.getOrNull() ?: return null
        val builder = ep.baseUrl.toHttpUrl().newBuilder()
            .addPathSegments("proxy/image")
            .addQueryParameter("t", ep.token)
            .addQueryParameter("u", rawUrl)
        if (referer.isNotBlank()) builder.addQueryParameter("r", referer)
        if (sourceId.isNotBlank()) builder.addQueryParameter("s", sourceId)
        return builder.build().toString()
    }

    suspend fun getJson(
        pathSegments: List<String>,
        query: List<Pair<String, String>> = emptyList(),
    ): JsonElement = executeRequest(
        method = "GET",
        pathSegments = pathSegments,
        query = query,
        body = null,
    )

    suspend fun postJson(
        pathSegments: List<String>,
        body: JsonObject = buildJsonObject {},
        query: List<Pair<String, String>> = emptyList(),
    ): JsonElement = executeRequest(
        method = "POST",
        pathSegments = pathSegments,
        query = query,
        body = body,
    )

    suspend fun putJson(
        pathSegments: List<String>,
        body: JsonObject = buildJsonObject {},
        query: List<Pair<String, String>> = emptyList(),
    ): JsonElement = executeRequest(
        method = "PUT",
        pathSegments = pathSegments,
        query = query,
        body = body,
    )

    suspend fun deleteJson(
        pathSegments: List<String>,
        query: List<Pair<String, String>> = emptyList(),
    ): JsonElement = executeRequest(
        method = "DELETE",
        pathSegments = pathSegments,
        query = query,
        body = null,
    )

    fun stop() {
        synchronized(startLock) {
            if (endpoint != null) {
                runCatching { GoCoreNative.stopCore() }
                endpoint = null
            }
        }
    }

    private fun ensureStarted(): Endpoint {
        endpoint?.let { return it }
        synchronized(startLock) {
            endpoint?.let { return it }
            val dataDir = File(appContext.filesDir, "go-core").apply { mkdirs() }
            val configJson = buildJsonObject {
                put("dataDir", dataDir.absolutePath)
                put("contentLanguage", SourceConfig.contentLanguage)
                put("userAgent", SourceConfig.DEFAULT_USER_AGENT)
            }.toString()

            val infoJson = GoCoreNative.startCore(configJson, callback)
            val obj = Json.parseToJsonElement(infoJson).asObjectOrNull()
                ?: throw IOException("Invalid Go core start info")
            val started = Endpoint(
                baseUrl = obj.str("baseUrl").trimEnd('/'),
                token = obj.str("token"),
            )
            if (started.baseUrl.isBlank() || started.token.isBlank()) {
                throw IOException("Go core returned empty baseUrl or token")
            }
            endpoint = started
            return started
        }
    }

    private suspend fun executeRequest(
        method: String,
        pathSegments: List<String>,
        query: List<Pair<String, String>>,
        body: JsonObject?,
    ): JsonElement = withContext(Dispatchers.IO) {
        val ep = ensureStarted()
        val urlBuilder = ep.baseUrl.toHttpUrl().newBuilder()
        pathSegments.forEach { segment ->
            if (segment.isNotEmpty()) urlBuilder.addPathSegment(segment)
        }
        query.forEach { (key, value) ->
            urlBuilder.addQueryParameter(key, value)
        }

        val requestBody = body?.toString()?.toRequestBody(JSON_MEDIA_TYPE)
        val request = Request.Builder()
            .url(urlBuilder.build())
            .header(HEADER_TOKEN, ep.token)
            .method(method, requestBody)
            .build()

        val call = localClient.newCall(request)
        try {
            call.execute().use { response ->
                val rawBody = response.body.string()
                val root = runCatching { Json.parseToJsonElement(rawBody).asObjectOrNull() }.getOrNull()
                    ?: throw if (response.isSuccessful) {
                        IOException("Malformed JSON from Go core")
                    } else {
                        HttpStatusException(response.code, rawBody.take(256))
                    }

                if (root.bool("ok")) {
                    root["data"] ?: JsonNull
                } else {
                    throw mapApiError(root.objOrNull("error"), response.code, rawBody)
                }
            }
        } catch (error: CancellationException) {
            call.cancel()
            throw error
        }
    }

    private fun mapApiError(errorObj: JsonObject?, fallbackStatus: Int, rawBody: String): Throwable {
        if (errorObj == null) {
            return HttpStatusException(fallbackStatus, rawBody.take(256))
        }
        val code = errorObj.str("code")
        val httpStatus = errorObj.int("httpStatus", 0)
        val detail = errorObj.str("detail")
        return when (code) {
            "CHALLENGE_REQUIRED", "CHALLENGE_CANCELLED" -> ChallengeException()
            "SESSION_EXPIRED" -> SessionExpiredException()
            "INVALID_CREDENTIALS" -> InvalidCredentialsException()
            "HTTP_STATUS" -> HttpStatusException(
                status = if (httpStatus > 0) httpStatus else fallbackStatus,
                body = detail.ifBlank { null },
            )
            "NOT_FOUND" -> HttpStatusException(
                status = if (httpStatus > 0) httpStatus else 404,
                body = detail.ifBlank { null },
            )
            "INVALID_ARGUMENT" -> IllegalArgumentException(detail.ifBlank { "Invalid argument" })
            "UNSUPPORTED" -> UnsupportedOperationException(detail.ifBlank { "Unsupported" })
            "NETWORK_ERROR", "PARSE_EMPTY", "INTERNAL_ERROR" -> IOException(detail.ifBlank { code })
            else -> IOException(detail.ifBlank { code.ifBlank { "HTTP $fallbackStatus" } })
        }
    }

    private fun handleVerifyChallenge(requestJson: String): String {
        val obj = runCatching { Json.parseToJsonElement(requestJson).asObjectOrNull() }.getOrNull()
            ?: return buildJsonObject { put("passed", false) }.toString()

        val url = obj.str("url")
        if (url.isBlank()) {
            return buildJsonObject { put("passed", false) }.toString()
        }
        val kind = when (obj.str("kind")) {
            "ACCESS_BUTTON" -> ChallengeKind.ACCESS_BUTTON
            "COMIX_WAF" -> ChallengeKind.COMIX_WAF
            else -> ChallengeKind.CLOUDFLARE
        }
        val incomingCookies = obj.arr("cookies")
        if (incomingCookies.isNotEmpty()) {
            applyCookiesArrayToWebView(incomingCookies)
        }

        val result = runBlocking {
            challengeHandler.verify(ChallengeRequest(url = url, kind = kind))
        }
        val exportedCookies = if (result.passed) {
            exportWebViewCookies(url)
        } else {
            JsonArray(emptyList())
        }
        return buildJsonObject {
            put("passed", result.passed)
            result.html?.let { put("html", it) }
            if (exportedCookies.isNotEmpty()) {
                put("cookies", exportedCookies)
            }
            put("finalUA", SourceConfig.DEFAULT_USER_AGENT)
        }.toString()
    }

    private fun applyCookiesToWebView(cookiesJson: String) {
        val arr = runCatching { Json.parseToJsonElement(cookiesJson).asArrayOrEmpty() }.getOrNull() ?: return
        applyCookiesArrayToWebView(arr)
    }

    private fun applyCookiesArrayToWebView(cookies: JsonArray) {
        runCatching {
            val manager = CookieManager.getInstance()
            cookies.forEach { element ->
                val item = element.asObjectOrNull() ?: return@forEach
                val name = item.str("name").trim()
                val domain = item.str("domain").trim().trimStart('.')
                if (name.isEmpty() || domain.isEmpty()) return@forEach
                val value = item.str("value")
                val path = item.str("path").ifBlank { "/" }
                val secure = item.bool("secure")
                val httpOnly = item.bool("httpOnly")
                val header = buildString {
                    append(name).append('=').append(value)
                    append("; Domain=").append(domain)
                    append("; Path=").append(path)
                    if (secure) append("; Secure")
                    if (httpOnly) append("; HttpOnly")
                }
                manager.setCookie("https://$domain", header)
            }
            manager.flush()
        }.onFailure {
            Log.w(TAG, "syncCookiesToWebView failed: ${it.message}")
        }
    }

    private fun exportWebViewCookies(url: String): JsonArray = runCatching {
        val manager = CookieManager.getInstance()
        manager.flush()
        val parsedUrl = url.toHttpUrlOrNull() ?: return JsonArray(emptyList())
        val host = parsedUrl.host.lowercase()
        val cookieDomain = host.removePrefix("www.")
        val rawHeader = manager.getCookie(url)
            ?: manager.getCookie("${parsedUrl.scheme}://${parsedUrl.host}/")
            ?: return JsonArray(emptyList())
        val secure = parsedUrl.isHttps

        buildJsonArray {
            rawHeader.split(';').forEach { part ->
                val trimmed = part.trim()
                val eq = trimmed.indexOf('=')
                if (eq <= 0) return@forEach
                val name = trimmed.substring(0, eq).trim()
                val value = trimmed.substring(eq + 1).trim()
                if (name.isEmpty()) return@forEach
                add(
                    buildJsonObject {
                        put("name", name)
                        put("value", value)
                        put("domain", cookieDomain)
                        put("path", "/")
                        put("secure", secure)
                    },
                )
            }
        }
    }.getOrElse {
        Log.w(TAG, "exportWebViewCookies failed: ${it.message}")
        JsonArray(emptyList())
    }

    private data class Endpoint(
        val baseUrl: String,
        val token: String,
    )

    private companion object {
        const val TAG = "GoCoreManager"
        const val HEADER_TOKEN = "X-Missu-Token"
        val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
    }
}
