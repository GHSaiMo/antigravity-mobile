import Foundation

/// Actionable, user-friendly diagnostic model translated from raw HTTP / gateway / upstream errors.
public nonisolated struct FriendlyErrorGuide: Identifiable, Sendable, Equatable {
    public enum Category: String, Sendable, Equatable {
        case gatewayOffline = "gateway_offline"
        case upstreamNotConnected = "upstream_not_connected"
        case tunnelOffline = "tunnel_offline"
        case contextOverflow = "context_overflow"
        case gatewayValidation = "gateway_validation"
        case requestRejected = "request_rejected"
        case attachmentInvalid = "attachment_invalid"
        case protocolMismatch = "protocol_mismatch"
        case policyBlocked = "policy_blocked"
        case fileAccessRestricted = "file_access_restricted"
        case fileNotFound = "file_not_found"
        case cfAccessRejected = "cf_access_rejected"
        case authExpired = "auth_expired"
        case notFound = "not_found"
        case payloadTooLarge = "payload_too_large"
        case rollingLimit5h = "rolling_limit_5h"
        case apiKeyError = "api_key_error"
        case rateLimited = "rate_limited"
        case gatewayTimeout = "gateway_timeout"
        case networkUnavailable = "network_unavailable"
        case upstreamStreamTimeout = "upstream_stream_timeout"
        case upstreamModelNetwork = "upstream_model_network"
        case upstreamOverloaded = "upstream_overloaded"
        case accountSwitchFailed = "account_switch_failed"
        case generic = "generic"
    }

    public enum Severity: Sendable, Equatable {
        case warning
        case critical
    }

    public enum SuggestedAction: String, Sendable, Equatable {
        case retry
        case launchUpstream
        case newSession
        case openSettings
        case dismiss
    }

    public let id: String
    public let category: Category
    public let severity: Severity
    public let title: String
    public let summary: String
    public let checks: [String]
    public let primaryAction: SuggestedAction
    public let secondaryAction: SuggestedAction?
    public let technicalDetail: String
    public let showsLinkDiagnostics: Bool
    public let canLaunchUpstream: Bool
    public let launchTarget: String?
    public let upstreamReason: String?

    public init(
        category: Category,
        severity: Severity,
        title: String,
        summary: String,
        checks: [String],
        primaryAction: SuggestedAction,
        secondaryAction: SuggestedAction? = nil,
        technicalDetail: String,
        showsLinkDiagnostics: Bool,
        canLaunchUpstream: Bool = false,
        launchTarget: String? = nil,
        upstreamReason: String? = nil
    ) {
        self.id = "\(category.rawValue)|\(technicalDetail.prefix(96))"
        self.category = category
        self.severity = severity
        self.title = title
        self.summary = summary
        self.checks = checks
        self.primaryAction = primaryAction
        self.secondaryAction = secondaryAction
        self.technicalDetail = technicalDetail
        self.showsLinkDiagnostics = showsLinkDiagnostics
        self.canLaunchUpstream = canLaunchUpstream
        self.launchTarget = launchTarget
        self.upstreamReason = upstreamReason
    }

    /// Compact single-line summary suited for narrow banners or inline notices.
    public var conciseBannerText: String {
        if let first = checks.first, !first.isEmpty {
            return "\(title)：\(first)"
        }
        return "\(title)：\(summary)"
    }
}

public nonisolated struct DiagnosticHopResult: Identifiable, Sendable, Equatable {
    public enum Status: Sendable, Equatable {
        case pending
        case running
        case ok
        case warning
        case failed
    }

    public let id: String
    public let title: String
    public let status: Status
    public let detail: String
    public let latencyMs: Int?

    public init(id: String, title: String, status: Status, detail: String, latencyMs: Int? = nil) {
        self.id = id
        self.title = title
        self.status = status
        self.detail = detail
        self.latencyMs = latencyMs
    }
}

public nonisolated struct StructuredErrorContext: Sendable {
    public let statusCode: Int?
    public let mgyError: String?
    public let upstreamReason: String?
    public let canLaunchUpstream: Bool
    public let launchTarget: String?
    public let isNetworkError: Bool
    public let rawDetail: String

    public init(
        statusCode: Int? = nil,
        mgyError: String? = nil,
        upstreamReason: String? = nil,
        canLaunchUpstream: Bool = false,
        launchTarget: String? = nil,
        isNetworkError: Bool = false,
        rawDetail: String
    ) {
        self.statusCode = statusCode
        self.mgyError = mgyError
        self.upstreamReason = upstreamReason
        self.canLaunchUpstream = canLaunchUpstream
        self.launchTarget = launchTarget
        self.isNetworkError = isNetworkError
        self.rawDetail = rawDetail
    }
}

public nonisolated enum ErrorDiagnostics {
    /// Structured error codes returned by `/api/v1/cockpit/switch` whose gateway-localized
    /// error strings already carry actionable user guidance and must not be overwritten.
    public static let cockpitSwitchErrorCodes: Set<String> = [
        "cockpit_required",
        "cockpit_ws_unavailable",
        "desktop_still_running",
        "non_interactive_session",
        "gui_session_unavailable",
        "desktop_app_not_found",
        "desktop_unsupported_os",
        "account_verify_mismatch",
        "keychain_write_failed",
        "oauth_unavailable",
        "account_not_found",
        "switch_failed"
    ]

    private static let knownInfrastructureErrorCodes: Set<String> = [
        "upstream_not_connected",
        "gateway_offline",
        "relay_capacity_full",
        "gateway_unreachable",
        "tunnel_busy",
        "tunnel_ip_busy",
        "tunnel_rate_limited",
        "tunnel_quota_exceeded",
        "upstream_context_overflow",
        "context_overflow",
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
        "invalid_auth",
        "invalid_attachments",
        "invalid_image",
        "invalid_slash_command",
        "invalid_cascade_id",
        "invalid_inner_request",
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
        "marketplace_disabled",
        "admin_policy_blocked",
        "file_access_restricted",
        "file_not_found",
        "hub_file_not_found_nodes",
        "payload_too_large",
        "too_large",
        "relay_response_too_large",
        "preview_limit_exceeded",
        "download_limit_exceeded",
        "cf_access_rejected",
        "cloudflare_1033",
        "unknown_host"
    ]

    private static let gatewayValidationErrorCodes: Set<String> = [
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
    ]

    public static func isCockpitSwitchErrorCode(_ rawCode: String?) -> Bool {
        guard let rawCode else { return false }
        let normalized = rawCode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !normalized.isEmpty else { return false }
        return cockpitSwitchErrorCodes.contains(normalized) || normalized.hasPrefix("cockpit_switch:")
    }

    public static func isKnownInfrastructureErrorCode(_ rawCode: String?) -> Bool {
        guard let rawCode else { return false }
        let normalized = rawCode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !normalized.isEmpty else { return false }
        return knownInfrastructureErrorCodes.contains(normalized)
    }

    private static let contextLock = NSLock()
    private static var recentContexts: [(key: String, context: StructuredErrorContext)] = []
    private static let maxRecentContexts = 48

    /// Records structured diagnostic metadata alongside a localized `errorDescription` so subsequent
    /// troubleshooting sheets/banners never lose `[mgy]` error codes, upstream reasons, or raw server details.
    public static func recordStructuredContext(_ context: StructuredErrorContext, forDescription description: String) {
        let key = description.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return }
        contextLock.lock()
        defer { contextLock.unlock() }
        recentContexts.removeAll { $0.key == key }
        recentContexts.append((key: key, context: context))
        if recentContexts.count > maxRecentContexts {
            recentContexts.removeFirst(recentContexts.count - maxRecentContexts)
        }
    }

    private static func lookupStructuredContext(for message: String) -> StructuredErrorContext? {
        let trimmed = message.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        contextLock.lock()
        let snapshot = recentContexts
        contextLock.unlock()
        if let exact = snapshot.last(where: { $0.key == trimmed }) {
            return exact.context
        }
        if let suffixMatch = snapshot.last(where: { !$0.key.isEmpty && (trimmed.hasSuffix($0.key) || trimmed.contains($0.key)) }) {
            return suffixMatch.context
        }
        return nil
    }

    private static func stripLeadingErrorCodeTag(_ text: String) -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.hasPrefix("["), let closeIdx = trimmed.firstIndex(of: "]") else {
            return trimmed
        }
        let after = trimmed[trimmed.index(after: closeIdx)...].trimmingCharacters(in: .whitespacesAndNewlines)
        return after.isEmpty ? trimmed : after
    }

    private static func extractJSONErrorDetail(from text: String) -> String? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.hasPrefix("{"),
              let data = trimmed.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        if let msg = (obj["message"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !msg.isEmpty {
            return msg
        }
        if let err = (obj["error"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !err.isEmpty {
            return err
        }
        return nil
    }

    /// Extracts a human-readable message snippet from a JSON or plain-text HTTP error body.
    public static func extractBodySummary(from data: Data, headers: [AnyHashable: Any]? = nil, statusCode: Int) -> (mgyError: String?, detail: String) {
        let headerCode = headers?.first { key, _ in
            String(describing: key).caseInsensitiveCompare("X-Mgy-Error") == .orderedSame
        }.map { String(describing: $0.value).trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }

        let raw = String(data: data.prefix(2048), encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        var codeFromJSON: String? = nil
        var msgFromJSON: String? = nil

        if raw.hasPrefix("{"),
           let obj = try? JSONSerialization.jsonObject(with: Data(raw.utf8)) as? [String: Any] {
            let code = (obj["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let err = (obj["error"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let msg = (obj["message"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            if let code, !code.isEmpty { codeFromJSON = code.lowercased() }
            if let msg, !msg.isEmpty {
                msgFromJSON = msg
            } else if let err, !err.isEmpty {
                msgFromJSON = err
            }
            if codeFromJSON == nil, let err, !err.isEmpty, err.count <= 48, !err.contains(" ") {
                codeFromJSON = err.lowercased()
            }
        }

        let resolvedMgy = (headerCode?.isEmpty == false ? headerCode : nil) ?? codeFromJSON
        let rawDetail = msgFromJSON ?? (raw.isEmpty ? "HTTP \(statusCode)" : raw)
        let compactDetail = sanitizeSnippet(rawDetail)
        return (resolvedMgy, compactDetail)
    }

    /// Concise localized description for `APIError.serverError(statusCode:message:)`.
    public static func conciseServerErrorDescription(statusCode: Int, rawMessage: String, mgyError: String? = nil) -> String {
        var effectiveRaw = rawMessage
        var codeFromBody: String? = nil
        let trimmedRaw = rawMessage.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedRaw.hasPrefix("{"), let bodyData = trimmedRaw.data(using: .utf8) {
            let parsed = extractBodySummary(from: bodyData, headers: nil, statusCode: statusCode)
            codeFromBody = parsed.mgyError
            if !parsed.detail.isEmpty {
                effectiveRaw = parsed.detail
            }
        }
        let resolvedCode = (mgyError?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false ? mgyError : nil)
            ?? codeFromBody
            ?? extractKnownCode(from: effectiveRaw)
            ?? extractKnownCode(from: rawMessage)
        let guide = diagnose(statusCode: statusCode, mgyError: resolvedCode, rawMessage: effectiveRaw)
        let cleanRaw = sanitizeSnippet(effectiveRaw)
        let result: String
        if guide.category == .policyBlocked || guide.category == .accountSwitchFailed {
            result = guide.summary.isEmpty ? "\(guide.title)（HTTP \(statusCode)）" : guide.summary
        } else if guide.category == .gatewayValidation {
            let detail = extractGatewayValidationDetail(from: cleanRaw, code: resolvedCode ?? "", title: guide.title)
            if let detail, !detail.isEmpty {
                result = "\(guide.title)（HTTP \(statusCode)）：\(detail)"
            } else {
                result = "\(guide.title)（HTTP \(statusCode)）"
            }
        } else if guide.category == .generic {
            let clean = stripLeadingErrorCodeTag(cleanRaw)
            if clean.isEmpty || clean.lowercased() == "http \(statusCode)" {
                result = String(localized: "请求异常（HTTP \(statusCode)），请稍后重试或点击查看排查", locale: AppUILanguage.westernDigitLocale)
            } else {
                result = String(localized: "请求异常（HTTP \(statusCode)）：\(clean)", locale: AppUILanguage.westernDigitLocale)
            }
        } else {
            result = "\(guide.title)（HTTP \(statusCode)）"
        }
        let recordedCode = resolvedCode
            ?? (guide.category == .fileAccessRestricted ? "file_access_restricted" : nil)
            ?? (guide.category == .fileNotFound ? "file_not_found" : nil)
            ?? (guide.category == .gatewayValidation ? "gateway_validation" : nil)
        recordStructuredContext(
            StructuredErrorContext(
                statusCode: statusCode,
                mgyError: recordedCode,
                upstreamReason: nil,
                isNetworkError: false,
                rawDetail: cleanRaw.isEmpty ? "HTTP \(statusCode)" : cleanRaw
            ),
            forDescription: result
        )
        return result
    }

    /// Diagnoses a pre-formatted error message string (such as `viewModel.errorMessage`).
    public static func diagnose(message: String, action: String? = nil) -> FriendlyErrorGuide {
        let trimmed = message.trimmingCharacters(in: .whitespacesAndNewlines)
        let structured = lookupStructuredContext(for: trimmed)
        let statusCode = structured?.statusCode ?? extractHTTPStatusCode(from: trimmed)
        let mgyCode = structured?.mgyError ?? extractKnownCode(from: trimmed)
        let rawDetail = (structured?.rawDetail.isEmpty == false) ? structured!.rawDetail : trimmed
        return diagnose(
            statusCode: statusCode,
            mgyError: mgyCode,
            rawMessage: rawDetail,
            action: action,
            upstreamReason: structured?.upstreamReason,
            canLaunchUpstream: structured?.canLaunchUpstream ?? false,
            launchTarget: structured?.launchTarget,
            isNetworkError: structured?.isNetworkError ?? false
        )
    }

    /// Core classifier mapping `(statusCode, mgyError, rawMessage)` to a structured user guide.
    public static func diagnose(
        statusCode: Int?,
        mgyError: String?,
        rawMessage: String,
        action: String? = nil,
        upstreamReason: String? = nil,
        canLaunchUpstream: Bool = false,
        launchTarget: String? = nil,
        isNetworkError: Bool = false
    ) -> FriendlyErrorGuide {
        let code = (mgyError ?? extractKnownCode(from: rawMessage) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let reason = (upstreamReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let lower = rawMessage.lowercased()
        let cleanRaw = sanitizeSnippet(rawMessage)
        let techDetail = buildTechnicalDetail(statusCode: statusCode, code: code, action: action, raw: cleanRaw)

        // 1. Cloudflare legacy tunnel offline (HTTP 530 / 1033)
        if statusCode == 530 || code == "cloudflare_1033" || lower.contains("cloudflare 1033") || lower.contains("error code: 1033") || lower.contains("argo tunnel") {
            return FriendlyErrorGuide(
                category: .tunnelOffline,
                severity: .critical,
                title: String(localized: "电脑端隧道未连接"),
                summary: String(localized: "当前使用的旧版远程隧道已断开，手机暂时无法抵达电脑端网关。"),
                checks: [
                    String(localized: "确认电脑处于开机联网状态，且 mgy 网关进程仍在运行"),
                    String(localized: "在电脑终端执行 mgy update 升级至最新版并重启，自动切换到多节点加密中继"),
                    String(localized: "若与电脑在同一 Wi-Fi，可点击重试自动切回局域网直连")
                ],
                primaryAction: .retry,
                secondaryAction: .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 1b. Cockpit account-switch structured errors (preserve gateway's localized guidance verbatim)
        if isCockpitSwitchErrorCode(code) {
            let unpacked = extractJSONErrorDetail(from: rawMessage) ?? stripLeadingErrorCodeTag(rawMessage)
            let cleanSummary = sanitizeSnippet(unpacked)
            let summaryLine = (!cleanSummary.isEmpty &&
                               !cleanSummary.lowercased().hasPrefix("http ") &&
                               cleanSummary.lowercased() != code)
                ? cleanSummary
                : String(localized: "切换账号失败")
            return FriendlyErrorGuide(
                category: .accountSwitchFailed,
                severity: .warning,
                title: String(localized: "切换账号失败"),
                summary: summaryLine,
                checks: [],
                primaryAction: .retry,
                secondaryAction: .dismiss,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 2. Upstream Antigravity IDE not connected / permission isolated / warming up
        if code == "upstream_not_connected" ||
            !reason.isEmpty ||
            lower.contains("ls_access_denied") ||
            lower.contains("ls_not_ready") ||
            lower.contains("cli_missing_csrf") ||
            lower.contains("antigravity 未打开") ||
            lower.contains("antigravity 未開啟") ||
            lower.contains("antigravity is not open") ||
            lower.contains("antigravity が起動") ||
            lower.contains("antigravity açık değil") ||
            lower.contains("antigravity chưa mở") ||
            lower.contains("antigravity chưa được mở") ||
            lower.contains("antigravity가 열려 있지") ||
            lower.contains("antigravity não está aberto") ||
            lower.contains("antigravity не запущен") ||
            lower.contains("antigravity не открыт") ||
            lower.contains("antigravity no está abierto") ||
            lower.contains("antigravity ist nicht geöffnet") ||
            lower.contains("antigravity läuft nicht") ||
            lower.contains("antigravity n'est pas ouvert") ||
            lower.contains("antigravity n’est pas ouvert") ||
            lower.contains("antigravity belum dibuka") ||
            lower.contains("antigravity tidak terbuka") ||
            lower.contains("antigravity ยังไม่ได้เปิด") ||
            lower.contains("ยังไม่ได้เปิด antigravity") ||
            lower.contains("antigravity non è aperto") ||
            lower.contains("antigravity non è in esecuzione") ||
            lower.contains("antigravity nie jest otwarty") ||
            lower.contains("antigravity nie działa") ||
            lower.contains("antigravity غير مفتوح") ||
            lower.contains("antigravity لا يعمل") ||
            lower.contains("antigravity не відкрито") ||
            lower.contains("antigravity не запущено") ||
            lower.contains("antigravity לא פתוח") ||
            lower.contains("antigravity לא פועל") ||
            lower.contains("antigravity tidak dibuka") ||
            lower.contains("antigravity tidak berjalan") ||
            lower.contains("权限隔离") ||
            lower.contains("權限隔離") ||
            lower.contains("privilege") ||
            lower.contains("権限分離") ||
            lower.contains("権限の分離") ||
            lower.contains("権限隔離") ||
            lower.contains("権限不一致") ||
            lower.contains("権限の不一致") ||
            lower.contains("実行権限が一致していません") ||
            lower.contains("分離実行") ||
            lower.contains("yetki izolasyonu") ||
            lower.contains("cách ly quyền") ||
            lower.contains("권한 격리") ||
            lower.contains("isolamento de privilégio") ||
            lower.contains("privilégio") ||
            lower.contains("изоляция прав") ||
            lower.contains("несовпадение прав") ||
            lower.contains("aislamiento de privilegios") ||
            lower.contains("privilegios") ||
            lower.contains("rechteisolation") ||
            lower.contains("berechtigungsisolation") ||
            lower.contains("isolation des privilèges") ||
            lower.contains("isolation de privilèges") ||
            lower.contains("isolasi hak akses") ||
            lower.contains("isolasi izin") ||
            lower.contains("การแยกสิทธิ์") ||
            lower.contains("สิทธิ์ไม่ตรงกัน") ||
            lower.contains("isolamento dei privilegi") ||
            lower.contains("privilegi non corrispondenti") ||
            lower.contains("izolacja uprawnień") ||
            lower.contains("niezgodność uprawnień") ||
            lower.contains("عزل الصلاحيات") ||
            lower.contains("عدم تطابق الصلاحيات") ||
            lower.contains("ізоляція прав") ||
            lower.contains("невідповідність прав") ||
            lower.contains("בידוד הרשאות") ||
            lower.contains("אי-התאמת הרשאות") ||
            lower.contains("pengasingan keistimewaan") ||
            lower.contains("ketidakpadanan kebenaran") ||
            lower.contains("等待服务就绪") ||
            lower.contains("等待服務就緒") ||
            lower.contains("servisin hazır olması bekleniyor") ||
            lower.contains("chờ dịch vụ") ||
            lower.contains("서비스 준비 대기") ||
            lower.contains("aguardando o serviço") ||
            lower.contains("aguardando serviço") ||
            lower.contains("ожидание готовности сервиса") ||
            lower.contains("ожидание запуска сервиса") ||
            lower.contains("esperando a que el servicio") ||
            lower.contains("esperando servicio") ||
            lower.contains("warte auf dienst") ||
            lower.contains("dienst startet") ||
            lower.contains("en attente du service") ||
            lower.contains("attente de disponibilité du service") ||
            lower.contains("menunggu layanan siap") ||
            lower.contains("menunggu layanan") ||
            lower.contains("กำลังรอให้บริการพร้อม") ||
            lower.contains("รอบริการพร้อม") ||
            lower.contains("in attesa del servizio") ||
            lower.contains("attesa avvio servizio") ||
            lower.contains("oczekiwanie na usługę") ||
            lower.contains("oczekiwanie na gotowość usługi") ||
            lower.contains("بانتظار جاهزية الخدمة") ||
            lower.contains("في انتظار الخدمة") ||
            lower.contains("очікування готовності сервісу") ||
            lower.contains("очікування запуску сервісу") ||
            lower.contains("ממתין למוכנות השירות") ||
            lower.contains("ממתין לשירות") ||
            lower.contains("menunggu perkhidmatan sedia") ||
            lower.contains("menunggu perkhidmatan") ||
            lower.contains("antigravity upstream not connected") ||
            lower.contains("language_server is not connected") ||
            lower.contains("language_server not connected") {
            let checks: [String]
            let resolvedReason: String
            if reason == "ls_access_denied" || lower.contains("ls_access_denied") || lower.contains("权限隔离") || lower.contains("權限隔離") || lower.contains("privilege") || lower.contains("権限分離") || lower.contains("権限の分離") || lower.contains("権限隔離") || lower.contains("権限不一致") || lower.contains("権限の不一致") || lower.contains("実行権限が一致していません") || lower.contains("分離実行") || lower.contains("yetki izolasyonu") || lower.contains("cách ly quyền") || lower.contains("권한 격리") || lower.contains("isolamento de privilégio") || lower.contains("privilégio") || lower.contains("изоляция прав") || lower.contains("несовпадение прав") || lower.contains("aislamiento de privilegios") || lower.contains("privilegios") || lower.contains("rechteisolation") || lower.contains("berechtigungsisolation") || lower.contains("isolation des privilèges") || lower.contains("isolation de privilèges") || lower.contains("isolasi hak akses") || lower.contains("isolasi izin") || lower.contains("การแยกสิทธิ์") || lower.contains("สิทธิ์ไม่ตรงกัน") || lower.contains("isolamento dei privilegi") || lower.contains("privilegi non corrispondenti") || lower.contains("izolacja uprawnień") || lower.contains("niezgodność uprawnień") || lower.contains("عزل الصلاحيات") || lower.contains("عدم تطابق الصلاحيات") || lower.contains("ізоляція прав") || lower.contains("невідповідність прав") || lower.contains("בידוד הרשאות") || lower.contains("אי-התאמת הרשאות") || lower.contains("pengasingan keistimewaan") || lower.contains("ketidakpadanan kebenaran") {
                resolvedReason = "ls_access_denied"
                checks = [
                    String(localized: "检测到电脑端 Antigravity 与 mgy 运行权限不一致（如管理员权限启动）"),
                    String(localized: "请用普通权限重启 Antigravity，或以相同权限重新启动 mgy 网关"),
                    String(localized: "重启完成后点击下方「重试」即可恢复")
                ]
            } else if reason == "ls_not_ready" || lower.contains("ls_not_ready") || lower.contains("等待服务就绪") || lower.contains("等待服務就緒") || lower.contains("warming up") || lower.contains("waiting for service") || lower.contains("起動処理") || lower.contains("servisin hazır olması") || lower.contains("chờ dịch vụ") || lower.contains("서비스 준비 대기") || lower.contains("aguardando o serviço") || lower.contains("aguardando serviço") || lower.contains("ожидание готовности сервиса") || lower.contains("ожидание запуска сервиса") || lower.contains("esperando a que el servicio") || lower.contains("esperando servicio") || lower.contains("warte auf dienst") || lower.contains("dienst startet") || lower.contains("en attente du service") || lower.contains("attente de disponibilité du service") || lower.contains("menunggu layanan siap") || lower.contains("menunggu layanan") || lower.contains("กำลังรอให้บริการพร้อม") || lower.contains("รอบริการพร้อม") || lower.contains("in attesa del servizio") || lower.contains("attesa avvio servizio") || lower.contains("oczekiwanie na usługę") || lower.contains("oczekiwanie na gotowość usługi") || lower.contains("بانتظار جاهزية الخدمة") || lower.contains("في انتظار الخدمة") || lower.contains("очікування готовності сервісу") || lower.contains("очікування запуску сервісу") || lower.contains("ממתין למוכנות השירות") || lower.contains("ממתין לשירות") || lower.contains("menunggu perkhidmatan sedia") || lower.contains("menunggu perkhidmatan") {
                resolvedReason = "ls_not_ready"
                checks = [
                    String(localized: "已检测到电脑端 Antigravity 进程，服务仍在初始化中"),
                    String(localized: "请确认电脑端 Antigravity 已登录账号并进入主工作区"),
                    String(localized: "等待几秒后点击「重试」")
                ]
            } else if reason == "cli_missing_csrf" || lower.contains("cli_missing_csrf") || lower.contains("--csrf_token") {
                resolvedReason = "cli_missing_csrf"
                checks = [
                    String(localized: "检测到电脑端手动启动了 agy，但未传入 --csrf_token 参数"),
                    String(localized: "推荐改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1 由网关自动托管"),
                    String(localized: "启动完成后点击下方「重试」即可连接")
                ]
            } else {
                resolvedReason = "antigravity_not_running"
                checks = [
                    String(localized: "电脑端 mgy 网关在线，但尚未检测到运行中的 Antigravity"),
                    String(localized: "请先在电脑上打开 Antigravity 并确认已登录进入主界面"),
                    String(localized: "如使用无头模式，请确认电脑端 agy 守护进程正在运行")
                ]
            }
            let allowLaunch = canLaunchUpstream && resolvedReason == "antigravity_not_running"
            return FriendlyErrorGuide(
                category: .upstreamNotConnected,
                severity: .warning,
                title: String(localized: "电脑端 Antigravity 未就绪"),
                summary: String(localized: "手机已连上电脑网关，但网关暂未连上电脑上的 Antigravity 服务。"),
                checks: checks,
                primaryAction: allowLaunch ? .launchUpstream : .retry,
                secondaryAction: allowLaunch ? .retry : .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true,
                canLaunchUpstream: allowLaunch,
                launchTarget: launchTarget,
                upstreamReason: resolvedReason
            )
        }

        // 3. Relay gateway_offline / relay_capacity_full / generic 503
        if code == "gateway_offline" || code == "relay_capacity_full" || statusCode == 503 {
            let isCapacity = code == "relay_capacity_full"
            return FriendlyErrorGuide(
                category: .gatewayOffline,
                severity: .critical,
                title: isCapacity ? String(localized: "中继节点当前繁忙") : String(localized: "电脑端 mgy 网关当前离线"),
                summary: isCapacity
                    ? String(localized: "当前远程中继节点连接数已满，请稍候重试或切换连接节点。")
                    : String(localized: "中继服务器未能联系到你电脑上运行的 mgy 网关进程。"),
                checks: isCapacity ? [
                    String(localized: "稍等 10 秒后点击重试，客户端会自动尝试切换到空闲节点"),
                    String(localized: "如果和电脑在同一 Wi-Fi，点击「智能重测端点」优先走局域网直连")
                ] : [
                    String(localized: "检查电脑是否已休眠、关机或断网"),
                    String(localized: "检查电脑上运行 mgy 的终端窗口是否被关掉了，重新执行 mgy 即可"),
                    String(localized: "建议在电脑上配置 mgy service 后台常驻，避免误关终端断连")
                ],
                primaryAction: .retry,
                secondaryAction: .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 4. Context overflow (may also arrive with HTTP 400)
        if code == "upstream_context_overflow" ||
            code == "context_overflow" ||
            lower.contains("context length") ||
            lower.contains("maximum context") ||
            lower.contains("context window") ||
            lower.contains("prompt is too long") ||
            lower.contains("token limit exceeded") {
            return FriendlyErrorGuide(
                category: .contextOverflow,
                severity: .warning,
                title: String(localized: "当前对话上下文已超出上限"),
                summary: String(localized: "历史消息和工具输出累积过长，模型无法继续接收新内容。"),
                checks: [
                    String(localized: "在当前对话发送 /compact 压缩历史上下文后继续"),
                    String(localized: "或者直接开启一个新会话继续任务，响应会更快更稳定")
                ],
                primaryAction: .newSession,
                secondaryAction: .dismiss,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 5. Attachment / image / slash command validation rejected (HTTP 400)
        if code == "invalid_attachments" || code == "invalid_image" || code == "invalid_slash_command" ||
            lower.contains("图片") && (lower.contains("损坏") || lower.contains("截断")) ||
            lower.contains("圖片") && (lower.contains("損壞") || lower.contains("截斷")) ||
            lower.contains("invalid_attachments") {
            let strippedReason = stripLeadingErrorCodeTag(cleanRaw)
            if ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(cleanRaw) {
                let copy = Self.localizedExpiredAttachmentCopy()
                return FriendlyErrorGuide(
                    category: .attachmentInvalid,
                    severity: .warning,
                    title: copy.title,
                    summary: !strippedReason.isEmpty ? "\(copy.summary)\n\(strippedReason)" : copy.summary,
                    checks: copy.checks,
                    primaryAction: .retry,
                    secondaryAction: .dismiss,
                    technicalDetail: techDetail,
                    showsLinkDiagnostics: false
                )
            }
            let reasonLine = !strippedReason.isEmpty && !strippedReason.lowercased().hasPrefix("http ") && strippedReason.lowercased() != code
                ? strippedReason
                : String(localized: "本条消息附带的图片、文件或斜杠命令未通过网关校验。")
            return FriendlyErrorGuide(
                category: .attachmentInvalid,
                severity: .warning,
                title: String(localized: "消息附件或格式未通过校验"),
                summary: reasonLine,
                checks: [
                    String(localized: "移除刚添加的图片或文件后，先发一句纯文本验证"),
                    String(localized: "如图片来自相册压缩或云端未下载完成，请重新选择原图再发"),
                    String(localized: "若使用了 /斜杠命令，请确认命令名称拼写正确")
                ],
                primaryAction: .dismiss,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 6. E2EE protocol / replay mismatch (HTTP 400 / 426)
        if code == "invalid_inner_request" ||
            code == "e2ee_replay_required" ||
            code == "e2ee_replay_invalid_id" ||
            code == "e2ee_required" ||
            statusCode == 426 {
            return FriendlyErrorGuide(
                category: .protocolMismatch,
                severity: .warning,
                title: String(localized: "客户端与网关版本不匹配"),
                summary: String(localized: "两端加密传输协议或字段版本存在差异，导致请求被网关拒绝。"),
                checks: [
                    String(localized: "在电脑终端运行 mgy update 将网关升级至最新版本并重启"),
                    String(localized: "确认手机端 Multigravity App 也已更新到最新版本"),
                    String(localized: "如升级后仍报错，可尝试在设置中重新扫码配对")
                ],
                primaryAction: .retry,
                secondaryAction: .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 6.5. Gateway local parameter validation errors (HTTP 400) — must classify BEFORE upstream requestRejected
        if gatewayValidationErrorCodes.contains(code) ||
            code == "gateway_validation" ||
            ((statusCode == 400 || statusCode == nil) && isLegacyGatewayValidationMessage(lower, code: code)) {
            let gwTitle = String(localized: "请求参数未通过网关校验")
            let detail = extractGatewayValidationDetail(from: cleanRaw, code: code, title: gwTitle)
            return FriendlyErrorGuide(
                category: .gatewayValidation,
                severity: .warning,
                title: gwTitle,
                summary: detail ?? String(localized: "已连上电脑端 mgy 网关，但本次请求参数未通过网关本地校验（非 Antigravity 上游拒绝）。"),
                checks: [
                    String(localized: "该错误由电脑端 mgy 网关本地参数校验拦截，并非 Antigravity 服务端拒绝"),
                    String(localized: "请检查当前操作的参数、名称或表单内容是否合法，或在电脑端运行 mgy update 升级网关后重试"),
                    String(localized: "可展开下方技术详情查看网关返回的具体错误码与说明")
                ],
                primaryAction: .dismiss,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 7. Generic HTTP 400 / ConnectRPC invalid_argument / failed_precondition
        if statusCode == 400 ||
            code == "upstream_invalid_argument" ||
            code == "upstream_failed_precondition" ||
            code == "invalid_cascade_id" ||
            lower.contains("invalid_argument") ||
            lower.contains("failed_precondition") ||
            lower.contains("bad request") {
            return FriendlyErrorGuide(
                category: .requestRejected,
                severity: .warning,
                title: String(localized: "当前请求被 Antigravity 拒绝"),
                summary: String(localized: "手机已连上电脑网关，但本次请求参数或当前对话状态未通过上游校验。"),
                checks: [
                    String(localized: "先「新建对话」发送一句纯文字测试（原对话上下文可能异常或超限）"),
                    String(localized: "检查是否切换了当前账号暂不支持的模型，可切回默认模型重试"),
                    String(localized: "若新建会话即报错，请检查对应工作区目录是否被移动/删除，或运行 mgy update 升级网关")
                ],
                primaryAction: .newSession,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 7b. Enterprise / Administrator policy restrictions (HTTP 403) — classify BEFORE bare 403 -> authExpired
        if code == "marketplace_disabled" ||
            code == "admin_policy_blocked" ||
            (statusCode == 403 && (
                lower.contains("marketplace_disabled") ||
                lower.contains("admin_policy_blocked") ||
                lower.contains("administrator") ||
                lower.contains("policy") ||
                lower.contains("禁用插件市场") ||
                lower.contains("停用外掛市場") ||
                lower.contains("管理者")
            )) {
            let strippedDetail = stripLeadingErrorCodeTag(cleanRaw)
            let summaryLine = (!strippedDetail.isEmpty && !strippedDetail.lowercased().hasPrefix("http ") && strippedDetail.lowercased() != code)
                ? strippedDetail
                : String(localized: "当前组织或管理员策略已限制该功能访问。")
            return FriendlyErrorGuide(
                category: .policyBlocked,
                severity: .warning,
                title: String(localized: "管理员策略已限制此功能"),
                summary: summaryLine,
                checks: [
                    String(localized: "该限制由账号所属组织管理员策略下发，并非设备配对失效"),
                    String(localized: "如需启用请联系管理员，或切换其他不受限制的账号")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 7c. File / directory access restricted (HTTP 403) — classify BEFORE bare 403 -> authExpired
        if code == "file_access_restricted" ||
            lower.contains("access to file is restricted") ||
            lower.contains("forbidden log path") ||
            (statusCode == 403 && (
                lower.contains("file_access_restricted") ||
                lower.contains("不在允许访问的目录") ||
                lower.contains("不在允許存取的目錄") ||
                lower.contains("path escapes allowlisted")
            )) {
            return FriendlyErrorGuide(
                category: .fileAccessRestricted,
                severity: .warning,
                title: String(localized: "文件访问受限"),
                summary: String(localized: "电脑端网关基于安全目录限制拒绝访问该文件（并非设备配对失效）。"),
                checks: [
                    String(localized: "确认该文件位于当前项目工作区、用户主目录或临时目录内，且不属于敏感密钥/配置文件"),
                    String(localized: "若电脑为 Windows 且文件路径含盘符（如 D:\\），请在电脑终端运行 mgy update 升级网关并重启"),
                    String(localized: "如在环境变量中配置了 ALLOWED_WORKSPACE_ROOTS，请确认目标目录已加入白名单")
                ],
                primaryAction: .dismiss,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 7d. Cloudflare Access Service Token rejected / redirected (HTTP 302 / 403 / edge 401) — classify BEFORE authExpired
        if code == "cf_access_rejected" ||
            lower.contains("cf_access_rejected") ||
            lower.contains("cloudflareaccess.com") ||
            lower.contains("/cdn-cgi/access/") ||
            lower.contains("cloudflare access") {
            return FriendlyErrorGuide(
                category: .cfAccessRejected,
                severity: .critical,
                title: String(localized: "Cloudflare Access 鉴权未通过"),
                summary: String(localized: "自定义域名已启用 Cloudflare Access 保护，本次请求被边缘层拦截（非 Multigravity 设备配对失效）。"),
                checks: [
                    String(localized: "前往「设置 → 网络 → 自定义 → Cloudflare Access」核对或更新 CF-Access-Client-Id 与 Client-Secret"),
                    String(localized: "确认 Cloudflare Zero Trust 的 Access Policy 已放行该 Service Token（失效或策略拒绝可能表现为相同报错）"),
                    String(localized: "若与电脑在同一局域网，可先切回局域网直连或点击重试")
                ],
                primaryAction: .openSettings,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 8. Auth / permission expired (HTTP 401 / 403)
        if statusCode == 401 || statusCode == 403 ||
            code == "upstream_auth_expired" ||
            code == "e2ee_decrypt_failed" ||
            code == "e2ee_open_decrypt_failed" ||
            code == "unknown_e2ee_device" ||
            code == "invalid_auth" ||
            lower.contains("unauthorized") ||
            lower.contains("unauthenticated") ||
            lower.contains("invalid_grant") {
            let isUpstreamAuth = code == "upstream_auth_expired" || lower.contains("invalid_grant") || lower.contains("unauthenticated")
            return FriendlyErrorGuide(
                category: .authExpired,
                severity: .critical,
                title: isUpstreamAuth ? String(localized: "电脑端 Antigravity 登录状态已失效") : String(localized: "设备连接凭证已失效"),
                summary: isUpstreamAuth
                    ? String(localized: "电脑端 Antigravity 账号授权已过期，上游模型接口拒绝访问。")
                    : String(localized: "当前手机的配对凭证已被撤销，或与电脑端加密密钥不一致。"),
                checks: isUpstreamAuth ? [
                    String(localized: "请在电脑上打开 Antigravity 重新登录或刷新账号授权"),
                    String(localized: "确认电脑系统时间准确，随后返回手机点击重试")
                ] : [
                    String(localized: "检查是否在电脑端移除了当前设备，或重置过网关配置"),
                    String(localized: "在电脑终端运行 mgy pair 生成新二维码，并在设置中重新扫码配对"),
                    String(localized: "确认手机与电脑的系统时间误差不超过 5 分钟")
                ],
                primaryAction: isUpstreamAuth ? .retry : .openSettings,
                secondaryAction: isUpstreamAuth ? .openSettings : .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 8b. File not found (HTTP 404 [file_not_found] / [hub_file_not_found_nodes])
        if code == "file_not_found" ||
            code == "hub_file_not_found_nodes" ||
            (statusCode == 404 && (
                lower.contains("file_not_found") ||
                lower.contains("hub_file_not_found_nodes") ||
                lower.contains("file not found") ||
                lower.contains("找不到该文件") ||
                lower.contains("找不到該檔案") ||
                lower.contains("文件不存在") ||
                lower.contains("檔案不存在")
            )) {
            return FriendlyErrorGuide(
                category: .fileNotFound,
                severity: .warning,
                title: String(localized: "未找到目标文件"),
                summary: String(localized: "目标文件在电脑端不存在，可能已被移动、清理，或属于其他会话/离线设备。"),
                checks: [
                    String(localized: "确认该文件在电脑原路径下仍然存在，未被删除、重命名或清理"),
                    String(localized: "若跨会话或多设备 Hub 访问其他电脑上的文件，请确认目标设备在线并运行 mgy update 升级网关")
                ],
                primaryAction: .retry,
                secondaryAction: .dismiss,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 9. Not found (HTTP 404)
        if statusCode == 404 || code == "upstream_not_found" || code == "unknown_host" || lower.contains("trajectory has been deleted") {
            return FriendlyErrorGuide(
                category: .notFound,
                severity: .warning,
                title: String(localized: "未找到目标会话或接口"),
                summary: String(localized: "该对话可能已在电脑端被删除，或电脑端网关版本较旧暂不支持此接口。"),
                checks: [
                    String(localized: "返回会话列表下拉刷新，确认该对话是否仍存在"),
                    String(localized: "若使用新功能时报错，请在电脑运行 mgy update 升级网关")
                ],
                primaryAction: .retry,
                secondaryAction: .newSession,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10. Payload too large (HTTP 413)
        let isRelay64Limit = code == "relay_response_too_large" ||
            lower.contains("relay_response_too_large") ||
            lower.contains("超过中继 64mb") ||
            lower.contains("超过中继 64 mb") ||
            lower.contains("超過中繼 64mb") ||
            lower.contains("超過中繼 64 mb") ||
            lower.contains("64mb relay") ||
            lower.contains("64 mb relay") ||
            lower.contains("当前通过中继连接，单文件上限 64mb") ||
            lower.contains("vượt giới hạn 64mb") ||
            lower.contains("vượt quá giới hạn 64mb") ||
            lower.contains("giới hạn relay 64mb") ||
            lower.contains("giới hạn 64mb") ||
            lower.contains("릴레이 64mb") ||
            lower.contains("릴레이 64 mb") ||
            lower.contains("64mb 제한") ||
            lower.contains("64 mb 제한") ||
            lower.contains("limite de 64mb") ||
            lower.contains("limite de 64 mb") ||
            lower.contains("64mb do relay") ||
            lower.contains("64 mb do relay") ||
            lower.contains("excede 64mb") ||
            lower.contains("excede 64 mb") ||
            lower.contains("リレー 64mb") ||
            lower.contains("リレー64mb") ||
            lower.contains("64mb 制限") ||
            lower.contains("64mb上限") ||
            lower.contains("64mb sınırı") ||
            lower.contains("64 mb sınırı") ||
            lower.contains("лимит relay 64") ||
            lower.contains("лимит релея") ||
            lower.contains("лимит 64 мб") ||
            lower.contains("превышает 64") ||
            lower.contains("límite de 64") ||
            lower.contains("supera los 64") ||
            (lower.contains("64") && (lower.contains("реле") || lower.contains("ретрансляц") || lower.contains("relé") || lower.contains("retransmis") || lower.contains("relais") || lower.contains("relay") || lower.contains("รีเลย์"))) ||
            lower.contains("limite de 64 mo") ||
            lower.contains("dépasse 64 mo") ||
            lower.contains("batas 64 mb") ||
            lower.contains("batas 64mb") ||
            lower.contains("melebihi 64") ||
            lower.contains("เกินขีดจำกัด 64") ||
            lower.contains("เกิน 64 mb") ||
            lower.contains("limite di 64 mb") ||
            lower.contains("supera i 64 mb") ||
            lower.contains("limit 64 mb") ||
            lower.contains("przekracza 64 mb") ||
            lower.contains("يتجاوز 64") ||
            lower.contains("حد 64") ||
            lower.contains("перевищує 64") ||
            lower.contains("ліміт 64") ||
            lower.contains("חריגה ממגבלת 64") ||
            lower.contains("מגבלת 64") ||
            lower.contains("had 64 mb") ||
            lower.contains("had 64mb") ||
            lower.contains("64-mb-limit") ||
            lower.contains("64 mb-limit") ||
            lower.contains("64mb-limit") ||
            lower.contains("relay 64mb")
        if isRelay64Limit {
            return FriendlyErrorGuide(
                category: .payloadTooLarge,
                severity: .warning,
                title: String(localized: "文件超过中继 64MB 限制"),
                summary: String(localized: "Multigravity 的免费中继节点带宽资源有限，由全体用户共同使用。为了避免大视频或大压缩包把中继通道打满、拖慢其他用户的消息响应，中继单文件上限设为 64 MB，感谢理解。"),
                checks: [
                    String(localized: "免费中继带宽由大家共享，超 64MB 文件请走局域网直连"),
                    String(localized: "外出需频繁传大文件时，可通过 Tailscale / ZeroTier 等方式直连电脑网关"),
                    String(localized: "也可直接在电脑端本地查看该文件，或让 Agent 压缩后再下载")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        if statusCode == 413 || code == "payload_too_large" || code == "too_large" || code == "preview_limit_exceeded" || code == "download_limit_exceeded" || lower.contains("too large") {
            let customSummary: String? = {
                guard code == "preview_limit_exceeded" || code == "download_limit_exceeded" else { return nil }
                if cleanRaw.hasPrefix("{"),
                   let data = cleanRaw.data(using: .utf8),
                   let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                   let msg = obj["message"] as? String {
                    let t = msg.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !t.isEmpty { return t }
                }
                let stripped = stripLeadingErrorCodeTag(cleanRaw)
                if !stripped.isEmpty, stripped.lowercased() != code {
                    return stripped
                }
                return nil
            }()
            return FriendlyErrorGuide(
                category: .payloadTooLarge,
                severity: .warning,
                title: String(localized: "文件或请求体积超出上限"),
                summary: customSummary ?? String(localized: "远程加密中继单次传输上限 64MB，局域网直连最高支持 200MB。"),
                checks: customSummary != nil ? [] : [
                    String(localized: "请压缩文件、分批发送，或减少单条消息携带的图片数量"),
                    String(localized: "如在电脑同一 Wi-Fi 下，切换为局域网直连后再传输大文件")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10b. Personal Gemini API Key error (Antigravity 2.39.0: surface real API error directly)
        if code == "gemini_api_key_error" ||
            lower.contains("api_key_invalid") ||
            lower.contains("api key not valid") ||
            lower.contains("invalid api key") ||
            lower.contains("generativelanguage.googleapis.com") {
            return FriendlyErrorGuide(
                category: .apiKeyError,
                severity: .critical,
                title: String(localized: "Gemini API 密钥请求失败"),
                summary: rawMessage.isEmpty
                    ? String(localized: "个人 Gemini API Key 调用失败，请检查密钥有效性与计费配额。")
                    : rawMessage,
                checks: [
                    String(localized: "前往 Antigravity 桌面端设置检查或重新填写个人密钥"),
                    String(localized: "确认对应 Google AI Studio 项目的计费与配额状态正常")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10c. Rolling 5-hour usage limit (Antigravity 2.39.0: show reset guidance instead of upgrade prompt)
        if code == "upstream_five_hour_limit" ||
            lower.contains("5-hour") ||
            lower.contains("5 hour") ||
            lower.contains("five-hour") {
            return FriendlyErrorGuide(
                category: .rollingLimit5h,
                severity: .warning,
                title: String(localized: "已达 5 小时滚动使用上限"),
                summary: String(localized: "当前模型组已触及 5 小时滚动额度上限，等待窗口重置或切换其他可用模型即可继续。"),
                checks: [
                    String(localized: "前往额度面板查看 5 小时窗口重置倒计时"),
                    String(localized: "临时切换其他模型分组或启用个人 Gemini API Key")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10d. Daily voice dictation limit (Antigravity 2.40.0)
        if code == "dictation_daily_limit" ||
            lower.contains("daily voice dictation limit") ||
            lower.contains("voice dictation limit") ||
            lower.contains("dictation limit reached") ||
            lower.contains("今日语音听写额度已达上限") ||
            lower.contains("今日語音聽寫額度已達上限") ||
            lower.contains("本日の音声入力の上限") {
            return FriendlyErrorGuide(
                category: .rateLimited,
                severity: .warning,
                title: String(localized: "今日语音听写额度已达上限"),
                summary: String(localized: "当前账号今日的语音听写配额已用完，明天会自动重置。"),
                checks: [
                    String(localized: "可先改用系统键盘语音听写或文字输入继续对话"),
                    String(localized: "等待次日额度自动重置后再试")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10e. Transient voice dictation rate limit or concurrent-session busy state
        if code == "dictation_rate_limited" ||
            code == "dictation_busy" ||
            lower.contains("voice dictation is temporarily rate-limited") ||
            lower.contains("voice dictation is busy or another session is active") ||
            lower.contains("语音听写触发频率限制") ||
            lower.contains("語音聽寫觸發頻率限制") ||
            lower.contains("语音听写暂时繁忙") ||
            lower.contains("語音聽寫暫時忙碌") {
            return FriendlyErrorGuide(
                category: .rateLimited,
                severity: .warning,
                title: localizedDictationRateLimitedTitle(),
                summary: cleanRaw.isEmpty ? localizedDictationRateLimitedTitle() : cleanRaw,
                checks: [
                    String(localized: "等待 3~5 秒后点击重试即可恢复"),
                    String(localized: "可先改用系统键盘语音听写或文字输入继续对话")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 10f. E2EE decrypt failure temporary protection (HTTP 429 e2ee_decrypt_rate_limited)
        // Must run BEFORE generic HTTP 429 model rate-limit branch so users never mistake it for model quota exhaustion.
        if code == "e2ee_decrypt_rate_limited" ||
            lower.contains("e2ee_decrypt_rate_limited") {
            return FriendlyErrorGuide(
                category: .rateLimited,
                severity: .warning,
                title: String(localized: "端到端加密触发临时保护"),
                summary: String(localized: "电脑端网关在 1 分钟内收到过多无法解密的加密请求，已临时暂停该链路约 60 秒（非模型额度受限）。"),
                checks: [
                    String(localized: "先暂停手动重试，等待约 60 秒冷却窗口自动解除后再试"),
                    String(localized: "检查电脑端是否重置过网关配置、移除了当前设备，或存在旧密钥未同步"),
                    String(localized: "若冷却后仍持续报错，请在电脑终端运行 mgy pair 生成新二维码并重新扫码配对")
                ],
                primaryAction: .openSettings,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 11. Rate limited / quota exhausted (HTTP 429)
        if statusCode == 429 ||
            code == "upstream_rate_limited" ||
            code == "tunnel_busy" ||
            code == "tunnel_ip_busy" ||
            code == "tunnel_rate_limited" ||
            code == "tunnel_quota_exceeded" ||
            code == "e2ee_rpc_busy" ||
            code == "ws_handshake_busy" ||
            lower.contains("resource has been exhausted") ||
            lower.contains("rate limit") ||
            lower.contains("quota exceeded") {
            if code == "tunnel_quota_exceeded" {
                return FriendlyErrorGuide(
                    category: .rateLimited,
                    severity: .warning,
                    title: String(localized: "公网中继 24 小时流量已达上限"),
                    summary: String(localized: "当前隧道或所在出口 IP 在过去 24 小时内通过免费公网中继传输的数据已触及防滥用硬顶，系统已临时限流保护节点。"),
                    checks: [
                        String(localized: "手机与电脑连入同一局域网 Wi-Fi 直连，完全不走公网中继流量"),
                        String(localized: "等待滚动 24 小时窗口自动释放后重试，或参考文档部署自建中继")
                    ],
                    primaryAction: .dismiss,
                    secondaryAction: nil,
                    technicalDetail: techDetail,
                    showsLinkDiagnostics: true
                )
            }
            let isTunnelBusy = code == "tunnel_busy" ||
                code == "tunnel_ip_busy" ||
                code == "tunnel_rate_limited" ||
                code == "e2ee_rpc_busy" ||
                code == "ws_handshake_busy"
            return FriendlyErrorGuide(
                category: .rateLimited,
                severity: .warning,
                title: isTunnelBusy ? String(localized: "中继通道并发已满") : String(localized: "请求过于频繁或模型额度受限"),
                summary: isTunnelBusy
                    ? String(localized: "当前中继链路瞬时并发请求过多，请稍后再试。")
                    : String(localized: "当前模型的调用频率或配额已触及限制。"),
                checks: isTunnelBusy ? [
                    String(localized: "等待 3~5 秒后点击重试即可恢复")
                ] : [
                    String(localized: "稍等片刻后重新发送"),
                    String(localized: "在聊天页切换其他可用模型，或前往额度面板检查当前账号余量")
                ],
                primaryAction: .retry,
                secondaryAction: .dismiss,
                technicalDetail: techDetail,
                showsLinkDiagnostics: false
            )
        }

        // 11.5. Upstream model stream idle timeout / upstream model API network errors
        // Must run BEFORE generic HTTP 5xx gatewayTimeout and local TLS / networkUnavailable
        // so Antigravity <-> cloud model stream failures never blame local port 58900 / LAN reachability.
        if hasUpstreamStreamTimeoutSignal(lower, statusCode: statusCode, code: code) {
            return upstreamStreamTimeoutGuide(technicalDetail: techDetail)
        }
        if hasUpstreamModelNetworkSignal(lower, statusCode: statusCode, code: code) {
            return upstreamModelNetworkGuide(technicalDetail: techDetail)
        }

        // 12. Gateway / Upstream timeout or bad gateway (HTTP 500 / 502 / 504 / 52x)
        if let sc = statusCode, (sc == 500 || sc == 502 || sc == 504 || (520...524).contains(sc)) ||
            code == "gateway_unreachable" || code == "upstream_proxy_error" {
            return FriendlyErrorGuide(
                category: .gatewayTimeout,
                severity: .warning,
                title: String(localized: "网关响应超时或链路波动"),
                summary: String(localized: "请求已发出，但电脑端网关或 Antigravity 未能在限定时间内返回正常响应。"),
                checks: [
                    String(localized: "先点击「重试」，网络瞬断或节点切换通常可立即恢复"),
                    String(localized: "检查电脑上 Antigravity 是否处于卡死、更新重启或高负载状态"),
                    String(localized: "可使用下方「一键链路自检」快速定位具体中断环节")
                ],
                primaryAction: .retry,
                secondaryAction: .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // 13. Local network / SSL / DNS / timeout errors
        if lower.contains("ssl") ||
            lower.contains("tls") ||
            lower.contains("certificate") ||
            lower.contains("握手失败") ||
            lower.contains("交握失敗") ||
            lower.contains("ハンドシェイク") ||
            lower.contains("el sıkışma") ||
            lower.contains("bắt tay") ||
            lower.contains("핸드셰이크") ||
            lower.contains("handshake") ||
            lower.contains("证书") ||
            (lower.contains("憑證") &&
             !lower.contains("登入憑證") &&
             !lower.contains("憑證庫") &&
             !lower.contains("憑證管理") &&
             !lower.contains("配對憑證")) ||
            lower.contains("証明書") ||
            lower.contains("sertifika") ||
            lower.contains("chứng chỉ") ||
            lower.contains("인증서") ||
            lower.contains("certificado") ||
            lower.contains("сертификат") ||
            lower.contains("рукопожати") ||
            lower.contains("zertifikat") ||
            lower.contains("certificat") ||
            lower.contains("sertifikat") ||
            lower.contains("ใบรับรอง") ||
            lower.contains("certificato") ||
            lower.contains("certyfikat") ||
            lower.contains("شهادة") ||
            lower.contains("сертифікат") ||
            lower.contains("תעודת") ||
            lower.contains("אישור אבטחה") ||
            lower.contains("sijil") {
            return FriendlyErrorGuide(
                category: .networkUnavailable,
                severity: .critical,
                title: String(localized: "安全连接（TLS/SSL）握手失败"),
                summary: String(localized: "客户端与目标服务器未能建立安全连接，可能是协议填错或代理证书干扰。"),
                checks: [
                    String(localized: "局域网直连默认使用 http://，请检查手动填写的地址是否误填了 https://"),
                    String(localized: "若使用自建 HTTPS 端点，请检查 TLS 证书是否有效且未过期"),
                    String(localized: "检查手机端代理/VPN 是否对局域网地址进行了错误劫持")
                ],
                primaryAction: .openSettings,
                secondaryAction: .retry,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        if isNetworkError ||
            lower.contains("timed out") ||
            lower.contains("timeout") ||
            lower.contains("offline") ||
            lower.contains("could not connect") ||
            lower.contains("cannot find host") ||
            lower.contains("network") ||
            lower.contains("connection refused") ||
            lower.contains("connection reset") ||
            lower.contains("网络连接失败") ||
            lower.contains("網路連線失敗") ||
            lower.contains("无法连接") ||
            lower.contains("無法連線") ||
            lower.contains("超时") ||
            lower.contains("逾時") ||
            lower.contains("離線") ||
            lower.contains("タイムアウト") ||
            lower.contains("オフライン") ||
            lower.contains("ネットワーク") ||
            lower.contains("接続できません") ||
            lower.contains("zaman aşımı") ||
            lower.contains("çevrimdışı") ||
            lower.contains("bağlanılamadı") ||
            lower.contains("hết thời gian") ||
            lower.contains("quá thời gian") ||
            lower.contains("ngoại tuyến") ||
            lower.contains("không thể kết nối") ||
            lower.contains("kết nối mạng") ||
            lower.contains("시간 초과") ||
            lower.contains("오프라인") ||
            lower.contains("연결할 수 없") ||
            lower.contains("네트워크") ||
            lower.contains("tempo esgotado") ||
            lower.contains("tempo limite") ||
            lower.contains("sem conexão") ||
            lower.contains("não foi possível conectar") ||
            lower.contains("время ожидания") ||
            lower.contains("нет подключения") ||
            lower.contains("не удалось подключиться") ||
            lower.contains("tiempo agotado") ||
            lower.contains("sin conexión") ||
            lower.contains("no se pudo conectar") ||
            lower.contains("zeitüberschreitung") ||
            lower.contains("keine verbindung") ||
            lower.contains("verbindung fehlgeschlagen") ||
            lower.contains("délai dépassé") ||
            lower.contains("hors ligne") ||
            lower.contains("connexion impossible") ||
            lower.contains("impossible de se connecter") ||
            lower.contains("waktu habis") ||
            lower.contains("luring") ||
            lower.contains("tidak dapat terhubung") ||
            lower.contains("koneksi terputus") ||
            lower.contains("หมดเวลา") ||
            lower.contains("ออฟไลน์") ||
            lower.contains("ไม่สามารถเชื่อมต่อ") ||
            lower.contains("เชื่อมต่อไม่ได้") ||
            lower.contains("tempo scaduto") ||
            lower.contains("impossibile connettersi") ||
            lower.contains("connessione non riuscita") ||
            lower.contains("przekroczono limit czasu") ||
            lower.contains("upłynął limit czasu") ||
            lower.contains("nie można się połączyć") ||
            lower.contains("brak połączenia") ||
            lower.contains("انتهت مهلة") ||
            lower.contains("تعذر الاتصال") ||
            lower.contains("غير متصل") ||
            lower.contains("час очікування") ||
            lower.contains("немає з’єднання") ||
            lower.contains("не вдалося підключитися") ||
            lower.contains("פג תוקף הזמן") ||
            lower.contains("לא ניתן להתחבר") ||
            lower.contains("לא מקוון") ||
            lower.contains("tamat masa") ||
            lower.contains("luar talian") ||
            lower.contains("tidak dapat menyambung") ||
            lower.contains("sambungan terputus") {
            return FriendlyErrorGuide(
                category: .networkUnavailable,
                severity: .critical,
                title: String(localized: "网络连接中断或超时"),
                summary: String(localized: "手机当前未能连通目标网关，可能是本地网络切换、代理规则或电脑端不可达。"),
                checks: [
                    String(localized: "确认手机网络正常；如使用局域网 IP 连接，需确保与电脑在同一 Wi-Fi"),
                    String(localized: "检查手机或电脑的 VPN / 代理是否拦截了局域网或中继域名"),
                    String(localized: "点击下方「一键链路自检」查看断在哪一跳")
                ],
                primaryAction: .retry,
                secondaryAction: .openSettings,
                technicalDetail: techDetail,
                showsLinkDiagnostics: true
            )
        }

        // Fallback generic
        return FriendlyErrorGuide(
            category: .generic,
            severity: .warning,
            title: String(localized: "操作未能完成"),
            summary: cleanRaw.isEmpty ? String(localized: "发生了未知异常，请稍后重试。") : cleanRaw,
            checks: [
                String(localized: "先点击重试确认是否为偶发波动"),
                String(localized: "如问题持续出现，可展开下方技术详情并复制反馈")
            ],
            primaryAction: .retry,
            secondaryAction: .openSettings,
            technicalDetail: techDetail,
            showsLinkDiagnostics: statusCode != nil
        )
    }

    /// Diagnoses an in-chat Agent execution error bubble (non-overflow). Returns `nil` if unknown
    /// so unknown errors keep the standard compact monospace card.
    public static func diagnoseChatBubbleError(errorKind: String?, content: String) -> FriendlyErrorGuide? {
        let kind = (errorKind ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let lower = content.lowercased()
        let tech = sanitizeSnippet(content)

        if kind == "rate_limited" ||
            lower.contains("429") ||
            lower.contains("resource has been exhausted") ||
            lower.contains("resource_exhausted") ||
            lower.contains("rate limit") ||
            lower.contains("quota exceeded") {
            return FriendlyErrorGuide(
                category: .rateLimited,
                severity: .warning,
                title: String(localized: "模型触发限流或配额不足"),
                summary: String(localized: "当前模型调用频率受限或额度已耗尽。"),
                checks: [
                    String(localized: "稍等片刻后重试，或切换其他可用模型继续"),
                    String(localized: "可在配额面板查看当前账号剩余额度与重置时间")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: tech,
                showsLinkDiagnostics: false
            )
        }

        if kind == "auth_expired" ||
            lower.contains("unauthenticated") ||
            lower.contains("invalid_grant") ||
            lower.contains("token expired") ||
            lower.contains("401 unauthorized") ||
            lower.contains("http 401") {
            return FriendlyErrorGuide(
                category: .authExpired,
                severity: .critical,
                title: String(localized: "电脑端模型账号授权已失效"),
                summary: String(localized: "上游模型返回未认证错误，需要在电脑端刷新登录状态。"),
                checks: [
                    String(localized: "在电脑上打开 Antigravity 检查账号登录状态或重新登录"),
                    String(localized: "确认电脑网络代理可正常访问上游服务后重试")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: tech,
                showsLinkDiagnostics: false
            )
        }

        if kind == "invalid_request" ||
            lower.contains("http 400") ||
            lower.contains("status 400") ||
            lower.contains("400 bad request") ||
            lower.contains("invalid_argument") ||
            lower.contains("failed_precondition") ||
            lower.contains("thought_signature") ||
            lower.contains("unsupported model") {
            return FriendlyErrorGuide(
                category: .requestRejected,
                severity: .warning,
                title: String(localized: "上游模型拒绝了本次请求（HTTP 400）"),
                summary: String(localized: "常见于中途切换了不兼容模型、对话历史包含异常工具块/图片或上下文损坏。"),
                checks: [
                    String(localized: "建议「开启新会话」继续，或撤销上一条消息后重试"),
                    String(localized: "若刚切换过模型，请切回原模型或默认模型再试"),
                    String(localized: "若刚发送过图片/附件，请去掉后发纯文字测试")
                ],
                primaryAction: .newSession,
                secondaryAction: nil,
                technicalDetail: tech,
                showsLinkDiagnostics: false
            )
        }

        if kind == "upstream_overloaded" ||
            lower.contains("529") ||
            lower.contains("overloaded") ||
            lower.contains("service unavailable") ||
            lower.contains("http 503") ||
            lower.contains("http 502") ||
            lower.contains("http 500") {
            return FriendlyErrorGuide(
                category: .upstreamOverloaded,
                severity: .warning,
                title: String(localized: "上游模型服务暂时拥堵或异常"),
                summary: String(localized: "云端模型接口当前繁忙，并非手机端配置问题。"),
                checks: [
                    String(localized: "稍等 10~30 秒后重新发送即可"),
                    String(localized: "如果持续报错，可临时切换到其他模型继续工作")
                ],
                primaryAction: .dismiss,
                secondaryAction: nil,
                technicalDetail: tech,
                showsLinkDiagnostics: false
            )
        }

        if kind == "upstream_stream_timeout" ||
            lower.contains("stream idle timeout") ||
            lower.contains("context deadline exceeded") {
            return upstreamStreamTimeoutGuide(technicalDetail: tech)
        }

        if kind == "network_error" ||
            kind == "upstream_model_network" ||
            lower.contains("connection refused") ||
            lower.contains("dial tcp") ||
            lower.contains("tls handshake timeout") ||
            lower.contains("connection reset") ||
            lower.contains(": eof") ||
            lower.hasSuffix(" eof") ||
            lower.contains("unexpected eof") ||
            lower.contains("no such host") ||
            lower.contains("network error") {
            return upstreamModelNetworkGuide(technicalDetail: tech)
        }

        return nil
    }

    /// Diagnoses an error displayed in chat banners, troubleshoot sheets, or empty-chat error views.
    /// When `isTrajectoryError` is true (or `errorKind` is provided), prefers `diagnoseChatBubbleError`
    /// so upstream model execution errors never masquerade as local phone-to-gateway transport failures,
    /// while preserving iOS version metadata in `FriendlyErrorGuide.technicalDetail`.
    public static func diagnoseChatError(
        message: String,
        isTrajectoryError: Bool = false,
        errorKind: String? = nil,
        action: String? = nil
    ) -> FriendlyErrorGuide {
        let trimmed = message.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedKind = (errorKind ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if isTrajectoryError || !normalizedKind.isEmpty,
           let bubbleGuide = diagnoseChatBubbleError(errorKind: normalizedKind.isEmpty ? nil : normalizedKind, content: trimmed) {
            let detail = buildTechnicalDetail(
                statusCode: extractHTTPStatusCode(from: trimmed),
                code: normalizedKind,
                action: action,
                raw: sanitizeSnippet(trimmed)
            )
            return FriendlyErrorGuide(
                category: bubbleGuide.category,
                severity: bubbleGuide.severity,
                title: bubbleGuide.title,
                summary: bubbleGuide.summary,
                checks: bubbleGuide.checks,
                primaryAction: bubbleGuide.primaryAction,
                secondaryAction: bubbleGuide.secondaryAction,
                technicalDetail: detail,
                showsLinkDiagnostics: bubbleGuide.showsLinkDiagnostics,
                canLaunchUpstream: bubbleGuide.canLaunchUpstream,
                launchTarget: bubbleGuide.launchTarget,
                upstreamReason: bubbleGuide.upstreamReason
            )
        }
        return diagnose(message: trimmed, action: action)
    }

    private static func isUpstreamModelApiError(_ lower: String) -> Bool {
        lower.contains("api error (attempt") ||
            lower.contains("api error:") ||
            lower.contains("api error：") ||
            lower.contains("streamgeneratecontent") ||
            lower.contains("cloudcode-pa.googleapis.com") ||
            lower.contains("oauth2.googleapis.com") ||
            lower.contains("generativelanguage.googleapis.com")
    }

    private static func hasUpstreamStreamTimeoutSignal(_ lower: String, statusCode: Int?, code: String) -> Bool {
        if code == "upstream_stream_timeout" { return true }
        if code == "gateway_unreachable" || code == "upstream_proxy_error" { return false }
        if lower.contains("stream idle timeout") { return true }
        if lower.contains("上游模型流式响应超时") { return true }
        if isUpstreamModelApiError(lower) &&
            (lower.contains("context deadline exceeded") ||
                lower.contains("deadline exceeded") ||
                lower.contains("stream idle") ||
                lower.contains("stream timeout")) {
            return true
        }
        if statusCode == nil && code.isEmpty &&
            lower.contains("request failed:") &&
            lower.contains("context deadline exceeded") {
            return true
        }
        return false
    }

    private static func hasUpstreamModelNetworkSignal(_ lower: String, statusCode: Int?, code: String) -> Bool {
        if code == "upstream_model_network" { return true }
        if code == "gateway_unreachable" || code == "upstream_proxy_error" { return false }
        if lower.contains("电脑端访问模型网络异常") { return true }
        guard isUpstreamModelApiError(lower) else { return false }
        return lower.contains("timeout") ||
            lower.contains("timed out") ||
            lower.contains("connection refused") ||
            lower.contains("dial tcp") ||
            lower.contains("tls handshake") ||
            lower.contains("connection reset") ||
            lower.contains(": eof") ||
            lower.hasSuffix(" eof") ||
            lower.contains("unexpected eof") ||
            lower.contains("no such host") ||
            lower.contains("network error") ||
            lower.contains("broken pipe")
    }

    private static func upstreamStreamTimeoutGuide(technicalDetail: String) -> FriendlyErrorGuide {
        FriendlyErrorGuide(
            category: .upstreamStreamTimeout,
            severity: .warning,
            title: String(localized: "上游模型流式响应超时"),
            summary: String(localized: "设备与电脑端网关连接正常，但电脑端 Antigravity 等待云端模型流式输出超时。"),
            checks: [
                String(localized: "检查电脑端网络与代理设置（使用代理时建议开启 TUN 模式或切换更稳定节点后重试）"),
                String(localized: "若当前对话较长或推理档位较高，建议发送 /compact、拆小上下文、降低推理档位或开启新会话"),
                String(localized: "确认电脑未进入休眠或网络切换状态")
            ],
            primaryAction: .retry,
            secondaryAction: .newSession,
            technicalDetail: technicalDetail,
            showsLinkDiagnostics: false
        )
    }

    private static func upstreamModelNetworkGuide(technicalDetail: String) -> FriendlyErrorGuide {
        FriendlyErrorGuide(
            category: .upstreamModelNetwork,
            severity: .warning,
            title: String(localized: "电脑端访问模型网络异常"),
            summary: String(localized: "电脑上的 Antigravity 连接云端模型接口超时或被中断。"),
            checks: [
                String(localized: "检查电脑端网络与代理节点是否可用（如切换节点后重试）"),
                String(localized: "确认电脑未进入休眠或网络切换状态")
            ],
            primaryAction: .retry,
            secondaryAction: .dismiss,
            technicalDetail: technicalDetail,
            showsLinkDiagnostics: false
        )
    }

    // MARK: - Helpers

    private static let httpStatusRegexes: [NSRegularExpression] = [
        #"(?i)\bHTTP\s+(\d{3})\b"#,
        #"\((\d{3})\)"#,
        #"(?i)status(?:Code)?[=:\s]+(\d{3})"#
    ].compactMap { try? NSRegularExpression(pattern: $0) }

    private static func extractHTTPStatusCode(from text: String) -> Int? {
        let fullRange = NSRange(text.startIndex..., in: text)
        for regex in httpStatusRegexes {
            if let match = regex.firstMatch(in: text, range: fullRange),
               match.numberOfRanges > 1,
               let range = Range(match.range(at: 1), in: text),
               let code = Int(text[range]),
               (400...599).contains(code) {
                return code
            }
        }
        return nil
    }

    private static func hasWordToken(_ lower: String, token: String) -> Bool {
        var searchStart = lower.startIndex
        while let range = lower.range(of: token, range: searchStart..<lower.endIndex) {
            let beforeOk: Bool
            if range.lowerBound == lower.startIndex {
                beforeOk = true
            } else {
                let ch = lower[lower.index(before: range.lowerBound)]
                beforeOk = !(ch.isASCII && (ch.isLetter || ch.isNumber || ch == "_"))
            }
            let afterOk: Bool
            if range.upperBound == lower.endIndex {
                afterOk = true
            } else {
                let ch = lower[range.upperBound]
                afterOk = !(ch.isASCII && (ch.isLetter || ch.isNumber || ch == "_"))
            }
            if beforeOk && afterOk {
                return true
            }
            searchStart = lower.index(after: range.lowerBound)
        }
        return false
    }

    private static func isLegacyGatewayValidationMessage(_ lower: String, code: String) -> Bool {
        if code.hasPrefix("upstream_") || code == "invalid_argument" || code == "failed_precondition" || lower.contains("upstream error") {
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

    private static func extractGatewayValidationDetail(from cleanRaw: String, code: String, title: String) -> String? {
        var s = stripLeadingErrorCodeTag(cleanRaw)
        if !title.isEmpty && s.hasPrefix(title) {
            if let colonRange = s.range(of: "：") ?? s.range(of: ":") {
                s = String(s[colonRange.upperBound...]).trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        if let braceIdx = s.firstIndex(of: "{"), s.hasSuffix("}"),
           let extracted = extractJSONErrorDetail(from: String(s[braceIdx...])) {
            s = extracted
        }
        let lower = s.lowercased()
        if s.isEmpty || lower.hasPrefix("http ") || (!code.isEmpty && lower == code.lowercased()) {
            return nil
        }
        return s
    }

    private static func extractKnownCode(from text: String) -> String? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("["), let closeIdx = trimmed.firstIndex(of: "]") {
            let tag = String(trimmed[trimmed.index(after: trimmed.startIndex)..<closeIdx])
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .lowercased()
            if tag.hasPrefix("cockpit_switch:"), tag.count > "cockpit_switch:".count {
                return tag
            }
            if gatewayValidationErrorCodes.contains(tag) || tag == "gateway_validation" {
                return tag
            }
        }
        let lower = text.lowercased()
        let known = [
            "cockpit_required",
            "cockpit_ws_unavailable",
            "desktop_still_running",
            "non_interactive_session",
            "gui_session_unavailable",
            "desktop_app_not_found",
            "desktop_unsupported_os",
            "account_verify_mismatch",
            "keychain_write_failed",
            "oauth_unavailable",
            "account_not_found",
            "switch_failed",
            "upstream_not_connected",
            "gateway_offline",
            "relay_capacity_full",
            "gateway_unreachable",
            "tunnel_busy",
            "tunnel_ip_busy",
            "tunnel_rate_limited",
            "tunnel_quota_exceeded",
            "upstream_context_overflow",
            "upstream_rate_limited",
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
            "marketplace_disabled",
            "admin_policy_blocked",
            "file_access_restricted",
            "file_not_found",
            "hub_file_not_found_nodes",
            "payload_too_large",
            "too_large",
            "relay_response_too_large",
            "preview_limit_exceeded",
            "download_limit_exceeded",
            "cloudflare_1033",
            "unknown_host"
        ]
        for k in known where lower.contains(k) {
            return k
        }
        for k in gatewayValidationErrorCodes.sorted() where hasWordToken(lower, token: k) {
            return k
        }
        return nil
    }

    private static func sanitizeSnippet(_ raw: String) -> String {
        var s = raw
            .replacingOccurrences(of: "\r\n", with: " ")
            .replacingOccurrences(of: "\n", with: " ")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        while s.contains("  ") {
            s = s.replacingOccurrences(of: "  ", with: " ")
        }
        if s.count > 260 {
            s = String(s.prefix(260)) + "…"
        }
        return s
    }

    private static func localizedExpiredAttachmentCopy() -> (title: String, summary: String, checks: [String]) {
        switch AppUILanguage.current {
        case .zhHans:
            return (
                "附件缓存已过期或电脑端文件已清理",
                "本条消息引用的已上传图片或文件已不在电脑端收件箱中（并非文件格式错误）。",
                ["点击重试或移除该图片/文件后重新添加再发送", "若刚切换过电脑主机或清理过 ~/Multigravity/Inbox，重新选择附件即可恢复"]
            )
        case .zhHant:
            return (
                "附件快取已過期或電腦端檔案已清理",
                "本則訊息引用的已上傳圖片或檔案已不在電腦端收件匣中（並非檔案格式錯誤）。",
                ["點擊重試或移除該圖片／檔案後重新加入再傳送", "若剛切換過電腦主機或清理過 ~/Multigravity/Inbox，重新選擇附件即可恢復"]
            )
        case .ja:
            return (
                "添付キャッシュが期限切れか PC 側で削除されました",
                "このメッセージが参照するアップロード済み画像・ファイルは PC 側の受信トレイに存在しません（ファイル形式エラーではありません）。",
                ["再試行するか、添付を一度外して選び直してから送信してください", "接続先 PC の切替や ~/Multigravity/Inbox の削除後は添付を選び直してください"]
            )
        case .ru:
            return (
                "Кэш вложения устарел или файл удалён на ПК",
                "Файл или скриншот, на который ссылается это сообщение, больше не найден во входящих на компьютере (это не ошибка формата файла).",
                ["Нажмите «Повторить» или удалите вложение и прикрепите его заново", "Если вы очищали ~/Multigravity/Inbox или меняли хост, просто выберите вложения повторно"]
            )
        case .ko:
            return (
                "첨부 파일 캐시가 만료되었거나 PC에서 삭제되었습니다",
                "이 메시지가 참조하는 업로드된 이미지나 파일이 PC 받은 파일함에 더 이상 없습니다(파일 형식 오류가 아닙니다).",
                ["다시 시도하거나 첨부 파일을 제거한 뒤 다시 선택해 전송해 주세요", "~/Multigravity/Inbox를 비웠거나 호스트를 전환했다면 첨부 파일을 다시 선택해 주세요"]
            )
        case .de:
            return (
                "Anhang-Cache abgelaufen oder auf dem PC gelöscht",
                "Das hochgeladene Bild bzw. die Datei befindet sich nicht mehr im Posteingang des Computers (kein Dateiformatfehler).",
                ["Tippe auf „Erneut versuchen“ oder entferne den Anhang und wähle ihn neu aus", "Nach dem Leeren von ~/Multigravity/Inbox oder Hostwechsel bitte neu anhängen"]
            )
        case .fr:
            return (
                "Cache de pièce jointe expiré sur l'ordinateur",
                "L'image ou le fichier référencé n'est plus dans la boîte de réception du PC (il ne s'agit pas d'une erreur de format).",
                ["Réessayez ou retirez puis rajoutez la pièce jointe avant d'envoyer", "Si ~/Multigravity/Inbox a été nettoyé ou l'hôte changé, sélectionnez à nouveau le fichier"]
            )
        case .es:
            return (
                "Caché del adjunto caducada en el equipo",
                "La imagen o archivo referenciado ya no está en la bandeja de entrada del ordenador (no es un error de formato).",
                ["Pulsa Reintentar o quita el adjunto y vuelve a seleccionarlo", "Si vaciaste ~/Multigravity/Inbox o cambiaste de equipo, adjúntalo de nuevo"]
            )
        case .ptBR:
            return (
                "Cache do anexo expirado no computador",
                "A imagem ou arquivo referenciado não está mais na caixa de entrada do computador (não é erro de formato).",
                ["Toque em Tentar novamente ou remova e selecione o anexo de novo", "Se ~/Multigravity/Inbox foi limpo ou o host trocado, anexe novamente"]
            )
        case .tr:
            return (
                "Ek önbelleği bilgisayarda süresi dolmuş veya silinmiş",
                "Bu mesajın başvurduğu yüklenmiş görsel veya dosya artık bilgisayar gelen kutusunda yok (dosya biçimi hatası değildir).",
                ["Yeniden deneyin veya eki kaldırıp tekrar seçerek gönderin", "~/Multigravity/Inbox temizlendiyse veya ana bilgisayar değiştiyse eki yeniden seçin"]
            )
        case .vi:
            return (
                "Bộ nhớ đệm tệp đính kèm đã hết hạn trên máy tính",
                "Ảnh hoặc tệp được tham chiếu không còn trong hộp thư đến trên máy tính (không phải lỗi định dạng tệp).",
                ["Nhấn Thử lại hoặc gỡ tệp đính kèm rồi chọn lại để gửi", "Nếu bạn vừa dọn ~/Multigravity/Inbox hoặc đổi máy chủ, hãy chọn lại tệp"]
            )
        case .id:
            return (
                "Cache lampiran kedaluwarsa di komputer",
                "Gambar atau file yang direferensikan sudah tidak ada di kotak masuk komputer (bukan kesalahan format file).",
                ["Ketuk Coba lagi atau hapus lalu pilih ulang lampiran sebelum mengirim", "Jika ~/Multigravity/Inbox baru dibersihkan atau host diganti, pilih ulang lampiran"]
            )
        case .th:
            return (
                "แคชไฟล์แนบหมดอายุหรือถูกลบบนคอมพิวเตอร์แล้ว",
                "รูปภาพหรือไฟล์ที่อ้างอิงไม่อยู่ในกล่องขาเข้าบนคอมพิวเตอร์แล้ว (ไม่ใช่ข้อผิดพลาดของรูปแบบไฟล์)",
                ["แตะลองอีกครั้ง หรือลบไฟล์แนบแล้วเลือกใหม่ก่อนส่ง", "หากเพิ่งล้าง ~/Multigravity/Inbox หรือเปลี่ยนโฮสต์ ให้เลือกไฟล์แนบใหม่อีกครั้ง"]
            )
        case .it:
            return (
                "Cache dell'allegato scaduta sul computer",
                "L'immagine o il file indicato non è più nella casella in arrivo del computer (non è un errore di formato).",
                ["Tocca Riprova oppure rimuovi e riseleziona l'allegato prima di inviare", "Se ~/Multigravity/Inbox è stata svuotata o hai cambiato host, allega di nuovo il file"]
            )
        case .pl:
            return (
                "Pamięć podręczna załącznika wygasła na komputerze",
                "Obraz lub plik wskazywany przez wiadomość nie znajduje się już w skrzynce odbiorczej komputera (to nie błąd formatu).",
                ["Dotknij Ponów lub usuń załącznik i dodaj go ponownie przed wysłaniem", "Jeśli wyczyszczono ~/Multigravity/Inbox lub zmieniono hosta, wybierz plik ponownie"]
            )
        case .ar:
            return (
                "انتهت صلاحية ذاكرة المرفق أو تم حذفه على الكمبيوتر",
                "الصورة أو الملف المشار إليه لم يعد موجوداً في صندوق الوارد على الكمبيوتر (ليس خطأ في تنسيق الملف).",
                ["اضغط إعادة المحاولة أو أزل المرفق وأعد إضافته قبل الإرسال", "إذا تم تنظيف ~/Multigravity/Inbox أو تغيير المضيف، أعد اختيار المرفق"]
            )
        case .uk:
            return (
                "Кеш вкладення застарів або файл видалено на ПК",
                "Зображення чи файл, на який посилається повідомлення, більше немає у вхідних на комп'ютері (це не помилка формату).",
                ["Натисніть «Повторити» або видаліть вкладення й додайте його знову", "Якщо очищали ~/Multigravity/Inbox або змінювали хост, виберіть файли повторно"]
            )
        case .he:
            return (
                "מטמון הקובץ המצורף פג תוקף או נמחק במחשב",
                "התמונה או הקובץ שההודעה מפנה אליהם כבר אינם בתיבת הדואר הנכנס במחשב (זו אינה שגיאת פורמט).",
                ["הקש נסה שוב או הסר את הקובץ המצורף ובחר אותו מחדש לפני השליחה", "אם ניקית את ~/Multigravity/Inbox או החלפת מארח, פשוט צרף שוב"]
            )
        case .ms:
            return (
                "Cache lampiran telah tamat tempoh pada komputer",
                "Imej atau fail yang dirujuk tiada lagi dalam peti masuk komputer (bukan ralat format fail).",
                ["Ketik Cuba semula atau buang dan pilih semula lampiran sebelum menghantar", "Jika ~/Multigravity/Inbox dibersihkan atau hos ditukar, pilih semula lampiran"]
            )
        case .en:
            return (
                "Cached attachment expired on desktop",
                "An uploaded screenshot or file referenced by this message is no longer in the desktop inbox (this is not a file format error).",
                ["Tap Retry, or remove and re-attach the screenshot/file before sending", "If ~/Multigravity/Inbox was cleaned or you switched hosts, simply re-select the attachment"]
            )
        }
    }

    private static func localizedDictationRateLimitedTitle() -> String {
        switch AppUILanguage.current {
        case .zhHans: return "语音听写触发频率限制或繁忙"
        case .zhHant: return "語音聽寫觸發頻率限制或忙碌"
        case .ja: return "音声入力が一時的に制限または混雑しています"
        case .tr: return "Sesli dikte geçici olarak sınırlandı veya meşgul"
        case .vi: return "Nhập liệu giọng nói tạm thời bị giới hạn hoặc bận"
        case .ko: return "음성 받아쓰기가 일시적으로 제한되거나 혼잡합니다"
        case .ptBR: return "Ditado por voz temporariamente limitado ou ocupado"
        case .ru: return "Голосовой ввод временно ограничен или занят"
        case .es: return "Dictado por voz limitado o ocupado temporalmente"
        case .de: return "Spracheingabe vorübergehend begrenzt oder ausgelastet"
        case .fr: return "Dictée vocale temporairement limitée ou occupée"
        case .id: return "Dikte suara sementara dibatasi atau sedang sibuk"
        case .th: return "การป้อนด้วยเสียงถูกจำกัดชั่วคราวหรือกำลังไม่ว่าง"
        case .it: return "Dettatura vocale temporaneamente limitata o occupata"
        case .pl: return "Dyktowanie głosowe chwilowo ograniczone lub zajęte"
        case .ar: return "الإملاء الصوتي محدود مؤقتًا أو مشغول"
        case .uk: return "Голосове введення тимчасово обмежено або зайнято"
        case .he: return "ההכתבה הקולית מוגבלת זמנית או עמוסה"
        case .ms: return "Imlak suara dihadkan sementara atau sibuk"
        case .en: return "Voice dictation temporarily rate-limited or busy"
        }
    }

    private static func buildTechnicalDetail(statusCode: Int?, code: String, action: String?, raw: String) -> String {
        var parts: [String] = []
        if let sc = statusCode { parts.append("HTTP \(sc)") }
        if !code.isEmpty { parts.append(code) }
        if let action, !action.isEmpty { parts.append(action) }
        let version = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? ""
        if !version.isEmpty { parts.append("iOS \(version)") }
        let header = parts.joined(separator: " · ")
        if raw.isEmpty { return header }
        if header.isEmpty { return raw }
        return "\(header)\n\(raw)"
    }
}

/// Runs a fast 4-hop live diagnostic probe: Device Network -> Endpoint /healthz -> Auth /gateway/status -> Antigravity Upstream.
public enum LinkDiagnosticRunner {
    @MainActor
    public static func runFullProbe() async -> [DiagnosticHopResult] {
        var hops: [DiagnosticHopResult] = []
        let settings = AppSettings.shared
        let transport = NetworkTransport.shared

        // Hop 1: Local device network & configured route
        let netDesc: String
        let hasNet: Bool
        if transport.isWifi {
            netDesc = transport.isVpnActive
                ? String(localized: "当前通过 Wi-Fi (VPN) 联网")
                : String(localized: "当前通过 Wi-Fi 联网")
            hasNet = true
        } else if transport.isCellular {
            netDesc = transport.isVpnActive
                ? String(localized: "当前通过蜂窝移动网络 (VPN) 联网")
                : String(localized: "当前通过蜂窝移动网络联网")
            hasNet = true
        } else if transport.isVpnActive {
            netDesc = String(localized: "当前通过 VPN 联网")
            hasNet = true
        } else {
            netDesc = String(localized: "网络状态未知或可能离线，请检查手机网络")
            hasNet = false
        }

        guard let activeURL = settings.serverURL else {
            hops.append(DiagnosticHopResult(
                id: "net",
                title: String(localized: "1. 手机网络与地址"),
                status: .failed,
                detail: String(localized: "尚未配置有效的网关地址，请先扫码配对或在设置中填写")
            ))
            return hops
        }

        let routeLabel = AppSettings.describeEndpoint(url: activeURL, isCellular: transport.isCellular && !transport.isWifi)
        hops.append(DiagnosticHopResult(
            id: "net",
            title: String(localized: "1. 手机网络与路由"),
            status: hasNet ? .ok : .warning,
            detail: "\(netDesc) · \(routeLabel)"
        ))

        // Hop 2: Reachability (/healthz)
        let healthStart = CFAbsoluteTimeGetCurrent()
        let healthURL = activeURL.appendingPathComponent("healthz")
        var healthReq = URLRequest(url: healthURL)
        healthReq.httpMethod = "GET"
        healthReq.timeoutInterval = 5.0
        do {
            let (data, resp) = try await transport.send(request: healthReq)
            let ms = max(1, Int((CFAbsoluteTimeGetCurrent() - healthStart) * 1000))
            if let http = resp as? HTTPURLResponse {
                if http.statusCode == 200 {
                    hops.append(DiagnosticHopResult(
                        id: "gateway",
                        title: String(localized: "2. 电脑端 mgy 网关连通性"),
                        status: .ok,
                        detail: String(localized: "网关在线并正常响应"),
                        latencyMs: ms
                    ))
                } else {
                    let parsed = ErrorDiagnostics.extractBodySummary(from: data, headers: http.allHeaderFields, statusCode: http.statusCode)
                    let guide = ErrorDiagnostics.diagnose(statusCode: http.statusCode, mgyError: parsed.mgyError, rawMessage: parsed.detail)
                    hops.append(DiagnosticHopResult(
                        id: "gateway",
                        title: String(localized: "2. 电脑端 mgy 网关连通性"),
                        status: .failed,
                        detail: "\(guide.title) (HTTP \(http.statusCode))",
                        latencyMs: ms
                    ))
                    hops.append(DiagnosticHopResult(
                        id: "auth",
                        title: String(localized: "3. 身份凭证与加密通道"),
                        status: .pending,
                        detail: String(localized: "前置网关未连通，跳过检测")
                    ))
                    hops.append(DiagnosticHopResult(
                        id: "upstream",
                        title: String(localized: "4. 电脑端 Antigravity 服务"),
                        status: .pending,
                        detail: String(localized: "前置网关未连通，跳过检测")
                    ))
                    return hops
                }
            }
        } catch {
            let ms = max(1, Int((CFAbsoluteTimeGetCurrent() - healthStart) * 1000))
            hops.append(DiagnosticHopResult(
                id: "gateway",
                title: String(localized: "2. 电脑端 mgy 网关连通性"),
                status: .failed,
                detail: ErrorDiagnostics.diagnose(message: error.localizedDescription).title,
                latencyMs: ms
            ))
            hops.append(DiagnosticHopResult(
                id: "auth",
                title: String(localized: "3. 身份凭证与加密通道"),
                status: .pending,
                detail: String(localized: "前置网关未连通，跳过检测")
            ))
            hops.append(DiagnosticHopResult(
                id: "upstream",
                title: String(localized: "4. 电脑端 Antigravity 服务"),
                status: .pending,
                detail: String(localized: "前置网关未连通，跳过检测")
            ))
            return hops
        }

        // Hop 3 & 4: Authenticated /gateway/status & Upstream Antigravity health
        let statusStart = CFAbsoluteTimeGetCurrent()
        do {
            let status = try await APIClient.shared.testConnection(baseURL: activeURL)
            let ms = max(1, Int((CFAbsoluteTimeGetCurrent() - statusStart) * 1000))
            hops.append(DiagnosticHopResult(
                id: "auth",
                title: String(localized: "3. 身份凭证与加密通道"),
                status: .ok,
                detail: String(localized: "配对凭证有效，状态接口正常"),
                latencyMs: ms
            ))
            if status.upstream?.is_healthy == true {
                let portText = status.upstream?.port.map { ":\($0)" } ?? ""
                hops.append(DiagnosticHopResult(
                    id: "upstream",
                    title: String(localized: "4. 电脑端 Antigravity 服务"),
                    status: .ok,
                    detail: String(localized: "已连接本地 Antigravity 服务\(portText)")
                ))
            } else {
                let reason = (status.upstreamReason ?? "").lowercased()
                let upstreamMsg: String
                switch reason {
                case "ls_access_denied":
                    upstreamMsg = String(localized: "权限隔离：Antigravity 与 mgy 权限不一致，请统一用普通权限运行")
                case "ls_not_ready":
                    upstreamMsg = String(localized: "已检测到 Antigravity，正在等待登录与主界面就绪")
                case "cli_missing_csrf":
                    upstreamMsg = String(localized: "手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli")
                default:
                    upstreamMsg = String(localized: "未检测到运行中的 Antigravity，请先在电脑上打开并登录")
                }
                hops.append(DiagnosticHopResult(
                    id: "upstream",
                    title: String(localized: "4. 电脑端 Antigravity 服务"),
                    status: .failed,
                    detail: upstreamMsg
                ))
            }
        } catch {
            let ms = max(1, Int((CFAbsoluteTimeGetCurrent() - statusStart) * 1000))
            let guide = ErrorDiagnostics.diagnose(message: error.localizedDescription)
            hops.append(DiagnosticHopResult(
                id: "auth",
                title: String(localized: "3. 身份凭证与加密通道"),
                status: .failed,
                detail: guide.title,
                latencyMs: ms
            ))
            hops.append(DiagnosticHopResult(
                id: "upstream",
                title: String(localized: "4. 电脑端 Antigravity 服务"),
                status: .pending,
                detail: String(localized: "状态鉴权未通过，无法获取上游状态")
            ))
        }
        return hops
    }

    public static func formatReport(guide: FriendlyErrorGuide, hops: [DiagnosticHopResult]) -> String {
        var lines: [String] = [
            "Help me diagnose and fix this Multigravity issue on my computer (Multigravity connects my phone/browser to the local `mgy` gateway and Antigravity).",
            "Start with read-only checks, explain the likely root cause, and ask before running any destructive command (never run `mgy clear` or reveal tokens/secrets in `~/.multigravity`).",
            "",
            "[Multigravity Diagnostic]",
            "Category: \(guide.category.rawValue)"
        ]
        if let reason = guide.upstreamReason?.trimmingCharacters(in: .whitespacesAndNewlines), !reason.isEmpty {
            lines.append("Upstream-Reason: \(sanitizeForReport(reason))")
        }
        lines.append("Summary: \(sanitizeForReport(guide.title))")
        if !guide.technicalDetail.isEmpty {
            lines.append("Detail: \(sanitizeForReport(guide.technicalDetail))")
        }
        if !hops.isEmpty {
            lines.append("Link Probe:")
            for hop in hops {
                let mark: String
                switch hop.status {
                case .ok: mark = "OK"
                case .warning: mark = "WARN"
                case .failed: mark = "FAIL"
                case .running, .pending: mark = "SKIP"
                }
                let lat = hop.latencyMs.map { " (\($0)ms)" } ?? ""
                lines.append("- [\(mark)] \(hop.title)\(lat): \(sanitizeForReport(hop.detail))")
            }
        }
        let agentChecks = suggestedAgentChecks(for: guide)
        if !agentChecks.isEmpty {
            lines.append("")
            lines.append("Suggested Agent Checks:")
            for (idx, step) in agentChecks.enumerated() {
                lines.append("\(idx + 1). \(step)")
            }
        }
        return lines.joined(separator: "\n")
    }

    private static func suggestedAgentChecks(for guide: FriendlyErrorGuide) -> [String] {
        switch guide.category {
        case .gatewayOffline, .tunnelOffline:
            return [
                "Check if the local `mgy` gateway is running: `mgy service status` and `curl -s http://127.0.0.1:58900/healthz`.",
                "If stopped, start it with `mgy service start` (or `mgy`); recommend `mgy service install` so closing the terminal will not stop the gateway.",
                "If local `/healthz` succeeds but remote access still fails (503), inspect `mgy service logs` and verify outbound TCP 443 to `*.multigravity.app`."
            ]
        case .upstreamNotConnected:
            switch (guide.upstreamReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
            case "ls_access_denied":
                return [
                    "Antigravity and `mgy` are running with mismatched privileges (e.g. Administrator vs normal user). Check process owners for both.",
                    "Restart Antigravity and `mgy` under the same standard user account, then verify `mgy service status` and `mgy service logs`."
                ]
            case "cli_missing_csrf":
                return [
                    "A manually started `agy` process is missing `--csrf_token`, so `mgy` cannot attach to it.",
                    "Stop the manual `agy` process and start via `mgy -cli` (or set `MGY_AUTO_START_CLI=1` in `~/.multigravity/.env`), then verify `mgy service logs`."
                ]
            case "ls_not_ready":
                return [
                    "Antigravity was detected but is still initializing or waiting on sign-in / a startup prompt.",
                    "Wait for the Antigravity main window to finish loading, then check `curl -s http://127.0.0.1:58900/healthz` and `mgy service logs`."
                ]
            default:
                return [
                    "Check whether Antigravity desktop app or `agy` CLI is running and signed in on this computer.",
                    "Verify gateway connectivity with `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs` (for headless CLI mode, run `mgy -cli`)."
                ]
            }
        case .cfAccessRejected:
            return [
                "The user's custom HTTPS domain is fronted by Cloudflare Access and rejected the edge request (NOT a revoked MGY device token — do NOT run `mgy clear` or re-pair).",
                "Ask the user to verify or rotate `CF-Access-Client-Id` / `CF-Access-Client-Secret` in Settings -> Network -> Custom -> Cloudflare Access, and confirm their Cloudflare Zero Trust Service Auth policy allows this Service Token."
            ]
        case .authExpired, .protocolMismatch:
            return [
                "Check `mgy version` (update via `mgy update` if outdated) and `mgy list` to inspect paired devices and E2EE status.",
                "Inspect `mgy service logs` for 401/426/E2EE errors. Do NOT run `mgy clear` without confirmation; if keys are out of sync, guide re-pairing via `mgy pair`."
            ]
        case .networkUnavailable, .gatewayTimeout:
            return [
                "Check `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy lan status` to confirm local reachability and firewall rules for port 58900.",
                "Inspect `mgy service logs` for relay disconnects, proxy/VPN interference, or computer sleep interruptions."
            ]
        case .upstreamStreamTimeout:
            return [
                "This is an upstream model stream timeout between desktop Antigravity and the cloud model API (e.g. `stream idle timeout` / `context deadline exceeded`), NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
                "Check the computer's network and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a more stable node that supports long-lived HTTP/2 and SSE streams to `*.googleapis.com`, and verify the computer did not sleep or switch networks mid-response.",
                "Long stream idle timeouts (such as 5m0s) also occur with very large contexts or high reasoning effort; advise running `/compact`, splitting the context/task smaller, lowering reasoning effort, or starting a new conversation."
            ]
        case .upstreamModelNetwork:
            return [
                "This is an upstream network error between desktop Antigravity and the cloud model API, NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
                "Check the computer's internet connection and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a healthier node that can reach `*.googleapis.com` and `oauth2.googleapis.com`, and verify the computer did not sleep or drop its network.",
                "If the error persists across nodes, inspect desktop Antigravity logs to verify whether upstream TLS/DNS/proxy requests are failing."
            ]
        case .gatewayValidation:
            return [
                "This HTTP 400 was rejected by the local `mgy` gateway's parameter validation (NOT upstream Antigravity). Do NOT run `mgy clear` or re-pair.",
                "Inspect the exact error code and message in Detail (and check `mgy version` / `mgy service logs`), then fix the rejected parameter or update the gateway via `mgy update` if the validation rule is outdated."
            ]
        case .contextOverflow, .requestRejected, .attachmentInvalid, .payloadTooLarge, .notFound:
            return [
                "Check `mgy version` and `mgy service logs` to confirm whether this error came from upstream Antigravity or a local payload/size limit.",
                "If it is a conversation/payload issue (e.g. context overflow, stale session, or oversized/corrupted attachment), explain the cause and recommend starting a new conversation or resending a smaller attachment."
            ]
        case .fileAccessRestricted:
            return [
                "Device pairing is valid (do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes Windows `file:///X:/` drive path handling).",
                "Inspect `mgy service logs` for `[Files] denied` to see the exact blocked path, and confirm it sits inside `$HOME`, a registered workspace, temp dir, or `ALLOWED_WORKSPACE_ROOTS` (and is not a sensitive secret/config path)."
            ]
        case .fileNotFound:
            return [
                "The requested file returned HTTP 404 (not a missing conversation or auth error — do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes cross-session / multi-node Hub and cloud-to-local file routing).",
                "Inspect `mgy service logs` for `[Files] raw open failed` or `[Hub][Files]` to see which node/path missed, and verify the target file still exists on disk or that the owning Hub node is online."
            ]
        case .rollingLimit5h, .rateLimited, .upstreamOverloaded, .policyBlocked:
            if guide.category == .rateLimited &&
                guide.technicalDetail.lowercased().contains("e2ee_decrypt_rate_limited") {
                return [
                    "This HTTP 429 is the gateway's E2EE decryption failure protection (`e2ee_decrypt_rate_limited`, triggered after repeated undecryptable requests within 1 minute), NOT an upstream model quota or rate limit.",
                    "Pause retries for ~60 seconds until the cooldown window clears, then inspect `mgy list` and `mgy service logs` for E2EE decrypt errors. Do NOT run `mgy clear` without confirmation; if the gateway was reset or keys are out of sync, guide re-pairing via `mgy pair`."
                ]
            }
            return [
                "Inspect `mgy service logs` to distinguish rolling 5-hour quota limits, upstream model rate-limits, enterprise policy blocks, or relay anti-abuse throttling.",
                "Advise waiting for the 5-hour window reset, switching model/account, or checking upstream policy instead of changing gateway pairing config."
            ]
        case .apiKeyError:
            return [
                "The user configured a personal Gemini API key (BYOK). Inspect the exact Gemini Developer API error message returned upstream.",
                "Verify API key validity and billing/quota status in Google AI Studio; do NOT tell the user to re-pair the gateway."
            ]
        case .accountSwitchFailed:
            return [
                "Inspect `mgy service logs` for `[Cockpit] SwitchAccount failed` and verify whether Cockpit Tools is running and Antigravity has fully exited.",
                "Verify the target account's OAuth credentials in Cockpit Tools and confirm the desktop session is unlocked before retrying."
            ]
        case .generic:
            return [
                "Run read-only checks first: `mgy version`, `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs`.",
                "Identify the failing hop (phone/browser -> relay/LAN -> mgy -> Antigravity) and propose the minimal safe fix."
            ]
        }
    }

    private static let reportSanitizeRules: [(regex: NSRegularExpression, replacement: String)] = [
        ("(?i)\\b(?:agy|multigravity|antigravity)://pair\\?[^\\s\"']+", "[REDACTED-PAIR-URI]"),
        ("(?i)(Bearer\\s+)[A-Za-z0-9._~+/=-]+", "$1[REDACTED]"),
        ("(?i)((?:Authorization|X-Mgy-Token|X-Mgy-E2EE-Device|X-Antigravity-Token|X-Device-Token|X-Auth-Token|X-Guest-Share-Secret|CF-Access-Client-Id|CF-Access-Client-Secret|Cookie|Set-Cookie)\\s*:\\s*)[^\\r\\n]+", "$1[REDACTED]"),
        ("(?i)(/__mgy_app_boot\\?[^\\s\"']*\\bs=)([^&\\s\"']+)", "$1[REDACTED]"),
        ("(?i)(#(?:g|token|ticket|code|pk|secret|key|auth)=)([^&\\s,;\"']+)", "$1[REDACTED]"),
        ("(?i)([?&]|\\b)(token|ticket|t|code|pk|secret|key|auth|csrf|password|authorization|__mgy_loopback_sid)=([^&\\s,;\"']+)", "$1$2=[REDACTED]"),
        ("(?<![A-Za-z0-9_])(?:mgyr1\\.[A-Za-z0-9._\\-+/=]{8,}|tok_[A-Za-z0-9._\\-]{8,}|eyJ[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,})", "[REDACTED]"),
        ("(?i)\\br-[a-f0-9]{6,}\\.", "r-[REDACTED].")
    ].compactMap { pattern, replacement in
        guard let regex = try? NSRegularExpression(pattern: pattern) else { return nil }
        return (regex, replacement)
    }

    static func sanitizeForReport(_ input: String) -> String {
        guard !input.isEmpty else { return input }
        var out = input
        for (regex, replacement) in reportSanitizeRules {
            let range = NSRange(out.startIndex..<out.endIndex, in: out)
            out = regex.stringByReplacingMatches(in: out, options: [], range: range, withTemplate: replacement)
        }
        return out
    }

    public static func formatProbeReport(routeSummary: String, hops: [DiagnosticHopResult]) -> String {
        var lines: [String] = []
        lines.append("[Multigravity Network Diagnostic]")
        if !routeSummary.isEmpty {
            lines.append("Route: \(sanitizeForReport(routeSummary))")
        }
        if !hops.isEmpty {
            lines.append("Link Probe:")
            for hop in hops {
                let mark: String
                switch hop.status {
                case .ok: mark = "OK"
                case .warning: mark = "WARN"
                case .failed: mark = "FAIL"
                case .running, .pending: mark = "SKIP"
                }
                let lat = hop.latencyMs.map { " (\($0)ms)" } ?? ""
                lines.append("- [\(mark)] \(hop.title)\(lat): \(sanitizeForReport(hop.detail))")
            }
        }
        return lines.joined(separator: "\n")
    }
}

public enum UpstreamLaunchOutcome: Sendable, Equatable {
    case connected
    case failed(String)
    case timedOut(String)
    case cancelled
}

public enum UpstreamStopOutcome: Sendable {
    case stopped
    case failed(String)
    case timedOut(String)
    case cancelled
}

public enum UpstreamLaunchRunner {
    public struct CapabilityResult: Sendable {
        public let canLaunch: Bool
        public let target: String?
        public let alreadyConnected: Bool
        public let canStop: Bool
        public let stopTarget: String?

        public init(
            canLaunch: Bool,
            target: String?,
            alreadyConnected: Bool,
            canStop: Bool = false,
            stopTarget: String? = nil
        ) {
            self.canLaunch = canLaunch
            self.target = target
            self.alreadyConnected = alreadyConnected
            self.canStop = canStop
            self.stopTarget = stopTarget
        }
    }

    @MainActor
    public static func probeCapability() async -> CapabilityResult {
        guard !AppSettings.shared.isDemoMode, let activeURL = AppSettings.shared.serverURL else {
            return CapabilityResult(canLaunch: false, target: nil, alreadyConnected: false)
        }
        do {
            let status = try await APIClient.shared.testConnection(baseURL: activeURL)
            if status.status == "connected" || status.upstream?.is_healthy == true {
                return CapabilityResult(
                    canLaunch: false,
                    target: nil,
                    alreadyConnected: true,
                    canStop: status.canStopUpstream == true,
                    stopTarget: status.stopTarget
                )
            }
            let reason = (status.upstreamReason ?? "").lowercased()
            let allow = (status.canLaunchUpstream == true) && (reason.isEmpty || reason == "antigravity_not_running")
            return CapabilityResult(canLaunch: allow, target: status.launchTarget, alreadyConnected: false)
        } catch {
            return CapabilityResult(canLaunch: false, target: nil, alreadyConnected: false)
        }
    }

    @MainActor
    public static func launchAndWait(
        targetHint: String?,
        onStatusUpdate: @escaping @MainActor (String) -> Void
    ) async -> UpstreamLaunchOutcome {
        guard let activeURL = AppSettings.shared.serverURL else {
            return .failed(String(localized: "尚未配置有效的网关地址，请先扫码配对或在设置中填写"))
        }
        let startEpoch = GatewayRuntimeState.shared.epoch

        let initialMsg = (targetHint == "cli")
            ? String(localized: "正在唤醒电脑端 Antigravity CLI...")
            : String(localized: "正在启动电脑端 Antigravity...")
        onStatusUpdate(initialMsg)

        do {
            let resp = try await APIClient.shared.launchUpstream(baseURL: activeURL)
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            if !resp.ok {
                let msg = (resp.message?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
                    ? resp.message!
                    : String(localized: "启动电脑端 Antigravity 失败，请检查电脑状态后重试")
                return .failed(msg)
            }
            if resp.status == "already_running" {
                return .connected
            }
            if resp.status == "already_starting" {
                onStatusUpdate(String(localized: "已启动，等待服务就绪..."))
            }
        } catch {
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            return .failed(error.localizedDescription)
        }

        let deadline = Date().addingTimeInterval(25.0)
        var lastReason = ""
        while Date() < deadline {
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }

            if let st = try? await APIClient.shared.testConnection(baseURL: activeURL) {
                if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
                if st.status == "connected" || st.upstream?.is_healthy == true {
                    return .connected
                }
                let reason = (st.upstreamReason ?? "").lowercased()
                if !reason.isEmpty {
                    lastReason = reason
                }
                if reason == "ls_not_ready" {
                    onStatusUpdate(String(localized: "已启动，等待服务就绪..."))
                } else if reason == "ls_access_denied" {
                    return .failed(String(localized: "检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试"))
                } else if reason == "cli_missing_csrf" {
                    return .failed(String(localized: "检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1"))
                }
            }
        }

        if lastReason == "ls_not_ready" {
            return .timedOut(String(localized: "电脑端可能停留在登录页或弹窗确认，请在电脑确认后点击重试"))
        }
        return .timedOut(String(localized: "等待电脑端启动超时，请确认电脑端已打开 Antigravity 后点击重试"))
    }

    @MainActor
    public static func stopAndWait(
        targetHint: String?,
        onStatusUpdate: @escaping @MainActor (String) -> Void
    ) async -> UpstreamStopOutcome {
        guard let activeURL = AppSettings.shared.serverURL else {
            return .failed(String(localized: "尚未配置有效的网关地址，请先扫码配对或在设置中填写"))
        }
        let startEpoch = GatewayRuntimeState.shared.epoch

        let initialMsg = (targetHint == "cli")
            ? String(localized: "正在退出电脑端 Antigravity CLI...")
            : String(localized: "正在退出电脑端 Antigravity...")
        onStatusUpdate(initialMsg)

        do {
            let resp = try await APIClient.shared.stopUpstream(baseURL: activeURL)
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            if !resp.ok {
                let msg = (resp.message?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
                    ? resp.message!
                    : String(localized: "退出电脑端 Antigravity 失败，请检查电脑状态后重试")
                if resp.code == "stop_timed_out" {
                    return .timedOut(msg)
                }
                return .failed(msg)
            }
            if resp.status == "stopped" || resp.status == "already_stopped" {
                return .stopped
            }
        } catch {
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            return .failed(error.localizedDescription)
        }

        // Singleflight 202 "stopping": poll /gateway/status until disconnected.
        let deadline = Date().addingTimeInterval(12.0)
        while Date() < deadline {
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
            try? await Task.sleep(nanoseconds: 1_200_000_000)
            if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }

            if let st = try? await APIClient.shared.testConnection(baseURL: activeURL) {
                if Task.isCancelled || GatewayRuntimeState.shared.epoch != startEpoch { return .cancelled }
                if st.status != "connected" && st.upstream?.is_healthy != true {
                    return .stopped
                }
            }
        }
        return .timedOut(String(localized: "等待电脑端退出超时，请检查电脑端是否有未保存文件或确认弹窗"))
    }
}
