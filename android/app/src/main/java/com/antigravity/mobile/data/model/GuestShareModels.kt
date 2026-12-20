package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import kotlinx.serialization.json.JsonNames
import java.time.Instant

/**
 * Live state for a single-conversation scoped public share link (Refined Variant A + B1-B5).
 * Accepts both camelCase keys (WS StreamUpdatePayload.guestShare) and snake_case keys (REST /api/v1/shares).
 */
@OptIn(ExperimentalSerializationApi::class)
@Serializable
data class GuestShareState(
    @JsonNames("share_id")
    val shareId: String = "",
    @JsonNames("cascade_id")
    val cascadeId: String = "",
    @JsonNames("from_step_index")
    val fromStepIndex: Int = 0,
    @JsonNames("from_turn_number")
    val fromTurnNumber: Int? = null,
    val title: String? = null,
    /** "collaborate" | "readonly" */
    val mode: String = "collaborate",
    /** "active" | "expired" | "revoked" */
    val status: String = "active",
    /** "strict" | "auto" | "turbo" */
    @JsonNames("permission_mode")
    val permissionMode: String = "strict",
    @JsonNames("share_url")
    val shareUrl: String? = null,
    @JsonNames("expires_at")
    val expiresAt: String? = null,
    @JsonNames("grace_expires_at")
    val graceExpiresAt: String? = null,
    @JsonNames("ttl_seconds")
    val ttlSeconds: Int? = null,
    @JsonNames("remaining_seconds")
    val remainingSeconds: Int = 0,
    @JsonNames("guest_turn_count")
    val guestTurnCount: Int = 0,
    @JsonNames("max_guest_turns")
    val maxGuestTurns: Int = 30,
    @JsonNames("active_conns")
    val activeConns: Int? = null,
    @JsonNames("relay_web_disabled")
    val relayWebDisabled: Boolean? = null,
    @Transient
    val receivedAtMs: Long = System.currentTimeMillis()
) {
    val normalizedPermission: String
        get() = when (permissionMode.trim().lowercase()) {
            "auto", "smart_auto" -> "auto"
            "turbo" -> "turbo"
            else -> "strict"
        }

    val isReadOnly: Boolean
        get() = mode.equals("readonly", ignoreCase = true)

    val isRevoked: Boolean
        get() = status.equals("revoked", ignoreCase = true)

    fun liveRemainingSeconds(nowMs: Long = System.currentTimeMillis()): Int {
        if (status.equals("expired", ignoreCase = true) || isRevoked) return 0
        val iso = expiresAt?.trim().orEmpty()
        if (iso.isNotEmpty()) {
            val parsedMs = runCatching { Instant.parse(iso).toEpochMilli() }.getOrNull()
            if (parsedMs != null) {
                return ((parsedMs - nowMs) / 1000L).toInt().coerceAtLeast(0)
            }
        }
        val elapsedSec = ((nowMs - receivedAtMs) / 1000L).toInt().coerceAtLeast(0)
        return (remainingSeconds - elapsedSec).coerceAtLeast(0)
    }

    fun isEffectivelyExpired(nowMs: Long = System.currentTimeMillis()): Boolean {
        if (isRevoked) return false
        if (status.equals("expired", ignoreCase = true)) return true
        return liveRemainingSeconds(nowMs) <= 0
    }

    val isActive: Boolean
        get() = !isRevoked && !isEffectivelyExpired()

    fun formattedCountdown(nowMs: Long = System.currentTimeMillis()): String {
        val rem = liveRemainingSeconds(nowMs)
        if (rem <= 0) return "0:00"
        val h = rem / 3600
        val m = (rem % 3600) / 60
        val s = rem % 60
        return if (h > 0) {
            String.format(java.util.Locale.US, "%d:%02d", h, m)
        } else {
            String.format(java.util.Locale.US, "%d:%02d", m, s)
        }
    }

    /** Left pill label when active collaborative mode is selected. */
    val activeCollaborateLabel: String
        get() = when (normalizedPermission) {
            "auto" -> "Auto协作".loc
            "turbo" -> "Turbo协作".loc
            else -> "审批协作".loc
        }

    /** Compact left pill label when in read-only mode so host still sees underlying Agent permission. */
    val compactPermissionLabel: String
        get() = when (normalizedPermission) {
            "auto" -> "Auto".loc
            "turbo" -> "Turbo".loc
            else -> "审批".loc
        }

    /** Compact turn divider caption rendered right above the shared starting user message. */
    val dividerLabel: String
        get() {
            val suffix = when {
                isEffectivelyExpired() -> "已到期暂停 · 等待延续".loc
                isReadOnly -> "访客仅围观".loc
                else -> "访客可见".loc
            }
            val turn = fromTurnNumber
            return if (turn != null && turn > 0) {
                "从第 %d 轮起 · %s".loc(turn, suffix)
            } else {
                "从此轮起 · %s".loc(suffix)
            }
        }
}

/** State backing the mandatory create-share confirmation dialog (TTL + context warning). */
data class GuestShareCreatePrompt(
    val cascadeId: String,
    val fromStepIndex: Int,
    val fromTurnNumber: Int,
    val messagePreview: String
)

/**
 * State backing the mandatory Share-Mode Auto/Turbo Risk Confirmation Dialog.
 * Triggered either when switching permission while a share is active (B4),
 * or when switching readonly -> collaborate while conversation permission is already Auto/Turbo (B3).
 */
data class GuestShareElevatedRiskPrompt(
    val targetPermission: String, // "auto" | "turbo"
    val isFromReadOnlyResume: Boolean,
    val requestedRawMode: String? = null, // e.g. "auto", "turbo", "inherit"
    val shareId: String? = null
) {
    val isTurbo: Boolean
        get() = targetPermission.equals("turbo", ignoreCase = true)
}
