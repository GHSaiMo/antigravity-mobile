package com.antigravity.mobile.data.service

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.util.Log
import com.antigravity.mobile.data.model.PairingInfo
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancel
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Call
import okhttp3.Callback
import okhttp3.ConnectionPool
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import org.json.JSONObject
import java.io.IOException
import kotlin.coroutines.resumeWithException
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.URI
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

data class EndpointHealthStatus(
    val urlString: String,
    val isReachable: Boolean,
    val latencyMs: Long,
    val errorMessage: String? = null,
    val platform: String? = null,
    val gatewayId: String? = null
)

enum class GatewayRouteKind {
    LAN,
    TAILSCALE,
    CUSTOM,
    E2EE_RELAY,
    CLOUDFLARE_TUNNEL,
    PUBLIC_DIRECT
}

data class GatewayRouteDescriptor(
    val kind: GatewayRouteKind,
    val relayNodeId: String?,
    val hostDisplay: String,
    val isHttps: Boolean,
    val isE2eeActive: Boolean
) {
    val shortLabel: String
        get() = when (kind) {
            GatewayRouteKind.LAN -> "局域网直连".loc
            GatewayRouteKind.TAILSCALE -> "Tailscale 专网".loc
            GatewayRouteKind.CUSTOM -> "自定义节点".loc
            GatewayRouteKind.E2EE_RELAY -> {
                if (!relayNodeId.isNullOrBlank()) {
                    if (isE2eeActive) "E2EE 中继 (%s)".loc(relayNodeId) else "云中继 (%s)".loc(relayNodeId)
                } else {
                    if (isE2eeActive) "E2EE 中继".loc else "云中继".loc
                }
            }
            GatewayRouteKind.CLOUDFLARE_TUNNEL -> "Cloudflare 隧道".loc
            GatewayRouteKind.PUBLIC_DIRECT -> if (isHttps) "公网 HTTPS".loc else "公网直连".loc
        }

    val securityLabel: String
        get() = when {
            isE2eeActive -> "E2EE 端到端加密".loc
            kind == GatewayRouteKind.LAN -> if (isHttps) "局域网 TLS".loc else "局域网直连".loc
            kind == GatewayRouteKind.TAILSCALE -> "WireGuard 专网加密".loc
            isHttps -> "TLS 传输加密".loc
            else -> "明文直连".loc
        }
}

/**
 * Typed IOException thrown when cleartext HTTP traffic targets a public host.
 */
class CleartextPublicHostException(val host: String) : java.io.IOException(
    "公网地址 %s 不支持明文 HTTP，请开启 HTTPS / SSL 或改用局域网 / Tailscale".loc(host)
)

/**
 * Strict cleartext enforcement interceptor compliant with Security Audit M-1.
 * Ensures cleartext HTTP traffic is strictly limited to private LAN addresses
 * (RFC 1918, loopback, .local, IPv6 ULA/link-local) and Tailscale virtual tunnel
 * hosts (100.64.0.0/10, *.ts.net, fd7a:115c:a1e0::/48), matching iOS NetworkTransport.
 * Public domain/IP HTTP traffic is rejected immediately.
 */
class LanCleartextSecurityInterceptor : okhttp3.Interceptor {
    override fun intercept(chain: okhttp3.Interceptor.Chain): okhttp3.Response {
        val request = chain.request()
        val url = request.url
        if (!url.isHttps) {
            val host = url.host
            if (!ConnectionManager.isPrivateOrTailscaleHost(host)) {
                throw CleartextPublicHostException(host)
            }
        }
        return chain.proceed(request)
    }
}

class ConnectionManager(context: Context) {
    private val context: Context = context.applicationContext ?: context
    private val connectivityManager = this.context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager

    private val httpConnectionPool: ConnectionPool
        get() = SharedOkHttpClient.connectionPool

    private val probeDispatcher: okhttp3.Dispatcher
        get() = SharedOkHttpClient.probeDispatcher

    // Short timeout for LAN probes so off-network Wi-Fi failover stays snappy;
    // longer timeout for public HTTPS / cellular relay-pool discovery & cold TLS handshakes.
    // Uses a dedicated Dispatcher (while still sharing SharedOkHttpClient.connectionPool) so
    // RouteFailoverInterceptor probes can never starve or deadlock the main API Dispatcher.
    private val httpClient = SharedOkHttpClient.newBuilder()
        .dispatcher(probeDispatcher)
        .connectTimeout(ConnectionRoutePolicy.LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .readTimeout(ConnectionRoutePolicy.LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .writeTimeout(ConnectionRoutePolicy.LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .addInterceptor(CloudflareEdgeFallbackInterceptor(SharedOkHttpClient.connectionPool))
        .addInterceptor(LanCleartextSecurityInterceptor())
        .build()

    private val fastLanProbeClient = httpClient.newBuilder()
        .connectTimeout(650, TimeUnit.MILLISECONDS)
        .readTimeout(650, TimeUnit.MILLISECONDS)
        .writeTimeout(650, TimeUnit.MILLISECONDS)
        .build()

    private val vpnLanProbeClient = httpClient.newBuilder()
        .connectTimeout(ConnectionRoutePolicy.VPN_LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .readTimeout(ConnectionRoutePolicy.VPN_LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .writeTimeout(ConnectionRoutePolicy.VPN_LAN_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .build()

    private val publicProbeClient = httpClient.newBuilder()
        .connectTimeout(ConnectionRoutePolicy.PUBLIC_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .readTimeout(ConnectionRoutePolicy.PUBLIC_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .writeTimeout(ConnectionRoutePolicy.PUBLIC_PROBE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        .build()

    private val probeLock = Any()
    @Volatile private var inFlightProbe: CompletableDeferred<String?>? = null
    private val lanProbeLock = Any()
    @Volatile private var inFlightLanProbe: CompletableDeferred<Boolean>? = null
    @Volatile private var lastFailedLanProbeAtMs: Long = 0L
    @Volatile private var lastLanEndpointHealAtMs: Long = 0L
    @Volatile private var verifiedLanEndpointKey: String? = null
    private val verifiedLanEndpointKeys = ConcurrentHashMap.newKeySet<String>()
    private class InFlightMigration(
        val epoch: Long,
        val failedOrigin: String,
        val deferred: CompletableDeferred<String?>,
        @Volatile var job: kotlinx.coroutines.Job? = null
    )

    private val migrationScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val migrationLock = Any()
    @Volatile private var inFlightMigration: InFlightMigration? = null
    @Volatile private var lastFailedMigrationOrigin: String? = null
    @Volatile private var lastFailedMigrationAtMs: Long = 0L
    @Volatile private var lastFailedMigrationEpoch: Long = 0L
    internal var cloudMigrationResolver: (suspend (String, PreferencesManager) -> String?)? = null

    private val _endpointStatuses = MutableStateFlow<Map<String, EndpointHealthStatus>>(emptyMap())
    val endpointStatuses: StateFlow<Map<String, EndpointHealthStatus>> = _endpointStatuses.asStateFlow()

    private val _lastElectionReasons = MutableStateFlow<Map<String, RouteNonSelectionReason>>(emptyMap())
    val lastElectionReasons: StateFlow<Map<String, RouteNonSelectionReason>> = _lastElectionReasons.asStateFlow()

    private val _isProbing = MutableStateFlow(false)
    val isProbing: StateFlow<Boolean> = _isProbing.asStateFlow()

    private val _lastProbeTime = MutableStateFlow<Long?>(null)
    val lastProbeTime: StateFlow<Long?> = _lastProbeTime.asStateFlow()

    private var isMonitoring = false
    private var monitoringScope: CoroutineScope? = null
    private var ownsMonitoringScope = false
    private var monitoringPrefs: PreferencesManager? = null
    private val opportunisticLanLock = Any()
    private var opportunisticLanJob: kotlinx.coroutines.Job? = null
    @Volatile private var isAppForeground: Boolean = true
    @Volatile private var opportunisticLanConsecutiveMisses: Int = 0
    private var lastWasCellular: Boolean? = null
    private var lastWasWifi: Boolean? = null
    private var lastHasVpn: Boolean? = null
    private var lastVpnSignature: String = ""
    @Volatile private var cachedTunnelInterfaceActive: Boolean = false
    @Volatile private var cachedTunnelInterfaceSignature: String = ""
    private val activeVpnNetworks = ConcurrentHashMap.newKeySet<Network>()
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var vpnNetworkCallback: ConnectivityManager.NetworkCallback? = null
    private val routeChangeListeners = java.util.concurrent.CopyOnWriteArrayList<(String) -> Unit>()

    private val routeMemoryLock = Any()
    private val routeMemoryPrefs by lazy {
        context.applicationContext.getSharedPreferences("mgy_route_memory_v1", Context.MODE_PRIVATE)
    }
    private val transportFailureLock = Any()
    private var consecutiveTransportFailureOrigin: String? = null
    private var consecutiveTransportFailureEpoch: Long = 0L
    private var consecutiveTransportFailureCount: Int = 0
    private var lastTransportFailureAtMs: Long = 0L
    private var lastFailureFailoverAtMs: Long = 0L

    fun currentNetworkBucketKey(): String {
        return if (isDirectWifi) {
            if (isVpnActive) "wifi+vpn" else "wifi"
        } else {
            if (isVpnActive) "cellular+vpn" else "cellular"
        }
    }

    private fun networkMemoryKey(gatewayId: String?, bucket: String = currentNetworkBucketKey()): String {
        val gw = gatewayId?.trim()?.takeIf { it.isNotEmpty() }
            ?: GatewayProfileStore.sharedOrNull()?.activeProfile?.gatewayId?.trim()?.takeIf { it.isNotEmpty() }
            ?: "default"
        return "$gw|$bucket"
    }

    fun preferredEndpointForCurrentNetwork(gatewayId: String? = null): String? {
        val key = networkMemoryKey(gatewayId)
        return synchronized(routeMemoryLock) {
            routeMemoryPrefs.getString(key, null)?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        }
    }

    fun rememberPreferredEndpoint(urlString: String, gatewayId: String? = null) {
        val clean = urlString.trim().trimEnd('/')
        if (clean.isBlank()) return
        val key = networkMemoryKey(gatewayId)
        synchronized(routeMemoryLock) {
            if (routeMemoryPrefs.getString(key, null) == clean) return
            val all = routeMemoryPrefs.all
            val editor = routeMemoryPrefs.edit()
            if (all.size >= MAX_REMEMBERED_NETWORK_ENDPOINTS) {
                all.keys.sorted().firstOrNull { it != key }?.let { editor.remove(it) }
            }
            editor.putString(key, clean).apply()
        }
    }

    fun invalidatePreferredEndpointForCurrentNetwork(gatewayId: String? = null) {
        val key = networkMemoryKey(gatewayId)
        synchronized(routeMemoryLock) {
            if (routeMemoryPrefs.contains(key)) {
                routeMemoryPrefs.edit().remove(key).apply()
            }
        }
    }

    fun recordTransportSuccess(urlString: String?, reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch) {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) return
        val origin = normalizedEndpointKey(urlString) ?: return
        synchronized(transportFailureLock) {
            if (consecutiveTransportFailureOrigin == origin) {
                consecutiveTransportFailureCount = 0
                lastTransportFailureAtMs = 0L
            }
        }
        if (!_isProbing.value) {
            val clean = urlString?.trim()?.trimEnd('/') ?: return
            if (!isLanHost(extractHost(clean)) || canProbeLan) {
                rememberPreferredEndpoint(clean)
            }
        }
    }

    fun recordTransportFailure(
        urlString: String?,
        prefs: PreferencesManager,
        reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    ) {
        if (!prefs.isPaired() || prefs.isDemoMode || DemoGateway.isEnabled || !isConnectedToNetwork) return
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) return
        val origin = normalizedEndpointKey(urlString) ?: return
        val now = System.currentTimeMillis()
        var triggerFailover = false
        synchronized(transportFailureLock) {
            if (consecutiveTransportFailureEpoch != reqEpoch ||
                consecutiveTransportFailureOrigin != origin ||
                (now - lastTransportFailureAtMs) > CONSECUTIVE_FAILURE_WINDOW_MS
            ) {
                consecutiveTransportFailureEpoch = reqEpoch
                consecutiveTransportFailureOrigin = origin
                consecutiveTransportFailureCount = 1
            } else {
                consecutiveTransportFailureCount++
            }
            lastTransportFailureAtMs = now
            if (consecutiveTransportFailureCount >= CONSECUTIVE_FAILURE_THRESHOLD &&
                (now - lastFailureFailoverAtMs) >= FAILURE_FAILOVER_COOLDOWN_MS
            ) {
                consecutiveTransportFailureCount = 0
                lastFailureFailoverAtMs = now
                triggerFailover = true
            }
        }
        if (triggerFailover) {
            invalidatePreferredEndpointForCurrentNetwork()
            DiagnosticLogStore.record(
                tag = "Route",
                message = "Consecutive transport failures on ${extractHost(urlString ?: origin)}; triggering adaptive reprobe [${currentNetworkBucketKey()}]",
                level = "WARN"
            )
            val scope = monitoringScope ?: migrationScope
            scope.launch(Dispatchers.IO) {
                evictAllConnectionPools()
                try {
                    probeEndpoints(prefs, forceLanProbe = isDirectWifi, ignoreRememberedPreference = true)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Exception) {}
            }
        }
    }

    fun addOnRouteChangedListener(listener: (String) -> Unit) {
        if (!routeChangeListeners.contains(listener)) {
            routeChangeListeners.add(listener)
        }
    }

    fun removeOnRouteChangedListener(listener: (String) -> Unit) {
        routeChangeListeners.remove(listener)
    }

    internal fun routeChangeListenerCount(): Int = routeChangeListeners.size

    fun endpointStatus(urlString: String?): EndpointHealthStatus? {
        val target = normalizedEndpointKey(urlString) ?: return null
        val statuses = _endpointStatuses.value
        val direct = urlString?.let { statuses[it] } ?: statuses[target]
        if (direct != null) return direct
        return statuses.entries.firstOrNull { normalizedEndpointKey(it.key) == target }?.value
    }

    fun isEndpointHealthy(urlString: String?): Boolean? {
        return endpointStatus(urlString)?.isReachable
    }

    private fun evictAllConnectionPools() {
        SharedOkHttpClient.evictAll()
        ApiClient.defaultInstance?.evictConnectionPools()
    }

    fun notifyRouteChanged(newUrl: String) {
        val clean = newUrl.trim().trimEnd('/')
        evictAllConnectionPools()
        routeChangeListeners.forEach { it.invoke(clean) }
    }

    fun isVerifiedLanEndpoint(urlString: String?): Boolean {
        val target = normalizedEndpointKey(urlString) ?: return false
        if (verifiedLanEndpointKeys.contains(target)) return true
        return verifiedLanEndpointKey == target
    }

    private fun setVerifiedLanEndpoints(keys: Set<String>, primary: String? = null) {
        verifiedLanEndpointKeys.clear()
        verifiedLanEndpointKeys.addAll(keys)
        verifiedLanEndpointKey = when {
            primary != null && keys.contains(primary) -> primary
            else -> keys.sorted().firstOrNull()
        }
    }

    private fun addVerifiedLanEndpoint(key: String?) {
        val clean = normalizedEndpointKey(key) ?: return
        verifiedLanEndpointKeys.add(clean)
        verifiedLanEndpointKey = clean
    }

    private fun removeVerifiedLanEndpoint(key: String?) {
        val clean = normalizedEndpointKey(key) ?: return
        verifiedLanEndpointKeys.remove(clean)
        if (verifiedLanEndpointKey == clean) {
            verifiedLanEndpointKey = verifiedLanEndpointKeys.sorted().firstOrNull()
        }
    }

    fun clearVerifiedLanEndpoint() {
        verifiedLanEndpointKey = null
        verifiedLanEndpointKeys.clear()
    }

    /** Updates foreground visibility so opportunistic direct-Wi-Fi LAN re-probing runs strictly while in foreground. */
    fun setAppForeground(active: Boolean, prefs: PreferencesManager? = null) {
        if (prefs != null) {
            monitoringPrefs = prefs
        }
        val changed = (isAppForeground != active)
        isAppForeground = active
        if (active) {
            opportunisticLanConsecutiveMisses = 0
            synchronized(opportunisticLanLock) {
                if (changed || opportunisticLanJob?.isActive != true) {
                    startOpportunisticLanProbeLoopLocked()
                }
            }
        } else {
            synchronized(opportunisticLanLock) {
                opportunisticLanJob?.cancel()
                opportunisticLanJob = null
            }
        }
    }

    /** Clears recent LAN probe failure cooldown when returning to foreground so walking back onto home Wi-Fi or toggling VPN re-checks LAN immediately. */
    fun noteForegroundResume() {
        lastFailedLanProbeAtMs = 0L
        lastLanEndpointHealAtMs = 0L
        synchronized(transportFailureLock) {
            consecutiveTransportFailureOrigin = null
            consecutiveTransportFailureCount = 0
            lastTransportFailureAtMs = 0L
            lastFailureFailoverAtMs = 0L
        }
        opportunisticLanConsecutiveMisses = 0
    }

    /**
     * Re-scans active VPN networks and OS tunnel interfaces (e.g. Tailscale split-tunnel without
     * default route, per-app split tunneling, or kernel-mode `tailscale0`/`wg0`) on a background
     * thread and returns true if VPN presence or tunnel signature changed.
     */
    fun refreshVpnStateIfChanged(): Boolean {
        val (ifaceActive, ifaceSig) = detectActiveTunnelInterfaceState()
        cachedTunnelInterfaceActive = ifaceActive
        cachedTunnelInterfaceSignature = ifaceSig
        val vpnNow = computeIsVpnActive(includeCachedTunnelInterface = true)
        val combinedSig = buildString {
            if (activeVpnNetworks.isNotEmpty()) {
                append("vpnNet=")
                append(activeVpnNetworks.size)
            }
            if (ifaceSig.isNotEmpty()) {
                if (isNotEmpty()) append('|')
                append(ifaceSig)
            }
        }
        val prevActive = lastHasVpn
        val changed = (prevActive != null && prevActive != vpnNow) ||
            (lastVpnSignature.isNotEmpty() && lastVpnSignature != combinedSig) ||
            (lastVpnSignature.isEmpty() && combinedSig.isNotEmpty() && prevActive != null)
        lastHasVpn = vpnNow
        lastVpnSignature = combinedSig
        if (changed) {
            lastFailedLanProbeAtMs = 0L
            if (!isDirectWifi) {
                clearVerifiedLanEndpoint()
                if (!vpnNow) {
                    monitoringPrefs?.let { failoverActiveLanRouteIfNeeded(it) }
                }
            }
        }
        return changed
    }

    /** Resets cached endpoint health and detaches/cancels any in-flight probes or relay migrations when switching gateways. */
    fun resetForGatewaySwitch() {
        val oldProbe: CompletableDeferred<String?>?
        synchronized(probeLock) {
            oldProbe = inFlightProbe
            inFlightProbe = null
        }
        val oldLanProbe: CompletableDeferred<Boolean>?
        synchronized(lanProbeLock) {
            oldLanProbe = inFlightLanProbe
            inFlightLanProbe = null
        }
        val oldMigration: InFlightMigration?
        synchronized(migrationLock) {
            oldMigration = inFlightMigration
            inFlightMigration = null
            lastFailedMigrationOrigin = null
            lastFailedMigrationAtMs = 0L
            lastFailedMigrationEpoch = 0L
        }
        // Complete/cancel outside all locks so the Main Thread is never blocked on in-flight network I/O
        // and any OkHttp threads awaiting an old gateway's migration wake up immediately.
        oldProbe?.complete(null)
        oldLanProbe?.complete(false)
        oldMigration?.deferred?.complete(null)
        oldMigration?.job?.cancel()
        lastFailedLanProbeAtMs = 0L
        lastLanEndpointHealAtMs = 0L
        synchronized(transportFailureLock) {
            consecutiveTransportFailureOrigin = null
            consecutiveTransportFailureCount = 0
            lastTransportFailureAtMs = 0L
            lastFailureFailoverAtMs = 0L
        }
        opportunisticLanConsecutiveMisses = 0
        clearVerifiedLanEndpoint()
        _endpointStatuses.value = emptyMap()
        _lastElectionReasons.value = emptyMap()
        _lastProbeTime.value = null
        _isProbing.value = false
        if (isAppForeground) {
            synchronized(opportunisticLanLock) {
                startOpportunisticLanProbeLoopLocked()
            }
        }
    }

    private fun startOpportunisticLanProbeLoopLocked() {
        opportunisticLanJob?.cancel()
        val scope = monitoringScope
        val prefs = monitoringPrefs
        if (!isAppForeground || scope == null || prefs == null) {
            opportunisticLanJob = null
            return
        }
        opportunisticLanJob = scope.launch {
            while (isAppForeground) {
                val intervalMs = computeOpportunisticLanIntervalMs(opportunisticLanConsecutiveMisses)
                delay(intervalMs)
                if (!isAppForeground) break
                runOpportunisticLanProbeIfEligible(prefs)
            }
        }
    }

    /**
     * Lightweight periodic LAN `/healthz` re-check (90–120s) while staying in foreground on direct Wi-Fi
     * but currently routed via cloud/custom (e.g., host woke up or started `mgy` later without any
     * Wi-Fi path change).
     */
    private suspend fun runOpportunisticLanProbeIfEligible(prefs: PreferencesManager) {
        val lan = prefs.lanServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        if (lan != null && isSameEndpoint(prefs.gatewayBaseUrl, lan)) {
            opportunisticLanConsecutiveMisses = 0
            return
        }
        val eligible = isEligibleForOpportunisticLanProbe(
            isAppForeground = isAppForeground,
            isPaired = prefs.isPaired(),
            isDemoMode = prefs.isDemoMode || DemoGateway.isEnabled,
            isConnectedToNetwork = isConnectedToNetwork,
            isDirectWifi = isDirectWifi,
            isProbing = _isProbing.value,
            lanServerUrl = lan,
            activeServerUrl = prefs.gatewayBaseUrl
        )
        if (!eligible) return
        val switched = probeLanFastIfNeeded(prefs, force = false)
        if (switched || isSameEndpoint(prefs.gatewayBaseUrl, lan)) {
            opportunisticLanConsecutiveMisses = 0
            if (switched) {
                Log.i("ConnectionManager", "Opportunistic Wi-Fi LAN probe promoted $lan")
                DiagnosticLogStore.record(
                    "Route",
                    "Opportunistic Wi-Fi LAN probe promoted ${extractHost(lan.orEmpty())}"
                )
            }
        } else {
            opportunisticLanConsecutiveMisses = (opportunisticLanConsecutiveMisses + 1).coerceAtMost(2)
        }
    }

    private fun failoverActiveLanRouteIfNeeded(prefs: PreferencesManager) {
        if (!prefs.isPaired()) return
        val active = prefs.gatewayBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return
        if (!isLanHost(extractHost(active))) return
        val nonLanCustom = prefs.customServerUrl?.trim()?.trimEnd('/')?.takeIf {
            it.isNotBlank() && !isLanHost(extractHost(it))
        }
        val nonLanSlot = prefs.lanServerUrl?.trim()?.trimEnd('/')?.takeIf {
            it.isNotBlank() && !isLanHost(extractHost(it))
        }
        val nonLanCloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')?.takeIf {
            it.isNotBlank() && !isLanHost(extractHost(it))
        }
        val fallback = nonLanCustom ?: nonLanSlot ?: nonLanCloud ?: return
        if (!active.equals(fallback, ignoreCase = true)) {
            prefs.gatewayBaseUrl = fallback
            notifyRouteChanged(fallback)
        }
    }

    fun startMonitoring(
        prefs: PreferencesManager,
        scope: CoroutineScope? = null
    ) {
        if (isMonitoring) return
        val cm = connectivityManager ?: return
        val effectiveScope = scope ?: CoroutineScope(Dispatchers.IO + SupervisorJob())
        isMonitoring = true
        monitoringScope = effectiveScope
        ownsMonitoringScope = (scope == null)
        monitoringPrefs = prefs
        lastWasCellular = isCellular
        lastWasWifi = isWifi
        lastHasVpn = isVpnActive

        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
                val cellular = networkCapabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)
                val wifi = networkCapabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
                    networkCapabilities.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
                val vpn = networkCapabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN) || isVpnActive
                val hasInternet = networkCapabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                val now = System.currentTimeMillis()
                val wasDirectWifi = (lastWasWifi == true) && (lastWasCellular != true)
                val nowDirectWifi = wifi && !cellular
                val vpnChanged = lastHasVpn != vpn
                val transportChanged = (lastWasCellular != cellular) || (lastWasWifi != wifi) || vpnChanged
                val probeStale = (now - (_lastProbeTime.value ?: 0L)) > 6000L
                if (transportChanged) {
                    lastWasCellular = cellular
                    lastWasWifi = wifi
                    lastHasVpn = vpn
                    lastFailedLanProbeAtMs = 0L
                    opportunisticLanConsecutiveMisses = 0
                    evictAllConnectionPools()
                    if (!nowDirectWifi && (wasDirectWifi || vpnChanged || !vpn)) {
                        // Require fresh /healthz confirmation under the new non-Wi-Fi/VPN path
                        // so stale Wi-Fi LAN reachability never stalls cellular proxy/Clash users.
                        clearVerifiedLanEndpoint()
                        failoverActiveLanRouteIfNeeded(prefs)
                    }
                }
                if (hasInternet && (transportChanged || probeStale)) {
                    Log.d("ConnectionManager", "Network capabilities update: cellular=$cellular, wifi=$wifi, vpn=$vpn, transportChanged=$transportChanged, probing...")
                    effectiveScope.launch {
                        probeEndpoints(prefs)
                    }
                }
            }

            override fun onAvailable(network: Network) {
                val cellular = isCellular
                val wifi = isWifi
                val vpn = isVpnActive
                val nowDirectWifi = wifi && !cellular
                Log.d("ConnectionManager", "Network available: cellular=$cellular, wifi=$wifi, vpn=$vpn, probing...")
                lastWasCellular = cellular
                lastWasWifi = wifi
                lastHasVpn = vpn
                lastFailedLanProbeAtMs = 0L
                opportunisticLanConsecutiveMisses = 0
                evictAllConnectionPools()
                if (!nowDirectWifi) {
                    clearVerifiedLanEndpoint()
                    if (!vpn) {
                        failoverActiveLanRouteIfNeeded(prefs)
                    }
                }
                effectiveScope.launch {
                    probeEndpoints(prefs)
                }
            }

            override fun onLost(network: Network) {
                Log.d("ConnectionManager", "Network lost, waiting for new interface...")
                lastFailedLanProbeAtMs = 0L
                clearVerifiedLanEndpoint()
                evictAllConnectionPools()
                effectiveScope.launch {
                    delay(300)
                    probeEndpoints(prefs)
                }
            }
        }

        val vpnCallback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                val added = activeVpnNetworks.add(network)
                if (added) {
                    Log.d("ConnectionManager", "VPN network available (split-tunnel aware), probing...")
                    lastFailedLanProbeAtMs = 0L
                    opportunisticLanConsecutiveMisses = 0
                    evictAllConnectionPools()
                    if (!isDirectWifi) {
                        clearVerifiedLanEndpoint()
                    }
                    effectiveScope.launch {
                        refreshVpnStateIfChanged()
                        probeEndpoints(prefs)
                    }
                }
            }

            override fun onLost(network: Network) {
                val removed = activeVpnNetworks.remove(network)
                if (removed) {
                    Log.d("ConnectionManager", "VPN network lost, refreshing route...")
                    lastFailedLanProbeAtMs = 0L
                    opportunisticLanConsecutiveMisses = 0
                    evictAllConnectionPools()
                    effectiveScope.launch {
                        refreshVpnStateIfChanged()
                        if (!isDirectWifi && !isVpnActive) {
                            clearVerifiedLanEndpoint()
                            failoverActiveLanRouteIfNeeded(prefs)
                        }
                        probeEndpoints(prefs)
                    }
                }
            }
        }

        networkCallback = callback
        vpnNetworkCallback = vpnCallback
        try {
            cm.registerDefaultNetworkCallback(callback)
            Log.d("ConnectionManager", "Default network callback registered successfully")
        } catch (e: Exception) {
            Log.w("ConnectionManager", "Failed to register default network callback: ${e.message}")
        }
        try {
            val vpnRequest = NetworkRequest.Builder()
                .addTransportType(NetworkCapabilities.TRANSPORT_VPN)
                .removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            cm.registerNetworkCallback(vpnRequest, vpnCallback)
            Log.d("ConnectionManager", "Dedicated VPN network callback registered successfully")
        } catch (e: Exception) {
            Log.w("ConnectionManager", "Failed to register VPN network callback: ${e.message}")
        }

        effectiveScope.launch {
            refreshVpnStateIfChanged()
            if (isConnectedToNetwork) {
                probeEndpoints(prefs)
            }
        }
        synchronized(opportunisticLanLock) {
            startOpportunisticLanProbeLoopLocked()
        }
    }

    fun stopMonitoring() {
        synchronized(opportunisticLanLock) {
            opportunisticLanJob?.cancel()
            opportunisticLanJob = null
        }
        val oldProbe: CompletableDeferred<String?>?
        synchronized(probeLock) {
            oldProbe = inFlightProbe
            inFlightProbe = null
        }
        val oldLanProbe: CompletableDeferred<Boolean>?
        synchronized(lanProbeLock) {
            oldLanProbe = inFlightLanProbe
            inFlightLanProbe = null
        }
        val oldMigration: InFlightMigration?
        synchronized(migrationLock) {
            oldMigration = inFlightMigration
            inFlightMigration = null
        }
        oldProbe?.complete(null)
        oldLanProbe?.complete(false)
        oldMigration?.deferred?.complete(null)
        oldMigration?.job?.cancel()
        migrationScope.coroutineContext.cancelChildren()
        _isProbing.value = false
        val ownedScope = if (ownsMonitoringScope) monitoringScope else null
        monitoringScope = null
        ownsMonitoringScope = false
        monitoringPrefs = null
        ownedScope?.cancel()
        if (!isMonitoring) return
        networkCallback?.let {
            try {
                connectivityManager?.unregisterNetworkCallback(it)
            } catch (_: Exception) {}
        }
        vpnNetworkCallback?.let {
            try {
                connectivityManager?.unregisterNetworkCallback(it)
            } catch (_: Exception) {}
        }
        activeVpnNetworks.clear()
        networkCallback = null
        vpnNetworkCallback = null
        isMonitoring = false
    }

    internal fun hasActiveMigrationJobsForTest(): Boolean {
        val job = migrationScope.coroutineContext[kotlinx.coroutines.Job] ?: return false
        return job.children.any { it.isActive }
    }

    val isCellular: Boolean
        get() {
            val net = connectivityManager?.activeNetwork ?: return false
            val caps = connectivityManager.getNetworkCapabilities(net) ?: return false
            return caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)
        }

    val isWifi: Boolean
        get() {
            val net = connectivityManager?.activeNetwork ?: return false
            val caps = connectivityManager.getNetworkCapabilities(net) ?: return false
            return caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
        }

    private fun computeIsVpnActive(includeCachedTunnelInterface: Boolean): Boolean {
        if (activeVpnNetworks.isNotEmpty()) return true
        val cm = connectivityManager
        if (cm != null) {
            val activeNet = cm.activeNetwork
            if (activeNet != null &&
                cm.getNetworkCapabilities(activeNet)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
            ) {
                return true
            }
            @Suppress("DEPRECATION")
            val allNets = try {
                cm.allNetworks
            } catch (_: Exception) {
                emptyArray()
            }
            for (net in allNets) {
                val caps = try {
                    cm.getNetworkCapabilities(net)
                } catch (_: Exception) {
                    null
                }
                if (caps?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true) {
                    return true
                }
            }
        }
        return includeCachedTunnelInterface && cachedTunnelInterfaceActive
    }

    val isVpnActive: Boolean
        get() = computeIsVpnActive(includeCachedTunnelInterface = true)

    /** True when on direct Wi-Fi / Ethernet without cellular transport (optimistic LAN probing allowed). */
    val isDirectWifi: Boolean
        get() = isWifi && !isCellular

    /** True when LAN-only endpoints may be probed (direct Wi-Fi or active VPN tunnel such as Tailscale Subnet Router). */
    val canProbeLan: Boolean
        get() = isDirectWifi || isVpnActive

    /** True on plain cellular without an active VPN tunnel, where RFC1918 LAN addresses must be skipped. */
    val strictlyAvoidLan: Boolean
        get() = !isDirectWifi && !isVpnActive

    val isConnectedToNetwork: Boolean
        get() {
            val net = connectivityManager?.activeNetwork ?: return false
            val caps = connectivityManager.getNetworkCapabilities(net) ?: return false
            return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        }

    fun describeEndpoint(
        urlString: String,
        cellular: Boolean = isCellular,
        prefs: PreferencesManager? = null
    ): String {
        if (urlString.isBlank()) return if (cellular) "蜂窝网络".loc else "Wi-Fi"
        val route = classifyRoute(
            urlString = urlString,
            lanUrl = prefs?.lanServerUrl,
            customUrl = prefs?.customServerUrl,
            isE2eeReady = prefs?.let { E2eeCrypto.isReady(it) } ?: false
        )
        if (route.kind == GatewayRouteKind.LAN) {
            return if (cellular) "蜂窝网络 (VPN 局域网)".loc else "Wi-Fi 局域网直连".loc
        }
        return if (cellular) {
            "蜂窝网络 (%s)".loc(route.shortLabel)
        } else {
            "Wi-Fi (%s)".loc(route.shortLabel)
        }
    }

    suspend fun testSingleEndpoint(
        urlString: String,
        overrideClient: OkHttpClient? = null,
        expectedGatewayId: String? = null,
        excludingProfileId: String? = null
    ): EndpointHealthStatus = withContext(Dispatchers.IO) {
        val clean = urlString.trim().trimEnd('/')
        if (clean.isBlank()) {
            return@withContext EndpointHealthStatus(
                urlString = urlString,
                isReachable = false,
                latencyMs = 0,
                errorMessage = "无效地址".loc
            )
        }
        val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
        val targetUrl = "$normalized/healthz"

        val targetClient = overrideClient ?: if (isLanHost(extractHost(clean))) httpClient else publicProbeClient
        val start = System.currentTimeMillis()
        try {
            val req = Request.Builder().url(targetUrl).build()
            targetClient.newCall(req).awaitProbeResponse().use { resp ->
                val took = System.currentTimeMillis() - start
                if (resp.isSuccessful) {
                    E2eeCrypto.observeServerCapabilities(resp, resp.request.url.host)
                    val body = resp.body?.string() ?: ""
                    var platform: String? = null
                    var gatewayId: String? = null
                    try {
                        val jsonObj = JsonConfig.instance.parseToJsonElement(body).jsonObject
                        platform = jsonObj["platform"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
                            ?: jsonObj["os"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
                        gatewayId = jsonObj["gateway_id"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
                            ?: jsonObj["e2ee_pub"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let {
                                com.antigravity.mobile.data.model.GatewayProfileUtils.deriveGatewayId(it)
                            }
                    } catch (_: Exception) {}
                    val expected = expectedGatewayId?.trim()?.takeIf { it.isNotEmpty() }
                    val mismatchWithExpected = (expected != null && !gatewayId.isNullOrBlank() && gatewayId != expected)
                    val ownerCheckProfileId = excludingProfileId?.trim()?.takeIf { it.isNotEmpty() }
                        ?: com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
                    val ownedByOther = (expected == null && !gatewayId.isNullOrBlank() &&
                        com.antigravity.mobile.data.model.GatewayRuntimeState.isGatewayIdOwnedByOtherProfile(
                            gatewayId,
                            excludingProfileId = ownerCheckProfileId
                        ))
                    if (mismatchWithExpected || ownedByOther) {
                        return@use EndpointHealthStatus(
                            urlString = urlString,
                            isReachable = false,
                            latencyMs = took,
                            errorMessage = "网关身份不匹配".loc,
                            platform = platform,
                            gatewayId = gatewayId
                        )
                    }
                    EndpointHealthStatus(
                        urlString = urlString,
                        isReachable = true,
                        latencyMs = took,
                        errorMessage = null,
                        platform = platform,
                        gatewayId = gatewayId
                    )
                } else {
                    val errMsg = if (CloudflareAccessAuth.isCloudflareAccessRejection(resp)) {
                        "Cloudflare Access 鉴权失败".loc
                    } else {
                        "HTTP ${resp.code}"
                    }
                    EndpointHealthStatus(
                        urlString = urlString,
                        isReachable = false,
                        latencyMs = took,
                        errorMessage = errMsg
                    )
                }
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            val took = System.currentTimeMillis() - start
            EndpointHealthStatus(
                urlString = urlString,
                isReachable = false,
                latencyMs = took,
                errorMessage = e.message ?: "连接超时".loc
            )
        }
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    private suspend fun Call.awaitProbeResponse(): Response = suspendCancellableCoroutine { cont ->
        cont.invokeOnCancellation {
            try {
                cancel()
            } catch (_: Throwable) {}
        }
        enqueue(object : Callback {
            override fun onResponse(call: Call, response: Response) {
                if (cont.isCancelled) {
                    response.close()
                } else {
                    cont.resume(response) { response.close() }
                }
            }

            override fun onFailure(call: Call, e: IOException) {
                if (!cont.isCancelled) {
                    cont.resumeWithException(e)
                }
            }
        })
    }

    /**
     * Discovers an active peer VPS relay node during initial pairing (before E2EE device keys
     * are persisted) when the QR code's relay host returns HTTP 502/503 (`gateway_offline`)
     * or fails transport.
     */
    suspend fun discoverPeerRelayForPairing(
        failedUrl: String,
        expectedGatewayId: String? = null
    ): String? = withContext(Dispatchers.IO) {
        RelayPoolResolver.discoverPeerRelayForPairing(
            failedUrl = failedUrl,
            httpClient = publicProbeClient,
            probeEndpoint = { cand ->
                testSingleEndpoint(cand, overrideClient = publicProbeClient, expectedGatewayId = expectedGatewayId)
            }
        )
    }

    /**
     * Synchronous single-flight relay migration for OkHttp interceptors when an active cloud/relay
     * endpoint fails with HTTP 502/503 (`gateway_offline`) or a network error.
     * Deduplicates concurrent failures so only one coroutine queries `/api/relay/pool` and probes peers.
     *
     * CRITICAL: Never holds [migrationLock] across blocking I/O (`runBlocking` / HTTP calls) so
     * [resetForGatewaySwitch] on the Main Thread is guaranteed O(1) non-blocking and cancels stale
     * migrations immediately when the user switches hosts.
     */
    fun migrateUnreachableCloudBlocking(
        prefs: PreferencesManager,
        failedOrigin: String,
        reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    ): String? {
        val cleanFailed = failedOrigin.trim().trimEnd('/').lowercase()
        if (cleanFailed.isEmpty()) return null
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) return null
        val customResolver = cloudMigrationResolver
        if (customResolver == null && !E2eeCrypto.isReady(prefs)) return null

        var existingDeferred: CompletableDeferred<String?>? = null
        var ownedMigration: InFlightMigration? = null
        var staleToCancel: InFlightMigration? = null
        var fastPathResult: String? = null

        synchronized(migrationLock) {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) {
                return null
            }
            // Fast path: another thread already migrated the SAME gateway epoch away from cleanFailed.
            val currentCloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')
            if (!currentCloud.isNullOrBlank() &&
                !currentCloud.equals(cleanFailed, ignoreCase = true) &&
                !isLanHost(extractHost(currentCloud))
            ) {
                val curActive = prefs.gatewayBaseUrl?.trim()?.trimEnd('/')
                if (curActive.isNullOrBlank() || curActive.equals(cleanFailed, ignoreCase = true)) {
                    prefs.gatewayBaseUrl = currentCloud
                }
                fastPathResult = currentCloud
            } else {
                val now = System.currentTimeMillis()
                if (lastFailedMigrationEpoch == reqEpoch &&
                    lastFailedMigrationOrigin == cleanFailed &&
                    (now - lastFailedMigrationAtMs) < 10_000L
                ) {
                    return null
                }
                val current = inFlightMigration
                if (current != null &&
                    !current.deferred.isCompleted &&
                    current.epoch == reqEpoch &&
                    current.failedOrigin == cleanFailed
                ) {
                    existingDeferred = current.deferred
                } else {
                    if (current != null && current.epoch != reqEpoch) {
                        staleToCancel = current
                    }
                    val created = InFlightMigration(
                        epoch = reqEpoch,
                        failedOrigin = cleanFailed,
                        deferred = CompletableDeferred()
                    )
                    inFlightMigration = created
                    ownedMigration = created
                }
            }
        }

        staleToCancel?.deferred?.complete(null)
        staleToCancel?.job?.cancel()

        if (fastPathResult != null) {
            return if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) fastPathResult else null
        }

        val toAwait: CompletableDeferred<String?> = if (existingDeferred != null) {
            existingDeferred!!
        } else {
            val migration = ownedMigration!!
            val job = migrationScope.launch {
                var resultUrl: String? = null
                try {
                    val migratedUrl = if (customResolver != null) {
                        customResolver.invoke(cleanFailed, prefs)
                    } else {
                        RelayPoolResolver.resolveReachableCloudUrl(
                            currentCloudUrl = cleanFailed,
                            prefs = prefs,
                            connectionManager = this@ConnectionManager,
                            httpClient = publicProbeClient
                        )
                    }
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) {
                        resultUrl = null
                    } else if (!migratedUrl.isNullOrBlank() && !migratedUrl.equals(cleanFailed, ignoreCase = true)) {
                        val cleanMigrated = migratedUrl.trim().trimEnd('/')
                        var applied = false
                        var oldBase: String? = null
                        synchronized(migrationLock) {
                            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                                lastFailedMigrationOrigin = null
                                lastFailedMigrationAtMs = 0L
                                lastFailedMigrationEpoch = 0L
                                oldBase = prefs.gatewayBaseUrl
                                prefs.primaryCloudUrl = cleanMigrated
                                if (extractHost(cleanMigrated).startsWith("r-")) {
                                    prefs.relayServerUrl = cleanMigrated
                                }
                                prefs.gatewayBaseUrl = cleanMigrated
                                applied = true
                            }
                        }
                        if (applied && com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                            Log.i("ConnectionManager", "Migrated cloud relay from $cleanFailed to $cleanMigrated")
                            if (!oldBase.equals(cleanMigrated, ignoreCase = true)) {
                                notifyRouteChanged(cleanMigrated)
                            }
                            resultUrl = cleanMigrated
                        }
                    } else {
                        synchronized(migrationLock) {
                            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                                lastFailedMigrationOrigin = cleanFailed
                                lastFailedMigrationAtMs = System.currentTimeMillis()
                                lastFailedMigrationEpoch = reqEpoch
                            }
                        }
                    }
                } catch (_: CancellationException) {
                    resultUrl = null
                } catch (e: Exception) {
                    Log.w("ConnectionManager", "Blocking relay migration failed for $cleanFailed: ${e.message}")
                    synchronized(migrationLock) {
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                            lastFailedMigrationOrigin = cleanFailed
                            lastFailedMigrationAtMs = System.currentTimeMillis()
                            lastFailedMigrationEpoch = reqEpoch
                        }
                    }
                    resultUrl = null
                } finally {
                    synchronized(migrationLock) {
                        if (inFlightMigration === migration) {
                            inFlightMigration = null
                        }
                    }
                    migration.deferred.complete(resultUrl)
                }
            }
            migration.job = job
            val stillCurrent = synchronized(migrationLock) {
                inFlightMigration === migration &&
                    com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch
            }
            if (!stillCurrent) {
                job.cancel()
                migration.deferred.complete(null)
                return null
            }
            migration.deferred
        }

        val resolved = try {
            runBlocking(Dispatchers.IO) {
                kotlinx.coroutines.withTimeoutOrNull(15_000L) {
                    toAwait.await()
                }
            }
        } catch (_: Exception) {
            null
        }
        return if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) resolved else null
    }

    /**
     * Synchronous fast LAN fallback for OkHttp interceptors when a public cloud/tunnel endpoint
     * returns HTTP 502/503/530 on direct Wi-Fi. Returns the reachable LAN base URL if elected, or null.
     */
    fun probeLanFastBlocking(
        prefs: PreferencesManager,
        reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch,
        force: Boolean = true
    ): String? {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) return null
        if (!prefs.isPaired() || !isDirectWifi) return null
        val lan = prefs.lanServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return null
        if (!isLanHost(extractHost(lan))) return null
        return try {
            val switched = runBlocking(Dispatchers.IO) {
                probeLanFastIfNeeded(prefs, force = force)
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) {
                null
            } else if (switched || isSameEndpoint(prefs.gatewayBaseUrl, lan)) {
                lan
            } else {
                null
            }
        } catch (_: Exception) {
            null
        }
    }

    /**
     * Called when an authenticated response from the active gateway advertises a refreshed LAN URL
     * (e.g. via `X-Antigravity-Lan-URL`). Clears LAN failure cooldown and promotes to LAN on Wi-Fi
     * once `/healthz` + `gateway_id` verifies reachability.
     */
    fun noteLanUrlHealedAndPromoteIfEligible(prefs: PreferencesManager) {
        lastFailedLanProbeAtMs = 0L
        lastLanEndpointHealAtMs = 0L
        synchronized(transportFailureLock) {
            consecutiveTransportFailureOrigin = null
            consecutiveTransportFailureCount = 0
            lastTransportFailureAtMs = 0L
            lastFailureFailoverAtMs = 0L
        }
        opportunisticLanConsecutiveMisses = 0
        if (!isAppForeground || !isDirectWifi || _isProbing.value) return
        val scope = monitoringScope ?: return
        scope.launch {
            probeLanFastIfNeeded(prefs, force = true)
        }
    }

    /**
     * Ultra-fast LAN-only pre-probe on direct Wi-Fi when the active gateway is not yet LAN.
     * Intentionally skipped on cellular+VPN so ordinary proxy VPNs (Clash/v2rayNG) never stall foreground resume;
     * cellular+VPN LAN promotion happens asynchronously via `probeEndpoints()`.
     * Returns true if LAN answered HTTP 200 and `gatewayBaseUrl` switched to LAN.
     */
    suspend fun probeLanFastIfNeeded(prefs: PreferencesManager, force: Boolean = false): Boolean {
        if (!prefs.isPaired() || prefs.isDemoMode || DemoGateway.isEnabled) return false
        if (!isDirectWifi) return false
        val lan = prefs.lanServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return false
        if (isSameEndpoint(prefs.gatewayBaseUrl, lan)) return false
        val now = System.currentTimeMillis()
        if (!force && lastFailedLanProbeAtMs > 0L && (now - lastFailedLanProbeAtMs) < 30_000L) {
            return false
        }

        val existing: CompletableDeferred<Boolean>?
        val owned: CompletableDeferred<Boolean>?
        synchronized(lanProbeLock) {
            val current = inFlightLanProbe
            if (current != null && !current.isCompleted) {
                existing = current
                owned = null
            } else {
                val created = CompletableDeferred<Boolean>()
                inFlightLanProbe = created
                existing = null
                owned = created
            }
        }
        if (existing != null) {
            return existing.await()
        }
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val expectedGwId = GatewayProfileStore.sharedOrNull()?.activeProfile?.gatewayId
        val deferred = owned!!
        return try {
            val status = testSingleEndpoint(
                urlString = lan,
                overrideClient = fastLanProbeClient,
                expectedGatewayId = expectedGwId
            )
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                deferred.complete(false)
                return false
            }
            _endpointStatuses.value = _endpointStatuses.value + (status.urlString to status)
            val switched = if (status.isReachable) {
                lastFailedLanProbeAtMs = 0L
                if (isLanHost(extractHost(lan))) {
                    addVerifiedLanEndpoint(lan)
                }
                _lastProbeTime.value = System.currentTimeMillis()
                status.platform?.takeIf { it.isNotBlank() }?.let { prefs.gatewayPlatform = it }
                if (!prefs.deviceToken.isNullOrBlank() && !E2eeCrypto.isReady(prefs)) {
                    (monitoringScope ?: migrationScope).launch(Dispatchers.IO) {
                        E2eeCrypto.silentUpgradeIfNeeded(lan, prefs, httpClient, connectionManager = this@ConnectionManager)
                    }
                }
                val customUrl = prefs.customServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
                val customIsPrivateDirect = customUrl != null && isPrivateOrTailscaleHost(extractHost(customUrl))
                val activeStatus = endpointStatus(prefs.gatewayBaseUrl)
                if (ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                        activeKey = prefs.gatewayBaseUrl,
                        customKey = customUrl,
                        customIsPrivateDirect = customIsPrivateDirect,
                        activeReachableLatencyMs = activeStatus?.takeIf { it.isReachable }?.latencyMs,
                        lanLatencyMs = status.latencyMs
                    )
                ) {
                    false
                } else {
                    val oldBase = prefs.gatewayBaseUrl
                    prefs.gatewayBaseUrl = lan
                    val changed = !isSameEndpoint(oldBase, lan)
                    if (changed) {
                        notifyRouteChanged(lan)
                    }
                    changed
                }
            } else {
                lastFailedLanProbeAtMs = System.currentTimeMillis()
                removeVerifiedLanEndpoint(lan)
                false
            }
            deferred.complete(switched)
            switched
        } catch (ce: CancellationException) {
            deferred.complete(false)
            throw ce
        } catch (t: Throwable) {
            deferred.complete(false)
            false
        } finally {
            synchronized(lanProbeLock) {
                if (inFlightLanProbe === deferred) {
                    inFlightLanProbe = null
                }
            }
        }
    }

    private sealed class ProbeEvent {
        data class Status(val status: EndpointHealthStatus) : ProbeEvent()
        data object GraceTimeout : ProbeEvent()
    }

    suspend fun probeEndpoints(
        prefs: PreferencesManager,
        forceLanProbe: Boolean = false,
        ignoreRememberedPreference: Boolean = false
    ): String? {
        if (prefs.isDemoMode || DemoGateway.isEnabled) {
            val demoUrl = DemoGateway.BASE_URL
            val key = normalizedEndpointKey(demoUrl)
            if (key != null) {
                _endpointStatuses.value = mapOf(
                    key to EndpointHealthStatus(
                        urlString = demoUrl,
                        isReachable = true,
                        latencyMs = 1L,
                        platform = "macos"
                    )
                )
            }
            _lastElectionReasons.value = emptyMap()
            _lastProbeTime.value = System.currentTimeMillis()
            return demoUrl
        }
        val forceFresh = forceLanProbe || ignoreRememberedPreference
        if (forceFresh) {
            lastFailedLanProbeAtMs = 0L
        }
        val existing: CompletableDeferred<String?>?
        val owned: CompletableDeferred<String?>?
        synchronized(probeLock) {
            val current = inFlightProbe
            if (!forceFresh && current != null && !current.isCompleted) {
                existing = current
                owned = null
            } else {
                val created = CompletableDeferred<String?>()
                inFlightProbe = created
                existing = null
                owned = created
            }
        }
        if (existing != null) {
            return existing.await()
        }
        val deferred = owned!!
        return try {
            val result = performProbeEndpoints(
                prefs = prefs,
                forceLanProbe = forceLanProbe,
                ignoreRememberedPreference = ignoreRememberedPreference
            )
            deferred.complete(result)
            result
        } catch (t: Throwable) {
            deferred.complete(prefs.gatewayBaseUrl)
            throw t
        } finally {
            synchronized(probeLock) {
                if (inFlightProbe === deferred) {
                    inFlightProbe = null
                }
            }
        }
    }

    private suspend fun performProbeEndpoints(
        prefs: PreferencesManager,
        forceLanProbe: Boolean = false,
        ignoreRememberedPreference: Boolean = false
    ): String? = withContext(Dispatchers.IO) {
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val expectedGwId = GatewayProfileStore.sharedOrNull()?.activeProfile?.gatewayId
        // Refresh OS tunnel interfaces synchronously on IO before building candidate set so newly toggled
        // split-tunnel Tailscale/WireGuard tunnels are recognized immediately.
        refreshVpnStateIfChanged()
        if (ignoreRememberedPreference) {
            invalidatePreferredEndpointForCurrentNetwork(expectedGwId)
        }
        val isDirectWifiNow = isDirectWifi
        val isVpnCellularNow = !isDirectWifiNow && isVpnActive
        val nowMs = System.currentTimeMillis()
        val lanInVpnCooldown = isVpnCellularNow &&
            !forceLanProbe &&
            lastFailedLanProbeAtMs > 0L &&
            (nowMs - lastFailedLanProbeAtMs) < VPN_LAN_FAILURE_COOLDOWN_MS
        val canProbeLanOnlyHost = isDirectWifiNow || (isVpnCellularNow && !lanInVpnCooldown) || forceLanProbe

        // 三态智能路由候选集：
        // - Wi-Fi 直连：并发探活私网直连（局域网 + 私网/Tailscale 自定义按延迟择优）-> 公网自定义 -> 云端中继
        // - 蜂窝 + VPN（如 Tailscale 子网路由 / WireGuard）或用户显式手动测速：并发探活私网直连（2.5s 超时 + 60s 失败冷却 + gateway_id 校验）按延迟择优 -> 公网自定义 -> 云端中继
        // - 纯蜂窝（无 VPN）：跳过 RFC1918 LAN-only，但仍允许任意栏位里的 Tailscale (100.64/10) 或公网地址
        val endpointsToTest = mutableListOf<String>()
        val seenKeys = HashSet<String>()
        fun addCandidateIfAllowed(raw: String?) {
            val ep = raw?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return
            val key = normalizedEndpointKey(ep) ?: return
            val isLanOnly = isLanHost(extractHost(ep))
            if (isLanOnly && !canProbeLanOnlyHost) return
            if (seenKeys.add(key)) {
                endpointsToTest.add(ep)
            }
        }

        var lan = prefs.lanServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        val custom = prefs.customServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        val cloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }

        addCandidateIfAllowed(lan)
        var cleanLan = lan?.takeIf { ep ->
            val key = normalizedEndpointKey(ep)
            key != null && seenKeys.contains(key)
        }
        addCandidateIfAllowed(custom)
        val cleanCustom = custom?.takeIf { ep ->
            val key = normalizedEndpointKey(ep)
            key != null && seenKeys.contains(key)
        }
        val customIsPrivateDirect = custom != null && isPrivateOrTailscaleHost(extractHost(custom))
        addCandidateIfAllowed(cloud)
        if (endpointsToTest.isEmpty() && !prefs.gatewayBaseUrl.isNullOrBlank()) {
            addCandidateIfAllowed(prefs.gatewayBaseUrl)
        }

        if (endpointsToTest.isEmpty()) return@withContext null

        val directPeerKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey = normalizedEndpointKey(cleanLan),
            customKey = normalizedEndpointKey(cleanCustom)?.takeIf { it != normalizedEndpointKey(cleanLan) },
            customIsPrivateDirect = customIsPrivateDirect
        )
        val peerGraceMs = if (forceLanProbe) {
            ConnectionRoutePolicy.DUAL_DIRECT_MANUAL_GRACE_MS
        } else {
            ConnectionRoutePolicy.DUAL_DIRECT_PEER_GRACE_MS
        }

        _isProbing.value = true
        try {
            val distinctEndpoints = endpointsToTest.distinct()
            val results = mutableListOf<EndpointHealthStatus>()
            val completedKeys = HashSet<String>()
            val reachableKeys = HashSet<String>()
            coroutineScope {
                val channel = kotlinx.coroutines.channels.Channel<ProbeEvent>(distinctEndpoints.size + 1)
                val jobs = mutableListOf<kotlinx.coroutines.Job>()
                for (url in distinctEndpoints) {
                    val override = if (!isDirectWifiNow && isLanHost(extractHost(url))) vpnLanProbeClient else null
                    jobs += launch {
                        val st = testSingleEndpoint(
                            urlString = url,
                            overrideClient = override,
                            expectedGatewayId = expectedGwId
                        )
                        channel.trySend(ProbeEvent.Status(st))
                    }
                }
                var receivedStatuses = 0
                var hasStartedGraceTimer = false
                while (receivedStatuses < distinctEndpoints.size) {
                    when (val event = channel.receive()) {
                        is ProbeEvent.GraceTimeout -> {
                            jobs.forEach { it.cancel() }
                            break
                        }
                        is ProbeEvent.Status -> {
                            val status = event.status
                            results.add(status)
                            receivedStatuses++
                            normalizedEndpointKey(status.urlString)?.let { key ->
                                completedKeys.add(key)
                                if (status.isReachable) {
                                    reachableKeys.add(key)
                                }
                            }
                            when (
                                ConnectionRoutePolicy.probeLoopAction(
                                    directPeerKeys = directPeerKeys,
                                    completedKeys = completedKeys,
                                    reachableKeys = reachableKeys,
                                    hasStartedGraceTimer = hasStartedGraceTimer
                                )
                            ) {
                                ProbeLoopAction.STOP_AND_ELECT -> {
                                    jobs.forEach { it.cancel() }
                                    break
                                }
                                ProbeLoopAction.START_DIRECT_PEER_GRACE_TIMER -> {
                                    hasStartedGraceTimer = true
                                    jobs += launch {
                                        delay(peerGraceMs)
                                        channel.trySend(ProbeEvent.GraceTimeout)
                                    }
                                }
                                ProbeLoopAction.CONTINUE_WAITING -> Unit
                            }
                        }
                    }
                }
                jobs.forEach { it.cancel() }
                channel.close()
            }

            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                return@withContext null
            }

            val lanOnlyResults = results.filter { isLanHost(extractHost(it.urlString)) }
            if (lanOnlyResults.isNotEmpty()) {
                val reachableLanResults = lanOnlyResults.filter { it.isReachable }
                val verifiedKeys = reachableLanResults.mapNotNull { normalizedEndpointKey(it.urlString) }.toSet()
                if (verifiedKeys.isNotEmpty()) {
                    lastFailedLanProbeAtMs = 0L
                    val fastestKey = reachableLanResults.minByOrNull { it.latencyMs }?.let { normalizedEndpointKey(it.urlString) }
                    setVerifiedLanEndpoints(verifiedKeys, primary = fastestKey)
                } else {
                    lastFailedLanProbeAtMs = System.currentTimeMillis()
                    clearVerifiedLanEndpoint()
                }
            }

            val nextStatuses = _endpointStatuses.value.toMutableMap()
            for (ep in distinctEndpoints) {
                val epKey = normalizedEndpointKey(ep) ?: continue
                if (epKey !in completedKeys) {
                    val staleKeys = nextStatuses.keys.filter { normalizedEndpointKey(it) == epKey }
                    staleKeys.forEach { nextStatuses.remove(it) }
                }
            }
            for (res in results) {
                nextStatuses[res.urlString] = res
            }
            _endpointStatuses.value = nextStatuses
            _lastProbeTime.value = System.currentTimeMillis()

            val reachable = results.filter { it.isReachable }.toMutableList()

            // Extract and update gateway platform from reachable endpoints
            reachable.firstOrNull { !it.platform.isNullOrBlank() }?.platform?.let { plat ->
                prefs.gatewayPlatform = plat
            }

            // Silent legacy-to-E2EE key negotiation for pre-1.2.5 paired devices (zero user interaction)
            if (!prefs.deviceToken.isNullOrBlank() && !E2eeCrypto.isReady(prefs) && reachable.isNotEmpty()) {
                val reachableBase = reachable.first().urlString
                val upgradeClient = if (isLanHost(extractHost(reachableBase))) httpClient else publicProbeClient
                E2eeCrypto.silentUpgradeIfNeeded(reachableBase, prefs, upgradeClient, connectionManager = this@ConnectionManager)
            }

            // Stateless multi-VPS pool auto-discovery when all known endpoints are unreachable
            val seedCloudUrl = prefs.primaryCloudUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() && !isPrivateOrTailscaleHost(extractHost(it)) }
                ?: prefs.gatewayBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() && !isPrivateOrTailscaleHost(extractHost(it)) }
            if (reachable.isEmpty() && E2eeCrypto.isReady(prefs) && !seedCloudUrl.isNullOrBlank()) {
                val migratedUrl = RelayPoolResolver.resolveReachableCloudUrl(
                    currentCloudUrl = seedCloudUrl,
                    prefs = prefs,
                    connectionManager = this@ConnectionManager,
                    httpClient = publicProbeClient
                )
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                    return@withContext null
                }
                if (!migratedUrl.isNullOrBlank()) {
                    val cleanMigrated = migratedUrl.trim().trimEnd('/')
                    val oldBase = prefs.gatewayBaseUrl
                    prefs.primaryCloudUrl = cleanMigrated
                    if (extractHost(cleanMigrated).startsWith("r-")) {
                        prefs.relayServerUrl = cleanMigrated
                    }
                    prefs.gatewayBaseUrl = cleanMigrated
                    _endpointStatuses.value = _endpointStatuses.value + (
                        cleanMigrated to EndpointHealthStatus(
                            urlString = cleanMigrated,
                            isReachable = true,
                            latencyMs = 0L
                        )
                    )
                    if (!oldBase.equals(cleanMigrated, ignoreCase = true)) {
                        notifyRouteChanged(cleanMigrated)
                    }
                    return@withContext cleanMigrated
                }
            }

            // Self-heal: discover missing primaryCloudUrl or stale/mismatched lanServerUrl from /api/v1/auth/endpoints
            // on any reachable authenticated gateway (wrapping E2EE relay requests transparently).
            // Respects `prefs.lanServerUrlPinned` and Tailscale hosts so manual Subnet Router / Tailscale LAN entries
            // are never silently overwritten.
            val mismatchErr = "网关身份不匹配".loc
            val lanProbeResult = cleanLan?.let { target ->
                results.firstOrNull { isSameEndpoint(it.urlString, target) }
            }
            val lanProbeCompletedAndFailed = (lanProbeResult != null && !lanProbeResult.isReachable)
            val lanIdentityMismatch = (lanProbeResult?.errorMessage == mismatchErr)
            val isTailscaleLan = !lan.isNullOrBlank() && isTailscaleHost(extractHost(lan!!))
            val healCooldownElapsed = (lastLanEndpointHealAtMs == 0L) ||
                ((System.currentTimeMillis() - lastLanEndpointHealAtMs) >= 60_000L)
            val needsCloudHeal = prefs.primaryCloudUrl.isNullOrBlank()
            val needsLanHeal = ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = prefs.isPaired(),
                canProbeLanOnlyHost = canProbeLanOnlyHost,
                lanUrl = lan,
                isLanUserPinned = prefs.lanServerUrlPinned,
                isLanTailscale = isTailscaleLan,
                lanProbeCompletedAndFailed = lanProbeCompletedAndFailed,
                lanIdentityMismatch = lanIdentityMismatch,
                forceLanProbe = forceLanProbe,
                healCooldownElapsed = healCooldownElapsed
            )

            if ((needsCloudHeal || needsLanHeal) && reachable.isNotEmpty()) {
                if (needsLanHeal) {
                    lastLanEndpointHealAtMs = System.currentTimeMillis()
                }
                val token = prefs.deviceToken?.trim()?.takeIf { it.isNotBlank() }
                var discoveredLanUrl: String? = null
                if (token != null) {
                    val isE2eeReadyNow = E2eeCrypto.isReady(prefs)
                    for (ep in reachable) {
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                            return@withContext null
                        }
                        val cleanBase = ep.urlString.trim().trimEnd('/')
                        val probeUrl = "$cleanBase/api/v1/auth/endpoints"
                        val baseHost = extractHost(cleanBase)
                        val isRelayTarget = E2eeCrypto.isRelayHost(baseHost)
                        // Never trust cleartext endpoint advertisements from an E2EE/relay host.
                        if (isRelayTarget && !isE2eeReadyNow) {
                            continue
                        }
                        val useE2eeClient = !isLanHost(baseHost) && isE2eeReadyNow
                        val epClient = if (isLanHost(baseHost)) {
                            httpClient
                        } else if (useE2eeClient) {
                            publicProbeClient.newBuilder()
                                .addInterceptor(E2eeTransportInterceptor(prefs, this@ConnectionManager, context.cacheDir))
                                .build()
                        } else {
                            publicProbeClient
                        }
                        val expectedE2eeDecrypted = useE2eeClient &&
                            E2eeCrypto.shouldEncrypt(
                                scheme = if (cleanBase.startsWith("https://", ignoreCase = true)) "https" else "http",
                                host = baseHost,
                                path = "/api/v1/auth/endpoints",
                                prefs = prefs
                            )
                        if (isRelayTarget && !expectedE2eeDecrypted) {
                            continue
                        }
                        try {
                            val reqBuilder = Request.Builder()
                                .url(probeUrl)
                                .header("Authorization", "Bearer $token")
                                .get()
                            epClient.newCall(reqBuilder.build()).awaitProbeResponse().use { resp ->
                                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                                    return@withContext null
                                }
                                if (resp.code in 200..299) {
                                    // For E2EE relay targets, E2eeTransportInterceptor already decrypted and
                                    // consumed inner headers with trustedByE2ee = true.
                                    if (!isRelayTarget) {
                                        applyAdvertisedCloudUrl(
                                            rawHeader = resp.header("X-Antigravity-Cloud-URL"),
                                            prefs = prefs,
                                            trustedByE2ee = false,
                                            connectionManager = this@ConnectionManager
                                        )
                                    }
                                    resp.header("X-Antigravity-Lan-URL")?.trim()?.trimEnd('/')?.let { headerLan ->
                                        if (needsLanHeal &&
                                            discoveredLanUrl == null &&
                                            isValidAdvertisedLanUrl(headerLan) &&
                                            !com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(headerLan)
                                        ) {
                                            discoveredLanUrl = headerLan
                                        }
                                    }
                                    val bodyStr = resp.body?.string().orEmpty()
                                    val json = JSONObject(bodyStr)
                                    val eps = json.optJSONArray("endpoints")
                                    if (eps != null) {
                                        val existingE2eeEndpoints = listOfNotNull(
                                            prefs.gatewayBaseUrl,
                                            prefs.primaryCloudUrl,
                                            prefs.relayServerUrl
                                        )
                                        for (i in 0 until eps.length()) {
                                            val item = eps.optJSONObject(i) ?: continue
                                            val type = item.optString("type").trim().lowercase()
                                            val epUrl = item.optString("url").trim().trimEnd('/')
                                            if (prefs.primaryCloudUrl.isNullOrBlank() &&
                                                (type == "cloudflare" || type == "relay") &&
                                                isValidAdvertisedCloudUrl(epUrl, prefs, trustedByE2ee = expectedE2eeDecrypted) &&
                                                !com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(epUrl) &&
                                                !wouldDowngradeE2eeRoute(
                                                    advertisedHost = extractHost(epUrl),
                                                    existingEndpoints = existingE2eeEndpoints,
                                                    isE2eeReady = isE2eeReadyNow,
                                                    trustedByE2ee = expectedE2eeDecrypted
                                                )
                                            ) {
                                                prefs.primaryCloudUrl = epUrl
                                            } else if (needsLanHeal &&
                                                type == "lan" &&
                                                discoveredLanUrl == null &&
                                                isValidAdvertisedLanUrl(epUrl) &&
                                                !com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(epUrl)
                                            ) {
                                                discoveredLanUrl = epUrl
                                            }
                                        }
                                    }
                                }
                            }
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (_: Exception) {}
                        if ((!needsCloudHeal || !prefs.primaryCloudUrl.isNullOrBlank()) &&
                            (!needsLanHeal || discoveredLanUrl != null)
                        ) {
                            break
                        }
                    }
                }

                val healedLan = discoveredLanUrl
                if (healedLan != null &&
                    !isSameEndpoint(healedLan, cleanLan) &&
                    com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch &&
                    applyAdvertisedLanUrl(healedLan, prefs)
                ) {
                    val staleLan = lan
                    val healedOverride = if (!isDirectWifiNow && isLanHost(extractHost(healedLan))) vpnLanProbeClient else null
                    val healedStatus = testSingleEndpoint(
                        urlString = healedLan,
                        overrideClient = healedOverride,
                        expectedGatewayId = expectedGwId
                    )
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                        return@withContext null
                    }
                    val updatedMap = _endpointStatuses.value.toMutableMap()
                    if (!staleLan.isNullOrBlank() && !isSameEndpoint(staleLan, healedLan)) {
                        updatedMap.remove(staleLan)
                    }
                    updatedMap[healedStatus.urlString] = healedStatus
                    _endpointStatuses.value = updatedMap
                    lan = healedLan
                    cleanLan = healedLan
                    if (healedStatus.isReachable) {
                        reachable.add(healedStatus)
                        lastFailedLanProbeAtMs = 0L
                        if (isLanHost(extractHost(healedLan))) {
                            addVerifiedLanEndpoint(healedLan)
                        }
                        DiagnosticLogStore.record(
                            tag = "Route",
                            message = "Self-healed LAN endpoint -> ${extractHost(healedLan)}"
                        )
                    } else if (reachable.none { isLanHost(extractHost(it.urlString)) }) {
                        lastFailedLanProbeAtMs = System.currentTimeMillis()
                        clearVerifiedLanEndpoint()
                    }
                }
            }

            val effectiveCloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: cloud
            val allowedCloudUrl = effectiveCloud?.takeIf { ep ->
                val cloudIsLan = isLanHost(extractHost(ep))
                !cloudIsLan || canProbeLanOnlyHost
            }

            val routeCandidates = mutableListOf<RouteProbeCandidate>()
            val appendedKeys = HashSet<String>()
            cleanLan?.let { lanUrl ->
                val lanKey = normalizedEndpointKey(lanUrl)
                val lanStatus = reachable.firstOrNull { isSameEndpoint(it.urlString, lanUrl) }
                if (lanKey != null && lanStatus != null && appendedKeys.add(lanKey)) {
                    routeCandidates.add(
                        RouteProbeCandidate(
                            slot = RouteSlotKind.LAN,
                            urlString = lanUrl,
                            normalizedKey = lanKey,
                            latencyMs = lanStatus.latencyMs,
                            isPrivateDirect = isPrivateOrTailscaleHost(extractHost(lanUrl))
                        )
                    )
                }
            }
            custom?.let { customUrl ->
                val customKey = normalizedEndpointKey(customUrl)
                val customStatus = reachable.firstOrNull { isSameEndpoint(it.urlString, customUrl) }
                if (customKey != null && customStatus != null && appendedKeys.add(customKey)) {
                    routeCandidates.add(
                        RouteProbeCandidate(
                            slot = RouteSlotKind.CUSTOM,
                            urlString = customStatus.urlString,
                            normalizedKey = customKey,
                            latencyMs = customStatus.latencyMs,
                            isPrivateDirect = isPrivateOrTailscaleHost(extractHost(customUrl))
                        )
                    )
                }
            }
            allowedCloudUrl?.let { cloudUrl ->
                val cloudKey = normalizedEndpointKey(cloudUrl)
                val cloudStatus = reachable.firstOrNull { isSameEndpoint(it.urlString, cloudUrl) }
                if (cloudKey != null && cloudStatus != null && appendedKeys.add(cloudKey)) {
                    routeCandidates.add(
                        RouteProbeCandidate(
                            slot = RouteSlotKind.CLOUD,
                            urlString = cloudStatus.urlString,
                            normalizedKey = cloudKey,
                            latencyMs = cloudStatus.latencyMs,
                            isPrivateDirect = false
                        )
                    )
                }
            }

            val rememberedKey = if (ignoreRememberedPreference) {
                null
            } else {
                normalizedEndpointKey(preferredEndpointForCurrentNetwork(expectedGwId))
            }
            val decision = ConnectionRoutePolicy.electBestRoute(
                candidates = routeCandidates,
                rememberedKey = rememberedKey,
                fallbackCloudUrl = allowedCloudUrl
            )
            _lastElectionReasons.value = decision.nonSelectionReasons
            val selected = decision.selectedUrl

            if (selected != null) {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                    return@withContext null
                }
                if (reachable.any { isSameEndpoint(it.urlString, selected) }) {
                    rememberPreferredEndpoint(selected, expectedGwId)
                }
                val oldBase = prefs.gatewayBaseUrl
                prefs.gatewayBaseUrl = selected
                if (!oldBase.equals(selected, ignoreCase = true)) {
                    val standbyNotes = routeCandidates.mapNotNull { cand ->
                        val reason = decision.nonSelectionReasons[cand.normalizedKey] ?: return@mapNotNull null
                        val ms = cand.latencyMs.coerceAtLeast(1L)
                        "${extractHost(cand.urlString)}(${ms}ms:${reason.wireName})"
                    }.joinToString(",")
                    val standbySuffix = if (standbyNotes.isEmpty()) "" else " standby=[$standbyNotes]"
                    DiagnosticLogStore.record(
                        tag = "Route",
                        message = "Elected endpoint: ${extractHost(selected)} [${currentNetworkBucketKey()}] (reachable=${reachable.size}/${distinctEndpoints.size})$standbySuffix"
                    )
                    routeChangeListeners.forEach { it.invoke(selected) }
                }
                return@withContext selected
            }
            return@withContext prefs.gatewayBaseUrl
        } finally {
            _isProbing.value = false
        }
    }

    suspend fun testGatewayStatus(baseUrl: String): Result<String> = withContext(Dispatchers.IO) {
        val clean = baseUrl.trim().trimEnd('/')
        if (clean.isBlank()) return@withContext Result.failure(IllegalArgumentException("网关地址为空".loc))

        val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
        val statusUrl = "$normalized/gateway/status"

        val start = System.currentTimeMillis()
        val reqEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val prefs = PreferencesManager.shared(context)
        try {
            val req = Request.Builder().url(statusUrl).build()
            httpClient.newCall(req).awaitProbeResponse().use { resp ->
                val took = System.currentTimeMillis() - start
                if (resp.isSuccessful) {
                    E2eeCrypto.observeServerCapabilities(resp, resp.request.url.host)
                    val body = resp.body?.string() ?: ""
                    var pidInfo = ""
                    try {
                        val json = JSONObject(body)
                        val upstream = json.optJSONObject("upstream")
                        val pid = upstream?.optInt("pid", 0) ?: 0
                        if (pid > 0) pidInfo = " PID $pid ·"
                        val gwId = json.optString("gateway_id").takeIf { it.isNotBlank() }
                            ?: json.optString("e2ee_pub").takeIf { it.isNotBlank() }?.let {
                                com.antigravity.mobile.data.model.GatewayProfileUtils.deriveGatewayId(it)
                            }
                        val platform = json.optString("platform").takeIf { it.isNotBlank() }
                            ?: json.optString("os").takeIf { it.isNotBlank() }
                        if (!platform.isNullOrBlank() &&
                            com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch &&
                            !com.antigravity.mobile.data.model.GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile(gwId)
                        ) {
                            prefs.gatewayPlatform = platform
                        }
                    } catch (_: Exception) {}

                    val ifaceDesc = describeEndpoint(clean)
                    Result.success("连接成功:%1\$s %2\$dms (%3\$s)".loc(pidInfo, took, ifaceDesc))
                } else {
                    // Fallback to /healthz
                    val healthUrl = statusUrl.replace("/gateway/status", "/healthz")
                    val healthReq = Request.Builder().url(healthUrl).build()
                    httpClient.newCall(healthReq).awaitProbeResponse().use { hResp ->
                        val took2 = System.currentTimeMillis() - start
                        if (hResp.isSuccessful) {
                            E2eeCrypto.observeServerCapabilities(hResp, hResp.request.url.host)
                            val hBody = hResp.body?.string() ?: ""
                            try {
                                val hJson = JSONObject(hBody)
                                val gwId = hJson.optString("gateway_id").takeIf { it.isNotBlank() }
                                    ?: hJson.optString("e2ee_pub").takeIf { it.isNotBlank() }?.let {
                                        com.antigravity.mobile.data.model.GatewayProfileUtils.deriveGatewayId(it)
                                    }
                                val platform = hJson.optString("platform").takeIf { it.isNotBlank() }
                                    ?: hJson.optString("os").takeIf { it.isNotBlank() }
                                if (!platform.isNullOrBlank() &&
                                    com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch &&
                                    !com.antigravity.mobile.data.model.GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile(gwId)
                                ) {
                                    prefs.gatewayPlatform = platform
                                }
                            } catch (_: Exception) {}
                            val ifaceDesc = describeEndpoint(clean)
                            Result.success("网关在线 (%1\$dms · %2\$s)".loc(took2, ifaceDesc))
                        } else {
                            Result.failure(RuntimeException("网关响应异常 (HTTP %d)".loc(resp.code)))
                        }
                    }
                }
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            val took = System.currentTimeMillis() - start
            val desc = e.message ?: "连接失败".loc
            if (desc.contains("SSL") || desc.contains("cert")) {
                Result.failure(RuntimeException("SSL握手失败，网关默认使用 HTTP 协议".loc))
            } else {
                Result.failure(RuntimeException("$desc (${took}ms)"))
            }
        }
    }

    companion object {
        private const val VPN_LAN_FAILURE_COOLDOWN_MS = 60_000L
        private val TUNNEL_INTERFACE_PREFIXES = listOf("tun", "utun", "tailscale", "wg", "ppp", "ipsec", "tap", "zt")
        internal const val OPPORTUNISTIC_LAN_BASE_INTERVAL_MS = 90_000L
        internal const val OPPORTUNISTIC_LAN_STEP_INTERVAL_MS = 15_000L
        internal const val OPPORTUNISTIC_LAN_MAX_INTERVAL_MS = 120_000L
        private const val MAX_REMEMBERED_NETWORK_ENDPOINTS = 16
        private const val CONSECUTIVE_FAILURE_WINDOW_MS = 30_000L
        private const val CONSECUTIVE_FAILURE_THRESHOLD = 2
        private const val FAILURE_FAILOVER_COOLDOWN_MS = 15_000L

        internal fun isTunnelInterfaceName(name: String): Boolean {
            val clean = name.trim().lowercase()
            if (clean.isEmpty()) return false
            return TUNNEL_INTERFACE_PREFIXES.any { clean.startsWith(it) }
        }

        internal fun isValidTunnelUnicastAddress(addr: InetAddress): Boolean {
            if (addr.isAnyLocalAddress || addr.isLoopbackAddress || addr.isLinkLocalAddress || addr.isMulticastAddress) {
                return false
            }
            return when (addr) {
                is Inet4Address -> {
                    val host = addr.hostAddress?.trim().orEmpty()
                    host.isNotEmpty() && host != "0.0.0.0" && !host.startsWith("127.") && !host.startsWith("169.254.")
                }
                is Inet6Address -> {
                    val bytes = addr.address
                    if (bytes.size != 16) return false
                    val firstByte = bytes[0].toInt() and 0xFF
                    // Accept ULA (fc00::/7, incl. Tailscale fd7a:115c:a1e0::/48 & Headscale custom ULA)
                    // or Global Unicast (2000::/3); rejects link-local fe80::/10 and multicast ff00::/8.
                    (firstByte and 0xFE) == 0xFC || (firstByte and 0xE0) == 0x20
                }
                else -> false
            }
        }

        internal fun detectActiveTunnelInterfaceState(): Pair<Boolean, String> {
            val entries = mutableListOf<String>()
            try {
                val ifaces = NetworkInterface.getNetworkInterfaces() ?: return false to ""
                while (ifaces.hasMoreElements()) {
                    val iface = ifaces.nextElement()
                    val name = iface.name?.trim()?.lowercase().orEmpty()
                    if (!isTunnelInterfaceName(name)) continue
                    val up = try {
                        iface.isUp && !iface.isLoopback
                    } catch (_: Exception) {
                        false
                    }
                    if (!up) continue
                    val addrs = iface.inetAddresses
                    while (addrs.hasMoreElements()) {
                        val addr = addrs.nextElement()
                        if (isValidTunnelUnicastAddress(addr)) {
                            val ip = addr.hostAddress?.substringBefore('%')?.lowercase().orEmpty()
                            if (ip.isNotEmpty()) {
                                entries.add("$name=$ip")
                            }
                        }
                    }
                }
            } catch (_: Exception) {
                return false to ""
            }
            if (entries.isEmpty()) return false to ""
            val distinctSorted = entries.distinct().sorted()
            return true to distinctSorted.joinToString(",")
        }

        internal fun computeOpportunisticLanIntervalMs(consecutiveMisses: Int): Long {
            val steps = consecutiveMisses.coerceAtLeast(0).toLong()
            return (OPPORTUNISTIC_LAN_BASE_INTERVAL_MS + steps * OPPORTUNISTIC_LAN_STEP_INTERVAL_MS)
                .coerceAtMost(OPPORTUNISTIC_LAN_MAX_INTERVAL_MS)
        }

        internal fun isEligibleForOpportunisticLanProbe(
            isAppForeground: Boolean,
            isPaired: Boolean,
            isDemoMode: Boolean,
            isConnectedToNetwork: Boolean,
            isDirectWifi: Boolean,
            isProbing: Boolean,
            lanServerUrl: String?,
            activeServerUrl: String?
        ): Boolean {
            if (!isAppForeground || !isPaired || isDemoMode) return false
            if (!isConnectedToNetwork || !isDirectWifi || isProbing) return false
            val lanKey = normalizedEndpointKey(lanServerUrl) ?: return false
            return normalizedEndpointKey(activeServerUrl) != lanKey
        }

        fun normalizedEndpointKey(raw: String?): String? {
            val trimmed = raw?.trim()?.trimEnd('/')?.lowercase() ?: return null
            return trimmed.takeIf { it.isNotEmpty() }
        }

        fun extractRelayNodeId(host: String): String? {
            val clean = extractHost(host)
            if (clean.isEmpty()) return null
            val parts = clean.split('.')
            if (parts.size < 4 || !parts[0].startsWith("r-")) return null
            val candidate = parts[1].lowercase()
            val reserved = setOf("mgy", "relay", "ctl", "dispatcher", "www", "api")
            if (candidate in reserved || candidate.length !in 2..8) return null
            if (!candidate.all { it in 'a'..'z' || it in '0'..'9' || it == '-' }) return null
            return candidate
        }

        data class FixedWebAccessLink(
            val urlString: String,
            val isPermanentPortal: Boolean
        )

        /**
         * Derives the permanent dedicated web portal URL (`https://<8hex>.multigravity.app`)
         * from an official Multigravity E2EE relay endpoint (e.g. `https://r-825a5a50.tw2.multigravity.app`).
         */
        fun officialRelayPortalUrl(raw: String?): String? {
            val trimmed = raw?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            val host = extractHost(trimmed).trim('[', ']').lowercase()
            if (host.isEmpty()) return null
            if (!host.endsWith(".multigravity.app") && !host.endsWith(".jiuge.space")) {
                return null
            }
            val labels = host.split('.')
            val first = labels.firstOrNull() ?: return null
            val sid = when {
                first.startsWith("r-") -> first.removePrefix("r-")
                host.endsWith(".multigravity.app") && labels.size == 3 -> first
                else -> return null
            }
            if (sid.length != 8) return null
            if (!sid.all { it in '0'..'9' || it in 'a'..'f' }) return null
            return "https://$sid.multigravity.app"
        }

        /**
         * Resolves the best fixed Desktop Web / Mobile PWA link for the currently paired gateway.
         * Priority: official permanent portal URL > custom/BYO/legacy HTTPS > LAN/active URL.
         */
        fun resolveFixedWebAccessLink(
            primaryCloudUrl: String?,
            relayUrl: String?,
            customUrl: String?,
            lanUrl: String?,
            activeUrl: String?
        ): FixedWebAccessLink? {
            for (candidate in listOf(primaryCloudUrl, relayUrl, activeUrl, customUrl)) {
                val portal = officialRelayPortalUrl(candidate)
                if (!portal.isNullOrEmpty()) {
                    return FixedWebAccessLink(urlString = portal, isPermanentPortal = true)
                }
            }
            for (candidate in listOf(customUrl, primaryCloudUrl, relayUrl, lanUrl, activeUrl)) {
                val clean = candidate?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() } ?: continue
                val normalized = PreferencesManager.normalizeUrl(clean)?.trimEnd('/') ?: clean
                val host = extractHost(normalized)
                if (host.isEmpty()) continue
                return FixedWebAccessLink(urlString = normalized, isPermanentPortal = false)
            }
            return null
        }

        fun classifyRoute(
            urlString: String,
            lanUrl: String? = null,
            customUrl: String? = null,
            isE2eeReady: Boolean = false
        ): GatewayRouteDescriptor {
            val trimmed = urlString.trim().trimEnd('/')
            val uri = try {
                URI(if (!trimmed.contains("://")) "http://$trimmed" else trimmed)
            } catch (_: Exception) {
                null
            }
            val cleanHost = (uri?.host ?: extractHost(trimmed)).trim().trim('[', ']').lowercase()
            val port = uri?.port ?: -1
            val hostDisplay = when {
                cleanHost.isEmpty() -> trimmed
                port > 0 -> if (cleanHost.contains(':')) "[$cleanHost]:$port" else "$cleanHost:$port"
                else -> cleanHost
            }
            val scheme = uri?.scheme?.lowercase().orEmpty()
            val isHttps = scheme == "https" || scheme == "wss"
            val targetKey = normalizedEndpointKey(trimmed)
            val matchesLan = targetKey != null && targetKey == normalizedEndpointKey(lanUrl)
            val matchesCustom = targetKey != null && targetKey == normalizedEndpointKey(customUrl)
            val isRelay = E2eeCrypto.isRelayHost(cleanHost)
            val isE2eeActive = isHttps && isE2eeReady && isRelay

            val kind: GatewayRouteKind
            val relayNodeId: String?
            when {
                matchesLan || isLanHost(cleanHost) -> {
                    kind = GatewayRouteKind.LAN
                    relayNodeId = null
                }
                isTailscaleHost(cleanHost) -> {
                    kind = GatewayRouteKind.TAILSCALE
                    relayNodeId = null
                }
                matchesCustom -> {
                    kind = GatewayRouteKind.CUSTOM
                    relayNodeId = null
                }
                isRelay -> {
                    kind = GatewayRouteKind.E2EE_RELAY
                    relayNodeId = extractRelayNodeId(cleanHost)
                }
                cleanHost.endsWith(".trycloudflare.com") ||
                    cleanHost.endsWith(".multigravity.app") ||
                    cleanHost.endsWith(".jiuge.space") -> {
                    kind = GatewayRouteKind.CLOUDFLARE_TUNNEL
                    relayNodeId = null
                }
                else -> {
                    kind = GatewayRouteKind.PUBLIC_DIRECT
                    relayNodeId = null
                }
            }

            return GatewayRouteDescriptor(
                kind = kind,
                relayNodeId = relayNodeId,
                hostDisplay = hostDisplay,
                isHttps = isHttps,
                isE2eeActive = isE2eeActive
            )
        }

        fun extractHost(urlString: String): String {
            return try {
                val uri = URI(if (!urlString.contains("://")) "http://$urlString" else urlString)
                uri.host ?: urlString
            } catch (_: Exception) {
                urlString
            }.trim().trim('[', ']').lowercase()
        }

        private fun isValidIpv6Chars(value: String): Boolean =
            value.isNotEmpty() && value.all { it in '0'..'9' || it in 'a'..'f' || it == ':' || it == '.' }

        private fun isTailscaleIpv6(clean: String): Boolean {
            val noZone = clean.substringBefore('%')
            return noZone.startsWith("fd7a:115c:a1e0:") && isValidIpv6Chars(noZone)
        }

        private fun isPrivateLanIpv6(clean: String): Boolean {
            val noZone = clean.substringBefore('%')
            if (!noZone.contains(':') || isTailscaleIpv6(noZone) || !isValidIpv6Chars(noZone)) {
                return false
            }
            val firstGroup = noZone.substringBefore(':')
            if (firstGroup.isEmpty() || firstGroup.length > 4) return false
            val firstHextet = firstGroup.toIntOrNull(16) ?: return false
            // ULA fc00::/7 or Link-Local fe80::/10
            return (firstHextet and 0xFE00) == 0xFC00 || (firstHextet and 0xFFC0) == 0xFE80
        }

        internal fun parseStrictIpv4Octets(host: String): IntArray? {
            if (host.isEmpty()) return null
            val parts = host.split('.')
            if (parts.size != 4) return null
            val octets = IntArray(4)
            for (i in 0 until 4) {
                val p = parts[i]
                if (p.isEmpty() || p.length > 3) return null
                // Reject octal/leading-zero ambiguity (e.g. "010") and non-ASCII digits/signs.
                if (p.length > 1 && p[0] == '0') return null
                var value = 0
                for (ch in p) {
                    if (ch !in '0'..'9') return null
                    value = value * 10 + (ch - '0')
                }
                if (value !in 0..255) return null
                octets[i] = value
            }
            return octets
        }

        fun isLanHost(host: String): Boolean {
            val clean = host.trim().trim('[', ']').lowercase()
            if (clean == "localhost" ||
                clean == "::1" ||
                (clean.endsWith(".local") && clean.length > ".local".length)
            ) {
                return true
            }
            val octets = parseStrictIpv4Octets(clean)
            if (octets != null) {
                val first = octets[0]
                val second = octets[1]
                return when (first) {
                    10, 127 -> true
                    172 -> second in 16..31
                    192 -> second == 168
                    else -> false
                }
            }
            if (isPrivateLanIpv6(clean)) {
                return true
            }
            return false
        }

        fun isRelayHost(host: String): Boolean {
            val clean = host.trim().trim('[', ']').lowercase()
            return clean.endsWith(".multigravity.app") ||
                clean.endsWith(".mgy.jiuge.space") ||
                clean.endsWith(".jiuge.space") ||
                clean.endsWith(".trycloudflare.com")
        }

        fun isTailscaleHost(host: String): Boolean {
            val clean = host.trim().trim('[', ']').lowercase()
            if (clean == "ts.net" || clean.endsWith(".ts.net")) return true
            val octets = parseStrictIpv4Octets(clean)
            if (octets != null && octets[0] == 100 && octets[1] in 64..127) {
                return true
            }
            if (isTailscaleIpv6(clean)) return true
            return false
        }

        /**
         * Returns true when [host] is a local/private LAN host or a Tailscale WireGuard tunnel host,
         * matching iOS `NetworkTransport.isLocalOrPrivateHost`. Cleartext HTTP is permitted exclusively
         * for these private addresses.
         */
        fun isPrivateOrTailscaleHost(host: String): Boolean = isLanHost(host) || isTailscaleHost(host)

        fun isTrustedEndpoint(urlString: String, info: PairingInfo, usedBase: String): Boolean {
            val trimmed = urlString.trim()
            val isHttps = trimmed.startsWith("https://", ignoreCase = true)
            val isHttp = trimmed.startsWith("http://", ignoreCase = true)
            if (!isHttps && !isHttp) return false

            val host = extractHost(trimmed)
            if (host.isBlank()) return false
            val clean = host.trim('[', ']').lowercase()
            if (isHttp && !isPrivateOrTailscaleHost(clean)) {
                return false
            }

            val allowed = mutableSetOf<String>()
            allowed.add(extractHost(info.host))
            info.lanHost?.takeIf { it.isNotBlank() }?.let { allowed.add(extractHost(it)) }
            info.ddnsHost?.takeIf { it.isNotBlank() }?.let { allowed.add(extractHost(it)) }
            info.relayHost?.takeIf { it.isNotBlank() }?.let { allowed.add(extractHost(it)) }

            val usedHost = extractHost(usedBase).trim('[', ']').lowercase()
            if (usedHost.isNotBlank()) allowed.add(usedHost)

            if (allowed.contains(clean)) return true
            if (isHttps && (clean.endsWith(".multigravity.app") ||
                    clean.endsWith(".mgy.jiuge.space") ||
                    clean.endsWith(".jiuge.space") ||
                    clean.endsWith(".trycloudflare.com") ||
                    clean.endsWith(".antigravity.internal"))
            ) {
                return true
            }
            val parts = clean.split(".")
            if (isHttps && parts.size >= 3) {
                val parentDomain = parts.drop(1).joinToString(".")
                if (!isPublicOrDynamicDnsSuffix(parentDomain)) {
                    val parentSuffix = ".$parentDomain"
                    if (allowed.any { it.isNotEmpty() && it.endsWith(parentSuffix) && !isSharedMultiTenantDomain(it) }) {
                        return true
                    }
                }
            }
            return isPrivateOrTailscaleHost(clean)
        }

        fun isSameEndpoint(url1: String?, url2: String?): Boolean {
            if (url1.isNullOrBlank() || url2.isNullOrBlank()) return false
            return url1.trim().trimEnd('/') == url2.trim().trimEnd('/')
        }

        private val EXCLUDED_ENDPOINT_HEAL_PATHS = setOf(
            "/healthz",
            "/readyz",
            "/api/v1/auth/pair",
            "/api/v1/e2ee/pair"
        )

        private val SHARED_MULTI_TENANT_DOMAINS = setOf(
            "trycloudflare.com",
            "multigravity.app",
            "jiuge.space"
        )

        internal val PUBLIC_AND_DYNAMIC_DNS_SUFFIXES = setOf(
            // Common multi-label public TLDs (eTLDs)
            "co.uk", "org.uk", "ac.uk", "gov.uk", "me.uk", "net.uk",
            "com.cn", "net.cn", "org.cn", "gov.cn", "edu.cn", "ac.cn",
            "com.hk", "org.hk", "net.hk", "edu.hk", "gov.hk",
            "com.tw", "org.tw", "net.tw", "edu.tw", "gov.tw", "idv.tw",
            "co.jp", "or.jp", "ne.jp", "ac.jp", "go.jp", "ed.jp",
            "co.kr", "or.kr", "ne.kr", "go.kr",
            "com.au", "net.au", "org.au", "edu.au", "gov.au",
            "co.nz", "com.sg", "com.my", "com.br", "com.mx", "com.ar",
            "co.in", "net.in", "org.in", "co.za", "co.id", "co.il",
            "com.tr", "com.ua", "com.vn", "com.ph", "com.pl", "eu.org",
            // Shared dynamic DNS, tunnel, and PaaS multi-tenant suffixes
            "trycloudflare.com", "cfargotunnel.com", "multigravity.app", "jiuge.space",
            "duckdns.org", "ddns.net", "ddnsking.com", "no-ip.org", "no-ip.biz", "no-ip.info",
            "hopto.org", "zapto.org", "sytes.net", "myftp.org", "myftp.biz",
            "dynv6.net", "dyndns.org", "afraid.org", "mooo.com", "freeddns.org",
            "ts.net", "tailscale.net", "ngrok.io", "ngrok.app", "ngrok-free.app", "ngrok-free.dev",
            "localtunnel.me", "serveo.net", "localhost.run", "pinggy.link", "zrok.io",
            "github.io", "gitlab.io", "pages.dev", "workers.dev", "vercel.app", "netlify.app",
            "fly.dev", "onrender.com", "herokuapp.com", "railway.app", "azurewebsites.net",
            "appspot.com", "web.app", "firebaseapp.com", "cloudfront.net", "amazonaws.com",
            "synology.me", "direct.quickconnect.to", "quickconnect.to", "myqnapcloud.com",
            "asuscomm.com", "tplinkdns.com", "oray.net", "vicp.fun", "3322.org", "f3322.net"
        )

        internal fun isPublicOrDynamicDnsSuffix(parentDomain: String): Boolean {
            val clean = parentDomain.trim().trimEnd('.').lowercase()
            if (clean.isEmpty()) return true
            if (clean in PUBLIC_AND_DYNAMIC_DNS_SUFFIXES) return true
            return isSharedMultiTenantDomain(clean)
        }

        internal fun isExcludedEndpointHealPath(encodedPath: String?): Boolean {
            val clean = encodedPath?.trim()?.lowercase()?.trimEnd('/')?.ifEmpty { "/" } ?: return true
            return clean in EXCLUDED_ENDPOINT_HEAL_PATHS
        }

        internal fun isRequestAuthenticated(request: Request): Boolean {
            val auth = request.header("Authorization")?.trim()
            if (!auth.isNullOrEmpty() && auth.startsWith("Bearer ", ignoreCase = true) && auth.length > 7) {
                return true
            }
            if (!request.header("x-device-token").isNullOrBlank()) {
                return true
            }
            return false
        }

        private fun isSharedMultiTenantDomain(host: String): Boolean {
            val clean = host.trim().trimEnd('.').lowercase()
            if (clean.isEmpty()) return false
            return SHARED_MULTI_TENANT_DOMAINS.any { suffix ->
                clean == suffix || clean.endsWith(".$suffix")
            } || RelayPoolResolver.isPoolDomainHost(clean)
        }

        /**
         * Validates an advertised public cloud/relay URL (from X-Antigravity-Cloud-URL or /api/v1/auth/endpoints),
         * mirroring iOS NetworkTransport.isValidAdvertisedCloudURL to prevent untrusted origin hijacking.
         */
        fun isValidAdvertisedCloudUrl(
            raw: String,
            prefs: PreferencesManager?,
            trustedByE2ee: Boolean = false
        ): Boolean {
            val configuredEndpoints = if (prefs != null) {
                listOfNotNull(
                    prefs.gatewayBaseUrl,
                    prefs.primaryCloudUrl,
                    prefs.lanServerUrl,
                    prefs.customServerUrl,
                    prefs.relayServerUrl
                )
            } else {
                emptyList()
            }
            return isValidAdvertisedCloudUrl(
                raw = raw,
                configuredEndpoints = configuredEndpoints,
                trustedByE2ee = trustedByE2ee
            )
        }

        internal fun isValidAdvertisedCloudUrl(
            raw: String,
            configuredEndpoints: Collection<String>,
            trustedByE2ee: Boolean = false
        ): Boolean {
            val trimmed = raw.trim().trimEnd('/')
            if (trimmed.isEmpty()) return false
            val uri = try {
                URI(trimmed)
            } catch (_: Exception) {
                return false
            }
            if (!"https".equals(uri.scheme, ignoreCase = true)) return false
            if (uri.userInfo != null) return false
            val host = uri.host?.trim('[', ']')?.lowercase().orEmpty()
            if (host.isEmpty() || isLanHost(host) || isTailscaleHost(host)) return false

            if (trustedByE2ee) {
                return true
            }

            val configuredHosts = buildSet {
                configuredEndpoints.forEach { rawEp ->
                    val h = extractHost(rawEp)
                    if (h.isNotEmpty()) add(h)
                }
            }
            if (configuredHosts.contains(host)) {
                return true
            }

            // On official managed/pool multi-tenant suffixes, never accept arbitrary subdomains when
            // not authenticated via E2EE — require an exact SID match against an existing paired gateway.
            val isOfficialManagedHost = host.endsWith(".multigravity.app") ||
                host.endsWith(".jiuge.space") ||
                RelayPoolResolver.isPoolDomainHost(host)
            if (isOfficialManagedHost) {
                val candidateSid = RelayPoolResolver.extractSid(host) ?: return false
                val pairedSids = configuredHosts.asSequence()
                    .filter { h ->
                        !isLanHost(h) &&
                            !isTailscaleHost(h) &&
                            (RelayPoolResolver.isOfficialOrPoolHost(h) || E2eeCrypto.isRelayHost(h))
                    }
                    .mapNotNull { RelayPoolResolver.extractSid(it) }
                    .toSet()
                return candidateSid in pairedSids
            }

            // Block wildcard sibling-subdomain matching on shared multi-tenant suffixes (e.g. trycloudflare.com).
            if (isSharedMultiTenantDomain(host)) {
                return false
            }

            val parts = host.split(".")
            if (parts.size >= 3) {
                val parentDomain = parts.drop(1).joinToString(".")
                if (isPublicOrDynamicDnsSuffix(parentDomain)) {
                    return false
                }
                val parentSuffix = ".$parentDomain"
                if (configuredHosts.any { h ->
                        !isLanHost(h) && !isTailscaleHost(h) && !isSharedMultiTenantDomain(h) && h.endsWith(parentSuffix)
                    }
                ) {
                    return true
                }
            }
            return false
        }

        /**
         * Returns true if applying [advertisedHost] from a non-E2EE-authenticated header would
         * downgrade an E2EE-ready device from an existing E2EE route to a non-E2EE cloud URL.
         */
        internal fun wouldDowngradeE2eeRoute(
            advertisedHost: String,
            existingEndpoints: Collection<String>,
            isE2eeReady: Boolean,
            trustedByE2ee: Boolean
        ): Boolean {
            if (trustedByE2ee || !isE2eeReady) return false
            val hasExistingE2eeRoute = existingEndpoints.any { raw ->
                val h = extractHost(raw)
                h.isNotEmpty() && E2eeCrypto.isRelayHost(h)
            }
            if (!hasExistingE2eeRoute) return false
            return !E2eeCrypto.isRelayHost(advertisedHost)
        }

        /**
         * Validates a gateway-advertised private LAN URL (from X-Antigravity-Lan-URL or /api/v1/auth/endpoints).
         * Accepts only RFC1918 / ULA / .local HTTP(S) origins without credentials, rejecting loopback, link-local, and public hosts.
         */
        fun isValidAdvertisedLanUrl(raw: String): Boolean {
            val trimmed = raw.trim().trimEnd('/')
            if (trimmed.isEmpty()) return false
            val uri = try {
                URI(trimmed)
            } catch (_: Exception) {
                return false
            }
            val scheme = uri.scheme?.lowercase().orEmpty()
            if (scheme != "http" && scheme != "https") return false
            if (uri.userInfo != null) return false
            val host = uri.host?.trim('[', ']')?.lowercase().orEmpty()
            if (host.isEmpty() || host == "localhost" || host == "::1") {
                return false
            }
            val ipv4 = parseStrictIpv4Octets(host)
            if (ipv4 != null && (ipv4[0] == 127 || (ipv4[0] == 169 && ipv4[1] == 254))) {
                return false
            }
            return isLanHost(host)
        }

        /**
         * Silently hot-updates lanServerUrl when the authenticated active gateway advertises a refreshed LAN IP.
         * Never overwrites a user-pinned LAN address (e.g. Tailscale Subnet Router `10.x.x.x`) or a Tailscale
         * address stored in the LAN slot, and never forces gatewayBaseUrl blindly without /healthz + gateway_id verification.
         */
        fun applyAdvertisedLanUrl(
            rawHeader: String?,
            prefs: PreferencesManager,
            connectionManager: ConnectionManager? = null
        ): Boolean {
            val clean = rawHeader?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return false
            if (!isValidAdvertisedLanUrl(clean)) return false
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(clean)) return false
            val current = prefs.lanServerUrl
            val isCurrentTailscale = !current.isNullOrBlank() && isTailscaleHost(extractHost(current))
            if (!ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                    currentLanUrl = current,
                    advertisedLanUrl = clean,
                    isUserPinned = prefs.lanServerUrlPinned,
                    isCurrentTailscale = isCurrentTailscale
                )
            ) {
                return false
            }
            prefs.lanServerUrl = clean
            prefs.lanServerUrlPinned = false
            connectionManager?.noteLanUrlHealedAndPromoteIfEligible(prefs)
            return true
        }

        /**
         * Silently hot-updates primaryCloudUrl when a trusted paired gateway advertises a migrated cloud/relay URL.
         * Also syncs gatewayBaseUrl when the device is currently using the previous cloud/relay endpoint
         * (while never clobbering active LAN, Tailscale, or user-configured custom routes).
         */
        fun applyAdvertisedCloudUrl(
            rawHeader: String?,
            prefs: PreferencesManager,
            trustedByE2ee: Boolean = false,
            connectionManager: ConnectionManager? = null
        ) {
            val clean = rawHeader?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return
            if (!isValidAdvertisedCloudUrl(clean, prefs, trustedByE2ee = trustedByE2ee)) return
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(clean)) return
            val host = extractHost(clean)
            val isE2eeReady = E2eeCrypto.isReady(prefs)
            if (wouldDowngradeE2eeRoute(
                    advertisedHost = host,
                    existingEndpoints = listOfNotNull(
                        prefs.gatewayBaseUrl,
                        prefs.primaryCloudUrl,
                        prefs.relayServerUrl
                    ),
                    isE2eeReady = isE2eeReady,
                    trustedByE2ee = trustedByE2ee
                )
            ) {
                return
            }
            if (host.startsWith("r-")) {
                E2eeCrypto.markHostRequiresE2ee(host)
                if (prefs.relayServerUrl?.trim()?.trimEnd('/') != clean) {
                    prefs.relayServerUrl = clean
                }
            }
            val current = prefs.primaryCloudUrl?.trim()?.trimEnd('/')
            if (current != clean) {
                prefs.primaryCloudUrl = clean
            }
            val active = prefs.gatewayBaseUrl?.trim()?.trimEnd('/')
            if (!active.isNullOrBlank() && !active.equals(clean, ignoreCase = true)) {
                val activeHost = extractHost(active)
                val custom = prefs.customServerUrl?.trim()?.trimEnd('/')
                val isUsingOldCloud = (!current.isNullOrBlank() && active.equals(current, ignoreCase = true)) ||
                    (!isLanHost(activeHost) &&
                        !isTailscaleHost(activeHost) &&
                        !active.equals(custom, ignoreCase = true) &&
                        (isRelayHost(activeHost) || RelayPoolResolver.isOfficialOrPoolHost(activeHost)))
                if (isUsingOldCloud) {
                    val newRequiresE2ee = E2eeCrypto.isRelayHost(host)
                    if (!newRequiresE2ee || isE2eeReady) {
                        prefs.gatewayBaseUrl = clean
                        connectionManager?.notifyRouteChanged(clean)
                    }
                }
            }
        }
    }
}
