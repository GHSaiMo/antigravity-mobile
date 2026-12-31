package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.ConversationItem
import java.time.Instant
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale

data class BatchReadChunk(
    val cascadeIds: List<String>,
    val viewDateIso: String,
)

/**
 * Pure, UI-independent rules for batch "Mark All Read" on the pending (`NEEDS_ACTION`) filter.
 * Ported 1:1 from iOS `ConversationBatchReadPolicy.swift`.
 */
object ConversationBatchReadPolicy {
    const val CONFIRMATION_THRESHOLD: Int = 5
    const val MAX_CHUNK_SIZE: Int = 100
    const val FUTURE_SKEW_ISOLATION_MS: Long = 60_000L

    private val ISO_UTC_MILLIS_FORMATTER: DateTimeFormatter =
        DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US)
            .withZone(ZoneOffset.UTC)

    /**
     * True when an item in the pending ("待处理") bucket is a plain idle unread session
     * that can be cleared via mark-as-read without touching approvals, errors, drafts, or active runs.
     */
    fun isMarkableUnread(
        isDraft: Boolean,
        isSideQuestion: Boolean,
        isSubagent: Boolean,
        isArchived: Boolean,
        isWorking: Boolean,
        needsAction: Boolean,
        isError: Boolean,
        isUnread: Boolean,
    ): Boolean {
        return !isDraft &&
            !isSideQuestion &&
            !isSubagent &&
            !isArchived &&
            !isWorking &&
            !needsAction &&
            !isError &&
            isUnread
    }

    /**
     * Evaluates whether a [ConversationItem] is eligible for batch "Mark All Read".
     */
    fun isMarkableUnread(conv: ConversationItem): Boolean = isMarkableUnread(
        isDraft = conv.isDraft,
        isSideQuestion = conv.isSideQuestion,
        isSubagent = conv.isSubagent,
        isArchived = conv.isArchived,
        isWorking = conv.isWorking,
        needsAction = conv.status.needsAction,
        isError = conv.status.isError,
        isUnread = conv.isUnread,
    )

    fun requiresConfirmation(count: Int): Boolean = count >= CONFIRMATION_THRESHOLD

    /**
     * Computes a per-conversation read timestamp >= both [nowMs] and `lastModifiedEpochMs + 1_000L`
     * (when [lastModifiedEpochMs] is positive).
     */
    fun effectiveViewTimeMs(
        lastModifiedEpochMs: Long,
        nowMs: Long = System.currentTimeMillis(),
    ): Long {
        if (lastModifiedEpochMs <= 0L) return nowMs
        val floor = if (lastModifiedEpochMs > Long.MAX_VALUE - 1_000L) {
            Long.MAX_VALUE
        } else {
            lastModifiedEpochMs + 1_000L
        }
        return if (floor > nowMs) floor else nowMs
    }

    fun effectiveViewTimeMs(
        conv: ConversationItem,
        nowMs: Long = System.currentTimeMillis(),
    ): Long = effectiveViewTimeMs(conv.lastModifiedEpochMs, nowMs)

    /**
     * Formats an epoch millisecond timestamp as ISO-8601 UTC with fractional milliseconds
     * (matching iOS `ISO8601DateFormatter` with `[.withInternetDateTime, .withFractionalSeconds]`).
     */
    fun formatIsoUtc(epochMs: Long): String =
        ISO_UTC_MILLIS_FORMATTER.format(Instant.ofEpochMilli(epochMs))

    /**
     * Filters to markable unread items, deduplicates IDs, excludes blank IDs and [deletedIds],
     * computes per-item effective view times (`max(nowMs, lastModified + 1s)`), chunks normal
     * items up to [chunkSize] (default [MAX_CHUNK_SIZE] = 100) using the chunk's max view time,
     * and isolates items whose effective view time exceeds `nowMs + FUTURE_SKEW_ISOLATION_MS`
     * into individual single-item chunks so one skewed host clock never masks new messages on
     * sibling conversations.
     */
    fun makeBatchPlan(
        items: List<ConversationItem>,
        nowMs: Long = System.currentTimeMillis(),
        deletedIds: Set<String> = emptySet(),
        chunkSize: Int = MAX_CHUNK_SIZE,
    ): List<BatchReadChunk> {
        val effectiveChunkSize = chunkSize.coerceAtLeast(1)
        val seen = HashSet<String>(items.size)
        val normalEntries = ArrayList<Pair<String, Long>>(items.size)
        val isolatedEntries = ArrayList<Pair<String, Long>>()

        for (conv in items) {
            val cid = conv.id.trim()
            if (cid.isEmpty()) continue
            if (!isMarkableUnread(conv)) continue
            if (!seen.add(cid)) continue
            if (cid in deletedIds || conv.id in deletedIds) continue

            val viewTimeMs = effectiveViewTimeMs(conv.lastModifiedEpochMs, nowMs)
            if (viewTimeMs - nowMs > FUTURE_SKEW_ISOLATION_MS) {
                isolatedEntries.add(cid to viewTimeMs)
            } else {
                normalEntries.add(cid to viewTimeMs)
            }
        }

        val chunks = ArrayList<BatchReadChunk>()
        var start = 0
        while (start < normalEntries.size) {
            val end = minOf(start + effectiveChunkSize, normalEntries.size)
            var chunkMaxMs = nowMs
            val ids = ArrayList<String>(end - start)
            for (i in start until end) {
                val (cid, viewMs) = normalEntries[i]
                ids.add(cid)
                if (viewMs > chunkMaxMs) {
                    chunkMaxMs = viewMs
                }
            }
            chunks.add(
                BatchReadChunk(
                    cascadeIds = ids,
                    viewDateIso = formatIsoUtc(chunkMaxMs),
                )
            )
            start = end
        }

        for ((cid, viewMs) in isolatedEntries) {
            chunks.add(
                BatchReadChunk(
                    cascadeIds = listOf(cid),
                    viewDateIso = formatIsoUtc(viewMs),
                )
            )
        }

        return chunks
    }
}
