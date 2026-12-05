import Foundation
import UIKit

public struct GatewayDiagnosticLogsPayload: Decodable, Sendable {
    public let gatewayVersion: String?
    public let os: String?
    public let arch: String?
    public let uptimeSec: Int64?
    public let upstreamConnected: Bool?
    public let upstreamReason: String?
    public let totalBuffered: Int?
    public let lines: [String]?

    enum CodingKeys: String, CodingKey {
        case gatewayVersion = "gateway_version"
        case os
        case arch
        case uptimeSec = "uptime_sec"
        case upstreamConnected = "upstream_connected"
        case upstreamReason = "upstream_reason"
        case totalBuffered = "total_buffered"
        case lines
    }
}

public struct FieldLogCopyResult: Sendable {
    public let report: String
    public let hasCrashReport: Bool
    public let hasGatewayLogs: Bool
}

private var mgyPreviousUncaughtExceptionHandler: (@convention(c) (NSException) -> Void)?

private func mgyUncaughtExceptionTrampoline(_ exception: NSException) {
    DiagnosticLogStore.shared.persistExceptionCrashSync(exception)
    mgyPreviousUncaughtExceptionHandler?(exception)
}

/// Process-wide lightweight diagnostic log ring buffer + uncaught ObjC exception recorder.
/// Feeds both long-press Settings one-tap field log copy and the Network Diagnostics report.
public final class DiagnosticLogStore: @unchecked Sendable {
    public static let shared = DiagnosticLogStore()

    private let maxRingEntries = 200
    private let crashFileName = "mgy_last_crashes.txt"
    private let maxCrashFileBytes = 24 * 1024
    private let maxSingleCrashBytes = 12 * 1024
    private let crashSeparator = "\n--- CRASH ENTRY ---\n"

    private let lock = NSLock()
    private var ring: [String] = []
    private var currentScreen: String = "Launch"
    private var crashHandlerInstalled = false

    private static let timeFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "HH:mm:ss.SSS"
        return df
    }()

    private static let isoFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let pairURIRegex = try? NSRegularExpression(
        pattern: "(?i)\\b(?:agy|multigravity)://pair\\?[^\\s\"']+"
    )
    private static let authHeaderRegex = try? NSRegularExpression(
        pattern: "(?i)(authorization\\s*[:=]\\s*(?:bearer|basic)\\s+|bearer\\s+)([A-Za-z0-9._\\-+/=]{8,})"
    )
    private static let cookieHeaderRegex = try? NSRegularExpression(
        pattern: "(?i)([\"']?\\b(?:set-cookie|cookie)\\b[\"']?\\s*[:=]\\s*[\"']?)([^\\r\\n\"'\\}]+)"
    )
    private static let urlUserinfoRegex = try? NSRegularExpression(
        pattern: "(?i)([a-z][a-z0-9+.\\-]*://)([^\\s/@:]+:[^\\s/@]+)@"
    )
    private static let querySecretRegex = try? NSRegularExpression(
        pattern: "(?i)([?&](?:token|auth_token|access_token|refresh_token|device_token|relay_token|session_token|code|pk|secret|key|api_key|apikey|auth|csrf|sig|signature|x-amz-signature|x-amz-credential|x-amz-security-token)=)([^&\\s\"']+)"
    )
    private static let sensitiveKVRegex = try? NSRegularExpression(
        pattern: "(?i)([\"']?\\b(?:[a-z0-9_\\-]*_(?:token|secret|key)|token|csrf|secret|password|passwd|apikey|jwt|sig|signature|x-auth-token|x-admin-token|x-codeium-csrf-token|x-amz-signature|pk|pair_code|pairing_code)\\b[\"']?\\s*[:=]\\s*[\"']?)([^\\s\"&,;'\\]\\}]+)"
    )
    private static let cliTokenFlagRegex = try? NSRegularExpression(
        pattern: "(?i)(--[a-z0-9_\\-]*(?:token|secret|key|password|passwd|auth|csrf)[a-z0-9_\\-]*(?:\\s*=\\s*|\\s+)[\"']?)([^\\s\"'&;]+)"
    )
    private static let standaloneTokenRegex = try? NSRegularExpression(
        pattern: "(?<![A-Za-z0-9_])(?:mgyr1\\.[A-Za-z0-9._\\-+/=]{8,}|tok_[A-Za-z0-9._\\-]{8,}|ya29\\.[A-Za-z0-9._\\-]{8,}|1//[A-Za-z0-9._\\-]{12,}|eyJ[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,}|(?:sk|rk|pk)-[A-Za-z0-9_\\-]{16,}|(?:sk|rk|pk)_[A-Za-z0-9_\\-]{16,}|AIza[0-9A-Za-z_\\-]{20,}|gh[pousr]_[A-Za-z0-9]{16,})"
    )
    private static let emailMaskRegex = try? NSRegularExpression(
        pattern: "(?<![A-Za-z0-9._%+\\-/])([A-Za-z0-9])[A-Za-z0-9._%+\\-]*(@(?!2x\\.|3x\\.)[A-Za-z0-9.\\-]+\\.[A-Za-z]{2,})\\b"
    )

    private init() {}

    public func installCrashHandler() {
        lock.lock()
        let already = crashHandlerInstalled
        crashHandlerInstalled = true
        lock.unlock()
        guard !already else { return }

        mgyPreviousUncaughtExceptionHandler = NSGetUncaughtExceptionHandler()
        NSSetUncaughtExceptionHandler(mgyUncaughtExceptionTrampoline)
        record(tag: "Lifecycle", message: "Diagnostic store initialized (app=\(Self.appVersionString()))")
    }

    public func setCurrentScreen(_ name: String) {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let target = clean.isEmpty ? "Unknown" : clean
        lock.lock()
        let changed = (currentScreen != target)
        currentScreen = target
        lock.unlock()
        if changed {
            record(tag: "Nav", message: "screen=\(target)")
        }
    }

    public func record(tag: String, message: String, level: String = "INFO") {
        let safeMsg = Self.sanitize(message)
            .replacingOccurrences(of: "\n", with: " ")
            .prefix(400)
        lock.lock()
        let ts = Self.timeFormatter.string(from: Date())
        let line = "\(ts) [\(level)][\(tag)] \(safeMsg)"
        if ring.count >= maxRingEntries {
            ring.removeFirst(ring.count - maxRingEntries + 1)
        }
        ring.append(line)
        lock.unlock()
    }

    public func recordError(tag: String, message: String, error: Error? = nil) {
        if let error {
            record(tag: tag, message: "\(message) | \(error.localizedDescription)", level: "ERROR")
        } else {
            record(tag: tag, message: message, level: "ERROR")
        }
    }

    public func recentEntries(limit: Int = 100) -> [String] {
        lock.lock()
        defer { lock.unlock() }
        guard !ring.isEmpty else { return [] }
        if ring.count <= limit {
            return ring
        }
        return Array(ring.suffix(limit))
    }

    public static func sanitize(_ raw: String) -> String {
        var s = raw
        if let rx = pairURIRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "<redacted-pair-uri>")
        }
        if let rx = authHeaderRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = cookieHeaderRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = urlUserinfoRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>@")
        }
        if let rx = querySecretRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = sensitiveKVRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = cliTokenFlagRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = standaloneTokenRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "<redacted>")
        }
        if let rx = emailMaskRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1***$2")
        }
        return s
    }

    private func formatISOTimestamp(_ date: Date) -> String {
        lock.lock()
        defer { lock.unlock() }
        return Self.isoFormatter.string(from: date)
    }

    private func crashFileURL() -> URL? {
        guard let dir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            return nil
        }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.appendingPathComponent(crashFileName)
    }

    fileprivate func persistExceptionCrashSync(_ exception: NSException) {
        guard let url = crashFileURL() else { return }
        let screen: String
        let tail: [String]
        let ts: String
        if lock.try() {
            screen = currentScreen
            tail = Array(ring.suffix(15))
            ts = Self.isoFormatter.string(from: Date())
            lock.unlock()
        } else {
            screen = "Unknown"
            tail = []
            ts = ISO8601DateFormatter().string(from: Date())
        }

        let reason = Self.sanitize(exception.reason ?? "")
        let symbols = Self.sanitize(exception.callStackSymbols.joined(separator: "\n"))
        var entryLines = [
            "time=\(ts)",
            "app=\(Self.appVersionString()) | device=\(Self.hardwareModel()) | screen=\(screen)",
            "exception=\(exception.name.rawValue): \(reason)",
            String(symbols.prefix(maxSingleCrashBytes))
        ]
        if !tail.isEmpty {
            entryLines.append("-- pre-crash breadcrumbs --")
            entryLines.append(contentsOf: tail)
        }
        let entry = entryLines.joined(separator: "\n")

        var existing: [String] = []
        if let prev = try? String(contentsOf: url, encoding: .utf8) {
            existing = prev
                .components(separatedBy: crashSeparator)
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
        }
        let combined = (Array(existing.suffix(1)) + [entry]).joined(separator: crashSeparator)
        let bounded = combined.count > maxCrashFileBytes ? String(combined.suffix(maxCrashFileBytes)) : combined
        try? bounded.write(to: url, atomically: true, encoding: .utf8)
    }

    public func readSavedCrashes() -> String? {
        guard let url = crashFileURL(),
              let text = try? String(contentsOf: url, encoding: .utf8) else {
            return nil
        }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    @MainActor
    public func fetchGatewayDiagnosticLogs(lines: Int = 120) async -> (payload: GatewayDiagnosticLogsPayload?, error: String?) {
        guard let baseURL = AppSettings.shared.serverURL else {
            return (nil, "unpaired")
        }
        let clamped = max(1, min(300, lines))
        var components = URLComponents(url: baseURL.appendingPathComponent("gateway/diagnostics/logs"), resolvingAgainstBaseURL: false)
        components?.queryItems = [URLQueryItem(name: "lines", value: String(clamped))]
        guard let endpoint = components?.url else {
            return (nil, "invalid url")
        }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 3.0
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: request)
            guard let http = resp as? HTTPURLResponse else {
                return (nil, "invalid response")
            }
            guard http.statusCode == 200 else {
                let hint = http.statusCode == 404 ? "HTTP 404 (upgrade mgy gateway)" : "HTTP \(http.statusCode)"
                return (nil, hint)
            }
            let decoded = try JSONDecoder().decode(GatewayDiagnosticLogsPayload.self, from: data)
            return (decoded, nil)
        } catch {
            return (nil, error.localizedDescription)
        }
    }

    private func snapshotCurrentScreen() -> String {
        lock.lock()
        defer { lock.unlock() }
        return currentScreen
    }

    @MainActor
    public func buildFieldDiagnosticReport(
        routeSummaryOverride: String? = nil,
        probeHops: [DiagnosticHopResult]? = nil,
        gatewayLines: Int = 120
    ) async -> FieldLogCopyResult {
        let settings = AppSettings.shared
        let transport = NetworkTransport.shared
        let nowStr = formatISOTimestamp(Date())
        let osStr = "\(UIDevice.current.systemName) \(UIDevice.current.systemVersion)"
        let deviceStr = Self.hardwareModel()
        let appStr = Self.appVersionString()
        let screen = snapshotCurrentScreen()

        let netType: String
        if transport.isWifi {
            netType = transport.isVpnActive ? "Wi-Fi (VPN)" : "Wi-Fi"
        } else if transport.isCellular {
            netType = transport.isVpnActive ? "Cellular (VPN)" : "Cellular"
        } else if transport.isVpnActive {
            netType = "VPN"
        } else {
            netType = "Unknown"
        }

        let rawRouteSummary: String
        if let override = routeSummaryOverride, !override.isEmpty {
            rawRouteSummary = override
        } else if let activeURL = settings.serverURL {
            let desc = AppSettings.classifyRoute(
                url: activeURL,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
            rawRouteSummary = "\(desc.shortLabel) (\(desc.hostDisplay)) · \(desc.securityLabel)"
        } else {
            rawRouteSummary = settings.isDemoMode ? "Demo Mode" : "unpaired"
        }
        let routeSummary = Self.sanitize(rawRouteSummary)

        let crashText = readSavedCrashes().map { Self.sanitize($0) }
        let gwRes = settings.isDemoMode
            ? (payload: nil as GatewayDiagnosticLogsPayload?, error: "demo mode" as String?)
            : await fetchGatewayDiagnosticLogs(lines: gatewayLines)
        let safeGwError = gwRes.error.map { Self.sanitize($0) }
        let clientLogs = recentEntries(limit: 100)

        var out: [String] = [
            "=== Multigravity Field Diagnostic Logs ===",
            "Time: \(nowStr)",
            "Platform: \(osStr)",
            "Device: \(deviceStr)",
            "App: \(appStr)",
            "Screen: \(screen)",
            "Network: \(netType) | Route: \(routeSummary)"
        ]

        if let gw = gwRes.payload {
            let ver = gw.gatewayVersion?.isEmpty == false ? gw.gatewayVersion! : "?"
            let osArch = "\(gw.os ?? "?")/\(gw.arch ?? "?")"
            let up = (gw.upstreamConnected == true) ? "connected" : "disconnected"
            let reasonSuffix = (gw.upstreamReason?.isEmpty == false) ? " (\(Self.sanitize(gw.upstreamReason!)))" : ""
            out.append("Gateway: v\(ver) (\(osArch)) | uptime=\(gw.uptimeSec ?? 0)s | upstream=\(up)\(reasonSuffix)")
        } else {
            out.append("Gateway: unavailable (\(safeGwError ?? "unknown"))")
        }

        if let hops = probeHops, !hops.isEmpty {
            out.append("")
            out.append("[4-Hop Link Probe]")
            for hop in hops {
                let lat = hop.latencyMs.map { " (\($0)ms)" } ?? ""
                let statusLabel: String
                switch hop.status {
                case .ok: statusLabel = "OK"
                case .warning: statusLabel = "WARN"
                case .failed: statusLabel = "FAIL"
                case .running: statusLabel = "RUNNING"
                case .pending: statusLabel = "SKIP"
                }
                out.append("- \(hop.title): \(statusLabel)\(lat) — \(Self.sanitize(hop.detail))")
            }
        }

        if let crashText, !crashText.isEmpty {
            out.append("")
            out.append("[Last Crash Reports]")
            out.append(crashText)
        }

        out.append("")
        out.append("[Client Recent Logs (\(clientLogs.count))]")
        if clientLogs.isEmpty {
            out.append("(empty)")
        } else {
            out.append(contentsOf: clientLogs)
        }

        let gwLines = (gwRes.payload?.lines ?? []).map { Self.sanitize($0) }
        let gwTotal = gwRes.payload?.totalBuffered ?? gwLines.count
        out.append("")
        out.append("[Gateway Recent Logs (\(gwLines.count)/\(gwTotal))]")
        if gwRes.payload != nil {
            if gwLines.isEmpty {
                out.append("(empty)")
            } else {
                out.append(contentsOf: gwLines)
            }
        } else {
            out.append("(unavailable: \(safeGwError ?? "unreachable"))")
        }

        return FieldLogCopyResult(
            report: out.joined(separator: "\n"),
            hasCrashReport: crashText != nil,
            hasGatewayLogs: !gwLines.isEmpty
        )
    }

    @MainActor
    public func copyFieldLogsToClipboard(
        routeSummaryOverride: String? = nil,
        probeHops: [DiagnosticHopResult]? = nil,
        gatewayLines: Int = 120
    ) async -> FieldLogCopyResult {
        let result = await buildFieldDiagnosticReport(
            routeSummaryOverride: routeSummaryOverride,
            probeHops: probeHops,
            gatewayLines: gatewayLines
        )
        UIPasteboard.general.string = result.report
        return result
    }

    private static func appVersionString() -> String {
        let ver = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "?"
        let build = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "?"
        return "\(ver) (\(build))"
    }

    private static func hardwareModel() -> String {
        var sysinfo = utsname()
        uname(&sysinfo)
        let data = Data(bytes: &sysinfo.machine, count: Int(_SYS_NAMELEN))
        return String(bytes: data, encoding: .ascii)?.trimmingCharacters(in: .controlCharacters) ?? UIDevice.current.model
    }
}
