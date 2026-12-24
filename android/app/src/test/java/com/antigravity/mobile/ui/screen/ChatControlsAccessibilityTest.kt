package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class ChatControlsAccessibilityTest {

    private val allLanguagePrefs = listOf(
        "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es",
        "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
    )

    private val adSkipperKeywords = listOf(
        "跳过", "略過", "skip", "スキップ", "건너뛰", "关闭", "close", "广告"
    )

    @Test
    fun inlineMicAndVoiceLabelsFollowDictationState() {
        val original = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Voice Input", resolveInlineMicAccessibilityLabel(isDictating = false))
            assertEquals("Stop Voice Dictation", resolveInlineMicAccessibilityLabel(isDictating = true))

            assertEquals("Real-Time Voice Mode", resolveVoiceModeAccessibilityLabel(isDictating = false))
            assertEquals("Stop Voice Dictation", resolveVoiceModeAccessibilityLabel(isDictating = true))
        } finally {
            L10n.setLanguagePreference(original)
        }
    }

    @Test
    fun sendPrimaryAndAlternateLabelsMatchDeliveryStrategy() {
        val original = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals(
                "Send",
                resolveSendPrimaryAccessibilityLabel(canAlternateSend = false, alternateTargetsImmediate = false)
            )
            assertEquals(
                "Send",
                resolveSendPrimaryAccessibilityLabel(canAlternateSend = false, alternateTargetsImmediate = true)
            )
            assertEquals(
                "Add to Queue",
                resolveSendPrimaryAccessibilityLabel(canAlternateSend = true, alternateTargetsImmediate = true)
            )
            assertEquals(
                "Send Now",
                resolveSendAlternateAccessibilityLabel(alternateTargetsImmediate = true)
            )
            assertEquals(
                "Send Now",
                resolveSendPrimaryAccessibilityLabel(canAlternateSend = true, alternateTargetsImmediate = false)
            )
            assertEquals(
                "Add to Queue",
                resolveSendAlternateAccessibilityLabel(alternateTargetsImmediate = false)
            )
        } finally {
            L10n.setLanguagePreference(original)
        }
    }

    @Test
    fun newConversationAndDirectPureChatActionLabelsNeverCollideAcrossLocales() {
        val original = L10n.getLanguagePreference()
        try {
            for (pref in allLanguagePrefs) {
                L10n.setLanguagePreference(pref)
                val primary = "新建会话".loc
                val directPureChat = "新对话 · 不关联任何工作区".loc
                assertTrue("Expected non-blank primary label for $pref", primary.isNotBlank())
                assertTrue("Expected non-blank direct pure chat label for $pref", directPureChat.isNotBlank())
                assertNotEquals(
                    "Long-press direct pure chat label must differ from primary New Conversation label in $pref",
                    primary,
                    directPureChat
                )
            }
        } finally {
            L10n.setLanguagePreference(original)
        }
    }

    @Test
    fun controlAccessibilityLabelsAreLocalizedAndSafeAcrossAllLocales() {
        val keys = listOf(
            "停止",
            "停止任务",
            "停止当前任务",
            "停止语音听写",
            "开始语音听写",
            "语音输入",
            "实时语音对话",
            "Agent 权限模式",
            "导出诊断报告 (.md)",
            "新对话 · 不关联任何工作区",
            "下次会话音色",
            "立即发送",
            "加入队列",
            "发送",
            "复制"
        )
        val original = L10n.getLanguagePreference()
        try {
            for (pref in allLanguagePrefs) {
                L10n.setLanguagePreference(pref)
                for (key in keys) {
                    val localized = key.loc
                    assertTrue("Expected non-blank label for key '$key' in $pref", localized.isNotBlank())
                    val lower = localized.lowercase(Locale.US)
                    for (kw in adSkipperKeywords) {
                        assertFalse(
                            "Accessibility label '$localized' ($key, $pref) must not contain ad-skipper keyword '$kw'",
                            lower.contains(kw)
                        )
                    }
                }
            }
        } finally {
            L10n.setLanguagePreference(original)
        }
    }
}
