package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.theme.ThemePresetCatalog
import com.antigravity.mobile.ui.util.L10n
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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
        assertEquals("文件或请求体积超出上限", guide.title)
    }

    @Test
    fun `413 relay_response_too_large shows dedicated shared-bandwidth relay limit guide`() {
        val resp = fakeResponse(
            413,
            """{"error":"relay_response_too_large","message":"File exceeds the 64 MB relay limit."}""",
            "relay_response_too_large"
        )
        val formatted = ErrorDiagnostics.formatHttpResponseError(resp)
        val guide = ErrorDiagnostics.diagnose("下载文档失败: $formatted")
        assertEquals(ErrorCategory.PAYLOAD_TOO_LARGE, guide.category)
        assertEquals(ErrorSeverity.WARNING, guide.severity)
        assertEquals("文件超过中继 64MB 限制", guide.title)
        assertTrue(guide.summary.contains("免费中继节点带宽资源有限"))
        assertEquals(3, guide.checks.size)
        assertTrue(guide.checks[0].contains("局域网直连"))
        assertTrue(guide.checks[1].contains("Tailscale"))
        assertFalse(guide.checks[0].contains("图片数量"))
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

    @Test
    fun `403 marketplace_disabled_by_admin and admin_policy_blocked do not map to AUTH_EXPIRED`() {
        val resp1 = fakeResponse(
            403,
            """{"code":"MARKETPLACE_DISABLED_BY_ADMIN","error":"Marketplace disabled by admin"}""",
            "marketplace_disabled"
        )
        val formatted1 = ErrorDiagnostics.formatHttpResponseError(resp1)
        val guide1 = ErrorDiagnostics.diagnose(formatted1)
        assertEquals(ErrorCategory.REQUEST_REJECTED, guide1.category)
        assertEquals(ErrorSuggestedAction.DISMISS, guide1.primaryAction)

        val guide2 = ErrorDiagnostics.diagnose(403, "admin_policy_blocked", "Blocked by enterprise policy")
        assertEquals(ErrorCategory.REQUEST_REJECTED, guide2.category)
        assertEquals(ErrorSeverity.WARNING, guide2.severity)
    }

    @Test
    fun `403 file access restricted does not map to AUTH_EXPIRED even on legacy gateway`() {
        val legacyResp = fakeResponse(403, "access to file is restricted", null)
        val formattedLegacy = ErrorDiagnostics.formatHttpResponseError(legacyResp)
        val guideLegacy = ErrorDiagnostics.diagnose("下载文档失败: $formattedLegacy")
        assertEquals(ErrorCategory.FILE_ACCESS_RESTRICTED, guideLegacy.category)
        assertEquals(ErrorSeverity.WARNING, guideLegacy.severity)
        assertFalse(guideLegacy.showsLinkDiagnostics)

        val structuredResp = fakeResponse(403, "access to file is restricted", "file_access_restricted")
        val formattedStructured = ErrorDiagnostics.formatHttpResponseError(structuredResp)
        val guideStructured = ErrorDiagnostics.diagnose(formattedStructured)
        assertEquals(ErrorCategory.FILE_ACCESS_RESTRICTED, guideStructured.category)

        val report = ErrorDiagnostics.formatReport(guideStructured, emptyList())
        assertTrue(report.contains("Category: file_access_restricted"))
        assertTrue(report.contains("do NOT re-pair"))
        assertFalse(report.contains("mgy pair"))
    }

    @Test
    fun `non-zh-Hans upstream and network errors preserve diagnosis across languages`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            val resp = fakeResponse(
                503,
                """{"code":"upstream_not_connected","reason":"ls_access_denied","error":"权限隔离"}""",
                "upstream_not_connected"
            )
            val formatted = ErrorDiagnostics.formatHttpResponseError(resp, "Failed to load")
            val reDiagnosed = ErrorDiagnostics.diagnose(formatted)
            assertEquals(ErrorCategory.UPSTREAM_NOT_CONNECTED, reDiagnosed.category)
            assertTrue(reDiagnosed.checks.any { it.contains("privilege", ignoreCase = true) })

            L10n.setLanguagePreference("ja")
            val jaNet = ErrorDiagnostics.diagnose("ネットワーク接続が中断またはタイムアウトしました")
            assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, jaNet.category)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `L10n and ThemePresetCatalog dynamically resolve across all 4 languages`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Include Question", L10n.t("包含提问"))
            assertEquals("Send to Desktop AI Agent", L10n.t("发给电脑上的 AI Agent"))
            assertEquals("Video Exceeds Upload Limit", L10n.t("视频超过上传上限"))
            assertEquals("Compress & Upload", L10n.t("压缩并上传"))
            assertEquals("Dark", ThemePresetCatalog.defaultDark.name)
            assertEquals("Light", ThemePresetCatalog.defaultLight.name)

            L10n.setLanguagePreference("ja")
            assertEquals("質問を含める", L10n.t("包含提问"))
            assertEquals("動画がアップロード上限を超えています", L10n.t("视频超过上传上限"))
            assertEquals("ダーク", ThemePresetCatalog.defaultDark.name)
            assertEquals("ライト", ThemePresetCatalog.defaultLight.name)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("包含提問", L10n.t("包含提问"))
            assertEquals("影片超過上傳上限", L10n.t("视频超过上传上限"))
            assertEquals("深色", ThemePresetCatalog.defaultDark.name)
            assertEquals("淺色", ThemePresetCatalog.defaultLight.name)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `upstream launch capability promotes primary action only for antigravity_not_running`() {
        val msg = "电脑端 Antigravity 未打开或尚未连接，请先在电脑上启动 Antigravity 后重试"
        ErrorDiagnostics.recordUpstreamLaunchHint(
            message = msg,
            reason = "antigravity_not_running",
            canLaunch = true,
            target = "desktop"
        )
        val launchGuide = ErrorDiagnostics.diagnose(msg)
        assertEquals(ErrorCategory.UPSTREAM_NOT_CONNECTED, launchGuide.category)
        assertTrue(launchGuide.canLaunchUpstream)
        assertEquals("desktop", launchGuide.launchTarget)
        assertEquals(ErrorSuggestedAction.LAUNCH_UPSTREAM, launchGuide.primaryAction)

        // ls_not_ready must NEVER advertise launch button even if canLaunchUpstream is passed true
        val warmingGuide = ErrorDiagnostics.diagnose(
            statusCode = 503,
            mgyError = "upstream_not_connected",
            rawMessage = "ls_not_ready",
            upstreamReason = "ls_not_ready",
            canLaunchUpstream = true,
            launchTarget = "desktop"
        )
        assertEquals(ErrorCategory.UPSTREAM_NOT_CONNECTED, warmingGuide.category)
        assertFalse(warmingGuide.canLaunchUpstream)
        assertEquals(ErrorSuggestedAction.RETRY, warmingGuide.primaryAction)

        // cli_missing_csrf maps to UPSTREAM_NOT_CONNECTED with specific guidance
        val csrfGuide = ErrorDiagnostics.diagnose(
            statusCode = 503,
            mgyError = "upstream_not_connected",
            rawMessage = "cli_missing_csrf",
            upstreamReason = "cli_missing_csrf",
            canLaunchUpstream = true
        )
        assertEquals(ErrorCategory.UPSTREAM_NOT_CONNECTED, csrfGuide.category)
        assertFalse(csrfGuide.canLaunchUpstream)
        assertTrue(csrfGuide.checks.any { it.contains("--csrf_token") })
    }

    @Test
    fun `formatReport wraps diagnostic as safe Agent self-heal prompt with category checks`() {
        val offlineGuide = ErrorDiagnostics.diagnose(503, "gateway_offline", "Gateway offline")
        val hops = listOf(
            DiagnosticHopResult(
                id = "net",
                title = "1. Network",
                status = DiagnosticHopStatus.OK,
                detail = "Wi-Fi"
            ),
            DiagnosticHopResult(
                id = "gateway",
                title = "2. Gateway",
                status = DiagnosticHopStatus.FAILED,
                detail = "HTTP 503",
                latencyMs = 128
            )
        )
        val offlineReport = ErrorDiagnostics.formatReport(offlineGuide, hops)
        assertTrue(offlineReport.contains("Help me diagnose and fix this Multigravity issue"))
        assertTrue(offlineReport.contains("never run `mgy clear`"))
        assertTrue(offlineReport.contains("[Multigravity Diagnostic]"))
        assertTrue(offlineReport.contains("Category: gateway_offline"))
        assertTrue(offlineReport.contains("- [FAIL] 2. Gateway (128ms): HTTP 503"))
        assertTrue(offlineReport.contains("Suggested Agent Checks:"))
        assertTrue(offlineReport.contains("mgy service status"))
        assertTrue(offlineReport.contains("mgy service install"))

        val csrfGuide = ErrorDiagnostics.diagnose(
            statusCode = 503,
            mgyError = "upstream_not_connected",
            rawMessage = "cli_missing_csrf",
            upstreamReason = "cli_missing_csrf"
        )
        val csrfReport = ErrorDiagnostics.formatReport(csrfGuide, emptyList())
        assertTrue(csrfReport.contains("Upstream-Reason: cli_missing_csrf"))
        assertTrue(csrfReport.contains("mgy -cli"))

        val deniedGuide = ErrorDiagnostics.diagnose(
            statusCode = 503,
            mgyError = "upstream_not_connected",
            rawMessage = "ls_access_denied",
            upstreamReason = "ls_access_denied"
        )
        val deniedReport = ErrorDiagnostics.formatReport(deniedGuide, emptyList())
        assertTrue(deniedReport.contains("Upstream-Reason: ls_access_denied"))
        assertTrue(deniedReport.contains("mismatched privileges"))
    }

    @Test
    fun `formatReport redacts bearer tokens query secrets headers and relay SIDs`() {
        val leakyGuide = ErrorDiagnostics.diagnose(
            statusCode = 401,
            mgyError = "auth_expired",
            rawMessage = "GET https://r-a1b2c3d4.tw2.multigravity.app/api?token=supersecret123&pk=pubval999 Authorization: Bearer eyJhbGciOiJIUzI1NiJ9"
        )
        val report = ErrorDiagnostics.formatReport(
            leakyGuide,
            listOf(
                DiagnosticHopResult(
                    id = "gateway",
                    title = "2. Gateway",
                    status = DiagnosticHopStatus.FAILED,
                    detail = "Host https://r-deadbeef.hk1.multigravity.app X-Mgy-Token: leakedtok"
                )
            )
        )
        assertFalse(report.contains("supersecret123"))
        assertFalse(report.contains("pubval999"))
        assertFalse(report.contains("eyJhbGciOiJIUzI1NiJ9"))
        assertFalse(report.contains("r-a1b2c3d4."))
        assertFalse(report.contains("r-deadbeef."))
        assertFalse(report.contains("leakedtok"))
        assertTrue(report.contains("r-[REDACTED].tw2.multigravity.app"))
        assertTrue(report.contains("r-[REDACTED].hk1.multigravity.app"))
        assertTrue(report.contains("token=[REDACTED]"))
        assertTrue(report.contains("pk=[REDACTED]"))
        assertTrue(report.contains("mgy pair"))
    }

    @Test
    fun `isTimeoutOrDispatchedError recognizes typed exceptions and 8-locale fallback phrases`() {
        assertTrue(ErrorDiagnostics.isTimeoutOrDispatchedError(GatewayTimeoutException(504, "HTTP 504")))
        assertTrue(ErrorDiagnostics.isTimeoutOrDispatchedError(java.net.SocketTimeoutException("read timed out")))
        assertFalse(ErrorDiagnostics.isTimeoutOrDispatchedError(HttpStatusException(400, "invalid argument")))

        val eightLocaleMessages = listOf(
            "网关响应超时或链路波动",
            "閘道回應逾時或連線波動",
            "Gateway timeout or unstable link",
            "ゲートウェイ応答タイムアウト・回線不安定",
            "게이트웨이 시간 초과 또는 불안정한 연결",
            "Tempo limite do gateway ou conexão instável",
            "Ağ geçidi zaman aşımı veya kararsız bağlantı",
            "Gateway quá thời gian chờ hoặc kết nối không ổn định"
        )
        for (msg in eightLocaleMessages) {
            assertTrue("Expected timeout recognition for: $msg", ErrorDiagnostics.isTimeoutOrDispatchedError(RuntimeException(msg)))
        }
    }
}
