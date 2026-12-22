import Foundation
import SwiftUI
import UIKit
import UIKit.UIGestureRecognizerSubclass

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

private struct AddQuoteFromEmbedKey: EnvironmentKey {
    static let defaultValue: (@MainActor (String) -> Void)? = nil
}

extension EnvironmentValues {
    var openGitHubPRDetail: (@MainActor (URL) -> Void)? {
        get { self[OpenGitHubPRDetailKey.self] }
        set { self[OpenGitHubPRDetailKey.self] = newValue }
    }

    var addQuoteFromEmbed: (@MainActor (String) -> Void)? {
        get { self[AddQuoteFromEmbedKey.self] }
        set { self[AddQuoteFromEmbedKey.self] = newValue }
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

/// Passive window-level touch tracker that records the latest finger-down location in window
/// coordinates without ever entering UIKit's active gesture graph (`shouldReceive` returns `false`).
/// Used so `.externalLinkActionDialog` anchors its popover arrow directly onto the tapped link
/// instead of drifting to the center/top of the full-screen container on iOS 26+.
@MainActor
private final class ExternalLinkTapLocationTracker {
    static let shared = ExternalLinkTapLocationTracker()

    private var lastWindowID: ObjectIdentifier?
    private var lastPointInWindow: CGPoint?
    private var lastTouchTimestamp: CFAbsoluteTime = 0

    private init() {}

    func installIfNeeded(on window: UIWindow) {
        let alreadyInstalled = (window.gestureRecognizers ?? []).contains {
            $0 is PassiveLinkTapLocationRecognizer
        }
        guard !alreadyInstalled else { return }
        let recognizer = PassiveLinkTapLocationRecognizer { [weak self] point, timestamp, touchedWindow in
            self?.recordTouch(point: point, timestamp: timestamp, in: touchedWindow)
        }
        window.addGestureRecognizer(recognizer)
    }

    func recentTouchPoint(in window: UIWindow, maxAge: CFAbsoluteTime = 2.5) -> CGPoint? {
        guard !UIAccessibility.isVoiceOverRunning else { return nil }
        guard lastWindowID == ObjectIdentifier(window),
              let point = lastPointInWindow,
              CFAbsoluteTimeGetCurrent() - lastTouchTimestamp <= maxAge else {
            return nil
        }
        return point
    }

    private func recordTouch(point: CGPoint, timestamp: CFAbsoluteTime, in window: UIWindow) {
        lastWindowID = ObjectIdentifier(window)
        lastPointInWindow = point
        lastTouchTimestamp = timestamp
    }
}

private final class PassiveLinkTapLocationRecognizer: UIGestureRecognizer, UIGestureRecognizerDelegate {
    private let onTouch: (CGPoint, CFAbsoluteTime, UIWindow) -> Void

    init(onTouch: @escaping (CGPoint, CFAbsoluteTime, UIWindow) -> Void) {
        self.onTouch = onTouch
        super.init(target: nil, action: nil)
        cancelsTouchesInView = false
        delaysTouchesBegan = false
        delaysTouchesEnded = false
        requiresExclusiveTouchType = false
        delegate = self
    }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        if let window = (view as? UIWindow) ?? view?.window {
            onTouch(touch.location(in: window), CFAbsoluteTimeGetCurrent(), window)
        }
        // Returning false keeps this recognizer completely outside UIKit's active gesture graph:
        // zero touchesMoved callbacks during 120Hz scrolling and zero conflict with ScrollView,
        // SwipeBack, LongPress, ContextMenu, or SwiftUI Text link taps.
        return false
    }
}

/// Invisible UIKit bridge inside the overlay container that:
/// 1. Installs `ExternalLinkTapLocationTracker` on the hosting `UIWindow` on attach;
/// 2. Exposes exact `UIWindow -> overlay local` coordinate conversion (accurate inside full-screen
///    `NavigationStack` views as well as modal `.sheet` cards where SwiftUI `.global` differs from window coordinates).
private struct ExternalLinkAnchorCoordinateBridge: UIViewRepresentable {
    final class ProbeView: UIView {
        var onAttach: ((ProbeView) -> Void)?

        override init(frame: CGRect) {
            super.init(frame: frame)
            backgroundColor = .clear
            isUserInteractionEnabled = false
        }

        required init?(coder: NSCoder) {
            fatalError("init(coder:) has not been implemented")
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if let window {
                ExternalLinkTapLocationTracker.shared.installIfNeeded(on: window)
            }
            onAttach?(self)
        }

        override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
            nil
        }

        func resolveLocalAnchorPoint() -> (point: CGPoint, overlayWidth: CGFloat, isTouchAnchored: Bool)? {
            guard bounds.width > 0, bounds.height > 0 else { return nil }
            if let window,
               let windowPoint = ExternalLinkTapLocationTracker.shared.recentTouchPoint(in: window) {
                let local = convert(windowPoint, from: window)
                let hInset = min(20, bounds.width * 0.1)
                let vInset = min(16, bounds.height * 0.1)
                let clampedX = min(max(local.x, bounds.minX + hInset), bounds.maxX - hInset)
                let clampedY = min(max(local.y, bounds.minY + vInset), bounds.maxY - vInset)
                return (CGPoint(x: clampedX, y: clampedY), bounds.width, true)
            }
            return (CGPoint(x: bounds.midX, y: bounds.midY), bounds.width, false)
        }
    }

    let onBindProbe: (ProbeView) -> Void
    let onWindowAttach: (ProbeView) -> Void

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.onAttach = onWindowAttach
        onBindProbe(view)
        return view
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        uiView.onAttach = onWindowAttach
        if let window = uiView.window {
            ExternalLinkTapLocationTracker.shared.installIfNeeded(on: window)
        }
        onBindProbe(uiView)
    }
}

/// Isolated child overlay owning the positioned anchor frame and native `.confirmationDialog`
/// so anchor coordinate updates never trigger re-evaluation of the host view (`ChatView` / `MarkdownViewerSheet`).
private struct ExternalLinkAnchoredDialogOverlay: View {
    @Binding var pending: PendingExternalLink?
    let onOpenInDefaultBrowser: (URL) -> Void
    let onPreviewInApp: ((URL) -> Void)?
    let onTakeoverInHostBrowser: ((URL) -> Void)?

    @Environment(\.layoutDirection) private var layoutDirection
    @State private var probeRef = ProbeReference()
    @State private var anchorPoint: CGPoint = .zero
    @State private var overlayWidth: CGFloat = 0
    @State private var hasAnchorPoint: Bool = false
    @State private var presentedLink: PendingExternalLink? = nil
    @State private var scheduledLinkID: UUID? = nil

    private final class ProbeReference {
        weak var view: ExternalLinkAnchorCoordinateBridge.ProbeView?
    }

    // Tight ~20pt tall box centered on the tapped text line so the popover arrow points
    // right at the top (or bottom when near the nav bar) edge of the link rather than drifting away.
    private let anchorWidth: CGFloat = 4
    private let anchorHeight: CGFloat = 20

    private var anchorLeadingPadding: CGFloat {
        guard hasAnchorPoint else { return 0 }
        let logicalX: CGFloat
        if layoutDirection == .rightToLeft, overlayWidth > 0 {
            logicalX = overlayWidth - anchorPoint.x
        } else {
            logicalX = anchorPoint.x
        }
        return max(0, logicalX - anchorWidth * 0.5)
    }

    private var anchorTopPadding: CGFloat {
        guard hasAnchorPoint else { return 0 }
        return max(0, anchorPoint.y - anchorHeight * 0.5)
    }

    var body: some View {
        ZStack(alignment: .topLeading) {
            ExternalLinkAnchorCoordinateBridge(
                onBindProbe: { probe in
                    probeRef.view = probe
                },
                onWindowAttach: { probe in
                    probeRef.view = probe
                    DispatchQueue.main.async {
                        if let active = pending, presentedLink?.id != active.id, scheduledLinkID != active.id {
                            stagePresentation(for: active)
                        }
                    }
                }
            )
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .allowsHitTesting(false)

            Color.clear
                .frame(width: anchorWidth, height: anchorHeight)
                .allowsHitTesting(false)
                .confirmationDialog(
                    DevPreviewURLBuilder.isLocalhostDevURL(presentedLink?.url)
                        ? String(localized: "本地开发服务链接")
                        : String(localized: "外部链接操作"),
                    isPresented: Binding(
                        get: { presentedLink != nil },
                        set: { isPresented in
                            if !isPresented {
                                let dismissedID = presentedLink?.id
                                presentedLink = nil
                                if let dismissedID, pending?.id == dismissedID {
                                    pending = nil
                                }
                            }
                        }
                    ),
                    titleVisibility: .visible,
                    presenting: presentedLink
                ) { link in
                    if DevPreviewURLBuilder.isLocalhostDevURL(link.url) {
                        if let onPreviewInApp {
                            Button(String(localized: "实时预览电脑端页面")) {
                                let targetURL = link.url
                                presentedLink = nil
                                if pending?.id == link.id {
                                    pending = nil
                                }
                                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                                    onPreviewInApp(targetURL)
                                }
                            }
                        }
                        if let onTakeoverInHostBrowser {
                            Button(String(localized: "在宿主机浏览器中接管查看")) {
                                let targetURL = link.url
                                presentedLink = nil
                                if pending?.id == link.id {
                                    pending = nil
                                }
                                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                                    onTakeoverInHostBrowser(targetURL)
                                }
                            }
                        }
                    } else {
                        Button(String(localized: "在默认浏览器中打开")) {
                            let targetURL = link.url
                            presentedLink = nil
                            if pending?.id == link.id {
                                pending = nil
                            }
                            // Defer slightly past UIAlertController's dismissal transition so system handoff
                            // or fallback presentation is never dropped by UIKit.
                            DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                                onOpenInDefaultBrowser(targetURL)
                            }
                        }
                        if let onPreviewInApp, !MarkdownContentView.isLocalNetworkWebURL(link.url) {
                            Button(String(localized: "应用内预览")) {
                                let targetURL = link.url
                                presentedLink = nil
                                if pending?.id == link.id {
                                    pending = nil
                                }
                                // Defer slightly past UIAlertController's dismissal transition so SwiftUI
                                // .fullScreenCover / .sheet presentations (SafariWebViewSheet / GitHubPRDetailSheet)
                                // are never dropped by UIKit.
                                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                                    onPreviewInApp(targetURL)
                                }
                            }
                        }
                    }
                    Button(String(localized: "复制链接")) {
                        presentedLink = nil
                        if pending?.id == link.id {
                            pending = nil
                        }
                        UIPasteboard.general.string = link.url.absoluteString
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        CopiedHUD.show(String(localized: "已复制链接"))
                    }
                    if link.shouldOfferCopyTitle,
                       let title = link.displayTitle?.trimmingCharacters(in: .whitespacesAndNewlines),
                       !title.isEmpty {
                        Button(String(localized: "复制文字")) {
                            presentedLink = nil
                            if pending?.id == link.id {
                                pending = nil
                            }
                            UIPasteboard.general.string = title
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            CopiedHUD.show(String(localized: "已复制"))
                        }
                    }
                    Button(String(localized: "取消"), role: .cancel) {
                        presentedLink = nil
                        if pending?.id == link.id {
                            pending = nil
                        }
                    }
                } message: { link in
                    Text(link.url.absoluteString)
                }
                .padding(.leading, anchorLeadingPadding)
                .padding(.top, anchorTopPadding)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .allowsHitTesting(false)
        .onChange(of: pending) { _, newValue in
            guard let link = newValue else {
                scheduledLinkID = nil
                presentedLink = nil
                return
            }
            stagePresentation(for: link)
        }
        .onDisappear {
            scheduledLinkID = nil
            presentedLink = nil
        }
    }

    private func stagePresentation(for link: PendingExternalLink) {
        if let resolved = probeRef.view?.resolveLocalAnchorPoint() {
            anchorPoint = resolved.point
            overlayWidth = resolved.overlayWidth
            hasAnchorPoint = true
        }
        // Defer ~1 frame so SwiftUI commits the repositioned 4x20 anchor's layout frame
        // BEFORE UIKit snapshots the popover's sourceRect (eliminating stale-anchor jumps).
        scheduledLinkID = link.id
        if presentedLink != nil && presentedLink?.id != link.id {
            presentedLink = nil
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.02) {
            guard scheduledLinkID == link.id, pending?.id == link.id else { return }
            scheduledLinkID = nil
            presentedLink = link
        }
    }
}

private struct ExternalLinkActionDialogModifier: ViewModifier {
    @Binding var pending: PendingExternalLink?
    let onOpenInDefaultBrowser: (URL) -> Void
    let onPreviewInApp: ((URL) -> Void)?
    let onTakeoverInHostBrowser: ((URL) -> Void)?

    func body(content: Content) -> some View {
        content.overlay(alignment: .topLeading) {
            ExternalLinkAnchoredDialogOverlay(
                pending: $pending,
                onOpenInDefaultBrowser: onOpenInDefaultBrowser,
                onPreviewInApp: onPreviewInApp,
                onTakeoverInHostBrowser: onTakeoverInHostBrowser
            )
        }
    }
}

extension View {
    func externalLinkActionDialog(
        pending: Binding<PendingExternalLink?>,
        onOpenInDefaultBrowser: @escaping (URL) -> Void,
        onPreviewInApp: ((URL) -> Void)? = nil,
        onTakeoverInHostBrowser: ((URL) -> Void)? = nil
    ) -> some View {
        modifier(
            ExternalLinkActionDialogModifier(
                pending: pending,
                onOpenInDefaultBrowser: onOpenInDefaultBrowser,
                onPreviewInApp: onPreviewInApp,
                onTakeoverInHostBrowser: onTakeoverInHostBrowser
            )
        )
    }
}
