//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// theHarboursInventory says more of the harbour's laptop, a network adapter with its address among it, and adds two programs to
// be installed on it, which are assets 7 and 8.
const theHarboursInventory = theHarboursAssets + `
	const { version } = await api('/cmdb/items/1');
	const { SectionGeneral: [general], SectionNetwork: [network] } = version.data;

	Object.assign(general.sub, { Model: [{ value: 'Slim 7' }], Description: [{ value: 'Blue lid.' }] });
	network.sub.NIC = [{ value: 'eth0', sub: { IPoverDHCP: [{ value: String(await offered('ITSM::ConfigItem::YesNo')) }], IPAddress: [{ value: '10.0.0.7' }] } }];
	await send('/cmdb/items/1/versions', version);
	await makeAnItem('software', 'Office');
	await makeAnItem('software', 'Drawing');
`

// whatAssetsSay reads some assets as the server has them, by their ids: how many versions there are of each, what it is called, the
// states it is in, and whatever else it says, each value behind the key its class asks for it by.
func (p *page) whatAssetsSay(ids string) string {
	p.t.Helper()

	var said string

	p.awaitJSON(`(async () => {
		const state = (states, of) => states.find(({ id }) => id === of).name;
		const say = async (id) => {
			const [{ classId, version }, versions] = await Promise.all([api('/cmdb/items/' + id), api('/cmdb/items/' + id + '/versions')]);
			const [{ attributes }] = (await api('/cmdb/classes/' + classId + '/definitions')).items;

			return [versions.items.length, version.name, state(assetLists.deployment, version.deploymentStateId), state(assetLists.incident, version.incidentStateId),
				...valuesSaid(attributes, version.data).map(({ attribute, value }) => attribute.key + '=' + value)].join(' | ');
		};

		return (await Promise.all('`+ids+`'.split(' ').map(say))).join(', ');
	})()`, &said)

	return said
}

// Assets ticked in their list are changed at once, each into its next version: what it is called and its states, and whatever its
// class asks for that a line has room for, called after the section it stands in. What occurs several times is made one alone or
// given one more; a value nobody wrote yet takes the place that waits for it. What no line names stays, a network adapter with
// its address among it.
func TestAssetsTickedAreChangedAtOnce(t *testing.T) {
	t.Parallel()

	const computers = "Name: Change to, Deployment state: Change to, Incident state: Change to, General › Type: Change to/Clear, General › Vendor: Change to/Clear, " +
		"General › Model: Change to/Clear, General › Location: Change to/Clear, General › Description: Change to/Add/Clear, General › Note: Change to/Add/Clear, " +
		"Owner › Owner organisation: Change to/Clear, Owner › Owner contact: Change to/Add/Clear, Network › FQDN: Change to/Add/Clear, " +
		"Hardware › Serial number: Change to/Clear, Hardware › CPU: Change to/Add/Clear, Hardware › RAM: Change to/Add/Clear, " +
		"Hardware › Graphic adapter: Change to/Clear, Hardware › Other equipment: Change to/Add/Clear, Software › Operating system: Change to/Clear, " +
		"Software › Installed software: Change to/Add/Clear, Warranty › Warranty expiration date: Change to/Clear, Warranty › First usage date: Change to"

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory)
	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("Computer")
	p.waitForText("#table-asset tbody", "Erika laptop")
	p.tickOf("#table-asset", "Erika laptop")
	p.tickOf("#table-asset", "Web server")
	p.changeTheTicked("#asset-list-card")
	p.waitEvaluates("where the bar leads", whereTheReaderIs, "bulk #assets/bulk?ids=1,2 | bulk-title | Bulk action: Assets – QubitDesk")
	p.waitEvaluates("what is chosen", theChosen("name deploymentState incidentState class"),
		"*Erika laptop | Production | Operational | Computer, *Web server | Production | Incident | Computer")
	p.waitEvaluates("the headings they stand under", `[...document.querySelectorAll('#table-bulk th')].map((heading) => heading.textContent).join()`,
		",A#,Name,Deployment state,Incident state,Class,Changed,Changed by")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, computers)

	p.sayOnABulkLine("#bulk-properties", "Deployment state", "Change to", "Maintenance")
	p.sayOnABulkLine("#bulk-properties", "Vendor", "Change to", "Fjord")
	p.sayOnABulkLine("#bulk-properties", "Model", "Clear", "")
	p.sayOnABulkLine("#bulk-properties", "Description", "Add", "Moves in March.")
	p.sayOnABulkLine("#bulk-properties", "FQDN", "Add", "harbour.example")
	p.sayOnABulkLine("#bulk-properties", "Installed software", "Add", "Office")
	p.sayOnABulkLine("#bulk-properties", "First usage date", "Change to", "08/12/2026")
	p.saveShot(t, "bulk-assets.png")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "assets #assets?class="+p.classCalled("computer")+"&inUse=true", "Assets changed: 2")
	p.waitEvaluates("what the list says of them", columnsOf("#table-asset", "name deploymentState"), "Erika laptop | Maintenance, Web server | Maintenance")

	const adapter = "NIC=eth0 | IPoverDHCP="

	said := p.whatAssetsSay("1 2")
	laptop, server, _ := strings.Cut(said, ", ")

	if want := "4 | Erika laptop | maintenance | operational | Vendor=Fjord | Description=Blue lid.\nMoves in March. | FQDN=harbour.example | " + adapter; !strings.HasPrefix(laptop, want) ||
		!strings.HasSuffix(laptop, " | IPAddress=10.0.0.7 | InstalledSoftware=7 | FirstUsageDate=2026-08-12") {
		t.Errorf("the laptop says %q, want it to begin with %q", laptop, want)
	}

	if want := "3 | Web server | maintenance | incident | Vendor=Fjord | Description=Moves in March. | FQDN=harbour.example | InstalledSoftware=7 | FirstUsageDate=2026-08-12"; server != want {
		t.Errorf("the server says %q, want %q", server, want)
	}

	// The same once more changes nothing, but for one program more; and one alone takes the place of all there were.
	p.goToAddress("assets/bulk?ids=1,2")
	p.waitEvaluates("what is chosen", theChosen("name"), "*Erika laptop, *Web server")
	p.sayOnABulkLine("#bulk-properties", "Description", "Add", "Moves in March.")
	p.sayOnABulkLine("#bulk-properties", "FQDN", "Add", "harbour.example")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("where saying the same leads", screenAndAddress, "assets #assets")

	if again := p.whatAssetsSay("1 2"); again != said {
		t.Errorf("with the same added again, the assets say\n%q, want\n%q", again, said)
	}

	p.goToAddress("assets/bulk?ids=1,2")
	p.waitEvaluates("what is chosen", theChosen("name"), "*Erika laptop, *Web server")
	p.sayOnABulkLine("#bulk-properties", "Name", "Change to", "Harbour PC")
	p.sayOnABulkLine("#bulk-properties", "Installed software", "Change to", "Drawing")
	p.sayOnABulkLine("#bulk-properties", "FQDN", "Clear", "")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("where that leads", screenAndAddress, "assets #assets")

	if server, want := p.whatAssetsSay("2"),
		"4 | Harbour PC | maintenance | incident | Vendor=Fjord | Description=Moves in March. | InstalledSoftware=8 | FirstUsageDate=2026-08-12"; server != want {
		t.Errorf("the server says %q, want %q", server, want)
	}
}

// classCalled is the id of a class of assets by its name.
func (p *page) classCalled(name string) string {
	p.t.Helper()

	var id string

	p.evalJSON(`JSON.stringify(String(assetLists.classes.find((entry) => entry.name === '`+name+`').id))`, &id)

	return id
}

// Assets of several classes are changed at once in whatever all of these ask for alike, and in no more: a printer has a vendor and
// a serial number as a computer has, but is of other types; an office has nothing but a note in common with either; and it has to
// have a country, which a building can go without. A building that had no address yet is given one with what is said of it.
func TestAssetsOfSeveralClassesAreChangedInWhatTheyHaveInCommon(t *testing.T) {
	t.Parallel()

	const states = "Name: Change to, Deployment state: Change to, Incident state: Change to, "

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory + `await makeAnItem('building', 'Harbour block');`)
	p.goToAddress("assets/bulk?ids=4,9")
	p.waitEvaluates("an office and a building", theChosen("name class"), "*Harbour office | Location, *Harbour block | Building")
	p.waitEvaluates("what can be changed of both", whatCanBeDone, states+"General › GLN: Change to/Clear, General › Note: Change to/Add/Clear, "+
		"Address › Street: Change to/Clear, Address › Street 2: Change to/Clear, Address › City: Change to/Clear, Address › ZIP: Change to/Clear, "+
		"Address › Region: Change to/Clear")
	p.sayOnABulkLine("#bulk-properties", "City", "Change to", "Kiel")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "assets #assets", "Assets changed: 2")

	if said, want := p.whatAssetsSay("4 9"), "3 | Harbour office | planned | warning | City=Kiel, 2 | Harbour block | expired | incident | City=Kiel"; said != want {
		t.Errorf("the two say\n%q, want\n%q", said, want)
	}

	p.goToAddress("assets/bulk?ids=1,4")
	p.waitEvaluates("a computer and an office", theChosen("name class"), "*Erika laptop | Computer, *Harbour office | Location")
	p.waitEvaluates("what can be changed of both", whatCanBeDone, states+"General › Note: Change to/Add/Clear")
	p.sayOnABulkLine("#bulk-properties", "Note", "Add", "Goes to the harbour.")
	p.waitEvaluates("what that line is called to somebody who hears it", `(() => {
		const line = document.querySelector('#bulk-properties .bulk-line');

		return line.querySelector('.bulk-value').textContent + ' | ' + line.querySelector('button').getAttribute('aria-label');
	})()`, "General › Note | Remove: General › Note")
	p.waitEvaluates("which sections have anything left", `[...document.querySelectorAll('#bulk-properties .bulk-line:last-child optgroup')]
		.filter((section) => !section.hidden).map((section) => section.label).join() || 'none'`, "none")

	p.goToAddress("assets/bulk?ids=3,5")
	p.waitEvaluates("a computer past its use and a printer", theChosen("name class"), "*Old server | Computer, *Printer | Hardware")
	p.waitEvaluates("which of them is past its use", `[...document.querySelectorAll('#table-bulk tbody tr.finished [data-column="name"]')].map((name) => name.textContent).join()`, "Old server")
	p.waitEvaluates("what can be changed of both", whatCanBeDone, states+"General › Vendor: Change to/Clear, General › Model: Change to/Clear, "+
		"General › Location: Change to/Clear, General › Description: Change to/Add/Clear, General › Note: Change to/Add/Clear, "+
		"Owner › Owner organisation: Change to/Clear, Owner › Owner contact: Change to/Add/Clear, Network › FQDN: Change to/Add/Clear, "+
		"Hardware › Serial number: Change to/Clear, Warranty › Warranty expiration date: Change to/Clear, Warranty › First usage date: Change to")
	p.sayOnABulkLine("#bulk-properties", "Location", "Change to", "Harbour office")
	p.sayOnABulkLine("#bulk-properties", "Vendor", "Change to", "Acme")
	p.sayOnABulkLine("#bulk-properties", "Incident state", "Change to", "Operational")
	p.sayOnABulkLine("#bulk-links", "Asset", "Required for", "Harbour office")
	p.chooseLanguage("de")
	p.waitEvaluates("the screen in German", theBulkPage, "Sammelaktion: Assets | "+
		"Standort › Ändern in › 00000004 Harbour office | Hersteller › Ändern in › Acme | "+
		"Vorfallsstatus › Ändern in › Betriebsbereit | Eigenschaft wählen | Asset › Benötigt für › 00000004 Harbour office | Objektart wählen | "+
		"Gewählt: 2 von 2 | ready")
	p.chooseLanguage("en")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "assets #assets", "Assets changed: 2")

	if said, want := p.whatAssetsSay("3 5"), "3 | Old server | retired | operational | Vendor=Acme | Location=4 | FirstUsageDate=2026-11-21, "+
		"3 | Printer | maintenance | operational | Vendor=Acme | Location=4 | FirstUsageDate=2026-11-21"; said != want {
		t.Errorf("the two say\n%q, want\n%q", said, want)
	}
}

// What stands beneath an attribute is changed at once as well, by the names of both, and stays where the one over it is changed
// alone. An attribute that stands in no section is offered by its name.
func TestWhatStandsBeneathAnAttributeIsChangedAtOnceAsWell(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory)
	p.goToAddress("assets/bulk?ids=7,8")
	p.waitEvaluates("two programs", theChosen("name class"), "*Office | Software, *Drawing | Software")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Name: Change to, Deployment state: Change to, Incident state: Change to, "+
		"Note: Change to/Add/Clear, General › Type: Change to/Clear, General › Vendor: Change to/Clear, General › Product: Change to/Clear, "+
		"General › Product › Version: Change to/Clear, General › Description: Change to/Add/Clear, Owner › Owner organisation: Change to/Clear, "+
		"Owner › Owner contact: Change to/Add/Clear, Licence › Licence type: Change to/Clear")
	p.sayOnABulkLine("#bulk-properties", "Product › Version", "Change to", "7.2")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "assets #assets", "Assets changed: 2")

	p.goToAddress("assets/bulk?ids=7,8")
	p.waitEvaluates("the two again", theChosen("name"), "*Office, *Drawing")
	p.sayOnABulkLine("#bulk-properties", "Product", "Change to", "Harbour suite")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("where that leads", screenAndAddress, "assets #assets")

	if said, want := p.whatAssetsSay("7 8"), "3 | Office | expired | incident | Product=Harbour suite | Version=7.2, "+
		"3 | Drawing | expired | incident | Product=Harbour suite | Version=7.2"; said != want {
		t.Errorf("the two say\n%q, want\n%q", said, want)
	}
}

// An asset is kept under what its class asks for by now: what it is asked for no more is let go, and one that lacks what it is
// asked for since is refused by the name of that, in the reader's language, until it is said. A class that changes while the screen
// is open refuses what was said by what it asked for before, and the screen offers what it asks for since. What a colleague saved
// meanwhile is not written over. One that is linked alone is not kept anew, so nothing is asked of it.
func TestAnAssetIsChangedUnderWhatItsClassAsksForByNow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory)
	p.goToAddress("assets/bulk?ids=1,2")
	p.waitEvaluates("what is chosen", theChosen("name"), "*Erika laptop, *Web server")
	p.sayOnABulkLine("#bulk-properties", "Vendor", "Change to", "Fjord")

	// As from a browser of the colleague's own, whose change this page hears nothing of.
	var defined struct{ Version int }

	p.awaitJSON(`(async () => {
		const computer = assetLists.classes.find(({ name }) => name === 'computer').id;
		const [{ attributes }] = (await api('/cmdb/classes/' + computer + '/definitions')).items;

		attributes[0].sub = attributes[0].sub.filter(({ key }) => key !== 'Vendor');
		attributes[0].sub.push({ key: 'Shelf', name: 'Shelf', type: 'Text', countMin: 1, countMax: 1, countDefault: 1, required: true, maxLength: 20 });

		return api('/cmdb/classes/' + computer + '/definitions', { method: 'POST', body: JSON.stringify({ attributes }) });
	})()`, &defined)

	if defined.Version != 2 {
		t.Fatalf("the class stands at version %d of its definition, want 2", defined.Version)
	}

	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("what is asked for no more", whatWasRefused, `Assets not changed: 2 | A#00000001 – Erika laptop, A#00000002 – Web server: "General › Vendor" is no attribute of the definition`)
	p.waitEvaluates("the screen without it", theBulkPage, "Bulk action: Assets | Choose a property | Choose a kind of object | Chosen: 2 of 2 | nothing to run")
	p.waitEvaluates("whether it offers what is asked for since", `[...document.querySelectorAll('#bulk-properties option')].map((option) => option.textContent).filter((name) => /Vendor|Shelf/.test(name)).join()`, "Shelf")
	p.sayOnABulkLine("#bulk-links", "Asset", "Normal", "Printer")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitWhereItLeads("linking them alone", "assets #assets", "Assets changed: 2")

	p.goToAddress("assets/bulk?ids=1,4")
	p.waitEvaluates("what is chosen", theChosen("name"), "*Erika laptop, *Harbour office")
	p.sayOnABulkLine("#bulk-properties", "Incident state", "Change to", "Warning")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("which was refused, and why", whatWasRefused, `Assets not changed: 1 | A#00000001 – Erika laptop: "General › Shelf" may not be empty`)
	p.waitEvaluates("what is chosen still", theChosen("name incidentState"), "*Erika laptop | Operational, Harbour office | Warning")
	p.chooseLanguage("de")
	p.waitEvaluates("the same in German", whatWasRefused, `Nicht geänderte Assets: 1 | A#00000001 – Erika laptop: „Allgemeine Informationen › Shelf“ darf nicht leer sein.`)
	p.chooseLanguage("en")

	p.goToAddress("assets/bulk?ids=1,2")
	p.waitEvaluates("what is chosen", theChosen("name"), "*Erika laptop, *Web server")
	p.sayOnABulkLine("#bulk-properties", "Shelf", "Change to", "B 12")
	p.holdTheAnswerTo("GET /cmdb/items/1")
	p.runTheBulkAction("Assets that are changed: 2")
	p.awaitTheHeldAnswer()
	p.makeThroughTheAPI(`const { data: { version: { id: basedOn, name, deploymentStateId, incidentStateId, data } } } = await (await fetch('/api/v1/cmdb/items/1')).json();

		data.SectionGeneral[0].sub = { ...data.SectionGeneral[0].sub, Model: [{ value: 'Slim 8' }], Shelf: [{ value: 'A 1' }] };
		delete data.SectionGeneral[0].sub.Vendor;
		await send('/cmdb/items/1/versions', { basedOn, name, deploymentStateId, incidentStateId, data });`)
	p.answerTheHeldRequest()
	p.waitEvaluates("one a colleague saved meanwhile", whatWasRefused, `Assets not changed: 1 | A#00000001 – Erika laptop: this was saved somewhere else after it was read`)
	p.runTheBulkAction("Assets that are changed: 1")
	p.waitEvaluates("where changing it as well leads", screenAndAddress, "assets #assets")

	said := p.whatAssetsSay("1 2")
	laptop, server, _ := strings.Cut(said, ", ")

	if !strings.HasPrefix(laptop, "5 | Erika laptop | production | operational | Model=Slim 8 | Description=Blue lid. | Shelf=B 12 | NIC=eth0 | ") {
		t.Errorf("the laptop says %q, without what a colleague wrote of it or with a vendor nobody asks for", laptop)
	}

	if want := "3 | Web server | production | incident | Shelf=B 12 | FirstUsageDate=2026-11-21"; server != want {
		t.Errorf("the server says %q, want %q", server, want)
	}
}

// Assets are linked at once as well, each with everything a line names, whether anything of them is changed or not. One linked with
// it so already is left as it is, and one of those chosen is not linked with itself. One linked with it otherwise is refused, and
// the screen says that it is not linked, and with what, rather than that it is not changed, which it is.
func TestAssetsTickedAreLinkedAtOnce(t *testing.T) {
	t.Parallel()

	// A ticket's number names the day it was opened on.
	const numberless = `.replace(/\d{16}/g, '#')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory + `
		const flood = await openTicketCalled('Flood in the cellar');
		await openTicketCalled('Moving house');
		await link('ticket', flood, 'Normal', 'configitem', { id: 2 });
		await link('configitem', { id: 5 }, 'DependsOn', 'ticket', flood);`)

	links := func(ids string) string {
		p.t.Helper()

		var said string

		p.awaitJSON(`(async () => (await Promise.all('`+ids+`'.split(' ').map(async (id) => [(await api('/cmdb/items/' + id + '/versions')).items.length,
			...(await api('/links?object=configitem&record=' + id)).items.map(({ name, type, outward }) => name + ' ' + LINKED_AS[type][outward ? 'target' : 'source']()).sort()].join(' | '))))
			.join(', '))()`, &said)

		return said
	}

	p.goToAddress("assets/bulk?ids=1,2,5")
	p.waitEvaluates("what the screen begins with", theBulkPage, "Bulk action: Assets | Choose a property | Choose a kind of object | Chosen: 3 of 3 | nothing to run")
	p.waitEvaluates("the parts of it", thePartsOfTheBulkPage, "Properties,Links,Chosen: 3 of 3")
	p.sayOnABulkLine("#bulk-links", "Ticket", "Normal", "Flood in the cellar")
	p.waitEvaluates("what can be linked with by then", `[...document.querySelectorAll('#bulk-links .bulk-line:last-child .bulk-what option')].filter((option) => !option.hidden).map((option) => option.textContent).join()`,
		"Choose a kind of object,Ticket,Asset,Change")
	p.sayOnABulkLine("#bulk-links", "Ticket", "Child", "Moving house")
	p.sayOnABulkLine("#bulk-links", "Asset", "Required for", "Web server")
	p.saveShot(t, "bulk-links.png")
	p.runTheBulkAction("Assets that are changed: 3")
	p.waitEvaluates("which was refused, and why", whatWasRefused+numberless, "Assets not linked: 1 | A#00000005 – Printer: with # Flood in the cellar: the two are joined already")
	p.waitForText("#toast", "Assets changed: 2")
	p.waitEvaluates("what is chosen still", theChosen("name"), "Erika laptop, Web server, *Printer")

	if said, want := links("1 2 5"), "3 | Flood in the cellar Normal | Moving house Child | Web server Required for, "+
		"2 | Erika laptop Depends on | Flood in the cellar Normal | Moving house Child, 2 | Flood in the cellar Required for"; said != want {
		t.Errorf("the assets are linked as\n%q, want\n%q", said, want)
	}

	p.run("give up both lines and links", p.click("#bulk-reset"))
	p.waitEvaluates("the screen without them", theBulkPage, "Bulk action: Assets | Choose a property | Choose a kind of object | Chosen: 1 of 3 | nothing to run")
	p.run("tick every one again", p.click("#table-bulk .pick-all"))
	p.sayOnABulkLine("#bulk-properties", "Note", "Change to", "Goes to the harbour.")
	p.sayOnABulkLine("#bulk-links", "Ticket", "Normal", "Flood in the cellar")
	p.runTheBulkAction("Assets that are changed: 3")
	p.waitForText("#toast", "Assets changed: 3")
	p.waitEvaluates("which is changed and not linked", whatWasRefused+numberless, "Assets not linked: 1 | A#00000005 – Printer: with # Flood in the cellar: the two are joined already")

	if said, want := links("5"), "3 | Flood in the cellar Required for"; said != want {
		t.Errorf("the one that is not linked says %q, want %q", said, want)
	}

	p.run("take the link off that was refused", p.click(`#bulk-links .bulk-line button`),
		chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.sayOnABulkLine("#bulk-links", "Ticket", "Child", "Moving house")
	p.runTheBulkAction("Assets that are changed: 1")
	p.waitWhereItLeads("linking it with another", "assets #assets", "Assets changed: 1")

	if said, want := links("1 2 5"), "4 | Flood in the cellar Normal | Moving house Child | Web server Required for, "+
		"3 | Erika laptop Depends on | Flood in the cellar Normal | Moving house Child, 3 | Flood in the cellar Required for | Moving house Child"; said != want {
		t.Errorf("the assets are linked as\n%q, want\n%q", said, want)
	}

	// The laptop is required for the server, which cannot be required for the laptop then.
	p.goToAddress("assets/bulk?ids=2,5")
	p.waitEvaluates("the screen begun anew", theBulkPage, "Bulk action: Assets | Choose a property | Choose a kind of object | Chosen: 2 of 2 | nothing to run")
	p.sayOnABulkLine("#bulk-links", "Asset", "Required for", "Erika laptop")
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("which is linked the other way round", whatWasRefused, "Assets not linked: 1 | A#00000002 – Web server: with 00000001 Erika laptop: the two are joined already")

	p.run("tick both again", p.click("#table-bulk .pick-all"))
	p.connection(false)
	p.runTheBulkAction("Assets that are changed: 2")
	p.waitEvaluates("what becomes of them without a server", whatWasRefused, "Assets not linked: 2 | A#00000002 – Web server, A#00000005 – Printer: with 00000001 Erika laptop: "+unreachable)
	p.connection(true)
}

// Whoever keeps the places and the devices and only reads the computers changes the first two alone: the bar says how many of those
// ticked that are, an address that names a computer as well is left without it, and one that names nothing else leads to the list,
// saying so. Who may see neither the customers nor the tickets is offered no attribute that names a customer, though a device has
// two, and nothing to link with but assets.
func TestTheAssetsChangedAtOnceAreOfClassesTheirReaderKeeps(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursInventory)
	p.becomeKeeperOf("['location', 'write'], ['hardware', 'write'], ['computer', 'read']")
	p.goToAddress("assets?inUse=true")
	p.waitForText("#table-asset tbody", "Erika laptop")
	p.tickOf("#table-asset", "Erika laptop")
	p.tickOf("#table-asset", "Harbour office")
	p.waitEvaluates("what the two are for", `document.querySelector('#asset-list-card .bulk-bar [data-for-ticked="change"]').textContent`, "Bulk action (1)")
	p.changeTheTicked("#asset-list-card")
	p.waitEvaluates("where the bar leads", screenAndAddress, "bulk #assets/bulk?ids=4")
	p.goToAddress("assets/bulk?ids=1,6,4")
	p.waitEvaluates("which of three can be changed", theChosen("name"), "*Harbour shed, *Harbour office")
	p.waitEvaluates("the address of those", screenAndAddress, "bulk #assets/bulk?ids=6,4")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Name: Change to, Deployment state: Change to, Incident state: Change to, "+
		"General › GLN: Change to/Clear, General › Note: Change to/Add/Clear, Address › Street: Change to/Clear, Address › Street 2: Change to/Clear, "+
		"Address › City: Change to/Clear, Address › ZIP: Change to/Clear, Address › Region: Change to/Clear, Address › Country: Change to/Clear")
	p.goToAddress("assets/bulk?ids=5")
	p.waitEvaluates("the device alone", theChosen("name"), "*Printer")
	p.waitEvaluates("what can be changed of a device", whatCanBeDone, "Name: Change to, Deployment state: Change to, Incident state: Change to, "+
		"General › Type: Change to/Clear, General › Vendor: Change to/Clear, General › Model: Change to/Clear, General › Location: Change to/Clear, "+
		"General › Description: Change to/Add/Clear, General › Note: Change to/Add/Clear, Network › FQDN: Change to/Add/Clear, "+
		"Hardware › Serial number: Change to/Clear, Hardware › Firmware version: Change to/Clear, Warranty › Warranty expiration date: Change to/Clear, "+
		"Warranty › First usage date: Change to")
	p.waitEvaluates("what it can be linked with", `[...document.querySelectorAll('#bulk-links .bulk-what option')].map((option) => option.textContent).join()`,
		"Choose a kind of object,Asset")

	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.goToAddress("assets/bulk?ids=1,2")
	p.waitWhereItLeads("#assets/bulk?ids=1,2", "assets #assets?inUse=true", "You may read these assets, but not change them.")
}
