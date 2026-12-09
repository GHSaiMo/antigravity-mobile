package com.antigravity.mobile

import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.PairingInfo
import com.antigravity.mobile.data.service.AppUpdateParser
import com.antigravity.mobile.data.service.ErrorCategory
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.components.KaTeXRenderEngine
import com.antigravity.mobile.ui.util.VoiceCallManager
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.security.GeneralSecurityException
import java.util.concurrent.ConcurrentHashMap
import javax.crypto.AEADBadTagException

class Phase2AuditFixesTest {

    /**
     * Simulates `android.net.Uri.decode(s)` (RFC 3986 percent-decoding without converting `+` to space),
     * matching what `androidx.navigation.NavDeepLink.getMatchingPathArguments` performs on route args.
     */
    private fun rfc3986Decode(input: String): String {
        val out = ByteArrayOutputStream(input.length)
        var i = 0
        while (i < input.length) {
            val c = input[i]
            if (c == '%' && i + 2 < input.length) {
                val hi = Character.digit(input[i + 1], 16)
                val lo = Character.digit(input[i + 2], 16)
                if (hi >= 0 && lo >= 0) {
                    out.write((hi shl 4) or lo)
                    i += 3
                    continue
                }
            }
            out.write(c.code)
            i++
        }
        return out.toString(Charsets.UTF_8.name())
    }

    @Test
    fun chatRouteEncodingPreservesPercentPlusSlashAndSpecialTitlesWithoutDoubleDecoding() {
        val trickyTitles = listOf(
            "100% done",
            "Q1+Q2 / roadmap #1?x=1&y=2",
            "literal %25 and %ZZ and trailing %",
            "null",
            "中文 标题 + 50% 完成"
        )
        for (title in trickyTitles) {
            val encoded = encodeChatRouteSegment(title)
            assertFalse("Encoded segment must not contain raw '+': $encoded", encoded.contains('+'))
            assertFalse("Encoded segment must not contain raw '/': $encoded", encoded.contains('/'))
            assertEquals(title, rfc3986Decode(encoded))

            val route = buildChatRoute(
                cascadeId = "cid-1",
                title = title,
                isNew = false,
                isUnread = false,
                statusName = ConversationStatus.RUNNING.name
            )
            assertTrue(route.startsWith("chat/cid-1/"))
            assertTrue(route.contains("status=RUNNING"))
            val titlePart = route.substringAfter("chat/cid-1/").substringBefore('?')
            assertEquals(title, rfc3986Decode(titlePart))
        }

        // Empty titles encode as a non-empty single space segment so NavDeepLink path matching succeeds.
        val emptyEncoded = encodeChatRouteSegment("")
        assertEquals("%20", emptyEncoded)
        assertEquals(" ", rfc3986Decode(emptyEncoded))
    }

    @Test
    fun pairingInfoDecodeToleratesMalformedPercentEscapes() {
        val malformed = "agy://pair?code=abc123&host=192.168.1.10&port=58900&os=darwin%ZZ%2"
        val info = PairingInfo.parseFromUri(malformed)
        assertNotNull(info)
        info!!
        assertEquals("192.168.1.10", info.host)
        assertEquals(58900, info.port)
        assertEquals("abc123", info.code)
        assertEquals("darwin%ZZ%2", info.os)
    }

    @Test
    fun singleFlightCompletesWaiterWithFallbackWhenLeaderCancels() = runBlocking {
        val inFlight = ConcurrentHashMap<String, CompletableDeferred<String>>()
        val leaderEntered = CompletableDeferred<Unit>()
        val blockLeader = CompletableDeferred<Unit>()

        val leaderJob = async(Dispatchers.Default) {
            KaTeXRenderEngine.runSingleFlight(
                inFlight = inFlight,
                key = "formula-1",
                fallbackOnCancel = "fallback"
            ) {
                leaderEntered.complete(Unit)
                blockLeader.await()
                "rendered"
            }
        }

        leaderEntered.await()

        val waiterJob = async(Dispatchers.Default) {
            KaTeXRenderEngine.runSingleFlight(
                inFlight = inFlight,
                key = "formula-1",
                fallbackOnCancel = "fallback"
            ) {
                "should-not-run"
            }
        }

        // Cancel leader while waiter is suspended on the shared deferred; waiter must NOT deadlock.
        leaderJob.cancelAndJoin()
        val waiterResult = withTimeout(2_000L) { waiterJob.await() }
        assertEquals("fallback", waiterResult)
        assertTrue("inFlight map must be cleaned up after leader cancellation", inFlight.isEmpty())

        // Subsequent render for the same key succeeds cleanly.
        val nextResult = KaTeXRenderEngine.runSingleFlight(
            inFlight = inFlight,
            key = "formula-1",
            fallbackOnCancel = "fallback"
        ) {
            "fresh-render"
        }
        assertEquals("fresh-render", nextResult)
        assertTrue(inFlight.isEmpty())
    }

    @Test
    fun appUpdateParserComparesSemVerPreReleaseIdentifiersNumerically() {
        assertTrue(AppUpdateParser.isNewerVersion("1.5.0-beta.10", "1.5.0-beta.2"))
        assertFalse(AppUpdateParser.isNewerVersion("1.5.0-beta.2", "1.5.0-beta.10"))
        assertTrue(AppUpdateParser.isNewerVersion("1.5.0-rc.1", "1.5.0-beta.99"))
        assertTrue(AppUpdateParser.isNewerVersion("1.5.0", "1.5.0-beta.10"))
        assertFalse(AppUpdateParser.isNewerVersion("1.5.0-beta.10", "1.5.0"))
        assertTrue(AppUpdateParser.isNewerVersion("1.5.0-alpha.beta", "1.5.0-alpha.1"))
        assertFalse(AppUpdateParser.isNewerVersion("1.5.0-alpha.1", "1.5.0-alpha.beta"))
        assertTrue(AppUpdateParser.isNewerVersion("1.5.0-alpha.1.0", "1.5.0-alpha.1"))
    }

    @Test
    fun errorDiagnosticsRecognizesE2eeReplayClockSkewAsKnownInfraError() {
        val req = Request.Builder().url("https://example.invalid/api/test").build()
        val resp = Response.Builder()
            .request(req)
            .protocol(Protocol.HTTP_1_1)
            .code(401)
            .message("Unauthorized")
            .header("X-Mgy-Error", "e2ee_replay_clock_skew")
            .body("""{"error":"e2ee_replay_clock_skew","message":"clock skew detected"}""".toResponseBody("application/json".toMediaType()))
            .build()

        val (code, detail) = ErrorDiagnostics.extractResponseSummary(resp)
        assertEquals("e2ee_replay_clock_skew", code)
        val guide = ErrorDiagnostics.diagnose(401, code, detail)
        assertEquals(ErrorCategory.AUTH_EXPIRED, guide.category)
        assertTrue(ErrorDiagnostics.diagnose("HTTP 401 e2ee_replay_clock_skew").category == ErrorCategory.AUTH_EXPIRED)
    }

    @Test
    fun preferencesManagerOnlyClassifiesCryptoAndKeystoreFailuresAsCorruption() {
        assertTrue(PreferencesManager.isKeystoreOrAeadCorruption(AEADBadTagException("tag mismatch")))
        assertTrue(PreferencesManager.isKeystoreOrAeadCorruption(GeneralSecurityException("keystore invalid")))
        assertTrue(
            PreferencesManager.isKeystoreOrAeadCorruption(
                RuntimeException("wrapper", IllegalStateException("mid", AEADBadTagException("corrupt")))
            )
        )
        assertFalse(PreferencesManager.isKeystoreOrAeadCorruption(IOException("disk busy")))
        assertFalse(PreferencesManager.isKeystoreOrAeadCorruption(IllegalStateException("transient")))
        assertFalse(PreferencesManager.isKeystoreOrAeadCorruption(OutOfMemoryError("oom")))
    }

    @Test
    fun voiceCallProtobufParserRejectsIntAndLongOverflowLengthsWithoutThrowing() {
        // Valid field 1 (tag = (1 << 3) | 2 = 0x0A), len = 5, "hello"
        val valid = byteArrayOf(0x0A, 0x05, 'h'.code.toByte(), 'e'.code.toByte(), 'l'.code.toByte(), 'l'.code.toByte(), 'o'.code.toByte())
        assertEquals("hello", VoiceCallManager.extractFirstStringField(valid))

        // Signed-Int overflow: tag 0x0A, varint len = Int.MAX_VALUE (0x7FFF_FFFF -> FF FF FF FF 07)
        val intMaxOverflow = byteArrayOf(
            0x0A,
            0xFF.toByte(), 0xFF.toByte(), 0xFF.toByte(), 0xFF.toByte(), 0x07,
            'a'.code.toByte()
        )
        assertNull(VoiceCallManager.extractFirstStringField(intMaxOverflow))

        // 64-bit wraparound: tag 0x0A, varint len = 0x1_0000_0000L (80 80 80 80 10) which truncates to 0 on .toInt()
        val longWrapOverflow = byteArrayOf(
            0x0A,
            0x80.toByte(), 0x80.toByte(), 0x80.toByte(), 0x80.toByte(), 0x10,
            'a'.code.toByte()
        )
        assertNull(VoiceCallManager.extractFirstStringField(longWrapOverflow))
    }
}
