package com.antigravity.mobile.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.theme.LightAppColors
import com.antigravity.mobile.ui.theme.ThemePresetCatalog
import org.junit.Assert.assertTrue
import org.junit.Test

class NeutralBadgeContrastTest {

    private fun contrastRatio(fg: Color, bg: Color): Float {
        val opaqueFg = fg.compositeOver(bg)
        val l1 = maxOf(opaqueFg.luminance(), bg.luminance())
        val l2 = minOf(opaqueFg.luminance(), bg.luminance())
        return (l1 + 0.05f) / (l2 + 0.05f)
    }

    private fun recentlyReturnedSurface(base: Color, isDark: Boolean): Color =
        if (isDark) lerp(base, Color.White, 0.075f) else lerp(base, Color.Black, 0.075f)

    @Test
    fun `default light and dark themes exceed WCAG AA contrast on normal and recently returned cards`() {
        listOf(LightAppColors, DarkAppColors).forEach { colors ->
            val badge = neutralBadgeColors(colors)
            assertTrue(
                "Neutral pill background alpha should stay subtle (${colors.themeId}: ${badge.background.alpha})",
                badge.background.alpha in 0.05f..0.15f
            )

            val cards = listOf(
                "normal" to colors.surface,
                "recentlyReturned" to recentlyReturnedSurface(colors.surface, colors.isDark),
                "embeddedReturned" to recentlyReturnedSurface(
                    if (colors.isDark) colors.surfaceVariant else colors.surface,
                    colors.isDark
                )
            )
            cards.forEach { (label, cardBg) ->
                val pillBg = badge.background.compositeOver(cardBg)
                val ratio = contrastRatio(badge.content, pillBg)
                assertTrue(
                    "Expected >= 4.5 contrast for ${colors.themeId} ($label), got $ratio",
                    ratio >= 4.5f
                )
            }
        }
    }

    @Test
    fun `all curated themes maintain legible neutral badge contrast on normal and returned cards`() {
        ThemePresetCatalog.curatedSkins.forEach { preset ->
            val colors = preset.appColors
            val badge = neutralBadgeColors(colors)
            listOf(
                "normal" to colors.surface,
                "recentlyReturned" to recentlyReturnedSurface(colors.surface, colors.isDark)
            ).forEach { (label, cardBg) ->
                val pillBg = badge.background.compositeOver(cardBg)
                val ratio = contrastRatio(badge.content, pillBg)
                assertTrue(
                    "Expected >= 3.0 contrast for ${preset.id} ($label), got $ratio",
                    ratio >= 3.0f
                )
            }
        }
    }
}
