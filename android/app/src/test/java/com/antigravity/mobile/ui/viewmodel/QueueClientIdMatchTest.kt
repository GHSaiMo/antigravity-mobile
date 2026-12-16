package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.QueuedMessageItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class QueueClientIdMatchTest {
    private fun server(id: String, text: String, cid: String? = null) = QueuedMessageItem(id = id, text = text, clientMessageId = cid)
    private fun local(text: String, cid: String?) = QueuedMessageItem(id = "queue-$cid", text = text, clientMessageId = cid)

    @Test
    fun matchesByClientIdEvenWhenTextIsIdentical() {
        val queue = listOf(server("s1", "继续", "aaa"), server("s2", "继续", "bbb"))
        assertEquals("s2", findServerQueueItem(queue, local("继续", "bbb"), "继续")?.id)
        assertEquals("s1", findServerQueueItem(queue, local("继续", "aaa"), "继续")?.id)
    }

    @Test
    fun doesNotFallBackToTextWhenGatewayTagsButItemNotYetThere() {
        // 队列里已有带 id 的条目（网关支持标注），但自己这一条还没到：不能按文字误删另一条同文字消息
        val queue = listOf(server("s1", "继续", "aaa"))
        assertNull(findServerQueueItem(queue, local("继续", "ccc"), "继续"))
    }

    @Test
    fun fallsBackToTextForOldGatewayOrForeignMessages() {
        val queue = listOf(server("s1", "来自桌面端的排队消息"))
        assertEquals("s1", findServerQueueItem(queue, local("来自桌面端的排队消息", "ddd"), "来自桌面端的排队消息")?.id)
        assertEquals("s1", findServerQueueItem(queue, QueuedMessageItem(id = "queue-x", text = "来自桌面端的排队消息"), "来自桌面端的排队消息")?.id)
    }

    @Test
    fun emptyQueueReturnsNull() {
        assertNull(findServerQueueItem(null, local("x", "a"), "x"))
        assertNull(findServerQueueItem(emptyList(), local("x", "a"), "x"))
    }

    @Test
    fun tombstoneDoesNotHideReEnqueuedItemWithDistinctClientIdOrServerId() {
        val tombstones = listOf(
            QueuedMessageTombstone(id = "queue-old-cid", text = "继续排查", clientMessageId = "old-cid"),
            QueuedMessageTombstone(id = "mgyq-100", text = "继续排查", clientMessageId = "srv-old-cid")
        )
        // Old entries MUST still be suppressed.
        assertTrue(isQueuedItemTombstoned("queue-old-cid", "old-cid", "继续排查", tombstones))
        assertTrue(isQueuedItemTombstoned("mgyq-999", "old-cid", "继续排查", tombstones))
        assertTrue(isQueuedItemTombstoned("mgyq-100", null, "继续排查", tombstones))

        // Re-enqueued item after Edit (unchanged text, brand-new clientMessageId / server id) MUST NOT be hidden!
        assertFalse(isQueuedItemTombstoned("queue-new-cid", "new-cid", "继续排查", tombstones))
        assertFalse(isQueuedItemTombstoned("mgyq-200", "new-cid", "继续排查", tombstones))
        // Distinct server item without clientMessageId against server-id-only tombstone MUST NOT be hidden.
        val serverOnlyTomb = listOf(QueuedMessageTombstone(id = "mgyq-100", text = "继续排查", clientMessageId = null))
        assertFalse(isQueuedItemTombstoned("mgyq-201", null, "继续排查", serverOnlyTomb))
    }

    @Test
    fun tombstoneFallsBackToTextForLegacyGatewayOptimisticDelete() {
        val legacyTomb = listOf(
            QueuedMessageTombstone(id = "queue-opt-1", text = "Fix Bug", clientMessageId = "opt-1")
        )
        // Legacy gateway omits clientMessageId when echoing the server item: normalized text matches.
        assertTrue(isQueuedItemTombstoned("srv-legacy-1", null, "  fix  bug ", legacyTomb))
    }

    @Test
    fun disarmMatchingTextTombstonesPreservesExactIdentityWhilePreventingTextFalseHides() {
        val tombstones = mutableListOf(
            QueuedMessageTombstone(id = "mgyq-1", text = "Fix Bug", clientMessageId = "cid-1"),
            QueuedMessageTombstone(id = "queue-text-only", text = "Fix Bug", clientMessageId = null),
            QueuedMessageTombstone(id = "mgyq-2", text = "Other Message", clientMessageId = "cid-2")
        )
        disarmMatchingTextTombstones(tombstones, "  fix  bug\n")

        assertEquals(2, tombstones.size)
        val keptFirst = tombstones.first { it.id == "mgyq-1" }
        assertEquals("", keptFirst.text)
        assertEquals("cid-1", keptFirst.clientMessageId)
        // Old server item is STILL suppressed by id/clientMessageId, while a new item with same text is visible!
        assertTrue(isQueuedItemTombstoned("mgyq-1", null, "Fix Bug", tombstones))
        assertTrue(isQueuedItemTombstoned("srv-any", "cid-1", "Fix Bug", tombstones))
        assertFalse(isQueuedItemTombstoned("srv-legacy-new", null, "Fix Bug", tombstones))
        // Unrelated tombstone remains intact.
        assertEquals("Other Message", tombstones.first { it.id == "mgyq-2" }.text)
    }

    @Test
    fun mergeEditedQueuedTextPreservesExistingDraftWithoutClobbering() {
        assertEquals("queued text", mergeEditedQueuedText("", "queued text"))
        assertEquals("queued text", mergeEditedQueuedText("   ", "queued text"))
        assertEquals("existing draft", mergeEditedQueuedText("existing draft", ""))
        assertEquals("same text", mergeEditedQueuedText("same text", "  same text "))
        assertEquals("existing draft\nqueued text", mergeEditedQueuedText("existing draft", "queued text"))
    }
}
