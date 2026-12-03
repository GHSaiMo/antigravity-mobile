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
        // L1 -> L2 (界面显示) -> L3 (工作台模式)
        val l1 = SettingsNavStack()
        val l2 = l1.push(SettingsSubpage.COMPACT)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.COMPACT), l2.entries)
        assertEquals(SettingsSubpage.MAIN, l2.parent)
        assertTrue(l2.canPop)

        val l3 = l2.push(SettingsSubpage.WORKBENCH_MODE)
        assertEquals(
            listOf(SettingsSubpage.MAIN, SettingsSubpage.COMPACT, SettingsSubpage.WORKBENCH_MODE),
            l3.entries
        )
        assertEquals(SettingsSubpage.WORKBENCH_MODE, l3.current)
        assertEquals(SettingsSubpage.COMPACT, l3.parent)
        assertEquals(3, l3.depth)
        assertEquals(SettingsSubpage.COMPACT.title, l3.backLabelFor(2))
        assertEquals(SettingsSubpage.MAIN.title, l3.backLabelFor(1))

        // First back press: pops L3 -> L2 (MUST NOT dismiss sheet or jump to MAIN)
        val popL3 = l3.pop()
        assertFalse(popL3.shouldDismissSheet)
        assertEquals(SettingsSubpage.WORKBENCH_MODE, popL3.poppedPage)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.COMPACT), popL3.nextStack.entries)

        // Second back press: pops L2 -> L1 (MUST NOT dismiss sheet)
        val popL2 = popL3.nextStack.pop()
        assertFalse(popL2.shouldDismissSheet)
        assertEquals(SettingsSubpage.COMPACT, popL2.poppedPage)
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

        val soundsStack = SettingsNavStack().push(SettingsSubpage.NOTIFICATION_SOUNDS)
        assertEquals(SettingsSubpage.MAIN.title, soundsStack.backLabelFor(1))
        val backToMain = soundsStack.pop()
        assertFalse(backToMain.shouldDismissSheet)
        assertEquals(SettingsSubpage.MAIN, backToMain.nextStack.current)
    }

    @Test
    fun duplicatePushIsNoOpAndPushingAncestorUnwindsWithoutDuplicates() {
        val l2 = SettingsNavStack().push(SettingsSubpage.COMPACT)
        assertEquals(l2, l2.push(SettingsSubpage.COMPACT))

        val l3 = l2.push(SettingsSubpage.WORKBENCH_MODE)
        assertEquals(l3, l3.push(SettingsSubpage.WORKBENCH_MODE))

        // Pushing an ancestor unwinds back to that ancestor instead of creating duplicate keys
        val unwoundToL2 = l3.push(SettingsSubpage.COMPACT)
        assertEquals(listOf(SettingsSubpage.MAIN, SettingsSubpage.COMPACT), unwoundToL2.entries)

        val unwoundToMain = l3.push(SettingsSubpage.MAIN)
        assertEquals(listOf(SettingsSubpage.MAIN), unwoundToMain.entries)
    }
}
