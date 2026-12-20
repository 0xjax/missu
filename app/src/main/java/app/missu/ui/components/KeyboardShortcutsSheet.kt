@file:OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)

package app.missu.ui.components

import android.view.KeyEvent
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import app.missu.R

enum class ShortcutScope {
    ALL,
    PLAYER,
    READER,
}

private data class ShortcutItem(
    val keys: List<String>,
    val labelRes: Int,
)

private val PlayerShortcuts = listOf(
    ShortcutItem(listOf("Space", "K"), R.string.shortcut_play_pause),
    ShortcutItem(listOf("←", "→", "J", "L"), R.string.shortcut_seek_10s),
    ShortcutItem(listOf("[", "]", "Shift+←/→"), R.string.shortcut_seek_1m),
    ShortcutItem(listOf("↑", "↓"), R.string.shortcut_volume),
    ShortcutItem(listOf("F"), R.string.shortcut_fullscreen),
    ShortcutItem(listOf("M"), R.string.shortcut_mute),
    ShortcutItem(listOf("<", ">"), R.string.shortcut_speed),
    ShortcutItem(listOf("0–9"), R.string.shortcut_percent),
    ShortcutItem(listOf("S"), R.string.shortcut_favorite),
    ShortcutItem(listOf("Shift+P", "Shift+N"), R.string.shortcut_episodes),
    ShortcutItem(listOf("Esc"), R.string.shortcut_esc_player),
    ShortcutItem(listOf("?"), R.string.shortcut_help),
)

private val ReaderShortcuts = listOf(
    ShortcutItem(listOf("Space", "PgDn", "↓", "→"), R.string.shortcut_reader_next),
    ShortcutItem(listOf("Shift+Space", "PgUp", "↑", "←"), R.string.shortcut_reader_prev),
    ShortcutItem(listOf("[", "]"), R.string.shortcut_reader_chapters),
    ShortcutItem(listOf("/"), R.string.shortcut_search),
    ShortcutItem(listOf("Esc"), R.string.shortcut_reader_esc),
    ShortcutItem(listOf("?"), R.string.shortcut_help),
)

/**
 * 外接键盘 / scrcpy 投屏快捷键说明抽屉，可由设置页或任意非输入态按 `?` 呼出。
 *
 * NOTE: `skipPartiallyExpanded = true` 保证完整展开不截断；宽屏自动切为两列紧凑排布，横屏一屏可见；
 * 抽屉内部捕获 `?` 与 `Esc` 可直接关闭。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun KeyboardShortcutsSheet(
    onDismiss: () -> Unit,
    scope: ShortcutScope = ShortcutScope.ALL,
) {
    val adaptive = LocalAdaptiveLayout.current
    val sheetMaxWidth = if (adaptive.widthDp >= 600.dp) 680.dp else 520.dp
    val focusRequester = remember { FocusRequester() }

    MissuBottomSheet(
        onDismissRequest = onDismiss,
        sheetMaxWidth = sheetMaxWidth,
        skipPartiallyExpanded = true,
    ) {
        LaunchedEffect(Unit) {
            runCatching { focusRequester.requestFocus() }
        }
        BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .focusRequester(focusRequester)
                .focusable()
                .onPreviewKeyEvent { event ->
                    if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    val native = event.nativeKeyEvent
                    when {
                        native.keyCode == KeyEvent.KEYCODE_ESCAPE -> {
                            onDismiss()
                            true
                        }
                        native.keyCode == KeyEvent.KEYCODE_SLASH && event.isShiftPressed && native.repeatCount == 0 -> {
                            onDismiss()
                            true
                        }
                        else -> false
                    }
                },
        ) {
            val twoColumn = maxWidth >= 520.dp
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 20.dp)
                    .padding(bottom = 20.dp),
            ) {
                Text(
                    text = stringResource(R.string.settings_keyboard_shortcuts),
                    style = MaterialTheme.typography.titleLarge,
                    modifier = Modifier.padding(bottom = 12.dp),
                )

                if (scope == ShortcutScope.ALL || scope == ShortcutScope.PLAYER) {
                    ShortcutGroup(
                        title = stringResource(R.string.shortcuts_section_player),
                        items = PlayerShortcuts,
                        twoColumn = twoColumn,
                    )
                }

                if (scope == ShortcutScope.ALL) {
                    Spacer(Modifier.height(14.dp))
                }

                if (scope == ShortcutScope.ALL || scope == ShortcutScope.READER) {
                    ShortcutGroup(
                        title = stringResource(R.string.shortcuts_section_reader),
                        items = ReaderShortcuts,
                        twoColumn = twoColumn,
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShortcutGroup(
    title: String,
    items: List<ShortcutItem>,
    twoColumn: Boolean,
) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleSmall,
        color = MaterialTheme.colorScheme.primary,
        modifier = Modifier.padding(start = 4.dp, bottom = 6.dp),
    )
    GroupSurface {
        if (twoColumn) {
            val rows = items.chunked(2)
            rows.forEachIndexed { rowIndex, pair ->
                if (rowIndex > 0) GroupDivider()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(20.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    ShortcutRowContent(pair[0], Modifier.weight(1f))
                    if (pair.size > 1) {
                        ShortcutRowContent(pair[1], Modifier.weight(1f))
                    } else {
                        Spacer(Modifier.weight(1f))
                    }
                }
            }
        } else {
            items.forEachIndexed { index, item ->
                if (index > 0) GroupDivider()
                ShortcutRowContent(
                    item = item,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 9.dp),
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShortcutRowContent(
    item: ShortcutItem,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = stringResource(item.labelRes),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.weight(1f),
        )
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(5.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            item.keys.forEach { keyLabel ->
                KeyCap(keyLabel)
            }
        }
    }
}

@Composable
private fun KeyCap(label: String) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceContainerHighest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium.copy(fontFamily = FontFamily.Monospace),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
        )
    }
}
