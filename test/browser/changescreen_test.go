//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// aValueOf finds a value of one of the lists a change picks from by the name it ships under.
const aValueOf = `
	const aValueOf = async (list, name) => (await api('/general-catalog?class=' + encodeURIComponent('ITSM::ChangeManagement::' + list)))
		.items.find((value) => value.name === name).id;
`

// twoChanges makes two changes: the first says everything of itself that one can, is carried out
// in two work orders of which one is planned, and the second says what it has to.
const twoChanges = aValueOf + `
	const { id: swap } = await send('/changes', { title: 'Replace the core switch', description: 'Rack 4, at the top.\nAt night.',
		justification: 'It is out of support.', categoryId: await aValueOf('Category', '4-high'), impactId: await aValueOf('Impact', '4-high'),
		managerId: me.user.id, requestedAt: '2031-03-04T08:00:00Z' });
	await send('/changes/' + swap + '/work-orders', { title: 'Rack the new one', plannedStartAt: '2031-03-03T20:00:00Z',
		plannedEndAt: '2031-03-03T22:00:00Z', plannedMinutes: 90 });
	await send('/changes/' + swap + '/work-orders', { title: 'Tell the offices' });
	await send('/changes', { title: 'Renew the certificate' });
`

// inTheChangeForm is what the form of a change is headed with and holds, field by field in the
// order they stand in.
const inTheChangeForm = `(({ elements }) => [document.querySelector('#change-form-title').textContent,
	...['title', 'categoryId', 'impactId', 'priorityId', 'managerId', 'builderId', 'requestedDay', 'requestedTime', 'description',
		'justification'].map((name) => elements[name].selectedOptions?.[0]?.textContent ?? elements[name].value)].join(' | '))(document.querySelector('#form-change'))`

// aNewChange is what the form for another change starts with, in English.
const aNewChange = "Add a change |  | 3 normal | 3 normal | from category and impact | nobody | nobody |  |  |  | "

// writeInTheChangeForm writes one of the form's fields as typing would.
func (p *page) writeInTheChangeForm(field, words string) {
	p.t.Helper()

	p.searchFor(`#form-change [name="`+field+`"]`, words)
}

// A change is read on a screen of its own, which its link in the list leads to: what it is and
// how it ranks, who sees to it, when it is planned and what is to be done, over the work orders it
// is carried out in. Its address and the browser's tab name it, so that a reload comes back to it,
// and its way back leads to its line in the list. While it is on screen it is read again whenever
// everything is.
func TestAChangeIsReadOnAScreenOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)
	p.run("open the changes", p.openScreen("changes"))
	p.pressRowOf("#table-change", "Replace the core switch")
	p.waitForText("#change-heading", "Replace the core switch")

	var said struct{ Name, Requested, Planned, Made string }

	p.evalJSON(`JSON.stringify({ name: 'Change#' + openChangeShown.number, requested: fmtMoment('2031-03-04T08:00:00Z'),
		planned: momentSpan('2031-03-03T20:00:00Z', '2031-03-03T22:00:00Z'), made: fmtMoment(openChangeShown.createdAt) })`, &said)

	reads := func(when string) {
		t.Helper()

		p.waitEvaluates("the change "+when, whereTheReaderIs, "change #changes/1 | change-heading | Replace the core switch – "+said.Name+" – QubitDesk")
		p.waitEvaluates("how it is headed "+when, `document.querySelector('#change-heading').textContent`, said.Name+" – Replace the core switch")
		p.waitEvaluates("the work orders "+when, `document.querySelector('#change-workorders h2').textContent + ': ' +
			[...document.querySelectorAll('#table-workorder [data-column="title"] a')].map((link) => link.textContent).join(', ')`,
			"Work orders (2): Rack the new one, Tell the offices")
	}

	reads("pressed in the list")

	var facts [][]string

	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", "#change-facts"), &facts)

	if want := [][]string{
		{"Summary", "State: requested", "Priority: 4 high", "Category: 4 high", "Impact: 4 high", "Change manager: System Administrator"},
		{"Schedule", "Requested for: " + said.Requested, "Planned effort: 90 minutes"},
		{"Description and justification", "Description: Rack 4, at the top.\nAt night.", "Justification: It is out of support."},
		{
			"Created and changed", "Created: " + said.Made, "Created by: System Administrator", "Changed: " + said.Made,
			"Changed by: System Administrator",
		},
	}; !slices.EqualFunc(facts, want, slices.Equal[[]string]) {
		t.Errorf("the change says of itself\n%q\nwant\n%q", facts, want)
	}

	p.reload()
	reads("after a reload")
	p.run("back to the list", p.click("#change-close"))
	p.waitEvaluates("where that leads", screenAndAddress+` + ' | ' + document.activeElement.hash`, "changes #changes | #changes/1")

	p.pressRowOf("#table-change", "Renew the certificate")
	p.waitForText("#change-heading", "Renew the certificate")

	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", "#change-facts"), &facts)

	if want := []string{"Summary", "State: requested", "Priority: 3 normal", "Category: 3 normal", "Impact: 3 normal", "Change manager: nobody"}; len(facts) != 2 ||
		!slices.Equal(facts[0], want) || facts[1][0] != "Created and changed" {
		t.Errorf("a change planned for no moment yet and given to nobody says of itself\n%q\nwant\n%q, and when it was made and changed", facts, want)
	}

	p.makeThroughTheAPI(`await api('/changes/2', { method: 'PUT', body: JSON.stringify({ title: 'Renew both certificates' }) });`)
	p.waitForText("#change-heading", "Renew both certificates")
}

// Every address the changes write can be typed, followed from elsewhere or come back to by a
// reload, and one that names nothing there is leads to the list.
func TestAChangesAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)

	p.followEach([]addressed{
		{"changes/1", "change #changes/1", "Replace the core switch"},
		{"changes/1/edit", "change-form #changes/1/edit", "Replace the core switch"},
		{"changes/new", "change-form #changes/new", "Add a change"},
		{"changes/1/copy", "change-form #changes/1/copy", "Add a change"},
		{"changes/404", "changes #changes", ""},
		{"changes/404/edit", "changes #changes", ""},
		{"changes/404/copy", "changes #changes", ""},
		{"changes/1/nonsense", "changes #changes", ""},
		{"changes/nonsense", "changes #changes", ""},
	})

	p.goToAddress("changes/nonsense")
	p.waitForText("#toast", "There is nothing at this address.")

	p.run("take off what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.goToAddress("changes/404/copy")
	p.waitWhereItLeads("the form for one like none there is", "changes #changes", "change with id 404 not found")
}

// A change is made in a form on a screen of its own, which the bar's plus leads to: ranked in the
// middle of the scale and by its category and impact unless its maker says otherwise. The same
// form corrects it, holding what it says, and sends what was changed and no more - and what is
// emptied is taken away. Either gives its place to the change, so that Back leads past it.
func TestAChangeIsMadeAndCorrectedInAFormOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("begin a change", p.openScreen("changes"), p.click("#create-here"), chromedp.WaitVisible("#form-change", chromedp.ByID))
	p.waitEvaluates("the form", inTheChangeForm+` + ' | ' + document.activeElement.name + ' | ' + document.title`, aNewChange+" | title | New change – QubitDesk")

	p.writeInTheChangeForm("title", "Replace the core switch")
	p.writeInTheChangeForm("description", "Rack 4, at the top.")
	p.run("rank it and give it to somebody", p.chooseOptionByText(`#form-change [name="impactId"]`, "4 high"),
		p.chooseOptionByText(`#form-change [name="managerId"]`, "System Administrator"),
		chromedp.Evaluate(`(({ elements }) => { setDateField(elements.requestedDay, '2031-03-04'); elements.requestedTime.value = '08:00'; })(document.querySelector('#form-change'))`, nil),
		p.click("#change-submit"))
	p.waitForText("#toast", "Change added")
	p.waitEvaluates("where that leads", screenAndAddress, "change #changes/1")
	p.waitForText("#change-facts", "Rack 4, at the top.")
	p.waitEvaluates("what it is", `[...document.querySelectorAll('#change-facts dd')].slice(0, 6).map((fact) => fact.textContent).join(' | ')`,
		"requested | 4 high | 3 normal | 4 high | System Administrator | 03/04/2031, 08:00 AM")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "changes #changes")

	p.pressRowOf("#table-change", "Replace the core switch")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("correct it", p.click("#change-edit"), chromedp.WaitVisible("#form-change", chromedp.ByID))
	p.waitEvaluates("the form holding it", `(`+inTheChangeForm+` + ' | ' + document.title).replaceAll(openChangeShown.number, 'N')`,
		"Change (Change#N – Replace the core switch) | Replace the core switch | 3 normal | 4 high | 4 high | System Administrator | nobody | "+
			"2031-03-04 | 08:00 | Rack 4, at the top. |  | Replace the core switch – Change#N – QubitDesk")

	p.run("note what is sent", chromedp.Evaluate(`(() => {
		const real = api;
		window.sent = [];
		window.api = (path, options) => {
			if (options?.method === 'PUT') sent.push(Object.keys(JSON.parse(options.body)).sort().join(' '));

			return real(path, options);
		};
	})()`, nil))
	p.writeInTheChangeForm("title", "Replace both core switches")
	p.run("send it", p.click("#change-submit"))
	p.waitForText("#change-heading", "Replace both core switches")
	p.waitEvaluates("what was sent of it", "sent.join(', ')", "title version")

	p.run("take back what can be taken back", p.click("#change-edit"), chromedp.WaitVisible("#form-change", chromedp.ByID),
		p.chooseOption(`#form-change [name="managerId"]`, ""), p.chooseOption(`#form-change [name="priorityId"]`, ""),
		chromedp.Evaluate(`(({ elements }) => { setDateField(elements.requestedDay, ''); elements.requestedTime.value = ''; })(document.querySelector('#form-change'))`, nil))
	p.writeInTheChangeForm("description", "")
	p.run("send that", p.click("#change-submit"))
	p.waitForText("#change-facts", "Change managernobody")
	p.waitEvaluates("what was sent of that", "sent.at(-1)", "clearManager clearPriority clearRequestedAt description version")

	if says := p.text("#change-facts"); strings.Contains(says, "Requested for") || strings.Contains(says, "Rack 4") {
		t.Errorf("a moment and a description taken away are still said: %q", says)
	}

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from the corrected change", screenAndAddress, "changes #changes")
	p.waitForText("#table-change tbody", "Replace both core switches")
}

// The priority a change is given follows from its category and impact, so the form lets go of the
// one it holds as soon as either is chosen anew - what the server would do with it - and keeps one
// that is chosen after that.
func TestAChangesPriorityFollowsItsCategoryAndImpactUntilOneIsChosen(t *testing.T) {
	t.Parallel()

	const (
		ranks  = `['categoryId', 'impactId', 'priorityId'].map((name) => document.querySelector('#form-change').elements[name].selectedOptions[0]?.textContent).join(' | ')`
		impact = `#form-change [name="impactId"]`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)
	p.goToAddress("changes/1/edit")
	p.waitEvaluates("how the change ranks", ranks, "4 high | 4 high | 4 high")

	// A key rather than a value set from a script, which the form tells from a draft put back.
	p.run("another impact", chromedp.Focus(impact, chromedp.ByQuery), chromedp.KeyEvent("5"))
	p.waitEvaluates("how it ranks under another impact", ranks, "4 high | 5 very high | from category and impact")
	p.run("a priority of its own", p.chooseOptionByText(`#form-change [name="priorityId"]`, "1 very low"))
	p.reload()
	p.waitEvaluates("what was begun after a reload", ranks, "4 high | 5 very high | 1 very low")
	p.run("send it", p.click("#change-submit"))
	p.waitForText("#change-facts", "Priority1 very low")
}

// What is no longer offered stays in the change that has it and is not chosen anew: the form that
// corrects the change holds it, and the one for another like it starts in the middle of the scale,
// ranked by the matrix.
func TestWhatIsNoLongerOfferedStaysInTheChangeThatHasIt(t *testing.T) {
	t.Parallel()

	const ranks = `['categoryId', 'impactId', 'priorityId'].map((name) => document.querySelector('#form-change').elements[name].selectedOptions[0]?.textContent).join(' | ')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges + `for (const list of ['Category', 'Impact', 'Priority']) {
			await api('/general-catalog/' + await aValueOf(list, '4-high'), { method: 'PUT', body: JSON.stringify({ valid: false }) });
		}`)
	p.goToAddress("changes/1/edit")
	p.waitEvaluates("how the change ranks", ranks, "4 high | 4 high | 4 high")
	p.goToAddress("changes/1/copy")
	p.waitEvaluates("how one like it ranks", ranks, "3 normal | 3 normal | from category and impact")
	p.waitEvaluates("whether one like it is offered what is retired", `['categoryId', 'impactId', 'priorityId'].map((name) =>
		[...document.querySelector('#form-change').elements[name].options].some((option) => option.textContent === '4 high')).join()`, "false,false,false")
}

// A change moves on from its screen, to the states its own allows and no others, until one ends
// it, and the list goes with it: it is gone from what goes on, and among all there are its line
// says where it ended.
func TestAChangeMovesOnUntilAStateEndsIt(t *testing.T) {
	t.Parallel()

	const stands = `document.querySelector('#change-facts dd').textContent + ' > ' + (document.querySelector('#form-change-move').checkVisibility()
		? [...document.querySelector('#form-change-move').elements.stateId.options].map((state) => state.textContent).join(', ') : 'nowhere')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/changes', { title: 'Replace the core switch' });`)
	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.waitEvaluates("where it may move on to", stands, "requested > rejected, retracted, pending approval, in progress")
	p.run("reject it", p.chooseOptionByText(`#form-change-move [name="stateId"]`, "rejected"), p.click(`#form-change-move button`))
	p.waitForText("#toast", "Change moved on")
	p.waitEvaluates("where it stands once a state ended it", stands, "rejected > nowhere")
	p.run("back to the list", p.click("#change-close"))
	p.waitEvaluates("what goes on without it", changesListed, "Open changes · 0 changes | #changes | No changes.")
	p.pickBeside(changePicks, "All changes")
	p.waitEvaluates("its line among all there are", `document.querySelector('#table-change tbody [data-column="state"]')?.textContent ?? 'none'`, "rejected")
}

// A change like another starts with what that one says, under a title of its own, for no moment yet, ranked as that one is and in
// the state every change starts in - and takes over its work orders where somebody wants them: every one, or planned from the
// moment its maker says. What was begun of it outlasts a reload, and the one it is like stays as it was. An answer that comes once
// its reader has gone on draws nothing, and what was begun like a change outlasts the change.
func TestAChangeIsDuplicatedWithItsWorkOrders(t *testing.T) {
	t.Parallel()

	const (
		says   = " | 4 high | 4 high | 4 high | System Administrator | nobody |  |  | Rack 4, at the top.\nAt night. | It is out of support."
		orders = `[...document.querySelectorAll('#table-workorder tbody tr')].map((row) => ['title"] a', 'state"]', 'planned"]']
			.map((part) => row.querySelector('[data-column="' + part)?.textContent).join(' ')).join(' | ')`
		offered = `(({ elements }) => [document.querySelector('#change-orders').checkVisibility() && document.querySelector('#change-orders-said').textContent,
			elements.withOrders.checked, document.querySelector('#change-plan').checkVisibility(), elements.planDay.value, elements.planTime.value].join(' | '))(document.querySelector('#form-change'))`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges + `await api('/changes/1', { method: 'PUT', body: JSON.stringify({ stateId: (await api('/changes/1')).nextStateIds[0] }) });`)
	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("one like it", p.click("#change-copy"), chromedp.WaitVisible("#form-change", chromedp.ByID))
	p.waitEvaluates("the form for one like it", inTheChangeForm+` + ' | ' + [location.hash, document.activeElement.name, document.title].join(' | ')`,
		"Add a change | Copy of Replace the core switch"+says+" | #changes/1/copy | title | New change – QubitDesk")
	p.waitEvaluates("the work orders it is offered", offered, "Take the work orders over (2) | true | true |  | ")

	p.writeInTheChangeForm("title", "Replace the switch in the shed")
	p.run("plan it", chromedp.Evaluate(`(({ elements }) => {
		setDateField(elements.planDay, '2031-05-06');
		elements.planTime.value = '18:30';
		elements.planTime.dispatchEvent(new Event('input', { bubbles: true }));
	})(document.querySelector('#form-change'))`, nil))
	p.reload()
	p.waitEvaluates("what was begun of it after a reload", inTheChangeForm, "Add a change | Replace the switch in the shed"+says)
	p.waitEvaluates("its plan after a reload", offered, "Take the work orders over (2) | true | true | 2031-05-06 | 18:30")
	p.run("make it", p.click("#change-submit"))
	p.waitForText("#toast", "Change added")
	p.waitEvaluates("where that leads", screenAndAddress, "change #changes/3")
	p.waitEvaluates("the state of the new one", `document.querySelector('#change-facts dd').textContent`, "requested")
	p.waitEvaluates("its work orders", orders, "Rack the new one created 05/06/2031, 06:30 PM to 08:30 PM | Tell the offices created –")

	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.waitEvaluates("the work orders of the one it is like", orders, "Rack the new one created 03/03/2031, 09:00 PM to 11:00 PM | Tell the offices created –")

	p.run("one like it without them", p.click("#change-copy"), chromedp.WaitVisible("#form-change", chromedp.ByID),
		chromedp.Click(`#change-orders .switch`, chromedp.ByQuery))
	p.waitEvaluates("what is offered without them", offered, "Take the work orders over (2) | false | false |  | ")
	p.run("make that", p.click("#change-submit"))
	p.waitEvaluates("where that leads", screenAndAddress, "change #changes/4")
	p.waitForText("#change-heading", "Copy of Replace the core switch")
	p.waitForText("#table-workorder tbody", "No work orders yet.")

	// Neither has one without work orders any to take over, nor one whose work orders are planned for no moment a start to plan them from.
	p.goToAddress("changes/2/copy")
	p.waitForValue(`#form-change [name="title"]`)
	p.waitEvaluates("what one without work orders offers", offered, "false | true | false |  | ")
	p.makeThroughTheAPI(`await send('/changes/2/work-orders', { title: 'Ask for it' });`)
	p.run("throw it away", p.click("#change-cancel"))
	p.waitEvaluates("where throwing it away leads", screenAndAddress, "change #changes/2")
	p.goToAddress("changes/2/copy")
	p.waitEvaluates("what one planned for no moment offers", offered, "Take the work orders over (1) | true | false |  | ")
	p.run("throw that away", p.click("#change-cancel"))

	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.holdTheAnswerTo("/changes/1")
	p.run("another like it", p.click("#change-copy"))
	p.awaitTheHeldRequest()
	p.run("on to the knowledge base", p.openScreen("faq"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress+` + document.querySelector('#toast').textContent`, "faq #faq")

	p.goToAddress("changes/2/copy")
	p.waitEvaluates("one like the other", `document.querySelector('#form-change').elements.title.value`, "Copy of Renew the certificate")
	p.writeInTheChangeForm("title", "Renew the other certificate")
	p.lose("/changes/2")
	p.reload()
	p.waitEvaluates("what was begun like a change deleted since", inTheChangeForm+` + `+offered,
		"Add a change | Renew the other certificate | 3 normal | 3 normal | 3 normal | nobody | nobody |  |  |  | false | true | false |  | ")
}

// What was begun in the change's form outlasts a reload and a look at something else, each for the
// change it was begun for, and Cancel gives it up and leads back.
func TestWhatWasBegunOfAChangeOutlastsAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)

	const title = `document.querySelector('#form-change').elements.title.value`

	holds := func(address, heading, want string) {
		t.Helper()
		p.goToAddress(address)
		p.waitForText("#change-form-title", heading)
		p.waitEvaluates("what the form on "+address+" holds", title, want)
	}

	holds("changes/new", "Add a change", "")
	p.writeInTheChangeForm("title", "A third")
	p.run("rank it", p.chooseOptionByText(`#form-change [name="impactId"]`, "5 very high"))
	p.goToAddress("changes")
	p.waitEvaluates("where somebody who looks something up goes", screenAndAddress, "changes #changes")
	holds("changes/new", "Add a change", "A third")
	holds("changes/1/edit", "Replace the core switch", "Replace the core switch")
	p.writeInTheChangeForm("title", "Replace both core switches")
	holds("changes/2/edit", "Renew the certificate", "Renew the certificate")
	holds("changes/new", "Add a change", "A third")
	p.reload()
	p.waitEvaluates("the new one after a reload", inTheChangeForm,
		"Add a change | A third | 3 normal | 5 very high | from category and impact | nobody | nobody |  |  |  | ")
	holds("changes/1/edit", "Replace the core switch", "Replace both core switches")

	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("correct it", p.click("#change-edit"))
	p.waitEvaluates("the correction begun", title, "Replace both core switches")
	p.run("give it up", p.click("#change-cancel"))
	p.waitEvaluates("where giving up leads", screenAndAddress, "change #changes/1")
	holds("changes/1/edit", "Replace the core switch", "Replace the core switch")
	holds("changes/new", "Add a change", "A third")
}

// The form speaks the language chosen while it is begun, its heading and its choices, with
// everything filled in as it was.
func TestAChangesFormSpeaksTheLanguageChosenWhileItIsBegun(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)
	p.goToAddress("changes/1/copy")
	p.waitForText("#change-form-title", "Add a change")
	p.writeInTheChangeForm("title", "A third")
	p.run("ranked by the matrix, for nobody", p.chooseOption(`#form-change [name="priorityId"]`, ""),
		p.chooseOption(`#form-change [name="managerId"]`, ""))
	p.chooseLanguage("de")

	const german = "Einen Change anlegen | A third | 4 hoch | 4 hoch | nach Kategorie und Auswirkung | niemand | niemand |  |  | " +
		"Rack 4, at the top.\nAt night. | It is out of support. | Arbeitsaufträge übernehmen (2)"

	said := inTheChangeForm + ` + ' | ' + document.querySelector('#change-orders-said').textContent`

	p.waitEvaluates("the form in German, while it is not on screen", said, german)
	p.goToAddress("changes/1/copy")
	p.waitEvaluates("the form in German", said, german)
}

// Whoever only reads the changes is offered nothing that alters one, and is told so where an
// address asks for that.
func TestAChangeIsChangedByWhoeverWorksOnThem(t *testing.T) {
	t.Parallel()

	const readOnly = "You may read the changes, but not change them."

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges)
	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")

	if offers := p.actionsOffered("#change-actions"); !slices.Equal(offers, []string{"Edit", "Duplicate", "New work order", "Edit links", "Delete"}) {
		t.Errorf("whoever works on the changes is offered %q at one", offers)
	}

	p.waitEvaluates("what the bar begins", whatTheBarBegins, "Change | New: Change | #changes/new | "+everyRecord)

	p.becomeColleague("Change Reader", "Agent User")
	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.waitForText("#table-workorder tbody", "Rack the new one")

	for _, control := range []string{"#change-actions", "#form-change-move", "#form-change-link", "#create"} {
		if p.visible(control) {
			t.Errorf("whoever only reads the changes is offered %s", control)
		}
	}

	for _, asked := range []struct{ address, leads string }{
		{"changes/1/edit", "change #changes/1"},
		{"changes/new", "changes #changes"},
		{"changes/1/copy", "changes #changes"},
	} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(asked.address)
		p.waitWhereItLeads("the form at "+asked.address, asked.leads, readOnly)
	}
}

// A change goes from its own screen with its work orders, once that was asked, and the reader is
// led to the list it is gone from - unless they went on before the answer came, who stay where
// they went.
func TestAChangeIsDeletedFromItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges + `await send('/changes', { title: 'Move the printers' });`)

	const (
		sure   = `.confirm-actions button.danger`
		listed = `[...document.querySelectorAll('#table-change tbody a')].map((title) => title.textContent).sort().join()`
	)

	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("delete it", p.click("#change-delete"), chromedp.WaitVisible(".confirm-card", chromedp.ByQuery))

	if asked := p.text(".confirm-card"); !strings.Contains(asked, " – Replace the core switch goes with its work orders and its links.") {
		t.Errorf("deleting a change asks %q", asked)
	}

	p.run("rather not", p.click(`.confirm-actions button.secondary`))
	p.waitGone(".confirm-overlay")
	p.waitEvaluates("a change nobody deleted after all", screenAndAddress, "change #changes/1")

	p.run("delete it after all", p.click("#change-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", "Change deleted")
	p.waitEvaluates("where that leads", screenAndAddress, "changes #changes")
	p.waitEvaluates("what is left in the list", listed, "Move the printers,Renew the certificate")

	p.goToAddress("changes/2")
	p.waitForText("#change-heading", "Renew the certificate")
	p.holdTheAnswerTo("DELETE /changes/2")
	p.run("delete the next", p.click("#change-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.awaitTheHeldAnswer()
	p.goToAddress("changes/3")
	p.waitForText("#change-heading", "Move the printers")
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Change deleted")
	p.waitEvaluates("what is left after that", listed, "Move the printers")
	p.waitEvaluates("where the reader stays", screenAndAddress, "change #changes/3")
}

// On a telephone a change and its form fit: nothing on them is wider than the screen, whatever
// the change is called and says, and whatever can be pressed is large enough for a finger.
func TestOnATelephoneAChangeIsReadAndWritten(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.NewReplacer("Replace the core switch", "Replace the core switch of the "+strings.Repeat("office", 12),
		"Rack 4,", strings.Repeat("rack", 40)).Replace(twoChanges))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	for _, c := range []struct{ address, view, heading string }{
		{"changes/1", "#view-change", "#change-heading"},
		{"changes/1/edit", "#view-change-form", "#change-form-title"},
		{"changes/1/copy", "#view-change-form", "#change-orders-said"},
	} {
		p.goToAddress(c.address)
		p.waitShown(c.heading)
		p.waitEvaluates("how far #"+c.address+" is wider than the screen", `String(document.documentElement.scrollWidth - innerWidth)`, "0")

		if small := p.tooSmallToPress(c.view); len(small) > 0 {
			t.Errorf("on #%s these are too small for a finger: %q", c.address, small)
		}

		p.saveShot(t, strings.ReplaceAll(c.address, "/", "-")+"-phone.png")
	}
}
