package com.antigravity.mobile

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.DocumentCacheManager
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.E2eeWebSocketHelper
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.RelayPoolResolver
import com.antigravity.mobile.data.service.SharedOkHttpClient
import com.antigravity.mobile.ui.components.buildSafeSidecarGatewayUrl
import com.antigravity.mobile.ui.components.resolveExportFileName
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.viewmodel.isAllowedLocalPreviewFile
import okhttp3.Request
import okhttp3.WebSocket
import okio.ByteString
import okio.ByteString.Companion.toByteString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class SecurityWave4AuditTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    // --- 1. CacheManager & PreferencesManager Storage Namespace / Path Traversal ---

    @Test
    fun cacheManager_sanitizesStorageNamespacesExtensionsAndContainedChildren() {
        // Blank preserves legacy unscoped root namespace; traversal & reserved names hash deterministically.
        assertEquals("", CacheManager.sanitizeStorageNamespace("   "))
        val evilNs = listOf("../../shared_prefs", "..", ".", "a/b\\c", "profiles")
        for (raw in evilNs) {
            val safe = CacheManager.sanitizeStorageNamespace(raw)
            assertTrue("Expected hashed safe namespace for '$raw', got '$safe'", safe.startsWith("gw_"))
            assertFalse("Must not contain '/': '$safe'", safe.contains('/'))
            assertFalse("Must not contain '\\\\': '$safe'", safe.contains('\\'))
            assertFalse("Must not contain '..': '$safe'", safe.contains(".."))
            assertFalse("Must not equal 'profiles': '$safe'", safe.equals("profiles", ignoreCase = true))
        }
        assertEquals("default", CacheManager.sanitizeStorageNamespace("default"))
        assertEquals("gw_alpha-01", CacheManager.sanitizeStorageNamespace("gw_alpha-01"))

        // Media extension sanitization blocks path traversal and keeps safe extensions.
        assertEquals("png", CacheManager.sanitizeMediaExt(".PNG"))
        assertEquals("webp", CacheManager.sanitizeMediaExt("webp"))
        assertEquals("bin", CacheManager.sanitizeMediaExt("../../etc/passwd"))
        assertEquals("bin", CacheManager.sanitizeMediaExt("jpg/../../../evil"))
        assertNull(CacheManager.sanitizeMediaExtOrNull("../sh"))
        assertNull(CacheManager.sanitizeMediaExtOrNull("a.b"))

        // Canonical containment rejects escapes.
        val parent = tempFolder.newFolder("cache_parent")
        assertNull(CacheManager.resolveContainedChild(parent, "../escape.txt"))
        assertNull(CacheManager.resolveContainedChild(parent, "sub/file.txt"))
        assertNull(CacheManager.resolveContainedChild(parent, "sub\\file.txt"))
        assertNull(CacheManager.resolveContainedChild(parent, ".."))
        assertNull(CacheManager.resolveContainedChild(parent, "."))
        val safeChild = CacheManager.resolveContainedChild(parent, "valid_file.json")
        assertNotNull(safeChild)
        assertEquals(parent.canonicalFile, safeChild!!.canonicalFile.parentFile)
    }

    @Test
    fun preferencesManager_sanitizesDraftDirKeysAndSortsDraftImagesNumerically() {
        assertEquals("cascade_test_123", PreferencesManager.sanitizeDraftDirKey("cascade/test:123"))
        for (bad in listOf("..", ".", "../../shared_prefs", "profiles", "  ")) {
            val safe = PreferencesManager.sanitizeDraftDirKey(bad)
            assertFalse("Unsafe draft key '$safe' for '$bad'", safe.contains('/') || safe.contains('\\') || safe.contains(".."))
            assertFalse("Must not equal 'profiles'", safe.equals("profiles", ignoreCase = true))
        }

        val names = listOf("draft_10.png", "draft_2.png", "draft_1.png", "draft_0.png", "draft_11.png")
        val sorted = names.sortedWith(compareBy({ PreferencesManager.parseDraftImageSortIndex(it) }, { it }))
        assertEquals(
            listOf("draft_0.png", "draft_1.png", "draft_2.png", "draft_10.png", "draft_11.png"),
            sorted
        )
    }

    // --- 2. Arbitrary Local File Preview Allowlist ---

    @Test
    fun localPreviewAllowlist_permitsSafeAppSubdirsAndBlocksPrivateFilesAndTraversal() {
        val appRoot = tempFolder.newFolder("app_sandbox")
        val cacheDir = File(appRoot, "cache").apply { mkdirs() }
        val filesDir = File(appRoot, "files").apply { mkdirs() }
        val sharedPrefsDir = File(appRoot, "shared_prefs").apply { mkdirs() }

        fun makeFile(base: File, relPath: String): File =
            File(base, relPath).apply {
                parentFile?.mkdirs()
                writeText("content")
            }

        // Allowed safe subdirectories
        val allowedDraft = makeFile(cacheDir, "draft_files/abc/report.pdf")
        val allowedMedia = makeFile(cacheDir, "AntigravityCache/media_cache/img.png")
        val allowedDoc = makeFile(cacheDir, "antigravity_documents/profiles/gw1/plan.pdf")
        val allowedShare = makeFile(cacheDir, "pending_share/1234-note.txt")
        val allowedWeChat = makeFile(cacheDir, "wechat_entries/entry.pdf")
        val allowedFilesDraft = makeFile(filesDir, "draft_files/c1/doc.docx")

        assertTrue(isAllowedLocalPreviewFile(allowedDraft, cacheDir, filesDir))
        assertTrue(isAllowedLocalPreviewFile(allowedMedia, cacheDir, filesDir))
        assertTrue(isAllowedLocalPreviewFile(allowedDoc, cacheDir, filesDir))
        assertTrue(isAllowedLocalPreviewFile(allowedShare, cacheDir, filesDir))
        assertTrue(isAllowedLocalPreviewFile(allowedWeChat, cacheDir, filesDir))
        assertTrue(isAllowedLocalPreviewFile(allowedFilesDraft, cacheDir, filesDir))

        // Blocked app-private files, cached sessions, shared_prefs, traversal, empty files, and directories
        val blockedPrefs = makeFile(sharedPrefsDir, "agy_secure_prefs.xml")
        val blockedProfiles = makeFile(filesDir, "gateway_profiles.json")
        val blockedSession = makeFile(cacheDir, "AntigravityCache/sessions/cascade_1.json")
        val blockedJsonCache = makeFile(cacheDir, "AntigravityCache/json_cache/models.json")
        val blockedTraversal = File(cacheDir, "draft_files/../../shared_prefs/agy_secure_prefs.xml")
        val emptyAllowed = File(cacheDir, "draft_files/empty.pdf").apply { parentFile?.mkdirs(); writeText("") }

        assertFalse(isAllowedLocalPreviewFile(blockedPrefs, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(blockedProfiles, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(blockedSession, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(blockedJsonCache, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(blockedTraversal, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(emptyAllowed, cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(File(cacheDir, "draft_files"), cacheDir, filesDir))
        assertFalse(isAllowedLocalPreviewFile(allowedDraft, null, null))
    }

    // --- 3. Sidecar Link Path Traversal & Ticket/Fragment Safety ---

    @Test
    fun buildSafeSidecarGatewayUrl_blocksTraversalAndInsertsTicketBeforeFragment() {
        val base = "https://gw.example.com/"

        // Valid sidecar URLs
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/my-plugin/index.html?ticket=tok123",
            buildSafeSidecarGatewayUrl(base, "sidecar://my-plugin/index.html", "tok123")
        )
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/my-plugin/view?tab=1&ticket=tok%2B1#section-2",
            buildSafeSidecarGatewayUrl(base, "sidecar://my-plugin/view?tab=1#section-2", "tok+1")
        )
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/my-plugin#top",
            buildSafeSidecarGatewayUrl(base, "sidecar://my-plugin#top", null)
        )
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/my-plugin?ticket=abc#top",
            buildSafeSidecarGatewayUrl(base, "sidecar://my-plugin#top", "abc")
        )

        // Attack inputs MUST return null
        val malicious = listOf(
            "sidecar://../../api/v1/admin",
            "sidecar://plugin/../../api/v1/files/raw",
            "sidecar://plugin/%2e%2e/secret",
            "sidecar://plugin/%2E%2E/secret",
            "sidecar://plugin/a%2fb",
            "sidecar://plugin\\..\\admin",
            "sidecar://../evil",
            "sidecar://.hidden/page",
            "sidecar://bad id/page",
            "sidecar://plugin/page\r\nX-Injected: 1",
            "https://evil.example.com/page",
            "sidecar://"
        )
        for (bad in malicious) {
            assertNull("Expected rejection for '$bad'", buildSafeSidecarGatewayUrl(base, bad, "secret_ticket"))
        }
        assertNull(buildSafeSidecarGatewayUrl("javascript://evil", "sidecar://plugin/index.html", "tok"))
    }

    @Test
    fun buildSafeSidecarGatewayUrl_injectsTrustedContextParamsBeforeFragmentAndOverridesSpoofed() {
        val base = "https://gw.example.com/"

        // 1. Appends mgy_cascade, mgy_theme, and ticket before #fragment
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/demo-plugin/view?tab=1&mgy_cascade=cid-123&mgy_theme=dark&ticket=tok%2B1#sec",
            buildSafeSidecarGatewayUrl(
                baseUrl = base,
                rawSidecarUrl = "sidecar://demo-plugin/view?tab=1#sec",
                ticket = "tok+1",
                mgyCascade = "cid-123",
                mgyTheme = "dark"
            )
        )

        // 2. Spoofed mgy_cascade, mgy_theme, and ticket in raw link are stripped and replaced while keeping plugin params
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/demo-plugin/panel?tab=1&view=aux&mgy_cascade=real-cid&mgy_theme=light&ticket=real-tok#top",
            buildSafeSidecarGatewayUrl(
                baseUrl = base,
                rawSidecarUrl = "sidecar://demo-plugin/panel?mgy_cascade=evil&mgy_theme=bad&MGY_CASCADE=evil2&ticket=fake&tab=1&view=aux#top",
                ticket = "real-tok",
                mgyCascade = "real-cid",
                mgyTheme = "light"
            )
        )

        // 3. Draft conversation (mgyCascade == null) still strips spoofed mgy_cascade while setting mgy_theme before #fragment
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/demo-plugin/panel?tab=2&mgy_theme=dark#end",
            buildSafeSidecarGatewayUrl(
                baseUrl = base,
                rawSidecarUrl = "sidecar://demo-plugin/panel?mgy_cascade=spoofed&tab=2#end",
                ticket = null,
                mgyCascade = null,
                mgyTheme = "dark"
            )
        )

        // 4. Even when all injected params are null, spoofed mgy_cascade/mgy_theme/ticket are still stripped
        assertEquals(
            "https://gw.example.com/gateway/sidecar-ui/demo-plugin/panel?tab=3#sec",
            buildSafeSidecarGatewayUrl(
                baseUrl = base,
                rawSidecarUrl = "sidecar://demo-plugin/panel?mgy_cascade=evil&mgy_theme=dark&ticket=fake&tab=3#sec"
            )
        )
    }

    // --- 4. RelayPoolResolver host_template Trust-Suffix Validation ---

    @Test
    fun relayPoolResolver_rejectsBroadTldAndInjectedTemplates() {
        assertEquals(".jp1.multigravity.app", RelayPoolResolver.extractValidTemplateSuffix("{sid}.jp1.multigravity.app"))
        assertEquals(".us1.example.com", RelayPoolResolver.extractValidTemplateSuffix("r-{sid}.us1.example.com"))

        // Malicious templates trying to poison trustedSuffixes or inject URL parts
        val badTemplates = listOf(
            "{sid}.com",
            "{sid}.app",
            "{sid}.evil.com/path",
            "{sid}.evil.com:8443",
            "user@{sid}.evil.com",
            "{sid}.evil.com?x=1",
            "{sid}.evil.com#frag",
            "*.{sid}.evil.com",
            "{sid}.*.evil.com",
            "{sid}.internal",
            "{sid}.local",
            "{sid}.localhost",
            "static.multigravity.app",
            "{sid}.{sid}.multigravity.app",
            ""
        )
        for (tmpl in badTemplates) {
            assertNull("Expected rejection for template '$tmpl'", RelayPoolResolver.extractValidTemplateSuffix(tmpl))
        }

        assertTrue(RelayPoolResolver.isValidExpandedRelayHost("a1b2c3d4.jp1.multigravity.app"))
        assertFalse(RelayPoolResolver.isValidExpandedRelayHost("a1b2c3d4.com"))
        assertFalse(RelayPoolResolver.isValidExpandedRelayHost("a1b2c3d4.evil.com/x"))
        assertFalse(RelayPoolResolver.isValidExpandedRelayHost("a1b2c3d4.local"))
    }

    // --- 5. E2EE WebSocket Handshake Gate ---

    @Test
    fun e2eeWebSocketWrapper_blocksSendsUntilFrame0HandshakeCompletes() {
        val key = ByteArray(32) { (it + 1).toByte() }
        val req = Request.Builder().url("https://relay.example.com/gateway/events").build()
        val wrapper = E2eeWebSocketHelper.E2eeWebSocketWrapper(
            originalRequest = req,
            deviceId = "dev-test-1",
            key = key,
            useSeq = false
        )
        val sentFrames = mutableListOf<ByteString>()
        val fakeRawWs = object : WebSocket {
            override fun request(): Request = req
            override fun queueSize(): Long = 0L
            override fun send(text: String): Boolean = false
            override fun send(bytes: ByteString): Boolean {
                sentFrames.add(bytes)
                return true
            }
            override fun close(code: Int, reason: String?): Boolean = true
            override fun cancel() {}
        }

        // Delegate attached before onOpen completes (for cancel/close)
        wrapper.attachDelegate(fakeRawWs)

        // Premature sends MUST fail without writing to rawWs or advancing c2sSeq
        assertFalse(wrapper.send("early-text"))
        assertFalse(wrapper.send("early-bytes".toByteArray().toByteString()))
        assertTrue("No frames may be written before frame0", sentFrames.isEmpty())
        assertEquals(0L, wrapper.currentC2sSeqForTest())

        // Complete handshake atomically with frame0 and seq v1 enabled
        val openFrame = E2eeCrypto.encrypt(
            key = key,
            plaintext = """{"path":"/gateway/events"}""".toByteArray(),
            aad = E2eeCrypto.frameAad("dev-test-1", "ws-open")
        ).toByteString()
        assertTrue(wrapper.completeHandshakeAndSendOpen(fakeRawWs, useSeq = true, openFrame = openFrame))
        assertEquals(1, sentFrames.size)
        assertEquals(openFrame, sentFrames[0])

        // Post-handshake send succeeds and encrypts with c2sSeq = 0 under ws-c2s:seq=0
        assertTrue(wrapper.send("hello"))
        assertEquals(2, sentFrames.size)
        assertEquals(1L, wrapper.currentC2sSeqForTest())

        val decrypted = E2eeCrypto.decrypt(
            key = key,
            frame = sentFrames[1].toByteArray(),
            aad = E2eeCrypto.frameSeqAad("dev-test-1", "ws-c2s", 0L)
        )
        assertEquals(1, decrypted[0].toInt())
        assertEquals("hello", String(decrypted, 1, decrypted.size - 1, Charsets.UTF_8))
    }

    // --- 6. VoiceCallManager.release() Preserves SharedOkHttpClient Dispatcher ---

    @Test
    fun voiceCallManagerRelease_doesNotShutDownSharedOkHttpClientDispatcher() {
        val ctx = FakeContext(tempFolder.newFolder("voice_ctx"))
        val manager = VoiceCallManager(ctx)

        manager.release()

        assertFalse(
            "VoiceCallManager.release() must NEVER shut down SharedOkHttpClient.dispatcher",
            SharedOkHttpClient.dispatcher.executorService.isShutdown
        )
        assertFalse(
            "VoiceCallManager.release() must NEVER terminate SharedOkHttpClient.dispatcher",
            SharedOkHttpClient.dispatcher.executorService.isTerminated
        )
    }

    // --- 7. DocumentCacheManager Pruning & Export Filename Sanitization ---

    @Test
    fun documentCacheManager_pruneRollingCacheRemovesExpiredAndEnforcesMaxBytes() {
        val ctx = FakeContext(tempFolder.newFolder("doc_cache_ctx"))
        val mgr = DocumentCacheManager(ctx)
        val dir = File(ctx.cacheDir, "antigravity_documents").apply { mkdirs() }

        // Expired file + etag sidecar (10 days old)
        val oldDoc = File(dir, "old.pdf").apply {
            writeBytes(ByteArray(2048) { 1 })
            setLastModified(System.currentTimeMillis() - 10L * 24L * 60L * 60L * 1000L)
        }
        val oldEtag = File(dir, "old.pdf.etag").apply { writeText("\"v1\"") }

        // Recent files exceeding 4096-byte budget
        val midDoc = File(dir, "mid.pdf").apply {
            writeBytes(ByteArray(3000) { 2 })
            setLastModified(System.currentTimeMillis() - 60_000L)
        }
        val midEtag = File(dir, "mid.pdf.etag").apply { writeText("\"v2\"") }
        val newDoc = File(dir, "new.pdf").apply {
            writeBytes(ByteArray(3000) { 3 })
            setLastModified(System.currentTimeMillis())
        }

        mgr.pruneRollingCacheNow(retentionDays = 7, maxBytes = 4096L)

        assertFalse("Expired document should be pruned", oldDoc.exists())
        assertFalse("Expired document's .etag sidecar should be pruned", oldEtag.exists())
        assertFalse("Older document exceeding maxBytes should be LRU-evicted", midDoc.exists())
        assertFalse("Evicted document's .etag sidecar should be removed", midEtag.exists())
        assertTrue("Most recent document within maxBytes should remain", newDoc.exists())
    }

    @Test
    fun resolveExportFileName_blocksTraversalAndDotNames() {
        val sampleFile = File(tempFolder.root, "report.pdf")
        val sanitized = resolveExportFileName("../../evil/name.pdf", sampleFile)
        assertFalse(sanitized.contains('/'))
        assertFalse(sanitized.contains('\\'))
        assertFalse(sanitized.startsWith("."))
        assertEquals("report.pdf", resolveExportFileName("..", sampleFile))
        assertEquals("report.pdf", resolveExportFileName(".", sampleFile))
    }

    // --- Minimal In-Memory Context Stub ---

    private class FakeContext(root: File) : ContextWrapper(null) {
        private val cacheDirFile = File(root, "cache").apply { mkdirs() }
        private val filesDirFile = File(root, "files").apply { mkdirs() }
        private val prefsMap = ConcurrentHashMap<String, SharedPreferences>()

        override fun getApplicationContext(): Context = this
        override fun getCacheDir(): File = cacheDirFile
        override fun getFilesDir(): File = filesDirFile
        override fun getPackageName(): String = "com.antigravity.mobile"
        override fun getSystemService(name: String): Any? = null
        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences =
            prefsMap.computeIfAbsent(name ?: "default") { InMemoryPrefs() }
    }

    private class InMemoryPrefs : SharedPreferences {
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
        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(k: String?, v: String?) = apply { if (k != null) pending[k] = v }
            override fun putStringSet(k: String?, v: MutableSet<String>?) = apply { if (k != null) pending[k] = v?.toSet() }
            override fun putInt(k: String?, v: Int) = apply { if (k != null) pending[k] = v }
            override fun putLong(k: String?, v: Long) = apply { if (k != null) pending[k] = v }
            override fun putFloat(k: String?, v: Float) = apply { if (k != null) pending[k] = v }
            override fun putBoolean(k: String?, v: Boolean) = apply { if (k != null) pending[k] = v }
            override fun remove(k: String?) = apply { if (k != null) pending[k] = null }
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
        override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }
}
