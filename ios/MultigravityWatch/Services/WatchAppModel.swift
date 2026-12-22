import Foundation
import Network
import Observation
import WatchKit

public enum WatchRoute: Hashable {
    case standardApproval(cascadeId: String)
    case highRiskApproval(cascadeId: String)
    case quickReply(cascadeId: String)
    case voicePrompt
    case quotaGateway
    case sessionDetail(cascadeId: String)
    case complicationsPreview
}

public enum WatchPairingProgress: Equatable {
    case waitingForQR
    case ticketReceived
    case handshaking
    case completed(hostName: String)
    case failed(String)
}

@Observable
@MainActor
public final class WatchAppModel {
    public static let shared = WatchAppModel()

    public var profiles: [WatchGatewayProfile] = []
    public var activeProfileId: String? = nil
    public var isDemoMode: Bool = false
    public var standalonePushEnabled: Bool = true
    public var pairingProgress: WatchPairingProgress = .waitingForQR

    public var snapshot: WatchDashboardSnapshot = .demoPlaceholder()
    public var detailsByCascade: [String: WatchConversationDetail] = [:]
    public var workspaces: [WatchWorkspaceItem] = WatchDemoData.workspaces
    public var connectionLabel: String = String(localized: "5G 直连")
    public var isRefreshing: Bool = false
    public var actionFeedback: String? = nil
    public var navigationPath: [WatchRoute] = []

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

    public var isPairedOrDemo: Bool {
        isDemoMode || activeProfile != nil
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
        self.standalonePushEnabled = WatchSharedStore.shared.loadStandalonePushEnabled()
        self.isDemoMode = launchDemo || WatchSharedStore.shared.loadDemoModeEnabled()

        if let cached = WatchSharedStore.shared.loadSnapshot() {
            self.snapshot = cached
        }
        if isDemoMode || forcedScreenArg != nil {
            self.snapshot = .demoPlaceholder()
            for conv in self.snapshot.conversations {
                self.detailsByCascade[conv.id] = WatchDemoData.detail(for: conv.id)
            }
        }
        startNetworkMonitoring()
    }

    private func startNetworkMonitoring() {
        pathMonitor.pathUpdateHandler = { [weak self] path in
            let label: String
            if path.status != .satisfied {
                label = String(localized: "离线")
            } else if path.usesInterfaceType(.cellular) {
                label = String(localized: "5G 直连")
            } else if path.usesInterfaceType(.wifi) {
                label = String(localized: "Wi-Fi 直连")
            } else {
                label = String(localized: "已连接")
            }
            Task { @MainActor [weak self] in
                self?.connectionLabel = label
            }
        }
        pathMonitor.start(queue: monitorQueue)
    }

    // MARK: - Demo Mode & Pairing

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
                return (false, nil, nil, String(localized: "无法连接主机完成握手"))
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
        guard profiles.contains(where: { $0.id == profileId }) else { return }
        activeProfileId = profileId
        WatchSharedStore.shared.saveProfiles(activeId: profileId, profiles: profiles)
        WKInterfaceDevice.current().play(.click)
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
        navigationPath.removeAll()
        pairingProgress = .waitingForQR
        WKInterfaceDevice.current().play(.notification)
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

    public func syncWatchPushTokenIfReady() async {
        guard !isDemoMode, let tokenHex = watchAPNsTokenHex, !tokenHex.isEmpty else { return }
        #if DEBUG
        let apnsEnv = "sandbox"
        #else
        let apnsEnv = "production"
        #endif
        for profile in profiles {
            await WatchGatewayClient.shared.registerWatchAPNsToken(
                profile: profile,
                tokenHex: tokenHex,
                apnsEnv: apnsEnv,
                notificationsEnabled: standalonePushEnabled
            )
        }
    }

    // MARK: - Live Data Refresh & Actions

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
        guard let profile = activeProfile else { return }
        isRefreshing = true
        defer { isRefreshing = false }
        do {
            let fresh = try await WatchGatewayClient.shared.fetchDashboard(profile: profile, connectionLabel: connectionLabel)
            self.snapshot = fresh
            if let ws = try? await WatchGatewayClient.shared.fetchWorkspaces(profile: profile), !ws.isEmpty {
                self.workspaces = ws
            }
        } catch {
            // Keep cached snapshot visible with offline indicator
            let prev = self.snapshot
            self.snapshot = WatchDashboardSnapshot(
                hostName: profile.displayName,
                connectionLabel: String(localized: "离线"),
                latencyMs: nil,
                isOnline: false,
                geminiShort: prev.geminiShort,
                geminiWeeklyPercent: prev.geminiWeeklyPercent,
                claudeShort: prev.claudeShort,
                claudeWeeklyPercent: prev.claudeWeeklyPercent,
                conversations: prev.conversations,
                syncedAt: prev.syncedAt
            )
        }
    }

    public func loadDetail(cascadeId: String) async -> WatchConversationDetail {
        if isDemoMode {
            let d = detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
            detailsByCascade[cascadeId] = d
            return d
        }
        if let profile = activeProfile,
           let fetched = try? await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId) {
            detailsByCascade[cascadeId] = fetched
            return fetched
        }
        return detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
    }

    public func submitApproval(cascadeId: String, allow: Bool) async -> Bool {
        if isDemoMode {
            WKInterfaceDevice.current().play(allow ? .success : .directionDown)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: allow ? "RUNNING" : "COMPLETED", clearPending: true)
            showToast(allow ? String(localized: "已允许执行") : String(localized: "已拒绝该操作"))
            return true
        }
        guard let profile = activeProfile else { return false }
        do {
            // Always re-fetch immediately before submit to enforce TOCTOU step guard.
            let latest = try await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId)
            detailsByCascade[cascadeId] = latest
            if let interaction = latest.pendingInteraction {
                try await WatchGatewayClient.shared.submitInteraction(
                    profile: profile,
                    cascadeId: cascadeId,
                    interaction: interaction,
                    allow: allow
                )
            } else if latest.canProceed && allow {
                try await WatchGatewayClient.shared.proceedArtifact(
                    profile: profile,
                    cascadeId: cascadeId,
                    artifactUri: latest.proceedArtifactUri,
                    model: latest.activeModel
                )
            }
            WKInterfaceDevice.current().play(allow ? .success : .directionDown)
            showToast(allow ? String(localized: "已允许执行") : String(localized: "已拒绝该操作"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(String(localized: "提交失败，请重试"))
            return false
        }
    }

    public func sendQuickReply(cascadeId: String, text: String) async -> Bool {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        if isDemoMode {
            WKInterfaceDevice.current().play(.success)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: "RUNNING", clearPending: true)
            showToast(String(localized: "已发送回复"))
            return true
        }
        guard let profile = activeProfile else { return false }
        do {
            let latest = try await WatchGatewayClient.shared.fetchConversationDetail(profile: profile, cascadeId: cascadeId)
            if let pi = latest.pendingInteraction, pi.isSingleQuestion {
                try await WatchGatewayClient.shared.submitInteraction(
                    profile: profile,
                    cascadeId: cascadeId,
                    interaction: pi,
                    allow: true,
                    writeInResponse: clean
                )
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
            showToast(String(localized: "已发送至会话"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(String(localized: "发送失败"))
            return false
        }
    }

    public func sendNewVoicePrompt(workspace: WatchWorkspaceItem, text: String) async -> Bool {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        if isDemoMode {
            WKInterfaceDevice.current().play(.success)
            showToast(String(localized: "新任务已入队"))
            return true
        }
        guard let profile = activeProfile else { return false }
        do {
            _ = try await WatchGatewayClient.shared.createCascade(
                profile: profile,
                workspaceUri: workspace.uri,
                prompt: clean
            )
            WKInterfaceDevice.current().play(.success)
            showToast(String(localized: "任务已下发"))
            await refreshDashboard()
            return true
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(String(localized: "下发失败"))
            return false
        }
    }

    public func cancelSession(cascadeId: String) async {
        if isDemoMode {
            WKInterfaceDevice.current().play(.directionDown)
            updateLocalDemoStatus(cascadeId: cascadeId, newStatus: "CANCELLED", clearPending: true)
            showToast(String(localized: "任务已停止"))
            return
        }
        guard let profile = activeProfile else { return }
        do {
            try await WatchGatewayClient.shared.cancelTask(profile: profile, cascadeId: cascadeId)
            WKInterfaceDevice.current().play(.directionDown)
            showToast(String(localized: "任务已停止"))
            await refreshDashboard()
        } catch {
            WKInterfaceDevice.current().play(.failure)
            showToast(String(localized: "停止失败"))
        }
    }

    public func openCascadeOnPhone(cascadeId: String) {
        WatchConnectivityClient.shared.requestOpenOnPhone(
            cascadeId: cascadeId,
            gatewayId: activeProfile?.gatewayId
        )
        WKInterfaceDevice.current().play(.click)
        showToast(String(localized: "已在 iPhone 通知打开"))
    }

    public func routeFromNotification(cascadeId: String, category: String) {
        let lower = category.lowercased()
        if lower == "antigravity_action_high" {
            navigationPath = [.highRiskApproval(cascadeId: cascadeId)]
        } else if lower == "antigravity_action" || lower == "antigravity_proceed" {
            navigationPath = [.standardApproval(cascadeId: cascadeId)]
        } else if lower == "antigravity_action_question" || lower == "antigravity_complete" {
            navigationPath = [.quickReply(cascadeId: cascadeId)]
        } else {
            navigationPath = [.sessionDetail(cascadeId: cascadeId)]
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
