package com.antigravity.mobile.data.service

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.WeakHashMap

/**
 * Persisted selection mode for `TextSelectionSheet`, aligned 1:1 with iOS
 * `TextSelectionSheet.SelectionMode` and `@AppStorage("antigravity.text_selection_sheet_mode")`.
 */
enum class TextSelectionSheetMode(val storageKey: String) {
    /** Big Bang ("分词") tokenized word & code-line selection (default). */
    TOKENS("tokens"),
    /** Native character-level free selection ("自由"). */
    FREE("free");

    companion object {
        const val STORAGE_KEY: String = "antigravity.text_selection_sheet_mode"

        fun fromStorageValue(raw: String?): TextSelectionSheetMode = when (raw) {
            FREE.storageKey -> FREE
            TOKENS.storageKey -> TOKENS
            else -> TOKENS
        }
    }
}

private val textSelectionModeFlowsLock = Any()
private val textSelectionModeFlows =
    WeakHashMap<PreferencesManager, MutableStateFlow<TextSelectionSheetMode>>()

private fun PreferencesManager.textSelectionModeMutableFlow(): MutableStateFlow<TextSelectionSheetMode> {
    return synchronized(textSelectionModeFlowsLock) {
        textSelectionModeFlows.getOrPut(this) {
            MutableStateFlow(
                TextSelectionSheetMode.fromStorageValue(
                    prefs.getString(TextSelectionSheetMode.STORAGE_KEY, null)
                )
            )
        }
    }
}

/**
 * Last chosen selection mode in `TextSelectionSheet` (`"tokens"` / `"free"`, default `"tokens"`).
 */
var PreferencesManager.textSelectionSheetMode: TextSelectionSheetMode
    get() = TextSelectionSheetMode.fromStorageValue(
        prefs.getString(TextSelectionSheetMode.STORAGE_KEY, null)
    )
    set(value) {
        prefs.edit().putString(TextSelectionSheetMode.STORAGE_KEY, value.storageKey).apply()
        synchronized(textSelectionModeFlowsLock) {
            textSelectionModeFlows[this]?.value = value
        }
    }

val PreferencesManager.textSelectionSheetModeFlow: StateFlow<TextSelectionSheetMode>
    get() = textSelectionModeMutableFlow().asStateFlow()

/** Synchronizes the reactive flow after `prefs.clear()`. */
fun PreferencesManager.refreshTextSelectionModeFlow() {
    val resolved = TextSelectionSheetMode.fromStorageValue(
        prefs.getString(TextSelectionSheetMode.STORAGE_KEY, null)
    )
    synchronized(textSelectionModeFlowsLock) {
        for ((mgr, flow) in textSelectionModeFlows) {
            if (mgr.prefs === this.prefs) {
                flow.value = resolved
            }
        }
    }
}
