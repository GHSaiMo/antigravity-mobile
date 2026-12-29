import SwiftUI
import UIKit

// MARK: - Text Selection Card Sheet (Native Free Selection)

public struct TextSelectionSheet: View {
    @Environment(\.dismiss) var dismiss
    public let title: String
    public let content: String
    public let markdownContent: String?
    public let onQuote: ((String) -> Void)?
    public let onSideQuestion: ((String) -> Void)?

    @State private var selectedText: String = ""
    @State private var clearSelectionToken: Int = 0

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
    }

    private var activeSelectedText: String {
        selectedText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var hasSelection: Bool {
        !activeSelectedText.isEmpty
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                let effectiveFontSize = 15.5 * AppSettings.shared.fontSizeScale.bodyScale

                SelectableTextViewRepresentable(
                    text: content,
                    fontSize: effectiveFontSize,
                    clearSelectionToken: clearSelectionToken,
                    onSelectionChange: { sel in
                        selectedText = sel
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

                Divider()

                bottomActionBar
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button(String(localized: "关闭")) {
                        dismiss()
                    }
                    .font(.system(size: 15))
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
                    Button {
                        selectedText = ""
                        clearSelectionToken &+= 1
                    } label: {
                        Text(String(localized: "清除"))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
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

// MARK: - Selectable UITextView Representable (Native iOS 16+ Edit Menu)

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
            uiView.selectedTextRange = nil
        }
    }

    private func applyContent(to textView: UITextView, coordinator: Coordinator) {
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

        init(parent: SelectableTextViewRepresentable) {
            self.parent = parent
            self.lastClearSelectionToken = parent.clearSelectionToken
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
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
