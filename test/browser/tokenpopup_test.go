//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// TestANewTokenIsShownOverTheScreen holds a new token's value to a window of
// its own.
//
// Asked for by the maintainer on 2026-12-01: popups like the import's wherever
// they make sense. A new token is one of the places - its value exists once, in
// the answer that made it, and the code beside it is held up to a telephone - and
// it stood on the card between the form that made it and the list of tokens.
// Done closes the window and forgets the value and the code, as leaving the
// screen and signing out always have.
func TestANewTokenIsShownOverTheScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("make a token", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#form-token", chromedp.ByID),
		chromedp.SendKeys(`#form-token input[name="name"]`, "Phone", chromedp.ByQuery),
		p.click(`#form-token button[type="submit"]`),
		chromedp.WaitVisible("#token-secret", chromedp.ByID))

	var shown struct {
		Covers  bool   `json:"covers"`
		Modal   bool   `json:"modal"`
		Value   string `json:"value"`
		Focused string `json:"focused"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const overlay = document.querySelector('#token-secret');
		const r = overlay.getBoundingClientRect();
		const dialog = overlay.querySelector('[role="dialog"]');

		return {
			covers: r.left <= 0 && r.top <= 0 && r.right >= innerWidth && r.bottom >= innerHeight,
			modal: Boolean(dialog) && dialog.getAttribute('aria-modal') === 'true',
			value: document.querySelector('#token-secret-value').textContent.trim(),
			focused: document.activeElement?.id ?? '',
		};
	})())`, &shown)

	if !shown.Covers || !shown.Modal || shown.Value == "" {
		t.Errorf("the new token is shown %+v, want its value in a modal window covering the screen", shown)
	}

	if shown.Focused != "token-secret-done" {
		t.Errorf("the focus is on %q when the token is shown, want the way out of its window", shown.Focused)
	}

	p.run("done", p.click("#token-secret-done"))

	if p.visible("#token-secret") || p.text("#token-secret-value") != "" {
		t.Errorf("after Done the window is open %v and the value %q is still in the document",
			p.visible("#token-secret"), p.text("#token-secret-value"))
	}

	// A press beside the window is a way out as well, since 2026-12-01, and it
	// forgets the value as Done does.
	p.run("make another", chromedp.SendKeys(`#form-token input[name="name"]`, "Tablet", chromedp.ByQuery),
		p.click(`#form-token button[type="submit"]`),
		chromedp.WaitVisible("#token-secret", chromedp.ByID),
		chromedp.MouseClickXY(8, 400))
	p.waitGone("#token-secret")

	if value := p.text("#token-secret-value"); value != "" {
		t.Errorf("a press beside the window closed it with the value %q still in the document", value)
	}
}
