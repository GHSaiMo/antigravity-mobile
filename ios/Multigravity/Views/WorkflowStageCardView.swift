import SwiftUI

/// 动态多智能体工作流拓扑折叠看板 (Antigravity 2.32+ Dynamic Workflows)。
/// 展示阶段流转轴 (Stage Pipeline Stepper)、并发子智能体拓扑网格、Live 日志流与结构化 Schema 产物。
public struct WorkflowStageCardView: View {
    public let workflow: WorkflowItem
    public let onStopWorkflow: (() async -> Void)?
    public let onSelectSubagent: ((SubagentItem) -> Void)?

    @State private var isExpanded: Bool = true
    @State private var selectedPhaseIndex: Int = 0
    @State private var isLogsExpanded: Bool = false
    @State private var isStopping: Bool = false
    @State private var isResultCopied: Bool = false
    @State private var translatedTexts: [String: String] = [:]

    public init(
        workflow: WorkflowItem,
        onStopWorkflow: (() async -> Void)? = nil,
        onSelectSubagent: ((SubagentItem) -> Void)? = nil
    ) {
        self.workflow = workflow
        self.onStopWorkflow = onStopWorkflow
        self.onSelectSubagent = onSelectSubagent
    }

    private var isRunning: Bool {
        workflow.status.caseInsensitiveCompare("running") == .orderedSame
    }

    private var isError: Bool {
        workflow.status.caseInsensitiveCompare("error") == .orderedSame || workflow.status.caseInsensitiveCompare("failed") == .orderedSame
    }

    private var statusColor: Color {
        if isRunning {
            return .green
        } else if isError {
            return .red
        }
        return .secondary
    }

    private var statusText: String {
        if isRunning {
            return String(localized: "编排执行中")
        } else if isError {
            return String(localized: "执行失败")
        }
        return String(localized: "工作流完成")
    }

    private var allSubagents: [SubagentItem] {
        if !workflow.phases.isEmpty && selectedPhaseIndex < workflow.phases.count {
            let phase = workflow.phases[selectedPhaseIndex]
            if !phase.subagents.isEmpty {
                return phase.subagents
            }
        }
        return workflow.phases.flatMap { $0.subagents }
    }

    private var translatableTexts: [String] {
        var seen = Set<String>()
        var list: [String] = []
        func add(_ raw: String?) {
            guard let t = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty else { return }
            if seen.insert(t).inserted { list.append(t) }
        }
        add(workflow.description)
        for phase in workflow.phases {
            add(phase.name)
            for sa in phase.subagents {
                add(sa.displayName)
            }
        }
        add(workflow.error)
        return list
    }

    private var translationTaskKey: String {
        "\(AIAssistManager.shared.isSubagentTranslateActive)|\(translatableTexts.joined(separator: "\u{1F}"))"
    }

    private func resolvedWorkflowText(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, AIAssistManager.shared.isSubagentTranslateActive else { return raw }
        if let tr = translatedTexts[trimmed] { return tr }
        if let cached = AIAssistManager.shared.cachedStepDetailTranslation(kind: "subagent", text: trimmed) {
            return cached
        }
        return raw
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            // Header Row
            HStack(spacing: 8) {
                Button(action: {
                    withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                        isExpanded.toggle()
                    }
                }) {
                    HStack(spacing: 8) {
                        ZStack {
                            Circle()
                                .fill(Color.indigo.opacity(0.18))
                                .frame(width: 28, height: 28)
                            Image(systemName: "point.3.connected.trianglepath.dotted")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.indigo)
                        }

                        VStack(alignment: .leading, spacing: 2) {
                            Text(workflow.description?.isEmpty == false ? resolvedWorkflowText(workflow.description!) : String(localized: "动态多智能体工作流"))
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundColor(.primary)
                                .lineLimit(1)

                            HStack(spacing: 5) {
                                Circle()
                                    .fill(statusColor)
                                    .frame(width: 6, height: 6)
                                Text(statusText)
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                                if let dur = workflow.duration, !dur.isEmpty {
                                    Text("• \(dur)")
                                        .font(.system(size: 11))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                            }
                        }
                    }
                }
                .buttonStyle(.plain)

                Spacer()

                // Stop Workflow action (if running)
                if isRunning && onStopWorkflow != nil {
                    Button(action: {
                        Task {
                            isStopping = true
                            await onStopWorkflow?()
                            isStopping = false
                        }
                    }) {
                        HStack(spacing: 3) {
                            if isStopping {
                                ProgressView()
                                    .tint(.red)
                                    .scaleEffect(0.65)
                            } else {
                                Image(systemName: "stop.circle")
                                    .font(.system(size: 11, weight: .bold))
                            }
                            Text("终止")
                                .font(.system(size: 11, weight: .semibold))
                        }
                        .foregroundColor(.red)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color.red.opacity(0.12))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .disabled(isStopping)
                }

                // Expand Chevron
                Button(action: {
                    withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                        isExpanded.toggle()
                    }
                }) {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundColor(.secondary)
                        .rotationEffect(.degrees(isExpanded ? 0 : -90))
                        .frame(width: 22, height: 22)
                }
                .buttonStyle(.plain)
            }

            if isExpanded {
                VStack(alignment: .leading, spacing: 10) {
                    // 1. Stage Pipeline Stepper
                    if !workflow.phases.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                ForEach(Array(workflow.phases.enumerated()), id: \.offset) { idx, phase in
                                    Button(action: {
                                        withAnimation {
                                            selectedPhaseIndex = idx
                                        }
                                    }) {
                                        HStack(spacing: 6) {
                                            ZStack {
                                                if phase.status == "done" {
                                                    Image(systemName: "checkmark.circle.fill")
                                                        .foregroundColor(.green)
                                                        .font(.system(size: 13))
                                                } else if phase.status == "running" {
                                                    ProgressView()
                                                        .tint(.indigo)
                                                        .scaleEffect(0.7)
                                                } else if phase.status == "failed" {
                                                    Image(systemName: "exclamationmark.circle.fill")
                                                        .foregroundColor(.red)
                                                        .font(.system(size: 13))
                                                } else {
                                                    Circle()
                                                        .stroke(Color.secondary.opacity(0.4), lineWidth: 1.5)
                                                        .frame(width: 12, height: 12)
                                                }
                                            }
                                            .frame(width: 16, height: 16)

                                            Text("P\(idx + 1): \(resolvedWorkflowText(phase.name))")
                                                .font(.system(size: 12, weight: selectedPhaseIndex == idx ? .bold : .medium))
                                                .foregroundColor(selectedPhaseIndex == idx ? .primary : .secondary)

                                            if !phase.subagents.isEmpty {
                                                Text("(\(phase.subagents.count))")
                                                    .font(.system(size: 10, design: .monospaced))
                                                    .foregroundColor(.indigo)
                                            }
                                        }
                                        .padding(.horizontal, 9)
                                        .padding(.vertical, 5)
                                        .background(selectedPhaseIndex == idx ? Color.indigo.opacity(0.15) : Color(uiColor: .tertiarySystemFill).opacity(0.6))
                                        .cornerRadius(8)
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 8)
                                                .stroke(selectedPhaseIndex == idx ? Color.indigo.opacity(0.4) : Color.clear, lineWidth: 1)
                                        )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                    }

                    // 2. Subagent Matrix Grid
                    if !allSubagents.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack {
                                Text("并发子智能体")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundColor(.secondary)
                                Spacer()
                                Text("轻触穿透查看")
                                    .font(.system(size: 10))
                                    .foregroundColor(.secondary)
                            }

                            LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 6) {
                                ForEach(Array(allSubagents.enumerated()), id: \.offset) { _, sa in
                                    Button(action: {
                                        onSelectSubagent?(sa)
                                    }) {
                                        HStack(spacing: 6) {
                                            ZStack {
                                                Circle()
                                                    .fill(sa.isRunning ? Color.green.opacity(0.2) : Color.secondary.opacity(0.15))
                                                    .frame(width: 22, height: 22)
                                                Image(systemName: "cpu")
                                                    .font(.system(size: 10, weight: .bold))
                                                    .foregroundColor(sa.isRunning ? .green : .secondary)
                                            }

                                            VStack(alignment: .leading, spacing: 1) {
                                                Text(resolvedWorkflowText(sa.displayName))
                                                    .font(.system(size: 11.5, weight: .semibold))
                                                    .foregroundColor(.primary)
                                                    .lineLimit(1)
                                                
                                                HStack(spacing: 3) {
                                                    if let badge = sa.modelBadgeText, !badge.isEmpty {
                                                        Text(badge)
                                                            .font(.system(size: 8.5, weight: .bold, design: .monospaced))
                                                            .foregroundColor((sa.runtimeModel ?? sa.modelTier ?? "").lowercased().contains("pro") || (sa.runtimeModel ?? "").lowercased().contains("neon") || (sa.runtimeModel ?? "").lowercased().contains("opus") ? .indigo : .blue)
                                                            .lineLimit(1)
                                                    }
                                                    Text(sa.isRunning ? String(localized: "运行中") : String(localized: "已就绪"))
                                                        .font(.system(size: 9.5))
                                                        .foregroundColor(.secondary)
                                                        .lineLimit(1)
                                                }
                                            }

                                            Spacer()

                                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                                .font(.system(size: 9, weight: .bold))
                                                .foregroundColor(Color(uiColor: .tertiaryLabel))
                                        }
                                        .padding(8)
                                        .background(Color(uiColor: .tertiarySystemFill).opacity(0.5))
                                        .cornerRadius(8)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                    }

                    // 3. Live Logs Stream (Collapsible)
                    let currentLogs: [String] = {
                        if !workflow.phases.isEmpty && selectedPhaseIndex < workflow.phases.count {
                            let pLogs = workflow.phases[selectedPhaseIndex].logs
                            if !pLogs.isEmpty { return pLogs }
                        }
                        return workflow.logs
                    }()

                    if !currentLogs.isEmpty {
                        VStack(alignment: .leading, spacing: 4) {
                            Button(action: {
                                withAnimation {
                                    isLogsExpanded.toggle()
                                }
                            }) {
                                HStack(spacing: 4) {
                                    Image(systemName: "terminal")
                                        .font(.system(size: 10))
                                    Text(isLogsExpanded ? String(localized: "收起日志输出") : String(localized: "展开执行日志 (\(currentLogs.count) 行)", locale: AppUILanguage.westernDigitLocale))
                                        .font(.system(size: 11, weight: .semibold))
                                    Spacer()
                                    AccordionChevronImage(isExpanded: isLogsExpanded, size: 9, weight: .bold)
                                }
                                .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)

                            if isLogsExpanded {
                                Text(currentLogs.joined(separator: "\n"))
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .padding(8)
                                    .background(Color(uiColor: .tertiarySystemBackground))
                                    .cornerRadius(8)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 8)
                                            .stroke(Color(uiColor: .separator).opacity(0.45), lineWidth: 0.6)
                                    )
                            }
                        }
                    }

                    // 4. Structured Output (JSON Schema result)
                    if let resultJson = workflow.resultJson, !resultJson.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack {
                                HStack(spacing: 4) {
                                    Image(systemName: "curlybraces")
                                        .font(.system(size: 11, weight: .bold))
                                        .foregroundColor(.orange)
                                    Text("结构化产物")
                                        .font(.system(size: 10.5, weight: .bold))
                                        .foregroundColor(.orange)
                                }
                                Spacer()
                                Button(action: {
                                    UIPasteboard.general.string = resultJson
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    isResultCopied = true
                                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                        isResultCopied = false
                                    }
                                }) {
                                    Image(systemName: isResultCopied ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 10))
                                        .foregroundColor(isResultCopied ? .green : .secondary)
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel("复制结构化产物")
                            }

                            Text(resultJson)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.primary)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(8)
                                .background(Color(uiColor: .tertiarySystemBackground))
                                .cornerRadius(8)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 8)
                                        .stroke(Color(uiColor: .separator).opacity(0.45), lineWidth: 0.6)
                                )
                        }
                    }

                    // 5. Error Banner (if failed)
                    if isError {
                        HStack(spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .foregroundColor(.red)
                                .font(.system(size: 12))
                            Text(workflow.error?.isEmpty == false ? resolvedWorkflowText(workflow.error!) : String(localized: "工作流在执行中遇到未捕获异常或单节点失败"))
                                .font(.system(size: 11))
                                .foregroundColor(.red)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.red.opacity(0.12))
                        .cornerRadius(8)
                    }
                }
                .padding(.top, 4)
            }
        }
        .padding(14)
        .background(Color(uiColor: .secondarySystemBackground))
        .cornerRadius(16)
        .overlay(
            RoundedRectangle(cornerRadius: 16)
                .stroke(isError ? Color.red.opacity(0.4) : (isRunning ? Color.indigo.opacity(0.35) : Color(uiColor: .separator).opacity(0.4)), lineWidth: 0.8)
        )
        .task(id: translationTaskKey) {
            let assist = AIAssistManager.shared
            guard assist.isSubagentTranslateActive else { return }
            let uncached = translatableTexts.filter { raw in
                AIAssistManager.needsStepDetailTranslation(raw)
                    && translatedTexts[raw] == nil
                    && assist.cachedStepDetailTranslation(kind: "subagent", text: raw) == nil
            }
            guard !uncached.isEmpty else { return }
            let reqItems = uncached.enumerated().map { (idx, text) in
                (id: "wf_\(idx)", kind: "subagent", text: text)
            }
            let res = await assist.translateStepDetailsOnDemand(
                items: reqItems,
                sourceModule: "ios.workflow_stage_card",
                allowAnyContentGate: true
            )
            guard !res.isEmpty else { return }
            var next = translatedTexts
            for (idx, src) in uncached.enumerated() {
                if let tr = res["wf_\(idx)"], !tr.isEmpty {
                    next[src] = tr
                }
            }
            translatedTexts = next
        }
    }
}
