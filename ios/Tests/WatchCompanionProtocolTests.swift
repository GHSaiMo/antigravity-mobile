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
        testCanonicalCockpitQuotaParsingAndTightestComplication()
        testLegacySnapshotBackwardCompatibleDecode()
        testWatchLanguagePreferenceAndSyncResolution()
        testWatchDeepLinkParsingForLiveActivityAndComplications()
        testMessageFormattingContextExtractionAndLegacyDetailDecode()
        print("WatchCompanionProtocolTests passed")
    }

    static func testCompanionStateParsingAndZeroSecretBoundary() {
        let readyContext: [String: Any] = [
            "type": "companion_state",
            "version": 2,
            "companionReady": true,
            "activeProfileId": "prof-1",
            "activeGatewayId": "gw_abcdef0123456789",
            "activeHostName": "Mac Studio",
            "hosts": [
                ["id": "prof-1", "gatewayId": "gw_abcdef0123456789", "name": "Mac Studio"],
                ["id": "prof-2", "gatewayId": "gw_9999999999999999", "name": "Windows Desktop"],
            ],
            "iosAppLanguage": "en",
            "watchLanguageOverride": "follow_iphone",
            "watchLanguageUpdatedAtMs": Int64(1_797_990_000_000),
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
        assertEqual(parsed.iosAppLanguage, "en", "iosAppLanguage should parse")
        assertEqual(parsed.watchLanguageOverride, "follow_iphone", "watchLanguageOverride should parse")
        assertEqual(parsed.watchLanguageUpdatedAtMs, 1_797_990_000_000, "watchLanguageUpdatedAtMs should parse")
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
        var accounts: [WatchAccountQuotaSummary] = []
        for idx in 0..<12 {
            accounts.append(WatchAccountQuotaSummary(
                id: "acct-\(idx)",
                displayName: "Account \(idx)",
                email: "user\(idx)@example.com",
                subscriptionTier: idx == 0 ? "ULTRA" : "PRO",
                isCurrent: idx == 0,
                gemini5h: WatchQuotaBucket(remainingPercent: 100, resetText: "已就绪", pacePosition: nil),
                geminiWeekly: WatchQuotaBucket(remainingPercent: Double(4 + idx * 5), resetText: "2d 14h", pacePosition: 0.37),
                claude5h: WatchQuotaBucket(remainingPercent: 75, resetText: "4h 10m", pacePosition: 0.83),
                claudeWeekly: WatchQuotaBucket(remainingPercent: 85, resetText: "5d 1h", pacePosition: 0.72)
            ))
        }
        let snapshot = WatchDashboardSnapshot(
            hostName: "Mac Studio",
            connectionLabel: "iPhone",
            latencyMs: 42,
            isOnline: true,
            geminiShort: WatchQuotaBucket(remainingPercent: 100, resetText: "已就绪", pacePosition: nil),
            geminiWeeklyPercent: 4,
            claudeShort: WatchQuotaBucket(remainingPercent: 75, resetText: "4h 10m", pacePosition: 0.83),
            claudeWeeklyPercent: 85,
            gemini5h: accounts[0].gemini5h,
            geminiWeekly: accounts[0].geminiWeekly,
            claude5h: accounts[0].claude5h,
            claudeWeekly: accounts[0].claudeWeekly,
            accounts: accounts,
            hasQuotaData: true,
            conversations: convs,
            syncedAt: now
        )

        let enc = JSONEncoder()
        enc.dateEncodingStrategy = .millisecondsSince1970
        guard let wireData = try? enc.encode(snapshot) else {
            fputs("FAIL: failed to encode WatchDashboardSnapshot\n", stderr)
            exit(1)
        }
        // WCSession.sendMessage payload budget is ~65 KB; 12 capped conversations + 12 accounts must stay well under 25 KB.
        assertTrue(wireData.count < 25_000, "compact dashboard wire payload (\(wireData.count)B) must stay well below 65KB WCSession cap")

        guard let decoded = try? WatchSharedStore.makeWireDecoder().decode(WatchDashboardSnapshot.self, from: wireData) else {
            fputs("FAIL: WatchSharedStore.makeWireDecoder failed to decode wire snapshot\n", stderr)
            exit(1)
        }
        assertEqual(decoded.hostName, "Mac Studio", "hostName should round-trip")
        assertEqual(decoded.latencyMs, 42, "latencyMs should round-trip")
        assertEqual(decoded.conversations.count, 12, "all 12 conversations should round-trip")
        assertEqual(decoded.accounts.count, 12, "all 12 accounts should round-trip")
        assertEqual(decoded.resolvedGeminiWeekly?.intPercent, 4, "weekly 4% should round-trip")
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

    static func testCanonicalCockpitQuotaParsingAndTightestComplication() {
        let iso = ISO8601DateFormatter()
        let fixedNow = Date(timeIntervalSince1970: 1_800_000_000)
        let reset5h = iso.string(from: fixedNow.addingTimeInterval(2.5 * 3600))      // 50% of 5h window
        let reset7d = iso.string(from: fixedNow.addingTimeInterval(84.0 * 3600))     // 50% of 168h window

        let payload: [String: Any] = [
            "updated_at": 1_800_000_000_000,
            "current_account": [
                "id": "acct-main",
                "email": "johannes@example.de",
                "name": "Johannes",
                "subscription_tier": "PRO",
                "is_current": true,
                "gemini_5h": [
                    "remaining_fraction": 1.0,
                    "remaining_percent": 100.0,
                    "reset_time": "",
                    "reset_friendly": "已就绪"
                ],
                "gemini_weekly": [
                    "remaining_fraction": 0.04,
                    "remaining_percent": 4.0,
                    "reset_time": reset7d,
                    "reset_friendly": "3d 12h"
                ],
                "claude_5h": [
                    "remaining_fraction": 0.80,
                    "remaining_percent": 80.0,
                    "reset_time": reset5h,
                    "reset_friendly": "2h 30m"
                ],
                "claude_weekly": [
                    "remaining_fraction": 0.62,
                    "remaining_percent": 62.0,
                    "reset_time": reset7d,
                    "reset_friendly": "3d 12h"
                ]
            ],
            "accounts": [
                // Duplicate of current_account should be deduplicated
                [
                    "id": "acct-main",
                    "email": "johannes@example.de",
                    "name": "Johannes",
                    "is_current": true,
                    "gemini_5h": ["remaining_percent": 100.0, "reset_friendly": "已就绪"],
                    "gemini_weekly": ["remaining_percent": 4.0, "reset_friendly": "3d 12h"]
                ],
                // Free tier account without 5h pools
                [
                    "id": "acct-free",
                    "email": "backup@example.de",
                    "name": "",
                    "subscription_tier": "FREE",
                    "is_current": false,
                    "gemini_weekly": ["remaining_percent": 42.0, "reset_friendly": "5d 1h"],
                    "claude_weekly": ["remaining_percent": 90.0, "reset_friendly": "5d 1h"]
                ]
            ]
        ]

        guard let data = try? JSONSerialization.data(withJSONObject: payload),
              let parsed = WatchQuotaParser.parse(from: data, now: fixedNow) else {
            fputs("FAIL: WatchQuotaParser failed to parse canonical /api/v1/cockpit/quotas payload\n", stderr)
            exit(1)
        }

        assertTrue(parsed.hasQuotaData, "hasQuotaData should be true")
        assertEqual(parsed.gemini5h?.intPercent, 100, "gemini5h should be 100%")
        assertEqual(parsed.gemini5h?.resetText, "已就绪", "gemini5h resetText should preserve reset_friendly")
        assertEqual(parsed.gemini5h?.pacePosition, nil, "empty reset_time should yield nil pacePosition")
        assertEqual(parsed.geminiWeekly?.intPercent, 4, "geminiWeekly must reflect 4% (not 100%)")
        assertEqual(parsed.geminiWeekly?.resetText, "3d 12h", "geminiWeekly resetText should be 3d 12h")
        if let pace = parsed.geminiWeekly?.pacePosition {
            assertTrue(abs(pace - 0.5) < 0.02, "7d pacePosition should be ~0.50, got \(pace)")
        } else {
            fputs("FAIL: expected non-nil 7d pacePosition\n", stderr)
            exit(1)
        }
        assertEqual(parsed.claude5h?.intPercent, 80, "claude5h should be 80%")
        assertEqual(parsed.claudeWeekly?.intPercent, 62, "claudeWeekly should be 62%")
        assertEqual(parsed.accounts.count, 2, "duplicate current_account must be deduplicated, leaving 2 accounts")
        assertEqual(parsed.accounts[0].id, "acct-main", "current account must stay first")
        assertEqual(parsed.accounts[1].shortLabel, "backup", "blank name should fall back to email prefix")
        assertEqual(parsed.accounts[1].gemini5h, nil, "FREE account must keep gemini5h=nil instead of fabricating 100%")
        assertEqual(parsed.accounts[1].geminiWeekly?.intPercent, 42, "FREE account weekly should be 42%")

        let snap = WatchDashboardSnapshot(
            hostName: "Mac",
            connectionLabel: "iPhone",
            latencyMs: 25,
            isOnline: true,
            geminiShort: parsed.legacyGeminiShort,
            geminiWeeklyPercent: parsed.legacyGeminiWeeklyPercent,
            claudeShort: parsed.legacyClaudeShort,
            claudeWeeklyPercent: parsed.legacyClaudeWeeklyPercent,
            gemini5h: parsed.gemini5h,
            geminiWeekly: parsed.geminiWeekly,
            claude5h: parsed.claude5h,
            claudeWeekly: parsed.claudeWeekly,
            accounts: parsed.accounts,
            hasQuotaData: parsed.hasQuotaData,
            conversations: [],
            syncedAt: fixedNow
        )

        guard let comp = snap.complicationPrimaryQuota else {
            fputs("FAIL: expected complicationPrimaryQuota\n", stderr)
            exit(1)
        }
        assertEqual(comp.providerName, "Gemini", "primary provider should be Gemini")
        assertEqual(comp.windowLabel, "7d", "when 7d (4%) is tighter than 5h (100%), complication must show 7d")
        assertEqual(comp.bucket.intPercent, 4, "complication primary percent must be 4%")
        assertEqual(comp.secondaryWindowLabel, "5h", "secondary window label should be 5h")
        assertEqual(comp.secondaryPercent, 100, "secondary percent should be 100%")
        assertTrue(comp.hasDualWindows, "both 5h and 7d buckets should enable dual-window complication display")
        assertEqual(comp.bucket5h?.intPercent, 100, "bucket5h should expose 100%")
        assertEqual(comp.bucket7d?.intPercent, 4, "bucket7d should expose 4%")

        // Verify Free account snapshot without 5h shows 7d cleanly.
        let freeSnap = WatchDashboardSnapshot(
            hostName: "Mac",
            connectionLabel: "iPhone",
            latencyMs: 20,
            isOnline: true,
            geminiShort: parsed.accounts[1].geminiWeekly!,
            geminiWeeklyPercent: 42,
            claudeShort: parsed.accounts[1].claudeWeekly!,
            claudeWeeklyPercent: 90,
            gemini5h: nil,
            geminiWeekly: parsed.accounts[1].geminiWeekly,
            claude5h: nil,
            claudeWeekly: parsed.accounts[1].claudeWeekly,
            accounts: [parsed.accounts[1]],
            hasQuotaData: true,
            conversations: [],
            syncedAt: fixedNow
        )
        assertEqual(freeSnap.complicationPrimaryQuota?.windowLabel, "7d", "Free account complication must use 7d")
        assertEqual(freeSnap.complicationPrimaryQuota?.bucket.intPercent, 42, "Free account complication percent must be 42%")
        assertEqual(freeSnap.complicationPrimaryQuota?.secondaryWindowLabel, nil, "Free account should have no 5h secondary")
        assertFalse(freeSnap.complicationPrimaryQuota?.hasDualWindows ?? true, "Free account without 5h must stay single-window")
        assertEqual(freeSnap.complicationPrimaryQuota?.bucket5h, nil, "Free account bucket5h should be nil")
        assertEqual(freeSnap.complicationPrimaryQuota?.bucket7d?.intPercent, 42, "Free account bucket7d should be 42%")
    }

    static func testLegacySnapshotBackwardCompatibleDecode() {
        let legacyJSON = """
        {
          "hostName": "Old Host",
          "connectionLabel": "5G",
          "latencyMs": 33,
          "isOnline": true,
          "geminiShort": { "remainingPercent": 66, "resetText": "2h10m", "pacePosition": 0.72 },
          "geminiWeeklyPercent": 45,
          "claudeShort": { "remainingPercent": 80, "resetText": "3h", "pacePosition": 0.60 },
          "claudeWeeklyPercent": 70,
          "conversations": [],
          "syncedAt": 1797990000000
        }
        """.data(using: .utf8)!
        guard let decoded = try? WatchSharedStore.makeWireDecoder().decode(WatchDashboardSnapshot.self, from: legacyJSON) else {
            fputs("FAIL: legacy snapshot JSON should decode cleanly\n", stderr)
            exit(1)
        }
        assertEqual(decoded.hostName, "Old Host", "legacy hostName should decode")
        assertEqual(decoded.accounts.count, 0, "legacy accounts should default to empty")
        assertFalse(decoded.hasQuotaData, "legacy snapshot without new fields should report hasQuotaData=false")
    }

    static func testWatchLanguagePreferenceAndSyncResolution() {
        assertEqual(
            WatchL10n.effectiveLanguageCode(preference: "follow_iphone", syncedPhoneLanguage: "en"),
            "en",
            "follow_iphone should adopt synced iPhone App language"
        )
        assertEqual(
            WatchL10n.effectiveLanguageCode(preference: "follow_iphone", syncedPhoneLanguage: "zh_TW"),
            "zh-Hant",
            "zh_TW should normalize to zh-Hant"
        )
        assertEqual(
            WatchL10n.effectiveLanguageCode(preference: "de", syncedPhoneLanguage: "en"),
            "de",
            "explicit watch language override must take precedence over iPhone language"
        )
        assertTrue(WatchL10n.isRTL(code: "ar"), "Arabic must be RTL")
        assertTrue(WatchL10n.isRTL(code: "he"), "Hebrew must be RTL")
        assertFalse(WatchL10n.isRTL(code: "de"), "German must be LTR")
        assertEqual(WatchL10n.formatPercent(4, code: "de"), "4%", "German percent format")
        assertEqual(WatchL10n.formatPercent(4, code: "tr"), "%4", "Turkish percent prefix format")
        assertEqual(WatchL10n.localizedResetText("3d 12h", code: "de"), "3T 12h", "German day unit should be T")
        assertEqual(WatchL10n.localizedResetText("3d 12h", code: "en"), "3d 12h", "English duration should stay 3d 12h")
        assertTrue(WatchL10n.isStatusKeywordReset("已就绪"), "已就绪 should be recognized as status keyword")
        assertFalse(WatchL10n.isStatusKeywordReset("3d 12h"), "3d 12h is a countdown, not a status keyword")
    }

    static func testWatchDeepLinkParsingForLiveActivityAndComplications() {
        // iOS AgentActivityView widgetURL format (mirrored to Apple Watch Smart Stack)
        let laURL = URL(string: "antigravity://cascade/conv-abc-123?gw=gw_9f8e7d6c")!
        assertEqual(
            WatchDeepLinkParser.parse(laURL),
            .cascade(cascadeId: "conv-abc-123", gatewayId: "gw_9f8e7d6c"),
            "Live Activity antigravity:// cascade deep link must extract cascadeId and gw"
        )

        let laNoGw = URL(string: "antigravity://cascade/conv-xyz-456")!
        assertEqual(
            WatchDeepLinkParser.parse(laNoGw),
            .cascade(cascadeId: "conv-xyz-456", gatewayId: nil),
            "Live Activity deep link without gw query must extract cascadeId with nil gatewayId"
        )

        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://quota")!),
            .quota,
            "quota complication URL should map to .quota"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://pending")!),
            .pending,
            "pending complication URL should map to .pending"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://home")!),
            .home,
            "launcher complication URL should map to .home"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity://cascade/c-1?gatewayId=gw_2")!),
            .cascade(cascadeId: "c-1", gatewayId: "gw_2"),
            "multigravity:// scheme with gatewayId query should also parse"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "https://example.com/cascade/c-1")!),
            nil,
            "unrelated web URLs must be rejected"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://cascade/..%2Fadmin")!),
            nil,
            "path traversal cascadeId must be rejected"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://cascade/a/b")!),
            nil,
            "multi-segment cascade path must be rejected"
        )
        assertEqual(
            WatchDeepLinkParser.parse(URL(string: "multigravity-watch://cascade?id=..%2Fsecret")!),
            nil,
            "traversal query cascadeId must be rejected"
        )
        assertTrue(WatchDeepLinkParser.isValidCascadeId("conv-abc_123"), "alphanumeric dash/underscore cascadeId should be valid")
        assertFalse(WatchDeepLinkParser.isValidCascadeId("../etc/passwd"), "traversal string must be invalid")
    }

    static func testMessageFormattingContextExtractionAndLegacyDetailDecode() {
        // 1. Legacy detail JSON without `recentMessages` must decode cleanly and fall back to latestAgentText.
        let legacyDetailJSON = """
        {
          "cascadeId": "c-legacy",
          "title": "Legacy Session",
          "status": "COMPLETED",
          "stepCount": 4,
          "elapsedText": "00:45",
          "latestAgentText": "All checks passed.",
          "canProceed": false,
          "recentSteps": []
        }
        """.data(using: .utf8)!
        guard let decodedLegacy = try? WatchSharedStore.makeWireDecoder().decode(WatchConversationDetail.self, from: legacyDetailJSON) else {
            fputs("FAIL: legacy WatchConversationDetail without recentMessages should decode\n", stderr)
            exit(1)
        }
        assertEqual(decodedLegacy.recentMessages, nil, "legacy detail should keep recentMessages nil")
        assertEqual(decodedLegacy.resolvedMessages.count, 1, "resolvedMessages should fall back to latestAgentText")
        assertEqual(decodedLegacy.resolvedMessages[0].role, "agent", "fallback role should be agent")
        assertEqual(decodedLegacy.resolvedMessages[0].text, "All checks passed.", "fallback text mismatch")

        // 2. Empty placeholder must never leak Demo sessions or quota data.
        let emptySnap = WatchDashboardSnapshot.emptyPlaceholder()
        assertTrue(emptySnap.conversations.isEmpty, "emptyPlaceholder must contain zero demo conversations")
        assertFalse(emptySnap.hasQuotaData, "emptyPlaceholder must report hasQuotaData=false")
        assertFalse(emptySnap.isOnline, "emptyPlaceholder must start offline")

        // 3. `tools` / `step_plan` trailing entries must NOT shadow real `agent` prose.
        let longCodeBlock = """
        ### **结论**
        查看 [文档](https://example.com) 并检查：
        - 第一项 **通过**
        ```swift
        func line1() {}
        func line2() {}
        func line3() {}
        func line4() {}
        func line5() { print("very long code block exceeding watch threshold") }
        ```
        """
        let rawMessages: [[String: Any]] = [
            ["id": "u1", "type": "user", "role": "user", "text": "请复审记忆模块"],
            ["id": "t1", "type": "tools", "role": "tools", "text": "已思考并执行 3 项操作"],
            ["id": "a1", "type": "agent", "role": "assistant", "text": longCodeBlock],
            ["id": "sp1", "type": "step_plan", "role": "assistant", "text": "1/1 done"],
            ["id": "t2", "type": "tools", "role": "tools", "text": "💭 已深度思考"],
        ]
        let extracted = WatchMessageFormatter.extractContext(from: rawMessages)
        assertEqual(extracted.recentMessages.count, 2, "only user and agent messages should enter chat context")
        assertEqual(extracted.recentMessages[0].role, "user", "first context item should be user")
        assertEqual(extracted.recentMessages[1].role, "agent", "second context item should be agent")
        assertTrue(extracted.latestAgentText.contains("结论"), "latestAgentText must pick real agent reply over trailing tools")
        assertFalse(extracted.latestAgentText.contains("已深度思考"), "trailing tools summary must not shadow real agent text")
        assertTrue(extracted.recentMessages[1].text.contains("[swift code …]"), "long fenced code block must collapse cleanly")
        assertTrue(extracted.recentMessages[1].text.contains("• 第一项 通过"), "markdown bullets and bold markers should be cleaned")
        assertFalse(extracted.recentMessages[1].text.contains("https://example.com"), "markdown link URL should be stripped to label")

        // 4. Maxed-out 6-message CJK detail payload must stay comfortably inside 65 KB WCSession budget.
        var heavyMsgs: [WatchChatMessage] = []
        for idx in 0..<WatchMessageFormatter.maxRecentMessages {
            let cap = (idx == WatchMessageFormatter.maxRecentMessages - 1)
                ? WatchMessageFormatter.maxLatestMessageChars
                : WatchMessageFormatter.maxEarlierMessageChars
            heavyMsgs.append(WatchChatMessage(
                id: "m-\(idx)",
                role: idx % 2 == 0 ? "user" : "agent",
                text: String(repeating: "文", count: cap)
            ))
        }
        let heavyDetail = WatchConversationDetail(
            cascadeId: "c-heavy",
            title: String(repeating: "标", count: 80),
            status: "COMPLETED",
            stepCount: 42,
            elapsedText: "03:18",
            latestAgentText: String(repeating: "答", count: 600),
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            activeModel: "gemini-4-neon",
            cascadeConfigRaw: nil,
            recentSteps: [WatchStepItem(id: "s1", kind: "done", text: "done")],
            recentMessages: heavyMsgs
        )
        let enc = JSONEncoder()
        enc.dateEncodingStrategy = .millisecondsSince1970
        guard let encodedHeavy = try? enc.encode(heavyDetail),
              let roundTripped = try? WatchSharedStore.makeWireDecoder().decode(WatchConversationDetail.self, from: encodedHeavy) else {
            fputs("FAIL: heavy detail with recentMessages failed round-trip\n", stderr)
            exit(1)
        }
        assertTrue(encodedHeavy.count < 18_000, "maxed CJK detail payload (\(encodedHeavy.count)B) must stay far below 65KB WCSession limit")
        assertEqual(roundTripped.recentMessages?.count, 6, "all 6 context messages must round-trip")
    }
}
