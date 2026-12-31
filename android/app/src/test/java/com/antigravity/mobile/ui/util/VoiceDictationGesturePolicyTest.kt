package com.antigravity.mobile.ui.util

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.service.ControlDeepLinkPolicy
import com.antigravity.mobile.data.service.ControlNewChatAction
import com.antigravity.mobile.data.service.ControlNewChatTarget
import com.antigravity.mobile.data.service.ControlRouteAction
import com.antigravity.mobile.data.service.HomeScreenQuickAction
import com.antigravity.mobile.data.service.KEY_VOICE_DICTATION_MODE
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.VoiceDictationMode
import com.antigravity.mobile.data.service.hasExplicitVoiceDictationMode
import com.antigravity.mobile.data.service.isAlwaysVisibleMicEnabled
import com.antigravity.mobile.data.service.isDictationEnabled
import com.antigravity.mobile.data.service.isWeChatHoldToTalkEnabled
import com.antigravity.mobile.data.service.voiceDictationMode
import com.antigravity.mobile.data.service.voiceDictationModeFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class VoiceDictationGesturePolicyTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun policyThresholds_matchIosConstantsExactly() {
        assertEquals(140L, VoiceDictationGesturePolicy.SHORT_TAP_GUARD_MS)
        assertEquals(260L, VoiceDictationGesturePolicy.TAP_TO_LOCK_MAX_MS)
        assertEquals(14f, VoiceDictationGesturePolicy.AXIS_COMMIT_THRESHOLD_DP, 0.001f)
        assertEquals(56f, VoiceDictationGesturePolicy.LOCK_TRIGGER_DISTANCE_DP, 0.001f)
        assertEquals(96f, VoiceDictationGesturePolicy.DELETE_TRIGGER_DISTANCE_DP, 0.001f)
        assertEquals(80f, VoiceDictationGesturePolicy.DELETE_RELEASE_HYSTERESIS_DP, 0.001f)
        assertEquals(116f, VoiceDictationGesturePolicy.MAX_VISUAL_HORIZONTAL_DRAG_DP, 0.001f)
        assertEquals(72f, VoiceDictationGesturePolicy.MAX_VISUAL_VERTICAL_DRAG_DP, 0.001f)
    }

    @Test
    fun legacyMigration_resolvesAllCasesAndDecouplesFromRealTimeVoiceMode() {
        assertEquals(
            VoiceDictationMode.OFF,
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue = null,
                legacyEnableVoiceMode = false,
                legacyEnableWeChatHoldToTalk = true
            )
        )
        assertEquals(
            VoiceDictationMode.HOLD_BAR,
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue = null,
                legacyEnableVoiceMode = true,
                legacyEnableWeChatHoldToTalk = true
            )
        )
        assertEquals(
            VoiceDictationMode.ALWAYS_MIC,
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue = null,
                legacyEnableVoiceMode = true,
                legacyEnableWeChatHoldToTalk = false
            )
        )
        assertEquals(
            VoiceDictationMode.ALWAYS_MIC,
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue = "always_mic",
                legacyEnableVoiceMode = false,
                legacyEnableWeChatHoldToTalk = true
            )
        )
        assertEquals(
            VoiceDictationMode.OFF,
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue = "off",
                legacyEnableVoiceMode = true,
                legacyEnableWeChatHoldToTalk = true
            )
        )
    }

    @Test
    fun preferencesVoiceDictation_migratesPersistsSyncsLegacyAndDecouples() {
        // 1. Fresh install stays OFF with zero UI intrusion
        val freshCtx = FakeAppContext(tempFolder.newFolder("fresh-dictation"))
        val freshPrefs = PreferencesManager(freshCtx)
        assertEquals(VoiceDictationMode.OFF, freshPrefs.voiceDictationMode)
        assertEquals(VoiceDictationMode.OFF, freshPrefs.voiceDictationModeFlow.value)
        assertFalse(freshPrefs.isDictationEnabled)
        assertFalse(freshPrefs.isWeChatHoldToTalkEnabled)
        assertFalse(freshPrefs.isAlwaysVisibleMicEnabled)
        assertFalse(freshPrefs.hasExplicitVoiceDictationMode())

        // Enabling ALWAYS_MIC syncs legacy enableWeChatHoldToTalk=false and stays decoupled from enableVoiceMode
        freshPrefs.voiceDictationMode = VoiceDictationMode.ALWAYS_MIC
        assertEquals(VoiceDictationMode.ALWAYS_MIC, freshPrefs.voiceDictationMode)
        assertEquals(VoiceDictationMode.ALWAYS_MIC, freshPrefs.voiceDictationModeFlow.value)
        assertEquals("always_mic", freshCtx.standardPrefs.getString(KEY_VOICE_DICTATION_MODE, null))
        assertFalse(freshPrefs.enableWeChatHoldToTalk)
        assertFalse(freshPrefs.enableVoiceMode)
        assertTrue(freshPrefs.isAlwaysVisibleMicEnabled)
        assertTrue(freshPrefs.isDictationEnabled)

        // Switching to HOLD_BAR syncs legacy enableWeChatHoldToTalk=true
        freshPrefs.voiceDictationMode = VoiceDictationMode.HOLD_BAR
        assertEquals(VoiceDictationMode.HOLD_BAR, freshPrefs.voiceDictationModeFlow.value)
        assertTrue(freshPrefs.enableWeChatHoldToTalk)
        assertTrue(freshPrefs.isWeChatHoldToTalkEnabled)
        assertFalse(freshPrefs.enableVoiceMode)

        // Persists across restart even while enableVoiceMode remains false
        val reloaded = PreferencesManager(freshCtx)
        assertEquals(VoiceDictationMode.HOLD_BAR, reloaded.voiceDictationMode)
        assertEquals(VoiceDictationMode.HOLD_BAR, reloaded.voiceDictationModeFlow.value)

        // 2. Legacy upgrade: enableVoiceMode=true & enableWeChatHoldToTalk=false -> migrates to ALWAYS_MIC
        val legacyCtx = FakeAppContext(tempFolder.newFolder("legacy-always-mic"))
        legacyCtx.standardPrefs.edit()
            .putBoolean("enable_voice_mode", true)
            .putBoolean("enable_wechat_hold_to_talk", false)
            .apply()
        val legacyPrefs = PreferencesManager(legacyCtx)
        assertEquals(VoiceDictationMode.ALWAYS_MIC, legacyPrefs.voiceDictationMode)
        assertEquals("always_mic", legacyCtx.standardPrefs.getString(KEY_VOICE_DICTATION_MODE, null))
        // Turning off Real-Time Voice Call afterwards must NOT disable migrated dictation
        legacyPrefs.enableVoiceMode = false
        val legacyReloaded = PreferencesManager(legacyCtx)
        assertEquals(VoiceDictationMode.ALWAYS_MIC, legacyReloaded.voiceDictationMode)
    }

    @Test
    fun verticalLockAxis_commitsAndTriggersWithoutJumpingToHorizontalDelete() {
        val small = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -4f,
            dyDp = -10f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(AlwaysMicDragAxis.NONE, small.axis)
        assertFalse(small.shouldLock)
        assertFalse(small.shouldDelete)

        val commit = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -5f,
            dyDp = -22f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(AlwaysMicDragAxis.VERTICAL_LOCK, commit.axis)
        assertFalse(commit.shouldLock)
        assertEquals(0f, commit.dragOffsetXDp, 0.001f)
        assertEquals(-22f, commit.dragOffsetYDp, 0.001f)

        val locked = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -120f,
            dyDp = -56f,
            currentAxis = AlwaysMicDragAxis.VERTICAL_LOCK,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(AlwaysMicDragAxis.VERTICAL_LOCK, locked.axis)
        assertTrue(locked.shouldLock)
        assertFalse(locked.shouldDelete)
        assertEquals(0f, locked.dragOffsetXDp, 0.001f)

        val clamped = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = 0f,
            dyDp = -140f,
            currentAxis = AlwaysMicDragAxis.VERTICAL_LOCK,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(-72f, clamped.dragOffsetYDp, 0.001f)
    }

    @Test
    fun horizontalDeleteAxis_fixed96dpThresholdAnd80dpHysteresis() {
        val commit = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -24f,
            dyDp = -6f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(AlwaysMicDragAxis.HORIZONTAL_DELETE, commit.axis)
        assertFalse(commit.shouldDelete)
        assertEquals(0f, commit.dragOffsetYDp, 0.001f)

        val justShort = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -95f,
            dyDp = -80f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertFalse(justShort.shouldDelete)
        assertFalse(justShort.shouldLock)

        val trigger = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -96f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertTrue(trigger.shouldDelete)

        val holdHysteresis = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -84f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = false
        )
        assertTrue(holdHysteresis.shouldDelete)

        val exactHysteresisEdge = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -80f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = false
        )
        assertTrue(exactHysteresisEdge.shouldDelete)

        val exitHysteresis = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -79f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = false
        )
        assertFalse(exitHysteresis.shouldDelete)

        val clamped = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -220f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = false
        )
        assertEquals(-116f, clamped.dragOffsetXDp, 0.001f)
    }

    @Test
    fun diagonalOutwardDrag_staysUncommitted() {
        val outward = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = 40f,
            dyDp = 20f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = false
        )
        assertEquals(AlwaysMicDragAxis.NONE, outward.axis)
        assertFalse(outward.shouldLock)
        assertFalse(outward.shouldDelete)
        assertEquals(0f, outward.dragOffsetXDp, 0.001f)
        assertEquals(0f, outward.dragOffsetYDp, 0.001f)
    }

    @Test
    fun rtlHorizontalMirroring_mirrorsInwardDeleteDirectionAndHysteresis() {
        val rtlOutwardLeft = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = -110f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = true
        )
        assertEquals(AlwaysMicDragAxis.NONE, rtlOutwardLeft.axis)
        assertFalse(rtlOutwardLeft.shouldDelete)

        val rtlInwardRight = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = 96f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.NONE,
            isCurrentlyDeleting = false,
            isRtl = true
        )
        assertEquals(AlwaysMicDragAxis.HORIZONTAL_DELETE, rtlInwardRight.axis)
        assertTrue(rtlInwardRight.shouldDelete)
        assertTrue(rtlInwardRight.dragOffsetXDp > 0f)
        assertEquals(96f, rtlInwardRight.dragOffsetXDp, 0.001f)

        val rtlHysteresisHold = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = 84f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = true
        )
        assertTrue(rtlHysteresisHold.shouldDelete)

        val rtlHysteresisExit = VoiceDictationGesturePolicy.evaluateDrag(
            dxDp = 79f,
            dyDp = 0f,
            currentAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
            isCurrentlyDeleting = true,
            isRtl = true
        )
        assertFalse(rtlHysteresisExit.shouldDelete)
    }

    @Test
    fun releaseResolution_coversTapToLockPromoteAutoSendKeepLockedCancelAndIgnore() {
        // 1. Quick single tap (< 140ms) starts locked recording directly
        assertEquals(
            AlwaysMicReleaseAction.START_LOCKED,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = false,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 80L,
                travelDistanceDp = 2f,
                didRecognizeSpeech = false
            )
        )

        // 2. Slightly slower tap (<= 260ms) without drag or recognized speech promotes to locked
        assertEquals(
            AlwaysMicReleaseAction.PROMOTE_TO_LOCKED,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 200L,
                travelDistanceDp = 4f,
                didRecognizeSpeech = false
            )
        )

        // 3. Inside 260ms WITH recognized speech still auto-sends
        assertEquals(
            AlwaysMicReleaseAction.AUTO_SEND,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 220L,
                travelDistanceDp = 2f,
                didRecognizeSpeech = true
            )
        )

        // 4. Normal hold (> 260ms) released in place auto-sends
        assertEquals(
            AlwaysMicReleaseAction.AUTO_SEND,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 1100L,
                travelDistanceDp = 3f,
                didRecognizeSpeech = false
            )
        )

        // 5. Already locked stays locked on finger lift
        assertEquals(
            AlwaysMicReleaseAction.KEEP_LOCKED,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = true,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.VERTICAL_LOCK,
                holdDurationMs = 350L,
                travelDistanceDp = 64f,
                didRecognizeSpeech = false
            )
        )

        // 6. Delete zone release always cancels even on short hold
        assertEquals(
            AlwaysMicReleaseAction.CANCEL,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = false,
                isDeleting = true,
                dragAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
                holdDurationMs = 200L,
                travelDistanceDp = 100f,
                didRecognizeSpeech = false
            )
        )

        // 7. Sliding off before hold triggers is ignored
        assertEquals(
            AlwaysMicReleaseAction.IGNORE,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = false,
                wasMovedBeforeTrigger = true,
                cancelledBySystem = false,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 90L,
                travelDistanceDp = 28f,
                didRecognizeSpeech = false
            )
        )

        // 8. System interruption cancels active unlocked hold and ignores uncommitted touch
        assertEquals(
            AlwaysMicReleaseAction.CANCEL,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = true,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = true,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 180L,
                travelDistanceDp = 0f,
                didRecognizeSpeech = false
            )
        )
        assertEquals(
            AlwaysMicReleaseAction.IGNORE,
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked = false,
                wasHolding = false,
                wasMovedBeforeTrigger = false,
                cancelledBySystem = true,
                isDeleting = false,
                dragAxis = AlwaysMicDragAxis.NONE,
                holdDurationMs = 50L,
                travelDistanceDp = 0f,
                didRecognizeSpeech = false
            )
        )
    }

    @Test
    fun draftPrefixMatching_preservesExistingDraftAndHighlightsOnlyAddedSpeech() {
        assertEquals(
            "请帮我检查",
            VoiceDictationGesturePolicy.matchExistingDraftPrefix(
                sessionInitialText = "请帮我检查",
                committedText = "请帮我检查。今天日志里的报错"
            )
        )
        assertEquals(
            "Draft text",
            VoiceDictationGesturePolicy.matchExistingDraftPrefix(
                sessionInitialText = "  Draft text  ",
                committedText = "Draft text. Added voice content"
            )
        )
        assertNull(
            VoiceDictationGesturePolicy.matchExistingDraftPrefix(
                sessionInitialText = "   ",
                committedText = "Fresh speech"
            )
        )
    }

    @Test
    fun controlDeepLinkPolicy_parsesDictateActionAliasesAndBuildsCanonicalUrls() {
        assertEquals(ControlNewChatAction.DICTATE, ControlNewChatAction.parse("dictate"))
        assertEquals(ControlNewChatAction.DICTATE, ControlNewChatAction.parse("DICTATION"))
        assertEquals(ControlNewChatAction.DICTATE, ControlNewChatAction.parse(" voice "))
        assertNull(ControlNewChatAction.parse(null))
        assertNull(ControlNewChatAction.parse(""))
        assertNull(ControlNewChatAction.parse("camera"))

        assertEquals(
            HomeScreenQuickAction.ChatLaunchAction.DICTATE,
            ControlNewChatAction.DICTATE.toChatLaunchAction()
        )

        assertEquals(
            ControlNewChatAction.DICTATE,
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("multigravity://new-chat?action=dictate")
        )
        assertEquals(
            ControlNewChatAction.DICTATE,
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("antigravity://new-chat?target=default&action=dictation&gw=mac-mini")
        )
        assertEquals(
            ControlNewChatAction.DICTATE,
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("agy://chat?action=voice")
        )
        assertNull(
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("multigravity://quota?action=dictate")
        )
        assertNull(
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("https://multigravity.app/new-chat?action=dictate")
        )
        assertNull(
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString("multigravity://new-chat?target=pure-chat")
        )

        val builtUrl = ControlDeepLinkPolicy.deepLinkUrlString(
            action = ControlRouteAction.NEW_CHAT,
            gatewayId = "gw-studio",
            newChatTarget = ControlNewChatTarget.DEFAULT_WORKSPACE,
            newChatAction = ControlNewChatAction.DICTATE
        )
        assertEquals(
            "multigravity://new-chat?target=default&action=dictate&gw=gw-studio",
            builtUrl
        )
        assertEquals(
            ControlNewChatAction.DICTATE,
            ControlDeepLinkPolicy.parseNewChatActionFromUrlString(builtUrl)
        )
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
