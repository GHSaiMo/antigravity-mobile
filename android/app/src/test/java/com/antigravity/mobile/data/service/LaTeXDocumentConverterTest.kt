package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.components.MarkdownBlock
import com.antigravity.mobile.ui.components.MarkdownParser
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LaTeXDocumentConverterTest {

    @Test
    fun `sanitizeForKaTeX normalizes outer delimiters and unsupported amsmath environments`() {
        assertEquals(
            "E = mc^2",
            MathSymbolProcessor.sanitizeForKaTeX("$$\nE = mc^2 \\label{eq:1}\n$$")
        )
        assertEquals(
            "\\begin{gather} a \\\\ b \\end{gather}",
            MathSymbolProcessor.sanitizeForKaTeX("\\begin{multline} a \\\\ b \\end{multline}")
        )
        assertEquals(
            "\\begin{align*} a &= b \\end{align*}",
            MathSymbolProcessor.sanitizeForKaTeX("\\begin{flalign*} a &= b \\end{flalign*}")
        )
        assertEquals(
            "\\begin{aligned} u &=& v \\end{aligned}",
            MathSymbolProcessor.sanitizeForKaTeX("\\begin{subequations}\\begin{eqnarray} u &=& v \\end{eqnarray}\\end{subequations}")
        )
        assertEquals(
            "\\mathbb{1}_A + (\\text{eq:1})",
            MathSymbolProcessor.sanitizeForKaTeX("\\mathbbm{1}_A + \\eqref{eq:1}")
        )
    }

    @Test
    fun `markdown parser recognizes bare top-level math environments and respects safe blank split`() {
        val md = """
            导言段落
            \begin{equation}
            E = mc^2 \label{eq:energy}
            \end{equation}

            \begin{align*}
            a &= b \\
            c &= d
            \end{align*}

            结语段落
        """.trimIndent()

        val blocks = MarkdownParser.parse(md)
        val mathBlocks = blocks.filterIsInstance<MarkdownBlock.MathBlock>()
        assertEquals(2, mathBlocks.size)
        assertTrue(mathBlocks[0].latex.startsWith("\\begin{equation}"))
        assertTrue(mathBlocks[1].latex.startsWith("\\begin{align*}"))

        val unclosed = "第一段\n\n\\begin{align}\na &= b\n\nc &= d"
        assertEquals(unclosed.indexOf("\n\n") + 2, MarkdownParser.findLastSafeBlankSplit(unclosed))

        val closed = "第一段\n\n\\begin{align}\na &= b\n\\end{align}\n\n第二段"
        assertEquals(closed.lastIndexOf("\n\n") + 2, MarkdownParser.findLastSafeBlankSplit(closed))
    }

    @Test
    fun `classifyLatexCodeBlock separates pureFormula, documentWithMath, and plainCode`() {
        val pureFormula = LaTeXDocumentConverter.classifyLatexCodeBlock(
            """
            $$
            \int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}
            $$
            """.trimIndent()
        )
        assertTrue(pureFormula is LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula)
        assertFalse((pureFormula as LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula).latex.startsWith("$$"))

        val bareEnvFormula = LaTeXDocumentConverter.classifyLatexCodeBlock(
            """
            \begin{align*}
            x &= y + 1 \\
            z &= 2x
            \end{align*}
            """.trimIndent()
        )
        assertTrue(bareEnvFormula is LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula)

        val docWithMath = LaTeXDocumentConverter.classifyLatexCodeBlock(
            """
            \section{Result}
            Let ${'$'}x > 0${'$'}. Then:
            \begin{equation}
            e^x \ge 1 + x
            \end{equation}
            """.trimIndent()
        )
        assertEquals(LaTeXDocumentConverter.LatexCodeBlockKind.DocumentWithMath, docWithMath)

        val plainPreamble = LaTeXDocumentConverter.classifyLatexCodeBlock(
            """
            \usepackage{amsmath}
            \newcommand{\R}{\mathbb{R}}
            """.trimIndent()
        )
        assertEquals(LaTeXDocumentConverter.LatexCodeBlockKind.PlainCode, plainPreamble)

        val tikzOnly = LaTeXDocumentConverter.classifyLatexCodeBlock(
            """
            \begin{tikzpicture}
            \draw (0,0) -- (1,1);
            \end{tikzpicture}
            """.trimIndent()
        )
        assertEquals(LaTeXDocumentConverter.LatexCodeBlockKind.PlainCode, tikzOnly)
    }

    @Test
    fun `toMarkdown converts full tex document preserving formulas and wrapping tikz as tex-raw`() {
        val tex = """
            \documentclass{article}
            \usepackage{amsmath}
            \title{Variational Bounds}
            \author{A. Researcher}
            \date{2026-12-07}
            \begin{document}
            \maketitle
            \section{Introduction}
            We study \textbf{convex} functions with ${'$'}f(x) = \frac{1}{2}\|x\|_2^2${'$'}.
            \begin{theorem}[Jensen]
            For convex ${'$'}\varphi${'$'},
            \begin{equation}
            \varphi(\mathbb{E}[X]) \le \mathbb{E}[\varphi(X)] \label{eq:jensen}
            \end{equation}
            \end{theorem}
            \begin{itemize}
            \item First item
            \item Second item
            \end{itemize}
            \begin{tikzpicture}
            \draw (0,0) circle (1cm);
            \end{tikzpicture}
            \end{document}
        """.trimIndent()

        val md = LaTeXDocumentConverter.toMarkdown(tex)
        assertTrue(md.startsWith("---\n\\documentclass{article}"))
        assertTrue(md.contains("# Variational Bounds"))
        assertTrue(md.contains("A. Researcher"))
        assertTrue(md.contains("## Introduction"))
        assertTrue(md.contains("**convex**"))
        assertTrue(md.contains("\$f(x) = \\frac{1}{2}\\|x\\|_2^2\$"))
        assertTrue(md.contains("> **Theorem (Jensen)**"))
        assertFalse(md.contains("> $$"))
        assertTrue(md.contains("- First item"))
        assertTrue(md.contains("```tex-raw\n\\begin{tikzpicture}"))

        // Verify converted markdown parses cleanly into blocks including MathBlock and CodeBlock(tex-raw)
        val parsed = MarkdownParser.parse(md)
        assertTrue(parsed.any { it is MarkdownBlock.MathBlock && it.latex.contains("\\varphi") })
        assertTrue(parsed.any { it is MarkdownBlock.CodeBlock && it.lang == "tex-raw" })

        assertTrue(LaTeXDocumentConverter.isLatexDocumentPath("/tmp/paper.tex"))
        assertTrue(LaTeXDocumentConverter.isLatexDocumentPath("file:///tmp/notes.LATEX#L10"))
        assertFalse(LaTeXDocumentConverter.isLatexDocumentPath("/tmp/readme.md"))
    }
}
