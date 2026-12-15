package com.antigravity.mobile

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.service.AntigravityMessagingService
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.ConnectionStatus
import com.antigravity.mobile.data.service.ConversationEventsClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.ui.viewmodel.ChatViewModel
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.PairingViewModel
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class Phase3LifecycleAndTeardownTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun resetGlobalState() {
        GatewayRuntimeState.sync(null, emptyList())
        ChatViewModel.activeOpenCascadeId = null
    }

    @Test
    fun viewModelProviderRetainsAcrossConfigChangesAndTearsDownAllScopesAndListenersOnClear() {
        val fakeCtx = FakeLifecycleContext(tempFolder.newFolder("vm-lifecycle"))
        val isolatedPrefs = PreferencesManager(fakeCtx)
        val store = ViewModelStore()

        val session1 = ViewModelProvider(
            store,
            MainSessionViewModel.factory(
                fakeCtx,
                configureImageLoader = false,
                prefs = isolatedPrefs,
                enableLiveActivity = false
            )
        )[MainSessionViewModel::class.java]
        val vmProvider1 = ViewModelProvider(store, MainViewModelFactory(session1))
        val pairing1 = vmProvider1[PairingViewModel::class.java]
        val listVm1 = vmProvider1[ConversationListViewModel::class.java]
        val chatVm1 = vmProvider1[ChatViewModel::class.java]
        chatVm1.onConversationUpdated = { listVm1.upsertConversation(it) }

        // Both StreamWebSocketClient and ConversationListViewModel registered their route listeners.
        assertEquals(2, session1.connectionManager.routeChangeListenerCount())
        assertTrue(session1.wsClient.isScopeActiveForTest())
        assertTrue(listVm1.isEventsScopeActiveForTest())

        // Simulated configuration change: same ViewModelStore returns exact retained instances.
        val session2 = ViewModelProvider(
            store,
            MainSessionViewModel.factory(
                fakeCtx,
                configureImageLoader = false,
                prefs = isolatedPrefs,
                enableLiveActivity = false
            )
        )[MainSessionViewModel::class.java]
        val vmProvider2 = ViewModelProvider(store, MainViewModelFactory(session2))
        assertSame(session1, session2)
        assertSame(pairing1, vmProvider2[PairingViewModel::class.java])
        assertSame(listVm1, vmProvider2[ConversationListViewModel::class.java])
        assertSame(chatVm1, vmProvider2[ChatViewModel::class.java])
        assertEquals(2, session2.connectionManager.routeChangeListenerCount())

        // Simulated Activity finish: ViewModelStore.clear() invokes onCleared() on all ViewModels.
        store.clear()

        assertEquals(
            "All ConnectionManager route listeners must be unregistered after ViewModelStore.clear()",
            0,
            session1.connectionManager.routeChangeListenerCount()
        )
        assertFalse(
            "StreamWebSocketClient coroutine scope must be cancelled on teardown",
            session1.wsClient.isScopeActiveForTest()
        )
        assertFalse(
            "ConversationEventsClient coroutine scope must be cancelled on ConversationListViewModel.onCleared()",
            listVm1.isEventsScopeActiveForTest()
        )
        assertNull(chatVm1.onConversationUpdated)
        assertNull(ChatViewModel.activeOpenCascadeId)

        // Calling connect() on a closed StreamWebSocketClient must remain a safe no-op.
        session1.wsClient.connect("cascade-after-close")
        assertEquals(ConnectionStatus.DISCONNECTED, session1.wsClient.connectionStatus.value)
    }

    @Test
    fun streamWebSocketClientCloseRemovesRouteListenerAndIgnoresSubsequentRouteChanges() {
        val fakeCtx = FakeLifecycleContext(tempFolder.newFolder("ws-route-cleanup"))
        val prefs = PreferencesManager(fakeCtx)
        val cm = ConnectionManager(fakeCtx)
        assertEquals(0, cm.routeChangeListenerCount())

        val ws = StreamWebSocketClient(prefs, cm)
        assertEquals(1, cm.routeChangeListenerCount())
        assertTrue(ws.isScopeActiveForTest())

        ws.close()
        assertEquals(0, cm.routeChangeListenerCount())
        assertFalse(ws.isScopeActiveForTest())

        // Notifying route change after close must not throw or reconnect.
        cm.notifyRouteChanged("https://gateway.example.com")
        assertEquals(ConnectionStatus.DISCONNECTED, ws.connectionStatus.value)
    }

    @Test
    fun conversationEventsClientCloseCancelsScopeAndBlocksRestart() {
        val fakeCtx = FakeLifecycleContext(tempFolder.newFolder("events-close"))
        val prefs = PreferencesManager(fakeCtx)
        val events = ConversationEventsClient(
            prefs = prefs,
            baseUrlProvider = { "https://gateway.example.com" }
        )
        assertTrue(events.isScopeActiveForTest())

        events.close()
        assertFalse(events.isScopeActiveForTest())

        events.start()
        assertFalse(events.snapshot.value.started)
    }

    @Test
    fun messagingServiceOnDestroyCancelsInternalScope() {
        val service = AntigravityMessagingService()
        assertTrue(service.isScopeActiveForTest())

        service.onDestroy()
        assertFalse(service.isScopeActiveForTest())
    }

    @Test
    fun applicationScopeUsesSupervisorIsolation() = runBlocking {
        assertTrue(MultigravityApplication.appScope.isActive)
        val handler = CoroutineExceptionHandler { _, _ -> }
        val failingJob = MultigravityApplication.appScope.launch(handler) {
            throw IllegalStateException("simulated cleanup error")
        }
        failingJob.join()
        assertTrue(
            "SupervisorJob in MultigravityApplication.appScope must stay active after child failure",
            MultigravityApplication.appScope.isActive
        )
    }

    @Test
    fun connectionManagerStopMonitoringCancelsInFlightMigrationJobs() {
        val fakeCtx = FakeLifecycleContext(tempFolder.newFolder("cm-migration-teardown"))
        val prefs = PreferencesManager(fakeCtx)
        val cm = ConnectionManager(fakeCtx)
        val started = java.util.concurrent.CountDownLatch(1)
        val cancelled = java.util.concurrent.CountDownLatch(1)
        cm.cloudMigrationResolver = { _, _ ->
            started.countDown()
            try {
                kotlinx.coroutines.delay(30_000L)
                "https://peer.example.com"
            } finally {
                cancelled.countDown()
            }
        }

        val workerResult = java.util.concurrent.atomic.AtomicReference<String?>("UNSET")
        val worker = Thread {
            workerResult.set(cm.migrateUnreachableCloudBlocking(prefs, "https://down.example.com"))
        }
        worker.start()

        assertTrue("Migration resolver should start", started.await(3, java.util.concurrent.TimeUnit.SECONDS))
        assertTrue("ConnectionManager should have an active migration job", cm.hasActiveMigrationJobsForTest())

        cm.stopMonitoring()

        assertTrue("stopMonitoring() must cancel in-flight migration coroutine", cancelled.await(3, java.util.concurrent.TimeUnit.SECONDS))
        worker.join(3_000L)
        assertFalse("Blocked caller thread must unblock promptly on stopMonitoring()", worker.isAlive)
        assertNull("Cancelled migration must return null", workerResult.get())
        assertFalse("No migration jobs may remain active after stopMonitoring()", cm.hasActiveMigrationJobsForTest())
    }

    private class FakeLifecycleContext(private val rootDir: File) : ContextWrapper(null) {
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
