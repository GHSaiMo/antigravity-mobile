package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Test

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
}
