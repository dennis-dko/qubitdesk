//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// theHarboursAssets makes six assets: a laptop and a printer that work, a server that is broken,
// an office warned of, a server broken as well and past its use, and an office past its use.
const theHarboursAssets = makeAPlace + `
	const stateCalled = async (list, name) => (await api('/general-catalog?class=' + list)).items.find((entry) => entry.name === name).id;
	const makeOneThatIs = async (deployment, incident, kind, name, say) => {
		const { id, version } = await makeAnItem(kind, name, say);
		await send('/cmdb/items/' + id + '/versions', { name, data: version.data,
			deploymentStateId: await stateCalled('ITSM::ConfigItem::DeploymentState', deployment),
			incidentStateId: await stateCalled('ITSM::Core::IncidentState', incident) });
	};
	await makeOneThatIs('production', 'operational', 'computer', 'Erika laptop', (data) => { data.SectionGeneral[0].sub.Vendor = [{ value: 'Acme' }]; });
	await makeOneThatIs('production', 'incident', 'computer', 'Web server');
	await makeOneThatIs('retired', 'incident', 'computer', 'Old server');
	await makeOneThatIs('planned', 'warning', 'location', 'Harbour office');
	await makeOneThatIs('maintenance', 'operational', 'hardware', 'Printer');
	await makeOneThatIs('inactive', 'operational', 'location', 'Harbour shed');
`

// assetSearch is the box over the assets that looks for words.
const assetSearch = `#form-asset-search [name="q"]`

// assetsListed reads what the list of assets says it shows, its address with the class and the
// states by their names, and the assets by theirs - or why there are none.
const assetsListed = `[document.querySelector('#asset-list-card .list-said > p').textContent,
	location.hash.replace(/(class|deploymentState|incidentState)=(\d+)/g, (said, name, id) => name + '=' +
		{ class: assetLists.classes, deploymentState: assetLists.deployment, incidentState: assetLists.incident }[name]
			.find((entry) => entry.id === Number(id))?.name),
	[...document.querySelectorAll('#table-asset tbody tr:not(.fold-out)')].map((row) => (cellsOf(row)[1] ?? row).textContent).join(', '),
].join(' | ')`

// besideTheAssets is what stands beside the list to be picked, with how many assets stand in each.
var besideTheAssets = besideTheList("#asset-picks")

// pickAssets picks one of the lines beside the list of assets.
func (p *page) pickAssets(name string) {
	p.t.Helper()

	p.pickBeside("#asset-picks", name)
}

// The list opens on the assets somebody has to see to: those with a warning or an incident that
// are still in use, whatever their class. Beside it stands how many those are, how many are in use
// at all, and how many of each class; one past its use is counted nowhere. An asset is told on one
// line, a state by its icon and its word.
func TestTheAssetsOpenOnWhatHasToBeSeenTo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("an inventory with nothing in it", assetsListed, "Overview · 0 assets | #assets | No asset has a warning or an incident.")
	p.waitEvaluates("what stands beside it", besideTheAssets,
		"*Overview 0 | All in use 0 | Building 0 | Computer 0 | Hardware 0 | Location 0 | Network 0 | Room 0 | Software 0")

	p.makeThroughTheAPI(theHarboursAssets)
	p.waitEvaluates("what has to be seen to", assetsListed, "Overview · 2 assets | #assets | Harbour office, Web server")
	p.waitEvaluates("what stands beside it now", besideTheAssets,
		"*Overview 2 | All in use 4 | Building 0 | Computer 2 | Hardware 1 | Location 1 | Network 0 | Room 0 | Software 0")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Assets: Overview – QubitDesk")

	var told struct {
		When           string
		Headings, Line []string
		Signs          int
	}

	p.awaitJSON(`(async () => {
		const [line] = document.querySelector('#table-asset').tBodies[0].rows;
		const said = (row) => cellsOf(row).map((cell) => shownText(cell).trim());

		return { When: fmtRecently((await api('/cmdb/items/4')).changedAt), Headings: said(document.querySelector('#table-asset thead tr')),
			Line: said(line).slice(0, 7), Signs: line.querySelectorAll('td > .sign').length };
	})()`, &told)

	headings := []string{"A#", "Name", "Deployment state", "Incident state", "Class", "Changed", "Changed by", "What it says"}
	if !slices.Equal(told.Headings, headings) {
		t.Errorf("the assets are listed under %q, want %q", told.Headings, headings)
	}

	line := []string{"00000004", "Harbour office", "Planned", "Warning", "Location", told.When, "System Administrator"}
	if !slices.Equal(told.Line, line) || told.Signs != 3 {
		t.Errorf("an asset is told as %q with %d icons, want %q with 3", told.Line, told.Signs, line)
	}

	p.chooseLanguage("de")
	p.goToAddress("assets")
	p.waitEvaluates("the same in German", assetsListed, "Übersicht · 2 Assets | #assets | Harbour office, Web server")
	p.waitEvaluates("what stands beside it in German", besideTheAssets,
		"*Übersicht 2 | Alle in Gebrauch 4 | Computer 2 | Gebäude 0 | Hardware 1 | Netzwerk 0 | Raum 0 | Software 0 | Standort 1")
}

// What is picked beside the list is what it shows: marked there, said over the list and on the
// browser's tab, and in the address, so that a reload and the way back from an asset lead to the
// same list. An address may ask for whatever the listing knows; what it does not know is left out,
// and what it refuses opens the list as it always opens.
func TestAssetsAreListedByWhatIsPickedBesideThem(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))

	const computers = "Computer · 2 assets | #assets?class=computer&inUse=true | Erika laptop, Web server"

	p.pickAssets("Computer")
	p.waitEvaluates("the computers", assetsListed, computers)
	p.waitEvaluates("the computers, marked", `document.querySelector('#asset-picks [aria-current="true"] .lane-name').textContent`, "Computer")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Assets: Computer – QubitDesk")

	p.pressRowOf("#table-asset", "Erika laptop")
	p.waitForText("#asset-heading", "Erika laptop")
	p.run("back to the list", p.click("#asset-close"))
	p.waitEvaluates("the computers, come back to", assetsListed, computers)
	p.reload()
	p.waitEvaluates("the computers, once the page was loaded again", assetsListed, computers)

	p.pickAssets("All in use")
	p.waitEvaluates("every asset in use", assetsListed, "All in use · 4 assets | #assets?inUse=true | Erika laptop, Harbour office, Printer, Web server")
	p.pickAssets("Network")
	p.waitEvaluates("a class with nothing in it", assetsListed, "Network · 0 assets | #assets?class=network&inUse=true | No assets.")
	p.pickAssets("Overview")
	p.waitEvaluates("what has to be seen to", assetsListed, "Overview · 2 assets | #assets | Harbour office, Web server")

	p.goToAddress("assets?critical=true&colour=red")
	p.waitEvaluates("what is critical, past its use or not", assetsListed,
		"Search result · with a warning or an incident · 3 assets | #assets?critical=true | Harbour office, Old server, Web server")
	p.waitEvaluates("what stands paler, because it is past its use", `(() => {
		const pale = getComputedStyle(document.querySelector('#asset-list-card .list-said > p')).color;

		return [...document.querySelectorAll('#table-asset tbody tr')].filter((row) => getComputedStyle(cellsOf(row)[0]).color === pale)
			.map((row) => cellsOf(row)[1].textContent).join(', ');
	})()`, "Old server")
	p.run("the computers that are critical", chromedp.Evaluate(
		`location.hash = 'assets?class=' + assetLists.classes.find((entry) => entry.name === 'computer').id + '&critical=true'`, nil))
	p.waitEvaluates("what is critical in a class", assetsListed,
		"Search result · Computer · with a warning or an incident · 2 assets | #assets?class=computer&critical=true | Old server, Web server")
	p.goToAddress("assets?contact=1")
	p.waitEvaluates("what names a contact", assetsListed, "Search result · 0 assets | #assets?contact=1 | No assets.")
	p.waitEvaluates("nothing marked for what no line stands for", `String(document.querySelectorAll('#asset-picks [aria-current="true"]').length)`, "0")
	p.goToAddress("assets?contact=nobody")
	p.waitForText("#toast", "ontact")
	p.waitEvaluates("the list as it opens, for an address it cannot answer", assetsListed,
		"Overview · 2 assets | #assets | Harbour office, Web server")
	p.waitEvaluates("what the charts count by then", `document.querySelector('#asset-class-chart .chart-total').textContent`, "4 in 3 classes")
}

// Words are looked for in the class that is picked, which the list says and offers to widen, and
// otherwise in every one: in a name or a number, wherever each stands, an asset past its use among
// them, because whoever looks for one has it in hand. Without words what was picked is back.
func TestAnAssetIsLookedForInTheClassPicked(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("Computer")

	const marked = `document.querySelector('#asset-picks [aria-current="true"] .lane-name')?.textContent ?? 'none'`

	p.submitSearch(assetSearch, "server")
	p.waitEvaluates("the servers among the computers", assetsListed,
		"Search result · Computer · 2 assets | #assets?class=computer&q=server | Old server, Web server")
	p.waitEvaluates("where they were looked for", marked, "Computer")
	p.searchFor(assetSearch, "")
	p.waitEvaluates("the computers again", assetsListed, "Computer · 2 assets | #assets?class=computer&inUse=true | Erika laptop, Web server")

	p.submitSearch(assetSearch, "shed harbour")
	p.waitEvaluates("a shed among the computers", assetsListed,
		"Search result · Computer · 0 assets | #assets?class=computer&q=shed+harbour | No assets.")
	p.run("look in every class", p.click("#asset-list-card [data-wider]"))
	p.waitEvaluates("a shed in every class", assetsListed, "Search result · 1 asset | #assets?q=shed+harbour | Harbour shed")
	p.waitEvaluates("nothing marked for every class", marked, "none")
	p.waitGone("#asset-list-card [data-wider]")

	if on := p.whereFocusIs("#asset-list-title"); on != "#asset-list-title" {
		t.Errorf("once the button that was pressed is gone the focus is on %s, want it on the list's heading", on)
	}

	p.submitSearch(assetSearch, "A#00000005")
	p.waitEvaluates("a number as the screen writes it", assetsListed, "Search result · 1 asset | #assets?q=A%2300000005 | Printer")
	p.reload()
	p.waitEvaluates("the box, once the page was loaded again", `document.querySelector('`+assetSearch+`').value`, "A#00000005")
	p.searchFor(assetSearch, "")
	p.waitEvaluates("the list as it opens", assetsListed, "Overview · 2 assets | #assets | Harbour office, Web server")
}

// The headings sort the list on the server, whatever it shows, and the address says so.
func TestTheAssetsAreSortedByTheirHeadings(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("All in use")

	sortedBy := func(column string, want string) {
		t.Helper()

		p.run("sort by the "+column, p.click(`#table-asset th[data-sort="`+column+`"] button`))
		p.waitEvaluates("sorted by the "+column, assetsListed, want)
	}

	sortedBy("class", "All in use · 4 assets | #assets?inUse=true&sort=class&order=asc | Erika laptop, Web server, Printer, Harbour office")
	sortedBy("class", "All in use · 4 assets | #assets?inUse=true&sort=class&order=desc | Harbour office, Printer, Erika laptop, Web server")
	p.reload()
	p.waitEvaluates("the order, once the page was loaded again", assetsListed,
		"All in use · 4 assets | #assets?inUse=true&sort=class&order=desc | Harbour office, Printer, Erika laptop, Web server")
	p.waitEvaluates("the heading that stands for it", `document.querySelector('#table-asset th[aria-sort="descending"]')?.dataset.sort`, "class")

	p.pickAssets("Computer")
	p.waitEvaluates("the order, whatever is picked", assetsListed,
		"Computer · 2 assets | #assets?class=computer&inUse=true&sort=class&order=desc | Erika laptop, Web server")

	for _, column := range []string{"number", "name", "deploymentState", "incidentState", "changed", "changedBy"} {
		sortedBy(column, "Computer · 2 assets | #assets?class=computer&inUse=true&sort="+column+"&order=asc | "+
			map[bool]string{true: "Web server, Erika laptop", false: "Erika laptop, Web server"}[column == "incidentState"])
	}

	// Everything there is is asked for with nothing but an order, which its address therefore
	// says even once no heading stands for one, or a reload would open on the overview.
	const everything = "Erika laptop, Harbour office, Harbour shed, Old server, Printer, Web server"

	p.goToAddress("assets?sort=name")
	p.waitEvaluates("everything there is", assetsListed, "Search result · 6 assets | #assets?sort=name&order=asc | "+everything)
	sortedBy("name", "Search result · 6 assets | #assets?sort=name&order=desc | Web server, Printer, Old server, Harbour shed, Harbour office, Erika laptop")
	sortedBy("name", "Search result · 6 assets | #assets?sort=name | "+everything)
}

// Every attribute of an asset folds out under its line, by the arrow at the line's end, and stays
// there as the list is asked for something else that holds the asset.
func TestWhatAnAssetHoldsFoldsOutUnderItsLine(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("Computer")
	p.waitForText("#table-asset tbody", "Erika laptop")

	p.run("fold out what the laptop holds", p.click(`#table-asset [data-fold-out="1"]`))
	p.waitShown("#table-asset-1")

	if said := strings.Join(p.sheetSays("#table-asset-1"), "; "); !strings.Contains(said, "General: Vendor: Acme") {
		t.Errorf("under the laptop's line stands %q", said)
	}

	if view := p.currentView(); view != "assets" {
		t.Errorf("pressing the arrow led to %q", view)
	}

	p.pickAssets("All in use")
	p.waitEvaluates("under its line still", `cellsOf(document.querySelector('#table-asset-1')?.previousElementSibling ?? {})[1]?.textContent ?? 'gone'`, "Erika laptop")
	p.run("fold it away", p.click(`#table-asset [data-fold-out="1"]`))
	p.waitGone("#table-asset-1")
}

// Both the list and what stands beside it are drawn anew whenever everything is read again, and
// whoever stands on a line of either with the keyboard stays on it.
func TestTheFocusStaysOnAnAssetsLineAsEverythingIsReadAgain(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.waitForText("#table-asset tbody", "Web server")

	for on, line := range map[string]string{
		"Computer":   `[...document.querySelectorAll('#asset-picks .lane-pick')].find((pick) => pick.textContent.startsWith('Computer'))`,
		"Web server": `[...document.querySelectorAll('#table-asset tbody a')].find((link) => link.textContent === 'Web server')`,
	} {
		var stayed string

		p.awaitJSON(`(async () => {
			const line = `+line+`;
			line.focus();
			await refreshAll();
			const { activeElement } = document;

			return (line.isConnected ? 'not drawn anew, ' : '') + (activeElement.querySelector('.lane-name') ?? activeElement).textContent;
		})()`, &stayed)

		if stayed != on {
			t.Errorf("once everything was read again the focus that was on %q is on %.80q", on, stayed)
		}
	}
}

// An asset a colleague deleted meanwhile is told of as its line is pressed, and is gone from the
// list and from what is counted beside it by then.
func TestAnAssetDeletedMeanwhileLeavesTheListAsItIsPressed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.waitForText("#table-asset tbody", "Web server")
	p.awaitJSON(`api('/cmdb/items?q=web').then(({ items }) => api('/cmdb/items/' + items[0].id, { method: 'DELETE' }))`, nil)
	p.pressRowOf("#table-asset", "Web server")
	p.waitForText("#toast", "not found")
	p.waitEvaluates("what is left in the list", assetsListed, "Overview · 1 asset | #assets | Harbour office")
	p.waitEvaluates("what is left beside it", besideTheAssets,
		"*Overview 1 | All in use 3 | Building 0 | Computer 1 | Hardware 1 | Location 1 | Network 0 | Room 0 | Software 0")
	p.waitEvaluates("where the reader stays", screenAndAddress, "assets #assets")
}

// Assets are ticked to be deleted together or saved as a file. Somebody who keeps the places and only
// reads the computers deletes the place alone of the two they ticked, and what is counted beside the
// list goes with it.
func TestTheAssetsTickedAreDeletedWhereTheirReaderKeepsTheirClass(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.becomeKeeperOfThePlaces()
	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("All in use")
	p.waitForText("#table-asset tbody", "Erika laptop")

	const (
		offered = `[...document.querySelectorAll('#asset-list-card .bulk-bar.shown :is(.bulk-count, [data-for-ticked])')]
			.filter((part) => part.checkVisibility()).map((part) => part.textContent).join(' | ')`
		sure = `.confirm-actions button.danger`
	)

	tick := func(name string) {
		p.run("tick "+name, chromedp.Evaluate(`[...document.querySelectorAll('#table-asset tbody tr')]
			.find((row) => row.textContent.includes('`+name+`')).querySelector('.row-pick').click()`, nil))
	}

	tick("Erika laptop")
	p.waitEvaluates("what a computer they only read is for", offered, "1 selected | CSV export")
	tick("Harbour office")
	p.waitEvaluates("what the two are for", offered, "2 selected | Bulk action (1) | CSV export | Delete selected (1)")
	p.run("delete what can be", p.click(`#asset-list-card .bulk-bar.shown [data-for-ticked="delete"]`), chromedp.WaitVisible(sure, chromedp.ByQuery))

	if asked := p.text(".confirm-card .minus"); asked != "A#00000004 – Harbour office" {
		t.Errorf("asked to delete two assets of which one can be, the question is about %q", asked)
	}

	p.run("yes", p.click(sure))
	p.waitForText("#toast", "Assets deleted: 1")
	p.waitEvaluates("what is left", assetsListed, "All in use · 2 assets | #assets?inUse=true | Erika laptop, Web server")
	p.waitEvaluates("what is left beside it", besideTheAssets, "Overview 1 | *All in use 2 | Computer 2 | Location 0")
}

// Beside the list stand the classes its reader reaches, with what is in use of each: one no longer
// offered for as long as an asset of it is in use, and none of another. The words typed over them
// leave those that say so.
func TestTheClassesBesideTheAssetsAreThoseTheirReaderReaches(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets + `
		for (const name of ['hardware', 'network']) {
			await api('/general-catalog/' + classes.find((entry) => entry.name === name).id, { method: 'PUT', body: JSON.stringify({ valid: false }) });
		}`)
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("a class with an asset and one without, neither offered any more", besideTheAssets,
		"*Overview 2 | All in use 4 | Building 0 | Computer 2 | Hardware 1 | Location 1 | Room 0 | Software 0")

	p.searchFor(`#form-asset-explorer [name="q"]`, "wAr")
	p.waitEvaluates("those that say the words", besideTheAssets, "Hardware 1 | Software 0")

	var again string

	p.awaitJSON(`(async () => {
		const line = document.querySelector('#asset-picks li');
		await refreshAll();
		return (line.isConnected ? 'not drawn anew, ' : '') + `+besideTheAssets+`;
	})()`, &again)

	if again != "Hardware 1 | Software 0" {
		t.Errorf("once everything was read again the classes that say the words are %q", again)
	}

	p.pickAssets("Hardware")
	p.waitEvaluates("the hardware", assetsListed, "Hardware · 1 asset | #assets?class=hardware&inUse=true | Printer")

	// And whoever signs in next finds nothing of what was asked for here.
	p.becomeKeeperOfThePlaces()
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("the classes a keeper of places reads", besideTheAssets, "*Overview 2 | All in use 3 | Computer 2 | Location 1")
	p.waitEvaluates("what their list opens on", assetsListed, "Overview · 2 assets | #assets | Harbour office, Web server")
	p.pickAssets("All in use")
	p.waitEvaluates("the assets they read", assetsListed, "All in use · 3 assets | #assets?inUse=true | Erika laptop, Harbour office, Web server")
}

// On a telephone the classes start folded away over the list, and fold away again once one was
// picked, its assets in sight and the focus on their heading for whoever picked it from the
// keyboard. An asset is read down there: its number and its arrow on a line, its name whole under
// them and the rest beneath, nothing past the edge and nothing too small for a finger.
func TestOnATelephoneAClassPickedLeadsToItsAssets(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const name = "The laptop on the desk behind the stairs of the second floor at the harbour"

	p.makeThroughTheAPI(strings.ReplaceAll(theHarboursAssets, "Erika laptop", name))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the assets", chromedp.Evaluate(`switchView('assets')`, nil))
	p.waitForText("#table-asset tbody", "Web server")

	const unfolded = `String(document.querySelector('#asset-explorer').open)`

	p.waitEvaluates("the classes folded away", unfolded, "false")
	p.run("unfold them", p.click("#asset-explorer > summary"))

	if small := p.tooSmallToPress("#view-assets"); len(small) > 0 {
		t.Errorf("around the assets these are too small to press with a thumb: %v", small)
	}

	p.run("pick the computers from the keyboard", chromedp.Focus(`#asset-picks li:nth-child(4) .lane-pick`, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitForText("#asset-list-card .list-said", "Computer · 2 assets")
	p.waitEvaluates("folded away again", unfolded, "false")

	const inSight = `(() => {
		const top = document.querySelector('#asset-list-card').getBoundingClientRect().top;
		return top >= 0 && top < innerHeight / 3 ? 'yes' : 'from ' + Math.round(top);
	})()`

	p.waitEvaluates("the list in sight", inSight, "yes")

	if on := p.whereFocusIs("#asset-list-title"); on != "#asset-list-title" {
		t.Errorf("the focus is on %s; want it on the heading of the assets", on)
	}

	var from string

	p.run("back up to the search", chromedp.Evaluate(`window.scrollTo({ top: 0, behavior: 'instant' })`, nil), chromedp.Evaluate(inSight, &from))

	if from == "yes" {
		t.Error("from the top of the screen the list is in sight already, so nothing is seen of what brings it there")
	}

	p.run("look for the server", chromedp.SendKeys(assetSearch, "server"+kb.Enter, chromedp.ByQuery))
	p.waitForText("#asset-list-card .list-said", "Search result · Computer · 2 assets")
	p.waitEvaluates("what was found in sight", inSight, "yes")

	p.run("back up to the search", chromedp.Evaluate(`window.scrollTo({ top: 0, behavior: 'instant' })`, nil))
	p.searchFor(assetSearch, "")
	p.waitEvaluates("the computers, once the box was emptied", `document.querySelector('#asset-list-card .list-said > p').textContent`, "Computer · 2 assets")
	p.waitEvaluates("whoever emptied it, still at the box", inSight, from)

	type cell struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, Table int
		Rows                     []map[string]cell
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-asset');
		const box = table.closest('.table-wrap');

		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, Table: box.scrollWidth,
			Rows: [...table.tBodies[0].rows].map((row) => Object.fromEntries([...row.cells].map((cell) => {
				const at = cell.getBoundingClientRect();

				return [cell.dataset.column, { Left: Math.floor(at.left), Right: Math.ceil(at.right), Top: Math.round(at.top), Bottom: Math.round(at.bottom) }];
			}))) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.Table > seen.Box+1 {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and the list %d in a box of %d", seen.Window, seen.Page, seen.Table, seen.Box)
	}

	if len(seen.Rows) != 2 {
		t.Fatalf("%d assets are read down; want the one with the long name and the one with the short", len(seen.Rows))
	}

	for i, cells := range seen.Rows {
		number, says, named, state := cells["number"], cells["says"], cells["name"], cells["deploymentState"]
		if says.Top >= number.Bottom || named.Top < number.Bottom || named.Right-named.Left < seen.Box*3/4 || state.Top < named.Bottom {
			t.Errorf("the number, the arrow, the name and the state of asset %d stand at %+v, %+v, %+v and %+v; want the first two "+
				"on a line and the others under it, each on its own", i+1, number, says, named, state)
		}
	}

	p.saveShot(t, "assetlist-phone.png")
}
