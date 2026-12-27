package app.missu.data.api

import android.content.Context
import androidx.compose.runtime.staticCompositionLocalOf
import app.missu.data.article.ArticleRepository
import app.missu.data.go.GoCoreManager
import app.missu.data.go.GoMissavApi
import app.missu.data.go.GoProxyImageInterceptor
import app.missu.data.go.createGoComicRepository
import app.missu.data.go.createGoNovelRepository
import app.missu.data.go.createGoVideoRepository
import app.missu.data.literature.LiteraturePackManager
import app.missu.data.literature.LiteratureRepository
import app.missu.data.store.UsageStatsStore
import okhttp3.OkHttpClient

class AppDependencies(context: Context, challenge: ChallengeHandler) {
    val goCore: GoCoreManager = createGoCoreManager(context, challenge)
    val httpClient = OkHttpClient.Builder()
        .cookieJar(AndroidCookieJar())
        .addInterceptor(GoProxyImageInterceptor(goCore))
        .build()
    val api: MissavApi = GoMissavApi(goCore)
    val comicRepository = createGoComicRepository(goCore)
    val novelRepository = createGoNovelRepository(goCore)
    val videoRepository = createGoVideoRepository(goCore)
    val literatureRepository = LiteratureRepository(LiteraturePackManager.openInitialDatabase(context))
    val literaturePackManager = LiteraturePackManager(context, httpClient, literatureRepository)
    val articleRepository = ArticleRepository(context.applicationContext)
    val usageStats = UsageStatsStore(context.applicationContext)
}

val LocalAppDependencies = staticCompositionLocalOf<AppDependencies> {
    error("AppDependencies is not provided")
}
