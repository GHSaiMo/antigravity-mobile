package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.AttachmentFile
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.ByteBuffer

class AttachmentRelayAndE2eeTest {

    @Test
    fun attachmentRules_direct200MB_vs_relay64MB() {
        val mb = 1024L * 1024L

        // Direct connection: 190 MB video allowed, 205 MB video triggers OversizedVideo(200MB, isRelay=false)
        assertTrue(
            AttachmentRules.checkFile("demo.mp4", 190L * mb, emptyList(), isRelay = false)
                is AttachmentRules.ValidationOutcome.Allowed
        )
        val directOver = AttachmentRules.checkFile("demo.mp4", 205L * mb, emptyList(), isRelay = false)
        assertTrue(directOver is AttachmentRules.ValidationOutcome.OversizedVideo)
        directOver as AttachmentRules.ValidationOutcome.OversizedVideo
        assertEquals(200L * mb, directOver.maxBytes)
        assertEquals(false, directOver.isRelay)

        // Relay pool: 64 MB video allowed, 65 MB video triggers OversizedVideo(64MB, isRelay=true)
        assertTrue(
            AttachmentRules.checkFile("demo.mov", 64L * mb, emptyList(), isRelay = true)
                is AttachmentRules.ValidationOutcome.Allowed
        )
        val relayOver = AttachmentRules.checkFile("demo.mov", 65L * mb, emptyList(), isRelay = true)
        assertTrue(relayOver is AttachmentRules.ValidationOutcome.OversizedVideo)
        relayOver as AttachmentRules.ValidationOutcome.OversizedVideo
        assertEquals(64L * mb, relayOver.maxBytes)
        assertEquals(true, relayOver.isRelay)

        // General non-media document remains capped at 50 MB in both modes
        assertTrue(
            AttachmentRules.checkFile("spec.pdf", 51L * mb, emptyList(), isRelay = false)
                is AttachmentRules.ValidationOutcome.Rejected
        )

        // T3-008: Unified per-message attachment cap is 24 (matching Gateway maxAttachmentsPerMsg = 24)
        assertEquals(24, AttachmentRules.MAX_FILES_PER_MESSAGE)
        val existing23 = (1..23).map { i -> AttachmentFile(name = "f$i.txt", size = 1024L, localPath = "") }
        assertTrue(
            AttachmentRules.checkFile("f24.txt", 1024L, existing23, isRelay = false)
                is AttachmentRules.ValidationOutcome.Allowed
        )
        val existing24 = existing23 + AttachmentFile(name = "f24.txt", size = 1024L, localPath = "")
        assertTrue(
            AttachmentRules.checkFile("f25.txt", 1024L, existing24, isRelay = false)
                is AttachmentRules.ValidationOutcome.Rejected
        )
    }

    @Test
    fun streamEncryptBinaryRequestToFile_roundTripsAcrossMultipleChunks() {
        val key = ByteArray(32) { (it * 7 + 3).toByte() }
        val aad = E2eeCrypto.frameAad("dev-stream-test", "c2s")
        val metaJson = """{"m":"POST","p":"/api/v1/attachments","ts":1700000000000,"id":"req1"}"""
            .toByteArray(Charsets.UTF_8)
        // > 3x the 64 KiB chunk size so streaming loop executes multiple Cipher.update iterations.
        val payload = ByteArray(200 * 1024 + 137) { (it % 251).toByte() }
        val body = payload.toRequestBody("application/octet-stream".toMediaType())

        val tmpFile = File.createTempFile("mgy-e2ee-test-", ".bin")
        try {
            E2eeCrypto.streamEncryptBinaryRequestToFile(
                key = key,
                aad = aad,
                metaJson = metaJson,
                body = body,
                outputFile = tmpFile
            )
            val cipherFrame = tmpFile.readBytes()
            val plain = E2eeCrypto.decrypt(key, cipherFrame, aad)

            assertEquals(E2eeCrypto.FRAME_BIN_RAW, plain[0])
            val metaLen = ByteBuffer.wrap(plain, 1, 4).int
            assertEquals(metaJson.size, metaLen)
            assertArrayEquals(metaJson, plain.copyOfRange(5, 5 + metaLen))
            assertArrayEquals(payload, plain.copyOfRange(5 + metaLen, plain.size))
        } finally {
            tmpFile.delete()
        }
    }

    @Test
    fun resolveSendMessageTimeoutSeconds_promotesMediaAndLargePayloadsTo90s() {
        assertEquals(
            ApiClient.SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "hello",
                hasImages = false,
                hasAttachments = false,
                payloadByteCount = 128
            )
        )
        assertEquals(
            ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "",
                hasImages = true,
                hasAttachments = false
            )
        )
        assertEquals(
            ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "看下这个视频",
                hasImages = false,
                hasAttachments = true
            )
        )
        assertEquals(
            ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "请分析\n${AttachmentRules.BLOCK_HEADER}\n- /tmp/clip.mp4",
                hasImages = false,
                hasAttachments = false
            )
        )
        assertEquals(
            ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "plain text",
                hasImages = false,
                hasAttachments = false,
                payloadByteCount = ApiClient.LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD
            )
        )
        assertEquals(
            ApiClient.SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS,
            ApiClient.resolveSendMessageTimeoutSeconds(
                text = "plain text",
                hasImages = false,
                hasAttachments = false,
                payloadByteCount = ApiClient.LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD - 1
            )
        )
    }
}
