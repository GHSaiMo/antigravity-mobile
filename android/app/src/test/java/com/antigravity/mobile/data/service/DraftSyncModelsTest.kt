package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.DraftListResponse
import com.antigravity.mobile.data.model.DraftPutRequest
import com.antigravity.mobile.data.model.DraftPutResponse
import com.antigravity.mobile.data.model.DraftSingleResponse
import com.antigravity.mobile.data.model.DraftSyncHelpers
import com.antigravity.mobile.data.model.LocalDraftSession
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.RoamingDraftAttachment
import com.antigravity.mobile.data.model.RoamingDraftRichText
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DraftSyncModelsTest {

    @Test
    fun decodesGatewayDraftListAndSinglePayloads() {
        val listJson = """
            {
              "globalRev": 12,
              "serverTimeMs": 1765000000000,
              "drafts": {
                "conv:cid-1": {
                  "scopeKey": "conv:cid-1",
                  "rev": 3,
                  "globalRev": 12,
                  "text": "hello cross-device",
                  "textHash": "abc123",
                  "attachments": [
                    {
                      "attachmentId": "0123456789abcdef",
                      "kind": "image",
                      "filename": "shot.png",
                      "mimeType": "image/png",
                      "sizeBytes": 4096,
                      "sha256": "deadbeef"
                    }
                  ],
                  "updatedAtMs": 1765000000000,
                  "updatedByDeviceId": "mac-1",
                  "updatedByDeviceLabel": "Mac Chrome",
                  "deleted": false
                }
              }
            }
        """.trimIndent()
        val parsed = JsonConfig.instance.decodeFromString<DraftListResponse>(listJson)
        assertEquals(12L, parsed.globalRev)
        val draft = parsed.drafts["conv:cid-1"]
        assertNotNull(draft)
        assertEquals(3L, draft!!.rev)
        assertEquals("hello cross-device", draft.text)
        assertEquals(1, draft.attachments.size)
        assertTrue(draft.attachments[0].isImage)
        assertEquals("Mac Chrome", draft.updatedByDeviceLabel)

        val emptySingleJson = """{"globalRev": 12, "serverTimeMs": 1765000000000, "draft": null}"""
        val emptySingle = JsonConfig.instance.decodeFromString<DraftSingleResponse>(emptySingleJson)
        assertEquals(12L, emptySingle.globalRev)
        assertNull(emptySingle.draft)
    }

    @Test
    fun decodesPutOkMergedSupersededAnd409ConflictResponses() {
        val conflictJson = """
            {
              "status": "conflict",
              "error": "draft_conflict",
              "globalRev": 9,
              "serverDraft": {
                "scopeKey": "conv:cid-merge",
                "rev": 4,
                "globalRev": 9,
                "text": "server text",
                "textHash": "h1",
                "attachments": [
                  {"attachmentId": "1111111111111111", "kind": "image", "filename": "a.png", "sha256": "sha-a"}
                ],
                "updatedAtMs": 1765000001000,
                "updatedByDeviceId": "mac-b",
                "updatedByDeviceLabel": "Mac Safari",
                "deleted": false
              },
              "mergedAttachments": [
                {"attachmentId": "1111111111111111", "kind": "image", "filename": "a.png", "sha256": "sha-a"},
                {"attachmentId": "2222222222222222", "kind": "file", "filename": "spec.pdf", "sha256": "sha-b"}
              ]
            }
        """.trimIndent()
        val conflict = JsonConfig.instance.decodeFromString<DraftPutResponse>(conflictJson)
        assertTrue(conflict.isConflict)
        assertEquals("server text", conflict.serverDraft?.text)
        assertEquals(2, conflict.mergedAttachments.size)
        assertFalse(conflict.mergedAttachments[1].isImage)

        val sentJson = """
            {
              "status": "superseded_by_sent",
              "globalRev": 15,
              "draft": {
                "scopeKey": "conv:cid-sent",
                "rev": 5,
                "globalRev": 15,
                "text": "",
                "textHash": "empty",
                "updatedAtMs": 1765000002000,
                "deleted": true,
                "deletedReason": "sent"
              }
            }
        """.trimIndent()
        val sent = JsonConfig.instance.decodeFromString<DraftPutResponse>(sentJson)
        assertTrue(sent.isSupersededBySent)
        assertTrue(sent.draft?.deleted == true)
        assertEquals("sent", sent.draft?.deletedReason)

        val req = DraftPutRequest(
            scopeKey = "session:local_draft_123",
            baseRev = 2,
            deviceId = "android-uuid",
            deviceLabel = "Pixel 9",
            text = "hi",
            force = true
        )
        val encoded = JsonConfig.instance.encodeToString(req)
        assertTrue(encoded.contains("\"scopeKey\":\"session:local_draft_123\""))
        assertTrue(encoded.contains("\"force\":true"))
    }

    @Test
    fun scopeKeyMappingAndRoundTripSafety() {
        assertEquals("conv:abc-123", DraftSyncHelpers.scopeKeyForLocalId("abc-123"))
        assertEquals("session:local_draft_xyz", DraftSyncHelpers.scopeKeyForLocalId("local_draft_xyz"))
        assertEquals("new:home", DraftSyncHelpers.scopeKeyForLocalId(DraftSyncHelpers.HOME_DRAFT_LOCAL_ID))
        assertEquals("session:web/unsafe?key", DraftSyncHelpers.scopeKeyForLocalId("local_draft_s_abc", "session:web/unsafe?key"))
        assertEquals("session:abc", DraftSyncHelpers.scopeKeyForLocalId("local_draft_s_abc"))

        // T3-016: unpersisted local_draft_p_* must map to new:project:* instead of session:*
        assertEquals("new:project:0123456789abcdef", DraftSyncHelpers.scopeKeyForLocalId("local_draft_p_0123456789abcdef"))
        assertEquals("new:project:proj_alpha", DraftSyncHelpers.scopeKeyForLocalId("local_draft_p_proj_alpha"))
        assertEquals("new:project:my_proj", DraftSyncHelpers.scopeKeyForLocalId("draft_project_my_proj"))
        assertEquals(
            "new:project:file:///Users/a/b",
            DraftSyncHelpers.scopeKeyForLocalId("local_draft_p_0123456789abcdef", "new:project:file:///Users/a/b")
        )
        assertNull(DraftSyncHelpers.scopeKeyForLocalId("local_draft_p_"))

        assertEquals("abc-123", DraftSyncHelpers.localIdForScopeKey("conv:abc-123"))
        assertEquals("local_draft_xyz", DraftSyncHelpers.localIdForScopeKey("session:local_draft_xyz"))
        assertEquals(DraftSyncHelpers.HOME_DRAFT_LOCAL_ID, DraftSyncHelpers.localIdForScopeKey("new:home"))
        assertEquals("local_draft_p_proj_alpha", DraftSyncHelpers.localIdForScopeKey("new:project:proj_alpha"))

        val safeRemoteId = DraftSyncHelpers.localIdForScopeKey("session:web/unsafe?key")
        assertNotNull(safeRemoteId)
        assertTrue(safeRemoteId!!.startsWith("local_draft_s_"))
        assertFalse(safeRemoteId.contains("/"))
        assertFalse(safeRemoteId.contains("?"))

        val safeProjectId = DraftSyncHelpers.localIdForScopeKey("new:project:file:///Users/a/b")
        assertNotNull(safeProjectId)
        assertTrue(safeProjectId!!.startsWith("local_draft_p_"))
        assertFalse(safeProjectId.contains("/"))
        assertFalse(safeProjectId.contains(":"))
    }

    @Test
    fun imageDetectionSupportsAvifAndExcludesSvgForXssSafety() {
        val avifByExt = RoamingDraftAttachment(attachmentId = "a1", kind = "file", filename = "photo.avif")
        assertTrue(avifByExt.isImage)

        val avifByMime = RoamingDraftAttachment(attachmentId = "a2", kind = "file", filename = "blob", mimeType = "image/avif")
        assertTrue(avifByMime.isImage)

        val svgByExt = RoamingDraftAttachment(attachmentId = "s1", kind = "file", filename = "vector.svg")
        assertFalse(svgByExt.isImage)

        val svgByMimeAndKind = RoamingDraftAttachment(
            attachmentId = "s2",
            kind = "image",
            filename = "poc.svg",
            mimeType = "image/svg+xml"
        )
        assertFalse(svgByMimeAndKind.isImage)

        val dwgByMime = RoamingDraftAttachment(
            attachmentId = "c1",
            kind = "file",
            filename = "光伏钢结构工程量清单-01.dwg",
            mimeType = "image/vnd.dwg"
        )
        assertFalse(dwgByMime.isImage)

        val dwgMisclassifiedKind = RoamingDraftAttachment(
            attachmentId = "c2",
            kind = "image",
            filename = "plan.dwg",
            mimeType = "image/vnd.dwg"
        )
        assertFalse(dwgMisclassifiedKind.isImage)

        val dxfByMime = RoamingDraftAttachment(
            attachmentId = "c3",
            kind = "file",
            filename = "plan.dxf",
            mimeType = "image/vnd.dxf"
        )
        assertFalse(dxfByMime.isImage)

        val psdByMime = RoamingDraftAttachment(
            attachmentId = "c4",
            kind = "file",
            filename = "layers.psd",
            mimeType = "image/vnd.adobe.photoshop"
        )
        assertFalse(psdByMime.isImage)

        val extensionlessDwgMime = RoamingDraftAttachment(
            attachmentId = "c5",
            kind = "file",
            filename = "blob",
            mimeType = "image/vnd.dwg"
        )
        assertFalse(extensionlessDwgMime.isImage)
    }

    @Test
    fun textHashAndRichTextPutSerialization() {
        // Matches Go internal/proxy/drafts.go hashDraftText("hello") = hex(sha256("hello")[:16])
        assertEquals("2cf24dba5fb0a30e26e83b2ac5b9e29e", DraftSyncHelpers.textHash("hello"))
        val rt = RoamingDraftRichText(
            format = "lexical-v1",
            baseTextHash = DraftSyncHelpers.textHash("hello"),
            payloadJson = """{"root":{}}"""
        )
        val req = DraftPutRequest(
            scopeKey = "conv:cid-rt",
            baseRev = 1,
            text = "hello",
            richText = rt
        )
        val encoded = JsonConfig.instance.encodeToString(req)
        assertTrue(encoded.contains("\"richText\""))
        assertTrue(encoded.contains("lexical-v1"))
    }

    @Test
    fun orSetAttachmentMergeAndConflictTextMerge() {
        val imgA = RoamingDraftAttachment(attachmentId = "1111111111111111", kind = "image", filename = "a.png", sha256 = "sha-a")
        val imgB = RoamingDraftAttachment(attachmentId = "2222222222222222", kind = "image", filename = "b.png", sha256 = "sha-b")
        val fileC = RoamingDraftAttachment(attachmentId = "3333333333333333", kind = "file", filename = "c.pdf", sha256 = "sha-c")
        val dupB = RoamingDraftAttachment(attachmentId = "4444444444444444", kind = "image", filename = "b-copy.png", sha256 = "sha-b")

        val merged = DraftSyncHelpers.mergeAttachmentsORSet(
            serverAtts = listOf(imgA, imgB),
            serverRemoved = listOf("9999999999999999"),
            clientAtts = listOf(dupB, fileC),
            clientRemoved = listOf("1111111111111111")
        )
        // imgA removed by client, dupB deduplicated by sha256 against imgB -> remains [imgB, fileC]
        assertEquals(listOf("2222222222222222", "3333333333333333"), merged.map { it.attachmentId })

        assertEquals("local line\n\n---\n\nremote line", DraftSyncHelpers.mergeConflictText("local line", "remote line"))
        assertEquals("hello world", DraftSyncHelpers.mergeConflictText("hello", "hello world"))
        assertEquals("same text ", DraftSyncHelpers.mergeConflictText("same text ", "same text"))
        assertEquals("only remote", DraftSyncHelpers.mergeConflictText("   ", "only remote"))
    }

    @Test
    fun fileOnlyLocalDraftSessionGeneratesFileTitle() {
        val session = LocalDraftSession(
            id = "local_draft_file_only",
            project = ProjectItem.PURE_CHAT,
            draftText = ""
        )
        val item = session.toConversationItem(hasImages = false, isPinned = false, hasFiles = true)
        assertTrue(item.isDraft)
        assertTrue(item.title.contains("[文件]") || item.title.contains("[File]"))
    }
}
