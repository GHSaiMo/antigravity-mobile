package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.StepPlanItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ChatMessageOrderSanitizerTest {

    private fun msg(
        id: String,
        type: String = "agent",
        stepIndex: Int? = null,
        stepPlanAnchor: Int? = null
    ): GatewayMessageItem = GatewayMessageItem(
        id = id,
        type = type,
        text = id,
        stepIndex = stepIndex,
        stepPlan = stepPlanAnchor?.let { StepPlanItem(anchorStepIndex = it) }
    )

    @Test
    fun stepPlanWithEarlyAnchor_neverTriggersRotation() {
        val list = listOf(
            msg(id = "tools-28", type = "tools"),
            msg(id = "step-287", type = "agent", stepIndex = 287),
            msg(id = "tools-30", type = "tools"),
            msg(id = "step-291", type = "agent", stepIndex = 291),
            msg(id = "step-299", type = "agent", stepIndex = 299),
            msg(id = "step-plan-262", type = "step_plan", stepIndex = 262, stepPlanAnchor = 262),
            msg(id = "tools-37", type = "tools"),
            msg(id = "step-305", type = "agent", stepIndex = 305),
            msg(id = "step-306", type = "user", stepIndex = 306),
            msg(id = "tools-41", type = "tools"),
            msg(id = "step-309", type = "agent", stepIndex = 309)
        )

        val sanitized = sanitizeChronologicalMessageOrder(list)
        assertEquals(list.map { it.id }, sanitized.map { it.id })
    }

    @Test
    fun singleRogueMidListStepDrop_neverRotatesWholeConversation() {
        val drop = findMessageInversionRotationIndex(
            listOf(null, 287, null, 291, 299, 262, null, 305, 306, null, 309)
        )
        assertNull(drop)
    }

    @Test
    fun genuineWholeSegmentCyclicInversion_rotatesBackToChronologicalOrder() {
        val inverted = listOf(
            msg(id = "step-20", type = "user", stepIndex = 20),
            msg(id = "tools-5", type = "tools"),
            msg(id = "step-25", type = "agent", stepIndex = 25),
            msg(id = "step-0", type = "user", stepIndex = 0),
            msg(id = "tools-1", type = "tools"),
            msg(id = "step-10", type = "agent", stepIndex = 10)
        )

        val sanitized = sanitizeChronologicalMessageOrder(inverted)
        assertEquals(
            listOf("step-0", "tools-1", "step-10", "step-20", "tools-5", "step-25"),
            sanitized.map { it.id }
        )
    }

    @Test
    fun nonMonotonicTail_refusesBlindSinglePointRotation() {
        val drop = findMessageInversionRotationIndex(listOf(20, 25, 10, 5, 12))
        assertNull(drop)
    }

    @Test
    fun deduplicateMessages_healsOptimisticAndShiftedStepDuplicatesWithSameClientId() {
        val poisoned = listOf(
            GatewayMessageItem(
                id = "step-49",
                type = "agent",
                role = "assistant",
                text = "older reply",
                stepIndex = 49
            ),
            GatewayMessageItem(
                id = "step-50",
                type = "user",
                role = "user",
                text = "Check this chart",
                stepIndex = 50,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "step-51",
                type = "user",
                role = "user",
                text = "Check this chart",
                stepIndex = 51,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "opt_1798439618500",
                type = "user",
                role = "user",
                text = "Check this chart",
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(
                id = "step-52",
                type = "agent",
                role = "assistant",
                text = "done",
                stepIndex = 52
            )
        )

        val healed = deduplicateMessages(poisoned)
        assertEquals(listOf("step-49", "step-51", "step-52"), healed.map { it.id })
    }

    @Test
    fun deduplicateMessages_preservesDistinctContentEntriesWhileReplacingSameId() {
        val items = listOf(
            GatewayMessageItem(
                id = "step-10",
                type = "user",
                role = "user",
                text = "first message",
                stepIndex = 10,
                clientMessageId = "cid-shared"
            ),
            GatewayMessageItem(
                id = "step-12",
                type = "user",
                role = "user",
                text = "different second message",
                stepIndex = 12,
                clientMessageId = "cid-shared"
            ),
            GatewayMessageItem(
                id = "step-12",
                type = "user",
                role = "user",
                text = "different second message updated",
                stepIndex = 12,
                clientMessageId = "cid-shared"
            )
        )

        val deduped = deduplicateMessages(items)
        assertEquals(listOf("step-10", "step-12"), deduped.map { it.id })
        assertEquals("different second message updated", deduped[1].text)
    }

    @Test
    fun mergeServerMessageWindows_replacesShiftedUserStepViaClientIdAndDropsDisjointGaps() {
        // 1. Shifted step-50 -> step-51 sharing clientMessageId must replace cleanly without duplication.
        val cachedBase = listOf(
            GatewayMessageItem(id = "step-48", type = "agent", role = "assistant", text = "prev", stepIndex = 48),
            GatewayMessageItem(
                id = "step-50",
                type = "user",
                role = "user",
                text = "hello",
                stepIndex = 50,
                clientMessageId = "opt_1798439618500"
            )
        )
        val shiftedIncoming = listOf(
            GatewayMessageItem(
                id = "step-51",
                type = "user",
                role = "user",
                text = "hello",
                stepIndex = 51,
                clientMessageId = "opt_1798439618500"
            ),
            GatewayMessageItem(id = "step-52", type = "agent", role = "assistant", text = "world", stepIndex = 52)
        )
        val mergedShifted = mergeServerMessageWindows(cachedBase, shiftedIncoming)
        assertEquals(listOf("step-48", "step-51", "step-52"), mergedShifted.map { it.id })

        // 2. Disjoint newer tail window replaces stale cache instead of gluing a middle gap.
        val newerDisjointTail = listOf(
            GatewayMessageItem(id = "step-80", type = "user", role = "user", text = "later", stepIndex = 80),
            GatewayMessageItem(id = "step-81", type = "agent", role = "assistant", text = "reply", stepIndex = 81)
        )
        val mergedDisjoint = mergeServerMessageWindows(cachedBase, newerDisjointTail)
        assertEquals(listOf("step-80", "step-81"), mergedDisjoint.map { it.id })

        // 3. Strictly older window prepends cleanly.
        val olderWindow = listOf(
            GatewayMessageItem(id = "step-10", type = "user", role = "user", text = "old", stepIndex = 10),
            GatewayMessageItem(id = "step-11", type = "agent", role = "assistant", text = "old reply", stepIndex = 11)
        )
        val mergedOlder = mergeServerMessageWindows(cachedBase, olderWindow)
        assertEquals(listOf("step-10", "step-11", "step-48", "step-50"), mergedOlder.map { it.id })
    }
}
