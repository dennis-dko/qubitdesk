//go:build browser

package browser

import (
	"slices"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// documentedPassword is the password an account is given when it is created
// without one of its own, service.SystemUserPassword, which it has to replace.
const documentedPassword = "changeme123"

// An account still on the password somebody gave it is shown only what it can
// use until it chooses its own. The server refuses every right until then -
// Authorizer.permittedPrincipal - and the screens offered every place and card the
// account's role opens all the same, each answering with that refusal: the
// maintainer asked on 2026-12-07 for everything out of reach to stay out of sight
// until the password is changed.
func TestAnAccountOnItsInitialPasswordIsShownOnlyWhatItCanUse(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		await api('/users', { method: 'POST', body: JSON.stringify({
			name: 'Erika', email: 'erika@example.com', role: 'Ticket Agent',
		}) });
		return true;
	})()`, &made)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	// Every refusal for the password is noted, so that a place or a card asking
	// the server for what it refuses shows here rather than in a notice that fades.
	p.run("note the refusals", chromedp.Evaluate(`(() => {
		window.refusedForThePassword = [];
		const real = window.fetch;
		window.fetch = async (input, init) => {
			const response = await real(input, init);
			if (response.status === 409) {
				const url = typeof input === 'string' ? input : input.url;
				response.clone().json().then((body) => {
					if (body?.error?.code === 'initialPasswordPending') window.refusedForThePassword.push(url);
				}).catch(() => {});
			}
			return response;
		};
		return true;
	})()`, nil))

	p.signIn("erika@example.com", documentedPassword)
	p.waitGone("#login-screen")
	p.waitShown("#password-banner")
	p.settled()

	// No place but My account: not in the menu, not in the dock, not among the
	// account's own.
	var places struct {
		Bar     []string `json:"bar"`
		Dock    []string `json:"dock"`
		Account []string `json:"account"`
	}

	p.evalJSON(`(() => {
		const offered = (selector) => [...document.querySelectorAll(selector)]
			.filter((place) => !place.hidden).map((place) => place.dataset.view);
		return JSON.stringify({
			bar: offered('#tabs .tab'), dock: offered('#dock [data-view]'), account: offered('#account-places .tab'),
		});
	})()`, &places)

	if len(places.Bar) > 0 || len(places.Dock) > 0 || !slices.Equal(places.Account, []string{"settings"}) {
		t.Errorf("on its initial password the account is offered %v in the menu, %v in the dock and %v among "+
			"its own places; want My account alone", places.Bar, places.Dock, places.Account)
	}

	// My account, holding what works before the password is replaced and nothing
	// else - and so offering only the tabs those cards are on.
	if !p.visible("#form-password") {
		t.Fatal("the account on its initial password is not shown the form that replaces it")
	}

	var account struct {
		Cards []string `json:"cards"`
		Tabs  []string `json:"tabs"`
	}

	p.evalJSON(`(() => JSON.stringify({
		cards: [...document.querySelectorAll('#view-settings [data-tab]')].filter((card) => !card.hidden)
			.map((card) => card.id || card.querySelector('h2')?.textContent.trim()),
		tabs: [...document.querySelectorAll('#settings-tabs [role="tab"]')].filter((tab) => !tab.hidden)
			.map((tab) => tab.dataset.cardTab),
	}))()`, &account)

	slices.Sort(account.Cards)
	slices.Sort(account.Tabs)

	if want := []string{"appearance-card", "export-card", "form-my-timezone", "form-password", "picture-card",
		"totp-card"}; !slices.Equal(account.Cards, want) {
		t.Errorf("on its initial password My account shows %v, want %v", account.Cards, want)
	}

	if want := []string{"privacy", "profile", "signin"}; !slices.Equal(account.Tabs, want) {
		t.Errorf("on its initial password My account offers the tabs %v, want %v", account.Tabs, want)
	}

	// A screen out of reach is not reached another way either: from the title,
	// which leads to the greeting, or by a button opening one directly, as the
	// release banner's once did.
	p.run("press the title", p.click("#app-title"))
	p.run("ask for the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.goToAddress("tickets")
	p.waitWhereItLeads("the tickets' address", "settings #settings", "")

	if !p.visible("#view-settings") || p.visible("#view-welcome") || p.visible("#view-tickets") {
		t.Error("a screen out of reach opened for the account on its initial password")
	}

	var refused []string

	p.evalJSON(`JSON.stringify(window.refusedForThePassword)`, &refused)

	if len(refused) > 0 {
		t.Errorf("while the initial password stood, the page asked for what the server refuses: %v", refused)
	}

	// Nor is there a bell, whatever breaks meanwhile.
	p.run("something breaks", chromedp.Evaluate(`keepFailure('It broke.', ''); true`, nil))

	if p.visible("#told") {
		t.Error("the account on its initial password is given a bell")
	}

	// Replaced, and everything comes back with it, without the page being loaded
	// again.
	p.run("replace the initial password",
		chromedp.SendKeys(`#form-password input[name="currentPassword"]`, documentedPassword, chromedp.ByQuery),
		chromedp.SendKeys(`#form-password input[name="newPassword"]`, "erikas-own-password", chromedp.ByQuery),
		p.click(`#form-password button[type="submit"]`))
	p.waitGone("#password-banner")
	p.settled()

	var back struct {
		Bar   []string `json:"bar"`
		Dock  []string `json:"dock"`
		Token bool     `json:"token"`
	}

	p.evalJSON(`(() => {
		const offered = (selector) => [...document.querySelectorAll(selector)]
			.filter((place) => !place.hidden).map((place) => place.dataset.view);
		return JSON.stringify({
			bar: offered('#tabs .tab'), dock: offered('#dock [data-view]'),
			token: !document.querySelector('#token-card').hidden,
		});
	})()`, &back)

	if !slices.Contains(back.Bar, "tickets") || !slices.Contains(back.Dock, "tickets") || !back.Token {
		t.Errorf("with the password replaced the menu offers %v, the dock %v and the token card is shown: %v; "+
			"want the tickets in both and the tokens back", back.Bar, back.Dock, back.Token)
	}
}

// The built-in administrator replaces the documented password in the setup
// wizard rather than on My account, and the places come back as they do there.
// The wizard goes on to its next step without the page reading the account
// again, so a page that went on believing the password stood kept every place out
// of sight, and its banner up, until the wizard was finished.
func TestReplacingThePasswordInTheWizardGivesThePlacesBack(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitGone("#login-screen")
	p.settled()

	p.run("the wizard asks for a password",
		chromedp.WaitVisible(`#setup-step-fields input[name="newPassword"]`, chromedp.ByQuery))

	p.run("replace it there",
		chromedp.SendKeys(`#setup-step-fields input[name="currentPassword"]`, harness.AdminPassword,
			chromedp.ByQuery),
		chromedp.SendKeys(`#setup-step-fields input[name="newPassword"]`, adminPassword, chromedp.ByQuery),
		p.click("#setup-next"))

	p.waitGone(`#setup-step-fields input[name="newPassword"]`)
	p.waitGone("#password-banner")

	var held bool

	p.evalJSON(`JSON.stringify(document.querySelector('#tab-admin').hidden)`, &held)

	if held {
		t.Error("with the password replaced in the wizard, the Settings screen is still out of reach")
	}
}
