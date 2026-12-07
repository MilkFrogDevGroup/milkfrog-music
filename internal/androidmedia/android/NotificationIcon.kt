package dev.mygo

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.drawable.Icon
import android.util.Log
import kotlin.math.abs

private const val ICON_TAG = "MilkFrogMedia"
private const val ICON_SIZE = 144

// How much of the square the glyph fills. The launcher icon leaves a margin
// around its drawing, which would cost a visible slice of the 24dp the
// notification gives it.
private const val ICON_FILL = 0.92f
private var cachedIcon: Icon? = null

/**
 * The notification's small icon: the packaged launcher icon reduced to the
 * white silhouette Android draws in that slot. A notification icon is
 * monochrome, so handing it the colour launcher icon (a cream square) shows an
 * empty block; keying the square out leaves the frog readable at 24dp and in
 * the status bar.
 */
internal fun notificationIcon(context: Context): Icon? {
    cachedIcon?.let { return it }
    val size = ICON_SIZE
    val art = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
    try {
        val drawable = context.applicationInfo.loadIcon(context.packageManager)
        drawable.setBounds(0, 0, size, size)
        drawable.draw(Canvas(art))
        val pixels = IntArray(size * size)
        art.getPixels(pixels, 0, size, 0, 0, size, size)
        val background = backgroundColor(pixels, size)
        // Two ways to hold the drawing: everything off the background is white,
        // or its dark strokes (the headphones, the notes) are cut out of that
        // shape so it keeps its structure instead of becoming a blob.
        val solid = IntArray(pixels.size)
        val outlined = IntArray(pixels.size)
        var kept = 0
        for (i in pixels.indices) {
            val pixel = pixels[i]
            val alpha = Color.alpha(pixel)
            if (alpha == 0) continue
            val distance = maxOf(
                abs(Color.red(pixel) - Color.red(background)),
                abs(Color.green(pixel) - Color.green(background)),
                abs(Color.blue(pixel) - Color.blue(background)),
            )
            // A short ramp leaves the scaled edge anti-aliased instead of jagged.
            val cover = alpha * minOf(distance, 32) / 32
            if (cover == 0) continue
            val white = (cover shl 24) or 0x00FFFFFF
            solid[i] = white
            val luminance = (Color.red(pixel) * 299 + Color.green(pixel) * 587 + Color.blue(pixel) * 114) / 1000
            if (luminance >= 110) {
                outlined[i] = white
                if (cover > 128) kept++
            }
        }
        // A logo drawn in dark ink would be cut away whole; keep it solid then.
        val shape = if (kept * 100 >= pixels.size * 8) outlined else solid
        val icon = Icon.createWithBitmap(fill(shape, size))
        cachedIcon = icon
        return icon
    } catch (e: Exception) {
        Log.w(ICON_TAG, "Could not render the notification icon", e)
        return null
    } finally {
        art.recycle()
    }
}

/** [shape] scaled up to fill [size], so the drawing is not lost to its margin. */
private fun fill(shape: IntArray, size: Int): Bitmap {
    val drawing = Bitmap.createBitmap(shape, size, size, Bitmap.Config.ARGB_8888)
    var left = size
    var top = size
    var right = -1
    var bottom = -1
    for (y in 0 until size) for (x in 0 until size) {
        if ((shape[y * size + x] ushr 24) < 0x20) continue
        if (x < left) left = x
        if (x > right) right = x
        if (y < top) top = y
        if (y > bottom) bottom = y
    }
    if (right < left || bottom < top) return drawing
    val width = right - left + 1
    val height = bottom - top + 1
    val scale = size * ICON_FILL / maxOf(width, height)
    val left2 = (size - width * scale) / 2f
    val top2 = (size - height * scale) / 2f
    val icon = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
    Canvas(icon).drawBitmap(drawing, Rect(left, top, right + 1, bottom + 1),
        RectF(left2, top2, left2 + width * scale, top2 + height * scale),
        Paint(Paint.FILTER_BITMAP_FLAG))
    drawing.recycle()
    return icon
}

/**
 * The colour the icon's edge is painted in. A drawing stays away from its
 * border, so the border ring names the background even when the artwork itself
 * covers most of the square. Falls back to the most common colour.
 */
private fun backgroundColor(pixels: IntArray, size: Int): Int {
    val ring = HashMap<Int, Int>()
    for (y in 0 until size) for (x in 0 until size) {
        if (x > 1 && x < size - 2 && y > 1 && y < size - 2) continue
        val pixel = pixels[y * size + x]
        if (Color.alpha(pixel) < 0xE0) continue
        val key = pixel and 0x00FFFFFF
        ring[key] = (ring[key] ?: 0) + 1
    }
    ring.entries.maxByOrNull { it.value }?.let { return it.key }
    val all = HashMap<Int, Int>()
    for (pixel in pixels) {
        if (Color.alpha(pixel) < 0xE0) continue
        val key = pixel and 0x00FFFFFF
        all[key] = (all[key] ?: 0) + 1
    }
    return all.entries.maxByOrNull { it.value }?.key ?: 0
}
