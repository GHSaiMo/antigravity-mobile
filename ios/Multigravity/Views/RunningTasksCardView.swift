import SwiftUI

public enum RunningTaskCommandSanitizer {
    /// Extracts an executable shell command from `RunningTaskItem.commandLine`.
    /// Returns `nil` when `commandLine` is internal non-shell tool JSON (e.g. `{"Action":"list"}`),
    /// and unwraps `{"CommandLine":"..."}` (including truncated JSON payloads) into clean shell text.
    public static func extractDisplayCommand(_ raw: String) -> String? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        guard trimmed.hasPrefix("{") else { return trimmed }

        if let data = trimmed.data(using: .utf8),
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            for key in ["CommandLine", "commandLine", "command", "cmd", "Script"] {
                if let val = (obj[key] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !val.isEmpty {
                    return val
                }
            }
            return nil
        }

        // Fallback for truncated tool argument JSON strings such as `{"CommandLine":"ssh -o ...`
        for prefix in ["{\"CommandLine\":\"", "{\"commandLine\":\"", "{\"command\":\""] {
            if trimmed.hasPrefix(prefix) {
                var body = String(trimmed.dropFirst(prefix.count))
                if body.hasSuffix("\"}") {
                    body.removeLast(2)
                } else if body.hasSuffix("\"") {
                    body.removeLast()
                }
                body = body
                    .replacingOccurrences(of: "\\u003c", with: "<")
                    .replacingOccurrences(of: "\\u003e", with: ">")
                    .replacingOccurrences(of: "\\u0026", with: "&")
                    .replacingOccurrences(of: "\\n", with: "\n")
                    .replacingOccurrences(of: "\\t", with: "\t")
                    .replacingOccurrences(of: "\\\"", with: "\"")
                    .replacingOccurrences(of: "\\\\", with: "\\")
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                return body.isEmpty ? nil : body
            }
        }
        return nil
    }
}

public struct RunningTasksCardView: View {
    public let cascadeId: String
    public let items: [RunningTaskItem]
    public let maxAvailableHeight: CGFloat?
    public let onStop: @MainActor @Sendable (RunningTaskItem) -> Void
    public let onSendToBackground: (@MainActor @Sendable (RunningTaskItem) -> Void)?
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?
    
    @State private var settings = AppSettings.shared
    @State private var isCardExpanded: Bool
    @State private var expandedCommandIds: Set<String> = []
    @State private var copiedCommandId: String? = nil
    @State private var showTerminalPanel: Bool = false
    @State private var pendingStopTask: RunningTaskItem? = nil
    @State private var translatedTaskTitles: [String: String] = [:]
    @State private var headerHeight: CGFloat = 28
    @State private var measuredContentHeight: CGFloat = 0
    
    public init(
        cascadeId: String = "",
        items: [RunningTaskItem],
        maxAvailableHeight: CGFloat? = nil,
        onStop: @escaping @MainActor @Sendable (RunningTaskItem) -> Void,
        onSendToBackground: (@MainActor @Sendable (RunningTaskItem) -> Void)? = nil,
        onToggleExpand: (@MainActor @Sendable (Bool) -> Void)? = nil
    ) {
        self.cascadeId = cascadeId
        self.items = items
        self.maxAvailableHeight = maxAvailableHeight
        self.onStop = onStop
        self.onSendToBackground = onSendToBackground
        self.onToggleExpand = onToggleExpand
        _isCardExpanded = State(initialValue: true)
    }
    
    public var body: some View {
        let effectiveMaxCardHeight: CGFloat = {
            if let maxAvailableHeight, maxAvailableHeight > 0 {
                return maxAvailableHeight
            }
            return 300
        }()
        let isCompactHeight = effectiveMaxCardHeight < 150
        let verticalPadding: CGFloat = isCompactHeight ? 9 : 12
        let headerSpacing: CGFloat = isCompactHeight ? 6 : 8
        let outerBottomPadding: CGFloat = 6
        let fixedChromeHeight = max(headerHeight, 28) + (verticalPadding * 2) + headerSpacing + outerBottomPadding
        let maxListHeight = max(44, effectiveMaxCardHeight - fixedChromeHeight)
        let estimatedTotalContentHeight = CGFloat(max(1, items.count)) * 84 + (showTerminalPanel ? 230 : 0)
        let estimatedFallback = min(maxListHeight, estimatedTotalContentHeight)
        let resolvedListHeight: CGFloat = measuredContentHeight > 1
            ? min(maxListHeight, measuredContentHeight)
            : estimatedFallback
        let needsScroll = measuredContentHeight > maxListHeight + 1
            || (measuredContentHeight <= 1 && estimatedTotalContentHeight > maxListHeight)

        VStack(alignment: .leading, spacing: headerSpacing) {
            // Header Row
            HStack(spacing: 8) {
                ProgressView()
                    .controlSize(.small)
                    .tint(.accentColor)
                
                Text("\(items.count) 个任务正在执行")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)
                
                // Count Badge
                Text("\(items.count)")
                    .font(.system(size: 11, weight: .bold))
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2.5)
                    .background(Color(uiColor: .tertiarySystemFill))
                    .clipShape(Capsule())
                
                Spacer()

                if isCardExpanded {
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            showTerminalPanel.toggle()
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "terminal")
                                .font(.system(size: 11, weight: .semibold))
                            Text(showTerminalPanel ? String(localized: "收起终端") : String(localized: "终端交互"))
                                .font(.system(size: 11, weight: .medium))
                                .lineLimit(1)
                        }
                        .foregroundColor(showTerminalPanel ? .white : .indigo)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .background(showTerminalPanel ? Color.indigo : Color.indigo.opacity(0.12))
                        .clipShape(Capsule())
                        .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                } else if items.count == 1, let singleTask = items.first {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        if singleTask.isDaemon == true || settings.confirmBeforeStop {
                            pendingStopTask = singleTask
                        } else {
                            onStop(singleTask)
                        }
                    }) {
                        Image(systemName: "stop.circle.fill")
                            .font(.system(size: 20))
                            .foregroundColor(.red.opacity(0.9))
                    }
                    .buttonStyle(.plain)
                    .padding(.trailing, 6)
                    .accessibilityLabel("终止任务")
                    .help("终止任务")
                }
                
                // Expand / Collapse Card Toggle
                Button(action: {
                    withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                        isCardExpanded.toggle()
                    }
                    onToggleExpand?(isCardExpanded)
                }) {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.secondary)
                        .rotationEffect(.degrees(isCardExpanded ? 0 : 180))
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .accessibilityLabel(isCardExpanded ? String(localized: "折叠任务") : String(localized: "展开任务"))
                .help(isCardExpanded ? String(localized: "折叠任务") : String(localized: "展开任务"))
            }
            .zIndex(10)
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.height.rounded(.up)
            } action: { h in
                guard h > 1, abs(headerHeight - h) > 1 else { return }
                DispatchQueue.main.async {
                    if abs(headerHeight - h) > 1 {
                        headerHeight = h
                    }
                }
            }
            
            // Expandable Content
            if isCardExpanded {
                ScrollViewReader { scrollProxy in
                    ScrollView(.vertical, showsIndicators: needsScroll) {
                        VStack(spacing: 8) {
                            ForEach(items) { item in
                                taskRow(item: item)
                                
                                if item.id != items.last?.id {
                                    Divider().opacity(0.4)
                                }
                            }

                            if showTerminalPanel {
                                InteractiveTerminalPanelView(cascadeId: cascadeId)
                                    .id("interactive_terminal_panel")
                            }
                        }
                        .onGeometryChange(for: CGFloat.self) { proxy in
                            proxy.size.height.rounded(.up)
                        } action: { h in
                            guard h > 1, abs(measuredContentHeight - h) > 1 else { return }
                            DispatchQueue.main.async {
                                if abs(measuredContentHeight - h) > 1 {
                                    measuredContentHeight = h
                                }
                            }
                        }
                    }
                    .scrollBounceBehavior(.basedOnSize)
                    .frame(height: resolvedListHeight)
                    .onChange(of: showTerminalPanel) { _, shown in
                        guard shown else { return }
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                            withAnimation(.easeOut(duration: 0.2)) {
                                scrollProxy.scrollTo("interactive_terminal_panel", anchor: .bottom)
                            }
                        }
                    }
                }
                .clipped()
                .zIndex(1)
                .transition(
                    .asymmetric(
                        insertion: .opacity.combined(with: .scale(scale: 0.98, anchor: .top)),
                        removal: .opacity
                    )
                )
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .clipped()
        .padding(.horizontal, 16)
        .padding(.vertical, verticalPadding)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, outerBottomPadding)
        .onChange(of: isCardExpanded) { _, expanded in
            if !expanded {
                measuredContentHeight = 0
            }
        }
        .onChange(of: cascadeId) { _, _ in
            isCardExpanded = true
            measuredContentHeight = 0
        }
        .task(id: "\(cascadeId)#\(AIAssistManager.shared.isLiveStatusTranslateActive)#\(items.compactMap(\.toolSummary).joined(separator: "|"))") {
            let assist = AIAssistManager.shared
            guard assist.isLiveStatusTranslateActive else { return }
            var seen = Set<String>()
            let uncached = items.compactMap { $0.toolSummary?.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { s in
                !s.isEmpty
                    && seen.insert(s).inserted
                    && AIAssistManager.needsStepDetailTranslation(s)
                    && translatedTaskTitles[s] == nil
                    && assist.cachedStepDetailTranslation(kind: "title", text: s) == nil
            }
            guard !uncached.isEmpty else { return }
            let req = uncached.enumerated().map { (id: "rt_\($0.offset)", kind: "title", text: $0.element) }
            let res = await assist.translateStepDetailsOnDemand(
                items: req,
                sourceModule: "ios.running_tasks",
                cascadeId: cascadeId,
                allowLiveStatusGate: true
            )
            for (idx, src) in uncached.enumerated() {
                if let tr = res["rt_\(idx)"] {
                    translatedTaskTitles[src] = tr
                }
            }
        }
        .confirmationDialog(
            pendingStopTask?.isDaemon == true ? String(localized: "停止常驻服务？") : String(localized: "停止后台任务？"),
            isPresented: Binding(
                get: { pendingStopTask != nil },
                set: { if !$0 { pendingStopTask = nil } }
            ),
            titleVisibility: .visible,
            presenting: pendingStopTask
        ) { item in
            Button(item.isDaemon == true ? String(localized: "停止服务") : String(localized: "确认停止"), role: .destructive) {
                onStop(item)
                pendingStopTask = nil
            }
            Button("取消", role: .cancel) {
                pendingStopTask = nil
            }
        } message: { item in
            let title = item.toolSummary ?? item.toolAction ?? ToolLocalization.localizedName(for: item.toolName)
            if item.isDaemon == true {
                Text("「\(title)」为常驻服务任务，终止后对应本地端口或开发服务将下线。")
            } else {
                Text("确定要终止「\(title)」吗？")
            }
        }
    }
    
    @ViewBuilder
    private func taskRow(item: RunningTaskItem) -> some View {
        let cleanCmd = RunningTaskCommandSanitizer.extractDisplayCommand(item.commandLine)
        let isCmdExpanded = expandedCommandIds.contains(item.id)
        let isCopied = copiedCommandId == item.id
        let isLong = cleanCmd.map(isCommandLong) ?? false
        
        VStack(alignment: .leading, spacing: 6) {
            // Task title and action buttons
            HStack(alignment: .center, spacing: 8) {
                let rawDesc = item.toolSummary ?? item.toolAction ?? ToolLocalization.localizedName(for: item.toolName)
                let trimmedDesc = rawDesc.trimmingCharacters(in: .whitespacesAndNewlines)
                let desc = (AIAssistManager.shared.isLiveStatusTranslateActive
                    ? (translatedTaskTitles[trimmedDesc] ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "title", text: trimmedDesc))
                    : nil) ?? rawDesc
                if !desc.isEmpty {
                    Text(desc)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                }
                
                Spacer()

                if item.isDaemon != true, let onSendToBackground {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSendToBackground(item)
                    } label: {
                        Text("转后台")
                            .font(.system(size: 10.5, weight: .semibold))
                            .lineLimit(1)
                            .foregroundColor(.indigo)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3.5)
                            .background(Color.indigo.opacity(0.12))
                            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                    .layoutPriority(1)
                }
                
                // Stop Task Button
                Button(action: {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if item.isDaemon == true || settings.confirmBeforeStop {
                        pendingStopTask = item
                    } else {
                        onStop(item)
                    }
                }) {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.red.opacity(0.9))
                }
                .buttonStyle(.plain)
                .fixedSize()
                .layoutPriority(2)
                .accessibilityLabel("终止任务")
                .help("终止任务")
            }
            
            // Terminal-style command block (only when an actual shell command exists)
            if let cleanCmd {
                VStack(alignment: .leading, spacing: 4) {
                    Text(highlightCommand(cleanCmd))
                        .font(.system(size: 11, design: .monospaced))
                        .lineLimit(isCmdExpanded ? nil : 3)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .environment(\.layoutDirection, .leftToRight)
                    
                    if isLong {
                        Button(action: {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                if isCmdExpanded {
                                    expandedCommandIds.remove(item.id)
                                } else {
                                    expandedCommandIds.insert(item.id)
                                }
                            }
                        }) {
                            HStack(spacing: 2) {
                                Text(isCmdExpanded ? String(localized: "收起") : String(localized: "展开完整命令"))
                                    .font(.system(size: 10, weight: .medium))
                                Image(systemName: isCmdExpanded ? "chevron.up" : "chevron.down")
                                    .font(.system(size: 8, weight: .bold))
                            }
                            .foregroundColor(.accentColor)
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 2)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(uiColor: .tertiarySystemFill).opacity(0.8))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay(alignment: .topTrailing) {
                    if isCopied {
                        HStack(spacing: 3) {
                            Image(systemName: "checkmark")
                                .font(.system(size: 9, weight: .bold))
                            Text("已复制")
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .foregroundColor(.white)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2.5)
                        .background(Color.green.opacity(0.9))
                        .clipShape(Capsule())
                        .padding(4)
                        .transition(.opacity.combined(with: .scale(scale: 0.9)))
                    }
                }
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .onLongPressGesture(minimumDuration: 0.4) {
                    copyCommand(cleanCmd, id: item.id)
                }
                .contextMenu {
                    Button {
                        copyCommand(cleanCmd, id: item.id)
                    } label: {
                        Label("复制完整命令", systemImage: "doc.on.doc")
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func isCommandLong(_ cmd: String) -> Bool {
        return cmd.count > 100 || cmd.components(separatedBy: "\n").count > 3
    }

    private func copyCommand(_ cmd: String, id: String) {
        UIPasteboard.general.string = cmd
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedCommandId = id
        Task {
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            if copiedCommandId == id {
                copiedCommandId = nil
            }
        }
    }

    private func highlightCommand(_ command: String) -> AttributedString {
        var result = AttributedString("$ ")
        result.foregroundColor = Color.green.opacity(0.8)
        result.font = .system(size: 11, weight: .bold, design: .monospaced)

        let parts = command.components(separatedBy: " ")
        var isFirstWord = true
        for (idx, part) in parts.enumerated() {
            if idx > 0 {
                result.append(AttributedString(" "))
            }
            var attrPart = AttributedString(part)
            attrPart.font = .system(size: 11, design: .monospaced)
            if part.hasPrefix("-") {
                attrPart.foregroundColor = Color.orange
            } else if part == "&&" || part == "||" || part == "|" || part == ";" {
                attrPart.foregroundColor = Color.indigo
                isFirstWord = true
            } else if isFirstWord && !part.isEmpty {
                attrPart.foregroundColor = Color.accentColor
                attrPart.font = .system(size: 11, weight: .semibold, design: .monospaced)
                isFirstWord = false
            } else {
                attrPart.foregroundColor = Color.primary.opacity(0.85)
            }
            result.append(attrPart)
        }
        return result
    }
}

@MainActor
@Observable
private final class TerminalStreamSession {
    var terminals: [TerminalItem] = []
    var selectedTerminalId: String = ""
    var liveTitle: String? = nil
    var outputText: String = ""
    var isConnected = false
    var errorText: String? = nil

    private var wsTask: GatewayWebSocketTask?
    private var connectionGeneration: UInt64 = 0

    func refreshTerminals() async {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        if let list = try? await APIClient.shared.listTerminals(baseURL: gwUrl) {
            terminals = list
            if selectedTerminalId.isEmpty || !list.contains(where: { $0.effectiveId == selectedTerminalId }) {
                if let first = list.first {
                    connect(terminalId: first.effectiveId)
                }
            }
        }
    }

    func connect(terminalId: String) {
        disconnect()
        selectedTerminalId = terminalId
        errorText = nil
        guard !terminalId.isEmpty, let gwUrl = AppSettings.shared.gatewayURL else { return }
        let q = APIClient.encodeQueryValue(terminalId)
        guard let req = APIClient.shared.authorizedWebSocketRequest(pathAndQuery: "gateway/terminal/stream?terminalId=\(q)", baseURL: gwUrl) else { return }
        let gen = connectionGeneration
        let ws = GatewayWebSocketTask(request: req)
        wsTask = ws
        isConnected = true
        liveTitle = nil
        outputText = ""
        ws.resume()
        receiveNext(task: ws, generation: gen)
    }

    func disconnect() {
        connectionGeneration &+= 1
        isConnected = false
        wsTask?.cancel()
        wsTask = nil
    }

    func sendInput(_ input: String, cascadeId: String) {
        let tid = selectedTerminalId
        guard !tid.isEmpty, let gwUrl = AppSettings.shared.gatewayURL else { return }
        Task {
            try? await APIClient.shared.sendTerminalInput(terminalId: tid, input: input, conversationId: cascadeId, baseURL: gwUrl)
        }
    }

    private func receiveNext(task ws: GatewayWebSocketTask, generation gen: UInt64) {
        guard isConnected, wsTask === ws, connectionGeneration == gen else { return }
        ws.receive { [weak self, weak ws] result in
            Task { @MainActor [weak self, weak ws] in
                guard let self, let ws, self.isConnected, self.wsTask === ws, self.connectionGeneration == gen else { return }
                switch result {
                case .success(let msg):
                    if case .string(let str) = msg {
                        self.appendOutput(str)
                    } else if case .data(let data) = msg, let str = String(data: data, encoding: .utf8) {
                        self.appendOutput(str)
                    }
                    self.receiveNext(task: ws, generation: gen)
                case .failure(let err):
                    self.errorText = err.localizedDescription
                    self.isConnected = false
                }
            }
        }
    }

    private func appendOutput(_ raw: String) {
        var chunk = raw
        if let data = raw.data(using: .utf8),
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            if let typeStr = obj["type"] as? String, typeStr == "title" {
                if let title = (obj["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !title.isEmpty {
                    liveTitle = title
                }
                return
            }
            if let title = ((obj["displayTitle"] as? String) ?? (obj["windowTitle"] as? String))?.trimmingCharacters(in: .whitespacesAndNewlines), !title.isEmpty {
                liveTitle = title
            }
            chunk = (obj["data"] as? String) ?? (obj["output"] as? String) ?? (obj["text"] as? String) ?? raw
        }
        outputText.append(chunk)
        if outputText.count > 12000 {
            outputText = String(outputText.suffix(12000))
        }
    }
}

struct InteractiveTerminalPanelView: View {
    let cascadeId: String
    @State private var session = TerminalStreamSession()
    @State private var commandInput = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Text("交互终端")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(.indigo)

                if !session.terminals.isEmpty {
                    Menu {
                        ForEach(session.terminals) { t in
                            Button(t.displayTitle) {
                                session.connect(terminalId: t.effectiveId)
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Text(session.liveTitle ?? session.terminals.first(where: { $0.effectiveId == session.selectedTerminalId })?.displayTitle ?? String(localized: "选择终端"))
                                .font(.system(size: 11, design: .monospaced))
                                .lineLimit(1)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 9))
                        }
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Capsule())
                    }
                }

                Spacer()

                Button {
                    Task { await session.refreshTerminals() }
                } label: {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                }
                .buttonStyle(.plain)
            }

            ScrollView {
                Text(session.outputText.isEmpty ? (session.terminals.isEmpty ? String(localized: "暂无活动终端输出") : String(localized: "等待终端输出...")) : session.outputText)
                    .font(.system(size: 10.5, design: .monospaced))
                    .foregroundColor(.primary.opacity(0.9))
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .textSelection(.enabled)
            }
            .environment(\.layoutDirection, .leftToRight)
            .frame(maxHeight: 130)
            .padding(8)
            .background(Color(uiColor: .tertiarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            HStack(spacing: 6) {
                quickKey("y", send: "y\n")
                quickKey("n", send: "n\n")
                quickKey("Enter", send: "\n")
                quickKey("Ctrl+C", send: "\u{0003}")
            }

            HStack(spacing: 6) {
                TextField("向终端发送输入...", text: $commandInput)
                    .font(.system(size: 12, design: .monospaced))
                    .environment(\.layoutDirection, .leftToRight)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .padding(.horizontal, 8)
                    .padding(.vertical, 6)
                    .background(Color(uiColor: .tertiarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .onSubmit { submitLine() }

                Button("发送") { submitLine() }
                    .font(.system(size: 11.5, weight: .semibold))
                    .buttonStyle(.borderedProminent)
                    .tint(.indigo)
                    .disabled(session.selectedTerminalId.isEmpty)
            }
        }
        .padding(8)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .task { await session.refreshTerminals() }
        .onDisappear { session.disconnect() }
    }

    private func quickKey(_ label: String, send: String) -> some View {
        Button(label) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            session.sendInput(send, cascadeId: cascadeId)
        }
        .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(Color(uiColor: .tertiarySystemFill))
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        .buttonStyle(.plain)
        .disabled(session.selectedTerminalId.isEmpty)
    }

    private func submitLine() {
        let txt = commandInput
        commandInput = ""
        session.sendInput(txt + "\n", cascadeId: cascadeId)
    }
}

// MARK: - Web-Aligned Top-Right Collapsible Overview Floating Hub (概览)

public struct OverviewSidecarLinkItem: Identifiable, Equatable, Sendable {
    public let id: String
    public let sidecarId: String
    public let label: String
    public let urlString: String
    public let displayPath: String

    public init(id: String, sidecarId: String, label: String, urlString: String, displayPath: String) {
        self.id = id
        self.sidecarId = sidecarId
        self.label = label
        self.urlString = urlString
        self.displayPath = displayPath
    }
}

public struct ChatActivityFloatingHubView: View {
    @Binding public var isExpanded: Bool
    public let showCollapsedPill: Bool
    public let cascadeId: String
    public let isDraftConversation: Bool
    public let runningTasks: [RunningTaskItem]
    public let globalBackgroundTasksCount: Int
    public let subagents: [SubagentItem]
    public let sideQuestions: [SideQuestionCardItem]
    public let deliverables: [ArtifactItem]
    public let sidecarLinks: [OverviewSidecarLinkItem]
    public let devPreviewLinks: [OverviewDevPreviewItem]
    public let isSwarmActive: Bool
    public let swarmWorkingCount: Int
    public let swarmTotalCount: Int
    public let swarmAttentionCount: Int
    public let isSwarmBannerVisible: Bool
    public let onToggleSwarmBanner: (@MainActor @Sendable () -> Void)?
    public let permissionCompactLabel: String
    public let effectivePermissionMode: String
    public let isPermissionOverridden: Bool
    public let globalPermissionMode: String
    public let showSandboxLabels: Bool
    public let cachedChangesData: CascadeChangesResponse?
    public let messageCount: Int
    public let canStopSubagents: Bool
    public let maxAvailableHeight: CGFloat

    public let onOpenReview: @MainActor @Sendable () -> Void
    public let onOpenWorkspaceFiles: @MainActor @Sendable () -> Void
    public let onOpenGitCommit: @MainActor @Sendable () -> Void
    public let onOpenPluginsCenter: @MainActor @Sendable () -> Void
    public let onOpenBackgroundTasksCenter: @MainActor @Sendable () -> Void
    public let onOpenSwarm: @MainActor @Sendable () -> Void
    public let onStartSideQuestion: @MainActor @Sendable () -> Void
    public let onOpenSideQuestion: @MainActor @Sendable (String) -> Void
    public let onOpenDeliverableURI: @MainActor @Sendable (String) -> Void
    public let onOpenSidecarLink: @MainActor @Sendable (OverviewSidecarLinkItem) -> Void
    public let onOpenDevPreview: @MainActor @Sendable (OverviewDevPreviewItem) -> Void
    public let onSelectPermissionMode: @MainActor @Sendable (String) -> Void
    public let onStopTask: @MainActor @Sendable (RunningTaskItem) -> Void
    public let onSendTaskToBackground: (@MainActor @Sendable (RunningTaskItem) -> Void)?
    public let onStopSubagent: @MainActor @Sendable (SubagentItem) -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var showTerminalPanel: Bool = false
    @State private var isSubagentsCollapsed: Bool = true
    @State private var userToggledSubagents: Bool = false
    @State private var subagentCategory: SubagentListCategory = .running
    @State private var userSelectedSubagentCategory: Bool = false
    @State private var subagentVisibleLimit: Int = SubagentListPartitionPolicy.initialPageSize
    @State private var isSideQuestionsCollapsed: Bool = false
    @State private var isTasksCollapsed: Bool = false
    @State private var isDeliverablesCollapsed: Bool = false
    @State private var isSidecarPanelsCollapsed: Bool = false
    @State private var isDevPreviewCollapsed: Bool = false
    @State private var expandedCommandIds: Set<String> = []
    @State private var copiedCommandId: String? = nil
    @State private var pendingStopTask: RunningTaskItem? = nil
    @State private var pendingStopSubagent: SubagentItem? = nil
    @State private var translatedLabels: [String: String] = [:]
    @State private var liveDiffStats: (files: Int, additions: Int, deletions: Int)? = nil
    @State private var lastDiffFetchedForKey: String = ""

    public init(
        isExpanded: Binding<Bool>,
        showCollapsedPill: Bool = true,
        cascadeId: String,
        isDraftConversation: Bool = false,
        runningTasks: [RunningTaskItem],
        globalBackgroundTasksCount: Int = 0,
        subagents: [SubagentItem],
        sideQuestions: [SideQuestionCardItem] = [],
        deliverables: [ArtifactItem] = [],
        sidecarLinks: [OverviewSidecarLinkItem] = [],
        devPreviewLinks: [OverviewDevPreviewItem] = [],
        isSwarmActive: Bool = false,
        swarmWorkingCount: Int = 0,
        swarmTotalCount: Int = 0,
        swarmAttentionCount: Int = 0,
        isSwarmBannerVisible: Bool = true,
        onToggleSwarmBanner: (@MainActor @Sendable () -> Void)? = nil,
        permissionCompactLabel: String = "",
        effectivePermissionMode: String = "auto",
        isPermissionOverridden: Bool = false,
        globalPermissionMode: String = "auto",
        showSandboxLabels: Bool = true,
        cachedChangesData: CascadeChangesResponse? = nil,
        messageCount: Int = 0,
        canStopSubagents: Bool = true,
        maxAvailableHeight: CGFloat = 480,
        onOpenReview: @escaping @MainActor @Sendable () -> Void = {},
        onOpenWorkspaceFiles: @escaping @MainActor @Sendable () -> Void = {},
        onOpenGitCommit: @escaping @MainActor @Sendable () -> Void = {},
        onOpenPluginsCenter: @escaping @MainActor @Sendable () -> Void = {},
        onOpenBackgroundTasksCenter: @escaping @MainActor @Sendable () -> Void = {},
        onOpenSwarm: @escaping @MainActor @Sendable () -> Void = {},
        onStartSideQuestion: @escaping @MainActor @Sendable () -> Void = {},
        onOpenSideQuestion: @escaping @MainActor @Sendable (String) -> Void = { _ in },
        onOpenDeliverableURI: @escaping @MainActor @Sendable (String) -> Void = { _ in },
        onOpenSidecarLink: @escaping @MainActor @Sendable (OverviewSidecarLinkItem) -> Void = { _ in },
        onOpenDevPreview: @escaping @MainActor @Sendable (OverviewDevPreviewItem) -> Void = { _ in },
        onSelectPermissionMode: @escaping @MainActor @Sendable (String) -> Void = { _ in },
        onStopTask: @escaping @MainActor @Sendable (RunningTaskItem) -> Void,
        onSendTaskToBackground: (@MainActor @Sendable (RunningTaskItem) -> Void)? = nil,
        onStopSubagent: @escaping @MainActor @Sendable (SubagentItem) -> Void
    ) {
        self._isExpanded = isExpanded
        self.showCollapsedPill = showCollapsedPill
        self.cascadeId = cascadeId
        self.isDraftConversation = isDraftConversation
        self.runningTasks = runningTasks
        self.globalBackgroundTasksCount = globalBackgroundTasksCount
        self.subagents = subagents
        self.sideQuestions = sideQuestions
        self.deliverables = deliverables
        self.sidecarLinks = sidecarLinks
        self.devPreviewLinks = devPreviewLinks
        self.isSwarmActive = isSwarmActive
        self.swarmWorkingCount = swarmWorkingCount
        self.swarmTotalCount = swarmTotalCount
        self.swarmAttentionCount = swarmAttentionCount
        self.isSwarmBannerVisible = isSwarmBannerVisible
        self.onToggleSwarmBanner = onToggleSwarmBanner
        self.permissionCompactLabel = permissionCompactLabel
        self.effectivePermissionMode = effectivePermissionMode
        self.isPermissionOverridden = isPermissionOverridden
        self.globalPermissionMode = globalPermissionMode
        self.showSandboxLabels = showSandboxLabels
        self.cachedChangesData = cachedChangesData
        self.messageCount = messageCount
        self.canStopSubagents = canStopSubagents
        self.maxAvailableHeight = maxAvailableHeight
        self.onOpenReview = onOpenReview
        self.onOpenWorkspaceFiles = onOpenWorkspaceFiles
        self.onOpenGitCommit = onOpenGitCommit
        self.onOpenPluginsCenter = onOpenPluginsCenter
        self.onOpenBackgroundTasksCenter = onOpenBackgroundTasksCenter
        self.onOpenSwarm = onOpenSwarm
        self.onStartSideQuestion = onStartSideQuestion
        self.onOpenSideQuestion = onOpenSideQuestion
        self.onOpenDeliverableURI = onOpenDeliverableURI
        self.onOpenSidecarLink = onOpenSidecarLink
        self.onOpenDevPreview = onOpenDevPreview
        self.onSelectPermissionMode = onSelectPermissionMode
        self.onStopTask = onStopTask
        self.onSendTaskToBackground = onSendTaskToBackground
        self.onStopSubagent = onStopSubagent
        let hasRunning = subagents.contains(where: \.isRunning)
        self._isSubagentsCollapsed = State(initialValue: !hasRunning)
        self._subagentCategory = State(initialValue: hasRunning ? .running : .finished)
    }

    private var subagentPartition: SubagentListPartitionPolicy.PartitionResult {
        let entries = subagents.enumerated().map { idx, item in
            SubagentListPartitionPolicy.Entry(
                id: item.id,
                isRunning: item.isRunning,
                isWaiting: item.isWaiting,
                stepIndex: item.stepIndex,
                originalIndex: idx
            )
        }
        return SubagentListPartitionPolicy.partition(entries)
    }

    private var runningSubagents: [SubagentItem] {
        subagentPartition.runningIndices.map { subagents[$0] }
    }

    private var finishedSubagents: [SubagentItem] {
        subagentPartition.finishedIndices.map { subagents[$0] }
    }

    private var effectiveSubagentCategory: SubagentListCategory {
        SubagentListPartitionPolicy.resolveCategory(
            current: subagentCategory,
            userSelected: userSelectedSubagentCategory,
            runningCount: runningSubagents.count,
            finishedCount: finishedSubagents.count
        )
    }

    private var activeCategorySubagents: [SubagentItem] {
        switch effectiveSubagentCategory {
        case .running: return runningSubagents
        case .finished: return finishedSubagents
        }
    }

    private var visibleSubagents: [SubagentItem] {
        let list = activeCategorySubagents
        let cap = SubagentListPartitionPolicy.visibleCount(total: list.count, limit: subagentVisibleLimit)
        return Array(list.prefix(cap))
    }

    private var hasHiddenLiveSwarm: Bool {
        isSwarmActive && !isSwarmBannerVisible && (swarmWorkingCount > 0 || swarmAttentionCount > 0)
    }

    private var hasLiveCollapsedIndicator: Bool {
        showCollapsedPill && (!runningTasks.isEmpty || !runningSubagents.isEmpty || hasHiddenLiveSwarm)
    }

    private var shouldRenderContainer: Bool {
        isExpanded || hasLiveCollapsedIndicator
    }

    private var effectiveDiffStats: (files: Int, additions: Int, deletions: Int)? {
        if let d = cachedChangesData {
            return (d.files.count, d.additions, d.deletions)
        }
        return liveDiffStats
    }

    private var totalBackgroundTaskBadgeCount: Int {
        max(runningTasks.count, globalBackgroundTasksCount)
    }

    private var collapsedSummaryText: String {
        let taskCount = runningTasks.count
        let activeSubCount = runningSubagents.count
        if taskCount == 0 && activeSubCount == 0 && hasHiddenLiveSwarm {
            if swarmAttentionCount > 0 {
                return "\(String(localized: "蜂群协作")) · !\(swarmAttentionCount)"
            }
            return "\(String(localized: "蜂群协作")) \(swarmWorkingCount)/\(swarmTotalCount)"
        }
        switch AppUILanguage.current {
        case .zhHans:
            if taskCount > 0 && activeSubCount > 0 {
                return "终端 \(taskCount) · 子智能体 \(activeSubCount)"
            }
            if taskCount > 0 {
                return "终端运行 \(taskCount)"
            }
            return "子智能体 \(activeSubCount)"
        case .zhHant:
            if taskCount > 0 && activeSubCount > 0 {
                return "終端 \(taskCount) · 子智慧體 \(activeSubCount)"
            }
            if taskCount > 0 {
                return "終端執行 \(taskCount)"
            }
            return "子智慧體 \(activeSubCount)"
        case .ja:
            if taskCount > 0 && activeSubCount > 0 {
                return "ターミナル \(taskCount) · サブAgent \(activeSubCount)"
            }
            if taskCount > 0 {
                return "ターミナル \(taskCount)"
            }
            return "サブAgent \(activeSubCount)"
        case .tr:
            if taskCount > 0 && activeSubCount > 0 {
                return "Görev \(taskCount) · Ajan \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Görev \(taskCount)"
            }
            return "Alt Ajan \(activeSubCount)"
        case .vi:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tác vụ \(taskCount) · Agent \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tác vụ \(taskCount)"
            }
            return "Subagent \(activeSubCount)"
        case .ko:
            if taskCount > 0 && activeSubCount > 0 {
                return "작업 \(taskCount) · 에이전트 \(activeSubCount)"
            }
            if taskCount > 0 {
                return "작업 \(taskCount)"
            }
            return "서브에이전트 \(activeSubCount)"
        case .ptBR:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tarefas \(taskCount) · Agentes \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tarefas \(taskCount)"
            }
            return "Subagentes \(activeSubCount)"
        case .ru:
            if taskCount > 0 && activeSubCount > 0 {
                return "Задачи \(taskCount) · Агенты \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Задачи \(taskCount)"
            }
            return "Субагенты \(activeSubCount)"
        case .es:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tareas \(taskCount) · Agentes \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tareas \(taskCount)"
            }
            return "Subagentes \(activeSubCount)"
        case .de:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tasks \(taskCount) · Agenten \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tasks \(taskCount)"
            }
            return "Subagenten \(activeSubCount)"
        case .fr:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tâches \(taskCount) · Agents \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tâches \(taskCount)"
            }
            return "Sous-agents \(activeSubCount)"
        case .id:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tugas \(taskCount) · Agen \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tugas \(taskCount)"
            }
            return "Subagent \(activeSubCount)"
        case .th:
            if taskCount > 0 && activeSubCount > 0 {
                return "งาน \(taskCount) · เอเจนต์ \(activeSubCount)"
            }
            if taskCount > 0 {
                return "งาน \(taskCount)"
            }
            return "Subagent \(activeSubCount)"
        case .it:
            if taskCount > 0 && activeSubCount > 0 {
                return "Attività \(taskCount) · Agenti \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Attività \(taskCount)"
            }
            return "Subagent \(activeSubCount)"
        case .pl:
            if taskCount > 0 && activeSubCount > 0 {
                return "Zadania \(taskCount) · Agenci \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Zadania \(taskCount)"
            }
            return "Subagenci \(activeSubCount)"
        case .ar:
            if taskCount > 0 && activeSubCount > 0 {
                return "المهام \(taskCount) · الوكلاء \(activeSubCount)"
            }
            if taskCount > 0 {
                return "المهام \(taskCount)"
            }
            return "الوكلاء \(activeSubCount)"
        case .uk:
            if taskCount > 0 && activeSubCount > 0 {
                return "Завдання \(taskCount) · Агенти \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Завдання \(taskCount)"
            }
            return "Агенти \(activeSubCount)"
        case .he:
            if taskCount > 0 && activeSubCount > 0 {
                return "משימות \(taskCount) · סוכנים \(activeSubCount)"
            }
            if taskCount > 0 {
                return "משימות \(taskCount)"
            }
            return "סוכנים \(activeSubCount)"
        case .ms:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tugas \(taskCount) · Ejen \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tugas \(taskCount)"
            }
            return "Ejen \(activeSubCount)"
        case .en:
            if taskCount > 0 && activeSubCount > 0 {
                return "Tasks \(taskCount) · Agents \(activeSubCount)"
            }
            if taskCount > 0 {
                return "Tasks \(taskCount)"
            }
            return "Subagents \(activeSubCount)"
        }
    }

    private var labelTranslationSignature: String {
        let taskTitles = runningTasks.compactMap { $0.toolSummary }.joined(separator: "|")
        let subRoles = (isExpanded && !isSubagentsCollapsed)
            ? visibleSubagents.map(\.displayName).joined(separator: "|")
            : ""
        let artTitles = isExpanded ? deliverables.map(\.title).joined(separator: "|") : ""
        let btwTitles = isExpanded ? sideQuestions.compactMap { $0.title ?? $0.question }.joined(separator: "|") : ""
        return "\(cascadeId)#\(isExpanded)#\(isSubagentsCollapsed)#\(effectiveSubagentCategory.rawValue)#\(subagentVisibleLimit)#\(AIAssistManager.shared.isLiveStatusTranslateActive)#\(taskTitles)#\(subRoles)#\(artTitles)#\(btwTitles)"
    }

    private var diffFetchSignature: String {
        "\(cascadeId)#\(isExpanded)#\(messageCount)"
    }

    public var body: some View {
        if shouldRenderContainer {
            ZStack(alignment: .topTrailing) {
                if isExpanded {
                    Color.black.opacity(0.001)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .contentShape(Rectangle())
                        .onTapGesture {
                            withAnimation(.spring(response: 0.26, dampingFraction: 0.88)) {
                                isExpanded = false
                            }
                        }
                }

                Group {
                    if isExpanded {
                        expandedPanel
                            .transition(
                                .asymmetric(
                                    insertion: .scale(scale: 0.92, anchor: .topTrailing).combined(with: .opacity),
                                    removal: .scale(scale: 0.95, anchor: .topTrailing).combined(with: .opacity)
                                )
                            )
                    } else if hasLiveCollapsedIndicator {
                        collapsedPill
                            .transition(.scale(scale: 0.92, anchor: .topTrailing).combined(with: .opacity))
                    }
                }
                .padding(.top, 8)
                .padding(.trailing, 12)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
            .onChange(of: cascadeId) { _, _ in
                isExpanded = false
                showTerminalPanel = false
                userToggledSubagents = false
                let hasRunning = !runningSubagents.isEmpty
                isSubagentsCollapsed = !hasRunning
                userSelectedSubagentCategory = false
                subagentCategory = hasRunning ? .running : .finished
                subagentVisibleLimit = SubagentListPartitionPolicy.initialPageSize
                expandedCommandIds.removeAll()
                liveDiffStats = nil
                lastDiffFetchedForKey = ""
            }
            .onChange(of: runningSubagents.isEmpty) { _, isEmpty in
                if !userToggledSubagents {
                    isSubagentsCollapsed = isEmpty
                }
                if !userSelectedSubagentCategory {
                    subagentCategory = isEmpty ? .finished : .running
                    subagentVisibleLimit = SubagentListPartitionPolicy.initialPageSize
                }
            }
            .onChange(of: isExpanded) { _, expanded in
                if expanded && !userToggledSubagents {
                    isSubagentsCollapsed = runningSubagents.isEmpty
                }
            }
            .task(id: labelTranslationSignature) {
                await translateLabelsIfNeeded()
            }
            .task(id: diffFetchSignature) {
                await refreshDiffStatsIfNeeded()
            }
            .confirmationDialog(
                pendingStopTask?.isDaemon == true ? String(localized: "停止常驻服务？") : String(localized: "停止后台任务？"),
                isPresented: Binding(
                    get: { pendingStopTask != nil },
                    set: { if !$0 { pendingStopTask = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingStopTask
            ) { item in
                Button(item.isDaemon == true ? String(localized: "停止服务") : String(localized: "确认停止"), role: .destructive) {
                    onStopTask(item)
                    pendingStopTask = nil
                }
                Button("取消", role: .cancel) {
                    pendingStopTask = nil
                }
            } message: { item in
                let title = resolvedLabel(item.toolSummary ?? item.toolAction ?? ToolLocalization.localizedName(for: item.toolName))
                if item.isDaemon == true {
                    Text("「\(title)」为常驻服务任务，终止后对应本地端口或开发服务将下线。")
                } else {
                    Text("确定要终止「\(title)」吗？")
                }
            }
            .confirmationDialog(
                "关停子代理？",
                isPresented: Binding(
                    get: { pendingStopSubagent != nil },
                    set: { if !$0 { pendingStopSubagent = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingStopSubagent
            ) { item in
                Button("关停「\(resolvedLabel(item.displayName))」", role: .destructive) {
                    onStopSubagent(item)
                    pendingStopSubagent = nil
                }
                Button("取消", role: .cancel) {
                    pendingStopSubagent = nil
                }
            } message: { _ in
                Text("它正在进行的工作会被中断，已完成的内容会保留。")
            }
        }
    }

    private var collapsedPill: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                isExpanded = true
            }
        } label: {
            HStack(spacing: 6) {
                StepPlanDotSpinner(size: 12)
                Text(collapsedSummaryText)
                    .font(.system(size: 12, weight: .semibold).monospacedDigit())
                    .foregroundColor(.primary)
                    .lineLimit(1)
                Image(systemName: "chevron.down")
                    .font(.system(size: 9.5, weight: .bold))
                    .foregroundColor(.secondary)
            }
            .padding(.horizontal, 11)
            .frame(height: 30)
            .background(
                ZStack {
                    Capsule().fill(.ultraThinMaterial)
                    Capsule().fill(Color(uiColor: .secondarySystemGroupedBackground).opacity(colorScheme == .dark ? 0.84 : 0.90))
                }
            )
            .overlay(
                Capsule()
                    .strokeBorder(Color.primary.opacity(colorScheme == .dark ? 0.14 : 0.09), lineWidth: 0.8)
            )
            .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.28 : 0.10), radius: 8, x: 0, y: 3)
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(collapsedSummaryText)
    }

    private var expandedPanel: some View {
        let maxCardHeight = min(max(260, maxAvailableHeight - 16), 520)
        return VStack(alignment: .leading, spacing: 0) {
            // 1. Header: 概览 + Permission Quick Menu + Collapse Button
            HStack(spacing: 8) {
                Text(String(localized: "概览"))
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.secondary)

                Spacer()

                if !permissionCompactLabel.isEmpty {
                    permissionQuickMenu
                }

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.spring(response: 0.26, dampingFraction: 0.88)) {
                        isExpanded = false
                    }
                } label: {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.secondary)
                        .frame(width: 24, height: 24)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "收起概览"))
            }
            .padding(.horizontal, 14)
            .padding(.top, 11)
            .padding(.bottom, 9)

            Divider().opacity(0.35)

            ScrollView(.vertical, showsIndicators: true) {
                VStack(alignment: .leading, spacing: 0) {
                    // 2. Primary Web Overview Quick Actions (审核 / 文件 / 终端 / 插件)
                    VStack(alignment: .leading, spacing: 2) {
                        reviewQuickRow
                        workspaceFilesQuickRow
                        terminalQuickRow
                        if showTerminalPanel && !isDraftConversation {
                            InteractiveTerminalPanelView(cascadeId: cascadeId)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 6)
                        }
                        pluginsCenterQuickRow
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 6)

                    // 3. Swarm Section (when conversation has a swarm)
                    if isSwarmActive {
                        let swarmLive = swarmWorkingCount > 0 || swarmAttentionCount > 0
                        let hasAttention = swarmAttentionCount > 0
                        Divider().opacity(0.4)
                        HStack(spacing: 8) {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onOpenSwarm()
                            } label: {
                                HStack(spacing: 7) {
                                    Image(systemName: "hexagon.fill")
                                        .font(.system(size: 12.5, weight: .medium))
                                        .foregroundColor(hasAttention ? .orange : (swarmLive ? .indigo : .secondary))
                                        .frame(width: 20)
                                    Text(String(localized: "蜂群协作"))
                                        .font(.system(size: 13, weight: .medium))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                    if hasAttention {
                                        Text("!\(swarmAttentionCount)")
                                            .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                                            .foregroundColor(.orange)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color.orange.opacity(0.14))
                                            .clipShape(Capsule())
                                    } else if swarmLive && swarmTotalCount > 0 {
                                        Text("\(swarmWorkingCount)/\(swarmTotalCount)")
                                            .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color.indigo.opacity(0.12))
                                            .clipShape(Capsule())
                                    } else {
                                        let idleText = swarmTotalCount > 0
                                            ? "\(String(localized: "已静默")) · \(swarmTotalCount)"
                                            : String(localized: "已静默")
                                        Text(idleText)
                                            .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                                            .foregroundColor(.secondary)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color(uiColor: .tertiarySystemFill))
                                            .clipShape(Capsule())
                                            .lineLimit(1)
                                    }
                                    Spacer(minLength: 4)
                                }
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)

                            if let onToggleSwarmBanner {
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    onToggleSwarmBanner()
                                } label: {
                                    HStack(spacing: 3) {
                                        Image(systemName: isSwarmBannerVisible ? "eye.slash" : "eye")
                                            .font(.system(size: 10.5, weight: .semibold))
                                        Text(isSwarmBannerVisible ? String(localized: "藏横幅") : String(localized: "显横幅"))
                                            .font(.system(size: 10.5, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                    .foregroundColor(isSwarmBannerVisible ? .secondary : .indigo)
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 4)
                                    .background(isSwarmBannerVisible ? Color(uiColor: .tertiarySystemFill) : Color.indigo.opacity(0.12))
                                    .clipShape(Capsule())
                                    .fixedSize(horizontal: true, vertical: false)
                                }
                                .buttonStyle(.plain)
                            }

                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onOpenSwarm()
                            } label: {
                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.secondary.opacity(0.65))
                                    .frame(width: 18, height: 24)
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 3.5. Plugin Sidecar Panels Section (插件面板)
                    if !sidecarLinks.isEmpty {
                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            collapsibleSectionHeader(
                                title: String(localized: "插件面板"),
                                count: sidecarLinks.count,
                                isCollapsed: $isSidecarPanelsCollapsed
                            )
                            if !isSidecarPanelsCollapsed {
                                VStack(alignment: .leading, spacing: 2) {
                                    ForEach(sidecarLinks) { item in
                                        hubSidecarLinkRow(item)
                                    }
                                }
                                .padding(.top, 2)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 3.6. Local Dev Preview Section (本地预览)
                    if !devPreviewLinks.isEmpty {
                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            collapsibleSectionHeader(
                                title: String(localized: "本地预览"),
                                count: devPreviewLinks.count,
                                isCollapsed: $isDevPreviewCollapsed
                            )
                            if !isDevPreviewCollapsed {
                                VStack(alignment: .leading, spacing: 2) {
                                    ForEach(devPreviewLinks) { item in
                                        hubDevPreviewRow(item)
                                    }
                                }
                                .padding(.top, 2)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 4. Subagents Section (子智能体 · 运行中 / 已结束分类 + 懒加载分页)
                    if !subagents.isEmpty {
                        let runningList = runningSubagents
                        let finishedList = finishedSubagents
                        let activeCategory = effectiveSubagentCategory
                        let categoryItems = activeCategory == .running ? runningList : finishedList
                        let shownItems = Array(categoryItems.prefix(SubagentListPartitionPolicy.visibleCount(total: categoryItems.count, limit: subagentVisibleLimit)))
                        let remaining = SubagentListPartitionPolicy.remainingCount(total: categoryItems.count, limit: subagentVisibleLimit)

                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            collapsibleSectionHeader(
                                title: String(localized: "子智能体"),
                                count: subagents.count,
                                isCollapsed: $isSubagentsCollapsed,
                                onToggle: { userToggledSubagents = true }
                            )
                            if !isSubagentsCollapsed {
                                HStack(spacing: 6) {
                                    hubSubagentCategoryPill(
                                        category: .running,
                                        title: String(localized: "运行中"),
                                        count: runningList.count,
                                        isSelected: activeCategory == .running,
                                        showLiveDot: !runningList.isEmpty
                                    )
                                    hubSubagentCategoryPill(
                                        category: .finished,
                                        title: String(localized: "已结束"),
                                        count: finishedList.count,
                                        isSelected: activeCategory == .finished,
                                        showLiveDot: false
                                    )
                                    Spacer(minLength: 0)
                                }
                                .padding(.top, 1)

                                LazyVStack(alignment: .leading, spacing: 4) {
                                    ForEach(shownItems) { item in
                                        hubSubagentRow(item)
                                        if item.id != shownItems.last?.id {
                                            Divider().opacity(0.25)
                                        }
                                    }
                                }
                                .padding(.top, 2)

                                if remaining > 0 || subagentVisibleLimit > SubagentListPartitionPolicy.initialPageSize {
                                    HStack(spacing: 8) {
                                        if remaining > 0 {
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                subagentVisibleLimit = SubagentListPartitionPolicy.nextLimit(
                                                    current: subagentVisibleLimit,
                                                    total: categoryItems.count
                                                )
                                            } label: {
                                                Text("\(String(localized: "加载更多")) (\(remaining))")
                                                    .font(.system(size: 11, weight: .medium).monospacedDigit())
                                                    .foregroundColor(.indigo)
                                                    .padding(.horizontal, 9)
                                                    .padding(.vertical, 4)
                                                    .background(Color.indigo.opacity(0.11))
                                                    .clipShape(Capsule())
                                            }
                                            .buttonStyle(.plain)
                                        }
                                        if subagentVisibleLimit > SubagentListPartitionPolicy.initialPageSize {
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                subagentVisibleLimit = SubagentListPartitionPolicy.initialPageSize
                                            } label: {
                                                Text(String(localized: "收起"))
                                                    .font(.system(size: 11, weight: .medium))
                                                    .foregroundColor(.secondary)
                                                    .padding(.horizontal, 8)
                                                    .padding(.vertical, 4)
                                                    .background(Color(uiColor: .tertiarySystemFill))
                                                    .clipShape(Capsule())
                                            }
                                            .buttonStyle(.plain)
                                        }
                                        Spacer(minLength: 0)
                                    }
                                    .padding(.top, 4)
                                }
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 5. Side Questions Section (旁路提问)
                    if !isDraftConversation {
                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 6) {
                                Button {
                                    if !sideQuestions.isEmpty {
                                        withAnimation(.easeInOut(duration: 0.18)) {
                                            isSideQuestionsCollapsed.toggle()
                                        }
                                    } else {
                                        onStartSideQuestion()
                                    }
                                } label: {
                                    HStack(spacing: 6) {
                                        Text(String(localized: "旁路提问"))
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .foregroundColor(.secondary)
                                        if !sideQuestions.isEmpty {
                                            countCapsule(sideQuestions.count)
                                            Image(systemName: isSideQuestionsCollapsed ? "chevron.right" : "chevron.down")
                                                .flipsForRightToLeftLayoutDirection(true)
                                                .font(.system(size: 9.5, weight: .bold))
                                                .foregroundColor(.secondary.opacity(0.7))
                                        }
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)

                                Spacer()

                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    onStartSideQuestion()
                                } label: {
                                    HStack(spacing: 3) {
                                        Image(systemName: "plus")
                                            .font(.system(size: 10, weight: .bold))
                                        Text(String(localized: "新建"))
                                            .font(.system(size: 11, weight: .medium))
                                    }
                                    .foregroundColor(.accentColor)
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 3)
                                    .background(Color.accentColor.opacity(0.11))
                                    .clipShape(Capsule())
                                }
                                .buttonStyle(.plain)
                            }

                            if !sideQuestions.isEmpty && !isSideQuestionsCollapsed {
                                VStack(alignment: .leading, spacing: 4) {
                                    ForEach(sideQuestions) { sq in
                                        hubSideQuestionRow(sq)
                                        if sq.id != sideQuestions.last?.id {
                                            Divider().opacity(0.25)
                                        }
                                    }
                                }
                                .padding(.top, 2)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 6. Background Tasks Section (后台任务)
                    if !runningTasks.isEmpty || totalBackgroundTaskBadgeCount > 0 {
                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 6) {
                                Button {
                                    withAnimation(.easeInOut(duration: 0.18)) {
                                        isTasksCollapsed.toggle()
                                    }
                                } label: {
                                    HStack(spacing: 6) {
                                        Text(String(localized: "后台任务"))
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .foregroundColor(.secondary)
                                        countCapsule(totalBackgroundTaskBadgeCount)
                                        Image(systemName: isTasksCollapsed ? "chevron.right" : "chevron.down")
                                            .flipsForRightToLeftLayoutDirection(true)
                                            .font(.system(size: 9.5, weight: .bold))
                                            .foregroundColor(.secondary.opacity(0.7))
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)

                                Spacer()

                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    onOpenBackgroundTasksCenter()
                                } label: {
                                    HStack(spacing: 2) {
                                        Text(String(localized: "全部"))
                                            .font(.system(size: 11, weight: .medium))
                                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                            .font(.system(size: 9.5, weight: .semibold))
                                    }
                                    .foregroundColor(.secondary)
                                }
                                .buttonStyle(.plain)
                            }

                            if !isTasksCollapsed {
                                if !runningTasks.isEmpty {
                                    VStack(alignment: .leading, spacing: 6) {
                                        ForEach(runningTasks) { task in
                                            hubTaskRow(task)
                                            if task.id != runningTasks.last?.id {
                                                Divider().opacity(0.28)
                                            }
                                        }
                                    }
                                    .padding(.top, 2)
                                } else if globalBackgroundTasksCount > 0 {
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        onOpenBackgroundTasksCenter()
                                    } label: {
                                        HStack(spacing: 6) {
                                            Circle()
                                                .fill(Color.indigo)
                                                .frame(width: 6, height: 6)
                                            Text(String(localized: "工作区共有 \(globalBackgroundTasksCount) 个后台任务运行中", locale: AppUILanguage.westernDigitLocale))
                                                .font(.system(size: 12))
                                                .foregroundColor(.primary)
                                                .lineLimit(1)
                                            Spacer()
                                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                                .font(.system(size: 10, weight: .semibold))
                                                .foregroundColor(.secondary.opacity(0.6))
                                        }
                                        .padding(.vertical, 3)
                                        .contentShape(Rectangle())
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }

                    // 7. Deliverables / Artifacts Section (产物)
                    if !deliverables.isEmpty {
                        Divider().opacity(0.4)
                        VStack(alignment: .leading, spacing: 6) {
                            collapsibleSectionHeader(
                                title: String(localized: "产物"),
                                count: deliverables.count,
                                isCollapsed: $isDeliverablesCollapsed
                            )
                            if !isDeliverablesCollapsed {
                                VStack(alignment: .leading, spacing: 2) {
                                    ForEach(deliverables, id: \.uri) { art in
                                        hubDeliverableRow(art)
                                    }
                                }
                                .padding(.top, 2)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                    }
                }
            }
            .frame(maxHeight: maxCardHeight - 46)
        }
        .frame(width: min(340, UIScreen.main.bounds.width - 24))
        .fixedSize(horizontal: false, vertical: true)
        .background(
            ZStack {
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(.ultraThinMaterial)
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(Color(uiColor: .secondarySystemGroupedBackground).opacity(colorScheme == .dark ? 0.92 : 0.96))
            }
        )
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(Color.primary.opacity(colorScheme == .dark ? 0.14 : 0.08), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.38 : 0.14), radius: 18, x: 0, y: 8)
    }

    private var permissionQuickMenu: some View {
        let normalizedEffectiveMode = effectivePermissionMode == "default" ? "strict" : effectivePermissionMode
        let isTurbo = normalizedEffectiveMode == "turbo"
        let globalCompact = PermissionStateResponse.compactChipLabel(forMode: globalPermissionMode)
        return Menu {
            Button {
                onSelectPermissionMode("inherit")
            } label: {
                Label(
                    String(localized: "跟随全局默认 (\(globalCompact))"),
                    systemImage: !isPermissionOverridden ? "checkmark" : "arrow.triangle.branch"
                )
            }
            Button {
                onSelectPermissionMode("strict")
            } label: {
                Label(
                    PermissionStateResponse.localizedLabel(forMode: "strict", showSandbox: showSandboxLabels),
                    systemImage: (isPermissionOverridden && normalizedEffectiveMode == "strict") ? "checkmark" : "lock.shield"
                )
            }
            Button {
                onSelectPermissionMode("auto")
            } label: {
                Label(
                    PermissionStateResponse.localizedLabel(forMode: "auto", showSandbox: showSandboxLabels),
                    systemImage: (isPermissionOverridden && normalizedEffectiveMode == "auto") ? "checkmark" : "sparkles"
                )
            }
            Button {
                onSelectPermissionMode("turbo")
            } label: {
                Label(
                    PermissionStateResponse.localizedLabel(forMode: "turbo", showSandbox: showSandboxLabels),
                    systemImage: (isPermissionOverridden && normalizedEffectiveMode == "turbo") ? "checkmark" : "bolt.shield"
                )
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: isTurbo ? "bolt.shield.fill" : "shield.lefthalf.filled")
                    .font(.system(size: 10, weight: .semibold))
                Text(permissionCompactLabel)
                    .font(.system(size: 11, weight: .medium))
                    .lineLimit(1)
                Image(systemName: "chevron.down")
                    .font(.system(size: 8.5, weight: .bold))
            }
            .foregroundColor(isTurbo ? .orange : .secondary)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(isTurbo ? Color.orange.opacity(0.14) : Color(uiColor: .tertiarySystemFill))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private var reviewQuickRow: some View {
        HStack(spacing: 6) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onOpenReview()
            } label: {
                HStack(spacing: 9) {
                    Image(systemName: "doc.badge.plus")
                        .font(.system(size: 14, weight: .regular))
                        .foregroundColor(.secondary)
                        .frame(width: 20)
                    Text(String(localized: "审核"))
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundColor(isDraftConversation ? .secondary : .primary)
                    if let stats = effectiveDiffStats, (stats.additions > 0 || stats.deletions > 0 || stats.files > 0) {
                        HStack(spacing: 4) {
                            Text("+\(stats.additions)")
                                .foregroundColor(.green)
                            Text("-\(stats.deletions)")
                                .foregroundColor(.red)
                        }
                        .font(.system(size: 12, weight: .semibold, design: .monospaced))
                    }
                    Spacer(minLength: 4)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 7)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(isDraftConversation)

            if !isDraftConversation {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onOpenGitCommit()
                } label: {
                    Text(String(localized: "提交"))
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
                .padding(.trailing, 6)
            }
        }
        .background(Color.primary.opacity(0.001))
        .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
    }

    private var workspaceFilesQuickRow: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenWorkspaceFiles()
        } label: {
            HStack(spacing: 9) {
                Image(systemName: "doc.text")
                    .font(.system(size: 14, weight: .regular))
                    .foregroundColor(.secondary)
                    .frame(width: 20)
                Text(String(localized: "文件"))
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(isDraftConversation ? .secondary : .primary)
                Spacer()
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.55))
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 7)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isDraftConversation)
    }

    private var terminalQuickRow: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.easeInOut(duration: 0.2)) {
                showTerminalPanel.toggle()
            }
        } label: {
            HStack(spacing: 9) {
                Image(systemName: "terminal")
                    .font(.system(size: 13.5, weight: .regular))
                    .foregroundColor(showTerminalPanel ? .accentColor : .secondary)
                    .frame(width: 20)
                Text(String(localized: "终端"))
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(isDraftConversation ? .secondary : .primary)
                if !runningTasks.isEmpty {
                    countCapsule(runningTasks.count)
                }
                Spacer()
                Image(systemName: showTerminalPanel ? "chevron.up" : "chevron.down")
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 7)
            .background(showTerminalPanel ? Color.accentColor.opacity(0.09) : Color.clear)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isDraftConversation)
    }

    private var pluginsCenterQuickRow: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenPluginsCenter()
        } label: {
            HStack(spacing: 9) {
                Image(systemName: "puzzlepiece.extension")
                    .font(.system(size: 13.5, weight: .regular))
                    .foregroundColor(.secondary)
                    .frame(width: 20)
                Text(String(localized: "插件"))
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(.primary)
                Spacer()
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.55))
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 7)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func countCapsule(_ count: Int) -> some View {
        Text("\(count)")
            .font(.system(size: 10.5, weight: .bold).monospacedDigit())
            .foregroundColor(.secondary)
            .padding(.horizontal, 6)
            .padding(.vertical, 1.5)
            .background(Color(uiColor: .tertiarySystemFill))
            .clipShape(Capsule())
    }

    private func collapsibleSectionHeader(title: String, count: Int, isCollapsed: Binding<Bool>, onToggle: (() -> Void)? = nil) -> some View {
        Button {
            onToggle?()
            withAnimation(.easeInOut(duration: 0.18)) {
                isCollapsed.wrappedValue.toggle()
            }
        } label: {
            HStack(spacing: 6) {
                Text(title)
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(.secondary)
                countCapsule(count)
                Spacer()
                Image(systemName: isCollapsed.wrappedValue ? "chevron.right" : "chevron.down")
                    .flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 9.5, weight: .bold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func hubSideQuestionRow(_ sq: SideQuestionCardItem) -> some View {
        let rawLabel = (sq.title?.isEmpty == false ? sq.title : sq.question) ?? String(localized: "旁路提问")
        let label = resolvedLabel(rawLabel)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenSideQuestion(sq.cascadeId)
        } label: {
            HStack(spacing: 8) {
                Circle()
                    .fill(sq.isRunning ? Color.green : (sq.isError ? Color.red : Color.indigo.opacity(0.65)))
                    .frame(width: 6, height: 6)
                Text(label)
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                Spacer(minLength: 4)
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.55))
            }
            .padding(.vertical, 3)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func hubDevPreviewRow(_ item: OverviewDevPreviewItem) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenDevPreview(item)
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "desktopcomputer")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(.indigo)
                    .frame(width: 18)
                VStack(alignment: .leading, spacing: 1.5) {
                    HStack(spacing: 5) {
                        Text(item.title)
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        if item.hmrLikely {
                            Text("HMR")
                                .font(.system(size: 9.5, weight: .semibold, design: .monospaced))
                                .foregroundColor(.teal)
                                .padding(.horizontal, 5)
                                .padding(.vertical, 1)
                                .background(Color.teal.opacity(0.14))
                                .clipShape(Capsule())
                        }
                    }
                    Text(item.displayHostPath)
                        .font(.system(size: 10.5, design: .monospaced))
                        .foregroundColor(.secondary.opacity(0.85))
                        .lineLimit(1)
                }
                Spacer(minLength: 4)
                Image(systemName: "arrow.up.forward")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
            .padding(.vertical, 4.5)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func hubSidecarLinkRow(_ item: OverviewSidecarLinkItem) -> some View {
        let displayTitle = resolvedLabel(item.label)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenSidecarLink(item)
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "macwindow")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(.indigo)
                    .frame(width: 18)
                VStack(alignment: .leading, spacing: 1) {
                    Text(displayTitle)
                        .font(.system(size: 12.5, weight: .medium))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    Text(item.displayPath)
                        .font(.system(size: 10.5, design: .monospaced))
                        .foregroundColor(.secondary.opacity(0.8))
                        .lineLimit(1)
                }
                Spacer(minLength: 4)
                Image(systemName: "arrow.up.forward")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
            .padding(.vertical, 4.5)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func hubDeliverableRow(_ art: ArtifactItem) -> some View {
        let isVid = isVideoURL(art.uri) || isVideoURL(art.title)
        let rawTitle = art.title.isEmpty ? String(localized: "文档详情") : art.title
        let displayTitle = resolvedLabel(rawTitle)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onOpenDeliverableURI(art.uri)
        } label: {
            HStack(spacing: 8) {
                Image(systemName: isVid ? "film" : "doc.text")
                    .font(.system(size: 13, weight: .regular))
                    .foregroundColor(.secondary)
                    .frame(width: 18)
                Text(displayTitle)
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                Spacer(minLength: 4)
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.55))
            }
            .padding(.vertical, 5)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func hubTaskRow(_ item: RunningTaskItem) -> some View {
        let cleanCmd = RunningTaskCommandSanitizer.extractDisplayCommand(item.commandLine)
        let isCmdExpanded = expandedCommandIds.contains(item.id)
        let isCopied = copiedCommandId == item.id
        let isLong = cleanCmd.map { $0.count > 90 || $0.components(separatedBy: "\n").count > 3 } ?? false
        let rawTitle = item.toolSummary ?? item.toolAction ?? ToolLocalization.localizedName(for: item.toolName)
        let displayTitle = resolvedLabel(rawTitle)

        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .center, spacing: 6) {
                Circle()
                    .fill(item.isDaemon == true ? Color.indigo : Color.green)
                    .frame(width: 6, height: 6)
                Text(displayTitle.isEmpty ? String(localized: "终端命令") : displayTitle)
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                Spacer(minLength: 4)

                if item.isDaemon != true, let onSendTaskToBackground {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSendTaskToBackground(item)
                    } label: {
                        Text("转后台")
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundColor(.indigo)
                            .padding(.horizontal, 6.5)
                            .padding(.vertical, 3)
                            .background(Color.indigo.opacity(0.13))
                            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                    }
                    .buttonStyle(.plain)
                }

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if item.isDaemon == true || AppSettings.shared.confirmBeforeStop {
                        pendingStopTask = item
                    } else {
                        onStopTask(item)
                    }
                } label: {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 18))
                        .foregroundColor(.red.opacity(0.9))
                }
                .buttonStyle(.plain)
            }

            if let cleanCmd {
                VStack(alignment: .leading, spacing: 3) {
                    Text(highlightHubCommand(cleanCmd))
                        .font(.system(size: 10.5, design: .monospaced))
                        .lineLimit(isCmdExpanded ? nil : 2)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)

                    if isLong {
                        Button {
                            withAnimation(.easeInOut(duration: 0.18)) {
                                if isCmdExpanded {
                                    expandedCommandIds.remove(item.id)
                                } else {
                                    expandedCommandIds.insert(item.id)
                                }
                            }
                        } label: {
                            HStack(spacing: 2) {
                                Text(isCmdExpanded ? String(localized: "收起") : String(localized: "展开完整命令"))
                                    .font(.system(size: 10, weight: .medium))
                                Image(systemName: isCmdExpanded ? "chevron.up" : "chevron.down")
                                    .font(.system(size: 8, weight: .bold))
                            }
                            .foregroundColor(.accentColor)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 5.5)
                .background(Color(uiColor: .tertiarySystemFill).opacity(0.75))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay(alignment: .topTrailing) {
                    if isCopied {
                        Text("已复制")
                            .font(.system(size: 9.5, weight: .semibold))
                            .foregroundColor(.white)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.green.opacity(0.9))
                            .clipShape(Capsule())
                            .padding(4)
                    }
                }
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .onLongPressGesture(minimumDuration: 0.4) {
                    copyHubCommand(cleanCmd, id: item.id)
                }
                .contextMenu {
                    Button {
                        copyHubCommand(cleanCmd, id: item.id)
                    } label: {
                        Label("复制完整命令", systemImage: "doc.on.doc")
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    @ViewBuilder
    private func hubSubagentCategoryPill(
        category: SubagentListCategory,
        title: String,
        count: Int,
        isSelected: Bool,
        showLiveDot: Bool
    ) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            userSelectedSubagentCategory = true
            subagentCategory = category
            subagentVisibleLimit = SubagentListPartitionPolicy.initialPageSize
        } label: {
            HStack(spacing: 4) {
                if showLiveDot {
                    Circle()
                        .fill(Color.green)
                        .frame(width: 5.5, height: 5.5)
                }
                Text(title)
                    .font(.system(size: 11, weight: isSelected ? .semibold : .medium))
                Text("\(count)")
                    .font(.system(size: 10, weight: .bold).monospacedDigit())
                    .opacity(isSelected ? 0.9 : 0.72)
            }
            .foregroundColor(isSelected ? .indigo : .secondary)
            .padding(.horizontal, 8.5)
            .padding(.vertical, 4)
            .background(isSelected ? Color.indigo.opacity(0.13) : Color(uiColor: .tertiarySystemFill).opacity(0.85))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
        .disabled(count == 0 && !isSelected)
        .opacity(count == 0 && !isSelected ? 0.55 : 1)
    }

    @ViewBuilder
    private func hubSubagentRow(_ item: SubagentItem) -> some View {
        let displayRole = resolvedLabel(item.displayName)
        let rowBody = HStack(spacing: 8) {
            Circle()
                .fill(item.isRunning ? Color.green : Color.secondary.opacity(0.45))
                .frame(width: 6.5, height: 6.5)

            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(displayRole)
                        .font(.system(size: 12.5, weight: .medium))
                        .foregroundColor(item.isGone ? .secondary : .primary)
                        .lineLimit(1)
                    if let t = SubagentTypeLocalizer.badge(for: item.typeName, displayName: displayRole) {
                        Text(t)
                            .font(.system(size: 9.5, weight: .medium))
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 5.5)
                            .padding(.vertical, 1.5)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                    }
                }
                HStack(spacing: 5) {
                    if let model = item.modelBadgeText, !model.isEmpty {
                        Text(model)
                            .foregroundColor(.indigo)
                            .lineLimit(1)
                    }
                    if !item.statusText.isEmpty {
                        if let model = item.modelBadgeText, !model.isEmpty {
                            Text("·")
                        }
                        Text(item.statusText)
                    }
                    if let n = item.stepCount, n > 0 {
                        Text("· \(n) 步")
                    }
                }
                .font(.system(size: 10.5))
                .foregroundColor(.secondary)
                .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            if !item.isGone {
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.6))
            }
        }
        .contentShape(Rectangle())

        HStack(spacing: 8) {
            if item.isGone {
                rowBody
            } else {
                NavigationLink(value: item.conversationItem) {
                    rowBody
                }
                .buttonStyle(.plain)
                .simultaneousGesture(TapGesture().onEnded {
                    isExpanded = false
                })
            }

            if item.isRunning && canStopSubagents {
                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    pendingStopSubagent = item
                } label: {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 18))
                        .foregroundColor(.red.opacity(0.9))
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关停子代理")
            }
        }
        .padding(.vertical, 3)
    }

    private func refreshDiffStatsIfNeeded() async {
        guard isExpanded, !isDraftConversation, !cascadeId.isEmpty else { return }
        guard cachedChangesData == nil else { return }
        let key = "\(cascadeId)#\(messageCount)"
        guard key != lastDiffFetchedForKey else { return }
        guard let serverURL = AppSettings.shared.serverURL, !AppSettings.shared.isDemoMode else { return }
        lastDiffFetchedForKey = key
        if let res = try? await APIClient.shared.fetchCascadeChanges(cascadeId: cascadeId, baseURL: serverURL) {
            liveDiffStats = (res.files.count, res.additions, res.deletions)
        }
    }

    private func resolvedLabel(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, AIAssistManager.shared.isLiveStatusTranslateActive else { return raw }
        if let tr = translatedLabels[trimmed] ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "title", text: trimmed) {
            return tr
        }
        return raw
    }

    private func translateLabelsIfNeeded() async {
        let assist = AIAssistManager.shared
        guard assist.isLiveStatusTranslateActive else { return }
        var candidates: [String] = []
        for t in runningTasks {
            if let s = t.toolSummary?.trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty {
                candidates.append(s)
            }
        }
        if isExpanded {
            if !isSubagentsCollapsed {
                for sa in visibleSubagents {
                    let s = sa.displayName.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !s.isEmpty {
                        candidates.append(s)
                    }
                }
            }
            for art in deliverables {
                let s = art.title.trimmingCharacters(in: .whitespacesAndNewlines)
                if !s.isEmpty {
                    candidates.append(s)
                }
            }
            for sq in sideQuestions {
                if let s = (sq.title?.isEmpty == false ? sq.title : sq.question)?.trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty {
                    candidates.append(s)
                }
            }
        }
        var seen = Set<String>()
        let uncached = candidates.filter { s in
            seen.insert(s).inserted
                && AIAssistManager.needsStepDetailTranslation(s)
                && translatedLabels[s] == nil
                && assist.cachedStepDetailTranslation(kind: "title", text: s) == nil
        }
        guard !uncached.isEmpty else { return }
        let items = uncached.enumerated().map { idx, text in
            (id: "hl_\(idx)", kind: "title", text: text)
        }
        let res = await assist.translateStepDetailsOnDemand(
            items: items,
            sourceModule: "ios.activity_hub",
            cascadeId: cascadeId,
            allowLiveStatusGate: true
        )
        for (idx, src) in uncached.enumerated() {
            if let tr = res["hl_\(idx)"] {
                translatedLabels[src] = tr
            }
        }
    }

    private func copyHubCommand(_ cmd: String, id: String) {
        UIPasteboard.general.string = cmd
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedCommandId = id
        Task {
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            if copiedCommandId == id {
                copiedCommandId = nil
            }
        }
    }

    private func highlightHubCommand(_ command: String) -> AttributedString {
        var result = AttributedString("$ ")
        result.foregroundColor = Color.green.opacity(0.8)
        result.font = .system(size: 10.5, weight: .bold, design: .monospaced)

        let parts = command.components(separatedBy: " ")
        var isFirstWord = true
        for (idx, part) in parts.enumerated() {
            if idx > 0 {
                result.append(AttributedString(" "))
            }
            var attrPart = AttributedString(part)
            attrPart.font = .system(size: 10.5, design: .monospaced)
            if part.hasPrefix("-") {
                attrPart.foregroundColor = Color.orange
            } else if part == "&&" || part == "||" || part == "|" || part == ";" {
                attrPart.foregroundColor = Color.indigo
                isFirstWord = true
            } else if isFirstWord && !part.isEmpty {
                attrPart.foregroundColor = Color.accentColor
                attrPart.font = .system(size: 10.5, weight: .semibold, design: .monospaced)
                isFirstWord = false
            } else {
                attrPart.foregroundColor = Color.primary.opacity(0.85)
            }
            result.append(attrPart)
        }
        return result
    }
}

public enum SubagentTypeLocalizer {
    public static func badge(for rawType: String?, displayName: String) -> String? {
        guard let raw = rawType?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        if raw == displayName { return nil }
        guard AppUILanguage.current != .en else { return raw }
        switch raw.lowercased() {
        case "browser":
            switch AppUILanguage.current {
            case .zhHans: return "浏览器"
            case .zhHant: return "瀏覽器"
            case .ja: return "ブラウザ"
            case .tr: return "Tarayıcı"
            case .vi: return "Trình duyệt"
            case .ko: return "브라우저"
            case .ptBR: return "Navegador"
            case .ru: return "Браузер"
            case .es: return "Navegador"
            case .de: return "Browser"
            case .fr: return "Navigateur"
            case .id: return "Peramban"
            case .th: return "เบราว์เซอร์"
            case .it: return "Browser"
            case .pl: return "Przeglądarka"
            case .ar: return "المتصفح"
            case .uk: return "Браузер"
            case .he: return "דפדפן"
            case .ms: return "Pelayar"
            case .en: return raw
            }
        case "research":
            switch AppUILanguage.current {
            case .zhHans: return "调研"
            case .zhHant: return "調研"
            case .ja: return "調査"
            case .tr: return "Araştırma"
            case .vi: return "Nghiên cứu"
            case .ko: return "리서치"
            case .ptBR: return "Pesquisa"
            case .ru: return "Поиск"
            case .es: return "Estudio"
            case .de: return "Recherche"
            case .fr: return "Recherche"
            case .id: return "Riset"
            case .th: return "ค้นคว้า"
            case .it: return "Ricerca"
            case .pl: return "Badania"
            case .ar: return "بحث"
            case .uk: return "Дослідження"
            case .he: return "מחקר"
            case .ms: return "Penyelidikan"
            case .en: return raw
            }
        case "self":
            switch AppUILanguage.current {
            case .zhHans: return "通用"
            case .zhHant: return "通用"
            case .ja: return "汎用"
            case .tr: return "Genel"
            case .vi: return "Chung"
            case .ko: return "일반"
            case .ptBR: return "Geral"
            case .ru: return "Общий"
            case .es: return "General"
            case .de: return "Allgemein"
            case .fr: return "Général"
            case .id: return "Umum"
            case .th: return "ทั่วไป"
            case .it: return "Generale"
            case .pl: return "Ogólny"
            case .ar: return "عام"
            case .uk: return "Загальний"
            case .he: return "כללי"
            case .ms: return "Umum"
            case .en: return raw
            }
        case "image-generator", "image_generator":
            switch AppUILanguage.current {
            case .zhHans: return "图像"
            case .zhHant: return "圖像"
            case .ja: return "画像生成"
            case .tr: return "Görsel"
            case .vi: return "Hình ảnh"
            case .ko: return "이미지"
            case .ptBR: return "Imagem"
            case .ru: return "Фото"
            case .es: return "Imagen"
            case .de: return "Bild"
            case .fr: return "Image"
            case .id: return "Gambar"
            case .th: return "รูปภาพ"
            case .it: return "Immagine"
            case .pl: return "Obraz"
            case .ar: return "صورة"
            case .uk: return "Зображення"
            case .he: return "תמונה"
            case .ms: return "Imej"
            case .en: return raw
            }
        default:
            return raw
        }
    }
}
