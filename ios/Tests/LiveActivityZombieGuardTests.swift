// From the repo root:
// swiftc -parse-as-library ios/ActivityExtension/LiveActivityStalePolicy.swift ios/Multigravity/Services/LiveActivityUploadPolicy.swift ios/Tests/LiveActivityZombieGuardTests.swift -o /tmp/la-zombie-tests && /tmp/la-zombie-tests && rm -f /tmp/la-zombie-tests

import Foundation

@main
enum LiveActivityZombieGuardTests {
    static func main() {
        testStalePolicyTerminalStatusRecognition()
        testStalePolicyNonTerminalDegradationAndTerminalPreservation()
        testStalePolicyTimerFreezeAndInteractiveActionHiding()
        testDynamicIslandCompactStatusResolution()
        testUploadPolicyForegroundPreservesExactOrder()
        testUploadPolicyBackgroundPrioritizesFastPathAndActiveURL()
        testUploadPolicyBackgroundKeepsVerifiedLanInFastPath()
        testUploadPolicyBackgroundDefersEvenActiveUnverifiedLan()
        testUploadPolicyTimeoutsAndRetrySchedule()
        print("LiveActivityZombieGuardTests passed")
    }

    // MARK: - LiveActivityStalePolicy

    private static func testStalePolicyTerminalStatusRecognition() {
        for terminal in ["COMPLETED", "FAILED", "CANCELLED", " completed ", "failed\n", "\tCancelled"] {
            precondition(
                LiveActivityStalePolicy.isTerminalStatus(terminal),
                "expected \(terminal) to be recognized as terminal"
            )
        }
        for nonTerminal in ["RUNNING", "TASK_RUNNING", "WAITING_APPROVAL", "", "   ", "IDLE"] {
            precondition(
                !LiveActivityStalePolicy.isTerminalStatus(nonTerminal),
                "expected \(nonTerminal) to be non-terminal"
            )
        }
    }

    private static func testStalePolicyNonTerminalDegradationAndTerminalPreservation() {
        for status in ["RUNNING", "TASK_RUNNING", "WAITING_APPROVAL", ""] {
            precondition(
                !LiveActivityStalePolicy.isStaleNonTerminal(isStale: false, status: status),
                "fresh non-terminal card (\(status)) must not degrade"
            )
            precondition(
                LiveActivityStalePolicy.isStaleNonTerminal(isStale: true, status: status),
                "stale non-terminal card (\(status)) must degrade"
            )
        }

        for terminal in ["COMPLETED", "FAILED", "CANCELLED", " completed "] {
            precondition(
                !LiveActivityStalePolicy.isStaleNonTerminal(isStale: false, status: terminal),
                "fresh terminal card (\(terminal)) must not degrade"
            )
            precondition(
                !LiveActivityStalePolicy.isStaleNonTerminal(isStale: true, status: terminal),
                "stale terminal card (\(terminal)) must never be downgraded"
            )
        }
    }

    private static func testStalePolicyTimerFreezeAndInteractiveActionHiding() {
        precondition(
            LiveActivityStalePolicy.shouldShowLiveTimer(isStale: false, isActiveRunningState: true),
            "fresh active card should show ticking timer"
        )
        precondition(
            !LiveActivityStalePolicy.shouldShowLiveTimer(isStale: true, isActiveRunningState: true),
            "stale card must freeze ticking timer to prevent 12h runaway display"
        )
        precondition(
            !LiveActivityStalePolicy.shouldShowLiveTimer(isStale: false, isActiveRunningState: false),
            "non-active card must not show ticking timer"
        )
        precondition(
            !LiveActivityStalePolicy.shouldShowLiveTimer(isStale: true, isActiveRunningState: false),
            "stale non-active card must not show ticking timer"
        )

        for activeStatus in ["RUNNING", "TASK_RUNNING", "WAITING_APPROVAL"] {
            precondition(
                LiveActivityStalePolicy.shouldShowInteractiveActions(isStale: false, status: activeStatus),
                "fresh \(activeStatus) card should allow interactive actions"
            )
            precondition(
                !LiveActivityStalePolicy.shouldShowInteractiveActions(isStale: true, status: activeStatus),
                "stale \(activeStatus) card must hide interactive approval/Stop buttons"
            )
            precondition(
                !LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: false, status: activeStatus),
                "fresh \(activeStatus) card should keep live action text"
            )
            precondition(
                LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: true, status: activeStatus),
                "stale \(activeStatus) card should replace stale action text with sync prompt"
            )
        }

        for terminal in ["COMPLETED", "FAILED", "CANCELLED"] {
            precondition(
                LiveActivityStalePolicy.shouldShowInteractiveActions(isStale: true, status: terminal),
                "terminal \(terminal) card is not stale-degraded"
            )
            precondition(
                !LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: true, status: terminal),
                "terminal \(terminal) card must never be replaced with sync prompt"
            )
        }
    }

    private static func testDynamicIslandCompactStatusResolution() {
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: true, status: "RUNNING", hasPendingAction: true, runningTaskCount: 2, stepCount: 5) == .stale,
            "stale non-terminal activity must resolve to .stale"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: true, status: "FAILED", hasPendingAction: true, runningTaskCount: 1, stepCount: 5) == .failed,
            "terminal FAILED must survive stale flag and stale hasPendingAction"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: true, status: " cancelled ", hasPendingAction: false, runningTaskCount: 0, stepCount: 5) == .cancelled,
            "terminal CANCELLED must survive stale flag and normalize whitespace/case"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: true, status: "COMPLETED", hasPendingAction: true, runningTaskCount: 0, stepCount: 7) == .completed,
            "terminal COMPLETED must take precedence over stale flag and pending bit"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: false, status: "RUNNING", hasPendingAction: true, runningTaskCount: 2, stepCount: 5) == .pendingApproval,
            "pending action must take precedence over running tasks"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: false, status: "waiting_approval", hasPendingAction: false, runningTaskCount: 0, stepCount: 5) == .pendingApproval,
            "WAITING_APPROVAL status must resolve to .pendingApproval"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: false, status: "TASK_RUNNING", hasPendingAction: false, runningTaskCount: 2, stepCount: 5) == .runningTasks(count: 2),
            "active background tasks must resolve to .runningTasks"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: false, status: "RUNNING", hasPendingAction: false, runningTaskCount: 0, stepCount: 142) == .running(stepCount: 142),
            "default active run must resolve to .running with step count"
        )
        precondition(
            DynamicIslandCompactStatus.resolve(isStale: false, status: "RUNNING", hasPendingAction: false, runningTaskCount: 0, stepCount: 0) == .running(stepCount: 1),
            "non-positive stepCount must clamp to 1"
        )
    }

    // MARK: - LiveActivityUploadPolicy

    private static func makeURL(_ raw: String) -> URL {
        guard let url = URL(string: raw) else {
            fatalError("invalid test URL: \(raw)")
        }
        return url
    }

    private static func testUploadPolicyForegroundPreservesExactOrder() {
        let lan = PushEndpointCandidate(url: makeURL("http://192.168.1.50:8765"), isLanOnly: true, isVerifiedLan: false, isActiveURL: false)
        let custom = PushEndpointCandidate(url: makeURL("https://gw.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: false)
        let relay = PushEndpointCandidate(url: makeURL("https://r-abc.relay.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: true)

        let input = [lan, custom, relay]
        let output = LiveActivityUploadPolicy.prioritizeCandidates(input, isBackground: false)
        precondition(output == input, "foreground prioritization must preserve exact input order")
    }

    private static func testUploadPolicyBackgroundPrioritizesFastPathAndActiveURL() {
        let unverifiedLan = PushEndpointCandidate(url: makeURL("http://192.168.1.50:8765"), isLanOnly: true, isVerifiedLan: false, isActiveURL: false)
        let custom = PushEndpointCandidate(url: makeURL("https://gw.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: false)
        let relayActive = PushEndpointCandidate(url: makeURL("https://r-abc.relay.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: true)
        let backupRelay = PushEndpointCandidate(url: makeURL("https://r-def.relay.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: false)

        let output = LiveActivityUploadPolicy.prioritizeCandidates(
            [unverifiedLan, custom, relayActive, backupRelay],
            isBackground: true
        )
        precondition(
            output == [relayActive, custom, backupRelay, unverifiedLan],
            "background prioritization must put active fast-path first, keep relative order of other fast-path endpoints, and defer unverified LAN last"
        )
    }

    private static func testUploadPolicyBackgroundKeepsVerifiedLanInFastPath() {
        let verifiedLan = PushEndpointCandidate(url: makeURL("http://192.168.1.50:8765"), isLanOnly: true, isVerifiedLan: true, isActiveURL: false)
        let unverifiedLan = PushEndpointCandidate(url: makeURL("http://10.0.0.12:8765"), isLanOnly: true, isVerifiedLan: false, isActiveURL: false)
        let relay = PushEndpointCandidate(url: makeURL("https://r-abc.relay.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: false)

        let output = LiveActivityUploadPolicy.prioritizeCandidates(
            [unverifiedLan, verifiedLan, relay],
            isBackground: true
        )
        precondition(
            output == [verifiedLan, relay, unverifiedLan],
            "verified LAN must remain in fast-path ahead of unverified LAN in background"
        )

        let activeVerifiedLan = PushEndpointCandidate(url: makeURL("http://192.168.1.50:8765"), isLanOnly: true, isVerifiedLan: true, isActiveURL: true)
        let outputActiveLan = LiveActivityUploadPolicy.prioritizeCandidates(
            [relay, activeVerifiedLan, unverifiedLan],
            isBackground: true
        )
        precondition(
            outputActiveLan == [activeVerifiedLan, relay, unverifiedLan],
            "active verified LAN should be promoted to first in fast-path"
        )
    }

    private static func testUploadPolicyBackgroundDefersEvenActiveUnverifiedLan() {
        let staleActiveLan = PushEndpointCandidate(url: makeURL("http://192.168.1.50:8765"), isLanOnly: true, isVerifiedLan: false, isActiveURL: true)
        let relay = PushEndpointCandidate(url: makeURL("https://r-abc.relay.example.com"), isLanOnly: false, isVerifiedLan: false, isActiveURL: false)

        let output = LiveActivityUploadPolicy.prioritizeCandidates([staleActiveLan, relay], isBackground: true)
        precondition(
            output == [relay, staleActiveLan],
            "unverified LAN must still be deferred behind relay in background even if previously marked activeURL"
        )
    }

    private static func testUploadPolicyTimeoutsAndRetrySchedule() {
        precondition(LiveActivityUploadPolicy.requestTimeout(isLanOnly: true, isBackground: false) == 2.5)
        precondition(LiveActivityUploadPolicy.requestTimeout(isLanOnly: false, isBackground: false) == 10.0)
        precondition(LiveActivityUploadPolicy.requestTimeout(isLanOnly: true, isBackground: true) == 1.2)
        precondition(LiveActivityUploadPolicy.requestTimeout(isLanOnly: false, isBackground: true) == 6.0)

        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 1) == 1_500_000_000)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 2) == nil)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 3) == nil)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 0) == nil)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 1, maxAttempts: 1) == nil)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 1, maxAttempts: 3) == 1_500_000_000)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 2, maxAttempts: 3) == 1_500_000_000)
        precondition(LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: 3, maxAttempts: 3) == nil)
    }
}
