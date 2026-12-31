package com.antigravity.mobile.data.service

import android.content.SharedPreferences
import com.antigravity.mobile.ui.util.VoiceDictationGesturePolicy
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.lang.ref.WeakReference
import java.util.WeakHashMap

/**
 * Three-way composer voice dictation mode, decoupled from Real-Time Voice Calls (`enableVoiceMode`).
 * - [OFF]: Default zero-intrusion composer (dictation can still be invoked via `action=dictate`).
 * - [HOLD_BAR]: Left mic/keyboard toggle + full-width Hold-to-Talk bar (WeChat style, slide up to cancel).
 * - [ALWAYS_MIC]: Typing-only text box + always-visible mic button (Telegram style: tap to lock,
 *   hold & release to send, slide up to lock, slide inward to delete).
 */
enum class VoiceDictationMode(val rawValue: String) {
    OFF("off"),
    HOLD_BAR("hold_bar"),
    ALWAYS_MIC("always_mic");

    companion object {
        fun fromRawValue(raw: String?): VoiceDictationMode? {
            val clean = raw?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            return entries.firstOrNull { it.rawValue == clean }
        }
    }
}

internal const val KEY_VOICE_DICTATION_MODE = "antigravity.voice_dictation_mode"

private class VoiceDictationStateHolder(manager: PreferencesManager) {
    private val managerRef = WeakReference(manager)
    val flow = MutableStateFlow(resolveAndPersistVoiceDictationMigration(manager))

    // Strong reference lives inside this holder; WeakReference avoids pinning the WeakHashMap key.
    val listener = SharedPreferences.OnSharedPreferenceChangeListener { _, key ->
        val mgr = managerRef.get() ?: return@OnSharedPreferenceChangeListener
        if (key == null || key == KEY_VOICE_DICTATION_MODE) {
            val resolved = resolveAndPersistVoiceDictationMigration(mgr)
            if (flow.value != resolved) {
                flow.value = resolved
            }
        }
    }

    init {
        manager.prefs.registerOnSharedPreferenceChangeListener(listener)
    }
}

private val voiceDictationHoldersLock = Any()
private val voiceDictationHolders = WeakHashMap<PreferencesManager, VoiceDictationStateHolder>()

private fun PreferencesManager.voiceDictationHolder(): VoiceDictationStateHolder {
    return synchronized(voiceDictationHoldersLock) {
        voiceDictationHolders.getOrPut(this) { VoiceDictationStateHolder(this) }
    }
}

private fun resolveAndPersistVoiceDictationMigration(manager: PreferencesManager): VoiceDictationMode {
    val savedRaw = manager.prefs.getString(KEY_VOICE_DICTATION_MODE, null)
    val legacyVoiceMode = manager.prefs.getBoolean(PreferencesManager.KEY_ENABLE_VOICE_MODE, false)
    val legacyHoldToTalk = if (manager.prefs.contains(PreferencesManager.KEY_ENABLE_WECHAT_HOLD_TO_TALK)) {
        manager.prefs.getBoolean(PreferencesManager.KEY_ENABLE_WECHAT_HOLD_TO_TALK, true)
    } else {
        true
    }
    val resolved = VoiceDictationGesturePolicy.resolveMigratedMode(
        savedRawValue = savedRaw,
        legacyEnableVoiceMode = legacyVoiceMode,
        legacyEnableWeChatHoldToTalk = legacyHoldToTalk
    )
    if (savedRaw == null && resolved != VoiceDictationMode.OFF) {
        manager.prefs.edit().putString(KEY_VOICE_DICTATION_MODE, resolved.rawValue).apply()
    }
    return resolved
}

/**
 * Persisted 3-way composer voice dictation mode (`antigravity.voice_dictation_mode`),
 * seamlessly migrated from legacy `enableVoiceMode` + `enableWeChatHoldToTalk` and decoupled from
 * Real-Time Voice Calls (`enableVoiceMode`).
 */
var PreferencesManager.voiceDictationMode: VoiceDictationMode
    get() {
        val holder = voiceDictationHolder()
        val resolved = resolveAndPersistVoiceDictationMigration(this)
        if (holder.flow.value != resolved) {
            holder.flow.value = resolved
        }
        return resolved
    }
    set(value) {
        val holder = voiceDictationHolder()
        prefs.edit().putString(KEY_VOICE_DICTATION_MODE, value.rawValue).apply()
        val legacyHoldBar = value == VoiceDictationMode.HOLD_BAR
        if (enableWeChatHoldToTalk != legacyHoldBar) {
            enableWeChatHoldToTalk = legacyHoldBar
        }
        holder.flow.value = value
    }

val PreferencesManager.voiceDictationModeFlow: StateFlow<VoiceDictationMode>
    get() {
        val holder = voiceDictationHolder()
        val resolved = resolveAndPersistVoiceDictationMigration(this)
        if (holder.flow.value != resolved) {
            holder.flow.value = resolved
        }
        return holder.flow.asStateFlow()
    }

fun PreferencesManager.hasExplicitVoiceDictationMode(): Boolean =
    prefs.contains(KEY_VOICE_DICTATION_MODE)

/** Synchronizes the reactive flow after `prefs.clear()` in environments with no-op pref listeners. */
fun PreferencesManager.refreshVoiceDictationModeFlow() {
    val holder = voiceDictationHolder()
    val resolved = resolveAndPersistVoiceDictationMigration(this)
    if (holder.flow.value != resolved) {
        holder.flow.value = resolved
    }
}

/** Whether the WeChat-style Hold-to-Talk bar mode is active (decoupled from `enableVoiceMode`). */
val PreferencesManager.isWeChatHoldToTalkEnabled: Boolean
    get() = voiceDictationMode == VoiceDictationMode.HOLD_BAR

/** Whether the Telegram-style always-visible microphone gesture mode is active (decoupled from `enableVoiceMode`). */
val PreferencesManager.isAlwaysVisibleMicEnabled: Boolean
    get() = voiceDictationMode == VoiceDictationMode.ALWAYS_MIC

/** Whether either composer voice dictation mode is enabled. */
val PreferencesManager.isDictationEnabled: Boolean
    get() = voiceDictationMode != VoiceDictationMode.OFF
