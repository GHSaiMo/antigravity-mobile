package com.antigravity.mobile.data.model

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class DraftSyncModelsTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun roamingDraftAndEventDecodeSentFingerprintFields() {
        val draftJson = """
            {
              "scopeKey": "conv:cid-1",
              "rev": 4,
              "globalRev": 9,
              "deleted": true,
              "deletedReason": "sent",
              "sentTextHash": "2cf24dba5fb0a30e26e83b2ac5b9e29e",
              "sentAttachmentIds": ["a1b2c3d4e5f60718"]
            }
        """.trimIndent()
        val draft = json.decodeFromString<RoamingDraft>(draftJson)
        assertTrue(draft.deleted)
        assertEquals("sent", draft.deletedReason)
        assertEquals("2cf24dba5fb0a30e26e83b2ac5b9e29e", draft.sentTextHash)
        assertEquals(listOf("a1b2c3d4e5f60718"), draft.sentAttachmentIds)

        val evJson = """
            {
              "scopeKey": "conv:cid-1",
              "rev": 4,
              "globalRev": 9,
              "deleted": true,
              "deletedReason": "sent",
              "sentTextHash": "2cf24dba5fb0a30e26e83b2ac5b9e29e",
              "sentAttachmentIds": ["a1b2c3d4e5f60718"]
            }
        """.trimIndent()
        val ev = json.decodeFromString<DraftChangeEvent>(evJson)
        assertEquals("2cf24dba5fb0a30e26e83b2ac5b9e29e", ev.sentTextHash)
        assertEquals(listOf("a1b2c3d4e5f60718"), ev.sentAttachmentIds)
    }

    @Test
    fun legacyTombstonesWithoutFingerprintFieldsDecodeSafely() {
        val legacyEv = json.decodeFromString<DraftChangeEvent>(
            """{"scopeKey":"conv:cid-2","rev":2,"globalRev":3,"deleted":true,"deletedReason":"sent"}"""
        )
        assertEquals("", legacyEv.sentTextHash)
        assertTrue(legacyEv.sentAttachmentIds.isEmpty())
    }

    @Test
    fun textHashMatchesGoHashDraftText32HexPrefix() {
        // SHA-256("hello")[:16] = 2cf24dba5fb0a30e26e83b2ac5b9e29e
        assertEquals("2cf24dba5fb0a30e26e83b2ac5b9e29e", DraftSyncHelpers.textHash("hello"))
    }
}
