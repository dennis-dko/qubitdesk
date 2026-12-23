//go:build browser

package browser

import (
	"fmt"
	"slices"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// The keyboard takes somebody to the places their role has, under the digits the
// legend on My account's Privacy & help gives them, and to the start screen with
// 0 - asked for by the maintainer on 2026-12-07, with that legend. None of it acts
// on the sign-in screen, in a field somebody is typing into, under a window or a
// menu, or during the tour.
func TestTheKeyboardGoesWhereTheLegendSays(t *testing.T) {
	t.Parallel()

	p := open(t)

	// Read rather than looked at: the application is not drawn at all while the
	// sign-in screen is up, so nothing behind it can be seen to move.
	behind := p.shownView()

	if behind == "settings" {
		t.Fatal("My account is the screen behind the sign-in screen already, so ? cannot be seen to open it")
	}

	p.pressOnThePage("?")

	if view := p.shownView(); view != behind {
		t.Errorf("? turned the screen behind the sign-in screen from %q to %q", behind, view)
	}

	p.readyWorker()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	p.pressOnThePage("?")
	p.waitShown("#shortcuts-card")

	if view := p.shownView(); view != "settings" {
		t.Errorf("? showed the legend on %q, want My account", view)
	}

	type legendRow struct {
		Keys []string `json:"keys"`
		What string   `json:"what"`
	}

	var legend struct {
		Places []string    `json:"places"`
		Names  []string    `json:"names"`
		Rows   []legendRow `json:"rows"`
	}

	p.evalJSON(`JSON.stringify({
		places: [...document.querySelectorAll('#tabs .tab[data-view]')]
			.filter((tab) => !tab.hidden).map((tab) => tab.dataset.view),
		names: [...document.querySelectorAll('#tabs .tab[data-view]')]
			.filter((tab) => !tab.hidden).map((tab) => tab.textContent.trim()),
		rows: [...document.querySelectorAll('#shortcut-legend > div')].map((row) => ({
			keys: [...row.querySelectorAll('kbd')].map((key) => key.textContent.trim()),
			what: row.querySelector('dd')?.textContent.trim() ?? '',
		})),
	})`, &legend)

	if len(legend.Places) < 3 {
		t.Fatalf("the agent has the places %v, too few to tell one digit from another", legend.Places)
	}

	// Each place the account has under its digit, in the order the bar shows them.
	for i, name := range legend.Names {
		digit := fmt.Sprint(i + 1)

		if !slices.ContainsFunc(legend.Rows, func(row legendRow) bool {
			return slices.Equal(row.Keys, []string{digit}) && row.What == name
		}) {
			t.Errorf("the legend does not give %q the key %s; it reads %+v", name, digit, legend.Rows)
		}
	}

	p.pressOnThePage("2")

	if view := p.shownView(); view != legend.Places[1] {
		t.Errorf("2 opened %q, want the second place, %q", view, legend.Places[1])
	}

	p.pressOnThePage("0")

	if view := p.shownView(); view != "welcome" {
		t.Errorf("0 opened %q, want the start screen", view)
	}

	// Not with Ctrl, Alt or Command held, which are the browser's: Ctrl+2 is its
	// second tab. Dispatched rather than pressed, so the browser does nothing
	// with them either.
	p.run("press 2 with each of them held", chromedp.Evaluate(`(() => {
		document.activeElement?.blur();

		for (const held of ['ctrlKey', 'altKey', 'metaKey']) {
			document.body.dispatchEvent(new KeyboardEvent('keydown',
				{ key: '2', bubbles: true, cancelable: true, [held]: true }));
		}

		return true;
	})()`, nil))

	if view := p.shownView(); view != "welcome" {
		t.Errorf("2 with Ctrl, Alt or Command held opened %q", view)
	}

	// A digit typed into a field is what was typed.
	p.beginATicket()
	p.run("type 2 into a ticket's title", chromedp.SendKeys(`#form-ticket input[name="title"]`, "2",
		chromedp.ByQuery))

	if view := p.shownView(); view != "ticket-form" {
		t.Errorf("a 2 typed into a ticket's title opened %q", view)
	}

	// elsewhere is the digit of a place other than the screen on show, so a key
	// that went through would be seen to.
	elsewhere := func() string {
		t.Helper()

		shown := p.shownView()

		for i, place := range legend.Places {
			if place != shown && i < 9 {
				return fmt.Sprint(i + 1)
			}
		}

		t.Fatalf("every place is %q", shown)

		return ""
	}

	stays := func(under string) {
		t.Helper()

		before := p.shownView()
		p.pressOnThePage(elsewhere())

		if view := p.shownView(); view != before {
			t.Errorf("a digit moved the screen under %s from %q to %q", under, before, view)
		}
	}

	p.run("ask something", chromedp.Evaluate(`confirmDialog({ title: 'A question', text: 'Asked by the case.' }); true`, nil))
	p.waitShown(".confirm-overlay")
	stays("a window")
	p.run("close the window", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".confirm-overlay")

	// The tour shows the screens itself.
	p.run("start the tour", chromedp.Evaluate(`startTour()`, nil, awaitPromise))
	p.waitShown("#tour-bubble")
	stays("the tour")
	p.run("end the tour", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#tour-bubble")

	p.run("open the account's menu", p.click("#who"))
	p.waitShown("#logout")
	stays("the account's menu")
	p.run("close the account's menu", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#logout")

	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open More", p.click("#nav-toggle"))
	p.waitEvaluates("More's sheet", `String(navigationMenuIsOpen())`, "true")
	stays("More's sheet")
}

// Two things are done from the keyboard: a ticket begun from any screen, and the
// screen's search - and Ctrl+S saves the form somebody is in, where the form has
// a Save button.
func TestTheKeyboardBeginsATicketSearchesAndSaves(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	// n: a new ticket's first field, from any screen.
	p.pressOnThePage("0")
	p.pressOnThePage("n")

	var ticket struct {
		View  string `json:"view"`
		Ready bool   `json:"ready"`
	}

	// The attribute, because the ticket's form holds a field named id, which is
	// what form.id answers with there.
	p.evalJSON(`JSON.stringify({
		view: document.querySelector('.view:not([hidden])')?.id ?? '',
		ready: document.activeElement?.form?.getAttribute('id') === 'form-ticket'
			&& document.activeElement.checkVisibility(),
	})`, &ticket)

	if ticket.View != "view-ticket-form" || !ticket.Ready {
		t.Errorf("n left %q on show with a new ticket ready for typing %v, want the form one is opened with",
			ticket.View, ticket.Ready)
	}

	// /: the screen's search.
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.pressOnThePage("/")
	p.waitEvaluates("the search in hand",
		`(document.activeElement?.form?.getAttribute('id') ?? '') + ':' + (document.activeElement?.name ?? '')`,
		"form-ticket-filter:text")

	// Ctrl+S in a search, which saves nothing although it has a button: the search
	// is not sent off, and the key says there is nothing to save rather than
	// leaving the browser to save the page.
	p.run("listen to the search", chromedp.Evaluate(`document.querySelector('#form-ticket-filter')
		.addEventListener('submit', () => { window.searchSent = true; }); true`, nil))
	p.run("press Ctrl+S in the search", chromedp.KeyEvent("s", chromedp.KeyModifiers(input.ModifierCtrl)))
	p.waitEvaluates("the answer that there is nothing to save", nothingToSave, "true")

	var sent bool

	p.run("read whether the search was sent", chromedp.Evaluate(`window.searchSent === true`, &sent))

	if sent {
		t.Error("Ctrl+S sent off the tickets' search, which saves nothing")
	}

	// Ctrl+S saves the card the focus is in, as its Save button does - once,
	// however long it is held, because held over a new ticket it would open one
	// for every repeat; and not with Shift, which is Firefox's screenshot.
	p.run("open My account", p.openFromTheAccount("settings"))
	p.run("open its profile", p.click(`#settings-tabs [data-card-tab="profile"]`))
	p.run("choose dark", p.chooseOption("#theme-picker", "dark"))
	p.run("count what is sent", chromedp.Evaluate(`document.querySelector('#appearance-card')
		.addEventListener('submit', () => { window.appearanceSent = (window.appearanceSent ?? 0) + 1; }); true`, nil))
	p.run("hold Ctrl+S down, and press Ctrl+Shift+S", chromedp.Evaluate(`(() => {
		const picker = document.querySelector('#theme-picker');
		picker.focus();

		picker.dispatchEvent(new KeyboardEvent('keydown',
			{ key: 's', ctrlKey: true, repeat: true, bubbles: true, cancelable: true }));
		picker.dispatchEvent(new KeyboardEvent('keydown',
			{ key: 'S', ctrlKey: true, shiftKey: true, bubbles: true, cancelable: true }));

		return true;
	})()`, nil))

	var times int

	p.run("read how often the card was sent", chromedp.Evaluate(`window.appearanceSent ?? 0`, &times))

	if times != 0 {
		t.Errorf("a held Ctrl+S and Ctrl+Shift+S sent the card %d times, want none", times)
	}

	p.run("save it from the keyboard", chromedp.Focus("#theme-picker", chromedp.ByQuery),
		chromedp.KeyEvent("s", chromedp.KeyModifiers(input.ModifierCtrl)))
	p.waitEvaluates("the dark appearance", `document.documentElement.dataset.themePreference`, "dark")
	p.waitEvaluates("the card sent once", `String(window.appearanceSent)`, "1")

	// Never a form under a window, which the window is there to keep out of
	// reach: a question asked over the card, with the key pressed in the card.
	// A submit is dispatched inside the press, so the count is read at once.
	var again int

	p.run("press Ctrl+S in the card under a question", chromedp.Evaluate(`(() => {
		confirmDialog({ title: 'A question', text: 'Asked by the case.' });
		document.querySelector('#theme-picker').dispatchEvent(new KeyboardEvent('keydown',
			{ key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
		return window.appearanceSent;
	})()`, &again))

	if again != 1 {
		t.Errorf("Ctrl+S in the card under a question sent the card again: %d times in all, want 1", again)
	}

	p.run("put the question away", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".confirm-overlay")
}

// nothingToSave asks whether the page has said that Ctrl+S found nothing to save.
const nothingToSave = `String([...document.querySelectorAll('#toast .toast-note.info')].some((note) =>
	note.dataset.message === fillIn(t('keys.nothingToSave', 'Nothing to save here: {0}+S saves the form you are in.'),
		[APPLE_KEYBOARD ? '⌘' : t('keys.control', 'Ctrl')])))`

// The shortcuts of a single key can be switched off on the legend's card, for
// whoever presses keys without meaning a shortcut - speech input, a screen
// reader's own keys (WCAG 2.1.4). Kept for the account in this browser, and said
// to assistive technology only while they are on.
func TestShortcutsOfASingleKeyCanBeSwitchedOff(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	firstPlace := `String(document.querySelector('#tabs .tab[data-view]:not([hidden])')
		?.getAttribute('aria-keyshortcuts'))`

	p.pressOnThePage("?")
	p.waitShown("#shortcuts-card")
	p.waitEvaluates("the first place's key", firstPlace, "1")

	p.run("switch them off", p.click("#shortcuts-card label.switch"))

	// Set and not saved, the switch is a form being edited, which a reload of the
	// screens leaves alone.
	p.run("reload every screen", chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))

	var ticked bool

	p.run("read the switch", chromedp.Evaluate(
		`document.querySelector('#shortcuts-card').elements.singleKeys.checked`, &ticked))

	if ticked {
		t.Error("a reload of the screens put the switch back on before the card was saved")
	}

	p.run("save", p.click("#shortcuts-card button[type=submit]"))
	p.waitEvaluates("the answer to saving", `String([...document.querySelectorAll('#toast > *')]
		.some((shown) => shown.dataset.message === t('keys.saved', 'Keyboard shortcuts saved')))`, "true")

	p.pressOnThePage("0")

	if view := p.shownView(); view != "settings" {
		t.Errorf("0 opened %q with the shortcuts of a single key switched off", view)
	}

	p.waitEvaluates("the first place's key", firstPlace, "null")

	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settled()

	p.pressOnThePage("0")

	if view := p.shownView(); view != "settings" {
		t.Errorf("0 opened %q after a reload, so the switch was not kept", view)
	}

	p.run("open the legend", p.click(`#settings-tabs [data-card-tab="privacy"]`))
	p.run("switch them on", p.click("#shortcuts-card label.switch"))
	p.run("save", p.click("#shortcuts-card button[type=submit]"))
	p.waitEvaluates("the first place's key", firstPlace, "1")

	p.pressOnThePage("0")

	if view := p.shownView(); view != "welcome" {
		t.Errorf("0 opened %q with the shortcuts switched on again", view)
	}
}

// A table's own search carries its key for assistive technology, as every
// control a key of its own acts on does - though a table grows its search only
// at its eleventh row, long after the legend marked the controls there were.
// One grown while the keys of a single character are switched off says nothing,
// because a key switched off is no shortcut.
func TestATablesOwnSearchCarriesItsKey(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	const (
		organisations = `.card:has(#table-organisation) input.pager-query`
		tokens        = `.card:has(#table-tokens) input.pager-query`
	)

	keyOf := func(search string) string {
		t.Helper()

		var key string

		p.run("read the search's key", chromedp.Evaluate(
			`String(document.querySelector('`+search+`')?.getAttribute('aria-keyshortcuts'))`, &key))

		return key
	}

	var made int

	p.awaitJSON(`(async () => {
		for (let i = 1; i <= 11; i++) {
			await api('/organisations', { method: 'POST', body: JSON.stringify({
				name: 'Organisation ' + String(i).padStart(2, '0') }) });
		}
		await loadCustomers();
		return document.querySelectorAll('#table-organisation tbody tr').length;
	})()`, &made)

	p.waitForNode(organisations)

	if key := keyOf(organisations); key != "/" {
		t.Errorf("the organisations' search, grown at their eleventh row, carries the key %q, want /", key)
	}

	p.pressOnThePage("?")
	p.waitShown("#shortcuts-card")
	p.run("switch them off", p.click("#shortcuts-card label.switch"))
	p.run("save", p.click("#shortcuts-card button[type=submit]"))
	p.waitEvaluates("the organisations' search's key",
		`String(document.querySelector('`+organisations+`')?.getAttribute('aria-keyshortcuts'))`, "null")

	p.awaitJSON(`(async () => {
		for (let i = 1; i <= 11; i++) {
			await api('/me/tokens', { method: 'POST', body: JSON.stringify({
				name: 'Token ' + String(i).padStart(2, '0') }) });
		}
		await loadTokens();
		return document.querySelectorAll('#table-tokens tbody tr').length;
	})()`, &made)

	p.waitForNode(tokens)

	if key := keyOf(tokens); key != "null" {
		t.Errorf("a search grown with the keys of a single character switched off carries the key %q", key)
	}
}

// shownView names the screen on show by its id without "view-".
func (p *page) shownView() string {
	p.t.Helper()

	var view string

	p.run("read the screen on show", chromedp.Evaluate(
		`document.querySelector('.view:not([hidden])')?.id.replace(/^view-/, '') ?? ''`, &view))

	return view
}

// pressOnThePage presses a key with nothing in hand, as somebody reading a
// screen would.
func (p *page) pressOnThePage(key string, options ...chromedp.KeyOption) {
	p.t.Helper()

	p.run("press "+key,
		chromedp.Evaluate(`document.activeElement?.blur(); true`, nil),
		chromedp.KeyEvent(key, options...))
}
