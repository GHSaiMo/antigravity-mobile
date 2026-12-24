package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Test

class GestureGuideUrlTest {
    @Test fun localizedFilenamesAndPrivateSourceFragment() {
        val locales = "zh zh-hant en ja tr vi ko pt-br ru es de fr id th it pl ar uk he ms".split(" ")
        assertEquals(locales.size, L10n.AppLang.entries.size)
        for (locale in locales) {
            val lang = L10n.AppLang.valueOf(locale.uppercase().replace('-', '_'))
            val prefix = if (locale == "en") "" else "$locale-"
            assertEquals("https://multigravity.app/${prefix}gestures.html#share&from=android", gestureGuideUrl(lang))
        }
    }
}
