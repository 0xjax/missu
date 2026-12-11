package app.missu.data.video

import app.missu.data.api.ChallengeHandler
import app.missu.data.comic.ComicHttpClient
import okhttp3.CookieJar
import okhttp3.OkHttpClient

/**
 * 构建非 MissAV 的多源视频仓库；MissAV 继续由 `MissavApi` 提供完整目录、账号与片单能力。
 */
fun createVideoRepository(
    baseClient: OkHttpClient,
    cookieJar: CookieJar,
    challenge: ChallengeHandler,
): VideoRepository {
    fun client() = ComicHttpClient(baseClient, cookieJar, challenge)

    val movieExclusions = setOf("动漫", "里番", "福利", "伦理", "理论", "写真", "成人", "解说")

    return VideoRepository(
        listOf(
            // L2-1：影视剧集
            MacCmsVideoApi(
                source = VideoSource.BAOFENG,
                client = client(),
                excludedClassKeywords = movieExclusions,
            ),
            MacCmsVideoApi(
                source = VideoSource.LIANGZI,
                client = client(),
                excludedClassKeywords = movieExclusions,
            ),
            MacCmsVideoApi(
                source = VideoSource.FEIFAN,
                client = client(),
                excludedClassKeywords = movieExclusions,
            ),
            MacCmsVideoApi(
                source = VideoSource.ZY360,
                client = client(),
                excludedClassKeywords = movieExclusions,
            ),
            // L2-2：番剧动画（仅开放动漫类目，排除里番）
            MacCmsVideoApi(
                source = VideoSource.MODU_ANIME,
                client = client(),
                allowedClassIds = setOf("1", "2", "3", "4", "5"),
                excludedClassKeywords = setOf("里番", "伦理", "福利"),
            ),
            MacCmsVideoApi(
                source = VideoSource.ZY360_ANIME,
                client = client(),
                allowedClassIds = setOf("38", "39", "40"),
                excludedClassKeywords = setOf("里番", "伦理", "福利"),
            ),
            // L2-3：纪录与公开课
            CctvVideoApi(client()),
            NatureDocumentaryApi(VideoSource.CURATED_DOC, client(), docClassId = "20"),
            NasaVideoApi(client()),
            TedVideoApi(client()),
            ArchiveVideoApi(client()),
            // L2-4：成人影片（Hanime1；MissAV 由独立 MissavApi 承载）
            Hanime1VideoApi(client()),
        ),
    )
}
