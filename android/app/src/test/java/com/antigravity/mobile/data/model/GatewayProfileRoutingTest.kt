package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.ConnectionManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.InetAddress

class GatewayProfileRoutingTest {

    private fun sampleProfile(
        lanUrl: String? = "http://192.168.1.50:58900",
        customUrl: String? = null,
        cloudUrl: String? = "https://r-abc123.multigravity.app",
        activeUrl: String? = "https://r-abc123.multigravity.app"
    ) = GatewayProfile(
        id = "p1",
        storageNamespace = "p1",
        displayName = "Mac Studio",
        gatewayBaseUrl = activeUrl,
        lanServerUrl = lanUrl,
        customServerUrl = customUrl,
        primaryCloudUrl = cloudUrl
    )

    private fun sampleContext(
        lanUrl: String? = "http://192.168.1.50:58900",
        customUrl: String? = null,
        cloudUrl: String? = "https://r-abc123.multigravity.app",
        activeUrl: String? = "https://r-abc123.multigravity.app"
    ) = GatewayRequestContext(
        profileId = "p1",
        gatewayId = "gw_1234",
        displayName = "Mac Studio",
        deviceId = "dev_1",
        deviceToken = "tok_1",
        e2eeKey = null,
        e2eeRequiredHosts = emptySet(),
        lanUrl = lanUrl,
        customUrl = customUrl,
        cloudUrl = cloudUrl,
        activeUrl = activeUrl
    )

    @Test
    fun wifiPrioritizesLanFirst() {
        val profile = sampleProfile()
        assertEquals(
            listOf("http://192.168.1.50:58900", "https://r-abc123.multigravity.app"),
            profile.candidateUrls(isCellular = false, allowVpnLan = false)
        )
    }

    @Test
    fun plainCellularSkipsRfc1918LanOnlyHosts() {
        val profile = sampleProfile(
            lanUrl = "http://192.168.1.50:58900",
            customUrl = "http://10.0.0.8:58900",
            activeUrl = "http://192.168.1.50:58900"
        )
        assertEquals(
            listOf("https://r-abc123.multigravity.app"),
            profile.candidateUrls(isCellular = true, allowVpnLan = false)
        )
    }

    @Test
    fun plainCellularAllowsTailscaleAddressEvenInLanSlot() {
        val profile = sampleProfile(
            lanUrl = "http://100.88.12.34:58900",
            activeUrl = "https://r-abc123.multigravity.app"
        )
        assertEquals(
            listOf("https://r-abc123.multigravity.app", "http://100.88.12.34:58900"),
            profile.candidateUrls(isCellular = true, allowVpnLan = false)
        )
    }

    @Test
    fun cellularWithVpnDefersUnverifiedLanAfterCloud() {
        val profile = sampleProfile(
            lanUrl = "http://192.168.1.50:58900",
            activeUrl = "http://192.168.1.50:58900"
        )
        assertEquals(
            listOf("https://r-abc123.multigravity.app", "http://192.168.1.50:58900"),
            profile.candidateUrls(
                isCellular = true,
                allowVpnLan = true,
                verifiedLanCheck = { false }
            )
        )
    }

    @Test
    fun cellularWithVpnKeepsVerifiedSubnetRouterLanFirst() {
        val lan = "http://192.168.1.50:58900"
        val profile = sampleProfile(lanUrl = lan, activeUrl = lan)
        assertEquals(
            listOf(lan, "https://r-abc123.multigravity.app"),
            profile.candidateUrls(
                isCellular = true,
                allowVpnLan = true,
                verifiedLanCheck = { it == lan }
            )
        )
    }

    @Test
    fun requestContextMatchesThreeStateRoutingPolicy() {
        val lan = "http://192.168.50.10:58900"
        val cloud = "https://r-abc123.multigravity.app"
        val ctx = sampleContext(lanUrl = lan, activeUrl = lan, cloudUrl = cloud)

        assertEquals(listOf(cloud), ctx.candidateUrls(isCellular = true, allowVpnLan = false))
        assertEquals(
            listOf(cloud, lan),
            ctx.candidateUrls(isCellular = true, allowVpnLan = true, verifiedLanCheck = { false })
        )
        assertEquals(
            listOf(lan, cloud),
            ctx.candidateUrls(isCellular = true, allowVpnLan = true, verifiedLanCheck = { it == lan })
        )
    }

    @Test
    fun cellularAllowsExplicitlyVerifiedLanEvenWhenVpnFlagFalse() {
        val lan = "http://192.168.50.10:58900"
        val cloud = "https://r-abc123.multigravity.app"
        val profile = sampleProfile(lanUrl = lan, activeUrl = lan, cloudUrl = cloud)
        val ctx = sampleContext(lanUrl = lan, activeUrl = lan, cloudUrl = cloud)

        assertEquals(
            listOf(lan, cloud),
            profile.candidateUrls(isCellular = true, allowVpnLan = false, verifiedLanCheck = { it == lan })
        )
        assertEquals(
            listOf(lan, cloud),
            ctx.candidateUrls(isCellular = true, allowVpnLan = false, verifiedLanCheck = { it == lan })
        )
    }

    @Test
    fun tunnelInterfaceNameClassifierMatchesVpnAdaptersOnly() {
        assertTrue(ConnectionManager.isTunnelInterfaceName("tun0"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("utun4"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("tailscale0"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("wg0"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("zt3a2b1c"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("ppp0"))
        assertTrue(ConnectionManager.isTunnelInterfaceName("ipsec0"))

        assertFalse(ConnectionManager.isTunnelInterfaceName("wlan0"))
        assertFalse(ConnectionManager.isTunnelInterfaceName("rmnet_data0"))
        assertFalse(ConnectionManager.isTunnelInterfaceName("eth0"))
        assertFalse(ConnectionManager.isTunnelInterfaceName("lo"))
        assertFalse(ConnectionManager.isTunnelInterfaceName(""))
    }

    @Test
    fun tunnelUnicastAddressFilterRejectsLinkLocalAndLoopback() {
        assertTrue(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("100.88.12.34")))
        assertTrue(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("10.0.0.2")))
        assertTrue(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("fd7a:115c:a1e0::1")))
        assertTrue(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("fd12:3456:789a::1")))
        assertTrue(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("2606:4700::1")))

        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("0.0.0.0")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("127.0.0.1")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("169.254.10.20")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("224.0.0.1")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("::1")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("fe80::1")))
        assertFalse(ConnectionManager.isValidTunnelUnicastAddress(InetAddress.getByName("ff02::1")))
    }

    @Test
    fun advertisedLanUrlValidationAcceptsOnlyRfc1918AndLocalOrigins() {
        assertTrue(ConnectionManager.isValidAdvertisedLanUrl("http://192.168.50.9:58900"))
        assertTrue(ConnectionManager.isValidAdvertisedLanUrl("http://10.0.0.12:58900"))
        assertTrue(ConnectionManager.isValidAdvertisedLanUrl("http://172.16.5.20:58900"))
        assertTrue(ConnectionManager.isValidAdvertisedLanUrl("http://mac-studio.local:58900"))

        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://127.0.0.1:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://localhost:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://169.254.13.123:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://100.88.12.34:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("https://r-825a5a50.hk2.multigravity.app"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("http://user:pass@192.168.50.9:58900"))
        assertFalse(ConnectionManager.isValidAdvertisedLanUrl("ftp://192.168.50.9:58900"))
    }

    @Test
    fun gatewayRuntimeStateFlagsInactiveProfileGatewayIdForLegacyActiveHost() {
        val legacyHost9 = GatewayProfile(
            id = "legacy_primary",
            gatewayId = null,
            storageNamespace = "",
            displayName = "Mac 9",
            gatewayBaseUrl = "https://r-825a5a50.hk2.multigravity.app",
            lanServerUrl = "http://192.168.50.99:58900",
            primaryCloudUrl = "https://r-825a5a50.hk2.multigravity.app"
        )
        val mac99 = GatewayProfile(
            id = "gw_mac99",
            gatewayId = "gw_mac99",
            storageNamespace = "gw_mac99",
            displayName = "Mac 99",
            gatewayBaseUrl = "http://192.168.50.99:58900",
            lanServerUrl = "http://192.168.50.99:58900",
            primaryCloudUrl = "https://r-eeb60324.hk2.multigravity.app"
        )
        GatewayRuntimeState.sync("legacy_primary", listOf(legacyHost9, mac99))
        try {
            assertTrue(GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile("gw_mac99"))
            assertFalse(GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile("gw_host9"))
            assertFalse(GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile(null))

            GatewayRuntimeState.sync("gw_mac99", listOf(legacyHost9, mac99))
            assertFalse(GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile("gw_mac99"))
        } finally {
            GatewayRuntimeState.sync(null, emptyList())
        }
    }
}
