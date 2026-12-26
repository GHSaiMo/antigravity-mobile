package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.AttachmentFile
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.ResponseBody
import okhttp3.ResponseBody.Companion.toResponseBody
import okhttp3.internal.http2.ErrorCode
import okhttp3.internal.http2.StreamResetException
import okio.Buffer
import okio.BufferedSource
import okio.Source
import okio.Timeout
import okio.buffer
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.File
import java.io.IOException
import java.nio.ByteBuffer

class AttachmentRelayAndE2eeTest {

    @Test
    fun attachmentRules_direct200MB_vs_relay64MB() {
        val mb = 1024L * 1024L
        AttachmentRules.setConfiguredMaxUploadMB(AttachmentRules.DEFAULT_MAX_UPLOAD_MB)
        try {
            // Direct connection: 190 MB video & 120 MB archive allowed under 200 MB default, 205 MB video triggers OversizedVideo
            assertTrue(
                AttachmentRules.checkFile("demo.mp4", 190L * mb, emptyList(), isRelay = false)
                    is AttachmentRules.ValidationOutcome.Allowed
            )
            assertTrue(
                AttachmentRules.checkFile("wechat_chat.zip", 120L * mb, emptyList(), isRelay = false)
                    is AttachmentRules.ValidationOutcome.Allowed
            )
            val directOver = AttachmentRules.checkFile("demo.mp4", 205L * mb, emptyList(), isRelay = false)
            assertTrue(directOver is AttachmentRules.ValidationOutcome.OversizedVideo)
            directOver as AttachmentRules.ValidationOutcome.OversizedVideo
            assertEquals(200L * mb, directOver.maxBytes)
            assertEquals(false, directOver.isRelay)

            // Relay pool: 64 MB allowed, 65 MB video triggers OversizedVideo(64MB, isRelay=true), 65 MB zip rejected
            assertTrue(
                AttachmentRules.checkFile("demo.mov", 64L * mb, emptyList(), isRelay = true)
                    is AttachmentRules.ValidationOutcome.Allowed
            )
            val relayOver = AttachmentRules.checkFile("demo.mov", 65L * mb, emptyList(), isRelay = true)
            assertTrue(relayOver is AttachmentRules.ValidationOutcome.OversizedVideo)
            relayOver as AttachmentRules.ValidationOutcome.OversizedVideo
            assertEquals(64L * mb, relayOver.maxBytes)
            assertEquals(true, relayOver.isRelay)
            assertTrue(
                AttachmentRules.checkFile("wechat_chat.zip", 65L * mb, emptyList(), isRelay = true)
                    is AttachmentRules.ValidationOutcome.Rejected
            )

            // Raising configuredMaxUploadMB to 1024 MB allows 800 MB archive on direct LAN, keeps Relay capped at 64 MB
            AttachmentRules.setConfiguredMaxUploadMB(1024)
            assertTrue(
                AttachmentRules.checkFile("wechat_chat.zip", 800L * mb, emptyList(), isRelay = false)
                    is AttachmentRules.ValidationOutcome.Allowed
            )
            assertEquals(1024L * mb, AttachmentRules.maxFileBytesFor("wechat_chat.zip", isRelay = false))
            assertEquals(64L * mb, AttachmentRules.maxFileBytesFor("wechat_chat.zip", isRelay = true))

            // Stricter configuredMaxUploadMB (32 MB < 64 MB) applies even over Relay
            AttachmentRules.setConfiguredMaxUploadMB(32)
            assertEquals(32L * mb, AttachmentRules.maxFileBytesFor("spec.pdf", isRelay = true))
            assertTrue(
                AttachmentRules.checkFile("spec.pdf", 40L * mb, emptyList(), isRelay = false)
                    is AttachmentRules.ValidationOutcome.Rejected
            )

            // T3-008: Unified per-message attachment cap is 24 (matching Gateway maxAttachmentsPerMsg = 24)
            AttachmentRules.setConfiguredMaxUploadMB(AttachmentRules.DEFAULT_MAX_UPLOAD_MB)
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
        } finally {
            AttachmentRules.setConfiguredMaxUploadMB(AttachmentRules.DEFAULT_MAX_UPLOAD_MB)
        }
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
    fun resolveSendMessageTimeoutSeconds_promotesMediaAndLargePayloadsTo180s() {
        assertEquals(180L, ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS)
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

    @Test
    fun buildDecryptedResponse_acceptsLegacyNonAsciiContentDispositionWithoutThrowing() {
        val originalReq = Request.Builder()
            .url("https://r-2b6ce1ef.hk2.multigravity.app/api/v1/files/raw?uri=file:///tmp/test.html")
            .build()
        val legacyDisposition =
            "attachment; filename=\"Article_80_雷电9_Antigravity_0刀开通GeminiPro教程.html\"; " +
                "filename*=UTF-8''Article_80_%E9%9B%B7%E7%94%B59_Antigravity_0%E5%88%80%E5%BC%80%E9%80%9AGeminiPro%E6%95%99%E7%A8%8B.html"
        val htmlBytes = "<html><body>测试</body></html>".toByteArray(Charsets.UTF_8)

        val resp = E2eeTransportInterceptor.buildDecryptedResponse(
            original = originalReq,
            protocol = Protocol.HTTP_2,
            statusCode = 200,
            headerEntries = listOf(
                "Content-Type" to "text/html; charset=utf-8",
                "Content-Disposition" to legacyDisposition,
                "ETag" to "\"abc123\""
            ),
            respBodyBytes = htmlBytes,
            fallbackMediaType = "application/octet-stream".toMediaType()
        )

        resp.use {
            assertEquals(200, it.code)
            assertEquals(legacyDisposition, it.header("Content-Disposition"))
            assertEquals("\"abc123\"", it.header("ETag"))
            assertEquals("text/html; charset=utf-8", it.header("Content-Type"))
            assertArrayEquals(htmlBytes, it.body?.bytes())
        }
    }

    @Test
    fun buildDecryptedResponse_sanitizesControlCharsInvalidHeaderNamesAndMalformedContentType() {
        val originalReq = Request.Builder()
            .url("https://r-2b6ce1ef.hk2.multigravity.app/api/v1/files/raw")
            .build()
        val fallback = "application/octet-stream".toMediaType()

        val resp = E2eeTransportInterceptor.buildDecryptedResponse(
            original = originalReq,
            protocol = Protocol.HTTP_1_0,
            statusCode = 200,
            headerEntries = listOf(
                "" to "ignored",
                "Bad Header Name" to "ignored",
                "中文头" to "ignored",
                "X-Test-Header" to "ok\r\nInjected: bad\u0000value",
                "Content-Type" to "not-a-valid-mime-type"
            ),
            respBodyBytes = "hello".toByteArray(Charsets.UTF_8),
            fallbackMediaType = fallback
        )

        resp.use {
            assertEquals(Protocol.HTTP_1_1, it.protocol)
            assertNull(it.header("Bad Header Name"))
            assertEquals("okInjected: badvalue", it.header("X-Test-Header"))
            assertEquals(fallback, it.body?.contentType())
            assertEquals("hello", it.body?.string())
        }
    }

    @Test
    fun inflateRaw_wrapsCorruptDeflateInIOException() {
        val corrupt = byteArrayOf(0x78, 0x01, 0xFF.toByte(), 0xFF.toByte(), 0x00, 0x11, 0x22)
        try {
            E2eeCrypto.inflateRaw(corrupt)
            fail("Expected IOException for corrupt raw-deflate payload")
        } catch (_: IOException) {
            // Expected: DataFormatException must be wrapped as IOException for OkHttp interceptors.
        }
    }

    @Test
    fun byteArraySliceResponseBody_readsExactSliceWithoutLeadingOrTrailingBytes() {
        val backing = byteArrayOf(0x01, 0x00, 0x00, 0x00, 0x02, '{'.code.toByte(), '}'.code.toByte(), 'H'.code.toByte(), 'I'.code.toByte(), '!'.code.toByte())
        val body = E2eeTransportInterceptor.Companion.ByteArraySliceResponseBody(
            mediaType = "text/plain".toMediaType(),
            bytes = backing,
            offset = 7,
            length = 3
        )
        body.use {
            assertEquals(3L, it.contentLength())
            assertEquals("HI!", it.string())
        }
    }

    @Test
    fun inflateBin2ToTempFileRaw_streamsMetaAndBodyAndCleansTempFileOnClose() {
        val metaBytes = """{"s":200,"h":{"Content-Type":"application/octet-stream"}}""".toByteArray(Charsets.UTF_8)
        // > 3x the 16 KiB inflate buffer so header, meta, and body span multiple inflate iterations
        val payload = ByteArray(96 * 1024 + 513) { ((it * 31 + 7) and 0xFF).toByte() }
        val unpacked = ByteArray(4 + metaBytes.size + payload.size)
        unpacked[0] = ((metaBytes.size ushr 24) and 0xFF).toByte()
        unpacked[1] = ((metaBytes.size ushr 16) and 0xFF).toByte()
        unpacked[2] = ((metaBytes.size ushr 8) and 0xFF).toByte()
        unpacked[3] = (metaBytes.size and 0xFF).toByte()
        System.arraycopy(metaBytes, 0, unpacked, 4, metaBytes.size)
        System.arraycopy(payload, 0, unpacked, 4 + metaBytes.size, payload.size)

        val deflater = java.util.zip.Deflater(java.util.zip.Deflater.DEFAULT_COMPRESSION, true)
        val compressedOut = java.io.ByteArrayOutputStream()
        try {
            deflater.setInput(unpacked)
            deflater.finish()
            val tmp = ByteArray(8192)
            while (!deflater.finished()) {
                val n = deflater.deflate(tmp)
                if (n > 0) compressedOut.write(tmp, 0, n)
            }
        } finally {
            deflater.end()
        }
        val compressed = compressedOut.toByteArray()
        val cacheDir = File(System.getProperty("java.io.tmpdir"))

        val streamed = E2eeTransportInterceptor.inflateBin2ToTempFileRaw(
            data = compressed,
            offset = 0,
            length = compressed.size,
            cacheDir = cacheDir
        )
        assertArrayEquals(metaBytes, streamed.metaBytes)
        assertEquals(payload.size.toLong(), streamed.bodyLength)
        assertTrue(streamed.bodyFile.exists())

        val responseBody = E2eeTransportInterceptor.Companion.TempFileResponseBody(
            mediaType = "application/octet-stream".toMediaType(),
            file = streamed.bodyFile,
            length = streamed.bodyLength
        )
        val readBack = responseBody.use { it.bytes() }
        assertArrayEquals(payload, readBack)
        assertTrue("TempFileResponseBody must delete temp file on close", !streamed.bodyFile.exists())
    }

    @Test
    fun attachmentRules_parseBlockRecognizesLocalizedAndStructuralHeaders() {
        val samples = listOf(
            AttachmentRules.BLOCK_HEADER,
            "📎 Attachments (uploaded locally, ready to read):",
            "📎 Вложения (загружены локально, готовы к чтению):",
            "📎 添付ファイル（ローカルにアップロード済み・読み取り可能）：",
            "📎 Priponke (naloženo lokalno):"
        )
        for (hdr in samples) {
            val raw = "Check this\n\n$hdr\n- /tmp/0123456789abcdef-Запись_20261217.m4a (m4a, 42 KB)"
            assertTrue("hasAttachmentBlock failed for $hdr", AttachmentRules.hasAttachmentBlock(raw))
            val (body, files) = AttachmentRules.parseBlock(raw)
            assertEquals("Check this", body)
            assertEquals(1, files.size)
            assertEquals("Запись_20261217.m4a", files[0].name)
            assertEquals("m4a", files[0].ext)
            assertEquals("42 KB", files[0].sizeLabel)
        }
    }

    @Test
    fun routeFailover_doesNotChainSecondTimeoutOnRawFileReadTimeout() {
        val rawFileReq = Request.Builder()
            .url("https://r-2b6ce1ef.hk1.multigravity.app/api/v1/files/raw?uri=final_step_6.png")
            .get()
            .build()
        val normalGetReq = Request.Builder()
            .url("https://r-2b6ce1ef.hk1.multigravity.app/api/v1/gateway/status")
            .get()
            .build()

        val readTimeout = java.net.SocketTimeoutException("timeout")
        val connectTimeout = java.net.SocketTimeoutException("failed to connect to r-2b6ce1ef.hk1.multigravity.app")
        val connectErr = java.net.ConnectException("Connection refused")

        assertFalse(
            "Raw file read timeout must surface immediately instead of chaining failover",
            RouteFailoverInterceptor.canSafelyFailover(rawFileReq, readTimeout)
        )
        assertTrue(
            "Raw file connect timeout may still fail over immediately",
            RouteFailoverInterceptor.canSafelyFailover(rawFileReq, connectTimeout)
        )
        assertTrue(
            "Raw file ConnectException may still fail over immediately",
            RouteFailoverInterceptor.canSafelyFailover(rawFileReq, connectErr)
        )
        assertTrue(
            "Short GET API requests keep read-timeout failover",
            RouteFailoverInterceptor.canSafelyFailover(normalGetReq, readTimeout)
        )
    }

    @Test
    fun e2eeCrypto_tracksDecryptRateLimitCooldownAndWsAuthCloseReasons() {
        E2eeCrypto.clearDecryptRateLimits()
        try {
            assertEquals(60L, E2eeCrypto.parseRetryAfterSeconds(null))
            assertEquals(60L, E2eeCrypto.parseRetryAfterSeconds("invalid"))
            assertEquals(42L, E2eeCrypto.parseRetryAfterSeconds("42"))
            assertEquals(120L, E2eeCrypto.parseRetryAfterSeconds("999"))

            assertTrue(E2eeCrypto.isDecryptRateLimitedResponse(429, "e2ee_decrypt_rate_limited", null))
            assertTrue(E2eeCrypto.isDecryptRateLimitedResponse(429, null, """{"error":"e2ee_decrypt_rate_limited"}"""))
            assertFalse(E2eeCrypto.isDecryptRateLimitedResponse(429, "tunnel_busy", null))
            assertFalse(E2eeCrypto.isDecryptRateLimitedResponse(401, "e2ee_decrypt_rate_limited", null))

            assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(1008, "e2ee_open_decrypt_failed"))
            assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(1008, "e2ee_decrypt_failed"))
            assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(1008, "device_revoked"))
            assertTrue(E2eeCrypto.isWsE2eeAuthCloseReason(4001, ""))
            assertFalse(E2eeCrypto.isWsE2eeAuthCloseReason(1008, "e2ee_replay_clock_skew:1700000000000"))
            assertFalse(E2eeCrypto.isWsE2eeAuthCloseReason(1000, "e2ee_open_decrypt_failed"))

            val t0 = 1_000_000L
            E2eeCrypto.recordDecryptRateLimit("r-deadbeef.tw2.multigravity.app", "dev-1", 45L, nowMs = t0)
            assertEquals(45_000L, E2eeCrypto.remainingDecryptRateLimitMs("r-deadbeef.tw2.multigravity.app", "dev-1", nowMs = t0))
            assertEquals(15_000L, E2eeCrypto.remainingDecryptRateLimitMs("r-deadbeef.tw2.multigravity.app", "dev-1", nowMs = t0 + 30_000L))
            assertEquals(0L, E2eeCrypto.remainingDecryptRateLimitMs("r-deadbeef.tw2.multigravity.app", "dev-2", nowMs = t0))
            assertEquals(0L, E2eeCrypto.remainingDecryptRateLimitMs("r-deadbeef.tw2.multigravity.app", "dev-1", nowMs = t0 + 45_000L))

            val synthReq = Request.Builder().url("https://r-deadbeef.tw2.multigravity.app/api/v1/conversations").build()
            val synthResp = E2eeCrypto.buildSyntheticDecryptRateLimitResponse(synthReq, 24_200L)
            assertEquals(429, synthResp.code)
            assertEquals("e2ee_decrypt_rate_limited", synthResp.header("X-Mgy-Error"))
            assertEquals("25", synthResp.header("Retry-After"))
            synthResp.close()

            E2eeCrypto.recordDecryptRateLimit("r-deadbeef.tw2.multigravity.app", "dev-1", 60L, nowMs = t0)
            E2eeCrypto.resetForGatewaySwitch(emptyList())
            assertEquals(0L, E2eeCrypto.remainingDecryptRateLimitMs("r-deadbeef.tw2.multigravity.app", "dev-1", nowMs = t0))
        } finally {
            E2eeCrypto.clearDecryptRateLimits()
        }
    }

    @Test
    fun readAndDecryptOuterResponse_propagatesTransportStreamResetAndTimeoutVerbatim() {
        val key = ByteArray(32) { (it * 13 + 5).toByte() }
        val aad = E2eeCrypto.frameAad("dev-stream-reset", "s2c")
        val outerReq = Request.Builder()
            .url("https://r-deadbeef.hk1.multigravity.app/api/v1/e2ee/rpc")
            .build()

        fun buildFailingResponse(error: IOException): Response {
            val failingBody = object : ResponseBody() {
                override fun contentType(): MediaType = "application/octet-stream".toMediaType()
                override fun contentLength(): Long = 10L * 1024L * 1024L
                override fun source(): BufferedSource = object : Source {
                    override fun read(sink: Buffer, byteCount: Long): Long = throw error
                    override fun timeout(): Timeout = Timeout.NONE
                    override fun close() = Unit
                }.buffer()
            }
            return Response.Builder()
                .request(outerReq)
                .protocol(Protocol.HTTP_2)
                .code(200)
                .message("OK")
                .body(failingBody)
                .build()
        }

        // 1. HTTP/2 StreamResetException must NOT be mislabeled as "E2EE response decrypt failed"
        try {
            E2eeTransportInterceptor.readAndDecryptOuterResponse(
                outerResp = buildFailingResponse(StreamResetException(ErrorCode.INTERNAL_ERROR)),
                key = key,
                aad = aad,
                downloadProgressTag = E2eeDownloadProgressTag { _, _, _ -> }
            )
            fail("Expected StreamResetException")
        } catch (e: StreamResetException) {
            assertEquals(ErrorCode.INTERNAL_ERROR, e.errorCode)
            assertFalse(
                "Transport reset must not be wrapped as decrypt failure: ${e.message}",
                e.message.orEmpty().contains("decrypt failed", ignoreCase = true)
            )
        }

        // 2. SocketTimeoutException must propagate verbatim so RouteFailoverInterceptor recognizes read timeouts
        try {
            E2eeTransportInterceptor.readAndDecryptOuterResponse(
                outerResp = buildFailingResponse(java.net.SocketTimeoutException("timeout")),
                key = key,
                aad = aad
            )
            fail("Expected SocketTimeoutException")
        } catch (e: java.net.SocketTimeoutException) {
            assertEquals("timeout", e.message)
        }

        // 3. Corrupted ciphertext after a complete body read must still report "E2EE response decrypt failed"
        val corruptResp = Response.Builder()
            .request(outerReq)
            .protocol(Protocol.HTTP_2)
            .code(200)
            .message("OK")
            .body(ByteArray(64) { 0x5A }.toResponseBody("application/octet-stream".toMediaType()))
            .build()
        try {
            E2eeTransportInterceptor.readAndDecryptOuterResponse(corruptResp, key, aad)
            fail("Expected IOException for corrupt ciphertext")
        } catch (e: IOException) {
            assertTrue(
                "Genuine decrypt error should keep decrypt prefix, got: ${e.message}",
                e.message.orEmpty().startsWith("E2EE response decrypt failed:")
            )
        }

        // 4. Valid encrypted payload emits monotonic progress (0..0.95) and decrypts identically
        val plaintext = ByteArray(192 * 1024 + 91) { ((it * 17 + 3) and 0xFF).toByte() }
        val cipherFrame = E2eeCrypto.encrypt(key, plaintext, aad)
        val okResp = Response.Builder()
            .request(outerReq)
            .protocol(Protocol.HTTP_2)
            .code(200)
            .message("OK")
            .body(cipherFrame.toResponseBody("application/octet-stream".toMediaType()))
            .build()
        val progressEvents = mutableListOf<Float>()
        val decrypted = E2eeTransportInterceptor.readAndDecryptOuterResponse(
            outerResp = okResp,
            key = key,
            aad = aad,
            downloadProgressTag = E2eeDownloadProgressTag { p, _, _ -> progressEvents.add(p) }
        )
        assertArrayEquals(plaintext, decrypted)
        assertTrue("Expected download progress callbacks", progressEvents.isNotEmpty())
        assertTrue("Progress must stay <= 0.95f during wire read", progressEvents.all { it in 0f..0.95f })
        assertTrue("Final wire progress should reach 0.95f", progressEvents.last() >= 0.94f)
    }

    @Test
    fun e2eeCrypto_classifiesTransient429AndPacesLegacyRelayBursts() {
        E2eeCrypto.relayBurstPacer.clearAll()
        try {
            assertEquals(
                E2eeCrypto.OuterTransientRateLimitKind.RELAY_BACKPRESSURE,
                E2eeCrypto.classifyOuterTransientRateLimit(429, null, """{"error":"tunnel_rate_limited"}""")
            )
            assertEquals(
                E2eeCrypto.OuterTransientRateLimitKind.RELAY_BACKPRESSURE,
                E2eeCrypto.classifyOuterTransientRateLimit(429, null, """{"error":"tunnel_ip_busy"}""")
            )
            assertEquals(
                E2eeCrypto.OuterTransientRateLimitKind.RELAY_BACKPRESSURE,
                E2eeCrypto.classifyOuterTransientRateLimit(429, null, """{"error":"tunnel_busy"}""")
            )
            assertEquals(
                E2eeCrypto.OuterTransientRateLimitKind.GATEWAY_RPC_BUSY,
                E2eeCrypto.classifyOuterTransientRateLimit(429, "e2ee_rpc_busy", """{"error":"e2ee_rpc_busy"}""")
            )
            assertNull(E2eeCrypto.classifyOuterTransientRateLimit(429, "e2ee_decrypt_rate_limited", """{"error":"e2ee_decrypt_rate_limited"}"""))
            assertNull(E2eeCrypto.classifyOuterTransientRateLimit(429, null, """{"error":"tunnel_quota_exceeded"}"""))
            assertNull(E2eeCrypto.classifyOuterTransientRateLimit(429, null, """{"error":"custom_app_limit"}"""))
            assertNull(E2eeCrypto.classifyOuterTransientRateLimit(503, null, """{"error":"tunnel_rate_limited"}"""))

            // Idempotency guard: GET/HEAD/safe RPCs may retry e2ee_rpc_busy; raw mutating POSTs may not.
            val getReq = Request.Builder().url("https://mgy.example.com/gateway/dev-preview/5173/src/api/company.ts").get().build()
            val mutatingPost = Request.Builder()
                .url("https://mgy.example.com/gateway/dev-preview/5173/api/orders")
                .post("{}".toRequestBody("application/json".toMediaType()))
                .build()
            assertTrue(E2eeCrypto.isIdempotentForTransientRetry(getReq))
            assertFalse(E2eeCrypto.isIdempotentForTransientRetry(mutatingPost))

            // Backoff progression respects Retry-After > 1 and clamps at 2500ms.
            assertEquals(220L, E2eeCrypto.transientRateLimitBackoffMs(attempt = 0, retryAfterHeader = "1", jitterUnit = 0.0))
            assertEquals(2000L, E2eeCrypto.transientRateLimitBackoffMs(attempt = 0, retryAfterHeader = "2", jitterUnit = 0.0))
            assertEquals(2500L, E2eeCrypto.transientRateLimitBackoffMs(attempt = 3, retryAfterHeader = "60", jitterUnit = 1.0))

            // Adaptive burst pacer: zero delay when idle, monotonically spaced slots after throttle, auto-clears on expiry.
            val host = "mgy.fjiabinc.icu"
            val t0 = 5_000_000L
            assertEquals(0L, E2eeCrypto.relayBurstPacer.reserveDelayMs(host, nowMs = t0))
            E2eeCrypto.relayBurstPacer.recordThrottle(host, nowMs = t0)
            val d1 = E2eeCrypto.relayBurstPacer.reserveDelayMs(host, nowMs = t0)
            val d2 = E2eeCrypto.relayBurstPacer.reserveDelayMs(host, nowMs = t0)
            val d3 = E2eeCrypto.relayBurstPacer.reserveDelayMs(host, nowMs = t0)
            assertEquals(E2eeCrypto.RelayBurstPacer.INITIAL_PAUSE_MS, d1)
            assertEquals(d1 + E2eeCrypto.RelayBurstPacer.SLOT_INTERVAL_MS, d2)
            assertEquals(d2 + E2eeCrypto.RelayBurstPacer.SLOT_INTERVAL_MS, d3)
            assertEquals(0L, E2eeCrypto.relayBurstPacer.reserveDelayMs(host, nowMs = t0 + E2eeCrypto.RelayBurstPacer.PACING_WINDOW_MS + 1L))

            // LAN hosts are never paced.
            E2eeCrypto.relayBurstPacer.recordThrottle("192.168.1.59", nowMs = t0)
            assertEquals(0L, E2eeCrypto.relayBurstPacer.reserveDelayMs("192.168.1.59", nowMs = t0))
        } finally {
            E2eeCrypto.relayBurstPacer.clearAll()
        }
    }

    @Test
    fun loopbackProxy_extractsSafeDiagnosticErrorCodeOnly() {
        assertEquals(
            "tunnel_rate_limited",
            DesktopWorkbenchLoopbackProxy.extractSafeDiagnosticErrorCode(null, """{"error":"tunnel_rate_limited"}""")
        )
        assertEquals(
            "e2ee_rpc_busy",
            DesktopWorkbenchLoopbackProxy.extractSafeDiagnosticErrorCode("e2ee_rpc_busy", """{"error":"ignored"}""")
        )
        assertNull(
            DesktopWorkbenchLoopbackProxy.extractSafeDiagnosticErrorCode("bad\r\nheader", """{"error":"contains spaces & secrets"}""")
        )
    }
}
