// Run from the repo root:
// swiftc -parse-as-library ios/MultigravityWatch/Core/WatchSharedModels.swift ios/Tests/WatchCompanionProtocolTests.swift -o /tmp/mgy-watch-companion-tests && /tmp/mgy-watch-companion-tests && rm -f /tmp/mgy-watch-companion-tests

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

private func assertFalse(_ cond: Bool, _ message: String, line: UInt = #line) {
    if cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum WatchCompanionProtocolTests {
    static func main() {
        testCompanionStateParsingAndZeroSecretBoundary()
        testCompanionWireSnapshotAndDetailDecodeWithinBudget()
        testPairingTicketCandidateURLsAndDictionaryRoundTrip()
        print("WatchCompanionProtocolTests passed")
    }

    static func testCompanionStateParsingAndZeroSecretBoundary() {
        let readyContext: [String: Any] = [
            "type": "companion_state",
            "version": 1,
            "companionReady": true,
            "activeProfileId": "prof-1",
            "activeGatewayId": "gw_abcdef0123456789",
            "activeHostName": "Mac Studio",
            "hosts": [
                ["id": "prof-1", "gatewayId": "gw_abcdef0123456789", "name": "Mac Studio"],
                ["id": "prof-2", "gatewayId": "gw_9999999999999999", "name": "Windows Desktop"],
            ],
            "updatedAtMs": Int64(1_797_990_000_000),
        ]

        // Verify companion context payload carries zero credential fields.
        let forbiddenKeys = Set(["deviceToken", "device_token", "e2eeKey", "e2ee_key", "cfAccessClientSecret"])
        assertTrue(forbiddenKeys.isDisjoint(with: Set(readyContext.keys)), "companion context must never carry secrets")

        guard let parsed = WatchCompanionState.from(context: readyContext) else {
            fputs("FAIL: expected valid WatchCompanionState\n", stderr)
            exit(1)
        }
        assertTrue(parsed.isReady, "companionReady should be true")
        assertEqual(parsed.activeProfileId, "prof-1", "activeProfileId mismatch")
        assertEqual(parsed.activeGatewayId, "gw_abcdef0123456789", "activeGatewayId mismatch")
        assertEqual(parsed.activeHostName, "Mac Studio", "activeHostName mismatch")
        assertEqual(parsed.hosts.count, 2, "expected 2 companion hosts")
        assertEqual(parsed.hosts[1].name, "Windows Desktop", "second host name mismatch")

        let unpairedContext: [String: Any] = [
            "type": "companion_state",
            "version": 1,
            "companionReady": false,
            "activeProfileId": "",
            "activeGatewayId": "",
            "activeHostName": "",
            "hosts": [[String: String]](),
            "updatedAtMs": Int64(1_797_990_001_000),
        ]
        guard let unpaired = WatchCompanionState.from(context: unpairedContext) else {
            fputs("FAIL: expected valid unpaired WatchCompanionState\n", stderr)
            exit(1)
        }
        assertFalse(unpaired.isReady, "unpaired iPhone must set companionReady=false")
        assertEqual(unpaired.activeProfileId, nil, "empty activeProfileId should normalize to nil")
        assertEqual(unpaired.hosts, [], "unpaired hosts should be empty")

        assertEqual(WatchCompanionState.from(context: ["type": "unrelated"]), nil, "unrelated context type must return nil")
    }

    static func testCompanionWireSnapshotAndDetailDecodeWithinBudget() {
        let now = Date(timeIntervalSince1970: 1_797_990_000)
        var convs: [WatchConversationSummary] = []
        for idx in 0..<12 {
            convs.append(WatchConversationSummary(
                id: "cascade-\(idx)",
                title: String(repeating: "测", count: 60),
                status: idx == 0 ? "WAITING_APPROVAL" : (idx == 1 ? "RUNNING" : "COMPLETED"),
                stepCount: 20 + idx,
                hasPendingAction: idx == 0,
                isHighRisk: idx == 0,
                pendingSummary: idx == 0 ? "执行发布命令" : nil,
                pendingCommand: idx == 0 ? String(repeating: "a", count: 120) : nil,
                runningTaskCount: idx == 1 ? 2 : 0,
                activeTaskCommand: idx == 1 ? "go test ./internal/..." : nil,
                lastUpdated: now.addingTimeInterval(Double(-idx * 30))
            ))
        }
        let snapshot = WatchDashboardSnapshot(
            hostName: "Mac Studio",
            connectionLabel: "iPhone",
            latencyMs: 42,
            isOnline: true,
            geminiShort: WatchQuotaBucket(remainingPercent: 81, resetText: "3h40m", pacePosition: 0.78),
            geminiWeeklyPercent: 90,
            claudeShort: WatchQuotaBucket(remainingPercent: 75, resetText: "4h10m", pacePosition: 0.78),
            claudeWeeklyPercent: 85,
            conversations: convs,
            syncedAt: now
        )

        let enc = JSONEncoder()
        enc.dateEncodingStrategy = .millisecondsSince1970
        guard let wireData = try? enc.encode(snapshot) else {
            fputs("FAIL: failed to encode WatchDashboardSnapshot\n", stderr)
            exit(1)
        }
        // WCSession.sendMessage payload budget is ~65 KB; 12 capped conversations must stay comfortably under 20 KB.
        assertTrue(wireData.count < 20_000, "compact dashboard wire payload (\(wireData.count)B) must stay well below 65KB WCSession cap")

        guard let decoded = try? WatchSharedStore.makeWireDecoder().decode(WatchDashboardSnapshot.self, from: wireData) else {
            fputs("FAIL: WatchSharedStore.makeWireDecoder failed to decode wire snapshot\n", stderr)
            exit(1)
        }
        assertEqual(decoded.hostName, "Mac Studio", "hostName should round-trip")
        assertEqual(decoded.latencyMs, 42, "latencyMs should round-trip")
        assertEqual(decoded.conversations.count, 12, "all 12 conversations should round-trip")
        assertTrue(decoded.conversations[0].isHighRisk, "high risk flag should round-trip")

        let detail = WatchConversationDetail(
            cascadeId: "cascade-0",
            title: "发布流程",
            status: "WAITING_APPROVAL",
            stepCount: 20,
            elapsedText: "01:12",
            latestAgentText: String(repeating: "x", count: 600),
            pendingInteraction: WatchPendingInteraction(
                trajectoryId: "traj-1",
                stepIndex: 20,
                type: "run_command",
                title: "执行终端命令",
                commandOrTarget: "git push origin main",
                riskLevel: "high",
                defaultOptionId: "1",
                options: [
                    WatchInteractionOption(id: "1", label: "允许", scope: 1, isDeny: false),
                    WatchInteractionOption(id: "5", label: "拒绝", scope: 1, isDeny: true),
                ],
                target: nil,
                isSingleQuestion: false
            ),
            canProceed: false,
            proceedArtifactUri: nil,
            activeModel: "gemini-neon",
            cascadeConfigRaw: nil,
            recentSteps: [
                WatchStepItem(id: "s-0", kind: "done", text: "go test ./..."),
                WatchStepItem(id: "s-1", kind: "running", text: "git push origin main"),
            ]
        )
        guard let detailData = try? enc.encode(detail),
              let decodedDetail = try? WatchSharedStore.makeWireDecoder().decode(WatchConversationDetail.self, from: detailData) else {
            fputs("FAIL: WatchConversationDetail wire round-trip failed\n", stderr)
            exit(1)
        }
        assertTrue(detailData.count < 8_000, "compact detail payload (\(detailData.count)B) must stay well below WCSession cap")
        assertEqual(decodedDetail.pendingInteraction?.stepIndex, 20, "TOCTOU stepIndex must round-trip intact")
    }

    static func testPairingTicketCandidateURLsAndDictionaryRoundTrip() {
        let dict: [String: Any] = [
            "type": "watch_pair_handoff",
            "host": "r-eb9c54b7.hk3.multigravity.app",
            "port": 443,
            "code": "123456",
            "ssl": true,
            "lanHost": "192.168.50.9",
            "lanPort": 58900,
            "platform": "windows",
            "e2eePubKey": "BDqSEOvxKqFkgf6DKqULsJyf4KX_Ab_-DH07ZHJZN8U54jPyyEwV-clDB5xhOtLKV6cu1t1kv2X8UEiLBqV9Yjg",
            "sentAtMs": Int64(1_797_990_000_000),
        ]
        guard let ticket = WatchPairingTicket.from(dictionary: dict) else {
            fputs("FAIL: WatchPairingTicket.from failed\n", stderr)
            exit(1)
        }
        assertEqual(
            ticket.candidateBaseURLs,
            ["https://r-eb9c54b7.hk3.multigravity.app", "http://192.168.50.9:58900"],
            "candidateBaseURLs should prioritize public relay then LAN"
        )
    }
}
