package app.missu.ui.detail

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.model.DetailInfoRow

@Composable
fun DescriptionCard(description: String) {
    Column(Modifier.padding(16.dp)) {
        Text(
            text = description,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
fun InfoRow(
    row: DetailInfoRow,
    videoId: String,
    onOpenPath: (path: String, title: String) -> Unit,
    onSearch: (String) -> Unit,
) {
    var expanded by rememberSaveable(row.label) { mutableStateOf(false) }
    var overflowing by remember(row.label) { mutableStateOf(false) }
    val label = stringResource(if (expanded) R.string.detail_collapse else R.string.detail_expand)

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .then(
                if (overflowing) {
                    Modifier.clickable(onClickLabel = label) { expanded = !expanded }
                } else {
                    Modifier
                },
            )
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Text(
            text = row.label + " ",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(0.34f),
        )
        FlowRow(
            modifier = Modifier.weight(0.66f),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            row.values.forEach { value ->
                val path = value.path
                val searchCode = if (path == null) searchableVideoCode(value.text, videoId) else null
                Text(
                    text = value.text,
                    style = MaterialTheme.typography.bodyMedium,
                    color = if (path != null || searchCode != null) MaterialTheme.colorScheme.primary else Color.Unspecified,
                    maxLines = if (expanded) Int.MAX_VALUE else 1,
                    overflow = TextOverflow.Ellipsis,
                    onTextLayout = { result ->
                        if (expanded) {
                            if (result.lineCount > 1) overflowing = true
                        } else {
                            overflowing = result.hasVisualOverflow
                        }
                    },
                    modifier = when {
                        path != null -> Modifier.clickable { onOpenPath(path, value.text) }
                        searchCode != null -> Modifier.clickable { onSearch(searchCode) }
                        else -> Modifier
                    },
                )
            }
        }
        if (overflowing) {
            Icon(
                imageVector = if (expanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 4.dp).size(20.dp),
            )
        }
    }
}

private val VideoVariantSuffixes = listOf(
    "-uncensored-leak",
    "-chinese-subtitle",
    "-english-subtitle",
)

/**
 * 剥除站点附在 `dvd_id` 尾部的版本后缀，还原用于搜索同作品其他版本的基础番号。
 *
 * NOTE: 三个后缀直接来自站点详情页与列表页内联脚本 `generateFullItemTitle()`（见
 * `core/src/test/resources/detail.html`），不猜测其它后缀。
 */
internal fun baseVideoCode(code: String): String {
    var result = code.trim()
    while (true) {
        val matched = VideoVariantSuffixes.firstOrNull { suffix ->
            result.length > suffix.length && result.endsWith(suffix, ignoreCase = true)
        } ?: return result
        result = result.dropLast(matched.length)
    }
}

/**
 * 判断信息行值是否为当前影片的番号；命中时返回去掉版本后缀的基础番号用于搜索，否则返回 null。
 */
internal fun searchableVideoCode(valueText: String, videoId: String): String? {
    val valueBase = baseVideoCode(valueText)
    val idBase = baseVideoCode(videoId)
    if (valueBase.isEmpty() || idBase.isEmpty()) return null
    return valueBase.takeIf { it.equals(idBase, ignoreCase = true) }
}
