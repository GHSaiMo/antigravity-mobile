package com.antigravity.mobile.ui.screen

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.SideQuestionOrigin
import com.antigravity.mobile.data.model.SubagentItem
import kotlinx.coroutines.delay

/**
 * Reference-counted guard for overlapping programmatic `LazyColumn` scroll coroutines.
 *
 * Replacing a single shared `Boolean` with an active-claim depth prevents concurrent scroll
 * producers (multi-stage adaptive scroll, IME inset tracking, viewport-resize anchoring,
 * streaming follow, turn jumps) from clearing the guard prematurely while a sibling scroll
 * is still in flight, and ensures cancelled coroutines always release their own claim
 * synchronously without leaking a stuck flag.
 */
internal class ProgrammaticScrollGuard {
    private var activeDepth by mutableIntStateOf(0)

    val depth: Int
        get() = activeDepth

    val isActive: Boolean
        get() = activeDepth > 0

    suspend fun <T> run(settleDelayMs: Long = 0L, block: suspend () -> T): T {
        activeDepth += 1
        try {
            return block()
        } finally {
            try {
                if (settleDelayMs > 0L) {
                    delay(settleDelayMs)
                }
            } finally {
                activeDepth = (activeDepth - 1).coerceAtLeast(0)
            }
        }
    }
}

/**
 * Determines whether a `PullToRefreshBox` viewport height reduction should launch a bottom-anchoring
 * scroll, suppressing duplicate work during frames already handled by `WindowInsets.ime` tracking.
 */
internal fun shouldTriggerViewportShrinkScroll(
    lastMeasuredHeightPx: Int,
    newHeightPx: Int,
    nowUptimeMs: Long,
    lastImeIncreaseUptimeMs: Long,
    imeCoalesceWindowMs: Long = 160L,
    minShrinkDeltaPx: Int = 2
): Boolean {
    if (lastMeasuredHeightPx <= 0 || newHeightPx <= 0) return false
    if (newHeightPx >= lastMeasuredHeightPx - minShrinkDeltaPx) return false
    if (lastImeIncreaseUptimeMs > 0L && (nowUptimeMs - lastImeIncreaseUptimeMs) in 0L until imeCoalesceWindowMs) {
        return false
    }
    return true
}

/**
 * Keyboard auto-dismissal is permitted ONLY on genuine user touch drags (e.g. `DragInteraction.Start`
 * from `LazyListState.interactionSource`), never from generic `LazyListState.isScrollInProgress`
 * transitions that can be caused by programmatic scrolls or layout relayouts.
 */
internal fun shouldDismissKeyboardOnListDrag(
    isUserDragStart: Boolean,
    isImeVisible: Boolean,
    isInputFocused: Boolean
): Boolean = isUserDragStart && (isImeVisible || isInputFocused)

/**
 * Determines whether an input-focus / IME visibility transition represents a newly opened composer
 * state that should anchor the chat list to the bottom.
 *
 * Explicitly returns `false` when `isInputFocused` transitions `true -> false` while `isImeVisible`
 * is still `true` (e.g. immediately after tapping Send -> `dismissKeyboard()`), preventing a
 * competing adaptive scroll from firing while the keyboard is actively dismissing. Keyboard hide
 * settlement is handled in a single place by the `WindowInsets.ime` `delta < 0` settle job.
 */
internal fun shouldTriggerFocusImeOpenScroll(
    prevInputFocused: Boolean,
    isInputFocused: Boolean,
    prevImeVisible: Boolean,
    isImeVisible: Boolean
): Boolean {
    val focusOpened = !prevInputFocused && isInputFocused
    val imeOpened = !prevImeVisible && isImeVisible
    return focusOpened || imeOpened
}

/**
 * Returns `true` when the chat `LazyColumn` actually needs a bottom-anchoring scroll:
 * either more content lies below the viewport (`canScrollForward`) or collapsing a bottom card /
 * dismissing the keyboard left a trailing blank gap below the last item while earlier items remain
 * scrolled off the top (`canScrollBackward && lastItemBottomPx < viewportEndPx - gapTolerancePx`).
 */
internal fun needsChatBottomAnchor(
    canScrollForward: Boolean,
    canScrollBackward: Boolean,
    lastItemBottomPx: Float,
    viewportEndPx: Float,
    gapTolerancePx: Float = 4f
): Boolean {
    if (canScrollForward) return true
    return canScrollBackward && lastItemBottomPx < (viewportEndPx - gapTolerancePx)
}

internal data class VisibleChatItemSnapshot(
    val key: String?,
    val offsetPx: Int,
    val sizePx: Int
)

internal data class ChatReturnAnchor(
    val messageId: String,
    val scrollOffsetPx: Int
)

internal sealed interface ReturnScrollPlan {
    data object Bottom : ReturnScrollPlan
    data class Item(val index: Int, val scrollOffsetPx: Int) : ReturnScrollPlan
}

internal fun isDraftCascadeId(id: String): Boolean =
    id.isBlank() || id.startsWith("local_draft_") || id.startsWith("draft_")

/**
 * Decides whether returning from a child conversation (subagent, swarm worker, side branch)
 * should re-anchor the parent chat to the latest bottom rather than pinning an old scroll offset.
 */
internal fun shouldRestoreReturnToBottom(
    hasUserInteracted: Boolean,
    isNearBottom: Boolean,
    canScrollForward: Boolean,
    distFromBottomPx: Float,
    bottomTolerancePx: Float
): Boolean {
    if (!hasUserInteracted) return true
    if (isNearBottom || !canScrollForward) return true
    return distFromBottomPx <= bottomTolerancePx
}

/**
 * Builds a collision-free key list for Compose `LazyColumn` items.
 *
 * The first occurrence of a key preserves its exact canonical value (such as `"user-cid-<cid>"`
 * for flicker-free optimistic -> confirmed transitions). Any duplicate key (e.g., poisoned local
 * cache or upstream trajectory emitting two user steps with the same `clientMessageId`) is
 * deterministically disambiguated so `SubcomposeLayout` can never throw `IllegalArgumentException`.
 */
internal fun buildUniqueLazyMessageKeys(
    messages: List<GatewayMessageItem>,
    keyPrefix: String = "",
    keySelector: (GatewayMessageItem) -> String = { it.stableRenderKey }
): List<String> {
    if (messages.isEmpty()) return emptyList()
    val keys = ArrayList<String>(messages.size)
    val seen = HashSet<String>(messages.size * 2)
    for (index in messages.indices) {
        val msg = messages[index]
        val raw = keySelector(msg).ifBlank {
            msg.id.ifBlank { "${msg.timestamp}_${msg.role}_${msg.stepIndex ?: 0}_$index" }
        }
        val base = if (keyPrefix.isEmpty()) raw else "$keyPrefix$raw"
        val unique = if (seen.add(base)) {
            base
        } else {
            val idTag = msg.id.trim().takeIf { it.isNotEmpty() && it != raw }
            val withId = idTag?.let { "$base#$it" }
            if (withId != null && seen.add(withId)) {
                withId
            } else {
                var suffix = 2
                var candidate = "$base#dup$suffix"
                while (!seen.add(candidate)) {
                    suffix++
                    candidate = "$base#dup$suffix"
                }
                candidate
            }
        }
        keys.add(unique)
    }
    return keys
}

/**
 * Maps every LazyColumn render key (raw `id`, `stableRenderKey` such as `user-cid-*`,
 * disambiguated duplicate keys, and `shared_*` branch-prefix keys) back to the message's
 * canonical identifier.
 */
internal fun buildMessageRenderKeyLookup(
    messages: List<GatewayMessageItem>
): Map<String, String> {
    val lookup = HashMap<String, String>(messages.size * 4)
    val uniqueBranchKeys = buildUniqueLazyMessageKeys(messages)
    val uniqueSharedKeys = buildUniqueLazyMessageKeys(
        messages,
        keyPrefix = "shared_",
        keySelector = { if (it.id.isNotBlank()) it.id else "${it.timestamp}_${it.role}_${it.stepIndex ?: 0}" }
    )
    for (idx in messages.indices) {
        val msg = messages[idx]
        val canonical = msg.id.ifBlank { msg.stableRenderKey }
        if (canonical.isBlank()) continue
        if (msg.id.isNotBlank()) lookup[msg.id] = canonical
        val renderKey = msg.stableRenderKey
        if (renderKey.isNotBlank()) lookup.putIfAbsent(renderKey, canonical)
        val uniqueBranchKey = uniqueBranchKeys[idx]
        if (uniqueBranchKey.isNotBlank()) lookup[uniqueBranchKey] = canonical
        val uniqueSharedKey = uniqueSharedKeys[idx]
        if (uniqueSharedKey.isNotBlank()) lookup[uniqueSharedKey] = canonical
    }
    return lookup
}

/**
 * Captures the top-most visible real message item (skipping LazyColumn chrome like headers/dividers)
 * as a stable message-ID anchor + pixel scroll offset.
 */
internal fun captureTopVisibleMessageAnchor(
    visibleItems: List<VisibleChatItemSnapshot>,
    keyToMessageId: Map<String, String>,
    minVisibleBottomPx: Int = 4
): ChatReturnAnchor? {
    val topItem = visibleItems.firstOrNull { item ->
        val key = item.key ?: return@firstOrNull false
        keyToMessageId.containsKey(key) && (item.offsetPx + item.sizePx) > minVisibleBottomPx
    } ?: visibleItems.firstOrNull { item ->
        val key = item.key ?: return@firstOrNull false
        keyToMessageId.containsKey(key)
    } ?: return null
    val canonicalId = keyToMessageId[topItem.key] ?: return null
    return ChatReturnAnchor(
        messageId = canonicalId,
        scrollOffsetPx = (-topItem.offsetPx).coerceAtLeast(0)
    )
}

internal data class ChatRenderedLayout(
    val sharedPrefixMessages: List<GatewayMessageItem>,
    val branchOnlyMessages: List<GatewayMessageItem>,
    val subagentGroupByHeadId: Map<String, List<SubagentItem>>,
    val absorbedSubagentIds: Set<String>,
    val absorbedToHeadId: Map<String, String>,
    val displayBranchMessages: List<GatewayMessageItem>,
    val renderedMessages: List<GatewayMessageItem>,
    val showOlderButton: Boolean,
    val showThinkingBubble: Boolean,
    val totalLazyItemCount: Int,
    val sharedPrefixRenderKeys: List<String> = buildUniqueLazyMessageKeys(
        sharedPrefixMessages,
        keyPrefix = "shared_",
        keySelector = { if (it.id.isNotBlank()) it.id else "${it.timestamp}_${it.role}_${it.stepIndex ?: 0}" }
    ),
    val displayBranchRenderKeys: List<String> = buildUniqueLazyMessageKeys(displayBranchMessages)
) {
    fun resolveItemIndex(
        targetMessageId: String?,
        branchOrigin: SideQuestionOrigin?,
        showSharedBranchContext: Boolean
    ): Int {
        if (targetMessageId.isNullOrBlank()) return -1
        val effectiveTarget = absorbedToHeadId[targetMessageId] ?: targetMessageId
        val collapsesSharedPrefix = branchOrigin != null && branchOrigin.isSideQuestion && branchOrigin.forkStepIndex >= 0
        var prefixCount = 0
        if (branchOrigin != null) prefixCount += 1 // branch_origin_banner
        if (showOlderButton) prefixCount += 1 // load_older_messages
        if (collapsesSharedPrefix && showSharedBranchContext && sharedPrefixMessages.isNotEmpty()) {
            val sharedIdx = sharedPrefixMessages.indices.firstOrNull { idx ->
                val msg = sharedPrefixMessages[idx]
                sharedPrefixRenderKeys.getOrNull(idx) == effectiveTarget ||
                    msg.id == effectiveTarget ||
                    msg.stableRenderKey == effectiveTarget
            } ?: -1
            if (sharedIdx >= 0) return prefixCount + sharedIdx
            prefixCount += sharedPrefixMessages.size + 1 // sharedPrefix + branch_fork_divider
        }
        val branchIdx = displayBranchMessages.indices.firstOrNull { idx ->
            val msg = displayBranchMessages[idx]
            displayBranchRenderKeys.getOrNull(idx) == effectiveTarget ||
                msg.id == effectiveTarget ||
                msg.stableRenderKey == effectiveTarget
        } ?: -1
        return if (branchIdx >= 0) prefixCount + branchIdx else -1
    }
}

/**
 * Single source of truth for the exact items emitted into `ChatScreen`'s `LazyColumn`,
 * keeping item-count readiness checks, anchor-index resolution, and rendering strictly aligned.
 */
internal fun buildChatRenderedLayout(
    messages: List<GatewayMessageItem>,
    branchOrigin: SideQuestionOrigin?,
    showSharedBranchContext: Boolean,
    hasMore: Boolean,
    isRunning: Boolean,
    isAwaitingResponse: Boolean
): ChatRenderedLayout {
    val collapsesSharedPrefix = branchOrigin != null && branchOrigin.isSideQuestion && branchOrigin.forkStepIndex >= 0
    val (sharedPrefixMessages, branchOnlyMessages) = if (!collapsesSharedPrefix) {
        emptyList<GatewayMessageItem>() to messages
    } else {
        var firstBranchIdx = -1
        var lastSharedIdx = -1
        for (idx in messages.indices) {
            val si = messages[idx].effectiveStepIndex ?: continue
            if (si > branchOrigin!!.forkStepIndex) {
                if (firstBranchIdx < 0) firstBranchIdx = idx
            } else {
                lastSharedIdx = idx
            }
        }
        val split = when {
            firstBranchIdx >= 0 -> firstBranchIdx
            lastSharedIdx >= 0 -> lastSharedIdx + 1
            else -> 0
        }
        messages.subList(0, split) to messages.subList(split, messages.size)
    }

    val byHead = HashMap<String, List<SubagentItem>>()
    val absorbed = HashSet<String>()
    val absorbedToHead = HashMap<String, String>()
    var idx = 0
    while (idx < branchOnlyMessages.size) {
        val m = branchOnlyMessages[idx]
        val firstSub = m.subagent?.takeIf { m.isSubagent }
        if (firstSub != null) {
            val runList = mutableListOf(firstSub)
            var j = idx + 1
            while (j < branchOnlyMessages.size) {
                val nextSub = branchOnlyMessages[j].subagent?.takeIf { branchOnlyMessages[j].isSubagent }
                if (nextSub == null) break
                runList.add(nextSub)
                j++
            }
            if (runList.size >= 2) {
                byHead[m.id] = runList
                val headCanonical = m.id.ifBlank { m.stableRenderKey }
                for (k in (idx + 1) until j) {
                    val child = branchOnlyMessages[k]
                    absorbed.add(child.id)
                    if (child.id.isNotBlank()) absorbedToHead[child.id] = headCanonical
                    val childRenderKey = child.stableRenderKey
                    if (childRenderKey.isNotBlank()) absorbedToHead[childRenderKey] = headCanonical
                }
            }
            idx = j
        } else {
            idx++
        }
    }

    val displayBranchMessages = if (absorbed.isEmpty()) {
        branchOnlyMessages
    } else {
        branchOnlyMessages.filterNot { absorbed.contains(it.id) }
    }
    val renderedMessages = if (collapsesSharedPrefix && showSharedBranchContext) {
        sharedPrefixMessages + displayBranchMessages
    } else {
        displayBranchMessages
    }

    val showOlderButton = hasMore && (!collapsesSharedPrefix || showSharedBranchContext)
    val isStreamingOrRunning = isAwaitingResponse || isRunning
    val hasActiveToolTail = isStreamingOrRunning && messages.lastOrNull()?.isTools == true
    val showThinkingBubble = isStreamingOrRunning && !hasActiveToolTail

    var totalItems = displayBranchMessages.size + 1 // + chat_bottom_spacer
    if (branchOrigin != null) totalItems += 1 // branch_origin_banner
    if (showOlderButton) totalItems += 1 // load_older_messages
    if (collapsesSharedPrefix && showSharedBranchContext && sharedPrefixMessages.isNotEmpty()) {
        totalItems += sharedPrefixMessages.size + 1 // sharedPrefix + branch_fork_divider
    }
    if (showThinkingBubble) totalItems += 1 // agent_thinking_bubble

    return ChatRenderedLayout(
        sharedPrefixMessages = sharedPrefixMessages,
        branchOnlyMessages = branchOnlyMessages,
        subagentGroupByHeadId = byHead,
        absorbedSubagentIds = absorbed,
        absorbedToHeadId = absorbedToHead,
        displayBranchMessages = displayBranchMessages,
        renderedMessages = renderedMessages,
        showOlderButton = showOlderButton,
        showThinkingBubble = showThinkingBubble,
        totalLazyItemCount = totalItems
    )
}

/**
 * Resolves the scroll target when returning from a child conversation:
 * - Auto-follow / near-bottom before leaving -> `ReturnScrollPlan.Bottom`.
 * - Historical reading position -> resolved anchor message ID index + offset; if the anchor
 *   message is no longer present, falls back to the saved raw index clamped within bounds.
 */
internal fun resolveReturnScrollPlan(
    wasNearBottom: Boolean,
    resolvedAnchorIndex: Int,
    anchorScrollOffsetPx: Int,
    fallbackIndex: Int,
    fallbackScrollOffsetPx: Int,
    totalItemsCount: Int
): ReturnScrollPlan {
    if (wasNearBottom || totalItemsCount <= 0) {
        return ReturnScrollPlan.Bottom
    }
    if (resolvedAnchorIndex in 0 until totalItemsCount) {
        return ReturnScrollPlan.Item(
            index = resolvedAnchorIndex,
            scrollOffsetPx = anchorScrollOffsetPx.coerceAtLeast(0)
        )
    }
    val clampedIndex = fallbackIndex.coerceIn(0, totalItemsCount - 1)
    return ReturnScrollPlan.Item(
        index = clampedIndex,
        scrollOffsetPx = fallbackScrollOffsetPx.coerceAtLeast(0)
    )
}

/**
 * Returns `true` only once the shared `ChatViewModel` belongs to `targetCascadeId`, has loaded
 * messages, and `LazyColumn` has actually measured at least the expected item count for that
 * session (preventing premature `scrollToItem` while `listState` still holds a short foreign
 * subagent list or an empty unmounted layout).
 */
internal fun isReturnLayoutReady(
    currentUiCascadeId: String,
    targetCascadeId: String,
    messageCount: Int,
    expectedLazyItemCount: Int,
    measuredTotalItemsCount: Int
): Boolean {
    if (targetCascadeId.isBlank() || currentUiCascadeId != targetCascadeId) return false
    if (messageCount <= 0 || expectedLazyItemCount <= 0) return false
    return measuredTotalItemsCount >= expectedLazyItemCount
}

/**
 * Guards the RESUMED lifecycle recovery hook against:
 * - double-firing while `enterSession()` is already in flight,
 * - hijacking the shared `ChatViewModel` while this parent screen is actively pushing a child,
 * - reloading local/new drafts or screens already navigating back.
 */
internal fun shouldTriggerResumedSessionRecovery(
    isScreenResumed: Boolean,
    isSessionMismatched: Boolean,
    isLeavingToChild: Boolean,
    hasNavigatedBack: Boolean,
    effectiveCascadeId: String,
    effectiveIsNewConversation: Boolean,
    isSessionEntryInFlight: Boolean
): Boolean {
    if (!isScreenResumed || !isSessionMismatched) return false
    if (isLeavingToChild || hasNavigatedBack) return false
    if (effectiveIsNewConversation || isDraftCascadeId(effectiveCascadeId)) return false
    if (isSessionEntryInFlight) return false
    return true
}

/**
 * Determines whether completing a cached->live background sync should run post-network entry
 * alignment through `performInitialAlignment(isPostNetworkRefresh = true)`.
 *
 * Ensures live-sync completion never overrides genuine user scrolling or subpage return
 * preservation, and always routes through the single deterministic non-animated alignment path
 * (respecting unread replies, bookmarks, and already-at-bottom no-ops).
 */
internal fun shouldReconcileEntryAfterLiveSync(
    wasSyncingLive: Boolean,
    nowSyncingLive: Boolean,
    hasSyncFailure: Boolean,
    hasMessages: Boolean,
    hasUserManuallyScrolledThisVisit: Boolean,
    preserveScrollOnReturn: Boolean
): Boolean {
    if (!wasSyncingLive || nowSyncingLive) return false
    if (hasSyncFailure || !hasMessages) return false
    if (hasUserManuallyScrolledThisVisit || preserveScrollOnReturn) return false
    return true
}

/** Max wait (ms) to keep a known-stale cached session invisible on entry while awaiting the first live snapshot. */
internal const val STALE_ENTRY_REVEAL_GRACE_MS = 420L

/** Short safety cap (ms) while waiting for Frame-0 unread/bookmark scroll alignment on a fresh cache. */
internal const val ANCHOR_ENTRY_REVEAL_GRACE_MS = 120L

/** Grace delay (ms) before dimming cached messages to 0.62 alpha while live sync is in flight. */
internal const val CACHED_SYNC_DIM_DELAY_MS = 280L

/** Anti-storm floor (ms) for active-task auto-prefetch when local cache is proven behind the server. */
internal const val URGENT_PREFETCH_COOLDOWN_MS = 600L

/**
 * Returns true when conversation list metadata proves the locally cached session snapshot is behind
 * the server (higher stepCount or just transitioned from running to idle).
 */
internal fun isCachedSnapshotKnownStale(
    expectedStepCount: Int,
    cachedStepCount: Int,
    expectedIsRunning: Boolean,
    cachedIsRunning: Boolean
): Boolean {
    if (expectedStepCount > 0 && cachedStepCount > 0 && expectedStepCount > cachedStepCount) {
        return true
    }
    if (!expectedIsRunning && cachedIsRunning) {
        return true
    }
    return false
}

/**
 * Computes effective background prefetch cooldown: bypasses the multi-second idle/running cooldown
 * down to [URGENT_PREFETCH_COOLDOWN_MS] whenever local cache is known stale.
 */
internal fun effectiveActivePrefetchCooldownMs(
    isHot: Boolean,
    isCacheKnownStale: Boolean,
    baseHotCooldownMs: Long = 3_500L,
    baseIdleCooldownMs: Long = 5_000L
): Long {
    if (isCacheKnownStale) return URGENT_PREFETCH_COOLDOWN_MS
    return if (isHot) baseHotCooldownMs else baseIdleCooldownMs
}
