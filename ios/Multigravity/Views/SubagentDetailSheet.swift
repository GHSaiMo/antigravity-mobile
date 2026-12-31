import SwiftUI

/// 工作流子智能体原位详情半屏抽屉 (SubagentDetailSheet)。
/// 用户在工作流拓扑看板中轻触 Sub-Agent 胶囊时呼出，不跳出主会话即可翻阅子智能体状态、Prompt 与产物。
public struct SubagentDetailSheet: View {
    @Environment(\.dismiss) private var dismiss
    public let subagent: SubagentItem
    public let rootConversationId: String?
    public let onStopSubagent: ((SubagentItem) async -> Void)?
    public let onAskBtw: ((String) -> Void)?
    
    @State private var isStopping: Bool = false
    @State private var showStopConfirm: Bool = false
    @State private var guidanceText: String = ""
    @State private var isSendingGuidance: Bool = false
    @State private var guidanceFeedback: String? = nil
    @State private var browserState: BrowserSubagentResponse? = nil
    @State private var decodedBrowserSnapshot: UIImage? = nil
    @State private var isBrowserActionBusy: Bool = false
    @State private var browserFeedback: String? = nil
    @State private var showBrowserViewer: Bool = false
    @State private var didCopySessionId: Bool = false
    @State private var copyResetTask: Task<Void, Never>? = nil
    @State private var translatedTexts: [String: String] = [:]

    private func resolvedSubagentText(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, AIAssistManager.shared.isSubagentTranslateActive else { return raw }
        if let tr = translatedTexts[trimmed] { return tr }
        if let cached = AIAssistManager.shared.cachedStepDetailTranslation(kind: "subagent", text: trimmed) {
            return cached
        }
        return raw
    }

    private var isBrowserSubagent: Bool {
        let roleLower = (subagent.role ?? "").lowercased()
        let typeLower = (subagent.typeName ?? "").lowercased()
        return typeLower.contains("browser") || roleLower.contains("browser") || roleLower.contains("web")
    }
    
    public init(
        subagent: SubagentItem,
        rootConversationId: String? = nil,
        onStopSubagent: ((SubagentItem) async -> Void)? = nil,
        onAskBtw: ((String) -> Void)? = nil
    ) {
        self.subagent = subagent
        self.rootConversationId = rootConversationId
        self.onStopSubagent = onStopSubagent
        self.onAskBtw = onAskBtw
    }
    
    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    // Header Card
                    HStack(spacing: 12) {
                        ZStack {
                            Circle()
                                .fill(Color.indigo.opacity(0.18))
                                .frame(width: 44, height: 44)
                            Image(systemName: "cpu")
                                .font(.system(size: 20, weight: .bold))
                                .foregroundColor(.indigo)
                        }
                        
                        VStack(alignment: .leading, spacing: 3) {
                            Text(resolvedSubagentText(subagent.displayName))
                                .font(.system(size: 16, weight: .bold))
                                .foregroundColor(.primary)
                            
                            HStack(spacing: 6) {
                                if let badge = subagent.modelBadgeText, !badge.isEmpty {
                                    let lower = (subagent.runtimeModel ?? subagent.modelTier ?? "").lowercased()
                                    let isHighTier = lower.contains("pro") || lower.contains("neon") || lower.contains("opus") || lower.contains("carbon")
                                    Text(badge)
                                        .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                                        .foregroundColor(.white)
                                        .lineLimit(1)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(isHighTier ? Color.indigo : Color.blue)
                                        .clipShape(Capsule())
                                }
                                
                                HStack(spacing: 4) {
                                    Circle()
                                        .fill(subagent.isRunning ? Color.green : Color.secondary)
                                        .frame(width: 6, height: 6)
                                    Text(subagent.statusText.isEmpty ? (subagent.isRunning ? String(localized: "运行中") : String(localized: "已就绪")) : subagent.statusText)
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                }
                                
                                if let steps = subagent.stepCount, steps > 0 {
                                    Text("• \(steps) 步")
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                }
                            }
                        }
                        
                        Spacer()
                    }
                    .padding(12)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .cornerRadius(12)
                    
                    // Initial Prompt Section
                    if let prompt = subagent.prompt, !prompt.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack {
                                Text("分配指令")
                                    .font(.system(size: 11.5, weight: .bold))
                                    .foregroundColor(.secondary)
                                Spacer()
                                if let onAskBtw {
                                    Button {
                                        dismiss()
                                        onAskBtw(prompt)
                                    } label: {
                                        Label("旁路提问", systemImage: "questionmark.bubble")
                                            .font(.system(size: 11.5, weight: .semibold))
                                    }
                                    .buttonStyle(.bordered)
                                    .controlSize(.mini)
                                    .tint(.indigo)
                                }
                            }
                            
                            Text(resolvedSubagentText(prompt))
                                .font(.system(size: 13))
                                .foregroundColor(.primary)
                                .textSelection(.enabled)
                                .padding(10)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.6))
                                .cornerRadius(10)
                        }
                    }
                    
                    // Metadata Info
                    VStack(alignment: .leading, spacing: 8) {
                        Text("运行时元数据")
                            .font(.system(size: 11.5, weight: .bold))
                            .foregroundColor(.secondary)
                        
                        VStack(spacing: 6) {
                            HStack {
                                Text("智能体类型")
                                    .font(.system(size: 12))
                                    .foregroundColor(.secondary)
                                Spacer()
                                Text(subagent.typeName ?? "self")
                                    .font(.system(size: 12, design: .monospaced))
                                    .foregroundColor(.primary)
                            }
                            if let rt = subagent.runtimeModel?.trimmingCharacters(in: .whitespacesAndNewlines), !rt.isEmpty {
                                Divider()
                                HStack(alignment: .top, spacing: 8) {
                                    Text("实际模型")
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    let suffix = subagent.requestedTierDisplay.map { " (\(String(localized: "请求")): \($0))" } ?? ""
                                    Text("\(rt)\(suffix)")
                                        .font(.system(size: 11.5, design: .monospaced))
                                        .foregroundColor(.primary)
                                        .multilineTextAlignment(.trailing)
                                }
                            }
                            Divider()
                            let trimmedConvId = subagent.conversationId.trimmingCharacters(in: .whitespacesAndNewlines)
                            if trimmedConvId.isEmpty {
                                HStack {
                                    Text("会话 ID")
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Text("未生成")
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                }
                            } else {
                                Button {
                                    copySubagentSessionId(trimmedConvId)
                                } label: {
                                    HStack(spacing: 6) {
                                        Text("会话 ID")
                                            .font(.system(size: 12))
                                            .foregroundColor(.secondary)
                                        Spacer(minLength: 8)
                                        Text(trimmedConvId)
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundColor(.primary)
                                            .lineLimit(1)
                                            .truncationMode(.middle)
                                        Image(systemName: didCopySessionId ? "checkmark" : "doc.on.doc")
                                            .font(.system(size: 11, weight: .medium))
                                            .foregroundColor(didCopySessionId ? .green : .secondary)
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(String(localized: "复制会话 ID"))
                            }
                        }
                        .padding(10)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .cornerRadius(10)
                    }
                    
                    // Mid-run Guidance Input
                    if subagent.isRunning && !subagent.conversationId.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            Text("向子智能体发送指令")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)

                            HStack(spacing: 8) {
                                TextField("输入补充要求或纠偏指令...", text: $guidanceText)
                                    .font(.system(size: 13.5))
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 8)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))

                                Button {
                                    sendGuidance()
                                } label: {
                                    if isSendingGuidance {
                                        ProgressView().scaleEffect(0.8)
                                    } else {
                                        Text("发送")
                                            .font(.system(size: 13, weight: .semibold))
                                    }
                                }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                                .disabled(isSendingGuidance || guidanceText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                            }

                            if let fb = guidanceFeedback {
                                Text(fb)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.secondary)
                            }
                        }
                    }

                    // Browser Subagent Snapshot & Controls
                    if isBrowserSubagent && !subagent.conversationId.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            HStack {
                                Label("浏览器实时画面与拦截控制", systemImage: "safari")
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.indigo)
                                Spacer()
                                Button {
                                    Task { await loadBrowserSnapshot() }
                                } label: {
                                    Image(systemName: "arrow.clockwise")
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                }
                            }

                            if let url = browserState?.url, !url.isEmpty {
                                Text(url)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(2)
                            }

                            if let uiImg = decodedBrowserSnapshot {
                                Image(uiImage: uiImg)
                                    .resizable()
                                    .scaledToFit()
                                    .frame(maxHeight: 220)
                                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            }

                            HStack(spacing: 10) {
                                if let curUrl = browserState?.url, !curUrl.isEmpty {
                                    Button {
                                        whitelistCurrentURL(curUrl)
                                    } label: {
                                        Label("加白名单", systemImage: "checkmark.shield")
                                            .font(.system(size: 12.5, weight: .semibold))
                                            .frame(maxWidth: .infinity)
                                    }
                                    .buttonStyle(.bordered)
                                    .tint(.indigo)
                                    .disabled(isBrowserActionBusy)
                                }

                                Button {
                                    skipCurrentBrowserStep()
                                } label: {
                                    Label("跳过此步", systemImage: "forward.frame")
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .frame(maxWidth: .infinity)
                                }
                                .buttonStyle(.bordered)
                                .tint(.orange)
                                .disabled(isBrowserActionBusy)
                            }

                            Button {
                                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                showBrowserViewer = true
                            } label: {
                                Label("实时接管浏览器", systemImage: "hand.tap.fill")
                                    .font(.system(size: 13, weight: .semibold))
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                            .sheet(isPresented: $showBrowserViewer) {
                                BrowserViewerSheet(cascadeId: rootConversationId ?? subagent.conversationId)
                            }

                            if let bfb = browserFeedback {
                                Text(bfb)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.secondary)
                            }
                        }
                        .padding(10)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }

                    // Stop Subagent Button (if running)
                    if subagent.isRunning && onStopSubagent != nil {
                        Button(action: {
                            if AppSettings.shared.confirmBeforeStop {
                                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                showStopConfirm = true
                            } else {
                                Task {
                                    isStopping = true
                                    await onStopSubagent?(subagent)
                                    isStopping = false
                                    dismiss()
                                }
                            }
                        }) {
                            HStack {
                                if isStopping {
                                    ProgressView()
                                        .tint(.white)
                                        .scaleEffect(0.8)
                                }
                                Image(systemName: "stop.circle.fill")
                                Text("终止该子智能体")
                            }
                            .font(.system(size: 13, weight: .bold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(Color.red)
                            .foregroundColor(.white)
                            .cornerRadius(10)
                        }
                        .buttonStyle(.plain)
                        .disabled(isStopping)
                        .padding(.top, 6)
                    }
                }
                .padding(16)
            }
            .navigationTitle("子智能体详情")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        .alert("关停子智能体？", isPresented: $showStopConfirm) {
            Button("取消", role: .cancel) {}
            Button("确认停止", role: .destructive) {
                Task {
                    isStopping = true
                    await onStopSubagent?(subagent)
                    isStopping = false
                    dismiss()
                }
            }
        } message: {
            Text("它正在进行的工作会被中断，已完成的内容会保留。")
        }
        .task(id: "\(subagent.conversationId)|\(subagent.displayName)|\(subagent.prompt ?? "")|\(AIAssistManager.shared.isSubagentTranslateActive)") {
            let assist = AIAssistManager.shared
            guard assist.isSubagentTranslateActive else { return }
            var candidates: [(id: String, text: String)] = []
            let rawName = subagent.displayName.trimmingCharacters(in: .whitespacesAndNewlines)
            if !rawName.isEmpty { candidates.append(("name", rawName)) }
            if let p = subagent.prompt?.trimmingCharacters(in: .whitespacesAndNewlines), !p.isEmpty {
                candidates.append(("prompt", p))
            }
            let reqItems = candidates.compactMap { entry -> (id: String, kind: String, text: String)? in
                guard AIAssistManager.needsStepDetailTranslation(entry.text),
                      translatedTexts[entry.text] == nil,
                      assist.cachedStepDetailTranslation(kind: "subagent", text: entry.text) == nil else {
                    return nil
                }
                return (id: entry.id, kind: "subagent", text: entry.text)
            }
            guard !reqItems.isEmpty else { return }
            let res = await assist.translateStepDetailsOnDemand(
                items: reqItems,
                sourceModule: "ios.subagent_detail",
                cascadeId: rootConversationId,
                allowAnyContentGate: true
            )
            guard !res.isEmpty else { return }
            var next = translatedTexts
            for item in reqItems {
                if let tr = res[item.id], !tr.isEmpty {
                    next[item.text] = tr
                }
            }
            translatedTexts = next
        }
        .task {
            if isBrowserSubagent && !subagent.conversationId.isEmpty {
                await loadBrowserSnapshot()
            }
        }
        .task(id: browserState?.imageBase64) {
            guard let b64 = browserState?.imageBase64, !b64.isEmpty else {
                decodedBrowserSnapshot = nil
                return
            }
            let decoded: UIImage? = await Task.detached(priority: .userInitiated) {
                guard let imgData = Data(base64Encoded: b64), let raw = UIImage(data: imgData) else {
                    return nil
                }
                return raw.preparingForDisplay() ?? raw
            }.value
            guard !Task.isCancelled else { return }
            decodedBrowserSnapshot = decoded
        }
    }

    private func copySubagentSessionId(_ id: String) {
        UIPasteboard.general.string = id
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copyResetTask?.cancel()
        withAnimation(.easeInOut(duration: 0.18)) {
            didCopySessionId = true
        }
        copyResetTask = Task {
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.easeInOut(duration: 0.18)) {
                    didCopySessionId = false
                }
            }
        }
    }

    private func sendGuidance() {
        let msg = guidanceText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !msg.isEmpty, let gwUrl = AppSettings.shared.gatewayURL else { return }
        isSendingGuidance = true
        Task {
            defer { isSendingGuidance = false }
            do {
                try await APIClient.shared.sendSubagentMessage(
                    recipient: subagent.conversationId,
                    content: msg,
                    baseURL: gwUrl
                )
                guidanceText = ""
                guidanceFeedback = String(localized: "指令已发送给子智能体")
            } catch {
                guidanceFeedback = String(localized: "发送失败: \(error.localizedDescription)")
            }
        }
    }

    private func loadBrowserSnapshot() async {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        if let resp = try? await APIClient.shared.fetchBrowserSubagent(cascadeId: subagent.conversationId, baseURL: gwUrl) {
            browserState = resp
        }
    }

    private func whitelistCurrentURL(_ url: String) {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        isBrowserActionBusy = true
        Task {
            defer { isBrowserActionBusy = false }
            do {
                try await APIClient.shared.whitelistBrowserUrl(url: url, baseURL: gwUrl)
                browserFeedback = String(localized: "已加入站点白名单")
            } catch {
                browserFeedback = String(localized: "加白名单失败: \(error.localizedDescription)")
            }
        }
    }

    private func skipCurrentBrowserStep() {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        isBrowserActionBusy = true
        Task {
            defer { isBrowserActionBusy = false }
            do {
                try await APIClient.shared.skipBrowserSubagent(cascadeId: subagent.conversationId, baseURL: gwUrl)
                browserFeedback = String(localized: "已通知跳过当前浏览器拦截步骤")
                await loadBrowserSnapshot()
            } catch {
                browserFeedback = String(localized: "跳过失败: \(error.localizedDescription)")
            }
        }
    }
}
