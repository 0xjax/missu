package app.missu.data.api

/**
 * 记住的账号凭据。由 App 侧用 Keystore 加密实现，供 Go 核心引擎在 401 时按需读取或清理。
 */
interface CredentialsProvider {
    fun load(): Pair<String, String>?

    /** 凭据失效（重登被拒）时清掉，避免每次启动/每次请求都白试。 */
    fun clear()
}
