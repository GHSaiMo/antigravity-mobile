import Foundation
import os
import Security

/// KeychainHelper provides secure storage for sensitive gateway credentials using iOS Keychain.
/// Supports per-gateway profile namespaces while remaining 100% backward-compatible with legacy single-gateway keys.
public nonisolated final class KeychainHelper: Sendable {
    public static let shared = KeychainHelper()
    
    private let serviceName = "com.antigravity.mobile.auth"
    private let memoryCache = OSAllocatedUnfairLock(initialState: [String: String?]())
    private let ioLock = NSLock()
    private let activeProfileLock = OSAllocatedUnfairLock(initialState: Optional<String>.none)
    
    private init() {}
    
    public enum Key: String {
        case deviceToken = "antigravity.device_token"
        case deviceID = "antigravity.device_id"
        case e2eeKey = "antigravity.e2ee_key"
        case cfAccessClientId = "antigravity.cf_access_client_id"
        case cfAccessClientSecret = "antigravity.cf_access_client_secret"
    }

    public func setActiveProfileId(_ profileId: String?) {
        activeProfileLock.withLock { $0 = profileId }
    }

    public var activeProfileId: String? {
        activeProfileLock.withLock { $0 }
    }

    private func storageAccount(for key: Key, profileId: String?) -> String {
        guard let pid = profileId?.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty else {
            return key.rawValue
        }
        return "p.\(pid).\(key.rawValue)"
    }
    
    /// Saves or updates a string value in the Keychain for the active gateway profile (or legacy unscoped slot).
    @discardableResult
    public func save(key: Key, value: String) -> Bool {
        let pid = activeProfileId
        if let pid, !pid.isEmpty {
            return save(key: key, value: value, profileId: pid)
        }
        return saveRaw(account: key.rawValue, value: value)
    }

    /// Saves or updates a string value in the Keychain scoped explicitly to `profileId`.
    @discardableResult
    public func save(key: Key, value: String, profileId: String) -> Bool {
        let account = storageAccount(for: key, profileId: profileId)
        let ok = saveRaw(account: account, value: value)
        // Keep legacy key mirrored for legacy_primary profile so downgrade/migration never loses credentials.
        if profileId == "legacy_primary" {
            _ = saveRaw(account: key.rawValue, value: value)
        }
        return ok
    }
    
    /// Reads a string value from the Keychain for the active gateway profile (with automatic legacy fallback).
    public func read(key: Key) -> String? {
        let pid = activeProfileId
        if let pid, !pid.isEmpty {
            if let scoped = read(key: key, profileId: pid) {
                return scoped
            }
            if pid == "legacy_primary" {
                return readRaw(account: key.rawValue)
            }
            return nil
        }
        return readRaw(account: key.rawValue)
    }

    /// Reads a string value scoped explicitly to `profileId`.
    public func read(key: Key, profileId: String) -> String? {
        let account = storageAccount(for: key, profileId: profileId)
        if let val = readRaw(account: account) {
            return val
        }
        if profileId == "legacy_primary" {
            return readRaw(account: key.rawValue)
        }
        return nil
    }

    /// Reads the legacy unscoped Keychain slot directly (used during first-time single->multi migration).
    public func readLegacy(key: Key) -> String? {
        readRaw(account: key.rawValue)
    }
    
    /// Deletes a key from the active profile slot (and legacy slot if active is `legacy_primary` or nil).
    @discardableResult
    public func delete(key: Key) -> Bool {
        let pid = activeProfileId
        if let pid, !pid.isEmpty {
            return delete(key: key, profileId: pid)
        }
        return deleteRaw(account: key.rawValue)
    }

    @discardableResult
    public func delete(key: Key, profileId: String) -> Bool {
        let ok = deleteRaw(account: storageAccount(for: key, profileId: profileId))
        if profileId == "legacy_primary" {
            _ = deleteRaw(account: key.rawValue)
        }
        return ok
    }

    /// Deletes all credentials scoped to a specific gateway profile.
    public func clear(profileId: String) {
        _ = delete(key: .deviceToken, profileId: profileId)
        _ = delete(key: .deviceID, profileId: profileId)
        _ = delete(key: .e2eeKey, profileId: profileId)
        _ = delete(key: .cfAccessClientId, profileId: profileId)
        _ = delete(key: .cfAccessClientSecret, profileId: profileId)
    }

    /// Deletes legacy unscoped credentials.
    public func clearLegacy() {
        _ = deleteRaw(account: Key.deviceToken.rawValue)
        _ = deleteRaw(account: Key.deviceID.rawValue)
        _ = deleteRaw(account: Key.e2eeKey.rawValue)
        _ = deleteRaw(account: Key.cfAccessClientId.rawValue)
        _ = deleteRaw(account: Key.cfAccessClientSecret.rawValue)
    }
    
    /// Deletes all credentials associated with the active profile.
    public func clearAll() {
        delete(key: .deviceToken)
        delete(key: .deviceID)
        delete(key: .e2eeKey)
        delete(key: .cfAccessClientId)
        delete(key: .cfAccessClientSecret)
    }

    private func saveRaw(account: String, value: String) -> Bool {
        guard let data = value.data(using: .utf8) else { return false }
        ioLock.lock()
        defer { ioLock.unlock() }
        let (ok, invalidatedExisting) = save(key: account, data: data)
        if ok {
            memoryCache.withLock { $0[account] = .some(value) }
        } else if invalidatedExisting {
            memoryCache.withLock { _ = $0.removeValue(forKey: account) }
        }
        return ok
    }

    private func readRaw(account: String) -> String? {
        if let cached = memoryCache.withLock({ $0[account] }) {
            return cached
        }
        ioLock.lock()
        defer { ioLock.unlock() }
        if let cached = memoryCache.withLock({ $0[account] }) {
            return cached
        }
        let (data, status) = readWithStatus(key: account)
        if status == errSecSuccess, let data {
            let val = String(data: data, encoding: .utf8)
            memoryCache.withLock { $0[account] = .some(val) }
            return val
        }
        if status == errSecItemNotFound {
            memoryCache.withLock { $0[account] = .some(nil) }
        }
        // Do not poison memoryCache on transient errors (e.g. errSecInteractionNotAllowed before first unlock).
        return nil
    }

    private func deleteRaw(account: String) -> Bool {
        ioLock.lock()
        defer { ioLock.unlock() }
        let ok = delete(key: account)
        if ok {
            memoryCache.withLock { $0[account] = .some(nil) }
        } else {
            memoryCache.withLock { _ = $0.removeValue(forKey: account) }
        }
        return ok
    }
    
    // MARK: - Internal SecItem primitives
    
    private func save(key: String, data: Data) -> (ok: Bool, invalidatedExisting: Bool) {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: key
        ]
        let attributesToUpdate: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]
        let updateStatus = SecItemUpdate(query as CFDictionary, attributesToUpdate as CFDictionary)
        if updateStatus == errSecSuccess {
            return (true, false)
        }
        if updateStatus == errSecItemNotFound {
            var insertQuery = query
            insertQuery[kSecValueData as String] = data
            insertQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            return (SecItemAdd(insertQuery as CFDictionary, nil) == errSecSuccess, false)
        }
        // Never delete existing credentials on transient lock/interaction errors (e.g. pre-first-unlock).
        if updateStatus == errSecInteractionNotAllowed
            || updateStatus == errSecAuthFailed
            || updateStatus == errSecUserCanceled {
            return (false, false)
        }
        // Fallback when accessibility attributes prevent in-place SecItemUpdate on an existing item.
        _ = SecItemDelete(query as CFDictionary)
        var insertQuery = query
        insertQuery[kSecValueData as String] = data
        insertQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        let added = SecItemAdd(insertQuery as CFDictionary, nil) == errSecSuccess
        return (added, !added)
    }
    
    private func readWithStatus(key: String) -> (Data?, OSStatus) {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: key,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        
        var result: AnyObject?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecSuccess, let data = result as? Data {
            return (data, status)
        }
        return (nil, status)
    }
    
    private func delete(key: String) -> Bool {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: key
        ]
        let status = SecItemDelete(query as CFDictionary)
        return status == errSecSuccess || status == errSecItemNotFound
    }
}
