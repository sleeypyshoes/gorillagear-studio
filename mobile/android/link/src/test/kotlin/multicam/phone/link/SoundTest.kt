package multicam.phone.link

import kotlin.math.PI
import kotlin.math.sin
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SoundTest {
    /** Something like speech: a tone that comes and goes at random, over a quiet room. */
    private fun voice(rate: Int, seconds: Int, seed: Int = 1): Sound {
        val pattern = Random(seed)
        val loud = DoubleArray(seconds * 10) { if (pattern.nextInt(3) == 0) 0.002 else 0.05 + pattern.nextDouble() * 0.2 }
        return Sound(ShortArray(rate * seconds) { i ->
            (sin(2 * PI * 200 * i / rate) * loud[i * 10 / rate] * 32767).toInt().toShort()
        }, rate)
    }

    private fun Sound.after(ms: Int) = Sound(samples.copyOfRange(rate * ms / 1000, samples.size), rate)

    @Test fun `the same words match at different rates and starts`() {
        val m = compare(voice(48000, 8).after(500), voice(16000, 8))
        assertTrue(m.likeness > 0.95, "$m")
        assertEquals(0, m.lostMs)
    }

    @Test fun `different words do not match`() = assertTrue(compare(voice(48000, 8), voice(16000, 8, seed = 2)).likeness < 0.6)

    @Test fun `a hole in the clip is found`() {
        val whole = voice(48000, 8)
        val holed = Sound(whole.samples.copyOf().also { it.fill(0, 48000 * 3, 48000 * 4) }, 48000)
        assertTrue(compare(holed, voice(16000, 8)).lostMs in 600..1000)
    }

    @Test fun `silence is silent and speech is not`() {
        assertTrue(heard(Sound(ShortArray(16000), 16000)).silent)
        assertFalse(heard(voice(16000, 4)).silent)
        assertTrue(heard(Sound(ShortArray(0), 16000)).silent)
    }

    private fun Sound.withBeeps(hz: Double, at: List<Int>, loud: Double) = Sound(samples.copyOf().also {
        for (start in at) for (i in 0 until rate * 60 / 1000) {
            it[start + i] = (it[start + i] + sin(2 * PI * hz * i / rate) * loud * 32767).toInt().coerceIn(-32768, 32767).toShort()
        }
    }, rate)

    @Test fun `beeps are found to within 2 ms, over speech`() {
        val at = listOf(48000 * 4, 48000 * 4 + 48 * 300, 48000 * 4 + 48 * 800)
        val found = findBeeps(voice(48000, 8).withBeeps(3137.0, at, 0.05), 3137.0, listOf(300, 500))
        assertTrue(found != null && found.zip(at).all { (f, a) -> kotlin.math.abs(f - a) <= 96 }, "$found, not $at")
    }

    @Test fun `no beeps, none found`() {
        assertEquals(null, findBeeps(voice(48000, 8), 3137.0, listOf(300, 500)))
        assertEquals(null, findBeeps(Sound(ShortArray(100), 48000), 3137.0, listOf(300, 500)))
    }
}
