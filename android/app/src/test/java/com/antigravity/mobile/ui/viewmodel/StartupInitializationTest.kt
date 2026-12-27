package com.antigravity.mobile.ui.viewmodel

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.ModelOption
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DraftSyncManager
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class StartupInitializationTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun resetRuntimeState() {
        GatewayRuntimeState.sync(null, emptyList())
    }

    @Test
    fun `fresh unpaired launch initializes core services and ViewModels without NPE`() {
        val fakeCtx = FakeAppContext(tempFolder.newFolder("fresh"))
        val prefs = PreferencesManager(fakeCtx)
        val apiClient = ApiClient(fakeCtx, prefs, connectionManager = null)
        val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
        val draftSyncManager = DraftSyncManager(apiClient, prefs)

        val listVm = ConversationListViewModel(
            apiClient = apiClient,
            prefs = prefs,
            draftSyncManager = draftSyncManager
        )
        val chatVm = ChatViewModel(
            apiClient = apiClient,
            wsClient = wsClient,
            prefs = prefs,
            draftSyncManager = draftSyncManager
        )

        assertTrue(listVm.uiState.value is ConversationListUiState.Success)
        assertEquals("", chatVm.inputText.value)
        assertNotNull(ApiClient.defaultInstance)

        draftSyncManager.close()
    }

    @Test
    fun `launch with cached conversations and cached model catalog hydrates cleanly`() {
        val fakeCtx = FakeAppContext(tempFolder.newFolder("cached"))
        val seedConversations = listOf(
            ConversationItem(
                id = "conv-1",
                title = "Pinned task",
                workspaceName = "antigravity-mobile",
                status = ConversationStatus.IDLE,
                isPinned = true,
                lastModifiedTime = "2026-12-03T12:00:00Z"
            ),
            ConversationItem(
                id = "conv-2",
                title = "Regular task",
                workspaceName = "antigravity-mobile",
                status = ConversationStatus.RUNNING,
                isPinned = false,
                lastModifiedTime = "2026-12-03T12:05:00Z"
            )
        )
        val seedCatalog = ModelsResponse(
            live = true,
            models = listOf(
                ModelOption(
                    id = "gemini-4-neon",
                    name = "Gemini 4 Neon",
                    provider = "gemini"
                )
            )
        )
        fakeCtx.standardPrefs.edit()
            .putString("cached_conversations_json", JsonConfig.instance.encodeToString(seedConversations))
            .putString("cached_model_catalog_json", JsonConfig.instance.encodeToString(seedCatalog))
            .apply()

        val prefs = PreferencesManager(fakeCtx)
        assertNotNull(
            "PreferencesManager should hydrate cachedModelCatalog into modelCatalogFlow during init",
            prefs.modelCatalogFlow.value
        )
        assertEquals(1, prefs.modelCatalogFlow.value?.models?.size)

        val apiClient = ApiClient(fakeCtx, prefs, connectionManager = null)
        val draftSyncManager = DraftSyncManager(apiClient, prefs)
        val listVm = ConversationListViewModel(
            apiClient = apiClient,
            prefs = prefs,
            draftSyncManager = draftSyncManager
        )

        // Cached conversations are decoded & sorted during init (pinned first), without crashing on uninitialized order fields.
        assertEquals(listOf("conv-1", "conv-2"), listVm.allConversations().map { it.id })

        draftSyncManager.close()
    }

    @Test
    fun `demo mode launch initializes paired ViewModel paths without crashing`() {
        val fakeCtx = FakeAppContext(tempFolder.newFolder("demo"))
        val prefs = PreferencesManager(fakeCtx)
        prefs.enterDemoMode()
        try {
            val apiClient = ApiClient(fakeCtx, prefs, connectionManager = null)
            val wsClient = StreamWebSocketClient(prefs, connectionManager = null)
            val draftSyncManager = DraftSyncManager(apiClient, prefs)

            val listVm = ConversationListViewModel(
                apiClient = apiClient,
                prefs = prefs,
                draftSyncManager = draftSyncManager
            )
            val chatVm = ChatViewModel(
                apiClient = apiClient,
                wsClient = wsClient,
                prefs = prefs,
                draftSyncManager = draftSyncManager
            )

            assertNotNull(listVm.uiState.value)
            assertEquals("", chatVm.inputText.value)
            draftSyncManager.close()
        } finally {
            prefs.exitDemoMode()
        }
    }

    @Test
    fun `fresh defaults keep display and input preferences clean and clear resets all flows`() {
        val fakeCtx = FakeAppContext(tempFolder.newFolder("workbench-clear"))
        val prefs = PreferencesManager(fakeCtx)

        assertFalse(prefs.groupConversationsByWorkspaceFlow.value)
        assertFalse(prefs.showHomeStatusFilterBarFlow.value)
        assertFalse(prefs.showConversationBranchBadgeFlow.value)
        assertTrue(prefs.cardIconWorkspaceFilterEnabledFlow.value)
        assertTrue(prefs.useFloatingOverviewHubFlow.value)
        assertFalse(prefs.useGlassAttachmentPopoverFlow.value)
        assertFalse(prefs.useFloatingComposerFlow.value)
        assertFalse(prefs.managedQueueMergeEnabledFlow.value)
        assertFalse(prefs.newChatLaunchpadEnabled)
        assertFalse(prefs.newChatLaunchpadEnabledFlow.value)
        assertFalse(prefs.confirmBeforeStop)
        assertFalse(prefs.confirmBeforeStopFlow.value)
        assertFalse(prefs.showInputBarPermissionChipFlow.value)
        assertFalse(prefs.enableVoiceMode)
        assertFalse(prefs.enableVoiceModeFlow.value)
        assertTrue(prefs.enableWeChatHoldToTalk)
        assertTrue(prefs.enableWeChatHoldToTalkFlow.value)
        assertFalse(prefs.wechatVoiceBarActive)
        assertFalse(prefs.wechatVoiceBarActiveFlow.value)

        prefs.useFloatingOverviewHub = false
        prefs.groupConversationsByWorkspace = true
        prefs.showHomeStatusFilterBar = true
        prefs.showConversationBranchBadge = true
        prefs.cardIconWorkspaceFilterEnabled = false
        prefs.useGlassAttachmentPopover = true
        prefs.useFloatingComposer = true
        prefs.managedQueueMergeEnabled = true
        prefs.confirmBeforeStop = true
        prefs.showInputBarPermissionChip = true
        prefs.showToolDetails = false
        prefs.showAlwaysContextMeter = false
        prefs.newChatLaunchpadEnabled = true
        prefs.weeklyPaceCursorEnabled = false
        prefs.modelPickerQuotaEnabled = false
        prefs.cockpitEmailMasked = true
        prefs.enableVoiceMode = true
        prefs.enableWeChatHoldToTalk = false
        prefs.wechatVoiceBarActive = true

        assertTrue(prefs.enableVoiceModeFlow.value)
        assertFalse(prefs.enableWeChatHoldToTalkFlow.value)
        assertTrue(prefs.wechatVoiceBarActiveFlow.value)

        // Explicit opt-out persists across restarts
        val restartedVoicePrefs = PreferencesManager(fakeCtx)
        assertTrue(restartedVoicePrefs.enableVoiceMode)
        assertFalse(restartedVoicePrefs.enableWeChatHoldToTalk)
        assertTrue(restartedVoicePrefs.wechatVoiceBarActive)

        assertFalse(prefs.useFloatingOverviewHubFlow.value)
        assertTrue(prefs.groupConversationsByWorkspaceFlow.value)
        assertFalse(prefs.cardIconWorkspaceFilterEnabledFlow.value)
        assertTrue(prefs.useFloatingComposerFlow.value)
        assertTrue(prefs.confirmBeforeStopFlow.value)
        assertTrue(prefs.showInputBarPermissionChipFlow.value)

        prefs.clear()

        assertEquals("system", com.antigravity.mobile.ui.util.L10n.getLanguagePreference())

        assertFalse(prefs.groupConversationsByWorkspaceFlow.value)
        assertFalse(prefs.showHomeStatusFilterBarFlow.value)
        assertFalse(prefs.showConversationBranchBadgeFlow.value)
        assertTrue(prefs.cardIconWorkspaceFilterEnabledFlow.value)
        assertTrue(prefs.useFloatingOverviewHubFlow.value)
        assertFalse(prefs.useGlassAttachmentPopoverFlow.value)
        assertFalse(prefs.useFloatingComposerFlow.value)
        assertFalse(prefs.managedQueueMergeEnabledFlow.value)
        assertFalse(prefs.confirmBeforeStop)
        assertFalse(prefs.confirmBeforeStopFlow.value)
        assertFalse(prefs.showInputBarPermissionChip)
        assertFalse(prefs.showInputBarPermissionChipFlow.value)
        assertFalse(prefs.enableVoiceMode)
        assertFalse(prefs.enableVoiceModeFlow.value)
        assertTrue(prefs.enableWeChatHoldToTalk)
        assertTrue(prefs.enableWeChatHoldToTalkFlow.value)
        assertFalse(prefs.wechatVoiceBarActive)
        assertFalse(prefs.wechatVoiceBarActiveFlow.value)
        assertTrue(prefs.showToolDetailsFlow.value)
        assertTrue(prefs.showRunningTasksExpandedFlow.value)
        assertTrue(prefs.showAlwaysContextMeterFlow.value)
        assertFalse(prefs.newChatLaunchpadEnabled)
        assertFalse(prefs.newChatLaunchpadEnabledFlow.value)
        assertTrue(prefs.weeklyPaceCursorFlow.value)
        assertTrue(prefs.modelPickerQuotaEnabledFlow.value)
        assertFalse(prefs.cockpitEmailMaskedFlow.value)
        assertFalse(prefs.enableVoiceMode)
        assertFalse(prefs.enableVoiceModeFlow.value)
        assertTrue(prefs.enableWeChatHoldToTalk)
        assertTrue(prefs.enableWeChatHoldToTalkFlow.value)
        assertFalse(prefs.wechatVoiceBarActive)
        assertFalse(prefs.wechatVoiceBarActiveFlow.value)
    }

    @Test
    fun `legacy collapsed bottom task bar migrates to floating overview hub once while expanded stays bottom bar`() {
        // 1. Existing user with collapsed bottom task bar -> migrates to Floating Overview Hub
        val collapsedCtx = FakeAppContext(tempFolder.newFolder("legacy-collapsed-tasks"))
        collapsedCtx.standardPrefs.edit()
            .putBoolean("display_options_migrated_v1", true)
            .putBoolean(PreferencesManager.KEY_USE_FLOATING_OVERVIEW_HUB, false)
            .putBoolean("show_running_tasks_expanded", false)
            .apply()
        val migratedPrefs = PreferencesManager(collapsedCtx)
        assertTrue(migratedPrefs.useFloatingOverviewHub)
        assertTrue(migratedPrefs.useFloatingOverviewHubFlow.value)
        assertTrue(migratedPrefs.showRunningTasksExpanded)

        // After one-time migration, user can manually switch back to Bottom Bar and it sticks across restarts
        migratedPrefs.useFloatingOverviewHub = false
        val restartedPrefs = PreferencesManager(collapsedCtx)
        assertFalse(restartedPrefs.useFloatingOverviewHub)
        assertTrue(restartedPrefs.showRunningTasksExpanded)

        // 2. Existing user with expanded bottom task bar -> stays on Bottom Bar (always expanded)
        val expandedCtx = FakeAppContext(tempFolder.newFolder("legacy-expanded-tasks"))
        expandedCtx.standardPrefs.edit()
            .putBoolean("display_options_migrated_v1", true)
            .putBoolean(PreferencesManager.KEY_USE_FLOATING_OVERVIEW_HUB, false)
            .putBoolean("show_running_tasks_expanded", true)
            .apply()
        val expandedPrefs = PreferencesManager(expandedCtx)
        assertFalse(expandedPrefs.useFloatingOverviewHub)
        assertTrue(expandedPrefs.showRunningTasksExpanded)
    }

    @Test
    fun `legacy install upgrades preserve floating overview hub off while fresh installs stay on`() {
        // 1. Existing install (already ran display_options_migrated_v1, never touched overview hub) -> stays OFF
        val legacyCtx = FakeAppContext(tempFolder.newFolder("legacy-upgrade"))
        legacyCtx.standardPrefs.edit()
            .putBoolean("display_options_migrated_v1", true)
            .apply()
        val legacyPrefs = PreferencesManager(legacyCtx)
        assertFalse(legacyPrefs.useFloatingOverviewHub)
        assertFalse(legacyPrefs.useFloatingOverviewHubFlow.value)
        assertTrue(legacyCtx.standardPrefs.contains(PreferencesManager.KEY_USE_FLOATING_OVERVIEW_HUB))

        // 2. Existing install where user had already opted in -> stays ON
        val optedInCtx = FakeAppContext(tempFolder.newFolder("legacy-opted-in"))
        optedInCtx.standardPrefs.edit()
            .putBoolean("display_options_migrated_v1", true)
            .putBoolean(PreferencesManager.KEY_USE_FLOATING_OVERVIEW_HUB, true)
            .apply()
        val optedInPrefs = PreferencesManager(optedInCtx)
        assertTrue(optedInPrefs.useFloatingOverviewHub)
        assertTrue(optedInPrefs.useFloatingOverviewHubFlow.value)

        // 3. Very old install (pre-v1 migration, only has gateway_base_url) -> stays OFF
        val ancientCtx = FakeAppContext(tempFolder.newFolder("ancient-upgrade"))
        ancientCtx.standardPrefs.edit()
            .putString("gateway_base_url", "https://example.invalid")
            .apply()
        val ancientPrefs = PreferencesManager(ancientCtx)
        assertFalse(ancientPrefs.useFloatingOverviewHub)
        assertFalse(ancientPrefs.useFloatingOverviewHubFlow.value)

        // 4. Fresh install defaults ON and stays ON across subsequent restarts even after pairing
        val freshCtx = FakeAppContext(tempFolder.newFolder("fresh-install-restart"))
        val firstRun = PreferencesManager(freshCtx)
        assertTrue(firstRun.useFloatingOverviewHub)
        assertTrue(firstRun.useFloatingOverviewHubFlow.value)
        freshCtx.standardPrefs.edit()
            .putString("gateway_base_url", "https://example.invalid")
            .apply()
        val secondRun = PreferencesManager(freshCtx)
        assertTrue(secondRun.useFloatingOverviewHub)
        assertTrue(secondRun.useFloatingOverviewHubFlow.value)
    }

    @Test
    fun `syncUIPreferencesFromGateway in demo mode never overwrites display toggles`() = runBlocking {
        val context = FakeAppContext(tempFolder.newFolder("demo-prefs-sync"))
        val prefs = PreferencesManager(context)
        val prevClient = ApiClient.defaultInstance
        try {
            prefs.enterDemoMode()
            ApiClient.defaultInstance = ApiClient(context, prefs)
            prefs.showToolDetails = false
            prefs.confirmBeforeStop = true

            prefs.syncUIPreferencesFromGateway()

            assertEquals("system", com.antigravity.mobile.ui.util.L10n.getLanguagePreference())
            assertFalse(prefs.showToolDetails)
            assertTrue(prefs.confirmBeforeStop)
        } finally {
            prefs.exitDemoMode()
            ApiClient.defaultInstance = prevClient
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun `legacy app_language override is cleared on init and remote roaming appLanguage is ignored`() {
        val context = FakeAppContext(tempFolder.newFolder("system-only-lang"))
        context.standardPrefs.edit()
            .putString("app_language", "tr")
            .apply()
        try {
            val prefs = PreferencesManager(context)
            assertFalse("Legacy app_language key must be cleared on startup", context.standardPrefs.contains("app_language"))
            assertEquals("system", com.antigravity.mobile.ui.util.L10n.getLanguagePreference())

            prefs.applyRemoteUIPreferences(
                com.antigravity.mobile.data.model.RoamingUIPreferences(
                    showToolDetails = false,
                    appLanguage = "ja",
                    updatedAtMs = 123456789L
                )
            )
            assertFalse(prefs.showToolDetails)
            assertFalse("Remote appLanguage must never persist app_language override", context.standardPrefs.contains("app_language"))
            assertEquals("system", com.antigravity.mobile.ui.util.L10n.getLanguagePreference())
        } finally {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("system")
        }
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
