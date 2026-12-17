package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class InteractionCardAccessibilityTest {

    private val adSkipperKeywords = listOf(
        "跳过",
        "略過",
        "skip",
        "スキップ",
        "건너뛰",
        "关闭",
        "close",
        "广告"
    )

    @Test
    fun skipButtonAccessibilityDescriptionNeverContainsAdSkipperKeywords() {
        for (lang in L10n.AppLang.entries) {
            val desc = resolveSkipButtonAccessibilityDescription(lang)
            assertTrue("Expected non-blank description for $lang", desc.isNotBlank())
            val lower = desc.lowercase(Locale.US)
            for (kw in adSkipperKeywords) {
                assertFalse(
                    "Skip button a11y description for $lang ('$desc') must not contain ad-skipper keyword '$kw'",
                    lower.contains(kw)
                )
            }
        }
    }

    @Test
    fun bypassStepAccessibilityDescriptionNeverContainsAdSkipperKeywords() {
        for (lang in L10n.AppLang.entries) {
            val desc = resolveBypassStepAccessibilityDescription(lang)
            assertTrue("Expected non-blank bypass description for $lang", desc.isNotBlank())
            val lower = desc.lowercase(Locale.US)
            for (kw in adSkipperKeywords) {
                assertFalse(
                    "Bypass step a11y description for $lang ('$desc') must not contain ad-skipper keyword '$kw'",
                    lower.contains(kw)
                )
            }
        }
    }
}
