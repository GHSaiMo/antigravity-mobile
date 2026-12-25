package com.antigravity.mobile.data.service

import android.util.Log
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import com.antigravity.mobile.data.model.DraftChangeEvent
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import kotlin.random.Random

data class SummariesDeltaEvent(
    val baseRev: Long = 0L,
    val upserted: Map<String, JsonObject> = emptyMap(),
    val removed: List<String> = emptyList(),
    val etag: String? = null,
    val archivedCount: Int? = null
)

data class AccountSwitchEvent(
    val email: String? = null,
    val epoch: Long = 0L,
    val reason: String? = null
)

/** One frame of the gateway's `/gateway/events` channel. */
internal data class ConversationEventFrame(
    val type: String,
    val rev: Long,
    val ts: Long? = null,
    /** Desktop language_server state from the gateway: ok / down / unknown. */
    val desktop: String? = null,
    /** Set on `hello` when `?sinceRev=` matches the gateway's current revision. */
    val unchanged: Boolean = false,
    /** Present when `type == "drafts_changed"` for cross-device roaming drafts. */
    val draft: DraftChangeEvent? = null,
    /** Present when `type == "summaries_delta"` for incremental conversation list patches. */
    val summariesDelta: SummariesDeltaEvent? = null,
    /** Present when `type == "account_switched"` or `type == "quota_changed"`. */
    val account: AccountSwitchEvent? = null,
    /** Roaming watermarks emitted on `hello` frames so reconnects never miss state drift when `unchanged == true`. */
    val orderRev: Long? = null,
    val uiPrefsRev: Long? = null,
    val draftsRev: Long? = null,
    val accountEpoch: Long? = null
) {
    /** True for every valid frame type that proves the gateway link is alive. */
    val isHeartbeat: Boolean
        get() = type.isNotBlank()
}

internal fun parseConversationEventFrame(text: String): ConversationEventFrame? = try {
    val obj = Json.parseToJsonElement(text).jsonObject
    val type = (obj["type"] as? JsonPrimitive)?.takeIf { it.isString }?.contentOrNull
    if (type.isNullOrBlank()) null else {
        val draftEvent = (obj["draft"] as? JsonObject)?.let { draftObj ->
            runCatching { JsonConfig.instance.decodeFromJsonElement<DraftChangeEvent>(draftObj) }.getOrNull()
        }
        val deltaEvent = (obj["summariesDelta"] as? JsonObject)?.let { deltaObj ->
            val baseRev = (deltaObj["baseRev"] as? JsonPrimitive)?.longOrNull ?: 0L
            val removed = (deltaObj["removed"] as? JsonArray)
                ?.mapNotNull { el -> (el as? JsonPrimitive)?.contentOrNull?.takeIf { it.isNotEmpty() } }
                ?: emptyList()
            val upserted = LinkedHashMap<String, JsonObject>()
            (deltaObj["upserted"] as? JsonObject)?.forEach { (cid, rawEl) ->
                if (rawEl is JsonObject) {
                    upserted[cid] = rawEl
                }
            }
            val etag = (deltaObj["etag"] as? JsonPrimitive)?.contentOrNull?.takeIf { it.isNotBlank() }
                ?: (obj["etag"] as? JsonPrimitive)?.contentOrNull?.takeIf { it.isNotBlank() }
            val archivedCount = (deltaObj["archivedCount"] as? JsonPrimitive)?.intOrNull
            SummariesDeltaEvent(
                baseRev = baseRev,
                upserted = upserted,
                removed = removed,
                etag = etag,
                archivedCount = archivedCount
            )
        }
        val accountEvent = (obj["account"] as? JsonObject)?.let { accObj ->
            AccountSwitchEvent(
                email = (accObj["email"] as? JsonPrimitive)?.contentOrNull,
                epoch = (accObj["epoch"] as? JsonPrimitive)?.longOrNull ?: 0L,
                reason = (accObj["reason"] as? JsonPrimitive)?.contentOrNull
            )
        }
        ConversationEventFrame(
            type = type,
            rev = (obj["rev"] as? JsonPrimitive)?.longOrNull ?: 0L,
            ts = (obj["ts"] as? JsonPrimitive)?.longOrNull,
            desktop = (obj["desktop"] as? JsonPrimitive)?.contentOrNull,
            unchanged = (obj["unchanged"] as? JsonPrimitive)?.booleanOrNull ?: false,
            draft = draftEvent,
            summariesDelta = deltaEvent,
            account = accountEvent,
            orderRev = (obj["orderRev"] as? JsonPrimitive)?.longOrNull,
            uiPrefsRev = (obj["uiPrefsRev"] as? JsonPrimitive)?.longOrNull,
            draftsRev = (obj["draftsRev"] as? JsonPrimitive)?.longOrNull,
            accountEpoch = (obj["accountEpoch"] as? JsonPrimitive)?.longOrNull
        )
    }
} catch (_: Exception) {
    null
}

/**
 * Listens for conversation-list change hints from the gateway so the list screen does not have to
 * poll every few seconds. Every `hello` (connect/reconnect) and `changed` frame emits on [changes];
 * the owner then refetches the list through the normal list API. [connected] tells the owner when
 * it may relax its own polling, and flips back to false as soon as the socket is lost.
 *
 * Gateways without `/gateway/events` simply never connect (the handshake fails and backs off), so
 * callers keep their existing polling in that case.
 */
class ConversationEventsClient(
    private val prefs: PreferencesManager,
    private val baseUrlProvider: () -> String?,
    private val onRelayUnavailable: (() -> Unit)? = null,
    internal val handshakeTimeoutMs: Long = DEFAULT_HANDSHAKE_TIMEOUT_MS,
    internal val initialHelloTimeoutMs: Long = DEFAULT_INITIAL_HELLO_TIMEOUT_MS,
    internal val heartbeatSilenceTimeoutMs: Long = DEFAULT_HEARTBEAT_SILENCE_TIMEOUT_MS,
    internal val watchdogCheckIntervalMs: Long = DEFAULT_WATCHDOG_CHECK_INTERVAL_MS,
    internal val healthyReconnectDelayMs: Long = 1_000L,
    internal val failureReconnectBaseDelayMs: Long = 2_500L,
    internal val clockMs: () -> Long = { System.currentTimeMillis() },
    internal val socketOpener: ((OkHttpClient, Request, PreferencesManager, WebSocketListener) -> WebSocket)? = null
) {
    private val connectionPool: okhttp3.ConnectionPool
        get() = SharedOkHttpClient.connectionPool
    private val client = SharedOkHttpClient.newBuilder()
        .pingInterval(30, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS) // infinite for websockets
        .addInterceptor(CloudflareEdgeFallbackInterceptor(SharedOkHttpClient.connectionPool))
        .addInterceptor(LanCleartextSecurityInterceptor())
        .build()

    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private var runJob: Job? = null
    private var webSocket: WebSocket? = null
    @Volatile private var activeSessionGen: Long = 0L
    @Volatile private var lastRev: Long = 0L
    @Volatile private var lastHost: String? = null
    @Volatile private var hasSeenHello: Boolean = false
    @Volatile private var lastOrderRev: Long = 0L
    @Volatile private var lastUiPrefsRev: Long = 0L
    @Volatile private var lastDraftsRev: Long = 0L
    @Volatile private var lastAccountEpoch: Long = 0L

    private val _connected = MutableStateFlow(false)
    val connected: StateFlow<Boolean> = _connected.asStateFlow()

    private val _changes = MutableSharedFlow<Unit>(extraBufferCapacity = 1, onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST)
    val changes: SharedFlow<Unit> = _changes.asSharedFlow()

    private val _draftChanges = MutableSharedFlow<DraftChangeEvent>(
        extraBufferCapacity = 32,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val draftChanges: SharedFlow<DraftChangeEvent> = _draftChanges.asSharedFlow()

    private val _draftsRefreshNeeded = MutableSharedFlow<Unit>(
        extraBufferCapacity = 1,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val draftsRefreshNeeded: SharedFlow<Unit> = _draftsRefreshNeeded.asSharedFlow()

    private val _uiPreferencesChanges = MutableSharedFlow<Unit>(
        extraBufferCapacity = 1,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val uiPreferencesChanges: SharedFlow<Unit> = _uiPreferencesChanges.asSharedFlow()

    private val _conversationOrderChanges = MutableSharedFlow<Unit>(
        extraBufferCapacity = 1,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val conversationOrderChanges: SharedFlow<Unit> = _conversationOrderChanges.asSharedFlow()

    private val _summariesDeltas = MutableSharedFlow<SummariesDeltaEvent>(
        extraBufferCapacity = 32,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val summariesDeltas: SharedFlow<SummariesDeltaEvent> = _summariesDeltas.asSharedFlow()

    private val _accountSwitches = MutableSharedFlow<AccountSwitchEvent>(
        extraBufferCapacity = 8,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val accountSwitches: SharedFlow<AccountSwitchEvent> = _accountSwitches.asSharedFlow()

    private val _quotaChanges = MutableSharedFlow<AccountSwitchEvent>(
        extraBufferCapacity = 8,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST
    )
    val quotaChanges: SharedFlow<AccountSwitchEvent> = _quotaChanges.asSharedFlow()

    private val _snapshot = MutableStateFlow(LinkSnapshot())
    /** Heartbeat facts for the connection dot in the home quota bar. */
    val snapshot: StateFlow<LinkSnapshot> = _snapshot.asStateFlow()

    private val demoListListener: () -> Unit = {
        if (DemoGateway.isEnabled) {
            _changes.tryEmit(Unit)
        }
    }

    /** Drops the current socket (if any) and reconnects immediately. */
    @Synchronized
    fun reconnect() {
        if (!_snapshot.value.started) return
        stop(forceCancel = true)
        start()
    }

    /** Foreground check: reconnect right away when the heartbeat went stale instead of trusting an old green dot. */
    @Synchronized
    fun reconnectIfStale(maxAgeMs: Long = LinkHealth.ATTENTION_AFTER_MS) {
        val s = _snapshot.value
        if (!s.started) return
        val last = s.lastBeatAtMs
        if (!s.connected || (s.supportsBeat && last != null && clockMs() - last > maxAgeMs)) reconnect()
    }

    private enum class SessionOutcome {
        HEALTHY_CLOSED,
        FAILED_OR_PREMATURE,
        AUTH_REJECTED
    }

    @Synchronized
    fun start() {
        if (!scope.isActive) return
        if (prefs.isDemoMode || DemoGateway.isEnabled) {
            runJob?.cancel()
            runJob = null
            val now = clockMs()
            _connected.value = true
            _snapshot.value = LinkSnapshot(
                started = true,
                connected = true,
                hasEverConnected = true,
                supportsBeat = false,
                lastBeatAtMs = now,
                startedAtMs = now,
                desktop = "ok"
            )
            DemoGateway.addListListener(demoListListener)
            scope.launch {
                delay(50L)
                if (DemoGateway.isEnabled) {
                    _changes.tryEmit(Unit)
                }
            }
            return
        }
        if (runJob?.isActive == true) return
        _snapshot.update { it.copy(started = true, startedAtMs = clockMs()) }
        runJob = scope.launch {
            var attempt = 0
            while (isActive) {
                val attemptNotifiedRouteProbe = java.util.concurrent.atomic.AtomicBoolean(false)
                val attemptRetryAfterMs = java.util.concurrent.atomic.AtomicLong(0L)
                when (connectOnce(attemptNotifiedRouteProbe, attemptRetryAfterMs)) {
                    SessionOutcome.AUTH_REJECTED -> {
                        stop()
                        break
                    }
                    SessionOutcome.HEALTHY_CLOSED -> {
                        attempt = 0
                        val jitter = (healthyReconnectDelayMs * (0.75 + Random.nextDouble() * 0.50)).toLong().coerceAtLeast(10L)
                        delay(jitter)
                    }
                    SessionOutcome.FAILED_OR_PREMATURE -> {
                        attempt = (attempt + 1).coerceAtMost(6)
                        if (!attemptNotifiedRouteProbe.get() && (attempt == 1 || attempt % 2 == 1)) {
                            onRelayUnavailable?.invoke()
                        }
                        val baseMs = (failureReconnectBaseDelayMs * (1 shl (attempt - 1).coerceAtLeast(0))).coerceAtMost(60_000L)
                        val backoffMs = (baseMs * (0.75 + Random.nextDouble() * 0.50)).toLong().coerceAtLeast(10L)
                        val delayMs = maxOf(backoffMs, attemptRetryAfterMs.get())
                        delay(delayMs)
                    }
                }
            }
        }
    }

    @Synchronized
    fun stop(forceCancel: Boolean = false) {
        activeSessionGen++
        DemoGateway.removeListListener(demoListListener)
        runJob?.cancel()
        runJob = null
        try {
            if (forceCancel) {
                webSocket?.cancel()
            } else {
                webSocket?.close(1000, "stop")
            }
        } catch (_: Exception) {}
        webSocket = null
        _connected.value = false
        _snapshot.update { it.copy(started = false, connected = false) }
    }

    fun close() {
        stop(forceCancel = true)
        scope.cancel()
    }

    internal fun isScopeActiveForTest(): Boolean = scope.isActive

    /** Runs one socket until it closes or a foreground watchdog aborts a half-open zombie link. */
    private suspend fun connectOnce(
        attemptNotifiedRouteProbe: java.util.concurrent.atomic.AtomicBoolean,
        attemptRetryAfterMs: java.util.concurrent.atomic.AtomicLong
    ): SessionOutcome {
        val base = baseUrlProvider()?.trimEnd('/') ?: return SessionOutcome.FAILED_OR_PREMATURE
        val scheme = if (base.startsWith("https://", ignoreCase = true)) "wss" else "ws"
        val hostPart = base.substringAfter("://")
        if (lastHost != null && lastHost != hostPart) {
            lastRev = 0L
            hasSeenHello = false
            lastOrderRev = 0L
            lastUiPrefsRev = 0L
            lastDraftsRev = 0L
            lastAccountEpoch = 0L
        }
        lastHost = hostPart
        val langTag = DeviceTitleTargetLanguage.current().bcp47Tag
        val encodedLang = URLEncoder.encode(langTag, "UTF-8")
        val baseParams = "lang=$encodedLang&delta=1&excludeArchived=1&beatSec=15"
        val query = if (lastRev > 0L) "?sinceRev=$lastRev&$baseParams" else "?$baseParams"
        val url = "$scheme://$hostPart/gateway/events$query"

        val cleanHost = ConnectionManager.extractHost(base)
        val request = try {
            val builder = Request.Builder()
                .url(url)
                .header("Accept-Language", langTag)
            prefs.deviceToken?.takeIf { it.isNotBlank() }?.let { token ->
                builder.header("Authorization", "Bearer $token")
                builder.header("x-device-token", token)
            }
            builder.build()
        } catch (e: IllegalArgumentException) {
            Log.w("ConvEvents", "Invalid events WebSocket URL: ${e.message}")
            return SessionOutcome.FAILED_OR_PREMATURE
        }

        val startedAttemptAtMs = clockMs()
        val done = CompletableDeferred<SessionOutcome>()
        val opened = java.util.concurrent.atomic.AtomicBoolean(false)
        val openedAtMs = java.util.concurrent.atomic.AtomicLong(0L)
        val lastSessionFrameAtMs = java.util.concurrent.atomic.AtomicLong(0L)
        val receivedValidFrame = java.util.concurrent.atomic.AtomicBoolean(false)
        val callerCtx = currentCoroutineContext()
        val gen = synchronized(this) {
            if (!callerCtx.isActive || runJob?.isActive != true) {
                return SessionOutcome.FAILED_OR_PREMATURE
            }
            ++activeSessionGen
        }
        val listener = object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (gen != activeSessionGen) {
                    runCatching { webSocket.cancel() }
                    done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                    return
                }
                val now = clockMs()
                opened.set(true)
                openedAtMs.set(now)
                lastSessionFrameAtMs.compareAndSet(0L, now)
                _connected.value = true
                _snapshot.update { it.copy(connected = true, hasEverConnected = true) }
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                if (gen != activeSessionGen) return
                val frame = parseConversationEventFrame(text) ?: return
                val now = clockMs()
                receivedValidFrame.set(true)
                lastSessionFrameAtMs.set(now)
                if (frame.rev > 0L) {
                    lastRev = frame.rev
                }
                if (frame.isHeartbeat) {
                    _snapshot.update {
                        it.copy(
                            lastBeatAtMs = now,
                            beatCount = it.beatCount + 1,
                            supportsBeat = it.supportsBeat || frame.desktop != null || frame.type == "beat",
                            desktop = frame.desktop ?: it.desktop
                        )
                    }
                }
                if (frame.type == "hello") {
                    val incomingOrderRev = frame.orderRev ?: 0L
                    val incomingUiPrefsRev = frame.uiPrefsRev ?: 0L
                    val incomingDraftsRev = frame.draftsRev ?: 0L
                    val incomingAccountEpoch = frame.accountEpoch ?: 0L
                    if (!hasSeenHello) {
                        hasSeenHello = true
                        if (incomingOrderRev > lastOrderRev) lastOrderRev = incomingOrderRev
                        if (incomingUiPrefsRev > lastUiPrefsRev) lastUiPrefsRev = incomingUiPrefsRev
                        if (incomingDraftsRev > lastDraftsRev) lastDraftsRev = incomingDraftsRev
                        if (incomingAccountEpoch > 0L) lastAccountEpoch = incomingAccountEpoch
                    } else {
                        // Even when `unchanged == true`, any advanced roaming watermark triggers its refresh flow.
                        if (incomingOrderRev > lastOrderRev) {
                            lastOrderRev = incomingOrderRev
                            _conversationOrderChanges.tryEmit(Unit)
                        }
                        if (incomingUiPrefsRev > lastUiPrefsRev) {
                            lastUiPrefsRev = incomingUiPrefsRev
                            _uiPreferencesChanges.tryEmit(Unit)
                        }
                        if (incomingDraftsRev > lastDraftsRev) {
                            lastDraftsRev = incomingDraftsRev
                            _draftsRefreshNeeded.tryEmit(Unit)
                        }
                        if (incomingAccountEpoch > 0L && incomingAccountEpoch != lastAccountEpoch) {
                            lastAccountEpoch = incomingAccountEpoch
                            _accountSwitches.tryEmit(AccountSwitchEvent(epoch = incomingAccountEpoch, reason = "hello_watermark"))
                        }
                    }
                }
                if (frame.type == "changed" || (frame.type == "hello" && !frame.unchanged)) {
                    _changes.tryEmit(Unit)
                }
                if (frame.type == "summaries_delta" && frame.summariesDelta != null) {
                    _summariesDeltas.tryEmit(frame.summariesDelta)
                }
                if (frame.type == "account_switched") {
                    val ev = frame.account ?: AccountSwitchEvent()
                    if (ev.epoch > 0L) lastAccountEpoch = ev.epoch
                    _accountSwitches.tryEmit(ev)
                }
                if (frame.type == "quota_changed") {
                    _quotaChanges.tryEmit(frame.account ?: AccountSwitchEvent())
                }
                if (frame.type == "drafts_changed" && frame.draft != null) {
                    if (frame.draft.globalRev > lastDraftsRev) lastDraftsRev = frame.draft.globalRev
                    _draftChanges.tryEmit(frame.draft)
                }
                if (frame.type == "ui_preferences_changed") {
                    frame.uiPrefsRev?.takeIf { it > lastUiPrefsRev }?.let { lastUiPrefsRev = it }
                    _uiPreferencesChanges.tryEmit(Unit)
                }
                if (frame.type == "conversation_order_changed") {
                    frame.orderRev?.takeIf { it > lastOrderRev }?.let { lastOrderRev = it }
                    _conversationOrderChanges.tryEmit(Unit)
                }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(1000, null)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (gen != activeSessionGen) {
                    done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                    return
                }
                if (E2eeCrypto.isWsE2eeAuthCloseReason(code, reason)) {
                    done.complete(SessionOutcome.AUTH_REJECTED)
                    return
                }
                val isOpen = opened.get()
                val tOpen = openedAtMs.get()
                val livedLongEnough = isOpen && tOpen > 0L && (clockMs() - tOpen) >= 15_000L
                val outcome = if (isOpen && (receivedValidFrame.get() || livedLongEnough)) {
                    SessionOutcome.HEALTHY_CLOSED
                } else {
                    SessionOutcome.FAILED_OR_PREMATURE
                }
                done.complete(outcome)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                if (gen != activeSessionGen) {
                    done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                    return
                }
                val httpCode = response?.code ?: 0
                Log.d("ConvEvents", "events socket ended (http=$httpCode): ${t.message}")
                if (httpCode == 403) {
                    val snippet = try {
                        response?.peekBody(512)?.string().orEmpty()
                    } catch (_: Exception) {
                        ""
                    }
                    if (CloudflareOptimizedDns.isError1034Body(snippet)) {
                        CloudflareOptimizedDns.reportEdgeRestricted()
                        connectionPool.evictAll()
                        done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                        return
                    }
                }
                val isCfAccessBlocked = response != null && CloudflareAccessAuth.isCloudflareAccessRejection(response)
                if (isCfAccessBlocked) {
                    Log.w("ConvEvents", "Cloudflare Access rejected events WebSocket upgrade (http=$httpCode)")
                    attemptNotifiedRouteProbe.set(true)
                    onRelayUnavailable?.invoke()
                    done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                    return
                }
                if (httpCode == 401 || httpCode == 403) {
                    done.complete(SessionOutcome.AUTH_REJECTED)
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
                        attemptRetryAfterMs.set(retrySec * 1000L)
                        attemptNotifiedRouteProbe.set(true)
                        done.complete(SessionOutcome.FAILED_OR_PREMATURE)
                        return
                    }
                }
                if (httpCode == 426 && E2eeCrypto.isReady(prefs)) {
                    val targetHost = cleanHost.ifEmpty { hostPart }
                    E2eeCrypto.markHostRequiresE2ee(targetHost)
                    GatewayProfileStore.sharedOrNull()?.markActiveE2eeHost(targetHost)
                    done.complete(SessionOutcome.HEALTHY_CLOSED)
                    return
                }
                if (httpCode == 502 || httpCode == 503 || httpCode == 530) {
                    attemptNotifiedRouteProbe.set(true)
                    onRelayUnavailable?.invoke()
                }
                val isOpen = opened.get()
                val tOpen = openedAtMs.get()
                val livedLongEnough = isOpen && tOpen > 0L && (clockMs() - tOpen) >= 15_000L
                val outcome = if (isOpen && (receivedValidFrame.get() || livedLongEnough)) {
                    SessionOutcome.HEALTHY_CLOSED
                } else {
                    SessionOutcome.FAILED_OR_PREMATURE
                }
                done.complete(outcome)
            }
        }
        val opener = socketOpener ?: E2eeWebSocketHelper::openWebSocket
        val ws = opener(client, request, prefs, listener)
        val installed = synchronized(this) {
            if (gen == activeSessionGen && callerCtx.isActive) {
                webSocket = ws
                true
            } else {
                false
            }
        }
        if (!installed) {
            runCatching { ws.cancel() }
            return SessionOutcome.FAILED_OR_PREMATURE
        }

        // Active foreground watchdog: aborts stalled handshakes, missing initial `hello`, and
        // half-open zombie sockets (e.g. Tailscale/VPN/relay tunnels where frames stop arriving).
        val watchdogJob = scope.launch {
            while (isActive && !done.isCompleted) {
                delay(watchdogCheckIntervalMs)
                if (!isActive || done.isCompleted) break
                val now = clockMs()
                if (!opened.get()) {
                    val waitMs = now - startedAttemptAtMs
                    if (waitMs >= handshakeTimeoutMs) {
                        Log.w("ConvEvents", "Handshake watchdog timed out (${waitMs}ms), aborting attempt")
                        DiagnosticLogStore.record(
                            "EventsWS",
                            "Handshake watchdog timed out (${waitMs / 1000}s), forcing reconnect",
                            level = "WARN"
                        )
                        if (done.complete(SessionOutcome.FAILED_OR_PREMATURE)) {
                            runCatching { ws.cancel() }
                        }
                        break
                    }
                    continue
                }

                val tOpen = openedAtMs.get()
                if (tOpen <= 0L) continue

                if (!receivedValidFrame.get()) {
                    val elapsed = now - tOpen
                    if (elapsed >= initialHelloTimeoutMs) {
                        Log.w("ConvEvents", "No initial hello frame after ${elapsed}ms, forcing reconnect")
                        DiagnosticLogStore.record(
                            "EventsWS",
                            "No initial hello frame after ${elapsed / 1000}s, forcing reconnect",
                            level = "WARN"
                        )
                        attemptNotifiedRouteProbe.set(true)
                        onRelayUnavailable?.invoke()
                        if (done.complete(SessionOutcome.FAILED_OR_PREMATURE)) {
                            runCatching { ws.cancel() }
                        }
                        break
                    }
                    continue
                }

                if (_snapshot.value.supportsBeat) {
                    val refMs = maxOf(tOpen, lastSessionFrameAtMs.get())
                    val silentMs = now - refMs
                    if (silentMs >= heartbeatSilenceTimeoutMs) {
                        Log.w("ConvEvents", "Heartbeat silence watchdog triggered (${silentMs}ms without frames), forcing reconnect")
                        DiagnosticLogStore.record(
                            "EventsWS",
                            "Heartbeat silence (${silentMs / 1000}s without frames), forcing reconnect",
                            level = "WARN"
                        )
                        attemptNotifiedRouteProbe.set(true)
                        onRelayUnavailable?.invoke()
                        if (done.complete(SessionOutcome.HEALTHY_CLOSED)) {
                            runCatching { ws.cancel() }
                        }
                        break
                    }
                }
            }
        }

        return try {
            done.await()
        } finally {
            watchdogJob.cancel()
            val wasCurrent = synchronized(this) {
                if (webSocket === ws) {
                    webSocket = null
                    true
                } else {
                    false
                }
            }
            if (!done.isCompleted) {
                runCatching { ws.cancel() }
            }
            if (wasCurrent) {
                _connected.value = false
                _snapshot.update { it.copy(connected = false) }
            }
        }
    }

    companion object {
        internal const val DEFAULT_HANDSHAKE_TIMEOUT_MS = 12_000L
        internal const val DEFAULT_INITIAL_HELLO_TIMEOUT_MS = 12_000L
        // Aligned with beatSec=15 (> LinkHealth.ATTENTION_AFTER_MS = 34s) to avoid false silence disconnects.
        internal const val DEFAULT_HEARTBEAT_SILENCE_TIMEOUT_MS = 35_000L
        internal const val DEFAULT_WATCHDOG_CHECK_INTERVAL_MS = 5_000L
    }
}
