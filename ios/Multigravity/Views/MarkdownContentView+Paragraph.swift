import SwiftUI

/// Renders inline Markdown rich text while asynchronously upgrading any complex inline
/// LaTeX formulas (fractions, radicals, limits, matrices, etc.) via KaTeXRenderEngine.
/// Plain paragraphs without complex inline math incur zero Task or State overhead.
struct MathAwareInlineTextView: View {
    let text: String
    let size: CGFloat
    let weight: Font.Weight
    let lineSpacing: CGFloat
    let colorScheme: ColorScheme
    let isStreaming: Bool
    let enableInlineCopyLinks: Bool

    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.markdownAvailableWidth) private var markdownAvailableWidth
    @Environment(\.inlineSelectionEnabled) private var inlineSelectionEnabled
    @Environment(\.inlineSelectionQuoteAction) private var inlineSelectionQuoteAction
    @Environment(\.inlineSelectionSideQuestionAction) private var inlineSelectionSideQuestionAction
    @Environment(\.openURL) private var openURL
    @State private var inlineMathImages: [String: RenderedMathFormula] = [:]

    init(
        text: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        lineSpacing: CGFloat = 3,
        colorScheme: ColorScheme,
        isStreaming: Bool = false,
        enableInlineCopyLinks: Bool = true
    ) {
        self.text = text
        self.size = size
        self.weight = weight
        self.lineSpacing = lineSpacing
        self.colorScheme = colorScheme
        self.isStreaming = isStreaming
        self.enableInlineCopyLinks = enableInlineCopyLinks
    }

    private var mayContainInlineCode: Bool {
        text.contains("`")
            || text.localizedCaseInsensitiveContains("<code")
            || text.localizedCaseInsensitiveContains("<kbd")
    }

    @ViewBuilder
    private func renderStyledText(_ richText: Text) -> some View {
        if mayContainInlineCode {
            if #available(iOS 18.0, *) {
                richText.textRenderer(InlineCodePillTextRenderer(isDark: colorScheme == .dark))
            } else {
                richText
            }
        } else {
            richText
        }
    }

    private var shouldUseInlineSelectableTextView: Bool {
        inlineSelectionEnabled && !isStreaming && !isShareExport
    }

    var body: some View {
        let complexFormulas = MathSymbolProcessor.complexInlineFormulas(in: text)
        if complexFormulas.isEmpty {
            if shouldUseInlineSelectableTextView {
                InlineSelectableMarkdownTextView(
                    text: text,
                    size: size,
                    weight: weight,
                    lineSpacing: lineSpacing,
                    colorScheme: colorScheme,
                    inlineMathImages: [:],
                    enableInlineCopyLinks: enableInlineCopyLinks,
                    maxInlineWidth: markdownAvailableWidth,
                    onQuote: inlineSelectionQuoteAction,
                    onSideQuestion: inlineSelectionSideQuestionAction,
                    openURL: openURL
                )
                .frame(maxWidth: AppUILanguage.current.isRTL ? .infinity : nil, alignment: .leading)
            } else {
                renderStyledText(
                    MarkdownContentView.renderRichText(
                        text,
                        size: size,
                        weight: weight,
                        colorScheme: colorScheme,
                        isStreaming: isStreaming,
                        enableInlineCopyLinks: enableInlineCopyLinks && !isShareExport
                    )
                )
            }
        } else {
            let isDark = (colorScheme == .dark)
            let mathFontSize = size
            let taskKey = "\(text)|\(mathFontSize)|\(isDark)|\(isStreaming)"
            Group {
                if shouldUseInlineSelectableTextView {
                    InlineSelectableMarkdownTextView(
                        text: text,
                        size: size,
                        weight: weight,
                        lineSpacing: lineSpacing,
                        colorScheme: colorScheme,
                        inlineMathImages: inlineMathImages,
                        enableInlineCopyLinks: enableInlineCopyLinks,
                        maxInlineWidth: markdownAvailableWidth,
                        onQuote: inlineSelectionQuoteAction,
                        onSideQuestion: inlineSelectionSideQuestionAction,
                        openURL: openURL
                    )
                    .frame(maxWidth: AppUILanguage.current.isRTL ? .infinity : nil, alignment: .leading)
                } else {
                    renderStyledText(
                        MarkdownContentView.renderRichText(
                            text,
                            size: size,
                            weight: weight,
                            colorScheme: colorScheme,
                            inlineMathImages: inlineMathImages,
                            isStreaming: isStreaming,
                            enableInlineCopyLinks: enableInlineCopyLinks && !isShareExport,
                            maxInlineWidth: markdownAvailableWidth
                        )
                    )
                }
            }
            .task(id: taskKey) {
                if isShareExport { return }
                var updated = inlineMathImages
                var changed = false
                var uncached: [(key: String, latex: String, isDisplay: Bool)] = []
                var seenUncachedKeys = Set<String>()
                for item in complexFormulas {
                    let key = KaTeXRenderEngine.cacheKey(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: mathFontSize,
                        isDark: isDark
                    )
                    if updated[key] != nil { continue }
                    if let hit = KaTeXRenderEngine.shared.cached(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: mathFontSize,
                        isDark: isDark
                    ) {
                        updated[key] = hit
                        changed = true
                    } else if seenUncachedKeys.insert(key).inserted {
                        uncached.append((key: key, latex: item.latex, isDisplay: item.isDisplay))
                    }
                }
                if changed {
                    inlineMathImages = updated
                }
                guard !uncached.isEmpty else { return }
                if isStreaming {
                    // 流式末尾段落的未缓存公式防抖 200ms，避免每帧吐字反复启动 WebView 渲染导致行高跳动
                    try? await Task.sleep(nanoseconds: 200_000_000)
                    guard !Task.isCancelled else { return }
                }
                // Submit all uncached inline formulas concurrently so KaTeXRenderEngine coalesces
                // them into a single Batch Atlas snapshot instead of serializing one by one.
                let renderedBatch: [(String, RenderedMathFormula)] = await withTaskGroup(
                    of: (String, RenderedMathFormula?).self
                ) { group in
                    for item in uncached {
                        group.addTask {
                            let rendered = await KaTeXRenderEngine.shared.render(
                                latex: item.latex,
                                displayMode: item.isDisplay,
                                fontSize: mathFontSize,
                                isDark: isDark
                            )
                            return (item.key, rendered)
                        }
                    }
                    var results: [(String, RenderedMathFormula)] = []
                    results.reserveCapacity(uncached.count)
                    for await (key, rendered) in group {
                        if let rendered {
                            results.append((key, rendered))
                        }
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

struct EquatableMarkdownParagraphView: View, Equatable {
    let text: String
    let size: CGFloat
    let colorScheme: ColorScheme
    var isStreaming: Bool = false

    var body: some View {
        let cleanText = MarkdownContentView.replaceHtmlBreaks(in: text).trimmingCharacters(in: .whitespacesAndNewlines)
        let segments = MarkdownContentView.parsePlanSegments(cleanText)
        if segments.count <= 1 && (segments.first?.isPlanButton != true) {
            MathAwareInlineTextView(text: cleanText, size: size, colorScheme: colorScheme, isStreaming: isStreaming)
                .font(.system(size: size))
                .lineSpacing(3)
                .fixedSize(horizontal: false, vertical: true)
        } else {
            FlowLayout(horizontalSpacing: 4, verticalSpacing: 6) {
                ForEach(segments) { segment in
                    switch segment {
                    case .text(_, let content):
                        let trimmed = content.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !trimmed.isEmpty {
                            MathAwareInlineTextView(text: trimmed, size: size, colorScheme: colorScheme, isStreaming: isStreaming)
                                .font(.system(size: size))
                                .lineSpacing(3)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    case .planButton(_, let title, let uri):
                        PlanButtonView(title: title, uri: uri)
                    }
                }
            }
        }
    }
}

extension MarkdownContentView {
    // MARK: - Plan Link Segmentation & Paragraph Flow
    
    @ViewBuilder
    func paragraphView(text: String, size: CGFloat = 15, isStreaming: Bool = false) -> some View {
        EquatableMarkdownParagraphView(text: text, size: size, colorScheme: colorScheme, isStreaming: isStreaming)
    }
    
    static let planRegex = try? NSRegularExpression(
        pattern: #"(?:(?<!\!)\[([^\]]+)\]\(([^)]+)\)|(?<![a-zA-Z0-9_\-\.\/])((?:implementation_plan|walkthrough)\.md)(?![a-zA-Z0-9_\-\.\/]))"#,
        options: [.caseInsensitive]
    )
    
    public static func parsePlanSegments(_ rawText: String) -> [PlanSegment] {
        guard rawText.contains("implementation_plan") || rawText.contains("walkthrough") else {
            return [.text(id: "text-0", content: rawText)]
        }
        
        guard let regex = planRegex else {
            return [.text(id: "text-0", content: rawText)]
        }
        
        let nsText = rawText as NSString
        let allMatches = regex.matches(in: rawText, range: NSRange(location: 0, length: nsText.length))
        
        let codeSpans = rawText.contains("`") ? codeSpanIndexSet(in: rawText) : IndexSet()
        
        let matches = allMatches.filter { m in
            if !codeSpans.isEmpty {
                let r = m.range
                if !codeSpans.intersection(IndexSet(integersIn: r.location ..< (r.location + r.length))).isEmpty {
                    return false
                }
            }
            if m.range(at: 1).location != NSNotFound && m.range(at: 2).location != NSNotFound {
                let g1 = nsText.substring(with: m.range(at: 1)).lowercased()
                let g2 = nsText.substring(with: m.range(at: 2)).lowercased()
                return g1.contains("implementation_plan") || g1.contains("walkthrough") ||
                       g2.contains("implementation_plan") || g2.contains("walkthrough")
            } else if m.range(at: 3).location != NSNotFound {
                return true
            }
            return false
        }
        
        guard !matches.isEmpty else {
            return [.text(id: "text-0", content: rawText)]
        }
        
        var segments: [PlanSegment] = []
        var lastEnd = 0
        var segIdx = 0
        
        for (idx, match) in matches.enumerated() {
            let matchRange = match.range
            var prefix = ""
            if matchRange.location > lastEnd {
                prefix = nsText.substring(with: NSRange(location: lastEnd, length: matchRange.location - lastEnd))
            }
            
            let nextIndex = matchRange.location + matchRange.length
            let suffixLength = (idx + 1 < matches.count) ? (matches[idx + 1].range.location - nextIndex) : (nsText.length - nextIndex)
            let suffixPreview = nsText.substring(with: NSRange(location: nextIndex, length: suffixLength))
            
            // If the plan link was wrapped in markdown delimiters (e.g. **[implementation_plan.md](...)**),
            // strip them from prefix and suffix so no dangling asterisks/ticks surround the button.
            var strippedLength = 0
            if prefix.hasSuffix("**") && suffixPreview.hasPrefix("**") {
                prefix = String(prefix.dropLast(2))
                strippedLength = 2
            } else if prefix.hasSuffix("*") && suffixPreview.hasPrefix("*") {
                prefix = String(prefix.dropLast(1))
                strippedLength = 1
            } else if prefix.hasSuffix("__") && suffixPreview.hasPrefix("__") {
                prefix = String(prefix.dropLast(2))
                strippedLength = 2
            } else if prefix.hasSuffix("`") && suffixPreview.hasPrefix("`") {
                prefix = String(prefix.dropLast(1))
                strippedLength = 1
            } else if prefix.hasSuffix(String(MarkdownContentView.highlightStartMarker))
                && suffixPreview.hasPrefix(String(MarkdownContentView.highlightEndMarker)) {
                prefix = String(prefix.dropLast(1))
                strippedLength = 1
            }
            
            let trimmedPrefix = prefix.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedPrefix.isEmpty {
                segments.append(.text(id: "seg-\(segIdx)", content: prefix))
                segIdx += 1
            }
            
            var title = "implementation_plan.md"
            var uri = "implementation_plan.md"
            
            if match.range(at: 1).location != NSNotFound && match.range(at: 2).location != NSNotFound {
                title = nsText.substring(with: match.range(at: 1)).trimmingCharacters(in: .whitespaces)
                uri = nsText.substring(with: match.range(at: 2)).trimmingCharacters(in: .whitespaces)
            } else if match.range(at: 3).location != NSNotFound {
                let fn = nsText.substring(with: match.range(at: 3)).trimmingCharacters(in: .whitespaces)
                title = fn
                uri = fn
            }
            
            segments.append(.planButton(id: "seg-\(segIdx)", title: title, uri: uri))
            segIdx += 1
            
            lastEnd = matchRange.location + matchRange.length + strippedLength
        }
        
        if lastEnd < nsText.length {
            let suffix = nsText.substring(with: NSRange(location: lastEnd, length: nsText.length - lastEnd))
            let punctChars: Set<Character> = ["。", ".", "，", ",", "！", "!", "？", "?", "；", ";", "：", ":"]
            let trimmedSuffix = suffix.trimmingCharacters(in: .whitespacesAndNewlines)
            // If suffix only consists of trailing punctuation and whitespace, drop it to avoid dangling orphan punctuation.
            // If it contains meaningful text, preserve it as a unified text segment.
            let hasMeaningfulContent = trimmedSuffix.contains { !punctChars.contains($0) }
            if hasMeaningfulContent {
                segments.append(.text(id: "seg-\(segIdx)", content: suffix))
                segIdx += 1
            }
        }
        
        return segments
    }
}
