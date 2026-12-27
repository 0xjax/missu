@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.settings

import android.os.Build
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.BrightnessAuto
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.CloudSync
import androidx.compose.material.icons.outlined.Contrast
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.Explore
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Keyboard
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.store.AppLanguage
import app.missu.data.store.ColorSource
import app.missu.data.store.StartupTab
import app.missu.data.store.ThemeMode
import app.missu.data.sync.LocalDataSyncHost
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.KeyboardShortcutsSheet
import app.missu.ui.components.PageTopBar
import app.missu.ui.theme.resolveColorScheme
import app.missu.ui.theme.swatchColor
import java.text.DateFormat
import java.util.Date

/**
 * 全局设置页：外观与内容语言。内容专属设置位于对应内容库。
 *
 * NOTE: 选中表达一律用 M3E 的列表项 + 单选控件：整行 `selectable(role = RadioButton)`，控件本身
 * 不再接收点击（onClick = null），否则读屏会看到两个可点节点。
 * NOTE: 之前用硬编码的 `Color(0x14D85A76)` 给整行染色，换主题色就不同步了；现在选中态由控件自己表达。
 */
@Composable
fun SettingsScreen(
    appLanguage: AppLanguage,
    themeMode: ThemeMode,
    colorSource: ColorSource,
    pureBlack: Boolean,
    onAppLanguageChange: (AppLanguage) -> Unit,
    onThemeModeChange: (ThemeMode) -> Unit,
    onColorSourceChange: (ColorSource) -> Unit,
    onPureBlackChange: (Boolean) -> Unit,
    startupTab: StartupTab? = null,
    onStartupTabChange: ((StartupTab) -> Unit)? = null,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val dataSyncHost = LocalDataSyncHost.current
    val resolvedStartupTab = startupTab ?: dataSyncHost?.startupTab ?: StartupTab.HOME
    val resolvedOnStartupTabChange = onStartupTabChange ?: dataSyncHost?.onStartupTabChange ?: {}
    var shortcutsOpen by remember { mutableStateOf(false) }
    var dataSyncOpen by remember { mutableStateOf(false) }

    Column(modifier.fillMaxSize()) {
        PageTopBar(title = stringResource(R.string.settings_title), onBack = onBack)

        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()),
            contentAlignment = Alignment.TopCenter,
        ) {
            Column(
                modifier = Modifier
                    .widthIn(max = AdaptiveWidths.SettingsMaxWidth)
                    .fillMaxWidth(),
            ) {
                SectionLabel(stringResource(R.string.settings_appearance))

            GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                ThemeMode.entries.forEachIndexed { index, mode ->
                    if (index > 0) GroupDivider(start = 56.dp)
                    val selected = mode == themeMode
                    ListItem(
                        modifier = Modifier.selectable(
                            selected = selected,
                            role = Role.RadioButton,
                            onClick = { onThemeModeChange(mode) },
                        ),
                        // NOTE: 列表项默认容器色取主题的 surface，会盖掉分组容器的底色。
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                        leadingContent = {
                            Icon(
                                imageVector = when (mode) {
                                    ThemeMode.SYSTEM -> Icons.Outlined.BrightnessAuto
                                    ThemeMode.LIGHT -> Icons.Outlined.LightMode
                                    ThemeMode.DARK -> Icons.Outlined.DarkMode
                                },
                                contentDescription = null,
                                tint = if (selected) {
                                    MaterialTheme.colorScheme.primary
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                            )
                        },
                        trailingContent = { RadioButton(selected = selected, onClick = null) },
                    ) {
                        Text(text = mode.label(), style = MaterialTheme.typography.bodyLarge)
                    }
                }
            }

            Spacer(Modifier.height(8.dp))

            GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 16.dp),
                ) {
                    Text(
                        text = stringResource(R.string.settings_color_source),
                        style = MaterialTheme.typography.titleSmall,
                    )
                    Spacer(Modifier.height(12.dp))
                    ColorSourcePicker(selected = colorSource, onSelect = onColorSourceChange)
                    Spacer(Modifier.height(12.dp))
                    Text(
                        text = stringResource(R.string.settings_color_source_note),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                GroupDivider()
                // NOTE: 纯黑是省电偏好，不是默认值——M3 深色规范用 tone 6 的近黑底，容器才有台阶可踩。
                ListItem(
                    modifier = Modifier.toggleable(
                        value = pureBlack,
                        role = Role.Switch,
                        onValueChange = onPureBlackChange,
                    ),
                    colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    leadingContent = {
                        Icon(
                            imageVector = Icons.Outlined.Contrast,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                    supportingContent = {
                        Text(
                            text = stringResource(R.string.settings_pure_black_note),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                    trailingContent = {
                        Switch(checked = pureBlack, onCheckedChange = null)
                    },
                ) {
                    Text(text = stringResource(R.string.settings_pure_black), style = MaterialTheme.typography.bodyLarge)
                }
            }

            SectionLabel(stringResource(R.string.settings_language))

            // NOTE: 一个设置项同时决定**界面语言与站点内容语言**。不拆成两项：详情页的信息行标签
            // 是站点按内容语言返回的，两个轴分开就会出现「中文界面 + 英文标签」的混排。
            // NOTE: 列表里只出现有 UI 翻译的语言；「跟随系统」时界面回退英文、内容按系统语言走。
            GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                AppLanguage.entries.forEachIndexed { index, option ->
                    if (index > 0) GroupDivider()
                    val selected = option == appLanguage
                    ListItem(
                        modifier = Modifier.selectable(
                            selected = selected,
                            role = Role.RadioButton,
                            onClick = { onAppLanguageChange(option) },
                        ),
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                        trailingContent = {
                            RadioButton(selected = selected, onClick = null)
                        },
                    ) {
                        Text(text = option.label(), style = MaterialTheme.typography.bodyLarge)
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            Text(
                text = stringResource(R.string.settings_language_note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 24.dp),
            )

            SectionLabel(stringResource(R.string.settings_startup_tab))

            GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                StartupTab.entries.forEachIndexed { index, option ->
                    if (index > 0) GroupDivider(start = 56.dp)
                    val selected = option == resolvedStartupTab
                    ListItem(
                        modifier = Modifier.selectable(
                            selected = selected,
                            role = Role.RadioButton,
                            onClick = { resolvedOnStartupTabChange(option) },
                        ),
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                        leadingContent = {
                            Icon(
                                imageVector = when (option) {
                                    StartupTab.HOME -> Icons.Outlined.Home
                                    StartupTab.EXPLORE -> Icons.Outlined.Explore
                                },
                                contentDescription = null,
                                tint = if (selected) {
                                    MaterialTheme.colorScheme.primary
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                            )
                        },
                        trailingContent = { RadioButton(selected = selected, onClick = null) },
                    ) {
                        Text(
                            text = stringResource(
                                when (option) {
                                    StartupTab.HOME -> R.string.nav_home
                                    StartupTab.EXPLORE -> R.string.nav_explore
                                },
                            ),
                            style = MaterialTheme.typography.bodyLarge,
                        )
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            Text(
                text = stringResource(R.string.settings_startup_tab_note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 24.dp),
            )

            if (dataSyncHost != null) {
                SectionLabel(stringResource(R.string.settings_data_sync))

                val pairedHost = remember(dataSyncOpen) { dataSyncHost.lanClient.pairedHost() }
                val syncSubtitle = when {
                    pairedHost != null && pairedHost.lastSyncAt > 0L -> {
                        val formattedTime = remember(pairedHost.lastSyncAt) {
                            DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT)
                                .format(Date(pairedHost.lastSyncAt))
                        }
                        stringResource(R.string.sync_lan_subtitle_paired_time, pairedHost.hostName, formattedTime)
                    }
                    pairedHost != null -> stringResource(R.string.sync_lan_subtitle_paired, pairedHost.hostName)
                    else -> stringResource(R.string.settings_data_sync_note)
                }

                GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                    ListItem(
                        modifier = Modifier.clickable { dataSyncOpen = true },
                        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                        leadingContent = {
                            Icon(
                                imageVector = Icons.Outlined.CloudSync,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        },
                        supportingContent = {
                            Text(
                                text = syncSubtitle,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        },
                        trailingContent = {
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        },
                    ) {
                        Text(
                            text = stringResource(R.string.settings_data_sync),
                            style = MaterialTheme.typography.bodyLarge,
                        )
                    }
                }
            }

            SectionLabel(stringResource(R.string.settings_keyboard_shortcuts))

            GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                ListItem(
                    modifier = Modifier.clickable { shortcutsOpen = true },
                    colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                    leadingContent = {
                        Icon(
                            imageVector = Icons.Outlined.Keyboard,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                    supportingContent = {
                        Text(
                            text = stringResource(R.string.settings_keyboard_shortcuts_note),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                    trailingContent = {
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                ) {
                    Text(
                        text = stringResource(R.string.settings_keyboard_shortcuts),
                        style = MaterialTheme.typography.bodyLarge,
                    )
                }
            }
            Spacer(Modifier.height(32.dp))
            }
        }
    }

    if (shortcutsOpen) {
        KeyboardShortcutsSheet(onDismiss = { shortcutsOpen = false })
    }

    if (dataSyncOpen && dataSyncHost != null) {
        DataSyncSheet(
            host = dataSyncHost,
            onDismiss = { dataSyncOpen = false },
        )
    }
}

@Composable
private fun ThemeMode.label(): String = when (this) {
    ThemeMode.SYSTEM -> stringResource(R.string.settings_theme_system)
    ThemeMode.LIGHT -> stringResource(R.string.settings_theme_light)
    ThemeMode.DARK -> stringResource(R.string.settings_theme_dark)
}

@Composable
private fun ColorSource.label(): String = when (this) {
    ColorSource.WALLPAPER -> stringResource(R.string.color_source_wallpaper)
    ColorSource.BRAND -> stringResource(R.string.color_source_brand)
    ColorSource.VIOLET -> stringResource(R.string.color_source_violet)
    ColorSource.BLUE -> stringResource(R.string.color_source_blue)
    ColorSource.TEAL -> stringResource(R.string.color_source_teal)
    ColorSource.AMBER -> stringResource(R.string.color_source_amber)
}

/**
 * 主题色块行。
 *
 * NOTE: 色块边长按可用宽度均分（上限 48dp），不是固定尺寸——固定 48dp 在 360dp 宽的屏幕上会把
 * 最后一块挤出去，而给六块东西加横向滚动，会让人以为后面还有更多。
 * NOTE: 壁纸取色就是这条轴上的一个选项，不是独立开关：它的意思是「整套色板由系统按壁纸生成」。
 * 低版本（< Android 12）没有系统色板，那一块直接不出现。
 */
@Composable
private fun ColorSourcePicker(selected: ColorSource, onSelect: (ColorSource) -> Unit) {
    val dynamicSupported = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    val options = remember(dynamicSupported) {
        ColorSource.entries.filter { it != ColorSource.WALLPAPER || dynamicSupported }
    }
    BoxWithConstraints {
        val gap = 8.dp
        val size = ((maxWidth - gap * (options.size - 1)) / options.size).coerceAtMost(48.dp)
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(gap),
        ) {
            options.forEach { source ->
                ColorSourceSwatch(
                    source = source,
                    selected = source == selected,
                    size = size,
                    onClick = { onSelect(source) },
                )
            }
        }
    }
}

/**
 * 单个色块：选中的那块缩进 8dp，并在外圈描一道 `onSurface`，形成「环 + 间隙 + 色面」。
 *
 * NOTE: 静态色块取各色板固定 Tone 46 的标识色（[swatchColor]），不随明暗模式切换：深色 `primary`
 * 已按 M3E 规范提升至 Tone 80，直接铺底会压不住白色选中勾；固定中明度标识色既保证白勾对比度 ≥ 5.1:1，
 * 也能在浅/深两种模式下保持同一套色板身份。
 * NOTE: 壁纸那块用系统色板的 primary/secondary/tertiary 做扫掠渐变——单色填不出「跟随系统」。
 */
@Composable
private fun ColorSourceSwatch(
    source: ColorSource,
    selected: Boolean,
    size: Dp,
    onClick: () -> Unit,
) {
    val label = source.label()
    val brush = source.swatchBrush()
    val innerSize by animateDpAsState(
        targetValue = if (selected) size - 8.dp else size,
        animationSpec = MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "swatch-inner-size",
    )
    val ringAlpha by animateFloatAsState(
        targetValue = if (selected) 1f else 0f,
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "swatch-ring-alpha",
    )
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .selectable(selected = selected, role = Role.RadioButton, onClick = onClick)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(innerSize)
                .clip(CircleShape)
                .background(brush),
            contentAlignment = Alignment.Center,
        ) {
            if (ringAlpha > 0.05f) {
                Icon(
                    imageVector = Icons.Outlined.Check,
                    contentDescription = null,
                    tint = Color.White,
                    modifier = Modifier
                        .size(18.dp)
                        .graphicsLayer { alpha = ringAlpha },
                )
            }
        }
        if (ringAlpha > 0.01f) {
            Box(
                modifier = Modifier
                    .matchParentSize()
                    .graphicsLayer { alpha = ringAlpha }
                    .border(2.dp, MaterialTheme.colorScheme.onSurface, CircleShape),
            )
        }
    }
}

@Composable
private fun ColorSource.swatchBrush(): Brush = when (this) {
    ColorSource.WALLPAPER -> {
        val scheme = resolveColorScheme(LocalContext.current, darkTheme = true, this)
        Brush.sweepGradient(listOf(scheme.primary, scheme.secondary, scheme.tertiary, scheme.primary))
    }
    else -> SolidColor(swatchColor())
}

/** 语言名用**自身语言**书写（简体中文 / 繁體中文 / English / 日本語）——比翻译成当前界面语言更好认。 */@Composable
private fun AppLanguage.label(): String = when (this) {
    AppLanguage.SYSTEM -> stringResource(R.string.settings_language_system)
    AppLanguage.ZH_HANS -> "简体中文"
    AppLanguage.ZH_HANT -> "繁體中文"
    AppLanguage.EN -> "English"
    AppLanguage.JA -> "日本語"
}
