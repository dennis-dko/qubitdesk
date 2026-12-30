//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// beginAnAsset opens the form for another asset from the bar, and chooses its class.
func (p *page) beginAnAsset(class string) {
	p.t.Helper()

	p.run("open the assets", p.openScreen("assets"))
	p.run("a new asset", p.click("#create-here"), chromedp.WaitVisible("#form-asset", chromedp.ByID))
	p.chooseAssetClass(class)
}

// pressAssetClass presses one of the classes beside the form an asset is added with.
func (p *page) pressAssetClass(class string) {
	p.t.Helper()

	p.run("press "+class, chromedp.Evaluate(`[...document.querySelectorAll('#asset-class-list .lane-pick')]
		.find((pick) => pick.querySelector('.lane-name').textContent === `+jsString(class)+`).click()`, nil))
}

// chooseAssetClass presses one of them and waits until the form is for an asset of it.
func (p *page) chooseAssetClass(class string) {
	p.t.Helper()

	p.pressAssetClass(class)
	p.waitForText("#asset-form-title", "Asset ("+class+")")
}

// saveAsset writes the asset's name and its states where they are given, and sends the form.
func (p *page) saveAsset(name string) {
	p.t.Helper()

	p.run("save "+name, chromedp.Evaluate(`((name) => {
		const { elements } = document.querySelector('#form-asset');
		if (name) elements.name.value = name;
		for (const state of [elements.deploymentStateId, elements.incidentStateId]) if (!state.value) state.selectedIndex = 1;
	})(`+jsString(name)+`)`, nil), p.click("#asset-submit"))
}

// An asset is added of the class pressed beside the form, which the form is headed with and its
// address names. What is filled in goes along to another class as far as both ask alike, and what
// one of them alone asks for is there again for whoever comes back to it. A list narrowed to one
// class begins an asset of that class.
func TestAnAssetIsAddedOfTheClassChosenBesideTheForm(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the assets", p.openScreen("assets"))
	p.run("a new asset", p.click("#create-here"), chromedp.WaitVisible("#form-asset", chromedp.ByID))

	const (
		beside = `[...document.querySelectorAll('#asset-class-list > li')].filter((line) => line.checkVisibility()).map((line) =>
			(line.querySelector('[aria-current="true"]') ? '*' : '') + line.textContent).join(' ')`
		stands = `[document.querySelector('#asset-form-title').textContent, document.querySelector('#form-asset').elements.name.value,
			assetLists.classes.find(({ id }) => location.hash === '#assets/new?class=' + id)?.name].join(' | ')`
	)

	p.waitEvaluates("the form for the first class", stands, "Asset (Building) |  | building")
	p.waitEvaluates("where it is begun", `document.activeElement.name`, "name")
	p.waitEvaluates("the classes beside it", beside, "*Building Computer Hardware Location Network Room Software")
	p.searchFor(`#form-asset-class-narrow [name="q"]`, "N")
	p.waitEvaluates("the classes whose names say so", beside, "*Building Location Network")
	p.searchFor(`#form-asset-class-narrow [name="q"]`, "")
	p.waitEvaluates("every class again", beside, "*Building Computer Hardware Location Network Room Software")

	p.run("its name", chromedp.SendKeys(`#form-asset [name="name"]`, "Erika laptop", chromedp.ByQuery))
	p.chooseAssetClass("Computer")
	p.waitEvaluates("the form for a computer", stands, "Asset (Computer) | Erika laptop | computer")
	p.writeAttribute("Type", 0, "Laptop")
	p.writeAttribute("Vendor", 0, "Acme")
	p.writeAttribute("CPU", 0, "Eight cores")

	p.chooseAssetClass("Hardware")
	p.expectAssetFields("of a hardware,", "Type=–", "Vendor=Acme", "Model=", "Firmware version=")
	p.writeAttribute("Vendor", 0, "Globex")
	p.writeAttribute("FirmwareVersion", 0, "7.1")

	p.chooseAssetClass("Computer")
	p.expectAssetFields("of a computer again,", "Type=Laptop", "Vendor=Globex", "CPU=Eight cores", "RAM=")
	p.chooseAssetClass("Hardware")
	p.expectAssetFields("of a hardware again,", "Vendor=Globex", "Firmware version=7.1")
	p.waitEvaluates("the form once more", stands, "Asset (Hardware) | Erika laptop | hardware")
	p.chooseAssetClass("Computer")

	p.writeAttribute("FirstUsageDate", 0, "2026-11-21")
	p.saveAsset("")
	p.waitForText("#toast", "Asset added")
	p.waitEvaluates("where that leads", screenAndAddress, "asset #assets/1")

	if said := strings.Join(p.saidUnder(1), "; "); !strings.Contains(said, "General: Type: Laptop, Vendor: Globex; Hardware: CPU: Eight cores; Warranty") ||
		strings.Contains(said, "7.1") {
		t.Errorf("the asset was kept as %q", said)
	}

	p.run("back to the list", p.click("#asset-close"))
	p.waitForText("#table-asset tbody", "Erika laptop")
	p.waitEvaluates("what stands beside the list now", besideTheAssets,
		"*Overview 1 | All in use 1 | Building 0 | Computer 1 | Hardware 0 | Location 0 | Network 0 | Room 0 | Software 0")
	p.pickAssets("Software")
	p.waitForText("#table-asset tbody", "No assets.")
	p.run("another one", p.click("#create-here"))
	p.waitEvaluates("the form for the class the list shows", stands, "Asset (Software) |  | software")
}

// An asset is changed in a form that holds what it says now, of the class it is of for good, and
// is kept as its next version. Sent as it was, it is not, whatever the form offers beyond what
// the asset holds. The form gives its place to the asset, so that Back leads past it, and a save
// answered once the reader has gone on leaves them where they went.
func TestAnAssetIsChangedIntoItsNextVersion(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)
	p.run("open the assets", p.openScreen("assets"))
	p.pressRowOf("#table-asset", "Erika laptop")
	p.waitForText("#asset-heading", "Erika laptop")
	p.run("change it", p.click("#asset-edit"), chromedp.WaitVisible("#form-asset", chromedp.ByID))

	p.waitEvaluates("the form", `[document.querySelector('#asset-form-title').textContent, document.title, location.hash,
		document.querySelector('#asset-form-class input').value, document.querySelector('#asset-form-class input').disabled,
		document.querySelector('#asset-classes').checkVisibility(), document.activeElement.id].join(' | ')`,
		"Asset (Erika laptop) | Erika laptop – A#00000002 – QubitDesk | #assets/2/edit | Computer | true | false | asset-form-title")
	p.expectAssetFields("to change it,", "Type=–", "Vendor=Globex", "Model=")

	p.run("save it as it is", p.click("#asset-submit"))
	p.waitForText("#toast", "the version says what the asset says now")
	p.waitEvaluates("where that leaves the reader", screenAndAddress, "asset-form #assets/2/edit")

	p.writeAttribute("Vendor", 0, "Initech")
	p.saveAsset("Erika laptop, second hand")
	p.waitForText("#toast", "Kept as a new version")
	p.waitForText("#asset-heading", "A#00000002 – Erika laptop, second hand")
	p.waitEvaluates("where a save leads", screenAndAddress, "asset #assets/2")

	if said := p.saidUnder(4); !slices.Contains(said, "General: Vendor: Initech") {
		t.Errorf("the third version says %q", said)
	}

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "assets #assets")

	p.goToAddress("assets/2/edit")
	p.waitForText("#asset-form-title", "Asset (Erika laptop, second hand)")
	p.writeAttribute("Vendor", 0, "Umbrella")
	p.holdTheAnswerTo("POST /cmdb/items/2/versions")
	p.saveAsset("")
	p.awaitTheHeldAnswer()
	p.goToAddress("assets/1/edit")
	p.waitForText("#asset-form-title", "Asset (Harbour office)")
	p.run("begin to change the office", chromedp.SendKeys(`#form-asset [name="name"]`, " of ours", chromedp.ByQuery))
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Kept as a new version")
	p.waitEvaluates("where the reader stays, and what they began", screenAndAddress+` + ' ' + document.querySelector('#form-asset').elements.name.value`,
		"asset-form #assets/1/edit Harbour office of ours")

	// What was sent is no draft any more, which would take back what was changed since.
	p.makeThroughTheAPI(changeTheVendor + `await changeTheVendor(2, 'Hooli');`)
	p.goToAddress("assets/2/edit")
	p.waitForText("#asset-form-title", "Asset (Erika laptop, second hand)")
	p.expectAssetFields("once its change was kept and a colleague changed it again,", "Vendor=Hooli")
	p.writeAttribute("Vendor", 0, "Acme")
	p.saveAsset("")
	p.waitEvaluates("where a save leads from a form an address led to", screenAndAddress, "asset #assets/2")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads past that form", screenAndAddress, "asset-form #assets/1/edit")
}

// The form an asset is copied into holds its name, its states and what it says, and makes another
// of it - of its own class unless another is chosen. A state no longer offered is not brought
// along, or the copy could not be kept.
func TestAnAssetIsDuplicated(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce)
	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Erika laptop")
	p.run("duplicate it", p.click("#asset-copy"), chromedp.WaitVisible("#form-asset", chromedp.ByID))

	const holds = `(({ name, deploymentStateId, incidentStateId }) => [document.querySelector('#asset-form-title').textContent, name.value,
		...[deploymentStateId, incidentStateId].map((state) => state.selectedOptions[0].textContent)].join(' | '))(document.querySelector('#form-asset').elements)`

	p.waitEvaluates("the copy", holds, "Asset (Computer) | Erika laptop | Expired | Incident")
	p.expectAssetFields("of the copy,", "Vendor=Globex", "First usage date="+p.dayAsRead("2026-11-21"))
	p.writeAttribute("SerialNumber", 0, "SN-3")
	p.saveAsset("")
	p.waitForText("#toast", "Asset added")
	p.waitEvaluates("where that leads", screenAndAddress, "asset #assets/3")
	p.waitForText("#asset-versions summary", "Version overview (1)")

	if said := p.saidUnder(4); !slices.Contains(said, "General: Vendor: Globex") || !slices.Contains(said, "Hardware: Serial number: SN-3") {
		t.Errorf("the copy says %q", said)
	}

	p.makeThroughTheAPI(`const expired = (await api('/general-catalog?class=ITSM::ConfigItem::DeploymentState')).items.find((state) => state.name === 'expired');
		await api('/general-catalog/' + expired.id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`)
	p.goToAddress("assets/2/copy")
	p.waitEvaluates("a copy of one in a state no longer offered", holds, "Asset (Computer) | Erika laptop | – | Incident")
}

// What was begun in the asset's form outlasts a reload and a look at something else, each for the
// asset it was begun for: every field that was added and none that was taken away, whom a search
// had found, and the class it was begun of. Cancel gives it up.
func TestWhatWasBegunOfAnAssetOutlastsAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `await makeAPlace('Harbour office'); await send('/contacts', { name: 'Erika Musterfrau' });`)

	p.beginAnAsset("Computer")
	p.run("its name", chromedp.SendKeys(`#form-asset [name="name"]`, "Erika laptop", chromedp.ByQuery))
	for i, name := range []string{"one.example", "rather.not", "two.example"} {
		if i > 0 {
			p.pressInTheAssetForm("Add: FQDN")
		}

		p.writeAttribute("FQDN", i, name)
	}

	p.searchFor(`#form-asset [data-key="OwnerContact"] input[type="search"]`, "Erika")
	p.waitForText(`#form-asset [data-key="OwnerContact"] select`, "Erika Musterfrau")
	p.writeAttribute("OwnerContact", 0, "Erika Musterfrau")
	p.writeAttribute("FirstUsageDate", 0, "2026-11-21")
	p.pressInTheAssetForm("Remove: FQDN 2")

	begun := func(when string) {
		t.Helper()

		p.waitEvaluates("the name begun, "+when, `document.querySelector('#asset-form-title').textContent + ' ' + document.querySelector('#form-asset').elements.name.value`,
			"Asset (Computer) Erika laptop")
		p.expectAssetFields(when, "Owner contact=Erika Musterfrau", "FQDN 1=one.example", "FQDN 2=two.example", "First usage date="+p.dayAsRead("2026-11-21"))
	}

	begun("as it was written,")
	p.reload()
	begun("after a reload,")

	p.goToAddress("assets/1/edit")
	p.waitForText("#asset-form-title", "Asset (Harbour office)")
	p.expectAssetFields("of the office,", "GLN=", "Street=", "City=")
	p.writeAttribute("City", 0, "Kiel")
	p.reload()
	p.waitForText("#asset-form-title", "Asset (Harbour office)")
	p.expectAssetFields("of the office after a reload,", "City=Kiel")

	p.goToAddress("assets/new")
	begun("once somebody comes back to it,")
	p.goToAddress("assets/new?class=0")
	begun("once somebody comes back to it with a class there is none of,")

	p.run("give it up", p.click("#asset-cancel"))
	p.waitEvaluates("where that leads", `document.querySelector('.view:not([hidden])').id`, "view-assets")
	p.beginAnAsset("Computer")
	p.waitEvaluates("a new one", `document.querySelector('#form-asset').elements.name.value`, "")
	p.expectAssetFields("of a new one,", "Owner contact=–", "FQDN=", "First usage date=")

	p.goToAddress("assets/1/edit")
	p.waitForText("#asset-form-title", "Asset (Harbour office)")
	p.expectAssetFields("of the office, which nobody gave up,", "City=Kiel")
}

// Whom an asset names is looked for among those still offered: the server refuses anybody else to an
// asset that does not name them already, so the form finds nobody it could not be sent with.
func TestAnAssetsFormFindsNoCustomerNoLongerOffered(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`for (const [name, valid] of [['Erika Musterfrau', true], ['Erika Vormals', false]]) {
		await send('/contacts', { name, valid });
		await send('/organisations', { name: name + ' & Co', valid });
	}`)
	p.beginAnAsset("Computer")

	for key, found := range map[string]string{"OwnerContact": "–, Erika Musterfrau", "OwnerOrganisation": "–, Erika Musterfrau & Co"} {
		p.searchFor(`#form-asset [data-key="`+key+`"] input[type="search"]`, "Erika")
		p.waitEvaluates("who can be chosen as "+key, `[...document.querySelector('#form-asset [data-key="`+key+`"] select').options]
			.map((option) => option.textContent).join(', ')`, found)
	}
}

// The form speaks the language chosen while it is begun: its heading, the states and values to
// choose from, and what adds a field or takes one away - with everything filled in as it was.
func TestAnAssetsFormSpeaksTheLanguageChosenWhileItIsBegun(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.beginAnAsset("Computer")
	p.run("its name", chromedp.SendKeys(`#form-asset [name="name"]`, "Erika laptop", chromedp.ByQuery))
	p.pressInTheAssetForm("Add: RAM")
	p.writeAttribute("RAM", 1, "16 GB")
	p.writeAttribute("FirstUsageDate", 0, "2026-11-21")
	p.pressInTheAssetForm("Add: Network interface")
	p.writeAttribute("IPoverDHCP", 0, "Yes")

	const says = `[document.querySelector('#asset-form-title').textContent, document.querySelector('#form-asset').elements.name.value,
		document.querySelector('#form-asset [name="deploymentStateId"]').options[1].textContent, document.querySelector('#asset-class-list').textContent,
		...[...document.querySelectorAll('#form-asset [data-key="RAM"] button')].filter((button) => !button.hidden).map((button) => button.getAttribute('aria-label'))].join(' | ')`

	p.waitEvaluates("the form in English", says,
		"Asset (Computer) | Erika laptop | Expired | BuildingComputerHardwareLocationNetworkRoomSoftware | Remove: RAM 1 | Remove: RAM 2 | Add: RAM")
	p.chooseLanguage("de")

	const german = "Asset (Computer) | Erika laptop | Abgelaufen | ComputerGebäudeHardwareNetzwerkRaumSoftwareStandort | Entfernen: RAM 1 | Entfernen: RAM 2 | Hinzufügen: RAM"

	p.waitEvaluates("the form in German, while it is not on screen", says, german)
	p.goToAddress("assets/new")
	p.waitEvaluates("the form in German", says, german)
	p.expectAssetFields("in German", "IP via DHCP=Ja", "RAM 1=", "RAM 2=16 GB", "Inbetriebnahme=21.11.2026")
}

// The class chosen last is the one a new asset is of. A class whose fields came later than those
// of the one chosen after it drew them under the other one's name, and into a form put away - the
// class that stood there already among those chosen, which asks for nothing anew.
func TestTheClassChosenLastIsTheOneANewAssetIsOf(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.beginAnAsset("Location")

	var ids map[string]int

	p.evalJSON(`JSON.stringify(Object.fromEntries(assetLists.classes.map(({ name, id }) => [name, id])))`, &ids)

	const stands = `document.querySelector('#asset-form-title').textContent + ' ' + document.querySelectorAll('#form-asset [data-key="GLN"], #form-asset [data-key="SectionSoftware"], #form-asset [data-key="NIC"]').length`

	p.holdTheAnswerTo("Computer%3A%3AType")
	p.pressAssetClass("Computer")
	p.awaitTheHeldRequest()
	p.pressAssetClass("Location")
	p.answerTheHeldRequest()
	p.waitEvaluates("the location pressed after the computer", stands, "Asset (Location) 1")

	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/classes/%d/definitions", ids["computer"]))
	p.pressAssetClass("Computer")
	p.awaitTheHeldRequest()
	p.chooseAssetClass("Hardware")
	p.answerTheHeldRequest()
	p.waitEvaluates("the hardware chosen after the computer", stands, "Asset (Hardware) 1")

	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/classes/%d/definitions", ids["software"]))
	p.pressAssetClass("Software")
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#asset-cancel"))
	p.waitEvaluates("the list", `document.querySelector('.view:not([hidden])').id`, "view-assets")
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("a form put away before its class came", `document.querySelector('.view:not([hidden])').id + ' ' + document.querySelectorAll('#form-asset [data-key]').length`,
		"view-assets 0")
}

// On a telephone the classes stand folded over the form, and fold away again from it once one is
// pressed. Nothing on it is wider than the screen, however deep its attributes stand, and whatever
// can be pressed is large enough for a finger.
func TestOnATelephoneAnAssetIsFilledInUnderItsClasses(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("assets/new")
	p.waitForText("#asset-form-title", "Asset (Building)")

	const stands = `[document.querySelector('#asset-class-card').open, document.querySelector('#asset-form-title').textContent, document.activeElement.id].join(' ')`

	p.run("unfold the classes", p.click("#asset-class-card > summary"), chromedp.WaitVisible("#asset-class-list", chromedp.ByID))
	p.run("a computer", p.click("#asset-class-list li:nth-child(2) .lane-pick"))
	p.waitEvaluates("the form for it", stands, "false Asset (Computer) asset-form-title")

	for _, more := range []string{"Add: Network interface", "Add: IP address", "Add: Network", "Add: Description", "Add: RAM", "Add: Installed software"} {
		p.pressInTheAssetForm(more)
	}

	var width struct{ Window, Page int }

	p.evalJSON(`JSON.stringify({ window: document.documentElement.clientWidth, page: document.documentElement.scrollWidth })`, &width)

	if width.Page > width.Window {
		t.Errorf("a window %d pixels wide holds a page of %d", width.Window, width.Page)
	}

	if small := p.tooSmallToPress("#view-asset-form"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "assetform-phone.png")
}
