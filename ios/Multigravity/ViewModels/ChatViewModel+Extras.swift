import Foundation
import Observation
import UIKit

/// 「本会话改动」浮窗状态。
public struct ChangesSheetState: Sendable {
    public var isLoading: Bool = true
    public var isLoadingMore: Bool = false
    public var data: CascadeChangesResponse? = nil
    public var error: String? = nil
    public var initialTab: CascadeChangesSheet.SheetTab = .changes
}

/// Git 提交浮窗状态。
public struct GitSheetState: Sendable {
    public var isLoading: Bool = true
    public var status: GitStatusResponse? = nil
    public var error: String? = nil
    public var isWorking: Bool = false
    public var result: GitCommitResponse? = nil
    public var actionError: String? = nil
}

/// 待分享的导出文件（Identifiable，用于 `.sheet(item:)`）。
public struct ExportedMarkdownFile: Identifiable, Sendable {
    public let id = UUID()
    public let url: URL
}

extension ChatViewModel {
    private var isLocalDraftSession: Bool {
        cascadeId.isEmpty || cascadeId.hasPrefix("local_draft_") || cascadeId.hasPrefix("draft_")
    }

    // MARK: - 快捷按钮可见性

    /// 探测当前会话是否有 Git 改动、是否有本会话文件改动及全局后台任务；探测失败（纯对话、非 Git 目录、接口缺失）一律视为没有。
    public func refreshActionAvailability() async {
        guard let url = settings.serverURL else {
            hasGitChanges = false
            hasUncommittedFiles = false
            gitBranch = nil
            uncommittedFileCount = 0
            hasSessionChanges = false
            globalBackgroundTasks = []
            return
        }
        async let bgTasks = try? apiClient.fetchGlobalBackgroundTasks(baseURL: url)
        guard !isLocalDraftSession else {
            hasGitChanges = false
            hasUncommittedFiles = false
            hasSessionChanges = false
            if !isPureChat, let wsUri = draftProject?.uri, !wsUri.isEmpty {
                let targetUri = wsUri
                async let draftGit = try? apiClient.fetchGitStatus(workspaceUri: targetUri, baseURL: url)
                let (g, tasks) = await (draftGit, bgTasks)
                if let tasks {
                    globalBackgroundTasks = tasks
                }
                if draftProject?.uri == targetUri {
                    let branch = g?.branch.trimmingCharacters(in: .whitespacesAndNewlines)
                    gitBranch = (branch?.isEmpty == false) ? branch : nil
                    let count = g?.files.count ?? 0
                    uncommittedFileCount = count
                    hasUncommittedFiles = count > 0
                }
            } else {
                gitBranch = nil
                uncommittedFileCount = 0
                if let tasks = await bgTasks {
                    globalBackgroundTasks = tasks
                }
            }
            return
        }
        let id = cascadeId
        async let git = try? apiClient.fetchGitStatus(cascadeId: id, baseURL: url)
        async let changes: CascadeChangesResponse? = GatewayCompatStore.shared.isAvailable(GatewayFeature.changes)
            ? (try? apiClient.fetchCascadeChanges(cascadeId: id, summaryOnly: true, baseURL: url))
            : nil
        let (g, c, tasks) = await (git, changes, bgTasks)
        guard id == cascadeId else { return }
        if let tasks {
            globalBackgroundTasks = tasks
        }
        let branch = g?.branch.trimmingCharacters(in: .whitespacesAndNewlines)
        gitBranch = (branch?.isEmpty == false) ? branch : nil
        uncommittedFileCount = g?.files.count ?? 0
        let hasFiles = uncommittedFileCount > 0
        let prs = g?.pullRequests ?? []
        hasGitChanges = hasFiles || !prs.isEmpty
        hasUncommittedFiles = hasFiles
        let commitWord: String = {
            switch AppUILanguage.current {
            case .zhHans, .zhHant: return "提交"
            case .ja: return "コミット"
            case .ko: return "커밋"
            case .ru: return "Коммит"
            case .uk: return "Коміт"
            case .en, .tr, .vi, .ptBR, .es, .de, .fr, .id, .th, .it, .pl, .ar, .he, .ms: return "Commit"
            }
        }()
        if let firstPR = prs.first, firstPR.number > 0 {
            gitChipLabel = hasFiles ? "\(commitWord) · #\(firstPR.number)" : "PR #\(firstPR.number)"
        } else {
            gitChipLabel = commitWord
        }
        hasSessionChanges = c?.hasChanges ?? false
    }

    /// 本地草稿态（首条消息发送前）就地切换绑定的工作区或纯 Chat，零网关开销。
    @MainActor
    public func switchDraftProject(_ project: ProjectItem) {
        guard isDraftConversation, messages.isEmpty else { return }
        let isPure = project.isPureChat
        self.draftProject = project
        self.workspaceName = isPure ? "Chat" : project.name
        self.workspaceUri = isPure ? nil : (project.uri.isEmpty ? nil : project.uri)
        self.currentTitle = isPure
            ? (project.isCloud ? String(localized: "云端对话") : String(localized: "新对话"))
            : project.displayName
        self.slashCommandsLoadedScopeKey = ""
        self.slashCommandsInFlightScopeKey = ""
        self.slashCommands = []
        self.settings.recordLastUsedQuickNewWorkspace(project)
        self.gitBranch = nil
        self.uncommittedFileCount = 0
        self.hasUncommittedFiles = false
        self.hasGitChanges = false
        self.trustStatus = nil

        if let session = self.draftSession {
            let updated = LocalDraftSession(
                id: session.id,
                project: project,
                draftText: inputText.isEmpty ? session.draftText : inputText,
                draftImages: session.draftImages,
                draftSlashCommands: selectedSlashCommands.isEmpty ? session.draftSlashCommands : selectedSlashCommands,
                createdAt: session.createdAt,
                updatedAt: Date()
            )
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        } else if cascadeId.hasPrefix("local_draft_") {
            let created = LocalDraftSession(
                id: cascadeId,
                project: project,
                draftText: inputText,
                draftImages: [],
                draftSlashCommands: selectedSlashCommands
            )
            self.draftSession = created
            cacheManager.saveLocalDraftSession(created)
        }

        let currentDraftKey = draftKey
        if !currentDraftKey.isEmpty {
            RoamingDraftSyncManager.shared.noteDraftMetadataChanged(localKey: currentDraftKey)
        }

        Task { @MainActor [weak self] in
            guard let self else { return }
            await self.refreshActionAvailability()
            await self.refreshProjectTrust()
        }
        self.ensureSlashCommands()
    }

    // MARK: - 会话章节目录 TOC (Antigravity 2.30.0 GetChapterTitles)

    public func refreshChapterTitles() {
        guard let url = settings.serverURL, !isLocalDraftSession, !isLoadingChapterTitles else { return }
        let currentChapters = chapters
        let ranges: [CascadeStepRange] = currentChapters.enumerated().compactMap { idx, ch in
            guard let s = ch.startStepIndex else { return nil }
            let isLast = (idx == currentChapters.count - 1)
            let rawEnd = isLast ? max(ch.endStepIndexExclusive ?? 0, stepCount) : (ch.endStepIndexExclusive ?? stepCount)
            guard rawEnd > s else { return nil }
            return CascadeStepRange(startStepIndex: s, endStepIndexExclusive: rawEnd)
        }
        guard !ranges.isEmpty else { return }
        let id = cascadeId
        isLoadingChapterTitles = true
        Task { @MainActor [weak self] in
            guard let self else { return }
            defer { self.isLoadingChapterTitles = false }
            guard let items = try? await self.apiClient.fetchChapterTitles(cascadeId: id, ranges: ranges, baseURL: url),
                  id == self.cascadeId else { return }
            var updated = self.chapterTitles
            for item in items where !item.title.isEmpty {
                updated["\(item.startStepIndex):\(item.endStepIndexExclusive)"] = item.title
                updated["start:\(item.startStepIndex)"] = item.title
            }
            self.chapterTitles = updated
        }
    }

    // MARK: - 本会话改动

    private static let changesPageLimit = 30

    public func openChangesSheet(initialTab: CascadeChangesSheet.SheetTab = .changes) {
        guard let url = settings.serverURL else { return }
        guard !isLocalDraftSession else {
            errorMessage = initialTab == .files
                ? String(localized: "新会话还没有关联文件")
                : String(localized: "新会话还没有任何改动")
            return
        }
        changesSheet = ChangesSheetState(initialTab: initialTab)
        let id = cascadeId
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let res = try await apiClient.fetchCascadeChanges(
                    cascadeId: id,
                    offset: 0,
                    limit: Self.changesPageLimit,
                    baseURL: url
                )
                guard id == self.cascadeId else { return }
                self.changesSheet = ChangesSheetState(isLoading: false, data: res, initialTab: initialTab)
            } catch {
                guard id == self.cascadeId else { return }
                self.changesSheet = ChangesSheetState(isLoading: false, error: error.localizedDescription, initialTab: initialTab)
            }
        }
    }

    public func loadMoreCascadeChanges() {
        guard let url = settings.serverURL,
              var state = changesSheet,
              let cur = state.data,
              cur.effectiveHasMore,
              !state.isLoadingMore else { return }
        state.isLoadingMore = true
        changesSheet = state
        let id = cascadeId
        let nextOffset = cur.files.count
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let page = try await apiClient.fetchCascadeChanges(
                    cascadeId: id,
                    offset: nextOffset,
                    limit: Self.changesPageLimit,
                    baseURL: url
                )
                guard id == self.cascadeId, var latest = self.changesSheet, let prev = latest.data else { return }
                var seen = Set(prev.files.map(\.fileUri))
                var mergedFiles = prev.files
                for f in page.files where seen.insert(f.fileUri).inserted {
                    mergedFiles.append(f)
                }
                let merged = CascadeChangesResponse(
                    cascadeId: prev.cascadeId.isEmpty ? page.cascadeId : prev.cascadeId,
                    files: mergedFiles,
                    additions: page.additions,
                    deletions: page.deletions,
                    hasChanges: page.hasChanges || !mergedFiles.isEmpty,
                    totalFileCount: page.totalFileCount ?? prev.totalFileCount ?? mergedFiles.count,
                    offset: page.offset,
                    hasMore: page.hasMore
                )
                latest.data = merged
                latest.isLoadingMore = false
                self.changesSheet = latest
            } catch {
                guard id == self.cascadeId, var latest = self.changesSheet else { return }
                latest.isLoadingMore = false
                self.changesSheet = latest
                self.errorMessage = error.localizedDescription
            }
        }
    }

    public func closeChangesSheet() {
        changesSheet = nil
    }

    // MARK: - Git 直接提交

    public func openGitSheet() {
        guard settings.serverURL != nil else { return }
        guard !isLocalDraftSession else {
            errorMessage = String(localized: "新会话还没有关联的工作区")
            return
        }
        gitSheet = GitSheetState()
        refreshGitStatus()
    }

    public func refreshGitStatus() {
        guard let url = settings.serverURL, var sheet = gitSheet else { return }
        sheet.isLoading = true
        sheet.error = nil
        gitSheet = sheet
        let id = cascadeId
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let st = try await apiClient.fetchGitStatus(cascadeId: id, baseURL: url)
                guard var s = self.gitSheet else { return }
                s.isLoading = false
                s.status = st
                s.error = nil
                self.gitSheet = s
            } catch {
                guard var s = self.gitSheet else { return }
                s.isLoading = false
                s.error = error.localizedDescription
                self.gitSheet = s
            }
        }
    }

    /// 直接调用网关提交（可选推送）。paths 为空表示提交全部改动。
    public func commitGit(message: String, paths: [String], push: Bool) {
        guard let url = settings.serverURL, var sheet = gitSheet, !sheet.isWorking else { return }
        sheet.isWorking = true
        sheet.actionError = nil
        gitSheet = sheet
        let id = cascadeId
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let res = try await apiClient.gitCommit(cascadeId: id, message: message, paths: paths, push: push, baseURL: url)
                guard var s = self.gitSheet else { return }
                s.isWorking = false
                s.result = res
                self.gitSheet = s
                if res.committed && res.pushError == nil {
                    AppReviewManager.shared.recordHighValueDelight(.gitCommitSucceeded, deferUntilDismiss: true)
                } else if res.pushError != nil {
                    AppReviewManager.shared.recordFriction()
                }
            } catch {
                guard var s = self.gitSheet else { return }
                s.isWorking = false
                s.actionError = error.localizedDescription
                self.gitSheet = s
                AppReviewManager.shared.recordFriction()
            }
        }
    }

    /// 提交已成功但推送失败时，单独重试推送；工作区干净但有未推送提交时也走这里。
    public func retryGitPush() {
        guard let url = settings.serverURL, var sheet = gitSheet, !sheet.isWorking else { return }
        sheet.isWorking = true
        sheet.actionError = nil
        gitSheet = sheet
        let id = cascadeId
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                _ = try await apiClient.gitPush(cascadeId: id, baseURL: url)
                guard var s = self.gitSheet else { return }
                s.isWorking = false
                if var r = s.result {
                    r.pushed = true
                    r.pushError = nil
                    s.result = r
                } else {
                    // 干净工作区直接推送：刷新状态，ahead 会归零
                    s.result = nil
                }
                self.gitSheet = s
                if s.result == nil { self.refreshGitStatus() }
                AppReviewManager.shared.recordHighValueDelight(.gitCommitSucceeded, deferUntilDismiss: true)
            } catch {
                guard var s = self.gitSheet else { return }
                s.isWorking = false
                s.actionError = error.localizedDescription
                self.gitSheet = s
                AppReviewManager.shared.recordFriction()
            }
        }
    }

    public func closeGitSheet() {
        gitSheet = nil
        AppReviewManager.shared.flushPendingPromptIfReady(delay: 0.9)
    }

    // MARK: - 斜杠命令

    private var slashCommandFetchScope: (scopeKey: String, cascadeId: String?, workspaceUri: String?, projectId: String?) {
        if !isDraftConversation && !cascadeId.isEmpty {
            return ("c:\(cascadeId)", cascadeId, nil, nil)
        }
        let proj = draftProject ?? draftSession?.project
        if let proj, !proj.isPureChat {
            let pid = (proj.rawId?.isEmpty == false) ? proj.rawId : nil
            let uri = proj.uri.isEmpty ? nil : proj.uri
            if pid != nil || uri != nil {
                return ("d:\(pid ?? uri ?? "")", nil, uri, pid)
            }
        }
        return ("global", nil, nil, nil)
    }

    /// 首次键入 "/" 时按当前会话/工作区作用域懒加载命令列表；多机 Hub 下自动命中目标节点技能。
    public func ensureSlashCommands() {
        guard let url = settings.serverURL else { return }
        let scope = slashCommandFetchScope
        let scopedCacheKey = "\(url.absoluteString)|\(scope.scopeKey)"
        if slashCommandsLoadedScopeKey == scopedCacheKey && !slashCommands.isEmpty {
            return
        }
        if let scopedCached = Self.cachedSlashCommandsByServer[scopedCacheKey], !scopedCached.isEmpty {
            slashCommands = scopedCached
            slashCommandsLoadedScopeKey = scopedCacheKey
            return
        }
        // 切换作用域时先丢弃上一个工作区的局部技能，仅保留纯净全局缓存首帧防抖动
        if slashCommandsLoadedScopeKey != scopedCacheKey {
            if let globalFallback = Self.cachedSlashCommandsByServer[url.absoluteString], !globalFallback.isEmpty {
                slashCommands = globalFallback
            } else {
                slashCommands = []
            }
        }
        if isLoadingSlashCommands && slashCommandsInFlightScopeKey == scopedCacheKey {
            return
        }
        slashCommandsInFlightScopeKey = scopedCacheKey
        isLoadingSlashCommands = true
        Task { @MainActor [weak self] in
            guard let self else { return }
            defer {
                if self.slashCommandsInFlightScopeKey == scopedCacheKey {
                    self.slashCommandsInFlightScopeKey = ""
                    self.isLoadingSlashCommands = false
                }
            }
            if let list = try? await self.apiClient.fetchSlashCommands(
                baseURL: url,
                cascadeId: scope.cascadeId,
                workspaceUri: scope.workspaceUri,
                projectId: scope.projectId
            ) {
                if !list.isEmpty {
                    Self.cachedSlashCommandsByServer[scopedCacheKey] = list
                    if scope.scopeKey == "global" {
                        Self.cachedSlashCommandsByServer[url.absoluteString] = list
                    }
                }
                if self.slashCommandFetchScope.scopeKey == scope.scopeKey {
                    self.slashCommands = list
                    self.slashCommandsLoadedScopeKey = scopedCacheKey
                }
            }
        }
    }

    /// 仅剥离光标处正在输入的 "/xx"，不选中命令芯片（供 /workflow 模板弹窗等本地入口复用）。
    public func stripTrailingSlashQuery(cursorUTF16Offset: Int? = nil) {
        let stripped = SlashCommandFilter.stripQuery(from: inputText, cursorUTF16Offset: cursorUTF16Offset)
        inputText = stripped.text
        pendingCursorUTF16Offset = stripped.newCursorUTF16Offset
        inputSelectionUTF16 = NSRange(location: stripped.newCursorUTF16Offset, length: 0)
    }

    /// 应用 Workflow 模板：
    /// - 若模板以已注册斜杠命令（含 `/btw`、系统命令或技能）开头，自动将其挂载为结构化斜杠胶囊（完整保留输入框已有正文）；
    /// - 剩余提示词正文再按原逻辑追加并高亮首个 `[占位符]`；
    /// - 纯提示词模板或内置 `/workflow` 文本模板沿用原追加逻辑。
    public func applyWorkflowTemplate(_ templatePrompt: String) {
        if let extracted = WorkflowTemplateDefaults.extractLeadingSlashCommands(
            from: templatePrompt,
            availableCommands: slashCommands
        ) {
            mountSlashCommandsFromWorkflow(extracted.commands)
            let rest = extracted.remainingPrompt
            if !rest.isEmpty {
                let merged = WorkflowTemplateDefaults.appendToInput(existing: inputText, templatePrompt: rest)
                inputText = merged.text
                let endUTF16 = (merged.text as NSString).length
                pendingCursorUTF16Offset = endUTF16
                inputSelectionUTF16 = NSRange(location: endUTF16, length: 0)
                pendingPlaceholderSearchStartUTF16 = merged.insertedUTF16Offset
                pendingSelectFirstPlaceholder = true
            } else {
                focusInputTrigger += 1
            }
            return
        }
        let merged = WorkflowTemplateDefaults.appendToInput(existing: inputText, templatePrompt: templatePrompt)
        inputText = merged.text
        let endUTF16 = (merged.text as NSString).length
        pendingCursorUTF16Offset = endUTF16
        inputSelectionUTF16 = NSRange(location: endUTF16, length: 0)
        pendingPlaceholderSearchStartUTF16 = merged.insertedUTF16Offset
        pendingSelectFirstPlaceholder = true
    }

    /// 幂等挂载来自 Workflow 快捷模板的斜杠命令胶囊（不反选取消，保持 `/btw` 与主会话命令互斥，并完整保留已有输入正文）。
    private func mountSlashCommandsFromWorkflow(_ commands: [SlashCommandOption]) {
        guard !commands.isEmpty else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        markDraftMutated()
        for command in commands {
            let isBtw = command.name.lowercased() == "btw"
            if isBtw {
                selectedSlashCommands = [command]
                break
            } else {
                selectedSlashCommands.removeAll { $0.name.lowercased() == "btw" }
                if !selectedSlashCommands.contains(where: { $0.name.lowercased() == command.name.lowercased() }) {
                    selectedSlashCommands.append(command)
                    SlashUsageLocalStore.record(command.name)
                }
            }
        }
        saveCurrentDraft(includeImages: false)
        let key = draftKey
        if !key.isEmpty && !selectedSlashCommands.isEmpty {
            RoamingDraftSyncManager.shared.noteLocalComposerTokensChanged(localKey: key)
        }
    }

    /// 选中/反选命令：精准剥离光标处触发菜单的 "/xx"，保留前后已输入的正文；支持叠加多个有序命令。
    /// `/btw` 与主会话命令互斥，选中时独立占位，选中其他命令时自动清掉 `/btw`。
    public func selectSlashCommand(_ command: SlashCommandOption, cursorUTF16Offset: Int? = nil) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        slashHighlightedIndex = nil
        markDraftMutated()
        let stripped = SlashCommandFilter.stripQuery(from: inputText, cursorUTF16Offset: cursorUTF16Offset)
        let isBtw = command.name.lowercased() == "btw"
        if isBtw {
            if selectedSlashCommands.count == 1 && selectedSlashCommands[0].name.lowercased() == "btw" {
                selectedSlashCommands = []
            } else {
                selectedSlashCommands = [command]
            }
        } else {
            selectedSlashCommands.removeAll { $0.name.lowercased() == "btw" }
            if let existingIdx = selectedSlashCommands.firstIndex(where: { $0.name == command.name }) {
                selectedSlashCommands.remove(at: existingIdx)
            } else {
                selectedSlashCommands.append(command)
                SlashUsageLocalStore.record(command.name)
            }
        }
        if inputText != stripped.text {
            inputText = stripped.text
        }
        pendingCursorUTF16Offset = stripped.newCursorUTF16Offset
        inputSelectionUTF16 = NSRange(location: stripped.newCursorUTF16Offset, length: 0)
        saveCurrentDraft(includeImages: false)
        let key = draftKey
        if !key.isEmpty && !selectedSlashCommands.isEmpty {
            RoamingDraftSyncManager.shared.noteLocalComposerTokensChanged(localKey: key)
        }
        focusInputTrigger += 1
    }

    public func removeSlashCommand(_ command: SlashCommandOption) {
        markDraftMutated()
        selectedSlashCommands.removeAll { $0.name == command.name }
        saveCurrentDraft(includeImages: false)
    }

    public func clearSlashCommands() {
        markDraftMutated()
        selectedSlashCommands = []
        saveCurrentDraft(includeImages: false)
    }

    // MARK: - 导出 Markdown

    /// 直接导出单条消息气泡的纯净 Markdown 原文（本地直出、零网络请求、不含历史轮次与工具流水）。
    public func exportMessageMarkdown(_ markdown: String) {
        let cleaned = MarkdownExportWriter.prepareMessageMarkdown(markdown)
        guard !cleaned.isEmpty else {
            errorMessage = String(localized: "会话内容为空，无法导出")
            return
        }
        let title = MarkdownExportWriter.preferredTitle(sessionTitle: currentTitle, markdown: cleaned)
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let file = try await Task.detached(priority: .userInitiated) {
                    try MarkdownExportWriter.write(markdown: cleaned, title: title)
                }.value
                self.exportedMarkdownFile = ExportedMarkdownFile(url: file)
            } catch {
                self.errorMessage = String(localized: "导出失败: \(error.localizedDescription)")
            }
        }
    }

    public func exportMarkdown() {
        guard let url = settings.serverURL else { return }
        guard !isLocalDraftSession else {
            errorMessage = String(localized: "新会话还没有内容可导出")
            return
        }
        let id = cascadeId
        let title = currentTitle
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let md = try await apiClient.exportConversationMarkdown(cascadeId: id, baseURL: url)
                guard !md.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                    self.errorMessage = String(localized: "会话内容为空，无法导出")
                    return
                }
                let file = try await Task.detached(priority: .userInitiated) {
                    try MarkdownExportWriter.write(markdown: md, title: title)
                }.value
                self.exportedMarkdownFile = ExportedMarkdownFile(url: file)
            } catch {
                self.errorMessage = String(localized: "导出失败: \(error.localizedDescription)")
            }
        }
    }
}

/// 把导出的 Markdown 写到临时目录，文件名取会话标题或正文首行标题。
public enum MarkdownExportWriter {
    private static let genericTitles: Set<String> = [
        "新对话", "新会话", "会话", "会话详情",
        "New Chat", "New Conversation", "Conversation", "Conversation Details"
    ]

    /// 规范化单条消息的 Markdown 文本：去除首尾空白并补齐单个结尾换行，原样保留标题、表格、代码块与公式。
    static func prepareMessageMarkdown(_ markdown: String) -> String {
        let trimmed = markdown.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        return trimmed + "\n"
    }

    /// 优先取非占位的会话标题；若会话标题为空或为通用占位名，则提取正文首条非空标题/文本行。
    static func preferredTitle(sessionTitle: String, markdown: String) -> String {
        let trimmedTitle = sessionTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedTitle.isEmpty && !genericTitles.contains(trimmedTitle) {
            return trimmedTitle
        }
        var inCodeFence = false
        for rawLine in markdown.split(omittingEmptySubsequences: false, whereSeparator: \.isNewline) {
            let line = rawLine.trimmingCharacters(in: .whitespacesAndNewlines)
            if line.hasPrefix("```") || line.hasPrefix("~~~") {
                inCodeFence.toggle()
                continue
            }
            if inCodeFence || line.isEmpty { continue }
            if line.allSatisfy({ $0 == "-" || $0 == "*" || $0 == "_" || $0 == "=" }) { continue }
            var candidate = line
            while let first = candidate.first, "#>-*+ \t".contains(first) {
                candidate.removeFirst()
            }
            candidate = candidate
                .replacingOccurrences(of: "**", with: "")
                .replacingOccurrences(of: "__", with: "")
                .replacingOccurrences(of: "`", with: "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            if !candidate.isEmpty {
                return candidate
            }
        }
        return ""
    }

    /// 去掉路径与保留字符，限制长度，空标题回退到固定名。
    static func safeFileName(_ title: String) -> String {
        let reserved = CharacterSet(charactersIn: "\\/:*?\"<>|").union(.controlCharacters)
        var cleaned = title.unicodeScalars.map { reserved.contains($0) ? " " : String($0) }.joined()
        cleaned = cleaned.split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
        cleaned = String(cleaned.prefix(60)).trimmingCharacters(in: CharacterSet(charactersIn: ". ").union(.whitespaces))
        return cleaned.isEmpty ? "conversation" : cleaned
    }

    static func write(markdown: String, title: String) throws -> URL {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("markdown-exports", isDirectory: true)
        // 清掉旧导出，避免临时目录无限增长
        try? FileManager.default.removeItem(at: dir)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let file = dir.appendingPathComponent("\(safeFileName(title)).md")
        try markdown.write(to: file, atomically: true, encoding: .utf8)
        return file
    }
}
