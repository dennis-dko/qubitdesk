//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// rowMenuReading is what a row's actions cell shows, and what the menu behind
// its ⋯ holds and where it stands.
type rowMenuReading struct {
	Shown    []string `json:"shown"`
	Label    string   `json:"label"`
	Width    float64  `json:"width"`
	Round    bool     `json:"round"`
	Size     float64  `json:"size"`
	Open     bool     `json:"open"`
	Expanded string   `json:"expanded"`
	Items    []string `json:"items"`
	Marked   int      `json:"marked"`
	Apart    bool     `json:"apart"`
	Focused  string   `json:"focused"`
	Inside   bool     `json:"inside"`
	Seen     bool     `json:"seen"`
	Under    bool     `json:"under"`
	PastBox  bool     `json:"pastBox"`
}

// readRowMenu reads the actions cell of the row a selector names.
func (p *page) readRowMenu(row string) rowMenuReading {
	p.t.Helper()

	var reading rowMenuReading

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const cell = document.querySelector(%q + ' td.actions');
		const more = cell.querySelector('.row-more');
		const menu = cell.querySelector('.row-menu');
		const items = menu ? [...menu.querySelectorAll('[role="menuitem"]')] : [];
		const m = menu?.getBoundingClientRect();
		const b = more?.getBoundingClientRect();
		const box = cell.closest('.table-wrap').getBoundingClientRect();
		const seen = (node) => {
			const r = node.getBoundingClientRect();
			const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
			return hit === node || node.contains(hit);
		};

		return {
			shown: [...cell.querySelectorAll('button')].filter((button) => button.checkVisibility()).map((button) => button.className),
			label: more?.getAttribute('aria-label') ?? '',
			width: cell.getBoundingClientRect().width,
			round: Boolean(b) && Math.abs(b.width - b.height) < 1,
			size: b?.height ?? 0,
			open: Boolean(menu?.matches(':popover-open')),
			expanded: more?.getAttribute('aria-expanded') ?? '',
			items: items.map((item) => item.dataset.action),
			marked: items.filter((item) => item.querySelector('svg use')).length,
			apart: Boolean(menu?.querySelector('[role="separator"] + .danger:last-child')),
			focused: document.activeElement === more ? 'more' : (document.activeElement?.dataset?.action ?? ''),
			inside: Boolean(m) && m.width > 0 && m.left >= 0 && m.top >= 0 && m.right <= innerWidth && m.bottom <= innerHeight,
			seen: items.length > 0 && items.every(seen),
			under: Boolean(m && b) && Math.abs(m.top - b.bottom - 6) < 2 && Math.abs(m.right - b.right) < 2,
			pastBox: Boolean(m) && m.bottom > box.bottom,
		};
	})())`, row), &reading)

	return reading
}

// accountRow names the row of the account created for a case, once the
// accounts are on screen.
func (p *page) accountRow(t *testing.T, email string) string {
	t.Helper()

	var id int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(cache.users.find((u) => u.email === %q)?.id ?? 0)`, email), &id)

	if id == 0 {
		t.Fatalf("%s is not in the list of accounts", email)
	}

	return fmt.Sprintf(`#table-users tr[data-record="%d"]`, id)
}

// A row whose table offers more than one action shows one ⋯ in their place,
// named after the row, and the actions wait in the menu it opens - the
// maintainer's choice on 2026-12-07, when the accounts table's four actions
// stood as words wrapped over three lines, 250 pixels of every row. The menu
// stands over the card and past the bottom of the table's box, which would cut a
// menu under the last row in half; it is walked with the arrows, left with
// Escape, and while it is open no key of its own moves the screen under it.
func TestARowsActionsWaitBehindOneMenu(t *testing.T) {
	t.Parallel()

	const email = "folded@example.com"

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.createOrdinaryAccount(t, email, "folded-password-1")

	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()

	row := p.accountRow(t, email)
	shut := p.readRowMenu(row)

	if len(shut.Shown) != 1 || shut.Shown[0] != "row-more" {
		t.Errorf("the row shows the buttons %q, want its ⋯ alone", shut.Shown)
	}

	if !strings.HasPrefix(shut.Label, "Aktionen für ") || !strings.Contains(shut.Label, email) {
		t.Errorf("the ⋯ is called %q, want it named after its row", shut.Label)
	}

	if shut.Width > 130 {
		t.Errorf("the actions column is %.0fpx wide with the actions behind the ⋯", shut.Width)
	}

	p.run("press the ⋯", p.click(row+" .row-more"))

	opened := p.readRowMenu(row)

	if !opened.Open || opened.Expanded != "true" {
		t.Fatalf("pressing the ⋯ left its menu open %v, aria-expanded %q", opened.Open, opened.Expanded)
	}

	if got, want := strings.Join(opened.Items, " "), "edit reset-password access away delete"; got != want {
		t.Errorf("the menu holds %q, want %q - the row's actions, the delete last", got, want)
	}

	if opened.Marked != len(opened.Items) {
		t.Errorf("%d of the menu's %d actions carry their mark", opened.Marked, len(opened.Items))
	}

	if !opened.Apart {
		t.Error("the delete does not stand apart at the foot of the menu")
	}

	if opened.Focused != "edit" {
		t.Errorf("the focus is on %q once the menu opens, want its first action", opened.Focused)
	}

	if !opened.Under {
		t.Error("the menu does not stand under its ⋯, its right edge on the ⋯'s")
	}

	if !opened.PastBox {
		t.Fatal("the menu does not reach past the table's box, so this case cannot see whether it is cut off")
	}

	if !opened.Inside || !opened.Seen {
		t.Errorf("the menu is inside the window: %v, and every action in it can be pressed: %v", opened.Inside, opened.Seen)
	}

	p.run("press 1", chromedp.KeyEvent("1"))

	if !p.visible("#view-users") || !p.readRowMenu(row).Open {
		t.Error("a key of its own acted while a row's menu was open")
	}

	p.run("walk down", chromedp.KeyEvent(kb.ArrowDown))

	if got := p.readRowMenu(row).Focused; got != "reset-password" {
		t.Errorf("down from the first action went to %q", got)
	}

	// A table is drawn again whenever what it shows may have changed, and the
	// menu goes on standing over the row it was for, the focus where it was.
	p.run("draw the accounts again", chromedp.Evaluate(`loadUsers()`, nil, awaitPromise))

	if redrawn := p.readRowMenu(row); !redrawn.Open || redrawn.Focused != "reset-password" || !redrawn.Under {
		t.Errorf("after the table was drawn again the menu is open %v, under its ⋯ %v, with the focus on %q",
			redrawn.Open, redrawn.Under, redrawn.Focused)
	}

	p.run("walk up past the top", chromedp.KeyEvent(kb.ArrowUp), chromedp.KeyEvent(kb.ArrowUp))

	if got := p.readRowMenu(row).Focused; got != "delete" {
		t.Errorf("up past the first action went to %q, want round to the last", got)
	}

	p.run("leave it", chromedp.KeyEvent(kb.Escape))

	if left := p.readRowMenu(row); left.Open || left.Expanded != "false" || left.Focused != "more" {
		t.Errorf("after Escape the menu is open %v, aria-expanded %q, and the focus on %q, want it closed back to its ⋯",
			left.Open, left.Expanded, left.Focused)
	}

	p.run("open it from the keyboard", chromedp.KeyEvent(kb.Enter))

	if again := p.readRowMenu(row); !again.Open || again.Focused != "edit" {
		t.Fatalf("Enter on the ⋯ left the menu open %v with the focus on %q", again.Open, again.Focused)
	}

	p.run("choose edit", chromedp.KeyEvent(kb.Enter))
	p.waitShown("#form-user")

	if p.readRowMenu(row).Open {
		t.Error("the menu stayed open over the window its action opened")
	}

	var inTheForm bool

	p.run("find the focus", chromedp.Evaluate(`Boolean(document.activeElement?.closest('#form-user'))`, &inTheForm))

	if !inTheForm {
		t.Error("the window the action opened did not take the focus")
	}
}

// A table folds its actions only where its rows offer more than one, and then
// every row of it, so that a column holds one kind of control. One's own tokens
// offer one each, to be taken back, and keep it as a word; the roles offer more
// - every shipped role but the four fixed ones can be changed and deleted - so
// every row of theirs opens a menu, a fixed role's holding its one action, to be
// looked at.
func TestATableFoldsItsActionsOnlyWhereARowOffersMore(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.run("open the roles", p.openScreen("roles"))
	p.waitForNode("#table-roles tbody td.actions button")

	type reading struct {
		Rows    int      `json:"rows"`
		Menus   int      `json:"menus"`
		Words   []string `json:"words"`
		Shipped []string `json:"shipped"`
	}

	read := func() reading {
		var r reading

		p.evalJSON(`JSON.stringify((() => {
			const cells = [...document.querySelectorAll('#table-roles tbody td.actions')]
				.filter((cell) => cell.querySelector('button'));
			const shipped = cells.find((cell) => cell.querySelector('[data-action="view"]'));

			return {
				rows: cells.length,
				menus: cells.filter((cell) => cell.querySelector('.row-more')).length,
				words: cells.flatMap((cell) => [...cell.querySelectorAll('button:not(.row-more)')]
					.filter((button) => button.checkVisibility()).map((button) => button.textContent.trim())),
				shipped: [...(shipped?.querySelectorAll('[role="menuitem"]') ?? [])].map((item) => item.dataset.action),
			};
		})())`, &r)

		return r
	}

	roles := read()

	if roles.Menus != roles.Rows || len(roles.Words) != 0 {
		t.Errorf("%d of the %d roles open a menu and the words %q stay in the rows, want every row behind its ⋯",
			roles.Menus, roles.Rows, roles.Words)
	}

	if strings.Join(roles.Shipped, " ") != "view" {
		t.Errorf("a fixed role's menu holds %q, want its one action", roles.Shipped)
	}

	var made bool

	p.awaitJSON(`(async () => {
		await api('/me/tokens', { method: 'POST', body: JSON.stringify({ name: 'Laptop', expiresInDays: 30 }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open my account", p.openScreen("settings"))
	p.showTabOf("#table-tokens")
	p.waitForNode("#table-tokens tbody td.actions button")

	var tokens reading

	p.evalJSON(`JSON.stringify((() => {
		const cells = [...document.querySelectorAll('#table-tokens tbody td.actions')]
			.filter((cell) => cell.querySelector('button'));

		return {
			rows: cells.length,
			menus: cells.filter((cell) => cell.querySelector('.row-more')).length,
			words: cells.flatMap((cell) => [...cell.querySelectorAll('button:not(.row-more)')]
				.filter((button) => button.checkVisibility()).map((button) => button.textContent.trim())),
		};
	})())`, &tokens)

	if tokens.Rows == 0 || tokens.Menus != 0 || len(tokens.Words) != tokens.Rows {
		t.Errorf("the tokens table shows %d menus and the words %q for %d rows, want each token's one word",
			tokens.Menus, tokens.Words, tokens.Rows)
	}
}

// On a telephone the ⋯ is round and as large as a finger needs, and its menu
// stays inside the screen however near the edge the ⋯ stands.
func TestARowMenuFitsATelephone(t *testing.T) {
	t.Parallel()

	const email = "thumb@example.com"

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, email, "thumbs-password-1")
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the accounts", chromedp.Evaluate(`switchView('users'); refreshAll()`, nil, awaitPromise))
	p.atRest()

	row := p.accountRow(t, email)

	if shut := p.readRowMenu(row); !shut.Round || shut.Size < 44 {
		t.Errorf("the ⋯ is round: %v, %.0fpx high, want a round of at least 44 pixels", shut.Round, shut.Size)
	}

	p.run("tap the ⋯", p.click(row+" .row-more"))

	if opened := p.readRowMenu(row); !opened.Open || !opened.Inside || !opened.Seen {
		t.Errorf("on a telephone the menu is open %v, inside the screen %v, and every action can be tapped %v",
			opened.Open, opened.Inside, opened.Seen)
	}
}

// A row's menu stays open over its row on every table, and not only on the
// accounts: the teams' rows named no record, so the reload a save ends with took
// a menu opened meanwhile from under the pointer.
func TestATableDrawnAgainKeepsItsRowsMenuOpen(t *testing.T) {
	t.Parallel()

	const row = "#table-queue tbody tr"

	p := open(t)
	p.readyAdmin()

	p.run("open the teams", p.openScreen("ticketsetup"), chromedp.WaitVisible("#table-queue", chromedp.ByID))
	p.waitForText("#table-queue tbody", "Service Desk")
	p.settled()

	p.run("open the first team's menu", p.click(row+" .row-more"))

	if opened := p.readRowMenu(row); !opened.Open {
		t.Fatal("pressing the ⋯ of a team opened no menu")
	}

	p.run("draw the teams again", chromedp.Evaluate(`loadTicketSetup()`, nil, awaitPromise))

	if redrawn := p.readRowMenu(row); !redrawn.Open || redrawn.Focused != "edit" || !redrawn.Under {
		t.Errorf("after the teams were drawn again the menu is open %v, under its ⋯ %v, with the focus on %q",
			redrawn.Open, redrawn.Under, redrawn.Focused)
	}
}
