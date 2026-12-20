import SwiftUI
import UIKit

// MARK: - Markdown → Plain Text (for copy / free selection)

/// Converts Markdown into the text the user actually sees on screen:
/// inline markers (`**bold**`, `*italic*`, `` `code` ``, `[link](url)`) are removed,
/// while line breaks, list bullets / numbers, table rows and code block bodies are kept.
public enum MarkdownPlainText {
    public static func convert(_ content: String) -> String {
        let blocks = MarkdownBlockCache.shared.blocks(for: content)
        var parts: [String] = []

        for block in blocks {
            switch block {
            case .frontmatter(_, let raw, _):
                parts.append(raw.trimmingCharacters(in: .whitespacesAndNewlines))
            case .heading(_, _, let text):
                parts.append(inline(text))
            case .divider:
                parts.append("────────")
            case .codeBlock(_, _, let code):
                parts.append(code.trimmingCharacters(in: .newlines))
            case .mathBlock(_, let latex):
                parts.append(MathSymbolProcessor.cleanMathExpression(latex.replacingOccurrences(of: #"\\\\"#, with: "\n")))
            case .table(_, let headers, let rows, _):
                var lines = [headers.map(inline).joined(separator: "\t")]
                lines += rows.map { $0.map(inline).joined(separator: "\t") }
                parts.append(lines.joined(separator: "\n"))
            case .list(_, let items, let indents):
                parts.append(items.enumerated().map { idx, item in
                    let level = idx < indents.count ? max(0, min(indents[idx], 4)) : 0
                    let prefix = level > 0 ? String(repeating: "  ", count: level) : ""
                    return prefix + "• " + inline(item)
                }.joined(separator: "\n"))
            case .orderedList(_, let start, let items):
                parts.append(items.enumerated().map { "\(start + $0.offset). " + inline($0.element) }.joined(separator: "\n"))
            case .alert(_, let type, let content):
                let inner = convert(content)
                parts.append(inner.isEmpty ? "[\(type.title)]" : "[\(type.title)]\n\(inner)")
            case .blockquote(_, let content):
                parts.append(convert(content))
            case .details(_, let summary, let content, _, _):
                let inlineSummary = summary.isEmpty ? "" : inline(summary)
                let title = inlineSummary.isEmpty ? String(localized: "详情") : inlineSummary
                let inner = convert(content)
                parts.append(inner.isEmpty ? "▸ \(title)" : "▸ \(title)\n\(inner)")
            case .paragraph(_, let text):
                parts.append(inline(text))
            case .image(_, let alt, _):
                if !alt.isEmpty { parts.append(alt) }
            case .agentEmbed(_, let src):
                let filename = (src as NSString).lastPathComponent
                parts.append(String(localized: "[交互组件: \(filename)]"))
            case .pluginCard(_, let catalogId):
                parts.append(String(localized: "[推荐插件: \(catalogId)]"))
            case .automationCard(_, let sidecarId):
                parts.append("[\(String(localized: "定时自动化")): \(sidecarId)]")
            case .carousel(_, let slides):
                let slideTexts = slides.map { convert($0.content) }
                parts.append(slideTexts.joined(separator: "\n\n"))
            }
        }
        return parts.filter { !$0.isEmpty }.joined(separator: "\n\n")
    }

    static func inline(_ text: String) -> String {
        let processed = MathSymbolProcessor.process(text)
        let attr = MarkdownContentView.renderInlineMarkdown(processed, enableInlineCopyLinks: false)
        return String(attr.characters).trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

// MARK: - Centered "copied" HUD

@MainActor
enum CopiedHUD {
    private static weak var current: UIView?

    static func show(_ message: String = String(localized: "已复制全部文字")) {
        guard let window = UIApplication.shared.connectedScenes
            .compactMap({ $0 as? UIWindowScene })
            .flatMap({ $0.windows })
            .first(where: { $0.isKeyWindow }) else { return }
        current?.removeFromSuperview()

        let label = UILabel()
        label.text = message
        label.textColor = .white
        label.font = .systemFont(ofSize: 15, weight: .medium)
        label.textAlignment = .center
        label.backgroundColor = UIColor.black.withAlphaComponent(0.78)
        label.layer.cornerRadius = 14
        label.clipsToBounds = true
        label.isUserInteractionEnabled = false
        label.sizeToFit()
        label.frame.size = CGSize(width: label.frame.width + 40, height: label.frame.height + 24)
        label.center = CGPoint(x: window.bounds.midX, y: window.bounds.midY)
        label.alpha = 0
        window.addSubview(label)
        current = label

        UIView.animate(withDuration: 0.15, animations: { label.alpha = 1 }) { _ in
            UIView.animate(withDuration: 0.25, delay: 1.0, options: [], animations: { label.alpha = 0 }) { _ in
                label.removeFromSuperview()
            }
        }
    }
}
