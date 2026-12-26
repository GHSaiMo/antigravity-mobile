import Foundation

extension AppUILanguage {
    /// Localized gesture guide filename matching the bundled static pages.
    var gestureGuideFilename: String {
        let slug = self == .zhHans ? "zh" : rawValue.lowercased()
        return self == .en ? "gestures.html" : "\(slug)-gestures.html"
    }
}

/// Pure local-bundle store for the embedded gesture guide.
/// Serves only the version-matched snapshot packaged inside the app bundle
/// (20 locales + CSS + JS) with zero network requests and no remote override.
final class GestureGuideCacheStore: @unchecked Sendable {
    static let shared = GestureGuideCacheStore()

    static let scheme = "mgy-gestures"
    static let host = "multigravity.app"

    private static let emptySvgData = Data("<svg xmlns=\"http://www.w3.org/2000/svg\"/>".utf8)
    private static let htmlTagRegex = try! NSRegularExpression(pattern: "<html\\b([^>]*)>", options: [.caseInsensitive])
    private static let embeddedAttrRegex = try! NSRegularExpression(
        pattern: "\\s+data-(?:embedded|theme)\\s*=\\s*\"[^\"]*\"",
        options: [.caseInsensitive]
    )

    private enum AssetKind {
        case html(filename: String)
        case css
        case js

        var cacheKey: String {
            switch self {
            case .html(let filename): return filename
            case .css: return "css/gestures.css"
            case .js: return "js/gestures.js"
            }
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
    private let bundle: Bundle
    private let legacyCacheDirectory: URL?
    private var legacyCacheCleaned = false
    private var memoryCache: [String: Data] = [:]

    init(legacyCacheDirectory: URL? = nil, bundle: Bundle = .main) {
        self.bundle = bundle
        if let legacyCacheDirectory {
            self.legacyCacheDirectory = legacyCacheDirectory
        } else if let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first {
            self.legacyCacheDirectory = caches.appendingPathComponent("GestureGuideCache", isDirectory: true)
        } else {
            self.legacyCacheDirectory = nil
        }
    }

    func schemeURL(for language: AppUILanguage, isDark: Bool) -> URL {
        let theme = isDark ? "dark" : "light"
        return URL(string: "\(Self.scheme)://\(Self.host)/\(language.gestureGuideFilename)#share&from=ios&theme=\(theme)")!
    }

    /// Synchronously resolves a bundled guide asset for `WKURLSchemeHandler`.
    func loadResource(for url: URL, isDark: Bool) -> (data: Data, mimeType: String)? {
        guard url.scheme == Self.scheme, url.host == Self.host else { return nil }
        cleanupLegacyDiskCacheOnce()
        let rawPath = url.path

        if rawPath == "/css/gestures.css" {
            guard let data = readBundledAsset(.css) else { return nil }
            return (data, AssetKind.css.mimeType)
        }
        if rawPath == "/js/gestures.js" {
            guard let data = readBundledAsset(.js) else { return nil }
            return (data, AssetKind.js.mimeType)
        }
        if rawPath == "/icons/logo.svg" {
            return (Self.emptySvgData, "image/svg+xml")
        }
        if rawPath.wholeMatch(of: #/\/(?:[a-z-]+-)?gestures\.html/#) != nil {
            let filename = String(rawPath.dropFirst())
            guard let rawHtml = readBundledAsset(.html(filename: filename)) ?? readBundledAsset(.html(filename: "gestures.html")) else {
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

    // MARK: - Zero-Flash HTML Attribute Injection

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

    // MARK: - Bundle Lookup & Legacy Cache Cleanup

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

    private func cleanupLegacyDiskCacheOnce() {
        let dirToRemove: URL?
        lock.lock()
        if legacyCacheCleaned {
            dirToRemove = nil
        } else {
            legacyCacheCleaned = true
            dirToRemove = legacyCacheDirectory
        }
        lock.unlock()

        guard let dirToRemove else { return }
        Task.detached(priority: .utility) {
            let fm = FileManager.default
            if fm.fileExists(atPath: dirToRemove.path) {
                try? fm.removeItem(at: dirToRemove)
            }
        }
    }

    private func readBundledAsset(_ asset: AssetKind) -> Data? {
        let key = asset.cacheKey
        lock.lock()
        if let cached = memoryCache[key] {
            lock.unlock()
            return cached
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
}
