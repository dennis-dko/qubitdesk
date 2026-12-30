//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

const (
	// theBulkPage reads the screen several records are changed on at once: its heading, what each line says - what is
	// changed, how, and what to - what stands over the records chosen, and whether it can be run.
	theBulkPage = `(() => {
		const says = (box) => (box.selectedOptions ? [...box.selectedOptions].map((option) => option.textContent).join('+') : box.value);
		const lines = [...document.querySelectorAll('#form-bulk .bulk-line')].filter((line) => line.checkVisibility()).map((line) =>
			[...line.querySelectorAll('select:not([hidden]), textarea, input:not([type="search"], .date-native)')].map(says).join(' › '));

		return [document.querySelector('#bulk-title').textContent, ...lines, document.querySelector('#bulk-chosen').textContent,
			document.querySelector('#bulk-run').matches(':disabled') ? 'nothing to run' : 'ready'].join(' | ');
	})()`

	// whatCanBeDone reads each property that screen offers, behind what it stands under, with what can be done to it, and leaves
	// nothing chosen.
	whatCanBeDone = `(() => {
		const [what, how] = document.querySelectorAll('#bulk-properties .bulk-line:first-child select');
		const said = [...what.options].filter(({ value }) => value).map((property) => {
			what.value = property.value;
			what.dispatchEvent(new Event('change', { bubbles: true }));

			return (property.parentElement.label ? property.parentElement.label + ' › ' : '') + property.textContent + ': ' +
				[...how.options].map((way) => way.textContent).join('/');
		});

		document.querySelector('#bulk-reset').click();

		return said.join(', ');
	})()`

	// thePartsOfTheBulkPage reads what stands over each part of that screen that is shown.
	thePartsOfTheBulkPage = `[...document.querySelectorAll('#view-bulk legend')].filter((legend) => legend.checkVisibility()).map((legend) => legend.textContent).join()`

	// whatWasRefused reads how many of the records were not changed or not linked, and each reason with those it kept.
	whatWasRefused = `[...document.querySelectorAll('#bulk-refused > p, #bulk-refused li')].map((line) => line.textContent).join(' | ')`

	// sureOfTheBulkAction is what the question before a bulk action runs is answered yes with.
	sureOfTheBulkAction = `.confirm-actions .confirm-proceed`
)

// theChosen reads the records on that screen, each as whether it is ticked and what some of its columns say.
func theChosen(columns string) string {
	return `[...document.querySelectorAll('#table-bulk tbody tr')].map((row) => (row.querySelector('.row-pick').checked ? '*' : '')
		+ '` + columns + `'.split(' ').map((column) => shownText(row.querySelector('[data-column="' + column + '"]')).trim()).join(' | ')).join(', ')`
}

// sayOnABulkLine says on the line of a block that says nothing yet what is changed, how, and what to. A record is looked for
// before it is chosen, by what it is called behind its number.
func (p *page) sayOnABulkLine(block, what, how, value string) {
	p.t.Helper()

	p.waitShown(block + " .bulk-line")

	line := fmt.Sprintf(`%s .bulk-line:nth-child(%d) `, block, p.count(block+" .bulk-line"))
	p.run("choose "+what, p.chooseOptionByText(line+`.bulk-what`, what), p.chooseOptionByText(line+`.bulk-how`, how))

	if value == "" {
		return
	}

	choice := line + `.bulk-value select`

	switch search := line + `[type="search"]`; {
	case p.count(search) > 0:
		p.searchFor(search, value)
		p.waitEvaluates("the "+what+" found by "+value, `(() => {
			const choice = document.querySelector('`+choice+`');
			const found = [...choice.options].find((option) => option.value && option.textContent.endsWith('`+value+`'));
			choice.value = found?.value ?? '';
			choice.dispatchEvent(new Event('change', { bubbles: true }));

			return found ? 'chosen' : choice.innerHTML;
		})()`, "chosen")
	case p.count(choice) > 0:
		p.run("choose "+value, p.chooseOptionByText(choice, value))
	default:
		p.searchFor(line+`.bulk-value :is(textarea, input:not(.date-native))`, value)
	}
}

// changeTheTicked presses what the bar under a list offers to change its ticked rows with.
func (p *page) changeTheTicked(card string) {
	p.t.Helper()

	p.run("change them at once", p.click(card+` .bulk-bar.shown [data-for-ticked="change"]`))
}

// runTheBulkAction runs what its screen says, and answers the question before it, which counts the records.
func (p *page) runTheBulkAction(asks string) {
	p.t.Helper()

	p.run("run it", p.click("#bulk-run"), chromedp.WaitVisible(sureOfTheBulkAction, chromedp.ByQuery))

	if asked := p.text(".confirm-card p"); asked != asks {
		p.t.Errorf("before it runs, the question is %q, want %q", asked, asks)
	}

	p.run("yes", p.click(sureOfTheBulkAction))
}

// saysOnTheServer reads some records as the server has them, by the paths they are read at, each as what its fields say in the
// order given, those with nothing to say as nothing.
func (p *page) saysOnTheServer(fields string, paths ...string) string {
	p.t.Helper()

	var said string

	p.awaitJSON(`(async () => {
		const says = (value) => (value === null || typeof value !== 'object' ? String(value ?? '') : Object.values(value).map((each) => each.name ?? says(each)).join('+'));
		const read = await Promise.all('`+strings.Join(paths, " ")+`'.split(' ').map((path) => api(path)));

		return read.map((record) => '`+fields+`'.split(' ').map((field) => says(record[field])).join(' | ')).join(', ');
	})()`, &said)

	return said
}

// Contacts ticked in the list are changed at once, on a screen the bar under it leads to: a line says what is changed, how,
// and what to, and everything no line names stays as it was. The way back is the list, which says what became of them.
func TestContactsTickedAreChangedAtOnce(t *testing.T) {
	t.Parallel()

	const (
		fields = "name organisations seesOrganisation city country phone note fields"
		kim    = "Kim | Quay Works | false |  |  |  |  | "
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.run("open the customers", p.openScreen("customers"))
	p.waitForText("#contact-card .list-said", "4 contacts")
	p.tickOf("#table-contact", "Anders")
	p.tickOf("#table-contact", "Berg")
	p.changeTheTicked("#contact-card")
	p.waitEvaluates("where the bar leads", whereTheReaderIs, "bulk #contacts/bulk?ids=2,3 | bulk-title | Bulk action: Contacts – QubitDesk")
	p.waitEvaluates("what the screen begins with", theBulkPage, "Bulk action: Contacts | Choose a property | Chosen: 2 of 2 | nothing to run")
	p.waitEvaluates("the parts of it, without links, which a contact has none of", thePartsOfTheBulkPage, "Properties,Chosen: 2 of 2")
	p.waitEvaluates("who is chosen", theChosen("firstName lastName organisation city"),
		"*Ann | Anders | Harbour Logistics | Harbourtown, *Bob | Berg | Harbour Logistics | –")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Organisations: Change to/Add/Clear, Comment: Change to/Add/Clear, Validity: Change to, "+
		"Sees the organisation's tickets in the portal as well: Change to, Street: Change to/Clear, Postal code: Change to/Clear, City: Change to/Clear, "+
		"Country: Change to/Clear, Phone: Change to/Clear, Mobile: Change to/Clear, Fax: Change to/Clear, Source: Change to/Clear")

	p.sayOnABulkLine("#bulk-properties", "Organisations", "Change to", "Quay Works")
	p.sayOnABulkLine("#bulk-properties", "Sees the organisation's tickets in the portal as well", "Change to", "yes")
	p.sayOnABulkLine("#bulk-properties", "City", "Clear", "")
	p.sayOnABulkLine("#bulk-properties", "Country", "Change to", " Norway ")
	p.sayOnABulkLine("#bulk-properties", "Source", "Clear", "")
	p.waitEvaluates("what the lines say", theBulkPage, "Bulk action: Contacts | Organisations › Change to › Quay Works | "+
		"Sees the organisation's tickets in the portal as well › Change to › yes | City › Clear | Country › Change to ›  Norway  | Source › Clear | "+
		"Choose a property | Chosen: 2 of 2 | ready")
	p.waitEvaluates("what its boxes say before anything is written in them", `[...document.querySelectorAll('#bulk-properties [placeholder]')].map((box) => box.placeholder).join()`,
		"name or number")
	p.saveShot(t, "bulk-contacts.png")

	if bars := p.count("#form-bulk .bulk-bar"); bars > 0 {
		t.Error("the records chosen have a bar of their own under them, as in a list")
	}

	p.runTheBulkAction("Contacts that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "customers #customers", "Contacts changed: 2")
	p.waitEvaluates("what the list says of them", columnsOf("#table-contact", "lastName organisation country city"),
		"Administrator | – | – | –, Anders | Quay Works | Norway | –, Berg | Quay Works | Norway | –, Kim | Quay Works | – | –")

	if said, want := p.saysOnTheServer(fields, "/contacts/2", "/contacts/3", "/contacts/4"),
		"Ann Anders | Quay Works | true |  | Norway | +49 30 23125 001 | Knows the cranes. | , "+
			"Bob Berg | Quay Works | true |  | Norway |  |  | , "+kim; said != want {
		t.Errorf("the contacts are\n%q, want\n%q", said, want)
	}
}

// The contacts of an organisation are ticked and changed on its own screen as well, and the way back leads there. One more
// organisation leaves those a contact belongs to, whichever a colleague chose meanwhile, with the primary among them, and is the
// primary of one who belonged to none; and every one of them can be taken away.
func TestAnOrganisationIsAddedToEveryContactTicked(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.makeThroughTheAPI(`await send('/contacts', { lastName: 'Nobody' }); await send('/organisations', { name: 'Tide Tables' });`)
	p.goToAddress("organisations/1")
	p.waitForText("#table-organisation-contacts tbody", "Berg")
	p.run("tick everybody", p.click("#table-organisation-contacts .pick-all"))
	p.changeTheTicked("#organisation-contacts")
	p.waitEvaluates("where the bar leads", screenAndAddress, "bulk #contacts/bulk?ids=2,3")
	p.makeThroughTheAPI(`await api('/contacts/3', { method: 'PUT', body: JSON.stringify({ organisationIds: [1, 3], seesOrganisation: true }) });`)
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Add", "Quay Works")
	p.sayOnABulkLine("#bulk-properties", "Sees the organisation's tickets in the portal as well", "Change to", "no")
	p.runTheBulkAction("Contacts that are changed: 2")
	p.waitWhereItLeads("a bulk action begun on an organisation", "organisation #organisations/1", "Contacts changed: 2")

	p.goToAddress("contacts/bulk?ids=5")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Nobody")
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Add", "Quay Works")
	p.runTheBulkAction("Contacts that are changed: 1")
	p.waitEvaluates("where one begun at its address leads", screenAndAddress, "customers #customers")

	if said, want := p.saysOnTheServer("name organisationName organisations seesOrganisation", "/contacts/2", "/contacts/3", "/contacts/5"),
		"Ann Anders | Harbour Logistics | Harbour Logistics+Quay Works | false, "+
			"Bob Berg | Harbour Logistics | Harbour Logistics+Quay Works+Tide Tables | false, Nobody | Quay Works | Quay Works | false"; said != want {
		t.Errorf("the contacts belong to\n%q, want\n%q", said, want)
	}

	p.goToAddress("contacts/bulk?ids=3,5")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Berg, *Nobody")
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Clear", "")
	p.runTheBulkAction("Contacts that are changed: 2")
	p.waitEvaluates("where that leads", screenAndAddress, "customers #customers")

	if said, want := p.saysOnTheServer("name organisationName organisations", "/contacts/2", "/contacts/3", "/contacts/5"),
		"Ann Anders | Harbour Logistics | Harbour Logistics+Quay Works, Bob Berg |  | , Nobody |  | "; said != want {
		t.Errorf("the contacts belong to\n%q, want\n%q", said, want)
	}
}

// What each of several records says is added to rather than replaced: a text of several lines by one more under it, a field any
// of whose options can be chosen by another of them. What a colleague wrote between a record's reading and its change is never
// taken back: the record is refused, and added to behind theirs once that is run again. One that says it already stays as it is.
func TestMoreIsAddedToWhatSeveralRecordsSay(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.makeThroughTheAPI(`await send('/dynamic-fields', { name: 'Remark', label: 'Remark', object: 'organisation', type: 'textarea' });
		await api('/organisations/1', { method: 'PUT', body: JSON.stringify({ note: 'Rings twice.', fields: { Type: ['customer'], Remark: ['Loud.'] } }) });
		await api('/organisations/2', { method: 'PUT', body: JSON.stringify({ note: '', fields: { Type: [] } }) });`)

	add := func() {
		p.goToAddress("organisations/bulk?ids=1,2")
		p.waitEvaluates("who is chosen", theChosen("name"), "*Harbour Logistics, *Quay Works")
		p.sayOnABulkLine("#bulk-properties", "Comment", "Add", "Moves in March.")
		p.sayOnABulkLine("#bulk-properties", "Remark", "Add", "Quiet at noon.")
		p.sayOnABulkLine("#bulk-properties", "Type", "Add", "service provider")
	}

	add()
	p.holdTheAnswerTo("GET /organisations/1")
	p.runTheBulkAction("Organisations that are changed: 2")
	p.awaitTheHeldAnswer()
	p.makeThroughTheAPI(`await api('/organisations/1', { method: 'PUT', body: JSON.stringify({ note: 'Rings twice.\nMoves in March. Or later.' }) });`)
	p.answerTheHeldRequest()
	p.waitEvaluates("what a colleague wrote to meanwhile", whatWasRefused, `Organisations not changed: 1 | Organisation "Harbour Logistics": this was saved somewhere else after it was read`)
	p.runTheBulkAction("Organisations that are changed: 1")
	p.waitEvaluates("where adding to it as well leads", screenAndAddress, "customers #customers")

	const want = "Harbour Logistics | Rings twice.\nMoves in March. Or later.\nMoves in March. | Loud.\nQuiet at noon.+customer+service-provider, " +
		"Quay Works | Moves in March. | Quiet at noon.+service-provider"

	if once := p.saysOnTheServer("name note fields", "/organisations/1", "/organisations/2"); once != want {
		t.Errorf("with more added, the organisations are\n%q, want\n%q", once, want)
	}

	add()
	p.runTheBulkAction("Organisations that are changed: 2")
	p.waitEvaluates("where adding it again leads", screenAndAddress, "customers #customers")

	if twice := p.saysOnTheServer("name note fields", "/organisations/1", "/organisations/2"); twice != want {
		t.Errorf("with the same added again, the organisations are\n%q, want\n%q", twice, want)
	}
}

// Organisations are changed the same way, each kind of field of the installation's own as its type asks for among what can be
// changed, and every one no longer offered left out of it.
func TestOrganisationsTickedAreChangedAtOnce(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.makeThroughTheAPI(`const field = (name, type, says = {}) => send('/dynamic-fields', { name, label: name + '?', object: 'organisation', type, ...says });
		await field('Remark', 'textarea', { maxLength: 40 });
		await field('Size', 'selection', { options: [{ key: 's', label: 'small' }, { key: 'l', label: 'large' }] });
		await field('Since', 'date');
		await field('Called', 'datetime');
		await field('Partner', 'checkbox');
		await field('Paused', 'checkbox');
		const old = await field('Old', 'text');
		await api('/dynamic-fields/' + old.id, { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });
		await api('/organisations/1', { method: 'PUT', body: JSON.stringify({ fields: { Paused: ['1'], Remark: ['Loud.'] } }) });`)
	p.run("open the customers", p.openScreen("customers"))
	p.waitForText("#organisation-card .list-said", "2 organisations")
	p.atRest()
	p.run("tick both", p.click("#table-organisation .pick-all"))
	p.changeTheTicked("#organisation-card")
	p.waitEvaluates("where the bar leads", screenAndAddress, "bulk #organisations/bulk?ids=1,2")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Website: Change to/Clear, Street: Change to/Clear, Postal code: Change to/Clear, City: Change to/Clear, "+
		"Country: Change to/Clear, Comment: Change to/Add/Clear, Validity: Change to, Called?: Change to/Clear, Partner?: Change to, Paused?: Change to, "+
		"Remark?: Change to/Add/Clear, Since?: Change to/Clear, Size?: Change to/Clear, Type: Change to/Add/Clear")

	p.sayOnABulkLine("#bulk-properties", "Type", "Change to", "service provider")
	p.sayOnABulkLine("#bulk-properties", "Website", "Clear", "")
	p.sayOnABulkLine("#bulk-properties", "Validity", "Change to", "invalid-temporarily")
	p.sayOnABulkLine("#bulk-properties", "Remark?", "Change to", "Rings twice.\nThen waits.")
	p.sayOnABulkLine("#bulk-properties", "Size?", "Change to", "large")
	p.sayOnABulkLine("#bulk-properties", "Since?", "Change to", "08/12/2026")
	p.sayOnABulkLine("#bulk-properties", "Called?", "Change to", "08/12/2026")
	p.searchFor(`#bulk-properties .bulk-line:nth-last-child(2) [type="time"]`, "14:30")
	p.sayOnABulkLine("#bulk-properties", "Partner?", "Change to", "yes")
	p.sayOnABulkLine("#bulk-properties", "Paused?", "Change to", "no")
	p.runTheBulkAction("Organisations that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "customers #customers", "Organisations changed: 2")

	const changed = "service-provider+Rings twice.\nThen waits.+l+2026-08-12+2026-08-12 14:30"

	for _, path := range []string{"/organisations/1", "/organisations/2"} {
		var fields string

		p.awaitJSON(`api('`+path+`').then(({ url, validity, fields: { Type, Remark, Size, Since, Called, ...rest } }) =>
			[url, validity, [Type, Remark, Size, Since, Object.values(dayAndTimeIn(Called[0], readerZone())).join(' ')].join('+'), JSON.stringify(rest)].join(' | '))`, &fields)

		if want := " | invalid-temporarily | " + changed + ` | {"Partner":["1"]}`; fields != want {
			t.Errorf("%s says\n%q, want\n%q", path, fields, want)
		}
	}
}

// Each property is changed on one line: what one line says is offered on none of the others, and there is one more to begin
// with for as long as anything is left. What takes no value asks for none, and what was written comes back with the need for
// it. A line is taken away without losing the place from the keyboard, all of them go at once, and nothing can be run without
// something to change, somebody to change it for, and a value where one is needed.
func TestTheLinesOfABulkActionNameEachPropertyOnce(t *testing.T) {
	t.Parallel()

	const (
		begun  = "Bulk action: Contacts | Choose a property | Chosen: 2 of 2 | nothing to run"
		focus  = `[...document.querySelectorAll('#form-bulk .bulk-line')].findIndex((line) => line.contains(document.activeElement)) + ' ' + document.activeElement.className`
		second = `#bulk-properties .bulk-line:nth-child(2) `
	)

	offered := func(line string) string {
		return `[...document.querySelector('#bulk-properties .bulk-line` + line + ` .bulk-what').options].filter((option) => !(option.hidden && option.disabled))
			.map((option) => option.textContent).join()`
	}

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("what the screen begins with", theBulkPage, begun)

	p.sayOnABulkLine("#bulk-properties", "Country", "Change to", "Norway")
	p.sayOnABulkLine("#bulk-properties", "City", "Change to", "Oslo")
	p.waitEvaluates("what the first line offers", offered(":first-child"),
		"Organisations,Comment,Validity,Sees the organisation's tickets in the portal as well,Street,Postal code,Country,Phone,Mobile,Fax,Source")
	p.waitEvaluates("what the last line offers", offered(":last-child"),
		"Choose a property,Organisations,Comment,Validity,Sees the organisation's tickets in the portal as well,Street,Postal code,Phone,Mobile,Fax,Source")

	p.run("clear the city", p.chooseOptionByText(second+".bulk-how", "Clear"))
	p.waitEvaluates("a city that is cleared", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | City › Clear | Choose a property | Chosen: 2 of 2 | ready")
	p.run("change it after all", p.chooseOptionByText(second+".bulk-how", "Change to"))
	p.waitEvaluates("what was written of it", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | City › Change to › Oslo | Choose a property | Chosen: 2 of 2 | ready")
	p.run("think better of it once it is asked about", p.click("#bulk-run"), chromedp.WaitVisible(sureOfTheBulkAction, chromedp.ByQuery),
		p.click(".confirm-actions button:not(.confirm-proceed)"))
	p.waitGone(".confirm-card")
	p.waitEvaluates("the screen as it was", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | City › Change to › Oslo | Choose a property | Chosen: 2 of 2 | ready")
	p.run("say whether they are offered instead", p.chooseOptionByText(second+".bulk-what", "Validity"))
	p.waitEvaluates("a choice nobody made yet", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | Validity › Change to › – | Choose a property | Chosen: 2 of 2 | ready")
	p.run("change the street instead", p.chooseOptionByText(second+".bulk-what", "Street"))
	p.waitEvaluates("a street nobody wrote yet", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | Street › Change to ›  | Choose a property | Chosen: 2 of 2 | ready")

	p.run("run it", p.click("#bulk-run"))
	p.waitEvaluates("where a value is missing", `document.querySelector('`+second+`input') === document.activeElement && !document.activeElement.validity.valid
		? document.activeElement.closest('label').textContent : document.activeElement.outerHTML`, "Street")

	if p.count(".confirm-card") > 0 {
		t.Error("without the street the change is asked about all the same")
	}

	p.run("take the first line away", chromedp.Focus("#bulk-properties .bulk-line:first-child button", chromedp.ByQuery), p.click("#bulk-properties .bulk-line:first-child button"))
	p.waitEvaluates("where the focus is without it", focus, "0 bulk-what")
	p.tickOf("#table-bulk", "Berg")
	p.waitEvaluates("one contact left out", theBulkPage, "Bulk action: Contacts | Street › Change to ›  | Choose a property | Chosen: 1 of 2 | ready")
	p.tickOf("#table-bulk", "Anders")
	p.waitEvaluates("nobody chosen", theBulkPage, "Bulk action: Contacts | Street › Change to ›  | Choose a property | Chosen: 0 of 2 | nothing to run")
	p.run("tick everybody again", p.click("#table-bulk .pick-all"), chromedp.Focus("#bulk-reset", chromedp.ByQuery), p.click("#bulk-reset"))
	p.waitEvaluates("the screen without its lines", theBulkPage, begun)
	p.waitEvaluates("where the focus is then", focus, "0 bulk-what")
	p.waitEvaluates("as many lines as there are properties, each naming one", `(() => {
		for (let what; !(what = document.querySelector('#bulk-properties .bulk-line:last-child .bulk-what')).value;) {
			what.value = [...what.options].find((option) => option.value && !option.disabled).value;
			what.dispatchEvent(new Event('change', { bubbles: true }));
		}

		const named = [...document.querySelectorAll('#bulk-properties .bulk-what')].map((what) => what.value);

		return named.length + ' ' + new Set(named).size;
	})()`, "12 12")

	if said, want := p.saysOnTheServer("name street city country", "/contacts/2", "/contacts/3"),
		"Ann Anders | Quay 2 | Harbourtown | Germany, Bob Berg |  |  | "; said != want {
		t.Errorf("without anything run, the contacts are %q, want %q", said, want)
	}
}

// A refusal holds nobody else up: whoever is not refused is changed, and whoever is stays ticked under the reason, to be run
// again once that is put right. Somebody who is gone by then is named as well, and there no more.
func TestARefusedChangeHoldsNobodyElseUp(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=2,3,4")
	p.waitEvaluates("who is chosen", theChosen("lastName organisation"), "*Anders | Harbour Logistics, *Berg | Harbour Logistics, *Kim | Quay Works")
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Change to", "Quay Works")

	// Ann belongs to it already and keeps it; Bob is new to it.
	p.makeThroughTheAPI(`await api('/organisations/2', { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.lose("/contacts/4")
	p.runTheBulkAction("Contacts that are changed: 3")
	p.waitForText("#toast", "Contacts changed: 1")
	p.waitEvaluates("who was refused", whatWasRefused, `Contacts not changed: 2 | Contact "Bob Berg": the organisation "Quay Works" is no longer offered | Contact "Kim": contact with id 4 not found`)
	p.waitEvaluates("where the focus is", `document.activeElement.id`, "bulk-refused")
	p.waitEvaluates("who is there still", theChosen("lastName organisation"), "Anders | Quay Works, *Berg | Harbour Logistics")
	p.waitEvaluates("what the lines go on saying", theBulkPage, "Bulk action: Contacts | Organisations › Change to › Quay Works | Choose a property | Chosen: 1 of 2 | ready")
	p.saveShot(t, "bulk-refused.png")

	p.makeThroughTheAPI(`await api('/organisations/2', { method: 'PUT', body: JSON.stringify({ validity: 'valid' }) });`)
	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.runTheBulkAction("Contacts that are changed: 1")
	p.waitWhereItLeads("the run of the one that was left", "customers #customers", "Contacts changed: 1")
}

// The address names the kind of record and which of them: a reload brings the same back, whatever is gone from them left out,
// and somebody read in between is come back from to the lines as they were and whoever was left out. Nobody of those named
// there is nothing to change.
func TestTheAddressOfABulkActionNamesItsRecords(t *testing.T) {
	t.Parallel()

	const begun = "Bulk action: Contacts | Street › Change to › Quay 3 | Choose a property | Chosen: 1 of 2 | ready"

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=3,99,2,3,two&owner=me")
	p.waitEvaluates("whom an address names", theChosen("lastName"), "*Berg, *Anders")
	p.waitEvaluates("the address of those there are", whereTheReaderIs, "bulk #contacts/bulk?ids=3,2 | bulk-title | Bulk action: Contacts – QubitDesk")
	p.sayOnABulkLine("#bulk-properties", "Street", "Change to", "Quay 3")
	p.tickOf("#table-bulk", "Berg")
	p.run("read Ann", p.click(`#table-bulk tbody a[href="#contacts/2"]`))
	p.waitEvaluates("Ann on her screen", screenAndAddress, "contact #contacts/2")
	p.run("go back", chromedp.NavigateBack())
	p.waitEvaluates("the screen come back to", whereTheReaderIs, "bulk #contacts/bulk?ids=3,2 | #contacts/2 | Bulk action: Contacts – QubitDesk")
	p.waitEvaluates("what its lines say", theBulkPage, begun)
	p.waitEvaluates("who is chosen still", theChosen("lastName"), "Berg, *Anders")

	p.run("load the page again", chromedp.Reload())
	p.waitEvaluates("what a reload brings back", theChosen("lastName"), "*Berg, *Anders")

	for _, nothing := range []string{"contacts/bulk", "contacts/bulk?ids=99", "organisations/bulk?ids=two"} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(nothing)
		p.waitWhereItLeads("#"+nothing, "customers #customers", "There is nothing at this address.")
	}
}

// Whoever only reads the customers is not offered to change them at once, and an address asking for it leads to the lists,
// saying so. The way out gives up what was begun without a question, and nothing stays ticked in the list it leads to.
func TestABulkActionIsForWhoeverMayChangeTheRecords(t *testing.T) {
	t.Parallel()

	offered := whatTheTickedAreFor("#contact-card")

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("customers?contactFilter=quay")
	p.waitForText("#contact-card .list-said", "2 contacts")
	p.atRest()
	p.run("tick both", p.click("#table-contact .pick-all"))
	p.waitEvaluates("what two contacts are for", offered, "2 selected | Bulk action | CSV export | Delete selected")
	p.changeTheTicked("#contact-card")
	p.sayOnABulkLine("#bulk-properties", "City", "Clear", "")
	p.run("give it up", p.click("#bulk-cancel"))
	p.waitEvaluates("where the way out leads", screenAndAddress, "customers #customers?contactFilter=quay")
	p.waitForRows("#table-contact tbody tr", 2)

	if ticked := p.count("#table-contact .row-pick:checked"); ticked != 0 {
		t.Errorf("%d contacts are ticked once their change was given up", ticked)
	}

	p.goToAddress("contacts/bulk?ids=2,4")
	p.waitEvaluates("the same begun again", theBulkPage, "Bulk action: Contacts | Choose a property | Chosen: 2 of 2 | nothing to run")

	p.becomeColleague("Customer Reader", "Agent User")

	if left := p.count("#form-bulk .bulk-line") + p.count("#table-bulk tbody tr"); left > 1 || p.text("#bulk-title") != "" {
		t.Errorf("a sign-out leaves %d lines and %q of a bulk action", left, p.text("#bulk-title"))
	}

	p.goToAddress("customers?contactFilter=quay")
	p.waitForText("#contact-card .list-said", "2 contacts")
	p.atRest()
	p.run("tick both", p.click("#table-contact .pick-all"))
	p.waitEvaluates("what two contacts are for whoever reads them", offered, "2 selected | CSV export")
	p.goToAddress("contacts/bulk?ids=2,4")
	p.waitWhereItLeads("#contacts/bulk?ids=2,4", "customers #customers?contactFilter=quay", "You may read the customers, but not change them.")
}

// A server that is not reached any more stops the run: everybody it had not come to is left ticked, under that reason, and it
// is kept at the bell as anything else that broke is. The screen stands still while it runs, saying how far it is.
func TestABulkActionStopsWhereTheServerIsNotReached(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=2,3,4")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Anders, *Berg, *Kim")
	p.sayOnABulkLine("#bulk-properties", "Country", "Change to", "Norway")
	p.recordWhatIsAsked()
	p.holdTheRequest("PUT /contacts/3")
	p.runTheBulkAction("Contacts that are changed: 3")
	p.awaitTheHeldRequest()
	p.run("send it once more", chromedp.Evaluate(`document.querySelector('#form-bulk').requestSubmit()`, nil))

	if p.count(".confirm-card") > 0 {
		t.Error("while it runs, it is asked about a second time")
	}

	p.waitEvaluates("the screen while it runs", `[document.querySelector('#bulk-progress').textContent,
		[...document.querySelectorAll('#form-bulk :is(button, input, select)')].every((control) => control.matches(':disabled'))].join()`, "1 of 3,true")
	p.connection(false)
	p.answerTheHeldRequest()
	p.waitEvaluates("whom it did not come to, under one reason", whatWasRefused, `Contacts not changed: 2 | Contact "Bob Berg", Contact "Kim": `+unreachable)
	p.waitEvaluates("what the bell keeps of it", `[...document.querySelectorAll('#told-menu .told-subject')].map((line) => line.textContent).filter((line) => line.startsWith('Contacts')).join(' | ')`,
		`Contacts not changed: 2 – Contact "Bob Berg": `+unreachable)
	p.waitEvaluates("who is left", theChosen("lastName country"), "Anders | Germany, *Berg | –, *Kim | –")
	p.waitEvaluates("the screen once it has stopped", theBulkPage, "Bulk action: Contacts | Country › Change to › Norway | Choose a property | Chosen: 2 of 3 | ready")
	p.waitForText("#toast", "Contacts changed: 1")

	p.connection(true)
	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.runTheBulkAction("Contacts that are changed: 2")
	p.waitWhereItLeads("the run once the server is reached", "customers #customers", "Contacts changed: 2")
	p.waitEvaluates("where everybody is", columnsOf("#table-contact", "lastName country"), "Administrator | –, Anders | Norway, Berg | Norway, Kim | Norway")
}

// Whoever goes on to another screen while it runs is told there what came of it, and the list read there says it. The screen
// they left is done with, unless anybody was refused, which they are told with the reason and find there when they come back.
func TestWhoeverGoesOnIsToldWhatCameOfABulkAction(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Anders, *Berg")
	p.sayOnABulkLine("#bulk-properties", "Country", "Change to", "Norway")
	p.holdTheAnswerTo("PUT /contacts/3")
	p.runTheBulkAction("Contacts that are changed: 2")
	p.awaitTheHeldAnswer()
	p.goToAddress("customers")
	p.waitForText("#contact-card .list-said", "4 contacts")
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("the screen come back to while it runs", screenAndAddress+` + ' ' + document.querySelector('#bulk-progress').textContent`, "bulk #contacts/bulk?ids=2,3 1 of 2")
	p.goToAddress("customers")
	p.answerTheHeldRequest()
	p.waitWhereItLeads("a run nobody waited for", "customers #customers", "Contacts changed: 2")
	p.waitEvaluates("what the list says", columnsOf("#table-contact", "lastName country"), "Administrator | –, Anders | Norway, Berg | Norway, Kim | –")
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("the screen of what is done", theBulkPage, "Bulk action: Contacts | Choose a property | Chosen: 2 of 2 | nothing to run")

	p.sayOnABulkLine("#bulk-properties", "Organisations", "Change to", "Quay Works")
	p.makeThroughTheAPI(`await api('/organisations/2', { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.holdTheAnswerTo("PUT /contacts/3")
	p.runTheBulkAction("Contacts that are changed: 2")
	p.awaitTheHeldAnswer()
	p.goToAddress("customers")
	p.answerTheHeldRequest()
	p.waitWhereItLeads("a run that was refused in part", "customers #customers",
		`Contacts changed: 1 Contacts not changed: 1 – Contact "Bob Berg": the organisation "Quay Works" is no longer offered`)
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("whom that left", theChosen("lastName organisation"), "Anders | Quay Works, *Berg | Harbour Logistics")
	p.waitForText("#bulk-refused", "Contacts not changed: 1")
}

// Whoever signs out takes along what was still to be run: nothing more is changed in the name of whoever signs in next, who is
// told nothing of it either.
func TestASignOutEndsABulkAction(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/bulk?ids=2,3")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Anders, *Berg")
	p.sayOnABulkLine("#bulk-properties", "Country", "Change to", "Norway")
	p.holdTheAnswerTo("PUT /contacts/2")
	p.runTheBulkAction("Contacts that are changed: 2")
	p.awaitTheHeldAnswer()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()
	p.answerTheHeldRequest()
	p.atRest()

	if said, want := p.saysOnTheServer("name country", "/contacts/2", "/contacts/3"), "Ann Anders | Norway, Bob Berg | "; said != want {
		t.Errorf("once somebody else has signed in, the contacts are %q, want %q", said, want)
	}

	if told := p.text("#toast"); strings.Contains(told, "Contacts") {
		t.Errorf("whoever signed in next is told %q", told)
	}
}

// The screen speaks the language chosen while it is open, and holds what was chosen on it: a property and what is done to it,
// a record that was looked for, a day in the reader's own convention, whoever was left out, and what was refused.
func TestABulkActionSpeaksTheLanguageChosenWhileItIsOpen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.makeThroughTheAPI(`await send('/dynamic-fields', { name: 'Since', label: 'Since', object: 'contact', type: 'date' });
		await send('/dynamic-fields', { name: 'Speaks', label: 'Speaks', object: 'contact', type: 'multiselect',
			options: [{ key: 'de', label: 'German' }, { key: 'en', label: 'English' }] });`)
	p.goToAddress("contacts/bulk?ids=2,3,4")
	p.waitEvaluates("who is chosen", theChosen("lastName"), "*Anders, *Berg, *Kim")
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Add", "Quay Works")
	p.sayOnABulkLine("#bulk-properties", "Validity", "Change to", "invalid")
	p.sayOnABulkLine("#bulk-properties", "Since", "Change to", "08/12/2026")
	p.sayOnABulkLine("#bulk-properties", "Speaks", "Change to", "English")
	p.sayOnABulkLine("#bulk-properties", "City", "Clear", "")
	p.tickOf("#table-bulk", "Berg")
	p.lose("/contacts/4")
	p.tickOf("#table-bulk", "Anders")
	p.runTheBulkAction("Contacts that are changed: 1")
	p.waitForText("#bulk-refused", "Contacts not changed: 1")
	p.tickOf("#table-bulk", "Anders")
	p.chooseLanguage("de")
	p.waitEvaluates("the screen in German", theBulkPage, "Sammelaktion: Kontakte | Organisationen › Ergänzen um › Quay Works | Gültigkeit › Ändern in › ungültig | "+
		"Since › Ändern in › 12.08.2026 | Speaks › Ändern in › English | Ort › Leeren | Eigenschaft wählen | Gewählt: 1 von 2 | ready")
	p.waitEvaluates("who is chosen in German", theChosen("lastName validity"), "*Anders | gültig, Berg | gültig")
	p.waitEvaluates("its table and its tab in German", `[...document.querySelectorAll('#table-bulk th')].map((heading) => heading.textContent).join() + ' ' + document.title`,
		",Vorname,Nachname,E-Mail,Organisation,Kundenportal,Agentenportal,Telefon,Land,Ort,Straße,Gültigkeit Sammelaktion: Kontakte – QubitDesk")
	p.waitEvaluates("what was refused in German", whatWasRefused, `Nicht geänderte Kontakte: 1 | Kontakt "Kim": Kontakt mit der Kennung 4 wurde nicht gefunden.`)
}

// On a telephone the screen fits: a line stands under itself, a record is read down as it is in its list, whatever it is
// called and with a word before what does not say itself what it is, and everything that can be pressed is large enough for a
// finger.
func TestOnATelephoneABulkActionFits(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.NewReplacer("Quay Works", "Quay Warehousingcooperatives", "'Anders'", "'Anders"+strings.Repeat("berg", 14)+"'").Replace(theHarboursCustomers))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("contacts/bulk?ids=1,2,3")
	p.waitForText("#table-bulk tbody", "Berg")
	p.sayOnABulkLine("#bulk-properties", "Organisations", "Change to", "Quay Warehousingcooperatives")
	p.sayOnABulkLine("#bulk-properties", "Sees the organisation's tickets in the portal as well", "Change to", "yes")
	p.sayOnABulkLine("#bulk-properties", "City", "Clear", "")
	p.atRest()
	p.waitEvaluates("how far it is wider than the screen", `String(document.documentElement.scrollWidth - innerWidth)`, "0")
	p.waitEvaluates("the word before the tick of whoever signs in", `[...document.querySelectorAll('#table-bulk tbody td:has(> .sign-alone)')].filter((cell) => cell.checkVisibility())
		.map((cell) => getComputedStyle(cell, '::before').content).join()`, `"Agent portal: "`)

	if small := p.tooSmallToPress("#view-bulk"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "bulk-phone.png")
}
