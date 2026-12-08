package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.StreamUpdatePayload
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class StreamDeltaReassemblerTest {
    private fun m(id: String, text: String) = GatewayMessageItem(id = id, text = text)

    private fun init(vararg msgs: GatewayMessageItem) =
        StreamUpdatePayload(type = "init", messages = msgs.toList())

    private fun delta(ids: List<String>, vararg changed: GatewayMessageItem) =
        StreamUpdatePayload(type = "update", delta = true, messageIds = ids, messages = changed.toList())

    @Test
    fun fullFramesPassThroughUnchanged() {
        val r = StreamDeltaReassembler()
        val p = init(m("a", "1"))
        assertEquals(p, r.apply(p))
    }

    @Test
    fun rebuildsWindowFromTailChange() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("a", "1"), m("b", "2")))
        val out = r.apply(delta(listOf("a", "b"), m("b", "2 more")))!!
        assertEquals(listOf("a", "b"), out.messages!!.map { it.id })
        assertEquals("2 more", out.messages!![1].text)
        assertFalse(out.delta)
        assertNull(out.messageIds)
    }

    @Test
    fun slidingWindowDropsOldAndAddsNew() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("a", "1"), m("b", "2")))
        val out = r.apply(delta(listOf("b", "c"), m("c", "3")))!!
        assertEquals(listOf("b", "c"), out.messages!!.map { it.id })
        // The rebuilt window becomes the new baseline for the next delta.
        val next = r.apply(delta(listOf("b", "c"), m("c", "3!")))!!
        assertEquals("3!", next.messages!![1].text)
        assertEquals("2", next.messages!![0].text)
    }

    @Test
    fun deltaAfterEmptyInitWorksAgainstEmptyBaseline() {
        // Server's placeholder init (no messages) is followed by a delta carrying everything.
        val r = StreamDeltaReassembler()
        r.apply(StreamUpdatePayload(type = "init", messages = null))
        val out = r.apply(delta(listOf("a"), m("a", "1")))
        assertNotNull(out)
        assertEquals(listOf("a"), out!!.messages!!.map { it.id })
    }

    @Test
    fun unknownIdSignalsResync() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("a", "1")))
        assertNull(r.apply(delta(listOf("a", "zzz"))))
    }

    @Test
    fun resetClearsBaseline() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("a", "1")))
        r.reset()
        assertNull(r.apply(delta(listOf("a"))))
    }

    @Test
    fun retryFramePreservesBaselineNonDestructively() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("a", "1"), m("b", "2")))
        val retryFrame = StreamUpdatePayload(type = "retry", messages = null)
        assertEquals(retryFrame, r.apply(retryFrame))
        // Baseline must remain intact so subsequent delta rebuilds cleanly.
        val out = r.apply(delta(listOf("a", "b"), m("b", "2 updated")))
        assertNotNull(out)
        assertEquals(listOf("a", "b"), out!!.messages!!.map { it.id })
        assertEquals("2 updated", out.messages!![1].text)
    }

    @Test
    fun deltaV2AppendsTextAndThinkingUsingUtf16CodeUnits() {
        val r = StreamDeltaReassembler()
        // "Hi 🚀中文" has UTF-16 length: 'H'(1)+'i'(1)+' '(1)+'🚀'(2)+'中'(1)+'文'(1) = 7
        val initialText = "Hi 🚀中文"
        assertEquals(7, initialText.length)
        val initialThinking = "Step 1 🧪"
        assertEquals(9, initialThinking.length)

        r.apply(
            init(
                GatewayMessageItem(
                    id = "m1",
                    role = "assistant",
                    text = initialText,
                    thinking = initialThinking
                )
            )
        )

        val deltaV2Item = GatewayMessageItem(
            id = "m1",
            role = "assistant",
            text = "",
            textAppend = " -> done ✅",
            textBaseLen = 7,
            thinking = null,
            thinkingAppend = " -> ok",
            thinkingBaseLen = 9
        )
        val out = r.apply(delta(listOf("m1"), deltaV2Item))
        assertNotNull(out)
        assertFalse(r.lastMismatchWasAppendDelta)
        val rebuilt = out!!.messages!!.single()
        assertEquals("Hi 🚀中文 -> done ✅", rebuilt.text)
        assertEquals("Step 1 🧪 -> ok", rebuilt.thinking)
        assertNull(rebuilt.textAppend)
        assertNull(rebuilt.textBaseLen)
        assertNull(rebuilt.thinkingAppend)
        assertNull(rebuilt.thinkingBaseLen)

        // Chained delta=2 append verifies rebuilt baseline updated its UTF-16 length properly.
        val nextBaseLen = rebuilt.text.length
        val chained = r.apply(
            delta(
                listOf("m1"),
                GatewayMessageItem(
                    id = "m1",
                    role = "assistant",
                    text = "",
                    textAppend = "!",
                    textBaseLen = nextBaseLen
                )
            )
        )
        assertNotNull(chained)
        assertEquals("Hi 🚀中文 -> done ✅!", chained!!.messages!!.single().text)
    }

    @Test
    fun deltaV2LengthMismatchTriggersResyncAndSetsAppendMismatchFlag() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("m1", "hello")))

        val mismatched = GatewayMessageItem(
            id = "m1",
            text = "",
            textAppend = " world",
            textBaseLen = 99
        )
        assertNull(r.apply(delta(listOf("m1"), mismatched)))
        org.junit.Assert.assertTrue(r.lastMismatchWasAppendDelta)
    }

    @Test
    fun deltaV2AppendWithoutBaselineReturnsNullAndFlagsAppendMismatch() {
        val r = StreamDeltaReassembler()
        r.apply(init(m("m1", "hello")))

        val missingBase = GatewayMessageItem(
            id = "m2",
            text = "",
            textAppend = "orphan",
            textBaseLen = 0
        )
        assertNull(r.apply(delta(listOf("m1", "m2"), missingBase)))
        org.junit.Assert.assertTrue(r.lastMismatchWasAppendDelta)
    }

    @Test
    fun deltaV2ThinkingMismatchTriggersResync() {
        val r = StreamDeltaReassembler()
        r.apply(init(GatewayMessageItem(id = "m1", text = "hi", thinking = "abc")))

        val mismatchedThinking = GatewayMessageItem(
            id = "m1",
            text = "hi",
            thinking = null,
            thinkingAppend = "def",
            thinkingBaseLen = 10
        )
        assertNull(r.apply(delta(listOf("m1"), mismatchedThinking)))
        org.junit.Assert.assertTrue(r.lastMismatchWasAppendDelta)
    }
}
