package app.missu.data.go

import okhttp3.Interceptor
import okhttp3.Response

/**
 * 统一图片代理拦截器，替代旧版 `ComicImageInterceptor`、`AsuraImageInterceptor` 与 `BanshanrenImageInterceptor`。
 *
 * 命中以下任一条件时，将上游图片请求透明改写至本地 Go 核心的 `/proxy/image` 路由，
 * 由 Go 侧统一完成 Referer/UA 注入、搬山人 AES-128-CBC 封面解密与 Asura 分块反拼图：
 * 1. URL fragment 含 Asura 分块 JSON（`#{"tiles":...}`）；
 * 2. 搬山人加密封面（`swiftpipe.net` 下的 `/image/` 路径）；
 * 3. 需要特定 Referer/UA 的漫画图床（`image.kalaimg.top`、`*webtoon-phinf.pstatic.net`、
 *    `cdn.asurascans.com`、`*mycomic.com`、`*biccam.com`）。
 *
 * 非命中请求或原生库未加载环境（JVM 单测）直接透传原请求。
 */
class GoProxyImageInterceptor(
    private val goCore: GoCoreManager,
) : Interceptor {

    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val url = original.url
        val host = url.host.lowercase()
        if (host == "127.0.0.1" || host == "localhost") {
            return chain.proceed(original)
        }

        val sourceId = matchedProxySource(host, url.encodedPath, url.fragment)
            ?: return chain.proceed(original)

        val proxyUrl = goCore.imageProxyUrlOrNull(
            rawUrl = url.toString(),
            referer = original.header("Referer").orEmpty(),
            sourceId = sourceId,
        ) ?: return chain.proceed(original)

        val rewritten = original.newBuilder()
            .url(proxyUrl)
            .removeHeader("Referer")
            .removeHeader("Host")
            .build()
        return chain.proceed(rewritten)
    }

    private fun matchedProxySource(host: String, encodedPath: String, fragment: String?): String? {
        val trimmedFragment = fragment?.trimStart()
        if (trimmedFragment != null && trimmedFragment.startsWith("{") && trimmedFragment.contains("\"tiles\"")) {
            return "asura"
        }
        return when {
            host.endsWith("swiftpipe.net") && encodedPath.startsWith("/image/") -> "banshanren"
            host == "image.kalaimg.top" -> "kalam"
            host.endsWith("webtoon-phinf.pstatic.net") -> "webtoons"
            host == "cdn.asurascans.com" -> "asura"
            host == "mycomic.com" || host.endsWith(".mycomic.com") ||
                host == "biccam.com" || host.endsWith(".biccam.com") -> "mycomic"
            else -> null
        }
    }
}
