//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// A correction saved after somebody else changed the account asks before
// writing over it. Declined, nothing is written and the form keeps what was
// typed; confirmed, what the form holds is saved over the other change.
//
// The second save used to be written over the first without a word to either
// of them: two administrators, each believing their correction had stood.
func TestACorrectionOfAnAccountChangedMeanwhileAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	if status := p.askThePage("POST", "/users",
		`JSON.stringify({ name: 'Erika Muster', email: 'erika@example.com', role: 'Ticket Agent' })`); status != "201" {
		t.Fatalf("creating the account answered %s", status)
	}

	p.run("open the accounts", p.openScreen("users"),
		chromedp.Evaluate(`loadUsers()`, nil))
	p.waitForText("#table-users tbody", "Erika Muster")
	p.run("correct the account", p.click(`#table-users tbody button[data-action="edit"]`))

	id := p.value(`#form-user input[name="id"]`)
	if id == "" || p.value(`#form-user input[name="version"]`) == "" {
		t.Fatalf("the correction opened with id %q and version %q", id, p.value(`#form-user input[name="version"]`))
	}

	// Another administrator corrects it while the form is open.
	if status := p.askThePage("PUT", "/users/"+id, `JSON.stringify({ name: 'Erika Theirs' })`); status != "200" {
		t.Fatalf("the other correction answered %s", status)
	}

	p.run("type and save", chromedp.Evaluate(`document.querySelector('#form-user').elements.name.value = 'Erika Mine'; true`, nil),
		p.click(`#user-submit`))
	p.waitForText(".confirm-card h2", "Changed in the meantime")

	p.run("keep theirs", p.click(".confirm-card button.secondary"))

	if stored := p.accountAsStored(id); stored != "Erika Theirs|erika@example.com" {
		t.Errorf("declining wrote the account: it holds %q, want the other change's name", stored)
	}

	if typed := p.value(`#form-user input[name="name"]`); typed != "Erika Mine" {
		t.Errorf("declining left %q in the form, want what was typed", typed)
	}

	p.run("save again, and mine over theirs", p.click(`#user-submit`))
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("save mine", p.click(".confirm-card button.confirm-proceed"))
	p.waitForText("#table-users tbody", "Erika Mine")

	if stored := p.accountAsStored(id); stored != "Erika Mine|erika@example.com" {
		t.Errorf("saving mine left the account holding %q, want the form's name", stored)
	}
}

// accountAsStored is an account's name and address as the server holds them.
func (p *page) accountAsStored(id string) string {
	p.t.Helper()

	var stored string

	p.run("read account "+id, chromedp.Evaluate(fmt.Sprintf(`(async () => {
		const r = await fetch('/api/v1/users/%s', { credentials: 'same-origin' });
		const account = (await r.json()).data;
		return account.name + '|' + account.email;
	})()`, id), &stored, awaitPromise))

	return stored
}

// A settings card saved after another administrator saved it asks before
// writing over their values, and saving it anyway stores what the card holds.
func TestASettingsCardChangedMeanwhileAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"))
	p.showTabOf("#form-operational")
	p.atRest()

	if p.value(`#form-operational input[name="version"]`) == "" {
		t.Fatal("the limits card was filled without a version")
	}

	// Typed rather than set, so the card counts as being filled in and nothing
	// refills it under the reader when the other save is announced.
	p.run("start changing a limit",
		chromedp.Evaluate(`document.querySelector('#form-operational').elements.sessionLifetimeHours.value = ''; true`, nil),
		chromedp.SendKeys(`#form-operational input[name="sessionLifetimeHours"]`, "6", chromedp.ByQuery))

	if status := p.askThePage("PUT", "/settings/operational", `JSON.stringify({ rateLimit: 500 })`); status != "200" {
		t.Fatalf("the other administrator's save answered %s", status)
	}

	p.run("save", p.click(`#form-operational button[type="submit"]`))
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("save mine", p.click(".confirm-card button.confirm-proceed"))
	p.atRest()

	var configured map[string]any

	p.awaitJSON(`api('/settings/operational').then((s) => s.configured ?? {})`, &configured)

	if configured["sessionLifetimeHours"] != float64(6) {
		t.Errorf("saving mine stored %v, want the session lifetime of 6 the card held", configured)
	}

	if limit, kept := configured["rateLimit"]; kept && limit != nil {
		t.Errorf("saving mine kept the other administrator's rate limit of %v the card did not hold", limit)
	}
}

// An asset changed while a colleague changes it as well asks before its next version takes
// theirs back, because a version says everything about its asset. Declined, nothing is written
// and what was typed stays - after a reload too, which brings it back with the version it was
// begun on. Confirmed, mine is the version after theirs, and the next change begins on that one.
func TestAnAssetChangedMeanwhileAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)

	// Looked at once before, so that the form held this version already when it is begun.
	p.goToAddress("assets/2/edit")
	p.waitForText("#asset-form-title", "Asset (Erika laptop)")
	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Erika laptop")
	p.goToAddress("assets/2/edit")
	p.waitEvaluates("the form", screenAndAddress, "asset-form #assets/2/edit")
	p.writeAttribute("Model", 0, "Fourteen")
	p.makeThroughTheAPI(changeTheVendor + `await changeTheVendor(2, 'Hooli');`)

	stands := func(when, want string) {
		t.Helper()

		var says string

		p.awaitJSON(`api('/cmdb/items/2').then(({ versionCount, version: { data: { SectionGeneral: [{ sub }] } } }) =>
			[versionCount, sub.Vendor?.[0].value, sub.Model?.[0].value].join(' | '))`, &says)

		if says != want {
			t.Errorf("%s the laptop is at %q, want %q", when, says, want)
		}
	}

	p.saveAsset("")
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("keep theirs", p.click(".confirm-card button.secondary"))
	stands("with theirs kept", "3 | Hooli | ")
	p.expectAssetFields("with theirs kept,", "Vendor=Globex", "Model=Fourteen")

	p.reload()
	p.waitForText("#asset-form-title", "Asset (Erika laptop)")
	p.expectAssetFields("after a reload,", "Vendor=Globex", "Model=Fourteen")
	p.saveAsset("")
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("save mine", p.click(".confirm-card button.confirm-proceed"))
	p.waitForText("#toast", "Kept as a new version")
	p.waitEvaluates("where that leads", screenAndAddress, "asset #assets/2")
	stands("with mine over theirs", "4 | Globex | Fourteen")

	p.run("change it again", p.click("#asset-edit"), chromedp.WaitVisible("#form-asset", chromedp.ByID))
	p.writeAttribute("Vendor", 0, "Initech")
	p.saveAsset("")
	p.waitEvaluates("where a change nobody got ahead of leads", screenAndAddress, "asset #assets/2")
	stands("with a change nobody got ahead of,", "5 | Initech | Fourteen")
}

// An article of the knowledge base a colleague changes while it is being corrected asks before
// anything is written over theirs. Declined, nothing is written and what was typed stays - after a
// reload too, which brings it back with the version it was begun on. Confirmed, mine is written
// and what they changed besides stays as they left it, because a correction says what it changed.
func TestAnFAQArticleChangedMeanwhileAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)
	p.goToAddress("faq/1/edit")
	p.waitForText("#faq-article-form-title", "Toner smudges")
	p.writeInTheFAQForm("title", "Mine")
	p.makeThroughTheAPI(`await api('/faq/articles/1', { method: 'PUT', body: JSON.stringify({ title: 'Theirs', keywords: 'theirs' }) });`)

	stands := func(when, want string) {
		t.Helper()

		var says string

		p.awaitJSON(`api('/faq/articles/1').then(({ title, keywords }) => title + ' | ' + keywords)`, &says)

		if says != want {
			t.Errorf("%s the article is %q, want %q", when, says, want)
		}
	}

	p.run("send it", p.click("#faq-article-submit"))
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("keep theirs", p.click(".confirm-card button.secondary"))
	stands("with theirs kept", "Theirs | theirs")

	p.reload()
	p.waitEvaluates("what was typed after a reload", `document.querySelector('#form-faq-article').elements.title.value`, "Mine")
	p.run("send it again", p.click("#faq-article-submit"))
	p.waitForText(".confirm-card h2", "Changed in the meantime")
	p.run("save mine", p.click(".confirm-card button.confirm-proceed"))
	p.waitForText("#faq-article-heading", "Mine")
	stands("with mine over theirs", "Mine | theirs")

	p.run("correct it again", p.click("#faq-article-edit"), chromedp.WaitVisible("#form-faq-article", chromedp.ByID))
	p.writeInTheFAQForm("title", "Mine again")
	p.run("send that", p.click("#faq-article-submit"))
	p.waitForText("#faq-article-heading", "Mine again")
	stands("with a correction nobody got ahead of", "Mine again | theirs")
}

// So does a customer's, an organisation's and a contact's alike.
func TestACustomerChangedMeanwhileAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	for _, customer := range []struct{ kind, id, called, field, theirs string }{
		{"organisation", "1", "Harbour Logistics", "city", `{ city: 'Theirs', street: 'Theirs' }`},
		{"contact", "2", "Ann Anders", "city", `{ city: 'Theirs', street: 'Theirs' }`},
	} {
		path := "/" + customer.kind + "s/" + customer.id
		stands := func(when, want string) {
			t.Helper()

			var says string

			p.awaitJSON(`api('`+path+`').then(({ city, street }) => city + ' | ' + street)`, &says)

			if says != want {
				t.Errorf("%s the %s is at %q, want %q", when, customer.kind, says, want)
			}
		}

		p.goToAddress(customer.kind + "s/" + customer.id + "/edit")
		p.waitForText("#"+customer.kind+"-form-title", customer.called)
		p.writeInTheCustomersForm(customer.kind, customer.field, "Mine")
		p.makeThroughTheAPI(`await api('` + path + `', { method: 'PUT', body: JSON.stringify(` + customer.theirs + `) });`)

		p.run("send it", p.click("#"+customer.kind+"-submit"))
		p.waitForText(".confirm-card h2", "Changed in the meantime")
		p.run("keep theirs", p.click(".confirm-card button.secondary"))
		stands("with theirs kept", "Theirs | Theirs")

		p.reload()
		p.waitEvaluates("what was typed after a reload", `document.querySelector('#form-`+customer.kind+`').elements.`+customer.field+`.value`, "Mine")
		p.run("send it again", p.click("#"+customer.kind+"-submit"))
		p.waitForText(".confirm-card h2", "Changed in the meantime")
		p.run("save mine", p.click(".confirm-card button.confirm-proceed"))
		p.waitForText("#"+customer.kind+"-facts", "CityMine")
		stands("with mine over theirs", "Mine | Theirs")
	}
}
