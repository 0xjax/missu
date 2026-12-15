@file:OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)

package app.missu.ui.literature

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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.literature.LiteraryWorkSummary
import app.missu.data.store.LiteratureHistoryEntry
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ExpressiveTabBar
import app.missu.ui.components.LocalAdaptiveLayout
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.adaptiveLiteratureColumns
import app.missu.ui.settings.ContentSettingsButton
import app.missu.ui.settings.LiteraturePackSection
import app.missu.ui.settings.LiteraturePackUiState

@Composable
fun LiteratureLibraryScreen(
    entries: List<LiteratureHistoryEntry>,
    favoritesState: LiteratureUiState,
    favorites: Set<String>,
    literaturePackState: LiteraturePackUiState,
    onToggleFavorite: (String) -> Unit,
    onLoadMoreFavorites: () -> Unit,
    onRetryFavorites: () -> Unit,
    onOpen: (String) -> Unit,
    onClearHistory: () -> Unit,
    onLiteraturePackDownload: () -> Unit,
    onLiteraturePackCancel: () -> Unit,
    onLiteraturePackRemove: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var selectedTab by rememberSaveable { mutableIntStateOf(0) }

    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = stringResource(R.string.literature_library_title),
            onBack = onBack,
            actions = {
                if (selectedTab == 1 && entries.isNotEmpty()) {
                    TextButton(onClick = onClearHistory) { Text(stringResource(R.string.common_clear)) }
                }
                ContentSettingsButton(
                    contentDescription = stringResource(R.string.settings_literature),
                ) { _ ->
                    LiteraturePackSection(
                        state = literaturePackState,
                        onDownload = onLiteraturePackDownload,
                        onCancel = onLiteraturePackCancel,
                        onRemove = onLiteraturePackRemove,
                    )
                }
            },
        )
        ExpressiveTabBar(
            tabs = listOf(
                stringResource(R.string.literature_favorites_tab),
                stringResource(R.string.literature_history_tab),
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
            label = "literature-library-tab",
        ) { tab ->
        if (tab == 0) {
            LiteratureList(
                state = favoritesState,
                favorites = favorites,
                onToggleFavorite = onToggleFavorite,
                onLoadMore = onLoadMoreFavorites,
                onRetry = onRetryFavorites,
                onOpen = onOpen,
            )
        } else if (entries.isEmpty()) {
            EmptyHint(
                icon = Icons.Outlined.MenuBook,
                title = stringResource(R.string.literature_history_empty_title),
                subtitle = stringResource(R.string.literature_history_empty_subtitle),
            )
        } else {
            val adaptive = LocalAdaptiveLayout.current
            BoxWithConstraints(Modifier.fillMaxSize()) {
                val columns = adaptiveLiteratureColumns(maxWidth)
                LazyVerticalGrid(
                    columns = GridCells.Fixed(columns),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(
                        horizontal = adaptive.horizontalPadding,
                        vertical = 16.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(entries, key = { it.id }) { entry ->
                        LiteratureCard(
                            work = LiteraryWorkSummary(
                                id = entry.id,
                                kind = entry.kind,
                                title = entry.title,
                                author = entry.author,
                                themes = emptyMap(),
                            ),
                            favorite = entry.id in favorites,
                            onToggleFavorite = { onToggleFavorite(entry.id) },
                            onClick = { onOpen(entry.id) },
                        )
                    }
                }
            }
        }
        }
    }
}
