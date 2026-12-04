package com.antigravity.mobile.ui.viewmodel

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationSearchResult
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.GatewayCompat
import com.antigravity.mobile.data.model.GatewayCompatStore
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.SearchMatchRange
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PreferencesManager
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.encodeToString
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class ConversationSearchTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private var server: LocalHttpStub? = null

    @Before
    fun setUp() {
        GatewayRuntimeState.sync(null, emptyList())
        GatewayCompatStore.resetForTest()
    }

    @After
    fun tearDown() {
        server?.close()
        server = null
        GatewayCompatStore.resetForTest()
    }

    private fun makeConversation(
        id: String,
        title: String,
        workspaceName: String = "antigravity-mobile",
        isSubagent: Boolean = false,
        isArchived: Boolean = false,
        isSideQuestion: Boolean = false,
        branchParentId: String? = null
    ): ConversationItem = ConversationItem(
        id = id,
        title = title,
        status = ConversationStatus.IDLE,
        workspaceName = workspaceName,
        lastModifiedTime = "2026-12-04T10:00:00Z",
        isSubagent = isSubagent,
        isArchived = isArchived,
        isSideQuestion = isSideQuestion,
        branchParentId = branchParentId
    )

    @Test
    fun `sanitizeContentSearchResults deduplicates repeated cascadeIds and drops blanks`() {
        val raw = listOf(
            makeConversation("conv-1", "Alpha"),
            makeConversation("conv-2", "Beta"),
            makeConversation("sub-1", "Subagent", isSubagent = true)
        )
        val hits = listOf(
            ConversationSearchResult(cascadeId = "   ", title = "Blank"),
            ConversationSearchResult(
                cascadeId = "conv-1",
                title = "Alpha",
                snippet = "",
                matchedStepIndex = 1
            ),
            ConversationSearchResult(
                cascadeId = " conv-1 ",
                title = "Alpha",
                snippet = "backfilled snippet for app",
                snippetMatchRanges = listOf(SearchMatchRange(23, 26)),
                matchedStepIndex = 8
            ),
            ConversationSearchResult(
                cascadeId = "conv-1",
                title = "Alpha",
                snippet = "third chunk ignored",
                matchedStepIndex = 15
            ),
            ConversationSearchResult(
                cascadeId = "sub-1",
                title = "Subagent",
                snippet = "should be excluded"
            ),
            ConversationSearchResult(
                cascadeId = "conv-2",
                title = "Beta",
                snippet = "second conversation match"
            )
        )

        val cleaned = ConversationListViewModel.sanitizeContentSearchResults(
            results = hits,
            rawConversations = raw,
            activeFilter = null
        )

        assertEquals(listOf("conv-1", "conv-2"), cleaned.map { it.cascadeId })
        assertEquals("backfilled snippet for app", cleaned[0].snippet)
        assertEquals(listOf(SearchMatchRange(23, 26)), cleaned[0].snippetMatchRanges)
        assertEquals("second conversation match", cleaned[1].snippet)
    }

    @Test
    fun `sanitizeContentSearchResults respects workspace filter and side-question parent scope`() {
        val raw = listOf(
            makeConversation("conv-a", "Root A", workspaceName = "proj-a"),
            makeConversation("conv-b", "Root B", workspaceName = "proj-b")
        )
        val hits = listOf(
            ConversationSearchResult(cascadeId = "conv-b", title = "Root B", snippet = "other ws"),
            ConversationSearchResult(
                cascadeId = "side-a-1",
                title = "Side Q",
                snippet = "side match",
                isSideQuestion = true,
                parentConversationId = "conv-a"
            ),
            ConversationSearchResult(
                cascadeId = "side-a-1",
                title = "Side Q",
                snippet = "duplicate side match",
                isSideQuestion = true,
                parentConversationId = "conv-a"
            )
        )

        val cleaned = ConversationListViewModel.sanitizeContentSearchResults(
            results = hits,
            rawConversations = raw,
            activeFilter = WorkspaceFilter.Workspace("proj-a")
        )

        assertEquals(listOf("side-a-1"), cleaned.map { it.cascadeId })
    }

    @Test
    fun `groupConversationsWithBranches deduplicates duplicate conversation ids safely`() {
        val dupA1 = makeConversation("dup-1", "First")
        val dupA2 = makeConversation("dup-1", "Duplicate")
        val blank = makeConversation("   ", "Blank")
        val normal = makeConversation("ok-2", "Normal")

        val groups = ConversationListViewModel.groupConversationsWithBranches(
            listOf(dupA1, dupA2, blank, normal)
        )

        assertEquals(listOf("dup-1", "ok-2"), groups.map { it.root.id })
    }

    @Test
    fun `three-character CJK and English searches deduplicate duplicate chunks and handle empty results cleanly`() = runBlocking {
        val seedConversations = listOf(
            makeConversation("conv-alpha", "Build login flow", workspaceName = "mobile-client"),
            makeConversation("conv-beta", "Fix database index", workspaceName = "backend-api")
        )
        val searchRequests = AtomicInteger(0)
        val http = startMockGateway(seedConversations) { query ->
            searchRequests.incrementAndGet()
            when (query) {
                "app", "安卓端" -> """
                    {
                      "results": [
                        {
                          "cascadeId": "conv-alpha",
                          "title": "Build login flow",
                          "workspaceName": "mobile-client",
                          "snippet": "chunk 1 matched $query",
                          "snippetMatchRanges": [{"start": 16, "end": 19}],
                          "matchedStepIndex": 2
                        },
                        {
                          "cascadeId": "conv-alpha",
                          "title": "Build login flow",
                          "workspaceName": "mobile-client",
                          "snippet": "chunk 2 matched $query",
                          "snippetMatchRanges": [{"start": 16, "end": 19}],
                          "matchedStepIndex": 14
                        }
                      ]
                    }
                """.trimIndent()
                else -> """{"results": []}"""
            }
        }

        val vm = createPairedViewModel(http.port, seedConversations)
        try {
            // 1-char query must NOT trigger content search
            vm.onSearchQueryChanged("a")
            assertFalse(vm.isSearchingContent.value)
            assertTrue(vm.contentResults.value.isEmpty())
            assertEquals(0, searchRequests.get())

            // 3-char English query with no local title/workspace match -> duplicate FTS5 chunks deduplicated
            vm.onSearchQueryChanged("app")
            assertTrue(vm.isSearchingContent.value)
            assertTrue((vm.uiState.value as ConversationListUiState.Success).conversations.isEmpty())
            awaitCondition { !vm.isSearchingContent.value }
            assertEquals(listOf("conv-alpha"), vm.contentResults.value.map { it.cascadeId })
            assertEquals(listOf(SearchMatchRange(16, 19)), vm.contentResults.value[0].snippetMatchRanges)

            // 3-char Chinese query with no local title/workspace match -> duplicate chunks deduplicated
            vm.onSearchQueryChanged("安卓端")
            assertTrue(vm.isSearchingContent.value)
            awaitCondition { !vm.isSearchingContent.value }
            assertEquals(listOf("conv-alpha"), vm.contentResults.value.map { it.cascadeId })

            // Non-existent 3-char Chinese query -> empty local list + empty content results + not searching
            vm.onSearchQueryChanged("不存在")
            assertTrue(vm.isSearchingContent.value)
            awaitCondition { !vm.isSearchingContent.value }
            assertTrue((vm.uiState.value as ConversationListUiState.Success).conversations.isEmpty())
            assertTrue(vm.contentResults.value.isEmpty())
            assertFalse(vm.isSearchingContent.value)
        } finally {
            vm.stopAutoRefresh()
        }
    }

    @Test
    fun `rapid typing cancels stale in-flight search without prematurely clearing isSearchingContent or leaking stale hits`() = runBlocking {
        val seedConversations = listOf(
            makeConversation("conv-old", "Old title", workspaceName = "ws"),
            makeConversation("conv-new", "New title", workspaceName = "ws")
        )
        val slowRequestStarted = CountDownLatch(1)
        val releaseSlowRequest = CountDownLatch(1)

        val http = startMockGateway(seedConversations) { query ->
            if (query == "ab") {
                slowRequestStarted.countDown()
                releaseSlowRequest.await(2, TimeUnit.SECONDS)
                """
                    {
                      "results": [
                        {"cascadeId": "conv-old", "title": "Old title", "snippet": "stale hit"}
                      ]
                    }
                """.trimIndent()
            } else {
                """
                    {
                      "results": [
                        {"cascadeId": "conv-new", "title": "New title", "snippet": "fresh hit"},
                        {"cascadeId": "conv-new", "title": "New title", "snippet": "duplicate fresh hit"}
                      ]
                    }
                """.trimIndent()
            }
        }

        val vm = createPairedViewModel(http.port, seedConversations)
        try {
            vm.onSearchQueryChanged("ab")
            assertTrue("Expected first search request to start", slowRequestStarted.await(2, TimeUnit.SECONDS))

            // Type 3rd char while "ab" request is still blocked on the server.
            vm.onSearchQueryChanged("abc")
            assertTrue("isSearchingContent must stay true for the new query", vm.isSearchingContent.value)
            releaseSlowRequest.countDown()

            awaitCondition { !vm.isSearchingContent.value }
            assertEquals(listOf("conv-new"), vm.contentResults.value.map { it.cascadeId })
            assertEquals("fresh hit", vm.contentResults.value[0].snippet)

            // Backspacing below 2 chars immediately cancels and clears content hits.
            vm.onSearchQueryChanged("a")
            assertFalse(vm.isSearchingContent.value)
            assertTrue(vm.contentResults.value.isEmpty())
        } finally {
            releaseSlowRequest.countDown()
            vm.stopAutoRefresh()
        }
    }

    private suspend fun awaitCondition(timeoutMs: Long = 3_000L, predicate: () -> Boolean) {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            if (predicate()) return
            delay(20L)
        }
        assertTrue("Timed out waiting for condition", predicate())
    }

    private fun startMockGateway(
        conversations: List<ConversationItem>,
        onSearch: (query: String) -> String
    ): LocalHttpStub {
        val stub = LocalHttpStub { path, reqBody ->
            when {
                path.endsWith("/SearchConversations") -> {
                    val q = Regex("\"query\"\\s*:\\s*\"([^\"]*)\"").find(reqBody)?.groupValues?.get(1).orEmpty()
                    onSearch(q)
                }
                path.endsWith("/GetAllCascadeTrajectories") -> {
                    val entries = conversations.joinToString(",") { item ->
                        "\"${item.id}\":{\"summary\":\"${item.title}\",\"status\":\"CASCADE_RUN_STATUS_IDLE\",\"stepCount\":1,\"workspaceName\":\"${item.workspaceName}\",\"lastModifiedTime\":\"${item.lastModifiedTime}\"}"
                    }
                    """{"trajectorySummaries":{$entries}}"""
                }
                path.startsWith("/gateway/status") -> """{"ok":true,"compat":{"checked":true,"coreOk":true,"unavailable":[]}}"""
                path.startsWith("/gateway/tasks/background") -> """{"tasks":[]}"""
                path.startsWith("/gateway/projects") -> """{"projects":[]}"""
                path.startsWith("/gateway/models") -> """{"models":[],"live":true}"""
                else -> """{"ok":true}"""
            }
        }
        server = stub
        return stub
    }

    private fun createPairedViewModel(port: Int, seedConversations: List<ConversationItem>): ConversationListViewModel {
        val fakeCtx = FakeAppContext(tempFolder.newFolder("search-vm-$port"))
        fakeCtx.standardPrefs.edit()
            .putString("cached_conversations_json", JsonConfig.instance.encodeToString(seedConversations))
            .apply()
        val prefs = PreferencesManager(fakeCtx)
        prefs.lanServerUrl = "http://127.0.0.1:$port"
        prefs.gatewayBaseUrl = "http://127.0.0.1:$port"
        prefs.deviceId = "test-device"
        prefs.deviceToken = "test-token"
        GatewayCompatStore.update(GatewayCompat(checked = true, coreOk = true))
        val apiClient = ApiClient(fakeCtx, prefs, connectionManager = null)
        return ConversationListViewModel(apiClient = apiClient, prefs = prefs)
    }

    private class LocalHttpStub(
        private val handler: (path: String, body: String) -> String
    ) : AutoCloseable {
        private val socket = ServerSocket(0, 32, InetAddress.getByName("127.0.0.1"))
        private val pool: ExecutorService = Executors.newCachedThreadPool()
        @Volatile private var running = true
        val port: Int get() = socket.localPort

        init {
            pool.execute {
                while (running) {
                    val client = try {
                        socket.accept()
                    } catch (_: Exception) {
                        break
                    }
                    pool.execute { handleClient(client) }
                }
            }
        }

        private fun handleClient(client: Socket) {
            client.use { s ->
                s.soTimeout = 5_000
                val input = BufferedInputStream(s.getInputStream())
                val headerBytes = ByteArrayOutputStream()
                var matched = 0
                while (true) {
                    val b = input.read()
                    if (b == -1) return
                    headerBytes.write(b)
                    matched = when {
                        matched == 0 && b == '\r'.code -> 1
                        matched == 1 && b == '\n'.code -> 2
                        matched == 2 && b == '\r'.code -> 3
                        matched == 3 && b == '\n'.code -> 4
                        b == '\r'.code -> 1
                        else -> 0
                    }
                    if (matched == 4) break
                }
                val headerText = headerBytes.toString(Charsets.UTF_8.name())
                val lines = headerText.split("\r\n")
                val requestLine = lines.firstOrNull().orEmpty()
                val rawTarget = requestLine.split(" ").getOrNull(1).orEmpty()
                val path = rawTarget.substringBefore('?')
                val contentLength = lines.drop(1)
                    .firstOrNull { it.startsWith("Content-Length:", ignoreCase = true) }
                    ?.substringAfter(':')
                    ?.trim()
                    ?.toIntOrNull()
                    ?: 0
                val bodyBuf = ByteArray(contentLength)
                var readTotal = 0
                while (readTotal < contentLength) {
                    val n = input.read(bodyBuf, readTotal, contentLength - readTotal)
                    if (n <= 0) break
                    readTotal += n
                }
                val body = String(bodyBuf, 0, readTotal, Charsets.UTF_8)
                val respJson = handler(path, body)
                val respBytes = respJson.toByteArray(Charsets.UTF_8)
                val respHeader = "HTTP/1.1 200 OK\r\n" +
                    "Content-Type: application/json; charset=utf-8\r\n" +
                    "Content-Length: ${respBytes.size}\r\n" +
                    "Connection: close\r\n\r\n"
                val out = s.getOutputStream()
                out.write(respHeader.toByteArray(Charsets.US_ASCII))
                out.write(respBytes)
                out.flush()
            }
        }

        override fun close() {
            running = false
            runCatching { socket.close() }
            pool.shutdownNow()
        }
    }

    private class FakeAppContext(private val rootDir: File) : ContextWrapper(null) {
        val standardPrefs = InMemorySharedPreferences()
        private val prefsByName = ConcurrentHashMap<String, InMemorySharedPreferences>().apply {
            put("agy_standard_prefs", standardPrefs)
        }
        private val filesRoot = File(rootDir, "files").apply { mkdirs() }
        private val cacheRoot = File(rootDir, "cache").apply { mkdirs() }

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = filesRoot
        override fun getCacheDir(): File = cacheRoot
        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences =
            prefsByName.computeIfAbsent(name ?: "agy_standard_prefs") { InMemorySharedPreferences() }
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
