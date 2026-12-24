import Foundation

extension AppUILanguage {
    /// Localized gesture guide filename matching the website's static routes.
    var gestureGuideFilename: String {
        let slug = self == .zhHans ? "zh" : rawValue.lowercased()
        return self == .en ? "gestures.html" : "\(slug)-gestures.html"
    }

    var gestureGuideURL: URL {
        URL(string: "https://multigravity.app/\(gestureGuideFilename)#share&from=ios")!
    }
}

/// Three-tier local-first store for the embedded official gesture guide:
/// - L0: Bundled snapshot of the current official website pages (20 locales + CSS + JS)
/// - L1: Persistent disk cache (`Caches/GestureGuideCache`) invalidated on app baseline upgrades
/// - L2: Silent background `If-None-Match` (ETag) refresh from `https://multigravity.app`
final class GestureGuideCacheStore: @unchecked Sendable {
    static let shared = GestureGuideCacheStore()

    static let scheme = "mgy-gestures"
    static let host = "multigravity.app"
    static let maxAssetBytes = 512 * 1024

    private static let emptySvgData = Data("<svg xmlns=\"http://www.w3.org/2000/svg\"/>".utf8)
    private static let htmlTagRegex = try! NSRegularExpression(pattern: "<html\\b([^>]*)>", options: [.caseInsensitive])
    private static let embeddedAttrRegex = try! NSRegularExpression(
        pattern: "\\s+data-(?:embedded|theme)\\s*=\\s*\"[^\"]*\"",
        options: [.caseInsensitive]
    )

    private struct Manifest: Decodable {
        let baselineVersion: String
    }

    private enum AssetKind {
        case html(filename: String)
        case css
        case js

        var cacheRelativePath: String {
            switch self {
            case .html(let filename): return filename
            case .css: return "css/gestures.css"
            case .js: return "js/gestures.js"
            }
        }

        var remoteURL: URL {
            URL(string: "https://\(GestureGuideCacheStore.host)/\(cacheRelativePath)")!
        }

        var bundleFilename: String {
            switch self {
            case .html(let filename): return filename
            case .css: return "gestures.css"
            case .js: return "gestures.js"
            }
        }

        var mimeType: String {
            switch self {
            case .html: return "text/html; charset=utf-8"
            case .css: return "text/css; charset=utf-8"
            case .js: return "application/javascript; charset=utf-8"
            }
        }
    }

    private let lock = NSLock()
    private let fileManager = FileManager.default
    private let cacheDirectory: URL?
    private let baselineVersion: String
    private var memoryCache: [String: Data] = [:]
    private let session: URLSession

    init(cacheDirectory: URL? = nil, bundle: Bundle = .main) {
        self.bundle = bundle
        self.baselineVersion = Self.readBaselineVersion(from: bundle)

        let resolvedCacheDir: URL?
        if let cacheDirectory {
            resolvedCacheDir = cacheDirectory
        } else if let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first {
            resolvedCacheDir = caches.appendingPathComponent("GestureGuideCache", isDirectory: true)
        } else {
            resolvedCacheDir = nil
        }
        self.cacheDirectory = resolvedCacheDir

        let config = URLSessionConfiguration.ephemeral
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        config.urlCache = nil
        config.httpCookieStorage = nil
        config.httpShouldSetCookies = false
        config.timeoutIntervalForRequest = 8
        config.timeoutIntervalForResource = 12
        config.waitsForConnectivity = false
        self.session = URLSession(configuration: config)

        reconcileBaselineIfNeeded()
    }

    private let bundle: Bundle

    func schemeURL(for language: AppUILanguage, isDark: Bool) -> URL {
        let theme = isDark ? "dark" : "light"
        return URL(string: "\(Self.scheme)://\(Self.host)/\(language.gestureGuideFilename)#share&from=ios&theme=\(theme)")!
    }

    /// Synchronously resolves an embedded guide asset for `WKURLSchemeHandler`.
    /// Reads L1 disk/memory cache first, falling back seamlessly to L0 bundled baseline.
    func loadResource(for url: URL, isDark: Bool) -> (data: Data, mimeType: String)? {
        guard url.scheme == Self.scheme, url.host == Self.host else { return nil }
        let rawPath = url.path

        if rawPath == "/css/gestures.css" {
            guard let data = readAsset(.css) else { return nil }
            return (data, AssetKind.css.mimeType)
        }
        if rawPath == "/js/gestures.js" {
            guard let data = readAsset(.js) else { return nil }
            return (data, AssetKind.js.mimeType)
        }
        if rawPath == "/icons/logo.svg" {
            return (Self.emptySvgData, "image/svg+xml")
        }
        if rawPath.wholeMatch(of: #/\/(?:[a-z-]+-)?gestures\.html/#) != nil {
            let filename = String(rawPath.dropFirst())
            guard let rawHtml = readAsset(.html(filename: filename)) ?? readAsset(.html(filename: "gestures.html")) else {
                return nil
            }
            let prepared = Self.injectEmbeddedAttributes(
                htmlData: rawHtml,
                platform: "ios",
                theme: isDark ? "dark" : "light"
            )
            return (prepared, AssetKind.html(filename: filename).mimeType)
        }
        return nil
    }

    /// Silently checks `https://multigravity.app` for newer HTML/CSS/JS using `If-None-Match`.
    /// Validates and commits the triplet atomically.
    /// Returns `true` ONLY when live bytes actually differ from what was previously served.
    func refreshIfNeeded(for language: AppUILanguage) async -> Bool {
        let htmlAsset = AssetKind.html(filename: language.gestureGuideFilename)
        let triplet: [AssetKind] = [htmlAsset, .css, .js]

        struct FetchedAsset: Sendable {
            let kind: AssetKind
            let data: Data? // nil means 304 Not Modified
            let etag: String?
            let previousBytes: Data?
        }

        let fetched: [FetchedAsset]? = await withTaskGroup(of: FetchedAsset?.self) { group in
            for asset in triplet {
                group.addTask { [self] in
                    let previousBytes = self.readAsset(asset)
                    let existingEtag = self.readDiskEtagIfCached(asset)
                    var request = URLRequest(url: asset.remoteURL, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 8)
                    request.httpMethod = "GET"
                    if let existingEtag, !existingEtag.isEmpty {
                        request.setValue(existingEtag, forHTTPHeaderField: "If-None-Match")
                    }

                    do {
                        let (data, response) = try await self.session.data(for: request)
                        guard let http = response as? HTTPURLResponse else { return nil }

                        if http.statusCode == 304 {
                            guard self.hasDiskCache(asset) else { return nil }
                            return FetchedAsset(kind: asset, data: nil, etag: existingEtag, previousBytes: previousBytes)
                        }

                        guard http.statusCode == 200 else { return nil }
                        guard Self.isValidPayload(data, for: asset) else { return nil }

                        let newEtag = http.value(forHTTPHeaderField: "ETag")?.trimmingCharacters(in: .whitespacesAndNewlines)
                        return FetchedAsset(kind: asset, data: data, etag: newEtag, previousBytes: previousBytes)
                    } catch {
                        return nil
                    }
                }
            }

            var collected: [FetchedAsset] = []
            collected.reserveCapacity(triplet.count)
            for await result in group {
                guard let item = result else {
                    group.cancelAll()
                    return nil
                }
                collected.append(item)
            }
            return collected.count == triplet.count ? collected : nil
        }

        guard let fetched else { return false }

        // All three assets validated cleanly; commit atomically to L1.
        var didVisualContentChange = false
        for item in fetched {
            if let newData = item.data {
                if item.previousBytes != newData {
                    didVisualContentChange = true
                }
                writeDiskAsset(newData, etag: item.etag, for: item.kind)
            }
        }
        return didVisualContentChange
    }

    // MARK: - Validation & Zero-Flash HTML Attribute Injection

    static func isValidPayload(_ data: Data, for assetKind: String) -> Bool {
        guard !data.isEmpty, data.count <= maxAssetBytes else { return false }
        guard let text = String(data: data, encoding: .utf8) else { return false }
        switch assetKind {
        case "html":
            let lower = text.lowercased()
            return lower.contains("<!doctype html>")
                && text.contains("class=\"lesson\"")
                && text.contains("css/gestures.css")
                && text.contains("js/gestures.js")
        case "css":
            return text.contains("--gesture-guide")
        case "js":
            return text.contains("dataset.gestures")
        default:
            return false
        }
    }

    private static func isValidPayload(_ data: Data, for asset: AssetKind) -> Bool {
        switch asset {
        case .html: return isValidPayload(data, for: "html")
        case .css: return isValidPayload(data, for: "css")
        case .js: return isValidPayload(data, for: "js")
        }
    }

    static func injectEmbeddedAttributes(htmlData: Data, platform: String, theme: String) -> Data {
        guard let html = String(data: htmlData, encoding: .utf8) else { return htmlData }
        let fullRange = NSRange(html.startIndex..<html.endIndex, in: html)
        guard let match = htmlTagRegex.firstMatch(in: html, options: [], range: fullRange),
              let matchRange = Range(match.range, in: html),
              let attrsRange = Range(match.range(at: 1), in: html) else {
            return htmlData
        }
        let rawAttrs = String(html[attrsRange])
        let cleanedAttrs = embeddedAttrRegex.stringByReplacingMatches(
            in: rawAttrs,
            options: [],
            range: NSRange(rawAttrs.startIndex..<rawAttrs.endIndex, in: rawAttrs),
            withTemplate: ""
        )
        let replacement = "<html\(cleanedAttrs) data-embedded=\"\(platform)\" data-theme=\"\(theme)\">"
        var updated = html
        updated.replaceSubrange(matchRange, with: replacement)
        return Data(updated.utf8)
    }

    // MARK: - L0 / L1 Storage Helpers

    private static func readBaselineVersion(from bundle: Bundle) -> String {
        guard let url = bundleURL(filename: "gestures-manifest.json", in: bundle),
              let data = try? Data(contentsOf: url),
              let manifest = try? JSONDecoder().decode(Manifest.self, from: data),
              !manifest.baselineVersion.isEmpty else {
            return "v1"
        }
        return manifest.baselineVersion
    }

    private static func bundleURL(filename: String, in bundle: Bundle) -> URL? {
        let ns = filename as NSString
        let ext = ns.pathExtension
        let stem = ns.deletingPathExtension
        if let url = bundle.url(forResource: stem, withExtension: ext, subdirectory: "gestures") {
            return url
        }
        if let url = bundle.url(forResource: stem, withExtension: ext, subdirectory: "Resources/gestures") {
            return url
        }
        return bundle.url(forResource: stem, withExtension: ext)
    }

    private func reconcileBaselineIfNeeded() {
        guard let dir = cacheDirectory else { return }
        lock.lock()
        defer { lock.unlock() }

        let markerURL = dir.appendingPathComponent("baseline.txt")
        let stored = (try? String(contentsOf: markerURL, encoding: .utf8))?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if stored != baselineVersion {
            try? fileManager.removeItem(at: dir)
            try? fileManager.createDirectory(at: dir, withIntermediateDirectories: true)
            try? Data(baselineVersion.utf8).write(to: markerURL, options: .atomic)
            memoryCache.removeAll()
        }
    }

    private func diskURL(for asset: AssetKind) -> URL? {
        cacheDirectory?.appendingPathComponent(asset.cacheRelativePath)
    }

    private func etagURL(for asset: AssetKind) -> URL? {
        cacheDirectory?.appendingPathComponent(asset.cacheRelativePath + ".etag")
    }

    private func hasDiskCache(_ asset: AssetKind) -> Bool {
        guard let url = diskURL(for: asset) else { return false }
        lock.lock()
        defer { lock.unlock() }
        return fileManager.fileExists(atPath: url.path)
    }

    private func readDiskEtagIfCached(_ asset: AssetKind) -> String? {
        guard let fileURL = diskURL(for: asset), let tagURL = etagURL(for: asset) else { return nil }
        lock.lock()
        defer { lock.unlock() }
        guard fileManager.fileExists(atPath: fileURL.path),
              let raw = try? String(contentsOf: tagURL, encoding: .utf8) else {
            return nil
        }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    private func readAsset(_ asset: AssetKind) -> Data? {
        let key = asset.cacheRelativePath
        lock.lock()
        if let cached = memoryCache[key] {
            lock.unlock()
            return cached
        }
        if let fileURL = diskURL(for: asset),
           let diskData = try? Data(contentsOf: fileURL),
           Self.isValidPayload(diskData, for: asset) {
            memoryCache[key] = diskData
            lock.unlock()
            return diskData
        }
        lock.unlock()

        guard let bundledURL = Self.bundleURL(filename: asset.bundleFilename, in: bundle),
              let bundledData = try? Data(contentsOf: bundledURL) else {
            return nil
        }
        lock.lock()
        if memoryCache[key] == nil {
            memoryCache[key] = bundledData
        }
        let resolved = memoryCache[key] ?? bundledData
        lock.unlock()
        return resolved
    }

    private func writeDiskAsset(_ data: Data, etag: String?, for asset: AssetKind) {
        let key = asset.cacheRelativePath
        lock.lock()
        defer { lock.unlock() }

        memoryCache[key] = data

        guard let fileURL = diskURL(for: asset) else { return }
        let parentDir = fileURL.deletingLastPathComponent()
        try? fileManager.createDirectory(at: parentDir, withIntermediateDirectories: true)
        try? data.write(to: fileURL, options: .atomic)

        if let tagURL = etagURL(for: asset) {
            if let etag, !etag.isEmpty {
                try? Data(etag.utf8).write(to: tagURL, options: .atomic)
            } else {
                try? fileManager.removeItem(at: tagURL)
            }
        }
    }
}
