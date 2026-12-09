package com.antigravity.mobile.ui.util

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownExportUtilsTest {
    @Test
    fun stripsPathAndReservedCharacters() {
        val name = MarkdownExportUtils.safeFileName("../../etc/pass:wd*?\"<>|")
        assertFalse(name.contains('/'))
        assertFalse(name.contains(':'))
        assertFalse(name.startsWith("."))
    }

    @Test
    fun keepsChineseTitles() {
        assertEquals("独立站点数据分析", MarkdownExportUtils.safeFileName("独立站点数据分析"))
    }

    @Test
    fun emptyOrDotTitlesFallBack() {
        assertEquals("conversation", MarkdownExportUtils.safeFileName(""))
        assertEquals("conversation", MarkdownExportUtils.safeFileName("   "))
        assertEquals("conversation", MarkdownExportUtils.safeFileName("..."))
    }

    @Test
    fun longTitlesAreTruncated() {
        assertTrue(MarkdownExportUtils.safeFileName("a".repeat(500)).length <= 60)
    }

    @Test
    fun prepareMessageMarkdownPreservesFormattingAndTrimsOuterWhitespace() {
        val raw = "\n\n## Core Findings\n\n```kotlin\nval x = 1\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n"
        assertEquals(
            "## Core Findings\n\n```kotlin\nval x = 1\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n",
            MarkdownExportUtils.prepareMessageMarkdown(raw)
        )
        assertEquals("", MarkdownExportUtils.prepareMessageMarkdown("   \n\t  "))
    }

    @Test
    fun preferredTitleUsesSessionTitleOrFirstMarkdownHeading() {
        assertEquals(
            "独立站点数据分析",
            MarkdownExportUtils.preferredTitle("独立站点数据分析", "# Ignored Heading\nbody")
        )
        assertEquals(
            "一、核心结论",
            MarkdownExportUtils.preferredTitle("新对话", "\n---\n```bash\necho hi\n```\n### **一、核心结论**\n正文")
        )
        assertEquals(
            "Summary Report",
            MarkdownExportUtils.preferredTitle("", "## `Summary Report`\nDetails")
        )
        assertEquals(
            "conversation",
            MarkdownExportUtils.safeFileName(MarkdownExportUtils.preferredTitle("New Chat", "---\n***"))
        )
    }
}
