package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class MarkdownDetailsParserTest {

    @Before
    fun setUp() {
        MarkdownDetailsStateStore.clearAll()
    }

    @Test
    fun parsesDefaultCollapsedDetailsBlock() {
        val markdown = """
            前文说明

            <details>
            <summary>查看详细排查日志</summary>

            - 第一步：检查状态
            - 第二步：核对结果
            </details>

            后续正文
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        assertTrue(blocks[1] is MarkdownBlock.Details)
        assertTrue(blocks[2] is MarkdownBlock.Paragraph)

        val details = blocks[1] as MarkdownBlock.Details
        assertEquals("查看详细排查日志", details.summary)
        assertEquals("- 第一步：检查状态\n- 第二步：核对结果", details.content)
        assertFalse(details.isOpen)
        assertTrue(details.isClosed)
        assertEquals("后续正文", (blocks[2] as MarkdownBlock.Paragraph).text)
    }

    @Test
    fun parsesOpenAttributeVariantsAccurately() {
        assertTrue(MarkdownParser.hasOpenAttribute(" open"))
        assertTrue(MarkdownParser.hasOpenAttribute(" OPEN"))
        assertTrue(MarkdownParser.hasOpenAttribute(""" class="note" open"""))
        assertTrue(MarkdownParser.hasOpenAttribute(""" open="""""))
        assertTrue(MarkdownParser.hasOpenAttribute(""" open="open""""))
        assertTrue(MarkdownParser.hasOpenAttribute(""" open='true'"""))
        assertFalse(MarkdownParser.hasOpenAttribute(""" open="false""""))
        assertFalse(MarkdownParser.hasOpenAttribute(""" open="0""""))
        assertFalse(MarkdownParser.hasOpenAttribute(""" class="open""""))
        assertFalse(MarkdownParser.hasOpenAttribute(""" data-open="true""""))

        val markdown = """
            <details open>
            <summary>默认展开块</summary>

            展开后的内容
            </details>

            <details class="open">
            <summary>仅 class 名叫 open</summary>
            仍然默认折叠
            </details>
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(2, blocks.size)
        val first = blocks[0] as MarkdownBlock.Details
        val second = blocks[1] as MarkdownBlock.Details
        assertTrue(first.isOpen)
        assertEquals("默认展开块", first.summary)
        assertEquals("展开后的内容", first.content)
        assertFalse(second.isOpen)
        assertEquals("仅 class 名叫 open", second.summary)
    }

    @Test
    fun parsesNestedDetailsAndDoesNotStealInnerSummary() {
        val markdown = """
            <details>
            <summary>外层标题</summary>

            外层前文

            <details open>
            <summary>内层标题</summary>

            内层内容
            </details>

            外层尾文
            </details>
        """.trimIndent()

        val outerBlocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(1, outerBlocks.size)
        val outer = outerBlocks[0] as MarkdownBlock.Details
        assertEquals("外层标题", outer.summary)
        assertFalse(outer.isOpen)

        val innerBlocks = MarkdownParser.parse(outer.content, cacheResult = false)
        assertEquals(3, innerBlocks.size)
        assertEquals("外层前文", (innerBlocks[0] as MarkdownBlock.Paragraph).text)
        val inner = innerBlocks[1] as MarkdownBlock.Details
        assertEquals("内层标题", inner.summary)
        assertEquals("内层内容", inner.content)
        assertTrue(inner.isOpen)
        assertEquals("外层尾文", (innerBlocks[2] as MarkdownBlock.Paragraph).text)

        // Outer without <summary> must not steal inner <details>'s <summary>
        val noOuterSummary = """
            <details>
            外层没有 summary

            <details>
            <summary>内层独立标题</summary>
            内层正文
            </details>
            </details>
        """.trimIndent()

        val noSumBlocks = MarkdownParser.parse(noOuterSummary, cacheResult = false)
        assertEquals(1, noSumBlocks.size)
        val outerNoSum = noSumBlocks[0] as MarkdownBlock.Details
        assertEquals("", outerNoSum.summary)
        assertTrue(outerNoSum.content.contains("<summary>内层独立标题</summary>"))
    }

    @Test
    fun handlesMissingAndBlankSummary() {
        val markdown = """
            <details>
            无标题内容
            </details>

            <details>
            <summary>   </summary>
            空白标题内容
            </details>
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(2, blocks.size)
        val d1 = blocks[0] as MarkdownBlock.Details
        val d2 = blocks[1] as MarkdownBlock.Details
        assertEquals("", d1.summary)
        assertEquals("无标题内容", d1.content)
        assertEquals("", d2.summary)
        assertEquals("空白标题内容", d2.content)
    }

    @Test
    fun protectsDetailsTagsInsideFencedCodeAndInlineCode() {
        val markdown = """
            ```html
            <details>
            <summary>代码块里不应折叠</summary>
            示例文本
            </details>
            ```

            <details>
            <summary>包含 `</summary>` 与代码块的折叠</summary>

            ```html
            </details>
            <details>
            ```

            ~~~html
            </details>
            ~~~

            行内 `</details>` 与 `<details>` 不影响配对。
            </details>
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(2, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.CodeBlock)
        assertTrue((blocks[0] as MarkdownBlock.CodeBlock).code.contains("<details>"))

        val details = blocks[1] as MarkdownBlock.Details
        assertEquals("包含 `</summary>` 与代码块的折叠", details.summary)
        assertTrue(details.content.contains("```html\n</details>\n<details>\n```"))
        assertTrue(details.content.contains("~~~html\n</details>\n~~~"))
        assertTrue(details.content.contains("行内 `</details>`"))
    }

    @Test
    fun rejectsLookalikesAndHandlesParagraphAdjacencyAndSingleLine() {
        val markdown = """
            <details-menu> 菜单组件

            正文提到 </details> 也不得被折叠。

            <details/> 自闭合标签

            紧贴段落上方
            <details><summary>单行1</summary>内容1</details><details open><summary>单行2</summary>内容2</details>
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        val detailsBlocks = blocks.filterIsInstance<MarkdownBlock.Details>()
        assertEquals(2, detailsBlocks.size)
        assertEquals("单行1", detailsBlocks[0].summary)
        assertEquals("内容1", detailsBlocks[0].content)
        assertFalse(detailsBlocks[0].isOpen)
        assertEquals("单行2", detailsBlocks[1].summary)
        assertEquals("内容2", detailsBlocks[1].content)
        assertTrue(detailsBlocks[1].isOpen)
        assertTrue(blocks.any { it is MarkdownBlock.Paragraph && it.text.contains("紧贴段落上方") })
        assertTrue(blocks.any { it is MarkdownBlock.Paragraph && it.text.contains("正文提到 </details>") })
    }

    @Test
    fun handlesStreamingUnclosedVsFinalizedUnclosedRewind() {
        val unclosed = """
            <details>
            <summary>排查步骤</summary>

            正在输出第一段...
        """.trimIndent()

        // Finalized (isStreaming = false): rewinds so subsequent content is never swallowed
        val finalizedBlocks = MarkdownParser.parse(unclosed, cacheResult = false, isStreaming = false)
        assertTrue(finalizedBlocks.none { it is MarkdownBlock.Details })
        assertTrue(finalizedBlocks.any { it is MarkdownBlock.Paragraph && it.text.contains("正在输出第一段...") })

        // Streaming (isStreaming = true): renders as collapsible details block with isClosed = false
        val streamingBlocks = MarkdownParser.parse(unclosed, cacheResult = false, isStreaming = true)
        assertEquals(1, streamingBlocks.size)
        val live = streamingBlocks[0] as MarkdownBlock.Details
        assertEquals("排查步骤", live.summary)
        assertEquals("正在输出第一段...", live.content)
        assertFalse(live.isOpen)
        assertFalse(live.isClosed)

        // Streaming partial closing tag stub should not leak into body
        val withClosingStub = "$unclosed\n</detai"
        val stubBlocks = MarkdownParser.parse(withClosingStub, cacheResult = false, isStreaming = true)
        assertEquals(1, stubBlocks.size)
        val stubDetails = stubBlocks[0] as MarkdownBlock.Details
        assertFalse(stubDetails.content.contains("</detai"))
    }

    @Test
    fun incrementalSafeBlankSplitNeverSplitsInsideLongDetailsBlock() {
        val padding = "这是一段用于超过四百字符阈值触发增量切分扫描的前导或内部正文内容。".repeat(12)
        val longDoc = """
            前导段落：$padding

            <details>
            <summary>长折叠报告</summary>

            第一段：$padding

            第二段：$padding
            </details>

            尾部段落
        """.trimIndent()

        assertTrue(longDoc.length > 400)
        val splitIdx = MarkdownParser.findLastSafeBlankSplit(longDoc)
        assertTrue("Safe split should land after </details>, before 尾部段落", splitIdx > longDoc.indexOf("</details>"))

        val blocks = MarkdownParser.parse(longDoc, cacheResult = false)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        val details = blocks[1] as MarkdownBlock.Details
        assertEquals("长折叠报告", details.summary)
        assertTrue(details.content.contains("第一段："))
        assertTrue(details.content.contains("第二段："))
        assertEquals("尾部段落", (blocks[2] as MarkdownBlock.Paragraph).text)
    }

    @Test
    fun plainTextBigBangAndOrphanHtmlFallbackWorkConsistently() {
        val md = """
            <details>
            <summary>**配置**说明</summary>

            内部正文
            </details>

            <details>
            无标题正文
            </details>
        """.trimIndent()

        val plain = MarkdownPlainText.convert(md)
        assertTrue(plain.contains("▸ 配置说明\n内部正文"))
        assertTrue(plain.contains("▸ 详情\n无标题正文"))

        val bigBang = BigBangTokenizer.build(plainText = "", markdownContent = md)
        assertTrue(bigBang.fullText.contains("配置说明"))
        assertTrue(bigBang.fullText.contains("内部正文"))
        assertTrue(bigBang.fullText.contains("无标题正文"))

        // Orphaned tags outside a valid <details> block are cleaned up, while inline code is protected
        val orphan = "<details>孤立<summary>标题</summary>残余</summary></details> 与 `<details>`"
        val cleaned = replaceHtmlBreaks(orphan)
        assertTrue(cleaned.contains("**▸ 标题**"))
        assertFalse(cleaned.contains("</summary>"))
        assertTrue(cleaned.contains("`<details>`"))
    }

    @Test
    fun detailsStateStorePreservesToggleStateAcrossKeys() {
        assertNull(MarkdownDetailsStateStore.state("c1|m1|block-0"))
        MarkdownDetailsStateStore.setState("c1|m1|block-0", true)
        MarkdownDetailsStateStore.setState("c1|m1|block-0/block-1", false)

        assertEquals(true, MarkdownDetailsStateStore.state("c1|m1|block-0"))
        assertEquals(false, MarkdownDetailsStateStore.state("c1|m1|block-0/block-1"))
        assertNull(MarkdownDetailsStateStore.state("c1|m2|block-0"))
    }

    @Test
    fun parsesMultilineNestedDetailsAndPreventsStreamingSplitInsideIt() {
        val padding = "详细日志数据 ".repeat(40)
        val markdown = """
            前导说明

            <details>
            <summary>外层折叠</summary>

            外层正文

            <details
                class="nested"
                data-expr="a > b"
                open>
            <summary>内层多行开标签</summary>

            内层段落一：$padding

            内层段落二：$padding
            </details>

            外层尾部正文
            </details>

            后置段落
        """.trimIndent()

        val splitIdx = MarkdownParser.findLastSafeBlankSplit(markdown)
        assertTrue(
            "Safe split must not split inside outer <details> containing multiline nested <details>",
            splitIdx > markdown.lastIndexOf("</details>")
        )

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(3, blocks.size)
        val outer = blocks[1] as MarkdownBlock.Details
        assertEquals("外层折叠", outer.summary)
        assertTrue(outer.isClosed)
        assertTrue(
            "Outer details must retain trailing content after inner </details>",
            outer.content.contains("外层尾部正文")
        )
        assertEquals("后置段落", (blocks[2] as MarkdownBlock.Paragraph).text)

        val innerBlocks = MarkdownParser.parse(outer.content, cacheResult = false)
        val inner = innerBlocks.filterIsInstance<MarkdownBlock.Details>().single()
        assertEquals("内层多行开标签", inner.summary)
        assertTrue("Multiline nested <details\\n open> must preserve open=true", inner.isOpen)
        assertTrue(inner.content.contains("内层段落一："))
        assertTrue(inner.content.contains("内层段落二："))
    }
}
