import CoreText
import Foundation
import SwiftUI
import UIKit

private struct ShareCardUseNordKey: EnvironmentKey {
    static let defaultValue: Bool? = nil
}

private struct ShareCardThemeIDKey: EnvironmentKey {
    static let defaultValue: String? = nil
}

extension EnvironmentValues {
    public var shareCardUseNord: Bool? {
        get { self[ShareCardUseNordKey.self] }
        set { self[ShareCardUseNordKey.self] = newValue }
    }

    public var shareCardThemeID: String? {
        get { self[ShareCardThemeIDKey.self] }
        set { self[ShareCardThemeIDKey.self] = newValue }
    }
}

/// Zero-dependency offline code syntax highlighter with bounded LRU/NSCache memoization.
/// Produces adaptive Light/Dark `AttributedString` values without WebViews or remote assets.
public enum CodeSyntaxHighlighter {
    private final class Entry: NSObject {
        let source: String
        let attributed: AttributedString
        init(source: String, attributed: AttributedString) {
            self.source = source
            self.attributed = attributed
        }
    }

    private nonisolated final class NSEntry: NSObject, @unchecked Sendable {
        let source: String
        let attributed: NSAttributedString
        init(source: String, attributed: NSAttributedString) {
            self.source = source
            self.attributed = attributed
        }
    }

    private nonisolated static let streamingSlotLock = NSLock()
    nonisolated(unsafe) private static var streamingSlot: (key: String, source: String, attributed: AttributedString)? = nil
    nonisolated(unsafe) private static var nsStreamingSlot: (key: String, source: String, attributed: NSAttributedString)? = nil

    nonisolated(unsafe) private static let cache: NSCache<NSString, Entry> = {
        let c = NSCache<NSString, Entry>()
        c.countLimit = 96
        c.totalCostLimit = 4 * 1024 * 1024
        NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: nil
        ) { _ in
            c.removeAllObjects()
            streamingSlotLock.lock()
            streamingSlot = nil
            streamingSlotLock.unlock()
        }
        return c
    }()

    nonisolated(unsafe) private static let nsCache: NSCache<NSString, NSEntry> = {
        let c = NSCache<NSString, NSEntry>()
        c.countLimit = 96
        c.totalCostLimit = 4 * 1024 * 1024
        NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: nil
        ) { _ in
            c.removeAllObjects()
            streamingSlotLock.lock()
            nsStreamingSlot = nil
            streamingSlotLock.unlock()
        }
        return c
    }()

    private nonisolated static let maxHighlightUTF16Length = 24_000
    public nonisolated static let asyncHighlightUTF16Threshold = 400

    public nonisolated static func clearCache() {
        cache.removeAllObjects()
        nsCache.removeAllObjects()
        streamingSlotLock.lock()
        streamingSlot = nil
        nsStreamingSlot = nil
        streamingSlotLock.unlock()
    }

    private nonisolated static func resolveCacheIdentity(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool,
        themeID: String?
    ) -> (utf16Len: Int, normLang: String, resolvedKey: String, cacheKeyStr: String)? {
        let utf16Len = (code as NSString).length
        guard utf16Len > 0, utf16Len <= maxHighlightUTF16Length else {
            return nil
        }
        let normLang = normalizeLanguage(language)
        if normLang == "text" {
            return nil
        }
        let resolvedKey: String
        if let themeID, !themeID.isEmpty {
            resolvedKey = themeID
        } else if useNord {
            resolvedKey = "nord"
        } else {
            resolvedKey = isDark ? "default-dark" : "default-light"
        }
        let cacheKeyStr = "\(resolvedKey):\(isDark ? 1 : 0):\(normLang):\(utf16Len):\(code.hashValue)"
        return (utf16Len, normLang, resolvedKey, cacheKeyStr)
    }

    public static func cachedHighlight(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool = false,
        themeID: String? = nil,
        isStreaming: Bool = false
    ) -> AttributedString? {
        guard let id = resolveCacheIdentity(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID
        ) else {
            return AttributedString(code)
        }
        if let hit = cache.object(forKey: id.cacheKeyStr as NSString), hit.source == code {
            return hit.attributed
        }
        if isStreaming {
            streamingSlotLock.lock()
            let slotHit = (streamingSlot?.key == id.cacheKeyStr && streamingSlot?.source == code) ? streamingSlot?.attributed : nil
            streamingSlotLock.unlock()
            if let slotHit {
                return slotHit
            }
        }
        return nil
    }

    private typealias Palette = ThemeSyntaxPalette

    private nonisolated static let rRegex = try? NSRegularExpression(
        pattern: #"(#[^\n]*)|("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*')|(```\{[rR][^}]*\}|```)|\b(0x[0-9a-fA-F]+|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?[iL]?)\b|(<-|->|<<-|->>|\|>|%>%)|\b(function|if|else|repeat|while|for|in|next|break|return|TRUE|FALSE|NULL|NA|NA_integer_|NA_real_|NA_character_|NA_complex_|Inf|NaN|library|require|source|switch|tryCatch|stop|warning|message)\b|\b([a-zA-Z.][a-zA-Z0-9._]*)(?=\s*\()"#,
        options: []
    )

    private nonisolated static let jsonRegex = try? NSRegularExpression(
        pattern: #"("(?:\\.|[^"\\])*")\s*:|("(?:\\.|[^"\\])*")|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)"#,
        options: []
    )

    private nonisolated static let yamlRegex = try? NSRegularExpression(
        pattern: #"(#[^\n]*)|^(\s*[\w.-]+)\s*:|("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')|\b(true|false|null|yes|no)\b|(\b-?\d+(?:\.\d+)?\b)"#,
        options: [.anchorsMatchLines]
    )

    private nonisolated static let markupRegex = try? NSRegularExpression(
        pattern: #"(<!--[\s\S]*?-->)|(</?[\w:-]+)|(\s[\w:-]+)(?==)|("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')"#,
        options: []
    )

    private nonisolated static let codeRegex = try? NSRegularExpression(
        pattern: #"(\/\/[^\n]*|\/\*[\s\S]*?\*\/|#(?!!\[)[^\n]*)|("""[\s\S]*?"""|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`)|(@[A-Za-z_]\w*)|\b(0x[0-9a-fA-F_]+|0b[01_]+|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\b|\b(func|fn|def|function|return|if|else|elif|for|while|loop|match|switch|case|default|break|continue|struct|class|enum|interface|trait|protocol|extension|impl|type|typealias|import|from|export|package|module|pub|public|private|internal|fileprivate|protected|static|final|const|let|var|val|mut|async|await|try|catch|throw|throws|defer|go|select|chan|range|in|as|is|nil|null|None|True|False|true|false|self|Self|super|this|new|guard|where|actor|nonisolated|some|any|override|open|suspend|data|sealed|companion|object)\b|\b([A-Z][A-Za-z0-9_]*)\b|\b([a-zA-Z_]\w*)(?=\s*\()"#,
        options: []
    )

    public static func highlight(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool = false,
        themeID: String? = nil,
        isStreaming: Bool = false
    ) -> AttributedString {
        guard let id = resolveCacheIdentity(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID
        ) else {
            return AttributedString(code)
        }
        let utf16Len = id.utf16Len
        let normLang = id.normLang
        let resolvedKey = id.resolvedKey
        let cacheKeyStr = id.cacheKeyStr
        let cacheKey = cacheKeyStr as NSString
        if let hit = cache.object(forKey: cacheKey), hit.source == code {
            return hit.attributed
        }
        if isStreaming {
            streamingSlotLock.lock()
            let slotHit = (streamingSlot?.key == cacheKeyStr && streamingSlot?.source == code) ? streamingSlot?.attributed : nil
            streamingSlotLock.unlock()
            if let slotHit {
                return slotHit
            }
        }

        let palette = ThemePresetCatalog.findByThemeKey(resolvedKey, fallbackIsDark: isDark).syntax
        let nsAttr = buildHighlightedNSAttributed(
            code: code,
            utf16Len: utf16Len,
            normLang: normLang,
            palette: palette,
            baseAttributes: nil,
            includeCoreTextCGColor: false
        )

        let result = (try? AttributedString(nsAttr, including: \.uiKit)) ?? AttributedString(code)
        if isStreaming {
            streamingSlotLock.lock()
            streamingSlot = (cacheKeyStr, code, result)
            streamingSlotLock.unlock()
        } else {
            cache.setObject(Entry(source: code, attributed: result), forKey: cacheKey, cost: max(64, utf16Len * 8))
        }
        return result
    }

    public nonisolated static func cachedHighlightNSAttributed(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool = false,
        themeID: String? = nil,
        fontSize: CGFloat,
        defaultTextColor: UIColor,
        isStreaming: Bool = false
    ) -> NSAttributedString? {
        let font = UIFont.monospacedSystemFont(ofSize: fontSize, weight: .regular)
        guard let id = resolveCacheIdentity(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID
        ) else {
            return NSAttributedString(string: code, attributes: [
                .font: font,
                .foregroundColor: defaultTextColor,
                NSAttributedString.Key(kCTForegroundColorAttributeName as String): defaultTextColor.cgColor
            ])
        }
        let fontBucket = Int((fontSize * 2).rounded())
        let nsKeyStr = "ns:\(fontBucket):\(id.cacheKeyStr)"
        if let hit = nsCache.object(forKey: nsKeyStr as NSString), hit.source == code {
            return hit.attributed
        }
        if isStreaming {
            streamingSlotLock.lock()
            let slotHit = (nsStreamingSlot?.key == nsKeyStr && nsStreamingSlot?.source == code) ? nsStreamingSlot?.attributed : nil
            streamingSlotLock.unlock()
            if let slotHit {
                return slotHit
            }
        }
        return nil
    }

    public nonisolated static func highlightNSAttributed(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool = false,
        themeID: String? = nil,
        palette: ThemeSyntaxPalette,
        fontSize: CGFloat,
        defaultTextColor: UIColor,
        isStreaming: Bool = false
    ) -> NSAttributedString {
        let font = UIFont.monospacedSystemFont(ofSize: fontSize, weight: .regular)
        let baseAttributes: [NSAttributedString.Key: Any] = [
            .font: font,
            .foregroundColor: defaultTextColor,
            NSAttributedString.Key(kCTForegroundColorAttributeName as String): defaultTextColor.cgColor
        ]
        guard let id = resolveCacheIdentity(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID
        ) else {
            return NSAttributedString(string: code, attributes: baseAttributes)
        }
        let fontBucket = Int((fontSize * 2).rounded())
        let nsKeyStr = "ns:\(fontBucket):\(id.cacheKeyStr)"
        let nsKey = nsKeyStr as NSString
        if let hit = nsCache.object(forKey: nsKey), hit.source == code {
            return hit.attributed
        }
        if isStreaming {
            streamingSlotLock.lock()
            let slotHit = (nsStreamingSlot?.key == nsKeyStr && nsStreamingSlot?.source == code) ? nsStreamingSlot?.attributed : nil
            streamingSlotLock.unlock()
            if let slotHit {
                return slotHit
            }
        }

        let built = buildHighlightedNSAttributed(
            code: code,
            utf16Len: id.utf16Len,
            normLang: id.normLang,
            palette: palette,
            baseAttributes: baseAttributes,
            includeCoreTextCGColor: true
        )
        let immutable = NSAttributedString(attributedString: built)
        if isStreaming {
            streamingSlotLock.lock()
            nsStreamingSlot = (nsKeyStr, code, immutable)
            streamingSlotLock.unlock()
        } else {
            nsCache.setObject(NSEntry(source: code, attributed: immutable), forKey: nsKey, cost: max(64, id.utf16Len * 8))
        }
        return immutable
    }

    public nonisolated static func prewarmHighlightNSAttributed(
        code: String,
        language: String,
        isDark: Bool,
        useNord: Bool = false,
        themeID: String? = nil,
        palette: ThemeSyntaxPalette,
        fontSize: CGFloat,
        defaultTextColor: UIColor
    ) {
        _ = highlightNSAttributed(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID,
            palette: palette,
            fontSize: fontSize,
            defaultTextColor: defaultTextColor,
            isStreaming: false
        )
    }

    private nonisolated static func buildHighlightedNSAttributed(
        code: String,
        utf16Len: Int,
        normLang: String,
        palette: ThemeSyntaxPalette,
        baseAttributes: [NSAttributedString.Key: Any]?,
        includeCoreTextCGColor: Bool
    ) -> NSMutableAttributedString {
        let nsAttr = NSMutableAttributedString(string: code, attributes: baseAttributes)
        let fullRange = NSRange(location: 0, length: utf16Len)
        let ctFgKey = NSAttributedString.Key(kCTForegroundColorAttributeName as String)

        func applyColor(_ color: UIColor, range: NSRange) {
            nsAttr.addAttribute(.foregroundColor, value: color, range: range)
            if includeCoreTextCGColor {
                nsAttr.addAttribute(ctFgKey, value: color.cgColor, range: range)
            }
        }

        nsAttr.beginEditing()
        switch normLang {
        case "diff":
            highlightDiff(code: code, into: nsAttr, palette: palette, includeCoreTextCGColor: includeCoreTextCGColor)
        case "r":
            if let regex = rRegex {
                for m in regex.matches(in: code, range: fullRange) {
                    if m.range(at: 1).location != NSNotFound {
                        applyColor(palette.comment, range: m.range(at: 1))
                    } else if m.range(at: 2).location != NSNotFound {
                        applyColor(palette.string, range: m.range(at: 2))
                    } else if m.range(at: 3).location != NSNotFound {
                        applyColor(palette.property, range: m.range(at: 3))
                    } else if m.range(at: 4).location != NSNotFound {
                        applyColor(palette.number, range: m.range(at: 4))
                    } else if m.range(at: 5).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 5))
                    } else if m.range(at: 6).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 6))
                    } else if m.range(at: 7).location != NSNotFound {
                        applyColor(palette.function, range: m.range(at: 7))
                    }
                }
            }
        case "json":
            if let regex = jsonRegex {
                for m in regex.matches(in: code, range: fullRange) {
                    if m.range(at: 1).location != NSNotFound {
                        applyColor(palette.property, range: m.range(at: 1))
                    } else if m.range(at: 2).location != NSNotFound {
                        applyColor(palette.string, range: m.range(at: 2))
                    } else if m.range(at: 3).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 3))
                    } else if m.range(at: 4).location != NSNotFound {
                        applyColor(palette.number, range: m.range(at: 4))
                    }
                }
            }
        case "yaml":
            if let regex = yamlRegex {
                for m in regex.matches(in: code, range: fullRange) {
                    if m.range(at: 1).location != NSNotFound {
                        applyColor(palette.comment, range: m.range(at: 1))
                    } else if m.range(at: 2).location != NSNotFound {
                        applyColor(palette.property, range: m.range(at: 2))
                    } else if m.range(at: 3).location != NSNotFound {
                        applyColor(palette.string, range: m.range(at: 3))
                    } else if m.range(at: 4).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 4))
                    } else if m.range(at: 5).location != NSNotFound {
                        applyColor(palette.number, range: m.range(at: 5))
                    }
                }
            }
        case "markup":
            if let regex = markupRegex {
                for m in regex.matches(in: code, range: fullRange) {
                    if m.range(at: 1).location != NSNotFound {
                        applyColor(palette.comment, range: m.range(at: 1))
                    } else if m.range(at: 2).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 2))
                    } else if m.range(at: 3).location != NSNotFound {
                        applyColor(palette.property, range: m.range(at: 3))
                    } else if m.range(at: 4).location != NSNotFound {
                        applyColor(palette.string, range: m.range(at: 4))
                    }
                }
            }
        default:
            if let regex = codeRegex {
                for m in regex.matches(in: code, range: fullRange) {
                    if m.range(at: 1).location != NSNotFound {
                        applyColor(palette.comment, range: m.range(at: 1))
                    } else if m.range(at: 2).location != NSNotFound {
                        applyColor(palette.string, range: m.range(at: 2))
                    } else if m.range(at: 3).location != NSNotFound {
                        applyColor(palette.function, range: m.range(at: 3))
                    } else if m.range(at: 4).location != NSNotFound {
                        applyColor(palette.number, range: m.range(at: 4))
                    } else if m.range(at: 5).location != NSNotFound {
                        applyColor(palette.keyword, range: m.range(at: 5))
                    } else if m.range(at: 6).location != NSNotFound {
                        applyColor(palette.typeName, range: m.range(at: 6))
                    } else if m.range(at: 7).location != NSNotFound {
                        applyColor(palette.function, range: m.range(at: 7))
                    }
                }
            }
        }
        nsAttr.endEditing()
        return nsAttr
    }

    private nonisolated static func highlightDiff(
        code: String,
        into nsAttr: NSMutableAttributedString,
        palette: ThemeSyntaxPalette,
        includeCoreTextCGColor: Bool
    ) {
        let ctFgKey = NSAttributedString.Key(kCTForegroundColorAttributeName as String)
        let nsStr = code as NSString
        var lineStart = 0
        let total = nsStr.length
        while lineStart < total {
            let lineRange = nsStr.lineRange(for: NSRange(location: lineStart, length: 0))
            if lineRange.length > 0 {
                let firstChar = nsStr.character(at: lineRange.location)
                if firstChar == 0x2B /* '+' */ {
                    nsAttr.addAttribute(.foregroundColor, value: palette.diffAdd, range: lineRange)
                    if includeCoreTextCGColor {
                        nsAttr.addAttribute(ctFgKey, value: palette.diffAdd.cgColor, range: lineRange)
                    }
                } else if firstChar == 0x2D /* '-' */ {
                    nsAttr.addAttribute(.foregroundColor, value: palette.diffDel, range: lineRange)
                    if includeCoreTextCGColor {
                        nsAttr.addAttribute(ctFgKey, value: palette.diffDel.cgColor, range: lineRange)
                    }
                } else if firstChar == 0x40 /* '@' */ {
                    nsAttr.addAttribute(.foregroundColor, value: palette.function, range: lineRange)
                    if includeCoreTextCGColor {
                        nsAttr.addAttribute(ctFgKey, value: palette.function.cgColor, range: lineRange)
                    }
                }
            }
            lineStart = NSMaxRange(lineRange)
        }
    }

    private nonisolated static func normalizeLanguage(_ raw: String) -> String {
        let s = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch s {
        case "txt", "plain", "plaintext", "output", "log":
            return "text"
        case "json", "jsonc", "jsonl":
            return "json"
        case "yaml", "yml", "toml":
            return "yaml"
        case "diff", "patch":
            return "diff"
        case "html", "xml", "svg":
            return "markup"
        case "r", "rmd", "rmarkdown", "rprofile", "renviron", "namespace":
            return "r"
        default:
            return "code"
        }
    }
}
