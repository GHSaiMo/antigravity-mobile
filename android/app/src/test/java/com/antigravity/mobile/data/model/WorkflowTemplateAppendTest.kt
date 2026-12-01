package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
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
}
