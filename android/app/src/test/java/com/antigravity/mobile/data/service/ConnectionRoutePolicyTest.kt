package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayProfile
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ConnectionRoutePolicyTest {

    @Test
    fun vpnLanTimeoutIsRelaxedTo2500Ms() {
        assertEquals(2_500L, ConnectionRoutePolicy.VPN_LAN_PROBE_TIMEOUT_MS)
        assertEquals(1_200L, ConnectionRoutePolicy.LAN_PROBE_TIMEOUT_MS)
        assertEquals(5_500L, ConnectionRoutePolicy.PUBLIC_PROBE_TIMEOUT_MS)
        assertTrue(ConnectionRoutePolicy.DUAL_DIRECT_PEER_GRACE_MS in 200L..1_000L)
    }

    @Test
    fun userPinnedLanProtectsSubnetRouterFromOverwriteAndSelfHeal() {
        val subnetLan = "http://10.10.0.5:58900"
        val advertisedLan = "http://192.168.1.50:58900"

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanUrl = subnetLan,
                advertisedLanUrl = advertisedLan,
                isUserPinned = true,
                isCurrentTailscale = false
            )
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = true,
                canProbeLanOnlyHost = true,
                lanUrl = subnetLan,
                isLanUserPinned = true,
                isLanTailscale = false,
                lanProbeCompletedAndFailed = true,
                lanIdentityMismatch = true,
                forceLanProbe = true,
                healCooldownElapsed = true
            )
        )
    }

    @Test
    fun legacyTailscaleLanRemainsProtectedWithoutPin() {
        val tsLan = "http://100.64.12.34:58900"
        val advertisedLan = "http://192.168.1.50:58900"

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanUrl = tsLan,
                advertisedLanUrl = advertisedLan,
                isUserPinned = false,
                isCurrentTailscale = true
            )
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = true,
                canProbeLanOnlyHost = true,
                lanUrl = tsLan,
                isLanUserPinned = false,
                isLanTailscale = true,
                lanProbeCompletedAndFailed = true,
                lanIdentityMismatch = false,
                forceLanProbe = true,
                healCooldownElapsed = true
            )
        )
    }

    @Test
    fun unpinnedLanAllowsSelfHealOnlyAfterCompletedFailure() {
        val staleLan = "http://192.168.1.50:58900"
        val renewedLan = "http://192.168.1.88:58900"

        assertTrue(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanUrl = staleLan,
                advertisedLanUrl = renewedLan,
                isUserPinned = false,
                isCurrentTailscale = false
            )
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanUrl = "http://192.168.1.50:58900/",
                advertisedLanUrl = staleLan,
                isUserPinned = false,
                isCurrentTailscale = false
            )
        )

        assertTrue(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = true,
                canProbeLanOnlyHost = true,
                lanUrl = staleLan,
                isLanUserPinned = false,
                isLanTailscale = false,
                lanProbeCompletedAndFailed = true,
                lanIdentityMismatch = false,
                forceLanProbe = false,
                healCooldownElapsed = true
            )
        )

        assertFalse(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = true,
                canProbeLanOnlyHost = true,
                lanUrl = staleLan,
                isLanUserPinned = false,
                isLanTailscale = false,
                lanProbeCompletedAndFailed = false,
                lanIdentityMismatch = false,
                forceLanProbe = true,
                healCooldownElapsed = true
            )
        )
    }

    @Test
    fun emptyLanAllowsAutoDiscovery() {
        assertTrue(
            ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
                currentLanUrl = null,
                advertisedLanUrl = "http://192.168.1.50:58900",
                isUserPinned = true,
                isCurrentTailscale = false
            )
        )
        assertTrue(
            ConnectionRoutePolicy.shouldAttemptLanSelfHeal(
                isPaired = true,
                canProbeLanOnlyHost = true,
                lanUrl = "  ",
                isLanUserPinned = false,
                isLanTailscale = false,
                lanProbeCompletedAndFailed = false,
                lanIdentityMismatch = false,
                forceLanProbe = false,
                healCooldownElapsed = false
            )
        )
    }

    @Test
    fun dualDirectProbeLoopWaitsForPeerBeforeCancellingCloud() {
        val lanKey = "http://100.64.0.2:58900"
        val customKey = "http://10.0.0.5:58900"
        val cloudKey = "https://r-abc.tw2.multigravity.app"

        val directKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey = lanKey,
            customKey = customKey,
            customIsPrivateDirect = true
        )
        assertEquals(setOf(lanKey, customKey), directKeys)

        assertEquals(
            ProbeLoopAction.CONTINUE_WAITING,
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys = directKeys,
                completedKeys = setOf(cloudKey),
                reachableKeys = setOf(cloudKey),
                hasStartedGraceTimer = false
            )
        )

        assertEquals(
            ProbeLoopAction.START_DIRECT_PEER_GRACE_TIMER,
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys = directKeys,
                completedKeys = setOf(lanKey),
                reachableKeys = setOf(lanKey),
                hasStartedGraceTimer = false
            )
        )

        assertEquals(
            ProbeLoopAction.CONTINUE_WAITING,
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys = directKeys,
                completedKeys = setOf(lanKey, cloudKey),
                reachableKeys = setOf(lanKey, cloudKey),
                hasStartedGraceTimer = true
            )
        )

        assertEquals(
            ProbeLoopAction.STOP_AND_ELECT,
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys = directKeys,
                completedKeys = setOf(lanKey, customKey),
                reachableKeys = setOf(lanKey, customKey),
                hasStartedGraceTimer = true
            )
        )
    }

    @Test
    fun singleLanWithPublicCustomShortCircuitsImmediately() {
        val lanKey = "http://192.168.1.50:58900"
        val directKeys = ConnectionRoutePolicy.directPeerKeysForProbe(
            lanKey = lanKey,
            customKey = "https://home.example.com",
            customIsPrivateDirect = false
        )
        assertEquals(setOf(lanKey), directKeys)
        assertEquals(
            ProbeLoopAction.STOP_AND_ELECT,
            ConnectionRoutePolicy.probeLoopAction(
                directPeerKeys = directKeys,
                completedKeys = setOf(lanKey),
                reachableKeys = setOf(lanKey),
                hasStartedGraceTimer = false
            )
        )
    }

    @Test
    fun customPrivateDirectBeatsStickyCloudRelay() {
        val customTs = RouteProbeCandidate(
            slot = RouteSlotKind.CUSTOM,
            urlString = "http://100.64.0.2:58900",
            normalizedKey = "http://100.64.0.2:58900",
            latencyMs = 140L,
            isPrivateDirect = true
        )
        val cloud = RouteProbeCandidate(
            slot = RouteSlotKind.CLOUD,
            urlString = "https://r-abc.tw2.multigravity.app",
            normalizedKey = "https://r-abc.tw2.multigravity.app",
            latencyMs = 276L,
            isPrivateDirect = false
        )

        val decision = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(customTs, cloud),
            rememberedKey = cloud.normalizedKey,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(customTs.urlString, decision.selectedUrl)
        assertEquals(RouteSlotKind.CUSTOM, decision.selectedSlot)
        assertEquals(
            RouteNonSelectionReason.DIRECT_PREFERRED_OVER_PUBLIC,
            decision.nonSelectionReasons[cloud.normalizedKey]
        )
    }

    @Test
    fun publicCustomPreservesStickyCloudUnlessClearedOrDramaticallyFaster() {
        val publicCustom = RouteProbeCandidate(
            slot = RouteSlotKind.CUSTOM,
            urlString = "https://byo.example.com",
            normalizedKey = "https://byo.example.com",
            latencyMs = 140L,
            isPrivateDirect = false
        )
        val cloud = RouteProbeCandidate(
            slot = RouteSlotKind.CLOUD,
            urlString = "https://r-abc.tw2.multigravity.app",
            normalizedKey = "https://r-abc.tw2.multigravity.app",
            latencyMs = 276L,
            isPrivateDirect = false
        )

        val stickyDecision = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(publicCustom, cloud),
            rememberedKey = cloud.normalizedKey,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(cloud.urlString, stickyDecision.selectedUrl)
        assertEquals(
            RouteNonSelectionReason.STICKY_PUBLIC_KEPT,
            stickyDecision.nonSelectionReasons[publicCustom.normalizedKey]
        )

        val freshDecision = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(publicCustom, cloud),
            rememberedKey = null,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(publicCustom.urlString, freshDecision.selectedUrl)

        val fastPublicCustom = publicCustom.copy(latencyMs = 100L)
        val overrideDecision = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(fastPublicCustom, cloud),
            rememberedKey = cloud.normalizedKey,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(fastPublicCustom.urlString, overrideDecision.selectedUrl)
        assertEquals(
            RouteNonSelectionReason.HIGHER_LATENCY,
            overrideDecision.nonSelectionReasons[cloud.normalizedKey]
        )
    }

    @Test
    fun dualPrivateDirectElectsLowestLatencyRegardlessOfSlotOrder() {
        val tailscale = RouteProbeCandidate(
            slot = RouteSlotKind.LAN,
            urlString = "http://100.64.0.2:58900",
            normalizedKey = "http://100.64.0.2:58900",
            latencyMs = 140L,
            isPrivateDirect = true
        )
        val subnetRouter = RouteProbeCandidate(
            slot = RouteSlotKind.CUSTOM,
            urlString = "http://10.0.0.5:58900",
            normalizedKey = "http://10.0.0.5:58900",
            latencyMs = 52L,
            isPrivateDirect = true
        )
        val cloud = RouteProbeCandidate(
            slot = RouteSlotKind.CLOUD,
            urlString = "https://r-abc.tw2.multigravity.app",
            normalizedKey = "https://r-abc.tw2.multigravity.app",
            latencyMs = 320L,
            isPrivateDirect = false
        )

        val d1 = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(tailscale, subnetRouter, cloud),
            rememberedKey = tailscale.normalizedKey,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(subnetRouter.urlString, d1.selectedUrl)
        assertEquals(RouteNonSelectionReason.SLOWER_DIRECT, d1.nonSelectionReasons[tailscale.normalizedKey])
        assertEquals(RouteNonSelectionReason.DIRECT_PREFERRED_OVER_PUBLIC, d1.nonSelectionReasons[cloud.normalizedKey])

        val subnetInLan = subnetRouter.copy(slot = RouteSlotKind.LAN)
        val tailscaleInCustom = tailscale.copy(slot = RouteSlotKind.CUSTOM)
        val d2 = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(subnetInLan, tailscaleInCustom, cloud),
            rememberedKey = tailscaleInCustom.normalizedKey,
            fallbackCloudUrl = cloud.urlString
        )
        assertEquals(subnetInLan.urlString, d2.selectedUrl)
        assertEquals(RouteNonSelectionReason.SLOWER_DIRECT, d2.nonSelectionReasons[tailscaleInCustom.normalizedKey])
    }

    @Test
    fun dualPrivateDirectTieHysteresisOnlyWhenRemembered() {
        val lan = RouteProbeCandidate(
            slot = RouteSlotKind.LAN,
            urlString = "http://10.0.0.5:58900",
            normalizedKey = "http://10.0.0.5:58900",
            latencyMs = 54L,
            isPrivateDirect = true
        )
        val custom = RouteProbeCandidate(
            slot = RouteSlotKind.CUSTOM,
            urlString = "http://100.64.0.2:58900",
            normalizedKey = "http://100.64.0.2:58900",
            latencyMs = 50L,
            isPrivateDirect = true
        )

        val stickyTie = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(lan, custom),
            rememberedKey = lan.normalizedKey,
            fallbackCloudUrl = null
        )
        assertEquals(lan.urlString, stickyTie.selectedUrl)
        assertEquals(RouteNonSelectionReason.STICKY_DIRECT_TIE_KEPT, stickyTie.nonSelectionReasons[custom.normalizedKey])

        val freshTie = ConnectionRoutePolicy.electBestRoute(
            candidates = listOf(lan, custom),
            rememberedKey = null,
            fallbackCloudUrl = null
        )
        assertEquals(custom.urlString, freshTie.selectedUrl)
    }

    @Test
    fun fastWifiLanDoesNotDowngradeFasterActivePrivateCustom() {
        assertTrue(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey = "http://10.0.0.5:58900",
                customKey = "http://10.0.0.5:58900/",
                customIsPrivateDirect = true,
                activeReachableLatencyMs = 50L,
                lanLatencyMs = 140L
            )
        )
        assertFalse(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey = "http://100.64.0.2:58900",
                customKey = "http://100.64.0.2:58900",
                customIsPrivateDirect = true,
                activeReachableLatencyMs = 140L,
                lanLatencyMs = 5L
            )
        )
        assertFalse(
            ConnectionRoutePolicy.shouldKeepFasterActivePrivateCustomOverLan(
                activeKey = "https://byo.example.com",
                customKey = "https://byo.example.com",
                customIsPrivateDirect = false,
                activeReachableLatencyMs = 20L,
                lanLatencyMs = 100L
            )
        )
    }

    @Test
    fun legacyGatewayProfileJsonDecodesWithLanPinnedFalse() {
        val legacyJson = """
            {
              "id": "gw_legacy01",
              "gatewayId": "gw_legacy01",
              "displayName": "Mac Studio",
              "lanServerUrl": "http://192.168.1.50:58900",
              "customServerUrl": "http://100.64.0.2:58900"
            }
        """.trimIndent()
        val json = Json { ignoreUnknownKeys = true }
        val decoded = json.decodeFromString<GatewayProfile>(legacyJson)
        assertEquals("http://192.168.1.50:58900", decoded.lanServerUrl)
        assertFalse("Legacy GatewayProfile without lanServerUrlPinned must default to false", decoded.lanServerUrlPinned)
    }
}
