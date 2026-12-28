package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.components.MarkdownBlock
import com.antigravity.mobile.ui.components.MarkdownParser
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MathSymbolProcessorTest {

    @Test
    fun `subscript 8 maps to subscript eight instead of superscript`() {
        assertEquals("x₈", MathSymbolProcessor.cleanMathExpression("x_8"))
        assertEquals("a₀₁₈₉", MathSymbolProcessor.cleanMathExpression("a_{0189}"))
        assertEquals("x⁸", MathSymbolProcessor.cleanMathExpression("x^8"))
    }

    @Test
    fun `fraction fallback parenthesizes compound numerator and denominator`() {
        assertEquals("(a+b) / (c+d)", MathSymbolProcessor.cleanMathExpression("\\frac{a+b}{c+d}"))
        assertEquals("1 / 2", MathSymbolProcessor.cleanMathExpression("\\frac{1}{2}"))
        assertEquals("x / (n+1)", MathSymbolProcessor.cleanMathExpression("\\frac{x}{n+1}"))
    }

    @Test
    fun `currency amounts are not mistaken for inline math`() {
        val text = "预算从 $10 涨到 $20，总计 $100 to $200，另有 \\$50 补贴。"
        val segments = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(text)
        assertTrue(segments.none { it is MathSymbolProcessor.InlineMathSegment.Math })
        assertEquals(text, MathSymbolProcessor.process(text))
    }

    @Test
    fun `inline code spans protect dollar signs and latex commands`() {
        val text = "源码 `\$\\frac{a}{b}\$` 与正常公式 \$\\alpha + \\beta\$"
        val segments = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(text)
        val mathSegments = segments.filterIsInstance<MathSymbolProcessor.InlineMathSegment.Math>()
        assertEquals(1, mathSegments.size)
        assertEquals("\\alpha + \\beta", mathSegments[0].latex)
    }

    @Test
    fun `needsRichMathRendering separates simple inline symbols from 2D formulas`() {
        assertFalse(MathSymbolProcessor.needsRichMathRendering("x^2"))
        assertFalse(MathSymbolProcessor.needsRichMathRendering("\\alpha + \\beta"))
        assertFalse(MathSymbolProcessor.needsRichMathRendering("O(n \\log n)"))

        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\frac{a+b}{c+d}"))
        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\sqrt{x^2 + 1}"))
        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\sum_{i=1}^{n} x_i"))
        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix}"))
        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\theta_{\\text{max}}"))
        assertTrue(MathSymbolProcessor.needsRichMathRendering("\\ce{H2O -> H+ + OH-}"))
    }

    @Test
    fun `markdown parser emits MathBlock for single-line and multi-line display formulas`() {
        val md = """
            说明文字
            $$ E = mc^2 $$

            $$
            \mathcal{L}(\theta) = \frac{1}{N} \sum_{i=1}^{N} (y_i - \hat{y}_i)^2
            $$

            \[
            A = \begin{bmatrix} 1 & 0 \\ 0 & 1 \end{bmatrix}
            \]
        """.trimIndent()

        val blocks = MarkdownParser.parse(md)
        val mathBlocks = blocks.filterIsInstance<MarkdownBlock.MathBlock>()
        assertEquals(3, mathBlocks.size)
        assertEquals("E = mc^2", mathBlocks[0].latex)
        assertTrue(mathBlocks[1].latex.contains("\\mathcal{L}(\\theta)"))
        assertTrue(mathBlocks[2].latex.contains("\\begin{bmatrix}"))
    }

    @Test
    fun `sanitizeForKaTeX strips unsupported label commands`() {
        assertEquals(
            "E = mc^2",
            MathSymbolProcessor.sanitizeForKaTeX("E = mc^2 \\label{eq:energy}")
        )
        assertEquals(
            "\\begin{aligned} a &= b \\\\ c &= d \\end{aligned}",
            MathSymbolProcessor.sanitizeForKaTeX("\\begin{aligned} a &= b \\label {eq:1} \\\\ c &= d \\end{aligned}")
        )
    }

    @Test
    fun `shell variables are not mistaken for inline math while genuine math stays intact`() {
        val shellCases = listOf(
            "echo \$HOME/\$USER",
            "PATH=\$HOME/bin:\$PATH",
            "export \${API_KEY}:\${BASE_URL}",
            "sed 's/\$OLD/\$NEW/g'",
            "检查\$HOME与\$PATH环境变量",
            "echo \"\$foo:\$bar\"",
            "awk '{print \$1,\$NF}'",
            "echo \$a=\$b"
        )
        for (line in shellCases) {
            val segments = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(line)
            assertTrue(
                "Shell variables must not be parsed as math: $line -> $segments",
                segments.none { it is MathSymbolProcessor.InlineMathSegment.Math }
            )
            assertEquals(line, MathSymbolProcessor.process(line))
        }

        val mixed = "设置\$HOME与\$PATH后，第 \$n\$th 项满足 \$x_1 + x_2 = \\frac{a+b}{c+d}\$，且 \$x\$s 成立。"
        val mathSegs = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(mixed)
            .filterIsInstance<MathSymbolProcessor.InlineMathSegment.Math>()
            .map { it.latex }
        assertEquals(listOf("n", "x_1 + x_2 = \\frac{a+b}{c+d}", "x"), mathSegs)
    }

    @Test
    fun `markdown parser handles CRLF, paragraph-embedded multiline dollar-dollar, and trailing text after closing delimiter`() {
        val crlfDoc = "前置说明\r\n$$\r\nE = mc^2\r\n$$\r\n| A | B |\r\n|---|---|\r\n| 1 | 2 |\r\n"
        val crlfBlocks = MarkdownParser.parse(crlfDoc)
        assertEquals(1, crlfBlocks.filterIsInstance<MarkdownBlock.MathBlock>().size)
        assertEquals("E = mc^2", crlfBlocks.filterIsInstance<MarkdownBlock.MathBlock>()[0].latex)
        assertEquals(1, crlfBlocks.filterIsInstance<MarkdownBlock.Table>().size)

        val embedded = """
            推导如下：$$
            a = b + c
            $$
            下一段文字
        """.trimIndent()
        val embeddedBlocks = MarkdownParser.parse(embedded)
        assertEquals(3, embeddedBlocks.size)
        assertEquals("推导如下：", (embeddedBlocks[0] as MarkdownBlock.Paragraph).text)
        assertEquals("a = b + c", (embeddedBlocks[1] as MarkdownBlock.MathBlock).latex)
        assertEquals("下一段文字", (embeddedBlocks[2] as MarkdownBlock.Paragraph).text)

        val trailingClose = """
            $$\begin{aligned}
            x &= 1 \\
            y &= 2
            \end{aligned}$$，其中 ${'$'}x > 0${'$'}。
        """.trimIndent()
        val trailingBlocks = MarkdownParser.parse(trailingClose)
        assertEquals(2, trailingBlocks.size)
        val math = trailingBlocks[0] as MarkdownBlock.MathBlock
        assertTrue(math.latex.contains("\\begin{aligned}") && math.latex.endsWith("\\end{aligned}"))
        assertFalse("closing delimiter trailing prose must not leak into LaTeX", math.latex.contains("其中"))
        assertEquals("，其中 \$x > 0\$。", (trailingBlocks[1] as MarkdownBlock.Paragraph).text)

        // Stray unclosed $$ in a paragraph must not swallow subsequent blocks
        val unclosed = "这里有孤立的 \$\$ 符号\n\n# 正常标题"
        val unclosedBlocks = MarkdownParser.parse(unclosed)
        assertTrue(unclosedBlocks.any { it is MarkdownBlock.Heading && it.text == "正常标题" })
    }

    @Test
    fun `inline double-dollar formulas are always promoted for rich KaTeX rendering`() {
        val text = "公式为 \$\$E = mc^2\$\$ 且 \$\$\\frac{a}{b}\$\$ 成立。"
        val complex = MathSymbolProcessor.complexInlineFormulas(text)
        assertEquals(2, complex.size)
        assertEquals("E = mc^2" to true, complex[0])
        assertEquals("\\frac{a}{b}" to true, complex[1])
    }

    @Test
    fun `math font commands route inline formulas to KaTeX and sanitize aliases`() {
        val richCases = listOf(
            "\\mathcal{L}",
            "\\mathcal L",
            "\\mathcal {L}",
            "\\mathcal{O}(n \\log n)",
            "\\mathcal{AB}",
            "\\mathcal{L_{total}}",
            "\\mathscr{F}",
            "\\mathscr F",
            "\\mathbb{R}",
            "\\mathbb R",
            "\\mathbbm{1}",
            "\\mathbbm 1",
            "\\mathds{1}",
            "\\mathfrak{g}",
            "\\mathfrak g",
            "\\mathbfcal{L}",
            "{\\cal L}",
            "\\cal L",
            "\\Bbb R",
            "\\frak g"
        )
        for (expr in richCases) {
            assertTrue("Expected KaTeX routing for: $expr", MathSymbolProcessor.needsRichMathRendering(expr))
        }
        assertFalse(MathSymbolProcessor.needsRichMathRendering("\\calc(x)"))

        val inline = MathSymbolProcessor.complexInlineFormulas("损失 \$\\mathcal{L}\$ 与 \$\\mathcal L\$ 及 \$\\mathbb{R}^n\$")
        assertEquals(
            listOf("\\mathcal{L}" to false, "\\mathcal L" to false, "\\mathbb{R}^n" to false),
            inline
        )

        assertEquals("\\mathbb{1}", MathSymbolProcessor.sanitizeForKaTeX("\\mathbbm{1}"))
        assertEquals("\\mathbb 1", MathSymbolProcessor.sanitizeForKaTeX("\\mathbbm 1"))
        assertEquals("\\mathbb{1}_A", MathSymbolProcessor.sanitizeForKaTeX("\\mathds{1}_A"))
        assertEquals("\\mathbb 1", MathSymbolProcessor.sanitizeForKaTeX("\\mathds 1"))
        assertEquals("\\mathcal{L}", MathSymbolProcessor.sanitizeForKaTeX("\\mathbfcal{L}"))
        assertEquals("\\mathcal L", MathSymbolProcessor.sanitizeForKaTeX("\\mathbfcal L"))
    }

    @Test
    fun `math font fallback handles braced, brace-less, multi-char, lowercase, and nested forms cleanly`() {
        // Braced, spaced, and brace-less single characters
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\mathcal{L}"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\mathcal L"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\mathcal {L}"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\mathcal{ L }"))
        assertEquals("𝒪(n log n)", MathSymbolProcessor.cleanMathExpression("\\mathcal O(n \\log n)"))
        assertEquals("ℱ", MathSymbolProcessor.cleanMathExpression("\\mathscr F"))
        assertEquals("ℝⁿ", MathSymbolProcessor.cleanMathExpression("\\mathbb R^n"))
        assertEquals("𝟙", MathSymbolProcessor.cleanMathExpression("\\mathbbm{1}"))
        assertEquals("𝟙", MathSymbolProcessor.cleanMathExpression("\\mathbbm 1"))
        assertEquals("𝟙", MathSymbolProcessor.cleanMathExpression("\\mathds{1}"))
        assertEquals("𝟙", MathSymbolProcessor.cleanMathExpression("\\mathds 1"))
        assertEquals("𝔤", MathSymbolProcessor.cleanMathExpression("\\mathfrak g"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("{\\cal L}"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\cal L"))
        assertEquals("ℝ", MathSymbolProcessor.cleanMathExpression("{\\Bbb R}"))
        assertEquals("𝔤", MathSymbolProcessor.cleanMathExpression("{\\frak g}"))

        // Multi-character, lowercase, and digits
        assertEquals("𝒜ℬ", MathSymbolProcessor.cleanMathExpression("\\mathcal{AB}"))
        assertEquals("ℒℴ𝓈𝓈", MathSymbolProcessor.cleanMathExpression("\\mathcal{Loss}"))
        assertEquals("𝒶", MathSymbolProcessor.cleanMathExpression("\\mathcal{a}"))
        assertEquals("𝔰𝔩₂(ℂ)", MathSymbolProcessor.cleanMathExpression("\\mathfrak{sl}_2(\\mathbb{C})"))
        assertEquals("𝟘𝟙𝟚", MathSymbolProcessor.cleanMathExpression("\\mathbb{012}"))

        // Nested braces, subscripts/superscripts, accents, and outer wrappers
        assertEquals("ℒₜₒₜₐₗ", MathSymbolProcessor.cleanMathExpression("\\mathcal{L_{total}}"))
        assertEquals("ℒ²", MathSymbolProcessor.cleanMathExpression("\\mathcal{L^{2}}"))
        assertEquals("ℒ₁", MathSymbolProcessor.cleanMathExpression("\\mathcal{L_1}"))
        assertEquals("𝒜₍ℬ₎", MathSymbolProcessor.cleanMathExpression("\\mathcal{A_{\\mathcal{B}}}"))
        assertEquals("ℒ\u0302", MathSymbolProcessor.cleanMathExpression("\\mathcal{\\hat{L}}"))
        assertEquals("ℒ\u0302", MathSymbolProcessor.cleanMathExpression("\\hat{\\mathcal{L}}"))
        assertEquals("ℒ\u0302", MathSymbolProcessor.cleanMathExpression("\\mathcal \\hat{L}"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\boldsymbol{\\mathcal{L}}"))
        assertEquals("ℒ", MathSymbolProcessor.cleanMathExpression("\\mathcal{\\text{L}}"))
        assertEquals("x₍ℒ₎", MathSymbolProcessor.cleanMathExpression("x_\\mathcal{L}"))
        assertEquals("x₍ℒ₎", MathSymbolProcessor.cleanMathExpression("x_\\mathcal L"))
        assertEquals("𝒜 ∪ ℬ", MathSymbolProcessor.cleanMathExpression("\\mathcal{A \\cup B}"))
        assertEquals("α", MathSymbolProcessor.cleanMathExpression("\\mathcal \\alpha"))
        assertEquals("", MathSymbolProcessor.cleanMathExpression("\\mathcal{}"))

        // Bare prose transforms real font commands without mangling plain prose mentions
        assertEquals(
            "其中 ℒ 与 𝒜ℬ 属于 ℝ，且 𝟙 有效",
            MathSymbolProcessor.processBareLatex("其中 \\mathcal L 与 \\mathcal{AB} 属于 \\mathbb R，且 \\mathbbm 1 有效")
        )
        assertEquals(
            "关于 \\mathcal 这个命令",
            MathSymbolProcessor.processBareLatex("关于 \\mathcal 这个命令")
        )
        assertEquals(
            "\\mathcal This type of latex compilation issue",
            MathSymbolProcessor.processBareLatex("\\mathcal This type of latex compilation issue")
        )
        assertEquals(
            "`\\mathcal{L}` 与 ℒ",
            MathSymbolProcessor.process("`\\mathcal{L}` 与 \$\\mathcal L\$")
        )
    }

    @Test
    fun `FileIconResolver recognizes markdown documents including raw gateway URIs and rmd`() {
        assertTrue(FileIconResolver.isMarkdownDocument("/Users/demo/notes.md"))
        assertTrue(FileIconResolver.isMarkdownDocument("README.markdown"))
        assertTrue(FileIconResolver.isMarkdownDocument("report.Rmd"))
        assertTrue(FileIconResolver.isMarkdownDocument("analysis.rmarkdown"))
        assertTrue(FileIconResolver.isMarkdownDocument("/api/v1/files/raw?uri=file%3A%2F%2F%2FUsers%2Fdemo%2Fformula.md"))
        assertTrue(FileIconResolver.isAccessibleDocument("report.rmd"))
        assertFalse(FileIconResolver.isMarkdownDocument("main.go"))
        assertFalse(FileIconResolver.isMarkdownDocument("/api/v1/files/raw?uri=file%3A%2F%2F%2FUsers%2Fdemo%2Fdata.pdf"))
    }

    @Test
    fun `ProcessedMathCache verifies source equality on hashCode collisions`() {
        // "Aa" and "BB" share identical Java String.hashCode() == 2112.
        val first = "\$\\alpha\$ Aa"
        val second = "\$\\alpha\$ BB"
        assertEquals(first.hashCode(), second.hashCode())
        assertEquals("α Aa", MathSymbolProcessor.process(first))
        assertEquals("α BB", MathSymbolProcessor.process(second))
    }

    @Test
    fun `MarkdownParser marks unclosed streaming code fences as isClosed false`() {
        val unclosed = MarkdownParser.parse("```mermaid\ngraph TD\nA --> B", cacheResult = false)
        val unclosedCode = unclosed.single() as MarkdownBlock.CodeBlock
        assertEquals("mermaid", unclosedCode.lang)
        assertFalse("Unclosed streaming fence must have isClosed=false", unclosedCode.isClosed)

        val closed = MarkdownParser.parse("```mermaid\ngraph TD\nA --> B\n```", cacheResult = true)
        val closedCode = closed.single() as MarkdownBlock.CodeBlock
        assertTrue("Closed fence must have isClosed=true", closedCode.isClosed)
    }

    @Test
    fun `simple inline formulas route uniformly to KaTeX while currency and shell vars stay excluded`() {
        val text = "对于任意 \$i=1,2,\\dots,n\$，若 \$a_{ij} \\ge 0\$、\$b_j > 0\$，同时满足 \$x_1 + x_2 = c\$，预算 \$10 到 \$20 且 \$HOME/bin 不变。"
        val formulas = MathSymbolProcessor.complexInlineFormulas(text)
        assertEquals(
            listOf(
                "i=1,2,\\dots,n" to false,
                "a_{ij} \\ge 0" to false,
                "b_j > 0" to false,
                "x_1 + x_2 = c" to false
            ),
            formulas
        )
    }

    @Test
    fun `splitBreakableInlineLatex wraps long inline formulas at top-level operators without breaking groups`() {
        val taylor = "f(x) = f(x_0) + f'(x_0)(x - x_0) + \\frac{f''(x_0)}{2!}(x - x_0)^2 + \\cdots + \\frac{f^{(n)}(x_0)}{n!}(x - x_0)^n + R_n(x)"
        val chunks = MathSymbolProcessor.splitBreakableInlineLatex(taylor)
        assertTrue("Long Taylor expansion must split into multiple breakable chunks: $chunks", chunks.size >= 4)

        // None of the chunks may have unbalanced parentheses or braces (e.g. must never split inside `(x - x_0)` or `\frac{...}{...}`).
        for (chunk in chunks) {
            assertEquals("Unbalanced parens in chunk: ${chunk.renderLatex}", chunk.renderLatex.count { it == '(' }, chunk.renderLatex.count { it == ')' })
            assertEquals("Unbalanced braces in chunk: ${chunk.renderLatex}", chunk.renderLatex.count { it == '{' }, chunk.renderLatex.count { it == '}' })
        }
        // Non-final binary-op chunks must include trailing `{}` for proper TeX binary spacing,
        // while `rawSlice` keeps clean original LaTeX without artificial `{}`.
        assertTrue(chunks.first().renderLatex.endsWith("+ {}"))
        assertFalse(chunks.first().rawSlice.endsWith("{}"))
        assertTrue(chunks.first().rawSlice.endsWith("+"))
        assertFalse(chunks.last().renderLatex.endsWith("{}"))
        assertTrue(chunks.last().renderLatex.contains("R_n(x)"))
        assertEquals("\$x^2\$", MathSymbolProcessor.formatLatexWithDelimiters(" x^2 ", isDisplay = false))
        assertEquals("\$\$\nE=mc^2\n\$\$", MathSymbolProcessor.formatLatexWithDelimiters(" E=mc^2 ", isDisplay = true))

        // Short formulas and near-tail operators must stay atomic (no orphan `= 0`).
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex("a_{ij} \\ge 0").size)
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex("\\lambda_i g_i(x^*) = 0").size)

        // Operators inside \left...\right or \begin{...}...\end{...} must never be split.
        val leftRight = "\\left(a_1 + a_2 + a_3 + a_4 + a_5\\right)"
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex(leftRight).size)

        val envExpr = "\\begin{pmatrix} a + b & c + d \\\\ e + f & g + h \\end{pmatrix}"
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex(envExpr).size)

        // Top-level state-switch (\color / \over) safely bails out to a single chunk.
        val colored = "\\color{red} a_1 + a_2 + a_3 + a_4 + a_5 + a_6"
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex(colored).size)
        val infixOver = "a_1 + a_2 + a_3 \\over b_1 + b_2 + b_3"
        assertEquals(1, MathSymbolProcessor.splitBreakableInlineLatex(infixOver).size)
    }
}
