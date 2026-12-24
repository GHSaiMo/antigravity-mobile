// From the repo root:
// swiftc -parse-as-library -D ACTIVITY_EXTENSION ios/Multigravity/Services/ControlDeepLinkPolicy.swift ios/Multigravity/Models/QuotaWidgetShared.swift ios/Tests/ControlDeepLinkPolicyTests.swift -o /tmp/mgy-control-deeplink-tests && /tmp/mgy-control-deeplink-tests && rm -f /tmp/mgy-control-deeplink-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertNil<T>(_ value: T?, _ message: String, line: UInt = #line) {
    if let value {
        fputs("FAIL (line \(line)): \(message)\n  actual: \(value)\n  expected: nil\n", stderr)
        exit(1)
    }
}

@main
enum ControlDeepLinkPolicyTests {
    static func main() {
        testDeepLinkURLBuilding()
        testControlRouteParsing()
        testNewChatTargetParsing()
        testPendingApprovalSelection()
        testActiveSessionSelection()
        testWidgetDeepLinkGatewayForwarding()
        testWidgetGatewayHostPersistenceWithoutSecrets()
        print("ControlDeepLinkPolicyTests passed")
    }

    private static func testDeepLinkURLBuilding() {
        assertEqual(
            ControlDeepLinkPolicy.deepLinkURL(for: .pendingApproval).absoluteString,
            "multigravity://pending-approval",
            "pendingApproval without gw should produce bare canonical URL"
        )
        assertEqual(
            ControlDeepLinkPolicy.deepLinkURL(for: .pendingApproval, gatewayId: "  gw_abc123  ").absoluteString,
            "multigravity://pending-approval?gw=gw_abc123",
            "pendingApproval should trim and attach gw query param"
        )
        assertEqual(
            ControlDeepLinkPolicy.deepLinkURL(for: .activeSession, gatewayId: "").absoluteString,
            "multigravity://active-session",
            "empty gatewayId should be omitted"
        )
        assertEqual(
            ControlDeepLinkPolicy.deepLinkURL(for: .quotaOverview, gatewayId: "gw_prod").absoluteString,
            "multigravity://quota?gw=gw_prod",
            "quotaOverview should preserve gw routing"
        )
        assertEqual(
            ControlDeepLinkPolicy.deepLinkURL(for: .newChat, gatewayId: "gw_mac", newChatTarget: .defaultWorkspace).absoluteString,
            "multigravity://new-chat?target=default&gw=gw_mac",
            "newChat should encode target and gw cleanly"
        )
    }

    private static func testControlRouteParsing() {
        assertEqual(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "multigravity://pending-approval?gw=gw_1")!),
            .pendingApproval(gatewayId: "gw_1"),
            "multigravity://pending-approval should extract gw"
        )
        assertEqual(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "antigravity://approvals?gatewayId=gw_2")!),
            .pendingApproval(gatewayId: "gw_2"),
            "antigravity://approvals alias should extract gatewayId"
        )
        assertEqual(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "agy://active-session")!),
            .activeSession(gatewayId: nil),
            "agy://active-session should parse with nil gw"
        )
        assertEqual(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "multigravity://latest-session?gw=gw_9")!),
            .activeSession(gatewayId: "gw_9"),
            "latest-session alias should parse as activeSession"
        )
        assertNil(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "https://multigravity.app/pending-approval")!),
            "https scheme must not match custom control deep links"
        )
        assertNil(
            ControlDeepLinkPolicy.parseControlRoute(from: URL(string: "multigravity://quota?gw=gw_1")!),
            "quota is handled by dedicated quota route, not control semantic parser"
        )
    }

    private static func testNewChatTargetParsing() {
        assertEqual(
            ControlDeepLinkPolicy.parseNewChatTarget(from: URL(string: "multigravity://new-chat?target=default&gw=gw_1")!),
            .defaultWorkspace,
            "target=default should parse as defaultWorkspace"
        )
        assertEqual(
            ControlDeepLinkPolicy.parseNewChatTarget(from: URL(string: "multigravity://new-chat?target=pure-chat")!),
            .pureChat,
            "target=pure-chat should parse as pureChat"
        )
        assertEqual(
            ControlDeepLinkPolicy.parseNewChatTarget(from: URL(string: "multigravity://new-chat?target=picker")!),
            .picker,
            "target=picker should parse as picker"
        )
        assertNil(
            ControlDeepLinkPolicy.parseNewChatTarget(from: URL(string: "multigravity://new-chat")!),
            "missing target should remain nil for backward compatibility"
        )
    }

    private static func testPendingApprovalSelection() {
        let now = Date(timeIntervalSince1970: 1_780_000_000)
        let candidates: [ControlSessionCandidate] = [
            ControlSessionCandidate(id: "archived-act", needsAction: true, isWorking: false, isArchived: true, lastModified: now.addingTimeInterval(60)),
            ControlSessionCandidate(id: "subagent-act", needsAction: true, isWorking: false, isSubagent: true, lastModified: now.addingTimeInterval(50)),
            ControlSessionCandidate(id: "side-act", needsAction: true, isWorking: false, isSideQuestion: true, lastModified: now.addingTimeInterval(40)),
            ControlSessionCandidate(id: "draft-act", needsAction: true, isWorking: false, isDraft: true, lastModified: now.addingTimeInterval(30)),
            ControlSessionCandidate(id: "running-only", needsAction: false, isWorking: true, lastModified: now.addingTimeInterval(20)),
            ControlSessionCandidate(id: "older-approval", needsAction: true, isWorking: false, lastModified: now.addingTimeInterval(-100)),
            ControlSessionCandidate(id: "newest-approval", needsAction: true, isWorking: false, lastModified: now),
        ]
        assertEqual(
            ControlDeepLinkPolicy.selectNextPendingApprovalId(from: candidates),
            "newest-approval",
            "should select most recently modified routable pending approval"
        )

        let noApprovals = candidates.filter { !$0.needsAction || !$0.isRoutable }
        assertNil(
            ControlDeepLinkPolicy.selectNextPendingApprovalId(from: noApprovals),
            "should return nil when no routable pending approval exists"
        )
    }

    private static func testActiveSessionSelection() {
        let now = Date(timeIntervalSince1970: 1_780_000_000)
        let mixed: [ControlSessionCandidate] = [
            ControlSessionCandidate(id: "idle-newest", needsAction: false, isWorking: false, lastModified: now.addingTimeInterval(100)),
            ControlSessionCandidate(id: "waiting-approval", needsAction: true, isWorking: false, lastModified: now.addingTimeInterval(50)),
            ControlSessionCandidate(id: "running-older", needsAction: false, isWorking: true, lastModified: now.addingTimeInterval(-30)),
            ControlSessionCandidate(id: "running-newer", needsAction: false, isWorking: true, lastModified: now),
            ControlSessionCandidate(id: "archived-running", needsAction: false, isWorking: true, isArchived: true, lastModified: now.addingTimeInterval(200)),
        ]
        assertTrue(ControlDeepLinkPolicy.hasLiveActiveSession(in: mixed), "mixed list has live active sessions")
        assertEqual(
            ControlDeepLinkPolicy.selectActiveSessionId(from: mixed),
            "running-newer",
            "running session should outrank waiting approval and idle"
        )

        let waitingAndIdle = mixed.filter { !$0.isWorking }
        assertTrue(ControlDeepLinkPolicy.hasLiveActiveSession(in: waitingAndIdle), "waiting approval counts as live active session")
        assertEqual(
            ControlDeepLinkPolicy.selectActiveSessionId(from: waitingAndIdle),
            "waiting-approval",
            "waiting approval should outrank idle"
        )

        let idleOnly = [
            ControlSessionCandidate(id: "idle-old", needsAction: false, isWorking: false, lastModified: now.addingTimeInterval(-500)),
            ControlSessionCandidate(id: "idle-recent", needsAction: false, isWorking: false, lastModified: now),
        ]
        assertTrue(!ControlDeepLinkPolicy.hasLiveActiveSession(in: idleOnly), "idle-only list should not report live active session")
        assertEqual(
            ControlDeepLinkPolicy.selectActiveSessionId(from: idleOnly),
            "idle-recent",
            "when nothing is running, should fall back to most recently active conversation"
        )

        assertNil(
            ControlDeepLinkPolicy.selectActiveSessionId(from: []),
            "empty list should return nil"
        )
    }

    private static func testWidgetDeepLinkGatewayForwarding() {
        assertEqual(
            QuotaWidgetConstants.cascadeDeepLinkURL(id: "conv-1", gatewayId: "gw_home").absoluteString,
            "antigravity://cascade/conv-1?gw=gw_home",
            "cascadeDeepLinkURL should attach gw when present"
        )
        assertEqual(
            QuotaWidgetConstants.cascadeDeepLinkURL(id: "conv-1").absoluteString,
            "antigravity://cascade/conv-1",
            "cascadeDeepLinkURL without gw should stay backward compatible"
        )
        assertEqual(
            QuotaWidgetConstants.quotaDeepLinkURL(gatewayId: "gw_home").absoluteString,
            "antigravity://quota?gw=gw_home",
            "quotaDeepLinkURL should attach gw when present"
        )
        assertEqual(
            QuotaWidgetConstants.conversationsDeepLinkURL(gatewayId: "gw_home").absoluteString,
            "antigravity://conversations?gw=gw_home",
            "conversationsDeepLinkURL should attach gw when present"
        )
    }

    private static func testWidgetGatewayHostPersistenceWithoutSecrets() {
        let dir = FileManager.default.temporaryDirectory
            .appendingPathComponent("mgy-control-hosts-test-\(UUID().uuidString)", isDirectory: true)
        try! FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }

        let store = QuotaWidgetStore(
            containerURLProvider: { dir },
            secretStore: NoOpSecretStore()
        )
        let hosts = [
            WidgetGatewayHostSummary(id: "p1", gatewayId: "gw_mac", displayName: "Mac Studio", platform: "darwin", isActive: true),
            WidgetGatewayHostSummary(id: "p2", gatewayId: "gw_linux", displayName: "Dev Box", platform: "linux", isActive: false),
        ]
        store.saveGatewayHosts(hosts)
        let loaded = store.loadGatewayHosts()
        assertEqual(loaded, hosts, "gateway hosts should round-trip cleanly")
        assertEqual(loaded[0].routingGatewayId, "gw_mac", "routingGatewayId should prefer gatewayId")

        let rawFile = try! String(contentsOf: dir.appendingPathComponent(QuotaWidgetConstants.gatewayHostsFileName), encoding: .utf8)
        assertTrue(!rawFile.contains("deviceToken") && !rawFile.contains("e2eeKey"), "host summary JSON must never contain secret fields")

        store.clearAll()
        assertEqual(store.loadGatewayHosts(), [], "clearAll must remove mirrored host list")
    }
}

nonisolated private final class NoOpSecretStore: QuotaWidgetSecretStore, Sendable {
    func loadSecrets() -> QuotaWidgetSecretReadResult { .notFound }
    func saveSecrets(_ secrets: QuotaWidgetSecrets) -> QuotaWidgetSecretWriteResult { .success }
    func deleteSecrets() -> QuotaWidgetSecretWriteResult { .success }
}
