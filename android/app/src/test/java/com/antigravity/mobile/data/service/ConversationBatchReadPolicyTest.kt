package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.ProjectItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ConversationBatchReadPolicyTest {

    private fun sampleConversation(
        id: String = "c1",
        status: ConversationStatus = ConversationStatus.IDLE,
        lastModifiedTime: String? = null,
        isSubagent: Boolean = false,
        isUnread: Boolean = true,
        draftProject: ProjectItem? = null,
        isArchived: Boolean = false,
        isSideQuestion: Boolean = false,
        hasRunningTasks: Boolean = false,
        hasRunningSubagents: Boolean = false,
        swarmWorkingCount: Int = 0,
    ): ConversationItem = ConversationItem(
        id = id,
        title = "Conv $id",
        status = status,
        lastModifiedTime = lastModifiedTime,
        isSubagent = isSubagent,
        isUnread = isUnread,
        draftProject = draftProject,
        isArchived = isArchived,
        isSideQuestion = isSideQuestion,
        hasRunningTasks = hasRunningTasks,
        hasRunningSubagents = hasRunningSubagents,
        swarmWorkingCount = swarmWorkingCount,
    )

    @Test
    fun isMarkableUnread_rawBooleans_matchesIosSemantics() {
        assertTrue(
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Pending approval (needsAction) must never be cleared",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = true,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Side questions must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = true,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Subagents must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = true,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Local drafts must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = true,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Archived conversations must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = true,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Running conversations must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = true,
                needsAction = false,
                isError = false,
                isUnread = true,
            )
        )
        assertFalse(
            "Error conversations must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = true,
                isUnread = true,
            )
        )
        assertFalse(
            "Already-read conversations must be excluded",
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft = false,
                isSideQuestion = false,
                isSubagent = false,
                isArchived = false,
                isWorking = false,
                needsAction = false,
                isError = false,
                isUnread = false,
            )
        )
    }

    @Test
    fun isMarkableUnread_conversationItem_mapsAllFieldsAccurately() {
        assertTrue(ConversationBatchReadPolicy.isMarkableUnread(sampleConversation(id = "idle-unread")))
        assertTrue(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "cancelled-unread", status = ConversationStatus.CANCELLED)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "action-unread", status = ConversationStatus.ACTION)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "running-unread", status = ConversationStatus.RUNNING)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "bg-task-unread", hasRunningTasks = true)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "subagent-running-unread", hasRunningSubagents = true)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "swarm-running-unread", swarmWorkingCount = 2)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "error-unread", status = ConversationStatus.ERROR)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "local_draft_1")
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "draft_2")
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "c-draft-proj", draftProject = ProjectItem(name = "Demo"))
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "side-q", isSideQuestion = true)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "sub-1", isSubagent = true)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "arch-1", isArchived = true)
            )
        )
        assertFalse(
            ConversationBatchReadPolicy.isMarkableUnread(
                sampleConversation(id = "read-1", isUnread = false)
            )
        )
    }

    @Test
    fun confirmationThreshold_guardsBulkClears() {
        assertEquals(5, ConversationBatchReadPolicy.CONFIRMATION_THRESHOLD)
        assertEquals(100, ConversationBatchReadPolicy.MAX_CHUNK_SIZE)
        assertEquals(60_000L, ConversationBatchReadPolicy.FUTURE_SKEW_ISOLATION_MS)

        assertFalse(ConversationBatchReadPolicy.requiresConfirmation(0))
        assertFalse(ConversationBatchReadPolicy.requiresConfirmation(4))
        assertTrue(ConversationBatchReadPolicy.requiresConfirmation(5))
        assertTrue(ConversationBatchReadPolicy.requiresConfirmation(25))
    }

    @Test
    fun effectiveViewTimeMs_respectsNowAndLastModifiedPlusOneSecondFloor() {
        val nowMs = 1_800_000_000_000L
        assertEquals(nowMs, ConversationBatchReadPolicy.effectiveViewTimeMs(0L, nowMs))
        assertEquals(nowMs, ConversationBatchReadPolicy.effectiveViewTimeMs(nowMs - 30_000L, nowMs))
        assertEquals(nowMs + 1_000L, ConversationBatchReadPolicy.effectiveViewTimeMs(nowMs, nowMs))
        assertEquals(nowMs + 11_000L, ConversationBatchReadPolicy.effectiveViewTimeMs(nowMs + 10_000L, nowMs))
    }

    @Test
    fun makeBatchPlan_dedupsFiltersTombstonesChunksAndIsolatesClockSkew() {
        val nowMs = 1_800_000_000_000L
        val normalModIso = ConversationBatchReadPolicy.formatIsoUtc(nowMs - 30_000L)
        val slightAheadModIso = ConversationBatchReadPolicy.formatIsoUtc(nowMs + 10_000L)
        val skewedFutureModIso = ConversationBatchReadPolicy.formatIsoUtc(nowMs + 600_000L) // +10 min

        val items = listOf(
            sampleConversation(id = "  ", lastModifiedTime = normalModIso),
            sampleConversation(id = "deleted-1", lastModifiedTime = normalModIso),
            sampleConversation(id = "needs-approval", status = ConversationStatus.ACTION, lastModifiedTime = normalModIso),
            sampleConversation(id = "already-read", isUnread = false, lastModifiedTime = normalModIso),
            sampleConversation(id = "c1", lastModifiedTime = normalModIso),
            sampleConversation(id = "c1", lastModifiedTime = slightAheadModIso), // duplicate must be ignored
            sampleConversation(id = "c2", lastModifiedTime = slightAheadModIso),
            sampleConversation(id = "c-skewed", lastModifiedTime = skewedFutureModIso),
            sampleConversation(id = "c3", lastModifiedTime = null),
        )

        val chunks = ConversationBatchReadPolicy.makeBatchPlan(
            items = items,
            nowMs = nowMs,
            deletedIds = setOf("deleted-1"),
            chunkSize = 2,
        )

        assertEquals(3, chunks.size)

        // Chunk 0: first 2 normal items, max viewDate stays within 60s skew bound
        assertEquals(listOf("c1", "c2"), chunks[0].cascadeIds)
        assertEquals(ConversationBatchReadPolicy.formatIsoUtc(nowMs + 11_000L), chunks[0].viewDateIso)

        // Chunk 1: remaining normal item, unaffected by c2 or c-skewed
        assertEquals(listOf("c3"), chunks[1].cascadeIds)
        assertEquals(ConversationBatchReadPolicy.formatIsoUtc(nowMs), chunks[1].viewDateIso)

        // Chunk 2: skewed item isolated into its own single-item RPC
        assertEquals(listOf("c-skewed"), chunks[2].cascadeIds)
        assertEquals(ConversationBatchReadPolicy.formatIsoUtc(nowMs + 601_000L), chunks[2].viewDateIso)
    }

    @Test
    fun makeBatchPlan_exact60SecondSkewBoundary() {
        val nowMs = 1_800_000_000_000L
        // lastModified = now + 59s -> floor = now + 60s -> viewTime - now == 60_000ms (NOT > 60s -> normal)
        val atBoundIso = ConversationBatchReadPolicy.formatIsoUtc(nowMs + 59_000L)
        // lastModified = now + 59.001s -> floor = now + 60.001s -> viewTime - now == 60_001ms (> 60s -> isolated)
        val overBoundIso = ConversationBatchReadPolicy.formatIsoUtc(nowMs + 59_001L)

        val chunks = ConversationBatchReadPolicy.makeBatchPlan(
            items = listOf(
                sampleConversation(id = "c-normal", lastModifiedTime = null),
                sampleConversation(id = "c-at-bound", lastModifiedTime = atBoundIso),
                sampleConversation(id = "c-over-bound", lastModifiedTime = overBoundIso),
            ),
            nowMs = nowMs,
        )

        assertEquals(2, chunks.size)
        assertEquals(listOf("c-normal", "c-at-bound"), chunks[0].cascadeIds)
        assertEquals(ConversationBatchReadPolicy.formatIsoUtc(nowMs + 60_000L), chunks[0].viewDateIso)
        assertEquals(listOf("c-over-bound"), chunks[1].cascadeIds)
        assertEquals(ConversationBatchReadPolicy.formatIsoUtc(nowMs + 60_001L), chunks[1].viewDateIso)
    }

    @Test
    fun makeBatchPlan_defaultChunkSizeSplitsAt100() {
        val nowMs = 1_800_000_000_000L
        val items = (1..205).map { idx ->
            sampleConversation(id = "conv-$idx", lastModifiedTime = null)
        }

        val chunks = ConversationBatchReadPolicy.makeBatchPlan(items = items, nowMs = nowMs)

        assertEquals(3, chunks.size)
        assertEquals(100, chunks[0].cascadeIds.size)
        assertEquals(100, chunks[1].cascadeIds.size)
        assertEquals(5, chunks[2].cascadeIds.size)
        assertEquals("conv-1", chunks[0].cascadeIds.first())
        assertEquals("conv-205", chunks[2].cascadeIds.last())
    }

    @Test
    fun makeBatchPlan_emptyOrAllFilteredReturnsEmptyList() {
        val nowMs = 1_800_000_000_000L
        assertTrue(ConversationBatchReadPolicy.makeBatchPlan(emptyList(), nowMs = nowMs).isEmpty())
        assertTrue(
            ConversationBatchReadPolicy.makeBatchPlan(
                items = listOf(
                    sampleConversation(id = "a", status = ConversationStatus.ACTION),
                    sampleConversation(id = "b", isUnread = false),
                    sampleConversation(id = "c", lastModifiedTime = null),
                ),
                nowMs = nowMs,
                deletedIds = setOf("c"),
            ).isEmpty()
        )
    }
}
