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

    @ObservationIgnored private var conversationsRevision: UInt64 = 0
    @ObservationIgnored private var archivedItemsRevision: UInt64 = 0
    @ObservationIgnored private var deleteTombstoneRevision: UInt64 = 0
    @ObservationIgnored private var folderStateRevision: UInt64 = 0
    @ObservationIgnored private var branchExpansionRevision: UInt64 = 0
    @ObservationIgnored private var manualOrderRevision: UInt64 = 0

    public var conversations: [ConversationItem] = [] {
        didSet { conversationsRevision &+= 1 }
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
    @ObservationIgnored private var archivedNextOffset: Int = 0
    @ObservationIgnored private var archivedLoadedQuery: String = ""
    @ObservationIgnored private var archivedLoadedSort: AppSettings.ConversationListOrder = .recentActivity
    @ObservationIgnored private var archivedFetchTask: Task<Void, Never>? = nil
    @ObservationIgnored private var archivedSearchDebounceTask: Task<Void, Never>? = nil
    @ObservationIgnored private var lastAuxPrefsSyncAt: Date = .distantPast
    private static let backgroundAuxSyncMinInterval: TimeInterval = 300.0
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
    @ObservationIgnored private var justSyncedDismissTask: Task<Void, Never>? = nil
    public var errorMessage: String? = nil
    /// Non-blocking calm notice shown when a refresh could not complete or Hub reports slow nodes
    /// while cached conversations are already on screen.
    public var syncWarningMessage: String? = nil
    public var syncWarningCanLaunchUpstream: Bool = false
    public var syncWarningLaunchTarget: String? = nil
    public var isLaunchingUpstreamFromSyncWarning: Bool = false
    public var syncWarningLaunchStatusText: String? = nil
    public var syncWarningLaunchError: String? = nil
    @ObservationIgnored private var syncWarningLaunchProbeTask: Task<Void, Never>? = nil
    @ObservationIgnored private var syncWarningLaunchTask: Task<Void, Never>? = nil

    @MainActor
    public func clearSyncWarning() {
        syncWarningLaunchProbeTask?.cancel()
        syncWarningLaunchProbeTask = nil
        syncWarningLaunchTask?.cancel()
        syncWarningLaunchTask = nil
        syncWarningMessage = nil
        syncWarningCanLaunchUpstream = false
        syncWarningLaunchTarget = nil
        isLaunchingUpstreamFromSyncWarning = false
        syncWarningLaunchStatusText = nil
        syncWarningLaunchError = nil
    }

    @MainActor
    private func resetSyncWarningLaunchOnly() {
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
    private func handleCachedSyncFailure(error: Error, startEpoch: UInt64) {
        self.syncWarningMessage = String(localized: "已显示缓存")
        guard settings.isPaired, !settings.isDemoMode else {
            resetSyncWarningLaunchOnly()
            return
        }
        let guide = ErrorDiagnostics.diagnose(message: error.localizedDescription, action: "fetchConversations")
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
                await self.fetchConversations(isBackgroundPoll: false)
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
                await self.fetchConversations(isBackgroundPoll: false)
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

    private func triggerJustSyncedPillIfNeeded(wasVisible: Bool) {
        guard wasVisible, !conversations.isEmpty else { return }
        justSyncedDismissTask?.cancel()
        showJustSyncedPill = true
        justSyncedDismissTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 550_000_000)
            guard !Task.isCancelled, let self else { return }
            self.showJustSyncedPill = false
        }
    }
    @ObservationIgnored private var conversationsListETag: String? = nil
    @ObservationIgnored private var conversationsFetchSeq: UInt64 = 0
    @ObservationIgnored private var lastAppliedFetchSeq: UInt64 = 0
    @ObservationIgnored private var lastNetworkFetchCommitAt: CFTimeInterval = 0
    
    public var quotaResponse: CockpitQuotaResponse? = nil
    public var tokenHistory: TokenHistoryResponse? = nil
    public var isLoadingTokenHistory: Bool = false
    public var globalBackgroundTasks: [GlobalBackgroundTaskItem] = []
    
    private let apiClient: APIClient
    private let settings: AppSettings
    private let cacheManager: CacheManager
    
    // Tombstones to prevent race conditions & data reflow from polling while deleting
    private var pendingDeleteCascadeIDs: Set<String> = [] {
        didSet { deleteTombstoneRevision &+= 1 }
    }
    private var recentlyDeletedIDs: [String: Date] = [:] {
        didSet { deleteTombstoneRevision &+= 1 }
    }
    private let tombstoneTTL: TimeInterval = 600.0 // 10 minutes
    // Optimistic archive overrides to prevent in-flight background polls from flipping archive state back mid-animation
    private var pendingArchiveStates: [String: (archived: Bool, token: UUID)] = [:]
    private var recentlyArchivedStates: [String: (archived: Bool, settledAt: Date)] = [:]
    private let archiveSettlementWindow: TimeInterval = 5.0
    private var archiveAutoExitTask: Task<Void, Never>? = nil
    // Optimistic pin overrides to prevent in-flight background polls from reverting local pin toggles before RPC settles
    private var pendingPinStates: [String: (pinned: Bool, expiresAt: Date)] = [:]
    // Optimistic mute overrides to prevent in-flight background polls from reverting local mute toggles before RPC settles
    private var pendingMuteStates: [String: (muted: Bool, token: UUID, expiresAt: Date)] = [:]
    
    private var pollTask: Task<Void, Never>? = nil
    /// Gateway push hints for list changes; polling is the fallback and a slow safety net.
    private let eventsClient = ConversationEventsClient()
    /// Heartbeat monitor backing the connection dot in the home quota bar.
    public var linkMonitor: ConversationEventsClient { eventsClient }
    /// While the event socket is up, pushed hints drive refreshes and polling only runs this slowly.
    private static let eventsSafetyPollSeconds = 60
    /// Cooldown window for background list reordering so concurrent running sessions don't swap rows rapidly.
    private static let reorderCooldownSeconds: TimeInterval = 8.0
    private var lastReorderUptime: TimeInterval = 0
    private var pendingReorderTask: Task<Void, Never>? = nil
    private var lastCompatRefresh: Date = .distantPast
    private var isRefreshingCompat: Bool = false
    private var accountSwitchCompatTask: Task<Void, Never>? = nil
    private var lastResumeTime: Date = .distantPast
    private var lastNotifiedRouteURL: String? = nil
    private struct OrderSyncField: OptionSet {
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
    private var isApplyingRemoteOrderPrefs: Bool = false
    private var lastRemoteOrderUpdatedAtMs: Int64 = 0
    private var conversationOrderRev: Int64 = 0
    private var dirtyOrderSyncFields: OrderSyncField = []
    private var inFlightOrderSyncFields: OrderSyncField = []
    private var pendingOrderSyncTask: Task<Void, Never>? = nil
    @ObservationIgnored private var activePrefetchTasksById: [String: Task<Void, Never>] = [:]
    @ObservationIgnored private var activePrefetchQueue: [(item: ConversationItem, sig: String)] = []
    @ObservationIgnored private var activePrefetchLastAt: [String: Date] = [:]
    @ObservationIgnored private var activePrefetchLastSig: [String: String] = [:]
    @ObservationIgnored private nonisolated(unsafe) var notificationObservers: [NSObjectProtocol] = []
    @ObservationIgnored private var pendingSummariesDelta: SummariesDeltaEvent? = nil
    @ObservationIgnored private nonisolated(unsafe) var deltaDisplayLink: CADisplayLink? = nil
    @ObservationIgnored private var lastDeltaCommitAt: CFTimeInterval = 0

    private final class DeltaDisplayLinkProxy: NSObject {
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
        deltaDisplayLink?.invalidate()
        for observer in notificationObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        notificationObservers.removeAll()
    }
    private static let activePrefetchTopN = 10
    private static let activePrefetchMaxConcurrency = 2
    private static let activePrefetchCooldownRunning: TimeInterval = 3.5
    private static let activePrefetchCooldownIdle: TimeInterval = 5.0

    private func normalizedCurrentRouteURL() -> String? {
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
    }

    @MainActor
    public func reapplyCurrentSortOrder() {
        guard !conversations.isEmpty else { return }
        let sorted = sortItems(conversations)
        markReorderedNow()
        updateConversationsWithAnimation(sorted)
        cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
    }
    
    private func purgeExpiredTombstones() {
        let now = Date()
        recentlyDeletedIDs = recentlyDeletedIDs.filter { now.timeIntervalSince($0.value) < tombstoneTTL }
        recentlyArchivedStates = recentlyArchivedStates.filter { now.timeIntervalSince($0.value.settledAt) < archiveSettlementWindow }
    }

    private func cancelArchiveAutoExit() {
        archiveAutoExitTask?.cancel()
        archiveAutoExitTask = nil
        if isAutoExitingArchive {
            isAutoExitingArchive = false
        }
    }

    private func applyArchiveOverrides(_ items: [ConversationItem], fetchedAt: Date) -> [ConversationItem] {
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
    
    private struct BaseVisibilityCacheKey: Equatable {
        let conversationsRevision: UInt64
        let archivedItemsRevision: UInt64
        let serverArchivedCount: Int?
        let deleteTombstoneRevision: UInt64
        let deletedTombstonesRevision: UInt64
    }

    @ObservationIgnored private var _cachedBaseVisibility: (key: BaseVisibilityCacheKey, visible: [ConversationItem], archived: [ConversationItem])? = nil

    private func resolvedBaseVisibility() -> (visible: [ConversationItem], archived: [ConversationItem]) {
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
    private func scheduleArchivedSearchReload() {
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
    @ObservationIgnored private var contentSearchTask: Task<Void, Never>? = nil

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
                                isUnread: existing.isUnread,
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
                                forkStepIndex: existing.forkStepIndex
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
                            branchParentTitle: parent?.title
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

    private func reorderablePeers(of item: ConversationItem) -> [ConversationItem] {
        Self.groupConversationsWithBranches(visibleConversations).map(\.root).filter {
            !$0.isDraft && $0.manualFolderID == item.manualFolderID && $0.isPinned == item.isPinned
        }
    }

    public func reorderablePeerCount(for item: ConversationItem) -> Int {
        guard !item.isDraft else { return 0 }
        return reorderablePeers(of: item).count
    }

    private var profileStorageSuffix: String {
        let profile = GatewayRuntimeState.shared.activeProfileId ?? settings.deviceID ?? "legacy"
        return settings.isDemoMode ? "demo" : profile
    }

    private var manualOrderStorageKey: String {
        "antigravity.conversation_manual_order." + profileStorageSuffix
    }

    private var collapsedFoldersStorageKey: String {
        "antigravity.collapsed_workspace_folders." + profileStorageSuffix
    }

    private var expandedFoldersStorageKey: String {
        "antigravity.expanded_workspace_folders." + profileStorageSuffix
    }

    private var nonProjectCollapsedFoldersStorageKey: String {
        "antigravity.non_project_collapsed_groups." + profileStorageSuffix
    }

    private var nonProjectExpandedFoldersStorageKey: String {
        "antigravity.non_project_expanded_groups." + profileStorageSuffix
    }

    private var pinnedFoldersStorageKey: String {
        "antigravity.pinned_workspace_folders." + profileStorageSuffix
    }

    private var customFolderOrderStorageKey: String {
        "antigravity.workspace_folder_order." + profileStorageSuffix
    }

    private var folderOrderAnchoredStorageKey: String {
        "antigravity.workspace_folder_anchored." + profileStorageSuffix
    }

    private var pinnedConversationOrderStorageKey: String {
        "antigravity.pinned_conversation_order." + profileStorageSuffix
    }

    private var expandedOverflowFoldersStorageKey: String {
        "antigravity.expanded_overflow_folders." + profileStorageSuffix
    }

    @ObservationIgnored private var cachedManualOrder: [String: [String]]? = nil
    @ObservationIgnored private var cachedManualOrderKey: String = ""

    private var manualOrder: [String: [String]] {
        let key = manualOrderStorageKey
        if let cached = cachedManualOrder, cachedManualOrderKey == key {
            return cached
        }
        let loaded = UserDefaults.standard.dictionary(forKey: key) as? [String: [String]] ?? [:]
        cachedManualOrder = loaded
        cachedManualOrderKey = key
        return loaded
    }

    private func saveManualOrder(_ ranks: [String: [String]]) {
        let key = manualOrderStorageKey
        cachedManualOrder = ranks
        cachedManualOrderKey = key
        manualOrderRevision &+= 1
        UserDefaults.standard.set(ranks, forKey: key)
    }

    private func loadWorkspaceFolderPreferences() {
        let defaults = UserDefaults.standard
        let orderKey = manualOrderStorageKey
        cachedManualOrder = defaults.dictionary(forKey: orderKey) as? [String: [String]] ?? [:]
        cachedManualOrderKey = orderKey
        manualOrderRevision &+= 1
        expandedFolderIDs = Set(defaults.stringArray(forKey: expandedFoldersStorageKey) ?? [])
        collapsedFolderIDs = Set(defaults.stringArray(forKey: collapsedFoldersStorageKey) ?? [])
        nonProjectExpandedFolderIDs = Set(defaults.stringArray(forKey: nonProjectExpandedFoldersStorageKey) ?? [])
        nonProjectCollapsedFolderIDs = Set(defaults.stringArray(forKey: nonProjectCollapsedFoldersStorageKey) ?? [])
        pinnedFolderIDs = Set(defaults.stringArray(forKey: pinnedFoldersStorageKey) ?? [])
        customFolderOrder = defaults.stringArray(forKey: customFolderOrderStorageKey) ?? []
        pinnedConversationOrder = defaults.stringArray(forKey: pinnedConversationOrderStorageKey) ?? []
        folderOrderAnchored = defaults.bool(forKey: folderOrderAnchoredStorageKey)
        lastRemoteOrderUpdatedAtMs = 0
        conversationOrderRev = 0
        dirtyOrderSyncFields = []
        inFlightOrderSyncFields = []
        searchCollapsedFolderIDs.removeAll()
        expandedOverflowFolderIDs = Set(defaults.stringArray(forKey: expandedOverflowFoldersStorageKey) ?? [])
    }

    private func saveExpandedOverflowFolders() {
        UserDefaults.standard.set(Array(expandedOverflowFolderIDs).sorted(), forKey: expandedOverflowFoldersStorageKey)
    }

    private func saveCollapsedFolders(syncRemote: Bool = true) {
        UserDefaults.standard.set(Array(expandedFolderIDs).sorted(), forKey: expandedFoldersStorageKey)
        UserDefaults.standard.set(Array(collapsedFolderIDs).sorted(), forKey: collapsedFoldersStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.folderCollapse])
        }
    }

    private func saveNonProjectCollapsedFolders() {
        UserDefaults.standard.set(Array(nonProjectExpandedFolderIDs).sorted(), forKey: nonProjectExpandedFoldersStorageKey)
        UserDefaults.standard.set(Array(nonProjectCollapsedFolderIDs).sorted(), forKey: nonProjectCollapsedFoldersStorageKey)
    }

    private static func isNonProjectGroupID(_ folderID: String) -> Bool {
        folderID.hasPrefix("status:") || folderID.hasPrefix("env:") || folderID.hasPrefix("repo:")
    }

    private func orderedPinnedFolderIDs() -> [String] {
        let rankByID = Dictionary(
            customFolderOrder.enumerated().map { ($0.element, $0.offset) },
            uniquingKeysWith: { first, _ in first }
        )
        return Array(pinnedFolderIDs).sorted { a, b in
            let ra = rankByID[a] ?? -1
            let rb = rankByID[b] ?? -1
            if ra != rb { return ra < rb }
            return a < b
        }
    }

    private func savePinnedFolders(syncRemote: Bool = true) {
        UserDefaults.standard.set(orderedPinnedFolderIDs(), forKey: pinnedFoldersStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.pinnedFolderIds])
        }
    }

    private func savePinnedConversationOrder(syncRemote: Bool = true) {
        UserDefaults.standard.set(pinnedConversationOrder, forKey: pinnedConversationOrderStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.pinnedConversationOrder])
        }
    }

    private func saveCustomFolderOrder(syncRemote: Bool = true) {
        UserDefaults.standard.set(customFolderOrder, forKey: customFolderOrderStorageKey)
        UserDefaults.standard.set(folderOrderAnchored, forKey: folderOrderAnchoredStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.customFolderOrder, .folderOrderAnchored])
        }
    }

    public func handleLocalOrderModeChanged() {
        guard !isApplyingRemoteOrderPrefs else { return }
        schedulePushConversationOrderPrefsToGateway(fields: [.orderMode])
    }

    private func buildOrderSyncPatch(
        for fields: OrderSyncField,
        ifUnsetOnly: Bool,
        baseRev: Int64?
    ) -> APIClient.ConversationOrderSyncPatch {
        var patch = APIClient.ConversationOrderSyncPatch(
            baseRev: (!ifUnsetOnly && (baseRev ?? 0) > 0) ? baseRev : nil,
            ifUnsetOnly: ifUnsetOnly ? true : nil
        )
        if fields.contains(.orderMode) {
            patch.orderMode = settings.conversationListOrder == .creationTime ? "creation" : "activity"
        }
        if fields.contains(.folderOrderAnchored) {
            patch.folderOrderAnchored = folderOrderAnchored
        }
        if fields.contains(.pinnedFolderIds) {
            patch.pinnedFolderIds = orderedPinnedFolderIDs()
        }
        if fields.contains(.folderCollapse) {
            patch.expandedFolderIds = Array(expandedFolderIDs).sorted()
            patch.collapsedFolderIds = Array(collapsedFolderIDs).sorted()
        }
        if fields.contains(.customFolderOrder) {
            patch.customFolderOrder = customFolderOrder
        }
        if fields.contains(.customConversationOrder) {
            var convoRanks = manualOrder
            convoRanks.removeValue(forKey: "__flat__")
            patch.customConversationOrder = convoRanks
        }
        if fields.contains(.pinnedConversationOrder) {
            patch.pinnedConversationOrder = pinnedConversationOrder
        }
        return patch
    }

    private func schedulePushConversationOrderPrefsToGateway(fields: OrderSyncField, ifUnsetOnly: Bool = false) {
        guard !isApplyingRemoteOrderPrefs, !settings.isDemoMode, settings.isPaired, let baseURL = settings.serverURL else {
            return
        }
        dirtyOrderSyncFields.formUnion(fields)
        pendingOrderSyncTask?.cancel()
        let startEpoch = GatewayRuntimeState.shared.epoch
        pendingOrderSyncTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 120_000_000)
            guard !Task.isCancelled, let self, GatewayRuntimeState.shared.epoch == startEpoch else { return }
            let fieldsToSend = self.dirtyOrderSyncFields
            guard !fieldsToSend.isEmpty else { return }
            self.dirtyOrderSyncFields = []
            self.inFlightOrderSyncFields.formUnion(fieldsToSend)
            defer {
                self.inFlightOrderSyncFields.subtract(fieldsToSend)
            }

            let currentBaseRev: Int64? = (!ifUnsetOnly && self.conversationOrderRev > 0) ? self.conversationOrderRev : nil
            let patch = self.buildOrderSyncPatch(for: fieldsToSend, ifUnsetOnly: ifUnsetOnly, baseRev: currentBaseRev)
            do {
                let resp = try await self.apiClient.updateConversationOrderPrefs(patch, baseURL: baseURL)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if let rev = resp.rev, rev > self.conversationOrderRev {
                    self.conversationOrderRev = rev
                }
                if let ts = resp.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                    self.lastRemoteOrderUpdatedAtMs = ts
                }
                // Reconcile against returned server snapshot when seeding with ifUnsetOnly
                // so losing a first-seed race converges immediately instead of dropping server state.
                if ifUnsetOnly {
                    self.applyRemoteConversationOrderPrefs(resp, excluding: self.dirtyOrderSyncFields)
                }
            } catch let APIError.serverError(statusCode, _) where statusCode == 409 && !ifUnsetOnly {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                guard !Task.isCancelled else {
                    self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                    return
                }
                guard let latest = try? await self.apiClient.fetchConversationOrderPrefs(baseURL: baseURL),
                      !Task.isCancelled,
                      GatewayRuntimeState.shared.epoch == startEpoch else {
                    if GatewayRuntimeState.shared.epoch == startEpoch {
                        self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                    }
                    return
                }
                if let rev = latest.rev, rev > self.conversationOrderRev {
                    self.conversationOrderRev = rev
                }
                if let ts = latest.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                    self.lastRemoteOrderUpdatedAtMs = ts
                }
                let combinedDirty = fieldsToSend.union(self.dirtyOrderSyncFields)
                self.applyRemoteConversationOrderPrefs(latest, excluding: combinedDirty)
                self.dirtyOrderSyncFields = []
                self.inFlightOrderSyncFields.formUnion(combinedDirty)
                defer {
                    self.inFlightOrderSyncFields.subtract(combinedDirty)
                }

                let retryBaseRev: Int64? = self.conversationOrderRev > 0 ? self.conversationOrderRev : nil
                let retryPatch = self.buildOrderSyncPatch(for: combinedDirty, ifUnsetOnly: false, baseRev: retryBaseRev)
                do {
                    let retryResp = try await self.apiClient.updateConversationOrderPrefs(retryPatch, baseURL: baseURL)
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    if let rev = retryResp.rev, rev > self.conversationOrderRev {
                        self.conversationOrderRev = rev
                    }
                    if let ts = retryResp.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                        self.lastRemoteOrderUpdatedAtMs = ts
                    }
                } catch {
                    if GatewayRuntimeState.shared.epoch == startEpoch {
                        self.dirtyOrderSyncFields.formUnion(combinedDirty)
                    }
                }
            } catch {
                // Preserve dirty fields across cancellation or transient errors so subsequent edits/reconnects flush them.
                if GatewayRuntimeState.shared.epoch == startEpoch {
                    self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                }
            }
        }
    }

    @MainActor
    public func syncConversationOrderPrefsFromGateway(baseURL: URL) async {
        guard !settings.isDemoMode, settings.isPaired else { return }
        await settings.syncUIPreferencesFromGateway(baseURL: baseURL)
        let startEpoch = GatewayRuntimeState.shared.epoch
        guard let remote = try? await apiClient.fetchConversationOrderPrefs(baseURL: baseURL),
              GatewayRuntimeState.shared.epoch == startEpoch else {
            return
        }
        let remoteRev = remote.rev ?? 0
        let remoteUpdated = remote.updatedAtMs ?? 0
        if remoteRev == 0 && remoteUpdated == 0 {
            // Gateway has never persisted unified order yet; if iOS has custom preferences, seed gateway once
            let localRanks = manualOrder.filter { $0.key != "__flat__" && !$0.value.isEmpty }
            if settings.conversationListOrder == .creationTime || folderOrderAnchored || !pinnedFolderIDs.isEmpty || !customFolderOrder.isEmpty || !pinnedConversationOrder.isEmpty || !localRanks.isEmpty {
                schedulePushConversationOrderPrefsToGateway(fields: .all, ifUnsetOnly: true)
            }
            return
        }
        let revAdvanced = remoteRev > 0 && remoteRev > conversationOrderRev
        let tsAdvanced = remoteUpdated > lastRemoteOrderUpdatedAtMs
        guard revAdvanced || tsAdvanced else { return }
        if remoteRev > conversationOrderRev {
            conversationOrderRev = remoteRev
        }
        if remoteUpdated > lastRemoteOrderUpdatedAtMs {
            lastRemoteOrderUpdatedAtMs = remoteUpdated
        }
        applyRemoteConversationOrderPrefs(remote, excluding: dirtyOrderSyncFields.union(inFlightOrderSyncFields))
    }

    @MainActor
    private func applyRemoteConversationOrderPrefs(
        _ remote: APIClient.ConversationOrderSyncStatus,
        excluding: OrderSyncField = []
    ) {
        isApplyingRemoteOrderPrefs = true
        defer { isApplyingRemoteOrderPrefs = false }

        var anyChanged = false
        if !excluding.contains(.orderMode) {
            let targetOrder: AppSettings.ConversationListOrder = (remote.orderMode.lowercased() == "creation") ? .creationTime : .recentActivity
            if settings.conversationListOrder != targetOrder {
                settings.conversationListOrder = targetOrder
                anyChanged = true
            }
        }
        if !excluding.contains(.pinnedFolderIds) {
            let remotePinned = Set(remote.pinnedFolderIds ?? [])
            if pinnedFolderIDs != remotePinned {
                pinnedFolderIDs = remotePinned
                savePinnedFolders(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.folderCollapse),
           remote.expandedFolderIds != nil || remote.collapsedFolderIds != nil {
            let remoteExpanded = Set(remote.expandedFolderIds ?? [])
            let remoteCollapsed = Set(remote.collapsedFolderIds ?? [])
            if expandedFolderIDs != remoteExpanded || collapsedFolderIDs != remoteCollapsed {
                expandedFolderIDs = remoteExpanded
                collapsedFolderIDs = remoteCollapsed
                saveCollapsedFolders(syncRemote: false)
                anyChanged = true
            }
        }
        let applyFolderOrder = !excluding.contains(.customFolderOrder)
        let applyFolderAnchored = !excluding.contains(.folderOrderAnchored)
        if applyFolderOrder || applyFolderAnchored {
            let remoteFolders = applyFolderOrder ? (remote.customFolderOrder ?? []) : customFolderOrder
            let remoteAnchored = applyFolderAnchored ? (remote.folderOrderAnchored ?? false) : folderOrderAnchored
            if customFolderOrder != remoteFolders || folderOrderAnchored != remoteAnchored {
                customFolderOrder = remoteFolders
                folderOrderAnchored = remoteAnchored
                saveCustomFolderOrder(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.pinnedConversationOrder) {
            let remotePinnedConvos = remote.pinnedConversationOrder ?? []
            if pinnedConversationOrder != remotePinnedConvos {
                pinnedConversationOrder = remotePinnedConvos
                savePinnedConversationOrder(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.customConversationOrder) {
            let remoteConvoRanks = remote.customConversationOrder ?? [:]
            if manualOrder != remoteConvoRanks {
                saveManualOrder(remoteConvoRanks)
                anyChanged = true
            }
        }
        if anyChanged && !conversations.isEmpty {
            markReorderedNow()
            withAnimation(.snappy) {
                conversations = sortItems(conversations)
            }
        }
    }

    public func canMoveConversation(_ item: ConversationItem, down: Bool) -> Bool {
        guard canReorderConversations, !item.isDraft else { return false }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return false }
        return peers.indices.contains(index + (down ? 1 : -1))
    }

    public func canMoveConversationToTop(_ item: ConversationItem) -> Bool {
        guard canReorderConversations, !item.isDraft else { return false }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return false }
        return index > 0
    }

    func moveConversation(_ item: ConversationItem, down: Bool) {
        guard canReorderConversations else { return }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return }
        let neighbor = index + (down ? 1 : -1)
        guard peers.indices.contains(neighbor) else { return }
        moveConversation(item.id, relativeTo: peers[neighbor], after: down, gatewayEpoch: GatewayRuntimeState.shared.epoch)
    }

    public func moveConversationToTop(_ item: ConversationItem) {
        guard canReorderConversations, !item.isDraft else { return }
        let peers = reorderablePeers(of: item)
        guard let first = peers.first, first.id != item.id else { return }
        moveConversation(item.id, relativeTo: first, after: false, gatewayEpoch: GatewayRuntimeState.shared.epoch)
    }

    public func hasCustomConversationOrder(forFolderID folderID: String, sample: ConversationItem?) -> Bool {
        ConversationManualOrder.hasSavedOrder(for: folderID, sample: sample, in: manualOrder)
    }

    public func resetManualOrder(forFolderID folderID: String) {
        var ranks = manualOrder
        ConversationManualOrder.removingOrder(for: folderID, items: conversations, from: &ranks)
        ranks.removeValue(forKey: "__flat__")
        saveManualOrder(ranks)
        schedulePushConversationOrderPrefsToGateway(fields: [.customConversationOrder])
        withAnimation(.snappy) { refreshConversationOrder() }
    }

    @discardableResult
    func moveConversation(_ sourceID: String, relativeTo target: ConversationItem, after: Bool, gatewayEpoch: UInt64, animated: Bool = true) -> Bool {
        guard canDragReorderConversations, GatewayRuntimeState.shared.epoch == gatewayEpoch, sourceID != target.id else { return false }
        let original = reorderablePeers(of: target).map(\.id)
        guard let from = original.firstIndex(of: sourceID), let anchor = original.firstIndex(of: target.id) else { return false }
        var order = original
        order.move(fromOffsets: IndexSet(integer: from), toOffset: anchor + (after ? 1 : 0))
        guard order != original else { return false }

        var changedFields: OrderSyncField = []
        if target.isPinned {
            pinnedConversationOrder = ConversationManualOrder.merging(order, into: pinnedConversationOrder)
            savePinnedConversationOrder(syncRemote: false)
            changedFields.insert(.pinnedConversationOrder)
        } else {
            var ranks = manualOrder
            ranks[target.manualFolderID] = ConversationManualOrder.merging(
                order, into: ConversationManualOrder.savedOrder(for: target, in: ranks)
            )
            saveManualOrder(ranks)
            changedFields.insert(.customConversationOrder)
        }
        if settings.conversationListOrder != .creationTime {
            settings.conversationListOrder = .creationTime
            changedFields.insert(.orderMode)
        } else if animated {
            withAnimation(.snappy) { refreshConversationOrder() }
        } else {
            refreshConversationOrder()
        }
        schedulePushConversationOrderPrefsToGateway(fields: changedFields)
        return true
    }

    private func sortItems(_ items: [ConversationItem]) -> [ConversationItem] {
        let order = settings.conversationListOrder
        return Self.sortItems(
            items,
            order: order,
            manualRanks: order == .creationTime ? manualOrder : [:],
            pinnedOrder: pinnedConversationOrder
        )
    }

    public static func sortItems(
        _ items: [ConversationItem],
        sortOrder: AppSettings.ConversationSortOrder
    ) -> [ConversationItem] {
        sortItems(items, order: sortOrder == .created ? .creationTime : .recentActivity, manualRanks: [:], pinnedOrder: [])
    }

    private static func isActivelyWorking(_ item: ConversationItem) -> Bool {
        !item.status.needsAction && !item.status.isError && item.isWorking
    }

    private static func groupForSorting(_ items: [ConversationItem]) -> [BranchGroup] {
        guard !items.isEmpty else { return [] }
        var byId: [String: ConversationItem] = [:]
        byId.reserveCapacity(items.count)
        var uniqueItems: [ConversationItem] = []
        uniqueItems.reserveCapacity(items.count)
        for item in items where !item.id.isEmpty {
            if byId[item.id] == nil {
                byId[item.id] = item
                uniqueItems.append(item)
            }
        }
        guard !uniqueItems.isEmpty else { return [] }

        var branchesByRoot: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []
        roots.reserveCapacity(uniqueItems.count)

        func resolveSortingRootId(for item: ConversationItem) -> String? {
            guard item.isSideQuestion else { return nil }
            var currentParentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            var highestVisibleAncestor: String? = nil
            var visited: Set<String> = [item.id]
            while let pid = currentParentId, !pid.isEmpty, visited.insert(pid).inserted {
                guard let parent = byId[pid] else { break }
                // Do not attach a non-archived side branch onto an archived parent during global sort.
                if !item.isArchived && parent.isArchived { break }
                highestVisibleAncestor = parent.id
                if !parent.isSideQuestion {
                    break
                }
                currentParentId = parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            return highestVisibleAncestor
        }

        for item in uniqueItems {
            if let rootId = resolveSortingRootId(for: item) {
                branchesByRoot[rootId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }

        var groups = roots.map { root in
            BranchGroup(root: root, branches: branchesByRoot[root.id] ?? [])
        }
        var emitted = Set<String>()
        emitted.reserveCapacity(uniqueItems.count)
        for group in groups {
            emitted.insert(group.root.id)
            for b in group.branches { emitted.insert(b.id) }
        }
        if emitted.count < uniqueItems.count {
            for item in uniqueItems where emitted.insert(item.id).inserted {
                groups.append(BranchGroup(root: item, branches: []))
            }
        }
        return groups
    }

    public static func sortItems(
        _ items: [ConversationItem],
        order: AppSettings.ConversationListOrder = .recentActivity,
        manualRanks: [String: [String]] = [:],
        pinnedOrder: [String] = []
    ) -> [ConversationItem] {
        guard items.count > 1 else { return items }
        let groups = groupForSorting(items)
        let pinnedRank = Dictionary(pinnedOrder.enumerated().map { ($0.element, $0.offset) }, uniquingKeysWith: { first, _ in first })
        let isCreation = order != .recentActivity

        struct SortableGroup {
            let root: ConversationItem
            let branches: [ConversationItem]
            let hasAction: Bool
            let isWorking: Bool
            let latestActivityAt: Date
        }

        let sortableGroups: [SortableGroup] = groups.map { group in
            let sortedBranches: [ConversationItem]
            if group.branches.count > 1 {
                sortedBranches = group.branches.sorted { a, b in
                    if isCreation {
                        let aCreated = a.serverCreatedAt
                        let bCreated = b.serverCreatedAt
                        if aCreated != bCreated { return aCreated > bCreated }
                        let aMod = a.serverLastModified
                        let bMod = b.serverLastModified
                        return aMod == bMod ? a.id < b.id : aMod > bMod
                    }
                    if a.status.needsAction != b.status.needsAction { return a.status.needsAction }
                    let aWorking = isActivelyWorking(a)
                    let bWorking = isActivelyWorking(b)
                    if aWorking != bWorking { return aWorking }
                    let aMod = a.serverLastModified
                    let bMod = b.serverLastModified
                    return aMod == bMod ? a.id < b.id : aMod > bMod
                }
            } else {
                sortedBranches = group.branches
            }

            let hasAction = group.root.status.needsAction || sortedBranches.contains(where: { $0.status.needsAction })
            let isWorking = isActivelyWorking(group.root) || sortedBranches.contains(where: { isActivelyWorking($0) })
            let latestActivityAt = sortedBranches.reduce(group.root.serverLastModified) { max($0, $1.serverLastModified) }
            return SortableGroup(
                root: group.root,
                branches: sortedBranches,
                hasAction: hasAction,
                isWorking: isWorking,
                latestActivityAt: latestActivityAt
            )
        }

        let orderedGroups: [SortableGroup]
        if isCreation {
            let base = sortableGroups.sorted { a, b in
                if a.root.isPinned != b.root.isPinned { return a.root.isPinned }
                if a.root.isPinned && b.root.isPinned && !pinnedRank.isEmpty {
                    let ra = pinnedRank[a.root.id] ?? -1
                    let rb = pinnedRank[b.root.id] ?? -1
                    if ra != rb { return ra < rb }
                }
                if a.root.isDraft != b.root.isDraft { return a.root.isDraft }
                let aCreated = a.root.serverCreatedAt
                let bCreated = b.root.serverCreatedAt
                return aCreated == bCreated ? a.root.id < b.root.id : aCreated > bCreated
            }
            if !manualRanks.isEmpty {
                let byRootId = Dictionary(base.map { ($0.root.id, $0) }, uniquingKeysWith: { first, _ in first })
                let orderedRoots = ConversationManualOrder.applying(manualRanks, to: base.map(\.root))
                orderedGroups = orderedRoots.compactMap { byRootId[$0.id] }
            } else {
                orderedGroups = base
            }
        } else {
            orderedGroups = sortableGroups.sorted { a, b in
                if a.root.isPinned != b.root.isPinned { return a.root.isPinned }
                if a.root.isPinned && b.root.isPinned && !pinnedRank.isEmpty {
                    let ra = pinnedRank[a.root.id] ?? -1
                    let rb = pinnedRank[b.root.id] ?? -1
                    if ra != rb { return ra < rb }
                }
                if a.hasAction != b.hasAction { return a.hasAction }
                if a.isWorking != b.isWorking { return a.isWorking }
                if a.root.isDraft != b.root.isDraft { return a.root.isDraft }
                return a.latestActivityAt == b.latestActivityAt ? a.root.id < b.root.id : a.latestActivityAt > b.latestActivityAt
            }
        }

        var result: [ConversationItem] = []
        result.reserveCapacity(items.count)
        for group in orderedGroups {
            result.append(group.root)
            result.append(contentsOf: group.branches)
        }
        return result
    }

    /// 将旁路快问分支稳定挂载到其父会话正下方（保持父子视觉层级与树状缩进），
    /// 若父会话不在当前筛选集合内，分支会话仍作为独立行保留（不丢失）。
    public static func arrangeBranchTree(_ items: [ConversationItem]) -> [ConversationItem] {
        let allIDs = Set(items.map(\.id))
        var childrenByParent: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []

        for item in items {
            if item.isSideQuestion,
               let parentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines),
               !parentId.isEmpty,
               parentId != item.id,
               allIDs.contains(parentId) {
                childrenByParent[parentId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }
        guard !childrenByParent.isEmpty else { return items }

        var result: [ConversationItem] = []
        result.reserveCapacity(items.count)
        var emitted = Set<String>()

        func appendWithChildren(_ node: ConversationItem) {
            guard emitted.insert(node.id).inserted else { return }
            result.append(node)
            if let children = childrenByParent[node.id] {
                for child in children {
                    appendWithChildren(child)
                }
            }
        }

        for root in roots {
            appendWithChildren(root)
        }
        // 防御性兜底：极端环引用情况下不丢失任何会话
        if result.count < items.count {
            for item in items where !emitted.contains(item.id) {
                result.append(item)
            }
        }
        return result
    }

    public struct BranchGroup: Sendable {
        public let root: ConversationItem
        public let branches: [ConversationItem]
    }

    /// 将有序会话列表归组为顶层节点及其拍平后的附属旁路列表（支持多层旁路拍平，避免套娃折叠）。
    public static func groupConversationsWithBranches(_ items: [ConversationItem]) -> [BranchGroup] {
        guard !items.isEmpty else { return [] }
        let byId = Dictionary(items.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var branchesByRoot: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []
        roots.reserveCapacity(items.count)

        func resolveVisibleRootId(for item: ConversationItem) -> String? {
            guard item.isSideQuestion else { return nil }
            var currentParentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            var highestVisibleAncestor: String? = nil
            var visited: Set<String> = [item.id]
            while let pid = currentParentId, !pid.isEmpty, visited.insert(pid).inserted {
                guard let parent = byId[pid] else { break }
                highestVisibleAncestor = parent.id
                if !parent.isSideQuestion {
                    break
                }
                currentParentId = parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            return highestVisibleAncestor
        }

        for item in items {
            if let rootId = resolveVisibleRootId(for: item) {
                branchesByRoot[rootId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }

        var groups = roots.map { root in
            BranchGroup(root: root, branches: branchesByRoot[root.id] ?? [])
        }
        // 防御性兜底：极端环引用情况下不丢失任何会话
        var emitted = Set<String>()
        emitted.reserveCapacity(items.count)
        for group in groups {
            emitted.insert(group.root.id)
            for b in group.branches { emitted.insert(b.id) }
        }
        if emitted.count < items.count {
            for item in items where emitted.insert(item.id).inserted {
                groups.append(BranchGroup(root: item, branches: []))
            }
        }
        return groups
    }

    public func isBranchGroupExpanded(parentId: String, hasAction: Bool) -> Bool {
        let isSearchingOrFiltered = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        if isSearchingOrFiltered {
            return !searchCollapsedBranchParentIDs.contains(parentId)
        }
        if hasAction {
            return !manuallyCollapsedActionBranchParentIDs.contains(parentId)
        }
        return expandedBranchParentIDs.contains(parentId)
    }

    public func toggleBranchGroup(parentId: String, hasAction: Bool) {
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        if isSearching {
            if searchCollapsedBranchParentIDs.contains(parentId) {
                searchCollapsedBranchParentIDs.remove(parentId)
            } else {
                searchCollapsedBranchParentIDs.insert(parentId)
            }
            return
        }
        let currentlyExpanded = isBranchGroupExpanded(parentId: parentId, hasAction: hasAction)
        if currentlyExpanded {
            expandedBranchParentIDs.remove(parentId)
            if hasAction {
                manuallyCollapsedActionBranchParentIDs.insert(parentId)
            }
        } else {
            manuallyCollapsedActionBranchParentIDs.remove(parentId)
            expandedBranchParentIDs.insert(parentId)
        }
    }

    public func resetBranchExpansionState() {
        expandedBranchParentIDs.removeAll()
        searchCollapsedBranchParentIDs.removeAll()
        manuallyCollapsedActionBranchParentIDs.removeAll()
        searchCollapsedFolderIDs.removeAll()
    }

    // MARK: - 工作区折叠文件夹分组 (对齐桌面 Web 工作台)

    private static let folderPreviewLimit = 5
    private static let folderOverflowThreshold = 6

    public struct WorkspaceSection: Identifiable, Sendable {
        public let id: String
        public let title: String
        public let subtitle: String?
        public let workspaceName: String
        public let workspaceURI: String?
        public let projectID: String?
        public let groupBy: AppSettings.ConversationGroupBy
        public let iconName: String
        public let isPureChat: Bool
        public let isScheduledTask: Bool
        public let isPinned: Bool
        public let isCollapsed: Bool
        public let groups: [BranchGroup]
        public let visibleGroups: [BranchGroup]
        public let hiddenGroups: [BranchGroup]
        public let isOverflowExpanded: Bool
        public let hasCustomOrder: Bool

        public var supportsProjectActions: Bool {
            groupBy == .project
        }

        public var totalConversationCount: Int {
            groups.count
        }

        public var hiddenOverflowCount: Int {
            hiddenGroups.count
        }
    }

    public func isFolderCollapsed(_ folderID: String) -> Bool {
        if isFolderReorderCollapseActive {
            return true
        }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            return searchCollapsedFolderIDs.contains(folderID)
        }
        if Self.isNonProjectGroupID(folderID) {
            if nonProjectCollapsedFolderIDs.contains(folderID) {
                return true
            }
            if nonProjectExpandedFolderIDs.contains(folderID) {
                return false
            }
            // Status and environment modes only have a small fixed set of buckets; default them open
            // unless explicitly collapsed locally. Repo folders default collapsed.
            if folderID.hasPrefix("status:") || folderID.hasPrefix("env:") {
                return false
            }
            return true
        }
        if collapsedFolderIDs.contains(folderID) {
            return true
        }
        if expandedFolderIDs.contains(folderID) {
            return false
        }
        if pinnedFolderIDs.contains(folderID) {
            return false
        }
        // Default all non-pinned project folders collapsed until explicitly expanded (roamed across devices).
        return true
    }

    public func expandFolderIfCollapsed(_ folderID: String) {
        guard !isFolderReorderCollapseActive else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            searchCollapsedFolderIDs.remove(folderID)
        } else if isFolderCollapsed(folderID) {
            if Self.isNonProjectGroupID(folderID) {
                nonProjectCollapsedFolderIDs.remove(folderID)
                nonProjectExpandedFolderIDs.insert(folderID)
                saveNonProjectCollapsedFolders()
            } else {
                collapsedFolderIDs.remove(folderID)
                expandedFolderIDs.insert(folderID)
                saveCollapsedFolders()
            }
        }
    }

    public func toggleFolderCollapse(_ folderID: String) {
        guard !isFolderReorderCollapseActive else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            if searchCollapsedFolderIDs.contains(folderID) {
                searchCollapsedFolderIDs.remove(folderID)
            } else {
                searchCollapsedFolderIDs.insert(folderID)
            }
            return
        }
        let currentlyCollapsed = isFolderCollapsed(folderID)
        if Self.isNonProjectGroupID(folderID) {
            if currentlyCollapsed {
                nonProjectCollapsedFolderIDs.remove(folderID)
                nonProjectExpandedFolderIDs.insert(folderID)
            } else {
                nonProjectExpandedFolderIDs.remove(folderID)
                nonProjectCollapsedFolderIDs.insert(folderID)
                expandedOverflowFolderIDs.remove(overflowFolderKey(folderID))
                saveExpandedOverflowFolders()
            }
            saveNonProjectCollapsedFolders()
            return
        }
        if currentlyCollapsed {
            collapsedFolderIDs.remove(folderID)
            expandedFolderIDs.insert(folderID)
        } else {
            expandedFolderIDs.remove(folderID)
            collapsedFolderIDs.insert(folderID)
            expandedOverflowFolderIDs.remove(overflowFolderKey(folderID))
            saveExpandedOverflowFolders()
        }
        saveCollapsedFolders()
    }

    public func areAllFoldersCollapsed(in sections: [WorkspaceSection]) -> Bool {
        guard !sections.isEmpty else { return false }
        return sections.allSatisfy(\.isCollapsed)
    }

    public func toggleAllFoldersCollapse(in sections: [WorkspaceSection]) {
        guard !isFolderReorderCollapseActive else { return }
        guard !sections.isEmpty else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let allCollapsed = areAllFoldersCollapsed(in: sections)
        let ids = Set(sections.map(\.id))
        if isSearching {
            if allCollapsed {
                searchCollapsedFolderIDs.subtract(ids)
            } else {
                searchCollapsedFolderIDs.formUnion(ids)
            }
            return
        }
        let nonProjectIDs = ids.filter { Self.isNonProjectGroupID($0) }
        let projectIDs = ids.subtracting(nonProjectIDs)

        if !nonProjectIDs.isEmpty {
            if allCollapsed {
                nonProjectCollapsedFolderIDs.subtract(nonProjectIDs)
                nonProjectExpandedFolderIDs.formUnion(nonProjectIDs)
            } else {
                nonProjectExpandedFolderIDs.subtract(nonProjectIDs)
                nonProjectCollapsedFolderIDs.formUnion(nonProjectIDs)
                for id in nonProjectIDs {
                    expandedOverflowFolderIDs.remove(overflowFolderKey(id))
                }
                saveExpandedOverflowFolders()
            }
            saveNonProjectCollapsedFolders()
        }

        if !projectIDs.isEmpty {
            if allCollapsed {
                collapsedFolderIDs.subtract(projectIDs)
                expandedFolderIDs.formUnion(projectIDs)
            } else {
                expandedFolderIDs.subtract(projectIDs)
                collapsedFolderIDs.formUnion(projectIDs.union(pinnedFolderIDs))
                for id in projectIDs {
                    expandedOverflowFolderIDs.remove(overflowFolderKey(id))
                }
                saveExpandedOverflowFolders()
            }
            saveCollapsedFolders()
        }
    }

    private func overflowFolderKey(_ folderID: String) -> String {
        selectedWorkspaceFilter == .archived ? "archived:\(folderID)" : folderID
    }

    public func toggleFolderOverflow(_ folderID: String) {
        let key = overflowFolderKey(folderID)
        if expandedOverflowFolderIDs.contains(key) {
            expandedOverflowFolderIDs.remove(key)
        } else {
            expandedOverflowFolderIDs.insert(key)
        }
        saveExpandedOverflowFolders()
    }

    public func togglePinFolder(_ folderID: String) {
        if pinnedFolderIDs.contains(folderID) {
            pinnedFolderIDs.remove(folderID)
        } else {
            pinnedFolderIDs.insert(folderID)
        }
        savePinnedFolders()
    }

    public var hasCustomFolderOrder: Bool {
        !customFolderOrder.isEmpty
    }

    public func resetCustomFolderOrder() {
        var earliestByFolder: [String: Date] = [:]
        var titleByFolder: [String: String] = [:]
        for item in conversations where !item.isSubagent && !item.isSideQuestion && !item.isArchived {
            let fid = item.manualFolderID
            guard fid != ConversationItem.manualChatFolderID && !item.isPureChat else { continue }
            let created = item.serverCreatedAt
            if let prev = earliestByFolder[fid] {
                if created < prev { earliestByFolder[fid] = created }
            } else {
                earliestByFolder[fid] = created
                titleByFolder[fid] = item.workspaceName
            }
        }
        customFolderOrder = earliestByFolder.keys.sorted { a, b in
            let ta = earliestByFolder[a] ?? .distantPast
            let tb = earliestByFolder[b] ?? .distantPast
            if ta != tb { return ta > tb }
            let cmp = (titleByFolder[a] ?? "").localizedCaseInsensitiveCompare(titleByFolder[b] ?? "")
            if cmp != .orderedSame { return cmp == .orderedAscending }
            return a < b
        }
        folderOrderAnchored = true
        if settings.sortProjectFoldersByRecentActivity {
            settings.sortProjectFoldersByRecentActivity = false
        }
        saveCustomFolderOrder()
    }

    private func anchorAndRegisterVisibleFolders(from items: [ConversationItem]) {
        guard !items.isEmpty else { return }
        var earliestByFolder: [String: Date] = [:]
        var seenOrder: [String] = []
        for item in items where !item.isSubagent && !item.isSideQuestion && !item.isArchived {
            let fid = item.manualFolderID
            guard fid != ConversationItem.manualChatFolderID && !item.isPureChat else { continue }
            let created = item.serverCreatedAt
            if let prev = earliestByFolder[fid] {
                if created < prev { earliestByFolder[fid] = created }
            } else {
                earliestByFolder[fid] = created
                seenOrder.append(fid)
            }
        }
        guard !seenOrder.isEmpty else { return }

        if !folderOrderAnchored {
            let savedSet = Set(customFolderOrder)
            let remaining = seenOrder
                .filter { !savedSet.contains($0) }
                .sorted { (earliestByFolder[$0] ?? .distantPast) > (earliestByFolder[$1] ?? .distantPast) }
            customFolderOrder = customFolderOrder + remaining
            folderOrderAnchored = true
            saveCustomFolderOrder()
        } else {
            let savedSet = Set(customFolderOrder)
            let brandNew = seenOrder
                .filter { !savedSet.contains($0) }
                .sorted { (earliestByFolder[$0] ?? .distantPast) > (earliestByFolder[$1] ?? .distantPast) }
            if !brandNew.isEmpty {
                customFolderOrder = brandNew + customFolderOrder
                saveCustomFolderOrder()
            }
        }
    }

    public func reorderableFolderPeerCount(for folderID: String, in sections: [WorkspaceSection]) -> Int {
        guard let target = sections.first(where: { $0.id == folderID }) else { return 0 }
        return sections.filter { $0.isPinned == target.isPinned }.count
    }

    public func canMoveFolder(_ folderID: String, down: Bool, in sections: [WorkspaceSection]) -> Bool {
        guard let target = sections.first(where: { $0.id == folderID }) else { return false }
        let peers = sections.filter { $0.isPinned == target.isPinned }
        guard let idx = peers.firstIndex(where: { $0.id == folderID }) else { return false }
        return peers.indices.contains(idx + (down ? 1 : -1))
    }

    private func commitReorderedProjectPeers(
        _ reordered: [String],
        movedIsPinned: Bool,
        in sections: [WorkspaceSection]
    ) {
        var nextOrder = customFolderOrder
        if settings.conversationListOrder == .recentActivity && settings.sortProjectFoldersByRecentActivity {
            let existingOrderSet = Set(nextOrder)
            let oppositePeers = sections
                .filter { section in
                    section.isPinned != movedIsPinned
                        && !(section.isPureChat && !existingOrderSet.contains(section.id))
                }
                .map(\.id)
            if oppositePeers.count >= 2 {
                nextOrder = ConversationManualOrder.merging(oppositePeers, into: nextOrder)
            }
        }
        customFolderOrder = ConversationManualOrder.merging(reordered, into: nextOrder)
        if settings.sortProjectFoldersByRecentActivity {
            settings.sortProjectFoldersByRecentActivity = false
        }
        saveCustomFolderOrder()
    }

    public func moveFolder(_ folderID: String, down: Bool, in sections: [WorkspaceSection]) {
        guard let target = sections.first(where: { $0.id == folderID }) else { return }
        let peers = sections.filter { $0.isPinned == target.isPinned }.map(\.id)
        guard let from = peers.firstIndex(of: folderID) else { return }
        let neighbor = from + (down ? 1 : -1)
        guard peers.indices.contains(neighbor) else { return }
        var reordered = peers
        reordered.move(fromOffsets: IndexSet(integer: from), toOffset: neighbor + (down ? 1 : 0))
        guard reordered != peers else { return }
        commitReorderedProjectPeers(reordered, movedIsPinned: target.isPinned, in: sections)
    }

    @discardableResult
    public func moveFolder(
        _ sourceFolderID: String,
        relativeTo targetFolderID: String,
        after: Bool,
        in sections: [WorkspaceSection],
        gatewayEpoch: UInt64
    ) -> Bool {
        guard canDragReorderFolders,
              GatewayRuntimeState.shared.epoch == gatewayEpoch,
              sourceFolderID != targetFolderID,
              let source = sections.first(where: { $0.id == sourceFolderID }),
              let target = sections.first(where: { $0.id == targetFolderID }),
              source.isPinned == target.isPinned else {
            return false
        }
        let peers = sections.filter { $0.isPinned == target.isPinned }.map(\.id)
        guard let from = peers.firstIndex(of: sourceFolderID),
              let anchor = peers.firstIndex(of: targetFolderID) else {
            return false
        }
        var reordered = peers
        reordered.move(fromOffsets: IndexSet(integer: from), toOffset: anchor + (after ? 1 : 0))
        guard reordered != peers else { return false }
        commitReorderedProjectPeers(reordered, movedIsPinned: target.isPinned, in: sections)
        return true
    }

    private static func shortenedFolderPath(_ uri: String?, fallbackID: String) -> String? {
        if let uri, !uri.isEmpty {
            let rawPath = URL(string: uri)?.path(percentEncoded: false)
                ?? uri.replacingOccurrences(of: "file://", with: "")
            let components = rawPath.split(separator: "/").map(String.init)
            if components.count >= 2 {
                return components.suffix(2).joined(separator: "/")
            }
            if !rawPath.isEmpty {
                return rawPath
            }
        }
        if let suffix = fallbackID.split(separator: ":").last, !suffix.isEmpty {
            return String(suffix.prefix(8))
        }
        return nil
    }

    public func makeWorkspaceSections(from items: [ConversationItem]) -> [WorkspaceSection] {
        makeWorkspaceSections(from: items, groupBy: settings.conversationGroupBy)
    }

    public func makeWorkspaceSections(
        from items: [ConversationItem],
        groupBy: AppSettings.ConversationGroupBy
    ) -> [WorkspaceSection] {
        guard groupBy != .none else { return [] }
        let allGroups = Self.groupConversationsWithBranches(items)
        guard !allGroups.isEmpty else { return [] }

        struct RawBucket {
            let id: String
            let title: String
            let workspaceName: String
            var workspaceURI: String?
            var projectID: String?
            let iconName: String
            let sortRank: Int
            let isPureChat: Bool
            var isScheduledTask: Bool
            var firstGroupIndex: Int
            var latestActivityAt: Date
            var earliestCreatedAt: Date
            var hasNeedsAction: Bool
            var groups: [BranchGroup]
        }

        var bucketOrder: [String] = []
        var buckets: [String: RawBucket] = [:]

        for (idx, group) in allGroups.enumerated() {
            let root = group.root
            let activity = group.branches.reduce(root.serverLastModified) { max($0, $1.serverLastModified) }
            let created = root.serverCreatedAt
            let groupNeedsAction = root.status.needsAction || group.branches.contains(where: { $0.status.needsAction })

            let bucketID: String
            let resolvedTitle: String
            let resolvedWorkspaceName: String
            let iconName: String
            let sortRank: Int
            let isChat: Bool

            switch groupBy {
            case .project:
                bucketID = root.manualFolderID
                isChat = bucketID == ConversationItem.manualChatFolderID || root.isPureChat
                resolvedTitle = isChat
                    ? String(localized: "独立会话")
                    : (root.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        ? String(localized: "工作区")
                        : root.workspaceName)
                resolvedWorkspaceName = isChat ? "Chat" : root.workspaceName
                iconName = isChat ? "bubble.left" : (root.isScheduledTask ? "clock.arrow.circlepath" : "folder")
                sortRank = isChat ? 1 : 0
            case .repo:
                let b = root.resolvedRepoBucket
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = b.id == "repo:__none__"
            case .environment:
                let b = root.resolvedEnvironmentBucket
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = false
            case .status:
                let b: ConversationItem.GroupingBucket
                if groupNeedsAction {
                    b = ConversationItem.GroupingBucket(
                        id: "status:action",
                        title: String(localized: "待处理"),
                        iconName: "hand.raised.fill",
                        sortRank: 0
                    )
                } else {
                    b = root.resolvedStatusBucket
                }
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = false
            case .none:
                continue
            }

            if var existing = buckets[bucketID] {
                if existing.workspaceURI == nil, let uri = root.workspaceURI, !uri.isEmpty {
                    existing.workspaceURI = uri
                }
                if existing.projectID == nil, let pid = root.projectID, !pid.isEmpty {
                    existing.projectID = pid
                }
                if groupBy == .project && !existing.isPureChat && root.isScheduledTask {
                    existing.isScheduledTask = true
                }
                if activity > existing.latestActivityAt {
                    existing.latestActivityAt = activity
                }
                if created < existing.earliestCreatedAt {
                    existing.earliestCreatedAt = created
                }
                if groupNeedsAction {
                    existing.hasNeedsAction = true
                }
                existing.groups.append(group)
                buckets[bucketID] = existing
            } else {
                bucketOrder.append(bucketID)
                buckets[bucketID] = RawBucket(
                    id: bucketID,
                    title: resolvedTitle,
                    workspaceName: resolvedWorkspaceName,
                    workspaceURI: root.workspaceURI,
                    projectID: root.projectID,
                    iconName: iconName,
                    sortRank: sortRank,
                    isPureChat: isChat,
                    isScheduledTask: groupBy == .project && !isChat && root.isScheduledTask,
                    firstGroupIndex: idx,
                    latestActivityAt: activity,
                    earliestCreatedAt: created,
                    hasNeedsAction: groupNeedsAction,
                    groups: [group]
                )
            }
        }

        let rawList = bucketOrder.compactMap { buckets[$0] }
        var titleCounts: [String: Int] = [:]
        for b in rawList {
            titleCounts[b.title, default: 0] += 1
        }

        let orderMode = settings.conversationListOrder
        let pinnedSet = groupBy == .project ? pinnedFolderIDs : []
        let applyCustomProjectOrder = groupBy == .project
            && !(orderMode == .recentActivity && settings.sortProjectFoldersByRecentActivity)
        let savedFolderOrder = applyCustomProjectOrder ? customFolderOrder : []
        let savedFolderSet = Set(savedFolderOrder)

        let orderedBuckets: [RawBucket]
        if groupBy == .project {
            func sortBaseline(_ list: [RawBucket], byCreation: Bool) -> [RawBucket] {
                list.sorted { a, b in
                    // Keep standalone chat below project workspaces unless user explicitly custom-ordered or pinned it (matches Desktop/Web)
                    let aBottomChat = a.isPureChat && !pinnedSet.contains(a.id) && !savedFolderSet.contains(a.id)
                    let bBottomChat = b.isPureChat && !pinnedSet.contains(b.id) && !savedFolderSet.contains(b.id)
                    if aBottomChat != bBottomChat {
                        return !aBottomChat
                    }
                    let aTime = byCreation ? a.earliestCreatedAt : a.latestActivityAt
                    let bTime = byCreation ? b.earliestCreatedAt : b.latestActivityAt
                    if aTime != bTime {
                        return aTime > bTime
                    }
                    let cmp = a.title.localizedCaseInsensitiveCompare(b.title)
                    if cmp != .orderedSame {
                        return cmp == .orderedAscending
                    }
                    return a.id < b.id
                }
            }

            let pinnedBuckets: [RawBucket] = {
                let base = rawList.filter { pinnedSet.contains($0.id) }
                let baseline = sortBaseline(base, byCreation: orderMode == .creationTime)
                return ConversationManualOrder.applyingOrderedIDs(savedFolderOrder, to: baseline, id: \.id)
            }()

            let unpinnedBuckets: [RawBucket] = {
                let base = rawList.filter { !pinnedSet.contains($0.id) }
                let baseline = sortBaseline(base, byCreation: orderMode == .creationTime)
                let chatAtBottom = baseline.filter { $0.isPureChat && !savedFolderSet.contains($0.id) }
                let regular = baseline.filter { !($0.isPureChat && !savedFolderSet.contains($0.id)) }
                return ConversationManualOrder.applyingOrderedIDs(savedFolderOrder, to: regular, id: \.id) + chatAtBottom
            }()

            orderedBuckets = pinnedBuckets + unpinnedBuckets
        } else {
            let byCreation = orderMode == .creationTime
            orderedBuckets = rawList.sorted { a, b in
                if a.sortRank != b.sortRank {
                    return a.sortRank < b.sortRank
                }
                let aTime = byCreation ? a.earliestCreatedAt : a.latestActivityAt
                let bTime = byCreation ? b.earliestCreatedAt : b.latestActivityAt
                if aTime != bTime {
                    return aTime > bTime
                }
                let cmp = a.title.localizedCaseInsensitiveCompare(b.title)
                if cmp != .orderedSame {
                    return cmp == .orderedAscending
                }
                return a.id < b.id
            }
        }

        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        let ranks = manualOrder

        return orderedBuckets.map { bucket in
            let collapsed = selectedStatusFilter != .all ? false : isFolderCollapsed(bucket.id)
            let isOverflowExpanded = expandedOverflowFolderIDs.contains(overflowFolderKey(bucket.id))
            let shouldTruncate = !isSearching
                && !isOverflowExpanded
                && bucket.groups.count >= Self.folderOverflowThreshold
            let visible = shouldTruncate ? Array(bucket.groups.prefix(Self.folderPreviewLimit)) : bucket.groups
            let hidden = shouldTruncate ? Array(bucket.groups.dropFirst(Self.folderPreviewLimit)) : []
            let subtitle: String?
            if groupBy == .project && (titleCounts[bucket.title] ?? 0) > 1 {
                subtitle = Self.shortenedFolderPath(bucket.workspaceURI, fallbackID: bucket.id)
            } else {
                subtitle = nil
            }
            let hasCustom = groupBy == .project && ConversationManualOrder.hasSavedOrder(
                for: bucket.id,
                sample: bucket.groups.first?.root,
                in: ranks
            )
            return WorkspaceSection(
                id: bucket.id,
                title: bucket.title,
                subtitle: subtitle,
                workspaceName: bucket.workspaceName,
                workspaceURI: groupBy == .project ? bucket.workspaceURI : nil,
                projectID: groupBy == .project ? bucket.projectID : nil,
                groupBy: groupBy,
                iconName: bucket.iconName,
                isPureChat: bucket.isPureChat,
                isScheduledTask: bucket.isScheduledTask,
                isPinned: pinnedSet.contains(bucket.id),
                isCollapsed: collapsed,
                groups: bucket.groups,
                visibleGroups: visible,
                hiddenGroups: hidden,
                isOverflowExpanded: isOverflowExpanded && bucket.groups.count >= Self.folderOverflowThreshold,
                hasCustomOrder: hasCustom
            )
        }
    }

    public struct StatusFilterCounts: Equatable, Sendable {
        public var all: Int = 0
        public var running: Int = 0
        public var needsAction: Int = 0
        public var error: Int = 0
        public var completed: Int = 0

        public func count(for filter: StatusQuickFilter) -> Int {
            switch filter {
            case .all: return all
            case .running: return running
            case .needsAction: return needsAction
            case .error: return error
            case .completed: return completed
            }
        }
    }

    public enum BranchAggregateStatus: Equatable, Sendable {
        case action
        case error
        case working
        case draft
        case unread
        case none
    }

    public enum ListDisplayRow: Identifiable, Sendable {
        case workspaceHeader(WorkspaceSection, isFirstSection: Bool)
        case workspaceOverflow(WorkspaceSection)
        case conversation(
            ConversationItem,
            hasAttachedBranches: Bool,
            isInWorkspaceFolder: Bool,
            overflowFolderID: String?,
            peerIndex: Int,
            peerCount: Int
        )
        case branchDrawer(
            parentId: String,
            branches: [ConversationItem],
            isExpanded: Bool,
            aggregateStatus: BranchAggregateStatus
        )

        public var id: String {
            switch self {
            case .workspaceHeader(let section, _):
                return "ws-header-\(section.id)"
            case .workspaceOverflow(let section):
                return "ws-overflow-\(section.id)"
            case .conversation(let item, _, _, _, _, _):
                return item.id
            case .branchDrawer(let parentId, _, _, _):
                return "btw-drawer-\(parentId)"
            }
        }
    }

    public struct DerivedListSnapshot: Sendable {
        public let visible: [ConversationItem]
        public let workspaceFiltered: [ConversationItem]
        public let activeDraftIDs: Set<String>
        public let statusCounts: StatusFilterCounts
        public let isQueryEmpty: Bool
        public let filtered: [ConversationItem]
        public let allUnfilteredSections: [WorkspaceSection]
        public let workspaceSections: [WorkspaceSection]
        public let headerSections: [WorkspaceSection]
        public let displayRows: [ListDisplayRow]
        public let firstConversationId: String?
        public let overflowExpandedFolderIDs: Set<String>
    }

    private struct FilteredCacheKey: Equatable {
        let conversationsRevision: UInt64
        let archivedItemsRevision: UInt64
        let serverArchivedCount: Int?
        let archivedLoadedQuery: String
        let archivedCompletedQuery: String
        let deleteTombstoneRevision: UInt64
        let deletedTombstonesRevision: UInt64
        let selectedWorkspaceFilter: WorkspaceFilter?
        let selectedStatusFilter: StatusQuickFilter
        let searchQuery: String
    }

    private struct DerivedListSnapshotKey: Equatable {
        let filteredKey: FilteredCacheKey
        let draftsVersion: Int
        let groupBy: AppSettings.ConversationGroupBy
        let listOrder: AppSettings.ConversationListOrder
        let sortProjectFoldersByRecentActivity: Bool
        let profileStorageSuffix: String
        let manualOrderRevision: UInt64
        let isFolderReorderCollapseActive: Bool
        let folderStateRevision: UInt64
        let branchExpansionRevision: UInt64
    }

    @ObservationIgnored private var _cachedFilteredConversations: (key: FilteredCacheKey, items: [ConversationItem])? = nil
    @ObservationIgnored private var _cachedDerivedListSnapshot: (key: DerivedListSnapshotKey, snapshot: DerivedListSnapshot)? = nil

    public static func computeStatusFilterCounts(from base: [ConversationItem]) -> StatusFilterCounts {
        var counts = StatusFilterCounts()
        counts.all = base.count
        for item in base {
            if item.status.needsAction {
                counts.needsAction += 1
            } else if item.isWorking {
                counts.running += 1
            } else if item.status.isError {
                counts.error += 1
            } else if item.isUnread {
                counts.needsAction += 1
            } else {
                counts.completed += 1
            }
        }
        return counts
    }

    public func computeStatusFilterCounts(activeDraftIDs: Set<String>? = nil) -> StatusFilterCounts {
        Self.computeStatusFilterCounts(from: workspaceFilteredConversations)
    }

    public static func aggregateBranchStatus(for branches: [ConversationItem], activeDraftIDs: Set<String>) -> BranchAggregateStatus {
        if branches.contains(where: { $0.status.needsAction }) { return .action }
        if branches.contains(where: { $0.status.isError }) { return .error }
        if branches.contains(where: { $0.isWorking }) { return .working }
        if branches.contains(where: { $0.isDraft || activeDraftIDs.contains($0.id) }) { return .draft }
        if branches.contains(where: { $0.isUnread }) { return .unread }
        return .none
    }

    private func appendDisplayGroupRows(
        _ groups: [BranchGroup],
        allFolderGroups: [BranchGroup],
        isInWorkspaceFolder: Bool,
        overflowFolderID: String? = nil,
        activeDraftIDs: Set<String>,
        into rows: inout [ListDisplayRow]
    ) {
        var peerBucketIDs: [Bool: [String]] = [true: [], false: []]
        for g in allFolderGroups where !g.root.isDraft {
            peerBucketIDs[g.root.isPinned, default: []].append(g.root.id)
        }
        var peerIndexByID: [String: (index: Int, count: Int)] = [:]
        for (_, ids) in peerBucketIDs {
            let cnt = ids.count
            for (i, id) in ids.enumerated() {
                peerIndexByID[id] = (i, cnt)
            }
        }

        for group in groups {
            let hasBranches = !group.branches.isEmpty
            let meta = peerIndexByID[group.root.id] ?? (0, 0)
            rows.append(.conversation(
                group.root,
                hasAttachedBranches: hasBranches,
                isInWorkspaceFolder: isInWorkspaceFolder,
                overflowFolderID: overflowFolderID,
                peerIndex: meta.index,
                peerCount: meta.count
            ))
            if hasBranches {
                let agg = Self.aggregateBranchStatus(for: group.branches, activeDraftIDs: activeDraftIDs)
                let isExpanded = isBranchGroupExpanded(
                    parentId: group.root.id,
                    hasAction: agg == .action
                )
                rows.append(.branchDrawer(
                    parentId: group.root.id,
                    branches: group.branches,
                    isExpanded: isExpanded,
                    aggregateStatus: agg
                ))
            }
        }
    }

    private func buildDisplayRows(
        isGrouped: Bool,
        sections: [WorkspaceSection],
        filteredConversations: [ConversationItem],
        activeDraftIDs: Set<String>
    ) -> [ListDisplayRow] {
        if isGrouped {
            var rows: [ListDisplayRow] = []
            rows.reserveCapacity(sections.count * 4)
            for (idx, section) in sections.enumerated() {
                rows.append(.workspaceHeader(section, isFirstSection: idx == 0))
                if !section.isCollapsed {
                    appendDisplayGroupRows(
                        section.visibleGroups,
                        allFolderGroups: section.groups,
                        isInWorkspaceFolder: true,
                        overflowFolderID: section.isOverflowExpanded ? section.id : nil,
                        activeDraftIDs: activeDraftIDs,
                        into: &rows
                    )
                    if section.hiddenOverflowCount > 0 || section.isOverflowExpanded {
                        if !section.isOverflowExpanded,
                           case .conversation(let lastItem, false, let inFolder, let overflowID, let peerIdx, let peerCnt) = rows.last {
                            rows[rows.count - 1] = .conversation(
                                lastItem,
                                hasAttachedBranches: true,
                                isInWorkspaceFolder: inFolder,
                                overflowFolderID: overflowID,
                                peerIndex: peerIdx,
                                peerCount: peerCnt
                            )
                        }
                        rows.append(.workspaceOverflow(section))
                    }
                }
            }
            return rows
        }

        let groups = Self.groupConversationsWithBranches(filteredConversations)
        var rows: [ListDisplayRow] = []
        rows.reserveCapacity(groups.count * 2)
        var byFolder: [String: [BranchGroup]] = [:]
        for g in groups {
            byFolder[g.root.manualFolderID, default: []].append(g)
        }
        var peerIndexByID: [String: (index: Int, count: Int)] = [:]
        for (_, folderGroups) in byFolder {
            for pinned in [true, false] {
                let ids = folderGroups.filter { !$0.root.isDraft && $0.root.isPinned == pinned }.map(\.root.id)
                for (i, id) in ids.enumerated() {
                    peerIndexByID[id] = (i, ids.count)
                }
            }
        }
        for group in groups {
            let hasBranches = !group.branches.isEmpty
            let meta = peerIndexByID[group.root.id] ?? (0, 0)
            rows.append(.conversation(
                group.root,
                hasAttachedBranches: hasBranches,
                isInWorkspaceFolder: false,
                overflowFolderID: nil,
                peerIndex: meta.index,
                peerCount: meta.count
            ))
            if hasBranches {
                let agg = Self.aggregateBranchStatus(for: group.branches, activeDraftIDs: activeDraftIDs)
                let isExpanded = isBranchGroupExpanded(
                    parentId: group.root.id,
                    hasAction: agg == .action
                )
                rows.append(.branchDrawer(
                    parentId: group.root.id,
                    branches: group.branches,
                    isExpanded: isExpanded,
                    aggregateStatus: agg
                ))
            }
        }
        return rows
    }

    private func makeCurrentFilteredCacheKey() -> FilteredCacheKey {
        // Touch observed properties so SwiftUI Observation registers dependencies even on cache hit.
        let _ = conversations.count
        let _ = archivedPageItems.count
        let _ = pendingDeleteCascadeIDs.count
        let _ = recentlyDeletedIDs.count
        return FilteredCacheKey(
            conversationsRevision: conversationsRevision,
            archivedItemsRevision: archivedItemsRevision,
            serverArchivedCount: serverArchivedCount,
            archivedLoadedQuery: archivedLoadedQuery,
            archivedCompletedQuery: archivedCompletedQuery,
            deleteTombstoneRevision: deleteTombstoneRevision,
            deletedTombstonesRevision: cacheManager.deletedTombstonesRevision,
            selectedWorkspaceFilter: selectedWorkspaceFilter,
            selectedStatusFilter: selectedStatusFilter,
            searchQuery: searchQuery
        )
    }

    private func computeFilteredConversations(
        baseScoped: [ConversationItem],
        activeDraftIDs: Set<String>?
    ) -> [ConversationItem] {
        let q = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let baseById = Dictionary(baseScoped.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let allById = Dictionary(conversations.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })

        func includeParentAncestors(for matched: [ConversationItem], pool: [ConversationItem], poolById: [String: ConversationItem]) -> [ConversationItem] {
            var includedIds = Set(matched.map(\.id))
            var extraAncestors: [ConversationItem] = []
            for item in matched where item.isSideQuestion {
                var parentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
                var visited: Set<String> = [item.id]
                while let pid = parentId, !pid.isEmpty, visited.insert(pid).inserted {
                    if let parent = poolById[pid] {
                        includedIds.insert(parent.id)
                        parentId = parent.isSideQuestion ? parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines) : nil
                    } else if let globalParent = allById[pid], !globalParent.isArchived {
                        if includedIds.insert(globalParent.id).inserted {
                            extraAncestors.append(globalParent)
                        }
                        parentId = globalParent.isSideQuestion ? globalParent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines) : nil
                    } else {
                        break
                    }
                }
            }
            let ordered = pool.filter { includedIds.contains($0.id) }
            return extraAncestors.isEmpty ? ordered : (ordered + extraAncestors)
        }

        let statusScoped: [ConversationItem]
        if selectedStatusFilter == .all {
            statusScoped = baseScoped
        } else {
            let filter = selectedStatusFilter
            let draftKeys = activeDraftIDs ?? cacheManager.activeDraftKeys()
            let directMatched = baseScoped.filter { item in
                let hasLocalDraft = item.isDraft || draftKeys.contains(item.id)
                return filter.matches(item, hasLocalDraft: hasLocalDraft)
            }
            statusScoped = includeParentAncestors(for: directMatched, pool: baseScoped, poolById: baseById)
        }
        if q.isEmpty { return Self.arrangeBranchTree(statusScoped) }
        // Server-side paginated archive search already matched title/summary/workspace/id on the gateway.
        if selectedWorkspaceFilter == .archived && serverArchivedCount != nil && archivedLoadedQuery.lowercased() == q {
            return Self.arrangeBranchTree(statusScoped)
        }
        let statusById = Dictionary(statusScoped.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let matched = statusScoped.filter {
            $0.title.lowercased().contains(q) ||
            $0.workspaceName.lowercased().contains(q) ||
            ($0.branchParentTitle?.lowercased().contains(q) ?? false) ||
            $0.id.lowercased().contains(q)
        }
        let withParents = includeParentAncestors(for: matched, pool: statusScoped, poolById: statusById)
        return Self.arrangeBranchTree(withParents)
    }

    public func derivedListSnapshot(draftsVersion: Int) -> DerivedListSnapshot {
        let filteredKey = makeCurrentFilteredCacheKey()
        // Touch remaining observed folder/branch/settings properties so SwiftUI Observation tracks them on cache hit.
        let _ = expandedFolderIDs.count
        let _ = collapsedFolderIDs.count
        let _ = nonProjectExpandedFolderIDs.count
        let _ = nonProjectCollapsedFolderIDs.count
        let _ = searchCollapsedFolderIDs.count
        let _ = pinnedFolderIDs.count
        let _ = customFolderOrder.count
        let _ = expandedOverflowFolderIDs.count
        let _ = expandedBranchParentIDs.count
        let _ = searchCollapsedBranchParentIDs.count
        let _ = manuallyCollapsedActionBranchParentIDs.count
        let groupBy = settings.conversationGroupBy
        let listOrder = settings.conversationListOrder
        let sortProjectFoldersByActivity = settings.sortProjectFoldersByRecentActivity
        let key = DerivedListSnapshotKey(
            filteredKey: filteredKey,
            draftsVersion: draftsVersion,
            groupBy: groupBy,
            listOrder: listOrder,
            sortProjectFoldersByRecentActivity: sortProjectFoldersByActivity,
            profileStorageSuffix: profileStorageSuffix,
            manualOrderRevision: manualOrderRevision,
            isFolderReorderCollapseActive: isFolderReorderCollapseActive,
            folderStateRevision: folderStateRevision,
            branchExpansionRevision: branchExpansionRevision
        )
        if let cached = _cachedDerivedListSnapshot, cached.key == key {
            return cached.snapshot
        }

        let base = resolvedBaseVisibility()
        let visible = base.visible
        let workspaceFiltered: [ConversationItem]
        if let filter = selectedWorkspaceFilter {
            if filter.isArchived {
                workspaceFiltered = base.archived
            } else {
                workspaceFiltered = visible.filter { filter.matches($0) }
            }
        } else {
            workspaceFiltered = visible
        }

        var activeDraftIDs = cacheManager.activeDraftKeys()
        for item in visible where item.isDraft {
            activeDraftIDs.insert(item.id)
        }
        let statusCounts = Self.computeStatusFilterCounts(from: workspaceFiltered)
        let isQueryEmpty = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty

        let filtered: [ConversationItem]
        if let cachedFiltered = _cachedFilteredConversations, cachedFiltered.key == filteredKey {
            filtered = cachedFiltered.items
        } else {
            let computed = computeFilteredConversations(baseScoped: workspaceFiltered, activeDraftIDs: activeDraftIDs)
            _cachedFilteredConversations = (filteredKey, computed)
            filtered = computed
        }

        let isGrouped = (selectedWorkspaceFilter == nil || selectedWorkspaceFilter == .archived) && groupBy != .none
        let allUnfilteredSections = (isGrouped && selectedStatusFilter != .all)
            ? makeWorkspaceSections(from: workspaceFiltered, groupBy: groupBy)
            : []
        let workspaceSections = isGrouped
            ? makeWorkspaceSections(from: filtered, groupBy: groupBy)
            : []
        let headerSections = allUnfilteredSections.isEmpty ? workspaceSections : allUnfilteredSections
        let displayRows = buildDisplayRows(
            isGrouped: isGrouped,
            sections: workspaceSections,
            filteredConversations: filtered,
            activeDraftIDs: activeDraftIDs
        )
        let firstConversationId = displayRows.lazy.compactMap { row -> String? in
            if case .conversation(let item, _, _, _, _, _) = row { return item.id }
            return nil
        }.first
        let overflowExpandedFolderIDs = Set(workspaceSections.filter { !$0.isCollapsed && $0.isOverflowExpanded }.map(\.id))

        let snapshot = DerivedListSnapshot(
            visible: visible,
            workspaceFiltered: workspaceFiltered,
            activeDraftIDs: activeDraftIDs,
            statusCounts: statusCounts,
            isQueryEmpty: isQueryEmpty,
            filtered: filtered,
            allUnfilteredSections: allUnfilteredSections,
            workspaceSections: workspaceSections,
            headerSections: headerSections,
            displayRows: displayRows,
            firstConversationId: firstConversationId,
            overflowExpandedFolderIDs: overflowExpandedFolderIDs
        )
        _cachedDerivedListSnapshot = (key, snapshot)
        return snapshot
    }

    @MainActor
    public func setConversationUnread(for item: ConversationItem, unread: Bool) async {
        guard !item.isDraft, !item.isArchived, let url = settings.serverURL else { return }
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            conversations[idx] = conversations[idx].withUnread(unread)
        }
        if unread {
            cacheManager.markConversationAsUnread(cascadeId: item.id)
        } else {
            cacheManager.markConversationAsRead(cascadeId: item.id)
        }
        do {
            try await apiClient.setConversationUnread(cascadeId: item.id, unread: unread, baseURL: url)
        } catch {
            // Best-effort refresh on next poll
        }
    }

    public var filteredConversations: [ConversationItem] {
        let key = makeCurrentFilteredCacheKey()
        if let cached = _cachedFilteredConversations, cached.key == key {
            return cached.items
        }
        let computed = computeFilteredConversations(baseScoped: workspaceFilteredConversations, activeDraftIDs: nil)
        _cachedFilteredConversations = (key, computed)
        return computed
    }
    
    public func reloadFromCache(onlyIfNoNewerFetchSince: CFTimeInterval? = nil) {
        if let since = onlyIfNoNewerFetchSince, lastNetworkFetchCommitAt >= since {
            return
        }
        let drafts = cacheManager.loadLocalDraftConversations()
        let cached = cacheManager.loadConversations().filter { !$0.isSubagent && !$0.isDraft }
        let draftIds = Set(drafts.map(\.id))
        let nonDraftCached = cached.filter { !draftIds.contains($0.id) }
        if !nonDraftCached.isEmpty || !drafts.isEmpty {
            let pinnedIds = cacheManager.getPinnedConversationIDs()
            let all = applyArchiveOverrides(
                (drafts + nonDraftCached).map { $0.withPinned(pinnedIds.contains($0.id)) },
                fetchedAt: .distantFuture
            )
            let sorted = sortItems(all)
            if self.conversations != sorted {
                self.conversations = sorted
                self.markReorderedNow()
            }
        } else if self.conversations.contains(where: \.isDraft) {
            self.conversations.removeAll(where: \.isDraft)
        }
    }
    
    @MainActor
    public func resumeActive() async {
        let now = Date()
        guard now.timeIntervalSince(lastResumeTime) > 1.0 else { return }
        lastResumeTime = now

        ConnectionManager.shared.ensureStarted()
        ConnectionManager.shared.noteForegroundResume()
        reloadFromCache()

        if settings.isPaired && !settings.isDemoMode {
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(timeout: 0.65)
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            } else {
                // Don't trust an old green dot after the app was suspended: reconnect when the heartbeat went stale.
                eventsClient.reconnectIfStale()
                let probeStale = ConnectionManager.shared.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
                let needsVpnLanCheck: Bool = {
                    guard ConnectionManager.shared.isVpnActive, !ConnectionManager.shared.isDirectWifi else {
                        return false
                    }
                    guard let lanKey = NetworkStatus.normalizedEndpointKey(settings.lanServerURL) else {
                        return false
                    }
                    return NetworkStatus.normalizedEndpointKey(settings.activeServerURL) != lanKey
                }()
                if probeStale || needsVpnLanCheck || !eventsClient.isConnected || quotaResponse == nil {
                    Task {
                        await ConnectionManager.shared.probeEndpoints()
                    }
                }
            }
        } else {
            eventsClient.reconnectIfStale()
        }

        await fetchConversations(isBackgroundPoll: !conversations.isEmpty)
        Task {
            await RoamingDraftSyncManager.shared.pullIncrementalIfPaired()
        }
    }

    @MainActor
    public func pullToRefresh() async {
        guard settings.isPaired else { return }
        ConnectionManager.shared.ensureStarted()
        if !settings.isDemoMode {
            let isLinkUnhealthy = !eventsClient.isConnected || eventsClient.linkState() != .connected
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(
                force: isLinkUnhealthy,
                timeout: 0.65
            )
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            } else if isLinkUnhealthy {
                let before = normalizedCurrentRouteURL()
                _ = await ConnectionManager.shared.probeEndpoints()
                let after = normalizedCurrentRouteURL()
                if after != before {
                    lastNotifiedRouteURL = after
                    eventsClient.reconnect(onlyIfStarted: true)
                } else {
                    eventsClient.reconnectIfStale()
                }
            } else {
                eventsClient.reconnectIfStale()
            }
        }
        await fetchConversations(isBackgroundPoll: false)
        Task {
            await RoamingDraftSyncManager.shared.pullIncrementalIfPaired(force: true)
        }
    }
    
    public func startAutoRefresh() {
        guard settings.isPaired else { return }
        guard pollTask == nil else { return }
        ConnectionManager.shared.ensureStarted()
        eventsClient.onChange = { [weak self] in
            guard let self else { return }
            Task { await self.fetchConversations(isBackgroundPoll: true) }
        }
        eventsClient.onSummariesDelta = { [weak self] delta in
            guard let self else { return }
            self.enqueueSummariesDelta(delta)
        }
        eventsClient.onAccountSwitched = { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                let startEpoch = GatewayRuntimeState.shared.epoch
                self.lastCompatRefresh = .distantPast
                await self.fetchQuotas(force: true)
                if let url = self.settings.serverURL, GatewayRuntimeState.shared.epoch == startEpoch {
                    await ModelCatalogStore.shared.refresh(settings: self.settings, baseURL: url, force: true)
                    self.accountSwitchCompatTask?.cancel()
                    self.accountSwitchCompatTask = Task { @MainActor [weak self] in
                        guard let self else { return }
                        let connected = await self.apiClient.refreshGatewayCompat(baseURL: url)
                        if connected && GatewayRuntimeState.shared.epoch == startEpoch {
                            self.lastCompatRefresh = Date()
                        }
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        try? await Task.sleep(nanoseconds: 900_000_000)
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        let rechecked = await self.apiClient.refreshGatewayCompat(baseURL: url)
                        if rechecked && GatewayRuntimeState.shared.epoch == startEpoch {
                            self.lastCompatRefresh = Date()
                        }
                    }
                }
            }
        }
        eventsClient.onQuotaChanged = { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                await self.fetchQuotas(force: true)
            }
        }
        eventsClient.onUIPreferencesChange = { [weak self] in
            guard let self, let url = self.settings.serverURL else { return }
            Task { await self.settings.syncUIPreferencesFromGateway(baseURL: url) }
        }
        eventsClient.onConversationOrderChange = { [weak self] in
            guard let self, let url = self.settings.serverURL else { return }
            Task { await self.syncConversationOrderPrefsFromGateway(baseURL: url) }
        }
        eventsClient.onConnectionStateChange = { [weak self] _ in
            guard let self, self.pollTask != nil else { return }
            self.restartPollLoop()
        }
        eventsClient.onNeedRouteProbe = { [weak self] in
            guard let self, self.settings.isPaired, !self.settings.isDemoMode else { return }
            Task {
                await ConnectionManager.shared.probeEndpoints()
            }
        }
        eventsClient.start(baseURL: { [weak self] in self?.settings.serverURL })
        restartPollLoop()
    }

    private func restartPollLoop() {
        pollTask?.cancel()
        pollTask = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { break }
                let connectedAtStart = self.eventsClient.isConnected
                let hasRunning = self.conversations.contains(where: { $0.status.isRunning || $0.status.needsAction })
                let waitSeconds = connectedAtStart ? Self.eventsSafetyPollSeconds : (hasRunning ? 4 : 10)
                try? await Task.sleep(nanoseconds: UInt64(waitSeconds) * 1_000_000_000)
                guard !Task.isCancelled else { break }
                guard self.settings.isPaired else { break }
                await self.fetchConversations(isBackgroundPoll: true)
            }
        }
    }
    
    public func stopAutoRefresh() {
        pollTask?.cancel()
        pollTask = nil
        pendingReorderTask?.cancel()
        pendingReorderTask = nil
        pendingSummariesDelta = nil
        deltaDisplayLink?.invalidate()
        deltaDisplayLink = nil
        eventsClient.onConnectionStateChange = nil
        eventsClient.onNeedRouteProbe = nil
        eventsClient.onUIPreferencesChange = nil
        eventsClient.onConversationOrderChange = nil
        eventsClient.onSummariesDelta = nil
        eventsClient.onAccountSwitched = nil
        eventsClient.onQuotaChanged = nil
        eventsClient.stop()
        eventsClient.onChange = nil
    }

    @MainActor
    private func enqueueSummariesDelta(_ delta: SummariesDeltaEvent) {
        if let existing = pendingSummariesDelta {
            var mergedUpserted = existing.upsertedRaw
            var mergedRemoved = Set(existing.removed)
            for cid in delta.removed {
                mergedUpserted.removeValue(forKey: cid)
                mergedRemoved.insert(cid)
            }
            for (cid, raw) in delta.upsertedRaw {
                mergedRemoved.remove(cid)
                mergedUpserted[cid] = raw
            }
            pendingSummariesDelta = SummariesDeltaEvent(
                baseRev: delta.baseRev,
                upsertedRaw: mergedUpserted,
                removed: Array(mergedRemoved),
                archivedCount: delta.archivedCount ?? existing.archivedCount
            )
        } else {
            pendingSummariesDelta = delta
        }
        guard deltaDisplayLink == nil else { return }
        let link = CADisplayLink(target: DeltaDisplayLinkProxy(self), selector: #selector(DeltaDisplayLinkProxy.onTick(_:)))
        link.add(to: .main, forMode: .common)
        deltaDisplayLink = link
    }

    @MainActor
    private func handleDeltaVSync(_ link: CADisplayLink) {
        guard let next = pendingSummariesDelta else {
            link.invalidate()
            if deltaDisplayLink === link { deltaDisplayLink = nil }
            return
        }
        let now = CACurrentMediaTime()
        if now - lastDeltaCommitAt < 0.08 {
            return
        }
        pendingSummariesDelta = nil
        lastDeltaCommitAt = now
        link.invalidate()
        if deltaDisplayLink === link { deltaDisplayLink = nil }
        applySummariesDelta(next)
    }

    @MainActor
    private func applySummariesDelta(_ delta: SummariesDeltaEvent) {
        var didMutateAuxiliaryState = false
        if let archivedCount = delta.archivedCount, self.serverArchivedCount != archivedCount {
            self.serverArchivedCount = archivedCount
            didMutateAuxiliaryState = true
        }
        guard !conversations.isEmpty else {
            Task { await fetchConversations(isBackgroundPoll: true) }
            return
        }
        var byID = Dictionary(conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
        var mutated = false
        for cid in delta.removed {
            if byID.removeValue(forKey: cid) != nil {
                mutated = true
            }
        }
        let decoder = APIClient.sharedDecoder
        let now = Date()
        for (cid, rawData) in delta.upsertedRaw {
            guard !pendingDeleteCascadeIDs.contains(cid),
                  recentlyDeletedIDs[cid] == nil,
                  !cacheManager.isDeletedConversation(cascadeId: cid) else {
                continue
            }
            guard let summary = try? decoder.decode(TrajectorySummary.self, from: rawData) else {
                continue
            }
            if summary.isSubagent {
                if byID.removeValue(forKey: cid) != nil { mutated = true }
                continue
            }
            var item = ConversationItem(id: cid, summary: summary)
            if item.isSubagent {
                if byID.removeValue(forKey: cid) != nil { mutated = true }
                continue
            }
            let existing = byID[cid]
            item = item.withFallbackOrderingMetadata(from: existing)
            let currentT = item.title.trimmingCharacters(in: .whitespacesAndNewlines)
            if currentT.isEmpty || currentT == "未命名会话" {
                if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                    item = item.withTitle(knownTitle)
                } else if let cachedTitle = cacheManager.cachedSessionTitle(for: cid), !cachedTitle.isEmpty {
                    item = item.withTitle(cachedTitle)
                }
            }
            byID[cid] = item
            mutated = true
        }
        guard mutated else { return }
        conversationsListETag = nil
        if syncWarningMessage != nil { clearSyncWarning(); didMutateAuxiliaryState = true }
        if errorMessage != nil { errorMessage = nil; didMutateAuxiliaryState = true }
        if isSyncingLive { isSyncingLive = false; didMutateAuxiliaryState = true }
        if isRetryingSync { isRetryingSync = false; didMutateAuxiliaryState = true }
        let drafts = cacheManager.loadLocalDraftConversations()
        let draftIDs = Set(drafts.map(\.id))
        let nonDraft = applyMuteOverrides(
            applyPinOverrides(
                applyArchiveOverrides(
                    Array(byID.values).filter { !$0.isDraft && !draftIDs.contains($0.id) && !$0.isSubagent },
                    fetchedAt: now
                )
            )
        )
        anchorAndRegisterVisibleFolders(from: nonDraft)
        let sorted = sortItems(drafts + nonDraft)
        let buffered = applyReorderBuffer(sorted: sorted, forceReorder: false)
        // Avoid mixing `withAnimation` with non-animated auxiliary `@Observable` writes in the same frame.
        updateConversationsWithAnimation(buffered, allowAnimation: !didMutateAuxiliaryState)
        lastNetworkFetchCommitAt = CACurrentMediaTime()
        cacheManager.saveConversations(nonDraft)
        GatewayProfileStore.shared.updateActiveSummary(from: nonDraft)
        ActivityManager.shared.syncWithConversations(nonDraft)
        QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraft, isDemo: settings.isDemoMode)
        scheduleActiveTasksAutoPrefetch(from: nonDraft)
    }

    /// Event-driven, rate-limited Top-10 active-task background prefetch:
    /// Keeps active (unread / running / needs-action / error, non-archived) conversations warm
    /// in local CacheManager so opening any active task shows the latest messages immediately
    /// without manual pull-to-refresh or a loading spinner.
    @MainActor
    private func scheduleActiveTasksAutoPrefetch(from items: [ConversationItem]) {
        guard !settings.isDemoMode,
              let baseURL = settings.serverURL,
              !items.isEmpty else {
            return
        }
        let openKeys = ChatSessionStore.shared.activeMountedSessionKeys
        let now = Date()

        // Filter to active non-archived, non-draft, non-subagent tasks using canonical activeTier/isWorking
        let ranked = items
            .filter { item in
                !item.isArchived
                    && !item.isDraft
                    && !item.isSubagent
                    && !openKeys.contains(item.id)
                    && (item.activeTier >= 0 || item.isUnread || item.isWorking || item.status.needsAction || item.status.isError || item.queuedCount > 0)
            }
            .sorted { (a: ConversationItem, b: ConversationItem) -> Bool in
                let pa = Self.prefetchPriority(for: a)
                let pb = Self.prefetchPriority(for: b)
                if pa != pb { return pa > pb }
                return (a.lastModified ?? .distantPast) > (b.lastModified ?? .distantPast)
            }
            .prefix(Self.activePrefetchTopN)

        var candidates: [(item: ConversationItem, sig: String)] = []
        for item in ranked {
            let modStamp = Int((item.lastModified ?? .distantPast).timeIntervalSince1970)
            let sig = "\(item.status.rawValue)|\(item.stepCount)|\(modStamp)|\(item.isUnread ? 1 : 0)|\(item.isWorking ? 1 : 0)|\(item.queuedCount)"
            if activePrefetchLastSig[item.id] == sig {
                continue
            }
            let cooldown = item.isWorking ? Self.activePrefetchCooldownRunning : Self.activePrefetchCooldownIdle
            if let prev = activePrefetchLastAt[item.id], now.timeIntervalSince(prev) < cooldown {
                continue
            }
            if let cached = cacheManager.loadMemoryCachedSession(for: item.id),
               !item.isWorking,
               cached.stepCount >= item.stepCount,
               cached.stepCount > 0,
               !cached.messages.isEmpty,
               (cached.status == "CASCADE_RUN_STATUS_RUNNING") == item.isWorking {
                activePrefetchLastSig[item.id] = sig
                continue
            }
            candidates.append((item, sig))
        }

        guard !candidates.isEmpty else { return }

        // Enqueue without cancelling other cascades' in-flight prefetches so high-frequency events on
        // one running chat never starve or kill background pre-warming of the other Top-10 active chats.
        for entry in candidates {
            if activePrefetchTasksById[entry.item.id] != nil { continue }
            if let existingIdx = activePrefetchQueue.firstIndex(where: { $0.item.id == entry.item.id }) {
                activePrefetchQueue[existingIdx] = entry
            } else {
                activePrefetchQueue.append(entry)
            }
        }
        // Keep queue bounded to current Top-10 priority order
        let candidateRank = Dictionary(uniqueKeysWithValues: candidates.enumerated().map { ($0.element.item.id, $0.offset) })
        activePrefetchQueue.sort { a, b in
            (candidateRank[a.item.id] ?? Int.max) < (candidateRank[b.item.id] ?? Int.max)
        }
        if activePrefetchQueue.count > Self.activePrefetchTopN {
            activePrefetchQueue = Array(activePrefetchQueue.prefix(Self.activePrefetchTopN))
        }

        pumpActivePrefetchQueue(baseURL: baseURL, startEpoch: GatewayRuntimeState.shared.epoch)
    }

    @MainActor
    private func pumpActivePrefetchQueue(baseURL: URL, startEpoch: UInt64) {
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        while activePrefetchTasksById.count < Self.activePrefetchMaxConcurrency,
              !activePrefetchQueue.isEmpty {
            let entry = activePrefetchQueue.removeFirst()
            let cid = entry.item.id
            if activePrefetchTasksById[cid] != nil { continue }
            if ChatSessionStore.shared.activeMountedSessionKeys.contains(cid) { continue }

            let apiClient = self.apiClient
            let cacheManager = self.cacheManager
            let task = Task.detached(priority: .utility) { [weak self, apiClient, cacheManager] in
                guard self != nil else { return }
                defer {
                    Task { @MainActor [weak self] in
                        guard let self else { return }
                        self.activePrefetchTasksById.removeValue(forKey: cid)
                        if let nextURL = self.settings.serverURL,
                           GatewayRuntimeState.shared.epoch == startEpoch {
                            self.pumpActivePrefetchQueue(baseURL: nextURL, startEpoch: startEpoch)
                        }
                    }
                }
                if Task.isCancelled { return }
                let stillOpen = await MainActor.run { ChatSessionStore.shared.activeMountedSessionKeys.contains(cid) }
                if stillOpen { return }

                let existingCached = cacheManager.loadMemoryCachedSession(for: cid)
                let useIncremental = existingCached.map {
                    !$0.hasMore && !$0.messages.isEmpty && ($0.historyEpoch?.isEmpty == false)
                } ?? false

                do {
                    let result = try await apiClient.fetchMessages(
                        cascadeId: cid,
                        limit: 15,
                        offset: nil,
                        afterOffset: useIncremental ? existingCached?.messages.count : nil,
                        knownEpoch: useIncremental ? existingCached?.historyEpoch : nil,
                        baseURL: baseURL
                    )
                    guard !Task.isCancelled else { return }
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }

                    var mergedMessages = result.messages
                    var mergedHasMore = result.hasMore
                    var mergedNextOffset = result.nextOffset
                    if result.incremental, !result.truncated, let existing = existingCached, !existing.messages.isEmpty {
                        var combined = existing.messages
                        var indexById: [String: Int] = [:]
                        for (i, m) in combined.enumerated() { indexById[m.id] = i }
                        for incoming in result.messages {
                            if let idx = indexById[incoming.id] {
                                combined[idx] = incoming
                            } else {
                                indexById[incoming.id] = combined.count
                                combined.append(incoming)
                            }
                        }
                        mergedMessages = combined
                        mergedHasMore = existing.hasMore
                        mergedNextOffset = existing.nextOffset
                    } else if let existing = existingCached,
                              !result.truncated,
                              existing.messages.count > result.messages.count,
                              !result.messages.isEmpty {
                        var combined = existing.messages
                        var indexById: [String: Int] = [:]
                        for (i, m) in combined.enumerated() { indexById[m.id] = i }
                        for incoming in result.messages {
                            if let idx = indexById[incoming.id] {
                                combined[idx] = incoming
                            } else {
                                indexById[incoming.id] = combined.count
                                combined.append(incoming)
                            }
                        }
                        mergedMessages = combined
                        mergedHasMore = existing.hasMore
                        mergedNextOffset = existing.nextOffset
                    }

                    let session = CachedChatSession(
                        cascadeId: cid,
                        status: result.status,
                        duration: result.duration,
                        stepCount: result.totalSteps,
                        totalTools: result.totalTools,
                        hasMore: mergedHasMore,
                        nextOffset: mergedNextOffset,
                        messages: mergedMessages,
                        turnOutline: result.turnOutline ?? existingCached?.turnOutline,
                        title: result.title ?? entry.item.title,
                        cascadeConfigRaw: result.cascadeConfigRaw ?? existingCached?.cascadeConfigRaw,
                        canProceed: result.canProceed,
                        proceedArtifactUri: result.proceedArtifactUri,
                        pendingInteraction: result.pendingInteraction,
                        queuedMessages: result.queuedMessages,
                        runningTasks: result.runningTasks,
                        subagents: result.subagents ?? existingCached?.subagents,
                        contextMeter: result.contextMeter ?? existingCached?.contextMeter,
                        activeFocus: result.activeFocus,
                        activeFocusStartedAt: result.activeFocusStartedAt,
                        activePlan: result.activePlan,
                        swarmBrief: result.swarm,
                        hasGitChanges: existingCached?.hasGitChanges,
                        hasUncommittedFiles: existingCached?.hasUncommittedFiles,
                        gitChipLabel: existingCached?.gitChipLabel,
                        hasSessionChanges: existingCached?.hasSessionChanges,
                        workspaceName: entry.item.workspaceName,
                        branchOrigin: result.branchOrigin ?? ((result.totalSteps > 0 || !result.messages.isEmpty) ? nil : existingCached?.branchOrigin),
                        sideQuestions: result.sideQuestions ?? existingCached?.sideQuestions,
                        historyEpoch: result.historyEpoch ?? existingCached?.historyEpoch,
                        savedAt: Date()
                    )
                    cacheManager.saveSession(session)
                    await MainActor.run { [weak self] in
                        self?.activePrefetchLastAt[cid] = Date()
                        self?.activePrefetchLastSig[cid] = entry.sig
                    }
                } catch {
                    await MainActor.run { [weak self] in
                        self?.activePrefetchLastAt[cid] = Date()
                    }
                }
            }
            activePrefetchTasksById[cid] = task
        }
    }

    private static func prefetchPriority(for item: ConversationItem) -> Int {
        if item.activeTier >= 0 {
            return max(1, 5 - item.activeTier)
        }
        if item.status.needsAction { return 5 }
        if item.isWorking { return 4 }
        if item.status.isError { return 3 }
        if item.isUnread { return 2 }
        if item.queuedCount > 0 { return 1 }
        return 0
    }

    @MainActor
    public func resetForGatewaySwitch() {
        stopAutoRefresh()
        for task in activePrefetchTasksById.values { task.cancel() }
        activePrefetchTasksById.removeAll()
        activePrefetchQueue.removeAll()
        activePrefetchLastAt.removeAll()
        activePrefetchLastSig.removeAll()
        contentSearchTask?.cancel()
        contentSearchTask = nil
        cancelArchiveAutoExit()

        conversations = []
        conversationsListETag = nil
        conversationsFetchSeq = 0
        lastAppliedFetchSeq = 0
        lastNetworkFetchCommitAt = 0
        serverArchivedCount = nil
        archivedPageItems = []
        archivedTotalCount = 0
        archivedHasMore = false
        archivedNextOffset = 0
        archivedLoadedQuery = ""
        archivedCompletedQuery = ""
        isLoadingArchivedPage = false
        archivedErrorMessage = nil
        archivedFetchTask?.cancel()
        archivedFetchTask = nil
        archivedSearchDebounceTask?.cancel()
        archivedSearchDebounceTask = nil
        lastAuxPrefsSyncAt = .distantPast
        clearSyncWarning()
        searchQuery = ""
        contentHits = []
        isSearchingContent = false
        selectedWorkspaceFilter = nil
        expandedBranchParentIDs.removeAll()
        searchCollapsedBranchParentIDs.removeAll()
        manuallyCollapsedActionBranchParentIDs.removeAll()
        loadWorkspaceFolderPreferences()
        pendingDeleteCascadeIDs.removeAll()
        recentlyDeletedIDs.removeAll()
        pendingArchiveStates.removeAll()
        recentlyArchivedStates.removeAll()
        pendingPinStates.removeAll()
        pendingMuteStates.removeAll()

        errorMessage = nil
        isLoading = false
        quotaResponse = nil
        tokenHistory = nil
        TokenHistoryCache.shared.clear()
        isLoadingTokenHistory = false
        globalBackgroundTasks = []
        lastCompatRefresh = .distantPast
        isRefreshingCompat = false
        accountSwitchCompatTask?.cancel()
        accountSwitchCompatTask = nil
        lastQuotaFetchTime = .distantPast
        lastObservedAccountEmail = nil
        lastTokenHistoryFetchTime = .distantPast
        lastTokenHistorySessionKey = nil
        lastResumeTime = .distantPast
        lastNotifiedRouteURL = normalizedCurrentRouteURL()
        ModelCatalogStore.shared.resetForGatewaySwitch()

        reloadFromCache()
        if settings.isPaired {
            startAutoRefresh()
            Task { @MainActor [weak self] in
                guard let self else { return }
                let epoch = GatewayRuntimeState.shared.epoch
                await ConnectionManager.shared.probeEndpoints()
                guard GatewayRuntimeState.shared.epoch == epoch else { return }
                await self.fetchConversations(isBackgroundPoll: !self.conversations.isEmpty)
                guard GatewayRuntimeState.shared.epoch == epoch else { return }
                await self.fetchQuotas(force: true)
            }
        }
    }
    
    @MainActor
    public func dismissAttention(for item: ConversationItem, kind: String? = nil, restore: Bool = false) async {
        guard settings.isPaired, let url = settings.serverURL else { return }
        let resolvedKind = kind ?? (item.status.isError ? "error" : "all")
        let ok = await apiClient.dismissAttention(
            cascadeId: item.id,
            kind: resolvedKind,
            totalSteps: item.stepCount,
            restore: restore,
            baseURL: url
        )
        if ok {
            conversationsListETag = nil
            await fetchConversations(isBackgroundPoll: true)
        }
    }

    @MainActor
    public func retrySync() async {
        guard !isRetryingSync else { return }
        isRetryingSync = true
        isSyncingLive = true
        defer { isRetryingSync = false }
        _ = await ConnectionManager.shared.probeEndpoints()
        conversationsListETag = nil
        await fetchConversations(isBackgroundPoll: false)
    }

    @MainActor
    public func refreshAfterReturningFromChat(cascadeId: String?) async {
        guard settings.isPaired else { return }
        let targetId = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let missingTarget = !targetId.isEmpty && !conversations.contains(where: { $0.id == targetId })
        // When the app woke directly into ChatView from a Dynamic Island / notification deep link,
        // `resumeActive()` was skipped while `navigationPath` was non-empty; re-probe LAN/route
        // before refreshing the list so a background-staled socket cannot drop the new session.
        if !settings.isDemoMode && (missingTarget || Date().timeIntervalSince(lastResumeTime) > 15.0) {
            lastResumeTime = Date()
            ConnectionManager.shared.ensureStarted()
            ConnectionManager.shared.noteForegroundResume()
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(timeout: 0.65)
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            }
        }
        await fetchConversations(isBackgroundPoll: true, bypassETag: missingTarget)
    }

    @MainActor
    public func fetchConversations(isBackgroundPoll: Bool = false, bypassETag: Bool = false) async {
        if conversations.isEmpty {
            let drafts = cacheManager.loadLocalDraftConversations()
            let cached = cacheManager.loadConversations().filter { !$0.isSubagent && !$0.isDraft }
            let draftIds = Set(drafts.map(\.id))
            let nonDraftCached = cached.filter { !draftIds.contains($0.id) }
            if !nonDraftCached.isEmpty || !drafts.isEmpty {
                self.conversations = sortItems(drafts + nonDraftCached)
                self.cacheManager.prewarmSessions(for: nonDraftCached.prefix(15).map(\.id))
            }
        }
        
        guard settings.isPaired else {
            return
        }
        
        guard let url = settings.serverURL else {
            if conversations.isEmpty {
                self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            }
            return
        }
        
        if !isBackgroundPoll && conversations.isEmpty {
            self.isLoading = true
        } else if !conversations.isEmpty {
            self.isSyncingLive = true
        }
        if !isBackgroundPoll {
            self.errorMessage = nil
        }
        
        // 升级自检与云端会话开关随列表刷新（仅在 HTTP 200 且上游已连接后才进入 30 秒冷却，避免启动空窗/抖动锁死状态）
        if !isRefreshingCompat && Date().timeIntervalSince(lastCompatRefresh) > 30 {
            isRefreshingCompat = true
            let compatEpoch = GatewayRuntimeState.shared.epoch
            Task { @MainActor [weak self] in
                guard let self else { return }
                defer { self.isRefreshingCompat = false }
                let connected = await self.apiClient.refreshGatewayCompat(baseURL: url)
                if connected && GatewayRuntimeState.shared.epoch == compatEpoch {
                    self.lastCompatRefresh = Date()
                }
            }
        }
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        conversationsFetchSeq &+= 1
        let fetchSeq = conversationsFetchSeq
        let fetchStartedAt = Date()
        let shouldSyncAuxPrefs = !isBackgroundPoll
            || Date().timeIntervalSince(lastAuxPrefsSyncAt) >= Self.backgroundAuxSyncMinInterval
        do {
            // Sync order prefs only on foreground/explicit refresh or every 5 min during silent background polls.
            if shouldSyncAuxPrefs {
                lastAuxPrefsSyncAt = fetchStartedAt
                Task { @MainActor [weak self] in
                    await self?.syncConversationOrderPrefsFromGateway(baseURL: url)
                }
            }
            let fetchResult = try await apiClient.fetchConversationsConditional(
                baseURL: url,
                ifNoneMatch: (bypassETag || conversations.isEmpty) ? nil : conversationsListETag,
                excludeArchived: !settings.isDemoMode
            )
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            guard fetchSeq >= lastAppliedFetchSeq else { return }
            var didMutateAuxiliaryState = false
            let wasSyncVisible = self.isSyncingLive || self.isRetryingSync || self.syncWarningMessage != nil
            if self.isSyncingLive { self.isSyncingLive = false; didMutateAuxiliaryState = true }
            if self.isRetryingSync { self.isRetryingSync = false; didMutateAuxiliaryState = true }
            let items: [ConversationItem]
            switch fetchResult {
            case .notModified(let etag, let archivedCount):
                lastAppliedFetchSeq = fetchSeq
                if let etag { conversationsListETag = etag }
                if let archivedCount, self.serverArchivedCount != archivedCount { self.serverArchivedCount = archivedCount }
                if self.syncWarningMessage != nil { self.clearSyncWarning() }
                if self.errorMessage != nil { self.errorMessage = nil }
                if self.isLoading { self.isLoading = false }
                self.triggerJustSyncedPillIfNeeded(wasVisible: wasSyncVisible)
                if shouldSyncAuxPrefs {
                    refreshAuxiliaryHomeData(baseURL: settings.serverURL ?? url)
                }
                return
            case .loaded(let loadedItems, let etag, let partialNodes, let archivedCount):
                lastAppliedFetchSeq = fetchSeq
                conversationsListETag = etag
                if let archivedCount {
                    if self.serverArchivedCount != archivedCount {
                        self.serverArchivedCount = archivedCount
                        didMutateAuxiliaryState = true
                    }
                } else {
                    // Full 200 payload without archivedCount means Demo Mode or legacy gateway (<= v1.3.2).
                    if self.serverArchivedCount != nil { self.serverArchivedCount = nil; didMutateAuxiliaryState = true }
                    if self.archivedErrorMessage != nil { self.archivedErrorMessage = nil }
                    if self.archivedHasMore { self.archivedHasMore = false }
                    if !self.archivedCompletedQuery.isEmpty { self.archivedCompletedQuery = "" }
                }
                items = loadedItems
                if !partialNodes.isEmpty {
                    let msg = String(localized: "部分节点响应较慢（\(partialNodes.joined(separator: ", "))），列表可能不完整")
                    self.resetSyncWarningLaunchOnly()
                    if self.syncWarningMessage != msg { self.syncWarningMessage = msg; didMutateAuxiliaryState = true }
                } else {
                    if self.syncWarningMessage != nil { self.clearSyncWarning(); didMutateAuxiliaryState = true }
                    if wasSyncVisible { didMutateAuxiliaryState = true }
                    self.triggerJustSyncedPillIfNeeded(wasVisible: wasSyncVisible)
                }
            }
            purgeExpiredTombstones()
            let deletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
            let cleaned = items.filter { item in
                !item.isSubagent &&
                !item.isDraft &&
                !self.pendingDeleteCascadeIDs.contains(item.id) &&
                (self.recentlyDeletedIDs[item.id] == nil) &&
                !deletedIDs.contains(item.id)
            }
            let existingMap = Dictionary(self.conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
            let enriched = cleaned.map { summary -> ConversationItem in
                let existing = existingMap[summary.id]
                let item = summary.withFallbackOrderingMetadata(from: existing)
                let currentT = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                if currentT.isEmpty || currentT == "未命名会话" {
                    if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                        return item.withTitle(knownTitle)
                    }
                    if let cachedTitle = self.cacheManager.cachedSessionTitle(for: item.id), !cachedTitle.isEmpty {
                        return item.withTitle(cachedTitle)
                    }
                }
                return item
            }
            let drafts = cacheManager.loadLocalDraftConversations()
            let draftIds = Set(drafts.map(\.id))
            let nonDraftEnriched = applyMuteOverrides(
                applyPinOverrides(
                    applyArchiveOverrides(
                        enriched.filter { !draftIds.contains($0.id) && !$0.isDraft },
                        fetchedAt: fetchStartedAt
                    )
                )
            )
            anchorAndRegisterVisibleFolders(from: nonDraftEnriched)
            cacheManager.reconcilePinnedConversations(from: nonDraftEnriched)
            let sorted = sortItems(drafts + nonDraftEnriched)
            let all = applyReorderBuffer(sorted: sorted, forceReorder: !isBackgroundPoll || bypassETag)
            let wasLoading = self.isLoading
            if self.isLoading { self.isLoading = false }
            // Keep `conversations` in the same non-animated transaction when loading/sync flags also changed
            // so `ConversationListView`'s NavigationStack never processes split animated + non-animated passes.
            updateConversationsWithAnimation(all, allowAnimation: !didMutateAuxiliaryState && !wasLoading)
            lastNetworkFetchCommitAt = CACurrentMediaTime()
            cacheManager.saveConversations(nonDraftEnriched)
            cacheManager.prewarmSessions(for: all.prefix(15).map(\.id))
            GatewayProfileStore.shared.updateActiveSummary(from: nonDraftEnriched)
            ActivityManager.shared.syncWithConversations(nonDraftEnriched)
            QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraftEnriched, isDemo: settings.isDemoMode)
            scheduleActiveTasksAutoPrefetch(from: nonDraftEnriched)
            if self.selectedWorkspaceFilter == .archived && self.serverArchivedCount != nil && !isBackgroundPoll {
                Task { @MainActor [weak self] in
                    await self?.loadArchivedConversationsPage(reset: true)
                }
            }
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Auto-failover: if current endpoint failed, probe candidate endpoints and retry once with alternative
            if let elected = await ConnectionManager.shared.probeEndpoints(),
               GatewayRuntimeState.shared.epoch == startEpoch,
               let retryURL = URL(string: elected), retryURL != url {
                do {
                    let retryStartedAt = Date()
                    let retryResult = try await apiClient.fetchConversationsConditional(
                        baseURL: retryURL,
                        ifNoneMatch: nil,
                        excludeArchived: !settings.isDemoMode
                    )
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    guard fetchSeq >= lastAppliedFetchSeq else { return }
                    lastAppliedFetchSeq = fetchSeq
                    let items: [ConversationItem]
                    var retryPartialNodes: [String] = []
                    switch retryResult {
                    case .loaded(let loadedItems, let etag, let partialNodes, let archivedCount):
                        self.conversationsListETag = etag
                        retryPartialNodes = partialNodes
                        if let archivedCount {
                            self.serverArchivedCount = archivedCount
                        } else {
                            self.serverArchivedCount = nil
                            self.archivedErrorMessage = nil
                            self.archivedHasMore = false
                            self.archivedCompletedQuery = ""
                        }
                        items = loadedItems
                    case .notModified(let etag, let archivedCount):
                        if let etag { self.conversationsListETag = etag }
                        if let archivedCount { self.serverArchivedCount = archivedCount }
                        items = self.conversations
                    }
                    purgeExpiredTombstones()
                    let retryDeletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
                    let cleaned = items.filter { item in
                        !item.isSubagent &&
                        !item.isDraft &&
                        !self.pendingDeleteCascadeIDs.contains(item.id) &&
                        (self.recentlyDeletedIDs[item.id] == nil) &&
                        !retryDeletedIDs.contains(item.id)
                    }
                    let existingMap = Dictionary(self.conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
                    let enriched = cleaned.map { summary -> ConversationItem in
                        let existing = existingMap[summary.id]
                        let item = summary.withFallbackOrderingMetadata(from: existing)
                        let currentT = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                        if currentT.isEmpty || currentT == "未命名会话" {
                            if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                                return item.withTitle(knownTitle)
                            }
                            if let cachedTitle = self.cacheManager.cachedSessionTitle(for: item.id), !cachedTitle.isEmpty {
                                return item.withTitle(cachedTitle)
                            }
                        }
                        return item
                    }
                    let drafts = cacheManager.loadLocalDraftConversations()
                    let draftIds = Set(drafts.map(\.id))
                    let nonDraftEnriched = applyMuteOverrides(
                        applyPinOverrides(
                            applyArchiveOverrides(
                                enriched.filter { !draftIds.contains($0.id) && !$0.isDraft },
                                fetchedAt: retryStartedAt
                            )
                        )
                    )
                    anchorAndRegisterVisibleFolders(from: nonDraftEnriched)
                    let all = drafts + nonDraftEnriched
                    let buffered = applyReorderBuffer(sorted: sortItems(all), forceReorder: !isBackgroundPoll || bypassETag)
                    updateConversationsWithAnimation(buffered)
                    lastNetworkFetchCommitAt = CACurrentMediaTime()
                    cacheManager.saveConversations(nonDraftEnriched)
                    cacheManager.prewarmSessions(for: all.prefix(15).map(\.id))
                    GatewayProfileStore.shared.updateActiveSummary(from: nonDraftEnriched)
                    ActivityManager.shared.syncWithConversations(nonDraftEnriched)
                    QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraftEnriched, isDemo: settings.isDemoMode)
                    scheduleActiveTasksAutoPrefetch(from: nonDraftEnriched)
                    self.isLoading = false
                    let wasRetryVisible = self.isSyncingLive || self.isRetryingSync || self.syncWarningMessage != nil
                    self.isSyncingLive = false
                    self.isRetryingSync = false
                    self.errorMessage = nil
                    if !retryPartialNodes.isEmpty {
                        self.resetSyncWarningLaunchOnly()
                        self.syncWarningMessage = String(localized: "部分节点响应较慢（\(retryPartialNodes.joined(separator: ", "))），列表可能不完整")
                    } else {
                        self.clearSyncWarning()
                        self.triggerJustSyncedPillIfNeeded(wasVisible: wasRetryVisible)
                    }
                    self.lastNotifiedRouteURL = self.normalizedCurrentRouteURL()
                    self.eventsClient.reconnect(onlyIfStarted: true)
                    self.refreshAuxiliaryHomeData(baseURL: retryURL)
                    return
                } catch {
                    // Fallthrough to standard error handling
                }
            }
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            if ChatViewModel.isCancellationError(error) {
                self.isLoading = false
                self.isSyncingLive = false
                self.isRetryingSync = false
                return
            }
            if conversations.isEmpty {
                self.errorMessage = error.localizedDescription
            } else {
                self.handleCachedSyncFailure(error: error, startEpoch: startEpoch)
            }
            self.isLoading = false
            self.isSyncingLive = false
            self.isRetryingSync = false
            return
        }
        
        refreshAuxiliaryHomeData(baseURL: settings.serverURL ?? url)
    }

    /// Concurrently refreshes secondary home bar data (quota, background tasks, model catalog) without
    /// blocking pull-to-refresh retraction after the conversation list has already updated.
    @MainActor
    private func refreshAuxiliaryHomeData(baseURL: URL) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            async let quotas: Void = self.fetchQuotas()
            async let tasks: Void = self.fetchGlobalBackgroundTasks()
            async let catalog: Void = ModelCatalogStore.shared.refreshIfNeeded(settings: self.settings, baseURL: baseURL)
            _ = await (quotas, tasks, catalog)
        }
    }

    @MainActor
    public func updateGlobalBackgroundTasks(_ tasks: [GlobalBackgroundTaskItem]) {
        let wasEmpty = self.globalBackgroundTasks.isEmpty
        let isNowEmpty = tasks.isEmpty
        if wasEmpty != isNowEmpty {
            withAnimation(.spring(response: 0.42, dampingFraction: 0.72)) {
                self.globalBackgroundTasks = tasks
            }
        } else {
            self.globalBackgroundTasks = tasks
        }
    }

    @MainActor
    public func fetchGlobalBackgroundTasks() async {
        guard settings.isPaired, let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        if let tasks = try? await apiClient.fetchGlobalBackgroundTasks(baseURL: url),
           GatewayRuntimeState.shared.epoch == startEpoch {
            updateGlobalBackgroundTasks(tasks)
        }
    }
    
    private var lastQuotaFetchTime: Date = .distantPast
    private var lastObservedAccountEmail: String? = nil
    private let quotaRefreshInterval: TimeInterval = 300 // 5 minutes

    @MainActor
    private func observeQuotaAccountChange(_ response: CockpitQuotaResponse?, baseURL: URL) {
        let email = response?.currentAccount?.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        guard !email.isEmpty else { return }
        let prev = lastObservedAccountEmail
        lastObservedAccountEmail = email
        if let prev, prev != email {
            Task { @MainActor [weak self] in
                guard let self else { return }
                await ModelCatalogStore.shared.refresh(settings: self.settings, baseURL: baseURL, force: true)
            }
        }
    }
    
    @MainActor
    public func fetchQuotas(force: Bool = false) async {
        guard settings.isPaired else { return }
        let now = Date()
        if !force && now.timeIntervalSince(lastQuotaFetchTime) < quotaRefreshInterval && quotaResponse != nil {
            return
        }
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            let fetched = try await apiClient.fetchCockpitQuotas(baseURL: url)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            self.quotaResponse = fetched
            self.lastQuotaFetchTime = now
            publishQuotaToWidget()
            observeQuotaAccountChange(fetched, baseURL: url)
        } catch {
            // Silently ignore quota fetch error to not disturb chat list
        }
    }

    @MainActor
    public func publishQuotaToWidget() {
        ModelPickerQuotaCache.shared.account = quotaResponse?.currentAccount
        settings.syncWidgetConfiguration(reloadWidget: false)
        let emailMasked = UserDefaults.standard.bool(forKey: "cockpit_email_masked")
        QuotaWidgetStore.shared.publishFromApp(
            response: quotaResponse,
            preferredBucket: settings.selectedQuotaBucket,
            paceCursorEnabled: settings.shouldShowWeeklyPaceCursor,
            isEmailMasked: emailMasked,
            isDemo: settings.isDemoMode
        )
    }

    private var lastTokenHistoryFetchTime: Date = .distantPast
    private var lastTokenHistorySessionKey: String? = nil
    /// Short 15-second client cooldown aligned with gateway's 15s incremental ledger cache,
    /// so entering Token History renders cached numbers immediately and rolls smoothly to fresh data.
    private let tokenHistoryRefreshInterval: TimeInterval = 15

    @MainActor
    public func fetchTokenHistory(force: Bool = false) async {
        guard settings.isPaired else { return }
        guard !isLoadingTokenHistory else { return }
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let sessionKey = settings.isDemoMode ? "demo" : (settings.deviceToken ?? "")
        let now = Date()

        // Hydrate cached snapshot on cold start so numbers appear immediately and roll once fresh data arrives.
        var didHydrateFromCache = false
        if tokenHistory == nil && !settings.isDemoMode {
            if let memCached = TokenHistoryCache.shared.history,
               TokenHistoryCache.shared.matchesSessionKey(url.absoluteString) {
                self.tokenHistory = memCached
                didHydrateFromCache = true
            } else if let diskCached = CacheManager.shared.loadTokenHistory() {
                self.tokenHistory = diskCached
                TokenHistoryCache.shared.update(diskCached, sessionKey: url.absoluteString)
                didHydrateFromCache = true
            }
        }

        if !force && tokenHistory != nil && lastTokenHistorySessionKey == sessionKey {
            let elapsed = now.timeIntervalSince(lastTokenHistoryFetchTime)
            if elapsed >= 0 && elapsed < tokenHistoryRefreshInterval {
                return
            }
        }
        isLoadingTokenHistory = true
        defer { isLoadingTokenHistory = false }
        if didHydrateFromCache {
            // Allow SwiftUI to commit the hydrated baseline frame before applying fresh values so odometer rolls cleanly.
            try? await Task.sleep(nanoseconds: 60_000_000)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        }
        do {
            let fetched = try await apiClient.fetchTokenHistory(baseURL: url, force: force)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            self.tokenHistory = fetched
            TokenHistoryCache.shared.update(fetched, sessionKey: url.absoluteString)
            if !settings.isDemoMode {
                CacheManager.shared.saveTokenHistory(fetched)
            }
            self.lastTokenHistoryFetchTime = Date()
            self.lastTokenHistorySessionKey = sessionKey
        } catch {
            // Silently ignore token history error
        }
    }
    
    @MainActor
    public func switchCockpitAccount(id: String) async throws {
        guard let url = settings.serverURL else { return }
        try await apiClient.switchCockpitAccount(baseURL: url, accountId: id)
        await fetchQuotas(force: true)
        await ModelCatalogStore.shared.refresh(settings: settings, baseURL: url, force: true)
    }

    @MainActor
    public func claimBankedQuotaReset(resetId: String, requestId: String) async throws -> CockpitQuotaResponse {
        guard let url = settings.serverURL else {
            throw APIError.invalidURL
        }
        let updated = try await apiClient.claimBankedQuotaReset(baseURL: url, resetId: resetId, requestId: requestId)
        self.quotaResponse = updated
        self.lastQuotaFetchTime = Date()
        publishQuotaToWidget()
        Task {
            await ModelCatalogStore.shared.refresh(settings: settings, baseURL: url, force: true)
        }
        return updated
    }
    
    private var isLazyRefreshingQuotas: Bool = false

    @MainActor
    public func lazyRefreshCockpitQuotas() async {
        guard !isLazyRefreshingQuotas else { return }
        isLazyRefreshingQuotas = true
        defer { isLazyRefreshingQuotas = false }
        try? await refreshCockpitQuotas(lazy: true)
    }

    @MainActor
    public func refreshCockpitQuotas(lazy: Bool = false) async throws {
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let initialUpdatedAt = self.quotaResponse?.updatedAt ?? 0
        
        // 1. Trigger backup refresh on gateway (lazy respects 10-min cooldown; manual runs immediately)
        let directRes = try? await apiClient.refreshCockpitQuotas(baseURL: url, lazy: lazy)
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        if let direct = directRes {
            self.quotaResponse = direct
            self.lastQuotaFetchTime = Date()
            publishQuotaToWidget()
            // New gateways explicitly return refresh_status; stop immediately unless still in flight.
            if let status = direct.refreshStatus {
                if status != "in_flight" {
                    return
                }
            } else if direct.updatedAt > initialUpdatedAt {
                return
            }
        } else if lazy {
            return
        }
        
        // 2. Poll for updated data if background serial refresh across backup accounts takes > 10s
        let startTime = Date()
        let maxPollSec: TimeInterval = lazy ? 35 : 90
        while Date().timeIntervalSince(startTime) < maxPollSec {
            try await Task.sleep(nanoseconds: 1_500_000_000)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            if let res = try? await apiClient.fetchCockpitQuotas(baseURL: url) {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if res.updatedAt > initialUpdatedAt {
                    self.quotaResponse = res
                    self.lastQuotaFetchTime = Date()
                    publishQuotaToWidget()
                    return
                }
            }
        }
        
        // Final fallback fetch
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        if let res = try? await apiClient.fetchCockpitQuotas(baseURL: url) {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            self.quotaResponse = res
            self.lastQuotaFetchTime = Date()
            publishQuotaToWidget()
        }
    }
    
    private func markReorderedNow() {
        lastReorderUptime = ProcessInfo.processInfo.systemUptime
        pendingReorderTask?.cancel()
        pendingReorderTask = nil
    }

    private static func hasNewUrgentConversationOrGroup(
        previous: [ConversationItem],
        sorted: [ConversationItem]
    ) -> Bool {
        let prevActionIDs = Set(previous.filter { $0.status.needsAction }.map(\.id))
        if sorted.contains(where: { $0.status.needsAction && !prevActionIDs.contains($0.id) }) {
            return true
        }
        let prevWorkingIDs = Set(previous.filter { isActivelyWorking($0) }.map(\.id))
        if sorted.contains(where: { isActivelyWorking($0) && !prevWorkingIDs.contains($0.id) }) {
            return true
        }
        let prevGroups = groupForSorting(previous)
        let prevActionRoots = Set(
            prevGroups
                .filter { $0.root.status.needsAction || $0.branches.contains(where: { $0.status.needsAction }) }
                .map(\.root.id)
        )
        let prevWorkingRoots = Set(
            prevGroups
                .filter { isActivelyWorking($0.root) || $0.branches.contains(where: { isActivelyWorking($0) }) }
                .map(\.root.id)
        )
        let sortedGroups = groupForSorting(sorted)
        return sortedGroups.contains { g in
            let hasAction = g.root.status.needsAction || g.branches.contains(where: { $0.status.needsAction })
            let isWorking = isActivelyWorking(g.root) || g.branches.contains(where: { isActivelyWorking($0) })
            return (hasAction && !prevActionRoots.contains(g.root.id))
                || (isWorking && !prevWorkingRoots.contains(g.root.id))
        }
    }

    private static func bufferGroupReorderDuringCooldown(
        previous: [ConversationItem],
        sorted: [ConversationItem]
    ) -> [ConversationItem] {
        let sortedGroups = groupForSorting(sorted)
        let sortedByRootID = Dictionary(sortedGroups.map { ($0.root.id, $0) }, uniquingKeysWith: { first, _ in first })
        let prevRootIDs = groupForSorting(previous).map(\.root.id)
        let prevRootIDSet = Set(prevRootIDs)
        let preserved = prevRootIDs.compactMap { sortedByRootID[$0] }
        let added = sortedGroups.filter { !prevRootIDSet.contains($0.root.id) }

        func groupHasAction(_ g: BranchGroup) -> Bool {
            g.root.status.needsAction || g.branches.contains(where: { $0.status.needsAction })
        }

        func groupIsWorking(_ g: BranchGroup) -> Bool {
            !groupHasAction(g) && (isActivelyWorking(g.root) || g.branches.contains(where: { isActivelyWorking($0) }))
        }

        let orderedGroups =
            (added.filter { $0.root.isPinned } + preserved.filter { $0.root.isPinned }) +
            (added.filter { !$0.root.isPinned && groupHasAction($0) } + preserved.filter { !$0.root.isPinned && groupHasAction($0) }) +
            (added.filter { !$0.root.isPinned && groupIsWorking($0) } + preserved.filter { !$0.root.isPinned && groupIsWorking($0) }) +
            (added.filter { !$0.root.isPinned && !groupHasAction($0) && !groupIsWorking($0) } +
                preserved.filter { !$0.root.isPinned && !groupHasAction($0) && !groupIsWorking($0) })

        var result: [ConversationItem] = []
        result.reserveCapacity(sorted.count)
        for group in orderedGroups {
            result.append(group.root)
            result.append(contentsOf: group.branches)
        }
        return result
    }

    private func applyReorderBuffer(sorted: [ConversationItem], forceReorder: Bool) -> [ConversationItem] {
        if settings.conversationListOrder != .recentActivity {
            markReorderedNow()
            return sorted
        }
        let now = ProcessInfo.processInfo.systemUptime
        let hasNewUrgent = Self.hasNewUrgentConversationOrGroup(previous: conversations, sorted: sorted)
        if forceReorder || hasNewUrgent || conversations.isEmpty || lastReorderUptime == 0 || (now - lastReorderUptime) >= Self.reorderCooldownSeconds {
            markReorderedNow()
            return sorted
        }

        let buffered = Self.bufferGroupReorderDuringCooldown(previous: conversations, sorted: sorted)

        let orderChanged = buffered.map(\.id) != sorted.map(\.id)
        if orderChanged {
            if pendingReorderTask == nil {
                let remaining = max(0.05, Self.reorderCooldownSeconds - (now - lastReorderUptime))
                pendingReorderTask = Task { [weak self] in
                    try? await Task.sleep(nanoseconds: UInt64(remaining * 1_000_000_000))
                    guard !Task.isCancelled else { return }
                    self?.flushPendingReorder()
                }
            }
        } else {
            pendingReorderTask?.cancel()
            pendingReorderTask = nil
        }
        return buffered
    }

    public func refreshConversationOrder() {
        pendingReorderTask?.cancel()
        flushPendingReorder()
    }

    private func flushPendingReorder() {
        pendingReorderTask = nil
        guard !conversations.isEmpty else { return }
        let sorted = sortItems(conversations)
        lastReorderUptime = ProcessInfo.processInfo.systemUptime
        if sorted.map(\.id) != conversations.map(\.id) {
            updateConversationsWithAnimation(sorted)
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }
    }

    private func updateConversationsWithAnimation(_ newItems: [ConversationItem], allowAnimation: Bool = true) {
        guard self.conversations != newItems else { return }
        let oldIDs = self.conversations.map(\.id)
        let newIDs = newItems.map(\.id)
        if allowAnimation && oldIDs != newIDs && !oldIDs.isEmpty {
            withAnimation(.spring(response: 0.42, dampingFraction: 0.72)) {
                self.conversations = newItems
            }
        } else {
            self.conversations = newItems
        }
    }

    @MainActor
    public func upsertConversation(_ item: ConversationItem) {
        guard !item.isSubagent && !item.isDraft && !pendingDeleteCascadeIDs.contains(item.id) && recentlyDeletedIDs[item.id] == nil else { return }
        var resolved = item.withPinned(cacheManager.isPinned(cascadeId: item.id))
        if let pending = pendingArchiveStates[resolved.id], resolved.isArchived != pending.archived {
            resolved = resolved.withArchived(pending.archived)
        }
        var updated = conversations
        if let idx = updated.firstIndex(where: { $0.id == resolved.id }) {
            updated[idx] = resolved
        } else {
            updated.append(resolved)
        }
        let sorted = sortItems(updated)
        markReorderedNow()
        updateConversationsWithAnimation(sorted)
    }
    
    private func applyPinOverrides(_ items: [ConversationItem]) -> [ConversationItem] {
        guard !pendingPinStates.isEmpty else { return items }
        let now = Date()
        pendingPinStates = pendingPinStates.filter { $0.value.expiresAt > now }
        guard !pendingPinStates.isEmpty else { return items }
        return items.map { item in
            if let override = pendingPinStates[item.id] {
                if item.isPinned == override.pinned {
                    return item
                }
                cacheManager.setPinned(cascadeId: item.id, pinned: override.pinned)
                return item.withPinned(override.pinned)
            }
            return item
        }
    }

    @MainActor
    public func togglePin(item: ConversationItem) {
        guard !item.isSideQuestion else { return }
        let newPinned = cacheManager.togglePin(cascadeId: item.id)
        pendingPinStates[item.id] = (pinned: newPinned, expiresAt: Date().addingTimeInterval(4.0))
        pinnedConversationOrder.removeAll { $0 == item.id }
        if newPinned {
            pinnedConversationOrder.insert(item.id, at: 0)
        }
        savePinnedConversationOrder(syncRemote: true)
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withPinned(newPinned)
            let sorted = sortItems(updated)
            markReorderedNow()
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }
        
        guard let url = settings.serverURL, settings.isPaired else { return }
        Task {
            try? await apiClient.setConversationPinned(cascadeId: item.id, pinned: newPinned, baseURL: url)
        }
    }

    private func applyMuteOverrides(_ items: [ConversationItem]) -> [ConversationItem] {
        guard !pendingMuteStates.isEmpty else { return items }
        let now = Date()
        pendingMuteStates = pendingMuteStates.filter { $0.value.expiresAt > now }
        guard !pendingMuteStates.isEmpty else { return items }
        return items.map { item in
            if let override = pendingMuteStates[item.id] {
                if item.isMuted == override.muted {
                    return item
                }
                return item.withMuted(override.muted)
            }
            return item
        }
    }

    @MainActor
    public func toggleMute(item: ConversationItem) {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let newMuted = !item.isMuted
        let token = UUID()
        pendingMuteStates[item.id] = (muted: newMuted, token: token, expiresAt: Date().addingTimeInterval(4.0))
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withMuted(newMuted)
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = updated
            }
            cacheManager.saveConversations(updated.filter { !$0.isDraft && !$0.isSubagent })
        }
        guard !settings.isDemoMode, let url = settings.serverURL, settings.isPaired else {
            pendingMuteStates.removeValue(forKey: item.id)
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        Task {
            do {
                try await apiClient.setConversationMuted(cascadeId: item.id, muted: newMuted, baseURL: url)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingMuteStates[item.id]?.token == token {
                    self.pendingMuteStates[item.id] = (muted: newMuted, token: token, expiresAt: Date().addingTimeInterval(2.0))
                }
            } catch {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingMuteStates[item.id]?.token == token {
                    self.pendingMuteStates.removeValue(forKey: item.id)
                    if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
                        var reverted = self.conversations
                        reverted[idx] = reverted[idx].withMuted(!newMuted)
                        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                            self.conversations = reverted
                        }
                        self.cacheManager.saveConversations(reverted.filter { !$0.isDraft && !$0.isSubagent })
                    }
                }
            }
        }
    }

    @MainActor
    public func toggleStar(item: ConversationItem) {
        guard !item.isDraft else { return }
        let newStarred = !item.isStarred
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withStarred(newStarred)
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = updated
            }
            cacheManager.saveConversations(updated.filter { !$0.isDraft && !$0.isSubagent })
        }
        guard let url = settings.gatewayURL ?? settings.serverURL, settings.isPaired else { return }
        Task {
            try? await apiClient.setConversationStarred(cascadeId: item.id, starred: newStarred, baseURL: url)
        }
    }

    @MainActor
    public func loadArchivedProjects() async {
        guard let url = settings.serverURL, settings.isPaired else { return }
        isLoadingArchivedProjects = true
        defer { isLoadingArchivedProjects = false }
        if let fetched = try? await apiClient.fetchArchivedProjects(baseURL: url) {
            self.archivedProjects = fetched
        }
    }

    @MainActor
    public func setProjectArchived(projectId: String, archived: Bool) async -> Bool {
        let cleanId = projectId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanId.isEmpty, cleanId != "outside-of-project" else { return false }
        guard let url = settings.serverURL, settings.isPaired else { return false }
        do {
            try await apiClient.setProjectArchived(projectId: cleanId, archived: archived, baseURL: url)
            if archived {
                await loadArchivedProjects()
            } else {
                archivedProjects.removeAll { $0.rawId == cleanId || $0.id == cleanId }
            }
            _ = await ProjectCacheManager.shared.fetchAndCacheProjects()
            await fetchConversations(isBackgroundPoll: false)
            return true
        } catch {
            return false
        }
    }

    @MainActor
    public func moveConversationToProject(item: ConversationItem, targetProjectId: String) async -> Bool {
        guard !item.isDraft && !item.isSideQuestion else { return false }
        guard let url = settings.serverURL, settings.isPaired else { return false }
        do {
            try await apiClient.moveConversationToProject(cascadeId: item.id, projectId: targetProjectId, baseURL: url)
            await fetchConversations(isBackgroundPoll: false)
            return true
        } catch {
            return false
        }
    }

    @MainActor
    public func toggleArchive(item: ConversationItem) {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let willArchive = !item.isArchived
        if willArchive {
            ActivityManager.shared.endActivity(for: item.id, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
            PushNotificationManager.shared.clearDeliveredNotifications(for: item.id, approvalOnly: false)
        }
        let token = UUID()
        pendingArchiveStates[item.id] = (archived: willArchive, token: token)
        recentlyArchivedStates.removeValue(forKey: item.id)

        // Snapshot full state before optimistic mutations so rollback on remote failure restores cleanly.
        let prevConversations = self.conversations
        let prevArchivedPageItems = self.archivedPageItems
        let prevServerArchivedCount = self.serverArchivedCount

        // Update paginated archived store + server count optimistically when active/archive separation is enabled.
        if let currentServerCount = serverArchivedCount {
            serverArchivedCount = max(0, currentServerCount + (willArchive ? 1 : -1))
        }
        if willArchive {
            archivedPageItems.removeAll(where: { $0.id == item.id })
            if serverArchivedCount != nil {
                archivedPageItems.insert(item.withArchived(true), at: 0)
            }
        } else {
            archivedPageItems.removeAll(where: { $0.id == item.id })
        }

        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            if serverArchivedCount != nil && willArchive {
                updated.remove(at: idx)
            } else {
                updated[idx] = updated[idx].withArchived(willArchive)
            }
            let sorted = sortItems(updated)
            markReorderedNow()

            let archiveDeletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
            let remainingArchived = (serverArchivedCount != nil)
                ? !archivedPageItems.isEmpty
                : sorted.contains(where: {
                    !$0.isSubagent &&
                    $0.isArchived &&
                    !self.pendingDeleteCascadeIDs.contains($0.id) &&
                    self.recentlyDeletedIDs[$0.id] == nil &&
                    !archiveDeletedIDs.contains($0.id)
                })
            let shouldAutoExitArchive = !willArchive
                && self.selectedWorkspaceFilter == .archived
                && !remainingArchived
                && (serverArchivedCount ?? 0) == 0

            cancelArchiveAutoExit()
            if shouldAutoExitArchive {
                self.isAutoExitingArchive = true
            }

            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }

            if shouldAutoExitArchive {
                archiveAutoExitTask = Task { @MainActor [weak self] in
                    try? await Task.sleep(for: .milliseconds(320))
                    guard let self, !Task.isCancelled else { return }
                    guard self.selectedWorkspaceFilter == .archived && self.archivedConversations.isEmpty else {
                        self.cancelArchiveAutoExit()
                        return
                    }
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.isAutoExitingArchive = false
                        self.selectedWorkspaceFilter = nil
                    }
                }
            }

            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        } else if !willArchive {
            // Unarchived from paginated archive view (not yet present in active `conversations`).
            var updated = conversations
            updated.append(item.withArchived(false))
            let sorted = sortItems(updated)
            markReorderedNow()
            let shouldAutoExitArchive = self.selectedWorkspaceFilter == .archived
                && self.archivedConversations.isEmpty
                && (serverArchivedCount ?? 0) == 0
            cancelArchiveAutoExit()
            if shouldAutoExitArchive {
                self.isAutoExitingArchive = true
            }
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }
            if shouldAutoExitArchive {
                archiveAutoExitTask = Task { @MainActor [weak self] in
                    try? await Task.sleep(for: .milliseconds(320))
                    guard let self, !Task.isCancelled else { return }
                    guard self.selectedWorkspaceFilter == .archived && self.archivedConversations.isEmpty else {
                        self.cancelArchiveAutoExit()
                        return
                    }
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.isAutoExitingArchive = false
                        self.selectedWorkspaceFilter = nil
                    }
                }
            }
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }

        guard let url = settings.serverURL, settings.isPaired else {
            pendingArchiveStates.removeValue(forKey: item.id)
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        Task {
            do {
                try await apiClient.setConversationArchived(cascadeId: item.id, archived: willArchive, baseURL: url)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingArchiveStates[item.id]?.token == token {
                    self.pendingArchiveStates.removeValue(forKey: item.id)
                    self.recentlyArchivedStates[item.id] = (archived: willArchive, settledAt: Date())
                }
            } catch {
                // Revert optimistic state if remote update fails (only if still on the same gateway)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingArchiveStates[item.id]?.token == token {
                    self.pendingArchiveStates.removeValue(forKey: item.id)
                    self.recentlyArchivedStates.removeValue(forKey: item.id)
                    self.cancelArchiveAutoExit()
                    self.archivedPageItems = prevArchivedPageItems
                    self.serverArchivedCount = prevServerArchivedCount
                    self.markReorderedNow()
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.conversations = prevConversations
                    }
                    self.cacheManager.saveConversations(prevConversations.filter { !$0.isDraft && !$0.isSubagent })
                }
            }
        }
    }
    
    @MainActor
    public func deleteConversation(item: ConversationItem) async {
        if item.isDraft {
            RoamingDraftSyncManager.shared.deleteRemoteDraft(localKey: item.id, reason: "deleted")
            cacheManager.deleteLocalDraftSession(id: item.id)
            cacheManager.clearDraft(key: item.id)
            self.conversations.removeAll(where: { $0.id == item.id })
            NotificationCenter.default.post(name: .conversationDraftDeleted, object: item.id)
            return
        }
        let hadConversationDraft = cacheManager.hasDraft(for: item.id)
        
        guard let url = settings.serverURL else {
            self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            return
        }
        
        // Immediately record tombstone to prevent polling/concurrent responses from reviving it
        pendingDeleteCascadeIDs.insert(item.id)
        recentlyDeletedIDs[item.id] = Date()
        
        let originalConversations = self.conversations
        let originalArchivedPageItems = self.archivedPageItems
        let originalServerArchivedCount = self.serverArchivedCount
        // Optimistic UI removal
        self.conversations.removeAll(where: { $0.id == item.id })
        if item.isArchived {
            self.archivedPageItems.removeAll(where: { $0.id == item.id })
            if let cnt = self.serverArchivedCount {
                self.serverArchivedCount = max(0, cnt - 1)
            }
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            try await apiClient.deleteConversation(cascadeId: item.id, baseURL: url)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Succeeded: commit local tombstone/cache cleanup only after remote deletion succeeds
            // so failed deletes don't hide the conversation for deletedTombstoneTTL or wipe local draft/pin.
            self.pendingDeleteCascadeIDs.remove(item.id)
            self.cacheManager.deleteConversation(cascadeId: item.id)
            if ActivityManager.shared.hasActiveActivity(for: item.id) {
                ActivityManager.shared.endActivity(for: item.id, finalStatus: "CANCELLED")
            }
            if hadConversationDraft {
                RoamingDraftSyncManager.shared.deleteRemoteDraft(localKey: item.id, reason: "deleted")
            }
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Revert on failure
            self.pendingDeleteCascadeIDs.remove(item.id)
            self.recentlyDeletedIDs.removeValue(forKey: item.id)
            let restored = sortItems(originalConversations)
            self.conversations = restored
            self.archivedPageItems = originalArchivedPageItems
            self.serverArchivedCount = originalServerArchivedCount
            self.cacheManager.saveConversations(restored)
            self.errorMessage = String(localized: "删除会话失败: \(error.localizedDescription)")
        }
    }
    
    @MainActor
    public func renameConversation(item: ConversationItem, newTitle: String) async {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let trimmed = newTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        guard trimmed != item.title else { return }
        
        guard let url = settings.serverURL else {
            self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            return
        }
        
        let originalTitle = item.title
        // Optimistic UI update
        if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
            self.conversations[idx] = self.conversations[idx].withTitle(trimmed)
        }
        self.cacheManager.updateConversationTitle(cascadeId: item.id, newTitle: trimmed)
        ActivityManager.shared.updateTitle(cascadeId: item.id, newTitle: trimmed)
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            try await apiClient.renameConversation(cascadeId: item.id, newTitle: trimmed, baseURL: url)
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Revert on failure
            ActivityManager.shared.updateTitle(cascadeId: item.id, newTitle: originalTitle)
            if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
                self.conversations[idx] = self.conversations[idx].withTitle(originalTitle)
            }
            self.cacheManager.updateConversationTitle(cascadeId: item.id, newTitle: originalTitle)
            self.errorMessage = String(localized: "重命名会话失败: \(error.localizedDescription)")
        }
    }
}
