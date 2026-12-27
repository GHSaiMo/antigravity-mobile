package com.antigravity.mobile.data.model

import androidx.compose.runtime.Immutable
import kotlinx.serialization.Serializable

@Immutable
@Serializable
data class ScheduledPromptItem(
    val id: String = "",
    val cascadeId: String = "",
    val clientMessageId: String? = null,
    val text: String = "",
    val deliverAtMs: Long = 0L,
    val createdAtMs: Long = 0L,
    val updatedAtMs: Long = 0L,
    val triggerKind: String = "custom",
    val status: String = "scheduled",
    val missedAtMs: Long = 0L,
    val errorCode: String? = null,
    val lastError: String? = null,
    val targetModel: String? = null,
    val targetModelName: String? = null,
    val media: List<String>? = null,
    val imageUrls: List<String>? = null,
    val attachmentCount: Int? = null
) {
    val isMissed: Boolean
        get() = status.equals("missed", ignoreCase = true)

    val isFailed: Boolean
        get() = status.equals("failed", ignoreCase = true)

    val isDispatching: Boolean
        get() = status.equals("dispatching", ignoreCase = true)

    val isError: Boolean
        get() = isMissed || isFailed

    val effectiveAttachmentCount: Int
        get() = (attachmentCount ?: 0).coerceAtLeast(
            maxOf(media?.size ?: 0, filteredImageUrls.size)
        )

    /**
     * Includes both standard image URLs and gateway attachment endpoints (`/api/v1/attachments/{id}`)
     * emitted by the backend from `mediaAttachmentIds`.
     */
    val filteredImageUrls: List<String>
        get() = imageUrls.orEmpty().map { it.trim() }.filter { raw ->
            raw.isNotEmpty() && (
                raw.contains("/api/v1/attachments/", ignoreCase = true) ||
                    com.antigravity.mobile.data.service.FileIconResolver.isImage(raw)
                )
        }

    companion object {
        const val STATUS_SCHEDULED = "scheduled"
        const val STATUS_DISPATCHING = "dispatching"
        const val STATUS_MISSED = "missed"
        const val STATUS_FAILED = "failed"

        const val TRIGGER_CUSTOM = "custom"
        const val TRIGGER_PRESET_15M = "preset_15m"
        const val TRIGGER_PRESET_1H = "preset_1h"
        const val TRIGGER_PRESET_3H = "preset_3h"
        const val TRIGGER_QUOTA_RESET_5H = "quota_reset_5h"
        const val TRIGGER_TOMORROW_MORNING = "tomorrow_morning"

        /**
         * Keeps missed/failed entries pinned at the top, followed by ascending delivery time
         * (mirroring Go `sortScheduledEntries`).
         */
        fun sortItems(items: List<ScheduledPromptItem>): List<ScheduledPromptItem> {
            if (items.size <= 1) return items
            return items.sortedWith(
                compareByDescending<ScheduledPromptItem> { it.isError }
                    .thenBy { it.deliverAtMs }
                    .thenBy { it.createdAtMs }
            )
        }
    }
}

@Serializable
data class ScheduledPromptsResponse(
    val items: List<ScheduledPromptItem> = emptyList(),
    val graceWindowSec: Int = 1200,
    val serverNowMs: Long = 0L
)

@Serializable
data class ScheduledPromptMutationResponse(
    val ok: Boolean = false,
    val item: ScheduledPromptItem? = null,
    val id: String? = null,
    val cascadeId: String? = null,
    val graceWindowSec: Int = 1200,
    val serverNowMs: Long = 0L,
    val code: String? = null,
    val error: String? = null
)
