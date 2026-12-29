//go:build browser

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// chooseOption picks a value from a select, once that value is there to pick.
//
// A select is in the markup from the start and its options arrive with a
// loader, so there is a window in which the element exists and is empty.
// chromedp's SetValue inside that window fails with "could not set value on
// node", which reads as a broken control rather than a case that arrived early -
// and it does so rarely enough to look like a different bug each time.
//
// The choice sends input and change, as a person's does - SetValue dispatches
// both - so a caller sends no change of its own. A second one runs the listener
// twice: on the account picker that was a second refresh, which settled does
// not wait for, and a case counting one held answer found two.
func (p *page) chooseOption(selector, value string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(waitPatience)

		for {
			var ready bool

			if err := chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(
				`Boolean(document.querySelector(%q)?.querySelector('option[value=%q]'))`,
				selector, value), &ready)); err != nil {
				return err
			}

			if ready {
				return chromedp.Run(ctx, chromedp.SetValue(selector, value, chromedp.ByQuery))
			}

			if time.Now().After(deadline) {
				return fmt.Errorf("%s never offered the option %q", selector, value)
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
}

// tickRoles ticks exactly these roles in the account form once it offers them,
// pressing each switch that has to change, as somebody does.
func (p *page) tickRoles(names ...string) chromedp.Action {
	wanted, _ := json.Marshal(names)

	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(waitPatience)

		for {
			var ready bool

			if err := chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(`%s.every((name) =>
				document.querySelector('#form-user input[name=roles][value="' + name + '"]'))`, wanted),
				&ready)); err != nil {
				return err
			}

			if ready {
				return chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(`(() => {
					const wanted = %s;
					for (const box of document.querySelectorAll('#form-user input[name=roles]')) {
						if (box.checked !== wanted.includes(box.value)) box.click();
					}
				})()`, wanted), nil))
			}

			if time.Now().After(deadline) {
				return fmt.Errorf("the account form never offered the roles %v", names)
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
}

// standsStill waits until the page has stopped moving what the expression names.
//
// A press goes down and comes up in two messages, and a page that is scrolling
// smoothly carries the thing away between them: the press ends on whatever came
// under the pointer instead, and nothing says so. On a page slowed down sixfold
// 7 of 48 presses went down on the button and came up beside it, and that is how
// a ticket's correction was never sent in a run of the whole suite.
//
// Counted in frames rather than in milliseconds, because a busy machine draws
// none for a while and a page about to move looks as if it stood. The limit is
// for what never stands still, and for a page in the background, which draws
// nothing at all.
func standsStill(expression string) chromedp.Action {
	return chromedp.Evaluate(`(async () => {
		const until = performance.now() + 2000;
		const drawn = () => new Promise((next) => {
			requestAnimationFrame(next);
			setTimeout(next, 2000);
		});
		const where = () => {
			try {
				const { x, y } = (`+expression+`).getBoundingClientRect();
				return x + ' ' + y;
			} catch {
				// Drawn again at this moment, which is not standing still.
				return null;
			}
		};

		for (let last = null, still = 0; still < 6 && performance.now() < until;) {
			await drawn();

			const now = where();
			still = now !== null && now === last ? still + 1 : 0;
			last = now;
		}
	})()`, nil, awaitPromise)
}

// tap puts a finger on the middle of what the selector names, and lifts it.
//
// Brought into view only once the page stands still. A window made a telephone's is laid out anew, and
// what was scrolled to before that stood 500 pixels below its foot: the finger came down on nothing, and
// the case said that the page had not answered it. So what lies under the finger is asked first.
func (p *page) tap(selector string) {
	p.t.Helper()

	named := `document.querySelector(` + jsString(selector) + `)`

	p.run("bring "+selector+" into view", standsStill(named),
		chromedp.Evaluate(named+`.scrollIntoView({ block: 'center' })`, nil), standsStill(named))

	var at struct {
		X, Y float64
		On   string
	}

	p.evalJSON(`JSON.stringify((() => {
		const { x, y, width, height } = `+named+`.getBoundingClientRect();
		const [X, Y] = [x + width / 2, y + height / 2];
		const under = document.elementFromPoint(X, Y);
		return { X, Y, On: `+named+`.contains(under) ? '' : under?.outerHTML.slice(0, 80) ?? 'nothing' };
	})())`, &at)

	if at.On != "" {
		p.t.Fatalf("a finger on %s comes down on %s", selector, at.On)
	}

	p.run("tap "+selector, chromedp.ActionFunc(func(ctx context.Context) error {
		if err := input.DispatchTouchEvent(input.TouchStart, []*input.TouchPoint{{X: at.X, Y: at.Y}}).Do(ctx); err != nil {
			return err
		}

		return input.DispatchTouchEvent(input.TouchEnd, []*input.TouchPoint{}).Do(ctx)
	}))
}

// click scrolls an element clear of the sticky top bar, then clicks it.
//
// chromedp scrolls a target to the top of the viewport, which is where the top
// bar is - so the click lands on a navigation tab instead. Centring it first is
// what a person does by scrolling naturally, and so is waiting for the page to
// stop.
//
// A row's action that waits behind the row's ⋯ is pressed as a person presses
// it: the ⋯ first, with a click of its own, and then the action in the menu
// it opened. See foldRowActions; a table whose rows offer one action keeps it
// in the row, where this clicks it as it clicks anything else. One of a record's
// own actions its line had no room for is pressed by the line standing for it in
// that line's menu; see keepOnOneLine.
func (p *page) click(selector string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		var (
			behind, open bool
			stoodFor     string
		)

		named := fmt.Sprintf(`document.querySelector(%q)`, selector)

		if err := chromedp.Run(ctx,
			chromedp.WaitReady(selector, chromedp.ByQuery),
			chromedp.Evaluate(`Boolean(`+named+`.closest('.row-menu'))`, &behind),
			chromedp.Evaluate(named+`.matches('.behind') ? `+named+`.id : ''`, &stoodFor),
		); err != nil {
			return err
		}

		if stoodFor != "" {
			return p.click(fmt.Sprintf(`[data-for=%q]`, stoodFor)).Do(ctx)
		}

		if !behind {
			return chromedp.Run(ctx,
				chromedp.WaitVisible(selector, chromedp.ByQuery),
				chromedp.Evaluate(named+`.scrollIntoView({block: 'center'})`, nil),
				standsStill(named),
				chromedp.Click(selector, chromedp.ByQuery),
			)
		}

		more := named + `.closest('.row-menu').previousElementSibling`

		if err := chromedp.Evaluate(named+`.closest('.row-menu').matches(':popover-open')`, &open).Do(ctx); err != nil {
			return err
		}

		if !open {
			if err := chromedp.Run(ctx,
				chromedp.WaitVisible(more, chromedp.ByJSPath),
				chromedp.Evaluate(more+`.scrollIntoView({block: 'center'})`, nil),
				standsStill(more),
				chromedp.Click(more, chromedp.ByJSPath),
			); err != nil {
				return err
			}
		}

		return chromedp.Run(ctx,
			chromedp.WaitVisible(selector, chromedp.ByQuery),
			standsStill(named),
			chromedp.Click(selector, chromedp.ByQuery),
		)
	})
}

// keystrokes are what one key sends as a keyboard sends it, which chromedp's own KeyEvent
// does not: a sign follows a key only where the page has not taken the key for itself, and
// none does while Ctrl is held.
func keystrokes(key string, held input.Modifier) []chromedp.Action {
	var events []chromedp.Action

	for _, event := range kb.Encode([]rune(key)[0]) {
		event.Modifiers |= held

		switch {
		case event.Type == input.KeyDown:
			event.Type = input.KeyRawDown
		case event.Type == input.KeyChar && held&input.ModifierCtrl != 0:
			continue
		}

		events = append(events, event)
	}

	return events
}

// pressSignOut presses the way out where the bar keeps it, behind the account's
// name, opening that first when it is closed. Where authentication is off there
// is no way out to press, and this waits for one as a click on it would.
func pressSignOut() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		var where string

		// Behind the round on the bar on a wide screen, and at the foot of More's
		// sheet on a telephone, where the round stands in More's place.
		if err := chromedp.Evaluate(`(() => {
			const out = document.querySelector('#logout');
			if (out && out.checkVisibility()) return '';
			return document.querySelector('#who').checkVisibility() ? '#who' : '#nav-toggle';
		})()`, &where).Do(ctx); err != nil {
			return err
		}

		if where != "" {
			if err := pressWhereItReaches(ctx, where); err != nil {
				return err
			}
		}

		return pressWhereItReaches(ctx, "#logout")
	})
}

// pressWhereItReaches presses an element once it stands still and a press at its
// middle would reach it rather than whatever lies over it.
//
// Visible is not enough. A press aimed at the way out while something lay over
// it - More's sheet still settling, the dock coming back - reached that instead,
// and the sheet stayed open with nothing sent: twice in CI on 2026-12-11, each a
// case waiting out its patience for a sign-in screen nobody had asked for. The
// element is brought into view at once, so no smooth scroll moves it after its
// middle has been read, and held to two frames in the same place.
func pressWhereItReaches(ctx context.Context, selector string) error {
	var blocked string

	if err := chromedp.Run(ctx,
		chromedp.WaitVisible(selector, chromedp.ByQuery),
		chromedp.Evaluate(fmt.Sprintf(`(async () => {
			const element = document.querySelector(%q);
			const frames = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
			const middle = () => {
				const box = element.getBoundingClientRect();
				return [box.x + box.width / 2, box.y + box.height / 2];
			};

			element.scrollIntoView({ block: 'center', behavior: 'instant' });

			let last = '';

			for (let i = 0; i < 150; i++) {
				const [x, y] = middle();
				const hit = document.elementFromPoint(x, y);
				const at = x + ',' + y;

				if (at === last && hit && element.contains(hit)) return '';

				last = at;
				await frames();
			}

			const hit = document.elementFromPoint(...middle());

			return hit ? hit.tagName.toLowerCase() + (hit.id ? '#' + hit.id : '') : 'nothing';
		})()`, selector), &blocked, awaitPromise)); err != nil {
		return err
	}

	if blocked != "" {
		return fmt.Errorf("%s never stood still where a press would reach it; a press at its middle reaches %s",
			selector, blocked)
	}

	return chromedp.Run(ctx, chromedp.Click(selector, chromedp.ByQuery))
}

// drag takes hold of the middle of an element, moves the pointer and lets go.
//
// Real input rather than a call to the page's own functions: what is being asked
// about here is whether a corner of the selection can be grabbed and pulled, and
// a test that sets the selection directly would pass with nothing wired to the
// corner at all.
//
// Moved in steps, because one jump from press to release is not a drag: the
// handler that follows the pointer only hears about positions it is told about.
func (p *page) drag(selector string, dx, dy float64) {
	p.t.Helper()

	var at struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const r = document.querySelector(%q).getBoundingClientRect();

		return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
	})())`, selector), &at)

	moves := []chromedp.Action{
		chromedp.MouseEvent(input.MousePressed, at.X, at.Y,
			chromedp.ButtonType(input.Left), chromedp.ClickCount(1)),
	}

	const steps = 6

	for step := 1; step <= steps; step++ {
		share := float64(step) / steps

		moves = append(moves, chromedp.MouseEvent(input.MouseMoved,
			at.X+dx*share, at.Y+dy*share, chromedp.ButtonType(input.Left)))
	}

	moves = append(moves, chromedp.MouseEvent(input.MouseReleased, at.X+dx, at.Y+dy,
		chromedp.ButtonType(input.Left), chromedp.ClickCount(1)))

	p.run("drag "+selector, moves...)
}

// chooseLanguage switches the interface language and waits for what that starts.
//
// The language is chosen on My account's profile and kept when that card is
// saved, and the save is followed by a reload of every screen - which refills every form on its way past. A case that
// switches language and types straight afterwards is racing that reload: on a
// slow run the answer lands after the typing and puts the fields back the way
// the server has them, and the case then fails complaining about a value it set
// itself. That is what "„“ ist keine Datenbank" was, in a case that had
// just chosen postgres.
//
// So the switch is not finished when the labels change; it is finished when
// that reload has drawn every screen again.
func (p *page) chooseLanguage(code string) {
	p.t.Helper()

	p.run("switch the language to "+code, p.chooseOption("#language-picker", code), saveTheAppearance())
	p.atRest()

	// Waited on the effect rather than on the requests. atRest says nothing is in
	// flight, and applying a language is not a request - the choice is saved,
	// refreshAll follows, and applyLanguage runs inside it. A case that read the
	// screen as soon as the traffic stopped could read it before the words
	// changed, and did: a form correcting an entry was still showing its German
	// labels one line after the switch back to English, on a loaded runner and
	// never here.
	//
	// documentElement.lang is what applyLanguage sets, so it is the same fact the
	// words are drawn from.
	deadline := time.Now().Add(waitPatience)

	var applied string

	for time.Now().Before(deadline) {
		p.run("wait for the page to be in "+code, chromedp.Evaluate(
			`document.documentElement.lang`, &applied))

		if applied == code {
			// And then on the end of the reload that applied it, which is a later
			// moment. The language is applied as refreshAll's first loader answers,
			// and the cards are drawn by the ones after it - in a chain where the
			// counter atRest reads stands at zero between two links, because api()
			// lowers it once the headers are in and before the body is read. A case
			// that read the logging card's sentence as soon as the page said "de"
			// read it in English, on a CI runner and never here. refreshAll takes
			// data-loaded back before it applies the language, so once the
			// language is in force, settled waits for that same pass to end.
			p.settled()

			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	p.t.Fatalf("the page never came up in %q; it is in %q", code, applied)
}
