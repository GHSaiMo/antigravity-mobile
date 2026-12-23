import AVFoundation
import SwiftUI

private struct OptionsHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

private struct HeaderHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

public struct InteractionCardView: View {
    private enum WriteInDictationTarget: Equatable {
        case single
        case multi(Int)
    }

    public let interaction: PendingInteraction
    public let cascadeId: String
    public let isSubmitting: Bool
    public let maxAvailableHeight: CGFloat?
    public let onSubmit: (String, String?, String?, [QuestionResponse]?) -> Void
    public let onSkip: ([QuestionResponse]?) -> Void
    public let onIgnore: (() -> Void)?
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?
    public let onEditingWriteInChange: ((Bool) -> Void)?
    public let onWillStartDictation: (() -> Void)?
    public let onDictationError: ((String) -> Void)?
    public let onMicrophonePermissionDenied: (() -> Void)?
    
    @State private var selectedOptionId: String
    @State private var writeInText: String = ""
    @State private var targetText: String
    @State private var settings = AppSettings.shared
    @FocusState private var isSingleWriteInFocused: Bool
    @FocusState private var focusedMultiQuestionIndex: Int?
    @State private var pendingAutoFocusSingleWriteIn: Bool = false
    @State private var pendingAutoFocusQuestionIndex: Int? = nil
    @State private var dictationManager = AudioDictationManager()
    @State private var activeDictationTarget: WriteInDictationTarget? = nil
    @State private var isFlushingDictationBeforeSubmit: Bool = false
    @State private var scrollToWriteInTask: Task<Void, Never>? = nil
    
    // Single-question multi-select state
    @State private var singleMultiSelectedIds: Set<String> = []
    @State private var singleWriteInActive: Bool = false

    // Multi-question state: questionIndex -> selectedOptionId (single) / selectedOptionIds (multi) / writeIn
    @State private var selectedOptionsByQuestion: [Int: String] = [:]
    @State private var multiSelectedOptionsByQuestion: [Int: Set<String>] = [:]
    @State private var writeInActiveByQuestion: [Int: Bool] = [:]
    @State private var writeInByQuestion: [Int: String] = [:]
    
    // Expandable card state (default: adaptive height up to ~half chat area, expandable to full chat area without overlapping nav bar)
    @State private var isExpanded: Bool = false
    @State private var isDiffExpanded: Bool = false
    @State private var isToolArgsExpanded: Bool = false
    @State private var scrollContentHeight: CGFloat = 0
    @State private var headerHeight: CGFloat = 28

    private var approvalPreview: ApprovalPreviewDetails? {
        interaction.approvalPreview
    }

    private var isHighRiskApproval: Bool {
        approvalPreview?.riskLevel == "high"
    }

    private var isMediumRiskApproval: Bool {
        approvalPreview?.riskLevel == "medium" && !(approvalPreview?.riskReasons ?? []).isEmpty
    }

    private var diffLines: [String] {
        guard let raw = approvalPreview?.diffPreview, !raw.isEmpty else { return [] }
        return raw.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
    }

    private func localizedRiskReason(_ code: String) -> String {
        switch code {
        case "destructive_delete": return String(localized: "破坏性删除")
        case "force_git": return String(localized: "Git 强推/硬重置")
        case "privilege_exec": return String(localized: "提权执行")
        case "remote_pipe_exec": return String(localized: "远程脚本执行")
        case "destructive_sql": return String(localized: "高危 SQL 删除")
        case "system_ops": return String(localized: "系统级操作")
        case "sensitive_path": return String(localized: "敏感凭证路径")
        case "outside_workspace": return String(localized: "工作区外路径")
        case "overwrite_file": return String(localized: "覆盖写入")
        case "external_write": return String(localized: "外部写入操作")
        case "git_push": return String(localized: "推送远端")
        default: return code
        }
    }

    private var riskSummaryText: String? {
        let reasons = (approvalPreview?.riskReasons ?? []).map(localizedRiskReason)
        if isHighRiskApproval {
            let prefix = String(localized: "高危操作")
            return reasons.isEmpty ? prefix : "\(prefix) · \(reasons.joined(separator: " · "))"
        }
        if isMediumRiskApproval {
            let prefix = String(localized: "注意")
            return "\(prefix) · \(reasons.joined(separator: " · "))"
        }
        return nil
    }
    
    private var isPermissionType: Bool {
        interaction.type == "permission" || interaction.type == "file_permission"
    }
    
    private var hasMultipleQuestions: Bool {
        if let questions = interaction.questions, questions.count > 1 {
            return true
        }
        return false
    }

    private var singleQuestionFallback: InteractionQuestion? {
        guard !hasMultipleQuestions, interaction.options.isEmpty,
              let questions = interaction.questions, questions.count == 1 else {
            return nil
        }
        return questions.first
    }

    private var singleEffectiveOptions: [InteractionOption] {
        if !interaction.options.isEmpty {
            return interaction.options
        }
        return singleQuestionFallback?.options ?? []
    }

    private var singleEffectiveHasWriteIn: Bool {
        (interaction.hasWriteIn == true) || (singleQuestionFallback?.hasWriteIn == true)
    }

    private var singleEffectiveWriteInLabel: String? {
        interaction.writeInLabel ?? singleQuestionFallback?.writeInLabel
    }

    private var singleEffectiveWriteInPlaceholder: String? {
        interaction.writeInPlaceholder ?? singleQuestionFallback?.writeInPlaceholder
    }

    private var isSingleMultiSelect: Bool {
        !hasMultipleQuestions && ((interaction.isMultiSelect == true) || (interaction.questions?.first?.isMultiSelect == true))
    }

    private func isOptionWriteIn(_ option: InteractionOption, hasWriteIn: Bool) -> Bool {
        if option.id == "__write_in__" { return true }
        guard hasWriteIn else { return false }
        if option.isDeny == true { return true }
        if isPermissionType && option.id == "5" { return true }
        return false
    }

    private var singleMultiSelectionCount: Int {
        let trimmed = writeInText.trimmingCharacters(in: .whitespacesAndNewlines)
        return singleMultiSelectedIds.count + (singleWriteInActive && !trimmed.isEmpty ? 1 : 0)
    }

    private var canSubmit: Bool {
        if hasMultipleQuestions, let questions = interaction.questions {
            for (idx, q) in questions.enumerated() where q.isMultiSelect == true {
                let hasOpts = !(multiSelectedOptionsByQuestion[idx] ?? []).isEmpty
                let trimmed = (writeInByQuestion[idx] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let hasWriteIn = (writeInActiveByQuestion[idx] == true) && !trimmed.isEmpty
                if !hasOpts && !hasWriteIn {
                    return false
                }
            }
            return true
        }
        if isSingleMultiSelect {
            return singleMultiSelectionCount > 0
        }
        return true
    }

    private var submitButtonTitle: String {
        let submit = String(localized: "interaction.submit", defaultValue: "提交")
        if isSingleMultiSelect && singleMultiSelectionCount > 0 {
            return "\(submit) (\(singleMultiSelectionCount))"
        }
        return submit
    }

    private var singleQuestionTitle: String {
        if !interaction.title.isEmpty {
            return interaction.title
        }
        if let qText = singleQuestionFallback?.question, !qText.isEmpty {
            return qText
        }
        return interaction.description ?? String(localized: "需要用户审批操作")
    }

    /// 当单题问题描述较长（含换行或超过 48 字）时，将其移入统一的滚动区域，
    /// 避免顶栏被撑爆而撞上导航栏或挤占选项空间。
    private var isLongSingleQuestion: Bool {
        !hasMultipleQuestions && (singleQuestionTitle.contains("\n") || singleQuestionTitle.count > 48)
    }

    private var compactCategoryTitle: String {
        if interaction.permissionGrant != nil {
            return String(localized: "权限确认")
        }
        switch interaction.type {
        case "permission", "file_permission":
            return String(localized: "权限确认")
        case "browser_download":
            return String(localized: "下载确认")
        case "approval":
            return String(localized: "操作确认")
        case "ask_question":
            return String(localized: "询问用户")
        case "run_command", "send_command_input":
            return String(localized: "执行命令")
        case "mcp":
            return String(localized: "MCP 工具确认")
        case "elicitation":
            return String(localized: "补充信息")
        default:
            return String(localized: "需要确认")
        }
    }

    private var isBusySubmitting: Bool {
        isSubmitting || isFlushingDictationBeforeSubmit
    }

    private var isAnyWriteInFocused: Bool {
        isSingleWriteInFocused || focusedMultiQuestionIndex != nil
    }

    private var isDictatingWriteIn: Bool {
        dictationManager.isDictating || dictationManager.isFinalizing
    }

    private var isActivelyEditingWriteIn: Bool {
        isAnyWriteInFocused || isDictatingWriteIn
    }

    private var isCompactEditingViewport: Bool {
        isActivelyEditingWriteIn && effectiveAvailableHeight < 260
    }

    private var canUseWriteInDictation: Bool {
        !settings.isDemoMode && settings.gatewayURL != nil && !VoiceCallManager.shared.isInCall
    }

    private var activeScrollWriteInId: String? {
        if let qIdx = focusedMultiQuestionIndex {
            return "write_in_q_\(qIdx)"
        }
        if isSingleWriteInFocused {
            return "write_in_single"
        }
        switch activeDictationTarget {
        case .multi(let qIdx):
            return "write_in_q_\(qIdx)"
        case .single:
            return "write_in_single"
        case nil:
            return nil
        }
    }

    private var effectiveAvailableHeight: CGFloat {
        if let maxAvailableHeight, maxAvailableHeight > 0 {
            return maxAvailableHeight
        }
        return 380
    }

    /// 卡片固定壳层高度（顶栏 + 听写状态栏 + 底部按钮栏 + 内外边距与分割线）
    private var fixedChromeHeight: CGFloat {
        let baseChrome: CGFloat = isCompactEditingViewport ? 88 : 104
        let dictationBarHeight: CGFloat = dictationManager.isDictating ? 38 : 0
        return max(headerHeight, 26) + baseChrome + dictationBarHeight
    }

    private var maxCardCollapsedHeight: CGFloat {
        let ceiling = max(120, effectiveAvailableHeight - 12)
        let preferred = min(440, max(220, effectiveAvailableHeight * 0.56))
        return min(ceiling, preferred)
    }

    private var maxCardExpandedHeight: CGFloat {
        max(120, effectiveAvailableHeight - 12)
    }

    private var maxScrollExpandedHeight: CGFloat {
        max(48, maxCardExpandedHeight - fixedChromeHeight)
    }

    private var maxScrollCollapsedHeight: CGFloat {
        min(maxScrollExpandedHeight, max(48, maxCardCollapsedHeight - fixedChromeHeight))
    }

    private var exceedsCollapsedHeight: Bool {
        scrollContentHeight > maxScrollCollapsedHeight + 2
    }

    private var canExpand: Bool {
        guard !isActivelyEditingWriteIn else { return false }
        return isExpanded || (exceedsCollapsedHeight && maxScrollExpandedHeight > maxScrollCollapsedHeight + 24)
    }

    private var isAutoExpandedForEditing: Bool {
        isExpanded || isActivelyEditingWriteIn
    }

    private var targetScrollHeight: CGFloat {
        let maxH = isAutoExpandedForEditing ? maxScrollExpandedHeight : maxScrollCollapsedHeight
        if scrollContentHeight > 0 {
            return min(scrollContentHeight, maxH)
        }
        let optionCount = hasMultipleQuestions ? (interaction.questions?.count ?? 1) * 2 : singleDisplayOptions.count
        let fallback = CGFloat(optionCount * 55 + (isLongSingleQuestion ? 160 : 15))
        return min(fallback, maxH)
    }
    
    public init(
        interaction: PendingInteraction,
        cascadeId: String = "",
        isSubmitting: Bool,
        maxAvailableHeight: CGFloat? = nil,
        onSubmit: @escaping (String, String?, String?, [QuestionResponse]?) -> Void,
        onSkip: @escaping ([QuestionResponse]?) -> Void,
        onIgnore: (() -> Void)? = nil,
        onToggleExpand: (@MainActor @Sendable (Bool) -> Void)? = nil,
        onEditingWriteInChange: ((Bool) -> Void)? = nil,
        onWillStartDictation: (() -> Void)? = nil,
        onDictationError: ((String) -> Void)? = nil,
        onMicrophonePermissionDenied: (() -> Void)? = nil
    ) {
        self.interaction = interaction
        self.cascadeId = cascadeId
        self.isSubmitting = isSubmitting
        self.maxAvailableHeight = maxAvailableHeight
        self.onSubmit = onSubmit
        self.onSkip = onSkip
        self.onIgnore = onIgnore
        self.onToggleExpand = onToggleExpand
        self.onEditingWriteInChange = onEditingWriteInChange
        self.onWillStartDictation = onWillStartDictation
        self.onDictationError = onDictationError
        self.onMicrophonePermissionDenied = onMicrophonePermissionDenied
        
        let fallbackQ = (interaction.options.isEmpty && interaction.questions?.count == 1) ? interaction.questions?.first : nil
        let effectiveOpts = interaction.options.isEmpty ? (fallbackQ?.options ?? []) : interaction.options
        let effectiveHasWriteIn = (interaction.hasWriteIn == true) || (fallbackQ?.hasWriteIn == true)
        let defaultFallback = effectiveHasWriteIn ? "__write_in__" : "1"
        let initialSelectedId = interaction.defaultOptionId ?? fallbackQ?.defaultOptionId ?? effectiveOpts.first?.id ?? defaultFallback
        _selectedOptionId = State(initialValue: initialSelectedId)
        _targetText = State(initialValue: interaction.target ?? "")
        
        var qMap: [Int: String] = [:]
        var qMultiMap: [Int: Set<String>] = [:]
        if let questions = interaction.questions {
            for (idx, q) in questions.enumerated() {
                if q.isMultiSelect == true {
                    qMultiMap[idx] = []
                } else {
                    let qFallback = (q.hasWriteIn == true) ? "__write_in__" : "1"
                    qMap[idx] = q.defaultOptionId ?? q.options.first?.id ?? qFallback
                }
            }
        }
        _selectedOptionsByQuestion = State(initialValue: qMap)
        _multiSelectedOptionsByQuestion = State(initialValue: qMultiMap)
    }
    
    private var headerIconName: String {
        if isHighRiskApproval {
            return "exclamationmark.triangle.fill"
        }
        if interaction.permissionGrant != nil {
            return "lock.shield.fill"
        }
        switch interaction.type {
        case "permission", "file_permission":
            return "hand.raised.fill"
        case "browser_download":
            return "arrow.down.doc.fill"
        case "approval":
            return "checkmark.shield.fill"
        case "ask_question":
            return "questionmark.bubble.fill"
        case "run_command", "send_command_input":
            return "terminal.fill"
        case "mcp":
            return "puzzlepiece.extension.fill"
        case "elicitation":
            return "rectangle.and.pencil.and.ellipsis"
        default:
            return "questionmark.circle.fill"
        }
    }
    
    private var headerIconColor: Color {
        if isHighRiskApproval {
            return .red
        }
        if interaction.permissionGrant != nil {
            return .orange
        }
        switch interaction.type {
        case "permission", "file_permission":
            return .blue
        case "browser_download":
            return .orange
        case "approval":
            return .indigo
        case "ask_question":
            return .orange
        case "run_command", "send_command_input":
            return .orange
        case "mcp":
            return .indigo
        case "elicitation":
            return .teal
        default:
            return .orange
        }
    }
    
    private func resolveWriteInLabel(_ raw: String?) -> String {
        guard let raw = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return String(localized: "自定义输入")
        }
        let lower = raw.lowercased()
        if lower == "other" || lower == "write in" || lower == "write in..." {
            return String(localized: "自定义输入")
        }
        return raw
    }

    private func resolveWriteInPlaceholder(_ raw: String?, isDeny: Bool) -> String {
        guard let raw = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return isDeny ? String(localized: "告诉 Agent 应该怎么做...") : String(localized: "输入自定义回答...")
        }
        let lower = raw.lowercased()
        if lower.contains("write in your response") || lower.contains("write in") {
            return String(localized: "输入自定义回答...")
        }
        if lower.contains("tell the agent") || lower.contains("what to do instead") {
            return String(localized: "告诉 Agent 应该怎么做...")
        }
        return raw
    }

    private func displayOptions(for q: InteractionQuestion) -> [InteractionOption] {
        let hasWriteIn = (q.hasWriteIn == true) && !q.options.contains(where: { $0.id == "__write_in__" || $0.isDeny == true })
        guard hasWriteIn else { return q.options }
        let label = resolveWriteInLabel(q.writeInLabel)
        return q.options + [InteractionOption(id: "__write_in__", text: label)]
    }

    private var singleDisplayOptions: [InteractionOption] {
        let baseOptions = singleEffectiveOptions
        let hasWriteIn = singleEffectiveHasWriteIn && !baseOptions.contains(where: { $0.id == "__write_in__" || $0.isDeny == true })
        guard hasWriteIn else { return baseOptions }
        let label = resolveWriteInLabel(singleEffectiveWriteInLabel)
        return baseOptions + [InteractionOption(id: "__write_in__", text: label)]
    }

    private func badgeText(for option: InteractionOption, in options: [InteractionOption], index: Int) -> String {
        let nonWriteIn = options.filter { $0.id != "__write_in__" }
        let isNumeric = !nonWriteIn.isEmpty && nonWriteIn.allSatisfy { Int($0.id) != nil }
        if option.id == "__write_in__" {
            return isNumeric ? "\(index + 1)" : "✎"
        }
        if isNumeric {
            return "\(index + 1)"
        }
        let trimmed = option.id.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty && trimmed.count <= 2 {
            return trimmed
        }
        if index >= 0 && index < 26, let scalar = UnicodeScalar(65 + index) {
            return String(scalar)
        }
        return "\(index + 1)"
    }

    private var isDenySelected: Bool {
        if let opt = singleDisplayOptions.first(where: { $0.id == selectedOptionId }) {
            if opt.isDeny == true { return true }
            if isPermissionType && (opt.id == "5" || opt.id == "__write_in__") { return true }
            return false
        }
        return isPermissionType && (selectedOptionId == "5" || selectedOptionId == "__write_in__")
    }

    private var isWriteInSelected: Bool {
        if isSingleMultiSelect {
            return singleWriteInActive
        }
        if selectedOptionId == "__write_in__" { return true }
        guard singleEffectiveHasWriteIn else { return false }
        if let opt = singleDisplayOptions.first(where: { $0.id == selectedOptionId }) {
            return isOptionWriteIn(opt, hasWriteIn: true)
        }
        return isPermissionType && selectedOptionId == "5"
    }
    
    private func isQuestionDenySelected(qIdx: Int, q: InteractionQuestion) -> Bool {
        if q.isMultiSelect == true {
            return writeInActiveByQuestion[qIdx] == true
        }
        let optId = selectedOptionsByQuestion[qIdx] ?? ""
        let opts = displayOptions(for: q)
        if let opt = opts.first(where: { $0.id == optId }) {
            return isOptionWriteIn(opt, hasWriteIn: q.hasWriteIn == true)
        }
        return optId == "__write_in__"
    }
    
    private func dismissKeyboard() {
        pendingAutoFocusQuestionIndex = nil
        pendingAutoFocusSingleWriteIn = false
        focusedMultiQuestionIndex = nil
        isSingleWriteInFocused = false
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
    }

    private func stopWriteInDictation() {
        if dictationManager.isDictating || dictationManager.isFinalizing {
            dictationManager.stop()
        }
        activeDictationTarget = nil
    }

    private func handleToggleWriteInDictation(
        target: WriteInDictationTarget,
        optionId: String,
        isMulti: Bool
    ) {
        guard !isBusySubmitting, canUseWriteInDictation else { return }

        if dictationManager.isDictating && activeDictationTarget == target {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            stopWriteInDictation()
            return
        }

        if dictationManager.isDictating || dictationManager.isFinalizing {
            dictationManager.stop()
        }

        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        withAnimation(.easeInOut(duration: 0.15)) {
            switch target {
            case .single:
                if isMulti {
                    singleWriteInActive = true
                } else {
                    selectedOptionId = optionId
                }
            case .multi(let qIdx):
                if isMulti {
                    writeInActiveByQuestion[qIdx] = true
                } else {
                    selectedOptionsByQuestion[qIdx] = optionId
                }
            }
        }

        requestMicPermissionAndBeginDictation(for: target)
    }

    private func requestMicPermissionAndBeginDictation(for target: WriteInDictationTarget) {
        if #available(iOS 17.0, *) {
            switch AVAudioApplication.shared.recordPermission {
            case .granted:
                beginWriteInDictation(for: target)
            case .undetermined:
                AVAudioApplication.requestRecordPermission { granted in
                    Task { @MainActor in
                        if granted {
                            beginWriteInDictation(for: target)
                        } else {
                            onMicrophonePermissionDenied?()
                        }
                    }
                }
            case .denied:
                onMicrophonePermissionDenied?()
            @unknown default:
                beginWriteInDictation(for: target)
            }
        } else {
            let session = AVAudioSession.sharedInstance()
            switch session.recordPermission {
            case .granted:
                beginWriteInDictation(for: target)
            case .undetermined:
                session.requestRecordPermission { granted in
                    Task { @MainActor in
                        if granted {
                            beginWriteInDictation(for: target)
                        } else {
                            onMicrophonePermissionDenied?()
                        }
                    }
                }
            case .denied:
                onMicrophonePermissionDenied?()
            @unknown default:
                beginWriteInDictation(for: target)
            }
        }
    }

    private func beginWriteInDictation(for target: WriteInDictationTarget) {
        guard let gwUrl = settings.gatewayURL else { return }
        onWillStartDictation?()
        activeDictationTarget = target
        let initialText: String = {
            switch target {
            case .single:
                return writeInText
            case .multi(let qIdx):
                return writeInByQuestion[qIdx] ?? ""
            }
        }()
        dictationManager.start(
            cascadeId: cascadeId,
            baseURL: gwUrl,
            initialText: initialText,
            readCurrentText: {
                switch target {
                case .single:
                    return writeInText
                case .multi(let qIdx):
                    return writeInByQuestion[qIdx] ?? ""
                }
            },
            onTranscriptUpdate: { fullText in
                switch target {
                case .single:
                    writeInText = fullText
                case .multi(let qIdx):
                    writeInByQuestion[qIdx] = fullText
                }
            },
            onError: { err in
                activeDictationTarget = nil
                onDictationError?(err)
            }
        )
        if dictationManager.isDictating {
            dismissKeyboard()
        }
    }

    private func scheduleScrollToWriteIn(_ targetId: String, proxy: ScrollViewProxy, includeKeyboardSettle: Bool) {
        scrollToWriteInTask?.cancel()
        withAnimation(.easeOut(duration: 0.18)) {
            proxy.scrollTo(targetId, anchor: .bottom)
        }
        guard includeKeyboardSettle else { return }
        scrollToWriteInTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 280_000_000)
            guard !Task.isCancelled, activeScrollWriteInId == targetId else { return }
            withAnimation(.easeOut(duration: 0.2)) {
                proxy.scrollTo(targetId, anchor: .bottom)
            }
        }
    }

    private func toggleExpansion() {
        dismissKeyboard()
        UISelectionFeedbackGenerator().selectionChanged()
        withAnimation(.spring(response: 0.35, dampingFraction: 0.82)) {
            isExpanded.toggle()
        }
        onToggleExpand?(isExpanded)
    }
    
    private func handleSkip() {
        stopWriteInDictation()
        dismissKeyboard()
        onEditingWriteInChange?(false)
        if hasMultipleQuestions, let questions = interaction.questions {
            let responses = questions.enumerated().map { idx, _ in
                QuestionResponse(questionIndex: idx, selectedOptionIds: [], writeInResponse: "", skipped: true)
            }
            onSkip(responses)
        } else {
            onSkip(nil)
        }
    }
    
    private func handleSubmit() {
        guard canSubmit, !isBusySubmitting else { return }
        if dictationManager.isDictating || dictationManager.isFinalizing {
            let target = activeDictationTarget
            isFlushingDictationBeforeSubmit = true
            Task { @MainActor in
                let result = await dictationManager.stopAndFlushResult()
                if !result.userEditedManually,
                   !result.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    switch target {
                    case .single:
                        writeInText = result.text
                    case .multi(let qIdx):
                        writeInByQuestion[qIdx] = result.text
                    case nil:
                        break
                    }
                }
                activeDictationTarget = nil
                isFlushingDictationBeforeSubmit = false
                performSubmitNow()
            }
            return
        }
        performSubmitNow()
    }

    private func performSubmitNow() {
        guard canSubmit else { return }
        dismissKeyboard()
        onEditingWriteInChange?(false)
        if hasMultipleQuestions, let questions = interaction.questions {
            let responses = questions.enumerated().map { idx, q -> QuestionResponse in
                if q.isMultiSelect == true {
                    let selectedSet = multiSelectedOptionsByQuestion[idx] ?? []
                    let orderedIds = q.options.map(\.id).filter { selectedSet.contains($0) }
                    let trimmedWriteIn = (writeInActiveByQuestion[idx] == true)
                        ? (writeInByQuestion[idx] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        : ""
                    return QuestionResponse(
                        questionIndex: idx,
                        selectedOptionIds: orderedIds,
                        writeInResponse: trimmedWriteIn.isEmpty ? nil : trimmedWriteIn,
                        skipped: false
                    )
                } else {
                    let qFallback = (q.hasWriteIn == true) ? "__write_in__" : "1"
                    let optId = selectedOptionsByQuestion[idx] ?? q.defaultOptionId ?? q.options.first?.id ?? qFallback
                    let isWriteIn = (optId == "__write_in__") || (q.options.first(where: { $0.id == optId })?.isDeny == true)
                    let ids = isWriteIn ? [] : [optId]
                    let text = isWriteIn ? (writeInByQuestion[idx] ?? "").trimmingCharacters(in: .whitespacesAndNewlines) : ""
                    return QuestionResponse(
                        questionIndex: idx,
                        selectedOptionIds: ids,
                        writeInResponse: text.isEmpty ? nil : text,
                        skipped: false
                    )
                }
            }
            let primaryOptId = responses.first?.selectedOptionIds.first ?? ""
            onSubmit(primaryOptId, nil, interaction.target, responses)
        } else if isSingleMultiSelect {
            let orderedIds = singleEffectiveOptions.map(\.id).filter { singleMultiSelectedIds.contains($0) }
            let trimmedWriteIn = singleWriteInActive
                ? writeInText.trimmingCharacters(in: .whitespacesAndNewlines)
                : ""
            let response = QuestionResponse(
                questionIndex: 0,
                selectedOptionIds: orderedIds,
                writeInResponse: trimmedWriteIn.isEmpty ? nil : trimmedWriteIn,
                skipped: false
            )
            let primaryOptId = orderedIds.first ?? (trimmedWriteIn.isEmpty ? "" : "__write_in__")
            onSubmit(primaryOptId, trimmedWriteIn.isEmpty ? nil : trimmedWriteIn, interaction.target, [response])
        } else {
            let text = (isWriteInSelected || isDenySelected) ? writeInText : nil
            onSubmit(selectedOptionId, text, interaction.target, nil)
        }
    }

    private var multiSelectBadgeView: some View {
        Text("多选")
            .font(.system(size: 11, weight: .semibold))
            .foregroundColor(.blue)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(Color.blue.opacity(0.12))
            .clipShape(Capsule())
            .fixedSize()
    }
    
    @ViewBuilder
    private var headerView: some View {
        HStack(alignment: isLongSingleQuestion || hasMultipleQuestions ? .center : .top, spacing: 8) {
            Image(systemName: headerIconName)
                .font(.system(size: 15, weight: .semibold))
                .foregroundColor(headerIconColor)
                .padding(.top, isLongSingleQuestion || hasMultipleQuestions ? 0 : 2)
            
            if hasMultipleQuestions, let count = interaction.questions?.count {
                Text("需要确认规格 (\(count) 个问题)")
                    .font(.system(size: 14.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.82)
                    .allowsTightening(true)
            } else if isLongSingleQuestion {
                HStack(spacing: 6) {
                    Text(compactCategoryTitle)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    if isSingleMultiSelect {
                        multiSelectBadgeView
                    }
                }
            } else if isSingleMultiSelect {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .center, spacing: 6) {
                        Text(singleQuestionTitle)
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                        multiSelectBadgeView
                    }
                    VStack(alignment: .leading, spacing: 5) {
                        Text(singleQuestionTitle)
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineSpacing(2.5)
                            .lineLimit(isCompactEditingViewport ? 1 : (isActivelyEditingWriteIn ? 2 : 3))
                            .multilineTextAlignment(.leading)
                            .fixedSize(horizontal: false, vertical: true)
                        multiSelectBadgeView
                    }
                }
            } else {
                Text(singleQuestionTitle)
                    .font(.system(size: 14.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineSpacing(2.5)
                    .lineLimit(isCompactEditingViewport ? 1 : (isActivelyEditingWriteIn ? 2 : 3))
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            }
            
            Spacer(minLength: 4)
            
            if canExpand {
                // 一键展开至会话区域全屏 / 收起回半屏
                Button {
                    toggleExpansion()
                } label: {
                    HStack(spacing: 4) {
                        Text(isExpanded ? String(localized: "收起") : String(localized: "展开"))
                            .font(.system(size: 11.5, weight: .medium))
                            .lineLimit(1)
                        Image(systemName: isExpanded ? "chevron.down" : "chevron.up")
                            .font(.system(size: 11, weight: .semibold))
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 5)
                    .background(Color(uiColor: .tertiarySystemFill))
                    .clipShape(Capsule())
                }
                .buttonStyle(.plain)
                .layoutPriority(1)
                .help(isExpanded ? String(localized: "收起为半屏") : String(localized: "一键全屏"))
            }
        }
        .background(
            GeometryReader { geo in
                Color.clear.preference(key: HeaderHeightKey.self, value: geo.size.height)
            }
        )
        .contentShape(Rectangle())
        .onTapGesture {
            if isAnyWriteInFocused {
                dismissKeyboard()
            } else if canExpand {
                toggleExpansion()
            }
        }
    }
    
    @ViewBuilder
    private var riskSummaryBannerView: some View {
        if let summary = riskSummaryText {
            let accent: Color = isHighRiskApproval ? .red : .orange
            HStack(spacing: 6) {
                Image(systemName: isHighRiskApproval ? "exclamationmark.shield.fill" : "exclamationmark.circle.fill")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(accent)
                Text(summary)
                    .font(.system(size: 11.5, weight: isHighRiskApproval ? .semibold : .medium))
                    .foregroundColor(accent)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(accent.opacity(isHighRiskApproval ? 0.12 : 0.10))
            .overlay(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(accent.opacity(isHighRiskApproval ? 0.35 : 0.25), lineWidth: 0.75)
            )
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
    }

    @ViewBuilder
    private var targetBoxView: some View {
        if let pg = interaction.permissionGrant {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Text(pg.binary.uppercased())
                        .font(.system(size: 10, weight: .bold))
                        .foregroundColor(isHighRiskApproval ? .red : .orange)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background((isHighRiskApproval ? Color.red : Color.orange).opacity(0.18))
                        .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                    
                    Text("操作: \(pg.action)")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(.primary)
                }
                
                if let repo = pg.repo, !repo.isEmpty {
                    let repoText = (pg.org != nil && !pg.org!.isEmpty) ? "\(pg.org!)/\(repo)" : repo
                    Text("仓库: \(repoText)")
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.secondary)
                }
                
                if let branch = pg.branch, !branch.isEmpty {
                    Text("目标分支: \(branch)")
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.secondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(Color(uiColor: .tertiarySystemFill).opacity(0.8))
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        } else {
            let trimmedToolArgs = (interaction.toolArguments ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let hideRedundantMcpTarget = interaction.type == "mcp" && !trimmedToolArgs.isEmpty
            let displayTarget: String = {
                if hideRedundantMcpTarget { return "" }
                if let dp = approvalPreview?.displayPath, !dp.isEmpty, interaction.type != "run_command" {
                    return dp
                }
                return interaction.target ?? ""
            }()
            let cwdText = approvalPreview?.cwd ?? ""
            if !displayTarget.isEmpty || !cwdText.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    if !displayTarget.isEmpty {
                        formattedTargetText(displayTarget)
                            .lineLimit(isExpanded ? 8 : 3)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if !cwdText.isEmpty {
                        HStack(spacing: 4) {
                            Image(systemName: "folder")
                                .font(.system(size: 10))
                                .foregroundColor(Color(uiColor: .tertiaryLabel))
                            Text(cwdText)
                                .font(.system(size: 10.5, design: .monospaced))
                                .foregroundColor(Color(uiColor: .tertiaryLabel))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .background(Color(uiColor: .tertiarySystemFill))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .environment(\.layoutDirection, .leftToRight)
            }
        }
    }

    /// Antigravity 2.35 parity: bold target path/pattern suffix for faster visual scanning.
    private func formattedTargetText(_ raw: String) -> Text {
        let baseFont = Font.system(size: 11.5, design: .monospaced)
        let boldFont = Font.system(size: 11.5, weight: .bold, design: .monospaced)
        let baseColor: Color = isHighRiskApproval ? .primary : .secondary
        if !raw.contains("\n"), let slashIdx = raw.lastIndex(of: "/"), slashIdx < raw.index(before: raw.endIndex) {
            let splitAfter = raw.index(after: slashIdx)
            let prefix = String(raw[..<splitAfter])
            let suffix = String(raw[splitAfter...])
            return Text(prefix).font(baseFont).foregroundColor(baseColor)
                + Text(suffix).font(boldFont).foregroundColor(.primary)
        }
        return Text(raw).font(boldFont).foregroundColor(.primary)
    }

    @ViewBuilder
    private var toolArgumentsView: some View {
        let trimmedArgs = (interaction.toolArguments ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedArgs.isEmpty && (interaction.type == "mcp" || interaction.type == "elicitation") {
            VStack(alignment: .leading, spacing: 6) {
                Button {
                    UISelectionFeedbackGenerator().selectionChanged()
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                        isToolArgsExpanded.toggle()
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "curlybraces")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)

                        Text(String(localized: "查看工具参数"))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.primary)

                        Spacer(minLength: 4)

                        Image(systemName: isToolArgsExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(Color(uiColor: .tertiarySystemFill).opacity(0.75))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)

                if isToolArgsExpanded {
                    ScrollView([.vertical, .horizontal], showsIndicators: true) {
                        Text(trimmedArgs)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundColor(.primary)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(8)
                    }
                    .frame(maxHeight: 160)
                    .background(Color(uiColor: .tertiarySystemFill))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .environment(\.layoutDirection, .leftToRight)
                }
            }
        }
    }

    @ViewBuilder
    private var compactDiffPreviewView: some View {
        let lines = diffLines
        if !lines.isEmpty {
            let added = approvalPreview?.addedLines ?? 0
            let removed = approvalPreview?.removedLines ?? 0
            let isNew = (approvalPreview?.isNewFile == true) && removed == 0
            let truncated = approvalPreview?.diffTruncated == true

            VStack(alignment: .leading, spacing: 6) {
                Button {
                    UISelectionFeedbackGenerator().selectionChanged()
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                        isDiffExpanded.toggle()
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)

                        Text(isDiffExpanded ? String(localized: "收起改动") : String(localized: "预览改动"))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.primary)

                        if isNew {
                            Text("新建")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundColor(.blue)
                                .padding(.horizontal, 5)
                                .padding(.vertical, 1)
                                .background(Color.blue.opacity(0.14))
                                .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                        }

                        if added > 0 {
                            Text("+\(added)")
                                .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                .foregroundColor(.green)
                        }

                        if removed > 0 {
                            Text("-\(removed)")
                                .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                .foregroundColor(.red)
                        }

                        Spacer(minLength: 4)

                        Image(systemName: isDiffExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(Color(uiColor: .tertiarySystemFill).opacity(0.75))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)

                if isDiffExpanded {
                    let rowHeight: CGFloat = 17
                    let boxHeight = min(CGFloat(lines.count) * rowHeight + (truncated ? 28 : 14), 180)
                    ScrollView([.vertical, .horizontal], showsIndicators: true) {
                        VStack(alignment: .leading, spacing: 1) {
                            ForEach(Array(lines.enumerated()), id: \.offset) { _, line in
                                diffLineView(line)
                            }
                            if truncated {
                                Text("仅展示前 40 行改动")
                                    .font(.system(size: 10.5))
                                    .foregroundColor(Color(uiColor: .tertiaryLabel))
                                    .padding(.top, 4)
                                    .padding(.horizontal, 6)
                            }
                        }
                        .padding(.vertical, 6)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .environment(\.layoutDirection, .leftToRight)
                    .frame(height: boxHeight)
                    .background(Color(uiColor: .systemBackground).opacity(0.85))
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(Color(uiColor: .separator).opacity(0.45), lineWidth: 0.75)
                    )
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
            }
        }
    }

    @ViewBuilder
    private func diffLineView(_ line: String) -> some View {
        let isAdded = line.hasPrefix("+ ")
        let isRemoved = line.hasPrefix("- ")
        let isHunk = line == "@@"
        let fg: Color = isAdded ? .green : (isRemoved ? .red : (isHunk ? Color(uiColor: .tertiaryLabel) : .secondary))
        let bg: Color = isAdded ? Color.green.opacity(0.11) : (isRemoved ? Color.red.opacity(0.11) : .clear)

        Text(line.isEmpty ? " " : line)
            .font(.system(size: 11, design: .monospaced))
            .foregroundColor(fg)
            .padding(.horizontal, 8)
            .padding(.vertical, 1)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(bg)
    }
    
    @ViewBuilder
    private func writeInVoiceButton(
        isSelected: Bool,
        isActive: Bool,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            ZStack {
                Circle()
                    .fill(isActive ? Color.red : (isSelected ? Color.indigo.opacity(0.14) : Color(uiColor: .tertiarySystemFill)))
                    .frame(width: 26, height: 26)
                    .scaleEffect(isActive ? 1.06 : 1.0)
                    .animation(.spring(response: 0.22, dampingFraction: 0.72), value: isActive)

                Image(systemName: isActive ? "stop.fill" : "mic")
                    .font(.system(size: isActive ? 9.5 : 12.5, weight: .semibold))
                    .foregroundColor(isActive ? .white : (isSelected ? .indigo : .secondary))
            }
            .padding(2)
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .disabled(isBusySubmitting)
        .accessibilityLabel(isActive ? String(localized: "停止语音听写") : String(localized: "开始语音听写"))
    }

    @ViewBuilder
    private var writeInDictationActiveBar: some View {
        if dictationManager.isDictating {
            DictationActiveBar(dictationManager: dictationManager, horizontalInset: 0)
        }
    }

    @ViewBuilder
    private func multiQuestionSection(qIdx: Int, q: InteractionQuestion) -> some View {
        let opts = displayOptions(for: q)
        let isMulti = (q.isMultiSelect == true)
        let selectedMultiSet = multiSelectedOptionsByQuestion[qIdx] ?? []
        let isQuestionWriteInActive = writeInActiveByQuestion[qIdx] == true
        VStack(alignment: .leading, spacing: 7) {
            HStack(alignment: .top, spacing: 6) {
                Text("Q\(qIdx + 1)")
                    .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                    .foregroundColor(.white)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(headerIconColor)
                    .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                
                Text(q.question)
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineSpacing(2)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)

                if isMulti {
                    multiSelectBadgeView
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture {
                dismissKeyboard()
            }
            
            VStack(spacing: 6) {
                ForEach(Array(opts.enumerated()), id: \.element.id) { optIdx, option in
                    let isWriteIn = isOptionWriteIn(option, hasWriteIn: q.hasWriteIn == true)
                    let isSelected: Bool = {
                        if isMulti {
                            return isWriteIn ? isQuestionWriteInActive : selectedMultiSet.contains(option.id)
                        }
                        return (selectedOptionsByQuestion[qIdx] ?? q.defaultOptionId ?? "1") == option.id
                    }()
                    let canToggleWriteInOff = isMulti && isWriteIn && isSelected
                    let indicatorName = isMulti
                        ? (isSelected ? "checkmark.square.fill" : "square")
                        : (isSelected ? "largecircle.fill.circle" : "circle")
                    let toggleWriteInOff = {
                        guard !isBusySubmitting else { return }
                        UISelectionFeedbackGenerator().selectionChanged()
                        if activeDictationTarget == .multi(qIdx) {
                            stopWriteInDictation()
                        }
                        withAnimation(.easeInOut(duration: 0.15)) {
                            writeInActiveByQuestion[qIdx] = false
                        }
                        dismissKeyboard()
                    }
                    let handleOptionTap = {
                        guard !isBusySubmitting else { return }
                        if canToggleWriteInOff {
                            focusedMultiQuestionIndex = qIdx
                            return
                        }
                        UISelectionFeedbackGenerator().selectionChanged()
                        if isMulti {
                            withAnimation(.easeInOut(duration: 0.15)) {
                                if isWriteIn {
                                    writeInActiveByQuestion[qIdx] = true
                                } else {
                                    var set = multiSelectedOptionsByQuestion[qIdx] ?? []
                                    if set.contains(option.id) {
                                        set.remove(option.id)
                                    } else {
                                        set.insert(option.id)
                                    }
                                    multiSelectedOptionsByQuestion[qIdx] = set
                                }
                            }
                            if isWriteIn {
                                pendingAutoFocusQuestionIndex = qIdx
                                focusedMultiQuestionIndex = qIdx
                            } else {
                                dismissKeyboard()
                            }
                        } else {
                            let wasAlreadySelected = isSelected
                            if !isWriteIn && activeDictationTarget == .multi(qIdx) {
                                stopWriteInDictation()
                            }
                            withAnimation(.easeInOut(duration: 0.15)) {
                                selectedOptionsByQuestion[qIdx] = option.id
                            }
                            if isWriteIn {
                                if !wasAlreadySelected {
                                    pendingAutoFocusQuestionIndex = qIdx
                                }
                                focusedMultiQuestionIndex = qIdx
                            } else {
                                dismissKeyboard()
                            }
                        }
                    }
                    let handleAccessoryTap = {
                        guard !isBusySubmitting else { return }
                        if canToggleWriteInOff {
                            toggleWriteInOff()
                        } else {
                            handleOptionTap()
                        }
                    }
                    
                    HStack(alignment: .top, spacing: 8) {
                        Text(badgeText(for: option, in: opts, index: optIdx))
                            .font(.system(size: 11, weight: .bold, design: .monospaced))
                            .foregroundColor(isSelected ? .white : .secondary)
                            .frame(width: 20, height: 20)
                            .background(isSelected ? Color.blue : Color(uiColor: .tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                            .padding(.top, 1)
                            .padding(4)
                            .contentShape(Rectangle())
                            .onTapGesture(perform: handleAccessoryTap)
                            .allowsHitTesting(canToggleWriteInOff)
                            .padding(-4)
                        
                        if isWriteIn && isSelected {
                            let binding = Binding<String>(
                                get: { writeInByQuestion[qIdx] ?? "" },
                                set: { writeInByQuestion[qIdx] = $0 }
                            )
                            TextField(
                                resolveWriteInPlaceholder(q.writeInPlaceholder, isDeny: false),
                                text: binding,
                                axis: .vertical
                            )
                            .font(.system(size: 12.5, weight: .regular))
                            .foregroundColor(.primary)
                            .lineLimit(1...6)
                            .frame(maxWidth: .infinity, minHeight: 22, alignment: .leading)
                            .disabled(isBusySubmitting)
                            .focused($focusedMultiQuestionIndex, equals: qIdx)
                            .onAppear {
                                if pendingAutoFocusQuestionIndex == qIdx {
                                    pendingAutoFocusQuestionIndex = nil
                                    focusedMultiQuestionIndex = qIdx
                                }
                            }
                        } else {
                            let currentText = writeInByQuestion[qIdx] ?? ""
                            Text(isWriteIn && !currentText.isEmpty ? currentText : option.text)
                                .font(.system(size: 12.5, weight: isSelected ? .medium : .regular))
                                .foregroundColor(isSelected ? .primary : .secondary)
                                .lineSpacing(2)
                                .multilineTextAlignment(.leading)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }

                        if isWriteIn && canUseWriteInDictation {
                            writeInVoiceButton(
                                isSelected: isSelected,
                                isActive: dictationManager.isDictating && activeDictationTarget == .multi(qIdx),
                                action: {
                                    handleToggleWriteInDictation(
                                        target: .multi(qIdx),
                                        optionId: option.id,
                                        isMulti: isMulti
                                    )
                                }
                            )
                            .padding(.top, -3)
                        }
                        
                        Image(systemName: indicatorName)
                            .font(.system(size: isMulti ? 15.5 : 14))
                            .foregroundColor(isSelected ? .blue : Color(uiColor: .tertiaryLabel))
                            .padding(.top, isMulti ? 1.5 : 2)
                            .padding(6)
                            .contentShape(Rectangle())
                            .onTapGesture(perform: handleAccessoryTap)
                            .allowsHitTesting(canToggleWriteInOff)
                            .padding(-6)
                            .accessibilityHidden(true)
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .fill(isSelected ? Color.blue.opacity(0.08) : Color(uiColor: .secondarySystemBackground))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(isSelected ? Color.blue.opacity(0.4) : Color.clear, lineWidth: 1)
                    )
                    .contentShape(Rectangle())
                    .onTapGesture(perform: handleOptionTap)
                    .id(isWriteIn ? "write_in_q_\(qIdx)" : "opt_q_\(qIdx)_\(option.id)")
                    .accessibilityElement(children: (isWriteIn && (isSelected || canUseWriteInDictation)) ? .contain : .combine)
                    .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
                }
            }
        }
        .padding(.bottom, 4)
    }
    
    @ViewBuilder
    private var singleQuestionOptions: some View {
        let opts = singleDisplayOptions
        let isMulti = isSingleMultiSelect
        VStack(spacing: 6) {
            ForEach(Array(opts.enumerated()), id: \.element.id) { optIdx, option in
                let isWriteIn = isOptionWriteIn(option, hasWriteIn: singleEffectiveHasWriteIn)
                let isSelected: Bool = {
                    if isMulti {
                        return isWriteIn ? singleWriteInActive : singleMultiSelectedIds.contains(option.id)
                    }
                    return selectedOptionId == option.id
                }()
                let canToggleWriteInOff = isMulti && isWriteIn && isSelected
                let indicatorName = isMulti
                    ? (isSelected ? "checkmark.square.fill" : "square")
                    : (isSelected ? "largecircle.fill.circle" : "circle")
                let toggleSingleWriteInOff = {
                    guard !isBusySubmitting else { return }
                    UISelectionFeedbackGenerator().selectionChanged()
                    if activeDictationTarget == .single {
                        stopWriteInDictation()
                    }
                    withAnimation(.easeInOut(duration: 0.15)) {
                        singleWriteInActive = false
                    }
                    dismissKeyboard()
                }
                let handleSingleOptionTap = {
                    guard !isBusySubmitting else { return }
                    if canToggleWriteInOff {
                        isSingleWriteInFocused = true
                        return
                    }
                    UISelectionFeedbackGenerator().selectionChanged()
                    if isMulti {
                        withAnimation(.easeInOut(duration: 0.15)) {
                            if isWriteIn {
                                singleWriteInActive = true
                            } else if singleMultiSelectedIds.contains(option.id) {
                                singleMultiSelectedIds.remove(option.id)
                            } else {
                                singleMultiSelectedIds.insert(option.id)
                            }
                        }
                        if isWriteIn {
                            pendingAutoFocusSingleWriteIn = true
                            isSingleWriteInFocused = true
                        } else {
                            dismissKeyboard()
                        }
                    } else {
                        let wasAlreadySelected = isSelected
                        if !isWriteIn && activeDictationTarget == .single {
                            stopWriteInDictation()
                        }
                        withAnimation(.easeInOut(duration: 0.15)) {
                            selectedOptionId = option.id
                        }
                        if isWriteIn {
                            if !wasAlreadySelected {
                                pendingAutoFocusSingleWriteIn = true
                            }
                            isSingleWriteInFocused = true
                        } else {
                            dismissKeyboard()
                        }
                    }
                }
                let handleSingleAccessoryTap = {
                    guard !isBusySubmitting else { return }
                    if canToggleWriteInOff {
                        toggleSingleWriteInOff()
                    } else {
                        handleSingleOptionTap()
                    }
                }
                
                HStack(alignment: .top, spacing: 9) {
                    Text(badgeText(for: option, in: opts, index: optIdx))
                        .font(.system(size: 11, weight: .bold, design: .monospaced))
                        .foregroundColor(isSelected ? .white : .secondary)
                        .frame(width: 20, height: 20)
                        .background(isSelected ? Color.blue : Color(uiColor: .tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                        .padding(.top, 1)
                        .padding(4)
                        .contentShape(Rectangle())
                        .onTapGesture(perform: handleSingleAccessoryTap)
                        .allowsHitTesting(canToggleWriteInOff)
                        .padding(-4)
                    
                    if isWriteIn && isSelected {
                        TextField(
                            resolveWriteInPlaceholder(singleEffectiveWriteInPlaceholder, isDeny: isDenySelected),
                            text: $writeInText,
                            axis: .vertical
                        )
                        .font(.system(size: 13, weight: .regular))
                        .foregroundColor(.primary)
                        .lineLimit(1...6)
                        .frame(maxWidth: .infinity, minHeight: 22, alignment: .leading)
                        .disabled(isBusySubmitting)
                        .focused($isSingleWriteInFocused)
                        .onAppear {
                            if pendingAutoFocusSingleWriteIn {
                                pendingAutoFocusSingleWriteIn = false
                                isSingleWriteInFocused = true
                            }
                        }
                    } else {
                        Text(isWriteIn && !writeInText.isEmpty ? writeInText : option.text)
                            .font(.system(size: 13, weight: isSelected ? .medium : .regular))
                            .foregroundColor(isSelected ? .primary : .secondary)
                            .lineSpacing(2)
                            .multilineTextAlignment(.leading)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }

                    if isWriteIn && canUseWriteInDictation {
                        writeInVoiceButton(
                            isSelected: isSelected,
                            isActive: dictationManager.isDictating && activeDictationTarget == .single,
                            action: {
                                handleToggleWriteInDictation(
                                    target: .single,
                                    optionId: option.id,
                                    isMulti: isMulti
                                )
                            }
                        )
                        .padding(.top, -3)
                    }
                    
                    Image(systemName: indicatorName)
                        .font(.system(size: isMulti ? 16 : 15))
                        .foregroundColor(isSelected ? .blue : Color(uiColor: .tertiaryLabel))
                        .padding(.top, isMulti ? 1.5 : 2)
                        .padding(6)
                        .contentShape(Rectangle())
                        .onTapGesture(perform: handleSingleAccessoryTap)
                        .allowsHitTesting(canToggleWriteInOff)
                        .padding(-6)
                        .accessibilityHidden(true)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 8)
                .background(
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .fill(isSelected ? Color.blue.opacity(0.08) : Color(uiColor: .secondarySystemBackground))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke(isSelected ? Color.blue.opacity(0.4) : Color.clear, lineWidth: 1)
                )
                .contentShape(Rectangle())
                .onTapGesture(perform: handleSingleOptionTap)
                .id(isWriteIn ? "write_in_single" : "opt_single_\(option.id)")
                .accessibilityElement(children: (isWriteIn && (isSelected || canUseWriteInDictation)) ? .contain : .combine)
                .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
            }
        }
    }
    
    @ViewBuilder
    private var bottomActionBar: some View {
        VStack(spacing: 8) {
            HStack(spacing: 8) {
                if let onIgnore {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        stopWriteInDictation()
                        dismissKeyboard()
                        onEditingWriteInChange?(false)
                        onIgnore()
                    } label: {
                        Text(String(localized: "忽略"))
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 8)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isBusySubmitting)
                }

                Button(action: handleSkip) {
                    Text("跳过")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 8)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(isBusySubmitting)
                
                Button(action: handleSubmit) {
                    HStack(spacing: 5) {
                        if isBusySubmitting {
                            ProgressView()
                                .tint(.white)
                                .scaleEffect(0.8)
                        } else {
                            Text(submitButtonTitle)
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundColor(.white)
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                    .background(canSubmit ? Color.blue : Color.blue.opacity(0.38))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .shadow(color: canSubmit ? Color.blue.opacity(0.3) : .clear, radius: 3, x: 0, y: 1.5)
                }
                .buttonStyle(.plain)
                .disabled(isBusySubmitting || !canSubmit)
            }
        }
        .padding(.top, 2)
    }
    
    public var body: some View {
        if interaction.type == "workflow_approval" || interaction.workflowApproval != nil {
            WorkflowApprovalCardView(
                interaction: interaction,
                isSubmitting: isSubmitting,
                onSubmit: { optionId, text in
                    onSubmit(optionId, text, interaction.target, nil)
                },
                onEditingChange: onEditingWriteInChange
            )
            .padding(.horizontal, 12)
            .padding(.bottom, 6)
        } else {
            let activeMaxScrollH = isAutoExpandedForEditing ? maxScrollExpandedHeight : maxScrollCollapsedHeight
            let showBottomDivider = scrollContentHeight > activeMaxScrollH + 2
            VStack(alignment: .leading, spacing: isCompactEditingViewport ? 6 : 8) {
                headerView
                
                if isLongSingleQuestion {
                    Divider().opacity(0.45)
                }
                
                ScrollViewReader { scrollProxy in
                    ScrollView(.vertical, showsIndicators: showBottomDivider || isAutoExpandedForEditing) {
                        VStack(alignment: .leading, spacing: 10) {
                            if isLongSingleQuestion {
                                Text(singleQuestionTitle)
                                    .font(.system(size: 13.5, weight: .medium))
                                    .foregroundColor(.primary)
                                    .lineSpacing(3)
                                    .multilineTextAlignment(.leading)
                                    .fixedSize(horizontal: false, vertical: true)
                                    .textSelection(.enabled)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }

                            riskSummaryBannerView

                            targetBoxView

                            toolArgumentsView

                            compactDiffPreviewView

                            if hasMultipleQuestions, let questions = interaction.questions {
                                VStack(alignment: .leading, spacing: 14) {
                                    ForEach(Array(questions.enumerated()), id: \.offset) { qIdx, q in
                                        multiQuestionSection(qIdx: qIdx, q: q)
                                    }
                                }
                            } else {
                                singleQuestionOptions
                            }
                        }
                        .padding(.vertical, 2)
                        .background(
                            GeometryReader { geo in
                                Color.clear.preference(key: OptionsHeightKey.self, value: geo.size.height)
                            }
                        )
                    }
                    .scrollDismissesKeyboard(.interactively)
                    .frame(height: targetScrollHeight)
                    .onChange(of: activeScrollWriteInId) { _, targetId in
                        guard let targetId else {
                            scrollToWriteInTask?.cancel()
                            scrollToWriteInTask = nil
                            return
                        }
                        scheduleScrollToWriteIn(targetId, proxy: scrollProxy, includeKeyboardSettle: true)
                    }
                    .onChange(of: effectiveAvailableHeight) { _, _ in
                        if let targetId = activeScrollWriteInId {
                            scheduleScrollToWriteIn(targetId, proxy: scrollProxy, includeKeyboardSettle: false)
                        }
                    }
                    .onChange(of: scrollContentHeight) { _, _ in
                        if let targetId = activeScrollWriteInId {
                            scheduleScrollToWriteIn(targetId, proxy: scrollProxy, includeKeyboardSettle: false)
                        }
                    }
                }
                
                if showBottomDivider {
                    Divider().opacity(0.45)
                }

                writeInDictationActiveBar
                
                bottomActionBar
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .padding(.horizontal, 16)
            .padding(.vertical, isCompactEditingViewport ? 8 : 12)
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(headerIconColor.opacity(0.35), lineWidth: 1)
            )
            .shadow(color: Color.black.opacity(0.08), radius: 6, x: 0, y: 2)
            .padding(.horizontal, 12)
            .padding(.bottom, 6)
            .animation(.spring(response: 0.35, dampingFraction: 0.82), value: isExpanded)
            .animation(.easeInOut(duration: 0.18), value: dictationManager.isDictating)
            .onPreferenceChange(OptionsHeightKey.self) { height in
                if height > 0, abs(self.scrollContentHeight - height) > 0.5 {
                    self.scrollContentHeight = height
                }
            }
            .onPreferenceChange(HeaderHeightKey.self) { height in
                if height > 0, abs(self.headerHeight - height) > 0.5 {
                    self.headerHeight = height
                }
            }
            .onChange(of: focusedMultiQuestionIndex) { _, newFocus in
                if newFocus != nil {
                    if dictationManager.isDictating {
                        stopWriteInDictation()
                    }
                } else {
                    pendingAutoFocusQuestionIndex = nil
                }
            }
            .onChange(of: isSingleWriteInFocused) { _, newFocus in
                if newFocus {
                    if dictationManager.isDictating {
                        stopWriteInDictation()
                    }
                } else {
                    pendingAutoFocusSingleWriteIn = false
                }
            }
            .onChange(of: isActivelyEditingWriteIn) { _, isEditing in
                onEditingWriteInChange?(isEditing)
            }
            .onChange(of: isDictatingWriteIn) { _, dictating in
                if !dictating && !isFlushingDictationBeforeSubmit {
                    activeDictationTarget = nil
                }
            }
            .onChange(of: interaction.id) { _, _ in
                isDiffExpanded = false
                isToolArgsExpanded = false
                scrollToWriteInTask?.cancel()
                scrollToWriteInTask = nil
                stopWriteInDictation()
                onEditingWriteInChange?(false)
            }
            .onDisappear {
                scrollToWriteInTask?.cancel()
                scrollToWriteInTask = nil
                stopWriteInDictation()
                onEditingWriteInChange?(false)
            }
        }
    }
}
