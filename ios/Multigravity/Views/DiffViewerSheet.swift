import SwiftUI

public struct DiffSpan: Identifiable, Sendable {
    public let id = UUID()
    public let text: String
    public let isChanged: Bool
    
    public init(text: String, isChanged: Bool) {
        self.text = text
        self.isChanged = isChanged
    }
}

public struct ProcessedDiffLine: Identifiable, Sendable {
    public let id: Int
    public let line: RevertDiffLine
    public let spans: [DiffSpan]
    public let displayLineNumber: Int

    public init(id: Int, line: RevertDiffLine, spans: [DiffSpan], displayLineNumber: Int = 0) {
        self.id = id
        self.line = line
        self.spans = spans
        self.displayLineNumber = displayLineNumber
    }
}

public struct DiffViewerSheet: View {
    public let file: RevertPreviewFile
    @Environment(\.dismiss) private var dismiss
    @State private var processedLines: [ProcessedDiffLine]
    @State private var viewportWidth: CGFloat = 0
    
    public init(file: RevertPreviewFile) {
        self.file = file
        self._processedLines = State(initialValue: Self.processDiffLines(file.diffLines))
    }
    
    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                // File summary bar
                HStack(spacing: 10) {
                    actionBadge(file.actionType)
                    
                    Text(file.fileUri)
                        .font(.system(size: 12, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .environment(\.layoutDirection, .leftToRight)
                    
                    Spacer()
                    
                    HStack(spacing: 8) {
                        if file.additions > 0 {
                            Text(verbatim: "+\(file.additions)")
                                .font(.system(size: 13, weight: .bold, design: .monospaced))
                                .foregroundColor(.green)
                        }
                        if file.deletions > 0 {
                            Text(verbatim: "-\(file.deletions)")
                                .font(.system(size: 13, weight: .bold, design: .monospaced))
                                .foregroundColor(.red)
                        }
                    }
                    .environment(\.layoutDirection, .leftToRight)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(Color(uiColor: .secondarySystemBackground))
                
                Divider()
                
                // Diff content lines
                if file.diffLines.isEmpty {
                    VStack(spacing: 8) {
                        Spacer()
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 36))
                            .foregroundColor(.secondary)
                        Text("无行级别差异预览")
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                        Spacer()
                    }
                } else {
                    ScrollView([.horizontal, .vertical], showsIndicators: true) {
                        LazyVStack(alignment: .leading, spacing: 0) {
                            ForEach(processedLines) { item in
                                diffLineRow(item: item)
                            }
                        }
                        .padding(.vertical, 4)
                        .frame(minWidth: viewportWidth > 0 ? viewportWidth : nil, alignment: .leading)
                    }
                    .environment(\.layoutDirection, .leftToRight)
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.width.rounded()
                    } action: { newWidth in
                        guard newWidth > 0, abs(viewportWidth - newWidth) > 1 else { return }
                        DispatchQueue.main.async {
                            if abs(viewportWidth - newWidth) > 1 {
                                viewportWidth = newWidth
                            }
                        }
                    }
                    .background(Color(uiColor: .systemBackground))
                }
            }
            .navigationTitle(file.fileName)
            .navigationBarTitleDisplayMode(.inline)
            .presentationDragIndicator(.visible)
            .mgyOnChange(of: file.diffLines) { _, newLines in
                processedLines = Self.processDiffLines(newLines)
            }
        }
    }
    
    @ViewBuilder
    private func actionBadge(_ action: String) -> some View {
        let (color, text): (Color, String) = {
            switch action.uppercased() {
            case "CREATE":
                return (.green, String(localized: "新增"))
            case "DELETE":
                return (.red, String(localized: "删除"))
            default:
                return (.blue, String(localized: "修改"))
            }
        }()
        
        Text(text)
            .font(.system(size: 11, weight: .bold))
            .foregroundColor(color)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(color.opacity(0.12))
            .clipShape(RoundedRectangle(cornerRadius: 4))
    }
    
    @ViewBuilder
    private func diffLineRow(item: ProcessedDiffLine) -> some View {
        let line = item.line
        let isInsert = line.type.uppercased() == "INSERT"
        let isDelete = line.type.uppercased() == "DELETE"
        
        let bgColor: Color = {
            if isInsert { return Color.green.opacity(0.15) }
            if isDelete { return Color.red.opacity(0.15) }
            return Color.clear
        }()
        
        let textColor: Color = {
            if isInsert { return Color.green }
            if isDelete { return Color.red }
            return Color.primary
        }()
        
        let prefix: String = {
            if isInsert { return "+" }
            if isDelete { return "-" }
            return " "
        }()
        
        let stripColor: Color = {
            if isInsert { return Color.green }
            if isDelete { return Color.red }
            return Color.clear
        }()

        let gutterColor: Color = {
            if isInsert { return Color.green.opacity(0.75) }
            if isDelete { return Color.red.opacity(0.75) }
            return Color.secondary.opacity(0.65)
        }()

        HStack(alignment: .top, spacing: 6) {
            Rectangle()
                .fill(stripColor)
                .frame(width: 3)

            Text(item.displayLineNumber > 0 ? "\(item.displayLineNumber)" : "")
                .font(.system(size: 11, design: .monospaced))
                .foregroundColor(gutterColor)
                .frame(width: 30, alignment: .trailing)

            Text(prefix)
                .font(.system(size: 12, weight: .bold, design: .monospaced))
                .foregroundColor(textColor)
                .frame(width: 12, alignment: .center)

            Text(buildAttributedLine(spans: item.spans, isInsert: isInsert, isDelete: isDelete))
                .font(.system(size: 12, design: .monospaced))
                .foregroundColor(textColor)
                .fixedSize(horizontal: true, vertical: false)
        }
        .padding(.trailing, 12)
        .padding(.vertical, 2)
        .frame(minWidth: viewportWidth > 0 ? viewportWidth : nil, maxWidth: .infinity, alignment: .leading)
        .background(bgColor)
    }
    
    private func buildAttributedLine(spans: [DiffSpan], isInsert: Bool, isDelete: Bool) -> AttributedString {
        var result = AttributedString("")
        for span in spans {
            var part = AttributedString(span.text)
            if span.isChanged {
                if isInsert {
                    part.backgroundColor = Color.green.opacity(0.35)
                } else if isDelete {
                    part.backgroundColor = Color.red.opacity(0.35)
                }
            }
            result.append(part)
        }
        return result
    }
    
    public static func processDiffLines(_ lines: [RevertDiffLine]) -> [ProcessedDiffLine] {
        var result: [ProcessedDiffLine] = []
        var i = 0
        let n = lines.count
        while i < n {
            let type = lines[i].type.uppercased()
            if type == "DELETE" {
                var delEnd = i
                while delEnd < n && lines[delEnd].type.uppercased() == "DELETE" {
                    delEnd += 1
                }
                var insEnd = delEnd
                while insEnd < n && lines[insEnd].type.uppercased() == "INSERT" {
                    insEnd += 1
                }
                
                let delCount = delEnd - i
                let insCount = insEnd - delEnd
                
                if insCount > 0 {
                    let pairCount = min(delCount, insCount)
                    var pairedSpans: [(oldSpans: [DiffSpan], newSpans: [DiffSpan])] = []
                    pairedSpans.reserveCapacity(pairCount)
                    for k in 0..<pairCount {
                        pairedSpans.append(computeTokenDiff(oldText: lines[i + k].text, newText: lines[delEnd + k].text))
                    }
                    for k in 0..<pairCount {
                        result.append(ProcessedDiffLine(id: i + k, line: lines[i + k], spans: pairedSpans[k].oldSpans))
                    }
                    for k in pairCount..<delCount {
                        let text = lines[i + k].text.isEmpty ? " " : lines[i + k].text
                        result.append(ProcessedDiffLine(id: i + k, line: lines[i + k], spans: [DiffSpan(text: text, isChanged: false)]))
                    }
                    for k in 0..<pairCount {
                        result.append(ProcessedDiffLine(id: delEnd + k, line: lines[delEnd + k], spans: pairedSpans[k].newSpans))
                    }
                    for k in pairCount..<insCount {
                        let text = lines[delEnd + k].text.isEmpty ? " " : lines[delEnd + k].text
                        result.append(ProcessedDiffLine(id: delEnd + k, line: lines[delEnd + k], spans: [DiffSpan(text: text, isChanged: false)]))
                    }
                    i = insEnd
                    continue
                }
            }
            
            let text = lines[i].text.isEmpty ? " " : lines[i].text
            result.append(ProcessedDiffLine(id: i, line: lines[i], spans: [DiffSpan(text: text, isChanged: false)]))
            i += 1
        }
        var oldLine = 0
        var newLine = 0
        return result.map { item in
            let t = item.line.type.uppercased()
            let lineNo: Int
            if t == "INSERT" {
                newLine += 1
                lineNo = newLine
            } else if t == "DELETE" {
                oldLine += 1
                lineNo = oldLine
            } else {
                oldLine += 1
                newLine += 1
                lineNo = newLine
            }
            return ProcessedDiffLine(id: item.id, line: item.line, spans: item.spans, displayLineNumber: lineNo)
        }
    }
    
    public static func tokenize(_ text: String) -> [String] {
        var tokens: [String] = []
        var current = ""
        var currentKind = 0 // 1: word, 2: space, 3: other
        
        for char in text {
            let kind: Int
            if char.isWhitespace {
                kind = 2
            } else if char.isLetter || char.isNumber || char == "_" {
                kind = 1
            } else {
                kind = 3
            }
            
            if kind == currentKind && kind != 3 {
                current.append(char)
            } else {
                if !current.isEmpty {
                    tokens.append(current)
                }
                current = String(char)
                currentKind = kind
            }
        }
        if !current.isEmpty {
            tokens.append(current)
        }
        return tokens
    }
    
    public static func computeTokenDiff(oldText: String, newText: String) -> (oldSpans: [DiffSpan], newSpans: [DiffSpan]) {
        let tokensA = tokenize(oldText.isEmpty ? " " : oldText)
        let tokensB = tokenize(newText.isEmpty ? " " : newText)
        
        let m = tokensA.count
        let n = tokensB.count
        if m == 0 || n == 0 {
            let spansA = tokensA.map { DiffSpan(text: $0, isChanged: true) }
            let spansB = tokensB.map { DiffSpan(text: $0, isChanged: true) }
            return (spansA, spansB)
        }
        
        var dp = Array(repeating: Array(repeating: 0, count: n + 1), count: m + 1)
        for i in 1...m {
            for j in 1...n {
                if tokensA[i - 1] == tokensB[j - 1] {
                    dp[i][j] = dp[i - 1][j - 1] + 1
                } else {
                    dp[i][j] = max(dp[i - 1][j], dp[i][j - 1])
                }
            }
        }
        
        var commonA = Set<Int>()
        var commonB = Set<Int>()
        var i = m, j = n
        while i > 0 && j > 0 {
            if tokensA[i - 1] == tokensB[j - 1] {
                commonA.insert(i - 1)
                commonB.insert(j - 1)
                i -= 1
                j -= 1
            } else if dp[i - 1][j] >= dp[i][j - 1] {
                i -= 1
            } else {
                j -= 1
            }
        }
        
        let spansA = tokensA.enumerated().map { idx, tok in
            DiffSpan(text: tok, isChanged: !commonA.contains(idx))
        }
        let spansB = tokensB.enumerated().map { idx, tok in
            DiffSpan(text: tok, isChanged: !commonB.contains(idx))
        }
        return (spansA, spansB)
    }
}
