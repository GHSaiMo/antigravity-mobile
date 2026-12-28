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

    @Test
    fun formatSelectionActionText_restoresInlineLatexAcrossSplitChunksAndRestoresListNewlines() {
        val longFormula = """f(x) = \sum_{i=1}^n \alpha_i x_i + \beta_0"""
        val chunks = com.antigravity.mobile.data.service.MathSymbolProcessor.inlineKaTeXChunks(
            longFormula,
            isDisplay = false
        )
        assertTrue("Long formula should split into >=2 chunks", chunks.size >= 2)
        for (c in chunks) {
            assertFalse("rawSlice must not carry trailing KaTeX {}", c.rawSlice.endsWith(" {}"))
        }

        val markdown = """
            推导步骤：
            - 第一步给出 ${'$'}$longFormula${'$'}
            - 第二步满足 ${'$'}E = mc^2${'$'}
        """.trimIndent()

        // Simulate Compose SelectionManager.getSelectedText() merging two list item Text nodes
        // with StringAnnotations preserved (and no newline inserted between separate Text nodes).
        val captured = androidx.compose.ui.text.buildAnnotatedString {
            append("第一步给出 ")
            chunks.forEachIndexed { idx, chunk ->
                if (idx > 0) append('\u200B')
                val s = length
                append(chunk.fallbackText)
                addStringAnnotation(
                    tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                    annotation = InlineMathCopyMeta(
                        formulaOrdinal = 0,
                        chunkIndex = idx,
                        chunkCount = chunks.size,
                        isDisplay = false,
                        rawSlice = chunk.rawSlice,
                        fullLatex = longFormula
                    ).encode(),
                    start = s,
                    end = length
                )
            }
            append("第二步满足 ")
            val s2 = length
            append("E = mc²")
            addStringAnnotation(
                tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                annotation = InlineMathCopyMeta(
                    formulaOrdinal = 0,
                    chunkIndex = 0,
                    chunkCount = 1,
                    isDisplay = false,
                    rawSlice = "E = mc^2",
                    fullLatex = "E = mc^2"
                ).encode(),
                start = s2,
                end = length
            )
        }

        val copied = formatSelectionActionText(
            captured = captured,
            rawMarkdown = markdown,
            trimForAction = false
        )
        assertEquals(
            "• 第一步给出 \$$longFormula\$\n• 第二步满足 \$E = mc^2\$",
            copied
        )

        // Partial selection of only the first chunk restores that chunk's clean rawSlice without {}
        val firstChunkOnly = androidx.compose.ui.text.buildAnnotatedString {
            val s = length
            append(chunks[0].fallbackText)
            addStringAnnotation(
                tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                annotation = InlineMathCopyMeta(
                    formulaOrdinal = 0,
                    chunkIndex = 0,
                    chunkCount = chunks.size,
                    isDisplay = false,
                    rawSlice = chunks[0].rawSlice,
                    fullLatex = longFormula
                ).encode(),
                start = s,
                end = length
            )
        }
        assertEquals(
            "\$${chunks[0].rawSlice}\$",
            formatSelectionActionText(captured = firstChunkOnly, rawMarkdown = markdown, trimForAction = false)
        )

        // Selecting ONLY a long inline formula inside a short reply (>90% of total chars) must NOT pull in unselected prefix
        val shortReply = "解：\$${longFormula}\$"
        val formulaOnly = androidx.compose.ui.text.buildAnnotatedString {
            chunks.forEachIndexed { idx, chunk ->
                if (idx > 0) append('\u200B')
                val s = length
                append(chunk.fallbackText)
                addStringAnnotation(
                    tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                    annotation = InlineMathCopyMeta(
                        formulaOrdinal = 0,
                        chunkIndex = idx,
                        chunkCount = chunks.size,
                        isDisplay = false,
                        rawSlice = chunk.rawSlice,
                        fullLatex = longFormula
                    ).encode(),
                    start = s,
                    end = length
                )
            }
        }
        assertEquals(
            "\$$longFormula\$",
            formatSelectionActionText(captured = formulaOnly, rawMarkdown = shortReply, trimForAction = false)
        )
    }

    @Test
    fun resolveAnnotatedSelectionText_doesNotDeduplicateIdenticalAdjacentFormulasAcrossParagraphs() {
        val meta = InlineMathCopyMeta(
            formulaOrdinal = 0,
            chunkIndex = 0,
            chunkCount = 1,
            isDisplay = false,
            rawSlice = "E=mc^2",
            fullLatex = "E=mc^2"
        ).encode()
        // Compose concatenates adjacent Text nodes with zero separator between them
        val captured = androidx.compose.ui.text.buildAnnotatedString {
            val s1 = length
            append("E=mc²")
            addStringAnnotation(INLINE_MATH_LATEX_ANNOTATION_TAG, meta, s1, length)
            val s2 = length
            append("E=mc²")
            addStringAnnotation(INLINE_MATH_LATEX_ANNOTATION_TAG, meta, s2, length)
        }
        val resolved = resolveAnnotatedSelectionText(captured)
        assertTrue(resolved.hasInlineMath)
        assertEquals("\$E=mc^2\$\$E=mc^2\$", resolved.text)
    }

    @Test
    fun resolveAnnotatedSelectionText_stripsInlineCodeSpacersAndHandlesDisplayMath() {
        val captured = androidx.compose.ui.text.buildAnnotatedString {
            append("调用")
            val spStart = length
            append(" ")
            addStringAnnotation(INLINE_CODE_SPACER_ANNOTATION_TAG, "1", spStart, length)
            append("foo()")
            val spEnd = length
            append(" ")
            addStringAnnotation(INLINE_CODE_SPACER_ANNOTATION_TAG, "1", spEnd, length)
            append("得 ")
            val mStart = length
            append("a / b")
            addStringAnnotation(
                INLINE_MATH_LATEX_ANNOTATION_TAG,
                InlineMathCopyMeta(
                    formulaOrdinal = 0,
                    chunkIndex = 0,
                    chunkCount = 1,
                    isDisplay = true,
                    rawSlice = "\\frac{a}{b}",
                    fullLatex = "\\frac{a}{b}"
                ).encode(),
                mStart,
                length
            )
        }
        val resolved = resolveAnnotatedSelectionText(captured)
        assertTrue(resolved.hasInlineMath)
        assertEquals("调用foo()得 \$\$\n\\frac{a}{b}\n\$\$", resolved.text)
    }
}
