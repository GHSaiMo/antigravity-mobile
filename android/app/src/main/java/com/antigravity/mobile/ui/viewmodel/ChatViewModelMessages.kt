package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.launch

internal fun ChatViewModel.filterRunningTasks(tasks: List<RunningTaskItem>?): List<RunningTaskItem> {
    if (tasks.isNullOrEmpty()) {
        stoppedTaskKeys.clear()
        return emptyList()
    }
    if (stoppedTaskKeys.isEmpty()) return tasks
    return tasks.filterNot { task ->
        stoppedTaskKeys.contains("${task.id}:${task.stepIndex}") ||
        (task.id.isNotBlank() && stoppedTaskKeys.contains(task.id))
    }
}

internal fun ChatViewModel.extractStepIndex(id: String): Int? = extractMonotonicStepIndexFromId(id)

internal fun extractMonotonicStepIndexFromId(id: String): Int? {
    if (id.startsWith("step-plan-")) return null
    if (id.startsWith("step-")) {
        return id.removePrefix("step-").toIntOrNull()
    }
    if (id.startsWith("workflow-step-")) {
        return id.removePrefix("workflow-step-").toIntOrNull()
    }
    if (id.startsWith("ask-question-")) {
        return id.removePrefix("ask-question-").toIntOrNull()
    }
    if (id.startsWith("mcp-app-step-")) {
        return id.removePrefix("mcp-app-step-").toIntOrNull()
    }
    return null
}

internal fun extractMonotonicStepIndex(msg: GatewayMessageItem): Int? {
    // End-of-turn step-plan cards keep the turn's first update_steps index as anchorStepIndex
    // even when rendered after later intermediate agent replies, so they are non-monotonic.
    if (msg.type.equals("step_plan", ignoreCase = true) || msg.stepPlan != null || msg.id.startsWith("step-plan-")) {
        return null
    }
    return msg.stepIndex ?: extractMonotonicStepIndexFromId(msg.id)
}

/**
 * Returns the rotation index `drop` for `tail + head` self-healing ONLY when [stepIndices]
 * represents a genuine whole-segment cyclic inversion (every monotonic step in `drop..<size`
 * is monotonically non-decreasing AND strictly earlier than the first monotonic step in `0..<drop`).
 */
internal fun findMessageInversionRotationIndex(stepIndices: List<Int?>): Int? {
    if (stepIndices.size < 2) return null

    var dropIndex: Int? = null
    var firstHeadStep: Int? = null
    var prevStep: Int? = null

    for (i in stepIndices.indices) {
        val step = stepIndices[i] ?: continue
        if (firstHeadStep == null) {
            firstHeadStep = step
        }
        if (prevStep != null && step < prevStep && (prevStep - step) >= 2) {
            dropIndex = i
            break
        }
        prevStep = step
    }

    val drop = dropIndex ?: return null
    val headMinStep = firstHeadStep ?: return null

    var tailPrevStep: Int? = null
    var tailMaxStep: Int? = null
    for (i in drop until stepIndices.size) {
        val step = stepIndices[i] ?: continue
        if (tailPrevStep != null && step < tailPrevStep) {
            return null
        }
        tailPrevStep = step
        tailMaxStep = step
    }

    val tailMax = tailMaxStep ?: return null
    return if (tailMax < headMinStep) drop else null
}

internal fun sanitizeChronologicalMessageOrder(list: List<GatewayMessageItem>): List<GatewayMessageItem> {
    if (list.size < 2) return list
    val drop = findMessageInversionRotationIndex(list.map(::extractMonotonicStepIndex))
    return if (drop != null) {
        list.subList(drop, list.size) + list.subList(0, drop)
    } else {
        list
    }
}

internal fun ChatViewModel.isStatusRunning(status: String?): Boolean {
    return com.antigravity.mobile.data.service.LiveActivityStatusHelper.isStatusRunning(status)
}

internal fun deduplicateMessages(list: List<GatewayMessageItem>): List<GatewayMessageItem> {
    if (list.size < 2) return list
    val confirmedUserClientIds = HashSet<String>()
    for (msg in list) {
        if (msg.isUser && !isOptimisticMessageId(msg.id)) {
            msg.clientMessageId?.trim()?.takeIf { it.isNotEmpty() }?.let { confirmedUserClientIds.add(it) }
        }
    }

    val deduped = ArrayList<GatewayMessageItem>(list.size)
    val indexById = HashMap<String, Int>(list.size * 2)
    val userIndexByClientId = HashMap<String, Int>()
    for (msg in list) {
        val cid = if (msg.isUser) msg.clientMessageId?.trim().orEmpty() else ""
        if (msg.isUser && isOptimisticMessageId(msg.id) && cid.isNotEmpty() && cid in confirmedUserClientIds) {
            continue
        }
        val id = msg.id.trim()
        if (id.isNotEmpty()) {
            val prevIdx = indexById[id]
            if (prevIdx != null) {
                deduped[prevIdx] = msg
                if (cid.isNotEmpty()) {
                    userIndexByClientId[cid] = prevIdx
                }
                continue
            }
        }
        if (cid.isNotEmpty()) {
            val prevCidIdx = userIndexByClientId[cid]
            if (prevCidIdx != null) {
                val prevMsg = deduped[prevCidIdx]
                val sameContent = prevMsg.effectiveText.trim() == msg.effectiveText.trim()
                if (sameContent || isOptimisticMessageId(prevMsg.id)) {
                    // Self-heal shifted step-X -> step-Y duplicates persisted in local cache by
                    // keeping the latest authoritative entry and retiring the stale earlier slot.
                    if (prevMsg.id.isNotBlank()) {
                        indexById.remove(prevMsg.id.trim())
                    }
                    deduped[prevCidIdx] = msg
                    if (id.isNotEmpty()) {
                        indexById[id] = prevCidIdx
                    }
                    continue
                }
            }
        }
        val newIdx = deduped.size
        deduped.add(msg)
        if (id.isNotEmpty()) {
            indexById[id] = newIdx
        }
        if (cid.isNotEmpty()) {
            userIndexByClientId[cid] = newIdx
        }
    }
    return deduped
}

/**
 * Pure, testable window merge for confirmed server messages (`base` + `incoming`).
 *
 * Key invariants (aligned with iOS `ChatMessageMergePolicy`):
 * 1. Prefer immutable stepped anchors (`step-*` etc.) and `clientMessageId` user-turn anchors
 *    before positional `tools-<idx>` IDs so shifted step/tool indices never duplicate user bubbles.
 * 2. When `base` and `incoming` have zero overlap and `incoming` is not strictly earlier than
 *    `base`, return `incoming` instead of concatenating a permanent disjoint gap.
 */
internal fun mergeServerMessageWindows(
    base: List<GatewayMessageItem>,
    incoming: List<GatewayMessageItem>
): List<GatewayMessageItem> {
    if (incoming.isEmpty()) return deduplicateMessages(base)
    if (base.isEmpty()) return deduplicateMessages(incoming)

    var firstBaseMatchIdx: Int? = null
    var incomingMatchIdxForFirstBaseMatch: Int? = null

    val incomingSteppedIndexById = HashMap<String, Int>(incoming.size * 2)
    val incomingUserIndexByClientId = HashMap<String, Int>()
    val incomingAnyIndexById = HashMap<String, Int>(incoming.size * 2)
    for (i in incoming.indices) {
        val m = incoming[i]
        if (m.id.isNotBlank()) {
            incomingAnyIndexById.putIfAbsent(m.id, i)
            if (!m.id.startsWith("tools-") && extractMonotonicStepIndex(m) != null) {
                incomingSteppedIndexById.putIfAbsent(m.id, i)
            }
        }
        if (m.isUser) {
            val cid = m.clientMessageId?.trim().orEmpty()
            if (cid.isNotEmpty()) {
                incomingUserIndexByClientId.putIfAbsent(cid, i)
            }
        }
    }

    // Pass 1: immutable stepped ID or user clientMessageId anchors
    for (baseIdx in base.indices) {
        val b = base[baseIdx]
        var bestIncIdx: Int? = if (!b.id.startsWith("tools-") && extractMonotonicStepIndex(b) != null) {
            incomingSteppedIndexById[b.id]
        } else {
            null
        }
        if (b.isUser) {
            val cid = b.clientMessageId?.trim().orEmpty()
            if (cid.isNotEmpty()) {
                incomingUserIndexByClientId[cid]?.let { cidIdx ->
                    bestIncIdx = if (bestIncIdx == null) cidIdx else minOf(bestIncIdx, cidIdx)
                }
            }
        }
        if (bestIncIdx != null) {
            firstBaseMatchIdx = baseIdx
            incomingMatchIdxForFirstBaseMatch = bestIncIdx
            break
        }
    }

    // Pass 2: fallback to any matching ID (e.g. unstepped/positional messages when no stepped overlap exists)
    if (firstBaseMatchIdx == null) {
        for (baseIdx in base.indices) {
            val incIdx = incomingAnyIndexById[base[baseIdx].id]
            if (incIdx != null) {
                firstBaseMatchIdx = baseIdx
                incomingMatchIdxForFirstBaseMatch = incIdx
                break
            }
        }
    }

    val combined = if (firstBaseMatchIdx != null && incomingMatchIdxForFirstBaseMatch != null) {
        val prefix = base.subList(0, firstBaseMatchIdx)
        prefix + incoming
    } else {
        val baseFirstStep = base.mapNotNull(::extractMonotonicStepIndex).firstOrNull()
        val incomingLastStep = incoming.mapNotNull(::extractMonotonicStepIndex).lastOrNull()
        if (baseFirstStep != null && incomingLastStep != null && incomingLastStep < baseFirstStep) {
            incoming + base
        } else {
            // Disjoint newer tail snapshot: replace stale cached window cleanly so hasMore/nextOffset realign.
            incoming
        }
    }
    return deduplicateMessages(combined)
}

internal fun ChatViewModel.sanitizeMessageOrder(list: List<GatewayMessageItem>): List<GatewayMessageItem> {
    val guarded = deduplicateMessages(filterActiveRevertFloor(list))
    if (guarded.size < 2) return guarded
    return collapseAttemptErrors(sanitizeChronologicalMessageOrder(guarded))
}

data class ParsedAttemptError(
    val isAttempt: Boolean,
    val prefix: String,
    val attempt: Int,
    val maxAttempts: Int,
    val baseError: String
)

private val attemptPattern = Regex("""(?i)^(.*?)\s*\(attempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?(?:\s*[·,]\s*[^)]*)?\)\s*[:：\-]?\s*(.*)$""")

internal fun parseAttemptError(text: String): ParsedAttemptError {
    val trimmed = text.trim()
    val match = attemptPattern.find(trimmed)
    if (match != null) {
        var prefix = match.groupValues[1].trim()
        if (prefix.isBlank()) prefix = "API error"
        val attempt = match.groupValues[2].toIntOrNull() ?: 1
        var maxAttempts = match.groupValues[3].toIntOrNull() ?: 0
        if (maxAttempts == 0) {
            maxAttempts = if (attempt <= 9) 9 else attempt
        }
        val baseError = match.groupValues[4].trim()
        return ParsedAttemptError(
            isAttempt = true,
            prefix = prefix,
            attempt = attempt,
            maxAttempts = maxAttempts,
            baseError = baseError
        )
    }
    return ParsedAttemptError(
        isAttempt = false,
        prefix = "API error",
        attempt = 1,
        maxAttempts = 9,
        baseError = trimmed
    )
}

internal fun normalizeErrKey(text: String): String {
    var s = text.trim().lowercase()
    while (s.endsWith(".") || s.endsWith(":") || s.endsWith(";") || s.endsWith(",")) {
        s = s.substring(0, s.length - 1)
    }
    return s.trim()
}

internal fun collapseAttemptErrors(list: List<GatewayMessageItem>): List<GatewayMessageItem> {
    if (list.size < 2) return list
    val result = ArrayList<GatewayMessageItem>(list.size)

    for (msg in list) {
        val last = result.lastOrNull()
        if (msg.isError && last != null && last.isError) {
            val msgText = msg.effectiveText.ifBlank { "执行遇到错误".loc }
            val lastText = last.effectiveText.ifBlank { "执行遇到错误".loc }
            val parsed = parseAttemptError(msgText)
            val prevParsed = parseAttemptError(lastText)

            if (parsed.isAttempt && prevParsed.isAttempt && normalizeErrKey(prevParsed.baseError) == normalizeErrKey(parsed.baseError)) {
                val newAttempt = maxOf(parsed.attempt, (last.attemptCount ?: prevParsed.attempt) + 1)
                val maxAttempts = if (parsed.maxAttempts > 0) parsed.maxAttempts else (last.maxAttempts ?: 9)
                val formatted = "%1\$s (attempt %2\$d/%3\$d · 已重试 %2\$d 次): %4\$s".loc(parsed.prefix, newAttempt, maxAttempts, parsed.baseError)
                result[result.size - 1] = last.copy(
                    text = formatted,
                    content = formatted,
                    stepIndex = msg.stepIndex ?: last.stepIndex,
                    attemptCount = newAttempt,
                    maxAttempts = maxAttempts
                )
                continue
            } else if (parsed.isAttempt && normalizeErrKey(lastText) == normalizeErrKey(parsed.baseError)) {
                val newAttempt = maxOf(parsed.attempt, (last.attemptCount ?: 1) + 1)
                val maxAttempts = if (parsed.maxAttempts > 0) parsed.maxAttempts else 9
                val formatted = "%1\$s (attempt %2\$d/%3\$d · 已重试 %2\$d 次): %4\$s".loc(parsed.prefix, newAttempt, maxAttempts, parsed.baseError)
                result[result.size - 1] = last.copy(
                    text = formatted,
                    content = formatted,
                    stepIndex = msg.stepIndex ?: last.stepIndex,
                    attemptCount = newAttempt,
                    maxAttempts = maxAttempts
                )
                continue
            } else if (!parsed.isAttempt && !prevParsed.isAttempt && normalizeErrKey(lastText) == normalizeErrKey(msgText)) {
                val count = (last.attemptCount ?: 1) + 1
                val formatted = "%1\$s (已重试 %2\$d 次)".loc(msgText, count)
                result[result.size - 1] = last.copy(
                    text = formatted,
                    content = formatted,
                    stepIndex = msg.stepIndex ?: last.stepIndex,
                    attemptCount = count,
                    maxAttempts = null
                )
                continue
            }
        }
        result.add(msg)
    }
    return result
}

internal fun ChatViewModel.mergeIncomingMessages(incoming: List<GatewayMessageItem>): List<GatewayMessageItem> {
    val filteredIncoming = filterActiveRevertFloor(incoming)
    if (filteredIncoming.isEmpty()) return filterActiveRevertFloor(_uiState.value.messages)
    val currentMessages = filterActiveRevertFloor(_uiState.value.messages)
    if (currentMessages.isEmpty()) {
        val healed = sanitizeMessageOrder(filteredIncoming)
        if (pendingOptimisticMessageId == null) {
            knownServerMessageIds = healed.filterNot { isOptimisticMessageId(it.id) }.map { it.id }.toSet()
        }
        return healed
    }

    val clientMaxStep = maxStepIndexOf(currentMessages)
    val incomingMaxStep = maxStepIndexOf(filteredIncoming)
    if (shouldIgnoreStaleStepRegression(incomingMaxStep, clientMaxStep)) {
        return currentMessages
    }

    val cid = _uiState.value.cascadeId
    var currentOptId = pendingOptimisticMessageId
    var optimisticMessage: GatewayMessageItem? = null
    if (currentOptId != null) {
        optimisticMessage = currentMessages.firstOrNull { it.id == currentOptId }
            ?: PendingOptimisticSendStore.activeRecord(cid)?.message
    } else {
        val pendingRec = PendingOptimisticSendStore.activeRecord(cid)
        if (pendingRec != null) {
            currentOptId = pendingRec.message.id
            pendingOptimisticMessageId = pendingRec.message.id
            preSendMaxStepIndex = pendingRec.preSendMaxStepIndex
            knownServerMessageIds = pendingRec.knownServerMessageIds
            optimisticMessage = pendingRec.message
        }
    }
    var base = currentMessages.filter { msg ->
        if (currentOptId != null && msg.id == currentOptId) return@filter false
        if (isOptimisticMessageId(msg.id)) return@filter false
        true
    }

    if (currentOptId != null) {
        val optClientId = optimisticMessage?.clientMessageId?.trim().orEmpty()
        val confirmedMsg = filteredIncoming.lastOrNull { msg ->
            if (!msg.isUser) return@lastOrNull false
            if (optClientId.isNotEmpty() && msg.clientMessageId?.trim() == optClientId) {
                return@lastOrNull true
            }
            if (msg.id != currentOptId && !knownServerMessageIds.contains(msg.id)) {
                val stepIdx = msg.stepIndex ?: extractStepIndex(msg.id)
                if (stepIdx != null && preSendMaxStepIndex >= 0) {
                    return@lastOrNull stepIdx > preSendMaxStepIndex
                }
                return@lastOrNull true
            }
            false
        } ?: if (optClientId.isNotEmpty()) {
            base.lastOrNull { msg ->
                msg.isUser && msg.clientMessageId?.trim() == optClientId
            }
        } else {
            null
        }
        if (confirmedMsg != null) {
            val rec = PendingOptimisticSendStore.activeRecord(cid)
            val elapsed = rec?.deliveredAtMs?.let { System.currentTimeMillis() - it } ?: 0L
            val holdMs = (3500L - elapsed).coerceAtLeast(2200L)
            val oldKeys = buildList {
                add(currentOptId)
                optimisticMessage?.clientMessageId?.takeIf { it.isNotBlank() }?.let { add("cid:$it") }
            }
            setMessageDeliveryStatus(null, oldKeys)
            setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(confirmedMsg), autoClearAfterMs = holdMs)
            pendingOptimisticMessageId = null
            PendingOptimisticSendStore.clear(cid, currentOptId)
            optimisticMessage = null
        }
    }

    base = mergeServerMessageWindows(base, filteredIncoming)

    if (optimisticMessage != null) {
        base = base + optimisticMessage
    }

    val sanitized = sanitizeMessageOrder(base)
    if (pendingOptimisticMessageId == null) {
        knownServerMessageIds = sanitized.filterNot { isOptimisticMessageId(it.id) }.map { it.id }.toSet()
    }
    return sanitized
}

internal fun ChatViewModel.refreshMessages() {
    val cascadeId = _uiState.value.cascadeId
    if (cascadeId.isBlank()) return
    val startGen = sessionGeneration
    refreshMessagesJob?.cancel()
    refreshMessagesJob = viewModelScope.launch {
        apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { payload ->
            if (sessionGeneration == startGen && _uiState.value.cascadeId == cascadeId) {
                val incoming = payload.messages ?: emptyList()
                val clientMaxStep = maxStepIndexOf(_uiState.value.messages)
                val incomingMaxStep = maxStepIndexOf(incoming)
                if (_uiState.value.messages.isNotEmpty() && shouldIgnoreStaleStepRegression(incomingMaxStep, clientMaxStep)) {
                    return@onSuccess
                }
                if (incoming.isEmpty()) {
                    if (pendingOptimisticMessageId != null) {
                        return@onSuccess
                    }
                    val emptyTitle = if (_uiState.value.workspaceName.isNotBlank() && _uiState.value.workspaceName != "Chat") {
                        _uiState.value.workspaceName
                    } else {
                        "新对话".loc
                    }
                    knownServerMessageIds = emptySet()
                    _uiState.value = _uiState.value.copy(
                        messages = emptyList(),
                        scheduledMessages = ScheduledPromptItem.sortItems(payload.scheduledMessages.orEmpty()),
                        turnOutline = emptyList(),
                        stepCount = 0,
                        totalTools = 0,
                        duration = "0秒".loc,
                        isNewConversation = true,
                        title = emptyTitle
                    )
                    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                        cacheManager?.updateSessionTitle(cascadeId, emptyTitle)
                    }
                } else {
                    val merged = if (_uiState.value.messages.isNotEmpty() && incomingMaxStep >= clientMaxStep) {
                        mergeIncomingMessages(incoming)
                    } else {
                        val healed = sanitizeMessageOrder(incoming)
                        if (pendingOptimisticMessageId == null) {
                            knownServerMessageIds = healed.filterNot { isOptimisticMessageId(it.id) }.map { it.id }.toSet()
                        }
                        healed
                    }
                    _uiState.value = _uiState.value.copy(
                        messages = merged,
                        scheduledMessages = ScheduledPromptItem.sortItems(payload.scheduledMessages.orEmpty()),
                        turnOutline = payload.turnOutline ?: _uiState.value.turnOutline,
                        stepCount = payload.totalSteps,
                        totalTools = payload.totalTools,
                        duration = payload.duration ?: _uiState.value.duration,
                        isNewConversation = false
                    )
                }
            }
        }
    }
}
