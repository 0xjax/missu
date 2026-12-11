package app.missu.ui.theme

import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import androidx.annotation.DrawableRes
import app.missu.R
import app.missu.data.store.ColorSource
import app.missu.data.store.LauncherIconStyle

/**
 * 启动器图标：3 种风格 × 5 套主题色共 15 个 `activity-alias`，任意时刻只启用一个（见 AndroidManifest.xml）。
 *
 * NOTE: 为什么是这个机制。桌面枚举的是「带 MAIN/LAUNCHER 的组件」，`<application android:icon>`
 * 只决定读 `ApplicationInfo` 的那些系统界面（应用信息、权限弹窗、分享面板）。所以要让桌面图标
 * 支持换风格与跟色板走，只能把**入口**做成多个 alias，各自带一份 `android:icon`，再用 PackageManager 启停。
 * 启动画面取的是**被启动组件**的图标（`ComponentInfo.getIconResource()`），所以它跟着 alias 一起变。
 *
 * WARNING: 禁用「启动时经过的那个 alias」会结束它所在的 task。所以切换只能在**应用完全不可见
 * 之后**做（见 `MissuRoot` 里的 ProcessLifecycleOwner 观察者）；在前台切的后果是被弹回桌面，
 * 或者正在跑的界面（比如人机验证页）被一起干掉。
 *
 * WARNING: 顺序必须是「先启用新的、再禁用旧的」。反过来会出现「全部被禁用」的瞬间——那等于
 * 应用从桌面上消失。启动时用 [ensureOne] 兜这种情况。
 */
internal object LauncherIcons {

    /**
     * （风格，色板）→ alias 组件名。
     *
     * NOTE: 默认风格（折光丝带 RIBBON）沿用旧的 `.LauncherBrand` 等五个组件名，确保旧版升级无缝衔接。
     * 壁纸取色没有静态图标可用（系统色是运行时按壁纸算的），落到品牌粉。
     */
    fun aliasOf(style: LauncherIconStyle, source: ColorSource): String {
        val stylePrefix = when (style) {
            LauncherIconStyle.RIBBON -> ""
            LauncherIconStyle.OBSIDIAN -> "Obsidian"
            LauncherIconStyle.FOLIO -> "Folio"
        }
        val colorSuffix = when (source) {
            ColorSource.VIOLET -> "Violet"
            ColorSource.BLUE -> "Blue"
            ColorSource.TEAL -> "Teal"
            ColorSource.AMBER -> "Amber"
            ColorSource.WALLPAPER, ColorSource.BRAND -> "Brand"
        }
        return "app.missu.Launcher$stylePrefix$colorSuffix"
    }

    /** 设置页实时预览用：返回该风格与色板对应的自适应图标背景矢量资源。 */
    @DrawableRes
    fun backgroundRes(style: LauncherIconStyle, source: ColorSource): Int = when (style) {
        LauncherIconStyle.OBSIDIAN -> when (source) {
            ColorSource.VIOLET -> R.drawable.ic_launcher_bg_obsidian_violet
            ColorSource.BLUE -> R.drawable.ic_launcher_bg_obsidian_blue
            ColorSource.TEAL -> R.drawable.ic_launcher_bg_obsidian_teal
            ColorSource.AMBER -> R.drawable.ic_launcher_bg_obsidian_amber
            ColorSource.WALLPAPER, ColorSource.BRAND -> R.drawable.ic_launcher_bg_obsidian_brand
        }
        LauncherIconStyle.RIBBON, LauncherIconStyle.FOLIO -> when (source) {
            ColorSource.VIOLET -> R.drawable.ic_launcher_bg_silk_violet
            ColorSource.BLUE -> R.drawable.ic_launcher_bg_silk_blue
            ColorSource.TEAL -> R.drawable.ic_launcher_bg_silk_teal
            ColorSource.AMBER -> R.drawable.ic_launcher_bg_silk_amber
            ColorSource.WALLPAPER, ColorSource.BRAND -> R.drawable.ic_launcher_bg_silk_brand
        }
    }

    /** 设置页实时预览用：返回该风格与色板对应的自适应图标前景矢量资源。 */
    @DrawableRes
    fun foregroundRes(style: LauncherIconStyle, source: ColorSource): Int = when (style) {
        LauncherIconStyle.RIBBON -> when (source) {
            ColorSource.VIOLET -> R.drawable.ic_launcher_fg_ribbon_violet
            ColorSource.BLUE -> R.drawable.ic_launcher_fg_ribbon_blue
            ColorSource.TEAL -> R.drawable.ic_launcher_fg_ribbon_teal
            ColorSource.AMBER -> R.drawable.ic_launcher_fg_ribbon_amber
            ColorSource.WALLPAPER, ColorSource.BRAND -> R.drawable.ic_launcher_fg_ribbon_brand
        }
        LauncherIconStyle.OBSIDIAN -> when (source) {
            ColorSource.VIOLET -> R.drawable.ic_launcher_fg_obsidian_violet
            ColorSource.BLUE -> R.drawable.ic_launcher_fg_obsidian_blue
            ColorSource.TEAL -> R.drawable.ic_launcher_fg_obsidian_teal
            ColorSource.AMBER -> R.drawable.ic_launcher_fg_obsidian_amber
            ColorSource.WALLPAPER, ColorSource.BRAND -> R.drawable.ic_launcher_fg_obsidian_brand
        }
        LauncherIconStyle.FOLIO -> when (source) {
            ColorSource.VIOLET -> R.drawable.ic_launcher_fg_folio_violet
            ColorSource.BLUE -> R.drawable.ic_launcher_fg_folio_blue
            ColorSource.TEAL -> R.drawable.ic_launcher_fg_folio_teal
            ColorSource.AMBER -> R.drawable.ic_launcher_fg_folio_amber
            ColorSource.WALLPAPER, ColorSource.BRAND -> R.drawable.ic_launcher_fg_folio_brand
        }
    }

    /** 全部 15 个 alias（去重，因为壁纸和品牌粉共用同一后缀）。 */
    private val aliases: List<String> = LauncherIconStyle.entries.flatMap { style ->
        ColorSource.entries.map { source -> aliasOf(style, source) }
    }.distinct()

    /**
     * 某个 alias 现在是不是启用状态。
     *
     * CRITICAL: `getComponentEnabledSetting` 只返回**显式设置过**的状态，没设过一律返回
     * `COMPONENT_ENABLED_STATE_DEFAULT`——它**不等于启用**：这些 alias 在清单里大多是
     * `android:enabled="false"`，DEFAULT 的真实值必须从 `ActivityInfo.enabled` 读
     * （要带 MATCH_DISABLED_COMPONENTS，否则读被禁用的组件会抛 NameNotFound）。
     * 早期版本把 DEFAULT 当成「已启用」，结果切色时既没启用目标、又把其余全关了——
     * 整个应用从桌面消失（真机踩过，只能从应用内启动才修得回来）。
     */
    private fun isEnabled(context: Context, alias: String): Boolean {
        val pm = context.packageManager
        val name = ComponentName(context, alias)
        return when (pm.getComponentEnabledSetting(name)) {
            PackageManager.COMPONENT_ENABLED_STATE_ENABLED -> true
            PackageManager.COMPONENT_ENABLED_STATE_DISABLED -> false
            else -> runCatching {
                pm.getActivityInfo(name, PackageManager.MATCH_DISABLED_COMPONENTS).enabled
            }.getOrDefault(false)
        }
    }

    /** 当前是否已有至少一个启用的桌面入口。 */
    private fun hasAnyEnabled(context: Context): Boolean = aliases.any { isEnabled(context, it) }

    /**
     * 切到 ([style], [source])：先启用目标，再禁用其余。
     *
     * 返回是否成功。ROM 限制改组件状态时按失败处理、不抛给调用方——图标没换不该让应用崩，
     * 下次进后台会再试一次。
     */
    fun apply(context: Context, style: LauncherIconStyle, source: ColorSource): Boolean {
        val pm = context.packageManager
        val wanted = aliasOf(style, source)
        return try {
            if (!isEnabled(context, wanted)) {
                pm.setComponentEnabledSetting(
                    ComponentName(context, wanted),
                    PackageManager.COMPONENT_ENABLED_STATE_ENABLED,
                    PackageManager.DONT_KILL_APP,
                )
            }
            // CRITICAL: 目标没启用成功就**绝对不要**去关别的——那会让应用从桌面上彻底消失。
            if (!isEnabled(context, wanted)) return false
            for (alias in aliases) {
                if (alias == wanted) continue
                if (isEnabled(context, alias)) {
                    pm.setComponentEnabledSetting(
                        ComponentName(context, alias),
                        PackageManager.COMPONENT_ENABLED_STATE_DISABLED,
                        PackageManager.DONT_KILL_APP,
                    )
                }
            }
            true
        } catch (e: RuntimeException) {
            // WARNING: 极少数 ROM（或企业策略）会拒绝改组件状态；保持原状即可。
            false
        }
    }

    /**
     * 启动时兜底：只保证「至少还有一个入口」。**不在前台做取舍**——禁用我们正用着的那个
     * 入口会结束当前 task，所以「多余的那个」留到下次进后台再收拾（[apply] 会一并关掉）。
     */
    fun ensureOne(context: Context, fallbackStyle: LauncherIconStyle, fallbackSource: ColorSource) {
        if (hasAnyEnabled(context)) return
        apply(context, fallbackStyle, fallbackSource)
    }
}
