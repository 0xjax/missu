package app.missu.data.go

/**
 * Android 宿主侧回调契约，由 Go 核心引擎通过 JNI 反向调用。
 *
 * CRITICAL: 方法名与签名与 `bridge-android/jni_bridge.c` 严格绑定，不可随意改名或增删参数；
 * `app/proguard-rules.pro` 必须保持本接口及其实现类不被 R8 混淆或裁剪。
 */
interface GoCoreCallback {
    fun verifyChallenge(requestJson: String): String
    fun loadCredentials(): String
    fun clearCredentials()
    fun syncCookiesToWebView(cookiesJson: String)
}

/**
 * `libmissucore.so` 的 JNI 入口。
 *
 * CRITICAL: 类名与 `@JvmStatic external` 方法签名与 `bridge-android/jni_bridge.c` 中的
 * `Java_app_missu_data_go_GoCoreNative_*` 符号严格一一对应。
 */
object GoCoreNative {
    init {
        System.loadLibrary("missucore")
    }

    @JvmStatic
    external fun startCore(configJson: String, callback: GoCoreCallback): String

    @JvmStatic
    external fun stopCore()

    @JvmStatic
    external fun setContentLanguage(lang: String)

    @JvmStatic
    external fun syncCookiesFromWebView(cookiesJson: String)

    @JvmStatic
    external fun exportCookies(rawUrl: String): String
}
