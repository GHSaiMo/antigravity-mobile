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
    fun `adjacent inline code spans and file-icon code references behave independently`() {
        val data = buildRichTextRenderData(
            rawText = "对比 `foo` `bar` 与 `MarkdownRichText.kt`。",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        val pills = annotated.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, annotated.length)
        // Only `foo` and `bar` get neutral pills; `MarkdownRichText.kt` renders as a blue file-icon reference.
        assertEquals(2, pills.size)
        assertEquals("foo", annotated.text.substring(pills[0].start, pills[0].end))
        assertEquals("bar", annotated.text.substring(pills[1].start, pills[1].end))
        assertTrue(pills[1].start - pills[0].end >= 3)
        assertTrue(data.inlineContent.keys.any { it.startsWith("icon_") })
    }

    @Test
    fun `MarkdownPlainText remains unaffected by visual inline code spacers`() {
        assertEquals(
            "浏览文件 (ST_FILE_EXPLORER) & 字体管理 (ST_FONTS)",
            MarkdownPlainText.inline("浏览文件 (`ST_FILE_EXPLORER`) & 字体管理 (`ST_FONTS`)")
        )
    }
}
