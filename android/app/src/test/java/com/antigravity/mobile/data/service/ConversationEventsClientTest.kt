package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

class ConversationEventsClientTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun parsesHelloAndChangedFrames() {
        assertEquals(ConversationEventFrame("hello", 0), parseConversationEventFrame("""{"type":"hello","rev":0}"""))
        assertEquals(ConversationEventFrame("changed", 7), parseConversationEventFrame("""{"type":"changed","rev":7}""" + "\n"))
    }

    @Test
    fun missingRevDefaultsToZero() {
        assertEquals(ConversationEventFrame("changed", 0), parseConversationEventFrame("""{"type":"changed"}"""))
    }

    @Test
    fun ignoresMalformedOrTypelessFrames() {
        assertNull(parseConversationEventFrame("not json"))
        assertNull(parseConversationEventFrame("""{"rev":3}"""))
        assertNull(parseConversationEventFrame("[]"))
    }

    @Test
    fun unknownFutureFieldsAreIgnored() {
        assertEquals(
            ConversationEventFrame("changed", 2),
            parseConversationEventFrame("""{"type":"changed","rev":2,"cascades":["a","b"]}""")
        )
    }

    @Test
    fun parsesDraftsChangedFrame() {
        val raw = """
            {
              "type": "drafts_changed",
              "rev": 10,
              "ts": 1765000000123,
              "draft": {
                "scopeKey": "conv:cid-99",
                "rev": 4,
                "globalRev": 22,
                "updatedAtMs": 1765000000100,
                "updatedByDeviceId": "mac-1",
                "updatedByDeviceLabel": "Mac Chrome",
                "deleted": false,
                "deletedReason": ""
              }
            }
        """.trimIndent()
        val parsed = parseConversationEventFrame(raw)
        assertEquals("drafts_changed", parsed?.type)
        assertEquals(10L, parsed?.rev)
        assertEquals("conv:cid-99", parsed?.draft?.scopeKey)
        assertEquals(4L, parsed?.draft?.rev)
        assertEquals(22L, parsed?.draft?.globalRev)
        assertEquals("Mac Chrome", parsed?.draft?.updatedByDeviceLabel)
    }

    @Test
    fun parsesUIPreferencesAndConversationOrderChangedFrames() {
        val uiFrame = parseConversationEventFrame("""{"type":"ui_preferences_changed","ts":1765000001000}""")
        assertEquals("ui_preferences_changed", uiFrame?.type)
        assertEquals(1765000001000L, uiFrame?.ts)

        val orderFrame = parseConversationEventFrame("""{"type":"conversation_order_changed","ts":1765000002000}""")
        assertEquals("conversation_order_changed", orderFrame?.type)
        assertEquals(1765000002000L, orderFrame?.ts)
    }

    @Test
    fun heartbeatSilenceWatchdogAbortsZombieSocketAndReconnects() {
        val prefs = PreferencesManager(FakeAppContext(tempFolder.newFolder("silence")))
        val nowMs = AtomicLong(100_000L)
        val probeCount = AtomicInteger(0)
        val sockets = CopyOnWriteArrayList<FakeWebSocket>()
        val client = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "https://r-demo.hk1.multigravity.app" },
            onRelayUnavailable = { probeCount.incrementAndGet() },
            handshakeTimeoutMs = 12_000L,
            initialHelloTimeoutMs = 12_000L,
            heartbeatSilenceTimeoutMs = 20_000L,
            watchdogCheckIntervalMs = 15L,
            healthyReconnectDelayMs = 20L,
            failureReconnectBaseDelayMs = 20L,
            clockMs = { nowMs.get() },
            socketOpener = { _, request, _, listener ->
                FakeWebSocket(request, listener).also { ws ->
                    sockets.add(ws)
                    ws.emitOpen()
                    ws.emitMessage("""{"type":"hello","rev":1,"ts":100000,"desktop":"ok"}""")
                }
            }
        )
        try {
            client.start()
            assertTrue("First socket should connect and support beats", waitUntil {
                sockets.size >= 1 && client.connected.value && client.snapshot.value.supportsBeat
            })

            // Advance virtual clock past 20s heartbeat silence threshold without delivering new frames.
            nowMs.addAndGet(21_000L)

            assertTrue("Watchdog should cancel zombie socket and open reconnect attempt", waitUntil {
                sockets.size >= 2 && sockets[0].cancelled.get()
            })
            assertTrue("Watchdog should request route probe on silence", probeCount.get() >= 1)
            assertTrue("Reconnected socket should restore connected state", waitUntil { client.connected.value })
        } finally {
            client.close()
        }
    }

    @Test
    fun activeBeatsKeepSocketAliveWithoutSpuriousReconnects() {
        val prefs = PreferencesManager(FakeAppContext(tempFolder.newFolder("healthy-beats")))
        val nowMs = AtomicLong(200_000L)
        val probeCount = AtomicInteger(0)
        val sockets = CopyOnWriteArrayList<FakeWebSocket>()
        val client = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "http://192.168.50.10:58900" },
            onRelayUnavailable = { probeCount.incrementAndGet() },
            handshakeTimeoutMs = 12_000L,
            initialHelloTimeoutMs = 12_000L,
            heartbeatSilenceTimeoutMs = 20_000L,
            watchdogCheckIntervalMs = 15L,
            healthyReconnectDelayMs = 20L,
            failureReconnectBaseDelayMs = 20L,
            clockMs = { nowMs.get() },
            socketOpener = { _, request, _, listener ->
                FakeWebSocket(request, listener).also { ws ->
                    sockets.add(ws)
                    ws.emitOpen()
                    ws.emitMessage("""{"type":"hello","rev":1,"ts":200000,"desktop":"ok"}""")
                }
            }
        )
        try {
            client.start()
            assertTrue(waitUntil { sockets.size == 1 && client.connected.value })

            // Simulate 60s of healthy 5s beats.
            repeat(12) {
                nowMs.addAndGet(5_000L)
                sockets[0].emitMessage("""{"type":"beat","rev":1,"ts":${nowMs.get()},"desktop":"ok"}""")
                Thread.sleep(20L)
            }

            assertEquals("Healthy socket should not be reconnected", 1, sockets.size)
            assertFalse("Healthy socket should not be cancelled", sockets[0].cancelled.get())
            assertEquals("Healthy socket should not trigger route probe", 0, probeCount.get())
        } finally {
            client.close()
        }
    }

    @Test
    fun legacyGatewayWithoutBeatsIsNotKilledBySilenceWatchdog() {
        val prefs = PreferencesManager(FakeAppContext(tempFolder.newFolder("legacy")))
        val nowMs = AtomicLong(300_000L)
        val sockets = CopyOnWriteArrayList<FakeWebSocket>()
        val client = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "http://192.168.50.10:58900" },
            handshakeTimeoutMs = 12_000L,
            initialHelloTimeoutMs = 12_000L,
            heartbeatSilenceTimeoutMs = 20_000L,
            watchdogCheckIntervalMs = 15L,
            healthyReconnectDelayMs = 20L,
            failureReconnectBaseDelayMs = 20L,
            clockMs = { nowMs.get() },
            socketOpener = { _, request, _, listener ->
                FakeWebSocket(request, listener).also { ws ->
                    sockets.add(ws)
                    ws.emitOpen()
                    // Legacy hello without `desktop` leaves supportsBeat == false.
                    ws.emitMessage("""{"type":"hello","rev":1}""")
                }
            }
        )
        try {
            client.start()
            assertTrue(waitUntil { sockets.size == 1 && client.connected.value })
            assertFalse(client.snapshot.value.supportsBeat)

            nowMs.addAndGet(120_000L)
            Thread.sleep(80L)

            assertEquals("Legacy gateway without beats must remain connected", 1, sockets.size)
            assertFalse(sockets[0].cancelled.get())
        } finally {
            client.close()
        }
    }

    @Test
    fun missingInitialHelloTriggersWatchdogAndRouteProbe() {
        val prefs = PreferencesManager(FakeAppContext(tempFolder.newFolder("no-hello")))
        val nowMs = AtomicLong(400_000L)
        val probeCount = AtomicInteger(0)
        val sockets = CopyOnWriteArrayList<FakeWebSocket>()
        val client = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "https://r-demo.hk1.multigravity.app" },
            onRelayUnavailable = { probeCount.incrementAndGet() },
            handshakeTimeoutMs = 12_000L,
            initialHelloTimeoutMs = 12_000L,
            heartbeatSilenceTimeoutMs = 20_000L,
            watchdogCheckIntervalMs = 15L,
            healthyReconnectDelayMs = 20L,
            failureReconnectBaseDelayMs = 20L,
            clockMs = { nowMs.get() },
            socketOpener = { _, request, _, listener ->
                FakeWebSocket(request, listener).also { ws ->
                    sockets.add(ws)
                    ws.emitOpen()
                    // Intentionally omit initial `hello` on first socket.
                    if (sockets.size >= 2) {
                        ws.emitMessage("""{"type":"hello","rev":2,"desktop":"ok"}""")
                    }
                }
            }
        )
        try {
            client.start()
            assertTrue(waitUntil { sockets.size == 1 && client.connected.value })

            nowMs.addAndGet(13_000L)

            assertTrue("Missing hello should cancel socket and reconnect", waitUntil {
                sockets.size >= 2 && sockets[0].cancelled.get()
            })
            assertTrue(probeCount.get() >= 1)
        } finally {
            client.close()
        }
    }

    @Test
    fun stalledHandshakeTriggersTimeoutAndReconnects() {
        val prefs = PreferencesManager(FakeAppContext(tempFolder.newFolder("handshake-stall")))
        val nowMs = AtomicLong(500_000L)
        val probeCount = AtomicInteger(0)
        val sockets = CopyOnWriteArrayList<FakeWebSocket>()
        val client = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "http://100.64.12.34:58900" },
            onRelayUnavailable = { probeCount.incrementAndGet() },
            handshakeTimeoutMs = 12_000L,
            initialHelloTimeoutMs = 12_000L,
            heartbeatSilenceTimeoutMs = 20_000L,
            watchdogCheckIntervalMs = 15L,
            healthyReconnectDelayMs = 20L,
            failureReconnectBaseDelayMs = 20L,
            clockMs = { nowMs.get() },
            socketOpener = { _, request, _, listener ->
                FakeWebSocket(request, listener).also { ws ->
                    sockets.add(ws)
                    // First attempt hangs without onOpen; second attempt succeeds.
                    if (sockets.size >= 2) {
                        ws.emitOpen()
                        ws.emitMessage("""{"type":"hello","rev":3,"desktop":"ok"}""")
                    }
                }
            }
        )
        try {
            client.start()
            assertTrue(waitUntil { sockets.size == 1 })

            nowMs.addAndGet(13_000L)

            assertTrue("Handshake timeout should cancel stalled socket and reconnect", waitUntil {
                sockets.size >= 2 && sockets[0].cancelled.get() && client.connected.value
            })
            assertTrue("First failed attempt should request route probe", probeCount.get() >= 1)
        } finally {
            client.close()
        }
    }

    @Test
    fun opportunisticLanProbeIntervalAndEligibilityPolicy() {
        assertEquals(90_000L, ConnectionManager.computeOpportunisticLanIntervalMs(0))
        assertEquals(105_000L, ConnectionManager.computeOpportunisticLanIntervalMs(1))
        assertEquals(120_000L, ConnectionManager.computeOpportunisticLanIntervalMs(2))
        assertEquals(120_000L, ConnectionManager.computeOpportunisticLanIntervalMs(10))

        // Eligible: foreground + paired + direct Wi-Fi + on cloud relay while LAN is configured.
        assertTrue(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = false,
                lanServerUrl = "http://192.168.50.10:58900",
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )

        // Not eligible when backgrounded, on cellular, already on LAN, probing, demo mode, or no LAN configured.
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = false,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = false,
                lanServerUrl = "http://192.168.50.10:58900",
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = false,
                isProbing = false,
                lanServerUrl = "http://192.168.50.10:58900",
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = false,
                lanServerUrl = "http://192.168.50.10:58900/",
                activeServerUrl = "HTTP://192.168.50.10:58900"
            )
        )
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = true,
                lanServerUrl = "http://192.168.50.10:58900",
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = true,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = false,
                lanServerUrl = "http://192.168.50.10:58900",
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )
        assertFalse(
            ConnectionManager.isEligibleForOpportunisticLanProbe(
                isAppForeground = true,
                isPaired = true,
                isDemoMode = false,
                isConnectedToNetwork = true,
                isDirectWifi = true,
                isProbing = false,
                lanServerUrl = null,
                activeServerUrl = "https://r-demo.hk1.multigravity.app"
            )
        )
    }

    private fun waitUntil(timeoutMs: Long = 2_000L, predicate: () -> Boolean): Boolean {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            if (predicate()) return true
            Thread.sleep(10L)
        }
        return predicate()
    }

    private class FakeWebSocket(
        private val req: Request,
        private val listener: WebSocketListener
    ) : WebSocket {
        val cancelled = java.util.concurrent.atomic.AtomicBoolean(false)
        val closed = java.util.concurrent.atomic.AtomicBoolean(false)

        fun emitOpen() {
            val httpUrl = req.url.newBuilder()
                .scheme(if (req.url.scheme == "wss") "https" else "http")
                .build()
            val response = Response.Builder()
                .request(req.newBuilder().url(httpUrl).build())
                .protocol(Protocol.HTTP_1_1)
                .code(101)
                .message("Switching Protocols")
                .build()
            listener.onOpen(this, response)
        }

        fun emitMessage(text: String) {
            listener.onMessage(this, text)
        }

        override fun request(): Request = req
        override fun queueSize(): Long = 0L
        override fun send(text: String): Boolean = !cancelled.get() && !closed.get()
        override fun send(bytes: ByteString): Boolean = !cancelled.get() && !closed.get()
        override fun close(code: Int, reason: String?): Boolean {
            closed.set(true)
            return true
        }
        override fun cancel() {
            cancelled.set(true)
        }
    }

    private class FakeAppContext(private val rootDir: File) : ContextWrapper(null) {
        private val standardPrefs = InMemorySharedPreferences()
        private val filesRoot = File(rootDir, "files").apply { mkdirs() }
        private val cacheRoot = File(rootDir, "cache").apply { mkdirs() }

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = filesRoot
        override fun getCacheDir(): File = cacheRoot
        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences = standardPrefs
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val map = ConcurrentHashMap<String, Any>()

        override fun getAll(): MutableMap<String, *> = HashMap(map)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (map[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (map[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (map[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (map[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (map[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (map[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && map.containsKey(key)
        override fun edit(): SharedPreferences.Editor = InMemoryEditor(map)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}

        private class InMemoryEditor(private val target: ConcurrentHashMap<String, Any>) : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false

            override fun putString(key: String?, value: String?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putStringSet(key: String?, values: MutableSet<String>?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = values?.toSet()
            }
            override fun putInt(key: String?, value: Int): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putLong(key: String?, value: Long): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putFloat(key: String?, value: Float): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putBoolean(key: String?, value: Boolean): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun remove(key: String?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = null
            }
            override fun clear(): SharedPreferences.Editor = apply {
                clearAll = true
            }
            override fun commit(): Boolean {
                apply()
                return true
            }
            override fun apply() {
                if (clearAll) target.clear()
                for ((k, v) in pending) {
                    if (v == null) target.remove(k) else target[k] = v
                }
            }
        }
    }
}
