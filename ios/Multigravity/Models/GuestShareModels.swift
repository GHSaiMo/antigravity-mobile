import Foundation
import os

/// Live state for a single-conversation scoped public share link (Refined Variant A + B1-B5).
public nonisolated struct GuestShareState: Codable, Hashable, Sendable, Identifiable {
    public var id: String { shareId }

    public let shareId: String
    public let cascadeId: String
    public let fromStepIndex: Int
    public let fromTurnNumber: Int?
    public let title: String?
    public let mode: String            // "collaborate" | "readonly"
    public let status: String          // "active" | "expired" | "revoked"
    public let permissionMode: String  // "strict" | "auto" | "turbo"
    public let shareUrl: String?
    public let expiresAt: String?
    public let graceExpiresAt: String?
    public let ttlSeconds: Int?
    public let remainingSeconds: Int
    public let guestTurnCount: Int
    public let maxGuestTurns: Int
    public let activeConns: Int?
    public let relayWebDisabled: Bool?
    public let receivedAt: Date

    public init(
        shareId: String,
        cascadeId: String,
        fromStepIndex: Int,
        fromTurnNumber: Int? = nil,
        title: String? = nil,
        mode: String = "collaborate",
        status: String = "active",
        permissionMode: String = "strict",
        shareUrl: String? = nil,
        expiresAt: String? = nil,
        graceExpiresAt: String? = nil,
        ttlSeconds: Int? = nil,
        remainingSeconds: Int = 7200,
        guestTurnCount: Int = 0,
        maxGuestTurns: Int = 30,
        activeConns: Int? = nil,
        relayWebDisabled: Bool? = nil,
        receivedAt: Date = Date()
    ) {
        self.shareId = shareId
        self.cascadeId = cascadeId
        self.fromStepIndex = fromStepIndex
        self.fromTurnNumber = fromTurnNumber
        self.title = title
        self.mode = mode
        self.status = status
        self.permissionMode = permissionMode
        self.shareUrl = shareUrl
        self.expiresAt = expiresAt
        self.graceExpiresAt = graceExpiresAt
        self.ttlSeconds = ttlSeconds
        self.remainingSeconds = remainingSeconds
        self.guestTurnCount = guestTurnCount
        self.maxGuestTurns = maxGuestTurns
        self.activeConns = activeConns
        self.relayWebDisabled = relayWebDisabled
        self.receivedAt = receivedAt
    }

    private enum CodingKeys: String, CodingKey {
        case shareId, share_id
        case cascadeId, cascade_id
        case fromStepIndex, from_step_index
        case fromTurnNumber, from_turn_number
        case title
        case mode
        case status
        case permissionMode, permission_mode
        case shareUrl, share_url
        case expiresAt, expires_at
        case graceExpiresAt, grace_expires_at
        case ttlSeconds, ttl_seconds
        case remainingSeconds, remaining_seconds
        case guestTurnCount, guest_turn_count
        case maxGuestTurns, max_guest_turns
        case activeConns, active_conns
        case relayWebDisabled, relay_web_disabled
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.shareId = (try? c.decode(String.self, forKey: .shareId))
            ?? (try? c.decode(String.self, forKey: .share_id))
            ?? ""
        self.cascadeId = (try? c.decode(String.self, forKey: .cascadeId))
            ?? (try? c.decode(String.self, forKey: .cascade_id))
            ?? ""
        self.fromStepIndex = (try? c.decode(Int.self, forKey: .fromStepIndex))
            ?? (try? c.decode(Int.self, forKey: .from_step_index))
            ?? 0
        self.fromTurnNumber = (try? c.decodeIfPresent(Int.self, forKey: .fromTurnNumber))
            ?? (try? c.decodeIfPresent(Int.self, forKey: .from_turn_number))
        self.title = try? c.decodeIfPresent(String.self, forKey: .title)
        self.mode = (try? c.decode(String.self, forKey: .mode)) ?? "collaborate"
        self.status = (try? c.decode(String.self, forKey: .status)) ?? "active"
        self.permissionMode = (try? c.decode(String.self, forKey: .permissionMode))
            ?? (try? c.decode(String.self, forKey: .permission_mode))
            ?? "strict"
        self.shareUrl = (try? c.decodeIfPresent(String.self, forKey: .shareUrl))
            ?? (try? c.decodeIfPresent(String.self, forKey: .share_url))
        self.expiresAt = (try? c.decodeIfPresent(String.self, forKey: .expiresAt))
            ?? (try? c.decodeIfPresent(String.self, forKey: .expires_at))
        self.graceExpiresAt = (try? c.decodeIfPresent(String.self, forKey: .graceExpiresAt))
            ?? (try? c.decodeIfPresent(String.self, forKey: .grace_expires_at))
        self.ttlSeconds = (try? c.decodeIfPresent(Int.self, forKey: .ttlSeconds))
            ?? (try? c.decodeIfPresent(Int.self, forKey: .ttl_seconds))
        self.remainingSeconds = (try? c.decode(Int.self, forKey: .remainingSeconds))
            ?? (try? c.decode(Int.self, forKey: .remaining_seconds))
            ?? 0
        self.guestTurnCount = (try? c.decode(Int.self, forKey: .guestTurnCount))
            ?? (try? c.decode(Int.self, forKey: .guest_turn_count))
            ?? 0
        self.maxGuestTurns = (try? c.decode(Int.self, forKey: .maxGuestTurns))
            ?? (try? c.decode(Int.self, forKey: .max_guest_turns))
            ?? 30
        self.activeConns = (try? c.decodeIfPresent(Int.self, forKey: .activeConns))
            ?? (try? c.decodeIfPresent(Int.self, forKey: .active_conns))
        self.relayWebDisabled = (try? c.decodeIfPresent(Bool.self, forKey: .relayWebDisabled))
            ?? (try? c.decodeIfPresent(Bool.self, forKey: .relay_web_disabled))
        self.receivedAt = Date()
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(shareId, forKey: .shareId)
        try c.encode(cascadeId, forKey: .cascadeId)
        try c.encode(fromStepIndex, forKey: .fromStepIndex)
        try c.encodeIfPresent(fromTurnNumber, forKey: .fromTurnNumber)
        try c.encodeIfPresent(title, forKey: .title)
        try c.encode(mode, forKey: .mode)
        try c.encode(status, forKey: .status)
        try c.encode(permissionMode, forKey: .permissionMode)
        try c.encodeIfPresent(shareUrl, forKey: .shareUrl)
        try c.encodeIfPresent(expiresAt, forKey: .expiresAt)
        try c.encodeIfPresent(graceExpiresAt, forKey: .graceExpiresAt)
        try c.encodeIfPresent(ttlSeconds, forKey: .ttlSeconds)
        try c.encode(remainingSeconds, forKey: .remainingSeconds)
        try c.encode(guestTurnCount, forKey: .guestTurnCount)
        try c.encode(maxGuestTurns, forKey: .maxGuestTurns)
        try c.encodeIfPresent(activeConns, forKey: .activeConns)
        try c.encodeIfPresent(relayWebDisabled, forKey: .relayWebDisabled)
    }

    public static func == (lhs: GuestShareState, rhs: GuestShareState) -> Bool {
        lhs.shareId == rhs.shareId
            && lhs.cascadeId == rhs.cascadeId
            && lhs.fromStepIndex == rhs.fromStepIndex
            && lhs.mode == rhs.mode
            && lhs.status == rhs.status
            && lhs.permissionMode == rhs.permissionMode
            && lhs.shareUrl == rhs.shareUrl
            && lhs.expiresAt == rhs.expiresAt
            && lhs.guestTurnCount == rhs.guestTurnCount
    }

    public func hash(into hasher: inout Hasher) {
        hasher.combine(shareId)
        hasher.combine(cascadeId)
        hasher.combine(fromStepIndex)
        hasher.combine(mode)
        hasher.combine(status)
        hasher.combine(permissionMode)
        hasher.combine(expiresAt)
    }

    public var isActive: Bool { status == "active" }
    public var isExpired: Bool { status == "expired" }
    public var isReadOnly: Bool { mode == "readonly" }

    public var normalizedPermissionMode: String {
        switch permissionMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "auto", "smart_auto": return "auto"
        case "turbo": return "turbo"
        default: return "strict"
        }
    }

    public func liveRemainingSeconds(at now: Date) -> Int {
        if status != "active" { return 0 }
        if let expStr = expiresAt, let expDate = Self.parseISO8601(expStr) {
            return max(0, Int(expDate.timeIntervalSince(now)))
        }
        let elapsed = Int(now.timeIntervalSince(receivedAt))
        return max(0, remainingSeconds - max(0, elapsed))
    }

    public func isEffectivelyExpired(at now: Date) -> Bool {
        if status == "expired" { return true }
        if status == "active" && liveRemainingSeconds(at: now) <= 0 { return true }
        return false
    }

    public func formattedCountdown(at now: Date) -> String {
        let s = liveRemainingSeconds(at: now)
        let h = s / 3600
        let m = (s % 3600) / 60
        let r = s % 60
        if h > 0 {
            return String(format: "%d:%02d", h, m)
        }
        return String(format: "%02d:%02d", m, r)
    }

    private nonisolated struct GuestShareISOFormatters: @unchecked Sendable {
        let withFrac: ISO8601DateFormatter
        let plain: ISO8601DateFormatter
        init() {
            let f1 = ISO8601DateFormatter()
            f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFrac = f1
            let f2 = ISO8601DateFormatter()
            f2.formatOptions = [.withInternetDateTime]
            self.plain = f2
        }
    }

    private nonisolated static let isoFormattersLock = OSAllocatedUnfairLock(initialState: GuestShareISOFormatters())

    private static func parseISO8601(_ str: String) -> Date? {
        isoFormattersLock.withLock { fmts in
            fmts.withFrac.date(from: str) ?? fmts.plain.date(from: str)
        }
    }

    public func withUpdatedPermissionMode(_ mode: String) -> GuestShareState {
        GuestShareState(
            shareId: shareId,
            cascadeId: cascadeId,
            fromStepIndex: fromStepIndex,
            fromTurnNumber: fromTurnNumber,
            title: title,
            mode: self.mode,
            status: status,
            permissionMode: mode,
            shareUrl: shareUrl,
            expiresAt: expiresAt,
            graceExpiresAt: graceExpiresAt,
            ttlSeconds: ttlSeconds,
            remainingSeconds: remainingSeconds,
            guestTurnCount: guestTurnCount,
            maxGuestTurns: maxGuestTurns,
            activeConns: activeConns,
            relayWebDisabled: relayWebDisabled,
            receivedAt: receivedAt
        )
    }
}

public struct GuestShareCreatePrompt: Identifiable, Equatable, Sendable {
    public let id = UUID()
    public let cascadeId: String
    public let fromStepIndex: Int
    public let fromTurnNumber: Int

    public init(cascadeId: String, fromStepIndex: Int, fromTurnNumber: Int) {
        self.cascadeId = cascadeId
        self.fromStepIndex = fromStepIndex
        self.fromTurnNumber = fromTurnNumber
    }
}

public struct GuestShareElevatedRiskPrompt: Identifiable, Equatable, Sendable {
    public let id = UUID()
    public let targetMode: String            // "auto" | "turbo"
    public let rawRequestMode: String        // "auto" | "turbo" | "inherit"
    public let isReenablingCollaborate: Bool // B3: readonly -> collaborate while elevated
    public let shareId: String?

    public init(
        targetMode: String,
        rawRequestMode: String,
        isReenablingCollaborate: Bool = false,
        shareId: String? = nil
    ) {
        self.targetMode = targetMode
        self.rawRequestMode = rawRequestMode
        self.isReenablingCollaborate = isReenablingCollaborate
        self.shareId = shareId
    }
}
