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
    public static let quotaWidgetKind = "WatchQuotaComplication"
    public static let pendingWidgetKind = "WatchPendingComplication"
    public static let launcherWidgetKind = "WatchLauncherComplication"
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
        case "windows", "win": return String(localized: "Windows 主机")
        case "linux": return String(localized: "Linux 主机")
        case "darwin", "macos", "mac": return String(localized: "Mac 主机")
        default: return String(localized: "开发主机")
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

    public static let unavailable = WatchCompanionState(
        isReady: false,
        activeProfileId: nil,
        activeGatewayId: nil,
        activeHostName: nil,
        hosts: [],
        updatedAtMs: 0
    )

    public init(
        isReady: Bool,
        activeProfileId: String?,
        activeGatewayId: String?,
        activeHostName: String?,
        hosts: [WatchCompanionHostInfo],
        updatedAtMs: Int64
    ) {
        self.isReady = isReady
        self.activeProfileId = activeProfileId
        self.activeGatewayId = activeGatewayId
        self.activeHostName = activeHostName
        self.hosts = hosts
        self.updatedAtMs = updatedAtMs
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
        return WatchCompanionState(
            isReady: ready,
            activeProfileId: activeProfileId?.isEmpty == true ? nil : activeProfileId,
            activeGatewayId: activeGatewayId?.isEmpty == true ? nil : activeGatewayId,
            activeHostName: activeHostName?.isEmpty == true ? nil : activeHostName,
            hosts: hosts,
            updatedAtMs: updatedAtMs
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
    public let pacePosition: Double // 0.0...1.0 expected remaining threshold for Pace Cursor

    public init(remainingPercent: Double, resetText: String, pacePosition: Double = 0.75) {
        self.remainingPercent = max(0, min(100, remainingPercent))
        self.resetText = resetText
        self.pacePosition = max(0.05, min(0.95, pacePosition))
    }

    public var intPercent: Int {
        Int(remainingPercent.rounded())
    }
}

nonisolated public struct WatchDashboardSnapshot: Codable, Equatable, Sendable {
    public let hostName: String
    public let connectionLabel: String // "5G 直连" | "Wi-Fi 直连" | "局域网" | "演示模式"
    public let latencyMs: Int?
    public let isOnline: Bool
    public let geminiShort: WatchQuotaBucket
    public let geminiWeeklyPercent: Int
    public let claudeShort: WatchQuotaBucket
    public let claudeWeeklyPercent: Int
    public let conversations: [WatchConversationSummary]
    public let syncedAt: Date

    public var pendingApprovalCount: Int {
        conversations.filter(\.hasPendingAction).count
    }

    public var runningCount: Int {
        conversations.filter(\.isRunning).count
    }

    public static func demoPlaceholder(now: Date = Date()) -> WatchDashboardSnapshot {
        WatchDashboardSnapshot(
            hostName: String(localized: "直连主机"),
            connectionLabel: String(localized: "5G 直连"),
            latencyMs: 38,
            isOnline: true,
            geminiShort: WatchQuotaBucket(remainingPercent: 74, resetText: "4h12m", pacePosition: 0.82),
            geminiWeeklyPercent: 88,
            claudeShort: WatchQuotaBucket(remainingPercent: 86, resetText: "3h36m", pacePosition: 0.72),
            claudeWeeklyPercent: 92,
            conversations: [
                WatchConversationSummary(
                    id: "demo-highrisk-1",
                    title: String(localized: "发布 v1.4.2 流水线"),
                    status: "WAITING_APPROVAL",
                    stepCount: 18,
                    hasPendingAction: true,
                    isHighRisk: true,
                    pendingSummary: String(localized: "强制推送分支"),
                    pendingCommand: "git push --force origin release/v1.4",
                    pendingStepIndex: 18,
                    pendingActionKind: "run_command",
                    lastUpdated: now
                ),
                WatchConversationSummary(
                    id: "demo-running-1",
                    title: String(localized: "重构 E2EE 中继"),
                    status: "RUNNING",
                    stepCount: 14,
                    runningTaskCount: 2,
                    activeTaskCommand: "go test ./internal/...",
                    lastUpdated: now.addingTimeInterval(-35)
                ),
                WatchConversationSummary(
                    id: "demo-std-1",
                    title: String(localized: "核心协议回归测试"),
                    status: "WAITING_APPROVAL",
                    stepCount: 14,
                    hasPendingAction: true,
                    isHighRisk: false,
                    pendingSummary: String(localized: "运行终端命令"),
                    pendingCommand: "go test ./internal/e2ee ./internal/proxy",
                    pendingStepIndex: 14,
                    pendingActionKind: "run_command",
                    lastUpdated: now.addingTimeInterval(-70)
                ),
                WatchConversationSummary(
                    id: "demo-done-1",
                    title: String(localized: "发布说明自动整理"),
                    status: "COMPLETED",
                    stepCount: 9,
                    lastUpdated: now.addingTimeInterval(-180)
                ),
            ],
            syncedAt: now
        )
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
