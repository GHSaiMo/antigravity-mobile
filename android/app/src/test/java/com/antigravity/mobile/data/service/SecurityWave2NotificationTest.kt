package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.ApprovalPreviewDetails
import com.antigravity.mobile.data.model.InteractionQuestion
import com.antigravity.mobile.data.model.InteractionSubmitRequest
import com.antigravity.mobile.data.model.PendingInteraction
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SecurityWave2NotificationTest {

    @Test
    fun buildAuthenticatedAction_requiresLockScreenAuthentication() {
        val approveAction = NotificationActionReceiver.buildAuthenticatedAction("Allow", null)
        val denyAction = NotificationActionReceiver.buildAuthenticatedAction("Deny", null)

        assertTrue(
            "Approve notification action MUST require authentication on lock screen",
            approveAction.isAuthenticationRequired
        )
        assertTrue(
            "Deny notification action MUST require authentication on lock screen",
            denyAction.isAuthenticationRequired
        )
        assertEquals("Allow", approveAction.title)
        assertEquals("Deny", denyAction.title)
    }

    @Test
    fun extractExpectedStepIndex_parsesUrlQueryAndDataFieldsSafely() {
        assertEquals(
            42,
            AntigravityMessagingService.extractExpectedStepIndex(
                data = emptyMap(),
                deeplink = "antigravity://cascade/cas_123?action=review&step=42&gw=gw_1"
            )
        )
        assertEquals(
            0,
            AntigravityMessagingService.extractExpectedStepIndex(
                data = emptyMap(),
                deeplink = "antigravity://cascade/cas_123?action=review&step=0"
            )
        )
        assertEquals(
            9,
            AntigravityMessagingService.extractExpectedStepIndex(
                data = mapOf("stepIndex" to "9"),
                deeplink = "antigravity://cascade/cas_123?action=review&step=42"
            )
        )
        assertEquals(
            15,
            AntigravityMessagingService.extractExpectedStepIndex(
                data = mapOf("expectedStepIndex" to " 15 "),
                deeplink = "antigravity://cascade/cas_123"
            )
        )
        assertNull(
            AntigravityMessagingService.extractExpectedStepIndex(
                data = emptyMap(),
                deeplink = "antigravity://cascade/cas_123?action=review"
            )
        )
        assertNull(
            AntigravityMessagingService.extractExpectedStepIndex(
                data = mapOf("stepIndex" to "-1"),
                deeplink = "antigravity://cascade/cas_123?step=-5"
            )
        )
        assertNull(
            AntigravityMessagingService.extractExpectedStepIndex(
                data = mapOf("step" to "not-a-number"),
                deeplink = "antigravity://cascade/cas_123?step=abc"
            )
        )
    }

    @Test
    fun isExpectedStepMismatch_guardsAgainstToctouWhileStayingBackwardCompatible() {
        // Legacy notifications without step index must continue working.
        assertFalse(NotificationActionReceiver.isExpectedStepMismatch(null, 5))
        assertFalse(NotificationActionReceiver.isExpectedStepMismatch(NotificationActionReceiver.UNSET_STEP_INDEX, 5))

        // Matching step passes.
        assertFalse(NotificationActionReceiver.isExpectedStepMismatch(0, 0))
        assertFalse(NotificationActionReceiver.isExpectedStepMismatch(7, 7))

        // Drifted step MUST be rejected as mismatch.
        assertTrue(NotificationActionReceiver.isExpectedStepMismatch(7, 8))
        assertTrue(NotificationActionReceiver.isExpectedStepMismatch(0, 1))
        assertTrue(NotificationActionReceiver.isExpectedStepMismatch(12, 3))
    }

    @Test
    fun interactionSubmitRequest_toWireJson_omitsExpectedStepIndexWhenNullAndIncludesWhenSet() {
        val withoutExpected = InteractionSubmitRequest(
            cascadeId = "cas_1",
            trajectoryId = "traj_1",
            stepIndex = 5,
            type = "run_command",
            optionId = "1",
            allow = true
        )
        val wireWithout = withoutExpected.toWireJson(JsonConfig.instance)
        val parsedWithout = Json.parseToJsonElement(wireWithout).jsonObject
        assertFalse(
            "expectedStepIndex must be omitted when null for legacy gateway compatibility",
            parsedWithout.containsKey("expectedStepIndex")
        )
        assertEquals(5, parsedWithout["stepIndex"]?.jsonPrimitive?.int)

        val withExpected = withoutExpected.copy(expectedStepIndex = 5)
        val wireWith = withExpected.toWireJson(JsonConfig.instance)
        val parsedWith = Json.parseToJsonElement(wireWith).jsonObject
        assertTrue(
            "expectedStepIndex must be serialized when non-null",
            parsedWith.containsKey("expectedStepIndex")
        )
        assertEquals(5, parsedWith["expectedStepIndex"]?.jsonPrimitive?.int)
    }

    @Test
    fun shouldBlockProceedFallthrough_preventsInteractionToProceedToctou() {
        // Proceed notifications without a bound interaction step continue working.
        assertFalse(NotificationActionReceiver.shouldBlockProceedFallthrough(null))
        assertFalse(NotificationActionReceiver.shouldBlockProceedFallthrough(NotificationActionReceiver.UNSET_STEP_INDEX))

        // Interaction-bound actions (stepIndex >= 0) must NOT fall through to proceedArtifact/dismissProceed.
        assertTrue(NotificationActionReceiver.shouldBlockProceedFallthrough(0))
        assertTrue(NotificationActionReceiver.shouldBlockProceedFallthrough(12))
    }

    @Test
    fun resolveAlertGatewayId_preservesExplicitAndDeeplinkGatewayAcrossReAlerts() {
        assertEquals(
            "gw_explicit",
            LiveActivityNotificationManager.resolveAlertGatewayId(
                explicitGatewayId = " gw_explicit ",
                deeplink = "antigravity://cascade/cas_1?action=review&step=9&gw=gw_other"
            )
        )
        assertEquals(
            "gw_from_link",
            LiveActivityNotificationManager.resolveAlertGatewayId(
                explicitGatewayId = null,
                deeplink = "antigravity://cascade/cas_1?action=review&step=9&gw=gw_from_link"
            )
        )
        assertEquals(
            "gw_encoded/1",
            LiveActivityNotificationManager.resolveAlertGatewayId(
                explicitGatewayId = " ",
                deeplink = "antigravity://cascade/cas_1?action=review&gatewayId=gw_encoded%2F1"
            )
        )
        assertNull(
            LiveActivityNotificationManager.resolveAlertGatewayId(
                explicitGatewayId = null,
                deeplink = "antigravity://cascade/cas_1?action=review&step=9"
            )
        )
        assertTrue(
            "Gateway-scoped alert notification IDs should differ from unscoped IDs",
            AntigravityMessagingService.alertNotificationIdForCascade("cas_1", "gw_b") !=
                AntigravityMessagingService.alertNotificationIdForCascade("cas_1", null)
        )
    }

    @Test
    fun extractCascadeId_validatesAndRejectsPathTraversalAndInjection() {
        assertEquals(
            "cas_123",
            AntigravityMessagingService.extractCascadeId(
                data = mapOf("cascadeId" to " cas_123 "),
                deeplink = "antigravity://cascade/"
            )
        )
        assertEquals(
            "cas-abc_99",
            AntigravityMessagingService.extractCascadeId(
                data = mapOf("cascade_id" to "cas-abc_99"),
                deeplink = "antigravity://cascade/"
            )
        )
        assertEquals(
            "cas_from_link",
            AntigravityMessagingService.extractCascadeId(
                data = emptyMap(),
                deeplink = "antigravity://cascade/cas_from_link?action=review&step=3"
            )
        )

        val maliciousInputs = listOf(
            "../evil",
            "../../shared_prefs",
            "cas_1?action=approve",
            "cas_1#frag",
            "cas_1/sub",
            "cas_1\\sub",
            "cas_1\r\nX-Injected: 1",
            "cas 1",
            "..",
            "."
        )
        for (bad in maliciousInputs) {
            assertNull(
                "Expected rejection for data cascadeId='$bad'",
                AntigravityMessagingService.extractCascadeId(
                    data = mapOf("cascadeId" to bad),
                    deeplink = "antigravity://cascade/"
                )
            )
            assertNull(
                "Expected rejection for data cascade_id='$bad'",
                AntigravityMessagingService.extractCascadeId(
                    data = mapOf("cascade_id" to bad),
                    deeplink = "antigravity://cascade/"
                )
            )
        }
        assertNull(
            AntigravityMessagingService.extractCascadeId(
                data = emptyMap(),
                deeplink = "antigravity://cascade/foo/../bar"
            )
        )
        assertNull(
            AntigravityMessagingService.extractCascadeId(
                data = emptyMap(),
                deeplink = "antigravity://quota/cas_123"
            )
        )
    }

    @Test
    fun inAppReviewGuards_blockQuickActionsForQuestionsAndForms() {
        // Categories / types requiring in-app review must suppress lock-screen Allow/Reject actions
        assertTrue(NotificationActionReceiver.requiresInAppReview("ask_question"))
        assertTrue(NotificationActionReceiver.requiresInAppReview("ASK_QUESTION"))
        assertTrue(NotificationActionReceiver.requiresInAppReview("workflow_approval"))
        assertTrue(NotificationActionReceiver.requiresInAppReview("elicitation"))
        assertTrue(NotificationActionReceiver.requiresInAppReview("unknown_kind", hasQuestions = true))
        assertFalse(NotificationActionReceiver.requiresInAppReview("run_command"))
        assertFalse(NotificationActionReceiver.requiresInAppReview("permission"))
        assertFalse(NotificationActionReceiver.requiresInAppReview("file_permission"))
        assertFalse(NotificationActionReceiver.requiresInAppReview(null))

        // ask_question & elicitation must also block background Reject so mis-taps cannot auto-skip
        assertTrue(NotificationActionReceiver.shouldBlockBackgroundReject("ask_question"))
        assertTrue(NotificationActionReceiver.shouldBlockBackgroundReject("elicitation"))
        assertTrue(NotificationActionReceiver.shouldBlockBackgroundReject("custom", hasQuestions = true))
        assertFalse(NotificationActionReceiver.shouldBlockBackgroundReject("run_command"))
        assertFalse(NotificationActionReceiver.shouldBlockBackgroundReject("workflow_approval"))
        assertFalse(NotificationActionReceiver.shouldBlockBackgroundReject(null))

        // Messaging service review-only classification handles both dedicated category and type fallback
        assertTrue(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action_review", null))
        assertTrue(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action", "ask_question"))
        assertTrue(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action", "workflow_approval"))
        assertTrue(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action", "elicitation"))
        assertFalse(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action", "run_command"))
        assertFalse(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_action_high", "run_command"))
        assertFalse(AntigravityMessagingService.isReviewOnlyNotificationCategory("antigravity_complete", null))

        // PendingInteraction model helpers align with gateway schema (title-first summary, ask_question never high-risk)
        val questionInteraction = PendingInteraction(
            type = "ask_question",
            title = "选择数据库方案",
            approvalPreview = ApprovalPreviewDetails(riskLevel = "high"),
            questions = listOf(InteractionQuestion(question = "选择数据库方案"))
        )
        assertTrue(questionInteraction.requiresInAppReview)
        assertFalse(questionInteraction.isHighRiskApproval)
        assertEquals("选择数据库方案", questionInteraction.notificationSummaryText)

        val highRiskCmd = PendingInteraction(
            type = "run_command",
            title = "",
            target = "rm -rf /tmp/demo",
            approvalPreview = ApprovalPreviewDetails(riskLevel = "high")
        )
        assertFalse(highRiskCmd.requiresInAppReview)
        assertTrue(highRiskCmd.isHighRiskApproval)
        assertEquals("rm -rf /tmp/demo", highRiskCmd.notificationSummaryText)
    }
}
