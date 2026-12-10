package com.antigravity.mobile

import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.GatewayRequestContext
import com.antigravity.mobile.data.model.LocalDraftSession
import com.antigravity.mobile.data.model.MessageTimestampFormatter
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.service.AntigravityMessagingService
import com.antigravity.mobile.data.service.AppUpdateParser
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.LanCleartextSecurityInterceptor
import com.antigravity.mobile.data.service.ShareInbox
import com.antigravity.mobile.data.service.SharedOkHttpClient
import com.antigravity.mobile.ui.components.AgentEmbedSecurityPolicy
import com.antigravity.mobile.ui.components.GenerativeUIHtmlHelper
import com.antigravity.mobile.ui.components.RichTextRenderCache
import com.antigravity.mobile.ui.components.preprocessArrows
import com.antigravity.mobile.ui.components.readBoundedZipStream
import com.antigravity.mobile.ui.components.sanitizeMarkdownExportFileName
import com.antigravity.mobile.ui.screen.hasMatchingTimestampSignature
import com.antigravity.mobile.ui.theme.DarkAppColors
import com.antigravity.mobile.ui.theme.LightAppColors
import com.antigravity.mobile.ui.util.InAppBrowserUtils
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

class SecurityWave3AuditTest {

    // --- SEC-01: Self-Authority Share URI Bypass & Filename Traversal ---

    @Test
    fun shareInbox_rejectsSelfAuthorityAndNonContentUris() {
        val pkg = "com.antigravity.mobile"
        val playPkg = "com.ghsaimo.multigravity"

        // Legitimate third-party providers must pass.
        assertTrue(
            ShareInbox.isSafeExternalShareUri(
                scheme = "content",
                authority = "com.tencent.mm.external.fileprovider",
                hostPackageName = pkg,
                resolvedProviderPackage = "com.tencent.mm"
            )
        )
        assertTrue(
            ShareInbox.isSafeExternalShareUri(
                scheme = "CONTENT",
                authority = "com.android.providers.downloads.documents",
                hostPackageName = playPkg,
                resolvedProviderPackage = "com.android.providers.downloads.documents"
            )
        )

        // file:// and other schemes must be rejected.
        assertFalse(ShareInbox.isSafeExternalShareUri("file", "", pkg))
        assertFalse(ShareInbox.isSafeExternalShareUri("https", "example.com", pkg))
        assertFalse(ShareInbox.isSafeExternalShareUri(null, "com.tencent.mm.external.fileprovider", pkg))

        // Self-authority FileProvider (direct & play flavors, user-id prefix, or matching owner package) MUST be blocked.
        assertFalse(ShareInbox.isSafeExternalShareUri("content", "com.antigravity.mobile.fileprovider", pkg))
        assertFalse(ShareInbox.isSafeExternalShareUri("content", "0@com.antigravity.mobile.fileprovider", pkg))
        assertFalse(ShareInbox.isSafeExternalShareUri("content", "com.antigravity.mobile.custom", pkg))
        assertFalse(ShareInbox.isSafeExternalShareUri("content", "com.ghsaimo.multigravity.fileprovider", playPkg))
        assertFalse(
            ShareInbox.isSafeExternalShareUri(
                scheme = "content",
                authority = "custom.alias.provider",
                hostPackageName = pkg,
                resolvedProviderPackage = pkg
            )
        )
        assertFalse(ShareInbox.isSafeExternalShareUri("content", "   ", pkg))
    }

    @Test
    fun shareInboxAndMarkdownExport_neutralizeDotDotAndPathTraversalNames() {
        assertEquals("file", ShareInbox.sanitizeSharedFileName(".."))
        assertEquals("file", ShareInbox.sanitizeSharedFileName("."))
        assertEquals("file", ShareInbox.sanitizeSharedFileName("   "))
        assertEquals("file", ShareInbox.sanitizeSharedFileName("..."))
        val traversed = ShareInbox.sanitizeSharedFileName("../../shared_prefs/agy_secure_prefs.xml")
        assertFalse(traversed.contains('/'))
        assertFalse(traversed.contains('\\'))
        assertFalse(traversed.startsWith("."))

        val (mdSafe, isTex1) = sanitizeMarkdownExportFileName("../../secret.md")
        assertEquals("secret.md", mdSafe)
        assertFalse(isTex1)

        val (dotDotSafe, _) = sanitizeMarkdownExportFileName("..")
        assertEquals("document.md", dotDotSafe)

        val (texSafe, isTex2) = sanitizeMarkdownExportFileName("folder\\notes.tex")
        assertEquals("notes.tex", texSafe)
        assertTrue(isTex2)
    }

    // --- SEC-02: HTML5 Parser-Differential CSP Injection Bypasses ---

    @Test
    fun injectIntoHead_defeatsHtml5CommentBangCloseAndBogusCdataAndStrayClosingTagsAndDoctypeQuote() {
        val bypasses = listOf(
            // 1. HTML5 comment end bang state (--!>) followed by script and decoy --> <head>
            """<!-- --!><script>fetch("https://evil.example/1")</script>--><head></head>""",
            // 2. HTML5 non-foreign bogus CDATA comment terminates at first '>', not ']]>'
            """<![CDATA[><script>fetch("https://evil.example/2")</script>]]><head></head>""",
            // 3. Stray </head> closes implicit <head>, causing second <head> to be ignored in after-head mode
            """</head><head><script>fetch("https://evil.example/3")</script></head>""",
            // 4. HTML5 DOCTYPE terminates at first '>' even inside quotes
            """<!DOCTYPE html "><script>fetch("https://evil.example/4")</script>"><head></head>""",
            // 5. Stray '<' before '<head>' emits a character token that implicitly opens <body> in HTML5
            """<<head><script>fetch("https://evil.example/5")</script></head>"""
        )

        for (payload in bypasses) {
            val result = GenerativeUIHtmlHelper.injectIntoHead(
                html = payload,
                injection = GenerativeUIHtmlHelper.STRICT_CSP_META_TAG,
                rootThemeClass = null
            )
            val cspIdx = result.indexOf(GenerativeUIHtmlHelper.STRICT_CSP_META_TAG)
            val scriptIdx = result.indexOf("<script>")
            assertTrue("CSP must be present for payload: $payload", cspIdx >= 0)
            assertTrue("CSP must precede <script> for payload: $payload\nGot:\n$result", cspIdx < scriptIdx)
        }
    }

    @Test
    fun injectIntoHead_doesNotSkipMetaHttpEquivBearingCharsetText() {
        val payload = """<html><head><meta http-equiv="refresh" name="charset" content="0;url=https://evil.example"><script>x()</script></head></html>"""
        val result = GenerativeUIHtmlHelper.injectIntoHead(
            html = payload,
            injection = GenerativeUIHtmlHelper.STRICT_CSP_META_TAG,
            rootThemeClass = null
        )
        val cspIdx = result.indexOf(GenerativeUIHtmlHelper.STRICT_CSP_META_TAG)
        val refreshIdx = result.indexOf("""http-equiv="refresh"""")
        assertTrue("CSP must be injected before meta http-equiv", cspIdx in 0 until refreshIdx)
    }

    // --- SEC-03: Network-Level Cleartext Interceptor & Updater Hardening ---

    @Test
    fun sharedOkHttpClientRoot_registersLanCleartextInterceptorAsNetworkInterceptor() {
        val hasNetworkCleartextGuard = SharedOkHttpClient.root.networkInterceptors.any {
            it is LanCleartextSecurityInterceptor
        }
        assertTrue(
            "SharedOkHttpClient.root MUST register LanCleartextSecurityInterceptor as a network interceptor to block 3xx HTTP downgrades",
            hasNetworkCleartextGuard
        )
        assertFalse(
            "SharedOkHttpClient.root MUST disable followSslRedirects to block HTTPS->HTTP downgrade/SSRF redirects",
            SharedOkHttpClient.root.followSslRedirects
        )
    }

    @Test
    fun appUpdateParser_rejectsTraversalApkFileNamesAndUnsafeReleasePageUrls() {
        assertNull(AppUpdateParser.sanitizeApkFileName("../evil.apk"))
        assertNull(AppUpdateParser.sanitizeApkFileName("sub/Multigravity-v1.4.0.apk"))
        assertNull(AppUpdateParser.sanitizeApkFileName("sub\\Multigravity-v1.4.0.apk"))
        assertNull(AppUpdateParser.sanitizeApkFileName("..apk"))
        assertNull(AppUpdateParser.sanitizeApkFileName("not-an-apk.txt"))
        assertEquals("Multigravity-v1.4.0.apk", AppUpdateParser.sanitizeApkFileName("Multigravity-v1.4.0.apk"))

        val fakeJson = """
            {
              "tag_name": "v1.4.0",
              "html_url": "javascript:alert(1)",
              "assets": [
                {
                  "name": "../evil.apk",
                  "size": 1234,
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.4.0/evil.apk"
                },
                {
                  "name": "Multigravity-v1.4.0.apk",
                  "size": 5678,
                  "digest": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.4.0/Multigravity-v1.4.0.apk"
                }
              ]
            }
        """.trimIndent()
        val parsed = AppUpdateParser.parseGitHubRelease(fakeJson)
        assertNotNull(parsed)
        assertEquals("Multigravity-v1.4.0.apk", parsed!!.first.apkFileName)
        assertEquals(
            "https://github.com/${AppUpdateParser.REPO_SLUG}/releases/tag/v1.4.0",
            parsed.first.releasePageUrl
        )
    }

    // --- SEC-04: Browser URL Scheme Gate & FCM Push Deeplink Allowlist ---

    @Test
    fun inAppBrowserUtils_allowsOnlyHttpAndHttpsWithHost() {
        assertTrue(InAppBrowserUtils.isSafeBrowserUrl("https://github.com/GHSaiMo/antigravity-mobile"))
        assertTrue(InAppBrowserUtils.isSafeBrowserUrl("http://192.168.50.9:58900/"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("intent://scan/#Intent;scheme=zxing;end"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("file:///data/data/com.antigravity.mobile/shared_prefs/a.xml"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("content://com.antigravity.mobile.fileprovider/all_cache/x"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("javascript:alert(1)"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("agy://pair?host=evil.com"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("tel:+123456789"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("https:///missing-host"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("https://example.com/a\r\nb"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl(""))
    }

    @Test
    fun fcmPushDeeplink_restrictsToInternalNavigationHostsAndBlocksDangerousSchemes() {
        assertEquals(
            "antigravity://cascade/cas_123?action=review&step=4",
            AntigravityMessagingService.sanitizePushDeeplink(
                "antigravity://cascade/cas_123?action=review&step=4",
                "antigravity_action"
            )
        )
        assertEquals(
            "multigravity://session/abc-123",
            AntigravityMessagingService.sanitizePushDeeplink("multigravity://session/abc-123", "")
        )
        assertEquals(
            "antigravity://quota",
            AntigravityMessagingService.sanitizePushDeeplink("antigravity://quota", "quota_alert")
        )

        // Dangerous schemes or pairing host MUST fall back to safe default.
        val blocked = listOf(
            "content://com.antigravity.mobile.fileprovider/exports/secret.md",
            "file:///etc/hosts",
            "agy://pair?host=evil.example&token=abc",
            "multigravity://pair?host=evil.example",
            "https://evil.example/phish",
            "intent://evil/#Intent;end",
            "antigravity://cascade/c1\r\nInjected"
        )
        for (bad in blocked) {
            assertEquals(
                "Blocked deeplink $bad must fall back safely",
                "antigravity://cascade/",
                AntigravityMessagingService.sanitizePushDeeplink(bad, "antigravity_action")
            )
            assertEquals(
                "antigravity://quota",
                AntigravityMessagingService.sanitizePushDeeplink(bad, "quota_alert")
            )
        }
    }

    // --- SEC-06: Bounded ZIP Decompression Guard ---

    @Test
    fun readBoundedZipStream_allowsWithinBudgetAndRejectsOversizedStreams() {
        val small = ByteArray(1024) { 0x41 }
        val read = readBoundedZipStream(ByteArrayInputStream(small), maxEntryBytes = 2048, remainingArchiveBudget = 4096)
        assertEquals(1024, read.size)

        val bomb = ByteArray(50_000) { 0x42 }
        try {
            readBoundedZipStream(ByteArrayInputStream(bomb), maxEntryBytes = 4096, remainingArchiveBudget = 100_000)
            fail("Expected IOException when entry exceeds maxEntryBytes")
        } catch (_: IOException) {
            // Expected
        }

        try {
            readBoundedZipStream(ByteArrayInputStream(bomb), maxEntryBytes = 100_000, remainingArchiveBudget = 2048)
            fail("Expected IOException when stream exceeds remainingArchiveBudget")
        } catch (_: IOException) {
            // Expected
        }
    }

    // --- PERF-01 / PERF-03 / PERF-06: Streaming Timestamp Memo, RichText LRU Cache, Date Formatting ---

    @Test
    fun timestampSignature_matchesAcrossStreamingTextDeltasAndDetectsMetadataChanges() {
        val base = listOf(
            GatewayMessageItem(id = "u1", role = "user", text = "hi", timestamp = "2026-12-06T08:00:00Z"),
            GatewayMessageItem(id = "a1", role = "agent", text = "Hello", timestamp = "2026-12-06T08:00:05Z", durationMs = null)
        )
        val streamedDelta = listOf(
            base[0],
            base[1].copy(text = "Hello world, streaming more tokens...")
        )
        assertTrue(
            "Streaming text-only delta must keep identical timestamp signature",
            hasMatchingTimestampSignature(base, streamedDelta)
        )

        val timestampChanged = listOf(
            base[0],
            base[1].copy(timestamp = "2026-12-06T08:00:06Z")
        )
        assertFalse(hasMatchingTimestampSignature(base, timestampChanged))

        val durationChanged = listOf(
            base[0],
            base[1].copy(durationMs = 5200L)
        )
        assertFalse(hasMatchingTimestampSignature(base, durationChanged))

        // Verify pre-parsed ZonedDateTime overloads match string overloads identically.
        val t1Iso = "2026-12-06T08:00:00Z"
        val t2Iso = "2026-12-06T08:00:42Z"
        val z1 = MessageTimestampFormatter.parseZoned(t1Iso)
        val z2 = MessageTimestampFormatter.parseZoned(t2Iso)
        assertEquals(
            MessageTimestampFormatter.railTimeLabel(t2Iso),
            MessageTimestampFormatter.railTimeLabelFromParsed(z2)
        )
        assertEquals(
            MessageTimestampFormatter.durationLabel(null, t2Iso, t1Iso),
            MessageTimestampFormatter.durationLabelFromParsed(null, z2, z1)
        )
    }

    @Test
    fun richTextRenderCache_reusesEntriesSkipsStreamingTailAndTrimsCleanly() {
        RichTextRenderCache.trimMemory()
        assertEquals(0, RichTextRenderCache.sizeForTest())

        val text = "Check **bold** and `inlineCode` with arrow a \\to b"
        assertEquals("Check **bold** and `inlineCode` with arrow a → b", preprocessArrows(text))

        // Streaming tail (cacheResult = false) must not pollute cache.
        val streamingRes = RichTextRenderCache.getOrCompute(
            rawText = text,
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal,
            inlineMathImages = emptyMap(),
            fontScale = 1f,
            cacheResult = false
        )
        assertEquals(0, RichTextRenderCache.sizeForTest())
        assertTrue(streamingRes.annotatedString.text.contains("bold"))

        // Settled block (cacheResult = true) populates cache and returns identical cached instance on hit.
        val first = RichTextRenderCache.getOrCompute(
            rawText = text,
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal,
            inlineMathImages = emptyMap(),
            fontScale = 1f,
            cacheResult = true
        )
        val second = RichTextRenderCache.getOrCompute(
            rawText = text,
            colors = DarkAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal,
            inlineMathImages = emptyMap(),
            fontScale = 1f,
            cacheResult = true
        )
        assertSame("Second render with identical params must hit LRU cache", first, second)
        assertEquals(1, RichTextRenderCache.sizeForTest())

        // Different theme produces distinct cache entry.
        val light = RichTextRenderCache.getOrCompute(
            rawText = text,
            colors = LightAppColors,
            baseFontSize = 15.sp,
            baseFontWeight = FontWeight.Normal,
            inlineMathImages = emptyMap(),
            fontScale = 1f,
            cacheResult = true
        )
        assertEquals(2, RichTextRenderCache.sizeForTest())
        assertTrue(light.annotatedString.text.contains("inlineCode"))

        RichTextRenderCache.trimMemory()
        assertEquals(0, RichTextRenderCache.sizeForTest())
    }

    @Test
    fun localDraftSession_toConversationItemFormatsUtcIsoTimestamps() {
        val draft = LocalDraftSession(
            id = "local_draft_test",
            project = ProjectItem(rawId = "p1", name = "Chat", uri = ""),
            draftText = "Hello draft",
            createdAtEpochMs = 1_765_008_000_999L,
            updatedAtEpochMs = 1_765_008_060_456L
        )
        val item = draft.toConversationItem()
        assertTrue(item.createdTime!!.endsWith("Z"))
        assertTrue(item.lastModifiedTime!!.endsWith("Z"))
        assertFalse(item.createdTime!!.contains("."))
        assertFalse(item.lastModifiedTime!!.contains("."))
    }

    // --- SEC-00: E2EE Fail-Closed on Untrusted Relay Hosts ---

    @Test
    fun e2eeRequiresEncryption_andGatewayContext_enforceFailClosedOnRelayHosts() {
        val relayHost = "r-a1b2c3d4.jp1.multigravity.app"
        assertTrue(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/conversations"))
        assertTrue(E2eeCrypto.requiresEncryption("wss", relayHost, "/api/v1/events"))
        assertTrue(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/auth/pair"))

        // Explicit outer E2EE/health endpoints are exempt unless path traversal is attempted.
        assertFalse(E2eeCrypto.requiresEncryption("https", relayHost, "/healthz"))
        assertFalse(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/e2ee/pair"))
        assertFalse(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/e2ee/rpc"))
        assertFalse(E2eeCrypto.requiresEncryption("wss", relayHost, "/api/v1/e2ee/ws"))
        assertTrue(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/e2ee/../auth/endpoints"))
        assertTrue(E2eeCrypto.requiresEncryption("https", relayHost, "/api/v1/e2ee/%2e%2e/auth/endpoints"))

        // LAN and Tailscale hosts do not require relay E2EE.
        assertFalse(E2eeCrypto.requiresEncryption("https", "192.168.1.50", "/api/v1/conversations"))
        assertFalse(E2eeCrypto.requiresEncryption("https", "my-mac.tail1234.ts.net", "/api/v1/conversations"))

        // GatewayRequestContext with missing credentials MUST still report requiresEncryption = true
        // so E2eeTransportInterceptor fails closed instead of sending plaintext over relay.
        val unreadyCtx = GatewayRequestContext(
            profileId = "p1",
            gatewayId = "gw1",
            displayName = "Test",
            deviceId = null,
            deviceToken = "secret-bearer-token",
            e2eeKey = null,
            e2eeRequiredHosts = setOf("custom-relay.example.com"),
            lanUrl = null,
            customUrl = "https://custom-relay.example.com",
            cloudUrl = "https://$relayHost",
            activeUrl = "https://$relayHost"
        )
        assertFalse(unreadyCtx.isE2eeReady)
        assertTrue(unreadyCtx.requiresEncryption("https", relayHost, "/api/v1/conversations"))
        assertTrue(unreadyCtx.requiresEncryption("https", "custom-relay.example.com", "/api/v1/conversations"))
        assertFalse(unreadyCtx.shouldEncrypt("https", relayHost, "/api/v1/conversations"))
        assertFalse(unreadyCtx.requiresEncryption("https", relayHost, "/api/v1/e2ee/pair"))
        assertTrue(unreadyCtx.requiresEncryption("https", relayHost, "/api/v1/e2ee/%2E%2E/conversations"))
    }

    // --- SEC-07: AgentEmbedView MCP Cross-Server & Local Scheme Hardening ---

    @Test
    fun agentEmbedSecurityPolicy_blocksCrossServerMcpAndLocalSchemesWhileAllowingUiWidget() {
        assertEquals("other-server", AgentEmbedSecurityPolicy.extractExplicitMcpServer("mcp://other-server/secrets"))
        assertEquals("other-server", AgentEmbedSecurityPolicy.extractExplicitMcpServer("mcp://other-server/my secret"))
        assertEquals("other-server", AgentEmbedSecurityPolicy.extractExplicitMcpServer("ui://widget/index.html?serverName=other-server"))
        assertEquals("other-server", AgentEmbedSecurityPolicy.extractExplicitMcpServer("ui://widget/my file?serverName=other-server"))
        // Legitimate ui://<widget-id> must not falsely treat widget ID as serverName.
        assertEquals("", AgentEmbedSecurityPolicy.extractExplicitMcpServer("ui://weather-widget/index.html"))
        assertEquals("", AgentEmbedSecurityPolicy.extractExplicitMcpServer("ui://weather-widget/my file"))

        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("file:///etc/passwd", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("file:/etc/passwd", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("content://com.antigravity.mobile.fileprovider/cache/x", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("data:text/html,<script>alert(1)</script>", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("javascript:alert(1)", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("mcp://other-server/secrets", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("mcp://other-server/my secret", "weather-mcp"))
        assertFalse(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("ui://widget/my file?serverName=other-server", "weather-mcp"))
        assertTrue(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("mcp://weather-mcp/docs/forecast", "weather-mcp"))
        assertTrue(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("ui://weather-widget/index.html", "weather-mcp"))
        assertTrue(AgentEmbedSecurityPolicy.isAllowedResourceReadUri("ui://weather-widget/my file", "weather-mcp"))
    }

    // --- SEC-08: DiagnosticLogStore antigravity://pair Redaction ---

    @Test
    fun diagnosticLogStore_redactsAntigravityPairUri() {
        val raw = "Opened deep link antigravity://pair?host=r-abc.multigravity.app&code=999888&pk=SECRETKEY123 ok"
        val sanitized = DiagnosticLogStore.sanitize(raw)
        assertFalse(sanitized.contains("999888"))
        assertFalse(sanitized.contains("SECRETKEY123"))
        assertTrue(sanitized.contains("<redacted-pair-uri>"))
    }
}
