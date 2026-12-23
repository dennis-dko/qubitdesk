//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// What was typed and not saved is still there after the page is loaded again.
//
// Reloading is not always a decision. It is a stray F5, a browser deciding the
// tab has been idle long enough, a certificate prompt, a laptop coming back from
// sleep - and whatever the reason, everything in a half-filled form was gone,
// with the form coming back from the server looking like one nobody had touched.
// There was not even anything on screen afterwards to say it had happened.
//
// The password is the exception and is checked here rather than left implied: a
// draft is written to storage, and nothing is worth putting a password there
// for.
func TestWhatWasTypedIsStillThereAfterAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")

	// A server dialect, or the fields typed into below are not on screen at all.
	p.run("choose postgres",
		chromedp.SetValue(`#form-datasource select[name="dialect"]`, "postgres",
			chromedp.ByQuery))

	typed := map[string]string{
		"host": "db.example.invalid", "name": "qubitdesk_live", "user": "qubitdesk_admin",
	}

	// Emptied first, the way a person empties a box - with the input event that
	// marks the form as being filled in, so a load arriving late leaves it alone:
	// the card is filled with the connection in force, and what is being checked
	// is that the typing survives, not what it was typed after.
	for field, value := range typed {
		selector := `#form-datasource [name="` + field + `"]`

		p.run("empty the "+field, chromedp.Evaluate(`(() => {
			const box = document.querySelector('`+selector+`');

			box.value = '';
			box.dispatchEvent(new Event('input', { bubbles: true }));

			return true;
		})()`, nil))
		p.run("type the "+field, chromedp.SendKeys(selector, value, chromedp.ByQuery))
	}

	const secret = "a-password-that-must-not-be-written-down"

	p.run("type the password", chromedp.SendKeys(
		`#form-datasource [name="password"]`, secret, chromedp.ByQuery))

	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settleWizard()
	p.settled()

	p.run("open Settings again", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))

	if got := p.value(`#form-datasource select[name="dialect"]`); got != "postgres" {
		t.Errorf("the type reads %q after a reload; postgres was chosen", got)
	}

	for field, value := range typed {
		if got := p.value(`#form-datasource [name="` + field + `"]`); got != value {
			t.Errorf("the %s field reads %q after a reload; %q was typed into it",
				field, got, value)
		}
	}

	if got := p.value(`#form-datasource [name="password"]`); got != "" {
		t.Errorf("the password came back after a reload as %q", got)
	}

	// And it is not sitting in storage waiting to.
	var kept string

	p.run("read what was written down", chromedp.Evaluate(`
		JSON.stringify(Object.keys(sessionStorage)
			.filter((key) => key.startsWith('qubitdesk.draft.'))
			.map((key) => sessionStorage.getItem(key)))`, &kept))

	if strings.Contains(kept, secret) {
		t.Error("the password was written into storage along with the rest of the form")
	}

	// And signing out takes the lot: a draft belongs to whoever typed it, and
	// this application does not leave one person's half-written work for the next.
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	var after string

	p.run("read them again", chromedp.Evaluate(`
		JSON.stringify(Object.keys(sessionStorage).filter((key) => key.startsWith('qubitdesk.draft.')))`,
		&after))

	if after != "[]" {
		t.Errorf("drafts survived signing out: %s", after)
	}
}

// What was chosen is still chosen after a reload where the list does not hold it
// by itself - a contact a search found behind the first the list offers - and
// where several were chosen of one list, whose value is the first of them alone.
func TestWhatWasChosenIsStillChosenAfterAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`
		for (let i = 1; i <= 25; i++) await send('/contacts', { name: 'Aardvark ' + String(i).padStart(2, '0') });
		await send('/contacts', { name: 'Zoe Zimmer' });
		await send('/dynamic-fields', { name: 'Affected', label: 'Affected', object: 'ticket', type: 'multiselect',
			options: ['Mail', 'Files', 'Printing'].map((label) => ({ key: label.toLowerCase(), label })) });`)

	const contact, search, affected = `#form-ticket [name="contactId"]`, `#form-ticket [name="contactSearch"]`, `#form-ticket [name="dynamic.Affected"]`

	chosen := `['` + contact + `', '` + affected + `'].map((select) => [...document.querySelector(select).selectedOptions]
		.map((option) => option.textContent).join(' and ')).join(', ')`

	p.beginATicket()
	p.searchFor(search, "Zimmer")
	p.run("choose Zoe, the mail and the printing", p.chooseOptionByText(contact, "Zoe Zimmer"), chromedp.Evaluate(`(() => {
		const select = document.querySelector('`+affected+`');
		for (const option of select.options) option.selected = option.value !== 'files';
		select.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))
	p.searchFor(search, "")
	p.waitEvaluates("how many contacts are offered", `String(document.querySelectorAll('`+contact+` option').length)`, "22")
	p.waitEvaluates("what is chosen", chosen, "Zoe Zimmer, Mail and Printing")

	p.reload()
	p.waitEvaluates("what is chosen after a reload", chosen, "Zoe Zimmer, Mail and Printing")
	p.run("open the ticket", chromedp.SetValue(`#form-ticket [name="title"]`, "Alpha printer", chromedp.ByQuery),
		writeFormatted(`#form-ticket [name="body"]`, "It jams."), p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Alpha printer")
	p.waitEvaluates("who the ticket is for and what it says", `openTicketShown.contactName + ' ' + openTicketShown.fields.Affected.join(' ')`,
		"Zoe Zimmer mail printing")
}

// An article is kept with the ticket it was written for. The article form is one
// form for every ticket, and what was half written in it stayed when another
// ticket was opened - one press from going into that ticket - and came back
// after a reload under whichever ticket was open. With an answer by mail it is
// worse than words in the wrong place: the address typed for one customer stood
// in the next ticket's form, and the answer went to them. So each ticket keeps
// its own: another ticket opens on an empty form, its own words come back when
// it is opened again - a template it was started from too, which no typing
// announces - a reload keeps both where they were written, with the templates
// still offered beside a draft put back, and an article sent takes its draft
// with it and nobody else's, even when another ticket was opened while it was on
// its way.
func TestAnArticleIsKeptWithTheTicketItWasWrittenFor(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen']) {
			await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });
		}
		await send('/response-templates', { name: 'On it', body: 'We are on it.' });`)

	const body = `#form-article [name="body"]`

	written := func(step, ticket, want string) {
		t.Helper()

		p.openTicketTitled(ticket)

		if got := p.value(body); got != want {
			t.Errorf("%s: the article form of %s reads %q, want %q", step, ticket, got, want)
		}
	}

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Alpha printer")
	p.run("write for Alpha", chromedp.SendKeys(body+" .text-surface", "Alpha's answer", chromedp.ByQuery))

	written("another ticket", "Beta screen", "")
	p.startFromTheTemplate("On it")
	written("back to the first", "Alpha printer", "Alpha's answer")
	written("back to the template", "Beta screen", "We are on it.")

	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settleWizard()
	p.settled()
	p.run("open the tickets again", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))

	written("after a reload", "Beta screen", "We are on it.")

	var offered []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#form-article [name="template"] option')]
		.map((option) => option.textContent))`, &offered)

	if !slices.Contains(offered, "On it") || !p.visible(`#form-article label:has(> [name="template"])`) {
		t.Errorf("beside a draft put back after a reload, the templates offered are %q", offered)
	}

	written("after a reload", "Alpha printer", "Alpha's answer")

	p.run("back to the list", p.click("#ticket-close"))
	written("opened again", "Alpha printer", "Alpha's answer")

	var alpha int

	p.evalJSON(`String(openTicketShown.id)`, &alpha)
	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", alpha))
	p.run("send Alpha's answer", p.click(`#form-article button[type="submit"]`))
	p.awaitTheHeldRequest()
	written("while Alpha's answer is on its way", "Beta screen", "We are on it.")
	p.answerTheHeldRequest()
	p.atRest()

	written("once the other was sent", "Beta screen", "We are on it.")
	written("once it was sent", "Alpha printer", "")
	p.waitForText("#ticket-articles", "Alpha's answer")
}

// A draft written by an older version is dropped rather than put back.
//
// A draft is a snapshot of a form, and a form is not a fixed thing: fields are
// added, a default changes, a card starts filling something in that it used to
// leave blank. A draft from before such a change is no longer a record of what
// somebody typed - it is a record of how the screen used to behave.
//
// Reported as exactly that. The connection card learnt to name the database this
// process is connected to; a draft from the version before still held the empty
// type it used to leave, and restoring it put the card back to naming nothing -
// on an installation that had just been updated to fix precisely that.
func TestADraftFromAnotherVersionIsNotPutBack(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")
	p.settled()

	running := p.value(`#form-datasource select[name="dialect"]`)

	if running == "" {
		t.Fatal("the card names no type before anything was drafted, so this case " +
			"is about to prove nothing")
	}

	// A draft of the shape the version before this one left behind: the type
	// blank, written down under a version that is not the one running.
	p.run("plant a draft from an older version", chromedp.Evaluate(`
		(() => {
			// Under this account's own prefix: a draft belongs to whoever wrote
			// it, and one filed under anybody else is not found at all - which
			// would make this case pass without proving anything.
			sessionStorage.setItem('qubitdesk.draft.' + me.user.id + '.form-datasource',
				JSON.stringify({
				version: 'v0.0.1-before',
				values: { dialect: '', name: '', host: '', port: '', user: '', sslMode: '' },
			}));

			return 1;
		})()`, nil))

	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settleWizard()
	p.settled()

	p.run("open Settings again", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")

	if got := p.value(`#form-datasource select[name="dialect"]`); got != running {
		t.Errorf("the card names %q after a draft from another version was found; "+
			"it named %q before, and the process has not changed database", got, running)
	}

	// And it is gone rather than skipped again on every load.
	var left string

	p.run("look for the draft", chromedp.Evaluate(
		`String(sessionStorage.getItem('qubitdesk.draft.' + me.user.id + '.form-datasource') ?? '')`,
		&left))

	if left != "" {
		t.Errorf("the draft from another version is still stored: %s", left)
	}

	// What this version writes is stamped, or the next update repeats all of it.
	p.run("type something", chromedp.SendKeys(
		`#form-datasource [name="name"]`, "qubitdesk_live", chromedp.ByQuery))

	var stamped string

	p.run("read what was written down", chromedp.Evaluate(
		`String(sessionStorage.getItem('qubitdesk.draft.' + me.user.id + '.form-datasource') ?? '')`,
		&stamped))

	if !strings.Contains(stamped, `"version":"`) || strings.Contains(stamped, `"version":""`) {
		t.Errorf("a draft written now carries no version: %s", stamped)
	}
}

// A form the browser fills in by itself goes on showing what is saved, and one a
// person types in is still theirs.
//
// Firefox's password manager puts the saved sign-in into every pair of a text
// field and a password field the moment the page loads - the directory's bind
// DN and password, the provider's client id and secret, the database's user and
// password - and announces it with input and change, as typing does. The cards
// counted as being filled in, their loaders left them alone, and after every
// reload the maintainer found nothing he had saved in them, on 2026-12-03. The
// browser's own insertion stands in for the password manager here: trusted, and
// with no key, press, paste or drop before it.
func TestAFormTheBrowserFillsInGoesOnShowingWhatIsSaved(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	if status := p.askThePage("PUT", "/settings/ldap", `JSON.stringify({
		enabled: false, host: 'ldap.example.com', port: 389, baseDn: 'ou=people,dc=example,dc=com',
		bindDn: 'cn=reader,dc=example,dc=com', userFilter: '(uid=%s)', nameAttribute: 'cn',
		emailAttribute: 'mail', idAttribute: 'entryUUID', defaultRole: '' })`); status != "200" {
		t.Fatalf("storing a directory answered %s", status)
	}

	p.run("open Settings", p.openFromTheAccount("admin"))
	p.showTabOf("#form-ldap")
	p.run("load what is saved", chromedp.Evaluate(`loadAdmin()`, nil, awaitPromise))

	p.run("the browser fills its sign-in in",
		chromedp.Evaluate(`(() => {
			const field = document.querySelector('#form-ldap [name="bindDn"]');
			field.focus();
			field.select();
		})()`, nil),
		input.InsertText("admin@local"))
	p.run("the screen refreshes", chromedp.Evaluate(`loadAdmin()`, nil, awaitPromise))

	var card struct {
		BindDN  string `json:"bindDn"`
		Editing bool   `json:"editing"`
		Draft   bool   `json:"draft"`
	}

	read := `JSON.stringify({
		bindDn: document.querySelector('#form-ldap').elements.bindDn.value,
		editing: document.querySelector('#form-ldap').dataset.editing === 'yes',
		draft: Object.keys(sessionStorage).some((key) => key.endsWith('.form-ldap')),
	})`

	p.evalJSON(read, &card)

	if card.BindDN != "cn=reader,dc=example,dc=com" || card.Editing || card.Draft {
		t.Errorf("after the browser filled the bind DN in, the card shows %q, being edited %v, "+
			"a draft kept %v; want the saved bind DN, followed from the server", card.BindDN, card.Editing, card.Draft)
	}

	p.run("a person types", chromedp.SendKeys(`#form-ldap [name="host"]`, "-two", chromedp.ByQuery))
	p.evalJSON(read, &card)

	if !card.Editing || !card.Draft {
		t.Errorf("after a person typed in the card it is being edited %v with a draft kept %v; want both, "+
			"so that a refresh does not take what they typed", card.Editing, card.Draft)
	}
}
