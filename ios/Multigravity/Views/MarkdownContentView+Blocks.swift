import CoreText
import SwiftUI
import UIKit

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
        let isLargeTable = MarkdownMemoryPolicy.shouldUseLargeTableFastPath(rowCount: rows.count, isShareExport: isShareExport)
        let useTiledGrid = MarkdownMemoryPolicy.shouldUseTiledTableGridBackdrop(isShareExport: isShareExport)
        let allowPillRenderer = !isLargeTable || isShareExport
        
        if columnCount > 0 {
            MarkdownAutoTable(columnCount: columnCount, hasHeader: !headers.isEmpty, isStreaming: isStreaming) {
                // Header row
                if !headers.isEmpty {
                    ForEach(0..<columnCount, id: \.self) { colIdx in
                        let colAlignment = colIdx < alignments.count ? alignments[colIdx] : .leading
                        let headerCell = MarkdownTableCellText(
                            text: colIdx < headers.count ? headers[colIdx] : "",
                            size: cellFontSize,
                            weight: .bold,
                            colorScheme: colorScheme,
                            isStreaming: isStreaming && rows.isEmpty,
                            isShareExport: isShareExport,
                            allowInlineCodePillRenderer: allowPillRenderer
                        )
                            .font(.system(size: cellFontSize, weight: .bold))
                            .foregroundColor(.primary)
                            .multilineTextAlignment(colAlignment.textAlignment)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: colAlignment.swiftUIAlignment)
                        if useTiledGrid {
                            headerCell
                        } else {
                            headerCell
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
                }
                
                // Data rows
                ForEach(Array(rows.enumerated()), id: \.offset) { rowIdx, row in
                    let isTailRow = isStreaming && rowIdx == rows.count - 1
                    ForEach(0..<columnCount, id: \.self) { colIdx in
                        let colAlignment = colIdx < alignments.count ? alignments[colIdx] : .leading
                        let dataCell = MarkdownTableCellText(
                            text: colIdx < row.count ? row[colIdx] : "",
                            size: cellFontSize,
                            weight: .regular,
                            colorScheme: colorScheme,
                            isStreaming: isTailRow,
                            isShareExport: isShareExport,
                            allowInlineCodePillRenderer: allowPillRenderer
                        )
                            .font(.system(size: cellFontSize))
                            .foregroundColor(.primary.opacity(0.9))
                            .multilineTextAlignment(colAlignment.textAlignment)
                            .lineSpacing(2.5 * bodyScale)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: colAlignment.swiftUIAlignment)
                        if useTiledGrid {
                            dataCell
                        } else {
                            dataCell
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

/// Stateless fast-path table cell renderer: skips `MathAwareInlineTextView`'s per-cell `@State`
/// and 6 `@Environment` subscriptions whenever a cell has no math delimiters, and avoids mounting
/// hundreds of custom `InlineCodePillTextRenderer` drawing layers inside massive tables (>24 rows).
private struct MarkdownTableCellText: View {
    let text: String
    let size: CGFloat
    let weight: Font.Weight
    let colorScheme: ColorScheme
    let isStreaming: Bool
    let isShareExport: Bool
    let allowInlineCodePillRenderer: Bool

    private var mayContainInlineCode: Bool {
        text.contains("`")
            || text.localizedCaseInsensitiveContains("<code")
            || text.localizedCaseInsensitiveContains("<kbd")
    }

    var body: some View {
        if MarkdownMemoryPolicy.mayContainComplexMath(text) {
            MathAwareInlineTextView(
                text: text,
                size: size,
                weight: weight,
                colorScheme: colorScheme,
                isStreaming: isStreaming
            )
        } else {
            let rich = MarkdownContentView.renderRichText(
                text,
                size: size,
                weight: weight,
                colorScheme: colorScheme,
                isStreaming: isStreaming,
                enableInlineCopyLinks: !isShareExport
            )
            if allowInlineCodePillRenderer && mayContainInlineCode {
                if #available(iOS 18.0, *) {
                    rich.textRenderer(InlineCodePillTextRenderer(isDark: colorScheme == .dark))
                } else {
                    rich
                }
            } else {
                rich
            }
        }
    }
}

private struct AutoTableGridSnapshot: Equatable, Sendable {
    struct RGBA: Equatable, Sendable {
        let r: CGFloat
        let g: CGFloat
        let b: CGFloat
        let a: CGFloat
    }

    var widths: [CGFloat] = []
    var heights: [CGFloat] = []
    var hasHeader: Bool = false
    var isRTL: Bool = false
    var headerFill: RGBA = RGBA(r: 0.17, g: 0.17, b: 0.18, a: 1)
    var zebraFill: RGBA = RGBA(r: 0.17, g: 0.17, b: 0.18, a: 0.3)
    var headerBottomStroke: RGBA = RGBA(r: 0.56, g: 0.56, b: 0.58, a: 0.3)
    var headerColStroke: RGBA = RGBA(r: 0.56, g: 0.56, b: 0.58, a: 0.2)
    var dataStroke: RGBA = RGBA(r: 0.56, g: 0.56, b: 0.58, a: 0.15)
}

private final class AutoTableGridModel: @unchecked Sendable {
    private let lock = NSLock()
    private var snapshot = AutoTableGridSnapshot()
    private weak var attachedLayer: AutoTableTiledLayer?

    func readSnapshot() -> AutoTableGridSnapshot {
        lock.lock()
        let copy = snapshot
        lock.unlock()
        return copy
    }

    func attach(layer: AutoTableTiledLayer) {
        lock.lock()
        attachedLayer = layer
        lock.unlock()
        requestDisplay(layer)
    }

    func detach(layer: AutoTableTiledLayer) {
        lock.lock()
        if attachedLayer === layer {
            attachedLayer = nil
        }
        lock.unlock()
    }

    func updateTheme(isDark: Bool, isRTL: Bool) {
        let traits = UITraitCollection(userInterfaceStyle: isDark ? .dark : .light)
        let tertiary = Self.rgba(UIColor.tertiarySystemBackground.resolvedColor(with: traits))
        let secondary = Self.rgba(UIColor.secondaryLabel.resolvedColor(with: traits))
        let headerFill = tertiary
        let zebraFill = AutoTableGridSnapshot.RGBA(r: tertiary.r, g: tertiary.g, b: tertiary.b, a: tertiary.a * 0.3)
        let headerBottom = AutoTableGridSnapshot.RGBA(r: secondary.r, g: secondary.g, b: secondary.b, a: secondary.a * 0.3)
        let headerCol = AutoTableGridSnapshot.RGBA(r: secondary.r, g: secondary.g, b: secondary.b, a: secondary.a * 0.2)
        let dataStroke = AutoTableGridSnapshot.RGBA(r: secondary.r, g: secondary.g, b: secondary.b, a: secondary.a * 0.15)

        lock.lock()
        let changed = snapshot.isRTL != isRTL
            || snapshot.headerFill != headerFill
            || snapshot.zebraFill != zebraFill
            || snapshot.headerBottomStroke != headerBottom
            || snapshot.headerColStroke != headerCol
            || snapshot.dataStroke != dataStroke
        if changed {
            snapshot.isRTL = isRTL
            snapshot.headerFill = headerFill
            snapshot.zebraFill = zebraFill
            snapshot.headerBottomStroke = headerBottom
            snapshot.headerColStroke = headerCol
            snapshot.dataStroke = dataStroke
        }
        let target = changed ? attachedLayer : nil
        lock.unlock()
        if let target {
            requestDisplay(target)
        }
    }

    func updateLayout(widths: [CGFloat], heights: [CGFloat], hasHeader: Bool) {
        lock.lock()
        let changed = snapshot.widths != widths || snapshot.heights != heights || snapshot.hasHeader != hasHeader
        if changed {
            snapshot.widths = widths
            snapshot.heights = heights
            snapshot.hasHeader = hasHeader
        }
        let target = changed ? attachedLayer : nil
        lock.unlock()
        if let target {
            requestDisplay(target)
        }
    }

    private func requestDisplay(_ layer: AutoTableTiledLayer) {
        if Thread.isMainThread {
            layer.setNeedsDisplay()
        } else {
            DispatchQueue.main.async {
                layer.setNeedsDisplay()
            }
        }
    }

    private static func rgba(_ color: UIColor) -> AutoTableGridSnapshot.RGBA {
        var r: CGFloat = 0
        var g: CGFloat = 0
        var b: CGFloat = 0
        var a: CGFloat = 0
        if color.getRed(&r, green: &g, blue: &b, alpha: &a) {
            return AutoTableGridSnapshot.RGBA(r: r, g: g, b: b, a: a)
        }
        var w: CGFloat = 0
        if color.getWhite(&w, alpha: &a) {
            return AutoTableGridSnapshot.RGBA(r: w, g: w, b: w, a: a)
        }
        return AutoTableGridSnapshot.RGBA(r: 0.5, g: 0.5, b: 0.5, a: 1)
    }
}

private final class AutoTableTiledLayer: CATiledLayer {
    private let modelLock = NSLock()
    private weak var _gridModel: AutoTableGridModel?

    func setGridModel(_ model: AutoTableGridModel?) {
        modelLock.lock()
        _gridModel = model
        modelLock.unlock()
    }

    func currentGridModel() -> AutoTableGridModel? {
        modelLock.lock()
        let copy = _gridModel
        modelLock.unlock()
        return copy
    }

    override class func fadeDuration() -> CFTimeInterval { 0 }

    override func draw(in ctx: CGContext) {
        guard let snap = currentGridModel()?.readSnapshot(),
              !snap.widths.isEmpty,
              !snap.heights.isEmpty else {
            return
        }
        let clip = ctx.boundingBoxOfClipPath
        let totalW = snap.widths.reduce(0, +)
        let totalH = snap.heights.reduce(0, +)
        guard totalW > 0, totalH > 0 else { return }

        // 1. Header & odd data row zebra fills (only rows intersecting this tile's clip rect)
        var y: CGFloat = 0
        for (rowIdx, h) in snap.heights.enumerated() {
            let rowMaxY = y + h
            if rowMaxY >= clip.minY && y <= clip.maxY {
                if snap.hasHeader && rowIdx == 0 {
                    let c = snap.headerFill
                    ctx.setFillColor(red: c.r, green: c.g, blue: c.b, alpha: c.a)
                    ctx.fill(CGRect(x: 0, y: y, width: totalW, height: h))
                } else {
                    let dataRowIdx = snap.hasHeader ? (rowIdx - 1) : rowIdx
                    if dataRowIdx % 2 == 1 {
                        let c = snap.zebraFill
                        ctx.setFillColor(red: c.r, green: c.g, blue: c.b, alpha: c.a)
                        ctx.fill(CGRect(x: 0, y: y, width: totalW, height: h))
                    }
                }
            }
            y = rowMaxY
            if y > clip.maxY { break }
        }

        // 2. Horizontal dividers
        let headerHeight: CGFloat = (snap.hasHeader && !snap.heights.isEmpty) ? snap.heights[0] : 0
        if snap.hasHeader && headerHeight > 0 && headerHeight >= clip.minY - 1 && headerHeight <= clip.maxY + 1 {
            let c = snap.headerBottomStroke
            ctx.setFillColor(red: c.r, green: c.g, blue: c.b, alpha: c.a)
            ctx.fill(CGRect(x: 0, y: headerHeight - 0.5, width: totalW, height: 0.5))
        }

        let dStroke = snap.dataStroke
        ctx.setFillColor(red: dStroke.r, green: dStroke.g, blue: dStroke.b, alpha: dStroke.a)
        y = 0
        for (rowIdx, h) in snap.heights.enumerated() {
            y += h
            if snap.hasHeader && rowIdx == 0 { continue }
            if rowIdx == snap.heights.count - 1 { break }
            if y >= clip.minY - 1 && y <= clip.maxY + 1 {
                ctx.fill(CGRect(x: 0, y: y - 0.5, width: totalW, height: 0.5))
            }
            if y > clip.maxY + 1 { break }
        }

        // 3. Vertical column dividers (mirrored automatically for RTL)
        if snap.widths.count > 1 {
            var xAcc: CGFloat = 0
            for cIdx in 0..<(snap.widths.count - 1) {
                xAcc += snap.widths[cIdx]
                let x = snap.isRTL ? (totalW - xAcc) : xAcc
                if x < clip.minX - 1 || x > clip.maxX + 1 { continue }
                if snap.hasHeader && headerHeight > 0 && clip.minY < headerHeight {
                    let hc = snap.headerColStroke
                    ctx.setFillColor(red: hc.r, green: hc.g, blue: hc.b, alpha: hc.a)
                    ctx.fill(CGRect(x: x - 0.5, y: 0, width: 0.5, height: headerHeight))
                }
                if totalH > headerHeight && clip.maxY > headerHeight {
                    ctx.setFillColor(red: dStroke.r, green: dStroke.g, blue: dStroke.b, alpha: dStroke.a)
                    ctx.fill(CGRect(x: x - 0.5, y: headerHeight, width: 0.5, height: totalH - headerHeight))
                }
            }
        }
    }
}

private final class AutoTableGridUIView: UIView {
    override class var layerClass: AnyClass { AutoTableTiledLayer.self }

    var tiledLayer: AutoTableTiledLayer { layer as! AutoTableTiledLayer }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isOpaque = false
        backgroundColor = .clear
        isUserInteractionEnabled = false
        tiledLayer.levelsOfDetail = 1
        tiledLayer.levelsOfDetailBias = 0
        tiledLayer.tileSize = CGSize(width: 512, height: 512)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        let scale = window?.screen.scale ?? traitCollection.displayScale
        if scale > 0, tiledLayer.contentsScale != scale {
            tiledLayer.contentsScale = scale
            tiledLayer.setNeedsDisplay()
        }
    }
}

private struct AutoTableGridBackdrop: UIViewRepresentable {
    let model: AutoTableGridModel
    let colorScheme: ColorScheme
    let isRTL: Bool

    func makeUIView(context: Context) -> AutoTableGridUIView {
        let view = AutoTableGridUIView()
        view.tiledLayer.setGridModel(model)
        model.updateTheme(isDark: colorScheme == .dark, isRTL: isRTL)
        model.attach(layer: view.tiledLayer)
        return view
    }

    func updateUIView(_ uiView: AutoTableGridUIView, context: Context) {
        uiView.tiledLayer.setGridModel(model)
        model.updateTheme(isDark: colorScheme == .dark, isRTL: isRTL)
        model.attach(layer: uiView.tiledLayer)
    }

    static func dismantleUIView(_ uiView: AutoTableGridUIView, coordinator: ()) {
        if let model = uiView.tiledLayer.currentGridModel() {
            model.detach(layer: uiView.tiledLayer)
        }
        uiView.tiledLayer.setGridModel(nil)
        uiView.tiledLayer.contents = nil
    }
}

/// 表格：按内容自适应列宽并支持横向滚动，不强行压缩列宽。
/// 短列保持单行完整显示；长文本列按舒适阅读宽度自动换行，总宽超出容器时交由外层横向滚动。
/// 通过 `markdownAvailableWidth` 环境值在首帧同步提供准确宽度，避免 LazyVStack 懒加载挂载后二次排版引发高度跳变。
struct MarkdownAutoTable<Content: View>: View {
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.markdownAvailableWidth) private var envAvailableWidth
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.layoutDirection) private var layoutDirection
    let columnCount: Int
    let hasHeader: Bool
    var isStreaming: Bool = false
    @ViewBuilder let content: () -> Content
    @State private var measuredWidth: CGFloat = 0
    @State private var widthLock = StreamingTableWidthLock()
    @State private var gridModel = AutoTableGridModel()

    private var effectiveWidth: CGFloat {
        measuredWidth > 0 ? measuredWidth : (envAvailableWidth ?? 0)
    }

    var body: some View {
        let useTiledGrid = MarkdownMemoryPolicy.shouldUseTiledTableGridBackdrop(isShareExport: isShareExport)
        ExportAwareHorizontalScroll {
            AutoTableLayout(
                columnCount: columnCount,
                hasHeader: hasHeader,
                availableWidth: effectiveWidth,
                isShareExport: isShareExport,
                isStreaming: isStreaming,
                widthLock: widthLock,
                gridModel: useTiledGrid ? gridModel : nil
            ) {
                content()
            }
            .background {
                if useTiledGrid {
                    AutoTableGridBackdrop(
                        model: gridModel,
                        colorScheme: colorScheme,
                        isRTL: layoutDirection == .rightToLeft
                    )
                }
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
    let gridModel: AutoTableGridModel?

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
        gridModel?.updateLayout(widths: widths, heights: heights, hasHeader: hasHeader)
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

/// Immutable CoreText rendering snapshot for a tall code block drawn on demand inside `CATiledLayer`.
/// Because `CATiledLayer` only invokes `draw(in:)` for tiles intersecting the visible viewport,
/// offscreen 95-line code blocks inside long chat bubbles allocate 0 bytes of CoreAnimation backing store.
private struct TiledCodeSnapshot: @unchecked Sendable {
    let contentKey: String
    let attributed: NSAttributedString
    let lineRanges: [NSRange]
    let ascender: CGFloat
    let lineHeight: CGFloat
    let contentSize: CGSize
}

private final class TiledCodeModel: @unchecked Sendable {
    private let lock = NSLock()
    private var snapshot: TiledCodeSnapshot?

    func readSnapshot() -> TiledCodeSnapshot? {
        lock.lock()
        let copy = snapshot
        lock.unlock()
        return copy
    }

    func update(attributed: NSAttributedString, contentKey: String, fontSize: CGFloat) -> (changed: Bool, size: CGSize) {
        lock.lock()
        if let existing = snapshot, existing.contentKey == contentKey {
            let size = existing.contentSize
            lock.unlock()
            return (false, size)
        }
        lock.unlock()

        let built = Self.buildSnapshot(attributed: attributed, contentKey: contentKey, fontSize: fontSize)
        lock.lock()
        snapshot = built
        lock.unlock()
        return (true, built.contentSize)
    }

    func clear() {
        lock.lock()
        snapshot = nil
        lock.unlock()
    }

    private static func buildSnapshot(attributed: NSAttributedString, contentKey: String, fontSize: CGFloat) -> TiledCodeSnapshot {
        let font = UIFont.monospacedSystemFont(ofSize: fontSize, weight: .regular)
        let ascender = font.ascender
        let lineHeight = ceil(font.ascender - font.descender + font.leading)
        let padH: CGFloat = 10
        let padV: CGFloat = 10

        let nsStr = attributed.string as NSString
        let totalLen = nsStr.length
        var ranges: [NSRange] = []
        var lineStart = 0
        var widestIndices: [(idx: Int, estUnits: Int)] = []

        func recordCandidate(idx: Int, range: NSRange) {
            // Fast O(lineLen) weighted width estimate (non-ASCII weighted 2x, tabs 4x) to find
            // the top 2 widest lines without laying out all 95+ lines via CoreText up front.
            var units = 0
            let end = range.location + range.length
            var p = range.location
            while p < end {
                let ch = nsStr.character(at: p)
                if ch == 0x09 {
                    units += 4
                } else if ch > 0x7F {
                    units += 2
                } else {
                    units += 1
                }
                p += 1
            }
            if widestIndices.count < 2 {
                widestIndices.append((idx, units))
                if widestIndices.count == 2 && widestIndices[1].estUnits > widestIndices[0].estUnits {
                    widestIndices.swapAt(0, 1)
                }
            } else if units > widestIndices[1].estUnits {
                widestIndices[1] = (idx, units)
                if widestIndices[1].estUnits > widestIndices[0].estUnits {
                    widestIndices.swapAt(0, 1)
                }
            }
        }

        if totalLen == 0 {
            ranges.append(NSRange(location: 0, length: 0))
        } else {
            while lineStart <= totalLen {
                if lineStart == totalLen {
                    if totalLen > 0 && nsStr.character(at: totalLen - 1) == 0x0A {
                        ranges.append(NSRange(location: totalLen, length: 0))
                    }
                    break
                }
                let fullRange = nsStr.lineRange(for: NSRange(location: lineStart, length: 0))
                var contentLen = fullRange.length
                while contentLen > 0 {
                    let tail = nsStr.character(at: fullRange.location + contentLen - 1)
                    if tail == 0x0A || tail == 0x0D {
                        contentLen -= 1
                    } else {
                        break
                    }
                }
                let trimmedRange = NSRange(location: fullRange.location, length: contentLen)
                let idx = ranges.count
                ranges.append(trimmedRange)
                if contentLen > 0 {
                    recordCandidate(idx: idx, range: trimmedRange)
                }
                lineStart = NSMaxRange(fullRange)
            }
        }

        var maxLineW: CGFloat = 1
        for cand in widestIndices {
            let r = ranges[cand.idx]
            guard r.length > 0 else { continue }
            let ctLine = CTLineCreateWithAttributedString(attributed.attributedSubstring(from: r))
            let w = CGFloat(CTLineGetTypographicBounds(ctLine, nil, nil, nil))
            if w > maxLineW {
                maxLineW = w
            }
        }
        let totalSize = CGSize(
            width: max(1, ceil(maxLineW) + padH * 2),
            height: max(1, CGFloat(max(1, ranges.count)) * lineHeight + padV * 2)
        )
        return TiledCodeSnapshot(
            contentKey: contentKey,
            attributed: attributed,
            lineRanges: ranges,
            ascender: ascender,
            lineHeight: lineHeight,
            contentSize: totalSize
        )
    }
}

private final class TiledCodeCALayer: CATiledLayer {
    let codeModel = TiledCodeModel()

    override class func fadeDuration() -> CFTimeInterval { 0 }

    override func draw(in ctx: CGContext) {
        guard let snap = codeModel.readSnapshot(), !snap.lineRanges.isEmpty else { return }
        let clip = ctx.boundingBoxOfClipPath
        let padLeft: CGFloat = 10
        let padTop: CGFloat = 10

        let firstLine = max(0, Int(floor((clip.minY - padTop) / snap.lineHeight)) - 1)
        let lastLine = min(snap.lineRanges.count - 1, Int(ceil((clip.maxY - padTop) / snap.lineHeight)) + 1)
        guard firstLine <= lastLine else { return }

        ctx.saveGState()
        ctx.textMatrix = CGAffineTransform(scaleX: 1, y: -1)
        for idx in firstLine...lastLine {
            let r = snap.lineRanges[idx]
            guard r.length > 0 else { continue }
            let line = CTLineCreateWithAttributedString(snap.attributed.attributedSubstring(from: r))
            let baselineY = padTop + CGFloat(idx) * snap.lineHeight + snap.ascender
            ctx.textPosition = CGPoint(x: padLeft, y: baselineY)
            CTLineDraw(line, ctx)
        }
        ctx.restoreGState()
    }
}

private final class TiledCodeCanvasUIView: UIView {
    override class var layerClass: AnyClass { TiledCodeCALayer.self }

    var tiledLayer: TiledCodeCALayer { layer as! TiledCodeCALayer }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isOpaque = false
        backgroundColor = .clear
        isUserInteractionEnabled = false
        semanticContentAttribute = .forceLeftToRight
        tiledLayer.levelsOfDetail = 1
        tiledLayer.levelsOfDetailBias = 0
        tiledLayer.tileSize = CGSize(width: 512, height: 512)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        let scale = window?.screen.scale ?? traitCollection.displayScale
        if scale > 0, tiledLayer.contentsScale != scale {
            tiledLayer.contentsScale = scale
            tiledLayer.setNeedsDisplay()
        }
    }

    @discardableResult
    func apply(attributed: NSAttributedString, contentKey: String, fontSize: CGFloat) -> CGSize {
        let res = tiledLayer.codeModel.update(attributed: attributed, contentKey: contentKey, fontSize: fontSize)
        if res.changed {
            tiledLayer.setNeedsDisplay()
        }
        return res.size
    }

    func resetForDismantle() {
        tiledLayer.codeModel.clear()
        tiledLayer.contents = nil
    }
}

private struct TiledCodeBlockTextView: UIViewRepresentable {
    let attributed: NSAttributedString
    let contentKey: String
    let fontSize: CGFloat

    func makeUIView(context: Context) -> TiledCodeCanvasUIView {
        let v = TiledCodeCanvasUIView()
        _ = v.apply(attributed: attributed, contentKey: contentKey, fontSize: fontSize)
        return v
    }

    func updateUIView(_ uiView: TiledCodeCanvasUIView, context: Context) {
        _ = uiView.apply(attributed: attributed, contentKey: contentKey, fontSize: fontSize)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: TiledCodeCanvasUIView, context: Context) -> CGSize? {
        uiView.apply(attributed: attributed, contentKey: contentKey, fontSize: fontSize)
    }

    static func dismantleUIView(_ uiView: TiledCodeCanvasUIView, coordinator: ()) {
        uiView.resetForDismantle()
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
    @State private var nsHighlightRevision: Int = 0

    private var highlightIdentity: String {
        "\(language)|\(isDark ? 1 : 0)|\(useNord ? 1 : 0)|\(themeID ?? "")|\(Int((codeScale * 100).rounded()))|\(code.utf16.count)|\(code.hashValue)"
    }

    private var resolvedDefaultUIColor: UIColor {
        let traits = UITraitCollection(userInterfaceStyle: isDark ? .dark : .light)
        let base: UIColor = (codeFg == .primary) ? .label : UIColor(codeFg)
        return base.resolvedColor(with: traits)
    }

    private var resolvedSyntaxPalette: ThemeSyntaxPalette {
        let key: String
        if let themeID, !themeID.isEmpty {
            key = themeID
        } else if useNord {
            key = "nord"
        } else {
            key = isDark ? "default-dark" : "default-light"
        }
        return ThemePresetCatalog.findByThemeKey(key, fallbackIsDark: isDark).syntax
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

    private var synchronousOrCachedNSAttributed: NSAttributedString? {
        let fontSize = 12.5 * codeScale
        let defaultColor = resolvedDefaultUIColor
        if let cached = CodeSyntaxHighlighter.cachedHighlightNSAttributed(
            code: code,
            language: language,
            isDark: isDark,
            useNord: useNord,
            themeID: themeID,
            fontSize: fontSize,
            defaultTextColor: defaultColor,
            isStreaming: isStreaming
        ) {
            return cached
        }
        if isStreaming || code.utf16.count < CodeSyntaxHighlighter.asyncHighlightUTF16Threshold {
            return CodeSyntaxHighlighter.highlightNSAttributed(
                code: code,
                language: language,
                isDark: isDark,
                useNord: useNord,
                themeID: themeID,
                palette: resolvedSyntaxPalette,
                fontSize: fontSize,
                defaultTextColor: defaultColor,
                isStreaming: isStreaming
            )
        }
        return nil
    }

    var body: some View {
        let key = highlightIdentity
        if MarkdownMemoryPolicy.shouldUseTiledCodeView(code: code, isShareExport: isShareExport) {
            let _ = nsHighlightRevision
            let fontSize = 12.5 * codeScale
            let defaultColor = resolvedDefaultUIColor
            let cachedNS = synchronousOrCachedNSAttributed
            let displayedNS: NSAttributedString = cachedNS ?? NSAttributedString(
                string: code,
                attributes: [
                    .font: UIFont.monospacedSystemFont(ofSize: fontSize, weight: .regular),
                    .foregroundColor: defaultColor,
                    NSAttributedString.Key(kCTForegroundColorAttributeName as String): defaultColor.cgColor
                ]
            )
            let renderKey = "\(key)|hl=\(cachedNS != nil ? 1 : 0)"

            ExportAwareHorizontalScroll {
                TiledCodeBlockTextView(attributed: displayedNS, contentKey: renderKey, fontSize: fontSize)
            }
            .task(id: cachedNS == nil ? key : "") {
                guard cachedNS == nil else { return }
                let src = code
                let lang = language
                let dark = isDark
                let nord = useNord
                let tid = themeID
                let palette = resolvedSyntaxPalette
                let fSize = fontSize
                let fgColor = defaultColor
                await Task.detached(priority: .userInitiated) {
                    CodeSyntaxHighlighter.prewarmHighlightNSAttributed(
                        code: src,
                        language: lang,
                        isDark: dark,
                        useNord: nord,
                        themeID: tid,
                        palette: palette,
                        fontSize: fSize,
                        defaultTextColor: fgColor
                    )
                }.value
                guard !Task.isCancelled else { return }
                nsHighlightRevision &+= 1
            }
        } else {
            let syncAttr = synchronousOrCachedAttributed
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
}
