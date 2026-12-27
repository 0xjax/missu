@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.settings

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.LinkOff
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material.icons.outlined.Upload
import androidx.compose.material.icons.outlined.Wifi
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.data.api.InvalidCredentialsException
import app.missu.data.api.SessionExpiredException
import app.missu.data.sync.AndroidBackupBridge
import app.missu.data.sync.DataSyncHost
import app.missu.data.sync.InvalidBackupException
import app.missu.data.sync.LanNsdDiscovery
import app.missu.data.sync.LanSyncPeer
import app.missu.data.sync.SyncScope
import app.missu.ui.common.UiMessage
import app.missu.ui.common.text
import app.missu.ui.components.GroupDivider
import app.missu.ui.components.GroupSurface
import app.missu.ui.components.MissuBottomSheet
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.text.DateFormat
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Date

private const val MAX_IMPORT_BYTES = 16 * 1024 * 1024

private sealed interface SyncFeedback {
    val isError: Boolean

    data class ExportSuccess(val recordCount: Int) : SyncFeedback {
        override val isError: Boolean = false
    }

    data class ImportSuccess(val changedCount: Int) : SyncFeedback {
        override val isError: Boolean = false
    }

    data class LanSuccess(val mergedCount: Int, val clockSkewWarning: Boolean) : SyncFeedback {
        override val isError: Boolean = false
    }

    data object NeedAddress : SyncFeedback {
        override val isError: Boolean = true
    }

    data object NeedCode : SyncFeedback {
        override val isError: Boolean = true
    }

    data object WrongCode : SyncFeedback {
        override val isError: Boolean = true
    }

    data object InvalidFile : SyncFeedback {
        override val isError: Boolean = true
    }

    data class SyncError(val uiMessage: UiMessage? = null) : SyncFeedback {
        override val isError: Boolean = true
    }
}

private enum class SyncBusyAction {
    EXPORT,
    IMPORT,
    DISCOVER,
    LAN_PAIR,
    LAN_SYNC,
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun DataSyncSheet(
    host: DataSyncHost,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    val nsdDiscovery = remember(context) { LanNsdDiscovery(context) }
    DisposableEffect(nsdDiscovery) {
        nsdDiscovery.start()
        onDispose { nsdDiscovery.stop() }
    }
    val nsdPeers by nsdDiscovery.peers.collectAsState()

    var udpPeers by remember { mutableStateOf<List<LanSyncPeer>>(emptyList()) }
    var scannedOnce by remember { mutableStateOf(false) }

    val mergedPeers = remember(nsdPeers, udpPeers) {
        val byKey = LinkedHashMap<String, LanSyncPeer>()
        nsdPeers.forEach { p -> byKey[p.hostDeviceId.ifBlank { p.address }] = p }
        udpPeers.forEach { p ->
            val key = p.hostDeviceId.ifBlank { p.address }
            if (!byKey.containsKey(key)) byKey[key] = p
        }
        byKey.values.toList()
    }

    var pairedHost by remember { mutableStateOf(host.lanClient.pairedHost()) }
    var syncScope by remember { mutableStateOf(host.lanClient.syncScope()) }
    var peerOnline by remember { mutableStateOf<Boolean?>(null) }

    var address by remember { mutableStateOf(host.lanClient.lastAddress()) }
    var selectedFingerprint by remember { mutableStateOf("") }
    var pairCode by remember { mutableStateOf("") }
    var showManualAddress by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf<SyncBusyAction?>(null) }
    var feedback by remember { mutableStateOf<SyncFeedback?>(null) }

    fun updateScope(transform: (SyncScope) -> SyncScope) {
        val next = transform(syncScope)
        syncScope = next
        host.lanClient.setSyncScope(next)
    }

    fun triggerUdpDiscover() {
        if (busy != null) return
        scope.launch {
            busy = SyncBusyAction.DISCOVER
            try {
                udpPeers = host.lanClient.discoverPeers()
                scannedOnce = true
            } catch (error: CancellationException) {
                throw error
            } catch (_: Throwable) {
                scannedOnce = true
            } finally {
                busy = null
            }
        }
    }

    // 打开弹窗时做一次 UDP 兜底发现（与持续运行的 mDNS NsdManager 并行互补）
    LaunchedEffect(host.lanClient) {
        triggerUdpDiscover()
    }

    // 当 mDNS / UDP 发现列表更新时：
    // 1) 已配对态自动跟踪电脑端新 IP/端口并更新；
    // 2) 未配对态在仅发现 1 台电脑时自动选中。
    LaunchedEffect(mergedPeers, pairedHost?.hostDeviceId, pairedHost?.fingerprint) {
        val currentPaired = pairedHost
        if (currentPaired != null) {
            val matched = mergedPeers.firstOrNull { peer ->
                (currentPaired.hostDeviceId.isNotBlank() && peer.hostDeviceId == currentPaired.hostDeviceId) ||
                    (currentPaired.fingerprint.isNotBlank() && peer.fingerprint == currentPaired.fingerprint)
            }
            if (matched != null && matched.address != currentPaired.address) {
                host.lanClient.updatePairedHostAddress(
                    address = matched.address,
                    port = matched.port,
                    hostName = matched.name,
                    fingerprint = matched.fingerprint,
                )
                pairedHost = host.lanClient.pairedHost()
            }
        } else if (mergedPeers.size == 1 && address.isBlank()) {
            address = mergedPeers[0].address
            selectedFingerprint = mergedPeers[0].fingerprint
        } else if (mergedPeers.isNotEmpty()) {
            mergedPeers.firstOrNull { it.address == address.trim() }?.let {
                selectedFingerprint = it.fingerprint
            }
        }
    }

    // 已配对时静默探测目标电脑是否局域网在线
    LaunchedEffect(pairedHost?.address, pairedHost?.fingerprint, mergedPeers.size) {
        val currentPaired = pairedHost ?: return@LaunchedEffect
        val ping = host.lanClient.pingHost(currentPaired.address, currentPaired.fingerprint)
        peerOnline = ping.online
        if (ping.online && ping.hostName.isNotBlank() && ping.hostName != currentPaired.hostName) {
            host.lanClient.updatePairedHostAddress(
                address = currentPaired.address,
                port = currentPaired.port,
                hostName = ping.hostName,
                fingerprint = ping.fingerprint,
            )
            pairedHost = host.lanClient.pairedHost()
        }
    }

    val exportLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            busy = SyncBusyAction.EXPORT
            feedback = null
            try {
                host.onBeforeExport()
                val recordCount = withContext(Dispatchers.IO) {
                    val snapshot = host.bridge.exportSnapshot()
                    val payload = AndroidBackupBridge.encodePretty(snapshot).toByteArray(Charsets.UTF_8)
                    val out = context.contentResolver.openOutputStream(uri)
                        ?: throw IOException("Unable to open backup target")
                    out.use { stream ->
                        stream.write(payload)
                        stream.flush()
                    }
                    AndroidBackupBridge.countRecords(snapshot)
                }
                feedback = SyncFeedback.ExportSuccess(recordCount)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Throwable) {
                feedback = error.toSyncFeedback()
            } finally {
                busy = null
            }
        }
    }

    val importLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            busy = SyncBusyAction.IMPORT
            feedback = null
            try {
                host.onBeforeExport()
                val changedCount = withContext(Dispatchers.IO) {
                    val rawText = readBoundedUtf8(context, uri)
                    val remote = AndroidBackupBridge.parseAndValidate(rawText)
                    val local = host.bridge.exportSnapshot()
                    val result = host.bridge.mergeLocallyOrViaGo(local, remote, host.lanClient.goCoreManager)
                    host.bridge.applyMergedSnapshot(result.merged, scope = syncScope, onSettingsUpdated = null)
                    result.changedCount
                }
                host.onSyncApplied()
                feedback = SyncFeedback.ImportSuccess(changedCount)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Throwable) {
                feedback = error.toSyncFeedback()
            } finally {
                busy = null
            }
        }
    }

    MissuBottomSheet(
        onDismissRequest = onDismiss,
        skipPartiallyExpanded = true,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .imePadding()
                .padding(horizontal = 16.dp, vertical = 4.dp),
        ) {
            Text(
                text = stringResource(R.string.settings_data_sync),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = stringResource(R.string.settings_data_sync_note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp),
            )

            feedback?.let { current ->
                Spacer(Modifier.height(12.dp))
                SyncFeedbackBanner(current)
            }

            // 1. 局域网直连同步（已配对一键直连 / 未配对一次 6 位码配对）
            Spacer(Modifier.height(16.dp))
            Text(
                text = stringResource(R.string.sync_lan_title),
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Spacer(Modifier.height(8.dp))

            GroupSurface {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(16.dp),
                ) {
                    val currentPaired = pairedHost
                    if (currentPaired != null) {
                        // --- 已配对态：状态点 + 1 行摘要 + 一键双向同步 + 解除配对 ---
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Computer,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = currentPaired.hostName,
                                    style = MaterialTheme.typography.titleSmall,
                                )
                                Spacer(Modifier.height(2.dp))
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    val dotColor = when (peerOnline) {
                                        true -> Color(0xFF2E7D32)
                                        false -> MaterialTheme.colorScheme.outline
                                        null -> MaterialTheme.colorScheme.outlineVariant
                                    }
                                    Box(
                                        modifier = Modifier
                                            .size(8.dp)
                                            .clip(CircleShape)
                                            .background(dotColor),
                                    )
                                    Text(
                                        text = when (peerOnline) {
                                            true -> stringResource(R.string.sync_lan_online)
                                            false -> stringResource(R.string.sync_lan_offline)
                                            null -> stringResource(R.string.sync_lan_discovering)
                                        },
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }

                        if (currentPaired.lastSyncAt > 0L) {
                            Spacer(Modifier.height(8.dp))
                            val formattedTime = remember(currentPaired.lastSyncAt) {
                                DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT)
                                    .format(Date(currentPaired.lastSyncAt))
                            }
                            val summaryTail = if (currentPaired.lastChangedCount > 0) {
                                stringResource(R.string.sync_lan_summary_updated, currentPaired.lastChangedCount)
                            } else {
                                stringResource(R.string.sync_lan_up_to_date)
                            }
                            Text(
                                text = "${stringResource(R.string.sync_lan_last_sync, formattedTime)} · $summaryTail",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }

                        Spacer(Modifier.height(14.dp))
                        FilledTonalButton(
                            onClick = {
                                scope.launch {
                                    busy = SyncBusyAction.LAN_SYNC
                                    feedback = null
                                    try {
                                        val outcome = host.lanClient.syncPaired(
                                            bridge = host.bridge,
                                            onBeforeExport = host.onBeforeExport,
                                            onSettingsUpdated = host.onSyncApplied,
                                        )
                                        pairedHost = host.lanClient.pairedHost()
                                        peerOnline = true
                                        feedback = SyncFeedback.LanSuccess(
                                            mergedCount = outcome.mergedCount,
                                            clockSkewWarning = outcome.clockSkewWarning,
                                        )
                                    } catch (error: CancellationException) {
                                        throw error
                                    } catch (error: Throwable) {
                                        feedback = error.toSyncFeedback()
                                    } finally {
                                        busy = null
                                    }
                                }
                            },
                            enabled = busy == null,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            if (busy == SyncBusyAction.LAN_SYNC) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Outlined.Sync,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                )
                            }
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = stringResource(
                                    if (busy == SyncBusyAction.LAN_SYNC) {
                                        R.string.sync_lan_syncing
                                    } else {
                                        R.string.sync_lan_sync_now
                                    },
                                ),
                            )
                        }

                        Spacer(Modifier.height(8.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            OutlinedButton(
                                onClick = {
                                    scope.launch {
                                        busy = SyncBusyAction.DISCOVER
                                        try {
                                            udpPeers = host.lanClient.discoverPeers()
                                            val cur = host.lanClient.pairedHost()
                                            if (cur != null) {
                                                peerOnline = host.lanClient.pingHost(cur.address, cur.fingerprint).online
                                            }
                                        } catch (error: CancellationException) {
                                            throw error
                                        } catch (_: Throwable) {
                                            peerOnline = false
                                        } finally {
                                            busy = null
                                        }
                                    }
                                },
                                enabled = busy == null,
                                modifier = Modifier.weight(1f),
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.Refresh,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                )
                                Spacer(Modifier.width(6.dp))
                                Text(stringResource(R.string.sync_lan_discover))
                            }

                            OutlinedButton(
                                onClick = {
                                    host.lanClient.unpair()
                                    pairedHost = null
                                    peerOnline = null
                                    pairCode = ""
                                    feedback = null
                                },
                                enabled = busy == null,
                                modifier = Modifier.weight(1f),
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.LinkOff,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                )
                                Spacer(Modifier.width(6.dp))
                                Text(stringResource(R.string.sync_lan_unpair))
                            }
                        }
                    } else {
                        // --- 未配对态：实时 mDNS/UDP 发现 + 一次性 6 位配对码 ---
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Wifi,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                            )
                            Text(
                                text = stringResource(R.string.sync_lan_pair_new),
                                style = MaterialTheme.typography.titleSmall,
                                modifier = Modifier.weight(1f),
                            )
                            OutlinedButton(
                                onClick = { triggerUdpDiscover() },
                                enabled = busy == null,
                            ) {
                                if (busy == SyncBusyAction.DISCOVER) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(16.dp),
                                        strokeWidth = 2.dp,
                                    )
                                    Spacer(Modifier.width(6.dp))
                                    Text(stringResource(R.string.sync_lan_discovering))
                                } else {
                                    Icon(
                                        imageVector = Icons.Outlined.Refresh,
                                        contentDescription = null,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Spacer(Modifier.width(6.dp))
                                    Text(stringResource(R.string.sync_lan_discover))
                                }
                            }
                        }

                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = stringResource(R.string.sync_lan_note),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )

                        if (mergedPeers.isNotEmpty()) {
                            Spacer(Modifier.height(10.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                mergedPeers.forEach { peer ->
                                    val selected = address.trim() == peer.address
                                    FilterChip(
                                        selected = selected,
                                        onClick = {
                                            address = peer.address
                                            selectedFingerprint = peer.fingerprint
                                        },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Outlined.Computer,
                                                contentDescription = null,
                                                modifier = Modifier.size(16.dp),
                                            )
                                        },
                                        label = { Text("${peer.name} · ${peer.address}") },
                                    )
                                }
                            }
                        } else if (scannedOnce && busy != SyncBusyAction.DISCOVER) {
                            Spacer(Modifier.height(8.dp))
                            Text(
                                text = stringResource(R.string.sync_lan_no_peers),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }

                        Spacer(Modifier.height(10.dp))
                        OutlinedTextField(
                            value = pairCode,
                            onValueChange = { raw ->
                                pairCode = raw.filter { it.isDigit() }.take(6)
                            },
                            label = { Text(stringResource(R.string.sync_lan_pair_code)) },
                            placeholder = { Text(stringResource(R.string.sync_lan_code_hint)) },
                            singleLine = true,
                            enabled = busy == null,
                            keyboardOptions = KeyboardOptions(
                                keyboardType = KeyboardType.Number,
                                imeAction = ImeAction.Done,
                            ),
                            modifier = Modifier.fillMaxWidth(),
                        )

                        val showAddressField = showManualAddress || (mergedPeers.isEmpty() && scannedOnce)
                        if (!showAddressField) {
                            TextButton(
                                onClick = { showManualAddress = true },
                                modifier = Modifier.align(Alignment.End),
                            ) {
                                Text(stringResource(R.string.sync_lan_manual_toggle))
                            }
                        } else {
                            Spacer(Modifier.height(10.dp))
                            OutlinedTextField(
                                value = address,
                                onValueChange = {
                                    address = it
                                    selectedFingerprint = mergedPeers.firstOrNull { p -> p.address == it.trim() }?.fingerprint.orEmpty()
                                },
                                label = { Text(stringResource(R.string.sync_lan_address_label)) },
                                placeholder = { Text(stringResource(R.string.sync_lan_address_hint)) },
                                singleLine = true,
                                enabled = busy == null,
                                keyboardOptions = KeyboardOptions(
                                    keyboardType = KeyboardType.Uri,
                                    imeAction = ImeAction.Done,
                                ),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }

                        Spacer(Modifier.height(12.dp))
                        FilledTonalButton(
                            onClick = {
                                val cleanAddr = address.trim()
                                val cleanCode = pairCode.trim()
                                if (cleanAddr.isEmpty()) {
                                    feedback = SyncFeedback.NeedAddress
                                    return@FilledTonalButton
                                }
                                if (cleanCode.length != 6) {
                                    feedback = SyncFeedback.NeedCode
                                    return@FilledTonalButton
                                }
                                scope.launch {
                                    busy = SyncBusyAction.LAN_PAIR
                                    feedback = null
                                    try {
                                        val outcome = host.lanClient.pairAndSync(
                                            address = cleanAddr,
                                            pairCode = cleanCode,
                                            fingerprint = selectedFingerprint,
                                            bridge = host.bridge,
                                            onBeforeExport = host.onBeforeExport,
                                            onSettingsUpdated = host.onSyncApplied,
                                        )
                                        pairedHost = host.lanClient.pairedHost()
                                        peerOnline = true
                                        pairCode = ""
                                        feedback = SyncFeedback.LanSuccess(
                                            mergedCount = outcome.mergedCount,
                                            clockSkewWarning = outcome.clockSkewWarning,
                                        )
                                    } catch (error: CancellationException) {
                                        throw error
                                    } catch (error: Throwable) {
                                        feedback = error.toSyncFeedback()
                                    } finally {
                                        busy = null
                                    }
                                }
                            },
                            enabled = busy == null,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            if (busy == SyncBusyAction.LAN_PAIR) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Outlined.Sync,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                )
                            }
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = stringResource(
                                    if (busy == SyncBusyAction.LAN_PAIR) {
                                        R.string.sync_lan_pairing
                                    } else {
                                        R.string.sync_lan_pair_action
                                    },
                                ),
                            )
                        }
                    }
                }
            }

            // 2. 极简 3 项同步范围开关（默认全开；跨端取交集，关闭项绝不读写）
            Spacer(Modifier.height(16.dp))
            Text(
                text = stringResource(R.string.sync_scope_title),
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Spacer(Modifier.height(8.dp))

            GroupSurface {
                SyncScopeRow(
                    title = stringResource(R.string.sync_scope_library),
                    checked = syncScope.library,
                    enabled = busy == null,
                    onCheckedChange = { checked -> updateScope { it.copy(library = checked) } },
                )
                GroupDivider()
                SyncScopeRow(
                    title = stringResource(R.string.sync_scope_usage),
                    checked = syncScope.usage,
                    enabled = busy == null,
                    onCheckedChange = { checked -> updateScope { it.copy(usage = checked) } },
                )
                GroupDivider()
                SyncScopeRow(
                    title = stringResource(R.string.sync_scope_preferences),
                    checked = syncScope.preferences,
                    enabled = busy == null,
                    onCheckedChange = { checked -> updateScope { it.copy(preferences = checked) } },
                )
            }

            // 3. 本地备份（导出 / 导入并合并）
            Spacer(Modifier.height(16.dp))
            Text(
                text = stringResource(R.string.sync_local_backup),
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Spacer(Modifier.height(8.dp))

            GroupSurface {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(16.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    FilledTonalButton(
                        onClick = {
                            val dateStamp = LocalDate.now().format(DateTimeFormatter.BASIC_ISO_DATE)
                            exportLauncher.launch("missu-backup-$dateStamp.json")
                        },
                        enabled = busy == null,
                        modifier = Modifier.weight(1f),
                    ) {
                        if (busy == SyncBusyAction.EXPORT) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Outlined.Upload,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                        Spacer(Modifier.width(8.dp))
                        Text(text = stringResource(R.string.sync_export))
                    }

                    FilledTonalButton(
                        onClick = {
                            importLauncher.launch(arrayOf("application/json", "text/plain", "*/*"))
                        },
                        enabled = busy == null,
                        modifier = Modifier.weight(1f),
                    ) {
                        if (busy == SyncBusyAction.IMPORT) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Outlined.Download,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                        Spacer(Modifier.width(8.dp))
                        Text(text = stringResource(R.string.sync_import))
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
        }
    }
}

@Composable
private fun SyncScopeRow(
    title: String,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    ListItem(
        modifier = Modifier.toggleable(
            value = checked,
            enabled = enabled,
            role = Role.Switch,
            onValueChange = onCheckedChange,
        ),
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        trailingContent = {
            Switch(checked = checked, onCheckedChange = null, enabled = enabled)
        },
    ) {
        Text(text = title, style = MaterialTheme.typography.bodyLarge)
    }
}

@Composable
private fun SyncFeedbackBanner(feedback: SyncFeedback) {
    val containerColor = if (feedback.isError) {
        MaterialTheme.colorScheme.errorContainer
    } else {
        MaterialTheme.colorScheme.secondaryContainer
    }
    val contentColor = if (feedback.isError) {
        MaterialTheme.colorScheme.onErrorContainer
    } else {
        MaterialTheme.colorScheme.onSecondaryContainer
    }
    val message = when (feedback) {
        is SyncFeedback.ExportSuccess -> stringResource(R.string.sync_export_success, feedback.recordCount)
        is SyncFeedback.ImportSuccess -> stringResource(R.string.sync_import_success, feedback.changedCount)
        is SyncFeedback.LanSuccess -> if (feedback.clockSkewWarning) {
            stringResource(R.string.sync_lan_clock_skew_warn, feedback.mergedCount)
        } else {
            stringResource(R.string.sync_lan_success, feedback.mergedCount)
        }
        SyncFeedback.NeedAddress -> stringResource(R.string.sync_lan_need_address)
        SyncFeedback.NeedCode -> stringResource(R.string.sync_lan_need_code)
        SyncFeedback.WrongCode -> stringResource(R.string.sync_lan_wrong_code)
        SyncFeedback.InvalidFile -> stringResource(R.string.sync_error_invalid_file)
        is SyncFeedback.SyncError -> feedback.uiMessage?.text() ?: stringResource(R.string.sync_error_failed)
    }

    Surface(
        color = containerColor,
        contentColor = contentColor,
        shape = MaterialTheme.shapes.medium,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = message,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        )
    }
}

private fun readBoundedUtf8(context: android.content.Context, uri: Uri): String {
    val input = context.contentResolver.openInputStream(uri)
        ?: throw IOException("Unable to open backup file")
    input.use { stream ->
        val out = ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        var total = 0
        while (true) {
            val read = stream.read(buf)
            if (read <= 0) break
            total += read
            if (total > MAX_IMPORT_BYTES) {
                throw InvalidBackupException("Backup file exceeds 16 MiB limit")
            }
            out.write(buf, 0, read)
        }
        return out.toString(Charsets.UTF_8.name())
    }
}

private fun Throwable.toSyncFeedback(): SyncFeedback = when (this) {
    is InvalidBackupException -> SyncFeedback.InvalidFile
    is InvalidCredentialsException -> SyncFeedback.WrongCode
    is SessionExpiredException -> SyncFeedback.WrongCode
    is IOException -> SyncFeedback.SyncError(UiMessage.Network)
    else -> SyncFeedback.SyncError(null)
}
