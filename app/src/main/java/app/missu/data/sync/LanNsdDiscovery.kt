package app.missu.data.sync

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.net.Inet4Address
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * 基于 Android 原生 `NsdManager` 的标准 mDNS（`_missu-sync._tcp.`）实时发现器。
 *
 * 相比一次性 UDP 广播，标准 mDNS 可稳定穿透 Windows 热点/公用网络防火墙，并在同步弹窗打开期间
 * 持续监听电脑端上线、下线与 IP/端口变更，弹窗关闭时立即注销监听零后台耗电。
 */
class LanNsdDiscovery(context: Context) {

    private val nsdManager = context.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager
    private val lock = Any()
    private val resolvedPeers = LinkedHashMap<String, LanSyncPeer>()
    private val _peers = MutableStateFlow<List<LanSyncPeer>>(emptyList())
    val peers: StateFlow<List<LanSyncPeer>> = _peers.asStateFlow()

    private var discoveryListener: NsdManager.DiscoveryListener? = null
    private var started = false
    private var executor: ExecutorService? = null

    // API 34+ ServiceInfoCallback 映射（按 serviceName 跟踪以便注销）
    private val serviceInfoCallbacks = HashMap<String, Any>()

    // API 26-33 resolveService 串行队列（同一时刻仅允许一个 resolve 请求，避免 FAILURE_ALREADY_ACTIVE）
    private val legacyPendingQueue = ArrayDeque<NsdServiceInfo>()
    private var legacyResolving = false

    fun start() {
        val manager = nsdManager ?: return
        synchronized(lock) {
            if (started) return
            started = true
            executor = Executors.newSingleThreadExecutor()
        }

        val listener = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(serviceType: String) = Unit

            override fun onServiceFound(serviceInfo: NsdServiceInfo) {
                if (!serviceInfo.serviceType.contains("_missu-sync._tcp", ignoreCase = true)) {
                    return
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                    registerCallbackApi34(manager, serviceInfo)
                } else {
                    enqueueLegacyResolve(manager, serviceInfo)
                }
            }

            override fun onServiceLost(serviceInfo: NsdServiceInfo) {
                val name = serviceInfo.serviceName.orEmpty()
                if (name.isEmpty()) return
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                    unregisterCallbackApi34(manager, name)
                }
                synchronized(lock) {
                    if (resolvedPeers.remove(name) != null) {
                        publishLocked()
                    }
                }
            }

            override fun onDiscoveryStopped(serviceType: String) = Unit

            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                runCatching { manager.stopServiceDiscovery(this) }
            }

            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) {
                runCatching { manager.stopServiceDiscovery(this) }
            }
        }

        synchronized(lock) {
            discoveryListener = listener
        }
        runCatching {
            manager.discoverServices(SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, listener)
        }
    }

    fun stop() {
        val manager = nsdManager
        val listenerToStop: NsdManager.DiscoveryListener?
        val callbacksToStop: List<Any>
        val execToStop: ExecutorService?

        synchronized(lock) {
            if (!started) return
            started = false
            listenerToStop = discoveryListener
            discoveryListener = null
            callbacksToStop = serviceInfoCallbacks.values.toList()
            serviceInfoCallbacks.clear()
            legacyPendingQueue.clear()
            legacyResolving = false
            execToStop = executor
            executor = null
        }

        if (manager != null) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                callbacksToStop.forEach { cb ->
                    runCatching {
                        manager.unregisterServiceInfoCallback(cb as NsdManager.ServiceInfoCallback)
                    }
                }
            }
            if (listenerToStop != null) {
                runCatching { manager.stopServiceDiscovery(listenerToStop) }
            }
        }
        execToStop?.shutdownNow()
    }

    private fun registerCallbackApi34(manager: NsdManager, serviceInfo: NsdServiceInfo) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) return
        val name = serviceInfo.serviceName.orEmpty()
        if (name.isEmpty()) return

        val exec = synchronized(lock) {
            if (!started) return
            if (serviceInfoCallbacks.containsKey(name)) return
            executor ?: return
        }

        val callback = object : NsdManager.ServiceInfoCallback {
            override fun onServiceInfoCallbackRegistrationFailed(errorCode: Int) {
                synchronized(lock) { serviceInfoCallbacks.remove(name) }
            }

            override fun onServiceUpdated(updated: NsdServiceInfo) {
                val peer = extractPeer(updated) ?: return
                synchronized(lock) {
                    if (!started) return
                    resolvedPeers[name] = peer
                    publishLocked()
                }
            }

            override fun onServiceLost() {
                synchronized(lock) {
                    serviceInfoCallbacks.remove(name)
                    if (resolvedPeers.remove(name) != null) {
                        publishLocked()
                    }
                }
            }

            override fun onServiceInfoCallbackUnregistered() = Unit
        }

        synchronized(lock) {
            if (!started) return
            serviceInfoCallbacks[name] = callback
        }
        runCatching {
            manager.registerServiceInfoCallback(serviceInfo, exec, callback)
        }.onFailure {
            synchronized(lock) { serviceInfoCallbacks.remove(name) }
        }
    }

    private fun unregisterCallbackApi34(manager: NsdManager, name: String) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) return
        val cb = synchronized(lock) { serviceInfoCallbacks.remove(name) } ?: return
        runCatching {
            manager.unregisterServiceInfoCallback(cb as NsdManager.ServiceInfoCallback)
        }
    }

    private fun enqueueLegacyResolve(manager: NsdManager, serviceInfo: NsdServiceInfo) {
        synchronized(lock) {
            if (!started) return
            legacyPendingQueue.addLast(serviceInfo)
            if (legacyResolving) return
            legacyResolving = true
        }
        drainLegacyQueue(manager)
    }

    @Suppress("DEPRECATION")
    private fun drainLegacyQueue(manager: NsdManager) {
        val next = synchronized(lock) {
            if (!started || legacyPendingQueue.isEmpty()) {
                legacyResolving = false
                return
            }
            legacyPendingQueue.removeFirst()
        }
        runCatching {
            manager.resolveService(
                next,
                object : NsdManager.ResolveListener {
                    override fun onResolveFailed(serviceInfo: NsdServiceInfo, errorCode: Int) {
                        drainLegacyQueue(manager)
                    }

                    override fun onServiceResolved(resolved: NsdServiceInfo) {
                        val name = resolved.serviceName.orEmpty()
                        val peer = extractPeer(resolved)
                        if (name.isNotEmpty() && peer != null) {
                            synchronized(lock) {
                                if (started) {
                                    resolvedPeers[name] = peer
                                    publishLocked()
                                }
                            }
                        }
                        drainLegacyQueue(manager)
                    }
                },
            )
        }.onFailure {
            drainLegacyQueue(manager)
        }
    }

    private fun extractPeer(info: NsdServiceInfo): LanSyncPeer? {
        val port = info.port
        if (port <= 0) return null
        val ip = resolveIpv4Address(info) ?: return null
        val attrs = info.attributes.orEmpty()
        fun attr(key: String): String = attrs[key]?.toString(Charsets.UTF_8)?.trim().orEmpty()

        val name = attr("name").ifBlank { info.serviceName.orEmpty() }.ifBlank { "$ip:$port" }
        val device = attr("dev").ifBlank { "windows" }
        val hostDeviceId = attr("id")
        val fingerprint = attr("fp")

        return LanSyncPeer(
            name = name,
            device = device,
            address = "$ip:$port",
            port = port,
            fingerprint = fingerprint,
            hostDeviceId = hostDeviceId,
        )
    }

    private fun resolveIpv4Address(info: NsdServiceInfo): String? {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val v4 = info.hostAddresses
                .firstOrNull { it is Inet4Address && !it.isLoopbackAddress && !it.isLinkLocalAddress }
            if (v4 != null) return v4.hostAddress
        }
        @Suppress("DEPRECATION")
        val legacyHost = info.host
        if (legacyHost is Inet4Address && !legacyHost.isLoopbackAddress && !legacyHost.isLinkLocalAddress) {
            return legacyHost.hostAddress
        }
        return null
    }

    private fun publishLocked() {
        _peers.value = resolvedPeers.values.sortedWith(compareBy<LanSyncPeer>({ it.name }, { it.address }))
    }

    companion object {
        const val SERVICE_TYPE = "_missu-sync._tcp."
    }
}
