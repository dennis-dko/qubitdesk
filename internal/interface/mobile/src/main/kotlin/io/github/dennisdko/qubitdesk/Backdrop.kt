package io.github.dennisdko.qubitdesk

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

/**
 * Backdrop is the backdrop behind the web interface's sign-in card: a clock and
 * a pulse, the two halves of the name, lines of light on a dark ground and tubes
 * of coloured glass on a light one. app.js's BACKDROP, backdropPlaces and
 * backdropBeat, value for value, which test/backdrop_test.go holds this copy to.
 * The connect screen is where somebody signs in to the app, and the maintainer
 * chose on 2026-11-27 to draw this behind every such screen.
 *
 * Drawn without the web's blurred glow, which a canvas cannot blur everywhere:
 * the glow under a line of light is three wider strokes of falling strength,
 * and a tube's shadow one offset stroke.
 */
internal object Backdrop {
    /** Palette is one theme's colours, as app.js's BACKDROP has them; light is how strongly the glows show. */
    data class Palette(
        val top: Long,
        val bottom: Long,
        val glow: Long,
        val glowA: Float,
        val dot: Long,
        val pulse: Long,
        val beat: Long,
        val clock: Long,
        val hands: Long,
        val pulseCore: Long,
        val beatCore: Long,
        val clockCore: Long,
        val handsCore: Long,
        val light: Float,
    )

    val dark = Palette(
        top = 0xFF0C2350, bottom = 0xFF040A18, glow = 0xFF2A66DC, glowA = 0.5f, dot = 0xFFCFE0FF,
        pulse = 0xFF9A6CFF, beat = 0xFFDF5CF0, clock = 0xFF4F8BFF, hands = 0xFF3AD8F4,
        pulseCore = 0xFFC4F5FF, beatCore = 0xFFC4F5FF, clockCore = 0xFFC4F5FF, handsCore = 0xFFC4F5FF,
        light = 0.55f,
    )

    val light = Palette(
        top = 0xFFEEF3FD, bottom = 0xFFDCE6F8, glow = 0xFFFFFFFF, glowA = 0.9f, dot = 0xFF2A3A58,
        pulse = 0xFF8B46EC, beat = 0xFFC026D3, clock = 0xFF2C63E4, hands = 0xFF0B98C2,
        pulseCore = 0xFFF3E8FF, beatCore = 0xFFFDF0FF, clockCore = 0xFFE3EDFF, handsCore = 0xFFE2F8FF,
        light = 0.57f,
    )

    /** Place is a symbol's centre and radius on the screen. */
    data class Place(val x: Float, val y: Float, val r: Float)

    /**
     * Places are where the pulse and the clock stand on a screen w by h: beside
     * the card on a wide one, the pulse lower left and the clock upper right; on
     * an upright one the clock above the card and the pulse below it.
     */
    fun places(w: Float, h: Float): Pair<Place, Place> {
        val s = min(w, h)

        if (w < h) return Place(w * 0.32f, h - s * 0.34f, s * 0.21f) to Place(w * 0.68f, s * 0.25f, s * 0.19f)

        val x = max(s * 0.3f, w * 0.14f)

        return Place(x, h * 0.64f, s * 0.22f) to Place(w - x, h * 0.36f, s * 0.22f)
    }

    /** Beat is one beat of a pulse at v, from 0 to 1 across it, as a share of the ring: up is negative. */
    fun beat(v: Float): Float = when {
        v < 0.14f -> -0.012f * sin(PI.toFloat() * v / 0.14f)
        v < 0.3f -> 0f
        v < 0.35f -> 0.02f * (v - 0.3f) / 0.05f
        v < 0.41f -> 0.02f - 0.2f * (v - 0.35f) / 0.06f
        v < 0.47f -> -0.18f + 0.25f * (v - 0.41f) / 0.06f
        v < 0.53f -> 0.07f - 0.07f * (v - 0.47f) / 0.06f
        v < 0.68f -> 0f
        v < 0.88f -> -0.028f * sin(PI.toFloat() * (v - 0.68f) / 0.2f)
        else -> 0f
    }
}

/** BackdropScreen draws [Backdrop] behind a screen, light by day and dark by night - see [Daylight]. */
@Composable
fun BackdropScreen(modifier: Modifier = Modifier) {
    val dark = darkByTheClock()
    val palette = if (dark) Backdrop.dark else Backdrop.light

    Canvas(modifier) {
        val w = size.width
        val h = size.height
        val s = min(w, h)
        val (pulse, clock) = Backdrop.places(w, h)

        drawRect(Brush.verticalGradient(0f to Color(palette.top), 1f to Color(palette.bottom)))
        drawRect(
            Brush.radialGradient(
                0f to Color(palette.glow).copy(alpha = palette.glowA), 1f to Color(palette.glow).copy(alpha = 0f),
                center = Offset(w / 2, 0f), radius = 0.7f * max(w, h),
            ),
        )

        for ((place, colour) in listOf(pulse to palette.pulse, clock to palette.clock)) {
            drawRect(
                Brush.radialGradient(
                    0f to Color(colour).copy(alpha = palette.light), 1f to Color(colour).copy(alpha = 0f),
                    center = Offset(place.x, place.y), radius = place.r * 2.4f,
                ),
            )
        }

        // The grid of dots, a dot each gap: at least sixteen points apart on any screen.
        val gap = max(16f * density, s / 36f)
        val dot = Color(palette.dot).copy(alpha = 0.16f)
        var y = gap / 2

        while (y < h) {
            var x = gap / 2

            while (x < w) {
                drawCircle(dot, max(0.7f * density, gap * 0.05f), Offset(x, y))
                x += gap
            }

            y += gap
        }

        val ring = { place: Backdrop.Place -> Path().apply { addOval(androidx.compose.ui.geometry.Rect(Offset(place.x, place.y), place.r)) } }
        val at = { place: Backdrop.Place, r: Float, turns: Float ->
            Offset(place.x + r * sin(turns * 2 * PI.toFloat()), place.y - r * cos(turns * 2 * PI.toFloat()))
        }

        val trace = Path().apply {
            for (j in 0..160) {
                val point = Offset(pulse.x - pulse.r * 0.8f + j / 160f * pulse.r * 1.6f, pulse.y + Backdrop.beat(j / 160f) * pulse.r * 3.4f)
                if (j == 0) moveTo(point.x, point.y) else lineTo(point.x, point.y)
            }
        }

        val ticks = Path().apply {
            for (i in 0 until 12) {
                val from = at(clock, clock.r * (if (i % 3 == 0) 0.66f else 0.76f), i / 12f)
                val to = at(clock, clock.r * 0.86f, i / 12f)
                moveTo(from.x, from.y)
                lineTo(to.x, to.y)
            }
        }

        val hands = Path().apply {
            val hour = at(clock, clock.r * 0.46f, 10 / 12f)
            val minute = at(clock, clock.r * 0.68f, 2 / 12f)
            moveTo(hour.x, hour.y)
            lineTo(clock.x, clock.y)
            lineTo(minute.x, minute.y)
        }

        val lwPulse = max(1.8f * density, pulse.r / 60f)
        val lwClock = max(1.8f * density, clock.r / 60f)

        line(dark, ring(pulse), palette.pulse, palette.pulseCore, lwPulse)
        line(dark, trace, palette.beat, palette.beatCore, lwPulse * 1.1f)
        line(dark, ring(clock), palette.clock, palette.clockCore, lwClock)
        line(dark, ticks, palette.clock, palette.clockCore, lwClock * 0.7f)
        line(dark, hands, palette.hands, palette.handsCore, lwClock * 1.15f)
        drawCircle(Color(if (dark) palette.handsCore else palette.hands), lwClock * (if (dark) 1.8f else 2.6f), Offset(clock.x, clock.y))
    }
}

/**
 * Line strokes one part of a symbol: as a line of light on a dark ground, a
 * glow of three wider strokes under a sharp one; as a tube of glass on a light
 * one, a shadow under it, the glass and its bright core.
 */
private fun DrawScope.line(dark: Boolean, path: Path, colour: Long, core: Long, width: Float) {
    val round = { w: Float -> Stroke(width = w, cap = StrokeCap.Round, join = StrokeJoin.Round) }

    if (dark) {
        for ((wider, alpha) in listOf(3.2f to 0.12f, 2.2f to 0.16f, 1.6f to 0.22f)) {
            drawPath(path, Color(colour).copy(alpha = alpha), style = round(width * wider))
        }

        drawPath(path, Color(core).copy(alpha = 0.95f), style = round(width))

        return
    }

    val shadow = Path().apply { addPath(path, Offset(0f, width * 1.6f)) }
    drawPath(shadow, Color(0xFF1B2550).copy(alpha = 0.16f), style = round(width * 2.6f))
    drawPath(path, Color(colour), style = round(width * 2.4f))
    drawPath(path, Color(core).copy(alpha = 0.95f), style = round(width * 0.8f))
}
