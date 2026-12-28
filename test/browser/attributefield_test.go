//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// assetFields reads the fields for what an asset's class asks for as they stand on screen: each
// as what it is called and what is in it, a choice by its words.
const assetFields = `[...document.querySelectorAll('#form-asset attribute-fields .attribute-value')].filter((field) => field.checkVisibility()).map((field) => {
	const box = field.querySelector('select, textarea, input:not([type="search"]):not(.date-native)');
	return leadingText(field.querySelector('label')).trim() + '=' + (box.matches('select') ? box.selectedOptions[0].textContent : box.value);
})`

// inHand names what has the focus: a button, or a field by its label.
const inHand = `(document.activeElement.getAttribute('aria-label') ?? leadingText(document.activeElement.closest('label') ?? document.body)).trim()`

// writeAttribute fills in a field for an attribute, by the attribute's key and, among several,
// by which of them it is: words as they are, a choice by its words and a day as 2026-11-21.
func (p *page) writeAttribute(key string, which int, value string) {
	p.t.Helper()

	p.run("fill in "+key, chromedp.Evaluate(fmt.Sprintf(`((key, which, value) => {
		const box = [...document.querySelectorAll('#form-asset .attribute-value')]
			.filter((field) => field.closest('[data-key]').dataset.key === key)[which]
			.querySelector('select, textarea, input:not([type="search"]):not(.date-native)');

		if (box.matches('select')) box.value = [...box.options].find((option) => option.textContent === value).value;
		else box.value = box.matches('.date-shown') ? fmtDate(value) : value;
		for (const event of ['input', 'change']) box.dispatchEvent(new Event(event, { bubbles: true }));
	})(%s, %d, %s)`, jsString(key), which, jsString(value)), nil))
}

// pressInTheAssetForm presses what adds a field or takes one away, by what it says it does.
func (p *page) pressInTheAssetForm(words string) {
	p.t.Helper()

	p.run(words, chromedp.Evaluate(`[...document.querySelectorAll('#form-asset attribute-fields button')]
		.find((button) => button.checkVisibility() && button.getAttribute('aria-label') === `+jsString(words)+`).click()`, nil))
}

// expectAssetFields holds the fields named to what is in them, each as "Vendor=Acme".
func (p *page) expectAssetFields(when string, want ...string) {
	p.t.Helper()

	var all, got []string

	p.evalJSON(`JSON.stringify(`+assetFields+`)`, &all)

	for _, field := range all {
		name, _, _ := strings.Cut(field, "=")
		if slices.ContainsFunc(want, func(wanted string) bool { return strings.HasPrefix(wanted, name+"=") }) {
			got = append(got, field)
		}
	}

	if !slices.Equal(got, want) {
		p.t.Errorf("%s the fields hold %q, want %q; all of them: %q", when, got, want, all)
	}
}

// expectOffers holds an attribute, by its key, to what can be done with it, each button by what it
// says it does, and to what has the focus by then.
func (p *page) expectOffers(key, buttons, focus string) {
	p.t.Helper()

	p.waitEvaluates("what is offered for "+key+", and the focus", `[...document.querySelectorAll('#form-asset [data-key="`+key+`"] button')]
		.filter((button) => button.checkVisibility()).map((button) => button.getAttribute('aria-label')).join(', ') + ' | ' + `+inHand,
		buttons+" | "+focus)
}

// dayAsRead is a day as the page writes it for whoever is signed in.
func (p *page) dayAsRead(day string) string {
	p.t.Helper()

	var read string

	p.evalJSON(`JSON.stringify(fmtDate(`+jsString(day)+`))`, &read)

	return read
}

// An attribute occurs as often as its class allows. What may be left out waits behind a plus of
// its name, what may occur again has one beside its last field, and each that may go has a minus.
// Several of one are told apart by their numbers, and the focus goes to the field that came, or
// to where the one that went stood. A field somebody added and left empty is not kept.
func TestAnAttributeOccursAsOftenAsItsClassAllows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.beginAnAsset("Computer")

	p.pressInTheAssetForm("Add: Description")
	p.expectOffers("Description", "Remove: Description", "Description")
	p.pressInTheAssetForm("Remove: Description")
	p.expectOffers("Description", "Add: Description", "Add: Description")
	p.pressInTheAssetForm("Add: Description")
	p.writeAttribute("Description", 0, "On the desk.")

	p.writeAttribute("RAM", 0, "One")
	p.pressInTheAssetForm("Add: RAM")
	p.expectOffers("RAM", "Remove: RAM 1, Remove: RAM 2, Add: RAM", "RAM 2")

	for range 6 {
		p.pressInTheAssetForm("Add: RAM")
	}

	p.writeAttribute("RAM", 7, "Eight")
	p.expectAssetFields("with as many as there may be,", "RAM 1=One", "RAM 2=", "RAM 3=", "RAM 4=", "RAM 5=", "RAM 6=", "RAM 7=", "RAM 8=Eight")
	p.expectOffers("RAM", "Remove: RAM 1, Remove: RAM 2, Remove: RAM 3, Remove: RAM 4, Remove: RAM 5, Remove: RAM 6, Remove: RAM 7, Remove: RAM 8", "RAM 8")
	p.pressInTheAssetForm("Remove: RAM 1")
	p.expectOffers("RAM", "Remove: RAM 1, Remove: RAM 2, Remove: RAM 3, Remove: RAM 4, Remove: RAM 5, Remove: RAM 6, Remove: RAM 7, Add: RAM", "Remove: RAM 1")
	p.pressInTheAssetForm("Remove: RAM 7")
	p.expectOffers("RAM", "Remove: RAM 1, Remove: RAM 2, Remove: RAM 3, Remove: RAM 4, Remove: RAM 5, Remove: RAM 6, Add: RAM", "Remove: RAM 6")

	for range 5 {
		p.pressInTheAssetForm("Remove: RAM 1")
	}

	p.expectOffers("RAM", "Add: RAM", "Add: RAM")
	p.expectAssetFields("with one left,", "RAM=")

	for range 2 {
		p.pressInTheAssetForm("Add: FQDN")
	}

	p.writeAttribute("FQDN", 0, "one.example")
	p.writeAttribute("FQDN", 2, "three.example")

	// One with attributes beneath it, each of which occurs as often as that one allows.
	p.pressInTheAssetForm("Add: Network interface")
	p.expectOffers("NIC", "Remove: Network interface, Add: Network interface, Add: IP address, Add: Network", "Network interface")
	p.writeAttribute("NIC", 0, "eth0")
	p.writeAttribute("IPoverDHCP", 0, "Yes")
	p.pressInTheAssetForm("Add: IP address")
	p.writeAttribute("IPAddress", 0, "192.0.2.7")
	p.pressInTheAssetForm("Add: Network interface")
	p.writeAttribute("NIC", 1, "eth1")
	p.writeAttribute("IPoverDHCP", 1, "No")
	p.writeAttribute("HardDisk", 0, "SSD")
	p.writeAttribute("Capacity", 0, "512 GB")
	p.writeAttribute("FirstUsageDate", 0, "2026-11-21")
	p.saveAsset("Erika laptop")
	p.waitForText("#toast", "Asset added")

	want := []string{"General: Description: On the desk.",
		"Network: FQDN: one.example / three.example, Network interface: eth0 [IP over DHCP: Yes, IP address: 192.0.2.7] / eth1 [IP over DHCP: No]",
		"Hardware: Hard disk: SSD [Capacity: 512 GB]"}
	if said := p.saidUnder(1); len(said) != 5 || !slices.Equal(said[1:4], want) {
		t.Errorf("the asset was kept as\n%q\nwant in the middle\n%q", said, want)
	}

	// What says nothing is not shown either way, so this asks for what was kept.
	var kept []string

	p.awaitJSON(`api('/cmdb/items/1').then(({ version }) => version.data.SectionNetwork[0].sub.FQDN.map(({ value }) => value ?? ''))`, &kept)

	if want := []string{"one.example", "three.example"}; !slices.Equal(kept, want) {
		t.Errorf("of the three names, the middle one empty, %q were kept, want %q", kept, want)
	}
}

// A section its class lets an asset do without is added and taken away as a whole, by a plus of
// its name and a minus at its heading, and is not on the asset until somebody writes in it.
func TestASectionThatMayBeLeftOutIsAddedAsAWhole(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.beginAnAsset("Building")
	p.pressInTheAssetForm("Remove: Contact role") // which a new building begins with, and may do without

	addressKept := func(when string, version int, want ...string) {
		t.Helper()

		said := slices.DeleteFunc(p.saidUnder(version), func(section string) bool { return !strings.HasPrefix(section, "Address: ") })
		if !slices.Equal(said, want) {
			t.Errorf("%s the building says %q of its address, want %q", when, said, want)
		}
	}

	p.pressInTheAssetForm("Add: Address")
	p.expectOffers("SectionAddress", "Remove: Address, Add: Street 2, Add: Region, Add: Country", "Street")
	p.pressInTheAssetForm("Remove: Address")
	p.expectOffers("SectionAddress", "Add: Address", "Add: Address")
	p.pressInTheAssetForm("Add: Address")
	p.saveAsset("Harbour office")
	p.waitForText("#toast", "Asset added")
	addressKept("with an address nobody wrote,", 1)

	p.run("change it", p.click("#asset-edit"), chromedp.WaitVisible("#form-asset", chromedp.ByID))
	p.expectOffers("SectionAddress", "Add: Address", "")
	p.pressInTheAssetForm("Add: Address")
	p.writeAttribute("Street", 0, "Pier 7")
	p.saveAsset("")
	p.waitForText("#toast", "Kept as a new version")
	addressKept("with an address,", 2, "Address: Street: Pier 7")

	p.run("change it again", p.click("#asset-edit"), chromedp.WaitVisible("#form-asset", chromedp.ByID))
	p.expectAssetFields("to change it again,", "Street=Pier 7")
	p.pressInTheAssetForm("Remove: Address")
	p.saveAsset("")
	p.waitForText("#asset-versions summary", "Version overview (3)")
	addressKept("without its address,", 3)
}

// The form asks for what the class requires before it is sent, in a field that is there: one the
// asset was kept without may stay away, although a new asset begins with it.
func TestAnAssetIsHeldToWhatItsClassRequires(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `await makeAnItem('hardware', 'Harbour printer');`)

	const missing = `[...document.querySelector('#form-asset').elements].filter((field) => field.willValidate && !field.validity.valid && field.checkVisibility() && !field.matches('.date-native'))
		.map((field) => field.getAttribute('aria-label') ?? leadingText(field.closest('label')).trim()).join(', ')`

	p.beginAnAsset("Hardware")
	p.waitEvaluates("what a new one asks for", missing,
		"Name, Deployment state, Incident state, Network adapter, IP over DHCP, Firmware version, First usage date")
	p.run("send it", p.click("#asset-submit"))
	p.waitEvaluates("where the focus is", `document.activeElement.name`, "name")

	p.goToAddress("assets/1/edit")
	p.waitForText("#asset-form-title", "Asset (Harbour printer)")
	p.waitEvaluates("what one kept without its firmware asks for", missing, "")
	p.expectAssetFields("of one kept without its firmware,", "Serial number=")
	p.pressInTheAssetForm("Add: Firmware version")
	p.waitEvaluates("what the firmware's field asks for", missing, "Firmware version")
	p.pressInTheAssetForm("Remove: Firmware version")
	p.saveAsset("Harbour printer, upstairs")
	p.waitForText("#toast", "Kept as a new version")
}

// An attribute is called in the reader's language what its class calls it, for as long as that is
// a name it ships with - the network's interface has two, one in each class that has it - and what
// the installation calls it once it calls it something else.
func TestAnAttributeIsCalledWhatItsClassCallsIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const computer = (await api('/cmdb/classes')).items.find(({ name }) => name === 'computer');
		const [{ attributes }] = (await api('/cmdb/classes/' + computer.id + '/definitions')).items;
		attributes[0].sub.find(({ key }) => key === 'Vendor').name = 'Maker';
		await send('/cmdb/classes/' + computer.id + '/definitions', { attributes });`)
	p.chooseLanguage("de")

	const called = `[...document.querySelectorAll('#form-asset attribute-fields :is(legend, label, .attribute-first)')].filter((node) => node.checkVisibility())
		.map((node) => (node.matches('label') ? leadingText(node) : node.textContent).trim()).join(', ')`

	p.beginAnAsset("Computer")
	p.waitEvaluates("a computer's fields in German", called, "Allgemeine Informationen, Typ, Maker, Modell, Standort, Beschreibung, Notiz, "+
		"Besitzerinformationen, Zugeordnete Organisation, Zugeordneter Kontakt, Netzwerkinformationen, FQDN, Netzwerkschnittstelle, "+
		"Hardware-Informationen, Seriennummer, CPU, RAM, Festplatte, Kapazität, Grafikkarte, Sonstige Ausstattung, "+
		"Software-Informationen, Betriebssystem, Installierte Software, Garantieinformationen, Garantieende, Inbetriebnahme")
	p.chooseAssetClass("Hardware")
	p.waitEvaluates("a printer's fields in German", called, "Allgemeine Informationen, Typ, Hersteller, Modell, Standort, Beschreibung, Notiz, "+
		"Besitzerinformationen, Zugeordnete Organisation, Zugeordneter Kontakt, Netzwerkinformationen, FQDN, "+
		"Netzwerkadapter, IP via DHCP, IP-Adresse, Netzwerk, Hardware-Informationen, Seriennummer, Firmware-Version, "+
		"Garantieinformationen, Garantieende, Inbetriebnahme")
}

// A refusal names what it is about as the form calls it: section by section, and by the number a
// field has on screen, which counts the boxes nobody wrote in although none of them is sent. It
// is asked for an address that is too long, for a contact deleted while the form was open, and for
// what the class asks for only since then, which the form has no field for.
func TestARefusedAssetNamesItsFieldsAsTheFormDoes(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/contacts', { name: 'Max Muster' });`)

	refused := func(words string) {
		t.Helper()

		p.run("nothing said yet", chromedp.Evaluate(`document.querySelector('#toast').textContent = ''`, nil))
		p.saveAsset("Erika laptop")
		p.waitForText("#toast", words)
	}

	p.beginAnAsset("Computer")
	p.writeAttribute("FirstUsageDate", 0, "2026-11-21")

	for i, name := range []string{"eth0", "eth1"} {
		p.pressInTheAssetForm("Add: Network interface")
		p.writeAttribute("NIC", i, name)
		p.writeAttribute("IPoverDHCP", i, "Yes")
	}

	for range 2 {
		p.run("another address of the second", chromedp.Evaluate(`[...document.querySelectorAll('#form-asset [data-key="IPAddress"]')][1]
			.querySelector('button[data-does="add"]:not([hidden])').click()`, nil))
	}

	p.writeAttribute("IPAddress", 0, "192.0.2.7")
	p.writeAttribute("IPAddress", 1, strings.Repeat("1", 41))
	refused(`"Network › Network interface 2 › IP address 2" is longer than 40 characters`)

	const second = `#form-asset [data-key="OwnerContact"] .attribute-value:last-child`

	p.writeAttribute("IPAddress", 1, "192.0.2.8")
	p.pressInTheAssetForm("Add: Owner contact")
	p.searchFor(second+` input[type="search"]`, "Max")
	p.waitForText(second+" select", "Max Muster")
	p.writeAttribute("OwnerContact", 1, "Max Muster")
	p.makeThroughTheAPI(`const { items: [{ id }] } = await api('/contacts?q=Max'); await api('/contacts/' + id, { method: 'DELETE' });`)
	refused(`what "Owner › Owner contact 2" names is not there`)
	p.pressInTheAssetForm("Remove: Owner contact 1")
	p.chooseLanguage("de")
	p.goToAddress("assets/new")
	p.waitForText("#asset-form-title", "Asset (Computer)")
	refused("Was bei „Besitzerinformationen › Zugeordneter Kontakt“ gewählt ist, gibt es nicht mehr.")

	p.makeThroughTheAPI(`const { classId } = document.querySelector('#form-asset').elements.data;
		const [{ attributes }] = (await api('/cmdb/classes/' + classId + '/definitions')).items;
		attributes[0].sub.push({ key: 'Colour', name: 'Colour', type: 'Text', countMin: 1, countMax: 1, countDefault: 1 });
		await send('/cmdb/classes/' + classId + '/definitions', { attributes });`)
	refused("„Allgemeine Informationen › Colour“ kommt so oft nicht vor: Die Definition erlaubt 1 bis 1.")
}

// An asset goes on naming a contact deleted since, and one its reader may not see. The form says
// of either that it is not available and keeps it, and tells whoever may not see customers why
// there is none to choose, where it offers everybody else a search.
func TestAnAssetGoesOnNamingAContactItCannotShow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const [erika, max] = [await send('/contacts', { name: 'Erika Musterfrau' }), await send('/contacts', { name: 'Max Muster' })];
		await makeAnItem('location', 'Harbour office', (data) => {
			data.SectionContacts[0].sub.ContactRole = [['Caretaker', erika], ['Porter', max]].map(([value, { id }]) => ({ value, sub: { Contact: [{ value: String(id) }] } }));
		});
		await api('/contacts/' + max.id, { method: 'DELETE' });`)

	changedBy := func(who string, version int, offered string, contacts ...string) {
		t.Helper()

		p.goToAddress("assets/1/edit")
		p.waitForText("#asset-form-title", "Asset (Harbour office)")
		p.expectAssetFields("for "+who+" to change", contacts...)
		p.waitEvaluates("what "+who+" is offered to find a contact with", `[...document.querySelectorAll('#form-asset .box-pair > :first-child')]
			.filter((first) => first.checkVisibility()).map((first) => first.type ?? first.textContent).join(' | ')`, offered+" | "+offered)
		p.writeAttribute("GLN", 0, fmt.Sprint(version))
		p.saveAsset("")
		p.waitForText("#asset-versions summary", fmt.Sprintf("Version overview (%d)", version))

		var kept []string

		p.awaitJSON(`api('/cmdb/items/1').then(({ version }) => version.data.SectionContacts[0].sub.ContactRole.map(({ sub }) => sub.Contact[0].value))`, &kept)

		if want := []string{"2", "3"}; !slices.Equal(kept, want) {
			t.Errorf("changed by %s, the asset names the contacts %q, want %q as before", who, kept, want)
		}
	}

	changedBy("the administrator", 2, "search", "Contact=Erika Musterfrau", "Contact=#3, not available")
	p.becomeKeeperOfThePlaces()
	changedBy("a keeper of the places", 3, "You may not see customers, so you cannot choose one here.",
		"Contact=#2, not available", "Contact=#3, not available")
}

// A value no longer offered stays where an asset holds it, and is offered to no other: neither
// for a new asset, nor in a field added to the one that has it.
func TestAValueNoLongerOfferedStaysWhereAnAssetHasIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const list = async (name) => (await api('/general-catalog?class=ITSM::ConfigItem::' + name)).items;
		const [laptop, expired] = [(await list('Computer::Type')).find((type) => type.name === 'laptop'), (await list('DeploymentState')).find((state) => state.name === 'expired')];
		await makeAnItem('computer', 'Erika laptop', (data) => { data.SectionGeneral[0].sub.Type = [{ value: String(laptop.id) }]; });
		for (const gone of [laptop, expired]) await api('/general-catalog/' + gone.id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`)

	const offered = `['#form-asset [data-key="Type"] select', '#form-asset [name="deploymentStateId"]'].map((select) => {
		const { options, selectedOptions } = document.querySelector(select);
		return selectedOptions[0].textContent + ' of ' + [...options].filter(({ textContent }) => ['Laptop', 'Expired', 'Desktop', 'Planned'].includes(textContent)).map(({ textContent }) => textContent).join(' ');
	}).join(', ')`

	p.goToAddress("assets/1/edit")
	p.waitForText("#asset-form-title", "Asset (Erika laptop)")
	p.waitEvaluates("what the laptop may be", offered, "Laptop of Desktop Laptop, Expired of Expired Planned")
	p.saveAsset("Erika laptop, second hand")
	p.waitForText("#toast", "Kept as a new version")

	p.beginAnAsset("Computer")
	p.waitEvaluates("what another may be", offered, "– of Desktop, – of Planned")
}
