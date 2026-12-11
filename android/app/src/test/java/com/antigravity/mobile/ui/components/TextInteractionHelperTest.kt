package com.antigravity.mobile.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.theme.LightAppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TextInteractionHelperTest {

    @Test
    fun `isSafeExternalHttpUrl accepts valid http and https hosts and rejects unsafe schemes or malformed urls`() {
        assertTrue(isSafeExternalHttpUrl("https://github.com/GHSaiMo/antigravity-mobile/pull/124"))
        assertTrue(isSafeExternalHttpUrl("http://10.0.0.152:3000/app"))
        assertTrue(isSafeExternalHttpUrl("http://localhost:8080/health"))
        assertTrue(isSafeExternalHttpUrl("http://[::1]:3000/status"))
        assertTrue(isSafeExternalHttpUrl("HTTP://EXAMPLE.COM/path?a=1#sec"))
        assertTrue(isSafeExternalHttpUrl("https://en.wikipedia.org/wiki/Swift_(programming_language)"))

        assertFalse(isSafeExternalHttpUrl("javascript:alert(1)"))
        assertFalse(isSafeExternalHttpUrl("JAVASCRIPT:void(0)"))
        assertFalse(isSafeExternalHttpUrl("data:text/html,<script>alert(1)</script>"))
        assertFalse(isSafeExternalHttpUrl("intent://scan/#Intent;scheme=zxing;end"))
        assertFalse(isSafeExternalHttpUrl("file:///etc/passwd"))
        assertFalse(isSafeExternalHttpUrl("sidecar://swarm/board"))
        assertFalse(isSafeExternalHttpUrl("mailto:user@example.com"))
        assertFalse(isSafeExternalHttpUrl(""))
        assertFalse(isSafeExternalHttpUrl("https://"))
        assertFalse(isSafeExternalHttpUrl("http:///no-host"))
        assertFalse(isSafeExternalHttpUrl("http://example.com:0"))
        assertFalse(isSafeExternalHttpUrl("http://example.com:70000"))
        assertFalse(isSafeExternalHttpUrl("http://example.com:PORT"))
        assertFalse(isSafeExternalHttpUrl("https://apple.com\\@evil.example.com/login"))
        assertFalse(isSafeExternalHttpUrl("https://example.com/line\nbreak"))
        assertFalse(isSafeExternalHttpUrl("https://example.com/with space"))
    }

    @Test
    fun `extractDisplayHost strips userinfo and default ports and stays Turkish-locale safe`() {
        assertEquals("github.com", extractDisplayHost("https://github.com/GHSaiMo/antigravity-mobile/pull/124"))
        assertEquals("example.com", extractDisplayHost("https://EXAMPLE.COM:443/docs"))
        assertEquals("example.com", extractDisplayHost("http://Example.com:80/index.html"))
        assertEquals("10.0.0.152:3000", extractDisplayHost("http://10.0.0.152:3000/dashboard"))
        assertEquals("[::1]:8080", extractDisplayHost("http://[::1]:8080/api"))
        // Anti-phishing: always show real destination host after '@'
        assertEquals("evil.example.org", extractDisplayHost("https://github.com@evil.example.org/login"))

        val prevLocale = Locale.getDefault()
        try {
            Locale.setDefault(Locale.forLanguageTag("tr-TR"))
            assertEquals("api.instagram.com", extractDisplayHost("https://API.INSTAGRAM.COM/v1"))
        } finally {
            Locale.setDefault(prevLocale)
        }
    }

    @Test
    fun `shouldOfferCopyLabel only offers copy when label differs meaningfully from url`() {
        val url = "https://github.com/GHSaiMo/antigravity-mobile/pull/124"
        assertTrue(shouldOfferCopyLabel(url, "PR #124 构建记录"))
        assertFalse(shouldOfferCopyLabel(url, null))
        assertFalse(shouldOfferCopyLabel(url, "   "))
        assertFalse(shouldOfferCopyLabel(url, url))
        assertFalse(shouldOfferCopyLabel(url, url.uppercase(Locale.ROOT)))
        assertFalse(shouldOfferCopyLabel("https://example.com", "https://example.com/"))
        assertFalse(shouldOfferCopyLabel("http://10.0.0.152", "Http://10.0.0.152"))
    }

    @Test
    fun `highlight syntax and HTML mark attach INLINE_HIGHLIGHT annotation with amber background`() {
        val lightData = buildRichTextRenderData(
            rawText = "本次重点：==仅外部 http(s) 链接弹出菜单==，以及 <mark>timeout=30s</mark>。",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val lightAnnotated = lightData.annotatedString
        val lightHighlights = lightAnnotated.getStringAnnotations(
            INLINE_HIGHLIGHT_ANNOTATION_TAG,
            0,
            lightAnnotated.length
        )
        assertEquals(2, lightHighlights.size)
        assertEquals(
            "仅外部 http(s) 链接弹出菜单",
            extractAnnotatedCopyText(lightAnnotated, lightHighlights[0].start, lightHighlights[0].end)
        )
        assertEquals(
            "timeout=30s",
            extractAnnotatedCopyText(lightAnnotated, lightHighlights[1].start, lightHighlights[1].end)
        )
        assertTrue(
            lightAnnotated.spanStyles.any {
                it.start == lightHighlights[0].start &&
                    it.end == lightHighlights[0].end &&
                    it.item.background == Color(0x52FFD60A)
            }
        )

        val darkData = buildRichTextRenderData(
            rawText = "检查 ==direct / play 双变体零权限泄漏==",
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val darkAnnotated = darkData.annotatedString
        val darkHighlights = darkAnnotated.getStringAnnotations(
            INLINE_HIGHLIGHT_ANNOTATION_TAG,
            0,
            darkAnnotated.length
        )
        assertEquals(1, darkHighlights.size)
        assertTrue(
            darkAnnotated.spanStyles.any {
                it.start == darkHighlights[0].start &&
                    it.end == darkHighlights[0].end &&
                    it.item.background == Color(0x3DFFD60A)
            }
        )
    }

    @Test
    fun `equality operators in prose and equals inside inline code do not trigger highlight annotations`() {
        val data = buildRichTextRenderData(
            rawText = "条件 a == b && c == d 与代码 `==not highlight==` 及 `git status --json`",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        )
        val annotated = data.annotatedString
        val highlights = annotated.getStringAnnotations(INLINE_HIGHLIGHT_ANNOTATION_TAG, 0, annotated.length)
        assertTrue("Prose == and backtick == must not create highlight spans", highlights.isEmpty())

        val codes = annotated.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, annotated.length)
        assertEquals(2, codes.size)
        assertEquals("==not highlight==", extractAnnotatedCopyText(annotated, codes[0].start, codes[0].end))
        assertEquals("git status --json", extractAnnotatedCopyText(annotated, codes[1].start, codes[1].end))
        assertFalse(extractAnnotatedCopyText(annotated, codes[1].start, codes[1].end).endsWith("\n"))
        assertTrue(
            annotated.spanStyles
                .filter { it.start == codes[0].start && it.end == codes[0].end }
                .all { it.item.background == Color.Unspecified }
        )
    }

    @Test
    fun `nested link over code or highlight preserves URL annotation priority`() {
        val codeLink = buildRichTextRenderData(
            rawText = "查看 [`compileReleaseKotlin`](https://example.com/ci)",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        val codeLinkUrls = codeLink.getStringAnnotations("URL", 0, codeLink.length)
        assertEquals(1, codeLinkUrls.size)
        assertEquals("https://example.com/ci", codeLinkUrls[0].item)
        assertEquals("compileReleaseKotlin", codeLink.text.substring(codeLinkUrls[0].start, codeLinkUrls[0].end))
        assertTrue(codeLink.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, codeLink.length).isEmpty())

        val highlightedLink = buildRichTextRenderData(
            rawText = "==[PR #124](https://github.com/GHSaiMo/antigravity-mobile/pull/124)==",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        val linkOffset = highlightedLink.text.indexOf("PR #124")
        assertTrue(linkOffset >= 0)
        val urlAtOffset = highlightedLink.getStringAnnotations("URL", linkOffset, linkOffset)
        assertEquals(1, urlAtOffset.size)
        assertEquals("https://github.com/GHSaiMo/antigravity-mobile/pull/124", urlAtOffset[0].item)
        assertTrue(
            highlightedLink.spanStyles.any {
                it.start == urlAtOffset[0].start &&
                    it.end == urlAtOffset[0].end &&
                    it.item.background == Color(0x52FFD60A)
            }
        )
    }

    @Test
    fun `highlighted bare URLs and HTML mark with equals preserve links and never leak delimiters`() {
        val mdBareUrl = buildRichTextRenderData(
            rawText = "查看 ==https://example.com/docs== 与 ==https://example.com/a?x=1==.",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        assertFalse("Highlighted bare URL must not leak ==", mdBareUrl.text.contains("=="))
        val mdUrls = mdBareUrl.getStringAnnotations("URL", 0, mdBareUrl.length).map { it.item }
        assertEquals(listOf("https://example.com/docs", "https://example.com/a?x=1"), mdUrls)
        assertEquals(2, mdBareUrl.getStringAnnotations(INLINE_HIGHLIGHT_ANNOTATION_TAG, 0, mdBareUrl.length).size)

        val base64Url = buildRichTextRenderData(
            rawText = "Check https://example.com/api?token=YWJj== now",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        val b64Urls = base64Url.getStringAnnotations("URL", 0, base64Url.length).map { it.item }
        assertEquals(listOf("https://example.com/api?token=YWJj=="), b64Urls)

        val markEdge = buildRichTextRenderData(
            rawText = "表达式 <mark>a == b</mark>、<mark>flag=</mark>、x=<mark>1</mark> 与 <mark>https://example.com/m</mark>",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        val markHighlights = markEdge.getStringAnnotations(INLINE_HIGHLIGHT_ANNOTATION_TAG, 0, markEdge.length)
        assertEquals(4, markHighlights.size)
        assertEquals("a == b", extractAnnotatedCopyText(markEdge, markHighlights[0].start, markHighlights[0].end))
        assertEquals("flag=", extractAnnotatedCopyText(markEdge, markHighlights[1].start, markHighlights[1].end))
        assertEquals("1", extractAnnotatedCopyText(markEdge, markHighlights[2].start, markHighlights[2].end))
        assertEquals("https://example.com/m", extractAnnotatedCopyText(markEdge, markHighlights[3].start, markHighlights[3].end))
        assertEquals(listOf("https://example.com/m"), markEdge.getStringAnnotations("URL", 0, markEdge.length).map { it.item })
        assertEquals(
            "表达式 a == b、flag=、x=1",
            MarkdownPlainText.inline("表达式 <mark>a == b</mark>、<mark>flag=</mark>、x=<mark>1</mark>")
        )

        val localPathInHighlight = buildRichTextRenderData(
            rawText = "查看 ==/Users/demo/README.md== 与 <mark>/Users/demo/notes.md</mark>",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        assertFalse(localPathInHighlight.text.contains("=="))
        assertEquals(
            listOf("file:///Users/demo/README.md", "file:///Users/demo/notes.md"),
            localPathInHighlight.getStringAnnotations("URL", 0, localPathInHighlight.length).map { it.item }
        )
    }

    @Test
    fun `highlight wrapping inline code copies clean text without synthetic spacers or NBSP`() {
        val data = buildRichTextRenderData(
            rawText = "==检查 (`foo`)== 与 ==运行 `git status` 检查==",
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
        val highlights = data.getStringAnnotations(INLINE_HIGHLIGHT_ANNOTATION_TAG, 0, data.length)
        assertEquals(2, highlights.size)
        assertEquals("检查 (foo)", extractAnnotatedCopyText(data, highlights[0].start, highlights[0].end))
        assertEquals("运行 git status 检查", extractAnnotatedCopyText(data, highlights[1].start, highlights[1].end))

        val codes = data.getStringAnnotations(INLINE_CODE_ANNOTATION_TAG, 0, data.length)
        assertEquals(2, codes.size)
        assertEquals("foo", extractAnnotatedCopyText(data, codes[0].start, codes[0].end))
        assertEquals("git status", extractAnnotatedCopyText(data, codes[1].start, codes[1].end))
    }

    @Test
    fun `isSafeExternalHttpUrl rejects bidi spoofing and non-ASCII control characters`() {
        assertFalse(isSafeExternalHttpUrl("https://example.com/\u202Eevil.com"))
        assertFalse(isSafeExternalHttpUrl("https://example.com/\u200Fpath"))
        assertFalse(isSafeExternalHttpUrl("https://example.com/\u0085path"))
    }

    @Test
    fun `MarkdownPlainText and compact preview strip highlight markers cleanly`() {
        assertEquals(
            "重点：核心结论 与 补充说明",
            MarkdownPlainText.inline("重点：==核心结论== 与 <mark>补充说明</mark>")
        )
        val compact = buildCompactMarkdownPreview("检查 ==核心结论== 与 <mark>补充</mark>", DarkAppColors, 12.sp)
        assertEquals("检查 核心结论 与 补充", compact.text)
        assertFalse(compact.text.contains("=="))
        assertFalse(compact.text.contains("<mark>"))

        val truncatedHighlight = buildCompactMarkdownPreview("检查 ==这是一段被截断的高亮…", DarkAppColors, 12.sp)
        assertEquals("检查 这是一段被截断的高亮…", truncatedHighlight.text)
        assertFalse(truncatedHighlight.text.contains("=="))

        val truncatedEquality = buildCompactMarkdownPreview("条件 a == b && c == d…", DarkAppColors, 12.sp)
        assertEquals("条件 a == b && c == d…", truncatedEquality.text)
    }

    @Test
    fun `text interaction i18n keys resolve cleanly without CJK leakage across locales`() {
        val prevLocale = Locale.getDefault()
        val cjkRegex = Regex("""[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff]""")
        val keys = listOf("打开链接", "复制链接", "复制文字", "已复制代码", "已复制链接", "已复制高亮文本", "已复制文字", "取消")
        val nonCjkLocales = listOf("ar", "de", "en", "es", "fr", "he", "id", "it", "ko", "ms", "pl", "pt-BR", "ru", "th", "tr", "uk", "vi")
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Open Link", "打开链接".loc)
            assertEquals("Copy Text", "复制文字".loc)
            assertEquals("Highlighted text copied", "已复制高亮文本".loc)
            assertEquals("Text copied", "已复制文字".loc)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("開啟連結", "打开链接".loc)
            assertEquals("複製文字", "复制文字".loc)
            assertEquals("已複製醒目文字", "已复制高亮文本".loc)

            for (pref in nonCjkLocales) {
                L10n.setLanguagePreference(pref)
                for (key in keys) {
                    val localized = key.loc
                    assertTrue("Blank translation for $pref/$key", localized.isNotBlank())
                    assertFalse("CJK leak for $pref/$key -> $localized", cjkRegex.containsMatchIn(localized))
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }
}
