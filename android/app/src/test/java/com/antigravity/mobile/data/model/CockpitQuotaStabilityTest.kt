package com.antigravity.mobile.data.model

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CockpitQuotaStabilityTest {

    private val json = Json { ignoreUnknownKeys = true }

    private fun makeBucket(pct: Double) = CockpitQuotaBucket(
        remainingFraction = pct / 100.0,
        remainingPercent = pct,
        resetTime = "2030-01-01T05:00:00Z",
        resetFriendly = "4h 12m"
    )

    private fun makeAccount(
        id: String = "live:user@example.com",
        email: String = "user@example.com",
        tier: String = "PRO",
        gemini5hPct: Double? = 74.0,
        geminiWeeklyPct: Double? = null
    ) = CockpitAccountQuota(
        id = id,
        email = email,
        name = "User",
        subscriptionTier = tier,
        isCurrent = true,
        gemini5h = gemini5hPct?.let(::makeBucket),
        geminiWeekly = geminiWeeklyPct?.let(::makeBucket),
        updatedAt = 1_700_000_000_000L
    )

    @Test
    fun decodesAccountEpochAndHandlesLegacyGatewayWithoutEpoch() {
        val withEpoch = json.decodeFromString<CockpitQuotaResponse>(
            """{"current_account":null,"accounts":[],"updated_at":1234,"account_epoch":9}"""
        )
        assertEquals(9L, withEpoch.accountEpoch)
        assertFalse(withEpoch.hasDisplayableCurrentAccountQuota)

        val legacy = json.decodeFromString<CockpitQuotaResponse>(
            """{"current_account":null,"accounts":[],"updated_at":1234}"""
        )
        assertNull(legacy.accountEpoch)
        assertFalse(legacy.hasDisplayableCurrentAccountQuota)
    }

    @Test
    fun mergeIncomingPreservesExistingCurrentAccountOnSameEpochTransientNull() {
        val backup = makeAccount(id = "backup-1", email = "backup@example.com", gemini5hPct = 100.0)
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = 74.0),
            accounts = listOf(backup),
            updatedAt = 1000L,
            source = "live",
            cockpitInstalled = false,
            accountEpoch = 5L
        )
        val transientNull = CockpitQuotaResponse(
            currentAccount = null,
            accounts = emptyList(),
            updatedAt = 2000L,
            source = "live",
            cockpitInstalled = false,
            refreshStatus = "no_backups",
            accountEpoch = 5L
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, transientNull)
        assertTrue(outcome.accepted)
        assertTrue(outcome.preservedExistingCurrentAccount)
        assertEquals("user@example.com", outcome.response.currentAccount?.email)
        assertEquals(74.0, outcome.response.currentAccount?.gemini5h?.remainingPercent ?: -1.0, 0.001)
        assertEquals(1, outcome.response.accounts.size)
        assertEquals(1000L, outcome.response.updatedAt)
        assertEquals("no_backups", outcome.response.refreshStatus)
        assertEquals(5L, outcome.response.accountEpoch)
    }

    @Test
    fun mergeIncomingPreservesExistingCurrentAccountOnSameEpochBucketlessAccount() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = 74.0),
            updatedAt = 1000L,
            accountEpoch = 5L
        )
        val bucketless = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = null, geminiWeeklyPct = null),
            updatedAt = 2000L,
            accountEpoch = 5L
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, bucketless)
        assertTrue(outcome.accepted)
        assertTrue(outcome.preservedExistingCurrentAccount)
        assertTrue(outcome.response.hasDisplayableCurrentAccountQuota)
        assertEquals(74.0, outcome.response.currentAccount?.gemini5h?.remainingPercent ?: -1.0, 0.001)
    }

    @Test
    fun mergeIncomingClearsStaleAccountWhenAccountEpochAdvances() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = 74.0),
            updatedAt = 1000L,
            accountEpoch = 5L
        )
        val signedOutOrSwitched = CockpitQuotaResponse(
            currentAccount = null,
            updatedAt = 2000L,
            accountEpoch = 6L
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, signedOutOrSwitched)
        assertTrue(outcome.accepted)
        assertFalse(outcome.preservedExistingCurrentAccount)
        assertNull(outcome.response.currentAccount)
        assertEquals(6L, outcome.response.accountEpoch)
    }

    @Test
    fun mergeIncomingDropsOlderAccountEpochSnapshot() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "new@example.com", gemini5hPct = 88.0),
            updatedAt = 2000L,
            accountEpoch = 6L
        )
        val staleOldEpoch = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "old@example.com", gemini5hPct = 15.0),
            updatedAt = 3000L,
            accountEpoch = 5L
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, staleOldEpoch)
        assertFalse(outcome.accepted)
        assertEquals("new@example.com", outcome.response.currentAccount?.email)
    }

    @Test
    fun mergeIncomingAcceptsLowerEpochAfterGatewayRestartWhenAllowEpochResetIsTrue() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "old@example.com", gemini5hPct = 100.0),
            updatedAt = 1000L,
            accountEpoch = 5L
        )
        val postRestart = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "new@example.com", gemini5hPct = 64.9),
            updatedAt = 9000L,
            refreshStatus = "no_backups",
            accountEpoch = 2L
        )

        val rejected = CockpitQuotaResponse.mergeIncoming(existing, postRestart, allowEpochReset = false)
        assertFalse(rejected.accepted)
        assertEquals("old@example.com", rejected.response.currentAccount?.email)

        val accepted = CockpitQuotaResponse.mergeIncoming(existing, postRestart, allowEpochReset = true)
        assertTrue(accepted.accepted)
        assertFalse(accepted.preservedExistingCurrentAccount)
        assertEquals("new@example.com", accepted.response.currentAccount?.email)
        assertEquals(2L, accepted.response.accountEpoch)
        assertEquals(9000L, accepted.response.updatedAt)
        assertEquals("no_backups", accepted.response.refreshStatus)
    }

    @Test
    fun mergeIncomingRebaselinesEpochWhilePreservingQuotaOnRestartTransientEmpty() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "user@example.com", gemini5hPct = 74.0),
            updatedAt = 1000L,
            accountEpoch = 5L
        )
        val restartEmpty = CockpitQuotaResponse(
            currentAccount = null,
            updatedAt = 5000L,
            accountEpoch = 1L
        )

        val rebaselined = CockpitQuotaResponse.mergeIncoming(existing, restartEmpty, allowEpochReset = true)
        assertTrue(rebaselined.accepted)
        assertTrue(rebaselined.preservedExistingCurrentAccount)
        assertEquals("user@example.com", rebaselined.response.currentAccount?.email)
        assertEquals(1L, rebaselined.response.accountEpoch)

        val recovered = CockpitQuotaResponse(
            currentAccount = makeAccount(email = "recovered@example.com", gemini5hPct = 82.0),
            updatedAt = 6000L,
            accountEpoch = 1L
        )
        val next = CockpitQuotaResponse.mergeIncoming(rebaselined.response, recovered)
        assertTrue(next.accepted)
        assertFalse(next.preservedExistingCurrentAccount)
        assertEquals("recovered@example.com", next.response.currentAccount?.email)
        assertEquals(1L, next.response.accountEpoch)
    }

    @Test
    fun mergeIncomingPreservesExistingWhenLegacyGatewayOmitsAccountEpoch() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = 74.0),
            updatedAt = 1000L,
            accountEpoch = null
        )
        val transientNull = CockpitQuotaResponse(
            currentAccount = null,
            updatedAt = 2000L,
            accountEpoch = null
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, transientNull)
        assertTrue(outcome.accepted)
        assertTrue(outcome.preservedExistingCurrentAccount)
        assertEquals(74.0, outcome.response.currentAccount?.gemini5h?.remainingPercent ?: -1.0, 0.001)
    }

    @Test
    fun mergeIncomingAcceptsFreshValidResponseAndSupportsFreeTierWeeklyOnly() {
        val existing = CockpitQuotaResponse(
            currentAccount = makeAccount(gemini5hPct = 74.0),
            updatedAt = 1000L,
            accountEpoch = 5L
        )
        val freeValid = CockpitQuotaResponse(
            currentAccount = makeAccount(tier = "FREE", gemini5hPct = null, geminiWeeklyPct = 62.0),
            updatedAt = 2500L,
            accountEpoch = 5L
        )

        val outcome = CockpitQuotaResponse.mergeIncoming(existing, freeValid)
        assertTrue(outcome.accepted)
        assertFalse(outcome.preservedExistingCurrentAccount)
        assertTrue(outcome.response.hasDisplayableCurrentAccountQuota)
        assertEquals(62.0, outcome.response.currentAccount?.geminiWeekly?.remainingPercent ?: -1.0, 0.001)
    }
}
