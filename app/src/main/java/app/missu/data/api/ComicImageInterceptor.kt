package app.missu.data.api

import okhttp3.Interceptor
import okhttp3.Response

class ComicImageInterceptor : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val request = original.newBuilder()
            .apply {
                if (original.url.host == "cdn.asurascans.com") {
                    header("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                }
                if (original.header("Referer") == null) {
                    imageReferer(original.url.host)?.let { header("Referer", it) }
                }
            }
            .build()
        return chain.proceed(request)
    }

    private fun imageReferer(host: String): String? = when {
        host == "image.kalaimg.top" -> "https://image.kalaimg.top/"
        host.endsWith("webtoon-phinf.pstatic.net") -> "https://www.webtoons.com/"
        host == "cdn.asurascans.com" -> "https://asurascans.com/"
        host == "mycomic.com" || host.endsWith(".mycomic.com") ||
            host == "biccam.com" || host.endsWith(".biccam.com") -> "https://mycomic.com/cn"
        else -> null
    }
}
