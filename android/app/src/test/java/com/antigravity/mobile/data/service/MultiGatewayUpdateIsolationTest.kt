package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.GatewayRequestContext
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.GatewaySelfUpdateStatus
import com.antigravity.mobile.ui.util.loc
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader
import java.net.InetAddress
import java.net.ServerSocket
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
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
import kotlin.concurrent.thread

class MultiGatewayUpdateIsolationTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val servers = mutableListOf<ServerSocket>()

    @Before
    fun setUp() {
        GatewayRuntimeState.sync(null, emptyList())
        GatewayVersionGuard.resetForTest()
    }

    @After
    fun tearDown() {
        servers.forEach { runCatching { it.close() } }
        servers.clear()
        GatewayRuntimeState.sync(null, emptyList())
        GatewayVersionGuard.resetForTest()
    }

    private fun startMockGateway(
        gatewayId: String,
        version: String,
        recordedApplyAuths: CopyOnWriteArrayList<String>
    ): String {
        val server = ServerSocket(0, 16, InetAddress.getByName("127.0.0.1"))
        servers.add(server)
        thread(isDaemon = true, name = "mock-gw-$gatewayId") {
            while (!server.isClosed) {
                val sock = try {
                    server.accept()
                } catch (_: Exception) {
                    break
                }
                thread(isDaemon = true) {
                    sock.use { client ->
                        client.soTimeout = 3000
                        val reader = BufferedReader(InputStreamReader(client.getInputStream(), Charsets.UTF_8))
                        val reqLine = reader.readLine() ?: return@use
                        val parts = reqLine.split(" ")
                        val rawPath = parts.getOrNull(1).orEmpty()
                        val pathOnly = rawPath.substringBefore('?')
                        var authHeader = ""
                        var contentLen = 0
                        while (true) {
                            val line = reader.readLine() ?: break
                            if (line.isEmpty()) break
                            val idx = line.indexOf(':')
                            if (idx > 0) {
                                val k = line.substring(0, idx).trim()
                                val v = line.substring(idx + 1).trim()
                                if (k.equals("Authorization", ignoreCase = true)) authHeader = v
                                if (k.equals("Content-Length", ignoreCase = true)) contentLen = v.toIntOrNull() ?: 0
                            }
                        }
                        if (contentLen > 0) {
                            val skipBuf = CharArray(contentLen)
                            var read = 0
                            while (read < contentLen) {
                                val n = reader.read(skipBuf, read, contentLen - read)
                                if (n <= 0) break
                                read += n
                            }
                        }
                        val body = when (pathOnly) {
                            "/healthz" -> """{"ok":true,"platform":"windows","gateway_id":"$gatewayId"}"""
                            "/gateway/self/update/apply" -> {
                                recordedApplyAuths.add(authHeader)
                                """{"ok":true,"state":"downloading","targetVersion":"1.3.6"}"""
                            }
                            "/gateway/self/update" ->
                                """{"ok":true,"currentVersion":"$version","latestVersion":"1.3.6","updateAvailable":true,"canSelfUpdate":true,"channel":"stable"}"""
                            else -> """{"ok":true}"""
                        }
                        val bodyBytes = body.toByteArray(Charsets.UTF_8)
                        val resp = "HTTP/1.1 200 OK\r\n" +
                            "Content-Type: application/json\r\n" +
                            "Content-Length: ${bodyBytes.size}\r\n" +
                            "Connection: close\r\n\r\n"
                        val out = client.getOutputStream()
                        out.write(resp.toByteArray(Charsets.UTF_8))
                        out.write(bodyBytes)
                        out.flush()
                    }
                }
            }
        }
        return "http://127.0.0.1:${server.localPort}"
    }

    @Test
    fun originOwnership_blocksCrossProfileLanAndCloudSelfHealing() {
        val ctx = TestContext(tempFolder.newFolder("origin-guard"))
        val prefs = PreferencesManager(ctx)
        prefs.lanServerUrl = "http://192.168.50.20:58900"
        prefs.primaryCloudUrl = "https://r-bbbb2222.hk1.multigravity.app"
        prefs.gatewayBaseUrl = "http://192.168.50.20:58900"

        val profA = GatewayProfile(
            id = "prof_a",
            gatewayId = "gw_aaaa111122223333",
            storageNamespace = "prof_a",
            displayName = "笔记本 A",
            gatewayBaseUrl = "http://192.168.50.10:58900",
            lanServerUrl = "http://192.168.50.10:58900",
            primaryCloudUrl = "https://r-aaaa1111.hk1.multigravity.app"
        )
        val profB = GatewayProfile(
            id = "prof_b",
            gatewayId = "gw_bbbb111122223333",
            storageNamespace = "prof_b",
            displayName = "台式机 B",
            gatewayBaseUrl = "http://192.168.50.20:58900",
            lanServerUrl = "http://192.168.50.20:58900",
            primaryCloudUrl = "https://r-bbbb2222.hk1.multigravity.app"
        )
        GatewayRuntimeState.sync(activeId = profB.id, profiles = listOf(profA, profB))

        assertTrue(GatewayRuntimeState.isOriginOwnedByInactiveProfile("http://192.168.50.10:58900"))
        assertTrue(GatewayRuntimeState.isOriginOwnedByInactiveProfile("http://192.168.50.10:58900/"))
        assertTrue(GatewayRuntimeState.isOriginOwnedByInactiveProfile("https://r-aaaa1111.hk1.multigravity.app"))
        assertFalse(GatewayRuntimeState.isOriginOwnedByInactiveProfile("http://192.168.50.20:58900"))
        assertTrue(GatewayRuntimeState.isOriginOwnedByOtherProfile("http://192.168.50.20:58900", excludingProfileId = profA.id))
        assertFalse(GatewayRuntimeState.isOriginOwnedByOtherProfile("http://192.168.50.10:58900", excludingProfileId = profA.id))

        // Attempting to self-heal active Profile B with Profile A's LAN or Cloud URL must be rejected.
        assertFalse(ConnectionManager.applyAdvertisedLanUrl("http://192.168.50.10:58900", prefs))
        assertEquals("http://192.168.50.20:58900", prefs.lanServerUrl)

        ConnectionManager.applyAdvertisedCloudUrl(
            rawHeader = "https://r-aaaa1111.hk1.multigravity.app",
            prefs = prefs,
            trustedByE2ee = true
        )
        assertEquals("https://r-bbbb2222.hk1.multigravity.app", prefs.primaryCloudUrl)

        // Fresh unowned LAN IP for active Profile B should still be accepted.
        assertTrue(ConnectionManager.applyAdvertisedLanUrl("http://192.168.50.99:58900", prefs))
        assertEquals("http://192.168.50.99:58900", prefs.lanServerUrl)
    }

    @Test
    fun versionGuard_rejectsStaleEpochAndClearsSynchronouslyOnReset() {
        val ctx = TestContext(tempFolder.newFolder("vg-epoch"))
        val prefs = PreferencesManager(ctx)
        val epoch1 = GatewayRuntimeState.epoch

        GatewayVersionGuard.observeSelfUpdateStatus(
            status = GatewaySelfUpdateStatus(ok = true, currentVersion = "1.0.0", latestVersion = "9.9.9", updateAvailable = true),
            context = ctx,
            prefs = prefs,
            expectedEpoch = epoch1
        )
        assertEquals("1.0.0", GatewayVersionGuard.lastKnownGatewayVersion.value)
        assertNotNull(GatewayVersionGuard.activeMismatch.value)

        // Gateway switch bumps epoch and resets version guard synchronously.
        GatewayRuntimeState.bumpEpoch()
        GatewayVersionGuard.resetForGatewaySwitch()
        assertNull(GatewayVersionGuard.lastKnownGatewayVersion.value)
        assertNull(GatewayVersionGuard.activeMismatch.value)
        assertFalse(GatewayVersionGuard.shouldPresentAlert.value)

        // Late response from old epoch must be silently ignored.
        GatewayVersionGuard.observeSelfUpdateStatus(
            status = GatewaySelfUpdateStatus(ok = true, currentVersion = "1.0.0", latestVersion = "9.9.9", updateAvailable = true),
            context = ctx,
            prefs = prefs,
            expectedEpoch = epoch1
        )
        assertNull(GatewayVersionGuard.lastKnownGatewayVersion.value)
        assertNull(GatewayVersionGuard.activeMismatch.value)
    }

    @Test
    fun contextPinnedSelfUpdate_routesExclusivelyToTargetEvenWhenOtherGatewayIsActive() = runBlocking {
        val applyHitsA = CopyOnWriteArrayList<String>()
        val applyHitsB = CopyOnWriteArrayList<String>()
        val urlA = startMockGateway("gw_aaaa111122223333", "1.3.4", applyHitsA)
        val urlB = startMockGateway("gw_bbbb111122223333", "1.3.3", applyHitsB)

        val ctx = TestContext(tempFolder.newFolder("pinned-apply"))
        val prefs = PreferencesManager(ctx)
        // Global active prefs point to Device A (the WRONG target).
        prefs.gatewayBaseUrl = urlA
        prefs.lanServerUrl = urlA
        prefs.deviceToken = "tok_device_a"

        val profA = GatewayProfile(
            id = "prof_a",
            gatewayId = "gw_aaaa111122223333",
            displayName = "笔记本 A",
            gatewayBaseUrl = urlA,
            lanServerUrl = urlA
        )
        val profB = GatewayProfile(
            id = "prof_b",
            gatewayId = "gw_bbbb111122223333",
            displayName = "台式机 B",
            gatewayBaseUrl = urlB,
            lanServerUrl = urlB
        )
        GatewayRuntimeState.sync(activeId = profA.id, profiles = listOf(profA, profB))

        val cm = ConnectionManager(ctx)
        val api = ApiClient(ctx, prefs, cm)
        val ctxB = GatewayRequestContext(
            profileId = profB.id,
            gatewayId = profB.gatewayId,
            displayName = profB.displayName,
            deviceId = "dev_b",
            deviceToken = "tok_device_b",
            e2eeKey = null,
            e2eeRequiredHosts = emptySet(),
            lanUrl = urlB,
            customUrl = null,
            cloudUrl = null,
            activeUrl = urlB
        )

        val (verifiedBase, err) = api.resolveVerifiedContextBaseUrl(
            context = ctxB,
            connectionManager = cm,
            requireIdentityCheck = true
        )
        assertNull(err)
        assertEquals(urlB, verifiedBase)

        val applyRes = api.applyGatewaySelfUpdate(
            channel = "stable",
            baseUrlOverride = verifiedBase,
            context = ctxB
        )
        assertTrue("Expected pinned apply to succeed, got $applyRes", applyRes.isSuccess)
        assertEquals("Device A must receive ZERO upgrade commands", 0, applyHitsA.size)
        assertEquals("Device B must receive exactly ONE upgrade command", 1, applyHitsB.size)
        assertEquals("Bearer tok_device_b", applyHitsB.first())
    }

    @Test
    fun identityMismatch_blocksUpgradeWhenTargetUrlPointsToWrongGateway() = runBlocking {
        val applyHitsA = CopyOnWriteArrayList<String>()
        val urlA = startMockGateway("gw_aaaa111122223333", "1.3.4", applyHitsA)

        val ctx = TestContext(tempFolder.newFolder("identity-block"))
        val prefs = PreferencesManager(ctx)
        val cm = ConnectionManager(ctx)
        val api = ApiClient(ctx, prefs, cm)

        // Simulate DHCP/EasyTier IP collision: Profile B's stored URL now answers with Device A's gateway_id.
        val pollutedCtxB = GatewayRequestContext(
            profileId = "prof_b",
            gatewayId = "gw_bbbb111122223333",
            displayName = "台式机 B",
            deviceId = "dev_b",
            deviceToken = "tok_device_b",
            e2eeKey = null,
            e2eeRequiredHosts = emptySet(),
            lanUrl = urlA,
            customUrl = null,
            cloudUrl = null,
            activeUrl = urlA
        )

        val (verifiedBase, err) = api.resolveVerifiedContextBaseUrl(
            context = pollutedCtxB,
            connectionManager = cm,
            requireIdentityCheck = true
        )
        assertNull("Mismatched host must be rejected before sending upgrade", verifiedBase)
        assertEquals("目标主机地址与网关身份不匹配，已阻止误发升级指令".loc, err)

        val applyRes = api.applyGatewaySelfUpdate(channel = "stable", context = pollutedCtxB)
        assertTrue("applyGatewaySelfUpdate must fail on identity mismatch", applyRes.isFailure)
        assertEquals("Wrong gateway must receive ZERO upgrade commands", 0, applyHitsA.size)
    }

    @Test
    fun identityMismatch_skipsCollidingLanAndFallsBackToVerifiedEndpoint() = runBlocking {
        val applyHitsA = CopyOnWriteArrayList<String>()
        val applyHitsB = CopyOnWriteArrayList<String>()
        val urlA = startMockGateway("gw_aaaa111122223333", "1.3.4", applyHitsA)
        val urlB = startMockGateway("gw_bbbb111122223333", "1.3.3", applyHitsB)

        val ctx = TestContext(tempFolder.newFolder("identity-fallback"))
        val prefs = PreferencesManager(ctx)
        val cm = ConnectionManager(ctx)
        val api = ApiClient(ctx, prefs, cm)

        // First candidate (lanUrl) points to Device A (wrong gateway_id); second candidate (customUrl) points to Device B.
        val ctxB = GatewayRequestContext(
            profileId = "prof_b",
            gatewayId = "gw_bbbb111122223333",
            displayName = "台式机 B",
            deviceId = "dev_b",
            deviceToken = "tok_device_b",
            e2eeKey = null,
            e2eeRequiredHosts = emptySet(),
            lanUrl = urlA,
            customUrl = urlB,
            cloudUrl = null,
            activeUrl = urlA
        )

        val (verifiedBase, err) = api.resolveVerifiedContextBaseUrl(
            context = ctxB,
            connectionManager = cm,
            requireIdentityCheck = true
        )
        assertNull(err)
        assertEquals("Should skip wrong-identity lanUrl and select verified Device B endpoint", urlB, verifiedBase)
    }

    private class TestContext(private val rootDir: File) : ContextWrapper(null) {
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
                if (clearAll) store.clear()
                for ((k, v) in pending) {
                    if (v == null) store.remove(k) else store[k] = v
                }
                pending.clear()
                clearAll = false
            }
        }
    }
}
