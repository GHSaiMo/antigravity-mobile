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

    private val stateLock = Any()
    private var webSocket: WebSocket? = null
    @Volatile private var activeCascadeId: String? = null
    @Volatile private var isIntentionallyClosed = false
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
                Log.d("StreamWS", "Route changed to ${DiagnosticLogStore.sanitize(newUrl)}, reconnecting stream...")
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
        val alreadyConnected = synchronized(stateLock) {
            if (!force && activeCascadeId == cascadeId &&
                (currentStatus == ConnectionStatus.CONNECTED || currentStatus == ConnectionStatus.CONNECTING) &&
                (currentRoute == null || currentRoute == activeRouteKey)
            ) {
                if (currentRoute != null) {
                    lastConnectedRouteKey = currentRoute
                }
                true
            } else {
                if (revCascadeId != cascadeId) {
                    lastStreamRev = 0L
                    revCascadeId = cascadeId
                    useDeltaV2 = true
                    deltaReassembler.reset()
                }
                false
            }
        }
        if (alreadyConnected) return

        _progressUpdates.value = null
        _streamUpdates.value = null

        disconnect(intentional = false)
        synchronized(stateLock) {
            if (isClosed) return
            reconnectAttempt = 0
            activeCascadeId = cascadeId
            isIntentionallyClosed = false
        }
        startConnection()
    }

    fun disconnect(intentional: Boolean = true) {
        val oldCid: String?
        val wsToClose: WebSocket?
        val oldReconnect: Job?
        val oldWatchdog: Job?
        synchronized(stateLock) {
            isIntentionallyClosed = intentional
            oldCid = activeCascadeId
            reconnectAttempt = 0
            connectionGeneration++
            oldReconnect = reconnectJob
            reconnectJob = null
            oldWatchdog = connectWatchdogJob
            connectWatchdogJob = null
            wsToClose = webSocket
            webSocket = null
        }
        oldCid?.let { liveStreamLastFrameMs.remove(it) }
        DemoGateway.removeConversationListener(demoConversationListener)
        oldReconnect?.cancel()
        oldWatchdog?.cancel()
        try {
            wsToClose?.close(1000, "Normal Closure")
        } catch (_: Exception) {}
        if (intentional) {
            _connectionStatus.value = ConnectionStatus.DISCONNECTED
            _progressUpdates.value = null
            _streamUpdates.value = null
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
        synchronized(stateLock) {
            activeCascadeId = null
        }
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
        val oldWatchdog: Job?
        val gen: Long
        val wsUrl: String
        synchronized(stateLock) {
            if (isClosed || activeCascadeId != cascadeId) return
            activeRouteKey = routeKey
            lastConnectedRouteKey = routeKey
            gen = ++connectionGeneration
            oldWatchdog = connectWatchdogJob
            connectWatchdogJob = null
            wsUrl = buildWebSocketUrl(baseUrl, cascadeId)
        }
        oldWatchdog?.cancel()
        _connectionStatus.value = ConnectionStatus.CONNECTING

        val token = prefs.deviceToken?.takeIf { it.isNotBlank() }
        val request = try {
            val requestBuilder = Request.Builder()
                .url(wsUrl)
                .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)

            if (token != null) {
                requestBuilder.header("Authorization", "Bearer $token")
            }

            requestBuilder.build()
        } catch (e: IllegalArgumentException) {
            Log.w("StreamWS", "Invalid WebSocket URL: ${e.message}")
            _connectionStatus.value = ConnectionStatus.FAILED
            return
        }

        val ws = E2eeWebSocketHelper.openWebSocket(client, request, prefs, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                val watchdogToCancel: Job?
                val now = System.currentTimeMillis()
                val accepted = synchronized(stateLock) {
                    if (gen != connectionGeneration) {
                        watchdogToCancel = null
                        false
                    } else {
                        watchdogToCancel = connectWatchdogJob
                        connectWatchdogJob = null
                        openedAtMs = now
                        lastFrameAtMs = now
                        if (lastStreamRev == 0L) {
                            deltaReassembler.reset()
                        }
                        true
                    }
                }
                if (!accepted) {
                    try { webSocket.close(1000, "stale") } catch (_: Exception) {}
                    return
                }
                watchdogToCancel?.cancel()
                Log.d("StreamWS", "Connected to cascade stream: $cascadeId")
                liveStreamLastFrameMs[cascadeId] = now
                _connectionStatus.value = ConnectionStatus.CONNECTED
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                if (gen != connectionGeneration) return
                try {
                    val raw = json.decodeFromString<StreamUpdatePayload>(text)
                    val now = System.currentTimeMillis()
                    var shouldEmitProgress = false
                    var payloadToEmit: StreamUpdatePayload? = null
                    var needsDeltaResync = false
                    var fellBackToDeltaV1 = false
                    synchronized(stateLock) {
                        if (gen != connectionGeneration) return
                        lastFrameAtMs = now
                        if (raw.type == "progress") {
                            reconnectAttempt = 0
                            shouldEmitProgress = true
                        } else if (raw.type == "noop") {
                            reconnectAttempt = 0
                            if (raw.rev > 0L) {
                                lastStreamRev = raw.rev
                                revCascadeId = cascadeId
                            }
                        } else if (raw.type == "retry") {
                            // Non-destructive retry hint: keep deltaReassembler baseline, messages, and lastStreamRev intact.
                            reconnectAttempt = 0
                        } else {
                            val payload = deltaReassembler.apply(raw)
                            if (payload == null) {
                                if (deltaReassembler.lastMismatchWasAppendDelta && useDeltaV2) {
                                    useDeltaV2 = false
                                    fellBackToDeltaV1 = true
                                }
                                lastStreamRev = 0L
                                deltaReassembler.reset()
                                needsDeltaResync = true
                            } else {
                                reconnectAttempt = 0
                                if (raw.rev > 0L) {
                                    lastStreamRev = raw.rev
                                    revCascadeId = cascadeId
                                }
                                payloadToEmit = payload
                            }
                        }
                    }
                    liveStreamLastFrameMs[cascadeId] = now
                    if (shouldEmitProgress) {
                        _progressUpdates.value = raw
                        return
                    }
                    if (needsDeltaResync) {
                        if (fellBackToDeltaV1) {
                            Log.w("StreamWS", "delta=2 append length mismatch, falling back to delta=1 and resyncing")
                        } else {
                            Log.w("StreamWS", "Delta baseline mismatch, resyncing")
                        }
                        webSocket.close(1000, "delta resync")
                        return
                    }
                    payloadToEmit?.let { _streamUpdates.value = it }
                } catch (e: Exception) {
                    Log.e("StreamWS", "Failed to parse stream update: ${e.message}")
                }
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                val watchdogToCancel: Job?
                val wasCurrent = synchronized(stateLock) {
                    if (gen != connectionGeneration) {
                        watchdogToCancel = null
                        false
                    } else {
                        watchdogToCancel = connectWatchdogJob
                        connectWatchdogJob = null
                        true
                    }
                }
                if (!wasCurrent) return
                watchdogToCancel?.cancel()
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
                        synchronized(stateLock) {
                            if (gen != connectionGeneration) return
                            openedAtMs = 0L
                        }
                        _connectionStatus.value = ConnectionStatus.FAILED
                        scheduleReconnect(immediate = true)
                        return
                    }
                }
                val isCfAccessBlocked = response != null && CloudflareAccessAuth.isCloudflareAccessRejection(response)
                if (isCfAccessBlocked) {
                    Log.w("StreamWS", "Cloudflare Access rejected WebSocket upgrade (http=$httpCode)")
                    synchronized(stateLock) {
                        if (gen != connectionGeneration) return
                        openedAtMs = 0L
                    }
                    _connectionStatus.value = ConnectionStatus.FAILED
                    scheduleReconnect()
                    return
                }
                if (httpCode == 401 || httpCode == 403) {
                    synchronized(stateLock) {
                        if (gen != connectionGeneration) return
                        isIntentionallyClosed = true
                    }
                    _connectionStatus.value = ConnectionStatus.FAILED
                    return
                }
                if (httpCode == 429) {
                    val errHdr = response?.header("X-Mgy-Error")
                    val snippet = if (errHdr.isNullOrBlank()) {
                        try {
                            response?.peekBody(256)?.string().orEmpty()
                        } catch (_: Exception) {
                            ""
                        }
                    } else {
                        ""
                    }
                    if (E2eeCrypto.isDecryptRateLimitedResponse(429, errHdr, snippet)) {
                        val retrySec = E2eeCrypto.parseRetryAfterSeconds(response?.header("Retry-After"))
                        synchronized(stateLock) {
                            if (gen != connectionGeneration) return
                            openedAtMs = 0L
                        }
                        _connectionStatus.value = ConnectionStatus.FAILED
                        scheduleReconnect(minDelayMs = retrySec * 1000L)
                        return
                    }
                }
                if (httpCode == 426 && E2eeCrypto.isReady(prefs)) {
                    E2eeCrypto.markHostRequiresE2ee(hostPart)
                    GatewayProfileStore.sharedOrNull()?.markActiveE2eeHost(hostPart)
                    synchronized(stateLock) {
                        if (gen != connectionGeneration) return
                        reconnectAttempt = 0
                        openedAtMs = 0L
                    }
                    _connectionStatus.value = ConnectionStatus.FAILED
                    scheduleReconnect(immediate = true)
                    return
                }
                synchronized(stateLock) {
                    if (gen != connectionGeneration) return
                    if (openedAtMs > 0L && (System.currentTimeMillis() - openedAtMs) >= 15_000L) {
                        reconnectAttempt = 0
                    }
                    openedAtMs = 0L
                }
                _connectionStatus.value = ConnectionStatus.FAILED
                scheduleReconnect()
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                val watchdogToCancel: Job?
                val wasCurrent = synchronized(stateLock) {
                    if (gen != connectionGeneration) {
                        watchdogToCancel = null
                        false
                    } else {
                        watchdogToCancel = connectWatchdogJob
                        connectWatchdogJob = null
                        true
                    }
                }
                if (!wasCurrent) return
                watchdogToCancel?.cancel()
                liveStreamLastFrameMs.remove(cascadeId)
                Log.d("StreamWS", "WebSocket closed: $code - $reason")
                if (E2eeCrypto.isWsE2eeAuthCloseReason(code, reason)) {
                    synchronized(stateLock) {
                        if (gen != connectionGeneration) return
                        isIntentionallyClosed = true
                    }
                    _connectionStatus.value = ConnectionStatus.FAILED
                    return
                }
                val shouldReconnect = synchronized(stateLock) {
                    if (gen != connectionGeneration) return
                    if (openedAtMs > 0L && (System.currentTimeMillis() - openedAtMs) >= 15_000L) {
                        reconnectAttempt = 0
                    }
                    openedAtMs = 0L
                    !isIntentionallyClosed
                }
                if (shouldReconnect) {
                    _connectionStatus.value = ConnectionStatus.DISCONNECTED
                    scheduleReconnect()
                }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                // Acknowledge server-initiated graceful close so OkHttp completes the closing
                // handshake and delivers onClosed() (including E2EE auth-failure close codes).
                runCatching { webSocket.close(1000, null) }
            }
        })
        val installed = synchronized(stateLock) {
            if (!isClosed && gen == connectionGeneration) {
                webSocket = ws
                connectWatchdogJob = scope.launch {
                    delay(10_000L)
                    val timedOut = synchronized(stateLock) {
                        if (gen == connectionGeneration &&
                            _connectionStatus.value == ConnectionStatus.CONNECTING &&
                            !isIntentionallyClosed
                        ) {
                            // Advance generation before cancelling ws so its async onFailure/onClosed
                            // callback cannot race with this watchdog's reconnect scheduling.
                            connectionGeneration++
                            connectWatchdogJob = null
                            if (webSocket === ws) {
                                webSocket = null
                            }
                            true
                        } else {
                            false
                        }
                    }
                    if (timedOut) {
                        Log.w("StreamWS", "Handshake watchdog timeout (10s), reconnecting...")
                        try { ws.cancel() } catch (_: Exception) {}
                        _connectionStatus.value = ConnectionStatus.FAILED
                        scheduleReconnect()
                    }
                }
                true
            } else {
                false
            }
        }
        if (!installed) {
            try { ws.cancel() } catch (_: Exception) {}
        }
    }

    private fun scheduleReconnect(immediate: Boolean = false, minDelayMs: Long = 0L) {
        val delayMs: Long
        val scheduledAttempt: Int
        synchronized(stateLock) {
            if (isClosed || isIntentionallyClosed || activeCascadeId == null) return
            if (reconnectJob?.isActive == true) return

            val computedDelayMs = if (immediate) {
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
            delayMs = maxOf(computedDelayMs, minDelayMs)
            scheduledAttempt = reconnectAttempt

            reconnectJob = scope.launch {
                val thisJob = coroutineContext[Job]
                delay(delayMs)
                val shouldProceed = synchronized(stateLock) {
                    isActive && reconnectJob === thisJob && !isClosed && !isIntentionallyClosed && activeCascadeId != null
                }
                if (shouldProceed) {
                    connectionManager?.probeEndpoints(prefs)
                    val stillValid = synchronized(stateLock) {
                        if (isActive && reconnectJob === thisJob && !isClosed && !isIntentionallyClosed && activeCascadeId != null) {
                            reconnectJob = null
                            true
                        } else {
                            false
                        }
                    }
                    if (stillValid) {
                        Log.d("StreamWS", "Attempting reconnection (attempt #$scheduledAttempt, delay=${delayMs}ms)...")
                        startConnection()
                    }
                }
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
