import Foundation

public nonisolated enum RouteSlotKind: String, Sendable, Equatable {
    case lan
    case custom
    case cloud
}

public nonisolated enum RouteNonSelectionReason: String, Sendable, Equatable {
    case slowerDirect = "slower_direct"
    case directPreferredOverPublic = "direct_preferred"
    case stickyDirectTieKept = "sticky_direct_tie"
    case stickyPublicKept = "sticky_public_kept"
    case higherLatency = "higher_latency"
    case lowerPriorityFallback = "lower_priority"
}

public nonisolated struct RouteProbeCandidate: Sendable, Equatable {
    public let slot: RouteSlotKind
    public let urlString: String
    public let normalizedKey: String
    public let latencyMs: Double
    public let isPrivateDirect: Bool

    public init(
        slot: RouteSlotKind,
        urlString: String,
        normalizedKey: String,
        latencyMs: Double,
        isPrivateDirect: Bool
    ) {
        self.slot = slot
        self.urlString = urlString
        self.normalizedKey = normalizedKey
        self.latencyMs = latencyMs
        self.isPrivateDirect = isPrivateDirect
    }

    /// Candidates treated as Tier-1 direct routes: the configured LAN slot, or a Custom slot
    /// pointing to a private / VPN / Tailscale host.
    public var isDirectTier: Bool {
        slot == .lan || (slot == .custom && isPrivateDirect)
    }
}

public nonisolated struct RouteElectionDecision: Sendable, Equatable {
    public let selectedURL: String?
    public let selectedKey: String?
    public let selectedSlot: RouteSlotKind?
    public let nonSelectionReasons: [String: RouteNonSelectionReason]

    public init(
        selectedURL: String?,
        selectedKey: String?,
        selectedSlot: RouteSlotKind?,
        nonSelectionReasons: [String: RouteNonSelectionReason]
    ) {
        self.selectedURL = selectedURL
        self.selectedKey = selectedKey
        self.selectedSlot = selectedSlot
        self.nonSelectionReasons = nonSelectionReasons
    }
}

public nonisolated enum ProbeLoopAction: Equatable, Sendable {
    /// Continue awaiting in-flight probe tasks.
    case continueWaiting
    /// At least one direct-tier candidate succeeded while another direct-tier candidate is still pending;
    /// start a bounded grace timer so an unreachable peer cannot stall election.
    case startDirectPeerGraceTimer
    /// All direct-tier candidates have finished and at least one is reachable; cancel remaining
    /// public probes and elect immediately.
    case stopAndElect
}

/// Pure routing, LAN self-heal protection, and multi-direct probe election policy.
/// Kept free of UIKit / SwiftUI / singleton dependencies for fast native unit testing.
public nonisolated enum ConnectionRoutePolicy {
    /// Timeout for RFC1918 / `.local` LAN-only probes on direct Wi-Fi.
    public static let lanProbeTimeout: TimeInterval = 1.2
    /// Timeout for RFC1918 / `.local` LAN-only probes over cellular+VPN (e.g. Tailscale Subnet Router / NETMAP).
    public static let vpnLanProbeTimeout: TimeInterval = 2.5
    /// Timeout for Tailscale virtual hosts (`100.64/10`, `*.ts.net`) and public endpoints.
    public static let publicProbeTimeout: TimeInterval = 5.0
    /// Grace window to wait for a second private/VPN direct peer after the first direct peer answers
    /// during automatic probes, avoiding multi-second stalls when one tunnel is offline.
    public static let dualDirectPeerGraceTimeout: TimeInterval = 0.45
    /// Upper bound to wait for a second private/VPN direct peer during manual forced reprobes.
    public static let dualDirectManualGraceTimeout: TimeInterval = 2.5
    /// Anti-flap margin (ms) when two reachable direct-tier candidates have virtually identical latency
    /// and one of them is already remembered for the current network bucket.
    public static let directTieHysteresisMs: Double = 15.0
    /// Minimum absolute improvement (ms) for a non-remembered public endpoint to override a remembered public endpoint.
    public static let publicOverrideMinDeltaMs: Double = 150.0
    /// Maximum relative latency ratio for a non-remembered public endpoint to override a remembered public endpoint.
    public static let publicOverrideMaxLatencyRatio: Double = 0.60

    public static func normalizedKey(_ raw: String?) -> String? {
        guard let trimmed = raw?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    /// Returns whether a gateway-advertised LAN URL (`/api/v1/auth/endpoints` or `X-Antigravity-Lan-URL`)
    /// is allowed to overwrite the currently stored LAN slot.
    /// Protects both user-pinned LAN addresses (such as Subnet Router `10.x.x.x`) and Tailscale addresses.
    public static func shouldAllowLanAutoOverwrite(
        currentLanURL: String?,
        advertisedLanURL: String,
        isUserPinned: Bool,
        isCurrentTailscale: Bool
    ) -> Bool {
        guard let advertisedKey = normalizedKey(advertisedLanURL) else {
            return false
        }
        guard let currentKey = normalizedKey(currentLanURL) else {
            return true
        }
        if currentKey == advertisedKey {
            return false
        }
        if isUserPinned || isCurrentTailscale {
            return false
        }
        return true
    }

    /// Returns whether `probeEndpoints` should request `/api/v1/auth/endpoints` to self-heal `lanServerURL`.
    public static func shouldAttemptLanSelfHeal(
        isPaired: Bool,
        canProbeLanOnlyHost: Bool,
        lanURL: String?,
        isLanUserPinned: Bool,
        isLanTailscale: Bool,
        lanProbeCompletedAndFailed: Bool,
        lanIdentityMismatch: Bool,
        forceLanProbe: Bool,
        healCooldownElapsed: Bool
    ) -> Bool {
        guard isPaired, canProbeLanOnlyHost else { return false }
        let lanMissing = (normalizedKey(lanURL) == nil)
        if lanMissing {
            return true
        }
        if isLanUserPinned || isLanTailscale {
            return false
        }
        return lanProbeCompletedAndFailed && (lanIdentityMismatch || forceLanProbe || healCooldownElapsed)
    }

    /// Builds the set of direct-tier candidate keys that the concurrent probe TaskGroup should compare
    /// before short-circuiting slower public endpoints.
    public static func directPeerKeysForProbe(
        lanKey: String?,
        customKey: String?,
        customIsPrivateDirect: Bool
    ) -> Set<String> {
        var keys = Set<String>()
        if let lanKey, !lanKey.isEmpty {
            keys.insert(lanKey)
        }
        if let customKey, !customKey.isEmpty, customIsPrivateDirect {
            keys.insert(customKey)
        }
        return keys
    }

    /// Decides whether the concurrent probe loop should keep waiting, start a bounded peer grace timer,
    /// or short-circuit immediately to election.
    public static func probeLoopAction(
        directPeerKeys: Set<String>,
        completedKeys: Set<String>,
        reachableKeys: Set<String>,
        hasStartedGraceTimer: Bool
    ) -> ProbeLoopAction {
        guard !directPeerKeys.isEmpty else {
            return .continueWaiting
        }
        let hasReachableDirect = !directPeerKeys.isDisjoint(with: reachableKeys)
        guard hasReachableDirect else {
            return .continueWaiting
        }
        if directPeerKeys.isSubset(of: completedKeys) {
            return .stopAndElect
        }
        return hasStartedGraceTimer ? .continueWaiting : .startDirectPeerGraceTimer
    }

    /// Elects the optimal endpoint from reachable probe results.
    ///
    /// Rules:
    /// 1. Direct-tier routes (`lan` slot, plus `custom` slot when pointing to a private/VPN/Tailscale host)
    ///    strictly outrank public endpoints (`cloud` relay or public `custom`), preventing cloud sticky memory
    ///    from trapping a reachable Tailscale/Subnet-Router direct link on a high-latency relay.
    /// 2. When multiple direct-tier routes are reachable (`lan` and private/VPN `custom`), elect by lowest
    ///    measured latency (with a small 15ms anti-flap hysteresis when one direct peer is already remembered).
    /// 3. When only public routes are reachable (public `custom` vs `cloud`), preserve sticky bucket memory
    ///    unless the peer is dramatically faster (>= 150ms faster and < 60% latency); when no memory exists
    ///    (e.g. after manual Save or Reconnect), default to Custom -> Primary Cloud unless Cloud is dramatically faster.
    public static func electBestRoute(
        candidates: [RouteProbeCandidate],
        rememberedKey: String?,
        fallbackCloudURL: String?
    ) -> RouteElectionDecision {
        let normalizedRemembered = normalizedKey(rememberedKey)
        let directCandidates = candidates.filter(\.isDirectTier)
        let publicCandidates = candidates.filter { !$0.isDirectTier }

        if !directCandidates.isEmpty {
            let sortedDirect = directCandidates.sorted { lhs, rhs in
                let lMs = lhs.latencyMs > 0 ? lhs.latencyMs : Double.greatestFiniteMagnitude
                let rMs = rhs.latencyMs > 0 ? rhs.latencyMs : Double.greatestFiniteMagnitude
                if lMs != rMs {
                    return lMs < rMs
                }
                if lhs.slot != rhs.slot {
                    return lhs.slot == .lan
                }
                return lhs.normalizedKey < rhs.normalizedKey
            }

            let fastest = sortedDirect[0]
            var winner = fastest
            var keptRememberedTie = false

            if sortedDirect.count >= 2,
               let rememberedKey = normalizedRemembered,
               let rememberedDirect = sortedDirect.first(where: { $0.normalizedKey == rememberedKey }),
               rememberedDirect.normalizedKey != fastest.normalizedKey,
               rememberedDirect.latencyMs > 0,
               fastest.latencyMs > 0,
               (rememberedDirect.latencyMs - fastest.latencyMs) < directTieHysteresisMs {
                winner = rememberedDirect
                keptRememberedTie = true
            }

            var reasons: [String: RouteNonSelectionReason] = [:]
            for cand in directCandidates where cand.normalizedKey != winner.normalizedKey {
                if keptRememberedTie && cand.normalizedKey == fastest.normalizedKey {
                    reasons[cand.normalizedKey] = .stickyDirectTieKept
                } else {
                    reasons[cand.normalizedKey] = .slowerDirect
                }
            }
            for pub in publicCandidates {
                reasons[pub.normalizedKey] = .directPreferredOverPublic
            }

            return RouteElectionDecision(
                selectedURL: winner.urlString,
                selectedKey: winner.normalizedKey,
                selectedSlot: winner.slot,
                nonSelectionReasons: reasons
            )
        }

        let reachableCustom = publicCandidates.first(where: { $0.slot == .custom })
        let reachableCloud = publicCandidates.first(where: { $0.slot == .cloud })

        if let rc = reachableCustom, let rcloud = reachableCloud {
            let prefersCloud = (normalizedRemembered != nil && normalizedRemembered == rcloud.normalizedKey)
            let prefersCustomByMemory = (normalizedRemembered != nil && normalizedRemembered == rc.normalizedKey)
            let baseChoice = prefersCloud ? rcloud : rc
            let altChoice = prefersCloud ? rc : rcloud
            let altDramaticallyFaster = altChoice.latencyMs > 0 &&
                baseChoice.latencyMs - altChoice.latencyMs >= publicOverrideMinDeltaMs &&
                altChoice.latencyMs < baseChoice.latencyMs * publicOverrideMaxLatencyRatio
            let winner = altDramaticallyFaster ? altChoice : baseChoice
            let loser = altDramaticallyFaster ? baseChoice : altChoice
            let loserReason: RouteNonSelectionReason
            if altDramaticallyFaster {
                loserReason = .higherLatency
            } else if prefersCloud || prefersCustomByMemory {
                loserReason = .stickyPublicKept
            } else {
                loserReason = .lowerPriorityFallback
            }
            return RouteElectionDecision(
                selectedURL: winner.urlString,
                selectedKey: winner.normalizedKey,
                selectedSlot: winner.slot,
                nonSelectionReasons: [loser.normalizedKey: loserReason]
            )
        }

        if let rc = reachableCustom {
            return RouteElectionDecision(
                selectedURL: rc.urlString,
                selectedKey: rc.normalizedKey,
                selectedSlot: rc.slot,
                nonSelectionReasons: [:]
            )
        }

        if let rcloud = reachableCloud {
            return RouteElectionDecision(
                selectedURL: rcloud.urlString,
                selectedKey: rcloud.normalizedKey,
                selectedSlot: rcloud.slot,
                nonSelectionReasons: [:]
            )
        }

        if let fallbackCloud = fallbackCloudURL?.trimmingCharacters(in: .whitespacesAndNewlines),
           !fallbackCloud.isEmpty {
            return RouteElectionDecision(
                selectedURL: fallbackCloud,
                selectedKey: normalizedKey(fallbackCloud),
                selectedSlot: .cloud,
                nonSelectionReasons: [:]
            )
        }

        return RouteElectionDecision(
            selectedURL: nil,
            selectedKey: nil,
            selectedSlot: nil,
            nonSelectionReasons: [:]
        )
    }

    /// Returns whether fast Wi-Fi LAN promotion (`probeLanFastIfNeeded`) should decline to overwrite
    /// an already-active private/VPN direct custom route that is measurably faster than the LAN probe.
    public static func shouldKeepFasterActivePrivateCustomOverLan(
        activeKey: String?,
        customKey: String?,
        customIsPrivateDirect: Bool,
        activeReachableLatencyMs: Double?,
        lanLatencyMs: Double
    ) -> Bool {
        guard customIsPrivateDirect,
              let activeKey = normalizedKey(activeKey),
              let customKey = normalizedKey(customKey),
              activeKey == customKey,
              let activeMs = activeReachableLatencyMs,
              activeMs > 0,
              lanLatencyMs > 0 else {
            return false
        }
        return (activeMs + directTieHysteresisMs) <= lanLatencyMs
    }

    // MARK: - Active VPN Tunnel Classification (False-Positive Resistant)

    public nonisolated struct VPNInterfaceSnapshot: Sendable, Equatable {
        public let name: String
        public let ipv4Addresses: [String]
        public let ipv6Addresses: [String]

        public init(name: String, ipv4Addresses: [String] = [], ipv6Addresses: [String] = []) {
            self.name = name
            self.ipv4Addresses = ipv4Addresses
            self.ipv6Addresses = ipv6Addresses
        }
    }

    public nonisolated struct VPNDetectionResult: Sendable, Equatable {
        public let active: Bool
        public let signature: String
        public let activeInterfaceNames: [String]

        public init(active: Bool, signature: String, activeInterfaceNames: [String]) {
            self.active = active
            self.signature = signature
            self.activeInterfaceNames = activeInterfaceNames
        }
    }

    public static let vpnTunnelPrefixes: [String] = ["utun", "ipsec", "ppp", "tun", "tap", "wg", "zt"]

    public static func isVPNTunnelInterfaceName(_ rawName: String) -> Bool {
        let lower = rawName.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !lower.isEmpty else { return false }
        return vpnTunnelPrefixes.contains(where: { lower.hasPrefix($0) })
    }

    /// Accepts routable IPv6 addresses assigned to VPN tunnels: ULA (`fc00::/7`, including Tailscale
    /// `fd7a:115c:a1e0::/48` and Headscale custom ULA ranges) and Global Unicast (`2000::/3`), while
    /// rejecting idle iOS system `utun` link-local (`fe80::/10`), loopback (`::1`), and multicast (`ff00::/8`).
    public static func isValidTunnelIPv6(_ raw: String) -> Bool {
        let noZone = raw.split(separator: "%", maxSplits: 1).first.map(String.init)?.lowercased() ?? ""
        guard !noZone.isEmpty, noZone != "::", noZone != "::1", noZone.contains(":") else { return false }
        guard let firstGroup = noZone.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false).first,
              !firstGroup.isEmpty, firstGroup.count <= 4,
              let firstHextet = UInt16(firstGroup, radix: 16) else {
            return false
        }
        // Reject link-local fe80::/10 and multicast ff00::/8.
        if (firstHextet & 0xFFC0) == 0xFE80 || (firstHextet & 0xFF00) == 0xFF00 {
            return false
        }
        // Accept ULA fc00::/7 or Global Unicast 2000::/3.
        return (firstHextet & 0xFE00) == 0xFC00 || (firstHextet & 0xE000) == 0x2000
    }

    /// Distinguishes Global Unicast IPv6 (`2000::/3`) or Tailscale's fixed CGNAT ULA prefix (`fd7a:115c:a1e0::/48`)
    /// from generic Apple system ULA (`fdxx::`) addresses used by CompanionProxy/Apple Watch (`terminusd`) and IDS.
    public static func isRoutableOrTailscaleTunnelIPv6(_ raw: String) -> Bool {
        guard isValidTunnelIPv6(raw) else { return false }
        let noZone = raw.split(separator: "%", maxSplits: 1).first.map(String.init)?.lowercased() ?? ""
        if noZone.hasPrefix("fd7a:115c:a1e0:") {
            return true
        }
        guard let firstGroup = noZone.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false).first,
              let firstHextet = UInt16(firstGroup, radix: 16) else {
            return false
        }
        return (firstHextet & 0xE000) == 0x2000
    }

    /// Evaluates whether a real user VPN tunnel is active by cross-checking live `getifaddrs` tunnel
    /// interfaces against `CFNetworkCopySystemProxySettings()["__SCOPED__"]` and `NWPath`'s active `.other`
    /// interfaces.
    ///
    /// Why intersection instead of union:
    /// - iOS permanently spawns system `utun*` interfaces (Apple Watch `terminusd` / CompanionProxy,
    ///   iCloud/IDS, Continuity) with `fe80::` or generic `fdxx::` ULA addresses that are NOT in `__SCOPED__`
    ///   and NOT on the active `NWPath`.
    /// - Carrier VoLTE / VoWiFi (Wi-Fi Calling) brings up `ipsec0` (and `ipsec1` on dual-SIM) with
    ///   carrier-assigned IPv4/IPv6 addresses and can even appear in `__SCOPED__`, yet never appears on
    ///   the app's default `NWPath` nor carries user proxy settings.
    /// - Real user VPNs on iOS:
    ///   * Full-tunnel VPNs (Shadowrocket, Surge, Stash, Clash, WARP, WireGuard, system IKEv2/L2TP)
    ///     appear in `NWPath` `.other` interfaces AND have live `getifaddrs` addresses.
    ///   * Split-tunnel `NEPacketTunnelProvider` VPNs (Tailscale Subnet Router, split WireGuard/OpenVPN)
    ///     register their `utun*` in `__SCOPED__` AND hold a live IPv4 (or Tailscale/global IPv6) on that
    ///     exact same `utun*` interface.
    public static func evaluateActiveVPNState(
        interfaces: [VPNInterfaceSnapshot],
        scopedProxyHasExplicitConfig: [String: Bool],
        pathOtherInterfaceNames: Set<String>
    ) -> VPNDetectionResult {
        let normalizedScoped: [String: Bool] = Dictionary(
            scopedProxyHasExplicitConfig.map { ($0.key.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), $0.value) },
            uniquingKeysWith: { $0 || $1 }
        )
        let normalizedPathOther = Set(
            pathOtherInterfaceNames.map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
        )

        var entries = Set<String>()
        var activeNames = Set<String>()

        for iface in interfaces {
            let name = iface.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            guard isVPNTunnelInterfaceName(name) else { continue }

            let validV4 = iface.ipv4Addresses.filter { ip in
                !ip.isEmpty && ip != "0.0.0.0" && !ip.hasPrefix("127.") && !ip.hasPrefix("169.254.")
            }
            let validV6 = iface.ipv6Addresses.filter { isValidTunnelIPv6($0) }
            guard !validV4.isEmpty || !validV6.isEmpty else { continue }

            let inPathOther = normalizedPathOther.contains(name)
            let scopedExplicitProxy = normalizedScoped[name]
            let inScoped = (scopedExplicitProxy != nil)
            let hasExplicitProxy = (scopedExplicitProxy == true)

            let isActiveVPN: Bool
            if inPathOther {
                // System NWPath explicitly routes traffic over this active tunnel interface.
                isActiveVPN = true
            } else if name.hasPrefix("ipsec") {
                // Carrier VoLTE / VoWiFi (ipsec0/ipsec1) and Apple Watch terminusd IKEv2 tunnels are
                // never on NWPath and never carry explicit proxy rules; require either NWPath or proxy config.
                isActiveVPN = hasExplicitProxy
            } else if name.hasPrefix("utun") {
                // Split-tunnel NEPacketTunnelProvider (e.g. Tailscale/WireGuard): must exist in BOTH
                // getifaddrs and __SCOPED__, and carry either a routable IPv4, explicit proxy config,
                // or a Tailscale/Global IPv6 (excluding generic system ULA-only utuns).
                let hasQualifyingAddress = !validV4.isEmpty
                    || hasExplicitProxy
                    || validV6.contains(where: { isRoutableOrTailscaleTunnelIPv6($0) })
                isActiveVPN = inScoped && hasQualifyingAddress
            } else {
                // Explicit non-Apple tunnel prefixes (ppp, tun, tap, wg, zt): require __SCOPED__ confirmation.
                isActiveVPN = inScoped
            }

            guard isActiveVPN else { continue }
            activeNames.insert(name)
            for ip in validV4 {
                entries.insert("\(name)=\(ip)")
            }
            for ip in validV6 {
                entries.insert("\(name)=\(ip.lowercased())")
            }
            if inScoped {
                entries.insert("scoped:\(name)")
            }
            if inPathOther {
                entries.insert("path:\(name)")
            }
        }

        if activeNames.isEmpty {
            return VPNDetectionResult(active: false, signature: "", activeInterfaceNames: [])
        }
        return VPNDetectionResult(
            active: true,
            signature: entries.sorted().joined(separator: ","),
            activeInterfaceNames: activeNames.sorted()
        )
    }

    /// Canonicalizes gateway platform / OS strings (e.g. `"macOS (Chaos Stress Gateway)"`, `"darwin"`,
    /// `"Windows 11"`, `"win32"`, `"Linux"`) into stable identifiers (`"darwin"`, `"windows"`, `"linux"`,
    /// or lowercased fallback) so `/api/v1/pair`, `/gateway/status`, and endpoint probes never flip-flop
    /// `@Observable` state across `AppSettings` and `GatewayProfileStore`.
    public static func normalizedGatewayPlatform(_ raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        let lower = trimmed.lowercased()
        if lower == "darwin" || lower == "macos" || lower == "mac"
            || lower.hasPrefix("macos ") || lower.hasPrefix("macos(")
            || lower.hasPrefix("darwin ") || lower.hasPrefix("darwin(")
            || lower.hasPrefix("mac os") {
            return "darwin"
        }
        if lower == "windows" || lower == "win" || lower == "win32" || lower == "win64"
            || lower.hasPrefix("windows ") || lower.hasPrefix("windows(") {
            return "windows"
        }
        if lower == "linux"
            || lower.hasPrefix("linux ") || lower.hasPrefix("linux(") {
            return "linux"
        }
        return lower
    }

    /// Resolves a canonical gateway platform preferring `os` (`runtime.GOOS`) when present and falling
    /// back to `platform` so verbose descriptive `platform` labels never override canonical OS values.
    public static func resolvedGatewayPlatform(os: String?, platform: String?) -> String? {
        normalizedGatewayPlatform(os) ?? normalizedGatewayPlatform(platform)
    }
}
