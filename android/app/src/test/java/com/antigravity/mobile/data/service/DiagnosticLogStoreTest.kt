package com.antigravity.mobile.data.service

import org.junit.Assert.assertFalse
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
}
