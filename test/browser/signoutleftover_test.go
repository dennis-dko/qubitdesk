//go:build browser

package browser

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// An import checked by one account leaves nothing behind for the next.
//
// The import cards are not forms, so the sign-out's form reset never reached
// them: the file stayed chosen, the verdict stayed written and the Import button
// stayed offered - a clean verdict brings it with it. The checked rows went too
// little further: the sign-out redraws for the language, which drew a kept
// verdict straight back, and the tables' own cards were never emptied at all. So
// whoever signed in next found the last person's rows and a button that would
// write them as their own.
func TestASignOutTakesAnImportsFileAndVerdictWithIt(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)

	people, err := spreadsheet.WriteUsers("en", []spreadsheet.UserRow{
		{Name: "A name of somebody else's", Email: "else@example.com", Roles: "agent"},
	})
	if err != nil {
		t.Fatalf("building the people: %v", err)
	}

	roles, err := spreadsheet.WriteRoles("en", []string{"tickets:read"}, []spreadsheet.RoleRow{
		{Name: "elsewhere", Description: "A role of somebody else's", Granted: []string{"tickets:read"}},
	})
	if err != nil {
		t.Fatalf("building the roles: %v", err)
	}

	peoplePath := filepath.Join(dir, "people.xlsx")
	rolesPath := filepath.Join(dir, "roles.xlsx")

	for path, book := range map[string][]byte{peoplePath: people, rolesPath: roles} {
		if err := os.WriteFile(path, book, 0o600); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}

	p := open(t)
	p.readyAdmin()

	const (
		peopleCard = `#view-users .card:has(input[type="file"])`
		rolesCard  = `#view-roles .card:has(input[type="file"])`
	)

	p.run("check a file of people", p.openScreen("users"),
		chromedp.WaitVisible(peopleCard, chromedp.ByQuery),
		chromedp.SetUploadFiles(peopleCard+` input[type="file"]`, []string{peoplePath}, chromedp.ByQuery),
		p.click(peopleCard+` button[data-i18n="wb.preview"]`))
	p.waitForText(peopleCard+" table.import-preview tbody", "A name of somebody else's")

	// The check opens over the screen; closed, its verdict and the file stay behind
	// for the sign-out to take away.
	p.run("close the check", chromedp.KeyEvent("\u001b"))

	p.run("check a file of roles", p.openScreen("roles"),
		chromedp.WaitVisible(rolesCard, chromedp.ByQuery),
		chromedp.SetUploadFiles(rolesCard+` input[type="file"]`, []string{rolesPath}, chromedp.ByQuery),
		p.click(rolesCard+` button[data-i18n="wb.preview"]`))
	p.waitForText(rolesCard+" table.import-preview tbody", "A role of somebody else's")
	p.run("close that check too", chromedp.KeyEvent("\u001b"))

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left struct {
		Rows, Files int
		Offered     bool
		Said        string
	}

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const cards = ['`+peopleCard+`', '`+rolesCard+`'].map((s) => document.querySelector(s));

		return {
			rows: cards.filter((c) => /somebody else's/.test(c.querySelector('table.import-preview tbody').textContent)).length,
			files: cards.reduce((n, c) => n + c.querySelector('input[type="file"]').files.length, 0),
			offered: cards.some((c) => !c.querySelector('button[data-i18n="wb.import"]').hidden),
			said: cards.map((c) => c.querySelector('p.muted:not([data-i18n])')?.textContent ?? '').join(''),
		};
	})()`, &left))

	if left.Rows > 0 {
		t.Errorf("%d import card(s) still show the rows the last account checked", left.Rows)
	}

	if left.Files > 0 {
		t.Errorf("%d file(s) are still chosen for whoever signs in next", left.Files)
	}

	if left.Offered {
		t.Error("an Import button is still offered for the last account's file")
	}

	if left.Said != "" {
		t.Errorf("the verdict on the last account's file is still written: %q", left.Said)
	}
}

// Every form left correcting a record goes back to creating one when its
// account signs out.
//
// The sign-out resets every form, and a reset leaves a hidden field's value
// where it was - which is why each form's own reset clears its id by hand. Those
// resets were not called on the way out, so a form somebody had been correcting
// kept the record's id under its "edit" heading. Whoever signed in next and
// filled it in to make something new changed the record the last person had
// open: an administrator adding an account overwrote the one their predecessor
// was correcting.
//
// It held the account and the role form alone while the ticket system added
// seven more of the shape - the ticket, the queue, the three catalogs, the
// organisation and the contact - and the sign-out reset none of them; the change
// and its work order were the next two. So the
// forms are found by the hidden id they hold rather than named, a record is
// opened in each, and a form the case cannot open one in stops it: the next form
// of the kind is taught to the case instead of passed over by it.
func TestASignOutPutsEveryFormBackToCreating(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		await send('/users', { name: 'Wilma', email: 'wilma@example.com', role: 'Ticket Agent', password: 'wilma-password-1' });
		const acme = await send('/organisations', { name: 'Acme' });
		const ann = await send('/contacts', { name: 'Ann', organisationId: acme.id });
		const queue = (await api('/queues')).items[0];
		await send('/tickets', { title: 'Printer', queueId: queue.id, body: 'It jams.', contactId: ann.id });
		await send('/calendars', { name: 'Office', hours: [{ weekday: 1, from: '08:00', to: '17:00' }] });
		await send('/service-levels', { name: 'Gold', solutionMinutes: 480 });
		const escalate = await send('/macros', { name: 'Escalate', actions: [] });
		await send('/jobs', { name: 'Escalate the desk', filter: { groups: [{ conditions: [
			{ field: 'queue', operator: 'in', values: [String(queue.id)] }] }] }, macroIds: [escalate.id] });
		await send('/response-templates', { name: 'Thanks', body: 'Thank you.' });
		await send('/mail-accounts', { name: 'Support', host: 'imap.example.com', port: 993,
			username: 'support@example.com', password: 'mail-password', security: 'tls', queueId: queue.id });
		await send('/mail-filters', { name: 'Newsletters', conditions: [{ header: 'List-Id', pattern: '.' }],
			set: { ignore: true } });
		await send('/mail-oauth-profiles', { name: 'Google', authUrl: 'https://accounts.google.com/o/oauth2/v2/auth',
			tokenUrl: 'https://oauth2.googleapis.com/token', clientId: 'client-1' });
		await send('/system-addresses', { email: 'desk@example.com', queueId: queue.id });
		await send('/dynamic-fields', { name: 'Device', label: 'Device', object: 'ticket', type: 'text' });
		const todo = await send('/me/ticket-searches', { name: 'Still to do', query: 'unfinished=true' });
		await send('/me/dashboard-widgets', { searchId: todo.id, kind: 'count' });
		const printers = await send('/faq/categories', { name: 'Printers' });
		await send('/faq/articles', { categoryId: printers.id, title: 'Toner', body: 'Shake it.' });
		await send('/notification-definitions', { name: 'Opened', events: ['TicketCreate'],
			recipients: ['AgentOwner'], messages: [{ language: 'en', subject: 'New', body: 'Opened.' }] });
		await send('/exec-plans', { name: 'Mornings', type: 'TimeBased', weekdays: [1], times: ['08:00'] });
		const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => ({
				...(a.required ? { value: a.type === 'Date' ? '2026-11-21' : 'kept' } : {}),
				...(a.sub && a.sub.length ? { sub: least(a.sub) } : {}),
			}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		await send('/cmdb/items', { classId: place.id, name: 'Head office',
			deploymentStateId: await offered('ITSM::ConfigItem::DeploymentState'),
			incidentStateId: await offered('ITSM::Core::IncidentState'), data: least(definition.attributes) });
		const swap = await send('/changes', { title: 'Swap the switch' });
		await send('/changes/' + swap.id + '/work-orders', { title: 'Install it' });
		await refreshAll();
		return true;
	})()`, &made)

	// Each by what a person would press: a row's edit button - the
	// administrator's own account offers none, so Wilma's, and a shipped state
	// offers none, so the first that does.
	openers := map[string]string{
		"form-user":         `#table-users tbody button[data-action="edit"]`,
		"form-role":         `#table-roles tbody td.actions [data-action="view"]`,
		"form-queue":        `#table-queue tbody td.actions button.link:not(.danger)`,
		"form-state":        `#table-state tbody td.actions button.link:not(.danger)`,
		"form-priority":     `#table-priority tbody td.actions button.link:not(.danger)`,
		"form-type":         `#table-type tbody td.actions button.link:not(.danger)`,
		"form-ticket-saved": `#ticket-saved [data-action="edit"]`,
		"form-sysconfig":    `#table-sysconfig tbody td.actions button.link`,
		"form-calendar":     `#table-calendar tbody td.actions button.link:not(.danger)`,
		"form-sla":          `#table-sla tbody td.actions button.link:not(.danger)`,
		"form-macro":        `#table-macro tbody td.actions button.link:not(.danger)`,
		"form-plan":         `#table-plan tbody td.actions button.link:not(.danger)`,
		"form-job":          `#table-job tbody td.actions button.link:not(.danger)`,
		"form-notification": `#table-notification tbody td.actions button.link:not(.danger)`,
		"form-template":     `#table-template tbody td.actions button.link:not(.danger)`,
		"form-mailbox":      `#table-mailbox tbody button[data-action="edit"]`,
		"form-mailfilter":   `#table-mailfilter tbody button[data-action="edit"]`,
		"form-mailoauth":    `#table-mailoauth tbody button[data-action="edit"]`,
		"form-sysaddress":   `#table-sysaddress tbody button[data-action="edit"]`,
		"form-dynfield":     `#table-dynfield tbody button[data-action="edit"]`,
		"form-widget":       `#overview-widgets button[data-action="edit"]`,
		"form-faq-category": `#table-faq-category tbody td.actions button.link:not(.danger)`,
		"form-catalog":      `#table-catalog tbody td.actions button.link`,
	}

	for form, opener := range openers {
		p.run("open a record in "+form, chromedp.Evaluate(
			fmt.Sprintf(`void document.querySelector(%s)?.click()`, jsString(opener)), nil))
	}

	// A work order's row is drawn only once its change has been read, and the
	// forms that stand on a screen of their own are gone to one after another, so
	// one script waits for each in turn, rather than a click on what is not there
	// yet.
	scripted := []string{"form-workorder", "form-change", "form-asset", "form-faq-article", "form-organisation", "form-contact", "form-ticket"}

	var opened bool

	p.awaitJSON(`(async () => {
		const change = (await api('/changes')).items[0].id;
		await openChange(change);
		document.querySelector('#table-workorder tbody button.link').click();
		await correctChange(change);
		await correctAsset((await api('/cmdb/items')).items[0].id);
		await correctFAQArticle((await api('/faq/articles')).items[0].id);
		await correctCustomer('organisation', (await api('/organisations')).items[0].id);
		await correctCustomer('contact', (await api('/contacts')).items[0].id);
		await correctTicket((await api('/tickets')).items[0].id);
		return true;
	})()`, &opened)

	const holdingAnID = `[...document.querySelectorAll('form')]
		.filter((form) => form.querySelector('input[type="hidden"][name="id"]'))`

	// The ticket arrives in its form once it has been read, so this waits.
	var correcting map[string]string

	for deadline := time.Now().Add(waitPatience); ; time.Sleep(200 * time.Millisecond) {
		p.evalJSON(`JSON.stringify(Object.fromEntries(`+holdingAnID+`
			.map((form) => [form.getAttribute('id'), form.elements.id.value])))`, &correcting)

		if !slices.Contains(slices.Collect(maps.Values(correcting)), "") || time.Now().After(deadline) {
			break
		}
	}

	for form, id := range correcting {
		if _, known := openers[form]; !known && !slices.Contains(scripted, form) {
			t.Errorf("%s holds a hidden id and this case does not know how to open a record in it - teach it", form)
		} else if id == "" {
			t.Errorf("this case starts from every form correcting a record, and %s is not", form)
		}
	}

	for _, form := range slices.Concat(slices.Collect(maps.Keys(openers)), scripted) {
		if _, there := correcting[form]; !there {
			t.Errorf("this case opens a record in %s, which holds no hidden id any more", form)
		}
	}

	if t.Failed() {
		t.FailNow()
	}

	// Through doLogout, which the way out calls: the corrections stand over the
	// bar it is on. A session the server ends - expired, or taken back - reaches
	// the same handBackTheScreen with the windows still open, which is why they
	// have to close on the way out.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if overlays := p.count(".form-overlay"); overlays != 0 {
		t.Errorf("%d correction window(s) still stand over the sign-in after signing out", overlays)
	}

	// What the next account would find: an id, a way to cancel the editing, and
	// a heading drawn from the record rather than read from its key.
	var left []string

	p.evalJSON(`JSON.stringify(`+holdingAnID+`.flatMap((form) => {
		const name = form.getAttribute('id');
		const left = [];
		const cancel = form.querySelector('[data-i18n="action.cancelEdit"]');
		const heading = document.querySelector('#' + name.replace(/^form-/, '') + '-form-title');

		if (form.elements.id.value) left.push(name + ' still holds the id ' + form.elements.id.value);
		if (cancel && !cancel.hidden) left.push(name + ' still offers to cancel the editing');
		if (!heading) left.push(name + ' has no heading of its name to be read');
		else if (!heading.dataset.i18n && heading.textContent) left.push(name + ' is still headed ' + JSON.stringify(heading.textContent.trim()));

		return left;
	}))`, &left)

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// A question still open when the session ends goes with it, answered no.
//
// A question is an overlay like the windows, and handing the screen back hid it
// and left it standing: in the document with whatever had been typed into it - a
// password chosen for somebody else, when it asked about a reset - and with its
// Escape still listened for, so the next account's first Escape anywhere answered
// the last account's question, and its caller went on under somebody else.
func TestAQuestionOpenWhenTheSessionEndsGoesWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Asked as resetPassword asks it, by the page, with the answer kept where the
	// case can read it.
	p.run("ask", chromedp.Evaluate(`window.answered = 'not yet';
		confirmDialog({
			title: 'Reset password', text: 'Give Wilma a password to sign in with once.',
			confirmLabel: 'Reset password', danger: false,
			field: { id: 'case-password', label: 'New password', minLength: 8 },
		}).then((answer) => { window.answered = answer; });
		true`, nil),
		chromedp.WaitVisible("#case-password", chromedp.ByID),
		chromedp.SendKeys("#case-password", "chosen-for-wilma", chromedp.ByID))

	// Through doLogout, as the windows' case above: the question stands over the
	// way out, and a session the server ends reaches the same handBackTheScreen.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.count(".confirm-overlay"); left != 0 {
		t.Errorf("%d question(s) still in the document after the sign-out, with what was typed into them", left)
	}

	p.waitEvaluates("the question's answer", `String(window.answered)`, "false")
}

// The access window a session ended under opens again for the next account.
//
// A sign-out reaches the ways out of the windows that create or correct a
// record and the second factor's, and in the time recording this was cloned from
// it did not reach the access window's. Handing the screen back hid it with the
// form inside it, still counted as open, and a window counted as open is not
// opened a second time: whoever pressed Access next, on any account's row, was
// shown nothing until the page was loaded again.
func TestTheAccessWindowASessionEndedUnderOpensAgain(t *testing.T) {
	t.Parallel()

	const email = "leaver@example.com"

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, email, "leavers-password-1")

	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()

	var id int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(cache.users.find((u) => u.email === %q)?.id ?? 0)`, email), &id)

	if id == 0 {
		t.Fatal("the new account is not in the list")
	}

	access := fmt.Sprintf(`#table-users tr[data-record="%d"] [data-action="access"]`, id)

	p.run("open its access", p.click(access))
	p.waitShown("#form-access")

	// Through doLogout, as the windows' case above: the window stands over the
	// way out.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if overlays := p.count(".form-overlay"); overlays != 0 {
		t.Errorf("%d window(s) still stand behind the sign-in after signing out", overlays)
	}

	p.signIn(harness.AdminEmail, adminPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("open the accounts again", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()
	p.run("open its access again", p.click(access))
	p.waitShown("#form-access")
}

// The ticket an account had open goes with it.
//
// Opening a ticket draws it into a card of its own and remembers which ticket it
// is, so that reading the list again can draw it again. The card is not a table
// and the memory is not a form, and the sign-out cleared neither: the ticket's
// heading, its facts, every article and its history stayed in the document under
// the sign-in screen, and whoever signed in next had the ticket opened for them -
// on the last person's screen rather than their own.
func TestASignOutTakesTheOpenTicketWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	var made bool

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		const ann = await api('/contacts', { method: 'POST', body: JSON.stringify({ name: 'Ann Anders', phone: '030 1234' }) });
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: queue.id, body: 'It jams on page two.', contactId: ann.id }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.openTicketTitled("Printer")
	p.waitForText("#ticket-articles", "It jams on page two.")
	p.waitForText("#ticket-contact", "030 1234")
	p.searchFor(`#form-ticket-conversation [name="text"]`, "page two")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.text("#view-ticket"); strings.Contains(left, "Printer") || strings.Contains(left, "It jams") ||
		strings.Contains(left, "Ticket created") || strings.Contains(left, "030 1234") {
		t.Errorf("the open ticket is still in the document under the sign-in screen: %q", left)
	}

	if left := p.value(`#form-ticket-conversation [name="text"]`); left != "" {
		t.Errorf("under the sign-in screen the search of the open ticket still says %q", left)
	}

	// Agents work in the shipped queue, so a ticket remembered across the
	// sign-out is opened for this one rather than refused.
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	var shown bool

	p.run("is a ticket open", chromedp.Evaluate(`!document.querySelector('#ticket-detail').hidden`, &shown))

	if shown {
		t.Errorf("the last account's open ticket was opened for the next: %q", p.text("#ticket-heading"))
	}
}

// The organisation and the contact that are open go with the account as well, with what belongs to
// them, the lists of both and what their forms offered.
func TestASignOutTakesTheOpenCustomersWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	for _, customer := range []struct{ kind, id, called string }{{"organisation", "1", "Harbour Logistics"}, {"contact", "2", "Ann Anders"}} {
		p.goToAddress(customer.kind + "s/" + customer.id + "/edit")
		p.waitForText("#"+customer.kind+"-form-title", customer.called)
		p.goToAddress(customer.kind + "s/" + customer.id)
		p.waitForText("#"+customer.kind+"-heading", customer.called)
		p.waitForText("#table-"+customer.kind+"-tickets tbody", "Crane stuck")
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left string

	p.run("what is left of them", chromedp.Evaluate(`['customers', 'organisation', 'organisation-form', 'contact', 'contact-form']
		.flatMap((view) => document.querySelector('#view-' + view).textContent.match(/Harbour|Quay|Anders|Berg|Crane|\(\d+\)/g)?.map((found) => view + ': ' + found) ?? [])
		.join(', ')`, &left))

	if left != "" {
		t.Errorf("under the sign-in screen the customers' screens still say %s", left)
	}
}

// The page of the ticket list an account had reached goes with it as well.
//
// Every list that pages put its page back to the first on the way out but this
// one, so whoever signed in next at the same desk was shown the page the last
// person had turned to - the second of twenty-six tickets, a single row, under a
// count saying there were twenty-six.
func TestASignOutTakesTheTicketListBackToItsFirstPage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 26; i++) {
			await api('/tickets', { method: 'POST', body: JSON.stringify(
				{ title: 'Ticket ' + i, queueId: desk.id, body: 'Number ' + i + '.' }) });
		}
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitEvaluates("the first page", `String(document.querySelectorAll('#table-tickets tbody tr').length)`, "25")
	p.run("turn to the second page", p.click(`.table-wrap:has(> #table-tickets) + .pager [data-page="next"]`))
	p.waitEvaluates("the second page", `String(document.querySelectorAll('#table-tickets tbody tr').length)`, "1")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()

	p.run("open the tickets again", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitEvaluates("the next account starts on the first page",
		`String(document.querySelectorAll('#table-tickets tbody tr').length)`, "25")
}

// The overview and the statistics an account was shown go with it as well:
// their counts and the names of the queues it reaches stay in the document under
// the sign-in screen otherwise, and an account that may not read tickets never
// draws them again, so the last person's would wait under a tab merely hidden.
func TestASignOutTakesTheOverviewWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: desk.id, body: 'It jams.', ownerId: me.user.id }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the overview", p.click(`.tab[data-view="overview"]`),
		chromedp.WaitVisible("#overview-tiles", chromedp.ByID))
	p.waitForText("#table-overview-queues tbody", "Service Desk")
	p.showTabOf("#report-card")
	p.run("wait for the statistics", chromedp.WaitVisible("#report-tiles", chromedp.ByID))
	p.waitForText("#table-report-rows tbody", "Service Desk")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.text("#view-overview"); strings.Contains(left, "Service Desk") || p.count(".overview-tile") > 0 {
		t.Errorf("the overview is still in the document under the sign-in screen: %q", left)
	}

	if left := p.text("#overview-panel-statistics"); strings.Contains(left, "Service Desk") || p.count(".report-tile") > 0 {
		t.Errorf("the statistics are still in the document under the sign-in screen: %q", left)
	}
}

// The greeting an account was shown goes with it as well.
//
// The greeting names whoever it greeted, and is drawn again only when somebody
// arrives on it - so whoever signed in next at the same desk could open it on the
// last person's name. The sign-out's own comment counts what is left under a tab
// that is merely hidden as handed to the next person.
func TestASignOutTakesTheGreetingWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("be greeted", p.click("#app-title"))
	p.waitForFilled("#welcome-title")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if said := p.text("#welcome-title"); said != "" {
		t.Errorf("after the sign-out the greeting still says %q", said)
	}
}

// A sign-out takes the notices in the corner with it.
//
// A notice lingers for up to twenty seconds, and the stack sits above the sign-in
// screen on purpose - so whoever signed in next at the same desk read the last
// account's "Password changed", or a failure with that account's detail folded
// under it. Found by walking the interface: the administrator's password notice
// was still on screen after signing in as somebody else.
func TestASignOutTakesItsNoticesWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("raise a notice", chromedp.Evaluate(
		`toast('Something only this account was told')`, nil))
	p.waitShown("#toast .toast-note")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.text("#toast"); left != "" {
		t.Errorf("the sign-in screen still carries the last session's notice: %q", left)
	}
}

// What the installation's cards said they found goes with the account that asked.
//
// A connection test writes its verdict under its card, and a directory preview
// its counts, and nothing took either away: the sign-out resets the fields, the
// next account's load fills them with the running connection, and the line under
// them went on saying what the last account's typed connection had answered - a
// file "not there yet", under the database the installation runs on - beside a
// preview's "would be deleted" over a table the sign-out had emptied.
func TestASignOutTakesWhatTheInstallationsCardsFoundWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")

	// Typed and the refill forced, as in TestTheDatabaseCardAsksBeforeItKeepsANewInstallation.
	p.run("name a file that is not there", chromedp.Evaluate(`(() => {
		const name = document.querySelector('#form-datasource').elements.name;

		name.value = 'elsewhere';
		name.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, nil))
	p.run("reload the card underneath it", chromedp.Evaluate(`loadAdmin()`, nil, awaitPromise))
	p.run("test it", p.click("#datasource-test"))
	p.waitForText("#datasource-test-result", "The file does not exist yet")

	// The preview answered as a directory would, because no directory is there.
	p.run("a directory to preview", chromedp.Evaluate(`(() => {
		const real = window.fetch;

		window.fetch = async (input, init) => {
			if (String(input).includes('/settings/ldap/sync/preview')) {
				return new Response(JSON.stringify({ data: {
					dryRun: true, directoryUsers: 5, localExternal: 6, created: [],
					candidates: [{ userId: 9, name: 'Somebody gone', email: 'gone@example.com', tickets: 3 }],
				} }), { status: 200, headers: { 'Content-Type': 'application/json' } });
			}

			return real(input, init);
		};

		return true;
	})()`, nil))
	p.showTabOf("#sync-preview")
	p.run("preview the synchronisation", p.click("#sync-preview"))
	p.waitForText("#sync-status", "Would be deleted: 1")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left []string

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const left = ['#datasource-test-result', '#ldap-test-result', '#openid-test-result', '#sync-status']
			.map((said) => document.querySelector(said))
			.filter((said) => said.textContent.trim())
			.map((said) => '#' + said.id + ' says ' + said.textContent.trim());

		if (!document.querySelector('#sync-result').hidden) left.push('#sync-result is up');

		return left;
	})()`, &left))

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// A table sorted after a sign-out shows the rows of the account signed in, not
// those of the account before.
//
// A heading's sort button is made once, the first time its table is drawn, and
// stays on the heading - the sign-out forgets every table's paging and leaves the
// headings alone. In the time recording this was cloned from the button kept the
// paging it was made with, rows and all, so the next account to press it sorted
// the last account's rows into its own table; on a list the server pages the same
// press did nothing at all, because it sorted the forgotten paging and the loader
// asked the new one. Here with personal tokens, which are each account's own.
func TestATableSortedAfterASignOutShowsOnlyTheNewAccountsRows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		await api('/me/tokens', { method: 'POST', body: JSON.stringify({ name: 'The administrator alone' }) });
		await loadTokens();
		return true;
	})()`, &made)

	p.run("open the administrator's tokens", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#table-tokens", chromedp.ByID))
	p.waitForText("#table-tokens tbody", "The administrator alone")

	p.becomeWorker()

	p.awaitJSON(`(async () => {
		await api('/me/tokens', { method: 'POST', body: JSON.stringify({ name: 'The agent alone' }) });
		await loadTokens();
		return true;
	})()`, &made)

	p.run("open the agent's tokens", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#table-tokens", chromedp.ByID))
	p.waitForText("#table-tokens tbody", "The agent alone")
	p.run("sort them by name", p.click(`#table-tokens thead th.sortable .sort-toggle`))
	p.atRest()

	if rows := p.text("#table-tokens tbody"); strings.Contains(rows, "The administrator alone") {
		t.Errorf("the agent's tokens, sorted, show the administrator's: %q", rows)
	}
}
