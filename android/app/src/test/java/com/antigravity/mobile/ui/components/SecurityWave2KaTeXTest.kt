package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SecurityWave2KaTeXTest {

    @Test
    fun rendererHtml_usesSyntheticHttpsOriginStrictCspAndNoInlineScript() {
        val html = KaTeXRenderEngine.RENDERER_HTML

        assertTrue(
            "KaTeX renderer HTML must enforce strict CSP meta tag",
            html.contains(KaTeXRenderEngine.KATEX_STRICT_CSP_META_TAG)
        )
        assertTrue(
            "KaTeX CSP script-src must restrict to synthetic origin without unsafe-inline or unsafe-eval",
            KaTeXRenderEngine.KATEX_STRICT_CSP_META_TAG.contains("script-src https://katex.local;")
        )
        assertFalse(
            "KaTeX renderer HTML must not reference file:// URLs",
            html.contains("file://", ignoreCase = true)
        )
        assertTrue(html.contains("""href="https://katex.local/katex.min.css""""))
        assertTrue(html.contains("""src="https://katex.local/katex.min.js""""))
        assertTrue(html.contains("""src="https://katex.local/mhchem.min.js""""))
        assertTrue(html.contains("""src="https://katex.local/bootstrap.js""""))

        // Every <script> tag in the template must load from https://katex.local/ (zero inline script blocks).
        val scriptTags = Regex("""<script\b[^>]*>""", RegexOption.IGNORE_CASE).findAll(html).map { it.value }.toList()
        assertEquals(3, scriptTags.size)
        for (tag in scriptTags) {
            assertTrue("Script tag must load from synthetic HTTPS origin: $tag", tag.contains("""src="https://katex.local/"""))
        }
    }

    @Test
    fun resolveKaTeXAsset_servesAllowlistedAssetsAndFontsOnly() {
        val css = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/katex.min.css")
        assertNotNull(css)
        assertEquals("katex/katex.min.css", css!!.assetPath)
        assertEquals("text/css", css.mimeType)
        assertEquals("UTF-8", css.encoding)

        val js = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/katex.min.js")
        assertNotNull(js)
        assertEquals("katex/katex.min.js", js!!.assetPath)
        assertEquals("application/javascript", js.mimeType)

        val mhchem = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/mhchem.min.js")
        assertNotNull(mhchem)
        assertEquals("katex/mhchem.min.js", mhchem!!.assetPath)

        val bootstrap = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/bootstrap.js")
        assertNotNull(bootstrap)
        assertNull(bootstrap!!.assetPath)
        assertNotNull(bootstrap.inlineBody)
        assertTrue(bootstrap.inlineBody!!.contains("trust: false"))

        val font = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/fonts/KaTeX_Main-Regular.woff2")
        assertNotNull(font)
        assertEquals("katex/fonts/KaTeX_Main-Regular.woff2", font!!.assetPath)
        assertEquals("font/woff2", font.mimeType)
        assertNull(font.encoding)
    }

    @Test
    fun resolveKaTeXAsset_rejectsPathTraversalExternalOriginsAndNonHttpsSchemes() {
        val deniedCases = listOf(
            // Non-HTTPS schemes
            Triple("http", "katex.local", "/katex.min.js"),
            Triple("file", "", "/android_asset/katex/katex.min.js"),
            Triple("content", "com.example", "/secret"),
            Triple("javascript", "katex.local", "/katex.min.js"),
            // External or spoofed hosts
            Triple("https", "evil.example.com", "/katex.min.js"),
            Triple("https", "katex.local.evil.com", "/katex.min.js"),
            Triple("https", "cdn.jsdelivr.net", "/katex.min.css"),
            // Path traversal & percent-encoding tricks
            Triple("https", "katex.local", "/../mermaid.min.js"),
            Triple("https", "katex.local", "/fonts/../../etc/passwd"),
            Triple("https", "katex.local", "/fonts/%2e%2e/katex.min.js"),
            Triple("https", "katex.local", "/fonts/..%2fsecret.woff2"),
            Triple("https", "katex.local", "/fonts/sub/KaTeX_Main-Regular.woff2"),
            Triple("https", "katex.local", "/fonts/KaTeX_Main-Regular.js"),
            Triple("https", "katex.local", "/fonts/KaTeX\\Main.woff2"),
            Triple("https", "katex.local", "//katex.min.js"),
            Triple("https", "katex.local", "/katex.min.js?foo=1"),
            Triple("https", "katex.local", "/katex.min.js#frag"),
            Triple("https", "katex.local", "/katex.min.js\u0000"),
            // Unmapped bundled files
            Triple("https", "katex.local", "/LICENSE"),
            Triple("https", "katex.local", "/"),
            Triple("https", "katex.local", "/index.html")
        )
        for ((scheme, host, path) in deniedCases) {
            assertNull(
                "Expected denial for $scheme://$host$path",
                KaTeXRenderEngine.resolveKaTeXAsset(scheme, host, path)
            )
        }
    }

    @Test
    fun buildRenderFormulaCall_escapesClosingScriptTagsAndLineSeparators() {
        val maliciousLatex = """\text{</script><script>alert(1)</script>}\u2028\u2029""" + "\u2028\u2029"
        val call = KaTeXRenderEngine.buildRenderFormulaCall(
            reqId = 42L,
            latex = maliciousLatex,
            displayMode = true,
            fontSizeSp = 16.5f,
            colorHex = "#000000</script>"
        )

        assertFalse("Must never contain raw </script>", call.contains("</script>", ignoreCase = true))
        assertFalse("Must never contain raw <", call.contains('<'))
        assertFalse("Must never contain raw >", call.contains('>'))
        assertFalse("Must never contain raw U+2028", call.contains('\u2028'))
        assertFalse("Must never contain raw U+2029", call.contains('\u2029'))
        assertTrue(call.contains("""\u003c/script\u003e"""))
        assertTrue(call.startsWith("window.__renderFormula(42, "))

        // Non-finite fontSizeSp must fall back to a finite positive default.
        val nanCall = KaTeXRenderEngine.buildRenderFormulaCall(
            reqId = 7L,
            latex = "x^2",
            displayMode = false,
            fontSizeSp = Float.NaN,
            colorHex = "#000000"
        )
        assertFalse(nanCall.contains("NaN"))
        assertTrue(nanCall.contains("14.0"))
    }
}
