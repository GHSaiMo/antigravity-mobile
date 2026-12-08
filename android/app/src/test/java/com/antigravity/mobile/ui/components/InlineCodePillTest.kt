package com.antigravity.mobile.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.theme.LightAppColors
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class InlineCodePillTest {

    @Test
    fun `inline code spans carry pure text without inner NBSP and omit legacy SpanStyle background`() {
        val data = buildRichTextRenderData(
            rawText = "浏览文件 (`ST_FILE_EXPLORER`) & 字体管理 (`ST_FONTS`)",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        val pills = annotated.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, annotated.length)
        assertEquals(2, pills.size)

        val firstText = annotated.text.substring(pills[0].start, pills[0].end)
        val secondText = annotated.text.substring(pills[1].start, pills[1].end)
        assertEquals("ST_FILE_EXPLORER", firstText)
        assertEquals("ST_FONTS", secondText)
        assertFalse(firstText.contains('\u00A0'))
        assertFalse(secondText.contains('\u00A0'))

        // Surrounding parentheses keep non-breaking outer spacers so '(' and ')' stay glued to the pill.
        assertEquals('\u00A0', annotated.text[pills[0].start - 1])
        assertEquals('(', annotated.text[pills[0].start - 2])
        assertEquals('\u00A0', annotated.text[pills[0].end])
        assertEquals(')', annotated.text[pills[0].end + 1])

        // Legacy sharp SpanStyle.background must be unset (Color.Unspecified) for pill spans.
        val codeStyles = annotated.spanStyles.filter {
            it.start == pills[0].start && it.end == pills[0].end
        }
        assertEquals(1, codeStyles.size)
        assertEquals(FontFamily.Monospace, codeStyles[0].item.fontFamily)
        assertEquals(Color.Unspecified, codeStyles[0].item.background)
    }

    @Test
    fun `CJK adjacent inline code and bold-wrapped inline code receive breakable outer gaps`() {
        val data = buildRichTextRenderData(
            rawText = "检测到`LOCAL_GATEWAY_URL`变更并启用**`INLINE_CODE_PILL`**配置",
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        val pills = annotated.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, annotated.length)
        assertEquals(2, pills.size)

        assertEquals("LOCAL_GATEWAY_URL", annotated.text.substring(pills[0].start, pills[0].end))
        assertEquals("INLINE_CODE_PILL", annotated.text.substring(pills[1].start, pills[1].end))

        // Both CJK-adjacent spans use breakable ASCII spaces outside the pill (not NBSP),
        // including when wrapped inside **...**.
        assertEquals(' ', annotated.text[pills[0].start - 1])
        assertEquals(' ', annotated.text[pills[0].end])
        assertEquals(' ', annotated.text[pills[1].start - 1])
        assertEquals(' ', annotated.text[pills[1].end])

        val boldCodeStyle = annotated.spanStyles.first {
            it.start == pills[1].start && it.end == pills[1].end
        }
        assertEquals(FontWeight.Bold, boldCodeStyle.item.fontWeight)
    }

    @Test
    fun `bare inline code filenames render as regular pills without fake clickable link styling`() {
        val data = buildRichTextRenderData(
            rawText = "对比 `foo` `08_GoogleOne.png` 与 `MarkdownRichText.kt`。",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        val pills = annotated.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, annotated.length)
        // Bare backtick filenames without link targets must stay regular inline code pills (no fake blue icon link).
        assertEquals(3, pills.size)
        assertEquals("foo", annotated.text.substring(pills[0].start, pills[0].end))
        assertEquals("08_GoogleOne.png", annotated.text.substring(pills[1].start, pills[1].end))
        assertEquals("MarkdownRichText.kt", annotated.text.substring(pills[2].start, pills[2].end))
        assertTrue(pills[1].start - pills[0].end >= 3)
        assertFalse(data.inlineContent.keys.any { it.startsWith("icon_") })
        assertTrue(annotated.getStringAnnotations("URL", 0, annotated.length).isEmpty())
    }

    @Test
    fun `real markdown file links attach icon and cover icon placeholder inside URL tap annotation`() {
        val data = buildRichTextRenderData(
            rawText = "查看 [08_GoogleOne.png](images/08_GoogleOne.png)",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        assertTrue(data.inlineContent.keys.any { it.startsWith("icon_file_icon_image_") })
        val urls = annotated.getStringAnnotations("URL", 0, annotated.length)
        assertEquals(1, urls.size)
        assertEquals("images/08_GoogleOne.png", urls[0].item)
        // URL annotation must cover the leading inline icon placeholder + thin space as well as the text label.
        val labelStart = annotated.text.indexOf("08_GoogleOne.png")
        assertTrue("Expected URL annotation to start before label (covering leading icon)", urls[0].start < labelStart)
        assertEquals(labelStart + "08_GoogleOne.png".length, urls[0].end)
    }

    @Test
    fun `MarkdownPlainText remains unaffected by visual inline code spacers`() {
        assertEquals(
            "浏览文件 (ST_FILE_EXPLORER) & 字体管理 (ST_FONTS)",
            MarkdownPlainText.inline("浏览文件 (`ST_FILE_EXPLORER`) & 字体管理 (`ST_FONTS`)")
        )
    }
}
