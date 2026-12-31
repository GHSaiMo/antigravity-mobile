// From the repo root:
// swiftc ios/Multigravity/Models/CockpitQuota.swift ios/Multigravity/Services/AIAssistModels.swift ios/Tests/CockpitQuotaStabilityTests.swift -o /tmp/cockpit-quota-stability-tests && /tmp/cockpit-quota-stability-tests && rm -f /tmp/cockpit-quota-stability-tests

import Foundation

// Standalone fixture stub so CockpitQuota.swift compiles without the full UIKit/AppSettings target.
enum ModelDefaultsLogic {
    static func formatFullNameToCompact(_ raw: String) -> String { raw }
}

@main
enum CockpitQuotaStabilityTests {
    static func main() {
        testDecodesAccountEpochAndDefaultsNil()
        testMergePreservesExistingCurrentAccountOnSameEpochNil()
        testMergePreservesExistingCurrentAccountOnSameEpochBucketless()
        testMergeClearsExistingCurrentAccountOnNewerEpochSignOutOrSwitch()
        testMergeDiscardsOlderEpochSnapshot()
        testMergeAcceptsLowerEpochWhenAllowEpochResetAfterGatewayRestart()
        testMergeRebaselinesEpochWhilePreservingQuotaOnRestartTransientEmpty()
        testMergePreservesExistingWhenGatewayOmitsAccountEpoch()
        testMergeAcceptsFreshValidSnapshot()
        testThrottleDoesNotLockOutFor300sAfterEmptyResponse()
        testThrottleApplies300sOnlyWhenValidQuotaPresent()
        testThrottleRetriesPromptlyWhenPeriodicRefreshReturnsEmpty()
        testThrottleForceAlwaysBypassesAndBackwardClockSafe()
        testAutoSwitchResponseDecodesNullAndMissingCandidates()
        testTierQuotaSummaryAggregation()
        testTierQuotaSummaryDeduplicatesCurrentAccountWithLivePrecedence()
        testTierQuotaSummaryMultiAccountGateAndDisplayModes()
        testFreeTierResolvesOnlyGeminiWeekly()
        print("CockpitQuotaStabilityTests passed")
    }

    private static func makeBucket(percent: Double, isPlaceholder: Bool = false) -> CockpitQuotaBucket {
        let json = """
        {"remaining_fraction":\(percent / 100.0),"remaining_percent":\(percent),"reset_time":"2030-01-01T05:00:00Z","reset_friendly":"4h 12m","is_placeholder":\(isPlaceholder)}
        """
        return try! JSONDecoder().decode(CockpitQuotaBucket.self, from: Data(json.utf8))
    }

    private static func makeAccount(
        id: String = "live:user@example.com",
        email: String = "user@example.com",
        tier: String = "PRO",
        gemini5hPct: Double? = 74.0
    ) -> CockpitAccountQuota {
        CockpitAccountQuota(
            id: id,
            email: email,
            name: "User",
            subscriptionTier: tier,
            organizationName: nil,
            licenseType: nil,
            isCurrent: true,
            claude5h: nil,
            claudeWeekly: nil,
            gemini5h: gemini5hPct.map { makeBucket(percent: $0) },
            geminiWeekly: nil,
            gemini4Argon: nil,
            bankedResets: nil,
            updatedAt: 1_700_000_000_000
        )
    }

    private static func testDecodesAccountEpochAndDefaultsNil() {
        let withEpoch = Data("""
        {"current_account":null,"accounts":[],"updated_at":1234,"account_epoch":7}
        """.utf8)
        let decodedWith = try! JSONDecoder().decode(CockpitQuotaResponse.self, from: withEpoch)
        precondition(decodedWith.accountEpoch == 7, "expected accountEpoch == 7")
        precondition(!decodedWith.hasDisplayableCurrentAccountQuota)

        let legacyWithoutEpoch = Data("""
        {"current_account":null,"accounts":[],"updated_at":1234}
        """.utf8)
        let decodedLegacy = try! JSONDecoder().decode(CockpitQuotaResponse.self, from: legacyWithoutEpoch)
        precondition(decodedLegacy.accountEpoch == nil, "expected nil accountEpoch for legacy gateway")
    }

    private static func testMergePreservesExistingCurrentAccountOnSameEpochNil() {
        let backup = makeAccount(id: "b1", email: "backup@example.com", gemini5hPct: 100)
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [backup],
            updatedAt: 1000,
            source: "live",
            cockpitInstalled: false,
            accountEpoch: 5
        )
        let transientEmpty = CockpitQuotaResponse(
            currentAccount: nil,
            accounts: [],
            updatedAt: 2000,
            source: "live",
            cockpitInstalled: false,
            refreshStatus: "no_backups",
            accountEpoch: 5
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: transientEmpty)
        precondition(outcome.accepted)
        precondition(outcome.preservedExistingCurrentAccount)
        precondition(outcome.response.currentAccount?.email == "user@example.com")
        precondition(outcome.response.currentAccount?.gemini5h?.remainingPercent == 74)
        precondition(outcome.response.accounts.count == 1)
        precondition(outcome.response.updatedAt == 1000)
        precondition(outcome.response.refreshStatus == "no_backups")
        precondition(outcome.response.accountEpoch == 5)
    }

    private static func testMergePreservesExistingCurrentAccountOnSameEpochBucketless() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 5
        )
        let bucketlessIncoming = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: nil),
            accounts: [],
            updatedAt: 2000,
            accountEpoch: 5
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: bucketlessIncoming)
        precondition(outcome.accepted)
        precondition(outcome.preservedExistingCurrentAccount)
        precondition(outcome.response.hasDisplayableCurrentAccountQuota)
        precondition(outcome.response.currentAccount?.gemini5h?.remainingPercent == 74)
    }

    private static func testMergeClearsExistingCurrentAccountOnNewerEpochSignOutOrSwitch() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 5
        )
        let signedOutOrSwitched = CockpitQuotaResponse(
            currentAccount: nil,
            accounts: [],
            updatedAt: 2000,
            accountEpoch: 6
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: signedOutOrSwitched)
        precondition(outcome.accepted)
        precondition(!outcome.preservedExistingCurrentAccount)
        precondition(outcome.response.currentAccount == nil)
        precondition(outcome.response.accountEpoch == 6)
    }

    private static func testMergeDiscardsOlderEpochSnapshot() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "new@example.com", gemini5hPct: 90),
            accounts: [],
            updatedAt: 2000,
            accountEpoch: 6
        )
        let staleOlder = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "old@example.com", gemini5hPct: 12),
            accounts: [],
            updatedAt: 3000,
            accountEpoch: 5
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: staleOlder)
        precondition(!outcome.accepted)
        precondition(outcome.response.currentAccount?.email == "new@example.com")
    }

    private static func testMergeAcceptsLowerEpochWhenAllowEpochResetAfterGatewayRestart() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "old@example.com", gemini5hPct: 100),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 5
        )
        let postRestart = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "new@example.com", gemini5hPct: 64.9),
            accounts: [],
            updatedAt: 9000,
            refreshStatus: "no_backups",
            accountEpoch: 2
        )

        // Overlapping concurrent request (allowEpochReset: false) is still rejected.
        let rejected = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: postRestart)
        precondition(!rejected.accepted)
        precondition(rejected.response.currentAccount?.email == "old@example.com")

        // Non-overlapping request started after existing was applied (allowEpochReset: true)
        // proves gateway restarted and must re-baseline epoch & apply fresh account quota.
        let accepted = CockpitQuotaResponse.mergeIncoming(
            existing: existing,
            incoming: postRestart,
            allowEpochReset: true
        )
        precondition(accepted.accepted)
        precondition(!accepted.preservedExistingCurrentAccount)
        precondition(accepted.response.currentAccount?.email == "new@example.com")
        precondition(accepted.response.accountEpoch == 2)
        precondition(accepted.response.updatedAt == 9000)
        precondition(accepted.response.refreshStatus == "no_backups")
    }

    private static func testMergeRebaselinesEpochWhilePreservingQuotaOnRestartTransientEmpty() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "user@example.com", gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 5
        )
        let restartEmpty = CockpitQuotaResponse(
            currentAccount: nil,
            accounts: [],
            updatedAt: 5000,
            accountEpoch: 1
        )

        let rebaselined = CockpitQuotaResponse.mergeIncoming(
            existing: existing,
            incoming: restartEmpty,
            allowEpochReset: true
        )
        precondition(rebaselined.accepted)
        precondition(rebaselined.preservedExistingCurrentAccount)
        precondition(rebaselined.response.currentAccount?.email == "user@example.com")
        precondition(rebaselined.response.accountEpoch == 1)

        // Subsequent response at new gateway epoch 1 is now accepted even without allowEpochReset.
        let recovered = CockpitQuotaResponse(
            currentAccount: makeAccount(email: "recovered@example.com", gemini5hPct: 82),
            accounts: [],
            updatedAt: 6000,
            accountEpoch: 1
        )
        let next = CockpitQuotaResponse.mergeIncoming(existing: rebaselined.response, incoming: recovered)
        precondition(next.accepted)
        precondition(!next.preservedExistingCurrentAccount)
        precondition(next.response.currentAccount?.email == "recovered@example.com")
        precondition(next.response.accountEpoch == 1)
    }

    private static func testMergePreservesExistingWhenGatewayOmitsAccountEpoch() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: nil
        )
        let transientEmpty = CockpitQuotaResponse(
            currentAccount: nil,
            accounts: [],
            updatedAt: 2000,
            accountEpoch: nil
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: transientEmpty)
        precondition(outcome.accepted)
        precondition(outcome.preservedExistingCurrentAccount)
        precondition(outcome.response.currentAccount?.gemini5h?.remainingPercent == 74)
    }

    private static func testMergeAcceptsFreshValidSnapshot() {
        let existing = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 5
        )
        let fresh = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 68),
            accounts: [],
            updatedAt: 2500,
            accountEpoch: 5
        )

        let outcome = CockpitQuotaResponse.mergeIncoming(existing: existing, incoming: fresh)
        precondition(outcome.accepted)
        precondition(!outcome.preservedExistingCurrentAccount)
        precondition(outcome.response.currentAccount?.gemini5h?.remainingPercent == 68)
        precondition(outcome.response.updatedAt == 2500)
    }

    private static func testThrottleDoesNotLockOutFor300sAfterEmptyResponse() {
        let t0 = Date(timeIntervalSince1970: 1_700_000_000)
        let emptyResp = CockpitQuotaResponse(currentAccount: nil, accounts: [], updatedAt: 1000, accountEpoch: 1)

        // Cold start -> not throttled.
        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0,
            lastValidFetchTime: .distantPast,
            lastEmptyAttemptTime: .distantPast,
            currentResponse: nil,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))

        // 4s after empty response -> brief anti-storm guard throttles.
        precondition(CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0.addingTimeInterval(4),
            lastValidFetchTime: .distantPast,
            lastEmptyAttemptTime: t0,
            currentResponse: emptyResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))

        // 12s after empty response -> MUST NOT be locked out for 300s; retries promptly!
        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0.addingTimeInterval(12),
            lastValidFetchTime: .distantPast,
            lastEmptyAttemptTime: t0,
            currentResponse: emptyResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))
    }

    private static func testThrottleApplies300sOnlyWhenValidQuotaPresent() {
        let t0 = Date(timeIntervalSince1970: 1_700_000_000)
        let validResp = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 1
        )

        // 120s after valid fetch -> throttled within 300s window.
        precondition(CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0.addingTimeInterval(120),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: .distantPast,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))

        // 301s after valid fetch -> allowed to refresh.
        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0.addingTimeInterval(301),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: .distantPast,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))
    }

    private static func testThrottleRetriesPromptlyWhenPeriodicRefreshReturnsEmpty() {
        let t0 = Date(timeIntervalSince1970: 1_700_000_000)
        let validResp = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 1
        )
        // At t0+301s a periodic refresh returned empty; existing validResp was preserved,
        // lastValidFetchTime remained at t0, and lastEmptyAttemptTime became t0+301s.
        let tFail = t0.addingTimeInterval(301)

        // At tFail+5s -> brief 10s guard suppresses storm.
        precondition(CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: tFail.addingTimeInterval(5),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: tFail,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))

        // At tFail+11s -> retries promptly without waiting another 300s.
        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: tFail.addingTimeInterval(11),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: tFail,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))
    }

    private static func testThrottleForceAlwaysBypassesAndBackwardClockSafe() {
        let t0 = Date(timeIntervalSince1970: 1_700_000_000)
        let validResp = CockpitQuotaResponse(
            currentAccount: makeAccount(gemini5hPct: 74),
            accounts: [],
            updatedAt: 1000,
            accountEpoch: 1
        )

        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: true,
            now: t0.addingTimeInterval(1),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: t0,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))

        // Backward clock jump must not permanently lock out quota fetch.
        precondition(!CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: false,
            now: t0.addingTimeInterval(-30),
            lastValidFetchTime: t0,
            lastEmptyAttemptTime: t0,
            currentResponse: validResp,
            refreshInterval: 300,
            emptyRetryInterval: 10
        ))
    }

    private static func testAutoSwitchResponseDecodesNullAndMissingCandidates() {
        // Legacy gateway bug (#211): Go serialized empty candidates slice as `null`.
        let nullCandidatesJSON = Data("""
        {
          "config": {
            "enabled": true,
            "target_bucket": "gemini_5h",
            "threshold_percent": 15,
            "wait_until_idle": true,
            "strategy": "highest_quota",
            "candidates": null,
            "debounce_sec": 15,
            "cooldown_sec": 180
          },
          "status": {
            "state": "watching"
          },
          "cockpit_installed": true
        }
        """.utf8)
        let decodedNull = try! JSONDecoder().decode(AutoSwitchResponse.self, from: nullCandidatesJSON)
        precondition(decodedNull.config.enabled == true, "expected enabled == true")
        precondition(decodedNull.config.thresholdPercent == 15, "expected threshold == 15")
        precondition(decodedNull.config.candidates.isEmpty, "expected null candidates to decode as empty array")
        precondition(decodedNull.status.state == "watching")
        precondition(decodedNull.cockpitInstalled == true)

        // Missing optional keys and non-empty candidates array must also decode cleanly.
        let nonEmptyJSON = Data("""
        {
          "config": {
            "enabled": false,
            "candidates": ["a@example.com", "b@example.com"]
          },
          "status": {}
        }
        """.utf8)
        let decodedNonEmpty = try! JSONDecoder().decode(AutoSwitchResponse.self, from: nonEmptyJSON)
        precondition(decodedNonEmpty.config.enabled == false)
        precondition(decodedNonEmpty.config.targetBucket == "gemini_5h")
        precondition(decodedNonEmpty.config.candidates == ["a@example.com", "b@example.com"])
        precondition(decodedNonEmpty.status.state == "disabled")
        precondition(decodedNonEmpty.cockpitInstalled == false)
    }

    private static func testTierQuotaSummaryAggregation() {
        let pro1 = CockpitAccountQuota(
            id: "p1", email: "p1@example.com", name: "",
            subscriptionTier: "PRO",
            organizationName: nil, licenseType: nil, isCurrent: true,
            claude5h: makeBucket(percent: 100), claudeWeekly: makeBucket(percent: 40),
            gemini5h: makeBucket(percent: 100), geminiWeekly: makeBucket(percent: 80),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let pro2 = CockpitAccountQuota(
            id: "p2", email: "p2@example.com", name: "",
            subscriptionTier: "PRO",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: makeBucket(percent: 100, isPlaceholder: true), claudeWeekly: makeBucket(percent: 50),
            gemini5h: makeBucket(percent: 73.4), geminiWeekly: makeBucket(percent: 100, isPlaceholder: true),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let ultra1 = CockpitAccountQuota(
            id: "u1", email: "u1@example.com", name: "",
            subscriptionTier: "ULTRA",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: makeBucket(percent: 90), claudeWeekly: makeBucket(percent: 60),
            gemini5h: makeBucket(percent: 50), geminiWeekly: makeBucket(percent: 25),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let ultra2 = CockpitAccountQuota(
            id: "u2", email: "u2@example.com", name: "",
            subscriptionTier: "ULTRA",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: nil, claudeWeekly: nil,
            gemini5h: makeBucket(percent: 100), geminiWeekly: makeBucket(percent: 100),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let teamAcc = CockpitAccountQuota(
            id: "t1", email: "team@example.com", name: "",
            subscriptionTier: "TEAMS",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: makeBucket(percent: 100), claudeWeekly: makeBucket(percent: 100),
            gemini5h: makeBucket(percent: 100), geminiWeekly: makeBucket(percent: 100),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let freeAcc = CockpitAccountQuota(
            id: "f1", email: "free@example.com", name: "",
            subscriptionTier: "FREE",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: nil, claudeWeekly: makeBucket(percent: 100),
            gemini5h: nil, geminiWeekly: makeBucket(percent: 100),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let placeholderOnly = CockpitAccountQuota(
            id: "po", email: "po@example.com", name: "",
            subscriptionTier: "PRO",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: makeBucket(percent: 100, isPlaceholder: true), claudeWeekly: makeBucket(percent: 100, isPlaceholder: true),
            gemini5h: makeBucket(percent: 100, isPlaceholder: true), geminiWeekly: makeBucket(percent: 100, isPlaceholder: true),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )

        let resp = CockpitQuotaResponse(
            currentAccount: pro1,
            accounts: [pro1, pro2, ultra1, ultra2, teamAcc, freeAcc, placeholderOnly],
            updatedAt: 1000
        )

        precondition(resp.hasMultiAccountTierSummary, "expected multi-account summary enabled")
        precondition(resp.excludedFreeAccountCount == 1, "expected 1 excluded FREE account")

        let geminiSummaries = resp.tierQuotaSummaries(family: .gemini)
        precondition(geminiSummaries.count == 2, "expected canonical ULTRA and PRO groups, got \(geminiSummaries.count)")
        precondition(geminiSummaries[0].tier == .ultra && geminiSummaries[0].accountCount == 2)
        precondition(geminiSummaries[0].shortValues == [50, 100])
        precondition(geminiSummaries[0].shortText == "150%" && geminiSummaries[0].weekText == "125%")
        precondition(geminiSummaries[0].shortCompactText == "150%")

        precondition(geminiSummaries[1].tier == .pro && geminiSummaries[1].accountCount == 2)
        precondition(geminiSummaries[1].shortValues == [100, 73.4])
        precondition(geminiSummaries[1].shortText == "173.4%", "got \(geminiSummaries[1].shortText)")
        precondition(geminiSummaries[1].shortCompactText == "173%", "got \(geminiSummaries[1].shortCompactText)")
        precondition(geminiSummaries[1].weekValues == [80])
        precondition(geminiSummaries[1].weekText == "80%", "placeholder weekly must be excluded, got \(geminiSummaries[1].weekText)")

        let claudeSummaries = resp.tierQuotaSummaries(family: .claude)
        precondition(claudeSummaries.count == 2)
        precondition(claudeSummaries[0].tier == .ultra && claudeSummaries[0].shortText == "90%" && claudeSummaries[0].weekText == "60%")
        precondition(claudeSummaries[1].tier == .pro && claudeSummaries[1].shortText == "100%" && claudeSummaries[1].weekText == "90%")
    }

    private static func testTierQuotaSummaryDeduplicatesCurrentAccountWithLivePrecedence() {
        let liveCur = CockpitAccountQuota(
            id: "live:u1@example.com", email: "U1@Example.com", name: "",
            subscriptionTier: "ULTRA",
            organizationName: nil, licenseType: nil, isCurrent: true,
            claude5h: nil, claudeWeekly: nil,
            gemini5h: makeBucket(percent: 65), geminiWeekly: makeBucket(percent: 90),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 2000
        )
        let staleBackupDup = CockpitAccountQuota(
            id: "backup-u1", email: "u1@example.com", name: "",
            subscriptionTier: "ULTRA",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: nil, claudeWeekly: nil,
            gemini5h: makeBucket(percent: 100), geminiWeekly: makeBucket(percent: 100),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let resp = CockpitQuotaResponse(currentAccount: liveCur, accounts: [staleBackupDup], updatedAt: 2000)
        precondition(resp.allAccountsForSummary.count == 1, "case-insensitive email duplicate must collapse")
        let summaries = resp.tierQuotaSummaries(family: .gemini)
        precondition(summaries.count == 1)
        precondition(summaries[0].tier == .ultra && summaries[0].accountCount == 1)
        precondition(summaries[0].shortText == "65%" && summaries[0].weekText == "90%", "currentAccount live reading must win over stale duplicate")
        precondition(!resp.hasMultiAccountTierSummary, "deduped single account must not trigger multi-account summary")
    }

    private static func testTierQuotaSummaryMultiAccountGateAndDisplayModes() {
        let singlePro = makeAccount(id: "p1", email: "p1@example.com", tier: "PRO", gemini5hPct: 80)
        let freeAcc = CockpitAccountQuota(
            id: "f1", email: "f1@example.com", name: "Free",
            subscriptionTier: "FREE",
            organizationName: nil, licenseType: nil, isCurrent: false,
            claude5h: nil, claudeWeekly: makeBucket(percent: 100),
            gemini5h: nil, geminiWeekly: makeBucket(percent: 50),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let secondPro = makeAccount(id: "p2", email: "p2@example.com", tier: "PRO", gemini5hPct: 60)

        let singleResp = CockpitQuotaResponse(currentAccount: singlePro, accounts: [singlePro], updatedAt: 1000)
        precondition(!singleResp.hasMultiAccountTierSummary, "single account must hide tier summary")

        let onePaidOneFree = CockpitQuotaResponse(currentAccount: singlePro, accounts: [singlePro, freeAcc], updatedAt: 1000)
        precondition(!onePaidOneFree.hasMultiAccountTierSummary, "1 paid + 1 FREE must hide redundant x1 summary")

        let twoPaid = CockpitQuotaResponse(currentAccount: singlePro, accounts: [singlePro, secondPro, freeAcc], updatedAt: 1000)
        precondition(twoPaid.hasMultiAccountTierSummary, "2 paid accounts must enable tier summary")
        precondition(twoPaid.excludedFreeAccountCount == 1)

        precondition(TierQuotaSummaryDisplayMode(rawValue: "compact") == .compact)
        precondition(TierQuotaSummaryDisplayMode(rawValue: "expanded") == .expanded)
        precondition(TierQuotaSummaryDisplayMode(rawValue: "off") == .off)
        precondition(TierQuotaSummary.formatTotal(0, count: 0) == "--")
    }

    private static func testFreeTierResolvesOnlyGeminiWeekly() {
        let freeAcc = CockpitAccountQuota(
            id: "f-only-gemini", email: "free@example.com", name: "Free",
            subscriptionTier: "FREE",
            organizationName: nil, licenseType: nil, isCurrent: true,
            claude5h: nil, claudeWeekly: makeBucket(percent: 100),
            gemini5h: nil, geminiWeekly: makeBucket(percent: 22),
            gemini4Argon: nil, bankedResets: nil, updatedAt: 1000
        )
        let autoPick = freeAcc.resolvedQuotaDisplay(preferred: .auto)
        precondition(autoPick?.kind == .geminiWeekly && autoPick?.bucket.remainingPercent == 22, "FREE auto must pick geminiWeekly")
        let claudePick = freeAcc.resolvedQuotaDisplay(preferred: .claudeWeekly)
        precondition(claudePick?.kind == .geminiWeekly && claudePick?.bucket.remainingPercent == 22, "FREE preferred claudeWeekly must fall back to geminiWeekly")
    }
}
