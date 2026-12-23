package com.antigravity.mobile.data.model

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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

    @Test
    fun roamingDraftTextLimitMeasuresUtf8BytesAccurately() {
        assertTrue(DraftSyncHelpers.isWithinRoamingDraftTextLimit("a".repeat(DraftSyncHelpers.MAX_ROAMING_DRAFT_TEXT_BYTES)))
        assertFalse(DraftSyncHelpers.isWithinRoamingDraftTextLimit("a".repeat(DraftSyncHelpers.MAX_ROAMING_DRAFT_TEXT_BYTES + 1)))

        // Each CJK character is 3 UTF-8 bytes: 174762 * 3 = 524286 <= 524288; 174763 * 3 = 524289 > 524288.
        assertTrue(DraftSyncHelpers.isWithinRoamingDraftTextLimit("中".repeat(174_762)))
        assertFalse(DraftSyncHelpers.isWithinRoamingDraftTextLimit("中".repeat(174_763)))
    }

    @Test
    fun localDraftSessionSanitizesRawContextScopeItemMentionFromTitle() {
        assertEquals("", LocalDraftSession.sanitizedDraftTitleLine("@contextScopeItemMention"))
        assertEquals("", LocalDraftSession.sanitizedDraftTitleLine("  @contextscopeitemmention  "))
        assertEquals("Refactor auth", LocalDraftSession.sanitizedDraftTitleLine("@contextScopeItemMention   Refactor auth"))
        assertEquals("Second line", LocalDraftSession.sanitizedDraftTitleLine("@contextScopeItemMention\nSecond line"))
        assertEquals("", LocalDraftSession.sanitizedDraftTitleLine("@contextScopeItemMention @contextScopeItemMention"))
        assertEquals("foo@contextScopeItemMention", LocalDraftSession.sanitizedDraftTitleLine("foo@contextScopeItemMention"))

        val pureChatDraft = LocalDraftSession(
            id = "local_draft_new_home",
            project = ProjectItem.PURE_CHAT,
            draftText = "@contextScopeItemMention"
        )
        val item = pureChatDraft.toConversationItem()
        assertFalse(item.title.contains("contextScopeItemMention", ignoreCase = true))
        assertTrue(item.title.isNotBlank())

        val mixedDraft = LocalDraftSession(
            id = "local_draft_new_home",
            project = ProjectItem.PURE_CHAT,
            draftText = "@contextScopeItemMention  Inspect network retry"
        )
        assertEquals("Inspect network retry", mixedDraft.toConversationItem().title)
    }
}
