package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ConversationEventsClientTest {
    @Test
    fun parsesHelloAndChangedFrames() {
        assertEquals(ConversationEventFrame("hello", 0), parseConversationEventFrame("""{"type":"hello","rev":0}"""))
        assertEquals(ConversationEventFrame("changed", 7), parseConversationEventFrame("""{"type":"changed","rev":7}""" + "\n"))
    }

    @Test
    fun missingRevDefaultsToZero() {
        assertEquals(ConversationEventFrame("changed", 0), parseConversationEventFrame("""{"type":"changed"}"""))
    }

    @Test
    fun ignoresMalformedOrTypelessFrames() {
        assertNull(parseConversationEventFrame("not json"))
        assertNull(parseConversationEventFrame("""{"rev":3}"""))
        assertNull(parseConversationEventFrame("[]"))
    }

    @Test
    fun unknownFutureFieldsAreIgnored() {
        assertEquals(
            ConversationEventFrame("changed", 2),
            parseConversationEventFrame("""{"type":"changed","rev":2,"cascades":["a","b"]}""")
        )
    }

    @Test
    fun parsesDraftsChangedFrame() {
        val raw = """
            {
              "type": "drafts_changed",
              "rev": 10,
              "ts": 1765000000123,
              "draft": {
                "scopeKey": "conv:cid-99",
                "rev": 4,
                "globalRev": 22,
                "updatedAtMs": 1765000000100,
                "updatedByDeviceId": "mac-1",
                "updatedByDeviceLabel": "Mac Chrome",
                "deleted": false,
                "deletedReason": ""
              }
            }
        """.trimIndent()
        val parsed = parseConversationEventFrame(raw)
        assertEquals("drafts_changed", parsed?.type)
        assertEquals(10L, parsed?.rev)
        assertEquals("conv:cid-99", parsed?.draft?.scopeKey)
        assertEquals(4L, parsed?.draft?.rev)
        assertEquals(22L, parsed?.draft?.globalRev)
        assertEquals("Mac Chrome", parsed?.draft?.updatedByDeviceLabel)
    }

    @Test
    fun parsesUIPreferencesAndConversationOrderChangedFrames() {
        val uiFrame = parseConversationEventFrame("""{"type":"ui_preferences_changed","ts":1765000001000}""")
        assertEquals("ui_preferences_changed", uiFrame?.type)
        assertEquals(1765000001000L, uiFrame?.ts)

        val orderFrame = parseConversationEventFrame("""{"type":"conversation_order_changed","ts":1765000002000}""")
        assertEquals("conversation_order_changed", orderFrame?.type)
        assertEquals(1765000002000L, orderFrame?.ts)
    }
}
