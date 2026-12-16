package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.components.WorkflowStyleCatalog
import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Test

class WorkflowTemplateAppendTest {

    @Test
    fun `empty or blank input fills template directly without leading newline`() {
        val tpl = "/workflow 对 [模块] 进行审计"
        assertEquals(tpl to 0, WorkflowTemplateDefaults.appendToInput("", tpl))
        assertEquals(tpl to 0, WorkflowTemplateDefaults.appendToInput("   ", tpl))
        assertEquals(tpl to 0, WorkflowTemplateDefaults.appendToInput(" \n\t \n ", tpl))
    }

    @Test
    fun `existing text appends newline before workflow template`() {
        val tpl = "/workflow 对 [模块] 进行审计"
        val (merged, offset) = WorkflowTemplateDefaults.appendToInput("请先看这个报错", tpl)
        assertEquals("请先看这个报错\n$tpl", merged)
        assertEquals("请先看这个报错\n".length, offset)
        assertEquals(tpl, merged.substring(offset))
    }

    @Test
    fun `trailing horizontal whitespace before newline is trimmed cleanly`() {
        val tpl = "/custom-cmd"
        val (merged, offset) = WorkflowTemplateDefaults.appendToInput("帮我看下这段逻辑   \t ", tpl)
        assertEquals("帮我看下这段逻辑\n/custom-cmd", merged)
        assertEquals("帮我看下这段逻辑\n".length, offset)
    }

    @Test
    fun `existing text already ending with newline does not duplicate newline`() {
        val tpl = "/custom-cmd"
        val (merged, offset) = WorkflowTemplateDefaults.appendToInput("第一行\n", tpl)
        assertEquals("第一行\n/custom-cmd", merged)
        assertEquals("第一行\n".length, offset)

        val (mergedWithSpaces, offsetSpaces) = WorkflowTemplateDefaults.appendToInput("第一行\n   ", tpl)
        assertEquals("第一行\n/custom-cmd", mergedWithSpaces)
        assertEquals("第一行\n".length, offsetSpaces)

        val (mergedCrlf, offsetCrlf) = WorkflowTemplateDefaults.appendToInput("第一行\r\n", tpl)
        assertEquals("第一行\r\n/custom-cmd", mergedCrlf)
        assertEquals("第一行\r\n".length, offsetCrlf)
    }

    @Test
    fun `intentional blank line at end is preserved`() {
        val tpl = "/custom-cmd"
        val (merged, offset) = WorkflowTemplateDefaults.appendToInput("第一行\n\n", tpl)
        assertEquals("第一行\n\n/custom-cmd", merged)
        assertEquals("第一行\n\n".length, offset)
    }

    @Test
    fun `empty template leaves existing text unchanged`() {
        val (merged, offset) = WorkflowTemplateDefaults.appendToInput("已有文字", "")
        assertEquals("已有文字", merged)
        assertEquals(4, offset)
    }

    @Test
    fun `chaining multiple workflow templates separates each with newline`() {
        val (first, _) = WorkflowTemplateDefaults.appendToInput("背景信息", "/cmd1")
        val (second, offset2) = WorkflowTemplateDefaults.appendToInput(first, "/cmd2 [参数]")
        assertEquals("背景信息\n/cmd1\n/cmd2 [参数]", second)
        assertEquals("/cmd2 [参数]", second.substring(offset2))
    }

    @Test
    fun `builtin workflow templates localize dynamically from canonical Chinese payload`() {
        val hanRegex = Regex("[\\u4E00-\\u9FFF]")
        try {
            L10n.setLanguagePreference("ru")
            for (tpl in WorkflowTemplateDefaults.canonicalAll) {
                val title = tpl.localizedTitle()
                val subtitle = tpl.localizedSubtitle()
                val prompt = tpl.localizedTemplatePrompt()
                assertNotEquals("Russian title should not stay Chinese for ${tpl.id}", tpl.title, title)
                assertNotEquals("Russian subtitle should not stay Chinese for ${tpl.id}", tpl.subtitle, subtitle)
                assertNotEquals("Russian prompt should not stay Chinese for ${tpl.id}", tpl.templatePrompt, prompt)
                assertFalse("Russian title leaks Han: $title", hanRegex.containsMatchIn(title))
                assertFalse("Russian subtitle leaks Han: $subtitle", hanRegex.containsMatchIn(subtitle))
                assertFalse("Russian prompt leaks Han: $prompt", hanRegex.containsMatchIn(prompt))

                val roundTripped = WorkflowTemplateDefaults.canonicalizeForPersistence(
                    tpl.copy(title = title, subtitle = subtitle, templatePrompt = prompt)
                )
                assertEquals(tpl.title, roundTripped.title)
                assertEquals(tpl.subtitle, roundTripped.subtitle)
                assertEquals(tpl.templatePrompt, roundTripped.templatePrompt)
            }

            // Custom user-edited title must stay untouched while untouched subtitle still localizes
            val edited = WorkflowTemplateDefaults.canonicalAll.first().copy(title = "My Custom Review")
            assertEquals("My Custom Review", edited.localizedTitle())
            assertFalse(hanRegex.containsMatchIn(edited.localizedSubtitle()))

            // Dynamic getters (ProjectItem.PURE_CHAT & WorkflowStyleCatalog) must reflect runtime language switch
            val ruPureChatPath = ProjectItem.PURE_CHAT.path
            assertFalse("PURE_CHAT path should localize in ru: $ruPureChatPath", hanRegex.containsMatchIn(ruPureChatPath))
            assertFalse("WorkflowStyleCatalog icons should localize in ru", hanRegex.containsMatchIn(WorkflowStyleCatalog.icons.first().label))
            assertFalse("WorkflowStyleCatalog colors should localize in ru", hanRegex.containsMatchIn(WorkflowStyleCatalog.colors.first().label))

            L10n.setLanguagePreference("en")
            val enPureChatPath = ProjectItem.PURE_CHAT.path
            assertFalse("PURE_CHAT path should localize in en: $enPureChatPath", hanRegex.containsMatchIn(enPureChatPath))
            assertNotEquals("PURE_CHAT path should update dynamically on language switch", ruPureChatPath, enPureChatPath)
            assertEquals("Workflow", WorkflowStyleCatalog.icons.first().label)
        } finally {
            L10n.setLanguagePreference("system")
        }
    }
}
