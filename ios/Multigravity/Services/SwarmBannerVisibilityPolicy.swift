import Foundation

public struct SwarmBannerHideRecord: Codable, Sendable, Equatable {
    public let hiddenAtSeq: Int
    public let allowAutoWakeOnActive: Bool
    public let updatedAt: Double

    public init(hiddenAtSeq: Int, allowAutoWakeOnActive: Bool, updatedAt: Double) {
        self.hiddenAtSeq = hiddenAtSeq
        self.allowAutoWakeOnActive = allowAutoWakeOnActive
        self.updatedAt = updatedAt
    }
}

public struct SwarmBannerActivitySnapshot: Sendable, Equatable {
    public let active: Bool
    public let workingCount: Int
    public let attentionCount: Int
    public let latestSeq: Int

    public init(active: Bool, workingCount: Int, attentionCount: Int, latestSeq: Int) {
        self.active = active
        self.workingCount = workingCount
        self.attentionCount = attentionCount
        self.latestSeq = latestSeq
    }

    public var isLive: Bool {
        active && (workingCount > 0 || attentionCount > 0)
    }

    public var isIdle: Bool {
        active && workingCount == 0 && attentionCount == 0
    }
}

/// Pure, cross-platform policy governing manual hiding and auto-resurfacing of the top Swarm banner.
/// Idle banners are NEVER auto-hidden; they stay visible until the user manually dismisses them.
public enum SwarmBannerVisibilityPolicy {
    public static let maxStoredEntries = 128

    public static func makeHideRecord(
        for snapshot: SwarmBannerActivitySnapshot,
        now: Double = Date().timeIntervalSince1970
    ) -> SwarmBannerHideRecord {
        SwarmBannerHideRecord(
            hiddenAtSeq: snapshot.latestSeq,
            allowAutoWakeOnActive: snapshot.isIdle,
            updatedAt: now
        )
    }

    public static func shouldAutoWake(
        record: SwarmBannerHideRecord,
        snapshot: SwarmBannerActivitySnapshot
    ) -> Bool {
        guard snapshot.active, record.allowAutoWakeOnActive else { return false }
        return snapshot.isLive || snapshot.latestSeq > record.hiddenAtSeq
    }

    public static func isHidden(
        record: SwarmBannerHideRecord?,
        snapshot: SwarmBannerActivitySnapshot?
    ) -> Bool {
        guard let snapshot, snapshot.active, let record else { return false }
        if shouldAutoWake(record: record, snapshot: snapshot) {
            return false
        }
        return true
    }

    public static func pruned(
        _ map: [String: SwarmBannerHideRecord],
        limit: Int = maxStoredEntries
    ) -> [String: SwarmBannerHideRecord] {
        guard map.count > limit else { return map }
        let kept = map
            .sorted { $0.value.updatedAt > $1.value.updatedAt }
            .prefix(max(1, limit))
        return Dictionary(uniqueKeysWithValues: kept.map { ($0.key, $0.value) })
    }
}

public final class SwarmBannerVisibilityStore: @unchecked Sendable {
    public static let shared = SwarmBannerVisibilityStore()

    private let defaults: UserDefaults
    private let storageKey: String
    private let lock = NSLock()
    private var records: [String: SwarmBannerHideRecord]

    public init(defaults: UserDefaults = .standard, storageKey: String = "antigravity.swarm_banner_hide_v1") {
        self.defaults = defaults
        self.storageKey = storageKey
        if let data = defaults.data(forKey: storageKey),
           let decoded = try? JSONDecoder().decode([String: SwarmBannerHideRecord].self, from: data) {
            self.records = decoded
        } else {
            self.records = [:]
        }
    }

    private static func normalizedKey(_ cascadeId: String) -> String {
        cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public func peekHidden(cascadeId: String, snapshot: SwarmBannerActivitySnapshot?) -> Bool {
        let key = Self.normalizedKey(cascadeId)
        guard !key.isEmpty else { return false }
        lock.lock()
        let rec = records[key]
        lock.unlock()
        return SwarmBannerVisibilityPolicy.isHidden(record: rec, snapshot: snapshot)
    }

    @discardableResult
    public func clearIfAutoWoken(cascadeId: String, snapshot: SwarmBannerActivitySnapshot?) -> Bool {
        let key = Self.normalizedKey(cascadeId)
        guard !key.isEmpty, let snapshot else { return false }
        lock.lock()
        defer { lock.unlock() }
        guard let rec = records[key],
              SwarmBannerVisibilityPolicy.shouldAutoWake(record: rec, snapshot: snapshot) else {
            return false
        }
        records.removeValue(forKey: key)
        persistLocked()
        return true
    }

    public func hide(
        cascadeId: String,
        snapshot: SwarmBannerActivitySnapshot,
        now: Double = Date().timeIntervalSince1970
    ) {
        let key = Self.normalizedKey(cascadeId)
        guard !key.isEmpty else { return }
        lock.lock()
        records[key] = SwarmBannerVisibilityPolicy.makeHideRecord(for: snapshot, now: now)
        records = SwarmBannerVisibilityPolicy.pruned(records)
        persistLocked()
        lock.unlock()
    }

    public func show(cascadeId: String) {
        let key = Self.normalizedKey(cascadeId)
        guard !key.isEmpty else { return }
        lock.lock()
        let removed = records.removeValue(forKey: key) != nil
        if removed { persistLocked() }
        lock.unlock()
    }

    private func persistLocked() {
        if let data = try? JSONEncoder().encode(records) {
            defaults.set(data, forKey: storageKey)
        }
    }
}
