package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class NotificationPreferencesSeparationTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @After
    fun tearDown() {
        L10n.setLanguagePreference("system")
    }

    @Test
    fun freshInstall_enablesPushAndLiveActivitiesIndependentlyByDefault() {
        val ctx = FakeAppContext(tempFolder.newFolder("fresh-install"))
        val prefs = PreferencesManager(ctx)

        assertTrue(prefs.enablePushNotifications)
        assertTrue(prefs.enablePushNotificationsFlow.value)
        assertTrue(prefs.enableLiveActivities)
        assertTrue(prefs.enableLiveActivitiesFlow.value)

        // Turning off Live Activities must not turn off Push Notifications
        prefs.enableLiveActivities = false
        assertFalse(prefs.enableLiveActivities)
        assertFalse(prefs.enableLiveActivitiesFlow.value)
        assertTrue(prefs.enablePushNotifications)
        assertTrue(prefs.enablePushNotificationsFlow.value)

        // Turning off Push Notifications and re-enabling Live Activities stay independent
        prefs.enablePushNotifications = false
        prefs.enableLiveActivities = true
        assertFalse(prefs.enablePushNotifications)
        assertFalse(prefs.enablePushNotificationsFlow.value)
        assertTrue(prefs.enableLiveActivities)
        assertTrue(prefs.enableLiveActivitiesFlow.value)

        // Persists across restart
        val reloaded = PreferencesManager(ctx)
        assertFalse(reloaded.enablePushNotifications)
        assertTrue(reloaded.enableLiveActivities)
    }

    @Test
    fun legacyLiveNotificationsFalse_isInheritedByBothUntilToggledIndependently() {
        val ctx = FakeAppContext(tempFolder.newFolder("legacy-off"))
        ctx.standardPrefs.edit()
            .putBoolean(PreferencesManager.KEY_LIVE_NOTIFICATIONS, false)
            .apply()

        val prefs = PreferencesManager(ctx)
        assertFalse(prefs.enablePushNotifications)
        assertFalse(prefs.enablePushNotificationsFlow.value)
        assertFalse(prefs.enableLiveActivities)
        assertFalse(prefs.enableLiveActivitiesFlow.value)

        // Re-enabling Push Notifications must leave Live Activities off
        prefs.enablePushNotifications = true
        assertTrue(prefs.enablePushNotifications)
        assertTrue(prefs.enablePushNotificationsFlow.value)
        assertFalse(prefs.enableLiveActivities)
        assertFalse(prefs.enableLiveActivitiesFlow.value)

        // clear() restores default-on for both flows and persisted values
        prefs.clear()
        assertTrue(prefs.enablePushNotifications)
        assertTrue(prefs.enablePushNotificationsFlow.value)
        assertTrue(prefs.enableLiveActivities)
        assertTrue(prefs.enableLiveActivitiesFlow.value)
    }

    @Test
    fun liveActivityActionButtonToggles_defaultOnPersistIndependentlyAndResetOnClear() {
        val ctx = FakeAppContext(tempFolder.newFolder("live-action-buttons"))
        val prefs = PreferencesManager(ctx)

        assertTrue(prefs.liveActivityShowStopButton)
        assertTrue(prefs.liveActivityShowStopButtonFlow.value)
        assertTrue(prefs.liveActivityShowApprovalButtons)
        assertTrue(prefs.liveActivityShowApprovalButtonsFlow.value)

        prefs.liveActivityShowStopButton = false
        assertFalse(prefs.liveActivityShowStopButton)
        assertFalse(prefs.liveActivityShowStopButtonFlow.value)
        assertTrue(prefs.liveActivityShowApprovalButtons)
        assertTrue(prefs.liveActivityShowApprovalButtonsFlow.value)

        prefs.liveActivityShowApprovalButtons = false
        assertFalse(prefs.liveActivityShowApprovalButtons)
        assertFalse(prefs.liveActivityShowApprovalButtonsFlow.value)

        // Persists across restart
        val reloaded = PreferencesManager(ctx)
        assertFalse(reloaded.liveActivityShowStopButton)
        assertFalse(reloaded.liveActivityShowApprovalButtons)

        // clear() restores both switches to default-on
        reloaded.clear()
        assertTrue(reloaded.liveActivityShowStopButton)
        assertTrue(reloaded.liveActivityShowStopButtonFlow.value)
        assertTrue(reloaded.liveActivityShowApprovalButtons)
        assertTrue(reloaded.liveActivityShowApprovalButtonsFlow.value)
    }

    @Test
    fun unifiedLiveUpdatesTerminology_isConsistentAcrossLocales() {
        L10n.setLanguagePreference("zh")
        assertEquals("通知与实时活动", "通知与实时活动".loc)
        assertEquals("推送通知", "推送通知".loc)
        assertEquals("实时活动", "实时活动".loc)
        assertEquals("实时活动权限", "实时活动权限".loc)
        assertEquals("系统「实时活动」未开启，点击前往系统设置开启", "系统「实时活动」未开启，点击前往系统设置开启".loc)

        L10n.setLanguagePreference("en")
        assertEquals("Notifications & Live Updates", "通知与实时活动".loc)
        assertEquals("Push Notifications", "推送通知".loc)
        assertEquals("Live Updates", "实时活动".loc)
        assertEquals("Live Updates Permission", "实时活动权限".loc)
        assertEquals("Live Updates are off in system settings. Tap to enable.", "系统「实时活动」未开启，点击前往系统设置开启".loc)

        L10n.setLanguagePreference("zh-Hant")
        assertEquals("通知與即時動態", "通知与实时活动".loc)
        assertEquals("推播通知", "推送通知".loc)
        assertEquals("即時動態", "实时活动".loc)
        assertEquals("即時動態權限", "实时活动权限".loc)

        L10n.setLanguagePreference("ja")
        assertEquals("通知とライブアップデート", "通知与实时活动".loc)
        assertEquals("プッシュ通知", "推送通知".loc)
        assertEquals("ライブアップデート", "实时活动".loc)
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
