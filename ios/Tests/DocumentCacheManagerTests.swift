// From the repo root:
// swiftc ios/Multigravity/Services/LocalFileLinkRouter.swift ios/Multigravity/Services/DocumentCacheManager.swift ios/Tests/DocumentCacheManagerTests.swift -o /tmp/document-cache-manager-tests && /tmp/document-cache-manager-tests && rm -f /tmp/document-cache-manager-tests

import Foundation

// Standalone fixture stubs so DocumentCacheManager.swift compiles without the full UIKit target.
public struct FileContentResponse: Codable, Sendable {
    public let uri: String
    public let filename: String
    public let content: String
    public let summary: String?
    public let requestFeedback: Bool?
    public let userFacing: Bool?
}

public final class WeChatArchiveCacheManager: @unchecked Sendable {
    public static let shared = WeChatArchiveCacheManager()
    public func clearCache() {}
}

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

private func makeTempDir(_ name: String) -> URL {
    let dir = FileManager.default.temporaryDirectory
        .appendingPathComponent("mgy-doc-cache-tests-\(name)-\(UUID().uuidString)", isDirectory: true)
    try! FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    return dir
}

private func writeTempFile(in dir: URL, name: String, byteCount: Int, byte: UInt8 = 0x41) -> URL {
    let url = dir.appendingPathComponent(name)
    try! Data(repeating: byte, count: byteCount).write(to: url)
    return url
}

@main
enum DocumentCacheManagerTests {
    static func main() {
        testSingleOversizedFileSurvivesImmediateSaveAndPrune()
        testOversizedSaveEvictsUnprotectedOlderFilesWhilePreservingNewFile()
        testActiveLeasePreventsEvictionEvenWithoutGraceAndAllowsEvictionAfterRelease()
        testActiveLeaseProtectsExpiredFileFromTTLPrune()
        testUpdateCachedMetadataRefreshesGraceAndMtime()
        testConfiguredDiskBudgetReadsMediaCacheMaxMBWithFloor()
        print("DocumentCacheManagerTests passed")
    }

    /// Regression for GitHub Issue #185: saving a single file larger than maxDiskBytes
    /// must NOT immediately delete itself on the async prune triggered by saveToCache().
    static func testSingleOversizedFileSurvivesImmediateSaveAndPrune() {
        let root = makeTempDir("single-oversized")
        defer { try? FileManager.default.removeItem(at: root) }
        let staging = makeTempDir("single-oversized-src")
        defer { try? FileManager.default.removeItem(at: staging) }

        let mgr = DocumentCacheManager(
            baseDirectory: root,
            maxDiskBytesProvider: { 32 * 1024 },
            recentSaveGraceSeconds: 300
        )

        let src = writeTempFile(in: staging, name: "big_video.mp4", byteCount: 80 * 1024)
        let saved = try! mgr.saveToCache(
            from: src,
            for: "/Users/test/Movies/big_video.mp4",
            fileName: "big_video.mp4",
            cascadeId: "cid-185",
            etag: "\"v1\""
        )
        // Drain pruneQueue synchronously to simulate the async prune completing immediately.
        mgr.pruneDiskCacheSynchronously()

        assertTrue(FileManager.default.fileExists(atPath: saved.path), "oversized newly saved video must survive immediate prune")
        let hit = mgr.getCachedDocument(for: "/Users/test/Movies/big_video.mp4", fileName: "big_video.mp4", cascadeId: "cid-185")
        assertEqual(hit?.url.lastPathComponent, saved.lastPathComponent, "getCachedDocument should still hit newly saved oversized file")
        assertEqual(hit?.etag, "\"v1\"", "sidecar metadata should survive alongside oversized file")
    }

    /// When saving an oversized file, older unprotected files should still be evicted to reclaim space,
    /// while the newly saved file remains intact.
    static func testOversizedSaveEvictsUnprotectedOlderFilesWhilePreservingNewFile() {
        let root = makeTempDir("evict-older")
        defer { try? FileManager.default.removeItem(at: root) }
        let staging = makeTempDir("evict-older-src")
        defer { try? FileManager.default.removeItem(at: staging) }

        let mgr = DocumentCacheManager(
            baseDirectory: root,
            maxDiskBytesProvider: { 32 * 1024 },
            recentSaveGraceSeconds: 0 // disable grace so old file is immediately evictable
        )

        let oldSrc = writeTempFile(in: staging, name: "old.pdf", byteCount: 20 * 1024, byte: 0x31)
        let oldSaved = try! mgr.saveToCache(from: oldSrc, for: "/Users/test/old.pdf", fileName: "old.pdf", cascadeId: "c1")
        let olderDate = Date().addingTimeInterval(-3600)
        try? FileManager.default.setAttributes([.modificationDate: olderDate], ofItemAtPath: oldSaved.path)

        let bigSrc = writeTempFile(in: staging, name: "huge.mp4", byteCount: 64 * 1024, byte: 0x32)
        let bigSaved = try! mgr.saveToCache(from: bigSrc, for: "/Users/test/huge.mp4", fileName: "huge.mp4", cascadeId: "c1")
        mgr.pruneDiskCacheSynchronously(protecting: bigSaved)

        assertFalse(FileManager.default.fileExists(atPath: oldSaved.path), "unprotected older file should be evicted when over budget")
        assertTrue(FileManager.default.fileExists(atPath: bigSaved.path), "newly saved oversized file must be preserved")
    }

    /// Active preview/export lease refcounting protects an over-budget file even after the grace window expires,
    /// and permits cleanup once all leases are released.
    static func testActiveLeasePreventsEvictionEvenWithoutGraceAndAllowsEvictionAfterRelease() {
        let root = makeTempDir("active-lease")
        defer { try? FileManager.default.removeItem(at: root) }
        let staging = makeTempDir("active-lease-src")
        defer { try? FileManager.default.removeItem(at: staging) }

        let mgr = DocumentCacheManager(
            baseDirectory: root,
            maxDiskBytesProvider: { 16 * 1024 },
            recentSaveGraceSeconds: 0
        )

        let src = writeTempFile(in: staging, name: "previewing.mp4", byteCount: 48 * 1024)
        let saved = try! mgr.saveToCache(from: src, for: "/Users/test/previewing.mp4", fileName: "previewing.mp4", cascadeId: "c2")

        // Retain twice (e.g. preview sheet + export)
        mgr.retainActiveURL(saved)
        mgr.retainActiveURL(saved)
        mgr.pruneDiskCacheSynchronously()
        assertTrue(FileManager.default.fileExists(atPath: saved.path), "active retained file must survive pruneDiskCache")

        // Release once: still 1 active lease
        mgr.releaseActiveURL(saved)
        mgr.pruneDiskCacheSynchronously()
        assertTrue(FileManager.default.fileExists(atPath: saved.path), "file with remaining lease count must survive pruneDiskCache")

        // Release final lease: now eligible for normal over-budget cleanup
        mgr.releaseActiveURL(saved)
        mgr.pruneDiskCacheSynchronously()
        assertFalse(FileManager.default.fileExists(atPath: saved.path), "released over-budget file with expired grace should be evicted on maintenance prune")
    }

    /// Even a file older than the 7-day TTL must not be unlinked while actively held open in preview.
    static func testActiveLeaseProtectsExpiredFileFromTTLPrune() {
        let root = makeTempDir("ttl-lease")
        defer { try? FileManager.default.removeItem(at: root) }
        let staging = makeTempDir("ttl-lease-src")
        defer { try? FileManager.default.removeItem(at: staging) }

        let mgr = DocumentCacheManager(
            baseDirectory: root,
            maxDiskBytesProvider: { 1024 * 1024 },
            recentSaveGraceSeconds: 0
        )

        let src = writeTempFile(in: staging, name: "aged.mp4", byteCount: 8 * 1024)
        let saved = try! mgr.saveToCache(from: src, for: "/Users/test/aged.mp4", fileName: "aged.mp4", cascadeId: "c3")
        let tenDaysAgo = Date().addingTimeInterval(-10 * 24 * 3600)
        try? FileManager.default.setAttributes([.modificationDate: tenDaysAgo], ofItemAtPath: saved.path)

        mgr.retainActiveURL(saved)
        mgr.pruneDiskCacheSynchronously()
        assertTrue(FileManager.default.fileExists(atPath: saved.path), "active lease must protect even >7d file while open")

        mgr.releaseActiveURL(saved)
        mgr.pruneDiskCacheSynchronously()
        assertFalse(FileManager.default.fileExists(atPath: saved.path), "expired file should be cleaned after lease release")
    }

    /// 304 Not Modified metadata refresh should touch mtime and protect the reopened file during grace window.
    static func testUpdateCachedMetadataRefreshesGraceAndMtime() {
        let root = makeTempDir("meta-refresh")
        defer { try? FileManager.default.removeItem(at: root) }
        let staging = makeTempDir("meta-refresh-src")
        defer { try? FileManager.default.removeItem(at: staging) }

        let mgr = DocumentCacheManager(
            baseDirectory: root,
            maxDiskBytesProvider: { 16 * 1024 },
            recentSaveGraceSeconds: 300
        )

        let src = writeTempFile(in: staging, name: "revalidated.mp4", byteCount: 40 * 1024)
        let saved = try! mgr.saveToCache(from: src, for: "/Users/test/revalidated.mp4", fileName: "revalidated.mp4", cascadeId: "c4", etag: "\"e1\"")
        let tenDaysAgo = Date().addingTimeInterval(-10 * 24 * 3600)
        try? FileManager.default.setAttributes([.modificationDate: tenDaysAgo], ofItemAtPath: saved.path)

        mgr.updateCachedMetadata(for: saved, etag: "\"e2\"", fileName: "revalidated.mp4")
        mgr.pruneDiskCacheSynchronously()

        assertTrue(FileManager.default.fileExists(atPath: saved.path), "304-revalidated file must survive prune")
        let hit = mgr.getCachedDocument(for: "/Users/test/revalidated.mp4", fileName: "revalidated.mp4", cascadeId: "c4")
        assertEqual(hit?.etag, "\"e2\"", "updated ETag should persist")
    }

    /// Verify DocumentCacheManager honors antigravity.media_cache_max_mb with 1 GiB default and 256 MiB floor.
    static func testConfiguredDiskBudgetReadsMediaCacheMaxMBWithFloor() {
        let suiteName = "com.multigravity.tests.doccache.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defer { defaults.removePersistentDomain(forName: suiteName) }

        // Unset -> 1 GiB default (aligned with AppSettings.mediaCacheMaxMB default)
        assertEqual(
            DocumentCacheManager.configuredDiskBudgetBytes(userDefaults: defaults),
            1024 * 1024 * 1024,
            "unset media_cache_max_mb should default to 1 GiB"
        )

        // 2048 MB -> 2 GiB
        defaults.set(2048, forKey: "antigravity.media_cache_max_mb")
        assertEqual(
            DocumentCacheManager.configuredDiskBudgetBytes(userDefaults: defaults),
            2048 * 1024 * 1024,
            "2048 MB setting should resolve to 2 GiB"
        )

        // 128 MB (< 256 MiB floor) -> clamped to 256 MiB floor
        defaults.set(128, forKey: "antigravity.media_cache_max_mb")
        assertEqual(
            DocumentCacheManager.configuredDiskBudgetBytes(userDefaults: defaults),
            256 * 1024 * 1024,
            "values below 256 MB should clamp to 256 MiB floor"
        )

        // Out-of-range (e.g. 99999) -> fallback to 1 GiB default
        defaults.set(99999, forKey: "antigravity.media_cache_max_mb")
        assertEqual(
            DocumentCacheManager.configuredDiskBudgetBytes(userDefaults: defaults),
            1024 * 1024 * 1024,
            "out-of-range setting should fall back to 1 GiB default"
        )
    }
}
