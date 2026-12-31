import Foundation
import UIKit
import Darwin
import MetricKit

public struct ClientDiagnosticReportPayload: Codable, Sendable {
    public let id: String
    public let receivedAt: String?
    public let createdAt: String?
    public let platform: String
    public let osVersion: String?
    public let device: String?
    public let appVersion: String?
    public let kind: String
    public let title: String?
    public let screen: String?
    public let mainThread: Bool?
    public let summary: String
    public let recentLogs: [String]?

    enum CodingKeys: String, CodingKey {
        case id
        case receivedAt = "received_at"
        case createdAt = "created_at"
        case platform
        case osVersion = "os_version"
        case device
        case appVersion = "app_version"
        case kind
        case title
        case screen
        case mainThread = "main_thread"
        case summary
        case recentLogs = "recent_logs"
    }
}

public struct GatewayDiagnosticLogsPayload: Decodable, Sendable {
    public let gatewayVersion: String?
    public let os: String?
    public let arch: String?
    public let uptimeSec: Int64?
    public let upstreamConnected: Bool?
    public let upstreamReason: String?
    public let totalBuffered: Int?
    public let lines: [String]?
    public let clientReports: [ClientDiagnosticReportPayload]?

    enum CodingKeys: String, CodingKey {
        case gatewayVersion = "gateway_version"
        case os
        case arch
        case uptimeSec = "uptime_sec"
        case upstreamConnected = "upstream_connected"
        case upstreamReason = "upstream_reason"
        case totalBuffered = "total_buffered"
        case lines
        case clientReports = "client_reports"
    }
}

public struct FieldLogCopyResult: Sendable {
    public let report: String
    public let hasCrashReport: Bool
    public let hasGatewayLogs: Bool
}

public struct FieldLogExportResult: Sendable {
    public let fileURL: URL
    public let report: String
    public let hasCrashReport: Bool
    public let hasGatewayLogs: Bool
    public let hasRemoteClientReports: Bool
}

// MARK: - Async-Signal-Safe POSIX Crash Trampoline

private let mgyCapturedSignals: [Int32] = [SIGABRT, SIGILL, SIGSEGV, SIGBUS, SIGFPE, SIGTRAP]
private let mgySignalBacktraceCapacity: Int32 = 64
private nonisolated(unsafe) var mgySignalCrashPathC: UnsafeMutablePointer<CChar>? = nil
private nonisolated(unsafe) var mgySignalMetaHeaderC: UnsafeMutablePointer<CChar>? = nil
private nonisolated(unsafe) var mgySignalBacktraceBuffer: UnsafeMutablePointer<UnsafeMutableRawPointer?>? = nil
private nonisolated(unsafe) var mgySignalAltStackBase: UnsafeMutableRawPointer? = nil
private nonisolated(unsafe) var mgySignalHandlingActive: Int32 = 0

private func mgyWriteCStr(_ fd: Int32, _ s: UnsafePointer<CChar>) {
    let len = strlen(s)
    if len > 0 {
        _ = Darwin.write(fd, s, len)
    }
}

private func mgySignalNameCStr(_ sig: Int32) -> StaticString {
    switch sig {
    case SIGABRT: return "SIGABRT"
    case SIGILL:  return "SIGILL"
    case SIGSEGV: return "SIGSEGV"
    case SIGBUS:  return "SIGBUS"
    case SIGFPE:  return "SIGFPE"
    case SIGTRAP: return "SIGTRAP"
    default:      return "SIGNAL"
    }
}

private func mgyWriteStatic(_ fd: Int32, _ s: StaticString) {
    s.withUTF8Buffer { buf in
        if let base = buf.baseAddress, !buf.isEmpty {
            _ = Darwin.write(fd, base, buf.count)
        }
    }
}

private func mgyPOSIXSignalHandler(_ sig: Int32) {
    // Re-entrancy guard: if we crash inside the handler, immediately hand back to default.
    if mgySignalHandlingActive != 0 {
        Darwin.signal(sig, SIG_DFL)
        Darwin.raise(sig)
        return
    }
    mgySignalHandlingActive = 1

    if let pathPtr = mgySignalCrashPathC {
        let fd = Darwin.open(pathPtr, O_WRONLY | O_CREAT | O_TRUNC, S_IRUSR | S_IWUSR)
        if fd >= 0 {
            mgyWriteStatic(fd, "signal=")
            mgyWriteStatic(fd, mgySignalNameCStr(sig))
            mgyWriteStatic(fd, "\nmain_thread=")
            if pthread_main_np() != 0 {
                mgyWriteStatic(fd, "true\n")
            } else {
                mgyWriteStatic(fd, "false\n")
            }
            if let metaPtr = mgySignalMetaHeaderC {
                mgyWriteCStr(fd, metaPtr)
            }
            mgyWriteStatic(fd, "-- backtrace --\n")
            if let framesBase = mgySignalBacktraceBuffer {
                let count = backtrace(framesBase, mgySignalBacktraceCapacity)
                if count > 0 {
                    backtrace_symbols_fd(framesBase, count, fd)
                }
            }
            _ = Darwin.close(fd)
        }
    }

    // Restore default disposition and re-raise so Apple's native crash reporter & TestFlight capture the crash.
    Darwin.signal(sig, SIG_DFL)
    Darwin.raise(sig)
}

private nonisolated(unsafe) var mgyPreviousUncaughtExceptionHandler: (@convention(c) (NSException) -> Void)?

private func mgyUncaughtExceptionTrampoline(_ exception: NSException) {
    DiagnosticLogStore.shared.persistExceptionCrashSync(exception)
    mgyPreviousUncaughtExceptionHandler?(exception)
}

// MARK: - MetricKit Subscriber (iOS System-Level Crash / Hang / CPU Diagnostics)

private final class MgyMetricKitSubscriber: NSObject, MXMetricManagerSubscriber {
    func didReceive(_ payloads: [MXMetricPayload]) {
        // Only diagnostic payloads are needed for troubleshooting reports.
    }

    func didReceive(_ payloads: [MXDiagnosticPayload]) {
        DiagnosticLogStore.shared.handleMetricKitDiagnostics(payloads)
    }
}

private struct DiagnosticSessionState: Codable {
    var sessionId: String
    var startedAt: String
    var appVersion: String
    var lastScreen: String
    var cleanExit: Bool
}

// MARK: - DiagnosticLogStore

/// Process-wide diagnostic store:
/// - Disk-persisted rolling logs (current + previous session) for crash/OOM forensics
/// - Async-signal-safe POSIX signal crash handler (SIGABRT/SIGILL/SIGSEGV/SIGBUS/SIGFPE/SIGTRAP)
/// - ObjC uncaught NSException handler
/// - Foreground main-thread hang watchdog
/// - Apple MetricKit crash/hang/CPU diagnostic ingestion
/// - Background auto-upload of pending crash reports to the user's own `mgy` gateway
/// - Structured `.md` diagnostic report export + Files app (`Documents/Diagnostics/latest-diagnostic.md`) fallback
public final class DiagnosticLogStore: @unchecked Sendable {
    public nonisolated static let shared = DiagnosticLogStore()

    private nonisolated let maxRingEntries = 250
    private nonisolated let maxSessionFileBytes = 96 * 1024
    private let maxStoredReports = 10
    private let maxPendingUploads = 10
    private let maxSingleCrashBytes = 16 * 1024
    private let legacyCrashFileName = "mgy_last_crashes.txt"
    private let crashSeparator = "\n--- CRASH ENTRY ---\n"

    private nonisolated let lock = NSLock()
    private nonisolated let ioQueue = DispatchQueue(label: "com.multigravity.diagnostics.io", qos: .utility)

    private nonisolated(unsafe) var ring: [String] = []
    private nonisolated(unsafe) var pendingDiskLines: [String] = []
    private nonisolated(unsafe) var diskFlushScheduled = false
    private var previousSessionTail: [String] = []
    private var savedReports: [ClientDiagnosticReportPayload] = []
    private var pendingUploadReports: [ClientDiagnosticReportPayload] = []
    private var currentScreen: String = "Launch"
    private let currentSessionId: String = String(UUID().uuidString.prefix(8)).lowercased()
    private let currentSessionStartedAt: String = DiagnosticLogStore.isoFormatter.string(from: Date())
    private var crashHandlerInstalled = false
    private var metricSubscriber: MgyMetricKitSubscriber?
    private var isFlushingUploads = false

    // Lightweight foreground main-thread hang watchdog
    private var watchdogTimer: DispatchSourceTimer?
    private var watchdogForegroundActive = false
    private var watchdogLastMainAckTime: CFAbsoluteTime = CFAbsoluteTimeGetCurrent()
    private var watchdogPingInFlight = false
    private var watchdogPingSentTime: CFAbsoluteTime = 0
    private var watchdogLastHangReportTime: CFAbsoluteTime = 0
    private let watchdogIntervalSec: Double = 1.5
    private let watchdogHangThresholdSec: Double = 3.5
    private let watchdogCooldownSec: Double = 30.0

    private nonisolated static let timeFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "HH:mm:ss.SSS"
        return df
    }()

    private static let fileStampFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyyMMdd-HHmmss"
        return df
    }()

    private static let isoFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private nonisolated static let pairURIRegex = try? NSRegularExpression(
        pattern: "(?i)\\b(?:agy|multigravity|antigravity)://pair\\?[^\\s\"']+"
    )
    private nonisolated static let authHeaderRegex = try? NSRegularExpression(
        pattern: "(?i)(authorization\\s*[:=]\\s*(?:bearer|basic)\\s+|bearer\\s+)([A-Za-z0-9._\\-+/=]{8,})"
    )
    private nonisolated static let cookieHeaderRegex = try? NSRegularExpression(
        pattern: "(?i)([\"']?\\b(?:set-cookie|cookie)\\b[\"']?\\s*[:=]\\s*[\"']?)([^\\r\\n\"'\\}]+)"
    )
    private nonisolated static let urlUserinfoRegex = try? NSRegularExpression(
        pattern: "(?i)([a-z][a-z0-9+.\\-]*://)([^\\s/@:]+:[^\\s/@]+)@"
    )
    private nonisolated static let loopbackBootSecretRegex = try? NSRegularExpression(
        pattern: "(?i)(/__mgy_app_boot\\?[^\\s\"']*\\bs=)([^&\\s\"']+)"
    )
    private nonisolated static let querySecretRegex = try? NSRegularExpression(
        pattern: "(?i)([?&](?:token|ticket|auth_token|access_token|refresh_token|device_token|relay_token|session_token|code|pk|secret|client_secret|key|api_key|apikey|auth|csrf|sig|signature|cf_access_client_id|cf_access_client_secret|x-amz-signature|x-amz-credential|x-amz-security-token)=)([^&\\s\"']+)"
    )
    private nonisolated static let fragmentSecretRegex = try? NSRegularExpression(
        pattern: "(?i)(#(?:g|token|ticket|auth_token|access_token|refresh_token|device_token|relay_token|session_token|code|pk|secret|key|auth)=)([^&\\s\"']+)"
    )
    private nonisolated static let sensitiveKVRegex = try? NSRegularExpression(
        pattern: "(?i)([\"']?\\b(?:[a-z0-9_\\-]*[_\\-](?:token|secret|key)|token|ticket|csrf|secret|client_secret|password|passwd|apikey|jwt|sig|signature|__mgy_loopback_sid|cf-access-client-id|cf-access-client-secret|x-auth-token|x-admin-token|x-antigravity-token|x-device-token|x-api-key|x-codeium-csrf-token|x-amz-signature|pk|pair_code|pairing_code)\\b[\"']?\\s*[:=]\\s*[\"']?)([^\\s\"&,;'\\]\\}]+)"
    )
    private nonisolated static let cliTokenFlagRegex = try? NSRegularExpression(
        pattern: "(?i)(--[a-z0-9_\\-]*(?:token|secret|key|password|passwd|auth|csrf)[a-z0-9_\\-]*(?:\\s*=\\s*|\\s+)[\"']?)([^\\s\"'&;]+)"
    )
    private nonisolated static let standaloneTokenRegex = try? NSRegularExpression(
        pattern: "(?<![A-Za-z0-9_])(?:mgyr1\\.[A-Za-z0-9._\\-+/=]{8,}|tok_[A-Za-z0-9._\\-]{8,}|ya29\\.[A-Za-z0-9._\\-]{8,}|1//[A-Za-z0-9._\\-]{12,}|eyJ[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,}\\.[A-Za-z0-9_\\-]{6,}|(?:sk|rk|pk)-[A-Za-z0-9_\\-]{16,}|(?:sk|rk|pk)_[A-Za-z0-9_\\-]{16,}|AIza[0-9A-Za-z_\\-]{20,}|gh[pousr]_[A-Za-z0-9]{16,})"
    )
    private nonisolated static let emailMaskRegex = try? NSRegularExpression(
        pattern: "(?<![A-Za-z0-9._%+\\-/])([A-Za-z0-9])[A-Za-z0-9._%+\\-]*(@(?!2x\\.|3x\\.)[A-Za-z0-9.\\-]+\\.[A-Za-z]{2,})\\b"
    )

    private init() {}

    // MARK: - Directory & File Locations

    private nonisolated func diagnosticsStorageDir() -> URL? {
        guard let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            return nil
        }
        let dir = base.appendingPathComponent("Diagnostics", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private func documentsDiagnosticsDir() -> URL? {
        guard let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first else {
            return nil
        }
        let dir = docs.appendingPathComponent("Diagnostics", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private nonisolated func currentSessionLogURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("session_current.log")
    }

    private func prevSessionLogURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("session_prev.log")
    }

    private func sessionStateURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("session_state.json")
    }

    private func signalCrashFileURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("mgy_signal_crash.txt")
    }

    private func exceptionCrashFileURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("mgy_exception_crash.txt")
    }

    private func savedReportsFileURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("mgy_crash_reports.json")
    }

    private func pendingUploadsFileURL() -> URL? {
        diagnosticsStorageDir()?.appendingPathComponent("pending_uploads.json")
    }

    private func legacyCrashFileURL() -> URL? {
        guard let dir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            return nil
        }
        return dir.appendingPathComponent(legacyCrashFileName)
    }

    // MARK: - Initialization & Lifecycle

    public func installCrashHandler() {
        lock.lock()
        let already = crashHandlerInstalled
        crashHandlerInstalled = true
        lock.unlock()
        guard !already else { return }

        // Keep POSIX/NSException/MetricKit handler registration synchronous so early crashes are caught;
        // offload log rotation, crash JSON decode, and session state I/O onto serial `ioQueue`.
        installPOSIXSignalHandlers()

        mgyPreviousUncaughtExceptionHandler = NSGetUncaughtExceptionHandler()
        NSSetUncaughtExceptionHandler(mgyUncaughtExceptionTrampoline)

        let subscriber = MgyMetricKitSubscriber()
        lock.lock()
        metricSubscriber = subscriber
        lock.unlock()
        MXMetricManager.shared.add(subscriber)

        NotificationCenter.default.addObserver(
            forName: UIApplication.willTerminateNotification,
            object: nil,
            queue: nil
        ) { [weak self] _ in
            self?.markCleanExitSync(reason: "willTerminate")
        }

        ioQueue.async { [weak self] in
            self?.loadPersistedStateAtLaunch()
        }

        record(tag: "Lifecycle", message: "Diagnostic store initialized (app=\(Self.appVersionString()), session=\(currentSessionId))")
    }

    public func markDidBecomeActive() {
        lock.lock()
        watchdogForegroundActive = true
        watchdogLastMainAckTime = CFAbsoluteTimeGetCurrent()
        watchdogPingInFlight = false
        lock.unlock()

        ioQueue.async { [weak self] in
            self?.writeSessionState(cleanExit: false)
        }
        startMainThreadWatchdogIfNeeded()
        Task { [weak self] in
            await self?.flushPendingReportsToGatewayIfNeeded()
        }
    }

    public func markDidEnterBackground() {
        lock.lock()
        watchdogForegroundActive = false
        watchdogPingInFlight = false
        let timer = watchdogTimer
        watchdogTimer = nil
        lock.unlock()
        timer?.cancel()

        ioQueue.async { [weak self] in
            self?.flushPendingDiskLinesSync()
            self?.writeSessionState(cleanExit: true)
        }
    }

    private func markCleanExitSync(reason: String) {
        record(tag: "Lifecycle", message: "clean exit (\(reason))")
        flushPendingDiskLinesSync()
        writeSessionState(cleanExit: true)
    }

    private func loadPersistedStateAtLaunch() {
        let fm = FileManager.default

        var loadedReports: [ClientDiagnosticReportPayload] = []
        if let url = savedReportsFileURL(),
           let data = try? Data(contentsOf: url),
           let decoded = try? JSONDecoder().decode([ClientDiagnosticReportPayload].self, from: data) {
            loadedReports = Array(decoded.prefix(maxStoredReports))
        }
        var loadedPending: [ClientDiagnosticReportPayload] = []
        if let url = pendingUploadsFileURL(),
           let data = try? Data(contentsOf: url),
           let decoded = try? JSONDecoder().decode([ClientDiagnosticReportPayload].self, from: data) {
            loadedPending = Array(decoded.prefix(maxPendingUploads))
        }

        var prevTail: [String] = []
        if let curURL = currentSessionLogURL(), let prevURL = prevSessionLogURL() {
            if fm.fileExists(atPath: curURL.path) {
                try? fm.removeItem(at: prevURL)
                try? fm.moveItem(at: curURL, to: prevURL)
            }
            if let prevText = try? String(contentsOf: prevURL, encoding: .utf8) {
                let lines = prevText
                    .components(separatedBy: .newlines)
                    .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                    .filter { !$0.isEmpty }
                prevTail = Array(lines.suffix(60))
            }
        }

        var prevState: DiagnosticSessionState? = nil
        if let stateURL = sessionStateURL(),
           let data = try? Data(contentsOf: stateURL),
           let decoded = try? JSONDecoder().decode(DiagnosticSessionState.self, from: data) {
            prevState = decoded
        }

        lock.lock()
        savedReports = loadedReports
        pendingUploadReports = loadedPending
        previousSessionTail = prevTail
        lock.unlock()

        var capturedCrashForPrevSession = false
        let nowISO = formatISOTimestamp(Date())

        if let sigURL = signalCrashFileURL(),
           fm.fileExists(atPath: sigURL.path),
           let raw = try? String(contentsOf: sigURL, encoding: .utf8) {
            try? fm.removeItem(at: sigURL)
            let trimmed = Self.sanitize(raw).trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty {
                capturedCrashForPrevSession = true
                let isMain = trimmed.contains("main_thread=true")
                let sigLine = trimmed.components(separatedBy: .newlines).first ?? "POSIX signal crash"
                let rep = ClientDiagnosticReportPayload(
                    id: "ios-sig-\(UUID().uuidString.prefix(8).lowercased())",
                    receivedAt: nil,
                    createdAt: nowISO,
                    platform: "iOS",
                    osVersion: Self.osVersionString(),
                    device: Self.hardwareModel(),
                    appVersion: prevState?.appVersion ?? Self.appVersionString(),
                    kind: "signal",
                    title: "\(sigLine)\(isMain ? " (Main Thread)" : "")",
                    screen: prevState?.lastScreen,
                    mainThread: isMain,
                    summary: String(trimmed.prefix(maxSingleCrashBytes)),
                    recentLogs: Array(prevTail.suffix(50))
                )
                appendCrashReport(rep, persistFilesFallback: false)
            }
        }

        if let excURL = exceptionCrashFileURL(),
           fm.fileExists(atPath: excURL.path),
           let raw = try? String(contentsOf: excURL, encoding: .utf8) {
            try? fm.removeItem(at: excURL)
            let trimmed = Self.sanitize(raw).trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty {
                capturedCrashForPrevSession = true
                let isMain = trimmed.contains("main_thread=true")
                let excLine = trimmed
                    .components(separatedBy: .newlines)
                    .first(where: { $0.hasPrefix("exception=") }) ?? "Uncaught NSException"
                let rep = ClientDiagnosticReportPayload(
                    id: "ios-exc-\(UUID().uuidString.prefix(8).lowercased())",
                    receivedAt: nil,
                    createdAt: nowISO,
                    platform: "iOS",
                    osVersion: Self.osVersionString(),
                    device: Self.hardwareModel(),
                    appVersion: prevState?.appVersion ?? Self.appVersionString(),
                    kind: "exception",
                    title: String(excLine.prefix(160)),
                    screen: prevState?.lastScreen,
                    mainThread: isMain,
                    summary: String(trimmed.prefix(maxSingleCrashBytes)),
                    recentLogs: Array(prevTail.suffix(50))
                )
                appendCrashReport(rep, persistFilesFallback: false)
            }
        }

        if !capturedCrashForPrevSession,
           let prev = prevState,
           !prev.cleanExit,
           !Self.isDebuggerAttached() {
            let summaryLines = [
                "Previous foreground session terminated unexpectedly without clean backgrounding or signal handler completion.",
                "Common causes on iOS: Jetsam OOM (memory limit), iOS Watchdog main-thread hang kill (0x8badf00d), or abrupt OS kill.",
                "session=\(prev.sessionId) | started=\(prev.startedAt) | app=\(prev.appVersion) | last_screen=\(prev.lastScreen)"
            ]
            let rep = ClientDiagnosticReportPayload(
                id: "ios-oom-\(prev.sessionId)",
                receivedAt: nil,
                createdAt: nowISO,
                platform: "iOS",
                osVersion: Self.osVersionString(),
                device: Self.hardwareModel(),
                appVersion: prev.appVersion,
                kind: "abnormal_exit",
                title: "Foreground abnormal exit / possible OOM or Watchdog kill (screen=\(prev.lastScreen))",
                screen: prev.lastScreen,
                mainThread: nil,
                summary: summaryLines.joined(separator: "\n"),
                recentLogs: Array(prevTail.suffix(60))
            )
            appendCrashReport(rep, persistFilesFallback: false)
        }

        writeSessionState(cleanExit: false)
        if !snapshotSavedReports().isEmpty {
            writeOfflineSnapshotToDocumentsAsync()
        }
    }

    private func installPOSIXSignalHandlers() {
        guard let sigURL = signalCrashFileURL() else { return }
        let pathStr = sigURL.path
        let metaStr = "app=\(Self.appVersionString())\nos=\(Self.osVersionString())\ndevice=\(Self.hardwareModel())\n"

        if mgySignalCrashPathC == nil {
            mgySignalCrashPathC = strdup(pathStr)
        }
        if mgySignalMetaHeaderC == nil {
            mgySignalMetaHeaderC = strdup(metaStr)
        }
        if mgySignalBacktraceBuffer == nil {
            let buf = UnsafeMutablePointer<UnsafeMutableRawPointer?>.allocate(capacity: Int(mgySignalBacktraceCapacity))
            buf.initialize(repeating: nil, count: Int(mgySignalBacktraceCapacity))
            mgySignalBacktraceBuffer = buf
        }
        // Install an alternate signal stack so main-thread stack-overflow SIGSEGV crashes
        // can still execute mgyPOSIXSignalHandler and persist a backtrace instead of dying
        // immediately on the exhausted stack guard page.
        if mgySignalAltStackBase == nil {
            let altStackSize = max(Int(SIGSTKSZ), 65536)
            let altMem = UnsafeMutableRawPointer.allocate(byteCount: altStackSize, alignment: 16)
            var altStack = stack_t(ss_sp: altMem, ss_size: altStackSize, ss_flags: 0)
            if Darwin.sigaltstack(&altStack, nil) == 0 {
                mgySignalAltStackBase = altMem
            } else {
                altMem.deallocate()
            }
        }

        let onStackFlag: Int32 = mgySignalAltStackBase != nil ? SA_ONSTACK : 0
        for sig in mgyCapturedSignals {
            var newAction = sigaction()
            newAction.__sigaction_u.__sa_handler = mgyPOSIXSignalHandler
            sigemptyset(&newAction.sa_mask)
            newAction.sa_flags = SA_NODEFER | SA_RESETHAND | onStackFlag
            sigaction(sig, &newAction, nil)
        }
    }

    // MARK: - Foreground Main-Thread Watchdog

    private static func isDebuggerAttached() -> Bool {
        var info = kinfo_proc()
        var mib: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, getpid()]
        var size = MemoryLayout<kinfo_proc>.stride
        let rc = sysctl(&mib, UInt32(mib.count), &info, &size, nil, 0)
        guard rc == 0 else { return false }
        return (info.kp_proc.p_flag & P_TRACED) != 0
    }

    private func startMainThreadWatchdogIfNeeded() {
        guard !Self.isDebuggerAttached() else { return }
        lock.lock()
        if watchdogTimer != nil {
            lock.unlock()
            return
        }
        let timer = DispatchSource.makeTimerSource(queue: ioQueue)
        timer.schedule(deadline: .now() + watchdogIntervalSec, repeating: watchdogIntervalSec)
        timer.setEventHandler { [weak self] in
            self?.tickMainThreadWatchdog()
        }
        watchdogTimer = timer
        lock.unlock()
        timer.resume()
    }

    private func tickMainThreadWatchdog() {
        let now = CFAbsoluteTimeGetCurrent()
        lock.lock()
        guard watchdogForegroundActive else {
            lock.unlock()
            return
        }
        let inFlight = watchdogPingInFlight
        let sentAt = watchdogPingSentTime
        let lastReportAt = watchdogLastHangReportTime
        let screen = currentScreen
        if !inFlight {
            watchdogPingInFlight = true
            watchdogPingSentTime = now
            lock.unlock()
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.lock.lock()
                self.watchdogPingInFlight = false
                self.watchdogLastMainAckTime = CFAbsoluteTimeGetCurrent()
                self.lock.unlock()
            }
            return
        }
        let blockedSec = now - sentAt
        let shouldReport = blockedSec >= watchdogHangThresholdSec && (now - lastReportAt) >= watchdogCooldownSec
        if shouldReport {
            watchdogLastHangReportTime = now
        }
        let recent = Array(ring.suffix(40))
        lock.unlock()

        if shouldReport {
            let blockedMs = Int(blockedSec * 1000)
            record(tag: "Hang", message: "Main thread unresponsive for \(blockedMs)ms on screen=\(screen)", level: "ERROR")
            let rep = ClientDiagnosticReportPayload(
                id: "ios-hang-\(UUID().uuidString.prefix(8).lowercased())",
                receivedAt: nil,
                createdAt: formatISOTimestamp(Date()),
                platform: "iOS",
                osVersion: Self.osVersionString(),
                device: Self.hardwareModel(),
                appVersion: Self.appVersionString(),
                kind: "hang",
                title: "Main thread stall \(blockedMs)ms (screen=\(screen))",
                screen: screen,
                mainThread: true,
                summary: "Main thread did not respond to watchdog ping for \(blockedMs)ms while foreground active on screen=\(screen).",
                recentLogs: recent
            )
            appendCrashReport(rep, persistFilesFallback: true)
        }
    }

    // MARK: - MetricKit Diagnostics Ingestion

    fileprivate func handleMetricKitDiagnostics(_ payloads: [MXDiagnosticPayload]) {
        guard !payloads.isEmpty else { return }
        let nowISO = formatISOTimestamp(Date())
        let osStr = Self.osVersionString()
        let devStr = Self.hardwareModel()
        let appStr = Self.appVersionString()

        var addedAny = false
        for payload in payloads {
            if let crashes = payload.crashDiagnostics {
                for crash in crashes.prefix(3) {
                    let sigNum = crash.signal?.intValue ?? 0
                    let excType = crash.exceptionType?.intValue ?? 0
                    let excCode = crash.exceptionCode?.intValue ?? 0
                    let reason = Self.sanitize(crash.terminationReason ?? "")
                    let vmRegion = Self.sanitize(crash.virtualMemoryRegionInfo ?? "")
                    let vmRegionLine = vmRegion.isEmpty ? "" : "\nvirtualMemoryRegionInfo=\(vmRegion)"
                    let formattedTree = Self.formatMetricKitCallStackTree(crash.callStackTree.jsonRepresentation())
                    let summary = Self.sanitize(
                        """
                        source=MetricKit MXCrashDiagnostic
                        signal=\(sigNum) exceptionType=\(excType) exceptionCode=\(excCode)
                        terminationReason=\(reason)\(vmRegionLine)
                        \(formattedTree)
                        """
                    )
                    let rep = ClientDiagnosticReportPayload(
                        id: "ios-mx-crash-\(UUID().uuidString.prefix(8).lowercased())",
                        receivedAt: nil,
                        createdAt: nowISO,
                        platform: "iOS",
                        osVersion: osStr,
                        device: devStr,
                        appVersion: crash.applicationVersion.isEmpty ? appStr : crash.applicationVersion,
                        kind: "metrickit_crash",
                        title: "MetricKit Crash (signal=\(sigNum), exc=\(excType)/\(excCode))",
                        screen: nil,
                        mainThread: nil,
                        summary: String(summary.prefix(maxSingleCrashBytes)),
                        recentLogs: nil
                    )
                    appendCrashReport(rep, persistFilesFallback: false)
                    addedAny = true
                }
            }

            if let hangs = payload.hangDiagnostics {
                for hang in hangs.prefix(2) {
                    let durSec = hang.hangDuration.converted(to: .seconds).value
                    let formattedTree = Self.formatMetricKitCallStackTree(hang.callStackTree.jsonRepresentation())
                    let summary = Self.sanitize(
                        """
                        source=MetricKit MXHangDiagnostic
                        hangDuration=\(String(format: "%.2fs", durSec))
                        \(formattedTree)
                        """
                    )
                    let rep = ClientDiagnosticReportPayload(
                        id: "ios-mx-hang-\(UUID().uuidString.prefix(8).lowercased())",
                        receivedAt: nil,
                        createdAt: nowISO,
                        platform: "iOS",
                        osVersion: osStr,
                        device: devStr,
                        appVersion: hang.applicationVersion.isEmpty ? appStr : hang.applicationVersion,
                        kind: "metrickit_hang",
                        title: "MetricKit Main-Thread Hang (\(String(format: "%.1fs", durSec)))",
                        screen: nil,
                        mainThread: true,
                        summary: String(summary.prefix(maxSingleCrashBytes)),
                        recentLogs: nil
                    )
                    appendCrashReport(rep, persistFilesFallback: false)
                    addedAny = true
                }
            }

            if let cpuExcs = payload.cpuExceptionDiagnostics {
                for cpu in cpuExcs.prefix(1) {
                    let totalCPU = cpu.totalCPUTime.converted(to: .seconds).value
                    let formattedTree = Self.formatMetricKitCallStackTree(cpu.callStackTree.jsonRepresentation())
                    let summary = Self.sanitize(
                        """
                        source=MetricKit MXCPUExceptionDiagnostic
                        totalCPUTime=\(String(format: "%.1fs", totalCPU))
                        \(formattedTree)
                        """
                    )
                    let rep = ClientDiagnosticReportPayload(
                        id: "ios-mx-cpu-\(UUID().uuidString.prefix(8).lowercased())",
                        receivedAt: nil,
                        createdAt: nowISO,
                        platform: "iOS",
                        osVersion: osStr,
                        device: devStr,
                        appVersion: cpu.applicationVersion.isEmpty ? appStr : cpu.applicationVersion,
                        kind: "metrickit_cpu",
                        title: "MetricKit CPU Exception (\(String(format: "%.1fs", totalCPU)))",
                        screen: nil,
                        mainThread: nil,
                        summary: String(summary.prefix(maxSingleCrashBytes)),
                        recentLogs: nil
                    )
                    appendCrashReport(rep, persistFilesFallback: false)
                    addedAny = true
                }
            }
        }

        if addedAny {
            record(tag: "MetricKit", message: "Ingested system crash/hang diagnostics", level: "WARN")
            writeOfflineSnapshotToDocumentsAsync()
            Task { [weak self] in
                await self?.flushPendingReportsToGatewayIfNeeded()
            }
        }
    }

    /// Formats a MetricKit `MXCallStackTree` JSON payload into a compact, symbolication-ready
    /// call stack summary preserving `binaryName`, `binaryUUID`, offsets, addresses, and deep
    /// caller frames instead of truncating deeply-indented pretty JSON after ~20 frames.
    nonisolated static func formatMetricKitCallStackTree(_ data: Data, maxBytes: Int = 11_000) -> String {
        guard !data.isEmpty else { return "callStackTree=(empty)" }
        if let rootObj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            let treeObj = (rootObj["callStackTree"] as? [String: Any]) ?? rootObj
            if let callStacks = treeObj["callStacks"] as? [[String: Any]], !callStacks.isEmpty {
                let orderedStacks: [(index: Int, stack: [String: Any])] = callStacks.enumerated()
                    .map { (index: $0.offset, stack: $0.element) }
                    .sorted { lhs, rhs in
                        let la = (lhs.stack["threadAttributed"] as? Bool) ?? false
                        let ra = (rhs.stack["threadAttributed"] as? Bool) ?? false
                        if la != ra { return la && !ra }
                        return lhs.index < rhs.index
                    }

                var binaryImagesOrder: [String] = []
                var binaryNameByUUID: [String: String] = [:]
                var threadBlocks: [String] = []
                var totalBodyLen = 0
                let maxThreads = 3
                let maxFramesPerThread = 120
                let bodyBudget = max(2_000, maxBytes - 1_600)

                for (tPos, entry) in orderedStacks.prefix(maxThreads).enumerated() {
                    let isAttributed = (entry.stack["threadAttributed"] as? Bool) ?? false
                    guard let rootFrames = entry.stack["callStackRootFrames"] as? [[String: Any]], !rootFrames.isEmpty else {
                        if isAttributed || entry.index == 0 {
                            let block = "Thread \(entry.index)\(isAttributed ? " [attributed]" : ""): (no frames in MetricKit payload)"
                            threadBlocks.append(block)
                            totalBodyLen += block.count + 1
                        }
                        continue
                    }
                    var lines: [String] = [
                        "Thread \(entry.index)\(isAttributed ? " [attributed]" : ""):"
                    ]
                    var frameCount = 0
                    var truncatedFrames = false

                    // Iterative DFS preserving order; detects whether tree branches to format cleanly.
                    var workStack: [(frame: [String: Any], depth: Int, branched: Bool)] = rootFrames.reversed().map {
                        ($0, 0, rootFrames.count > 1)
                    }
                    while let current = workStack.popLast() {
                        if frameCount >= maxFramesPerThread {
                            truncatedFrames = true
                            break
                        }
                        let f = current.frame
                        let binName = (f["binaryName"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "?"
                        let binUUID = (f["binaryUUID"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                        if !binUUID.isEmpty, binaryNameByUUID[binUUID] == nil {
                            binaryNameByUUID[binUUID] = binName
                            binaryImagesOrder.append(binUUID)
                        }
                        let offsetVal: Int64? = (f["offsetIntoBinaryTextSegment"] as? NSNumber)?.int64Value
                        let addrVal: UInt64? = (f["address"] as? NSNumber)?.uint64Value
                        let samples = (f["sampleCount"] as? NSNumber)?.intValue ?? 1

                        let indent = current.branched ? String(repeating: "  ", count: min(current.depth, 10)) : ""
                        let idxStr = String(format: "#%02d", frameCount)
                        let offsetStr = offsetVal.map { " +\($0)" } ?? ""
                        let addrStr = addrVal.map { String(format: " [0x%llx]", $0) } ?? ""
                        let sampleStr = samples > 1 ? " (\(samples)x)" : ""
                        lines.append("  \(indent)\(idxStr) \(binName)\(offsetStr)\(addrStr)\(sampleStr)")
                        frameCount += 1

                        if let subs = f["subFrames"] as? [[String: Any]], !subs.isEmpty {
                            let isBranch = current.branched || subs.count > 1
                            let nextDepth = isBranch ? (current.depth + 1) : 0
                            for sub in subs.reversed() {
                                workStack.append((sub, nextDepth, isBranch))
                            }
                        }
                    }

                    if truncatedFrames {
                        lines.append("  ... (truncated after \(maxFramesPerThread) frames)")
                    }
                    let block = lines.joined(separator: "\n")
                    if tPos > 0 && totalBodyLen + block.count > bodyBudget {
                        break
                    }
                    threadBlocks.append(block)
                    totalBodyLen += block.count + 1
                }

                if !threadBlocks.isEmpty {
                    var sections: [String] = []
                    if !binaryImagesOrder.isEmpty {
                        var imgLines = ["Binary Images:"]
                        for uuid in binaryImagesOrder.prefix(32) {
                            let name = binaryNameByUUID[uuid] ?? "?"
                            imgLines.append("  \(name): \(uuid)")
                        }
                        sections.append(imgLines.joined(separator: "\n"))
                    }
                    sections.append(contentsOf: threadBlocks)
                    if orderedStacks.count > threadBlocks.count {
                        sections.append("(\(orderedStacks.count - threadBlocks.count) additional thread(s) omitted)")
                    }
                    let joined = sections.joined(separator: "\n")
                    if joined.count <= maxBytes {
                        return joined
                    }
                    return String(joined.prefix(maxBytes))
                }
            }
        }

        // Fallback: compact JSON (strip pretty-print indentation) if schema differs.
        if let rawObj = try? JSONSerialization.jsonObject(with: data),
           let compactData = try? JSONSerialization.data(withJSONObject: rawObj, options: []),
           let compactStr = String(data: compactData, encoding: .utf8) {
            return "callStackTree=\(compactStr.prefix(maxBytes))"
        }
        let raw = String(data: data, encoding: .utf8) ?? ""
        return "callStackTree=\(raw.prefix(maxBytes))"
    }

    // MARK: - Logging & Disk Persistence

    public func setCurrentScreen(_ name: String) {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let target = clean.isEmpty ? "Unknown" : clean
        lock.lock()
        let changed = (currentScreen != target)
        currentScreen = target
        lock.unlock()
        if changed {
            record(tag: "Nav", message: "screen=\(target)")
            ioQueue.async { [weak self] in
                self?.writeSessionState(cleanExit: false)
            }
        }
    }

    public nonisolated func record(tag: String, message: String, level: String = "INFO") {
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
        pendingDiskLines.append(line)
        let urgent = (level == "ERROR" || level == "CRASH" || tag == "Hang")
        let shouldSchedule = !diskFlushScheduled
        if shouldSchedule {
            diskFlushScheduled = true
        }
        lock.unlock()

        if shouldSchedule {
            let delay: DispatchTimeInterval = urgent ? .milliseconds(100) : .milliseconds(800)
            ioQueue.asyncAfter(deadline: .now() + delay) { [weak self] in
                self?.flushPendingDiskLinesSync()
            }
        }
    }

    public nonisolated func recordError(tag: String, message: String, error: Error? = nil) {
        if let error {
            let detail = Self.describeError(error)
            record(tag: tag, message: "\(message) | \(detail)", level: "ERROR")
        } else {
            record(tag: tag, message: message, level: "ERROR")
        }
    }

    public nonisolated static func describeError(_ error: Error) -> String {
        if let urlErr = error as? URLError {
            return "URLError(\(urlErr.code.rawValue)): \(urlErr.localizedDescription)"
        }
        let ns = error as NSError
        return "\(ns.domain)(\(ns.code)): \(error.localizedDescription)"
    }

    public func recentEntries(limit: Int = 120) -> [String] {
        lock.lock()
        defer { lock.unlock() }
        guard !ring.isEmpty else { return [] }
        if ring.count <= limit {
            return ring
        }
        return Array(ring.suffix(limit))
    }

    public func previousSessionEntries(limit: Int = 60) -> [String] {
        lock.lock()
        defer { lock.unlock() }
        guard !previousSessionTail.isEmpty else { return [] }
        if previousSessionTail.count <= limit {
            return previousSessionTail
        }
        return Array(previousSessionTail.suffix(limit))
    }

    private nonisolated func flushPendingDiskLinesSync() {
        lock.lock()
        let batch = pendingDiskLines
        pendingDiskLines.removeAll(keepingCapacity: true)
        diskFlushScheduled = false
        lock.unlock()
        guard !batch.isEmpty, let url = currentSessionLogURL() else { return }

        let chunk = (batch.joined(separator: "\n") + "\n")
        guard let data = chunk.data(using: .utf8) else { return }
        let fm = FileManager.default
        if fm.fileExists(atPath: url.path) {
            if let attrs = try? fm.attributesOfItem(atPath: url.path),
               let size = attrs[.size] as? Int,
               size > maxSessionFileBytes,
               let existing = try? String(contentsOf: url, encoding: .utf8) {
                let keep = String(existing.suffix(maxSessionFileBytes / 2)) + chunk
                if let keepData = keep.data(using: .utf8) {
                    try? keepData.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                }
                return
            }
            if let fh = try? FileHandle(forWritingTo: url) {
                defer { try? fh.close() }
                _ = try? fh.seekToEnd()
                try? fh.write(contentsOf: data)
                return
            }
        }
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    private func writeSessionState(cleanExit: Bool) {
        guard let url = sessionStateURL() else { return }
        lock.lock()
        let screen = currentScreen
        let sid = currentSessionId
        lock.unlock()
        let state = DiagnosticSessionState(
            sessionId: sid,
            startedAt: currentSessionStartedAt,
            appVersion: Self.appVersionString(),
            lastScreen: screen,
            cleanExit: cleanExit
        )
        if let data = try? JSONEncoder().encode(state) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    private func appendCrashReport(_ report: ClientDiagnosticReportPayload, persistFilesFallback: Bool) {
        lock.lock()
        savedReports.removeAll { $0.id == report.id }
        savedReports.insert(report, at: 0)
        if savedReports.count > maxStoredReports {
            savedReports = Array(savedReports.prefix(maxStoredReports))
        }
        pendingUploadReports.removeAll { $0.id == report.id }
        pendingUploadReports.insert(report, at: 0)
        if pendingUploadReports.count > maxPendingUploads {
            pendingUploadReports = Array(pendingUploadReports.prefix(maxPendingUploads))
        }
        let savedSnapshot = savedReports
        let pendingSnapshot = pendingUploadReports
        lock.unlock()

        if let url = savedReportsFileURL(),
           let data = try? JSONEncoder().encode(savedSnapshot) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
        if let url = pendingUploadsFileURL(),
           let data = try? JSONEncoder().encode(pendingSnapshot) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
        if persistFilesFallback {
            writeOfflineSnapshotToDocumentsAsync()
        }
    }

    private func snapshotSavedReports() -> [ClientDiagnosticReportPayload] {
        lock.lock()
        defer { lock.unlock() }
        return savedReports
    }

    // MARK: - ObjC Exception Handler Persistence

    fileprivate func persistExceptionCrashSync(_ exception: NSException) {
        guard let url = exceptionCrashFileURL() else { return }
        let screen: String
        let tail: [String]
        let ts: String
        if lock.try() {
            screen = currentScreen
            tail = Array(ring.suffix(25))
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
            "main_thread=\(Thread.isMainThread ? "true" : "false")",
            "app=\(Self.appVersionString()) | device=\(Self.hardwareModel()) | screen=\(screen)",
            "exception=\(exception.name.rawValue): \(reason)",
            String(symbols.prefix(maxSingleCrashBytes))
        ]
        if !tail.isEmpty {
            entryLines.append("-- pre-crash breadcrumbs --")
            entryLines.append(contentsOf: tail)
        }
        let entry = entryLines.joined(separator: "\n")
        if let entryData = entry.data(using: .utf8) {
            try? entryData.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    public func readSavedCrashes() -> String? {
        let reports = snapshotSavedReports()
        var sections: [String] = []
        for rep in reports.prefix(5) {
            let mt = rep.mainThread.map { $0 ? "main_thread=true" : "main_thread=false" } ?? "main_thread=unknown"
            var block = "[\(rep.kind)] \(rep.createdAt ?? "") | \(mt) | screen=\(rep.screen ?? "?")\n\(rep.title ?? "")\n\(rep.summary)"
            if let logs = rep.recentLogs, !logs.isEmpty {
                block += "\n-- breadcrumbs (\(logs.count)) --\n" + logs.suffix(20).joined(separator: "\n")
            }
            sections.append(Self.sanitize(block))
        }
        if let legacyURL = legacyCrashFileURL(),
           let legacy = try? String(contentsOf: legacyURL, encoding: .utf8) {
            let trimmed = Self.sanitize(legacy).trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty {
                sections.append(trimmed)
            }
        }
        let joined = sections.joined(separator: crashSeparator).trimmingCharacters(in: .whitespacesAndNewlines)
        return joined.isEmpty ? nil : joined
    }

    // MARK: - Gateway Sync (Upload Pending Crash Reports + Fetch Gateway Logs)

    private nonisolated func withLock<T>(_ body: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return body()
    }

    @MainActor
    public func flushPendingReportsToGatewayIfNeeded() async {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, let baseURL = settings.serverURL else {
            return
        }
        guard let batch: [ClientDiagnosticReportPayload] = withLock({
            if isFlushingUploads || pendingUploadReports.isEmpty {
                return nil
            }
            isFlushingUploads = true
            return Array(pendingUploadReports.prefix(5))
        }) else {
            return
        }

        defer {
            withLock {
                isFlushingUploads = false
            }
        }

        let endpoint = baseURL.appendingPathComponent("gateway/diagnostics/client-reports")
        struct BatchBody: Encodable { let reports: [ClientDiagnosticReportPayload] }
        guard let bodyData = try? JSONEncoder().encode(BatchBody(reports: batch)) else { return }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.timeoutInterval = 5.0
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = bodyData

        do {
            let (_, resp) = try await NetworkTransport.shared.send(request: request)
            guard let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
                return
            }
            let sentIds = Set(batch.map { $0.id })
            let remaining: [ClientDiagnosticReportPayload] = withLock {
                pendingUploadReports.removeAll { sentIds.contains($0.id) }
                return pendingUploadReports
            }
            if let url = pendingUploadsFileURL(),
               let data = try? JSONEncoder().encode(remaining) {
                try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
            record(tag: "DiagSync", message: "Uploaded \(batch.count) crash/hang report(s) to gateway")
        } catch {
            // Keep pending queue intact for next launch / reconnect.
        }
    }

    @MainActor
    public func fetchGatewayDiagnosticLogs(lines: Int = 120) async -> (payload: GatewayDiagnosticLogsPayload?, error: String?) {
        guard let baseURL = AppSettings.shared.serverURL else {
            return (nil, "unpaired")
        }
        let clamped = max(1, min(300, lines))
        var components = URLComponents(url: baseURL.appendingPathComponent("gateway/diagnostics/logs"), resolvingAgainstBaseURL: false)
        components?.queryItems = [
            URLQueryItem(name: "lines", value: String(clamped)),
            URLQueryItem(name: "reports", value: "10")
        ]
        guard let endpoint = components?.url else {
            return (nil, "invalid url")
        }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 4.0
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
            return (nil, Self.describeError(error))
        }
    }

    // MARK: - Markdown Report Builder & Export

    private func snapshotCurrentScreen() -> String {
        lock.lock()
        defer { lock.unlock() }
        return currentScreen
    }

    private func writeOfflineSnapshotToDocumentsAsync() {
        ioQueue.async { [weak self] in
            guard let self, let docsDir = self.documentsDiagnosticsDir() else { return }
            let md = self.buildOfflineLocalMarkdownSnapshot()
            let target = docsDir.appendingPathComponent("latest-diagnostic.md")
            try? Data(md.utf8).write(to: target, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    private func buildOfflineLocalMarkdownSnapshot() -> String {
        let nowStr = formatISOTimestamp(Date())
        let osStr = Self.osVersionString()
        let deviceStr = Self.hardwareModel()
        let appStr = Self.appVersionString()
        let screen = snapshotCurrentScreen()
        let localReports = snapshotSavedReports()
        let clientLogs = recentEntries(limit: 120)
        let prevLogs = previousSessionEntries(limit: 60)

        var out: [String] = [
            "# Multigravity 本地现场诊断快照",
            "",
            "> 本文件由 Multigravity 自动脱敏生成，用于在 App 异常退出或无法进入主界面时通过苹果「文件」App 导出排障。",
            "",
            "| 项目 | 值 |",
            "| --- | --- |",
            "| 生成时间 | `\(nowStr)` |",
            "| 平台 / 机型 | `\(osStr)` · `\(deviceStr)` |",
            "| App 版本 | `\(appStr)` |",
            "| 当前页面 | `\(screen)` |",
            ""
        ]
        appendLocalCrashReportsMarkdown(&out, reports: localReports)
        appendFileTransferHighlightsMarkdown(&out, currentLogs: clientLogs, previousLogs: prevLogs)
        appendLogBlockMarkdown(&out, title: "客户端近期日志（当前会话 · \(clientLogs.count) 条）", lines: clientLogs)
        if !prevLogs.isEmpty {
            appendLogBlockMarkdown(&out, title: "上次会话尾部日志（\(prevLogs.count) 条）", lines: prevLogs)
        }
        return out.joined(separator: "\n")
    }

    private func appendLocalCrashReportsMarkdown(_ out: inout [String], reports: [ClientDiagnosticReportPayload]) {
        out.append("## 崩溃与主线程卡死记录（本机 · \(reports.count) 条）")
        out.append("")
        if reports.isEmpty {
            out.append("_本机近期无未处理崩溃或主线程卡死记录。_")
            out.append("")
            return
        }
        for (idx, rep) in reports.prefix(8).enumerated() {
            let mtLabel: String
            if let mt = rep.mainThread {
                mtLabel = mt ? "主线程" : "后台线程"
            } else {
                mtLabel = "未知线程"
            }
            let titleText = Self.sanitize(rep.title ?? rep.kind)
            out.append("### \(idx + 1). [\(rep.kind)] \(titleText)")
            out.append("")
            out.append("- 时间：`\(rep.createdAt ?? "-")` | 线程：`\(mtLabel)` | 页面：`\(rep.screen ?? "-")` | 版本：`\(rep.appVersion ?? "-")` | ID：`\(rep.id)`")
            out.append("")
            out.append("```text")
            out.append(Self.sanitize(rep.summary))
            out.append("```")
            if let crumbs = rep.recentLogs, !crumbs.isEmpty {
                out.append("")
                out.append("**崩前操作/网络日志（最近 \(crumbs.count) 条）**")
                out.append("```text")
                out.append(contentsOf: crumbs.map { Self.sanitize($0) })
                out.append("```")
            }
            out.append("")
        }
    }

    private func appendFileTransferHighlightsMarkdown(_ out: inout [String], currentLogs: [String], previousLogs: [String]) {
        let combined = previousLogs + currentLogs
        let fileLines = combined.filter {
            $0.contains("[File]") || $0.contains("[Attachment]") || $0.contains("/api/v1/files/") || $0.contains("/api/v1/attachments")
        }
        out.append("## 文件传输与文档加载记录（\(fileLines.count) 条）")
        out.append("")
        if fileLines.isEmpty {
            out.append("_近期无文件传输异常或慢请求记录。_")
            out.append("")
            return
        }
        out.append("```text")
        out.append(contentsOf: fileLines.suffix(50))
        out.append("```")
        out.append("")
    }

    private func appendLogBlockMarkdown(_ out: inout [String], title: String, lines: [String]) {
        out.append("## \(title)")
        out.append("")
        if lines.isEmpty {
            out.append("_(empty)_")
            out.append("")
            return
        }
        out.append("```text")
        out.append(contentsOf: lines)
        out.append("```")
        out.append("")
    }

    @MainActor
    public func buildFieldDiagnosticMarkdown(
        routeSummaryOverride: String? = nil,
        probeHops: [DiagnosticHopResult]? = nil,
        gatewayLines: Int = 120
    ) async -> (markdown: String, hasCrashReport: Bool, hasGatewayLogs: Bool, hasRemoteClientReports: Bool) {
        await flushPendingReportsToGatewayIfNeeded()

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

        let localReports = snapshotSavedReports()
        let gwRes = settings.isDemoMode
            ? (payload: nil as GatewayDiagnosticLogsPayload?, error: "demo mode" as String?)
            : await fetchGatewayDiagnosticLogs(lines: gatewayLines)
        let safeGwError = gwRes.error.map { Self.sanitize($0) }
        let clientLogs = recentEntries(limit: 120)
        let prevLogs = previousSessionEntries(limit: 60)

        let gwStatusText: String
        if let gw = gwRes.payload {
            let ver = gw.gatewayVersion?.isEmpty == false ? gw.gatewayVersion! : "?"
            let osArch = "\(gw.os ?? "?")/\(gw.arch ?? "?")"
            let up = (gw.upstreamConnected == true) ? "connected" : "disconnected"
            let reasonSuffix = (gw.upstreamReason?.isEmpty == false) ? " (\(Self.sanitize(gw.upstreamReason!)))" : ""
            gwStatusText = "v\(ver) (\(osArch)) · uptime=\(gw.uptimeSec ?? 0)s · upstream=\(up)\(reasonSuffix)"
        } else {
            gwStatusText = "unavailable (\(safeGwError ?? "unknown"))"
        }

        var out: [String] = [
            "# Multigravity 现场诊断报告",
            "",
            "> 已自动脱敏 Token、Cookie、配对链接、私钥与邮箱，可直接转发排障。",
            "",
            "## 环境与链路概览",
            "",
            "| 项目 | 值 |",
            "| --- | --- |",
            "| 导出时间 | `\(nowStr)` |",
            "| 平台 / 机型 | `\(osStr)` · `\(deviceStr)` |",
            "| App 版本 | `\(appStr)` |",
            "| 当前页面 | `\(screen)` |",
            "| 网络与路由 | `\(netType)` · `\(routeSummary)` |",
            "| 电脑端网关 | `\(gwStatusText)` |",
            ""
        ]

        if let hops = probeHops, !hops.isEmpty {
            out.append("## 四步链路自检")
            out.append("")
            out.append("| 步骤 | 状态 | 延迟 | 详情 |")
            out.append("| --- | --- | --- | --- |")
            for hop in hops {
                let lat = hop.latencyMs.map { "\($0)ms" } ?? "-"
                let statusLabel: String
                switch hop.status {
                case .ok: statusLabel = "OK"
                case .warning: statusLabel = "WARN"
                case .failed: statusLabel = "FAIL"
                case .running: statusLabel = "RUNNING"
                case .pending: statusLabel = "SKIP"
                }
                let detail = Self.sanitize(hop.detail).replacingOccurrences(of: "|", with: "\\|")
                out.append("| \(hop.title) | \(statusLabel) | \(lat) | \(detail) |")
            }
            out.append("")
        }

        appendLocalCrashReportsMarkdown(&out, reports: localReports)

        let localIds = Set(localReports.map { $0.id })
        let remoteReports = (gwRes.payload?.clientReports ?? []).filter { !localIds.contains($0.id) }
        if !remoteReports.isEmpty {
            out.append("## 网关留存的其他端近期崩溃记录（\(remoteReports.count) 条）")
            out.append("")
            for (idx, rep) in remoteReports.prefix(8).enumerated() {
                let mtLabel = rep.mainThread.map { $0 ? "主线程" : "后台线程" } ?? "未知线程"
                out.append("### \(idx + 1). [\(rep.platform)/\(rep.kind)] \(Self.sanitize(rep.title ?? rep.kind))")
                out.append("")
                out.append("- 时间：`\(rep.createdAt ?? rep.receivedAt ?? "-")` | 设备：`\(rep.device ?? "-")` | 系统：`\(rep.osVersion ?? "-")` | 线程：`\(mtLabel)` | 页面：`\(rep.screen ?? "-")`")
                out.append("")
                out.append("```text")
                out.append(Self.sanitize(rep.summary))
                out.append("```")
                if let crumbs = rep.recentLogs, !crumbs.isEmpty {
                    out.append("```text")
                    out.append(contentsOf: crumbs.map { Self.sanitize($0) })
                    out.append("```")
                }
                out.append("")
            }
        }

        appendFileTransferHighlightsMarkdown(&out, currentLogs: clientLogs, previousLogs: prevLogs)
        appendLogBlockMarkdown(&out, title: "客户端近期日志（当前会话 · \(clientLogs.count) 条）", lines: clientLogs)
        if !prevLogs.isEmpty {
            appendLogBlockMarkdown(&out, title: "上次会话尾部日志（\(prevLogs.count) 条）", lines: prevLogs)
        }

        let gwLines = (gwRes.payload?.lines ?? []).map { Self.sanitize($0) }
        let gwTotal = gwRes.payload?.totalBuffered ?? gwLines.count
        if gwRes.payload != nil {
            appendLogBlockMarkdown(&out, title: "电脑端网关近期日志（\(gwLines.count)/\(gwTotal) 条）", lines: gwLines)
        } else {
            out.append("## 电脑端网关近期日志")
            out.append("")
            out.append("_拉取失败：\(safeGwError ?? "unreachable")_")
            out.append("")
        }

        return (
            markdown: out.joined(separator: "\n"),
            hasCrashReport: !localReports.isEmpty || readSavedCrashes() != nil,
            hasGatewayLogs: !gwLines.isEmpty,
            hasRemoteClientReports: !remoteReports.isEmpty
        )
    }

    @MainActor
    public func exportFieldDiagnosticMarkdownFile(
        routeSummaryOverride: String? = nil,
        probeHops: [DiagnosticHopResult]? = nil,
        gatewayLines: Int = 120
    ) async -> FieldLogExportResult {
        let built = await buildFieldDiagnosticMarkdown(
            routeSummaryOverride: routeSummaryOverride,
            probeHops: probeHops,
            gatewayLines: gatewayLines
        )

        let stamp = Self.fileStampFormatter.string(from: Date())
        let fileName = "multigravity-diag-\(stamp).md"
        let fm = FileManager.default

        let exportDir = fm.temporaryDirectory.appendingPathComponent("DiagnosticsExport", isDirectory: true)
        try? fm.createDirectory(at: exportDir, withIntermediateDirectories: true)
        if let existing = try? fm.contentsOfDirectory(at: exportDir, includingPropertiesForKeys: [.contentModificationDateKey], options: [.skipsHiddenFiles]),
           existing.count >= 5 {
            let sorted = existing.sorted { a, b in
                let da = (try? a.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast
                let db = (try? b.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast
                return da > db
            }
            for old in sorted.dropFirst(4) {
                try? fm.removeItem(at: old)
            }
        }
        let tempFileURL = exportDir.appendingPathComponent(fileName)
        let mdData = Data(built.markdown.utf8)
        try? mdData.write(to: tempFileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])

        if let docsDir = documentsDiagnosticsDir() {
            let mirrorURL = docsDir.appendingPathComponent("latest-diagnostic.md")
            try? mdData.write(to: mirrorURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }

        return FieldLogExportResult(
            fileURL: tempFileURL,
            report: built.markdown,
            hasCrashReport: built.hasCrashReport,
            hasGatewayLogs: built.hasGatewayLogs,
            hasRemoteClientReports: built.hasRemoteClientReports
        )
    }

    @MainActor
    public func buildFieldDiagnosticReport(
        routeSummaryOverride: String? = nil,
        probeHops: [DiagnosticHopResult]? = nil,
        gatewayLines: Int = 120
    ) async -> FieldLogCopyResult {
        let built = await buildFieldDiagnosticMarkdown(
            routeSummaryOverride: routeSummaryOverride,
            probeHops: probeHops,
            gatewayLines: gatewayLines
        )
        return FieldLogCopyResult(
            report: built.markdown,
            hasCrashReport: built.hasCrashReport,
            hasGatewayLogs: built.hasGatewayLogs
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

    // MARK: - Sanitization & Device Info

    public nonisolated static func sanitize(_ raw: String) -> String {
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
        if let rx = loopbackBootSecretRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = querySecretRegex {
            s = rx.stringByReplacingMatches(in: s, range: NSRange(s.startIndex..., in: s), withTemplate: "$1<redacted>")
        }
        if let rx = fragmentSecretRegex {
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

    private static func appVersionString() -> String {
        let ver = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "?"
        let build = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "?"
        return "\(ver) (\(build))"
    }

    private static func osVersionString() -> String {
        let v = ProcessInfo.processInfo.operatingSystemVersion
        return "iOS \(v.majorVersion).\(v.minorVersion).\(v.patchVersion)"
    }

    private static func hardwareModel() -> String {
        var sysinfo = utsname()
        uname(&sysinfo)
        let data = Data(bytes: &sysinfo.machine, count: Int(_SYS_NAMELEN))
        return String(bytes: data, encoding: .ascii)?.trimmingCharacters(in: .controlCharacters) ?? "iOS"
    }
}
