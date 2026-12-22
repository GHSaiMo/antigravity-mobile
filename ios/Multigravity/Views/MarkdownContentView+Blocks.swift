import SwiftUI

extension MarkdownContentView {
    // MARK: - Subviews
    
    @ViewBuilder
    func headingView(level: Int, text: String, bodyScale: CGFloat? = nil, isStreaming: Bool = false) -> some View {
        let baseSize: CGFloat = {
            switch level {
            case 1: return 20
            case 2: return 18
            case 3: return 16
            case 4: return 15
            default: return 14
            }
        }()
        let resolvedScale = bodyScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale) * markdownFontScaleMultiplier)
        let size = baseSize * resolvedScale
        
        MathAwareInlineTextView(text: text, size: size, weight: .bold, lineSpacing: 0, colorScheme: colorScheme, isStreaming: isStreaming)
            .font(.system(size: size, weight: .bold))
            .foregroundColor(.primary)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.top, level <= 2 ? 6 : 2)
            .padding(.bottom, 2)
    }
    
    @ViewBuilder
    func codeBlockView(lang: String, code: String, codeScale: CGFloat? = nil, isStreaming: Bool = false) -> some View {
        let info = FileIconResolver.resolve(for: lang)
        let sharePreset: ThemePreset? = {
            if let themeID = shareCardThemeID, !themeID.isEmpty {
                return ThemePresetCatalog.findByThemeKey(themeID, fallbackIsDark: colorScheme == .dark)
            }
            if shareCardUseNord == true {
                return ThemePresetCatalog.findByThemeKey("nord", fallbackIsDark: true)
            }
            return nil
        }()
        let headerBg = sharePreset.map { $0.isDefaultStyle ? Color(uiColor: .tertiarySystemBackground).opacity(0.8) : $0.surfaceVariant.opacity(0.75) }
            ?? Color(uiColor: .tertiarySystemBackground).opacity(0.8)
        let cardBg = sharePreset.map { $0.isDefaultStyle ? Color(uiColor: .tertiarySystemBackground).opacity(0.5) : $0.codeBlockBg }
            ?? Color(uiColor: .tertiarySystemBackground).opacity(0.5)
        let cardBorder = sharePreset.map { $0.isDefaultStyle ? Color.secondary.opacity(0.2) : $0.border }
            ?? Color.secondary.opacity(0.2)
        
        VStack(alignment: .leading, spacing: 0) {
            // Header bar
            HStack(spacing: 8) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(info.color)
                        .frame(width: 7, height: 7)
                    if !info.glyph.isEmpty {
                        Text(info.glyph)
                            .font(.system(size: 11))
                    }
                    Text(info.displayName)
                        .font(.system(size: 11, weight: .bold, design: .monospaced))
                        .foregroundColor(info.color)
                }
                
                Spacer()
                
                if !isShareExport {
                Button(action: {
                    let formatted = code.hasSuffix("\n") ? code : "\(code)\n"
                    UIPasteboard.general.string = formatted
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    CopiedHUD.show(String(localized: "已复制代码"))
                }) {
                    HStack(spacing: 4) {
                        Image(systemName: "doc.on.doc")
                            .font(.system(size: 10))
                        Text("复制")
                            .font(.system(size: 11))
                    }
                    .foregroundColor(.secondary)
                }
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(headerBg)
            
            Divider()
            
            // Code text — slice tall code blocks (>36 lines) into 30-line AttributedString chunks
            // so CoreAnimation never allocates monolithic >40MB @3x backing surfaces for huge code blocks.
            // Highlight large uncached blocks off the main thread (aligned with Android ASYNC_HIGHLIGHT_CHAR_THRESHOLD).
            let resolvedCodeScale = codeScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.codeScale) * markdownFontScaleMultiplier)
            let codeFg = sharePreset.flatMap { $0.isDefaultStyle ? nil : $0.fg } ?? .primary
            AsyncHighlightedCodeBodyView(
                code: code,
                language: lang,
                isDark: sharePreset?.isDark ?? (colorScheme == .dark),
                useNord: sharePreset?.id == "nord",
                themeID: sharePreset?.storageKey,
                isStreaming: isStreaming,
                isShareExport: isShareExport,
                codeScale: resolvedCodeScale,
                codeFg: codeFg
            )
            .environment(\.layoutDirection, .leftToRight)
            .fixedSize(horizontal: false, vertical: true)
        }
        .background(cardBg)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(cardBorder, lineWidth: 1)
        )
    }
    
    @ViewBuilder
    func tableView(headers: [String], rows: [[String]], alignments: [TableColumnAlignment] = [], bodyScale: CGFloat? = nil, isStreaming: Bool = false) -> some View {
        let columnCount = max(headers.count, rows.map(\.count).max() ?? 0)
        let bodyScale = bodyScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale) * markdownFontScaleMultiplier)
        let cellFontSize = 13 * bodyScale
        
        if columnCount > 0 {
            MarkdownAutoTable(columnCount: columnCount, hasHeader: !headers.isEmpty, isStreaming: isStreaming) {
                // Header row
                if !headers.isEmpty {
                    ForEach(0..<columnCount, id: \.self) { colIdx in
                        let colAlignment = colIdx < alignments.count ? alignments[colIdx] : .leading
                        MathAwareInlineTextView(text: colIdx < headers.count ? headers[colIdx] : "", size: cellFontSize, weight: .bold, colorScheme: colorScheme, isStreaming: isStreaming && rows.isEmpty)
                            .font(.system(size: cellFontSize, weight: .bold))
                            .foregroundColor(.primary)
                            .multilineTextAlignment(colAlignment.textAlignment)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: colAlignment.swiftUIAlignment)
                            .background(Color(uiColor: .tertiarySystemBackground))
                            .overlay(alignment: .trailing) {
                                if colIdx < columnCount - 1 {
                                    Rectangle().fill(Color.secondary.opacity(0.2)).frame(width: 0.5)
                                }
                            }
                            .overlay(alignment: .bottom) {
                                Rectangle().fill(Color.secondary.opacity(0.3)).frame(height: 0.5)
                            }
                    }
                }
                
                // Data rows
                ForEach(Array(rows.enumerated()), id: \.offset) { rowIdx, row in
                    let isTailRow = isStreaming && rowIdx == rows.count - 1
                    ForEach(0..<columnCount, id: \.self) { colIdx in
                        let colAlignment = colIdx < alignments.count ? alignments[colIdx] : .leading
                        MathAwareInlineTextView(text: colIdx < row.count ? row[colIdx] : "", size: cellFontSize, colorScheme: colorScheme, isStreaming: isTailRow)
                            .font(.system(size: cellFontSize))
                            .foregroundColor(.primary.opacity(0.9))
                            .multilineTextAlignment(colAlignment.textAlignment)
                            .lineSpacing(2.5 * bodyScale)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: colAlignment.swiftUIAlignment)
                            .background(rowIdx % 2 == 0 ? Color.clear : Color(uiColor: .tertiarySystemBackground).opacity(0.3))
                            .overlay(alignment: .trailing) {
                                if colIdx < columnCount - 1 {
                                    Rectangle().fill(Color.secondary.opacity(0.15)).frame(width: 0.5)
                                }
                            }
                            .overlay(alignment: .bottom) {
                                if rowIdx < rows.count - 1 {
                                    Rectangle().fill(Color.secondary.opacity(0.15)).frame(height: 0.5)
                                }
                            }
                    }
                }
            }
            .padding(.vertical, 4)
            .environment(\.inlineSelectionEnabled, false)
        }
    }
    
    private static func parseTaskListItem(_ raw: String) -> (marker: String?, isChecked: Bool, content: String) {
        if raw.hasPrefix("[ ] ") {
            return ("☐", false, String(raw.dropFirst(4)))
        } else if raw.hasPrefix("[x] ") || raw.hasPrefix("[X] ") {
            return ("☑", true, String(raw.dropFirst(4)))
        } else if raw.hasPrefix("[/] ") || raw.hasPrefix("[-] ") {
            return ("◐", false, String(raw.dropFirst(4)))
        }
        return (nil, false, raw)
    }
    
    fileprivate static func splitCodeAttributedByLines(
        _ attributed: AttributedString,
        maxLinesPerChunk: Int,
        minLinesToSplit: Int
    ) -> [AttributedString] {
        let chars = attributed.characters
        var newlineIndices: [AttributedString.Index] = []
        var idx = chars.startIndex
        while idx < chars.endIndex {
            if chars[idx] == "\n" {
                newlineIndices.append(idx)
            }
            idx = chars.index(after: idx)
        }
        guard newlineIndices.count + 1 > minLinesToSplit, maxLinesPerChunk > 0 else {
            return [attributed]
        }
        var chunks: [AttributedString] = []
        chunks.reserveCapacity((newlineIndices.count / maxLinesPerChunk) + 1)
        var chunkStart = chars.startIndex
        var nlIdx = maxLinesPerChunk - 1
        while nlIdx < newlineIndices.count {
            let cutNewline = newlineIndices[nlIdx]
            chunks.append(AttributedString(attributed[chunkStart..<cutNewline]))
            chunkStart = chars.index(after: cutNewline)
            nlIdx += maxLinesPerChunk
        }
        if chunkStart < chars.endIndex {
            chunks.append(AttributedString(attributed[chunkStart..<chars.endIndex]))
        }
        return chunks.isEmpty ? [attributed] : chunks
    }

    static func tryBuildAllPlainBulletListItems(items: [String], indents: [Int], bodyScale: CGFloat) -> [InlineSelectableListItem]? {
        guard !items.isEmpty else { return nil }
        var result: [InlineSelectableListItem] = []
        result.reserveCapacity(items.count)
        for (idx, item) in items.enumerated() {
            let level = idx < indents.count ? max(0, min(indents[idx], 4)) : 0
            let parsed = Self.parseTaskListItem(item)
            let bulletGlyph: String = {
                if let marker = parsed.marker { return marker }
                switch level {
                case 0: return "•"
                case 1: return "◦"
                default: return "▪"
                }
            }()
            let markerFontSize = (parsed.marker != nil ? 14.5 : (level >= 2 ? 11.5 : 14)) * bodyScale
            let cleanBody = MarkdownContentView.replaceHtmlBreaks(in: parsed.content)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            let segments = MarkdownContentView.parsePlanSegments(cleanBody)
            guard segments.count <= 1 && segments.first?.isPlanButton != true else {
                return nil
            }
            result.append(InlineSelectableListItem(
                markerText: bulletGlyph,
                markerFontSize: markerFontSize,
                markerIsMonospaced: false,
                markerIsBold: true,
                markerIsCheckedBlue: parsed.isChecked,
                indentLevel: level,
                bodyText: cleanBody
            ))
        }
        return result
    }

    static func tryBuildAllPlainOrderedListItems(startIndex: Int, items: [String], bodyScale: CGFloat) -> [InlineSelectableListItem]? {
        guard !items.isEmpty else { return nil }
        var result: [InlineSelectableListItem] = []
        result.reserveCapacity(items.count)
        for (idx, item) in items.enumerated() {
            let parsed = Self.parseTaskListItem(item)
            let displayContent = parsed.marker != nil ? "\(parsed.marker!) \(parsed.content)" : item
            let marker = "\(startIndex + idx)."
            let markerFontSize = 13.5 * bodyScale
            let cleanBody = MarkdownContentView.replaceHtmlBreaks(in: displayContent)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            let segments = MarkdownContentView.parsePlanSegments(cleanBody)
            guard segments.count <= 1 && segments.first?.isPlanButton != true else {
                return nil
            }
            result.append(InlineSelectableListItem(
                markerText: marker,
                markerFontSize: markerFontSize,
                markerIsMonospaced: true,
                markerIsBold: false,
                markerIsCheckedBlue: false,
                indentLevel: 0,
                bodyText: cleanBody
            ))
        }
        return result
    }

    private enum CoalescedListRun {
        case merged([InlineSelectableListItem])
        case standalone(index: Int, level: Int, marker: String, markerFontSize: CGFloat, isMonospaced: Bool, isCheckedBlue: Bool, body: String)
    }

    private static func buildCoalescedBulletRuns(items: [String], indents: [Int], bodyScale: CGFloat) -> [CoalescedListRun] {
        var runs: [CoalescedListRun] = []
        var buffer: [InlineSelectableListItem] = []

        func flushBuffer() {
            if !buffer.isEmpty {
                runs.append(.merged(buffer))
                buffer.removeAll(keepingCapacity: true)
            }
        }

        for (idx, item) in items.enumerated() {
            let level = idx < indents.count ? max(0, min(indents[idx], 4)) : 0
            let parsed = Self.parseTaskListItem(item)
            let bulletGlyph: String = {
                if let marker = parsed.marker { return marker }
                switch level {
                case 0: return "•"
                case 1: return "◦"
                default: return "▪"
                }
            }()
            let markerFontSize = (parsed.marker != nil ? 14.5 : (level >= 2 ? 11.5 : 14)) * bodyScale
            let cleanBody = MarkdownContentView.replaceHtmlBreaks(in: parsed.content)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            let segments = MarkdownContentView.parsePlanSegments(cleanBody)
            if segments.count <= 1 && segments.first?.isPlanButton != true {
                buffer.append(InlineSelectableListItem(
                    markerText: bulletGlyph,
                    markerFontSize: markerFontSize,
                    markerIsMonospaced: false,
                    markerIsBold: true,
                    markerIsCheckedBlue: parsed.isChecked,
                    indentLevel: level,
                    bodyText: cleanBody
                ))
            } else {
                flushBuffer()
                runs.append(.standalone(
                    index: idx,
                    level: level,
                    marker: bulletGlyph,
                    markerFontSize: markerFontSize,
                    isMonospaced: false,
                    isCheckedBlue: parsed.isChecked,
                    body: parsed.content
                ))
            }
        }
        flushBuffer()
        return runs
    }

    private static func buildCoalescedOrderedRuns(startIndex: Int, items: [String], bodyScale: CGFloat) -> [CoalescedListRun] {
        var runs: [CoalescedListRun] = []
        var buffer: [InlineSelectableListItem] = []

        func flushBuffer() {
            if !buffer.isEmpty {
                runs.append(.merged(buffer))
                buffer.removeAll(keepingCapacity: true)
            }
        }

        for (idx, item) in items.enumerated() {
            let parsed = Self.parseTaskListItem(item)
            let displayContent = parsed.marker != nil ? "\(parsed.marker!) \(parsed.content)" : item
            let marker = "\(startIndex + idx)."
            let markerFontSize = 13.5 * bodyScale
            let cleanBody = MarkdownContentView.replaceHtmlBreaks(in: displayContent)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            let segments = MarkdownContentView.parsePlanSegments(cleanBody)
            if segments.count <= 1 && segments.first?.isPlanButton != true {
                buffer.append(InlineSelectableListItem(
                    markerText: marker,
                    markerFontSize: markerFontSize,
                    markerIsMonospaced: true,
                    markerIsBold: false,
                    markerIsCheckedBlue: false,
                    indentLevel: 0,
                    bodyText: cleanBody
                ))
            } else {
                flushBuffer()
                runs.append(.standalone(
                    index: idx,
                    level: 0,
                    marker: marker,
                    markerFontSize: markerFontSize,
                    isMonospaced: true,
                    isCheckedBlue: false,
                    body: displayContent
                ))
            }
        }
        flushBuffer()
        return runs
    }

    @ViewBuilder
    func listView(items: [String], indents: [Int] = [], bodyScale: CGFloat? = nil, isStreaming: Bool = false) -> some View {
        let bodyScale = bodyScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale) * markdownFontScaleMultiplier)
        if inlineSelectionEnabled && !isStreaming && !isShareExport && !items.isEmpty {
            let runs = Self.buildCoalescedBulletRuns(items: items, indents: indents, bodyScale: bodyScale)
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(runs.enumerated()), id: \.offset) { _, run in
                    switch run {
                    case .merged(let mergedItems):
                        MathAwareSelectableListView(
                            items: mergedItems,
                            bodyScale: bodyScale,
                            colorScheme: colorScheme
                        )
                    case .standalone(_, let level, let marker, let markerFontSize, _, let isCheckedBlue, let body):
                        HStack(alignment: .top, spacing: 6) {
                            Text(marker)
                                .font(.system(size: markerFontSize, weight: .bold))
                                .foregroundColor(isCheckedBlue ? .blue : .secondary)
                                .padding(.top, level >= 2 ? 3.5 : 2)
                            EquatableMarkdownParagraphView(
                                text: body,
                                size: 15 * bodyScale,
                                colorScheme: colorScheme,
                                isStreaming: false
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        .padding(.leading, CGFloat(level) * 14 * bodyScale)
                    }
                }
            }
        } else {
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(items.enumerated()), id: \.offset) { idx, item in
                    let level = idx < indents.count ? max(0, min(indents[idx], 4)) : 0
                    let parsed = Self.parseTaskListItem(item)
                    let bulletGlyph: String = {
                        if let marker = parsed.marker { return marker }
                        switch level {
                        case 0: return "•"
                        case 1: return "◦"
                        default: return "▪"
                        }
                    }()
                    HStack(alignment: .top, spacing: 6) {
                        Text(bulletGlyph)
                            .font(.system(size: (parsed.marker != nil ? 14.5 : (level >= 2 ? 11.5 : 14)) * bodyScale, weight: .bold))
                            .foregroundColor(parsed.isChecked ? .blue : .secondary)
                            .padding(.top, level >= 2 && parsed.marker == nil ? 3.5 : 2)
                        EquatableMarkdownParagraphView(
                            text: parsed.content,
                            size: 15 * bodyScale,
                            colorScheme: colorScheme,
                            isStreaming: isStreaming && idx == items.count - 1
                        )
                        .equatable()
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .padding(.leading, CGFloat(level) * 14 * bodyScale)
                }
            }
        }
    }
    
    @ViewBuilder
    func orderedListView(startIndex: Int, items: [String], bodyScale: CGFloat? = nil, isStreaming: Bool = false) -> some View {
        let bodyScale = bodyScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale) * markdownFontScaleMultiplier)
        if inlineSelectionEnabled && !isStreaming && !isShareExport && !items.isEmpty {
            let runs = Self.buildCoalescedOrderedRuns(startIndex: startIndex, items: items, bodyScale: bodyScale)
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(runs.enumerated()), id: \.offset) { _, run in
                    switch run {
                    case .merged(let mergedItems):
                        MathAwareSelectableListView(
                            items: mergedItems,
                            bodyScale: bodyScale,
                            colorScheme: colorScheme
                        )
                    case .standalone(_, _, let marker, let markerFontSize, _, _, let body):
                        HStack(alignment: .top, spacing: 6) {
                            Text(marker)
                                .font(.system(size: markerFontSize, weight: .semibold, design: .monospaced))
                                .foregroundColor(.secondary)
                                .padding(.top, 2)
                            EquatableMarkdownParagraphView(
                                text: body,
                                size: 15 * bodyScale,
                                colorScheme: colorScheme,
                                isStreaming: false
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
            }
        } else {
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(items.enumerated()), id: \.offset) { idx, item in
                    let parsed = Self.parseTaskListItem(item)
                    let displayContent = parsed.marker != nil ? "\(parsed.marker!) \(parsed.content)" : item
                    HStack(alignment: .top, spacing: 6) {
                        Text("\(startIndex + idx).")
                            .font(.system(size: 13.5 * bodyScale, weight: .semibold, design: .monospaced))
                            .foregroundColor(.secondary)
                            .padding(.top, 2)
                        EquatableMarkdownParagraphView(
                            text: displayContent,
                            size: 15 * bodyScale,
                            colorScheme: colorScheme,
                            isStreaming: isStreaming && idx == items.count - 1
                        )
                        .equatable()
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            }
        }
    }
    
    @ViewBuilder
    func alertView(type: MarkdownAlertType, content: String, scopeId: String = "alert", isStreaming: Bool = false) -> some View {
        let childScope = markdownDetailsScopePath.isEmpty ? scopeId : "\(markdownDetailsScopePath)/\(scopeId)"
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: type.systemImage)
                    .font(.system(size: 13, weight: .semibold))
                Text(type.title)
                    .font(.system(size: 12.5, weight: .bold))
            }
            .foregroundColor(type.accentColor)
            
            if !content.isEmpty {
                MarkdownContentView(content: content, isStreaming: isStreaming, onImageTap: onImageTap)
                    .environment(\.markdownAvailableWidth, markdownAvailableWidth.map { max($0 - 22, 160) })
                    .environment(\.markdownAllowLazyBlockStack, false)
                    .environment(\.markdownDetailsOwnerID, effectiveDetailsOwnerID)
                    .environment(\.markdownDetailsScopePath, childScope)
                    .environment(\.markdownDetailsNestingDepth, markdownDetailsNestingDepth)
            }
        }
        .padding(.leading, 12)
        .padding(.trailing, 10)
        .padding(.vertical, 9)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(type.accentColor.opacity(0.08))
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(type.accentColor)
                .frame(width: 3.5)
        }
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }
    
    @ViewBuilder
    func blockquoteView(content: String, scopeId: String = "blockquote", isStreaming: Bool = false) -> some View {
        let childScope = markdownDetailsScopePath.isEmpty ? scopeId : "\(markdownDetailsScopePath)/\(scopeId)"
        VStack(alignment: .leading, spacing: 0) {
            if !content.isEmpty {
                MarkdownContentView(content: content, isStreaming: isStreaming, onImageTap: onImageTap)
                    .environment(\.markdownAvailableWidth, markdownAvailableWidth.map { max($0 - 22, 160) })
                    .environment(\.markdownAllowLazyBlockStack, false)
                    .environment(\.markdownDetailsOwnerID, effectiveDetailsOwnerID)
                    .environment(\.markdownDetailsScopePath, childScope)
                    .environment(\.markdownDetailsNestingDepth, markdownDetailsNestingDepth)
            }
        }
        .padding(.leading, 12)
        .padding(.trailing, 10)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.secondary.opacity(0.06))
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(Color.secondary.opacity(0.4))
                .frame(width: 3.5)
        }
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    @ViewBuilder
    func detailsView(
        blockId: String,
        summary: String,
        content: String,
        defaultOpen: Bool,
        bodyScale: CGFloat? = nil,
        isStreaming: Bool = false
    ) -> some View {
        let resolvedScale = bodyScale ?? ((isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale) * markdownFontScaleMultiplier)
        let ownerId = effectiveDetailsOwnerID
        let childScope = markdownDetailsScopePath.isEmpty ? blockId : "\(markdownDetailsScopePath)/\(blockId)"
        let stateKey = "\(ownerId)|\(childScope)"
        MarkdownDetailsBlockView(
            stateKey: stateKey,
            childOwnerID: ownerId,
            childScopePath: childScope,
            nestingDepth: markdownDetailsNestingDepth,
            summary: summary,
            content: content,
            defaultOpen: defaultOpen,
            bodyScale: resolvedScale,
            isStreaming: isStreaming,
            onImageTap: onImageTap
        )
    }
}

/// Bounded in-memory persistence for `<details>` disclosure state so user toggles survive
/// long-chat lazy scrolling, row recycling, and streaming-to-completed transitions.
@MainActor
final class MarkdownDetailsStateStore {
    static let shared = MarkdownDetailsStateStore()

    private struct Entry {
        var expanded: Bool
        var generation: UInt64
    }

    private let maxEntries = 512
    private var generationCounter: UInt64 = 0
    private var entries: [String: Entry] = [:]
    private var memoryWarningObserver: NSObjectProtocol?

    private init() {
        memoryWarningObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.clearAll()
            }
        }
    }

    func state(for key: String) -> Bool? {
        guard var entry = entries[key] else { return nil }
        generationCounter &+= 1
        entry.generation = generationCounter
        entries[key] = entry
        return entry.expanded
    }

    func setState(_ expanded: Bool, for key: String) {
        if entries[key] == nil && entries.count >= maxEntries,
           let oldestKey = entries.min(by: { $0.value.generation < $1.value.generation })?.key {
            entries.removeValue(forKey: oldestKey)
        }
        generationCounter &+= 1
        entries[key] = Entry(expanded: expanded, generation: generationCounter)
    }

    func clearAll() {
        entries.removeAll(keepingCapacity: false)
    }
}

private struct MarkdownDetailsBlockView: View {
    private static let maxNestingDepth = 8

    let stateKey: String
    let childOwnerID: String
    let childScopePath: String
    let nestingDepth: Int
    let summary: String
    let content: String
    let defaultOpen: Bool
    let bodyScale: CGFloat
    let isStreaming: Bool
    let onImageTap: ((URL) -> Void)?

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.markdownAvailableWidth) private var markdownAvailableWidth
    @State private var isExpanded: Bool

    init(
        stateKey: String,
        childOwnerID: String,
        childScopePath: String,
        nestingDepth: Int,
        summary: String,
        content: String,
        defaultOpen: Bool,
        bodyScale: CGFloat,
        isStreaming: Bool,
        onImageTap: ((URL) -> Void)?
    ) {
        self.stateKey = stateKey
        self.childOwnerID = childOwnerID
        self.childScopePath = childScopePath
        self.nestingDepth = nestingDepth
        self.summary = summary
        self.content = content
        self.defaultOpen = defaultOpen
        self.bodyScale = bodyScale
        self.isStreaming = isStreaming
        self.onImageTap = onImageTap
        let initial = MarkdownDetailsStateStore.shared.state(for: stateKey) ?? defaultOpen
        self._isExpanded = State(initialValue: initial)
    }

    private var effectiveExpanded: Bool {
        if isShareExport {
            return MarkdownDetailsStateStore.shared.state(for: stateKey) ?? defaultOpen
        }
        return isExpanded
    }

    private var displaySummary: String {
        summary.isEmpty ? String(localized: "详情") : summary
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button(action: {
                guard !isShareExport else { return }
                let next = !isExpanded
                MarkdownDetailsStateStore.shared.setState(next, for: stateKey)
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.spring(response: 0.26, dampingFraction: 1.0)) {
                    isExpanded = next
                }
            }) {
                HStack(alignment: .top, spacing: 8) {
                    AccordionChevronImage(isExpanded: effectiveExpanded, size: 10, weight: .semibold)
                        .foregroundColor(.secondary)
                        .padding(.top, 4.5 * bodyScale)
                        .animation(.snappy(duration: 0.22, extraBounce: 0), value: effectiveExpanded)

                    MathAwareInlineTextView(
                        text: displaySummary,
                        size: 14.5 * bodyScale,
                        weight: .semibold,
                        colorScheme: colorScheme,
                        isStreaming: isStreaming,
                        enableInlineCopyLinks: false
                    )
                    .font(.system(size: 14.5 * bodyScale, weight: .semibold))
                    .foregroundColor(.primary)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .allowsHitTesting(false)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .zIndex(2)

            if !content.isEmpty {
                if isShareExport {
                    if effectiveExpanded {
                        detailsBodyContent
                    }
                } else {
                    AccordionRevealContainer(isExpanded: effectiveExpanded, topSpacing: 0) {
                        detailsBodyContent
                    }
                    .zIndex(1)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .background(Color.secondary.opacity(0.06))
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Color.secondary.opacity(0.18), lineWidth: 0.8)
        )
        .onChange(of: stateKey) { _, newKey in
            isExpanded = MarkdownDetailsStateStore.shared.state(for: newKey) ?? defaultOpen
        }
        .onChange(of: defaultOpen) { _, newDefault in
            if MarkdownDetailsStateStore.shared.state(for: stateKey) == nil {
                isExpanded = newDefault
            }
        }
    }

    @ViewBuilder
    private var detailsBodyContent: some View {
        VStack(alignment: .leading, spacing: 0) {
            Divider()
                .background(Color.secondary.opacity(0.14))
                .padding(.horizontal, 12)

            Group {
                if nestingDepth < Self.maxNestingDepth {
                    MarkdownContentView(content: content, isStreaming: isStreaming, onImageTap: onImageTap)
                        .environment(\.markdownAvailableWidth, markdownAvailableWidth.map { max($0 - 24, 140) })
                        .environment(\.markdownAllowLazyBlockStack, false)
                        .environment(\.markdownDetailsOwnerID, childOwnerID)
                        .environment(\.markdownDetailsScopePath, childScopePath)
                        .environment(\.markdownDetailsNestingDepth, nestingDepth + 1)
                } else {
                    Text(content)
                        .font(.system(size: 14 * bodyScale))
                        .foregroundColor(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 12)
            .padding(.top, 9)
            .padding(.bottom, 10)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

/// 流式表格列宽单调锁：在表格逐行流式增长时记录各列已达到的最小稳定宽度，
/// 防止新增一行超宽数据触发全表列宽回缩，导致上方已吐出的表头与旧行反复重新换行跳动。
private final class StreamingTableWidthLock {
    var lockedWidths: [CGFloat] = []

    func apply(computed: [CGFloat], isStreaming: Bool) -> [CGFloat] {
        guard isStreaming else {
            lockedWidths.removeAll(keepingCapacity: true)
            return computed
        }
        if lockedWidths.count != computed.count {
            lockedWidths = computed
            return computed
        }
        var merged = computed
        for i in 0..<computed.count {
            if lockedWidths[i] > merged[i] {
                merged[i] = lockedWidths[i]
            } else {
                lockedWidths[i] = merged[i]
            }
        }
        return merged
    }
}

/// 表格：按内容自适应列宽并支持横向滚动，不强行压缩列宽。
/// 短列保持单行完整显示；长文本列按舒适阅读宽度自动换行，总宽超出容器时交由外层横向滚动。
/// 通过 `markdownAvailableWidth` 环境值在首帧同步提供准确宽度，避免 LazyVStack 懒加载挂载后二次排版引发高度跳变。
struct MarkdownAutoTable<Content: View>: View {
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.markdownAvailableWidth) private var envAvailableWidth
    let columnCount: Int
    let hasHeader: Bool
    var isStreaming: Bool = false
    @ViewBuilder let content: () -> Content
    @State private var measuredWidth: CGFloat = 0
    @State private var widthLock = StreamingTableWidthLock()

    private var effectiveWidth: CGFloat {
        measuredWidth > 0 ? measuredWidth : (envAvailableWidth ?? 0)
    }

    var body: some View {
        ExportAwareHorizontalScroll {
            AutoTableLayout(
                columnCount: columnCount,
                hasHeader: hasHeader,
                availableWidth: effectiveWidth,
                isShareExport: isShareExport,
                isStreaming: isStreaming,
                widthLock: widthLock
            ) {
                content()
            }
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Color.secondary.opacity(0.25), lineWidth: 1)
            )
        }
        .fixedSize(horizontal: false, vertical: true)
        .onGeometryChange(for: CGFloat.self) { proxy in
            proxy.size.width.rounded()
        } action: { newWidth in
            guard newWidth > 0 else { return }
            let current = measuredWidth > 0 ? measuredWidth : (envAvailableWidth ?? 0)
            let hasEnvWidth = (envAvailableWidth ?? 0) > 0
            let threshold: CGFloat = isStreaming ? 8.0 : (hasEnvWidth ? 4.0 : 1.5)
            if abs(current - newWidth) > threshold {
                DispatchQueue.main.async {
                    let liveCurrent = measuredWidth > 0 ? measuredWidth : (envAvailableWidth ?? 0)
                    if abs(liveCurrent - newWidth) > threshold {
                        measuredWidth = newWidth
                    }
                }
            }
        }
    }
}

private struct AutoTableLayout: Layout {
    let columnCount: Int
    let hasHeader: Bool
    let availableWidth: CGFloat
    let isShareExport: Bool
    let isStreaming: Bool
    let widthLock: StreamingTableWidthLock

    private func defaultCap(for column: Int, limit: CGFloat) -> CGFloat {
        switch columnCount {
        case 1:
            return max(limit, 260)
        case 2:
            return column == 0 ? 180 : 320
        default:
            return 260
        }
    }

    private func columnWidths(_ subviews: Subviews, limit: CGFloat) -> [CGFloat] {
        var maxW = [CGFloat](repeating: 44, count: columnCount)
        var headerW = [CGFloat](repeating: 0, count: columnCount)

        let totalRows = (subviews.count + columnCount - 1) / columnCount
        let shouldSampleRows = !isShareExport && totalRows > 24
        if shouldSampleRows {
            // Sample header + first 16 data rows + last 8 rows to avoid O(totalCells) unbounded
            // single-line intrinsic scans on massive 80+ row tables during first-frame layout.
            let headRowLimit = min(totalRows, hasHeader ? 17 : 16)
            let tailRowStart = max(headRowLimit, totalRows - 8)
            for r in 0..<headRowLimit {
                for c in 0..<columnCount {
                    let i = r * columnCount + c
                    guard i < subviews.count else { break }
                    let singleW = ceil(subviews[i].sizeThatFits(.unspecified).width)
                    maxW[c] = max(maxW[c], singleW)
                    if hasHeader && i < columnCount {
                        headerW[c] = singleW
                    }
                }
            }
            for r in tailRowStart..<totalRows {
                for c in 0..<columnCount {
                    let i = r * columnCount + c
                    guard i < subviews.count else { break }
                    let singleW = ceil(subviews[i].sizeThatFits(.unspecified).width)
                    maxW[c] = max(maxW[c], singleW)
                }
            }
        } else {
            for (i, v) in subviews.enumerated() {
                let c = i % columnCount
                let singleW = ceil(v.sizeThatFits(.unspecified).width)
                maxW[c] = max(maxW[c], singleW)
                if hasHeader && i < columnCount {
                    headerW[c] = singleW
                }
            }
        }

        let sumMax = maxW.reduce(0, +)
        if limit > 0 && sumMax <= limit {
            return widthLock.apply(computed: maxW, isStreaming: isStreaming)
        }

        var widths = (0..<columnCount).map { c -> CGFloat in
            let cap = max(defaultCap(for: c, limit: limit), min(headerW[c], 280))
            return min(maxW[c], cap)
        }

        let sumWidths = widths.reduce(0, +)
        if limit > 0 && sumWidths < limit {
            let extraNeeded = (0..<columnCount).reduce(CGFloat(0)) { $0 + (maxW[$1] - widths[$1]) }
            if extraNeeded > 0 {
                let grow = min(1.0, (limit - sumWidths) / extraNeeded)
                for c in 0..<columnCount where maxW[c] > widths[c] {
                    widths[c] = floor(widths[c] + (maxW[c] - widths[c]) * grow)
                }
            }
        } else if isShareExport && limit > 0 && sumWidths > limit {
            let floors = (0..<columnCount).map { c in
                min(maxW[c], max(min(headerW[c], 120), 64))
            }
            let sumFloors = floors.reduce(0, +)
            if sumFloors >= limit {
                return floors
            }
            let t = (limit - sumFloors) / (sumWidths - sumFloors)
            widths = (0..<columnCount).map { c in
                floor(floors[c] + (widths[c] - floors[c]) * t)
            }
        }

        return widthLock.apply(computed: widths, isStreaming: isStreaming)
    }

    private func containerLimit(for proposal: ProposedViewSize) -> CGFloat {
        if isShareExport, let w = proposal.width, w.isFinite, w > 0 {
            return w
        }
        if availableWidth > 0 {
            return availableWidth
        }
        if let w = proposal.width, w.isFinite, w > 0 {
            return w
        }
        return 320
    }

    private func rowHeights(_ subviews: Subviews, widths: [CGFloat]) -> [CGFloat] {
        let rows = (subviews.count + columnCount - 1) / columnCount
        return (0..<rows).map { r in
            (0..<columnCount).compactMap { c -> CGFloat? in
                let i = r * columnCount + c
                guard i < subviews.count else { return nil }
                return ceil(subviews[i].sizeThatFits(ProposedViewSize(width: widths[c], height: nil)).height)
            }.max() ?? 0
        }
    }

    struct Cache {
        var limit: CGFloat = -1
        var widths: [CGFloat] = []
        var heights: [CGFloat] = []
        var totalSize: CGSize = .zero
    }

    func makeCache(subviews: Subviews) -> Cache {
        Cache()
    }

    func updateCache(_ cache: inout Cache, subviews: Subviews) {
        cache.limit = -1
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) -> CGSize {
        guard columnCount > 0, !subviews.isEmpty else { return .zero }
        let limit = containerLimit(for: proposal)
        if abs(cache.limit - limit) < 0.5 && cache.widths.count == columnCount && !cache.heights.isEmpty {
            return cache.totalSize
        }
        let widths = columnWidths(subviews, limit: limit)
        let heights = rowHeights(subviews, widths: widths)
        let totalSize = CGSize(width: widths.reduce(0, +), height: heights.reduce(0, +))
        cache.limit = limit
        cache.widths = widths
        cache.heights = heights
        cache.totalSize = totalSize
        return totalSize
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) {
        guard columnCount > 0, !subviews.isEmpty else { return }
        let limit = containerLimit(for: proposal)
        let widths: [CGFloat]
        let heights: [CGFloat]
        if abs(cache.limit - limit) < 0.5 && cache.widths.count == columnCount && !cache.heights.isEmpty {
            widths = cache.widths
            heights = cache.heights
        } else {
            widths = columnWidths(subviews, limit: limit)
            heights = rowHeights(subviews, widths: widths)
            cache.limit = limit
            cache.widths = widths
            cache.heights = heights
            cache.totalSize = CGSize(width: widths.reduce(0, +), height: heights.reduce(0, +))
        }
        var y = bounds.minY
        for (r, h) in heights.enumerated() {
            var x = bounds.minX
            for c in 0..<columnCount {
                let i = r * columnCount + c
                if i < subviews.count {
                    subviews[i].place(at: CGPoint(x: x, y: y), anchor: .topLeading,
                                      proposal: ProposedViewSize(width: widths[c], height: h))
                }
                x += widths[c]
            }
            y += h
        }
    }
}

private struct AsyncHighlightedCodeBodyView: View {
    let code: String
    let language: String
    let isDark: Bool
    let useNord: Bool
    let themeID: String?
    let isStreaming: Bool
    let isShareExport: Bool
    let codeScale: CGFloat
    let codeFg: Color

    @State private var asyncHighlighted: AttributedString? = nil
    @State private var asyncHighlightKey: String = ""

    private var highlightIdentity: String {
        "\(language)|\(isDark ? 1 : 0)|\(useNord ? 1 : 0)|\(themeID ?? "")|\(code.utf16.count)|\(code.hashValue)"
    }

    private var synchronousOrCachedAttributed: AttributedString? {
        if let cached = CodeSyntaxHighlighter.cachedHighlight(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID,
            isStreaming: isStreaming
        ) {
            return cached
        }
        if isShareExport || isStreaming || code.utf16.count < CodeSyntaxHighlighter.asyncHighlightUTF16Threshold {
            return CodeSyntaxHighlighter.highlight(
                code: code,
                language: language,
                isDark: isDark,
                useNord: useNord,
                themeID: themeID,
                isStreaming: isStreaming
            )
        }
        return nil
    }

    var body: some View {
        let syncAttr = synchronousOrCachedAttributed
        let key = highlightIdentity
        let displayed: AttributedString = syncAttr
            ?? (asyncHighlightKey == key ? asyncHighlighted : nil)
            ?? AttributedString(code)
        let chunks: [AttributedString] = isShareExport
            ? [displayed]
            : MarkdownContentView.splitCodeAttributedByLines(displayed, maxLinesPerChunk: 30, minLinesToSplit: 36)

        ExportAwareHorizontalScroll {
            if chunks.count <= 1 {
                Text(displayed)
                    .font(.system(size: 12.5 * codeScale, design: .monospaced))
                    .foregroundColor(codeFg)
                    .padding(10)
            } else {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(Array(chunks.enumerated()), id: \.offset) { _, chunk in
                        Text(chunk)
                            .font(.system(size: 12.5 * codeScale, design: .monospaced))
                            .foregroundColor(codeFg)
                    }
                }
                .padding(10)
            }
        }
        .task(id: syncAttr == nil ? key : "") {
            guard syncAttr == nil else { return }
            let src = code
            let lang = language
            let dark = isDark
            let nord = useNord
            let tid = themeID
            let result = await Task.detached(priority: .userInitiated) {
                CodeSyntaxHighlighter.highlight(
                    code: src,
                    language: lang,
                    isDark: dark,
                    useNord: nord,
                    themeID: tid,
                    isStreaming: false
                )
            }.value
            guard !Task.isCancelled else { return }
            asyncHighlightKey = key
            asyncHighlighted = result
        }
    }
}
