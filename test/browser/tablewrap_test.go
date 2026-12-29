//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A table with ordinary data fits its card: its free text folds onto further
// lines, and its row's actions onto further lines between them, rather than the
// table scrolling sideways with the actions out of sight.
//
// Every cell was held to one line so that a table scrolled inside its box rather
// than widening the page. That kept the page still and pushed the controls out of
// the card: a long name or description put "bearbeiten" and "löschen" past the
// right-hand edge at 1,024 pixels and at 1,600, and once the accounts table could
// show which role a row holds, German needed 170 pixels more than the card has
// even with short names. Text and actions wrap now, each action kept whole;
// decided on 2026-10-17.
func TestATableWithOrdinaryDataFitsItsCard(t *testing.T) {
	t.Parallel()

	const (
		long        = "Maximiliane Freifrau von und zu Beispielhausen"
		description = "Abstimmung mit dem Kunden über die Anforderungen an die Schnittstelle zum Buchhaltungssystem"
	)

	p := open(t)
	p.readyAdmin()

	var status string

	p.run("create two accounts", chromedp.Evaluate(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';
		const headers = { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf };
		const out = [];

		for (const [name, email, role] of [['`+long+`', 'long@example.com', 'Superuser'], ['Bo', 'bo@example.com', 'Ticket Agent']]) {
			const r = await fetch('/api/v1/users', { method: 'POST', credentials: 'same-origin', headers,
				body: JSON.stringify({ name, email, role, password: 'a-long-enough-password' }) });
			out.push(r.status);
		}

		return out.join(' ');
	})()`, &status, awaitPromise))

	if status != "201 201" {
		t.Fatalf("could not create the accounts: HTTP %s", status)
	}

	p.chooseLanguage("de")

	check := func(where, table string) {
		t.Helper()

		var reading struct {
			Over     float64  `json:"over"`
			Unseen   []string `json:"unseen"`
			Broken   []string `json:"broken"`
			Controls int      `json:"controls"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const table = document.querySelector('`+table+`');
			const wrap = table.closest('.table-wrap');
			const seen = wrap.getBoundingClientRect();
			const controls = [...table.querySelectorAll('tbody td.actions button, tbody td.actions a')]
				.filter((control) => control.getBoundingClientRect().height > 0);
			const line = (control) => parseFloat(getComputedStyle(control).lineHeight) || 18;

			return {
				over: table.scrollWidth - wrap.clientWidth,
				unseen: controls.filter((control) => control.getBoundingClientRect().right > seen.right + 1)
					.map((control) => control.textContent.trim()),
				broken: controls.filter((control) => control.getBoundingClientRect().height > line(control) * 1.6)
					.map((control) => control.textContent.trim()),
				controls: controls.length,
			};
		})())`, &reading)

		if reading.Controls == 0 {
			t.Fatalf("%s: the table has no actions to look at", where)
		}

		if reading.Over > 1 {
			t.Errorf("%s: the table is %.0fpx wider than its card", where, reading.Over)
		}

		if len(reading.Unseen) > 0 {
			t.Errorf("%s: actions past the edge of the card: %q", where, reading.Unseen)
		}

		if len(reading.Broken) > 0 {
			t.Errorf("%s: actions broken over two lines: %q", where, reading.Broken)
		}
	}

	// Not at 1,024 pixels: there the accounts table needs more than its card in the
	// faces the CI runner draws with - the longest German role name in its dropdown
	// and "Passwort zurücksetzen" kept whole - and scrolls inside its box.
	for _, width := range []int64{1600, 1280} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))
		p.run("open the accounts", p.openScreen("users"),
			chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
		p.waitShown("#table-users tbody td.actions")

		check(fmt.Sprintf("the accounts at %dpx", width), "#table-users")
	}

	// And somebody's own tokens, with a label as long as the ones people write.
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("bo@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()

	p.run("make a token with a long label", chromedp.Evaluate(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';

		await fetch('/api/v1/me/tokens', { method: 'POST', credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
			body: JSON.stringify({ name: '`+description+`' }) });

		await refreshAll();
		return 1;
	})()`, nil, awaitPromise))

	p.chooseLanguage("de")

	for _, width := range []int64{1600, 1280, 1024} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))
		p.run("open My account", p.openFromTheAccount("settings"))
		p.showTabOf("#table-tokens")
		p.waitShown("#table-tokens tbody td.actions")

		check(fmt.Sprintf("the tokens at %dpx", width), "#table-tokens")
	}
}

// On a telephone a table keeps its row's actions in sight, and its text readable.
//
// A table too wide for a telephone scrolls inside its card, and every table with
// actions was: edit, delete and reset a password lay past the right-hand edge of
// the tables at 360 and 430 pixels, and of the accounts on a tablet held
// upright, reached only by a swipe nothing announced. The actions now stay at the card's right-hand edge while the other
// columns pass beneath them, and text keeps a width of its own rather than
// folding to its longest word - a name had stood as a column of single words
// beside actions that were out of sight anyway. Decided on 2026-10-19.
func TestOnAPhoneATableKeepsItsActionsInSight(t *testing.T) {
	t.Parallel()

	const long = "Maximiliane Alexandra von Hohenstein-Wittgenstein"

	p := open(t)
	p.readyAdmin()

	var status string

	p.run("create an account with a long name", chromedp.Evaluate(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';
		const r = await fetch('/api/v1/users', { method: 'POST', credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
			body: JSON.stringify({ name: '`+long+`', email: 'lang@example.com', role: 'Ticket Agent', password: 'a-long-enough-password' }) });
		return String(r.status);
	})()`, &status, awaitPromise))

	if status != "201" {
		t.Fatalf("could not create the account: HTTP %s", status)
	}

	p.chooseLanguage("de")

	for _, size := range []struct{ w, h int64 }{{360, 780}, {430, 932}, {768, 1024}} {
		p.run(fmt.Sprintf("%dx%d", size.w, size.h), chromedp.EmulateViewport(size.w, size.h))

		for _, view := range []string{"users", "roles"} {
			p.run("open "+view, chromedp.Evaluate(`switchView('`+view+`'); refreshAll()`, nil, awaitPromise))
			p.atRest()

			var reading struct {
				Missing string   `json:"missing"`
				Hidden  []string `json:"hidden"`
				Lines   float64  `json:"lines"`
			}

			p.evalJSON(`JSON.stringify((() => {
				const table = document.querySelector('#view-`+view+` table');
				const wrap = table?.closest('.table-wrap');
				if (!wrap) return { missing: 'no table' };

				const hidden = [...table.querySelectorAll('tbody td.actions button')].filter((button) => {
					// Brought up the window, and down the table where it scrolls inside
					// its box - a row below the box's foot is out of sight by being
					// further down, which is not what this asks - but never sideways:
					// scrolling the table sideways would bring a hidden action into view
					// by itself.
					const inBox = button.getBoundingClientRect();
					wrap.scrollTop += inBox.top - wrap.getBoundingClientRect().top - wrap.clientHeight / 2;
					const before = button.getBoundingClientRect();
					window.scrollTo(0, window.scrollY + before.top - window.innerHeight / 2);

					const seen = wrap.getBoundingClientRect();
					const r = button.getBoundingClientRect();
					const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);

					return r.height > 0 && (r.right > seen.right + 1 || r.left < seen.left - 1 || !(hit === button || button.contains(hit)));
				}).map((button) => button.textContent.trim());

				// The lines of the name itself: a cell is as tall as its row, and the
				// row is as tall as its tallest cell.
				const name = [...table.querySelectorAll('tbody td')].find((cell) => cell.textContent.trim() === '`+long+`');
				let lines = 0;

				if (name) {
					const range = document.createRange();
					range.selectNodeContents(name);
					lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
				}

				return { missing: '', hidden, lines };
			})())`, &reading)

			if reading.Missing != "" {
				t.Fatalf("%dx%d, %s: %s", size.w, size.h, view, reading.Missing)
			}

			if len(reading.Hidden) > 0 {
				t.Errorf("at %dx%d the %s table hides actions past its edge or under its cells: %q",
					size.w, size.h, view, reading.Hidden)
			}

			// One word to a line is the column the name used to stand as; it has five
			// places to fold - four spaces and a hyphen - and so five words.
			if view == "users" && reading.Lines >= 5 {
				t.Errorf("at %dx%d the name stands one word to a line, %.0f lines, in the accounts table",
					size.w, size.h, reading.Lines)
			}
		}
	}

	// And the edge of the pinned actions is drawn where tables scroll beneath them.
	// Without it a name passing underneath ended mid-letter - "Alexandra vo" - and
	// read as a typing error rather than as text that goes on.
	p.run("the accounts on a telephone", chromedp.EmulateViewport(390, 844), chromedp.Evaluate(`switchView('users')`, nil))
	p.waitEvaluates("the accounts at 390 pixels", pinnedActionsOf+`('#table-users')`, "scrolls, drawn, drawn")
}

// pinnedActionsOf reads whether a table scrolls in its box, and whether the
// pinned actions of its heading and of its first row stand on a ground of their
// own with the edge the other columns pass under.
const pinnedActionsOf = `((selector) => {
	const table = document.querySelector(selector);
	const cells = [table.tHead.querySelector('.actions'), table.querySelector('tbody td.actions')].map((cell) => {
		const { boxShadow, backgroundColor } = getComputedStyle(cell);
		return boxShadow.includes('-10px') && backgroundColor !== 'rgba(0, 0, 0, 0)' ? 'drawn' : 'clear';
	});
	const scrolls = table.scrollWidth > table.closest('.table-wrap').clientWidth + 1;
	return [scrolls ? 'scrolls' : 'fits', ...cells].join(', ');
})`

// TestThePinnedActionsStandApartWhereverATableScrolls holds the ground and the
// edge of a row's pinned actions to the table rather than to the window. They
// were drawn in windows up to 900 pixels alone, because a wider one's tables
// fit - and the teams' did not: at 920 it was 1,104 pixels in a box of 827, its
// heading "Action" letter on letter with "Access" and each row's button on the
// words that passed beneath it. It fits a wide window whatever letters it is
// written in, which is more than one of 1,600 pixels does.
func TestThePinnedActionsStandApartWhereverATableScrolls(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/queues', { name: 'Telekommunikationsinfrastruktur' });`)
	p.chooseLanguage("de")

	p.run("open the teams", chromedp.EmulateViewport(2560, 900), p.openScreen("ticketsetup"))
	p.waitShown("#table-queue tbody td.actions")

	for _, at := range []struct {
		width int64
		want  string
	}{
		{2560, "fits, clear, clear"},
		{920, "scrolls, drawn, drawn"},
		{390, "scrolls, drawn, drawn"},
		{2560, "fits, clear, clear"},
	} {
		p.run(fmt.Sprintf("%d pixels", at.width), chromedp.EmulateViewport(at.width, 900))
		p.waitEvaluates(fmt.Sprintf("the teams at %d pixels", at.width), pinnedActionsOf+`('#table-queue')`, at.want)
	}
}

// TestAPageTurnedIsMeasuredAgain holds a table to the page it shows: whether it
// scrolls was asked as its rows came and as its box changed width, so a page
// with a longer word than the first scrolled as if it fitted, its text folded to
// the longest word and the pinned actions with no ground.
func TestAPageTurnedIsMeasuredAgain(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for i := 1; i <= 26; i++ {
		name, number := fmt.Sprintf("Organisation %02d", i), ""
		if i == 26 {
			name, number = "Organisation 26 "+strings.Repeat("unbroken", 4), strings.Repeat("unbroken", 3)
		}

		if status := p.askThePage("POST", "/organisations", fmt.Sprintf(`JSON.stringify({ name: %q, number: %q })`, name, number)); status != "201" {
			t.Fatalf("creating organisation %d answered %s", i, status)
		}
	}

	p.run("open the organisations", chromedp.EmulateViewport(640, 900),
		chromedp.Evaluate(`switchView('customers'); refreshAll()`, nil))
	p.waitForRows("#table-organisation tbody tr", 25)

	const table = `.table-wrap:has(> #table-organisation) + .pager`

	p.waitEvaluates("the first page", pinnedActionsOf+`('#table-organisation')`, "fits, clear, clear")

	p.run("turn to the second page", p.click(table+` [data-page="next"]`))
	p.waitForRows("#table-organisation tbody tr", 1)
	p.waitEvaluates("the second page", pinnedActionsOf+`('#table-organisation')`, "scrolls, drawn, drawn")

	p.run("turn back", p.click(table+` [data-page="previous"]`))
	p.waitForRows("#table-organisation tbody tr", 25)
	p.waitEvaluates("the first page again", pinnedActionsOf+`('#table-organisation')`, "fits, clear, clear")
}

// The row's actions are on the card's own ground, not on a white of their own.
//
// The column is pinned to the card's right-hand edge, so that on a telephone a
// table too wide for its card passes beneath it, and it was drawn in the opaque
// colour of a card so nothing passing beneath showed through. Since the cards
// became glass that colour was a white block down the right of every table,
// tables that fit their card included - asked about by the maintainer on
// 2026-12-01. Where the table fits, the cells are as clear as the others; where
// it scrolls beneath them they are the card's glass, softened, and so is a long
// table's pinned heading - a denser glass of the card's colour, so that a name
// passing beneath does not show through.
func TestTheRowsActionsStandOnTheCardsOwnGround(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for i := 1; i <= 12; i++ {
		if status := p.askThePage("POST", "/organisations",
			fmt.Sprintf(`JSON.stringify({ name: 'Organisation %02d' })`, i)); status != "201" {
			t.Fatalf("creating organisation %d answered %s", i, status)
		}
	}

	p.run("open the organisations", chromedp.EmulateViewport(1280, 900),
		p.click(`.tab[data-view="customers"]`), chromedp.Evaluate(`refreshAll()`, nil))
	p.waitForRows("#table-organisation tbody tr", 12)

	var ground struct {
		Card    string `json:"card"`
		Cell    string `json:"cell"`
		Action  string `json:"action"`
		Heading string `json:"heading"`
		Blur    string `json:"blur"`
		Under   string `json:"under"`
	}

	read := `JSON.stringify((() => {
		const table = document.querySelector('#table-organisation');
		const style = (el) => getComputedStyle(el);
		return {
			card: style(table.closest('.card')).backgroundColor,
			cell: style(table.querySelector('tbody td')).backgroundColor,
			action: style(table.querySelector('tbody td.actions')).backgroundColor,
			heading: style(table.querySelector('thead th')).backgroundColor,
			blur: style(table.querySelector('tbody td.actions')).backdropFilter,
			under: style(table.querySelector('thead th')).backdropFilter,
		};
	})())`

	p.evalJSON(read, &ground)

	if ground.Action != ground.Cell {
		t.Errorf("on a wide screen the actions' cells are %s and the others %s; a table that fits shows no column of its own",
			ground.Action, ground.Cell)
	}

	if !glassOf(ground.Card, ground.Heading) || ground.Under == "none" {
		t.Errorf("a long table's pinned heading is %s with backdrop %q on a card of %s; want the card's glass, softened",
			ground.Heading, ground.Under, ground.Card)
	}

	// Whether it scrolls is the table's own finding, which it comes to a moment after the window
	// is narrow.
	p.run("a telephone", chromedp.EmulateViewport(390, 844))
	p.waitEvaluates("the table, once it scrolls", pinnedActionsOf+`('#table-organisation')`, "scrolls, drawn, drawn")
	p.evalJSON(read, &ground)

	if !glassOf(ground.Card, ground.Action) || ground.Blur == "none" {
		t.Errorf("on a telephone the actions' cells are %s with backdrop %q on a card of %s; want the card's glass, softened",
			ground.Action, ground.Blur, ground.Card)
	}
}

// glassOf answers whether a colour is the card's own, as dense as the card's
// glass or denser but still glass, so that it is the card's ground rather than
// a white of its own. The colours come as the browser serialises a color-mix.
func glassOf(card, colour string) bool {
	var cr, cg, cb, ca, r, g, b, a float64

	if _, err := fmt.Sscanf(card, "color(srgb %f %f %f / %f)", &cr, &cg, &cb, &ca); err != nil {
		return false
	}

	if _, err := fmt.Sscanf(colour, "color(srgb %f %f %f / %f)", &r, &g, &b, &a); err != nil {
		return false
	}

	return r == cr && g == cg && b == cb && a >= ca && a < 1
}
