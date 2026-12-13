//go:build browser

package browser

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// teamPassword is what the two accounts of the manager case sign in with.
const teamPassword = "team-password-1"

// The manager's way through the screens, end to end: an administrator switches
// managers on from the Settings card and assigns somebody from the accounts
// table, the manager turns the screens to that account with the picker under the
// tabs and books for it - with the cards that are always one's own put away - and
// the person looked after reads who did, beside the entry and under My account.
func TestAManagerBooksForTheAccountAssignedToThemAndItSaysSo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Mona uint `json:"mona"`
		Bea  uint `json:"bea"`
	}

	p.awaitJSON(`(async () => {
		const make = (name, email, role) => api('/users', {
			method: 'POST',
			body: JSON.stringify({ name, email, role, password: '`+teamPassword+`' }),
		});

		const mona = await make('Mona', 'mona@example.com', 'manager');
		const bea = await make('Bea', 'bea@example.com', 'user');

		await refreshAll();

		return { mona: mona.id, bea: bea.id };
	})()`, &made)

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="general"]`),
		chromedp.WaitVisible("#form-managers", chromedp.ByID))
	p.run("switch managers on", p.click(`#form-managers .switch-track`),
		p.click(`#form-managers button[type="submit"]`))
	p.run("confirm switching them on", p.click(".confirm-proceed"))

	// The accounts table offers the assignment once the installation has managers.
	p.run("open Users", p.click(`.tab[data-view="users"]`))
	p.waitForNode(`#table-users button[data-action="managers"]`)

	p.run("open Bea's managers", chromedp.Evaluate(`[...document.querySelectorAll('#table-users tbody tr')]
		.find((row) => row.textContent.includes('bea@example.com'))
		.querySelector('button[data-action="managers"]').click()`, nil))
	p.run("tick Mona", chromedp.WaitVisible(".choice-list", chromedp.ByQuery),
		chromedp.Evaluate(`[...document.querySelectorAll('.choice-list label')]
			.find((label) => label.textContent.includes('Mona')).querySelector('input').click()`, nil),
		p.click(".confirm-proceed"))

	var assigned []uint

	p.awaitJSON(`(async () => {
		for (let i = 0; i < 100; i += 1) {
			const answer = await api('/users/`+strconv.Itoa(int(made.Bea))+`/managers');
			if (answer.managerIds.length) return answer.managerIds;
			await new Promise((resolve) => setTimeout(resolve, 100));
		}
		return [];
	})()`, &assigned)

	if len(assigned) != 1 || assigned[0] != made.Mona {
		t.Fatalf("Bea's managers are %v after the dialog, want Mona (%d)", assigned, made.Mona)
	}

	p.signInAgainAs("mona@example.com")

	p.run("look after Bea", chromedp.WaitVisible("#viewing-for", chromedp.ByID),
		p.chooseOption("#viewing-for-picker", strconv.Itoa(int(made.Bea))),
		chromedp.Evaluate(`document.querySelector('#viewing-for-picker')
			.dispatchEvent(new Event('change'))`, nil))
	p.waitForText("#viewing-text", "the time of Bea")
	p.settled()

	if p.visible("#timer-card") {
		t.Error("the stopwatch, which is always one's own, is on screen while looking after Bea")
	}

	// The keys count the places on screen, and the week - always one's own - is
	// not among them while Bea's time is; nor is there a stopwatch for s.
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	var keys struct {
		Places []string `json:"places"`
		Names  []string `json:"names"`
		Legend []string `json:"legend"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const places = [...document.querySelectorAll('#tabs .tab[data-view]')].filter((tab) => tab.checkVisibility());

		return {
			places: places.map((tab) => tab.dataset.view),
			names: places.map((tab) => tab.textContent.trim()),
			legend: [...document.querySelectorAll('#shortcut-legend > div')]
				.filter((row) => /^[1-9]$/.test(row.querySelector('kbd').textContent))
				.map((row) => row.querySelector('dd').textContent.trim()),
		};
	})())`, &keys)

	if slices.Contains(keys.Places, "week") || len(keys.Places) < 2 {
		t.Fatalf("looking after Bea, the places on screen are %v", keys.Places)
	}

	if !slices.Equal(keys.Legend, keys.Names) {
		t.Errorf("looking after Bea, the legend gives the digits to %v, want the places on screen, %v",
			keys.Legend, keys.Names)
	}

	p.pressOnThePage("2")

	if view := p.shownView(); view != keys.Places[1] {
		t.Errorf("2 opened %q while looking after Bea, want the second place on screen, %q", view, keys.Places[1])
	}

	p.pressOnThePage("s")

	if view := p.shownView(); view != keys.Places[1] {
		t.Errorf("s led to %q while looking after Bea, who has no stopwatch of the manager's", view)
	}

	p.run("book for Bea", p.click(`.tab[data-view="timesheets"]`),
		chromedp.SetValue(`#form-timesheet input[name="durationHours"]`, "2", chromedp.ByQuery),
		chromedp.SetValue(`#form-timesheet input[name="description"]`, "written up for Bea", chromedp.ByQuery),
		p.click("#timesheet-submit"))
	p.waitForText("#table-timesheets tbody", "booked by Mona")

	p.signInAgainAs("bea@example.com")

	p.run("open the entries", p.click(`.tab[data-view="timesheets"]`))
	p.waitForText("#table-timesheets tbody", "written up for Bea")

	if row := p.text("#table-timesheets tbody"); !strings.Contains(row, "booked by Mona") {
		t.Errorf("Bea reads her entry as %q, want it to say Mona booked it", row)
	}

	p.run("open My account", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="privacy"]`))
	p.waitForText("#managers-list", "Mona")

	p.chooseLanguage("de")
	p.run("back to the entries", p.click(`.tab[data-view="timesheets"]`))
	p.waitForText("#table-timesheets tbody", "gebucht von Mona")
}

// signInAgainAs signs out and in as another of the case's accounts, past the
// greeting a first sign-in brings.
func (p *page) signInAgainAs(email string) {
	p.t.Helper()

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	p.signIn(email, teamPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
}

// The roles screen offers the team rights only once the installation has
// managers: until then they would reach nobody, and a switch that does nothing
// is worse than none.
func TestTheTeamRightsAreOfferedOnlyWhileTheInstallationHasManagers(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Roles", p.click(`.tab[data-view="roles"]`), p.startCreating("role"),
		chromedp.WaitVisible("#permission-list", chromedp.ByID))
	p.waitForNode(`#permission-list input[value="timesheets:read:own"]`)

	if n := p.count(`#permission-list input[value$=":team"]`); n != 0 {
		t.Errorf("with managers off the role editor offers %d team right(s)", n)
	}

	p.awaitJSON(`(async () => {
		await api('/settings/managers', { method: 'PUT', body: JSON.stringify({ enabled: true }) });
		await refreshAll();
		return true;
	})()`, nil)

	p.waitForNode(`#permission-list input[value="timesheets:read:team"]`)

	if n := p.count(`#permission-list input[value$=":team"]`); n != 3 {
		t.Errorf("with managers on the role editor offers %d team right(s), want 3", n)
	}
}

// The rule under a balance worked out for an account looked after names that
// account, and says the day from which every working day counts is the
// account's to choose: it is set under the account's own My account, and no
// right reaches it from anybody else's.
//
// Under Ann's balance it said "Only the days you booked on count. Choose a day
// under "My account" to count every working day." - which sent Mona to her own
// account, where the day she chose would change her balance and leave Ann's as
// it was. The manager's own balance still speaks to the manager.
func TestTheRuleUnderABalanceLookedAfterSaysWhoseDayItIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.lookingAfterTwo()

	p.showView("overtime")
	p.showTabOf("#form-overtime")
	p.run("work out Ann's balance", p.click(`#form-overtime button[type="submit"]`),
		chromedp.WaitVisible("#overtime-result", chromedp.ByQuery))

	var rule string

	p.run("read the rule under Ann's balance", chromedp.Text("#overtime-rule", &rule, chromedp.ByQuery))

	if !strings.Contains(rule, "Ann") || strings.Contains(rule, "you booked") {
		t.Errorf("under Ann's balance the rule reads %q, want one naming Ann rather than the reader", rule)
	}

	p.run("turn back to Mona's own time", p.chooseOption("#viewing-for-picker", ""),
		chromedp.Evaluate(`document.querySelector('#viewing-for-picker')
			.dispatchEvent(new Event('change'))`, nil))
	p.waitGone("#viewing-banner")
	p.settled()

	p.run("work out Mona's own balance", p.click(`#form-overtime button[type="submit"]`),
		chromedp.WaitVisible("#overtime-result", chromedp.ByQuery))
	p.waitForText("#overtime-rule", "Only the days you booked on count.")
}
