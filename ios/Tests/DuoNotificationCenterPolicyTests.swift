// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/DuoNotificationCenterPolicy.swift ios/Tests/DuoNotificationCenterPolicyTests.swift -o /tmp/duo-notification-center-tests && /tmp/duo-notification-center-tests && rm -f /tmp/duo-notification-center-tests

import Foundation

@main
enum DuoNotificationCenterPolicyTests {
    static func main() {
        testTapBehaviorNormalizationAndRoutingPolicy()
        testCategoryMappingAndBadgeFormatting()
        testReconcileConversationsAndCrossDeviceReadSync()
        testIngestAlertDeduplicationAndDismissalWatermark()
        testMarkAllReadPreservesActiveApprovals()
        testToggleReadAndLocalMarkCascadeRead()
        testPruneTTLAndBoundedCapacity()
        testSearchAndMultiFacetFiltering()
        testHostDeepLinkFilterAndWidgetHostBuckets()
        testNoSynchronousSafeAreaOrObservableReentrancyInListLifecycle()
        print("DuoNotificationCenterPolicyTests passed")
    }

    private static func testTapBehaviorNormalizationAndRoutingPolicy() {
        precondition(DuoNotificationTapBehavior.normalized(nil) == .directToSession)
        precondition(DuoNotificationTapBehavior.normalized("") == .directToSession)
        precondition(DuoNotificationTapBehavior.normalized("unknown") == .directToSession)
        precondition(DuoNotificationTapBehavior.normalized("direct_to_session") == .directToSession)
        precondition(DuoNotificationTapBehavior.normalized(" NOTIFICATION_CENTER ") == .notificationCenter)

        // Duo + notificationCenter + standard tap -> routes to Notification Center
        precondition(
            DuoNotificationFeedEngine.shouldRoutePushTapToNotificationCenter(
                isPhoneDuoHardware: true,
                hasVerticalEdge: false,
                tapBehavior: .notificationCenter,
                isQuickAction: false
            )
        )
        // Standard iPhone / iPad (not Duo and no vertical edge) -> never routes to Duo Notification Center
        precondition(
            !DuoNotificationFeedEngine.shouldRoutePushTapToNotificationCenter(
                isPhoneDuoHardware: false,
                hasVerticalEdge: false,
                tapBehavior: .notificationCenter,
                isQuickAction: false
            )
        )
        // Quick actions (Approve/Deny/Reply/Compact) must bypass Notification Center routing
        precondition(
            !DuoNotificationFeedEngine.shouldRoutePushTapToNotificationCenter(
                isPhoneDuoHardware: true,
                hasVerticalEdge: true,
                tapBehavior: .notificationCenter,
                isQuickAction: true
            )
        )
        // Default directToSession must stay direct even on Duo
        precondition(
            !DuoNotificationFeedEngine.shouldRoutePushTapToNotificationCenter(
                isPhoneDuoHardware: true,
                hasVerticalEdge: true,
                tapBehavior: .directToSession,
                isQuickAction: false
            )
        )
    }

    private static func testCategoryMappingAndBadgeFormatting() {
        precondition(DuoNotificationCategory.from(wsAlertKind: "action") == .approval)
        precondition(DuoNotificationCategory.from(wsAlertKind: "error") == .failed)
        precondition(DuoNotificationCategory.from(wsAlertKind: "done", title: "Context compaction recommended") == .compact)
        precondition(DuoNotificationCategory.from(wsAlertKind: "done", title: "Task Completed") == .completed)
        precondition(DuoNotificationCategory.from(pushCategory: "antigravity_action_high") == .approval)
        precondition(DuoNotificationCategory.from(pushCategory: "antigravity_error") == .failed)
        precondition(DuoNotificationCategory.from(pushCategory: "antigravity_auto_compact") == .compact)
        precondition(DuoNotificationCategory.from(pushCategory: "quota_alert") == .quota)

        precondition(DuoNotificationFeedEngine.badgeText(for: 0) == nil)
        precondition(DuoNotificationFeedEngine.badgeText(for: -2) == nil)
        precondition(DuoNotificationFeedEngine.badgeText(for: 1) == "1")
        precondition(DuoNotificationFeedEngine.badgeText(for: 99) == "99")
        precondition(DuoNotificationFeedEngine.badgeText(for: 100) == "99+")
    }

    private static func testReconcileConversationsAndCrossDeviceReadSync() {
        let now = Date(timeIntervalSince1970: 1_760_000_000)
        var state = DuoNotificationFeedState()

        let initialSnapshots: [DuoConversationSnapshot] = [
            DuoConversationSnapshot(
                id: "cas-approval",
                title: "Canary rollout",
                workspaceName: "Deploy",
                needsAction: true,
                isError: false,
                isWorking: false,
                isUnread: false,
                isArchived: false,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: now.addingTimeInterval(-60),
                lastUserViewDate: nil,
                stepCount: 3
            ),
            DuoConversationSnapshot(
                id: "cas-done",
                title: "Upload refactor",
                workspaceName: "Mobile",
                needsAction: false,
                isError: false,
                isWorking: false,
                isUnread: true,
                isArchived: false,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: now.addingTimeInterval(-120),
                lastUserViewDate: nil,
                stepCount: 12
            ),
            DuoConversationSnapshot(
                id: "cas-archived",
                title: "Old chat",
                workspaceName: "Legacy",
                needsAction: false,
                isError: false,
                isWorking: false,
                isUnread: true,
                isArchived: true,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: now.addingTimeInterval(-10),
                lastUserViewDate: nil,
                stepCount: 5
            )
        ]

        DuoNotificationFeedEngine.reconcileConversations(
            into: &state,
            snapshots: initialSnapshots,
            activeGatewayId: "gw-1",
            activeHostLabel: "Mac Studio",
            fallbackApprovalSummary: "Approval needed",
            fallbackErrorSummary: "Error occurred",
            fallbackCompletedSummary: { "Completed (\($0) steps)" },
            now: now
        )

        precondition(state.entries.count == 2, "archived conversation must be ignored")
        precondition(state.entries[0].cascadeId == "cas-approval" && state.entries[0].isActionStillActive && !state.entries[0].isRead)
        precondition(state.entries[1].cascadeId == "cas-done" && state.entries[1].category == .completed && !state.entries[1].isRead)

        // Simulate cross-device read sync: Desktop user opened `cas-done` and approved `cas-approval`.
        let syncedSnapshots: [DuoConversationSnapshot] = [
            DuoConversationSnapshot(
                id: "cas-approval",
                title: "Canary rollout",
                workspaceName: "Deploy",
                needsAction: false,
                isError: false,
                isWorking: false,
                isUnread: false,
                isArchived: false,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: now.addingTimeInterval(-60),
                lastUserViewDate: now.addingTimeInterval(-5),
                stepCount: 4
            ),
            DuoConversationSnapshot(
                id: "cas-done",
                title: "Upload refactor",
                workspaceName: "Mobile",
                needsAction: false,
                isError: false,
                isWorking: false,
                isUnread: false,
                isArchived: false,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: now.addingTimeInterval(-120),
                lastUserViewDate: now.addingTimeInterval(-30),
                stepCount: 12
            )
        ]

        DuoNotificationFeedEngine.reconcileConversations(
            into: &state,
            snapshots: syncedSnapshots,
            activeGatewayId: "gw-1",
            activeHostLabel: "Mac Studio",
            fallbackApprovalSummary: "Approval needed",
            fallbackErrorSummary: "Error occurred",
            fallbackCompletedSummary: { "Completed (\($0) steps)" },
            now: now
        )

        precondition(state.entries.allSatisfy { $0.isRead }, "cross-device read sync must mark both notifications read")
        precondition(state.entries.allSatisfy { !$0.isActionStillActive }, "resolved approval must clear active badge")
    }

    private static func testIngestAlertDeduplicationAndDismissalWatermark() {
        let now = Date(timeIntervalSince1970: 1_760_000_000)
        var state = DuoNotificationFeedState()

        let entry = DuoNotificationFeedEngine.ingestAlert(
            into: &state,
            category: .failed,
            cascadeId: "cas-err",
            gatewayId: "gw-1",
            hostLabel: "Mac Studio",
            workspaceName: "Auth",
            title: "Login 500",
            contextSummary: "JWKS rotation test timed out",
            timestamp: now.addingTimeInterval(-30),
            isRead: false,
            source: .wsAlert,
            now: now
        )
        precondition(state.entries.count == 1)

        // Subsequent conversation reconcile must preserve the richer WS summary instead of overwriting it.
        DuoNotificationFeedEngine.reconcileConversations(
            into: &state,
            snapshots: [
                DuoConversationSnapshot(
                    id: "cas-err",
                    title: "Login 500",
                    workspaceName: "Auth",
                    needsAction: false,
                    isError: true,
                    isWorking: false,
                    isUnread: false,
                    isArchived: false,
                    isSubagent: false,
                    isSideQuestion: false,
                    isDraft: false,
                    lastModified: now.addingTimeInterval(-30),
                    lastUserViewDate: nil,
                    stepCount: 8
                )
            ],
            activeGatewayId: "gw-1",
            activeHostLabel: "Mac Studio",
            fallbackApprovalSummary: "Approval",
            fallbackErrorSummary: "Generic fallback",
            fallbackCompletedSummary: { _ in "Done" },
            now: now
        )
        precondition(state.entries.first?.contextSummary == "JWKS rotation test timed out")

        // Dismiss entry -> polling same timestamp must NOT resurrect it.
        DuoNotificationFeedEngine.dismiss(in: &state, id: entry.id, now: now)
        precondition(state.entries.isEmpty)

        DuoNotificationFeedEngine.reconcileConversations(
            into: &state,
            snapshots: [
                DuoConversationSnapshot(
                    id: "cas-err",
                    title: "Login 500",
                    workspaceName: "Auth",
                    needsAction: false,
                    isError: true,
                    isWorking: false,
                    isUnread: false,
                    isArchived: false,
                    isSubagent: false,
                    isSideQuestion: false,
                    isDraft: false,
                    lastModified: now.addingTimeInterval(-30),
                    lastUserViewDate: nil,
                    stepCount: 8
                )
            ],
            activeGatewayId: "gw-1",
            activeHostLabel: "Mac Studio",
            fallbackApprovalSummary: "Approval",
            fallbackErrorSummary: "Generic fallback",
            fallbackCompletedSummary: { _ in "Done" },
            now: now
        )
        precondition(state.entries.isEmpty, "dismissed entry must not resurrect for same/older timestamp")

        // Strictly newer event supersedes dismissal watermark.
        DuoNotificationFeedEngine.ingestAlert(
            into: &state,
            category: .failed,
            cascadeId: "cas-err",
            gatewayId: "gw-1",
            hostLabel: "Mac Studio",
            workspaceName: "Auth",
            title: "Login 500",
            contextSummary: "Second failure",
            timestamp: now.addingTimeInterval(10),
            isRead: false,
            source: .wsAlert,
            now: now.addingTimeInterval(10)
        )
        precondition(state.entries.count == 1 && !state.entries[0].isRead)
    }

    private static func testMarkAllReadPreservesActiveApprovals() {
        let now = Date(timeIntervalSince1970: 1_760_000_000)
        var state = DuoNotificationFeedState()

        DuoNotificationFeedEngine.ingestAlert(
            into: &state,
            category: .approval,
            cascadeId: "cas-act",
            gatewayId: "gw-1",
            hostLabel: "Mac",
            workspaceName: "Ops",
            title: "Prod deploy",
            contextSummary: "Run deploy.sh",
            timestamp: now,
            source: .wsAlert,
            now: now
        )
        DuoNotificationFeedEngine.ingestAlert(
            into: &state,
            category: .completed,
            cascadeId: "cas-idle",
            gatewayId: "gw-1",
            hostLabel: "Mac",
            workspaceName: "App",
            title: "Refactor",
            contextSummary: "All tests pass",
            timestamp: now.addingTimeInterval(-10),
            source: .wsAlert,
            now: now
        )

        let syncTargets = DuoNotificationFeedEngine.markAllRead(in: &state, now: now)
        precondition(state.entries.allSatisfy { $0.isRead }, "Read All must clear all unread flags")
        let approvalEntry = state.entries.first { $0.cascadeId == "cas-act" }!
        precondition(approvalEntry.isActionStillActive, "Read All must preserve active approval indicator")
        precondition(syncTargets.count == 1 && syncTargets[0].cascadeId == "cas-idle", "Read All upstream sync must exclude active approval sessions")
    }

    private static func testToggleReadAndLocalMarkCascadeRead() {
        let now = Date(timeIntervalSince1970: 1_760_000_000)
        var state = DuoNotificationFeedState()

        let entry = DuoNotificationFeedEngine.ingestAlert(
            into: &state,
            category: .completed,
            cascadeId: "cas-toggle",
            gatewayId: "gw-1",
            hostLabel: "Mac",
            workspaceName: "App",
            title: "Task",
            contextSummary: "Done",
            timestamp: now,
            source: .wsAlert,
            now: now
        )

        let toggled1 = DuoNotificationFeedEngine.toggleRead(in: &state, id: entry.id, now: now)
        precondition(toggled1?.isRead == true)
        let toggled2 = DuoNotificationFeedEngine.toggleRead(in: &state, id: entry.id, now: now)
        precondition(toggled2?.isRead == false)

        DuoNotificationFeedEngine.markCascadeRead(in: &state, cascadeId: "cas-toggle", gatewayId: "gw-1", at: now)
        precondition(state.entries[0].isRead == true)
    }

    private static func testPruneTTLAndBoundedCapacity() {
        let now = Date(timeIntervalSince1970: 1_760_000_000)
        var state = DuoNotificationFeedState()

        // Expired completed item should be pruned; expired active approval must stay.
        state.entries = [
            DuoNotificationEntry(
                id: "old-done",
                cascadeId: "old-1",
                gatewayId: "gw-1",
                hostLabel: "Mac",
                workspaceName: "W",
                category: .completed,
                title: "Old",
                contextSummary: "",
                timestamp: now.addingTimeInterval(-(DuoNotificationFeedEngine.ttlSeconds + 3600)),
                isRead: false,
                isActionStillActive: false,
                source: .wsAlert
            ),
            DuoNotificationEntry(
                id: "old-act",
                cascadeId: "old-2",
                gatewayId: "gw-1",
                hostLabel: "Mac",
                workspaceName: "W",
                category: .approval,
                title: "Pending",
                contextSummary: "",
                timestamp: now.addingTimeInterval(-(DuoNotificationFeedEngine.ttlSeconds + 3600)),
                isRead: false,
                isActionStillActive: true,
                source: .wsAlert
            )
        ]

        DuoNotificationFeedEngine.pruneAndSort(&state, now: now)
        precondition(state.entries.count == 1 && state.entries[0].id == "old-act")

        // Enforce maxEntries cap (100).
        for i in 0..<120 {
            DuoNotificationFeedEngine.ingestAlert(
                into: &state,
                category: .completed,
                cascadeId: "cas-\(i)",
                gatewayId: "gw-1",
                hostLabel: "Mac",
                workspaceName: "W",
                title: "Task \(i)",
                contextSummary: "",
                timestamp: now.addingTimeInterval(TimeInterval(i)),
                source: .wsAlert,
                now: now.addingTimeInterval(120)
            )
        }
        precondition(state.entries.count == DuoNotificationFeedEngine.maxEntries)
        precondition(state.entries.first?.cascadeId == "cas-119", "entries must stay sorted newest-first")
    }

    private static func testSearchAndMultiFacetFiltering() {
        let now = Date(timeIntervalSince1970: 1_760_100_000)
        let entries: [DuoNotificationEntry] = [
            DuoNotificationEntry(
                id: "e1",
                cascadeId: "c1",
                gatewayId: "gw-win",
                hostLabel: "XVM-WIN11",
                workspaceName: "Sommerer-CRM",
                category: .compact,
                title: "Issue 88 Umsetzen",
                contextSummary: "Kontext hat 40% (203K) erreicht. Jetzt komprimieren.",
                timestamp: now.addingTimeInterval(-180),
                isRead: false,
                isActionStillActive: false,
                source: .wsAlert
            ),
            DuoNotificationEntry(
                id: "e2",
                cascadeId: "c2",
                gatewayId: "gw-win",
                hostLabel: "XVM-WIN11",
                workspaceName: "Sommerer-CRM",
                category: .completed,
                title: "Issue 88 Umsetzen",
                contextSummary: "Abgeschlossen (99 Schritte).",
                timestamp: now.addingTimeInterval(-600),
                isRead: true,
                isActionStillActive: false,
                source: .conversationState
            ),
            DuoNotificationEntry(
                id: "e3",
                cascadeId: "c3",
                gatewayId: nil,
                hostLabel: "XVM-WIN11",
                workspaceName: "VCBot",
                category: .compact,
                title: "Sync Repository With Templates",
                contextSummary: "Kontext bei 153K und 15 Min. inaktiv.",
                timestamp: now.addingTimeInterval(-7200),
                isRead: false,
                isActionStillActive: false,
                source: .osPush
            ),
            DuoNotificationEntry(
                id: "e4",
                cascadeId: "c4",
                gatewayId: "gw-mac",
                hostLabel: "Mac Studio",
                workspaceName: "LinePulse",
                category: .approval,
                title: "Deploy Canary",
                contextSummary: "Run helm upgrade",
                timestamp: now.addingTimeInterval(-120),
                isRead: false,
                isActionStillActive: true,
                source: .conversationState
            ),
            DuoNotificationEntry(
                id: "e5",
                cascadeId: nil,
                gatewayId: "gw-mac",
                hostLabel: "Mac Studio",
                workspaceName: "",
                category: .quota,
                title: "Quota Warning",
                contextSummary: "5h window at 18%",
                timestamp: now.addingTimeInterval(-300),
                isRead: false,
                isActionStillActive: false,
                source: .osPush
            )
        ]

        // Category pills include compact and quota
        precondition(DuoNotificationFeedEngine.filtered(entries, by: .compact).map(\.id) == ["e1", "e3"])
        precondition(DuoNotificationFeedEngine.filtered(entries, by: .quota).map(\.id) == ["e5"])

        // Available hosts merges label-only e3 into gw-win bucket (count == 3), Mac Studio count == 2
        let hosts = DuoNotificationFeedEngine.availableHosts(from: entries)
        precondition(hosts.count == 2, "label-only entry with matching hostLabel must merge into gateway bucket")
        precondition(hosts[0].gatewayId == "gw-win" && hosts[0].label == "XVM-WIN11" && hosts[0].count == 3)
        precondition(hosts[1].gatewayId == "gw-mac" && hosts[1].label == "Mac Studio" && hosts[1].count == 2)

        // Workspaces scoped to gw-win exclude LinePulse and empty workspace
        let winWorkspaces = DuoNotificationFeedEngine.availableWorkspaces(from: entries, hostFilter: hosts[0].hostFilter)
        precondition(winWorkspaces.map(\.label) == ["Sommerer-CRM", "VCBot"])
        precondition(winWorkspaces[0].count == 2 && winWorkspaces[1].count == 1)

        // Multi-token search across project + title + category keyword (DE/EN/ZH)
        let q1 = DuoNotificationQuery(filter: .all, searchText: "sommerer 88 compaction")
        precondition(DuoNotificationFeedEngine.filtered(entries, query: q1).map(\.id) == ["e1"])

        let q2 = DuoNotificationQuery(filter: .all, searchText: "komprimierung vcbot")
        precondition(DuoNotificationFeedEngine.filtered(entries, query: q2).map(\.id) == ["e3"])

        // Composite host + workspace + pill query
        let q3 = DuoNotificationQuery(
            filter: .unread,
            searchText: "",
            workspaceName: "sommerer-crm",
            hostFilter: hosts[0].hostFilter
        )
        let scopedForPills = DuoNotificationFeedEngine.entriesScopedForPillCounts(entries, query: q3)
        precondition(scopedForPills.map(\.id) == ["e1", "e2"])
        precondition(DuoNotificationFeedEngine.filtered(entries, query: q3).map(\.id) == ["e1"])
    }

    private static func testHostDeepLinkFilterAndWidgetHostBuckets() {
        let now = Date(timeIntervalSince1970: 1_760_200_000)
        let entries: [DuoNotificationEntry] = [
            DuoNotificationEntry(
                id: "h1",
                cascadeId: "c1",
                gatewayId: "gw-1",
                hostLabel: "Mac Studio",
                workspaceName: "Core",
                category: .approval,
                title: "Approve migration",
                contextSummary: "",
                timestamp: now,
                isRead: false,
                isActionStillActive: true,
                source: .conversationState
            ),
            DuoNotificationEntry(
                id: "h2",
                cascadeId: "c2",
                gatewayId: "gw-1",
                hostLabel: "Mac Studio",
                workspaceName: "Core",
                category: .completed,
                title: "Done build",
                contextSummary: "",
                timestamp: now.addingTimeInterval(-60),
                isRead: true,
                isActionStillActive: false,
                source: .conversationState
            ),
            DuoNotificationEntry(
                id: "h3",
                cascadeId: "c3",
                gatewayId: "gw-2",
                hostLabel: "Win-RTX",
                workspaceName: "Render",
                category: .compact,
                title: "Compact context",
                contextSummary: "",
                timestamp: now.addingTimeInterval(-120),
                isRead: false,
                isActionStillActive: false,
                source: .wsAlert
            )
        ]

        let resolvedExisting = DuoNotificationFeedEngine.hostFilter(
            matchingGatewayId: "gw-2",
            fallbackLabel: "Fallback",
            in: entries
        )
        precondition(resolvedExisting?.gatewayId == "gw-2" && resolvedExisting?.label == "Win-RTX")

        let resolvedEmptyHost = DuoNotificationFeedEngine.hostFilter(
            matchingGatewayId: "gw-new",
            fallbackLabel: "Linux Box",
            in: entries
        )
        precondition(resolvedEmptyHost?.gatewayId == "gw-new" && resolvedEmptyHost?.label == "Linux Box")
        precondition(DuoNotificationFeedEngine.hostFilter(matchingGatewayId: "   ", fallbackLabel: "X", in: entries) == nil)

        let buckets = DuoNotificationFeedEngine.widgetHostCountBuckets(from: entries)
        precondition(buckets.count == 2)
        precondition(buckets[0].gatewayId == "gw-1" && buckets[0].unreadCount == 1 && buckets[0].activeApprovalCount == 1)
        precondition(buckets[1].gatewayId == "gw-2" && buckets[1].unreadCount == 1 && buckets[1].activeApprovalCount == 0)
    }

    /// Regression guard for the Build 147 / iOS 27.1+ AttributeGraph cycle (`Cycle detected through attribute`):
    /// 1. `ConversationListViewModel.conversations.didSet` fires even during `init()` because `@Observable`
    ///    expands stored properties into computed setters; it MUST NOT synchronously call
    ///    `hasActivePortraitVerticalBarSafeAreaInset()` (`UIWindow.safeAreaInsets`) or mutate
    ///    `DuoNotificationStore.shared` during `init()` / AttributeGraph evaluation.
    /// 2. `ConversationListView` MUST NOT observe `DuoNotificationStore.shared` at root view level.
    /// 3. `DuoNotificationCenterPolicy` MUST compare dates via `timeIntervalSinceReferenceDate` /
    ///    `timeIntervalSince1970` rather than weak-linked `Date.>=` / `Date.>`.
    private static func testNoSynchronousSafeAreaOrObservableReentrancyInListLifecycle() {
        let fm = FileManager.default
        let vmPath = "ios/Multigravity/ViewModels/ConversationListViewModel.swift"
        let listPath = "ios/Multigravity/Views/ConversationListView.swift"
        let policyPath = "ios/Multigravity/Services/DuoNotificationCenterPolicy.swift"
        guard fm.fileExists(atPath: vmPath),
              fm.fileExists(atPath: listPath),
              fm.fileExists(atPath: policyPath),
              let vmSource = try? String(contentsOfFile: vmPath, encoding: .utf8),
              let listSource = try? String(contentsOfFile: listPath, encoding: .utf8),
              let policySource = try? String(contentsOfFile: policyPath, encoding: .utf8) else {
            preconditionFailure("Expected iOS source files relative to repo root")
        }

        // Extract `public var conversations: [ConversationItem] = [] { ... }` block.
        guard let convStart = vmSource.range(of: "public var conversations: [ConversationItem] = []"),
              let nextProp = vmSource.range(of: "private func scheduleDuoNotificationReconcile()", range: convStart.upperBound..<vmSource.endIndex) else {
            preconditionFailure("Expected conversations property and scheduleDuoNotificationReconcile() in ConversationListViewModel.swift")
        }
        let convDidSetSlice = String(vmSource[convStart.lowerBound..<nextProp.lowerBound])
        precondition(
            !convDidSetSlice.contains("hasActivePortraitVerticalBarSafeAreaInset"),
            "conversations.didSet must not synchronously query UIWindow.safeAreaInsets"
        )
        precondition(
            !convDidSetSlice.contains("reconcileConversations"),
            "conversations.didSet must not synchronously mutate DuoNotificationStore"
        )
        precondition(
            convDidSetSlice.contains("if isInitialized") && convDidSetSlice.contains("scheduleDuoNotificationReconcile()"),
            "conversations.didSet must gate deferred Duo reconciliation on isInitialized"
        )
        precondition(
            vmSource.contains("self.isInitialized = true"),
            "ConversationListViewModel.init must set self.isInitialized = true after initial cache restore"
        )

        // Root ConversationListView must keep DuoNotificationStore observation isolated in leaf toolbar view.
        precondition(
            !listSource.contains("@State var duoNotificationStore"),
            "ConversationListView must not hold @State duoNotificationStore at root level"
        )
        precondition(
            !listSource.contains("duoNotificationStore.unreadCount"),
            "ConversationListView.body must not read duoNotificationStore.unreadCount directly"
        )

        // Avoid weak-linked Date.>= / Date.> operators on iOS 27.2.0.
        precondition(
            !policySource.contains("snap.lastModified >="),
            "DuoNotificationCenterPolicy must use timeIntervalSinceReferenceDate instead of Date.>="
        )
        precondition(
            !policySource.contains("snap.lastModified > cur.timestamp"),
            "DuoNotificationCenterPolicy must use timeIntervalSinceReferenceDate instead of Date.>"
        )
    }
}
