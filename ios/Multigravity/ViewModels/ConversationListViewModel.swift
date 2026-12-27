import ActivityKit
import Foundation
import Observation
import QuartzCore
import SwiftUI

@Observable
@MainActor
public final class ConversationListViewModel {
    public enum WorkspaceFilter: Equatable, Hashable, Sendable {
        case chat
        case starred
        case workspace(String)
        case archived

        public var displayName: String {
            switch self {
            case .chat:
                return String(localized: "独立会话")
            case .starred:
                return String(localized: "已星标")
            case .workspace(let name):
                return name
            case .archived:
                return String(localized: "已归档")
            }
        }

        public var isPureChat: Bool {
            if case .chat = self { return true }
            return false
        }

        public var isStarred: Bool {
            if case .starred = self { return true }
            return false
        }

        public var isArchived: Bool {
            if case .archived = self { return true }
            return false
        }

        public func matches(_ item: ConversationItem) -> Bool {
            switch self {
            case .chat:
                return !item.isArchived && item.isPureChat
            case .starred:
                return !item.isArchived && item.isStarred
            case .workspace(let name):
                return !item.isArchived && !item.isPureChat && item.workspaceName == name
            case .archived:
                return item.isArchived
            }
        }
    }

    public struct WorkspaceFilterOption: Identifiable, Hashable, Sendable {
        public let filter: WorkspaceFilter
        public let count: Int
        public let latestModified: Date
        public let isScheduledTask: Bool

        public init(filter: WorkspaceFilter, count: Int, latestModified: Date, isScheduledTask: Bool = false) {
            self.filter = filter
            self.count = count
            self.latestModified = latestModified
            self.isScheduledTask = isScheduledTask
        }

        public var id: String {
            switch filter {
            case .chat:
                return "__pure_chat__"
            case .starred:
                return "__starred__"
            case .workspace(let name):
                return "ws:\(name)"
            case .archived:
                return "__archived__"
            }
        }
    }

    public enum StatusQuickFilter: String, CaseIterable, Equatable, Hashable, Sendable {
        case all
        case running
        case needsAction
        case error
        case completed

        public var title: String {
            switch self {
            case .all:
                return String(localized: "全部")
            case .running:
                return String(localized: "运行中")
            case .needsAction:
                return String(localized: "待处理")
            case .error:
                return String(localized: "异常")
            case .completed:
                return String(localized: "已完成")
            }
        }

        /// Strictly mutually exclusive primary triage buckets:
        /// running + needsAction (action + unread) + error + completed === all.
        public func matches(_ item: ConversationItem, hasLocalDraft: Bool) -> Bool {
            switch self {
            case .all:
                return true
            case .running:
                return !item.status.needsAction && item.isWorking
            case .needsAction:
                return item.status.needsAction || (!item.isWorking && !item.status.isError && item.isUnread)
            case .error:
                return !item.status.needsAction && !item.isWorking && item.status.isError
            case .completed:
                return !item.status.needsAction && !item.isWorking && !item.status.isError && !item.isUnread
            }
        }
    }

    public var selectedStatusFilter: StatusQuickFilter = .all

    @ObservationIgnored var conversationsRevision: UInt64 = 0
    @ObservationIgnored var archivedItemsRevision: UInt64 = 0
    @ObservationIgnored var deleteTombstoneRevision: UInt64 = 0
    @ObservationIgnored var folderStateRevision: UInt64 = 0
    @ObservationIgnored var branchExpansionRevision: UInt64 = 0
    @ObservationIgnored var manualOrderRevision: UInt64 = 0

    @ObservationIgnored private var isInitialized: Bool = false
    @ObservationIgnored private var pendingDuoReconcileWorkItem: DispatchWorkItem? = nil

    public var conversations: [ConversationItem] = [] {
        didSet {
            conversationsRevision &+= 1
            if isInitialized {
                scheduleDuoNotificationReconcile()
            }
        }
    }

    /// Coalesces iPhone Duo Notification Center reconciliation onto the next main-queue turn so
    /// `conversations.didSet` never queries `UIWindow.safeAreaInsets` or mutates another `@Observable`
    /// store synchronously during `ConversationListViewModel.init()` / SwiftUI `AttributeGraph` passes.
    /// Synchronous `safeAreaInsets` queries during initial `@State` evaluation trigger an iOS 27.1+
    /// `AttributeGraph` cycle (`Cycle detected through attribute`) that breaks `NavigationStack` pushes.
    private func scheduleDuoNotificationReconcile() {
        guard pendingDuoReconcileWorkItem == nil else { return }
        let work = DispatchWorkItem { [weak self] in
            MainActor.assumeIsolated {
                guard let self else { return }
                self.pendingDuoReconcileWorkItem = nil
                guard NavigationPopWorkaround.isPhoneDuoHardware
                    || NavigationPopWorkaround.hasActivePortraitVerticalBarSafeAreaInset() else {
                    return
                }
                DuoNotificationStore.shared.reconcileConversations(self.conversations)
            }
        }
        pendingDuoReconcileWorkItem = work
        DispatchQueue.main.async(execute: work)
    }
    public var archivedProjects: [ProjectItem] = []
    public var isLoadingArchivedProjects: Bool = false
    public var searchQuery: String = "" {
        didSet {
            if searchQuery != oldValue {
                if !searchCollapsedBranchParentIDs.isEmpty {
                    searchCollapsedBranchParentIDs.removeAll()
                }
                if !searchCollapsedFolderIDs.isEmpty {
                    searchCollapsedFolderIDs.removeAll()
                }
                if selectedWorkspaceFilter == .archived && serverArchivedCount != nil {
                    scheduleArchivedSearchReload()
                }
            }
        }
    }
    /// 已手动展开旁路快问折叠组的父会话 ID 集合（默认全部折叠）。
    public var expandedBranchParentIDs: Set<String> = [] {
        didSet { branchExpansionRevision &+= 1 }
    }
    /// 搜索状态下用户手动收起的父会话 ID 集合（搜索词变化时自动清空）。
    public var searchCollapsedBranchParentIDs: Set<String> = [] {
        didSet { branchExpansionRevision &+= 1 }
    }
    /// 子旁路存在待审批（Action）自动展开后，用户显式手动折叠的父会话 ID 集合。
    public var manuallyCollapsedActionBranchParentIDs: Set<String> = [] {
        didSet { branchExpansionRevision &+= 1 }
    }
    /// 已手动展开的工作区文件夹 ID 集合（与网关漫游同步；默认非置顶文件夹收起）。
    public var expandedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 已手动折叠的工作区文件夹 ID 集合（含显式折叠的置顶文件夹，与网关漫游同步）。
    public var collapsedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 非项目分组（状态 / 环境 / 代码库）的纯本地展开集合（不写入网关漫游同步）。
    public var nonProjectExpandedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 非项目分组（状态 / 环境 / 代码库）的纯本地折叠集合（不写入网关漫游同步）。
    public var nonProjectCollapsedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 搜索状态下用户临时手动折叠的工作区文件夹 ID 集合（搜索词变化时自动清空）。
    public var searchCollapsedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 文件夹拖拽排序期间的纯本地临时全折叠态（绝不写入持久化或网关漫游状态，拖拽结束/取消后立即还原）。
    public var isFolderReorderCollapseActive: Bool = false {
        didSet { folderStateRevision &+= 1 }
    }
    /// 已置顶在首页顶部的工作区文件夹 ID 集合（按网关隔离持久化）。
    public var pinnedFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 用户自定义调整过的工作区文件夹顺序（按网关隔离持久化）。
    public var customFolderOrder: [String] = [] {
        didSet { folderStateRevision &+= 1 }
    }
    /// 已置顶会话的跨端同步排序（按网关隔离持久化）。
    public var pinnedConversationOrder: [String] = []
    /// 标记现有文件夹顺序是否已完成首次锚定（锚定后原有顺序锁定，后续新文件夹自动排在最顶部）。
    public var folderOrderAnchored: Bool = false
    /// 会话较多的工作区文件夹中，用户已点击「展开其余会话」的文件夹 ID 集合。
    public var expandedOverflowFolderIDs: Set<String> = [] {
        didSet { folderStateRevision &+= 1 }
    }
    public var selectedWorkspaceFilter: WorkspaceFilter? = nil {
        didSet {
            if selectedWorkspaceFilter != .archived {
                cancelArchiveAutoExit()
            } else if oldValue != .archived && serverArchivedCount != nil {
                Task { @MainActor [weak self] in
                    await self?.loadArchivedConversationsPage(reset: true)
                }
            }
        }
    }
    /// Server-reported archived conversation count when the gateway honors `X-Exclude-Archived: 1`.
    public var serverArchivedCount: Int? = nil
    /// On-demand paginated archived conversations loaded from `GET /gateway/conversations/archived`.
    public var archivedPageItems: [ConversationItem] = [] {
        didSet { archivedItemsRevision &+= 1 }
    }
    public var archivedTotalCount: Int = 0
    public var archivedHasMore: Bool = false
    public var isLoadingArchivedPage: Bool = false
    public var archivedErrorMessage: String? = nil
    /// Normalized query string for which `archivedPageItems` currently reflects authoritative server filtering.
    public var archivedCompletedQuery: String = ""
    @ObservationIgnored var archivedNextOffset: Int = 0
    @ObservationIgnored var archivedLoadedQuery: String = ""
    @ObservationIgnored var archivedLoadedSort: AppSettings.ConversationListOrder = .recentActivity
    @ObservationIgnored var archivedFetchTask: Task<Void, Never>? = nil
    @ObservationIgnored var archivedSearchDebounceTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastAuxPrefsSyncAt: Date = .distantPast
    static let backgroundAuxSyncMinInterval: TimeInterval = 300.0
    /// True during the brief window after unarchiving the last archived item while its row
    /// finishes sliding out before exiting the `.archived` filter, preventing the empty-state flash.
    public var isAutoExitingArchive: Bool = false
    public var isLoading: Bool = false
    /// True while fetching live list updates on top of already-rendered cached conversations.
    public var isSyncingLive: Bool = false
    /// True after user tapped Refresh on a cached/warning state until request finishes.
    public var isRetryingSync: Bool = false
    /// Briefly true (~1.1s) after a visible syncing/cached indicator completes cleanly (green "已同步" pill).
    public var showJustSyncedPill: Bool = false
    @ObservationIgnored var justSyncedDismissTask: Task<Void, Never>? = nil
    public struct SyncRetryFailureFeedback: Equatable, Sendable {
        public let id: UInt64
        public let detail: String
    }

    public var errorMessage: String? = nil
    /// Non-blocking calm notice shown when a refresh could not complete or Hub reports slow nodes
    /// while cached conversations are already on screen.
    public var syncWarningMessage: String? = nil
    /// Concise localized failure reason displayed underneath `syncWarningMessage` for cached fallbacks.
    public var syncWarningDetail: String? = nil
    /// Raw diagnostic error string backing `ErrorTroubleshootSheet` when tapping the cached sync banner.
    public var syncWarningRawError: String? = nil
    /// Compact `HH:mm:ss` timestamp of the latest cached sync failure so retries visibly update.
    public var syncWarningUpdatedAtText: String? = nil
    /// Monotonic event emitted when an explicit user refresh (`retrySync` / `pullToRefresh`) fails while cached.
    public var syncRetryFailureFeedback: SyncRetryFailureFeedback? = nil
    @ObservationIgnored var syncRetryFailureFeedbackSeq: UInt64 = 0
    public var syncWarningCanLaunchUpstream: Bool = false
    public var syncWarningLaunchTarget: String? = nil
    public var isLaunchingUpstreamFromSyncWarning: Bool = false
    public var syncWarningLaunchStatusText: String? = nil
    public var syncWarningLaunchError: String? = nil
    @ObservationIgnored var syncWarningLaunchProbeTask: Task<Void, Never>? = nil
    @ObservationIgnored var syncWarningLaunchTask: Task<Void, Never>? = nil

    @MainActor
    public func clearSyncWarning() {
        syncWarningLaunchProbeTask?.cancel()
        syncWarningLaunchProbeTask = nil
        syncWarningLaunchTask?.cancel()
        syncWarningLaunchTask = nil
        syncWarningMessage = nil
        syncWarningDetail = nil
        syncWarningRawError = nil
        syncWarningUpdatedAtText = nil
        syncWarningCanLaunchUpstream = false
        syncWarningLaunchTarget = nil
        isLaunchingUpstreamFromSyncWarning = false
        syncWarningLaunchStatusText = nil
        syncWarningLaunchError = nil
    }

    @MainActor
    func resetSyncWarningLaunchOnly() {
        syncWarningLaunchProbeTask?.cancel()
        syncWarningLaunchProbeTask = nil
        if !isLaunchingUpstreamFromSyncWarning {
            syncWarningCanLaunchUpstream = false
            syncWarningLaunchTarget = nil
            syncWarningLaunchStatusText = nil
            syncWarningLaunchError = nil
        }
    }

    @MainActor
    func handleCachedSyncFailure(error: Error, startEpoch: UInt64, isUserInitiated: Bool = false) {
        let rawError = error.localizedDescription
        let guide = ErrorDiagnostics.diagnose(message: rawError, action: "fetchConversations")
        let explicitStatusCode: Int? = {
            if case let APIError.serverError(code, _) = error {
                return code
            }
            return nil
        }()
        let detail = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: rawError,
            guideTitle: guide.title,
            isGenericCategory: guide.category == .generic,
            statusCode: explicitStatusCode
        )
        self.syncWarningMessage = String(localized: "已显示缓存")
        self.syncWarningDetail = detail.isEmpty ? nil : detail
        let trimmedRaw = rawError.trimmingCharacters(in: .whitespacesAndNewlines)
        self.syncWarningRawError = trimmedRaw.isEmpty ? nil : trimmedRaw
        self.syncWarningUpdatedAtText = ConversationListSyncPolicy.formatFailureClockTime(Date())
        if isUserInitiated {
            syncRetryFailureFeedbackSeq &+= 1
            let feedbackDetail = detail.isEmpty ? guide.title : detail
            self.syncRetryFailureFeedback = SyncRetryFailureFeedback(
                id: syncRetryFailureFeedbackSeq,
                detail: feedbackDetail
            )
        }
        guard settings.isPaired, !settings.isDemoMode else {
            resetSyncWarningLaunchOnly()
            return
        }
        let reason = (guide.upstreamReason ?? "").lowercased()
        let isLaunchableReason = guide.category == .upstreamNotConnected && (reason.isEmpty || reason == "antigravity_not_running")
        guard isLaunchableReason else {
            resetSyncWarningLaunchOnly()
            return
        }
        if guide.canLaunchUpstream {
            syncWarningLaunchProbeTask?.cancel()
            syncWarningLaunchProbeTask = nil
            self.syncWarningCanLaunchUpstream = true
            self.syncWarningLaunchTarget = guide.launchTarget ?? self.syncWarningLaunchTarget
            return
        }
        guard !isLaunchingUpstreamFromSyncWarning else { return }
        syncWarningLaunchProbeTask?.cancel()
        syncWarningLaunchProbeTask = Task { @MainActor [weak self] in
            let cap = await UpstreamLaunchRunner.probeCapability()
            guard !Task.isCancelled, let self else { return }
            guard GatewayRuntimeState.shared.epoch == startEpoch, self.syncWarningMessage != nil else { return }
            if cap.alreadyConnected {
                self.clearSyncWarning()
                self.conversationsListETag = nil
                await self.fetchConversations(isBackgroundPoll: false, bypassETag: true)
            } else if cap.canLaunch {
                self.syncWarningCanLaunchUpstream = true
                self.syncWarningLaunchTarget = cap.target ?? self.syncWarningLaunchTarget
            } else {
                self.resetSyncWarningLaunchOnly()
            }
        }
    }

    @MainActor
    public func launchUpstreamFromSyncWarning() {
        guard !isLaunchingUpstreamFromSyncWarning else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let targetHint = syncWarningLaunchTarget
        syncWarningLaunchProbeTask?.cancel()
        syncWarningLaunchProbeTask = nil
        syncWarningCanLaunchUpstream = true
        isLaunchingUpstreamFromSyncWarning = true
        syncWarningLaunchStatusText = nil
        syncWarningLaunchError = nil
        syncWarningLaunchTask?.cancel()
        syncWarningLaunchTask = Task { @MainActor [weak self] in
            guard let self else { return }
            let outcome = await UpstreamLaunchRunner.launchAndWait(targetHint: targetHint) { [weak self] msg in
                guard let self, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                self.syncWarningLaunchStatusText = msg
            }
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
            switch outcome {
            case .connected:
                self.clearSyncWarning()
                self.eventsClient.reconnect(onlyIfStarted: true)
                self.conversationsListETag = nil
                await self.fetchConversations(isBackgroundPoll: false, bypassETag: true)
            case .failed(let msg), .timedOut(let msg):
                self.isLaunchingUpstreamFromSyncWarning = false
                self.syncWarningLaunchStatusText = nil
                self.syncWarningLaunchError = msg
            case .cancelled:
                self.isLaunchingUpstreamFromSyncWarning = false
                self.syncWarningLaunchStatusText = nil
            }
        }
    }

    func triggerJustSyncedPillIfNeeded(wasVisible: Bool) {
        guard wasVisible, !conversations.isEmpty else { return }
        justSyncedDismissTask?.cancel()
        showJustSyncedPill = true
        justSyncedDismissTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 550_000_000)
            guard !Task.isCancelled, let self else { return }
            self.showJustSyncedPill = false
        }
    }
    @ObservationIgnored var conversationsListETag: String? = nil
    @ObservationIgnored var fetchCoordinator = ConversationListFetchCoordinator()
    @ObservationIgnored var lastNetworkFetchCommitAt: CFTimeInterval = 0
    
    public var quotaResponse: CockpitQuotaResponse? = nil
    public var tokenHistory: TokenHistoryResponse? = nil
    public var isLoadingTokenHistory: Bool = false
    public var globalBackgroundTasks: [GlobalBackgroundTaskItem] = []
    
    let apiClient: APIClient
    let settings: AppSettings
    let cacheManager: CacheManager
    
    // Tombstones to prevent race conditions & data reflow from polling while deleting
    var pendingDeleteCascadeIDs: Set<String> = [] {
        didSet { deleteTombstoneRevision &+= 1 }
    }
    var recentlyDeletedIDs: [String: Date] = [:] {
        didSet { deleteTombstoneRevision &+= 1 }
    }
    let tombstoneTTL: TimeInterval = 600.0 // 10 minutes
    // Optimistic archive overrides to prevent in-flight background polls from flipping archive state back mid-animation
    var pendingArchiveStates: [String: (archived: Bool, token: UUID)] = [:]
    var recentlyArchivedStates: [String: (archived: Bool, settledAt: Date)] = [:]
    let archiveSettlementWindow: TimeInterval = 5.0
    var archiveAutoExitTask: Task<Void, Never>? = nil
    // Optimistic pin overrides to prevent in-flight background polls from reverting local pin toggles before RPC settles
    var pendingPinStates: [String: (pinned: Bool, expiresAt: Date)] = [:]
    // Optimistic mute overrides to prevent in-flight background polls from reverting local mute toggles before RPC settles
    var pendingMuteStates: [String: (muted: Bool, token: UUID, expiresAt: Date)] = [:]
    
    var pollTask: Task<Void, Never>? = nil
    /// Gateway push hints for list changes; polling is the fallback and a slow safety net.
    let eventsClient = ConversationEventsClient()
    /// Heartbeat monitor backing the connection dot in the home quota bar.
    public var linkMonitor: ConversationEventsClient { eventsClient }
    /// While the event socket is up, pushed hints drive refreshes and polling only runs this slowly.
    static let eventsSafetyPollSeconds = 60
    /// Cooldown window for background list reordering so concurrent running sessions don't swap rows rapidly.
    static let reorderCooldownSeconds: TimeInterval = 8.0
    var lastReorderUptime: TimeInterval = 0
    var pendingReorderTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastCompatRefresh: Date = .distantPast
    @ObservationIgnored var isRefreshingCompat: Bool = false
    @ObservationIgnored var accountSwitchCompatTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastResumeTime: Date = .distantPast
    @ObservationIgnored var lastNotifiedRouteURL: String? = nil
    struct OrderSyncField: OptionSet {
        let rawValue: Int
        static let orderMode               = OrderSyncField(rawValue: 1 << 0)
        static let folderOrderAnchored     = OrderSyncField(rawValue: 1 << 1)
        static let pinnedFolderIds         = OrderSyncField(rawValue: 1 << 2)
        static let folderCollapse          = OrderSyncField(rawValue: 1 << 3)
        static let customFolderOrder       = OrderSyncField(rawValue: 1 << 4)
        static let customConversationOrder = OrderSyncField(rawValue: 1 << 5)
        static let pinnedConversationOrder = OrderSyncField(rawValue: 1 << 6)
        static let all: OrderSyncField = [
            .orderMode, .folderOrderAnchored, .pinnedFolderIds,
            .folderCollapse, .customFolderOrder, .customConversationOrder,
            .pinnedConversationOrder
        ]
    }
    var isApplyingRemoteOrderPrefs: Bool = false
    var lastRemoteOrderUpdatedAtMs: Int64 = 0
    var conversationOrderRev: Int64 = 0
    var dirtyOrderSyncFields: OrderSyncField = []
    var inFlightOrderSyncFields: OrderSyncField = []
    var pendingOrderSyncTask: Task<Void, Never>? = nil
    @ObservationIgnored var activePrefetchTasksById: [String: Task<Void, Never>] = [:]
    @ObservationIgnored var activePrefetchQueue: [(item: ConversationItem, sig: String)] = []
    @ObservationIgnored var activePrefetchLastAt: [String: Date] = [:]
    @ObservationIgnored var activePrefetchLastSig: [String: String] = [:]
    @ObservationIgnored private nonisolated(unsafe) var notificationObservers: [NSObjectProtocol] = []
    @ObservationIgnored var pendingSummariesDelta: SummariesDeltaEvent? = nil
    @ObservationIgnored nonisolated(unsafe) var deltaDisplayLink: CADisplayLink? = nil
    @ObservationIgnored var lastDeltaCommitAt: CFTimeInterval = 0

    final class DeltaDisplayLinkProxy: NSObject {
        weak var owner: ConversationListViewModel?
        init(_ owner: ConversationListViewModel) { self.owner = owner }
        @objc func onTick(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated { owner.handleDeltaVSync(link) }
            } else {
                link.invalidate()
            }
        }
    }

    deinit {
        pendingDuoReconcileWorkItem?.cancel()
        deltaDisplayLink?.invalidate()
        for observer in notificationObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        notificationObservers.removeAll()
    }
    static let activePrefetchTopN = 10
    static let activePrefetchMaxConcurrency = 2
    static let activePrefetchCooldownRunning: TimeInterval = 3.5
    static let activePrefetchCooldownIdle: TimeInterval = 5.0

    func normalizedCurrentRouteURL() -> String? {
        settings.serverURL?.absoluteString
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased()
    }
    
    public init(
        apiClient: APIClient? = nil,
        settings: AppSettings? = nil,
        cacheManager: CacheManager? = nil
    ) {
        self.apiClient = apiClient ?? .shared
        self.settings = settings ?? .shared
        self.cacheManager = cacheManager ?? .shared
        self.lastNotifiedRouteURL = self.settings.serverURL?.absoluteString
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased()
        self.loadWorkspaceFolderPreferences()
        
        // Immediate local cache restore (filtering out subagents, drafts from cached, and deduplicating)
        let drafts = self.cacheManager.loadLocalDraftConversations()
        let cached = self.cacheManager.loadConversations().filter { !$0.isSubagent && !$0.isDraft }
        let draftIds = Set(drafts.map(\.id))
        let nonDraftCached = cached.filter { !draftIds.contains($0.id) }
        if !nonDraftCached.isEmpty || !drafts.isEmpty {
            let pinnedIds = self.cacheManager.getPinnedConversationIDs()
            let all = (drafts + nonDraftCached).map { $0.withPinned(pinnedIds.contains($0.id)) }
            self.conversations = sortItems(all)
            self.lastReorderUptime = ProcessInfo.processInfo.systemUptime
            self.cacheManager.prewarmSessions(for: nonDraftCached.prefix(15).map(\.id))
        }
        
        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .networkRoutingPreferenceChanged,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            guard let self = self else { return }
            Task { @MainActor in
                let newRoute = self.normalizedCurrentRouteURL()
                guard newRoute != self.lastNotifiedRouteURL else { return }
                self.lastNotifiedRouteURL = newRoute
                self.eventsClient.reconnect(onlyIfStarted: true)
                await self.fetchConversations(isBackgroundPoll: !self.conversations.isEmpty)
            }
        })
        
        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .conversationDraftChanged,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.reloadFromCache()
            }
        })
        
        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .conversationDraftDeleted,
            object: nil,
            queue: .main
        ) { [weak self] notif in
            MainActor.assumeIsolated {
                guard let self = self else { return }
                if let draftId = notif.object as? String {
                    self.conversations.removeAll(where: { $0.id == draftId })
                }
                self.reloadFromCache()
            }
        })
        
        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .conversationUpserted,
            object: nil,
            queue: .main
        ) { [weak self] notif in
            MainActor.assumeIsolated {
                guard let self = self else { return }
                if let item = notif.object as? ConversationItem {
                    self.upsertConversation(item)
                }
            }
        })

        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .conversationDeleted,
            object: nil,
            queue: .main
        ) { [weak self] notif in
            MainActor.assumeIsolated {
                guard let self = self else { return }
                if let cid = notif.object as? String, !cid.isEmpty {
                    self.conversations.removeAll { $0.id == cid }
                    self.recentlyDeletedIDs[cid] = Date()
                }
            }
        })

        notificationObservers.append(NotificationCenter.default.addObserver(
            forName: .conversationSortOrderChanged,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self = self else { return }
                self.reapplyCurrentSortOrder()
            }
        })
        self.isInitialized = true
    }

    @MainActor
    public func reapplyCurrentSortOrder() {
        guard !conversations.isEmpty else { return }
        let sorted = sortItems(conversations)
        markReorderedNow()
        updateConversationsWithAnimation(sorted)
        cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
    }
    
    func purgeExpiredTombstones() {
        let now = Date()
        recentlyDeletedIDs = recentlyDeletedIDs.filter { now.timeIntervalSince($0.value) < tombstoneTTL }
        recentlyArchivedStates = recentlyArchivedStates.filter { now.timeIntervalSince($0.value.settledAt) < archiveSettlementWindow }
    }

    func cancelArchiveAutoExit() {
        archiveAutoExitTask?.cancel()
        archiveAutoExitTask = nil
        if isAutoExitingArchive {
            isAutoExitingArchive = false
        }
    }

    func applyArchiveOverrides(_ items: [ConversationItem], fetchedAt: Date) -> [ConversationItem] {
        guard !pendingArchiveStates.isEmpty || !recentlyArchivedStates.isEmpty else { return items }
        return items.map { item in
            if let pending = pendingArchiveStates[item.id] {
                return item.isArchived == pending.archived ? item : item.withArchived(pending.archived)
            }
            if let recent = recentlyArchivedStates[item.id], fetchedAt < recent.settledAt {
                return item.isArchived == recent.archived ? item : item.withArchived(recent.archived)
            }
            return item
        }
    }
    
    struct BaseVisibilityCacheKey: Equatable {
        let conversationsRevision: UInt64
        let archivedItemsRevision: UInt64
        let serverArchivedCount: Int?
        let deleteTombstoneRevision: UInt64
        let deletedTombstonesRevision: UInt64
    }

    @ObservationIgnored var _cachedBaseVisibility: (key: BaseVisibilityCacheKey, visible: [ConversationItem], archived: [ConversationItem])? = nil

    func resolvedBaseVisibility() -> (visible: [ConversationItem], archived: [ConversationItem]) {
        // Touch observed storage so SwiftUI Observation tracks mutations even on cache hit.
        let _ = conversations.count
        let _ = archivedPageItems.count
        let _ = pendingDeleteCascadeIDs.count
        let _ = recentlyDeletedIDs.count
        let archivedServerCount = serverArchivedCount
        let key = BaseVisibilityCacheKey(
            conversationsRevision: conversationsRevision,
            archivedItemsRevision: archivedItemsRevision,
            serverArchivedCount: archivedServerCount,
            deleteTombstoneRevision: deleteTombstoneRevision,
            deletedTombstonesRevision: cacheManager.deletedTombstonesRevision
        )
        if let cached = _cachedBaseVisibility, cached.key == key {
            return (cached.visible, cached.archived)
        }
        // Snapshot deleted tombstones ONCE under a single lock instead of N lock acquisitions per render.
        let deletedIDs = cacheManager.deletedConversationIDsSnapshot()
        let pendingDeletes = pendingDeleteCascadeIDs
        let recentDeletes = recentlyDeletedIDs
        var visible: [ConversationItem] = []
        visible.reserveCapacity(conversations.count)
        var localArchived: [ConversationItem] = []
        for item in conversations {
            guard !item.isSubagent,
                  !pendingDeletes.contains(item.id),
                  recentDeletes[item.id] == nil,
                  !deletedIDs.contains(item.id) else {
                continue
            }
            if item.isArchived {
                if archivedServerCount == nil {
                    localArchived.append(item)
                }
            } else {
                visible.append(item)
            }
        }
        let archived: [ConversationItem]
        if archivedServerCount != nil {
            archived = archivedPageItems.filter { item in
                !item.isSubagent &&
                item.isArchived &&
                !pendingDeletes.contains(item.id) &&
                recentDeletes[item.id] == nil &&
                !deletedIDs.contains(item.id)
            }
        } else {
            archived = localArchived
        }
        _cachedBaseVisibility = (key, visible, archived)
        return (visible, archived)
    }

    /// 列表里实际可见的活跃会话（不含子代理、已归档与已删除/删除中的），不受搜索框与项目筛选影响。
    public var visibleConversations: [ConversationItem] {
        resolvedBaseVisibility().visible
    }

    /// 已归档的会话列表（当网关支持分页归档时按需分页加载；旧版网关或 Demo 模式兼容回落本地过滤）。
    public var archivedConversations: [ConversationItem] {
        resolvedBaseVisibility().archived
    }

    public var archivedCount: Int {
        if let serverCount = serverArchivedCount {
            return max(0, serverCount)
        }
        return archivedConversations.count
    }

    @MainActor
    func scheduleArchivedSearchReload() {
        archivedSearchDebounceTask?.cancel()
        archivedSearchDebounceTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 250_000_000)
            guard let self, !Task.isCancelled else { return }
            guard self.selectedWorkspaceFilter == .archived, self.serverArchivedCount != nil else { return }
            await self.loadArchivedConversationsPage(reset: true)
        }
    }

    @MainActor
    public func clearArchivedError() {
        archivedErrorMessage = nil
    }

    public func isArchivedSearchServerMatched(for query: String) -> Bool {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !q.isEmpty, serverArchivedCount != nil else { return false }
        return archivedCompletedQuery.caseInsensitiveCompare(q) == .orderedSame
    }

    @MainActor
    public func loadArchivedConversationsPage(reset: Bool = false, queryOverride: String? = nil) async {
        guard settings.isPaired, !settings.isDemoMode, let url = settings.serverURL else { return }
        // Legacy gateways (<= v1.3.2) do not support X-Exclude-Archived or /gateway/conversations/archived;
        // archived chats are already present locally in `conversations`, so never fire a doomed 404 request.
        guard serverArchivedCount != nil else {
            archivedErrorMessage = nil
            archivedHasMore = false
            isLoadingArchivedPage = false
            return
        }
        let query = (queryOverride ?? searchQuery).trimmingCharacters(in: .whitespacesAndNewlines)
        let sortOrder = settings.conversationListOrder
        let shouldReset = reset || query != archivedLoadedQuery || sortOrder != archivedLoadedSort
        if !shouldReset {
            guard !isLoadingArchivedPage, archivedHasMore else { return }
        }
        archivedFetchTask?.cancel()
        let startEpoch = GatewayRuntimeState.shared.epoch
        let offset = shouldReset ? 0 : archivedNextOffset
        isLoadingArchivedPage = true
        archivedErrorMessage = nil
        if shouldReset {
            archivedLoadedQuery = query
            archivedLoadedSort = sortOrder
            archivedNextOffset = 0
        }

        let task = Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let page = try await self.apiClient.fetchArchivedConversations(
                    limit: 50,
                    offset: offset,
                    query: query,
                    sortOrder: sortOrder,
                    baseURL: url
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let deletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
                let filteredNew = self.applyArchiveOverrides(page.items, fetchedAt: Date()).filter { item in
                    !item.isSubagent &&
                    item.isArchived &&
                    !self.pendingDeleteCascadeIDs.contains(item.id) &&
                    self.recentlyDeletedIDs[item.id] == nil &&
                    !deletedIDs.contains(item.id)
                }
                if shouldReset {
                    self.archivedPageItems = filteredNew
                } else {
                    var seen = Set(self.archivedPageItems.map(\.id))
                    var merged = self.archivedPageItems
                    for item in filteredNew where seen.insert(item.id).inserted {
                        merged.append(item)
                    }
                    self.archivedPageItems = merged
                }
                self.archivedTotalCount = page.total
                self.archivedHasMore = page.hasMore
                self.archivedNextOffset = page.nextOffset
                self.archivedCompletedQuery = query
                if query.isEmpty {
                    self.serverArchivedCount = page.total
                }
                self.isLoadingArchivedPage = false
            } catch let APIError.serverError(statusCode, _) where statusCode == 404 {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                // Legacy gateway without /gateway/conversations/archived: silently degrade to local archived list.
                self.serverArchivedCount = nil
                self.archivedPageItems = []
                self.archivedTotalCount = 0
                self.archivedHasMore = false
                self.archivedNextOffset = 0
                self.archivedLoadedQuery = ""
                self.archivedCompletedQuery = ""
                self.archivedErrorMessage = nil
                self.isLoadingArchivedPage = false
            } catch {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                self.archivedErrorMessage = error.localizedDescription
                self.isLoadingArchivedPage = false
            }
        }
        archivedFetchTask = task
        await task.value
    }

    @MainActor
    public func loadMoreArchivedIfNeeded(currentItemID: String) {
        guard selectedWorkspaceFilter == .archived,
              serverArchivedCount != nil,
              archivedHasMore,
              !isLoadingArchivedPage else { return }
        let items = archivedConversations
        guard let idx = items.firstIndex(where: { $0.id == currentItemID }) else { return }
        if idx >= max(0, items.count - 8) {
            Task { @MainActor [weak self] in
                await self?.loadArchivedConversationsPage(reset: false)
            }
        }
    }

    public var totalVisibleCount: Int {
        visibleConversations.count
    }

    /// 按当前选中的工作区/Chat/已归档过滤后的会话列表。
    public var workspaceFilteredConversations: [ConversationItem] {
        guard let filter = selectedWorkspaceFilter else { return visibleConversations }
        if filter.isArchived { return archivedConversations }
        return visibleConversations.filter { filter.matches($0) }
    }

    public var workspaceTotalCount: Int {
        workspaceFilteredConversations.count
    }

    /// 当开启工作区筛选时，其他工作区中被隐藏的待审批/等输入会话数量（方案 B 盲区兜底）。
    public var hiddenPendingApprovalCount: Int {
        guard let filter = selectedWorkspaceFilter else { return 0 }
        return visibleConversations.reduce(into: 0) { count, item in
            if item.status.needsAction && !filter.matches(item) {
                count += 1
            }
        }
    }

    /// 供筛选条下拉菜单使用的工作区列表，按当前会话排序设置排列各项目。
    public var availableWorkspaceFilters: [WorkspaceFilterOption] {
        var chatCount = 0
        var chatLatest: Date = .distantPast
        var workspaces: [String: (count: Int, latest: Date, isScheduled: Bool)] = [:]

        let order = settings.conversationListOrder
        func orderingDate(_ item: ConversationItem) -> Date {
            switch order {
            case .recentActivity: item.effectiveLastModified
            case .creationTime: item.createdAt ?? .distantPast
            }
        }

        for item in visibleConversations {
            let orderedAt = orderingDate(item)
            if item.isPureChat {
                chatCount += 1
                if orderedAt > chatLatest { chatLatest = orderedAt }
            } else {
                let name = item.workspaceName
                if var entry = workspaces[name] {
                    entry.count += 1
                    if orderedAt > entry.latest { entry.latest = orderedAt }
                    if item.isScheduledTask { entry.isScheduled = true }
                    workspaces[name] = entry
                } else {
                    workspaces[name] = (1, orderedAt, item.isScheduledTask)
                }
            }
        }

        var result: [WorkspaceFilterOption] = []
        if chatCount > 0 {
            result.append(WorkspaceFilterOption(filter: .chat, count: chatCount, latestModified: chatLatest))
        }
        let sortedProjects = workspaces
            .map { WorkspaceFilterOption(filter: .workspace($0.key), count: $0.value.count, latestModified: $0.value.latest, isScheduledTask: $0.value.isScheduled) }
            .sorted { a, b in
                if a.latestModified != b.latestModified {
                    return a.latestModified > b.latestModified
                }
                return a.filter.displayName.localizedCaseInsensitiveCompare(b.filter.displayName) == .orderedAscending
            }
        result.append(contentsOf: sortedProjects)
        let archCount = archivedCount
        if archCount > 0 {
            let latestArchived = archivedConversations.map(orderingDate).max() ?? .distantPast
            result.append(WorkspaceFilterOption(filter: .archived, count: archCount, latestModified: latestArchived))
        }
        return result
    }

    public func isScheduledWorkspaceFilter(_ filter: WorkspaceFilter) -> Bool {
        guard case .workspace(let name) = filter else { return false }
        return visibleConversations.contains { !$0.isPureChat && $0.workspaceName == name && $0.isScheduledTask }
    }

    // MARK: - 会话内容搜索（language_server SearchConversations）

    /// 内容命中，与会话条目配对，点击后直接进入该会话。
    public struct ContentSearchHit: Identifiable {
        public var id: String { item.id }
        public let result: ConversationSearchResult
        public let item: ConversationItem
    }

    public var contentHits: [ContentSearchHit] = []
    public var isSearchingContent: Bool = false
    @ObservationIgnored var contentSearchTask: Task<Void, Never>? = nil

    /// 输入停顿 350ms 后再查；少于 2 个字符不查（单字命中太泛）。由视图在 searchQuery 变化时调用。
    public func scheduleContentSearch() {
        contentSearchTask?.cancel()
        contentSearchTask = nil
        let query = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        // 当前 Antigravity 没有 SearchConversations 时只保留按标题过滤，不再发必然失败的请求
        guard GatewayCompatStore.shared.isAvailable(GatewayFeature.search),
              query.unicodeScalars.count >= 2, let baseURL = settings.serverURL else {
            if !contentHits.isEmpty { contentHits = [] }
            if isSearchingContent { isSearchingContent = false }
            return
        }
        // Defer `isSearchingContent = true` past the typing debounce so `.onChange(of: searchQuery)`
        // never mutates observed view state synchronously inside the same SwiftUI `.searchable` frame.
        contentSearchTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 350_000_000)
            guard !Task.isCancelled, let self else { return }
            if !self.isSearchingContent {
                self.isSearchingContent = true
            }
            do {
                let results = try await self.apiClient.searchConversations(query: query, baseURL: baseURL)
                guard !Task.isCancelled else { return }
                let byID = Dictionary(self.workspaceFilteredConversations.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
                let allByID = Dictionary(self.conversations.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
                self.contentHits = results.compactMap { r in
                    if let existing = byID[r.cascadeId] {
                        if r.isSideQuestion == true && (!existing.isSideQuestion || existing.branchParentId == nil) {
                            let parentId = r.parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines)
                            let parent = parentId.flatMap { allByID[$0] }
                            let enriched = ConversationItem(
                                id: existing.id,
                                title: existing.title,
                                status: existing.status,
                                stepCount: existing.stepCount,
                                workspaceName: existing.workspaceName,
                                projectID: existing.projectID,
                                workspaceURI: existing.workspaceURI,
                                createdAt: existing.createdAt,
                                lastModified: existing.lastModified,
                                isSubagent: existing.isSubagent,
                                isUnread: false,
                                draftProject: existing.draftProject,
                                parentConversationId: existing.parentConversationId,
                                nestingDepth: existing.nestingDepth,
                                isPinned: existing.isPinned,
                                hasRunningTasks: existing.hasRunningTasks,
                                hasRunningSubagents: existing.hasRunningSubagents,
                                hasSwarm: existing.hasSwarm,
                                swarmWorkingCount: existing.swarmWorkingCount,
                                swarmTotalMembers: existing.swarmTotalMembers,
                                currentBranch: existing.currentBranch,
                                pullRequest: existing.pullRequest,
                                isSideQuestion: true,
                                branchParentId: parentId?.isEmpty == false ? parentId : existing.branchParentId,
                                branchParentTitle: parent?.title ?? existing.branchParentTitle,
                                forkStepIndex: existing.forkStepIndex,
                                repoName: existing.repoName,
                                environmentKind: existing.environmentKind,
                                environmentName: existing.environmentName,
                                remoteControlHost: existing.remoteControlHost
                            )
                            return ContentSearchHit(result: r, item: enriched)
                        }
                        return ContentSearchHit(result: r, item: existing)
                    }
                    // Antigravity 2.35 parity: preserve /btw side-question hits even when not directly listed.
                    if r.isSideQuestion == true {
                        let parentId = r.parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines)
                        let parent = parentId.flatMap { allByID[$0] }
                        if let filter = self.selectedWorkspaceFilter {
                            if let parent, !filter.matches(parent) { return nil }
                        }
                        let synth = ConversationItem(
                            id: r.cascadeId,
                            title: r.title.isEmpty ? String(localized: "未命名会话") : r.title,
                            status: .idle,
                            stepCount: 0,
                            workspaceName: parent?.workspaceName ?? r.workspaceName ?? "Chat",
                            lastModified: nil,
                            isSideQuestion: true,
                            branchParentId: parentId?.isEmpty == false ? parentId : nil,
                            branchParentTitle: parent?.title,
                            remoteControlHost: parent?.remoteControlHost
                        )
                        return ContentSearchHit(result: r, item: synth)
                    }
                    return nil
                }
            } catch {
                guard !Task.isCancelled else { return }
                if !self.contentHits.isEmpty {
                    self.contentHits = []
                }
            }
            if self.isSearchingContent {
                self.isSearchingContent = false
            }
        }
    }

    public var isGroupedByWorkspace: Bool {
        let allowsGrouping = selectedWorkspaceFilter == nil || selectedWorkspaceFilter == .archived
        return allowsGrouping && settings.conversationGroupBy != .none
    }

    var canReorderConversations: Bool {
        settings.conversationListOrder == .creationTime &&
            selectedStatusFilter == .all &&
            (selectedWorkspaceFilter != nil || settings.conversationGroupBy == .project) &&
            selectedWorkspaceFilter != .archived && selectedWorkspaceFilter != .starred &&
            searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    func canReorderConversation(_ item: ConversationItem) -> Bool {
        (settings.conversationListOrder == .creationTime || item.isPinned) && canDragReorderConversations
    }

    var canDragReorderConversations: Bool {
        selectedStatusFilter == .all &&
            (selectedWorkspaceFilter != nil || settings.conversationGroupBy == .project) &&
            selectedWorkspaceFilter != .archived && selectedWorkspaceFilter != .starred &&
            searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var canDragReorderFolders: Bool {
        selectedStatusFilter == .all &&
            selectedWorkspaceFilter == nil &&
            settings.conversationGroupBy == .project &&
            searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    // Stored properties accessed by sibling extension files
    @ObservationIgnored var cachedManualOrder: [String: [String]]? = nil
    @ObservationIgnored var cachedManualOrderKey: String = ""
    @ObservationIgnored var _cachedFilteredConversations: (key: FilteredCacheKey, items: [ConversationItem])? = nil
    @ObservationIgnored var _cachedDerivedListSnapshot: (key: DerivedListSnapshotKey, snapshot: DerivedListSnapshot)? = nil
    var lastQuotaFetchTime: Date = .distantPast
    @ObservationIgnored var lastEmptyQuotaFetchTime: Date = .distantPast
    @ObservationIgnored var quotaStateApplySeq: UInt64 = 0
    var lastObservedAccountEmail: String? = nil
    let quotaRefreshInterval: TimeInterval = 300 // 5 minutes
    let quotaEmptyRetryInterval: TimeInterval = 10 // short retry cooldown after transient empty quota responses
    var lastTokenHistoryFetchTime: Date = .distantPast
    var lastTokenHistorySessionKey: String? = nil
    /// Short 15-second client cooldown aligned with gateway's 15s incremental ledger cache,
    /// so entering Token History renders cached numbers immediately and rolls smoothly to fresh data.
    let tokenHistoryRefreshInterval: TimeInterval = 15
    var isLazyRefreshingQuotas: Bool = false

}
