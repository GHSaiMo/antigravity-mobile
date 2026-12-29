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
            "Gateway quá thời gian chờ hoặc kết nối không ổn định",
            "Тайм-аут шлюза или нестабильная связь",
            "Tiempo de espera del gateway o enlace inestable",
            "Gateway-Timeout oder instabile Verbindung",
            "Délai dépassé du gateway ou connexion instable",
            "Batas waktu gateway habis atau koneksi tidak stabil",
            "เกตเวย์หมดเวลาหรือการเชื่อมต่อไม่เสถียร",
            "Timeout del gateway o connessione instabile",
            "Przekroczono limit czasu bramki lub niestabilne połączenie",
            "انتهت مهلة البوابة أو الاتصال غير مستقر",
            "Перевищено час очікування шлюзу або нестабільне з'єднання",
            "פג הזמן הקצוב לשער או קישור לא יציב",
            "Get laluan tamat masa atau pautan tidak stabil"
        )
        for (msg in eightLocaleMessages) {
            assertTrue("Expected timeout recognition for: $msg", ErrorDiagnostics.isTimeoutOrDispatchedError(RuntimeException(msg)))
        }
    }

    @Test
    fun `cockpit switch KEYCHAIN_WRITE_FAILED and SWITCH_FAILED HTTP 500 preserve localized guidance and never map to GATEWAY_TIMEOUT or TLS`() {
        val prevPref = L10n.getLanguagePreference()
        val prevLocale = java.util.Locale.getDefault()
        try {
            val cases = listOf(
                Triple(
                    "zh",
                    java.util.Locale.SIMPLIFIED_CHINESE,
                    "写入系统凭据库（Keychain / Windows 凭据管理器）失败，请确认电脑已解锁且网关具备当前用户权限后重试"
                ),
                Triple(
                    "zh-Hant",
                    java.util.Locale.TRADITIONAL_CHINESE,
                    "寫入系統憑證庫（Keychain / Windows 憑證管理員）失敗，請確認電腦已解鎖且閘道具備目前使用者權限後重試"
                ),
                Triple(
                    "en",
                    java.util.Locale.US,
                    "Failed to update the system credential store (Keychain / Windows Credential Manager). Ensure your computer is unlocked and retry."
                ),
                Triple(
                    "tr",
                    java.util.Locale.forLanguageTag("tr-TR"),
                    "Sistem kimlik bilgisi deposu (Keychain / Windows Kimlik Bilgisi Yöneticisi) güncellenemedi. Bilgisayarın kilidinin açık olduğunu doğrulayıp tekrar deneyin."
                )
            )
            for ((langPref, jvmLocale, expectedMsg) in cases) {
                L10n.setLanguagePreference(langPref)
                java.util.Locale.setDefault(jvmLocale)
                val resp = fakeResponse(
                    500,
                    """{"code":"KEYCHAIN_WRITE_FAILED","error":"$expectedMsg"}"""
                )
                val switchFormatted = ErrorDiagnostics.formatCockpitSwitchError(resp)
                assertEquals("[$langPref] switch error should preserve exact localized message", expectedMsg, switchFormatted)
                assertFalse("[$langPref] must not duplicate dialog title prefix", switchFormatted.startsWith("${L10n.t("切换账号失败")}:"))

                val genericFormatted = ErrorDiagnostics.formatHttpResponseError(resp)
                assertEquals(expectedMsg, genericFormatted)

                val directGuide = ErrorDiagnostics.diagnose(500, "KEYCHAIN_WRITE_FAILED", expectedMsg)
                assertEquals("[$langPref] direct diagnose must not be GATEWAY_TIMEOUT", ErrorCategory.GENERIC, directGuide.category)
                assertEquals(expectedMsg, directGuide.summary)

                val reDiagnosed = ErrorDiagnostics.diagnose(switchFormatted)
                assertEquals("[$langPref] re-diagnosed message must not be misclassified as TLS/network/timeout", ErrorCategory.GENERIC, reDiagnosed.category)
            }

            // SWITCH_FAILED (HTTP 500) must also preserve guidance and never map to GATEWAY_TIMEOUT
            L10n.setLanguagePreference("en")
            java.util.Locale.setDefault(java.util.Locale.US)
            val switchFailedMsg = "Failed to switch account. Check the mgy gateway logs on your computer for details."
            val switchFailedResp = fakeResponse(500, """{"code":"SWITCH_FAILED","error":"$switchFailedMsg"}""")
            assertEquals(switchFailedMsg, ErrorDiagnostics.formatCockpitSwitchError(switchFailedResp))
            assertEquals(ErrorCategory.GENERIC, ErrorDiagnostics.diagnose(500, "SWITCH_FAILED", switchFailedMsg).category)
        } finally {
            java.util.Locale.setDefault(prevLocale)
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `cockpit switch COCKPIT_WS_UNAVAILABLE HTTP 409 preserves Cockpit Tools guidance across all 8 locales`() {
        val prevPref = L10n.getLanguagePreference()
        val prevLocale = java.util.Locale.getDefault()
        try {
            val localizedMessages = listOf(
                Triple("zh", java.util.Locale.SIMPLIFIED_CHINESE, "无法连接本地 Cockpit Tools 服务，请先在电脑上打开 Cockpit Tools 后重试"),
                Triple("zh-Hant", java.util.Locale.TRADITIONAL_CHINESE, "無法連線本機 Cockpit Tools 服務，請先在電腦上開啟 Cockpit Tools 後重試"),
                Triple("en", java.util.Locale.US, "Cannot connect to local Cockpit Tools service. Open Cockpit Tools on your computer and retry."),
                Triple("ja", java.util.Locale.JAPAN, "ローカルの Cockpit Tools サービスに接続できません。PC で Cockpit Tools を開いてから再試行してください。"),
                Triple("tr", java.util.Locale.forLanguageTag("tr-TR"), "Yerel Cockpit Tools hizmetine bağlanılamadı. Bilgisayarınızda Cockpit Tools'u açıp tekrar deneyin."),
                Triple("vi", java.util.Locale.forLanguageTag("vi-VN"), "Không thể kết nối tới dịch vụ Cockpit Tools cục bộ. Hãy mở Cockpit Tools trên máy tính rồi thử lại."),
                Triple("ko", java.util.Locale.KOREA, "로컬 Cockpit Tools 서비스에 연결할 수 없습니다. 컴퓨터에서 Cockpit Tools를 실행한 뒤 다시 시도해 주세요."),
                Triple("pt-BR", java.util.Locale.forLanguageTag("pt-BR"), "Não foi possível conectar ao serviço local do Cockpit Tools. Abra o Cockpit Tools no computador e tente novamente."),
                Triple("ru", java.util.Locale.forLanguageTag("ru-RU"), "Не удалось подключиться к локальной службе Cockpit Tools. Откройте Cockpit Tools на компьютере и повторите попытку."),
                Triple("es", java.util.Locale.forLanguageTag("es-ES"), "No se puede conectar al servicio local de Cockpit Tools. Abre Cockpit Tools en tu equipo y vuelve a intentarlo."),
                Triple("de", java.util.Locale.GERMANY, "Keine Verbindung zum lokalen Cockpit Tools-Dienst. Öffne Cockpit Tools auf deinem Computer und versuche es erneut."),
                Triple("fr", java.util.Locale.FRANCE, "Impossible de se connecter au service local Cockpit Tools. Ouvrez Cockpit Tools sur votre ordinateur et réessayez."),
                Triple("id", java.util.Locale.forLanguageTag("id-ID"), "Gagal terhubung ke layanan lokal Cockpit Tools. Buka Cockpit Tools di komputer Anda lalu coba lagi."),
                Triple("th", java.util.Locale.forLanguageTag("th-TH"), "ไม่สามารถเชื่อมต่อบริการ Cockpit Tools ในเครื่องได้ โปรดเปิด Cockpit Tools บนคอมพิวเตอร์แล้วลองอีกครั้ง"),
                Triple("it", java.util.Locale.ITALY, "Impossibile connettersi al servizio locale Cockpit Tools. Apri Cockpit Tools sul computer e riprova."),
                Triple("pl", java.util.Locale.forLanguageTag("pl-PL"), "Nie można połączyć się z lokalną usługą Cockpit Tools. Otwórz Cockpit Tools na komputerze i spróbuj ponownie."),
                Triple("ar", java.util.Locale.forLanguageTag("ar-SA"), "تعذّر الاتصال بخدمة Cockpit Tools المحلية. افتح Cockpit Tools على حاسوبك وأعد المحاولة."),
                Triple("uk", java.util.Locale.forLanguageTag("uk-UA"), "Не вдалося підключитися до локальної служби Cockpit Tools. Відкрийте Cockpit Tools на комп'ютері та повторіть спробу."),
                Triple("he", java.util.Locale.forLanguageTag("he-IL"), "לא ניתן להתחבר לשירות Cockpit Tools המקומי. פתח את Cockpit Tools במחשב ונסה שוב."),
                Triple("ms", java.util.Locale.forLanguageTag("ms-MY"), "Tidak dapat menyambung ke perkhidmatan Cockpit Tools setempat. Buka Cockpit Tools pada komputer anda dan cuba lagi.")
            )
            for ((langPref, jvmLocale, expectedMsg) in localizedMessages) {
                L10n.setLanguagePreference(langPref)
                java.util.Locale.setDefault(jvmLocale)
                val resp = fakeResponse(
                    409,
                    """{"code":"COCKPIT_WS_UNAVAILABLE","error":"$expectedMsg"}"""
                )
                val formatted = ErrorDiagnostics.formatCockpitSwitchError(resp)
                assertEquals("[$langPref] COCKPIT_WS_UNAVAILABLE must preserve Cockpit Tools guidance", expectedMsg, formatted)
                assertTrue("[$langPref] guidance must still mention Cockpit Tools", formatted.contains("Cockpit Tools"))
                assertEquals(
                    "[$langPref] formatHttpResponseError must preserve Cockpit Tools guidance",
                    expectedMsg,
                    ErrorDiagnostics.formatHttpResponseError(resp)
                )
                val directGuide = ErrorDiagnostics.diagnose(409, "COCKPIT_WS_UNAVAILABLE", expectedMsg)
                assertEquals("[$langPref] must not misclassify as NETWORK_UNAVAILABLE", ErrorCategory.GENERIC, directGuide.category)
                val reDiagnosed = ErrorDiagnostics.diagnose(formatted)
                assertEquals("[$langPref] re-diagnosed COCKPIT_WS_UNAVAILABLE must stay GENERIC", ErrorCategory.GENERIC, reDiagnosed.category)
            }
        } finally {
            java.util.Locale.setDefault(prevLocale)
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `cockpit switch OAUTH_UNAVAILABLE zh-Hant with 憑證 and DESKTOP_STILL_RUNNING ja with 管理者権限 are never misclassified`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hant")
            val oauthZhHant = "未找到目標帳號的有效登入憑證，請在 Cockpit Tools 中重新整理或重新登入該帳號後再試"
            val oauthResp = fakeResponse(409, """{"code":"OAUTH_UNAVAILABLE","error":"$oauthZhHant"}""")
            val oauthFormatted = ErrorDiagnostics.formatCockpitSwitchError(oauthResp)
            assertEquals(oauthZhHant, oauthFormatted)
            assertEquals(ErrorCategory.GENERIC, ErrorDiagnostics.diagnose(409, "OAUTH_UNAVAILABLE", oauthZhHant).category)
            assertEquals(ErrorCategory.GENERIC, ErrorDiagnostics.diagnose(oauthFormatted).category)

            // Real zh-Hant TLS certificate error must still classify as NETWORK_UNAVAILABLE
            val realTlsGuide = ErrorDiagnostics.diagnose("TLS 憑證驗證失敗")
            assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, realTlsGuide.category)
            val realNetGuide = ErrorDiagnostics.diagnose("無法連線伺服器")
            assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, realNetGuide.category)

            L10n.setLanguagePreference("ja")
            val desktopStillRunningJa = "PC 側の Antigravity プロセスを終了できませんでした。PC で Antigravity を完全に終了し（管理者権限で実行されていないか確認して）再試行してください。"
            val runningResp = fakeResponse(409, """{"code":"DESKTOP_STILL_RUNNING","error":"$desktopStillRunningJa"}""")
            val runningFormatted = ErrorDiagnostics.formatCockpitSwitchError(runningResp)
            assertEquals(desktopStillRunningJa, runningFormatted)
            assertEquals(ErrorCategory.GENERIC, ErrorDiagnostics.diagnose(409, "DESKTOP_STILL_RUNNING", desktopStillRunningJa).category)
            assertEquals(ErrorCategory.GENERIC, ErrorDiagnostics.diagnose(runningFormatted).category)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `formatCockpitSwitchError avoids duplicate dialog title prefix and preserves infra errors`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            // Legacy 409 without structured code must not prepend "Failed to Switch Account: "
            L10n.setLanguagePreference("en")
            val legacy409 = fakeResponse(409, """{"error":"Cockpit WebSocket unreachable"}""")
            val legacyFormatted = ErrorDiagnostics.formatCockpitSwitchError(legacy409)
            assertEquals("Cockpit WebSocket unreachable (HTTP 409)", legacyFormatted)
            assertFalse(legacyFormatted.startsWith("Failed to Switch Account"))

            // Defensive prefix stripping across locales
            assertEquals(
                "Cockpit WebSocket unreachable (HTTP 409)",
                ErrorDiagnostics.stripDuplicateActionPrefix(
                    "Failed to Switch Account: Cockpit WebSocket unreachable (HTTP 409)",
                    "Failed to Switch Account"
                )
            )
            assertEquals(
                "未找到目标账号",
                ErrorDiagnostics.stripDuplicateActionPrefix(
                    "切换账号失败：未找到目标账号",
                    "切换账号失败"
                )
            )
            // Full sentence starting with similar words (comma/period, not colon) must stay intact
            val sentence = "切换账号失败，请查看电脑端 mgy 网关日志排查原因"
            assertEquals(sentence, ErrorDiagnostics.stripDuplicateActionPrefix(sentence, "切换账号失败"))

            // Future structured switch error code on 409/500 preserves localized message
            val future500 = fakeResponse(500, """{"code":"COCKPIT_BINARY_CORRUPTED","error":"Cockpit Tools binary is corrupted"}""")
            assertEquals("Cockpit Tools binary is corrupted", ErrorDiagnostics.formatCockpitSwitchError(future500))

            // Genuine infra errors still classify as expected without duplicating dialog title
            val offline503 = fakeResponse(503, """{"error":"gateway_offline"}""", "gateway_offline")
            val offlineFormatted = ErrorDiagnostics.formatCockpitSwitchError(offline503)
            assertEquals(ErrorCategory.GATEWAY_OFFLINE, ErrorDiagnostics.diagnose(offlineFormatted).category)
            assertFalse(offlineFormatted.startsWith("Failed to Switch Account"))

            val bare500 = fakeResponse(500, "")
            val bare500Formatted = ErrorDiagnostics.formatCockpitSwitchError(bare500)
            assertEquals(ErrorCategory.GATEWAY_TIMEOUT, ErrorDiagnostics.diagnose(bare500Formatted).category)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `tunnel_quota_exceeded 429 shows dedicated 24h relay quota guidance across locales`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hans")
            val resp = fakeResponse(429, """{"error":"tunnel_quota_exceeded"}""", "tunnel_quota_exceeded")
            val formatted = ErrorDiagnostics.formatHttpResponseError(resp)
            val guide = ErrorDiagnostics.diagnose(formatted)
            assertEquals(ErrorCategory.RATE_LIMITED, guide.category)
            assertEquals(ErrorSeverity.WARNING, guide.severity)
            assertEquals("公网中继 24 小时流量已达上限", guide.title)
            assertEquals(ErrorSuggestedAction.DISMISS, guide.primaryAction)
            assertTrue(guide.showsLinkDiagnostics)
            assertTrue(guide.checks.any { it.contains("局域网") })

            L10n.setLanguagePreference("en")
            val enGuide = ErrorDiagnostics.diagnose(429, "tunnel_quota_exceeded", "tunnel_quota_exceeded")
            assertEquals("Public relay 24-hour traffic limit reached", enGuide.title)
            assertTrue(enGuide.checks.any { it.contains("LAN", ignoreCase = true) })

            val rlGuide = ErrorDiagnostics.diagnose(429, "tunnel_rate_limited", "tunnel_rate_limited")
            assertEquals("Relay channel busy", rlGuide.title)
            assertEquals(ErrorSuggestedAction.RETRY, rlGuide.primaryAction)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `e2ee_decrypt_rate_limited 429 never maps to model quota and shows E2EE temporary protection across locales`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hans")
            val resp = fakeResponse(429, """{"error":"e2ee_decrypt_rate_limited"}""", "e2ee_decrypt_rate_limited")
            val formatted = ErrorDiagnostics.formatHttpResponseError(resp)
            assertTrue("Formatted banner should show E2EE protection title, got: $formatted", formatted.contains("端到端加密触发临时保护"))
            assertFalse("Formatted banner must never blame model quota: $formatted", formatted.contains("模型额度受限"))

            val guide = ErrorDiagnostics.diagnose(formatted)
            assertEquals(ErrorCategory.RATE_LIMITED, guide.category)
            assertEquals(ErrorSeverity.WARNING, guide.severity)
            assertEquals("端到端加密触发临时保护", guide.title)
            assertTrue(guide.summary.contains("非模型额度受限"))
            assertEquals(ErrorSuggestedAction.OPEN_SETTINGS, guide.primaryAction)
            assertEquals(ErrorSuggestedAction.RETRY, guide.secondaryAction)
            assertTrue(guide.showsLinkDiagnostics)
            assertTrue(guide.checks.any { it.contains("60 秒") })
            assertTrue(guide.checks.any { it.contains("mgy pair") })

            val report = ErrorDiagnostics.formatReport(guide, emptyList())
            assertTrue(report.contains("NOT an upstream model quota"))
            assertTrue(report.contains("mgy pair"))
            assertFalse(report.contains("instead of changing gateway pairing config"))

            L10n.setLanguagePreference("en")
            val enGuide = ErrorDiagnostics.diagnose(429, "e2ee_decrypt_rate_limited", "e2ee_decrypt_rate_limited")
            assertEquals("E2EE temporary protection triggered", enGuide.title)
            assertTrue(enGuide.summary.contains("not a model quota limit", ignoreCase = true))
            assertTrue(enGuide.checks.any { it.contains("mgy pair") })

            // e2ee_open_decrypt_failed maps to AUTH_EXPIRED
            val openFailGuide = ErrorDiagnostics.diagnose(1008, "e2ee_open_decrypt_failed", "e2ee_open_decrypt_failed")
            assertEquals(ErrorCategory.AUTH_EXPIRED, openFailGuide.category)

            // e2ee_rpc_busy and ws_handshake_busy map to transient channel busy rather than model quota
            for (busyCode in listOf("e2ee_rpc_busy", "ws_handshake_busy")) {
                val busyGuide = ErrorDiagnostics.diagnose(429, busyCode, busyCode)
                assertEquals(ErrorCategory.RATE_LIMITED, busyGuide.category)
                assertEquals("Relay channel busy", busyGuide.title)
            }
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `http2 stream reset internal error maps to NETWORK_UNAVAILABLE with link diagnostics`() {
        val directGuide = ErrorDiagnostics.diagnose("下载文档失败: stream was reset: INTERNAL_ERROR")
        assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, directGuide.category)
        assertTrue(directGuide.showsLinkDiagnostics)
        assertEquals(ErrorSuggestedAction.RETRY, directGuide.primaryAction)

        // Backwards compatibility with legacy wrapped message from pre-fix builds
        val legacyGuide = ErrorDiagnostics.diagnose(
            "下载文档失败: E2EE response decrypt failed: stream was reset: INTERNAL_ERROR"
        )
        assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, legacyGuide.category)
        assertTrue(legacyGuide.showsLinkDiagnostics)

        // Bare upstream INTERNAL_ERROR without stream/reset/e2ee context must NOT misclassify as local network drop
        val bareUpstream = ErrorDiagnostics.diagnose("RPC failed: INTERNAL_ERROR")
        assertEquals(ErrorCategory.GENERIC, bareUpstream.category)
    }

    @Test
    fun `400 gateway local validation codes map to GATEWAY_VALIDATION instead of upstream REQUEST_REJECTED`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh")
            val resp = fakeResponse(
                400,
                """{"code":"invalid_sidecar_id","error":"无效的 sidecarId"}""",
                "invalid_sidecar_id"
            )
            val formatted = ErrorDiagnostics.formatHttpResponseError(resp)
            assertTrue("Expected gateway validation title, got: $formatted", formatted.contains("请求参数未通过网关校验"))
            assertTrue("Expected gateway detail, got: $formatted", formatted.contains("无效的 sidecarId"))
            assertFalse("Must not blame Antigravity upstream: $formatted", formatted.contains("Antigravity 拒绝"))

            val guide = ErrorDiagnostics.diagnose(formatted)
            assertEquals(ErrorCategory.GATEWAY_VALIDATION, guide.category)
            assertEquals(ErrorSeverity.WARNING, guide.severity)
            assertEquals("请求参数未通过网关校验", guide.title)
            assertEquals("无效的 sidecarId", guide.summary)
            assertEquals(ErrorSuggestedAction.DISMISS, guide.primaryAction)
            assertFalse(guide.showsLinkDiagnostics)

            val report = ErrorDiagnostics.formatReport(guide, emptyList())
            assertTrue(report.contains("Category: gateway_validation"))
            assertTrue(report.contains("NOT upstream Antigravity"))

            // Legacy gateway 400 without structured code
            val legacyGuide = ErrorDiagnostics.diagnose(400, null, "invalid sidecarId")
            assertEquals(ErrorCategory.GATEWAY_VALIDATION, legacyGuide.category)

            // Other gateway validation codes
            for (code in listOf("invalid_log_filename", "cron_malformed", "unsupported_action", "invalid_request")) {
                val g = ErrorDiagnostics.diagnose(400, code, "HTTP 400 [$code]")
                assertEquals("Expected GATEWAY_VALIDATION for $code", ErrorCategory.GATEWAY_VALIDATION, g.category)
            }

            // Actual upstream 400 and invalid_request_error must stay REQUEST_REJECTED
            val upstreamGuide = ErrorDiagnostics.diagnose(
                400,
                "upstream_invalid_argument",
                "upstream error (HTTP 400): invalid sidecarId"
            )
            assertEquals(ErrorCategory.REQUEST_REJECTED, upstreamGuide.category)
            assertEquals("当前请求被 Antigravity 拒绝", upstreamGuide.title)

            val tokenBoundaryGuide = ErrorDiagnostics.diagnose(
                400,
                null,
                "upstream provider returned invalid_request_error: bad param"
            )
            assertEquals(ErrorCategory.REQUEST_REJECTED, tokenBoundaryGuide.category)

            // Localized English rendering
            L10n.setLanguagePreference("en")
            val enGuide = ErrorDiagnostics.diagnose(400, "invalid_sidecar_id", "Invalid sidecarId")
            assertEquals(ErrorCategory.GATEWAY_VALIDATION, enGuide.category)
            assertEquals("Request parameters rejected by gateway", enGuide.title)
            assertEquals("Invalid sidecarId", enGuide.summary)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `upstream model stream idle timeout and context deadline exceeded never map to local gateway NETWORK_UNAVAILABLE`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hans")
            val rawErr = "API error (attempt 1/9): request failed: stream idle timeout (5m0s): context deadline exceeded"

            // 1. Direct diagnose() (e.g. generic caller without trajectory metadata)
            val directGuide = ErrorDiagnostics.diagnose(rawErr)
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, directGuide.category)
            assertEquals(ErrorSeverity.WARNING, directGuide.severity)
            assertEquals("上游模型流式响应超时", directGuide.title)
            assertFalse(directGuide.showsLinkDiagnostics)
            assertTrue(directGuide.checks.any { it.contains("TUN") })
            assertTrue(directGuide.checks.any { it.contains("/compact") && it.contains("推理档位") })

            val report = ErrorDiagnostics.formatReport(directGuide, emptyList())
            assertTrue(report.contains("Category: upstream_stream_timeout"))
            assertTrue(report.contains("TUN"))
            assertTrue(report.contains("/compact"))
            assertTrue(report.contains("reasoning effort"))
            assertFalse("Must not blame local port 58900: $report", report.contains("58900"))
            assertFalse("Must not ask for mgy lan status: $report", report.contains("mgy lan status"))
            assertFalse("Must not ask for local healthz: $report", report.contains("/healthz"))

            // 2. Chat banner/sheet entrypoint diagnoseChatError with trajectory context & legacy errorKind
            val bannerGuide = ErrorDiagnostics.diagnoseChatError(
                rawError = rawErr,
                isTrajectoryError = true,
                errorKind = "network_error"
            )
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, bannerGuide.category)
            assertFalse(bannerGuide.showsLinkDiagnostics)
            assertTrue(bannerGuide.technicalDetail.contains("Android"))
            assertTrue(bannerGuide.technicalDetail.contains("stream idle timeout (5m0s)"))

            // 3. diagnoseChatBubbleError with either new upstream_stream_timeout or legacy network_error kind
            val bubbleNew = ErrorDiagnostics.diagnoseChatBubbleError("upstream_stream_timeout", rawErr)
            assertNotNull(bubbleNew)
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, bubbleNew?.category)
            assertFalse(bubbleNew!!.showsLinkDiagnostics)

            val bubbleLegacy = ErrorDiagnostics.diagnoseChatBubbleError("network_error", rawErr)
            assertNotNull(bubbleLegacy)
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, bubbleLegacy?.category)

            // 4. Bare request failed: context deadline exceeded without HTTP status
            val bareDeadline = ErrorDiagnostics.diagnose("request failed: context deadline exceeded")
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, bareDeadline.category)

            // 5. Localized English & Japanese rendering
            L10n.setLanguagePreference("en")
            val enGuide = ErrorDiagnostics.diagnose(rawErr)
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, enGuide.category)
            assertEquals("Upstream model stream timed out", enGuide.title)
            assertTrue(enGuide.checks.any { it.contains("/compact") })

            L10n.setLanguagePreference("ja")
            val jaGuide = ErrorDiagnostics.diagnose(rawErr)
            assertEquals(ErrorCategory.UPSTREAM_STREAM_TIMEOUT, jaGuide.category)
            assertEquals("上流モデルのストリーム応答がタイムアウトしました", jaGuide.title)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `upstream model network errors separate from local gateway NETWORK_UNAVAILABLE while preserving real gateway disconnects`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hans")

            // 1. Upstream API EOF / TLS / dial tcp errors via diagnose() & diagnoseChatBubbleError()
            val upstreamEof = "API error (attempt 1/9): request failed: Post \"https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse\": Post \"https://oauth2.googleapis.com/token\": EOF"
            val eofGuide = ErrorDiagnostics.diagnose(upstreamEof)
            assertEquals(ErrorCategory.UPSTREAM_MODEL_NETWORK, eofGuide.category)
            assertEquals("电脑端访问模型网络异常", eofGuide.title)
            assertFalse(eofGuide.showsLinkDiagnostics)

            val upstreamTls = "API error (attempt 2/9): request failed: dial tcp 142.250.1.1:443: tls handshake timeout"
            val tlsGuide = ErrorDiagnostics.diagnose(upstreamTls)
            assertEquals(ErrorCategory.UPSTREAM_MODEL_NETWORK, tlsGuide.category)
            assertFalse(tlsGuide.showsLinkDiagnostics)

            val bubbleNet = ErrorDiagnostics.diagnoseChatBubbleError("network_error", "dial tcp 142.250.1.1:443: connection refused")
            assertNotNull(bubbleNet)
            assertEquals(ErrorCategory.UPSTREAM_MODEL_NETWORK, bubbleNet?.category)
            val netReport = ErrorDiagnostics.formatReport(bubbleNet!!, emptyList())
            assertTrue(netReport.contains("Category: upstream_model_network"))
            assertFalse("Upstream model network report must not suggest port 58900: $netReport", netReport.contains("58900"))
            assertFalse("Upstream model network report must not suggest mgy lan status: $netReport", netReport.contains("mgy lan status"))

            // 2. Trajectory overloaded / connection refused routed via diagnoseChatError(isTrajectoryError = true)
            val trajOverloaded = ErrorDiagnostics.diagnoseChatError(
                rawError = "API error: HTTP 503 service unavailable (overloaded)",
                isTrajectoryError = true,
                errorKind = "upstream_overloaded"
            )
            assertEquals(ErrorCategory.UPSTREAM_OVERLOADED, trajOverloaded.category)

            // 3. Genuine phone -> local gateway transport errors MUST stay NETWORK_UNAVAILABLE / GATEWAY_TIMEOUT with port 58900 checks
            val localRefused = ErrorDiagnostics.diagnoseChatError(
                rawError = "发送失败: Failed to connect to /192.168.50.10:58900 (connection refused)",
                isTrajectoryError = false
            )
            assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, localRefused.category)
            assertTrue(localRefused.showsLinkDiagnostics)
            val localReport = ErrorDiagnostics.formatReport(localRefused, emptyList())
            assertTrue(localReport.contains("58900"))
            assertTrue(localReport.contains("mgy lan status"))

            val localSocketTimeout = ErrorDiagnostics.diagnose("发送失败: SocketTimeoutException: timeout")
            assertEquals(ErrorCategory.NETWORK_UNAVAILABLE, localSocketTimeout.category)
            assertTrue(localSocketTimeout.showsLinkDiagnostics)

            val gateway502 = ErrorDiagnostics.diagnose(502, "upstream_proxy_error", "context deadline exceeded")
            assertEquals(ErrorCategory.GATEWAY_TIMEOUT, gateway502.category)
            assertTrue(gateway502.showsLinkDiagnostics)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun `404 file_not_found and hub_file_not_found_nodes map to FILE_NOT_FOUND instead of NOT_FOUND`() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh-Hans")

            val resp = fakeResponse(404, "file not found", "file_not_found")
            val formatted = ErrorDiagnostics.formatHttpResponseError(resp)
            assertTrue("Expected formatted error to contain 未找到目标文件: $formatted", formatted.contains("未找到目标文件"))
            assertFalse("Must not mislabel file_not_found as 未找到目标会话或接口: $formatted", formatted.contains("未找到目标会话或接口"))

            val guide = ErrorDiagnostics.diagnose("下载文档失败: $formatted")
            assertEquals(ErrorCategory.FILE_NOT_FOUND, guide.category)
            assertEquals(ErrorSeverity.WARNING, guide.severity)
            assertEquals("未找到目标文件", guide.title)
            assertEquals(ErrorSuggestedAction.RETRY, guide.primaryAction)
            assertEquals(ErrorSuggestedAction.DISMISS, guide.secondaryAction)
            assertFalse(guide.showsLinkDiagnostics)

            val hubGuide = ErrorDiagnostics.diagnose(404, "hub_file_not_found_nodes", "file not found on any online node")
            assertEquals(ErrorCategory.FILE_NOT_FOUND, hubGuide.category)

            val legacyGuide = ErrorDiagnostics.diagnose(404, null, "file not found")
            assertEquals(ErrorCategory.FILE_NOT_FOUND, legacyGuide.category)

            val report = ErrorDiagnostics.formatReport(guide, emptyList())
            assertTrue(report.contains("Category: file_not_found"))
            assertTrue(report.contains("do NOT re-pair"))

            // Genuine missing conversation 404 still maps to NOT_FOUND.
            val conv404 = ErrorDiagnostics.diagnose(404, "upstream_not_found", "trajectory has been deleted")
            assertEquals(ErrorCategory.NOT_FOUND, conv404.category)
            assertEquals("未找到目标会话或接口", conv404.title)

            // English & Japanese localized labels.
            L10n.setLanguagePreference("en")
            assertEquals("File not found", ErrorDiagnostics.diagnose(404, "file_not_found", "file not found").title)
            L10n.setLanguagePreference("ja")
            assertEquals("対象ファイルが見つかりません", ErrorDiagnostics.diagnose(404, "file_not_found", "file not found").title)
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }
}
