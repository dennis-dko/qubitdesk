//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Changes ticked in their list are changed at once as the assets are: how they rank, who sees to them, for when they are asked
// for and what they say, which more can be added to. That their priority goes by category and impact again is chosen like another.
// What no line names stays, and what each is called is its own. They are linked in the same run. In another they are ranked
// otherwise than those two say, and what they need not say is taken away.
func TestChangesTickedAreChangedAtOnce(t *testing.T) {
	t.Parallel()

	const fields = "title managerName builderName requestedAt description justification"

	p := openTheHarboursChanges(t)
	p.makeThroughTheAPI(aValueOf + makeAPlace + `
		await api('/changes/1', { method: 'PUT', body: JSON.stringify({ priorityId: await aValueOf('Priority', '2-low') }) });
		await api('/changes/2', { method: 'PUT', body: JSON.stringify({ priorityId: await aValueOf('Priority', '1-very-low') }) });
		await openTicketCalled('Flood in the cellar');`)
	p.waitForText("#table-change tbody", "1 very low")
	p.tickOf("#table-change", "Renew the certificate")
	p.tickOf("#table-change", "Replace the core switch")
	p.changeTheTicked("#change-list-card")
	p.waitEvaluates("where the bar leads", whereTheReaderIs, "bulk #changes/bulk?ids=2,1 | bulk-title | Bulk action: Changes – QubitDesk")
	p.waitEvaluates("the parts of it", thePartsOfTheBulkPage, "Properties,Links,Chosen: 2 of 2")
	p.waitEvaluates("what is chosen", theChosen("title state priority manager workOrders"), "*Renew the certificate | requested | 1 very low | – | 0, "+
		"*Replace the core switch | in progress | 2 low | System Administrator | 2")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "State: Change to, Category: Change to, Impact: Change to, Priority: Change to, "+
		"Change manager: Change to/Clear, Change builder: Change to/Clear, Requested for: Change to/Clear, Description: Change to/Add/Clear, "+
		"Justification: Change to/Add/Clear")

	p.sayOnABulkLine("#bulk-properties", "Priority", "Change to", "from category and impact")
	p.sayOnABulkLine("#bulk-properties", "Change manager", "Clear", "")
	p.sayOnABulkLine("#bulk-properties", "Change builder", "Change to", "System Administrator")
	p.sayOnABulkLine("#bulk-properties", "Requested for", "Change to", "04/09/2031")
	p.searchFor(`#bulk-properties .bulk-line:nth-last-child(2) [type="time"]`, "14:30")
	p.sayOnABulkLine("#bulk-properties", "Description", "Add", "Tell the harbour.")
	p.sayOnABulkLine("#bulk-properties", "Justification", "Clear", "")
	p.sayOnABulkLine("#bulk-links", "Ticket", "Normal", "Flood in the cellar")
	p.saveShot(t, "bulk-changes.png")
	p.runTheBulkAction("Changes that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "changes #changes", "Changes changed: 2")
	p.waitEvaluates("what the list says of them", columnsOf("#table-change", "title state priority manager builder requested"),
		"Replace the core switch | in progress | 4 high | – | System Administrator | 04/09/2031, 02:30 PM, "+
			"Renew the certificate | requested | 3 normal | – | System Administrator | 04/09/2031, 02:30 PM, "+
			"Paint the server room | pending approval | 3 normal | – | System Administrator | –")

	const asked = " |  | System Administrator | 2031-04-09T12:30:00Z | "

	if said, want := p.saysOnTheServer(fields, "/changes/1", "/changes/2"), "Replace the core switch"+asked+"Rack 4, at the top.\nAt night.\nTell the harbour. | , "+
		"Renew the certificate"+asked+"Tell the harbour. | "; said != want {
		t.Errorf("the changes say\n%q, want\n%q", said, want)
	}

	var linked string

	p.awaitJSON(`(async () => (await Promise.all([1, 2].map((id) => api('/links?object=change&record=' + id))))
		.map(({ items }) => items.map(({ name, type }) => name + ' ' + type).join(' | ')).join(', '))()`, &linked)

	if want := "Flood in the cellar Normal, Flood in the cellar Normal"; linked != want {
		t.Errorf("the changes are linked with %q, want %q", linked, want)
	}

	p.goToAddress("changes/bulk?ids=1,2")
	p.sayOnABulkLine("#bulk-properties", "Category", "Change to", "5 very high")
	p.sayOnABulkLine("#bulk-properties", "Impact", "Change to", "1 very low")
	p.sayOnABulkLine("#bulk-properties", "Priority", "Change to", "2 low")
	p.sayOnABulkLine("#bulk-properties", "Change builder", "Clear", "")
	p.sayOnABulkLine("#bulk-properties", "Requested for", "Clear", "")
	p.runTheBulkAction("Changes that are changed: 2")
	p.waitWhereItLeads("another", "changes #changes", "Changes changed: 2")
	p.waitEvaluates("what the list says of them then", columnsOf("#table-change", "title priority builder requested"),
		"Renew the certificate | 2 low | – | –, Replace the core switch | 2 low | – | –, Paint the server room | 3 normal | System Administrator | –")

	var ranked string

	p.awaitJSON(`(async () => (await Promise.all([1, 2].map((id) => api('/changes/' + id)))).map(({ categoryId, impactId }) =>
		[[changeLists.categories, categoryId], [changeLists.impacts, impactId]].map(([list, id]) => list.find((value) => value.id === id).name).join(' ')).join())()`, &ranked)

	if want := "5-very-high 1-very-low,5-very-high 1-very-low"; ranked != want {
		t.Errorf("the changes are ranked %q, want %q", ranked, want)
	}
}

// Changes are moved on at once as far as the state of each allows: to every state one of them may go to, but for one no longer
// offered. Whichever may not go there is refused it and says so, and what is offered then goes by where they stand by now. Changes
// that are over stand paler than those that go on, and are moved nowhere, also where the page is loaded on them.
func TestChangesAreMovedOnAtOnceAsTheirStatesAllow(t *testing.T) {
	t.Parallel()

	const (
		numberless = `.replace(/\d{16}/g, '#')`
		states     = `[...document.querySelectorAll('#bulk-properties .bulk-line:first-child .bulk-value option')].map((option) => option.textContent).join()`
		stateLine  = `#bulk-properties .bulk-line:first-child .bulk-value select`
		paler      = `[...document.querySelectorAll('#table-bulk tbody .finished [data-column="title"]')].map((cell) => cell.textContent.trim()).join()`
	)

	p := openTheHarboursChanges(t)
	p.makeThroughTheAPI(aValueOf + `await api('/general-catalog/' + await aValueOf('Change::State', 'retracted'), { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.goToAddress("changes/bulk?ids=1,2,3")
	p.waitEvaluates("what is chosen", theChosen("title state"), "*Replace the core switch | in progress, *Renew the certificate | requested, *Move the printers | rejected")
	p.waitEvaluates("which are over", paler, "Move the printers")
	p.sayOnABulkLine("#bulk-properties", "State", "Change to", "successful")
	p.waitEvaluates("where one of them may go", states, "–,canceled,failed,in progress,pending approval,pending PIR,rejected,successful")
	p.runTheBulkAction("Changes that are changed: 3")
	p.waitForText("#toast", "Changes changed: 1")
	p.waitEvaluates("which were refused, and why", whatWasRefused+numberless, "Changes not changed: 2 | "+
		`Change## – Renew the certificate: a change that is "requested" does not become "successful" | `+
		`Change## – Move the printers: a change that is "rejected" does not become "successful"`)
	p.waitEvaluates("what is chosen still", theChosen("title state"), "Replace the core switch | successful, *Renew the certificate | requested, *Move the printers | rejected")
	p.waitEvaluates("where one of them may go by now", states, "–,in progress,pending approval,rejected")
	p.waitEvaluates("the state chosen before, which is offered no more", `document.querySelector('`+stateLine+`').selectedOptions[0].textContent`, "–")

	p.run("leave the rejected one out, and take a state that is", p.click(`#table-bulk tbody tr:last-child .row-pick`), p.chooseOptionByText(stateLine, "in progress"),
		chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.runTheBulkAction("Changes that are changed: 1")
	p.waitWhereItLeads("a bulk action nothing refused", "changes #changes", "Changes changed: 1")
	p.waitEvaluates("which go on", changesListed, "Open changes · 2 changes | #changes | Renew the certificate, Paint the server room")

	p.goToAddress("changes/bulk?ids=1,3")
	p.reload()
	p.waitEvaluates("what is chosen of those that are over", theChosen("title state"), "*Replace the core switch | successful, *Move the printers | rejected")
	p.waitEvaluates("which are over by now", paler, "Replace the core switch,Move the printers")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Category: Change to, Impact: Change to, Priority: Change to, "+
		"Change manager: Change to/Clear, Change builder: Change to/Clear, Requested for: Change to/Clear, Description: Change to/Add/Clear, "+
		"Justification: Change to/Add/Clear")
}
