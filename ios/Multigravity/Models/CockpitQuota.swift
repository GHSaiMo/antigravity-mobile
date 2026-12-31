import Foundation
import os

public struct CockpitQuotaResponse: Codable, Sendable {
    public let currentAccount: CockpitAccountQuota?
    public let accounts: [CockpitAccountQuota]
    public let updatedAt: Int64
    /// "cockpit" or "live"; nil from older gateways.
    public let source: String?
    /// nil from older gateways (treated as installed).
    public let cockpitInstalled: Bool?
    public let cockpitHint: String?
    /// Refresh outcome returned by POST /api/v1/cockpit/refresh:
    /// "refreshed" | "in_flight" | "cooldown" | "cockpit_offline" | "no_backups".
    public let refreshStatus: String?
    public let cooldownRemainingSec: Int?
    /// Monotonic account generation counter from the gateway; increments on account switch or sign-out.
    public let accountEpoch: UInt64?
    
    /// 网关未配置 Cockpit 时为 true,此时只有当前账号的实时额度。
    public var needsCockpitInstall: Bool { cockpitInstalled == false }

    /// True when `currentAccount` is present and has at least one displayable quota bucket.
    public var hasDisplayableCurrentAccountQuota: Bool {
        currentAccount?.hasDisplayableQuota == true
    }
    
    public init(
        currentAccount: CockpitAccountQuota?,
        accounts: [CockpitAccountQuota],
        updatedAt: Int64,
        source: String? = nil,
        cockpitInstalled: Bool? = nil,
        cockpitHint: String? = nil,
        refreshStatus: String? = nil,
        cooldownRemainingSec: Int? = nil,
        accountEpoch: UInt64? = nil
    ) {
        self.currentAccount = currentAccount
        self.accounts = accounts
        self.updatedAt = updatedAt
        self.source = source
        self.cockpitInstalled = cockpitInstalled
        self.cockpitHint = cockpitHint
        self.refreshStatus = refreshStatus
        self.cooldownRemainingSec = cooldownRemainingSec
        self.accountEpoch = accountEpoch
    }
    
    enum CodingKeys: String, CodingKey {
        case currentAccount = "current_account"
        case accounts
        case updatedAt = "updated_at"
        case source
        case cockpitInstalled = "cockpit_installed"
        case cockpitHint = "cockpit_hint"
        case refreshStatus = "refresh_status"
        case cooldownRemainingSec = "cooldown_remaining_sec"
        case accountEpoch = "account_epoch"
    }

    public struct MergeOutcome: Sendable {
        public let response: CockpitQuotaResponse
        public let accepted: Bool
        public let preservedExistingCurrentAccount: Bool
    }

    public func withAccountEpoch(_ newEpoch: UInt64) -> CockpitQuotaResponse {
        CockpitQuotaResponse(
            currentAccount: currentAccount,
            accounts: accounts,
            updatedAt: updatedAt,
            source: source,
            cockpitInstalled: cockpitInstalled,
            cockpitHint: cockpitHint,
            refreshStatus: refreshStatus,
            cooldownRemainingSec: cooldownRemainingSec,
            accountEpoch: newEpoch
        )
    }

    /// Merges an incoming `/api/v1/cockpit/quotas` (or `/refresh`) snapshot against the currently displayed one.
    /// - Drops overlapping out-of-order responses from an older `accountEpoch` unless `allowEpochReset` is true
    ///   (indicating the request was initiated strictly after `existing` was already applied, so a smaller
    ///   `accountEpoch` proves the gateway restarted and reset its counter).
    /// - When the incoming response has no displayable `currentAccount` under the same epoch (or transiently after
    ///   a gateway restart), preserves `existing.currentAccount` so the top quota bar does not blink out while
    ///   updating `accountEpoch` to the incoming baseline.
    /// - When `accountEpoch` advances (real account switch or explicit sign-out), allows clearing stale prior account data.
    public static func mergeIncoming(
        existing: CockpitQuotaResponse?,
        incoming: CockpitQuotaResponse,
        allowEpochReset: Bool = false
    ) -> MergeOutcome {
        let existingEpoch = existing?.accountEpoch ?? 0
        let incomingEpoch = incoming.accountEpoch ?? 0
        let isEpochRegression = existingEpoch > 0 && incomingEpoch > 0 && incomingEpoch < existingEpoch

        if let existing, isEpochRegression, !allowEpochReset {
            return MergeOutcome(
                response: existing,
                accepted: false,
                preservedExistingCurrentAccount: false
            )
        }

        if incoming.hasDisplayableCurrentAccountQuota {
            return MergeOutcome(
                response: incoming,
                accepted: true,
                preservedExistingCurrentAccount: false
            )
        }

        let isNewerEpoch = existingEpoch > 0 && incomingEpoch > existingEpoch
        if let existing, existing.hasDisplayableCurrentAccountQuota, !isNewerEpoch {
            let merged = CockpitQuotaResponse(
                currentAccount: existing.currentAccount,
                accounts: incoming.accounts.isEmpty ? existing.accounts : incoming.accounts,
                updatedAt: existing.updatedAt,
                source: incoming.source ?? existing.source,
                cockpitInstalled: incoming.cockpitInstalled ?? existing.cockpitInstalled,
                cockpitHint: incoming.cockpitHint ?? existing.cockpitHint,
                refreshStatus: incoming.refreshStatus,
                cooldownRemainingSec: incoming.cooldownRemainingSec,
                accountEpoch: incomingEpoch > 0 ? incoming.accountEpoch : existing.accountEpoch
            )
            return MergeOutcome(
                response: merged,
                accepted: true,
                preservedExistingCurrentAccount: true
            )
        }

        return MergeOutcome(
            response: incoming,
            accepted: true,
            preservedExistingCurrentAccount: false
        )
    }

    /// Determines whether a non-forced `fetchQuotas` call should be skipped.
    /// Only applies the full `refreshInterval` (5m) when a displayable `currentAccount` is present;
    /// empty/degraded responses use the short `emptyRetryInterval` instead of locking out for 5 minutes.
    public static func shouldThrottleQuotaFetch(
        force: Bool,
        now: Date,
        lastValidFetchTime: Date,
        lastEmptyAttemptTime: Date,
        currentResponse: CockpitQuotaResponse?,
        refreshInterval: TimeInterval,
        emptyRetryInterval: TimeInterval
    ) -> Bool {
        guard !force else { return false }
        if currentResponse?.hasDisplayableCurrentAccountQuota == true {
            let elapsed = now.timeIntervalSince(lastValidFetchTime)
            if elapsed >= 0 && elapsed < refreshInterval {
                return true
            }
        }
        let emptyElapsed = now.timeIntervalSince(lastEmptyAttemptTime)
        if emptyElapsed >= 0 && emptyElapsed < emptyRetryInterval {
            return true
        }
        return false
    }
    public func tierQuotaSummaries(family: QuotaSummaryFamily) -> [TierQuotaSummary] {
        TierQuotaSummary.summarize(accounts: allAccountsForSummary, family: family)
    }

    /// Deduplicates `currentAccount` and `accounts`, preferring `currentAccount` when the same
    /// id or email appears in both so live readings always take precedence over cached snapshots.
    public var allAccountsForSummary: [CockpitAccountQuota] {
        var result: [CockpitAccountQuota] = []
        var seenIDs = Set<String>()
        var seenEmails = Set<String>()

        func appendUnique(_ acc: CockpitAccountQuota) {
            let emailKey = acc.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if seenIDs.contains(acc.id) || (!emailKey.isEmpty && seenEmails.contains(emailKey)) {
                return
            }
            seenIDs.insert(acc.id)
            if !emailKey.isEmpty {
                seenEmails.insert(emailKey)
            }
            result.append(acc)
        }

        if let cur = currentAccount {
            appendUnique(cur)
        }
        for acc in accounts {
            appendUnique(acc)
        }
        return result
    }

    /// Progressive multi-account gate: single-account users (or 1 paid + FREE setups where only
    /// a single paid account would be summarized) remain 100% untouched with zero UI intrusion.
    public var hasMultiAccountTierSummary: Bool {
        let all = allAccountsForSummary
        guard all.count >= 2 else { return false }
        let paidCount = all.filter { acc in
            acc.hasNonPlaceholderQuota && TierQuotaSummary.TierGroup.classify(subscriptionTier: acc.subscriptionTier) != nil
        }.count
        return paidCount >= 2
    }

    public var excludedFreeAccountCount: Int {
        allAccountsForSummary.filter { $0.isFreeTier }.count
    }
}

public enum QuotaSummaryFamily: String, CaseIterable, Sendable {
    case gemini = "Gemini"
    case claude = "Claude"
}

public enum TierQuotaSummaryDisplayMode: String, CaseIterable, Sendable {
    case off = "off"
    case compact = "compact"
    case expanded = "expanded"

    public var shortTitle: String {
        switch self {
        case .off: return String(localized: "关闭")
        case .compact: return String(localized: "摘要条")
        case .expanded: return String(localized: "展开卡片")
        }
    }
}

/// Aggregated remaining-quota summary grouped by canonical gateway subscription tier.
public struct TierQuotaSummary: Equatable, Identifiable, Sendable {
    public enum TierGroup: String, CaseIterable, Sendable {
        case ultra = "ULTRA"
        case pro = "PRO"

        public var displayName: String { rawValue }

        public static func classify(subscriptionTier: String?) -> TierGroup? {
            let upper = (subscriptionTier ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
            guard !upper.isEmpty else { return nil }
            if upper.contains("ULTRA") {
                return .ultra
            }
            if upper == "PRO" || upper.contains(" PRO") || upper.hasPrefix("PRO ") {
                return .pro
            }
            return nil
        }
    }

    public let tier: TierGroup
    public let accountCount: Int
    public let shortValues: [Double]
    public let weekValues: [Double]

    public var id: String { tier.rawValue }
    public var shortCount: Int { shortValues.count }
    public var weekCount: Int { weekValues.count }
    public var shortTotal: Double { shortValues.reduce(0, +) }
    public var weekTotal: Double { weekValues.reduce(0, +) }

    public var shortAverage: Double? {
        shortCount > 0 ? shortTotal / Double(shortCount) : nil
    }

    public var weekAverage: Double? {
        weekCount > 0 ? weekTotal / Double(weekCount) : nil
    }

    public var shortText: String {
        Self.formatTotal(shortTotal, count: shortCount)
    }

    public var weekText: String {
        Self.formatTotal(weekTotal, count: weekCount)
    }

    public var shortCompactText: String {
        Self.formatCompactTotal(shortTotal, count: shortCount)
    }

    public static func formatTotal(_ value: Double, count: Int) -> String {
        guard count > 0 else { return "--" }
        let rounded = (value * 10).rounded() / 10
        if abs(rounded.rounded() - rounded) < 0.001 {
            return AppUILanguage.formatPercent(rounded.rounded(), decimals: 0)
        }
        return AppUILanguage.formatPercent(rounded, decimals: 1)
    }

    public static func formatCompactTotal(_ value: Double, count: Int) -> String {
        guard count > 0 else { return "--" }
        return AppUILanguage.formatPercent(value.rounded(), decimals: 0)
    }

    public static func summarize(accounts: [CockpitAccountQuota], family: QuotaSummaryFamily) -> [TierQuotaSummary] {
        struct Accumulator {
            var accountCount = 0
            var shortValues: [Double] = []
            var weekValues: [Double] = []
        }

        var bucketsByTier: [TierGroup: Accumulator] = [:]
        for acc in accounts {
            guard acc.hasNonPlaceholderQuota,
                  let group = TierGroup.classify(subscriptionTier: acc.subscriptionTier) else {
                continue
            }
            var accTotals = bucketsByTier[group] ?? Accumulator()
            accTotals.accountCount += 1

            let shortBucket = (family == .gemini) ? acc.gemini5h : acc.claude5h
            if let shortBucket, !shortBucket.isSyntheticPlaceholder {
                accTotals.shortValues.append(shortBucket.remainingPercent)
            }

            let weekBucket = (family == .gemini) ? acc.geminiWeekly : acc.claudeWeekly
            if let weekBucket, !weekBucket.isSyntheticPlaceholder {
                accTotals.weekValues.append(weekBucket.remainingPercent)
            }

            bucketsByTier[group] = accTotals
        }

        return TierGroup.allCases.compactMap { group in
            guard let acc = bucketsByTier[group], acc.accountCount > 0 else { return nil }
            return TierQuotaSummary(
                tier: group,
                accountCount: acc.accountCount,
                shortValues: acc.shortValues,
                weekValues: acc.weekValues
            )
        }
    }
}

public enum QuotaBucketKind: String, CaseIterable, Codable, Sendable {
    case auto = "auto"
    case gemini5h = "gemini_5h"
    case geminiWeekly = "gemini_weekly"
    case claude5h = "claude_5h"
    case claudeWeekly = "claude_weekly"

    public var displayTitle: String {
        switch self {
        case .auto: return String(localized: "自动最紧")
        case .gemini5h: return String(localized: "Gemini · 5h")
        case .geminiWeekly: return String(localized: "Gemini · Weekly")
        case .claude5h: return String(localized: "Claude · 5h")
        case .claudeWeekly: return String(localized: "Claude · Weekly")
        }
    }

    public var paceWindowHours: Double {
        switch self {
        case .gemini5h, .claude5h:
            return 5.0
        case .geminiWeekly, .claudeWeekly, .auto:
            return 168.0
        }
    }
}

public struct BankedQuotaReset: Codable, Identifiable, Sendable, Equatable {
    public let resetId: String
    public let displayLabel: String?
    public let expireTime: String?
    public let claimable: Bool
    public let ineligibleReason: String?
    public let remainingCount: Int
    public let bucketIds: [String]?

    public var id: String { resetId }

    enum CodingKeys: String, CodingKey {
        case resetId = "reset_id"
        case displayLabel = "display_label"
        case expireTime = "expire_time"
        case claimable
        case ineligibleReason = "ineligible_reason"
        case remainingCount = "remaining_count"
        case bucketIds = "bucket_ids"
    }

    public var resolvedTitle: String {
        let trimmed = displayLabel?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmed.isEmpty ? String(localized: "重置卡") : trimmed
    }

    public var scopePills: [String] {
        var hasG5 = false
        var hasGW = false
        var hasC5 = false
        var hasCW = false
        var hasArgon = false
        var extras: [String] = []
        var seenExtras = Set<String>()

        if let ids = bucketIds, !ids.isEmpty {
            for raw in ids {
                let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                if trimmed.isEmpty { continue }
                let norm = trimmed.lowercased()
                    .replacingOccurrences(of: "_", with: "-")
                switch norm {
                case "gemini-5h":
                    hasG5 = true
                case "gemini-weekly":
                    hasGW = true
                case "3p-5h", "claude-5h":
                    hasC5 = true
                case "3p-weekly", "claude-weekly":
                    hasCW = true
                default:
                    if norm.contains("argon") {
                        hasArgon = true
                    } else if seenExtras.insert(trimmed).inserted {
                        extras.append(trimmed)
                    }
                }
            }
        }

        let hasAnyKnown = hasG5 || hasGW || hasC5 || hasCW || hasArgon
        var pills: [String] = []
        if (!hasAnyKnown && extras.isEmpty) || (hasG5 && hasGW && hasC5 && hasCW) {
            pills = [String(localized: "全部额度"), String(localized: "5h + 周限")]
        } else if hasG5 && hasC5 && !hasGW && !hasCW {
            pills = [String(localized: "全模型"), String(localized: "仅 5h")]
        } else if hasGW && hasCW && !hasG5 && !hasC5 {
            pills = [String(localized: "全模型"), String(localized: "仅周限")]
        } else if hasG5 && hasGW && !hasC5 && !hasCW {
            pills = ["Gemini", String(localized: "5h + 周限")]
        } else if hasC5 && hasCW && !hasG5 && !hasGW {
            pills = ["Claude", String(localized: "5h + 周限")]
        } else {
            if hasG5 { pills.append(String(localized: "Gemini · 5h")) }
            if hasGW { pills.append(String(localized: "Gemini · Weekly")) }
            if hasC5 { pills.append(String(localized: "Claude · 5h")) }
            if hasCW { pills.append(String(localized: "Claude · Weekly")) }
        }
        if hasArgon {
            pills.append("Argon")
        }
        pills.append(contentsOf: extras)
        return pills
    }

    public var scopeSortRank: Int {
        guard let ids = bucketIds, !ids.isEmpty else { return 0 }
        var hasG5 = false, hasGW = false, hasC5 = false, hasCW = false
        for raw in ids {
            let norm = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                .lowercased()
                .replacingOccurrences(of: "_", with: "-")
            switch norm {
            case "gemini-5h": hasG5 = true
            case "gemini-weekly": hasGW = true
            case "3p-5h", "claude-5h": hasC5 = true
            case "3p-weekly", "claude-weekly": hasCW = true
            default: break
            }
        }
        if hasG5 && hasGW && hasC5 && hasCW { return 0 }
        if (hasG5 && hasC5) || (hasGW && hasCW) || (hasG5 && hasGW) || (hasC5 && hasCW) { return 1 }
        return 2
    }

    public var formattedBuckets: String? {
        let pills = scopePills
        return pills.isEmpty ? nil : pills.joined(separator: " · ")
    }

    private static let isoFormatterWithFraction: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoFormatterBasic: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let expireDateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = .autoupdatingCurrent
        f.dateFormat = "MM/dd"
        return f
    }()

    public var expireDate: Date? {
        guard let raw = expireTime?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        if let d = Self.isoFormatterWithFraction.date(from: raw) { return d }
        if let d = Self.isoFormatterBasic.date(from: raw) { return d }
        return nil
    }

    public var isExpired: Bool {
        if let d = expireDate, d.timeIntervalSinceNow <= 0 {
            return true
        }
        let reason = (ineligibleReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        return reason.contains("EXPIRED")
    }

    public var effectiveClaimable: Bool {
        claimable && !isExpired
    }

    public var isExpiringSoon: Bool {
        guard !isExpired, let d = expireDate else { return false }
        let rem = d.timeIntervalSinceNow
        return rem > 0 && rem <= 48 * 3600
    }

    public var expireDaysLeft: Int? {
        guard let d = expireDate else { return nil }
        let rem = d.timeIntervalSinceNow
        if rem <= 0 { return 0 }
        return max(Int(ceil(rem / 86400.0)), 0)
    }

    public var formattedExpireDateOnly: String? {
        guard let d = expireDate else { return nil }
        return Self.expireDateFormatter.string(from: d)
    }

    public var formattedExpireLabel: String? {
        guard let mmdd = formattedExpireDateOnly else { return nil }
        if isExpiringSoon {
            return String(localized: "\(mmdd) 临期")
        }
        return String(localized: "\(mmdd) 过期")
    }

    public var formattedLongExpireLabel: String? {
        guard let mmdd = formattedExpireDateOnly else { return nil }
        if isExpired {
            return String(localized: "已过期")
        }
        let days = expireDaysLeft ?? 0
        return String(localized: "\(mmdd) 过期（剩 \(days) 天）", locale: AppUILanguage.westernDigitLocale)
    }

    public var isUsageBelowThreshold: Bool {
        (ineligibleReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased().contains("USAGE_BELOW_THRESHOLD")
    }

    public var isPlanManagerOnly: Bool {
        (ineligibleReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased().contains("PLAN_MANAGER_ONLY")
    }

    public func hasQuotaToSpare(in account: CockpitAccountQuota) -> Bool {
        guard let ids = bucketIds, !ids.isEmpty else { return false }
        var values: [Double] = []
        for raw in ids {
            let norm = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                .lowercased()
                .replacingOccurrences(of: "_", with: "-")
            let bucket: CockpitQuotaBucket?
            switch norm {
            case "gemini-5h": bucket = account.gemini5h
            case "gemini-weekly": bucket = account.geminiWeekly
            case "3p-5h", "claude-5h": bucket = account.claude5h
            case "3p-weekly", "claude-weekly": bucket = account.claudeWeekly
            default: bucket = nil
            }
            if let pct = bucket?.remainingPercent {
                values.append(pct)
            }
        }
        return !values.isEmpty && values.allSatisfy { $0 >= 20.0 }
    }

    public var statusLabel: String {
        if isExpired {
            return String(localized: "已过期")
        }
        if effectiveClaimable {
            return String(localized: "可核销")
        }
        let reason = (ineligibleReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        if reason.contains("USAGE_BELOW_THRESHOLD") {
            return String(localized: "未达阈值")
        }
        if reason.contains("PLAN_MANAGER_ONLY") {
            return String(localized: "仅方案管理员")
        }
        return String(localized: "暂不可用")
    }

    public static func sortDisplayOrder(_ lhs: BankedQuotaReset, _ rhs: BankedQuotaReset) -> Bool {
        let lTier = lhs.effectiveClaimable ? 0 : (lhs.isExpired ? 2 : 1)
        let rTier = rhs.effectiveClaimable ? 0 : (rhs.isExpired ? 2 : 1)
        if lTier != rTier { return lTier < rTier }

        switch (lhs.expireDate, rhs.expireDate) {
        case let (ld?, rd?) where ld != rd:
            return ld < rd
        case (_?, nil):
            return true
        case (nil, _?):
            return false
        default:
            break
        }

        if lhs.scopeSortRank != rhs.scopeSortRank {
            return lhs.scopeSortRank < rhs.scopeSortRank
        }
        return lhs.resetId < rhs.resetId
    }
}

public struct CockpitAccountQuota: Codable, Identifiable, Sendable {
    public let id: String
    public let email: String
    public let name: String
    public let subscriptionTier: String?
    public let organizationName: String?
    public let licenseType: String?
    public let isCurrent: Bool
    public let claude5h: CockpitQuotaBucket?
    public let claudeWeekly: CockpitQuotaBucket?
    public let gemini5h: CockpitQuotaBucket?
    public let geminiWeekly: CockpitQuotaBucket?
    public let gemini4Argon: CockpitQuotaBucket?
    public let bankedResets: [BankedQuotaReset]?
    public let updatedAt: Int64
    
    enum CodingKeys: String, CodingKey {
        case id, email, name
        case subscriptionTier = "subscription_tier"
        case organizationName = "organization_name"
        case licenseType = "license_type"
        case isCurrent = "is_current"
        case claude5h = "claude_5h"
        case claudeWeekly = "claude_weekly"
        case gemini5h = "gemini_5h"
        case geminiWeekly = "gemini_weekly"
        case gemini4Argon = "gemini_4_argon"
        case bankedResets = "banked_resets"
        case updatedAt = "updated_at"
    }

    public var hasNonPlaceholderQuota: Bool {
        [gemini5h, geminiWeekly, claude5h, claudeWeekly].contains { bucket in
            guard let bucket else { return false }
            return !bucket.isSyntheticPlaceholder
        }
    }

    public var activeBankedResets: [BankedQuotaReset] {
        (bankedResets ?? [])
            .filter { $0.remainingCount > 0 }
            .sorted(by: BankedQuotaReset.sortDisplayOrder)
    }
    
    public var displayName: String {
        if !name.isEmpty {
            return "\(name) (\(email))"
        }
        return email
    }

    public var isFreeTier: Bool {
        subscriptionTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() == "FREE" ||
            (gemini5h == nil && claude5h == nil)
    }

    /// True when the account has at least one quota bucket that can be displayed in the quota bar.
    public var hasDisplayableQuota: Bool {
        resolvedQuotaDisplay(preferred: .auto) != nil
    }

    public func bucket(for kind: QuotaBucketKind) -> CockpitQuotaBucket? {
        switch kind {
        case .auto: return nil
        case .gemini5h: return gemini5h
        case .geminiWeekly: return geminiWeekly
        case .claude5h: return claude5h
        case .claudeWeekly: return claudeWeekly
        }
    }

    /// Resolves the effective quota kind and bucket to display on the home quota bar,
    /// falling back gracefully when the preferred bucket is unavailable (e.g. FREE accounts).
    /// When `preferred == .auto`, automatically selects the tightest (lowest remaining %) bucket.
    public func resolvedQuotaDisplay(preferred: QuotaBucketKind) -> (kind: QuotaBucketKind, bucket: CockpitQuotaBucket)? {
        let candidatesOrder: [QuotaBucketKind] = isFreeTier
            ? [.geminiWeekly]
            : [.gemini5h, .geminiWeekly, .claude5h, .claudeWeekly]
        if preferred == .auto {
            var tightest: (kind: QuotaBucketKind, bucket: CockpitQuotaBucket)?
            for kind in candidatesOrder {
                guard let b = bucket(for: kind) else { continue }
                if let cur = tightest {
                    if b.remainingPercent < cur.bucket.remainingPercent {
                        tightest = (kind, b)
                    }
                } else {
                    tightest = (kind, b)
                }
            }
            return tightest
        }
        if candidatesOrder.contains(preferred), let selected = bucket(for: preferred) {
            return (preferred, selected)
        }
        for kind in candidatesOrder {
            if let fallback = bucket(for: kind) {
                return (kind, fallback)
            }
        }
        return nil
    }
}

public struct CockpitQuotaBucket: Codable, Sendable {
    public let remainingFraction: Double
    public let remainingPercent: Double
    public let resetTime: String?
    public let resetFriendly: String?
    public let estCycleUsedTokens: Int64?
    public let estRemainingTokens: Int64?
    public let estTotalTokens: Int64?
    public let estReliable: Bool?
    public let isPlaceholder: Bool?
    
    enum CodingKeys: String, CodingKey {
        case remainingFraction = "remaining_fraction"
        case remainingPercent = "remaining_percent"
        case resetTime = "reset_time"
        case resetFriendly = "reset_friendly"
        case estCycleUsedTokens = "est_cycle_used_tokens"
        case estRemainingTokens = "est_remaining_tokens"
        case estTotalTokens = "est_total_tokens"
        case estReliable = "est_reliable"
        case isPlaceholder = "is_placeholder"
    }

    public var isSyntheticPlaceholder: Bool {
        isPlaceholder == true
    }

    /// Compact reset display for space-constrained single-line bars (e.g. top `QuotaStatusBarView`):
    /// localizes status words (`已就绪` / `未知` / `配额充足`) while preserving universal compact
    /// `d` / `h` / `m` countdown notation (`1h 36m`, `42m`, `<1m`) so the progress bar stays readable.
    public static func compactResetFriendly(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return trimmed }
        let lower = trimmed.lowercased()
        if trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" || lower == "ready" {
            return String(localized: "已就绪")
        }
        if trimmed == "未知" || lower == "unknown" {
            return String(localized: "未知")
        }
        if trimmed == "配额充足" || trimmed == "配額充足" {
            return String(localized: "配额充足")
        }
        return trimmed
    }

    public static func localizedResetFriendly(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return trimmed }
        let lower = trimmed.lowercased()
        if trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" || lower == "ready" {
            return String(localized: "已就绪")
        }
        if trimmed == "未知" || lower == "unknown" {
            return String(localized: "未知")
        }
        if trimmed == "配额充足" || trimmed == "配額充足" {
            return String(localized: "配额充足")
        }
        let lang = AppUILanguage.current
        guard lang != .en else { return trimmed }
        // Convert Go gateway compact English duration units (e.g. "3d 11h 34m", "7h 3m", "<1m")
        guard let regex = Self.compactDurationRegex else {
            return trimmed
        }
        let ns = trimmed as NSString
        let matches = regex.matches(in: trimmed, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else { return trimmed }
        var out = trimmed
        for match in matches.reversed() {
            let fullRange = match.range
            let token = ns.substring(with: fullRange)
            let isLessThan = token.hasPrefix("<")
            let num = ns.substring(with: match.range(at: 1))
            let unit = ns.substring(with: match.range(at: 2))
            let localizedUnit: String
            switch (lang, unit) {
            case (.tr, "d"): localizedUnit = "g"
            case (.tr, "h"): localizedUnit = "sa"
            case (.tr, "m"): localizedUnit = "dk"
            case (.zhHans, "d"): localizedUnit = "天"
            case (.zhHans, "h"): localizedUnit = "小时"
            case (.zhHans, "m"): localizedUnit = "分"
            case (.zhHant, "d"): localizedUnit = "天"
            case (.zhHant, "h"): localizedUnit = "小時"
            case (.zhHant, "m"): localizedUnit = "分"
            case (.ja, "d"): localizedUnit = "日"
            case (.ja, "h"): localizedUnit = "時間"
            case (.ja, "m"): localizedUnit = "分"
            case (.vi, "d"): localizedUnit = "ng"
            case (.vi, "h"): localizedUnit = "g"
            case (.vi, "m"): localizedUnit = "p"
            case (.ko, "d"): localizedUnit = "일"
            case (.ko, "h"): localizedUnit = "시간"
            case (.ko, "m"): localizedUnit = "분"
            case (.ru, "d"): localizedUnit = "д"
            case (.ru, "h"): localizedUnit = "ч"
            case (.ru, "m"): localizedUnit = "м"
            case (.de, "d"): localizedUnit = "T"
            case (.de, "h"): localizedUnit = "h"
            case (.de, "m"): localizedUnit = "m"
            case (.fr, "d"): localizedUnit = "j"
            case (.fr, "h"): localizedUnit = "h"
            case (.fr, "m"): localizedUnit = "m"
            case (.id, "d"): localizedUnit = "hr"
            case (.id, "h"): localizedUnit = "j"
            case (.id, "m"): localizedUnit = "m"
            case (.th, "d"): localizedUnit = "วัน"
            case (.th, "h"): localizedUnit = "ชม."
            case (.th, "m"): localizedUnit = "น."
            case (.it, "d"): localizedUnit = "g"
            case (.it, "h"): localizedUnit = "h"
            case (.it, "m"): localizedUnit = "m"
            case (.pl, "d"): localizedUnit = "d"
            case (.pl, "h"): localizedUnit = "h"
            case (.pl, "m"): localizedUnit = "m"
            case (.ar, "d"): localizedUnit = "ي"
            case (.ar, "h"): localizedUnit = "س"
            case (.ar, "m"): localizedUnit = "د"
            case (.uk, "d"): localizedUnit = "д"
            case (.uk, "h"): localizedUnit = "год"
            case (.uk, "m"): localizedUnit = "хв"
            case (.he, "d"): localizedUnit = "י'"
            case (.he, "h"): localizedUnit = "ש'"
            case (.he, "m"): localizedUnit = "ד'"
            case (.ms, "d"): localizedUnit = "hr"
            case (.ms, "h"): localizedUnit = "j"
            case (.ms, "m"): localizedUnit = "m"
            default: localizedUnit = unit
            }
            let replacement = "\(isLessThan ? "<" : "")\(num)\(localizedUnit)"
            if let swiftRange = Range(fullRange, in: out) {
                out.replaceSubrange(swiftRange, with: replacement)
            }
        }
        return out
    }

    private nonisolated static let compactDurationRegex = try? NSRegularExpression(
        pattern: #"(?:<)?(\d+)\s*([dhm])(?![A-Za-z])"#
    )
    private nonisolated static let paceDateLock = NSLock()
    private nonisolated(unsafe) static let paceIsoFracFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()
    private nonisolated(unsafe) static let paceIsoFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()
    private nonisolated static let paceFallbackFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.timeZone = TimeZone(secondsFromGMT: 0)
        df.dateFormat = "yyyy-MM-dd'T'HH:mm:ss"
        return df
    }()

    public func calculateWeeklyPace(totalWindowHours: Double = 168.0) -> WeeklyPaceInfo? {
        guard let rt = resetTime?.trimmingCharacters(in: .whitespacesAndNewlines), !rt.isEmpty else { return nil }
        Self.paceDateLock.lock()
        let parsedDate: Date? = {
            if let d = Self.paceIsoFracFormatter.date(from: rt) { return d }
            if let d = Self.paceIsoFormatter.date(from: rt) { return d }
            let cleanRt = rt.components(separatedBy: ".").first ?? rt
            return Self.paceFallbackFormatter.date(from: cleanRt)
        }()
        Self.paceDateLock.unlock()
        if let date = parsedDate {
            return evaluatePace(date: date, totalWindowHours: totalWindowHours)
        }
        return nil
    }

    public func calculatePace(for kind: QuotaBucketKind) -> WeeklyPaceInfo? {
        return calculateWeeklyPace(totalWindowHours: kind.paceWindowHours)
    }

    public func calculatePaceForTitle(_ title: String, tier: String? = nil) -> WeeklyPaceInfo? {
        let lower = title.lowercased()
        let hours: Double
        if lower.contains("carbon") {
            hours = 168.0
        } else if lower.contains("argon") {
            let isUltra = tier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased().contains("ULTRA") == true
            hours = isUltra ? 5.0 : 168.0
        } else if lower.contains("5h") {
            hours = 5.0
        } else if lower.contains("weekly") {
            hours = 168.0
        } else {
            hours = 168.0
        }
        return calculateWeeklyPace(totalWindowHours: hours)
    }

    private func evaluatePace(date: Date, totalWindowHours: Double) -> WeeklyPaceInfo? {
        let remainingSeconds = date.timeIntervalSinceNow
        guard remainingSeconds > 0 else { return nil }
        let totalSeconds = totalWindowHours * 3600.0
        let expectedRemaining = min(100.0, max(0.0, (remainingSeconds / totalSeconds) * 100.0))
        let actualRemaining = min(100.0, max(0.0, remainingPercent))
        let used = min(100.0, max(0.0, 100.0 - actualRemaining))
        let expectedUsed = min(100.0, max(0.0, 100.0 - expectedRemaining))
        let delta = actualRemaining - expectedRemaining
        let isOver = delta < -1.0

        let deltaAbsStr = String(format: "%.1f%%", abs(delta))
        let status: String
        if isOver {
            status = String(localized: "消耗偏快 (-\(deltaAbsStr))")
        } else if abs(delta) <= 1.0 {
            status = String(localized: "匀速正常 (±\(deltaAbsStr))")
        } else {
            status = String(localized: "节奏充裕 (+\(deltaAbsStr))")
        }

        return WeeklyPaceInfo(
            actualRemainingPercent: actualRemaining,
            expectedRemainingPercent: expectedRemaining,
            usedPercent: used,
            expectedUsedPercent: expectedUsed,
            paceDeltaPercent: delta,
            isOverPacing: isOver,
            statusText: status,
            windowHours: totalWindowHours,
            resetCountdownDisplay: resetFriendly ?? String(localized: "计算中")
        )
    }
}

public struct WeeklyPaceInfo: Sendable {
    public let actualRemainingPercent: Double
    public let expectedRemainingPercent: Double
    public let usedPercent: Double
    public let expectedUsedPercent: Double
    public let paceDeltaPercent: Double
    public let isOverPacing: Bool
    public let statusText: String
    public let windowHours: Double
    public let resetCountdownDisplay: String
    
    public var windowLabel: String {
        windowHours <= 5.0 ? String(localized: "5小时") : String(localized: "7天")
    }
}

public struct ModelTokenBreakdown: Codable, Identifiable, Sendable, Equatable {
    public var id: String { model }
    public let model: String
    public let total: Int64
    public let input: Int64
    public let output: Int64
    public let cacheRead: Int64
    public let thinking: Int64
    public let steps: Int
    public let costUsd: Double
    public let medianTps: Double?
    public let medianTtftSec: Double?
    public let speedSamples: Int?

    public init(
        model: String,
        total: Int64,
        input: Int64 = 0,
        output: Int64 = 0,
        cacheRead: Int64 = 0,
        thinking: Int64 = 0,
        steps: Int = 0,
        costUsd: Double = 0,
        medianTps: Double? = nil,
        medianTtftSec: Double? = nil,
        speedSamples: Int? = nil
    ) {
        self.model = model
        self.total = total
        self.input = input
        self.output = output
        self.cacheRead = cacheRead
        self.thinking = thinking
        self.steps = steps
        self.costUsd = costUsd
        self.medianTps = medianTps
        self.medianTtftSec = medianTtftSec
        self.speedSamples = speedSamples
    }

    enum CodingKeys: String, CodingKey {
        case model, total, input, output, thinking, steps
        case cacheRead = "cache_read"
        case costUsd = "cost_usd"
        case medianTps = "median_tps"
        case medianTtftSec = "median_ttft_sec"
        case speedSamples = "speed_samples"
    }
}

public struct DailyTokenRecord: Codable, Identifiable, Sendable, Equatable {
    public var id: String { date }
    public let date: String
    public let total: Int64
    public let input: Int64
    public let output: Int64
    public let cacheRead: Int64
    public let thinking: Int64
    public let steps: Int
    public let costUsd: Double
    public let models: [String: Int64]
    public let modelDetails: [String: ModelTokenBreakdown]?

    public init(
        date: String,
        total: Int64,
        input: Int64,
        output: Int64,
        cacheRead: Int64,
        thinking: Int64,
        steps: Int,
        costUsd: Double,
        models: [String: Int64],
        modelDetails: [String: ModelTokenBreakdown]? = nil
    ) {
        self.date = date
        self.total = total
        self.input = input
        self.output = output
        self.cacheRead = cacheRead
        self.thinking = thinking
        self.steps = steps
        self.costUsd = costUsd
        self.models = models
        self.modelDetails = modelDetails
    }

    enum CodingKeys: String, CodingKey {
        case date, total, input, output, thinking, steps, models
        case cacheRead = "cache_read"
        case costUsd = "cost_usd"
        case modelDetails = "model_details"
    }
}

public struct TokenHistorySummary: Codable, Sendable, Equatable {
    public let totalTokens: Int64
    public let todayTokens: Int64
    public let last7dTokens: Int64
    public let thisMonthTokens: Int64?
    public let thisMonthCostUsd: Double?
    public let desktopTokens: Int64
    public let cliTokens: Int64
    public let estimatedCostUsd: Double
    public let estimatedCostCny: Double
    public let planTier: String?
    public let planMonthlyUsd: Double?
    public let monthlyRoiMultiple: Double?
    public let activeDays: Int
    public let totalSteps: Int

    public init(
        totalTokens: Int64,
        todayTokens: Int64,
        last7dTokens: Int64,
        desktopTokens: Int64,
        cliTokens: Int64,
        estimatedCostUsd: Double,
        estimatedCostCny: Double,
        activeDays: Int,
        totalSteps: Int,
        thisMonthTokens: Int64? = nil,
        thisMonthCostUsd: Double? = nil,
        planTier: String? = nil,
        planMonthlyUsd: Double? = nil,
        monthlyRoiMultiple: Double? = nil
    ) {
        self.totalTokens = totalTokens
        self.todayTokens = todayTokens
        self.last7dTokens = last7dTokens
        self.thisMonthTokens = thisMonthTokens
        self.thisMonthCostUsd = thisMonthCostUsd
        self.desktopTokens = desktopTokens
        self.cliTokens = cliTokens
        self.estimatedCostUsd = estimatedCostUsd
        self.estimatedCostCny = estimatedCostCny
        self.planTier = planTier
        self.planMonthlyUsd = planMonthlyUsd
        self.monthlyRoiMultiple = monthlyRoiMultiple
        self.activeDays = activeDays
        self.totalSteps = totalSteps
    }

    enum CodingKeys: String, CodingKey {
        case totalTokens = "total_tokens"
        case todayTokens = "today_tokens"
        case last7dTokens = "last_7d_tokens"
        case thisMonthTokens = "this_month_tokens"
        case thisMonthCostUsd = "this_month_cost_usd"
        case desktopTokens = "desktop_tokens"
        case cliTokens = "cli_tokens"
        case estimatedCostUsd = "estimated_cost_usd"
        case estimatedCostCny = "estimated_cost_cny"
        case planTier = "plan_tier"
        case planMonthlyUsd = "plan_monthly_usd"
        case monthlyRoiMultiple = "monthly_roi_multiple"
        case activeDays = "active_days"
        case totalSteps = "total_steps"
    }
}

public struct AutoSwitchConfig: Codable, Sendable, Equatable {
    public var enabled: Bool
    public var targetBucket: String
    public var thresholdPercent: Double
    public var waitUntilIdle: Bool
    public var strategy: String
    public var candidates: [String]
    public var debounceSec: Int
    public var cooldownSec: Int

    public init(
        enabled: Bool = false,
        targetBucket: String = "gemini_5h",
        thresholdPercent: Double = 10,
        waitUntilIdle: Bool = true,
        strategy: String = "highest_quota",
        candidates: [String] = [],
        debounceSec: Int = 15,
        cooldownSec: Int = 180
    ) {
        self.enabled = enabled
        self.targetBucket = targetBucket
        self.thresholdPercent = thresholdPercent
        self.waitUntilIdle = waitUntilIdle
        self.strategy = strategy
        self.candidates = candidates
        self.debounceSec = debounceSec
        self.cooldownSec = cooldownSec
    }

    enum CodingKeys: String, CodingKey {
        case enabled, strategy, candidates
        case targetBucket = "target_bucket"
        case thresholdPercent = "threshold_percent"
        case waitUntilIdle = "wait_until_idle"
        case debounceSec = "debounce_sec"
        case cooldownSec = "cooldown_sec"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? false
        self.targetBucket = try c.decodeIfPresent(String.self, forKey: .targetBucket) ?? "gemini_5h"
        self.thresholdPercent = try c.decodeIfPresent(Double.self, forKey: .thresholdPercent) ?? 10
        self.waitUntilIdle = try c.decodeIfPresent(Bool.self, forKey: .waitUntilIdle) ?? true
        self.strategy = try c.decodeIfPresent(String.self, forKey: .strategy) ?? "highest_quota"
        self.candidates = try c.decodeIfPresent([String].self, forKey: .candidates) ?? []
        self.debounceSec = try c.decodeIfPresent(Int.self, forKey: .debounceSec) ?? 15
        self.cooldownSec = try c.decodeIfPresent(Int.self, forKey: .cooldownSec) ?? 180
    }
}

public struct AutoSwitchStatus: Codable, Sendable, Equatable {
    public let state: String
    public let reason: String?
    public let lastCheckAt: Int64?
    public let lastSwitchAt: Int64?
    public let lastFromEmail: String?
    public let lastToEmail: String?
    public let lastToRemainingPct: Double?
    public let lastSwitchNoticeId: String?

    enum CodingKeys: String, CodingKey {
        case state, reason
        case lastCheckAt = "last_check_at"
        case lastSwitchAt = "last_switch_at"
        case lastFromEmail = "last_from_email"
        case lastToEmail = "last_to_email"
        case lastToRemainingPct = "last_to_remaining_pct"
        case lastSwitchNoticeId = "last_switch_notice_id"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.state = try c.decodeIfPresent(String.self, forKey: .state) ?? "disabled"
        self.reason = try c.decodeIfPresent(String.self, forKey: .reason)
        self.lastCheckAt = try c.decodeIfPresent(Int64.self, forKey: .lastCheckAt)
        self.lastSwitchAt = try c.decodeIfPresent(Int64.self, forKey: .lastSwitchAt)
        self.lastFromEmail = try c.decodeIfPresent(String.self, forKey: .lastFromEmail)
        self.lastToEmail = try c.decodeIfPresent(String.self, forKey: .lastToEmail)
        self.lastToRemainingPct = try c.decodeIfPresent(Double.self, forKey: .lastToRemainingPct)
        self.lastSwitchNoticeId = try c.decodeIfPresent(String.self, forKey: .lastSwitchNoticeId)
    }
}

public struct AutoSwitchResponse: Codable, Sendable, Equatable {
    public let config: AutoSwitchConfig
    public let status: AutoSwitchStatus
    public let cockpitInstalled: Bool

    enum CodingKeys: String, CodingKey {
        case config, status
        case cockpitInstalled = "cockpit_installed"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.config = try c.decodeIfPresent(AutoSwitchConfig.self, forKey: .config) ?? AutoSwitchConfig()
        self.status = try c.decode(AutoSwitchStatus.self, forKey: .status)
        self.cockpitInstalled = try c.decodeIfPresent(Bool.self, forKey: .cockpitInstalled) ?? false
    }
}

public struct QuotaWarmupConfig: Codable, Sendable, Equatable {
    public var enabled: Bool
    public var mode: String // "smart" | "scheduled"
    public var activeStart: String // "HH:MM"
    public var activeEnd: String // "HH:MM"
    public var scheduledTimes: [String]
    public var maxTriggersPerDay: Int
    public var minWeeklyRemainingPct: Double
    public var modelId: String

    public init(
        enabled: Bool = false,
        mode: String = "smart",
        activeStart: String = "07:30",
        activeEnd: String = "20:00",
        scheduledTimes: [String] = ["07:30", "12:35", "17:40"],
        maxTriggersPerDay: Int = 2,
        minWeeklyRemainingPct: Double = 5.0,
        modelId: String = "gemini-4-hydrogen-low"
    ) {
        self.enabled = enabled
        self.mode = mode
        self.activeStart = activeStart
        self.activeEnd = activeEnd
        self.scheduledTimes = scheduledTimes
        self.maxTriggersPerDay = maxTriggersPerDay
        self.minWeeklyRemainingPct = minWeeklyRemainingPct
        self.modelId = modelId
    }

    enum CodingKeys: String, CodingKey {
        case enabled, mode
        case activeStart = "active_start"
        case activeEnd = "active_end"
        case scheduledTimes = "scheduled_times"
        case maxTriggersPerDay = "max_triggers_per_day"
        case minWeeklyRemainingPct = "min_weekly_remaining_pct"
        case modelId = "model_id"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? false
        self.mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? "smart"
        self.activeStart = try c.decodeIfPresent(String.self, forKey: .activeStart) ?? "07:30"
        self.activeEnd = try c.decodeIfPresent(String.self, forKey: .activeEnd) ?? "20:00"
        self.scheduledTimes = try c.decodeIfPresent([String].self, forKey: .scheduledTimes) ?? ["07:30", "12:35", "17:40"]
        self.maxTriggersPerDay = try c.decodeIfPresent(Int.self, forKey: .maxTriggersPerDay) ?? 2
        self.minWeeklyRemainingPct = try c.decodeIfPresent(Double.self, forKey: .minWeeklyRemainingPct) ?? 5.0
        self.modelId = try c.decodeIfPresent(String.self, forKey: .modelId) ?? "gemini-4-hydrogen-low"
    }
}

public struct QuotaWarmupStatus: Codable, Sendable, Equatable {
    public let state: String
    public let reason: String?
    public let lastCheckAt: Int64?
    public let lastTriggerAt: Int64?
    public let lastTriggerDurationMs: Int64?
    public let lastTriggerModel: String?
    public let lastTriggerError: String?
    public let lastCleanupOk: Bool
    public let lastManual: Bool
    public let triggersToday: Int
    public let triggersTodayDate: String?
    public let nextCheckHint: String?

    public init(
        state: String = "disabled",
        reason: String? = nil,
        lastCheckAt: Int64? = nil,
        lastTriggerAt: Int64? = nil,
        lastTriggerDurationMs: Int64? = nil,
        lastTriggerModel: String? = nil,
        lastTriggerError: String? = nil,
        lastCleanupOk: Bool = false,
        lastManual: Bool = false,
        triggersToday: Int = 0,
        triggersTodayDate: String? = nil,
        nextCheckHint: String? = nil
    ) {
        self.state = state
        self.reason = reason
        self.lastCheckAt = lastCheckAt
        self.lastTriggerAt = lastTriggerAt
        self.lastTriggerDurationMs = lastTriggerDurationMs
        self.lastTriggerModel = lastTriggerModel
        self.lastTriggerError = lastTriggerError
        self.lastCleanupOk = lastCleanupOk
        self.lastManual = lastManual
        self.triggersToday = triggersToday
        self.triggersTodayDate = triggersTodayDate
        self.nextCheckHint = nextCheckHint
    }

    enum CodingKeys: String, CodingKey {
        case state, reason
        case lastCheckAt = "last_check_at"
        case lastTriggerAt = "last_trigger_at"
        case lastTriggerDurationMs = "last_trigger_duration_ms"
        case lastTriggerModel = "last_trigger_model"
        case lastTriggerError = "last_trigger_error"
        case lastCleanupOk = "last_cleanup_ok"
        case lastManual = "last_manual"
        case triggersToday = "triggers_today"
        case triggersTodayDate = "triggers_today_date"
        case nextCheckHint = "next_check_hint"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.state = try c.decodeIfPresent(String.self, forKey: .state) ?? "disabled"
        self.reason = try c.decodeIfPresent(String.self, forKey: .reason)
        self.lastCheckAt = try c.decodeIfPresent(Int64.self, forKey: .lastCheckAt)
        self.lastTriggerAt = try c.decodeIfPresent(Int64.self, forKey: .lastTriggerAt)
        self.lastTriggerDurationMs = try c.decodeIfPresent(Int64.self, forKey: .lastTriggerDurationMs)
        self.lastTriggerModel = try c.decodeIfPresent(String.self, forKey: .lastTriggerModel)
        self.lastTriggerError = try c.decodeIfPresent(String.self, forKey: .lastTriggerError)
        self.lastCleanupOk = try c.decodeIfPresent(Bool.self, forKey: .lastCleanupOk) ?? false
        self.lastManual = try c.decodeIfPresent(Bool.self, forKey: .lastManual) ?? false
        self.triggersToday = try c.decodeIfPresent(Int.self, forKey: .triggersToday) ?? 0
        self.triggersTodayDate = try c.decodeIfPresent(String.self, forKey: .triggersTodayDate)
        self.nextCheckHint = try c.decodeIfPresent(String.self, forKey: .nextCheckHint)
    }
}

public struct QuotaWarmupTriggerResult: Codable, Sendable, Equatable {
    public let ok: Bool
    public let modelId: String?
    public let modelEnum: String?
    public let durationMs: Int64?
    public let cleanupOk: Bool
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case ok, error
        case modelId = "model_id"
        case modelEnum = "model_enum"
        case durationMs = "duration_ms"
        case cleanupOk = "cleanup_ok"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        self.modelId = try c.decodeIfPresent(String.self, forKey: .modelId)
        self.modelEnum = try c.decodeIfPresent(String.self, forKey: .modelEnum)
        self.durationMs = try c.decodeIfPresent(Int64.self, forKey: .durationMs)
        self.cleanupOk = try c.decodeIfPresent(Bool.self, forKey: .cleanupOk) ?? false
        self.error = try c.decodeIfPresent(String.self, forKey: .error)
    }
}

public struct QuotaWarmupResponse: Codable, Sendable, Equatable {
    public let config: QuotaWarmupConfig
    public let status: QuotaWarmupStatus
    public let triggerResult: QuotaWarmupTriggerResult?

    enum CodingKeys: String, CodingKey {
        case config, status
        case triggerResult = "trigger_result"
    }

    public init(
        config: QuotaWarmupConfig = QuotaWarmupConfig(),
        status: QuotaWarmupStatus = QuotaWarmupStatus(),
        triggerResult: QuotaWarmupTriggerResult? = nil
    ) {
        self.config = config
        self.status = status
        self.triggerResult = triggerResult
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.config = try c.decodeIfPresent(QuotaWarmupConfig.self, forKey: .config) ?? QuotaWarmupConfig()
        self.status = try c.decodeIfPresent(QuotaWarmupStatus.self, forKey: .status) ?? QuotaWarmupStatus()
        self.triggerResult = try c.decodeIfPresent(QuotaWarmupTriggerResult.self, forKey: .triggerResult)
    }
}

public struct TokenHistoryResponse: Codable, Sendable, Equatable {
    public let updatedAt: Int64
    public let summary: TokenHistorySummary
    public let dailyMatrix: [DailyTokenRecord]
    public let modelSummary: [ModelTokenBreakdown]?
    public let fxRates: [String: Double]?
    public let fxUpdatedAt: Int64?

    public init(
        updatedAt: Int64,
        summary: TokenHistorySummary,
        dailyMatrix: [DailyTokenRecord],
        modelSummary: [ModelTokenBreakdown]? = nil,
        fxRates: [String: Double]? = nil,
        fxUpdatedAt: Int64? = nil
    ) {
        self.updatedAt = updatedAt
        self.summary = summary
        self.dailyMatrix = dailyMatrix
        self.modelSummary = modelSummary
        self.fxRates = fxRates
        self.fxUpdatedAt = fxUpdatedAt
    }

    /// 后端下发毫秒级 Unix 时间戳；兼容秒级历史结构并转为本地可格式化 Date
    public var updatedAtDate: Date {
        let seconds = updatedAt >= 10_000_000_000 ? Double(updatedAt) / 1000.0 : Double(updatedAt)
        return Date(timeIntervalSince1970: seconds)
    }

    /// 返回按总 Token 降序的全量模型明细（兼容旧网关未下发 model_summary 的情况）
    public var resolvedModelSummary: [ModelTokenBreakdown] {
        if let list = modelSummary, !list.isEmpty {
            return list.sorted { lhs, rhs in
                if lhs.total != rhs.total { return lhs.total > rhs.total }
                return lhs.model < rhs.model
            }
        }
        var totals: [String: Int64] = [:]
        for rec in dailyMatrix {
            for (m, cnt) in rec.models where cnt > 0 {
                totals[m, default: 0] += cnt
            }
        }
        return totals.sorted { lhs, rhs in
            if lhs.value != rhs.value { return lhs.value > rhs.value }
            return lhs.key < rhs.key
        }.map { ModelTokenBreakdown(model: $0.key, total: $0.value) }
    }

    enum CodingKeys: String, CodingKey {
        case summary
        case updatedAt = "updated_at"
        case dailyMatrix = "daily_matrix"
        case modelSummary = "model_summary"
        case fxRates = "fx_rates"
        case fxUpdatedAt = "fx_updated_at"
    }
}

public struct DisplayCurrencyMeta: Identifiable, Sendable, Equatable {
    public var id: String { code }
    public let code: String
    public let symbol: String
    public let zeroDecimal: Bool
    public let fallbackRate: Double
}

public enum DisplayCurrencyFormatter {
    public static let supported: [DisplayCurrencyMeta] = [
        DisplayCurrencyMeta(code: "USD", symbol: "$", zeroDecimal: false, fallbackRate: 1.0),
        DisplayCurrencyMeta(code: "CNY", symbol: "¥", zeroDecimal: false, fallbackRate: 7.25),
        DisplayCurrencyMeta(code: "JPY", symbol: "¥", zeroDecimal: true, fallbackRate: 154.0),
        DisplayCurrencyMeta(code: "EUR", symbol: "€", zeroDecimal: false, fallbackRate: 0.92),
        DisplayCurrencyMeta(code: "HKD", symbol: "HK$", zeroDecimal: false, fallbackRate: 7.78),
        DisplayCurrencyMeta(code: "TWD", symbol: "NT$", zeroDecimal: false, fallbackRate: 32.5),
        DisplayCurrencyMeta(code: "KRW", symbol: "₩", zeroDecimal: true, fallbackRate: 1380.0),
        DisplayCurrencyMeta(code: "GBP", symbol: "£", zeroDecimal: false, fallbackRate: 0.79),
        DisplayCurrencyMeta(code: "SGD", symbol: "S$", zeroDecimal: false, fallbackRate: 1.34),
        DisplayCurrencyMeta(code: "THB", symbol: "฿", zeroDecimal: false, fallbackRate: 34.5),
        DisplayCurrencyMeta(code: "VND", symbol: "₫", zeroDecimal: true, fallbackRate: 25400.0),
        DisplayCurrencyMeta(code: "TRY", symbol: "₺", zeroDecimal: false, fallbackRate: 35.0),
        DisplayCurrencyMeta(code: "BRL", symbol: "R$", zeroDecimal: false, fallbackRate: 5.80),
        DisplayCurrencyMeta(code: "IDR", symbol: "Rp", zeroDecimal: true, fallbackRate: 16200.0),
        DisplayCurrencyMeta(code: "RUB", symbol: "₽", zeroDecimal: false, fallbackRate: 92.0),
        DisplayCurrencyMeta(code: "CAD", symbol: "CA$", zeroDecimal: false, fallbackRate: 1.39),
    ]

    private static let byCode: [String: DisplayCurrencyMeta] = Dictionary(uniqueKeysWithValues: supported.map { ($0.code, $0) })

    public static func normalize(_ raw: String?) -> String {
        let trimmed = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty || trimmed.caseInsensitiveCompare("auto") == .orderedSame || trimmed.caseInsensitiveCompare("system") == .orderedSame {
            return "auto"
        }
        let upper = trimmed.uppercased()
        return byCode[upper] != nil ? upper : "auto"
    }

    public static func defaultCurrency(for language: AppUILanguage) -> String {
        switch language {
        case .zhHans: return "CNY"
        case .zhHant: return "TWD"
        case .ja: return "JPY"
        case .ko: return "KRW"
        case .de, .fr, .es, .it, .pl: return "EUR"
        case .th: return "THB"
        case .vi: return "VND"
        case .tr: return "TRY"
        case .ptBR: return "BRL"
        case .id: return "IDR"
        case .ru: return "RUB"
        case .en, .ar, .uk, .he, .ms: return "USD"
        }
    }

    public static func defaultCurrencyForCurrentLanguage() -> String {
        defaultCurrency(for: AppUILanguage.current)
    }

    public static func effectivePrimaryCode(preference: String, language: AppUILanguage = AppUILanguage.current) -> String {
        let norm = normalize(preference)
        return norm == "auto" ? defaultCurrency(for: language) : norm
    }

    public static func rate(for code: String, fxRates: [String: Double]?, summary: TokenHistorySummary? = nil) -> Double {
        let meta = byCode[code] ?? supported[0]
        if meta.code == "USD" { return 1.0 }
        if let live = fxRates?[meta.code], live.isFinite, live > 0 {
            return live
        }
        if meta.code == "CNY", let s = summary, s.estimatedCostUsd > 0, s.estimatedCostCny > 0 {
            return s.estimatedCostCny / s.estimatedCostUsd
        }
        return meta.fallbackRate
    }

    private nonisolated struct DecimalFormatterPool: @unchecked Sendable {
        var byDecimals: [Int: NumberFormatter] = [:]
        mutating func format(_ value: Double, decimals: Int) -> String? {
            let f: NumberFormatter
            if let existing = byDecimals[decimals] {
                f = existing
            } else {
                let created = NumberFormatter()
                created.numberStyle = .decimal
                created.locale = Locale(identifier: "en_US_POSIX")
                created.usesGroupingSeparator = true
                created.minimumFractionDigits = decimals
                created.maximumFractionDigits = decimals
                byDecimals[decimals] = created
                f = created
            }
            return f.string(from: NSNumber(value: value))
        }
    }

    private nonisolated static let decimalFormatterLock = OSAllocatedUnfairLock(initialState: DecimalFormatterPool())

    public static func format(
        usdAmount: Double,
        code: String,
        fxRates: [String: Double]?,
        summary: TokenHistorySummary? = nil,
        fine: Bool = false
    ) -> (text: String, numeric: Double) {
        let meta = byCode[code] ?? supported[0]
        let r = rate(for: meta.code, fxRates: fxRates, summary: summary)
        let converted = usdAmount * r
        let absVal = abs(converted)
        let decimals: Int
        if meta.zeroDecimal {
            decimals = (fine && absVal > 0 && absVal < 1) ? 2 : 0
        } else if fine {
            decimals = absVal >= 10 ? 2 : 3
        } else {
            decimals = 2
        }
        let numStr = decimalFormatterLock.withLock { $0.format(converted, decimals: decimals) }
            ?? String(format: "%.\(decimals)f", converted)
        return ("\(meta.symbol)\(numStr)", converted)
    }

    public static func summaryDisplay(
        history: TokenHistoryResponse,
        preference: String,
        language: AppUILanguage = AppUILanguage.current
    ) -> (primaryText: String, primaryNum: Double, secondaryText: String) {
        let s = history.summary
        let fx = history.fxRates
        let effectiveCode = effectivePrimaryCode(preference: preference, language: language)
        let roiPart: String = {
            if let roi = s.monthlyRoiMultiple, roi > 0, let tier = s.planTier, !tier.isEmpty {
                return "\(tier) \(String(format: "%.1fx", roi))"
            }
            return ""
        }()

        if effectiveCode == "USD" {
            let primary = format(usdAmount: s.estimatedCostUsd, code: "USD", fxRates: fx, summary: s)
            if let roi = s.monthlyRoiMultiple, roi > 0,
               let tier = s.planTier, !tier.isEmpty,
               let monthUsd = s.thisMonthCostUsd, monthUsd > 0 {
                let monthFmt = format(usdAmount: monthUsd, code: "USD", fxRates: fx, summary: s)
                return (primary.text, primary.numeric, String(localized: "本月 \(monthFmt.text) · \(tier) \(String(format: "%.1fx", roi))"))
            }
            return (primary.text, primary.numeric, roiPart.isEmpty ? String(localized: "API 估算 (USD)") : roiPart)
        }

        let primary = format(usdAmount: s.estimatedCostUsd, code: effectiveCode, fxRates: fx, summary: s)
        let usdRef = format(usdAmount: s.estimatedCostUsd, code: "USD", fxRates: fx, summary: s)
        let sub = roiPart.isEmpty ? "≈ \(usdRef.text)" : "≈ \(usdRef.text) · \(roiPart)"
        return (primary.text, primary.numeric, sub)
    }
}

public struct ContextBreakdownCategory: Codable, Sendable, Equatable, Identifiable {
    public var id: String { key }
    public let key: String
    public let tokens: Int64
    public let percent: Double
}

public struct ContextTopConsumer: Codable, Sendable, Equatable, Identifiable {
    public var id: String { "\(stepIndex)-\(kind)-\(tokens)" }
    public let stepIndex: Int
    public let messageId: String?
    public let kind: String
    public let label: String
    public let tokens: Int64
}

public struct ContextBreakdownSummary: Codable, Sendable, Equatable {
    public let categories: [ContextBreakdownCategory]?
    public let topConsumers: [ContextTopConsumer]?
}

public struct ContextMeterItem: Codable, Sendable, Equatable {
    public let usedTokens: Int64
    public let maxTokens: Int64
    public let percentage: Double
    public let inputTokens: Int64?
    public let outputTokens: Int64?
    public let cacheReadTokens: Int64?
    public let thinkingTokens: Int64?
    public let timeToFirstTokenSec: Double?
    public let streamingDurationSec: Double?
    public let tokensPerSecond: Double?
    public let isOverflow: Bool?
    public let errorKind: String?
    public let cacheHitRate: Double?
    public let cacheMissStreak: Int?
    public let cacheMissTokens: Int64?
    public let cacheStatus: String?
    public let modelName: String?
    public let requestedModel: String?
    public let responseModel: String?
    public let lastActivityAt: String?
    public let lastModelCallAt: String?
    public let sessionSteps: Int?
    public let sessionInputTokens: Int64?
    public let sessionOutputTokens: Int64?
    public let sessionCacheReadTokens: Int64?
    public let sessionThinkingTokens: Int64?
    public let sessionTotalTokens: Int64?
    public let sessionCacheHitRate: Double?
    public let sessionCostUsd: Double?
    public let mainSessionSteps: Int?
    public let mainSessionInputTokens: Int64?
    public let mainSessionOutputTokens: Int64?
    public let mainSessionCacheReadTokens: Int64?
    public let mainSessionThinkingTokens: Int64?
    public let mainSessionTotalTokens: Int64?
    public let mainSessionCostUsd: Double?
    public let subagentCount: Int?
    public let subagentSteps: Int?
    public let subagentInputTokens: Int64?
    public let subagentOutputTokens: Int64?
    public let subagentCacheReadTokens: Int64?
    public let subagentThinkingTokens: Int64?
    public let subagentTotalTokens: Int64?
    public let subagentCostUsd: Double?
    public let compacted: Bool?
    public let checkpointCount: Int?
    public let lastCheckpointStep: Int?
    public let breakdown: ContextBreakdownSummary?

    public init(
        usedTokens: Int64,
        maxTokens: Int64,
        percentage: Double,
        inputTokens: Int64? = nil,
        outputTokens: Int64? = nil,
        cacheReadTokens: Int64? = nil,
        thinkingTokens: Int64? = nil,
        timeToFirstTokenSec: Double? = nil,
        streamingDurationSec: Double? = nil,
        tokensPerSecond: Double? = nil,
        isOverflow: Bool? = nil,
        errorKind: String? = nil,
        cacheHitRate: Double? = nil,
        cacheMissStreak: Int? = nil,
        cacheMissTokens: Int64? = nil,
        cacheStatus: String? = nil,
        modelName: String? = nil,
        requestedModel: String? = nil,
        responseModel: String? = nil,
        lastActivityAt: String? = nil,
        lastModelCallAt: String? = nil,
        sessionSteps: Int? = nil,
        sessionInputTokens: Int64? = nil,
        sessionOutputTokens: Int64? = nil,
        sessionCacheReadTokens: Int64? = nil,
        sessionThinkingTokens: Int64? = nil,
        sessionTotalTokens: Int64? = nil,
        sessionCacheHitRate: Double? = nil,
        sessionCostUsd: Double? = nil,
        mainSessionSteps: Int? = nil,
        mainSessionInputTokens: Int64? = nil,
        mainSessionOutputTokens: Int64? = nil,
        mainSessionCacheReadTokens: Int64? = nil,
        mainSessionThinkingTokens: Int64? = nil,
        mainSessionTotalTokens: Int64? = nil,
        mainSessionCostUsd: Double? = nil,
        subagentCount: Int? = nil,
        subagentSteps: Int? = nil,
        subagentInputTokens: Int64? = nil,
        subagentOutputTokens: Int64? = nil,
        subagentCacheReadTokens: Int64? = nil,
        subagentThinkingTokens: Int64? = nil,
        subagentTotalTokens: Int64? = nil,
        subagentCostUsd: Double? = nil,
        compacted: Bool? = nil,
        checkpointCount: Int? = nil,
        lastCheckpointStep: Int? = nil,
        breakdown: ContextBreakdownSummary? = nil
    ) {
        self.usedTokens = usedTokens
        self.maxTokens = maxTokens
        self.percentage = percentage
        self.inputTokens = inputTokens
        self.outputTokens = outputTokens
        self.cacheReadTokens = cacheReadTokens
        self.thinkingTokens = thinkingTokens
        self.timeToFirstTokenSec = timeToFirstTokenSec
        self.streamingDurationSec = streamingDurationSec
        self.tokensPerSecond = tokensPerSecond
        self.isOverflow = isOverflow
        self.errorKind = errorKind
        self.cacheHitRate = cacheHitRate
        self.cacheMissStreak = cacheMissStreak
        self.cacheMissTokens = cacheMissTokens
        self.cacheStatus = cacheStatus
        self.modelName = modelName
        self.requestedModel = requestedModel
        self.responseModel = responseModel
        self.lastActivityAt = lastActivityAt
        self.lastModelCallAt = lastModelCallAt
        self.sessionSteps = sessionSteps
        self.sessionInputTokens = sessionInputTokens
        self.sessionOutputTokens = sessionOutputTokens
        self.sessionCacheReadTokens = sessionCacheReadTokens
        self.sessionThinkingTokens = sessionThinkingTokens
        self.sessionTotalTokens = sessionTotalTokens
        self.sessionCacheHitRate = sessionCacheHitRate
        self.sessionCostUsd = sessionCostUsd
        self.mainSessionSteps = mainSessionSteps
        self.mainSessionInputTokens = mainSessionInputTokens
        self.mainSessionOutputTokens = mainSessionOutputTokens
        self.mainSessionCacheReadTokens = mainSessionCacheReadTokens
        self.mainSessionThinkingTokens = mainSessionThinkingTokens
        self.mainSessionTotalTokens = mainSessionTotalTokens
        self.mainSessionCostUsd = mainSessionCostUsd
        self.subagentCount = subagentCount
        self.subagentSteps = subagentSteps
        self.subagentInputTokens = subagentInputTokens
        self.subagentOutputTokens = subagentOutputTokens
        self.subagentCacheReadTokens = subagentCacheReadTokens
        self.subagentThinkingTokens = subagentThinkingTokens
        self.subagentTotalTokens = subagentTotalTokens
        self.subagentCostUsd = subagentCostUsd
        self.compacted = compacted
        self.checkpointCount = checkpointCount
        self.lastCheckpointStep = lastCheckpointStep
        self.breakdown = breakdown
    }

    public var hasSessionTotals: Bool {
        (sessionSteps ?? 0) > 0 ||
            (sessionInputTokens ?? 0) + (sessionOutputTokens ?? 0) + (sessionCacheReadTokens ?? 0) + (sessionThinkingTokens ?? 0) > 0
    }

    /// Formats the actual runtime model (and `configured → actual` routing path when routed/downgraded).
    public func formattedModelRoute(configuredModelName: String?) -> (text: String, isRouted: Bool)? {
        guard let actual = modelName?.trimmingCharacters(in: .whitespacesAndNewlines), !actual.isEmpty else {
            return nil
        }
        let req = requestedModel?.trimmingCharacters(in: .whitespacesAndNewlines)
        let cfg = configuredModelName?.trimmingCharacters(in: .whitespacesAndNewlines)
        let source = (req?.isEmpty == false ? req : (cfg?.isEmpty == false ? cfg : nil))
        let normalize: (String) -> String = {
            $0.lowercased().split(whereSeparator: \.isWhitespace).joined(separator: " ")
        }
        let compact: (String) -> String = { raw in
            let c = ModelDefaultsLogic.formatFullNameToCompact(raw)
                .replacingOccurrences(of: "· Orchestrator", with: "· Orch")
            return c.isEmpty ? raw : c
        }
        if let source, normalize(source) != normalize(actual) {
            return ("\(compact(source)) → \(compact(actual))", true)
        }
        return (actual, false)
    }

    public var effectiveSessionCacheHitRate: Double? {
        if let rate = sessionCacheHitRate {
            return min(max(rate, 0), 100)
        }
        let inp = max(sessionInputTokens ?? 0, 0)
        let cr = max(sessionCacheReadTokens ?? 0, 0)
        let total = inp + cr
        guard total > 0 else { return nil }
        return (Double(cr) / Double(total)) * 100.0
    }

    public var isNearCompactionCeiling: Bool {
        isOverflow == true || percentage >= 75
    }

    /// 兼容新旧网关：优先采用网关回传命中率，缺失时基于最近一步 input + cacheRead 本地计算。
    public var effectiveCacheHitRate: Double? {
        if let rate = cacheHitRate {
            return min(max(rate, 0), 100)
        }
        let inp = max(inputTokens ?? 0, 0)
        let cr = max(cacheReadTokens ?? 0, 0)
        let total = inp + cr
        guard total > 0 else { return nil }
        return (Double(cr) / Double(total)) * 100.0
    }

    public var isCacheMissStreak: Bool {
        cacheStatus == "miss_streak" || (cacheMissStreak ?? 0) >= 2
    }

    /// 仅当重上下文（>= 40K）、非运行中且无待审批、距最后活动已闲置 >= 15 分钟时返回闲置分钟数。
    public func staleIdleMinutes(
        isRunning: Bool,
        hasPendingInteraction: Bool,
        now: Date = Date()
    ) -> Int? {
        guard !isRunning, !hasPendingInteraction, usedTokens >= 40_000 else { return nil }
        guard let raw = lastActivityAt, !raw.isEmpty,
              let lastDate = Self.parseISO8601Date(raw) else { return nil }
        let minutes = Int(now.timeIntervalSince(lastDate) / 60.0)
        return minutes >= 15 ? minutes : nil
    }

    public enum PromptCacheWarmState: Equatable, Sendable {
        case warm(remainingSeconds: Int)
        case cooling(remainingSeconds: Int)
        case cooled(elapsedSeconds: Int)
    }

    /// Computes live 5-minute prompt cache warm/TTL state from the last model call (or activity) timestamp.
    public func promptCacheWarmState(
        isRunning: Bool,
        now: Date = Date(),
        windowSeconds: Int = 300
    ) -> PromptCacheWarmState? {
        guard !isRunning, usedTokens > 0, windowSeconds > 0 else { return nil }
        let raw = (lastModelCallAt?.isEmpty == false ? lastModelCallAt : lastActivityAt)
        guard let raw, !raw.isEmpty, let lastDate = Self.parseISO8601Date(raw) else { return nil }
        let elapsed = max(0, Int(now.timeIntervalSince(lastDate)))
        let remaining = windowSeconds - elapsed
        if remaining > 60 {
            return .warm(remainingSeconds: remaining)
        } else if remaining > 0 {
            return .cooling(remainingSeconds: remaining)
        } else {
            return .cooled(elapsedSeconds: elapsed)
        }
    }

    public func hasCacheWarning(
        isRunning: Bool,
        hasPendingInteraction: Bool,
        now: Date = Date()
    ) -> Bool {
        isCacheMissStreak || staleIdleMinutes(
            isRunning: isRunning,
            hasPendingInteraction: hasPendingInteraction,
            now: now
        ) != nil
    }

    private nonisolated struct CacheHealthISOFormatters: @unchecked Sendable {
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

    private nonisolated static let cacheHealthISOFormattersLock = OSAllocatedUnfairLock(initialState: CacheHealthISOFormatters())

    private static func parseISO8601Date(_ raw: String) -> Date? {
        cacheHealthISOFormattersLock.withLock { fmts in
            fmts.withFrac.date(from: raw) ?? fmts.plain.date(from: raw)
        }
    }
}
