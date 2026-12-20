package app.missu.ui.novels

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.novel.NovelSummary
import app.missu.data.store.NovelFavoriteEntry
import app.missu.data.store.NovelHistoryEntry
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ExpressiveTabBar
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.adaptivePosterColumns
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.settings.ContentSettingsButton
import app.missu.ui.settings.SectionLabel

@Composable
fun NovelHistoryScreen(
    entries: List<NovelHistoryEntry>,
    favorites: List<NovelFavoriteEntry>,
    novelColumns: Int,
    onNovelColumnsChange: (Int) -> Unit,
    onOpen: (NovelHistoryEntry) -> Unit,
    onOpenFavorite: (NovelFavoriteEntry) -> Unit,
    onClear: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var selectedTab by rememberSaveable { mutableIntStateOf(0) }
    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = stringResource(R.string.novel_history_title),
            onBack = onBack,
            actions = {
                if (selectedTab == 1 && entries.isNotEmpty()) {
                    TextButton(onClick = onClear) { Text(stringResource(R.string.common_clear)) }
                }
                ContentSettingsButton(contentDescription = stringResource(R.string.settings_novel)) { _ ->
                    SectionLabel(stringResource(R.string.settings_novel_list))
                    ToolbarRadioGroup(
                        title = stringResource(R.string.settings_comic_columns),
                        options = listOf(1, 2, 3),
                        selected = novelColumns,
                        onSelect = { value -> value?.let(onNovelColumnsChange) },
                        optionLabel = { value ->
                            stringResource(
                                when (value) {
                                    1 -> R.string.settings_reader_layout_editorial
                                    2 -> R.string.settings_comic_columns_double
                                    else -> R.string.settings_comic_columns_triple
                                },
                            )
                        },
                    )
                }
            },
        )
        ExpressiveTabBar(
            tabs = listOf(
                stringResource(R.string.comic_favorites_tab),
                stringResource(R.string.comic_reading_history_tab),
            ),
            selectedIndex = selectedTab,
            onSelect = { selectedTab = it },
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
        )
        AnimatedContent(
            targetState = selectedTab,
            modifier = Modifier.weight(1f),
            transitionSpec = {
                (fadeIn(tween(210, delayMillis = 70)) + scaleIn(tween(210, delayMillis = 70), initialScale = 0.98f))
                    .togetherWith(fadeOut(tween(70)))
            },
            label = "novel-library-tab",
        ) { tab ->
        val empty = if (tab == 0) favorites.isEmpty() else entries.isEmpty()
        if (empty) {
            EmptyHint(
                icon = Icons.Outlined.Book,
                title = stringResource(
                    if (tab == 0) R.string.comic_favorites_empty_title
                    else R.string.novel_history_empty_title,
                ),
                subtitle = stringResource(
                    if (tab == 0) R.string.comic_favorites_empty_subtitle
                    else R.string.novel_history_empty_subtitle,
                ),
            )
        } else {
            val availableSources = remember(tab, favorites, entries) {
                buildList {
                    if (tab == 0) {
                        favorites.forEach { if (it.source !in this) add(it.source) }
                    } else {
                        entries.forEach { if (it.source !in this) add(it.source) }
                    }
                }
            }
            var selectedSourceId by rememberSaveable(tab) { mutableStateOf("") }
            val activeSourceId = selectedSourceId.takeIf { id ->
                id.isNotEmpty() && availableSources.any { it.id == id }
            }.orEmpty()
            val filteredFavorites = remember(favorites, activeSourceId) {
                if (activeSourceId.isEmpty()) favorites else favorites.filter { it.source.id == activeSourceId }
            }
            val filteredEntries = remember(entries, activeSourceId) {
                if (activeSourceId.isEmpty()) entries else entries.filter { it.source.id == activeSourceId }
            }
            val preferred = novelColumns.coerceIn(1, 3)
            val isEditorial = preferred == 1
            Column(Modifier.fillMaxSize()) {
                if (availableSources.size > 1) {
                    val allLabel = stringResource(R.string.list_filter_all)
                    val barItems = remember(availableSources, allLabel) {
                        listOf(CategoryBarItem("", allLabel)) +
                            availableSources.map { CategoryBarItem(it.id, it.displayName) }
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
                    val columns = adaptivePosterColumns(maxWidth, preferred)
                    LazyVerticalGrid(
                        columns = GridCells.Fixed(columns),
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(
                            start = adaptive.horizontalPadding,
                            end = adaptive.horizontalPadding,
                            top = 12.dp,
                            bottom = 32.dp,
                        ),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(if (isEditorial) 12.dp else 16.dp),
                    ) {
                        if (tab == 0) {
                            items(filteredFavorites, key = { "${it.source.id}:${it.novelId}" }) { entry ->
                                val summary = NovelSummary(
                                    id = entry.novelId,
                                    title = entry.title,
                                    cover = entry.cover,
                                    subtitle = entry.source.displayName,
                                )
                                if (isEditorial) {
                                    NovelEditorialCard(novel = summary, onClick = { onOpenFavorite(entry) })
                                } else {
                                    NovelGridCard(novel = summary, onClick = { onOpenFavorite(entry) })
                                }
                            }
                        } else {
                            items(filteredEntries, key = { "${it.source.id}:${it.novelId}" }) { entry ->
                                val summary = NovelSummary(
                                    id = entry.novelId,
                                    title = entry.title,
                                    cover = entry.cover,
                                    subtitle = "${entry.source.displayName} · ${entry.chapterTitle}",
                                )
                                if (isEditorial) {
                                    NovelEditorialCard(novel = summary, onClick = { onOpen(entry) })
                                } else {
                                    NovelGridCard(novel = summary, onClick = { onOpen(entry) })
                                }
                            }
                        }
                    }
                }
            }
        }
        }
    }
}
