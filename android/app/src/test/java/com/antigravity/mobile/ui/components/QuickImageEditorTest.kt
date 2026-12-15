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
    fun editorHistorySupportsUnifiedCropAndMarkupUndoRedoBranchingAndCap() {
        val history = EditorHistory(maxSteps = 4)
        val s1 = EditorStroke(listOf(EditorPoint(1f, 1f)), 0xFFEF4444.toInt(), 5f)
        val s2 = EditorStroke(listOf(EditorPoint(2f, 2f)), 0xFFF59E0B.toInt(), 8f)
        val s3 = EditorStroke(listOf(EditorPoint(3f, 3f)), 0xFF3B82F6.toInt(), 12f)
        val cropA = NormalizedCropRect(0.1f, 0.15f, 0.9f, 0.85f)
        val cropB = NormalizedCropRect(0.2f, 0.25f, 0.8f, 0.75f)

        assertFalse(history.canUndo)
        assertFalse(history.canRedo)
        assertFalse(history.hasDrawing)
        assertFalse(history.hasModifications)

        // Interleave markup stroke -> crop -> no-op crop -> second stroke
        history.commitStrokes(listOf(s1))
        assertTrue(history.commitCrop(cropA))
        assertFalse(history.commitCrop(NormalizedCropRect(0.1005f, 0.1505f, 0.8995f, 0.8495f)))
        history.commitStrokes(listOf(s1, s2))
        assertTrue(history.canUndo)
        assertFalse(history.canRedo)
        assertEquals(2, history.current.strokes.size)
        assertEquals(cropA, history.current.cropRect)

        // Undo stroke -> undo crop -> redo crop -> redo stroke
        val afterUndoStroke = history.undo()!!
        assertEquals(1, afterUndoStroke.strokes.size)
        assertEquals(cropA, afterUndoStroke.cropRect)

        val afterUndoCrop = history.undo()!!
        assertEquals(1, afterUndoCrop.strokes.size)
        assertEquals(NormalizedCropRect.FULL, afterUndoCrop.cropRect)
        assertTrue(history.canRedo)

        val afterRedoCrop = history.redo()!!
        assertEquals(cropA, afterRedoCrop.cropRect)
        assertEquals(1, afterRedoCrop.strokes.size)

        // Branch with a new crop drops previous redo tail
        assertTrue(history.commitCrop(cropB))
        assertFalse(history.canRedo)
        assertEquals(cropB, history.current.cropRect)

        // Reset commits full/empty snapshot so reset itself is undoable for both crop and strokes
        history.commit(EditorHistorySnapshot())
        assertFalse(history.hasModifications)
        assertEquals(NormalizedCropRect.FULL, history.current.cropRect)
        assertTrue(history.current.strokes.isEmpty())

        val restoredAfterReset = history.undo()!!
        assertEquals(cropB, restoredAfterReset.cropRect)
        assertEquals(listOf(s1), restoredAfterReset.strokes)

        // Exceeding maxSteps trims oldest snapshots
        history.commitStrokes(listOf(s1, s3))
        history.commitStrokes(listOf(s1, s3, s2))
        assertEquals(4, history.size)
    }

    @Test
    fun resolveEffectiveDialogInsetsPreventsNavBarOverlapAndAvoidsDoublePadding() {
        val activityInsets = SafeEdgeInsetsPx(left = 0, top = 120, right = 0, bottom = 144)

        // Case 1: Floating Dialog fills full screen [0..2400], Compose Dialog insets broken (0px)
        val brokenDialog = resolveEffectiveDialogInsetsPx(
            dialogInsets = SafeEdgeInsetsPx(),
            viewLeft = 0,
            viewTop = 0,
            viewWidth = 1080,
            viewHeight = 2400,
            activityLeft = 0,
            activityTop = 0,
            activityWidth = 1080,
            activityHeight = 2400,
            activityInsets = activityInsets
        )
        assertEquals(SafeEdgeInsetsPx(0, 120, 0, 144), brokenDialog)

        // Case 2: Compose Dialog insets already working — takes max, never doubles padding
        val workingDialog = resolveEffectiveDialogInsetsPx(
            dialogInsets = SafeEdgeInsetsPx(0, 120, 0, 144),
            viewLeft = 0,
            viewTop = 0,
            viewWidth = 1080,
            viewHeight = 2400,
            activityLeft = 0,
            activityTop = 0,
            activityWidth = 1080,
            activityHeight = 2400,
            activityInsets = activityInsets
        )
        assertEquals(SafeEdgeInsetsPx(0, 120, 0, 144), workingDialog)

        // Case 3: WindowManager already inset the Dialog window between status & nav bars [120..2256]
        val wmInsetDialog = resolveEffectiveDialogInsetsPx(
            dialogInsets = SafeEdgeInsetsPx(),
            viewLeft = 0,
            viewTop = 120,
            viewWidth = 1080,
            viewHeight = 2136,
            activityLeft = 0,
            activityTop = 0,
            activityWidth = 1080,
            activityHeight = 2400,
            activityInsets = activityInsets
        )
        assertEquals(SafeEdgeInsetsPx(0, 0, 0, 0), wmInsetDialog)

        // Case 4: Partial overlap + landscape left cutout
        val partialOverlap = resolveEffectiveDialogInsetsPx(
            dialogInsets = SafeEdgeInsetsPx(left = 10, top = 0, right = 0, bottom = 20),
            viewLeft = 30,
            viewTop = 100,
            viewWidth = 2300,
            viewHeight = 960,
            activityLeft = 0,
            activityTop = 0,
            activityWidth = 2400,
            activityHeight = 1080,
            activityInsets = SafeEdgeInsetsPx(left = 88, top = 0, right = 60, bottom = 120)
        )
        assertEquals(SafeEdgeInsetsPx(left = 58, top = 0, right = 0, bottom = 100), partialOverlap)

        // Case 5: Cutout-shifted full-height Dialog overflowing past bottom edge (HyperOS / Android 15-16)
        val shiftedOverflow = resolveEffectiveDialogInsetsPx(
            dialogInsets = SafeEdgeInsetsPx(),
            viewLeft = 0,
            viewTop = 105,
            viewWidth = 898,
            viewHeight = 2000,
            activityLeft = 0,
            activityTop = 0,
            activityWidth = 898,
            activityHeight = 2000,
            activityInsets = SafeEdgeInsetsPx(left = 0, top = 105, right = 0, bottom = 60)
        )
        assertEquals(SafeEdgeInsetsPx(left = 0, top = 0, right = 0, bottom = 165), shiftedOverflow)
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
