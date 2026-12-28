package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.SideQuestionOrigin
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.ui.components.shouldParseMarkdownAsync
import com.antigravity.mobile.ui.components.shouldProgressivelyMountMarkdownBlocks
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ChatScrollGuardTest {

    @Test
    fun overlappingProgrammaticScrollsKeepGuardActiveUntilLastCompletes() = runBlocking {
        val guard = ProgrammaticScrollGuard()
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)

        val stage1Entered = CompletableDeferred<Unit>()
        val allowStage2 = CompletableDeferred<Unit>()

        // Simulates performAdaptiveCardScroll holding the guard across multi-stage delays
        val adaptiveJob = launch {
            guard.run(settleDelayMs = 20L) {
                stage1Entered.complete(Unit)
                allowStage2.await()
            }
        }
        stage1Entered.await()
        assertTrue(guard.isActive)
        assertEquals(1, guard.depth)

        // Simulates IME snapshotFlow + PullToRefreshBox.onGloballyPositioned finishing with 0ms settle
        // while performAdaptiveCardScroll is still in flight
        val imeJob = async {
            guard.run(settleDelayMs = 0L) {
                assertEquals(2, guard.depth)
            }
        }
        imeJob.await()

        // Regression check (#75): the short scroll MUST NOT clear the guard for adaptiveJob
        assertTrue("Guard must remain active while outer adaptive scroll is in progress", guard.isActive)
        assertEquals(1, guard.depth)

        allowStage2.complete(Unit)
        adaptiveJob.join()
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)
    }

    @Test
    fun cancelledScrollDuringBlockOrSettleReleasesDepthWithoutLeak() = runBlocking {
        val guard = ProgrammaticScrollGuard()

        val enteredBlock = CompletableDeferred<Unit>()
        val job1 = launch {
            guard.run(settleDelayMs = 200L) {
                enteredBlock.complete(Unit)
                delay(10_000L)
            }
        }
        enteredBlock.await()
        assertEquals(1, guard.depth)
        job1.cancelAndJoin()
        assertEquals(0, guard.depth)
        assertFalse(guard.isActive)

        // Cancel during settleDelayMs window
        val finishedBlock = CompletableDeferred<Unit>()
        val job2 = launch {
            guard.run(settleDelayMs = 10_000L) {
                finishedBlock.complete(Unit)
            }
        }
        finishedBlock.await()
        assertEquals(1, guard.depth)
        job2.cancelAndJoin()
        assertEquals(0, guard.depth)
        assertFalse(guard.isActive)
    }

    @Test
    fun throwingBlockStillReleasesGuard() = runBlocking {
        val guard = ProgrammaticScrollGuard()
        var threw = false
        try {
            guard.run(settleDelayMs = 0L) {
                assertTrue(guard.isActive)
                throw IllegalStateException("simulated scroll error")
            }
        } catch (_: IllegalStateException) {
            threw = true
        }
        assertTrue(threw)
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)
    }

    @Test
    fun viewportShrinkScrollSuppressesDuplicateFramesDuringImeRise() {
        // Active IME animation frame (32ms after last IME inset growth): suppressed
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1800,
                newHeightPx = 1500,
                nowUptimeMs = 1_032L,
                lastImeIncreaseUptimeMs = 1_000L
            )
        )

        // Non-IME shrink (e.g. multiline input wrap 400ms after IME settled): allowed
        assertTrue(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1440,
                nowUptimeMs = 1_400L,
                lastImeIncreaseUptimeMs = 1_000L
            )
        )

        // First measurement or tiny <=2px jitter or viewport growth: ignored
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 0,
                newHeightPx = 1800,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1498,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1800,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
    }

    @Test
    fun keyboardDismissRequiresGenuineUserDragStart() {
        assertFalse(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = false,
                isImeVisible = true,
                isInputFocused = true
            )
        )
        assertFalse(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = false,
                isInputFocused = false
            )
        )
        assertTrue(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = true,
                isInputFocused = false
            )
        )
        assertTrue(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = false,
                isInputFocused = true
            )
        )
    }

    @Test
    fun focusImeOpenScrollIgnoresPostSendFocusClearWhileImeStillClosing() {
        // Post-send dismissKeyboard(): focus clears true -> false while IME is still visible
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = false,
                prevImeVisible = true,
                isImeVisible = true
            )
        )
        // IME finishes closing (handled by WindowInsets.ime delta < 0 settle job, not duplicated here)
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = false,
                isInputFocused = false,
                prevImeVisible = true,
                isImeVisible = false
            )
        )
        // Steady open state
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = true,
                prevImeVisible = true,
                isImeVisible = true
            )
        )
        // Newly focused input or newly raised keyboard: should anchor bottom
        assertTrue(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = false,
                isInputFocused = true,
                prevImeVisible = false,
                isImeVisible = false
            )
        )
        assertTrue(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = true,
                prevImeVisible = false,
                isImeVisible = true
            )
        )
    }

    @Test
    fun needsChatBottomAnchorDetectsForwardContentAndCollapsedCardGapOnly() {
        // Already flush at bottom of a long list
        assertFalse(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = true,
                lastItemBottomPx = 1800f,
                viewportEndPx = 1800f
            )
        )
        // Short conversation that fits within viewport (cannot scroll backward or forward)
        assertFalse(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = false,
                lastItemBottomPx = 600f,
                viewportEndPx = 1800f
            )
        )
        // Content below viewport: needs bottom anchor
        assertTrue(
            needsChatBottomAnchor(
                canScrollForward = true,
                canScrollBackward = true,
                lastItemBottomPx = 1950f,
                viewportEndPx = 1800f
            )
        )
        // Trailing gap after keyboard/card collapse while earlier messages are scrolled off top
        assertTrue(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = true,
                lastItemBottomPx = 1520f,
                viewportEndPx = 1800f
            )
        )
    }

    @Test
    fun returnScrollRestoresToBottomForAutoFollowOrNearBottomOnly() {
        // User watching a running subagent at the bottom in auto-follow mode -> must restore bottom
        assertTrue(
            shouldRestoreReturnToBottom(
                hasUserInteracted = false,
                isNearBottom = false, // even if streaming just grew slightly past bottom tolerance
                canScrollForward = true,
                distFromBottomPx = 160f,
                bottomTolerancePx = 120f
            )
        )
        // User previously scrolled up, then scrolled back to bottom before tapping subagent
        assertTrue(
            shouldRestoreReturnToBottom(
                hasUserInteracted = true,
                isNearBottom = true,
                canScrollForward = true,
                distFromBottomPx = 40f,
                bottomTolerancePx = 120f
            )
        )
        // User scrolled up into historical turns -> must NOT jump to bottom
        assertFalse(
            shouldRestoreReturnToBottom(
                hasUserInteracted = true,
                isNearBottom = false,
                canScrollForward = true,
                distFromBottomPx = Float.MAX_VALUE,
                bottomTolerancePx = 120f
            )
        )
        // Within tolerance of bottom -> restore bottom
        assertTrue(
            shouldRestoreReturnToBottom(
                hasUserInteracted = true,
                isNearBottom = false,
                canScrollForward = true,
                distFromBottomPx = 100f,
                bottomTolerancePx = 120f
            )
        )
    }

    @Test
    fun captureTopVisibleMessageAnchorSkipsChromeAndResolvesStableRenderKeys() {
        val messages = listOf(
            GatewayMessageItem(id = "step-10", type = "user", role = "user", clientMessageId = "c-101"),
            GatewayMessageItem(id = "step-11", type = "agent", role = "assistant"),
            GatewayMessageItem(id = "step-12", type = "agent", role = "assistant")
        )
        val lookup = buildMessageRenderKeyLookup(messages)

        // Chrome items and barely-scrolled-past top item (offset+size <= 4) are skipped;
        // user-cid-* render key resolves back to canonical message ID "step-10".
        val anchor = captureTopVisibleMessageAnchor(
            visibleItems = listOf(
                VisibleChatItemSnapshot(key = "load_older_messages", offsetPx = -80, sizePx = 70),
                VisibleChatItemSnapshot(key = "user-cid-c-101", offsetPx = -120, sizePx = 260),
                VisibleChatItemSnapshot(key = "step-11", offsetPx = 146, sizePx = 300)
            ),
            keyToMessageId = lookup
        )
        assertEquals(ChatReturnAnchor(messageId = "step-10", scrollOffsetPx = 120), anchor)

        // When top message only has 2px left visible, advance to the next clearly visible message
        val nextAnchor = captureTopVisibleMessageAnchor(
            visibleItems = listOf(
                VisibleChatItemSnapshot(key = "user-cid-c-101", offsetPx = -258, sizePx = 260),
                VisibleChatItemSnapshot(key = "step-11", offsetPx = 8, sizePx = 300)
            ),
            keyToMessageId = lookup
        )
        assertEquals(ChatReturnAnchor(messageId = "step-11", scrollOffsetPx = 0), nextAnchor)

        // Shared prefix key resolves cleanly back to canonical ID
        val sharedAnchor = captureTopVisibleMessageAnchor(
            visibleItems = listOf(
                VisibleChatItemSnapshot(key = "branch_origin_banner", offsetPx = -40, sizePx = 80),
                VisibleChatItemSnapshot(key = "shared_step-11", offsetPx = -50, sizePx = 220)
            ),
            keyToMessageId = lookup
        )
        assertEquals(ChatReturnAnchor(messageId = "step-11", scrollOffsetPx = 50), sharedAnchor)

        // No matching real messages returns null
        assertNull(
            captureTopVisibleMessageAnchor(
                visibleItems = listOf(VisibleChatItemSnapshot(key = "chat_bottom_spacer", offsetPx = 0, sizePx = 20)),
                keyToMessageId = lookup
            )
        )
    }

    @Test
    fun renderedLayoutAndAnchorResolutionTrackHeadersGroupsAndAbsorbedSubagents() {
        val msgs = listOf(
            GatewayMessageItem(id = "step-1", type = "user", role = "user", stepIndex = 1, clientMessageId = "u1"),
            GatewayMessageItem(id = "step-2", type = "agent", role = "assistant", stepIndex = 2),
            GatewayMessageItem(
                id = "step-3",
                type = "subagent",
                role = "assistant",
                stepIndex = 3,
                subagent = SubagentItem(conversationId = "sub-a", status = "done")
            ),
            GatewayMessageItem(
                id = "step-4",
                type = "subagent",
                role = "assistant",
                stepIndex = 4,
                subagent = SubagentItem(conversationId = "sub-b", status = "running")
            ),
            GatewayMessageItem(id = "step-5", type = "agent", role = "assistant", stepIndex = 5)
        )

        val layout = buildChatRenderedLayout(
            messages = msgs,
            branchOrigin = null,
            showSharedBranchContext = false,
            hasMore = true,
            isRunning = true,
            isAwaitingResponse = false
        )

        // load_older_messages (1) + 4 rendered rows (step-3 & step-4 collapsed into 1 group) + thinking (1) + spacer (1) = 7
        assertEquals(4, layout.displayBranchMessages.size)
        assertEquals(7, layout.totalLazyItemCount)
        // step-1 is index 1 (after load_older_messages)
        assertEquals(1, layout.resolveItemIndex("step-1", null, false))
        assertEquals(1, layout.resolveItemIndex("user-cid-u1", null, false))
        // step-3 (group head) is index 3; absorbed step-4 resolves to group head index 3 as well
        assertEquals(3, layout.resolveItemIndex("step-3", null, false))
        assertEquals(3, layout.resolveItemIndex("step-4", null, false))
        // step-5 is index 4
        assertEquals(4, layout.resolveItemIndex("step-5", null, false))

        // Branch with collapsed vs expanded shared prefix
        val origin = SideQuestionOrigin(parentCascadeId = "parent-1", forkStepIndex = 2, isSideQuestion = true)
        val collapsedBranch = buildChatRenderedLayout(
            messages = msgs,
            branchOrigin = origin,
            showSharedBranchContext = false,
            hasMore = true,
            isRunning = false,
            isAwaitingResponse = false
        )
        // branch_origin_banner (1) + 2 branch rows (group head step-3 + step-5) + spacer (1) = 4
        assertEquals(4, collapsedBranch.totalLazyItemCount)
        assertEquals(1, collapsedBranch.resolveItemIndex("step-3", origin, false))
        assertEquals(2, collapsedBranch.resolveItemIndex("step-5", origin, false))

        val expandedBranch = buildChatRenderedLayout(
            messages = msgs,
            branchOrigin = origin,
            showSharedBranchContext = true,
            hasMore = true,
            isRunning = false,
            isAwaitingResponse = false
        )
        // banner (1) + load_older (1) + 2 shared + divider (1) + 2 branch rows + spacer (1) = 8
        assertEquals(8, expandedBranch.totalLazyItemCount)
        assertEquals(2, expandedBranch.resolveItemIndex("step-1", origin, true))
        assertEquals(5, expandedBranch.resolveItemIndex("step-3", origin, true))
        assertEquals(6, expandedBranch.resolveItemIndex("step-5", origin, true))

        // Standalone forked / promoted-from-side-question conversation (isSideQuestion = false) must
        // NEVER hide or collapse inherited messages even when forkStepIndex >= 0, and must keep
        // load_older_messages + subagent grouping active.
        val promotedOrigin = SideQuestionOrigin(parentCascadeId = "parent-1", forkStepIndex = 10, isSideQuestion = false)
        val promotedLayout = buildChatRenderedLayout(
            messages = msgs,
            branchOrigin = promotedOrigin,
            showSharedBranchContext = false,
            hasMore = true,
            isRunning = false,
            isAwaitingResponse = false
        )
        assertEquals(0, promotedLayout.sharedPrefixMessages.size)
        assertEquals(4, promotedLayout.displayBranchMessages.size)
        assertTrue(promotedLayout.showOlderButton)
        // banner (1) + load_older (1) + 4 rendered rows (step-3 & step-4 grouped) + spacer (1) = 7
        assertEquals(7, promotedLayout.totalLazyItemCount)
        assertEquals(2, promotedLayout.resolveItemIndex("step-1", promotedOrigin, false))
        assertEquals(4, promotedLayout.resolveItemIndex("step-3", promotedOrigin, false))
        assertEquals(5, promotedLayout.resolveItemIndex("step-5", promotedOrigin, false))
    }

    @Test
    fun returnScrollPlanPrefersBottomThenResolvedAnchorThenClampedFallback() {
        // Near-bottom mode always restores bottom regardless of stale index
        assertEquals(
            ReturnScrollPlan.Bottom,
            resolveReturnScrollPlan(
                wasNearBottom = true,
                resolvedAnchorIndex = 4,
                anchorScrollOffsetPx = 90,
                fallbackIndex = 4,
                fallbackScrollOffsetPx = 90,
                totalItemsCount = 25
            )
        )
        // Historical mode uses resolved anchor message index even if list indices shifted
        assertEquals(
            ReturnScrollPlan.Item(index = 14, scrollOffsetPx = 85),
            resolveReturnScrollPlan(
                wasNearBottom = false,
                resolvedAnchorIndex = 14,
                anchorScrollOffsetPx = 85,
                fallbackIndex = 11,
                fallbackScrollOffsetPx = 200,
                totalItemsCount = 30
            )
        )
        // If anchor message is absent, clamp fallback index safely within measured total
        assertEquals(
            ReturnScrollPlan.Item(index = 9, scrollOffsetPx = 120),
            resolveReturnScrollPlan(
                wasNearBottom = false,
                resolvedAnchorIndex = -1,
                anchorScrollOffsetPx = 0,
                fallbackIndex = 42,
                fallbackScrollOffsetPx = 120,
                totalItemsCount = 10
            )
        )
    }

    @Test
    fun returnLayoutReadyRejectsForeignSubagentAndStaleShortLayout() {
        // Foreign subagent cascadeId still in shared ViewModel -> NOT ready
        assertFalse(
            isReturnLayoutReady(
                currentUiCascadeId = "subagent-1",
                targetCascadeId = "parent-1",
                messageCount = 3,
                expectedLazyItemCount = 4,
                measuredTotalItemsCount = 4
            )
        )
        // Parent loaded 20 messages (expected 22 items), but LazyColumn still reports subagent's 4 items -> NOT ready
        assertFalse(
            isReturnLayoutReady(
                currentUiCascadeId = "parent-1",
                targetCascadeId = "parent-1",
                messageCount = 20,
                expectedLazyItemCount = 22,
                measuredTotalItemsCount = 4
            )
        )
        // Parent loaded 20 messages, LazyColumn unmounted (0 items) -> NOT ready
        assertFalse(
            isReturnLayoutReady(
                currentUiCascadeId = "parent-1",
                targetCascadeId = "parent-1",
                messageCount = 20,
                expectedLazyItemCount = 22,
                measuredTotalItemsCount = 0
            )
        )
        // Parent loaded and LazyColumn measured all expected items -> READY
        assertTrue(
            isReturnLayoutReady(
                currentUiCascadeId = "parent-1",
                targetCascadeId = "parent-1",
                messageCount = 20,
                expectedLazyItemCount = 22,
                measuredTotalItemsCount = 22
            )
        )
    }

    @Test
    fun resumedSessionRecoveryPreventsDoubleEntryAndChildHijack() {
        // Rapid push+pop returned to RESUMED while ViewModel still holds subagent -> recover
        assertTrue(
            shouldTriggerResumedSessionRecovery(
                isScreenResumed = true,
                isSessionMismatched = true,
                isLeavingToChild = false,
                hasNavigatedBack = false,
                effectiveCascadeId = "parent-1",
                effectiveIsNewConversation = false,
                isSessionEntryInFlight = false
            )
        )
        // Already running enterSession() from initial composition -> suppress duplicate trigger
        assertFalse(
            shouldTriggerResumedSessionRecovery(
                isScreenResumed = true,
                isSessionMismatched = true,
                isLeavingToChild = false,
                hasNavigatedBack = false,
                effectiveCascadeId = "parent-1",
                effectiveIsNewConversation = false,
                isSessionEntryInFlight = true
            )
        )
        // Parent just tapped openSubagent and is pushing child -> do NOT hijack ViewModel back
        assertFalse(
            shouldTriggerResumedSessionRecovery(
                isScreenResumed = true,
                isSessionMismatched = true,
                isLeavingToChild = true,
                hasNavigatedBack = false,
                effectiveCascadeId = "parent-1",
                effectiveIsNewConversation = false,
                isSessionEntryInFlight = false
            )
        )
        // Local draft or already matched -> skip
        assertFalse(
            shouldTriggerResumedSessionRecovery(
                isScreenResumed = true,
                isSessionMismatched = true,
                isLeavingToChild = false,
                hasNavigatedBack = false,
                effectiveCascadeId = "local_draft_123",
                effectiveIsNewConversation = true,
                isSessionEntryInFlight = false
            )
        )
        assertFalse(
            shouldTriggerResumedSessionRecovery(
                isScreenResumed = true,
                isSessionMismatched = false,
                isLeavingToChild = false,
                hasNavigatedBack = false,
                effectiveCascadeId = "parent-1",
                effectiveIsNewConversation = false,
                isSessionEntryInFlight = false
            )
        )
    }

    @Test
    fun liveSyncReconciliationRespectsUserScrollSubpageReturnAndFailures() {
        // Genuine syncing -> live transition with untouched user should reconcile via unified non-animated path
        assertTrue(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = false,
                hasSyncFailure = false,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = false
            )
        )
        // Still syncing or was never syncing -> no-op
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = false,
                nowSyncingLive = false,
                hasSyncFailure = false,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = false
            )
        )
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = true,
                hasSyncFailure = false,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = false
            )
        )
        // User scrolled manually or returning from subpage -> must NOT jump
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = false,
                hasSyncFailure = false,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = true,
                preserveScrollOnReturn = false
            )
        )
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = false,
                hasSyncFailure = false,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = true
            )
        )
        // Sync failure or empty list -> skip
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = false,
                hasSyncFailure = true,
                hasMessages = true,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = false
            )
        )
        assertFalse(
            shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = true,
                nowSyncingLive = false,
                hasSyncFailure = false,
                hasMessages = false,
                hasUserManuallyScrolledThisVisit = false,
                preserveScrollOnReturn = false
            )
        )
    }

    @Test
    fun markdownEntryThresholdsKeepNormalReportsDeterministicAndProtectTorturePayloads() {
        // Ordinary structured daily reports (e.g. 28 blocks, 12KB) must render deterministically on frame 0
        assertFalse(shouldParseMarkdownAsync(contentLength = 12_000, isExport = false, isStreaming = false))
        assertFalse(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 28,
                contentLength = 12_000,
                isExport = false,
                isStreaming = false
            )
        )
        assertFalse(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 56,
                contentLength = 22_000,
                isExport = false,
                isStreaming = false
            )
        )
        // 110KB torture payloads still engage off-main parsing and progressive mounting
        assertTrue(shouldParseMarkdownAsync(contentLength = 110_000, isExport = false, isStreaming = false))
        assertTrue(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 90,
                contentLength = 110_000,
                isExport = false,
                isStreaming = false
            )
        )
        assertTrue(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 12,
                contentLength = 52_000,
                isExport = false,
                isStreaming = false
            )
        )
        // Streaming and share export are always synchronous & fully mounted
        assertFalse(shouldParseMarkdownAsync(contentLength = 110_000, isExport = true, isStreaming = false))
        assertFalse(shouldParseMarkdownAsync(contentLength = 110_000, isExport = false, isStreaming = true))
        assertFalse(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 120,
                contentLength = 110_000,
                isExport = true,
                isStreaming = false
            )
        )
        assertFalse(
            shouldProgressivelyMountMarkdownBlocks(
                blockCount = 120,
                contentLength = 110_000,
                isExport = false,
                isStreaming = true
            )
        )
    }

    @Test
    fun staleCacheDetectionAndUrgentPrefetchCooldownBypassMultiSecondThrottle() {
        // Higher server stepCount marks cache stale
        assertTrue(
            isCachedSnapshotKnownStale(
                expectedStepCount = 44,
                cachedStepCount = 34,
                expectedIsRunning = false,
                cachedIsRunning = false
            )
        )
        // Running -> idle transition marks cache stale even when stepCount is unknown
        assertTrue(
            isCachedSnapshotKnownStale(
                expectedStepCount = 0,
                cachedStepCount = 0,
                expectedIsRunning = false,
                cachedIsRunning = true
            )
        )
        // Equal stepCount and idle status is fresh
        assertFalse(
            isCachedSnapshotKnownStale(
                expectedStepCount = 44,
                cachedStepCount = 44,
                expectedIsRunning = false,
                cachedIsRunning = false
            )
        )
        // Unknown expectedStepCount (0) on idle cache never false-positives stale
        assertFalse(
            isCachedSnapshotKnownStale(
                expectedStepCount = 0,
                cachedStepCount = 34,
                expectedIsRunning = false,
                cachedIsRunning = false
            )
        )

        // Known-stale cache bypasses 3.5s/5.0s cooldown down to 600ms floor
        assertEquals(
            URGENT_PREFETCH_COOLDOWN_MS,
            effectiveActivePrefetchCooldownMs(isHot = false, isCacheKnownStale = true)
        )
        assertEquals(
            URGENT_PREFETCH_COOLDOWN_MS,
            effectiveActivePrefetchCooldownMs(isHot = true, isCacheKnownStale = true)
        )
        assertEquals(
            3_500L,
            effectiveActivePrefetchCooldownMs(isHot = true, isCacheKnownStale = false)
        )
        assertEquals(
            5_000L,
            effectiveActivePrefetchCooldownMs(isHot = false, isCacheKnownStale = false)
        )
    }

    @Test
    fun duplicateClientMessageIdAndIdNeverProduceCollidingLazyColumnKeys() {
        val dupMessages = listOf(
            GatewayMessageItem(
                id = "step-50",
                type = "user",
                role = "user",
                text = "first turn",
                stepIndex = 50,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "step-51",
                type = "user",
                role = "user",
                text = "duplicate cid step",
                stepIndex = 51,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "step-51",
                type = "user",
                role = "user",
                text = "triple collision same id and cid",
                stepIndex = 51,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "step-52",
                type = "agent",
                role = "assistant",
                text = "reply",
                stepIndex = 52
            )
        )

        val layout = buildChatRenderedLayout(
            messages = dupMessages,
            branchOrigin = null,
            showSharedBranchContext = false,
            hasMore = false,
            isRunning = false,
            isAwaitingResponse = false
        )

        assertEquals(4, layout.displayBranchRenderKeys.size)
        // Every LazyColumn key must be strictly unique so SubcomposeLayout never throws IllegalArgumentException.
        assertEquals(4, layout.displayBranchRenderKeys.toSet().size)
        // First occurrence keeps exact stableRenderKey so optimistic -> confirmed transitions stay flicker-free.
        assertEquals("user-cid-opt_1798439618500", layout.displayBranchRenderKeys[0])
        assertEquals("user-cid-opt_1798439618500#step-51", layout.displayBranchRenderKeys[1])
        assertEquals("user-cid-opt_1798439618500#dup2", layout.displayBranchRenderKeys[2])
        assertEquals("step-52", layout.displayBranchRenderKeys[3])

        // Disambiguated render keys resolve back to their list positions and canonical IDs.
        assertEquals(0, layout.resolveItemIndex("user-cid-opt_1798439618500", null, false))
        assertEquals(1, layout.resolveItemIndex("user-cid-opt_1798439618500#step-51", null, false))
        assertEquals(2, layout.resolveItemIndex("user-cid-opt_1798439618500#dup2", null, false))

        val lookup = buildMessageRenderKeyLookup(dupMessages)
        assertEquals("step-50", lookup["user-cid-opt_1798439618500"])
        assertEquals("step-51", lookup["user-cid-opt_1798439618500#step-51"])
        assertEquals("step-51", lookup["user-cid-opt_1798439618500#dup2"])
    }
}
