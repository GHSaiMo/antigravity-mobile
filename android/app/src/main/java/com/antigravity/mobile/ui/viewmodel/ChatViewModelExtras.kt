package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.CascadeChangesResponse
import com.antigravity.mobile.data.model.CascadeStepRange
import com.antigravity.mobile.data.model.ConversationChapter
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.GitCommitResponse
import com.antigravity.mobile.data.model.GitStatusResponse
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.SlashCommandOption
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString

/** 「本会话改动」浮窗状态。 */
data class ChangesSheetState(
    val isLoading: Boolean = true,
    val isLoadingMore: Boolean = false,
    val data: CascadeChangesResponse? = null,
    val error: String? = null
)

/** Git 提交浮窗状态。 */
data class GitSheetState(
    val isLoading: Boolean = true,
    val status: GitStatusResponse? = null,
    val error: String? = null,
    val isWorking: Boolean = false,
    val result: GitCommitResponse? = null,
    val actionError: String? = null
)

private fun String.isLocalDraft(): Boolean = isBlank() || startsWith("local_draft_") || startsWith("draft_")

// region 快捷按钮可见性

/** 探测当前会话是否有 Git 改动、是否有本会话文件改动及全局后台任务；探测失败（纯对话、非 Git 目录、接口缺失）一律视为没有。 */
suspend fun ChatViewModel.refreshActionAvailability(changesSupported: Boolean) {
    val cascadeId = _uiState.value.cascadeId
    val bgTasks = apiClient.fetchGlobalBackgroundTasks().getOrNull()
    if (cascadeId.isLocalDraft()) {
        val draftProj = currentDraftProject
        val draftUri = draftProj?.takeIf { !it.isPureChat }?.uri?.takeIf { it.isNotBlank() }
        val draftGit = if (draftUri != null) apiClient.getGitStatusByWorkspace(draftUri).getOrNull() else null
        if (_uiState.value.cascadeId != cascadeId) return
        val draftBranch = draftGit?.branch?.trim()?.takeIf { it.isNotEmpty() }
        val draftDirty = draftGit?.files?.size ?: 0
        _uiState.value = _uiState.value.copy(
            hasGitChanges = false,
            hasUncommittedFiles = draftDirty > 0,
            gitBranch = draftBranch,
            uncommittedFileCount = draftDirty,
            hasSessionChanges = false,
            globalBackgroundTasks = bgTasks ?: _uiState.value.globalBackgroundTasks
        )
        return
    }
    val git = apiClient.getGitStatus(cascadeId).getOrNull()
    val changes = if (changesSupported) apiClient.getCascadeChanges(cascadeId, summaryOnly = true).getOrNull() else null
    if (_uiState.value.cascadeId != cascadeId) return
    val dirtyCount = git?.files?.size ?: 0
    val hasFiles = dirtyCount > 0
    val prs = git?.pullRequests.orEmpty()
    val firstPrNum = prs.firstOrNull()?.number ?: 0
    val chipLabel = when {
        firstPrNum > 0 && hasFiles -> "Commit · #$firstPrNum"
        firstPrNum > 0 -> "PR #$firstPrNum"
        else -> "Commit"
    }
    _uiState.value = _uiState.value.copy(
        hasGitChanges = hasFiles || prs.isNotEmpty(),
        hasUncommittedFiles = hasFiles,
        gitBranch = git?.branch?.trim()?.takeIf { it.isNotEmpty() },
        uncommittedFileCount = dirtyCount,
        gitChipLabel = chipLabel,
        hasSessionChanges = changes?.hasChanges == true,
        globalBackgroundTasks = bgTasks ?: _uiState.value.globalBackgroundTasks
    )
}

/** 本地草稿态（首条消息发送前）就地切换绑定的工作区或纯 Chat，零网关开销。 */
fun ChatViewModel.switchDraftProject(project: ProjectItem) {
    val state = _uiState.value
    if (!state.cascadeId.isLocalDraft() || state.messages.isNotEmpty()) return
    val isPure = project.isPureChat
    val nextTitle = if (isPure) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.displayName
    val nextWs = if (isPure) "Chat" else project.name
    currentDraftProject = project
    slashCommandsLoadedScopeKey = ""
    slashCommandsInFlightScopeKey = ""
    _uiState.value = state.copy(
        title = nextTitle,
        workspaceName = nextWs,
        workspaceFolder = if (isPure) null else project.path.takeIf { it.isNotBlank() },
        draftProject = project,
        slashCommands = emptyList(),
        gitBranch = null,
        uncommittedFileCount = 0,
        hasUncommittedFiles = false,
        hasGitChanges = false,
        trustStatus = null
    )
    prefs?.let { p ->
        p.recordLastUsedQuickNewWorkspace(project)
        val existing = p.getLocalDraftSession(state.cascadeId)
        val updated = if (existing != null) {
            existing.copy(project = project, updatedAtEpochMs = System.currentTimeMillis())
        } else {
            com.antigravity.mobile.data.model.LocalDraftSession(
                id = state.cascadeId,
                project = project,
                draftText = _inputText.value
            )
        }
        p.saveLocalDraftSession(updated)
    }
    draftSyncManager?.onLocalAttachmentChanged(state.cascadeId)
    viewModelScope.launch {
        refreshActionAvailability(changesSupported = false)
        refreshProjectTrust()
    }
    ensureSlashCommands()
}

private const val DRAFT_PROJECTS_FETCH_TTL_MS = 20_000L

/** 立即从本地偏好缓存同步工作区列表，供非启动台空态下拉菜单首帧零等待展示。 */
fun ChatViewModel.syncDraftSwitchProjectsFromCache() {
    val raw = prefs?.cachedProjectsJson?.takeIf { it.isNotBlank() } ?: return
    val decoded = runCatching { apiClient.json.decodeFromString<List<ProjectItem>>(raw) }.getOrNull()
    if (!decoded.isNullOrEmpty() && decoded != _draftSwitchProjects.value) {
        _draftSwitchProjects.value = decoded
    }
}

/** 后台静默刷新工作区列表并回写偏好缓存（20s TTL 节流，不阻塞进入动效）。 */
fun ChatViewModel.refreshDraftSwitchProjects(force: Boolean = false, delayMs: Long = 0L) {
    syncDraftSwitchProjectsFromCache()
    val startEpoch = GatewayRuntimeState.epoch
    val nowMs = System.currentTimeMillis()
    if (!force &&
        lastDraftSwitchProjectsFetchEpoch == startEpoch &&
        _draftSwitchProjects.value.isNotEmpty() &&
        (nowMs - lastDraftSwitchProjectsFetchAtMs) < DRAFT_PROJECTS_FETCH_TTL_MS
    ) {
        return
    }
    if (draftSwitchProjectsFetchJob?.isActive == true) return
    val p = prefs
    if (p != null && !p.isPaired()) return
    _isLoadingDraftSwitchProjects.value = _draftSwitchProjects.value.isEmpty()
    draftSwitchProjectsFetchJob = viewModelScope.launch {
        try {
            if (delayMs > 0L) delay(delayMs)
            val fetched = apiClient.fetchProjects().getOrNull()
            if (GatewayRuntimeState.epoch != startEpoch) return@launch
            if (!fetched.isNullOrEmpty()) {
                _draftSwitchProjects.value = fetched
                lastDraftSwitchProjectsFetchAtMs = System.currentTimeMillis()
                lastDraftSwitchProjectsFetchEpoch = startEpoch
                p?.let { prefsMgr ->
                    withContext(Dispatchers.IO) {
                        runCatching {
                            val encoded = apiClient.json.encodeToString(fetched)
                            if (GatewayRuntimeState.epoch == startEpoch) {
                                prefsMgr.cachedProjectsJson = encoded
                            }
                        }
                    }
                }
            }
        } finally {
            _isLoadingDraftSwitchProjects.value = false
        }
    }
}

fun ChatViewModel.updateGlobalBackgroundTasks(tasks: List<com.antigravity.mobile.data.model.GlobalBackgroundTaskItem>) {
    _uiState.value = _uiState.value.copy(globalBackgroundTasks = tasks)
}

/** 异步拉取 Antigravity 2.30.0 GetChapterTitles 章节语义标题并更新到 UI 状态。 */
fun ChatViewModel.refreshChapterTitles(chapters: List<ConversationChapter>) {
    val state = _uiState.value
    val cascadeId = state.cascadeId
    if (cascadeId.isLocalDraft() || state.isLoadingChapterTitles || chapters.isEmpty()) return
    val ranges = chapters.mapIndexedNotNull { idx, ch ->
        val s = ch.startStepIndex ?: return@mapIndexedNotNull null
        val isLast = idx == chapters.lastIndex
        val rawEnd = if (isLast) maxOf(ch.endStepIndexExclusive ?: 0, state.stepCount) else (ch.endStepIndexExclusive ?: state.stepCount)
        if (rawEnd <= s) null else CascadeStepRange(startStepIndex = s, endStepIndexExclusive = rawEnd)
    }
    if (ranges.isEmpty()) return

    _uiState.value = _uiState.value.copy(isLoadingChapterTitles = true)
    viewModelScope.launch {
        apiClient.getChapterTitles(cascadeId, ranges)
            .onSuccess { items ->
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                val updated = _uiState.value.chapterTitles.toMutableMap()
                for (item in items) {
                    val title = item.title.trim()
                    if (title.isNotEmpty()) {
                        updated["${item.startStepIndex}:${item.endStepIndexExclusive}"] = title
                        updated["start:${item.startStepIndex}"] = title
                    }
                }
                _uiState.value = _uiState.value.copy(
                    chapterTitles = updated,
                    isLoadingChapterTitles = false
                )
            }
            .onFailure {
                if (_uiState.value.cascadeId == cascadeId) {
                    _uiState.value = _uiState.value.copy(isLoadingChapterTitles = false)
                }
            }
    }
}

// endregion

// region 本会话改动

private const val CHANGES_PAGE_LIMIT = 30

fun ChatViewModel.openChangesSheet() {
    val cascadeId = _uiState.value.cascadeId
    if (cascadeId.isLocalDraft()) {
        _uiState.value = _uiState.value.copy(errorMessage = "新会话还没有任何改动".loc)
        return
    }
    _uiState.value = _uiState.value.copy(changesSheet = ChangesSheetState())
    viewModelScope.launch {
        apiClient.getCascadeChanges(cascadeId, offset = 0, limit = CHANGES_PAGE_LIMIT)
            .onSuccess { res ->
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                _uiState.value = _uiState.value.copy(changesSheet = ChangesSheetState(isLoading = false, data = res))
            }
            .onFailure { err ->
                if (_uiState.value.cascadeId != cascadeId) return@onFailure
                _uiState.value = _uiState.value.copy(
                    changesSheet = ChangesSheetState(isLoading = false, error = err.message ?: "加载失败".loc)
                )
            }
    }
}

fun ChatViewModel.loadMoreCascadeChanges() {
    val cascadeId = _uiState.value.cascadeId
    val curSheet = _uiState.value.changesSheet ?: return
    val curData = curSheet.data ?: return
    if (!curData.effectiveHasMore || curSheet.isLoadingMore) return
    _uiState.value = _uiState.value.copy(changesSheet = curSheet.copy(isLoadingMore = true))
    val nextOffset = curData.files.size
    viewModelScope.launch {
        apiClient.getCascadeChanges(cascadeId, offset = nextOffset, limit = CHANGES_PAGE_LIMIT)
            .onSuccess { page ->
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                val latestSheet = _uiState.value.changesSheet ?: return@onSuccess
                val prevData = latestSheet.data ?: return@onSuccess
                val seen = prevData.files.map { it.fileUri }.toHashSet()
                val mergedFiles = prevData.files + page.files.filter { it.fileUri.isBlank() || seen.add(it.fileUri) }
                val merged = prevData.copy(
                    files = mergedFiles,
                    additions = page.additions,
                    deletions = page.deletions,
                    hasChanges = page.hasChanges || mergedFiles.isNotEmpty(),
                    totalFileCount = page.totalFileCount ?: prevData.totalFileCount ?: mergedFiles.size,
                    offset = page.offset,
                    hasMore = page.hasMore
                )
                _uiState.value = _uiState.value.copy(
                    changesSheet = latestSheet.copy(isLoadingMore = false, data = merged)
                )
            }
            .onFailure { err ->
                if (_uiState.value.cascadeId != cascadeId) return@onFailure
                val latestSheet = _uiState.value.changesSheet ?: return@onFailure
                _uiState.value = _uiState.value.copy(
                    changesSheet = latestSheet.copy(isLoadingMore = false),
                    errorMessage = err.message ?: "加载失败".loc
                )
            }
    }
}

fun ChatViewModel.closeChangesSheet() {
    _uiState.value = _uiState.value.copy(changesSheet = null)
}

// endregion

// region Git 直接提交

fun ChatViewModel.openGitSheet() {
    val cascadeId = _uiState.value.cascadeId
    if (cascadeId.isLocalDraft()) {
        _uiState.value = _uiState.value.copy(errorMessage = "新会话还没有关联的工作区".loc)
        return
    }
    _uiState.value = _uiState.value.copy(gitSheet = GitSheetState())
    refreshGitStatus()
}

fun ChatViewModel.refreshGitStatus() {
    val cascadeId = _uiState.value.cascadeId
    val current = _uiState.value.gitSheet ?: return
    _uiState.value = _uiState.value.copy(gitSheet = current.copy(isLoading = true, error = null))
    viewModelScope.launch {
        apiClient.getGitStatus(cascadeId)
            .onSuccess { st ->
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                val sheet = _uiState.value.gitSheet ?: return@onSuccess
                _uiState.value = _uiState.value.copy(gitSheet = sheet.copy(isLoading = false, status = st, error = null))
            }
            .onFailure { err ->
                if (_uiState.value.cascadeId != cascadeId) return@onFailure
                val sheet = _uiState.value.gitSheet ?: return@onFailure
                _uiState.value = _uiState.value.copy(
                    gitSheet = sheet.copy(isLoading = false, error = err.message ?: "加载失败".loc)
                )
            }
    }
}

/** 直接调用网关提交（可选推送）。paths 为空表示提交全部改动。 */
fun ChatViewModel.commitGit(message: String, paths: List<String>, push: Boolean) {
    val cascadeId = _uiState.value.cascadeId
    val sheet = _uiState.value.gitSheet ?: return
    if (sheet.isWorking) return
    _uiState.value = _uiState.value.copy(gitSheet = sheet.copy(isWorking = true, actionError = null))
    viewModelScope.launch {
        apiClient.gitCommit(cascadeId, message, paths, push)
            .onSuccess { res ->
                if (res.pushError.isNullOrBlank()) {
                    com.antigravity.mobile.data.service.AppReviewManager.recordHighValueDelight(
                        com.antigravity.mobile.data.service.ReviewHighValueMoment.GIT_COMMIT_SUCCEEDED,
                        deferUntilDismiss = true
                    )
                } else {
                    com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                }
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                val s = _uiState.value.gitSheet ?: return@onSuccess
                _uiState.value = _uiState.value.copy(gitSheet = s.copy(isWorking = false, result = res))
            }
            .onFailure { err ->
                com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                if (_uiState.value.cascadeId != cascadeId) return@onFailure
                val s = _uiState.value.gitSheet ?: return@onFailure
                _uiState.value = _uiState.value.copy(
                    gitSheet = s.copy(isWorking = false, actionError = err.message ?: "提交失败".loc)
                )
            }
    }
}

/** 提交已成功但推送失败时，单独重试推送。 */
fun ChatViewModel.retryGitPush() {
    val cascadeId = _uiState.value.cascadeId
    val sheet = _uiState.value.gitSheet ?: return
    if (sheet.isWorking) return
    _uiState.value = _uiState.value.copy(gitSheet = sheet.copy(isWorking = true, actionError = null))
    viewModelScope.launch {
        apiClient.gitPush(cascadeId)
            .onSuccess {
                com.antigravity.mobile.data.service.AppReviewManager.recordHighValueDelight(
                    com.antigravity.mobile.data.service.ReviewHighValueMoment.GIT_COMMIT_SUCCEEDED,
                    deferUntilDismiss = true
                )
                if (_uiState.value.cascadeId != cascadeId) return@onSuccess
                val s = _uiState.value.gitSheet ?: return@onSuccess
                _uiState.value = _uiState.value.copy(
                    gitSheet = s.copy(isWorking = false, result = s.result?.copy(pushed = true, pushError = null))
                )
            }
            .onFailure { err ->
                com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                if (_uiState.value.cascadeId != cascadeId) return@onFailure
                val s = _uiState.value.gitSheet ?: return@onFailure
                _uiState.value = _uiState.value.copy(
                    gitSheet = s.copy(isWorking = false, actionError = err.message ?: "推送失败".loc)
                )
            }
    }
}

fun ChatViewModel.closeGitSheet() {
    _uiState.value = _uiState.value.copy(gitSheet = null)
    com.antigravity.mobile.data.service.AppReviewManager.flushPendingPromptIfReady()
}

/** 回退到「让 Agent 来提交」：保留原有行为，适合需要 Agent 理解改动并写提交信息的场景。 */
fun ChatViewModel.delegateCommitToAgent() {
    closeGitSheet()
    insertCommitAndPush()
}

// endregion

// region 导出 Markdown

/** 导出当前会话为 Markdown 文本；成功后在主线程回调，失败时写入 errorMessage。 */
fun ChatViewModel.exportMarkdown(onReady: (title: String, markdown: String) -> Unit) {
    val state = _uiState.value
    if (state.cascadeId.isLocalDraft()) {
        _uiState.value = state.copy(errorMessage = "新会话还没有内容可导出".loc)
        return
    }
    viewModelScope.launch {
        apiClient.exportConversationMarkdown(state.cascadeId)
            .onSuccess { md ->
                if (_uiState.value.cascadeId != state.cascadeId) return@onSuccess
                if (md.isBlank()) {
                    _uiState.value = _uiState.value.copy(errorMessage = "会话内容为空，无法导出".loc)
                } else {
                    onReady(state.title, md)
                }
            }
            .onFailure { err ->
                if (_uiState.value.cascadeId != state.cascadeId) return@onFailure
                _uiState.value = _uiState.value.copy(errorMessage = "导出失败: %s".loc(err.message.orEmpty()))
            }
    }
}

// endregion

// region 斜杠命令

private data class SlashCommandFetchScope(
    val key: String,
    val cascadeId: String? = null,
    val workspaceUri: String? = null,
    val projectId: String? = null
)

private fun ChatViewModel.currentSlashCommandScope(): SlashCommandFetchScope {
    val cid = _uiState.value.cascadeId
    if (cid.isNotBlank() && !cid.startsWith("local_draft_") && !cid.startsWith("draft_")) {
        return SlashCommandFetchScope(key = "c:$cid", cascadeId = cid)
    }
    val proj = currentDraftProject
    if (proj != null && !proj.isPureChat) {
        val pid = proj.rawId?.takeIf { it.isNotBlank() }
        val uri = proj.uri.takeIf { it.isNotBlank() }
        if (pid != null || uri != null) {
            return SlashCommandFetchScope(key = "d:${pid ?: uri}", workspaceUri = uri, projectId = pid)
        }
    }
    return SlashCommandFetchScope(key = "global")
}

/** 首次键入 "/" 或切换不同节点会话时按当前会话/工作区作用域懒加载命令列表；多机 Hub 下自动命中目标节点技能。 */
fun ChatViewModel.ensureSlashCommands() {
    val st = _uiState.value
    val scope = currentSlashCommandScope()
    if (slashCommandsLoadedScopeKey == scope.key && st.slashCommands.isNotEmpty()) return
    if (st.isLoadingSlashCommands && slashCommandsInFlightScopeKey == scope.key) return
    val scopeChanged = slashCommandsLoadedScopeKey.isNotEmpty() && slashCommandsLoadedScopeKey != scope.key
    slashCommandsInFlightScopeKey = scope.key
    _uiState.value = st.copy(
        slashCommands = if (scopeChanged) emptyList() else st.slashCommands,
        isLoadingSlashCommands = true
    )
    viewModelScope.launch {
        apiClient.getSlashCommands(
            cascadeId = scope.cascadeId,
            workspaceUri = scope.workspaceUri,
            projectId = scope.projectId
        )
            .onSuccess { list ->
                if (currentSlashCommandScope().key == scope.key) {
                    slashCommandsLoadedScopeKey = scope.key
                    if (slashCommandsInFlightScopeKey == scope.key) slashCommandsInFlightScopeKey = ""
                    _uiState.value = _uiState.value.copy(slashCommands = list, isLoadingSlashCommands = false)
                } else if (slashCommandsInFlightScopeKey == scope.key) {
                    slashCommandsInFlightScopeKey = ""
                    _uiState.value = _uiState.value.copy(isLoadingSlashCommands = false)
                }
            }
            .onFailure {
                if (slashCommandsInFlightScopeKey == scope.key) {
                    slashCommandsInFlightScopeKey = ""
                    _uiState.value = _uiState.value.copy(isLoadingSlashCommands = false)
                }
            }
    }
}

/** 仅剥离光标处正在输入的 "/xx"，不挂载命令芯片（供 /workflow 模板弹窗等本地入口复用），返回剥离后的新光标位置。 */
fun ChatViewModel.stripTrailingSlashQuery(cursorOffset: Int? = null): Int {
    val currentText = _inputText.value
    val targetCursor = cursorOffset ?: currentText.length
    val (cleaned, nextCursor) = com.antigravity.mobile.data.model.SlashCommandFilter.stripQuery(currentText, targetCursor)
    _inputText.value = cleaned
    return nextCursor
}

/**
 * 应用 Workflow 模板到当前输入栏：
 * - 若模板以已注册斜杠命令（含 `/btw`、系统命令或技能）开头，自动将其挂载为结构化斜杠胶囊（完整保留已有正文）；
 * - 若模板在斜杠之后还有剩余提示词，再按原逻辑追加并返回新追加片段的起始字符偏移，供定位首个 `[占位符]`；
 * - 若仅挂载斜杠命令而无追加正文，返回 `null`（不改动已有输入文本，直接聚焦输入栏）。
 */
fun ChatViewModel.appendWorkflowTemplate(templatePrompt: String): Int? {
    val extracted = com.antigravity.mobile.data.model.WorkflowTemplateDefaults.extractLeadingSlashCommands(
        templatePrompt = templatePrompt,
        availableCommands = _uiState.value.slashCommands
    )
    if (extracted != null) {
        val (commands, remainingPrompt) = extracted
        mountSlashCommandsFromWorkflow(commands)
        if (remainingPrompt.isEmpty()) {
            return null
        }
        val (merged, insertedStart) = com.antigravity.mobile.data.model.WorkflowTemplateDefaults.appendToInput(
            existing = _inputText.value,
            templatePrompt = remainingPrompt
        )
        onInputTextChanged(merged)
        return insertedStart
    }
    val (merged, insertedStart) = com.antigravity.mobile.data.model.WorkflowTemplateDefaults.appendToInput(
        existing = _inputText.value,
        templatePrompt = templatePrompt
    )
    onInputTextChanged(merged)
    return insertedStart
}

/** 幂等挂载来自 Workflow 模板的斜杠命令胶囊（不反选取消，保持 `/btw` 与主会话命令互斥，并完整保留已有正文）。 */
private fun ChatViewModel.mountSlashCommandsFromWorkflow(commands: List<SlashCommandOption>) {
    if (commands.isEmpty()) return
    var updated = _uiState.value.selectedSlashCommands
    for (command in commands) {
        if (command.name.equals("btw", ignoreCase = true)) {
            updated = listOf(command)
            break
        } else {
            val withoutBtw = updated.filterNot { it.name.equals("btw", ignoreCase = true) }
            if (withoutBtw.none { it.name.equals(command.name, ignoreCase = true) }) {
                updated = withoutBtw + command
            } else {
                updated = withoutBtw
            }
        }
    }
    _uiState.value = _uiState.value.copy(
        selectedSlashCommands = updated,
        focusInputTrigger = _uiState.value.focusInputTrigger + 1
    )
    val cid = _uiState.value.cascadeId
    if (cid.startsWith("local_draft_")) {
        saveDraftFor(targetCid = cid, text = _inputText.value)
    }
}

/**
 * 选中/反选命令：仅剥离光标处正在输入的 "/xx"，完整保留前后正文；支持叠加多个有序命令。
 * `/btw` 与主会话命令互斥，选中时独立占位，选中其他命令时自动清掉 `/btw`。
 * 返回剥离后的新光标位置，便于输入栏就地还原光标。
 */
fun ChatViewModel.selectSlashCommand(command: SlashCommandOption, cursorOffset: Int? = null): Int {
    val currentText = _inputText.value
    val targetCursor = cursorOffset ?: currentText.length
    val (cleaned, nextCursor) = com.antigravity.mobile.data.model.SlashCommandFilter.stripQuery(currentText, targetCursor)
    val current = _uiState.value.selectedSlashCommands
    val updated = if (command.name.equals("btw", ignoreCase = true)) {
        if (current.size == 1 && current[0].name.equals("btw", ignoreCase = true)) {
            emptyList()
        } else {
            listOf(command)
        }
    } else {
        val withoutBtw = current.filterNot { it.name.equals("btw", ignoreCase = true) }
        if (withoutBtw.any { it.name == command.name }) {
            withoutBtw.filterNot { it.name == command.name }
        } else {
            withoutBtw + command
        }
    }
    _uiState.value = _uiState.value.copy(
        selectedSlashCommands = updated,
        focusInputTrigger = _uiState.value.focusInputTrigger + 1
    )
    if (cleaned != currentText) {
        _inputText.value = cleaned
    }
    val cid = _uiState.value.cascadeId
    if (cid.startsWith("local_draft_")) {
        saveDraftFor(targetCid = cid, text = cleaned)
    }
    return nextCursor
}

fun ChatViewModel.removeSlashCommand(command: SlashCommandOption) {
    _uiState.value = _uiState.value.copy(
        selectedSlashCommands = _uiState.value.selectedSlashCommands.filterNot { it.name == command.name }
    )
    val cid = _uiState.value.cascadeId
    if (cid.startsWith("local_draft_")) {
        saveDraftFor(targetCid = cid, text = _inputText.value)
    }
}

fun ChatViewModel.clearSlashCommands() {
    _uiState.value = _uiState.value.copy(selectedSlashCommands = emptyList())
    val cid = _uiState.value.cascadeId
    if (cid.startsWith("local_draft_")) {
        saveDraftFor(targetCid = cid, text = _inputText.value)
    }
}

// endregion
