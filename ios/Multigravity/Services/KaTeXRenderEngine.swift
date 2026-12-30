import CryptoKit
import Foundation
import SwiftUI
import UIKit
import WebKit

/// Rendered KaTeX formula bitmap and typographic layout metrics.
public struct RenderedMathFormula: @unchecked Sendable {
    public let image: UIImage
    public let width: CGFloat
    public let height: CGFloat
    /// Distance in logical points from the bottom of `image` to the math text baseline.
    public let baselineFromBottom: CGFloat
    /// True when the formula carries no explicit `\color` directive and can be tinted with `.template`.
    public let isMonochrome: Bool

    /// Returns a proportionally downscaled formula when an indivisible inline chunk still exceeds
    /// the available paragraph width so narrow screens never clip the right edge.
    public func fitted(maxWidth: CGFloat?) -> RenderedMathFormula {
        guard let maxWidth, maxWidth > 24, width > maxWidth, width > 0 else {
            return self
        }
        let scale = max(0.35, min(1.0, maxWidth / width))
        let newW = width * scale
        let newH = height * scale
        let newBase = baselineFromBottom * scale
        let format = UIGraphicsImageRendererFormat()
        format.scale = max(1.0, image.scale)
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: newW, height: newH), format: format)
        let scaled = renderer.image { _ in
            image.draw(in: CGRect(x: 0, y: 0, width: newW, height: newH))
        }.withRenderingMode(image.renderingMode)
        return RenderedMathFormula(
            image: scaled,
            width: newW,
            height: newH,
            baselineFromBottom: newBase,
            isMonochrome: isMonochrome
        )
    }
}

private final class RenderedMathCacheEntry: NSObject {
    let formula: RenderedMathFormula?
    init(_ formula: RenderedMathFormula?) {
        self.formula = formula
    }
}

/// Persistent L2 disk cache for rendered KaTeX formulas.
/// Stores a compact 24-byte little-endian header + lossless PNG bytes per SHA-256 cacheKey hash,
/// backed by an in-memory filename index so cache misses incur zero filesystem syscalls while
/// cache hits decode synchronously on the first frame after app relaunch or memory pressure.
nonisolated private final class KaTeXDiskCache: @unchecked Sendable {
    private static let magic: [UInt8] = [0x4D, 0x47, 0x59, 0x4B] // "MGYK"
    private static let formatVersion: UInt8 = 3
    private static let headerSize = 24
    private static let maxDiskBytes: Int64 = 32 * 1024 * 1024 // 32 MB ceiling
    private static let maxDiskFiles = 900
    private static let pruneInterval = 32

    private let directoryURL: URL?
    private let legacyURLs: [URL]
    private let ioQueue = DispatchQueue(label: "com.multigravity.katex.diskcache", qos: .utility)
    private let indexLock = NSLock()
    private var knownHashes: Set<String> = []
    private var indexLoaded = false
    private var writesSincePrune = 0

    init() {
        let fm = FileManager.default
        if let cachesDir = fm.urls(for: .cachesDirectory, in: .userDomainMask).first {
            let root = cachesDir.appendingPathComponent("KaTeXFormulaCache", isDirectory: true)
            let dir = root.appendingPathComponent("v3", isDirectory: true)
            self.directoryURL = dir
            self.legacyURLs = [
                root.appendingPathComponent("v1", isDirectory: true),
                root.appendingPathComponent("v2", isDirectory: true)
            ]
            ioQueue.async { [weak self] in
                for old in self?.legacyURLs ?? [] where FileManager.default.fileExists(atPath: old.path) {
                    try? FileManager.default.removeItem(at: old)
                }
                self?.loadIndexAndPruneIfNeeded()
            }
        } else {
            self.directoryURL = nil
            self.legacyURLs = []
            self.indexLoaded = true
        }
    }

    private static func hashKey(_ cacheKey: String) -> String {
        let digest = SHA256.hash(data: Data(cacheKey.utf8))
        var out = ""
        out.reserveCapacity(64)
        let hex: [Character] = ["0","1","2","3","4","5","6","7","8","9","a","b","c","d","e","f"]
        for byte in digest {
            out.append(hex[Int(byte >> 4)])
            out.append(hex[Int(byte & 0x0F)])
        }
        return out
    }

    private func fileURL(forHash hash: String) -> URL? {
        directoryURL?.appendingPathComponent("\(hash).mgyk", isDirectory: false)
    }

    private func loadIndexAndPruneIfNeeded() {
        guard let dir = directoryURL else { return }
        let fm = FileManager.default
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        guard let urls = try? fm.contentsOfDirectory(
            at: dir,
            includingPropertiesForKeys: [.fileSizeKey, .contentModificationDateKey],
            options: [.skipsHiddenFiles]
        ) else {
            indexLock.lock()
            indexLoaded = true
            indexLock.unlock()
            return
        }

        var hashes = Set<String>()
        hashes.reserveCapacity(urls.count)
        for url in urls where url.pathExtension == "mgyk" {
            hashes.insert(url.deletingPathExtension().lastPathComponent)
        }

        indexLock.lock()
        knownHashes.formUnion(hashes)
        indexLoaded = true
        indexLock.unlock()

        pruneIfNeededLockedOnIOQueue(prefetchedURLs: urls)
    }

    /// Synchronous read used by `KaTeXRenderEngine.cached(...)`.
    /// O(1) zero-syscall rejection when `indexLoaded == true` and hash is absent.
    func read(cacheKey: String) -> RenderedMathFormula? {
        guard directoryURL != nil else { return nil }
        let hash = Self.hashKey(cacheKey)

        indexLock.lock()
        let loaded = indexLoaded
        let present = knownHashes.contains(hash)
        indexLock.unlock()

        if loaded && !present {
            return nil
        }

        guard let url = fileURL(forHash: hash),
              let data = try? Data(contentsOf: url, options: [.mappedIfSafe]) else {
            if present {
                indexLock.lock()
                knownHashes.remove(hash)
                indexLock.unlock()
            }
            return nil
        }

        guard let decoded = Self.decode(data) else {
            indexLock.lock()
            knownHashes.remove(hash)
            indexLock.unlock()
            ioQueue.async {
                try? FileManager.default.removeItem(at: url)
            }
            return nil
        }
        return decoded
    }

    private func shouldSkipDiskLookup(forHash hash: String) -> Bool {
        indexLock.lock()
        let loaded = indexLoaded
        let present = knownHashes.contains(hash)
        indexLock.unlock()
        return loaded && !present
    }

    /// Asynchronous L2 disk read executed on `ioQueue` so `Data(contentsOf:)` and PNG decoding
    /// never block `@MainActor` during chat scrolling. Returns `nil` synchronously on O(1) index misses.
    func readAsync(cacheKey: String) async -> RenderedMathFormula? {
        guard directoryURL != nil else { return nil }
        let hash = Self.hashKey(cacheKey)

        if shouldSkipDiskLookup(forHash: hash) {
            return nil
        }

        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                let result = self?.read(cacheKey: cacheKey)
                continuation.resume(returning: result)
            }
        }
    }

    func writeAsync(formula: RenderedMathFormula, cacheKey: String) {
        guard directoryURL != nil else { return }
        let hash = Self.hashKey(cacheKey)
        ioQueue.async { [weak self] in
            guard let self, let dir = self.directoryURL, let url = self.fileURL(forHash: hash) else { return }
            guard let payload = Self.encode(formula) else { return }
            let fm = FileManager.default
            if !fm.fileExists(atPath: dir.path) {
                try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
            }
            do {
                try payload.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                self.indexLock.lock()
                self.knownHashes.insert(hash)
                self.indexLock.unlock()

                self.writesSincePrune += 1
                if self.writesSincePrune >= Self.pruneInterval {
                    self.writesSincePrune = 0
                    self.pruneIfNeededLockedOnIOQueue(prefetchedURLs: nil)
                }
            } catch {
                // Best-effort disk cache write; ignore transient storage errors.
            }
        }
    }

    private func pruneIfNeededLockedOnIOQueue(prefetchedURLs: [URL]?) {
        guard let dir = directoryURL else { return }
        let fm = FileManager.default
        let urls: [URL]
        if let prefetchedURLs {
            urls = prefetchedURLs
        } else {
            guard let listed = try? fm.contentsOfDirectory(
                at: dir,
                includingPropertiesForKeys: [.fileSizeKey, .contentModificationDateKey],
                options: [.skipsHiddenFiles]
            ) else { return }
            urls = listed
        }

        var entries: [(url: URL, hash: String, size: Int64, mtime: Date)] = []
        entries.reserveCapacity(urls.count)
        var totalBytes: Int64 = 0
        for url in urls where url.pathExtension == "mgyk" {
            let vals = try? url.resourceValues(forKeys: [.fileSizeKey, .contentModificationDateKey])
            let size = Int64(vals?.fileSize ?? 0)
            let mtime = vals?.contentModificationDate ?? .distantPast
            totalBytes += size
            entries.append((url, url.deletingPathExtension().lastPathComponent, size, mtime))
        }

        guard totalBytes > Self.maxDiskBytes || entries.count > Self.maxDiskFiles else { return }
        entries.sort { $0.mtime < $1.mtime }

        let targetBytes = (Self.maxDiskBytes * 3) / 4
        let targetFiles = (Self.maxDiskFiles * 3) / 4
        var currentBytes = totalBytes
        var currentFiles = entries.count
        var removedHashes: [String] = []

        for entry in entries {
            if currentBytes <= targetBytes && currentFiles <= targetFiles { break }
            try? fm.removeItem(at: entry.url)
            currentBytes -= entry.size
            currentFiles -= 1
            removedHashes.append(entry.hash)
        }

        if !removedHashes.isEmpty {
            indexLock.lock()
            for h in removedHashes {
                knownHashes.remove(h)
            }
            indexLock.unlock()
        }
    }

    private static func encode(_ formula: RenderedMathFormula) -> Data? {
        guard let pngData = formula.image.pngData(), !pngData.isEmpty else { return nil }
        var data = Data(capacity: headerSize + pngData.count)
        data.append(contentsOf: magic)
        data.append(formatVersion)
        data.append(formula.isMonochrome ? 1 : 0)
        data.append(0)
        data.append(0)

        func appendFloat32(_ v: CGFloat) {
            var bits = Float32(v).bitPattern.littleEndian
            withUnsafeBytes(of: &bits) { data.append(contentsOf: $0) }
        }
        appendFloat32(formula.width)
        appendFloat32(formula.height)
        appendFloat32(formula.baselineFromBottom)
        appendFloat32(max(1.0, formula.image.scale))
        data.append(pngData)
        return data
    }

    private static func decode(_ data: Data) -> RenderedMathFormula? {
        guard data.count > headerSize else { return nil }
        let base = data.startIndex
        guard data[base] == magic[0],
              data[base + 1] == magic[1],
              data[base + 2] == magic[2],
              data[base + 3] == magic[3],
              data[base + 4] == formatVersion else {
            return nil
        }
        let isMonochrome = (data[base + 5] & 1) != 0

        func readFloat32(at offset: Int) -> CGFloat {
            let i = base + offset
            let b0 = UInt32(data[i])
            let b1 = UInt32(data[i + 1]) << 8
            let b2 = UInt32(data[i + 2]) << 16
            let b3 = UInt32(data[i + 3]) << 24
            return CGFloat(Float32(bitPattern: b0 | b1 | b2 | b3))
        }

        let width = readFloat32(at: 8)
        let height = readFloat32(at: 12)
        let baseline = readFloat32(at: 16)
        let scale = readFloat32(at: 20)
        guard width.isFinite, height.isFinite, baseline.isFinite, scale.isFinite,
              width > 1, height > 1, width <= 2600, height <= 1800,
              scale >= 1.0, scale <= 4.0 else {
            return nil
        }

        let pngSlice = data.subdata(in: (base + headerSize)..<data.endIndex)
        guard let rawImage = UIImage(data: pngSlice, scale: scale) else { return nil }
        let mode: UIImage.RenderingMode = isMonochrome ? .alwaysTemplate : .alwaysOriginal
        return RenderedMathFormula(
            image: rawImage.withRenderingMode(mode),
            width: width,
            height: height,
            baselineFromBottom: max(0, min(baseline, height)),
            isMonochrome: isMonochrome
        )
    }
}

/// Global singleton offscreen KaTeX renderer backed by a single lazily-created WKWebView.
/// Produces transparent Retina UIImages cached in L1 memory (NSCache) + L2 persistent disk cache,
/// and coalesces concurrent same-frame requests into single-snapshot Batch Atlas passes so
/// LazyVStack scrolling, conversation reopening, and theme switching stay fast and flicker-free.
@MainActor
public final class KaTeXRenderEngine: NSObject, WKNavigationDelegate {
    public static let shared = KaTeXRenderEngine()

    nonisolated(unsafe) private let cache: NSCache<NSString, RenderedMathCacheEntry> = {
        let c = NSCache<NSString, RenderedMathCacheEntry>()
        c.countLimit = 300
        c.totalCostLimit = 24 * 1024 * 1024 // 24 MB L1 bitmap ceiling (L2 disk cache preserves instant recovery)
        return c
    }()

    nonisolated private let diskCache = KaTeXDiskCache()

    private static let defaultStageSize = CGSize(width: 1200, height: 480)
    private static let batchStageSize = CGSize(width: 1200, height: 960)
    private static let idleTeardownNanoseconds: UInt64 = 45_000_000_000 // 45s foreground keep-alive
    private static let batchCoalesceNanoseconds: UInt64 = 6_000_000 // 6ms micro-batch window
    private static let maxBatchJobs = 16

    private var webView: WKWebView?
    private var hostContainer: UIView?
    private var isPageLoaded = false
    private var pageReadyWaiters: [CheckedContinuation<Bool, Never>] = []
    private var inFlightWaiters: [String: [CheckedContinuation<RenderedMathFormula?, Never>]] = [:]
    private var pendingQueue: [RenderJob] = []
    private var isProcessingQueue = false
    private var idleTeardownTask: Task<Void, Never>?
    private var prewarmTask: Task<Void, Never>?
    private var memoryWarningObserver: NSObjectProtocol?
    private var backgroundObserver: NSObjectProtocol?

    private struct RenderJob {
        let cacheKey: String
        let latex: String
        let displayMode: Bool
        let fontSize: CGFloat
        let textColorHex: String
        let isMonochrome: Bool
    }

    private override init() {
        super.init()
        memoryWarningObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor in
                // Clear L1 RAM bitmaps & release offscreen WebView; L2 disk cache survives for instant recovery.
                self?.cache.removeAllObjects()
                self?.teardownWebViewIfIdle(force: true)
            }
        }
        backgroundObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didEnterBackgroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor in
                // Release offscreen WebView process in background while keeping L1+L2 caches hot.
                self?.teardownWebViewIfIdle(force: false)
            }
        }
    }

    /// Lazily prewarms the offscreen KaTeX WebView and core math fonts when a math-bearing view appears,
    /// shaving cold-start latency off the first uncached formula without costing non-math users anything.
    public func prewarmIfNeeded() {
        if webView != nil || prewarmTask != nil { return }
        prewarmTask = Task { @MainActor [weak self] in
            guard let self else { return }
            _ = await self.ensureWebViewReady()
            self.prewarmTask = nil
            if !self.isProcessingQueue && self.pendingQueue.isEmpty {
                self.scheduleIdleTeardown()
            }
        }
    }

    private func scheduleIdleTeardown() {
        idleTeardownTask?.cancel()
        idleTeardownTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: Self.idleTeardownNanoseconds)
            guard !Task.isCancelled else { return }
            self?.teardownWebViewIfIdle(force: false)
        }
    }

    /// Releases L1 RAM bitmaps and tears down the offscreen WebView (used on unpair / gateway switch).
    public func clearMemoryCaches() {
        cache.removeAllObjects()
        teardownWebViewIfIdle(force: true)
    }

    private func teardownWebViewIfIdle(force: Bool) {
        guard force || (!isProcessingQueue && pendingQueue.isEmpty && inFlightWaiters.isEmpty) else {
            return
        }
        idleTeardownTask?.cancel()
        idleTeardownTask = nil
        prewarmTask?.cancel()
        prewarmTask = nil
        webView?.stopLoading()
        webView?.navigationDelegate = nil
        webView?.removeFromSuperview()
        hostContainer?.removeFromSuperview()
        webView = nil
        hostContainer = nil
        isPageLoaded = false
        let waiters = pageReadyWaiters
        pageReadyWaiters.removeAll()
        for waiter in waiters {
            waiter.resume(returning: false)
        }
    }

    nonisolated public static func cacheKey(latex: String, displayMode: Bool, fontSize: CGFloat, isDark: Bool) -> String {
        let normalizedLatex = MathSymbolProcessor.sanitizeForKaTeX(latex)
        let bucketFont = (fontSize * 2).rounded() / 2
        let monochrome = !MathSymbolProcessor.hasExplicitColor(normalizedLatex)
        let themeTag = monochrome ? "M" : (isDark ? "D" : "L")
        let modeTag = displayMode ? "B" : "I"
        return "\(modeTag)|\(themeTag)|\(bucketFont)|\(normalizedLatex)"
    }

    nonisolated private func makeCacheKey(latex: String, displayMode: Bool, fontSize: CGFloat, isDark: Bool) -> (key: String, isMonochrome: Bool, colorHex: String) {
        let normalizedLatex = MathSymbolProcessor.sanitizeForKaTeX(latex)
        let monochrome = !MathSymbolProcessor.hasExplicitColor(normalizedLatex)
        let colorHex = monochrome ? "#000000" : (isDark ? "#F2F2F7" : "#1C1C1E")
        let key = Self.cacheKey(latex: normalizedLatex, displayMode: displayMode, fontSize: fontSize, isDark: isDark)
        return (key, monochrome, colorHex)
    }

    nonisolated private static func bitmapCostBytes(_ rendered: RenderedMathFormula) -> Int {
        guard let cg = rendered.image.cgImage else { return 256 }
        return max(256, cg.width * cg.height * 4)
    }

    /// Synchronous thread-safe L1+L2 cache lookup so previously rendered formulas paint on Frame 0
    /// with zero flicker even after app relaunch or memory pressure.
    nonisolated public func cached(latex: String, displayMode: Bool, fontSize: CGFloat, isDark: Bool) -> RenderedMathFormula? {
        let info = makeCacheKey(latex: latex, displayMode: displayMode, fontSize: fontSize, isDark: isDark)
        if let entry = cache.object(forKey: info.key as NSString) {
            return entry.formula
        }
        if let diskHit = diskCache.read(cacheKey: info.key) {
            cache.setObject(
                RenderedMathCacheEntry(diskHit),
                forKey: info.key as NSString,
                cost: Self.bitmapCostBytes(diskHit)
            )
            return diskHit
        }
        return nil
    }

    /// Renders LaTeX using the offline bundled KaTeX engine, returning nil on syntax error so callers
    /// can cleanly fall back to Unicode typography.
    public func render(latex: String, displayMode: Bool, fontSize: CGFloat, isDark: Bool) async -> RenderedMathFormula? {
        let normalizedLatex = MathSymbolProcessor.sanitizeForKaTeX(latex)
        guard !normalizedLatex.isEmpty else { return nil }

        let info = makeCacheKey(latex: normalizedLatex, displayMode: displayMode, fontSize: fontSize, isDark: isDark)
        if let entry = cache.object(forKey: info.key as NSString) {
            return entry.formula
        }
        if inFlightWaiters[info.key] == nil,
           let diskHit = await diskCache.readAsync(cacheKey: info.key) {
            cache.setObject(
                RenderedMathCacheEntry(diskHit),
                forKey: info.key as NSString,
                cost: Self.bitmapCostBytes(diskHit)
            )
            return diskHit
        }
        // Re-check L1 cache after suspending for async disk lookup in case a concurrent render completed.
        if let entry = cache.object(forKey: info.key as NSString) {
            return entry.formula
        }

        return await withCheckedContinuation { continuation in
            if inFlightWaiters[info.key] != nil {
                inFlightWaiters[info.key]?.append(continuation)
                return
            }
            inFlightWaiters[info.key] = [continuation]
            pendingQueue.append(RenderJob(
                cacheKey: info.key,
                latex: normalizedLatex,
                displayMode: displayMode,
                fontSize: (fontSize * 2).rounded() / 2,
                textColorHex: info.colorHex,
                isMonochrome: info.isMonochrome
            ))
            processNextIfNeeded()
        }
    }

    private func finishJob(_ job: RenderJob, outcome: JobOutcome) {
        let result: RenderedMathFormula?
        switch outcome {
        case .success(let rendered):
            result = rendered
            cache.setObject(
                RenderedMathCacheEntry(rendered),
                forKey: job.cacheKey as NSString,
                cost: Self.bitmapCostBytes(rendered)
            )
            diskCache.writeAsync(formula: rendered, cacheKey: job.cacheKey)
        case .permanentFailure:
            result = nil
            cache.setObject(RenderedMathCacheEntry(nil), forKey: job.cacheKey as NSString, cost: 256)
        case .transientFailure:
            result = nil
        }
        let waiters = inFlightWaiters.removeValue(forKey: job.cacheKey) ?? []
        for waiter in waiters {
            waiter.resume(returning: result)
        }
    }

    private func dequeueNextBatch() -> [RenderJob] {
        guard !pendingQueue.isEmpty else { return [] }
        let first = pendingQueue.removeFirst()
        // Colored (\color / \textcolor) formulas require 2-matte black+white capture; process alone.
        if !first.isMonochrome {
            return [first]
        }
        var batch: [RenderJob] = [first]
        batch.reserveCapacity(min(Self.maxBatchJobs, pendingQueue.count + 1))
        var remaining: [RenderJob] = []
        remaining.reserveCapacity(pendingQueue.count)
        for job in pendingQueue {
            if batch.count < Self.maxBatchJobs && job.isMonochrome {
                batch.append(job)
            } else {
                remaining.append(job)
            }
        }
        pendingQueue = remaining
        return batch
    }

    private func processNextIfNeeded() {
        guard !isProcessingQueue else { return }
        guard !pendingQueue.isEmpty else { return }
        idleTeardownTask?.cancel()
        idleTeardownTask = nil
        isProcessingQueue = true

        Task { @MainActor [weak self] in
            guard let self else { return }
            while !self.pendingQueue.isEmpty {
                // Warm WebView first so sibling same-frame SwiftUI tasks accumulate into pendingQueue
                // while WebKit initializes; when already warm and only 1 item is queued, coalesce briefly.
                let wasAlreadyReady = (self.webView != nil && self.isPageLoaded)
                if !wasAlreadyReady {
                    _ = await self.ensureWebViewReady()
                }
                if self.pendingQueue.count == 1 && self.pendingQueue[0].isMonochrome {
                    try? await Task.sleep(nanoseconds: Self.batchCoalesceNanoseconds)
                }

                let batch = self.dequeueNextBatch()
                if batch.isEmpty { continue }

                if batch.count == 1 {
                    let job = batch[0]
                    let outcome = await self.executeJob(job)
                    self.finishJob(job, outcome: outcome)
                } else {
                    let (outcomes, deferred) = await self.executeMonochromeBatch(batch)
                    // Safety invariant: if every item in a batch was deferred (e.g. first item exceeded
                    // batch surface limits), run the first item via single-formula fallback so the queue
                    // is guaranteed to make forward progress.
                    if deferred.count == batch.count, let firstDeferred = deferred.first {
                        let tail = Array(deferred.dropFirst())
                        if !tail.isEmpty {
                            self.pendingQueue.insert(contentsOf: tail, at: 0)
                        }
                        let singleOutcome = await self.executeJob(firstDeferred)
                        self.finishJob(firstDeferred, outcome: singleOutcome)
                        continue
                    }
                    // Re-queue any overflow/colliding items at the front for the very next pass.
                    if !deferred.isEmpty {
                        self.pendingQueue.insert(contentsOf: deferred, at: 0)
                    }
                    for (job, outcome) in outcomes {
                        if case .transientFailure = outcome {
                            // Automatic single-formula fallback guarantees zero dropped formulas on tile miss.
                            let retryOutcome = await self.executeJob(job)
                            self.finishJob(job, outcome: retryOutcome)
                        } else {
                            self.finishJob(job, outcome: outcome)
                        }
                    }
                }
            }
            self.shrinkStageToDefaultIfNeeded()
            self.isProcessingQueue = false
            self.scheduleIdleTeardown()
        }
    }

    private func shrinkStageToDefaultIfNeeded() {
        guard let wv = webView else { return }
        if wv.frame.width > Self.defaultStageSize.width || wv.frame.height > Self.defaultStageSize.height {
            let compactRect = CGRect(origin: .zero, size: Self.defaultStageSize)
            wv.frame = compactRect
            hostContainer?.frame = compactRect
        }
    }

    private func ensureWebViewReady() async -> WKWebView? {
        if let existing = webView {
            attachToHostWindowIfNeeded(existing)
            if isPageLoaded { return existing }
            let ok = await withCheckedContinuation { continuation in
                pageReadyWaiters.append(continuation)
            }
            return ok ? existing : nil
        }

        guard let baseURL = Self.katexBundleDirectoryURL() else {
            return nil
        }

        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.suppressesIncrementalRendering = false
        let initialFrame = CGRect(origin: .zero, size: Self.defaultStageSize)
        let wv = WKWebView(frame: initialFrame, configuration: config)
        wv.navigationDelegate = self
        wv.isOpaque = true
        wv.backgroundColor = .white
        wv.scrollView.isOpaque = true
        wv.scrollView.backgroundColor = .white
        wv.scrollView.isScrollEnabled = false
        wv.scrollView.contentInsetAdjustmentBehavior = .never
        wv.scrollView.automaticallyAdjustsScrollIndicatorInsets = false
        wv.scrollView.contentInset = .zero
        if #available(iOS 26.0, *) {
            wv.scrollView.topEdgeEffect.isHidden = true
            wv.scrollView.bottomEdgeEffect.isHidden = true
            wv.scrollView.leftEdgeEffect.isHidden = true
            wv.scrollView.rightEdgeEffect.isHidden = true
        }
        wv.isUserInteractionEnabled = false
        wv.accessibilityElementsHidden = true
        wv.alpha = 1.0

        // Place behind the opaque root view inside window bounds so WebKit actively rasterizes
        // every tile at full alpha=1.0 without ever appearing on screen or receiving touches.
        let container = UIView(frame: initialFrame)
        container.clipsToBounds = true
        container.isUserInteractionEnabled = false
        container.accessibilityElementsHidden = true
        container.backgroundColor = .white
        container.addSubview(wv)

        self.webView = wv
        self.hostContainer = container
        attachToHostWindowIfNeeded(wv)
        wv.loadHTMLString(Self.rendererHTML, baseURL: baseURL)

        let ok = await withCheckedContinuation { continuation in
            pageReadyWaiters.append(continuation)
        }
        return ok ? wv : nil
    }

    private func attachToHostWindowIfNeeded(_ wv: WKWebView) {
        guard let container = hostContainer else { return }
        if container.superview != nil { return }
        guard let window = UIApplication.shared.connectedScenes
            .compactMap({ $0 as? UIWindowScene })
            .flatMap({ $0.windows })
            .first(where: { $0.isKeyWindow })
            ?? UIApplication.shared.connectedScenes
                .compactMap({ $0 as? UIWindowScene })
                .flatMap({ $0.windows })
                .first else {
            return
        }
        window.insertSubview(container, at: 0)
    }

    private enum JobOutcome {
        case success(RenderedMathFormula)
        case permanentFailure
        case transientFailure
    }

    private struct BatchItemRect {
        let index: Int
        let left: CGFloat
        let top: CGFloat
        let width: CGFloat
        let height: CGFloat
        let baselineFromBottom: CGFloat
    }

    /// Renders up to `maxBatchJobs` monochrome formulas stacked vertically in a single WebKit layout,
    /// font-wait, and `takeSnapshot` call, then slices and alpha-masks every formula off the MainActor.
    private func executeMonochromeBatch(_ jobs: [RenderJob]) async -> (outcomes: [(RenderJob, JobOutcome)], deferred: [RenderJob]) {
        guard let wv = await ensureWebViewReady() else {
            return (jobs.map { ($0, .transientFailure) }, [])
        }
        attachToHostWindowIfNeeded(wv)

        // Pre-expand to the batch stage height BEFORE renderBatch lays out formulas so
        // normal batches (snapH <= 920) never trigger a mid-batch WebView resize race.
        if wv.frame.width < Self.batchStageSize.width || wv.frame.height < Self.batchStageSize.height {
            let batchRect = CGRect(origin: .zero, size: Self.batchStageSize)
            wv.frame = batchRect
            hostContainer?.frame = batchRect
            wv.layoutIfNeeded()
            _ = try? await wv.callAsyncJavaScript("return await window.waitForPaint();", arguments: [:], in: nil, contentWorld: .page)
        }

        let jsItems: [[String: Any]] = jobs.map { job in
            [
                "latex": job.latex,
                "displayMode": job.displayMode,
                "fontSizePx": Double(job.fontSize)
            ]
        }
        let js = "return await window.renderBatch(items, bgHex);"
        let args: [String: Any] = [
            "items": jsItems,
            "bgHex": "#FFFFFF"
        ]

        let rawResponse: Any?
        do {
            rawResponse = try await wv.callAsyncJavaScript(js, arguments: args, in: nil, contentWorld: .page)
        } catch {
            return (jobs.map { ($0, .transientFailure) }, [])
        }

        guard let dict = rawResponse as? [String: Any],
              (dict["ok"] as? Bool) == true,
              let itemsArr = dict["items"] as? [[String: Any]],
              itemsArr.count == jobs.count else {
            return (jobs.map { ($0, .transientFailure) }, [])
        }

        var resultsByIndex: [Int: JobOutcome] = [:]
        var deferredJobs: [RenderJob] = []
        var permanentFailedIndices = Set<Int>()
        var validRects: [BatchItemRect] = []
        validRects.reserveCapacity(jobs.count)

        for (idx, itemDict) in itemsArr.enumerated() {
            if (itemDict["fallbackSingle"] as? Bool) == true {
                resultsByIndex[idx] = .transientFailure
                continue
            }
            if (itemDict["deferred"] as? Bool) == true {
                deferredJobs.append(jobs[idx])
                continue
            }
            guard (itemDict["ok"] as? Bool) == true,
                  let w = itemDict["width"] as? Double,
                  let h = itemDict["height"] as? Double,
                  w > 1, h > 1 else {
                permanentFailedIndices.insert(idx)
                continue
            }
            let left = CGFloat((itemDict["left"] as? Double) ?? 0)
            let top = CGFloat((itemDict["top"] as? Double) ?? 0)
            let baseline = CGFloat((itemDict["baselineFromBottom"] as? Double) ?? 0)
            let targetW = min(CGFloat(ceil(w)), 2000)
            let targetH = min(CGFloat(ceil(h)), 1400)
            validRects.append(BatchItemRect(
                index: idx,
                left: max(0, left),
                top: max(0, top),
                width: targetW,
                height: targetH,
                baselineFromBottom: max(0, min(baseline, targetH))
            ))
        }

        for idx in permanentFailedIndices {
            resultsByIndex[idx] = .permanentFailure
        }

        if !validRects.isEmpty {
            let batchRight = CGFloat(ceil((dict["batchWidth"] as? Double) ?? 0))
            let batchBottom = CGFloat(ceil((dict["batchHeight"] as? Double) ?? 0))
            let snapW = min(max(batchRight, validRects.map { $0.left + $0.width }.max() ?? 1), 1600)
            let snapH = min(max(batchBottom, validRects.map { $0.top + $0.height }.max() ?? 1), 920)

            let requiredW = max(Self.batchStageSize.width, snapW + 32)
            let requiredH = max(Self.batchStageSize.height, snapH + 32)
            if wv.frame.width < requiredW || wv.frame.height < requiredH {
                wv.frame = CGRect(x: 0, y: 0, width: requiredW, height: requiredH)
                hostContainer?.frame = CGRect(x: 0, y: 0, width: requiredW, height: requiredH)
                wv.layoutIfNeeded()
                _ = try? await wv.callAsyncJavaScript("return await window.waitForPaint();", arguments: [:], in: nil, contentWorld: .page)
            }
            wv.scrollView.contentOffset = .zero

            let snapConfig = WKSnapshotConfiguration()
            snapConfig.rect = CGRect(x: 0, y: 0, width: snapW, height: snapH)
            snapConfig.snapshotWidth = NSNumber(value: Double(snapW))
            snapConfig.afterScreenUpdates = true

            let snapResult: (slicedCGs: [(Int, CGImage?)], snapScale: CGFloat)?
            if let batchSnap = try? await wv.takeSnapshot(configuration: snapConfig),
               let batchCG = batchSnap.cgImage,
               batchCG.width > 0, batchCG.height > 0 {
                let snapScale = batchSnap.scale
                let scaleX = CGFloat(batchCG.width) / snapW
                let scaleY = CGFloat(batchCG.height) / snapH
                let expectedHeightPx = snapH * scaleX
                let aspectValid = abs(CGFloat(batchCG.height) - expectedHeightPx) <= max(4.0, scaleX * 2.0)
                if aspectValid {
                    let rectsSnapshot = validRects

                    let slicedCGs: [(Int, CGImage?)] = await Task.detached(priority: .userInitiated) {
                        rectsSnapshot.map { r in
                            autoreleasepool {
                                let px = max(0, floor(r.left * scaleX))
                                let py = max(0, floor(r.top * scaleY))
                                let pw = min(CGFloat(batchCG.width) - px, ceil(r.width * scaleX))
                                let ph = min(CGFloat(batchCG.height) - py, ceil(r.height * scaleY))
                                guard pw >= 2, ph >= 2,
                                      let cropped = batchCG.cropping(to: CGRect(x: px, y: py, width: pw, height: ph)),
                                      let masked = Self.extractTemplateAlphaMaskCG(fromWhiteBgCG: cropped) else {
                                    return (r.index, nil)
                                }
                                return (r.index, masked)
                            }
                        }
                    }.value
                    snapResult = (slicedCGs, snapScale)
                } else {
                    snapResult = nil
                }
            } else {
                snapResult = nil
            }

            if let snapResult {
                let rectByIndex = Dictionary(uniqueKeysWithValues: validRects.map { ($0.index, $0) })
                for (idx, maskedCG) in snapResult.slicedCGs {
                    if let maskedCG, let r = rectByIndex[idx] {
                        let img = UIImage(cgImage: maskedCG, scale: snapResult.snapScale, orientation: .up)
                            .withRenderingMode(.alwaysTemplate)
                        resultsByIndex[idx] = .success(RenderedMathFormula(
                            image: img,
                            width: r.width,
                            height: r.height,
                            baselineFromBottom: r.baselineFromBottom,
                            isMonochrome: true
                        ))
                    } else {
                        resultsByIndex[idx] = .transientFailure
                    }
                }
            } else {
                for r in validRects {
                    resultsByIndex[r.index] = .transientFailure
                }
            }

            if wv.frame.width > Self.batchStageSize.width || wv.frame.height > Self.batchStageSize.height {
                let batchRect = CGRect(origin: .zero, size: Self.batchStageSize)
                wv.frame = batchRect
                hostContainer?.frame = batchRect
            }
        }

        let deferredKeys = Set(deferredJobs.map(\.cacheKey))
        var outcomes: [(RenderJob, JobOutcome)] = []
        outcomes.reserveCapacity(jobs.count - deferredJobs.count)
        for (idx, job) in jobs.enumerated() {
            if deferredKeys.contains(job.cacheKey) { continue }
            outcomes.append((job, resultsByIndex[idx] ?? .transientFailure))
        }
        return (outcomes, deferredJobs)
    }

    private func executeJob(_ job: RenderJob) async -> JobOutcome {
        guard let wv = await ensureWebViewReady() else { return .transientFailure }
        attachToHostWindowIfNeeded(wv)

        let js = """
        return await window.renderFormula(latex, displayMode, fontSizePx, textColorHex, bgHex);
        """
        let args: [String: Any] = [
            "latex": job.latex,
            "displayMode": job.displayMode,
            "fontSizePx": Double(job.fontSize),
            "textColorHex": job.textColorHex,
            "bgHex": "#FFFFFF"
        ]

        let rawResponse: Any?
        do {
            rawResponse = try await wv.callAsyncJavaScript(js, arguments: args, in: nil, contentWorld: .page)
        } catch {
            return .transientFailure
        }

        guard let dict = rawResponse as? [String: Any],
              let ok = dict["ok"] as? Bool else {
            return .transientFailure
        }
        guard ok,
              let widthNum = dict["width"] as? Double,
              let heightNum = dict["height"] as? Double,
              widthNum > 1, heightNum > 1 else {
            return .permanentFailure
        }

        let originX = CGFloat((dict["left"] as? Double) ?? 0)
        let originY = CGFloat((dict["top"] as? Double) ?? 0)
        let baselineNum = (dict["baselineFromBottom"] as? Double) ?? 0
        let targetWidth = min(CGFloat(ceil(widthNum)), 2400)
        let targetHeight = min(CGFloat(ceil(heightNum)), 1600)

        let requiredW = max(Self.defaultStageSize.width, originX + targetWidth + 32)
        let requiredH = max(Self.defaultStageSize.height, originY + targetHeight + 32)
        if wv.frame.width < requiredW || wv.frame.height < requiredH {
            wv.frame = CGRect(x: 0, y: 0, width: requiredW, height: requiredH)
            hostContainer?.frame = CGRect(x: 0, y: 0, width: requiredW, height: requiredH)
            wv.layoutIfNeeded()
            _ = try? await wv.callAsyncJavaScript("return await window.waitForPaint();", arguments: [:], in: nil, contentWorld: .page)
        }
        wv.scrollView.contentOffset = .zero

        let snapConfig = WKSnapshotConfiguration()
        snapConfig.rect = CGRect(x: max(0, originX), y: max(0, originY), width: targetWidth, height: targetHeight)
        snapConfig.snapshotWidth = NSNumber(value: Double(targetWidth))
        snapConfig.afterScreenUpdates = true

        guard let whiteSnap = try? await wv.takeSnapshot(configuration: snapConfig) else {
            return .transientFailure
        }

        let finalImage: UIImage
        if job.isMonochrome {
            let maskedCG: CGImage?
            if let whiteCG = whiteSnap.cgImage {
                maskedCG = await Task.detached(priority: .userInitiated) {
                    autoreleasepool { Self.extractTemplateAlphaMaskCG(fromWhiteBgCG: whiteCG) }
                }.value
            } else {
                maskedCG = nil
            }
            if let maskedCG {
                finalImage = UIImage(cgImage: maskedCG, scale: whiteSnap.scale, orientation: .up).withRenderingMode(.alwaysTemplate)
            } else {
                try? await Task.sleep(nanoseconds: 60_000_000)
                guard let retrySnap = try? await wv.takeSnapshot(configuration: snapConfig),
                      let retryCG = retrySnap.cgImage else {
                    return .transientFailure
                }
                let maskedRetryCG = await Task.detached(priority: .userInitiated) {
                    autoreleasepool { Self.extractTemplateAlphaMaskCG(fromWhiteBgCG: retryCG) }
                }.value
                guard let maskedRetryCG else {
                    return .transientFailure
                }
                finalImage = UIImage(cgImage: maskedRetryCG, scale: retrySnap.scale, orientation: .up).withRenderingMode(.alwaysTemplate)
            }
        } else {
            // Exact two-matte alpha extraction for colored formulas (\color / \textcolor)
            wv.backgroundColor = .black
            wv.scrollView.backgroundColor = .black
            let blackArgs: [String: Any] = ["bgHex": "#000000"]
            _ = try? await wv.callAsyncJavaScript("return await window.setStageBg(bgHex);", arguments: blackArgs, in: nil, contentWorld: .page)
            let blackSnap = try? await wv.takeSnapshot(configuration: snapConfig)
            wv.backgroundColor = .white
            wv.scrollView.backgroundColor = .white
            if let blackSnap,
               let whiteCG = whiteSnap.cgImage,
               let blackCG = blackSnap.cgImage {
                let exactCG = await Task.detached(priority: .userInitiated) {
                    autoreleasepool { Self.extractColoredTransparentCG(whiteCG: whiteCG, blackCG: blackCG) }
                }.value
                if let exactCG {
                    finalImage = UIImage(cgImage: exactCG, scale: whiteSnap.scale, orientation: .up).withRenderingMode(.alwaysOriginal)
                } else {
                    finalImage = whiteSnap.withRenderingMode(.alwaysOriginal)
                }
            } else {
                finalImage = whiteSnap.withRenderingMode(.alwaysOriginal)
            }
        }

        // Shrink offscreen WebView stage back to compact default after any oversized formula
        // so WebKit does not retain huge multi-tile Retina surfaces indefinitely.
        if wv.frame.width > Self.defaultStageSize.width || wv.frame.height > Self.defaultStageSize.height {
            let compactRect = CGRect(origin: .zero, size: Self.defaultStageSize)
            wv.frame = compactRect
            hostContainer?.frame = compactRect
        }

        return .success(RenderedMathFormula(
            image: finalImage,
            width: targetWidth,
            height: targetHeight,
            baselineFromBottom: CGFloat(max(0, min(baselineNum, Double(targetHeight)))),
            isMonochrome: job.isMonochrome
        ))
    }

    // MARK: - Lossless Alpha Extraction

    /// Converts a black-glyph-on-white-background WKWebView snapshot into a crisp transparent
    /// CGImage preserving full anti-aliased glyph coverage (runs off MainActor).
    private nonisolated static func extractTemplateAlphaMaskCG(fromWhiteBgCG cg: CGImage) -> CGImage? {
        let width = cg.width
        let height = cg.height
        guard width > 0, height > 0 else { return nil }

        let bytesPerRow = width * 4
        var buf = [UInt8](repeating: 255, count: height * bytesPerRow)
        let colorSpace = CGColorSpaceCreateDeviceRGB()
        let bitmapInfo = CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue

        guard let ctx = CGContext(
            data: &buf,
            width: width,
            height: height,
            bitsPerComponent: 8,
            bytesPerRow: bytesPerRow,
            space: colorSpace,
            bitmapInfo: bitmapInfo
        ), let whiteColor = CGColor(colorSpace: colorSpace, components: [1, 1, 1, 1]) else {
            return nil
        }

        ctx.setFillColor(whiteColor)
        ctx.fill(CGRect(x: 0, y: 0, width: width, height: height))
        ctx.draw(cg, in: CGRect(x: 0, y: 0, width: width, height: height))

        var visiblePixels = 0
        let totalBytes = height * bytesPerRow
        var idx = 0
        while idx < totalBytes {
            let r = Int(buf[idx])
            let g = Int(buf[idx + 1])
            let b = Int(buf[idx + 2])
            let luma = (r * 77 + g * 150 + b * 29) >> 8
            let alpha = 255 - luma
            buf[idx] = 0
            buf[idx + 1] = 0
            buf[idx + 2] = 0
            if alpha <= 2 {
                buf[idx + 3] = 0
            } else {
                buf[idx + 3] = UInt8(min(255, alpha))
                visiblePixels += 1
            }
            idx += 4
        }

        guard visiblePixels > 0 else {
            return nil
        }
        return ctx.makeImage()
    }

    /// Exact difference-matting alpha recovery from white-matte and black-matte snapshots (runs off MainActor):
    /// C_black = C_fg * alpha (already premultiplied RGB), alpha = 1 - (C_white - C_black).
    private nonisolated static func extractColoredTransparentCG(whiteCG wCG: CGImage, blackCG bCG: CGImage) -> CGImage? {
        let width = wCG.width
        let height = wCG.height
        guard width > 0, height > 0, bCG.width == width, bCG.height == height else { return nil }

        let bytesPerRow = width * 4
        let count = height * bytesPerRow
        var wBuf = [UInt8](repeating: 255, count: count)
        var bBuf = [UInt8](repeating: 0, count: count)
        let colorSpace = CGColorSpaceCreateDeviceRGB()
        let bitmapInfo = CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue

        guard let wCtx = CGContext(data: &wBuf, width: width, height: height, bitsPerComponent: 8, bytesPerRow: bytesPerRow, space: colorSpace, bitmapInfo: bitmapInfo),
              let bCtx = CGContext(data: &bBuf, width: width, height: height, bitsPerComponent: 8, bytesPerRow: bytesPerRow, space: colorSpace, bitmapInfo: bitmapInfo),
              let whiteColor = CGColor(colorSpace: colorSpace, components: [1, 1, 1, 1]),
              let blackColor = CGColor(colorSpace: colorSpace, components: [0, 0, 0, 1]) else {
            return nil
        }
        let rect = CGRect(x: 0, y: 0, width: width, height: height)
        wCtx.setFillColor(whiteColor)
        wCtx.fill(rect)
        wCtx.draw(wCG, in: rect)

        bCtx.setFillColor(blackColor)
        bCtx.fill(rect)
        bCtx.draw(bCG, in: rect)

        var visiblePixels = 0
        var idx = 0
        while idx < count {
            let diffR = max(0, Int(wBuf[idx]) - Int(bBuf[idx]))
            let diffG = max(0, Int(wBuf[idx + 1]) - Int(bBuf[idx + 1]))
            let diffB = max(0, Int(wBuf[idx + 2]) - Int(bBuf[idx + 2]))
            let invAlpha = (diffR + diffG + diffB) / 3
            let alpha = max(0, min(255, 255 - invAlpha))
            if alpha <= 2 {
                bBuf[idx] = 0
                bBuf[idx + 1] = 0
                bBuf[idx + 2] = 0
                bBuf[idx + 3] = 0
            } else {
                // Clamp premultiplied channels <= alpha to keep valid premultiplied RGBA
                bBuf[idx] = UInt8(min(Int(bBuf[idx]), alpha))
                bBuf[idx + 1] = UInt8(min(Int(bBuf[idx + 1]), alpha))
                bBuf[idx + 2] = UInt8(min(Int(bBuf[idx + 2]), alpha))
                bBuf[idx + 3] = UInt8(alpha)
                visiblePixels += 1
            }
            idx += 4
        }

        guard visiblePixels > 0 else {
            return nil
        }
        return bCtx.makeImage()
    }

    // MARK: - WKNavigationDelegate

    private func teardownWebViewAndFailWaiters() {
        self.webView?.navigationDelegate = nil
        self.webView?.removeFromSuperview()
        self.hostContainer?.removeFromSuperview()
        self.webView = nil
        self.hostContainer = nil
        self.isPageLoaded = false
        let waiters = pageReadyWaiters
        pageReadyWaiters.removeAll()
        for waiter in waiters {
            waiter.resume(returning: false)
        }
    }

    public func webView(
        _ webView: WKWebView,
        decidePolicyFor navigationAction: WKNavigationAction
    ) async -> WKNavigationActionPolicy {
        guard webView === self.webView,
              navigationAction.targetFrame?.isMainFrame == true,
              let targetURL = navigationAction.request.url else {
            return .cancel
        }
        if targetURL.absoluteString.lowercased() == "about:blank" {
            return .allow
        }
        if navigationAction.navigationType == .other,
           targetURL.isFileURL,
           let allowedPath = Self.katexBundleDirectoryURL()?.resolvingSymlinksInPath().standardizedFileURL.path,
           targetURL.resolvingSymlinksInPath().standardizedFileURL.path == allowedPath {
            return .allow
        }
        return .cancel
    }

    public func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        guard webView === self.webView else { return }
        isPageLoaded = true
        let waiters = pageReadyWaiters
        pageReadyWaiters.removeAll()
        for waiter in waiters {
            waiter.resume(returning: true)
        }
    }

    public func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        guard webView === self.webView else { return }
        teardownWebViewAndFailWaiters()
    }

    public func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        guard webView === self.webView else { return }
        teardownWebViewAndFailWaiters()
    }

    public func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        guard webView === self.webView else { return }
        teardownWebViewAndFailWaiters()
    }

    // MARK: - Bundle Assets & Renderer HTML

    private static func katexBundleDirectoryURL() -> URL? {
        if let url = Bundle.main.url(forResource: "katex.min", withExtension: "js") {
            return url.deletingLastPathComponent()
        }
        if let url = Bundle.main.url(forResource: "katex.min", withExtension: "js", subdirectory: "katex") {
            return url.deletingLastPathComponent()
        }
        if let url = Bundle.main.url(forResource: "katex.min", withExtension: "js", subdirectory: "Resources/katex") {
            return url.deletingLastPathComponent()
        }
        return nil
    }

    private static let rendererHTML: String = """
    <!DOCTYPE html>
    <html>
    <head>
      <meta charset="utf-8" />
      <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src 'self' data:;" />
      <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0" />
      <link rel="stylesheet" href="katex.min.css" />
      <style>
        * { box-sizing: border-box; }
        html, body {
          margin: 0;
          padding: 0;
          background: #FFFFFF;
          overflow: hidden;
          -webkit-font-smoothing: antialiased;
          font-family: -apple-system, BlinkMacSystemFont, "PingFang TC", "PingFang SC", "Hiragino Sans GB", sans-serif;
        }
        #stage {
          position: fixed;
          top: 0;
          left: 0;
          display: inline-flex;
          align-items: baseline;
          padding: 1px 2px;
          background: transparent;
          color: #000000;
          white-space: nowrap;
        }
        #stage .katex,
        .batch-row .katex {
          font-size: 1.04em !important;
          line-height: 1.18 !important;
        }
        #stage.display-mode {
          padding: 3px 4px;
        }
        #stage .katex-display,
        .batch-row .katex-display {
          margin: 0 !important;
          padding: 0 !important;
          display: inline-block !important;
        }
        #stage .katex-display > .katex,
        .batch-row .katex-display > .katex {
          display: inline-block !important;
          text-align: left !important;
        }
        #baseline-probe,
        .batch-probe {
          display: inline-block;
          width: 0;
          height: 0;
          overflow: hidden;
        }
        #batch-stage {
          position: fixed;
          top: 0;
          left: 0;
          display: none;
          flex-direction: column;
          align-items: flex-start;
          padding: 4px;
          gap: 20px;
          background: transparent;
          color: #000000;
        }
        .batch-row {
          display: inline-flex;
          align-items: baseline;
          padding: 1px 2px;
          background: transparent;
          color: #000000;
          white-space: nowrap;
        }
        .batch-row.display-mode {
          padding: 3px 4px;
        }
      </style>
      <script src="katex.min.js"></script>
      <script src="mhchem.min.js"></script>
    </head>
    <body>
      <div id="stage"><span id="formula"></span><span id="baseline-probe"></span></div>
      <div id="batch-stage"></div>
      <script>
        window.__fontsWarmed = false;
        (function warmCoreFonts() {
          if (!document.fonts || typeof document.fonts.load !== 'function') return;
          Promise.all([
            document.fonts.load('400 16px KaTeX_Main'),
            document.fonts.load('700 16px KaTeX_Main'),
            document.fonts.load('italic 400 16px KaTeX_Main'),
            document.fonts.load('italic 400 16px KaTeX_Math'),
            document.fonts.load('400 16px KaTeX_AMS'),
            document.fonts.load('400 16px KaTeX_Size1'),
            document.fonts.load('400 16px KaTeX_Size2')
          ]).then(function() {
            window.__fontsWarmed = true;
          }).catch(function() {});
        })();

        async function waitForLayoutAndFonts(el) {
          void el.offsetWidth;
          var neededFontWait = false;
          if (document.fonts && document.fonts.status !== 'loaded') {
            neededFontWait = true;
            try { await document.fonts.ready; } catch (_) {}
          }
          if (neededFontWait || !window.__fontsWarmed) {
            await new Promise(function(resolve) {
              requestAnimationFrame(function() {
                requestAnimationFrame(resolve);
              });
            });
            if (document.fonts && document.fonts.status !== 'loaded') {
              try { await document.fonts.ready; } catch (_) {}
            }
          } else {
            await new Promise(function(resolve) {
              requestAnimationFrame(resolve);
            });
          }
        }

        window.waitForPaint = async function() {
          await new Promise(function(resolve) {
            requestAnimationFrame(function() {
              requestAnimationFrame(resolve);
            });
          });
          return true;
        };

        window.setStageBg = async function(bgHex) {
          document.documentElement.style.background = bgHex || '#FFFFFF';
          document.body.style.background = bgHex || '#FFFFFF';
          await new Promise(function(resolve) { requestAnimationFrame(resolve); });
          return true;
        };

        window.renderFormula = async function(latex, displayMode, fontSizePx, textColorHex, bgHex) {
          if (typeof katex === 'undefined') {
            return { ok: false, error: 'katex_missing' };
          }
          document.documentElement.style.background = bgHex || '#FFFFFF';
          document.body.style.background = bgHex || '#FFFFFF';
          const batchStage = document.getElementById('batch-stage');
          if (batchStage) {
            batchStage.style.display = 'none';
            batchStage.textContent = '';
          }
          const stage = document.getElementById('stage');
          const formulaEl = document.getElementById('formula');
          const probe = document.getElementById('baseline-probe');
          stage.style.display = 'inline-flex';
          stage.className = displayMode ? 'display-mode' : '';
          stage.style.fontSize = fontSizePx + 'px';
          stage.style.color = textColorHex || '#000000';
          formulaEl.innerHTML = '';
          try {
            katex.render(latex, formulaEl, {
              displayMode: !!displayMode,
              throwOnError: true,
              strict: 'ignore',
              trust: false,
              output: 'html',
              maxSize: 50,
              maxExpand: 300
            });
          } catch (e) {
            return { ok: false, error: String(e && e.message || e) };
          }
          await waitForLayoutAndFonts(formulaEl);
          const stageRect = stage.getBoundingClientRect();
          const formulaRect = formulaEl.getBoundingClientRect();
          const katexHtml = formulaEl.querySelector('.katex-html');
          const htmlRect = katexHtml ? katexHtml.getBoundingClientRect() : formulaRect;
          const probeRect = probe.getBoundingClientRect();
          const left = Math.max(0, Math.floor(Math.min(stageRect.left, formulaRect.left, htmlRect.left)));
          const top = Math.max(0, Math.floor(Math.min(stageRect.top, formulaRect.top, htmlRect.top)));
          const right = Math.ceil(Math.max(stageRect.right, formulaRect.right, htmlRect.right) + 2);
          const bottom = Math.ceil(Math.max(stageRect.bottom, formulaRect.bottom, htmlRect.bottom) + 2);
          const w = Math.max(1, right - left);
          const h = Math.max(1, bottom - top);
          const baselineFromBottom = Math.max(0, bottom - probeRect.bottom);
          return {
            ok: true,
            left: left,
            top: top,
            width: w,
            height: h,
            baselineFromBottom: baselineFromBottom
          };
        };

        window.renderBatch = async function(items, bgHex) {
          if (typeof katex === 'undefined' || !Array.isArray(items)) {
            return { ok: false, error: 'katex_missing' };
          }
          document.documentElement.style.background = bgHex || '#FFFFFF';
          document.body.style.background = bgHex || '#FFFFFF';
          const singleStage = document.getElementById('stage');
          if (singleStage) {
            singleStage.style.display = 'none';
          }
          const batchStage = document.getElementById('batch-stage');
          batchStage.textContent = '';
          batchStage.style.display = 'flex';

          const nodes = [];
          for (var i = 0; i < items.length; i++) {
            var it = items[i];
            var row = document.createElement('div');
            row.className = it.displayMode ? 'batch-row display-mode' : 'batch-row';
            row.style.fontSize = it.fontSizePx + 'px';
            var formulaEl = document.createElement('span');
            var probe = document.createElement('span');
            probe.className = 'batch-probe';
            row.appendChild(formulaEl);
            row.appendChild(probe);
            var parseOk = true;
            try {
              katex.render(it.latex, formulaEl, {
                displayMode: !!it.displayMode,
                throwOnError: true,
                strict: 'ignore',
                trust: false,
                output: 'html',
                maxSize: 50,
                maxExpand: 300
              });
            } catch (_) {
              parseOk = false;
            }
            if (parseOk) {
              batchStage.appendChild(row);
            }
            nodes.push({ ok: parseOk, row: row, formulaEl: formulaEl, probe: probe });
          }

          await waitForLayoutAndFonts(batchStage);

          var results = new Array(items.length);
          var maxW = 0;
          var maxH = 0;
          var prevBottom = -1;
          var overflowed = false;
          var acceptedCount = 0;

          for (var j = 0; j < nodes.length; j++) {
            var n = nodes[j];
            if (!n.ok) {
              results[j] = { ok: false };
              continue;
            }
            if (overflowed) {
              results[j] = { ok: false, deferred: true };
              continue;
            }
            var rowRect = n.row.getBoundingClientRect();
            var formulaRect = n.formulaEl.getBoundingClientRect();
            var katexHtml = n.formulaEl.querySelector('.katex-html');
            var htmlRect = katexHtml ? katexHtml.getBoundingClientRect() : formulaRect;
            var probeRect = n.probe.getBoundingClientRect();
            var left = Math.max(0, Math.floor(Math.min(rowRect.left, formulaRect.left, htmlRect.left)));
            var top = Math.max(0, Math.floor(Math.min(rowRect.top, formulaRect.top, htmlRect.top)));
            var right = Math.ceil(Math.max(rowRect.right, formulaRect.right, htmlRect.right) + 2);
            var bottom = Math.ceil(Math.max(rowRect.bottom, formulaRect.bottom, htmlRect.bottom) + 2);
            var w = Math.max(1, right - left);
            var h = Math.max(1, bottom - top);

            // Guard against oversized surfaces or vertical glyph bleed between adjacent rows.
            if (acceptedCount > 0 && (bottom > 860 || right > 1500 || top <= prevBottom)) {
              overflowed = true;
              results[j] = { ok: false, deferred: true };
              continue;
            }
            if (acceptedCount === 0 && (bottom > 900 || right > 1600)) {
              results[j] = { ok: false, fallbackSingle: true };
              continue;
            }

            var baselineFromBottom = Math.max(0, bottom - probeRect.bottom);
            results[j] = {
              ok: true,
              left: left,
              top: top,
              width: w,
              height: h,
              baselineFromBottom: baselineFromBottom
            };
            if (right > maxW) maxW = right;
            if (bottom > maxH) maxH = bottom;
            prevBottom = bottom;
            acceptedCount++;
          }

          return {
            ok: true,
            batchWidth: maxW,
            batchHeight: maxH,
            items: results
          };
        };
      </script>
    </body>
    </html>
    """
}
