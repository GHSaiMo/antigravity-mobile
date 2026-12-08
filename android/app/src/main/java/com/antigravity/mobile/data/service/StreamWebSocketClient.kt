package com.antigravity.mobile.data.service

import android.util.Log
import com.antigravity.mobile.data.model.StreamUpdatePayload
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.Json
import okhttp3.*
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import kotlin.random.Random

enum class ConnectionStatus {
    DISCONNECTED,
    CONNECTING,
    CONNECTED,
    FAILED
}

class StreamWebSocketClient(
    private val prefs: PreferencesManager,
    internal val connectionManager: ConnectionManager? = null
) {
    private val json = JsonConfig.instance

    private val connectionPool: ConnectionPool
        get() = SharedOkHttpClient.connectionPool

    private val client = SharedOkHttpClient.newBuilder()
        .pingInterval(15, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS) // infinite for websockets
        .addInterceptor(CloudflareEdgeFallbackInterceptor(SharedOkHttpClient.connectionPool))
        .addInterceptor(LanCleartextSecurityInterceptor())
        .build()

    private var webSocket: WebSocket? = null
    private var activeCascadeId: String? = null
    private var isIntentionallyClosed = false
    @Volatile private var isClosed = false

    private val _connectionStatus = MutableStateFlow(ConnectionStatus.DISCONNECTED)
    val connectionStatus: StateFlow<ConnectionStatus> = _connectionStatus.asStateFlow()

    private val _streamUpdates = MutableStateFlow<StreamUpdatePayload?>(null)
    val streamUpdates: StateFlow<StreamUpdatePayload?> = _streamUpdates.asStateFlow()

    private val _progressUpdates = MutableStateFlow<StreamUpdatePayload?>(null)
    val progressUpdates: StateFlow<StreamUpdatePayload?> = _progressUpdates.asStateFlow()

    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private var reconnectJob: Job? = null
    private var connectWatchdogJob: Job? = null
    private var reconnectAttempt = 0
    @Volatile private var connectionGeneration: Long = 0L
    @Volatile private var openedAtMs: Long = 0L
    @Volatile private var lastFrameAtMs: Long = 0L
    @Volatile private var lastStreamRev: Long = 0L
    @Volatile private var revCascadeId: String? = null
    @Volatile private var activeRouteKey: String? = null
    @Volatile internal var lastConnectedRouteKey: String? = null
    @Volatile internal var lastResumeAtMs: Long = 0L
    @Volatile private var useDeltaV2: Boolean = true
    private val deltaReassembler = StreamDeltaReassembler()

    private val demoConversationListener: (String) -> Unit = { mutatedId ->
        val cid = activeCascadeId
        if (DemoGateway.isEnabled && !isIntentionallyClosed && cid != null && cid == mutatedId) {
            emitDemoSnapshot(cid)
        }
    }

    private fun emitDemoSnapshot(cascadeId: String) {
        runCatching {
            val raw = DemoGateway.streamPayloadJson(cascadeId)
            val payload = json.decodeFromString<StreamUpdatePayload>(raw)
            val now = System.currentTimeMillis()
            lastFrameAtMs = now
            liveStreamLastFrameMs[cascadeId] = now
            _streamUpdates.value = payload
        }.onFailure { e ->
            Log.w("StreamWS", "Demo snapshot decode failed: ${e.message}")
        }
    }

    fun hasRecentFrame(withinMs: Long = 20_000L): Boolean {
        val last = lastFrameAtMs
        return _connectionStatus.value == ConnectionStatus.CONNECTED &&
            last > 0L &&
            (System.currentTimeMillis() - last) <= withinMs
    }

    internal fun currentEffectiveRouteKey(): String? {
        if (prefs.isDemoMode || DemoGateway.isEnabled) {
            return ConnectionManager.normalizedEndpointKey(DemoGateway.BASE_URL)
        }
        val avoidLan = connectionManager?.let { !it.isDirectWifi } ?: false
        val baseUrl = prefs.getEffectiveGatewayUrl(avoidLan, connectionManager) ?: prefs.gatewayBaseUrl
        return ConnectionManager.normalizedEndpointKey(baseUrl)
    }

    private val routeChangeListener: (String) -> Unit = { newUrl ->
        if (!isClosed && activeCascadeId != null && !isIntentionallyClosed) {
            val latestKey = currentEffectiveRouteKey() ?: ConnectionManager.normalizedEndpointKey(newUrl)
            val status = _connectionStatus.value
            if (latestKey == null || latestKey != activeRouteKey ||
                (status != ConnectionStatus.CONNECTED && status != ConnectionStatus.CONNECTING)
            ) {
                Log.d("StreamWS", "Route changed to $newUrl, reconnecting stream...")
                disconnect(intentional = false)
                startConnection()
            }
        }
    }

    init {
        connectionManager?.addOnRouteChangedListener(routeChangeListener)
    }

    fun reconnect(force: Boolean = true) {
        if (isClosed) return
        val cid = activeCascadeId ?: return
        disconnect(intentional = false)
        startConnection()
    }

    fun connect(cascadeId: String, force: Boolean = false) {
        if (isClosed) return
        val currentStatus = _connectionStatus.value
        val currentRoute = currentEffectiveRouteKey()
        if (!force && activeCascadeId == cascadeId &&
            (currentStatus == ConnectionStatus.CONNECTED || currentStatus == ConnectionStatus.CONNECTING) &&
            (currentRoute == null || currentRoute == activeRouteKey)
        ) {
            if (currentRoute != null) {
                lastConnectedRouteKey = currentRoute
            }
            return
        }

        if (revCascadeId != cascadeId) {
            lastStreamRev = 0L
            revCascadeId = cascadeId
            useDeltaV2 = true
            deltaReassembler.reset()
        }
        _progressUpdates.value = null

        disconnect(intentional = false)
        reconnectAttempt = 0
        activeCascadeId = cascadeId
        isIntentionallyClosed = false
        startConnection()
    }

    fun disconnect(intentional: Boolean = true) {
        isIntentionallyClosed = intentional
        activeCascadeId?.let { liveStreamLastFrameMs.remove(it) }
        DemoGateway.removeConversationListener(demoConversationListener)
        reconnectAttempt = 0
        connectionGeneration++
        reconnectJob?.cancel()
        reconnectJob = null
        connectWatchdogJob?.cancel()
        connectWatchdogJob = null
        try {
            webSocket?.close(1000, "Normal Closure")
        } catch (_: Exception) {}
        webSocket = null
        if (intentional) {
            _connectionStatus.value = ConnectionStatus.DISCONNECTED
            _progressUpdates.value = null
        }
    }

    /**
     * Permanently tears down the stream client, removing its [ConnectionManager] route listener,
     * closing any active socket, and cancelling its internal coroutine scope.
     */
    fun close() {
        isClosed = true
        connectionManager?.removeOnRouteChangedListener(routeChangeListener)
        disconnect(intentional = true)
        activeCascadeId = null
        scope.cancel()
    }

    internal fun isScopeActiveForTest(): Boolean = scope.isActive

    private fun startConnection() {
        if (isClosed) return
        val cascadeId = activeCascadeId ?: return
        if (prefs.isDemoMode || DemoGateway.isEnabled) {
            val demoKey = ConnectionManager.normalizedEndpointKey(DemoGateway.BASE_URL)
            activeRouteKey = demoKey
            lastConnectedRouteKey = demoKey
            _connectionStatus.value = ConnectionStatus.CONNECTED
            openedAtMs = System.currentTimeMillis()
            DemoGateway.addConversationListener(demoConversationListener)
            emitDemoSnapshot(cascadeId)
            return
        }
        val avoidLan = connectionManager?.let { !it.isDirectWifi } ?: false
        val baseUrl = prefs.getEffectiveGatewayUrl(avoidLan, connectionManager) ?: prefs.gatewayBaseUrl ?: run {
            _connectionStatus.value = ConnectionStatus.FAILED
            return
        }
        val routeKey = ConnectionManager.normalizedEndpointKey(baseUrl)
        val hostPart = ConnectionManager.extractHost(baseUrl)
        activeRouteKey = routeKey
        lastConnectedRouteKey = routeKey

        val gen = ++connectionGeneration
        connectWatchdogJob?.cancel()
        connectWatchdogJob = null

        val wsUrl = buildWebSocketUrl(baseUrl, cascadeId)
        _connectionStatus.value = ConnectionStatus.CONNECTING

        val token = prefs.deviceToken?.takeIf { it.isNotBlank() }
        val requestBuilder = Request.Builder()
            .url(wsUrl)
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)

        if (token != null) {
            requestBuilder.header("Authorization", "Bearer $token")
        }

        val request = requestBuilder.build()

        val ws = E2eeWebSocketHelper.openWebSocket(client, request, prefs, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (gen != connectionGeneration) {
                    try { webSocket.close(1000, "stale") } catch (_: Exception) {}
                    return
                }
                connectWatchdogJob?.cancel()
                connectWatchdogJob = null
                Log.d("StreamWS", "Connected to cascade stream: $cascadeId")
                openedAtMs = System.currentTimeMillis()
                lastFrameAtMs = openedAtMs
                liveStreamLastFrameMs[cascadeId] = openedAtMs
                if (lastStreamRev == 0L) {
                    deltaReassembler.reset()
                }
                _connectionStatus.value = ConnectionStatus.CONNECTED
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                if (gen != connectionGeneration) return
                try {
                    val raw = json.decodeFromString<StreamUpdatePayload>(text)
                    val now = System.currentTimeMillis()
                    lastFrameAtMs = now
                    liveStreamLastFrameMs[cascadeId] = now
                    if (raw.type == "progress") {
                        reconnectAttempt = 0
                        _progressUpdates.value = raw
                        return
                    }
                    if (raw.type == "noop") {
                        reconnectAttempt = 0
                        if (raw.rev > 0L) {
                            lastStreamRev = raw.rev
                            revCascadeId = cascadeId
                        }
                        return
                    }
                    if (raw.type == "retry") {
                        // Non-destructive retry hint: keep deltaReassembler baseline, messages, and lastStreamRev intact.
                        reconnectAttempt = 0
                        return
                    }
                    val payload = deltaReassembler.apply(raw)
                    if (payload == null) {
                        // Delta does not line up with what we hold: drop the socket and let the
                        // normal reconnect path fetch a fresh complete "init" frame (falling back
                        // from delta=2 to delta=1 if an append-delta base length diverged).
                        if (deltaReassembler.lastMismatchWasAppendDelta && useDeltaV2) {
                            Log.w("StreamWS", "delta=2 append length mismatch, falling back to delta=1 and resyncing")
                            useDeltaV2 = false
                        } else {
                            Log.w("StreamWS", "Delta baseline mismatch, resyncing")
                        }
                        lastStreamRev = 0L
                        deltaReassembler.reset()
                        webSocket.close(1000, "delta resync")
                        return
                    }
                    reconnectAttempt = 0
                    if (raw.rev > 0L) {
                        lastStreamRev = raw.rev
                        revCascadeId = cascadeId
                    }
                    _streamUpdates.value = payload
                } catch (e: Exception) {
                    Log.e("StreamWS", "Failed to parse stream update: ${e.message}")
                }
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                if (gen != connectionGeneration) return
                connectWatchdogJob?.cancel()
                connectWatchdogJob = null
                liveStreamLastFrameMs.remove(cascadeId)
                val httpCode = response?.code ?: 0
                Log.w("StreamWS", "WebSocket failure (http=$httpCode): ${t.message}")
                if (httpCode == 403) {
                    val snippet = try {
                        response?.peekBody(512)?.string().orEmpty()
                    } catch (_: Exception) {
                        ""
                    }
                    if (CloudflareOptimizedDns.isError1034Body(snippet)) {
                        CloudflareOptimizedDns.reportEdgeRestricted()
                        connectionPool.evictAll()
                        openedAtMs = 0L
                        _connectionStatus.value = ConnectionStatus.FAILED
                        scheduleReconnect(immediate = true)
                        return
                    }
                }
                if (httpCode == 401 || httpCode == 403) {
                    isIntentionallyClosed = true
                    _connectionStatus.value = ConnectionStatus.FAILED
                    return
                }
                if (httpCode == 426 && E2eeCrypto.isReady(prefs)) {
                    E2eeCrypto.markHostRequiresE2ee(hostPart)
                    GatewayProfileStore.sharedOrNull()?.markActiveE2eeHost(hostPart)
                    reconnectAttempt = 0
                    openedAtMs = 0L
                    _connectionStatus.value = ConnectionStatus.FAILED
                    scheduleReconnect(immediate = true)
                    return
                }
                if (openedAtMs > 0L && (System.currentTimeMillis() - openedAtMs) >= 15_000L) {
                    reconnectAttempt = 0
                }
                openedAtMs = 0L
                _connectionStatus.value = ConnectionStatus.FAILED
                scheduleReconnect()
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (gen != connectionGeneration) return
                connectWatchdogJob?.cancel()
                connectWatchdogJob = null
                liveStreamLastFrameMs.remove(cascadeId)
                Log.d("StreamWS", "WebSocket closed: $code - $reason")
                if (code == 4001 || code == 4003) {
                    isIntentionallyClosed = true
                    _connectionStatus.value = ConnectionStatus.FAILED
                    return
                }
                if (openedAtMs > 0L && (System.currentTimeMillis() - openedAtMs) >= 15_000L) {
                    reconnectAttempt = 0
                }
                openedAtMs = 0L
                if (!isIntentionallyClosed) {
                    _connectionStatus.value = ConnectionStatus.DISCONNECTED
                    scheduleReconnect()
                }
            }
        })
        webSocket = ws
        connectWatchdogJob = scope.launch {
            delay(10_000L)
            if (gen == connectionGeneration && _connectionStatus.value == ConnectionStatus.CONNECTING && !isIntentionallyClosed) {
                Log.w("StreamWS", "Handshake watchdog timeout (10s), reconnecting...")
                try { ws.cancel() } catch (_: Exception) {}
                _connectionStatus.value = ConnectionStatus.FAILED
                scheduleReconnect()
            }
        }
    }

    private fun scheduleReconnect(immediate: Boolean = false) {
        if (isClosed || isIntentionallyClosed || activeCascadeId == null) return
        if (reconnectJob?.isActive == true) return

        val delayMs = if (immediate) {
            350L
        } else {
            val attempt = reconnectAttempt
            val isLan = ConnectionManager.isLanHost(ConnectionManager.extractHost(prefs.gatewayBaseUrl ?: ""))
            val baseDelayMs = if (isLan && !prefs.primaryCloudUrl.isNullOrBlank() && attempt == 0) {
                500L
            } else {
                (2500L * (1 shl attempt.coerceAtMost(5))).coerceAtMost(60_000L)
            }
            val jitterFactor = 0.75 + Random.nextDouble() * 0.50
            reconnectAttempt++
            (baseDelayMs * jitterFactor).toLong().coerceAtLeast(350L)
        }

        reconnectJob = scope.launch {
            delay(delayMs)
            if (!isIntentionallyClosed && activeCascadeId != null) {
                connectionManager?.probeEndpoints(prefs)
                Log.d("StreamWS", "Attempting reconnection (attempt #$reconnectAttempt, delay=${delayMs}ms)...")
                startConnection()
            }
        }
    }

    private fun buildWebSocketUrl(baseUrl: String, cascadeId: String, ticket: String? = null): String {
        val cleanBase = baseUrl.trimEnd('/')
        val wsScheme = if (cleanBase.startsWith("https://", ignoreCase = true)) "wss" else "ws"
        val hostAndPort = cleanBase.substringAfter("://")
        val encodedCid = URLEncoder.encode(cascadeId, "UTF-8")

        val langParam = URLEncoder.encode(DeviceTitleTargetLanguage.current().bcp47Tag, "UTF-8")
        val deltaParam = if (useDeltaV2) 2 else 1
        var url = "$wsScheme://$hostAndPort/gateway/cascade/stream?cascadeId=$encodedCid&client=android&format=messages&delta=$deltaParam&progress=1&retry=1&lang=$langParam"
        if (lastStreamRev > 0L && revCascadeId == cascadeId) {
            url += "&sinceRev=$lastStreamRev"
        }
        if (!ticket.isNullOrBlank()) {
            url += "&ticket=${URLEncoder.encode(ticket, "UTF-8")}"
        }
        return url
    }

    companion object {
        private val liveStreamLastFrameMs = java.util.concurrent.ConcurrentHashMap<String, Long>()

        fun hasLiveForegroundStream(cascadeId: String, withinMs: Long = 15_000L): Boolean {
            val ts = liveStreamLastFrameMs[cascadeId] ?: return false
            return (System.currentTimeMillis() - ts) <= withinMs
        }
    }
}
