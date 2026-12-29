//go:build browser

package browser

import (
	"context"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/css"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// TestATappedButtonLooksAsItDidOnceTheFingerLifts holds a telephone to what the
// maintainer asked for on 2026-12-02: a tapped button went grey and stayed grey -
// in the dark theme grey with white words - until something else was touched,
// because a tap leaves the element hovered and the hover look was not kept for a
// pointer that hovers.
//
// The tap is made with touch events, not a click, because a click from the
// protocol arrives as a mouse and a mouse is allowed its hover look. What it
// leaves hovered is held so by the case: a telephone keeps it until something else
// is touched, but Chrome tapped by the protocol takes it off again with the next
// frame that changes the layout, before the question arrived or after it.
func TestATappedButtonLooksAsItDidOnceTheFingerLifts(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))

	var hoverNone bool

	p.run("ask the media", chromedp.Evaluate(`matchMedia('(hover: none)').matches`, &hoverNone))

	if !hoverNone {
		t.Fatal("the telephone does not report (hover: none), so this case would measure nothing")
	}

	p.run("open the knowledge base", chromedp.Evaluate(`switchView('faq')`, nil))
	p.waitShown("#view-faq")

	type look struct {
		Background string `json:"background"`
		Color      string `json:"color"`
		Transform  string `json:"transform"`
		Hovered    bool   `json:"hovered"`
	}

	var button []*cdp.Node

	p.run("find the button", css.Enable(),
		chromedp.Nodes(`#form-faq-search button[type="submit"]`, &button, chromedp.ByQuery))

	hold := func(states ...string) {
		p.run("hold the button in a state", css.ForcePseudoState(button[0].NodeID, append([]string{}, states...)))
	}

	read := func() look {
		p.waitFor("the button to settle", func() bool {
			var moving int

			p.run("look for what is still moving", chromedp.Evaluate(
				`document.querySelector('#form-faq-search button[type="submit"]').getAnimations().length`, &moving))

			return moving == 0
		})

		var got look

		p.evalJSON(`JSON.stringify((() => {
			const button = document.querySelector('#form-faq-search button[type="submit"]');
			const style = getComputedStyle(button);
			return { background: style.backgroundColor, color: style.color,
				transform: style.transform, hovered: button.matches(':hover') };
		})())`, &got)

		return got
	}

	for _, theme := range []string{"light", "dark"} {
		p.run("the "+theme+" theme", chromedp.Evaluate(`setThemePreference('`+theme+`'); true`, nil))
		p.run("to the top", chromedp.Evaluate(`window.scrollTo(0, 0); true`, nil))

		rest := read()

		var box struct{ X, Y float64 }

		p.evalJSON(`JSON.stringify((() => {
			const r = document.querySelector('#form-faq-search button[type="submit"]').getBoundingClientRect();
			return { X: r.x + r.width / 2, Y: r.y + r.height / 2 };
		})())`, &box)

		p.run("tap Find", chromedp.ActionFunc(func(ctx context.Context) error {
			if err := input.DispatchTouchEvent(input.TouchStart, []*input.TouchPoint{{X: box.X, Y: box.Y}}).Do(ctx); err != nil {
				return err
			}

			return input.DispatchTouchEvent(input.TouchEnd, []*input.TouchPoint{}).Do(ctx)
		}))

		hold("hover")

		after := read()

		hold()

		// Or this case is not looking at the state the fault lived in.
		if !after.Hovered {
			t.Fatalf("%s: the button is not held hovered, so nothing here asks the question", theme)
		}

		if after.Background != rest.Background || after.Color != rest.Color || after.Transform != rest.Transform {
			t.Errorf("%s: a tapped button stays %+v after the finger lifts, want how it looked before, %+v",
				theme, after, rest)
		}
	}
}
