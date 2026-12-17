package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.data.model.ConversationStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TabletSplitLayoutTest {

    @Test
    fun shouldUseSplitLayout_excludesPhonesAndEnablesTabletsAndUnfoldedFoldables() {
        // Regular phone portrait (411x914dp) & landscape (914x411dp): must remain single-pane
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(411, 914, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(914, 411, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(390, 844, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(844, 390, enabled = true))

        // 8-inch tablet portrait (600x960dp): too narrow -> single-pane; landscape (960x600dp) -> split
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(600, 960, enabled = true))
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(960, 600, enabled = true))

        // 10–13 inch tablet portrait (800x1280dp) & landscape (1280x800dp) -> split
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(800, 1280, enabled = true))
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(1280, 800, enabled = true))

        // Unfolded foldable (760x820dp / 841x673dp) -> split; cover screen (360x840dp) -> single-pane
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(760, 820, enabled = true))
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(841, 673, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(360, 840, enabled = true))

        // Boundary exact match (700x500dp)
        assertTrue(TabletSplitLayoutConfig.shouldUseSplitLayout(700, 500, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(699, 500, enabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(700, 499, enabled = true))

        // User opt-out disables split even on large tablet
        assertFalse(TabletSplitLayoutConfig.shouldUseSplitLayout(1280, 800, enabled = false))
    }

    @Test
    fun shouldShowSplitLayoutSetting_hidesOnPhonesAndShowsOnTabletsOrWhenDisabled() {
        // Phones (both portrait & landscape) never see the toggle while enabled (default)
        assertFalse(TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(411, 914, currentlyEnabled = true))
        assertFalse(TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(914, 411, currentlyEnabled = true))

        // 8-inch tablet portrait (600x960dp) can reach split in landscape -> show setting
        assertTrue(TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(600, 960, currentlyEnabled = true))
        // 11-inch tablet -> show setting
        assertTrue(TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(1280, 800, currentlyEnabled = true))

        // If user turned it off, always show setting so they can turn it back on
        assertTrue(TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(411, 914, currentlyEnabled = false))
    }

    @Test
    fun desktopWorkbenchPolicy_enforcesTabletGeometryAndExcludesDemoOrUnpaired() {
        // Requires paired + non-demo + tablet geometry + opt-in
        assertTrue(
            TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                windowWidthDp = 1280,
                windowHeightDp = 800,
                enabled = true,
                isPaired = true,
                isDemoMode = false
            )
        )
        assertFalse(
            TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                windowWidthDp = 1280,
                windowHeightDp = 800,
                enabled = false,
                isPaired = true,
                isDemoMode = false
            )
        )
        // Demo Mode and unpaired sessions must NEVER activate Desktop Workbench
        assertFalse(
            TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                windowWidthDp = 1280,
                windowHeightDp = 800,
                enabled = true,
                isPaired = true,
                isDemoMode = true
            )
        )
        assertFalse(
            TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                windowWidthDp = 1280,
                windowHeightDp = 800,
                enabled = true,
                isPaired = false,
                isDemoMode = false
            )
        )
        // Phones (portrait or landscape) never activate Desktop Workbench
        assertFalse(
            TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                windowWidthDp = 914,
                windowHeightDp = 411,
                enabled = true,
                isPaired = true,
                isDemoMode = false
            )
        )

        // Settings toggle visibility: hidden on phones, Demo Mode, and unpaired
        assertFalse(
            TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
                screenWidthDp = 411,
                screenHeightDp = 914,
                isPaired = true,
                isDemoMode = false,
                currentlyEnabled = false
            )
        )
        assertFalse(
            TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
                screenWidthDp = 1280,
                screenHeightDp = 800,
                isPaired = true,
                isDemoMode = true,
                currentlyEnabled = true
            )
        )
        assertFalse(
            TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
                screenWidthDp = 1280,
                screenHeightDp = 800,
                isPaired = false,
                isDemoMode = false,
                currentlyEnabled = false
            )
        )
        assertTrue(
            TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
                screenWidthDp = 1280,
                screenHeightDp = 800,
                isPaired = true,
                isDemoMode = false,
                currentlyEnabled = false
            )
        )
    }

    @Test
    fun computeSidebarWidthDp_clampsGracefullyAcrossTabletWidths() {
        assertEquals(316, TabletSplitLayoutConfig.computeSidebarWidthDp(700))
        assertEquals(316, TabletSplitLayoutConfig.computeSidebarWidthDp(840))
        assertEquals(345, TabletSplitLayoutConfig.computeSidebarWidthDp(960))
        assertEquals(380, TabletSplitLayoutConfig.computeSidebarWidthDp(1020))
        assertEquals(380, TabletSplitLayoutConfig.computeSidebarWidthDp(1280))
    }

    @Test
    fun splitDetailStack_handlesRootSelectionSubagentPushPopDeleteAndDraftPromotion() {
        var stack = SplitDetailStack.EMPTY
        assertTrue(stack.isEmpty)
        assertNull(stack.root)
        assertNull(stack.top)
        assertFalse(stack.canPopInsideDetail)

        // Select root draft
        val draft = SplitChatDestination(
            cascadeId = "local_draft_1",
            title = "New Chat",
            isNew = true,
            status = ConversationStatus.IDLE
        )
        stack = stack.selectRoot(draft)
        assertTrue(stack.isNotEmpty)
        assertFalse(stack.canPopInsideDetail)
        assertEquals("local_draft_1", stack.top?.effectiveCascadeId)

        // Promote draft without changing stable composition key `cascadeId`
        stack = stack.promoteCascadeId("local_draft_1", "srv-abc-123", "Build Plan")
        assertEquals("local_draft_1", stack.top?.cascadeId)
        assertEquals("srv-abc-123", stack.top?.effectiveCascadeId)
        assertEquals("Build Plan", stack.top?.title)
        assertFalse(stack.top!!.isNew)
        assertTrue(stack.top!!.matches("local_draft_1"))
        assertTrue(stack.top!!.matches("srv-abc-123"))

        // Push subagent atop root
        val sub = SplitChatDestination(
            cascadeId = "sub-999",
            title = "Researcher",
            status = ConversationStatus.RUNNING
        )
        stack = stack.push(sub)
        assertTrue(stack.canPopInsideDetail)
        assertEquals(2, stack.entries.size)
        assertEquals("srv-abc-123", stack.root?.effectiveCascadeId)
        assertEquals("sub-999", stack.top?.effectiveCascadeId)

        // Pushing same top again is a no-op
        assertEquals(stack, stack.push(sub))

        // Pushing parent when already immediately below top pops back to parent
        stack = stack.push(SplitChatDestination(cascadeId = "srv-abc-123", title = "Build Plan"))
        assertEquals(1, stack.entries.size)
        assertFalse(stack.canPopInsideDetail)
        assertEquals("srv-abc-123", stack.top?.effectiveCascadeId)

        // popInsideDetail on root stays at root
        assertEquals(stack, stack.popInsideDetail())

        // openWithParent opens parent + side question
        val side = SplitChatDestination(cascadeId = "side-42", title = "Side Q")
        stack = stack.openWithParent(
            parent = SplitChatDestination(cascadeId = "srv-abc-123", title = "Build Plan"),
            child = side
        )
        assertEquals(2, stack.entries.size)
        assertTrue(stack.canPopInsideDetail)
        assertEquals("side-42", stack.top?.effectiveCascadeId)

        // popInsideDetail returns to parent
        stack = stack.popInsideDetail()
        assertEquals(1, stack.entries.size)
        assertEquals("srv-abc-123", stack.top?.effectiveCascadeId)

        // Removing active cascade clears stack cleanly
        stack = stack.removeCascade("srv-abc-123")
        assertTrue(stack.isEmpty)
    }

    @Test
    fun resolveEffectiveChatCascadeId_preservesInitialPromotedIdAcrossRemounts() {
        // After popping back from a subagent/btw child onto a promoted draft in split mode,
        // ChatScreen remounts fresh with promotedCascadeId=null and initialPromotedCascadeId="srv-abc-123".
        assertEquals(
            "srv-abc-123",
            resolveEffectiveChatCascadeId(
                cascadeId = "local_draft_1",
                promotedCascadeId = null,
                initialPromotedCascadeId = "srv-abc-123",
                isDraftPromotion = false,
                liveCascadeId = "sub-999"
            )
        )
        // Local promotedCascadeId takes precedence once set in-memory.
        assertEquals(
            "srv-newer-456",
            resolveEffectiveChatCascadeId(
                cascadeId = "local_draft_1",
                promotedCascadeId = "srv-newer-456",
                initialPromotedCascadeId = "srv-abc-123",
                isDraftPromotion = false,
                liveCascadeId = "srv-newer-456"
            )
        )
        // Live draft promotion resolves to liveCascadeId when not yet promoted.
        assertEquals(
            "srv-live-789",
            resolveEffectiveChatCascadeId(
                cascadeId = "local_draft_1",
                promotedCascadeId = null,
                initialPromotedCascadeId = null,
                isDraftPromotion = true,
                liveCascadeId = "srv-live-789"
            )
        )
        // Blank initialPromotedCascadeId falls back to original cascadeId.
        assertEquals(
            "local_draft_1",
            resolveEffectiveChatCascadeId(
                cascadeId = "local_draft_1",
                promotedCascadeId = null,
                initialPromotedCascadeId = "   ",
                isDraftPromotion = false,
                liveCascadeId = "local_draft_1"
            )
        )
    }
}
