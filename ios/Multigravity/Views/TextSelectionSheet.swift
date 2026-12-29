import SwiftUI
import UIKit

// MARK: - Text Selection Card Sheet (Big Bang Tokenized + Native Free Selection)

public struct TextSelectionSheet: View {
    public enum SelectionMode: String, CaseIterable, Identifiable {
        case tokens
        case free

        public var id: String { rawValue }
    }

    public static let modeStorageKey = "antigravity.text_selection_sheet_mode"

    @Environment(\.dismiss) var dismiss
    public let title: String
    public let content: String
    public let markdownContent: String?
    public let onQuote: ((String) -> Void)?
    public let onSideQuestion: ((String) -> Void)?

    @AppStorage(Self.modeStorageKey) private var mode: SelectionMode = .tokens
    @State private var tokenSelectionRange: ClosedRange<Int>? = nil
    @State private var freeSelectedText: String = ""
    @State private var clearSelectionToken: Int = 0
    @State private var bigBangDocument: BigBangDocument?

    public init(
        title: String = String(localized: "选择文本"),
        content: String,
        markdownContent: String? = nil,
        onQuote: ((String) -> Void)? = nil,
        onSideQuestion: ((String) -> Void)? = nil
    ) {
        self.title = title
        self.content = content
        self.markdownContent = markdownContent
        self.onQuote = onQuote
        self.onSideQuestion = onSideQuestion
        let initialMode = SelectionMode(
            rawValue: UserDefaults.standard.string(forKey: Self.modeStorageKey) ?? ""
        ) ?? .tokens
        self._bigBangDocument = State(
            initialValue: initialMode == .tokens
                ? BigBangTokenizer.build(plainText: content, markdownContent: markdownContent)
                : nil
        )
    }

    private var modeBinding: Binding<SelectionMode> {
        Binding(
            get: { mode },
            set: { newMode in
                if newMode == .tokens && bigBangDocument == nil {
                    bigBangDocument = BigBangTokenizer.build(
                        plainText: content,
                        markdownContent: markdownContent
                    )
                }
                mode = newMode
            }
        )
    }

    private var activeSelectedText: String {
        switch mode {
        case .tokens:
            guard let range = tokenSelectionRange, let doc = bigBangDocument else { return "" }
            return doc.extractText(for: range).trimmingCharacters(in: .whitespacesAndNewlines)
        case .free:
            return freeSelectedText.trimmingCharacters(in: .whitespacesAndNewlines)
        }
    }

    private var hasSelection: Bool {
        !activeSelectedText.isEmpty
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                // Mode & Hint Strip
                HStack(spacing: 8) {
                    HStack(spacing: 5) {
                        Image(systemName: mode == .tokens ? "hand.draw" : "hand.tap")
                            .font(.system(size: 11.5, weight: .medium))
                        Text(
                            mode == .tokens
                                ? String(localized: "轻点首尾词块或按住滑动选区")
                                : String(localized: "长按拖动手柄可精细选择局部文本")
                        )
                        .font(.system(size: 11.5))
                        .lineLimit(1)
                    }
                    .foregroundColor(.secondary)

                    Spacer(minLength: 4)

                    Picker("", selection: modeBinding) {
                        Text(String(localized: "分词")).tag(SelectionMode.tokens)
                        Text(String(localized: "自由")).tag(SelectionMode.free)
                    }
                    .pickerStyle(.segmented)
                    .frame(width: 112)
                    .controlSize(.small)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background(BigBangPalette.hintStripBackground)

                Divider()

                let effectiveFontSize = 15.5 * AppSettings.shared.fontSizeScale.bodyScale

                if mode == .tokens, let doc = bigBangDocument {
                    BigBangCollectionViewRepresentable(
                        document: doc,
                        fontSize: effectiveFontSize,
                        selectedRange: $tokenSelectionRange
                    )
                    .background(BigBangPalette.canvasBackground)
                } else if mode == .tokens {
                    Color.clear
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .background(BigBangPalette.canvasBackground)
                        .onAppear {
                            if bigBangDocument == nil {
                                bigBangDocument = BigBangTokenizer.build(
                                    plainText: content,
                                    markdownContent: markdownContent
                                )
                            }
                        }
                } else {
                    SelectableTextViewRepresentable(
                        text: content,
                        fontSize: effectiveFontSize,
                        clearSelectionToken: clearSelectionToken,
                        onSelectionChange: { sel in
                            if freeSelectedText != sel {
                                freeSelectedText = sel
                            }
                        },
                        onQuote: onQuote.map { cb in
                            { snippet in
                                cb(snippet)
                                dismiss()
                            }
                        },
                        onSideQuestion: onSideQuestion.map { cb in
                            { snippet in
                                cb(snippet)
                                dismiss()
                            }
                        }
                    )
                    .background(Color(uiColor: .systemBackground))
                }

                Divider()

                bottomActionBar
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    if mode == .tokens && tokenSelectionRange != nil {
                        Button(String(localized: "取消选择")) {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            tokenSelectionRange = nil
                        }
                        .font(.system(size: 15, weight: .medium))
                        .foregroundStyle(BigBangPalette.accentIndigo)
                    } else {
                        Button(String(localized: "关闭")) {
                            dismiss()
                        }
                        .font(.system(size: 15))
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        copyAllText()
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "doc.on.doc")
                                .font(.system(size: 13))
                            Text("全部复制")
                                .font(.system(size: 15, weight: .medium))
                        }
                    }
                }
            }
            .onChange(of: mode) { _, newMode in
                if newMode == .tokens && bigBangDocument == nil {
                    bigBangDocument = BigBangTokenizer.build(
                        plainText: content,
                        markdownContent: markdownContent
                    )
                }
                tokenSelectionRange = nil
                freeSelectedText = ""
                clearSelectionToken &+= 1
            }
        }
    }

    @ViewBuilder
    private var bottomActionBar: some View {
        let selected = activeSelectedText
        let count = selected.count
        VStack(spacing: 8) {
            if !selected.isEmpty {
                HStack(spacing: 8) {
                    Text(String(localized: "已选 \(count) 字", locale: AppUILanguage.westernDigitLocale))
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(BigBangPalette.accentIndigo)
                    Text(
                        selected
                            .replacingOccurrences(of: #"\s+"#, with: " ", options: .regularExpression)
                            .trimmingCharacters(in: .whitespacesAndNewlines)
                    )
                    .font(.system(size: 12))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    Spacer(minLength: 4)
                    if mode == .free {
                        Button {
                            freeSelectedText = ""
                            clearSelectionToken &+= 1
                        } label: {
                            Text(String(localized: "清除"))
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(.secondary)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            HStack(spacing: 8) {
                Button {
                    copySelection(selected)
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "doc.on.doc")
                            .font(.system(size: 13, weight: .medium))
                        Text(String(localized: "复制"))
                            .font(.system(size: 14, weight: .semibold))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 10)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .foregroundColor(hasSelection ? .primary : .secondary.opacity(0.55))
                    .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(!hasSelection)

                if let onQuote {
                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        let snippet = selected
                        onQuote(snippet)
                        dismiss()
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "quote.opening")
                                .font(.system(size: 12.5, weight: .semibold))
                            Text(String(localized: "引用回复"))
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .background(hasSelection ? BigBangPalette.accentIndigo : BigBangPalette.disabledQuoteBg)
                        .foregroundColor(hasSelection ? .white : BigBangPalette.disabledQuoteFg)
                        .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(!hasSelection)
                }

                if let onSideQuestion {
                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        let snippet = selected
                        onSideQuestion(snippet)
                        dismiss()
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "questionmark.bubble")
                                .font(.system(size: 13, weight: .semibold))
                            Text(String(localized: "旁路提问"))
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .background(hasSelection ? BigBangPalette.activeSideQuestionBg : Color(uiColor: .secondarySystemBackground).opacity(0.6))
                        .foregroundColor(hasSelection ? BigBangPalette.accentIndigo : .secondary.opacity(0.55))
                        .overlay(
                            RoundedRectangle(cornerRadius: 11, style: .continuous)
                                .stroke(hasSelection ? BigBangPalette.accentIndigo.opacity(0.32) : Color.clear, lineWidth: 0.8)
                        )
                        .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(!hasSelection)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.top, 9)
        .padding(.bottom, 12)
        .background(Color(uiColor: .systemBackground))
    }

    private func copySelection(_ text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let formatted = trimmed.hasSuffix("\n") ? trimmed : "\(trimmed)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制选中文本"))
        dismiss()
    }

    private func copyAllText() {
        let formatted = content.hasSuffix("\n") ? content : "\(content)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制全部文字"))
    }
}

// MARK: - Selectable UITextView Representable (Free Mode with Native iOS 16+ Edit Menu)

struct SelectableTextViewRepresentable: UIViewRepresentable {
    let text: String
    var fontSize: CGFloat = 15.5
    var clearSelectionToken: Int = 0
    var onSelectionChange: ((String) -> Void)? = nil
    var onQuote: ((String) -> Void)? = nil
    var onSideQuestion: ((String) -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> CustomSelectableTextView {
        let textView = CustomSelectableTextView()
        textView.isEditable = false
        textView.isSelectable = true
        textView.isScrollEnabled = true
        textView.alwaysBounceVertical = true
        textView.backgroundColor = .clear
        textView.tintColor = .systemIndigo
        textView.textContainerInset = UIEdgeInsets(top: 14, left: 16, bottom: 24, right: 16)
        applyContent(to: textView, coordinator: context.coordinator)
        textView.delegate = context.coordinator
        if #available(iOS 18.0, *) {
            textView.writingToolsBehavior = .none
        }
        return textView
    }

    func updateUIView(_ uiView: CustomSelectableTextView, context: Context) {
        context.coordinator.parent = self
        if context.coordinator.lastAppliedText != text || context.coordinator.lastAppliedFontSize != fontSize {
            applyContent(to: uiView, coordinator: context.coordinator)
        }
        if context.coordinator.lastClearSelectionToken != clearSelectionToken {
            context.coordinator.lastClearSelectionToken = clearSelectionToken
            context.coordinator.isSuppressingSelectionCallback = true
            defer { context.coordinator.isSuppressingSelectionCallback = false }
            if uiView.selectedTextRange != nil {
                uiView.selectedTextRange = nil
            }
            if uiView.isFirstResponder {
                uiView.resignFirstResponder()
            }
        }
    }

    private func applyContent(to textView: UITextView, coordinator: Coordinator) {
        coordinator.isSuppressingSelectionCallback = true
        defer { coordinator.isSuppressingSelectionCallback = false }
        let paragraphStyle = NSMutableParagraphStyle()
        paragraphStyle.lineSpacing = 5
        textView.attributedText = NSAttributedString(
            string: text,
            attributes: [
                .font: UIFont.systemFont(ofSize: fontSize),
                .foregroundColor: UIColor.label,
                .paragraphStyle: paragraphStyle
            ]
        )
        coordinator.lastAppliedText = text
        coordinator.lastAppliedFontSize = fontSize
    }

    @MainActor
    final class Coordinator: NSObject, UITextViewDelegate {
        var parent: SelectableTextViewRepresentable
        var lastAppliedText: String?
        var lastAppliedFontSize: CGFloat?
        var lastClearSelectionToken: Int
        var isSuppressingSelectionCallback = false

        init(parent: SelectableTextViewRepresentable) {
            self.parent = parent
            self.lastClearSelectionToken = parent.clearSelectionToken
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
            guard !isSuppressingSelectionCallback else { return }
            guard let range = textView.selectedTextRange,
                  let selected = textView.text(in: range) else {
                parent.onSelectionChange?("")
                return
            }
            parent.onSelectionChange?(selected)
        }

        func textView(
            _ textView: UITextView,
            editMenuForTextIn range: NSRange,
            suggestedActions: [UIMenuElement]
        ) -> UIMenu? {
            guard range.length > 0,
                  let textRange = textView.selectedTextRange,
                  let selected = textView.text(in: textRange)?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !selected.isEmpty else {
                return UIMenu(children: [])
            }
            var actions: [UIMenuElement] = [
                UIAction(
                    title: String(localized: "复制"),
                    image: UIImage(systemName: "doc.on.doc")
                ) { [weak textView] _ in
                    textView?.copy(nil)
                }
            ]
            if let onQuote = parent.onQuote {
                actions.append(UIAction(
                    title: String(localized: "引用回复"),
                    image: UIImage(systemName: "quote.opening")
                ) { _ in
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    onQuote(selected)
                })
            }
            if let onSideQuestion = parent.onSideQuestion {
                actions.append(UIAction(
                    title: String(localized: "旁路提问"),
                    image: UIImage(systemName: "questionmark.bubble")
                ) { _ in
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    onSideQuestion(selected)
                })
            }
            return UIMenu(children: actions)
        }
    }
}

// MARK: - Custom UITextView Intercepting Selection Copy with Linebreak

final class CustomSelectableTextView: UITextView {
    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        if action == #selector(copy(_:)) {
            return selectedRange.length > 0
        }
        return false
    }

    override func copy(_ sender: Any?) {
        guard let selectedRange = selectedTextRange,
              let selectedText = text(in: selectedRange),
              !selectedText.isEmpty else {
            super.copy(sender)
            return
        }

        let formatted = selectedText.hasSuffix("\n") ? selectedText : "\(selectedText)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制选中文本"))
    }
}
