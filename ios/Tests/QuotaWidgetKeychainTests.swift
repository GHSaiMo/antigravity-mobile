// From the repo root:
// swiftc -parse-as-library -D ACTIVITY_EXTENSION ios/Multigravity/Models/QuotaWidgetShared.swift ios/Tests/QuotaWidgetKeychainTests.swift -o /tmp/mgy-quota-widget-keychain-tests && /tmp/mgy-quota-widget-keychain-tests && rm -f /tmp/mgy-quota-widget-keychain-tests

import Foundation
import os
import Security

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

private func makeTempContainer(_ name: String) -> URL {
    let dir = FileManager.default.temporaryDirectory
        .appendingPathComponent("mgy-widget-kc-tests-\(name)-\(UUID().uuidString)", isDirectory: true)
    try! FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    return dir
}

private func sampleConfig(
    deviceToken: String? = "tok-secret-001",
    e2eeKeyB64: String? = "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXowMTIzNDU=",
    cfAccessClientId: String? = "cf-client-id-secret.access",
    cfAccessClientSecret: String? = "cf-client-secret-topsecret",
    preferClaude: Bool = true,
    isDemoMode: Bool = false,
    isPaired: Bool = true
) -> QuotaWidgetEndpointConfig {
    QuotaWidgetEndpointConfig(
        candidateBaseURLs: ["https://r-relay.example.com", "http://192.168.50.10:58900"],
        deviceToken: deviceToken,
        deviceID: "dev-public-id-42",
        e2eeKeyB64: e2eeKeyB64,
        e2eeRequiredHosts: ["r-relay.example.com"],
        cfAccessOrigin: "https://custom.example.com:443",
        cfAccessClientId: cfAccessClientId,
        cfAccessClientSecret: cfAccessClientSecret,
        preferClaude: preferClaude,
        selectedBucketRaw: "claude_5h",
        paceCursorEnabled: true,
        isEmailMasked: true,
        isDemoMode: isDemoMode,
        isPaired: isPaired,
        updatedAt: Date(timeIntervalSince1970: 1_760_000_000)
    )
}

private func readRawConfigFile(in container: URL) -> (rawText: String, decoded: QuotaWidgetEndpointConfig)? {
    let url = container.appendingPathComponent(QuotaWidgetConstants.configFileName)
    guard let data = try? Data(contentsOf: url),
          let rawText = String(data: data, encoding: .utf8) else {
        return nil
    }
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .iso8601
    guard let decoded = try? decoder.decode(QuotaWidgetEndpointConfig.self, from: data) else {
        return nil
    }
    return (rawText, decoded)
}

private func writeLegacyRawConfig(_ config: QuotaWidgetEndpointConfig, to container: URL) {
    let url = container.appendingPathComponent(QuotaWidgetConstants.configFileName)
    let encoder = JSONEncoder()
    encoder.dateEncodingStrategy = .iso8601
    let data = try! encoder.encode(config)
    try! data.write(to: url, options: [.atomic])
}

/// Deterministic in-memory `QuotaWidgetSecretStore` for unit testing without requiring device Keychain entitlements.
nonisolated private final class InMemoryWidgetSecretStore: QuotaWidgetSecretStore, Sendable {
    struct State: Sendable {
        var stored: QuotaWidgetSecrets?
        var loadOverride: QuotaWidgetSecretReadResult?
        var saveOverride: QuotaWidgetSecretWriteResult?
        var deleteOverride: QuotaWidgetSecretWriteResult?
        var saveCalls: Int = 0
        var deleteCalls: Int = 0
        var loadCalls: Int = 0
    }

    private let stateLock = OSAllocatedUnfairLock(initialState: State())

    func setStored(_ secrets: QuotaWidgetSecrets?) {
        stateLock.withLock { $0.stored = secrets?.normalized }
    }

    func getStored() -> QuotaWidgetSecrets? {
        stateLock.withLock { $0.stored }
    }

    func setOverrides(
        load: QuotaWidgetSecretReadResult? = nil,
        save: QuotaWidgetSecretWriteResult? = nil,
        delete: QuotaWidgetSecretWriteResult? = nil
    ) {
        stateLock.withLock {
            $0.loadOverride = load
            $0.saveOverride = save
            $0.deleteOverride = delete
        }
    }

    func counters() -> (loads: Int, saves: Int, deletes: Int) {
        stateLock.withLock { ($0.loadCalls, $0.saveCalls, $0.deleteCalls) }
    }

    func loadSecrets() -> QuotaWidgetSecretReadResult {
        stateLock.withLock { state in
            state.loadCalls += 1
            if let override = state.loadOverride {
                return override
            }
            if let stored = state.stored {
                return .found(stored)
            }
            return .notFound
        }
    }

    func saveSecrets(_ secrets: QuotaWidgetSecrets) -> QuotaWidgetSecretWriteResult {
        stateLock.withLock { state in
            state.saveCalls += 1
            if let override = state.saveOverride {
                return override
            }
            let norm = secrets.normalized
            if norm.isEmpty {
                state.stored = nil
            } else {
                state.stored = norm
            }
            return .success
        }
    }

    func deleteSecrets() -> QuotaWidgetSecretWriteResult {
        stateLock.withLock { state in
            state.deleteCalls += 1
            if let override = state.deleteOverride {
                return override
            }
            state.stored = nil
            return .success
        }
    }
}

@main
enum QuotaWidgetKeychainTests {
    static func main() {
        testSaveConfigScrubsSecretsFromJSONAndStoresInKeychain()
        testLoadConfigPrefersKeychainSecretsOverLegacyJSON()
        testLegacyJSONUpgradeFallbackAndAutomaticMigrationOnSave()
        testSaveConfigWithEmptySecretsDeletesKeychainAndScrubsJSON()
        testClearAllDeletesKeychainSecretsAndAppGroupFiles()
        testMissingEntitlementRetainsCredentialsInJSONWithoutCrashing()
        testTransientLockedKeychainDoesNotWipeValidSecretsOrLeakToDisk()
        testBundleIDBaseAndAppIdentifierPrefixResolution()
        testUnsignedRealKeychainAdapterHandlesMissingEntitlementGracefully()
        testEntitlementsOrderingAndShareExtensionIsolation()
        print("QuotaWidgetKeychainTests passed (10/10)")
    }

    static func testSaveConfigScrubsSecretsFromJSONAndStoresInKeychain() {
        let dir = makeTempContainer("scrub")
        defer { try? FileManager.default.removeItem(at: dir) }

        let mockKC = InMemoryWidgetSecretStore()
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)
        let cfg = sampleConfig()

        store.saveConfig(cfg)

        // 1. All 4 secrets stored in shared Keychain
        assertEqual(
            mockKC.getStored(),
            QuotaWidgetSecrets(
                deviceToken: "tok-secret-001",
                e2eeKeyB64: "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXowMTIzNDU=",
                cfAccessClientId: "cf-client-id-secret.access",
                cfAccessClientSecret: "cf-client-secret-topsecret"
            ),
            "shared Keychain must receive all 4 secrets"
        )

        // 2. App Group JSON has all 4 secret fields scrubbed to nil (and raw bytes contain none of the secret values)
        guard let disk = readRawConfigFile(in: dir) else {
            assertTrue(false, "quota_widget_config.json should exist on disk")
            return
        }
        assertEqual(disk.decoded.deviceToken, nil, "deviceToken must be scrubbed from disk JSON")
        assertEqual(disk.decoded.e2eeKeyB64, nil, "e2eeKeyB64 must be scrubbed from disk JSON")
        assertEqual(disk.decoded.cfAccessClientId, nil, "cfAccessClientId must be scrubbed from disk JSON")
        assertEqual(disk.decoded.cfAccessClientSecret, nil, "cfAccessClientSecret must be scrubbed from disk JSON")
        assertFalse(disk.rawText.contains("tok-secret-001"), "raw JSON must not leak deviceToken")
        assertFalse(disk.rawText.contains("YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXowMTIzNDU="), "raw JSON must not leak e2eeKeyB64")
        assertFalse(disk.rawText.contains("cf-client-id-secret.access"), "raw JSON must not leak cfAccessClientId")
        assertFalse(disk.rawText.contains("cf-client-secret-topsecret"), "raw JSON must not leak cfAccessClientSecret")

        // 3. Non-secret metadata preserved on disk
        assertEqual(disk.decoded.candidateBaseURLs, cfg.candidateBaseURLs, "candidateBaseURLs preserved")
        assertEqual(disk.decoded.deviceID, "dev-public-id-42", "public deviceID preserved on disk")
        assertEqual(disk.decoded.cfAccessOrigin, "https://custom.example.com:443", "cfAccessOrigin preserved on disk")
        assertEqual(disk.decoded.e2eeRequiredHosts, ["r-relay.example.com"], "e2eeRequiredHosts preserved")
        assertEqual(disk.decoded.preferClaude, true, "preferClaude preserved")
        assertEqual(disk.decoded.selectedBucketRaw, "claude_5h", "selectedBucketRaw preserved")
        assertEqual(disk.decoded.isEmailMasked, true, "isEmailMasked preserved")
        assertEqual(disk.decoded.isPaired, true, "isPaired preserved")

        // 4. loadConfig() merges Keychain secrets back seamlessly
        let loaded = store.loadConfig()
        assertEqual(loaded?.deviceToken, "tok-secret-001", "loadConfig merges deviceToken from Keychain")
        assertEqual(loaded?.e2eeKeyB64, "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXowMTIzNDU=", "loadConfig merges e2eeKeyB64 from Keychain")
        assertEqual(loaded?.cfAccessClientId, "cf-client-id-secret.access", "loadConfig merges cfAccessClientId from Keychain")
        assertEqual(loaded?.cfAccessClientSecret, "cf-client-secret-topsecret", "loadConfig merges cfAccessClientSecret from Keychain")
        assertEqual(loaded?.deviceID, "dev-public-id-42", "loadConfig preserves deviceID")
    }

    static func testLoadConfigPrefersKeychainSecretsOverLegacyJSON() {
        let dir = makeTempContainer("kc-preferred")
        defer { try? FileManager.default.removeItem(at: dir) }

        let legacy = sampleConfig(
            deviceToken: "legacy-tok",
            e2eeKeyB64: "legacy-e2ee",
            cfAccessClientId: "legacy-cf-id",
            cfAccessClientSecret: "legacy-cf-secret"
        )
        writeLegacyRawConfig(legacy, to: dir)

        let mockKC = InMemoryWidgetSecretStore()
        mockKC.setStored(
            QuotaWidgetSecrets(
                deviceToken: "kc-tok",
                e2eeKeyB64: "kc-e2ee",
                cfAccessClientId: "kc-cf-id",
                cfAccessClientSecret: "kc-cf-secret"
            )
        )
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)

        let fullLoaded = store.loadConfig()
        assertEqual(fullLoaded?.deviceToken, "kc-tok", "Keychain deviceToken must take precedence over legacy JSON")
        assertEqual(fullLoaded?.e2eeKeyB64, "kc-e2ee", "Keychain e2eeKeyB64 must take precedence over legacy JSON")
        assertEqual(fullLoaded?.cfAccessClientId, "kc-cf-id", "Keychain cfAccessClientId must take precedence over legacy JSON")
        assertEqual(fullLoaded?.cfAccessClientSecret, "kc-cf-secret", "Keychain cfAccessClientSecret must take precedence over legacy JSON")

        // Partial Keychain record still prefers Keychain for present fields and falls back for missing ones.
        mockKC.setStored(
            QuotaWidgetSecrets(
                deviceToken: "kc-tok-only",
                e2eeKeyB64: nil,
                cfAccessClientId: nil,
                cfAccessClientSecret: "kc-cf-secret-only"
            )
        )
        let partialLoaded = store.loadConfig()
        assertEqual(partialLoaded?.deviceToken, "kc-tok-only", "Keychain deviceToken preferred")
        assertEqual(partialLoaded?.e2eeKeyB64, "legacy-e2ee", "legacy JSON fallback when Keychain field nil")
        assertEqual(partialLoaded?.cfAccessClientId, "legacy-cf-id", "legacy JSON fallback when Keychain field nil")
        assertEqual(partialLoaded?.cfAccessClientSecret, "kc-cf-secret-only", "Keychain cfAccessClientSecret preferred")
    }

    static func testLegacyJSONUpgradeFallbackAndAutomaticMigrationOnSave() {
        let dir = makeTempContainer("upgrade-fallback")
        defer { try? FileManager.default.removeItem(at: dir) }

        let legacy = sampleConfig(
            deviceToken: "pre-upgrade-tok",
            e2eeKeyB64: "pre-upgrade-e2ee",
            cfAccessClientId: "pre-upgrade-cf-id",
            cfAccessClientSecret: "pre-upgrade-cf-sec"
        )
        writeLegacyRawConfig(legacy, to: dir)

        let mockKC = InMemoryWidgetSecretStore()
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)

        // Before main app launches once after upgrade, Keychain has nothing (.notFound); Widget must still work.
        let beforeAppOpen = store.loadConfig()
        assertEqual(beforeAppOpen?.deviceToken, "pre-upgrade-tok", "legacy fallback must preserve deviceToken before first launch")
        assertEqual(beforeAppOpen?.e2eeKeyB64, "pre-upgrade-e2ee", "legacy fallback must preserve e2eeKeyB64 before first launch")
        assertEqual(beforeAppOpen?.cfAccessClientId, "pre-upgrade-cf-id", "legacy fallback must preserve cfAccessClientId before first launch")
        assertEqual(beforeAppOpen?.cfAccessClientSecret, "pre-upgrade-cf-sec", "legacy fallback must preserve cfAccessClientSecret before first launch")

        // Main app opens once and syncs configuration -> migrates secrets to Keychain and scrubs legacy JSON.
        store.saveConfig(legacy)
        let diskAfterMigration = readRawConfigFile(in: dir)!
        assertEqual(diskAfterMigration.decoded.deviceToken, nil, "legacy JSON deviceToken scrubbed after migration")
        assertEqual(diskAfterMigration.decoded.e2eeKeyB64, nil, "legacy JSON e2eeKeyB64 scrubbed after migration")
        assertEqual(diskAfterMigration.decoded.cfAccessClientId, nil, "legacy JSON cfAccessClientId scrubbed after migration")
        assertEqual(diskAfterMigration.decoded.cfAccessClientSecret, nil, "legacy JSON cfAccessClientSecret scrubbed after migration")
        assertFalse(diskAfterMigration.rawText.contains("pre-upgrade-tok"), "no pre-upgrade secret remains on disk")

        let afterMigration = store.loadConfig()
        assertEqual(afterMigration?.deviceToken, "pre-upgrade-tok", "migrated Keychain deviceToken readable")
        assertEqual(afterMigration?.e2eeKeyB64, "pre-upgrade-e2ee", "migrated Keychain e2eeKeyB64 readable")
        assertEqual(afterMigration?.cfAccessClientId, "pre-upgrade-cf-id", "migrated Keychain cfAccessClientId readable")
        assertEqual(afterMigration?.cfAccessClientSecret, "pre-upgrade-cf-sec", "migrated Keychain cfAccessClientSecret readable")
    }

    static func testSaveConfigWithEmptySecretsDeletesKeychainAndScrubsJSON() {
        let dir = makeTempContainer("empty-secrets")
        defer { try? FileManager.default.removeItem(at: dir) }

        let mockKC = InMemoryWidgetSecretStore()
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)

        store.saveConfig(sampleConfig())
        assertTrue(mockKC.getStored() != nil, "secrets initially stored in Keychain")

        // Transition to Demo mode / whitespace-only credentials -> must delete Keychain item and scrub JSON.
        let demoCfg = sampleConfig(
            deviceToken: "   ",
            e2eeKeyB64: "",
            cfAccessClientId: nil,
            cfAccessClientSecret: "\n\t",
            isDemoMode: true,
            isPaired: true
        )
        store.saveConfig(demoCfg)

        assertEqual(mockKC.getStored(), nil, "shared Keychain item must be deleted when all 4 secrets are nil/empty")
        assertEqual(mockKC.counters().deletes, 1, "deleteSecrets must be called once")

        let disk = readRawConfigFile(in: dir)!
        assertEqual(disk.decoded.deviceToken, nil, "disk JSON deviceToken nil")
        assertEqual(disk.decoded.e2eeKeyB64, nil, "disk JSON e2eeKeyB64 nil")
        assertEqual(disk.decoded.cfAccessClientId, nil, "disk JSON cfAccessClientId nil")
        assertEqual(disk.decoded.cfAccessClientSecret, nil, "disk JSON cfAccessClientSecret nil")
        assertEqual(disk.decoded.isDemoMode, true, "demo mode metadata preserved")

        let loaded = store.loadConfig()
        assertEqual(loaded?.deviceToken, nil, "loaded deviceToken nil after clearing")
        assertEqual(loaded?.isDemoMode, true, "loaded isDemoMode true")
    }

    static func testClearAllDeletesKeychainSecretsAndAppGroupFiles() {
        let dir = makeTempContainer("clear-all")
        defer { try? FileManager.default.removeItem(at: dir) }

        let mockKC = InMemoryWidgetSecretStore()
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)

        store.saveConfig(sampleConfig())
        store.saveSnapshot(QuotaWidgetSnapshot.demoPlaceholder())
        store.saveConversationsSnapshot(AgentConversationsWidgetSnapshot.demoPlaceholder())

        assertTrue(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.configFileName).path), "config exists before clearAll")
        assertTrue(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.snapshotFileName).path), "snapshot exists before clearAll")
        assertTrue(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.conversationsSnapshotFileName).path), "conversations snapshot exists before clearAll")
        assertTrue(mockKC.getStored() != nil, "Keychain secrets exist before clearAll")

        store.clearAll()

        assertEqual(mockKC.getStored(), nil, "clearAll must delete shared Keychain secrets")
        assertEqual(mockKC.counters().deletes, 1, "clearAll must invoke deleteSecrets")
        assertFalse(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.configFileName).path), "clearAll must remove config JSON")
        assertFalse(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.snapshotFileName).path), "clearAll must remove quota snapshot JSON")
        assertFalse(FileManager.default.fileExists(atPath: dir.appendingPathComponent(QuotaWidgetConstants.conversationsSnapshotFileName).path), "clearAll must remove conversations snapshot JSON")
        assertTrue(store.loadConfig() == nil, "loadConfig returns nil after clearAll")
    }

    static func testMissingEntitlementRetainsCredentialsInJSONWithoutCrashing() {
        let dir = makeTempContainer("missing-entitlement")
        defer { try? FileManager.default.removeItem(at: dir) }

        let mockKC = InMemoryWidgetSecretStore()
        mockKC.setOverrides(load: .missingEntitlement, save: .missingEntitlement, delete: .missingEntitlement)
        let store = QuotaWidgetStore(containerURLProvider: { dir }, secretStore: mockKC)

        store.saveConfig(sampleConfig(deviceToken: "unsigned-tok", e2eeKeyB64: "unsigned-e2ee"))

        // Unsigned fallback must NOT drop credentials when Keychain returns errSecMissingEntitlement (-34018).
        let disk = readRawConfigFile(in: dir)!
        assertEqual(disk.decoded.deviceToken, "unsigned-tok", "unsigned fallback retains deviceToken in JSON")
        assertEqual(disk.decoded.e2eeKeyB64, "unsigned-e2ee", "unsigned fallback retains e2eeKeyB64 in JSON")

        let loaded = store.loadConfig()
        assertEqual(loaded?.deviceToken, "unsigned-tok", "loadConfig recovers credentials when Keychain lacks entitlement")
        assertEqual(loaded?.e2eeKeyB64, "unsigned-e2ee", "loadConfig recovers e2ee key when Keychain lacks entitlement")

        store.clearAll()
        assertTrue(store.loadConfig() == nil, "clearAll still removes JSON files under missingEntitlement")
    }

    static func testTransientLockedKeychainDoesNotWipeValidSecretsOrLeakToDisk() {
        // Subcase A: Already migrated (Keychain has valid secrets, disk JSON is scrubbed).
        let dirA = makeTempContainer("transient-migrated")
        defer { try? FileManager.default.removeItem(at: dirA) }

        let mockA = InMemoryWidgetSecretStore()
        let storeA = QuotaWidgetStore(containerURLProvider: { dirA }, secretStore: mockA)

        storeA.saveConfig(sampleConfig(deviceToken: "valid-kc-tok", preferClaude: false))
        assertEqual(mockA.getStored()?.deviceToken, "valid-kc-tok", "Keychain stores valid token")
        assertEqual(readRawConfigFile(in: dirA)!.decoded.deviceToken, nil, "disk JSON scrubbed")

        // Simulate device locked before first unlock (errSecInteractionNotAllowed = -25308).
        mockA.setOverrides(
            load: .transientFailure(errSecInteractionNotAllowed),
            save: .transientFailure(errSecInteractionNotAllowed)
        )

        // loadConfig must not crash or wipe Keychain; metadata still available for cached snapshot rendering.
        let lockedLoad = storeA.loadConfig()
        assertEqual(lockedLoad?.isPaired, true, "metadata readable while Keychain temporarily locked")
        assertEqual(lockedLoad?.deviceToken, nil, "no plaintext secret leaked from scrubbed disk while locked")

        // saveConfig during transient error must NOT wipe valid Keychain secrets AND must NOT leak plaintext to disk!
        storeA.saveConfig(sampleConfig(deviceToken: "valid-kc-tok", preferClaude: true))
        let diskAfterTransient = readRawConfigFile(in: dirA)!
        assertEqual(diskAfterTransient.decoded.deviceToken, nil, "must NOT write plaintext secret back to disk on transient error")
        assertEqual(diskAfterTransient.decoded.e2eeKeyB64, nil, "must NOT write e2eeKeyB64 back to disk on transient error")
        assertEqual(diskAfterTransient.decoded.preferClaude, true, "non-secret metadata still updates cleanly")

        // Unlock Keychain -> valid secrets must still be intact!
        mockA.setOverrides(load: nil, save: nil, delete: nil)
        let unlockedLoad = storeA.loadConfig()
        assertEqual(unlockedLoad?.deviceToken, "valid-kc-tok", "existing Keychain secrets must survive transient lock error")
        assertEqual(unlockedLoad?.preferClaude, true, "metadata update preserved")

        // Subcase B: Unmigrated legacy JSON hitting transient error during first migration.
        let dirB = makeTempContainer("transient-legacy")
        defer { try? FileManager.default.removeItem(at: dirB) }
        writeLegacyRawConfig(sampleConfig(deviceToken: "legacy-must-survive", preferClaude: false), to: dirB)

        let mockB = InMemoryWidgetSecretStore()
        mockB.setOverrides(save: .transientFailure(errSecInteractionNotAllowed))
        let storeB = QuotaWidgetStore(containerURLProvider: { dirB }, secretStore: mockB)

        storeB.saveConfig(sampleConfig(deviceToken: "legacy-must-survive", preferClaude: true))
        let diskB = readRawConfigFile(in: dirB)!
        assertEqual(diskB.decoded.deviceToken, "legacy-must-survive", "must NOT scrub legacy JSON before Keychain write succeeds")
        assertEqual(diskB.decoded.preferClaude, true, "metadata still updates on unmigrated transient error")
    }

    static func testBundleIDBaseAndAppIdentifierPrefixResolution() {
        assertEqual(
            QuotaWidgetConstants.resolveBundleIDBase(
                bundleIdentifier: "com.ghsaimo.antigravity",
                appGroupID: "group.com.ghsaimo.antigravity"
            ),
            "com.ghsaimo.antigravity",
            "main app bundleID resolves directly"
        )
        assertEqual(
            QuotaWidgetConstants.resolveBundleIDBase(
                bundleIdentifier: "com.ghsaimo.antigravity.ActivityExtension",
                appGroupID: "group.com.ghsaimo.antigravity"
            ),
            "com.ghsaimo.antigravity",
            "ActivityExtension suffix stripped"
        )
        assertEqual(
            QuotaWidgetConstants.resolveBundleIDBase(
                bundleIdentifier: "com.ghsaimo.antigravity.ShareExtension",
                appGroupID: "group.com.ghsaimo.antigravity"
            ),
            "com.ghsaimo.antigravity",
            "ShareExtension suffix stripped"
        )
        assertEqual(
            QuotaWidgetConstants.resolveBundleIDBase(
                bundleIdentifier: "org.myfork.mgy.ActivityExtension",
                appGroupID: "group.org.myfork.mgy"
            ),
            "org.myfork.mgy",
            "fork ActivityExtension strips cleanly without hardcoded IDs"
        )
        assertEqual(
            QuotaWidgetConstants.resolveBundleIDBase(
                bundleIdentifier: nil,
                appGroupID: "group.org.myfork.mgy"
            ),
            "org.myfork.mgy",
            "nil bundleIdentifier falls back to appGroupID"
        )

        // Prefix extraction (zero hardcoded Team IDs)
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "ABCDE12345.org.myfork.mgy",
                bundleIdentifier: "org.myfork.mgy",
                bundleIDBase: "org.myfork.mgy"
            ),
            "ABCDE12345.",
            "extracts fork Team ID prefix from main app default access group"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "ABCDE12345.org.myfork.mgy.ActivityExtension",
                bundleIdentifier: "org.myfork.mgy.ActivityExtension",
                bundleIDBase: "org.myfork.mgy"
            ),
            "ABCDE12345.",
            "extracts fork Team ID prefix from ActivityExtension default access group"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "ABCDE12345.org.myfork.mgy.widget-shared",
                bundleIdentifier: "org.myfork.mgy.ActivityExtension",
                bundleIDBase: "org.myfork.mgy"
            ),
            "ABCDE12345.",
            "extracts Team ID prefix from shared access group"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "org.myfork.mgy",
                bundleIdentifier: "org.myfork.mgy",
                bundleIDBase: "org.myfork.mgy"
            ),
            "",
            "ad-hoc simulator access group with no team prefix yields empty prefix"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "org.myfork.mgy.ActivityExtension",
                bundleIdentifier: nil,
                bundleIDBase: "org.myfork.mgy"
            ),
            "",
            "ad-hoc extension access group without team prefix yields empty prefix"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "test",
                bundleIdentifier: "org.myfork.mgy",
                bundleIDBase: "org.myfork.mgy"
            ),
            nil,
            "rejects unentitled simulator placeholder access group"
        )
        assertEqual(
            KeychainQuotaWidgetSecretStore.extractAppIdentifierPrefix(
                fromAccessGroup: "com.apple.token",
                bundleIdentifier: "org.myfork.mgy",
                bundleIDBase: "org.myfork.mgy"
            ),
            nil,
            "rejects unrelated system access group"
        )
    }

    static func testUnsignedRealKeychainAdapterHandlesMissingEntitlementGracefully() {
        let realStore = KeychainQuotaWidgetSecretStore(
            serviceName: "com.multigravity.test.unsigned.secrets",
            accountName: "endpoint_secrets_test",
            bundleIDBase: "org.test.unsigned.mgy",
            bundleIdentifier: "org.test.unsigned.mgy"
        )
        assertEqual(realStore.loadSecrets(), .missingEntitlement, "unsigned CLI loadSecrets returns .missingEntitlement")
        assertEqual(
            realStore.saveSecrets(QuotaWidgetSecrets(deviceToken: "tok")),
            .missingEntitlement,
            "unsigned CLI saveSecrets returns .missingEntitlement"
        )
        assertEqual(realStore.deleteSecrets(), .missingEntitlement, "unsigned CLI deleteSecrets returns .missingEntitlement")
    }

    static func testEntitlementsOrderingAndShareExtensionIsolation() {
        let fm = FileManager.default
        let cwd = URL(fileURLWithPath: fm.currentDirectoryPath, isDirectory: true)
        let appEnt = cwd.appendingPathComponent("ios/Multigravity/Multigravity.entitlements")
        let actEnt = cwd.appendingPathComponent("ios/ActivityExtension/ActivityExtension.entitlements")
        let shareEnt = cwd.appendingPathComponent("ios/ShareExtension/ShareExtension.entitlements")
        let symlinkPath = cwd.appendingPathComponent("ios/ActivityExtension/QuotaWidgetShared.swift").path

        guard fm.fileExists(atPath: appEnt.path) else {
            return
        }

        let expectedGroups = [
            "$(AppIdentifierPrefix)$(PRODUCT_BUNDLE_IDENTIFIER)",
            "$(AppIdentifierPrefix)$(APP_BUNDLE_ID_BASE).widget-shared",
        ]

        func readPlistDict(_ url: URL) -> [String: Any] {
            let data = try! Data(contentsOf: url)
            return try! PropertyListSerialization.propertyList(from: data, options: [], format: nil) as! [String: Any]
        }

        let appGroups = readPlistDict(appEnt)["keychain-access-groups"] as? [String]
        assertEqual(appGroups, expectedGroups, "Multigravity.entitlements must list PRODUCT_BUNDLE_IDENTIFIER FIRST and widget-shared SECOND")

        let actGroups = readPlistDict(actEnt)["keychain-access-groups"] as? [String]
        assertEqual(actGroups, expectedGroups, "ActivityExtension.entitlements must list PRODUCT_BUNDLE_IDENTIFIER FIRST and widget-shared SECOND")

        let shareGroups = readPlistDict(shareEnt)["keychain-access-groups"]
        assertTrue(shareGroups == nil, "ShareExtension.entitlements must NOT include keychain-access-groups")

        let dest = try? fm.destinationOfSymbolicLink(atPath: symlinkPath)
        assertEqual(dest, "../Multigravity/Models/QuotaWidgetShared.swift", "ActivityExtension/QuotaWidgetShared.swift symlink must stay intact")
    }
}
