import Foundation
import Observation
import UserNotifications

/// Lightweight, zero-backend-protocol Notification Center store for iPhone Duo.
/// Fuses three on-device/existing sources:
/// 1. Active gateway canonical conversation state (approvals, errors, unread completions + cross-device read sync)
/// 2. Live `/gateway/events` WebSocket `alert` frames (`GatewayAlertEvent`)
/// 3. Delivered/tapped iOS push notifications (`UNUserNotificationCenter` + `PushNotificationManager`)
@MainActor
@Observable
public final class DuoNotificationStore {
    public static let shared = DuoNotificationStore()

    public private(set) var items: [DuoNotificationEntry] = []

    public var unreadCount: Int {
        items.reduce(0) { $0 + ($1.isRead ? 0 : 1) }
    }

    public var activeApprovalCount: Int {
        items.reduce(0) { $0 + ($1.category == .approval && $1.isActionStillActive ? 1 : 0) }
    }

    @ObservationIgnored private var feedState = DuoNotificationFeedState()
    @ObservationIgnored private var demoState = DuoNotificationFeedState()
    @ObservationIgnored private var isUsingDemoItems = false
    @ObservationIgnored private var persistTask: Task<Void, Never>?
    @ObservationIgnored private var widgetSummarySyncTask: Task<Void, Never>?
    @ObservationIgnored private var lastSyncedWidgetSummary: NotificationCenterWidgetSummary?
    @ObservationIgnored private static let storageFilename = "duo_notification_center_v1.json"

    private init() {
        loadFromDisk()
        refreshVisibleItems()
    }

    public func filteredItems(for filter: DuoNotificationFilter) -> [DuoNotificationEntry] {
        DuoNotificationFeedEngine.filtered(items, by: filter)
    }

    public func filteredItems(for query: DuoNotificationQuery) -> [DuoNotificationEntry] {
        DuoNotificationFeedEngine.filtered(items, query: query)
    }

    public func filterCount(for filter: DuoNotificationFilter) -> Int {
        filterCount(for: filter, in: items)
    }

    public func filterCount(for filter: DuoNotificationFilter, in entries: [DuoNotificationEntry]) -> Int {
        switch filter {
        case .all: return entries.count
        case .unread: return entries.reduce(0) { $0 + ($1.isRead ? 0 : 1) }
        case .approvals: return entries.reduce(0) { $0 + ($1.category == .approval ? 1 : 0) }
        case .compact: return entries.reduce(0) { $0 + ($1.category == .compact ? 1 : 0) }
        case .completed: return entries.reduce(0) { $0 + ($1.category == .completed ? 1 : 0) }
        case .failed: return entries.reduce(0) { $0 + ($1.category == .failed ? 1 : 0) }
        case .quota: return entries.reduce(0) { $0 + ($1.category == .quota ? 1 : 0) }
        }
    }

    public func availableHosts() -> [DuoNotificationFacetOption] {
        DuoNotificationFeedEngine.availableHosts(from: items)
    }

    public func availableWorkspaces(for hostFilter: DuoNotificationHostFilter? = nil) -> [DuoNotificationFacetOption] {
        DuoNotificationFeedEngine.availableWorkspaces(from: items, hostFilter: hostFilter)
    }

    // MARK: - Data Ingestion & Cross-Device Read Reconciliation

    /// Reconciles the active gateway's canonical conversation list into the notification feed.
    /// Automatically marks notifications read when the conversation was opened on another device.
    public func reconcileConversations(_ conversations: [ConversationItem]) {
        if AppSettings.shared.isDemoMode {
            ensureDemoItemsSeeded()
            isUsingDemoItems = true
            refreshVisibleItems()
            return
        }
        isUsingDemoItems = false

        let activeProfile = GatewayProfileStore.shared.activeProfile
        let activeGatewayId = activeProfile?.gatewayId ?? activeProfile?.id
        let activeHostLabel = activeProfile?.resolvedDisplayName ?? ""

        let snapshots = conversations.map { conv in
            DuoConversationSnapshot(
                id: conv.id,
                title: conv.title,
                workspaceName: conv.workspaceName,
                needsAction: conv.status.needsAction,
                isError: conv.status.isError,
                isWorking: conv.isWorking,
                isUnread: conv.isUnread,
                isArchived: conv.isArchived,
                isSubagent: conv.isSubagent,
                isSideQuestion: conv.isSideQuestion,
                isDraft: conv.isDraft,
                lastModified: conv.lastModified ?? .distantPast,
                lastUserViewDate: conv.lastUserViewDate,
                stepCount: conv.stepCount,
                statusDetail: ""
            )
        }

        let approvalFallback = String(localized: "等待命令审批或方案确认，点击直达会话处理")
        let errorFallback = String(localized: "任务执行失败或异常终止，点击查看详情与错误日志")
        DuoNotificationFeedEngine.reconcileConversations(
            into: &feedState,
            snapshots: snapshots,
            activeGatewayId: activeGatewayId,
            activeHostLabel: activeHostLabel,
            fallbackApprovalSummary: approvalFallback,
            fallbackErrorSummary: errorFallback,
            fallbackCompletedSummary: { steps in
                if steps > 0 {
                    return String(localized: "任务已完成（\(steps) 步），点击查看最新结果", locale: AppUILanguage.westernDigitLocale)
                }
                return String(localized: "任务已完成，点击查看最新结果")
            }
        )
        refreshVisibleItems()
        schedulePersist()
    }

    /// Ingests a real-time `/gateway/events` WebSocket `type == "alert"` frame.
    public func ingestGatewayAlert(_ alert: GatewayAlertEvent) {
        guard !AppSettings.shared.isDemoMode else { return }
        isUsingDemoItems = false

        let activeProfile = GatewayProfileStore.shared.activeProfile
        let gwId = activeProfile?.gatewayId ?? activeProfile?.id
        let hostLabel = activeProfile?.resolvedDisplayName ?? ""
        let category = DuoNotificationCategory.from(
            wsAlertKind: alert.kind,
            title: alert.title,
            body: alert.body
        )
        let title = !alert.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? alert.conversationTitle
            : alert.title
        let summary = !alert.summary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? alert.summary
            : alert.body
        let timestamp: Date = {
            if let ts = alert.ts, ts > 0 {
                return Date(timeIntervalSince1970: Double(ts) / 1000.0)
            }
            return Date()
        }()

        let isViewingSame = isActivelyViewing(cascadeId: alert.cascadeId, gatewayId: gwId)
        DuoNotificationFeedEngine.ingestAlert(
            into: &feedState,
            category: category,
            cascadeId: alert.cascadeId,
            gatewayId: gwId,
            hostLabel: hostLabel,
            workspaceName: alert.workspaceName,
            title: title,
            contextSummary: summary,
            timestamp: timestamp,
            isRead: isViewingSame,
            source: .wsAlert
        )
        refreshVisibleItems()
        schedulePersist()
    }

    /// Ingests an iOS remote push payload (foreground `willPresent`, tapped `didReceive`, or delivered tray).
    public func ingestRemotePush(
        title: String,
        subtitle: String,
        body: String,
        categoryIdentifier: String,
        cascadeId: String?,
        gatewayId: String?,
        timestamp: Date = Date(),
        isRead: Bool = false
    ) {
        guard !AppSettings.shared.isDemoMode else { return }
        isUsingDemoItems = false

        let category = DuoNotificationCategory.from(pushCategory: categoryIdentifier)
        let resolvedHost = resolveHostLabel(forGatewayId: gatewayId, fallbackSubtitle: subtitle)
        let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanBody = body.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanSub = subtitle.trimmingCharacters(in: .whitespacesAndNewlines)
        let displayTitle = !cleanSub.isEmpty && cleanSub != resolvedHost ? cleanSub : cleanTitle

        DuoNotificationFeedEngine.ingestAlert(
            into: &feedState,
            category: category,
            cascadeId: cascadeId,
            gatewayId: gatewayId,
            hostLabel: resolvedHost,
            workspaceName: "",
            title: displayTitle.isEmpty ? cleanTitle : displayTitle,
            contextSummary: cleanBody,
            timestamp: timestamp,
            isRead: isRead,
            source: .osPush
        )
        refreshVisibleItems()
        schedulePersist()
    }

    /// Pulls delivered iOS notifications currently sitting in the system tray so alerts received while
    /// the app was suspended immediately appear in the Duo Notification Center with full context and `?gw=`.
    public func syncDeliveredSystemNotifications() {
        guard !AppSettings.shared.isDemoMode, AppSettings.shared.isPaired else { return }
        UNUserNotificationCenter.current().getDeliveredNotifications { notifications in
            guard !notifications.isEmpty else { return }
            let payloads: [(title: String, subtitle: String, body: String, category: String, cid: String?, gwId: String?, date: Date)] = notifications.compactMap { notif in
                let content = notif.request.content
                let userInfo = content.userInfo
                let rawCategory = !content.categoryIdentifier.isEmpty
                    ? content.categoryIdentifier
                    : ((userInfo["category"] as? String)
                        ?? ((userInfo["aps"] as? [AnyHashable: Any])?["category"] as? String)
                        ?? "")
                let cid = PushNotificationManager.extractCascadeId(from: userInfo)
                let gwId = PushNotificationManager.extractGatewayId(from: userInfo)
                guard cid != nil || rawCategory.lowercased() == "quota_alert" else { return nil }
                return (
                    title: content.title,
                    subtitle: content.subtitle,
                    body: content.body,
                    category: rawCategory,
                    cid: cid,
                    gwId: gwId,
                    date: notif.date
                )
            }
            guard !payloads.isEmpty else { return }
            Task { @MainActor in
                for item in payloads {
                    self.ingestRemotePush(
                        title: item.title,
                        subtitle: item.subtitle,
                        body: item.body,
                        categoryIdentifier: item.category,
                        cascadeId: item.cid,
                        gatewayId: item.gwId,
                        timestamp: item.date,
                        isRead: false
                    )
                }
            }
        }
    }

    // MARK: - User Actions

    public func markCascadeRead(_ cascadeId: String, gatewayId: String? = nil) {
        let activeGw = gatewayId ?? GatewayProfileStore.shared.activeProfile?.gatewayId ?? GatewayProfileStore.shared.activeProfile?.id
        if isUsingDemoItems {
            DuoNotificationFeedEngine.markCascadeRead(in: &demoState, cascadeId: cascadeId, gatewayId: activeGw)
        } else {
            DuoNotificationFeedEngine.markCascadeRead(in: &feedState, cascadeId: cascadeId, gatewayId: activeGw)
            schedulePersist()
        }
        refreshVisibleItems()
    }

    public func markRead(id: String) {
        if isUsingDemoItems {
            DuoNotificationFeedEngine.markRead(in: &demoState, id: id)
        } else {
            DuoNotificationFeedEngine.markRead(in: &feedState, id: id)
            schedulePersist()
        }
        refreshVisibleItems()
    }

    public func toggleRead(id: String, syncWith viewModel: ConversationListViewModel? = nil) {
        let updated: DuoNotificationEntry?
        if isUsingDemoItems {
            updated = DuoNotificationFeedEngine.toggleRead(in: &demoState, id: id)
        } else {
            updated = DuoNotificationFeedEngine.toggleRead(in: &feedState, id: id)
            schedulePersist()
        }
        refreshVisibleItems()

        guard !isUsingDemoItems, let updated, let cid = updated.cascadeId, !updated.isActionStillActive, let viewModel else {
            return
        }
        if let conv = viewModel.conversations.first(where: { $0.id == cid }),
           !conv.status.needsAction && !conv.status.isError && !conv.isWorking {
            Task {
                await viewModel.setConversationUnread(for: conv, unread: !updated.isRead)
            }
        }
    }

    /// Marks all notifications read immediately and best-effort syncs idle unread conversations
    /// on the active gateway so Desktop/Web/Android reflect the cleared unread state.
    public func markAllRead(syncWith viewModel: ConversationListViewModel? = nil) {
        if isUsingDemoItems {
            DuoNotificationFeedEngine.markAllRead(in: &demoState)
            refreshVisibleItems()
            return
        }
        let targets = DuoNotificationFeedEngine.markAllRead(in: &feedState)
        refreshVisibleItems()
        schedulePersist()

        guard let viewModel, !targets.isEmpty else { return }
        let activeGw = GatewayProfileStore.shared.activeProfile?.gatewayId ?? GatewayProfileStore.shared.activeProfile?.id
        let activeIds = Set(targets.compactMap { t -> String? in
            if t.gatewayId == nil || activeGw == nil || t.gatewayId == activeGw {
                return t.cascadeId
            }
            return nil
        })
        let idleUnread = viewModel.conversations.filter { conv in
            activeIds.contains(conv.id) && conv.isUnread && !conv.status.needsAction && !conv.status.isError && !conv.isWorking
        }
        guard !idleUnread.isEmpty else { return }
        // Bound upstream annotation burst to keep Read All fast and gentle on the language server.
        let bounded = Array(idleUnread.prefix(20))
        Task {
            for conv in bounded {
                await viewModel.setConversationUnread(for: conv, unread: false)
            }
        }
    }

    public func dismiss(id: String) {
        if isUsingDemoItems {
            DuoNotificationFeedEngine.dismiss(in: &demoState, id: id)
        } else {
            DuoNotificationFeedEngine.dismiss(in: &feedState, id: id)
            schedulePersist()
        }
        refreshVisibleItems()
    }

    public func clearAllForUnpair() {
        persistTask?.cancel()
        persistTask = nil
        widgetSummarySyncTask?.cancel()
        widgetSummarySyncTask = nil
        lastSyncedWidgetSummary = nil
        feedState = DuoNotificationFeedState()
        demoState = DuoNotificationFeedState()
        isUsingDemoItems = false
        items = []
        if let url = storageURL() {
            try? FileManager.default.removeItem(at: url)
        }
        QuotaWidgetStore.shared.clearNotificationCenterSummary()
        QuotaWidgetStore.shared.reloadControlCenterControl(ofKind: QuotaWidgetConstants.controlNotificationCenterKind)
    }

    // MARK: - Helpers & Demo Seed

    private func refreshVisibleItems() {
        items = isUsingDemoItems ? demoState.entries : feedState.entries
        scheduleWidgetSummarySyncIfNeeded()
    }

    private func scheduleWidgetSummarySyncIfNeeded() {
        guard !isUsingDemoItems else { return }
        let entries = feedState.entries
        let hostBuckets = DuoNotificationFeedEngine.widgetHostCountBuckets(from: entries).map {
            NotificationCenterWidgetHostSummary(
                gatewayId: $0.gatewayId,
                hostLabel: $0.hostLabel,
                unreadCount: $0.unreadCount,
                activeApprovalCount: $0.activeApprovalCount
            )
        }
        let summary = NotificationCenterWidgetSummary(
            totalCount: entries.count,
            unreadCount: entries.reduce(0) { $0 + ($1.isRead ? 0 : 1) },
            activeApprovalCount: entries.reduce(0) { $0 + ($1.category == .approval && $1.isActionStillActive ? 1 : 0) },
            byHost: hostBuckets,
            updatedAt: Date()
        )
        if let previous = lastSyncedWidgetSummary, previous.hasSameCounts(as: summary) {
            return
        }
        lastSyncedWidgetSummary = summary
        widgetSummarySyncTask?.cancel()
        widgetSummarySyncTask = Task.detached(priority: .utility) {
            try? await Task.sleep(nanoseconds: 200_000_000)
            guard !Task.isCancelled else { return }
            QuotaWidgetStore.shared.saveNotificationCenterSummary(summary)
            QuotaWidgetStore.shared.reloadControlCenterControl(ofKind: QuotaWidgetConstants.controlNotificationCenterKind)
        }
    }

    private func isActivelyViewing(cascadeId: String?, gatewayId: String?) -> Bool {
        guard let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty else {
            return false
        }
        let pm = PushNotificationManager.shared
        guard pm.activeViewingCascadeId == cid, !pm.hasBlockingModalPresented else { return false }
        if let gwId = gatewayId, !gwId.isEmpty, let active = GatewayProfileStore.shared.activeProfile {
            return active.gatewayId == gwId || active.id == gwId
        }
        return true
    }

    private func resolveHostLabel(forGatewayId gatewayId: String?, fallbackSubtitle: String) -> String {
        if let gw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty,
           let matched = GatewayProfileStore.shared.profile(matchingGatewayId: gw) {
            return matched.resolvedDisplayName
        }
        if let active = GatewayProfileStore.shared.activeProfile {
            return active.resolvedDisplayName
        }
        return fallbackSubtitle.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private func ensureDemoItemsSeeded() {
        guard demoState.entries.isEmpty else { return }
        let now = Date()
        demoState = DuoNotificationFeedState(
            entries: [
                DuoNotificationEntry(
                    id: "demo-notif-1",
                    cascadeId: "demo-0017-cmd-approval",
                    gatewayId: nil,
                    hostLabel: "Mac Studio",
                    workspaceName: DemoGateway.t("部署脚本", "Deploy Scripts"),
                    category: .approval,
                    title: DemoGateway.t("生产集群灰度发布与缓存清理", "Canary rollout & Redis TTL cleanup"),
                    contextSummary: DemoGateway.t(
                        "请求执行: bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway",
                        "Run command: bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway"
                    ),
                    timestamp: now.addingTimeInterval(-60),
                    isRead: false,
                    isActionStillActive: true,
                    source: .demo
                ),
                DuoNotificationEntry(
                    id: "demo-notif-2",
                    cascadeId: "demo-0002-login-500",
                    gatewayId: nil,
                    hostLabel: "Mac Studio",
                    workspaceName: DemoGateway.t("核心鉴权服务", "Auth Service"),
                    category: .failed,
                    title: DemoGateway.t("登录接口 500 错误排查", "Auth login 500 incident triage"),
                    contextSummary: DemoGateway.t(
                        "执行异常终止: OAuth JWKS 轮换校验测试在第 14 步超时退出",
                        "Task failed at step 14: OAuth JWKS rotation test timed out"
                    ),
                    timestamp: now.addingTimeInterval(-4 * 60),
                    isRead: false,
                    isActionStillActive: false,
                    source: .demo
                ),
                DuoNotificationEntry(
                    id: "demo-notif-3",
                    cascadeId: "demo-0001-upload",
                    gatewayId: nil,
                    hostLabel: "Ubuntu CI",
                    workspaceName: DemoGateway.t("客户端重构", "Mobile Client"),
                    category: .completed,
                    title: DemoGateway.t("分片上传链路断点续传重构", "Resumable multipart upload refactor"),
                    contextSummary: DemoGateway.t(
                        "任务已完成（18 步）：全部 42 项单测与并发回归通过",
                        "Completed in 18 steps: all 42 unit & concurrency tests passed"
                    ),
                    timestamp: now.addingTimeInterval(-11 * 60),
                    isRead: false,
                    isActionStillActive: false,
                    source: .demo
                ),
                DuoNotificationEntry(
                    id: "demo-notif-4",
                    cascadeId: "demo-0012-swarm",
                    gatewayId: nil,
                    hostLabel: "Mac Studio",
                    workspaceName: DemoGateway.t("多代理编排", "Swarm Lab"),
                    category: .compact,
                    title: DemoGateway.t("多代理并发压测与内存剖析", "Multi-agent stress & memory audit"),
                    contextSummary: DemoGateway.t(
                        "上下文已达 84%（168K / 200K），建议压缩上下文以保留提示词缓存",
                        "Context at 84% (168K / 200K) — compaction recommended to preserve prompt cache"
                    ),
                    timestamp: now.addingTimeInterval(-26 * 60),
                    isRead: false,
                    isActionStillActive: false,
                    source: .demo
                ),
                DuoNotificationEntry(
                    id: "demo-notif-5",
                    cascadeId: "demo-0003-migration",
                    gatewayId: nil,
                    hostLabel: "Win-RTX",
                    workspaceName: DemoGateway.t("数据平台", "Data Platform"),
                    category: .completed,
                    title: DemoGateway.t("零停机数据库 Schema 迁移脚本", "Zero-downtime DB schema migration"),
                    contextSummary: DemoGateway.t(
                        "已完成回滚校验并导出 SQL 迁移清单（已由桌面端阅读同步为已读）",
                        "Rollback verification finished and SQL checklist exported (synced read from Desktop)"
                    ),
                    timestamp: now.addingTimeInterval(-60 * 60),
                    isRead: true,
                    isActionStillActive: false,
                    source: .demo
                )
            ]
        )
    }

    private func storageURL() -> URL? {
        FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?
            .appendingPathComponent(Self.storageFilename)
    }

    private func loadFromDisk() {
        guard let url = storageURL(),
              let data = try? Data(contentsOf: url),
              var decoded = try? JSONDecoder().decode(DuoNotificationFeedState.self, from: data) else {
            return
        }
        DuoNotificationFeedEngine.pruneAndSort(&decoded)
        feedState = decoded
    }

    private func schedulePersist() {
        persistTask?.cancel()
        guard let encoded = try? JSONEncoder().encode(feedState),
              let targetURL = storageURL() else {
            return
        }
        persistTask = Task.detached(priority: .utility) {
            try? await Task.sleep(nanoseconds: 350_000_000)
            guard !Task.isCancelled else { return }
            try? encoded.write(to: targetURL, options: .atomic)
        }
    }
}
