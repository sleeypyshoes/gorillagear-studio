package multicam.phone.link

import java.nio.ByteBuffer

/** One plane of a camera picture as Android hands it over: rows may be padded, samples may be apart. */
class Plane(val data: ByteBuffer, val rowStride: Int, val pixelStride: Int)

/** NV21 is the layout Android's JPEG encoder takes: all the Y samples, then V and U in turn. */
class Nv21(val bytes: ByteArray, val width: Int, val height: Int)

/** Copies a YUV 4:2:0 picture into NV21, at half size if [half] (every other sample, so it's cheap). */
fun toNv21(y: Plane, u: Plane, v: Plane, width: Int, height: Int, half: Boolean): Nv21 {
    val step = if (half) 2 else 1
    val w = width / step / 2 * 2      // 4:2:0 needs even sides
    val h = height / step / 2 * 2
    val out = ByteArray(w * h * 3 / 2)
    val row = ByteArray(maxOf(y.rowStride, u.rowStride, v.rowStride))
    for (line in 0 until h) copyRow(y, line * step, w, y.pixelStride * step, row, out, line * w, 1)
    for (line in 0 until h / 2) {
        val at = w * h + line * w
        copyRow(v, line * step, w / 2, v.pixelStride * step, row, out, at, 2)
        copyRow(u, line * step, w / 2, u.pixelStride * step, row, out, at + 1, 2)
    }
    return Nv21(out, w, h)
}

private fun copyRow(from: Plane, line: Int, count: Int, apart: Int, row: ByteArray, to: ByteArray, start: Int, gap: Int) {
    val source = from.data.duplicate()   // leaves the camera's own position alone
    source.position(line * from.rowStride)
    if (apart == 1 && gap == 1) {
        source.get(to, start, count)
        return
    }
    // The last row of a plane may stop at its last sample, short of a full stride
    source.get(row, 0, (count - 1) * apart + 1)
    var at = start
    for (i in 0 until count) {
        to[at] = row[i * apart]
        at += gap
    }
}
