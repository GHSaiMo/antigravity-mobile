package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.CachedChatSession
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

        override fun getApplicationContext(): Context = this
        override fun getSystemService(name: String): Any? = null
        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }
        override fun getCacheDir(): File = File(rootDir, "cache").apply { mkdirs() }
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
