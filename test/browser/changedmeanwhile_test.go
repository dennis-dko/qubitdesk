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
		`JSON.stringify({ name: 'Erika Muster', email: 'erika@example.com', role: 'agent' })`); status != "201" {
		t.Fatalf("creating the account answered %s", status)
	}

	p.run("open the accounts", p.click(`.tab[data-view="users"]`),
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
