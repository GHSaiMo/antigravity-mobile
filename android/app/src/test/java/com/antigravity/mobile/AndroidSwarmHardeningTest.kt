package com.antigravity.mobile

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import android.hardware.biometrics.BiometricPrompt
import com.antigravity.mobile.data.model.ScheduledPromptItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DesktopWorkbenchLoopbackProxy
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.ShareZipArchiveValidator
import com.antigravity.mobile.data.service.encodeSinglePathSegment
import com.antigravity.mobile.ui.components.BoundedExpandStateCache
import com.antigravity.mobile.ui.components.QuickImageEditorRenderer
import com.antigravity.mobile.ui.components.shouldAllowBiometricAuthErrorPassthrough
import com.antigravity.mobile.ui.util.shouldReportUnexpectedVoiceWsClose
import com.antigravity.mobile.ui.util.toDictationWsBaseUrl
import com.antigravity.mobile.ui.viewmodel.restoreDeletedScheduledPrompt
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.ByteArrayInputStream
import java.io.File
import java.io.FileOutputStream
import java.util.concurrent.ConcurrentHashMap
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class AndroidSwarmHardeningTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun shareZipArchiveValidator_rejectsMultiEntrySub1MiBZipBomb() {
        val tempZip = File.createTempFile("mgy_multi_entry_bomb_", ".zip")
        try {
            // 4 entries of 512 KiB zeros each = 2 MiB total uncompressed, each < 1 MiB threshold,
            // compressed into a few KB (~400:1 aggregate ratio).
            val payload = ByteArray(512 * 1024)
            ZipOutputStream(FileOutputStream(tempZip)).use { zos ->
                for (i in 0 until 4) {
                    zos.putNextEntry(ZipEntry("chunk_$i.txt"))
                    zos.write(payload)
                    zos.closeEntry()
                }
            }
            assertTrue("Expected compact zip bomb file", tempZip.length() < 16 * 1024)

            val result = ShareZipArchiveValidator.inspect(tempZip, "bomb.zip")
            assertTrue(
                "Multi-entry sub-1MiB zip bomb must be rejected by aggregate ratio guard, got $result",
                result is ShareZipArchiveValidator.InspectionResult.Rejected
            )
        } finally {
            tempZip.delete()
        }
    }

    @Test
    fun shareZipArchiveValidator_allowsNormalCompressedArchive() {
        val tempZip = File.createTempFile("mgy_normal_", ".zip")
        try {
            val content = "2026-06-01 10:00:00 Alice: Hello\n2026-06-01 10:01:00 Bob: World\n"
            ZipOutputStream(FileOutputStream(tempZip)).use { zos ->
                zos.putNextEntry(ZipEntry("chat.txt"))
                zos.write(content.toByteArray(Charsets.UTF_8))
                zos.closeEntry()
            }
            val result = ShareZipArchiveValidator.inspect(tempZip, "normal.zip")
            assertTrue("Expected normal archive to pass, got $result", result is ShareZipArchiveValidator.InspectionResult.Valid)
        } finally {
            tempZip.delete()
        }
    }

    @Test
    fun shareDevicePairing_biometricErrorFailsClosedExceptNoCredential() {
        assertTrue(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_NO_DEVICE_CREDENTIAL))
        assertFalse(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_HW_UNAVAILABLE))
        assertFalse(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_HW_NOT_PRESENT))
        assertFalse(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_NO_BIOMETRICS))
        assertFalse(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED))
        assertFalse(shouldAllowBiometricAuthErrorPassthrough(BiometricPrompt.BIOMETRIC_ERROR_LOCKOUT))
    }

    @Test
    fun diagnosticAndErrorReportSanitizers_redactFragmentGuestTokensPairUrisAndHeaders() {
        val guestUrl = "https://relay.multigravity.app/share#g=secretGuestTok998877&k=e2eeKey12345"
        val fragToken = "https://example.com/pair#t=oneTimePairTok&token=abc123456"
        val pairUri = "agy://pair?host=192.168.1.10&port=58900&code=998877&pk=pubKeySecret"
        val headerLine = "X-Device-Token: devtok_supersecret\nCookie: agy_dt=cookieSecretValue\nCF-Access-Client-Id: cf_id_secret"

        val diagClean = DiagnosticLogStore.sanitize("$guestUrl $fragToken $pairUri\n$headerLine")
        assertFalse("Guest #g= token leaked in DiagnosticLogStore: $diagClean", diagClean.contains("secretGuestTok998877"))
        assertFalse("Fragment #k= secret leaked in DiagnosticLogStore: $diagClean", diagClean.contains("e2eeKey12345"))
        assertFalse("Fragment #t= secret leaked in DiagnosticLogStore: $diagClean", diagClean.contains("oneTimePairTok"))
        assertFalse("Fragment token leaked in DiagnosticLogStore: $diagClean", diagClean.contains("abc123456"))
        assertFalse("Pair URI code leaked in DiagnosticLogStore: $diagClean", diagClean.contains("998877"))
        assertFalse("Device token leaked in DiagnosticLogStore: $diagClean", diagClean.contains("devtok_supersecret"))
        assertFalse("Cookie leaked in DiagnosticLogStore: $diagClean", diagClean.contains("cookieSecretValue"))
        assertFalse("CF-Access-Client-Id leaked in DiagnosticLogStore: $diagClean", diagClean.contains("cf_id_secret"))

        val reportClean = ErrorDiagnostics.sanitizeForReport("$guestUrl $fragToken $pairUri\n$headerLine")
        assertFalse("Guest #g= token leaked in ErrorDiagnostics: $reportClean", reportClean.contains("secretGuestTok998877"))
        assertFalse("Fragment #k= secret leaked in ErrorDiagnostics: $reportClean", reportClean.contains("e2eeKey12345"))
        assertFalse("Fragment #t= secret leaked in ErrorDiagnostics: $reportClean", reportClean.contains("oneTimePairTok"))
        assertFalse("Fragment token leaked in ErrorDiagnostics: $reportClean", reportClean.contains("abc123456"))
        assertFalse("Pair URI leaked in ErrorDiagnostics: $reportClean", reportClean.contains("pubKeySecret"))
        assertFalse("X-Device-Token leaked in ErrorDiagnostics: $reportClean", reportClean.contains("devtok_supersecret"))
        assertFalse("Cookie leaked in ErrorDiagnostics: $reportClean", reportClean.contains("cookieSecretValue"))
    }

    @Test
    fun encodeSinglePathSegment_rejectsTraversalSeparatorsAndControlChars() {
        assertEquals("sess_abc-123", encodeSinglePathSegment("  sess_abc-123  "))
        assertEquals("id%20with%20space", encodeSinglePathSegment("id with space"))
        assertNull(encodeSinglePathSegment(""))
        assertNull(encodeSinglePathSegment("   "))
        assertNull(encodeSinglePathSegment("."))
        assertNull(encodeSinglePathSegment(".."))
        assertNull(encodeSinglePathSegment("../admin"))
        assertNull(encodeSinglePathSegment("foo/bar"))
        assertNull(encodeSinglePathSegment("foo\\bar"))
        assertNull(encodeSinglePathSegment("bad\u0000id"))
        assertNull(encodeSinglePathSegment("bad\r\nid"))
    }

    @Test
    fun dictationWsBaseUrl_convertsSchemeCaseInsensitively() {
        assertEquals("wss://gw.example.com", toDictationWsBaseUrl("HTTPS://gw.example.com/"))
        assertEquals("ws://192.168.1.10:58900", toDictationWsBaseUrl("HTTP://192.168.1.10:58900///"))
        assertEquals("wss://relay.example.com/path", toDictationWsBaseUrl("https://relay.example.com/path/"))
    }

    @Test
    fun voiceCallWsClose_reportsFailureOnlyOnAbnormalCloseCode() {
        assertFalse(shouldReportUnexpectedVoiceWsClose(1000))
        assertTrue(shouldReportUnexpectedVoiceWsClose(1001))
        assertTrue(shouldReportUnexpectedVoiceWsClose(1006))
        assertTrue(shouldReportUnexpectedVoiceWsClose(1008))
    }

    @Test
    fun loopbackProxy_disposePermanentlyPreventsEnsureStartedRestartWhileStopAllowsRestart() {
        val ctx = TestContext(tempFolder.newFolder("loopback-dispose"))
        val prefs = PreferencesManager(ctx)
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
        val proxy = DesktopWorkbenchLoopbackProxy(apiClient = apiClient, prefs = prefs, connectionManager = null)

        try {
            assertTrue(proxy.ensureStarted())
            assertTrue(proxy.isRunning)
            assertTrue(proxy.port > 0)

            // stop() remains restartable for tests/explicit restarts
            proxy.stop()
            assertFalse(proxy.isRunning)
            assertFalse(proxy.isDisposed)
            assertTrue(proxy.ensureStarted())
            assertTrue(proxy.isRunning)

            // dispose() permanently prevents late background ensureStarted() from re-binding a socket
            proxy.dispose()
            assertTrue(proxy.isDisposed)
            assertFalse(proxy.isRunning)
            assertEquals(0, proxy.port)
            assertFalse(proxy.ensureStarted())
            assertFalse(proxy.isRunning)
            assertEquals(0, proxy.port)
            assertNull(proxy.originUrl())
        } finally {
            proxy.dispose()
        }
    }

    @Test
    fun restoreDeletedScheduledPrompt_preservesConcurrentMutationsAndSortsDeterministically() {
        val failedDelete = ScheduledPromptItem(
            id = "sched-2",
            cascadeId = "cid-1",
            text = "Second",
            deliverAtMs = 2_000L
        )
        val concurrentAdded = ScheduledPromptItem(
            id = "sched-3",
            cascadeId = "cid-1",
            text = "Third",
            deliverAtMs = 3_000L
        )
        val earlier = ScheduledPromptItem(
            id = "sched-1",
            cascadeId = "cid-1",
            text = "First",
            deliverAtMs = 1_000L
        )

        val restored = restoreDeletedScheduledPrompt(
            current = listOf(concurrentAdded, earlier),
            failedItem = failedDelete
        )
        assertEquals(listOf("sched-1", "sched-2", "sched-3"), restored.map { it.id })

        // Deduplicates if item was already restored by a concurrent WS refresh
        val deduped = restoreDeletedScheduledPrompt(
            current = restored,
            failedItem = failedDelete
        )
        assertEquals(listOf("sched-1", "sched-2", "sched-3"), deduped.map { it.id })
    }

    @Test
    fun quickImageEditor_readBoundedEditorInputBytesEnforcesCeiling() {
        val exact = ByteArray(128) { it.toByte() }
        val ok = QuickImageEditorRenderer.readBoundedEditorInputBytes(ByteArrayInputStream(exact), maxBytes = 128)
        assertNotNull(ok)
        assertArrayEquals(exact, ok)

        val overflow = ByteArray(129) { 1 }
        assertNull(QuickImageEditorRenderer.readBoundedEditorInputBytes(ByteArrayInputStream(overflow), maxBytes = 128))
    }

    @Test
    fun scheduledExpandStateCache_enforcesLruCap() {
        val cache = BoundedExpandStateCache(maxEntries = 3)
        cache.put("c1", true)
        cache.put("c2", false)
        cache.put("c3", true)
        // Touch c1 so c2 becomes least recently used
        assertEquals(true, cache.get("c1"))
        cache.put("c4", false)

        assertEquals(3, cache.size())
        assertEquals(true, cache.get("c1"))
        assertNull(cache.get("c2"))
        assertEquals(true, cache.get("c3"))
        assertEquals(false, cache.get("c4"))
    }

    private class TestContext(private val rootDir: File) : ContextWrapper(null) {
        private val prefsMap = ConcurrentHashMap<String, TestSharedPreferences>()

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }
        override fun getCacheDir(): File = File(rootDir, "cache").apply { mkdirs() }
        override fun getSystemService(name: String): Any? = null
        override fun getSharedPreferences(name: String, mode: Int): SharedPreferences =
            prefsMap.computeIfAbsent(name) { TestSharedPreferences() }
    }

    private class TestSharedPreferences : SharedPreferences {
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
        override fun edit(): SharedPreferences.Editor = TestEditor(store)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }

    private class TestEditor(private val store: ConcurrentHashMap<String, Any>) : SharedPreferences.Editor {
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
        }
    }
}
