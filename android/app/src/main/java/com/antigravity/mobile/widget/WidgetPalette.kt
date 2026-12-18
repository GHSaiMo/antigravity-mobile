package com.antigravity.mobile.widget

import android.content.Context
import android.content.res.Configuration
import com.antigravity.mobile.R
import com.antigravity.mobile.data.service.PreferencesManager

/**
 * Explicit Light/Dark visual tokens for Android Home Screen AppWidgets.
 * Strictly adheres to the project's Indigo / Blue / Teal / Emerald / Amber / Red / Slate palette
 * (zero magenta / bright fuchsia hues).
 */
data class WidgetPalette(
    val isDark: Boolean,
    val cardBgRes: Int,
    val tileBgRes: Int,
    val pillNeutralBgRes: Int,
    val textPrimary: Int,
    val textSecondary: Int,
    val textMuted: Int,
    val divider: Int,
    val trackBg: Int,
    val accentIndigo: Int,
    val accentBlue: Int,
    val accentTeal: Int,
    val accentGreen: Int,
    val accentAmber: Int,
    val accentRed: Int,
    val paceTickNormal: Int,
    val paceTickOver: Int,
    val iconTint: Int
) {
    fun quotaBarColor(remainingPercent: Double): Int = when {
        remainingPercent >= 50.0 -> accentGreen
        remainingPercent >= 20.0 -> accentAmber
        else -> accentRed
    }

    fun statusColor(status: AgentWidgetConversationStatus): Int = when (status) {
        AgentWidgetConversationStatus.ACTION -> accentAmber
        AgentWidgetConversationStatus.RUNNING -> accentBlue
        AgentWidgetConversationStatus.ERROR -> accentRed
        AgentWidgetConversationStatus.UNREAD -> accentIndigo
        AgentWidgetConversationStatus.IDLE,
        AgentWidgetConversationStatus.CANCELLED -> textMuted
    }

    fun poolAccent(poolKindKey: String): Int = when (poolKindKey) {
        "claude" -> accentIndigo
        else -> accentBlue
    }

    companion object {
        val LIGHT = WidgetPalette(
            isDark = false,
            cardBgRes = R.drawable.widget_card_bg_light,
            tileBgRes = R.drawable.widget_tile_bg_light,
            pillNeutralBgRes = R.drawable.widget_pill_neutral_light,
            textPrimary = 0xFF111827.toInt(),
            textSecondary = 0xFF475569.toInt(),
            textMuted = 0xFF64748B.toInt(),
            divider = 0xFFE2E8F0.toInt(),
            trackBg = 0xFFE2E8F0.toInt(),
            accentIndigo = 0xFF5856D6.toInt(),
            accentBlue = 0xFF007AFF.toInt(),
            accentTeal = 0xFF0D9488.toInt(),
            accentGreen = 0xFF22C55E.toInt(),
            accentAmber = 0xFFD97706.toInt(),
            accentRed = 0xFFDC2626.toInt(),
            paceTickNormal = 0xFF334155.toInt(),
            paceTickOver = 0xFFDC2626.toInt(),
            iconTint = 0xFF64748B.toInt()
        )

        val DARK = WidgetPalette(
            isDark = true,
            cardBgRes = R.drawable.widget_card_bg_dark,
            tileBgRes = R.drawable.widget_tile_bg_dark,
            pillNeutralBgRes = R.drawable.widget_pill_neutral_dark,
            textPrimary = 0xFFF8FAFC.toInt(),
            textSecondary = 0xFF94A3B8.toInt(),
            textMuted = 0xFF64748B.toInt(),
            divider = 0xFF2C2C2E.toInt(),
            trackBg = 0xFF333338.toInt(),
            accentIndigo = 0xFF6366F1.toInt(),
            accentBlue = 0xFF0A84FF.toInt(),
            accentTeal = 0xFF14B8A6.toInt(),
            accentGreen = 0xFF30D158.toInt(),
            accentAmber = 0xFFFF9F0A.toInt(),
            accentRed = 0xFFFF453A.toInt(),
            paceTickNormal = 0xFFE2E8F0.toInt(),
            paceTickOver = 0xFFFF453A.toInt(),
            iconTint = 0xFF94A3B8.toInt()
        )

        fun resolve(context: Context, prefs: PreferencesManager): WidgetPalette {
            val isDark = when (prefs.themeMode) {
                "dark" -> true
                "light" -> false
                else -> {
                    val nightMask = context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK
                    nightMask == Configuration.UI_MODE_NIGHT_YES
                }
            }
            return if (isDark) DARK else LIGHT
        }
    }
}
