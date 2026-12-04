package app.missu.data.novel

import app.missu.data.api.ChallengeHandler
import app.missu.data.comic.ComicHttpClient
import okhttp3.CookieJar
import okhttp3.OkHttpClient

fun createNovelRepository(
    baseClient: OkHttpClient,
    cookieJar: CookieJar,
    challenge: ChallengeHandler,
): NovelRepository {
    fun client() = ComicHttpClient(baseClient, cookieJar, challenge)

    return NovelRepository(
        listOf(
            BanshanrenNovelApi(client()),
            Cool18NovelApi(client()),
            AsuraNovelApi(client()),
            IxdzsNovelApi(client()),
            Qb5NovelApi(client()),
            CzbooksNovelApi(client()),
            Shuku52NovelApi(client()),
        ),
    )
}
