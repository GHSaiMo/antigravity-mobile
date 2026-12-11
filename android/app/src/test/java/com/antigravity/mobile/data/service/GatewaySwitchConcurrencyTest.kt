package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.CachedChatSession
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.GatewayRuntimeState
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import okhttp3.Call
import okhttp3.Connection
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.net.ConnectException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

class GatewaySwitchConcurrencyTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun resetRuntimeState() {
        GatewayRuntimeState.sync(null, emptyList())
    }

    @Test
    fun resetForGatewaySwitchDoesNotBlockWhileCloudMigrationIsInFlight() {
        val fakeCtx = SwitchTestContext(tempFolder.newFolder("migration-nonblocking"))
        val prefs = PreferencesManager(fakeCtx)
        prefs.primaryCloudUrl = "https://r-dade9713.hk1.jiuge.space"
        prefs.gatewayBaseUrl = "https://r-dade9713.hk1.jiuge.space"

        val cm = ConnectionManager(fakeCtx)
        val migrationStarted = CountDownLatch(1)
        val migrationCancelled = AtomicBoolean(false)
        cm.cloudMigrationResolver = { _, _ ->
            migrationStarted.countDown()
            try {
                delay(10_000L)
                "https://r-dade9713.hk3.jiuge.space"
            } catch (ce: CancellationException) {
                migrationCancelled.set(true)
                throw ce
            }
        }

        val epochA = GatewayRuntimeState.epoch
        val pool = Executors.newFixedThreadPool(3)
        val results = ConcurrentHashMap<Int, String?>()
        val workersDone = CountDownLatch(3)

        for (i in 0 until 3) {
            pool.execute {
                try {
                    val res = cm.migrateUnreachableCloudBlocking(
                        prefs = prefs,
                        failedOrigin = "https://r-dade9713.hk1.jiuge.space",
                        reqEpoch = epochA
                    )
                    results[i] = res ?: "__NULL__"
                } finally {
                    workersDone.countDown()
                }
            }
        }

        assertTrue("Migration resolver should start promptly", migrationStarted.await(2, TimeUnit.SECONDS))
        // Give sibling OkHttp threads a moment to join the single-flight waiter.
        Thread.sleep(50L)

        // Simulate user switching hosts on the Main Thread while migration is hung on slow relay probes.
        val t0 = System.nanoTime()
        GatewayRuntimeState.bumpEpoch()
        cm.resetForGatewaySwitch()
        val resetElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - t0)

        assertTrue(
            "resetForGatewaySwitch() must remain O(1) non-blocking on Main Thread, took ${resetElapsedMs}ms",
            resetElapsedMs < 300L
        )
        assertTrue(
            "All OkHttp threads waiting on the stale gateway migration must wake up immediately",
            workersDone.await(2, TimeUnit.SECONDS)
        )
        for (i in 0 until 3) {
            assertEquals("__NULL__", results[i])
        }

        // Wait briefly for coroutine cancellation to propagate into the slow resolver.
        val cancelDeadline = System.currentTimeMillis() + 1000L
        while (!migrationCancelled.get() && System.currentTimeMillis() < cancelDeadline) {
            Thread.sleep(10L)
        }
        assertTrue("In-flight relay migration coroutine should be cancelled on gateway switch", migrationCancelled.get())
        pool.shutdownNow()
    }

    @Test
    fun staleEpochMigrationNeverOverwritesNewGatewayPrefs() {
        val fakeCtx = SwitchTestContext(tempFolder.newFolder("migration-epoch-guard"))
        val prefs = PreferencesManager(fakeCtx)
        prefs.primaryCloudUrl = "https://r-dade9713.hk1.jiuge.space"
        prefs.gatewayBaseUrl = "https://r-dade9713.hk1.jiuge.space"

        val cm = ConnectionManager(fakeCtx)
        val resolverEntered = CountDownLatch(1)
        val allowResolverReturn = CountDownLatch(1)
        cm.cloudMigrationResolver = { _, _ ->
            resolverEntered.countDown()
            allowResolverReturn.await(3, TimeUnit.SECONDS)
            "https://r-dade9713.hk3.jiuge.space"
        }

        val epochA = GatewayRuntimeState.epoch
        val worker = Executors.newSingleThreadExecutor()
        val future = worker.submit<String?> {
            cm.migrateUnreachableCloudBlocking(
                prefs = prefs,
                failedOrigin = "https://r-dade9713.hk1.jiuge.space",
                reqEpoch = epochA
            )
        }

        assertTrue(resolverEntered.await(2, TimeUnit.SECONDS))

        // Switch active gateway to Host B before Host A's resolver returns.
        GatewayRuntimeState.bumpEpoch()
        prefs.primaryCloudUrl = "https://r-825a5a50.hk3.multigravity.app"
        prefs.gatewayBaseUrl = "http://192.168.50.9:58900"
        allowResolverReturn.countDown()

        val migrated = future.get(3, TimeUnit.SECONDS)
        assertNull("Stale-epoch migration must return null after gateway switch", migrated)
        assertEquals("https://r-825a5a50.hk3.multigravity.app", prefs.primaryCloudUrl)
        assertEquals("http://192.168.50.9:58900", prefs.gatewayBaseUrl)
        worker.shutdownNow()
    }

    @Test
    fun relayPoolProbeFastestReachableShortCircuitsSlowDeadPeers() = runBlocking {
        val candidates = listOf(
            "https://r-dade9713.dead1.multigravity.app",
            "https://r-dade9713.fast.multigravity.app",
            "https://r-dade9713.dead2.multigravity.app"
        )
        val cancelledDeadProbes = AtomicInteger(0)
        val t0 = System.nanoTime()
        val winner = RelayPoolResolver.probeFastestReachable(
            candidates = candidates,
            graceWindowMs = 120L
        ) { url ->
            if (url.contains(".fast.")) {
                delay(20L)
                EndpointHealthStatus(urlString = url, isReachable = true, latencyMs = 20L)
            } else {
                try {
                    delay(8_000L)
                    EndpointHealthStatus(urlString = url, isReachable = false, latencyMs = 8_000L)
                } catch (ce: CancellationException) {
                    cancelledDeadProbes.incrementAndGet()
                    throw ce
                }
            }
        }
        val elapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - t0)

        assertEquals("https://r-dade9713.fast.multigravity.app", winner?.urlString)
        assertTrue("Expected short-circuit well under 1.5s, took ${elapsedMs}ms", elapsedMs < 1_500L)
        assertEquals("Slow dead probes must be cancelled once grace window elapses", 2, cancelledDeadProbes.get())
    }

    @Test
    fun routeFailoverInterceptorSkipsRetryWhenEpochChangesMidRequest() {
        val fakeCtx = SwitchTestContext(tempFolder.newFolder("interceptor-epoch"))
        val prefs = PreferencesManager(fakeCtx)
        prefs.primaryCloudUrl = "https://r-dade9713.hk1.jiuge.space"
        prefs.gatewayBaseUrl = "https://r-dade9713.hk1.jiuge.space"
        prefs.lanServerUrl = "http://192.168.50.9:58900"

        val cm = ConnectionManager(fakeCtx)
        val migrationInvocations = AtomicInteger(0)
        cm.cloudMigrationResolver = { _, _ ->
            migrationInvocations.incrementAndGet()
            "https://r-dade9713.hk3.jiuge.space"
        }

        val interceptor = RouteFailoverInterceptor(prefs, cm)

        // Case 1: 503 gateway_offline where user switches gateway before response returns.
        val proceedCalls503 = AtomicInteger(0)
        val req503 = Request.Builder()
            .url("https://r-dade9713.hk1.jiuge.space/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
            .header("Authorization", "Bearer token-host-a")
            .build()
        val resp503 = interceptor.intercept(FakeChain(req503) { r ->
            proceedCalls503.incrementAndGet()
            // Simulate switching to Host B while Host A's call was in flight.
            GatewayRuntimeState.bumpEpoch()
            prefs.primaryCloudUrl = "https://r-825a5a50.hk3.multigravity.app"
            prefs.gatewayBaseUrl = "http://192.168.50.9:58900"
            Response.Builder()
                .request(r)
                .protocol(Protocol.HTTP_1_1)
                .code(503)
                .message("Service Unavailable")
                .body("""{"error":"gateway_offline"}""".toResponseBody("application/json".toMediaType()))
                .build()
        })
        assertEquals(503, resp503.code)
        resp503.close()
        assertEquals("Stale 503 must not trigger retry onto newly switched gateway", 1, proceedCalls503.get())
        assertEquals("Stale 503 must not trigger cloud migration", 0, migrationInvocations.get())

        // Case 2: ConnectException where user switches gateway before exception surfaces.
        prefs.primaryCloudUrl = "https://r-dade9713.hk1.jiuge.space"
        prefs.gatewayBaseUrl = "http://192.168.50.99:58900"
        prefs.lanServerUrl = "http://192.168.50.99:58900"
        val proceedCallsErr = AtomicInteger(0)
        val reqErr = Request.Builder()
            .url("http://192.168.50.99:58900/gateway/status")
            .header("Authorization", "Bearer token-host-a")
            .build()
        var caughtConnect = false
        try {
            interceptor.intercept(FakeChain(reqErr) { _ ->
                proceedCallsErr.incrementAndGet()
                GatewayRuntimeState.bumpEpoch()
                prefs.primaryCloudUrl = "https://r-825a5a50.hk3.multigravity.app"
                prefs.gatewayBaseUrl = "https://r-825a5a50.hk3.multigravity.app"
                throw ConnectException("host unreachable")
            })
        } catch (_: ConnectException) {
            caughtConnect = true
        }
        assertTrue("Original ConnectException should propagate cleanly", caughtConnect)
        assertEquals("Stale ConnectException must not failover to new gateway's cloud URL", 1, proceedCallsErr.get())
        assertEquals(0, migrationInvocations.get())
    }

    @Test
    fun cacheManagerSwitchNamespaceFlushesPendingWritesAsyncToPreviousNamespace() {
        val fakeCtx = SwitchTestContext(tempFolder.newFolder("cache-switch-async"))
        val cache = CacheManager(fakeCtx)
        cache.switchStorageNamespace("gw_alpha")
        cache.saveSession(
            CachedChatSession(
                cascadeId = "conv_alpha_1",
                title = "Alpha Session",
                messages = emptyList()
            )
        )

        // Switching to gw_beta clears in-memory state immediately and persists gw_alpha asynchronously.
        cache.switchStorageNamespace("gw_beta")
        assertNull(cache.loadSession("conv_alpha_1"))

        val deadline = System.currentTimeMillis() + 3_000L
        while (!cache.containsCachedSession("conv_alpha_1", "gw_alpha") && System.currentTimeMillis() < deadline) {
            Thread.sleep(15L)
        }
        assertTrue(
            "Pending write from previous namespace must be persisted asynchronously",
            cache.containsCachedSession("conv_alpha_1", "gw_alpha")
        )
    }

    @Test
    fun prefsClearDoesNotResurrectStaleCredentialsOrTouchDiskWhenCreatingGatewayProfileStore() {
        val root = tempFolder.newFolder("prefs-clear-strictmode")
        val strictCtx = SwitchTestContext(root)
        // Seed disk projects.json and stale secure credentials from a prior paired session.
        val projectsDir = File(File(File(root, "cache"), "AntigravityCache"), "json_cache").apply { mkdirs() }
        File(projectsDir, "projects.json").writeText("""[{"path":"/Users/test/antigravity-mobile"}]""", Charsets.UTF_8)

        val clearGate = CountDownLatch(1)
        val clearStarted = CountDownLatch(1)
        val blockingSecurePrefs = BlockingClearSharedPreferences(
            initial = mapOf(
                "device_token" to "stale-token-before-clear",
                "device_id" to "stale-device-id",
                "e2ee_key_b64" to "c3RhbGUtZTJlZQ==",
                "p_gw_alpha_device_token" to "stale-profile-token"
            ),
            clearStarted = clearStarted,
            clearGate = clearGate
        )

        val prefs = PreferencesManager(strictCtx, blockingSecurePrefs)
        assertEquals("stale-token-before-clear", prefs.readLegacyDeviceToken())
        assertEquals("stale-profile-token", prefs.readProfileDeviceToken("gw_alpha"))

        // Mirror MainActivity.onCreate: StrictMode activates after PreferencesManager.shared(),
        // right before prefs.clear() + MainSessionViewModel/GatewayProfileStore construction.
        strictCtx.forbidCacheDirOnThread(Thread.currentThread())
        try {
            prefs.clear()
            assertTrue("Async securePrefs.clear() should start on background executor", clearStarted.await(2, TimeUnit.SECONDS))

            // While securePrefs.clear() is still blocked in-flight, legacy/profile reads and
            // GatewayProfileStore migration MUST NOT resurrect old tokens or touch disk cache.
            assertNull("Legacy token must not resurrect during in-flight async clear()", prefs.readLegacyDeviceToken())
            assertNull("Legacy deviceId must not resurrect during in-flight async clear()", prefs.readLegacyDeviceId())
            assertNull("Legacy E2EE key must not resurrect during in-flight async clear()", prefs.readLegacyE2eeKeyB64())
            assertNull("Profile token must not resurrect during in-flight async clear()", prefs.readProfileDeviceToken("gw_alpha"))
            assertNull("cachedProjectsJson must stay null after clear() without touching disk", prefs.cachedProjectsJson)
            assertNull("gatewayPlatform must stay null after clear() without touching disk", prefs.gatewayPlatform)

            val store = GatewayProfileStore.createForTesting(strictCtx, prefs)
            assertTrue("GatewayProfileStore must not falsely migrate legacy_primary after clear()", store.profilesFlow.value.isEmpty())
            assertNull("Active profile id must remain null after clear()", store.activeProfileIdFlow.value)
            assertEquals("Zero getCacheDir() disk calls allowed on calling thread", 0, strictCtx.callingThreadCacheDirCalls.get())

            // Re-pairing while clear() is still draining must preserve FIFO ordering and return fresh secrets immediately.
            prefs.writeProfileCredentials("gw_fresh", "fresh-profile-token", "fresh-dev", null)
            prefs.deviceToken = "fresh-active-token"
            assertEquals("fresh-profile-token", prefs.readProfileDeviceToken("gw_fresh"))
            assertEquals("fresh-active-token", prefs.deviceToken)
        } finally {
            clearGate.countDown()
            strictCtx.forbidCacheDirOnThread(null)
        }

        val deadline = System.currentTimeMillis() + 2_000L
        while (blockingSecurePrefs.getString("device_token", null) != "fresh-active-token" && System.currentTimeMillis() < deadline) {
            Thread.sleep(10L)
        }
        assertEquals("fresh-active-token", blockingSecurePrefs.getString("device_token", null))
        assertEquals("fresh-profile-token", blockingSecurePrefs.getString("p_gw_fresh_device_token", null))
        assertNull("Old profile credential must be wiped once async clear finishes", blockingSecurePrefs.getString("p_gw_alpha_device_token", null))
    }

    @Test
    fun gatewayPlatformNeverReadsDiskOnMainThreadAndHydratesAsync() {
        val root = tempFolder.newFolder("gateway-platform-async")
        val strictCtx = SwitchTestContext(root)
        val profileProjectsDir = File(
            File(File(File(File(root, "cache"), "AntigravityCache"), "profiles"), "gw_mac"),
            "json_cache"
        ).apply { mkdirs() }
        File(profileProjectsDir, "projects.json").writeText("""[{"path":"/Users/alice/workspace"}]""", Charsets.UTF_8)

        val fakeSecurePrefs = InMemorySharedPreferences()
        val prefs = PreferencesManager(strictCtx, fakeSecurePrefs)

        val emptyProfile = GatewayProfile(
            id = "p_empty",
            gatewayId = "gw_empty",
            storageNamespace = "gw_empty_ns",
            displayName = "Empty",
            platform = null
        )
        val macProfile = GatewayProfile(
            id = "p_mac",
            gatewayId = "gw_mac",
            storageNamespace = "gw_mac",
            displayName = "Mac",
            platform = null
        )

        strictCtx.forbidCacheDirOnThread(Thread.currentThread())
        try {
            // Switch to empty namespace: must stay null without touching disk.
            GatewayRuntimeState.sync(emptyProfile.id, listOf(emptyProfile, macProfile))
            prefs.switchStorageNamespace(emptyProfile.storageNamespace)
            assertNull(prefs.gatewayPlatform)
            assertNull(prefs.gatewayPlatformFlow.value)

            // Switch to namespace with disk-backed projects.json: calling thread must still perform ZERO disk I/O.
            GatewayRuntimeState.sync(macProfile.id, listOf(emptyProfile, macProfile))
            prefs.switchStorageNamespace(macProfile.storageNamespace)
            prefs.gatewayPlatform
            assertEquals("Zero getCacheDir() calls allowed on calling thread", 0, strictCtx.callingThreadCacheDirCalls.get())
        } finally {
            strictCtx.forbidCacheDirOnThread(null)
        }

        // Background IO executor hydrates _gatewayPlatformFlow from profiles/gw_mac/json_cache/projects.json asynchronously.
        val deadline = System.currentTimeMillis() + 2_000L
        while (prefs.gatewayPlatformFlow.value != "darwin" && System.currentTimeMillis() < deadline) {
            Thread.sleep(15L)
        }
        assertEquals("darwin", prefs.gatewayPlatformFlow.value)

        // Once hydrated in memJsonCache, gatewayPlatform returns "darwin" without touching disk.
        strictCtx.forbidCacheDirOnThread(Thread.currentThread())
        try {
            assertEquals("darwin", prefs.gatewayPlatform)
            assertEquals(0, strictCtx.callingThreadCacheDirCalls.get())
        } finally {
            strictCtx.forbidCacheDirOnThread(null)
        }
    }

    @Test
    fun clearProfileCredentialsDoesNotResurrectBeforeAsyncApply() {
        val root = tempFolder.newFolder("clear-profile-creds-race")
        val ctx = SwitchTestContext(root)
        val editGate = CountDownLatch(1)
        val editStarted = CountDownLatch(1)
        val blockingSecurePrefs = BlockingRemoveSharedPreferences(
            initial = mapOf("p_gw_1_device_token" to "tok-gw-1"),
            removeStarted = editStarted,
            removeGate = editGate
        )

        val prefs = PreferencesManager(ctx, blockingSecurePrefs)
        assertEquals("tok-gw-1", prefs.readProfileDeviceToken("gw_1"))

        try {
            prefs.clearProfileCredentials("gw_1")
            assertTrue(editStarted.await(2, TimeUnit.SECONDS))
            assertNull(
                "Cleared profile token must not resurrect while async removal is in-flight",
                prefs.readProfileDeviceToken("gw_1")
            )
        } finally {
            editGate.countDown()
        }
    }

    private class FakeChain(
        private val req: Request,
        private val handler: (Request) -> Response
    ) : Interceptor.Chain {
        override fun request(): Request = req
        override fun proceed(request: Request): Response = handler(request)
        override fun connection(): Connection? = null
        override fun call(): Call = throw UnsupportedOperationException()
        override fun connectTimeoutMillis(): Int = 10_000
        override fun withConnectTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
        override fun readTimeoutMillis(): Int = 30_000
        override fun withReadTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
        override fun writeTimeoutMillis(): Int = 30_000
        override fun withWriteTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
    }

    private class SwitchTestContext(private val rootDir: File) : ContextWrapper(null) {
        private val prefsMap = ConcurrentHashMap<String, InMemorySharedPreferences>()
        @Volatile
        private var forbiddenCacheDirThread: Thread? = null
        val callingThreadCacheDirCalls = AtomicInteger(0)

        fun forbidCacheDirOnThread(thread: Thread?) {
            forbiddenCacheDirThread = thread
            if (thread != null) callingThreadCacheDirCalls.set(0)
        }

        override fun getApplicationContext(): Context = this
        override fun getSystemService(name: String): Any? = null
        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }
        override fun getCacheDir(): File {
            if (Thread.currentThread() === forbiddenCacheDirThread) {
                callingThreadCacheDirCalls.incrementAndGet()
            }
            return File(rootDir, "cache").apply { mkdirs() }
        }
        override fun getSharedPreferences(name: String, mode: Int): SharedPreferences =
            prefsMap.computeIfAbsent(name) { InMemorySharedPreferences() }
    }

    private class BlockingClearSharedPreferences(
        initial: Map<String, Any>,
        private val clearStarted: CountDownLatch,
        private val clearGate: CountDownLatch
    ) : SharedPreferences {
        private val store = ConcurrentHashMap<String, Any>(initial)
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
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(key: String?, value: String?) = apply { if (key != null) pending[key] = value }
            override fun putStringSet(key: String?, values: MutableSet<String>?) = apply { if (key != null) pending[key] = values?.toSet() }
            override fun putInt(key: String?, value: Int) = apply { if (key != null) pending[key] = value }
            override fun putLong(key: String?, value: Long) = apply { if (key != null) pending[key] = value }
            override fun putFloat(key: String?, value: Float) = apply { if (key != null) pending[key] = value }
            override fun putBoolean(key: String?, value: Boolean) = apply { if (key != null) pending[key] = value }
            override fun remove(key: String?) = apply { if (key != null) pending[key] = null }
            override fun clear() = apply { clearAll = true }
            override fun commit(): Boolean { apply(); return true }
            override fun apply() {
                if (clearAll) {
                    clearStarted.countDown()
                    clearGate.await(5, TimeUnit.SECONDS)
                    store.clear()
                }
                for ((k, v) in pending) {
                    if (v == null) store.remove(k) else store[k] = v
                }
                pending.clear()
                clearAll = false
            }
        }
    }

    private class BlockingRemoveSharedPreferences(
        initial: Map<String, Any>,
        private val removeStarted: CountDownLatch,
        private val removeGate: CountDownLatch
    ) : SharedPreferences {
        private val store = ConcurrentHashMap<String, Any>(initial)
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
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(key: String?, value: String?) = apply { if (key != null) pending[key] = value }
            override fun putStringSet(key: String?, values: MutableSet<String>?) = apply { if (key != null) pending[key] = values?.toSet() }
            override fun putInt(key: String?, value: Int) = apply { if (key != null) pending[key] = value }
            override fun putLong(key: String?, value: Long) = apply { if (key != null) pending[key] = value }
            override fun putFloat(key: String?, value: Float) = apply { if (key != null) pending[key] = value }
            override fun putBoolean(key: String?, value: Boolean) = apply { if (key != null) pending[key] = value }
            override fun remove(key: String?) = apply { if (key != null) pending[key] = null }
            override fun clear() = apply { clearAll = true }
            override fun commit(): Boolean { apply(); return true }
            override fun apply() {
                if (pending.values.any { it == null }) {
                    removeStarted.countDown()
                    removeGate.await(5, TimeUnit.SECONDS)
                }
                if (clearAll) store.clear()
                for ((k, v) in pending) {
                    if (v == null) store.remove(k) else store[k] = v
                }
                pending.clear()
                clearAll = false
            }
        }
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
        override fun putString(key: String?, value: String?): SharedPreferences.Editor = apply { if (key != null) pending[key] = value }
        override fun putStringSet(key: String?, values: MutableSet<String>?): SharedPreferences.Editor = apply { if (key != null) pending[key] = values?.toSet() }
        override fun putInt(key: String?, value: Int): SharedPreferences.Editor = apply { if (key != null) pending[key] = value }
        override fun putLong(key: String?, value: Long): SharedPreferences.Editor = apply { if (key != null) pending[key] = value }
        override fun putFloat(key: String?, value: Float): SharedPreferences.Editor = apply { if (key != null) pending[key] = value }
        override fun putBoolean(key: String?, value: Boolean): SharedPreferences.Editor = apply { if (key != null) pending[key] = value }
        override fun remove(key: String?): SharedPreferences.Editor = apply { if (key != null) pending[key] = null }
        override fun clear(): SharedPreferences.Editor = apply { clearAll = true }
        override fun commit(): Boolean { apply(); return true }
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
