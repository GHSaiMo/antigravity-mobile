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
}
