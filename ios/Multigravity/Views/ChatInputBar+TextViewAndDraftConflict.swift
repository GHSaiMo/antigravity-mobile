import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit
import ImageIO

struct ComposerHardwareKeyEvent {
    let key: ChatComposerHardwareKey
    let isRepeat: Bool
    let hasControl: Bool
    let hasCommand: Bool
    let hasOption: Bool
    let hasShift: Bool
    let isMarkedTextActive: Bool
    let now: TimeInterval
    let lastMarkedTextEndTime: TimeInterval
}

final class DraftAwareUITextView: UITextView {
    private let backingTextStorage: NSTextStorage
    var pendingInitialBottomScroll: Bool = false
    var isExpandedMode: Bool = false
    let placeholderLabel = UILabel()
    private var hasFlashedInitialScroll = false
    private var isTextLayoutDirty: Bool = true
    private var lastEnsuredLayoutBounds: CGSize = .zero
    private var lastEnsuredTextLength: Int = -1
    private var isZeroOffsetResetScheduled: Bool = false
    var visualLineThresholdForCallback: Int = 0
    var onVisualLineThresholdChanged: ((Bool) -> Void)? = nil
    private var lastReportedMeetsLineThreshold: Bool = false
    var isHoldToDictateIntercepting: Bool = false
    var onPasteImages: (([UIImage]) -> Void)? = nil
    var isPickerKeyboardNavActive: (() -> Bool)? = nil
    var onHardwareKeyEvent: ((ComposerHardwareKeyEvent) -> Bool)? = nil
    var lastMarkedTextEndTime: TimeInterval = 0
    private var lastHandledTabCommandTime: TimeInterval = 0
    private var activePressedKeyCodes: Set<UIKeyboardHIDUsage> = []

    override var keyCommands: [UIKeyCommand]? {
        var commands = super.keyCommands ?? []
        if isFirstResponder, markedTextRange == nil, isPickerKeyboardNavActive?() == true {
            let tabCommand = UIKeyCommand(
                input: "\t",
                modifierFlags: [],
                action: #selector(handlePickerTabKeyCommand)
            )
            tabCommand.wantsPriorityOverSystemBehavior = true
            commands.insert(tabCommand, at: 0)
        }
        return commands
    }

    @objc private func handlePickerTabKeyCommand() {
        let now = CACurrentMediaTime()
        let event = ComposerHardwareKeyEvent(
            key: .tab,
            isRepeat: false,
            hasControl: false,
            hasCommand: false,
            hasOption: false,
            hasShift: false,
            isMarkedTextActive: markedTextRange != nil,
            now: now,
            lastMarkedTextEndTime: lastMarkedTextEndTime
        )
        if onHardwareKeyEvent?(event) == true {
            lastHandledTabCommandTime = now
        }
    }

    @discardableResult
    override func resignFirstResponder() -> Bool {
        activePressedKeyCodes.removeAll()
        return super.resignFirstResponder()
    }

    override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        guard let handler = onHardwareKeyEvent else {
            super.pressesBegan(presses, with: event)
            return
        }
        let now = CACurrentMediaTime()
        let marked = markedTextRange != nil
        var remaining = Set<UIPress>()
        for press in presses {
            guard let key = press.key else {
                remaining.insert(press)
                continue
            }
            let mappedKey = Self.mapHardwareKey(key.keyCode)
            let isRepeat = activePressedKeyCodes.contains(key.keyCode)
            activePressedKeyCodes.insert(key.keyCode)

            if mappedKey == .tab, (now - lastHandledTabCommandTime) < 0.05 {
                // Already handled by priority Tab UIKeyCommand in the same keystroke
                continue
            }
            guard mappedKey != .other else {
                remaining.insert(press)
                continue
            }
            let flags = key.modifierFlags
            let hwEvent = ComposerHardwareKeyEvent(
                key: mappedKey,
                isRepeat: isRepeat,
                hasControl: flags.contains(.control),
                hasCommand: flags.contains(.command),
                hasOption: flags.contains(.alternate),
                hasShift: flags.contains(.shift),
                isMarkedTextActive: marked,
                now: now,
                lastMarkedTextEndTime: lastMarkedTextEndTime
            )
            if !handler(hwEvent) {
                remaining.insert(press)
            }
        }
        if !remaining.isEmpty {
            super.pressesBegan(remaining, with: event)
        }
    }

    override func pressesEnded(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        for press in presses {
            if let code = press.key?.keyCode {
                activePressedKeyCodes.remove(code)
            }
        }
        super.pressesEnded(presses, with: event)
    }

    override func pressesCancelled(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        for press in presses {
            if let code = press.key?.keyCode {
                activePressedKeyCodes.remove(code)
            }
        }
        super.pressesCancelled(presses, with: event)
    }

    private static func mapHardwareKey(_ code: UIKeyboardHIDUsage) -> ChatComposerHardwareKey {
        switch code {
        case .keyboardReturnOrEnter, .keypadEnter:
            return .returnKey
        case .keyboardTab:
            return .tab
        case .keyboardUpArrow:
            return .upArrow
        case .keyboardDownArrow:
            return .downArrow
        case .keyboardEscape:
            return .escape
        default:
            return .other
        }
    }

    override var canBecomeFirstResponder: Bool {
        !isHoldToDictateIntercepting && super.canBecomeFirstResponder
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHoldToDictateIntercepting else { return nil }
        return super.hitTest(point, with: event)
    }

    func markTextLayoutDirty() {
        isTextLayoutDirty = true
    }

    /// 精确统计真实视觉行数（含自动折行与末尾换行空行），达到阈值立即提前终止，超长草稿亦仅 O(minLines)。
    func hasAtLeastVisualLines(_ minLines: Int) -> Bool {
        guard minLines > 0 else { return true }
        let currentText = text ?? ""
        guard !currentText.isEmpty else { return false }
        var newlineCount = 0
        for scalar in currentText.unicodeScalars where scalar.value == 10 {
            newlineCount += 1
            if newlineCount >= minLines - 1 {
                return true
            }
        }
        guard bounds.width > 1 else { return false }
        let currentLen = textStorage.length
        if isTextLayoutDirty
            || currentLen != lastEnsuredTextLength
            || abs(bounds.width - lastEnsuredLayoutBounds.width) > 0.5 {
            layoutManager.ensureLayout(for: textContainer)
            isTextLayoutDirty = false
            lastEnsuredTextLength = currentLen
            lastEnsuredLayoutBounds = bounds.size
        }
        let glyphRange = layoutManager.glyphRange(for: textContainer)
        var lineCount = 0
        layoutManager.enumerateLineFragments(forGlyphRange: glyphRange) { _, _, _, _, stop in
            lineCount += 1
            if lineCount >= minLines {
                stop.pointee = true
            }
        }
        if lineCount < minLines && layoutManager.extraLineFragmentRect.height > 0.5 {
            lineCount += 1
        }
        return lineCount >= minLines
    }

    func reportVisualLineThresholdIfNeeded() {
        guard visualLineThresholdForCallback > 0, let callback = onVisualLineThresholdChanged else { return }
        let meets = hasAtLeastVisualLines(visualLineThresholdForCallback)
        if meets != lastReportedMeetsLineThreshold {
            lastReportedMeetsLineThreshold = meets
            DispatchQueue.main.async {
                callback(meets)
            }
        }
    }

    private func scheduleZeroOffsetResetIfNeeded() {
        guard !isZeroOffsetResetScheduled else { return }
        isZeroOffsetResetScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.isZeroOffsetResetScheduled = false
            guard !self.alwaysBounceVertical,
                  abs(self.contentOffset.y) > 0.5,
                  !self.isTracking,
                  !self.isDragging,
                  !self.isDecelerating else {
                return
            }
            self.setContentOffset(.zero, animated: false)
        }
    }

    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        if action == #selector(UIResponderStandardEditActions.paste(_:)),
           onPasteImages != nil,
           UIPasteboard.general.hasImages {
            return true
        }
        return super.canPerformAction(action, withSender: sender)
    }

    override func paste(_ sender: Any?) {
        if let onPasteImages,
           UIPasteboard.general.hasImages,
           !UIPasteboard.general.hasStrings {
            if let imgs = UIPasteboard.general.images, !imgs.isEmpty {
                onPasteImages(imgs)
                return
            }
            if let img = UIPasteboard.general.image {
                onPasteImages([img])
                return
            }
        }
        super.paste(sender)
    }

    init() {
        let storage = NSTextStorage()
        let layoutMgr = NSLayoutManager()
        storage.addLayoutManager(layoutMgr)
        let container = NSTextContainer(size: CGSize(width: 0, height: CGFloat.greatestFiniteMagnitude))
        container.widthTracksTextView = true
        container.heightTracksTextView = false
        layoutMgr.addTextContainer(container)
        self.backingTextStorage = storage
        super.init(frame: .zero, textContainer: container)

        isScrollEnabled = true
        contentInsetAdjustmentBehavior = .never
        delaysContentTouches = false
        canCancelContentTouches = true
        placeholderLabel.textColor = .placeholderText
        placeholderLabel.numberOfLines = 1
        placeholderLabel.lineBreakMode = .byTruncatingTail
        placeholderLabel.isUserInteractionEnabled = false
        addSubview(placeholderLabel)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    var maxCollapsedLines: Int = 5

    override var intrinsicContentSize: CGSize {
        let refWidth = bounds.width > 40 ? bounds.width : 280
        let natural = measuredTotalHeight(forWidth: refWidth)
        if isExpandedMode {
            return CGSize(width: UIView.noIntrinsicMetric, height: natural)
        }
        let lineH = max(font?.lineHeight ?? 20, 20.5)
        let vInset = textContainerInset.top + textContainerInset.bottom
        let minH = max(44, ceil(lineH) + vInset)
        let maxH = ceil(lineH * CGFloat(max(1, maxCollapsedLines))) + vInset
        return CGSize(width: UIView.noIntrinsicMetric, height: min(max(minH, natural), maxH))
    }

    override func layoutSubviews() {
        if !isScrollEnabled {
            isScrollEnabled = true
        }
        super.layoutSubviews()
        let x = textContainerInset.left + 1
        let y = textContainerInset.top
        let maxW = max(0, bounds.width - textContainerInset.left - textContainerInset.right - 2)
        let lineH = ceil(placeholderLabel.font?.lineHeight ?? 20)
        let wantLines = isExpandedMode ? 0 : 1
        if placeholderLabel.numberOfLines != wantLines {
            placeholderLabel.numberOfLines = wantLines
            placeholderLabel.lineBreakMode = isExpandedMode ? .byWordWrapping : .byTruncatingTail
        }
        let placeholderH: CGFloat
        if isExpandedMode && maxW > 0 {
            let maxH = max(lineH, bounds.height - y - textContainerInset.bottom)
            let fit = placeholderLabel.sizeThatFits(CGSize(width: maxW, height: maxH))
            placeholderH = min(maxH, max(lineH, ceil(fit.height)))
        } else {
            placeholderH = lineH
        }
        let targetFrame = CGRect(x: x, y: y, width: maxW, height: placeholderH)
        if placeholderLabel.frame != targetFrame {
            placeholderLabel.frame = targetFrame
        }
        let currentText = text ?? ""
        let shouldHidePlaceholder = !currentText.isEmpty
        if placeholderLabel.isHidden != shouldHidePlaceholder {
            placeholderLabel.isHidden = shouldHidePlaceholder
        }

        if bounds.width > 1 && bounds.height > 1 {
            let overflows: Bool
            if isExpandedMode {
                // 全屏模式始终允许滚动且按需由 TextKit 惰性排版可视区，避免首帧全量 ensureLayout 阻塞滑入动画。
                overflows = true
            } else if currentText.isEmpty {
                isTextLayoutDirty = false
                lastEnsuredTextLength = 0
                lastEnsuredLayoutBounds = bounds.size
                overflows = false
            } else {
                let currentLen = textStorage.length
                let needsEnsureLayout = isTextLayoutDirty
                    || markedTextRange != nil
                    || currentLen != lastEnsuredTextLength
                    || abs(bounds.width - lastEnsuredLayoutBounds.width) > 0.5
                if needsEnsureLayout {
                    layoutManager.ensureLayout(for: textContainer)
                    isTextLayoutDirty = false
                    lastEnsuredTextLength = currentLen
                    lastEnsuredLayoutBounds = bounds.size
                }
                overflows = contentSize.height > bounds.height + 1.5
            }
            let allowBounce = isExpandedMode || overflows
            if alwaysBounceVertical != allowBounce {
                alwaysBounceVertical = allowBounce
            }
            if showsVerticalScrollIndicator != allowBounce {
                showsVerticalScrollIndicator = allowBounce
            }
            if !allowBounce && abs(contentOffset.y) > 0.5 && !isTracking && !isDragging && !isDecelerating {
                // Never synchronously mutate contentOffset inside layoutSubviews (prevents UIKit/SwiftUI layout re-entrancy on iOS 26).
                scheduleZeroOffsetResetIfNeeded()
            }
            if !isExpandedMode {
                reportVisualLineThresholdIfNeeded()
            }
        }

        scrollToDraftBottomIfNeeded()
    }

    func updatePlaceholder(text placeholder: String, fontSize: CGFloat, alignment: NSTextAlignment = .natural) {
        var needsLayout = false
        if placeholderLabel.text != placeholder {
            placeholderLabel.text = placeholder
            needsLayout = true
        }
        if placeholderLabel.font?.pointSize != fontSize {
            placeholderLabel.font = .systemFont(ofSize: fontSize)
            needsLayout = true
        }
        if placeholderLabel.textAlignment != alignment {
            placeholderLabel.textAlignment = alignment
            needsLayout = true
        }
        let shouldHide = !((self.text ?? "").isEmpty)
        if placeholderLabel.isHidden != shouldHide {
            placeholderLabel.isHidden = shouldHide
            needsLayout = true
        }
        if needsLayout {
            setNeedsLayout()
        }
    }

    /// 计算给定有限宽度下的真实排版总高度（绝不接受 infinity，亦不修改任何滚动状态）
    func measuredTotalHeight(forWidth width: CGFloat) -> CGFloat {
        let safeWidth = (width.isFinite && width > 40) ? width : (bounds.width > 40 ? bounds.width : 280)
        let currentStr = text ?? ""
        if currentStr.isEmpty {
            let lineH = ceil(font?.lineHeight ?? 20.5)
            return lineH + textContainerInset.top + textContainerInset.bottom
        }
        let fit = sizeThatFits(CGSize(width: safeWidth, height: .greatestFiniteMagnitude))
        return ceil(fit.height)
    }

    /// 确保当前光标（含底部内边距和末尾空行）完整滚动进可视区，不会卡在圆角底边之上
    func scrollSelectionToVisibleWithPadding(animated: Bool = false) {
        guard bounds.width > 1, bounds.height > 1 else { return }
        let currentStr = text ?? ""
        if currentStr.isEmpty {
            if !alwaysBounceVertical && abs(contentOffset.y) > 0.5 && !isTracking && !isDragging && !isDecelerating {
                setContentOffset(.zero, animated: false)
            }
            return
        }
        layoutManager.ensureLayout(for: textContainer)
        isTextLayoutDirty = false
        lastEnsuredTextLength = textStorage.length
        lastEnsuredLayoutBounds = bounds.size
        guard contentSize.height > bounds.height + 1 else { return }
        let nsLen = (currentStr as NSString).length
        if selectedRange.location >= nsLen && selectedRange.length == 0 {
            let maxOffsetY = max(0, contentSize.height - bounds.height)
            if maxOffsetY > 0.5 && contentOffset.y < maxOffsetY - 1 {
                setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: animated)
            }
            return
        }
        if let endPos = selectedTextRange?.end {
            let caret = caretRect(for: endPos)
            if !caret.isNull && !caret.isInfinite {
                let padded = caret.insetBy(dx: 0, dy: -max(8, textContainerInset.bottom))
                scrollRectToVisible(padded, animated: animated)
                return
            }
        }
        scrollRangeToVisible(selectedRange)
    }

    func scrollToDraftBottomIfNeeded() {
        guard pendingInitialBottomScroll,
              bounds.width > 1,
              bounds.height > 1 else {
            return
        }
        layoutManager.ensureLayout(for: textContainer)
        let nsLen = ((text ?? "") as NSString).length
        let endRange = NSRange(location: nsLen, length: 0)
        if !isFirstResponder && nsLen > 0 {
            selectedRange = endRange
        }
        let maxOffsetY = max(0, contentSize.height - bounds.height)
        if maxOffsetY > 0.5 {
            setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: false)
            pendingInitialBottomScroll = false
            if !hasFlashedInitialScroll {
                hasFlashedInitialScroll = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) { [weak self] in
                    self?.flashScrollIndicators()
                }
            }
        } else {
            pendingInitialBottomScroll = false
        }
    }
}

struct BracketPlaceholderUITextView: UIViewRepresentable {
    @Binding var text: String
    let placeholder: String
    var placeholderAlignment: NSTextAlignment = .natural
    @Binding var isFocused: Bool
    @Binding var pendingSelectFirstPlaceholder: Bool
    @Binding var pendingPlaceholderSearchStartUTF16: Int
    @Binding var selectionUTF16: NSRange
    @Binding var isMarkedTextActive: Bool
    @Binding var pendingCursorUTF16Offset: Int?
    var isExpanded: Bool = false
    var isActiveHost: Bool = true
    var isHiddenInComposer: Bool = false
    var isHoldToDictateIntercepting: Bool = false
    var maxCollapsedLines: Int = 5
    var fontSize: CGFloat = 16
    var textContainerInset: UIEdgeInsets = UIEdgeInsets(top: 11, left: 14, bottom: 11, right: 14)
    var visualLineThreshold: Int = 0
    var onVisualLineThresholdChanged: ((Bool) -> Void)? = nil
    var onDidBecomeFirstResponder: (() -> Void)? = nil
    var onPasteImages: (([UIImage]) -> Void)? = nil
    var isPickerKeyboardNavActive: (() -> Bool)? = nil
    var onHardwareKeyEvent: ((ComposerHardwareKeyEvent) -> Bool)? = nil

    private static let placeholderRegex = try? NSRegularExpression(pattern: "\\[[^\\[\\]\\n]+\\]")

    static func bracketPlaceholderRanges(in text: String) -> [NSRange] {
        guard let regex = placeholderRegex, !text.isEmpty else { return [] }
        let fullRange = NSRange(location: 0, length: (text as NSString).length)
        return regex.matches(in: text, options: [], range: fullRange).map(\.range)
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> DraftAwareUITextView {
        let textView = DraftAwareUITextView()
        textView.delegate = context.coordinator
        textView.isHoldToDictateIntercepting = isHoldToDictateIntercepting
        textView.isUserInteractionEnabled = !isHoldToDictateIntercepting
        textView.font = .systemFont(ofSize: fontSize)
        textView.textColor = .label
        textView.backgroundColor = .clear
        textView.textContainerInset = textContainerInset
        textView.textContainer.lineFragmentPadding = 0
        textView.isExpandedMode = isExpanded
        textView.maxCollapsedLines = maxCollapsedLines
        textView.isScrollEnabled = true
        textView.alwaysBounceVertical = isExpanded
        textView.showsVerticalScrollIndicator = isExpanded
        textView.showsHorizontalScrollIndicator = false
        textView.isDirectionalLockEnabled = false
        textView.clipsToBounds = true
        textView.isHidden = isHiddenInComposer
        textView.visualLineThresholdForCallback = visualLineThreshold
        textView.onVisualLineThresholdChanged = onVisualLineThresholdChanged
        textView.onPasteImages = onPasteImages
        textView.isPickerKeyboardNavActive = isPickerKeyboardNavActive
        textView.onHardwareKeyEvent = onHardwareKeyEvent
        textView.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        textView.setContentCompressionResistancePriority(.defaultLow, for: .vertical)
        textView.setContentHuggingPriority(.defaultLow, for: .vertical)
        textView.updatePlaceholder(text: placeholder, fontSize: fontSize, alignment: placeholderAlignment)

        if !text.isEmpty {
            textView.text = text
            let nsLen = (text as NSString).length
            let initialLoc = selectionUTF16.length == 0
                ? min(max(0, selectionUTF16.location), nsLen)
                : nsLen
            let targetRange = NSRange(location: initialLoc, length: 0)
            textView.selectedRange = targetRange
            textView.pendingInitialBottomScroll = !isExpanded && initialLoc >= nsLen
            DispatchQueue.main.async {
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
            }
        }

        if isActiveHost && isFocused {
            context.coordinator.lastParentFocused = true
            DispatchQueue.main.async {
                if self.isActiveHost && self.isFocused && !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                    textView.scrollSelectionToVisibleWithPadding()
                }
            }
        }

        let tapGesture = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tapGesture.numberOfTapsRequired = 1
        tapGesture.cancelsTouchesInView = false
        tapGesture.delegate = context.coordinator
        tapGesture.require(toFail: textView.panGestureRecognizer)
        textView.addGestureRecognizer(tapGesture)
        return textView
    }

    func updateUIView(_ uiView: DraftAwareUITextView, context: Context) {
        context.coordinator.parent = self
        uiView.isHoldToDictateIntercepting = isHoldToDictateIntercepting
        if uiView.isUserInteractionEnabled == isHoldToDictateIntercepting {
            uiView.isUserInteractionEnabled = !isHoldToDictateIntercepting
        }
        uiView.isExpandedMode = isExpanded
        if uiView.isHidden != isHiddenInComposer {
            UIView.performWithoutAnimation {
                CATransaction.begin()
                CATransaction.setDisableActions(true)
                uiView.isHidden = isHiddenInComposer
                CATransaction.commit()
            }
        }
        uiView.visualLineThresholdForCallback = visualLineThreshold
        uiView.onVisualLineThresholdChanged = onVisualLineThresholdChanged
        uiView.onPasteImages = onPasteImages
        uiView.isPickerKeyboardNavActive = isPickerKeyboardNavActive
        uiView.onHardwareKeyEvent = onHardwareKeyEvent
        if !uiView.isScrollEnabled {
            uiView.isScrollEnabled = true
        }
        if uiView.font?.pointSize != fontSize {
            uiView.font = .systemFont(ofSize: fontSize)
            uiView.markTextLayoutDirty()
            uiView.setNeedsLayout()
        }
        if uiView.textContainerInset != textContainerInset {
            uiView.textContainerInset = textContainerInset
            uiView.markTextLayoutDirty()
            uiView.setNeedsLayout()
        }
        uiView.updatePlaceholder(text: placeholder, fontSize: fontSize, alignment: placeholderAlignment)

        let wasExpanded = context.coordinator.lastExpandedState
        context.coordinator.lastExpandedState = isExpanded

        let parentFocused = isFocused
        let wasActiveHost = context.coordinator.lastIsActiveHost
        context.coordinator.lastIsActiveHost = isActiveHost
        let focusChangedFromParent = (parentFocused != context.coordinator.lastParentFocused) || (!wasActiveHost && isActiveHost)
        context.coordinator.lastParentFocused = parentFocused

        if !isActiveHost {
            // 非活跃宿主处于遮挡态或动画过渡态时跳过同步，避免全屏输入时后台内联 UITextView 重复排版与高度抖动；
            // 待重新接管 isActiveHost 时会自动同步最新文本、光标与行数状态。
            return
        }

        if uiView.markedTextRange == nil && uiView.text != text {
            let requestedOffset = pendingCursorUTF16Offset
            let shouldScrollEnd = requestedOffset == nil && (!uiView.isFirstResponder || !context.coordinator.hasObservedUserTyping)
            uiView.text = text
            uiView.markTextLayoutDirty()
            uiView.placeholderLabel.isHidden = !text.isEmpty
            let nsLen = (text as NSString).length
            if let req = requestedOffset {
                let clamped = min(max(0, req), nsLen)
                let targetRange = NSRange(location: clamped, length: 0)
                uiView.selectedRange = targetRange
                DispatchQueue.main.async {
                    self.pendingCursorUTF16Offset = nil
                    if self.selectionUTF16 != targetRange {
                        self.selectionUTF16 = targetRange
                    }
                }
            } else if !wasActiveHost && isActiveHost {
                let clampedLoc = min(max(0, selectionUTF16.location), nsLen)
                let clampedLen = min(max(0, selectionUTF16.length), nsLen - clampedLoc)
                uiView.selectedRange = NSRange(location: clampedLoc, length: clampedLen)
            } else if !text.isEmpty && shouldScrollEnd {
                uiView.selectedRange = NSRange(location: nsLen, length: 0)
                uiView.pendingInitialBottomScroll = true
            } else {
                let currentSel = uiView.selectedRange
                if currentSel.location > nsLen || currentSel.location + currentSel.length > nsLen {
                    uiView.selectedRange = NSRange(location: nsLen, length: 0)
                }
            }
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            if !text.isEmpty || abs(uiView.contentOffset.y) > 0.5 {
                DispatchQueue.main.async {
                    if uiView.pendingInitialBottomScroll {
                        uiView.scrollToDraftBottomIfNeeded()
                    } else {
                        uiView.scrollSelectionToVisibleWithPadding()
                    }
                }
            }
        } else if !wasActiveHost && isActiveHost && uiView.markedTextRange == nil {
            let nsLen = ((uiView.text ?? "") as NSString).length
            let clampedLoc = min(max(0, selectionUTF16.location), nsLen)
            let clampedLen = min(max(0, selectionUTF16.length), nsLen - clampedLoc)
            let targetRange = NSRange(location: clampedLoc, length: clampedLen)
            if uiView.selectedRange != targetRange {
                uiView.selectedRange = targetRange
            }
        } else if let req = pendingCursorUTF16Offset, uiView.markedTextRange == nil {
            let nsLen = ((uiView.text ?? "") as NSString).length
            let clamped = min(max(0, req), nsLen)
            let targetRange = NSRange(location: clamped, length: 0)
            if uiView.selectedRange != targetRange {
                uiView.selectedRange = targetRange
            }
            DispatchQueue.main.async {
                self.pendingCursorUTF16Offset = nil
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if wasExpanded != isExpanded {
            uiView.markTextLayoutDirty()
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) {
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if pendingSelectFirstPlaceholder {
            let currentText = uiView.text ?? text
            let searchStart = max(0, min(pendingPlaceholderSearchStartUTF16, (currentText as NSString).length))
            let firstRange = Self.bracketPlaceholderRanges(in: currentText).first { $0.location >= searchStart }
            DispatchQueue.main.async {
                self.pendingSelectFirstPlaceholder = false
                self.pendingPlaceholderSearchStartUTF16 = 0
            }
            if let firstRange {
                uiView.pendingInitialBottomScroll = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                    if !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                    }
                    uiView.selectedRange = firstRange
                    uiView.scrollRangeToVisible(firstRange)
                }
                return
            }
        }

        if focusChangedFromParent {
            if parentFocused && !uiView.isFirstResponder {
                let preserveCursor = isExpanded || (!wasActiveHost && isActiveHost)
                DispatchQueue.main.async {
                    if self.isActiveHost && self.isFocused && !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                        if !preserveCursor, !context.coordinator.hasObservedUserTyping, let current = uiView.text, !current.isEmpty {
                            let endRange = NSRange(location: (current as NSString).length, length: 0)
                            uiView.selectedRange = endRange
                        }
                        uiView.scrollSelectionToVisibleWithPadding()
                    }
                }
            } else if !parentFocused && uiView.isFirstResponder {
                DispatchQueue.main.async {
                    if self.isActiveHost && !self.isFocused && uiView.isFirstResponder {
                        uiView.resignFirstResponder()
                    }
                }
            }
        }
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: DraftAwareUITextView, context: Context) -> CGSize? {
        let fallbackWidth = uiView.bounds.width > 40 ? uiView.bounds.width : 280
        let targetWidth: CGFloat
        if let w = proposal.width, w.isFinite, w > 40 {
            targetWidth = w
        } else {
            targetWidth = fallbackWidth
        }

        if isExpanded {
            let proposedH = proposal.height
            let targetHeight: CGFloat
            if let h = proposedH, h.isFinite, h > 0 {
                targetHeight = max(44, h)
            } else {
                targetHeight = 200
            }
            return CGSize(width: targetWidth, height: targetHeight)
        }

        uiView.maxCollapsedLines = maxCollapsedLines
        let lineHeight = max(uiView.font?.lineHeight ?? 20, 20.5)
        let verticalInset = uiView.textContainerInset.top + uiView.textContainerInset.bottom
        let minHeight = max(44, ceil(lineHeight) + verticalInset)
        let maxHeight = ceil(lineHeight * CGFloat(maxCollapsedLines)) + verticalInset
        let naturalHeight = uiView.measuredTotalHeight(forWidth: targetWidth)
        var clampedHeight = min(max(minHeight, naturalHeight), maxHeight)
        if let proposedH = proposal.height, proposedH.isFinite, proposedH > 0 {
            clampedHeight = min(clampedHeight, max(minHeight, proposedH))
        }
        return CGSize(width: targetWidth, height: clampedHeight)
    }

    final class Coordinator: NSObject, UITextViewDelegate, UIGestureRecognizerDelegate {
        var parent: BracketPlaceholderUITextView
        var lastParentFocused: Bool = false
        var lastExpandedState: Bool = false
        var lastIsActiveHost: Bool = true
        var hasObservedUserTyping: Bool = false
        var wasMarkedTextActive: Bool = false

        init(parent: BracketPlaceholderUITextView) {
            self.parent = parent
        }

        private func recordMarkedTextTransition(on textView: UITextView, isMarked: Bool) {
            if wasMarkedTextActive && !isMarked, let draftView = textView as? DraftAwareUITextView {
                draftView.lastMarkedTextEndTime = CACurrentMediaTime()
            }
            wasMarkedTextActive = isMarked
        }

        func textViewDidChange(_ textView: UITextView) {
            hasObservedUserTyping = true
            if let draftView = textView as? DraftAwareUITextView {
                draftView.pendingInitialBottomScroll = false
                draftView.markTextLayoutDirty()
                let shouldHide = !((textView.text ?? "").isEmpty)
                if draftView.placeholderLabel.isHidden != shouldHide {
                    draftView.placeholderLabel.isHidden = shouldHide
                }
            }
            let newText = textView.text ?? ""
            let marked = textView.markedTextRange != nil
            recordMarkedTextTransition(on: textView, isMarked: marked)
            let sel = textView.selectedRange
            if parent.isMarkedTextActive != marked {
                parent.isMarkedTextActive = marked
            }
            if parent.selectionUTF16 != sel {
                parent.selectionUTF16 = sel
            }
            if parent.text != newText {
                parent.text = newText
            }
            textView.invalidateIntrinsicContentSize()
            if let draftView = textView as? DraftAwareUITextView {
                draftView.reportVisualLineThresholdIfNeeded()
                if draftView.isScrollEnabled {
                    DispatchQueue.main.async {
                        draftView.scrollSelectionToVisibleWithPadding()
                    }
                }
            }
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            recordMarkedTextTransition(on: textView, isMarked: marked)
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                guard self.parent.isActiveHost else { return }
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
            }
        }

        func textViewDidBeginEditing(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                if !self.parent.isActiveHost {
                    guard let claim = self.parent.onDidBecomeFirstResponder else { return }
                    claim()
                }
                self.lastParentFocused = true
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
                if !self.parent.isFocused {
                    self.parent.isFocused = true
                }
            }
        }

        func textViewDidEndEditing(_ textView: UITextView) {
            DispatchQueue.main.async {
                self.lastParentFocused = false
                if self.parent.isActiveHost && self.parent.isFocused {
                    self.parent.isFocused = false
                }
            }
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            true
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            guard let textView = recognizer.view as? UITextView,
                  let text = textView.text, !text.isEmpty else { return }
            let ranges = BracketPlaceholderUITextView.bracketPlaceholderRanges(in: text)
            guard !ranges.isEmpty else { return }

            var location = recognizer.location(in: textView)
            location.x -= textView.textContainerInset.left
            location.y -= textView.textContainerInset.top

            let layoutManager = textView.layoutManager
            let textContainer = textView.textContainer
            var fraction: CGFloat = 0
            let charIndex = layoutManager.characterIndex(
                for: location,
                in: textContainer,
                fractionOfDistanceBetweenInsertionPoints: &fraction
            )

            let matchedRange = ranges.first { range in
                if NSLocationInRange(charIndex, range) {
                    return true
                }
                if charIndex > 0 && fraction < 0.2 && NSLocationInRange(charIndex - 1, range) {
                    return true
                }
                return false
            }
            guard let targetRange = matchedRange else { return }

            let glyphRange = layoutManager.glyphRange(forCharacterRange: targetRange, actualCharacterRange: nil)
            var boundingRect = layoutManager.boundingRect(forGlyphRange: glyphRange, in: textContainer)
            boundingRect = boundingRect.insetBy(dx: -6, dy: -6)
            guard boundingRect.contains(location) else { return }

            DispatchQueue.main.async {
                if !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                }
                textView.selectedRange = targetRange
            }
        }
    }
}

/// Non-blocking native frosted-glass conflict banner displayed above the composer whenever a concurrent
/// cross-device draft edit collides with an actively focused dirty composer or returns HTTP 409 Conflict.
struct DraftConflictBannerHost: View {
    @Environment(\.colorScheme) private var colorScheme
    let viewModel: ChatViewModel
    @ObservedObject private var syncManager = RoamingDraftSyncManager.shared

    private var activeConflict: DraftConflictState? {
        syncManager.conflict(forLocalKey: viewModel.draftKey)
    }

    private func remotePreviewSummary(for conflict: DraftConflictState) -> String? {
        if conflict.remoteDraft.deleted {
            return nil
        }
        let trimmed = conflict.remoteDraft.text
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "\n", with: " ")
        let attCount = conflict.remoteDraft.attachments.count
        if !trimmed.isEmpty && attCount > 0 {
            return String(localized: "\(trimmed) · \(attCount) 项附件", locale: AppUILanguage.westernDigitLocale)
        }
        if !trimmed.isEmpty {
            return trimmed
        }
        if attCount > 0 {
            return String(localized: "包含 \(attCount) 项附件", locale: AppUILanguage.westernDigitLocale)
        }
        return nil
    }

    var body: some View {
        Group {
            if let conflict = activeConflict {
                let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .center, spacing: 7) {
                        Image(systemName: "arrow.triangle.2.circlepath.circle.fill")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(.orange)

                        VStack(alignment: .leading, spacing: 1.5) {
                            Text(
                                conflict.remoteDraft.deleted
                                    ? String(localized: "\(conflict.remoteDeviceLabel) 已清空草稿")
                                    : String(localized: "检测到来自 \(conflict.remoteDeviceLabel) 的草稿更新")
                            )
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                                .truncationMode(.tail)

                            if let summary = remotePreviewSummary(for: conflict) {
                                Text(summary)
                                    .font(.system(size: 11.5))
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                        }

                        Spacer(minLength: 0)
                    }

                    HStack(spacing: 6) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                syncManager.resolveConflictUseRemote(scopeKey: conflict.scopeKey)
                            }
                        } label: {
                            Text(String(localized: "使用远端版本"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundStyle(.white)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .padding(.horizontal, 10)
                                .frame(height: 27)
                                .background(Color.indigo, in: Capsule())
                        }
                        .buttonStyle(.plain)

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                syncManager.resolveConflictKeepLocal(scopeKey: conflict.scopeKey)
                            }
                        } label: {
                            Text(String(localized: "保留当前并覆盖"))
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .padding(.horizontal, 10)
                                .frame(height: 27)
                                .background(Color.primary.opacity(0.08), in: Capsule())
                                .overlay(
                                    Capsule()
                                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.7)
                                )
                        }
                        .buttonStyle(.plain)

                        if !conflict.remoteDraft.deleted {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                    syncManager.resolveConflictMerge(scopeKey: conflict.scopeKey)
                                }
                            } label: {
                                Text(String(localized: "合并两版"))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(.orange)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                    .padding(.horizontal, 10)
                                    .frame(height: 27)
                                    .background(Color.orange.opacity(0.14), in: Capsule())
                                    .overlay(
                                        Capsule()
                                            .stroke(Color.orange.opacity(0.32), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }

                        Spacer(minLength: 0)
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .background {
                    ZStack {
                        shape.fill(.ultraThinMaterial)
                        shape.fill(
                            colorScheme == .dark
                                ? Color(red: 0.14, green: 0.13, blue: 0.11).opacity(0.74)
                                : Color.white.opacity(0.86)
                        )
                    }
                }
                .clipShape(shape)
                .overlay {
                    shape.strokeBorder(Color.orange.opacity(colorScheme == .dark ? 0.34 : 0.28), lineWidth: 0.85)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 8, x: 0, y: 3)
                .padding(.horizontal, 12)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.86), value: activeConflict?.id)
    }
}
