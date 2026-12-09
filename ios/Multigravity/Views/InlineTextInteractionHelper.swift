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
/// short internal `mgy-inline-copy://<nonce>/<kind>/<slotID>` URLs.
///
/// Security properties:
/// - Random per-process `nonce` rejects externally forged `mgy-inline-copy://` links.
/// - `stripSpoofedInternalLinks(in:)` neutralizes any external input carrying the internal scheme
///   before Markdown parsing runs.
/// - Bounded FIFO eviction (`maxEntries = 1024`) keeps memory strictly capped across long sessions.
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
    private static let spoofedSchemeRegex = try? NSRegularExpression(
        pattern: #"mgy-inline-copy\s*:"#,
        options: [.caseInsensitive]
    )

    private let nonce: String
    private let lock = NSLock()
    private let maxEntries = 1024
    private var nextSlotID: Int = 1
    private var entriesByID: [String: InlineCopyEntry] = [:]
    private var slotIDByEntry: [InlineCopyEntry: String] = [:]
    private var insertionOrder: [String] = []

    init() {
        let hex = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
        self.nonce = String(hex.prefix(8))
    }

    /// Registers `text` for one-tap copy and returns its internal URL.
    /// Deduplicates by `(kind, text)` and evicts oldest slots FIFO once `maxEntries` is reached.
    func register(text: String, kind: InlineCopyKind) -> URL? {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
        let entry = InlineCopyEntry(text: text, kind: kind)
        let slotID: String

        lock.lock()
        if let existingID = slotIDByEntry[entry] {
            slotID = existingID
        } else {
            while entriesByID.count >= maxEntries, !insertionOrder.isEmpty {
                let oldestID = insertionOrder.removeFirst()
                if let evicted = entriesByID.removeValue(forKey: oldestID) {
                    slotIDByEntry.removeValue(forKey: evicted)
                }
            }
            let assigned = String(nextSlotID)
            nextSlotID += 1
            entriesByID[assigned] = entry
            slotIDByEntry[entry] = assigned
            insertionOrder.append(assigned)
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
        let entry = entriesByID[slotID]
        lock.unlock()

        guard let entry, entry.kind == expectedKind else { return nil }
        return entry
    }

    /// Neutralizes any externally supplied Markdown attempting to inject `mgy-inline-copy:` links.
    static func stripSpoofedInternalLinks(in markdown: String) -> String {
        guard markdown.range(of: scheme, options: .caseInsensitive) != nil else { return markdown }
        var result = markdown
        if let regex = spoofedMarkdownLinkRegex {
            result = replaceMatches(in: result, using: regex, with: "$1")
        }
        if let regex = spoofedAngleLinkRegex {
            result = replaceMatches(in: result, using: regex, with: "")
        }
        if let regex = spoofedSchemeRegex {
            result = replaceMatches(in: result, using: regex, with: scheme)
        }
        return result
    }

    private static func replaceMatches(in text: String, using regex: NSRegularExpression, with template: String) -> String {
        regex.stringByReplacingMatches(in: text, options: [], range: NSRange(location: 0, length: (text as NSString).length), withTemplate: template)
    }

    private func makeURL(kind: InlineCopyKind, slotID: String) -> URL? {
        URL(string: "\(Self.scheme)://\(nonce)/\(kind.rawValue)/\(slotID)")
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

    var hostDisplay: String {
        if let host = url.host?.trimmingCharacters(in: .whitespacesAndNewlines), !host.isEmpty {
            if let port = url.port {
                return "\(host):\(port)"
            }
            return host
        }
        return url.absoluteString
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
                pending = nil
                onOpen(link.url)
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
