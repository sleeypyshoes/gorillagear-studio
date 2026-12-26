package multicam.phone.link

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.log10
import kotlin.math.sqrt

/** Sound as it was heard: one channel, 16-bit. */
class Sound(val samples: ShortArray, val rate: Int)

private const val STEP_MS = 20
private const val SILENT_DB = -80.0

/** How loud each 20 ms is, in dB below the loudest there can be. */
fun loudness(sound: Sound): DoubleArray {
    val step = sound.rate * STEP_MS / 1000
    return DoubleArray(sound.samples.size / step) { i ->
        var sum = 0.0
        for (k in i * step until (i + 1) * step) sum += sound.samples[k].toDouble() * sound.samples[k]
        val rms = sqrt(sum / step) / 32768
        if (rms <= 0) -120.0 else (20 * log10(rms)).coerceAtLeast(-120.0)
    }
}

/** What matters about one piece of sound. [speech] and [quiet] are its loud and its quiet moments, in dB. */
data class Heard(val speech: Double, val quiet: Double, val silent: Boolean, val seconds: Double)

fun heard(sound: Sound): Heard {
    val db = loudness(sound).sorted()
    if (db.isEmpty()) return Heard(-120.0, -120.0, true, 0.0)
    val loud = db[(db.size * 95 / 100).coerceAtMost(db.size - 1)]
    return Heard(loud, db[db.size / 10], loud < SILENT_DB, db.size * STEP_MS / 1000.0)
}

/** How well two recordings of the same moment agree, once lined up. */
data class Match(
    /** 1 is the same rise and fall of the voice, 0 is unrelated. */
    val likeness: Double,
    /** Milliseconds in which the first had gone silent while the other still heard something. */
    val lostMs: Int,
)

/** Compares [clip] with [other], which began up to [apartMs] earlier or later. */
fun compare(clip: Sound, other: Sound, apartMs: Int = 3000): Match {
    val a = loudness(clip)
    val b = loudness(other)
    val most = apartMs / STEP_MS
    var best = 0.0
    var at = 0
    for (shift in -most..most) {
        val from = maxOf(0, -shift)
        val to = minOf(a.size, b.size - shift)
        if (to - from < 1000 / STEP_MS) continue
        val like = correlation(a, b, from, to, shift)
        if (like > best) {
            best = like
            at = shift
        }
    }
    var lost = 0
    if (best > 0) for (i in maxOf(0, -at) until minOf(a.size, b.size - at)) {
        if (a[i] < SILENT_DB && b[i + at] > SILENT_DB + 20) lost++
    }
    return Match(best, lost * STEP_MS)
}

private fun correlation(a: DoubleArray, b: DoubleArray, from: Int, to: Int, shift: Int): Double {
    var ma = 0.0
    var mb = 0.0
    for (i in from until to) {
        ma += a[i]
        mb += b[i + shift]
    }
    ma /= to - from
    mb /= to - from
    var ab = 0.0
    var aa = 0.0
    var bb = 0.0
    for (i in from until to) {
        val x = a[i] - ma
        val y = b[i + shift] - mb
        ab += x * y
        aa += x * x
        bb += y * y
    }
    return if (abs(aa) < 1e-9 || abs(bb) < 1e-9) 0.0 else ab / sqrt(aa * bb)
}

/**
 * Finds beeps of [hz] that begin [apartMs] after one another, and gives back the sample at which each begins, or null
 * if they can't be heard. Speech at the same time doesn't matter much: its sounds don't come at those exact gaps.
 */
fun findBeeps(sound: Sound, hz: Double, apartMs: List<Int>): List<Int>? {
    val window = sound.rate / 100
    val hop = sound.rate / 1000
    val turn = 2 * cos(2 * PI * hz / sound.rate)
    val tone = DoubleArray(maxOf(0, (sound.samples.size - window) / hop)) { w ->
        var a = 0.0
        var b = 0.0
        for (i in w * hop until w * hop + window) {
            val c = sound.samples[i] + turn * a - b
            b = a
            a = c
        }
        sqrt(maxOf(0.0, a * a + b * b - turn * a * b)) * 2 / window
    }
    // Half as loud as the beep when half of the window is in it, so its middle is where the beep begins
    val gaps = apartMs.runningFold(0, Int::plus)
    var best: List<Int>? = null
    var loudest = 30.0      // quieter than this can't be told from the room
    for (first in 1 until tone.size - gaps.last() - 40) {
        val peak = gaps.minOf { g -> (0 until 30).maxOf { tone[first + g + it] } }
        if (peak <= loudest) continue
        val starts = gaps.map { g -> (first + g - 3..first + g + 3).firstOrNull { it > 0 && tone[it] >= peak / 2 && tone[it - 1] < peak / 2 } }
        if (starts.any { it == null }) continue
        // Quiet just before each, or it isn't the beginning
        if (starts.any { at -> (maxOf(0, at!! - 30)..maxOf(0, at - 12)).any { tone[it] > peak / 3 } }) continue
        best = starts.map { it!! * hop + window / 2 }
        loudest = peak
    }
    return best
}
