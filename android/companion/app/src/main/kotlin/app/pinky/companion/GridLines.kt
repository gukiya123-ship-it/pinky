package app.pinky.companion

/**
 * Where to draw the coordinate grid on a screenshot (Actions.screenshot with
 * grid). Taps use real screen pixels, so every line is placed at a round
 * number of real pixels and labelled with it: a model reads a position off
 * the picture without doing the arithmetic between the picture and the
 * screen.
 */
object GridLines {
    /** Round steps, in screen pixels, one of which the grid uses on both axes. */
    private val STEPS = listOf(50, 100, 200, 250, 500, 1000)

    /**
     * The step for a screen whose long side is [longSide] pixels: the
     * smallest of [STEPS] that still leaves about [target] lines at most
     * along it, so that a small phone gets a fine grid and a tablet a coarse
     * one.
     */
    fun stepFor(longSide: Int, target: Int = 12): Int =
        STEPS.firstOrNull { longSide / it <= target } ?: STEPS.last()

    /**
     * The real pixel positions of the lines across a side of [extent]
     * pixels, every [step] pixels, starting at [step]: the screen's own
     * edges are not lines, and neither is the far edge.
     */
    fun marks(extent: Int, step: Int): List<Int> {
        if (extent <= 0 || step <= 0) return emptyList()
        val out = ArrayList<Int>(extent / step)
        var at = step
        while (at < extent) {
            out.add(at)
            at += step
        }
        return out
    }
}
