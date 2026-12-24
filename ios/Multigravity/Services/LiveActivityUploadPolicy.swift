import Foundation

public nonisolated struct PushEndpointCandidate: Equatable, Sendable {
    public let url: URL
    public let isLanOnly: Bool
    public let isVerifiedLan: Bool
    public let isActiveURL: Bool

    public init(
        url: URL,
        isLanOnly: Bool,
        isVerifiedLan: Bool,
        isActiveURL: Bool
    ) {
        self.url = url
        self.isLanOnly = isLanOnly
        self.isVerifiedLan = isVerifiedLan
        self.isActiveURL = isActiveURL
    }
}

/// Pure routing, timeout, and bounded-retry policy for push-token uploads (especially
/// background Push-to-Start Live Activity wakes where iOS grants limited execution budget).
///
/// Kept free of UIKit/Network imports so standalone `swiftc` regression tests can exercise it directly.
public nonisolated enum LiveActivityUploadPolicy {
    /// Orders candidate gateway endpoints for a push-token upload:
    /// - Foreground (`isBackground == false`): preserves exact caller order.
    /// - Background (`isBackground == true`): places fast-path endpoints (`!isLanOnly || isVerifiedLan`)
    ///   ahead of unverified LAN addresses (`isLanOnly && !isVerifiedLan`), and within the fast-path
    ///   moves `isActiveURL == true` candidates first (preserving relative order of the rest) so
    ///   background wakes do not waste execution budget probing unreachable home LAN IPs.
    public static func prioritizeCandidates(
        _ candidates: [PushEndpointCandidate],
        isBackground: Bool
    ) -> [PushEndpointCandidate] {
        guard isBackground else {
            return candidates
        }
        var activeFastPath: [PushEndpointCandidate] = []
        var otherFastPath: [PushEndpointCandidate] = []
        var unverifiedLan: [PushEndpointCandidate] = []

        for candidate in candidates {
            if candidate.isLanOnly && !candidate.isVerifiedLan {
                unverifiedLan.append(candidate)
            } else if candidate.isActiveURL {
                activeFastPath.append(candidate)
            } else {
                otherFastPath.append(candidate)
            }
        }
        return activeFastPath + otherFastPath + unverifiedLan
    }

    /// Returns the per-endpoint HTTP request timeout for push-token uploads.
    public static func requestTimeout(isLanOnly: Bool, isBackground: Bool) -> TimeInterval {
        if isBackground {
            return isLanOnly ? 1.2 : 6.0
        }
        return isLanOnly ? 2.5 : 10.0
    }

    /// Returns the retry delay in nanoseconds after a failed 1-based `attempt`, or `nil`
    /// once `attempt` reaches `maxAttempts`.
    public static func retryDelayNanoseconds(attempt: Int, maxAttempts: Int = 2) -> UInt64? {
        guard attempt >= 1, attempt < maxAttempts else {
            return nil
        }
        return 1_500_000_000
    }
}
