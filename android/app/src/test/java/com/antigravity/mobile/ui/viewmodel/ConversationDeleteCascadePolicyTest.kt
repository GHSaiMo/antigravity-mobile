package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.L10n
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ConversationDeleteCascadePolicyTest {

    @After
    fun tearDown() {
        L10n.setLanguagePreference("system")
    }

    @Test
    fun ignoresPromotedStandaloneForks() {
        val nodes = listOf(
            ConversationDeleteCascadeNode("parent-1", isSideQuestion = false, branchParentId = null, isWorking = false),
            ConversationDeleteCascadeNode("promoted-1", isSideQuestion = false, branchParentId = "parent-1", isWorking = true),
        )
        val impact = computeConversationDeleteCascadeImpact("parent-1", nodes)
        assertFalse(impact.hasSideBranches)
        assertEquals(0, impact.totalCount)
        assertEquals(0, impact.runningCount)
    }

    @Test
    fun countsDirectAndNestedSideQuestionsAndRunningCount() {
        val nodes = listOf(
            ConversationDeleteCascadeNode("parent-1", isSideQuestion = false, branchParentId = null, isWorking = false),
            ConversationDeleteCascadeNode("side-1", isSideQuestion = true, branchParentId = "parent-1", isWorking = true),
            ConversationDeleteCascadeNode("side-2", isSideQuestion = true, branchParentId = "parent-1", isWorking = false),
            ConversationDeleteCascadeNode("nested-3", isSideQuestion = true, branchParentId = "side-1", isWorking = true),
            ConversationDeleteCascadeNode("other-side", isSideQuestion = true, branchParentId = "parent-2", isWorking = true),
            ConversationDeleteCascadeNode("promoted-fork", isSideQuestion = false, branchParentId = "parent-1", isWorking = true),
        )
        val impact = computeConversationDeleteCascadeImpact("parent-1", nodes)
        assertTrue(impact.hasSideBranches)
        assertEquals(listOf("side-1", "side-2", "nested-3"), impact.descendantIds)
        assertEquals(3, impact.totalCount)
        assertEquals(2, impact.runningCount)

        assertFalse(computeConversationDeleteCascadeImpact("side-2", nodes).hasSideBranches)
        val side1Impact = computeConversationDeleteCascadeImpact("side-1", nodes)
        assertEquals(listOf("nested-3"), side1Impact.descendantIds)
        assertEquals(1, side1Impact.runningCount)
    }

    @Test
    fun handlesCyclesAndDuplicatesSafely() {
        val nodes = listOf(
            ConversationDeleteCascadeNode("a", isSideQuestion = true, branchParentId = "b", isWorking = true),
            ConversationDeleteCascadeNode("b", isSideQuestion = true, branchParentId = "a", isWorking = false),
            ConversationDeleteCascadeNode("b", isSideQuestion = true, branchParentId = "a", isWorking = true),
        )
        val impact = computeConversationDeleteCascadeImpact("a", nodes)
        assertEquals(listOf("b"), impact.descendantIds)
        assertEquals(0, impact.runningCount)
    }

    @Test
    fun formatsLocalizedCascadeWarningBodiesInZhAndEn() {
        L10n.setLanguagePreference("zh")
        assertEquals(
            "此操作将永久删除会话记录且无法撤销。",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact.NONE),
        )
        assertEquals(
            "该会话下有 1 个 /btw 旁路分支将被一并永久删除，且无法撤销。",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1"), runningCount = 0)),
        )
        assertEquals(
            "该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1"), runningCount = 1)),
        )
        assertEquals(
            "该会话下有 3 个 /btw 旁路分支将被一并永久删除，且无法撤销。",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1", "s2", "s3"), runningCount = 0)),
        )
        assertEquals(
            "该会话下有 3 个 /btw 旁路分支（含 2 个运行中）将被一并永久删除，且无法撤销。",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1", "s2", "s3"), runningCount = 2)),
        )

        L10n.setLanguagePreference("en")
        assertEquals(
            "1 /btw side branch under this conversation will also be permanently deleted and cannot be undone.",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1"), runningCount = 0)),
        )
        assertEquals(
            "1 running /btw side branch under this conversation will also be permanently deleted and cannot be undone.",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1"), runningCount = 1)),
        )
        assertEquals(
            "3 /btw side branches under this conversation will also be permanently deleted and cannot be undone.",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1", "s2", "s3"), runningCount = 0)),
        )
        assertEquals(
            "3 /btw side branches (2 running) under this conversation will also be permanently deleted and cannot be undone.",
            formatConversationDeleteConfirmBody(ConversationDeleteCascadeImpact(listOf("s1", "s2", "s3"), runningCount = 2)),
        )
    }
}
