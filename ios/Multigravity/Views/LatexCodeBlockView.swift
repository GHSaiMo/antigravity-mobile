import SwiftUI
import UIKit

/// Interactive fenced LaTeX / TeX code block card aligned 1:1 with MermaidDiagramView & CodeBlockView.
/// - Pure math formulas default to rendered KaTeX with a compact header toggle (`公式` | `代码`);
///   if KaTeX rejects the syntax, it silently falls back to highlighted source with no error banner.
/// - LaTeX documents containing math default to syntax-highlighted code with a compact toggle (`代码` | `预览`).
public struct LatexCodeBlockView: View {
    public enum BlockMode: Hashable {
        case rendered
        case code
    }

    public let lang: String
    public let code: String
    public let kind: LaTeXDocumentConverter.LatexCodeBlockKind
    public let bodyScale: CGFloat
    public let codeScale: CGFloat
    public let isStreaming: Bool
    public let onImageTap: ((URL) -> Void)?

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.markdownAvailableWidth) private var markdownAvailableWidth

    @State private var viewMode: BlockMode
    @State private var rendered: RenderedMathFormula? = nil
    @State private var formulaFailed: Bool = false
    @State private var isCopied: Bool = false

    public init(
        lang: String,
        code: String,
        kind: LaTeXDocumentConverter.LatexCodeBlockKind,
        bodyScale: CGFloat = 1.0,
        codeScale: CGFloat = 1.0,
        isStreaming: Bool = false,
        onImageTap: ((URL) -> Void)? = nil
    ) {
        self.lang = lang
        self.code = code
        self.kind = kind
        self.bodyScale = bodyScale
        self.codeScale = codeScale
        self.isStreaming = isStreaming
        self.onImageTap = onImageTap
        if case .pureFormula = kind {
            self._viewMode = State(initialValue: .rendered)
        } else {
            self._viewMode = State(initialValue: .code)
        }
    }

    private var pureFormulaLatex: String? {
        if case .pureFormula(let latex) = kind { return latex }
        return nil
    }

    private var isPureFormula: Bool {
        pureFormulaLatex != nil
    }

    private var fontSize: CGFloat {
        16.5 * bodyScale
    }

    private var effectiveIsDark: Bool {
        colorScheme == .dark
    }

    private var renderTaskKey: String {
        "\(pureFormulaLatex ?? "")|\(fontSize)|\(effectiveIsDark)"
    }

    public var body: some View {
        let info = FileIconResolver.resolve(for: lang.isEmpty ? "latex" : lang)
        let activeFormula: RenderedMathFormula? = {
            guard let latex = pureFormulaLatex else { return nil }
            return rendered ?? KaTeXRenderEngine.shared.cached(
                latex: latex,
                displayMode: true,
                fontSize: fontSize,
                isDark: effectiveIsDark
            )
        }()

        VStack(alignment: .leading, spacing: 0) {
            // Header Bar (aligned with MermaidDiagramView & CodeBlockView)
            HStack(spacing: 6) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(info.color)
                        .frame(width: 7, height: 7)
                    Text(info.displayName)
                        .font(.system(size: 11, weight: .bold, design: .monospaced))
                        .foregroundColor(info.color)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }

                Spacer(minLength: 4)

                if !isShareExport {
                    if !(isPureFormula && formulaFailed) {
                        let tabs: [(mode: BlockMode, title: String)] = isPureFormula
                            ? [(.rendered, String(localized: "公式")), (.code, String(localized: "代码"))]
                            : [(.code, String(localized: "代码")), (.rendered, String(localized: "预览"))]
                        HStack(spacing: 2) {
                            ForEach(tabs, id: \.mode) { tab in
                                Button(action: {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.easeInOut(duration: 0.16)) {
                                        viewMode = tab.mode
                                    }
                                }) {
                                    Text(tab.title)
                                        .font(.system(size: 11, weight: viewMode == tab.mode ? .semibold : .regular))
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                        .padding(.horizontal, 6.5)
                                        .padding(.vertical, 3)
                                        .background(viewMode == tab.mode ? Color(uiColor: .systemBackground) : Color.clear)
                                        .foregroundColor(viewMode == tab.mode ? .primary : .secondary)
                                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                                        .shadow(color: viewMode == tab.mode ? Color.black.opacity(0.08) : Color.clear, radius: 1, y: 0.5)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(2)
                        .background(Color(uiColor: .quaternarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                    }

                    Button(action: {
                        let formatted = code.hasSuffix("\n") ? code : "\(code)\n"
                        UIPasteboard.general.string = formatted
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        CopiedHUD.show(String(localized: "已复制代码"))
                        withAnimation { isCopied = true }
                        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
                            isCopied = false
                        }
                    }) {
                        HStack(spacing: 3) {
                            Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                .font(.system(size: 10))
                            Text(isCopied ? String(localized: "已复制") : String(localized: "复制"))
                                .font(.system(size: 11))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        .foregroundColor(isCopied ? .indigo : .secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(Color(uiColor: .tertiarySystemBackground).opacity(0.8))

            Divider()

            if viewMode == .rendered && !(isPureFormula && formulaFailed) {
                if let latex = pureFormulaLatex {
                    formulaBody(latex: latex, activeFormula: activeFormula)
                } else {
                    let previewMd = LaTeXDocumentConverter.toMarkdown(code)
                    MarkdownContentView(content: previewMd, isStreaming: false, onImageTap: onImageTap)
                        .environment(\.markdownAvailableWidth, markdownAvailableWidth.map { max($0 - 24, 160) })
                        .padding(12)
                }
            } else {
                highlightedCodeBody
            }
        }
        .background(Color(uiColor: .tertiarySystemBackground).opacity(0.5))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.secondary.opacity(0.2), lineWidth: 1)
        )
        .task(id: renderTaskKey) {
            guard let latex = pureFormulaLatex, !isShareExport else { return }
            if let hit = KaTeXRenderEngine.shared.cached(
                latex: latex,
                displayMode: true,
                fontSize: fontSize,
                isDark: effectiveIsDark
            ) {
                rendered = hit
                formulaFailed = false
                return
            }
            if isStreaming {
                try? await Task.sleep(nanoseconds: 260_000_000)
                guard !Task.isCancelled else { return }
            }
            let result = await KaTeXRenderEngine.shared.render(
                latex: latex,
                displayMode: true,
                fontSize: fontSize,
                isDark: effectiveIsDark
            )
            guard !Task.isCancelled else { return }
            rendered = result
            if result == nil {
                formulaFailed = true
                viewMode = .code
            }
        }
    }

    @ViewBuilder
    private func formulaBody(latex: String, activeFormula: RenderedMathFormula?) -> some View {
        Group {
            if let formula = activeFormula {
                ViewThatFits(in: .horizontal) {
                    Image(uiImage: formula.image)
                        .interpolation(.high)
                        .resizable()
                        .frame(width: formula.width, height: formula.height)
                        .foregroundColor(.primary)
                        .padding(.horizontal, 14)
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.vertical, 2)
                    ScrollView(.horizontal, showsIndicators: false) {
                        Image(uiImage: formula.image)
                            .interpolation(.high)
                            .resizable()
                            .frame(width: formula.width, height: formula.height)
                            .foregroundColor(.primary)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 2)
                    }
                }
            } else {
                let fallbackText = MathSymbolProcessor.cleanMathExpression(
                    latex.replacingOccurrences(of: #"\\\\"#, with: "\n")
                )
                ViewThatFits(in: .horizontal) {
                    Text(fallbackText)
                        .font(.system(size: 15.5 * bodyScale, design: .serif))
                        .foregroundColor(.primary)
                        .lineSpacing(4)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: true, vertical: true)
                        .padding(.horizontal, 14)
                        .frame(maxWidth: .infinity, alignment: .center)
                    ScrollView(.horizontal, showsIndicators: false) {
                        Text(fallbackText)
                            .font(.system(size: 15.5 * bodyScale, design: .serif))
                            .foregroundColor(.primary)
                            .lineSpacing(4)
                            .fixedSize(horizontal: true, vertical: true)
                            .padding(.horizontal, 14)
                    }
                }
            }
        }
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity)
    }

    @ViewBuilder
    private var highlightedCodeBody: some View {
        let highlighted = CodeSyntaxHighlighter.highlight(
            code: code,
            language: lang.isEmpty ? "latex" : lang,
            isDark: effectiveIsDark,
            useNord: false,
            themeID: nil
        )
        ScrollView(.horizontal, showsIndicators: true) {
            Text(highlighted)
                .font(.system(size: 12.5 * codeScale, design: .monospaced))
                .foregroundColor(.primary)
                .textSelection(.enabled)
                .padding(10)
        }
        .environment(\.layoutDirection, .leftToRight)
        .fixedSize(horizontal: false, vertical: true)
    }
}
