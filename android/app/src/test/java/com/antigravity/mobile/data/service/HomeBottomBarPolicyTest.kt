package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.ui.components.prepareCustomPluginSlotTarget
import com.antigravity.mobile.ui.util.L10n
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class HomeBottomBarPolicyTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @After
    fun tearDown() {
        L10n.setLanguagePreference("system")
    }

    private val feishuTarget = HomeBottomPluginTarget(
        id = "mcp:feishu_triage:open_board",
        kind = HomeBottomPluginTarget.Kind.MCP_APP_GLOBAL,
        pluginId = "feishu-triage",
        serverName = "feishu_triage",
        toolName = "open_board",
        resourceUri = "ui://feishu/board.html",
        title = "飞书分诊台",
        symbolName = "tray.full"
    )

    private val tasksTarget = HomeBottomPluginTarget(
        id = "mcp:tasks_tasks:open_tasks",
        kind = HomeBottomPluginTarget.Kind.MCP_APP_GLOBAL,
        pluginId = "tasks",
        serverName = "tasks_tasks",
        toolName = "open_tasks",
        resourceUri = "ui://tasks/app.html",
        title = "Tasks",
        symbolName = "checklist",
        hasAuxPaneEntrypoint = true
    )

    @Test
    fun allSixPresets_applyCleanlyAndMatchSummaryText() {
        L10n.setLanguagePreference("zh")
        assertEquals(6, HomeBottomBarPolicy.presets.size)
        val expectedIds = listOf(
            "classic",
            "newchat_tri",
            "plugin_direct",
            "skill_archive",
            "duo_ops",
            "minimal_newchat"
        )
        assertEquals(expectedIds, HomeBottomBarPolicy.presets.map { it.id })

        val ctx = FakeAppContext(tempFolder.newFolder("presets"))
        val prefs = PreferencesManager(ctx)

        for (preset in HomeBottomBarPolicy.presets) {
            prefs.applyHomeBottomPreset(preset)
            assertEquals("preset ${preset.id} left", preset.left, prefs.homeBottomLeft)
            assertEquals("preset ${preset.id} center", preset.center, prefs.homeBottomCenter)
            val expectedRight = if (preset.left == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else preset.right
            assertEquals("preset ${preset.id} right", expectedRight, prefs.effectiveHomeBottomRight)
            assertEquals("preset ${preset.id} summary", preset.localizedTitle, prefs.homeBottomSummaryText())

            // Reload from persisted SharedPreferences to verify round-trip
            val reloaded = PreferencesManager(ctx)
            assertEquals(preset.left, reloaded.homeBottomLeft)
            assertEquals(preset.center, reloaded.homeBottomCenter)
            assertEquals(expectedRight, reloaded.effectiveHomeBottomRight)
        }
    }

    @Test
    fun defaultSlots_areClassicSearch() {
        val def = HomeBottomBarSlots()
        assertEquals(HomeBottomSideItem.HOME_MENU, def.left)
        assertEquals(HomeBottomCenterItem.SEARCH_BAR, def.center)
        assertEquals(HomeBottomSideItem.NONE, def.effectiveRight)
        assertTrue(def.hasAnySearch)
    }

    @Test
    fun leftNone_locksRightToNoneAndRestrictsRightOptions() {
        val reconciled = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.NONE,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.COMPACT_SEARCH
            )
        )
        assertEquals(HomeBottomSideItem.NONE, reconciled.left)
        assertEquals(HomeBottomSideItem.NONE, reconciled.right)
        assertEquals(HomeBottomSideItem.NONE, reconciled.effectiveRight)
        assertFalse(reconciled.hasAnySearch)
        assertEquals(
            listOf(HomeBottomSideItem.NONE),
            HomeBottomBarPolicy.rightOptions(
                center = HomeBottomCenterItem.NEW_CHAT,
                left = HomeBottomSideItem.NONE
            )
        )
    }

    @Test
    fun singletonDedup_clearsDuplicateRightAndExcludesLeftFromRightOptions() {
        val dupArchived = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.ARCHIVED,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.ARCHIVED
            )
        )
        assertEquals(HomeBottomSideItem.ARCHIVED, dupArchived.left)
        assertEquals(HomeBottomSideItem.NONE, dupArchived.right)

        val opts = HomeBottomBarPolicy.rightOptions(
            center = HomeBottomCenterItem.NEW_CHAT,
            left = HomeBottomSideItem.SKILLS
        )
        assertFalse(HomeBottomSideItem.SKILLS in opts)
        assertTrue(HomeBottomSideItem.ARCHIVED in opts)
        assertTrue(HomeBottomSideItem.COMPACT_SEARCH in opts)
        assertFalse(HomeBottomSideItem.COMPACT_NEW_CHAT in opts)
    }

    @Test
    fun dualCustomPlugin_allowedOnlyWhenTargetIdsDiffer() {
        val dualDistinct = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.CUSTOM_PLUGIN,
                center = HomeBottomCenterItem.SEARCH_BAR,
                right = HomeBottomSideItem.CUSTOM_PLUGIN,
                leftPluginTarget = feishuTarget,
                rightPluginTarget = tasksTarget
            )
        )
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, dualDistinct.left)
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, dualDistinct.right)
        assertTrue(
            HomeBottomSideItem.CUSTOM_PLUGIN in HomeBottomBarPolicy.rightOptions(
                center = HomeBottomCenterItem.SEARCH_BAR,
                left = HomeBottomSideItem.CUSTOM_PLUGIN
            )
        )

        val dualSame = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.CUSTOM_PLUGIN,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.CUSTOM_PLUGIN,
                leftPluginTarget = feishuTarget,
                rightPluginTarget = feishuTarget
            )
        )
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, dualSame.left)
        assertEquals(HomeBottomSideItem.NONE, dualSame.right)
    }

    @Test
    fun centerTransitions_reconcileContextualRightItemsCleanly() {
        val toNewChat = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.HOME_MENU,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.COMPACT_NEW_CHAT
            ),
            previousCenter = HomeBottomCenterItem.SEARCH_BAR
        )
        assertEquals(HomeBottomSideItem.COMPACT_SEARCH, toNewChat.right)
        assertTrue(toNewChat.hasAnySearch)

        val toSearchClear = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.HOME_MENU,
                center = HomeBottomCenterItem.SEARCH_BAR,
                right = HomeBottomSideItem.COMPACT_SEARCH
            ),
            previousCenter = HomeBottomCenterItem.NEW_CHAT
        )
        assertEquals(HomeBottomSideItem.NONE, toSearchClear.right)

        val toSearchKeepPlugin = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.HOME_MENU,
                center = HomeBottomCenterItem.SEARCH_BAR,
                right = HomeBottomSideItem.CUSTOM_PLUGIN,
                rightPluginTarget = feishuTarget
            ),
            previousCenter = HomeBottomCenterItem.NEW_CHAT
        )
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, toSearchKeepPlugin.right)

        // Left slot can never hold right-only contextual buttons
        val invalidLeft = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.COMPACT_SEARCH,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.ARCHIVED
            )
        )
        assertEquals(HomeBottomSideItem.HOME_MENU, invalidLeft.left)
        assertEquals(HomeBottomSideItem.ARCHIVED, invalidLeft.right)
    }

    @Test
    fun splitSidebarMirrorShortcut_prefersRightThenLeftUtility() {
        val rightMirror = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.SKILLS,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.CUSTOM_PLUGIN,
                rightPluginTarget = feishuTarget
            )
        )
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN to true, rightMirror)

        val leftMirror = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.ARCHIVED,
                center = HomeBottomCenterItem.NEW_CHAT,
                right = HomeBottomSideItem.COMPACT_SEARCH
            )
        )
        assertEquals(HomeBottomSideItem.ARCHIVED to false, leftMirror)

        val noneMirror = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            HomeBottomBarSlots(
                left = HomeBottomSideItem.HOME_MENU,
                center = HomeBottomCenterItem.SEARCH_BAR,
                right = HomeBottomSideItem.NONE
            )
        )
        assertNull(noneMirror)
    }

    @Test
    fun lastUsedQuickNewChat_persistsAndResolvesPureChatSentinel() {
        L10n.setLanguagePreference("zh")
        val ctx = FakeAppContext(tempFolder.newFolder("quick-new-sentinel"))
        val prefs = PreferencesManager(ctx)

        val projA = ProjectItem(
            rawId = "pid-a",
            name = "antigravity-mobile",
            uri = "file:///Users/dev/antigravity-mobile",
            path = "/Users/dev/antigravity-mobile"
        )
        val projB = ProjectItem(
            rawId = "pid-b",
            name = "risk-engine",
            alias = "风控引擎",
            uri = "file:///Users/dev/risk-engine",
            path = "/Users/dev/risk-engine"
        )
        val cloud = ProjectItem(rawId = "cloud", name = "Cloud", isCloud = true)
        val archived = ProjectItem(rawId = "pid-old", name = "old", uri = "file:///Users/dev/old", archived = true)
        val allProjects = listOf(projA, projB, ProjectItem.PURE_CHAT, cloud, archived)

        prefs.quickNewChatTargetMode = QuickNewChatTargetMode.LAST_USED

        // 1. Recording Pure Chat stores "__pure_chat__" sentinel and clears name
        prefs.recordLastUsedQuickNewWorkspace(ProjectItem.PURE_CHAT)
        assertEquals(QUICK_NEW_CHAT_PURE_CHAT_SENTINEL, prefs.lastUsedQuickNewWorkspaceUri)
        assertEquals("", prefs.lastUsedQuickNewWorkspaceName)

        // 2. LAST_USED resolves back to PURE_CHAT
        val resolvedPure = prefs.resolveQuickNewChatProject(allProjects)
        assertNotNull(resolvedPure)
        assertTrue(resolvedPure!!.isPureChat)
        assertEquals("上次 · 独立对话", prefs.quickNewChatTargetSummary(allProjects))
        assertEquals("独立对话", prefs.quickNewChatBottomSubtitle(allProjects))

        // 3. Cloud & archived must not overwrite sentinel memory
        prefs.recordLastUsedQuickNewWorkspace(cloud)
        prefs.recordLastUsedQuickNewWorkspace(archived)
        assertEquals(QUICK_NEW_CHAT_PURE_CHAT_SENTINEL, prefs.lastUsedQuickNewWorkspaceUri)

        // 4. WORKSPACE mode with missing selected workspace must NOT resolve to PURE_CHAT via sentinel
        prefs.quickNewChatTargetMode = QuickNewChatTargetMode.WORKSPACE
        prefs.quickNewChatWorkspaceUri = "file:///Users/dev/deleted"
        prefs.quickNewChatWorkspaceName = "deleted"
        val workspaceFallback = prefs.resolveQuickNewChatProject(allProjects)
        assertNotNull(workspaceFallback)
        assertFalse(workspaceFallback!!.isPureChat)
        assertEquals(projA.id, workspaceFallback.id)

        // 5. Switching back to LAST_USED and recording a real workspace resolves to that workspace
        prefs.quickNewChatTargetMode = QuickNewChatTargetMode.LAST_USED
        prefs.recordLastUsedQuickNewWorkspace(projB)
        val resolvedB = prefs.resolveQuickNewChatProject(allProjects)
        assertNotNull(resolvedB)
        assertEquals(projB.id, resolvedB!!.id)
        assertEquals("上次 · 风控引擎", prefs.quickNewChatTargetSummary(allProjects))
        assertEquals("风控引擎", prefs.quickNewChatBottomSubtitle(allProjects))

        // 6. PICKER mode returns null subtitle so bottom capsule renders single-line "新对话"
        prefs.quickNewChatTargetMode = QuickNewChatTargetMode.PICKER
        assertNull(prefs.resolveQuickNewChatProject(allProjects))
        assertNull(prefs.quickNewChatBottomSubtitle(allProjects))
    }

    @Test
    fun homeIconTheme_defaultsToIndigoPersistsAcrossReloadAndSyncsLiveFlows() {
        val ctx = FakeAppContext(tempFolder.newFolder("icon-theme"))
        val prefs1 = PreferencesManager(ctx)
        val prefs2 = PreferencesManager(ctx)

        assertEquals(HomeIconTheme.INDIGO, prefs1.homeIconTheme)
        assertEquals(HomeIconTheme.INDIGO, prefs1.homeIconThemeFlow.value)

        prefs1.homeIconTheme = HomeIconTheme.MONOCHROME
        assertEquals(HomeIconTheme.MONOCHROME, prefs1.homeIconTheme)
        assertEquals(HomeIconTheme.MONOCHROME, prefs1.homeIconThemeFlow.value)
        // Sibling PreferencesManager sharing the same SharedPreferences updates reactively
        assertEquals(HomeIconTheme.MONOCHROME, prefs2.homeIconThemeFlow.value)

        // Fresh PreferencesManager reloads persisted value from disk
        val reloaded = PreferencesManager(ctx)
        assertEquals(HomeIconTheme.MONOCHROME, reloaded.homeIconTheme)
        assertEquals(HomeIconTheme.MONOCHROME, reloaded.homeIconThemeFlow.value)

        // Corrupted/unknown raw string falls back cleanly to INDIGO
        ctx.standardPrefs.edit().putString(KEY_HOME_ICON_THEME, "neon_magenta").apply()
        val corruptedReload = PreferencesManager(ctx)
        assertEquals(HomeIconTheme.INDIGO, corruptedReload.homeIconTheme)
    }

    @Test
    fun customPluginTarget_persistsAcrossReloadAndReconcilesSameIdOnBothSlots() {
        val ctx = FakeAppContext(tempFolder.newFolder("plugin-target-persist"))
        val prefs = PreferencesManager(ctx)

        val ep = PluginUIEntrypointItem(
            id = "mcp:demo_tasks:open_tasks",
            kind = "mcp_app",
            pluginId = "tasks",
            pluginName = "Tasks",
            serverName = "demo_tasks",
            toolName = "open_tasks",
            resourceUri = "ui://tasks/app.html",
            title = "任务看板",
            description = "全局待办",
            hasGlobal = true,
            hasAuxPane = true,
            globalTitle = "任务看板"
        )
        val target = ep.toHomeBottomPluginTarget()
        assertNotNull(target)
        assertEquals("checklist", target!!.symbolName)

        prefs.homeBottomLeft = HomeBottomSideItem.CUSTOM_PLUGIN
        prefs.homeBottomLeftPluginTarget = target
        prefs.homeBottomRight = HomeBottomSideItem.CUSTOM_PLUGIN
        prefs.homeBottomRightPluginTarget = feishuTarget

        val reloaded = PreferencesManager(ctx)
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, reloaded.homeBottomLeft)
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, reloaded.homeBottomRight)
        assertEquals(target.id, reloaded.homeBottomLeftPluginTarget?.id)
        assertEquals(feishuTarget.id, reloaded.homeBottomRightPluginTarget?.id)

        // Rebinding right slot to the exact same ID as left clears right to NONE
        reloaded.homeBottomRightPluginTarget = target
        assertEquals(HomeBottomSideItem.NONE, reloaded.homeBottomRight)
    }

    @Test
    fun prepareCustomPluginSlotTarget_avoidsDualSlotDeadlockOnDormantTargetCollision() {
        val ctx = FakeAppContext(tempFolder.newFolder("dual-plugin-deadlock"))
        val prefs = PreferencesManager(ctx)

        val epA = PluginUIEntrypointItem(
            id = "mcp:feishu_triage:open_board",
            kind = "mcp_app",
            pluginId = "feishu-triage",
            pluginName = "Feishu Triage",
            serverName = "feishu_triage",
            toolName = "open_board",
            resourceUri = "ui://feishu/board.html",
            title = "飞书分诊台",
            hasGlobal = true,
            globalTitle = "飞书分诊台"
        )
        val epB = PluginUIEntrypointItem(
            id = "mcp:tasks_tasks:open_tasks",
            kind = "mcp_app",
            pluginId = "tasks",
            pluginName = "Tasks",
            serverName = "tasks_tasks",
            toolName = "open_tasks",
            resourceUri = "ui://tasks/app.html",
            title = "任务看板",
            hasGlobal = true,
            globalTitle = "任务看板"
        )
        val twoPlugins = listOf(epA, epB)

        // 1. Bind right = CUSTOM_PLUGIN to epA, switch right away to ARCHIVED (epA stays dormant on right)
        prefs.homeBottomRight = HomeBottomSideItem.CUSTOM_PLUGIN
        prefs.homeBottomRightPluginTarget = epA.toHomeBottomPluginTarget()
        prefs.homeBottomRight = HomeBottomSideItem.ARCHIVED

        // 2. Switch left = CUSTOM_PLUGIN -> auto-seeds epA onto left
        prefs.prepareCustomPluginSlotTarget(isRight = false, globalEntrypoints = twoPlugins)
        prefs.homeBottomLeft = HomeBottomSideItem.CUSTOM_PLUGIN
        assertEquals(epA.id, prefs.homeBottomLeftPluginTarget?.id)

        // 3. Re-select CUSTOM_PLUGIN on right -> must resolve dormant collision to epB BEFORE setting right
        prefs.prepareCustomPluginSlotTarget(isRight = true, globalEntrypoints = twoPlugins)
        prefs.homeBottomRight = HomeBottomSideItem.CUSTOM_PLUGIN
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, prefs.homeBottomLeft)
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, prefs.homeBottomRight)
        assertEquals(epA.id, prefs.homeBottomLeftPluginTarget?.id)
        assertEquals(epB.id, prefs.homeBottomRightPluginTarget?.id)

        // 4. Single-plugin host fallback: when no second global plugin exists, dormant collision clears to null (unbound)
        prefs.homeBottomRight = HomeBottomSideItem.ARCHIVED
        prefs.homeBottomRightPluginTarget = epA.toHomeBottomPluginTarget()
        prefs.prepareCustomPluginSlotTarget(isRight = true, globalEntrypoints = listOf(epA))
        prefs.homeBottomRight = HomeBottomSideItem.CUSTOM_PLUGIN
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, prefs.homeBottomRight)
        assertNull(prefs.homeBottomRightPluginTarget)

        // 5. Symmetric case: dormant leftTarget == active rightTarget must NOT wipe active right slot
        prefs.homeBottomLeft = HomeBottomSideItem.HOME_MENU
        prefs.homeBottomLeftPluginTarget = epA.toHomeBottomPluginTarget()
        prefs.homeBottomRight = HomeBottomSideItem.CUSTOM_PLUGIN
        prefs.homeBottomRightPluginTarget = epA.toHomeBottomPluginTarget()
        prefs.prepareCustomPluginSlotTarget(isRight = false, globalEntrypoints = twoPlugins)
        prefs.homeBottomLeft = HomeBottomSideItem.CUSTOM_PLUGIN
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, prefs.homeBottomLeft)
        assertEquals(HomeBottomSideItem.CUSTOM_PLUGIN, prefs.homeBottomRight)
        assertEquals(epB.id, prefs.homeBottomLeftPluginTarget?.id)
        assertEquals(epA.id, prefs.homeBottomRightPluginTarget?.id)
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
