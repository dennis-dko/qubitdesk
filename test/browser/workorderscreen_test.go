//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// aChangeInTwoSteps makes a change carried out in two work orders: the first says everything a
// plan can, the second what it has to and is of another type. A second change has none yet.
const aChangeInTwoSteps = aValueOf + `
	const { id: swap } = await send('/changes', { title: 'Replace the core switch' });
	await send('/changes/' + swap + '/work-orders', { title: 'Rack the new one', instruction: 'Rack 4, at the top.\nLeave the old one in.',
		agentId: me.user.id, plannedStartAt: '2031-03-03T20:00:00Z', plannedEndAt: '2031-03-03T22:00:00Z', plannedMinutes: 90 });
	await send('/changes/' + swap + '/work-orders', { title: 'Tell the offices', workOrderTypeId: await aValueOf('WorkOrder::Type', 'approval') });
	await send('/changes', { title: 'Renew the certificate' });
`

// thePlan is what the open change's table says of its work orders, line by line.
const thePlan = `[...document.querySelectorAll('#table-workorder > tbody > tr:not(.fold-out)')].map((row) =>
	['number', 'title', 'state', 'agent', 'planned', 'ran', 'accounted'].map((column) =>
		[...row.querySelector('[data-column="' + column + '"]')?.childNodes ?? []].map((part) => part.textContent).join(' ').trim()).join(' | ')).join('\n')`

// rackIt and tellThem are the lines of the two work orders as they were made.
const (
	rackIt   = "1 | Rack the new one work order | created | System Administrator | 03/03/2031, 09:00 PM to 11:00 PM | – | 0 of 90 min"
	tellThem = "2 | Tell the offices approval | created | – | – | – | –"
)

// theLineInHand is the screen and its address, the work order at whose line the focus is, and
// those whose lines are folded out.
const theLineInHand = `[` + screenAndAddress + `, document.activeElement.closest('tr')?.querySelector('[data-column="title"] a')?.textContent ?? document.activeElement.id,
	[...document.querySelectorAll('#table-workorder [data-fold-out][aria-expanded="true"]')].map((arrow) => arrow.dataset.foldOut).join()].join(' | ')`

// underTheLine is what is folded out under a work order's line, by its id: its facts, and where
// it may move on to.
func underTheLine(id string) string {
	return `[...document.querySelector('#table-workorder-` + id + ` .fold-out-sheet')?.children ?? []].map((part) => {
		if (part.matches('dl')) return [...part.children].map((fact) => [...fact.children].map((piece) => piece.textContent).join(': ')).join(' | ');
		const states = part.querySelector('select');
		return states ? states.closest('label').firstChild.textContent + ': ' + [...states.options].map((state) => state.textContent).join(', ') : part.textContent;
	}).join('\n')`
}

// inTheWorkOrderForm is what the form of a work order is headed with and asks for, field by field
// in the order they stand in.
const inTheWorkOrderForm = `[document.querySelector('#workorder-form-title').textContent, ...[...document.querySelector('#form-workorder').elements]
	.filter((field) => field.name && field.name !== 'id' && !field.matches(':disabled, fieldset'))
	.map((field) => field.selectedOptions?.[0]?.textContent ?? field.value)].join(' | ')`

// askedOfAWorkOrder is what the form cannot be sent without as it stands, by the names of the boxes
// that are seen.
const askedOfAWorkOrder = `[...document.querySelector('#form-workorder').elements].filter((field) => field.required && field.type !== 'date' &&
	!field.matches(':disabled') && field.checkVisibility()).map((field) => field.name || field.getAttribute('aria-label')).join(' | ')`

// writeInTheWorkOrderForm writes one of the form's fields as typing would.
func (p *page) writeInTheWorkOrderForm(field, words string) {
	p.t.Helper()

	p.searchFor(`#form-workorder [name="`+field+`"]`, words)
}

// sayWhenInTheWorkOrderForm says a moment in the form, by its field and as a day and a time, or
// takes it away where both are empty.
func (p *page) sayWhenInTheWorkOrderForm(field, day, time string) {
	p.t.Helper()

	p.run("say when in "+field, chromedp.Evaluate(`(({ elements }) => {
		setDateField(elements.`+field+`Day, '`+day+`');
		elements.`+field+`Time.value = '`+time+`';
		elements.`+field+`Time.dispatchEvent(new Event('input', { bubbles: true }));
	})(document.querySelector('#form-workorder'))`, nil))
}

// A work order is a line of its change's plan: which it is and of what type, how it stands, who
// carries it out, when it is planned and ran, and how long it took of how long it was planned to.
// What is to be done and who wrote that down folds out under the line, with where it may move on
// to. Its title is a link that leads to it there, wherever it is followed from.
func TestAWorkOrderIsReadUnderItsLine(t *testing.T) {
	t.Parallel()

	const nothingWritten = "Neither what is to be done nor what was done is written down.\n"

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.waitEvaluates("the plan", thePlan, rackIt+"\n"+tellThem)
	p.waitEvaluates("how many there are", `document.querySelector('#change-workorders h2').textContent`, "Work orders (2)")

	var made string

	p.run("when they were made", chromedp.Evaluate(`fmtMoment(openChangeShown.orders[0].createdAt)`, &made))

	written := "Created: " + made + " | Created by: System Administrator | Changed: " + made + " | Changed by: System Administrator\n" +
		"Move it on to: accepted, canceled"

	p.run("read on in the first", p.click(`#table-workorder [data-fold-out="1"]`))
	p.waitEvaluates("what it says", underTheLine("1"), "Instruction: Rack 4, at the top.\nLeave the old one in. | "+written)
	p.run("and in the second", p.click(`#table-workorder [data-fold-out="2"]`))
	p.waitEvaluates("what that says", underTheLine("2"), nothingWritten+written)
	p.waitEvaluates("both stand open", theLineInHand, "change #changes/1 | Tell the offices | 1,2")
	p.run("the first away again", p.click(`#table-workorder [data-fold-out="1"]`))
	p.waitEvaluates("what is left open", theLineInHand, "change #changes/1 | Rack the new one | 2")

	p.run("press its title", p.click(`#table-workorder a[href="#changes/1/1"]`))
	p.waitEvaluates("where its title leads", theLineInHand, "change #changes/1 | Rack the new one | 1,2")
	p.goToAddress("changes/2")
	p.waitForText("#table-workorder tbody", "No work orders yet.")
	p.goToAddress("changes/1/2")
	p.waitEvaluates("where an address leads", theLineInHand, "change #changes/1 | Tell the offices | 2")
	p.goToAddress("welcome")
	p.goToAddress("changes/1/404")
	p.waitEvaluates("where one of none leads", theLineInHand, "change #changes/1 | change-heading | 2")
}

// Every address of a work order can be typed, followed from elsewhere or come back to by a reload,
// and one that names none of its change leads to the change, saying so.
func TestAWorkOrdersAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)

	p.followEach([]addressed{
		{"changes/1/1", "change #changes/1", "Replace the core switch"},
		{"changes/1/1/edit", "workorder-form #changes/1/1/edit", "Work order (1 – Rack the new one)"},
		{"changes/1/1/copy", "workorder-form #changes/1/1/copy", "Add a work order"},
		{"changes/1/new", "workorder-form #changes/1/new", "Add a work order"},
		{"changes/2/1/edit", "change #changes/2", "Renew the certificate"},
		{"changes/404/new", "changes #changes", ""},
		{"changes/404/1/edit", "changes #changes", ""},
		{"changes/1/1/nonsense", "changes #changes", ""},
	})

	for _, address := range []string{"changes/2/1/edit", "changes/2/1/copy", "changes/1/404/edit"} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(address)
		p.waitWhereItLeads("#"+address, "change #"+address[:len("changes/1")], "There is nothing at this address.")
	}
}

// A work order is made and corrected in a form of its own, which says what change it is for and
// leads back to its line there. Both ends of a plan are asked for as soon as one is given. A
// correction sends what was changed in it and nothing else, so that it takes back nothing a
// colleague wrote meanwhile, and takes away what was emptied.
func TestAWorkOrderIsMadeAndCorrectedInAFormOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.goToAddress("changes/2")
	p.waitForText("#change-heading", "Renew the certificate")
	p.run("another work order", p.click("#change-new-workorder"), chromedp.WaitVisible("#form-workorder", chromedp.ByID))
	p.waitEvaluates("the form for one", inTheWorkOrderForm, "Add a work order |  | work order | nobody |  |  |  |  |  | ")
	p.waitEvaluates("where that is", whereTheReaderIs, "workorder-form #changes/2/new |  | New work order – QubitDesk")
	p.waitEvaluates("what is in hand", `document.activeElement.name`, "title")
	p.waitEvaluates("the change it is for", `(([link]) => link.hash + ' ' + link.textContent.split(' – ')[1])(document.querySelectorAll('#workorder-of a'))`,
		"#changes/2 Renew the certificate")

	p.waitEvaluates("what it cannot do without", askedOfAWorkOrder, "title")
	p.writeInTheWorkOrderForm("title", "Order it")
	p.sayWhenInTheWorkOrderForm("plannedStart", "2031-05-06", "18:30")
	p.waitEvaluates("what it cannot do without once a start is planned", askedOfAWorkOrder, "title | Planned start | Planned end")
	p.run("save it without an end", p.click("#workorder-submit"))
	p.waitEvaluates("what is asked for then", screenAndAddress+` + ' | ' + document.activeElement.getAttribute('aria-label')`,
		"workorder-form #changes/2/new | Planned end")
	p.sayWhenInTheWorkOrderForm("plannedEnd", "2031-05-06", "20:00")
	p.run("save it", p.click("#workorder-submit"))
	p.waitForText("#toast", "Work order added")
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/2 | Order it | 3")
	p.waitEvaluates("the plan", thePlan, "1 | Order it work order | created | – | 05/06/2031, 06:30 PM to 08:00 PM | – | –")
	p.waitForText("#change-facts", "Planned05/06/2031, 06:30 PM to 08:00 PM")

	p.goToAddress("changes/1/1/edit")
	p.waitEvaluates("the form that corrects one", inTheWorkOrderForm, "Work order (1 – Rack the new one) | Rack the new one | work order | System Administrator | 90 | "+
		"2031-03-03 | 21:00 | 2031-03-03 | 23:00 | Rack 4, at the top.\nLeave the old one in. | created |  |  |  |  |  | ")
	p.waitEvaluates("what the tab says", `document.title`, "Rack the new one – Work order 1 – QubitDesk")
	p.makeThroughTheAPI(`await api('/work-orders/1', { method: 'PUT', body: JSON.stringify({ instruction: 'Rack 5.', report: 'Unpacked.' }) });`)
	p.writeInTheWorkOrderForm("title", "Rack both")
	p.run("for nobody", p.chooseOption(`#form-workorder [name="agentId"]`, ""))
	p.sayWhenInTheWorkOrderForm("plannedStart", "", "")
	p.sayWhenInTheWorkOrderForm("plannedEnd", "", "")
	p.waitEvaluates("what it cannot do without once nothing is planned", askedOfAWorkOrder, "title")
	p.run("save the correction", p.click("#workorder-submit"))
	p.waitForText("#toast", "Work order saved")
	p.waitEvaluates("where the correction leads", theLineInHand, "change #changes/1 | Rack both | 1")
	p.waitEvaluates("the plan once it is corrected", thePlan, "1 | Rack both work order | created | – | – | – | 0 of 90 min\n"+tellThem)
	p.waitForText("#table-workorder-1", "Rack 5.")
	p.waitForText("#table-workorder-1", "Unpacked.")

	p.goToAddress("changes/1/2/edit")
	p.waitForText("#workorder-form-title", "Tell the offices")
	p.run("give it up", p.click("#workorder-cancel"))
	p.waitEvaluates("where giving it up leads", screenAndAddress, "change #changes/1")
}

// When a work order ran and how long it took is written beside its report. The start is asked for
// where only an end is given; the end alone can be taken away again, once more is to be done; and
// the minutes are added to those accounted before, once however often the form is sent, and not
// again with what is saved next.
func TestWhenAWorkOrderRanIsSaidWithItsReport(t *testing.T) {
	t.Parallel()

	const accounted = `document.querySelector('#workorder-accounted').textContent`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.goToAddress("changes/1/1/edit")
	p.waitForText("#workorder-form-title", "Rack the new one")
	p.sayWhenInTheWorkOrderForm("actualEnd", "2031-03-03", "22:15")
	p.waitEvaluates("what it cannot do without once it ended", askedOfAWorkOrder, "title | Planned start | Planned end | Actual start | Actual end")
	p.sayWhenInTheWorkOrderForm("actualStart", "2031-03-03", "21:05")
	p.writeInTheWorkOrderForm("minutes", "70")
	p.writeInTheWorkOrderForm("report", "Racked and cabled.")
	p.waitEvaluates("what becomes of the minutes", accounted, "What is entered here is added to the 0 minutes accounted so far.")
	p.holdTheAnswerTo("GET /changes/1/work-orders")

	for _, press := range []string{"save the report", "save it again, while its change is still being read"} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.run(press, p.click("#workorder-submit"))
		p.waitForText("#toast", "Work order saved")
	}

	p.answerTheHeldRequest()
	p.waitEvaluates("how it ran", thePlan, strings.Replace(rackIt, "– | 0 of", "03/03/2031, 09:05 PM to 10:15 PM | 70 of", 1)+"\n"+tellThem)
	p.waitForText("#change-facts", "Accounted70 minutes")

	p.run("go on with it", p.click(`#table-workorder tbody tr:first-child [data-action="edit"]`))
	p.waitEvaluates("the minutes, which are accounted by now", `document.querySelector('#form-workorder').elements.minutes.value + ' | ' + `+accounted,
		" | What is entered here is added to the 70 minutes accounted so far.")
	p.run("ask what becomes of them", p.click("#form-workorder .help-mark"))
	p.waitShown("#workorder-account-help")
	p.run("and go on", p.click("#workorder-form-title"))
	p.writeInTheWorkOrderForm("report", "Racked. The cabling follows.")
	p.sayWhenInTheWorkOrderForm("actualEnd", "", "")
	p.run("save that", p.click("#workorder-submit"))
	p.waitForText("#table-workorder-1", "The cabling follows.")
	p.waitEvaluates("how it runs", thePlan, strings.Replace(rackIt, "– | 0 of", "since 03/03/2031, 09:05 PM | 70 of", 1)+"\n"+tellThem)
}

// A work order moves on under its line to the states its own allows. What is being chosen there
// stays while the change is read again, as long as the work order says what it said, and what
// stands under it is laid anew once it moved, with the focus at its line.
func TestAWorkOrderMovesOnUnderItsLine(t *testing.T) {
	t.Parallel()

	const states = `#table-workorder-1 .record-move select`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.goToAddress("changes/1/1")
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/1 | Rack the new one | 1")
	p.run("choose where it goes", p.chooseOptionByText(states, "canceled"))
	p.makeThroughTheAPI(`await api('/work-orders/2', { method: 'PUT', body: JSON.stringify({ title: 'Tell every office' }) });`)
	p.waitForText("#table-workorder tbody", "Tell every office")
	p.waitEvaluates("what is chosen since", `document.querySelector('`+states+`').selectedOptions[0].textContent`, "canceled")
	p.run("accept it", p.chooseOptionByText(states, "accepted"), p.click(`#table-workorder-1 .record-move button`))
	p.waitForText("#toast", "Work order moved on")
	p.waitEvaluates("how it stands", thePlan, strings.Replace(rackIt, "created", "accepted", 1)+"\n"+strings.Replace(tellThem, "the offices", "every office", 1))
	p.waitEvaluates("where it may go from there", `[...document.querySelector('`+states+`').options].map((state) => state.textContent).join(', ')`, "ready, canceled")
	p.waitEvaluates("where the reader is", theLineInHand, "change #changes/1 | Rack the new one | 1")
	p.run("cancel it", p.chooseOptionByText(states, "canceled"), p.click(`#table-workorder-1 .record-move button`))
	p.waitEvaluates("where one that is canceled may go", `String(document.querySelector('`+states+`'))`, "null")
}

// What can be done with a work order waits behind the menu of its line, beside the arrow, and at
// the bar once it is ticked: another like it, for no moment yet, it alone as a line of a file, and
// its end, asked for first, after which the plan and the effort of its change go by the rest.
func TestWhatCanBeDoneWithAWorkOrderWaitsAtItsLine(t *testing.T) {
	t.Parallel()

	const (
		line = `#table-workorder tbody tr:first-child`
		like = "Add a work order | Copy of Rack the new one | work order | System Administrator | 90 |  |  |  |  | Rack 4, at the top.\nLeave the old one in."
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	saved := p.takeDownloads()
	p.goToAddress("changes/1")
	p.waitEvaluates("the plan", thePlan, rackIt+"\n"+tellThem)

	if menu := p.readRowMenu(line); strings.Join(menu.Items, " ") != "edit copy delete" || menu.Marked != len(menu.Items) || !menu.Apart {
		t.Errorf("the menu of a work order holds %q, %d of them with a mark, what deletes it apart: %v", menu.Items, menu.Marked, menu.Apart)
	}

	p.waitEvaluates("how its menu stands to its arrow", `(([more, arrow]) => (Math.abs(more.top + more.bottom - arrow.top - arrow.bottom) < 4) + ' ' + (more.right <= arrow.left))(
		['.row-more', '.lane-fold'].map((part) => document.querySelector('`+line+` ' + part).getBoundingClientRect()))`, "true true")

	p.tickOf("#table-workorder", "Rack the new one")
	p.waitEvaluates("what it is for", whatTheTickedAreFor("#change-workorders"), "1 selected | Duplicate | CSV export | Delete selected")
	p.run("save it alone", p.click(`#change-workorders .bulk-bar.shown [data-for-ticked="csv"]`))

	if _, holds := saved.next(".csv"); string(holds) != "\ufeff"+`"No.","Title","State","Agent","Planned","Ran","Accounted"`+"\r\n"+
		`"1","Rack the new one (work order)","created","System Administrator","03/03/2031, 09:00 PM to 11:00 PM","","0 of 90 min"`+"\r\n" {
		t.Errorf("the file of one work order holds\n%s", holds)
	}

	p.run("another like it", p.click(`#change-workorders .bulk-bar.shown [data-for-ticked="copy"]`))
	p.waitEvaluates("the form for one like it", inTheWorkOrderForm, like)
	p.waitEvaluates("where that is", screenAndAddress, "workorder-form #changes/1/1/copy")
	p.run("give it up", p.click("#workorder-cancel"))
	p.waitEvaluates("where giving it up leads", screenAndAddress, "change #changes/1")
	p.run("another like it from its line", p.click(line+` [data-action="copy"]`))
	p.waitEvaluates("the form for one like it from its line", inTheWorkOrderForm, like)
	p.run("make it", p.click("#workorder-submit"))
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/1 | Copy of Rack the new one | 3")
	p.waitForText("#change-facts", "Planned effort180 minutes")

	p.run("be rid of the first", p.click(line+` [data-action="delete"]`), chromedp.WaitVisible(".confirm-card", chromedp.ByQuery))
	p.waitForText(".confirm-card", "1 – Rack the new one goes, with its report and the time accounted on it.")
	p.run("yes", p.click(".confirm-actions button.danger"))
	p.waitForText("#toast", "Work order deleted")
	p.waitEvaluates("the plan without it", thePlan,
		"1 | Tell the offices approval | created | – | – | – | –\n2 | Copy of Rack the new one work order | created | System Administrator | – | – | 0 of 90 min")
	p.waitForText("#change-facts", "Planned effort90 minutes")
}

// What was begun of a work order outlasts a reload and a look at something else, each for the one
// it was begun for, and one begun like another outlasts that one. An answer that comes once its
// reader has gone on draws nothing.
func TestWhatWasBegunOfAWorkOrderOutlastsAReload(t *testing.T) {
	t.Parallel()

	const title = `document.querySelector('#form-workorder').elements.title.value`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)

	holds := func(address, want string) {
		t.Helper()
		p.goToAddress(address)
		p.waitEvaluates("what the form on "+address+" holds", screenAndAddress+` + ' | ' + `+title, "workorder-form #"+address+" | "+want)
	}

	holds("changes/1/new", "")
	p.writeInTheWorkOrderForm("title", "Unpack it")
	p.sayWhenInTheWorkOrderForm("plannedStart", "2031-05-06", "18:30")
	holds("changes/2/new", "")
	holds("changes/1/1/edit", "Rack the new one")
	p.writeInTheWorkOrderForm("title", "Rack both")
	holds("changes/1/1/copy", "Copy of Rack the new one")
	p.writeInTheWorkOrderForm("title", "Rack the spare")
	holds("changes/1/new", "Unpack it")
	p.reload()
	p.waitEvaluates("the new one after a reload", inTheWorkOrderForm+` + ' | ' + `+askedOfAWorkOrder,
		"Add a work order | Unpack it | work order | nobody |  | 2031-05-06 | 18:30 |  |  |  | title | Planned start | Planned end")
	holds("changes/1/1/edit", "Rack both")
	p.run("give that up", p.click("#workorder-cancel"))
	p.waitEvaluates("where giving it up leads", screenAndAddress, "change #changes/1")
	holds("changes/1/1/edit", "Rack the new one")

	p.goToAddress("changes/1")
	p.waitForText("#change-heading", "Replace the core switch")
	p.holdTheAnswerTo("/changes/1/work-orders")
	p.run("another work order", p.click("#change-new-workorder"))
	p.awaitTheHeldRequest()
	p.run("on to the knowledge base", p.openScreen("faq"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress, "faq #faq")

	p.makeThroughTheAPI(`await api('/work-orders/1', { method: 'DELETE' });`)
	holds("changes/1/1/copy", "Rack the spare")
	p.run("give that up too", p.click("#workorder-cancel"))
	p.waitEvaluates("where giving that up leads", screenAndAddress, "change #changes/1")
	p.goToAddress("changes/1/1/copy")
	p.waitWhereItLeads("one like a work order that is gone", "change #changes/1", "There is nothing at this address.")
}

// Whoever only reads the changes reads the work orders as well, and is offered nothing that alters
// one: not at its line, nor under it, nor at an address, which leads to the change and says why.
func TestWorkOrdersAreOnlyReadByWhoeverReadsTheChanges(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.becomeColleague("Change Reader", "Agent User")
	p.goToAddress("changes/1/1")
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/1 | Rack the new one | 1")
	p.waitForText("#table-workorder-1", "Leave the old one in.")

	var offered []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#change-workorders tbody :is(button, select, input)')].filter((control) => control.checkVisibility())
		.map((control) => control.getAttribute('aria-label') ?? control.textContent))`, &offered)

	if want := []string{
		"Select: 1 – Rack the new one", "Work order 1 – Rack the new one in full", "Select: 2 – Tell the offices", "Work order 2 – Tell the offices in full",
	}; !slices.Equal(offered, want) {
		t.Errorf("whoever only reads the changes is offered %q at the work orders, want %q", offered, want)
	}

	p.tickOf("#table-workorder", "Rack the new one")
	p.waitEvaluates("what one is for", whatTheTickedAreFor("#change-workorders"), "1 selected | CSV export")

	for _, address := range []string{"changes/1/new", "changes/1/1/edit", "changes/1/1/copy"} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(address)
		p.waitWhereItLeads("#"+address, "change #changes/1", "You may read the changes, but not change them.")
	}
}

// On a telephone a work order is read down rather than across, each value behind its word, and
// what can be done with it is large enough for a finger, as is what its form holds.
func TestOnATelephoneAWorkOrderIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("changes/1/1")
	p.waitEvaluates("where that leads", theLineInHand, "change #changes/1 | Rack the new one | 1")

	p.waitEvaluates("what stands before each value", `Object.entries(Object.groupBy(
		[...document.querySelectorAll('#table-workorder tbody tr:first-child > [data-column]')].filter((cell) => cell.checkVisibility()),
		(cell) => ((said) => (said === 'none' ? '""' : said))(getComputedStyle(cell, '::before').content)))
		.map(([before, cells]) => before + ': ' + cells.map((cell) => cell.dataset.column).join(', ')).join(' | ')`,
		`"": number, title, state, says | "Agent: ": agent | "Planned: ": planned | "Accounted: ": accounted`)
	p.waitEvaluates("whether its type stands under its title", `(([title, type]) => String(title.bottom <= type.top))(
		[...document.querySelectorAll('#table-workorder tbody tr:first-child [data-column="title"] > *')].map((part) => part.getBoundingClientRect()))`, "true")
	p.waitEvaluates("how wide the page is", `String(document.documentElement.scrollWidth)`, "360")

	if small := p.tooSmallToPress("#change-workorders"); len(small) > 0 {
		t.Errorf("at the work orders %q are too small for a finger", small)
	}

	p.saveShot(t, "workorder-phone.png")
	p.run("correct it", p.click(`#table-workorder tbody tr:first-child [data-action="edit"]`), chromedp.WaitVisible("#form-workorder", chromedp.ByID))
	p.waitEvaluates("how wide the page of the form is", `String(document.documentElement.scrollWidth)`, "360")

	if small := p.tooSmallToPress("#view-workorder-form"); len(small) > 0 {
		t.Errorf("in the form of a work order %q are too small for a finger", small)
	}
}

// The plan, what stands under a line and the form speak the language chosen while they are up,
// with everything filled in as it was.
func TestAWorkOrderSpeaksTheLanguageChosenWhileItIsBegun(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aChangeInTwoSteps)
	p.goToAddress("changes/1/1/edit")
	p.waitForText("#workorder-form-title", "Rack the new one")
	p.writeInTheWorkOrderForm("title", "Rack both")
	p.chooseLanguage("de")

	const german = "Arbeitsauftrag (1 – Rack the new one) | Rack both | Arbeitsauftrag | System Administrator | 90 | " +
		"2031-03-03 | 21:00 | 2031-03-03 | 23:00 | Rack 4, at the top.\nLeave the old one in. | angelegt |  |  |  |  |  | "

	p.waitEvaluates("the form in German, while it is not on screen", inTheWorkOrderForm, german)
	p.goToAddress("changes/1/1/edit")
	p.waitEvaluates("the form in German", inTheWorkOrderForm, german)

	p.goToAddress("changes/1/2")
	p.waitEvaluates("the plan in German", thePlan,
		"1 | Rack the new one Arbeitsauftrag | angelegt | System Administrator | 03.03.2031, 21:00 bis 23:00 | – | 0 von 90 Min.\n"+
			"2 | Tell the offices Freigabe | angelegt | – | – | – | –")
	p.waitForText("#table-workorder-2", "Weder was zu tun ist noch was getan wurde ist festgehalten.")
	p.waitForText("#table-workorder-2", "Weiterführen zu")
}
