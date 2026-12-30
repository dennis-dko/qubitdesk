//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// theHarboursCustomers makes two organisations and three people: Harbour Logistics and Ann, who
// works for both, say everything of themselves that one can, and Quay Works, Bob and Kim what
// they have to. Ann has a ticket in every kind of state, Bob a new one, and the harbour's laptop
// is Ann's.
const theHarboursCustomers = makeAPlace + `
	const harbour = await send('/organisations', { number: 'K-100', name: 'Harbour Logistics', url: 'https://harbour.example',
		street: 'Quay 1', postalCode: '05017', city: 'Harbourtown', country: 'Germany', domains: ['harbour.example', '*.harbour.example'],
		note: 'Opens at six.\nRing twice.', fields: { Type: ['customer', 'service-provider'] } });
	const quay = await send('/organisations', { name: 'Quay Works' });
	const ann = await send('/contacts', { title: 'Dr.', firstName: 'Ann', lastName: 'Anders', organisationId: harbour.id, organisationIds: [harbour.id, quay.id],
		email: 'ann@harbour.example', otherEmails: ['ann@quay.example'], phone: '+49 30 23125 001', mobile: '+49 171 3920001', fax: '+49 30 23125 099',
		street: 'Quay 2', postalCode: '05018', city: 'Harbourtown', country: 'Germany', note: 'Knows the cranes.', fields: { Source: ['a fair'] } });
	const bob = await send('/contacts', { firstName: 'Bob', lastName: 'Berg', organisationId: harbour.id });
	await send('/contacts', { lastName: 'Kim', organisationId: quay.id });

	const states = (await api('/ticket-states')).items;
	const queueId = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk').id;
	const ticketFor = (contact, title, state, says = {}) => send('/tickets', { title, body: 'It broke.', contactId: contact.id, queueId,
		stateId: states.find(({ name }) => name === state).id, ...says });
	await ticketFor(ann, 'Crane stuck', 'new');
	await ticketFor(ann, 'Gate jammed', 'open');
	await ticketFor(ann, 'Radio silent', 'pending-reminder', { pendingUntil: '2099-01-01T08:00:00Z' });
	await ticketFor(ann, 'Lamp out', 'closed');
	await ticketFor(bob, 'Forklift flat', 'new');
	await makeAnItem('computer', 'Harbour laptop', (data) => {
		data.SectionOwner[0].sub.OwnerOrganisation = [{ value: String(harbour.id) }];
		data.SectionOwner[0].sub.OwnerContact = [{ value: String(ann.id) }];
	});
`

// factsUnder reads what a record says of itself in the card named, as factsShown reads a ticket's,
// and has the card hold nothing beside its groups.
func (p *page) factsUnder(card string) [][]string {
	p.t.Helper()

	var facts [][]string

	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", card), &facts)

	var beside string

	if p.run("what stands beside the groups", chromedp.Evaluate(`[...document.querySelector('`+card+`').childNodes]
		.filter((node) => !node.matches?.('.record-group')).map((node) => node.textContent).join()`, &beside)); beside != "" {
		p.t.Errorf("%s says %q beside its groups", card, beside)
	}

	return facts
}

// inTheCustomersForm is what the form of an organisation or a contact is headed with and holds:
// each field that holds anything by its name, in the order they stand in.
func inTheCustomersForm(kind string) string {
	return strings.ReplaceAll(`[document.querySelector('#KIND-form-title').textContent, ...[...document.querySelector('#form-KIND').elements]
		.filter((field) => field.name && !['hidden', 'search'].includes(field.type)).map((field) => {
			const said = field.selectedOptions ? [...field.selectedOptions].map((option) => option.textContent).join('+')
				: field.type === 'checkbox' ? (field.checked ? 'on' : '') : field.value;

			return said && said !== '–' ? field.name + '=' + said.replaceAll('\n', '/') : '';
		}).filter(Boolean)].join(' | ')`, "KIND", kind)
}

// writeInTheCustomersForm writes one of the fields of an organisation's or a contact's form as
// typing would.
func (p *page) writeInTheCustomersForm(kind, field, words string) {
	p.t.Helper()

	p.searchFor(`#form-`+kind+` [name="`+field+`"]`, words)
}

// columnsOf reads the lines of a list as they are shown, each by the names of some of its columns.
func columnsOf(table, columns string) string {
	return `[...document.querySelectorAll('` + table + ` tbody tr')].map((row) => '` + columns + `'.split(' ')
		.map((column) => shownText(row.querySelector('[data-column="' + column + '"]') ?? row).trim()).join(' | ')).join(', ')`
}

// countBeside reads how many records the heading of a card says there are, in brackets, or nothing.
func countBeside(card string) string {
	return `document.querySelector('` + card + ` .beside-count').textContent`
}

// An organisation is read on a screen of its own, which a press on its line in the list leads to:
// what it is and where, and below that whoever belongs to it with how many of their tickets stand
// where, its assets, and what is still to do for it. Its address and the browser's tab name it, so
// that a reload comes back to it, and its way back leads to its line in the list.
func TestAnOrganisationIsReadOnAScreenOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.run("open the customers", p.openScreen("customers"))
	p.waitForText("#table-organisation tbody", "Harbour Logistics")
	p.run("press its city", p.click(`#table-organisation tbody tr:first-child td[data-column="city"]`))

	reads := func(when string) {
		t.Helper()

		p.waitEvaluates("the organisation "+when, whereTheReaderIs,
			"organisation #organisations/1 | organisation-heading | Harbour Logistics – QubitDesk")
		p.waitEvaluates("its contacts "+when, columnsOf("#table-organisation-contacts", "firstName lastName email access new open reminder"),
			"Ann | Anders | ann@harbour.example | – | 1 | 1 | 1, Bob | Berg | – | – | 1 | 0 | 0")
		p.waitEvaluates("its assets "+when, columnsOf("#table-organisation-assets", "number name class"), "00000001 | Harbour laptop | Computer")
		p.waitEvaluates("its tickets "+when, columnsOf("#table-organisation-tickets", "priority title state queue owner"),
			"3 normal | Forklift flat | new | Service Desk | –, 3 normal | Radio silent | pending reminder | Service Desk | –, "+
				"3 normal | Gate jammed | open | Service Desk | –, 3 normal | Crane stuck | new | Service Desk | –")
	}

	reads("pressed in the list")

	var made string

	p.evalJSON("JSON.stringify(fmtMoment(customersShown.organisation.createdAt))", &made)

	if facts, want := p.factsUnder("#organisation-facts"), [][]string{
		{"Summary", "Customer no.: K-100", "Name: Harbour Logistics", "Type: customer, service provider", "Validity: valid", "Website: harbour.example"},
		{"Address", "Street: Quay 1", "Postal code: 05017", "City: Harbourtown", "Country: Germany"},
		{"Further information", "Mail domains: *.harbour.example, harbour.example", "Comment: Opens at six.\nRing twice."},
		{"Created and changed", "Created: " + made},
	}; !slices.EqualFunc(facts, want, slices.Equal[[]string]) {
		t.Errorf("the organisation says of itself\n%q\nwant\n%q", facts, want)
	}

	p.reload()
	reads("after a reload")
	p.run("back to the list", p.click("#organisation-close"))
	p.waitEvaluates("where that leads", whereTheReaderIs, "customers #customers | #organisations/1 | Organisations – QubitDesk")

	p.run("an asset of its own deleted, ticked on its screen", p.click(`#table-organisation tbody tr:first-child [data-column="city"]`),
		p.click(`#table-organisation-assets .row-pick`), p.click(`#organisation-assets .bulk-bar.shown [data-for-ticked="delete"]`),
		p.click(`.confirm-actions button.danger`))
	p.waitForText("#toast", "Assets deleted: 1")
	p.waitEvaluates("its assets by then", `document.querySelector('#table-organisation-assets tbody').textContent + `+countBeside("#organisation-assets"),
		"Nothing found.")
	p.run("back to the list", p.click("#organisation-close"))

	p.pressRowOf("#table-organisation", "Quay Works")
	p.waitForText("#organisation-heading", "Quay Works")
	p.waitEvaluates("how many contacts it says it has", countBeside("#organisation-contacts"), "(2)")
	p.waitEvaluates("an asset it has not", `document.querySelector('#table-organisation-assets tbody').textContent + `+countBeside("#organisation-assets"),
		"Nothing found.")

	if facts := p.factsUnder("#organisation-facts"); len(facts) != 2 || !slices.Equal(facts[0], []string{"Summary", "Name: Quay Works", "Validity: valid"}) {
		t.Errorf("an organisation with nothing but a name says of itself %q", facts)
	}

	p.makeThroughTheAPI(`await api('/organisations/2', { method: 'PUT', body: JSON.stringify({ name: 'Quay & Sons' }) });`)
	p.waitForText("#organisation-heading", "Quay & Sons")
	p.waitEvaluates("one that is called something else by now", whereTheReaderIs, "organisation #organisations/2 | organisation-heading | Quay & Sons – QubitDesk")
}

// A contact is read on a screen of their own as well: who they are, how they are reached and where
// they sign in, and below that the organisations they belong to, their assets and what is still to
// do for them.
func TestAContactIsReadOnAScreenOfTheirOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.run("open the customers", p.openScreen("customers"))
	p.pressRowOf("#table-contact", "Anders")
	p.waitEvaluates("the contact pressed in the list", whereTheReaderIs, "contact #contacts/2 | contact-heading | Ann Anders – QubitDesk")
	p.waitEvaluates("the organisations they belong to", columnsOf("#table-contact-organisations", "number name country city street new open reminder"),
		"K-100 | Harbour Logistics | Germany | Harbourtown | Quay 1 | 2 | 1 | 1, – | Quay Works | – | – | – | 0 | 0 | 0")
	p.waitEvaluates("their assets", columnsOf("#table-contact-assets", "number name class"), "00000001 | Harbour laptop | Computer")
	p.waitEvaluates("their tickets", columnsOf("#table-contact-tickets", "title state organisation"),
		"Radio silent | pending reminder | Harbour Logistics, Gate jammed | open | Harbour Logistics, Crane stuck | new | Harbour Logistics")

	var made string

	p.evalJSON("JSON.stringify(fmtMoment(customersShown.contact.createdAt))", &made)

	if facts, want := p.factsUnder("#contact-facts"), [][]string{
		{"Summary", "Title: Dr.", "First name: Ann", "Last name: Anders", "Primary organisation: Harbour Logistics", "Validity: valid"},
		{"Communication", "Phone: +49 30 23125 001", "Mobile: +49 171 3920001", "Fax: +49 30 23125 099",
			"Email: ann@harbour.example", "Other email addresses: ann@quay.example"},
		{"Address", "Street: Quay 2", "Postal code: 05018", "City: Harbourtown", "Country: Germany"},
		{"Further information", "Comment: Knows the cranes."},
		{"Created and changed", "Created: " + made, "Source: a fair"},
	}; !slices.EqualFunc(facts, want, slices.Equal[[]string]) {
		t.Errorf("the contact says of themselves\n%q\nwant\n%q", facts, want)
	}

	p.run("to their organisation", p.click(`#contact-facts a[href="#organisations/1"]`))
	p.waitEvaluates("where the name of their organisation leads", screenAndAddress, "organisation #organisations/1")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "contact #contacts/2")

	p.goToAddress("contacts/4")
	p.waitForText("#contact-heading", "Kim")

	if facts := p.factsUnder("#contact-facts"); len(facts) != 2 ||
		!slices.Equal(facts[0], []string{"Summary", "Last name: Kim", "Primary organisation: Quay Works", "Validity: valid"}) {
		t.Errorf("a contact with little to say says of themselves %q", facts)
	}

	p.run("back to the lists, which is not where they were opened from", p.click("#contact-close"))
	p.waitEvaluates("where that leads", whereTheReaderIs, "customers #customers | #contacts/4 | Organisations – QubitDesk")
}

// How many of a customer's tickets stand where leads to the ticket list showing just those, named
// after whom they are for.
func TestTheTicketsCountedForACustomerAreListedAtAPress(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("organisations/1")
	p.waitForText("#table-organisation-contacts tbody", "Anders")
	p.run("Ann's tickets that wait", p.click(`#table-organisation-contacts tbody tr:first-child td[data-column="reminder"] a`))
	p.waitEvaluates("what is listed for Ann", listedTitles, "Radio silent")
	p.waitForText("#ticket-list-said", "Ann Anders · 1 ticket")

	p.goToAddress("contacts/2")
	p.waitForText("#table-contact-organisations tbody", "Harbour Logistics")
	p.run("the harbour's new tickets", p.click(`#table-contact-organisations tbody tr:first-child td[data-column="new"] a`))
	p.waitEvaluates("what is listed for the harbour", listedTitles, "Forklift flat|Crane stuck")
	p.waitForText("#ticket-list-said", "Harbour Logistics · 2 tickets")
}

// What names an organisation or a contact leads to their screen: what a ticket says of itself, the
// card beside it with the round in it, and what an asset holds. Back from there is where it was
// opened from. Whoever may not read the customers is told whom a ticket is for in words alone.
func TestATicketAndAnAssetLeadToTheCustomersTheyName(t *testing.T) {
	t.Parallel()

	// Every link to a customer on the screen on show, by what it says and where it leads.
	const leads = `[...document.querySelectorAll('.view:not([hidden]) :is(a[href^="#organisations/"], a[href^="#contacts/"])')]
		.filter((link) => link.checkVisibility()).map((link) => link.textContent + ' ' + link.hash).join(', ')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers + `await send('/roles', { name: 'Tickets alone', permissions: ['tickets:read'], allTeams: 'read' });`)

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-contact", "Open tickets of the organisation")
	p.waitEvaluates("whom the links of a ticket lead to", leads, "Harbour Logistics #organisations/1, Ann Anders #contacts/2, "+
		"AA #contacts/2, Ann Anders #contacts/2, Harbour Logistics #organisations/1")
	p.waitEvaluates("where Tab stops among those beside it", `[...document.querySelectorAll('#ticket-contact .contact-who a')]
		.filter((link) => link.tabIndex >= 0).map((link) => link.textContent).join()`, "Ann Anders,Harbour Logistics")

	for _, stands := range []string{"#ticket-facts", "#ticket-contact .contact-who"} {
		p.run("whom it is for", p.click(stands+` a[href="#contacts/2"]:not([aria-hidden])`))
		p.waitEvaluates("where the contact in "+stands+" leads", whereTheReaderIs, "contact #contacts/2 | contact-heading | Ann Anders – QubitDesk")
		p.run("back", chromedp.Evaluate("history.back()", nil))
		p.waitEvaluates("where Back leads", screenAndAddress+` + ' ' + (document.activeElement.closest('`+stands+`') ? document.activeElement.hash : '')`,
			"ticket #tickets/1 #contacts/2")
	}

	// How far to the right of the word above it each of those among the facts begins.
	const inLine = `[...document.querySelectorAll('.view:not([hidden]) .record-facts dd > a.link')].map((link) => {
		const words = document.createRange();
		words.selectNodeContents(link);

		return Math.round(words.getBoundingClientRect().left - link.closest('div').querySelector('dt').getBoundingClientRect().left);
	}).join()`

	p.waitEvaluates("whether they stand in line with the other facts", inLine, "0,0")
	p.goToAddress("assets/1")
	p.waitEvaluates("whom the links of an asset lead to", leads, "Harbour Logistics #organisations/1, Ann Anders #contacts/2")
	p.waitEvaluates("whether they stand in line with the other facts", inLine, "0,0")

	p.becomeColleague("Tickets alone", "Agent User")
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-facts", "Ann Anders")
	p.waitEvaluates("whom the links of a ticket lead to, for whoever may not read the customers", leads, "")
}

// Every address of an organisation and of a contact can be typed, followed from elsewhere or come
// back to by a reload, and one that names nothing there is leads to the lists of them.
func TestTheAddressesOfTheCustomersLeadToWhatTheyName(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	p.followEach([]addressed{
		{"organisations/1", "organisation #organisations/1", "Harbour Logistics"},
		{"organisations/1/edit", "organisation-form #organisations/1/edit", "Organisation (Harbour Logistics)"},
		{"organisations/1/copy", "organisation-form #organisations/1/copy", "Add an organisation"},
		{"organisations/new", "organisation-form #organisations/new", "Add an organisation"},
		{"organisations", "customers #customers", ""},
		{"organisations/404", "customers #customers", ""},
		{"organisations/404/copy", "customers #customers", ""},
		{"organisations/1/nonsense", "customers #customers", ""},
		{"contacts/2", "contact #contacts/2", "Ann Anders"},
		{"contacts/2/edit", "contact-form #contacts/2/edit", "Contact (Ann Anders)"},
		{"contacts/2/copy", "contact-form #contacts/2/copy", "Add a contact"},
		{"contacts/new", "contact-form #contacts/new", "Add a contact"},
		{"contacts/new?organisation=1", "contact-form #contacts/new?organisation=1", "Add a contact"},
		{"contacts/new?organisation=nonsense", "contact-form #contacts/new", "Add a contact"},
		{"contacts/404/edit", "customers #customers", ""},
	})

	p.goToAddress("contacts/nonsense")
	p.waitForText("#toast", "There is nothing at this address.")
}

// An organisation and a contact are written in forms of their own, which the bar's plus and the
// organisation's own screen lead to: whoever is added from there belongs to it. The same forms
// correct them, holding what they say, and send what was changed and no more. Either gives its
// place to the record, so that Back leads past it.
func TestACustomerIsWrittenAndCorrectedInAFormOfTheirOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("begin an organisation", p.openScreen("customers"), p.click("#create-here"), chromedp.WaitVisible("#form-organisation", chromedp.ByID))
	p.waitEvaluates("the form", inTheCustomersForm("organisation")+` + ' | ' + document.activeElement.name + ' | ' + document.title`,
		"Add an organisation | validity=valid | name | New organisation – QubitDesk")

	for field, words := range map[string]string{"name": "Harbour Logistics", "number": "K-100", "url": "https://harbour.example",
		"domains": "Harbour.example\n*.harbour.example, harbour-shop.example", "city": "Harbourtown", "note": "Opens at six."} {
		p.writeInTheCustomersForm("organisation", field, words)
	}

	p.run("send it", p.click("#organisation-submit"))
	p.waitForText("#toast", "Organisation created")
	p.waitEvaluates("where that leads", screenAndAddress, "organisation #organisations/1")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "customers #customers")

	p.goToAddress("organisations/1")
	p.waitForText("#organisation-facts", "*.harbour.example, harbour-shop.example, harbour.example")
	p.run("another contact of it", p.click("#organisation-new-contact"), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.waitEvaluates("the form for one", inTheCustomersForm("contact")+` + ' | ' + location.hash`,
		"Add a contact | organisationIds=Harbour Logistics (K-100) | organisationId=Harbour Logistics (K-100) | validity=valid | #contacts/new?organisation=1")

	for field, words := range map[string]string{"firstName": "Ann", "lastName": "Anders", "email": "ann@harbour.example",
		"otherEmails": "Ann.Anders@Quay.example\nann@harbour.example", "phone": "+49 30 23125 001"} {
		p.writeInTheCustomersForm("contact", field, words)
	}

	p.run("add them", p.click("#contact-submit"))
	p.waitForText("#toast", "Contact created")
	p.waitEvaluates("where that leads", screenAndAddress, "contact #contacts/2")
	p.waitForText("#table-contact-organisations tbody", "Harbour Logistics")

	p.run("note what is sent", chromedp.Evaluate(`(() => {
		const real = api;
		window.sent = [];
		window.api = (path, options) => {
			if (options?.method === 'PUT') sent.push(path + ' ' + Object.keys(JSON.parse(options.body)).sort().join(' '));

			return real(path, options);
		};
	})()`, nil))
	p.run("correct them", p.click("#contact-edit"), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.waitEvaluates("the form holding them", inTheCustomersForm("contact")+` + ' | ' + document.title`,
		"Contact (Ann Anders) | firstName=Ann | lastName=Anders | organisationIds=Harbour Logistics (K-100) | organisationId=Harbour Logistics (K-100) | "+
			"email=ann@harbour.example | otherEmails=ann.anders@quay.example | validity=valid | phone=+49 30 23125 001 | Ann Anders – QubitDesk")
	p.writeInTheCustomersForm("contact", "mobile", "+49 171 3920001")
	p.run("send that", p.click("#contact-submit"))
	p.waitForText("#contact-facts", "+49 171 3920001")

	p.run("correct them again", p.click("#contact-edit"), chromedp.WaitVisible("#form-contact", chromedp.ByID),
		chromedp.Evaluate(`(() => {
			const { organisationIds } = document.querySelector('#form-contact').elements;
			for (const option of organisationIds.options) option.selected = false;
			organisationIds.dispatchEvent(new Event('change', { bubbles: true }));
		})()`, nil))
	p.waitEvaluates("whom they belong to with none chosen", `document.querySelector('#form-contact').elements.organisationId.selectedOptions[0].textContent`, "–")
	p.run("send that", p.click("#contact-submit"))
	p.waitEvaluates("what was sent of either", "sent.join(', ')", "/contacts/2 mobile version, /contacts/2 clearOrganisation version")
	p.waitEvaluates("who belongs to nobody any more", screenAndAddress+` + ' ' + document.querySelector('#table-contact-organisations tbody').textContent`,
		"contact #contacts/2 Nothing found.")

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from the corrected contact", screenAndAddress, "organisation #organisations/1")
}

// One like another starts with everything that one says but what is that one's alone - a number and
// domains, an address to write to - and of what it chose with what may still be chosen.
func TestOneLikeAnotherCustomerStartsWithWhatThatOneSays(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers + `
		await api('/organisations/' + quay.id, { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });
		const type = (await api('/dynamic-fields')).items.find(({ object, name }) => object === 'organisation' && name === 'Type');
		await api('/dynamic-fields/' + type.id, { method: 'PUT', body: JSON.stringify({ options: type.options.filter(({ key }) => key !== 'service-provider') }) });`)
	p.goToAddress("organisations/1")
	p.waitForText("#organisation-heading", "Harbour Logistics")
	p.run("one like it", p.click("#organisation-copy"), chromedp.WaitVisible("#form-organisation", chromedp.ByID))
	p.waitEvaluates("the form for one like it", inTheCustomersForm("organisation")+` + ' | ' + location.hash`,
		"Add an organisation | name=Copy of Harbour Logistics | dynamic.Type=customer | url=https://harbour.example | street=Quay 1 | "+
			"postalCode=05017 | city=Harbourtown | country=Germany | note=Opens at six./Ring twice. | validity=valid | #organisations/1/copy")
	p.writeInTheCustomersForm("organisation", "name", "Harbour Depot")
	p.run("add it", p.click("#organisation-submit"))
	p.waitEvaluates("where that leads", screenAndAddress+` + ' ' + document.querySelector('#organisation-heading').textContent`,
		"organisation #organisations/3 Harbour Depot")

	p.goToAddress("contacts/2")
	p.waitForText("#contact-heading", "Ann Anders")
	p.run("one like Ann", p.click("#contact-copy"), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.waitEvaluates("the form for one like her", inTheCustomersForm("contact"),
		"Add a contact | title=Dr. | firstName=Ann | lastName=Anders | organisationIds=Harbour Logistics (K-100) | organisationId=Harbour Logistics (K-100) | "+
			"note=Knows the cranes. | validity=valid | dynamic.Source=a fair | street=Quay 2 | postalCode=05018 | city=Harbourtown | country=Germany | "+
			"phone=+49 30 23125 001 | mobile=+49 171 3920001 | fax=+49 30 23125 099")
}

// The customer opened last is the one shown: an open answered later than the one after it draws
// itself over nothing, and one answered once the reader has gone to another screen does not take
// them back. Nor do the lists of one stand under the other.
func TestTheCustomerOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	const (
		shown = `[` + screenAndAddress + `, document.querySelector('#organisation-heading').textContent,
			[...document.querySelectorAll('#table-organisation-contacts tbody td[data-column="lastName"]')].map((cell) => cell.textContent).join()].join(' | ')`
		quay = "organisation #organisations/2 | Quay Works | Anders,Kim"
	)

	p.run("open the customers", p.openScreen("customers"))
	p.holdTheAnswerTo("GET /organisations/1")
	p.pressRowOf("#table-organisation", "Harbour Logistics")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-organisation", "Quay Works")
	p.waitEvaluates("the one pressed after it", shown, quay)
	p.answerTheHeldRequest()
	p.waitEvaluates("the one pressed first, and answered last", shown, quay)

	p.goToAddress("customers")
	p.holdTheAnswerTo("GET /contacts?organisation=1")
	p.pressRowOf("#table-organisation", "Harbour Logistics")
	p.awaitTheHeldRequest()
	p.goToAddress("organisations/2")
	p.waitEvaluates("the one opened while the other's contacts were on their way", shown, quay)
	p.answerTheHeldRequest()
	p.waitEvaluates("the same once those came", shown, quay)

	p.goToAddress("customers")
	p.holdTheAnswerTo("GET /organisations/1")
	p.pressRowOf("#table-organisation", "Harbour Logistics")
	p.awaitTheHeldRequest()
	p.run("on to the changes", p.openScreen("changes"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress, "changes #changes")

	p.goToAddress("customers")
	p.goToAddress("organisations/new")
	p.waitForText("#organisation-form-title", "Add an organisation")
	p.writeInTheCustomersForm("organisation", "name", "Pier Eight")
	p.holdTheRequest("POST /organisations")
	p.run("add it", p.click("#organisation-submit"))
	p.awaitTheHeldRequest()
	p.goToAddress("customers")
	p.waitEvaluates("the lists before it is made", screenAndAddress+` + ' | ' + `+columnsOf("#table-organisation", "name"),
		"customers #customers | Harbour Logistics, Quay Works")
	p.atRest()
	p.answerTheHeldRequest()
	p.waitEvaluates("where somebody who did not wait for it stays, and what is listed there", screenAndAddress+` + ' | ' + `+columnsOf("#table-organisation", "name"),
		"customers #customers | Harbour Logistics, Pier Eight, Quay Works")
}

// What was begun in either form outlasts a reload and a look at something else, each for the one
// it was begun for, and Cancel gives it up and leads back.
func TestWhatWasBegunOfACustomerOutlastsAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	const (
		name     = `document.querySelector('#form-organisation').elements.name.value`
		lastName = `[document.querySelector('#form-contact').elements.lastName.value, ...[...document.querySelector('#form-contact').elements.organisationIds.selectedOptions]
			.map((option) => option.textContent)].join(' | ')`
	)

	holds := func(address, heading, held, want string) {
		t.Helper()

		p.goToAddress(address)
		view, _, _ := strings.Cut(address, "s/")
		p.waitForText("#"+view+"-form-title", heading)
		p.waitEvaluates("what the form on "+address+" holds", held, want)
	}

	holds("organisations/new", "Add an organisation", name, "")
	p.writeInTheCustomersForm("organisation", "name", "A third")
	holds("organisations/1/edit", "Harbour Logistics", name, "Harbour Logistics")
	p.writeInTheCustomersForm("organisation", "name", "Harbour & Sons")
	holds("contacts/new?organisation=2", "Add a contact", lastName, " | Quay Works")
	p.writeInTheCustomersForm("contact", "lastName", "Clark")
	holds("contacts/2/edit", "Ann Anders", lastName, "Anders | Harbour Logistics (K-100) | Quay Works")
	holds("organisations/new", "Add an organisation", name, "A third")
	p.reload()
	p.waitEvaluates("the new organisation after a reload", name, "A third")
	holds("organisations/1/edit", "Harbour Logistics", name, "Harbour & Sons")
	holds("contacts/new?organisation=2", "Add a contact", lastName, "Clark | Quay Works")
	holds("contacts/new", "Add a contact", lastName, "")

	p.goToAddress("organisations/1")
	p.waitForText("#organisation-heading", "Harbour Logistics")
	p.run("correct it", p.click("#organisation-edit"))
	p.waitEvaluates("the correction begun", name, "Harbour & Sons")
	p.run("give it up", p.click("#organisation-cancel"))
	p.waitEvaluates("where giving up leads", screenAndAddress, "organisation #organisations/1")
	holds("organisations/1/edit", "Harbour Logistics", name, "Harbour Logistics")
	holds("organisations/new", "Add an organisation", name, "A third")
}

// Either form speaks the language chosen while it is begun, its heading, its choices and its own
// fields, with everything filled in as it was.
func TestACustomersFormSpeaksTheLanguageChosenWhileItIsBegun(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.goToAddress("organisations/new")
	p.waitForText("#organisation-form-title", "Add an organisation")
	p.writeInTheCustomersForm("organisation", "name", "Harbour Logistics")
	p.run("a service provider", chromedp.Evaluate(`(() => {
		const type = document.querySelector('#form-organisation').elements['dynamic.Type'];
		type.options[3].selected = true;
		type.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))

	p.chooseLanguage("de")

	const german = "Organisation anlegen | name=Harbour Logistics | dynamic.Type=Service Provider | validity=gültig"

	p.waitEvaluates("the form in German, while it is not on screen", inTheCustomersForm("organisation"), german)
	p.goToAddress("organisations/new")
	p.waitEvaluates("the form in German", inTheCustomersForm("organisation"), german)
}

// offersAt goes to the screen of a customer, by its address and its heading, and fails unless it
// offers just this to do with it.
func (p *page) offersAt(address, heading string, want ...string) {
	p.t.Helper()

	kind, _, _ := strings.Cut(address, "s/")
	p.goToAddress(address)
	p.waitEvaluates("where #"+address+" leads", screenAndAddress, kind+" #"+address)
	p.waitForText("#"+kind+"-heading", heading)

	if offers := p.actionsOffered("#" + kind + "-actions"); !slices.Equal(offers, want) {
		p.t.Errorf("at %s are offered %q, want %q", address, offers, want)
	}
}

// Whoever only reads the customers is offered nothing that changes one, and is told so where an
// address asks for that; and what they may not read of what belongs to one is not there. Nothing
// new is begun for one no longer offered, whoever asks.
func TestACustomerIsChangedByWhoeverKeepsThem(t *testing.T) {
	t.Parallel()

	const readOnly = "You may read the customers, but not change them."

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.offersAt("organisations/2", "Quay Works", "Edit", "Duplicate", "New contact", "Delete")
	p.offersAt("contacts/2", "Ann Anders", "Edit", "Duplicate", "New ticket", "Give portal access", "Delete")

	p.makeThroughTheAPI(`for (const path of ['/organisations/2', '/contacts/4']) await api(path, { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.offersAt("contacts/4", "Kim", "Edit", "Duplicate", "Give portal access", "Delete")
	p.offersAt("organisations/2", "Quay Works", "Edit", "Duplicate", "Delete")
	p.waitEvaluates("whom a ticket is begun for from the list of its contacts", `[...document.querySelectorAll('#table-organisation-contacts tbody tr')]
		.map((row) => row.querySelector('[data-column="lastName"]').textContent + ' ' + Boolean(row.querySelector('a[href^="#tickets/new"]'))).join()`, "Anders true,Kim false")
	p.waitEvaluates("which of them stand paler", `[...document.querySelectorAll('#table-organisation-contacts tr.finished [data-column="lastName"]')]
		.map((cell) => cell.textContent).join()`, "Kim")
	p.goToAddress("contacts/new?organisation=2")
	p.waitEvaluates("the form for a contact of an organisation no longer offered", inTheCustomersForm("contact")+` + ' | ' + location.hash`,
		"Add a contact | validity=valid | #contacts/new?organisation=2")
	p.goToAddress("tickets/new?contact=4")
	p.waitEvaluates("the form for a ticket for somebody no longer offered",
		screenAndAddress+` + ' ' + document.querySelector('#form-ticket').elements.contactId.selectedOptions[0].textContent`, "ticket-form #tickets/new?contact=4 nobody")

	p.becomeColleague("Customer Reader", "Agent User")
	p.offersAt("organisations/2", "Quay Works")
	p.offersAt("contacts/2", "Ann Anders")
	p.waitEvaluates("the organisations of a contact for whoever reads no tickets", columnsOf("#table-contact-organisations", "number name"),
		"K-100 | Harbour Logistics, – | Quay Works")

	for _, card := range []string{"#contact-assets", "#contact-tickets", `#table-contact-organisations th[data-column="new"]`} {
		if p.visible(card) {
			t.Errorf("whoever reads neither assets nor tickets is shown %s", card)
		}
	}

	for address, leads := range map[string]string{
		"contacts/2/edit": "contact #contacts/2", "organisations/1/edit": "organisation #organisations/1",
		"contacts/new": "customers #customers", "organisations/1/copy": "customers #customers",
	} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(address)
		p.waitWhereItLeads("#"+address, leads, readOnly)
	}
}

// A ticket for a contact is offered to whoever may open one, whether they keep the customers or
// not, and to nobody who may open one in no team.
func TestATicketForAContactIsOfferedToWhoeverMayOpenOne(t *testing.T) {
	t.Parallel()

	const teamless, password = "teamless@example.com", "a-password-without-a-team"

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.createAccount(t, teamless, password, "Customer Reader", "Ticket Agent Base Permission", "Agent User")
	p.becomeColleague("Ticket Agent", "Agent User")
	p.offersAt("contacts/2", "Ann Anders", "New ticket")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(teamless, password)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.offersAt("contacts/2", "Ann Anders")
}

// A customer goes from their own screen, once that was asked, and the reader is led to the lists
// they are gone from. A contact tickets are for is asked about once more, with how many, and the
// tickets stay without them; an organisation somebody belongs to is not deleted.
func TestACustomerIsDeletedFromTheirScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	const sure = ".confirm-actions button.danger"

	p.goToAddress("contacts/2")
	p.waitForText("#contact-heading", "Ann Anders")
	p.run("delete her", p.click("#contact-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery))

	if asked := p.text(".confirm-card"); !strings.Contains(asked, `Contact "Ann Anders"`) {
		t.Errorf("deleting a contact asks %q", asked)
	}

	p.run("yes", p.click(sure))
	p.waitForText(".confirm-card", "4")
	p.run("rather not", p.click(".confirm-actions button.secondary"))
	p.waitGone(".confirm-overlay")
	p.waitEvaluates("a contact nobody deleted after all", screenAndAddress, "contact #contacts/2")

	p.run("delete her after all", p.click("#contact-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText(".confirm-card", "4")
	p.run("with her tickets kept", p.click(sure))
	p.waitForText("#toast", "Contact deleted")
	p.waitEvaluates("where that leads", screenAndAddress, "customers #customers")

	p.waitEvaluates("the contacts left", `[...document.querySelectorAll('#table-contact tbody td[data-column="lastName"]')].map((cell) => cell.textContent).join()`,
		"Administrator,Berg,Kim")

	p.goToAddress("organisations/1")
	p.waitForText("#organisation-heading", "Harbour Logistics")
	p.run("delete the harbour", p.click("#organisation-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", `1 contact(s) and 5 ticket(s) belong to "Harbour Logistics"`)
	p.waitEvaluates("an organisation somebody belongs to", screenAndAddress, "organisation #organisations/1")
	p.goToAddress("organisations/2")
	p.waitForText("#organisation-heading", "Quay Works")
	p.run("delete the other", p.click("#organisation-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", `1 contact(s) and 0 ticket(s) belong to "Quay Works"`)

	p.goToAddress("contacts/4")
	p.waitForText("#contact-heading", "Kim")
	p.holdTheRequest("DELETE /contacts/4")
	p.run("delete Kim", p.click("#contact-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.awaitTheHeldRequest()
	p.goToAddress("customers")

	const listed = screenAndAddress + ` + ' ' + `

	p.waitEvaluates("the lists before Kim is gone", listed+columnsOf("#table-contact", "lastName"), "customers #customers Administrator, Berg, Kim")
	p.atRest()
	p.answerTheHeldRequest()
	p.waitEvaluates("the lists of somebody who did not wait for it", listed+columnsOf("#table-contact", "lastName"), "customers #customers Administrator, Berg")
}

// What belongs to a customer is a page at a time, sorted by a heading and narrowed by the filter
// there is once it is more than a page can hold at the least - and all of that is asked of the one
// that is open alone: the next one's lists begin as they always do.
func TestWhatBelongsToACustomerIsFilteredAndTurned(t *testing.T) {
	t.Parallel()

	const (
		card   = "#organisation-contacts"
		filter = card + ` .list-narrow [name="q"]`
		names  = `[...document.querySelectorAll('#table-organisation-contacts tbody td[data-column="lastName"]')].map((cell) => cell.textContent).join()`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers + `
		for (let i = 11; i <= 36; i++) await send('/contacts', { firstName: i % 2 ? 'Odd' : 'Even', lastName: 'Sailor ' + i, organisationId: harbour.id });`)
	p.goToAddress("organisations/2")
	p.waitForText("#table-organisation-contacts tbody", "Kim")

	if p.visible(filter) {
		t.Error("a filter stands over two contacts")
	}

	p.goToAddress("organisations/1")
	p.waitForText("#table-organisation-contacts tbody", "Sailor 11")
	p.waitEvaluates("how many it says it has", countBeside(card), "(28)")
	p.run("the last first", p.click(`#table-organisation-contacts th[data-sort="lastName"] .sort-toggle`))
	p.waitForText("#table-organisation-contacts tbody", "Sailor 36")
	p.run("the next page", p.click(card+` .pager [data-page="next"]`))
	p.waitEvaluates("the first of them last", names, "Sailor 11,Berg,Anders")
	p.run("only the odd ones", chromedp.SendKeys(filter, "odd", chromedp.ByQuery))
	p.waitEvaluates("how many it says there are of those", countBeside(card), "(13)")
	p.waitEvaluates("the odd ones, the last first", names, "Sailor 35,Sailor 33,Sailor 31,Sailor 29,Sailor 27,Sailor 25,Sailor 23,Sailor 21,Sailor 19,Sailor 17,Sailor 15,Sailor 13,Sailor 11")

	p.goToAddress("organisations/2")
	p.waitEvaluates("the next one's", names, "Anders,Kim")
	p.goToAddress("organisations/1")
	p.waitEvaluates("the first one's again, as they always begin", `[document.querySelector('`+filter+`').value, `+countBeside(card)+`,
		document.querySelector('#table-organisation-contacts tbody td[data-column="lastName"]')?.textContent].join(' | ')`, " | (28) | Anders")
}

// On a telephone a customer and their form fit: nothing on them is wider than the screen, whatever
// they are called, a line of their lists is read down, beginning with their name, and whatever can
// be pressed is large enough for a finger.
func TestOnATelephoneACustomerIsReadAndWritten(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.NewReplacer("Harbour Logistics", "Harbour"+strings.Repeat("logistics", 9), "Quay Works", "Quay Warehousingcooperatives",
		"'Anders'", "'Anders"+strings.Repeat("berg", 14)+"'").Replace(theHarboursCustomers))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	for _, c := range []struct{ address, view, heading, holds string }{
		{"organisations/1", "organisation", "#organisation-heading", "Harbourlogistics"},
		{"organisations/1/edit", "organisation-form", "#organisation-form-title", "Harbourlogistics"},
		{"contacts/2", "contact", "#contact-heading", "Andersberg"},
		{"contacts/2/edit", "contact-form", "#contact-form-title", "Andersberg"},
		{"customers", "customers", "#table-contact tbody", "Andersberg"},
	} {
		p.goToAddress(c.address)
		p.waitForText(c.heading, c.holds)
		p.atRest()
		p.waitEvaluates("how far #"+c.address+" is wider than the screen", `String(document.documentElement.scrollWidth - innerWidth)`, "0")

		if small := p.tooSmallToPress("#view-" + c.view); len(small) > 0 {
			t.Errorf("on #%s these are too small for a finger: %q", c.address, small)
		}

		p.saveShot(t, c.view+"-phone.png")
	}

	p.waitEvaluates("what stands on the first line of either organisation and of Bob, and below it", `[['organisation', 1], ['organisation', 2], ['contact', 3]].map(([kind, id]) => {
		const row = document.querySelector('#table-' + kind + ' tbody tr[data-record="' + id + '"]');
		const lines = [];

		for (const cell of row.cells) {
			const { top, bottom, left, width } = cell.getBoundingClientRect();
			if (!width) continue;

			const line = lines.find((other) => Math.min(bottom, other.bottom) - Math.max(top, other.top) > 8) ?? lines[lines.push({ top, bottom, says: [] }) - 1];
			line.says.push({ left, column: cell.dataset.column ?? cell.className });
		}

		const [first, ...below] = lines.sort((one, other) => one.top - other.top)
			.map(({ says }) => says.sort((one, other) => one.left - other.left).map(({ column }) => column).join(' '));

		return first + ' / ' + below.join(' ');
	}).join(' | ')`, "pick name actions / number country city street validity | pick name actions / validity | pick firstName lastName actions / organisation validity")
}
