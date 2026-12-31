package com.antigravity.mobile.data.service

import android.content.SharedPreferences
import com.antigravity.mobile.data.model.QuotaSummaryFamily
import com.antigravity.mobile.data.model.TierQuotaSummaryDisplayMode
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.WeakHashMap

const val KEY_COCKPIT_TIER_SUMMARY_MODE = "cockpit_tier_summary_mode"
const val KEY_COCKPIT_QUOTA_SUMMARY_FAMILY = "cockpit_quota_summary_family"

private class QuotaSummaryPrefsState(
    initialMode: TierQuotaSummaryDisplayMode,
    initialFamily: QuotaSummaryFamily
) {
    val displayModeFlow = MutableStateFlow(initialMode)
    val summaryFamilyFlow = MutableStateFlow(initialFamily)
    val listener = SharedPreferences.OnSharedPreferenceChangeListener { sp, key ->
        if (key == null || key == KEY_COCKPIT_TIER_SUMMARY_MODE) {
            displayModeFlow.value = TierQuotaSummaryDisplayMode.fromRawValue(
                sp.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null)
            )
        }
        if (key == null || key == KEY_COCKPIT_QUOTA_SUMMARY_FAMILY) {
            summaryFamilyFlow.value = QuotaSummaryFamily.fromRawValue(
                sp.getString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, null)
            )
        }
    }
}

private val quotaSummaryPrefsLock = Any()
private val quotaSummaryPrefsStates = WeakHashMap<PreferencesManager, QuotaSummaryPrefsState>()

private fun PreferencesManager.quotaSummaryState(): QuotaSummaryPrefsState {
    synchronized(quotaSummaryPrefsLock) {
        return quotaSummaryPrefsStates.getOrPut(this) {
            QuotaSummaryPrefsState(
                initialMode = TierQuotaSummaryDisplayMode.fromRawValue(
                    prefs.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null)
                ),
                initialFamily = QuotaSummaryFamily.fromRawValue(
                    prefs.getString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, null)
                )
            ).also { state ->
                prefs.registerOnSharedPreferenceChangeListener(state.listener)
            }
        }
    }
}

/**
 * Multi-account tier quota summary display mode (`off` / `compact` / `expanded`).
 * Persisted under [KEY_COCKPIT_TIER_SUMMARY_MODE] with [TierQuotaSummaryDisplayMode.COMPACT] default.
 */
var PreferencesManager.tierQuotaSummaryDisplayMode: TierQuotaSummaryDisplayMode
    get() = TierQuotaSummaryDisplayMode.fromRawValue(
        prefs.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null)
    )
    set(value) {
        prefs.edit().putString(KEY_COCKPIT_TIER_SUMMARY_MODE, value.rawValue).apply()
        quotaSummaryState().displayModeFlow.value = value
    }

val PreferencesManager.tierQuotaSummaryDisplayModeFlow: StateFlow<TierQuotaSummaryDisplayMode>
    get() = quotaSummaryState().displayModeFlow.asStateFlow()

/**
 * Active model family (`Gemini` / `Claude`) for the multi-account tier quota summary.
 * Persisted under [KEY_COCKPIT_QUOTA_SUMMARY_FAMILY] with [QuotaSummaryFamily.GEMINI] default.
 */
var PreferencesManager.quotaSummaryFamily: QuotaSummaryFamily
    get() = QuotaSummaryFamily.fromRawValue(
        prefs.getString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, null)
    )
    set(value) {
        prefs.edit().putString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, value.rawValue).apply()
        quotaSummaryState().summaryFamilyFlow.value = value
    }

val PreferencesManager.quotaSummaryFamilyFlow: StateFlow<QuotaSummaryFamily>
    get() = quotaSummaryState().summaryFamilyFlow.asStateFlow()

/** Synchronizes the reactive flows after `prefs.clear()` even when pref listeners are no-op. */
fun PreferencesManager.refreshQuotaSummaryFlows() {
    val mode = TierQuotaSummaryDisplayMode.fromRawValue(
        prefs.getString(KEY_COCKPIT_TIER_SUMMARY_MODE, null)
    )
    val family = QuotaSummaryFamily.fromRawValue(
        prefs.getString(KEY_COCKPIT_QUOTA_SUMMARY_FAMILY, null)
    )
    synchronized(quotaSummaryPrefsLock) {
        for ((mgr, state) in quotaSummaryPrefsStates) {
            if (mgr.prefs === this.prefs) {
                state.displayModeFlow.value = mode
                state.summaryFamilyFlow.value = family
            }
        }
    }
}
