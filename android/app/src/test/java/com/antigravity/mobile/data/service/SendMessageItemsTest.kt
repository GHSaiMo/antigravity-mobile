package com.antigravity.mobile.data.service

import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Test

class SendMessageItemsTest {

    @Test
    fun pureImagePromptEmitsEmptyItemsArray() {
        val items = buildSendMessageItems(text = "", cleanSlashes = emptyList())
        assertEquals(0, items.size)
    }

    @Test
    fun plainTextPromptEmitsSingleTextItem() {
        val items = buildSendMessageItems(text = "check this", cleanSlashes = emptyList())
        assertEquals(1, items.size)
        assertEquals("check this", items[0].jsonObject["text"]?.jsonPrimitive?.content)
    }

    @Test
    fun slashOnlyPromptOmitsEmptyTrailingTextItem() {
        val items = buildSendMessageItems(text = "", cleanSlashes = listOf("plan"))
        assertEquals(1, items.size)
        val cmdName = items[0].jsonObject["item"]?.jsonObject
            ?.get("slashCommand")?.jsonObject
            ?.get("info")?.jsonObject
            ?.get("name")?.jsonPrimitive?.content
        assertEquals("plan", cmdName)
    }

    @Test
    fun multipleSlashesAndTextPreserveSpacing() {
        val items = buildSendMessageItems(text = "ship it", cleanSlashes = listOf("plan", "goal"))
        assertEquals(4, items.size)
        assertEquals(" ", items[1].jsonObject["text"]?.jsonPrimitive?.content)
        assertEquals(" ship it", items[3].jsonObject["text"]?.jsonPrimitive?.content)
    }
}
