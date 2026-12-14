//go:build firefox

package firefox

import (
	"fmt"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The keys WebDriver BiDi spells with a code point of its own, from the
// specification's table of them.
const (
	keyControl    = ""
	keyEscape     = ""
	keyArrowLeft  = ""
	keyArrowRight = ""
)

// Every key the legend on My account names does in Firefox what it does in
// Chrome - asked for by the maintainer on 2026-12-07, after Ctrl+S in the window
// that adds an account had Firefox save the page instead.
//
// Pressed through the browser's own input rather than dispatched in the page,
// because what is asked is what Firefox does with a key: one the application
// does not take runs Firefox's own shortcut - Save Page on Ctrl+S, quick find on
// /, a scroll on an arrow - and an event made in the page reaches none of them.
// Whether the application took a key is read from the event, after the
// application's listener has decided: Firefox acts on a key only where nobody
// prevented it.
func TestEveryShortcutActsInFirefox(t *testing.T) {
	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)

	// Somebody who works here and administers, the combined role the question
	// came from: the built-in administrator keeps no time, so N and S would have
	// no booking and no stopwatch to reach.
	post(t, b, "/api/v1/users", `{"name":"Erika","email":"erika@example.com",`+
		`"role":"user-admin","password":"erika-password-1"}`)
	post(t, b, "/api/v1/auth/logout", "null")

	b.goTo(app.BaseURL())
	signInAs(b, "erika@example.com", "erika-password-1")
	settleGreeting(b)
	b.listen()

	b.pressOnThePage("?")
	b.waitFor(`document.querySelector('#shortcuts-card')?.checkVisibility() === true`,
		"? did not show the legend")
	b.expectTaken("?")

	b.pressOnThePage("0")
	b.waitFor(`document.querySelector('#view-welcome')?.hidden === false`,
		"0 did not open the start screen")
	b.expectTaken("0")

	second := b.evalString(`offeredPlaces()[1]?.dataset.view ?? ''`)

	b.pressOnThePage("2")
	b.waitFor(fmt.Sprintf(`document.querySelector('.view:not([hidden])')?.id === 'view-%s'`, second),
		"2 did not open the second place in the bar")
	b.expectTaken("2")

	b.pressOnThePage("0")
	b.pressOnThePage("n")
	b.waitFor(`Boolean(document.activeElement?.closest('#booking-card form'))`,
		"n did not put the booking in hand")
	b.expectTaken("n")

	// From another screen s leads to the stopwatch without starting what nobody
	// sees start; on it, s presses Start, and then Stop and book.
	b.pressOnThePage("0")
	b.pressOnThePage("s")
	b.waitFor(`document.querySelector('#timer-card')?.checkVisibility() === true`,
		"s did not lead to the stopwatch")
	b.expectTaken("s")

	if started, _ := b.eval(`document.querySelector('#timer-stop')?.checkVisibility() === true`).(bool); started {
		t.Error("s started the clock from another screen")
	}

	b.pressOnThePage("s")
	b.waitFor(`document.querySelector('#timer-stop')?.checkVisibility() === true`,
		"s did not start the clock")

	// Held at the door, because a clock of a few seconds is refused on purpose;
	// what is asked is whether s presses it.
	b.eval(`(() => {
		document.addEventListener('click', (event) => {
			if (!event.target.closest?.('#timer-stop')) return;

			window.stopPressed = true;
			event.stopPropagation();
		}, { capture: true });

		return true;
	})()`)
	b.pressOnThePage("s")
	b.waitFor(`window.stopPressed === true`, "s did not press Stop and book")

	// Firefox's quick find takes every key after it, so a / left to it is not
	// one key lost but all of the following.
	b.pressOnThePage("/")
	b.waitFor(`document.activeElement?.type === 'search'`, "/ did not put the screen's search in hand")
	b.expectTaken("/")

	b.eval(`(() => {
		switchView('calendar');
		openTheTabOf(document.querySelector('#month-card'));
		return true;
	})()`)
	b.waitFor(`document.querySelector('#calendar-title')?.textContent.trim() !== ''`,
		"the calendar never named its month")

	month := b.evalString(`document.querySelector('#calendar-title').textContent.trim()`)

	b.pressOnThePage(keyArrowRight)
	b.waitFor(fmt.Sprintf(`document.querySelector('#calendar-title').textContent.trim() !== %q`, month),
		"→ did not turn the month on")
	b.expectTaken("ArrowRight")

	later := b.evalString(`document.querySelector('#calendar-title').textContent.trim()`)

	b.pressOnThePage("t")
	b.waitFor(fmt.Sprintf(`document.querySelector('#calendar-title').textContent.trim() === %q`, month),
		"t did not go back to this month")
	b.expectTaken("t")

	b.pressOnThePage(keyArrowLeft)
	b.waitFor(fmt.Sprintf(`![%q, %q].includes(document.querySelector('#calendar-title').textContent.trim())`,
		month, later), "← did not turn the month back")
	b.expectTaken("ArrowLeft")

	// Nothing under a window acts, and Esc closes it.
	b.eval(`(() => {
		confirmDialog({ title: 'A question', text: 'Asked by the case.' });
		return true;
	})()`)
	b.waitFor(`document.querySelector('.confirm-overlay')?.checkVisibility() === true`,
		"the question never opened")

	under := b.shownView()

	b.pressOnThePage("0")

	if view := b.shownView(); view != under {
		t.Errorf("0 moved the screen under a window from %q to %q", under, view)
	}

	b.press(keyEscape)
	b.waitFor(`!document.querySelector('.confirm-overlay')?.checkVisibility()`, "Esc did not close the window")

	// Ctrl+S in the window that adds an account - where the maintainer found it
	// saving the page - from the field being typed into. The letters typed are
	// what was typed, and none of them a shortcut.
	b.eval(`(() => { switchView('users'); return true; })()`)
	b.click("#user-new")
	b.waitFor(`document.activeElement === document.querySelector('#form-user').elements.name`,
		"the window that adds an account did not put its first field in hand")
	b.typeText("Sven")

	if name := b.evalString(`document.querySelector('#form-user').elements.name.value`); name != "Sven" {
		t.Errorf("typing Sven into the name left %q", name)
	}

	if view := b.shownView(); view != "users" {
		t.Errorf("typing Sven into the name opened %q", view)
	}

	fillTheAccount(b, "sven@example.com")
	b.press(keyControl, "s")
	b.expectTaken("s")
	b.waitFor(`(async () => (await api('/users')).items.some((user) => user.email === 'sven@example.com'))()`,
		"Ctrl+S in the name did not add the account")
	b.waitFor(`!document.querySelector('.form-overlay')`, "the window stayed open once the account was added")

	// And from the window itself, after a press on its heading has taken the
	// focus out of the fields: the window is what somebody is in.
	b.click("#user-new")
	b.waitFor(`document.activeElement === document.querySelector('#form-user').elements.name`,
		"the window that adds an account did not put its first field in hand")
	b.typeText("Tilda")
	fillTheAccount(b, "tilda@example.com")
	b.click("#user-form-title")

	if inAField, _ := b.eval(`Boolean(document.activeElement?.closest('#form-user input, #form-user select'))`).(bool); inAField {
		t.Fatal("a press on the window's heading left the focus in a field, so this asks nothing new")
	}

	b.press(keyControl, "s")
	b.expectTaken("s")
	b.waitFor(`(async () => (await api('/users')).items.some((user) => user.email === 'tilda@example.com'))()`,
		"Ctrl+S in the window, outside its fields, did not add the account")

	// The same press beside the fields of a card on the screen, once something
	// has been typed into it: the card somebody has begun is the one they are in.
	b.eval(`(() => {
		switchView('settings');
		openTheTabOf(document.querySelector('#form-working-times'));
		document.querySelector('#form-working-times').elements.dailyTargetHours.value = '';
		return true;
	})()`)
	b.click(`#form-working-times input[name="dailyTargetHours"]`)
	b.typeText("7")
	b.click("#form-working-times h2")
	b.press(keyControl, "s")
	b.expectTaken("s")
	b.waitFor(`[...document.querySelectorAll('#toast .toast-note.ok')]
		.some((note) => note.dataset.message === t('msg.workingTimesSaved', 'Working hours saved'))`,
		"Ctrl+S beside the fields of the working hours did not save them")

	// With nothing to save, the key says so rather than letting Firefox save the
	// page - and held down, every repeat is taken too, or the second one does.
	b.pressOnThePage("0")

	from := int(b.eval(`window.keysSeen.length`).(float64))

	b.holdDown(keyControl, "s", 3)

	var held []struct {
		Key    string `json:"key"`
		Taken  bool   `json:"taken"`
		Repeat bool   `json:"repeat"`
	}

	b.evalJSON(fmt.Sprintf(`JSON.stringify(window.keysSeen.slice(%d).filter((seen) => seen.key === 's'))`, from), &held)

	if len(held) != 3 {
		t.Errorf("Ctrl+S held down reached the page %d times, want 3", len(held))
	}

	for i, press := range held {
		if !press.Taken {
			t.Errorf("Ctrl+S held down was left to Firefox on keydown %d of %d (a repeat: %v)",
				i+1, len(held), press.Repeat)
		}
	}

	b.waitFor(`[...document.querySelectorAll('#toast .toast-note.info')].some((note) => note.dataset.message
		=== fillIn(t('keys.nothingToSave', 'Nothing to save here: {0}+S saves the form you are in.'),
			[APPLE_KEYBOARD ? '⌘' : t('keys.control', 'Ctrl')]))`,
		"Ctrl+S with nothing to save did not say so")
}

// holdDown holds a modifier and presses key down times over before letting go,
// which the browser hands the page as one keydown and its repeats.
func (b *browser) holdDown(modifier, key string, times int) {
	b.t.Helper()

	actions := []map[string]any{{"type": "keyDown", "value": modifier}}

	for range times {
		actions = append(actions, map[string]any{"type": "keyDown", "value": key})
	}

	actions = append(actions,
		map[string]any{"type": "keyUp", "value": key},
		map[string]any{"type": "keyUp", "value": modifier})

	b.call("input.performActions", map[string]any{
		"context": b.context,
		"actions": []map[string]any{{"type": "key", "id": "keyboard", "actions": actions}},
	})
}

// fillTheAccount puts an address, the ordinary role and a password into the
// window that adds an account, and the focus back in its name.
func fillTheAccount(b *browser, email string) {
	b.t.Helper()

	b.eval(fmt.Sprintf(`(() => {
		const form = document.querySelector('#form-user');
		form.elements.email.value = %q;
		form.elements.role.value = 'user';
		form.elements.password.value = 'a-password-of-its-own-1';
		form.elements.name.focus();
		return true;
	})()`, email))
}

// settleGreeting puts away what a first sign-in opens by itself, the walk
// through and the greeting screen, as the Chrome suite's settleWelcome does: the
// walk seals the page, and every key after it would go to the walk.
func settleGreeting(b *browser) {
	b.t.Helper()

	b.waitFor(`document.documentElement.dataset.greeted === 'yes'`, "the greeting was never decided")
	b.eval(`(() => { endTour(); return true; })()`)
	b.waitFor(`!document.querySelector('#tour-bubble')?.checkVisibility()`, "the walk through stayed up")
	b.eval(`(() => {
		if (document.querySelector('#view-welcome')?.hidden === false) {
			document.querySelector('#welcome-continue')?.click();
		}

		return true;
	})()`)
}

// listen records every key the page is handed, and whether the application took
// it. On the window, so it hears a key after the application's listener on the
// document has decided.
//
// It also takes, last of all, a Ctrl+S the application left alone, which Firefox
// would answer with Save Page: a file dialog on the desktop of whoever runs this,
// or on a runner with nobody to close it. What the application did with the key
// is recorded before that.
func (b *browser) listen() {
	b.t.Helper()

	b.eval(`(() => {
		window.keysSeen = [];
		window.addEventListener('keydown', (e) => {
			window.keysSeen.push({ key: e.key, taken: e.defaultPrevented, repeat: e.repeat });
			if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') e.preventDefault();
		});
		return true;
	})()`)
}

// expectTaken fails the case unless key is the last one the page was handed and
// the application took it, which keeps Firefox from doing anything with it.
func (b *browser) expectTaken(key string) {
	b.t.Helper()

	var last struct {
		Key   string `json:"key"`
		Taken bool   `json:"taken"`
	}

	b.evalJSON(`JSON.stringify(window.keysSeen.at(-1) ?? {})`, &last)

	switch {
	case last.Key != key:
		b.t.Errorf("the last key the page was handed is %q, want %q", last.Key, key)
	case !last.Taken:
		b.t.Errorf("the application left %s to Firefox, which then does with it what it does on any page", key)
	}
}

// press presses keys together, as somebody does: each down in turn, then up in
// the reverse order.
func (b *browser) press(keys ...string) {
	b.t.Helper()

	actions := make([]map[string]any, 0, 2*len(keys))

	for _, key := range keys {
		actions = append(actions, map[string]any{"type": "keyDown", "value": key})
	}

	for i := len(keys) - 1; i >= 0; i-- {
		actions = append(actions, map[string]any{"type": "keyUp", "value": keys[i]})
	}

	b.call("input.performActions", map[string]any{
		"context": b.context,
		"actions": []map[string]any{{"type": "key", "id": "keyboard", "actions": actions}},
	})
}

// pressOnThePage presses a key with nothing in hand, as somebody reading a
// screen would.
func (b *browser) pressOnThePage(key string) {
	b.t.Helper()

	b.eval(`(() => { document.activeElement?.blur(); return true; })()`)
	b.press(key)
}

// typeText types text a key at a time into whatever has the focus.
func (b *browser) typeText(text string) {
	b.t.Helper()

	for _, letter := range text {
		b.press(string(letter))
	}
}

// click presses the middle of an element with the mouse, so the focus moves
// the way a real press moves it - which a click() made in the page does not do.
func (b *browser) click(selector string) {
	b.t.Helper()

	var at struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	b.evalJSON(fmt.Sprintf(`(() => {
		const node = document.querySelector(%q);
		node.scrollIntoView({ block: 'center' });
		const box = node.getBoundingClientRect();
		return JSON.stringify({ x: box.left + box.width / 2, y: box.top + box.height / 2 });
	})()`, selector), &at)

	b.call("input.performActions", map[string]any{
		"context": b.context,
		"actions": []map[string]any{{
			"type":       "pointer",
			"id":         "mouse",
			"parameters": map[string]any{"pointerType": "mouse"},
			"actions": []map[string]any{
				{"type": "pointerMove", "x": int(at.X), "y": int(at.Y)},
				{"type": "pointerDown", "button": 0},
				{"type": "pointerUp", "button": 0},
			},
		}},
	})
}

// shownView names the screen on show by its id without "view-".
func (b *browser) shownView() string {
	b.t.Helper()

	return b.evalString(`document.querySelector('.view:not([hidden])')?.id.replace(/^view-/, '') ?? ''`)
}
