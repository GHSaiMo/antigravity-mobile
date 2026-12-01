package com.antigravity.mobile.data.service

import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ErrorDiagnosticsTest {

    private fun fakeResponse(
        code: Int,
        body: String,
        mgyHeader: String? = null
    ): Response {
        val req = Request.Builder().url("https://example.invalid/api/test").build()
        val builder = Response.Builder()
            .request(req)
            .protocol(Protocol.HTTP_1_1)
            .code(code)
            .message("Status $code")
            .body(body.toResponseBody("application/json; charset=utf-8".toMediaType()))
        if (!mgyHeader.isNullOrBlank()) {
            builder.header("X-Mgy-Error", mgyHeader)
        }
        return builder.build()
    }

    @Test
    fun `503 gateway_offline maps to GATEWAY_OFFLINE with link diagnostics`() {
        val resp = fakeResponse(503, """{"error":"gateway_offline"}""", "gateway_offline")
        val formatted = ErrorDiagnostics.formatHttpResponseError(resp, "获取消息失败")
        val guide = ErrorDiagnostics.diagnose(formatted)
        assertEquals(ErrorCategory.GATEWAY_OFFLINE, guide.category)
        assertTrue(guide.showsLinkDiagnostics)
        assertTrue(guide.checks.isNotEmpty())
    }

    @Test
    fun `503 upstream_not_connected maps to UPSTREAM_NOT_CONNECTED`() {
        val resp = fakeResponse(
            503,
            """{"code":"upstream_not_connected","reason":"ls_access_denied","error":"Antigravity upstream not connected"}""",
            "upstream_not_connected"
        )
        val (code, detail) = ErrorDiagnostics.extractResponseSummary(resp)
        val guide = ErrorDiagnostics.diagnose(503, code, detail)
        assertEquals(ErrorCategory.UPSTREAM_NOT_CONNECTED, guide.category)
        assertTrue(guide.checks.any { it.contains("权限") })
    }

    @Test
    fun `400 upstream invalid_argument maps to REQUEST_REJECTED suggesting new session`() {
        val resp = fakeResponse(
            400,
            """{"code":"invalid_argument","message":"unsupported model enum"}""",
            "upstream_invalid_argument"
        )
        val formatted = ErrorDiagnostics.formatHttpResponseError(resp, "发送失败")
        val guide = ErrorDiagnostics.diagnose(formatted)
        assertEquals(ErrorCategory.REQUEST_REJECTED, guide.category)
        assertEquals(ErrorSuggestedAction.NEW_SESSION, guide.primaryAction)
        assertTrue(guide.checks.size >= 2)
    }

    @Test
    fun `400 invalid_image maps to ATTACHMENT_INVALID`() {
        val resp = fakeResponse(
            400,
            """{"error":"图片 Base64 编码已损坏，请重新选择后发送"}""",
            "invalid_image"
        )
        val formatted = ErrorDiagnostics.formatHttpResponseError(resp, "发送失败")
        val guide = ErrorDiagnostics.diagnose(formatted)
        assertEquals(ErrorCategory.ATTACHMENT_INVALID, guide.category)
    }

    @Test
    fun `400 context overflow beats generic request rejected`() {
        val guide = ErrorDiagnostics.diagnose(
            statusCode = 400,
            mgyError = "upstream_context_overflow",
            rawMessage = "prompt is too long: maximum context length exceeded"
        )
        assertEquals(ErrorCategory.CONTEXT_OVERFLOW, guide.category)
    }

    @Test
    fun `401 unauthorized maps to AUTH_EXPIRED`() {
        val guide = ErrorDiagnostics.diagnose("HTTP 401 e2ee_decrypt_failed")
        assertEquals(ErrorCategory.AUTH_EXPIRED, guide.category)
        assertEquals(ErrorSeverity.CRITICAL, guide.severity)
    }

    @Test
    fun `413 maps to PAYLOAD_TOO_LARGE`() {
        val guide = ErrorDiagnostics.diagnose(413, "payload_too_large", "request body too large")
        assertEquals(ErrorCategory.PAYLOAD_TOO_LARGE, guide.category)
    }

    @Test
    fun `429 maps to RATE_LIMITED`() {
        val guide = ErrorDiagnostics.diagnose(429, "upstream_rate_limited", "Resource has been exhausted")
        assertEquals(ErrorCategory.RATE_LIMITED, guide.category)
    }

    @Test
    fun `chat bubble 400 error returns guided card with new session action`() {
        val guide = ErrorDiagnostics.diagnoseChatBubbleError("invalid_request", "API error: HTTP 400 invalid_argument")
        assertNotNull(guide)
        assertEquals(ErrorCategory.REQUEST_REJECTED, guide?.category)
        assertEquals(ErrorSuggestedAction.NEW_SESSION, guide?.primaryAction)
    }

    @Test
    fun `unknown chat bubble error returns null to keep standard card`() {
        val guide = ErrorDiagnostics.diagnoseChatBubbleError(null, "custom plugin script exited with code 2")
        assertNull(guide)
    }

    @Test
    fun `parseUpstreamStatusHop identifies healthy and access denied`() {
        val healthy = ErrorDiagnostics.parseUpstreamStatusHop("""{"status":"ok","upstream":{"is_healthy":true,"port":54321}}""")
        assertEquals(DiagnosticHopStatus.OK, healthy.status)
        assertTrue(healthy.detail.contains("54321"))

        val denied = ErrorDiagnostics.parseUpstreamStatusHop("""{"status":"ok","upstream":{"is_healthy":false},"upstream_reason":"ls_access_denied"}""")
        assertEquals(DiagnosticHopStatus.FAILED, denied.status)
        assertTrue(denied.detail.contains("权限"))
    }
}
