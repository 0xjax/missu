@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.videos

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.outlined.Category
import androidx.compose.material.icons.outlined.Face
import androidx.compose.material.icons.outlined.LiveTv
import androidx.compose.material.icons.outlined.LocalFireDepartment
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.toShape
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.ActressFilterOptions
import app.missu.data.api.VideoListOptions
import app.missu.data.model.DirectoryItem
import app.missu.data.model.NavGroup
import app.missu.data.model.NavItem
import app.missu.ui.components.EmptyHint
import app.missu.ui.components.ErrorHint
import app.missu.ui.components.ExpressiveIconBadge
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.LoadMoreFooter
import app.missu.ui.components.LoadMoreOnScroll
import app.missu.ui.components.LoadingHint
import app.missu.ui.components.LocalFloatingNavigationBarInset
import app.missu.ui.common.LoadMoreState
import app.missu.ui.common.text
import app.missu.ui.list.ToolbarOptionsButton
import app.missu.ui.list.ToolbarOptionsSheet
import app.missu.ui.list.ToolbarRadioGroup
import app.missu.ui.list.VideoOptionMenu
import app.missu.ui.list.VideoListContent
import app.missu.ui.list.VideoListUiState
import app.missu.ui.list.filterLabel
import app.missu.ui.list.sortLabel
import app.missu.ui.components.FloatingPageHeader
import app.missu.ui.components.LiquidGlassIsland
import app.missu.ui.components.pressScale
import app.missu.ui.search.LocalSearchBarInset
import app.missu.ui.search.PageToolbarHeight
import app.missu.ui.search.searchGlassSource
import coil3.compose.AsyncImage

/** 影片一级页默认入口：只呈现安静的分类选择，不预拉封面，点击后推入对应二级浏览页。 */
@Composable
fun VideoHomeScreen(
    searchAction: @Composable () -> Unit,
    libraryAction: @Composable () -> Unit,
    onSelect: (VideoSection) -> Unit,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    Box(modifier.fillMaxSize()) {
        Box(Modifier.fillMaxSize().searchGlassSource()) {
            VideoChoiceContent(
                onSelect = onSelect,
                scrollToTopSignal = scrollToTopSignal,
                topInset = statusTop + PageToolbarHeight + 16.dp,
            )
        }
        FloatingPageHeader(
            statusTop = statusTop,
            title = stringResource(R.string.nav_videos),
            actions = {
                LiquidGlassIsland { searchAction() }
                LiquidGlassIsland { libraryAction() }
            },
        )
    }
}

/**
 * 无头像占位用的 expressive 形状取 M3E 的 `MaterialShapes`（`Cookie9Sided`）。
 *
 * NOTE: `toShape()` 是 `@Composable`（内部带缓存），所以只能在组合里取，不能提到文件级 val。
 * 形状全局固定、只有颜色随条目变化——比正圆多一点"设计过"的意味，又不至于让整列花掉。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VideoNavigationScreen(
    initialSection: VideoSection,
    states: Map<String, DirectoryUiState>,
    searchAction: @Composable () -> Unit,
    libraryAction: @Composable () -> Unit,
    sort: String,
    filters: Map<String, String>,
    refreshingKinds: Set<String>,
    hotSort: VideoListOptions.Sort?,
    hotFilter: VideoListOptions.Filter?,
    hotDetectedSort: VideoListOptions.Sort?,
    hotState: VideoListUiState,
    channels: ChannelsUiState,
    onLoad: (String) -> Unit,
    onLoadMore: (String) -> Unit,
    onRefresh: (String) -> Unit,
    onChannelsLoad: () -> Unit,
    onChannelsRetry: () -> Unit,
    onHotSortChange: (VideoListOptions.Sort?) -> Unit,
    onHotFilterChange: (VideoListOptions.Filter?) -> Unit,
    onHotLoadMore: () -> Unit,
    onHotRetry: () -> Unit,
    onOpen: (path: String, title: String) -> Unit,
    onOpenVideo: (id: String, thumbnail: String?) -> Unit,
    onSortChange: (String) -> Unit,
    onFilterChange: (key: String, value: String?) -> Unit,
    onResetFilters: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    scrollToTopSignal: Int = 0,
) {
    val tabs = VideoChoiceSections
    var tabIndex by rememberSaveable(initialSection) {
        mutableIntStateOf(tabs.indexOf(initialSection).coerceAtLeast(0))
    }
    val tab = tabs[tabIndex]

    Box(modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().searchGlassSource()) {

        // 切到某个栏目时才去拉它，省请求：目录各自一次；频道是第一次进来时拉一次首页导航。
        LaunchedEffect(tab.kind) {
            when {
                tab == VideoSection.CHANNELS -> if (channels is ChannelsUiState.Loading) onChannelsLoad()
                tab.isDirectory -> if (states[tab.kind] == null) onLoad(tab.kind)
            }
        }
        // 热门连请求也等用户显式进入；换排序或过滤时加载新的口径。
        LaunchedEffect(tab, hotSort, hotFilter) {
            if (tab == VideoSection.HOT && hotState is VideoListUiState.Loading) onHotRetry()
        }

        if (tab == VideoSection.HOT) {
            // NOTE: 热门就是 `/today-hot` 这面列表本身——今日 / 本周 / 本月只是它的三个排序取值，
            // 所以这里不另造一套「周期」结构，直接用列表页那一行口径（栏目 + 排序 + 过滤菜单）。
            VideoListContent(
                state = hotState,
                sort = hotSort,
                filter = hotFilter,
                detectedSort = hotDetectedSort,
                sorts = VideoListOptions.Sort.entries,
                filters = VideoListOptions.Filter.entries,
                onSortChange = onHotSortChange,
                onFilterChange = onHotFilterChange,
                onRetry = onHotRetry,
                onLoadMore = onHotLoadMore,
                onOpen = onOpenVideo,
                modifier = Modifier.fillMaxSize(),
                showControls = false,
                scrollToTopSignal = scrollToTopSignal,
            )
        } else if (tab == VideoSection.CHANNELS) {
            ChannelsContent(
                state = channels,
                onRetry = onChannelsRetry,
                onOpen = onOpen,
                scrollToTopSignal = scrollToTopSignal,
            )
        } else when (val state = states[tab.kind]) {
            null, DirectoryUiState.Loading -> LoadingHint()

            DirectoryUiState.Empty -> EmptyHint(
                icon = Icons.AutoMirrored.Outlined.List,
                title = stringResource(R.string.list_empty_title),
            )

            is DirectoryUiState.Error -> ErrorHint(state.message.text(), onRetry = { onLoad(tab.kind) })

            // NOTE: 下拉刷新只包住有内容的这一支：Loading / Empty / Error 三支本来就有自己的重试入口，
            // 给不可滚动的空态套下手势没有意义。
            is DirectoryUiState.Content -> PullToRefreshBox(
                isRefreshing = tab.kind in refreshingKinds,
                onRefresh = { onRefresh(tab.kind) },
                modifier = Modifier.fillMaxSize(),
            ) {
                // NOTE: 女优带头像走双列卡片，类型/厂商没有头像图，走三列文字块——两者都是一屏多放 60% 的密度。
                val actresses = tab == VideoSection.ACTRESSES
                // NOTE: 站点的 `/genres` 索引里没有 VR（实测翻到第 2 页也没有），但 `/genres/VR`
                // 是正常类型页。按「它是类型」补一格，而不是给它另开一个维度。
                val gridItems = if (tab == VideoSection.GENRES) {
                    listOf(VideoPins.vrGenre) +
                        state.items.filterNot { it.path == VideoPins.vrGenre.path }
                } else {
                    state.items
                }
                val gridState = rememberLazyGridState()
                LaunchedEffect(scrollToTopSignal) {
                    if (scrollToTopSignal > 0) gridState.animateScrollToItem(0)
                }
                LoadMoreOnScroll(
                    state = gridState,
                    enabled = state.more == LoadMoreState.Idle,
                    onLoadMore = { onLoadMore(tab.kind) },
                )
                LazyVerticalGrid(
                    state = gridState,
                    modifier = Modifier.fillMaxSize(),
                    columns = GridCells.Fixed(if (actresses) 2 else 3),
                    contentPadding = PaddingValues(
                        start = 16.dp,
                        end = 16.dp,
                        top = LocalSearchBarInset.current + 8.dp,
                        bottom = LocalFloatingNavigationBarInset.current + 8.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(if (actresses) 4.dp else 8.dp),
                ) {
                    items(items = gridItems, key = { it.path }) { item ->
                        if (actresses) {
                            ActressCell(item = item, onClick = { onOpen(item.path, item.name) })
                        } else {
                            DirectoryTextCell(item = item, onClick = { onOpen(item.path, item.name) })
                        }
                    }

                    item(key = "more-${tab.kind}", span = { GridItemSpan(maxLineSpan) }) {
                        LoadMoreFooter(
                            nextPage = state.nextPage,
                            state = state.more,
                            onRetry = { onLoadMore(tab.kind) },
                        )
                    }
                }
            }
        }
    }

        val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        FloatingPageHeader(
            statusTop = statusTop,
            onBack = onBack,
            titleSlot = {
                VideoSectionControl(
                    selected = tab,
                    options = tabs,
                    onSelect = { section -> tabIndex = tabs.indexOf(section).coerceAtLeast(0) },
                )
            },
            actions = {
                LiquidGlassIsland { searchAction() }
                LiquidGlassIsland {
                    Row {
                        when (tab) {
                            VideoSection.HOT -> {
                                val currentSort = hotSort ?: hotDetectedSort
                                ToolbarOptionsButton { dismiss ->
                                    ToolbarOptionsSheet {
                                        ToolbarRadioGroup(
                                            title = stringResource(R.string.list_sort_title),
                                            options = listOf(null) + VideoListOptions.Sort.entries,
                                            selected = currentSort,
                                            onSelect = { value ->
                                                if (value != currentSort) onHotSortChange(value)
                                                dismiss()
                                            },
                                            optionLabel = { sortLabel(it) },
                                            defaultLabel = stringResource(R.string.list_sort_default),
                                        )
                                        ToolbarRadioGroup(
                                            title = stringResource(R.string.video_filter),
                                            options = listOf(null) + VideoListOptions.Filter.entries,
                                            selected = hotFilter,
                                            onSelect = { value ->
                                                if (value != hotFilter) onHotFilterChange(value)
                                                dismiss()
                                            },
                                            optionLabel = { filterLabel(it) },
                                        )
                                    }
                                }
                            }

                            VideoSection.ACTRESSES -> {
                                val ranking = sort == ActressFilterOptions.SORT_RANKING
                                ToolbarOptionsButton { dismiss ->
                                    FilterSheet(
                                        sort = sort,
                                        ranking = ranking,
                                        onSortChange = onSortChange,
                                        filters = filters,
                                        onFilterChange = onFilterChange,
                                        onResetFilters = onResetFilters,
                                        onDismiss = dismiss,
                                    )
                                }
                            }

                            else -> Unit
                        }
                        libraryAction()
                    }
                }
            },
        )

}
}

private val VideoChoiceSections = listOf(
    VideoSection.ACTRESSES,
    VideoSection.GENRES,
    VideoSection.MAKERS,
    VideoSection.CHANNELS,
    VideoSection.HOT,
)

/** 默认入口只呈现选择，不取回封面。 */
@Composable
private fun VideoChoiceContent(
    onSelect: (VideoSection) -> Unit,
    scrollToTopSignal: Int,
    topInset: androidx.compose.ui.unit.Dp,
) {
    val listState = rememberLazyListState()
    LaunchedEffect(scrollToTopSignal) {
        if (scrollToTopSignal > 0) listState.animateScrollToItem(0)
    }
    LazyColumn(
        state = listState,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(
            start = 16.dp,
            end = 16.dp,
            top = topInset,
            bottom = LocalFloatingNavigationBarInset.current + 32.dp,
        ),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item(key = "intro") {
            Column(
                modifier = Modifier.padding(start = 4.dp, end = 4.dp, bottom = 4.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = stringResource(R.string.video_choice_title),
                    style = MaterialTheme.typography.headlineMedium,
                )
                Text(
                    text = stringResource(R.string.video_choice_body),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        item(key = "sections-group") {
            GroupSurface {
                VideoChoiceSections.forEachIndexed { index, section ->
                    if (index > 0) GroupDivider(start = 74.dp)
                    val (icon, shape, tone) = when (section) {
                        VideoSection.ACTRESSES -> Triple(
                            Icons.Outlined.Face,
                            MaterialShapes.Cookie9Sided.toShape(),
                            MaterialTheme.colorScheme.primaryContainer to MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                        VideoSection.GENRES -> Triple(
                            Icons.Outlined.Category,
                            MaterialShapes.Clover4Leaf.toShape(),
                            MaterialTheme.colorScheme.secondaryContainer to MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                        VideoSection.MAKERS -> Triple(
                            Icons.Outlined.Movie,
                            MaterialShapes.Arch.toShape(),
                            MaterialTheme.colorScheme.tertiaryContainer to MaterialTheme.colorScheme.onTertiaryContainer,
                        )
                        VideoSection.CHANNELS -> Triple(
                            Icons.Outlined.LiveTv,
                            MaterialShapes.Sunny.toShape(),
                            MaterialTheme.colorScheme.secondaryContainer to MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                        else -> Triple(
                            Icons.Outlined.LocalFireDepartment,
                            MaterialShapes.SoftBurst.toShape(),
                            MaterialTheme.colorScheme.primaryContainer to MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                    val interactionSource = remember { MutableInteractionSource() }
                    Surface(
                        onClick = { onSelect(section) },
                        interactionSource = interactionSource,
                        color = androidx.compose.ui.graphics.Color.Transparent,
                        modifier = Modifier.fillMaxWidth().pressScale(interactionSource, pressedScale = 0.985f),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            ExpressiveIconBadge(
                                icon = icon,
                                shape = shape,
                                containerColor = tone.first,
                                contentColor = tone.second,
                                size = 44.dp,
                                iconSize = 21.dp,
                            )
                            Text(
                                text = stringResource(section.labelRes),
                                style = MaterialTheme.typography.titleMedium,
                                modifier = Modifier.weight(1f),
                            )
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun VideoSectionControl(
    selected: VideoSection,
    options: List<VideoSection>,
    onSelect: (VideoSection) -> Unit,
) {
    VideoOptionMenu(
        text = stringResource(selected.labelRes),
        options = options,
        selected = selected,
        onSelect = { if (it != selected) onSelect(it) },
        optionLabel = { stringResource(it.labelRes) },
        titleStyle = true,
    )
}

/**
 * 「频道」栏目：站点导航里的策展列表（素人 / 无码影片 / 亚洲 AV …）。
 *
 * NOTE: 分组是**排版**，不是层级——所有行平铺在同一页、没有可折叠的第二级。所以站点把
 * 「韩国直播」塞进「亚洲 AV」组这件事，不会在我们这里多冒出一层结构；界面上直播单独成组
 * （见 [splitLiveGroup]）。
 */
@Composable
private fun ChannelsContent(
    state: ChannelsUiState,
    onRetry: () -> Unit,
    onOpen: (path: String, title: String) -> Unit,
    scrollToTopSignal: Int,
) {
    when (state) {
        ChannelsUiState.Loading -> LoadingHint()

        ChannelsUiState.Empty -> EmptyHint(
            icon = Icons.AutoMirrored.Outlined.List,
            title = stringResource(R.string.list_empty_title),
        )

        is ChannelsUiState.Error -> ErrorHint(state.message.text(), onRetry)

        is ChannelsUiState.Content -> {
            val liveTitle = stringResource(R.string.video_channels_live)
            val groups = remember(state.groups, liveTitle) { splitLiveGroup(state.groups, liveTitle) }
            val listState = rememberLazyListState()
            LaunchedEffect(scrollToTopSignal) {
                if (scrollToTopSignal > 0) listState.animateScrollToItem(0)
            }
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(
                    start = 16.dp,
                    end = 16.dp,
                    top = LocalSearchBarInset.current + 8.dp,
                    bottom = LocalFloatingNavigationBarInset.current + 8.dp,
                ),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                groups.forEach { group ->
                    item(key = "group-${group.title}") {
                        Text(
                            text = group.title,
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(top = 8.dp, bottom = 2.dp),
                        )
                    }
                    group.items.forEach { navItem ->
                        item(key = "${group.title}-${navItem.path}") {
                            ChannelRow(
                                name = navItem.name,
                                onClick = { onOpen(navItem.path, navItem.name) },
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 把直播两项从站点分组里摘出来、单独成组。
 *
 * NOTE: 站点把 `韩国直播 / 中国直播` 放在「亚洲 AV」组里——那是编辑排版。性质上它们是另一类
 * 列表（直播合集，不是片商频道），混在片商堆里读起来像同一类东西。
 */
private fun splitLiveGroup(groups: List<NavGroup>, liveTitle: String): List<NavGroup> {
    val live = mutableListOf<NavItem>()
    val kept = groups.mapNotNull { group ->
        val rest = group.items.filterNot { item ->
            (item.path in ChannelRules.livePaths).also { isLive -> if (isLive) live += item }
        }
        if (rest.isEmpty()) null else group.copy(items = rest)
    }
    return if (live.isEmpty()) kept else kept + NavGroup(title = liveTitle, items = live)
}

/** 频道栏目里的一行。NOTE: `Surface(onClick)` 自带容器色、圆角、涟漪与整行可点的无障碍语义。 */
@Composable
private fun ChannelRow(name: String, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(text = name, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** 四组筛选：身高 / 罩杯 / 年龄 / 出道年份。选项来自 [ActressFilterOptions]（对照 legacy 常量表）。 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FilterSheet(
    sort: String,
    ranking: Boolean,
    onSortChange: (String) -> Unit,
    filters: Map<String, String>,
    onFilterChange: (key: String, value: String?) -> Unit,
    onResetFilters: () -> Unit,
    onDismiss: () -> Unit,
) {
    Column(Modifier.fillMaxWidth().padding(bottom = 24.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(stringResource(R.string.video_filter_title), style = MaterialTheme.typography.titleMedium)
            Spacer(Modifier.weight(1f))
            if (filters.isNotEmpty()) {
                TextButton(onClick = onResetFilters, enabled = !ranking) {
                    Text(stringResource(R.string.video_clear))
                }
            }
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_done)) }
        }

        LazyColumn(modifier = Modifier.fillMaxWidth().height(520.dp)) {
            item(key = "sort") {
                ToolbarRadioGroup(
                    title = stringResource(R.string.list_sort_title),
                    options = ActressFilterOptions.sorts.map { it.value },
                    selected = sort,
                    onSelect = { value ->
                        value?.let { if (it != sort) onSortChange(it) }
                        onDismiss()
                    },
                    optionLabel = { sortLabel(it) },
                )
            }
            ActressFilterOptions.sections.forEach { section ->
                item(key = "title-${section.key}") {
                    Text(
                        text = sectionTitle(section.key),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 24.dp, top = 16.dp, bottom = 8.dp),
                    )
                }
                item(key = "options-${section.key}") {
                    FlowRow(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        section.options.forEach { option ->
                            FilterChip(
                                selected = filters[section.key] == option.value,
                                enabled = !ranking,
                                // 再点一次同一项 = 取消这一组筛选。
                                onClick = {
                                    val next = if (filters[section.key] == option.value) null else option.value
                                    onFilterChange(section.key, next)
                                },
                                label = { Text(optionLabel(section.key, option.value)) },
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 女优单元格：双列，头像 + 名字 + 条数 + 出道（后两行按数据有无出现）。
 *
 * NOTE: 双列后单元格只有 158dp，头像 44dp + 12dp 间距留给文字 102dp——名字超过 5~6 个汉字会截断，
 * 这是换取「一屏多 60% 条目」的代价，已确认可接受。
 */
@Composable
private fun ActressCell(item: DirectoryItem, onClick: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // NOTE: 没有头像时不做"灰色空圈 + 中性首字"（那看起来像加载失败），改成 M3E 的 expressive 形状
        // + 三种色调容器里的首字：形状与配色都由条目 id 决定，同一女优每次进来都一样（不会闪），
        // 但不同条目之间有细微差异——这就是那点"小惊喜"，成本只有十几行、不引任何资源。
        val tone = remember(item.id) { Math.floorMod(item.id.hashCode(), 3) }
        val containerColor = when (tone) {
            0 -> MaterialTheme.colorScheme.primaryContainer
            1 -> MaterialTheme.colorScheme.secondaryContainer
            else -> MaterialTheme.colorScheme.tertiaryContainer
        }
        val contentColor = when (tone) {
            0 -> MaterialTheme.colorScheme.onPrimaryContainer
            1 -> MaterialTheme.colorScheme.onSecondaryContainer
            else -> MaterialTheme.colorScheme.onTertiaryContainer
        }
        val placeholderShape = if (item.imageUrl == null) MaterialShapes.Cookie9Sided.toShape() else null
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(placeholderShape ?: CircleShape)
                .background(if (item.imageUrl != null) MaterialTheme.colorScheme.surfaceContainerHigh else containerColor),
            // NOTE: 居中必须写在这一层。之前里面又套了一个 `Box(contentAlignment = Center)`，
            // 但内层没给尺寸、只包住文字，结果整块被摆在圆的左上角，还被圆形裁掉一角。
            contentAlignment = Alignment.Center,
        ) {
            if (item.imageUrl != null) {
                AsyncImage(
                    model = item.imageUrl,
                    contentDescription = item.name,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            } else {
                Text(
                    text = item.name.take(1),
                    style = MaterialTheme.typography.titleMedium,
                    color = contentColor,
                )
            }
        }

        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = item.name,
                style = MaterialTheme.typography.bodyLarge,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            item.countText?.let { count ->
                Text(
                    text = count,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            item.debutText?.let { debut ->
                Text(
                    text = debut,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

/**
 * 类型 / 厂商单元格：三列卡片。
 *
 * NOTE: 这两类没有头像图，纯文字铺满三列会变成一片「没有样式的名单」，和其余页面的容器语言脱节；
 * 所以给每个格子一张 `surfaceContainer` 圆角面（与「设置」「我的」分组同一档），名称固定两行、
 * 条数压底——这样一屏仍是三列十几行，但每一格都有明确的边界与层级。
 */
@Composable
private fun DirectoryTextCell(item: DirectoryItem, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        // NOTE: 固定卡片高度 + 名称与条数分居两端：厂商名一行两行都有（Moody's / Wanz Factory），
        // 让高度随内容变会让同一行的卡片高低不齐；固定高度后条数永远压在同一基线上，看着是刻意的统计卡。
        Column(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp).height(56.dp),
            verticalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = item.name,
                style = MaterialTheme.typography.bodyMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            item.countText?.let { count ->
                Text(
                    text = count,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

// NOTE: 筛选选项的**值**在 `:core`（纯 JVM 没有资源系统），文案在这里拼：
// 罩杯和出道年份要带单位，身高/年龄本身是中性格式，不需要翻译。
@Composable
private fun sortLabel(value: String): String = when (value) {
    "debut" -> stringResource(R.string.sort_debut)
    "ranking" -> stringResource(R.string.sort_ranking)
    else -> stringResource(R.string.sort_videos)
}

@Composable
private fun sectionTitle(key: String): String = when (key) {
    "height" -> stringResource(R.string.filter_height)
    "cup" -> stringResource(R.string.filter_cup)
    "age" -> stringResource(R.string.filter_age)
    else -> stringResource(R.string.filter_debut)
}

@Composable
private fun optionLabel(sectionKey: String, value: String): String = when (sectionKey) {
    "cup" -> stringResource(R.string.filter_cup_value, value)
    "debut" -> stringResource(R.string.filter_debut_value, value.toIntOrNull() ?: 0)
    "height" -> value.replace("-", " - ") + "cm"
    // 年龄：站点的区间语义（首个 "< 20"、末个 "> 60"），其余原样展示。
    else -> when (value) {
        "0-20" -> "< 20"
        "60-99" -> "> 60"
        else -> value.replace("-", " - ")
    }
}