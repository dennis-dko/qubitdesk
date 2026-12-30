//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// What a field takes is said behind the question mark beside it: a press opens
// it under the mark and inside the window, and Escape or a press into the field
// puts it away again, on a telephone as on a desktop.
func TestAQuestionMarkSaysWhatItsFieldTakes(t *testing.T) {
	t.Parallel()

	const (
		mark = `#form-ticket-filter .help-mark`
		help = `#ticket-search-help`
	)

	p := open(t)
	p.readyAdmin()
	p.run("open the tickets", p.openScreen("tickets"))

	windows := []struct {
		name    string
		options []chromedp.EmulateViewportOption
		width   int64
		finger  float64
	}{
		{name: "a desktop", width: 1280},
		{name: "a telephone", width: 360, finger: 44,
			options: []chromedp.EmulateViewportOption{chromedp.EmulateMobile, chromedp.EmulateTouch}},
	}

	for _, window := range windows {
		p.run(window.name, chromedp.EmulateViewport(window.width, 780, window.options...))
		p.atRest()

		if p.visible(help) {
			t.Errorf("on %s the help stands open before anybody asked for it", window.name)
		}

		p.run("ask what the search takes", p.click(mark))
		p.waitShown(help)

		var stands struct {
			Under  float64 `json:"under"`
			Left   float64 `json:"left"`
			Right  float64 `json:"right"`
			Bottom float64 `json:"bottom"`
			Beside bool    `json:"beside"`
			Wide   float64 `json:"wide"`
			High   float64 `json:"high"`
		}

		p.evalJSON(`(() => {
			const mark = document.querySelector('`+mark+`').getBoundingClientRect();
			const help = document.querySelector('`+help+`').getBoundingClientRect();
			return JSON.stringify({
				under: help.top - mark.bottom, left: help.left, right: innerWidth - help.right,
				bottom: innerHeight - help.bottom,
				beside: help.right < mark.left || help.left > mark.right,
				wide: mark.width, high: mark.height,
			});
		})()`, &stands)

		if stands.Under < 0 || stands.Under > 16 || stands.Beside {
			t.Errorf("on %s the help is not drawn under its question mark: %+v", window.name, stands)
		}

		if stands.Left < 0 || stands.Right < 0 || stands.Bottom < 0 {
			t.Errorf("on %s the help hangs out of the window: %+v", window.name, stands)
		}

		if stands.Wide != stands.High || stands.Wide < window.finger {
			t.Errorf("on %s the question mark is %vx%v, not round or not enough for a finger",
				window.name, stands.Wide, stands.High)
		}

		p.run("put it away with Escape", chromedp.KeyEvent(kb.Escape))
		p.waitGone(help)

		p.run("open it again", p.click(mark))
		p.waitShown(help)
		p.run("press into the field", p.click(ticketWords))
		p.waitGone(help)
		p.waitEvaluates("the cursor in the field", `document.activeElement.name`, "text")
	}
}

// A question mark stands at the middle of the box it is beside, whether that has its name above it
// or none on screen - of the last one where a field has two.
func TestAQuestionMarkStandsAtTheMiddleOfItsBox(t *testing.T) {
	t.Parallel()

	const besideTheirBoxes = `[...document.querySelectorAll('.with-help')].filter((field) => field.checkVisibility()).map((field) => {
		const mark = field.querySelector('.help-mark').getBoundingClientRect();
		const box = [...field.querySelectorAll('input:not([type="date"])')].at(-1).getBoundingClientRect();
		const off = (mark.top + mark.bottom - box.top - box.bottom) / 2;

		return field.querySelector('.help-text').id + (Math.abs(off) <= 1 ? ' beside it' : ' off by ' + off);
	}).join(' | ')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)

	for _, window := range []struct {
		name    string
		width   int64
		options []chromedp.EmulateViewportOption
	}{
		{name: "a desktop", width: 1280},
		{name: "a telephone", width: 360, options: []chromedp.EmulateViewportOption{chromedp.EmulateMobile, chromedp.EmulateTouch}},
	} {
		p.run(window.name, chromedp.EmulateViewport(window.width, 780, window.options...))

		p.goToAddress("tickets")
		p.waitEvaluates("on "+window.name+", the mark beside a box without a name", besideTheirBoxes, "ticket-search-help beside it")
		p.goToAddress("changes/1/1/edit")
		p.waitEvaluates("on "+window.name+", the mark beside a box under its name", besideTheirBoxes, "workorder-account-help beside it")
		p.goToAddress("changes/1/copy")
		p.waitForText("#change-orders-said", "(2)")
		p.run("with its work orders", chromedp.Evaluate(`(({ withOrders }) => { if (!withOrders.checked) withOrders.click(); })(document.querySelector('#form-change').elements)`, nil))
		p.waitEvaluates("on "+window.name+", the mark beside the two boxes of a moment", besideTheirBoxes, "change-plan-help beside it")
	}
}
