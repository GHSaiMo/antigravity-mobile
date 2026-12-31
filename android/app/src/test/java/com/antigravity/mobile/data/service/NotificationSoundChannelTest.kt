package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NotificationSoundChannelTest {

    @Test
    fun normalizeSoundIdHandlesDefaultsAliasesAndExtensions() {
        // Blank/null/unknown fall back to category defaults
        assertEquals("glass", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, null))
        assertEquals("glass", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "   "))
        assertEquals("glass", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "nonexistent_tone"))
        assertEquals("alarm", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ACTION, null))
        assertEquals("suspense", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ERROR, ""))

        // Silence & system default aliases
        assertEquals("silence", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "none"))
        assertEquals("silence", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ACTION, "SILENCE"))
        assertEquals("silence", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ERROR, "silent"))
        assertEquals("default", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "DEFAULT"))

        // Legacy failure alias and file extension stripping
        assertEquals("suspense", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ERROR, "failure"))
        assertEquals("glass", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "glass.caf"))
        assertEquals("alarm", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ACTION, "ALARM.ogg"))
        assertEquals("paymentsuccess", NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "PaymentSuccess.wav"))
    }

    @Test
    fun channelIdsMatchGatewayFcmConvention() {
        assertEquals(
            "antigravity_complete_glass",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.COMPLETE, "glass")
        )
        assertEquals(
            "antigravity_action_alarm",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ACTION, "alarm")
        )
        assertEquals(
            "antigravity_error_suspense",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ERROR, "suspense")
        )
        assertEquals(
            "antigravity_complete_silence",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.COMPLETE, "none")
        )
        assertEquals(
            "antigravity_action_default",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ACTION, "default")
        )
        assertEquals(
            "antigravity_error_suspense",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ERROR, "invalid_id")
        )
    }

    @Test
    fun channelMatchersIsolateCategoriesAndPreserveLegacyChannels() {
        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_complete_glass"))
        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_action_alarm"))
        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_error_suspense"))
        assertFalse(NotificationSoundOption.isSoundChannelId(NotificationChannelManager.CHANNEL_ALERTS))
        assertFalse(NotificationSoundOption.isSoundChannelId(NotificationChannelManager.CHANNEL_LIVE_ACTIVITY))

        assertTrue(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_chime", AlertSoundCategory.COMPLETE))
        assertFalse(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_chime", AlertSoundCategory.ACTION))
        assertFalse(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_chime", AlertSoundCategory.ERROR))
    }

    @Test
    fun classifyAlertCategoryMatchesApnsAndGatewayRouting() {
        // Complete category
        assertEquals(
            AlertSoundCategory.COMPLETE,
            NotificationSoundOption.classifyAlertCategory("antigravity_complete", "active")
        )

        // Action categories
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("antigravity_action", "timeSensitive")
        )
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("antigravity_action_high", "timeSensitive")
        )
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("antigravity_action_review", "timeSensitive")
        )
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("antigravity_proceed", "active")
        )

        // Error categories
        assertEquals(
            AlertSoundCategory.ERROR,
            NotificationSoundOption.classifyAlertCategory("antigravity_error", "active")
        )
        assertEquals(
            AlertSoundCategory.ERROR,
            NotificationSoundOption.classifyAlertCategory("cockpit_alert", "active")
        )
        assertEquals(
            AlertSoundCategory.ERROR,
            NotificationSoundOption.classifyAlertCategory("task_stall_alert", "active")
        )
        assertEquals(
            AlertSoundCategory.ERROR,
            NotificationSoundOption.classifyAlertCategory("cache_miss_alert", "active")
        )

        // Quota alerts follow timeSensitive level
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("quota_alert", "timeSensitive")
        )
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory("quota_alert", "time-sensitive")
        )
        assertEquals(
            AlertSoundCategory.COMPLETE,
            NotificationSoundOption.classifyAlertCategory("quota_alert", "active")
        )

        // Raw title fallback when category is missing
        assertEquals(
            AlertSoundCategory.ERROR,
            NotificationSoundOption.classifyAlertCategory(null, "active", rawTitle = "任务执行失败")
        )
        assertEquals(
            AlertSoundCategory.ACTION,
            NotificationSoundOption.classifyAlertCategory(null, "active", rawTitle = "高危操作审批")
        )
        assertEquals(
            AlertSoundCategory.COMPLETE,
            NotificationSoundOption.classifyAlertCategory(null, "active", rawTitle = "任务已完成")
        )
    }

    @Test
    fun optionListsMatchSpecAndAvoidIosSpecificWording() {
        assertEquals(7, NotificationSoundOption.completeOptions.size)
        assertEquals("glass", NotificationSoundOption.completeOptions.first().id)

        assertEquals(6, NotificationSoundOption.actionOptions.size)
        assertEquals("alarm", NotificationSoundOption.actionOptions.first().id)

        assertEquals(7, NotificationSoundOption.errorOptions.size)
        assertEquals("suspense", NotificationSoundOption.errorOptions.first().id)

        val allOptions = NotificationSoundOption.completeOptions +
            NotificationSoundOption.actionOptions +
            NotificationSoundOption.errorOptions
        for (opt in allOptions) {
            assertFalse("Subtitle should be Android-neutral: ${opt.subtitleZh}", opt.subtitleZh.contains("iOS"))
            if (!opt.isSilent && !opt.isSystemDefault) {
                assertTrue(
                    "Bundled sound ID missing from BUNDLED_SOUND_IDS: ${opt.id}",
                    opt.id in NotificationSoundOption.BUNDLED_SOUND_IDS
                )
            }
        }
    }

    @Test
    fun systemPickedSoundNormalizesAndMapsWireIdToDefault() {
        assertEquals(
            NotificationSoundOption.SOUND_SYSTEM_PICKED,
            NotificationSoundOption.normalizeSoundId(AlertSoundCategory.COMPLETE, "system_picked")
        )
        assertEquals(
            NotificationSoundOption.SOUND_SYSTEM_PICKED,
            NotificationSoundOption.normalizeSoundId(AlertSoundCategory.ACTION, "  SYSTEM_PICKED ")
        )
        assertEquals(
            NotificationSoundOption.SOUND_DEFAULT,
            NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, NotificationSoundOption.SOUND_SYSTEM_PICKED)
        )
        assertEquals(
            "alarm",
            NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, "alarm")
        )
        assertEquals(
            NotificationSoundOption.SOUND_SILENCE,
            NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, "none")
        )
    }

    @Test
    fun systemPickedChannelIdsUseMonotonicGenerationAndMatchCategoryMatchers() {
        assertEquals(
            "antigravity_complete_sys_1",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.COMPLETE, NotificationSoundOption.SOUND_SYSTEM_PICKED, 1)
        )
        assertEquals(
            "antigravity_action_sys_3",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ACTION, NotificationSoundOption.SOUND_SYSTEM_PICKED, 3)
        )
        assertEquals(
            "antigravity_error_sys_2",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ERROR, NotificationSoundOption.SOUND_SYSTEM_PICKED, 2)
        )
        // Missing/non-positive generation safely falls back to the category's default channel ID
        assertEquals(
            "antigravity_complete_default",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.COMPLETE, NotificationSoundOption.SOUND_SYSTEM_PICKED, 0)
        )
        assertEquals(
            "antigravity_error_default",
            NotificationSoundOption.channelIdFor(AlertSoundCategory.ERROR, NotificationSoundOption.SOUND_SYSTEM_PICKED, -1)
        )

        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_complete_sys_1"))
        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_action_sys_3"))
        assertTrue(NotificationSoundOption.isSoundChannelId("antigravity_error_sys_2"))
        assertTrue(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_sys_1", AlertSoundCategory.COMPLETE))
        assertFalse(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_sys_1", AlertSoundCategory.ACTION))
        assertFalse(NotificationSoundOption.isSoundChannelForCategory("antigravity_complete_sys_1", AlertSoundCategory.ERROR))
    }

    @Test
    fun classifyPickedRingtoneUriHandlesSilenceDefaultAndConcreteSystemUri() {
        val defaultUri = "content://settings/system/notification_sound"
        assertEquals(
            NotificationSoundOption.SOUND_SILENCE,
            NotificationSoundOption.classifyPickedRingtoneUri(null, defaultUri)
        )
        assertEquals(
            NotificationSoundOption.SOUND_SILENCE,
            NotificationSoundOption.classifyPickedRingtoneUri("   ", defaultUri)
        )
        assertEquals(
            NotificationSoundOption.SOUND_DEFAULT,
            NotificationSoundOption.classifyPickedRingtoneUri(defaultUri, defaultUri)
        )
        assertEquals(
            NotificationSoundOption.SOUND_SYSTEM_PICKED,
            NotificationSoundOption.classifyPickedRingtoneUri("content://media/internal/audio/media/42", defaultUri)
        )
    }

    @Test
    fun displayNameShowsResolvedSystemTitleOrLocalizedFallback() {
        assertEquals(
            "Aurora",
            NotificationSoundOption.displayName(AlertSoundCategory.COMPLETE, NotificationSoundOption.SOUND_SYSTEM_PICKED, "Aurora")
        )
        assertEquals(
            "水滴",
            NotificationSoundOption.displayName(AlertSoundCategory.ACTION, NotificationSoundOption.SOUND_SYSTEM_PICKED, "  水滴  ")
        )
        com.antigravity.mobile.ui.util.L10n.setLanguagePreference("en")
        try {
            assertEquals(
                "System Sound",
                NotificationSoundOption.displayName(AlertSoundCategory.ERROR, NotificationSoundOption.SOUND_SYSTEM_PICKED, null)
            )
            assertEquals(
                "System Sound",
                NotificationSoundOption.displayName(AlertSoundCategory.ERROR, NotificationSoundOption.SOUND_SYSTEM_PICKED, "   ")
            )
        } finally {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("system")
        }
    }
}
