package multicam.phone.link

import kotlin.test.Test
import kotlin.test.assertEquals

class LensesTest {
    private val wide = Glass("0", 5.4f, 9.6f)
    private val ultra = Glass("2", 2.2f, 7.1f)     // about 0.55 of it
    private val tele = Glass("3", 9.0f, 5.3f)      // about 3 times

    private fun names(vararg side: Glass) = lensesOf(side.toList()).map { it.name }

    @Test fun `one camera is one lens`() = assertEquals(listOf("1×"), names(wide))

    @Test fun `no camera on that side`() = assertEquals(emptyList(), names())

    @Test fun `several in one are reached by zooming, all with the same camera open`() {
        val side = lensesOf(listOf(wide.copy(least = 0.5f, most = 30f, parts = listOf(wide.copy(id = "5"), ultra, tele))))
        assertEquals(listOf("0.6×", "1×", "3×"), side.map { it.name })
        assertEquals(setOf("0"), side.map { it.id }.toSet())
        assertEquals(1f, side[1].zoom)
    }

    @Test fun `the widest is no wider than the phone can zoom out`() =
        assertEquals(0.6f, lensesOf(listOf(wide.copy(least = 0.6f, most = 10f, parts = listOf(ultra)))).first().zoom)

    @Test fun `it zooms out and doesn't say what with`() = assertEquals(listOf("0.5×", "1×"), names(wide.copy(least = 0.5f, most = 8f)))

    @Test fun `ordinary zoom on one camera is not another lens`() = assertEquals(listOf("1×"), names(wide.copy(most = 8f)))

    @Test fun `cameras of their own are opened instead`() {
        val side = lensesOf(listOf(wide, ultra, tele))
        assertEquals(listOf("0.6×" to "2", "1×" to "0", "3×" to "3"), side.map { it.name to it.id })
        assertEquals(setOf(1f), side.map { it.zoom }.toSet())
    }

    @Test fun `the same lens isn't listed twice`() =
        assertEquals(listOf("0.6×", "1×"), names(wide.copy(least = 0.6f, most = 10f, parts = listOf(ultra)), ultra, wide.copy(id = "4")))

    @Test fun `a camera that says nonsense is left out`() = assertEquals(listOf("1×"), names(wide, Glass("9", 0f, 0f)))
}
