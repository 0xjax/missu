package app.missu.data.api

import android.content.Context
import app.missu.data.go.GoCoreManager
import app.missu.data.store.CredentialStore

/**
 * App 侧 Go 核心引擎装配：将 Keystore 加密凭据与 WebView 人机验证浮层注入 [GoCoreManager]。
 */
fun createGoCoreManager(context: Context, challenge: ChallengeHandler): GoCoreManager {
    val credentials = CredentialStore(context.applicationContext)
    return GoCoreManager(
        context = context.applicationContext,
        challengeHandler = challenge,
        // NOTE: 只在受保护请求返回 401 时由 Go 核心按需读取或清理。
        credentialsProvider = object : CredentialsProvider {
            override fun load(): Pair<String, String>? = credentials.load()

            override fun clear() = credentials.clear()
        },
    )
}
