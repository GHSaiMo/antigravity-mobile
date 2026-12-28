package com.antigravity.mobile

import android.view.KeyEvent
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.InteractionSubmitRequest
import com.antigravity.mobile.data.model.StreamUpdatePayload
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.data.service.AppKeyboardShortcut
import com.antigravity.mobile.data.service.ControlDeepLinkPolicy
import com.antigravity.mobile.data.service.ControlNewChatTarget
import com.antigravity.mobile.data.service.ControlSessionCandidate
import com.antigravity.mobile.data.service.ConversationGroupBy
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.KeyboardShortcutPolicy
import com.antigravity.mobile.data.service.LiveActivityStatusHelper
import com.antigravity.mobile.data.service.ParsedControlRoute
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.PushPermissionSyncPolicy
import com.antigravity.mobile.data.service.QuickNewChatTargetMode
import com.antigravity.mobile.data.service.ShareZipArchiveValidator
import com.antigravity.mobile.ui.util.ForegroundCompletionHaptic
import com.antigravity.mobile.ui.util.ForegroundHapticKind
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.WorkbenchGroupingEngine
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.io.FileOutputStream
import java.nio.charset.StandardCharsets
import java.util.Locale
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class AndroidIosParityTest {

    // region Item 1: Quick New Chat Target Mode
    @Test
    fun quickNewChatTargetModeParsesAllKeysSafely() {
        assertEquals(QuickNewChatTargetMode.WORKSPACE, QuickNewChatTargetMode.fromKey("workspace"))
        assertEquals(QuickNewChatTargetMode.LAST_USED, QuickNewChatTargetMode.fromKey("last_used"))
        assertEquals(QuickNewChatTargetMode.PURE_CHAT, QuickNewChatTargetMode.fromKey("pure_chat"))
        assertEquals(QuickNewChatTargetMode.PICKER, QuickNewChatTargetMode.fromKey("picker"))
        assertEquals(QuickNewChatTargetMode.LAST_USED, QuickNewChatTargetMode.fromKey(null))
        assertEquals(QuickNewChatTargetMode.LAST_USED, QuickNewChatTargetMode.fromKey("unknown"))
    }
    // endregion

    // region Item 3: Subagent Waiting Bubbling & Protocol Parity
    @Test
    fun interactionSubmitRequestWireJsonIncludesOrOmitsSourceCascadeId() {
        val withoutSource = InteractionSubmitRequest(
            cascadeId = "parent-1",
            type = "run_command",
            allow = true
        ).toWireJson()
        assertFalse(withoutSource.contains("sourceCascadeId"))
        assertFalse(withoutSource.contains("expectedStepIndex"))

        val withBlankSource = InteractionSubmitRequest(
            cascadeId = "parent-1",
            sourceCascadeId = "   ",
            type = "run_command",
            allow = true
        ).toWireJson()
        assertFalse(withBlankSource.contains("sourceCascadeId"))

        val withSource = InteractionSubmitRequest(
            cascadeId = "parent-1",
            expectedStepIndex = 7,
            sourceCascadeId = "subagent-9",
            type = "send_command_input",
            allow = true
        ).toWireJson()
        assertTrue(withSource.contains("\"sourceCascadeId\":\"subagent-9\""))
        assertTrue(withSource.contains("\"expectedStepIndex\":7"))
    }

    @Test
    fun subagentWaitingAndBusyStatusAreRecognized() {
        val waitingSub = SubagentItem(
            conversationId = "sub-1",
            typeName = "browser",
            status = "CASCADE_RUN_STATUS_WAITING_FOR_USER",
            waiting = true
        )
        assertTrue(waitingSub.isWaiting)
        assertTrue(LiveActivityStatusHelper.isStatusRunning("CASCADE_RUN_STATUS_BUSY"))
        assertTrue(LiveActivityStatusHelper.isStatusRunning("BUSY"))
    }
    // endregion

    // region Item 4: Monotonic attentionRev Decoding
    @Test
    fun streamPayloadDecodesAttentionRev() {
        val raw = """
            {
              "cascadeId": "c-1",
              "status": "CASCADE_RUN_STATUS_IDLE",
              "attentionRev": 42,
              "proceedDismissed": true
            }
        """.trimIndent()
        val parsed = JsonConfig.instance.decodeFromString(StreamUpdatePayload.serializer(), raw)
        assertEquals(42L, parsed.attentionRev)
        assertTrue(parsed.proceedDismissed)
    }
    // endregion

    // region Item 5: 5-Mode Home Grouping & Project Recent Activity Unlock
    @Test
    fun fiveModeGroupingBuildsCorrectBucketsAndProjectActionFlags() {
        val items = listOf(
            ConversationItem(
                id = "c1",
                title = "Fix build",
                status = ConversationStatus.ACTION,
                workspaceName = "alpha",
                workspaceUri = "file:///dev/alpha",
                repoName = "org/alpha",
                environmentKind = "local",
                environmentName = "Mac Studio",
                lastModifiedTime = "2026-12-24T12:00:00Z",
                createdTime = "2026-12-24T08:00:00Z"
            ),
            ConversationItem(
                id = "c2",
                title = "Cloud job",
                status = ConversationStatus.RUNNING,
                workspaceName = "beta",
                workspaceUri = "file:///dev/beta",
                repoName = "org/alpha",
                environmentKind = "cloud",
                environmentName = "Cloud Runner",
                lastModifiedTime = "2026-12-24T13:00:00Z",
                createdTime = "2026-12-24T09:00:00Z"
            ),
            ConversationItem(
                id = "c3",
                title = "Chat only",
                status = ConversationStatus.IDLE,
                workspaceName = "Chat",
                lastModifiedTime = "2026-12-24T11:00:00Z",
                createdTime = "2026-12-24T07:00:00Z"
            )
        )

        // REPO mode merges c1 & c2 under org/alpha and puts c3 under repo:none
        val repoSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.REPO
        )
        assertEquals(2, repoSections.size)
        assertEquals("org/alpha", repoSections[0].displayName)
        assertEquals(2, repoSections[0].totalCount)
        assertFalse(repoSections[0].supportsProjectActions)

        // ENVIRONMENT mode splits local vs cloud
        val envSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.ENVIRONMENT
        )
        assertEquals(2, envSections.size)
        assertTrue(envSections.all { !it.supportsProjectActions })

        // STATUS mode ranks Action -> Running -> Done
        val statusSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.STATUS
        )
        assertEquals(listOf("status:action", "status:running", "status:completed"), statusSections.map { it.folderId })

        // NONE returns empty sections
        val noneSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items,
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = emptyList(),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.NONE
        )
        assertTrue(noneSections.isEmpty())

        // PROJECT mode with sortProjectFoldersByRecentActivity = true unlocks customFolderOrder
        val lockedSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items.take(2),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = listOf(items[0].manualFolderId, items[1].manualFolderId),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.PROJECT,
            sortProjectFoldersByRecentActivity = false
        )
        assertEquals("alpha", lockedSections[0].displayName)
        assertTrue(lockedSections[0].supportsProjectActions)

        val unlockedSections = WorkbenchGroupingEngine.buildWorkspaceSections(
            items = items.take(2),
            sortOrder = PreferencesManager.SORT_ORDER_RECENT,
            pinnedFolderIds = emptySet(),
            customFolderOrder = listOf(items[0].manualFolderId, items[1].manualFolderId),
            collapsedFolderIds = emptySet(),
            expandedOverflowFolderKeys = emptySet(),
            manualConversationRanks = emptyMap(),
            groupBy = ConversationGroupBy.PROJECT,
            sortProjectFoldersByRecentActivity = true
        )
        assertEquals("beta", unlockedSections[0].displayName)
    }
    // endregion

    // region Item 6: Semantic Control Deep Links
    @Test
    fun controlDeepLinkPolicyParsesAndSelectsCandidatesAccurately() {
        val pendingRoute = ControlDeepLinkPolicy.parseControlRoute("multigravity", "pending-approval", "gw-1")
        assertEquals(ParsedControlRoute.PendingApproval("gw-1"), pendingRoute)

        val activeRoute = ControlDeepLinkPolicy.parseControlRoute("antigravity", "active-session", "  ")
        assertEquals(ParsedControlRoute.ActiveSession(null), activeRoute)

        assertNull(ControlDeepLinkPolicy.parseControlRoute("https", "pending-approval", null))
        assertEquals(ControlNewChatTarget.DEFAULT_WORKSPACE, ControlNewChatTarget.parse("default"))
        assertEquals(ControlNewChatTarget.PURE_CHAT, ControlNewChatTarget.parse("pure-chat"))
        assertEquals(ControlNewChatTarget.PICKER, ControlNewChatTarget.parse("picker"))

        val candidates = listOf(
            ControlSessionCandidate(id = "archived-action", needsAction = true, isWorking = false, isArchived = true, lastModifiedEpochMs = 9000L),
            ControlSessionCandidate(id = "subagent-action", needsAction = true, isWorking = false, isSubagent = true, lastModifiedEpochMs = 8000L),
            ControlSessionCandidate(id = "old-action", needsAction = true, isWorking = false, lastModifiedEpochMs = 2000L),
            ControlSessionCandidate(id = "new-action", needsAction = true, isWorking = false, lastModifiedEpochMs = 5000L),
            ControlSessionCandidate(id = "working-1", needsAction = false, isWorking = true, lastModifiedEpochMs = 4000L)
        )
        assertEquals("new-action", ControlDeepLinkPolicy.selectNextPendingApprovalId(candidates))
        assertEquals("working-1", ControlDeepLinkPolicy.selectActiveSessionId(candidates))
        assertTrue(ControlDeepLinkPolicy.hasLiveActiveSession(candidates))
    }
    // endregion

    // region Item 9: Foreground Completion Haptic Deduplication
    @Test
    fun foregroundCompletionHapticDeduplicatesWithin12SecondWindow() {
        ForegroundCompletionHaptic.resetForTesting()
        assertTrue(ForegroundCompletionHaptic.shouldFire("c1", 5, ForegroundHapticKind.COMPLETED, nowMs = 1_000L))
        // Duplicate within 12s window is suppressed
        assertFalse(ForegroundCompletionHaptic.shouldFire("c1", 5, ForegroundHapticKind.COMPLETED, nowMs = 8_000L))
        // Different kind fires immediately
        assertTrue(ForegroundCompletionHaptic.shouldFire("c1", 5, ForegroundHapticKind.ACTION_REQUIRED, nowMs = 9_000L))
        // After 12s window expires, same kind fires again
        assertTrue(ForegroundCompletionHaptic.shouldFire("c1", 5, ForegroundHapticKind.ACTION_REQUIRED, nowMs = 22_000L))
        // Blank cascadeId never fires
        assertFalse(ForegroundCompletionHaptic.shouldFire("  ", 1, ForegroundHapticKind.ERROR, nowMs = 30_000L))
    }
    // endregion

    // region Item 10: System Notification & Live Update Permission Sync Policy
    @Test
    fun pushPermissionSyncPolicyHandlesColdStartAndSystemChanges() {
        // Cold-start null state preserves user preference
        assertTrue(PushPermissionSyncPolicy.effectiveNotificationsEnabled(true, null))
        assertFalse(PushPermissionSyncPolicy.effectiveNotificationsEnabled(true, false))
        assertFalse(PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(true, false))

        assertTrue(
            PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                previousSystemEnabled = true,
                currentSystemEnabled = false,
                userNotificationPreference = true,
                userLiveActivityPreference = true
            )
        )
        assertFalse(
            PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                previousSystemEnabled = true,
                currentSystemEnabled = false,
                userNotificationPreference = false,
                userLiveActivityPreference = false
            )
        )

        assertEquals(
            PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NOTIFICATIONS_DISABLED,
            PushPermissionSyncPolicy.resolveLiveActivitySystemSettingsPrompt(
                isDemoMode = false,
                sdkInt = 35,
                systemNotificationsEnabled = false,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
        assertEquals(
            PushPermissionSyncPolicy.LiveActivitySettingsPrompt.PROMOTION_DISABLED,
            PushPermissionSyncPolicy.resolveLiveActivitySystemSettingsPrompt(
                isDemoMode = false,
                sdkInt = 36,
                systemNotificationsEnabled = true,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
        assertEquals(
            PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NONE,
            PushPermissionSyncPolicy.resolveLiveActivitySystemSettingsPrompt(
                isDemoMode = true,
                sdkInt = 36,
                systemNotificationsEnabled = false,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
    }
    // endregion

    // region Item 11: Hardware Keyboard Shortcut Policy
    @Test
    fun keyboardShortcutPolicyResolvesAndGuardsCorrectly() {
        assertEquals(
            AppKeyboardShortcut.NEW_CONVERSATION,
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_N,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = false,
                isDesktopWorkbenchActive = false
            )
        )
        assertEquals(
            AppKeyboardShortcut.OPEN_SETTINGS,
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_COMMA,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = true,
                isDesktopWorkbenchActive = false
            )
        )
        // Ctrl+B only active in split layout
        assertNull(
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_B,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = false,
                isDesktopWorkbenchActive = false
            )
        )
        assertEquals(
            AppKeyboardShortcut.TOGGLE_SIDEBAR,
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_B,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = true,
                isDesktopWorkbenchActive = false
            )
        )
        // Never hijack inside Desktop Workbench WebView
        assertNull(
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_F,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = true,
                isDesktopWorkbenchActive = true
            )
        )
        // Never leak global shortcuts behind in-window modal / overlay (parity with iOS isShortcutBlockedByModal)
        assertNull(
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_N,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = true,
                isDesktopWorkbenchActive = false,
                isBlockedByOverlay = true
            )
        )
        assertNull(
            KeyboardShortcutPolicy.resolve(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_F,
                repeatCount = 0,
                isCtrlOrMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isPaired = true,
                isSplitLayoutActive = false,
                isDesktopWorkbenchActive = false,
                isBlockedByOverlay = true
            )
        )
    }
    // endregion

    // region Item 13: WeChat ZIP Share Archive Validation
    @Test
    fun shareZipArchiveValidatorRejectsZipSlipAndDetectsWeChatContent() {
        assertFalse(ShareZipArchiveValidator.isSafeEntryPath("../evil.txt"))
        assertFalse(ShareZipArchiveValidator.isSafeEntryPath("foo/../../bar.txt"))
        assertFalse(ShareZipArchiveValidator.isSafeEntryPath("/etc/passwd"))
        assertFalse(ShareZipArchiveValidator.isSafeEntryPath("C:\\Windows\\win.ini"))
        assertFalse(ShareZipArchiveValidator.isSafeEntryPath("bad\u0000name.txt"))
        assertTrue(ShareZipArchiveValidator.isSafeEntryPath("messages/chat.txt"))

        val tempDir = createTempDir("share_zip_test")
        try {
            // 1. Valid WeChat chat archive even with generic renamed filename `export.zip`
            val wechatZip = File(tempDir, "export.zip")
            ZipOutputStream(FileOutputStream(wechatZip)).use { zos ->
                zos.putNextEntry(ZipEntry("chat.txt"))
                zos.write(
                    "群聊的聊天记录\n————\nAlice 2026-12-24 10:01:00\nHello\nBob 2026-12-24 10:02:10\nWorld\n"
                        .toByteArray(StandardCharsets.UTF_8)
                )
                zos.closeEntry()
                zos.putNextEntry(ZipEntry("images/pic.jpg"))
                zos.write(byteArrayOf(1, 2, 3, 4))
                zos.closeEntry()
            }
            val validResult = ShareZipArchiveValidator.inspect(wechatZip, "export.zip")
            assertTrue("Expected valid WeChat archive, got $validResult", validResult is ShareZipArchiveValidator.InspectionResult.Valid)
            val valid = validResult as ShareZipArchiveValidator.InspectionResult.Valid
            assertTrue(valid.isWeChatChatArchive)
            assertEquals(2, valid.entryCount)
            assertEquals(1, valid.textEntryCount)
            assertEquals(1, valid.mediaEntryCount)

            // 2. Zip-slip traversal entry must be rejected
            val slipZip = File(tempDir, "slip.zip")
            ZipOutputStream(FileOutputStream(slipZip)).use { zos ->
                zos.putNextEntry(ZipEntry("../escape.txt"))
                zos.write("boom".toByteArray(StandardCharsets.UTF_8))
                zos.closeEntry()
            }
            val slipResult = ShareZipArchiveValidator.inspect(slipZip, "slip.zip")
            assertTrue("Expected zip-slip rejection", slipResult is ShareZipArchiveValidator.InspectionResult.Rejected)

            // 3. Corrupt non-zip bytes must be rejected
            val corruptZip = File(tempDir, "corrupt.zip")
            corruptZip.writeBytes("not a zip archive at all".toByteArray(StandardCharsets.UTF_8))
            val corruptResult = ShareZipArchiveValidator.inspect(corruptZip, "corrupt.zip")
            assertTrue("Expected corrupt zip rejection", corruptResult is ShareZipArchiveValidator.InspectionResult.Rejected)
        } finally {
            tempDir.deleteRecursively()
        }
    }
    // endregion

    // region 20-Locale Parity Keys Verification
    @Test
    fun all20LocalesHaveParityKeysWithoutLeaks() {
        val prevLocale = Locale.getDefault()
        val parityKeys = listOf(
            "悬浮快捷新建按钮",
            "快捷新建按钮",
            "默认新建目标",
            "在此工作区新开会话",
            "轻点提示词直接发送",
            "分组依据",
            "项目按最近活动排序",
            "当前暂无待审批操作",
            "当前暂无活跃会话",
            "系统通知未开启，实时活动无法显示，点击前往系统设置开启",
            "快捷新建",
            "当前会话"
        )
        val cjkRegex = Regex("[\\u4E00-\\u9FFF]")
        val allPrefs = listOf(
            "zh", "zh-Hant", "en", "ja", "ko", "tr", "vi", "pt-BR", "ru", "es",
            "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
        )
        try {
            for (pref in allPrefs) {
                L10n.setLanguagePreference(pref)
                for (key in parityKeys) {
                    val v = key.loc
                    assertTrue("Blank key '$key' in $pref", v.isNotBlank())
                    assertFalse("No iOS mention in $pref/$key -> $v", v.contains("iOS") || v.contains("iPhone"))
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in $pref/$key -> $v", cjkRegex.containsMatchIn(v))
                    }
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }
    // endregion
}
