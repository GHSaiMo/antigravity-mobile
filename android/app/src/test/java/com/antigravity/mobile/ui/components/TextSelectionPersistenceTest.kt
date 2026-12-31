package com.antigravity.mobile.ui.components

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.TextSelectionSheetMode
import com.antigravity.mobile.data.service.textSelectionSheetMode
import com.antigravity.mobile.data.service.textSelectionSheetModeFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class TextSelectionPersistenceTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun defaultMode_isTokensWhenUnset() {
        val ctx = FakeAppContext(tempFolder.newFolder("default-mode"))
        val prefs = PreferencesManager(ctx)

        assertEquals("antigravity.text_selection_sheet_mode", TextSelectionSheetMode.STORAGE_KEY)
        assertEquals(TextSelectionSheetMode.TOKENS, prefs.textSelectionSheetMode)
        assertEquals(TextSelectionSheetMode.TOKENS, prefs.textSelectionSheetModeFlow.value)
    }

    @Test
    fun modeRoundTrip_persistsAcrossPreferencesManagerRestart() {
        val ctx = FakeAppContext(tempFolder.newFolder("round-trip"))
        val prefs = PreferencesManager(ctx)

        // Switch to FREE
        prefs.textSelectionSheetMode = TextSelectionSheetMode.FREE
        assertEquals(TextSelectionSheetMode.FREE, prefs.textSelectionSheetMode)
        assertEquals(TextSelectionSheetMode.FREE, prefs.textSelectionSheetModeFlow.value)
        assertEquals("free", ctx.standardPrefs.getString(TextSelectionSheetMode.STORAGE_KEY, null))

        // Reload fresh PreferencesManager backed by the same SharedPreferences
        val reloaded = PreferencesManager(ctx)
        assertEquals(TextSelectionSheetMode.FREE, reloaded.textSelectionSheetMode)
        assertEquals(TextSelectionSheetMode.FREE, reloaded.textSelectionSheetModeFlow.value)

        // Switch back to TOKENS
        reloaded.textSelectionSheetMode = TextSelectionSheetMode.TOKENS
        assertEquals(TextSelectionSheetMode.TOKENS, reloaded.textSelectionSheetMode)
        assertEquals(TextSelectionSheetMode.TOKENS, reloaded.textSelectionSheetModeFlow.value)
        assertEquals("tokens", ctx.standardPrefs.getString(TextSelectionSheetMode.STORAGE_KEY, null))

        val reloadedAgain = PreferencesManager(ctx)
        assertEquals(TextSelectionSheetMode.TOKENS, reloadedAgain.textSelectionSheetMode)
    }

    @Test
    fun invalidPersistedValues_fallbackSafelyToTokens() {
        val invalidInputs = listOf(null, "", "   ", "unknown", "big_bang", "FREE", "TOKENS", "free ")
        for (raw in invalidInputs) {
            assertEquals(
                "Expected '$raw' to fall back to TOKENS",
                TextSelectionSheetMode.TOKENS,
                TextSelectionSheetMode.fromStorageValue(raw)
            )
        }
        assertEquals(TextSelectionSheetMode.TOKENS, TextSelectionSheetMode.fromStorageValue("tokens"))
        assertEquals(TextSelectionSheetMode.FREE, TextSelectionSheetMode.fromStorageValue("free"))

        val ctx = FakeAppContext(tempFolder.newFolder("invalid-fallback"))
        ctx.standardPrefs.edit()
            .putString(TextSelectionSheetMode.STORAGE_KEY, "corrupted_value")
            .apply()

        val prefs = PreferencesManager(ctx)
        assertEquals(TextSelectionSheetMode.TOKENS, prefs.textSelectionSheetMode)
        assertEquals(TextSelectionSheetMode.TOKENS, prefs.textSelectionSheetModeFlow.value)
    }

    @Test
    fun lazyBigBangBuildGate_buildsOnlyWhenTokensActiveAndUncached() {
        val cachedDoc = BigBangDocument(
            fullText = "hello world",
            sections = emptyList(),
            allTokens = emptyList()
        )

        // Opening in FREE mode must skip Big Bang tokenization
        assertFalse(shouldBuildBigBangDocument(TextSelectionSheetMode.FREE, cachedDocument = null))
        assertFalse(shouldBuildBigBangDocument(TextSelectionSheetMode.FREE, cachedDocument = cachedDoc))

        // Opening or switching to TOKENS builds once when uncached, then reuses cache
        assertTrue(shouldBuildBigBangDocument(TextSelectionSheetMode.TOKENS, cachedDocument = null))
        assertFalse(shouldBuildBigBangDocument(TextSelectionSheetMode.TOKENS, cachedDocument = cachedDoc))
    }

    private class FakeAppContext(private val rootDir: File) : ContextWrapper(null) {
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
        override fun edit(): SharedPreferences.Editor = InMemoryEditor(map)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}

        private class InMemoryEditor(private val target: ConcurrentHashMap<String, Any>) : SharedPreferences.Editor {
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
                if (clearAll) target.clear()
                for ((k, v) in pending) {
                    if (v == null) target.remove(k) else target[k] = v
                }
            }
        }
    }
}
