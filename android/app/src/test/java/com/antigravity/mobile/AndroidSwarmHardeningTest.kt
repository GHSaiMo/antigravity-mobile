package com.antigravity.mobile

import android.hardware.biometrics.BiometricPrompt
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.ShareZipArchiveValidator
import com.antigravity.mobile.data.service.encodeSinglePathSegment
import com.antigravity.mobile.ui.components.shouldAllowBiometricAuthErrorPassthrough
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.io.FileOutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class AndroidSwarmHardeningTest {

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
}
