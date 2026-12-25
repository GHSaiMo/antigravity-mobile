import CFNetwork
import Darwin
import Foundation
import Network
import Observation
import os

public struct EndpointHealthStatus: Identifiable, Sendable {
    public let id: String
    public let urlString: String
    public let isReachable: Bool
    public let latencyMs: Double
    public let errorMessage: String?
    public let platform: String?
    public let gatewayId: String?
    
    public init(
        id: String,
        urlString: String,
        isReachable: Bool,
        latencyMs: Double,
        errorMessage: String? = nil,
        platform: String? = nil,
        gatewayId: String? = nil
    ) {
        self.id = id
        self.urlString = urlString
        self.isReachable = isReachable
        self.latencyMs = latencyMs
        self.errorMessage = errorMessage
        self.platform = platform
        self.gatewayId = gatewayId
    }
}

/// Thread-safe global network state container accessible from any queue/Sendable context
public final nonisolated class NetworkStatus: Sendable {
    public static let shared = NetworkStatus()
    private let _isCellular = OSAllocatedUnfairLock(initialState: false)
    private let _isWifi = OSAllocatedUnfairLock(initialState: true)
    private let _isVpnActive = OSAllocatedUnfairLock(initialState: false)
    private let _isConnected = OSAllocatedUnfairLock(initialState: true)
    private let _verifiedLanEndpointKey = OSAllocatedUnfairLock<String?>(initialState: nil)
    private let _verifiedLanEndpointKeys = OSAllocatedUnfairLock<Set<String>>(initialState: [])
    
    public var isCellular: Bool {
        get { _isCellular.withLock { $0 } }
        set { _isCellular.withLock { $0 = newValue } }
    }
    
    public var isWifi: Bool {
        get { _isWifi.withLock { $0 } }
        set { _isWifi.withLock { $0 = newValue } }
    }

    public var isVpnActive: Bool {
        get { _isVpnActive.withLock { $0 } }
        set { _isVpnActive.withLock { $0 = newValue } }
    }
    
    public var isConnected: Bool {
        get { _isConnected.withLock { $0 } }
        set { _isConnected.withLock { $0 = newValue } }
    }

    /// True when connected over direct Wi-Fi / wired Ethernet (optimistic LAN probing allowed).
    public var isDirectWifi: Bool {
        isWifi && !isCellular
    }

    /// True when LAN-only endpoints may be probed (direct Wi-Fi or active VPN tunnel such as Tailscale Subnet Router).
    public var canProbeLan: Bool {
        isDirectWifi || isVpnActive
    }

    /// True on plain cellular without an active VPN tunnel, where RFC1918 LAN addresses must be skipped.
    public var strictlyAvoidLan: Bool {
        !isDirectWifi && !isVpnActive
    }

    public var verifiedLanEndpointKey: String? {
        get { _verifiedLanEndpointKey.withLock { $0 } }
        set {
            _verifiedLanEndpointKey.withLock { $0 = newValue }
            _verifiedLanEndpointKeys.withLock { keys in
                if let key = newValue {
                    keys.insert(key)
                } else {
                    keys.removeAll()
                }
            }
        }
    }

    public var verifiedLanEndpointKeys: Set<String> {
        get { _verifiedLanEndpointKeys.withLock { $0 } }
        set {
            _verifiedLanEndpointKeys.withLock { $0 = newValue }
            _verifiedLanEndpointKey.withLock { current in
                if let current, newValue.contains(current) {
                    return
                }
                current = newValue.sorted().first
            }
        }
    }

    public func setVerifiedLanEndpoints(_ keys: Set<String>, primary: String? = nil) {
        _verifiedLanEndpointKeys.withLock { $0 = keys }
        let resolvedPrimary: String? = {
            if let primary, keys.contains(primary) { return primary }
            return keys.sorted().first
        }()
        _verifiedLanEndpointKey.withLock { $0 = resolvedPrimary }
    }

    public func addVerifiedLanEndpoint(_ key: String) {
        _ = _verifiedLanEndpointKeys.withLock { $0.insert(key) }
        _verifiedLanEndpointKey.withLock { $0 = key }
    }

    public func removeVerifiedLanEndpoint(_ key: String) {
        let remaining: Set<String> = _verifiedLanEndpointKeys.withLock { keys in
            keys.remove(key)
            return keys
        }
        _verifiedLanEndpointKey.withLock { current in
            if current == key {
                current = remaining.sorted().first
            }
        }
    }

    public static func normalizedEndpointKey(_ raw: String?) -> String? {
        ConnectionRoutePolicy.normalizedKey(raw)
    }

    public func isVerifiedLanEndpoint(_ raw: String?) -> Bool {
        guard let target = Self.normalizedEndpointKey(raw) else {
            return false
        }
        if _verifiedLanEndpointKeys.withLock({ $0.contains(target) }) {
            return true
        }
        return verifiedLanEndpointKey == target
    }

    public func clearVerifiedLanEndpoint() {
        _verifiedLanEndpointKey.withLock { $0 = nil }
        _verifiedLanEndpointKeys.withLock { $0.removeAll() }
    }
}

@Observable
@MainActor
public final class ConnectionManager {
    public static let shared = ConnectionManager()
    
    public var isProbing: Bool = false
    public var lastProbeDate: Date? = nil
    public var endpointStatuses: [String: EndpointHealthStatus] = [:]
    public var isCellular: Bool = false
    public var isWifi: Bool = true
    public var isVpnActive: Bool = false
    public var isConnectedToNetwork: Bool = true
    public var verifiedLanEndpointKey: String? = nil
    public var verifiedLanEndpointKeys: Set<String> = []
    public var lastElectionReasons: [String: RouteNonSelectionReason] = [:]

    public var isDirectWifi: Bool {
        isWifi && !isCellular
    }

    public var strictlyAvoidLan: Bool {
        !isDirectWifi && !isVpnActive
    }

    public func isVerifiedLanEndpoint(_ raw: String?) -> Bool {
        guard let target = Self.normalizedEndpointKey(raw) else {
            return false
        }
        if verifiedLanEndpointKeys.contains(target) || NetworkStatus.shared.isVerifiedLanEndpoint(target) {
            return true
        }
        return verifiedLanEndpointKey == target
    }

    private func setVerifiedLanEndpointKeys(_ keys: Set<String>, primary: String? = nil) {
        if verifiedLanEndpointKeys != keys {
            verifiedLanEndpointKeys = keys
        }
        let resolvedPrimary: String? = {
            if let primary, keys.contains(primary) { return primary }
            return keys.sorted().first
        }()
        if verifiedLanEndpointKey != resolvedPrimary {
            verifiedLanEndpointKey = resolvedPrimary
        }
        NetworkStatus.shared.setVerifiedLanEndpoints(keys, primary: resolvedPrimary)
    }

    private func addVerifiedLanEndpointKey(_ key: String) {
        if !verifiedLanEndpointKeys.contains(key) {
            verifiedLanEndpointKeys.insert(key)
        }
        if verifiedLanEndpointKey != key {
            verifiedLanEndpointKey = key
        }
        NetworkStatus.shared.addVerifiedLanEndpoint(key)
    }

    private func removeVerifiedLanEndpointKey(_ key: String) {
        if verifiedLanEndpointKeys.contains(key) {
            verifiedLanEndpointKeys.remove(key)
        }
        if verifiedLanEndpointKey == key {
            verifiedLanEndpointKey = verifiedLanEndpointKeys.sorted().first
        }
        NetworkStatus.shared.removeVerifiedLanEndpoint(key)
    }

    private func clearVerifiedLanEndpointState() {
        if verifiedLanEndpointKey != nil {
            verifiedLanEndpointKey = nil
        }
        if !verifiedLanEndpointKeys.isEmpty {
            verifiedLanEndpointKeys.removeAll()
        }
        NetworkStatus.shared.clearVerifiedLanEndpoint()
    }

    private static func normalizedGatewayPlatform(_ raw: String) -> String {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch lower {
        case "darwin", "macos", "mac": return "darwin"
        case "windows", "win": return "windows"
        case "linux": return "linux"
        default: return lower
        }
    }

    private func updateGatewayPlatformIfChanged(_ raw: String?, in settings: AppSettings) {
        guard let raw, !raw.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        let normalized = Self.normalizedGatewayPlatform(raw)
        let current = settings.gatewayPlatform.map(Self.normalizedGatewayPlatform)
        if current != normalized {
            settings.gatewayPlatform = normalized
        }
    }
    
    private let pathMonitor = NWPathMonitor()
    private let monitorQueue = DispatchQueue(label: "antigravity.connection_monitor", qos: .utility)
    private var networkLostTask: Task<Void, Never>?
    private var inFlightProbeTask: Task<String?, Never>?
    private var activeProbeGeneration: UInt64 = 0
    private var inFlightLanProbeTask: Task<Bool, Never>?
    private var opportunisticLanProbeTask: Task<Void, Never>?
    private var isAppForeground: Bool = true
    private var opportunisticLanConsecutiveMisses: Int = 0
    private var lastFailedLanProbeDate: Date? = nil
    private var lastLanEndpointHealAttemptDate: Date? = nil
    private var lastGatewaySignature: String? = nil
    private var lastVpnSignature: String = ""
    private var hasReceivedInitialPath: Bool = false

    private static let lanFastProbeFailureCooldown: TimeInterval = 30.0
    private static let vpnLanFailureCooldown: TimeInterval = 60.0
    private static let lanProbeTimeout: TimeInterval = ConnectionRoutePolicy.lanProbeTimeout
    private static let vpnLanProbeTimeout: TimeInterval = ConnectionRoutePolicy.vpnLanProbeTimeout
    private static let publicProbeTimeout: TimeInterval = ConnectionRoutePolicy.publicProbeTimeout
    private static let opportunisticLanBaseInterval: TimeInterval = 90.0
    private static let opportunisticLanStepInterval: TimeInterval = 15.0
    private static let opportunisticLanMaxInterval: TimeInterval = 120.0
    private static let preferredEndpointsDefaultsKey = "mgy_preferred_endpoints_by_network_v1"
    private static let maxRememberedNetworkEndpoints = 16
    private static let consecutiveFailureWindow: TimeInterval = 30.0
    private static let consecutiveFailureThreshold = 2
    private static let failureFailoverCooldown: TimeInterval = 15.0
    private var foregroundVpnRefreshTask: Task<Void, Never>? = nil
    private var preferredEndpointsByNetwork: [String: String] = [:]
    private var consecutiveTransportFailureOrigin: String? = nil
    private var consecutiveTransportFailureEpoch: UInt64 = 0
    private var consecutiveTransportFailureCount: Int = 0
    private var lastTransportFailureDate: Date? = nil
    private var lastFailureFailoverDate: Date? = nil
    
    private init() {
        if let saved = UserDefaults.standard.dictionary(forKey: Self.preferredEndpointsDefaultsKey) as? [String: String] {
            preferredEndpointsByNetwork = saved
        }
        startMonitoring()
    }

    public var currentNetworkBucketKey: String {
        if isDirectWifi {
            return isVpnActive ? "wifi+vpn" : "wifi"
        }
        return isVpnActive ? "cellular+vpn" : "cellular"
    }

    private func networkMemoryKey(gatewayId: String?, bucket: String? = nil) -> String {
        let gw = (gatewayId ?? GatewayRuntimeState.shared.activeGatewayId ?? "default")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let effectiveGw = gw.isEmpty ? "default" : gw
        return "\(effectiveGw)|\(bucket ?? currentNetworkBucketKey)"
    }

    public func preferredEndpointForCurrentNetwork(gatewayId: String? = nil) -> String? {
        preferredEndpointsByNetwork[networkMemoryKey(gatewayId: gatewayId)]
    }

    public func rememberPreferredEndpoint(_ urlString: String, gatewayId: String? = nil) {
        let clean = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !clean.isEmpty else { return }
        let key = networkMemoryKey(gatewayId: gatewayId)
        if preferredEndpointsByNetwork[key] == clean { return }
        preferredEndpointsByNetwork[key] = clean
        if preferredEndpointsByNetwork.count > Self.maxRememberedNetworkEndpoints,
           let oldestKey = preferredEndpointsByNetwork.keys.sorted().first(where: { $0 != key }) {
            preferredEndpointsByNetwork.removeValue(forKey: oldestKey)
        }
        UserDefaults.standard.set(preferredEndpointsByNetwork, forKey: Self.preferredEndpointsDefaultsKey)
    }

    public func invalidatePreferredEndpointForCurrentNetwork(gatewayId: String? = nil) {
        let key = networkMemoryKey(gatewayId: gatewayId)
        if preferredEndpointsByNetwork.removeValue(forKey: key) != nil {
            UserDefaults.standard.set(preferredEndpointsByNetwork, forKey: Self.preferredEndpointsDefaultsKey)
        }
    }

    /// Resets consecutive transport failure tracking when an endpoint answers cleanly.
    public func recordTransportSuccess(for url: URL?, reqEpoch: UInt64 = GatewayRuntimeState.shared.epoch) {
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
        guard let origin = Self.normalizedEndpointKey(url?.absoluteString) else { return }
        if consecutiveTransportFailureOrigin == origin {
            consecutiveTransportFailureCount = 0
            lastTransportFailureDate = nil
        }
        if !isProbing,
           let raw = url?.absoluteString,
           let scheme = url?.scheme,
           let host = url?.host {
            let base = url?.port.map { "\(scheme)://\(host):\($0)" } ?? "\(scheme)://\(host)"
            if !NetworkTransport.isLanOnlyHost(raw) || isDirectWifi || isVpnActive {
                rememberPreferredEndpoint(base)
            }
        }
    }

    /// Tracks consecutive transport drops/timeouts on the active endpoint and triggers an automatic
    /// single-flight route reprobe after 2 consecutive failures within 30s (subject to a 15s cooldown).
    public func recordTransportFailure(for url: URL?, reqEpoch: UInt64 = GatewayRuntimeState.shared.epoch) {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, isConnectedToNetwork else { return }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
        guard let origin = Self.normalizedEndpointKey(url?.absoluteString) else { return }
        let now = Date()
        if consecutiveTransportFailureEpoch != reqEpoch ||
            consecutiveTransportFailureOrigin != origin ||
            (lastTransportFailureDate.map { now.timeIntervalSince($0) > Self.consecutiveFailureWindow } ?? true) {
            consecutiveTransportFailureEpoch = reqEpoch
            consecutiveTransportFailureOrigin = origin
            consecutiveTransportFailureCount = 1
        } else {
            consecutiveTransportFailureCount += 1
        }
        lastTransportFailureDate = now

        guard consecutiveTransportFailureCount >= Self.consecutiveFailureThreshold else { return }
        if let lastFailover = lastFailureFailoverDate,
           now.timeIntervalSince(lastFailover) < Self.failureFailoverCooldown {
            return
        }
        consecutiveTransportFailureCount = 0
        lastFailureFailoverDate = now
        invalidatePreferredEndpointForCurrentNetwork()
        DiagnosticLogStore.shared.record(
            tag: "Route",
            message: "Consecutive transport failures on \(NetworkTransport.extractHost(from: url?.absoluteString ?? origin)); triggering adaptive reprobe [\(currentNetworkBucketKey)]",
            level: "WARN"
        )
        Task { @MainActor [weak self] in
            guard let self else { return }
            await AcceleratedConnectionPool.shared.evictAll()
            _ = await self.probeEndpoints(forceLanProbe: self.isDirectWifi, ignoreRememberedPreference: true)
        }
    }

    /// Explicitly initializes the singleton and ensures `NWPathMonitor` is running from app launch.
    public func ensureStarted() {
        // Accessing `ConnectionManager.shared` starts `pathMonitor` in `init()`.
    }

    /// Updates foreground visibility so opportunistic direct-Wi-Fi LAN re-probing runs strictly
    /// while the user is actively using the app and never wakes in the background.
    public func setAppForeground(_ active: Bool) {
        let changed = (isAppForeground != active)
        isAppForeground = active
        if active {
            opportunisticLanConsecutiveMisses = 0
            if changed || opportunisticLanProbeTask == nil {
                startOpportunisticLanProbeLoop()
            }
        } else {
            opportunisticLanProbeTask?.cancel()
            opportunisticLanProbeTask = nil
        }
    }

    /// Clears recent LAN probe failure cooldown when returning to foreground so walking back onto
    /// home Wi-Fi or toggling a VPN while suspended immediately re-evaluates LAN reachability.
    /// Runs `getifaddrs` / `CFNetworkCopySystemProxySettings` off MainActor to keep app resume jank-free.
    public func noteForegroundResume() {
        lastFailedLanProbeDate = nil
        lastLanEndpointHealAttemptDate = nil
        opportunisticLanConsecutiveMisses = 0
        let pathOtherNames = Self.extractOtherInterfaceNames(from: pathMonitor.currentPath)
        foregroundVpnRefreshTask?.cancel()
        foregroundVpnRefreshTask = Task { @MainActor [weak self] in
            let vpnState = await Task.detached(priority: .utility) {
                ConnectionManager.detectActiveVPNState(pathOtherInterfaceNames: pathOtherNames)
            }.value
            guard let self, !Task.isCancelled else { return }
            self.foregroundVpnRefreshTask = nil
            let vpnChanged = self.applyDetectedVPNState(vpnState)
            if vpnChanged, AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode {
                _ = await self.probeEndpoints()
            }
        }
    }

    /// Cancels in-flight probes and clears cached endpoint health when switching between decoupled gateways.
    public func resetForGatewaySwitch() {
        activeProbeGeneration &+= 1
        foregroundVpnRefreshTask?.cancel()
        foregroundVpnRefreshTask = nil
        inFlightProbeTask?.cancel()
        inFlightProbeTask = nil
        inFlightLanProbeTask?.cancel()
        inFlightLanProbeTask = nil
        endpointStatuses.removeAll()
        lastElectionReasons.removeAll()
        lastFailedLanProbeDate = nil
        lastLanEndpointHealAttemptDate = nil
        opportunisticLanConsecutiveMisses = 0
        clearVerifiedLanEndpointState()
        consecutiveTransportFailureOrigin = nil
        consecutiveTransportFailureCount = 0
        lastTransportFailureDate = nil
        lastFailureFailoverDate = nil
        isProbing = false
        if isAppForeground {
            startOpportunisticLanProbeLoop()
        }
    }

    private func opportunisticLanIntervalSeconds() -> TimeInterval {
        min(
            Self.opportunisticLanMaxInterval,
            Self.opportunisticLanBaseInterval + Double(opportunisticLanConsecutiveMisses) * Self.opportunisticLanStepInterval
        )
    }

    private func startOpportunisticLanProbeLoop() {
        opportunisticLanProbeTask?.cancel()
        guard isAppForeground else {
            opportunisticLanProbeTask = nil
            return
        }
        opportunisticLanProbeTask = Task { @MainActor [weak self] in
            while !Task.isCancelled {
                guard let self, self.isAppForeground else { break }
                let interval = self.opportunisticLanIntervalSeconds()
                try? await Task.sleep(nanoseconds: UInt64(interval * 1_000_000_000))
                guard !Task.isCancelled, self.isAppForeground else { break }
                await self.runOpportunisticLanProbeIfEligible()
            }
        }
    }

    /// Lightweight periodic LAN `/healthz` re-check (90–120s) while staying in foreground on direct Wi-Fi
    /// but currently routed via cloud/custom (e.g., host Mac woke up or started `mgy` later without any
    /// Wi-Fi path change).
    private func runOpportunisticLanProbeIfEligible() async {
        let settings = AppSettings.shared
        guard isAppForeground, settings.isPaired, !settings.isDemoMode else { return }
        guard isConnectedToNetwork, isDirectWifi, !isProbing else { return }
        guard let lan = settings.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines),
              !lan.isEmpty,
              let cleanLan = Self.normalizedEndpointKey(lan) else {
            return
        }
        if Self.normalizedEndpointKey(settings.activeServerURL) == cleanLan {
            opportunisticLanConsecutiveMisses = 0
            return
        }
        let switched = await probeLanFastIfNeeded(force: false, timeout: 0.65)
        if switched || Self.normalizedEndpointKey(settings.activeServerURL) == cleanLan {
            opportunisticLanConsecutiveMisses = 0
            if switched {
                DiagnosticLogStore.shared.record(
                    tag: "Route",
                    message: "Opportunistic Wi-Fi LAN probe promoted \(NetworkTransport.extractHost(from: lan))"
                )
            }
        } else {
            opportunisticLanConsecutiveMisses = min(opportunisticLanConsecutiveMisses + 1, 2)
        }
    }

    private static func normalizedEndpointKey(_ raw: String?) -> String? {
        NetworkStatus.normalizedEndpointKey(raw)
    }

    /// Accepts routable IPv6 addresses assigned to VPN tunnels: ULA (`fc00::/7`, including Tailscale
    /// `fd7a:115c:a1e0::/48` and Headscale custom ULA ranges) and Global Unicast (`2000::/3`), while
    /// rejecting idle iOS system `utun` link-local (`fe80::/10`), loopback (`::1`), and multicast (`ff00::/8`).
    nonisolated internal static func isValidTunnelIPv6(_ raw: String) -> Bool {
        ConnectionRoutePolicy.isValidTunnelIPv6(raw)
    }

    nonisolated internal static func extractOtherInterfaceNames(from path: NWPath?) -> Set<String> {
        guard let path, path.status == .satisfied else { return [] }
        return Set(
            path.availableInterfaces
                .filter { $0.type == .other }
                .map { $0.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
    }

    nonisolated private static func scopedEntryHasExplicitProxy(_ raw: Any) -> Bool {
        guard let dict = raw as? [String: Any] else { return false }
        let keys = ["HTTPEnable", "HTTPSEnable", "SOCKSEnable", "ProxyAutoConfigEnable"]
        for key in keys {
            if let num = dict[key] as? NSNumber, num.intValue != 0 {
                return true
            }
            if let flag = dict[key] as? Bool, flag {
                return true
            }
        }
        return false
    }

    /// Detects active user VPN tunnel interfaces (Tailscale, WireGuard, ZeroTier, OpenVPN, Clash/Surge/Shadowrocket
    /// TUN, system IKEv2/L2TP) by intersecting live `getifaddrs` addresses with `CFNetworkCopySystemProxySettings()["__SCOPED__"]`
    /// and `NWPath` `.other` interfaces. Excludes carrier VoLTE/VoWiFi `ipsec*` and Apple system `utun*` daemons.
    nonisolated public static func detectActiveVPNState(
        pathOtherInterfaceNames: Set<String> = []
    ) -> (active: Bool, signature: String) {
        var v4ByName: [String: [String]] = [:]
        var v6ByName: [String: [String]] = [:]

        var ifaddrPtr: UnsafeMutablePointer<ifaddrs>?
        if getifaddrs(&ifaddrPtr) == 0, let firstAddr = ifaddrPtr {
            defer { freeifaddrs(ifaddrPtr) }

            var cursor: UnsafeMutablePointer<ifaddrs>? = firstAddr
            while let ptr = cursor {
                let ifa = ptr.pointee
                cursor = ifa.ifa_next

                let flags = Int32(ifa.ifa_flags)
                let isUp = (flags & IFF_UP) != 0
                let isRunning = (flags & IFF_RUNNING) != 0
                let isLoopback = (flags & IFF_LOOPBACK) != 0
                guard isUp, isRunning, !isLoopback,
                      let namePtr = ifa.ifa_name,
                      let addrPtr = ifa.ifa_addr else {
                    continue
                }

                let name = String(cString: namePtr).lowercased()
                guard ConnectionRoutePolicy.isVPNTunnelInterfaceName(name) else {
                    continue
                }

                let family = Int32(addrPtr.pointee.sa_family)
                if family == AF_INET {
                    var sin = sockaddr_in()
                    memcpy(&sin, addrPtr, MemoryLayout<sockaddr_in>.size)
                    var buf = [CChar](repeating: 0, count: Int(INET_ADDRSTRLEN))
                    var addr = sin.sin_addr
                    if inet_ntop(AF_INET, &addr, &buf, socklen_t(INET_ADDRSTRLEN)) != nil {
                        let ip = String(cString: buf)
                        if !ip.isEmpty && ip != "0.0.0.0" && !ip.hasPrefix("127.") && !ip.hasPrefix("169.254.") {
                            v4ByName[name, default: []].append(ip)
                        }
                    }
                } else if family == AF_INET6 {
                    var sin6 = sockaddr_in6()
                    memcpy(&sin6, addrPtr, MemoryLayout<sockaddr_in6>.size)
                    var buf = [CChar](repeating: 0, count: Int(INET6_ADDRSTRLEN))
                    var addr6 = sin6.sin6_addr
                    if inet_ntop(AF_INET6, &addr6, &buf, socklen_t(INET6_ADDRSTRLEN)) != nil {
                        let ip = String(cString: buf).lowercased()
                        if isValidTunnelIPv6(ip) {
                            v6ByName[name, default: []].append(ip)
                        }
                    }
                }
            }
        }

        var scopedProxyHasExplicitConfig: [String: Bool] = [:]
        if let proxySettings = CFNetworkCopySystemProxySettings()?.takeRetainedValue() as? [String: Any],
           let scoped = proxySettings["__SCOPED__"] as? [String: Any] {
            for (key, value) in scoped {
                let low = key.lowercased()
                if ConnectionRoutePolicy.isVPNTunnelInterfaceName(low) {
                    scopedProxyHasExplicitConfig[low] = scopedEntryHasExplicitProxy(value)
                }
            }
        }

        let allNames = Set(v4ByName.keys).union(v6ByName.keys)
        let snapshots = allNames.map { name in
            ConnectionRoutePolicy.VPNInterfaceSnapshot(
                name: name,
                ipv4Addresses: v4ByName[name] ?? [],
                ipv6Addresses: v6ByName[name] ?? []
            )
        }
        let result = ConnectionRoutePolicy.evaluateActiveVPNState(
            interfaces: snapshots,
            scopedProxyHasExplicitConfig: scopedProxyHasExplicitConfig,
            pathOtherInterfaceNames: pathOtherInterfaceNames
        )
        return (result.active, result.signature)
    }

    private func failoverActiveLanRouteIfNeeded() {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        guard let active = settings.activeServerURL,
              NetworkTransport.isLanOnlyHost(active) else {
            return
        }
        let nonLanCustom = settings.customServerURL?.trimmingCharacters(in: .whitespacesAndNewlines)
        if let custom = nonLanCustom, !custom.isEmpty, !NetworkTransport.isLanOnlyHost(custom) {
            settings.activeServerURL = custom
        } else if let lan = settings.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !lan.isEmpty, !NetworkTransport.isLanOnlyHost(lan) {
            settings.activeServerURL = lan
        } else if let cloud = settings.primaryCloudURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !cloud.isEmpty, !NetworkTransport.isLanOnlyHost(cloud) {
            settings.activeServerURL = cloud
        }
    }

    /// Re-scans active VPN tunnel interfaces (useful when returning from a VPN app like Tailscale
    /// whose split-tunnel subnet route change may not trigger a fresh default-gateway NWPath update).
    @discardableResult
    public func refreshVpnStateIfChanged() -> Bool {
        let pathOtherNames = Self.extractOtherInterfaceNames(from: pathMonitor.currentPath)
        return applyDetectedVPNState(Self.detectActiveVPNState(pathOtherInterfaceNames: pathOtherNames))
    }

    @discardableResult
    private func refreshVpnStateIfChangedOffMain() async -> Bool {
        let pathOtherNames = Self.extractOtherInterfaceNames(from: pathMonitor.currentPath)
        let vpnState = await Task.detached(priority: .utility) {
            ConnectionManager.detectActiveVPNState(pathOtherInterfaceNames: pathOtherNames)
        }.value
        return applyDetectedVPNState(vpnState)
    }

    @discardableResult
    private func applyDetectedVPNState(_ vpnState: (active: Bool, signature: String)) -> Bool {
        let changed = (vpnState.active != self.isVpnActive) || (vpnState.signature != self.lastVpnSignature)
        NetworkStatus.shared.isVpnActive = vpnState.active
        self.isVpnActive = vpnState.active
        self.lastVpnSignature = vpnState.signature
        if changed {
            self.lastFailedLanProbeDate = nil
            Task {
                await AcceleratedConnectionPool.shared.evictAll()
            }
            if !self.isDirectWifi {
                clearVerifiedLanEndpointState()
                if !vpnState.active {
                    failoverActiveLanRouteIfNeeded()
                }
            }
        }
        return changed
    }

    public func endpointStatus(for urlString: String?) -> EndpointHealthStatus? {
        guard let targetKey = Self.normalizedEndpointKey(urlString) else { return nil }
        if let raw = urlString, let direct = endpointStatuses[raw] {
            return direct
        }
        return endpointStatuses.first(where: { Self.normalizedEndpointKey($0.key) == targetKey })?.value
    }

    private func startMonitoring() {
        pathMonitor.pathUpdateHandler = { [weak self] path in
            let isSatisfied = (path.status == .satisfied)
            let currentWifi = path.usesInterfaceType(.wifi) || path.usesInterfaceType(.wiredEthernet)
            // Only fall back to `isExpensive` when neither Wi-Fi nor Ethernet is active (e.g. cellular VPN
            // wrapped as `.other`), so Low Data Mode Wi-Fi / travel-router hotspots are never misclassified as cellular.
            let currentCellular = path.usesInterfaceType(.cellular) || (!currentWifi && path.isExpensive)
            let pathOtherNames = Self.extractOtherInterfaceNames(from: path)
            let vpnState = Self.detectActiveVPNState(pathOtherInterfaceNames: pathOtherNames)
            let gatewaySig = path.gateways.map(\.debugDescription).sorted().joined(separator: ",")
            
            NetworkStatus.shared.isConnected = isSatisfied
            NetworkStatus.shared.isCellular = currentCellular
            NetworkStatus.shared.isWifi = currentWifi
            NetworkStatus.shared.isVpnActive = vpnState.active
            
            Task { @MainActor [weak self] in
                guard let self = self else { return }
                let wasCellular = self.isCellular
                let wasWifi = self.isWifi
                let wasDirectWifi = self.isDirectWifi
                let wasVpn = self.isVpnActive
                let wasVpnSig = self.lastVpnSignature
                let wasConnected = self.isConnectedToNetwork
                let wasInitial = !self.hasReceivedInitialPath
                let gatewayChanged = (self.lastGatewaySignature != nil && self.lastGatewaySignature != gatewaySig)
                
                self.hasReceivedInitialPath = true
                self.isConnectedToNetwork = isSatisfied
                self.isCellular = currentCellular
                self.isWifi = currentWifi
                self.isVpnActive = vpnState.active
                self.lastVpnSignature = vpnState.signature
                if isSatisfied {
                    self.lastGatewaySignature = gatewaySig
                }
                
                if !isSatisfied {
                    if wasConnected {
                        DiagnosticLogStore.shared.record(tag: "Net", message: "Network path unsatisfied (offline)", level: "WARN")
                    }
                    self.lastFailedLanProbeDate = nil
                    self.clearVerifiedLanEndpointState()
                    // Interface switching in progress (e.g. Wi-Fi severed, cellular acquiring)
                    self.networkLostTask?.cancel()
                    self.networkLostTask = Task { [weak self] in
                        try? await Task.sleep(nanoseconds: 500_000_000)
                        guard let self, !Task.isCancelled else { return }
                        guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
                        await self.probeEndpoints()
                    }
                } else {
                    self.networkLostTask?.cancel()
                    self.networkLostTask = nil
                    
                    let vpnChanged = (wasVpn != vpnState.active) || (wasVpnSig != vpnState.signature)
                    let routeChanged = wasInitial || !wasConnected || wasCellular != currentCellular || wasWifi != currentWifi || vpnChanged || gatewayChanged
                    if routeChanged {
                        DiagnosticLogStore.shared.record(
                            tag: "Net",
                            message: "Path changed: wifi=\(currentWifi) cell=\(currentCellular) vpn=\(vpnState.active)"
                        )
                        self.lastFailedLanProbeDate = nil
                        self.opportunisticLanConsecutiveMisses = 0
                        let nowDirectWifi = currentWifi && !currentCellular
                        if !nowDirectWifi && (wasDirectWifi || vpnChanged || !vpnState.active) {
                            // Require fresh /healthz confirmation under the new non-Wi-Fi/VPN path
                            // so stale Wi-Fi LAN reachability never stalls cellular proxy/Clash users.
                            self.clearVerifiedLanEndpointState()
                        }
                        let settings = AppSettings.shared
                        guard settings.isPaired, !settings.isDemoMode else { return }
                        // Immediately fail over activeServerURL away from a LAN-only host when leaving direct
                        // Wi-Fi or tearing down a VPN; if a VPN subnet route (e.g. Tailscale) still reaches
                        // the LAN, the concurrent probe below will hot-promote LAN back within ~100ms.
                        if !nowDirectWifi && (!vpnState.active || wasDirectWifi || vpnChanged) {
                            self.failoverActiveLanRouteIfNeeded()
                        }
                        Task {
                            await AcceleratedConnectionPool.shared.evictAll()
                            await self.probeEndpoints()
                        }
                    }
                }
            }
        }
        pathMonitor.start(queue: monitorQueue)
        
        let initialPath = pathMonitor.currentPath
        let initialVpn = Self.detectActiveVPNState(pathOtherInterfaceNames: Self.extractOtherInterfaceNames(from: initialPath))
        NetworkStatus.shared.isVpnActive = initialVpn.active
        self.isVpnActive = initialVpn.active
        self.lastVpnSignature = initialVpn.signature
        if initialPath.status == .satisfied {
            let currentWifi = initialPath.usesInterfaceType(.wifi) || initialPath.usesInterfaceType(.wiredEthernet)
            let currentCellular = initialPath.usesInterfaceType(.cellular) || (!currentWifi && initialPath.isExpensive)
            NetworkStatus.shared.isConnected = true
            NetworkStatus.shared.isCellular = currentCellular
            NetworkStatus.shared.isWifi = currentWifi
            self.isConnectedToNetwork = true
            self.isCellular = currentCellular
            self.isWifi = currentWifi
        }
        startOpportunisticLanProbeLoop()
    }

    /// Called when an authenticated response from the active gateway advertises a refreshed LAN URL
    /// (e.g. via `X-Antigravity-Lan-URL`). Clears LAN failure cooldown and promotes to LAN on Wi-Fi
    /// once `/healthz` + `gateway_id` verifies reachability.
    public func noteLanURLHealedAndPromoteIfEligible() {
        lastFailedLanProbeDate = nil
        lastLanEndpointHealAttemptDate = nil
        opportunisticLanConsecutiveMisses = 0
        guard isAppForeground, isConnectedToNetwork, isDirectWifi, !isProbing else { return }
        Task { @MainActor [weak self] in
            guard let self else { return }
            _ = await self.probeLanFastIfNeeded(force: true, timeout: 0.85)
        }
    }

    /// Ultra-fast LAN-only pre-probe on direct Wi-Fi when `activeServerURL` is not yet the LAN endpoint.
    /// Intentionally skipped on cellular+VPN so ordinary proxy VPNs (Clash/Shadowrocket) never stall foreground resume;
    /// cellular+VPN LAN promotion happens asynchronously via `probeEndpoints()`.
    /// Returns `true` if LAN answered HTTP 200 and `activeServerURL` was switched to LAN.
    @discardableResult
    public func probeLanFastIfNeeded(force: Bool = false, timeout: TimeInterval = 0.65) async -> Bool {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return false }
        guard self.isDirectWifi else { return false }
        guard let lan = settings.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines),
              !lan.isEmpty,
              let cleanLan = Self.normalizedEndpointKey(lan) else {
            return false
        }
        if Self.normalizedEndpointKey(settings.activeServerURL) == cleanLan {
            return false
        }
        if !force,
           let lastFail = lastFailedLanProbeDate,
           Date().timeIntervalSince(lastFail) < Self.lanFastProbeFailureCooldown {
            return false
        }
        if let existing = inFlightLanProbeTask {
            return await existing.value
        }

        let startEpoch = GatewayRuntimeState.shared.epoch
        let expectedGwId = GatewayRuntimeState.shared.activeGatewayId
        let task = Task<Bool, Never> { @MainActor [weak self] in
            guard let self else { return false }
            let status = await Self.testSingleEndpoint(urlString: lan, timeout: timeout, expectedGatewayId: expectedGwId)
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return false }
            self.endpointStatuses[status.urlString] = status
            if status.isReachable {
                if self.lastFailedLanProbeDate != nil {
                    self.lastFailedLanProbeDate = nil
                }
                self.lastProbeDate = Date()
                if NetworkTransport.isLanOnlyHost(lan) {
                    self.addVerifiedLanEndpointKey(cleanLan)
                }
                self.updateGatewayPlatformIfChanged(status.platform, in: settings)
                if settings.isPaired && !E2EECrypto.shared.isReady {
                    Task {
                        await E2EECrypto.shared.silentUpgradeIfNeeded(reachableBaseURL: lan, expectedEpoch: startEpoch)
                    }
                }
                let customURL = settings.customServerURL?.trimmingCharacters(in: .whitespacesAndNewlines)
                let customIsPrivateDirect = customURL.map { !$0.isEmpty && NetworkTransport.isLocalOrPrivateHost($0) } ?? false
                let activeStatus = self.endpointStatus(for: settings.activeServerURL)
                if ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                    activeKey: settings.activeServerURL,
                    customKey: customURL,
                    customIsPrivateDirect: customIsPrivateDirect,
                    activeReachableLatencyMs: (activeStatus?.isReachable == true) ? activeStatus?.latencyMs : nil,
                    lanLatencyMs: status.latencyMs
                ) {
                    return false
                }
                let changed = Self.normalizedEndpointKey(settings.activeServerURL) != cleanLan
                if settings.activeServerURL != lan {
                    settings.activeServerURL = lan
                }
                return changed
            } else {
                self.lastFailedLanProbeDate = Date()
                self.removeVerifiedLanEndpointKey(cleanLan)
                return false
            }
        }
        inFlightLanProbeTask = task
        let switched = await task.value
        if inFlightLanProbeTask == task {
            inFlightLanProbeTask = nil
        }
        return switched
    }
    
    /// Concurrently probes candidate endpoints (single-flight) and switches activeServerURL to the optimal one.
    /// 3-state routing:
    /// - Direct Wi-Fi: optimistic LAN/private-direct probing (latency-elected across dual direct peers) -> Public Custom -> Primary Cloud.
    /// - Cellular + VPN: probe-verified LAN/Subnet-Router (2.5s timeout + 60s failure cooldown; never blocks UI) & private Custom (Tailscale) elected by latency -> Public Custom -> Primary Cloud.
    /// - Plain Cellular (no VPN): skips RFC1918 LAN-only hosts, but still allows Tailscale/public endpoints in any slot.
    @discardableResult
    public func probeEndpoints(forceLanProbe: Bool = false, ignoreRememberedPreference: Bool = false) async -> String? {
        let settings = AppSettings.shared
        if settings.isDemoMode {
            return DemoGateway.baseURL.absoluteString
        }
        if forceLanProbe || ignoreRememberedPreference {
            lastFailedLanProbeDate = nil
            inFlightProbeTask?.cancel()
            inFlightProbeTask = nil
        } else if let existing = inFlightProbeTask {
            return await existing.value
        }
        let task = Task<String?, Never> { @MainActor [weak self] in
            guard let self else { return AppSettings.shared.activeServerURL }
            return await self.performProbeEndpoints(
                forceLanProbe: forceLanProbe,
                ignoreRememberedPreference: ignoreRememberedPreference
            )
        }
        inFlightProbeTask = task
        let result = await task.value
        if inFlightProbeTask == task {
            inFlightProbeTask = nil
        }
        return result
    }

    private enum ProbeTaskOutput: Sendable {
        case status(EndpointHealthStatus)
        case graceTimeout
    }

    private func performProbeEndpoints(forceLanProbe: Bool, ignoreRememberedPreference: Bool) async -> String? {
        let startEpoch = GatewayRuntimeState.shared.epoch
        let expectedGwId = GatewayRuntimeState.shared.activeGatewayId
        let settings = AppSettings.shared

        // Refresh VPN tunnel state off MainActor before building candidate set so newly toggled
        // Tailscale/WireGuard tunnels are recognized immediately without blocking Thread 0.
        _ = await refreshVpnStateIfChangedOffMain()

        if ignoreRememberedPreference {
            invalidatePreferredEndpointForCurrentNetwork(gatewayId: expectedGwId)
        }

        let isDirectWifiNow = self.isDirectWifi
        let isVpnCellularNow = !isDirectWifiNow && self.isVpnActive
        let lanInVpnCooldown: Bool = {
            guard isVpnCellularNow, !forceLanProbe, let lastFail = lastFailedLanProbeDate else {
                return false
            }
            return Date().timeIntervalSince(lastFail) < Self.vpnLanFailureCooldown
        }()
        let canProbeLanOnlyHost = isDirectWifiNow || (isVpnCellularNow && !lanInVpnCooldown) || forceLanProbe
        
        var endpointsToTest: [String] = []
        var seenEndpointKeys = Set<String>()
        func appendCandidateIfAllowed(_ raw: String?) {
            guard let ep = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !ep.isEmpty,
                  let key = Self.normalizedEndpointKey(ep) else {
                return
            }
            let isLanOnly = NetworkTransport.isLanOnlyHost(ep)
            if isLanOnly && !canProbeLanOnlyHost {
                return
            }
            if seenEndpointKeys.insert(key).inserted {
                endpointsToTest.append(ep)
            }
        }
        
        var lan = settings.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines)
        appendCandidateIfAllowed(lan)
        var cleanLan: String? = {
            guard let lan, !lan.isEmpty, let key = Self.normalizedEndpointKey(lan) else { return nil }
            return seenEndpointKeys.contains(key) ? key : nil
        }()
        
        let custom = settings.customServerURL?.trimmingCharacters(in: .whitespacesAndNewlines)
        appendCandidateIfAllowed(custom)
        let cleanCustom: String? = {
            guard let custom, !custom.isEmpty, let key = Self.normalizedEndpointKey(custom) else { return nil }
            return seenEndpointKeys.contains(key) ? key : nil
        }()
        let customIsPrivateDirect = custom.map { !$0.isEmpty && NetworkTransport.isLocalOrPrivateHost($0) } ?? false
        
        let cloud = settings.primaryCloudURL?.trimmingCharacters(in: .whitespacesAndNewlines)
        appendCandidateIfAllowed(cloud)

        if endpointsToTest.isEmpty, !settings.rawServerURL.isEmpty {
            appendCandidateIfAllowed(settings.rawServerURL)
        }
        
        guard !endpointsToTest.isEmpty else { return nil }
        
        activeProbeGeneration &+= 1
        let probeGen = activeProbeGeneration
        isProbing = true
        defer {
            if activeProbeGeneration == probeGen {
                consecutiveTransportFailureOrigin = nil
                consecutiveTransportFailureCount = 0
                lastTransportFailureDate = nil
                lastFailureFailoverDate = nil
                isProbing = false
                lastProbeDate = Date()
            }
        }
        
        let lanTimeoutOverride: TimeInterval? = !isDirectWifiNow ? Self.vpnLanProbeTimeout : nil
        let directPeerKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey: cleanLan,
            customKey: (cleanCustom != cleanLan) ? cleanCustom : nil,
            customIsPrivateDirect: customIsPrivateDirect
        )
        let peerGraceTimeout: TimeInterval = forceLanProbe
            ? ConnectionRoutePolicy.dualDirectManualGraceTimeout
            : ConnectionRoutePolicy.dualDirectPeerGraceTimeout

        var results: [EndpointHealthStatus] = []
        var completedKeys = Set<String>()
        var reachableKeys = Set<String>()
        var hasStartedGraceTimer = false

        await withTaskGroup(of: ProbeTaskOutput.self) { group in
            for ep in endpointsToTest {
                let isLanEp = NetworkTransport.isLanOnlyHost(ep)
                let epTimeout: TimeInterval? = isLanEp ? lanTimeoutOverride : nil
                group.addTask {
                    let status = await Self.testSingleEndpoint(urlString: ep, timeout: epTimeout, expectedGatewayId: expectedGwId)
                    return .status(status)
                }
            }
            
            for await output in group {
                switch output {
                case .graceTimeout:
                    group.cancelAll()
                    return
                case .status(let status):
                    results.append(status)
                    if let key = Self.normalizedEndpointKey(status.urlString) {
                        completedKeys.insert(key)
                        if status.isReachable {
                            reachableKeys.insert(key)
                        }
                    }
                    let action = ConnectionRoutePolicy.probeLoopAction(
                        directPeerKeys: directPeerKeys,
                        completedKeys: completedKeys,
                        reachableKeys: reachableKeys,
                        hasStartedGraceTimer: hasStartedGraceTimer
                    )
                    switch action {
                    case .stopAndElect:
                        group.cancelAll()
                        return
                    case .startDirectPeerGraceTimer:
                        hasStartedGraceTimer = true
                        let graceNanos = UInt64(max(0.05, peerGraceTimeout) * 1_000_000_000)
                        group.addTask {
                            try? await Task.sleep(nanoseconds: graceNanos)
                            return .graceTimeout
                        }
                    case .continueWaiting:
                        break
                    }
                }
            }
        }
        
        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
            return settings.activeServerURL
        }
        for res in results {
            endpointStatuses[res.urlString] = res
        }
        // Clear stale statuses for endpoints cancelled early by direct-tier short-circuit / grace timer.
        for ep in endpointsToTest {
            if let key = Self.normalizedEndpointKey(ep), !completedKeys.contains(key) {
                let staleKeys = endpointStatuses.keys.filter { Self.normalizedEndpointKey($0) == key }
                for staleKey in staleKeys {
                    endpointStatuses.removeValue(forKey: staleKey)
                }
            }
        }

        let lanOnlyResults = results.filter { NetworkTransport.isLanOnlyHost($0.urlString) }
        if !lanOnlyResults.isEmpty {
            let verifiedKeys = Set(
                lanOnlyResults
                    .filter(\.isReachable)
                    .compactMap { Self.normalizedEndpointKey($0.urlString) }
            )
            if !verifiedKeys.isEmpty {
                if lastFailedLanProbeDate != nil {
                    lastFailedLanProbeDate = nil
                }
                let fastestVerified = lanOnlyResults
                    .filter(\.isReachable)
                    .min(by: { $0.latencyMs < $1.latencyMs })
                    .flatMap { Self.normalizedEndpointKey($0.urlString) }
                setVerifiedLanEndpointKeys(verifiedKeys, primary: fastestVerified)
            } else {
                lastFailedLanProbeDate = Date()
                clearVerifiedLanEndpointState()
            }
        }
        
        var reachable = results.filter { $0.isReachable }
        
        // Update gateway platform from reachable endpoints
        if let plat = reachable.first(where: { $0.platform != nil && !$0.platform!.isEmpty })?.platform {
            updateGatewayPlatformIfChanged(plat, in: settings)
        }

        // Silent legacy-to-E2EE key negotiation for pre-1.2.5 paired devices (zero user interaction)
        if settings.isPaired && !E2EECrypto.shared.isReady, let reachableBase = reachable.first?.urlString {
            Task {
                await E2EECrypto.shared.silentUpgradeIfNeeded(reachableBaseURL: reachableBase, expectedEpoch: startEpoch)
            }
        }

        // Stateless multi-VPS pool auto-discovery: if all known endpoints are unreachable (e.g. gateway failed over,
        // retired a legacy Cloudflare tunnel, or migrated to a newly added VPS in RELAY_POOL), probe /api/relay/pool
        // and re-lock automatically.
        let seedCloudURL = [settings.primaryCloudURL, settings.activeServerURL, settings.relayServerURL, settings.rawServerURL]
            .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first(where: { !$0.isEmpty && !NetworkTransport.isLocalOrPrivateHost($0) })
        if reachable.isEmpty && settings.isPaired && E2EECrypto.shared.isReady,
           let currentCloud = seedCloudURL {
            if let migratedURL = await RelayPoolResolver.shared.resolveReachableCloudURL(
                currentCloudURL: currentCloud,
                expectedEpoch: startEpoch,
                expectedGatewayId: expectedGwId
            ) {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                    return settings.activeServerURL
                }
                settings.primaryCloudURL = migratedURL
                settings.syncWidgetConfiguration(reloadWidget: false)
                settings.activeServerURL = migratedURL
                return migratedURL
            }
        }
        
        // Self-heal: Discover missing primaryCloudURL or stale/mismatched lanServerURL from /api/v1/auth/endpoints
        // on any reachable authenticated gateway (works even when connected over E2EE cloud relay).
        // Respects `settings.lanServerURLPinned` and Tailscale hosts so manual Subnet Router / Tailscale LAN entries
        // are never silently overwritten.
        let mismatchErr = String(localized: "网关身份不匹配")
        let lanProbeResult = cleanLan.flatMap { targetKey in
            results.first(where: { Self.normalizedEndpointKey($0.urlString) == targetKey })
        }
        let lanProbeCompletedAndFailed = (lanProbeResult != nil && lanProbeResult?.isReachable == false)
        let lanIdentityMismatch = (lanProbeResult?.errorMessage == mismatchErr)
        let isTailscaleLan = lan.map { NetworkTransport.isTailscaleHost($0) } ?? false
        let healCooldownElapsed: Bool = {
            guard let last = lastLanEndpointHealAttemptDate else { return true }
            return Date().timeIntervalSince(last) >= 60.0
        }()
        let needsCloudHeal = (settings.primaryCloudURL == nil)
        let needsLanHeal = ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
            isPaired: settings.isPaired,
            canProbeLanOnlyHost: canProbeLanOnlyHost,
            lanURL: lan,
            isLanUserPinned: settings.lanServerURLPinned,
            isLanTailscale: isTailscaleLan,
            lanProbeCompletedAndFailed: lanProbeCompletedAndFailed,
            lanIdentityMismatch: lanIdentityMismatch,
            forceLanProbe: forceLanProbe,
            healCooldownElapsed: healCooldownElapsed
        )

        if (needsCloudHeal || needsLanHeal) && !reachable.isEmpty {
            if needsLanHeal {
                lastLanEndpointHealAttemptDate = Date()
            }
            var discoveredLanURL: String? = nil
            for ep in reachable {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                    return settings.activeServerURL
                }
                let cleanBase = ep.urlString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                if let probeURL = URL(string: "\(cleanBase)/api/v1/auth/endpoints") {
                    var req = URLRequest(url: probeURL)
                    req.timeoutInterval = 3.0
                    if let token = settings.deviceToken?.trimmingCharacters(in: .whitespacesAndNewlines), !token.isEmpty {
                        req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
                    }
                    if let (data, resp) = try? await NetworkTransport.shared.send(request: req),
                       GatewayRuntimeState.shared.epoch == startEpoch,
                       let http = resp as? HTTPURLResponse, http.statusCode == 200,
                       let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                       let eps = json["endpoints"] as? [[String: Any]] {
                        for item in eps {
                            guard let type = item["type"] as? String,
                                  let rawUrl = item["url"] as? String else { continue }
                            let epUrl = rawUrl.trimmingCharacters(in: .whitespacesAndNewlines)
                                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                            let lowerType = type.lowercased()
                            if settings.primaryCloudURL == nil && (lowerType == "cloudflare" || lowerType == "relay") {
                                if NetworkTransport.isValidAdvertisedCloudURL(epUrl),
                                   !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: epUrl)) {
                                    settings.primaryCloudURL = epUrl
                                    settings.syncWidgetConfiguration(reloadWidget: false)
                                }
                            } else if needsLanHeal && lowerType == "lan" && discoveredLanURL == nil {
                                if NetworkTransport.isValidAdvertisedLanURL(epUrl),
                                   !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: epUrl)) {
                                    discoveredLanURL = epUrl
                                }
                            }
                        }
                    }
                    if (!needsCloudHeal || settings.primaryCloudURL != nil) && (!needsLanHeal || discoveredLanURL != nil) {
                        break
                    }
                }
            }

            if let healedLan = discoveredLanURL,
               let healedKey = Self.normalizedEndpointKey(healedLan),
               healedKey != cleanLan,
               !Task.isCancelled,
               GatewayRuntimeState.shared.epoch == startEpoch,
               settings.applyAdvertisedLanURL(healedLan, syncWidget: true) {
                let staleLan = lan
                let healedStatus = await Self.testSingleEndpoint(
                    urlString: healedLan,
                    timeout: lanTimeoutOverride,
                    expectedGatewayId: expectedGwId
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                    return settings.activeServerURL
                }
                if let staleLan, Self.normalizedEndpointKey(staleLan) != healedKey {
                    endpointStatuses.removeValue(forKey: staleLan)
                }
                endpointStatuses[healedStatus.urlString] = healedStatus
                lan = healedLan
                cleanLan = healedKey
                if healedStatus.isReachable {
                    reachable.append(healedStatus)
                    if lastFailedLanProbeDate != nil {
                        lastFailedLanProbeDate = nil
                    }
                    if NetworkTransport.isLanOnlyHost(healedLan) {
                        addVerifiedLanEndpointKey(healedKey)
                    }
                    DiagnosticLogStore.shared.record(
                        tag: "Route",
                        message: "Self-healed LAN endpoint -> \(NetworkTransport.extractHost(from: healedLan))"
                    )
                } else {
                    if !reachable.contains(where: { NetworkTransport.isLanOnlyHost($0.urlString) }) {
                        lastFailedLanProbeDate = Date()
                        clearVerifiedLanEndpointState()
                    }
                }
            }
        }
        
        // Build typed reachable route candidates for deterministic tiered election.
        var routeCandidates: [RouteProbeCandidate] = []
        var appendedCandidateKeys = Set<String>()

        if let lan = lan, !lan.isEmpty, let cleanLan,
           let lanStatus = reachable.first(where: { Self.normalizedEndpointKey($0.urlString) == cleanLan }),
           appendedCandidateKeys.insert(cleanLan).inserted {
            routeCandidates.append(
                RouteProbeCandidate(
                    slot: .lan,
                    urlString: lan,
                    normalizedKey: cleanLan,
                    latencyMs: lanStatus.latencyMs,
                    isPrivateDirect: NetworkTransport.isLocalOrPrivateHost(lan)
                )
            )
        }

        if let custom = custom, !custom.isEmpty,
           let customKey = Self.normalizedEndpointKey(custom),
           let customStatus = reachable.first(where: { Self.normalizedEndpointKey($0.urlString) == customKey }),
           appendedCandidateKeys.insert(customKey).inserted {
            routeCandidates.append(
                RouteProbeCandidate(
                    slot: .custom,
                    urlString: customStatus.urlString,
                    normalizedKey: customKey,
                    latencyMs: customStatus.latencyMs,
                    isPrivateDirect: NetworkTransport.isLocalOrPrivateHost(custom)
                )
            )
        }

        let allowedCloudURL: String? = {
            guard let cloud = settings.primaryCloudURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !cloud.isEmpty else {
                return nil
            }
            let isLan = NetworkTransport.isLanOnlyHost(cloud)
            return (!isLan || canProbeLanOnlyHost) ? cloud : nil
        }()
        if let cloudURL = allowedCloudURL,
           let cleanCloud = Self.normalizedEndpointKey(cloudURL),
           let cloudStatus = reachable.first(where: { Self.normalizedEndpointKey($0.urlString) == cleanCloud }),
           appendedCandidateKeys.insert(cleanCloud).inserted {
            routeCandidates.append(
                RouteProbeCandidate(
                    slot: .cloud,
                    urlString: cloudStatus.urlString,
                    normalizedKey: cleanCloud,
                    latencyMs: cloudStatus.latencyMs,
                    isPrivateDirect: false
                )
            )
        }

        let rememberedKey = ignoreRememberedPreference
            ? nil
            : Self.normalizedEndpointKey(preferredEndpointForCurrentNetwork(gatewayId: expectedGwId))
        let decision = ConnectionRoutePolicy.electBestRoute(
            candidates: routeCandidates,
            rememberedKey: rememberedKey,
            fallbackCloudURL: allowedCloudURL
        )
        if lastElectionReasons != decision.nonSelectionReasons {
            lastElectionReasons = decision.nonSelectionReasons
        }
        let selected = decision.selectedURL
        
        if let best = selected {
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                return settings.activeServerURL
            }
            if reachable.contains(where: { Self.normalizedEndpointKey($0.urlString) == Self.normalizedEndpointKey(best) }) {
                rememberPreferredEndpoint(best, gatewayId: expectedGwId)
            }
            let prev = settings.activeServerURL
            if prev != best {
                settings.activeServerURL = best
            }
            if Self.normalizedEndpointKey(prev) != Self.normalizedEndpointKey(best) {
                await AcceleratedConnectionPool.shared.evictAll()
                let standbyNotes = routeCandidates
                    .compactMap { cand -> String? in
                        guard let reason = decision.nonSelectionReasons[cand.normalizedKey] else { return nil }
                        let ms = max(1, Int(cand.latencyMs.rounded()))
                        return "\(NetworkTransport.extractHost(from: cand.urlString))(\(ms)ms:\(reason.rawValue))"
                    }
                    .joined(separator: ",")
                let standbySuffix = standbyNotes.isEmpty ? "" : " standby=[\(standbyNotes)]"
                DiagnosticLogStore.shared.record(
                    tag: "Route",
                    message: "Elected endpoint: \(NetworkTransport.extractHost(from: best)) [\(currentNetworkBucketKey)] (reachable=\(reachable.count)/\(endpointsToTest.count))\(standbySuffix)"
                )
            }
            return best
        }

        if reachable.isEmpty {
            DiagnosticLogStore.shared.record(tag: "Route", message: "Endpoint probe found 0/\(endpointsToTest.count) reachable", level: "WARN")
        }
        return settings.activeServerURL
    }
    
    /// Tests a single endpoint's reachability and latency.
    /// LAN-only endpoints default to a tight 1.2s timeout so off-home Wi-Fi fails fast;
    /// public/Tailscale endpoints keep a 5.0s timeout to allow cellular TLS handshakes.
    /// When `expectedGatewayId` is provided, rejects endpoints advertising a different gateway identity.
    public static func testSingleEndpoint(
        urlString: String,
        timeout: TimeInterval? = nil,
        expectedGatewayId: String? = nil,
        excludingProfileId: String? = nil
    ) async -> EndpointHealthStatus {
        guard let baseURL = AppSettings.normalize(raw: urlString) else {
            return EndpointHealthStatus(
                id: urlString,
                urlString: urlString,
                isReachable: false,
                latencyMs: 0,
                errorMessage: String(localized: "无效地址")
            )
        }
        
        var cleanBase = baseURL.absoluteString
        if cleanBase.hasSuffix("/") {
            cleanBase.removeLast()
        }
        guard let probeURL = URL(string: "\(cleanBase)/healthz") else {
            return EndpointHealthStatus(
                id: urlString,
                urlString: urlString,
                isReachable: false,
                latencyMs: 0,
                errorMessage: String(localized: "无效探测地址")
            )
        }
        
        let effectiveTimeout = timeout ?? (NetworkTransport.isLanOnlyHost(urlString) ? lanProbeTimeout : publicProbeTimeout)
        var request = URLRequest(url: probeURL)
        request.httpMethod = "GET"
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.timeoutInterval = effectiveTimeout
        
        let start = CFAbsoluteTimeGetCurrent()
        do {
            let (data, response) = try await NetworkTransport.shared.send(request: request)
            let elapsedMs = (CFAbsoluteTimeGetCurrent() - start) * 1000.0
            
            guard let httpResponse = response as? HTTPURLResponse else {
                return EndpointHealthStatus(
                    id: urlString,
                    urlString: urlString,
                    isReachable: false,
                    latencyMs: elapsedMs,
                    errorMessage: String(localized: "无效网络响应")
                )
            }
            
            // /healthz returns 200 when the gateway process is up.
            if httpResponse.statusCode == 200 {
                var platform: String? = nil
                var gatewayId: String? = nil
                if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                    platform = (json["platform"] as? String) ?? (json["os"] as? String)
                    let explicitGwId = (json["gateway_id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
                    if let explicitGwId, !explicitGwId.isEmpty {
                        gatewayId = explicitGwId
                    } else if let pub = json["e2ee_pub"] as? String {
                        gatewayId = GatewayProfileStore.deriveGatewayId(fromE2EEPubKeyB64: pub)
                    }
                }
                let expected = expectedGatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
                let hasExpected = (expected != nil && !expected!.isEmpty)
                let mismatchWithExpected = hasExpected
                    && (gatewayId != nil && !gatewayId!.isEmpty)
                    && gatewayId != expected
                let ownedByOther = !hasExpected
                    && (gatewayId != nil && !gatewayId!.isEmpty)
                    && GatewayRuntimeState.shared.isGatewayIdOwnedByOtherProfile(gatewayId, excludingProfileId: excludingProfileId)
                if mismatchWithExpected || ownedByOther {
                    return EndpointHealthStatus(
                        id: urlString,
                        urlString: urlString,
                        isReachable: false,
                        latencyMs: elapsedMs,
                        errorMessage: String(localized: "网关身份不匹配"),
                        platform: platform,
                        gatewayId: gatewayId
                    )
                }
                return EndpointHealthStatus(
                    id: urlString,
                    urlString: urlString,
                    isReachable: true,
                    latencyMs: elapsedMs,
                    errorMessage: nil,
                    platform: platform,
                    gatewayId: gatewayId
                )
            } else {
                let errMsg = CloudflareAccessAuth.isCloudflareAccessRejection(response: httpResponse, data: data)
                    ? String(localized: "Cloudflare Access 鉴权失败")
                    : "HTTP \(httpResponse.statusCode)"
                return EndpointHealthStatus(
                    id: urlString,
                    urlString: urlString,
                    isReachable: false,
                    latencyMs: elapsedMs,
                    errorMessage: errMsg
                )
            }
        } catch {
            let elapsedMs = (CFAbsoluteTimeGetCurrent() - start) * 1000.0
            return EndpointHealthStatus(
                id: urlString,
                urlString: urlString,
                isReachable: false,
                latencyMs: elapsedMs,
                errorMessage: error.localizedDescription
            )
        }
    }
}
