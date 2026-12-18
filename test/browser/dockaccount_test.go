//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// On a telephone the account stands in the dock, in More's place, and More opens
// one sheet holding the account and every place the dock does not show.
//
// Variant A of three drawn on the running page, chosen by the maintainer on
// 2026-12-03 in the time recording this was cloned from: the round mark at the
// top right was out of a thumb's reach, and a sixth place in the dock would have
// left too little room for each. The sheet scrolls rather than breaking into a
// second column, which is what had cut the controls off when they last shared it.
func TestOnAPhoneTheAccountStandsInTheDockAndOpensWithThePlaces(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()

	var bar struct {
		MarkOnTheBar bool   `json:"markOnTheBar"`
		InMore       string `json:"inMore"`
		GridShown    bool   `json:"gridShown"`
	}

	p.evalJSON(`JSON.stringify({
		markOnTheBar: document.querySelector('#who').checkVisibility(),
		inMore: document.querySelector('#nav-toggle .dock-account')?.dataset.initials ?? '',
		gridShown: document.querySelector('#nav-toggle .dock-icon').checkVisibility(),
	})`, &bar)

	if bar.MarkOnTheBar || bar.InMore == "" || bar.GridShown {
		t.Errorf("on a telephone the bar shows the round mark %v, More carries the initials %q and its grid %v; "+
			"want the account's round in More's place and none on the bar", bar.MarkOnTheBar, bar.InMore, bar.GridShown)
	}

	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#tabs")

	// Everything in the one sheet, in the order a thumb meets it: whose account it
	// is, the places, the account's own places and the way out.
	var order []string

	p.evalJSON(`JSON.stringify((() => {
		const sheet = document.querySelector('#tabs');
		const parts = ['#account-head', '.tab[data-view="customers"]', '#account-places .tab[data-view="settings"]',
			'#logout'];
		return parts.filter((part) => {
			const node = sheet.querySelector(part);
			return node && node.checkVisibility();
		});
	})())`, &order)

	want := []string{"#account-head", `.tab[data-view="customers"]`, `#account-places .tab[data-view="settings"]`,
		"#logout"}

	if len(order) != len(want) {
		t.Fatalf("More's sheet holds %v of %v", order, want)
	}

	var inOrder bool

	p.evalJSON(`JSON.stringify((() => {
		const nodes = ['#account-head', '#tabs .tab[data-view="customers"]', '#account-places', '#logout']
			.map((part) => document.querySelector(part));
		return nodes.every((node, i) => i === 0
			|| (nodes[i - 1].compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0);
	})())`, &inOrder)

	if !inOrder {
		t.Error("More's sheet does not hold the account's name first, the places next and the account's controls last")
	}

	if head := p.text("#account-head"); head == "" {
		t.Error("the sheet's head does not say whose account it is")
	}

	p.run("go to my account", p.click(`#account-places .tab[data-view="settings"]`))
	p.waitGone("#tabs")

	var marked bool

	p.evalJSON(`JSON.stringify(document.querySelector('#nav-toggle').classList.contains('current'))`, &marked)

	if view := p.currentView(); view != "settings" || !marked {
		t.Errorf("after My account the screen is %q and More is marked %v; want My account, marked on More",
			view, marked)
	}

	// A wide window gives the account back to its round mark on the bar.
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	// The width's change is told to the page a moment after the window has it, so
	// the move is waited for rather than read at once.
	p.waitEvaluates("the account back under its round mark", `String((() => {
		const menu = document.querySelector('#topbar-controls');
		return document.querySelector('#who').checkVisibility()
			&& ['#account-head', '#account-places', '#logout']
				.every((part) => menu.contains(document.querySelector(part)));
	})())`, "true")

	// In that moment the account still stands where a telephone keeps it, and
	// nothing of it may be drawn in the bar's row of places: a press meant for
	// one of its controls there landed on nothing once the report moved it under
	// the round. The moment is made rather than waited for, by the page placing
	// the account as for a telephone while the window is wide.
	p.run("go to the tickets", p.openScreen("tickets"))
	p.run("place the account as for a telephone", chromedp.Evaluate(`(() => {
		Object.defineProperty(TELEPHONE, 'matches', { value: true, configurable: true });
		placeTheAccount();
		delete TELEPHONE.matches;
	})()`, nil))

	var drawn []string

	p.run("look for the account on the bar", chromedp.Evaluate(
		`['#account-head', '#account-places', '#logout']
			.filter((part) => document.querySelector(part).checkVisibility())`, &drawn))

	if len(drawn) > 0 {
		t.Errorf("on a wide screen, before the width's change was reported, the bar drew %v from More's sheet", drawn)
	}

	p.run("open My account from the round", p.openFromTheAccount("settings"))

	if view := p.currentView(); view != "settings" {
		t.Errorf("the round opened %q while the account still stood as for a telephone; want My account", view)
	}

	p.run("a telephone again", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitEvaluates("the account in More's sheet again",
		`String(document.querySelector('#sheet-account').contains(document.querySelector('#logout')))`, "true")
	p.run("sign out from the dock", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
}
