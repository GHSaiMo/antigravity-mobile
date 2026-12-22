package com.antigravity.mobile.data.service

import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.components.DevPreviewElementPickerJs
import com.antigravity.mobile.ui.components.RichTextRenderCache
import com.antigravity.mobile.ui.components.SidecarUrlHelper
import com.antigravity.mobile.ui.components.formatVoiceClockHHMM
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.VoiceCallManager
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.IOException

class AndroidSwarmAuditRegressionTest {

    @Test
    fun sidecarAppendQueryParam_placesTicketBeforeUrlFragment() {
        assertEquals(
            "https://gw.example.com/gateway/dev-preview/5173/app?ticket=tok-123#dashboard",
            SidecarUrlHelper.appendQueryParamPreservingFragment(
                baseUrl = "https://gw.example.com/",
                relativeTarget = "/gateway/dev-preview/5173/app#dashboard",
                key = "ticket",
                value = "tok-123"
            )
        )
        assertEquals(
            "https://gw.example.com/gateway/dev-preview/5173/app?tab=2&ticket=a%2Bb%20c#section-1",
            SidecarUrlHelper.appendQueryParamPreservingFragment(
                baseUrl = "https://gw.example.com",
                relativeTarget = "/gateway/dev-preview/5173/app?tab=2#section-1",
                key = "ticket",
                value = "a+b c"
            )
        )
        assertEquals(
            "https://gw.example.com/gateway/dev-preview/5173/#top",
            SidecarUrlHelper.appendQueryParamPreservingFragment(
                baseUrl = "https://gw.example.com",
                relativeTarget = "/gateway/dev-preview/5173/#top",
                key = "ticket",
                value = null
            )
        )
    }

    @Test
    fun devPreviewElementPickerParser_capsPayloadSizeAndSanitizesFields() {
        assertNull(DevPreviewElementPickerJs.parseElementEvent(null))
        assertNull(DevPreviewElementPickerJs.parseElementEvent(""))
        assertNull(DevPreviewElementPickerJs.parseElementEvent("not-json"))
        assertNull(DevPreviewElementPickerJs.parseElementEvent("""{"event":"unknown"}"""))

        val oversized = """{"event":"selected","summary":"ok","html":"${"a".repeat(DevPreviewElementPickerJs.MAX_BRIDGE_PAYLOAD_CHARS + 1)}"}"""
        assertNull(DevPreviewElementPickerJs.parseElementEvent(oversized))

        assertEquals(
            DevPreviewElementPickerJs.ParsedElementEvent.Cleared,
            DevPreviewElementPickerJs.parseElementEvent("""{"event":"cleared"}""")
        )

        val longSummary = "S".repeat(150)
        val longHtml = "<div>${"x".repeat(800)}</div>"
        val parsed = DevPreviewElementPickerJs.parseElementEvent(
            """{"event":"selected","summary":"$longSummary","tag":"button","selector":"#cta","pagePath":"/checkout","width":120,"height":44,"html":"$longHtml","canSelectParent":true}"""
        )
        assertTrue(parsed is DevPreviewElementPickerJs.ParsedElementEvent.Selected)
        val el = (parsed as DevPreviewElementPickerJs.ParsedElementEvent.Selected).element
        assertEquals(80, el.summary.length)
        assertEquals("button", el.tag)
        assertEquals("#cta", el.selector)
        assertEquals("/checkout", el.pagePath)
        assertEquals(120, el.width)
        assertEquals(44, el.height)
        assertEquals(540, el.html.length)
        assertTrue(el.canSelectParent)
    }

    @Test
    fun loopbackProxyReadCrLfLine_enforcesLineLimitAgainstUnboundedStream() {
        val okInput = ByteArrayInputStream("1a\r\nhello\n".toByteArray(Charsets.US_ASCII))
        assertEquals("1a", DesktopWorkbenchLoopbackProxy.readCrLfLineWithLimit(okInput, maxBytes = 64))
        assertEquals("hello", DesktopWorkbenchLoopbackProxy.readCrLfLineWithLimit(okInput, maxBytes = 64))
        assertNull(DesktopWorkbenchLoopbackProxy.readCrLfLineWithLimit(okInput, maxBytes = 64))

        val hugeLine = ByteArrayInputStream(("A".repeat(129) + "\r\n").toByteArray(Charsets.US_ASCII))
        try {
            DesktopWorkbenchLoopbackProxy.readCrLfLineWithLimit(hugeLine, maxBytes = 128)
            fail("Expected IOException for oversized chunked line")
        } catch (expected: IOException) {
            assertTrue(expected.message.orEmpty().contains("exceeds"))
        }
    }

    @Test
    fun e2eeWsSeqFallbackCloseReason_allowsOneReconnectDowngradeAndFailsClosedOtherwise() {
        val fallbackReason = E2eeCrypto.wsDecryptFailureCloseReason(useSeq = true, seq = 0L)
        assertEquals(E2eeCrypto.WS_SEQ_FALLBACK_CLOSE_REASON, fallbackReason)
        assertFalse(
            "Frame-0 ws-seq fallback must not be classified as permanent auth rejection",
            E2eeCrypto.isWsE2eeAuthCloseReason(1008, fallbackReason)
        )

        val legacyReason = E2eeCrypto.wsDecryptFailureCloseReason(useSeq = false, seq = 0L)
        assertEquals("e2ee_decrypt_failed", legacyReason)
        assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(1008, legacyReason))

        val midStreamReason = E2eeCrypto.wsDecryptFailureCloseReason(useSeq = true, seq = 1L)
        assertEquals("e2ee_decrypt_failed", midStreamReason)
        assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(1008, midStreamReason))
    }

    @Test
    fun routeFailoverBuildFallbackUrl_rejectsMalformedUrlsAndNonHttpsPublicHosts() {
        val orig = "https://r-a.jp1.multigravity.app/api/v1/healthz?x=1".toHttpUrl()

        assertNull(RouteFailoverInterceptor.buildFallbackUrl(orig, ""))
        assertNull(RouteFailoverInterceptor.buildFallbackUrl(orig, "http://bad host with spaces"))
        assertNull(RouteFailoverInterceptor.buildFallbackUrl(orig, "ftp://r-b.jp1.multigravity.app"))
        assertNull(RouteFailoverInterceptor.buildFallbackUrl(orig, "http://public.example.com:8080"))
        assertNull(RouteFailoverInterceptor.buildFallbackUrl(orig, "https://r-b.jp1.multigravity.app:99999"))

        val httpsTarget = RouteFailoverInterceptor.buildFallbackUrl(orig, "https://r-b.jp1.multigravity.app/")
        assertNotNull(httpsTarget)
        assertEquals("https://r-b.jp1.multigravity.app/api/v1/healthz?x=1", httpsTarget.toString())

        val lanTarget = RouteFailoverInterceptor.buildFallbackUrl(orig, "http://192.168.50.10:18080")
        assertNotNull(lanTarget)
        assertEquals("http://192.168.50.10:18080/api/v1/healthz?x=1", lanTarget.toString())

        val ioEx = IOException("boom")
        assertSame(ioEx, RouteFailoverInterceptor.toInterceptorIOException("ctx", ioEx))
        val wrapped: Exception = RouteFailoverInterceptor.toInterceptorIOException("ctx", IllegalArgumentException("bad host"))
        assertTrue(wrapped is IOException)
        assertTrue(wrapped.cause is IllegalArgumentException)
        assertEquals("ctx: bad host", wrapped.message)
    }

    @Test
    fun guestShareIdPathEncoding_blocksTraversalAndControlChars() {
        assertEquals("share_abc-123", encodeGuestShareIdPathSegment("  share_abc-123  "))
        assertNull(encodeGuestShareIdPathSegment(""))
        assertNull(encodeGuestShareIdPathSegment("   "))
        assertNull(encodeGuestShareIdPathSegment("../admin"))
        assertNull(encodeGuestShareIdPathSegment("a/b"))
        assertNull(encodeGuestShareIdPathSegment("a\\b"))
        assertNull(encodeGuestShareIdPathSegment("abc\r\nX-Injected: 1"))
    }

    @Test
    fun voiceIsoAndClockFormatting_usesAllocationFreeJavaTimeCleanly() {
        val epochMs = 1_766_400_123_456L // 2025-12-22T10:42:03.456Z
        val iso = VoiceCallManager.formatIsoUtcMillis(epochMs)
        assertEquals("2025-12-22T10:42:03Z", iso)
        assertEquals(1_766_400_123_000L, VoiceCallManager.parseIsoEpochMillis(iso))
        assertEquals(epochMs, VoiceCallManager.parseIsoEpochMillis("2025-12-22T10:42:03.456Z"))
        assertEquals(1_766_400_123_000L, VoiceCallManager.parseIsoEpochMillis("2025-12-22T18:42:03+08:00"))
        assertNull(VoiceCallManager.parseIsoEpochMillis(""))
        assertNull(VoiceCallManager.parseIsoEpochMillis("not-a-timestamp"))

        val hhmm = formatVoiceClockHHMM("2025-12-22T10:42:03.456Z")
        assertNotNull(hhmm)
        assertTrue("Expected HH:mm format, got: $hhmm", Regex("""^\d{2}:\d{2}$""").matches(hhmm!!))
        assertNull(formatVoiceClockHHMM(null))
        assertNull(formatVoiceClockHHMM("invalid"))
    }

    @Test
    fun richTextRenderCacheKey_separatesLtrAndRtlDirections() {
        val prevLang = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            val ltrKey = RichTextRenderCache.buildKey("run `ls` <https://example.com>", DarkAppColors, 15.sp, FontWeight.Normal)
            L10n.setLanguagePreference("ar")
            val rtlKey = RichTextRenderCache.buildKey("run `ls` <https://example.com>", DarkAppColors, 15.sp, FontWeight.Normal)
            assertFalse("LTR and RTL cache keys must differ to avoid stale bidi isolates", ltrKey == rtlKey)
        } finally {
            L10n.setLanguagePreference(prevLang)
        }
    }

    @Test
    fun scopedLoopbackProxy_blocksPrivilegedGatewayAndCfHeaders() {
        val blocked = listOf(
            "X-Device-Token",
            "x-sidecar-token",
            "X-Codeium-Csrf-Token",
            "X-Mgy-Hub-Forwarded",
            "X-Antigravity-Model",
            "X-Forwarded-For",
            "CF-Access-Client-Secret"
        )
        for (h in blocked) {
            assertTrue("Expected '$h' to be blocked on scoped sidecar requests", DesktopWorkbenchLoopbackProxy.isPrivilegedSidecarBlockedHeader(h))
        }
        assertFalse(DesktopWorkbenchLoopbackProxy.isPrivilegedSidecarBlockedHeader("Accept"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isPrivilegedSidecarBlockedHeader("Content-Type"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isPrivilegedSidecarBlockedHeader("X-Requested-With"))
    }
}
