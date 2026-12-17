//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// Every fold the script opens or makes starts open: the key to type in while a
// second factor is enrolled, and a failure's technical details in a notice.
//
// Asked for by the maintainer on 2026-12-04. Both were closed on purpose before:
// the typed key because the picture of the code is the ordinary way in, and the
// technical details because they are somebody else's English. A fold that starts
// closed hides what is in it behind a press nobody knows to make, and the reader
// can still fold either away.
//
// A notice holds still while the pointer or the keyboard is on it, and it held
// still as well while its details were unfolded - which, with every fold open,
// would have kept each notice that has details on screen until somebody closed
// it. It goes by itself again.
func TestEveryFoldTheScriptOpensStartsOpen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("begin enrolling", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="signin"]`),
		chromedp.WaitVisible("#totp-begin", chromedp.ByID),
		p.click("#totp-begin"))
	p.waitShown("#totp-setup")
	p.waitForFilled("#totp-secret")

	var enrolment struct {
		Picture bool `json:"picture"`
		Open    bool `json:"open"`
	}

	p.evalJSON(`JSON.stringify({
		picture: Boolean(document.querySelector('#totp-qr').getAttribute('src')),
		open: document.querySelector('#totp-manual').open,
	})`, &enrolment)

	if !enrolment.Picture {
		t.Fatal("the enrolment shows no picture of the code, so this case is not measuring the fold beside it")
	}

	if !enrolment.Open {
		t.Error("the key to type in is folded away beside the picture of the code")
	}

	// Away from where the notice will stand, so that the pointer does not hold it.
	p.run("move the pointer away", chromedp.MouseEvent(input.MouseMoved, 4, 4))
	p.run("a failure with details", chromedp.Evaluate(
		`toast('Something failed', 'error', 'what the driver said')`, nil))

	var detailsOpen bool

	p.evalJSON(`JSON.stringify(document.querySelector('#toast .toast-note details').open)`, &detailsOpen)

	if !detailsOpen {
		t.Error("a notice's technical details are folded away")
	}

	// Gone from the page rather than out of sight: a notice comes in from
	// nothing, so a look for "not visible" made at once is answered before it has
	// arrived - measured, it passed with the notice held for good.
	p.waitEvaluates("the notice gone by itself",
		`String(!document.querySelector('#toast .toast-note[data-message="Something failed"]'))`, "true")
}
