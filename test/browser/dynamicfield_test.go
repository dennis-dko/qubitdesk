//go:build browser

package browser

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A field of tickets is set up under Settings, chosen where a ticket is opened
// and corrected, and shown in the ticket's detail in the words its option
// gives; the correction shows what the ticket holds, and one that leaves the
// field alone changes nothing about it.
func TestAFieldOfTicketsIsSetUpFilledInAndShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the system's settings", p.openScreen("admin"))
	p.showTabOf("#dynfield-card")
	p.run("add a field", p.startCreating("dynfield"),
		chromedp.SetValue(`#form-dynfield [name="label"]`, "Device", chromedp.ByQuery),
		chromedp.SetValue(`#form-dynfield [name="name"]`, "Device", chromedp.ByQuery),
		p.chooseOptionByText(`#form-dynfield [name="type"]`, "One of a list"),
		chromedp.SetValue(`#form-dynfield [name="options"]`, "laptop = Laptop\ndesktop = Desktop", chromedp.ByQuery),
		chromedp.SetValue(`#form-dynfield [name="comment"]`, "For the stocktaking", chromedp.ByQuery),
		p.click("#dynfield-submit"))
	p.waitForText("#table-dynfield tbody", "One of a list")

	p.run("open the field again", chromedp.Evaluate(`[...document.querySelectorAll('#table-dynfield tbody tr')]
		.find((row) => row.textContent.includes('One of a list')).querySelector('[data-action="edit"]').click()`, nil))
	p.waitForValue(`#form-dynfield [name="id"]`)

	if comment := p.value(`#form-dynfield [name="comment"]`); comment != "For the stocktaking" {
		t.Errorf("the field opened again holds the comment %q; want the one it was given", comment)
	}

	p.run("leave it as it is", p.click("#dynfield-cancel"))

	// The save reloads every screen, the ticket form among them, and a form
	// somebody has begun to fill in is left alone by that - so the ticket is
	// written once the reload has drawn the field into it.
	p.settled()

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#form-ticket", chromedp.ByID))
	p.waitForValue(`#form-ticket [name="queueId"]`)
	p.run("open a ticket for a laptop",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Printer jams", chromedp.ByQuery),
		chromedp.SetValue(`#form-ticket [name="body"]`, "It jams.", chromedp.ByQuery),
		p.chooseOptionByText(`#form-ticket [name="dynamic.Device"]`, "Laptop"),
		p.click("#ticket-submit"))
	p.run("it opens", chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-facts", "Laptop")

	p.waitForValue(`#form-ticket [name="id"]`)

	if shown := p.value(`#form-ticket [name="dynamic.Device"]`); shown != "laptop" {
		t.Errorf("correcting the ticket shows the device %q; want the laptop it holds", shown)
	}

	p.run("correct its title alone",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Printer jams daily", chromedp.ByQuery),
		p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Printer jams daily")

	var told []string

	p.awaitJSON(`(async () => (await api('/tickets/' + openTicketShown.id + '/history')).items
		.filter((line) => line.event === 'field').map((line) => line.newValue))()`, &told)

	if len(told) != 0 {
		t.Errorf("correcting the title alone wrote the field's history %v; want nothing about it", told)
	}

	p.run("correct its device", p.chooseOptionByText(`#form-ticket [name="dynamic.Device"]`, "Desktop"),
		p.click("#ticket-submit"))
	p.waitForText("#ticket-facts", "Desktop")

	var device []string

	p.awaitJSON(`(async () => (await api('/tickets/' + openTicketShown.id)).fields.Device)()`, &device)

	if !slices.Equal(device, []string{"desktop"}) {
		t.Errorf("the ticket holds the device %v; want the desktop chosen in the form", device)
	}
}

// A job's filter asks a field of tickets in the form, by the field's words and
// in the words its options were given, and keeps the condition by the field's
// name and the option's key.
func TestAFilterAsksAFieldOfTicketsByItsWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const priorities = (await api('/ticket-priorities')).items;
		await send('/dynamic-fields', { name: 'Device', label: 'Kind of device', object: 'ticket', type: 'selection',
			options: [{ key: 'laptop', label: 'Laptop' }, { key: 'desktop', label: 'Desktop' }] });
		await send('/macros', { name: 'Raise', actions: [{ type: 'PrioritySet',
			parameters: { priorityId: String(priorities.find((p) => p.name === '1-very-high').id) } }] });
		await refreshAll();
		return true;
	})()`, &made)

	if !made {
		t.Fatal("could not set up the field and the macro")
	}

	p.run("open the automation", p.openScreen("automation"), p.startCreating("job"))
	p.run("ask for laptops", chromedp.SetValue(`#form-job [name="name"]`, "Raise the laptops", chromedp.ByQuery),
		chromedp.Evaluate(`(() => {
			const box = document.querySelector('#job-filter');
			box.querySelector('[data-filter-add-group]').click();
			const row = box.querySelector('.filter-condition:last-child');
			const field = row.querySelector('[data-filter-field]');
			field.value = [...field.options].find((option) => option.textContent === 'Kind of device').value;
			field.dispatchEvent(new Event('change', { bubbles: true }));
			const values = row.querySelector('[data-filter-value]');
			[...values.options].find((option) => option.textContent === 'Laptop').selected = true;
			values.dispatchEvent(new Event('change', { bubbles: true }));
		})()`, nil),
		p.chooseOptionByText("#job-macro-kind", "Raise"), p.click("#job-add-macro"),
		p.click("#job-submit"))
	p.waitForText("#table-job tbody", "Raise the laptops")

	var asked []string

	p.awaitJSON(`(async () => {
		const job = (await api('/jobs')).items.find((one) => one.name === 'Raise the laptops');
		const condition = job.filter.groups[0].conditions[0];
		return [condition.field, condition.operator, ...condition.values];
	})()`, &asked)

	if !slices.Equal(asked, []string{"dynamic.Device", "in", "laptop"}) {
		t.Errorf("the job asks %v; want the device to be one of the laptop", asked)
	}
}

// A macro's step sets a field of tickets chosen by its words, to a value
// entered as the field takes it - here one of a list, chosen by its option's
// words - and the server keeps the field's name and the option's key.
func TestAMacroStepSetsAFieldChosenByItsWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		await api('/dynamic-fields', { method: 'POST', body: JSON.stringify({ name: 'Device', label: 'Kind of device',
			object: 'ticket', type: 'selection', options: [{ key: 'laptop', label: 'Laptop' }, { key: 'desktop', label: 'Desktop' }] }) });
		await refreshAll();
		return true;
	})()`, &made)

	if !made {
		t.Fatal("could not set the field up")
	}

	p.run("open the automation", p.openScreen("automation"), p.startCreating("macro"))
	p.run("set the device", chromedp.SetValue(`#form-macro [name="name"]`, "Laptops", chromedp.ByQuery),
		p.chooseOptionByText("#macro-step-kind", "Set a field"), p.click("#macro-add-step"),
		p.chooseOptionByText(`#macro-steps > li:nth-child(1) [data-parameter="field"]`, "Kind of device"),
		p.chooseOptionByText(`#macro-steps > li:nth-child(1) .step-field-value select`, "Laptop"),
		p.click("#macro-submit"))
	p.waitForText("#table-macro tbody", "Laptops")

	var set map[string]string

	p.awaitJSON(`(async () => (await api('/macros')).items.find((one) => one.name === 'Laptops').actions[0].parameters)()`, &set)

	if set["field"] != "Device" || set["value"] != "laptop" {
		t.Errorf("the step sets %v; want the device set to the laptop", set)
	}
}

// A customer opening their ticket in the portal reads the fields meant for
// them by their labels and in their words - and not a field kept from them.
func TestTheCustomerReadsTheFieldsMeantForThemInThePortal(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		await send('/dynamic-fields', { name: 'Device', label: 'Your device', object: 'ticket', type: 'selection',
			customer: true, options: [{ key: 'laptop', label: 'Laptop' }] });
		await send('/dynamic-fields', { name: 'Cost', label: 'Cost centre', object: 'ticket', type: 'text' });
		return true;
	})()`, &made)

	if !made {
		t.Fatal("could not set the fields up")
	}

	p.becomeCustomerWithATicket(map[string][]string{"Device": {"laptop"}, "Cost": {"CC-7"}})

	p.run("open his tickets", p.click(`.tab[data-view="portal"]`))
	p.waitForText("#table-portal tbody", "Laptop fan")
	p.run("open the ticket", p.click(`#table-portal tbody button.link`))
	p.waitForText("#portal-ticket-fields", "Laptop")

	if shown := p.text("#portal-ticket-fields"); !strings.Contains(shown, "Your device") || strings.Contains(shown, "Cost") {
		t.Errorf("the portal shows the fields %q; want the device alone, by its label", shown)
	}
}

// becomeCustomerWithATicket makes a contact with the portal and a ticket for
// them holding the fields given, as the administrator signed in, and then
// signs in as the contact.
func (p *page) becomeCustomerWithATicket(fields map[string][]string) {
	p.t.Helper()

	given, err := json.Marshal(fields)
	if err != nil {
		p.t.Fatal(err)
	}

	p.awaitJSON(`(async () => {
		const send = (path, body, method = 'POST') => api(path, { method, body: JSON.stringify(body) });
		const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
		await send('/contacts/' + carl.id + '/portal-access', { password: 'initial-password-1' }, 'PUT');
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Laptop fan', queueId: desk.id, body: 'It whines.', contactId: carl.id,
			customerVisible: true, fields: `+string(given)+` });
		return true;
	})()`, nil)

	p.enterThePortalAs("carl@example.com")
}

// A contact's own field is filled in where the contact is made, shown again
// where it is corrected, and kept by a correction that leaves it alone.
func TestAContactsFieldIsFilledInAndKept(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		await api('/dynamic-fields', { method: 'POST', body: JSON.stringify({ name: 'CustomerNo',
			label: 'Customer number', object: 'contact', type: 'text' }) });
		await refreshAll();
		return true;
	})()`, &made)

	if !made {
		t.Fatal("could not set the field up")
	}

	p.run("open the customers", p.click(`.tab[data-view="customers"]`),
		chromedp.WaitVisible("#table-contact", chromedp.ByID))
	p.run("make a contact", p.startCreating("contact"),
		chromedp.SetValue(`#form-contact [name="firstName"]`, "Ann", chromedp.ByQuery),
		chromedp.SetValue(`#form-contact [name="lastName"]`, "Anders", chromedp.ByQuery),
		chromedp.SetValue(`#form-contact [name="dynamic.CustomerNo"]`, "C-1001", chromedp.ByQuery),
		p.click("#contact-submit"))
	p.waitForText("#table-contact tbody", "Ann Anders")
	p.settled()

	p.run("correct her", p.click(`#table-contact tbody button[data-action="edit"]`))
	p.waitForValue(`#form-contact [name="dynamic.CustomerNo"]`)

	if shown := p.value(`#form-contact [name="dynamic.CustomerNo"]`); shown != "C-1001" {
		t.Errorf("correcting the contact shows the customer number %q; want C-1001", shown)
	}

	p.run("rename her alone", chromedp.SetValue(`#form-contact [name="lastName"]`, "Anders-Berg", chromedp.ByQuery),
		p.click("#contact-submit"))
	p.waitForText("#table-contact tbody", "Ann Anders-Berg")

	var kept []string

	p.awaitJSON(`(async () => {
		const ann = (await api('/contacts?q=Ann')).items[0];
		return (await api('/contacts/' + ann.id)).fields.CustomerNo;
	})()`, &kept)

	if !slices.Equal(kept, []string{"C-1001"}) {
		t.Errorf("after the correction the contact holds %v; want the customer number kept", kept)
	}
}

// The fields that ship are listed in the reader's language, and the two a
// ticket calendar reads are internal: the list says so and offers no way to
// delete them, while a shipped field that is not internal can go.
func TestTheShippedFieldsAreListedInTheReadersLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	p.run("open the system's settings", p.openScreen("admin"))
	p.showTabOf("#dynfield-card")
	p.waitForText("#table-dynfield tbody", "Plan Beginn")

	var rows []struct {
		Name     string `json:"name"`
		Label    string `json:"label"`
		Internal string `json:"internal"`
		Deletes  bool   `json:"deletes"`
	}

	// The columns are found by their headings: a table whose rows can be deleted
	// carries a column for ticking them in front.
	p.awaitJSON(`(() => {
		const heads = [...document.querySelectorAll('#table-dynfield thead th')];
		const at = (key) => heads.findIndex((th) => th.dataset.i18n === key);
		const [label, name, internal] = [at('field.label'), at('field.name'), at('dynfield.internal')];

		return [...document.querySelectorAll('#table-dynfield tbody tr')].map((row) => ({
			name: row.cells[name].textContent.trim(),
			label: row.cells[label].textContent.trim(),
			internal: row.cells[internal].textContent.trim(),
			deletes: row.querySelector('[data-action="delete"]') !== null,
		}));
	})()`, &rows)

	want := map[string]struct {
		label, internal string
		deletes         bool
	}{
		"PlanBegin": {"Plan Beginn", "ja", false},
		"PlanEnd":   {"Plan Ende", "ja", false},
		"WorkOrder": {"Arbeitsanweisung", "nein", true},
		"Source":    {"Quelle", "nein", true},
		"Type":      {"Typ", "nein", true},
	}

	for _, row := range rows {
		expected, listed := want[row.Name]
		if !listed {
			continue
		}

		if row.Label != expected.label || row.Internal != expected.internal || row.Deletes != expected.deletes {
			t.Errorf("the field %s is listed as %+v; want %+v", row.Name, row, expected)
		}

		delete(want, row.Name)
	}

	for name := range want {
		t.Errorf("the shipped field %s is not listed", name)
	}
}

// The ticket form names the shipped fields in the reader's language too, once
// the language is chosen after the form was drawn: the form draws its fields
// again only when they change, and a language chosen is a change of what they
// are called.
func TestTheTicketFormNamesTheShippedFieldsInTheReadersLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.waitForText("#ticket-fields", "Work Order")
	p.chooseLanguage("de")
	p.run("open the tickets again", chromedp.Evaluate(`switchView('tickets')`, nil))

	p.waitForText("#ticket-fields", "Arbeitsanweisung")

	if said := p.text("#ticket-fields"); !strings.Contains(said, "Plan Beginn") || strings.Contains(said, "Work Order") {
		t.Errorf("in German the ticket form names its fields %q; want Arbeitsanweisung and Plan Beginn", said)
	}
}
