package com.antigravity.mobile.ui.viewmodel

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionStatus
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class ChatLifecycleBackgroundStateTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun setUp() {
        GatewayRuntimeState.sync(null, emptyList())
        ChatViewModel.activeOpenCascadeId = null
        DemoGateway.isEnabled = true
        DemoGateway.reset()
    }

    @After
    fun tearDown() {
        DemoGateway.isEnabled = false
        ChatViewModel.activeOpenCascadeId = null
    }

    private fun createHarness(name: String): Triple<ChatViewModel, StreamWebSocketClient, PreferencesManager> {
        val ctx = FakeContext(tempFolder.newFolder(name))
        val prefs = PreferencesManager(ctx).apply { enterDemoMode() }
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
        val vm = ChatViewModel(
            apiClient = apiClient,
            wsClient = wsClient,
            prefs = prefs
        )
        return Triple(vm, wsClient, prefs)
    }

    @Test
    fun `prepareSession cancels orphaned backgroundDisconnectJob and clears isAppInBackground`() = runBlocking {
        val (vm, wsClient, _) = createHarness("prepare-clears-bg")
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Simulate an orphaned background grace timer from Chat A.
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            assertTrue(vm.isAppInBackground)
            assertTrue(vm.backgroundDisconnectJob?.isActive == true)

            // Enter Chat B within the grace window.
            vm.prepareSession("demo-chat-b")
            vm.initSession("demo-chat-b")
            assertFalse("prepareSession/initSession must reset isAppInBackground", vm.isAppInBackground)
            assertNull("prepareSession/initSession must cancel orphaned backgroundDisconnectJob", vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Wait past Chat A's 60ms grace window: Chat B's WS must stay alive.
            delay(150L)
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
            wsClient.close()
        }
    }

    @Test
    fun `initSession without prepareSession clears background state and keeps subagent WS alive`() = runBlocking {
        val (vm, wsClient, _) = createHarness("init-clears-bg")
        try {
            vm.initSession("demo-parent")
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            vm.handleAppBackgrounded(graceMsOverride = 60L)
            assertTrue(vm.isAppInBackground)

            // Subagent navigation enters initSession directly without prepareSession.
            vm.initSession("demo-subagent")
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            delay(150L)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            wsClient.close()
        }
    }

    @Test
    fun `resetSession cancels pending backgroundDisconnectJob and clears isAppInBackground`() = runBlocking {
        val (vm, wsClient, _) = createHarness("reset-clears-bg")
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            assertTrue(vm.isAppInBackground)

            vm.resetSession()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertFalse(vm.isStreamDetached)
        } finally {
            wsClient.close()
        }
    }

    @Test
    fun `handleBack detaches Chat A stream without leaking isAppInBackground and allows immediate Chat B or re-entry`() = runBlocking {
        val (vm, wsClient, _) = createHarness("back-navigation")
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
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
            assertFalse(vm.isStreamDetached)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            wsClient.close()
        }
    }

    @Test
    fun `genuine app background disconnects after grace window and foreground cancels within grace window`() = runBlocking {
        val (vm, wsClient, _) = createHarness("real-bg-fg")
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Staying backgrounded past grace window disconnects WS.
            vm.handleAppBackgrounded(graceMsOverride = 60L)
            delay(150L)
            assertTrue(vm.isAppInBackground)
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)

            // Returning to foreground clears background flag and reconnects WS.
            wsClient.lastResumeAtMs = 0L
            vm.handleAppForegrounded()
            delay(50L)
            assertFalse(vm.isAppInBackground)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)

            // Returning within grace window cancels disconnect and preserves WS.
            vm.handleAppBackgrounded(graceMsOverride = 120L)
            delay(20L)
            wsClient.lastResumeAtMs = 0L
            vm.handleAppForegrounded()
            delay(180L)
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.CONNECTED, wsClient.connectionStatus.value)
        } finally {
            wsClient.close()
        }
    }

    @Test
    fun `clearBackgroundStateWithoutReconnect clears flag without reviving detached chat WS`() = runBlocking {
        val (vm, wsClient, _) = createHarness("clear-bg-no-reconnect")
        try {
            vm.prepareSession("demo-chat-a")
            vm.initSession("demo-chat-a")
            vm.detachActiveStreamForRouteExit("demo-chat-a")
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)

            vm.isAppInBackground = true
            vm.clearBackgroundStateWithoutReconnect()
            assertFalse(vm.isAppInBackground)
            assertNull(vm.backgroundDisconnectJob)
            assertEquals(ConnectionStatus.DISCONNECTED, wsClient.connectionStatus.value)
        } finally {
            wsClient.close()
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
