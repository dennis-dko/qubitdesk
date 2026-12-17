//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A screen opens at its top, wherever the screen before it was scrolled to.
//
// The screens are one page shown in turn, so the page kept the place the last
// one was scrolled to: a long screen opened from a ticket list scrolled down
// opened mid-way, at whatever its middle happened to hold, and only a screen
// shorter than that place came out at its top - which is why only long screens
// showed it.
func TestAScreenOpensAtItsTop(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()
	p.aPageToScroll()

	p.run("the tickets scrolled down", chromedp.Evaluate(`window.scrollTo(0, 500)`, nil))
	p.waitEvaluates("the tickets scrolled down", `String(window.scrollY)`, "500")

	p.run("tap the overview in the dock", tapped(`#dock .dock-item[data-view="overview"]`))
	p.waitShown("#view-overview")

	var room float64

	p.evalJSON(`JSON.stringify(document.documentElement.scrollHeight - window.innerHeight)`, &room)

	if room < 500 {
		t.Fatalf("the overview is only %.0fpx taller than the window; this case needs a screen that could stay "+
			"where the tickets were", room)
	}

	p.waitEvaluates("the overview opened at its top", `String(window.scrollY)`, "0")
}
