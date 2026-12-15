package app.missu.ui.literature

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBars
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Search
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import app.missu.R
import app.missu.data.literature.LiteratureFilter
import app.missu.data.literature.LiteratureSort
import app.missu.ui.components.CategoryBarItem
import app.missu.ui.components.CategoryFilterBar
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.components.LocalAdditionalContentInset
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.SearchHostShell
import app.missu.ui.search.searchGlassSource

@Composable
fun LiteratureNavigationScreen(
    literatureState: LiteratureUiState,
    query: String,
    filter: LiteratureFilter,
    sort: LiteratureSort,
    favorites: Set<String>,
    onQueryChange: (String) -> Unit,
    onFilterChange: (LiteratureFilter) -> Unit,
    onSortChange: (LiteratureSort) -> Unit,
    onToggleFavorite: (String) -> Unit,
    onLoadMore: () -> Unit,
    onRetry: () -> Unit,
    onOpenLiterature: (String) -> Unit,
    libraryAction: @Composable () -> Unit,
    onBack: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
    selectedWorkId: String? = null,
    forceSingleColumn: Boolean = false,
    collapseSearchOnOpen: Boolean = false,
) {
    var searchDismissSignal by remember { mutableIntStateOf(0) }
    SearchHostShell(
        searching = query.isNotBlank(),
        onSearch = onQueryChange,
        onClear = { onQueryChange("") },
        modifier = modifier,
        initialKeyword = query,
        placeholder = stringResource(R.string.literature_search_hint),
        inlineTrigger = true,
        onQueryChange = onQueryChange,
        dismissSignal = searchDismissSignal,
        expandedContent = {
            LiteratureList(
                state = literatureState,
                favorites = favorites,
                onToggleFavorite = onToggleFavorite,
                onLoadMore = onLoadMore,
                onRetry = onRetry,
                onOpen = { workId ->
                    onOpenLiterature(workId)
                    if (collapseSearchOnOpen) searchDismissSignal++
                },
                selectedWorkId = selectedWorkId,
                forceSingleColumn = forceSingleColumn,
            )
        },
        idleContent = {
            EmptyHint(
                icon = Icons.Outlined.Search,
                title = stringResource(R.string.literature_search_hint),
            )
        },
    ) { searchAction ->
        Box(Modifier.fillMaxSize()) {
            val browseFilters = LiteratureFilter.entries.filterNot { it == LiteratureFilter.FAVORITES }
            val filterItems = browseFilters.map { item ->
                CategoryBarItem(id = item.name, label = stringResource(item.labelRes()))
            }
            LiteratureList(
                state = literatureState,
                favorites = favorites,
                onToggleFavorite = onToggleFavorite,
                onLoadMore = onLoadMore,
                onRetry = onRetry,
                onOpen = onOpenLiterature,
                modifier = Modifier.searchGlassSource(),
                scrollToTopSignal = scrollToTopSignal,
                contentTopInset = LocalSearchBarInset.current,
                selectedWorkId = selectedWorkId,
                forceSingleColumn = forceSingleColumn,
                topHeader = {
                    CategoryFilterBar(
                        items = filterItems,
                        selectedId = filter.name,
                        onSelect = { id ->
                            browseFilters.firstOrNull { it.name == id }?.let { next ->
                                if (next != filter) onFilterChange(next)
                            }
                        },
                    )
                },
            )
            val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
            FloatingPageHeader(
                statusTop = statusTop,
                title = stringResource(R.string.nav_literature),
                extraScrimHeight = LocalAdditionalContentInset.current,
                onBack = onBack,
                actions = {
                    LiquidGlassIsland { searchAction() }
                    LiquidGlassIsland {
                        Row {
                            ToolbarOptionsButton { dismiss ->
                                ToolbarOptionsSheet {
                                    ToolbarRadioGroup(
                                        title = stringResource(R.string.list_sort_title),
                                        options = LiteratureSort.entries,
                                        selected = sort,
                                        onSelect = { value ->
                                            if (value != null && value != sort) onSortChange(value)
                                            dismiss()
                                        },
                                        optionLabel = { stringResource(it.labelRes()) },
                                    )
                                }
                            }
                            libraryAction()
                        }
                    }
                },
            )
        }
    }
}

private fun LiteratureSort.labelRes(): Int = when (this) {
    LiteratureSort.PROMINENCE -> R.string.literature_sort_prominence
    LiteratureSort.TITLE -> R.string.literature_sort_title
    LiteratureSort.AUTHOR -> R.string.literature_sort_author
}
