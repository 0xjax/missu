package app.missu.data.sync

import androidx.compose.runtime.staticCompositionLocalOf
import app.missu.data.store.StartupTab

/**
 * 供设置页与数据同步抽屉访问的启动页与跨端同步宿主。
 * 由 `MainActivity` 统一注入，保证宽屏双栏与独立设置路由共享同一实时状态。
 */
data class DataSyncHost(
    val startupTab: StartupTab,
    val onStartupTabChange: (StartupTab) -> Unit,
    val bridge: AndroidBackupBridge,
    val lanClient: LanSyncClient,
    val onBeforeExport: () -> Unit,
    val onSyncApplied: () -> Unit,
)

val LocalDataSyncHost = staticCompositionLocalOf<DataSyncHost?> { null }
