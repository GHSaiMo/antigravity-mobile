package com.antigravity.mobile.ui.viewmodel

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.Annotations
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.PendingInteraction
import com.antigravity.mobile.data.model.RunningTaskItem
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.data.model.SwarmBrief
import com.antigravity.mobile.data.model.TrajectorySummary
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DraftSyncManager
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.ui.components.StatusBadgeKind
import com.antigravity.mobile.ui.components.resolveStatusBadgeSpec
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class ConversationStatusSyncTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun resetGlobalState() {
        GatewayRuntimeState.sync(null, emptyList())
        ChatViewModel.activeOpenCascadeId = null
    }

    private fun createHarness(
        name: String,
        seedConversations: List<ConversationItem> = emptyList()
    ): Triple<ChatViewModel, ConversationListViewModel, () -> Unit> {
        val ctx = FakeContext(tempFolder.newFolder(name))
        if (seedConversations.isNotEmpty()) {
            ctx.standardPrefs.edit()
                .putString("cached_conversations_json", JsonConfig.instance.encodeToString(seedConversations))
                .apply()
        }
        val prefs = PreferencesManager(ctx)
        val apiClient = ApiClient(ctx, prefs, connectionManager = null)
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
        chatVm.onConversationUpdated = { listVm.upsertConversation(it) }
        return Triple(chatVm, listVm) {
            wsClient.close()
            draftSyncManager.close()
        }
    }

    @Test
    fun `mergeUpsertedConversation clears stale active flags when conversation transitions to IDLE`() {
        val oldWithSubagent = ConversationItem(
            id = "conv-1",
            title = "上下文长度超出检查",
            status = ConversationStatus.RUNNING,
            stepCount = 3497,
            hasRunningTasks = false,
            hasRunningSubagents = true,
            hasSwarm = true,
            swarmWorkingCount = 2,
            swarmTotalMembers = 4,
            actionKind = "approval"
        )
        val incomingIdle = ConversationItem(
            id = "conv-1",
            title = "上下文长度超出检查",
            status = ConversationStatus.IDLE,
            stepCount = 3497,
            hasRunningTasks = false,
            hasRunningSubagents = false,
            hasSwarm = false,
            swarmWorkingCount = 0,
            swarmTotalMembers = 0
        )

        val merged = mergeUpsertedConversation(oldWithSubagent, incomingIdle)
        assertEquals(ConversationStatus.IDLE, merged.status)
        assertFalse(merged.hasRunningTasks)
        assertFalse(merged.hasRunningSubagents)
        assertTrue("Historical swarm badge metadata should be retained", merged.hasSwarm)
        assertEquals("Stale swarmWorkingCount must be cleared on IDLE", 0, merged.swarmWorkingCount)
        assertEquals(4, merged.swarmTotalMembers)
        assertNull("Stale actionKind must be cleared on IDLE", merged.actionKind)
        assertFalse("Merged IDLE conversation must not remain isWorking", merged.isWorking)
        assertNull(
            resolveStatusBadgeSpec(
                status = merged.status,
                hasRunningTasks = merged.hasRunningTasks,
                isWorking = merged.isWorking,
                actionKind = merged.actionKind
            )
        )
    }

    @Test
    fun `mergeUpsertedConversation clears stale hasRunningTasks when conversation becomes IDLE`() {
        val oldWithTask = ConversationItem(
            id = "conv-task",
            title = "后台任务会话",
            status = ConversationStatus.RUNNING,
            hasRunningTasks = true
        )
        val incomingIdle = ConversationItem(
            id = "conv-task",
            title = "后台任务会话",
            status = ConversationStatus.IDLE,
            hasRunningTasks = false
        )

        val merged = mergeUpsertedConversation(oldWithTask, incomingIdle)
        assertEquals(ConversationStatus.IDLE, merged.status)
        assertFalse(merged.hasRunningTasks)
        assertFalse(merged.isWorking)
    }

    @Test
    fun `mergeUpsertedConversation promotes status to RUNNING when incoming active work flags are set`() {
        val old = ConversationItem(
            id = "conv-sub",
            title = "子代理会话",
            status = ConversationStatus.IDLE
        )
        val incomingSubagentActive = ConversationItem(
            id = "conv-sub",
            title = "子代理会话",
            status = ConversationStatus.IDLE,
            hasRunningSubagents = true
        )

        val merged = mergeUpsertedConversation(old, incomingSubagentActive)
        assertEquals(ConversationStatus.RUNNING, merged.status)
        assertTrue(merged.hasRunningSubagents)
        assertTrue(merged.isWorking)
        val badge = resolveStatusBadgeSpec(
            status = merged.status,
            hasRunningTasks = merged.hasRunningTasks,
            isWorking = merged.isWorking
        )
        assertEquals(StatusBadgeKind.RUNNING, badge?.kind)
    }

    @Test
    fun `mergeUpsertedConversation clears stale isSideQuestion when incoming item has explicit standalone origin`() {
        val oldStaleSide = ConversationItem(
            id = "d358a6fb-a75e-4e7c-8cb8-4cbc2f36c498",
            title = "Brainstorming Ideas",
            status = ConversationStatus.IDLE,
            isSideQuestion = true,
            branchParentId = "0209385b-dc33-4de1-b603-cb5e47a3acf1",
            branchParentTitle = "概念的起源",
            forkStepIndex = 1
        )
        val incomingStandalone = ConversationItem(
            id = "d358a6fb-a75e-4e7c-8cb8-4cbc2f36c498",
            title = "概念的起源",
            status = ConversationStatus.IDLE,
            isSideQuestion = false,
            branchParentId = "0209385b-dc33-4de1-b603-cb5e47a3acf1",
            branchParentTitle = "概念的起源",
            forkStepIndex = -1
        )

        val merged = mergeUpsertedConversation(oldStaleSide, incomingStandalone)
        assertFalse("Explicit standalone origin must clear stale isSideQuestion", merged.isSideQuestion)
        assertEquals("概念的起源", merged.title)
        assertEquals(-1, merged.forkStepIndex)
        assertEquals("0209385b-dc33-4de1-b603-cb5e47a3acf1", merged.branchParentId)
    }

    @Test
    fun `mergeUpsertedConversation preserves isSideQuestion when incoming item has unloaded branch origin`() {
        val oldActiveSide = ConversationItem(
            id = "side-active-1",
            title = "旁路提问",
            status = ConversationStatus.IDLE,
            isSideQuestion = true,
            branchParentId = "parent-1",
            branchParentTitle = "主会话",
            forkStepIndex = 4
        )
        val incomingWithoutOrigin = ConversationItem(
            id = "side-active-1",
            title = "旁路提问",
            status = ConversationStatus.RUNNING,
            isSideQuestion = false,
            branchParentId = null,
            branchParentTitle = null,
            forkStepIndex = null
        )

        val merged = mergeUpsertedConversation(oldActiveSide, incomingWithoutOrigin)
        assertTrue("Active side question should keep isSideQuestion while branchOrigin is still unloaded", merged.isSideQuestion)
        assertEquals("parent-1", merged.branchParentId)
        assertEquals(4, merged.forkStepIndex)
    }

    @Test
    fun `side questions suppress unread state and restore unread after promotion to standalone`() {
        val recentIso = java.time.Instant.now().minusSeconds(120).toString()

        val sideUnviewed = ConversationItem.fromSummary(
            id = "side-q-unread",
            summary = TrajectorySummary(
                summary = "Side Q",
                status = "CASCADE_RUN_STATUS_IDLE",
                stepCount = 4,
                lastModifiedTime = recentIso,
                isSideQuestion = true,
                isUnread = true,
                annotations = Annotations(markedAsUnread = true)
            )
        )
        assertTrue(sideUnviewed.isSideQuestion)
        assertFalse("Side questions must never show unread state", sideUnviewed.isUnread)
        assertEquals(-1, sideUnviewed.activeTier)

        val sideRunning = ConversationItem.fromSummary(
            id = "side-q-running",
            summary = TrajectorySummary(
                summary = "Side Running",
                status = "CASCADE_RUN_STATUS_RUNNING",
                stepCount = 4,
                lastModifiedTime = recentIso,
                isSideQuestion = true
            )
        )
        assertTrue(sideRunning.isWorking)
        assertFalse(sideRunning.isUnread)
        assertEquals(1, sideRunning.activeTier)

        val promotedStandalone = ConversationItem.fromSummary(
            id = "promoted-standalone",
            summary = TrajectorySummary(
                summary = "Promoted Chat",
                status = "CASCADE_RUN_STATUS_IDLE",
                stepCount = 5,
                lastModifiedTime = recentIso,
                isSideQuestion = false,
                branchParentId = "parent-1",
                forkStepIndex = -1
            )
        )
        assertFalse(promotedStandalone.isSideQuestion)
        assertTrue("Promoted standalone conversation must restore unread state", promotedStandalone.isUnread)
        assertEquals(3, promotedStandalone.activeTier)

        val mergedSideKeepUnreadOff = mergeUpsertedConversation(
            old = sideUnviewed,
            item = ConversationItem(
                id = sideUnviewed.id,
                title = "Side Q",
                status = ConversationStatus.IDLE,
                isUnread = true,
                isSideQuestion = false,
                branchParentId = null,
                forkStepIndex = null
            )
        )
        assertTrue(mergedSideKeepUnreadOff.isSideQuestion)
        assertFalse("Merged active side question must keep isUnread=false", mergedSideKeepUnreadOff.isUnread)

        val mergedPromotedUnread = mergeUpsertedConversation(
            old = sideUnviewed,
            item = ConversationItem(
                id = sideUnviewed.id,
                title = "Promoted Chat",
                status = ConversationStatus.IDLE,
                isUnread = true,
                isSideQuestion = false,
                branchParentId = "parent-1",
                forkStepIndex = -1
            )
        )
        assertFalse(mergedPromotedUnread.isSideQuestion)
        assertTrue("Promoted standalone merge must keep isUnread=true", mergedPromotedUnread.isUnread)
    }

    @Test
    fun `currentConversationItem reflects running tasks, subagents, swarm, and actionKind accurately`() {
        val (chatVm, _, cleanup) = createHarness("chat-current-item")
        try {
            // 1. Parent idle but direct running subagent present -> RUNNING + hasRunningSubagents
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-sub",
                title = "上下文长度超出检查",
                workspaceName = "antigravity-mobile",
                isRunning = false,
                subagents = listOf(SubagentItem(conversationId = "sub-1", status = "running"))
            )
            val subItem = chatVm.currentConversationItem()
            assertNotNull(subItem)
            assertEquals(ConversationStatus.RUNNING, subItem!!.status)
            assertTrue(subItem.hasRunningSubagents)
            assertFalse(subItem.hasRunningTasks)
            assertTrue(subItem.isWorking)

            // 2. Parent idle but server-reported descendant running subagent flag -> RUNNING
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-desc",
                title = "嵌套子代理",
                workspaceName = "antigravity-mobile",
                isRunning = false,
                hasRunningSubagents = true
            )
            val descItem = chatVm.currentConversationItem()
            assertEquals(ConversationStatus.RUNNING, descItem!!.status)
            assertTrue(descItem.hasRunningSubagents)
            assertTrue(descItem.isWorking)

            // 3. Parent idle but swarm has working members -> RUNNING + swarm counts
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-swarm",
                title = "蜂群协作",
                workspaceName = "antigravity-mobile",
                isRunning = false,
                swarmBrief = SwarmBrief(active = true, workingCount = 2, totalMembers = 5)
            )
            val swarmActiveItem = chatVm.currentConversationItem()
            assertEquals(ConversationStatus.RUNNING, swarmActiveItem!!.status)
            assertTrue(swarmActiveItem.hasSwarm)
            assertEquals(2, swarmActiveItem.swarmWorkingCount)
            assertEquals(5, swarmActiveItem.swarmTotalMembers)
            assertTrue(swarmActiveItem.isWorking)

            // 4. Swarm finishes (workingCount = 0) -> IDLE + swarmWorkingCount = 0
            chatVm._uiState.value = chatVm._uiState.value.copy(
                swarmBrief = SwarmBrief(active = true, workingCount = 0, totalMembers = 5)
            )
            val swarmDoneItem = chatVm.currentConversationItem()
            assertEquals(ConversationStatus.IDLE, swarmDoneItem!!.status)
            assertTrue(swarmDoneItem.hasSwarm)
            assertEquals(0, swarmDoneItem.swarmWorkingCount)
            assertFalse(swarmDoneItem.isWorking)

            // 5. Daemon-only running task does NOT mark conversation as working; blocking task DOES
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-daemon",
                title = "常驻服务",
                workspaceName = "antigravity-mobile",
                isRunning = false,
                runningTasks = listOf(RunningTaskItem(id = "t-daemon", isDaemon = true))
            )
            val daemonOnlyItem = chatVm.currentConversationItem()
            assertEquals(ConversationStatus.IDLE, daemonOnlyItem!!.status)
            assertFalse(daemonOnlyItem.hasRunningTasks)
            assertFalse(daemonOnlyItem.isWorking)

            chatVm._uiState.value = chatVm._uiState.value.copy(
                runningTasks = listOf(
                    RunningTaskItem(id = "t-daemon", isDaemon = true),
                    RunningTaskItem(id = "t-block", isDaemon = false)
                )
            )
            val blockingTaskItem = chatVm.currentConversationItem()
            assertEquals(ConversationStatus.RUNNING, blockingTaskItem!!.status)
            assertTrue(blockingTaskItem.hasRunningTasks)
            assertTrue(blockingTaskItem.isWorking)

            // 6. Pending interactions & proceed populate actionKind
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-act",
                title = "待确认",
                workspaceName = "antigravity-mobile",
                pendingInteraction = PendingInteraction(type = "ask_question")
            )
            assertEquals(ConversationStatus.ACTION, chatVm.currentConversationItem()!!.status)
            assertEquals("question", chatVm.currentConversationItem()!!.actionKind)

            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-act",
                title = "待确认",
                workspaceName = "antigravity-mobile",
                pendingInteraction = PendingInteraction(type = "run_command")
            )
            assertEquals("approval", chatVm.currentConversationItem()!!.actionKind)

            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-act",
                title = "待确认",
                workspaceName = "antigravity-mobile",
                canProceed = true
            )
            assertEquals("proceed", chatVm.currentConversationItem()!!.actionKind)
        } finally {
            cleanup()
        }
    }

    @Test
    fun `end to end chat to list sync never produces status IDLE with stale isWorking true`() {
        val seed = listOf(
            ConversationItem(
                id = "cid-moss",
                title = "上下文长度超出检查",
                status = ConversationStatus.RUNNING,
                stepCount = 3497,
                workspaceName = "antigravity-mobile",
                hasRunningTasks = false,
                hasRunningSubagents = true,
                hasSwarm = true,
                swarmWorkingCount = 1,
                swarmTotalMembers = 3,
                lastModifiedTime = "2026-12-12T10:00:00Z"
            )
        )
        val (chatVm, listVm, cleanup) = createHarness("e2e-sync", seedConversations = seed)
        try {
            // Simulate ChatViewModel loading the session after subagent & swarm have completed.
            chatVm._uiState.value = ChatUiState(
                cascadeId = "cid-moss",
                title = "上下文长度超出检查",
                workspaceName = "antigravity-mobile",
                isRunning = false,
                isAwaitingResponse = false,
                runningTasks = emptyList(),
                subagents = listOf(SubagentItem(conversationId = "sub-done", status = "done")),
                hasRunningSubagents = false,
                swarmBrief = SwarmBrief(active = true, workingCount = 0, totalMembers = 3)
            )
            chatVm.notifyConversationUpdated()

            val synced = listVm.allConversations().first { it.id == "cid-moss" }
            assertEquals(ConversationStatus.IDLE, synced.status)
            assertFalse(synced.hasRunningTasks)
            assertFalse(synced.hasRunningSubagents)
            assertEquals(0, synced.swarmWorkingCount)
            assertFalse(synced.isWorking)
            assertNull(
                resolveStatusBadgeSpec(
                    status = synced.status,
                    hasRunningTasks = synced.hasRunningTasks,
                    isWorking = synced.isWorking,
                    actionKind = synced.actionKind
                )
            )
        } finally {
            cleanup()
        }
    }

    @Test
    fun `deleting archived conversation prunes paginated archived list and count`() {
        val archived1 = ConversationItem(
            id = "arch-1",
            title = "归档一",
            status = ConversationStatus.IDLE,
            workspaceName = "Chat",
            isArchived = true
        )
        val archived2 = ConversationItem(
            id = "arch-2",
            title = "归档二",
            status = ConversationStatus.IDLE,
            workspaceName = "Chat",
            isArchived = true
        )
        val (_, listVm, cleanup) = createHarness("archived-delete-paginated")
        try {
            listVm.archivedPageItems = listOf(archived1, archived2)
            listVm.serverArchivedCount = 2
            listVm._archivedConversations.value = listVm.archivedPageItems
            listVm._archivedCount.value = 2

            listVm.deleteConversation("arch-1")
            assertEquals(listOf("arch-2"), listVm.archivedConversations.value.map { it.id })
            assertEquals(1, listVm.archivedCount.value)
            assertEquals(1, listVm.serverArchivedCount)

            // Deleting the last archived conversation must clear the exposed list to empty
            listVm.removeConversationLocally("arch-2")
            assertTrue(listVm.archivedConversations.value.isEmpty())
            assertEquals(0, listVm.archivedCount.value)
            assertEquals(0, listVm.serverArchivedCount)
        } finally {
            cleanup()
        }
    }

    private class FakeContext(private val rootDir: File) : ContextWrapper(null) {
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
