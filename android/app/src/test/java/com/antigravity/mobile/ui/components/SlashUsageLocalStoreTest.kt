package com.antigravity.mobile.ui.components

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

class SlashUsageLocalStoreTest {

    @Before
    fun setUp() {
        SlashUsageLocalStore.resetForTest()
    }

    @After
    fun tearDown() {
        SlashUsageLocalStore.resetForTest()
    }

    @Test
    fun `peekCounts and loadCounts never touch SharedPreferences on caller thread`() = runBlocking {
        val callerThread = Thread.currentThread()
        val ctx = FakeSlashContext(
            callerThread = callerThread,
            initial = mapOf("plan" to 3, "boost" to 1, "ignored_zero" to 0)
        )

        // Cold-start peek is pure in-memory and never touches SharedPreferences
        assertTrue(SlashUsageLocalStore.peekCounts().isEmpty())
        assertEquals(0, ctx.totalPrefsOpens.get())

        // Async load hydrates on background IO executor, never on caller thread
        val loaded = SlashUsageLocalStore.loadCounts(ctx)
        assertEquals(mapOf("plan" to 3, "boost" to 1), loaded)
        assertEquals(0, ctx.callerThreadPrefsOpens.get())
        assertEquals(1, ctx.backgroundThreadPrefsOpens.get())

        // Subsequent peek and load hit memory cache with zero additional disk opens
        assertEquals(mapOf("plan" to 3, "boost" to 1), SlashUsageLocalStore.peekCounts())
        assertEquals(mapOf("plan" to 3, "boost" to 1), SlashUsageLocalStore.loadCounts(ctx))
        assertEquals(1, ctx.totalPrefsOpens.get())
    }

    @Test
    fun `record before hydration updates memory immediately without caller-thread IO and merges disk counts`() = runBlocking {
        val callerThread = Thread.currentThread()
        val ctx = FakeSlashContext(
            callerThread = callerThread,
            initial = mapOf("plan" to 3)
        )

        // Record on caller thread before disk has been loaded
        SlashUsageLocalStore.record(ctx, " /Plan ")
        SlashUsageLocalStore.record(ctx, "grill-me")
        assertEquals(0, ctx.callerThreadPrefsOpens.get())
        assertTrue((SlashUsageLocalStore.peekCounts()["plan"] ?: 0) >= 1)
        assertEquals(1, SlashUsageLocalStore.peekCounts()["grill-me"])

        // After background IO flushes, disk counts and pending deltas must merge without losing increments
        SlashUsageLocalStore.flushPendingIoForTest()
        assertEquals(0, ctx.callerThreadPrefsOpens.get())
        assertEquals(mapOf("plan" to 4, "grill-me" to 1), SlashUsageLocalStore.peekCounts())
        assertEquals(mapOf("plan" to 4, "grill-me" to 1), SlashUsageLocalStore.loadCounts(ctx))

        // Simulated restart reads persisted merged values back from SharedPreferences
        SlashUsageLocalStore.resetForTest()
        assertEquals(mapOf("plan" to 4, "grill-me" to 1), SlashUsageLocalStore.loadCounts(ctx))
        assertEquals(0, ctx.callerThreadPrefsOpens.get())
    }

    private class FakeSlashContext(
        private val callerThread: Thread,
        initial: Map<String, Int> = emptyMap()
    ) : ContextWrapper(null) {
        private val prefs = InMemorySharedPreferences(initial)
        val totalPrefsOpens = AtomicInteger(0)
        val callerThreadPrefsOpens = AtomicInteger(0)
        val backgroundThreadPrefsOpens = AtomicInteger(0)

        override fun getApplicationContext(): Context = this

        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences {
            totalPrefsOpens.incrementAndGet()
            if (Thread.currentThread() === callerThread) {
                callerThreadPrefsOpens.incrementAndGet()
            } else {
                backgroundThreadPrefsOpens.incrementAndGet()
            }
            return prefs
        }
    }

    private class InMemorySharedPreferences(initial: Map<String, Int>) : SharedPreferences {
        private val data = ConcurrentHashMap<String, Any>().apply { putAll(initial) }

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
