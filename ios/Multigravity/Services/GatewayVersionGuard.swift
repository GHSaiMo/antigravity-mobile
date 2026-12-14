import Foundation
import Observation
import UIKit

/// Represents a detected mismatch where the paired desktop `mgy` gateway is older than the mobile app.
public struct GatewayVersionMismatch: Equatable, Sendable {
    public let profileId: String?
    public let gatewayId: String
    public let gatewayName: String
    public let gatewayVersion: String
    public let clientVersion: String
    public let isClientBeta: Bool
    public let gatewayOS: String?
    public let gatewayArch: String?

    public init(
        profileId: String? = nil,
        gatewayId: String,
        gatewayName: String,
        gatewayVersion: String,
        clientVersion: String,
        isClientBeta: Bool,
        gatewayOS: String?,
        gatewayArch: String?
    ) {
        self.profileId = profileId
        self.gatewayId = gatewayId
        self.gatewayName = gatewayName
        self.gatewayVersion = gatewayVersion
        self.clientVersion = clientVersion
        self.isClientBeta = isClientBeta
        self.gatewayOS = gatewayOS
        self.gatewayArch = gatewayArch
    }

    public var pairKey: String {
        "\(gatewayId)|\(clientVersion)|\(gatewayVersion)"
    }
}

/// Checks whether the paired desktop `mgy` gateway matches the running mobile app version
/// (covering both Stable and TestFlight/Beta channels), manages 24h snooze & per-version mute,
/// and builds structured Agent handoff prompts when remote one-tap update cannot complete.
@MainActor
@Observable
public final class GatewayVersionGuard {
    public static let shared = GatewayVersionGuard()

    public private(set) var activeMismatch: GatewayVersionMismatch? = nil
    public private(set) var lastKnownGatewayVersion: String? = nil
    public private(set) var lastKnownGatewayOS: String? = nil
    public private(set) var lastKnownGatewayArch: String? = nil
    public var shouldPresentAlert: Bool = false

    /// Closure provided by the root view to prevent presenting the alert over another modal/approval sheet.
    public var canPresentAlertProvider: (() -> Bool)? = nil

    private var lastFetchDateByGateway: [String: Date] = [:]
    private var checkTask: Task<Void, Never>? = nil
    private var pendingAlertTask: Task<Void, Never>? = nil
    @ObservationIgnored private var prereleaseVerifyCache: [String: (checkedAt: Date, suppressed: Bool)] = [:]
    @ObservationIgnored private var prereleaseVerifyTask: Task<Void, Never>? = nil
    @ObservationIgnored private var prereleaseVerifyKey: String? = nil
    @ObservationIgnored private var prereleaseVerifyAllowAlert: Bool = false
    @ObservationIgnored private var prereleaseVerifyGeneration: UInt64 = 0

    private static let checkThrottleSeconds: TimeInterval = 15 * 60
    private static let snoozeIntervalSeconds: TimeInterval = 24 * 60 * 60
    private static let snoozeDefaultsKey = "mgy_gw_ver_snooze_map_v1"
    private static let mutedDefaultsKey = "mgy_gw_ver_muted_set_v1"

    private init() {}

    // MARK: - Client Version & Channel

    /// Exact release version string of this app build (e.g. "1.3.4-beta.3" or "1.3.4").
    public var clientReleaseVersion: String {
        if let raw = Bundle.main.infoDictionary?["MGYReleaseVersion"] as? String {
            let norm = Self.normalizeVersion(raw)
            if !norm.isEmpty { return norm }
        }
        let short = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.3.4"
        return Self.normalizeVersion(short)
    }

    public var isClientBeta: Bool {
        if clientReleaseVersion.contains("-") {
            return true
        }
        if let raw = Bundle.main.infoDictionary?["MGYReleaseVersion"] as? String,
           !Self.normalizeVersion(raw).isEmpty {
            return false
        }
        return Bundle.main.appStoreReceiptURL?.lastPathComponent == "sandboxReceipt"
    }

    public var preferredGatewayChannel: String {
        isClientBeta ? "beta" : "stable"
    }

    public func effectivePreferredGatewayChannel(
        initialChannel: String? = nil,
        gatewayVersion: String? = nil,
        clientIsBeta: Bool? = nil
    ) -> String {
        if let ch = initialChannel?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
           ch == "beta" || ch == "stable" {
            return ch
        }
        if clientIsBeta ?? isClientBeta {
            return "beta"
        }
        let rawGw: String?
        if let explicitGw = gatewayVersion, !Self.normalizeVersion(explicitGw).isEmpty {
            rawGw = explicitGw
        } else {
            rawGw = lastKnownGatewayVersion
        }
        if let gw = rawGw, Self.normalizeVersion(gw).contains("-") {
            return "beta"
        }
        return "stable"
    }

    public var clientVersionDisplay: String {
        if isClientBeta && !clientReleaseVersion.contains("-") {
            return "v\(clientReleaseVersion) (Beta)"
        }
        return "v\(clientReleaseVersion)"
    }

    // MARK: - SemVer Comparison (aligned with Go internal/updater.CompareVersions)

    public nonisolated static func normalizeVersion(_ raw: String) -> String {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if s.hasPrefix("v") || s.hasPrefix("V") {
            s.removeFirst()
        }
        if let plusIdx = s.firstIndex(of: "+") {
            s = String(s[..<plusIdx])
        }
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public nonisolated static func isSemVerLike(_ raw: String) -> Bool {
        let norm = normalizeVersion(raw)
        guard !norm.isEmpty else { return false }
        let core = norm.split(separator: "-", maxSplits: 1).first.map(String.init) ?? ""
        let parts = core.split(separator: ".")
        guard !parts.isEmpty else { return false }
        return parts.allSatisfy { !$0.isEmpty && $0.allSatisfy(\.isNumber) }
    }

    public nonisolated static func compareVersions(_ a: String, _ b: String) -> Int {
        let na = normalizeVersion(a)
        let nb = normalizeVersion(b)
        let (coreA, preA) = splitCoreAndPre(na)
        let (coreB, preB) = splitCoreAndPre(nb)

        let partsA = coreA.split(separator: ".").map { Int($0) ?? 0 }
        let partsB = coreB.split(separator: ".").map { Int($0) ?? 0 }
        let count = max(partsA.count, partsB.count)
        for i in 0..<count {
            let va = i < partsA.count ? partsA[i] : 0
            let vb = i < partsB.count ? partsB[i] : 0
            if va != vb { return va < vb ? -1 : 1 }
        }
        if preA.isEmpty && preB.isEmpty { return 0 }
        if preA.isEmpty { return 1 } // stable > prerelease
        if preB.isEmpty { return -1 }

        let idsA = preA.split(separator: ".").map(String.init)
        let idsB = preB.split(separator: ".").map(String.init)
        let preCount = max(idsA.count, idsB.count)
        for i in 0..<preCount {
            if i >= idsA.count { return -1 }
            if i >= idsB.count { return 1 }
            let ia = idsA[i]
            let ib = idsB[i]
            if ia == ib { continue }
            if let numA = Int(ia), let numB = Int(ib) {
                return numA < numB ? -1 : 1
            }
            return ia < ib ? -1 : 1
        }
        return 0
    }

    private nonisolated static func splitCoreAndPre(_ v: String) -> (String, String) {
        guard let idx = v.firstIndex(of: "-") else { return (v, "") }
        return (String(v[..<idx]), String(v[v.index(after: idx)...]))
    }

    public nonisolated static func isGatewayBehindClient(gatewayVersion: String, clientVersion: String) -> Bool {
        let gw = normalizeVersion(gatewayVersion)
        let cli = normalizeVersion(clientVersion)
        guard !gw.isEmpty, !cli.isEmpty else { return false }
        let lower = gw.lowercased()
        if lower == "dev" || lower == "unknown" || lower == "nightly" {
            return false
        }
        guard isSemVerLike(gw), isSemVerLike(cli) else { return false }
        return compareVersions(gw, cli) < 0
    }

    public nonisolated static func isSameCorePrereleaseBehind(
        gatewayVersion: String,
        clientVersion: String
    ) -> Bool {
        guard isGatewayBehindClient(gatewayVersion: gatewayVersion, clientVersion: clientVersion) else {
            return false
        }
        let gw = normalizeVersion(gatewayVersion)
        let cli = normalizeVersion(clientVersion)
        let (coreGw, preGw) = splitCoreAndPre(gw)
        let (coreCli, preCli) = splitCoreAndPre(cli)
        guard !preGw.isEmpty, preCli.isEmpty else {
            return false
        }
        let partsGw = coreGw.split(separator: ".").map { Int($0) ?? 0 }
        let partsCli = coreCli.split(separator: ".").map { Int($0) ?? 0 }
        let count = max(partsGw.count, partsCli.count)
        for i in 0..<count {
            let vg = i < partsGw.count ? partsGw[i] : 0
            let vc = i < partsCli.count ? partsCli[i] : 0
            if vg != vc { return false }
        }
        return true
    }

    public nonisolated static func isSameCorePrereleaseSatisfied(
        gatewayStatus: GatewaySelfUpdateStatus?,
        gatewayVersion: String,
        clientVersion: String,
        knownPrereleaseBehind: Bool = false
    ) -> Bool {
        guard isSameCorePrereleaseBehind(gatewayVersion: gatewayVersion, clientVersion: clientVersion),
              let st = gatewayStatus,
              st.ok == true else {
            return false
        }
        // Read stored `let` properties directly so this `nonisolated` function stays valid
        // under SWIFT_DEFAULT_ACTOR_ISOLATION = MainActor (matching GatewaySelfUpdateStatus.hasUpdate / isInProgress).
        let hasUpdate = st.updateAvailable ?? false
        let isInProgress: Bool
        switch st.state {
        case "checking", "downloading", "verifying", "replacing", "restarting":
            isInProgress = true
        default:
            isInProgress = false
        }
        guard !hasUpdate,
              (st.checkError ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !isInProgress else {
            return false
        }
        if st.channel == "beta" {
            return true
        }
        if st.channel == "stable",
           !knownPrereleaseBehind,
           let latest = st.latestVersion,
           !Self.normalizeVersion(latest).isEmpty,
           Self.isSemVerLike(latest),
           Self.compareVersions(latest, clientVersion) < 0 {
            return true
        }
        return false
    }

    // MARK: - Snooze & Mute Persistence

    private func snoozeMap() -> [String: TimeInterval] {
        (UserDefaults.standard.dictionary(forKey: Self.snoozeDefaultsKey) as? [String: TimeInterval]) ?? [:]
    }

    private func mutedSet() -> Set<String> {
        Set(UserDefaults.standard.stringArray(forKey: Self.mutedDefaultsKey) ?? [])
    }

    public func isSuppressed(_ mismatch: GatewayVersionMismatch, now: Date = Date()) -> Bool {
        let key = mismatch.pairKey
        if mutedSet().contains(key) {
            return true
        }
        if let until = snoozeMap()[key], until > now.timeIntervalSince1970 {
            return true
        }
        return false
    }

    public func snooze24Hours() {
        if shouldPresentAlert { shouldPresentAlert = false }
        pendingAlertTask?.cancel()
        pendingAlertTask = nil
        guard let mismatch = activeMismatch else { return }
        var map = snoozeMap()
        let now = Date().timeIntervalSince1970
        // Prune expired entries to keep UserDefaults compact.
        map = map.filter { $0.value > now }
        map[mismatch.pairKey] = now + Self.snoozeIntervalSeconds
        UserDefaults.standard.set(map, forKey: Self.snoozeDefaultsKey)
    }

    public func muteCurrentMismatch() {
        if shouldPresentAlert { shouldPresentAlert = false }
        pendingAlertTask?.cancel()
        pendingAlertTask = nil
        guard let mismatch = activeMismatch else { return }
        var set = mutedSet()
        set.insert(mismatch.pairKey)
        if set.count > 32 {
            // Keep bounded size while preserving the newly muted key.
            set = Set(Array(set.prefix(31)) + [mismatch.pairKey])
        }
        UserDefaults.standard.set(Array(set), forKey: Self.mutedDefaultsKey)
    }

    public func dismissAlertForNavigation() {
        if shouldPresentAlert { shouldPresentAlert = false }
        pendingAlertTask?.cancel()
        pendingAlertTask = nil
    }

    // MARK: - Lifecycle & Observation

    public func resetForGatewaySwitch() {
        checkTask?.cancel()
        checkTask = nil
        pendingAlertTask?.cancel()
        pendingAlertTask = nil
        cancelPrereleaseVerify()
        prereleaseVerifyCache.removeAll()
        if shouldPresentAlert { shouldPresentAlert = false }
        if activeMismatch != nil { activeMismatch = nil }
        if lastKnownGatewayVersion != nil { lastKnownGatewayVersion = nil }
        if lastKnownGatewayOS != nil { lastKnownGatewayOS = nil }
        if lastKnownGatewayArch != nil { lastKnownGatewayArch = nil }
    }

    private func currentGatewayIdentity() -> (profileId: String?, id: String, activeGatewayId: String?, name: String) {
        let store = GatewayProfileStore.shared
        let active = store.activeProfile
        let profileId = active?.id
        let id = profileId
            ?? AppSettings.shared.gatewayURL?.host
            ?? AppSettings.shared.serverURL?.host
            ?? "default"
        let activeGatewayId = active?.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = active?.resolvedDisplayName
            ?? AppSettings.shared.gatewayPlatformDisplayName
        return (profileId, id, (activeGatewayId?.isEmpty == false ? activeGatewayId : nil), name)
    }

    public func observeGatewayStatus(
        _ status: GatewayStatusResponse,
        allowAlert: Bool = true,
        expectedEpoch: UInt64? = nil,
        expectedProfileId: String? = nil
    ) {
        guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
        if let expectedEpoch, GatewayRuntimeState.shared.epoch != expectedEpoch { return }
        let identity = currentGatewayIdentity()
        if let expectedProfileId, identity.profileId != expectedProfileId { return }

        let statusGwId = status.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        if let statusGwId, !statusGwId.isEmpty {
            if GatewayRuntimeState.shared.isGatewayIdOwnedByInactiveProfile(statusGwId) {
                return
            }
            if let activeGwId = identity.activeGatewayId, activeGwId != statusGwId {
                return
            }
        }

        let gwId = (statusGwId?.isEmpty == false ? statusGwId! : identity.id)
        let gwName = (status.gatewayName?.isEmpty == false ? status.gatewayName! : identity.name)
        let gwOS = status.os ?? status.platform
        let gwArch = status.gatewayArch
        if let ver = status.gatewayVersion, !Self.normalizeVersion(ver).isEmpty {
            let now = Date()
            lastFetchDateByGateway[identity.id] = now
            lastFetchDateByGateway[gwId] = now
            evaluate(
                profileId: identity.profileId,
                gatewayId: gwId,
                gatewayName: gwName,
                gatewayVersion: ver,
                gatewayOS: gwOS,
                gatewayArch: gwArch,
                allowAlert: allowAlert
            )
        } else {
            // Older gateways (< 1.3.4) omit gateway_version in /gateway/status; fall back to /api/v1/version.
            checkIfNeeded(force: false, allowAlert: allowAlert)
        }
    }

    private func prereleaseCacheKeys(
        gatewayId: String,
        clientVersion: String,
        gatewayVersion: String
    ) -> [String] {
        var keys = ["\(gatewayId)|\(clientVersion)|\(gatewayVersion)"]
        let identityId = currentGatewayIdentity().id
        if !identityId.isEmpty {
            let identityKey = "\(identityId)|\(clientVersion)|\(gatewayVersion)"
            if !keys.contains(identityKey) {
                keys.append(identityKey)
            }
        }
        if let profileGwId = GatewayProfileStore.shared.activeProfile?.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !profileGwId.isEmpty {
            let profileKey = "\(profileGwId)|\(clientVersion)|\(gatewayVersion)"
            if !keys.contains(profileKey) {
                keys.append(profileKey)
            }
        }
        return keys
    }

    public func observeSelfUpdateStatus(
        _ status: GatewaySelfUpdateStatus,
        expectedEpoch: UInt64? = nil,
        expectedProfileId: String? = nil
    ) {
        guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
        if let expectedEpoch, GatewayRuntimeState.shared.epoch != expectedEpoch { return }
        let identity = currentGatewayIdentity()
        if let expectedProfileId, identity.profileId != expectedProfileId { return }
        guard let ver = status.currentVersion, !Self.normalizeVersion(ver).isEmpty else { return }
        let normGw = Self.normalizeVersion(ver)
        let clientVer = clientReleaseVersion
        if status.ok == true,
           Self.isSameCorePrereleaseBehind(gatewayVersion: normGw, clientVersion: clientVer),
           (status.checkError ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
           !status.isInProgress {
            let keys = prereleaseCacheKeys(gatewayId: identity.id, clientVersion: clientVer, gatewayVersion: normGw)
            if status.channel == "beta" && !status.hasUpdate {
                let entry = (checkedAt: Date(), suppressed: true)
                for key in keys {
                    prereleaseVerifyCache[key] = entry
                }
                if let activeKey = prereleaseVerifyKey, keys.contains(activeKey) {
                    cancelPrereleaseVerify()
                }
            } else if status.hasUpdate {
                let entry = (checkedAt: Date(), suppressed: false)
                for key in keys {
                    prereleaseVerifyCache[key] = entry
                }
                if let activeKey = prereleaseVerifyKey, keys.contains(activeKey) {
                    cancelPrereleaseVerify()
                }
            }
        }
        lastFetchDateByGateway[identity.id] = Date()
        evaluate(
            profileId: identity.profileId,
            gatewayId: identity.id,
            gatewayName: identity.name,
            gatewayVersion: ver,
            gatewayOS: status.os,
            gatewayArch: status.arch,
            allowAlert: false
        )
    }

    public func checkIfNeeded(force: Bool = false, allowAlert: Bool = true) {
        guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
        guard let gwURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
        let identity = currentGatewayIdentity()
        if !force, let last = lastFetchDateByGateway[identity.id],
           Date().timeIntervalSince(last) < Self.checkThrottleSeconds {
            if let mismatch = activeMismatch,
               (mismatch.profileId == identity.profileId || mismatch.gatewayId == identity.id || (identity.activeGatewayId != nil && mismatch.gatewayId == identity.activeGatewayId)),
               allowAlert {
                scheduleAlertIfEligible(mismatch)
            }
            return
        }
        checkTask?.cancel()
        let expectedEpoch = GatewayRuntimeState.shared.epoch
        let expectedProfileId = identity.profileId
        let requestContext = GatewayProfileStore.shared.hasMultipleGateways
            ? expectedProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
            : nil
        checkTask = Task { [weak self] in
            guard let self else { return }
            do {
                let info = try await APIClient.shared.fetchGatewayVersion(baseURL: gwURL, context: requestContext)
                guard !Task.isCancelled,
                      GatewayRuntimeState.shared.epoch == expectedEpoch,
                      GatewayProfileStore.shared.activeProfileId == expectedProfileId else {
                    return
                }
                let ver = Self.normalizeVersion(info.version ?? "")
                guard !ver.isEmpty else { return }
                self.lastFetchDateByGateway[identity.id] = Date()
                self.evaluate(
                    profileId: expectedProfileId,
                    gatewayId: identity.id,
                    gatewayName: identity.name,
                    gatewayVersion: ver,
                    gatewayOS: info.os,
                    gatewayArch: nil,
                    allowAlert: allowAlert
                )
            } catch {
                // Silent failure when offline or endpoint unreachable.
            }
        }
    }

    private func clearActiveMismatchAndAlert() {
        if activeMismatch != nil { activeMismatch = nil }
        if shouldPresentAlert { shouldPresentAlert = false }
        pendingAlertTask?.cancel()
        pendingAlertTask = nil
    }

    private func cancelPrereleaseVerify() {
        prereleaseVerifyGeneration &+= 1
        prereleaseVerifyTask?.cancel()
        prereleaseVerifyTask = nil
        prereleaseVerifyKey = nil
        prereleaseVerifyAllowAlert = false
    }

    private func applyMismatch(_ mismatch: GatewayVersionMismatch, allowAlert: Bool) {
        if activeMismatch != mismatch {
            activeMismatch = mismatch
        }
        if allowAlert {
            scheduleAlertIfEligible(mismatch)
        }
    }

    private func evaluate(
        profileId: String?,
        gatewayId: String,
        gatewayName: String,
        gatewayVersion: String,
        gatewayOS: String?,
        gatewayArch: String?,
        allowAlert: Bool
    ) {
        let normGw = Self.normalizeVersion(gatewayVersion)
        if lastKnownGatewayVersion != normGw {
            lastKnownGatewayVersion = normGw
        }
        if let gwOS = gatewayOS, !gwOS.isEmpty, lastKnownGatewayOS != gwOS {
            lastKnownGatewayOS = gwOS
        }
        if let gwArch = gatewayArch, !gwArch.isEmpty, lastKnownGatewayArch != gwArch {
            lastKnownGatewayArch = gwArch
        }

        let clientVer = clientReleaseVersion
        guard Self.isGatewayBehindClient(gatewayVersion: normGw, clientVersion: clientVer) else {
            cancelPrereleaseVerify()
            clearActiveMismatchAndAlert()
            return
        }

        let resolvedOS = gatewayOS ?? lastKnownGatewayOS
        let resolvedArch = gatewayArch ?? lastKnownGatewayArch

        if Self.isSameCorePrereleaseBehind(gatewayVersion: normGw, clientVersion: clientVer) {
            let pairKey = "\(gatewayId)|\(clientVer)|\(normGw)"
            let cacheKeys = prereleaseCacheKeys(gatewayId: gatewayId, clientVersion: clientVer, gatewayVersion: normGw)
            let now = Date()
            if let cached = cacheKeys.compactMap({ prereleaseVerifyCache[$0] }).first(where: {
                now.timeIntervalSince($0.checkedAt) < Self.checkThrottleSeconds
            }) {
                cancelPrereleaseVerify()
                if cached.suppressed {
                    clearActiveMismatchAndAlert()
                    return
                }
            } else if let gwURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL {
                if let curMismatch = activeMismatch, !cacheKeys.contains(curMismatch.pairKey) {
                    clearActiveMismatchAndAlert()
                }
                if let activeKey = prereleaseVerifyKey, cacheKeys.contains(activeKey), prereleaseVerifyTask != nil {
                    prereleaseVerifyAllowAlert = prereleaseVerifyAllowAlert || allowAlert
                    return
                }
                cancelPrereleaseVerify()
                let verifyGen = prereleaseVerifyGeneration
                prereleaseVerifyKey = pairKey
                prereleaseVerifyAllowAlert = allowAlert
                let expectedEpoch = GatewayRuntimeState.shared.epoch
                let requestContext = GatewayProfileStore.shared.hasMultipleGateways
                    ? profileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
                    : nil
                prereleaseVerifyTask = Task { [weak self] in
                    guard let self else { return }
                    let fetchedStatus: GatewaySelfUpdateStatus?
                    do {
                        fetchedStatus = try await APIClient.shared.fetchGatewaySelfUpdateStatus(
                            baseURL: gwURL,
                            refresh: false,
                            channel: "beta",
                            context: requestContext
                        )
                    } catch {
                        fetchedStatus = nil
                    }
                    guard self.prereleaseVerifyGeneration == verifyGen else { return }
                    let shouldAllowAlert = self.prereleaseVerifyAllowAlert
                    self.prereleaseVerifyTask = nil
                    self.prereleaseVerifyKey = nil
                    self.prereleaseVerifyAllowAlert = false

                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == expectedEpoch,
                          (profileId == nil || GatewayProfileStore.shared.activeProfileId == profileId),
                          self.lastKnownGatewayVersion == normGw else {
                        return
                    }
                    if let st = fetchedStatus {
                        let checkErrEmpty = (st.checkError ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        if st.ok == true && st.channel == "beta" && checkErrEmpty && !st.hasUpdate && !st.isInProgress {
                            let entry = (checkedAt: Date(), suppressed: true)
                            for key in cacheKeys {
                                self.prereleaseVerifyCache[key] = entry
                            }
                            self.clearActiveMismatchAndAlert()
                            return
                        }
                        if st.hasUpdate || (st.ok == true && st.channel != "beta" && checkErrEmpty) {
                            let entry = (checkedAt: Date(), suppressed: false)
                            for key in cacheKeys {
                                self.prereleaseVerifyCache[key] = entry
                            }
                        }
                    }
                    let mismatch = GatewayVersionMismatch(
                        profileId: profileId,
                        gatewayId: gatewayId,
                        gatewayName: gatewayName,
                        gatewayVersion: normGw,
                        clientVersion: clientVer,
                        isClientBeta: self.isClientBeta,
                        gatewayOS: resolvedOS ?? self.lastKnownGatewayOS,
                        gatewayArch: resolvedArch ?? self.lastKnownGatewayArch
                    )
                    self.applyMismatch(mismatch, allowAlert: shouldAllowAlert)
                }
                return
            }
        } else {
            cancelPrereleaseVerify()
        }

        let mismatch = GatewayVersionMismatch(
            profileId: profileId,
            gatewayId: gatewayId,
            gatewayName: gatewayName,
            gatewayVersion: normGw,
            clientVersion: clientVer,
            isClientBeta: isClientBeta,
            gatewayOS: resolvedOS,
            gatewayArch: resolvedArch
        )
        applyMismatch(mismatch, allowAlert: allowAlert)
    }

    private func scheduleAlertIfEligible(_ mismatch: GatewayVersionMismatch) {
        guard !isSuppressed(mismatch) else { return }
        guard !shouldPresentAlert else { return }
        pendingAlertTask?.cancel()
        let expectedKey = mismatch.pairKey
        let expectedEpoch = GatewayRuntimeState.shared.epoch
        let expectedProfileId = mismatch.profileId
        pendingAlertTask = Task { [weak self] in
            // Wait past the initial launch/foreground NavigationStack settle window before presenting.
            try? await Task.sleep(nanoseconds: 1_250_000_000)
            guard !Task.isCancelled, let self else { return }
            guard GatewayRuntimeState.shared.epoch == expectedEpoch else { return }
            if let expectedProfileId, GatewayProfileStore.shared.activeProfileId != expectedProfileId {
                return
            }
            guard let cur = self.activeMismatch, cur.pairKey == expectedKey else { return }
            guard !self.isSuppressed(cur) else { return }
            if let canPresent = self.canPresentAlertProvider, !canPresent() {
                return
            }
            if !self.shouldPresentAlert {
                self.shouldPresentAlert = true
            }
        }
    }

    // MARK: - Upgrade Command & Agent Handoff Prompt Builder

    public func recommendedUpgradeCommand(
        gatewayStatus: GatewaySelfUpdateStatus?,
        isBeta: Bool
    ) -> String {
        let method = (gatewayStatus?.installMethod ?? "").lowercased()
        let reason = (gatewayStatus?.cannotUpdateReason ?? "").lowercased()
        let os = (gatewayStatus?.os ?? lastKnownGatewayOS ?? AppSettings.shared.gatewayPlatform ?? "").lowercased()
        let isBrew = method == "homebrew" || reason.contains("homebrew") || reason.contains("brew upgrade")
        let isWinGet = method == "winget" || reason.contains("winget")
        let isReadonly = method == "readonly" || reason.contains("sudo mgy update")
        let isWindows = os.contains("win")

        if isBeta {
            if isBrew || isWinGet { return "mgy update --beta -force" }
            if isReadonly && !isWindows { return "sudo mgy update --beta" }
            return "mgy update --beta"
        }
        if isBrew { return "brew upgrade mgy" }
        if isWinGet { return "winget upgrade GHSaiMo.Multigravity" }
        if isReadonly && !isWindows { return "sudo mgy update" }
        return "mgy update"
    }

    public func buildAgentUpgradePrompt(
        gatewayStatus: GatewaySelfUpdateStatus?,
        errorMessage: String?,
        unsupported: Bool,
        isBeta: Bool
    ) -> String {
        let curGwRaw = gatewayStatus?.currentVersion ?? lastKnownGatewayVersion ?? ""
        let curGwNorm = Self.normalizeVersion(curGwRaw)
        let curGwDisp = curGwNorm.isEmpty ? String(localized: "未知") : "v\(curGwNorm)"
        let targetChannel = isBeta ? String(localized: "测试版 (Beta)") : String(localized: "正式版")
        let respChannel = (gatewayStatus?.channel ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let channelMatches = isBeta ? (respChannel == "beta") : (respChannel.isEmpty || respChannel == "stable")
        let latestRaw = channelMatches ? Self.normalizeVersion(gatewayStatus?.latestVersion ?? "") : ""
        let targetLine = latestRaw.isEmpty ? targetChannel : "\(targetChannel) (v\(latestRaw))"
        let osStr = gatewayStatus?.os ?? lastKnownGatewayOS ?? AppSettings.shared.gatewayPlatform ?? ""
        let archStr = gatewayStatus?.arch ?? lastKnownGatewayArch ?? ""
        let hostEnv = [osStr, archStr].filter { !$0.isEmpty }.joined(separator: "/")
        let envDisp = hostEnv.isEmpty ? String(localized: "未知") : hostEnv

        let detailRaw: String
        if unsupported {
            detailRaw = String(localized: "当前网关版本较旧，不支持远程自更新接口 (HTTP 404)")
        } else if let e = errorMessage?.trimmingCharacters(in: .whitespacesAndNewlines), !e.isEmpty {
            detailRaw = String(e.prefix(300))
        } else if channelMatches, let ce = gatewayStatus?.checkError?.trimmingCharacters(in: .whitespacesAndNewlines), !ce.isEmpty {
            detailRaw = String(ce.prefix(300))
        } else if let r = gatewayStatus?.cannotUpdateReason?.trimmingCharacters(in: .whitespacesAndNewlines), !r.isEmpty {
            detailRaw = String(r.prefix(300))
        } else if isBeta && gatewayStatus?.channel != "beta" && !curGwNorm.isEmpty && Self.isGatewayBehindClient(gatewayVersion: curGwNorm, clientVersion: clientReleaseVersion) {
            detailRaw = String(localized: "当前网关暂不支持远程直切 Beta 通道，需通过终端命令升级至匹配版本")
        } else {
            detailRaw = ""
        }

        let cmd = recommendedUpgradeCommand(gatewayStatus: gatewayStatus, isBeta: isBeta)
        let rollbackCmd = curGwNorm.isEmpty ? "mgy update -version <previous-version>" : "mgy update -version v\(curGwNorm)"

        var lines: [String] = [
            String(localized: "请帮我排查并升级本机的 Multigravity (mgy) 网关。"),
            "",
            String(localized: "当前环境："),
            String(localized: "- 手机端版本：\(clientVersionDisplay)"),
            String(localized: "- 当前网关版本：\(curGwDisp)"),
            String(localized: "- 目标通道：\(targetLine)"),
            String(localized: "- 宿主机环境：\(envDisp)")
        ]
        if !detailRaw.isEmpty {
            lines.append(String(localized: "- 错误或限制：\(detailRaw)"))
        }
        lines.append(String(localized: "- 建议升级命令：`\(cmd)`"))
        lines.append("")
        lines.append(String(localized: "执行要求："))
        lines.append(String(localized: "1. 先检查 mgy 当前安装路径与运行托管方式（mgy service status、launchd / systemd / Windows 服务 / tmux 或前台终端），并定位上述报错或无法一键更新的原因。"))
        lines.append(String(localized: "2. 执行合适的升级命令升级 mgy；若需要管理员/sudo 密码或交互确认，请先暂停并告知我，不要卡死在终端提示。"))
        lines.append(String(localized: "3. 升级完成后，请以原本的托管方式通过异步延迟 1-2 秒的方式重启 mgy（切勿直接杀掉进程后不拉起），重启期间手机会短暂断连数秒后自动重连。"))
        lines.append(String(localized: "4. 若升级失败或新版本启动异常，请先排查根因；必要时协助回滚至原版本（`\(rollbackCmd)`）。"))
        return lines.joined(separator: "\n")
    }
}
