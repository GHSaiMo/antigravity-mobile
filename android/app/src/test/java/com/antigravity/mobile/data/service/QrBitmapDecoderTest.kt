package com.antigravity.mobile.data.service

import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class QrBitmapDecoderTest {

    private val samplePairingUri =
        "agy://pair?host=r-a1b2c3d4.multigravity.app&port=443&code=0123456789abcdef0123456789abcdef&ssl=1&pk=ABCDEF1234567890"

    private fun renderQrPixels(
        content: String,
        size: Int,
        darkColor: Int = 0xFF000000.toInt(),
        lightColor: Int = 0xFFFFFFFF.toInt(),
        margin: Int = 4
    ): IntArray {
        val hints = mapOf(
            EncodeHintType.MARGIN to margin,
            EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.M,
            EncodeHintType.CHARACTER_SET to "UTF-8"
        )
        val matrix = QRCodeWriter().encode(content, BarcodeFormat.QR_CODE, size, size, hints)
        val pixels = IntArray(size * size)
        for (y in 0 until size) {
            val rowOffset = y * size
            for (x in 0 until size) {
                pixels[rowOffset + x] = if (matrix[x, y]) darkColor else lightColor
            }
        }
        return pixels
    }

    private fun blit(
        canvas: IntArray,
        canvasW: Int,
        src: IntArray,
        srcW: Int,
        srcH: Int,
        dstX: Int,
        dstY: Int
    ) {
        for (y in 0 until srcH) {
            System.arraycopy(src, y * srcW, canvas, (dstY + y) * canvasW + dstX, srcW)
        }
    }

    @Test
    fun decodesStandardPairingQr() {
        val size = 512
        val pixels = renderQrPixels(samplePairingUri, size)
        val outcome = QrBitmapDecoder.decodePixels(pixels, size, size)
        assertTrue("Expected Detected, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        val payloads = (outcome as QrImageDecodeOutcome.Detected).payloads
        assertEquals(samplePairingUri, payloads.first())
    }

    @Test
    fun decodesDarkModeInvertedTerminalQr() {
        val size = 512
        // White modules on pure black terminal background
        val pixels = renderQrPixels(
            content = samplePairingUri,
            size = size,
            darkColor = 0xFFFFFFFF.toInt(),
            lightColor = 0xFF000000.toInt()
        )
        val outcome = QrBitmapDecoder.decodePixels(pixels, size, size)
        assertTrue("Expected Detected for inverted QR, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        assertEquals(samplePairingUri, (outcome as QrImageDecodeOutcome.Detected).payloads.first())
    }

    @Test
    fun decodesLowContrastDarkTerminalThemeQr() {
        val size = 512
        // TokyoNight / Dracula style muted slate-blue foreground on dark navy background
        val pixels = renderQrPixels(
            content = samplePairingUri,
            size = size,
            darkColor = 0xFFA9B1D6.toInt(),
            lightColor = 0xFF1A1B26.toInt()
        )
        val outcome = QrBitmapDecoder.decodePixels(pixels, size, size)
        assertTrue("Expected Detected for low-contrast dark theme QR, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        assertEquals(samplePairingUri, (outcome as QrImageDecodeOutcome.Detected).payloads.first())
    }

    @Test
    fun decodesTallPhoneScreenshotWithSmallDarkQrNearBottom() {
        val canvasW = 1080
        val canvasH = 2400
        val canvas = IntArray(canvasW * canvasH) { 0xFF12131A.toInt() }
        // Simulate terminal text bars across upper screenshot
        for (row in 120 until 1500 step 40) {
            for (x in 60 until 980) {
                canvas[row * canvasW + x] = 0xFF4C566A.toInt()
            }
        }
        val qrSize = 360
        val qrPixels = renderQrPixels(
            content = samplePairingUri,
            size = qrSize,
            darkColor = 0xFFE5E9F0.toInt(),
            lightColor = 0xFF12131A.toInt()
        )
        blit(canvas, canvasW, qrPixels, qrSize, qrSize, dstX = 360, dstY = 1780)

        val outcome = QrBitmapDecoder.decodePixels(canvas, canvasW, canvasH)
        assertTrue("Expected Detected in tall screenshot, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        assertEquals(samplePairingUri, (outcome as QrImageDecodeOutcome.Detected).payloads.first())
    }

    @Test
    fun prioritizesPairingQrWhenMultipleQrCodesPresent() {
        val canvasW = 900
        val canvasH = 450
        val canvas = IntArray(canvasW * canvasH) { 0xFFFFFFFF.toInt() }

        val otherQr = renderQrPixels("https://example.com/not-pairing", 360)
        val pairQr = renderQrPixels(samplePairingUri, 360)
        blit(canvas, canvasW, otherQr, 360, 360, dstX = 40, dstY = 45)
        blit(canvas, canvasW, pairQr, 360, 360, dstX = 480, dstY = 45)

        val outcome = QrBitmapDecoder.decodePixels(canvas, canvasW, canvasH)
        assertTrue("Expected Detected, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        val payloads = (outcome as QrImageDecodeOutcome.Detected).payloads
        assertEquals(
            "Multigravity pairing URI must be prioritized ahead of unrelated QR codes",
            samplePairingUri,
            payloads.first()
        )
    }

    @Test
    fun returnsNonPairingQrPayloadForValidationUpstream() {
        val size = 360
        val pixels = renderQrPixels("https://example.com/hello", size)
        val outcome = QrBitmapDecoder.decodePixels(pixels, size, size)
        assertTrue("Expected Detected, got $outcome", outcome is QrImageDecodeOutcome.Detected)
        assertEquals("https://example.com/hello", (outcome as QrImageDecodeOutcome.Detected).payloads.first())
    }

    @Test
    fun returnsNoQrCodeFoundForBlankImage() {
        val pixels = IntArray(400 * 400) { 0xFF20222A.toInt() }
        val outcome = QrBitmapDecoder.decodePixels(pixels, 400, 400)
        assertEquals(QrImageDecodeOutcome.NoQrCodeFound, outcome)
    }

    @Test
    fun returnsUnreadableImageForInvalidDimensions() {
        assertEquals(QrImageDecodeOutcome.UnreadableImage, QrBitmapDecoder.decodePixels(IntArray(0), 0, 0))
        assertEquals(QrImageDecodeOutcome.UnreadableImage, QrBitmapDecoder.decodePixels(IntArray(10), 100, 100))
    }
}
