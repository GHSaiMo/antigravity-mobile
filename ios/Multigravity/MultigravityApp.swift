import SwiftUI

@main
struct MultigravityApp: App {
    @UIApplicationDelegateAdaptor(MultigravityAppDelegate.self) private var appDelegate
    @Environment(\.scenePhase) private var scenePhase
    @State private var settings: AppSettings

    init() {
        DiagnosticLogStore.shared.installCrashHandler()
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
                .onAppear {
                    settings.applyAppearance()
                    ConnectionManager.shared.ensureStarted()
                    ConnectionManager.shared.setAppForeground(true)
                    ActivityManager.shared.startRemoteTokenObservers()
                    TipJarManager.shared.startObservingTransactions()
                    AppReviewManager.shared.recordActiveDayIfEligible()
                    Task { await AIAssistManager.shared.fetchStatus() }
                    Task { await TipJarManager.shared.loadProductsIfNeeded() }
                }
                .onChange(of: scenePhase) { _, newPhase in
                    if newPhase == .active {
                        settings.applyAppearance()
                        ConnectionManager.shared.ensureStarted()
                        ConnectionManager.shared.noteForegroundResume()
                        ConnectionManager.shared.setAppForeground(true)
                        AppReviewManager.shared.recordActiveDayIfEligible()
                        Task { await AIAssistManager.shared.fetchStatus() }
                        Task { await RoamingDraftSyncManager.shared.pullIncrementalIfPaired() }
                    } else if newPhase == .background {
                        ConnectionManager.shared.setAppForeground(false)
                        RoamingDraftSyncManager.shared.flushAllDirtyDraftsForBackground()
                    }
                }
        }
    }
}
