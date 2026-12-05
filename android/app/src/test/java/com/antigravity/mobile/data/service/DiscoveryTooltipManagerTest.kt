package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.ConcurrentHashMap

class DiscoveryTooltipManagerTest {

    @Before
    fun resetSession() {
        DiscoveryTooltipManager.resetSessionStateForTest()
    }

    @Test
    fun `favorite models tip requires 24h maturity, live non-customized catalog, and staggers after long-press tip`() {
        val ctx = FakeTipsContext()
        val t0 = 1_700_000_000_000L
        val afterOneDay = t0 + DiscoveryTooltipManager.MATURITY_INTERVAL_MS

        DiscoveryTooltipManager.ensureFirstLaunchRecorded(ctx, nowMs = t0)
        // Before first-day model long-press tip is seen -> blocked
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )

        DiscoveryTooltipManager.markModelLongPressTipSeen(ctx)
        // Before 24h maturity -> blocked
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = t0 + DiscoveryTooltipManager.MATURITY_INTERVAL_MS - 1L
            )
        )
        // Without live catalog -> blocked
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = false,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
        // Already customized on gateway -> blocked
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = true,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
        // Same visit as model long-press tip -> staggered
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = true,
                nowMs = afterOneDay
            )
        )
        // Eligible after 24h when untouched and live
        assertTrue(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )

        // Showing once permanently marks seen AND consumes session chat-tip slot so permission tip staggers
        DiscoveryTooltipManager.markFavoriteModelsTipSeen(ctx, markSessionShown = true)
        assertTrue(DiscoveryTooltipManager.hasSeenFavoriteModelsTip(ctx))
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay + 86_400_000L
            )
        )
        assertFalse(
            DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                context = ctx,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )

        // Next app session allows permission tip while favorite-models tip remains permanently seen
        DiscoveryTooltipManager.resetSessionStateForTest()
        assertTrue(
            DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                context = ctx,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
    }

    @Test
    fun `touching favorite models in Settings before 24h permanently skips tip without consuming permission tip slot`() {
        val ctx = FakeTipsContext()
        val t0 = 1_700_000_000_000L
        val afterOneDay = t0 + DiscoveryTooltipManager.MATURITY_INTERVAL_MS

        DiscoveryTooltipManager.ensureFirstLaunchRecorded(ctx, nowMs = t0)
        DiscoveryTooltipManager.markModelLongPressTipSeen(ctx)
        DiscoveryTooltipManager.markFavoriteModelsTipSeen(ctx, markSessionShown = false)

        assertFalse(
            DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = ctx,
                hasLiveCatalog = true,
                isCustomized = false,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
        assertTrue(
            DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                context = ctx,
                shownModelTipThisVisit = false,
                nowMs = afterOneDay
            )
        )
    }

    private class FakeTipsContext : ContextWrapper(null) {
        private val stores = ConcurrentHashMap<String, InMemorySharedPreferences>()
        override fun getApplicationContext(): Context = this
        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences =
            stores.computeIfAbsent(name ?: "default") { InMemorySharedPreferences() }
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
