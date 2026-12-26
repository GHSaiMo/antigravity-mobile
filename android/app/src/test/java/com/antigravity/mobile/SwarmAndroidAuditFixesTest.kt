package com.antigravity.mobile

import android.content.ComponentCallbacks2
import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import android.net.Uri
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import com.antigravity.mobile.data.model.CachedChatSession
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.DesktopWorkbenchLoopbackProxy
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.LiveActivityNotificationManager
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.ui.components.DeferredCloseGate
import com.antigravity.mobile.ui.components.GestureGuideCacheStore
import com.antigravity.mobile.ui.components.extractNonNullClipItems
import com.antigravity.mobile.ui.components.extractSidecarFilePickerUris
import com.antigravity.mobile.ui.viewmodel.ChatScrollBookmark
import com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore
import com.antigravity.mobile.ui.viewmodel.ChatViewModel
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.MessageDeliveryStatus
import com.antigravity.mobile.ui.viewmodel.initSession
import com.antigravity.mobile.ui.viewmodel.prepareSession
import com.antigravity.mobile.ui.viewmodel.resetForGatewaySwitchImpl
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

class SwarmAndroidAuditFixesTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun setUp() {
        GatewayRuntimeState.sync(null, emptyList())
        ChatViewModel.activeOpenCascadeId = null
        ApiClient.currentCascadeId = null
        ChatScrollBookmarkStore.clearAll()
        DemoGateway.isEnabled = false
    }

    @After
    fun tearDown() {
        DemoGateway.isEnabled = false
        ChatViewModel.activeOpenCascadeId = null
        ApiClient.currentCascadeId = null
        ChatScrollBookmarkStore.clearAll()
    }

    // -------------------------------------------------------------------------
    // 1. DocumentPreviewSheet: DeferredCloseGate (TOCTOU FD / ZipFile leak fix)
    // -------------------------------------------------------------------------

    @Test
    fun deferredCloseGate_closesImmediatelyWhenIdleAndRejectsPostCloseEntries() {
        val closeCount = AtomicInteger(0)
        val gate = DeferredCloseGate { closeCount.incrementAndGet() }

        assertFalse(gate.isClosed)
        assertTrue(gate.tryEnter())
        gate.exit()
        assertEquals(0, closeCount.get())

        gate.close()
        assertTrue(gate.isClosed)
        assertEquals(1, closeCount.get())

        // Idempotent repeated close & post-close tryEnter must reject.
        gate.close()
        assertEquals(1, closeCount.get())
        assertFalse(gate.tryEnter())
    }

    @Test
    fun deferredCloseGate_neverLeaksOrClosesPrematurelyUnderHeavyConcurrency() {
        val activeReaders = AtomicInteger(0)
        val closedWhileActive = AtomicBoolean(false)
        val closeCount = AtomicInteger(0)
        val gate = DeferredCloseGate {
            if (activeReaders.get() != 0) {
                closedWhileActive.set(true)
            }
            closeCount.incrementAndGet()
        }

        val workerCount = 24
        val enteredLatch = CountDownLatch(workerCount)
        val releaseLatch = CountDownLatch(1)
        val doneLatch = CountDownLatch(workerCount)
        val pool = Executors.newFixedThreadPool(workerCount)
        try {
            repeat(workerCount) {
                pool.execute {
                    try {
                        if (gate.tryEnter()) {
                            activeReaders.incrementAndGet()
                            enteredLatch.countDown()
                            releaseLatch.await(5, TimeUnit.SECONDS)
                            activeReaders.decrementAndGet()
                            gate.exit()
                        } else {
                            enteredLatch.countDown()
                        }
                    } finally {
                        doneLatch.countDown()
                    }
                }
            }

            assertTrue("All workers should enter", enteredLatch.await(5, TimeUnit.SECONDS))
            // Close while all 24 readers are inside: must defer without closing prematurely.
            gate.close()
            assertTrue(gate.isClosed)
            assertEquals("onClose must not fire while readers are active", 0, closeCount.get())
            assertFalse("tryEnter must reject once closed", gate.tryEnter())

            // Release all workers; last worker exiting must trigger onClose exactly once.
            releaseLatch.countDown()
            assertTrue("All workers should finish", doneLatch.await(5, TimeUnit.SECONDS))
            assertFalse("onClose must never run while any reader is active", closedWhileActive.get())
            assertEquals("onClose must execute exactly once after last reader exits", 1, closeCount.get())
        } finally {
            pool.shutdownNow()
        }
    }

    // -------------------------------------------------------------------------
    // 2. SidecarBrowserSheet: nullable ClipData.Item.uri NPE fix
    // -------------------------------------------------------------------------

    @Test
    fun sidecarFilePickerUris_filtersNullClipItemsAndHandlesFallbacks() {
        val u1 = "content://com.example/doc/1"
        val u2 = "content://com.example/doc/2"
        val filtered = extractNonNullClipItems(listOf(null, u1, null, u2), fallbackItem = null)
        assertEquals(listOf(u1, u2), filtered)

        // All-null clip items must return null rather than throwing NPE or empty list.
        assertNull(extractNonNullClipItems<String>(listOf(null, null), fallbackItem = u1))

        // Empty clip falls back to single data URI.
        assertEquals(listOf(u1), extractNonNullClipItems(emptyList(), fallbackItem = u1))
        assertNull(extractNonNullClipItems<String>(emptyList(), fallbackItem = null))

        // Null Intent returns null safely.
        assertNull(extractSidecarFilePickerUris(null))
    }

    // -------------------------------------------------------------------------
    // 3. DesktopWorkbenchLoopbackProxy: origin-form target, header validation, WS close unblock
    // -------------------------------------------------------------------------

    @Test
    fun loopbackProxy_validatesOriginFormTargetAndHeaderValuesStrictly() {
        assertTrue(DesktopWorkbenchLoopbackProxy.isSafeOriginFormTarget("/"))
        assertTrue(DesktopWorkbenchLoopbackProxy.isSafeOriginFormTarget("/c/abc-123?view=desktop&embed=app"))
        assertTrue(DesktopWorkbenchLoopbackProxy.isSafeOriginFormTarget("/api/v1/status"))
        assertTrue(DesktopWorkbenchLoopbackProxy.isPathAllowedByScope("/c/abc-123", null))

        val invalidTargets = listOf(
            "",
            "//evil.com/steal",
            "http://evil.com/steal",
            "https://evil.com/steal",
            "@evil.com/steal",
            "/foo#frag",
            "/foo\\bar",
            "/foo\r\nX-Inject: 1",
            "/foo\u0000bar",
            "/foo bar",
            "/foo\u007fbar"
        )
        for (bad in invalidTargets) {
            assertFalse("Expected origin-form rejection for '$bad'", DesktopWorkbenchLoopbackProxy.isSafeOriginFormTarget(bad))
            assertFalse("Expected unmounted scope rejection for '$bad'", DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(bad, null))
        }

        assertFalse(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("application/json; charset=utf-8"))
        assertFalse(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("val\twith-tab"))
        assertTrue(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("bad\r\nEvil: 1"))
        assertTrue(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("bad\u0000val"))
        assertTrue(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("bad\u0007val"))
        assertTrue(DesktopWorkbenchLoopbackProxy.hasForbiddenHeaderValueChars("bad\u007fval"))

        // Multi-Cookie header combining (RFC 9110 §5.3)
        val combined = DesktopWorkbenchLoopbackProxy.combineCookieHeaderValues(
            listOf("a=1", " ${DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME}=sec99 ", "b=2")
        )
        assertEquals("a=1; ${DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME}=sec99; b=2", combined)
        assertEquals(
            "sec99",
            DesktopWorkbenchLoopbackProxy.extractCookieValue(combined, DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME)
        )
    }

    @Test
    fun loopbackProxy_rejectsMalformedTargetAndHeadersWith400AndUnblocksWsOnUpstreamClose() {
        val ctx = FakeContext(tempFolder.newFolder("loopback-proxy-sec"))
        val prefs = PreferencesManager(ctx)

        // Spin up a tiny mock upstream server that speaks WebSocket handshake and immediately closes.
        val upstreamServer = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val upstreamPort = upstreamServer.localPort
        val upstreamExec = Executors.newSingleThreadExecutor()
        upstreamExec.execute {
            try {
                while (!upstreamServer.isClosed) {
                    val sock = try {
                        upstreamServer.accept()
                    } catch (_: Exception) {
                        break
                    }
                    try {
                        sock.soTimeout = 3_000
                        val reader = BufferedReader(InputStreamReader(sock.getInputStream(), Charsets.ISO_8859_1))
                        var wsKey: String? = null
                        while (true) {
                            val line = reader.readLine() ?: break
                            if (line.isEmpty()) break
                            if (line.lowercase().startsWith("sec-websocket-key:")) {
                                wsKey = line.substringAfter(':').trim()
                            }
                        }
                        if (wsKey != null) {
                            val accept = DesktopWorkbenchLoopbackProxy.computeWebSocketAccept(wsKey)
                            val out = sock.getOutputStream()
                            val resp = "HTTP/1.1 101 Switching Protocols\r\n" +
                                "Upgrade: websocket\r\n" +
                                "Connection: Upgrade\r\n" +
                                "Sec-WebSocket-Accept: $accept\r\n\r\n"
                            out.write(resp.toByteArray(Charsets.US_ASCII))
                            out.flush()
                            // Immediately send WS Close frame (1000) and close upstream socket.
                            out.write(DesktopWorkbenchLoopbackProxy.encodeServerWsFrame(0x8, byteArrayOf(0x03, 0xE8.toByte())))
                            out.flush()
                        }
                    } catch (_: Exception) {
                    } finally {
                        runCatching { sock.close() }
                    }
                }
            } finally {
                runCatching { upstreamServer.close() }
            }
        }

        prefs.gatewayBaseUrl = "http://127.0.0.1:$upstreamPort"
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val proxy = DesktopWorkbenchLoopbackProxy(
            apiClient = apiClient,
            prefs = prefs,
            connectionManager = null
        )
        try {
            assertTrue(proxy.ensureStarted())
            val port = proxy.port
            assertTrue(port > 0)
            val bootUrl = proxy.bootstrapUrl()!!
            val secret = bootUrl.substringAfter("s=").substringBefore("&")

            // 1. Malformed absolute/protocol-relative target in unmounted Desktop mode -> 400 Bad Request
            Socket("127.0.0.1", port).use { sock ->
                sock.soTimeout = 3_000
                val req = "GET //evil.com/steal HTTP/1.1\r\n" +
                    "Host: 127.0.0.1:$port\r\n" +
                    "Cookie: ${DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME}=$secret\r\n\r\n"
                sock.getOutputStream().write(req.toByteArray(Charsets.ISO_8859_1))
                sock.getOutputStream().flush()
                val statusLine = BufferedReader(InputStreamReader(sock.getInputStream(), Charsets.ISO_8859_1)).readLine()
                assertNotNull(statusLine)
                assertTrue("Expected 400 Bad Request, got: $statusLine", statusLine!!.startsWith("HTTP/1.1 400"))
            }

            // 2. Malformed client header name -> 400 Bad Request (no uncaught IllegalArgumentException)
            Socket("127.0.0.1", port).use { sock ->
                sock.soTimeout = 3_000
                val req = "GET /api/ping HTTP/1.1\r\n" +
                    "Host: 127.0.0.1:$port\r\n" +
                    "Cookie: ${DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME}=$secret\r\n" +
                    "Bad Header: value\r\n\r\n"
                sock.getOutputStream().write(req.toByteArray(Charsets.ISO_8859_1))
                sock.getOutputStream().flush()
                val statusLine = BufferedReader(InputStreamReader(sock.getInputStream(), Charsets.ISO_8859_1)).readLine()
                assertNotNull(statusLine)
                assertTrue("Expected 400 Bad Request for malformed header, got: $statusLine", statusLine!!.startsWith("HTTP/1.1 400"))
            }

            // 3. Stalled WS client must observe EOF promptly when upstream closes (proves proxy closes
            //    local socket and does not hang a worker thread forever with soTimeout=0).
            Socket("127.0.0.1", port).use { sock ->
                sock.soTimeout = 3_000
                val req = "GET /ws/test HTTP/1.1\r\n" +
                    "Host: 127.0.0.1:$port\r\n" +
                    "Origin: http://127.0.0.1:$port\r\n" +
                    "Cookie: ${DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME}=$secret\r\n" +
                    "Upgrade: websocket\r\n" +
                    "Connection: Upgrade\r\n" +
                    "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
                    "Sec-WebSocket-Version: 13\r\n\r\n"
                sock.getOutputStream().write(req.toByteArray(Charsets.ISO_8859_1))
                sock.getOutputStream().flush()

                // Read HTTP 101 headers, then keep reading until EOF without ever closing client side.
                val input = sock.getInputStream()
                val rawHeader = StringBuilder()
                while (!rawHeader.endsWith("\r\n\r\n")) {
                    val ch = input.read()
                    assertTrue("Expected 101 response headers before EOF", ch >= 0)
                    rawHeader.append(ch.toChar())
                }
                assertTrue("Expected 101 Switching Protocols", rawHeader.toString().startsWith("HTTP/1.1 101"))

                val drainBuf = ByteArray(1024)
                var reachedEof = false
                val deadline = System.currentTimeMillis() + 3_000L
                while (System.currentTimeMillis() < deadline) {
                    val n = input.read(drainBuf)
                    if (n < 0) {
                        reachedEof = true
                        break
                    }
                }
                assertTrue("Proxy must close local WS socket promptly after upstream close", reachedEof)
            }
        } finally {
            proxy.stop()
            runCatching { upstreamServer.close() }
            upstreamExec.shutdownNow()
        }
    }

    // -------------------------------------------------------------------------
    // 4. CacheManager: namespace isolation & bounded sessionTitleCache LRU
    // -------------------------------------------------------------------------

    @Test
    fun cacheManager_boundsSessionTitleCacheAndIsolatesNamespaces() {
        val ctx = FakeContext(tempFolder.newFolder("cache-mgr-isolation"))
        val cm = CacheManager(ctx)

        // 1. Switch to namespace A, save session, flush sync, switch to namespace B.
        cm.switchStorageNamespace("gw-alpha")
        val sessA = CachedChatSession(
            cascadeId = "cascade-alpha-1",
            title = "Alpha Title",
            messages = emptyList()
        )
        cm.saveSession(sessA)
        cm.flushPendingSessionWritesSync()
        assertTrue(cm.containsCachedSession("cascade-alpha-1", "gw-alpha"))

        cm.switchStorageNamespace("gw-beta")
        assertNull("Switching namespace must clear memSessions", cm.getMemoryCachedSession("cascade-alpha-1"))
        assertFalse("Alpha session must not appear in Beta namespace", cm.containsCachedSession("cascade-alpha-1", "gw-beta"))

        // 2. Verify sessionTitleCache is strictly bounded by MAX_TITLE_CACHE_ENTRIES (512).
        val overflowCount = CacheManager.MAX_TITLE_CACHE_ENTRIES + 80
        for (i in 1..overflowCount) {
            cm.saveSession(
                CachedChatSession(
                    cascadeId = "cascade-lru-$i",
                    title = "Title $i",
                    messages = emptyList()
                )
            )
        }
        assertTrue(
            "sessionTitleCache must stay bounded at ${CacheManager.MAX_TITLE_CACHE_ENTRIES}, was ${cm.sessionTitleCacheSize()}",
            cm.sessionTitleCacheSize() <= CacheManager.MAX_TITLE_CACHE_ENTRIES
        )

        // 3. Critical memory trim clears sessionTitleCache cleanly.
        @Suppress("DEPRECATION")
        cm.trimMemory(ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL)
        assertEquals(0, cm.sessionTitleCacheSize())
    }

    // -------------------------------------------------------------------------
    // 5. ChatScrollBookmarkStore: bounded LRU eviction
    // -------------------------------------------------------------------------

    @Test
    fun chatScrollBookmarkStore_enforcesMaxEntriesLruCap() {
        val total = ChatScrollBookmarkStore.MAX_ENTRIES + 50
        for (i in 1..total) {
            ChatScrollBookmarkStore.save("cid-$i", ChatScrollBookmark("msg-$i", i))
        }
        assertEquals(ChatScrollBookmarkStore.MAX_ENTRIES, ChatScrollBookmarkStore.size())
        // Oldest entries must be evicted while newest remain.
        assertNull(ChatScrollBookmarkStore.get("cid-1"))
        assertEquals("msg-$total", ChatScrollBookmarkStore.get("cid-$total")?.anchorMessageId)
    }

    // -------------------------------------------------------------------------
    // 6. LiveActivityNotificationManager: pruneExpiredEndedTimestamps
    // -------------------------------------------------------------------------

    @Test
    fun liveActivityManager_prunesExpiredRecentlyEndedTimestamps() {
        val map = mutableMapOf(
            "fresh" to 100_000L,
            "expired" to 30_000L,
            "clock-skew-future" to 250_000L
        )
        LiveActivityNotificationManager.pruneExpiredEndedTimestamps(
            map = map,
            nowMs = 110_000L,
            retentionMs = 60_000L
        )
        assertEquals(setOf("fresh"), map.keys)
    }

    // -------------------------------------------------------------------------
    // 7. GestureGuideCacheStore: trimMemory releases cached asset bytes
    // -------------------------------------------------------------------------

    @Test
    fun gestureGuideCacheStore_trimMemoryReleasesCachedAssets() {
        val reads = AtomicInteger(0)
        val store = GestureGuideCacheStore(
            legacyCacheDir = null,
            assetReader = { name ->
                reads.incrementAndGet()
                if (name == "gestures.css") "body{}".toByteArray() else null
            }
        )

        assertNotNull(store.loadCss())
        assertNotNull(store.loadCss())
        assertEquals("Second load must hit memoryCache", 1, reads.get())

        store.trimMemory()
        assertNotNull(store.loadCss())
        assertEquals("Load after trimMemory must reload asset", 2, reads.get())
    }

    // -------------------------------------------------------------------------
    // 8. ChatViewModel: conversation-switch cancellation & concurrent delivery state safety
    // -------------------------------------------------------------------------

    @Test
    fun chatViewModel_sessionSwitchCancelsTransientJobsAndResetsOptimisticState() = runBlocking {
        DemoGateway.isEnabled = true
        DemoGateway.reset()
        val ctx = FakeContext(tempFolder.newFolder("chat-vm-switch"))
        val prefs = PreferencesManager(ctx).apply { enterDemoMode() }
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
        val store = ViewModelStore()
        val vm = ViewModelProvider(
            store,
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T =
                    ChatViewModel(apiClient = apiClient, wsClient = wsClient, prefs = prefs) as T
            }
        )[ChatViewModel::class.java]

        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.fetchJob?.join()

            // Attach synthetic in-flight transient jobs & state on Chat A.
            val fakeColdJob: Job = launch { delay(60_000L) }
            val fakeOlderJob: Job = launch { delay(60_000L) }
            val fakeRefreshJob: Job = launch { delay(60_000L) }
            val fakeMentionJob: Job = launch { delay(60_000L) }
            vm.coldSessionLoadJob = fakeColdJob
            vm.loadOlderJob = fakeOlderJob
            vm.refreshMessagesJob = fakeRefreshJob
            vm.mentionSearchJob = fakeMentionJob
            vm.inFlightSendingQueueIds.add("q-1")
            vm.isDispatchingMergedQueue = true
            vm.pendingOptimisticMessageId = "opt_stale_1"
            vm.armPostSendStopGuard(60_000L)
            val stopGuardJob = vm.postSendStopGuardJob
            val genBefore = vm.sessionGeneration

            // Switching directly via initSession(different) must bump generation and cancel ALL transient jobs.
            vm.initSession("demo-chat-b")
            assertTrue("sessionGeneration must increment on session switch", vm.sessionGeneration > genBefore)
            assertTrue(fakeColdJob.isCancelled)
            assertTrue(fakeOlderJob.isCancelled)
            assertTrue(fakeRefreshJob.isCancelled)
            assertTrue(fakeMentionJob.isCancelled)
            assertTrue(stopGuardJob?.isCancelled == true)
            assertNull(vm.pendingOptimisticMessageId)
            assertTrue(vm.inFlightSendingQueueIds.isEmpty())
            assertFalse(vm.isDispatchingMergedQueue)
        } finally {
            store.clear()
            wsClient.close()
        }
    }

    @Test
    fun chatViewModel_concurrentQueueAndDeliveryStateMutationsDropZeroUpdates() {
        val ctx = FakeContext(tempFolder.newFolder("chat-vm-atomic"))
        val prefs = PreferencesManager(ctx)
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
        val store = ViewModelStore()
        val vm = ViewModelProvider(
            store,
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T =
                    ChatViewModel(apiClient = apiClient, wsClient = wsClient, prefs = prefs) as T
            }
        )[ChatViewModel::class.java]

        val count = 32
        val latch = CountDownLatch(count)
        val pool = Executors.newFixedThreadPool(8)
        try {
            for (i in 0 until count) {
                pool.execute {
                    try {
                        vm.markQueueItemInFlight("q-$i", true)
                        vm.setMessageDeliveryStatus(MessageDeliveryStatus.SENDING, listOf("m-$i"))
                    } finally {
                        latch.countDown()
                    }
                }
            }
            assertTrue(latch.await(5, TimeUnit.SECONDS))
            assertEquals(count, vm.uiState.value.inFlightQueueClientIds.size)
            assertEquals(count, vm.uiState.value.messageDeliveryStates.size)
        } finally {
            pool.shutdownNow()
            store.clear()
            wsClient.close()
        }
    }

    // -------------------------------------------------------------------------
    // 9. ConversationListViewModel: resetForGatewaySwitch resets stuck loading flags
    // -------------------------------------------------------------------------

    @Test
    fun conversationListViewModel_resetForGatewaySwitchClearsStuckLoadingFlags() {
        val ctx = FakeContext(tempFolder.newFolder("conv-list-reset"))
        val prefs = PreferencesManager(ctx)
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val store = ViewModelStore()
        val vm = ViewModelProvider(
            store,
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T =
                    ConversationListViewModel(apiClient = apiClient, prefs = prefs) as T
            }
        )[ConversationListViewModel::class.java]

        try {
            vm._isLoadingProjects.value = true
            vm._isRefreshingQuota.value = true
            vm._switchingAccountId.value = "acct-1"
            vm._switchAccountError.value = "boom"
            vm.isLoadingModelCatalog = true

            vm.resetForGatewaySwitchImpl()

            assertFalse("_isLoadingProjects must reset on gateway switch", vm.isLoadingProjects.value)
            assertFalse("_isRefreshingQuota must reset on gateway switch", vm.isRefreshingQuota.value)
            assertNull("_switchingAccountId must reset on gateway switch", vm.switchingAccountId.value)
            assertNull("_switchAccountError must reset on gateway switch", vm.switchAccountError.value)
            assertFalse("isLoadingModelCatalog must reset on gateway switch", vm.isLoadingModelCatalog)
        } finally {
            store.clear()
        }
    }

    // -------------------------------------------------------------------------
    // 10. DiagnosticLogStore: route URL secret redaction before Logcat output
    // -------------------------------------------------------------------------

    @Test
    fun diagnosticLogStore_sanitizesSensitiveTokensInRouteUrls() {
        val raw = "https://relay.example.com/ws?token=super_secret_123&ticket=abc999"
        val sanitized = DiagnosticLogStore.sanitize(raw)
        assertFalse("Raw token must be redacted", sanitized.contains("super_secret_123"))
        assertFalse("Raw ticket must be redacted", sanitized.contains("abc999"))
    }

    // -------------------------------------------------------------------------
    // Test helpers
    // -------------------------------------------------------------------------

    private class FakeContext(private val rootDir: File) : ContextWrapper(null) {
        private val prefsMap = ConcurrentHashMap<String, InMemorySharedPreferences>()

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }
        override fun getCacheDir(): File = File(rootDir, "cache").apply { mkdirs() }
        override fun getSystemService(name: String): Any? = null
        override fun getSharedPreferences(name: String, mode: Int): SharedPreferences =
            prefsMap.computeIfAbsent(name) { InMemorySharedPreferences() }
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val store = ConcurrentHashMap<String, Any>()

        override fun getAll(): MutableMap<String, *> = HashMap(store)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (store[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (store[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (store[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (store[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (store[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (store[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && store.containsKey(key)
        override fun edit(): SharedPreferences.Editor = InMemoryEditor(store)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }

    private class InMemoryEditor(private val store: ConcurrentHashMap<String, Any>) : SharedPreferences.Editor {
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
            if (clearAll) store.clear()
            for ((k, v) in pending) {
                if (v == null) store.remove(k) else store[k] = v
            }
            pending.clear()
            clearAll = false
        }
    }
}
