package com.antigravity.mobile.widget

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF

/**
 * Lightweight off-screen Canvas renderer for quota progress bars with optional even-pace cursor ticks.
 * Kept compact in pixel dimensions so RemoteViews Binder IPC stays small and fast across all launchers.
 */
object WidgetBitmapRenderer {

    fun renderQuotaBar(
        remainingFraction: Float,
        fillColor: Int,
        trackColor: Int,
        paceExpectedFraction: Float? = null,
        paceTickColor: Int = 0,
        haloColor: Int = 0,
        isRtl: Boolean = false,
        widthPx: Int = 240,
        heightPx: Int = 20
    ): Bitmap {
        val w = widthPx.coerceAtLeast(64)
        val h = heightPx.coerceAtLeast(12)
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)

        val hPad = 4f
        val trackWidth = (w - hPad * 2f).coerceAtLeast(16f)
        val barHeight = (h * 0.46f).coerceIn(6f, h.toFloat() - 4f)
        val barTop = (h - barHeight) / 2f
        val barBottom = barTop + barHeight
        val radius = barHeight / 2f

        // 1. Track background
        paint.color = trackColor
        val trackRect = RectF(hPad, barTop, hPad + trackWidth, barBottom)
        canvas.drawRoundRect(trackRect, radius, radius, paint)

        // 2. Remaining quota fill
        val clamped = remainingFraction.coerceIn(0f, 1f)
        if (clamped > 0f) {
            val fillWidth = (trackWidth * clamped).coerceAtLeast(barHeight.coerceAtMost(trackWidth))
            paint.color = fillColor
            val fillRect = if (isRtl) {
                RectF(hPad + trackWidth - fillWidth, barTop, hPad + trackWidth, barBottom)
            } else {
                RectF(hPad, barTop, hPad + fillWidth, barBottom)
            }
            canvas.drawRoundRect(fillRect, radius, radius, paint)
        }

        // 3. Optional even-pace reference cursor tick
        if (paceExpectedFraction != null) {
            val expected = paceExpectedFraction.coerceIn(0.02f, 0.98f)
            val tickCenterX = if (isRtl) {
                hPad + trackWidth * (1f - expected)
            } else {
                hPad + trackWidth * expected
            }
            val tickHalfW = 1.6f
            val tickTop = 1.5f
            val tickBottom = h - 1.5f

            if (haloColor != 0) {
                paint.color = haloColor
                val haloRect = RectF(
                    tickCenterX - tickHalfW - 1.2f,
                    (tickTop - 1f).coerceAtLeast(0f),
                    tickCenterX + tickHalfW + 1.2f,
                    (tickBottom + 1f).coerceAtMost(h.toFloat())
                )
                canvas.drawRoundRect(haloRect, 2.4f, 2.4f, paint)
            }

            paint.color = paceTickColor
            val tickRect = RectF(
                tickCenterX - tickHalfW,
                tickTop,
                tickCenterX + tickHalfW,
                tickBottom
            )
            canvas.drawRoundRect(tickRect, tickHalfW, tickHalfW, paint)
        }

        return bmp
    }
}
