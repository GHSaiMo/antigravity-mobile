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

    @Test
    fun markdownImagesWithSpacesTitlesParensAndCarouselParseCleanly() {
        val winPath = "/C:/Users/alice/AppData/Roaming/AGY Lab/gemini/agy-lab/brain/id-1/demo.png"
        val standalone = MarkdownParser.parse("![示例截图]($winPath)")
        assertEquals(1, standalone.size)
        val img = standalone[0] as MarkdownBlock.Image
        assertEquals("示例截图", img.alt)
        assertEquals(winPath, img.url)

        val bareDrive = MarkdownParser.parse("""![bare](C:/Users/John's PC/AGY Lab/demo (1).png "Title (v1)")""")
        assertEquals(1, bareDrive.size)
        val bareImg = bareDrive[0] as MarkdownBlock.Image
        assertEquals("bare", bareImg.alt)
        assertEquals("C:/Users/John's PC/AGY Lab/demo (1).png", bareImg.url)

        val angle = MarkdownParser.parse("""![angle](</C:/Users/alice/AGY Lab/pic (unclosed.png> "Caption")""")
        assertEquals(1, angle.size)
        assertEquals("/C:/Users/alice/AGY Lab/pic (unclosed.png", (angle[0] as MarkdownBlock.Image).url)

        val linked = MarkdownParser.parse("""[![预览](/C:/AGY Lab/thumb.png "t")](/C:/AGY Lab/full (1).png "full")""")
        assertEquals(1, linked.size)
        val linkedImg = linked[0] as MarkdownBlock.Image
        assertEquals("预览", linkedImg.alt)
        assertEquals("/C:/AGY Lab/full (1).png", linkedImg.url)

        val multiLine = MarkdownParser.parse("""![图1](/C:/AGY Lab/1.png "a") 文字 ![图2](/C:/AGY Lab/2.png "b")""")
        val extractedUrls = multiLine.filterIsInstance<MarkdownBlock.Image>().map { it.url }
        assertEquals(listOf("/C:/AGY Lab/1.png", "/C:/AGY Lab/2.png"), extractedUrls)
        assertEquals(listOf("文字"), multiLine.filterIsInstance<MarkdownBlock.Paragraph>().map { it.text })

        val carouselMd = """
            ````carousel
            ![第一张](/C:/Users/alice/AppData/Roaming/AGY Lab/brain/1/slide 1.png)
            <!-- slide -->
            ![第二张](</C:/Users/alice/AppData/Roaming/AGY Lab/brain/1/slide (2).png> "Slide 2")
            ````
        """.trimIndent()
        val carouselBlocks = MarkdownParser.parse(carouselMd)
        assertEquals(1, carouselBlocks.size)
        val carousel = carouselBlocks[0] as MarkdownBlock.Carousel
        assertEquals(2, carousel.slides.size)
        val slide1Blocks = MarkdownParser.parse(carousel.slides[0].content)
        val slide2Blocks = MarkdownParser.parse(carousel.slides[1].content)
        assertEquals(
            "/C:/Users/alice/AppData/Roaming/AGY Lab/brain/1/slide 1.png",
            (slide1Blocks[0] as MarkdownBlock.Image).url
        )
        assertEquals(
            "/C:/Users/alice/AppData/Roaming/AGY Lab/brain/1/slide (2).png",
            (slide2Blocks[0] as MarkdownBlock.Image).url
        )

        // Inline code spans and broken cross-line image syntax must NOT be parsed as images.
        val inlineCode = MarkdownParser.parse("Use `![code](/C:/AGY Lab/demo.png)` literally")
        assertTrue(inlineCode.none { it is MarkdownBlock.Image })

        val crossLine = MarkdownParser.parse("![broken](/C:/AGY Lab/a.png\nsecond line)")
        assertTrue(crossLine.none { it is MarkdownBlock.Image })
    }
}
