import Foundation
import Network
import Observation
import WatchKit
import WidgetKit

public enum WatchRoute: Hashable {
    case standardApproval(cascadeId: String)
    case highRiskApproval(cascadeId: String)
    case quickReply(cascadeId: String)
    case voicePrompt
    case quotaGateway
    case sessionDetail(cascadeId: String)
    case complicationsPreview
    case languageSettings
}

public enum WatchPairingProgress: Equatable {
    case waitingForQR
    case ticketReceived
    case handshaking
    case completed(hostName: String)
    case failed(String)
}

public struct WatchDetailLoadResult: Sendable {
    public let detail: WatchConversationDetail
    public let didLoadLive: Bool
}

@Observable
@MainActor
public final class WatchAppModel {
    public static let shared = WatchAppModel()

    public var profiles: [WatchGatewayProfile] = []
    public var activeProfileId: String? = nil
    public var companionState: WatchCompanionState = .unavailable
    public var isDemoMode: Bool = false
    public var standalonePushEnabled: Bool = true
    public var pairingProgress: WatchPairingProgress = .waitingForQR

    public var snapshot: WatchDashboardSnapshot = .emptyPlaceholder()
    public var detailsByCascade: [String: WatchConversationDetail] = [:]
    public var workspaces: [WatchWorkspaceItem] = []
    public var connectionLabel: String = WatchL10n.tr("5G 直连")
    public var activeTransportIsCompanion: Bool = false
    public var isRefreshing: Bool = false
    public var actionFeedback: String? = nil
    public var navigationPath: [WatchRoute] = []
    public var languagePreference: String = WatchL10n.followPhonePreference
    public var syncedPhoneLanguage: String? = nil

    public var effectiveLanguageCode: String {
        WatchL10n.effectiveLanguageCode(
            preference: languagePreference,
            syncedPhoneLanguage: syncedPhoneLanguage
        )
    }

    public var effectiveLocale: Locale {
        WatchL10n.locale(for: effectiveLanguageCode)
    }

    public var isRTL: Bool {
        WatchL10n.isRTL(code: effectiveLanguageCode)
    }

    private enum NetworkPathKind {
        case offline, cellular, wifi, other
    }
    private var lastNetworkKind: NetworkPathKind = .cellular

    /// Optional deterministic screen override for simulator UI verification (`-screen <name>`).
    public var forcedScreenArg: String? = nil

    private let pathMonitor = NWPathMonitor()
    private let monitorQueue = DispatchQueue(label: "com.multigravity.watch.netmonitor")
    private var watchAPNsTokenHex: String? = nil
    private var inFlightPairingCode: String? = nil
    private var inFlightPairingTask: Task<(ok: Bool, deviceId: String?, hostName: String?, error: String?), Never>? = nil
    private var completedPairingsByCode: [String: (deviceId: String, hostName: String)] = [:]

    public var activeProfile: WatchGatewayProfile? {
        if let activeProfileId, let found = profiles.first(where: { $0.id == activeProfileId }) {
            return found
        }
        return profiles.first
    }

    public var isStandalonePaired: Bool {
        activeProfile != nil
    }

    public var isCompanionAvailable: Bool {
        companionState.isReady
    }

    public var isPairedOrDemo: Bool {
        isDemoMode || isStandalonePaired || isCompanionAvailable
    }

    public var displayHostCount: Int {
        if isStandalonePaired {
            return profiles.count
        }
        return companionState.hosts.count
    }

    private var shouldTryCompanionFirst: Bool {
        guard !isDemoMode else { return false }
        if !isStandalonePaired {
            return isCompanionAvailable
        }
        // When paired independently AND iPhone is live-reachable, prefer iPhone companion transport first
        // so Watch inherits iPhone's VPN/Tailscale/LAN/RelayPool without stalling on 9s Watch-direct timeouts.
        // Automatically falls back to Watch standalone direct if iPhone leaves range or lacks this gateway.
        return isCompanionAvailable && WatchConnectivityClient.shared.isPhoneReachable
    }

    private init() {
        let args = ProcessInfo.processInfo.arguments
        if let idx = args.firstIndex(of: "-screen"), idx + 1 < args.count {
            self.forcedScreenArg = args[idx + 1]
        }
        let launchDemo = args.contains("-demoMode")

        let loaded = WatchSharedStore.shared.loadProfiles()
        self.profiles = loaded.profiles
        self.activeProfileId = loaded.activeId ?? loaded.profiles.first?.id
        self.companionState = WatchSharedStore.shared.loadCompanionState()
        self.standalonePushEnabled = WatchSharedStore.shared.loadStandalonePushEnabled()
        self.isDemoMode = launchDemo || WatchSharedStore.shared.loadDemoModeEnabled()
        self.languagePreference = WatchSharedStore.shared.loadLanguagePreference()
        self.syncedPhoneLanguage = WatchSharedStore.shared.loadSyncedPhoneLanguage() ?? self.companionState.iosAppLanguage
        self.connectionLabel = WatchL10n.tr("5G 直连")
        self.workspaces = []

        if let cached = WatchSharedStore.shared.loadSnapshot() {
            self.snapshot = cached
        }
        if isDemoMode || forcedScreenArg != nil {
            self.snapshot = .demoPlaceholder()
            self.workspaces = WatchDemoData.workspaces
            for conv in self.snapshot.conversations {
                self.detailsByCascade[conv.id] = WatchDemoData.detail(for: conv.id)
            }
        }
        startNetworkMonitoring()
    }

    private func localizedNetworkLabel(for kind: NetworkPathKind) -> String {
        switch kind {
        case .offline: return WatchL10n.tr("离线")
        case .cellular: return WatchL10n.tr("5G 直连")
        case .wifi: return WatchL10n.tr("Wi-Fi 直连")
        case .other: return WatchL10n.tr("已连接")
        }
    }

    private func startNetworkMonitoring() {
        pathMonitor.pathUpdateHandler = { [weak self] path in
            let kind: NetworkPathKind
            if path.status != .satisfied {
                kind = .offline
            } else if path.usesInterfaceType(.cellular) {
                kind = .cellular
            } else if path.usesInterfaceType(.wifi) {
                kind = .wifi
            } else {
                kind = .other
            }
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.lastNetworkKind = kind
                self.connectionLabel = self.localizedNetworkLabel(for: kind)
            }
        }
        pathMonitor.start(queue: monitorQueue)
    }

    // MARK: - Language Preference (Follow iPhone App by default, or Watch System / Explicit Override)

    public func setLanguagePreference(_ pref: String) {
        let prevEffective = effectiveLanguageCode
        let normalized = WatchL10n.normalizePreference(pref)
        let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        languagePreference = normalized
        WatchSharedStore.shared.saveLanguagePreference(normalized, updatedAtMs: nowMs)
        WatchConnectivityClient.shared.notifyLanguageChanged(preference: normalized, updatedAtMs: nowMs)
        WKInterfaceDevice.current().play(.click)
        if effectiveLanguageCode != prevEffective {
            onEffectiveLanguageDidChange()
        } else {
            WidgetCenter.shared.reloadAllTimelines()
        }
    }

    private func onEffectiveLanguageDidChange() {
        connectionLabel = localizedNetworkLabel(for: lastNetworkKind)
        if isDemoMode || forcedScreenArg != nil {
            snapshot = .demoPlaceholder()
            detailsByCascade.removeAll()
            for conv in snapshot.conversations {
                detailsByCascade[conv.id] = WatchDemoData.detail(for: conv.id)
            }
            workspaces = WatchDemoData.workspaces
            WatchSharedStore.shared.saveSnapshot(snapshot, reloadWidgets: true)
        } else {
            let refreshedConnLabel: String
            if !snapshot.isOnline {
                refreshedConnLabel = (activeTransportIsCompanion && !WatchConnectivityClient.shared.isPhoneReachable)
                    ? WatchL10n.tr("靠近 iPhone")
                    : WatchL10n.tr("离线")
            } else if activeTransportIsCompanion {
                refreshedConnLabel = WatchL10n.tr("iPhone")
            } else {
                refreshedConnLabel = connectionLabel
            }
            snapshot = WatchDashboardSnapshot(
                hostName: snapshot.hostName,
                connectionLabel: refreshedConnLabel,
                latencyMs: snapshot.latencyMs,
                isOnline: snapshot.isOnline,
                geminiShort: snapshot.geminiShort,
                geminiWeeklyPercent: snapshot.geminiWeeklyPercent,
                claudeShort: snapshot.claudeShort,
                claudeWeeklyPercent: snapshot.claudeWeeklyPercent,
                gemini5h: snapshot.gemini5h,
                geminiWeekly: snapshot.geminiWeekly,
                claude5h: snapshot.claude5h,
                claudeWeekly: snapshot.claudeWeekly,
                accounts: snapshot.accounts,
                hasQuotaData: snapshot.hasQuotaData,
                conversations: snapshot.conversations,
                syncedAt: snapshot.syncedAt
            )
            WatchSharedStore.shared.saveSnapshot(snapshot, reloadWidgets: true)
            WidgetCenter.shared.reloadAllTimelines()
        }
        WatchPushManager.shared.refreshLocalizedCategories()
        Task { await syncWatchPushTokenIfReady() }
    }

    // MARK: - Companion State Sync (iPhone -> Watch)

    public func applyCompanionState(_ state: WatchCompanionState, triggerRefresh: Bool) {
        let wasReady = companionState.isReady
        let prevHost = companionState.activeProfileId
        let prevEffectiveLang = effectiveLanguageCode

        companionState = state
        WatchSharedStore.shared.saveCompanionState(state)

        if let iosLang = state.iosAppLanguage {
            syncedPhoneLanguage = iosLang
            WatchSharedStore.shared.saveSyncedPhoneLanguage(iosLang)
        }
        if let remotePref = state.watchLanguageOverride,
           let remoteTs = state.watchLanguageUpdatedAtMs,
           remoteTs > WatchSharedStore.shared.loadLanguageUpdatedAtMs() {
            let normalized = WatchL10n.normalizePreference(remotePref)
            languagePreference = normalized
            WatchSharedStore.shared.saveLanguagePreference(normalized, updatedAtMs: remoteTs)
        }

        if effectiveLanguageCode != prevEffectiveLang {
            onEffectiveLanguageDidChange()
        }

        if state.isReady && !isStandalonePaired && isDemoMode && !ProcessInfo.processInfo.arguments.contains("-demoMode") {
            // Automatically exit manual Demo Mode once iPhone pairs a real host.
            isDemoMode = false
            WatchSharedStore.shared.saveDemoModeEnabled(false)
            detailsByCascade.removeAll()
            workspaces.removeAll()
        }
        if !state.isReady && !isStandalonePaired && !isDemoMode {
            navigationPath.removeAll()
        }
        if triggerRefresh && state.isReady && (!wasReady || prevHost != state.activeProfileId || !snapshot.isOnline) {
            Task { await refreshDashboard() }
        }
    }

    public func onPhoneReachabilityChanged(_ reachable: Bool) {
        guard forcedScreenArg == nil, !isDemoMode else { return }
        if reachable {
            if !isCompanionAvailable {
                WatchConnectivityClient.shared.requestCompanionSyncFromPhone()
            } else if !snapshot.isOnline || activeTransportIsCompanion {
                Task { await refreshDashboard() }
            }
        }
    }

    // MARK: - Demo Mode & Standalone Pairing

    public func enterDemoMode() {
        isDemoMode = true
        WatchSharedStore.shared.saveDemoModeEnabled(true)
        snapshot = .demoPlaceholder()
        for conv in snapshot.conversations {
            detailsByCascade[conv.id] = WatchDemoData.detail(for: conv.id)
        }
        workspaces = WatchDemoData.workspaces
        WatchSharedStore.shared.saveSnapshot(snapshot, reloadWidgets: true)
        WKInterfaceDevice.current().play(.success)
    }

    public func exitDemoMode() {
        isDemoMode = false
        WatchSharedStore.shared.saveDemoModeEnabled(false)
        detailsByCascade.removeAll()
        workspaces.removeAll()
        snapshot = WatchSharedStore.shared.loadSnapshot() ?? .emptyPlaceholder()
        navigationPath.removeAll()
    }

    public func handleIncomingPairingTicket(_ ticket: WatchPairingTicket) async -> (ok: Bool, deviceId: String?, hostName: String?, error: String?) {
        let codeKey = ticket.code.trimmingCharacters(in: .whitespacesAndNewlines)
        if !codeKey.isEmpty, let cached = completedPairingsByCode[codeKey] {
            // Idempotent replay protection: a duplicate WatchConnectivity delivery for an already-redeemed
            // one-time code must return the cached success instead of hitting the gateway and triggering 401.
            return (true, cached.deviceId, cached.hostName, nil)
        }
        if !codeKey.isEmpty, inFlightPairingCode == codeKey, let existingTask = inFlightPairingTask {
            // Single-flight coalescing: share the active handshake if the same ticket arrives twice concurrently.
            return await existingTask.value
        }

        pairingProgress = .ticketReceived
        WKInterfaceDevice.current().play(.notification)
        pairingProgress = .handshaking

        let task = Task<(ok: Bool, deviceId: String?, hostName: String?, error: String?), Never> { @MainActor [weak self] in
            guard let self else {
                return (false, nil, nil, WatchL10n.tr("无法连接主机完成握手"))
            }
            do {
                let profile = try await WatchGatewayClient.shared.pairIndependently(ticket: ticket)
                let reloaded = WatchSharedStore.shared.loadProfiles()
                self.profiles = reloaded.profiles
                self.activeProfileId = profile.id
                self.isDemoMode = false
                self.pairingProgress = .completed(hostName: profile.displayName)
                if !codeKey.isEmpty {
                    if self.completedPairingsByCode.count >= 16 {
                        self.completedPairingsByCode.removeAll()
                    }
                    self.completedPairingsByCode[codeKey] = (profile.deviceId, profile.displayName)
                }
                WKInterfaceDevice.current().play(.success)

                await WatchPushManager.shared.requestAuthorizationIfNeeded()
                await self.syncWatchPushTokenIfReady()
                await self.refreshDashboard()
                return (true, profile.deviceId, profile.displayName, nil)
            } catch {
                let msg = error.localizedDescription
                self.pairingProgress = .failed(msg)
                WKInterfaceDevice.current().play(.failure)
                return (false, nil, nil, msg)
            }
        }

        inFlightPairingCode = codeKey
        inFlightPairingTask = task
        let result = await task.value
        if inFlightPairingCode == codeKey {
            inFlightPairingCode = nil
            inFlightPairingTask = nil
        }
        return result
    }

    public func switchHost(to profileId: String) async {
        if isStandalonePaired {
            guard profiles.contains(where: { $0.id == profileId }) else { return }
            activeProfileId = profileId
            WatchSharedStore.shared.saveProfiles(activeId: profileId, profiles: profiles)
            WKInterfaceDevice.current().play(.click)
            await refreshDashboard()
            return
        }
        guard isCompanionAvailable else { return }
        do {
            let reply = try await WatchConnectivityClient.shared.sendCompanionRPC(
                action: "switch_host",
                params: ["profileId": profileId]
            )
            let newId = (reply["activeProfileId"] as? String) ?? profileId
            let newName = (reply["hostName"] as? String) ?? companionState.activeHostName
            let hosts: [WatchCompanionHostInfo]
            if let hostsData = reply["hostsData"] as? Data,
               let decoded = try? WatchSharedStore.makeWireDecoder().decode([WatchCompanionHostInfo].self, from: hostsData) {
                hosts = decoded
            } else {
                hosts = companionState.hosts
            }
            let matchedGw = hosts.first(where: { $0.id == newId })?.gatewayId
            let updated = WatchCompanionState(
                isReady: true,
                activeProfileId: newId,
                activeGatewayId: matchedGw,
                activeHostName: newName,
                hosts: hosts,
                updatedAtMs: Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
            )
            companionState = updated
            WatchSharedStore.shared.saveCompanionState(updated)
            WKInterfaceDevice.current().play(.click)
            await refreshDashboard()
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(WatchL10n.tr("切换主机失败"))
        }
    }

    public func cycleHost() async {
        if isStandalonePaired, profiles.count > 1,
           let current = activeProfile,
           let idx = profiles.firstIndex(where: { $0.id == current.id }) {
            let next = profiles[(idx + 1) % profiles.count]
            await switchHost(to: next.id)
            return
        }
        if !isStandalonePaired, isCompanionAvailable, companionState.hosts.count > 1 {
            let idx = companionState.hosts.firstIndex(where: { $0.id == companionState.activeProfileId }) ?? 0
            let next = companionState.hosts[(idx + 1) % companionState.hosts.count]
            await switchHost(to: next.id)
            return
        }
        await refreshDashboard()
    }

    public func unpairActiveHost() async {
        if isDemoMode {
            exitDemoMode()
            return
        }
        guard let profile = activeProfile else { return }
        await WatchGatewayClient.shared.unpair(profile: profile)
        profiles.removeAll { $0.id == profile.id }
        activeProfileId = profiles.first?.id
        WatchSharedStore.shared.saveProfiles(activeId: activeProfileId, profiles: profiles)
        if profiles.isEmpty {
            WatchConnectivityClient.shared.notifyStandaloneUnpaired()
        }
        navigationPath.removeAll()
        pairingProgress = .waitingForQR
        WKInterfaceDevice.current().play(.notification)
        if isCompanionAvailable {
            await refreshDashboard()
        }
    }

    // MARK: - Watch APNs Registration

    public func updateWatchAPNsToken(_ hex: String) {
        let clean = hex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        watchAPNsTokenHex = clean
        Task { await syncWatchPushTokenIfReady() }
    }

    public func setStandalonePushEnabled(_ enabled: Bool) {
        standalonePushEnabled = enabled
        WatchSharedStore.shared.saveStandalonePushEnabled(enabled)
        Task {
            if enabled {
                await WatchPushManager.shared.requestAuthorizationIfNeeded()
            }
            await syncWatchPushTokenIfReady()
        }
    }

    private static let resolvedAPNsEnvironment: String = {
        if let profileURL = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
           let data = try? Data(contentsOf: profileURL),
           let env = parseAPNsEnvironment(fromMobileProvisionData: data) {
            return env
        }
        #if DEBUG
        return "sandbox"
        #else
        return "production"
        #endif
    }()

    private nonisolated static func parseAPNsEnvironment(fromMobileProvisionData data: Data) -> String? {
        guard !data.isEmpty, data.count <= 2 * 1024 * 1024 else { return nil }
        let startMarker = Data("<plist".utf8)
        let endMarker = Data("</plist>".utf8)
        guard let startRange = data.range(of: startMarker),
              let endRange = data.range(of: endMarker, options: .backwards, in: startRange.lowerBound..<data.endIndex) else {
            return nil
        }
        let plistData = Data(data[startRange.lowerBound..<endRange.upperBound])
        guard let plist = try? PropertyListSerialization.propertyList(from: plistData, options: [], format: nil) as? [String: Any],
              let entitlements = plist["Entitlements"] as? [String: Any],
              let raw = entitlements["aps-environment"] as? String else {
            return nil
        }
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "development":
            return "sandbox"
        case "production":
            return "production"
        default:
            return nil
        }
    }

    public func syncWatchPushTokenIfReady() async {
        guard !isDemoMode, let tokenHex = watchAPNsTokenHex, !tokenHex.isEmpty else { return }
        let apnsEnv = Self.resolvedAPNsEnvironment
        for profile in profiles {
            await WatchGatewayClient.shared.registerWatchAPNsToken(
                profile: profile,
                tokenHex: tokenHex,
                apnsEnv: apnsEnv,
                notificationsEnabled: standalonePushEnabled
            )
        }
    }

    // MARK: - Companion RPC Helpers

    private func companionRoutingParams() -> [String: Any] {
        var params: [String: Any] = [:]
        if let profile = activeProfile {
            if let gw = profile.gatewayId, !gw.isEmpty {
                params["gatewayId"] = gw
            }
            params["requireGatewayMatch"] = true
        } else if let pid = companionState.activeProfileId, !pid.isEmpty {
            params["profileId"] = pid
        }
        return params
    }

    private func fetchDashboardViaCompanion() async throws -> WatchDashboardSnapshot {
        let reply = try await WatchConnectivityClient.shared.sendCompanionRPC(
            action: "dashboard",
            params: companionRoutingParams()
        )
        guard let snapData = reply["snapshotData"] as? Data else {
            throw WatchCompanionBridgeError.invalidReply
        }
        let dec = WatchSharedStore.makeWireDecoder()
        let rawSnap = try dec.decode(WatchDashboardSnapshot.self, from: snapData)
        let localizedSnap = WatchDashboardSnapshot(
            hostName: rawSnap.hostName,
            connectionLabel: WatchL10n.tr("iPhone"),
            latencyMs: rawSnap.latencyMs,
            isOnline: rawSnap.isOnline,
            geminiShort: rawSnap.geminiShort,
            geminiWeeklyPercent: rawSnap.geminiWeeklyPercent,
            claudeShort: rawSnap.claudeShort,
            claudeWeeklyPercent: rawSnap.claudeWeeklyPercent,
            gemini5h: rawSnap.gemini5h,
            geminiWeekly: rawSnap.geminiWeekly,
            claude5h: rawSnap.claude5h,
            claudeWeekly: rawSnap.claudeWeekly,
            accounts: rawSnap.accounts,
            hasQuotaData: rawSnap.hasQuotaData,
            conversations: rawSnap.conversations,
            syncedAt: rawSnap.syncedAt
        )
        if let wsData = reply["workspacesData"] as? Data,
           let ws = try? dec.decode([WatchWorkspaceItem].self, from: wsData),
           !ws.isEmpty {
            self.workspaces = ws
        }
        if let hostsData = reply["hostsData"] as? Data,
           let hosts = try? dec.decode([WatchCompanionHostInfo].self, from: hostsData) {
            let activeId = (reply["activeProfileId"] as? String) ?? companionState.activeProfileId
            let activeGwId = (reply["activeGatewayId"] as? String) ?? companionState.activeGatewayId
            let hostName = (reply["hostName"] as? String) ?? rawSnap.hostName
            let refreshedState = WatchCompanionState(
                isReady: true,
                activeProfileId: activeId?.isEmpty == true ? nil : activeId,
                activeGatewayId: activeGwId?.isEmpty == true ? nil : activeGwId,
                activeHostName: hostName.isEmpty ? nil : hostName,
                hosts: hosts,
                updatedAtMs: Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
            )
            self.companionState = refreshedState
            WatchSharedStore.shared.saveCompanionState(refreshedState)
        }
        WatchSharedStore.shared.saveSnapshot(localizedSnap, reloadWidgets: true)
        return localizedSnap
    }

    // MARK: - Live Data Refresh & Actions (Dual-Mode: Companion + Standalone Direct)

    public func refreshDashboard() async {
        if isDemoMode {
            snapshot = .demoPlaceholder()
            for conv in snapshot.conversations {
                if detailsByCascade[conv.id] == nil {
                    detailsByCascade[conv.id] = WatchDemoData.detail(for: conv.id)
                }
            }
            return
        }
        guard isStandalonePaired || isCompanionAvailable else { return }
        isRefreshing = true
        defer { isRefreshing = false }

        if shouldTryCompanionFirst {
            do {
                let fresh = try await fetchDashboardViaCompanion()
                self.activeTransportIsCompanion = true
                self.snapshot = fresh
                return
            } catch {
                // If standalone profile exists, fall through to direct Watch transport;
                // otherwise keep cached snapshot with offline/proximity indicator.
                if !isStandalonePaired {
                    self.activeTransportIsCompanion = true
                    let prev = self.snapshot
                    let offlineLabel = WatchConnectivityClient.shared.isPhoneReachable
                        ? WatchL10n.tr("离线")
                        : WatchL10n.tr("靠近 iPhone")
                    self.snapshot = WatchDashboardSnapshot(
                        hostName: companionState.activeHostName ?? prev.hostName,
                        connectionLabel: offlineLabel,
                        latencyMs: nil,
                        isOnline: false,
                        geminiShort: prev.geminiShort,
                        geminiWeeklyPercent: prev.geminiWeeklyPercent,
                        claudeShort: prev.claudeShort,
                        claudeWeeklyPercent: prev.claudeWeeklyPercent,
                        gemini5h: prev.gemini5h,
                        geminiWeekly: prev.geminiWeekly,
                        claude5h: prev.claude5h,
                        claudeWeekly: prev.claudeWeekly,
                        accounts: prev.accounts,
                        hasQuotaData: prev.hasQuotaData,
                        conversations: prev.conversations,
                        syncedAt: prev.syncedAt
                    )
                    return
                }
            }
        }

        guard let profile = activeProfile else { return }
        do {
            let fresh = try await WatchGatewayClient.shared.fetchDashboard(profile: profile, connectionLabel: connectionLabel)
            self.activeTransportIsCompanion = false
            self.snapshot = fresh
            if let ws = try? await WatchGatewayClient.shared.fetchWorkspaces(profile: profile), !ws.isEmpty {
                self.workspaces = ws
            }
        } catch {
            self.activeTransportIsCompanion = false
            let prev = self.snapshot
            self.snapshot = WatchDashboardSnapshot(
                hostName: profile.displayName,
                connectionLabel: WatchL10n.tr("离线"),
                latencyMs: nil,
                isOnline: false,
                geminiShort: prev.geminiShort,
                geminiWeeklyPercent: prev.geminiWeeklyPercent,
                claudeShort: prev.claudeShort,
                claudeWeeklyPercent: prev.claudeWeeklyPercent,
                gemini5h: prev.gemini5h,
                geminiWeekly: prev.geminiWeekly,
                claude5h: prev.claude5h,
                claudeWeekly: prev.claudeWeekly,
                accounts: prev.accounts,
                hasQuotaData: prev.hasQuotaData,
                conversations: prev.conversations,
                syncedAt: prev.syncedAt
            )
        }
    }

    public func placeholderDetail(for cascadeId: String) -> WatchConversationDetail {
        if isDemoMode || forcedScreenArg != nil {
            return detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
        }
        if let cached = detailsByCascade[cascadeId] {
            return cached
        }
        if let summary = snapshot.conversations.first(where: { $0.id == cascadeId }) {
            let stepText = summary.pendingCommand ?? summary.pendingSummary ?? summary.activeTaskCommand ?? ""
            let steps: [WatchStepItem] = stepText.isEmpty
                ? []
                : [WatchStepItem(id: "snap-0", kind: summary.isRunning ? "running" : "done", text: stepText)]
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: summary.title,
                status: summary.status,
                stepCount: summary.stepCount,
                elapsedText: "--",
                latestAgentText: summary.pendingSummary ?? summary.activeTaskCommand ?? "",
                pendingInteraction: nil,
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: nil,
                cascadeConfigRaw: nil,
                recentSteps: steps
            )
        }
        return WatchConversationDetail(
            cascadeId: cascadeId,
            title: WatchL10n.tr("当前对话"),
            status: "COMPLETED",
            stepCount: 0,
            elapsedText: "--",
            latestAgentText: "",
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            activeModel: nil,
            cascadeConfigRaw: nil,
            recentSteps: [],
            recentMessages: nil
        )
    }

    public func loadDetailWithStatus(cascadeId: String) async -> WatchDetailLoadResult {
        if isDemoMode || forcedScreenArg != nil {
            let d = detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
            detailsByCascade[cascadeId] = d
            return WatchDetailLoadResult(detail: d, didLoadLive: true)
        }
        if shouldTryCompanionFirst {
            var params = companionRoutingParams()
            params["cascadeId"] = cascadeId
            if let reply = try? await WatchConnectivityClient.shared.sendCompanionRPC(action: "detail", params: params),
               let data = reply["detailData"] as? Data,
               let fetched = try? WatchSharedStore.makeWireDecoder().decode(WatchConversationDetail.self, from: data) {
                detailsByCascade[cascadeId] = fetched
                return WatchDetailLoadResult(detail: fetched, didLoadLive: true)
            }
        }
        if let profile = activeProfile,
           let fetched = try? await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId) {
            detailsByCascade[cascadeId] = fetched
            return WatchDetailLoadResult(detail: fetched, didLoadLive: true)
        }
        return WatchDetailLoadResult(detail: placeholderDetail(for: cascadeId), didLoadLive: false)
    }

    public func loadDetail(cascadeId: String) async -> WatchConversationDetail {
        await loadDetailWithStatus(cascadeId: cascadeId).detail
    }

    public func submitApproval(
        cascadeId: String,
        allow: Bool,
        expectedStepIndex: Int? = nil,
        fromNotificationBanner: Bool = false
    ) async -> Bool {
        if isDemoMode {
            WKInterfaceDevice.current().play(allow ? .success : .directionDown)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: allow ? "RUNNING" : "COMPLETED", clearPending: true)
            showToast(allow ? WatchL10n.tr("已允许执行") : WatchL10n.tr("已拒绝该操作"))
            return true
        }
        let capturedExpectedStep = expectedStepIndex ?? detailsByCascade[cascadeId]?.pendingInteraction?.stepIndex
        if shouldTryCompanionFirst {
            var params = companionRoutingParams()
            params["cascadeId"] = cascadeId
            params["allow"] = allow
            if let expectedStep = capturedExpectedStep {
                params["expectedStepIndex"] = expectedStep
            }
            if fromNotificationBanner && allow {
                params["rejectHighRisk"] = true
            }
            do {
                _ = try await WatchConnectivityClient.shared.sendCompanionRPC(action: "approval", params: params)
                WKInterfaceDevice.current().play(allow ? .success : .directionDown)
                showToast(allow ? WatchL10n.tr("已允许执行") : WatchL10n.tr("已拒绝该操作"))
                await refreshDashboard()
                return true
            } catch let bridgeErr as WatchCompanionBridgeError {
                // Only fall through to standalone when the iPhone cannot route this host;
                // never bypass a real gateway rejection (e.g. 409 TOCTOU step drift / high-risk guard).
                let shouldFallbackToStandalone: Bool
                switch bridgeErr {
                case .unsupported, .phoneUnreachable, .phoneUnpaired, .gatewayNotOnPhone, .invalidReply:
                    shouldFallbackToStandalone = isStandalonePaired
                case .remoteError:
                    shouldFallbackToStandalone = false
                }
                if !shouldFallbackToStandalone {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("提交失败，请重试"))
                    return false
                }
            } catch {
                if !isStandalonePaired {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("提交失败，请重试"))
                    return false
                }
            }
        }
        guard let profile = activeProfile else { return false }
        do {
            // Always re-fetch immediately before submit and enforce strict TOCTOU step guard.
            let latest = try await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId)
            detailsByCascade[cascadeId] = latest
            if let interaction = latest.pendingInteraction {
                if let expectedStep = capturedExpectedStep, interaction.stepIndex != expectedStep {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("审批步骤已更新，请重新确认"))
                    return false
                }
                if fromNotificationBanner && allow {
                    let kindLower = interaction.type.lowercased()
                    if interaction.isHighRisk
                        || kindLower == "ask_question"
                        || kindLower == "workflow_approval"
                        || kindLower == "elicitation" {
                        WKInterfaceDevice.current().play(.failure)
                        showToast(WatchL10n.tr("请在手表详情中二次确认"))
                        return false
                    }
                }
                try await WatchGatewayClient.shared.submitInteraction(
                    profile: profile,
                    cascadeId: cascadeId,
                    interaction: interaction,
                    allow: allow
                )
            } else if latest.canProceed && allow {
                if capturedExpectedStep != nil {
                    // Do not convert a stale interaction approval into an unintended plan proceed.
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("审批步骤已更新，请重新确认"))
                    return false
                }
                try await WatchGatewayClient.shared.proceedArtifact(
                    profile: profile,
                    cascadeId: cascadeId,
                    artifactUri: latest.proceedArtifactUri,
                    model: latest.activeModel
                )
            } else {
                WKInterfaceDevice.current().play(.failure)
                showToast(WatchL10n.tr("审批步骤已更新，请重新确认"))
                return false
            }
            WKInterfaceDevice.current().play(allow ? .success : .directionDown)
            showToast(allow ? WatchL10n.tr("已允许执行") : WatchL10n.tr("已拒绝该操作"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(WatchL10n.tr("提交失败，请重试"))
            return false
        }
    }

    public func sendQuickReply(
        cascadeId: String,
        text: String,
        expectedStepIndex: Int? = nil,
        questionOnly: Bool = false
    ) async -> Bool {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        if isDemoMode {
            WKInterfaceDevice.current().play(.success)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: "RUNNING", clearPending: true)
            showToast(WatchL10n.tr("已发送回复"))
            return true
        }
        if shouldTryCompanionFirst {
            var params = companionRoutingParams()
            params["cascadeId"] = cascadeId
            params["text"] = clean
            if let expectedStepIndex {
                params["expectedStepIndex"] = expectedStepIndex
            }
            if questionOnly {
                params["questionOnly"] = true
            }
            do {
                _ = try await WatchConnectivityClient.shared.sendCompanionRPC(action: "reply", params: params)
                WKInterfaceDevice.current().play(.success)
                showToast(WatchL10n.tr("已发送至会话"))
                await refreshDashboard()
                return true
            } catch let bridgeErr as WatchCompanionBridgeError {
                let shouldFallbackToStandalone: Bool
                let isRemoteRejection: Bool
                switch bridgeErr {
                case .unsupported, .phoneUnreachable, .phoneUnpaired, .gatewayNotOnPhone, .invalidReply:
                    shouldFallbackToStandalone = isStandalonePaired
                    isRemoteRejection = false
                case .remoteError:
                    shouldFallbackToStandalone = false
                    isRemoteRejection = true
                }
                if !shouldFallbackToStandalone {
                    WKInterfaceDevice.current().play(.failure)
                    showToast((questionOnly && isRemoteRejection) ? WatchL10n.tr("审批步骤已更新，请重新确认") : WatchL10n.tr("发送失败"))
                    return false
                }
            } catch {
                if !isStandalonePaired {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("发送失败"))
                    return false
                }
            }
        }
        guard let profile = activeProfile else { return false }
        do {
            let latest = try await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId)
            if let pi = latest.pendingInteraction, pi.isSingleQuestion {
                if let expected = expectedStepIndex, pi.stepIndex != expected {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("审批步骤已更新，请重新确认"))
                    return false
                }
                try await WatchGatewayClient.shared.submitInteraction(
                    profile: profile,
                    cascadeId: cascadeId,
                    interaction: pi,
                    allow: true,
                    writeInResponse: clean
                )
            } else if questionOnly {
                // Guard against TOCTOU: an answer to a dismissed/already-answered question notification
                // must never be sent as a brand-new unsolicited user prompt.
                WKInterfaceDevice.current().play(.failure)
                showToast(WatchL10n.tr("审批步骤已更新，请重新确认"))
                return false
            } else {
                try await WatchGatewayClient.shared.sendMessage(
                    profile: profile,
                    cascadeId: cascadeId,
                    text: clean,
                    model: latest.activeModel,
                    cascadeConfigRaw: latest.cascadeConfigRaw
                )
            }
            WKInterfaceDevice.current().play(.success)
            showToast(WatchL10n.tr("已发送至会话"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(WatchL10n.tr("发送失败"))
            return false
        }
    }

    public func sendNewVoicePrompt(workspace: WatchWorkspaceItem, text: String) async -> Bool {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        if isDemoMode {
            WKInterfaceDevice.current().play(.success)
            showToast(WatchL10n.tr("新任务已入队"))
            return true
        }
        if shouldTryCompanionFirst {
            var params = companionRoutingParams()
            params["workspaceUri"] = workspace.uri
            params["prompt"] = clean
            do {
                _ = try await WatchConnectivityClient.shared.sendCompanionRPC(action: "create_cascade", params: params)
                WKInterfaceDevice.current().play(.success)
                showToast(WatchL10n.tr("任务已下发"))
                await refreshDashboard()
                return true
            } catch {
                if !isStandalonePaired {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("下发失败"))
                    return false
                }
            }
        }
        guard let profile = activeProfile else { return false }
        do {
            _ = try await WatchGatewayClient.shared.createCascade(
                profile: profile,
                workspaceUri: workspace.uri,
                prompt: clean
            )
            WKInterfaceDevice.current().play(.success)
            showToast(WatchL10n.tr("任务已下发"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(WatchL10n.tr("下发失败"))
            return false
        }
    }

    public func cancelSession(cascadeId: String) async {
        if isDemoMode {
            WKInterfaceDevice.current().play(.directionDown)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: "CANCELLED", clearPending: true)
            showToast(WatchL10n.tr("任务已停止"))
            return
        }
        if shouldTryCompanionFirst {
            var params = companionRoutingParams()
            params["cascadeId"] = cascadeId
            do {
                _ = try await WatchConnectivityClient.shared.sendCompanionRPC(action: "cancel", params: params)
                WKInterfaceDevice.current().play(.directionDown)
                showToast(WatchL10n.tr("任务已停止"))
                await refreshDashboard()
                return
            } catch {
                if !isStandalonePaired {
                    WKInterfaceDevice.current().play(.failure)
                    showToast(WatchL10n.tr("停止失败"))
                    return
                }
            }
        }
        guard let profile = activeProfile else { return }
        do {
            try await WatchGatewayClient.shared.cancelTask(profile: profile, cascadeId: cascadeId)
            WKInterfaceDevice.current().play(.directionDown)
            showToast(WatchL10n.tr("任务已停止"))
            await refreshDashboard()
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(WatchL10n.tr("停止失败"))
        }
    }

    public func openCascadeOnPhone(cascadeId: String) {
        WatchConnectivityClient.shared.requestOpenOnPhone(
            cascadeId: cascadeId,
            gatewayId: activeProfile?.gatewayId ?? companionState.activeGatewayId
        )
        WKInterfaceDevice.current().play(.click)
        showToast(WatchL10n.tr("已在 iPhone 通知打开"))
    }

    public func routeFromNotification(cascadeId: String, category: String) {
        let lower = category.lowercased()
        if lower == "antigravity_action_high" {
            navigationPath = [.highRiskApproval(cascadeId: cascadeId)]
        } else if lower == "antigravity_action" || lower == "antigravity_proceed" {
            navigationPath = [.standardApproval(cascadeId: cascadeId)]
        } else {
            navigationPath = [.sessionDetail(cascadeId: cascadeId)]
        }
    }

    public func handleDeepLink(_ url: URL) {
        guard let target = WatchDeepLinkParser.parse(url) else { return }
        guard isPairedOrDemo else { return }
        switch target {
        case .home:
            navigationPath = []
            Task { await refreshDashboard() }
        case .quota:
            navigationPath = [.quotaGateway]
        case .voice:
            navigationPath = [.voicePrompt]
        case .pending:
            if let pending = snapshot.conversations.first(where: \.hasPendingAction) {
                navigationPath = [pending.isHighRisk ? .highRiskApproval(cascadeId: pending.id) : .standardApproval(cascadeId: pending.id)]
            } else {
                navigationPath = []
            }
        case .cascade(let cid, let gatewayId):
            openCascadeFromDeepLink(cascadeId: cid, gatewayId: gatewayId)
        }
    }

    public func handleUserActivity(_ userActivity: NSUserActivity) {
        if let url = userActivity.webpageURL, WatchDeepLinkParser.parse(url) != nil {
            handleDeepLink(url)
            return
        }
        if let info = userActivity.userInfo {
            if let rawURL = (info["url"] as? String) ?? (info["deepLink"] as? String),
               let url = URL(string: rawURL),
               WatchDeepLinkParser.parse(url) != nil {
                handleDeepLink(url)
                return
            }
            if let cid = ((info["cascadeId"] as? String) ?? (info["cascade_id"] as? String))?.trimmingCharacters(in: .whitespacesAndNewlines),
               WatchDeepLinkParser.isValidCascadeId(cid) {
                let gw = ((info["gatewayId"] as? String) ?? (info["gateway_id"] as? String))?.trimmingCharacters(in: .whitespacesAndNewlines)
                openCascadeFromDeepLink(cascadeId: cid, gatewayId: gw?.isEmpty == true ? nil : gw)
                return
            }
        }
        if isPairedOrDemo {
            Task { await refreshDashboard() }
        }
    }

    private func openCascadeFromDeepLink(cascadeId: String, gatewayId: String?) {
        guard isPairedOrDemo else { return }
        var needsCompanionHostSwitch: String? = nil
        if let gw = gatewayId, !gw.isEmpty {
            if isStandalonePaired {
                if let matched = profiles.first(where: { $0.gatewayId == gw }), matched.id != activeProfileId {
                    activeProfileId = matched.id
                    WatchSharedStore.shared.saveProfiles(activeId: matched.id, profiles: profiles)
                }
            } else if isCompanionAvailable {
                if let matched = companionState.hosts.first(where: { $0.gatewayId == gw }),
                   matched.id != companionState.activeProfileId {
                    needsCompanionHostSwitch = matched.id
                }
            }
        }

        if let summary = snapshot.conversations.first(where: { $0.id == cascadeId }), summary.hasPendingAction {
            navigationPath = [summary.isHighRisk ? .highRiskApproval(cascadeId: cascadeId) : .standardApproval(cascadeId: cascadeId)]
        } else {
            navigationPath = [.sessionDetail(cascadeId: cascadeId)]
        }

        Task {
            if let targetHostId = needsCompanionHostSwitch {
                await switchHost(to: targetHostId)
            } else {
                await refreshDashboard()
            }
        }
    }

    private func updateLocalDemoStatus(cascadeId: String, newStatus: String, clearPending: Bool) {
        let updatedConvs = snapshot.conversations.map { item -> WatchConversationSummary in
            guard item.id == cascadeId else { return item }
            return WatchConversationSummary(
                id: item.id,
                title: item.title,
                status: newStatus,
                stepCount: item.stepCount,
                hasPendingAction: clearPending ? false : item.hasPendingAction,
                isHighRisk: clearPending ? false : item.isHighRisk,
                pendingSummary: clearPending ? nil : item.pendingSummary,
                pendingCommand: clearPending ? nil : item.pendingCommand,
                pendingStepIndex: clearPending ? nil : item.pendingStepIndex,
                pendingActionKind: clearPending ? nil : item.pendingActionKind,
                runningTaskCount: newStatus == "RUNNING" ? max(1, item.runningTaskCount) : 0,
                activeTaskCommand: newStatus == "RUNNING" ? item.activeTaskCommand : nil,
                lastUpdated: Date()
            )
        }
        snapshot = WatchDashboardSnapshot(
            hostName: snapshot.hostName,
            connectionLabel: snapshot.connectionLabel,
            latencyMs: snapshot.latencyMs,
            isOnline: snapshot.isOnline,
            geminiShort: snapshot.geminiShort,
            geminiWeeklyPercent: snapshot.geminiWeeklyPercent,
            claudeShort: snapshot.claudeShort,
            claudeWeeklyPercent: snapshot.claudeWeeklyPercent,
            gemini5h: snapshot.gemini5h,
            geminiWeekly: snapshot.geminiWeekly,
            claude5h: snapshot.claude5h,
            claudeWeekly: snapshot.claudeWeekly,
            accounts: snapshot.accounts,
            hasQuotaData: snapshot.hasQuotaData,
            conversations: updatedConvs,
            syncedAt: Date()
        )
        WatchSharedStore.shared.saveSnapshot(snapshot, reloadWidgets: true)
    }

    private func showToast(_ text: String) {
        actionFeedback = text
        Task {
            try? await Task.sleep(nanoseconds: 2_200_000_000)
            if actionFeedback == text {
                actionFeedback = nil
            }
        }
    }
}
