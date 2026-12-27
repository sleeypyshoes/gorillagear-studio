package multicam.phone.link

import java.util.Locale
import kotlin.math.abs
import kotlin.math.max

/**
 * One camera as Android describes it. A phone's usual camera is often several in one, its [parts], and zooming goes from
 * one to the next: [least] and [most] are how far. Others are cameras of their own, to be opened in place of it.
 */
data class Glass(
    val id: String,
    /** In millimetres, both: together they say how wide it sees. */
    val focal: Float,
    val sensor: Float,
    val least: Float = 1f,
    val most: Float = 1f,
    val parts: List<Glass> = emptyList(),
)

/** A lens as people know it, such as 0.5×: the camera to open, and the zoom to have it at. */
data class Lens(val name: String, val id: String, val zoom: Float)

const val USUAL_LENS = "1×"

/** The lenses on one side of the phone, widest first. [side] is its cameras as Android lists them, the usual one first. */
fun lensesOf(side: List<Glass>): List<Lens> {
    val usual = side.firstOrNull() ?: return emptyList()
    fun closer(g: Glass) = (g.focal / g.sensor) / (usual.focal / usual.sensor)
    fun name(by: Float) = String.format(Locale.ROOT, "%.1f", by).removeSuffix(".0") + "×"
    val found = mutableListOf(1f to Lens(USUAL_LENS, usual.id, 1f))
    fun isNew(by: Float) = by.isFinite() && by > 0 && found.none { (there, _) -> abs(there - by) < 0.25f * max(there, by) }
    for (part in usual.parts) {
        val by = closer(part).coerceAtLeast(usual.least)
        if (isNew(by) && by <= usual.most) found += by to Lens(name(by), usual.id, by)
    }
    if (isNew(usual.least)) found += usual.least to Lens(name(usual.least), usual.id, usual.least)
    for (other in side.drop(1)) {
        val by = closer(other)
        if (isNew(by)) found += by to Lens(name(by), other.id, 1f)
    }
    return found.sortedBy { it.first }.map { it.second }
}
