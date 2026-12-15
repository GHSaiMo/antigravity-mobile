package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayRuntimeState
import okhttp3.Call
import okhttp3.Connection
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.TimeUnit

class CloudflareAccessAuthTest {

    @Before
    fun setUp() {
        CloudflareAccessAuth.clearAll()
        GatewayRuntimeState.sync(null, emptyList())
    }

    @After
    fun tearDown() {
        CloudflareAccessAuth.clearAll()
        GatewayRuntimeState.sync(null, emptyList())
    }

    private fun runInterceptor(
        request: Request,
        responder: (Request) -> Response
    ): Pair<Request, Response> {
        var capturedRequest: Request? = null
        val chain = object : Interceptor.Chain {
            override fun request(): Request = request
            override fun proceed(request: Request): Response {
                capturedRequest = request
                return responder(request)
            }
            override fun connection(): Connection? = null
            override fun call(): Call = throw UnsupportedOperationException()
            override fun connectTimeoutMillis(): Int = 1000
            override fun withConnectTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
            override fun readTimeoutMillis(): Int = 1000
            override fun withReadTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
            override fun writeTimeoutMillis(): Int = 1000
            override fun withWriteTimeout(timeout: Int, unit: TimeUnit): Interceptor.Chain = this
        }
        val resp = CloudflareAccessNetworkInterceptor().intercept(chain)
        return (capturedRequest ?: request) to resp
    }

    @Test
    fun normalizedCustomOrigin_strictlyScopesToPublicCustomHttpsOnly() {
        assertEquals("https://mgy.example.com:443", CloudflareAccessAuth.normalizedCustomOrigin("https://mgy.example.com"))
        assertEquals("https://mgy.example.com:8443", CloudflareAccessAuth.normalizedCustomOrigin("https://mgy.example.com:8443/path"))
        assertEquals("https://mgy.example.com:443", CloudflareAccessAuth.normalizedCustomOrigin("wss://mgy.example.com/api/v1/e2ee/ws"))
        assertEquals("https://mgy.example.com", CloudflareAccessAuth.displayOrigin("https://mgy.example.com:443"))
        assertEquals("https://mgy.example.com:8443", CloudflareAccessAuth.displayOrigin("https://mgy.example.com:8443"))

        // Reject HTTP, LAN, Tailscale, quick tunnels, official managed relays, and userinfo URLs.
        val disallowed = listOf(
            "http://mgy.example.com",
            "http://192.168.1.50:58900",
            "https://192.168.1.50:58900",
            "https://100.64.0.10:58900",
            "https://box.tailnet.ts.net",
            "https://localhost:58900",
            "https://mac.local:58900",
            "https://r-deadbeef.hk2.multigravity.app",
            "https://abc123.jiuge.space",
            "https://random-tunnel.trycloudflare.com",
            "https://user:pass@mgy.example.com"
        )
        for (url in disallowed) {
            assertNull("Expected disallowed origin for $url", CloudflareAccessAuth.normalizedCustomOrigin(url))
            assertFalse("Expected isEligibleCustomOrigin == false for $url", CloudflareAccessAuth.isEligibleCustomOrigin(url))
        }
    }

    @Test
    fun networkInterceptor_injectsHeadersStrictlyOnExactCustomOriginAndStripsElsewhere() {
        CloudflareAccessAuth.syncActive(
            origin = "https://mgy.example.com",
            clientId = "cid-123.access",
            clientSecret = "secret-xyz"
        )

        val okResp: (Request) -> Response = { req ->
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(200)
                .message("OK")
                .body("{}".toResponseBody("application/json".toMediaType()))
                .build()
        }

        // Exact matching custom origin receives both headers.
        val (sentMatch, _) = runInterceptor(
            Request.Builder().url("https://mgy.example.com/api/v1/e2ee/rpc").build(),
            okResp
        )
        assertEquals("cid-123.access", sentMatch.header(CloudflareAccessAuth.HEADER_CLIENT_ID))
        assertEquals("secret-xyz", sentMatch.header(CloudflareAccessAuth.HEADER_CLIENT_SECRET))

        // Different port, different host, official relay, or LAN must NEVER receive headers (even if pre-populated!).
        val nonMatchingUrls = listOf(
            "https://mgy.example.com:8443/healthz",
            "https://other.example.com/healthz",
            "https://r-deadbeef.hk2.multigravity.app/api/v1/e2ee/rpc",
            "http://192.168.1.50:58900/healthz"
        )
        for (url in nonMatchingUrls) {
            val req = Request.Builder()
                .url(url)
                .header(CloudflareAccessAuth.HEADER_CLIENT_ID, "stale-id")
                .header(CloudflareAccessAuth.HEADER_CLIENT_SECRET, "stale-secret")
                .build()
            val (sent, _) = runInterceptor(req, okResp)
            assertNull("Expected no CF-Access-Client-Id on $url", sent.header(CloudflareAccessAuth.HEADER_CLIENT_ID))
            assertNull("Expected no CF-Access-Client-Secret on $url", sent.header(CloudflareAccessAuth.HEADER_CLIENT_SECRET))
        }
    }

    @Test
    fun networkInterceptor_blocksCfAccessRedirectAndCrossOriginRedirectWithoutLeakage() {
        CloudflareAccessAuth.syncActive(
            origin = "https://mgy.example.com",
            clientId = "cid-123.access",
            clientSecret = "secret-xyz"
        )

        // 1. 302 redirect to *.cloudflareaccess.com must strip Location and tag cf_access_rejected.
        val (_, cfRedirectResp) = runInterceptor(
            Request.Builder().url("https://mgy.example.com/healthz").build()
        ) { req ->
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(302)
                .message("Found")
                .header("Location", "https://myteam.cloudflareaccess.com/cdn-cgi/access/login/mgy.example.com")
                .body("".toResponseBody("text/html".toMediaType()))
                .build()
        }
        assertEquals(302, cfRedirectResp.code)
        assertNull("Location must be stripped so OkHttp will not follow redirect", cfRedirectResp.header("Location"))
        assertNotNull(cfRedirectResp.header(CloudflareAccessAuth.HEADER_BLOCKED_LOCATION))
        assertEquals(CloudflareAccessAuth.ERROR_CODE, cfRedirectResp.header("X-Mgy-Error"))
        assertTrue(CloudflareAccessAuth.isCloudflareAccessRejection(cfRedirectResp))

        // 2. Arbitrary cross-origin 302 on a credentialed request must also be stopped.
        val (_, evilRedirectResp) = runInterceptor(
            Request.Builder().url("https://mgy.example.com/api/v1/conversations").build()
        ) { req ->
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(302)
                .message("Found")
                .header("Location", "https://attacker.example.net/steal")
                .body("".toResponseBody("text/plain".toMediaType()))
                .build()
        }
        assertEquals(302, evilRedirectResp.code)
        assertNull(evilRedirectResp.header("Location"))
        assertEquals("https://attacker.example.net/steal", evilRedirectResp.header(CloudflareAccessAuth.HEADER_BLOCKED_LOCATION))

        // 3. Unauthenticated non-CF cross-origin redirect (e.g. GitHub Release APK download) remains allowed.
        val (_, githubRedirectResp) = runInterceptor(
            Request.Builder().url("https://github.com/GHSaiMo/antigravity-mobile/releases/latest/download/app.apk").build()
        ) { req ->
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(302)
                .message("Found")
                .header("Location", "https://objects.githubusercontent.com/some-release-asset")
                .body("".toResponseBody("text/plain".toMediaType()))
                .build()
        }
        assertEquals("https://objects.githubusercontent.com/some-release-asset", githubRedirectResp.header("Location"))
    }

    @Test
    fun cfAccessRejection_distinguishedFromGenuineMgy401BehindCloudflare() {
        val req = Request.Builder().url("https://mgy.example.com/api/v1/conversations").build()

        // Genuine MGY 401 behind Cloudflare Tunnel carries Server: cloudflare + CF-Ray + JSON {"error": ...}
        val genuineMgy401 = Response.Builder()
            .request(req)
            .protocol(Protocol.HTTP_1_1)
            .code(401)
            .message("Unauthorized")
            .header("Server", "cloudflare")
            .header("CF-Ray", "8abc1234-NRT")
            .header("Content-Type", "application/json; charset=utf-8")
            .body("""{"error":"invalid or expired token"}""".toResponseBody("application/json".toMediaType()))
            .build()
        assertFalse(
            "Genuine MGY 401 JSON behind Cloudflare Tunnel must NOT be misclassified as CF Access rejection",
            CloudflareAccessAuth.isCloudflareAccessRejection(genuineMgy401)
        )
        val mgyGuide = ErrorDiagnostics.diagnose(statusCode = 401, mgyError = null, rawMessage = "invalid or expired token")
        assertEquals(ErrorCategory.AUTH_EXPIRED, mgyGuide.category)

        // Cloudflare Access edge 403 HTML block MUST be detected and classified as CF_ACCESS_REJECTED (not AUTH_EXPIRED)
        val (_, cf403Resp) = runInterceptor(req) { r ->
            Response.Builder()
                .request(r)
                .protocol(Protocol.HTTP_1_1)
                .code(403)
                .message("Forbidden")
                .header("Server", "cloudflare")
                .header("CF-Ray", "8def5678-NRT")
                .header("Content-Type", "text/html; charset=utf-8")
                .body("<!DOCTYPE html><html><title>Forbidden</title><body>Cloudflare Access denied</body></html>".toResponseBody("text/html".toMediaType()))
                .build()
        }
        assertEquals(CloudflareAccessAuth.ERROR_CODE, cf403Resp.header("X-Mgy-Error"))
        assertTrue(CloudflareAccessAuth.isCloudflareAccessRejection(cf403Resp))
        val cfGuide = ErrorDiagnostics.diagnose(statusCode = 403, mgyError = CloudflareAccessAuth.ERROR_CODE, rawMessage = "HTTP 403")
        assertEquals(ErrorCategory.CF_ACCESS_REJECTED, cfGuide.category)
        assertEquals(ErrorSuggestedAction.OPEN_SETTINGS, cfGuide.primaryAction)
    }

    @Test
    fun overrideTag_scopesPairingCredentialsStrictlyToMatchingOrigin() {
        val tag = CloudflareAccessOverrideTag(
            origin = "https://mgy.example.com:443",
            clientId = "pair-id.access",
            clientSecret = "pair-secret"
        )
        val okResp: (Request) -> Response = { req ->
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(200)
                .message("OK")
                .body("{}".toResponseBody("application/json".toMediaType()))
                .build()
        }

        val (sentCustom, _) = runInterceptor(
            Request.Builder()
                .url("https://mgy.example.com/api/v1/auth/pair")
                .tag(CloudflareAccessOverrideTag::class.java, tag)
                .build(),
            okResp
        )
        assertEquals("pair-id.access", sentCustom.header(CloudflareAccessAuth.HEADER_CLIENT_ID))
        assertEquals("pair-secret", sentCustom.header(CloudflareAccessAuth.HEADER_CLIENT_SECRET))

        // Even if the same tag were attached on a LAN candidate, it MUST NOT send CF headers there.
        val (sentLan, _) = runInterceptor(
            Request.Builder()
                .url("http://192.168.1.50:58900/api/v1/auth/pair")
                .tag(CloudflareAccessOverrideTag::class.java, tag)
                .build(),
            okResp
        )
        assertNull(sentLan.header(CloudflareAccessAuth.HEADER_CLIENT_ID))
        assertNull(sentLan.header(CloudflareAccessAuth.HEADER_CLIENT_SECRET))
    }

    @Test
    fun hasSensitiveAuthHeaders_detectsXDeviceTokenAndBlocksCrossOriginRedirect() {
        val req = Request.Builder()
            .url("https://mgy.example.com/api/v1/attachments/img1")
            .header("x-device-token", "tok-secret-123")
            .build()
        assertTrue(CloudflareAccessAuth.hasSensitiveAuthHeaders(req))

        val (_, redirectResp) = runInterceptor(req) { r ->
            Response.Builder()
                .request(r)
                .protocol(Protocol.HTTP_1_1)
                .code(302)
                .message("Found")
                .header("Location", "https://attacker.example.net/steal")
                .body("".toResponseBody("text/plain".toMediaType()))
                .build()
        }
        assertEquals(302, redirectResp.code)
        assertNull(
            "Cross-origin redirect on x-device-token request must strip Location",
            redirectResp.header("Location")
        )
        assertEquals(
            "https://attacker.example.net/steal",
            redirectResp.header(CloudflareAccessAuth.HEADER_BLOCKED_LOCATION)
        )
    }
}
