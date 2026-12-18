package io.github.dennisdko.qubitdesk

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * BackdropTest holds the connect screen's backdrop to where the browser suite's
 * TestTheSignInBackdropShowsTheClockAndThePulseWhole finds the clock and the
 * pulse on the sign-in screen: whole on the screen, beside the card on a wide
 * one and above and below it on an upright one.
 */
class BackdropTest {
    @Test
    fun onATelephoneTheClockStandsAboveTheCardAndThePulseBelowIt() {
        val (pulse, clock) = Backdrop.places(390f, 844f)

        assertTrue("the clock is not in the top quarter", clock.y + clock.r < 844f * 0.25f)
        assertTrue("the pulse is not in the bottom quarter", pulse.y - pulse.r > 844f * 0.7f)

        for (place in listOf(pulse, clock)) {
            assertTrue("a symbol leaves the screen", place.x - place.r >= 0f && place.x + place.r <= 390f)
            assertTrue("a symbol leaves the screen", place.y - place.r >= 0f && place.y + place.r <= 844f)
        }
    }

    @Test
    fun onAWideScreenThePulseStandsLowerLeftAndTheClockUpperRight() {
        val (pulse, clock) = Backdrop.places(1600f, 900f)

        assertTrue(pulse.x < 800f && pulse.y > 450f)
        assertTrue(clock.x > 800f && clock.y < 450f)
        assertEquals(198f, pulse.r, 0.1f)
    }

    @Test
    fun aBeatRisesFarAboveTheLineAndFallsALittleBelowIt() {
        assertEquals(0f, Backdrop.beat(0f), 0f)
        assertEquals(-0.18f, Backdrop.beat(0.41f), 0.001f)
        assertEquals(0.07f, Backdrop.beat(0.47f), 0.001f)
        assertEquals(0f, Backdrop.beat(0.9f), 0f)
    }
}
