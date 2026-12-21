//go:build firefox

package firefox

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// Ctrl held alone a moment puts each key on what it acts on in Firefox as it
// does in Chrome: not on a tap, staying once Ctrl is let go, gone at the next
// key, which goes on to do what it does - and in a field, only the blue one on
// the button Ctrl+S presses.
//
// Held through the browser's own input rather than dispatched in the page,
// because what is asked is what Firefox hands the page while Ctrl is down: an
// event made in the page proves only the page's own listener.
func TestHoldingCtrlShowsTheKeysInFirefox(t *testing.T) {
	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)

	// An agent, who opens tickets, so a new ticket has its key.
	createAccount(t, b, "sven@example.com")
	post(t, b, "/api/v1/auth/logout", "null")

	b.goTo(app.BaseURL())
	signInAs(b, "sven@example.com", "sven-password-1")
	settleGreeting(b)

	// The window is the page and the browser's own bar, so the new ticket's
	// heading, which N names, is brought into the middle: a cap stands only on
	// what can be seen, and the whole form no longer fits, holding the fields an
	// installation ships.
	b.eval(`(() => {
		switchView('tickets');
		document.querySelector('#ticket-form-title').scrollIntoView({ block: 'center' });
		document.activeElement?.blur();
		return true;
	})()`)
	b.waitFor(`document.querySelector('#view-tickets')?.hidden === false`, "the tickets never opened")

	b.press(keyControl)
	time.Sleep(600 * time.Millisecond)

	if caps := b.capsShown(); len(caps) != 0 {
		t.Errorf("a tap of Ctrl brought up the caps %q", capKeys(caps))
	}

	b.keyDown(keyControl)
	b.waitFor(`['0', '1', 'N'].every((key) => [...document.querySelectorAll('#key-caps .key-cap')]
		.some((cap) => cap.textContent === key))`, "Ctrl held in Firefox did not bring up the caps for 0, 1 and N")
	b.keyUp(keyControl)

	held := b.capsShown()
	first := b.evalString(`offeredPlaces()[0].dataset.view`)
	second := b.evalString(`offeredPlaces()[1]?.dataset.view ?? ''`)

	if one, ok := capFor(held, "1"); !ok || !standsOn(one, b.corner(`#tabs .tab[data-view="`+first+`"]`)) {
		t.Errorf("the cap for 1 is %+v, want it on the corner of the first place, %s", one, first)
	}

	for _, c := range held {
		if c.Blue {
			t.Errorf("the cap %q is blue with nothing in hand", c.Text)
		}
	}

	time.Sleep(300 * time.Millisecond)

	if after := b.capsShown(); len(after) != len(held) {
		t.Errorf("letting go of Ctrl left the caps %q of %q", capKeys(after), capKeys(held))
	}

	b.press("2")
	b.waitFor(`document.querySelectorAll('#key-caps .key-cap').length === 0`, "2 left the caps up in Firefox")

	if view := b.shownView(); view != second {
		t.Errorf("2 with the caps up opened %q, want the second place, %q", view, second)
	}

	b.eval(`(() => { switchView('tickets'); return true; })()`)
	b.waitFor(`document.querySelector('#view-tickets')?.hidden === false`, "the tickets never opened again")
	b.eval(`(() => {
		document.querySelector('#ticket-submit').scrollIntoView({ block: 'center' });
		document.querySelector('#form-ticket input[name="title"]').focus({ preventScroll: true });
		return true;
	})()`)
	b.waitFor(`document.activeElement?.name === 'title'`, "a new ticket's title never took the focus in Firefox")
	b.keyDown(keyControl)
	b.waitFor(`document.querySelectorAll('#key-caps .key-cap').length > 0`, "Ctrl held in a field brought up no caps in Firefox")
	b.keyUp(keyControl)

	typing := b.capsShown()
	saves := b.evalString(`APPLE_KEYBOARD ? '⌘S' : controlKey() + '+S'`)

	if len(typing) != 1 || !typing[0].Blue || typing[0].Text != saves ||
		!standsOn(typing[0], b.corner(`#ticket-submit`)) {
		t.Errorf("in a field the caps are %+v, want the one blue %s on the new ticket's corner", typing, saves)
	}
}

// shownCap is a cap on the screen: its key, its middle, and whether it is the
// blue one.
type shownCap struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Blue bool    `json:"blue"`
}

// capsShown reads the caps standing on the screen, in the order they were drawn.
func (b *browser) capsShown() []shownCap {
	b.t.Helper()

	var caps []shownCap

	b.evalJSON(`JSON.stringify([...document.querySelectorAll('#key-caps .key-cap')].map((cap) => {
		const r = cap.getBoundingClientRect();
		return { text: cap.textContent, x: r.left + r.width / 2, y: r.top + r.height / 2, blue: cap.classList.contains('with-control') };
	}))`, &caps)

	return caps
}

// capKeys names the keys of caps.
func capKeys(caps []shownCap) []string {
	keys := make([]string, len(caps))

	for i, c := range caps {
		keys[i] = c.Text
	}

	return keys
}

// capFor finds the cap for a key, and whether there is one.
func capFor(caps []shownCap, key string) (shownCap, bool) {
	i := slices.IndexFunc(caps, func(c shownCap) bool { return c.Text == key })
	if i < 0 {
		return shownCap{}, false
	}

	return caps[i], true
}

// corner is where a cap's middle stands on a control's top right corner.
func (b *browser) corner(selector string) [2]float64 {
	b.t.Helper()

	var at [2]float64

	b.evalJSON(`JSON.stringify((() => {
		const r = document.querySelector('`+selector+`').getBoundingClientRect();
		return [r.right - 6, r.top + 2];
	})())`, &at)

	return at
}

// standsOn says whether a cap stands where it was meant to, to the rounding of
// a pixel.
func standsOn(c shownCap, at [2]float64) bool {
	return math.Abs(c.X-at[0]) < 1.5 && math.Abs(c.Y-at[1]) < 1.5
}

// keyDown presses a key and keeps it down, as somebody holding it does, until
// keyUp lets it go.
func (b *browser) keyDown(key string) {
	b.t.Helper()

	b.call("input.performActions", map[string]any{
		"context": b.context,
		"actions": []map[string]any{{"type": "key", "id": "keyboard",
			"actions": []map[string]any{{"type": "keyDown", "value": key}}}},
	})
}

func (b *browser) keyUp(key string) {
	b.t.Helper()

	b.call("input.performActions", map[string]any{
		"context": b.context,
		"actions": []map[string]any{{"type": "key", "id": "keyboard",
			"actions": []map[string]any{{"type": "keyUp", "value": key}}}},
	})
}
