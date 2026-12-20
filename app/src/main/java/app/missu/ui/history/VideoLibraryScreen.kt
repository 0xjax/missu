@file:OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)

package app.missu.ui.history

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.model.PlaylistSummary
import app.missu.data.store.HistoryEntry
import app.missu.data.store.ListHistoryEntry
import app.missu.data.store.VideoFavoriteEntry
import app.missu.ui.common.UiMessage
import app.missu.ui.components.ExpressiveTabBar
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.PageTopBar
import app.missu.ui.playlists.PlaylistsContent
import app.missu.ui.playlists.PlaylistsUiState
import app.missu.ui.saved.SavedContent
import app.missu.ui.saved.SavedUiState
import app.missu.ui.settings.ContentSettingsButton
import app.missu.ui.settings.SectionLabel
import app.missu.ui.list.ToolbarRadioGroup

@Composable
fun VideoLibraryScreen(
    entries: List<HistoryEntry>,
    listEntries: List<ListHistoryEntry>,
    localFavorites: List<VideoFavoriteEntry>,
    savedState: SavedUiState,
    playlistsState: PlaylistsUiState,
    createMessage: UiMessage?,
    creating: Boolean,
    singleColumnVideos: Boolean,
    autoplay: Boolean,
    continuousReminderEnabled: Boolean,
    continuousReminderMinutes: Int,
    signedIn: Boolean,
    onOpen: (id: String, thumbnail: String?) -> Unit,
    onOpenLocalFavorite: (VideoFavoriteEntry) -> Unit,
    onOpenHistory: (HistoryEntry) -> Unit,
    onOpenList: (ListHistoryEntry) -> Unit,
    onToggleListPin: (ListHistoryEntry) -> Unit,
    onClearVideos: () -> Unit,
    onClearLists: () -> Unit,
    onSavedRetry: () -> Unit,
    onSavedLoadMore: () -> Unit,
    onPlaylistsRetry: () -> Unit,
    onOpenPlaylist: (PlaylistSummary) -> Unit,
    onCreatePlaylist: (name: String, isPublic: Boolean, onSuccess: () -> Unit) -> Unit,
    onTabChange: (Int) -> Unit,
    onOpenAccount: () -> Unit,
    onSingleColumnVideosChange: (Boolean) -> Unit,
    onAutoplayChange: (Boolean) -> Unit,
    onContinuousReminderEnabledChange: (Boolean) -> Unit,
    onContinuousReminderMinutesChange: (Int) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var selectedTab by rememberSaveable { mutableIntStateOf(0) }
    LaunchedEffect(selectedTab) { onTabChange(selectedTab) }

    Column(modifier.fillMaxSize()) {
        PageTopBar(
            title = stringResource(R.string.video_library_title),
            onBack = onBack,
            actions = {
                val canClear = when (selectedTab) {
                    1 -> entries.isNotEmpty()
                    2 -> listEntries.isNotEmpty()
                    else -> false
                }
                if (canClear) {
                    TextButton(onClick = if (selectedTab == 1) onClearVideos else onClearLists) {
                        Text(stringResource(R.string.common_clear))
                    }
                }
                ContentSettingsButton(
                    contentDescription = stringResource(R.string.settings_video),
                ) { dismiss ->
                    SectionLabel(stringResource(R.string.settings_video_list))
                    ToolbarRadioGroup(
                        title = stringResource(R.string.settings_video_columns),
                        options = listOf(1, 2),
                        selected = if (singleColumnVideos) 1 else 2,
                        onSelect = { value -> value?.let { onSingleColumnVideosChange(it == 1) } },
                        optionLabel = { value ->
                            stringResource(
                                if (value == 1) R.string.settings_video_list_single else R.string.settings_video_list_double,
                            )
                        },
                    )
                    SectionLabel(stringResource(R.string.settings_playback))
                    GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                        ListItem(
                            modifier = Modifier.toggleable(
                                value = autoplay,
                                role = Role.Switch,
                                onValueChange = onAutoplayChange,
                            ),
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            trailingContent = {
                                Switch(checked = autoplay, onCheckedChange = null)
                            },
                        ) {
                            Text(
                                text = stringResource(R.string.settings_autoplay),
                                style = MaterialTheme.typography.bodyLarge,
                            )
                        }
                    }
                    SectionLabel(stringResource(R.string.settings_continuous_reminder))
                    GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                        ListItem(
                            modifier = Modifier.toggleable(
                                value = continuousReminderEnabled,
                                role = Role.Switch,
                                onValueChange = onContinuousReminderEnabledChange,
                            ),
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            supportingContent = {
                                Text(stringResource(R.string.settings_continuous_reminder_note))
                            },
                            trailingContent = {
                                Switch(checked = continuousReminderEnabled, onCheckedChange = null)
                            },
                        ) {
                            Text(
                                text = stringResource(R.string.settings_continuous_reminder),
                                style = MaterialTheme.typography.bodyLarge,
                            )
                        }
                    }
                    ToolbarRadioGroup(
                        title = stringResource(R.string.settings_continuous_reminder),
                        options = listOf(15, 25, 45, 60),
                        selected = continuousReminderMinutes,
                        onSelect = { value -> value?.let(onContinuousReminderMinutesChange) },
                        optionLabel = { stringResource(R.string.reminder_minutes, it) },
                    )
                    SectionLabel(stringResource(R.string.settings_missav_section))
                    GroupSurface(modifier = Modifier.padding(horizontal = 16.dp)) {
                        ListItem(
                            modifier = Modifier.clickable {
                                dismiss()
                                onOpenAccount()
                            },
                            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
                            leadingContent = {
                                Icon(
                                    imageVector = Icons.Outlined.Person,
                                    contentDescription = null,
                                )
                            },
                            supportingContent = {
                                Text(
                                    stringResource(
                                        if (signedIn) {
                                            R.string.settings_missav_account_logged_in
                                        } else {
                                            R.string.settings_missav_account_note
                                        },
                                    ),
                                )
                            },
                            trailingContent = {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                    contentDescription = null,
                                )
                            },
                        ) {
                            Text(stringResource(R.string.settings_missav_account_login))
                        }
                    }
                }
            },
        )
        ExpressiveTabBar(
            tabs = listOf(
                stringResource(R.string.saved_title),
                stringResource(R.string.history_videos_tab),
                stringResource(R.string.history_lists_tab),
                stringResource(R.string.playlists_title),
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
            label = "video-library-tab",
        ) { tab ->
        when (tab) {
            0 -> SavedContent(
                state = savedState,
                onRetry = onSavedRetry,
                onLoadMore = onSavedLoadMore,
                onOpen = onOpen,
                localFavorites = localFavorites,
                onOpenLocalFavorite = onOpenLocalFavorite,
            )
            1 -> VideoHistory(entries = entries, onOpen = onOpenHistory)
            2 -> ListHistory(
                entries = listEntries,
                onOpen = onOpenList,
                onTogglePin = onToggleListPin,
            )
            else -> PlaylistsContent(
                state = playlistsState,
                onRetry = onPlaylistsRetry,
                onOpen = onOpenPlaylist,
                createMessage = createMessage,
                creating = creating,
                onCreate = onCreatePlaylist,
            )
        }
        }
    }
}
