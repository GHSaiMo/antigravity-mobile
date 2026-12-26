package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsNavStackTest {

    @Test
    fun initialStackStartsAtMainAndPoppingRootDismissesSheet() {
        val stack = SettingsNavStack()
        assertEquals(listOf(SettingsSubpage.MAIN), stack.entries)
        assertEquals(SettingsSubpage.MAIN, stack.current)
        assertNull(stack.parent)
        assertTrue(stack.isAtRoot)
        assertFalse(stack.canPop)

        val popRoot = stack.pop()
        assertTrue(popRoot.shouldDismissSheet)
        assertNull(popRoot.poppedPage)
        assertEquals(listOf(SettingsSubpage.MAIN), popRoot.nextStack.entries)
    }

    @Test
    fun pushAndPopStepByStepThroughL3ToL2ToL1ToDismiss() {
        // L1 -> L2 (智能辅助) -> L3 (推理通道)
        val l1 = SettingsNavStack()
        val l2 = l1.push(SettingsSubpage.AI_ASSIST)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.AI_ASSIST), l2.entries)
        assertEquals(SettingsSubpage.MAIN, l2.parent)
        assertTrue(l2.canPop)

        val l3 = l2.push(SettingsSubpage.AI_ASSIST_ENGINE)
        assertEquals(
            listOf(SettingsSubpage.MAIN, SettingsSubpage.AI_ASSIST, SettingsSubpage.AI_ASSIST_ENGINE),
            l3.entries
        )
        assertEquals(SettingsSubpage.AI_ASSIST_ENGINE, l3.current)
        assertEquals(SettingsSubpage.AI_ASSIST, l3.parent)
        assertEquals(3, l3.depth)
        assertEquals(SettingsSubpage.AI_ASSIST.title, l3.backLabelFor(2))
        assertEquals(SettingsSubpage.MAIN.title, l3.backLabelFor(1))

        // First back press: pops L3 -> L2 (MUST NOT dismiss sheet or jump to MAIN)
        val popL3 = l3.pop()
        assertFalse(popL3.shouldDismissSheet)
        assertEquals(SettingsSubpage.AI_ASSIST_ENGINE, popL3.poppedPage)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.AI_ASSIST), popL3.nextStack.entries)

        // Second back press: pops L2 -> L1 (MUST NOT dismiss sheet)
        val popL2 = popL3.nextStack.pop()
        assertFalse(popL2.shouldDismissSheet)
        assertEquals(SettingsSubpage.AI_ASSIST, popL2.poppedPage)
        assertEquals(listOf(SettingsSubpage.MAIN), popL2.nextStack.entries)
        assertTrue(popL2.nextStack.isAtRoot)

        // Third back press on L1: signals sheet dismissal
        val popL1 = popL2.nextStack.pop()
        assertTrue(popL1.shouldDismissSheet)
        assertNull(popL1.poppedPage)
        assertEquals(listOf(SettingsSubpage.MAIN), popL1.nextStack.entries)
    }

    @Test
    fun aiAssistL3ChildrenPopToAiAssistAndNotificationSoundsPopsToMain() {
        val aiEngineStack = SettingsNavStack()
            .push(SettingsSubpage.AI_ASSIST)
            .push(SettingsSubpage.AI_ASSIST_ENGINE)
        assertEquals(SettingsSubpage.AI_ASSIST.title, aiEngineStack.backLabelFor(2))

        val backToAi = aiEngineStack.pop()
        assertFalse(backToAi.shouldDismissSheet)
        assertEquals(SettingsSubpage.AI_ASSIST, backToAi.nextStack.current)

        // Smart Translation L2 -> Translation Engine L3 -> quick-jump to Primary AI Assist Engine L4 -> pop step-by-step
        val translateJumpStack = SettingsNavStack()
            .push(SettingsSubpage.SMART_TRANSLATION)
            .push(SettingsSubpage.SMART_TRANSLATION_ENGINE)
            .push(SettingsSubpage.AI_ASSIST_ENGINE)
        assertEquals(4, translateJumpStack.depth)
        assertEquals(SettingsSubpage.SMART_TRANSLATION.title, translateJumpStack.backLabelFor(2))
        assertEquals(SettingsSubpage.SMART_TRANSLATION_ENGINE.title, translateJumpStack.backLabelFor(3))
        val backToTrEngine = translateJumpStack.pop()
        assertEquals(SettingsSubpage.SMART_TRANSLATION_ENGINE, backToTrEngine.nextStack.current)
        val backToSmartTr = backToTrEngine.nextStack.pop()
        assertEquals(SettingsSubpage.SMART_TRANSLATION, backToSmartTr.nextStack.current)

        val soundsStack = SettingsNavStack().push(SettingsSubpage.NOTIFICATION_SOUNDS)
        assertEquals(SettingsSubpage.MAIN.title, soundsStack.backLabelFor(1))
        val backToMain = soundsStack.pop()
        assertFalse(backToMain.shouldDismissSheet)
        assertEquals(SettingsSubpage.MAIN, backToMain.nextStack.current)
    }

    @Test
    fun duplicatePushIsNoOpAndPushingAncestorUnwindsWithoutDuplicates() {
        val homeStack = SettingsNavStack().push(SettingsSubpage.HOME_LIST)
        assertEquals(homeStack, homeStack.push(SettingsSubpage.HOME_LIST))
        assertEquals(SettingsSubpage.MAIN.title, homeStack.backLabelFor(1))

        val chatStack = SettingsNavStack().push(SettingsSubpage.CHAT_INTERFACE)
        assertEquals(chatStack, chatStack.push(SettingsSubpage.CHAT_INTERFACE))

        val inputStack = SettingsNavStack().push(SettingsSubpage.INPUT_INTERACTION)
        assertEquals(inputStack, inputStack.push(SettingsSubpage.INPUT_INTERACTION))

        val l2 = SettingsNavStack().push(SettingsSubpage.AI_ASSIST)
        val l3 = l2.push(SettingsSubpage.AI_ASSIST_ENGINE)
        assertEquals(l3, l3.push(SettingsSubpage.AI_ASSIST_ENGINE))

        // Pushing an ancestor unwinds back to that ancestor instead of creating duplicate keys
        val unwoundToL2 = l3.push(SettingsSubpage.AI_ASSIST)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.AI_ASSIST), unwoundToL2.entries)

        val unwoundToMain = l3.push(SettingsSubpage.MAIN)
        assertEquals(listOf(SettingsSubpage.MAIN), unwoundToMain.entries)
    }

    @Test
    fun desktopApprovalStrategyL3PopsToNotificationAlertsAndDecodesGatewayCapabilities() {
        val stack = SettingsNavStack()
            .push(SettingsSubpage.NOTIFICATION_ALERTS)
            .push(SettingsSubpage.DESKTOP_APPROVAL_STRATEGY)
        assertEquals(SettingsSubpage.NOTIFICATION_ALERTS.title, stack.backLabelFor(2))
        val popped = stack.pop()
        assertFalse(popped.shouldDismissSheet)
        assertEquals(SettingsSubpage.NOTIFICATION_ALERTS, popped.nextStack.current)

        // Legacy gateway without desktop_active_mute
        val legacy = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_completion":true,"quota_low":true}"""
        )
        assertFalse(legacy.supportsDesktopActiveMute)
        assertFalse(legacy.supportsDesktopApprovalDelay)

        // Gateway with desktop_active_mute but before delayed fallback push
        val mid = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"desktop_active_mute":true,"desktop_idle_seconds":120,"desktop_active_mute_approvals":true,"desktop_presence_supported":true}"""
        )
        assertTrue(mid.supportsDesktopActiveMute)
        assertFalse(mid.supportsDesktopApprovalDelay)
        assertTrue(mid.isDesktopPresenceSupported)

        // Full new gateway with explicit delay=0 (always mute)
        val full = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"desktop_active_mute":true,"desktop_idle_seconds":60,"desktop_active_mute_approvals":true,"desktop_approval_delay_seconds":0,"desktop_presence_supported":true,"desktop_foreground_supported":true}"""
        )
        assertTrue(full.supportsDesktopActiveMute)
        assertTrue(full.supportsDesktopApprovalDelay)
        assertEquals(0, full.desktopApprovalDelaySeconds)
        assertTrue(full.isDesktopForegroundSupported)
        assertEquals(5, full.visibleTotalCount)
    }

    @Test
    fun externalPushChannelsL3AndEditorL4PopStepByStepAndDecodeExternalMuteCapability() {
        val stack = SettingsNavStack()
            .push(SettingsSubpage.NOTIFICATION_ALERTS)
            .push(SettingsSubpage.EXTERNAL_PUSH_CHANNELS)
            .push(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR)

        assertEquals(4, stack.depth)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR, stack.current)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNELS, stack.parent)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNELS.title, stack.backLabelFor(3))
        assertEquals(SettingsSubpage.NOTIFICATION_ALERTS.title, stack.backLabelFor(2))
        assertEquals(SettingsSubpage.MAIN.title, stack.backLabelFor(1))

        val popL4 = stack.pop()
        assertFalse(popL4.shouldDismissSheet)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR, popL4.poppedPage)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNELS, popL4.nextStack.current)

        val popL3 = popL4.nextStack.pop()
        assertFalse(popL3.shouldDismissSheet)
        assertEquals(SettingsSubpage.EXTERNAL_PUSH_CHANNELS, popL3.poppedPage)
        assertEquals(SettingsSubpage.NOTIFICATION_ALERTS, popL3.nextStack.current)

        val popL2 = popL3.nextStack.pop()
        assertFalse(popL2.shouldDismissSheet)
        assertEquals(SettingsSubpage.NOTIFICATION_ALERTS, popL2.poppedPage)
        assertEquals(SettingsSubpage.MAIN, popL2.nextStack.current)

        val popL1 = popL2.nextStack.pop()
        assertTrue(popL1.shouldDismissSheet)

        // Legacy gateway without mute_app_push_when_external_active
        val legacy = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_completion":true,"desktop_active_mute":false}"""
        )
        assertFalse(legacy.supportsMuteAppPushWhenExternalActive)
        assertFalse(legacy.muteAppPushWhenExternalActive)

        // New gateway with explicit default OFF
        val supportedOff = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_completion":true,"mute_app_push_when_external_active":false}"""
        )
        assertTrue(supportedOff.supportsMuteAppPushWhenExternalActive)
        assertFalse(supportedOff.muteAppPushWhenExternalActive)

        // New gateway with opt-in ON + optimistic withUpdated parity
        val supportedOn = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_completion":true,"mute_app_push_when_external_active":true}"""
        )
        assertTrue(supportedOn.supportsMuteAppPushWhenExternalActive)
        assertTrue(supportedOn.muteAppPushWhenExternalActive)
        assertEquals(5, supportedOn.visibleTotalCount)

        val toggled = supportedOff.withUpdated("mute_app_push_when_external_active", true)
        assertTrue(toggled.muteAppPushWhenExternalActive)
        assertEquals(supportedOff.enabledCount, toggled.enabledCount)
    }

    @Test
    fun liveActivitiesSubpagePushesFromMainAndPopsBackToMain() {
        val stack = SettingsNavStack().push(SettingsSubpage.LIVE_ACTIVITIES)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.LIVE_ACTIVITIES), stack.entries)
        assertEquals(SettingsSubpage.LIVE_ACTIVITIES, stack.current)
        assertEquals(SettingsSubpage.MAIN, stack.parent)
        assertEquals(SettingsSubpage.MAIN.title, stack.backLabelFor(1))
        assertEquals(stack, stack.push(SettingsSubpage.LIVE_ACTIVITIES))

        val popBack = stack.pop()
        assertFalse(popBack.shouldDismissSheet)
        assertEquals(SettingsSubpage.LIVE_ACTIVITIES, popBack.poppedPage)
        assertEquals(SettingsSubpage.MAIN, popBack.nextStack.current)
    }

    @Test
    fun granularTaskAlertPreferencesDecodeLegacyAndNewGatewayPayloads() {
        val legacy = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_completion":false,"task_stall":true,"quota_low":true,"quota_bonus_reset":true,"quota_anomaly":true}"""
        )
        assertFalse(legacy.supportsTaskApproval)
        assertFalse(legacy.supportsTaskError)
        assertTrue(legacy.taskApproval)
        assertFalse(legacy.taskCompletion)
        assertFalse(legacy.taskError)
        assertEquals(5, legacy.visibleTotalCount)
        assertEquals(4, legacy.enabledCount)

        val split = com.antigravity.mobile.data.service.ApiClient.AlertPreferencesPayload.decodeFromJson(
            """{"task_approval":true,"task_completion":false,"task_error":true,"task_stall":true,"quota_low":true,"quota_bonus_reset":true,"quota_anomaly":true}"""
        )
        assertTrue(split.supportsTaskApproval)
        assertTrue(split.supportsTaskError)
        assertTrue(split.taskApproval)
        assertFalse(split.taskCompletion)
        assertTrue(split.taskError)
        assertEquals(7, split.visibleTotalCount)
        assertEquals(6, split.enabledCount)

        val mutedApproval = split.withUpdated("task_approval", false).withUpdated("task_error", false)
        assertFalse(mutedApproval.taskApproval)
        assertFalse(mutedApproval.taskError)
        assertEquals(4, mutedApproval.enabledCount)
    }

    @Test
    fun formatAutoCompactSummaryMatchesModesAndThresholds() {
        val off = com.antigravity.mobile.data.service.AIAssistPrefsPayload(autoCompactMode = "off")
        assertEquals("已关闭", formatAutoCompactSummary(off))

        val notifyWithTokens = com.antigravity.mobile.data.service.AIAssistPrefsPayload(
            autoCompactMode = "notify",
            autoCompactThresholdPercent = 75,
            autoCompactThresholdTokens = 200000L
        )
        assertEquals("仅推送提醒 · 75% / 200K", formatAutoCompactSummary(notifyWithTokens))

        val autoPctOnly = com.antigravity.mobile.data.service.AIAssistPrefsPayload(
            autoCompactMode = "auto",
            autoCompactThresholdPercent = 85,
            autoCompactThresholdTokens = 0L
        )
        assertEquals("自动压缩 · 85%", formatAutoCompactSummary(autoPctOnly))
    }
}
