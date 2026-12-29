package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LongUserPromptPolicyTest {

    @Test
    fun emptyAndShortPromptsDoNotCollapse() {
        val empty = LongUserPromptPolicy.analyze("   \n\n  ")
        assertFalse(empty.shouldCollapse)
        assertEquals(0, empty.lineCount)
        assertEquals(0, empty.charCount)

        val short = LongUserPromptPolicy.analyze("帮我看一下这个 PR 怎么改更稳妥？")
        assertFalse(short.shouldCollapse)
        assertEquals(1, short.lineCount)
        assertEquals(short.charCount.toString(), short.formattedCharCount)
    }

    @Test
    fun eightShortLinesStayExpandedNineLinesCollapse() {
        val eight = (1..8).joinToString("\n") { "item $it" }
        val meta8 = LongUserPromptPolicy.analyze(eight)
        assertFalse(meta8.shouldCollapse)
        assertEquals(8, meta8.lineCount)

        val nine = (1..9).joinToString("\n") { "step $it" }
        val meta9 = LongUserPromptPolicy.analyze(nine)
        assertTrue(meta9.shouldCollapse)
        assertEquals(9, meta9.lineCount)
    }

    @Test
    fun wrappedSingleParagraphCollapsesEvenWithoutNewlines() {
        val cjk = "这是一段很长的中文需求描述文本".repeat(11)
        val meta = LongUserPromptPolicy.analyze(cjk)
        assertTrue(meta.shouldCollapse)
        assertEquals(1, meta.lineCount)
        assertTrue(meta.estimatedVisualLines >= 9)
    }

    @Test
    fun longPromptFormatsCompactCountAndStripsStickyTitle() {
        val prompt = buildString {
            append("# 🔍 **GitHub PR** `自动只读审阅指令`\n\n")
            repeat(30) {
                append("fix(ios): prevent mid-batch KaTeX WebView resize clipping.\n")
            }
        }
        val meta = LongUserPromptPolicy.analyze(prompt)
        assertTrue(meta.shouldCollapse)
        assertEquals(32, meta.lineCount)
        assertEquals("1.8k", meta.formattedCharCount)
        assertEquals("🔍 GitHub PR 自动只读审阅指令", meta.stickyTitle)
    }

    @Test
    fun crlfNewlinesAreNormalized() {
        val text = (1..10).joinToString("\r\n") { "line $it" }
        val meta = LongUserPromptPolicy.analyze(text)
        assertTrue(meta.shouldCollapse)
        assertEquals(10, meta.lineCount)
    }

    @Test
    fun collapsedPreviewBoundsLinesAndChars() {
        val shortText = "line 1\nline 2\nline 3"
        assertEquals(shortText, LongUserPromptPolicy.collapsedPreviewText(shortText))

        val manyLines = (1..200).joinToString("\n") { "Line $it: review instruction" }
        val linePreview = LongUserPromptPolicy.collapsedPreviewText(manyLines)
        val lines = linePreview.split("\n")
        assertEquals(LongUserPromptPolicy.MAX_PREVIEW_LINES, lines.size)
        assertEquals("Line 1: review instruction", lines.first())
        assertEquals("Line 10: review instruction", lines.last())

        val giantParagraph = "word1234 ".repeat(500)
        val charPreview = LongUserPromptPolicy.collapsedPreviewText(giantParagraph)
        assertTrue(charPreview.length >= LongUserPromptPolicy.MAX_PREVIEW_CHARS)
        assertTrue(charPreview.length <= LongUserPromptPolicy.MAX_PREVIEW_CHARS + 32)
        assertTrue(charPreview.length < giantParagraph.length)
    }
}
