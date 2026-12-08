package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownParserRewindTest {

    @Test
    fun singleLineOuterPipePreservesFollowingLine() {
        val markdown = """
            |x| + |y| = |z|
            这一行不能被吞掉
            第三行还能看见
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(1, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        assertEquals(
            "|x| + |y| = |z|\n这一行不能被吞掉\n第三行还能看见",
            (blocks[0] as MarkdownBlock.Paragraph).text
        )
    }

    @Test
    fun singleLineOuterPipeBeforeCodeFenceDoesNotInvertLayout() {
        val markdown = """
            | Note |
            ```kotlin
            val ok = true
            ```
            紧跟代码块后的普通正文
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        assertEquals("| Note |", (blocks[0] as MarkdownBlock.Paragraph).text)

        assertTrue(blocks[1] is MarkdownBlock.CodeBlock)
        val code = blocks[1] as MarkdownBlock.CodeBlock
        assertEquals("kotlin", code.lang)
        assertEquals("val ok = true", code.code)
        assertTrue(code.isClosed)

        assertTrue(blocks[2] is MarkdownBlock.Paragraph)
        assertEquals("紧跟代码块后的普通正文", (blocks[2] as MarkdownBlock.Paragraph).text)
    }

    @Test
    fun bareSinglePipePreservesFollowingLine() {
        val markdown = "|\n下一行不能丢\n第三行"
        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(1, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        assertEquals("|\n下一行不能丢\n第三行", (blocks[0] as MarkdownBlock.Paragraph).text)
    }

    @Test
    fun validOuterPipeAndPipelessTablesRemainUnchanged() {
        val markdown = """
            | 模块 | 修复项 | 状态 |
            | :--- | :---: | ---: |
            | Table 块 | 单行回退 | OK |

            Col A | Col B
            --- | ---
            正常 | 通过
        """.trimIndent()

        val blocks = MarkdownParser.parse(markdown, cacheResult = false)
        assertEquals(2, blocks.size)

        assertTrue(blocks[0] is MarkdownBlock.Table)
        val t1 = blocks[0] as MarkdownBlock.Table
        assertEquals(listOf("模块", "修复项", "状态"), t1.headers)
        assertEquals(listOf(listOf("Table 块", "单行回退", "OK")), t1.rows)
        assertEquals(
            listOf(TableColumnAlignment.LEADING, TableColumnAlignment.CENTER, TableColumnAlignment.TRAILING),
            t1.alignments
        )

        assertTrue(blocks[1] is MarkdownBlock.Table)
        val t2 = blocks[1] as MarkdownBlock.Table
        assertEquals(listOf("Col A", "Col B"), t2.headers)
        assertEquals(listOf(listOf("正常", "通过")), t2.rows)
    }
}
