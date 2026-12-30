//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// theHarboursChanges makes four changes: one in progress that its reader manages, planned by two
// work orders of which one is theirs to do; one that says nothing but its title; one rejected; and
// one waiting for approval that they build, whose work order for them is off.
const theHarboursChanges = aValueOf + `
	const moveOn = async (path, list, name) => api(path, { method: 'PUT', body: JSON.stringify({ stateId: await aValueOf(list, name) }) });
	const { id: swap } = await send('/changes', { title: 'Replace the core switch', description: 'Rack 4, at the top.\nAt night.',
		justification: 'It is out of support.', categoryId: await aValueOf('Category', '4-high'), impactId: await aValueOf('Impact', '4-high'),
		managerId: me.user.id, requestedAt: '2031-03-04T08:00:00Z' });
	await send('/changes/' + swap + '/work-orders', { title: 'Rack the new one', agentId: me.user.id,
		plannedStartAt: '2031-03-03T20:00:00Z', plannedEndAt: '2031-03-03T22:00:00Z' });
	await send('/changes/' + swap + '/work-orders', { title: 'Tell the offices',
		plannedStartAt: '2031-03-04T06:00:00Z', plannedEndAt: '2031-03-04T06:30:00Z' });
	await moveOn('/changes/' + swap, 'Change::State', 'in-progress');
	await send('/changes', { title: 'Renew the certificate' });
	const { id: printers } = await send('/changes', { title: 'Move the printers', managerId: me.user.id });
	await moveOn('/changes/' + printers, 'Change::State', 'rejected');
	const { id: room } = await send('/changes', { title: 'Paint the server room', builderId: me.user.id });
	const { id: tape } = await send('/changes/' + room + '/work-orders', { title: 'Tape the racks', agentId: me.user.id });
	await moveOn('/work-orders/' + tape, 'WorkOrder::State', 'canceled');
	await moveOn('/changes/' + room, 'Change::State', 'pending-approval');
`

const (
	// changeSearch is the box over the changes that looks for words.
	changeSearch = `#form-change-search [name="q"]`

	changePicks = "#change-picks"

	// moreChangeCriteria is the button before the criteria of that search.
	moreChangeCriteria = `#form-change-search [data-criteria]`
)

// besideTheChanges is what stands beside the list to be picked, with how many changes stand in each.
var besideTheChanges = besideTheList(changePicks)

// changesListed reads what the list of changes says it shows, its address with what is asked for
// by name, and the changes by their titles - or why there are none.
const changesListed = `[document.querySelector('#change-list-card .list-said > p').textContent,
	location.hash.replace(/(state|priority|category|impact)=([\d%C]+)/g, (said, name, ids) => name + '=' + decodeURIComponent(ids).split(',').map((id) =>
		({ state: changeLists.states, priority: changeLists.priorities, category: changeLists.categories, impact: changeLists.impacts })[name]
			.find((entry) => entry.id === Number(id))?.name).join('+')),
	[...document.querySelectorAll('#table-change tbody tr:not(.fold-out)')].map((row) => (row.querySelector('[data-column="title"]') ?? row).textContent).join(', '),
].join(' | ')`

// openTheHarboursChanges opens the list over four changes, as the administrator.
func openTheHarboursChanges(t *testing.T) *page {
	t.Helper()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursChanges)
	p.run("open the changes", p.openScreen("changes"))

	return p
}

// The list opens on the changes that go on, the one changed last first. Beside it stands how many
// those are, of those the reader's own - the ones they manage or build - and the ones they still
// have a work order to do in, how many changes there are, and how many in each state, those a
// change goes on in before those that end it. A change is told on one line. All of it speaks the
// language chosen while it is on show.
func TestTheChangesOpenOnWhatGoesOn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the changes", p.openScreen("changes"))
	p.waitEvaluates("no change at all", changesListed, "Open changes · 0 changes | #changes | No changes.")
	p.waitEvaluates("what stands beside it", besideTheChanges, "*Open changes 0 | My changes 0 | With a work order for me 0 | All changes 0 | "+
		"requested 0 | pending approval 0 | approved 0 | in progress 0 | pending PIR 0 | rejected 0 | successful 0 | failed 0 | canceled 0 | retracted 0")

	p.makeThroughTheAPI(theHarboursChanges)
	p.waitEvaluates("the changes that go on", changesListed,
		"Open changes · 3 changes | #changes | Paint the server room, Renew the certificate, Replace the core switch")
	p.waitEvaluates("what stands beside it now", besideTheChanges, "*Open changes 3 | My changes 2 | With a work order for me 1 | All changes 4 | "+
		"requested 1 | pending approval 1 | approved 0 | in progress 1 | pending PIR 0 | rejected 1 | successful 0 | failed 0 | canceled 0 | retracted 0")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Changes: Open changes – QubitDesk")

	var told struct {
		Number, From, Until, Requested, Changed string
		Headings, Line, Bare                    []string
		Signs, Beside                           int
	}

	p.awaitJSON(`(async () => {
		const lines = [...document.querySelector('#table-change').tBodies[0].rows];
		const said = (row) => cellsOf(row).map((cell) => shownText(cell).trim());
		const { number, changedAt } = await api('/changes/1');

		return { Number: number, From: fmtMoment('2031-03-03T20:00:00Z'), Until: fmtMoment('2031-03-04T06:30:00Z'), Requested: fmtMoment('2031-03-04T08:00:00Z'),
			Changed: fmtRecently(changedAt), Headings: said(document.querySelector('#table-change thead tr')),
			Line: said(lines[2]).slice(0, 11), Bare: said(lines[1]).slice(1, 10), Signs: lines[2].querySelectorAll('td > .sign').length,
			Beside: document.querySelectorAll('#change-picks .lane-pick > .sign').length };
	})()`, &told)

	headings := []string{"Change#", "Title", "State", "Priority", "Planned from", "Planned until", "Manager", "Builder", "Work orders",
		"Requested for", "Changed", "What it is about, and its work orders"}
	if !slices.Equal(told.Headings, headings) {
		t.Errorf("the changes are listed under %q, want %q", told.Headings, headings)
	}

	line := []string{told.Number, "Replace the core switch", "in progress", "4 high", told.From, told.Until, "System Administrator", "–", "2",
		told.Requested, told.Changed}
	if !slices.Equal(told.Line, line) || told.Signs != 2 || told.Beside != 10 {
		t.Errorf("a change is told as %q with %d icons, beside %d of the states, want %q with 2, beside all 10", told.Line, told.Signs, told.Beside, line)
	}

	bare := []string{"Renew the certificate", "requested", "3 normal", "–", "–", "–", "–", "0", "–"}
	if !slices.Equal(told.Bare, bare) {
		t.Errorf("one that says nothing but its title is told as %q, want %q", told.Bare, bare)
	}

	p.chooseLanguage("de")
	p.goToAddress("changes")
	p.waitEvaluates("the same in German", changesListed,
		"Offene Changes · 3 Changes | #changes | Paint the server room, Renew the certificate, Replace the core switch")
	p.waitEvaluates("what stands beside it in German", besideTheChanges, "*Offene Changes 3 | Meine Changes 2 | Mit Arbeitsauftrag für mich 1 | "+
		"Alle Changes 4 | beantragt 1 | wartet auf Freigabe 1 | freigegeben 0 | in Arbeit 1 | wartet auf PIR 0 | abgelehnt 1 | erfolgreich 0 | "+
		"fehlgeschlagen 0 | abgebrochen 0 | zurückgezogen 0")
	p.waitEvaluates("what the states stand under, and what the criteria offer", `[document.querySelector('#change-picks .lane-group'),
		...document.querySelector('#form-change-search').elements.priority.options, document.querySelector('#form-change-search').elements.agent.options[1]]
		.map((said) => said.textContent).join(' | ')`,
		"Nach Status | beliebig | 1 sehr niedrig | 2 niedrig | 3 normal | 4 hoch | 5 sehr hoch | ich")
}

// A state that is no longer offered stands beside the list for as long as a change is in it.
func TestAStateNoLongerOfferedStaysWhileAChangeIsInIt(t *testing.T) {
	t.Parallel()

	const states = `[...document.querySelectorAll('#change-picks .lane-group ~ li .lane-name')].map((name) => name.textContent).join()`

	p := openTheHarboursChanges(t)
	p.waitEvaluates("every state", states, "requested,pending approval,approved,in progress,pending PIR,rejected,successful,failed,canceled,retracted")
	p.makeThroughTheAPI(aValueOf + `for (const name of ['in-progress', 'approved', 'rejected', 'failed']) {
			await api('/general-catalog/' + await aValueOf('Change::State', name), { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });
		}`)
	p.waitEvaluates("those still offered, and those a change is in", states, "requested,pending approval,in progress,pending PIR,rejected,successful,canceled,retracted")
}

// What is picked beside the list is what it shows: marked there, said over the list and on the
// browser's tab, and in the address, so that a reload and the way back from a change lead to the
// same list. An address may ask for whatever the listing knows; what it does not know is left out,
// and what it refuses opens the list as it always opens. A change that is over stands paler.
func TestChangesAreListedByWhatIsPickedBesideThem(t *testing.T) {
	t.Parallel()

	const mine = "My changes · 2 changes | #changes?mine=true&unfinished=true | Paint the server room, Replace the core switch"

	p := openTheHarboursChanges(t)
	p.pickBeside(changePicks, "My changes")
	p.waitEvaluates("the reader's own", changesListed, mine)
	p.waitEvaluates("the reader's own, marked", `document.querySelector('#change-picks [aria-current="true"] .lane-name').textContent`, "My changes")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Changes: My changes – QubitDesk")

	p.pressRowOf("#table-change", "Replace the core switch")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("back to the list", p.click("#change-close"))
	p.waitEvaluates("the reader's own, come back to", changesListed, mine)
	p.reload()
	p.waitEvaluates("the reader's own, once the page was loaded again", changesListed, mine)

	p.pickBeside(changePicks, "With a work order for me")
	p.waitEvaluates("those with a work order still to do", changesListed,
		"With a work order for me · 1 change | #changes?agent=me&unfinished=true | Replace the core switch")
	p.pickBeside(changePicks, "rejected")
	p.waitEvaluates("those in a state that ends them", changesListed, "rejected · 1 change | #changes?state=rejected | Move the printers")
	p.pickBeside(changePicks, "approved")
	p.waitEvaluates("a state no change is in", changesListed, "approved · 0 changes | #changes?state=approved | No changes.")

	const (
		everything = "Paint the server room, Move the printers, Renew the certificate, Replace the core switch"
		underWay   = "Open changes · 3 changes | #changes | Paint the server room, Renew the certificate, Replace the core switch"
	)

	p.pickBeside(changePicks, "All changes")
	p.waitEvaluates("every change", changesListed, "All changes · 4 changes | #changes?sort=changed | "+everything)
	p.waitEvaluates("what stands paler, because it is over", `(() => {
		const pale = getComputedStyle(document.querySelector('#change-list-card .list-said > p')).color;

		return [...document.querySelectorAll('#table-change tbody tr')].filter((row) => getComputedStyle(cellsOf(row)[0]).color === pale)
			.map((row) => cellsOf(row)[1].textContent).join(', ');
	})()`, "Move the printers")
	p.pickBeside(changePicks, "Open changes")
	p.waitEvaluates("the list as it opens", changesListed, underWay)

	p.goToAddress("changes?id=1,3&colour=red")
	p.waitEvaluates("two that a link names", changesListed, "Search result · 2 changes | #changes?id=1%2C3 | Move the printers, Replace the core switch")
	p.waitEvaluates("nothing marked for what no line stands for", `String(document.querySelectorAll('#change-picks [aria-current="true"]').length)`, "0")
	p.goToAddress("changes?manager=nobody")
	p.waitForText("#toast", "anager")
	p.waitEvaluates("the list as it opens, for an address it cannot answer", changesListed, underWay)

	// What asks for everything is said by its order, or a reload would open on what goes on.
	p.goToAddress("changes?sort=changed")
	p.reload()
	p.waitEvaluates("every change, once the page was loaded again", changesListed, "All changes · 4 changes | #changes?sort=changed&order=desc | "+everything)
}

// Words are looked for in the state that is picked, which the list says and offers to widen, and
// otherwise in every one, a change that is over among them: in its title, its description or its
// number, wherever each stands. Nothing is looked for until it is sent. Without words what was
// picked is back, and where nothing was, the list as it opens.
func TestAChangeIsLookedForInTheStatePicked(t *testing.T) {
	t.Parallel()

	const marked = `document.querySelector('#change-picks [aria-current="true"] .lane-name')?.textContent ?? 'none'`

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")
	p.run("write, and leave the box", chromedp.SendKeys(changeSearch, "printers"+kb.Tab, chromedp.ByQuery))
	p.atRest()
	p.waitEvaluates("the list while nothing was sent", changesListed,
		"Open changes · 3 changes | #changes | Paint the server room, Renew the certificate, Replace the core switch")
	p.submitSearch(changeSearch, "the pr")
	p.waitEvaluates("a change that is over, among every one", changesListed, "Search result · 1 change | #changes?q=the+pr | Move the printers")
	p.waitEvaluates("nothing marked for every state", marked, "none")
	p.waitGone("#change-list-card [data-wider]")
	p.searchFor(changeSearch, "")
	p.waitEvaluates("the list as it opens", changesListed,
		"Open changes · 3 changes | #changes | Paint the server room, Renew the certificate, Replace the core switch")

	p.pickBeside(changePicks, "rejected")
	p.waitForText("#change-list-card .list-said", "rejected · 1 change")
	p.submitSearch(changeSearch, "night rack")
	p.waitEvaluates("one in progress among the rejected", changesListed,
		"Search result · rejected · 0 changes | #changes?state=rejected&q=night+rack | No changes.")
	p.waitEvaluates("where it was looked for", marked, "rejected")
	p.run("look in every state", p.click("#change-list-card [data-wider]"))
	p.waitEvaluates("one that says so in its description", changesListed, "Search result · 1 change | #changes?q=night+rack | Replace the core switch")

	if on := p.whereFocusIs("#change-list-title"); on != "#change-list-title" {
		t.Errorf("once the button that was pressed is gone the focus is on %s, want it on the list's heading", on)
	}

	p.pickBeside(changePicks, "rejected")
	p.submitSearch(changeSearch, "printers")
	p.waitForText("#change-list-card .list-said", "Search result · rejected · 1 change")
	p.searchFor(changeSearch, "")
	p.waitEvaluates("the rejected again", changesListed, "rejected · 1 change | #changes?state=rejected | Move the printers")
	p.pickBeside(changePicks, "My changes")
	p.waitForText("#change-list-card .list-said", "My changes · 2 changes")
	p.submitSearch(changeSearch, "")
	p.waitEvaluates("what was picked, where no words were sent", changesListed,
		"My changes · 2 changes | #changes?mine=true&unfinished=true | Paint the server room, Replace the core switch")

	p.submitSearch(changeSearch, "Change#00000002")
	p.waitEvaluates("a number as the screen writes it", changesListed, "Search result · 1 change | #changes?q=Change%2300000002 | Renew the certificate")
	p.reload()
	p.waitEvaluates("the box, once the page was loaded again", `document.querySelector('`+changeSearch+`').value`, "Change#00000002")
}

// The criteria of the search wait behind a button and act as they are chosen, one narrowing what
// the last left: whatever is picked beside the list, or the words looked for. They are said over
// the list and in its address, and what cannot be seen is not asked - put away, they narrow no
// search. Where they come to ask for what a line beside the list stands for, that line is marked.
func TestTheChangesAreNarrowedByTheCriteriaInSight(t *testing.T) {
	t.Parallel()

	const (
		chosen = `['priority', 'category', 'impact', 'manager', 'builder', 'agent'].map((name) =>
			document.querySelector('#form-change-search').elements[name].selectedOptions[0].textContent).join(' | ')`
		none = "any | any | any | any | any | any"
	)

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")

	if p.visible("#change-criteria") || p.attr(moreChangeCriteria, "aria-expanded") != "false" {
		t.Error("the search opens with every criterion in sight, over the changes it is there to find")
	}

	narrow := func(by, value string) {
		t.Helper()

		p.run("choose "+value, p.chooseOptionByText(`#form-change-search [name="`+by+`"]`, value))
	}

	p.run("ask for the criteria", p.click(moreChangeCriteria))
	p.waitShown("#change-criteria")
	p.waitEvaluates("what they say for the list as it opens", chosen, none)
	narrow("priority", "4 high")
	p.waitEvaluates("the urgent one that goes on", changesListed,
		"Open changes · Priority: 4 high · 1 change | #changes?unfinished=true&priority=4-high | Replace the core switch")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Changes: Open changes · Priority: 4 high – QubitDesk")
	narrow("priority", "3 normal")
	narrow("builder", "me")
	p.waitEvaluates("one that is neither, by two of them", changesListed, "Open changes · Priority: 3 normal · Change builder: me · 1 change | "+
		"#changes?unfinished=true&priority=3-normal&builder=me | Paint the server room")
	p.reload()
	p.waitEvaluates("the same once the page was loaded again", changesListed, "Open changes · Priority: 3 normal · Change builder: me · 1 change | "+
		"#changes?unfinished=true&priority=3-normal&builder=me | Paint the server room")
	p.waitEvaluates("what the criteria say by then", chosen, "3 normal | any | any | any | me | any")

	p.run("ask for the criteria again", p.click(moreChangeCriteria))
	p.waitShown("#change-criteria")
	p.submitSearch(changeSearch, "the")
	p.waitEvaluates("words looked for within them", changesListed, "Search result · Priority: 3 normal · Change builder: me · 1 change | "+
		"#changes?q=the&priority=3-normal&builder=me | Paint the server room")
	p.run("reset them", p.click("#change-criteria [data-clear]"))
	p.waitEvaluates("the words alone", changesListed, "Search result · 4 changes | #changes?q=the | "+
		"Paint the server room, Move the printers, Renew the certificate, Replace the core switch")
	p.waitEvaluates("what the criteria say once they were reset", chosen, none)

	narrow("priority", "4 high")
	p.waitForText("#change-list-card .list-said", "Search result · Priority: 4 high · 1 change")
	p.run("put them away", p.click(moreChangeCriteria))
	p.waitGone("#change-criteria")
	p.submitSearch(changeSearch, "certificate")
	p.waitEvaluates("what is found once they cannot be seen", changesListed, "Search result · 1 change | #changes?q=certificate | Renew the certificate")
	p.waitEvaluates("what they say by then", chosen, none)

	p.pickBeside(changePicks, "With a work order for me")
	p.waitEvaluates("what they say of a line beside the list", chosen, "any | any | any | any | any | me")
	p.run("ask for the criteria once more", p.click(moreChangeCriteria))
	p.run("nobody in particular", p.chooseOption(`#form-change-search [name="agent"]`, ""))
	p.waitEvaluates("the line without what made it one", changesListed,
		"Open changes · 3 changes | #changes | Paint the server room, Renew the certificate, Replace the core switch")
	narrow("agent", "me")
	p.waitEvaluates("the line that says all that is asked", changesListed,
		"With a work order for me · 1 change | #changes?unfinished=true&agent=me | Replace the core switch")
	p.waitEvaluates("the line that is marked", `[...document.querySelectorAll('#change-picks [aria-current="true"] .lane-name')].map((name) => name.textContent).join()`,
		"With a work order for me")
}

// A criterion shows what a link asks for though its box does not offer it - several values at once,
// or somebody who may no longer be named - for as long as it is asked for: once the page was loaded
// again, and from the moment its boxes are filled anew, before the list is there, because whatever
// is chosen then goes with what the others say.
func TestACriterionShowsWhatOnlyALinkAsksFor(t *testing.T) {
	t.Parallel()

	const asked = "Open changes · Priority: 3 normal, 4 high · Change manager: #99 · 0 changes | " +
		"#changes?unfinished=true&manager=99&priority=3-normal+4-high | No changes."
	const boxes = `(({ elements }) => [elements.priority, elements.manager].map((box) => box.selectedOptions[0].textContent + ' of '
		+ [...box.options].filter((option) => 'passing' in option.dataset).length).join(' | '))(document.querySelector('#form-change-search'))`

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")
	p.run("the normal and the high ones", chromedp.Evaluate(`location.hash = 'changes?unfinished=true&manager=99&priority=' + changeLists.priorities
		.filter(({ name }) => ['3-normal', '4-high'].includes(name)).map(({ id }) => id).join()`, nil))
	p.waitEvaluates("what the list says of it", changesListed, asked)
	p.waitEvaluates("what the boxes say of it", boxes, "3 normal, 4 high of 1 | #99 of 1")
	p.reload()
	p.waitEvaluates("what the list says of it once the page was loaded again", changesListed, asked)
	p.waitEvaluates("what the boxes say of it then", boxes, "3 normal, 4 high of 1 | #99 of 1")
	p.atRest()
	p.holdTheAnswerTo("/changes/breakdown")
	p.run("read everything again", chromedp.Evaluate(`void refreshAll()`, nil))
	p.awaitTheHeldRequest()

	var said string

	p.run("read the boxes while the list is on its way", chromedp.Evaluate(boxes, &said))
	p.answerTheHeldRequest()

	if said != "3 normal, 4 high of 1 | #99 of 1" {
		t.Errorf("filled anew, the boxes say %q; want what the list is asked for", said)
	}

	p.pickBeside(changePicks, "Open changes")
	p.waitEvaluates("the boxes once it is not asked for any more", boxes, "any of 0 | any of 0")
}

// The headings sort the list on the server, whatever it shows, and the address says so. A change
// that says nothing of what it is sorted by stands last either way.
func TestTheChangesAreSortedByTheirHeadings(t *testing.T) {
	t.Parallel()

	const swap, certificate, printers, room = "Replace the core switch", "Renew the certificate", "Move the printers", "Paint the server room"

	p := openTheHarboursChanges(t)
	p.pickBeside(changePicks, "All changes")
	p.waitForText("#table-change tbody", printers)

	sortedBy := func(column, way string, titles ...string) {
		t.Helper()

		p.run("sort by the "+column, p.click(`#table-change th[data-sort="`+column+`"] button`))
		p.waitEvaluates("sorted by the "+column, changesListed, "All changes · 4 changes | #changes?sort="+column+way+" | "+strings.Join(titles, ", "))
	}

	sortedBy("title", "&order=asc", printers, room, certificate, swap)
	sortedBy("title", "&order=desc", swap, certificate, room, printers)
	p.reload()
	p.waitEvaluates("the order, once the page was loaded again", changesListed,
		"All changes · 4 changes | #changes?sort=title&order=desc | "+strings.Join([]string{swap, certificate, room, printers}, ", "))
	p.waitEvaluates("the heading that stands for it", `document.querySelector('#table-change th[aria-sort="descending"]')?.dataset.sort`, "title")

	sortedBy("number", "&order=asc", swap, certificate, printers, room)
	sortedBy("state", "&order=asc", swap, room, printers, certificate)
	sortedBy("priority", "&order=asc", room, printers, certificate, swap)
	sortedBy("priority", "&order=desc", swap, room, printers, certificate)

	for _, column := range []string{"plannedStart", "plannedEnd", "requested"} {
		sortedBy(column, "&order=asc", swap, room, printers, certificate)
	}

	sortedBy("workOrders", "&order=asc", printers, certificate, room, swap)
	sortedBy("manager", "&order=asc", printers, swap, room, certificate)
	sortedBy("builder", "&order=asc", room, printers, certificate, swap)

	p.pickBeside(changePicks, "My changes")
	p.waitEvaluates("the order, whatever is picked", changesListed, "My changes · 2 changes | #changes?mine=true&unfinished=true&sort=builder&order=asc | "+room+", "+swap)
}

// What a change is about folds out under its line, by the arrow at the line's end, with the work
// orders it is carried out in, each of which leads to its line on the change's screen.
func TestWhatAChangeIsAboutFoldsOutUnderItsLine(t *testing.T) {
	t.Parallel()

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Replace the core switch")

	var planned string

	p.evalJSON(`JSON.stringify(momentSpan('2031-03-03T20:00:00Z', '2031-03-03T22:00:00Z') + '|' + momentSpan('2031-03-04T06:00:00Z', '2031-03-04T06:30:00Z'))`, &planned)
	first, second, _ := strings.Cut(planned, "|")

	p.run("fold out what the first is about", p.click(`#table-change [data-fold-out="1"]`))
	p.waitShown("#table-change-1")

	said := `[...document.querySelectorAll('#table-change-%s .record-facts > div')].map((fact) => [...fact.children].map((part) => part.textContent).join(': ')).join(' | ')`

	p.waitEvaluates("what it is about", strings.ReplaceAll(said, "%s", "1"), "Category: 4 high | Impact: 4 high | Description: Rack 4, at the top.\nAt night. | "+
		"Justification: It is out of support. | Work orders: 1 – Rack the new one created · System Administrator · "+first+
		": 2 – Tell the offices created · "+second)

	if view := p.currentView(); view != "changes" {
		t.Errorf("pressing the arrow led to %q", view)
	}

	p.run("fold out one with nothing to say", p.click(`#table-change [data-fold-out="2"]`))
	p.waitShown("#table-change-2")
	p.waitEvaluates("what it is about", strings.ReplaceAll(said, "%s", "2"), "Category: 3 normal | Impact: 3 normal")

	p.pickBeside(changePicks, "My changes")
	p.waitEvaluates("under its line still, whatever is asked for", `[...document.querySelectorAll('#table-change .fold-out')]
		.map((sheet) => cellsOf(sheet.previousElementSibling)[1].textContent).join()`, "Replace the core switch")
	p.run("on to the second work order", p.click(`#table-change-1 dd:last-child a`))
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/1 | Tell the offices | 2")
}

// Both the list and what stands beside it are drawn anew whenever everything is read again, and
// whoever stands on a line of either with the keyboard stays on it.
func TestTheFocusStaysOnAChangesLineAsEverythingIsReadAgain(t *testing.T) {
	t.Parallel()

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")

	for on, line := range map[string]string{
		"in progress":           `[...document.querySelectorAll('#change-picks .lane-pick')].find((pick) => pick.textContent.startsWith('in progress'))`,
		"Renew the certificate": `[...document.querySelectorAll('#table-change tbody a')].find((link) => link.textContent === 'Renew the certificate')`,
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

// A change a colleague deleted meanwhile is told of as its line is pressed, and is gone from the
// list and from what is counted beside it by then. One added meanwhile is there as the list is
// opened again.
func TestTheChangesAreReadAnewAsTheListIsOpened(t *testing.T) {
	t.Parallel()

	const counted = `[...document.querySelectorAll('#change-picks .lane-count')].slice(0, 5).map((count) => count.textContent).join()`

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")
	p.awaitJSON(`api('/changes/2', { method: 'DELETE' })`, nil)
	p.pressRowOf("#table-change", "Renew the certificate")
	p.waitForText("#toast", "not found")
	p.waitEvaluates("what is left in the list", changesListed, "Open changes · 2 changes | #changes | Paint the server room, Replace the core switch")
	p.waitEvaluates("what is left beside it", counted, "2,2,1,3,0")
	p.waitEvaluates("where the reader stays", screenAndAddress, "changes #changes")

	p.run("open something else", p.openScreen("overview"))
	p.awaitJSON(`api('/changes', { method: 'POST', body: JSON.stringify({ title: 'Update the firmware' }) })`, nil)
	p.run("open the changes again", p.openScreen("changes"))
	p.waitEvaluates("the new one with the rest", changesListed,
		"Open changes · 3 changes | #changes | Update the firmware, Paint the server room, Replace the core switch")
	p.waitEvaluates("counted with the rest", counted, "3,2,1,4,1")
}

// Changes are ticked to be deleted together, for one like the only one ticked, to be changed at once
// or to be saved as a file - and by whoever only reads them for the file alone, who is told so by an
// address that asks for more. What is deleted is gone from what is counted beside the list. Whoever
// signs in next finds nothing of what was asked for before, nor of what was still being counted.
func TestWhatTheChangesTickedAreForGoesByTheRightsOfTheirReader(t *testing.T) {
	t.Parallel()

	const (
		sure = `.confirm-actions button.danger`
		bar  = "#change-list-card .bulk-bar.shown"
	)

	offered := whatTheTickedAreFor("#change-list-card")

	p := openTheHarboursChanges(t)
	p.waitForText("#table-change tbody", "Renew the certificate")
	p.tickOf("#table-change", "Renew the certificate")
	p.waitEvaluates("what one is for", offered, "1 selected | Duplicate | Bulk action | CSV export | Delete selected")
	p.run("one like it", p.click(bar+` [data-for-ticked="copy"]`))
	p.waitEvaluates("where that leads", screenAndAddress+` + ' | ' + document.activeElement.value`, "change-form #changes/2/copy | Copy of Renew the certificate")
	p.run("give it up", p.click("#change-cancel"))
	p.waitEvaluates("where giving it up leads", screenAndAddress, "changes #changes")

	p.tickOf("#table-change", "Renew the certificate")
	p.tickOf("#table-change", "Paint the server room")
	p.waitEvaluates("what two are for", offered, "2 selected | Bulk action | CSV export | Delete selected")
	p.run("delete them", p.click(bar+` [data-for-ticked="delete"]`), chromedp.WaitVisible(sure, chromedp.ByQuery))

	if asked := p.text(".confirm-card .minus"); !strings.Contains(asked, "00000004 – Paint the server room, Change#") || !strings.HasSuffix(asked, "00000002 – Renew the certificate") {
		t.Errorf("asked to delete two changes, the question is about %q", asked)
	}

	p.run("yes", p.click(sure))
	p.waitForText("#toast", "Changes deleted: 2")
	p.waitEvaluates("what is left", changesListed, "Open changes · 1 change | #changes | Replace the core switch")

	p.pickBeside(changePicks, "All changes")
	p.run("ask for the criteria", p.click(moreChangeCriteria), p.chooseOptionByText(`#form-change-search [name="manager"]`, "me"))
	p.submitSearch(changeSearch, "the")
	p.waitForText("#change-list-card .list-said", "Search result · Change manager: me · 2 changes")
	p.createAccount(t, workerEmail, workerPassword, "Change Reader", "Agent User")
	p.holdTheAnswerTo("GET /changes/breakdown?agent=me")
	p.run("count them again", chromedp.Evaluate(`void readChangeList()`, nil))
	p.awaitTheHeldAnswer()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()
	p.waitEvaluates("what is left of the changes", `[document.querySelector('`+changeSearch+`').value, ...['`+changePicks+`', '.list-said > p', '#table-change tbody']
		.map((part) => document.querySelector('#view-changes ' + part).textContent), document.querySelector('#change-criteria').hidden,
		document.querySelector('#view-changes [data-wider]').hidden, Object.values(changeLists).flat().length].join('|')`, "||||true|true|0")

	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.run("open the changes", p.openScreen("changes"))
	p.waitEvaluates("what their list opens on", changesListed, "Open changes · 1 change | #changes | Replace the core switch")
	p.waitEvaluates("what is theirs", `[...document.querySelectorAll('#change-picks .lane-count')].slice(0, 4).map((count) => count.textContent).join()`, "1,0,0,2")
	p.tickOf("#table-change", "Replace the core switch")
	p.waitEvaluates("what one is for to whoever only reads it", offered, "1 selected | CSV export")
	p.goToAddress("changes/bulk?ids=1")
	p.waitWhereItLeads("#changes/bulk?ids=1", "changes #changes", "You may read the changes, but not change them.")
}

// On a telephone what stands beside the changes starts folded away over the list, and folds away
// again once a line was picked, its changes in sight. A change is read down there: its number and
// its arrow on a line, its title whole under them and the rest beneath, each moment and each name
// after the word that says what it is, nothing past the edge and nothing too small for a finger.
func TestOnATelephoneAChangeIsReadDown(t *testing.T) {
	t.Parallel()

	const (
		name     = "Replace the core switch on the second floor of the warehouse behind the harbour"
		unfolded = `String(document.querySelector('#change-explorer').open)`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.ReplaceAll(theHarboursChanges, "Replace the core switch", name))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the changes", chromedp.Evaluate(`switchView('changes')`, nil))
	p.waitForText("#table-change tbody", "Renew the certificate")
	p.waitEvaluates("what stands beside them folded away", unfolded, "false")
	p.run("unfold it, and the criteria", p.click("#change-explorer > summary"), p.click(moreChangeCriteria))

	if small := p.tooSmallToPress("#view-changes"); len(small) > 0 {
		t.Errorf("around the changes these are too small to press with a thumb: %v", small)
	}

	p.run("pick the reader's own from the keyboard", chromedp.Focus(changePicks+` [data-asks^="mine"]`, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitForText("#change-list-card .list-said", "My changes · 2 changes")
	p.waitEvaluates("folded away again", unfolded, "false")
	p.waitEvaluates("the list in sight", `(() => {
		const { top } = document.querySelector('#change-list-card').getBoundingClientRect();
		return top >= 0 && top < innerHeight / 3 ? 'yes' : 'from ' + Math.round(top);
	})()`, "yes")

	if on := p.whereFocusIs("#change-list-title"); on != "#change-list-title" {
		t.Errorf("the focus is on %s; want it on the heading of the changes", on)
	}

	p.run("fold out what the one with the long title is about", p.click(`#table-change [data-fold-out="1"]`))
	p.waitForText("#table-change-1", "Tell the offices")
	p.waitEvaluates("what is said of each work order, whole beside its link or under it",
		`[...document.querySelectorAll('#table-change-1 dd > .muted')].map((said) => said.getClientRects().length).join()`, "1,1")

	type cell struct {
		Left, Right, Top, Bottom int
		Word                     string
	}

	var seen struct {
		Window, Page, Box, Table int
		Rows                     []map[string]cell
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-change');
		const box = table.closest('.table-wrap');

		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, Table: box.scrollWidth,
			Rows: [...table.tBodies[0].rows].filter((row) => !row.matches('.fold-out')).map((row) => Object.fromEntries([...row.cells].map((cell) => {
				const at = cell.getBoundingClientRect();
				const word = getComputedStyle(cell, '::before').content;

				return [cell.dataset.column ?? 'pick', { Left: Math.floor(at.left), Right: Math.ceil(at.right), Top: Math.round(at.top), Bottom: Math.round(at.bottom),
					Word: word === 'none' ? '' : word.replace(/"/g, '').trim() }];
			}))) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.Table > seen.Box+1 {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and the list %d in a box of %d", seen.Window, seen.Page, seen.Table, seen.Box)
	}

	if len(seen.Rows) != 2 {
		t.Fatalf("%d changes are read down, want the two that are the reader's", len(seen.Rows))
	}

	for i, cells := range seen.Rows {
		number, says, title, state, priority := cells["number"], cells["says"], cells["title"], cells["state"], cells["priority"]
		if says.Top >= number.Bottom || title.Top < number.Bottom || title.Right-title.Left < seen.Box*3/4 || state.Top < title.Bottom || priority.Top < title.Bottom {
			t.Errorf("the number, the arrow, the title, the state and the priority of change %d stand at %+v, %+v, %+v, %+v and %+v; want the "+
				"first two on a line and the others under it, the title on its own", i+1, number, says, title, state, priority)
		}

		for column, word := range map[string]string{
			"plannedStart": "Planned from", "plannedEnd": "Planned until", "manager": "Manager", "builder": "Builder",
			"workOrders": "Work orders", "requested": "Requested for", "changed": "Changed",
		} {
			if said := cells[column].Word; !strings.HasPrefix(said, word) {
				t.Errorf("the %s of change %d stands after %q, want %q", column, i+1, said, word)
			}
		}
	}

	p.saveShot(t, "changelist-phone.png")
}
