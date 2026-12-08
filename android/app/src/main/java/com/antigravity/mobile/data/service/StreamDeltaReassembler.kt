package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.StreamUpdatePayload

/**
 * Rebuilds complete stream payloads from the gateway's `delta=1` and `delta=2` frames.
 *
 * - `delta=1`: carries only new/changed full message objects plus [StreamUpdatePayload.messageIds],
 *   the full ordered ID list of the current window.
 * - `delta=2`: backward-compatible append-only streaming extension. When a message only grew by
 *   appending a suffix to `text` and/or `thinking`, the gateway omits full `text`/`thinking` and
 *   emits `textAppend` + `textBaseLen` (and/or `thinkingAppend` + `thinkingBaseLen`), where
 *   `*BaseLen` is the exact UTF-16 code unit length (`String.length` in Kotlin). On any length or
 *   baseline mismatch, [apply] returns `null` and sets [lastMismatchWasAppendDelta] so the caller
 *   can cleanly resync / fall back to `delta=1`.
 *
 * Not thread-safe; used from the single OkHttp WebSocket callback thread.
 */
class StreamDeltaReassembler {
    // The server's per-connection baseline starts empty, so does ours: its placeholder "init" for an
    // unreadable trajectory carries no messages and is followed by a delta against that empty baseline.
    private var baseline: List<GatewayMessageItem> = emptyList()

    /** True when the most recent `null` return from [apply] was triggered by a `delta=2` append-patch mismatch. */
    var lastMismatchWasAppendDelta: Boolean = false
        private set

    fun reset() {
        baseline = emptyList()
        lastMismatchWasAppendDelta = false
    }

    /** Returns the complete payload, or null when the delta does not line up with the baseline (caller should resync). */
    fun apply(payload: StreamUpdatePayload): StreamUpdatePayload? {
        if (payload.type == "retry" || payload.type == "noop" || payload.type == "progress") {
            return payload
        }
        if (!payload.delta) {
            lastMismatchWasAppendDelta = false
            baseline = payload.messages ?: emptyList()
            return payload
        }

        val ids = payload.messageIds ?: return payload
        val prev = baseline
        val byId = HashMap<String, GatewayMessageItem>(prev.size + 4)
        prev.forEach { byId[it.id] = it }

        val incoming = payload.messages
        if (incoming != null) {
            for (msg in incoming) {
                val hasTextAppendField = msg.textAppend != null || msg.textBaseLen != null
                val hasThinkingAppendField = msg.thinkingAppend != null || msg.thinkingBaseLen != null
                if (!hasTextAppendField && !hasThinkingAppendField) {
                    byId[msg.id] = msg
                    continue
                }

                val applyTextAppend = msg.text.isEmpty() && hasTextAppendField
                val applyThinkingAppend = msg.thinking.isNullOrEmpty() && hasThinkingAppendField
                if (!applyTextAppend && !applyThinkingAppend) {
                    byId[msg.id] = msg.copy(
                        textAppend = null,
                        textBaseLen = null,
                        thinkingAppend = null,
                        thinkingBaseLen = null
                    )
                    continue
                }

                val prevMsg = byId[msg.id]
                if (prevMsg == null) {
                    lastMismatchWasAppendDelta = true
                    return null
                }

                val resolvedText = if (applyTextAppend) {
                    val append = msg.textAppend
                    val baseLen = msg.textBaseLen
                    if (append == null || baseLen == null || prevMsg.text.length != baseLen) {
                        lastMismatchWasAppendDelta = true
                        return null
                    }
                    prevMsg.text + append
                } else {
                    msg.text
                }

                val resolvedThinking = if (applyThinkingAppend) {
                    val append = msg.thinkingAppend
                    val baseLen = msg.thinkingBaseLen
                    val prevThinking = prevMsg.thinking ?: ""
                    if (append == null || baseLen == null || prevThinking.length != baseLen) {
                        lastMismatchWasAppendDelta = true
                        return null
                    }
                    prevThinking + append
                } else {
                    msg.thinking
                }

                byId[msg.id] = msg.copy(
                    text = resolvedText,
                    thinking = resolvedThinking,
                    textAppend = null,
                    textBaseLen = null,
                    thinkingAppend = null,
                    thinkingBaseLen = null
                )
            }
        }

        val rebuilt = ArrayList<GatewayMessageItem>(ids.size)
        for (id in ids) {
            val resolved = byId[id]
            if (resolved == null) {
                lastMismatchWasAppendDelta = false
                return null
            }
            rebuilt.add(resolved)
        }
        lastMismatchWasAppendDelta = false
        baseline = rebuilt
        return payload.copy(messages = rebuilt, delta = false, messageIds = null)
    }
}
