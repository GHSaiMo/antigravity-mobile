package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.service.PreferencesManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SideQuestionSortingTest {

    private fun conv(
        id: String,
        status: ConversationStatus = ConversationStatus.IDLE,
        hasRunningTasks: Boolean = false,
        lastModifiedTime: String = "2026-12-04T10:00:00Z",
        lastUserInputTime: String? = null,
        createdTime: String = "2026-12-04T09:00:00Z",
        isPinned: Boolean = false,
        isArchived: Boolean = false,
        isSideQuestion: Boolean = false,
        branchParentId: String? = null,
        workspaceName: String = "WorkspaceA",
        projectId: String? = "proj-a"
    ): ConversationItem = ConversationItem(
        id = id,
        title = "Title $id",
        status = status,
        hasRunningTasks = hasRunningTasks,
        lastModifiedTime = lastModifiedTime,
        lastUserInputTime = lastUserInputTime,
        createdTime = createdTime,
        isPinned = isPinned,
        isArchived = isArchived,
        isSideQuestion = isSideQuestion,
        branchParentId = branchParentId,
        workspaceName = workspaceName,
        projectId = projectId
    )

    @Test
    fun recentSort_bubblesIdleParentWithRunningSideBranchAboveNewerIdleConversations() {
        val recentIdle1 = conv(id = "greeting", lastModifiedTime = "2026-12-05T00:00:00Z")
        val recentIdle2 = conv(id = "surface", lastModifiedTime = "2026-12-04T20:00:00Z")
        val surfaceIdleBranch = conv(
            id = "surface-btw",
            isSideQuestion = true,
            branchParentId = "surface",
            lastModifiedTime = "2026-12-04T20:00:00Z"
        )
        val oldParent1 = conv(id = "parent-1", lastModifiedTime = "2026-12-04T14:00:00Z")
        val runningBranch1 = conv(
            id = "btw-1",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "parent-1",
            lastModifiedTime = "2026-12-05T00:44:00Z"
        )
        val oldParent2 = conv(id = "parent-2", lastModifiedTime = "2026-12-04T14:00:00Z")
        val idleBranch2a = conv(
            id = "btw-2a",
            status = ConversationStatus.IDLE,
            isSideQuestion = true,
            branchParentId = "parent-2",
            lastModifiedTime = "2026-12-04T15:00:00Z"
        )
        val runningBranch2b = conv(
            id = "btw-2b",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "parent-2",
            lastModifiedTime = "2026-12-05T00:45:00Z"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(
                recentIdle1,
                recentIdle2,
                surfaceIdleBranch,
                oldParent1,
                runningBranch1,
                oldParent2,
                idleBranch2a,
                runningBranch2b
            ),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )

        // parent-2 (working branch updated at 00:45) and parent-1 (working branch at 00:44)
        // must bubble above greeting (00:00) and surface (20:00).
        // Inside parent-2, the working branch btw-2b must precede idle btw-2a so drawer preview highlights it.
        assertEquals(
            listOf("parent-2", "btw-2b", "btw-2a", "parent-1", "btw-1", "greeting", "surface", "surface-btw"),
            sorted.map { it.id }
        )
    }

    @Test
    fun recentSort_respectsPinnedAboveActionBranchAboveWorkingBranch() {
        val pinnedOld = conv(id = "pinned", isPinned = true, lastModifiedTime = "2026-12-01T00:00:00Z")
        val runningMain = conv(id = "main-run", status = ConversationStatus.RUNNING, lastModifiedTime = "2026-12-05T00:50:00Z")
        val parentWithActionBranch = conv(id = "p-act", lastModifiedTime = "2026-12-04T10:00:00Z")
        val actionBranch = conv(
            id = "b-act",
            status = ConversationStatus.ACTION,
            isSideQuestion = true,
            branchParentId = "p-act",
            lastModifiedTime = "2026-12-05T00:40:00Z"
        )
        val parentWithTaskBranch = conv(id = "p-task", lastModifiedTime = "2026-12-04T10:00:00Z")
        val taskBranch = conv(
            id = "b-task",
            status = ConversationStatus.IDLE,
            hasRunningTasks = true,
            isSideQuestion = true,
            branchParentId = "p-task",
            lastModifiedTime = "2026-12-05T00:48:00Z"
        )
        val idleNew = conv(id = "idle-new", lastModifiedTime = "2026-12-05T00:49:00Z")

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(idleNew, parentWithTaskBranch, taskBranch, parentWithActionBranch, actionBranch, runningMain, pinnedOld),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )

        assertEquals(
            listOf("pinned", "p-act", "b-act", "main-run", "p-task", "b-task", "idle-new"),
            sorted.map { it.id }
        )
    }

    @Test
    fun recentSort_bubblesNestedSideQuestionChainToRootParent() {
        val idleNew = conv(id = "idle-new", lastModifiedTime = "2026-12-05T00:30:00Z")
        val root = conv(id = "root", lastModifiedTime = "2026-12-04T10:00:00Z")
        val child1 = conv(
            id = "b1",
            status = ConversationStatus.IDLE,
            isSideQuestion = true,
            branchParentId = "root",
            lastModifiedTime = "2026-12-04T11:00:00Z"
        )
        val grandChildRunning = conv(
            id = "b2",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "b1",
            lastModifiedTime = "2026-12-05T00:45:00Z"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(idleNew, root, child1, grandChildRunning),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )

        assertEquals("root", sorted.first().id)
        assertEquals(listOf("root", "b2", "b1", "idle-new"), sorted.map { it.id })
    }

    @Test
    fun recentSort_keepsRecentlyFinishedSideBranchParentNearTopOfIdleList() {
        val idleMid = conv(id = "idle-mid", lastModifiedTime = "2026-12-05T00:00:00Z")
        val oldParent = conv(id = "old-parent", lastModifiedTime = "2026-12-03T00:00:00Z")
        val justFinishedBranch = conv(
            id = "btw-done",
            status = ConversationStatus.IDLE,
            isSideQuestion = true,
            branchParentId = "old-parent",
            lastModifiedTime = "2026-12-05T00:49:00Z"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(idleMid, oldParent, justFinishedBranch),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )

        assertEquals(listOf("old-parent", "btw-done", "idle-mid"), sorted.map { it.id })
    }

    @Test
    fun creationSort_doesNotBubbleWorkingSideBranchAboveNewerCreation() {
        val newerMain = conv(
            id = "newer-main",
            createdTime = "2026-12-05T00:00:00Z",
            lastModifiedTime = "2026-12-05T00:00:00Z"
        )
        val olderParent = conv(
            id = "older-parent",
            createdTime = "2026-12-04T00:00:00Z",
            lastModifiedTime = "2026-12-04T00:00:00Z"
        )
        val runningBranch = conv(
            id = "running-btw",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "older-parent",
            createdTime = "2026-12-05T00:45:00Z",
            lastModifiedTime = "2026-12-05T00:45:00Z"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(olderParent, runningBranch, newerMain),
            sortOrder = PreferencesManager.SORT_ORDER_CREATED
        )

        assertEquals(listOf("newer-main", "older-parent", "running-btw"), sorted.map { it.id })
    }

    @Test
    fun reorderCooldown_keepsParentWithWorkingBranchGluedInWorkingTier() {
        val idleTop = conv(id = "idle-1", lastModifiedTime = "2026-12-05T00:10:00Z")
        val parent = conv(id = "parent-1", lastModifiedTime = "2026-12-04T10:00:00Z")
        val branch = conv(
            id = "btw-1",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "parent-1",
            lastModifiedTime = "2026-12-05T00:45:00Z"
        )

        // Initially idle -> branch flips to RUNNING -> hasNewUrgentConversationOrGroup triggers immediate reorder.
        val prevIdle = listOf(
            idleTop,
            parent,
            branch.copy(status = ConversationStatus.IDLE, lastModifiedTime = "2026-12-04T10:00:00Z")
        )
        val sortedWorking = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(idleTop, parent, branch),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )
        assertTrue(ConversationListViewModel.hasNewUrgentConversationOrGroup(prevIdle, sortedWorking))
        assertEquals(listOf("parent-1", "btw-1", "idle-1"), sortedWorking.map { it.id })

        // On subsequent poll during cooldown, branch is still running (no new urgent item):
        // bufferGroupReorderDuringCooldown must NOT split btw-1 away from parent-1 or drop parent-1 below idle-1.
        val updatedIdle = idleTop.copy(lastModifiedTime = "2026-12-05T00:46:00Z")
        val nextSorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(updatedIdle, parent, branch),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )
        assertFalse(ConversationListViewModel.hasNewUrgentConversationOrGroup(sortedWorking, nextSorted))
        val buffered = ConversationListViewModel.bufferGroupReorderDuringCooldown(sortedWorking, nextSorted)
        assertEquals(listOf("parent-1", "btw-1", "idle-1"), buffered.map { it.id })
    }

    @Test
    fun archivedParentDoesNotAbsorbNonArchivedRunningSideBranch() {
        val archivedParent = conv(
            id = "arch-parent",
            isArchived = true,
            lastModifiedTime = "2026-12-01T00:00:00Z"
        )
        val activeRunningBranch = conv(
            id = "orphan-btw",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "arch-parent",
            lastModifiedTime = "2026-12-05T00:45:00Z"
        )
        val idleActive = conv(id = "idle-active", lastModifiedTime = "2026-12-05T00:30:00Z")

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(archivedParent, idleActive, activeRunningBranch),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )

        // Running branch stays top-level working; archived parent stays at the bottom by its own old timestamp.
        assertEquals(listOf("orphan-btw", "idle-active", "arch-parent"), sorted.map { it.id })
    }

    @Test
    fun workspaceSections_reflectBranchActivityAndKeepWorkingParentInsideTopFiveCap() {
        val ws1Items = (1..6).map { idx ->
            conv(
                id = "ws1-idle-$idx",
                workspaceName = "ProjectAlpha",
                projectId = "proj-alpha",
                lastModifiedTime = "2026-12-05T00:0$idx:00Z"
            )
        }
        val oldParentInWs1 = conv(
            id = "ws1-old-parent",
            workspaceName = "ProjectAlpha",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-04T01:00:00Z"
        )
        val workingBranchInWs1 = conv(
            id = "ws1-working-btw",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            branchParentId = "ws1-old-parent",
            workspaceName = "ProjectAlpha",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-05T00:55:00Z"
        )
        val ws2Idle = conv(
            id = "ws2-idle",
            workspaceName = "ProjectBeta",
            projectId = "proj-beta",
            lastModifiedTime = "2026-12-05T00:30:00Z"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = ws1Items + listOf(oldParentInWs1, workingBranchInWs1, ws2Idle),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT
        )
        val sections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = sorted,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap()
        )

        // ProjectAlpha has latest branch activity at 00:55 (> ProjectBeta at 00:30)
        assertEquals("ProjectAlpha", sections[0].displayName)
        // ws1-old-parent must be first inside ProjectAlpha and visible (never truncated past the 5-item cap).
        assertEquals("ws1-old-parent", sections[0].visibleGroups.first().root.id)
        assertEquals(listOf("ws1-working-btw"), sections[0].visibleGroups.first().branches.map { it.id })
    }

    @Test
    fun lastPromptSort_preservesPinnedActionRunningPriorityAndOrdersByLastUserInputTime() {
        val bgUpdated = conv(
            id = "bg-updated",
            lastModifiedTime = "2026-12-28T09:20:00Z",
            lastUserInputTime = "2026-12-28T08:30:00Z",
            workspaceName = "BgProject",
            projectId = "proj-bg"
        )
        val freshPrompt = conv(
            id = "fresh-prompt",
            lastModifiedTime = "2026-12-28T09:16:00Z",
            lastUserInputTime = "2026-12-28T09:15:00Z",
            workspaceName = "FreshProject",
            projectId = "proj-fresh"
        )
        val fallbackNoPrompt = conv(
            id = "fallback-no-prompt",
            lastModifiedTime = "2026-12-28T09:00:00Z",
            lastUserInputTime = null,
            workspaceName = "FallbackProject",
            projectId = "proj-fb"
        )
        val actionOldPrompt = conv(
            id = "action-old-prompt",
            status = ConversationStatus.ACTION,
            lastModifiedTime = "2026-12-28T09:19:00Z",
            lastUserInputTime = "2026-12-28T08:40:00Z",
            workspaceName = "ActionProject",
            projectId = "proj-act"
        )
        val runningOldPrompt = conv(
            id = "running-old-prompt",
            status = ConversationStatus.RUNNING,
            lastModifiedTime = "2026-12-28T09:21:00Z",
            lastUserInputTime = "2026-12-28T08:50:00Z",
            workspaceName = "RunProject",
            projectId = "proj-run"
        )
        val pinnedOld = conv(
            id = "pinned-old",
            isPinned = true,
            lastModifiedTime = "2026-12-20T00:00:00Z",
            lastUserInputTime = "2026-12-20T00:00:00Z",
            workspaceName = "PinnedProject",
            projectId = "proj-pin"
        )

        val sorted = ConversationListViewModel.sortConversationsWithBranches(
            items = listOf(bgUpdated, freshPrompt, fallbackNoPrompt, actionOldPrompt, runningOldPrompt, pinnedOld),
            sortOrder = PreferencesManager.SORT_ORDER_LAST_PROMPT
        )

        assertEquals(
            listOf("pinned-old", "action-old-prompt", "running-old-prompt", "fresh-prompt", "fallback-no-prompt", "bg-updated"),
            sorted.map { it.id }
        )

        // Project sections ordered by recent prompt activity place FreshProject ahead of BgProject.
        val sections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = listOf(bgUpdated, freshPrompt),
            sortOrder = PreferencesManager.SORT_ORDER_LAST_PROMPT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            sortProjectFoldersByRecentActivity = true
        )
        assertEquals(listOf("FreshProject", "BgProject"), sections.map { it.displayName })
    }
}
