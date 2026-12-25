package com.antigravity.mobile.ui.viewmodel

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionStatus
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList

class ChatLifecycleBackgroundStateTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun setUp() {
        GatewayRuntimeState.sync(null, emptyList())
        ChatViewModel.activeOpenCascadeId = null
        ApiClient.currentCascadeId = null
        DemoGateway.isEnabled = true
        DemoGateway.reset()
    }

    @After
    fun tearDown() {
        DemoGateway.isEnabled = false
        ChatViewModel.activeOpenCascadeId = null
        ApiClient.currentCascadeId = null
    }

    private class GraceGate(val requestedMs: Long) {
        private val releaseSignal = CompletableDeferred<Unit>()
        val entered = CompletableDeferred<Unit>()
        @Volatile
        var wasCancelled: Boolean = false
            private set

        suspend fun await() {
            entered.complete(Unit)
            try {
                releaseSignal.await()
            } catch (ce: CancellationException) {
                wasCancelled = true
                throw ce
            }
        }

        fun release() {
            releaseSignal.complete(Unit)
        }
    }

    private data class TestHarness(
        val vm: ChatViewModel,
        val wsClient: StreamWebSocketClient,
        val prefs: PreferencesManager,
        val graceGates: CopyOnWriteArrayList<GraceGate>,
        private val store: ViewModelStore
    ) {
        fun close() {
            // Cancel viewModelScope and invoke onCleared() before tearing down wsClient/DemoGateway
            // so no in-flight fetch/read coroutines leak across tests.
            store.clear()
            wsClient.close()
        }
    }

    private fun createHarness(name: String): TestHarness {
        val ctx = FakeContext(tempFolder.newFolder(name))
        val prefs = PreferencesManager(ctx).apply { enterDemoMode() }
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
        val graceGates = CopyOnWriteArrayList<GraceGate>()
        val store = ViewModelStore()
        val factory = object : ViewModelProvider.Factory {
            @Suppress("UNCHECKED_CAST")
            override fun <T : ViewModel> create(modelClass: Class<T>): T {
                return ChatViewModel(
                    apiClient = apiClient,
                    wsClient = wsClient,
                    prefs = prefs
                ).apply {
                    backgroundGraceDelay = { graceMs ->
                        val gate = GraceGate(graceMs)
                        graceGates.add(gate)
                        gate.await()
                    }
                } as T
            }
        }
        val vm = ViewModelProvider(store, factory)[ChatViewModel::class.java]
        return TestHarness(vm, wsClient, prefs, graceGates, store)
    }

    private suspend fun ChatViewModel.awaitInitialFetch() {
        fetchJob?.join()
    }

    private suspend fun ChatViewModel.awaitForegroundResume() {
        foregroundResumeJob?.join()
        refreshJob?.join()
    }

    @Test
    fun `prepareSession cancels orphaned backgroundDisconnectJob and clears isAppInBackground`() = runBlocking {
        val harness = createHarness("prepare-clears-bg")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Simulate an orphaned background grace timer from Chat A.
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            val orphanedJob = vm.backgroundDisconnectJob
            assertNotNull(orphanedJob)
            assertTrue(vm.isAppInBackground)
            assertTrue(orphanedJob!!.isActive)
            val gate = harness.graceGates.single()
            gate.entered.await()
            assertEquals(60L, gate.requestedMs)

            // Enter Chat B within the grace window.
            vm.prepareSession("demo-chat-b")
            vm.initSession("demo-chat-b")
            vm.awaitInitialFetch()
            assertFalse("prepareSession/initSession must reset isAppInBackground", vm.isAppInBackground)
            assertNull("prepareSession/initSession must cancel orphaned backgroundDisconnectJob", vm.backgroundDisconnectJob)
            assertTrue("Orphaned backgroundDisconnectJob must be cancelled", orphanedJob.isCancelled)
            assertTrue("Orphaned grace delay gate must observe cancellation", gate.wasCancelled)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Deterministically complete the cancelled timer past Chat A's grace window: Chat B's WS must stay alive.
            gate.release()
            orphanedJob.join()
            assertEquals(
                "Orphaned backgroundDisconnectJob from Chat A must not kill Chat B's WebSocket",
                ConnectionStatus.CONNECTED,
                wsClient.connectionStatus.value
            )

            // Fallback polling must not be permanently disabled by a leaked isAppInBackground=true.
            vm._uiState.value = vm._uiState.value.copy(isRunning = true, isAwaitingResponse = true)
            vm.ensureRunningFallbackPolling()
            assertTrue(
                "ensureRunningFallbackPolling must start cleanly on Chat B",
                vm.runningFallbackPollJob?.isActive == true
            )
            vm.stopRunningFallbackPolling()
        } finally {
            harness.close()
        }
    }

    @Test
    fun `initSession without prepareSession clears background state and keeps subagent WS alive`() = runBlocking {
        val harness = createHarness("init-clears-bg")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.initSession("demo-parent")
            vm.awaitInitialFetch()
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            vm.handleAppBackgrounded(graceMsOverride = 60L)
            val orphanedJob = vm.backgroundDisconnectJob
            assertNotNull(orphanedJob)
            assertTrue(vm.isAppInBackground)
            val gate = harness.graceGates.single()
            gate.entered.await()

            // Subagent navigation enters initSession directly without prepareSession.
            vm.initSession("demo-subagent")
            vm.awaitInitialFetch()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertTrue(orphanedJob!!.isCancelled)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            gate.release()
            orphanedJob.join()
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `resetSession cancels pending backgroundDisconnectJob and clears isAppInBackground`() = runBlocking {
        val harness = createHarness("reset-clears-bg")
        val vm = harness.vm
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            val pendingJob = vm.backgroundDisconnectJob
            assertNotNull(pendingJob)
            assertTrue(vm.isAppInBackground)
            val gate = harness.graceGates.single()
            gate.entered.await()

            vm.resetSession()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertTrue(pendingJob!!.isCancelled)
            assertTrue(gate.wasCancelled)
            assertFalse(vm.isStreamDetached)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `handleBack detaches Chat A stream without leaking isAppInBackground and allows immediate Chat B or re-entry`() = runBlocking {
        val harness = createHarness("back-navigation")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            vm._uiState.value = vm._uiState.value.copy(isRunning = true)
            vm.ensureRunningFallbackPolling()
            assertTrue(vm.runningFallbackPollJob?.isActive == true)

            // Navigating back to ConversationList must release WS + fallback poll without setting isAppInBackground=true.
            vm.handleBack("demo-chat-a", "")
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)
            assertNull(vm.runningFallbackPollJob)
            assertTrue(vm.isStreamDetached)
            assertFalse("In-app back navigation must never leak isAppInBackground=true", vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)

            // While detached on ConversationList, stale refresh callbacks cannot restart fallback polling.
            vm.ensureRunningFallbackPolling()
            assertNull(vm.runningFallbackPollJob)

            // Entering Chat B immediately reconnects WS and re-enables fallback polling.
            vm.prepareSession("demo-chat-b")
            vm.initSession("demo-chat-b")
            vm.awaitInitialFetch()
            assertFalse(vm.isStreamDetached)
            assertFalse(vm.isAppInBackground)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            vm._uiState.value = vm._uiState.value.copy(isRunning = true)
            vm.ensureRunningFallbackPolling()
            assertTrue(vm.runningFallbackPollJob?.isActive == true)
            vm.stopRunningFallbackPolling()

            // Backing out and immediately re-entering the SAME Chat B also restores connection cleanly.
            vm.handleBack("demo-chat-b", "")
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)
            vm.prepareSession("demo-chat-b")
            vm.initSession("demo-chat-b")
            vm.awaitInitialFetch()
            assertFalse(vm.isStreamDetached)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `genuine app background disconnects after grace window and foreground cancels within grace window`() = runBlocking {
        val harness = createHarness("real-bg-fg")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Staying backgrounded past grace window disconnects WS.
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            val firstBgJob = vm.backgroundDisconnectJob
            assertNotNull(firstBgJob)
            val firstGate = harness.graceGates[0]
            firstGate.entered.await()
            assertEquals(60L, firstGate.requestedMs)
            // Before grace expires, WS must remain connected.
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Expire grace window deterministically.
            firstGate.release()
            firstBgJob!!.join()
            assertTrue(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)

            // Returning to foreground clears background flag and reconnects WS.
            wsClient.lastResumeAtMs = 0L
            vm.handleAppForegrounded()
            vm.awaitForegroundResume()
            assertFalse(vm.isAppInBackground)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Returning within grace window cancels disconnect and preserves WS.
            vm.handleAppBackgrounded(graceMsOverride = 120L)
            val secondBgJob = vm.backgroundDisconnectJob
            assertNotNull(secondBgJob)
            val secondGate = harness.graceGates[1]
            secondGate.entered.await()
            assertEquals(120L, secondGate.requestedMs)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            wsClient.lastResumeAtMs = 0L
            vm.handleAppForegrounded()
            assertTrue("Foregrounding within grace window must cancel pending disconnect timer", secondBgJob!!.isCancelled)
            assertTrue(secondGate.wasCancelled)
            secondGate.release()
            secondBgJob.join()
            vm.awaitForegroundResume()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `clearBackgroundStateWithoutReconnect clears flag without reviving detached chat WS`() = runBlocking {
        val harness = createHarness("clear-bg-no-reconnect")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()
            vm.detachActiveStreamForRouteExit("demo-chat-a")
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)

            vm.isAppInBackground = true
            vm.clearBackgroundStateWithoutReconnect()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `handleBack cancels in-flight fetch and refresh jobs and prevents detached state clobber`() = runBlocking {
        val harness = createHarness("detach-cancels-inflight")
        val vm = harness.vm
        val wsClient = harness.wsClient
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            val inFlightFetch = vm.fetchJob
            vm.refresh()
            val inFlightRefresh = vm.refreshJob

            vm.handleBack("demo-chat-a", "")
            inFlightFetch?.join()
            inFlightRefresh?.join()

            assertTrue(vm.isStreamDetached)
            assertNull(vm.fetchJob)
            assertNull(vm.refreshJob)
            assertFalse(vm.isRefreshing.value)
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)
            assertNull(vm.runningFallbackPollJob)
        } finally {
            harness.close()
        }
    }

    @Test
    fun `ensureRunningFallbackPolling does not retain completed job when session is idle`() = runBlocking {
        val harness = createHarness("idle-poll-no-stale-job")
        val vm = harness.vm
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.awaitInitialFetch()

            vm._uiState.value = vm._uiState.value.copy(isRunning = false, isAwaitingResponse = false)
            vm.ensureRunningFallbackPolling()
            assertNull(
                "Idle session must not launch or retain a completed runningFallbackPollJob",
                vm.runningFallbackPollJob
            )
        } finally {
            harness.close()
        }
    }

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
        override fun clear(): SharedPreferences.Editor = apply { clearAll = true }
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
