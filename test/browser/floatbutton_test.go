//go:build browser

package browser

import (
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// A button floats, as it did in the example the maintainer chose on
// 2026-11-30: a shadow of its own at rest, and lifted a pixel under the
// pointer. Asked for on 2026-12-01, when the buttons sat on their cards and
// only grew lighter under the pointer. Not lifted where somebody asked for less
// motion.
func TestAButtonFloatsAndLiftsUnderThePointer(t *testing.T) {
	t.Parallel()

	// With a mouse, whatever the machine: the lift is for a pointer that hovers,
	// and on Linux without a display the browser reports none.
	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyWorker()

	// hovered puts the pointer over a button, gives its transition the time it
	// takes, and answers its shadow and how far it has moved up.
	hovered := func(selector string) (shadow string, lift float64) {
		var at struct {
			X, Y   float64
			Shadow string
		}

		// In view first: the ticket form's button stands under the fold of a
		// laptop's window, and a pointer outside the window hovers nothing.
		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			document.querySelector(%q).scrollIntoView({ block: 'center' });
			const box = document.querySelector(%q).getBoundingClientRect();
			return { X: box.left + box.width / 2, Y: box.top + box.height / 2, Shadow: getComputedStyle(document.querySelector(%q)).boxShadow };
		})())`, selector, selector, selector), &at)

		p.run("point at "+selector, chromedp.MouseEvent(input.MouseMoved, at.X, at.Y))
		time.Sleep(400 * time.Millisecond)
		p.evalJSON(fmt.Sprintf(`JSON.stringify(-new DOMMatrixReadOnly(getComputedStyle(document.querySelector(%q)).transform).m42)`, selector), &lift)
		p.run("point away", chromedp.MouseEvent(input.MouseMoved, 1, 1))
		time.Sleep(400 * time.Millisecond)

		return at.Shadow, lift
	}

	for _, on := range []struct {
		screen func()
		button string
	}{
		{func() { p.showView("tickets") }, `#form-ticket-filter button[type="submit"]`},
		{p.beginATicket, "#ticket-submit"},
	} {
		on.screen()
		p.atRest()

		button := on.button
		shadow, lift := hovered(button)

		if shadow == "none" || shadow == "" {
			t.Errorf("%s has no shadow at rest, so it lies on the card rather than floating over it", button)
		}

		if lift != 1 {
			t.Errorf("%s moves %.1fpx up under the pointer, want it lifted 1px", button, lift)
		}
	}

	p.run("ask for less motion", emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{
		{Name: "prefers-reduced-motion", Value: "reduce"},
	}))

	if _, lift := hovered("#ticket-submit"); lift != 0 {
		t.Errorf("with less motion asked for, the button still moves %.1fpx under the pointer", lift)
	}
}
