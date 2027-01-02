import Foundation
import SwiftUI
import UIKit

// MARK: - Environment Keys

private struct InlineSelectionEnabledKey: EnvironmentKey {
    static let defaultValue: Bool = false
}

private struct InlineSelectionQuoteActionKey: EnvironmentKey {
    static let defaultValue: ((String) -> Void)? = nil
}

private struct InlineSelectionSideQuestionActionKey: EnvironmentKey {
    static let defaultValue: ((String) -> Void)? = nil
}

extension EnvironmentValues {
    var inlineSelectionEnabled: Bool {
        get { self[InlineSelectionEnabledKey.self] }
        set { self[InlineSelectionEnabledKey.self] = newValue }
    }

    var inlineSelectionQuoteAction: ((String) -> Void)? {
        get { self[InlineSelectionQuoteActionKey.self] }
        set { self[InlineSelectionQuoteActionKey.self] = newValue }
    }

    var inlineSelectionSideQuestionAction: ((String) -> Void)? {
        get { self[InlineSelectionSideQuestionActionKey.self] }
        set { self[InlineSelectionSideQuestionActionKey.self] = newValue }
    }
}

// MARK: - Custom Attributed String Keys

extension NSAttributedString.Key {
    static let mgyInlineCodeSpanID = NSAttributedString.Key("com.multigravity.inlineCodeSpanID")
    static let mgyInlineCopyURL = NSAttributedString.Key("com.multigravity.inlineCopyURL")
}

// MARK: - Single Active Selection Coordinator

/// Ensures at most one inline `UITextView` holds an active selection at any moment
/// and lets blank-area taps or navigation clean up selection handles immediately.
@MainActor
final class InlineSelectionCoordinator {
    static let shared = InlineSelectionCoordinator()

    private weak var activeTextView: InlineSelectableUITextView?

    private init() {}

    func didActivateSelection(in textView: InlineSelectableUITextView) {
        if let prev = activeTextView, prev !== textView {
            prev.clearSelectionAndResign()
        }
        activeTextView = textView
    }

    func didClearSelection(in textView: InlineSelectableUITextView) {
        if activeTextView === textView {
            activeTextView = nil
        }
    }

    @discardableResult
    func clearActiveSelection() -> Bool {
        if let active = activeTextView {
            let hadSelection = active.selectedRange.length > 0
            active.clearSelectionAndResign()
            activeTextView = nil
            return hadSelection
        }
        return false
    }
}

// MARK: - Caches for Zero-Jitter Deterministic Sizing

@MainActor
final class InlineSelectableRenderCache {
    static let shared = InlineSelectableRenderCache()

    final class Entry: NSObject {
        let attributed: NSAttributedString
        let hasInlineCodePills: Bool

        init(attributed: NSAttributedString, hasInlineCodePills: Bool) {
            self.attributed = attributed
            self.hasInlineCodePills = hasInlineCodePills
        }
    }

    private let attrCache = NSCache<NSString, Entry>()
    private let heightCache = NSCache<NSString, NSValue>()
    private var memoryObserver: NSObjectProtocol?

    private init() {
        attrCache.countLimit = MarkdownMemoryPolicy.selectableRenderCacheMaxEntries
        attrCache.totalCostLimit = MarkdownMemoryPolicy.selectableRenderCacheTotalCostBytes
        heightCache.countLimit = MarkdownMemoryPolicy.selectableHeightCacheMaxEntries
        memoryObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.clearAll()
            }
        }
    }

    func cachedEntry(for key: String) -> Entry? {
        attrCache.object(forKey: key as NSString)
    }

    func storeEntry(_ entry: Entry, for key: String) {
        let len = entry.attributed.length
        guard MarkdownMemoryPolicy.shouldCacheSelectableEntry(utf16Length: len) else { return }
        let cost = Self.estimatedCostBytes(for: entry.attributed)
        attrCache.setObject(entry, forKey: key as NSString, cost: cost)
    }

    private static func estimatedCostBytes(for attributed: NSAttributedString) -> Int {
        var bytes = max(256, attributed.length * 16)
        attributed.enumerateAttribute(.attachment, in: NSRange(location: 0, length: attributed.length), options: []) { value, _, _ in
            guard let att = value as? NSTextAttachment, let cg = att.image?.cgImage else { return }
            bytes += max(256, cg.width * cg.height * 4)
        }
        return bytes
    }

    func cachedSize(contentKey: String, widthHalfPt: Int) -> CGSize? {
        let key = "\(contentKey)|w=\(widthHalfPt)" as NSString
        return heightCache.object(forKey: key)?.cgSizeValue
    }

    func storeSize(_ size: CGSize, contentKey: String, widthHalfPt: Int) {
        let key = "\(contentKey)|w=\(widthHalfPt)" as NSString
        heightCache.setObject(NSValue(cgSize: size), forKey: key)
    }

    func clearAll() {
        attrCache.removeAllObjects()
        heightCache.removeAllObjects()
    }
}

// MARK: - Custom TextKit 1 LayoutManager for Inline Code Pills

final class InlineCodePillLayoutManager: NSLayoutManager {
    var isDark: Bool = false
    var hasInlineCodePills: Bool = false

    override func drawBackground(forGlyphRange glyphsToShow: NSRange, at origin: CGPoint) {
        super.drawBackground(forGlyphRange: glyphsToShow, at: origin)

        guard hasInlineCodePills,
              let storage = textStorage,
              let ctx = UIGraphicsGetCurrentContext() else {
            return
        }

        let charRange = characterRange(forGlyphRange: glyphsToShow, actualGlyphRange: nil)
        guard charRange.length > 0 else { return }

        let fillColor = isDark
            ? UIColor.white.withAlphaComponent(0.11)
            : UIColor.label.withAlphaComponent(0.068)
        let borderColor = isDark
            ? UIColor.white.withAlphaComponent(0.09)
            : UIColor.label.withAlphaComponent(0.075)
        let hPad: CGFloat = 3.2
        let maxCornerRadius: CGFloat = 4.8

        let nsStr = storage.string as NSString
        let strLen = nsStr.length
        func isPillTrimWhitespace(_ gIdx: Int) -> Bool {
            let cIdx = self.characterIndexForGlyph(at: gIdx)
            guard cIdx >= 0 && cIdx < strLen else { return true }
            let ch = nsStr.character(at: cIdx)
            return ch == 0x0020 || ch == 0x0009 || ch == 0x000A || ch == 0x000D || ch == 0x2028 || ch == 0x2060
        }

        ctx.saveGState()
        storage.enumerateAttribute(.mgyInlineCodeSpanID, in: charRange, options: []) { value, attrRange, _ in
            guard value != nil, attrRange.length > 0 else { return }
            let spanGlyphRange = self.glyphRange(forCharacterRange: attrRange, actualCharacterRange: nil)
            guard spanGlyphRange.length > 0 else { return }

            var lineRects: [CGRect] = []
            self.enumerateLineFragments(forGlyphRange: spanGlyphRange) { lineFragRect, _, textContainer, lineGlyphRange, _ in
                var segStart = max(spanGlyphRange.location, lineGlyphRange.location)
                var segEnd = min(NSMaxRange(spanGlyphRange), NSMaxRange(lineGlyphRange))
                while segStart < segEnd && isPillTrimWhitespace(segStart) { segStart += 1 }
                while segEnd > segStart && isPillTrimWhitespace(segEnd - 1) { segEnd -= 1 }
                guard segStart < segEnd else { return }

                let subRange = NSRange(location: segStart, length: segEnd - segStart)
                let hBounds = self.boundingRect(forGlyphRange: subRange, in: textContainer)
                guard hBounds.width > 0.5 else { return }

                let firstCharIdx = self.characterIndexForGlyph(at: segStart)
                let codeFont = (firstCharIdx >= 0 && firstCharIdx < strLen)
                    ? (storage.attribute(.font, at: firstCharIdx, effectiveRange: nil) as? UIFont)
                    : nil
                let ascender = codeFont?.ascender ?? 12.5
                let descender = abs(codeFont?.descender ?? -3.2)
                let baselineY = lineFragRect.minY + self.location(forGlyphAt: segStart).y
                let tightTop = max(lineFragRect.minY, baselineY - ascender)
                let tightHeight = max(1, min(lineFragRect.maxY, baselineY + descender) - tightTop)

                let r = CGRect(
                    x: hBounds.minX + origin.x,
                    y: tightTop + origin.y,
                    width: hBounds.width,
                    height: tightHeight
                )
                lineRects.append(r)
            }

            guard !lineRects.isEmpty else { return }
            for (idx, r) in lineRects.enumerated() {
                let isFirst = (idx == 0)
                let isLast = (idx == lineRects.count - 1)
                let leftPad = isFirst ? hPad : 2.6
                let rightPad = isLast ? hPad : 2.6
                let pillRect = CGRect(
                    x: r.minX - leftPad,
                    y: r.minY - 1.2,
                    width: r.width + leftPad + rightPad,
                    height: r.height + 2.4
                )
                let radius = min(maxCornerRadius, pillRect.height * 0.28)
                let path = UIBezierPath(roundedRect: pillRect, cornerRadius: radius)
                fillColor.setFill()
                path.fill()
                borderColor.setStroke()
                path.lineWidth = 0.5
                path.stroke()
            }
        }
        ctx.restoreGState()
    }
}

// MARK: - Native SwiftUI ContextMenu Shield for Text Glyphs

/// Prevents ancestor SwiftUI `.contextMenu` gestures on `HostingView` from firing when a touch
/// lands directly on visible text glyphs inside `InlineSelectableUITextView`.
/// Because `InlineSelectableUITextView.hitTest` returns `nil` for blank areas (left list indents,
/// short-line right blanks, paragraph gaps, and bubble padding), blank-area touches never reach
/// this recognizer and go straight to SwiftUI's native `.contextMenu` — lifting the real live
/// bubble with zero offscreen snapshots, zero ghosting, zero blank bubbles, and zero dark shadows.
private final class TextGlyphContextMenuShieldRecognizer: UIGestureRecognizer {
    override init(target: Any?, action: Selector?) {
        super.init(target: target, action: action)
        cancelsTouchesInView = false
        delaysTouchesBegan = false
        delaysTouchesEnded = false
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesBegan(touches, with: event)
        state = .began
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesMoved(touches, with: event)
        if state == .began || state == .changed {
            state = .changed
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesEnded(touches, with: event)
        state = .ended
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesCancelled(touches, with: event)
        state = .cancelled
    }

    override func canPrevent(_ preventedGestureRecognizer: UIGestureRecognizer) -> Bool {
        guard let myView = view,
              let otherView = preventedGestureRecognizer.view,
              otherView !== myView,
              myView.isDescendant(of: otherView),
              !(otherView is UIScrollView),
              !(preventedGestureRecognizer is UIPanGestureRecognizer),
              !(preventedGestureRecognizer is UIScreenEdgePanGestureRecognizer),
              !(preventedGestureRecognizer is UITapGestureRecognizer) else {
            return false
        }
        return true
    }

    override func canBePrevented(by preventingGestureRecognizer: UIGestureRecognizer) -> Bool {
        false
    }

    override func shouldBeRequiredToFail(by otherGestureRecognizer: UIGestureRecognizer) -> Bool {
        canPrevent(otherGestureRecognizer)
    }
}

// MARK: - InlineSelectableUITextView (TextKit 1, Exact Visible-Glyph Hit-Testing, Custom 3-Action Menu)

final class InlineSelectableUITextView: UITextView, UIGestureRecognizerDelegate {
    private let pillLayoutManager: InlineCodePillLayoutManager
    private let backingStorage: NSTextStorage
    private let backingContainer: NSTextContainer

    var appliedContentKey: String = ""
    private var cachedMeasureContentKey: String = ""
    private var cachedMeasureWidthHalfPt: Int = -1
    private var cachedMeasureSize: CGSize = .zero

    private lazy var inlineCopyTapRecognizer: UITapGestureRecognizer = {
        let tap = UITapGestureRecognizer(target: self, action: #selector(handleInlineCopyTap(_:)))
        tap.cancelsTouchesInView = false
        tap.delegate = self
        return tap
    }()

    init() {
        let storage = NSTextStorage()
        let lm = InlineCodePillLayoutManager()
        let container = NSTextContainer(size: CGSize(width: 320, height: CGFloat.greatestFiniteMagnitude))
        container.lineFragmentPadding = 0
        container.widthTracksTextView = false
        container.heightTracksTextView = false
        lm.addTextContainer(container)
        storage.addLayoutManager(lm)

        self.backingStorage = storage
        self.pillLayoutManager = lm
        self.backingContainer = container

        super.init(frame: .zero, textContainer: container)

        isEditable = false
        isSelectable = true
        isScrollEnabled = false
        backgroundColor = .clear
        isOpaque = false
        clipsToBounds = false
        textContainerInset = .zero
        adjustsFontForContentSizeCategory = false
        dataDetectorTypes = []
        linkTextAttributes = [:]
        textDragInteraction?.isEnabled = false
        if #available(iOS 18.0, *) {
            writingToolsBehavior = .none
        }
        addGestureRecognizer(TextGlyphContextMenuShieldRecognizer())
        addGestureRecognizer(inlineCopyTapRecognizer)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    func apply(
        attributed: NSAttributedString,
        contentKey: String,
        isDark: Bool,
        hasInlineCodePills: Bool
    ) {
        let styleChanged = (pillLayoutManager.isDark != isDark) || (pillLayoutManager.hasInlineCodePills != hasInlineCodePills)
        if appliedContentKey == contentKey && !styleChanged {
            return
        }
        appliedContentKey = contentKey
        pillLayoutManager.isDark = isDark
        pillLayoutManager.hasInlineCodePills = hasInlineCodePills
        attributedText = attributed
        cachedMeasureContentKey = ""
        cachedMeasureWidthHalfPt = -1
        setNeedsDisplay()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let targetW = max(1, bounds.width)
        if abs(backingContainer.size.width - targetW) > 0.25 {
            backingContainer.size = CGSize(width: targetW, height: .greatestFiniteMagnitude)
        }
    }

    func measuredSize(forMaxWidth maxWidth: CGFloat) -> CGSize {
        let clampedW = max(1, maxWidth)
        let widthHalfPt = Int((clampedW * 2).rounded())
        if cachedMeasureContentKey == appliedContentKey && cachedMeasureWidthHalfPt == widthHalfPt {
            return cachedMeasureSize
        }
        if let globalHit = InlineSelectableRenderCache.shared.cachedSize(
            contentKey: appliedContentKey,
            widthHalfPt: widthHalfPt
        ) {
            cachedMeasureContentKey = appliedContentKey
            cachedMeasureWidthHalfPt = widthHalfPt
            cachedMeasureSize = globalHit
            return globalHit
        }

        backingContainer.size = CGSize(width: clampedW, height: .greatestFiniteMagnitude)
        pillLayoutManager.ensureLayout(for: backingContainer)
        let used = pillLayoutManager.usedRect(for: backingContainer)
        let extraW: CGFloat = pillLayoutManager.hasInlineCodePills ? 2 : 0
        let finalSize = CGSize(
            width: min(clampedW, max(1, ceil(used.width + extraW))),
            height: max(1, ceil(used.height))
        )
        cachedMeasureContentKey = appliedContentKey
        cachedMeasureWidthHalfPt = widthHalfPt
        cachedMeasureSize = finalSize
        InlineSelectableRenderCache.shared.storeSize(
            finalSize,
            contentKey: appliedContentKey,
            widthHalfPt: widthHalfPt
        )
        return finalSize
    }

    /// Pixel-exact glyph ink hit-test mirroring Android `BlankLongPressHost`:
    /// Computes the true bounding box of visible non-whitespace glyphs on the line under `point`,
    /// explicitly excluding:
    /// 1. Empty left indentation margins (`firstLineHeadIndent` / `headIndent` of nested lists)
    /// 2. Empty right trailing space on short lines
    /// 3. Empty vertical `paragraphSpacing` / `lineSpacing` gaps between paragraphs & list items
    /// Any touch outside actual visible glyph ink returns `false` so it passes straight through
    /// to SwiftUI's native `.contextMenu` on the enclosing bubble.
    func isPointOnTextGlyph(_ point: CGPoint, xTolerance: CGFloat = 3.0, yTolerance: CGFloat = 2.5) -> Bool {
        guard bounds.width > 0, bounds.height > 0 else { return false }
        let targetW = max(1, bounds.width)
        if abs(backingContainer.size.width - targetW) > 0.25 {
            backingContainer.size = CGSize(width: targetW, height: .greatestFiniteMagnitude)
        }
        pillLayoutManager.ensureLayout(for: backingContainer)
        let glyphCount = pillLayoutManager.numberOfGlyphs
        guard glyphCount > 0 else { return false }

        let totalUsed = pillLayoutManager.usedRect(for: backingContainer)
        if point.y < totalUsed.minY - yTolerance || point.y > totalUsed.maxY + yTolerance {
            return false
        }

        let clampedPoint = CGPoint(
            x: max(0, min(point.x, targetW)),
            y: max(0, min(point.y, max(0, totalUsed.maxY - 0.5)))
        )
        var fraction: CGFloat = 0
        let glyphIdx = pillLayoutManager.glyphIndex(
            for: clampedPoint,
            in: backingContainer,
            fractionOfDistanceThroughGlyph: &fraction
        )
        guard glyphIdx < glyphCount else { return false }

        var lineGlyphRange = NSRange(location: 0, length: 0)
        let fragRect = pillLayoutManager.lineFragmentRect(forGlyphAt: glyphIdx, effectiveRange: &lineGlyphRange)
        guard lineGlyphRange.length > 0 else { return false }

        let nsStr = backingStorage.string as NSString
        let strLen = nsStr.length
        func isBlankGlyph(_ gIdx: Int) -> Bool {
            let cIdx = pillLayoutManager.characterIndexForGlyph(at: gIdx)
            guard cIdx >= 0 && cIdx < strLen else { return true }
            let ch = nsStr.character(at: cIdx)
            switch ch {
            case 0x0009, 0x000A, 0x000D, 0x0020, 0x00A0, 0x2009, 0x200B, 0x2028, 0x2029, 0x2060:
                return true
            default:
                return false
            }
        }

        var visStart = lineGlyphRange.location
        var visEnd = lineGlyphRange.location + lineGlyphRange.length
        while visStart < visEnd && isBlankGlyph(visStart) { visStart += 1 }
        while visEnd > visStart && isBlankGlyph(visEnd - 1) { visEnd -= 1 }
        guard visStart < visEnd else { return false }

        let visibleGlyphRange = NSRange(location: visStart, length: visEnd - visStart)
        let rawBox = pillLayoutManager.boundingRect(forGlyphRange: visibleGlyphRange, in: backingContainer)

        // Compute true glyph ink vertical band (excluding paragraphSpacing & lineSpacing below the line).
        let visCharRange = pillLayoutManager.characterRange(forGlyphRange: visibleGlyphRange, actualGlyphRange: nil)
        var maxAscender: CGFloat = 12
        var maxDescender: CGFloat = 4
        if visCharRange.length > 0, visCharRange.location + visCharRange.length <= strLen {
            backingStorage.enumerateAttributes(in: visCharRange, options: []) { attrs, _, _ in
                if let font = attrs[.font] as? UIFont {
                    if font.ascender > maxAscender { maxAscender = font.ascender }
                    if abs(font.descender) > maxDescender { maxDescender = abs(font.descender) }
                }
                if let att = attrs[.attachment] as? NSTextAttachment {
                    let topAboveBaseline = att.bounds.height + att.bounds.origin.y
                    let bottomBelowBaseline = max(0, -att.bounds.origin.y)
                    if topAboveBaseline > maxAscender { maxAscender = topAboveBaseline }
                    if bottomBelowBaseline > maxDescender { maxDescender = bottomBelowBaseline }
                }
            }
        }
        let baselineY = fragRect.minY + pillLayoutManager.location(forGlyphAt: visStart).y
        let inkTop = max(fragRect.minY, baselineY - maxAscender)
        let inkBottom = min(fragRect.maxY, baselineY + maxDescender)
        let exactInkRect = CGRect(
            x: rawBox.minX,
            y: inkTop,
            width: rawBox.width,
            height: max(1, inkBottom - inkTop)
        )
        return exactInkRect.insetBy(dx: -xTolerance, dy: -yTolerance).contains(point)
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard isUserInteractionEnabled, !isHidden, alpha > 0.01 else { return nil }
        guard bounds.contains(point) else { return nil }
        // While a text selection is active, claim touches on/near the active selection or its drag handles
        // so handles can drag freely across line ends without hijacking unrelated blank areas of the bubble.
        if selectedRange.length > 0, let selRange = selectedTextRange {
            let rects = selectionRects(for: selRange)
            for r in rects where !r.rect.isEmpty {
                if r.rect.insetBy(dx: -28, dy: -28).contains(point) {
                    return super.hitTest(point, with: event)
                }
            }
        }
        guard isPointOnTextGlyph(point) else {
            return nil
        }
        return super.hitTest(point, with: event)
    }

    func clearSelectionAndResign() {
        if selectedRange.length > 0 {
            selectedRange = NSRange(location: 0, length: 0)
        }
        if isFirstResponder {
            resignFirstResponder()
        }
    }

    func resetForDismantle() {
        clearSelectionAndResign()
        appliedContentKey = ""
        cachedMeasureContentKey = ""
        cachedMeasureWidthHalfPt = -1
        cachedMeasureSize = .zero
        attributedText = NSAttributedString()
    }

    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        if action == #selector(copy(_:)) {
            return selectedRange.length > 0
        }
        return false
    }

    func performCleanCopy() {
        guard selectedRange.length > 0,
              let attributedText else {
            return
        }
        let cleaned = InlineMathSelectionExtractor.extract(from: attributedText, range: selectedRange)
        guard !cleaned.isEmpty else { return }
        UIPasteboard.general.string = cleaned
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制选中文本"))
        clearSelectionAndResign()
        InlineSelectionCoordinator.shared.didClearSelection(in: self)
    }

    override func copy(_ sender: Any?) {
        performCleanCopy()
    }

    static func cleanExtractedSelection(_ raw: String) -> String {
        InlineMathSelectionExtractor.cleanPlainText(raw)
    }

    private func inlineCopyURL(at point: CGPoint) -> URL? {
        guard let storage = attributedText, storage.length > 0 else { return nil }
        let targetW = max(1, bounds.width)
        if abs(backingContainer.size.width - targetW) > 0.25 {
            backingContainer.size = CGSize(width: targetW, height: .greatestFiniteMagnitude)
        }
        pillLayoutManager.ensureLayout(for: backingContainer)
        let glyphCount = pillLayoutManager.numberOfGlyphs
        guard glyphCount > 0 else { return nil }

        var fraction: CGFloat = 0
        let glyphIdx = pillLayoutManager.glyphIndex(
            for: point,
            in: backingContainer,
            fractionOfDistanceThroughGlyph: &fraction
        )
        guard glyphIdx < glyphCount else { return nil }
        guard isPointOnTextGlyph(point, xTolerance: 4, yTolerance: 3) else { return nil }
        let charIdx = pillLayoutManager.characterIndexForGlyph(at: glyphIdx)
        guard charIdx < storage.length else { return nil }
        return storage.attribute(.mgyInlineCopyURL, at: charIdx, effectiveRange: nil) as? URL
    }

    @objc private func handleInlineCopyTap(_ gesture: UITapGestureRecognizer) {
        guard gesture.state == .ended, selectedRange.length == 0 else { return }
        let pt = gesture.location(in: self)
        if let url = inlineCopyURL(at: pt),
           let entry = InlineCopyActionRegistry.shared.resolve(url) {
            performInlineCopy(entry)
        }
    }

    override func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        if gestureRecognizer === inlineCopyTapRecognizer {
            guard selectedRange.length == 0 else { return false }
            return inlineCopyURL(at: gestureRecognizer.location(in: self)) != nil
        }
        return super.gestureRecognizerShouldBegin(gestureRecognizer)
    }

    func gestureRecognizer(
        _ gestureRecognizer: UIGestureRecognizer,
        shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
    ) -> Bool {
        if gestureRecognizer === inlineCopyTapRecognizer {
            return true
        }
        return false
    }
}

// MARK: - Shared Delegate Coordinator (Strict 3-Button Menu: 复制 · 引用 · 旁路提问)

@MainActor
final class InlineSelectableTextViewCoordinator: NSObject, UITextViewDelegate {
    var onQuote: ((String) -> Void)?
    var onSideQuestion: ((String) -> Void)?
    var openURL: OpenURLAction

    init(
        onQuote: ((String) -> Void)?,
        onSideQuestion: ((String) -> Void)?,
        openURL: OpenURLAction
    ) {
        self.onQuote = onQuote
        self.onSideQuestion = onSideQuestion
        self.openURL = openURL
    }

    func textViewDidChangeSelection(_ textView: UITextView) {
        guard let inlineTV = textView as? InlineSelectableUITextView else { return }
        if textView.selectedRange.length > 0 {
            InlineSelectionCoordinator.shared.didActivateSelection(in: inlineTV)
        } else {
            InlineSelectionCoordinator.shared.didClearSelection(in: inlineTV)
        }
    }

    /// Shows ONLY the 3 actions aligned 1:1 with `TextSelectionSheet`:
    /// `复制` · `引用` · `旁路提问` (omitting Translate / Look Up / Share / overflow clutter).
    func textView(
        _ textView: UITextView,
        editMenuForTextIn range: NSRange,
        suggestedActions: [UIMenuElement]
    ) -> UIMenu? {
        guard range.length > 0,
              let attributedText = textView.attributedText else {
            return UIMenu(children: [])
        }
        let selected = InlineMathSelectionExtractor.extract(from: attributedText, range: range)
        guard !selected.isEmpty else {
            return UIMenu(children: [])
        }

        var actions: [UIMenuElement] = [
            UIAction(
                title: String(localized: "复制"),
                image: UIImage(systemName: "doc.on.doc")
            ) { [weak textView] _ in
                if let inlineTV = textView as? InlineSelectableUITextView {
                    inlineTV.performCleanCopy()
                }
            }
        ]

        if let onQuote {
            actions.append(UIAction(
                title: String(localized: "引用回复"),
                image: UIImage(systemName: "quote.opening")
            ) { [weak textView] _ in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if let inlineTV = textView as? InlineSelectableUITextView {
                    inlineTV.clearSelectionAndResign()
                    InlineSelectionCoordinator.shared.didClearSelection(in: inlineTV)
                }
                onQuote(selected)
            })
        }

        if let onSideQuestion {
            actions.append(UIAction(
                title: String(localized: "旁路提问"),
                image: UIImage(systemName: "questionmark.bubble")
            ) { [weak textView] _ in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if let inlineTV = textView as? InlineSelectableUITextView {
                    inlineTV.clearSelectionAndResign()
                    InlineSelectionCoordinator.shared.didClearSelection(in: inlineTV)
                }
                onSideQuestion(selected)
            })
        }

        return UIMenu(children: actions)
    }

    func textView(
        _ textView: UITextView,
        primaryActionFor textItem: UITextItem,
        defaultAction: UIAction
    ) -> UIAction? {
        if case .link(let url) = textItem.content {
            if let entry = InlineCopyActionRegistry.shared.resolve(url) {
                return UIAction { _ in
                    performInlineCopy(entry)
                }
            }
            if InlineCopyActionRegistry.isInternalCopyURL(url) {
                return UIAction { _ in }
            }
            let openURL = self.openURL
            return UIAction { _ in
                openURL(url)
            }
        }
        return defaultAction
    }

    func textView(
        _ textView: UITextView,
        menuConfigurationFor textItem: UITextItem,
        defaultMenu: UIMenu
    ) -> UITextItem.MenuConfiguration? {
        if case .link(let url) = textItem.content,
           InlineCopyActionRegistry.isInternalCopyURL(url) {
            return nil
        }
        return UITextItem.MenuConfiguration(menu: defaultMenu)
    }
}

private func allCustomCopyURLsAlive(in attr: NSAttributedString) -> Bool {
    var alive = true
    attr.enumerateAttribute(.mgyInlineCopyURL, in: NSRange(location: 0, length: attr.length), options: []) { val, _, stop in
        if let url = val as? URL, InlineCopyActionRegistry.shared.resolve(url) == nil {
            alive = false
            stop.pointee = true
        }
    }
    return alive
}

// MARK: - SwiftUI Representable: Single Paragraph / Heading

struct InlineSelectableMarkdownTextView: UIViewRepresentable {
    let text: String
    let size: CGFloat
    let weight: Font.Weight
    let lineSpacing: CGFloat
    let colorScheme: ColorScheme
    let inlineMathImages: [String: RenderedMathFormula]
    let enableInlineCopyLinks: Bool
    let maxInlineWidth: CGFloat?
    let onQuote: ((String) -> Void)?
    let onSideQuestion: ((String) -> Void)?
    let openURL: OpenURLAction

    func makeCoordinator() -> InlineSelectableTextViewCoordinator {
        InlineSelectableTextViewCoordinator(
            onQuote: onQuote,
            onSideQuestion: onSideQuestion,
            openURL: openURL
        )
    }

    func makeUIView(context: Context) -> InlineSelectableUITextView {
        let tv = InlineSelectableUITextView()
        tv.delegate = context.coordinator
        applyContent(to: tv)
        return tv
    }

    func updateUIView(_ uiView: InlineSelectableUITextView, context: Context) {
        context.coordinator.onQuote = onQuote
        context.coordinator.onSideQuestion = onSideQuestion
        context.coordinator.openURL = openURL
        applyContent(to: uiView)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: InlineSelectableUITextView, context: Context) -> CGSize? {
        context.coordinator.onQuote = onQuote
        context.coordinator.onSideQuestion = onSideQuestion
        context.coordinator.openURL = openURL
        applyContent(to: uiView)
        let maxW: CGFloat = {
            if let w = proposal.width, w.isFinite, w > 0 { return w }
            if let envW = maxInlineWidth, envW.isFinite, envW > 0 { return envW }
            return uiView.bounds.width > 0 ? uiView.bounds.width : 320
        }()
        return uiView.measuredSize(forMaxWidth: maxW)
    }

    static func dismantleUIView(_ uiView: InlineSelectableUITextView, coordinator: InlineSelectableTextViewCoordinator) {
        InlineSelectionCoordinator.shared.didClearSelection(in: uiView)
        uiView.resetForDismantle()
    }

    private func applyContent(to tv: InlineSelectableUITextView) {
        let isDark = (colorScheme == .dark)
        let isRTL = AppUILanguage.current.isRTL
        let mathSignature: String = inlineMathImages.isEmpty
            ? ""
            : inlineMathImages.keys.sorted().joined(separator: ",")
        let widthTag = maxInlineWidth.map { Int(($0 * 2).rounded()) } ?? 0
        let contentKey = "P|\(text)|s=\(Int((size * 100).rounded()))|w=\(Self.weightTag(weight))|ls=\(Int((lineSpacing * 10).rounded()))|d=\(isDark ? 1 : 0)|rtl=\(isRTL ? 1 : 0)|c=\(enableInlineCopyLinks ? 1 : 0)|mw=\(widthTag)|m=\(mathSignature)"

        if tv.appliedContentKey == contentKey {
            return
        }

        if let cached = InlineSelectableRenderCache.shared.cachedEntry(for: contentKey),
           (!enableInlineCopyLinks || allCustomCopyURLsAlive(in: cached.attributed)) {
            tv.apply(
                attributed: cached.attributed,
                contentKey: contentKey,
                isDark: isDark,
                hasInlineCodePills: cached.hasInlineCodePills
            )
            return
        }

        let built = MarkdownContentView.renderSelectableNSAttributedString(
            text,
            size: size,
            weight: weight,
            lineSpacing: lineSpacing,
            colorScheme: colorScheme,
            inlineMathImages: inlineMathImages,
            enableInlineCopyLinks: enableInlineCopyLinks,
            maxInlineWidth: maxInlineWidth,
            isRTL: isRTL
        )
        let entry = InlineSelectableRenderCache.Entry(
            attributed: built.attributed,
            hasInlineCodePills: built.hasInlineCodePills
        )
        InlineSelectableRenderCache.shared.storeEntry(entry, for: contentKey)
        tv.apply(
            attributed: built.attributed,
            contentKey: contentKey,
            isDark: isDark,
            hasInlineCodePills: built.hasInlineCodePills
        )
    }

    private static func weightTag(_ weight: Font.Weight) -> Int {
        switch weight {
        case .bold: return 700
        case .semibold: return 600
        case .medium: return 500
        case .heavy: return 800
        case .black: return 900
        case .light: return 300
        default: return 400
        }
    }
}

// MARK: - Full Contiguous Text-Flow Coalescing (Headings + Paragraphs + Lists in ONE UITextView)

struct InlineSelectableListItem: Equatable {
    let markerText: String
    let markerFontSize: CGFloat
    let markerIsMonospaced: Bool
    let markerIsBold: Bool
    let markerIsCheckedBlue: Bool
    let indentLevel: Int
    let bodyText: String
}

enum CoalescedMarkdownSegment: Equatable {
    case heading(level: Int, text: String)
    case paragraph(text: String)
    case list(items: [InlineSelectableListItem])

    var rawTextForMathScan: [String] {
        switch self {
        case .heading(_, let text): return [text]
        case .paragraph(let text): return [text]
        case .list(let items): return items.map(\.bodyText)
        }
    }

    var signatureKey: String {
        switch self {
        case .heading(let level, let text):
            return "H\(level):\(text)"
        case .paragraph(let text):
            return "P:\(text)"
        case .list(let items):
            let s = items.map {
                "\($0.indentLevel):\($0.markerText):\($0.markerIsCheckedBlue ? 1 : 0):\($0.markerIsMonospaced ? 1 : 0):\($0.bodyText)"
            }.joined(separator: "\u{1F}")
            return "L:\(s)"
        }
    }
}

/// Renders an entire contiguous run of headings, paragraphs, bullet lists, task lists, and
/// ordered lists inside ONE single TextKit 1 `InlineSelectableUITextView` so users can drag
/// selection freely across paragraphs and lists in the same bubble while keeping `UITextView`
/// count minimal (typically 1 per AI bubble).
struct MathAwareCoalescedTextView: View {
    let segments: [CoalescedMarkdownSegment]
    let bodyScale: CGFloat
    let blockSpacing: CGFloat
    let colorScheme: ColorScheme

    @Environment(\.markdownAvailableWidth) private var markdownAvailableWidth
    @Environment(\.inlineSelectionQuoteAction) private var inlineSelectionQuoteAction
    @Environment(\.inlineSelectionSideQuestionAction) private var inlineSelectionSideQuestionAction
    @Environment(\.openURL) private var openURL
    @State private var inlineMathImages: [String: RenderedMathFormula] = [:]

    var body: some View {
        let baseBodySize = 15 * bodyScale
        let allComplexFormulas: [(latex: String, isDisplay: Bool, fontSize: CGFloat)] = segments.flatMap { seg in
            let segSize: CGFloat = {
                switch seg {
                case .heading(let level, _):
                    return MarkdownContentView.headingFontSize(level: level, bodyScale: bodyScale)
                case .paragraph, .list:
                    return baseBodySize
                }
            }()
            return seg.rawTextForMathScan.flatMap { txt in
                MathSymbolProcessor.complexInlineFormulas(in: txt).map { ($0.latex, $0.isDisplay, segSize) }
            }
        }

        let hasListSegment = segments.contains { seg in
            if case .list = seg { return true }
            return false
        }
        let expandToFullWidth = hasListSegment || AppUILanguage.current.isRTL

        if allComplexFormulas.isEmpty {
            InlineSelectableCoalescedView(
                segments: segments,
                bodyScale: bodyScale,
                blockSpacing: blockSpacing,
                colorScheme: colorScheme,
                inlineMathImages: [:],
                maxInlineWidth: markdownAvailableWidth,
                onQuote: inlineSelectionQuoteAction,
                onSideQuestion: inlineSelectionSideQuestionAction,
                openURL: openURL
            )
            .frame(maxWidth: expandToFullWidth ? .infinity : nil, alignment: .leading)
        } else {
            let isDark = (colorScheme == .dark)
            let taskKey = "\(segments.map(\.signatureKey).joined(separator: "\u{1E}"))|\(Int((bodyScale * 100).rounded()))|\(isDark)"
            InlineSelectableCoalescedView(
                segments: segments,
                bodyScale: bodyScale,
                blockSpacing: blockSpacing,
                colorScheme: colorScheme,
                inlineMathImages: inlineMathImages,
                maxInlineWidth: markdownAvailableWidth,
                onQuote: inlineSelectionQuoteAction,
                onSideQuestion: inlineSelectionSideQuestionAction,
                openURL: openURL
            )
            .frame(maxWidth: expandToFullWidth ? .infinity : nil, alignment: .leading)
            .task(id: taskKey) {
                var updated = inlineMathImages
                var changed = false
                var uncached: [(key: String, latex: String, isDisplay: Bool, fontSize: CGFloat)] = []
                var seenKeys = Set<String>()
                for item in allComplexFormulas {
                    let key = KaTeXRenderEngine.cacheKey(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: item.fontSize,
                        isDark: isDark
                    )
                    if updated[key] != nil { continue }
                    if let hit = KaTeXRenderEngine.shared.cached(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: item.fontSize,
                        isDark: isDark
                    ) {
                        updated[key] = hit
                        changed = true
                    } else if seenKeys.insert(key).inserted {
                        uncached.append((key, item.latex, item.isDisplay, item.fontSize))
                    }
                }
                if changed {
                    inlineMathImages = updated
                }
                guard !uncached.isEmpty else { return }
                let renderedBatch: [(String, RenderedMathFormula)] = await withTaskGroup(
                    of: (String, RenderedMathFormula?).self
                ) { group in
                    for item in uncached {
                        group.addTask {
                            let rendered = await KaTeXRenderEngine.shared.render(
                                latex: item.latex,
                                displayMode: item.isDisplay,
                                fontSize: item.fontSize,
                                isDark: isDark
                            )
                            return (item.key, rendered)
                        }
                    }
                    var results: [(String, RenderedMathFormula)] = []
                    for await (key, rendered) in group {
                        if let rendered { results.append((key, rendered)) }
                    }
                    return results
                }
                guard !Task.isCancelled, !renderedBatch.isEmpty else { return }
                for (key, rendered) in renderedBatch {
                    updated[key] = rendered
                }
                inlineMathImages = updated
            }
        }
    }
}

/// Thin wrapper for standalone coalesced lists (e.g. when a sibling item inside a list contains a PlanButtonView).
struct MathAwareSelectableListView: View {
    let items: [InlineSelectableListItem]
    let bodyScale: CGFloat
    let colorScheme: ColorScheme

    var body: some View {
        MathAwareCoalescedTextView(
            segments: [.list(items: items)],
            bodyScale: bodyScale,
            blockSpacing: 0,
            colorScheme: colorScheme
        )
    }
}

private struct InlineSelectableCoalescedView: UIViewRepresentable {
    let segments: [CoalescedMarkdownSegment]
    let bodyScale: CGFloat
    let blockSpacing: CGFloat
    let colorScheme: ColorScheme
    let inlineMathImages: [String: RenderedMathFormula]
    let maxInlineWidth: CGFloat?
    let onQuote: ((String) -> Void)?
    let onSideQuestion: ((String) -> Void)?
    let openURL: OpenURLAction

    func makeCoordinator() -> InlineSelectableTextViewCoordinator {
        InlineSelectableTextViewCoordinator(
            onQuote: onQuote,
            onSideQuestion: onSideQuestion,
            openURL: openURL
        )
    }

    func makeUIView(context: Context) -> InlineSelectableUITextView {
        let tv = InlineSelectableUITextView()
        tv.delegate = context.coordinator
        applyContent(to: tv)
        return tv
    }

    func updateUIView(_ uiView: InlineSelectableUITextView, context: Context) {
        context.coordinator.onQuote = onQuote
        context.coordinator.onSideQuestion = onSideQuestion
        context.coordinator.openURL = openURL
        applyContent(to: uiView)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: InlineSelectableUITextView, context: Context) -> CGSize? {
        context.coordinator.onQuote = onQuote
        context.coordinator.onSideQuestion = onSideQuestion
        context.coordinator.openURL = openURL
        applyContent(to: uiView)
        let maxW: CGFloat = {
            if let w = proposal.width, w.isFinite, w > 0 { return w }
            if let envW = maxInlineWidth, envW.isFinite, envW > 0 { return envW }
            return uiView.bounds.width > 0 ? uiView.bounds.width : 320
        }()
        return uiView.measuredSize(forMaxWidth: maxW)
    }

    static func dismantleUIView(_ uiView: InlineSelectableUITextView, coordinator: InlineSelectableTextViewCoordinator) {
        InlineSelectionCoordinator.shared.didClearSelection(in: uiView)
        uiView.resetForDismantle()
    }

    private func applyContent(to tv: InlineSelectableUITextView) {
        let isDark = (colorScheme == .dark)
        let isRTL = AppUILanguage.current.isRTL
        let mathSignature: String = inlineMathImages.isEmpty
            ? ""
            : inlineMathImages.keys.sorted().joined(separator: ",")
        let widthTag = maxInlineWidth.map { Int(($0 * 2).rounded()) } ?? 0
        let segSig = segments.map(\.signatureKey).joined(separator: "\u{1E}")
        let contentKey = "C|\(segSig)|bs=\(Int((bodyScale * 100).rounded()))|sp=\(Int((blockSpacing * 10).rounded()))|d=\(isDark ? 1 : 0)|rtl=\(isRTL ? 1 : 0)|mw=\(widthTag)|m=\(mathSignature)"

        if tv.appliedContentKey == contentKey {
            return
        }

        if let cached = InlineSelectableRenderCache.shared.cachedEntry(for: contentKey),
           allCustomCopyURLsAlive(in: cached.attributed) {
            tv.apply(
                attributed: cached.attributed,
                contentKey: contentKey,
                isDark: isDark,
                hasInlineCodePills: cached.hasInlineCodePills
            )
            return
        }

        let built = MarkdownContentView.renderSelectableCoalescedNSAttributedString(
            segments: segments,
            bodyScale: bodyScale,
            blockSpacing: blockSpacing,
            colorScheme: colorScheme,
            inlineMathImages: inlineMathImages,
            maxInlineWidth: maxInlineWidth,
            isRTL: isRTL
        )
        let entry = InlineSelectableRenderCache.Entry(
            attributed: built.attributed,
            hasInlineCodePills: built.hasInlineCodePills
        )
        InlineSelectableRenderCache.shared.storeEntry(entry, for: contentKey)
        tv.apply(
            attributed: built.attributed,
            contentKey: contentKey,
            isDark: isDark,
            hasInlineCodePills: built.hasInlineCodePills
        )
    }
}

// MARK: - NSAttributedString Builders Reusing MarkdownContentView Pipeline

extension MarkdownContentView {
    static func headingFontSize(level: Int, bodyScale: CGFloat) -> CGFloat {
        let baseSize: CGFloat = {
            switch level {
            case 1: return 20
            case 2: return 18
            case 3: return 16
            case 4: return 15
            default: return 14
            }
        }()
        return baseSize * bodyScale
    }

    private static func appendSelectableRichText(
        _ rawText: String,
        size: CGFloat,
        weight: Font.Weight,
        paragraphStyle: NSParagraphStyle,
        colorScheme: ColorScheme,
        inlineMathImages: [String: RenderedMathFormula],
        enableInlineCopyLinks: Bool,
        maxInlineWidth: CGFloat?,
        preserveSingleParagraph: Bool,
        into result: NSMutableAttributedString,
        nextSpanID: inout Int,
        hasCodePills: inout Bool
    ) {
        let isDark = (colorScheme == .dark)
        let uiBaseWeight: UIFont.Weight = {
            switch weight {
            case .bold: return .bold
            case .semibold: return .semibold
            case .medium: return .medium
            case .heavy: return .heavy
            case .black: return .black
            case .light: return .light
            default: return .regular
            }
        }()

        let codeFgUIColor: UIColor = isDark
            ? UIColor(red: 229.0 / 255.0, green: 192.0 / 255.0, blue: 123.0 / 255.0, alpha: 1.0)
            : UIColor(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0, alpha: 1.0)
        let highlightBgUIColor: UIColor = isDark
            ? UIColor(red: 1.0, green: 0.84, blue: 0.04, alpha: 0.24)
            : UIColor(red: 1.0, green: 0.84, blue: 0.04, alpha: 0.32)

        let prepared = prepareRichAttributedData(
            rawText,
            size: size,
            weight: weight,
            colorScheme: colorScheme,
            inlineMathImages: inlineMathImages,
            isStreaming: false,
            enableInlineCopyLinks: enableInlineCopyLinks,
            maxInlineWidth: maxInlineWidth
        )
        let attr = prepared.attr
        let chars = attr.characters
        let leadingOpeningBrackets: Set<Character> = ["（", "(", "「", "『", "【", "[", "《", "“", "‘"]
        let trailingClosingPunct: Set<Character> = ["。", "，", "、", "；", "：", "！", "？", "）", ")", "」", "』", "】", "]", "》", "”", "’", ".", ",", ";", ":", "!", "?"]

        func resolvedFont(isBold: Bool, isItalic: Bool, fontSize: CGFloat, baseWeight: UIFont.Weight) -> UIFont {
            let effWeight: UIFont.Weight = isBold ? .bold : baseWeight
            let base = UIFont.systemFont(ofSize: fontSize, weight: effWeight)
            guard isItalic else { return base }
            var traits = base.fontDescriptor.symbolicTraits
            traits.insert(.traitItalic)
            if isBold { traits.insert(.traitBold) }
            if let desc = base.fontDescriptor.withSymbolicTraits(traits) {
                return UIFont(descriptor: desc, size: fontSize)
            }
            return base
        }

        func normalizeText(_ s: String) -> String {
            preserveSingleParagraph ? s.replacingOccurrences(of: "\n", with: "\u{2028}") : s
        }

        func appendSlice(_ range: Range<AttributedString.Index>) {
            guard range.lowerBound < range.upperBound else { return }
            let slice = attr[range]
            for run in slice.runs {
                let rawRunText = String(attr[run.range].characters)
                guard !rawRunText.isEmpty else { continue }
                let runText = normalizeText(rawRunText)
                let intent = run.inlinePresentationIntent
                let isBold = (intent?.contains(.stronglyEmphasized) == true) || weight == .bold
                let isItalic = (intent?.contains(.emphasized) == true)
                let isStrike = (intent?.contains(.strikethrough) == true)
                let link = run.link
                let mathMeta = run[MgyInlineMathAttributedKey.self]

                if let link, !InlineCopyActionRegistry.isInternalCopyURL(link) {
                    var attrs: [NSAttributedString.Key: Any] = [
                        .font: UIFont.monospacedSystemFont(ofSize: size * 0.9, weight: isBold ? .bold : .medium),
                        .foregroundColor: UIColor.systemBlue,
                        .link: link,
                        .paragraphStyle: paragraphStyle
                    ]
                    if let mathMeta {
                        attrs[.mgyInlineMathMeta] = mathMeta
                    }
                    let linkStr = link.absoluteString.lowercased()
                    if linkStr.contains("implementation_plan") || linkStr.contains("walkthrough") {
                        attrs[.backgroundColor] = UIColor.systemBlue.withAlphaComponent(0.12)
                    }
                    if isStrike {
                        attrs[.strikethroughStyle] = NSUnderlineStyle.single.rawValue
                    }
                    result.append(NSAttributedString(string: runText, attributes: attrs))
                } else if intent?.contains(.code) == true {
                    let prevChar: Character? = run.range.lowerBound > chars.startIndex
                        ? chars[chars.index(before: run.range.lowerBound)]
                        : nil
                    let nextChar: Character? = run.range.upperBound < chars.endIndex
                        ? chars[run.range.upperBound]
                        : nil

                    if let prev = prevChar {
                        let spacer: String = leadingOpeningBrackets.contains(prev) ? "\u{00A0}" : " "
                        let spacerScale: CGFloat = prev.isWhitespace ? 0.35 : (leadingOpeningBrackets.contains(prev) ? 0.60 : 0.68)
                        result.append(NSAttributedString(string: spacer, attributes: [
                            .font: UIFont.monospacedSystemFont(ofSize: size * spacerScale, weight: .regular),
                            .paragraphStyle: paragraphStyle
                        ]))
                    }

                    let spanID = nextSpanID
                    nextSpanID += 1
                    hasCodePills = true
                    var attrs: [NSAttributedString.Key: Any] = [
                        .font: UIFont.monospacedSystemFont(ofSize: size * 0.88, weight: isBold ? .bold : .medium),
                        .foregroundColor: codeFgUIColor,
                        .mgyInlineCodeSpanID: spanID,
                        .paragraphStyle: paragraphStyle
                    ]
                    if let link, InlineCopyActionRegistry.isInternalCopyURL(link) {
                        attrs[.mgyInlineCopyURL] = link
                    }
                    if isStrike {
                        attrs[.strikethroughStyle] = NSUnderlineStyle.single.rawValue
                    }
                    result.append(NSAttributedString(string: runText, attributes: attrs))

                    if let next = nextChar {
                        let spacer: String = trailingClosingPunct.contains(next) ? "\u{00A0}" : " "
                        let spacerScale: CGFloat = next.isWhitespace ? 0.35 : (trailingClosingPunct.contains(next) ? 0.60 : 0.68)
                        result.append(NSAttributedString(string: spacer, attributes: [
                            .font: UIFont.monospacedSystemFont(ofSize: size * spacerScale, weight: .regular),
                            .paragraphStyle: paragraphStyle
                        ]))
                    }
                } else {
                    let hasHighlight = (run.backgroundColor != nil)
                    let effWeight: UIFont.Weight = hasHighlight
                        ? (isBold ? .bold : (uiBaseWeight == .regular ? .medium : uiBaseWeight))
                        : uiBaseWeight
                    var attrs: [NSAttributedString.Key: Any] = [
                        .font: resolvedFont(isBold: isBold, isItalic: isItalic, fontSize: size, baseWeight: effWeight),
                        .foregroundColor: UIColor.label,
                        .paragraphStyle: paragraphStyle
                    ]
                    if hasHighlight {
                        attrs[.backgroundColor] = highlightBgUIColor
                    }
                    if let link, InlineCopyActionRegistry.isInternalCopyURL(link) {
                        attrs[.mgyInlineCopyURL] = link
                    }
                    if let mathMeta {
                        attrs[.mgyInlineMathMeta] = mathMeta
                    }
                    if isStrike {
                        attrs[.strikethroughStyle] = NSUnderlineStyle.single.rawValue
                    }
                    result.append(NSAttributedString(string: runText, attributes: attrs))
                }
            }
        }

        if prepared.overlays.isEmpty {
            appendSlice(attr.startIndex..<attr.endIndex)
            return
        }

        var currentIndex = attr.startIndex
        let iconOffset: CGFloat = (size <= 13) ? -2.2 : -2.0
        // Always assign the surrounding text font to NSTextAttachment runs (`\u{FFFC}`); without an
        // explicit `.font`, TextKit 1 defaults them to Helvetica 12pt and collapses the preceding
        // pure-CJK fallback line's fragment height/baseline to 12pt when the attachment wraps.
        let attachmentFont = UIFont.systemFont(ofSize: size, weight: uiBaseWeight)
        for op in prepared.overlays {
            switch op {
            case .icon(let iconName, let idx):
                if idx > currentIndex {
                    appendSlice(currentIndex..<idx)
                }
                if let img = UIImage(named: iconName) {
                    let iconDim = max(12, size * 0.92)
                    let att = NSTextAttachment()
                    att.image = img
                    att.bounds = CGRect(x: 0, y: iconOffset, width: iconDim, height: iconDim)
                    let attStr = NSMutableAttributedString(attachment: att)
                    attStr.addAttributes([
                        .font: attachmentFont,
                        .paragraphStyle: paragraphStyle
                    ], range: NSRange(location: 0, length: attStr.length))
                    result.append(attStr)
                    // Word Joiners around the thin space prevent the file icon from orphaning alone at line end.
                    result.append(NSAttributedString(string: "\u{2060}\u{2009}\u{2060}", attributes: [
                        .font: attachmentFont,
                        .paragraphStyle: paragraphStyle
                    ]))
                }
                if idx > currentIndex { currentIndex = idx }
            case .mathImage(let formula, let meta, let range):
                guard range.lowerBound >= currentIndex else { continue }
                if range.lowerBound > currentIndex {
                    appendSlice(currentIndex..<range.lowerBound)
                }
                let att = NSTextAttachment()
                att.image = formula.isMonochrome ? formula.image.withRenderingMode(.alwaysTemplate) : formula.image
                att.bounds = CGRect(
                    x: 0,
                    y: -formula.baselineFromBottom,
                    width: formula.width,
                    height: formula.height
                )
                let attStr = NSMutableAttributedString(attachment: att)
                attStr.addAttributes([
                    .font: attachmentFont,
                    .paragraphStyle: paragraphStyle,
                    .mgyInlineMathMeta: meta
                ], range: NSRange(location: 0, length: attStr.length))
                if formula.isMonochrome {
                    attStr.addAttribute(.foregroundColor, value: UIColor.label, range: NSRange(location: 0, length: attStr.length))
                }
                result.append(attStr)
                currentIndex = range.upperBound
            }
        }
        if currentIndex < attr.endIndex {
            appendSlice(currentIndex..<attr.endIndex)
        }
    }

    static func renderSelectableNSAttributedString(
        _ rawText: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        lineSpacing: CGFloat = 3,
        colorScheme: ColorScheme,
        inlineMathImages: [String: RenderedMathFormula] = [:],
        enableInlineCopyLinks: Bool = true,
        maxInlineWidth: CGFloat? = nil,
        isRTL: Bool = false
    ) -> (attributed: NSAttributedString, hasInlineCodePills: Bool) {
        let paragraphStyle = NSMutableParagraphStyle()
        paragraphStyle.lineSpacing = lineSpacing
        paragraphStyle.lineBreakMode = .byWordWrapping
        if isRTL {
            paragraphStyle.baseWritingDirection = .rightToLeft
        }

        let result = NSMutableAttributedString()
        var nextSpanID = 1
        var hasCodePills = false
        appendSelectableRichText(
            rawText,
            size: size,
            weight: weight,
            paragraphStyle: paragraphStyle,
            colorScheme: colorScheme,
            inlineMathImages: inlineMathImages,
            enableInlineCopyLinks: enableInlineCopyLinks,
            maxInlineWidth: maxInlineWidth,
            preserveSingleParagraph: false,
            into: result,
            nextSpanID: &nextSpanID,
            hasCodePills: &hasCodePills
        )
        return (result, hasCodePills)
    }

    static func renderSelectableCoalescedNSAttributedString(
        segments: [CoalescedMarkdownSegment],
        bodyScale: CGFloat,
        blockSpacing: CGFloat,
        colorScheme: ColorScheme,
        inlineMathImages: [String: RenderedMathFormula] = [:],
        maxInlineWidth: CGFloat? = nil,
        isRTL: Bool = false
    ) -> (attributed: NSAttributedString, hasInlineCodePills: Bool) {
        let bodySize = 15 * bodyScale
        let result = NSMutableAttributedString()
        var nextSpanID = 1
        var hasCodePills = false

        for (segIdx, segment) in segments.enumerated() {
            let isLastSegment = (segIdx == segments.count - 1)
            let trailingBlockSpace: CGFloat = isLastSegment ? 0 : blockSpacing

            switch segment {
            case .heading(let level, let text):
                let hSize = headingFontSize(level: level, bodyScale: bodyScale)
                let style = NSMutableParagraphStyle()
                style.lineSpacing = 1
                style.paragraphSpacingBefore = (segIdx > 0) ? (level <= 2 ? 6 : 2) : 0
                style.paragraphSpacing = trailingBlockSpace + (isLastSegment ? 0 : 2)
                style.lineBreakMode = .byWordWrapping
                if isRTL { style.baseWritingDirection = .rightToLeft }

                appendSelectableRichText(
                    text,
                    size: hSize,
                    weight: .bold,
                    paragraphStyle: style,
                    colorScheme: colorScheme,
                    inlineMathImages: inlineMathImages,
                    enableInlineCopyLinks: true,
                    maxInlineWidth: maxInlineWidth,
                    preserveSingleParagraph: true,
                    into: result,
                    nextSpanID: &nextSpanID,
                    hasCodePills: &hasCodePills
                )
                if !isLastSegment {
                    result.append(NSAttributedString(string: "\n", attributes: [
                        .font: UIFont.systemFont(ofSize: hSize, weight: .bold),
                        .paragraphStyle: style
                    ]))
                }

            case .paragraph(let text):
                let style = NSMutableParagraphStyle()
                style.lineSpacing = 3
                style.paragraphSpacing = trailingBlockSpace
                style.lineBreakMode = .byWordWrapping
                if isRTL { style.baseWritingDirection = .rightToLeft }

                appendSelectableRichText(
                    text,
                    size: bodySize,
                    weight: .regular,
                    paragraphStyle: style,
                    colorScheme: colorScheme,
                    inlineMathImages: inlineMathImages,
                    enableInlineCopyLinks: true,
                    maxInlineWidth: maxInlineWidth,
                    preserveSingleParagraph: true,
                    into: result,
                    nextSpanID: &nextSpanID,
                    hasCodePills: &hasCodePills
                )
                if !isLastSegment {
                    result.append(NSAttributedString(string: "\n", attributes: [
                        .font: UIFont.systemFont(ofSize: bodySize, weight: .regular),
                        .paragraphStyle: style
                    ]))
                }

            case .list(let items):
                for (itemIdx, item) in items.enumerated() {
                    let isLastItemInList = (itemIdx == items.count - 1)
                    let markerFont: UIFont = item.markerIsMonospaced
                        ? UIFont.monospacedSystemFont(ofSize: item.markerFontSize, weight: .semibold)
                        : UIFont.systemFont(ofSize: item.markerFontSize, weight: item.markerIsBold ? .bold : .regular)
                    let markerColor: UIColor = item.markerIsCheckedBlue ? .systemBlue : .secondaryLabel
                    let markerWidth = ceil((item.markerText as NSString).size(withAttributes: [.font: markerFont]).width)

                    let baseIndent = CGFloat(item.indentLevel) * 14 * bodyScale
                    let headIndent = baseIndent + markerWidth + 6
                    let style = NSMutableParagraphStyle()
                    style.firstLineHeadIndent = baseIndent
                    style.headIndent = headIndent
                    style.tabStops = [NSTextTab(textAlignment: .natural, location: headIndent)]
                    style.lineSpacing = 3
                    style.paragraphSpacing = isLastItemInList ? trailingBlockSpace : 4
                    style.lineBreakMode = .byWordWrapping
                    if isRTL { style.baseWritingDirection = .rightToLeft }

                    // Word Joiner after the tab keeps long unbreakable first tokens (e.g. file paths)
                    // on the same line as the bullet marker instead of orphaning the bullet alone.
                    result.append(NSAttributedString(string: "\(item.markerText)\t\u{2060}", attributes: [
                        .font: markerFont,
                        .foregroundColor: markerColor,
                        .paragraphStyle: style
                    ]))

                    let itemMaxWidth = maxInlineWidth.map { max(60, $0 - headIndent) }
                    appendSelectableRichText(
                        item.bodyText,
                        size: bodySize,
                        weight: .regular,
                        paragraphStyle: style,
                        colorScheme: colorScheme,
                        inlineMathImages: inlineMathImages,
                        enableInlineCopyLinks: true,
                        maxInlineWidth: itemMaxWidth,
                        preserveSingleParagraph: true,
                        into: result,
                        nextSpanID: &nextSpanID,
                        hasCodePills: &hasCodePills
                    )

                    if !isLastItemInList || !isLastSegment {
                        result.append(NSAttributedString(string: "\n", attributes: [
                            .font: UIFont.systemFont(ofSize: bodySize, weight: .regular),
                            .paragraphStyle: style
                        ]))
                    }
                }
            }
        }

        return (result, hasCodePills)
    }
}
