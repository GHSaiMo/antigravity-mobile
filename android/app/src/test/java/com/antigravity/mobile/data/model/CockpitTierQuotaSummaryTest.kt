package com.antigravity.mobile.data.model

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.service.KEY_COCKPIT_QUOTA_SUMMARY_FAMILY
import com.antigravity.mobile.data.service.KEY_COCKPIT_TIER_SUMMARY_MODE
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.quotaSummaryFamily
import com.antigravity.mobile.data.service.quotaSummaryFamilyFlow
import com.antigravity.mobile.data.service.tierQuotaSummaryDisplayMode
import com.antigravity.mobile.data.service.tierQuotaSummaryDisplayModeFlow
import com.antigravity.mobile.ui.util.L10n
import kotlinx.serialization.json.Json
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList

class CockpitTierQuotaSummaryTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val json = Json { ignoreUnknownKeys = true }
    private val originalLocale: Locale = Locale.getDefault()

    @After
    fun tearDown() {
        Locale.setDefault(originalLocale)
        L10n.setLanguagePreference("system")
    }

    private fun makeBucket(
        percent: Double,
        isPlaceholder: Boolean? = false
    ) = CockpitQuotaBucket(
        remainingFraction = percent / 100.0,
        remainingPercent = percent,
        resetTime = "2030-01-01T05:00:00Z",
        resetFriendly = "4h 12m",
        isPlaceholder = isPlaceholder
    )

    private fun makeAccount(
        id: String,
        email: String,
        tier: String? = "PRO",
        isCurrent: Boolean = false,
        gemini5h: CockpitQuotaBucket? = makeBucket(80.0),
        geminiWeekly: CockpitQuotaBucket? = null,
        claude5h: CockpitQuotaBucket? = null,
        claudeWeekly: CockpitQuotaBucket? = null,
        updatedAt: Long = 1000L
    ) = CockpitAccountQuota(
        id = id,
        email = email,
        name = "",
        subscriptionTier = tier,
        isCurrent = isCurrent,
        claude5h = claude5h,
        claudeWeekly = claudeWeekly,
        gemini5h = gemini5h,
        geminiWeekly = geminiWeekly,
        updatedAt = updatedAt
    )

    @Test
    fun decodesIsPlaceholderFlagAndDetectsSyntheticBuckets() {
        val placeholderTrue = json.decodeFromString<CockpitQuotaBucket>(
            """{"remaining_fraction":1.0,"remaining_percent":100.0,"reset_friendly":"已就绪","is_placeholder":true}"""
        )
        assertEquals(true, placeholderTrue.isPlaceholder)
        assertTrue(placeholderTrue.isSyntheticPlaceholder)

        val placeholderFalse = json.decodeFromString<CockpitQuotaBucket>(
            """{"remaining_fraction":0.8,"remaining_percent":80.0,"is_placeholder":false}"""
        )
        assertEquals(false, placeholderFalse.isPlaceholder)
        assertFalse(placeholderFalse.isSyntheticPlaceholder)

        val legacyOmitted = json.decodeFromString<CockpitQuotaBucket>(
            """{"remaining_fraction":0.6,"remaining_percent":60.0}"""
        )
        assertNull(legacyOmitted.isPlaceholder)
        assertFalse(legacyOmitted.isSyntheticPlaceholder)

        val onlyPlaceholders = makeAccount(
            id = "po",
            email = "po@example.com",
            tier = "PRO",
            gemini5h = makeBucket(100.0, isPlaceholder = true),
            geminiWeekly = makeBucket(100.0, isPlaceholder = true),
            claude5h = makeBucket(100.0, isPlaceholder = true),
            claudeWeekly = makeBucket(100.0, isPlaceholder = true)
        )
        assertFalse(onlyPlaceholders.hasNonPlaceholderQuota)

        val oneRealBucket = onlyPlaceholders.copy(claudeWeekly = makeBucket(45.0, isPlaceholder = false))
        assertTrue(oneRealBucket.hasNonPlaceholderQuota)

        val noBuckets = makeAccount(
            id = "empty",
            email = "empty@example.com",
            tier = "PRO",
            gemini5h = null
        )
        assertFalse(noBuckets.hasNonPlaceholderQuota)
    }

    @Test
    fun tierGroupClassifyHandlesCanonicalVariantsAndTurkishLocale() {
        Locale.setDefault(Locale.forLanguageTag("tr-TR"))
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, TierQuotaSummary.TierGroup.classify("ULTRA"))
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, TierQuotaSummary.TierGroup.classify("  ultra "))
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, TierQuotaSummary.TierGroup.classify("ULTRA 5X"))
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, TierQuotaSummary.TierGroup.classify("ULTRA 20X"))
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, TierQuotaSummary.TierGroup.classify("g1-ultra-tier"))

        assertEquals(TierQuotaSummary.TierGroup.PRO, TierQuotaSummary.TierGroup.classify("PRO"))
        assertEquals(TierQuotaSummary.TierGroup.PRO, TierQuotaSummary.TierGroup.classify("pro"))
        assertEquals(TierQuotaSummary.TierGroup.PRO, TierQuotaSummary.TierGroup.classify("Google AI Pro"))
        assertEquals(TierQuotaSummary.TierGroup.PRO, TierQuotaSummary.TierGroup.classify("Pro Plan"))

        assertNull(TierQuotaSummary.TierGroup.classify("PRODUCER"))
        assertNull(TierQuotaSummary.TierGroup.classify("FREE"))
        assertNull(TierQuotaSummary.TierGroup.classify("TEAMS"))
        assertNull(TierQuotaSummary.TierGroup.classify("ENTERPRISE"))
        assertNull(TierQuotaSummary.TierGroup.classify(""))
        assertNull(TierQuotaSummary.TierGroup.classify("   "))
        assertNull(TierQuotaSummary.TierGroup.classify(null))
    }

    @Test
    fun tierQuotaSummaryAggregationGroupsUltraBeforeProAndExcludesPlaceholders() {
        L10n.setLanguagePreference("en")

        val pro1 = makeAccount(
            id = "p1",
            email = "p1@example.com",
            tier = "PRO",
            isCurrent = true,
            claude5h = makeBucket(100.0),
            claudeWeekly = makeBucket(40.0),
            gemini5h = makeBucket(100.0),
            geminiWeekly = makeBucket(80.0)
        )
        val pro2 = makeAccount(
            id = "p2",
            email = "p2@example.com",
            tier = "PRO",
            claude5h = makeBucket(100.0, isPlaceholder = true),
            claudeWeekly = makeBucket(50.0),
            gemini5h = makeBucket(73.4),
            geminiWeekly = makeBucket(100.0, isPlaceholder = true)
        )
        val ultra1 = makeAccount(
            id = "u1",
            email = "u1@example.com",
            tier = "ULTRA",
            claude5h = makeBucket(90.0),
            claudeWeekly = makeBucket(60.0),
            gemini5h = makeBucket(50.0),
            geminiWeekly = makeBucket(25.0)
        )
        val ultra2 = makeAccount(
            id = "u2",
            email = "u2@example.com",
            tier = "ULTRA",
            claude5h = null,
            claudeWeekly = null,
            gemini5h = makeBucket(100.0),
            geminiWeekly = makeBucket(100.0)
        )
        val teamAcc = makeAccount(
            id = "t1",
            email = "team@example.com",
            tier = "TEAMS",
            claude5h = makeBucket(100.0),
            claudeWeekly = makeBucket(100.0),
            gemini5h = makeBucket(100.0),
            geminiWeekly = makeBucket(100.0)
        )
        val freeAcc = makeAccount(
            id = "f1",
            email = "free@example.com",
            tier = "FREE",
            claude5h = null,
            claudeWeekly = makeBucket(100.0),
            gemini5h = null,
            geminiWeekly = makeBucket(100.0)
        )
        val placeholderOnly = makeAccount(
            id = "po",
            email = "po@example.com",
            tier = "PRO",
            claude5h = makeBucket(100.0, isPlaceholder = true),
            claudeWeekly = makeBucket(100.0, isPlaceholder = true),
            gemini5h = makeBucket(100.0, isPlaceholder = true),
            geminiWeekly = makeBucket(100.0, isPlaceholder = true)
        )

        val resp = CockpitQuotaResponse(
            currentAccount = pro1,
            accounts = listOf(pro1, pro2, ultra1, ultra2, teamAcc, freeAcc, placeholderOnly),
            updatedAt = 1000L
        )

        assertTrue(resp.hasMultiAccountTierSummary)
        assertEquals(1, resp.excludedFreeAccountCount)

        val geminiSummaries = resp.tierQuotaSummaries(QuotaSummaryFamily.GEMINI)
        assertEquals(2, geminiSummaries.size)

        val gUltra = geminiSummaries[0]
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, gUltra.tier)
        assertEquals("ULTRA", gUltra.id)
        assertEquals(2, gUltra.accountCount)
        assertEquals(listOf(50.0, 100.0), gUltra.shortValues)
        assertEquals(listOf(25.0, 100.0), gUltra.weekValues)
        assertEquals(75.0, gUltra.shortAverage ?: -1.0, 0.001)
        assertEquals(62.5, gUltra.weekAverage ?: -1.0, 0.001)
        assertEquals("150%", gUltra.shortText)
        assertEquals("125%", gUltra.weekText)
        assertEquals("150%", gUltra.shortCompactText)

        val gPro = geminiSummaries[1]
        assertEquals(TierQuotaSummary.TierGroup.PRO, gPro.tier)
        assertEquals("PRO", gPro.id)
        assertEquals(2, gPro.accountCount)
        assertEquals(listOf(100.0, 73.4), gPro.shortValues)
        assertEquals("173.4%", gPro.shortText)
        assertEquals("173%", gPro.shortCompactText)
        assertEquals(listOf(80.0), gPro.weekValues)
        assertEquals("80%", gPro.weekText)

        val claudeSummaries = resp.tierQuotaSummaries(QuotaSummaryFamily.CLAUDE)
        assertEquals(2, claudeSummaries.size)
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, claudeSummaries[0].tier)
        assertEquals(2, claudeSummaries[0].accountCount)
        assertEquals("90%", claudeSummaries[0].shortText)
        assertEquals("60%", claudeSummaries[0].weekText)

        assertEquals(TierQuotaSummary.TierGroup.PRO, claudeSummaries[1].tier)
        assertEquals(2, claudeSummaries[1].accountCount)
        assertEquals("100%", claudeSummaries[1].shortText)
        assertEquals("90%", claudeSummaries[1].weekText)
    }

    @Test
    fun allAccountsForSummaryDeduplicatesWithCurrentAccountLivePrecedence() {
        L10n.setLanguagePreference("en")

        val liveCur = makeAccount(
            id = "live:u1@example.com",
            email = "  U1@Example.com ",
            tier = "ULTRA",
            isCurrent = true,
            gemini5h = makeBucket(65.0),
            geminiWeekly = makeBucket(90.0),
            updatedAt = 2000L
        )
        val staleBackupDup = makeAccount(
            id = "backup-u1",
            email = "u1@example.com",
            tier = "ULTRA",
            isCurrent = false,
            gemini5h = makeBucket(100.0),
            geminiWeekly = makeBucket(100.0),
            updatedAt = 1000L
        )
        val idDup = makeAccount(
            id = "live:u1@example.com",
            email = "other@example.com",
            tier = "ULTRA",
            isCurrent = false,
            gemini5h = makeBucket(10.0),
            geminiWeekly = makeBucket(10.0),
            updatedAt = 900L
        )

        val resp = CockpitQuotaResponse(
            currentAccount = liveCur,
            accounts = listOf(staleBackupDup, idDup),
            updatedAt = 2000L
        )

        assertEquals(1, resp.allAccountsForSummary.size)
        assertEquals("live:u1@example.com", resp.allAccountsForSummary.first().id)
        val summaries = resp.tierQuotaSummaries(QuotaSummaryFamily.GEMINI)
        assertEquals(1, summaries.size)
        assertEquals(TierQuotaSummary.TierGroup.ULTRA, summaries[0].tier)
        assertEquals(1, summaries[0].accountCount)
        assertEquals("65%", summaries[0].shortText)
        assertEquals("90%", summaries[0].weekText)
        assertFalse(resp.hasMultiAccountTierSummary)
    }

    @Test
    fun progressiveMultiAccountGateAndExcludedFreeCount() {
        val pro1 = makeAccount(id = "p1", email = "p1@example.com", tier = "PRO", isCurrent = true, gemini5h = makeBucket(80.0))
        val pro2 = makeAccount(id = "p2", email = "p2@example.com", tier = "PRO", gemini5h = makeBucket(60.0))
        val ultra1 = makeAccount(id = "u1", email = "u1@example.com", tier = "ULTRA", gemini5h = makeBucket(50.0))
        val free1 = makeAccount(
            id = "f1",
            email = "f1@example.com",
            tier = "FREE",
            gemini5h = null,
            geminiWeekly = makeBucket(50.0)
        )
        val free2 = makeAccount(
            id = "f2",
            email = "f2@example.com",
            tier = "FREE",
            gemini5h = null,
            geminiWeekly = makeBucket(70.0)
        )
        val placeholderPaid = makeAccount(
            id = "p-ph",
            email = "ph@example.com",
            tier = "PRO",
            gemini5h = makeBucket(100.0, isPlaceholder = true)
        )

        val emptyResp = CockpitQuotaResponse(currentAccount = null, accounts = emptyList(), updatedAt = 1000L)
        assertFalse(emptyResp.hasMultiAccountTierSummary)
        assertEquals(0, emptyResp.excludedFreeAccountCount)

        val singleResp = CockpitQuotaResponse(currentAccount = pro1, accounts = listOf(pro1), updatedAt = 1000L)
        assertFalse(singleResp.hasMultiAccountTierSummary)

        val onePaidOneFree = CockpitQuotaResponse(currentAccount = pro1, accounts = listOf(pro1, free1), updatedAt = 1000L)
        assertFalse(onePaidOneFree.hasMultiAccountTierSummary)
        assertEquals(1, onePaidOneFree.excludedFreeAccountCount)

        val onePaidOnePlaceholder = CockpitQuotaResponse(
            currentAccount = pro1,
            accounts = listOf(pro1, placeholderPaid),
            updatedAt = 1000L
        )
        assertFalse(onePaidOnePlaceholder.hasMultiAccountTierSummary)

        val twoFreeOnly = CockpitQuotaResponse(currentAccount = free1, accounts = listOf(free1, free2), updatedAt = 1000L)
        assertFalse(twoFreeOnly.hasMultiAccountTierSummary)
        assertEquals(2, twoFreeOnly.excludedFreeAccountCount)

        val twoPaidPlusFree = CockpitQuotaResponse(
            currentAccount = pro1,
            accounts = listOf(pro1, pro2, free1, free1.copy(id = "dup-f1")),
            updatedAt = 1000L
        )
        assertTrue(twoPaidPlusFree.hasMultiAccountTierSummary)
        assertEquals(1, twoPaidPlusFree.excludedFreeAccountCount)

        val oneUltraOnePro = CockpitQuotaResponse(
            currentAccount = ultra1,
            accounts = listOf(ultra1, pro1),
            updatedAt = 1000L
        )
        assertTrue(oneUltraOnePro.hasMultiAccountTierSummary)
        assertEquals(0, oneUltraOnePro.excludedFreeAccountCount)
    }

    @Test
    fun formattingHandlesEmptyDecimalsHalfAwayRoundingAndLocales() {
        L10n.setLanguagePreference("en")
        assertEquals("--", TierQuotaSummary.formatTotal(0.0, count = 0))
        assertEquals("--", TierQuotaSummary.formatCompactTotal(0.0, count = 0))
        assertEquals("0%", TierQuotaSummary.formatTotal(0.0, count = 1))
        assertEquals("150%", TierQuotaSummary.formatTotal(150.0, count = 2))
        assertEquals("173.4%", TierQuotaSummary.formatTotal(173.4, count = 2))
        assertEquals("173.5%", TierQuotaSummary.formatTotal(173.45, count = 2))
        assertEquals("200%", TierQuotaSummary.formatTotal(199.96, count = 2))
        assertEquals("173%", TierQuotaSummary.formatCompactTotal(173.4, count = 2))
        assertEquals("174%", TierQuotaSummary.formatCompactTotal(173.5, count = 2))
        assertEquals("174%", TierQuotaSummary.formatCompactTotal(173.6, count = 2))

        L10n.setLanguagePreference("tr")
        assertEquals("%173.4", TierQuotaSummary.formatTotal(173.4, count = 2))
        assertEquals("%174", TierQuotaSummary.formatCompactTotal(173.5, count = 2))

        L10n.setLanguagePreference("de")
        assertEquals("173,4%", TierQuotaSummary.formatTotal(173.4, count = 2))
        assertEquals("173%", TierQuotaSummary.formatCompactTotal(173.4, count = 2))

        L10n.setLanguagePreference("zh")
        assertEquals("关闭", TierQuotaSummaryDisplayMode.OFF.shortTitle)
        assertEquals("摘要条", TierQuotaSummaryDisplayMode.COMPACT.shortTitle)
        assertEquals("展开卡片", TierQuotaSummaryDisplayMode.EXPANDED.shortTitle)
    }

    @Test
    fun displayModeAndFamilyPersistenceFallbackAndReactiveFlows() {
        val ctx = FakeAppContext(tempFolder.newFolder("tier-summary-prefs"))
        val prefs = PreferencesManager(ctx, null)

        // Fresh install defaults
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, prefs.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, prefs.tierQuotaSummaryDisplayModeFlow.value)
        assertEquals(QuotaSummaryFamily.GEMINI, prefs.quotaSummaryFamily)
        assertEquals(QuotaSummaryFamily.GEMINI, prefs.quotaSummaryFamilyFlow.value)

        // Update mode -> persists under exact iOS key and emits reactively
        prefs.tierQuotaSummaryDisplayMode = TierQuotaSummaryDisplayMode.EXPANDED
        assertEquals("expanded", ctx.standardPrefs.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null))
        assertEquals(TierQuotaSummaryDisplayMode.EXPANDED, prefs.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.EXPANDED, prefs.tierQuotaSummaryDisplayModeFlow.value)

        prefs.tierQuotaSummaryDisplayMode = TierQuotaSummaryDisplayMode.OFF
        assertEquals("off", ctx.standardPrefs.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null))
        assertEquals(TierQuotaSummaryDisplayMode.OFF, prefs.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.OFF, prefs.tierQuotaSummaryDisplayModeFlow.value)

        // Update family -> persists under exact iOS key and emits reactively
        prefs.quotaSummaryFamily = QuotaSummaryFamily.CLAUDE
        assertEquals("Claude", ctx.standardPrefs.getString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, null))
        assertEquals(QuotaSummaryFamily.CLAUDE, prefs.quotaSummaryFamily)
        assertEquals(QuotaSummaryFamily.CLAUDE, prefs.quotaSummaryFamilyFlow.value)

        // Reload across app restart
        val reloaded = PreferencesManager(ctx, null)
        assertEquals(TierQuotaSummaryDisplayMode.OFF, reloaded.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.OFF, reloaded.tierQuotaSummaryDisplayModeFlow.value)
        assertEquals(QuotaSummaryFamily.CLAUDE, reloaded.quotaSummaryFamily)
        assertEquals(QuotaSummaryFamily.CLAUDE, reloaded.quotaSummaryFamilyFlow.value)

        // Corrupt / unknown raw values fall back cleanly to defaults
        ctx.standardPrefs.edit()
            .putString(KEY_COCKPIT_TIER_SUMMARY_MODE, "invalid_mode")
            .putString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, "unknown_family")
            .apply()
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, reloaded.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, reloaded.tierQuotaSummaryDisplayModeFlow.value)
        assertEquals(QuotaSummaryFamily.GEMINI, reloaded.quotaSummaryFamily)
        assertEquals(QuotaSummaryFamily.GEMINI, reloaded.quotaSummaryFamilyFlow.value)

        // Enum fromRawValue edge cases
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, TierQuotaSummaryDisplayMode.fromRawValue(null))
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, TierQuotaSummaryDisplayMode.fromRawValue(""))
        assertEquals(TierQuotaSummaryDisplayMode.OFF, TierQuotaSummaryDisplayMode.fromRawValue(" OFF "))
        assertEquals(TierQuotaSummaryDisplayMode.EXPANDED, TierQuotaSummaryDisplayMode.fromRawValue("expanded"))
        assertEquals(QuotaSummaryFamily.GEMINI, QuotaSummaryFamily.fromRawValue(null))
        assertEquals(QuotaSummaryFamily.CLAUDE, QuotaSummaryFamily.fromRawValue("claude"))

        // Clearing prefs resets reactive flows back to defaults
        reloaded.tierQuotaSummaryDisplayMode = TierQuotaSummaryDisplayMode.EXPANDED
        reloaded.quotaSummaryFamily = QuotaSummaryFamily.CLAUDE
        assertEquals(TierQuotaSummaryDisplayMode.EXPANDED, reloaded.tierQuotaSummaryDisplayModeFlow.value)
        assertEquals(QuotaSummaryFamily.CLAUDE, reloaded.quotaSummaryFamilyFlow.value)

        ctx.standardPrefs.edit().clear().apply()
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, reloaded.tierQuotaSummaryDisplayMode)
        assertEquals(TierQuotaSummaryDisplayMode.COMPACT, reloaded.tierQuotaSummaryDisplayModeFlow.value)
        assertEquals(QuotaSummaryFamily.GEMINI, reloaded.quotaSummaryFamily)
        assertEquals(QuotaSummaryFamily.GEMINI, reloaded.quotaSummaryFamilyFlow.value)
    }

    private class FakeAppContext(rootDir: File) : ContextWrapper(null) {
        val standardPrefs = InMemorySharedPreferences()
        private val prefsByName = ConcurrentHashMap<String, InMemorySharedPreferences>().apply {
            put("agy_standard_prefs", standardPrefs)
        }
        private val filesRoot = File(rootDir, "files").apply { mkdirs() }
        private val cacheRoot = File(rootDir, "cache").apply { mkdirs() }

        override fun getApplicationContext(): Context = this
        override fun getFilesDir(): File = filesRoot
        override fun getCacheDir(): File = cacheRoot
        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences =
            prefsByName.computeIfAbsent(name ?: "agy_standard_prefs") { InMemorySharedPreferences() }
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val map = ConcurrentHashMap<String, Any>()
        private val listeners = CopyOnWriteArrayList<SharedPreferences.OnSharedPreferenceChangeListener>()

        override fun getAll(): MutableMap<String, *> = HashMap(map)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (map[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (map[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (map[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (map[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (map[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (map[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && map.containsKey(key)
        override fun edit(): SharedPreferences.Editor = InMemoryEditor(this, map, listeners)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {
            if (listener != null && listener !in listeners) {
                listeners.add(listener)
            }
        }
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {
            if (listener != null) {
                listeners.remove(listener)
            }
        }

        private class InMemoryEditor(
            private val prefs: SharedPreferences,
            private val target: ConcurrentHashMap<String, Any>,
            private val listeners: List<SharedPreferences.OnSharedPreferenceChangeListener>
        ) : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false

            override fun putString(key: String?, value: String?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putStringSet(key: String?, values: MutableSet<String>?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = values?.toSet()
            }
            override fun putInt(key: String?, value: Int): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putLong(key: String?, value: Long): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putFloat(key: String?, value: Float): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun putBoolean(key: String?, value: Boolean): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = value
            }
            override fun remove(key: String?): SharedPreferences.Editor = apply {
                if (key != null) pending[key] = null
            }
            override fun clear(): SharedPreferences.Editor = apply {
                clearAll = true
            }
            override fun commit(): Boolean {
                apply()
                return true
            }
            override fun apply() {
                if (clearAll) {
                    target.clear()
                    listeners.forEach { it.onSharedPreferenceChanged(prefs, null) }
                }
                for ((k, v) in pending) {
                    if (v == null) target.remove(k) else target[k] = v
                    listeners.forEach { it.onSharedPreferenceChanged(prefs, k) }
                }
            }
        }
    }
}
