package com.antigravity.mobile.data.service

import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Response
import java.util.Locale

enum class ErrorCategory(val code: String) {
    GATEWAY_OFFLINE("gateway_offline"),
    UPSTREAM_NOT_CONNECTED("upstream_not_connected"),
    TUNNEL_OFFLINE("tunnel_offline"),
    CONTEXT_OVERFLOW("context_overflow"),
    GATEWAY_VALIDATION("gateway_validation"),
    REQUEST_REJECTED("request_rejected"),
    ATTACHMENT_INVALID("attachment_invalid"),
    PROTOCOL_MISMATCH("protocol_mismatch"),
    FILE_ACCESS_RESTRICTED("file_access_restricted"),
    FILE_NOT_FOUND("file_not_found"),
    CF_ACCESS_REJECTED("cf_access_rejected"),
    AUTH_EXPIRED("auth_expired"),
    NOT_FOUND("not_found"),
    PAYLOAD_TOO_LARGE("payload_too_large"),
    ROLLING_LIMIT_5H("rolling_limit_5h"),
    API_KEY_ERROR("api_key_error"),
    RATE_LIMITED("rate_limited"),
    GATEWAY_TIMEOUT("gateway_timeout"),
    NETWORK_UNAVAILABLE("network_unavailable"),
    UPSTREAM_STREAM_TIMEOUT("upstream_stream_timeout"),
    UPSTREAM_MODEL_NETWORK("upstream_model_network"),
    UPSTREAM_OVERLOADED("upstream_overloaded"),
    GENERIC("generic")
}

enum class ErrorSeverity {
    WARNING,
    CRITICAL
}

enum class ErrorSuggestedAction {
    RETRY,
    LAUNCH_UPSTREAM,
    NEW_SESSION,
    OPEN_SETTINGS,
    DISMISS
}

data class FriendlyErrorGuide(
    val category: ErrorCategory,
    val severity: ErrorSeverity,
    val title: String,
    val summary: String,
    val checks: List<String>,
    val primaryAction: ErrorSuggestedAction,
    val secondaryAction: ErrorSuggestedAction? = null,
    val technicalDetail: String,
    val showsLinkDiagnostics: Boolean,
    val canLaunchUpstream: Boolean = false,
    val launchTarget: String? = null,
    val upstreamReason: String? = null
)

data class UpstreamLaunchCapability(
    val canLaunch: Boolean,
    val target: String? = null,
    val alreadyConnected: Boolean = false,
    val canStop: Boolean = false,
    val stopTarget: String? = null
)

sealed class UpstreamLaunchOutcome {
    data object Connected : UpstreamLaunchOutcome()
    data class Failed(val message: String) : UpstreamLaunchOutcome()
    data class TimedOut(val message: String) : UpstreamLaunchOutcome()
}

sealed class UpstreamStopOutcome {
    data object Stopped : UpstreamStopOutcome()
    data class Failed(val message: String) : UpstreamStopOutcome()
    data class TimedOut(val message: String) : UpstreamStopOutcome()
}

enum class DiagnosticHopStatus {
    PENDING,
    RUNNING,
    OK,
    WARNING,
    FAILED
}

data class DiagnosticHopResult(
    val id: String,
    val title: String,
    val status: DiagnosticHopStatus,
    val detail: String,
    val latencyMs: Int? = null
)

/**
 * Typed exception raised when an HTTP gateway request times out or hits a transient 502/504/524 edge timeout.
 */
class GatewayTimeoutException(
    val statusCode: Int? = null,
    message: String,
    cause: Throwable? = null
) : RuntimeException(message, cause)

/**
 * Typed exception preserving the HTTP status code (e.g., 409 conflict) alongside the user-facing error message.
 */
class HttpStatusException(
    val statusCode: Int,
    message: String,
    val mgyErrorCode: String? = null
) : RuntimeException(message)

object ErrorDiagnostics {
    fun isTimeoutStatusCode(statusCode: Int): Boolean =
        statusCode == 502 || statusCode == 504 || statusCode == 524

    fun isTimeoutOrDispatchedError(err: Throwable?): Boolean {
        if (err == null) return false
        var cur: Throwable? = err
        var depth = 0
        while (cur != null && depth < 6) {
            if (cur is GatewayTimeoutException || cur is java.net.SocketTimeoutException) {
                return true
            }
            cur = cur.cause
            depth++
        }
        return isTimeoutOrDispatchedMessage(err.message.orEmpty())
    }

    fun isTimeoutOrDispatchedMessage(msg: String): Boolean {
        if (msg.isBlank()) return false
        val lower = msg.lowercase()
        return msg.contains("超时") ||
            msg.contains("逾時") ||
            msg.contains("送达服务器") ||
            msg.contains("送達伺服器") ||
            msg.contains("タイムアウト") ||
            msg.contains("サーバーに届きました") ||
            msg.contains("시간 초과") ||
            msg.contains("시간이 초과") ||
            msg.contains("서버에 도달") ||
            lower.contains("timed out") ||
            lower.contains("timeout") ||
            lower.contains("reached the server") ||
            lower.contains("tempo limite") ||
            lower.contains("tempo esgotado") ||
            lower.contains("resposta expirou") ||
            lower.contains("chegou ao servidor") ||
            lower.contains("enviada ao servidor") ||
            lower.contains("서버에 전달") ||
            lower.contains("zaman aşımı") ||
            lower.contains("zaman aşımına") ||
            lower.contains("zaman asimi") ||
            lower.contains("sunucuya ulaştı") ||
            lower.contains("quá thời gian") ||
            lower.contains("hết thời gian") ||
            lower.contains("đã gửi tới máy chủ") ||
            lower.contains("đã đến máy chủ") ||
            lower.contains("đã tới máy chủ") ||
            lower.contains("тайм-аут") ||
            lower.contains("таймаут") ||
            lower.contains("истекло время ожидания") ||
            lower.contains("время ожидания истекло") ||
            lower.contains("дошла до сервера") ||
            lower.contains("доставлена на сервер") ||
            lower.contains("доставлено на сервер") ||
            lower.contains("tiempo de espera") ||
            lower.contains("tiempo agotado") ||
            lower.contains("llegó al servidor") ||
            lower.contains("alcanzó el servidor") ||
            lower.contains("zeitüberschreitung") ||
            lower.contains("hat den server erreicht") ||
            lower.contains("délai dépassé") ||
            lower.contains("délai expiré") ||
            lower.contains("expiré") ||
            lower.contains("reçu par le serveur") ||
            lower.contains("atteint le serveur") ||
            lower.contains("waktu habis") ||
            lower.contains("waktu tunggu habis") ||
            lower.contains("batas waktu") ||
            lower.contains("sampai di server") ||
            lower.contains("diterima server") ||
            lower.contains("หมดเวลา") ||
            lower.contains("ถึงเซิร์ฟเวอร์แล้ว") ||
            lower.contains("scaduto") ||
            lower.contains("scaduta") ||
            lower.contains("tempo scaduto") ||
            lower.contains("raggiunto il server") ||
            lower.contains("ricevuto dal server") ||
            lower.contains("przekroczono limit czasu") ||
            lower.contains("przekroczono czas") ||
            lower.contains("przekroczył czas") ||
            lower.contains("upłynął limit czasu") ||
            lower.contains("limit czasu") ||
            lower.contains("dotarł do serwera") ||
            lower.contains("dotarła do serwera") ||
            lower.contains("dotarło do serwera") ||
            lower.contains("dotarło na serwer") ||
            lower.contains("odebrano przez serwer") ||
            lower.contains("انتهت مهلة") ||
            lower.contains("انتهت مهلت") ||
            lower.contains("انتهاء المهلة") ||
            lower.contains("وصل إلى الخادم") ||
            lower.contains("وصلت إلى الخادم") ||
            lower.contains("استلمه الخادم") ||
            lower.contains("тайм-аут") ||
            lower.contains("перевищено час очікування") ||
            lower.contains("час очікування вичерпано") ||
            lower.contains("вичерпано час очікування") ||
            lower.contains("дійшло до сервера") ||
            lower.contains("доставлено на сервер") ||
            lower.contains("פסק זמן") ||
            lower.contains("פג הזמן הקצוב") ||
            lower.contains("הזמן הקצוב חלף") ||
            lower.contains("חלף הזמן הקצוב") ||
            lower.contains("הגיע לשרת") ||
            lower.contains("התקבל בשרת") ||
            lower.contains("tamat masa") ||
            lower.contains("had masa tamat") ||
            lower.contains("sampai ke pelayan") ||
            lower.contains("diterima pelayan")
    }
    private val lenientJson = Json { ignoreUnknownKeys = true; isLenient = true }

    private data class UpstreamLaunchHint(
        val reason: String?,
        val canLaunch: Boolean,
        val target: String?
    )

    private val upstreamLaunchHints = LinkedHashMap<String, UpstreamLaunchHint>(16, 0.75f, true)

    fun recordUpstreamLaunchHint(message: String, reason: String?, canLaunch: Boolean, target: String?) {
        val key = message.trim()
        if (key.isEmpty()) return
        synchronized(upstreamLaunchHints) {
            upstreamLaunchHints[key] = UpstreamLaunchHint(
                reason = reason?.trim()?.lowercase()?.ifEmpty { null },
                canLaunch = canLaunch,
                target = target?.trim()?.lowercase()?.ifEmpty { null }
            )
            while (upstreamLaunchHints.size > 24) {
                val eldest = upstreamLaunchHints.keys.firstOrNull() ?: break
                upstreamLaunchHints.remove(eldest)
            }
        }
    }

    private fun lookupUpstreamLaunchHint(message: String): UpstreamLaunchHint? {
        val key = message.trim()
        if (key.isEmpty()) return null
        synchronized(upstreamLaunchHints) {
            return upstreamLaunchHints[key]
        }
    }

    private val httpCodeRegexes = listOf(
        Regex("""(?i)\bHTTP\s+(\d{3})\b"""),
        Regex("""\((\d{3})\)"""),
        Regex("""(?i)status(?:Code)?[=:\s]+(\d{3})""")
    )

    private val cockpitSwitchErrorCodes = setOf(
        "cockpit_required",
        "desktop_still_running",
        "non_interactive_session",
        "gui_session_unavailable",
        "desktop_app_not_found",
        "desktop_unsupported_os",
        "account_verify_mismatch",
        "keychain_write_failed",
        "oauth_unavailable",
        "cockpit_ws_unavailable",
        "account_not_found",
        "switch_failed"
    )

    private val infraErrorCodes = setOf(
        "upstream_not_connected",
        "gateway_offline",
        "relay_capacity_full",
        "gateway_unreachable",
        "tunnel_busy",
        "tunnel_ip_busy",
        "tunnel_rate_limited",
        "tunnel_quota_exceeded",
        "upstream_five_hour_limit",
        "upstream_rate_limited",
        "gemini_api_key_error",
        "upstream_auth_expired",
        "upstream_proxy_error",
        "invalid_inner_request",
        "cf_access_rejected",
        "e2ee_replay_required",
        "e2ee_replay_invalid_id",
        "e2ee_replay_clock_skew",
        "e2ee_decrypt_failed",
        "e2ee_open_decrypt_failed",
        "e2ee_decrypt_rate_limited",
        "e2ee_rpc_busy",
        "ws_handshake_busy",
        "pair_rate_limited",
        "unknown_e2ee_device",
        "e2ee_required",
        "invalid_auth"
    )

    fun isCockpitSwitchErrorCode(code: String?): Boolean {
        val normalized = code?.trim()?.lowercase(Locale.ROOT).orEmpty()
        return normalized.isNotEmpty() && normalized in cockpitSwitchErrorCodes
    }

    /**
     * Removes a leading `"<title>:"` / `"<title>："` prefix when the surrounding AlertDialog
     * already displays [actionTitle] as its title.
     */
    fun stripDuplicateActionPrefix(message: String, actionTitle: String): String {
        val trimmed = message.trim()
        val title = actionTitle.trim()
        if (trimmed.isEmpty() || title.isEmpty()) return trimmed
        if (trimmed.length <= title.length || !trimmed.startsWith(title, ignoreCase = true)) {
            return trimmed
        }
        val sepIdx = title.length
        val sep = trimmed[sepIdx]
        if (sep == ':' || sep == '：') {
            val remainder = trimmed.substring(sepIdx + 1).trim()
            if (remainder.isNotEmpty()) return remainder
        }
        return trimmed
    }

    private val knownErrorCodes = listOf(
        "upstream_not_connected",
        "gateway_offline",
        "relay_capacity_full",
        "gateway_unreachable",
        "tunnel_busy",
        "tunnel_ip_busy",
        "tunnel_rate_limited",
        "tunnel_quota_exceeded",
        "upstream_context_overflow",
        "upstream_five_hour_limit",
        "upstream_rate_limited",
        "gemini_api_key_error",
        "upstream_auth_expired",
        "upstream_invalid_argument",
        "upstream_failed_precondition",
        "upstream_not_found",
        "upstream_proxy_error",
        "upstream_stream_timeout",
        "upstream_model_network",
        "invalid_attachments",
        "invalid_image",
        "invalid_slash_command",
        "invalid_cascade_id",
        "invalid_inner_request",
        "cf_access_rejected",
        "e2ee_replay_required",
        "e2ee_replay_invalid_id",
        "e2ee_replay_clock_skew",
        "e2ee_decrypt_failed",
        "e2ee_open_decrypt_failed",
        "e2ee_decrypt_rate_limited",
        "e2ee_rpc_busy",
        "ws_handshake_busy",
        "pair_rate_limited",
        "unknown_e2ee_device",
        "e2ee_required",
        "payload_too_large",
        "relay_response_too_large",
        "preview_limit_exceeded",
        "download_limit_exceeded",
        "unknown_host",
        "marketplace_disabled_by_admin",
        "marketplace_disabled",
        "admin_policy_blocked",
        "file_access_restricted",
        "file_not_found",
        "hub_file_not_found_nodes",
        "cockpit_required",
        "desktop_still_running",
        "non_interactive_session",
        "gui_session_unavailable",
        "desktop_app_not_found",
        "desktop_unsupported_os",
        "account_verify_mismatch",
        "keychain_write_failed",
        "oauth_unavailable",
        "cockpit_ws_unavailable",
        "account_not_found",
        "switch_failed"
    )

    private val gatewayValidationErrorCodes = listOf(
        "invalid_sidecar_id",
        "sidecar_id_required",
        "invalid_log_filename",
        "invalid_json",
        "invalid_request",
        "missing_body",
        "read_body_failed",
        "unsupported_action",
        "cron_empty",
        "cron_malformed",
        "prompt_empty",
        "plugin_id_required",
        "grant_empty",
        "ids_empty",
        "cascade_id_required",
        "invalid_scope_key",
        "invalid_coordinator_id",
        "worker_name_required",
        "invalid_worker_name",
        "invalid_target_conv",
        "feedback_empty",
        "uri_or_cascade_required",
        "invalid_attachment_id",
        "invalid_artifact_path",
        "invalid_voice_path",
        "templates_required"
    )

    private val gatewayValidationErrorCodeSet = gatewayValidationErrorCodes.toSet()

    /**
     * Reads `X-Mgy-Error` header and peeks up to 2 KiB of the response body without consuming it.
     */
    fun extractResponseSummary(response: Response): Pair<String?, String> {
        val headerCode = response.header("X-Mgy-Error")?.trim()?.lowercase(Locale.ROOT)?.takeIf { it.isNotEmpty() }
        val rawBody = try {
            response.peekBody(2048L).string().trim()
        } catch (_: Exception) {
            ""
        }
        var codeFromJson: String? = null
        var msgFromJson: String? = null
        if (rawBody.startsWith("{")) {
            try {
                val obj = lenientJson.parseToJsonElement(rawBody).jsonObject
                val codeVal = obj["code"]?.jsonPrimitive?.contentOrNull?.trim()
                val errVal = obj["error"]?.jsonPrimitive?.contentOrNull?.trim()
                val msgVal = obj["message"]?.jsonPrimitive?.contentOrNull?.trim()
                val reasonVal = obj["reason"]?.jsonPrimitive?.contentOrNull?.trim()
                if (!codeVal.isNullOrEmpty()) codeFromJson = codeVal.lowercase(Locale.ROOT)
                if (!msgVal.isNullOrEmpty()) {
                    msgFromJson = msgVal
                } else if (!errVal.isNullOrEmpty()) {
                    msgFromJson = errVal
                }
                if (codeFromJson == null && !errVal.isNullOrEmpty() && errVal.length <= 48 && !errVal.contains(' ')) {
                    codeFromJson = errVal.lowercase(Locale.ROOT)
                }
                if (!reasonVal.isNullOrEmpty() && msgFromJson != null && !msgFromJson.contains(reasonVal, ignoreCase = true)) {
                    msgFromJson = "$msgFromJson ($reasonVal)"
                }
            } catch (_: Exception) {
            }
        }
        val resolvedCode = headerCode ?: codeFromJson
        val rawDetail = msgFromJson ?: rawBody.ifBlank { "HTTP ${response.code}" }
        return resolvedCode to sanitizeSnippet(rawDetail)
    }

    /**
     * Unified HTTP non-2xx error formatter for [ApiClient] that preserves structured codes and body snippets
     * instead of dropping them into bare `"xxx失败: HTTP 400"`.
     */
    fun formatHttpResponseError(response: Response, actionPrefix: String? = null): String {
        val (mgyCode, detail) = extractResponseSummary(response)
        val guide = diagnose(
            statusCode = response.code,
            mgyError = mgyCode,
            rawMessage = detail,
            action = actionPrefix
        )
        val codeTag = when {
            !mgyCode.isNullOrEmpty() -> " [$mgyCode]"
            guide.category == ErrorCategory.FILE_ACCESS_RESTRICTED -> " [file_access_restricted]"
            guide.category == ErrorCategory.FILE_NOT_FOUND -> " [file_not_found]"
            else -> ""
        }
        return when {
            isCockpitSwitchErrorCode(mgyCode) &&
                detail.isNotBlank() &&
                !detail.equals("HTTP ${response.code}", ignoreCase = true) -> {
                if (!actionPrefix.isNullOrBlank()) {
                    if (detail.startsWith(actionPrefix, ignoreCase = true)) {
                        detail
                    } else {
                        "$actionPrefix: $detail"
                    }
                } else {
                    detail
                }
            }
            guide.category == ErrorCategory.UPSTREAM_NOT_CONNECTED ||
                guide.category == ErrorCategory.TUNNEL_OFFLINE -> {
                val reasonTag = when {
                    detail.contains("ls_access_denied", ignoreCase = true) ||
                        detail.contains("权限隔离") ||
                        detail.contains("權限隔離") -> " [ls_access_denied]"
                    detail.contains("ls_not_ready", ignoreCase = true) ||
                        detail.contains("等待服务就绪") ||
                        detail.contains("等待服務就緒") -> " [ls_not_ready]"
                    detail.contains("cli_missing_csrf", ignoreCase = true) ||
                        detail.contains("--csrf_token") -> " [cli_missing_csrf]"
                    else -> ""
                }
                "${guide.title}（HTTP ${response.code}$codeTag$reasonTag）"
            }
            guide.category != ErrorCategory.GENERIC -> {
                val base = "${guide.title}（HTTP ${response.code}$codeTag）"
                if ((guide.category == ErrorCategory.ATTACHMENT_INVALID ||
                        guide.category == ErrorCategory.GATEWAY_VALIDATION) &&
                    detail.isNotBlank() &&
                    !detail.startsWith("HTTP ", ignoreCase = true)
                ) {
                    "$base：$detail"
                } else {
                    base
                }
            }
            !actionPrefix.isNullOrBlank() -> {
                if (detail.isNotBlank() && !detail.equals("HTTP ${response.code}", ignoreCase = true)) {
                    "$actionPrefix: $detail (HTTP ${response.code})"
                } else {
                    "$actionPrefix: HTTP ${response.code}"
                }
            }
            else -> {
                if (detail.isNotBlank() && !detail.equals("HTTP ${response.code}", ignoreCase = true)) {
                    "$detail (HTTP ${response.code})"
                } else {
                    "HTTP ${response.code}"
                }
            }
        }
    }

    /**
     * Formats non-2xx responses from `/api/v1/cockpit/switch` without prepending the dialog title
     * (`"切换账号失败".loc`) and without letting heuristic 500/TLS/network classifiers overwrite the
     * gateway's already-localized actionable `error` detail.
     */
    fun formatCockpitSwitchError(response: Response): String {
        val (mgyCode, detail) = extractResponseSummary(response)
        val hasActionableDetail = detail.isNotBlank() && !detail.equals("HTTP ${response.code}", ignoreCase = true)
        val isStructuredSwitchError = isCockpitSwitchErrorCode(mgyCode) ||
            (response.code in setOf(400, 409, 500) &&
                !mgyCode.isNullOrEmpty() &&
                mgyCode !in infraErrorCodes &&
                hasActionableDetail)
        val title = "切换账号失败".loc
        if (isStructuredSwitchError && hasActionableDetail) {
            return stripDuplicateActionPrefix(detail, title)
        }
        return stripDuplicateActionPrefix(
            formatHttpResponseError(response, actionPrefix = null),
            title
        )
    }

    fun diagnose(message: String, action: String? = null): FriendlyErrorGuide {
        val trimmed = message.trim()
        val hint = lookupUpstreamLaunchHint(trimmed)
        val statusCode = extractHttpStatusCode(trimmed)
        val mgyCode = extractKnownCode(trimmed)
        return diagnose(
            statusCode = statusCode,
            mgyError = mgyCode,
            rawMessage = trimmed,
            action = action,
            upstreamReason = hint?.reason,
            canLaunchUpstream = hint?.canLaunch ?: false,
            launchTarget = hint?.target
        )
    }

    fun diagnose(
        statusCode: Int?,
        mgyError: String?,
        rawMessage: String,
        action: String? = null,
        upstreamReason: String? = null,
        canLaunchUpstream: Boolean = false,
        launchTarget: String? = null
    ): FriendlyErrorGuide {
        val code = (mgyError ?: extractKnownCode(rawMessage)).orEmpty().trim().lowercase(Locale.ROOT)
        val lower = rawMessage.lowercase(Locale.ROOT)
        val cleanRaw = sanitizeSnippet(rawMessage)
        val techDetail = buildTechnicalDetail(statusCode, code, action, cleanRaw)

        // 0. Structured Cockpit account-switch errors (gateway already returns localized actionable guidance)
        if (isCockpitSwitchErrorCode(code)) {
            return FriendlyErrorGuide(
                category = ErrorCategory.GENERIC,
                severity = ErrorSeverity.WARNING,
                title = "切换账号失败".loc,
                summary = cleanRaw.ifBlank { "切换账号失败".loc },
                checks = emptyList(),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 1. Cloudflare legacy tunnel offline (530 / 1033)
        if (statusCode == 530 || lower.contains("cloudflare 1033") || lower.contains("error code: 1033") || lower.contains("argo tunnel")) {
            return FriendlyErrorGuide(
                category = ErrorCategory.TUNNEL_OFFLINE,
                severity = ErrorSeverity.CRITICAL,
                title = "电脑端隧道未连接".loc,
                summary = "当前使用的旧版远程隧道已断开，手机暂时无法抵达电脑端网关。".loc,
                checks = listOf(
                    "确认电脑处于开机联网状态，且 mgy 网关进程仍在运行".loc,
                    "在电脑终端执行 mgy update 升级至最新版并重启，自动切换到多节点加密中继".loc,
                    "若与电脑在同一 Wi-Fi，可点击重试自动切回局域网直连".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 2. Upstream Antigravity IDE not connected / permission isolated / warming up
        val reason = upstreamReason?.trim()?.lowercase().orEmpty()
        if (code == "upstream_not_connected" ||
            reason.isNotEmpty() ||
            lower.contains("ls_access_denied") ||
            lower.contains("ls_not_ready") ||
            lower.contains("cli_missing_csrf") ||
            lower.contains("antigravity 未打开") ||
            lower.contains("antigravity 未就绪") ||
            lower.contains("antigravity 尚未就緒") ||
            lower.contains("desktop antigravity not ready") ||
            lower.contains("antigravity が未起動") ||
            lower.contains("antigravity chưa sẵn sàng") ||
            lower.contains("antigravity가 준비되지") ||
            lower.contains("antigravity não está pronto") ||
            lower.contains("antigravity на компьютере не готов") ||
            lower.contains("antigravity не готов") ||
            lower.contains("antigravity de escritorio no está listo") ||
            lower.contains("antigravity no está listo") ||
            lower.contains("desktop-antigravity nicht bereit") ||
            lower.contains("antigravity nicht bereit") ||
            lower.contains("antigravity sur l'ordinateur n'est pas prêt") ||
            lower.contains("antigravity n'est pas prêt") ||
            lower.contains("antigravity desktop belum siap") ||
            lower.contains("antigravity belum siap") ||
            lower.contains("antigravity บนคอมพิวเตอร์ยังไม่พร้อม") ||
            lower.contains("antigravity ยังไม่พร้อม") ||
            lower.contains("antigravity sul computer non è pronto") ||
            lower.contains("antigravity non è pronto") ||
            lower.contains("antigravity na komputerze nie jest gotowy") ||
            lower.contains("antigravity nie jest gotowy") ||
            lower.contains("antigravity على الحاسوب غير جاهز") ||
            lower.contains("antigravity غير جاهز") ||
            lower.contains("antigravity на комп'ютері не готовий") ||
            lower.contains("antigravity не готовий") ||
            lower.contains("antigravity במחשב אינו מוכן") ||
            lower.contains("antigravity לא מוכן") ||
            lower.contains("antigravity pada komputer belum sedia") ||
            lower.contains("antigravity belum sedia") ||
            lower.contains("权限隔离") ||
            lower.contains("權限隔離") ||
            lower.contains("privilege mismatch") ||
            lower.contains("権限不一致") ||
            lower.contains("uac isolation") ||
            lower.contains("uac yalıtımı") ||
            lower.contains("cách ly uac") ||
            lower.contains("uac 격리") ||
            lower.contains("isolamento uac") ||
            lower.contains("конфликт прав") ||
            lower.contains("повышенными правами") ||
            lower.contains("изоляция uac") ||
            lower.contains("diferencia de privilegios") ||
            lower.contains("privilegios elevados") ||
            lower.contains("aislamiento uac") ||
            lower.contains("rechtekonflikt") ||
            lower.contains("erhöhten rechten") ||
            lower.contains("uac-isolierung") ||
            lower.contains("uac-isolation") ||
            lower.contains("conflit de privilèges") ||
            lower.contains("privilèges élevés") ||
            lower.contains("isolation uac") ||
            lower.contains("perbedaan hak akses") ||
            lower.contains("isolasi uac") ||
            lower.contains("สิทธิ์ไม่ตรงกัน") ||
            lower.contains("การแยกสิทธิ์ uac") ||
            lower.contains("conflitto di privilegi") ||
            lower.contains("privilegi elevati") ||
            lower.contains("isolamento uac") ||
            lower.contains("niezgodność uprawnień") ||
            lower.contains("podwyższone uprawnienia") ||
            lower.contains("izolacja uac") ||
            lower.contains("تعارض الصلاحيات") ||
            lower.contains("صلاحيات المسؤول") ||
            lower.contains("عزل uac") ||
            lower.contains("невідповідність прав") ||
            lower.contains("підвищені права") ||
            lower.contains("ізоляція uac") ||
            lower.contains("אי-התאמת הרשאות") ||
            lower.contains("הרשאות מנהל") ||
            lower.contains("בידוד uac") ||
            lower.contains("ketidakpadanan keistimewaan") ||
            lower.contains("keistimewaan pentadbir") ||
            lower.contains("pengasingan uac") ||
            lower.contains("等待服务就绪") ||
            lower.contains("等待服務就緒") ||
            lower.contains("chờ dịch vụ cục bộ sẵn sàng") ||
            lower.contains("chờ dịch vụ sẵn sàng") ||
            lower.contains("로컬 서비스 준비를 기다리는") ||
            lower.contains("서비스가 준비될 때까지") ||
            lower.contains("aguardando o serviço local ficar pronto") ||
            lower.contains("aguardando o serviço ficar pronto") ||
            lower.contains("ожидание готовности локальной службы") ||
            lower.contains("ожидание готовности сервиса") ||
            lower.contains("esperando a que su servicio local esté listo") ||
            lower.contains("esperando servicio") ||
            lower.contains("der lokale dienst startet noch") ||
            lower.contains("wartet auf dienst") ||
            lower.contains("en attente du service local") ||
            lower.contains("service local en cours d'initialisation") ||
            lower.contains("menunggu layanan lokal siap") ||
            lower.contains("menunggu layanan siap") ||
            lower.contains("รอให้บริการพร้อม") ||
            lower.contains("กำลังเริ่มต้นบริการ") ||
            lower.contains("in attesa del servizio locale") ||
            lower.contains("servizio locale in avvio") ||
            lower.contains("oczekiwanie na usługę lokalną") ||
            lower.contains("usługa lokalna uruchamia się") ||
            lower.contains("بانتظار جاهزية الخدمة المحلية") ||
            lower.contains("جارٍ تهيئة الخدمة المحلية") ||
            lower.contains("очікування готовності локальної служби") ||
            lower.contains("локальна служба запускається") ||
            lower.contains("ממתין לשירות המקומי") ||
            lower.contains("השירות המקומי מאותחל") ||
            lower.contains("menunggu perkhidmatan tempatan sedia") ||
            lower.contains("perkhidmatan tempatan sedang dimulakan") ||
            lower.contains("antigravity upstream not connected") ||
            lower.contains("language_server is not connected") ||
            lower.contains("language_server not connected")
        ) {
            val resolvedReason: String
            val checks = when {
                reason == "ls_access_denied" ||
                    lower.contains("ls_access_denied") ||
                    lower.contains("权限隔离") ||
                    lower.contains("權限隔離") ||
                    lower.contains("privilege mismatch") ||
                    lower.contains("権限不一致") ||
                    lower.contains("uac isolation") ||
                    lower.contains("uac yalıtımı") ||
                    lower.contains("cách ly uac") ||
                    lower.contains("uac 격리") ||
                    lower.contains("isolamento uac") ||
                    lower.contains("конфликт прав") ||
                    lower.contains("повышенными правами") ||
                    lower.contains("изоляция uac") ||
                    lower.contains("diferencia de privilegios") ||
                    lower.contains("privilegios elevados") ||
                    lower.contains("aislamiento uac") ||
                    lower.contains("rechtekonflikt") ||
                    lower.contains("erhöhten rechten") ||
                    lower.contains("uac-isolierung") ||
                    lower.contains("uac-isolation") ||
                    lower.contains("conflit de privilèges") ||
                    lower.contains("écart de privilèges") ||
                    lower.contains("privilèges élevés") ||
                    lower.contains("isolation uac") ||
                    lower.contains("perbedaan hak akses") ||
                    lower.contains("hak istimewa") ||
                    lower.contains("isolasi uac") ||
                    lower.contains("สิทธิ์ไม่ตรงกัน") ||
                    lower.contains("สิทธิ์ระดับผู้ดูแล") ||
                    lower.contains("การแยกสิทธิ์ uac") ||
                    lower.contains("conflitto di privilegi") ||
                    lower.contains("privilegi elevati") ||
                    lower.contains("isolamento uac") ||
                    lower.contains("niezgodność uprawnień") ||
                    lower.contains("podwyższone uprawnienia") ||
                    lower.contains("izolacja uac") ||
                    lower.contains("تعارض الصلاحيات") ||
                    lower.contains("صلاحيات المسؤول") ||
                    lower.contains("عزل uac") ||
                    lower.contains("невідповідність прав") ||
                    lower.contains("підвищені права") ||
                    lower.contains("ізоляція uac") ||
                    lower.contains("אי-התאמת הרשאות") ||
                    lower.contains("הרשאות מנהל") ||
                    lower.contains("בידוד uac") ||
                    lower.contains("ketidakpadanan keistimewaan") ||
                    lower.contains("keistimewaan pentadbir") ||
                    lower.contains("pengasingan uac") -> {
                    resolvedReason = "ls_access_denied"
                    listOf(
                        "检测到电脑端 Antigravity 与 mgy 运行权限不一致（如管理员权限启动）".loc,
                        "请用普通权限重启 Antigravity，或以相同权限重新启动 mgy 网关".loc,
                        "重启完成后点击下方「重试」即可恢复".loc
                    )
                }
                reason == "ls_not_ready" ||
                    lower.contains("ls_not_ready") ||
                    lower.contains("等待服务就绪") ||
                    lower.contains("等待服務就緒") ||
                    lower.contains("chờ dịch vụ cục bộ sẵn sàng") ||
                    lower.contains("chờ dịch vụ sẵn sàng") ||
                    lower.contains("로컬 서비스 준비를 기다리는") ||
                    lower.contains("서비스가 준비될 때까지") ||
                    lower.contains("aguardando o serviço local ficar pronto") ||
                    lower.contains("aguardando o serviço ficar pronto") ||
                    lower.contains("ожидание готовности локальной службы") ||
                    lower.contains("ожидание готовности сервиса") ||
                    lower.contains("esperando a que su servicio local esté listo") ||
                    lower.contains("esperando servicio") ||
                    lower.contains("der lokale dienst startet noch") ||
                    lower.contains("wartet auf dienst") ||
                    lower.contains("en attente du service local") ||
                    lower.contains("service local en cours d'initialisation") ||
                    lower.contains("menunggu layanan lokal siap") ||
                    lower.contains("menunggu layanan siap") ||
                    lower.contains("รอให้บริการพร้อม") ||
                    lower.contains("กำลังเริ่มต้นบริการ") ||
                    lower.contains("in attesa del servizio locale") ||
                    lower.contains("servizio locale in avvio") ||
                    lower.contains("oczekiwanie na usługę lokalną") ||
                    lower.contains("usługa lokalna uruchamia się") ||
                    lower.contains("بانتظار جاهزية الخدمة المحلية") ||
                    lower.contains("جارٍ تهيئة الخدمة المحلية") ||
                    lower.contains("очікування готовності локальної служби") ||
                    lower.contains("локальна служба запускається") ||
                    lower.contains("ממתין לשירות המקומי") ||
                    lower.contains("השירות המקומי מאותחל") ||
                    lower.contains("menunggu perkhidmatan tempatan sedia") ||
                    lower.contains("perkhidmatan tempatan sedang dimulakan") -> {
                    resolvedReason = "ls_not_ready"
                    listOf(
                        "已检测到电脑端 Antigravity 进程，服务仍在初始化中".loc,
                        "请确认电脑端 Antigravity 已登录账号并进入主工作区".loc,
                        "等待几秒后点击「重试」".loc
                    )
                }
                reason == "cli_missing_csrf" ||
                    lower.contains("cli_missing_csrf") ||
                    lower.contains("--csrf_token") -> {
                    resolvedReason = "cli_missing_csrf"
                    listOf(
                        "检测到电脑端手动启动了 agy，但未传入 --csrf_token 参数".loc,
                        "推荐改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1 由网关自动托管".loc,
                        "启动完成后点击下方「重试」即可连接".loc
                    )
                }
                else -> {
                    resolvedReason = "antigravity_not_running"
                    listOf(
                        "电脑端 mgy 网关在线，但尚未检测到运行中的 Antigravity".loc,
                        "请先在电脑上打开 Antigravity 并确认已登录进入主界面".loc,
                        "如使用无头模式，请确认电脑端 agy 守护进程正在运行".loc
                    )
                }
            }
            val allowLaunch = canLaunchUpstream && resolvedReason == "antigravity_not_running"
            return FriendlyErrorGuide(
                category = ErrorCategory.UPSTREAM_NOT_CONNECTED,
                severity = ErrorSeverity.WARNING,
                title = "电脑端 Antigravity 未就绪".loc,
                summary = "手机已连上电脑网关，但网关暂未连上电脑上的 Antigravity 服务。".loc,
                checks = checks,
                primaryAction = if (allowLaunch) ErrorSuggestedAction.LAUNCH_UPSTREAM else ErrorSuggestedAction.RETRY,
                secondaryAction = if (allowLaunch) ErrorSuggestedAction.RETRY else ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true,
                canLaunchUpstream = allowLaunch,
                launchTarget = launchTarget,
                upstreamReason = resolvedReason
            )
        }

        // 3. Relay gateway_offline / relay_capacity_full / generic 503
        if (code == "gateway_offline" || code == "relay_capacity_full" || statusCode == 503) {
            val isCapacity = code == "relay_capacity_full"
            return FriendlyErrorGuide(
                category = ErrorCategory.GATEWAY_OFFLINE,
                severity = ErrorSeverity.CRITICAL,
                title = if (isCapacity) "中继节点当前繁忙".loc else "电脑端 mgy 网关当前离线".loc,
                summary = if (isCapacity) {
                    "当前远程中继节点连接数已满，请稍候重试或切换连接节点。".loc
                } else {
                    "中继服务器未能联系到你电脑上运行的 mgy 网关进程。".loc
                },
                checks = if (isCapacity) {
                    listOf(
                        "稍等 10 秒后点击重试，客户端会自动尝试切换到空闲节点".loc,
                        "如果和电脑在同一 Wi-Fi，点击「智能重测端点」优先走局域网直连".loc
                    )
                } else {
                    listOf(
                        "检查电脑是否已休眠、关机或断网".loc,
                        "检查电脑上运行 mgy 的终端窗口是否被关掉了，重新执行 mgy 即可".loc,
                        "建议在电脑上配置 mgy service 后台常驻，避免误关终端断连".loc
                    )
                },
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 4. Context overflow
        if (code == "upstream_context_overflow" ||
            code == "context_overflow" ||
            lower.contains("context length") ||
            lower.contains("maximum context") ||
            lower.contains("context window") ||
            lower.contains("prompt is too long") ||
            lower.contains("token limit exceeded")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.CONTEXT_OVERFLOW,
                severity = ErrorSeverity.WARNING,
                title = "当前对话上下文已超出上限".loc,
                summary = "历史消息和工具输出累积过长，模型无法继续接收新内容。".loc,
                checks = listOf(
                    "在当前对话发送 /compact 压缩历史上下文后继续".loc,
                    "或者直接开启一个新会话继续任务，响应会更快更稳定".loc
                ),
                primaryAction = ErrorSuggestedAction.NEW_SESSION,
                secondaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 5. Attachment / image / slash command rejected (HTTP 400)
        if (code == "invalid_attachments" || code == "invalid_image" || code == "invalid_slash_command" ||
            (lower.contains("图片") && (lower.contains("损坏") || lower.contains("截断"))) ||
            (lower.contains("圖片") && (lower.contains("損壞") || lower.contains("截斷"))) ||
            (lower.contains("image") && (lower.contains("corrupt") || lower.contains("truncat"))) ||
            (lower.contains("画像") && lower.contains("破損")) ||
            (lower.contains("изображен") && (lower.contains("поврежд") || lower.contains("обрез") || lower.contains("усеч"))) ||
            (lower.contains("imagen") && (lower.contains("dañad") || lower.contains("corrupt") || lower.contains("truncad"))) ||
            (lower.contains("bild") && (lower.contains("beschädig") || lower.contains("defekt") || lower.contains("abgeschnitt"))) ||
            (lower.contains("image") && (lower.contains("endommag") || lower.contains("tronqu"))) ||
            (lower.contains("gambar") && (lower.contains("rusak") || lower.contains("terpotong"))) ||
            (lower.contains("รูปภาพ") && (lower.contains("เสียหาย") || lower.contains("ไม่สมบูรณ์"))) ||
            (lower.contains("immagine") && (lower.contains("danneggiat") || lower.contains("corrott") || lower.contains("troncat"))) ||
            (lower.contains("obraz") && (lower.contains("uszkodzon") || lower.contains("obcięt") || lower.contains("niekompletn"))) ||
            (lower.contains("الصورة") && (lower.contains("تالفة") || lower.contains("مبتورة") || lower.contains("غير مكتملة"))) ||
            (lower.contains("зображенн") && (lower.contains("пошкоджен") || lower.contains("обрізан") || lower.contains("неповн"))) ||
            (lower.contains("תמונה") && (lower.contains("פגומ") || lower.contains("קטוע") || lower.contains("לא שלמ"))) ||
            (lower.contains("imej") && (lower.contains("rosak") || lower.contains("terpotong") || lower.contains("tidak lengkap"))) ||
            lower.contains("invalid_attachments")
        ) {
            val summaryText = if (cleanRaw.isNotEmpty() && !cleanRaw.startsWith("HTTP ", ignoreCase = true)) {
                cleanRaw
            } else {
                "本条消息附带的图片、文件或斜杠命令未通过网关校验。".loc
            }
            return FriendlyErrorGuide(
                category = ErrorCategory.ATTACHMENT_INVALID,
                severity = ErrorSeverity.WARNING,
                title = "消息附件或格式未通过校验".loc,
                summary = summaryText,
                checks = listOf(
                    "移除刚添加的图片或文件后，先发一句纯文本验证".loc,
                    "如图片来自相册压缩或云端未下载完成，请重新选择原图再发".loc,
                    "若使用了 /斜杠命令，请确认命令名称拼写正确".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 6. E2EE protocol / version mismatch (HTTP 400 / 426)
        if (code == "invalid_inner_request" ||
            code == "e2ee_replay_required" ||
            code == "e2ee_replay_invalid_id" ||
            code == "e2ee_required" ||
            statusCode == 426
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.PROTOCOL_MISMATCH,
                severity = ErrorSeverity.WARNING,
                title = "客户端与网关版本不匹配".loc,
                summary = "两端加密传输协议或字段版本存在差异，导致请求被网关拒绝。".loc,
                checks = listOf(
                    "在电脑终端运行 mgy update 将网关升级至最新版本并重启".loc,
                    "确认手机端 Multigravity App 也已更新到最新版本".loc,
                    "如升级后仍报错，可尝试在设置中重新扫码配对".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 6.5. Gateway local parameter validation errors (HTTP 400) — must classify BEFORE upstream REQUEST_REJECTED
        if (code in gatewayValidationErrorCodeSet ||
            code == "gateway_validation" ||
            ((statusCode == 400 || statusCode == null) && isLegacyGatewayValidationMessage(lower, code))
        ) {
            val gwTitle = "请求参数未通过网关校验".loc
            val detail = extractGatewayValidationDetail(cleanRaw, code, gwTitle)
            return FriendlyErrorGuide(
                category = ErrorCategory.GATEWAY_VALIDATION,
                severity = ErrorSeverity.WARNING,
                title = gwTitle,
                summary = detail ?: "已连上电脑端 mgy 网关，但本次请求参数未通过网关本地校验（非 Antigravity 上游拒绝）。".loc,
                checks = listOf(
                    "该错误由电脑端 mgy 网关本地参数校验拦截，并非 Antigravity 服务端拒绝".loc,
                    "请检查当前操作的参数、名称或表单内容是否合法，或在电脑端运行 mgy update 升级网关后重试".loc,
                    "可展开下方技术详情查看网关返回的具体错误码与说明".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 7. Generic HTTP 400 / upstream invalid_argument / failed_precondition
        if (statusCode == 400 ||
            code == "upstream_invalid_argument" ||
            code == "upstream_failed_precondition" ||
            code == "invalid_cascade_id" ||
            lower.contains("invalid_argument") ||
            lower.contains("failed_precondition") ||
            lower.contains("bad request")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.REQUEST_REJECTED,
                severity = ErrorSeverity.WARNING,
                title = "当前请求被 Antigravity 拒绝".loc,
                summary = "手机已连上电脑网关，但本次请求参数或当前对话状态未通过上游校验。".loc,
                checks = listOf(
                    "先「新建对话」发送一句纯文字测试（原对话上下文可能异常或超限）".loc,
                    "检查是否切换了当前账号暂不支持的模型，可切回默认模型重试".loc,
                    "若新建会话即报错，请检查对应工作区目录是否被移动/删除，或运行 mgy update 升级网关".loc
                ),
                primaryAction = ErrorSuggestedAction.NEW_SESSION,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 7.5. Organization admin policy / marketplace disabled (HTTP 403) — classify before bare 403 -> AUTH_EXPIRED
        if (code == "marketplace_disabled" ||
            code == "marketplace_disabled_by_admin" ||
            code == "admin_policy_blocked" ||
            lower.contains("marketplace_disabled_by_admin") ||
            lower.contains("marketplace_disabled") ||
            lower.contains("admin_policy_blocked") ||
            lower.contains("组织管理员已禁用") ||
            lower.contains("組織管理員已停用") ||
            lower.contains("disabled by your organization administrator") ||
            lower.contains("組織の管理者によりマーケットプレイスが無効化") ||
            lower.contains("отключён администратором") ||
            lower.contains("отключен администратором") ||
            lower.contains("desactivado por el administrador") ||
            lower.contains("organisationsadministrator deaktiviert") ||
            lower.contains("désactivé par l'administrateur") ||
            lower.contains("dinonaktifkan oleh administrator") ||
            lower.contains("ปิดใช้งานโดยผู้ดูแลองค์กร") ||
            lower.contains("ถูกปิดโดยผู้ดูแลระบบ") ||
            lower.contains("disabilitato dall'amministratore") ||
            lower.contains("disattivato dall'amministratore") ||
            lower.contains("wyłączony przez administratora") ||
            lower.contains("wyłączone przez administratora") ||
            lower.contains("معطّل بواسطة المسؤول") ||
            lower.contains("معطل بواسطة المسؤول") ||
            lower.contains("أوقفه المسؤول") ||
            lower.contains("вимкнено адміністратором") ||
            lower.contains("מושבת על ידי מנהל המערכת") ||
            lower.contains("הושבת על ידי המנהל") ||
            lower.contains("dinyahdayakan oleh pentadbir")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.REQUEST_REJECTED,
                severity = ErrorSeverity.WARNING,
                title = "插件市场或功能已被组织策略禁用".loc,
                summary = "当前账号所属组织的管理员已限制访问此功能（并非手机配对凭证失效）。".loc,
                checks = listOf(
                    "如需启用，请联系您的 Google Workspace / 组织管理员调整插件市场策略".loc,
                    "其他对话与本地功能不受影响，可正常继续使用".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 7.6. File / directory access restricted (HTTP 403) — classify before bare 403 -> AUTH_EXPIRED
        if (code == "file_access_restricted" ||
            lower.contains("access to file is restricted") ||
            lower.contains("forbidden log path") ||
            (statusCode == 403 && (
                lower.contains("file_access_restricted") ||
                lower.contains("不在允许访问的目录") ||
                lower.contains("不在允許存取的目錄") ||
                lower.contains("path escapes allowlisted") ||
                lower.contains("доступ к файлу ограничен") ||
                lower.contains("вне разрешённ") ||
                lower.contains("вне разрешенн") ||
                lower.contains("acceso al archivo está restringido") ||
                lower.contains("fuera de los directorios permitidos") ||
                lower.contains("dateizugriff eingeschränkt") ||
                lower.contains("zugriff auf datei eingeschränkt") ||
                lower.contains("außerhalb der erlaubten verzeichnisse") ||
                lower.contains("accès au fichier restreint") ||
                lower.contains("hors des répertoires autorisés") ||
                lower.contains("akses file dibatasi") ||
                lower.contains("di luar direktori yang diizinkan") ||
                lower.contains("จำกัดการเข้าถึงไฟล์") ||
                lower.contains("จำกัดสิทธิ์การเข้าถึงไฟล์") ||
                lower.contains("อยู่นอกโฟลเดอร์ที่อนุญาต") ||
                lower.contains("accesso al file limitato") ||
                lower.contains("accesso al file ristretto") ||
                lower.contains("fuori dalle directory consentite") ||
                lower.contains("dostęp do pliku ograniczony") ||
                lower.contains("ograniczony dostęp do pliku") ||
                lower.contains("poza dozwolonymi katalogami") ||
                lower.contains("الوصول إلى الملف مقيد") ||
                lower.contains("الوصول إلى الملف مقيّد") ||
                lower.contains("خارج المجلدات المسموح بها") ||
                lower.contains("доступ до файлу обмежено") ||
                lower.contains("поза дозволеними каталогами") ||
                lower.contains("גישה לקובץ מוגבלת") ||
                lower.contains("מחוץ לתיקיות המורשות") ||
                lower.contains("akses fail dihadkan") ||
                lower.contains("akses fail terhad") ||
                lower.contains("di luar direktori yang dibenarkan")
            ))
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.FILE_ACCESS_RESTRICTED,
                severity = ErrorSeverity.WARNING,
                title = "文件访问受限".loc,
                summary = "电脑端网关基于安全目录限制拒绝访问该文件（并非设备配对失效）。".loc,
                checks = listOf(
                    "确认该文件位于当前项目工作区、用户主目录或临时目录内，且不属于敏感密钥/配置文件".loc,
                    "若电脑为 Windows 且文件路径含盘符（如 D:\\），请在电脑终端运行 mgy update 升级网关并重启".loc,
                    "如在环境变量中配置了 ALLOWED_WORKSPACE_ROOTS，请确认目标目录已加入白名单".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 7.7. Cloudflare Access Service Token rejected / redirected (HTTP 302 / 403 / edge 401) — classify before AUTH_EXPIRED
        if (code == "cf_access_rejected" ||
            lower.contains("cf_access_rejected") ||
            lower.contains("cloudflareaccess.com") ||
            lower.contains("/cdn-cgi/access/") ||
            lower.contains("cloudflare access")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.CF_ACCESS_REJECTED,
                severity = ErrorSeverity.CRITICAL,
                title = "Cloudflare Access 鉴权未通过".loc,
                summary = "自定义域名已启用 Cloudflare Access 保护，本次请求被边缘层拦截（非 Multigravity 设备配对失效）。".loc,
                checks = listOf(
                    "前往「设置 → 网络 → 自定义 → Cloudflare Access」核对或更新 CF-Access-Client-Id 与 Client-Secret".loc,
                    "确认 Cloudflare Zero Trust 的 Access Policy 已放行该 Service Token（失效或策略拒绝可能表现为相同报错）".loc,
                    "若与电脑在同一局域网，可先切回局域网直连或点击重试".loc
                ),
                primaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 8. Auth / permission expired (401 / 403)
        if (statusCode == 401 || statusCode == 403 ||
            code == "upstream_auth_expired" ||
            code == "e2ee_decrypt_failed" ||
            code == "e2ee_open_decrypt_failed" ||
            code == "unknown_e2ee_device" ||
            code == "invalid_auth" ||
            lower.contains("unauthorized") ||
            lower.contains("unauthenticated") ||
            lower.contains("invalid_grant")
        ) {
            val isUpstreamAuth = code == "upstream_auth_expired" || lower.contains("invalid_grant") || lower.contains("unauthenticated")
            return FriendlyErrorGuide(
                category = ErrorCategory.AUTH_EXPIRED,
                severity = ErrorSeverity.CRITICAL,
                title = if (isUpstreamAuth) "电脑端 Antigravity 登录状态已失效".loc else "设备连接凭证已失效".loc,
                summary = if (isUpstreamAuth) {
                    "电脑端 Antigravity 账号授权已过期，上游模型接口拒绝访问。".loc
                } else {
                    "当前手机的配对凭证已被撤销，或与电脑端加密密钥不一致。".loc
                },
                checks = if (isUpstreamAuth) {
                    listOf(
                        "请在电脑上打开 Antigravity 重新登录或刷新账号授权".loc,
                        "确认电脑系统时间准确，随后返回手机点击重试".loc
                    )
                } else {
                    listOf(
                        "检查是否在电脑端移除了当前设备，或重置过网关配置".loc,
                        "在电脑终端运行 mgy pair 生成新二维码，并在设置中重新扫码配对".loc,
                        "确认手机与电脑的系统时间误差不超过 5 分钟".loc
                    )
                },
                primaryAction = if (isUpstreamAuth) ErrorSuggestedAction.RETRY else ErrorSuggestedAction.OPEN_SETTINGS,
                secondaryAction = if (isUpstreamAuth) ErrorSuggestedAction.OPEN_SETTINGS else ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 8b. File not found (404 [file_not_found] / [hub_file_not_found_nodes])
        if (code == "file_not_found" ||
            code == "hub_file_not_found_nodes" ||
            (statusCode == 404 && (
                lower.contains("file_not_found") ||
                lower.contains("hub_file_not_found_nodes") ||
                lower.contains("file not found") ||
                lower.contains("找不到该文件") ||
                lower.contains("找不到該檔案") ||
                lower.contains("文件不存在") ||
                lower.contains("檔案不存在")
            ))
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.FILE_NOT_FOUND,
                severity = ErrorSeverity.WARNING,
                title = "未找到目标文件".loc,
                summary = "目标文件在电脑端不存在，可能已被移动、清理，或属于其他会话/离线设备。".loc,
                checks = listOf(
                    "确认该文件在电脑原路径下仍然存在，未被删除、重命名或清理".loc,
                    "若跨会话或多设备 Hub 访问其他电脑上的文件，请确认目标设备在线并运行 mgy update 升级网关".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 9. Not found (404)
        if (statusCode == 404 || code == "upstream_not_found" || code == "unknown_host" || lower.contains("trajectory has been deleted")) {
            return FriendlyErrorGuide(
                category = ErrorCategory.NOT_FOUND,
                severity = ErrorSeverity.WARNING,
                title = "未找到目标会话或接口".loc,
                summary = "该对话可能已在电脑端被删除，或电脑端网关版本较旧暂不支持此接口。".loc,
                checks = listOf(
                    "返回会话列表下拉刷新，确认该对话是否仍存在".loc,
                    "若使用新功能时报错，请在电脑运行 mgy update 升级网关".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.NEW_SESSION,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 10. Payload too large (413)
        val mentions64MB = lower.contains("64mb") ||
            lower.contains("64 mb") ||
            lower.contains("64 mo") ||
            lower.contains("64mo") ||
            lower.contains("64 мб") ||
            lower.contains("64мб") ||
            lower.contains("64-mb")
        val mentionsRelay = lower.contains("relay") ||
            lower.contains("relais") ||
            lower.contains("中继") ||
            lower.contains("中繼") ||
            lower.contains("リレー") ||
            lower.contains("röle") ||
            lower.contains("aktarım") ||
            lower.contains("chuyển tiếp") ||
            lower.contains("릴레이") ||
            lower.contains("ретранслятор") ||
            lower.contains("ретрансляц") ||
            lower.contains("реле") ||
            lower.contains("лимит релея") ||
            lower.contains("relé") ||
            lower.contains("retransmis") ||
            lower.contains("รีเลย์") ||
            lower.contains("przekaźnik") ||
            lower.contains("الترحيل") ||
            lower.contains("المُرحّل") ||
            lower.contains("ретранслятор") ||
            lower.contains("ממסר") ||
            lower.contains("geganti")
        val isRelay64Limit = code == "relay_response_too_large" ||
            lower.contains("relay_response_too_large") ||
            (mentions64MB && mentionsRelay)
        if (isRelay64Limit) {
            return FriendlyErrorGuide(
                category = ErrorCategory.PAYLOAD_TOO_LARGE,
                severity = ErrorSeverity.WARNING,
                title = "文件超过中继 64MB 限制".loc,
                summary = "Multigravity 的免费中继节点带宽资源有限，由全体用户共同使用。为了避免大视频或大压缩包把中继通道打满、拖慢其他用户的消息响应，中继单文件上限设为 64 MB，感谢理解。".loc,
                checks = listOf(
                    "免费中继带宽由大家共享，超 64MB 文件请走局域网直连".loc,
                    "外出需频繁传大文件时，可通过 Tailscale / ZeroTier 等方式直连电脑网关".loc,
                    "也可直接在电脑端本地查看该文件，或让 Agent 压缩后再下载".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        if (statusCode == 413 ||
            code == "payload_too_large" ||
            code == "preview_limit_exceeded" ||
            code == "download_limit_exceeded" ||
            lower.contains("too large")
        ) {
            val customSummary: String? = if (code == "preview_limit_exceeded" || code == "download_limit_exceeded") {
                val parsed = if (cleanRaw.startsWith("{")) {
                    runCatching {
                        Json.parseToJsonElement(cleanRaw).jsonObject["message"]?.jsonPrimitive?.contentOrNull?.trim()
                    }.getOrNull()
                } else {
                    null
                }
                when {
                    !parsed.isNullOrBlank() -> parsed
                    cleanRaw.isNotBlank() && !cleanRaw.equals(code, ignoreCase = true) -> cleanRaw
                    else -> null
                }
            } else {
                null
            }
            return FriendlyErrorGuide(
                category = ErrorCategory.PAYLOAD_TOO_LARGE,
                severity = ErrorSeverity.WARNING,
                title = "文件或请求体积超出上限".loc,
                summary = customSummary ?: "远程加密中继单次传输上限 64MB，局域网直连最高支持 200MB。".loc,
                checks = if (customSummary != null) {
                    emptyList()
                } else {
                    listOf(
                        "请压缩文件、分批发送，或减少单条消息携带的图片数量".loc,
                        "如在电脑同一 Wi-Fi 下，切换为局域网直连后再传输大文件".loc
                    )
                },
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 10b. Personal Gemini API Key error (Antigravity 2.39.0)
        if (code == "gemini_api_key_error" ||
            lower.contains("api_key_invalid") ||
            lower.contains("api key not valid") ||
            lower.contains("invalid api key") ||
            lower.contains("generativelanguage.googleapis.com")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.API_KEY_ERROR,
                severity = ErrorSeverity.CRITICAL,
                title = "Gemini API 密钥请求失败".loc,
                summary = rawMessage.ifBlank { "个人 Gemini API Key 调用失败，请检查密钥有效性与计费配额。".loc },
                checks = listOf(
                    "前往 Antigravity 桌面端设置检查或重新填写个人密钥".loc,
                    "确认对应 Google AI Studio 项目的计费与配额状态正常".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 10c. Rolling 5-hour usage limit (Antigravity 2.39.0)
        if (code == "upstream_five_hour_limit" ||
            lower.contains("5-hour") ||
            lower.contains("5 hour") ||
            lower.contains("five-hour")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.ROLLING_LIMIT_5H,
                severity = ErrorSeverity.WARNING,
                title = "已达 5 小时滚动使用上限".loc,
                summary = "当前模型组已触及 5 小时滚动额度上限，等待窗口重置或切换其他可用模型即可继续。".loc,
                checks = listOf(
                    "前往额度面板查看 5 小时窗口重置倒计时".loc,
                    "临时切换其他模型分组或启用个人 Gemini API Key".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 10d. Daily voice dictation limit (Antigravity 2.40.0)
        if (lower.contains("daily voice dictation limit") ||
            lower.contains("voice dictation limit") ||
            lower.contains("dictation limit reached")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.RATE_LIMITED,
                severity = ErrorSeverity.WARNING,
                title = "今日语音听写额度已达上限".loc,
                summary = "当前账号今日的语音听写配额已用完，明天会自动重置。".loc,
                checks = listOf(
                    "可先改用系统键盘语音听写或文字输入继续对话".loc,
                    "等待次日额度自动重置后再试".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                secondaryAction = null,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 10e. E2EE decrypt failure temporary protection (HTTP 429 e2ee_decrypt_rate_limited)
        // Must run BEFORE generic HTTP 429 model rate-limit branch so users never mistake it for model quota exhaustion.
        if (code == "e2ee_decrypt_rate_limited" ||
            lower.contains("e2ee_decrypt_rate_limited")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.RATE_LIMITED,
                severity = ErrorSeverity.WARNING,
                title = "端到端加密触发临时保护".loc,
                summary = "电脑端网关在 1 分钟内收到过多无法解密的加密请求，已临时暂停该链路约 60 秒（非模型额度受限）。".loc,
                checks = listOf(
                    "先暂停手动重试，等待约 60 秒冷却窗口自动解除后再试".loc,
                    "检查电脑端是否重置过网关配置、移除了当前设备，或存在旧密钥未同步".loc,
                    "若冷却后仍持续报错，请在电脑终端运行 mgy pair 生成新二维码并重新扫码配对".loc
                ),
                primaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 11. Rate limited / tunnel busy (429)
        if (statusCode == 429 ||
            code == "upstream_rate_limited" ||
            code == "tunnel_busy" ||
            code == "tunnel_ip_busy" ||
            code == "tunnel_rate_limited" ||
            code == "tunnel_quota_exceeded" ||
            code == "e2ee_rpc_busy" ||
            code == "ws_handshake_busy" ||
            lower.contains("resource has been exhausted") ||
            lower.contains("rate limit") ||
            lower.contains("quota exceeded")
        ) {
            if (code == "tunnel_quota_exceeded") {
                return FriendlyErrorGuide(
                    category = ErrorCategory.RATE_LIMITED,
                    severity = ErrorSeverity.WARNING,
                    title = "公网中继 24 小时流量已达上限".loc,
                    summary = "当前隧道或所在出口 IP 在过去 24 小时内通过免费公网中继传输的数据已触及防滥用硬顶，系统已临时限流保护节点。".loc,
                    checks = listOf(
                        "手机与电脑连入同一局域网 Wi-Fi 直连，完全不走公网中继流量".loc,
                        "等待滚动 24 小时窗口自动释放后重试，或参考文档部署自建中继".loc
                    ),
                    primaryAction = ErrorSuggestedAction.DISMISS,
                    secondaryAction = null,
                    technicalDetail = techDetail,
                    showsLinkDiagnostics = true
                )
            }
            val isTunnelBusy = code == "tunnel_busy" ||
                code == "tunnel_ip_busy" ||
                code == "tunnel_rate_limited" ||
                code == "e2ee_rpc_busy" ||
                code == "ws_handshake_busy"
            return FriendlyErrorGuide(
                category = ErrorCategory.RATE_LIMITED,
                severity = ErrorSeverity.WARNING,
                title = if (isTunnelBusy) "中继通道并发已满".loc else "请求过于频繁或模型额度受限".loc,
                summary = if (isTunnelBusy) {
                    "当前中继链路瞬时并发请求过多，请稍后再试。".loc
                } else {
                    "当前模型的调用频率或配额已触及限制。".loc
                },
                checks = if (isTunnelBusy) {
                    listOf("等待 3~5 秒后点击重试即可恢复".loc)
                } else {
                    listOf(
                        "稍等片刻后重新发送".loc,
                        "在聊天页切换其他可用模型，或前往额度面板检查当前账号余量".loc
                    )
                },
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = false
            )
        }

        // 11.5. Upstream model stream idle timeout / upstream model API network errors
        // Must run BEFORE generic HTTP 5xx GATEWAY_TIMEOUT and local TLS / NETWORK_UNAVAILABLE
        // so Antigravity <-> cloud model stream failures never blame local port 58900 / LAN reachability.
        if (hasUpstreamStreamTimeoutSignal(lower, statusCode, code)) {
            return upstreamStreamTimeoutGuide(techDetail)
        }
        if (hasUpstreamModelNetworkSignal(lower, statusCode, code)) {
            return upstreamModelNetworkGuide(techDetail)
        }

        // 12. Gateway timeout / bad gateway (500 / 502 / 504 / 52x)
        if ((statusCode != null && (statusCode == 500 || statusCode == 502 || statusCode == 504 || statusCode in 520..524)) ||
            code == "gateway_unreachable" || code == "upstream_proxy_error"
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.GATEWAY_TIMEOUT,
                severity = ErrorSeverity.WARNING,
                title = "网关响应超时或链路波动".loc,
                summary = "请求已发出，但电脑端网关或 Antigravity 未能在限定时间内返回正常响应。".loc,
                checks = listOf(
                    "先点击「重试」，网络瞬断或节点切换通常可立即恢复".loc,
                    "检查电脑上 Antigravity 是否处于卡死、更新重启或高负载状态".loc,
                    "可使用下方「一键链路自检」快速定位具体中断环节".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        // 13. TLS/SSL & local network errors
        val isCredentialStoreContext = lower.contains("cockpit tools") ||
            lower.contains("keychain") ||
            lower.contains("登入憑證") ||
            lower.contains("系統憑證庫") ||
            lower.contains("憑證庫") ||
            lower.contains("憑證管理員") ||
            lower.contains("憑證管理器") ||
            lower.contains("хранилище учетных данных") ||
            lower.contains("хранилище учётных данных") ||
            lower.contains("almacén de credenciales") ||
            lower.contains("anmeldeinformationsverwaltung") ||
            lower.contains("schlüsselbund") ||
            lower.contains("trousseau") ||
            lower.contains("gestionnaire d'identifiants") ||
            lower.contains("penyimpanan kredensial") ||
            lower.contains("ที่เก็บข้อมูลประจำตัว") ||
            lower.contains("archivio credenziali") ||
            lower.contains("portachiavi") ||
            lower.contains("magazyn poświadczeń") ||
            lower.contains("pęk kluczy") ||
            lower.contains("مخزن بيانات الاعتماد") ||
            lower.contains("سلسلة المفاتيح") ||
            lower.contains("сховище облікових даних") ||
            lower.contains("в'язка ключів") ||
            lower.contains("מאגר אישורים") ||
            lower.contains("צרור מפתחות") ||
            lower.contains("storan kelayakan") ||
            lower.contains("rantai kunci")
        if (lower.contains("ssl") ||
            lower.contains("tls") ||
            lower.contains("certificate") ||
            lower.contains("handshake") ||
            lower.contains("握手失败") ||
            lower.contains("交握失敗") ||
            lower.contains("ハンドシェイク") ||
            lower.contains("el sıkışma") ||
            lower.contains("bắt tay") ||
            lower.contains("핸드셰이크") ||
            lower.contains("рукопожати") ||
            lower.contains("protocolo de conexión segura") ||
            lower.contains("négociation tls") ||
            lower.contains("négociation ssl") ||
            lower.contains("jabat tangan") ||
            lower.contains("จับมือ tls") ||
            lower.contains("handshake tls") ||
            lower.contains("negoziazione tls") ||
            lower.contains("uzgadnianie tls") ||
            lower.contains("مصافحة tls") ||
            lower.contains("مصافحة ssl") ||
            lower.contains("рукостискання tls") ||
            lower.contains("рукостискання ssl") ||
            lower.contains("לחיצת יד tls") ||
            lower.contains("לחיצת יד ssl") ||
            lower.contains("jabat tangan tls") ||
            lower.contains("jabat tangan ssl") ||
            lower.contains("证书") ||
            (lower.contains("憑證") && !isCredentialStoreContext) ||
            lower.contains("証明書") ||
            lower.contains("sertifika") ||
            lower.contains("chứng chỉ") ||
            lower.contains("인증서") ||
            lower.contains("certificado") ||
            lower.contains("сертификат") ||
            lower.contains("zertifikat") ||
            lower.contains("certificat") ||
            lower.contains("sertifikat") ||
            lower.contains("ใบรับรอง") ||
            lower.contains("certificato") ||
            lower.contains("certyfikat") ||
            lower.contains("شهادة") ||
            lower.contains("сертифікат") ||
            lower.contains("אישור אבטחה") ||
            lower.contains("תעודת אבטחה") ||
            lower.contains("sijil")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.NETWORK_UNAVAILABLE,
                severity = ErrorSeverity.CRITICAL,
                title = "安全连接（TLS/SSL）握手失败".loc,
                summary = "客户端与目标服务器未能建立安全连接，可能是协议填错或代理证书干扰。".loc,
                checks = listOf(
                    "局域网直连默认使用 http://，请检查手动填写的地址是否误填了 https://".loc,
                    "若使用自建 HTTPS 端点，请检查 TLS 证书是否有效且未过期".loc,
                    "检查手机端代理/VPN 是否对局域网地址进行了错误劫持".loc
                ),
                primaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                secondaryAction = ErrorSuggestedAction.RETRY,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        if (!lower.contains("cockpit tools") && (
            lower.contains("timeout") ||
            lower.contains("timed out") ||
            lower.contains("failed to connect") ||
            lower.contains("unable to resolve host") ||
            lower.contains("unknownhostexception") ||
            lower.contains("connectexception") ||
            lower.contains("socketexception") ||
            lower.contains("eofexception") ||
            lower.contains("connection refused") ||
            lower.contains("connection reset") ||
            lower.contains("stream was reset") ||
            lower.contains("streamresetexception") ||
            lower.contains("unexpected end of stream") ||
            lower.contains("protocol_error") ||
            (lower.contains("internal_error") && (lower.contains("stream") || lower.contains("reset") || lower.contains("e2ee"))) ||
            lower.contains("no route to host") ||
            lower.contains("network is unreachable") ||
            lower.contains("network connection interrupted") ||
            lower.contains("cannot reach the gateway") ||
            lower.contains("网络连接失败") ||
            lower.contains("網路連線失敗") ||
            lower.contains("无法连接") ||
            lower.contains("無法連線") ||
            lower.contains("超时") ||
            lower.contains("逾時") ||
            lower.contains("離線") ||
            lower.contains("タイムアウト") ||
            lower.contains("オフライン") ||
            lower.contains("接続に失敗") ||
            lower.contains("接続できません") ||
            lower.contains("ネットワーク接続が中断") ||
            lower.contains("zaman aşımı") ||
            lower.contains("zaman aşımına") ||
            lower.contains("çevrimdışı") ||
            lower.contains("bağlanılamadı") ||
            lower.contains("ağ bağlantısı kesildi") ||
            lower.contains("hết thời gian") ||
            lower.contains("quá thời gian") ||
            lower.contains("ngoại tuyến") ||
            lower.contains("không thể kết nối") ||
            lower.contains("kết nối mạng") ||
            lower.contains("시간 초과") ||
            lower.contains("시간이 초과") ||
            lower.contains("오프라인") ||
            lower.contains("연결할 수 없") ||
            lower.contains("연결 실패") ||
            lower.contains("네트워크 연결") ||
            lower.contains("tempo esgotado") ||
            lower.contains("tempo limite") ||
            lower.contains("sem conexão") ||
            lower.contains("não foi possível conectar") ||
            lower.contains("falha na conexão") ||
            lower.contains("conexão de rede interrompida") ||
            lower.contains("тайм-аут") ||
            lower.contains("таймаут") ||
            lower.contains("истекло время ожидания") ||
            lower.contains("время ожидания истекло") ||
            lower.contains("не в сети") ||
            lower.contains("нет сети") ||
            lower.contains("ошибка сети") ||
            lower.contains("не удалось подключиться") ||
            lower.contains("нет подключения") ||
            lower.contains("нет интернет") ||
            lower.contains("сетевое соединение прервано") ||
            lower.contains("tiempo de espera") ||
            lower.contains("tiempo agotado") ||
            lower.contains("sin conexión") ||
            lower.contains("sin red") ||
            lower.contains("sin internet") ||
            lower.contains("error de red") ||
            lower.contains("no se puede conectar") ||
            lower.contains("no se pudo conectar") ||
            lower.contains("conexión de red interrumpida") ||
            lower.contains("zeitüberschreitung") ||
            lower.contains("kein netzwerk") ||
            lower.contains("netzwerkfehler") ||
            lower.contains("keine verbindung") ||
            lower.contains("keine internetverbindung") ||
            lower.contains("verbindung fehlgeschlagen") ||
            lower.contains("nicht erreichbar") ||
            lower.contains("netzwerkverbindung unterbrochen") ||
            lower.contains("délai dépassé") ||
            lower.contains("délai expiré") ||
            lower.contains("hors ligne") ||
            lower.contains("pas de réseau") ||
            lower.contains("erreur réseau") ||
            lower.contains("impossible de se connecter") ||
            lower.contains("connexion réseau interrompue") ||
            lower.contains("connexion interrompue") ||
            lower.contains("waktu habis") ||
            lower.contains("waktu tunggu habis") ||
            lower.contains("batas waktu") ||
            lower.contains("tidak ada koneksi") ||
            lower.contains("tidak ada internet") ||
            lower.contains("gagal terhubung") ||
            lower.contains("koneksi terputus") ||
            lower.contains("koneksi jaringan terputus") ||
            lower.contains("kesalahan jaringan") ||
            lower.contains("หมดเวลา") ||
            lower.contains("ออฟไลน์") ||
            lower.contains("ไม่สามารถเชื่อมต่อ") ||
            lower.contains("การเชื่อมต่อขัดข้อง") ||
            lower.contains("เครือข่ายขาดหาย") ||
            lower.contains("tempo scaduto") ||
            lower.contains("connessione scaduta") ||
            lower.contains("o scaduta") ||
            lower.contains("connessione di rete interrotta") ||
            lower.contains("connessione interrotta") ||
            lower.contains("errore di rete") ||
            lower.contains("impossibile connettersi") ||
            lower.contains("nessuna connessione") ||
            lower.contains("przekroczono limit czasu") ||
            lower.contains("przekroczono czas") ||
            lower.contains("przekroczył czas") ||
            lower.contains("upłynął limit czasu") ||
            lower.contains("połączenie sieciowe przerwane") ||
            lower.contains("połączenie przerwane") ||
            lower.contains("błąd sieci") ||
            lower.contains("nie można połączyć") ||
            lower.contains("brak połączenia") ||
            lower.contains("انتهت مهلة") ||
            lower.contains("انقطع اتصال الشبكة") ||
            lower.contains("انقطاع الاتصال") ||
            lower.contains("خطأ في الشبكة") ||
            lower.contains("تعذّر الاتصال") ||
            lower.contains("تعذر الاتصال") ||
            lower.contains("لا يوجد اتصال") ||
            lower.contains("перевищено час очікування") ||
            lower.contains("час очікування вичерпано") ||
            lower.contains("помилка мережі") ||
            lower.contains("не вдалося підключитися") ||
            lower.contains("немає з'єднання") ||
            lower.contains("з'єднання перервано") ||
            lower.contains("פסק זמן") ||
            lower.contains("פג הזמן הקצוב") ||
            lower.contains("חיבור הרשת נקטע") ||
            lower.contains("שגיאת רשת") ||
            lower.contains("לא ניתן להתחבר") ||
            lower.contains("אין חיבור") ||
            lower.contains("החיבור נותק") ||
            lower.contains("tamat masa") ||
            lower.contains("ralat rangkaian") ||
            lower.contains("tidak dapat menyambung") ||
            lower.contains("tiada sambungan") ||
            lower.contains("sambungan terputus") ||
            lower.contains("sambungan rangkaian terputus") ||
            lower.contains("offline")
        )) {
            return FriendlyErrorGuide(
                category = ErrorCategory.NETWORK_UNAVAILABLE,
                severity = ErrorSeverity.CRITICAL,
                title = "网络连接中断或超时".loc,
                summary = "手机当前未能连通目标网关，可能是本地网络切换、代理规则或电脑端不可达。".loc,
                checks = listOf(
                    "确认手机网络正常；如使用局域网 IP 连接，需确保与电脑在同一 Wi-Fi".loc,
                    "检查手机或电脑的 VPN / 代理是否拦截了局域网或中继域名".loc,
                    "点击下方「一键链路自检」查看断在哪一跳".loc
                ),
                primaryAction = ErrorSuggestedAction.RETRY,
                secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
                technicalDetail = techDetail,
                showsLinkDiagnostics = true
            )
        }

        return FriendlyErrorGuide(
            category = ErrorCategory.GENERIC,
            severity = ErrorSeverity.WARNING,
            title = "操作未能完成".loc,
            summary = cleanRaw.ifBlank { "发生了未知异常，请稍后重试。".loc },
            checks = listOf(
                "先点击重试确认是否为偶发波动".loc,
                "如问题持续出现，可展开下方技术详情并复制反馈".loc
            ),
            primaryAction = ErrorSuggestedAction.RETRY,
            secondaryAction = ErrorSuggestedAction.OPEN_SETTINGS,
            technicalDetail = techDetail,
            showsLinkDiagnostics = statusCode != null
        )
    }

    fun diagnoseChatBubbleError(errorKind: String?, content: String): FriendlyErrorGuide? {
        val kind = errorKind.orEmpty().trim().lowercase()
        val lower = content.lowercase()
        val tech = sanitizeSnippet(content)

        if (kind == "rate_limited" ||
            lower.contains("429") ||
            lower.contains("resource has been exhausted") ||
            lower.contains("resource_exhausted") ||
            lower.contains("rate limit") ||
            lower.contains("quota exceeded")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.RATE_LIMITED,
                severity = ErrorSeverity.WARNING,
                title = "模型触发限流或配额不足".loc,
                summary = "当前模型调用频率受限或额度已耗尽。".loc,
                checks = listOf(
                    "稍等片刻后重试，或切换其他可用模型继续".loc,
                    "可在配额面板查看当前账号剩余额度与重置时间".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = tech,
                showsLinkDiagnostics = false
            )
        }

        if (kind == "auth_expired" ||
            lower.contains("unauthenticated") ||
            lower.contains("invalid_grant") ||
            lower.contains("token expired") ||
            lower.contains("401 unauthorized") ||
            lower.contains("http 401")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.AUTH_EXPIRED,
                severity = ErrorSeverity.CRITICAL,
                title = "电脑端模型账号授权已失效".loc,
                summary = "上游模型返回未认证错误，需要在电脑端刷新登录状态。".loc,
                checks = listOf(
                    "在电脑上打开 Antigravity 检查账号登录状态或重新登录".loc,
                    "确认电脑网络代理可正常访问上游服务后重试".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = tech,
                showsLinkDiagnostics = false
            )
        }

        if (kind == "invalid_request" ||
            lower.contains("http 400") ||
            lower.contains("status 400") ||
            lower.contains("400 bad request") ||
            lower.contains("invalid_argument") ||
            lower.contains("failed_precondition") ||
            lower.contains("thought_signature") ||
            lower.contains("unsupported model")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.REQUEST_REJECTED,
                severity = ErrorSeverity.WARNING,
                title = "上游模型拒绝了本次请求（HTTP 400）".loc,
                summary = "常见于中途切换了不兼容模型、对话历史包含异常工具块/图片或上下文损坏。".loc,
                checks = listOf(
                    "建议「开启新会话」继续，或撤销上一条消息后重试".loc,
                    "若刚切换过模型，请切回原模型或默认模型再试".loc,
                    "若刚发送过图片/附件，请去掉后发纯文字测试".loc
                ),
                primaryAction = ErrorSuggestedAction.NEW_SESSION,
                technicalDetail = tech,
                showsLinkDiagnostics = false
            )
        }

        if (kind == "upstream_overloaded" ||
            lower.contains("529") ||
            lower.contains("overloaded") ||
            lower.contains("service unavailable") ||
            lower.contains("http 503") ||
            lower.contains("http 502") ||
            lower.contains("http 500")
        ) {
            return FriendlyErrorGuide(
                category = ErrorCategory.UPSTREAM_OVERLOADED,
                severity = ErrorSeverity.WARNING,
                title = "上游模型服务暂时拥堵或异常".loc,
                summary = "云端模型接口当前繁忙，并非手机端配置问题。".loc,
                checks = listOf(
                    "稍等 10~30 秒后重新发送即可".loc,
                    "如果持续报错，可临时切换到其他模型继续工作".loc
                ),
                primaryAction = ErrorSuggestedAction.DISMISS,
                technicalDetail = tech,
                showsLinkDiagnostics = false
            )
        }

        if (kind == "upstream_stream_timeout" ||
            lower.contains("stream idle timeout") ||
            lower.contains("context deadline exceeded")
        ) {
            return upstreamStreamTimeoutGuide(tech)
        }

        if (kind == "network_error" ||
            kind == "upstream_model_network" ||
            lower.contains("connection refused") ||
            lower.contains("dial tcp") ||
            lower.contains("tls handshake timeout") ||
            lower.contains("connection reset") ||
            lower.contains(": eof") ||
            lower.endsWith(" eof") ||
            lower.contains("unexpected eof") ||
            lower.contains("no such host") ||
            lower.contains("network error")
        ) {
            return upstreamModelNetworkGuide(tech)
        }

        return null
    }

    /**
     * Diagnoses an error displayed in chat banners, troubleshoot sheets, or empty-chat error views.
     * When [isTrajectoryError] is true (or [errorKind] is provided), prefers [diagnoseChatBubbleError]
     * so upstream model execution errors never masquerade as local phone-to-gateway transport failures,
     * while preserving platform version metadata in [FriendlyErrorGuide.technicalDetail].
     */
    fun diagnoseChatError(
        rawError: String,
        isTrajectoryError: Boolean = false,
        errorKind: String? = null,
        action: String? = null
    ): FriendlyErrorGuide {
        val trimmed = rawError.trim()
        val normalizedKind = errorKind?.trim()?.lowercase(Locale.ROOT).orEmpty()
        if (isTrajectoryError || normalizedKind.isNotEmpty()) {
            val bubbleGuide = diagnoseChatBubbleError(normalizedKind.ifEmpty { null }, trimmed)
            if (bubbleGuide != null) {
                val detail = buildTechnicalDetail(
                    statusCode = extractHttpStatusCode(trimmed),
                    code = normalizedKind,
                    action = action,
                    raw = sanitizeSnippet(trimmed)
                )
                return bubbleGuide.copy(technicalDetail = detail)
            }
        }
        return diagnose(message = trimmed, action = action)
    }

    private fun isUpstreamModelApiError(lower: String): Boolean =
        lower.contains("api error (attempt") ||
            lower.contains("api error:") ||
            lower.contains("api error：") ||
            lower.contains("streamgeneratecontent") ||
            lower.contains("cloudcode-pa.googleapis.com") ||
            lower.contains("oauth2.googleapis.com") ||
            lower.contains("generativelanguage.googleapis.com")

    private fun hasUpstreamStreamTimeoutSignal(lower: String, statusCode: Int?, code: String): Boolean {
        if (code == "upstream_stream_timeout") return true
        if (code == "gateway_unreachable" || code == "upstream_proxy_error") return false
        if (lower.contains("stream idle timeout")) return true
        if (lower.contains("上游模型流式响应超时")) return true
        if (isUpstreamModelApiError(lower) &&
            (lower.contains("context deadline exceeded") ||
                lower.contains("deadline exceeded") ||
                lower.contains("stream idle") ||
                lower.contains("stream timeout"))
        ) {
            return true
        }
        if (statusCode == null && code.isEmpty() &&
            lower.contains("request failed:") &&
            lower.contains("context deadline exceeded")
        ) {
            return true
        }
        return false
    }

    private fun hasUpstreamModelNetworkSignal(lower: String, statusCode: Int?, code: String): Boolean {
        if (code == "upstream_model_network") return true
        if (code == "gateway_unreachable" || code == "upstream_proxy_error") return false
        if (lower.contains("电脑端访问模型网络异常")) return true
        if (!isUpstreamModelApiError(lower)) return false
        return lower.contains("timeout") ||
            lower.contains("timed out") ||
            lower.contains("connection refused") ||
            lower.contains("dial tcp") ||
            lower.contains("tls handshake") ||
            lower.contains("connection reset") ||
            lower.contains(": eof") ||
            lower.endsWith(" eof") ||
            lower.contains("unexpected eof") ||
            lower.contains("no such host") ||
            lower.contains("network error") ||
            lower.contains("broken pipe")
    }

    private fun upstreamStreamTimeoutGuide(techDetail: String): FriendlyErrorGuide = FriendlyErrorGuide(
        category = ErrorCategory.UPSTREAM_STREAM_TIMEOUT,
        severity = ErrorSeverity.WARNING,
        title = "上游模型流式响应超时".loc,
        summary = "设备与电脑端网关连接正常，但电脑端 Antigravity 等待云端模型流式输出超时。".loc,
        checks = listOf(
            "检查电脑端网络与代理设置（使用代理时建议开启 TUN 模式或切换更稳定节点后重试）".loc,
            "若当前对话较长或推理档位较高，建议发送 /compact、拆小上下文、降低推理档位或开启新会话".loc,
            "确认电脑未进入休眠或网络切换状态".loc
        ),
        primaryAction = ErrorSuggestedAction.RETRY,
        secondaryAction = ErrorSuggestedAction.NEW_SESSION,
        technicalDetail = techDetail,
        showsLinkDiagnostics = false
    )

    private fun upstreamModelNetworkGuide(techDetail: String): FriendlyErrorGuide = FriendlyErrorGuide(
        category = ErrorCategory.UPSTREAM_MODEL_NETWORK,
        severity = ErrorSeverity.WARNING,
        title = "电脑端访问模型网络异常".loc,
        summary = "电脑上的 Antigravity 连接云端模型接口超时或被中断。".loc,
        checks = listOf(
            "检查电脑端网络与代理节点是否可用（如切换节点后重试）".loc,
            "确认电脑未进入休眠或网络切换状态".loc
        ),
        primaryAction = ErrorSuggestedAction.RETRY,
        secondaryAction = ErrorSuggestedAction.DISMISS,
        technicalDetail = techDetail,
        showsLinkDiagnostics = false
    )

    fun formatReport(guide: FriendlyErrorGuide, hops: List<DiagnosticHopResult>): String {
        val sb = StringBuilder()
        sb.appendLine("Help me diagnose and fix this Multigravity issue on my computer (Multigravity connects my phone/browser to the local `mgy` gateway and Antigravity).")
        sb.appendLine("Start with read-only checks, explain the likely root cause, and ask before running any destructive command (never run `mgy clear` or reveal tokens/secrets in `~/.multigravity`).")
        sb.appendLine()
        sb.appendLine("[Multigravity Diagnostic]")
        sb.appendLine("Category: ${guide.category.code}")
        val reason = guide.upstreamReason?.trim().orEmpty()
        if (reason.isNotEmpty()) {
            sb.appendLine("Upstream-Reason: ${sanitizeForReport(reason)}")
        }
        sb.appendLine("Summary: ${sanitizeForReport(guide.title)}")
        if (guide.technicalDetail.isNotBlank()) {
            sb.appendLine("Detail: ${sanitizeForReport(guide.technicalDetail)}")
        }
        if (hops.isNotEmpty()) {
            sb.appendLine("Link Probe:")
            hops.forEach { hop ->
                val mark = when (hop.status) {
                    DiagnosticHopStatus.OK -> "OK"
                    DiagnosticHopStatus.WARNING -> "WARN"
                    DiagnosticHopStatus.FAILED -> "FAIL"
                    DiagnosticHopStatus.RUNNING, DiagnosticHopStatus.PENDING -> "SKIP"
                }
                val lat = hop.latencyMs?.let { " (${it}ms)" }.orEmpty()
                sb.appendLine("- [$mark] ${hop.title}$lat: ${sanitizeForReport(hop.detail)}")
            }
        }
        val agentChecks = suggestedAgentChecks(guide)
        if (agentChecks.isNotEmpty()) {
            sb.appendLine()
            sb.appendLine("Suggested Agent Checks:")
            agentChecks.forEachIndexed { idx, step ->
                sb.appendLine("${idx + 1}. $step")
            }
        }
        return sb.toString().trim()
    }

    private fun suggestedAgentChecks(guide: FriendlyErrorGuide): List<String> = when (guide.category) {
        ErrorCategory.GATEWAY_OFFLINE, ErrorCategory.TUNNEL_OFFLINE -> listOf(
            "Check if the local `mgy` gateway is running: `mgy service status` and `curl -s http://127.0.0.1:58900/healthz`.",
            "If stopped, start it with `mgy service start` (or `mgy`); recommend `mgy service install` so closing the terminal will not stop the gateway.",
            "If local `/healthz` succeeds but remote access still fails (503), inspect `mgy service logs` and verify outbound TCP 443 to `*.multigravity.app`."
        )
        ErrorCategory.UPSTREAM_NOT_CONNECTED -> when (guide.upstreamReason?.trim()?.lowercase()) {
            "ls_access_denied" -> listOf(
                "Antigravity and `mgy` are running with mismatched privileges (e.g. Administrator vs normal user). Check process owners for both.",
                "Restart Antigravity and `mgy` under the same standard user account, then verify `mgy service status` and `mgy service logs`."
            )
            "cli_missing_csrf" -> listOf(
                "A manually started `agy` process is missing `--csrf_token`, so `mgy` cannot attach to it.",
                "Stop the manual `agy` process and start via `mgy -cli` (or set `MGY_AUTO_START_CLI=1` in `~/.multigravity/.env`), then verify `mgy service logs`."
            )
            "ls_not_ready" -> listOf(
                "Antigravity was detected but is still initializing or waiting on sign-in / a startup prompt.",
                "Wait for the Antigravity main window to finish loading, then check `curl -s http://127.0.0.1:58900/healthz` and `mgy service logs`."
            )
            else -> listOf(
                "Check whether Antigravity desktop app or `agy` CLI is running and signed in on this computer.",
                "Verify gateway connectivity with `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs` (for headless CLI mode, run `mgy -cli`)."
            )
        }
        ErrorCategory.CF_ACCESS_REJECTED -> listOf(
            "The user's custom HTTPS domain is fronted by Cloudflare Access and rejected the edge request (NOT a revoked MGY device token — do NOT run `mgy clear` or re-pair).",
            "Ask the user to verify or rotate `CF-Access-Client-Id` / `CF-Access-Client-Secret` in Settings -> Network -> Custom -> Cloudflare Access, and confirm their Cloudflare Zero Trust Service Auth policy allows this Service Token."
        )
        ErrorCategory.AUTH_EXPIRED, ErrorCategory.PROTOCOL_MISMATCH -> listOf(
            "Check `mgy version` (update via `mgy update` if outdated) and `mgy list` to inspect paired devices and E2EE status.",
            "Inspect `mgy service logs` for 401/426/E2EE errors. Do NOT run `mgy clear` without confirmation; if keys are out of sync, guide re-pairing via `mgy pair`."
        )
        ErrorCategory.NETWORK_UNAVAILABLE, ErrorCategory.GATEWAY_TIMEOUT -> listOf(
            "Check `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy lan status` to confirm local reachability and firewall rules for port 58900.",
            "Inspect `mgy service logs` for relay disconnects, proxy/VPN interference, or computer sleep interruptions."
        )
        ErrorCategory.UPSTREAM_STREAM_TIMEOUT -> listOf(
            "This is an upstream model stream timeout between desktop Antigravity and the cloud model API (e.g. `stream idle timeout` / `context deadline exceeded`), NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
            "Check the computer's network and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a more stable node that supports long-lived HTTP/2 and SSE streams to `*.googleapis.com`, and verify the computer did not sleep or switch networks mid-response.",
            "Long stream idle timeouts (such as 5m0s) also occur with very large contexts or high reasoning effort; advise running `/compact`, splitting the context/task smaller, lowering reasoning effort, or starting a new conversation."
        )
        ErrorCategory.UPSTREAM_MODEL_NETWORK -> listOf(
            "This is an upstream network error between desktop Antigravity and the cloud model API, NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
            "Check the computer's internet connection and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a healthier node that can reach `*.googleapis.com` and `oauth2.googleapis.com`, and verify the computer did not sleep or drop its network.",
            "If the error persists across nodes, inspect desktop Antigravity logs to verify whether upstream TLS/DNS/proxy requests are failing."
        )
        ErrorCategory.GATEWAY_VALIDATION -> listOf(
            "This HTTP 400 was rejected by the local `mgy` gateway's parameter validation (NOT upstream Antigravity). Do NOT run `mgy clear` or re-pair.",
            "Inspect the exact error code and message in Detail (and check `mgy version` / `mgy service logs`), then fix the rejected parameter or update the gateway via `mgy update` if the validation rule is outdated."
        )
        ErrorCategory.CONTEXT_OVERFLOW, ErrorCategory.REQUEST_REJECTED,
        ErrorCategory.ATTACHMENT_INVALID, ErrorCategory.PAYLOAD_TOO_LARGE, ErrorCategory.NOT_FOUND -> listOf(
            "Check `mgy version` and `mgy service logs` to confirm whether this error came from upstream Antigravity or a local payload/size limit.",
            "If it is a conversation/payload issue (e.g. context overflow, stale session, or oversized/corrupted attachment), explain the cause and recommend starting a new conversation or resending a smaller attachment."
        )
        ErrorCategory.FILE_ACCESS_RESTRICTED -> listOf(
            "Device pairing is valid (do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes Windows `file:///X:/` drive path handling).",
            "Inspect `mgy service logs` for `[Files] denied` to see the exact blocked path, and confirm it sits inside `\$HOME`, a registered workspace, temp dir, or `ALLOWED_WORKSPACE_ROOTS` (and is not a sensitive secret/config path)."
        )
        ErrorCategory.FILE_NOT_FOUND -> listOf(
            "The requested file returned HTTP 404 (not a missing conversation or auth error — do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes cross-session / multi-node Hub and cloud-to-local file routing).",
            "Inspect `mgy service logs` for `[Files] raw open failed` or `[Hub][Files]` to see which node/path missed, and verify the target file still exists on disk or that the owning Hub node is online."
        )
        ErrorCategory.ROLLING_LIMIT_5H, ErrorCategory.RATE_LIMITED, ErrorCategory.UPSTREAM_OVERLOADED -> {
            if (guide.category == ErrorCategory.RATE_LIMITED &&
                guide.technicalDetail.contains("e2ee_decrypt_rate_limited", ignoreCase = true)
            ) {
                listOf(
                    "This HTTP 429 is the gateway's E2EE decryption failure protection (`e2ee_decrypt_rate_limited`, triggered after repeated undecryptable requests within 1 minute), NOT an upstream model quota or rate limit.",
                    "Pause retries for ~60 seconds until the cooldown window clears, then inspect `mgy list` and `mgy service logs` for E2EE decrypt errors. Do NOT run `mgy clear` without confirmation; if the gateway was reset or keys are out of sync, guide re-pairing via `mgy pair`."
                )
            } else {
                listOf(
                    "Inspect `mgy service logs` to distinguish rolling 5-hour quota limits, upstream model rate-limit, enterprise policy block, or relay anti-abuse throttling.",
                    "Advise waiting for the 5-hour window reset, switching model/account, or checking upstream policy instead of changing gateway pairing config."
                )
            }
        }
        ErrorCategory.API_KEY_ERROR -> listOf(
            "The user configured a personal Gemini API key (BYOK). Inspect the exact Gemini Developer API error message returned upstream.",
            "Verify API key validity and billing/quota status in Google AI Studio; do NOT tell the user to re-pair the gateway."
        )
        ErrorCategory.GENERIC -> listOf(
            "Run read-only checks first: `mgy version`, `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs`.",
            "Identify the failing hop (phone/browser -> relay/LAN -> mgy -> Antigravity) and propose the minimal safe fix."
        )
    }

    private val reportPairUriRegex = Regex("""(?i)\b(?:agy|antigravity|multigravity)://pair\?[^\s"']+""")
    private val reportBearerRegex = Regex("""(?i)(Bearer\s+)[A-Za-z0-9._~+/=-]+""")
    private val reportHeaderSecretRegex = Regex("""(?i)((?:Authorization|X-Device-Token|X-Mgy-Token|X-Mgy-E2EE-Device|X-Sidecar-Token|X-Codeium-Csrf-Token|CF-Access-Client-Id|CF-Access-Client-Secret|(?:Set-)?Cookie)\s*:\s*)[^\r\n]+""")
    private val reportQuerySecretRegex = Regex("""(?i)([?&#]|\b)(token|t|k|g|pk|secret|key|ticket|auth|csrf|sig|signature|jwt|x-amz-signature|(?:pair_|pairing_|invite_|auth_)?code|password|authorization)=([^&#\s,;]+)""")
    private val reportStandaloneTokenRegex = Regex("""(?:\bmgyr1\.[A-Za-z0-9._\-+/=]{6,}|\btok_[A-Za-z0-9_\-]{8,}|\bya29\.[A-Za-z0-9._\-]{10,}|\beyJ[A-Za-z0-9_\-]{6,}\.[A-Za-z0-9_\-]{6,}\.[A-Za-z0-9_\-]{6,}|\bAIza[0-9A-Za-z_\-]{20,}|\bgh[pousr]_[A-Za-z0-9]{20,})""")
    private val reportRelaySidRegex = Regex("""(?i)\br-[a-f0-9]{6,}\.""")

    internal fun sanitizeForReport(input: String): String {
        if (input.isEmpty()) return input
        var out = reportPairUriRegex.replace(input, "<redacted-pair-uri>")
        out = reportBearerRegex.replace(out, "$1[REDACTED]")
        out = reportHeaderSecretRegex.replace(out, "$1[REDACTED]")
        out = reportQuerySecretRegex.replace(out, "$1$2=[REDACTED]")
        out = reportStandaloneTokenRegex.replace(out, "[REDACTED]")
        out = reportRelaySidRegex.replace(out, "r-[REDACTED].")
        return out
    }

    fun formatProbeReport(routeSummary: String, hops: List<DiagnosticHopResult>): String {
        val sb = StringBuilder()
        sb.appendLine("[Multigravity Network Diagnostic]")
        if (routeSummary.isNotBlank()) {
            sb.appendLine("Route: $routeSummary")
        }
        if (hops.isNotEmpty()) {
            sb.appendLine("Link Probe:")
            hops.forEach { hop ->
                val mark = when (hop.status) {
                    DiagnosticHopStatus.OK -> "OK"
                    DiagnosticHopStatus.WARNING -> "WARN"
                    DiagnosticHopStatus.FAILED -> "FAIL"
                    DiagnosticHopStatus.RUNNING, DiagnosticHopStatus.PENDING -> "SKIP"
                }
                val lat = hop.latencyMs?.let { " (${it}ms)" }.orEmpty()
                sb.appendLine("- [$mark] ${hop.title}$lat: ${hop.detail}")
            }
        }
        return sb.toString().trim()
    }

    private fun extractHttpStatusCode(text: String): Int? {
        for (regex in httpCodeRegexes) {
            val match = regex.find(text) ?: continue
            val code = match.groupValues.getOrNull(1)?.toIntOrNull()
            if (code != null && code in 400..599) return code
        }
        return null
    }

    private fun hasWordToken(lower: String, token: String): Boolean {
        var idx = lower.indexOf(token)
        while (idx != -1) {
            val beforeOk = idx == 0 || !isIdentChar(lower[idx - 1])
            val end = idx + token.length
            val afterOk = end >= lower.length || !isIdentChar(lower[end])
            if (beforeOk && afterOk) return true
            idx = lower.indexOf(token, idx + 1)
        }
        return false
    }

    private fun isIdentChar(ch: Char): Boolean =
        (ch in 'a'..'z') || (ch in '0'..'9') || ch == '_'

    private fun isLegacyGatewayValidationMessage(lower: String, code: String): Boolean {
        if (code.startsWith("upstream_") || code == "invalid_argument" || code == "failed_precondition" || lower.contains("upstream error")) {
            return false
        }
        return lower.contains("invalid sidecarid") ||
            lower.contains("无效的 sidecarid") ||
            lower.contains("無效的 sidecarid") ||
            lower.contains("sidecarid が無効") ||
            lower.contains("sidecarid cannot be empty") ||
            lower.contains("sidecarid 不能为空") ||
            lower.contains("sidecarid 不能為空") ||
            lower.contains("invalid log filename") ||
            lower.contains("无效的日志文件名") ||
            lower.contains("無效的日誌檔案名稱") ||
            lower.contains("unsupported action:") ||
            lower.contains("cron expression cannot be empty") ||
            lower.contains("prompt cannot be empty")
    }

    private fun extractGatewayValidationDetail(cleanRaw: String, code: String, title: String): String? {
        var s = cleanRaw.trim()
        if (s.startsWith("[")) {
            val closeIdx = s.indexOf(']')
            if (closeIdx > 0) {
                s = s.substring(closeIdx + 1).trim()
            }
        }
        if (title.isNotEmpty() && s.startsWith(title)) {
            val colonIdx = s.indexOf('：').takeIf { it > 0 } ?: s.indexOf(':')
            if (colonIdx > 0) {
                s = s.substring(colonIdx + 1).trim()
            }
        }
        val braceIdx = s.indexOf('{')
        if (braceIdx >= 0 && s.endsWith("}")) {
            runCatching {
                val obj = lenientJson.parseToJsonElement(s.substring(braceIdx)).jsonObject
                val msg = obj["message"]?.jsonPrimitive?.contentOrNull?.trim()
                val err = obj["error"]?.jsonPrimitive?.contentOrNull?.trim()
                val extracted = msg?.takeIf { it.isNotEmpty() } ?: err?.takeIf { it.isNotEmpty() }
                if (!extracted.isNullOrEmpty()) {
                    s = extracted
                }
            }
        }
        if (s.isBlank() || s.startsWith("HTTP ", ignoreCase = true) || (code.isNotEmpty() && s.equals(code, ignoreCase = true))) {
            return null
        }
        return s
    }

    private fun extractKnownCode(text: String): String? {
        val trimmed = text.trim()
        if (trimmed.startsWith("[")) {
            val closeIdx = trimmed.indexOf(']')
            if (closeIdx > 1) {
                val tag = trimmed.substring(1, closeIdx).trim().lowercase(Locale.ROOT)
                if (tag in gatewayValidationErrorCodeSet || tag == "gateway_validation") {
                    return tag
                }
            }
        }
        val lower = trimmed.lowercase(Locale.ROOT)
        return knownErrorCodes.firstOrNull { lower.contains(it) }
            ?: gatewayValidationErrorCodes.firstOrNull { hasWordToken(lower, it) }
    }

    private fun sanitizeSnippet(raw: String): String {
        val singleLine = raw.replace("\r\n", " ").replace('\n', ' ').replace(Regex("\\s+"), " ").trim()
        return if (singleLine.length > 260) singleLine.take(260) + "…" else singleLine
    }

    private fun buildTechnicalDetail(statusCode: Int?, code: String, action: String?, raw: String): String {
        val parts = mutableListOf<String>()
        if (statusCode != null) parts.add("HTTP $statusCode")
        if (code.isNotEmpty()) parts.add(code)
        if (!action.isNullOrBlank()) parts.add(action)
        parts.add("Android ${BuildConfig.VERSION_NAME}")
        val header = parts.joinToString(" · ")
        if (raw.isBlank()) return header
        return "$header\n$raw"
    }

    /**
     * Parses `/gateway/status` JSON to report Hop 4 (Antigravity upstream) health.
     */
    internal fun parseUpstreamStatusHop(statusJson: String): DiagnosticHopResult {
        return try {
            val obj = lenientJson.parseToJsonElement(statusJson).jsonObject
            val upstreamObj = obj["upstream"]?.jsonObject
            val isHealthy = upstreamObj?.get("is_healthy")?.jsonPrimitive?.booleanOrNull == true
            val port = upstreamObj?.get("port")?.jsonPrimitive?.intOrNull
            val reason = obj["upstream_reason"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            if (isHealthy) {
                val portSuffix = if (port != null && port > 0) ":$port" else ""
                DiagnosticHopResult(
                    id = "upstream",
                    title = "4. 电脑端 Antigravity 服务".loc,
                    status = DiagnosticHopStatus.OK,
                    detail = "已连接本地 Antigravity 服务%s".loc(portSuffix)
                )
            } else {
                val msg = when (reason) {
                    "ls_access_denied" -> "权限隔离：Antigravity 与 mgy 权限不一致，请统一用普通权限运行".loc
                    "ls_not_ready" -> "已检测到 Antigravity，正在等待登录与主界面就绪".loc
                    "cli_missing_csrf" -> "手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli".loc
                    else -> "未检测到运行中的 Antigravity，请先在电脑上打开并登录".loc
                }
                DiagnosticHopResult(
                    id = "upstream",
                    title = "4. 电脑端 Antigravity 服务".loc,
                    status = DiagnosticHopStatus.FAILED,
                    detail = msg
                )
            }
        } catch (_: Exception) {
            DiagnosticHopResult(
                id = "upstream",
                title = "4. 电脑端 Antigravity 服务".loc,
                status = DiagnosticHopStatus.WARNING,
                detail = "未能解析上游状态，请尝试刷新会话列表".loc
            )
        }
    }
}
