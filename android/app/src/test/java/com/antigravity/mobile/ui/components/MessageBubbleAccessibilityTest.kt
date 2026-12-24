package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class MessageBubbleAccessibilityTest {

    private val allLanguagePrefs = listOf(
        "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es",
        "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
    )

    private val adSkipperKeywords = listOf(
        "跳过", "略過", "skip", "スキップ", "건너뛰", "关闭", "close", "广告"
    )

    @Test
    fun hasVoiceBubbleContextMenu_requiresExpandableOrUndo() {
        assertFalse(hasVoiceBubbleContextMenu(canExpand = false, hasUndo = false))
        assertTrue(hasVoiceBubbleContextMenu(canExpand = true, hasUndo = false))
        assertTrue(hasVoiceBubbleContextMenu(canExpand = false, hasUndo = true))
        assertTrue(hasVoiceBubbleContextMenu(canExpand = true, hasUndo = true))
    }

    @Test
    fun resolveMathFormulaAccessibilityLabel_cleansLatexAndFallsBackWhenBlank() {
        val cleaned = resolveMathFormulaAccessibilityLabel(
            latex = """\alpha + \beta \\ \gamma""",
            fallback = "Formula"
        )
        assertTrue("Expected cleaned formula text, got '$cleaned'", cleaned.isNotBlank())
        assertFalse("Line breaks should not remain as raw LaTeX escapes", cleaned.contains("""\\"""))

        assertEquals(
            "Formula",
            resolveMathFormulaAccessibilityLabel(latex = "   \n  ", fallback = "Formula")
        )
    }

    @Test
    fun messageBubbleAccessibilityLabelsAreLocalizedAndSafeAcrossAllLocales() {
        val keys = listOf(
            "更多操作",
            "展开",
            "收起",
            "复制",
            "图片",
            "保存图片",
            "公式"
        )
        val original = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("More actions", "更多操作".loc)

            for (pref in allLanguagePrefs) {
                L10n.setLanguagePreference(pref)
                for (key in keys) {
                    val localized = key.loc
                    assertTrue("Expected non-blank label for key '$key' in $pref", localized.isNotBlank())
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
