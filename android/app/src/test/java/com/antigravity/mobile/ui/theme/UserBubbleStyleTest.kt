package com.antigravity.mobile.ui.theme

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertNotNull
import org.junit.Test

class UserBubbleStyleTest {

    @Test
    fun `fromId defaults to indigo for null blank and unknown values`() {
        assertEquals(UserBubbleStyle.INDIGO, UserBubbleStyle.fromId(null))
        assertEquals(UserBubbleStyle.INDIGO, UserBubbleStyle.fromId(""))
        assertEquals(UserBubbleStyle.INDIGO, UserBubbleStyle.fromId("   "))
        assertEquals(UserBubbleStyle.INDIGO, UserBubbleStyle.fromId("magenta"))
        assertEquals(UserBubbleStyle.INDIGO, UserBubbleStyle.fromId("unknown"))
    }

    @Test
    fun `fromId resolves all seven presets case-insensitively`() {
        assertEquals(7, UserBubbleStyle.entries.size)
        val expected = mapOf(
            "indigo" to UserBubbleStyle.INDIGO,
            "INDIGO" to UserBubbleStyle.INDIGO,
            "gray" to UserBubbleStyle.GRAY,
            "blue" to UserBubbleStyle.BLUE,
            "iceblue" to UserBubbleStyle.ICEBLUE,
            "sage" to UserBubbleStyle.SAGE,
            "teal" to UserBubbleStyle.TEAL,
            "warm" to UserBubbleStyle.WARM
        )
        expected.forEach { (raw, style) ->
            assertEquals(style, UserBubbleStyle.fromId(raw))
        }
    }

    @Test
    fun `light-surface presets switch to dark foreground in light mode and indigo preserves classic colors`() {
        val indigoDark = UserBubbleStyle.INDIGO.resolve(isDark = true)
        val indigoLight = UserBubbleStyle.INDIGO.resolve(isDark = false)
        assertEquals(DarkAppleIndigo, indigoDark.bg)
        assertEquals(Color.White, indigoDark.fg)
        assertNull(indigoDark.border)
        assertEquals(LightAppleIndigo, indigoLight.bg)
        assertEquals(Color.White, indigoLight.fg)
        assertNull(indigoLight.border)

        val lightSurfacePresets = listOf(
            UserBubbleStyle.GRAY,
            UserBubbleStyle.ICEBLUE,
            UserBubbleStyle.SAGE,
            UserBubbleStyle.WARM
        )
        lightSurfacePresets.forEach { style ->
            val light = style.resolve(isDark = false)
            val dark = style.resolve(isDark = true)
            assertNotEquals("Light preset ${style.id} must use dark text", Color.White, light.fg)
            assertNotEquals("Preset ${style.id} must differentiate dark vs light bg", dark.bg, light.bg)
            assertNotNull("Light surface preset ${style.id} should carry subtle border", light.border)
            assertNotNull("Dark surface preset ${style.id} should carry subtle border", dark.border)
        }
    }
}
