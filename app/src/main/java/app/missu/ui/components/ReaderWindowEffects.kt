package app.missu.ui.components

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.pm.ActivityInfo
import android.view.WindowManager
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import app.missu.data.store.ReaderOrientation

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}

/**
 * 阅读器窗口级系统效果：屏幕常亮、应用内阅读亮度覆盖、屏幕方向偏好、系统栏图标明暗适配与沉浸显隐。
 * 所有修改均在离开组合时严格恢复原值，不污染应用其余页面或系统设置。
 */
@Composable
fun ReaderWindowEffects(
    keepScreenOn: Boolean,
    brightnessPercent: Int,
    orientation: ReaderOrientation = ReaderOrientation.AUTO,
    lightCanvas: Boolean? = null,
    immersiveSystemBars: Boolean = false,
) {
    val context = LocalContext.current
    val view = LocalView.current
    val activity = remember(context) { context.findActivity() }
    val window = activity?.window

    // 记录进入阅读器时的原始窗口与方向状态，退出时一次性恢复。
    DisposableEffect(activity, window) {
        if (activity == null || window == null) return@DisposableEffect onDispose {}
        val originalBrightness = window.attributes.screenBrightness
        val originalOrientation = activity.requestedOrientation
        val controller = WindowCompat.getInsetsController(window, view)
        val originalLightStatus = controller.isAppearanceLightStatusBars
        val originalLightNav = controller.isAppearanceLightNavigationBars
        onDispose {
            window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            window.attributes = window.attributes.apply {
                screenBrightness = originalBrightness
            }
            activity.requestedOrientation = originalOrientation
            controller.isAppearanceLightStatusBars = originalLightStatus
            controller.isAppearanceLightNavigationBars = originalLightNav
            controller.show(WindowInsetsCompat.Type.systemBars())
        }
    }

    LaunchedEffect(activity, orientation) {
        if (activity == null) return@LaunchedEffect
        val target = when (orientation) {
            ReaderOrientation.AUTO -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
            ReaderOrientation.PORTRAIT -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT
            ReaderOrientation.LANDSCAPE -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        }
        if (activity.requestedOrientation != target) {
            activity.requestedOrientation = target
        }
    }

    LaunchedEffect(window, keepScreenOn) {
        if (window == null) return@LaunchedEffect
        if (keepScreenOn) {
            window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        } else {
            window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    LaunchedEffect(window, brightnessPercent) {
        if (window == null) return@LaunchedEffect
        val target = if (brightnessPercent < 0) {
            WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE
        } else {
            (brightnessPercent.coerceIn(5, 100) / 100f)
        }
        window.attributes = window.attributes.apply {
            screenBrightness = target
        }
    }

    LaunchedEffect(window, view, lightCanvas) {
        if (window == null || lightCanvas == null) return@LaunchedEffect
        val controller = WindowCompat.getInsetsController(window, view)
        controller.isAppearanceLightStatusBars = lightCanvas
        controller.isAppearanceLightNavigationBars = lightCanvas
    }

    LaunchedEffect(window, view, immersiveSystemBars) {
        if (window == null) return@LaunchedEffect
        val controller = WindowCompat.getInsetsController(window, view)
        controller.systemBarsBehavior =
            WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        if (immersiveSystemBars) {
            controller.hide(WindowInsetsCompat.Type.systemBars())
        } else {
            controller.show(WindowInsetsCompat.Type.systemBars())
        }
    }
}
