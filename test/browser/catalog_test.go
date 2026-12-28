//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The general catalog is kept on its screen: the deployment states that ship
// are named in the reader's words, each with what it means; a value is added to
// a list with the functionality the list asks for; a list asking for none puts
// the question away, and a class of its own is made by adding its first value;
// and a value is retired from its row rather than deleted.
func TestTheGeneralCatalogIsKeptOnItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open what the assets are set up with", p.openScreen("assetsetup"),
		chromedp.WaitVisible("#form-catalog-class", chromedp.ByID))
	p.run("choose the deployment states",
		p.chooseOption(`#form-catalog-class [name="class"]`, "ITSM::ConfigItem::DeploymentState"))
	p.waitForText("#table-catalog tbody", "Planned")

	if rows := p.text("#table-catalog tbody"); !strings.Contains(rows, "before use") ||
		strings.Contains(rows, "test-qa") {
		t.Errorf("the deployment states read %q; want them and what each means in words", rows)
	}

	p.run("add staging", p.startCreating("catalog"),
		chromedp.SetValue(`#form-catalog [name="name"]`, "staging", chromedp.ByQuery),
		p.chooseOption(`#form-catalog [name="functionality"]`, "preproductive"),
		p.click("#catalog-submit"))
	p.waitForText("#table-catalog tbody", "staging")

	p.run("start a list of its own", p.startCreating("catalog"),
		chromedp.SetValue(`#form-catalog [name="class"]`, "ITSM::ConfigItem::Laptop::Brand", chromedp.ByQuery))

	if p.visible("#catalog-functionality") {
		t.Error("a list whose values mean nothing to the code still asks what a value means")
	}

	p.run("add its first value",
		chromedp.SetValue(`#form-catalog [name="name"]`, "Acme", chromedp.ByQuery),
		p.click("#catalog-submit"))
	p.waitForText("#table-catalog tbody", "Acme")

	p.run("correct Acme", p.click(`#table-catalog tbody td.actions button.link`))
	p.waitForText("#catalog-form-title", "Acme")
	p.run("retire it", chromedp.SetValue(`#form-catalog [name="validity"]`, "invalid", chromedp.ByQuery), p.click("#catalog-submit"))
	p.waitForText("#toast", "Value saved")
	p.waitForText("#table-catalog tbody", "invalid")
	p.settled()

	// The third validity: withdrawn as invalid is, and said to be coming back.
	p.run("correct Acme again", p.click(`#table-catalog tbody td.actions button.link`))
	p.waitForText("#catalog-form-title", "Acme")

	if chosen := p.value(`#form-catalog [name="validity"]`); chosen != "invalid" {
		t.Errorf("the correction shows the validity %q; want the one Acme was given", chosen)
	}

	p.run("withdraw it for a while", chromedp.SetValue(`#form-catalog [name="validity"]`, "invalid-temporarily", chromedp.ByQuery),
		p.click("#catalog-submit"))
	p.waitForText("#table-catalog tbody", "invalid-temporarily")
}

// The lists the assets pick from are set up, so they stand under Settings: whoever holds
// that right alone is led to them from there, and is offered no assets, which they may not
// see.
func TestWhoSetsUpTheCatalogAloneIsLedToItUnderSettings(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/roles', { name: 'cataloguer', permissions: ['catalog:write'] });`)
	p.createAccount(t, "lists@example.com", "what-there-is-to-pick-1", "cataloguer", "Agent User")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("lists@example.com", "what-there-is-to-pick-1")
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	if p.visible(`#tabs > .tab[data-view="assets"]`) {
		t.Error("somebody who may see no asset is offered the place they are listed at")
	}

	p.run("open Settings from the menu", p.click("#who"),
		p.click(`#account-places .tab[data-view="administration"]`))
	p.waitShown("#catalog-card")
	p.waitShown("#classdef-card")
}
