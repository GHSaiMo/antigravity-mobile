package com.antigravity.mobile

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SecurityWave2PairingRoutingTest {

    private val validRelayUri = "agy://pair?host=r-a1b2c3d4.multigravity.app&port=443&code=123456&ssl=1&platform=macos"
    private val validLanUri = "multigravity://pair?host=192.168.1.25&port=58900&code=654321&ssl=0&os=linux"

    @Test
    fun externalDeepLink_whenUnpaired_alwaysRequiresConfirmation() {
        val decision = resolvePairingRouting(
            source = PairingEntrySource.EXTERNAL_DEEP_LINK,
            isPaired = false,
            uriString = validRelayUri
        )
        assertTrue(
            "Unpaired external agy://pair deep link MUST require explicit confirmation dialog",
            decision is PairingRoutingDecision.RequireConfirmation
        )
        val info = (decision as PairingRoutingDecision.RequireConfirmation).info
        assertEquals("r-a1b2c3d4.multigravity.app", info.host)
        assertEquals(443, info.port)
        assertTrue(info.ssl)
        assertEquals("123456", info.code)
    }

    @Test
    fun externalDeepLink_whenAlreadyPaired_alsoRequiresConfirmation() {
        val decision = resolvePairingRouting(
            source = PairingEntrySource.EXTERNAL_DEEP_LINK,
            isPaired = true,
            uriString = validLanUri
        )
        assertTrue(
            "Paired external deep link MUST require explicit confirmation dialog",
            decision is PairingRoutingDecision.RequireConfirmation
        )
        val info = (decision as PairingRoutingDecision.RequireConfirmation).info
        assertEquals("192.168.1.25", info.host)
        assertEquals(58900, info.port)
        assertFalse(info.ssl)
    }

    @Test
    fun inAppQrScan_pairsImmediatelyWithoutExtraConfirmation() {
        val unpairedScan = resolvePairingRouting(
            source = PairingEntrySource.IN_APP_QR_SCAN,
            isPaired = false,
            uriString = validRelayUri
        )
        assertTrue(
            "In-app QR scan when unpaired must stay one-tap without extra dialog",
            unpairedScan is PairingRoutingDecision.PairImmediately
        )
        assertFalse((unpairedScan as PairingRoutingDecision.PairImmediately).asAdditionalGateway)

        val pairedScan = resolvePairingRouting(
            source = PairingEntrySource.IN_APP_QR_SCAN,
            isPaired = true,
            uriString = validLanUri
        )
        assertTrue(
            "In-app QR scan when paired must stay one-tap without extra dialog",
            pairedScan is PairingRoutingDecision.PairImmediately
        )
        assertTrue((pairedScan as PairingRoutingDecision.PairImmediately).asAdditionalGateway)
    }

    @Test
    fun invalidPairingUri_returnsInvalidUriForBothSources() {
        assertEquals(
            PairingRoutingDecision.InvalidUri,
            resolvePairingRouting(PairingEntrySource.EXTERNAL_DEEP_LINK, isPaired = false, uriString = "agy://pair?host=evil.com")
        )
        assertEquals(
            PairingRoutingDecision.InvalidUri,
            resolvePairingRouting(PairingEntrySource.EXTERNAL_DEEP_LINK, isPaired = true, uriString = "https://evil.com/phish")
        )
        assertEquals(
            PairingRoutingDecision.InvalidUri,
            resolvePairingRouting(PairingEntrySource.IN_APP_QR_SCAN, isPaired = false, uriString = "not-a-pairing-uri")
        )
    }
}
