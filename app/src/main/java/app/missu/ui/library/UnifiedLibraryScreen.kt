package app.missu.ui.library

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoStories
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.SourceConfig
import app.missu.ui.common.UiMessage
import app.missu.ui.common.text
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.PageTopBar
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.saved.SavedUiState
import coil3.compose.AsyncImage
import coil3.network.NetworkHeaders
import coil3.network.httpHeaders
import coil3.request.ImageRequest

enum class LibraryMedia(val labelRes: Int) {
    ALL(R.string.comic_category_all),
    NOVELS(R.string.nav_novels),
    COMICS(R.string.nav_comics),
    LITERATURE(R.string.nav_literature),
    VIDEOS(R.string.nav_videos),
}

data class LibraryItem(
    val key: String,
    val media: LibraryMedia,
    val title: String,
    val subtitle: String,
    val imageUrl: String? = null,
    val referer: String? = null,
    val route: String,
    val updatedAt: Long,
)

@Composable
fun UnifiedLibraryScreen(
    initialTab: Int,
    favorites: List<LibraryItem>,
    history: List<LibraryItem>,
    videoState: SavedUiState,
    onRequestVideo: () -> Unit,
    onRetryVideo: () -> Unit,
    onOpen: (String) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var selectedTab by rememberSaveable { mutableIntStateOf(initialTab.coerceIn(0, 1)) }
    var media by rememberSaveable { mutableStateOf(LibraryMedia.ALL) }
    LaunchedEffect(selectedTab, media) {
        if (selectedTab == 0 && media in setOf(LibraryMedia.ALL, LibraryMedia.VIDEOS)) onRequestVideo()
    }
    val sourceItems = if (selectedTab == 0) favorites else history
    val items = sourceItems.filter { media == LibraryMedia.ALL || it.media == media }
        .sortedByDescending { it.updatedAt }
    Column(modifier.fillMaxSize()) {
        PageTopBar(title = stringResource(R.string.library_title), onBack = onBack)
        PrimaryTabRow(selectedTabIndex = selectedTab) {
            Tab(
                selected = selectedTab == 0,
                onClick = { selectedTab = 0 },
                text = { Text(stringResource(R.string.comic_favorites_tab)) },
            )
            Tab(
                selected = selectedTab == 1,
                onClick = { selectedTab = 1 },
                text = { Text(stringResource(R.string.comic_reading_history_tab)) },
            )
        }
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
            VideoOptionMenu(
                text = stringResource(media.labelRes),
                options = LibraryMedia.entries,
                selected = media,
                onSelect = { media = it },
                optionLabel = { stringResource(it.labelRes) },
            )
        }
        when {
            items.isEmpty() && selectedTab == 0 && media in setOf(LibraryMedia.ALL, LibraryMedia.VIDEOS) &&
                videoState is SavedUiState.Loading -> LoadingHint()
            items.isEmpty() && selectedTab == 0 && videoState is SavedUiState.Error ->
                ErrorHint(videoState.message.text(), onRetryVideo)
            items.isEmpty() -> EmptyHint(
                icon = Icons.Outlined.Book,
                title = stringResource(R.string.library_empty),
            )
            else -> LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 32.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                items(items, key = { it.key }) { item ->
                    LibraryCard(item, onClick = { onOpen(item.route) })
                }
            }
        }
    }
}

@Composable
private fun LibraryCard(item: LibraryItem, onClick: () -> Unit) {
    val context = LocalContext.current
    val request = remember(item) {
        ImageRequest.Builder(context).data(item.imageUrl).httpHeaders(
            NetworkHeaders.Builder().set("User-Agent", SourceConfig.DEFAULT_USER_AGENT)
                .apply { item.referer?.let { set("Referer", it) } }.build(),
        ).build()
    }
    Column(Modifier.fillMaxWidth().clickable(onClick = onClick)) {
        Box(
            modifier = Modifier.fillMaxWidth().aspectRatio(2f / 3f).clip(MaterialTheme.shapes.medium)
                .background(MaterialTheme.colorScheme.surfaceContainer),
            contentAlignment = Alignment.Center,
        ) {
            if (item.imageUrl == null) {
                Icon(
                    imageVector = when (item.media) {
                        LibraryMedia.LITERATURE -> Icons.Outlined.AutoStories
                        LibraryMedia.COMICS -> Icons.Outlined.MenuBook
                        LibraryMedia.VIDEOS -> Icons.Outlined.VideoLibrary
                        else -> Icons.Outlined.Book
                    },
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.size(40.dp),
                )
            } else {
                AsyncImage(
                    model = request,
                    contentDescription = item.title,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            }
        }
        Text(
            text = item.title,
            style = MaterialTheme.typography.bodyMedium,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 8.dp),
        )
        Text(
            text = item.subtitle,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 2.dp),
        )
    }
}
