package com.antigravity.mobile.ui.components

import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class MarkdownLinkAccessibilityTest {

    private val allLanguagePrefs = listOf(
        "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es",
        "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
    )

    private val adSkipperKeywords = listOf(
        "跳过", "略過", "skip", "スキップ", "건너뛰", "关闭", "close", "广告"
    )

    private fun renderAnnotated(markdown: String): AnnotatedString {
        return buildRichTextRenderData(
            rawText = markdown,
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal
        ).annotatedString
    }

    @Test
    fun extractActionableRichTextLinks_includesDocumentLinksAndRequiresPlanClick() {
        val annotated = renderAnnotated(
            "请查看 [设计文档.md](file:///Users/dev/docs/%E8%AE%BE%E8%AE%A1%E6%96%87%E6%A1%A3.md) 获取完整说明"
        )

        val linksWithHandler = extractActionableRichTextLinks(annotated, hasPlanClick = true)
        assertEquals(1, linksWithHandler.size)
        assertEquals("file:///Users/dev/docs/%E8%AE%BE%E8%AE%A1%E6%96%87%E6%A1%A3.md", linksWithHandler[0].url)
        assertEquals("设计文档.md", linksWithHandler[0].displayLabel)
        assertFalse(linksWithHandler[0].isExternalWeb)

        val linksWithoutHandler = extractActionableRichTextLinks(annotated, hasPlanClick = false)
        assertTrue(linksWithoutHandler.isEmpty())
    }

    @Test
    fun extractActionableRichTextLinks_supportsBareLocalPathsAndWindowsDocumentPaths() {
        val posixAnnotated = renderAnnotated("报告已保存到 /Users/dev/reports/summary.pdf")
        val posixLinks = extractActionableRichTextLinks(posixAnnotated, hasPlanClick = true)
        assertEquals(1, posixLinks.size)
        assertEquals("file:///Users/dev/reports/summary.pdf", posixLinks[0].url)
        assertTrue(posixLinks[0].displayLabel.contains("summary.pdf"))

        val winAnnotated = renderAnnotated("查看 [README.md](file:///D:/work/README.md)")
        val winLinks = extractActionableRichTextLinks(winAnnotated, hasPlanClick = true)
        assertEquals(1, winLinks.size)
        assertEquals("file:///D:/work/README.md", winLinks[0].url)
        assertEquals("README.md", winLinks[0].displayLabel)
    }

    @Test
    fun extractActionableRichTextLinks_excludesScriptsExecutablesAndUnsafeSchemes() {
        val scriptAnnotated = renderAnnotated(
            "参考 [Main.kt](file:///Users/dev/Main.kt)、[run.sh](file:///Users/dev/run.sh)、[payload.dll](file:///Users/dev/payload.dll)、[install.vbs](file:///Users/dev/install.vbs) 以及 [Main.kt 说明](file:///Users/dev/guide.md)"
        )
        val scriptLinks = extractActionableRichTextLinks(scriptAnnotated, hasPlanClick = true)
        assertEquals(1, scriptLinks.size)
        assertEquals("file:///Users/dev/guide.md", scriptLinks[0].url)
        assertEquals("Main.kt 说明", scriptLinks[0].displayLabel)

        val unsafeAnnotated = buildAnnotatedString {
            val start = length
            append("Click")
            addStringAnnotation(tag = "URL", annotation = "javascript:alert(1)", start = start, end = length)
            addStringAnnotation(tag = "URL_TITLE", annotation = "Click", start = start, end = length)
        }
        assertTrue(extractActionableRichTextLinks(unsafeAnnotated, hasPlanClick = true).isEmpty())
    }

    @Test
    fun extractActionableRichTextLinks_handlesGatewayRawDocumentAndBlocksGatewayScript() {
        val annotated = renderAnnotated(
            "下载 [报告.pdf](https://127.0.0.1:58900/api/v1/files/raw?uri=file:///Users/dev/report.pdf) 或 [脚本](https://127.0.0.1:58900/api/v1/files/raw?uri=file:///Users/dev/run.sh)"
        )
        val links = extractActionableRichTextLinks(annotated, hasPlanClick = true)
        assertEquals(1, links.size)
        assertEquals("https://127.0.0.1:58900/api/v1/files/raw?uri=file:///Users/dev/report.pdf", links[0].url)
        assertEquals("报告.pdf", links[0].displayLabel)
        assertFalse(links[0].isExternalWeb)
    }

    @Test
    fun extractActionableRichTextLinks_preservesLiteralPlusInTitleAndPercentEncodedPath() {
        val annotated = renderAnnotated("查看 [C++ 指南](file:///Users/dev/docs/C%2B%2B%20Guide.md)")
        val links = extractActionableRichTextLinks(annotated, hasPlanClick = true)
        assertEquals(1, links.size)
        assertEquals("C++ 指南", links[0].displayLabel)

        val noTitleAnnotated = buildAnnotatedString {
            val start = length
            append("C++ Guide.md")
            addStringAnnotation(
                tag = "URL",
                annotation = "file:///Users/dev/docs/C%2B%2B%20Guide.md",
                start = start,
                end = length
            )
        }
        val noTitleLinks = extractActionableRichTextLinks(noTitleAnnotated, hasPlanClick = true)
        assertEquals(1, noTitleLinks.size)
        assertEquals("C++ Guide.md", noTitleLinks[0].displayLabel)
    }

    @Test
    fun extractActionableRichTextLinks_preservesOrderDeduplicatesUrlsAndHandlesExternalWeb() {
        val annotated = renderAnnotated(
            "详见 [需求.md](file:///Users/dev/req.md)、[官方文档](https://multigravity.app/docs) 以及重复链接 [需求副本](file:///Users/dev/req.md)"
        )
        val links = extractActionableRichTextLinks(annotated, hasPlanClick = true)
        assertEquals(2, links.size)
        assertEquals("file:///Users/dev/req.md", links[0].url)
        assertEquals("需求.md", links[0].displayLabel)
        assertEquals("https://multigravity.app/docs", links[1].url)
        assertEquals("官方文档", links[1].displayLabel)
        assertTrue(links[1].isExternalWeb)

        // External web links remain actionable even when hasPlanClick is false.
        val externalOnly = extractActionableRichTextLinks(annotated, hasPlanClick = false)
        assertEquals(1, externalOnly.size)
        assertEquals("https://multigravity.app/docs", externalOnly[0].url)
    }

    @Test
    fun extractActionableRichTextLinks_validatesSidecarFallbackPerUrl() {
        val annotated = renderAnnotated(
            "跳转到 [子会话](conversation://abc-123)、[面板](sidecar://swarm/board) 或 [非法](sidecar://../etc/passwd)"
        )
        val withPlan = extractActionableRichTextLinks(annotated, hasPlanClick = true)
        assertEquals(3, withPlan.size)

        val sidecarFallbackOnly = extractActionableRichTextLinks(
            annotated,
            hasPlanClick = false,
            canResolveSidecarFallback = { url ->
                buildSafeSidecarGatewayUrl("https://demo.multigravity.app", url) != null
            }
        )
        assertEquals(1, sidecarFallbackOnly.size)
        assertEquals("sidecar://swarm/board", sidecarFallbackOnly[0].url)
    }

    @Test
    fun extractActionableUserBubbleLinks_extractsSkillDefsAndSafeWebUrlsAndResolvesOffset() {
        val annotated = buildAnnotatedString {
            append("Run ")
            val sStart = length
            append("/deploy")
            addStringAnnotation(
                tag = SlashCommandTextRenderer.SKILL_DEF_ANNOTATION_TAG,
                annotation = "file:///Users/dev/.skills/deploy/SKILL.md\ndeploy",
                start = sStart,
                end = length
            )
            append(" with ")
            val wStart = length
            append("https://multigravity.app")
            addStringAnnotation(
                tag = SlashCommandTextRenderer.WEB_URL_ANNOTATION_TAG,
                annotation = "https://multigravity.app",
                start = wStart,
                end = length
            )
            append(" and ")
            val gwStart = length
            append("https://127.0.0.1:58900/api/v1/files/raw?uri=file:///a.pdf")
            addStringAnnotation(
                tag = SlashCommandTextRenderer.WEB_URL_ANNOTATION_TAG,
                annotation = "https://127.0.0.1:58900/api/v1/files/raw?uri=file:///a.pdf",
                start = gwStart,
                end = length
            )
            append(" bad ")
            val badStart = length
            append("javascript:void(0)")
            addStringAnnotation(
                tag = SlashCommandTextRenderer.WEB_URL_ANNOTATION_TAG,
                annotation = "javascript:void(0)",
                start = badStart,
                end = length
            )
        }

        val links = extractActionableUserBubbleLinks(annotated, hasPlanClick = true)
        assertEquals(3, links.size)
        assertEquals("file:///Users/dev/.skills/deploy/SKILL.md", links[0].url)
        assertEquals("deploy · SKILL.md", links[0].displayLabel)
        assertFalse(links[0].isExternalWeb)
        assertEquals("https://multigravity.app", links[1].url)
        assertTrue(links[1].isExternalWeb)
        assertEquals("https://127.0.0.1:58900/api/v1/files/raw?uri=file:///a.pdf", links[2].url)

        val skillAtOffset = resolveUserBubbleLinkAtOffset(annotated, offset = 5, hasPlanClick = true)
        assertNotNull(skillAtOffset)
        assertEquals("file:///Users/dev/.skills/deploy/SKILL.md", skillAtOffset?.url)
        assertNull(resolveUserBubbleLinkAtOffset(annotated, offset = 5, hasPlanClick = false))

        val withoutPlanClick = extractActionableUserBubbleLinks(annotated, hasPlanClick = false)
        assertEquals(2, withoutPlanClick.size)
        assertEquals("https://multigravity.app", withoutPlanClick[0].url)
    }

    @Test
    fun buildAccessibleLinkCustomActionEntries_capsUnderComposeLimitAndDisambiguatesDuplicates() {
        val manyLinks = (1..50).map { i ->
            RichTextAccessibleLink(
                url = "file:///Users/dev/docs/doc_$i.md",
                label = "doc_$i.md",
                decodedTitle = "doc_$i.md",
                displayLabel = "doc_$i.md",
                isExternalWeb = false,
                start = i * 10,
                end = i * 10 + 5
            )
        }
        val cappedEntries = buildAccessibleLinkCustomActionEntries(
            links = manyLinks,
            openPrefix = "打开",
            fallbackOpenLinkLabel = "打开链接",
            reservedLabels = setOf("更多操作")
        )
        assertEquals(MAX_DIRECT_LINK_CUSTOM_ACTIONS, cappedEntries.size)
        assertTrue("Total customActions including 'More actions' must stay <= 32", cappedEntries.size + 1 <= 32)
        assertEquals(cappedEntries.size, cappedEntries.map { it.label }.toSet().size)

        val duplicateLinks = listOf(
            RichTextAccessibleLink(
                url = "file:///Users/dev/a.md",
                label = "查看",
                decodedTitle = "查看",
                displayLabel = "查看",
                isExternalWeb = false,
                start = 0,
                end = 2
            ),
            RichTextAccessibleLink(
                url = "file:///Users/dev/b.md",
                label = "查看",
                decodedTitle = "查看",
                displayLabel = "查看",
                isExternalWeb = false,
                start = 5,
                end = 7
            ),
            RichTextAccessibleLink(
                url = "file:///Users/dev/c.md",
                label = "更多操作",
                decodedTitle = "更多操作",
                displayLabel = "更多操作",
                isExternalWeb = false,
                start = 10,
                end = 14
            ),
            RichTextAccessibleLink(
                url = "https://example.com/1",
                label = "更多操作",
                decodedTitle = "更多操作",
                displayLabel = "更多操作",
                isExternalWeb = true,
                start = 16,
                end = 20
            )
        )
        val disambiguated = buildAccessibleLinkCustomActionEntries(
            links = duplicateLinks,
            openPrefix = "",
            fallbackOpenLinkLabel = "打开链接",
            reservedLabels = setOf("更多操作")
        )
        assertEquals(4, disambiguated.size)
        val uniqueLabels = disambiguated.map { it.label }.toSet()
        assertEquals(4, uniqueLabels.size)
        assertFalse("Link custom action must never collide with reserved menu label", "更多操作" in uniqueLabels)
        assertTrue(disambiguated[0].label.contains("a.md"))
        assertTrue(disambiguated[1].label.contains("b.md"))
    }

    @Test
    fun hasAgentBubbleContextMenu_requiresNonBlankDisplayText() {
        assertFalse(hasAgentBubbleContextMenu(""))
        assertFalse(hasAgentBubbleContextMenu("   \n\t  "))
        assertTrue(hasAgentBubbleContextMenu("Summary ready"))
    }

    @Test
    fun formatRichTextLinkActionLabel_formatsDeduplicatesPrefixAndTruncates() {
        assertEquals(
            "打开 README.md",
            formatRichTextLinkActionLabel("打开", "打开链接", "README.md")
        )
        assertEquals(
            "打开说明文档",
            formatRichTextLinkActionLabel("打开", "打开链接", "打开说明文档")
        )
        assertEquals(
            "打开链接",
            formatRichTextLinkActionLabel("打开", "打开链接", "   \r\n  ")
        )
        val longName = "a".repeat(80)
        val formattedLong = formatRichTextLinkActionLabel("Open", "Open Link", longName)
        assertTrue(formattedLong.startsWith("Open "))
        assertTrue(formattedLong.endsWith("…"))
        assertTrue(formattedLong.length <= 70)
    }

    @Test
    fun resolveAccessibleLinkPickerSubtitle_disambiguatesDuplicateBasenamesAndSameHostUrls() {
        val uniqueDoc = RichTextAccessibleLink(
            url = "file:///Users/dev/a/README.md",
            label = "README.md",
            decodedTitle = "README.md",
            displayLabel = "README.md",
            isExternalWeb = false,
            start = 0,
            end = 9
        )
        assertNull(resolveAccessibleLinkPickerSubtitle(uniqueDoc, hasDuplicateDisplayLabel = false))
        assertEquals("a/README.md", resolveAccessibleLinkPickerSubtitle(uniqueDoc, hasDuplicateDisplayLabel = true))

        val dupDocB = uniqueDoc.copy(url = "file:///Users/dev/docs%20v2/README.md")
        assertEquals("docs v2/README.md", resolveAccessibleLinkPickerSubtitle(dupDocB, hasDuplicateDisplayLabel = true))

        val sameHostA = RichTextAccessibleLink(
            url = "https://user:pass@docs.example.com/v1/guide",
            label = "文档",
            decodedTitle = "文档",
            displayLabel = "文档",
            isExternalWeb = true,
            start = 0,
            end = 2
        )
        val sameHostB = sameHostA.copy(url = "https://docs.example.com/v2/guide")
        assertEquals("docs.example.com", resolveAccessibleLinkPickerSubtitle(sameHostA, hasDuplicateDisplayLabel = false))
        assertEquals("docs.example.com/v1/guide", resolveAccessibleLinkPickerSubtitle(sameHostA, hasDuplicateDisplayLabel = true))
        assertEquals("docs.example.com/v2/guide", resolveAccessibleLinkPickerSubtitle(sameHostB, hasDuplicateDisplayLabel = true))
    }

    @Test
    fun linkAccessibilityLabelsAreLocalizedAndSafeAcrossAllLocales() {
        val keys = listOf("打开", "打开链接", "取消", "更多操作")
        val original = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Open", "打开".loc)
            assertEquals("Open Link", "打开链接".loc)
            assertEquals("Cancel", "取消".loc)

            for (pref in allLanguagePrefs) {
                L10n.setLanguagePreference(pref)
                for (key in keys) {
                    val localized = key.loc
                    assertTrue("Expected non-blank label for '$key' in $pref", localized.isNotBlank())
                    val lower = localized.lowercase(Locale.US)
                    for (kw in adSkipperKeywords) {
                        assertFalse(
                            "Accessibility label '$localized' ($key, $pref) must not contain ad-skipper keyword '$kw'",
                            lower.contains(kw)
                        )
                    }
                }
            }
        } finally {
            L10n.setLanguagePreference(original)
        }
    }
}
