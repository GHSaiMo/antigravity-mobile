import SwiftUI

@main
struct MultigravityApp: App {
    @UIApplicationDelegateAdaptor(MultigravityAppDelegate.self) private var appDelegate
    @Environment(\.scenePhase) private var scenePhase
    @State private var settings: AppSettings

    init() {
        DiagnosticLogStore.shared.installCrashHandler()
        NavigationPopWorkaround.installUIKitTransitionGuardIfNeeded()
        #if DEBUG
        if ProcessInfo.processInfo.arguments.contains("-chaosReset") {
            AppSettings.shared.unpair()
        }
        #endif
        // Bootstrap multi-gateway profile store FIRST so KeychainHelper.activeProfileId and
        // isolated cache namespaces are aligned BEFORE AppSettings.shared initializes.
        let store = GatewayProfileStore.shared
        if let active = store.activeProfile {
            CacheManager.shared.switchStorageNamespace(active.storageNamespace)
            ProjectCacheManager.shared.switchStorageNamespace(active.storageNamespace)
            DocumentCacheManager.shared.switchStorageNamespace(active.storageNamespace)
            WeChatArchiveCacheManager.shared.switchStorageNamespace(active.storageNamespace)
            DraftFileStore.shared.switchStorageNamespace(active.storageNamespace)
            RoamingDraftSyncManager.shared.switchStorageNamespace(active.storageNamespace)
            E2EECrypto.shared.resetForGatewaySwitch(requiredHosts: active.e2eeRequiredHosts)
        }
        let appSettings = AppSettings.shared
        if let active = store.activeProfile, !appSettings.isDemoMode {
            appSettings.applyProfile(active)
            appSettings.syncWidgetConfiguration(reloadWidget: false)
        }
        _settings = State(initialValue: appSettings)
        let memoryCapacity = 50 * 1024 * 1024 // 50 MB
        let diskCapacity = 200 * 1024 * 1024  // 200 MB
        URLCache.shared = URLCache(
            memoryCapacity: memoryCapacity,
            diskCapacity: diskCapacity,
            diskPath: "multigravity_url_cache"
        )
        ShareInbox.shared.cleanupStale()
        DispatchQueue.global(qos: .utility).async {
            CacheManager.shared.pruneRollingCaches()
        }
    }

    var body: some Scene {
        WindowGroup {
            ConversationListView()
                .tint(.indigo)
                .environment(\.layoutDirection, settings.isRTLLanguage ? .rightToLeft : .leftToRight)
                .applyingRTLWesternDigitsLocale(settings.rtlWesternDigitsLocale)
                .onAppear {
                    NavigationPopWorkaround.installUIKitTransitionGuardIfNeeded()
                    settings.applyAppearance()
                    DiagnosticLogStore.shared.markDidBecomeActive()
                    ConnectionManager.shared.ensureStarted()
                    ConnectionManager.shared.setAppForeground(true)
                    ActivityManager.shared.startRemoteTokenObservers()
                    TipJarManager.shared.startObservingTransactions()
                    AppReviewManager.shared.recordActiveDayIfEligible()
                    Task { await AIAssistManager.shared.fetchStatus() }
                    Task { await TipJarManager.shared.loadProductsIfNeeded() }
                    #if DEBUG
                    Self.applyChaosAutoPairIfRequested()
                    #endif
                }
                .onChange(of: scenePhase) { _, newPhase in
                    if newPhase == .active {
                        settings.applyAppearance()
                        DiagnosticLogStore.shared.markDidBecomeActive()
                        ConnectionManager.shared.ensureStarted()
                        ConnectionManager.shared.noteForegroundResume()
                        ConnectionManager.shared.setAppForeground(true)
                        AppReviewManager.shared.recordActiveDayIfEligible()
                        Task { await AIAssistManager.shared.fetchStatus() }
                        Task { await RoamingDraftSyncManager.shared.pullIncrementalIfPaired() }
                    } else if newPhase == .background {
                        DiagnosticLogStore.shared.markDidEnterBackground()
                        ConnectionManager.shared.setAppForeground(false)
                        RoamingDraftSyncManager.shared.flushAllDirtyDraftsForBackground()
                    }
                }
        }
    }

    #if DEBUG
    private static var didTriggerChaosAutoPair = false

    private static func logChaosAutoPair(_ message: String) {
        let line = "[ChaosAutoPair] \(ISO8601DateFormatter().string(from: Date())) \(message)\n"
        print(line, terminator: "")
        let path = "/tmp/mgy-ios-autopair.log"
        if let data = line.data(using: .utf8) {
            if FileManager.default.fileExists(atPath: path),
               let fh = FileHandle(forWritingAtPath: path) {
                fh.seekToEndOfFile()
                fh.write(data)
                try? fh.close()
            } else {
                try? data.write(to: URL(fileURLWithPath: path))
            }
        }
    }

    @MainActor
    private static func applyChaosAutoPairIfRequested() {
        guard !didTriggerChaosAutoPair else { return }
        let args = ProcessInfo.processInfo.arguments
        guard let urlIdx = args.firstIndex(of: "-chaosPairURL"),
              urlIdx + 1 < args.count else {
            return
        }
        let rawURL = args[urlIdx + 1].trimmingCharacters(in: .whitespacesAndNewlines)
        guard !rawURL.isEmpty else { return }
        didTriggerChaosAutoPair = true

        var code = "CHAOS-000000"
        if let codeIdx = args.firstIndex(of: "-chaosPairCode"), codeIdx + 1 < args.count {
            let trimmed = args[codeIdx + 1].trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty { code = trimmed }
        }
        let info = PairingInfo.fromManualInput(
            rawHost: rawURL,
            rawPort: 58999,
            rawCode: code,
            ssl: rawURL.lowercased().hasPrefix("https://")
        )
        logChaosAutoPair("start url=\(rawURL) parsed=\(info.serverBaseURL) wifi=\(NetworkStatus.shared.isWifi) cell=\(NetworkStatus.shared.isCellular) avoidLan=\(NetworkStatus.shared.strictlyAvoidLan)")
        if info.host == "127.0.0.1" || info.host.lowercased() == "localhost" || info.host == "::1" {
            NetworkStatus.shared.isConnected = true
            NetworkStatus.shared.isWifi = true
            NetworkStatus.shared.isCellular = false
        }
        let targetNorm = info.serverBaseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
        let currentNorm = AppSettings.shared.serverURL?.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
        if AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode && currentNorm == targetNorm {
            logChaosAutoPair("already paired to \(info.serverBaseURL), skipping redundant re-pair")
            return
        }
        Task {
            for attempt in 1...3 {
                do {
                    if info.host == "127.0.0.1" || info.host.lowercased() == "localhost" || info.host == "::1" {
                        NetworkStatus.shared.isConnected = true
                        NetworkStatus.shared.isWifi = true
                        NetworkStatus.shared.isCellular = false
                    }
                    let res = try await PairingService.shared.pair(with: info)
                    logChaosAutoPair("success attempt=\(attempt) deviceId=\(res.deviceId)")
                    await MainActor.run {
                        if !AppSettings.shared.isPaired {
                            AppSettings.shared.refreshPairedState()
                        }
                        ConnectionManager.shared.ensureStarted()
                    }
                    // Yield past the initial OnboardingGuideView -> NavigationStack mount pass before
                    // broadcasting `.networkRoutingPreferenceChanged` so list loading & compat refresh
                    // never collide with NavigationRequestObserver on the first paired frame.
                    try? await Task.sleep(nanoseconds: 120_000_000)
                    await MainActor.run {
                        NotificationCenter.default.post(name: .networkRoutingPreferenceChanged, object: nil)
                    }
                    return
                } catch {
                    logChaosAutoPair("attempt=\(attempt) failed: \(error.localizedDescription)")
                    try? await Task.sleep(nanoseconds: 500_000_000)
                }
            }
        }
    }
    #endif
}

private struct ApplyingRTLWesternDigitsLocaleModifier: ViewModifier {
    let locale: Locale?

    func body(content: Content) -> some View {
        if let locale {
            content.environment(\.locale, locale)
        } else {
            content
        }
    }
}

public extension View {
    /// Forces Western ASCII digits (`0-9`) across all SwiftUI `Text` interpolations when an RTL
    /// locale (`ar` / `he`) is active while preserving that locale's translations, leaving all
    /// 18 LTR locales completely untouched.
    func applyingRTLWesternDigitsLocale(_ locale: Locale?) -> some View {
        modifier(ApplyingRTLWesternDigitsLocaleModifier(locale: locale))
    }
}

/// Direction-aware rotating accordion chevron that points inward (`>` in LTR, `<` in RTL)
/// when collapsed and smoothly rotates down (`v`) when expanded without double-flipping.
public struct AccordionChevronImage: View {
    public let isExpanded: Bool
    public var size: CGFloat = 10
    public var weight: Font.Weight = .semibold

    public init(isExpanded: Bool, size: CGFloat = 10, weight: Font.Weight = .semibold) {
        self.isExpanded = isExpanded
        self.size = size
        self.weight = weight
    }

    public var body: some View {
        Image(systemName: "chevron.down")
            .font(.system(size: size, weight: weight))
            .rotationEffect(.degrees(isExpanded ? 0 : -90))
    }
}
