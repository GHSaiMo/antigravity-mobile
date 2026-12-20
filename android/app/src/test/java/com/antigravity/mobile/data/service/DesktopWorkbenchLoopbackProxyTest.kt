package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.screen.buildAndroidDesktopEmbedFallbackJS
import com.antigravity.mobile.ui.screen.isWorkbenchSubresourceAllowed
import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream

class DesktopWorkbenchLoopbackProxyTest {

    @Test
    fun securityChecks_enforceExactLoopbackHostOriginAndConstantTimeSecret() {
        val secret = DesktopWorkbenchLoopbackProxy.generateSecretHex()
        assertEquals(64, secret.length)
        assertTrue(DesktopWorkbenchLoopbackProxy.constantTimeEquals(secret, secret))
        assertFalse(DesktopWorkbenchLoopbackProxy.constantTimeEquals(secret, secret.dropLast(1) + "0"))
        assertFalse(DesktopWorkbenchLoopbackProxy.constantTimeEquals("", ""))
        assertFalse(DesktopWorkbenchLoopbackProxy.constantTimeEquals(null, secret))

        assertTrue(DesktopWorkbenchLoopbackProxy.isValidLoopbackHostHeader("127.0.0.1:45678", 45678))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidLoopbackHostHeader("localhost:45678", 45678))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidLoopbackHostHeader("127.0.0.1:45679", 45678))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidLoopbackHostHeader("evil.com:45678", 45678))

        assertTrue(DesktopWorkbenchLoopbackProxy.isValidLoopbackOriginHeader("http://127.0.0.1:45678", 45678))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidLoopbackOriginHeader("https://127.0.0.1:45678", 45678))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidLoopbackOriginHeader("http://evil.com", 45678))
    }

    @Test
    fun cookieAndRedirectSanitization_protectLoopbackSessionAndStayInOrigin() {
        val rawCookie = "csrfToken=abc; __mgy_loopback_sid=secret123; agy_view_mode=pwa; mgy_lang=zh"
        assertEquals(
            "secret123",
            DesktopWorkbenchLoopbackProxy.extractCookieValue(rawCookie, DesktopWorkbenchLoopbackProxy.SESSION_COOKIE_NAME)
        )
        val forwarded = DesktopWorkbenchLoopbackProxy.stripLoopbackCookieAndEnsureDesktop(rawCookie)
        assertFalse(forwarded.contains("__mgy_loopback_sid"))
        assertTrue(forwarded.contains("csrfToken=abc"))
        assertTrue(forwarded.contains("agy_view_mode=desktop"))
        assertTrue(forwarded.contains("mgy_app_embed=1"))
        assertTrue(forwarded.contains("mgy_lang=zh"))

        // Strip Secure & Domain from upstream Set-Cookie, and reject any attempt to overwrite loopback sid
        assertEquals(
            "csrfToken=tok123; Path=/; SameSite=Lax",
            DesktopWorkbenchLoopbackProxy.sanitizeSetCookieForLoopback("csrfToken=tok123; Path=/; Domain=r-abc.jp1.multigravity.app; SameSite=Lax; Secure")
        )
        assertNull(
            DesktopWorkbenchLoopbackProxy.sanitizeSetCookieForLoopback("__mgy_loopback_sid=hijack; Path=/")
        )

        // Bootstrap target open-redirect sanitization
        assertEquals("/?view=desktop&embed=app", DesktopWorkbenchLoopbackProxy.sanitizeBootstrapTarget("https://evil.com/phish"))
        assertEquals("/?view=desktop&embed=app", DesktopWorkbenchLoopbackProxy.sanitizeBootstrapTarget("//evil.com/phish"))
        assertEquals("/?view=desktop&embed=app", DesktopWorkbenchLoopbackProxy.sanitizeBootstrapTarget("/ok\r\nX-Injected: 1"))
        assertEquals("/c/abc-1?view=desktop&embed=app", DesktopWorkbenchLoopbackProxy.sanitizeBootstrapTarget("/c/abc-1?view=desktop&embed=app"))

        // Redirect Location rewriting keeps same-origin upstream paths local
        assertEquals(
            "/c/123?tab=1",
            DesktopWorkbenchLoopbackProxy.rewriteRedirectLocation(
                "https://r-deadbeef.jp1.multigravity.app/c/123?tab=1",
                "https://r-deadbeef.jp1.multigravity.app"
            )
        )
        assertEquals(
            "https://example.com/docs",
            DesktopWorkbenchLoopbackProxy.rewriteRedirectLocation(
                "https://example.com/docs",
                "https://r-deadbeef.jp1.multigravity.app"
            )
        )
    }

    @Test
    fun rfc6455WebSocketHelpers_matchStandardAcceptAndFrameCodec() {
        // RFC 6455 Section 1.3 canonical test vector
        assertEquals(
            "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=",
            DesktopWorkbenchLoopbackProxy.computeWebSocketAccept("dGhlIHNhbXBsZSBub25jZQ==")
        )

        // Encode & decode small binary frame
        val smallPayload = byteArrayOf(0x01, 0x00, 0x00, 0x00, 0x07, 0x42)
        val encodedSmall = DesktopWorkbenchLoopbackProxy.encodeServerWsFrame(0x2, smallPayload)
        val decodedSmall = DesktopWorkbenchLoopbackProxy.readClientWsFrame(ByteArrayInputStream(encodedSmall))
        assertNotNull(decodedSmall)
        assertTrue(decodedSmall!!.fin)
        assertEquals(0x2, decodedSmall.opcode)
        assertArrayEquals(smallPayload, decodedSmall.payload)

        // Decode masked client 16-bit payload frame
        val raw = "Hello Desktop Workbench ".repeat(20).toByteArray(Charsets.UTF_8)
        assertTrue(raw.size in 126..65535)
        val mask = byteArrayOf(0x37, 0xFA.toByte(), 0x21, 0x3D)
        val wire = ByteArray(2 + 2 + 4 + raw.size)
        wire[0] = 0x81.toByte() // FIN + Text
        wire[1] = (0x80 or 126).toByte() // Masked + 16-bit len
        wire[2] = ((raw.size ushr 8) and 0xFF).toByte()
        wire[3] = (raw.size and 0xFF).toByte()
        System.arraycopy(mask, 0, wire, 4, 4)
        for (i in raw.indices) {
            wire[8 + i] = (raw[i].toInt() xor mask[i and 3].toInt()).toByte()
        }
        val decodedMasked = DesktopWorkbenchLoopbackProxy.readClientWsFrame(ByteArrayInputStream(wire))
        assertNotNull(decodedMasked)
        assertTrue(decodedMasked!!.fin)
        assertEquals(0x1, decodedMasked.opcode)
        assertArrayEquals(raw, decodedMasked.payload)
    }

    @Test
    fun desktopLangQueryParam_resolvesSystemPerAppLocaleAndFallbackJsMatchesParity() {
        assertEquals("de", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("system", L10n.AppLang.DE))
        assertEquals("ar", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("auto", L10n.AppLang.AR))
        assertEquals("zh", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("system", L10n.AppLang.ZH))
        assertEquals("zh-Hant", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("system", L10n.AppLang.ZH_HANT))
        assertEquals("pt-BR", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("system", L10n.AppLang.PT_BR))
        assertEquals("ja", DesktopWorkbenchLoopbackProxy.desktopLangQueryParam("ja", L10n.AppLang.EN))

        val rtlJs = buildAndroidDesktopEmbedFallbackJS("عرض أصلي", "إعدادات التطبيق", isRtl = true)
        assertTrue(rtlJs.contains("z-index:8040"))
        assertFalse(rtlJs.contains("2147483000"))
        assertTrue(rtlJs.contains("flex-wrap:wrap"))
        assertTrue(rtlJs.contains("flex:1 1 auto"))
        assertTrue(rtlJs.contains("max-width:100%"))
        assertTrue(rtlJs.contains("mgy-embed-sep"))
        assertTrue(rtlJs.contains("embedDir = \"rtl\""))
        assertTrue(rtlJs.contains("html[style*='color-scheme: dark'] #mgy-app-embed-pill"))
        assertTrue(rtlJs.contains("html[style*='color-scheme: light'] #mgy-app-embed-pill"))
    }

    @Test
    fun headerValidationAndSanitization_blockCrlfInjectionAndMalformedNames() {
        assertTrue(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName("Content-Type"))
        assertTrue(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName("X-Custom_Header.1"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName(""))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName("Bad Header"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName("Bad:Header"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isValidHttpHeaderName("X-Test\r\nEvil"))

        assertEquals(
            "text/html; charset=utf-8",
            DesktopWorkbenchLoopbackProxy.sanitizeHeaderValue("text/html; charset=utf-8")
        )
        assertEquals(
            "okSet-Cookie: evil=1",
            DesktopWorkbenchLoopbackProxy.sanitizeHeaderValue("ok\r\nSet-Cookie: evil=1\u0000")
        )
        assertEquals(
            "val\twith-tab",
            DesktopWorkbenchLoopbackProxy.sanitizeHeaderValue("val\twith-tab\u0007\u007F")
        )
    }

    @Test
    fun workbenchSubresourcePolicy_blocksFileContentIntentAndJavascriptSchemes() {
        assertTrue(isWorkbenchSubresourceAllowed("http"))
        assertTrue(isWorkbenchSubresourceAllowed("HTTPS"))
        assertTrue(isWorkbenchSubresourceAllowed("data"))
        assertTrue(isWorkbenchSubresourceAllowed("blob"))
        assertTrue(isWorkbenchSubresourceAllowed("about"))
        assertTrue(isWorkbenchSubresourceAllowed("ws"))
        assertTrue(isWorkbenchSubresourceAllowed("wss"))

        assertFalse(isWorkbenchSubresourceAllowed(null))
        assertFalse(isWorkbenchSubresourceAllowed(""))
        assertFalse(isWorkbenchSubresourceAllowed("file"))
        assertFalse(isWorkbenchSubresourceAllowed("content"))
        assertFalse(isWorkbenchSubresourceAllowed("intent"))
        assertFalse(isWorkbenchSubresourceAllowed("javascript"))
        assertFalse(isWorkbenchSubresourceAllowed("agy"))
    }
}
