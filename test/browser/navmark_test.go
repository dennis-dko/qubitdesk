//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// TestAMarkTakesTheColourOfItsPlace holds the filled marks to the colours the
// maintainer chose with them on 2026-12-02: a tab's mark in the grey of its
// words and white on the current tab's neon, a place in the dock in the grey
// of its words and the one on screen in the accent, on its pill.
//
// Every mark carried the accent before, wherever it stood.
func TestAMarkTakesTheColourOfItsPlace(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a desktop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()
	p.run("open the customers", chromedp.Evaluate(`switchView('customers')`, nil))
	p.waitShown("#view-customers")

	// A button fades to its colour, and a mark takes its colour from the words:
	// read halfway, the current tab's mark is still the grey it was.
	settled := func(selector string) {
		p.waitFor(selector+" to settle", func() bool {
			var moving int

			p.run("look for what is still moving", chromedp.Evaluate(
				`document.querySelector('`+selector+`').getAnimations({ subtree: true }).length`, &moving))

			return moving == 0
		})
	}

	settled("#tabs")

	type colours struct {
		Idle     string `json:"idle"`
		IdleText string `json:"idleText"`
		Current  string `json:"current"`
		Accent   string `json:"accent"`
	}

	read := func(idle, current, mark string) colours {
		var got colours

		p.evalJSON(`JSON.stringify((() => {
			const idle = document.querySelector('`+idle+`');
			const current = document.querySelector('`+current+`');
			const accent = document.createElement('span');
			accent.style.color = 'var(--accent)';
			document.body.append(accent);
			const said = {
				idle: getComputedStyle(idle.querySelector('`+mark+`')).color,
				idleText: getComputedStyle(idle).color,
				current: getComputedStyle(current.querySelector('`+mark+`')).color,
				accent: getComputedStyle(accent).color,
			};
			accent.remove();
			return said;
		})())`, &got)

		return got
	}

	tabs := read(`#tabs .tab[data-view="tickets"]`, `#tabs .tab[aria-current="true"]`, ".tab-icon")

	if tabs.Idle != tabs.IdleText {
		t.Errorf("the tickets tab's mark is %s beside words in %s, want the words' colour", tabs.Idle, tabs.IdleText)
	}

	if tabs.Current != "rgb(255, 255, 255)" {
		t.Errorf("the current tab's mark is %s on its neon, want white", tabs.Current)
	}

	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.waitShown("#view-tickets")
	settled("#dock")

	dock := read(`#dock .dock-item[data-view="faq"]`, `#dock .dock-item[aria-current="true"]`, ".dock-icon")

	if dock.Idle != dock.IdleText {
		t.Errorf("the knowledge base's mark in the dock is %s beside words in %s, want the words' colour", dock.Idle, dock.IdleText)
	}

	if dock.Current != dock.Accent {
		t.Errorf("the mark of the place on screen in the dock is %s, want the accent %s", dock.Current, dock.Accent)
	}
}
