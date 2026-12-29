//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// changeTheVendor gives a script of makeThroughTheAPI the way to write an asset's next version,
// which names another vendor.
const changeTheVendor = `
	const changeTheVendor = async (id, vendor) => {
		const { name, deploymentStateId, incidentStateId, data } = (await api('/cmdb/items/' + id)).version;
		data.SectionGeneral[0].sub.Vendor = [{ value: vendor }];
		await send('/cmdb/items/' + id + '/versions', { name, deploymentStateId, incidentStateId, data });
	};
`

// aLaptopChangedOnce makes a location, which is the first asset, and a laptop, which is the
// second and was written once more since.
const aLaptopChangedOnce = makeAPlace + changeTheVendor + `
	await makeAPlace('Harbour office');
	const laptop = await makeAnItem('computer', 'Erika laptop', (data) => { data.SectionGeneral[0].sub.Vendor = [{ value: 'Acme' }]; });
	await changeTheVendor(laptop.id, 'Globex');
`

// screenAndAddress is the screen on show and the address that names it.
const screenAndAddress = `document.querySelector('.view:not([hidden])').id.slice(5) + ' ' + location.hash`

// versionsListed reads the versions of the open asset as they are listed, each with whether
// what it held is folded out.
const versionsListed = `JSON.stringify([...document.querySelectorAll('#table-asset-versions > tbody > tr:not(.fold-out)')].map((row) =>
	[...['version', 'created', 'createdBy', 'definition'].map((column) => row.querySelector('[data-column="' + column + '"]').textContent),
		row.querySelector('[data-fold-out]').getAttribute('aria-expanded')].join(' | ')))`

// saidUnder reads what a version of the open asset says, by the version's id, once it is laid out
// under its line.
func (p *page) saidUnder(version int) []string {
	p.t.Helper()

	return p.sheetSays(fmt.Sprintf("#table-asset-versions-%d", version))
}

// sheetSays reads what a version of an asset says, once it is folded out in the row named: what
// stands in no section, and then each section behind its heading. A fact is its word, its values
// in order, and in brackets what stands beneath a value.
func (p *page) sheetSays(row string) []string {
	p.t.Helper()
	p.waitShown(row)

	var said []string

	p.evalJSON(`JSON.stringify((() => {
		const read = (list) => [...list.children].map((fact) => fact.querySelector('dt').textContent + ': ' +
			[...fact.querySelectorAll(':scope > dd')].map((value) => {
				const beneath = value.querySelector(':scope > dl');
				const own = [...value.childNodes].filter((node) => node !== beneath).map((node) => node.textContent).join('');

				return beneath ? own + ' [' + read(beneath) + ']' : own;
			}).join(' / ')).join(', ');

		return [...document.querySelector('`+row+` .fold-out-sheet').children].map((part) =>
			(part.matches('dl') ? read(part) : part.querySelector('h3').textContent + ': ' + read(part.querySelector('dl'))));
	})())`, &said)

	return said
}

// becomeKeeperOfThePlaces makes an account whose role reads two classes and maintains one of
// them, the locations, and signs in as it.
func (p *page) becomeKeeperOfThePlaces() {
	p.t.Helper()

	p.makeThroughTheAPI(`const classes = (await api('/cmdb/classes')).items;
		await send('/roles', { name: 'Keeper of the places', permissions: ['assets:read', 'assets:write'],
			classes: [['location', 'write'], ['computer', 'read']].map(([name, level]) =>
				({ classId: classes.find((entry) => entry.name === name).id, level })) });`)
	p.becomeColleague("Keeper of the places")
}

// becomeColleague makes an account holding the roles given, signs out and signs in with it.
func (p *page) becomeColleague(roles ...string) {
	p.t.Helper()

	const colleague, password = "colleague@example.com", "a-colleagues-own-password"

	p.createAccount(p.t, colleague, password, roles...)
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(colleague, password)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
}

// An asset is read on a screen of its own, opened by a press anywhere on its line in the list:
// what it is, who made and changed it, and its versions, the newest folded out by itself and any
// other at a press. Its address and the browser's tab name it, so that a reload comes back to it,
// and its way back leads to its line in the list.
func TestAnAssetIsReadOnAScreenOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)
	p.run("open the assets", p.openScreen("assets"))
	p.waitForText("#table-asset tbody", "Erika laptop")
	p.run("press the laptop's class", p.click(`#table-asset tbody tr:first-child td[data-column="class"]`))

	const (
		stands = `[document.querySelector('.view:not([hidden])').id, location.hash,
			document.activeElement.id || document.activeElement.hash, document.title].join(' ')`
		laptop = "view-asset #assets/2 asset-heading Erika laptop – A#00000002 – QubitDesk"
	)

	p.waitEvaluates("the laptop on its screen", stands, laptop)

	var when struct{ Made, Changed, Defined string }

	p.evalJSON(`JSON.stringify({ made: fmtMoment(openAssetShown.item.createdAt), changed: fmtMoment(openAssetShown.item.changedAt),
		defined: fmtMoment(openAssetShown.definitions[0].createdAt) })`, &when)

	const who = "System Administrator"

	var facts [][]string

	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", "#asset-facts"), &facts)

	if want := [][]string{
		{"Summary", "Class: Computer", "Name: Erika laptop", "Deployment state: Expired", "Incident state: Incident"},
		{"Created and changed", "Created: " + when.Made, "Created by: " + who, "Changed: " + when.Changed, "Changed by: " + who},
	}; fmt.Sprint(facts) != fmt.Sprint(want) {
		t.Errorf("the laptop says\n%q\nwant\n%q", facts, want)
	}

	under := " | Version 1 (created " + when.Defined + ") | "
	listed := func(older string) []string {
		return []string{"2 (current) | " + when.Changed + " | " + who + under + "true", "1 | " + when.Made + " | " + who + under + older}
	}
	expect := func(when string, want []string) {
		t.Helper()

		var got []string

		p.evalJSON(versionsListed, &got)

		if !slices.Equal(got, want) {
			t.Errorf("%s the versions are listed as\n%q\nwant\n%q", when, got, want)
		}
	}
	says := func(version int, vendor string) {
		t.Helper()

		want := []string{"Name: Erika laptop, Deployment state: Expired, Incident state: Incident", "General: Vendor: " + vendor,
			"Warranty: First usage date: " + p.dayAsRead("2026-11-21")}
		if got := p.saidUnder(version); !slices.Equal(got, want) {
			t.Errorf("the version %d says %q, want %q", version, got, want)
		}
	}

	expect("opened,", listed("false"))
	p.waitForText("#asset-versions summary", "Version overview (2)")
	says(3, "Globex")
	p.run("what the first version says", p.click(`#table-asset-versions [data-fold-out="2"]`),
		chromedp.WaitVisible("#table-asset-versions-2", chromedp.ByID))
	expect("with the first one folded out,", listed("true"))
	says(2, "Acme")

	p.reload()
	p.waitEvaluates("the laptop after a reload", stands, laptop)
	expect("after a reload,", listed("false"))
	p.run("back to the list", p.click("#asset-close"))
	p.waitEvaluates("where that leads", stands, "view-assets #assets #assets/2 Assets: Overview – QubitDesk")
}

// What an asset holds is laid out as its class asks for it: section by section, what occurs
// several times one under the other, what stands beneath a value under that value, and nothing for
// what was left empty. A day and a value of a list read as they do elsewhere, in the reader's
// language, and another asset is a link to it, from which Back leads here again.
func TestWhatAnAssetHoldsIsLaidOutAsItsClassAsksForIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const office = await makeAPlace('Harbour office');
		const harbourline = await send('/organisations', { name: 'Harbourline' });
		const [erika, max] = [await send('/contacts', { name: 'Erika Musterfrau' }), await send('/contacts', { name: 'Max Muster', email: 'max@example.com' })];
		const valueOf = async (list, name) => String((await api('/general-catalog?class=ITSM::ConfigItem::' + list)).items.find((v) => v.name === name).id);
		const [type, yes] = [await valueOf('Computer::Type', 'laptop'), await valueOf('YesNo', 'yes')];
		await makeAnItem('computer', 'Erika laptop', (data) => {
			const says = (section, said) => Object.assign(data[section][0].sub, Object.fromEntries(Object.entries(said).map(([key, values]) =>
				[key, values.map((value) => (typeof value === 'object' ? value : { value }))])));

			says('SectionGeneral', { Type: [type], Vendor: ['Acme'], Location: [String(office.id)], Description: ['On the desk.\nMind the lid.'] });
			says('SectionOwner', { OwnerOrganisation: [String(harbourline.id)], OwnerContact: [String(erika.id), String(max.id)] });
			says('SectionNetwork', { FQDN: ['one.example', 'two.example'], NIC: [{ value: 'eth0', sub: {
				IPoverDHCP: [{ value: yes }], IPAddress: [{ value: '192.0.2.7' }, { value: '192.0.2.8' }] } }] });
			says('SectionHardware', { HardDisk: [{ value: 'SSD', sub: { Capacity: [{ value: '512 GB' }] } }] });
			says('SectionWarranty', { WarrantyExpirationDate: ['2028-02-29'] });
		});`)

	expect := func(what string, want ...string) {
		t.Helper()

		if got := p.saidUnder(2); !slices.Equal(got, want) {
			t.Errorf("%s the laptop says\n%q\nwant\n%q", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Erika laptop")
	expect("in English", "Name: Erika laptop, Deployment state: Expired, Incident state: Incident",
		"General: Type: Laptop, Vendor: Acme, Location: Harbour office, Description: On the desk.\nMind the lid.",
		"Owner: Owner organisation: Harbourline, Owner contact: Erika Musterfrau / Max Muster",
		"Network: FQDN: one.example / two.example, Network interface: eth0 [IP over DHCP: Yes, IP address: 192.0.2.7 / 192.0.2.8]",
		"Hardware: Hard disk: SSD [Capacity: 512 GB]",
		"Warranty: Warranty expiration date: "+p.dayAsRead("2028-02-29")+", First usage date: "+p.dayAsRead("2026-11-21"))

	p.chooseLanguage("de")
	p.goToAddress("assets/2")
	p.waitEvaluates("the laptop in German", `document.querySelector('#table-asset-versions-2 dt:nth-child(1)')?.closest('dl').children[1].firstChild.textContent`, "Verwendungsstatus")
	expect("in German", "Name: Erika laptop, Verwendungsstatus: Abgelaufen, Vorfallsstatus: Störung",
		"Allgemeine Informationen: Typ: Laptop, Hersteller: Acme, Standort: Harbour office, Beschreibung: On the desk.\nMind the lid.",
		"Besitzerinformationen: Zugeordnete Organisation: Harbourline, Zugeordneter Kontakt: Erika Musterfrau / Max Muster",
		"Netzwerkinformationen: FQDN: one.example / two.example, Netzwerkschnittstelle: eth0 [IP via DHCP: Ja, IP-Adresse: 192.0.2.7 / 192.0.2.8]",
		"Hardware-Informationen: Festplatte: SSD [Kapazität: 512 GB]",
		"Garantieinformationen: Garantieende: 29.02.2028, Inbetriebnahme: 21.11.2026")

	p.run("the office it stands in", p.click(`#table-asset-versions-2 a.link`))
	p.waitForText("#asset-heading", "Harbour office")
	p.waitEvaluates("the office", screenAndAddress, "asset #assets/1")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitForText("#asset-heading", "Erika laptop")
	p.waitEvaluates("the laptop again", screenAndAddress, "asset #assets/2")
}

// Whoever may only read an asset is offered nothing that changes it, and is told so where an
// address asks for that. The right to change assets is no more than half of it: they are changed
// class by class, by whoever holds a role that maintains the class.
func TestAnAssetIsChangedByWhoeverMaintainsItsClass(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)

	// What the screen of an asset offers: the actions in its head and the form that links it.
	offered := func(id int, name string) []string {
		t.Helper()

		p.goToAddress(fmt.Sprintf("assets/%d", id))
		p.waitForText("#asset-heading", name)
		p.showTabOf("#asset-links")
		p.waitForText("#table-asset-link tbody", "Nothing linked yet.")

		var offers []string
		if p.visible("#asset-actions") {
			offers = p.actionsOffered("#asset-actions")
		}

		if p.visible("#form-asset-link") {
			offers = append(offers, "the form that links it")
		}

		return offers
	}
	refused := func(address, leads, words string) {
		t.Helper()

		p.run("nothing said yet", chromedp.Evaluate(`document.querySelector('#toast').textContent = ''`, nil))
		p.goToAddress(address)
		p.waitForText("#toast", words)
		p.waitEvaluates("where #"+address+" leads", screenAndAddress, leads)
	}

	everything := []string{"Edit", "Duplicate", "Edit links", "Delete", "the form that links it"}
	if got := offered(2, "Erika laptop"); !slices.Equal(got, everything) {
		t.Errorf("the administrator is offered %q at an asset, want %q", got, everything)
	}

	p.becomeKeeperOfThePlaces()

	if got := offered(1, "Harbour office"); !slices.Equal(got, everything) {
		t.Errorf("whoever maintains the locations is offered %q at one, want %q", got, everything)
	}

	if got := offered(2, "Erika laptop"); len(got) > 0 {
		t.Errorf("whoever only reads the computers is offered %q at one", got)
	}

	refused("assets/2/edit", "asset #assets/2", "You may read this asset, but not change it.")
	p.goToAddress("assets/new")
	p.waitForText("#asset-form-title", "Asset (Location)")

	if classes := p.text("#asset-class-list"); classes != "Location" {
		t.Errorf("whoever maintains the locations alone is offered the classes %q to add an asset of", classes)
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()
	p.becomeWorker()

	if got := offered(1, "Harbour office"); len(got) > 0 {
		t.Errorf("an agent who only reads the assets is offered %q at one", got)
	}

	refused("assets/1/edit", "asset #assets/1", "You may read this asset, but not change it.")
	refused("assets/new", "assets #assets", "You may not add an asset to any class.")
	refused("assets/1/copy", "assets #assets", "You may not add an asset to any class.")
}

// An asset goes from its own screen, with every version of it, once that was asked, and the
// reader is led to the list it is gone from - unless they went on before the answer came, who
// stay where they went.
func TestAnAssetIsDeletedFromItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `for (const name of ['Harbour office', 'Depot', 'Yard']) await makeAPlace(name);`)

	const sure = `.confirm-actions button.danger`

	p.goToAddress("assets/1")
	p.waitForText("#asset-heading", "Harbour office")
	p.run("delete it", p.click("#asset-delete"), chromedp.WaitVisible(".confirm-card", chromedp.ByQuery))

	if asked := p.text(".confirm-card"); !strings.Contains(asked, "A#00000001 Harbour office goes with every version of it.") {
		t.Errorf("deleting an asset asks %q", asked)
	}

	p.run("rather not", p.click(`.confirm-actions button.secondary`))
	p.waitGone(".confirm-overlay")

	if stands := p.text("#asset-heading"); stands != "A#00000001 – Harbour office" {
		t.Errorf("an asset nobody deleted after all is headed %q", stands)
	}

	p.run("delete it after all", p.click("#asset-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", "Asset deleted")
	p.waitEvaluates("where that leads", screenAndAddress, "assets #assets")
	p.waitEvaluates("what is left in the list", assetsListed, "Overview · 2 assets | #assets | Depot, Yard")
	p.waitEvaluates("what is left beside it", besideTheAssets,
		"*Overview 2 | All in use 2 | Building 0 | Computer 0 | Hardware 0 | Location 2 | Network 0 | Room 0 | Software 0")

	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Depot")
	p.holdTheAnswerTo("DELETE /cmdb/items/2")
	p.run("delete the depot", p.click("#asset-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.awaitTheHeldAnswer()
	p.goToAddress("assets/3")
	p.waitForText("#asset-heading", "Yard")
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Asset deleted")
	p.waitEvaluates("what is left after the depot", assetsListed, "Overview · 1 asset | #assets/3 | Yard")
	p.waitEvaluates("where the reader stays", screenAndAddress, "asset #assets/3")
}

// Every address the assets write can be typed, followed from elsewhere or come back to by a
// reload, and one that names nothing there is leads to the list. The class the form for another
// is asked for is said behind its address, and one there is none of is not.
func TestAnAssetsAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)

	var class map[string]string

	p.evalJSON(`JSON.stringify(Object.fromEntries(assetLists.classes.map(({ name, id }) => [name, String(id)])))`, &class)

	for _, c := range []struct{ address, leads, heading string }{
		{"assets/2", "asset #assets/2", "A#00000002 – Erika laptop"},
		{"assets/2/edit", "asset-form #assets/2/edit", "Asset (Erika laptop)"},
		{"assets/2/copy", "asset-form #assets/2/copy?class=" + class["computer"], "Asset (Computer)"},
		{"assets/2/copy?class=" + class["hardware"], "asset-form #assets/2/copy?class=" + class["hardware"], "Asset (Hardware)"},
		{"assets/new", "asset-form #assets/new?class=" + class["building"], "Asset (Building)"},
		{"assets/new?class=" + class["software"], "asset-form #assets/new?class=" + class["software"], "Asset (Software)"},
		{"assets/new?class=404", "asset-form #assets/new?class=" + class["building"], "Asset (Building)"},
		{"assets/404", "assets #assets", ""},
		{"assets/404/edit", "assets #assets", ""},
		{"assets/404/copy", "assets #assets", ""},
		{"assets/2/nonsense", "assets #assets", ""},
		{"assets/nonsense", "assets #assets", ""},
	} {
		for how, ask := range map[string]func(){
			"typed": func() { p.goToAddress(c.address) },
			"loaded": func() {
				p.run("stand on "+c.address, chromedp.Evaluate(
					"history.replaceState(null, '', "+jsString("#"+c.address)+")", nil))
				p.reload()
			},
		} {
			ask()
			p.waitEvaluates("#"+c.address+" "+how, screenAndAddress, c.leads)

			if view, _, _ := strings.Cut(c.leads, " "); c.heading != "" {
				p.waitEvaluates("what #"+c.address+" "+how+" is headed", `document.querySelector('#view-`+view+` h2[tabindex]').textContent`, c.heading)
			}
		}
	}

	p.goToAddress("assets/nonsense")
	p.waitForText("#toast", "There is nothing at this address.")
}

// The asset opened last is the one shown. An open answered later than the one after it drew
// itself over that one, and one answered once the reader had gone to another screen took them
// back; an asset that is gone by then is not told of to somebody reading another.
func TestTheAssetOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `for (const name of ['Alpha office', 'Beta office', 'Gamma office']) await makeAPlace(name);`)

	const shown = `[document.querySelector('.view:not([hidden])').id.slice(5), document.querySelector('#asset-heading').textContent,
		[...document.querySelectorAll('#table-asset-versions .fold-out dd')][0]?.textContent, location.hash].join(' ')`

	const beta = "asset A#00000002 – Beta office Beta office #assets/2"

	p.run("open the assets", p.openScreen("assets"))
	p.holdTheAnswerTo("/cmdb/items/1/versions")
	p.pressRowOf("#table-asset", "Alpha office")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-asset", "Beta office")
	p.waitEvaluates("Beta open", shown, beta)
	p.answerTheHeldRequest()
	p.waitEvaluates("Alpha pressed first, and answered last", shown, beta)

	p.run("back to the list", p.click("#asset-close"))
	p.holdTheAnswerTo("/cmdb/items/1/versions")
	p.pressRowOf("#table-asset", "Alpha office")
	p.awaitTheHeldRequest()
	p.run("on to the changes", p.openScreen("changes"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress, "changes #changes")

	p.run("the assets again", p.openScreen("assets"))
	p.waitForText("#table-asset tbody", "Gamma office")
	p.lose("/cmdb/items/3")
	p.holdTheAnswerTo("/cmdb/items/3/versions")
	p.pressRowOf("#table-asset", "Gamma office")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-asset", "Beta office")
	p.waitEvaluates("Beta open again", shown, beta)
	p.answerTheHeldRequest()
	p.waitEvaluates("Gamma, gone, pressed first and refused last", shown, beta)

	if p.visible(".toast-note.error") {
		t.Errorf("the reader has gone on to Beta, and Gamma's refusal is still said: %q", p.text(".toast-note.error"))
	}
}

// On a telephone an asset is read down: nothing on it is wider than the screen, each of its
// versions stands as its number and the arrow beside it with the rest beneath, and whatever can be
// pressed is large enough for a finger.
func TestOnATelephoneAnAssetIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.ReplaceAll(aLaptopChangedOnce, "Erika laptop", "The laptop on the desk behind the stairs of the "+strings.Repeat("Harbour", 9)))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "The laptop")
	p.waitShown("#table-asset-versions-3")

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, List                  int
		Version, Says, Created, Definition, Said place
	}

	p.evalJSON(`JSON.stringify((() => {
		const box = document.querySelector('#table-asset-versions').parentElement;
		const at = (node) => {
			const { left, right, top, bottom } = node.getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		const cell = (column) => at(box.querySelector('tbody [data-column="' + column + '"]'));
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, List: box.scrollWidth,
			Version: cell('version'), Says: cell('says'), Created: cell('created'), Definition: cell('definition'), Said: at(box.querySelector('.fold-out-sheet')) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.List > seen.Box {
		t.Errorf("a window %d pixels wide holds a page of %d, and the versions' box of %d a list of %d", seen.Window, seen.Page, seen.Box, seen.List)
	}

	if seen.Version.Left >= seen.Says.Left || seen.Says.Top >= seen.Version.Bottom || seen.Created.Top < seen.Version.Bottom ||
		seen.Definition.Top < seen.Created.Bottom || seen.Said.Top < seen.Definition.Bottom {
		t.Errorf("a version's number, its arrow, when it was made, its class's version and what it says stand at %+v, %+v, %+v, %+v and %+v",
			seen.Version, seen.Says, seen.Created, seen.Definition, seen.Said)
	}

	if small := p.tooSmallToPress("#view-asset"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "asset-phone.png")
}
