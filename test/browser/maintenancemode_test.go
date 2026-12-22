//go:build browser

package browser

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The switch has to work from the screen it lives on, and the notice has to be
// visible afterwards - including on the sign-in screen, which is the only place
// somebody turned away can read anything at all.
func TestTurningMaintenanceModeOnAndOffFromTheInterface(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#form-maintenance", chromedp.ByID))

	p.run("turn it on",
		chromedp.SendKeys(`#form-maintenance input[name="message"]`, "Restoring a backup", chromedp.ByQuery),
		p.click(`#form-maintenance input[name="enabled"]`),
		p.click(`#form-maintenance button[type="submit"]`),
		// Switching it on asks first. The question is in the page rather than
		// drawn by the browser, so it can simply be answered - a native dialog
		// had to be intercepted, because a headless browser has nobody to click
		// it and an unanswered one blocks every later action.
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
	)

	p.run("confirm", p.click(`.confirm-actions button.danger`))

	p.waitForText("#maintenance-banner", "Restoring a backup")

	// Signed out, the notice is what a person sees instead of silence - the one
	// inside the sign-in screen. This asked after the banner at the top of the
	// page, which the sign-in screen has always covered: checkVisibility does not
	// see one element under another, so the case passed on a notice nobody could
	// read, and failed only once the page under the screen stopped being drawn.
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if !p.visible("#login-maintenance") ||
		!strings.Contains(p.text("#login-maintenance"), "Restoring a backup") {
		t.Errorf("the notice is not shown on the sign-in screen, where it matters most: %q",
			p.text("#login-maintenance"))
	}

	// And back in, the administrator can end it.
	p.signIn(harness.AdminEmail, adminPassword)
	p.waitGone("#login-screen")
	p.settleWizard()

	p.run("turn it off", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#form-maintenance", chromedp.ByID),
		p.click(`#form-maintenance input[name="enabled"]`),
		p.click(`#form-maintenance button[type="submit"]`),
	)

	deadline := time.Now().Add(waitPatience)
	for time.Now().Before(deadline) {
		if !p.visible("#maintenance-banner") {
			return
		}

		time.Sleep(250 * time.Millisecond)
	}

	t.Errorf("the notice is still shown after maintenance mode was turned off: %q",
		p.text("#maintenance-banner"))
}

// The sign-in screen says who may still come in.
//
// The notice above it is whatever the administrator typed - "back at 14:00" -
// which says nothing about why this particular password was refused, so somebody
// tries it again.
func TestTheSignInScreenSaysWhoMaySignInDuringMaintenance(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#form-maintenance", chromedp.ByID))

	p.run("go out of service",
		p.click(`#form-maintenance input[name="enabled"]`),
		p.click(`#form-maintenance button[type="submit"]`),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery))

	p.run("confirm", p.click(".confirm-overlay button:not(.secondary)"))
	p.waitForText("#toast", "out of service")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if !p.visible("#login-maintenance-who") {
		t.Fatal("the sign-in screen does not say who may sign in while the " +
			"installation is out of service")
	}

	said := strings.ToLower(p.text("#login-maintenance-who"))
	if !strings.Contains(said, "admin") {
		t.Errorf("the sign-in screen says %q, without naming who may still come in",
			p.text("#login-maintenance-who"))
	}
}

// The administration screen no longer claims the built-in account is alone.
//
// Everyone who may administer the installation can work during maintenance -
// that is what the server does - and the sentence beside the switch said the
// opposite, which is the kind of wrong that gets believed.
func TestTheMaintenanceCardNamesEveryoneWhoMayWork(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#form-maintenance", chromedp.ByID))

	said := p.text(`#form-maintenance [data-i18n="maint.who"]`)

	if strings.Contains(said, "including other administrators") {
		t.Errorf("the maintenance card still turns other administrators away: %q", said)
	}

	if !strings.Contains(said, "anyone whose roles include that right") {
		t.Errorf("the maintenance card does not say who else may work: %q", said)
	}
}

// The question asked before going out of service names everyone who may still
// work, as the card does.
//
// The card was corrected when maintenance began letting everybody who may
// administer past rather than the built-in account alone; the dialog that asks
// before the switch goes on was not, and went on saying "everyone except this
// account will be turned away". That is the sentence read at the moment of
// deciding, by an administrator about to restore a database while a colleague
// holding the administrator role can still write to it.
func TestTheMaintenanceQuestionNamesEveryoneWhoMayWork(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#form-maintenance", chromedp.ByID))

	for _, language := range []struct{ code, rule, alone string }{
		{"en", "administer", "except this account"},
		{"de", "verwalten dürfen", "außer diesem Konto"},
	} {
		p.chooseLanguage(language.code)

		// The card is what the question has to agree with.
		card := p.text(`#form-maintenance [data-i18n="maint.who"]`)
		if !strings.Contains(card, language.rule) {
			t.Fatalf("%s: the card no longer says who may work in the words this case "+
				"holds the question to, %q: %q", language.code, language.rule, card)
		}

		p.run("ask to go out of service",
			p.click(`#form-maintenance input[name="enabled"]`),
			p.click(`#form-maintenance button[type="submit"]`),
			chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery))

		asked := p.text(".confirm-overlay")

		p.run("decline", p.click(".confirm-actions button.secondary"),
			chromedp.WaitNotPresent(".confirm-overlay", chromedp.ByQuery))

		if strings.Contains(asked, language.alone) || !strings.Contains(asked, language.rule) {
			t.Errorf("%s: the question before going out of service turns away everyone "+
				"but this account, where everybody who may administer stays: %q",
				language.code, asked)
		}
	}
}

// A notice stands as wide as the cards under it, and where they stand.
//
// The maintainer found on 2026-12-02 that the maintenance notice was a strip
// in the middle of the screen over cards twice its width: in the page's column,
// which centres what it holds, a notice took the width of its sentence.
func TestANoticeStandsAsWideAsTheCards(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var on bool

	p.awaitJSON(`(async () => {
		await api('/settings/maintenance', { method: 'PUT', body: JSON.stringify({ enabled: true, message: '' }) });
		await refreshAll();
		return true;
	})()`, &on)

	for _, width := range []int64{1600, 1280, 390} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))

		var edges struct {
			Notice []float64 `json:"notice"`
			Card   []float64 `json:"card"`
		}

		p.awaitJSON(`(async () => {
			await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
			const edges = (e) => { const r = e.getBoundingClientRect(); return [r.left, r.right]; };
			const card = [...document.querySelectorAll('main .card')].find((c) => c.getBoundingClientRect().width > 0);
			return { notice: edges(document.querySelector('#maintenance-banner')), card: edges(card) };
		})()`, &edges)

		if math.Abs(edges.Notice[0]-edges.Card[0]) > 1 || math.Abs(edges.Notice[1]-edges.Card[1]) > 1 {
			t.Errorf("%dpx: the notice runs from %.0f to %.0f and the cards from %.0f to %.0f",
				width, edges.Notice[0], edges.Notice[1], edges.Card[0], edges.Card[1])
		}
	}
}

// A sign-in refused because the installation is out of service says so.
//
// The server answers such a sign-in 503 rather than 401, because the password
// was right, and the page put up "email address or password is not correct"
// for every refusal alike - which sends somebody to reset a password that
// works, as the maintainer found on 2026-12-02. A wrong password still reads as
// a wrong password.
func TestASignInRefusedForMaintenanceSaysSo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)
	switchMaintenanceOn(t, p, "")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitShown("#login-error")

	if said := p.text("#login-error"); strings.Contains(said, "not correct") || !strings.Contains(strings.ToLower(said), "admin") {
		t.Errorf("a right password refused for maintenance reads %q, want it said that only administrators may sign in", said)
	}

	p.run("start again", chromedp.Evaluate(`document.querySelector('#form-login input[name="email"]').value = ''`, nil))
	p.signIn(workerEmail, "not-the-password-1")
	p.waitForText("#login-error", "not correct")
}

// Who may still sign in during maintenance can be read on the sign-in screen.
//
// It stood as a muted line straight on the backdrop, half lost in its drawing,
// and the maintainer asked on 2026-12-02 for it to stand out. It stands on a
// ground of its own now, in the screen's text colour, as wide as the notice
// above it.
func TestWhoMaySignInDuringMaintenanceCanBeRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	switchMaintenanceOn(t, p, "")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitShown("#login-maintenance-who")

	var who struct {
		Ground string  `json:"ground"`
		Colour string  `json:"colour"`
		Text   string  `json:"text"`
		Width  float64 `json:"width"`
		Notice float64 `json:"notice"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const who = document.querySelector('#login-maintenance-who');
		const probe = document.createElement('span');
		probe.style.color = 'var(--text)';
		document.body.append(probe);
		const text = getComputedStyle(probe).color;
		probe.remove();
		return {
			ground: getComputedStyle(who).backgroundColor,
			colour: getComputedStyle(who).color,
			text,
			width: who.getBoundingClientRect().width,
			notice: document.querySelector('#login-maintenance').getBoundingClientRect().width,
		};
	})())`, &who)

	if who.Ground == "rgba(0, 0, 0, 0)" || who.Colour != who.Text || math.Abs(who.Width-who.Notice) > 1 {
		t.Errorf("who may sign in stands on %s in %s (the text colour is %s), %.0fpx wide under a notice %.0fpx wide",
			who.Ground, who.Colour, who.Text, who.Width, who.Notice)
	}
}
