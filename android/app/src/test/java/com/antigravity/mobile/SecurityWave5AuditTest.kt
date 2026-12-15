package com.antigravity.mobile

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.CloudflareAccessAuth
import com.antigravity.mobile.data.service.PreferencesManager
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.Request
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
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader
import java.net.InetAddress
import java.net.ServerSocket
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

class SecurityWave5AuditTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun setUp() {
        CloudflareAccessAuth.clearAll()
    }

    @After
    fun tearDown() {
        CloudflareAccessAuth.clearAll()
    }

    @Test
    fun apiClientBuildMediaDownloadRequest_attachesAuthOnlyForConfiguredGatewayOrigins() {
        val ctx = FakeAuditContext(tempFolder.newFolder("media-auth"))
        val prefs = PreferencesManager(ctx, InMemoryPrefs())
        prefs.gatewayBaseUrl = "https://gw.example.com:8443"
        prefs.deviceToken = "secret-device-token"
        val api = ApiClient(ctx, prefs)

        // Configured gateway origin MUST receive Authorization header.
        val gwReq = api.buildMediaDownloadRequest("https://gw.example.com:8443/api/v1/attachments/clip.mp4".toHttpUrl())
        assertEquals("Bearer secret-device-token", gwReq.header("Authorization"))

        // Arbitrary external origin, different port, or downgraded scheme MUST NOT receive auth headers.
        val nonGatewayUrls = listOf(
            "https://attacker.example.net/steal.mp4",
            "https://gw.example.com:9443/api/v1/attachments/clip.mp4",
            "http://gw.example.com:8443/api/v1/attachments/clip.mp4",
            "https://cdn.example.com/video.mp4"
        )
        for (raw in nonGatewayUrls) {
            val req = api.buildMediaDownloadRequest(raw.toHttpUrl())
            assertNull("Must NOT send Authorization to non-gateway URL $raw", req.header("Authorization"))
            assertNull("Must NOT send X-Antigravity-Token to non-gateway URL $raw", req.header("X-Antigravity-Token"))
        }
    }

    @Test
    fun apiClientDownloadMediaToCache_omitsAuthOnThirdPartyOriginSanitizesExtAndEnforcesSizeLimit() = runBlocking {
        val ctx = FakeAuditContext(tempFolder.newFolder("media-dl"))
        val prefs = PreferencesManager(ctx, InMemoryPrefs())
        prefs.gatewayBaseUrl = "https://gw.example.com"
        prefs.deviceToken = "super-secret-token"
        val api = ApiClient(ctx, prefs)
        val cache = CacheManager(ctx)

        val observedAuth = AtomicReference<String?>("UNSET")
        val running = AtomicBoolean(true)
        val server = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val serverThread = Thread {
            while (running.get()) {
                val socket = try {
                    server.accept()
                } catch (_: Exception) {
                    break
                }
                try {
                    socket.use { s ->
                        val reader = BufferedReader(InputStreamReader(s.getInputStream(), Charsets.ISO_8859_1))
                        val requestLine = reader.readLine().orEmpty()
                        var authHeader: String? = null
                        while (true) {
                            val line = reader.readLine() ?: break
                            if (line.isEmpty()) break
                            if (line.startsWith("Authorization:", ignoreCase = true)) {
                                authHeader = line.substringAfter(':').trim()
                            }
                        }
                        val out = s.getOutputStream()
                        when {
                            requestLine.contains("/third-party/video") -> {
                                observedAuth.set(authHeader)
                                val body = "fake-mp4-bytes".toByteArray(Charsets.UTF_8)
                                val resp = "HTTP/1.1 200 OK\r\n" +
                                    "Content-Type: video/mp4\r\n" +
                                    "Content-Length: ${body.size}\r\n" +
                                    "Connection: close\r\n\r\n"
                                out.write(resp.toByteArray(Charsets.ISO_8859_1))
                                out.write(body)
                                out.flush()
                            }
                            requestLine.contains("/third-party/huge") -> {
                                val oversized = AttachmentRules.MAX_MEDIA_FILE_BYTES + 1024L
                                val resp = "HTTP/1.1 200 OK\r\n" +
                                    "Content-Type: video/mp4\r\n" +
                                    "Content-Length: $oversized\r\n" +
                                    "Connection: close\r\n\r\n"
                                out.write(resp.toByteArray(Charsets.ISO_8859_1))
                                out.flush()
                            }
                            else -> {
                                val resp = "HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
                                out.write(resp.toByteArray(Charsets.ISO_8859_1))
                                out.flush()
                            }
                        }
                    }
                } catch (_: Exception) {
                }
            }
        }.apply {
            isDaemon = true
            start()
        }

        try {
            val port = server.localPort

            // 1. Third-party origin (127.0.0.1:<port> != https://gw.example.com) must NOT receive Bearer token,
            //    and traversal extHint must be sanitized safely instead of throwing or escaping cacheDir.
            val url = "http://127.0.0.1:$port/third-party/video"
            val result = api.downloadMediaToCache(url, cache, extHint = "mp4/../../evil")
            assertTrue("Expected download success, got ${result.exceptionOrNull()}", result.isSuccess)
            assertNull("Third-party media origin must NEVER receive Authorization header", observedAuth.get())
            val cachedFile = result.getOrNull()
            assertNotNull(cachedFile)
            assertTrue(cachedFile!!.isFile)
            assertEquals("mp4", cachedFile.extension)
            assertEquals("fake-mp4-bytes", cachedFile.readText())

            // 2. Oversized Content-Length must fail closed before writing beyond limit.
            val hugeUrl = "http://127.0.0.1:$port/third-party/huge"
            val hugeResult = api.downloadMediaToCache(hugeUrl, cache, extHint = "mp4")
            assertTrue("Oversized media download must fail", hugeResult.isFailure)
            assertTrue(
                "Expected size-limit error, got ${hugeResult.exceptionOrNull()?.message}",
                hugeResult.exceptionOrNull()?.message?.contains("size limit", ignoreCase = true) == true
            )
        } finally {
            running.set(false)
            runCatching { server.close() }
            serverThread.join(1_000L)
        }
    }

    @Test
    fun preferencesManagerClear_wipesCloudflareAccessInMemoryAndInterceptorState() {
        val ctx = FakeAuditContext(tempFolder.newFolder("prefs-clear-cf"))
        val prefs = PreferencesManager(ctx, InMemoryPrefs())
        prefs.customServerUrl = "https://mgy.example.com"
        prefs.saveCloudflareAccessCredentials(
            clientId = "cid-secret-1.access",
            clientSecret = "secret-value-xyz"
        )

        val probeReq = Request.Builder().url("https://mgy.example.com/healthz").build()
        assertTrue(prefs.hasCloudflareAccessCredentials())
        assertEquals("cid-secret-1.access", prefs.cfAccessClientId)
        assertEquals("secret-value-xyz", prefs.cfAccessClientSecret)
        assertNotNull(CloudflareAccessAuth.resolveForRequest(probeReq))

        prefs.clear()

        assertFalse("prefs.clear() must clear hasCloudflareAccessCredentials()", prefs.hasCloudflareAccessCredentials())
        assertNull("prefs.clear() must wipe in-memory cfAccessClientId", prefs.cfAccessClientId)
        assertNull("prefs.clear() must wipe in-memory cfAccessClientSecret", prefs.cfAccessClientSecret)
        assertNull(
            "prefs.clear() must clear CloudflareAccessAuth runtime interceptor state",
            CloudflareAccessAuth.resolveForRequest(probeReq)
        )
    }

    private class FakeAuditContext(private val rootDir: File) : ContextWrapper(null) {
        private val prefsMap = ConcurrentHashMap<String, InMemoryPrefs>()

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }
        override fun getCacheDir(): File = File(rootDir, "cache").apply { mkdirs() }
        override fun getSystemService(name: String): Any? = null
        override fun getSharedPreferences(name: String, mode: Int): SharedPreferences =
            prefsMap.computeIfAbsent(name) { InMemoryPrefs() }
    }

    private class InMemoryPrefs : SharedPreferences {
        private val data = ConcurrentHashMap<String, Any?>()
        override fun getAll(): MutableMap<String, *> = HashMap(data)
        override fun getString(key: String?, defValue: String?): String? = (data[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            (data[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int = (data[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long = (data[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float = (data[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean = (data[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && data.containsKey(key)
        override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(k: String?, v: String?): SharedPreferences.Editor { if (k != null) pending[k] = v; return this }
            override fun putStringSet(k: String?, v: MutableSet<String>?): SharedPreferences.Editor { if (k != null) pending[k] = v?.toSet(); return this }
            override fun putInt(k: String?, v: Int): SharedPreferences.Editor { if (k != null) pending[k] = v; return this }
            override fun putLong(k: String?, v: Long): SharedPreferences.Editor { if (k != null) pending[k] = v; return this }
            override fun putFloat(k: String?, v: Float): SharedPreferences.Editor { if (k != null) pending[k] = v; return this }
            override fun putBoolean(k: String?, v: Boolean): SharedPreferences.Editor { if (k != null) pending[k] = v; return this }
            override fun remove(k: String?): SharedPreferences.Editor { if (k != null) pending[k] = null; return this }
            override fun clear(): SharedPreferences.Editor { clearAll = true; return this }
            override fun commit(): Boolean { apply(); return true }
            override fun apply() {
                if (clearAll) data.clear()
                for ((k, v) in pending) {
                    if (v == null) data.remove(k) else data[k] = v
                }
            }
        }
    }
}
