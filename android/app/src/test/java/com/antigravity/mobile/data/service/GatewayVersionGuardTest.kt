package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewaySelfUpdateStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GatewayVersionGuardTest {

    @Test
    fun `compareVersions handles stable, beta, and numeric prerelease identifiers`() {
        assertTrue(GatewayVersionGuard.compareVersions("1.3.3", "1.3.4") < 0)
        assertTrue(GatewayVersionGuard.compareVersions("1.3.3", "1.3.4-beta.1") < 0)
        assertTrue(GatewayVersionGuard.compareVersions("1.3.4-beta.2", "1.3.4-beta.3") < 0)
        assertTrue(GatewayVersionGuard.compareVersions("1.3.4-beta.2", "1.3.4-beta.10") < 0)
        assertTrue(GatewayVersionGuard.compareVersions("1.3.4-beta.3", "1.3.4") < 0)
        assertEquals(0, GatewayVersionGuard.compareVersions("v1.3.4-beta.3", "1.3.4-beta.3"))
        assertTrue(GatewayVersionGuard.compareVersions("1.3.4", "1.3.4-beta.3") > 0)
        assertTrue(GatewayVersionGuard.compareVersions("1.3.5", "1.3.4") > 0)
    }

    @Test
    fun `isGatewayBehindClient skips dev, unknown, and newer gateways`() {
        assertTrue(GatewayVersionGuard.isGatewayBehindClient("1.3.3", "1.3.4-beta.3"))
        assertTrue(GatewayVersionGuard.isGatewayBehindClient("1.3.4-beta.2", "1.3.4-beta.3"))
        assertTrue(GatewayVersionGuard.isGatewayBehindClient("1.3.4-beta.3", "1.3.4"))

        assertFalse(GatewayVersionGuard.isGatewayBehindClient("1.3.4-beta.3", "1.3.4-beta.3"))
        assertFalse(GatewayVersionGuard.isGatewayBehindClient("1.3.4", "1.3.4-beta.3"))
        assertFalse(GatewayVersionGuard.isGatewayBehindClient("1.3.5", "1.3.4"))
        assertFalse(GatewayVersionGuard.isGatewayBehindClient("dev", "1.3.4-beta.3"))
        assertFalse(GatewayVersionGuard.isGatewayBehindClient("unknown", "1.3.4"))
        assertFalse(GatewayVersionGuard.isGatewayBehindClient("", "1.3.4"))
    }

    @Test
    fun `recommendedUpgradeCommand respects channel, install method, and OS`() {
        val brewStatus = GatewaySelfUpdateStatus(installMethod = "homebrew", os = "darwin")
        assertEquals("brew upgrade mgy", GatewayVersionGuard.recommendedUpgradeCommand(brewStatus, isBeta = false))
        assertEquals("mgy update --beta -force", GatewayVersionGuard.recommendedUpgradeCommand(brewStatus, isBeta = true))

        val wingetStatus = GatewaySelfUpdateStatus(installMethod = "winget", os = "windows")
        assertEquals("winget upgrade GHSaiMo.Multigravity", GatewayVersionGuard.recommendedUpgradeCommand(wingetStatus, isBeta = false))
        assertEquals("mgy update --beta -force", GatewayVersionGuard.recommendedUpgradeCommand(wingetStatus, isBeta = true))

        val roLinux = GatewaySelfUpdateStatus(installMethod = "readonly", os = "linux")
        assertEquals("sudo mgy update", GatewayVersionGuard.recommendedUpgradeCommand(roLinux, isBeta = false))
        assertEquals("sudo mgy update --beta", GatewayVersionGuard.recommendedUpgradeCommand(roLinux, isBeta = true))

        val standalone = GatewaySelfUpdateStatus(installMethod = "standalone", os = "darwin")
        assertEquals("mgy update", GatewayVersionGuard.recommendedUpgradeCommand(standalone, isBeta = false))
        assertEquals("mgy update --beta", GatewayVersionGuard.recommendedUpgradeCommand(standalone, isBeta = true))
    }
}
