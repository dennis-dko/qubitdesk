package io.github.dennisdko.qubitdesk

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * DaylightTest holds the hours the app turns dark at to the web interface's
 * automatic appearance: dark from seven in the evening until seven in the
 * morning, the evening's first hour dark and the morning's first light.
 */
class DaylightTest {
    @Test
    fun theEveningAndTheNightAreDarkAndTheDayIsLight() {
        val dark = (0..23).filter { Daylight.darkAt(it) }

        assertEquals("the dark hours", listOf(0, 1, 2, 3, 4, 5, 6, 19, 20, 21, 22, 23), dark)
    }
}
