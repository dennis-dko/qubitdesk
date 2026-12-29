//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// A correction opened from a list opens its form over the screen.
//
// Asked for by the maintainer on 2026-12-01, after the import's window: popups
// like it wherever they make sense. The form that corrects an account or a role
// stood elsewhere on its screen, so correcting a row took somebody away from the
// list they were working through. It opens over the list now, as the same form,
// and goes back to its place once the correction is saved or given up.

// popupOf reads where a form stands: whether it is in a form popup, whether that
// covers the window as a modal dialog, and the id of the element it stands in.
type popupOf struct {
	InPopup bool   `json:"inPopup"`
	Covers  bool   `json:"covers"`
	Modal   bool   `json:"modal"`
	Parent  string `json:"parent"`
}

func (p *page) whereFormStands(form string) popupOf {
	p.t.Helper()

	var where popupOf

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const form = document.querySelector(%q);
		const overlay = form.closest('.form-overlay');
		const r = overlay ? overlay.getBoundingClientRect() : null;
		const dialog = form.closest('[role="dialog"]');

		return {
			inPopup: Boolean(overlay),
			covers: Boolean(r) && r.left <= 0 && r.top <= 0 && r.right >= innerWidth && r.bottom >= innerHeight,
			modal: Boolean(dialog) && dialog.getAttribute('aria-modal') === 'true',
			parent: form.parentElement.id || form.parentElement.className,
		};
	})())`, form), &where)

	return where
}

func TestACorrectionOpensOverTheListItWasOpenedFrom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for name, address := range map[string]string{"Anna Attic": "anna@example.com", "Carl Cellar": "carl@example.com"} {
		if status := p.askThePage("POST", "/users",
			fmt.Sprintf(`JSON.stringify({ name: %q, email: %q, role: 'Ticket Agent' })`, name, address)); status != "201" {
			t.Fatalf("creating %s answered %s", name, status)
		}
	}

	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil))
	p.waitForText("#table-users tbody", "Carl Cellar")
	p.waitForText("#table-users tbody", "Anna Attic")

	home := p.whereFormStands("#form-user")

	p.run("correct an account", p.click(`#table-users tbody button[data-action="edit"]`))

	if where := p.whereFormStands("#form-user"); !where.InPopup || !where.Covers || !where.Modal {
		t.Errorf("the account's correction stands %+v, want in a modal popup covering the window", where)
	}

	// Escape gives it up, and the form goes back where it stood.
	p.run("give it up", chromedp.KeyEvent("\u001b"))

	if where := p.whereFormStands("#form-user"); where.InPopup || where.Parent != home.Parent {
		t.Errorf("after Escape the form stands %+v, want back in %q", where, home.Parent)
	}

	// Saved, it goes back too, and the list says what was saved.
	p.run("correct it again", p.click(`#table-users tbody button[data-action="edit"]`),
		chromedp.SetValue(`#form-user input[name="name"]`, "Dora Loft", chromedp.ByQuery),
		p.click(`#user-submit`))
	p.waitForText("#table-users tbody", "Dora Loft")

	if where := p.whereFormStands("#form-user"); where.InPopup {
		t.Errorf("after saving the form still stands %+v", where)
	}
}

// startCreating presses the button on a list's card that opens the form adding
// to that list, and waits for the form in its window. Since 2026-12-01 the forms
// that create an account or a role stand nowhere else.
func (p *page) startCreating(kind string) chromedp.Action {
	return chromedp.Tasks{
		p.click("#" + kind + "-new"),
		chromedp.WaitVisible("#form-"+kind, chromedp.ByID),
	}
}

// Creating an account or a role opens its form over the list, from a button on
// the list's card.
//
// Asked for by the maintainer on 2026-12-01, from pictures of both: the form
// stood above the list and pushed it half off the screen. The form is not on
// the screen until the button is pressed, opens in a window with a way out
// that says Cancel, and goes once the record is made, which the list then
// shows.
func TestCreatingOpensOverTheListFromItsCard(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, kind := range []string{"user", "role"} {
		p.showView(kind + "s")

		if p.visible("#form-" + kind) {
			t.Errorf("the form that creates a %s stands on its screen before anything was pressed", kind)
		}

		p.run("start a new "+kind, p.startCreating(kind))

		if where := p.whereFormStands("#form-" + kind); !where.InPopup || !where.Modal {
			t.Errorf("the form that creates a %s stands %+v, want it in a window over the screen", kind, where)
		}

		p.run("give it up", p.click("#form-"+kind+` button.link[id$="-cancel"], #form-`+kind+` #role-reset`))
		p.waitGone("#form-" + kind)
	}

	p.showView("users")
	p.run("start a new account", p.startCreating("user"))

	var said struct {
		Title  string `json:"title"`
		Cancel string `json:"cancel"`
	}

	p.evalJSON(`JSON.stringify({
		title: document.querySelector('#user-form-title').textContent.trim(),
		cancel: document.querySelector('#user-cancel').offsetParent ? document.querySelector('#user-cancel').textContent.trim() : '',
	})`, &said)

	if said.Title != "Add user" || said.Cancel != "Cancel" {
		t.Errorf("the window says %q with the way out %q, want \"Add user\" and \"Cancel\"", said.Title, said.Cancel)
	}

	p.run("make one", chromedp.SendKeys(`#form-user input[name="name"]`, "Dachdecker Dora", chromedp.ByQuery),
		chromedp.SendKeys(`#form-user input[name="email"]`, "dora@example.com", chromedp.ByQuery),
		p.click("#user-submit"))
	p.waitGone("#form-user")
	p.waitForText("#table-users tbody", "Dachdecker Dora")
}

// A role that cannot be changed closes with Done, and any window that nothing
// was typed into closes with a press beside it.
//
// Asked for by the maintainer on 2026-12-01: opening a shipped role to read it
// offered no Done, as the other windows do, and only the role's own way out
// closed it.
func TestAShippedRoleClosesWithDoneOrAPressBesideIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.showView("roles")

	p.run("open a shipped role", p.click(`#table-roles tbody tr:first-child [data-action="view"]`))
	p.waitShown("#form-role")

	if !p.visible("#role-done") || p.visible("#role-reset") || p.visible(`#form-role button[type="submit"]`) {
		t.Error("a shipped role opens without Done, or with a way to save or give up a change nobody can make")
	}

	p.run("done", p.click("#role-done"))
	p.waitGone("#form-role")

	// Beside the window, on the dimmed screen around it.
	p.run("open it again", p.click(`#table-roles tbody tr:first-child [data-action="view"]`))
	p.waitShown("#form-role")
	p.run("press beside it", chromedp.MouseClickXY(8, 400))
	p.waitGone("#form-role")
}

// The second factor's setup opens in a window of its own, and its way out
// closes it.
//
// Asked for by the maintainer on 2026-12-01, from pictures: the setup unfolded
// its code inside the card among the others.
func TestTheSecondFactorsSetupOpensInAWindow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.showView("settings")
	p.showTabOf("#totp-card")
	p.run("set up a second factor", p.click("#totp-begin"))
	p.waitShown("#totp-qr")

	if where := p.whereFormStands("#totp-card"); !where.InPopup || !where.Modal {
		t.Errorf("the second factor's setup stands %+v, want it in a window over the screen", where)
	}

	p.run("give it up", p.click("#totp-cancel"))
	p.waitShown("#totp-begin")

	if p.whereFormStands("#totp-card").InPopup || p.visible("#totp-qr") {
		t.Error("giving the setup up left its window, or its code, on the screen")
	}
}

// A long form keeps its way to save and to give up in sight in its window.
//
// On a telephone the role form is taller than its window and scrolls inside it,
// and its buttons stood under its last switch, out of reach until the whole
// form had been scrolled through. They stay at the window's foot now, on the
// window's own glass, until the form is scrolled to where they stand anyway -
// glass softened as a table's pinned heading is: unsoftened, the words of the
// fields scrolling beneath read through it, and through the button giving up.
func TestALongFormKeepsItsButtonsInSightInItsWindow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a telephone", chromedp.EmulateViewport(390, 844))
	p.run("open the roles", chromedp.Evaluate(`switchView('roles'); true`, nil))
	p.waitShown("#view-roles")
	p.run("start a new role", p.startCreating("role"))

	var sight struct {
		Scrolls bool    `json:"scrolls"`
		Bottom  float64 `json:"bottom"`
		Window  float64 `json:"window"`
		Ground  string  `json:"ground"`
		Blur    string  `json:"blur"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const form = document.querySelector('#form-role');
		form.scrollTop = 0;
		const submit = form.querySelector('button[type="submit"]');
		const row = submit.parentElement;
		return {
			scrolls: form.scrollHeight > form.clientHeight + 1,
			bottom: submit.getBoundingClientRect().bottom,
			window: form.getBoundingClientRect().bottom,
			ground: getComputedStyle(row).backgroundColor,
			blur: getComputedStyle(row).backdropFilter,
		};
	})())`, &sight)

	if !sight.Scrolls {
		t.Fatal("the role form fits its window on a telephone, so this asks nothing")
	}

	if sight.Bottom > sight.Window+1 {
		t.Errorf("with the form at its top, its button ends at %.0fpx and the window at %.0fpx", sight.Bottom, sight.Window)
	}

	if sight.Ground == "rgba(0, 0, 0, 0)" {
		t.Error("the buttons stay in sight on no ground of their own, so the fields scroll through them")
	}

	if sight.Blur == "none" {
		t.Errorf("the buttons' ground %s softens nothing beneath it, so the fields' words read through it", sight.Ground)
	}
}

// A window softens the screen behind it all the way down, however far its form
// is scrolled. The blur was a layer beneath the card, as every card's is, and the
// card is what scrolls in a window: the layer went up with the form, and at the
// foot of a long window scrolled down the screen behind read through, its words
// beside the switches. The frame stands still, so the frame carries it, once.
func TestAWindowSoftensTheScreenBehindItWhereverItsFormIsScrolled(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a telephone", chromedp.EmulateViewport(390, 844))
	p.run("open the roles", chromedp.Evaluate(`switchView('roles'); true`, nil))
	p.waitShown("#view-roles")
	p.run("start a new role", p.startCreating("role"))

	var glass struct {
		Scrolls bool   `json:"scrolls"`
		Frame   string `json:"frame"`
		Layer   string `json:"layer"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const form = document.querySelector('#form-role');
		form.scrollTop = form.scrollHeight;
		const layer = getComputedStyle(form, '::before');
		return {
			scrolls: form.scrollHeight > form.clientHeight + 1,
			frame: getComputedStyle(form.closest('.form-popup')).backdropFilter,
			layer: layer.content === 'none' ? 'none' : layer.backdropFilter,
		};
	})())`, &glass)

	if !glass.Scrolls {
		t.Fatal("the role form fits its window on a telephone, so this asks nothing")
	}

	if glass.Frame == "none" {
		t.Errorf("the window's frame softens nothing, and the layer beneath its card (%s) scrolls with the form",
			glass.Layer)
	}

	if glass.Layer != "none" {
		t.Errorf("the card in a window keeps a blur of its own (%s), which softens its top twice and its foot once",
			glass.Layer)
	}
}

// Every window with something to save shows its way to save and to give up
// directly, at every width, and names creating Create and correcting Save.
//
// Asked for by the maintainer on 2026-12-02. The role's window stood its
// buttons under its switches, out of sight on a laptop until every switch had
// been scrolled past, because the buttons stayed at a window's foot only on a
// telephone; and it offered a new role with Save where every other new record
// is made with Create.
func TestAWindowShowsItsWayToSaveAndToGiveUpDirectly(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a laptop", chromedp.EmulateViewport(1280, 720))

	inSight := func(form, submit, cancel, want string) {
		t.Helper()

		var sight struct {
			Says   string `json:"says"`
			Cancel string `json:"cancel"`
			Submit bool   `json:"submit"`
			GiveUp bool   `json:"giveUp"`
		}

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			const form = document.querySelector(%q);
			form.scrollTop = 0;
			const frame = form.getBoundingClientRect();
			const seen = (button) => {
				const r = button.getBoundingClientRect();
				return r.width > 0 && r.top >= frame.top - 1 && r.bottom <= frame.bottom + 1;
			};
			const submit = document.querySelector(%q);
			const cancel = document.querySelector(%q);
			return { says: submit.textContent.trim(), cancel: cancel.textContent.trim(), submit: seen(submit), giveUp: seen(cancel) };
		})())`, form, submit, cancel), &sight)

		if sight.Says != want || !sight.Submit || !sight.GiveUp {
			t.Errorf("%s offers %q (in sight: %v) and %q (in sight: %v), want %q and a way to give up, both in sight",
				form, sight.Says, sight.Submit, sight.Cancel, sight.GiveUp, want)
		}
	}

	p.showView("users")
	p.run("start a new user", p.startCreating("user"))
	inSight("#form-user", "#user-submit", "#user-cancel", "Create")
	p.run("give it up", p.click("#user-cancel"))
	p.waitGone("#form-user")

	p.showView("roles")
	p.run("start a new role", p.startCreating("role"))
	inSight("#form-role", `#form-role button[type="submit"]`, "#role-reset", "Create")
	p.run("give it up", p.click("#role-reset"))
	p.waitGone("#form-role")

	var made bool

	p.awaitJSON(`(async () => {
		await api('/roles', { method: 'POST', body: JSON.stringify({
			name: 'reviewer', description: 'Reads the tickets', permissions: ['tickets:read'],
		}) });
		await loadRoles();
		return true;
	})()`, &made)

	p.run("correct the role", chromedp.Evaluate(`(() => {
		const row = [...document.querySelectorAll('#table-roles tbody tr')].find((tr) => tr.textContent.includes('reviewer'));
		[...row.querySelectorAll('button')].find((b) => /edit/i.test(b.textContent)).click();
	})()`, nil))
	p.waitShown("#form-role")
	inSight("#form-role", `#form-role button[type="submit"]`, "#role-reset", "Save")
}

// Every list the ticket system keeps opens its form in a window as well, from
// the button on its card, and the correction of a row in the same window.
//
// The forms the ticket system added stood under their tables, in the card
// listing what they make, after the time recording's had moved into windows:
// a new record was typed under its list rather than over it, and a correction
// opened from the first row of a long list waited at the foot of the card.
func TestEveryListOpensItsFormInAWindow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, list := range []struct{ view, kind string }{
		{"customers", "organisation"}, {"customers", "contact"},
		{"faqsetup", "faq-category"}, {"faq", "faq-article"},
		{"ticketsetup", "queue"}, {"ticketsetup", "state"}, {"ticketsetup", "priority"},
		{"ticketsetup", "type"}, {"ticketsetup", "calendar"}, {"ticketsetup", "sla"},
		{"communication", "notification"}, {"communication", "template"},
		{"assetsetup", "catalog"},
		{"automation", "macro"}, {"automation", "plan"}, {"automation", "job"},
	} {
		p.showView(list.view)

		if p.visible("#form-" + list.kind) {
			t.Errorf("the form that makes a %s stands on its screen before anything was pressed", list.kind)
		}

		if p.count("#"+list.kind+"-new") == 0 {
			t.Errorf("no button on its card opens the form that makes a %s", list.kind)

			continue
		}

		p.run("start a new "+list.kind, p.startCreating(list.kind))

		if where := p.whereFormStands("#form-" + list.kind); !where.InPopup || !where.Modal {
			t.Errorf("the form that makes a %s stands %+v, want it in a window over the screen", list.kind, where)
		}

		p.run("give it up", chromedp.KeyEvent("\u001b"))
		p.waitGone("#form-" + list.kind)
	}

	// The rows the application ships with, each corrected where it is listed.
	for _, row := range []struct {
		view, kind string
		onATab     bool
	}{
		{"ticketsetup", "queue", false}, {"ticketsetup", "state", false}, {"ticketsetup", "priority", false},
		{"ticketsetup", "type", false}, {"assetsetup", "catalog", false}, {"admin", "sysconfig", true},
	} {
		p.showView(row.view)

		if row.onATab {
			p.showTabOf("#table-" + row.kind)
		}

		p.run("correct a "+row.kind, p.click("#table-"+row.kind+` tbody button[data-action="edit"]`))
		p.waitShown("#form-" + row.kind)

		if where := p.whereFormStands("#form-" + row.kind); !where.InPopup || !where.Modal {
			t.Errorf("the correction of a %s stands %+v, want it in a window over the screen", row.kind, where)
		}

		p.run("give it up", chromedp.KeyEvent("\u001b"))
		p.waitGone("#form-" + row.kind)
	}
}
