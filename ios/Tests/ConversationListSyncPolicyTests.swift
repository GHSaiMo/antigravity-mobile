// From the repo root:
// swiftc -parse-as-library ios/Multigravity/ViewModels/ConversationListSyncPolicy.swift ios/Tests/ConversationListSyncPolicyTests.swift -o /tmp/conv-list-sync-policy-tests && /tmp/conv-list-sync-policy-tests && rm -f /tmp/conv-list-sync-policy-tests

import Foundation

@main
enum ConversationListSyncPolicyTests {
    static func main() {
        testResolvedIfNoneMatchNormalAndBypass()
        testFormatCachedSyncFailureDetail()
        testFormatFailureClockTime()
        testFormatFailureClockTimeConcurrentTimeZones()
        testLocalCancellationBoundary()
        testCoordinatorNormal304And200Path()
        testCoordinatorRetrySyncRaceWithBackgroundPoll()
        testCoordinatorStaleBackgroundFailureCannotClobberNewerSuccess()
        testCoordinatorOlder304CannotClearNewerFailure()
        testCoordinatorCancellationDoesNotClobberNewerActiveFetch()
        testCoordinatorEarlyExitCleanupAndReset()
        print("ConversationListSyncPolicyTests passed")
    }

    private static func testResolvedIfNoneMatchNormalAndBypass() {
        // Normal background poll with cached items preserves ETag / 304 fast path.
        precondition(
            ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: "  \"abc123\"  ",
                bypassETag: false,
                hasCachedConversations: true
            ) == "\"abc123\""
        )
        // Whitespace-only or nil ETag resolves to nil.
        precondition(
            ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: "   \n ",
                bypassETag: false,
                hasCachedConversations: true
            ) == nil
        )
        precondition(
            ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: nil,
                bypassETag: false,
                hasCachedConversations: true
            ) == nil
        )
        // Manual pull-to-refresh / retrySync (`bypassETag: true`) ALWAYS bypasses ETag.
        precondition(
            ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: "\"abc123\"",
                bypassETag: true,
                hasCachedConversations: true
            ) == nil
        )
        // Empty local list always forces a full fetch instead of conditional 304.
        precondition(
            ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: "\"abc123\"",
                bypassETag: false,
                hasCachedConversations: false
            ) == nil
        )
    }

    private static func testFormatCachedSyncFailureDetail() {
        // HTTP 502 appends HTTP status code clearly.
        let detail502 = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "网关响应超时或链路波动（HTTP 502）",
            guideTitle: "网关响应超时或链路波动",
            isGenericCategory: false,
            statusCode: 502
        )
        precondition(detail502 == "网关响应超时或链路波动 (HTTP 502)", "Unexpected 502 detail: \(detail502)")

        // HTTP 401 appends status code.
        let detail401 = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "设备连接凭证已失效（HTTP 401）",
            guideTitle: "设备连接凭证已失效",
            isGenericCategory: false,
            statusCode: 401
        )
        precondition(detail401 == "设备连接凭证已失效 (HTTP 401)")

        // Title that already embeds the status code must not duplicate it.
        let detail400 = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "HTTP 400 Bad Request",
            guideTitle: "上游模型拒绝了本次请求（HTTP 400）",
            isGenericCategory: false,
            statusCode: 400
        )
        precondition(detail400 == "上游模型拒绝了本次请求（HTTP 400）")

        // Upstream not connected stays concise without redundant status code.
        let detailUpstream = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "电脑端 Antigravity 未打开或尚未连接",
            guideTitle: "电脑端 Antigravity 未就绪",
            isGenericCategory: false,
            statusCode: nil
        )
        precondition(detailUpstream == "电脑端 Antigravity 未就绪")

        // Network timeout uses localized guide title.
        let detailTimeout = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "网络连接失败: The request timed out.",
            guideTitle: "网络连接中断或超时",
            isGenericCategory: false,
            statusCode: nil
        )
        precondition(detailTimeout == "网络连接中断或超时")

        // Extracts status code from rawError even if caller passes statusCode == nil.
        let detail504 = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "Request failed with HTTP 504",
            guideTitle: "Gateway timeout or unstable link",
            isGenericCategory: false,
            statusCode: nil
        )
        precondition(detail504 == "Gateway timeout or unstable link (HTTP 504)")

        // Generic error preserves cleaned single-line raw error instead of swallowing it.
        let detailGeneric = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "数据解析失败:\n  unexpected   token",
            guideTitle: "操作未能完成",
            isGenericCategory: true,
            statusCode: nil
        )
        precondition(detailGeneric == "数据解析失败: unexpected token")

        // Overly long generic error truncates cleanly with ellipsis.
        let longRaw = String(repeating: "x", count: 160)
        let detailTruncated = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: longRaw,
            guideTitle: "操作未能完成",
            isGenericCategory: true,
            statusCode: nil,
            maxLength: 40
        )
        precondition(detailTruncated.count == 40 && detailTruncated.hasSuffix("…"))

        // Blank raw error falls back to guide title.
        let detailEmpty = ConversationListSyncPolicy.formatCachedSyncFailureDetail(
            rawError: "   \n ",
            guideTitle: "操作未能完成",
            isGenericCategory: true,
            statusCode: nil
        )
        precondition(detailEmpty == "操作未能完成")
    }

    private static func testFormatFailureClockTime() {
        let utc = TimeZone(secondsFromGMT: 0)!
        let d1 = Date(timeIntervalSince1970: 1_797_847_509) // 10:05:09 UTC
        let d2 = d1.addingTimeInterval(7)                  // 10:05:16 UTC
        let t1 = ConversationListSyncPolicy.formatFailureClockTime(d1, timeZone: utc)
        let t2 = ConversationListSyncPolicy.formatFailureClockTime(d2, timeZone: utc)
        precondition(t1 == "10:05:09", "Unexpected time: \(t1)")
        precondition(t2 == "10:05:16", "Unexpected time: \(t2)")
        precondition(t1 != t2)
    }

    private static func testFormatFailureClockTimeConcurrentTimeZones() {
        // Verify the cached lock-guarded DateFormatter never corrupts outputs under concurrent multi-timezone formatting.
        let refDate = Date(timeIntervalSince1970: 1_700_000_000) // 2023-11-14 22:13:20 UTC
        let utc = TimeZone(secondsFromGMT: 0)!
        let shanghai = TimeZone(secondsFromGMT: 8 * 3600)!
        let group = DispatchGroup()
        let queue = DispatchQueue(label: "test.conv.clock.concurrent", attributes: .concurrent)
        for i in 0..<64 {
            group.enter()
            queue.async {
                defer { group.leave() }
                let tz = (i % 2 == 0) ? utc : shanghai
                let expected = (i % 2 == 0) ? "22:13:20" : "06:13:20"
                let actual = ConversationListSyncPolicy.formatFailureClockTime(refDate, timeZone: tz)
                precondition(actual == expected, "Concurrent clock format mismatch: expected \(expected), got \(actual)")
            }
        }
        group.wait()
    }

    private static func testLocalCancellationBoundary() {
        // Explicit Swift Task / CancellationError / URLError.cancelled are local cancellations.
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: true,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: true,
                rawNetworkMessage: "HTTP 502"
            )
        )
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: true,
                isURLCancelledError: false,
                isServerOrApplicationError: false
            )
        )
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: true,
                isServerOrApplicationError: false
            )
        )
        // Remote server errors containing "canceled" MUST NOT be swallowed as local cancellations!
        precondition(
            !ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: true,
                rawNetworkMessage: "rpc error: code = Canceled desc = context canceled"
            )
        )
        precondition(
            !ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: false,
                rawNetworkMessage: "upstream request failed: context canceled"
            )
        )
        // Genuine timeouts and network failures are never cancellations.
        precondition(
            !ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: false,
                rawNetworkMessage: "The request timed out."
            )
        )
        // Localized URLSession cancellation strings (EN/ZH/JA) still recognized if wrapped.
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: false,
                rawNetworkMessage: "cancelled"
            )
        )
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: false,
                rawNetworkMessage: "已取消"
            )
        )
        precondition(
            ConversationListSyncPolicy.isLocalCancellation(
                taskCancelled: false,
                isCancellationErrorType: false,
                isURLCancelledError: false,
                isServerOrApplicationError: false,
                rawNetworkMessage: "キャンセルされました"
            )
        )
    }

    private static func testCoordinatorNormal304And200Path() {
        var coord = ConversationListFetchCoordinator()
        let s1 = coord.beginFetch()
        let d1 = coord.completeSuccess(seq: s1, isNotModified: false)
        precondition(d1.shouldApply && d1.shouldClearLoading && d1.shouldClearSyncingLive && d1.shouldClearRetrying)

        let s2 = coord.beginFetch()
        let d2 = coord.completeSuccess(seq: s2, isNotModified: true)
        precondition(d2.shouldApply && d2.shouldClearLoading && d2.shouldClearSyncingLive && d2.shouldClearRetrying)
        precondition(!coord.hasActiveFetch && !coord.isManualRetryActive)
    }

    private static func testCoordinatorRetrySyncRaceWithBackgroundPoll() {
        var coord = ConversationListFetchCoordinator()
        // Background poll #1 is in flight when user taps Refresh.
        let bgSeq = coord.beginFetch()
        let retryToken = coord.beginManualRetry()
        precondition(retryToken != nil)
        // Re-entrant tap while retrying is rejected.
        precondition(coord.beginManualRetry() == nil)

        // Background poll #1 fails while retrySync() is still probing endpoints:
        // must NOT clear isRetryingSync/isSyncingLive or surface a stale pre-probe warning.
        let bgFail = coord.completeFailure(seq: bgSeq, isBackgroundPoll: true, retryToken: nil)
        precondition(!bgFail.shouldSurfaceFailure)
        precondition(!bgFail.shouldClearRetrying)
        precondition(!bgFail.shouldClearSyncingLive)
        precondition(coord.isManualRetryActive)

        // retrySync() now launches its own fetch #2 and fails again:
        let retrySeq = coord.beginFetch()
        precondition(coord.shouldAttemptFailover(seq: retrySeq))
        let retryFail = coord.completeFailure(seq: retrySeq, isBackgroundPoll: false, retryToken: retryToken)
        precondition(retryFail.shouldSurfaceFailure)
        precondition(retryFail.shouldClearRetrying)
        precondition(retryFail.shouldClearSyncingLive)
        precondition(!coord.isManualRetryActive)

        // Defer cleanup after fetch already cleared token is a clean no-op.
        let deferred = coord.endManualRetry(token: retryToken!)
        precondition(!deferred.shouldClearRetrying && !deferred.shouldClearSyncingLive)
    }

    private static func testCoordinatorStaleBackgroundFailureCannotClobberNewerSuccess() {
        var coord = ConversationListFetchCoordinator()
        let slowPoll = coord.beginFetch()   // seq 1
        let pullRefresh = coord.beginFetch() // seq 2

        // Pull-to-refresh finishes first and succeeds.
        let success = coord.completeSuccess(seq: pullRefresh, isNotModified: false)
        precondition(success.shouldApply)
        // Must clear syncing indicator immediately without waiting for stale seq 1.
        precondition(success.shouldClearSyncingLive)

        // Slow poll #1 later times out: must NOT probe failover or resurrect "Showing cached"!
        precondition(!coord.shouldAttemptFailover(seq: slowPoll))
        let staleFail = coord.completeFailure(seq: slowPoll, isBackgroundPoll: true)
        precondition(!staleFail.shouldSurfaceFailure)
    }

    private static func testCoordinatorOlder304CannotClearNewerFailure() {
        var coord = ConversationListFetchCoordinator()
        let oldPoll = coord.beginFetch()      // seq 1 (started before manual refresh)
        let manualRefresh = coord.beginFetch() // seq 2

        // Manual refresh fails with HTTP 502.
        let fail = coord.completeFailure(seq: manualRefresh, isBackgroundPoll: false)
        precondition(fail.shouldSurfaceFailure)

        // Older poll #1 returns 304 Not Modified: must NOT wipe out seq 2's fresh warning!
        let stale304 = coord.completeSuccess(seq: oldPoll, isNotModified: true)
        precondition(!stale304.shouldApply)

        // A genuinely newer poll #3 started AFTER the failure recovers cleanly with 304.
        let recoveryPoll = coord.beginFetch() // seq 3
        let recovered = coord.completeSuccess(seq: recoveryPoll, isNotModified: true)
        precondition(recovered.shouldApply && recovered.shouldClearSyncingLive)
    }

    private static func testCoordinatorCancellationDoesNotClobberNewerActiveFetch() {
        var coord = ConversationListFetchCoordinator()
        let poll1 = coord.beginFetch()
        let pull2 = coord.beginFetch()

        // Poll #1 gets cancelled while pull #2 is still running.
        let cancel1 = coord.completeCancellation(seq: poll1)
        precondition(!cancel1.shouldClearLoading)
        precondition(!cancel1.shouldClearSyncingLive)

        // Pull #2 completes cleanly.
        let ok2 = coord.completeSuccess(seq: pull2, isNotModified: false)
        precondition(ok2.shouldApply && ok2.shouldClearLoading && ok2.shouldClearSyncingLive)
    }

    private static func testCoordinatorEarlyExitCleanupAndReset() {
        var coord = ConversationListFetchCoordinator()
        let token = coord.beginManualRetry()!
        // Simulated early return (e.g. serverURL == nil) triggers defer endManualRetry.
        let end = coord.endManualRetry(token: token)
        precondition(end.shouldClearRetrying && end.shouldClearSyncingLive)

        // Gateway switch resets everything; stale token cleanup does nothing.
        let token2 = coord.beginManualRetry()!
        _ = coord.beginFetch()
        coord.reset()
        precondition(!coord.isManualRetryActive && !coord.hasActiveFetch && coord.nextSeq == 0)
        let afterReset = coord.endManualRetry(token: token2)
        precondition(!afterReset.shouldClearRetrying && !afterReset.shouldClearSyncingLive)
    }
}
