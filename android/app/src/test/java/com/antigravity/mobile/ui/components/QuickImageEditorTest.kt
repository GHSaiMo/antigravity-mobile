package com.antigravity.mobile.ui.components

import androidx.compose.ui.geometry.Offset
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class QuickImageEditorTest {

    @Test
    fun normalizedCropRectDetectsCroppedAndMapsToPixelBounds() {
        assertFalse(NormalizedCropRect.FULL.isCropped)
        assertFalse(NormalizedCropRect(0.001f, 0.001f, 0.999f, 0.999f).isCropped)

        val cropped = NormalizedCropRect(0.25f, 0.1f, 0.75f, 0.9f)
        assertTrue(cropped.isCropped)

        val px = cropped.toPixelRect(imageWidth = 1000, imageHeight = 2000)
        assertEquals(250, px.left)
        assertEquals(200, px.top)
        assertEquals(500, px.width)
        assertEquals(1600, px.height)
        assertEquals(750, px.right)
        assertEquals(1800, px.bottom)
    }

    @Test
    fun normalizedCropRectClampsDegenerateBoundsSafely() {
        val tiny = NormalizedCropRect(0.9999f, 0.9999f, 1.0f, 1.0f)
        val px = tiny.toPixelRect(imageWidth = 100, imageHeight = 100)
        assertTrue(px.width >= 1)
        assertTrue(px.height >= 1)
        assertTrue(px.left in 0 until 100)
        assertTrue(px.top in 0 until 100)
        assertTrue(px.right <= 100)
        assertTrue(px.bottom <= 100)
    }

    @Test
    fun aspectFitPreservesAspectRatioInsideContainer() {
        val portrait = QuickImageEditorGeometry.aspectFitSize(
            contentWidth = 1000f,
            contentHeight = 2000f,
            containerWidth = 400f,
            containerHeight = 600f
        )
        assertEquals(300f, portrait.width, 0.01f)
        assertEquals(600f, portrait.height, 0.01f)

        val landscape = QuickImageEditorGeometry.aspectFitSize(
            contentWidth = 2000f,
            contentHeight = 1000f,
            containerWidth = 400f,
            containerHeight = 600f
        )
        assertEquals(400f, landscape.width, 0.01f)
        assertEquals(200f, landscape.height, 0.01f)
    }

    @Test
    fun imageAndCanvasCoordinateTransformsRoundTripUnderCrop() {
        val crop = PixelCropRect(left = 200, top = 400, width = 600, height = 800)
        val canvasWidth = 300f // scale = 0.5
        val original = EditorPoint(x = 500f, y = 1000f)

        val canvasPos = QuickImageEditorGeometry.imageToCanvas(original, crop, canvasWidth)
        assertEquals(150f, canvasPos.x, 0.01f)
        assertEquals(300f, canvasPos.y, 0.01f)

        val roundTrip = QuickImageEditorGeometry.canvasToImage(canvasPos, crop, canvasWidth)
        assertEquals(original.x, roundTrip.x, 0.01f)
        assertEquals(original.y, roundTrip.y, 0.01f)
    }

    @Test
    fun hitTestCropHandlePrioritizesCornersThenEdgesThenInterior() {
        val boxLeft = 100f
        val boxTop = 200f
        val boxWidth = 300f
        val boxHeight = 400f

        assertEquals(
            CropDragHandle.TOP_LEFT,
            QuickImageEditorGeometry.hitTestCropHandle(105f, 206f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
        assertEquals(
            CropDragHandle.BOTTOM_RIGHT,
            QuickImageEditorGeometry.hitTestCropHandle(395f, 598f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
        assertEquals(
            CropDragHandle.TOP,
            QuickImageEditorGeometry.hitTestCropHandle(250f, 205f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
        assertEquals(
            CropDragHandle.RIGHT,
            QuickImageEditorGeometry.hitTestCropHandle(405f, 400f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
        assertEquals(
            CropDragHandle.MOVE,
            QuickImageEditorGeometry.hitTestCropHandle(250f, 400f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
        assertNull(
            QuickImageEditorGeometry.hitTestCropHandle(20f, 20f, boxLeft, boxTop, boxWidth, boxHeight, 34f, 26f)
        )
    }

    @Test
    fun applyCropDragEnforcesMinimumSizeAndBoundaries() {
        val start = NormalizedCropRect(0.2f, 0.2f, 0.8f, 0.8f)

        // Dragging top-left past bottom-right stops at minimum box width/height
        val collapsed = QuickImageEditorGeometry.applyCropDrag(
            start = start,
            handle = CropDragHandle.TOP_LEFT,
            deltaX = 500f,
            deltaY = 500f,
            imageFrameWidth = 500f,
            imageFrameHeight = 500f,
            minBoxPx = 52f
        )
        assertTrue(collapsed.width >= 0.10f)
        assertTrue(collapsed.height >= 0.10f)
        assertEquals(0.8f, collapsed.right, 0.001f)
        assertEquals(0.8f, collapsed.bottom, 0.001f)

        // Moving preserves exact box dimensions and clamps within [0, 1]
        val moved = QuickImageEditorGeometry.applyCropDrag(
            start = start,
            handle = CropDragHandle.MOVE,
            deltaX = 400f,
            deltaY = -400f,
            imageFrameWidth = 500f,
            imageFrameHeight = 500f,
            minBoxPx = 52f
        )
        assertEquals(1.0f, moved.right, 0.001f)
        assertEquals(0.4f, moved.left, 0.001f)
        assertEquals(0.0f, moved.top, 0.001f)
        assertEquals(0.6f, moved.bottom, 0.001f)
        assertEquals(start.width, moved.width, 0.001f)
        assertEquals(start.height, moved.height, 0.001f)
    }

    @Test
    fun strokeHistorySupportsUndoRedoBranchingAndCap() {
        val history = StrokeHistory(maxSteps = 4)
        val s1 = EditorStroke(listOf(EditorPoint(1f, 1f)), 0xFFEF4444.toInt(), 5f)
        val s2 = EditorStroke(listOf(EditorPoint(2f, 2f)), 0xFFF59E0B.toInt(), 8f)
        val s3 = EditorStroke(listOf(EditorPoint(3f, 3f)), 0xFF3B82F6.toInt(), 12f)
        val s4 = EditorStroke(listOf(EditorPoint(4f, 4f)), 0xFFFFFFFF.toInt(), 5f)

        assertFalse(history.canUndo)
        assertFalse(history.canRedo)
        assertFalse(history.hasDrawing)

        history.commit(listOf(s1))
        history.commit(listOf(s1, s2))
        assertTrue(history.canUndo)
        assertFalse(history.canRedo)
        assertEquals(2, history.current.size)

        // Undo then redo
        assertEquals(1, history.undo()?.size)
        assertTrue(history.canRedo)
        assertEquals(2, history.redo()?.size)
        assertFalse(history.canRedo)

        // Undo then branch with new commit drops redo tail
        assertEquals(1, history.undo()?.size)
        history.commit(listOf(s1, s3))
        assertFalse(history.canRedo)
        assertEquals(s3, history.current.last())

        // Reset commits empty list so reset itself is undoable
        history.commit(emptyList())
        assertFalse(history.hasDrawing)
        assertEquals(2, history.undo()?.size)

        // Exceeding maxSteps trims oldest snapshots
        history.commit(listOf(s1, s3, s4))
        history.commit(listOf(s1, s3, s4, s2))
        assertEquals(4, history.size)
    }

    @Test
    fun quickImageEditorLocalizationKeysResolveAcrossLocales() {
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Edit", "编辑".loc)
            assertEquals("Markup", "标记".loc)
            assertEquals("Crop", "裁剪".loc)
            assertEquals("Undo", "撤销上一步".loc)
            assertEquals("Redo", "重做".loc)
            assertEquals("Restore", "还原".loc)
            assertEquals("Stroke Width", "画笔粗细".loc)
            assertEquals("Red", "红色".loc)
            assertEquals("Amber", "琥珀黄".loc)
            assertEquals("Blue", "蓝色".loc)
            assertEquals("White", "白色".loc)
            // Existing permission-revocation key must remain untouched
            assertEquals("Revoke", "撤销".loc)

            L10n.setLanguagePreference("ja")
            assertEquals("マークアップ", "标记".loc)
            assertEquals("トリミング", "裁剪".loc)
            assertEquals("元に戻す", "撤销上一步".loc)
            assertEquals("やり直す", "重做".loc)
            assertEquals("復元", "还原".loc)
        } finally {
            L10n.setLanguagePreference("system")
        }
    }
}
