package com.antigravity.mobile.ui.components

import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.service.FileIconResolver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownPlanAndWindowsPathTest {

    @Test
    fun splitCodeSpansDoesNotDuplicateOnUnclosedBackticks() {
        val unclosed = "alpha ` beta `` gamma ``` delta ```` end"
        val segments = splitCodeSpans(unclosed)
        assertEquals(unclosed, segments.joinToString("") { it.first })
        assertTrue(segments.none { it.second })

        val mixed = "prefix ``` unclosed `code` and `` still open"
        val mixedSegments = splitCodeSpans(mixed)
        assertEquals(mixed, mixedSegments.joinToString("") { it.first })
        assertEquals(listOf("`code`"), mixedSegments.filter { it.second }.map { it.first })

        // Stress test: many unclosed backtick runs must stay linear and exact
        val stress = (1..200).joinToString(" ") { "`".repeat((it % 5) + 1) + "word$it" }
        val stressSegments = splitCodeSpans(stress)
        assertEquals(stress, stressSegments.joinToString("") { it.first })
    }

    @Test
    fun windowsBackslashPathsResolveNamesAndIconsCleanly() {
        val block = """
            Check this file
            ${AttachmentRules.BLOCK_HEADER}
            - C:\Users\Alice\Docs\0123456789abcdef-report.pdf (pdf, 1.2 MB)
        """.trimIndent()
        val (body, parsed) = AttachmentRules.parseBlock(block)
        assertEquals("Check this file", body)
        assertEquals(1, parsed.size)
        assertEquals("report.pdf", parsed[0].name)

        assertNotNull(FileIconResolver.resolveIcon("""C:\Projects\app\Main.kt"""))
        assertTrue(FileIconResolver.isScriptFile("""C:\Projects\app\deploy.sh"""))
        assertEquals("Dockerfile", FileIconResolver.resolve("""C:\repo\Dockerfile""").displayName)
        assertTrue(FileIconResolver.isWeChatChatArchive("""C:\Users\me\0123456789abcdef-聊天记录_20261118_003107.zip"""))
    }
}
