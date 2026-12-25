import Foundation
import os
import Security
import WidgetKit

// MARK: - Shared Watch Constants

nonisolated public enum WatchConstants {
    public static let appGroupID: String = {
        if let configured = Bundle.main.object(forInfoDictionaryKey: "MGYAppGroupIdentifier") as? String,
           !configured.isEmpty,
           !configured.contains("$(") {
            return configured
        }
        return "group.com.ghsaimo.antigravity"
    }()

    public static let bundleIDBase: String = {
        if let raw = Bundle.main.bundleIdentifier?.trimmingCharacters(in: .whitespacesAndNewlines),
           !raw.isEmpty,
           !raw.contains("$(") {
            var candidate = raw
            for suffix in [".watchkitapp.widgets", ".watchkitapp"] {
                if candidate.hasSuffix(suffix) {
                    candidate = String(candidate.dropLast(suffix.count))
                    break
                }
            }
            if !candidate.isEmpty { return candidate }
        }
        if appGroupID.hasPrefix("group."), !appGroupID.contains("$(") {
            let stripped = String(appGroupID.dropFirst("group.".count))
            if !stripped.isEmpty { return stripped }
        }
        return "com.ghsaimo.antigravity"
    }()

    public static let sharedKeychainService = "com.multigravity.watch.auth.v1"
    public static let profilesFileName = "watch_gateway_profiles_v1.json"
    public static let companionStateFileName = "watch_companion_state_v1.json"
    public static let snapshotFileName = "watch_dashboard_snapshot_v1.json"
    public static let standalonePushKey = "watch.standalone_push_enabled"
    public static let demoModeKey = "watch.demo_mode_enabled"
    public static let languagePreferenceKey = "watch.language_preference"
    public static let languageUpdatedAtKey = "watch.language_updated_at_ms"
    public static let syncedPhoneLanguageKey = "watch.synced_phone_language"
    public static let quotaWidgetKind = "WatchQuotaComplication"
    public static let pendingWidgetKind = "WatchPendingComplication"
    public static let launcherWidgetKind = "WatchLauncherComplication"
}

// MARK: - Watch Localization Helper (Shared by Watch App & Watch Widgets; Follow iPhone or Override)

nonisolated public struct WatchLanguageOption: Identifiable, Equatable, Sendable {
    public let code: String
    public let nativeName: String
    public var id: String { code }
}

nonisolated public enum WatchL10n {
    public static let followPhonePreference = "follow_iphone"
    public static let systemPreference = "system"

    public static let supportedLanguages: [WatchLanguageOption] = [
        WatchLanguageOption(code: "zh-Hans", nativeName: "简体中文"),
        WatchLanguageOption(code: "zh-Hant", nativeName: "繁體中文"),
        WatchLanguageOption(code: "en", nativeName: "English"),
        WatchLanguageOption(code: "de", nativeName: "Deutsch"),
        WatchLanguageOption(code: "ja", nativeName: "日本語"),
        WatchLanguageOption(code: "ko", nativeName: "한국어"),
        WatchLanguageOption(code: "fr", nativeName: "Français"),
        WatchLanguageOption(code: "es", nativeName: "Español"),
        WatchLanguageOption(code: "pt-BR", nativeName: "Português (BR)"),
        WatchLanguageOption(code: "it", nativeName: "Italiano"),
        WatchLanguageOption(code: "ru", nativeName: "Русский"),
        WatchLanguageOption(code: "uk", nativeName: "Українська"),
        WatchLanguageOption(code: "pl", nativeName: "Polski"),
        WatchLanguageOption(code: "tr", nativeName: "Türkçe"),
        WatchLanguageOption(code: "vi", nativeName: "Tiếng Việt"),
        WatchLanguageOption(code: "th", nativeName: "ไทย"),
        WatchLanguageOption(code: "id", nativeName: "Bahasa Indonesia"),
        WatchLanguageOption(code: "ms", nativeName: "Bahasa Melayu"),
        WatchLanguageOption(code: "ar", nativeName: "العربية"),
        WatchLanguageOption(code: "he", nativeName: "עברית"),
    ]

    private static let supportedCodes: Set<String> = Set(supportedLanguages.map(\.code))

    public static func normalizeLanguageCode(_ raw: String?) -> String? {
        guard let raw else { return nil }
        let cleaned = raw
            .replacingOccurrences(of: "_", with: "-")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleaned.isEmpty else { return nil }
        let lower = cleaned.lowercased()
        if lower.hasPrefix("zh-hant")
            || lower.contains("-hant")
            || lower.hasPrefix("zh-tw")
            || lower.hasPrefix("zh-hk")
            || lower.hasPrefix("zh-mo") {
            return "zh-Hant"
        }
        if lower == "zh" || lower.hasPrefix("zh-") { return "zh-Hans" }
        if lower == "pt" || lower.hasPrefix("pt-") { return "pt-BR" }
        if lower == "in" || lower.hasPrefix("in-") || lower == "id" || lower.hasPrefix("id-") { return "id" }
        if lower == "iw" || lower.hasPrefix("iw-") || lower == "he" || lower.hasPrefix("he-") { return "he" }
        let primary = lower.split(separator: "-").first.map(String.init) ?? lower
        if supportedCodes.contains(primary) { return primary }
        if supportedCodes.contains(cleaned) { return cleaned }
        return "en"
    }

    public static func normalizePreference(_ raw: String?) -> String {
        guard let raw else { return followPhonePreference }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty || trimmed == followPhonePreference { return followPhonePreference }
        if trimmed == systemPreference { return systemPreference }
        return normalizeLanguageCode(trimmed) ?? followPhonePreference
    }

    public static func systemLanguageCode(base: Bundle = .main) -> String {
        let preferred = base.preferredLocalizations.first ?? Locale.preferredLanguages.first ?? "en"
        return normalizeLanguageCode(preferred) ?? "en"
    }

    public static func effectiveLanguageCode(
        preference: String? = nil,
        syncedPhoneLanguage: String? = nil,
        base: Bundle = .main
    ) -> String {
        let pref = normalizePreference(preference ?? WatchSharedStore.shared.loadLanguagePreference())
        switch pref {
        case followPhonePreference:
            let synced = syncedPhoneLanguage ?? WatchSharedStore.shared.loadSyncedPhoneLanguage()
            if let norm = normalizeLanguageCode(synced) {
                return norm
            }
            return systemLanguageCode(base: base)
        case systemPreference:
            return systemLanguageCode(base: base)
        default:
            return normalizeLanguageCode(pref) ?? systemLanguageCode(base: base)
        }
    }

    public static var currentLanguageCode: String {
        effectiveLanguageCode()
    }

    public static func locale(for code: String) -> Locale {
        switch code {
        case "ar": return Locale(identifier: "ar-u-nu-latn")
        case "he": return Locale(identifier: "he-u-nu-latn")
        default: return Locale(identifier: code)
        }
    }

    public static var currentLocale: Locale {
        locale(for: currentLanguageCode)
    }

    public static func isRTL(code: String) -> Bool {
        code == "ar" || code == "he"
    }

    public static func nativeName(for code: String) -> String {
        supportedLanguages.first(where: { $0.code == code })?.nativeName ?? code
    }

    public static func bundle(for code: String, in base: Bundle = .main) -> Bundle {
        let candidates = Bundle.preferredLocalizations(from: base.localizations, forPreferences: [code])
        for candidate in candidates {
            if let path = base.path(forResource: candidate, ofType: "lproj"),
               let b = Bundle(path: path) {
                return b
            }
        }
        if let path = base.path(forResource: code, ofType: "lproj"),
           let b = Bundle(path: path) {
            return b
        }
        return base
    }

    public static func tr(_ key: String, code: String? = nil, base: Bundle = .main) -> String {
        let resolved = code ?? currentLanguageCode
        let b = bundle(for: resolved, in: base)
        return b.localizedString(forKey: key, value: nil, table: nil)
    }

    public static func trFormat(_ key: String, code: String? = nil, base: Bundle = .main, _ args: CVarArg...) -> String {
        let resolved = code ?? currentLanguageCode
        let fmt = tr(key, code: resolved, base: base)
        return String(format: fmt, locale: locale(for: resolved), arguments: args)
    }

    public static func formatPercent(_ value: Double, code: String? = nil) -> String {
        let rounded = Int(max(0, min(100, value)).rounded())
        let resolved = code ?? currentLanguageCode
        return resolved == "tr" ? "%\(rounded)" : "\(rounded)%"
    }

    public static func formatPercentInt(_ value: Int, code: String? = nil) -> String {
        let clamped = max(0, min(100, value))
        let resolved = code ?? currentLanguageCode
        return resolved == "tr" ? "%\(clamped)" : "\(clamped)%"
    }

    private static let compactDurationRegex = try? NSRegularExpression(
        pattern: #"(?:<)?(\d+)\s*([dhm])(?![A-Za-z])"#
    )

    /// Localizes gateway `reset_friendly` status keywords (`已就绪` / `未知` / `配额充足`) and
    /// compact countdown units (`3d 11h`, `4h 12m`, `<1m`) using the active Watch language.
    public static func localizedResetText(_ raw: String, code: String? = nil) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed != "--" else { return "--" }
        let resolved = code ?? currentLanguageCode
        let lower = trimmed.lowercased()
        if trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" || lower == "ready" {
            return tr("已就绪", code: resolved)
        }
        if trimmed == "未知" || lower == "unknown" {
            return tr("未知", code: resolved)
        }
        if trimmed == "配额充足" || trimmed == "配額充足" {
            return tr("配额充足", code: resolved)
        }
        if resolved == "en" { return trimmed }
        guard let regex = compactDurationRegex else { return trimmed }
        let ns = trimmed as NSString
        let matches = regex.matches(in: trimmed, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else { return trimmed }
        var out = trimmed
        for match in matches.reversed() {
            let fullRange = match.range
            let token = ns.substring(with: fullRange)
            let isLessThan = token.hasPrefix("<")
            let num = ns.substring(with: match.range(at: 1))
            let unit = ns.substring(with: match.range(at: 2))
            let localizedUnit: String
            switch (resolved, unit) {
            case ("zh-Hans", "d"): localizedUnit = "天"
            case ("zh-Hans", "h"): localizedUnit = "小时"
            case ("zh-Hans", "m"): localizedUnit = "分"
            case ("zh-Hant", "d"): localizedUnit = "天"
            case ("zh-Hant", "h"): localizedUnit = "小時"
            case ("zh-Hant", "m"): localizedUnit = "分"
            case ("ja", "d"): localizedUnit = "日"
            case ("ja", "h"): localizedUnit = "時間"
            case ("ja", "m"): localizedUnit = "分"
            case ("ko", "d"): localizedUnit = "일"
            case ("ko", "h"): localizedUnit = "시간"
            case ("ko", "m"): localizedUnit = "분"
            case ("ru", "d"): localizedUnit = "д"
            case ("ru", "h"): localizedUnit = "ч"
            case ("ru", "m"): localizedUnit = "м"
            case ("uk", "d"): localizedUnit = "д"
            case ("uk", "h"): localizedUnit = "год"
            case ("uk", "m"): localizedUnit = "хв"
            case ("de", "d"): localizedUnit = "T"
            case ("fr", "d"): localizedUnit = "j"
            case ("it", "d"): localizedUnit = "g"
            case ("tr", "d"): localizedUnit = "g"
            case ("tr", "h"): localizedUnit = "sa"
            case ("tr", "m"): localizedUnit = "dk"
            case ("vi", "d"): localizedUnit = "ng"
            case ("vi", "h"): localizedUnit = "g"
            case ("vi", "m"): localizedUnit = "p"
            case ("th", "d"): localizedUnit = "วัน"
            case ("th", "h"): localizedUnit = "ชม."
            case ("th", "m"): localizedUnit = "น."
            case ("id", "d"), ("ms", "d"): localizedUnit = "hr"
            case ("id", "h"), ("ms", "h"): localizedUnit = "j"
            case ("ar", "d"): localizedUnit = "ي"
            case ("ar", "h"): localizedUnit = "س"
            case ("ar", "m"): localizedUnit = "د"
            case ("he", "d"): localizedUnit = "י'"
            case ("he", "h"): localizedUnit = "ש'"
            case ("he", "m"): localizedUnit = "ד'"
            default: localizedUnit = unit
            }
            let replacement = "\(isLessThan ? "<" : "")\(num)\(localizedUnit)"
            if let swiftRange = Range(fullRange, in: out) {
                out.replaceSubrange(swiftRange, with: replacement)
            }
        }
        return out
    }

    public static func isStatusKeywordReset(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        return trimmed.isEmpty
            || trimmed == "--"
            || trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" || lower == "ready"
            || trimmed == "未知" || lower == "unknown"
            || trimmed == "配额充足" || trimmed == "配額充足"
    }
}

// MARK: - Pairing Handoff Ticket (iPhone QR scan -> WatchConnectivity -> Watch P-256 handshake)

nonisolated public struct WatchPairingTicket: Codable, Equatable, Sendable {
    public let host: String
    public let port: Int
    public let code: String
    public let ssl: Bool
    public let lanHost: String?
    public let lanPort: Int?
    public let ddnsHost: String?
    public let relayHost: String?
    public let os: String?
    public let platform: String?
    public let e2eePubKey: String?
    public let cfAccessClientId: String?
    public let cfAccessClientSecret: String?
    public let sentAtMs: Int64

    public init(
        host: String,
        port: Int,
        code: String,
        ssl: Bool,
        lanHost: String? = nil,
        lanPort: Int? = nil,
        ddnsHost: String? = nil,
        relayHost: String? = nil,
        os: String? = nil,
        platform: String? = nil,
        e2eePubKey: String? = nil,
        cfAccessClientId: String? = nil,
        cfAccessClientSecret: String? = nil,
        sentAtMs: Int64 = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
    ) {
        self.host = host
        self.port = port
        self.code = code
        self.ssl = ssl
        self.lanHost = lanHost
        self.lanPort = lanPort
        self.ddnsHost = ddnsHost
        self.relayHost = relayHost
        self.os = os
        self.platform = platform
        self.e2eePubKey = e2eePubKey
        self.cfAccessClientId = cfAccessClientId
        self.cfAccessClientSecret = cfAccessClientSecret
        self.sentAtMs = sentAtMs
    }

    public static func from(dictionary: [String: Any]) -> WatchPairingTicket? {
        guard let host = (dictionary["host"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !host.isEmpty,
              let code = (dictionary["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !code.isEmpty else {
            return nil
        }
        let port = (dictionary["port"] as? Int) ?? (dictionary["port"] as? NSNumber)?.intValue ?? 443
        let ssl = (dictionary["ssl"] as? Bool) ?? (dictionary["ssl"] as? NSNumber)?.boolValue ?? (port == 443)
        let lanPort = (dictionary["lanPort"] as? Int) ?? (dictionary["lanPort"] as? NSNumber)?.intValue
        let sentAtMs = (dictionary["sentAtMs"] as? Int64)
            ?? (dictionary["sentAtMs"] as? NSNumber)?.int64Value
            ?? Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        return WatchPairingTicket(
            host: host,
            port: port,
            code: code,
            ssl: ssl,
            lanHost: dictionary["lanHost"] as? String,
            lanPort: lanPort,
            ddnsHost: dictionary["ddnsHost"] as? String,
            relayHost: dictionary["relayHost"] as? String,
            os: dictionary["os"] as? String,
            platform: dictionary["platform"] as? String,
            e2eePubKey: dictionary["e2eePubKey"] as? String,
            cfAccessClientId: dictionary["cfAccessClientId"] as? String,
            cfAccessClientSecret: dictionary["cfAccessClientSecret"] as? String,
            sentAtMs: sentAtMs
        )
    }

    public var hostDisplayName: String {
        switch (platform ?? os)?.lowercased() {
        case "windows", "win": return WatchL10n.tr("Windows 主机")
        case "linux": return WatchL10n.tr("Linux 主机")
        case "darwin", "macos", "mac": return WatchL10n.tr("Mac 主机")
        default: return WatchL10n.tr("开发主机")
        }
    }

    public static func formatURL(host: String, port: Int, ssl: Bool) -> String {
        let scheme = ssl ? "https://" : "http://"
        var h = host.trimmingCharacters(in: .whitespacesAndNewlines)
        if !h.hasPrefix("["), h.filter({ $0 == ":" }).count >= 2 {
            h = "[\(h)]"
        }
        if (ssl && port == 443) || (!ssl && port == 80) {
            return "\(scheme)\(h)"
        }
        return "\(scheme)\(h):\(port)"
    }

    public var candidateBaseURLs: [String] {
        var urls: [String] = []
        func appendUnique(_ raw: String?) {
            guard let clean = raw?.trimmingCharacters(in: CharacterSet(charactersIn: " /")), !clean.isEmpty else { return }
            if !urls.contains(clean) { urls.append(clean) }
        }
        if let relay = relayHost?.trimmingCharacters(in: .whitespacesAndNewlines), !relay.isEmpty {
            let full = relay.contains("://") ? relay : "https://\(relay)"
            appendUnique(full)
        }
        appendUnique(Self.formatURL(host: host, port: port, ssl: ssl))
        if let ddns = ddnsHost?.trimmingCharacters(in: .whitespacesAndNewlines), !ddns.isEmpty {
            let full = ddns.contains("://") ? ddns : "https://\(ddns)"
            appendUnique(full)
        }
        if let lan = lanHost?.trimmingCharacters(in: .whitespacesAndNewlines), !lan.isEmpty {
            let lp = lanPort ?? 58900
            appendUnique(Self.formatURL(host: lan, port: lp, ssl: false))
        }
        return urls
    }
}

// MARK: - Independent Watch Gateway Profile (Stored in Watch App Group; Secrets in Watch Keychain)

nonisolated public struct WatchGatewayProfile: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public var gatewayId: String?
    public var displayName: String
    public var deviceId: String
    public var primaryURL: String
    public var lanURL: String?
    public var relayURL: String?
    public var ddnsURL: String?
    public var e2eeRequiredHosts: [String]
    public var cfAccessOrigin: String?
    public var pairedAt: Date

    public init(
        id: String = UUID().uuidString,
        gatewayId: String? = nil,
        displayName: String,
        deviceId: String,
        primaryURL: String,
        lanURL: String? = nil,
        relayURL: String? = nil,
        ddnsURL: String? = nil,
        e2eeRequiredHosts: [String] = [],
        cfAccessOrigin: String? = nil,
        pairedAt: Date = Date()
    ) {
        self.id = id
        self.gatewayId = gatewayId
        self.displayName = displayName
        self.deviceId = deviceId
        self.primaryURL = primaryURL
        self.lanURL = lanURL
        self.relayURL = relayURL
        self.ddnsURL = ddnsURL
        self.e2eeRequiredHosts = e2eeRequiredHosts
        self.cfAccessOrigin = cfAccessOrigin
        self.pairedAt = pairedAt
    }

    public func candidateURLs(preferCellular: Bool) -> [URL] {
        var ordered: [String] = []
        func push(_ raw: String?) {
            guard let clean = raw?.trimmingCharacters(in: CharacterSet(charactersIn: " /")), !clean.isEmpty else { return }
            if !ordered.contains(clean) { ordered.append(clean) }
        }
        if preferCellular {
            push(relayURL)
            push(primaryURL)
            push(ddnsURL)
            push(lanURL)
        } else {
            push(lanURL)
            push(relayURL)
            push(primaryURL)
            push(ddnsURL)
        }
        return ordered.compactMap { URL(string: $0) }
    }
}

// MARK: - Companion State (Synced from iPhone via `updateApplicationContext`; strictly zero secrets)

nonisolated public struct WatchCompanionHostInfo: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let gatewayId: String?
    public let name: String

    public init(id: String, gatewayId: String? = nil, name: String) {
        self.id = id
        self.gatewayId = gatewayId
        self.name = name
    }
}

nonisolated public struct WatchCompanionState: Codable, Equatable, Sendable {
    public let isReady: Bool
    public let activeProfileId: String?
    public let activeGatewayId: String?
    public let activeHostName: String?
    public let hosts: [WatchCompanionHostInfo]
    public let updatedAtMs: Int64
    public let iosAppLanguage: String?
    public let watchLanguageOverride: String?
    public let watchLanguageUpdatedAtMs: Int64?

    public static let unavailable = WatchCompanionState(
        isReady: false,
        activeProfileId: nil,
        activeGatewayId: nil,
        activeHostName: nil,
        hosts: [],
        updatedAtMs: 0,
        iosAppLanguage: nil,
        watchLanguageOverride: nil,
        watchLanguageUpdatedAtMs: nil
    )

    public init(
        isReady: Bool,
        activeProfileId: String?,
        activeGatewayId: String?,
        activeHostName: String?,
        hosts: [WatchCompanionHostInfo],
        updatedAtMs: Int64,
        iosAppLanguage: String? = nil,
        watchLanguageOverride: String? = nil,
        watchLanguageUpdatedAtMs: Int64? = nil
    ) {
        self.isReady = isReady
        self.activeProfileId = activeProfileId
        self.activeGatewayId = activeGatewayId
        self.activeHostName = activeHostName
        self.hosts = hosts
        self.updatedAtMs = updatedAtMs
        self.iosAppLanguage = iosAppLanguage
        self.watchLanguageOverride = watchLanguageOverride
        self.watchLanguageUpdatedAtMs = watchLanguageUpdatedAtMs
    }

    public static func from(context: [String: Any]) -> WatchCompanionState? {
        guard (context["type"] as? String) == "companion_state" else { return nil }
        let ready = (context["companionReady"] as? Bool)
            ?? (context["companionReady"] as? NSNumber)?.boolValue
            ?? false
        let activeProfileId = (context["activeProfileId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let activeGatewayId = (context["activeGatewayId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let activeHostName = (context["activeHostName"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let rawHosts = (context["hosts"] as? [[String: Any]]) ?? []
        let hosts: [WatchCompanionHostInfo] = rawHosts.compactMap { h in
            guard let id = (h["id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !id.isEmpty,
                  let name = (h["name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !name.isEmpty else {
                return nil
            }
            let gwId = (h["gatewayId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            return WatchCompanionHostInfo(id: id, gatewayId: gwId?.isEmpty == true ? nil : gwId, name: name)
        }
        let updatedAtMs = (context["updatedAtMs"] as? Int64)
            ?? (context["updatedAtMs"] as? NSNumber)?.int64Value
            ?? Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        let iosLangRaw = (context["iosAppLanguage"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let iosLang = (iosLangRaw?.isEmpty == false) ? WatchL10n.normalizeLanguageCode(iosLangRaw) : nil
        let watchLangRaw = (context["watchLanguageOverride"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let watchLang = (watchLangRaw?.isEmpty == false) ? WatchL10n.normalizePreference(watchLangRaw) : nil
        let watchLangTs = (context["watchLanguageUpdatedAtMs"] as? Int64)
            ?? (context["watchLanguageUpdatedAtMs"] as? NSNumber)?.int64Value
        return WatchCompanionState(
            isReady: ready,
            activeProfileId: activeProfileId?.isEmpty == true ? nil : activeProfileId,
            activeGatewayId: activeGatewayId?.isEmpty == true ? nil : activeGatewayId,
            activeHostName: activeHostName?.isEmpty == true ? nil : activeHostName,
            hosts: hosts,
            updatedAtMs: updatedAtMs,
            iosAppLanguage: iosLang,
            watchLanguageOverride: watchLang,
            watchLanguageUpdatedAtMs: watchLangTs
        )
    }
}

// MARK: - Watch Domain Models (Sessions, Approvals, Quota, Workspaces)

nonisolated public struct WatchConversationSummary: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let title: String
    public let status: String // "WAITING_APPROVAL" | "RUNNING" | "COMPLETED" | "FAILED" | "CANCELLED"
    public let stepCount: Int
    public let hasPendingAction: Bool
    public let isHighRisk: Bool
    public let pendingSummary: String?
    public let pendingCommand: String?
    public let pendingStepIndex: Int?
    public let pendingActionKind: String?
    public let runningTaskCount: Int
    public let activeTaskCommand: String?
    public let lastUpdated: Date

    public init(
        id: String,
        title: String,
        status: String,
        stepCount: Int,
        hasPendingAction: Bool = false,
        isHighRisk: Bool = false,
        pendingSummary: String? = nil,
        pendingCommand: String? = nil,
        pendingStepIndex: Int? = nil,
        pendingActionKind: String? = nil,
        runningTaskCount: Int = 0,
        activeTaskCommand: String? = nil,
        lastUpdated: Date = Date()
    ) {
        self.id = id
        self.title = title
        self.status = status
        self.stepCount = stepCount
        self.hasPendingAction = hasPendingAction
        self.isHighRisk = isHighRisk
        self.pendingSummary = pendingSummary
        self.pendingCommand = pendingCommand
        self.pendingStepIndex = pendingStepIndex
        self.pendingActionKind = pendingActionKind
        self.runningTaskCount = runningTaskCount
        self.activeTaskCommand = activeTaskCommand
        self.lastUpdated = lastUpdated
    }

    public var isRunning: Bool {
        status == "RUNNING" || runningTaskCount > 0
    }
}

nonisolated public struct WatchInteractionOption: Codable, Equatable, Sendable {
    public let id: String
    public let label: String
    public let scope: Int?
    public let isDeny: Bool?
}

nonisolated public struct WatchPendingInteraction: Codable, Equatable, Sendable {
    public let trajectoryId: String
    public let stepIndex: Int
    public let type: String
    public let title: String
    public let commandOrTarget: String
    public let riskLevel: String? // "high" | "medium" | "low"
    public let defaultOptionId: String?
    public let options: [WatchInteractionOption]
    public let target: String?
    public let isSingleQuestion: Bool

    public var isHighRisk: Bool {
        riskLevel?.lowercased() == "high"
    }
}

nonisolated public struct WatchStepItem: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let kind: String // "done" | "running" | "queued"
    public let text: String
}

nonisolated public struct WatchChatMessage: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let role: String // "user" | "agent" | "error"
    public let text: String

    public init(id: String, role: String, text: String) {
        self.id = id
        self.role = role
        self.text = text
    }
}

nonisolated public struct WatchConversationDetail: Codable, Equatable, Sendable {
    public let cascadeId: String
    public let title: String
    public let status: String
    public let stepCount: Int
    public let elapsedText: String
    public let latestAgentText: String
    public let pendingInteraction: WatchPendingInteraction?
    public let canProceed: Bool
    public let proceedArtifactUri: String?
    public let activeModel: String?
    public let cascadeConfigRaw: String?
    public let recentSteps: [WatchStepItem]
    public let recentMessages: [WatchChatMessage]?

    public init(
        cascadeId: String,
        title: String,
        status: String,
        stepCount: Int,
        elapsedText: String,
        latestAgentText: String,
        pendingInteraction: WatchPendingInteraction?,
        canProceed: Bool,
        proceedArtifactUri: String?,
        activeModel: String?,
        cascadeConfigRaw: String?,
        recentSteps: [WatchStepItem],
        recentMessages: [WatchChatMessage]? = nil
    ) {
        self.cascadeId = cascadeId
        self.title = title
        self.status = status
        self.stepCount = stepCount
        self.elapsedText = elapsedText
        self.latestAgentText = latestAgentText
        self.pendingInteraction = pendingInteraction
        self.canProceed = canProceed
        self.proceedArtifactUri = proceedArtifactUri
        self.activeModel = activeModel
        self.cascadeConfigRaw = cascadeConfigRaw
        self.recentSteps = recentSteps
        self.recentMessages = recentMessages
    }

    private enum CodingKeys: String, CodingKey {
        case cascadeId, title, status, stepCount, elapsedText, latestAgentText
        case pendingInteraction, canProceed, proceedArtifactUri, activeModel
        case cascadeConfigRaw, recentSteps, recentMessages
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        cascadeId = try c.decode(String.self, forKey: .cascadeId)
        title = try c.decode(String.self, forKey: .title)
        status = try c.decode(String.self, forKey: .status)
        stepCount = try c.decode(Int.self, forKey: .stepCount)
        elapsedText = try c.decode(String.self, forKey: .elapsedText)
        latestAgentText = try c.decode(String.self, forKey: .latestAgentText)
        pendingInteraction = try c.decodeIfPresent(WatchPendingInteraction.self, forKey: .pendingInteraction)
        canProceed = try c.decode(Bool.self, forKey: .canProceed)
        proceedArtifactUri = try c.decodeIfPresent(String.self, forKey: .proceedArtifactUri)
        activeModel = try c.decodeIfPresent(String.self, forKey: .activeModel)
        cascadeConfigRaw = try c.decodeIfPresent(String.self, forKey: .cascadeConfigRaw)
        recentSteps = try c.decodeIfPresent([WatchStepItem].self, forKey: .recentSteps) ?? []
        recentMessages = try c.decodeIfPresent([WatchChatMessage].self, forKey: .recentMessages)
    }

    public var resolvedMessages: [WatchChatMessage] {
        if let recentMessages, !recentMessages.isEmpty {
            return recentMessages
        }
        let trimmed = latestAgentText.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty {
            return [WatchChatMessage(id: "latest-agent", role: "agent", text: trimmed)]
        }
        return []
    }
}

/// Cleans and bounds gateway trajectory messages for Apple Watch's small screen and 65 KB WCSession payload limit.
nonisolated public enum WatchMessageFormatter {
    public static let maxRecentMessages = 6
    public static let maxEarlierMessageChars = 360
    public static let maxLatestMessageChars = 900
    public static let maxLatestAgentChars = 600

    private static let headingRegex = try? NSRegularExpression(pattern: #"^\s{0,3}#{1,6}\s+"#)
    private static let blockquoteRegex = try? NSRegularExpression(pattern: #"^\s*>\s?"#)
    private static let bulletRegex = try? NSRegularExpression(pattern: #"^\s*[-*+]\s+"#)
    private static let hrRegex = try? NSRegularExpression(pattern: #"^\s*([-*_]\s*){3,}$"#)
    private static let imageRegex = try? NSRegularExpression(pattern: #"!\[([^\]]*)\]\([^)]+\)"#)
    private static let linkRegex = try? NSRegularExpression(pattern: #"\[([^\]]+)\]\([^)]+\)"#)
    private static let inlineCodeRegex = try? NSRegularExpression(pattern: #"`([^`\n]+)`"#)
    private static let boldRegex = try? NSRegularExpression(pattern: #"\*\*([^\n]+?)\*\*|__([^\n]+?)__"#)
    private static let strikeRegex = try? NSRegularExpression(pattern: #"~~([^\n]+?)~~"#)

    public static func cleanMarkdownForWatch(_ raw: String) -> String {
        let normalized = raw
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        guard !normalized.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return "" }

        let lines = normalized.components(separatedBy: "\n")
        var outLines: [String] = []
        var inCodeFence = false
        var fenceLang = ""
        var fenceLines: [String] = []

        func flushCodeFence() {
            let joined = fenceLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
            if !joined.isEmpty && fenceLines.count <= 4 && joined.count <= 120 {
                outLines.append(joined)
            } else {
                let cleanLang = fenceLang.trimmingCharacters(in: .whitespacesAndNewlines)
                if cleanLang.isEmpty {
                    outLines.append("[code …]")
                } else {
                    outLines.append("[\(String(cleanLang.prefix(16))) code …]")
                }
            }
            fenceLines.removeAll()
            fenceLang = ""
        }

        for line in lines {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") {
                if !inCodeFence {
                    inCodeFence = true
                    fenceLang = String(trimmed.dropFirst(3)).trimmingCharacters(in: .whitespaces)
                    fenceLines.removeAll()
                } else {
                    inCodeFence = false
                    flushCodeFence()
                }
                continue
            }
            if inCodeFence {
                fenceLines.append(line)
                continue
            }

            if let hrRegex {
                let ns = line as NSString
                if hrRegex.firstMatch(in: line, range: NSRange(location: 0, length: ns.length)) != nil {
                    continue
                }
            }

            var s = line
            if let headingRegex {
                s = headingRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "")
            }
            if let blockquoteRegex {
                s = blockquoteRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "")
            }
            if let bulletRegex {
                s = bulletRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "• ")
            }
            if let imageRegex {
                let ns = s as NSString
                let matches = imageRegex.matches(in: s, range: NSRange(location: 0, length: ns.length))
                for m in matches.reversed() {
                    let alt = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
                    let rep = alt.isEmpty ? "[image]" : "[\(alt)]"
                    if let r = Range(m.range, in: s) {
                        s.replaceSubrange(r, with: rep)
                    }
                }
            }
            if let linkRegex {
                s = linkRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "$1")
            }
            if let inlineCodeRegex {
                s = inlineCodeRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "$1")
            }
            if let boldRegex {
                s = boldRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "$1$2")
            }
            if let strikeRegex {
                s = strikeRegex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "$1")
            }
            let cleaned = s.trimmingCharacters(in: .whitespaces)
            if cleaned.isEmpty {
                if outLines.last != "" && !outLines.isEmpty {
                    outLines.append("")
                }
            } else {
                outLines.append(cleaned)
            }
        }
        if inCodeFence {
            flushCodeFence()
        }
        while outLines.last == "" {
            outLines.removeLast()
        }
        return outLines.joined(separator: "\n")
    }

    public static func truncate(_ text: String, maxChars: Int) -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard maxChars > 1, trimmed.count > maxChars else { return trimmed }
        return String(trimmed.prefix(maxChars - 1)).trimmingCharacters(in: .whitespacesAndNewlines) + "…"
    }

    /// Extracts bounded `user`/`agent`/`error` context messages and prefers a real `agent`/`error`
    /// reply for `latestAgentText` (preventing `tools` or `step_plan` summaries from shadowing real prose).
    public static func extractContext(from rawMessages: [[String: Any]]) -> (recentMessages: [WatchChatMessage], latestAgentText: String) {
        let nonChatTypes: Set<String> = ["tools", "step_plan", "subagent", "workflow", "ask_question"]
        var chatCandidates: [(id: String, role: String, text: String)] = []
        var fallbackNonUserText = ""

        for (idx, m) in rawMessages.enumerated() {
            let typeLower = ((m["type"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let roleLower = ((m["role"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let primaryText = (m["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let fallbackContent = (m["content"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let rawText = primaryText.isEmpty ? fallbackContent : primaryText
            guard !rawText.isEmpty else { continue }

            let cleaned = cleanMarkdownForWatch(rawText)
            guard !cleaned.isEmpty else { continue }

            let msgId = ((m["id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? "m-\(idx)"

            if typeLower == "user" || (typeLower.isEmpty && roleLower == "user") {
                chatCandidates.append((id: msgId, role: "user", text: cleaned))
            } else if typeLower == "error" {
                chatCandidates.append((id: msgId, role: "error", text: cleaned))
                fallbackNonUserText = cleaned
            } else if typeLower == "agent" || (typeLower.isEmpty && (roleLower == "assistant" || roleLower == "agent") && !nonChatTypes.contains(typeLower)) {
                chatCandidates.append((id: msgId, role: "agent", text: cleaned))
                fallbackNonUserText = cleaned
            } else if !nonChatTypes.contains(typeLower) && roleLower != "user" && typeLower.isEmpty {
                chatCandidates.append((id: msgId, role: "agent", text: cleaned))
                fallbackNonUserText = cleaned
            } else if typeLower != "user" && roleLower != "user" {
                fallbackNonUserText = cleaned
            }
        }

        let tail = Array(chatCandidates.suffix(maxRecentMessages))
        let boundedMessages: [WatchChatMessage] = tail.enumerated().map { idx, item in
            let isLast = (idx == tail.count - 1)
            let cap = isLast ? maxLatestMessageChars : maxEarlierMessageChars
            return WatchChatMessage(
                id: item.id,
                role: item.role,
                text: truncate(item.text, maxChars: cap)
            )
        }

        let preferredAgent = chatCandidates.last(where: { $0.role == "agent" || $0.role == "error" })?.text ?? fallbackNonUserText
        let latestAgentText = truncate(preferredAgent, maxChars: maxLatestAgentChars)
        return (boundedMessages, latestAgentText)
    }
}

nonisolated public struct WatchWorkspaceItem: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let name: String
    public let uri: String
    public let hostName: String
}

nonisolated public struct WatchQuotaBucket: Codable, Equatable, Sendable {
    public let remainingPercent: Double
    public let resetText: String
    public let pacePosition: Double? // 0.0...1.0 expected remaining threshold for Pace Cursor; nil when unavailable

    public init(remainingPercent: Double, resetText: String, pacePosition: Double? = nil) {
        self.remainingPercent = max(0, min(100, remainingPercent))
        self.resetText = resetText
        if let pacePosition, pacePosition.isFinite {
            self.pacePosition = max(0.05, min(0.95, pacePosition))
        } else {
            self.pacePosition = nil
        }
    }

    public var intPercent: Int {
        Int(remainingPercent.rounded())
    }
}

nonisolated public struct WatchAccountQuotaSummary: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let displayName: String
    public let email: String
    public let subscriptionTier: String?
    public let isCurrent: Bool
    public let gemini5h: WatchQuotaBucket?
    public let geminiWeekly: WatchQuotaBucket?
    public let claude5h: WatchQuotaBucket?
    public let claudeWeekly: WatchQuotaBucket?

    public init(
        id: String,
        displayName: String,
        email: String,
        subscriptionTier: String? = nil,
        isCurrent: Bool,
        gemini5h: WatchQuotaBucket?,
        geminiWeekly: WatchQuotaBucket?,
        claude5h: WatchQuotaBucket?,
        claudeWeekly: WatchQuotaBucket?
    ) {
        self.id = id
        self.displayName = displayName
        self.email = email
        self.subscriptionTier = subscriptionTier
        self.isCurrent = isCurrent
        self.gemini5h = gemini5h
        self.geminiWeekly = geminiWeekly
        self.claude5h = claude5h
        self.claudeWeekly = claudeWeekly
    }

    public var shortLabel: String {
        let trimmedName = displayName.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedName.isEmpty { return trimmedName }
        let trimmedEmail = email.trimmingCharacters(in: .whitespacesAndNewlines)
        if let at = trimmedEmail.firstIndex(of: "@") {
            let prefix = String(trimmedEmail[..<at])
            if !prefix.isEmpty { return prefix }
        }
        return trimmedEmail
    }

    public var hasAnyQuota: Bool {
        gemini5h != nil || geminiWeekly != nil || claude5h != nil || claudeWeekly != nil
    }
}

nonisolated public struct WatchComplicationQuotaDisplay: Equatable, Sendable {
    public let providerName: String   // "Gemini" | "Claude"
    public let windowLabel: String    // "5h" | "7d"
    public let bucket: WatchQuotaBucket
    public let secondaryWindowLabel: String?
    public let secondaryPercent: Int?
    public let secondaryBucket: WatchQuotaBucket?

    public init(
        providerName: String,
        windowLabel: String,
        bucket: WatchQuotaBucket,
        secondaryWindowLabel: String? = nil,
        secondaryPercent: Int? = nil,
        secondaryBucket: WatchQuotaBucket? = nil
    ) {
        self.providerName = providerName
        self.windowLabel = windowLabel
        self.bucket = bucket
        self.secondaryWindowLabel = secondaryWindowLabel
        self.secondaryPercent = secondaryPercent ?? secondaryBucket?.intPercent
        self.secondaryBucket = secondaryBucket
    }

    public var bucket5h: WatchQuotaBucket? {
        if windowLabel == "5h" { return bucket }
        if secondaryWindowLabel == "5h" { return secondaryBucket }
        return nil
    }

    public var bucket7d: WatchQuotaBucket? {
        if windowLabel == "7d" { return bucket }
        if secondaryWindowLabel == "7d" { return secondaryBucket }
        return nil
    }

    public var hasDualWindows: Bool {
        secondaryWindowLabel != nil && secondaryBucket != nil
    }
}

nonisolated public enum WatchDeepLinkTarget: Equatable, Sendable {
    case home
    case quota
    case voice
    case pending
    case cascade(cascadeId: String, gatewayId: String?)
}

nonisolated public enum WatchDeepLinkParser {
    private static let safeCascadeIDRegex = try! NSRegularExpression(
        pattern: #"^(?:local_draft_|draft_)?[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#
    )

    public static func isValidCascadeId(_ raw: String) -> Bool {
        guard !raw.isEmpty, raw.utf8.count <= 145 else { return false }
        let range = NSRange(raw.startIndex..<raw.endIndex, in: raw)
        return safeCascadeIDRegex.firstMatch(in: raw, options: [], range: range) != nil
    }

    public static func parse(_ url: URL) -> WatchDeepLinkTarget? {
        guard let components = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            return nil
        }
        let scheme = (components.scheme ?? "").lowercased()
        guard scheme == "multigravity-watch" || scheme == "antigravity" || scheme == "multigravity" || scheme == "agy" else {
            return nil
        }
        let host = (components.host ?? "").lowercased()
        let pathSegments = url.pathComponents.filter { $0 != "/" && !$0.isEmpty }
        let queryGw = components.queryItems?
            .first(where: { $0.name == "gw" || $0.name == "gatewayId" || $0.name == "gateway_id" })?
            .value?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedGw = (queryGw?.isEmpty == false) ? queryGw : nil

        switch host {
        case "home":
            return .home
        case "quota":
            return .quota
        case "voice":
            return .voice
        case "pending":
            return .pending
        case "cascade":
            if pathSegments.count > 1 { return nil }
            let cid = (pathSegments.first ?? components.queryItems?.first(where: { $0.name == "id" || $0.name == "cascadeId" })?.value ?? "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            if cid.isEmpty { return .home }
            guard isValidCascadeId(cid) else { return nil }
            return .cascade(cascadeId: cid, gatewayId: normalizedGw)
        default:
            return nil
        }
    }
}

nonisolated public struct WatchDashboardSnapshot: Codable, Equatable, Sendable {
    public let hostName: String
    public let connectionLabel: String // "5G 直连" | "Wi-Fi 直连" | "局域网" | "演示模式" | "iPhone"
    public let latencyMs: Int?
    public let isOnline: Bool
    public let geminiShort: WatchQuotaBucket
    public let geminiWeeklyPercent: Int
    public let claudeShort: WatchQuotaBucket
    public let claudeWeeklyPercent: Int
    public let gemini5h: WatchQuotaBucket?
    public let geminiWeekly: WatchQuotaBucket?
    public let claude5h: WatchQuotaBucket?
    public let claudeWeekly: WatchQuotaBucket?
    public let accounts: [WatchAccountQuotaSummary]
    public let hasQuotaData: Bool
    public let conversations: [WatchConversationSummary]
    public let syncedAt: Date

    public init(
        hostName: String,
        connectionLabel: String,
        latencyMs: Int?,
        isOnline: Bool,
        geminiShort: WatchQuotaBucket,
        geminiWeeklyPercent: Int,
        claudeShort: WatchQuotaBucket,
        claudeWeeklyPercent: Int,
        gemini5h: WatchQuotaBucket? = nil,
        geminiWeekly: WatchQuotaBucket? = nil,
        claude5h: WatchQuotaBucket? = nil,
        claudeWeekly: WatchQuotaBucket? = nil,
        accounts: [WatchAccountQuotaSummary] = [],
        hasQuotaData: Bool? = nil,
        conversations: [WatchConversationSummary],
        syncedAt: Date
    ) {
        self.hostName = hostName
        self.connectionLabel = connectionLabel
        self.latencyMs = latencyMs
        self.isOnline = isOnline
        self.geminiShort = geminiShort
        self.geminiWeeklyPercent = geminiWeeklyPercent
        self.claudeShort = claudeShort
        self.claudeWeeklyPercent = claudeWeeklyPercent
        self.gemini5h = gemini5h
        self.geminiWeekly = geminiWeekly
        self.claude5h = claude5h
        self.claudeWeekly = claudeWeekly
        self.accounts = accounts
        self.hasQuotaData = hasQuotaData ?? (gemini5h != nil || geminiWeekly != nil || claude5h != nil || claudeWeekly != nil || !accounts.isEmpty)
        self.conversations = conversations
        self.syncedAt = syncedAt
    }

    private enum CodingKeys: String, CodingKey {
        case hostName, connectionLabel, latencyMs, isOnline
        case geminiShort, geminiWeeklyPercent, claudeShort, claudeWeeklyPercent
        case gemini5h, geminiWeekly, claude5h, claudeWeekly
        case accounts, hasQuotaData
        case conversations, syncedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        hostName = try c.decode(String.self, forKey: .hostName)
        connectionLabel = try c.decode(String.self, forKey: .connectionLabel)
        latencyMs = try c.decodeIfPresent(Int.self, forKey: .latencyMs)
        isOnline = try c.decode(Bool.self, forKey: .isOnline)
        geminiShort = try c.decode(WatchQuotaBucket.self, forKey: .geminiShort)
        geminiWeeklyPercent = try c.decode(Int.self, forKey: .geminiWeeklyPercent)
        claudeShort = try c.decode(WatchQuotaBucket.self, forKey: .claudeShort)
        claudeWeeklyPercent = try c.decode(Int.self, forKey: .claudeWeeklyPercent)
        gemini5h = try c.decodeIfPresent(WatchQuotaBucket.self, forKey: .gemini5h)
        geminiWeekly = try c.decodeIfPresent(WatchQuotaBucket.self, forKey: .geminiWeekly)
        claude5h = try c.decodeIfPresent(WatchQuotaBucket.self, forKey: .claude5h)
        claudeWeekly = try c.decodeIfPresent(WatchQuotaBucket.self, forKey: .claudeWeekly)
        accounts = try c.decodeIfPresent([WatchAccountQuotaSummary].self, forKey: .accounts) ?? []
        if let decodedHasQuota = try c.decodeIfPresent(Bool.self, forKey: .hasQuotaData) {
            hasQuotaData = decodedHasQuota
        } else {
            hasQuotaData = (gemini5h != nil || geminiWeekly != nil || claude5h != nil || claudeWeekly != nil || !accounts.isEmpty)
        }
        conversations = try c.decode([WatchConversationSummary].self, forKey: .conversations)
        syncedAt = try c.decode(Date.self, forKey: .syncedAt)
    }

    public var currentAccount: WatchAccountQuotaSummary? {
        accounts.first(where: \.isCurrent) ?? accounts.first
    }

    public var resolvedGemini5h: WatchQuotaBucket? {
        guard hasQuotaData else { return nil }
        return gemini5h ?? currentAccount?.gemini5h
    }

    public var resolvedGeminiWeekly: WatchQuotaBucket? {
        guard hasQuotaData else { return nil }
        return geminiWeekly ?? currentAccount?.geminiWeekly
    }

    public var resolvedClaude5h: WatchQuotaBucket? {
        guard hasQuotaData else { return nil }
        return claude5h ?? currentAccount?.claude5h
    }

    public var resolvedClaudeWeekly: WatchQuotaBucket? {
        guard hasQuotaData else { return nil }
        return claudeWeekly ?? currentAccount?.claudeWeekly
    }

    /// Selects the tightest (lowest remaining %) bucket for glanceable surfaces (Home pill & Watch Complication):
    /// - Prioritizes Gemini (5h vs 7d, picking whichever is tighter so e.g. 5h 100% + 7d 4% surfaces `7d 4%`).
    /// - Falls back to Claude when Gemini buckets are unavailable.
    public var complicationPrimaryQuota: WatchComplicationQuotaDisplay? {
        if let g5 = resolvedGemini5h, let g7 = resolvedGeminiWeekly {
            if g7.remainingPercent < g5.remainingPercent {
                return WatchComplicationQuotaDisplay(
                    providerName: "Gemini",
                    windowLabel: "7d",
                    bucket: g7,
                    secondaryWindowLabel: "5h",
                    secondaryPercent: g5.intPercent,
                    secondaryBucket: g5
                )
            }
            return WatchComplicationQuotaDisplay(
                providerName: "Gemini",
                windowLabel: "5h",
                bucket: g5,
                secondaryWindowLabel: "7d",
                secondaryPercent: g7.intPercent,
                secondaryBucket: g7
            )
        }
        if let g7 = resolvedGeminiWeekly {
            return WatchComplicationQuotaDisplay(providerName: "Gemini", windowLabel: "7d", bucket: g7, secondaryWindowLabel: nil, secondaryPercent: nil, secondaryBucket: nil)
        }
        if let g5 = resolvedGemini5h {
            return WatchComplicationQuotaDisplay(providerName: "Gemini", windowLabel: "5h", bucket: g5, secondaryWindowLabel: nil, secondaryPercent: nil, secondaryBucket: nil)
        }
        if let c5 = resolvedClaude5h, let c7 = resolvedClaudeWeekly {
            if c7.remainingPercent < c5.remainingPercent {
                return WatchComplicationQuotaDisplay(providerName: "Claude", windowLabel: "7d", bucket: c7, secondaryWindowLabel: "5h", secondaryPercent: c5.intPercent, secondaryBucket: c5)
            }
            return WatchComplicationQuotaDisplay(providerName: "Claude", windowLabel: "5h", bucket: c5, secondaryWindowLabel: "7d", secondaryPercent: c7.intPercent, secondaryBucket: c7)
        }
        if let c7 = resolvedClaudeWeekly {
            return WatchComplicationQuotaDisplay(providerName: "Claude", windowLabel: "7d", bucket: c7, secondaryWindowLabel: nil, secondaryPercent: nil, secondaryBucket: nil)
        }
        if let c5 = resolvedClaude5h {
            return WatchComplicationQuotaDisplay(providerName: "Claude", windowLabel: "5h", bucket: c5, secondaryWindowLabel: nil, secondaryPercent: nil, secondaryBucket: nil)
        }
        return nil
    }

    public var pendingApprovalCount: Int {
        conversations.filter(\.hasPendingAction).count
    }

    public var runningCount: Int {
        conversations.filter(\.isRunning).count
    }

    public static func emptyPlaceholder(
        hostName: String = "",
        connectionLabel: String = "",
        isOnline: Bool = false,
        now: Date = Date()
    ) -> WatchDashboardSnapshot {
        let zero = WatchQuotaBucket(remainingPercent: 0, resetText: "--", pacePosition: nil)
        return WatchDashboardSnapshot(
            hostName: hostName.isEmpty ? WatchL10n.tr("开发主机") : hostName,
            connectionLabel: connectionLabel.isEmpty ? WatchL10n.tr("离线") : connectionLabel,
            latencyMs: nil,
            isOnline: isOnline,
            geminiShort: zero,
            geminiWeeklyPercent: 0,
            claudeShort: zero,
            claudeWeeklyPercent: 0,
            gemini5h: nil,
            geminiWeekly: nil,
            claude5h: nil,
            claudeWeekly: nil,
            accounts: [],
            hasQuotaData: false,
            conversations: [],
            syncedAt: now
        )
    }

    public static func demoPlaceholder(now: Date = Date()) -> WatchDashboardSnapshot {
        let g5 = WatchQuotaBucket(remainingPercent: 74, resetText: "4h 12m", pacePosition: 0.82)
        let g7 = WatchQuotaBucket(remainingPercent: 88, resetText: "5d 14h", pacePosition: 0.79)
        let c5 = WatchQuotaBucket(remainingPercent: 86, resetText: "3h 36m", pacePosition: 0.72)
        let c7 = WatchQuotaBucket(remainingPercent: 92, resetText: "6d 2h", pacePosition: 0.87)
        let demoAccounts: [WatchAccountQuotaSummary] = [
            WatchAccountQuotaSummary(
                id: "demo-acct-1",
                displayName: "Primary",
                email: "dev@multigravity.app",
                subscriptionTier: "PRO",
                isCurrent: true,
                gemini5h: g5,
                geminiWeekly: g7,
                claude5h: c5,
                claudeWeekly: c7
            ),
            WatchAccountQuotaSummary(
                id: "demo-acct-2",
                displayName: "Backup",
                email: "work@multigravity.app",
                subscriptionTier: "PRO",
                isCurrent: false,
                gemini5h: WatchQuotaBucket(remainingPercent: 100, resetText: "已就绪", pacePosition: nil),
                geminiWeekly: WatchQuotaBucket(remainingPercent: 64, resetText: "4d 8h", pacePosition: 0.62),
                claude5h: WatchQuotaBucket(remainingPercent: 95, resetText: "4h 40m", pacePosition: 0.93),
                claudeWeekly: WatchQuotaBucket(remainingPercent: 78, resetText: "4d 8h", pacePosition: 0.62)
            ),
        ]
        return WatchDashboardSnapshot(
            hostName: WatchL10n.tr("直连主机"),
            connectionLabel: WatchL10n.tr("5G 直连"),
            latencyMs: 38,
            isOnline: true,
            geminiShort: g5,
            geminiWeeklyPercent: 88,
            claudeShort: c5,
            claudeWeeklyPercent: 92,
            gemini5h: g5,
            geminiWeekly: g7,
            claude5h: c5,
            claudeWeekly: c7,
            accounts: demoAccounts,
            hasQuotaData: true,
            conversations: [
                WatchConversationSummary(
                    id: "demo-highrisk-1",
                    title: WatchL10n.tr("发布 v1.4.2 流水线"),
                    status: "WAITING_APPROVAL",
                    stepCount: 18,
                    hasPendingAction: true,
                    isHighRisk: true,
                    pendingSummary: WatchL10n.tr("强制推送分支"),
                    pendingCommand: "git push --force origin release/v1.4",
                    pendingStepIndex: 18,
                    pendingActionKind: "run_command",
                    lastUpdated: now
                ),
                WatchConversationSummary(
                    id: "demo-running-1",
                    title: WatchL10n.tr("重构 E2EE 中继"),
                    status: "RUNNING",
                    stepCount: 14,
                    runningTaskCount: 2,
                    activeTaskCommand: "go test ./internal/...",
                    lastUpdated: now.addingTimeInterval(-35)
                ),
                WatchConversationSummary(
                    id: "demo-std-1",
                    title: WatchL10n.tr("核心协议回归测试"),
                    status: "WAITING_APPROVAL",
                    stepCount: 14,
                    hasPendingAction: true,
                    isHighRisk: false,
                    pendingSummary: WatchL10n.tr("运行终端命令"),
                    pendingCommand: "go test ./internal/e2ee ./internal/proxy",
                    pendingStepIndex: 14,
                    pendingActionKind: "run_command",
                    lastUpdated: now.addingTimeInterval(-70)
                ),
                WatchConversationSummary(
                    id: "demo-done-1",
                    title: WatchL10n.tr("发布说明自动整理"),
                    status: "COMPLETED",
                    stepCount: 9,
                    lastUpdated: now.addingTimeInterval(-180)
                ),
            ],
            syncedAt: now
        )
    }
}

// MARK: - Canonical `/api/v1/cockpit/quotas` Parser (Shared by Standalone Watch & Tests)

nonisolated public struct WatchParsedQuotas: Equatable, Sendable {
    public let gemini5h: WatchQuotaBucket?
    public let geminiWeekly: WatchQuotaBucket?
    public let claude5h: WatchQuotaBucket?
    public let claudeWeekly: WatchQuotaBucket?
    public let accounts: [WatchAccountQuotaSummary]
    public let hasQuotaData: Bool

    public var legacyGeminiShort: WatchQuotaBucket {
        gemini5h ?? geminiWeekly ?? WatchQuotaBucket(remainingPercent: 0, resetText: "--", pacePosition: nil)
    }

    public var legacyGeminiWeeklyPercent: Int {
        (geminiWeekly ?? gemini5h)?.intPercent ?? 0
    }

    public var legacyClaudeShort: WatchQuotaBucket {
        claude5h ?? claudeWeekly ?? WatchQuotaBucket(remainingPercent: 0, resetText: "--", pacePosition: nil)
    }

    public var legacyClaudeWeeklyPercent: Int {
        (claudeWeekly ?? claude5h)?.intPercent ?? 0
    }
}

nonisolated public enum WatchQuotaParser {
    public static let maxAccounts = 12

    private static let dateLock = NSLock()
    private nonisolated(unsafe) static let isoFracFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()
    private nonisolated(unsafe) static let isoBasicFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()
    private static let fallbackFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.timeZone = TimeZone(secondsFromGMT: 0)
        df.dateFormat = "yyyy-MM-dd'T'HH:mm:ss"
        return df
    }()

    public static func calculatePacePosition(resetTime: String?, windowHours: Double, now: Date = Date()) -> Double? {
        guard let rt = resetTime?.trimmingCharacters(in: .whitespacesAndNewlines), !rt.isEmpty, windowHours > 0 else {
            return nil
        }
        dateLock.lock()
        let parsedDate: Date? = {
            if let d = isoFracFormatter.date(from: rt) { return d }
            if let d = isoBasicFormatter.date(from: rt) { return d }
            let clean = rt.components(separatedBy: ".").first ?? rt
            return fallbackFormatter.date(from: clean)
        }()
        dateLock.unlock()
        guard let date = parsedDate else { return nil }
        let remainingSeconds = date.timeIntervalSince(now)
        guard remainingSeconds > 0 else { return nil }
        let expectedFraction = remainingSeconds / (windowHours * 3600.0)
        return max(0.05, min(0.95, expectedFraction))
    }

    private static func doubleValue(_ any: Any?) -> Double? {
        if let d = any as? Double { return d }
        if let i = any as? Int { return Double(i) }
        if let n = any as? NSNumber { return n.doubleValue }
        return nil
    }

    private static func parseBucket(_ dict: [String: Any]?, windowHours: Double, now: Date) -> WatchQuotaBucket? {
        guard let dict else { return nil }
        let pct: Double
        if let rp = doubleValue(dict["remaining_percent"]) ?? doubleValue(dict["remainingPercent"]) {
            pct = rp
        } else if let rf = doubleValue(dict["remaining_fraction"]) ?? doubleValue(dict["remainingFraction"]) {
            pct = rf <= 1.0 ? rf * 100.0 : rf
        } else {
            return nil
        }
        let resetFriendlyRaw = (dict["reset_friendly"] as? String)
            ?? (dict["resetFriendly"] as? String)
            ?? (dict["reset_time_friendly"] as? String)
            ?? (dict["reset_in"] as? String)
            ?? "--"
        let resetClean = String(resetFriendlyRaw.trimmingCharacters(in: .whitespacesAndNewlines).prefix(18))
        let resetTime = (dict["reset_time"] as? String) ?? (dict["resetTime"] as? String)
        let pace = calculatePacePosition(resetTime: resetTime, windowHours: windowHours, now: now)
        return WatchQuotaBucket(
            remainingPercent: pct,
            resetText: resetClean.isEmpty ? "--" : resetClean,
            pacePosition: pace
        )
    }

    private static func parseAccount(_ dict: [String: Any], fallbackIndex: Int, now: Date) -> WatchAccountQuotaSummary? {
        let g5 = parseBucket(dict["gemini_5h"] as? [String: Any], windowHours: 5.0, now: now)
        let g7 = parseBucket(dict["gemini_weekly"] as? [String: Any], windowHours: 168.0, now: now)
        let c5 = parseBucket(dict["claude_5h"] as? [String: Any], windowHours: 5.0, now: now)
        let c7 = parseBucket(dict["claude_weekly"] as? [String: Any], windowHours: 168.0, now: now)
        guard g5 != nil || g7 != nil || c5 != nil || c7 != nil else { return nil }

        let email = String(((dict["email"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).prefix(48))
        let rawName = ((dict["name"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let idRaw = ((dict["id"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let id = !idRaw.isEmpty ? idRaw : (!email.isEmpty ? email : "acct-\(fallbackIndex)")
        let displayName: String = {
            if !rawName.isEmpty { return String(rawName.prefix(32)) }
            if let at = email.firstIndex(of: "@") {
                let prefix = String(email[..<at])
                if !prefix.isEmpty { return String(prefix.prefix(32)) }
            }
            return String(email.prefix(32))
        }()
        let tier = ((dict["subscription_tier"] as? String) ?? (dict["subscriptionTier"] as? String))?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let isCurrent = (dict["is_current"] as? Bool) ?? (dict["isCurrent"] as? Bool) ?? false

        return WatchAccountQuotaSummary(
            id: id,
            displayName: displayName,
            email: email,
            subscriptionTier: tier?.isEmpty == true ? nil : tier,
            isCurrent: isCurrent,
            gemini5h: g5,
            geminiWeekly: g7,
            claude5h: c5,
            claudeWeekly: c7
        )
    }

    public static func parse(from data: Data, now: Date = Date()) -> WatchParsedQuotas? {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return nil }

        var parsedAccounts: [WatchAccountQuotaSummary] = []
        var seenIds = Set<String>()

        if let currentDict = root["current_account"] as? [String: Any],
           var currentAcct = parseAccount(currentDict, fallbackIndex: 0, now: now) {
            if !currentAcct.isCurrent {
                currentAcct = WatchAccountQuotaSummary(
                    id: currentAcct.id,
                    displayName: currentAcct.displayName,
                    email: currentAcct.email,
                    subscriptionTier: currentAcct.subscriptionTier,
                    isCurrent: true,
                    gemini5h: currentAcct.gemini5h,
                    geminiWeekly: currentAcct.geminiWeekly,
                    claude5h: currentAcct.claude5h,
                    claudeWeekly: currentAcct.claudeWeekly
                )
            }
            seenIds.insert(currentAcct.id.lowercased())
            if !currentAcct.email.isEmpty { seenIds.insert(currentAcct.email.lowercased()) }
            parsedAccounts.append(currentAcct)
        }

        if let rawAccounts = root["accounts"] as? [[String: Any]] {
            for (idx, dict) in rawAccounts.enumerated() {
                guard let acct = parseAccount(dict, fallbackIndex: idx + 1, now: now) else { continue }
                let idKey = acct.id.lowercased()
                let emailKey = acct.email.lowercased()
                if seenIds.contains(idKey) || (!emailKey.isEmpty && seenIds.contains(emailKey)) {
                    continue
                }
                seenIds.insert(idKey)
                if !emailKey.isEmpty { seenIds.insert(emailKey) }
                parsedAccounts.append(acct)
                if parsedAccounts.count >= maxAccounts { break }
            }
        }

        // Ensure current account stays pinned first in display order.
        if let currentIdx = parsedAccounts.firstIndex(where: \.isCurrent), currentIdx > 0 {
            let cur = parsedAccounts.remove(at: currentIdx)
            parsedAccounts.insert(cur, at: 0)
        }

        if let active = parsedAccounts.first {
            return WatchParsedQuotas(
                gemini5h: active.gemini5h,
                geminiWeekly: active.geminiWeekly,
                claude5h: active.claude5h,
                claudeWeekly: active.claudeWeekly,
                accounts: parsedAccounts,
                hasQuotaData: true
            )
        }

        // Fallback: root object directly holds named buckets.
        if let rootAcct = parseAccount(root, fallbackIndex: 0, now: now) {
            return WatchParsedQuotas(
                gemini5h: rootAcct.gemini5h,
                geminiWeekly: rootAcct.geminiWeekly,
                claude5h: rootAcct.claude5h,
                claudeWeekly: rootAcct.claudeWeekly,
                accounts: [rootAcct],
                hasQuotaData: true
            )
        }

        // Legacy fallback: very old gateway shape using `models: [...]`.
        let legacyAccounts = (root["accounts"] as? [[String: Any]]) ?? []
        let legacyActive = legacyAccounts.first(where: { ($0["is_current"] as? Bool) == true }) ?? legacyAccounts.first ?? root
        if let models = (legacyActive["models"] as? [[String: Any]]) ?? (root["models"] as? [[String: Any]]), !models.isEmpty {
            func extractLegacy(isClaude: Bool) -> (WatchQuotaBucket?, WatchQuotaBucket?) {
                var shortBucket: WatchQuotaBucket?
                var weeklyBucket: WatchQuotaBucket?
                for m in models {
                    let name = ((m["model_name"] as? String) ?? (m["name"] as? String) ?? "").lowercased()
                    let matches = isClaude ? name.contains("claude") : (name.contains("gemini") || !name.contains("claude"))
                    guard matches else { continue }
                    guard let pct = doubleValue(m["remaining_percent"])
                        ?? doubleValue(m["remainingPercent"])
                        ?? doubleValue(m["percentage"]) else { continue }
                    let window = ((m["window"] as? String) ?? (m["quota_window"] as? String) ?? "").lowercased()
                    let resetStr = (m["reset_time_friendly"] as? String)
                        ?? (m["resetFriendly"] as? String)
                        ?? (m["reset_in"] as? String)
                        ?? "--"
                    let b = WatchQuotaBucket(remainingPercent: pct, resetText: String(resetStr.prefix(18)), pacePosition: nil)
                    if window.contains("week") || window.contains("7d") {
                        if weeklyBucket == nil || b.remainingPercent < weeklyBucket!.remainingPercent { weeklyBucket = b }
                    } else {
                        if shortBucket == nil || b.remainingPercent < shortBucket!.remainingPercent { shortBucket = b }
                    }
                }
                return (shortBucket, weeklyBucket)
            }
            let (g5, g7) = extractLegacy(isClaude: false)
            let (c5, c7) = extractLegacy(isClaude: true)
            if g5 != nil || g7 != nil || c5 != nil || c7 != nil {
                return WatchParsedQuotas(
                    gemini5h: g5,
                    geminiWeekly: g7,
                    claude5h: c5,
                    claudeWeekly: c7,
                    accounts: [],
                    hasQuotaData: true
                )
            }
        }

        return nil
    }
}

// MARK: - Watch Keychain & App Group Shared Store

nonisolated public final class WatchSharedStore: Sendable {
    public static let shared = WatchSharedStore()

    private let ioLock = NSLock()

    public enum SecretKey: String {
        case deviceToken = "watch.device_token"
        case e2eeKey = "watch.e2ee_key"
        case cfAccessClientId = "watch.cf_access_client_id"
        case cfAccessClientSecret = "watch.cf_access_client_secret"
    }

    private struct ProfileEnvelope: Codable {
        var activeProfileId: String?
        var profiles: [WatchGatewayProfile]
    }

    private init() {}

    private var containerURL: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: WatchConstants.appGroupID)
            ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
    }

    private var sharedDefaults: UserDefaults {
        UserDefaults(suiteName: WatchConstants.appGroupID) ?? .standard
    }

    public func loadStandalonePushEnabled() -> Bool {
        if sharedDefaults.object(forKey: WatchConstants.standalonePushKey) == nil {
            return true
        }
        return sharedDefaults.bool(forKey: WatchConstants.standalonePushKey)
    }

    public func saveStandalonePushEnabled(_ enabled: Bool) {
        sharedDefaults.set(enabled, forKey: WatchConstants.standalonePushKey)
    }

    public func loadDemoModeEnabled() -> Bool {
        sharedDefaults.bool(forKey: WatchConstants.demoModeKey)
    }

    public func saveDemoModeEnabled(_ enabled: Bool) {
        sharedDefaults.set(enabled, forKey: WatchConstants.demoModeKey)
    }

    public func loadLanguagePreference() -> String {
        WatchL10n.normalizePreference(sharedDefaults.string(forKey: WatchConstants.languagePreferenceKey))
    }

    public func loadLanguageUpdatedAtMs() -> Int64 {
        Int64(sharedDefaults.double(forKey: WatchConstants.languageUpdatedAtKey))
    }

    public func saveLanguagePreference(_ pref: String, updatedAtMs: Int64? = nil) {
        let normalized = WatchL10n.normalizePreference(pref)
        sharedDefaults.set(normalized, forKey: WatchConstants.languagePreferenceKey)
        let ts = updatedAtMs ?? Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        sharedDefaults.set(Double(ts), forKey: WatchConstants.languageUpdatedAtKey)
    }

    public func loadSyncedPhoneLanguage() -> String? {
        guard let raw = sharedDefaults.string(forKey: WatchConstants.syncedPhoneLanguageKey) else { return nil }
        return WatchL10n.normalizeLanguageCode(raw)
    }

    public func saveSyncedPhoneLanguage(_ code: String?) {
        if let norm = WatchL10n.normalizeLanguageCode(code) {
            sharedDefaults.set(norm, forKey: WatchConstants.syncedPhoneLanguageKey)
        } else {
            sharedDefaults.removeObject(forKey: WatchConstants.syncedPhoneLanguageKey)
        }
    }

    public static func makeWireDecoder() -> JSONDecoder {
        let dec = JSONDecoder()
        dec.dateDecodingStrategy = .millisecondsSince1970
        return dec
    }

    public func loadCompanionState() -> WatchCompanionState {
        ioLock.lock()
        defer { ioLock.unlock() }
        guard let url = containerURL?.appendingPathComponent(WatchConstants.companionStateFileName),
              let data = try? Data(contentsOf: url),
              let state = try? JSONDecoder().decode(WatchCompanionState.self, from: data) else {
            return .unavailable
        }
        return state
    }

    public func saveCompanionState(_ state: WatchCompanionState) {
        ioLock.lock()
        defer { ioLock.unlock() }
        guard let dir = containerURL else { return }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let url = dir.appendingPathComponent(WatchConstants.companionStateFileName)
        if let data = try? JSONEncoder().encode(state) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    public func loadProfiles() -> (activeId: String?, profiles: [WatchGatewayProfile]) {
        ioLock.lock()
        defer { ioLock.unlock() }
        guard let url = containerURL?.appendingPathComponent(WatchConstants.profilesFileName),
              let data = try? Data(contentsOf: url),
              let env = try? JSONDecoder().decode(ProfileEnvelope.self, from: data) else {
            return (nil, [])
        }
        return (env.activeProfileId, env.profiles)
    }

    public func saveProfiles(activeId: String?, profiles: [WatchGatewayProfile]) {
        ioLock.lock()
        defer { ioLock.unlock() }
        guard let dir = containerURL else { return }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let url = dir.appendingPathComponent(WatchConstants.profilesFileName)
        let env = ProfileEnvelope(activeProfileId: activeId, profiles: profiles)
        if let data = try? JSONEncoder().encode(env) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    public func loadSnapshot() -> WatchDashboardSnapshot? {
        ioLock.lock()
        defer { ioLock.unlock() }
        guard let url = containerURL?.appendingPathComponent(WatchConstants.snapshotFileName),
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        return try? JSONDecoder().decode(WatchDashboardSnapshot.self, from: data)
    }

    public func saveSnapshot(_ snapshot: WatchDashboardSnapshot, reloadWidgets: Bool = true) {
        ioLock.lock()
        if let dir = containerURL {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let url = dir.appendingPathComponent(WatchConstants.snapshotFileName)
            if let data = try? JSONEncoder().encode(snapshot) {
                try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
        }
        ioLock.unlock()
        if reloadWidgets {
            WidgetCenter.shared.reloadTimelines(ofKind: WatchConstants.quotaWidgetKind)
            WidgetCenter.shared.reloadTimelines(ofKind: WatchConstants.pendingWidgetKind)
        }
    }

    // MARK: - Keychain (Watch-local isolated credentials)

    private func keychainAccount(_ key: SecretKey, profileId: String) -> String {
        "p.\(profileId).\(key.rawValue)"
    }

    @discardableResult
    public func saveSecret(_ value: String, key: SecretKey, profileId: String) -> Bool {
        guard let data = value.data(using: .utf8) else { return false }
        let account = keychainAccount(key, profileId: profileId)
        ioLock.lock()
        defer { ioLock.unlock() }

        let baseQuery: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: WatchConstants.sharedKeychainService,
            kSecAttrAccount as String: account
        ]
        let attributesToUpdate: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]
        let updateStatus = SecItemUpdate(baseQuery as CFDictionary, attributesToUpdate as CFDictionary)
        if updateStatus == errSecSuccess {
            return true
        }
        if updateStatus == errSecItemNotFound {
            var addQuery = baseQuery
            addQuery[kSecValueData as String] = data
            addQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            return SecItemAdd(addQuery as CFDictionary, nil) == errSecSuccess
        }
        // Preserve existing credentials on transient lock/interaction errors instead of deleting them.
        if updateStatus == errSecInteractionNotAllowed
            || updateStatus == errSecAuthFailed
            || updateStatus == errSecUserCanceled {
            return false
        }
        SecItemDelete(baseQuery as CFDictionary)
        var addQuery = baseQuery
        addQuery[kSecValueData as String] = data
        addQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        return SecItemAdd(addQuery as CFDictionary, nil) == errSecSuccess
    }

    public func readSecret(key: SecretKey, profileId: String) -> String? {
        let account = keychainAccount(key, profileId: profileId)
        ioLock.lock()
        defer { ioLock.unlock() }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: WatchConstants.sharedKeychainService,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var result: AnyObject?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        guard status == errSecSuccess, let data = result as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    public func clearSecrets(profileId: String) {
        ioLock.lock()
        defer { ioLock.unlock() }
        for key in [SecretKey.deviceToken, .e2eeKey, .cfAccessClientId, .cfAccessClientSecret] {
            let query: [String: Any] = [
                kSecClass as String: kSecClassGenericPassword,
                kSecAttrService as String: WatchConstants.sharedKeychainService,
                kSecAttrAccount as String: keychainAccount(key, profileId: profileId)
            ]
            SecItemDelete(query as CFDictionary)
        }
    }
}
