package multicam.phone.link

import java.nio.ByteBuffer
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals

class YuvTest {
    private fun bytes(vararg v: Int) = ByteArray(v.size) { v[it].toByte() }

    @Test
    fun `padded rows and separate planes`() {
        val y = Plane(ByteBuffer.wrap(bytes(1, 2, 3, 4, 99, 5, 6, 7, 8)), rowStride = 5, pixelStride = 1)
        val u = Plane(ByteBuffer.wrap(bytes(10, 11)), 2, 1)
        val v = Plane(ByteBuffer.wrap(bytes(20, 21)), 2, 1)
        val out = toNv21(y, u, v, 4, 2, half = false)
        assertContentEquals(bytes(1, 2, 3, 4, 5, 6, 7, 8, 20, 10, 21, 11), out.bytes)
    }

    @Test
    fun `interleaved colour, as most phones send it, ending at the last sample`() {
        val y = Plane(ByteBuffer.wrap(bytes(1, 2, 3, 4, 5, 6, 7, 8)), 4, 1)
        val u = Plane(ByteBuffer.wrap(bytes(10, 20, 11)), 4, 2)
        val v = Plane(ByteBuffer.wrap(bytes(20, 11, 21)), 4, 2)
        val out = toNv21(y, u, v, 4, 2, half = false)
        assertContentEquals(bytes(1, 2, 3, 4, 5, 6, 7, 8, 20, 10, 21, 11), out.bytes)
    }

    @Test
    fun `half size keeps every other sample, and even sides`() {
        val w = 1280
        val h = 718                       // half is 359, which has to become 358
        val y = Plane(ByteBuffer.wrap(ByteArray(w * h) { (it % w / 2).toByte() }), w, 1)
        val c = Plane(ByteBuffer.wrap(ByteArray(w * h / 4) { (it % (w / 2) / 2).toByte() }), w / 2, 1)
        val out = toNv21(y, c, c, w, h, half = true)
        assertEquals(640 to 358, out.width to out.height)
        assertEquals(640 * 358 * 3 / 2, out.bytes.size)
        assertEquals(5, out.bytes[5].toInt())
        assertEquals(3, out.bytes[640 * 358 + 6].toInt())
    }
}
