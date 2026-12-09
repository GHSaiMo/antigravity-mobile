import Foundation
import SwiftUI
import UIKit

/// Kind of inline highlighted span registered for one-tap copy inside rich Markdown text.
nonisolated enum InlineCopyKind: String, Equatable, Hashable, Sendable {
    case code
    case highlight
}

/// Resolved payload for an internal `mgy-inline-copy://` tap-to-copy action.
nonisolated struct InlineCopyEntry: Equatable, Hashable, Sendable {
    let text: String
    let kind: InlineCopyKind
}

/// Process-scoped, thread-safe registry mapping inline code and `==highlight==` spans to
/// short internal `mgy-inline-copy://<nonce>/<kind>/<slotID>` URLs, plus a bounded
/// external link label registry so `.externalLinkActionDialog` can offer "Copy Text"
/// when a link has a single unambiguous visible label.
///
/// Security & lifecycle properties:
/// - Random per-process `nonce` rejects externally forged `mgy-inline-copy://` links.
/// - `stripSpoofedInternalLinks(in:)` neutralizes Markdown/angle-bracket links carrying the
///   internal scheme outside inline code spans (backed up by post-parse `AttributedString` link stripping).
/// - Streaming spans (`isStreaming == true`) live in a separate bounded pool (`s<id>`) so 60Hz
///   streaming deltas can never evict completed message slots.
/// - Completed slots use bounded LRU batch eviction (`maxEntries = 4096`) and expose
///   `allInternalCopyLinksAlive(in:)` so `InlineMarkdownCache` / `RichTextPreparedCache`
///   automatically self-heal if an ultra-long session ever evicts old slots.
nonisolated final class InlineCopyActionRegistry: @unchecked Sendable {
    static let scheme = "mgy-inline-copy"
    static let shared = InlineCopyActionRegistry()

    private static let spoofedMarkdownLinkRegex = try? NSRegularExpression(
        pattern: #"\[([^\]]*)\]\(\s*<?\s*mgy-inline-copy\s*:[^)\n]*\)"#,
        options: [.caseInsensitive]
    )
    private static let spoofedAngleLinkRegex = try? NSRegularExpression(
        pattern: #"<\s*mgy-inline-copy\s*:[^>\n]*>"#,
        options: [.caseInsensitive]
    )

    private struct StoredSlot {
        let entry: InlineCopyEntry
        var lastAccessSeq: UInt64
    }

    private enum ExternalTitleState {
        case unique(String)
        case ambiguous
    }

    private let nonce: String
    private let lock = NSLock()

    // Completed inline copy slots (LRU batch eviction)
    private let maxEntries = 4096
    private let evictBatchSize = 512
    private var nextSlotID: Int = 1
    private var accessCounter: UInt64 = 0
    private var evictionCount: UInt64 = 0
    private var entriesByID: [String: StoredSlot] = [:]
    private var slotIDByEntry: [InlineCopyEntry: String] = [:]

    // Isolated streaming slots so intermediate streaming chunks never evict completed history
    private let maxStreamingEntries = 128
    private var nextStreamingSlotID: Int = 1
    private var streamingEntriesByID: [String: InlineCopyEntry] = [:]
    private var streamingSlotIDByEntry: [InlineCopyEntry: String] = [:]
    private var streamingInsertionOrder: [String] = []

    // Bounded external URL -> unambiguous visible label map (powers "Copy Text" action)
    private let maxExternalTitles = 512
    private var externalTitlesByKey: [String: ExternalTitleState] = [:]
    private var externalTitleOrder: [String] = []

    init() {
        let hex = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
        self.nonce = String(hex.prefix(8))
    }

    /// Registers `text` for one-tap copy and returns its internal URL.
    /// Deduplicates by `(kind, text)`. Streaming registrations never evict completed slots.
    func register(text: String, kind: InlineCopyKind, isStreaming: Bool = false) -> URL? {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
        let entry = InlineCopyEntry(text: text, kind: kind)
        let slotID: String

        lock.lock()
        if let existingID = slotIDByEntry[entry], var slot = entriesByID[existingID] {
            accessCounter &+= 1
            slot.lastAccessSeq = accessCounter
            entriesByID[existingID] = slot
            slotID = existingID
        } else if isStreaming {
            if let existingStreamingID = streamingSlotIDByEntry[entry] {
                slotID = existingStreamingID
            } else {
                while streamingEntriesByID.count >= maxStreamingEntries, !streamingInsertionOrder.isEmpty {
                    let oldestID = streamingInsertionOrder.removeFirst()
                    if let evicted = streamingEntriesByID.removeValue(forKey: oldestID) {
                        streamingSlotIDByEntry.removeValue(forKey: evicted)
                    }
                }
                let assigned = "s\(nextStreamingSlotID)"
                nextStreamingSlotID += 1
                streamingEntriesByID[assigned] = entry
                streamingSlotIDByEntry[entry] = assigned
                streamingInsertionOrder.append(assigned)
                slotID = assigned
            }
        } else {
            if entriesByID.count >= maxEntries {
                let toEvict = entriesByID
                    .sorted { $0.value.lastAccessSeq < $1.value.lastAccessSeq }
                    .prefix(evictBatchSize)
                for (oldID, oldSlot) in toEvict {
                    entriesByID.removeValue(forKey: oldID)
                    slotIDByEntry.removeValue(forKey: oldSlot.entry)
                }
                evictionCount &+= 1
            }
            accessCounter &+= 1
            let assigned = String(nextSlotID)
            nextSlotID += 1
            entriesByID[assigned] = StoredSlot(entry: entry, lastAccessSeq: accessCounter)
            slotIDByEntry[entry] = assigned
            slotID = assigned
        }
        lock.unlock()
        return makeURL(kind: kind, slotID: slotID)
    }

    static func isInternalCopyURL(_ url: URL) -> Bool {
        url.scheme?.lowercased() == scheme
    }

    static func isInternalCopyURL(_ url: URL, kind: InlineCopyKind) -> Bool {
        internalCopyKind(for: url) == kind
    }

    static func internalCopyKind(for url: URL) -> InlineCopyKind? {
        guard isInternalCopyURL(url), let first = url.path.split(separator: "/").first else { return nil }
        return InlineCopyKind(rawValue: String(first))
    }

    /// Resolves an internal copy URL after verifying the per-process `nonce` and slot kind.
    func resolve(_ url: URL) -> InlineCopyEntry? {
        guard Self.isInternalCopyURL(url),
              url.host?.lowercased() == nonce else { return nil }
        let parts = url.path.split(separator: "/")
        guard parts.count == 2,
              let expectedKind = InlineCopyKind(rawValue: String(parts[0])) else { return nil }
        let slotID = String(parts[1])

        lock.lock()
        let entry: InlineCopyEntry?
        if slotID.hasPrefix("s") {
            entry = streamingEntriesByID[slotID]
        } else if var slot = entriesByID[slotID] {
            accessCounter &+= 1
            slot.lastAccessSeq = accessCounter
            entriesByID[slotID] = slot
            entry = slot.entry
        } else {
            entry = nil
        }
        lock.unlock()

        guard let entry, entry.kind == expectedKind else { return nil }
        return entry
    }

    /// Verifies that every internal copy link embedded in a cached `AttributedString` still resolves.
    /// O(1) fast path when no completed entries have ever been evicted.
    func allInternalCopyLinksAlive(in attr: AttributedString) -> Bool {
        lock.lock()
        let hasEvicted = evictionCount > 0
        lock.unlock()
        guard hasEvicted else { return true }

        for run in attr.runs {
            guard let link = run.link, Self.isInternalCopyURL(link) else { continue }
            if resolve(link) == nil {
                return false
            }
        }
        return true
    }

    /// Records a visible Markdown link label for an external `http(s)` URL.
    /// If the same URL is also rendered bare or under a different label, marks it `.ambiguous`
    /// so `.externalLinkActionDialog` never offers a mismatched "Copy Text" label.
    func registerExternalLinkTitle(_ rawTitle: String, for url: URL) {
        let key = Self.externalTitleKey(for: url)
        let trimmed = rawTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedURL = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedNoSlash = trimmed.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let urlNoSlash = normalizedURL.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let isDistinctTitle = !trimmed.isEmpty
            && trimmed.caseInsensitiveCompare(normalizedURL) != .orderedSame
            && trimmedNoSlash.caseInsensitiveCompare(urlNoSlash) != .orderedSame

        lock.lock()
        if let existing = externalTitlesByKey[key] {
            switch existing {
            case .ambiguous:
                break
            case .unique(let prev):
                if !isDistinctTitle || prev != trimmed {
                    externalTitlesByKey[key] = .ambiguous
                }
            }
        } else {
            if externalTitlesByKey.count >= maxExternalTitles {
                let dropCount = min(128, externalTitleOrder.count)
                for i in 0..<dropCount {
                    externalTitlesByKey.removeValue(forKey: externalTitleOrder[i])
                }
                externalTitleOrder.removeFirst(dropCount)
            }
            externalTitlesByKey[key] = isDistinctTitle ? .unique(trimmed) : .ambiguous
            externalTitleOrder.append(key)
        }
        lock.unlock()
    }

    /// Returns the unambiguous visible label for an external `http(s)` URL, if any.
    func resolveExternalLinkTitle(for url: URL) -> String? {
        let key = Self.externalTitleKey(for: url)
        lock.lock()
        let state = externalTitlesByKey[key]
        lock.unlock()
        if case .unique(let title) = state {
            return title
        }
        return nil
    }

    private static func externalTitleKey(for url: URL) -> String {
        guard var comps = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            return url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        if let s = comps.scheme { comps.scheme = s.lowercased() }
        if let h = comps.host { comps.host = h.lowercased() }
        return (comps.url?.absoluteString ?? url.absoluteString).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Neutralizes externally supplied Markdown/angle-bracket links attempting to inject
    /// `mgy-inline-copy:` outside backtick code spans, leaving literal inline code untouched.
    /// Backed up post-parse by stripping any surviving `isInternalCopyURL` attribute runs.
    static func stripSpoofedInternalLinks(in markdown: String) -> String {
        guard markdown.range(of: scheme, options: .caseInsensitive) != nil else { return markdown }
        func stripSegment(_ segment: String) -> String {
            guard segment.range(of: scheme, options: .caseInsensitive) != nil else { return segment }
            var result = segment
            if let regex = spoofedMarkdownLinkRegex {
                result = replaceMatches(in: result, using: regex, with: "$1")
            }
            if let regex = spoofedAngleLinkRegex {
                result = replaceMatches(in: result, using: regex, with: "")
            }
            return result
        }
        guard markdown.contains("`") else {
            return stripSegment(markdown)
        }
        return MarkdownContentView.splitCodeSpans(in: markdown).map { seg in
            seg.isCode ? seg.content : stripSegment(seg.content)
        }.joined()
    }

    private static func replaceMatches(in text: String, using regex: NSRegularExpression, with template: String) -> String {
        regex.stringByReplacingMatches(in: text, options: [], range: NSRange(location: 0, length: (text as NSString).length), withTemplate: template)
    }

    private func makeURL(kind: InlineCopyKind, slotID: String) -> URL? {
        URL(string: "\(Self.scheme)://\(nonce)/\(kind.rawValue)/\(slotID)")
    }
}

/// Environment hook allowing dedicated GitHub PR pill cards to open `GitHubPRDetailSheet`
/// directly in one tap without tripping the inline external link confirmation dialog.
private struct OpenGitHubPRDetailKey: EnvironmentKey {
    static let defaultValue: (@MainActor (URL) -> Void)? = nil
}

extension EnvironmentValues {
    var openGitHubPRDetail: (@MainActor (URL) -> Void)? {
        get { self[OpenGitHubPRDetailKey.self] }
        set { self[OpenGitHubPRDetailKey.self] = newValue }
    }
}

/// Pending external `http(s)` link awaiting user confirmation ("Open" vs "Copy").
nonisolated struct PendingExternalLink: Identifiable, Equatable, Sendable {
    let id: UUID
    let url: URL
    let displayTitle: String?

    init(id: UUID = UUID(), url: URL, displayTitle: String? = nil) {
        self.id = id
        self.url = url
        self.displayTitle = displayTitle
    }

    var shouldOfferCopyTitle: Bool {
        guard let rawTitle = displayTitle?.trimmingCharacters(in: .whitespacesAndNewlines),
              !rawTitle.isEmpty else {
            return false
        }
        let rawURL = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
        if rawTitle.caseInsensitiveCompare(rawURL) == .orderedSame {
            return false
        }
        let trimmedTitle = rawTitle.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let trimmedURL = rawURL.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return trimmedTitle.caseInsensitiveCompare(trimmedURL) != .orderedSame
    }
}

/// Copies an inline code or highlight entry directly to the system pasteboard with haptic + HUD feedback.
@MainActor
func performInlineCopy(_ entry: InlineCopyEntry) {
    UIPasteboard.general.string = entry.text
    UIImpactFeedbackGenerator(style: .light).impactOccurred()
    CopiedHUD.show(entry.kind == .code ? String(localized: "已复制代码") : String(localized: "已复制高亮文本"))
}

private struct ExternalLinkActionDialogModifier: ViewModifier {
    @Binding var pending: PendingExternalLink?
    let onOpen: (URL) -> Void

    func body(content: Content) -> some View {
        content.confirmationDialog(
            String(localized: "外部链接操作"),
            isPresented: Binding(
                get: { pending != nil },
                set: { isPresented in
                    if !isPresented {
                        pending = nil
                    }
                }
            ),
            titleVisibility: .visible,
            presenting: pending
        ) { link in
            Button(String(localized: "打开链接")) {
                let targetURL = link.url
                pending = nil
                // Defer slightly past UIAlertController's dismissal transition so SwiftUI .sheet
                // presentations (SafariWebViewSheet / GitHubPRDetailSheet) are never dropped by UIKit.
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                    onOpen(targetURL)
                }
            }
            Button(String(localized: "复制链接")) {
                pending = nil
                UIPasteboard.general.string = link.url.absoluteString
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                CopiedHUD.show(String(localized: "已复制链接"))
            }
            if link.shouldOfferCopyTitle,
               let title = link.displayTitle?.trimmingCharacters(in: .whitespacesAndNewlines),
               !title.isEmpty {
                Button(String(localized: "复制文字")) {
                    pending = nil
                    UIPasteboard.general.string = title
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    CopiedHUD.show(String(localized: "已复制"))
                }
            }
            Button(String(localized: "取消"), role: .cancel) {
                pending = nil
            }
        } message: { link in
            Text(link.url.absoluteString)
        }
    }
}

extension View {
    func externalLinkActionDialog(
        pending: Binding<PendingExternalLink?>,
        onOpen: @escaping (URL) -> Void
    ) -> some View {
        modifier(ExternalLinkActionDialogModifier(pending: pending, onOpen: onOpen))
    }
}
