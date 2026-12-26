// Run from the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/ConnectionRoutePolicy.swift ios/Tests/ConnectionRoutePolicyTests.swift -o /tmp/connection-route-policy-tests && /tmp/connection-route-policy-tests && rm -f /tmp/connection-route-policy-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertFalse(_ cond: Bool, _ message: String, line: UInt = #line) {
    if cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum ConnectionRoutePolicyTests {
    static func main() {
        testVpnLanTimeoutRelaxed()
        testUserPinnedLanProtectsSubnetRouterFromOverwriteAndSelfHeal()
        testTailscaleLanRemainsProtectedWithoutPin()
        testUnpinnedLanAllowsSelfHealOnlyAfterCompletedFailure()
        testEmptyLanAllowsAutoDiscovery()
        testDualDirectProbeLoopWaitsForPeerBeforeCancellingCloud()
        testSingleLanWithPublicCustomShortCircuitsImmediately()
        testCustomPrivateDirectBeatsStickyCloudRelay()
        testPublicCustomPreservesStickyCloudUnlessClearedOrDramaticallyFaster()
        testDualPrivateDirectElectsLowestLatencyRegardlessOfSlotOrder()
        testDualPrivateDirectTieHysteresisOnlyWhenRemembered()
        testFastWifiLanDoesNotDowngradeFasterActivePrivateCustom()
        testVPNDetectionRejectsSystemUtunAndCarrierIPSecFalsePositives()
        testVPNDetectionRecognizesRealFullAndSplitTunnelVPNs()
        testGatewayPlatformNormalizationAndResolution()
        print("ConnectionRoutePolicyTests passed")
    }

    static func testVpnLanTimeoutRelaxed() {
        assertEqual(ConnectionRoutePolicy.vpnLanProbeTimeout, 2.5, "vpnLanProbeTimeout should be relaxed to 2.5s")
        assertEqual(ConnectionRoutePolicy.lanProbeTimeout, 1.2, "direct Wi-Fi lanProbeTimeout remains 1.2s")
        assertEqual(ConnectionRoutePolicy.publicProbeTimeout, 5.0, "publicProbeTimeout remains 5.0s")
        assertTrue(
            ConnectionRoutePolicy.dualDirectPeerGraceTimeout > 0.2 && ConnectionRoutePolicy.dualDirectPeerGraceTimeout <= 1.0,
            "automatic dual-direct grace window should stay bounded under 1s"
        )
    }

    static func testUserPinnedLanProtectsSubnetRouterFromOverwriteAndSelfHeal() {
        let subnetLan = "http://10.10.0.5:58900"
        let advertisedLan = "http://192.168.1.50:58900"

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanURL: subnetLan,
                advertisedLanURL: advertisedLan,
                isUserPinned: true,
                isCurrentTailscale: false
            ),
            "user-pinned Subnet Router 10.x must never be overwritten by advertised 192.168.x"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired: true,
                canProbeLanOnlyHost: true,
                lanURL: subnetLan,
                isLanUserPinned: true,
                isLanTailscale: false,
                lanProbeCompletedAndFailed: true,
                lanIdentityMismatch: true,
                forceLanProbe: true,
                healCooldownElapsed: true
            ),
            "needsLanHeal must stay false for user-pinned Subnet Router even after forced probe failure"
        )
    }

    static func testTailscaleLanRemainsProtectedWithoutPin() {
        let tsLan = "http://100.64.12.34:58900"
        let advertisedLan = "http://192.168.1.50:58900"

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanURL: tsLan,
                advertisedLanURL: advertisedLan,
                isUserPinned: false,
                isCurrentTailscale: true
            ),
            "legacy unpinned Tailscale address in LAN slot must remain protected"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired: true,
                canProbeLanOnlyHost: true,
                lanURL: tsLan,
                isLanUserPinned: false,
                isLanTailscale: true,
                lanProbeCompletedAndFailed: true,
                lanIdentityMismatch: false,
                forceLanProbe: true,
                healCooldownElapsed: true
            ),
            "needsLanHeal must remain false for Tailscale LAN"
        )
    }

    static func testUnpinnedLanAllowsSelfHealOnlyAfterCompletedFailure() {
        let staleLan = "http://192.168.1.50:58900"
        let renewedLan = "http://192.168.1.88:58900"

        assertTrue(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanURL: staleLan,
                advertisedLanURL: renewedLan,
                isUserPinned: false,
                isCurrentTailscale: false
            ),
            "unpinned DHCP LAN should still allow advertised overwrite"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanURL: "http://192.168.1.50:58900/",
                advertisedLanURL: staleLan,
                isUserPinned: false,
                isCurrentTailscale: false
            ),
            "identical normalized LAN URL should be a no-op"
        )

        assertTrue(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired: true,
                canProbeLanOnlyHost: true,
                lanURL: staleLan,
                isLanUserPinned: false,
                isLanTailscale: false,
                lanProbeCompletedAndFailed: true,
                lanIdentityMismatch: false,
                forceLanProbe: false,
                healCooldownElapsed: true
            ),
            "unpinned LAN that completed probing and failed should allow self-heal after cooldown"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired: true,
                canProbeLanOnlyHost: true,
                lanURL: staleLan,
                isLanUserPinned: false,
                isLanTailscale: false,
                lanProbeCompletedAndFailed: false,
                lanIdentityMismatch: false,
                forceLanProbe: true,
                healCooldownElapsed: true
            ),
            "cancelled or unfinished LAN probe must not spuriously trigger self-heal"
        )
    }

    static func testEmptyLanAllowsAutoDiscovery() {
        assertTrue(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanURL: nil,
                advertisedLanURL: "http://192.168.1.50:58900",
                isUserPinned: true,
                isCurrentTailscale: false
            ),
            "cleared LAN slot should allow auto-discovery even if stale pin flag were passed"
        )

        assertTrue(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired: true,
                canProbeLanOnlyHost: true,
                lanURL: "   ",
                isLanUserPinned: false,
                isLanTailscale: false,
                lanProbeCompletedAndFailed: false,
                lanIdentityMismatch: false,
                forceLanProbe: false,
                healCooldownElapsed: false
            ),
            "missing LAN slot should allow self-heal discovery"
        )
    }

    static func testDualDirectProbeLoopWaitsForPeerBeforeCancellingCloud() {
        let lanKey = "http://100.64.0.2:58900"
        let customKey = "http://10.0.0.5:58900"
        let cloudKey = "https://r-abc.tw2.multigravity.app"

        let directKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey: lanKey,
            customKey: customKey,
            customIsPrivateDirect: true
        )
        assertEqual(directKeys, [lanKey, customKey], "both LAN and private custom belong to directPeerKeys")

        // 1. Cloud finishes first -> keep waiting for direct routes.
        assertEqual(
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys: directKeys,
                completedKeys: [cloudKey],
                reachableKeys: [cloudKey],
                hasStartedGraceTimer: false
            ),
            .continueWaiting,
            "reachable cloud must not short-circuit pending direct probes"
        )

        // 2. LAN (140ms) finishes while private custom is still pending -> start grace timer instead of cancelAll.
        assertEqual(
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys: directKeys,
                completedKeys: [lanKey],
                reachableKeys: [lanKey],
                hasStartedGraceTimer: false
            ),
            .startDirectPeerGraceTimer,
            "first direct peer finishing should start bounded grace timer rather than cancelling sibling direct peer"
        )

        // 3. Subsequent cloud arrival while grace timer is already running -> keep waiting.
        assertEqual(
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys: directKeys,
                completedKeys: [lanKey, cloudKey],
                reachableKeys: [lanKey, cloudKey],
                hasStartedGraceTimer: true
            ),
            .continueWaiting,
            "grace timer should only be started once"
        )

        // 4. Second direct peer completes -> immediately cancel remaining public cloud and elect.
        assertEqual(
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys: directKeys,
                completedKeys: [lanKey, customKey],
                reachableKeys: [lanKey, customKey],
                hasStartedGraceTimer: true
            ),
            .stopAndElect,
            "once all direct peers complete with at least one reachable, stop immediately"
        )
    }

    static func testSingleLanWithPublicCustomShortCircuitsImmediately() {
        let lanKey = "http://192.168.1.50:58900"
        let publicCustomKey = "https://home.example.com"

        let directKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey: lanKey,
            customKey: publicCustomKey,
            customIsPrivateDirect: false
        )
        assertEqual(directKeys, [lanKey], "public custom must not delay LAN short-circuit")

        assertEqual(
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys: directKeys,
                completedKeys: [lanKey],
                reachableKeys: [lanKey],
                hasStartedGraceTimer: false
            ),
            .stopAndElect,
            "LAN reaching HTTP 200 with only public custom/cloud must short-circuit immediately"
        )
    }

    static func testCustomPrivateDirectBeatsStickyCloudRelay() {
        let customTS = RouteProbeCandidate(
            slot: .custom,
            urlString: "http://100.64.0.2:58900",
            normalizedKey: "http://100.64.0.2:58900",
            latencyMs: 140.0,
            isPrivateDirect: true
        )
        let cloud = RouteProbeCandidate(
            slot: .cloud,
            urlString: "https://r-abc.tw2.multigravity.app",
            normalizedKey: "https://r-abc.tw2.multigravity.app",
            latencyMs: 276.0,
            isPrivateDirect: false
        )

        // Even though cloud (276ms) is remembered and 140ms is neither >=150ms faster nor <60% of 276ms,
        // private/Tailscale custom is direct-tier and must immediately escape sticky cloud relay.
        let decision = ConnectionRoutePolicy.electBestRoute(
            candidates: [customTS, cloud],
            rememberedKey: cloud.normalizedKey,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(decision.selectedURL, customTS.urlString, "private/Tailscale custom must beat remembered cloud relay")
        assertEqual(decision.selectedSlot, .custom, "selected slot should be .custom")
        assertEqual(
            decision.nonSelectionReasons[cloud.normalizedKey],
            .directPreferredOverPublic,
            "cloud should record directPreferredOverPublic reason"
        )
    }

    static func testPublicCustomPreservesStickyCloudUnlessClearedOrDramaticallyFaster() {
        let publicCustom = RouteProbeCandidate(
            slot: .custom,
            urlString: "https://byo.example.com",
            normalizedKey: "https://byo.example.com",
            latencyMs: 140.0,
            isPrivateDirect: false
        )
        let cloud = RouteProbeCandidate(
            slot: .cloud,
            urlString: "https://r-abc.tw2.multigravity.app",
            normalizedKey: "https://r-abc.tw2.multigravity.app",
            latencyMs: 276.0,
            isPrivateDirect: false
        )

        // Sticky cloud remembered: 276 - 140 = 136ms (< 150ms), so public custom does not flap.
        let stickyDecision = ConnectionRoutePolicy.electBestRoute(
            candidates: [publicCustom, cloud],
            rememberedKey: cloud.normalizedKey,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(stickyDecision.selectedURL, cloud.urlString, "public custom should keep sticky public cloud within hysteresis")
        assertEqual(
            stickyDecision.nonSelectionReasons[publicCustom.normalizedKey],
            .stickyPublicKept,
            "public custom should record stickyPublicKept reason"
        )

        // Sticky memory cleared (manual Save or Reconnect): Custom wins by default priority.
        let freshDecision = ConnectionRoutePolicy.electBestRoute(
            candidates: [publicCustom, cloud],
            rememberedKey: nil,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(freshDecision.selectedURL, publicCustom.urlString, "clearing sticky memory should elect public custom over slower cloud")

        // Dramatically faster public custom (100ms vs 276ms: delta 176ms >= 150ms and 100 < 165.6) overrides sticky cloud.
        let fastPublicCustom = RouteProbeCandidate(
            slot: .custom,
            urlString: "https://byo.example.com",
            normalizedKey: "https://byo.example.com",
            latencyMs: 100.0,
            isPrivateDirect: false
        )
        let overrideDecision = ConnectionRoutePolicy.electBestRoute(
            candidates: [fastPublicCustom, cloud],
            rememberedKey: cloud.normalizedKey,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(overrideDecision.selectedURL, fastPublicCustom.urlString, "dramatically faster public custom should override sticky cloud")
        assertEqual(
            overrideDecision.nonSelectionReasons[cloud.normalizedKey],
            .higherLatency,
            "slower cloud should record higherLatency reason"
        )
    }

    static func testDualPrivateDirectElectsLowestLatencyRegardlessOfSlotOrder() {
        let tailscale = RouteProbeCandidate(
            slot: .lan,
            urlString: "http://100.64.0.2:58900",
            normalizedKey: "http://100.64.0.2:58900",
            latencyMs: 140.0,
            isPrivateDirect: true
        )
        let subnetRouter = RouteProbeCandidate(
            slot: .custom,
            urlString: "http://10.0.0.5:58900",
            normalizedKey: "http://10.0.0.5:58900",
            latencyMs: 52.0,
            isPrivateDirect: true
        )
        let cloud = RouteProbeCandidate(
            slot: .cloud,
            urlString: "https://r-abc.tw2.multigravity.app",
            normalizedKey: "https://r-abc.tw2.multigravity.app",
            latencyMs: 320.0,
            isPrivateDirect: false
        )

        // Tailscale in LAN (140ms) vs Subnet Router in Custom (52ms) -> Subnet Router wins!
        let d1 = ConnectionRoutePolicy.electBestRoute(
            candidates: [tailscale, subnetRouter, cloud],
            rememberedKey: tailscale.normalizedKey,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(d1.selectedURL, subnetRouter.urlString, "faster Subnet Router in custom slot must beat slower Tailscale in LAN slot")
        assertEqual(d1.nonSelectionReasons[tailscale.normalizedKey], .slowerDirect, "slower LAN direct should record slowerDirect")
        assertEqual(d1.nonSelectionReasons[cloud.normalizedKey], .directPreferredOverPublic, "cloud should record directPreferredOverPublic")

        // Swapped: Subnet Router in LAN (52ms) vs Tailscale in Custom (140ms) -> Subnet Router still wins!
        let subnetInLan = RouteProbeCandidate(
            slot: .lan,
            urlString: subnetRouter.urlString,
            normalizedKey: subnetRouter.normalizedKey,
            latencyMs: 52.0,
            isPrivateDirect: true
        )
        let tailscaleInCustom = RouteProbeCandidate(
            slot: .custom,
            urlString: tailscale.urlString,
            normalizedKey: tailscale.normalizedKey,
            latencyMs: 140.0,
            isPrivateDirect: true
        )
        let d2 = ConnectionRoutePolicy.electBestRoute(
            candidates: [subnetInLan, tailscaleInCustom, cloud],
            rememberedKey: tailscaleInCustom.normalizedKey,
            fallbackCloudURL: cloud.urlString
        )
        assertEqual(d2.selectedURL, subnetInLan.urlString, "faster Subnet Router in LAN slot must beat slower Tailscale in custom slot")
        assertEqual(d2.nonSelectionReasons[tailscaleInCustom.normalizedKey], .slowerDirect, "slower custom direct should record slowerDirect")
    }

    static func testDualPrivateDirectTieHysteresisOnlyWhenRemembered() {
        let lan = RouteProbeCandidate(
            slot: .lan,
            urlString: "http://10.0.0.5:58900",
            normalizedKey: "http://10.0.0.5:58900",
            latencyMs: 54.0,
            isPrivateDirect: true
        )
        let custom = RouteProbeCandidate(
            slot: .custom,
            urlString: "http://100.64.0.2:58900",
            normalizedKey: "http://100.64.0.2:58900",
            latencyMs: 50.0,
            isPrivateDirect: true
        )

        // Within 15ms hysteresis while LAN is remembered -> stay on LAN to avoid flapping on 4ms jitter.
        let stickyTie = ConnectionRoutePolicy.electBestRoute(
            candidates: [lan, custom],
            rememberedKey: lan.normalizedKey,
            fallbackCloudURL: nil
        )
        assertEqual(stickyTie.selectedURL, lan.urlString, "4ms jitter within 15ms tie margin should keep remembered direct route")
        assertEqual(stickyTie.nonSelectionReasons[custom.normalizedKey], .stickyDirectTieKept, "should record stickyDirectTieKept")

        // Manual reprobe clears memory -> strictly faster custom (50ms < 54ms) wins.
        let freshTie = ConnectionRoutePolicy.electBestRoute(
            candidates: [lan, custom],
            rememberedKey: nil,
            fallbackCloudURL: nil
        )
        assertEqual(freshTie.selectedURL, custom.urlString, "without sticky memory, strictly lower latency direct peer should win")
    }

    static func testFastWifiLanDoesNotDowngradeFasterActivePrivateCustom() {
        assertTrue(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey: "http://10.0.0.5:58900",
                customKey: "http://10.0.0.5:58900/",
                customIsPrivateDirect: true,
                activeReachableLatencyMs: 50.0,
                lanLatencyMs: 140.0
            ),
            "fast Wi-Fi LAN probe (140ms) must not downgrade faster active private custom (50ms)"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey: "http://100.64.0.2:58900",
                customKey: "http://100.64.0.2:58900",
                customIsPrivateDirect: true,
                activeReachableLatencyMs: 140.0,
                lanLatencyMs: 5.0
            ),
            "5ms office Wi-Fi LAN must still promote over 140ms Tailscale custom"
        )

        assertFalse(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey: "https://byo.example.com",
                customKey: "https://byo.example.com",
                customIsPrivateDirect: false,
                activeReachableLatencyMs: 20.0,
                lanLatencyMs: 100.0
            ),
            "LAN must always promote over non-private public custom"
        )
    }

    static func testVPNDetectionRejectsSystemUtunAndCarrierIPSecFalsePositives() {
        // 1. Apple Watch CompanionProxy (terminusd) / iCloud / IDS utuns with fe80:: or generic fdxx:: ULA,
        //    plus carrier VoLTE/VoWiFi ipsec0/ipsec1 — none on NWPath and no explicit VPN proxy config.
        let systemOnly = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "utun0", ipv6Addresses: ["fe80::1"]),
                .init(name: "utun2", ipv6Addresses: ["fd12:3456:789a::1"]),
                .init(name: "ipsec0", ipv4Addresses: ["10.88.1.2"], ipv6Addresses: ["2408:8207::1"]),
                .init(name: "ipsec1", ipv4Addresses: ["100.64.10.5"]),
            ],
            scopedProxyHasExplicitConfig: [
                "ipsec0": false,
                "utun3": false, // stale scoped key without a live routable address
            ],
            pathOtherInterfaceNames: []
        )
        assertFalse(systemOnly.active, "system utun ULA and carrier VoWiFi ipsec interfaces must not trigger Wi-Fi (VPN)")
        assertEqual(systemOnly.activeInterfaceNames, [], "no active VPN interfaces should be reported")

        // 2. Even if an Apple system utun appears in __SCOPED__ with only a generic ULA (non-Tailscale, no IPv4, no proxy).
        let scopedSystemULA = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "utun1", ipv6Addresses: ["fdab:cdef:1234::2"]),
            ],
            scopedProxyHasExplicitConfig: ["utun1": false],
            pathOtherInterfaceNames: []
        )
        assertFalse(scopedSystemULA.active, "generic non-Tailscale ULA-only utun without IPv4/proxy/NWPath must not trigger VPN")
    }

    static func testVPNDetectionRecognizesRealFullAndSplitTunnelVPNs() {
        // 1. Split-tunnel Tailscale (IPv4 100.64.x.x + fd7a:115c:a1e0::, in __SCOPED__, NOT on default NWPath).
        let tailscaleSplit = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "utun0", ipv6Addresses: ["fe80::1"]),
                .init(name: "utun4", ipv4Addresses: ["100.64.12.34"], ipv6Addresses: ["fd7a:115c:a1e0::1"]),
            ],
            scopedProxyHasExplicitConfig: ["utun4": false],
            pathOtherInterfaceNames: []
        )
        assertTrue(tailscaleSplit.active, "split-tunnel Tailscale on scoped utun with 100.64/10 must be detected")
        assertEqual(tailscaleSplit.activeInterfaceNames, ["utun4"], "Tailscale utun4 should be reported")

        // 2. IPv6-only split-tunnel Tailscale (fd7a:115c:a1e0::/48 in __SCOPED__).
        let tailscaleV6Only = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "utun5", ipv6Addresses: ["fd7a:115c:a1e0::2"]),
            ],
            scopedProxyHasExplicitConfig: ["utun5": false],
            pathOtherInterfaceNames: []
        )
        assertTrue(tailscaleV6Only.active, "IPv6-only Tailscale ULA in __SCOPED__ must be detected")

        // 3. Full-tunnel proxy VPN (Shadowrocket/Surge/Stash/Clash: 198.18.0.1 in __SCOPED__ + NWPath .other).
        let proxyVpn = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "utun7", ipv4Addresses: ["198.18.0.1"]),
            ],
            scopedProxyHasExplicitConfig: ["utun7": true],
            pathOtherInterfaceNames: ["utun7"]
        )
        assertTrue(proxyVpn.active, "proxy TUN VPN must be detected")
        assertEqual(proxyVpn.activeInterfaceNames, ["utun7"], "proxy TUN utun7 should be reported")

        // 4. Real system IKEv2/IPsec VPN routed on NWPath .other.
        let systemIKEv2 = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: [
                .init(name: "ipsec0", ipv4Addresses: ["10.200.0.2"]),
            ],
            scopedProxyHasExplicitConfig: ["ipsec0": false],
            pathOtherInterfaceNames: ["ipsec0"]
        )
        assertTrue(systemIKEv2.active, "user IKEv2/IPsec VPN routed via NWPath .other must be detected")
        assertEqual(systemIKEv2.activeInterfaceNames, ["ipsec0"], "IKEv2 ipsec0 should be reported")
    }

    static func testGatewayPlatformNormalizationAndResolution() {
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("darwin"), "darwin", "canonical darwin preserved")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("macOS"), "darwin", "macOS maps to darwin")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("macOS (Chaos Stress Gateway)"), "darwin", "verbose macOS label maps to darwin")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("Mac OS X 15.2"), "darwin", "Mac OS label maps to darwin")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("  Windows 11  "), "windows", "verbose Windows label maps to windows")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("win32"), "windows", "win32 maps to windows")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("Linux (Ubuntu 24.04)"), "linux", "verbose Linux label maps to linux")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform("   "), nil, "blank platform normalizes to nil")
        assertEqual(ConnectionRoutePolicy.normalizedGatewayPlatform(nil), nil, "nil platform normalizes to nil")

        // Prefer canonical `os` over descriptive `platform`, fall back to `platform` when `os` is empty/nil.
        assertEqual(
            ConnectionRoutePolicy.resolvedGatewayPlatform(os: "darwin", platform: "macOS (Chaos Stress Gateway)"),
            "darwin",
            "status os+platform resolves identically to pair platform"
        )
        assertEqual(
            ConnectionRoutePolicy.resolvedGatewayPlatform(os: "linux", platform: "Ubuntu 24.04"),
            "linux",
            "canonical os takes precedence over distro-only platform label"
        )
        assertEqual(
            ConnectionRoutePolicy.resolvedGatewayPlatform(os: nil, platform: "Windows (Desktop)"),
            "windows",
            "falls back to normalized platform when os is absent"
        )
        assertEqual(
            ConnectionRoutePolicy.resolvedGatewayPlatform(os: "", platform: "macOS (Chaos Stress Gateway)"),
            "darwin",
            "falls back to normalized platform when os is empty"
        )
    }
}
