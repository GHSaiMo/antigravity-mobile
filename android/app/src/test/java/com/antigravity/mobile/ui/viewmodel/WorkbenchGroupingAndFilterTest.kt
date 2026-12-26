package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.GetAllCascadeTrajectoriesResponse
import com.antigravity.mobile.data.model.TrajectoryMetadata
import com.antigravity.mobile.data.model.TrajectorySummary
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PreferencesManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class WorkbenchGroupingAndFilterTest {

    private fun makeItem(
        id: String,
        workspaceName: String = "antigravity-mobile",
        projectId: String? = "proj-1",
        workspaceUri: String? = "file:///Users/dev/antigravity-mobile",
        status: ConversationStatus = ConversationStatus.IDLE,
        hasRunningTasks: Boolean = false,
        lastModifiedTime: String = "2026-12-03T10:00:00Z",
        createdTime: String = "2026-12-03T09:00:00Z",
        isPinned: Boolean = false,
        isArchived: Boolean = false,
        currentBranch: String? = null
    ): ConversationItem = ConversationItem(
        id = id,
        title = "Conv $id",
        status = status,
        workspaceName = workspaceName,
        lastModifiedTime = lastModifiedTime,
        createdTime = createdTime,
        isPinned = isPinned,
        isArchived = isArchived,
        hasRunningTasks = hasRunningTasks,
        currentBranch = currentBranch,
        projectId = projectId,
        workspaceUri = workspaceUri
    )

    @Test
    fun fiveItemFolderCapTruncatesOnlyBeyondFiveAndExpandsCleanly() {
        val fiveItems = (1..5).map { idx ->
            makeItem(id = "c-$idx", lastModifiedTime = "2026-12-03T10:0$idx:00Z")
        }
        val sectionsAtFive = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = fiveItems,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap()
        )
        assertEquals(1, sectionsAtFive.size)
        assertEquals(5, sectionsAtFive[0].visibleGroups.size)
        assertEquals(0, sectionsAtFive[0].hiddenOverflowCount)
        assertFalse(sectionsAtFive[0].isExpandedOverflow)

        val eightItems = (1..8).map { idx ->
            makeItem(id = "c-$idx", lastModifiedTime = "2026-12-03T10:0$idx:00Z")
        }
        val truncatedSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = eightItems,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap()
        )
        assertEquals(1, truncatedSections.size)
        assertEquals(WorkbenchGroupingEngine.DEFAULT_FOLDER_VISIBLE_CAP, truncatedSections[0].visibleGroups.size)
        assertEquals(5, truncatedSections[0].visibleItems.size)
        assertEquals(3, truncatedSections[0].hiddenOverflowCount)
        assertEquals(8, truncatedSections[0].totalCount)
        assertFalse(truncatedSections[0].isExpandedOverflow)

        val folderId = truncatedSections[0].folderId
        val expandedSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = eightItems,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = setOf(folderId),
            manualConversationRanks = emptyMap()
        )
        assertEquals(8, expandedSections[0].visibleGroups.size)
        assertEquals(0, expandedSections[0].hiddenOverflowCount)
        assertTrue(expandedSections[0].isExpandedOverflow)
    }

    @Test
    fun archivedOverflowKeyIsStrictlyIsolatedFromActiveOverflowKey() {
        val items = (1..7).map { idx ->
            makeItem(id = "arch-$idx", isArchived = true)
        }
        val folderId = items[0].manualFolderId
        val activeKey = WorkbenchGroupingEngine.overflowFolderKey(folderId, isArchivedScope = false)
        val archivedKey = WorkbenchGroupingEngine.overflowFolderKey(folderId, isArchivedScope = true)
        assertEquals(folderId, activeKey)
        assertEquals("archived:$folderId", archivedKey)

        // Expanding archived key must NOT expand active scope.
        val activeSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items.map { it.copy(isArchived = false) },
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = setOf(archivedKey),
            manualConversationRanks = emptyMap(),
            isArchivedScope = false
        )
        assertEquals(5, activeSections[0].visibleGroups.size)
        assertEquals(2, activeSections[0].hiddenOverflowCount)
        assertFalse(activeSections[0].isExpandedOverflow)

        // Expanding active key must NOT expand archived scope.
        val archivedSectionsWithActiveKey = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = setOf(activeKey),
            manualConversationRanks = emptyMap(),
            isArchivedScope = true
        )
        assertEquals(5, archivedSectionsWithActiveKey[0].visibleGroups.size)
        assertEquals(2, archivedSectionsWithActiveKey[0].hiddenOverflowCount)
        assertFalse(archivedSectionsWithActiveKey[0].isExpandedOverflow)

        // Expanding archived key DOES expand archived scope.
        val archivedSectionsExpanded = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = setOf(archivedKey),
            manualConversationRanks = emptyMap(),
            isArchivedScope = true
        )
        assertEquals(7, archivedSectionsExpanded[0].visibleGroups.size)
        assertEquals(0, archivedSectionsExpanded[0].hiddenOverflowCount)
        assertTrue(archivedSectionsExpanded[0].isExpandedOverflow)
    }

    @Test
    fun statusQuickFilterComputesExactCountsAndMatchesEveryCategory() {
        val running = makeItem(id = "run-1", status = ConversationStatus.RUNNING)
        val bgTask = makeItem(id = "run-2", status = ConversationStatus.IDLE, hasRunningTasks = true)
        val action = makeItem(id = "act-1", status = ConversationStatus.ACTION)
        val unread = makeItem(id = "unread-1", status = ConversationStatus.IDLE).copy(isUnread = true)
        val error = makeItem(id = "err-1", status = ConversationStatus.ERROR)
        val completed = makeItem(id = "done-1", status = ConversationStatus.IDLE)
        val convWithUnsentDraft = makeItem(id = "has-draft-1", status = ConversationStatus.IDLE)

        val all = listOf(running, bgTask, action, unread, error, completed, convWithUnsentDraft)
        val hasLocalDraft: (String) -> Boolean = { it == "has-draft-1" }

        val counts = WorkbenchGroupingEngine.computeStatusFilterCounts(all, hasLocalDraft)
        assertEquals(7, counts.all)
        assertEquals(2, counts.running)
        assertEquals(2, counts.needsAction)
        assertEquals(1, counts.error)
        assertEquals(2, counts.completed)
        assertEquals(counts.all, counts.running + counts.needsAction + counts.error + counts.completed)
        assertEquals(7, counts.countFor(StatusQuickFilter.ALL))
        assertEquals(2, counts.countFor(StatusQuickFilter.RUNNING))
        assertEquals(2, counts.countFor(StatusQuickFilter.NEEDS_ACTION))
        assertEquals(1, counts.countFor(StatusQuickFilter.ERROR))
        assertEquals(2, counts.countFor(StatusQuickFilter.COMPLETED))

        assertEquals(
            listOf("run-1", "run-2"),
            WorkbenchGroupingEngine.filterByStatus(all, StatusQuickFilter.RUNNING, hasLocalDraft).map { it.id }
        )
        assertEquals(
            listOf("act-1", "unread-1"),
            WorkbenchGroupingEngine.filterByStatus(all, StatusQuickFilter.NEEDS_ACTION, hasLocalDraft).map { it.id }
        )
        assertEquals(
            listOf("err-1"),
            WorkbenchGroupingEngine.filterByStatus(all, StatusQuickFilter.ERROR, hasLocalDraft).map { it.id }
        )
        assertEquals(
            listOf("done-1", "has-draft-1"),
            WorkbenchGroupingEngine.filterByStatus(all, StatusQuickFilter.COMPLETED, hasLocalDraft).map { it.id }
        )
    }

    @Test
    fun normalizedBranchNameFiltersHeadAndBlankValues() {
        assertEquals("main", makeItem(id = "b1", currentBranch = "main").normalizedBranchName)
        assertEquals("feat/workbench", makeItem(id = "b2", currentBranch = "  feat/workbench \n").normalizedBranchName)
        assertNull(makeItem(id = "b3", currentBranch = "HEAD").normalizedBranchName)
        assertNull(makeItem(id = "b4", currentBranch = "  HEAD  ").normalizedBranchName)
        assertNull(makeItem(id = "b5", currentBranch = "").normalizedBranchName)
        assertNull(makeItem(id = "b6", currentBranch = "   ").normalizedBranchName)
        assertNull(makeItem(id = "b7", currentBranch = null).normalizedBranchName)
    }

    @Test
    fun executorTerminationReasonErrorMapsImmediatelyToErrorStatus() {
        val terminatedWithError = TrajectorySummary(
            summary = "Failed build",
            status = "CASCADE_RUN_STATUS_IDLE",
            latestExecutorTerminationReason = "EXECUTOR_TERMINATION_REASON_ERROR"
        )
        val errItem = ConversationItem.fromSummary("err-term", terminatedWithError)
        assertEquals(ConversationStatus.ERROR, errItem.status)

        // Actively running session should still report RUNNING even if prior termination was error.
        val restartedRunning = TrajectorySummary(
            summary = "Retrying build",
            status = "CASCADE_RUN_STATUS_RUNNING",
            latestExecutorTerminationReason = "EXECUTOR_TERMINATION_REASON_ERROR"
        )
        val runItem = ConversationItem.fromSummary("run-retry", restartedRunning)
        assertEquals(ConversationStatus.RUNNING, runItem.status)

        val cleanIdle = TrajectorySummary(
            summary = "Done",
            status = "CASCADE_RUN_STATUS_IDLE",
            latestExecutorTerminationReason = "EXECUTOR_TERMINATION_REASON_COMPLETED"
        )
        val idleItem = ConversationItem.fromSummary("clean-idle", cleanIdle)
        assertEquals(ConversationStatus.IDLE, idleItem.status)
    }

    @Test
    fun faultTolerantTrajectoriesDeserializerSkipsMalformedSingleItem() {
        val rawJson = """
            {
              "trajectorySummaries": {
                "good-1": {
                  "summary": "Valid conversation 1",
                  "stepCount": 12,
                  "status": "CASCADE_RUN_STATUS_IDLE",
                  "lastModifiedTime": "2026-12-03T10:00:00Z"
                },
                "corrupted-1": {
                  "summary": "Corrupted schema",
                  "stepCount": {"unexpected": true}
                },
                "good-2": {
                  "summary": "Valid conversation 2",
                  "stepCount": 4,
                  "status": "CASCADE_RUN_STATUS_RUNNING",
                  "lastModifiedTime": "2026-12-03T11:00:00Z"
                }
              }
            }
        """.trimIndent()

        val decoded = JsonConfig.instance.decodeFromString<GetAllCascadeTrajectoriesResponse>(rawJson)
        val summaries = decoded.trajectorySummaries
        assertNotNull(summaries)
        assertEquals(2, summaries?.size)
        assertEquals("Valid conversation 1", summaries?.get("good-1")?.summary)
        assertEquals("Valid conversation 2", summaries?.get("good-2")?.summary)
        assertNull(summaries?.get("corrupted-1"))
    }

    @Test
    fun fastRfc3339ParserMatchesJavaInstantAcrossEdgeDatesAndHandlesFallback() {
        val samples = listOf(
            "1970-01-01T00:00:00Z",
            "2000-03-01T00:00:00Z",
            "2024-02-29T23:59:59.999Z",
            "2026-12-03T17:12:48Z",
            "2026-12-03T17:12:48.5Z",
            "2026-12-03T17:12:48.12Z",
            "2026-12-03T17:12:48.123456789Z",
            "2026-12-03t08:05:09.007z"
        )
        for (sample in samples) {
            val expected = Instant.parse(sample.uppercase()).toEpochMilli()
            val fast = ConversationItem.parseRfc3339MillisFast(sample)
            assertEquals("Fast RFC3339 mismatch for $sample", expected, fast)
            assertEquals("parseIsoDate mismatch for $sample", expected, ConversationItem.parseIsoDate(sample))
        }

        // Non-UTC offset returns null on fast path, but parseIsoDate still parses accurately via fallback.
        val withOffset = "2026-12-03T17:12:48+08:00"
        assertNull(ConversationItem.parseRfc3339MillisFast(withOffset))
        assertEquals(
            Instant.parse("2026-12-03T09:12:48Z").toEpochMilli(),
            ConversationItem.parseIsoDate(withOffset)
        )

        // Malformed inputs return null on fast path and 0L on parseIsoDate.
        assertNull(ConversationItem.parseRfc3339MillisFast("not-a-timestamp"))
        assertNull(ConversationItem.parseRfc3339MillisFast("2026-13-01T00:00:00Z"))
        assertNull(ConversationItem.parseRfc3339MillisFast("2026-12-03T17:12:48.Z"))
        assertEquals(0L, ConversationItem.parseIsoDate("not-a-timestamp"))
    }

    @Test
    fun manualFolderIdAndWorkspaceOrderingRespectsPinAndPureChatAtBottom() {
        val chatItem = ConversationItem.fromSummary(
            id = "chat-1",
            summary = TrajectorySummary(
                summary = "Quick question",
                lastModifiedTime = "2026-12-03T12:00:00Z",
                trajectoryMetadata = TrajectoryMetadata(projectId = "outside-of-project")
            )
        )
        assertEquals(ConversationItem.MANUAL_CHAT_FOLDER_ID, chatItem.manualFolderId)

        val projA = makeItem(
            id = "a-1",
            workspaceName = "alpha",
            projectId = "proj-a",
            lastModifiedTime = "2026-12-03T10:00:00Z"
        )
        val projB = makeItem(
            id = "b-1",
            workspaceName = "beta",
            projectId = "proj-b",
            lastModifiedTime = "2026-12-03T11:00:00Z"
        )
        assertEquals("project:proj-a", projA.manualFolderId)

        val sections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = listOf(chatItem, projA, projB),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = setOf("project:proj-a"),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap()
        )
        // Pinned folder first, then unpinned workspace, then pure chat at bottom.
        assertEquals(
            listOf("project:proj-a", "project:proj-b", ConversationItem.MANUAL_CHAT_FOLDER_ID),
            sections.map { it.folderId }
        )
        assertTrue(sections[0].isPinned)
        assertFalse(sections[1].isPinned)
        assertTrue(sections[2].isPureChat)
    }

    @Test
    fun projectGroupingExtractsTopPinnedSectionWithoutDuplicationAndHonorsPinnedOrder() {
        val chatPinnedA = ConversationItem.fromSummary(
            id = "pin-chat-a",
            summary = TrajectorySummary(
                summary = "Pinned standalone A",
                lastModifiedTime = "2026-12-03T08:00:00Z",
                trajectoryMetadata = TrajectoryMetadata(projectId = "outside-of-project")
            )
        ).copy(isPinned = true)
        val projPinnedB = makeItem(
            id = "pin-proj-b",
            workspaceName = "alpha",
            projectId = "proj-a",
            lastModifiedTime = "2026-12-03T09:00:00Z",
            isPinned = true
        )
        val projUnpinned = makeItem(
            id = "reg-proj-a",
            workspaceName = "alpha",
            projectId = "proj-a",
            lastModifiedTime = "2026-12-03T10:00:00Z",
            isPinned = false
        )
        val betaOnlyPinned = makeItem(
            id = "pin-beta-c",
            workspaceName = "beta",
            projectId = "proj-b",
            lastModifiedTime = "2026-12-03T11:00:00Z",
            isPinned = true
        )

        val sections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = listOf(chatPinnedA, projPinnedB, projUnpinned, betaOnlyPinned),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            pinnedConversationOrder = listOf("pin-proj-b", "pin-chat-a")
        )

        // Top Pinned section + alpha (only its unpinned conv); beta & standalone chat omitted since all their convs are pinned.
        assertEquals(2, sections.size)
        val pinnedSec = sections[0]
        assertEquals(WorkbenchGroupingEngine.PINNED_CONVERSATIONS_SECTION_ID, pinnedSec.folderId)
        assertTrue(pinnedSec.isPinnedSection)
        assertFalse(pinnedSec.isPinned)
        assertFalse(pinnedSec.supportsProjectActions)
        assertFalse(pinnedSec.isCollapsed)
        // Newly pinned unranked item ("pin-beta-c") stays ahead of saved order ["pin-proj-b", "pin-chat-a"].
        assertEquals(listOf("pin-beta-c", "pin-proj-b", "pin-chat-a"), pinnedSec.groups.map { it.root.id })

        val alphaSec = sections[1]
        assertEquals("project:proj-a", alphaSec.folderId)
        assertFalse(alphaSec.isPinnedSection)
        assertTrue(alphaSec.supportsProjectActions)
        assertEquals(listOf("reg-proj-a"), alphaSec.groups.map { it.root.id })

        // Local-only section ID guard prevents leaking pinned section into gateway folder sync.
        assertTrue(isLocalOnlySectionId(WorkbenchGroupingEngine.PINNED_CONVERSATIONS_SECTION_ID))
        assertFalse(isLocalOnlySectionId("project:proj-a"))

        // Archived scope never extracts a synthetic top Pinned section.
        val archivedSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = listOf(projPinnedB.copy(isArchived = true)),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            isArchivedScope = true
        )
        assertEquals(1, archivedSections.size)
        assertFalse(archivedSections[0].isPinnedSection)
        assertEquals("project:proj-a", archivedSections[0].folderId)
    }

    @Test
    fun sortProjectFoldersByRecentActivityDefaultsToTrueWhenUnset() {
        val backing = HashMap<String, Any>()
        val fakePrefs = object : android.content.SharedPreferences {
            override fun getAll(): MutableMap<String, *> = backing
            override fun getString(key: String?, defValue: String?): String? = backing[key] as? String ?: defValue
            @Suppress("UNCHECKED_CAST")
            override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
                (backing[key] as? Set<String>)?.toMutableSet() ?: defValues
            override fun getInt(key: String?, defValue: Int): Int = backing[key] as? Int ?: defValue
            override fun getLong(key: String?, defValue: Long): Long = backing[key] as? Long ?: defValue
            override fun getFloat(key: String?, defValue: Float): Float = backing[key] as? Float ?: defValue
            override fun getBoolean(key: String?, defValue: Boolean): Boolean = backing[key] as? Boolean ?: defValue
            override fun contains(key: String?): Boolean = backing.containsKey(key)
            override fun edit(): android.content.SharedPreferences.Editor = object : android.content.SharedPreferences.Editor {
                override fun putString(k: String?, v: String?) = apply { if (k != null && v != null) backing[k] = v }
                override fun putStringSet(k: String?, v: MutableSet<String>?) = apply { if (k != null && v != null) backing[k] = v.toSet() }
                override fun putInt(k: String?, v: Int) = apply { if (k != null) backing[k] = v }
                override fun putLong(k: String?, v: Long) = apply { if (k != null) backing[k] = v }
                override fun putFloat(k: String?, v: Float) = apply { if (k != null) backing[k] = v }
                override fun putBoolean(k: String?, v: Boolean) = apply { if (k != null) backing[k] = v }
                override fun remove(k: String?) = apply { if (k != null) backing.remove(k) }
                override fun clear() = apply { backing.clear() }
                override fun commit(): Boolean = true
                override fun apply() {}
            }
            override fun registerOnSharedPreferenceChangeListener(l: android.content.SharedPreferences.OnSharedPreferenceChangeListener?) {}
            override fun unregisterOnSharedPreferenceChangeListener(l: android.content.SharedPreferences.OnSharedPreferenceChangeListener?) {}
        }
        val fakeCtx = object : android.content.ContextWrapper(null) {
            override fun getApplicationContext(): android.content.Context = this
            override fun getSharedPreferences(name: String?, mode: Int): android.content.SharedPreferences = fakePrefs
            override fun getFilesDir(): java.io.File = java.io.File(System.getProperty("java.io.tmpdir"), "mgy-pref-test-files")
            override fun getCacheDir(): java.io.File = java.io.File(System.getProperty("java.io.tmpdir"), "mgy-pref-test-cache")
        }
        val prefs = PreferencesManager(fakeCtx)
        assertTrue("sortProjectFoldersByRecentActivity should default to true when unset", prefs.sortProjectFoldersByRecentActivity)
        prefs.sortProjectFoldersByRecentActivity = false
        assertFalse(prefs.sortProjectFoldersByRecentActivity)
    }
}
