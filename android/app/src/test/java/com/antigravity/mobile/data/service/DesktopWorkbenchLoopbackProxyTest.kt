package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.ui.components.SidecarUrlHelper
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
        val mutatedLastChar = if (secret.endsWith("0")) "1" else "0"
        assertFalse(DesktopWorkbenchLoopbackProxy.constantTimeEquals(secret, secret.dropLast(1) + mutatedLastChar))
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

    @Test
    fun sidecarLoopbackScope_blocksEscapeAndAdminRoutes() {
        val scope = "/gateway/sidecar-ui/openmotion"
        assertTrue(DesktopWorkbenchLoopbackProxy.isPathAllowedByScope("/gateway/sidecar-ui/openmotion", scope))
        assertTrue(DesktopWorkbenchLoopbackProxy.isPathAllowedByScope("/gateway/sidecar-ui/openmotion/", scope))
        assertTrue(DesktopWorkbenchLoopbackProxy.isPathAllowedByScope("/gateway/sidecar-ui/openmotion/studio/app.js?v=1", scope))

        val blocked = listOf(
            "/gateway/sidecar-ui/openmotion2/index.html",
            "/gateway/sidecar-ui/other/panel",
            "/gateway/plugins",
            "/gateway/status",
            "/",
            "/gateway/sidecar-ui/openmotion/../other/secret",
            "/gateway/sidecar-ui/openmotion/%2e%2e/other",
            "/gateway/sidecar-ui/openmotion/%2E%2E/other",
            "/gateway/sidecar-ui/openmotion/a%2fb",
            "/gateway/sidecar-ui/openmotion//double",
            "/gateway/sidecar-ui/openmotion\\evil",
            "/gateway/sidecar-ui/openmotion\r\nX-Test: 1"
        )
        for (bad in blocked) {
            assertFalse("Expected scope rejection for '$bad'", DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(bad, scope))
            assertNull("Expected bootstrap target rejection for '$bad'", DesktopWorkbenchLoopbackProxy.sanitizeScopedBootstrapTarget(bad, scope))
        }

        assertEquals(
            "/gateway/sidecar-ui/openmotion/studio?project=1",
            DesktopWorkbenchLoopbackProxy.sanitizeScopedBootstrapTarget("/gateway/sidecar-ui/openmotion/studio?project=1", scope)
        )

        val stripped = DesktopWorkbenchLoopbackProxy.stripLoopbackCookie(
            "__mgy_loopback_sid=secret; plugin_pref=dark",
            injectDesktopCookies = false
        )
        assertEquals("plugin_pref=dark", stripped)
        assertFalse(stripped.contains("agy_view_mode"))
        assertFalse(stripped.contains("mgy_app_embed"))
    }

    @Test
    fun sidecarRpcMuxFramingAndHeaderFilter_matchGatewayProtocol() {
        assertTrue(DesktopWorkbenchLoopbackProxy.isSidecarEventStreamRequest("GET", "/gateway/sidecar-ui/demo/events", "text/event-stream"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isSidecarEventStreamRequest("POST", "/gateway/sidecar-ui/demo/events", "text/event-stream"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isSidecarEventStreamRequest("GET", "/gateway/events", "text/event-stream"))
        assertFalse(DesktopWorkbenchLoopbackProxy.isSidecarEventStreamRequest("GET", "/gateway/sidecar-ui/demo/app.js", "application/javascript"))

        val filtered = DesktopWorkbenchLoopbackProxy.filterRpcMuxSidecarHeaders(
            mapOf(
                "accept" to listOf("text/event-stream"),
                "last-event-id" to listOf("42"),
                "cookie" to listOf("secret=1"),
                "authorization" to listOf("Bearer bad"),
                "x-sidecar-token" to listOf("tok"),
                "x-codeium-csrf-token" to listOf("csrf"),
                "x-mgy-spoof" to listOf("1"),
                "cf-access-jwt-assertion" to listOf("jwt")
            )
        )
        assertEquals(mapOf("accept" to "text/event-stream", "last-event-id" to "42"), filtered)

        val openFrame = DesktopWorkbenchLoopbackProxy.encodeRpcMuxOpenFrame(
            streamId = 1,
            method = "GET",
            path = "/gateway/sidecar-ui/demo/events?tab=1",
            headers = filtered
        )
        assertEquals(1.toByte(), openFrame[0])
        val sid = ((openFrame[1].toInt() and 0xFF) shl 24) or
            ((openFrame[2].toInt() and 0xFF) shl 16) or
            ((openFrame[3].toInt() and 0xFF) shl 8) or
            (openFrame[4].toInt() and 0xFF)
        assertEquals(1, sid)
        val metaLen = ((openFrame[5].toInt() and 0xFF) shl 24) or
            ((openFrame[6].toInt() and 0xFF) shl 16) or
            ((openFrame[7].toInt() and 0xFF) shl 8) or
            (openFrame[8].toInt() and 0xFF)
        assertEquals(openFrame.size - 9, metaLen)
        val metaJson = String(openFrame, 9, metaLen, Charsets.UTF_8)
        assertTrue(metaJson.contains("\"method\":\"GET\""))
        assertTrue(metaJson.contains("/gateway/sidecar-ui/demo/events?tab=1"))

        val cancelFrame = DesktopWorkbenchLoopbackProxy.encodeRpcMuxCancelFrame(1)
        assertEquals(5, cancelFrame.size)
        assertEquals(3.toByte(), cancelFrame[0])
        assertEquals(1.toByte(), cancelFrame[4])
    }

    @Test
    fun sidecarUrlHelper_extractsNewestUniqueAgentLinksAndSanitizesLaunch() {
        val messages = listOf(
            GatewayMessageItem(
                id = "u1",
                type = "user",
                role = "user",
                text = "ignore user link [Fake](sidecar://user-plugin/home)"
            ),
            GatewayMessageItem(
                id = "a1",
                type = "agent",
                role = "assistant",
                text = """
                    Early panel: [OpenMotion 旧版](sidecar://openmotion/studio?project=v1)
                    Built-in ignored: [Swarm](sidecar://swarm/board) and [Auto](sidecar://automations)
                    Code fence ignored:
                    ```markdown
                    [CodeFence](sidecar://code-plugin/view)
                    ```
                    Inline ignored: `[Inline](sidecar://inline-plugin/view)`
                    Traversal ignored: [Bad](sidecar://../escape)
                """.trimIndent()
            ),
            GatewayMessageItem(
                id = "a2",
                type = "agent",
                role = "assistant",
                text = "Updated panels: [OpenMotion 剪辑台](sidecar://openmotion/studio?project=v2) and [量化看板](sidecar://quant-desk/runs/42?tab=equity)"
            )
        )

        val extracted = SidecarUrlHelper.extractOverviewSidecarLinks(messages)
        assertEquals(2, extracted.size)
        assertEquals("quant-desk", extracted[0].sidecarId)
        assertEquals("量化看板", extracted[0].label)
        assertEquals("quant-desk/runs/42", extracted[0].displayPath)
        assertEquals("openmotion", extracted[1].sidecarId)
        assertEquals("OpenMotion 剪辑台", extracted[1].label)
        assertEquals("sidecar://openmotion/studio?project=v2", extracted[1].url)

        val launch = SidecarUrlHelper.buildLaunch(
            rawSidecarUrl = "sidecar://openmotion/studio?project=v2&ticket=spoof&mgy_cascade=evil&mgy_theme=light#timeline",
            title = "OpenMotion 剪辑台",
            cascadeId = "cas-real",
            isDraft = false,
            isDarkTheme = true
        )
        assertNotNull(launch)
        assertEquals("openmotion", launch!!.scopeSegment)
        assertEquals(
            "/gateway/sidecar-ui/openmotion/studio?project=v2&mgy_cascade=cas-real&mgy_theme=dark#timeline",
            launch.relativeTargetPath
        )
    }

    @Test
    fun rootMountDevPreviewMappingLocationAndCookies_preserveSpaRoutingAndSecurity() {
        val mountPrefix = "/gateway/dev-preview/5173"

        // Safe root-mounted paths map cleanly under /gateway/dev-preview/5173
        assertEquals(
            "/gateway/dev-preview/5173/",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/", mountPrefix)
        )
        assertEquals(
            "/gateway/dev-preview/5173/razer-accounts/auto-purchase?tab=1",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/razer-accounts/auto-purchase?tab=1", mountPrefix)
        )
        assertEquals(
            "/gateway/dev-preview/5173/@vite/client",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/@vite/client", mountPrefix)
        )
        assertEquals(
            "/gateway/dev-preview/5173/node_modules/.vite/deps/react.js?v=123",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/node_modules/.vite/deps/react.js?v=123", mountPrefix)
        )
        // Collapses repeated internal slashes (e.g. Vite /@fs//Users/...)
        assertEquals(
            "/gateway/dev-preview/5173/@fs/Users/dev/app.tsx",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/@fs//Users/dev/app.tsx", mountPrefix)
        )
        // Old-gateway compatibility: already-prefixed paths are not double-prefixed
        assertEquals(
            "/gateway/dev-preview/5173/src/main.tsx",
            DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream("/gateway/dev-preview/5173/src/main.tsx", mountPrefix)
        )

        // Traversal and protocol-smuggling paths are rejected
        val badTargets = listOf(
            "",
            "//evil.com/path",
            "/../8080/secret",
            "/foo/../../ports",
            "/%2e%2e/ports",
            "/a\\b",
            "/a\r\nX-Evil: 1",
            "/path#frag"
        )
        for (bad in badTargets) {
            assertNull("Expected rejection for '$bad'", DesktopWorkbenchLoopbackProxy.mapLocalTargetToUpstream(bad, mountPrefix))
        }

        // Bootstrap target strips mountPrefix if provided and keeps query/fragment
        assertEquals(
            "/razer-accounts/auto-purchase?tab=1#top",
            DesktopWorkbenchLoopbackProxy.sanitizeRootBootstrapTarget(
                "/gateway/dev-preview/5173/razer-accounts/auto-purchase?tab=1#top",
                mountPrefix
            )
        )
        assertEquals(
            "/",
            DesktopWorkbenchLoopbackProxy.sanitizeRootBootstrapTarget("/gateway/dev-preview/5173", mountPrefix)
        )
        assertNull(DesktopWorkbenchLoopbackProxy.sanitizeRootBootstrapTarget("/../8080/", mountPrefix))

        // Location header prefix stripping
        assertEquals(
            "/login?next=1",
            DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation("/gateway/dev-preview/5173/login?next=1", mountPrefix)
        )
        assertEquals(
            "/",
            DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation("/gateway/dev-preview/5173/", mountPrefix)
        )
        assertEquals(
            "https://oauth.example.com/auth",
            DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation("https://oauth.example.com/auth", mountPrefix)
        )

        // Upstream Set-Cookie JSON array decoding & reserved gateway cookie filtering
        val rawCookies = """["app_sid=ok; Path=/; Secure; Domain=localhost; HttpOnly","agy_dt=evil; Path=/","mgy_tok=evil; Path=/","__mgy_loopback_sid=evil; Path=/","csrftoken=evil; Path=/","theme=dark; Path=/"]"""
        val decoded = DesktopWorkbenchLoopbackProxy.parseUpstreamSetCookiesHeader(rawCookies)
        assertEquals(6, decoded.size)
        val sanitized = decoded.mapNotNull {
            DesktopWorkbenchLoopbackProxy.sanitizeSetCookieForLoopback(it, rejectReservedGatewayCookies = true)
        }
        assertEquals(listOf("app_sid=ok; Path=/; HttpOnly", "theme=dark; Path=/"), sanitized)
    }

    @Test
    fun requestBodyFramingAndNulBootstrapTarget_rejectSmugglingAndMalformedHeaders() {
        assertEquals(
            "/?view=desktop&embed=app",
            DesktopWorkbenchLoopbackProxy.sanitizeBootstrapTarget("/ok\u0000evil")
        )

        // Valid cases
        assertEquals(
            DesktopWorkbenchLoopbackProxy.BodyFraming.Fixed(0),
            DesktopWorkbenchLoopbackProxy.resolveRequestBodyFraming(emptyMap())
        )
        assertEquals(
            DesktopWorkbenchLoopbackProxy.BodyFraming.Fixed(128),
            DesktopWorkbenchLoopbackProxy.resolveRequestBodyFraming(mapOf("content-length" to listOf("128")))
        )
        assertEquals(
            DesktopWorkbenchLoopbackProxy.BodyFraming.Fixed(128),
            DesktopWorkbenchLoopbackProxy.resolveRequestBodyFraming(mapOf("content-length" to listOf("128", "128")))
        )
        assertEquals(
            DesktopWorkbenchLoopbackProxy.BodyFraming.Chunked,
            DesktopWorkbenchLoopbackProxy.resolveRequestBodyFraming(mapOf("transfer-encoding" to listOf("chunked")))
        )

        // Smuggling / desync rejection cases
        val invalidHeaderSets = listOf(
            mapOf("transfer-encoding" to listOf("chunked"), "content-length" to listOf("5")),
            mapOf("transfer-encoding" to listOf(""), "content-length" to listOf("5")),
            mapOf("transfer-encoding" to listOf("")),
            mapOf("transfer-encoding" to listOf("chunked,")),
            mapOf("transfer-encoding" to listOf("gzip, chunked")),
            mapOf("transfer-encoding" to listOf("identity")),
            mapOf("content-length" to listOf("")),
            mapOf("content-length" to listOf(",")),
            mapOf("content-length" to listOf("10, ")),
            mapOf("content-length" to listOf("10", "20")),
            mapOf("content-length" to listOf("-1")),
            mapOf("content-length" to listOf("+10")),
            mapOf("content-length" to listOf("abc")),
            mapOf("content-length" to listOf("999999999999999999999999")),
            mapOf("content-length" to listOf("${64 * 1024 * 1024 + 1}"))
        )
        for (headers in invalidHeaderSets) {
            val threw = try {
                DesktopWorkbenchLoopbackProxy.resolveRequestBodyFraming(headers)
                false
            } catch (_: java.io.IOException) {
                true
            }
            assertTrue("Expected IOException for invalid framing headers: $headers", threw)
        }

        // Valid chunked body with chunk extension
        val validChunked = "5;ext=1\r\nhello\r\n0\r\n\r\n".toByteArray(Charsets.ISO_8859_1)
        assertEquals(
            "hello",
            DesktopWorkbenchLoopbackProxy.readChunkedBody(ByteArrayInputStream(validChunked)).toString(Charsets.UTF_8)
        )

        // Malformed chunked bodies: signed '+5', non-empty trailing bytes after chunk data, premature EOF after chunk
        val invalidChunkedBodies = listOf(
            "+5\r\nhello\r\n0\r\n\r\n",
            "-1\r\n0\r\n\r\n",
            "5\r\nhelloGARBAGE\r\n0\r\n\r\n",
            "5\r\nhello",
            "5\r\nhello\r\n0\r\n"
        )
        for (raw in invalidChunkedBodies) {
            val threw = try {
                DesktopWorkbenchLoopbackProxy.readChunkedBody(ByteArrayInputStream(raw.toByteArray(Charsets.ISO_8859_1)))
                false
            } catch (_: java.io.IOException) {
                true
            }
            assertTrue("Expected IOException for malformed chunked body: ${raw.replace("\r\n", "\\r\\n")}", threw)
        }
    }
}
