package com.antigravity.mobile.data.service

import android.app.ActivityManager
import android.app.ApplicationExitInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DiagnosticLogStoreTest {

    @Test
    fun `sanitize redacts JSON-quoted keys and token variants`() {
        val raw = """
            {"access_token":"ya29.secret_abc","refresh_token": "rt_xyz","device_token":"dt_999","relay_token":"rly_888","session_token":"ses_777","cf_tunnel_token":"cft_666","hub_secret":"hs_555","csrf_token":"csrf_444","api_key":"ak_333","jwt":"eyJhbGciOiJIUzI1NiJ9.payload.sig","sig":"deadbeef1234","X-Amz-Signature":"aws_sig_999","token_count":42,"error_code":503}
        """.trimIndent()
        val clean = DiagnosticLogStore.sanitize(raw)

        val leaked = listOf(
            "ya29.secret_abc",
            "rt_xyz",
            "dt_999",
            "rly_888",
            "ses_777",
            "cft_666",
            "hs_555",
            "csrf_444",
            "ak_333",
            "eyJhbGciOiJIUzI1NiJ9",
            "deadbeef1234",
            "aws_sig_999"
        )
        for (secret in leaked) {
            assertFalse("Expected secret '$secret' to be redacted in: $clean", clean.contains(secret))
        }
        assertTrue("Expected harmless token_count preserved in: $clean", clean.contains("\"token_count\":42"))
        assertTrue("Expected harmless error_code preserved in: $clean", clean.contains("\"error_code\":503"))
    }

    @Test
    fun `sanitize redacts cookies, Basic auth, query secrets, and URL userinfo`() {
        val raw = buildString {
            appendLine("Authorization: Basic dXNlcjpwYXNzMTIz")
            appendLine("Authorization: Bearer eyJsecretTokenValue")
            appendLine("Cookie: agy_dt=super_secret_cookie; theme=dark")
            appendLine("Set-Cookie: agy_dt=another_secret; HttpOnly; Path=/")
            appendLine("proxy=http://alice:myS3cr3tPass@192.168.50.1:7890")
            appendLine("GET /ws?ws_ticket=tk_12345&X-Amz-Signature=sig_abc&error_code=503")
            appendLine("pair=multigravity://pair?code=ABC123&pk=PUBKEY")
        }
        val clean = DiagnosticLogStore.sanitize(raw)

        for (secret in listOf(
            "dXNlcjpwYXNzMTIz",
            "eyJsecretTokenValue",
            "super_secret_cookie",
            "another_secret",
            "alice:myS3cr3tPass",
            "tk_12345",
            "sig_abc",
            "ABC123",
            "PUBKEY"
        )) {
            assertFalse("Expected '$secret' to be redacted in:\n$clean", clean.contains(secret))
        }
        assertTrue(clean.contains("http://<redacted>@192.168.50.1:7890"))
        assertTrue(clean.contains("error_code=503"))
        assertTrue(clean.contains("<redacted-pair-uri>"))
    }

    @Test
    fun `sanitize redacts standalone tokens, CLI token flags, and emails`() {
        val raw = buildString {
            appendLine("relay=mgyr1.abcdef1234567890_secret")
            appendLine("tok_abcdefgh12345678")
            appendLine("oauth ya29.a0AfH6SM_secret_token_xyz and 1//0gABCDEF1234567890")
            appendLine("jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c")
            appendLine("keys sk-live1234567890abcdef rk_test_1234567890abcd pk-prod_1234567890abcd AIzaSyA1234567890abcdef123456 ghp_1234567890abcdefghij1234")
            appendLine("cmd --csrf_token mySuperCsrfSecret123 --auth-token 'quotedSecret456' --password \"my spaced secret\" --csrf bareCsrf789 --auth bareAuth321")
            appendLine("user alice.smith@example.com signed in")
            appendLine("assets icon@2x.png hero@3x.webp remote git@github.com:org/repo.git")
        }
        val clean = DiagnosticLogStore.sanitize(raw)

        for (secret in listOf(
            "mgyr1.abcdef1234567890_secret",
            "tok_abcdefgh12345678",
            "ya29.a0AfH6SM_secret_token_xyz",
            "1//0gABCDEF1234567890",
            "eyJhbGciOiJIUzI1NiJ9",
            "sk-live1234567890abcdef",
            "rk_test_1234567890abcd",
            "pk-prod_1234567890abcd",
            "AIzaSyA1234567890abcdef123456",
            "ghp_1234567890abcdefghij1234",
            "mySuperCsrfSecret123",
            "quotedSecret456",
            "my spaced secret",
            "bareCsrf789",
            "bareAuth321",
            "alice.smith@example.com"
        )) {
            assertFalse("Expected '$secret' to be redacted in:\n$clean", clean.contains(secret))
        }
        assertTrue("Expected masked email domain preserved in:\n$clean", clean.contains("a***@example.com"))
        assertTrue("Expected Retina @2x filename preserved in:\n$clean", clean.contains("icon@2x.png"))
        assertTrue("Expected Retina @3x filename preserved in:\n$clean", clean.contains("hero@3x.webp"))
        assertTrue("Expected git@github.com preserved in:\n$clean", clean.contains("git@github.com"))
    }

    @Test
    fun `classifyApplicationExitReason filters cached background LMK OOM while preserving foreground OOM and crashes`() {
        assertNull(
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_LOW_MEMORY,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
            )
        )
        assertNull(
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_LOW_MEMORY,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_GONE
            )
        )
        assertEquals(
            "oom",
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_LOW_MEMORY,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND
            )
        )
        assertEquals(
            "oom",
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_LOW_MEMORY,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_VISIBLE
            )
        )
        assertEquals(
            "exit_crash",
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_CRASH,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
            )
        )
        assertEquals(
            "native_crash",
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_CRASH_NATIVE,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
            )
        )
        assertEquals(
            "anr",
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_ANR,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
            )
        )
        assertNull(
            DiagnosticLogStore.classifyApplicationExitReason(
                reason = ApplicationExitInfo.REASON_USER_REQUESTED,
                importance = ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND
            )
        )
    }

    @Test
    fun `formatAccessibilitySummaryParts deduplicates caps and formats cleanly`() {
        assertEquals(
            "enabled=false · touchExploration=false · services(0)=none",
            DiagnosticLogStore.formatAccessibilitySummaryParts(
                enabled = false,
                touchExploration = false,
                serviceIds = emptyList()
            )
        )
        val many = listOf(
            "li.songe.gkd/.A11yService",
            "li.songe.gkd/.A11yService",
            "com.a/.S1",
            "com.b/.S2",
            "com.c/.S3",
            "com.d/.S4",
            "com.e/.S5",
            "com.f/.S6"
        )
        val formatted = DiagnosticLogStore.formatAccessibilitySummaryParts(
            enabled = true,
            touchExploration = false,
            serviceIds = many
        )
        assertTrue(formatted.startsWith("enabled=true · touchExploration=false · services(7)="))
        assertTrue(formatted.contains("li.songe.gkd/.A11yService"))
        assertTrue(formatted.endsWith("(+1 more)"))
    }

    @Test
    fun `formatWebViewPackageSummary formats version and handles missing package`() {
        assertEquals(
            "unavailable",
            DiagnosticLogStore.formatWebViewPackageSummary(null, null, null)
        )
        assertEquals(
            "com.google.android.webview 134.0.6998.135 (699813533)",
            DiagnosticLogStore.formatWebViewPackageSummary(
                packageName = "com.google.android.webview",
                versionName = "134.0.6998.135",
                versionCode = 699813533L
            )
        )
        assertEquals(
            "com.android.webview 132.0",
            DiagnosticLogStore.formatWebViewPackageSummary(
                packageName = "com.android.webview",
                versionName = "132.0",
                versionCode = 0L
            )
        )
    }

    @Test
    fun `shouldPersistCrashThrowable deduplicates identical throwable instance only`() {
        DiagnosticLogStore.resetCrashDeduplicationForTest()
        val sameErr = IllegalArgumentException("Key \"user-cid-opt_1798439618500\" was already used.")
        val distinctErr = IllegalArgumentException("Key \"user-cid-opt_1798439618500\" was already used.")

        assertTrue(DiagnosticLogStore.shouldPersistCrashThrowable(sameErr))
        assertFalse(DiagnosticLogStore.shouldPersistCrashThrowable(sameErr))
        assertTrue(DiagnosticLogStore.shouldPersistCrashThrowable(distinctErr))
    }
}
