package app.missu.ui.history

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.data.store.HistoryEntry
import app.missu.data.store.ListHistoryEntry
import app.missu.data.video.VideoSource
import app.missu.ui.components.AdaptiveWidths
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.LocalVideoListColumns
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.TooltipIconButton
import app.missu.ui.components.adaptiveHorizontalPadding
import app.missu.ui.components.adaptiveVideoColumns
import app.missu.ui.components.videoHero
import app.missu.ui.list.filterLabel
import app.missu.ui.list.sortLabel
import coil3.compose.AsyncImage
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

@Composable
internal fun VideoHistory(
    entries: List<HistoryEntry>,
    onOpen: (HistoryEntry) -> Unit,
    state: LazyGridState = rememberLazyGridState(),
) {
    if (entries.isEmpty()) {
        EmptyHint(
            icon = Icons.Outlined.PlayArrow,
            title = stringResource(R.string.history_empty_title),
            subtitle = stringResource(R.string.history_empty_subtitle),
        )
    } else {
        val availableSources = remember(entries) {
            buildList {
                val seen = hashSetOf<String>()
                entries.forEach { entry ->
                    if (seen.add(entry.sourceId)) {
                        val label = VideoSource.fromId(entry.sourceId)?.displayName ?: entry.sourceId
                        add(entry.sourceId to label)
                    }
                }
            }
        }
        var selectedSourceId by rememberSaveable { mutableStateOf("") }
        val activeSourceId = selectedSourceId.takeIf { id ->
            id.isNotEmpty() && availableSources.any { it.first == id }
        }.orEmpty()
        val filtered = remember(entries, activeSourceId) {
            if (activeSourceId.isEmpty()) entries else entries.filter { it.sourceId == activeSourceId }
        }
        Column(Modifier.fillMaxSize()) {
            if (availableSources.size > 1) {
                val allLabel = stringResource(R.string.list_filter_all)
                val barItems = remember(availableSources, allLabel) {
                    listOf(CategoryBarItem("", allLabel)) +
                        availableSources.map { (id, label) -> CategoryBarItem(id, label) }
                }
                CategoryFilterBar(
                    items = barItems,
                    selectedId = activeSourceId,
                    onSelect = { selectedSourceId = it },
                    contentPadding = PaddingValues(horizontal = 16.dp),
                    modifier = Modifier.padding(top = 6.dp, bottom = 4.dp),
                )
            }
            BoxWithConstraints(Modifier.weight(1f).fillMaxWidth()) {
                val adaptive = LocalAdaptiveLayout.current
                val columns = adaptiveVideoColumns(maxWidth, LocalVideoListColumns.current)
                LazyVerticalGrid(
                    state = state,
                    modifier = Modifier.fillMaxSize(),
                    columns = GridCells.Fixed(columns),
                    contentPadding = PaddingValues(
                        start = adaptive.horizontalPadding,
                        end = adaptive.horizontalPadding,
                        top = 8.dp,
                        bottom = 32.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    items(items = filtered, key = { "${it.sourceId}:${it.id}" }) { entry ->
                        HistoryCard(
                            entry = entry,
                            singleColumn = columns == 1,
                            onClick = { onOpen(entry) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
internal fun ListHistory(
    entries: List<ListHistoryEntry>,
    onOpen: (ListHistoryEntry) -> Unit,
    onTogglePin: (ListHistoryEntry) -> Unit,
    state: LazyListState = rememberLazyListState(),
) {
    if (entries.isEmpty()) {
        EmptyHint(
            icon = Icons.AutoMirrored.Outlined.List,
            title = stringResource(R.string.history_lists_empty_title),
            subtitle = stringResource(R.string.history_lists_empty_subtitle),
        )
    } else {
        BoxWithConstraints(Modifier.fillMaxSize()) {
            val horizontalPad = adaptiveHorizontalPadding(maxWidth, AdaptiveWidths.SettingsMaxWidth, 0.dp)
            LazyColumn(
                state = state,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(
                    start = horizontalPad,
                    end = horizontalPad,
                    top = 8.dp,
                    bottom = 32.dp,
                ),
            ) {
                items(items = entries, key = { it.query.cacheKey }) { entry ->
                    ListHistoryRow(
                        entry = entry,
                        onClick = { onOpen(entry) },
                        onTogglePin = { onTogglePin(entry) },
                    )
                }
            }
        }
    }
}

@Composable
private fun ListHistoryRow(entry: ListHistoryEntry, onClick: () -> Unit, onTogglePin: () -> Unit) {
    val queryLabels = listOfNotNull(
        entry.query.sort?.let { sortLabel(it) },
        entry.query.filter?.let { filterLabel(it) },
    )
    ListItem(
        modifier = Modifier.clickable(onClick = onClick),
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        supportingContent = queryLabels.takeIf { it.isNotEmpty() }?.let { labels ->
            {
                Text(
                    text = labels.joinToString(" · "),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        },
        trailingContent = {
            TooltipIconButton(
                icon = Icons.Outlined.PushPin,
                contentDescription = stringResource(
                    if (entry.pinned) R.string.history_unpin_list else R.string.history_pin_list,
                ),
                onClick = onTogglePin,
                tonal = true,
                active = entry.pinned,
                activeClickable = true,
            )
        },
    ) {
        Text(entry.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
private fun HistoryCard(
    entry: HistoryEntry,
    singleColumn: Boolean = LocalVideoListColumns.current == 1,
    onClick: () -> Unit,
) {
    val context = LocalContext.current
    val source = remember(entry.sourceId) { VideoSource.fromId(entry.sourceId) }
    val heroKey = if (entry.sourceId == VideoSource.MISSAV.id) entry.id else "${entry.sourceId}:${entry.id}"
    val imageModel: Any? = remember(entry.thumbnailUrl, source) {
        val url = entry.thumbnailUrl ?: return@remember null
        val referer = source?.takeIf { it != VideoSource.MISSAV }?.baseUrl
        if (referer == null) {
            url
        } else {
            ImageRequest.Builder(context)
                .data(url)
                .httpHeaders(
                    NetworkHeaders.Builder()
                        .set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                        .set("Referer", referer)
                        .build(),
                )
                .build()
        }
    }
    Column(Modifier.clickable(onClick = onClick)) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(16f / 9f)
                .videoHero(heroKey, MaterialTheme.shapes.medium)
                .clip(MaterialTheme.shapes.medium)
                .background(MaterialTheme.colorScheme.surfaceContainerHigh),
        ) {
            AsyncImage(
                model = imageModel,
                contentDescription = entry.title,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )

            // 时间避开底部主体区域，进度条只占封面最下缘。
            val total = parseDurationMs(entry.duration)
            val progress = if (total > 0) (entry.positionMs.toFloat() / total).coerceIn(0f, 1f) else 0f
            if (progress > 0f) {
                LinearProgressIndicator(
                    progress = { progress },
                    modifier = Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(3.dp),
                    color = MaterialTheme.colorScheme.primary,
                    trackColor = Color(0x66000000),
                )
            }
            Text(
                text = "${formatTime(entry.positionMs)} / ${entry.duration ?: "--:--"}",
                style = MaterialTheme.typography.labelSmall,
                color = Color.White,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(6.dp)
                    .background(Color(0xCC000000), RoundedCornerShape(5.dp))
                    .padding(horizontal = 6.dp, vertical = 2.dp),
            )
        }

        Spacer(Modifier.height(6.dp))
        Text(
            text = entry.title,
            style = if (singleColumn) {
                MaterialTheme.typography.bodyLarge
            } else {
                MaterialTheme.typography.bodySmall
            },
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

private fun formatTime(millis: Long): String {
    val total = (millis / 1000).coerceAtLeast(0)
    val h = total / 3600
    val m = (total % 3600) / 60
    val s = total % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%02d:%02d".format(m, s)
}

/** 把 `1:59:09` 这种时长文案转成毫秒，用于算进度比例。 */
private fun parseDurationMs(duration: String?): Long {
    val parts = duration?.split(':')?.mapNotNull { it.trim().toLongOrNull() } ?: return 0L
    return when (parts.size) {
        3 -> (parts[0] * 3600 + parts[1] * 60 + parts[2]) * 1000
        2 -> (parts[0] * 60 + parts[1]) * 1000
        else -> 0L
    }
}
