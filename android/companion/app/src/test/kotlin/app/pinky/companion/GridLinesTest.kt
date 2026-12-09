package app.pinky.companion

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GridLinesTest {

    @Test
    fun aRoundStepOfTheWholeScreenKeepsAboutTwelveLines() {
        // A 1080 pixel wide phone: 100 pixel squares, 10 lines.
        assertEquals(100, GridLines.stepFor(1080))
        // A 2400 pixel tall screen: 200 pixel squares, 11 lines.
        assertEquals(200, GridLines.stepFor(2400))
        // A small screen still gets a readable grid, a huge one a coarse one.
        assertEquals(50, GridLines.stepFor(480))
        assertEquals(500, GridLines.stepFor(4000))
    }

    @Test
    fun marksRunFromTheFirstStepToJustBeforeTheEdge() {
        assertEquals(listOf(100, 200, 300), GridLines.marks(400, 100))
        assertEquals(listOf(500), GridLines.marks(1000, 500))
        assertEquals(emptyList<Int>(), GridLines.marks(100, 100))
        assertEquals(emptyList<Int>(), GridLines.marks(0, 100))
        assertEquals(emptyList<Int>(), GridLines.marks(1000, 0))
    }

    @Test
    fun everyMarkIsAWholePixelsAwayFromTheStart() {
        val marks = GridLines.marks(1080, 100)
        assertEquals(10, marks.size)
        assertTrue(marks.all { it % 100 == 0 })
        assertEquals(1000, marks.last())
    }
}
