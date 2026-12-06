package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DocumentPreviewSafetyTest {

    @Test
    fun `computeSafePdfBitmapSize handles standard A4 and highRes cleanly`() {
        val std = computeSafePdfBitmapSize(pageWidth = 595, pageHeight = 842, highRes = false)
        assertNotNull(std)
        val (w, h) = std!!
        assertTrue("width $w should stay in safe bounds", w in 320..1800)
        assertTrue("height $h should preserve portrait aspect", h > w && h <= MAX_PDF_BITMAP_DIMENSION_PX)
        assertTrue("pixels should stay under cap", w.toLong() * h.toLong() <= MAX_PDF_BITMAP_PIXELS)

        val hi = computeSafePdfBitmapSize(pageWidth = 595, pageHeight = 842, highRes = true)
        assertNotNull(hi)
        assertTrue(hi!!.first >= w)
        assertTrue(hi.second <= MAX_PDF_BITMAP_DIMENSION_PX)
        assertTrue(hi.first.toLong() * hi.second.toLong() <= MAX_PDF_BITMAP_PIXELS)
    }

    @Test
    fun `computeSafePdfBitmapSize caps ultra-tall single-page PDFs to avoid RecordingCanvas crash`() {
        val tall = computeSafePdfBitmapSize(pageWidth = 600, pageHeight = 18000, highRes = true)
        assertNotNull(tall)
        val (w, h) = tall!!
        assertTrue("height $h must not exceed $MAX_PDF_BITMAP_DIMENSION_PX", h <= MAX_PDF_BITMAP_DIMENSION_PX)
        assertTrue("width $w must stay positive", w >= 1)
        assertTrue("total pixels must stay under cap", w.toLong() * h.toLong() <= MAX_PDF_BITMAP_PIXELS)
    }

    @Test
    fun `computeSafePdfBitmapSize rejects invalid zero or negative dimensions`() {
        assertNull(computeSafePdfBitmapSize(0, 842, false))
        assertNull(computeSafePdfBitmapSize(595, 0, true))
        assertNull(computeSafePdfBitmapSize(-10, 500, false))
    }

    @Test
    fun `buildSafeTextPreviewChunks groups lines and splits huge single-line minified files`() {
        val hugeLine = "A".repeat(5000)
        val chunks = buildSafeTextPreviewChunks(
            lines = sequenceOf("line1", hugeLine, "line3"),
            maxSingleLineChars = 2048,
            maxLinesPerChunk = 40,
            maxCharsPerChunk = 4096
        )
        assertTrue("huge single line must be split into multiple bounded chunks", chunks.size >= 2)
        for (chunk in chunks) {
            for (seg in chunk.split('\n')) {
                assertTrue("segment length ${seg.length} must stay <= 2048", seg.length <= 2048)
            }
        }
        val reconstructed = chunks.joinToString("").replace("\n", "")
        assertEquals("line1" + hugeLine + "line3", reconstructed)
    }

    @Test
    fun `buildSafeTextPreviewChunks appends truncation notice when exceeding byte cap`() {
        val lines = generateSequence(0) { it + 1 }.map { "row-$it-" + "x".repeat(100) }.take(200)
        val chunks = buildSafeTextPreviewChunks(
            lines = lines,
            maxPreviewBytes = 4096L,
            truncatedNotice = "[TRUNCATED]"
        )
        assertTrue(chunks.last().endsWith("[TRUNCATED]"))
    }
}
