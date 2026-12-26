package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class GestureGuideUrlTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun localizedFilenamesAndPrivateSourceFragment() {
        val locales = "zh zh-hant en ja tr vi ko pt-br ru es de fr id th it pl ar uk he ms".split(" ")
        assertEquals(locales.size, L10n.AppLang.entries.size)
        for (locale in locales) {
            val lang = L10n.AppLang.valueOf(locale.uppercase().replace('-', '_'))
            val prefix = if (locale == "en") "" else "$locale-"
            assertEquals("https://multigravity.app/${prefix}gestures.html#share&from=android", gestureGuideUrl(lang))
            assertEquals(
                "https://multigravity.app/${prefix}gestures.html#share&from=android&theme=dark",
                gestureGuideUrl(lang, isDark = true)
            )
            assertEquals(
                "https://multigravity.app/${prefix}gestures.html#share&from=android&theme=light",
                gestureGuideUrl(lang, isDark = false)
            )
        }
    }

    @Test
    fun injectEmbeddedAttributesPreservesLangAndRtlAndReplacesExisting() {
        val input = "<!DOCTYPE html><html lang=\"ar\" dir=\"rtl\" data-theme=\"light\"><head></head></html>"
            .toByteArray(Charsets.UTF_8)
        val output = GestureGuideCacheStore.injectEmbeddedAttributes(input, platform = "android", theme = "dark")
            .toString(Charsets.UTF_8)
        assertTrue(output.contains("<html lang=\"ar\" dir=\"rtl\" data-embedded=\"android\" data-theme=\"dark\">"))
    }

    @Test
    fun storeServesBundledAssetsOnlyAndCleansLegacyDiskCacheLazily() {
        val bundledHtml = """<!DOCTYPE html><html lang="zh-Hans" dir="ltr"><head><link href="css/gestures.css"><script src="js/gestures.js"></script></head><body><article class="lesson">bundled-v2</article></body></html>""".toByteArray()
        val bundledCss = ":root { --gesture-guide: 1; }".toByteArray()
        val bundledJs = "document.documentElement.dataset.gestures = 'ready';".toByteArray()

        val legacyCacheDir = File(tempFolder.root, "gesture_guide_cache").apply { mkdirs() }
        File(legacyCacheDir, "zh-gestures.html").writeText("<html><body>stale-remote-cache</body></html>")

        var assetReadCount = 0
        val bundled = mapOf(
            "zh-gestures.html" to bundledHtml,
            "gestures.css" to bundledCss,
            "gestures.js" to bundledJs
        )

        val store = GestureGuideCacheStore(
            legacyCacheDir = legacyCacheDir,
            assetReader = { name ->
                assetReadCount++
                bundled[name]
            }
        )

        // Construction (invoked on Main during Compose remember) must perform zero disk/asset I/O.
        assertEquals(0, assetReadCount)
        assertTrue(legacyCacheDir.exists())

        // First read serves bundled HTML (never overridden by legacy disk cache) and removes leftover cache dir.
        val html = store.loadHtml("zh-gestures.html", isDark = true)?.toString(Charsets.UTF_8)
        assertNotNull(html)
        assertTrue(html!!.contains("data-embedded=\"android\" data-theme=\"dark\""))
        assertTrue(html.contains(">bundled-v2<"))
        assertFalse(html.contains("stale-remote-cache"))
        assertFalse(legacyCacheDir.exists())
        assertEquals(1, assetReadCount)

        // Subsequent reads hit memory cache and re-apply current theme attribute without re-reading assets.
        val lightHtml = store.loadHtml("zh-gestures.html", isDark = false)?.toString(Charsets.UTF_8)
        assertNotNull(lightHtml)
        assertTrue(lightHtml!!.contains("data-embedded=\"android\" data-theme=\"light\""))
        assertEquals(1, assetReadCount)

        assertNotNull(store.loadCss())
        assertNotNull(store.loadJs())
        assertEquals(3, assetReadCount)
    }

    @Test
    fun bundledAssetsContainEightLessonsAndUpdatedSettingsPaths() {
        val assetsDir = listOf(
            File("src/main/assets/gestures"),
            File("app/src/main/assets/gestures")
        ).firstOrNull { it.isDirectory }
        assertNotNull("Missing bundled assets/gestures directory", assetsDir)

        val zhHtml = File(assetsDir!!, "zh-gestures.html").readText(Charsets.UTF_8)
        assertTrue(zhHtml.contains("id=\"quicknew\""))
        assertTrue(zhHtml.contains("<bdi>08 / 08</bdi>"))
        assertTrue(zhHtml.contains("<span>30 分钟</span><span>1 小时</span><b>2 小时 · 默认</b><span>6 小时</span>"))
        assertTrue(zhHtml.contains("设置 → 输入与交互"))
        assertTrue(zhHtml.contains("列表分组"))
        assertFalse(zhHtml.contains("设置 → 语音"))

        val enHtml = File(assetsDir, "gestures.html").readText(Charsets.UTF_8)
        assertTrue(enHtml.contains("id=\"quicknew\""))
        assertTrue(enHtml.contains("<bdi>08 / 08</bdi>"))
        assertTrue(enHtml.contains("<span>30 min</span><span>1 hour</span><b>2h · Default</b><span>6 hours</span>"))
        assertTrue(enHtml.contains("Settings → Input &amp; Interaction"))
        assertTrue(enHtml.contains("List Grouping"))
        assertFalse(enHtml.contains("Settings → Voice"))
    }
}
