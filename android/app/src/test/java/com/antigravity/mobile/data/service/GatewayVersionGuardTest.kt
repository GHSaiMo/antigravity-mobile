package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.GatewaySelfUpdateStatus
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Collections
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class GatewayVersionGuardTest {

    @Before
    fun setUp() {
        GatewayVersionGuard.resetForTest()
    }

    @After
    fun tearDown() {
        GatewayVersionGuard.resetForTest()
    }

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
    fun `isSameCorePrereleaseBehind detects same-core prereleases only`() {
        assertTrue(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.5-beta.4", "1.3.5"))
        assertTrue(GatewayVersionGuard.isSameCorePrereleaseBehind("v1.3.5-rc.1+build7", "v1.3.5"))
        assertTrue(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3-beta.1", "1.3.0"))

        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.4-beta.3", "1.3.5"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.5-beta.3", "1.3.5-beta.4"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.4", "1.3.5"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.5", "1.3.5"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("1.3.5", "1.3.5-beta.4"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseBehind("dev", "1.3.5"))
    }

    @Test
    fun `isSameCorePrereleaseSatisfied handles beta, stable, in-progress, and checkError`() {
        val betaUpToDate = GatewaySelfUpdateStatus(
            ok = true,
            currentVersion = "1.3.5-beta.4",
            latestVersion = "1.3.5-beta.4",
            channel = "beta",
            updateAvailable = false
        )
        assertTrue(GatewayVersionGuard.isSameCorePrereleaseSatisfied(betaUpToDate, "1.3.5-beta.4", "1.3.5"))

        val betaHasNewer = betaUpToDate.copy(
            latestVersion = "1.3.5-beta.5",
            updateAvailable = true
        )
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(betaHasNewer, "1.3.5-beta.4", "1.3.5"))

        val stableNotYetReleased = GatewaySelfUpdateStatus(
            ok = true,
            currentVersion = "1.3.5-beta.4",
            latestVersion = "1.3.4",
            channel = "stable",
            updateAvailable = false
        )
        assertTrue(GatewayVersionGuard.isSameCorePrereleaseSatisfied(stableNotYetReleased, "1.3.5-beta.4", "1.3.5"))
        assertFalse(
            GatewayVersionGuard.isSameCorePrereleaseSatisfied(
                stableNotYetReleased,
                "1.3.5-beta.1",
                "1.3.5",
                knownPrereleaseBehind = true
            )
        )
        assertTrue(
            GatewayVersionGuard.isSameCorePrereleaseSatisfied(
                betaUpToDate,
                "1.3.5-beta.4",
                "1.3.5",
                knownPrereleaseBehind = true
            )
        )

        val stableAlreadyReleased = stableNotYetReleased.copy(latestVersion = "1.3.5")
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(stableAlreadyReleased, "1.3.5-beta.4", "1.3.5"))

        val notOk = betaUpToDate.copy(ok = false)
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(notOk, "1.3.5-beta.4", "1.3.5"))

        val withCheckError = betaUpToDate.copy(checkError = "rate limit exceeded")
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(withCheckError, "1.3.5-beta.4", "1.3.5"))

        val inProgress = betaUpToDate.copy(state = "downloading")
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(inProgress, "1.3.5-beta.4", "1.3.5"))

        val legacyNoChannel = betaUpToDate.copy(channel = null)
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(legacyNoChannel, "1.3.5-beta.4", "1.3.5"))

        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(null, "1.3.5-beta.4", "1.3.5"))
        assertFalse(GatewayVersionGuard.isSameCorePrereleaseSatisfied(betaUpToDate, "1.3.4-beta.3", "1.3.5"))
    }

    @Test
    fun `effectivePreferredGatewayChannel respects explicit channel and prerelease gateway version`() {
        assertEquals(
            "stable",
            GatewayVersionGuard.effectivePreferredGatewayChannel(initialChannel = "stable", gatewayVersion = "1.3.5-beta.4")
        )
        assertEquals(
            "beta",
            GatewayVersionGuard.effectivePreferredGatewayChannel(initialChannel = "beta", gatewayVersion = "1.3.4")
        )
        assertEquals(
            "beta",
            GatewayVersionGuard.effectivePreferredGatewayChannel(initialChannel = " BETA ", gatewayVersion = "1.3.4")
        )
        assertEquals(
            "beta",
            GatewayVersionGuard.effectivePreferredGatewayChannel(
                initialChannel = null,
                gatewayVersion = "1.3.5-beta.4",
                clientIsBeta = false
            )
        )
        assertEquals(
            "beta",
            GatewayVersionGuard.effectivePreferredGatewayChannel(
                initialChannel = "",
                gatewayVersion = "v1.3.5-rc.1",
                clientIsBeta = false
            )
        )
        assertEquals(
            "stable",
            GatewayVersionGuard.effectivePreferredGatewayChannel(
                initialChannel = null,
                gatewayVersion = "1.3.4",
                clientIsBeta = false
            )
        )
        assertEquals(
            GatewayVersionGuard.preferredGatewayChannel,
            GatewayVersionGuard.effectivePreferredGatewayChannel(initialChannel = null, gatewayVersion = "1.3.4")
        )

        GatewayVersionGuard.observeSelfUpdateStatus(
            GatewaySelfUpdateStatus(currentVersion = "1.3.5-beta.4", os = "darwin", arch = "arm64")
        )
        assertEquals("beta", GatewayVersionGuard.effectivePreferredGatewayChannel(clientIsBeta = false))
    }

    @Test
    fun `buildAgentUpgradePrompt omits mismatched channel latestVersion`() {
        val stableResponse = GatewaySelfUpdateStatus(
            ok = true,
            currentVersion = "1.3.5-beta.4",
            latestVersion = "1.3.4",
            channel = "stable",
            os = "darwin",
            arch = "arm64"
        )
        val betaPromptWithStableResp = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = stableResponse,
            errorMessage = null,
            unsupported = false,
            isBeta = true
        )
        assertFalse(
            "Beta target channel must not include stale stable version v1.3.4: $betaPromptWithStableResp",
            betaPromptWithStableResp.contains("(v1.3.4)")
        )
        assertTrue(betaPromptWithStableResp.contains("v1.3.5-beta.4"))
        assertTrue(betaPromptWithStableResp.contains("mgy update --beta"))

        val betaResponse = stableResponse.copy(
            latestVersion = "1.3.5-beta.5",
            channel = "beta"
        )
        val betaPromptWithBetaResp = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = betaResponse,
            errorMessage = null,
            unsupported = false,
            isBeta = true
        )
        assertTrue(betaPromptWithBetaResp.contains("(v1.3.5-beta.5)"))

        val stablePromptWithBetaResp = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = betaResponse,
            errorMessage = null,
            unsupported = false,
            isBeta = false
        )
        assertFalse(stablePromptWithBetaResp.contains("(v1.3.5-beta.5)"))

        val legacyStablePrompt = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = stableResponse.copy(currentVersion = "1.3.3", channel = null),
            errorMessage = null,
            unsupported = false,
            isBeta = false
        )
        assertTrue(legacyStablePrompt.contains("(v1.3.4)"))

        val stableWithCheckError = stableResponse.copy(
            checkError = "stable rate limit exceeded",
            cannotUpdateReason = "installed via Homebrew"
        )
        val betaPromptSkipsStableCheckError = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = stableWithCheckError,
            errorMessage = null,
            unsupported = false,
            isBeta = true
        )
        assertFalse(betaPromptSkipsStableCheckError.contains("stable rate limit exceeded"))
        assertTrue(betaPromptSkipsStableCheckError.contains("installed via Homebrew"))

        val stablePromptKeepsStableCheckError = GatewayVersionGuard.buildAgentUpgradePrompt(
            gatewayStatus = stableWithCheckError,
            errorMessage = null,
            unsupported = false,
            isBeta = false
        )
        assertTrue(stablePromptKeepsStableCheckError.contains("stable rate limit exceeded"))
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

    @Test
    fun `sharedPreferences access never executes on caller thread`() {
        val callerThread = Thread.currentThread().name
        val ctx = RecordingGuardContext()
        val mismatch = GatewayVersionMismatch(
            gatewayId = "gw-1",
            gatewayName = "Mac",
            gatewayVersion = "1.3.3",
            clientVersion = "1.3.4",
            isClientBeta = false
        )

        GatewayVersionGuard.init(ctx)
        GatewayVersionGuard.observeSelfUpdateStatus(
            GatewaySelfUpdateStatus(currentVersion = "1.3.3", os = "darwin", arch = "arm64"),
            context = ctx,
            prefs = null
        )
        assertFalse(GatewayVersionGuard.isSuppressed(mismatch, context = ctx, nowMs = 1_700_000_000_000L))
        GatewayVersionGuard.setActiveMismatchForTest(mismatch)
        GatewayVersionGuard.snooze24Hours(ctx, nowMs = 1_700_000_000_000L)
        GatewayVersionGuard.muteCurrentMismatch(ctx)
        GatewayVersionGuard.flushDiskForTest()

        assertTrue("Expected background SharedPreferences access", ctx.accessThreads.isNotEmpty())
        assertTrue(
            "SharedPreferences must never open on caller thread ($callerThread), saw: ${ctx.accessThreads}",
            ctx.accessThreads.none { it == callerThread }
        )
        assertTrue(
            "Expected dedicated guard IO thread, saw: ${ctx.accessThreads}",
            ctx.accessThreads.all { it == "mgy-gw-ver-guard-io" }
        )
    }

    @Test
    fun `snooze and mute update immediately, persist off main thread, and restore after restart`() {
        val ctx = RecordingGuardContext()
        val baseNow = 1_700_000_000_000L
        val snoozedMismatch = GatewayVersionMismatch(
            gatewayId = "gw-snooze",
            gatewayName = "Mac",
            gatewayVersion = "1.3.3",
            clientVersion = "1.3.4",
            isClientBeta = false
        )
        val mutedMismatch = GatewayVersionMismatch(
            gatewayId = "gw-mute",
            gatewayName = "Win",
            gatewayVersion = "1.3.2",
            clientVersion = "1.3.4",
            isClientBeta = false
        )

        GatewayVersionGuard.setActiveMismatchForTest(snoozedMismatch)
        GatewayVersionGuard.snooze24Hours(ctx, nowMs = baseNow)
        assertTrue(GatewayVersionGuard.isSuppressed(snoozedMismatch, context = ctx, nowMs = baseNow + 1_000L))
        assertFalse(
            GatewayVersionGuard.isSuppressed(
                snoozedMismatch,
                context = ctx,
                nowMs = baseNow + 24L * 60L * 60L * 1000L + 1L
            )
        )

        GatewayVersionGuard.setActiveMismatchForTest(mutedMismatch)
        GatewayVersionGuard.muteCurrentMismatch(ctx)
        assertTrue(GatewayVersionGuard.isSuppressed(mutedMismatch, context = ctx, nowMs = baseNow + 10L * 86_400_000L))
        GatewayVersionGuard.flushDiskForTest()

        // Simulate cold process restart with the same backing SharedPreferences store
        GatewayVersionGuard.resetForTest()
        GatewayVersionGuard.init(ctx)
        GatewayVersionGuard.flushDiskForTest()

        assertTrue(GatewayVersionGuard.isSuppressed(snoozedMismatch, nowMs = baseNow + 60_000L))
        assertFalse(
            GatewayVersionGuard.isSuppressed(
                snoozedMismatch,
                nowMs = baseNow + 24L * 60L * 60L * 1000L + 1L
            )
        )
        assertTrue(GatewayVersionGuard.isSuppressed(mutedMismatch, nowMs = baseNow + 10L * 86_400_000L))
    }

    @Test
    fun `concurrent write before preload completes merges with disk state without clobbering`() {
        val gate = CountDownLatch(1)
        val existingDiskMuted = GatewayVersionMismatch("gw-disk", "Disk", "1.3.1", "1.3.4", false)
        val newMemMuted = GatewayVersionMismatch("gw-mem", "Mem", "1.3.2", "1.3.4", false)
        val ctx = RecordingGuardContext(firstOpenGate = gate)
        ctx.seedPrefs(
            "mgy_gateway_version_guard",
            mapOf("muted_set_v1" to """["${existingDiskMuted.pairKey}"]""")
        )

        GatewayVersionGuard.init(ctx)
        // User mutes another mismatch while initial disk load is still blocked on IO
        GatewayVersionGuard.setActiveMismatchForTest(newMemMuted)
        GatewayVersionGuard.muteCurrentMismatch(ctx)
        assertTrue(GatewayVersionGuard.isSuppressed(newMemMuted))

        // Unblock disk load and wait for queued load + persist tasks to finish
        gate.countDown()
        GatewayVersionGuard.flushDiskForTest()

        assertTrue(GatewayVersionGuard.isSuppressed(existingDiskMuted))
        assertTrue(GatewayVersionGuard.isSuppressed(newMemMuted))

        // Verify both entries were persisted together on disk
        GatewayVersionGuard.resetForTest()
        val reopenedCtx = RecordingGuardContext(stores = ctx.stores)
        GatewayVersionGuard.init(reopenedCtx)
        GatewayVersionGuard.flushDiskForTest()
        assertTrue(GatewayVersionGuard.isSuppressed(existingDiskMuted))
        assertTrue(GatewayVersionGuard.isSuppressed(newMemMuted))
    }

    private class RecordingGuardContext(
        val stores: ConcurrentHashMap<String, InMemorySharedPreferences> = ConcurrentHashMap(),
        private val firstOpenGate: CountDownLatch? = null
    ) : ContextWrapper(null) {
        val accessThreads: MutableList<String> = Collections.synchronizedList(mutableListOf())
        @Volatile
        private var waitedOnce = false

        fun seedPrefs(name: String, values: Map<String, String>) {
            val sp = stores.computeIfAbsent(name) { InMemorySharedPreferences() }
            val editor = sp.edit()
            values.forEach { (k, v) -> editor.putString(k, v) }
            editor.commit()
        }

        override fun getApplicationContext(): Context = this

        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences {
            accessThreads.add(Thread.currentThread().name)
            if (firstOpenGate != null && !waitedOnce) {
                waitedOnce = true
                firstOpenGate.await(5, TimeUnit.SECONDS)
            }
            return stores.computeIfAbsent(name ?: "default") { InMemorySharedPreferences() }
        }
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val data = ConcurrentHashMap<String, Any>()
        override fun getAll(): MutableMap<String, *> = HashMap(data)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (data[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (data[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (data[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (data[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (data[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (data[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && data.containsKey(key)
        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(key: String?, value: String?) = apply { if (key != null) pending[key] = value }
            override fun putStringSet(key: String?, values: MutableSet<String>?) = apply { if (key != null) pending[key] = values?.toSet() }
            override fun putInt(key: String?, value: Int) = apply { if (key != null) pending[key] = value }
            override fun putLong(key: String?, value: Long) = apply { if (key != null) pending[key] = value }
            override fun putFloat(key: String?, value: Float) = apply { if (key != null) pending[key] = value }
            override fun putBoolean(key: String?, value: Boolean) = apply { if (key != null) pending[key] = value }
            override fun remove(key: String?) = apply { if (key != null) pending[key] = null }
            override fun clear() = apply { clearAll = true }
            override fun commit(): Boolean { apply(); return true }
            override fun apply() {
                if (clearAll) data.clear()
                for ((k, v) in pending) {
                    if (v == null) data.remove(k) else data[k] = v
                }
            }
        }
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }
}
