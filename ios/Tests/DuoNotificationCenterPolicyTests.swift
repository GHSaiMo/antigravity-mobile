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
}
