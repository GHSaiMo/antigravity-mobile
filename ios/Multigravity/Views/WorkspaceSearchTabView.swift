import SwiftUI
import UIKit

// MARK: - 4. WorkspaceSearchTabView (Embedded inside CascadeChangesSheet)

public struct WorkspaceSearchTabView: View {
    public enum Mode: String, CaseIterable {
        case code = "代码"
        case files = "文件"
    }

    public let cascadeId: String
    public let mode: Mode

    @State private var query: String = ""
    @State private var isRegex: Bool = false
    @State private var caseSensitive: Bool = false
    @State private var isSearching: Bool = false
    @State private var codeHits: [CodeSearchHit] = []
    @State private var fileHits: [FileSearchHit] = []
    @State private var errorMessage: String? = nil
    @State private var previewData: PreviewFilePayload? = nil

    private struct PreviewFilePayload: Identifiable {
        let id: UUID
        let title: String
        let uri: String
        let highlightLine: Int?
        var content: String
        var isLoading: Bool
        var error: String?

        var isMarkdownFile: Bool {
            let candidates = [title, uri]
            for raw in candidates {
                let clean = raw
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .split(separator: "#", maxSplits: 1).first
                    .flatMap { $0.split(separator: "?", maxSplits: 1).first }
                    .map(String.init) ?? raw
                let ext = (clean as NSString).pathExtension.lowercased()
                if ext == "md" || ext == "markdown" || ext == "rmd" || ext == "rmarkdown" {
                    return true
                }
            }
            return false
        }
    }

    public init(cascadeId: String, mode: Mode) {
        self.cascadeId = cascadeId
        self.mode = mode
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 8) {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .foregroundColor(.secondary)
                    TextField(mode == .code ? String(localized: "搜索项目代码关键词...") : String(localized: "按路径或文件名搜索..."), text: $query)
                        .font(.system(size: 14))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.search)
                        .onSubmit { runSearch() }
                    if !query.isEmpty {
                        Button {
                            query = ""
                            codeHits = []
                            fileHits = []
                        } label: {
                            Image(systemName: "xmark.circle.fill").foregroundColor(.secondary)
                        }
                    }
                    Button("搜索") { runSearch() }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.small)
                        .tint(.indigo)
                        .disabled(isSearching || (mode == .code && query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .background(Color(uiColor: .secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))

                if mode == .code {
                    HStack(spacing: 12) {
                        Toggle("正则", isOn: $isRegex)
                            .toggleStyle(.button)
                            .controlSize(.mini)
                        Toggle("区分大小写", isOn: $caseSensitive)
                            .toggleStyle(.button)
                            .controlSize(.mini)
                        Spacer()
                        if !codeHits.isEmpty {
                            Text("\(codeHits.count) 条命中")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                        }
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            Divider()

            if isSearching {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在检索工作区...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let err = errorMessage {
                VStack(spacing: 8) {
                    Image(systemName: "exclamationmark.triangle.fill").foregroundColor(.orange)
                    Text(err).font(.system(size: 13)).foregroundColor(.secondary).multilineTextAlignment(.center)
                }
                .padding(24)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if mode == .code {
                if codeHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "输入关键词检索工作区代码") : String(localized: "未找到匹配代码"))
                } else {
                    List(codeHits) { hit in
                        Button {
                            openFilePreview(title: hit.relativePath, uri: hit.uri, line: hit.lineNumber)
                        } label: {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack {
                                    Text(hit.relativePath)
                                        .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                                        .foregroundColor(.indigo)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                    Spacer()
                                    Text("L\(hit.lineNumber)")
                                        .font(.system(size: 11, weight: .bold, design: .monospaced))
                                        .foregroundColor(.secondary)
                                }
                                Text(hit.snippet.trimmingCharacters(in: .whitespaces))
                                    .font(.system(size: 12, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(2)
                            }
                            .padding(.vertical, 2)
                        }
                        .buttonStyle(.plain)
                    }
                    .listStyle(.plain)
                }
            } else {
                if fileHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "点击搜索浏览或按文件名定位") : String(localized: "未找到匹配文件"))
                } else {
                    List(fileHits) { hit in
                        Button {
                            if hit.isDirectory != true {
                                openFilePreview(title: hit.relativePath, uri: hit.uri, line: nil)
                            }
                        } label: {
                            HStack(spacing: 8) {
                                Image(systemName: hit.isDirectory == true ? "folder.fill" : "doc.text")
                                    .foregroundColor(hit.isDirectory == true ? .blue : .indigo)
                                Text(hit.relativePath)
                                    .font(.system(size: 13, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .buttonStyle(.plain)
                    }
                    .listStyle(.plain)
                }
            }
        }
        .sheet(item: $previewData) { item in
            WorkspaceFilePreviewSheet(
                title: (item.title as NSString).lastPathComponent,
                content: item.content,
                highlightLine: item.highlightLine,
                isMarkdownFile: item.isMarkdownFile,
                isLoading: item.isLoading,
                error: item.error,
                onClose: { previewData = nil }
            )
        }
    }

    private func emptyHint(_ text: String) -> some View {
        VStack(spacing: 8) {
            Image(systemName: mode == .code ? "doc.text.magnifyingglass" : "folder.badge.questionmark")
                .font(.system(size: 28))
                .foregroundColor(.secondary)
            Text(text).font(.system(size: 13.5)).foregroundColor(.secondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func runSearch() {
        guard let gw = gatewayURL, !cascadeId.isEmpty else { return }
        isSearching = true
        errorMessage = nil
        Task { @MainActor in
            defer { isSearching = false }
            do {
                if mode == .code {
                    codeHits = try await APIClient.shared.searchWorkspaceCode(
                        cascadeId: cascadeId,
                        query: query,
                        isRegex: isRegex,
                        caseSensitive: caseSensitive,
                        baseURL: gw
                    )
                } else {
                    fileHits = try await APIClient.shared.searchWorkspaceFiles(
                        cascadeId: cascadeId,
                        query: query,
                        baseURL: gw
                    )
                }
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func openFilePreview(title: String, uri: String, line: Int?) {
        guard let gw = gatewayURL else { return }
        let payloadId = UUID()
        let payload = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: "", isLoading: true, error: nil)
        previewData = payload
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.fetchFileContent(uri: uri, cascadeId: cascadeId, baseURL: gw)
                if previewData?.id == payloadId {
                    previewData = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: resp.content, isLoading: false, error: nil)
                }
            } catch {
                if previewData?.id == payloadId {
                    previewData = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: "", isLoading: false, error: error.localizedDescription)
                }
            }
        }
    }
}

private struct WorkspaceFilePreviewSheet: View {
    let title: String
    let content: String
    let highlightLine: Int?
    let isMarkdownFile: Bool
    let isLoading: Bool
    let error: String?
    let onClose: () -> Void

    @State private var showRawSource: Bool

    init(
        title: String,
        content: String,
        highlightLine: Int?,
        isMarkdownFile: Bool,
        isLoading: Bool,
        error: String?,
        onClose: @escaping () -> Void
    ) {
        self.title = title
        self.content = content
        self.highlightLine = highlightLine
        self.isMarkdownFile = isMarkdownFile
        self.isLoading = isLoading
        self.error = error
        self.onClose = onClose
        // Default to rendered Markdown + KaTeX preview when browsing files; keep numbered source
        // default when jumping from code search so the matched line highlight remains visible.
        self._showRawSource = State(initialValue: !isMarkdownFile || highlightLine != nil)
    }

    var body: some View {
        NavigationStack {
            Group {
                if isLoading {
                    ProgressView("正在读取文件...")
                } else if let err = error {
                    Text(err).font(.system(size: 13)).foregroundColor(.secondary).padding()
                } else if isMarkdownFile && !showRawSource {
                    ScrollView(.vertical, showsIndicators: true) {
                        MarkdownContentView(content: content)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 16)
                            .padding(.vertical, 14)
                    }
                } else {
                    ScrollView([.vertical, .horizontal]) {
                        VStack(alignment: .leading, spacing: 2) {
                            let normalized = content.contains("\r")
                                ? content.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
                                : content
                            let lines = normalized.components(separatedBy: "\n")
                            ForEach(Array(lines.enumerated()), id: \.offset) { idx, line in
                                let lineNo = idx + 1
                                let isTarget = highlightLine == lineNo
                                HStack(alignment: .top, spacing: 10) {
                                    Text("\(lineNo)")
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundColor(isTarget ? .orange : .secondary)
                                        .frame(width: 36, alignment: .trailing)
                                    Text(line.isEmpty ? " " : line)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundColor(.primary)
                                        .textSelection(.enabled)
                                }
                                .padding(.horizontal, 8)
                                .padding(.vertical, 1)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(isTarget ? Color.orange.opacity(0.16) : Color.clear)
                            }
                        }
                        .padding(.vertical, 10)
                    }
                }
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if isMarkdownFile && !isLoading && error == nil {
                    ToolbarItem(placement: .topBarLeading) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showRawSource.toggle()
                        } label: {
                            Image(systemName: showRawSource ? "doc.richtext" : "chevron.left.forwardslash.chevron.right")
                                .font(.system(size: 15, weight: .semibold))
                        }
                        .accessibilityLabel(showRawSource ? String(localized: "文档详情") : String(localized: "查看源码"))
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭", action: onClose)
                }
            }
        }
    }
}

