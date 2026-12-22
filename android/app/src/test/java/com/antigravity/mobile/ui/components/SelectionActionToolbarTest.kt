package com.antigravity.mobile.ui.components

import androidx.compose.ui.platform.ClipboardManager
import androidx.compose.ui.text.AnnotatedString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SelectionActionToolbarTest {

    private class FakeClipboardManager(initial: String? = null) : ClipboardManager {
        var current: AnnotatedString? = initial?.let { AnnotatedString(it) }
        var writeCount: Int = 0

        override fun setText(annotatedString: AnnotatedString) {
            writeCount++
            current = annotatedString
        }

        override fun getText(): AnnotatedString? = current
    }

    @Test
    fun clipboardInterceptor_capturesWithoutTouchingSystemClipboard() {
        val delegate = FakeClipboardManager("pre-existing clipboard content")
        val interceptor = SelectionClipboardInterceptor(delegate)

        val captured = interceptor.captureSelection {
            interceptor.setText(AnnotatedString("selected snippet"))
        }

        assertEquals("selected snippet", captured?.text)
        assertEquals("pre-existing clipboard content", delegate.current?.text)
        assertEquals(0, delegate.writeCount)

        // Subsequent normal clipboard writes pass through transparently.
        interceptor.setText(AnnotatedString("explicit copy"))
        assertEquals("explicit copy", delegate.current?.text)
        assertEquals(1, delegate.writeCount)
    }

    @Test
    fun clipboardInterceptor_resetsOnExceptionAndEmptyTrigger() {
        val delegate = FakeClipboardManager("keep me")
        val interceptor = SelectionClipboardInterceptor(delegate)

        val empty = interceptor.captureSelection { /* nothing selected */ }
        assertNull(empty)

        try {
            interceptor.captureSelection { throw IllegalStateException("boom") }
        } catch (_: IllegalStateException) {
            // expected
        }

        // Interceptor must not stay armed after exception.
        interceptor.setText(AnnotatedString("after error"))
        assertEquals("after error", delegate.current?.text)
        assertEquals(1, delegate.writeCount)
    }

    @Test
    fun resolveSelectionMenuVisibility_gatesQuoteAndSideQuestionOnCopySelection() {
        val withSelection = resolveSelectionMenuVisibility(
            hasCopyAction = true,
            hasPasteAction = false,
            hasCutAction = false,
            hasSelectAllAction = true,
            hasQuoteHandler = true,
            hasSideQuestionHandler = true
        )
        assertEquals(
            listOf(
                SelectionMenuActionId.COPY,
                SelectionMenuActionId.QUOTE,
                SelectionMenuActionId.SIDE_QUESTION,
                SelectionMenuActionId.SELECT_ALL
            ),
            withSelection.orderedVisibleActions()
        )
        assertTrue(withSelection.hasAnyItem)

        // Without an active selection (hasCopyAction = false), Quote and Side Question must stay hidden.
        val noSelection = resolveSelectionMenuVisibility(
            hasCopyAction = false,
            hasPasteAction = false,
            hasCutAction = false,
            hasSelectAllAction = true,
            hasQuoteHandler = true,
            hasSideQuestionHandler = true
        )
        assertFalse(noSelection.showQuote)
        assertFalse(noSelection.showSideQuestion)
        assertEquals(listOf(SelectionMenuActionId.SELECT_ALL), noSelection.orderedVisibleActions())

        // Quote-only context (e.g. message without effectiveStepIndex) omits Side Question.
        val quoteOnly = resolveSelectionMenuVisibility(
            hasCopyAction = true,
            hasPasteAction = false,
            hasCutAction = false,
            hasSelectAllAction = false,
            hasQuoteHandler = true,
            hasSideQuestionHandler = false
        )
        assertEquals(
            listOf(SelectionMenuActionId.COPY, SelectionMenuActionId.QUOTE),
            quoteOnly.orderedVisibleActions()
        )
    }

    @Test
    fun formatSelectionActionText_stripsPlaceholdersAndRestoresMarkdownFormatting() {
        val markdown = """
            已改好并验证通过：
            - 已更新 ~/.ssh/config
            - 实测 ssh -T git@github.com 直连秒通
        """.trimIndent()

        // Simulate Compose SelectionContainer merging text + file-icon thin spaces.
        val rawSelected = " \u2009已更新 ~/.ssh/config实测 ssh -T git@github.com 直连秒通\n"

        val quoted = formatSelectionActionText(
            raw = rawSelected,
            rawMarkdown = markdown,
            trimForAction = true
        )
        assertEquals("• 已更新 ~/.ssh/config\n• 实测 ssh -T git@github.com 直连秒通", quoted)

        // Plain-text Free mode (rawMarkdown = null) trims cleanly for actions and preserves interior newlines.
        val plainAction = formatSelectionActionText(
            raw = "  第一行\n第二行  \n",
            rawMarkdown = null,
            trimForAction = true
        )
        assertEquals("第一行\n第二行", plainAction)

        val plainCopy = formatSelectionActionText(
            raw = "  保留前导缩进\n",
            rawMarkdown = null,
            trimForAction = false
        )
        assertEquals("  保留前导缩进", plainCopy)
    }
}
