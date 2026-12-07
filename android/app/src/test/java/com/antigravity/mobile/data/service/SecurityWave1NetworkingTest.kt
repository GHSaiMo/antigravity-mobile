package com.antigravity.mobile.data.service

import okhttp3.Request
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SecurityWave1NetworkingTest {

    // --- Finding #11: Strict IPv4 Parsing in isLanHost ---

    @Test
    fun isLanHost_rejectsSpoofedNumericPrefixDomainsAndMalformedIpv4() {
        val spoofedOrInvalid = listOf(
            "10.attacker.com",
            "192.168.attacker.com",
            "172.16.attacker.com",
            "127.attacker.com",
            "172.16.1.1.attacker.com",
            "10.0.0.256",
            "192.168.1.999",
            "127.0.0.256",
            "172.16.0.256",
            "010.0.0.1",
            "+10.0.0.1",
            "10.0.0.-1",
            "10.0.0.",
            "10.0.0",
            "172.15.0.1",
            "172.32.0.1",
            "192.167.1.1",
            ".local",
            "8.8.8.8",
            "1.1.1.1",
            "example.com"
        )
        for (host in spoofedOrInvalid) {
            assertFalse("Expected isLanHost($host) == false", ConnectionManager.isLanHost(host))
        }
    }

    @Test
    fun isLanHost_acceptsValidPrivateIpv4Ipv6LocalhostAndMdns() {
        val valid = listOf(
            "10.0.0.1",
            "10.255.255.254",
            "127.0.0.1",
            "127.0.1.1",
            "172.16.0.1",
            "172.31.255.254",
            "192.168.0.1",
            "192.168.50.99",
            "[192.168.1.10]",
            "localhost",
            "mac-studio.local",
            "::1",
            "fc00::1",
            "fd12:3456:789a::1",
            "fe80::1",
            "fe80::1%wlan0",
            "[fd00::1]"
        )
        for (host in valid) {
            assertTrue("Expected isLanHost($host) == true", ConnectionManager.isLanHost(host))
        }
        assertNotNull(ConnectionManager.parseStrictIpv4Octets("192.168.50.9"))
        assertNull(ConnectionManager.parseStrictIpv4Octets("192.168.attacker.com"))
        assertNull(ConnectionManager.parseStrictIpv4Octets("10.0.0.256"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://10.attacker.com:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://192.168.attacker.com:58900"))
    }

    // --- Finding #10: Harden X-Antigravity-Cloud-URL & X-Antigravity-Lan-URL Self-Healing ---

    @Test
    fun isValidAdvertisedCloudUrl_blocksTrycloudflareWildcardAndMultiTenantSiblings() {
        // Hardcoded .trycloudflare.com wildcard allowlist must be removed.
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://attacker-tunnel.trycloudflare.com",
                configuredEndpoints = emptyList(),
                trustedByE2ee = false
            )
        )
        // Sibling subdomain matching must be blocked on trycloudflare.com.
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://attacker-tunnel.trycloudflare.com",
                configuredEndpoints = listOf("https://my-gateway.trycloudflare.com"),
                trustedByE2ee = false
            )
        )
        // Exact configured host remains accepted.
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://my-gateway.trycloudflare.com",
                configuredEndpoints = listOf("https://my-gateway.trycloudflare.com"),
                trustedByE2ee = false
            )
        )

        val pairedEndpoints = listOf(
            "http://192.168.50.9:58900",
            "https://r-a1b2c3d4.jp1.multigravity.app"
        )
        // Non-matching SIDs / arbitrary subdomains on multigravity.app and jiuge.space must be rejected.
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://r-deadbeef.hk1.multigravity.app",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://evil.multigravity.app",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://r-deadbeef.jp1.jiuge.space",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://deadbeef.jiuge.space",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )

        // Matching SID on managed suffixes is accepted.
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://r-a1b2c3d4.hk1.multigravity.app",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://a1b2c3d4.jiuge.space",
                configuredEndpoints = pairedEndpoints,
                trustedByE2ee = false
            )
        )

        // Private user-owned domain sibling migration still works.
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://mgy2.mycorp.example",
                configuredEndpoints = listOf("https://mgy1.mycorp.example"),
                trustedByE2ee = false
            )
        )

        // E2EE-authenticated header is trusted for valid public HTTPS URLs, never HTTP/LAN/userInfo.
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://r-99887766.us1.multigravity.app",
                configuredEndpoints = emptyList(),
                trustedByE2ee = true
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "http://r-99887766.us1.multigravity.app",
                configuredEndpoints = emptyList(),
                trustedByE2ee = true
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                raw = "https://user:pass@r-99887766.us1.multigravity.app",
                configuredEndpoints = emptyList(),
                trustedByE2ee = true
            )
        )
    }

    @Test
    fun wouldDowngradeE2eeRoute_blocksUntrustedDowngradeFromE2eeToCleartextCloud() {
        val existingE2ee = listOf("https://r-a1b2c3d4.hk1.multigravity.app")
        // Non-E2EE header attempting to downgrade E2EE-ready device to non-E2EE tunnel must be blocked.
        assertTrue(
            ConnectionManager.wouldDowngradeE2eeRoute(
                advertisedHost = "a1b2c3d4.jiuge.space",
                existingEndpoints = existingE2ee,
                isE2eeReady = true,
                trustedByE2ee = false
            )
        )
        // E2EE -> E2EE migration is allowed.
        assertFalse(
            ConnectionManager.wouldDowngradeE2eeRoute(
                advertisedHost = "r-a1b2c3d4.jp1.multigravity.app",
                existingEndpoints = existingE2ee,
                isE2eeReady = true,
                trustedByE2ee = false
            )
        )
        // E2EE-decrypted header is trusted.
        assertFalse(
            ConnectionManager.wouldDowngradeE2eeRoute(
                advertisedHost = "a1b2c3d4.jiuge.space",
                existingEndpoints = existingE2ee,
                isE2eeReady = true,
                trustedByE2ee = true
            )
        )
    }

    @Test
    fun routeFailoverInterceptor_outerHeaderConsumptionPolicyEnforces2xxAuthPathAndRelayBlock() {
        val authedLanReq = Request.Builder()
            .url("http://192.168.50.9:58900/api/v1/conversations")
            .header("Authorization", "Bearer dev-token-123")
            .build()
        assertTrue(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 200))
        assertTrue(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 204))
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 302))
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 401))
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 403))
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(authedLanReq, 500))

        // Unauthenticated requests must never mutate endpoints.
        val unauthedLanReq = Request.Builder()
            .url("http://192.168.50.9:58900/api/v1/conversations")
            .build()
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(unauthedLanReq, 200))

        // Excluded paths must never mutate endpoints even on HTTP 200 with Authorization.
        for (path in listOf("/healthz", "/readyz", "/api/v1/auth/pair", "/api/v1/e2ee/pair")) {
            val excludedReq = Request.Builder()
                .url("http://192.168.50.9:58900$path")
                .header("Authorization", "Bearer dev-token-123")
                .build()
            assertFalse(
                "Expected excluded path $path to block outer header healing",
                RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(excludedReq, 200)
            )
        }

        // CRITICAL: E2EE / relay hosts must NEVER consume cleartext outer headers.
        val relayReq = Request.Builder()
            .url("https://r-a1b2c3d4.hk1.multigravity.app/api/v1/conversations")
            .header("Authorization", "Bearer dev-token-123")
            .build()
        assertFalse(RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(relayReq, 200))

        val customRelayReq = Request.Builder()
            .url("https://relay.mycorp.example/api/v1/conversations")
            .header("Authorization", "Bearer dev-token-123")
            .build()
        assertFalse(
            RouteFailoverInterceptor.shouldConsumeOuterAdvertisedHeaders(
                request = customRelayReq,
                statusCode = 200,
                configuredRelayServerUrl = "https://relay.mycorp.example"
            )
        )
    }
}
