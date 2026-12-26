import Foundation

/// Pure, standalone policy and state-machine helpers governing conversation-list ETag
/// conditional fetches, local cancellation boundaries, cached-sync failure formatting,
/// and concurrent fetch/retry coordination.
public nonisolated enum ConversationListSyncPolicy {
    public struct SuccessDecision: Equatable, Sendable {
        public let shouldApply: Bool
        public let shouldClearLoading: Bool
        public let shouldClearSyncingLive: Bool
        public let shouldClearRetrying: Bool
    }

    public struct CancelDecision: Equatable, Sendable {
        public let shouldClearLoading: Bool
        public let shouldClearSyncingLive: Bool
        public let shouldClearRetrying: Bool
    }

    public struct FailureDecision: Equatable, Sendable {
        public let shouldSurfaceFailure: Bool
        public let shouldClearLoading: Bool
        public let shouldClearSyncingLive: Bool
        public let shouldClearRetrying: Bool
    }

    /// Resolves the `If-None-Match` ETag header value for a list fetch.
    /// Manual pull-to-refresh / explicit retries (`bypassETag == true`) and empty lists
    /// always send `nil` so the server returns a fresh full snapshot instead of 304.
    public static func resolvedIfNoneMatch(
        currentETag: String?,
        bypassETag: Bool,
        hasCachedConversations: Bool
    ) -> String? {
        guard !bypassETag, hasCachedConversations else { return nil }
        guard let trimmed = currentETag?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private static let httpStatusRegexes: [NSRegularExpression] = [
        #"(?i)\bHTTP\s+(\d{3})\b"#,
        #"\((\d{3})\)"#,
        #"(?i)status(?:Code)?[=:\s]+(\d{3})"#
    ].compactMap { try? NSRegularExpression(pattern: $0) }

    /// Extracts an HTTP 4xx/5xx status code from a diagnostic or error string if present.
    public static func extractHTTPStatusCode(from text: String) -> Int? {
        let fullRange = NSRange(text.startIndex..., in: text)
        for regex in httpStatusRegexes {
            if let match = regex.firstMatch(in: text, range: fullRange),
               match.numberOfRanges > 1,
               let range = Range(match.range(at: 1), in: text),
               let code = Int(text[range]),
               (400...599).contains(code) {
                return code
            }
        }
        return nil
    }

    /// Classifies whether a failure represents local client task/URLSession cancellation
    /// rather than a genuine remote server or network error.
    ///
    /// Server/application errors (HTTP 4xx/5xx, upstream unavailable, decoding errors) are
    /// never treated as local cancellation unless the enclosing Swift `Task` itself is cancelled,
    /// preventing remote errors like `"context canceled"` from being silently swallowed.
    public static func isLocalCancellation(
        taskCancelled: Bool,
        isCancellationErrorType: Bool,
        isURLCancelledError: Bool,
        isServerOrApplicationError: Bool,
        rawNetworkMessage: String? = nil
    ) -> Bool {
        if taskCancelled || isCancellationErrorType || isURLCancelledError {
            return true
        }
        if isServerOrApplicationError {
            return false
        }
        guard let raw = rawNetworkMessage?.trimmingCharacters(in: .whitespacesAndNewlines),
              !raw.isEmpty else {
            return false
        }
        let lower = raw.lowercased()
        if lower.contains("context canceled") || lower.contains("context cancelled") {
            return false
        }
        return lower.contains("cancelled")
            || lower.contains("canceled")
            || lower.contains("已取消")
            || lower.contains("キャンセル")
    }

    /// Produces a concise, readable single-line failure summary for the cached-list banner
    /// and retry failure toast so users immediately see why sync failed (e.g. HTTP 502 / 401 /
    /// gateway offline / network timeout) instead of a static "Showing cached" label.
    public static func formatCachedSyncFailureDetail(
        rawError: String,
        guideTitle: String,
        isGenericCategory: Bool,
        statusCode: Int?,
        maxLength: Int = 120
    ) -> String {
        let cleanRaw = sanitizeSingleLine(rawError)
        let cleanTitle = sanitizeSingleLine(guideTitle)
        let resolvedStatus = statusCode.flatMap { (400...599).contains($0) ? $0 : nil }
            ?? extractHTTPStatusCode(from: cleanRaw)

        if !isGenericCategory, !cleanTitle.isEmpty {
            if let code = resolvedStatus, !cleanTitle.contains("\(code)") {
                return "\(cleanTitle) (HTTP \(code))"
            }
            return cleanTitle
        }

        if !cleanRaw.isEmpty {
            return truncate(cleanRaw, maxLength: maxLength)
        }
        return cleanTitle
    }

    private static let failureClockLock = NSLock()
    private static let failureClockFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.calendar = Calendar(identifier: .gregorian)
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "HH:mm:ss"
        return formatter
    }()

    /// Formats a compact 24-hour `HH:mm:ss` failure timestamp using Western digits
    /// so repeated retries visibly tick even within the same minute.
    public static func formatFailureClockTime(_ date: Date, timeZone: TimeZone = .current) -> String {
        failureClockLock.lock()
        defer { failureClockLock.unlock() }
        if failureClockFormatter.timeZone != timeZone {
            failureClockFormatter.timeZone = timeZone
        }
        return failureClockFormatter.string(from: date)
    }

    private static func sanitizeSingleLine(_ text: String) -> String {
        let collapsed = text
            .replacingOccurrences(of: "\r\n", with: " ")
            .replacingOccurrences(of: "\n", with: " ")
            .replacingOccurrences(of: "\t", with: " ")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !collapsed.isEmpty else { return "" }
        var result = ""
        result.reserveCapacity(collapsed.count)
        var lastWasSpace = false
        for ch in collapsed {
            if ch == " " {
                if !lastWasSpace {
                    result.append(ch)
                    lastWasSpace = true
                }
            } else {
                result.append(ch)
                lastWasSpace = false
            }
        }
        return result
    }

    private static func truncate(_ text: String, maxLength: Int) -> String {
        guard maxLength > 1, text.count > maxLength else { return text }
        let prefix = text.prefix(maxLength - 1).trimmingCharacters(in: .whitespaces)
        return "\(prefix)…"
    }
}

/// Deterministic coordinator for overlapping conversation-list fetches and manual retries.
/// Prevents stale background failures/cancellations from clobbering newer successful syncs,
/// prematurely stopping an active `retrySync()` spinner, or dismissing a fresh error warning
/// with an older 304 Not Modified response.
public nonisolated struct ConversationListFetchCoordinator: Sendable {
    public private(set) var nextSeq: UInt64 = 0
    public private(set) var lastAppliedSeq: UInt64 = 0
    public private(set) var lastFailureSeq: UInt64 = 0
    public private(set) var activeSeqs: Set<UInt64> = []
    public private(set) var activeRetryToken: UInt64? = nil
    private var nextRetryToken: UInt64 = 0

    public init() {}

    public var isManualRetryActive: Bool {
        activeRetryToken != nil
    }

    public var hasActiveFetch: Bool {
        !activeSeqs.isEmpty
    }

    public mutating func reset() {
        nextSeq = 0
        lastAppliedSeq = 0
        lastFailureSeq = 0
        activeSeqs.removeAll()
        activeRetryToken = nil
    }

    public mutating func beginManualRetry() -> UInt64? {
        guard activeRetryToken == nil else { return nil }
        nextRetryToken &+= 1
        let token = nextRetryToken
        activeRetryToken = token
        return token
    }

    public mutating func endManualRetry(token: UInt64) -> (shouldClearRetrying: Bool, shouldClearSyncingLive: Bool) {
        guard activeRetryToken == token else {
            return (false, false)
        }
        activeRetryToken = nil
        return (true, activeSeqs.isEmpty)
    }

    public mutating func beginFetch() -> UInt64 {
        nextSeq &+= 1
        let seq = nextSeq
        activeSeqs.insert(seq)
        return seq
    }

    /// True only when this failed fetch is still the latest request and no newer fetch has
    /// already applied data, avoiding wasted failover probes for superseded background polls.
    public func shouldAttemptFailover(seq: UInt64) -> Bool {
        seq == nextSeq && seq >= lastAppliedSeq
    }

    public mutating func completeSuccess(
        seq: UInt64,
        isNotModified: Bool,
        retryToken: UInt64? = nil
    ) -> ConversationListSyncPolicy.SuccessDecision {
        activeSeqs.remove(seq)
        if let token = retryToken, activeRetryToken == token {
            activeRetryToken = nil
        }

        let hasNewerActiveFetch = activeSeqs.contains { $0 > seq }
        let noNewerWork = !hasNewerActiveFetch && activeRetryToken == nil
        let retryingCleared = activeRetryToken == nil

        if seq < lastAppliedSeq || seq < lastFailureSeq {
            let completelyIdle = activeSeqs.isEmpty && activeRetryToken == nil
            return ConversationListSyncPolicy.SuccessDecision(
                shouldApply: false,
                shouldClearLoading: completelyIdle,
                shouldClearSyncingLive: completelyIdle,
                shouldClearRetrying: retryingCleared
            )
        }

        lastAppliedSeq = max(lastAppliedSeq, seq)
        return ConversationListSyncPolicy.SuccessDecision(
            shouldApply: true,
            shouldClearLoading: true,
            shouldClearSyncingLive: noNewerWork,
            shouldClearRetrying: retryingCleared
        )
    }

    public mutating func completeCancellation(
        seq: UInt64,
        retryToken: UInt64? = nil
    ) -> ConversationListSyncPolicy.CancelDecision {
        activeSeqs.remove(seq)
        if let token = retryToken, activeRetryToken == token {
            activeRetryToken = nil
        }
        let hasNewerActiveFetch = activeSeqs.contains { $0 > seq }
        let noNewerWork = !hasNewerActiveFetch && activeRetryToken == nil
        return ConversationListSyncPolicy.CancelDecision(
            shouldClearLoading: noNewerWork,
            shouldClearSyncingLive: noNewerWork,
            shouldClearRetrying: activeRetryToken == nil
        )
    }

    public mutating func completeFailure(
        seq: UInt64,
        isBackgroundPoll: Bool,
        retryToken: UInt64? = nil
    ) -> ConversationListSyncPolicy.FailureDecision {
        activeSeqs.remove(seq)
        if let token = retryToken, activeRetryToken == token {
            activeRetryToken = nil
        }
        let hasNewerActiveFetch = activeSeqs.contains { $0 > seq }
        let noNewerWork = !hasNewerActiveFetch && activeRetryToken == nil
        let retryingCleared = activeRetryToken == nil

        let isSupersededBySuccess = seq < lastAppliedSeq
        let isSupersededByNewerFetch = seq < nextSeq
        let isBackgroundDuringManualRetry = isBackgroundPoll && activeRetryToken != nil

        let shouldSurface = !isSupersededBySuccess && !isSupersededByNewerFetch && !isBackgroundDuringManualRetry
        if shouldSurface {
            lastFailureSeq = max(lastFailureSeq, seq)
        }

        return ConversationListSyncPolicy.FailureDecision(
            shouldSurfaceFailure: shouldSurface,
            shouldClearLoading: noNewerWork,
            shouldClearSyncingLive: noNewerWork,
            shouldClearRetrying: retryingCleared
        )
    }
}
