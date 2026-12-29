//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// factsShown reads what the ticket that is open says of itself: its groups in order,
// each as its heading and then its facts, a fact as its word and its value.
const factsShown = `JSON.stringify([...document.querySelectorAll('#ticket-facts > .record-group')].map((group) =>
	[group.querySelector('h3').textContent, ...[...group.querySelectorAll('dl > div')].map((fact) =>
		fact.querySelector('dt').textContent + ': ' + fact.querySelector('dd').innerText)]))`

// actionsOffered names what a record's line of actions offers, in order, on the line and
// behind its ⋯ alike.
func (p *page) actionsOffered(line string) []string {
	p.t.Helper()

	var offered []string

	p.evalJSON(fmt.Sprintf(`JSON.stringify([...document.querySelectorAll('%s > button:not(.row-more)')]
		.filter((button) => !button.hidden).map((button) => button.textContent.trim()))`, line), &offered)

	return offered
}

// A ticket says what it is in groups: whose it is and what kind of ticket, who sees to
// it, when. What it does not have is left out and so is a group with nothing in it -
// only that nobody owns it is said - and what is written over several lines keeps them.
// Under it all stands who opened it and who changed it last.
func TestATicketSaysWhatItIsInGroups(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const plain = await send('/queues', { name: 'Post room', access: [{ roleId: me.user.roleId, level: 'write' }] });
		await send('/tickets', { title: 'A parcel', queueId: plain.id, body: 'It is here.' });

		const contact = await send('/contacts', { name: 'Ann Anders', email: 'ann@acme.example' });
		const states = (await api('/ticket-states')).items;
		const printer = await send('/tickets', { title: 'Printer jams', queueId: plain.id, body: 'It jams.', contactId: contact.id });
		for (const minutes of [1440, 75]) await send('/tickets/' + printer.id + '/articles', { channel: 'note', body: 'Looked at it.', minutes });
		const put = (body) => api('/tickets/' + printer.id, { method: 'PUT', body: JSON.stringify(body) });
		await put({ locked: true, fields: { WorkOrder: ['Bring a roller.\nMind the toner.'], PlanBegin: ['2031-05-04T08:00:00Z'],
			RiskAssumptionRemark: ['The room is taken until noon.'] } });
		await put({ stateId: states.find((state) => state.name === 'pending-reminder').id, pendingUntil: '2031-05-04T08:00:00Z' });`)

	p.openTicketTitled("A parcel")

	var groups [][]string

	p.evalJSON(factsShown, &groups)

	want := [][]string{
		{"Summary", "Type: unclassified", "Priority: 3 normal", "State: new"},
		{"Responsibilities", "Team: Post room", "Lock status: free", "Owner: nobody"},
	}

	if fmt.Sprint(groups) != fmt.Sprint(want) {
		t.Errorf("a ticket nobody has worked on says\n%q\nwant\n%q", groups, want)
	}

	p.openTicketTitled("Printer jams")
	p.evalJSON(factsShown, &groups)

	want = [][]string{
		{"Summary", "Type: unclassified", "Contact: Ann Anders", "Priority: 3 normal", "State: pending reminder"},
		{"Description", "Work Order: Bring a roller.\nMind the toner."},
		{"Responsibilities", "Team: Post room", "Lock status: locked", "Owner: System Administrator", "Responsible: System Administrator"},
		{"Schedule", "Time noted: 25 h 15 min", "Pending until: ", "Plan: from "},
		{"Further information", "Risk Assumption Remark: The room is taken until noon."},
	}

	if len(groups) != len(want) {
		t.Fatalf("a ticket with everything says\n%q\nwant groups like\n%q", groups, want)
	}

	for i := range want {
		if len(groups[i]) != len(want[i]) || !slices.EqualFunc(groups[i], want[i], strings.HasPrefix) {
			t.Errorf("a ticket with everything says %q, want %q", groups[i], want[i])
		}
	}

	if waits := groups[3][2]; !strings.Contains(waits, " (in ") {
		t.Errorf("a waiting ticket says %q; want how far off that is as well", waits)
	}
}

// Under what a ticket is stands who opened it and who changed it last, and its history
// says the same of every change: the application, an account by its name or, once it is
// erased, by its number, and whoever wrote a message by the name it came with.
func TestATicketSaysWhoOpenedItAndWhoChangedItLast(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.' });`)
	p.openTicketTitled("Alpha printer")

	type said struct {
		Foot    string
		History []string
	}

	var says said

	p.awaitJSON(`(async () => {
		const at = (hour) => '2026-08-03T' + hour + ':00:00Z';
		const history = [
			{ at: at('08'), actor: 'customer', actorName: '', event: 'created' },
			{ at: at('09'), actor: 'system', actorName: '', event: 'state', oldValue: 'new', newValue: 'open' },
			{ at: at('10'), actor: 'agent', actorId: 7, actorName: '', event: 'article', newValue: 'note' },
			{ at: at('11'), actor: 'agent', actorId: 1, actorName: 'Ann Anders', event: 'article', newValue: 'note' },
		];
		const shown = (upTo) => drawTicketDetail(openTicketShown,
			[{ id: 1, sender: 'customer', channel: 'email', from: 'Mia Moor <mia@acme.example>', body: 'It broke.', createdAt: at('08') }],
			history.slice(0, upTo));
		const foot = () => document.querySelector('#ticket-foot').textContent.replaceAll(fmtMoment(at('08')), 'then').replace(/ on [^t].*$/, ' on later');
		const feet = [1, 2, 3, 4].map((upTo) => { shown(upTo); return foot(); });

		return { Foot: feet.join(' | '),
			History: [...document.querySelectorAll('#table-ticket-history td[data-column="by"]')].map((cell) => cell.textContent) };
	})()`, &says)

	want := said{
		Foot: "Created by Mia Moor on then. Last changed by Mia Moor on then. | " +
			"Created by Mia Moor on then. Last changed by the system on later | " +
			"Created by Mia Moor on then. Last changed by #7 on later | " +
			"Created by Mia Moor on then. Last changed by Ann Anders on later",
		History: []string{"Ann Anders", "#7", "the system", "Mia Moor"},
	}

	if says.Foot != want.Foot || !slices.Equal(says.History, want.History) {
		t.Errorf("a ticket says who changed it as\n%+v\nwant\n%+v", says, want)
	}
}

// What a ticket is, what it is linked with and what happened to it are its tabs. Each
// ticket opens on the first, comes back on the one it was left on, a reload included,
// and offers no tab for links to somebody who may read neither kind of record.
func TestATicketOpensOnItsFirstTabAndComesBackOnTheOneItWasLeftOn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)

	const chosen = `document.querySelector('#ticket-tabs [aria-selected="true"]').textContent.trim() + ' of ' +
		[...document.querySelectorAll('#ticket-tabs [role="tab"]')].filter((tab) => !tab.hidden).length`

	p.openTicketTitled("Alpha printer")
	p.waitEvaluates("the first ticket's tab", chosen, "Ticket information of 4")
	p.run("what happened to it", p.click("#ticket-tab-history"))
	p.waitShown("#table-ticket-history")

	if p.visible("#ticket-facts") || !p.visible("#ticket-articles") {
		t.Errorf("on the history's tab what the ticket is can be seen: %t, and what was written in it: %t",
			p.visible("#ticket-facts"), p.visible("#ticket-articles"))
	}

	p.openTicketTitled("Beta screen")
	p.waitEvaluates("the second ticket's tab", chosen, "Ticket information of 4")
	p.openTicketTitled("Alpha printer")
	p.waitEvaluates("the first ticket's tab again", chosen, "History of 4")
	p.reload()
	p.waitForText("#ticket-heading", "Alpha printer")
	p.waitEvaluates("the first ticket's tab after a reload", chosen, "History of 4")

	p.run("neither items nor changes are this account's to read", chromedp.Evaluate(
		`me.permissions = me.permissions.filter((right) => !['assets:read', 'changes:read'].includes(right))`, nil))
	p.openTicketTitled("Beta screen")
	p.waitEvaluates("the tabs without the links", chosen, "Ticket information of 3")

	if offered := p.actionsOffered("#ticket-actions"); slices.Contains(offered, "Edit links") {
		t.Errorf("somebody who may read nothing to link is offered %q", offered)
	}
}

// A ticket offers what its reader may do with it. One merged into another is worked on
// in that one and offers nothing but to be watched, printed and deleted, says that nothing
// is written in it any more, with nothing to narrow, and says where it went by its name -
// to whoever may open it, and in words to anybody else.
func TestAMergedTicketIsNotWorkedOnAndSaysWhereItWent(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const vault = await send('/queues', { name: 'Vault', access: [{ roleId: me.user.roleId, level: 'write' }] });
		const into = await send('/tickets', { title: 'The safe', queueId: vault.id, body: 'It is stuck.' });
		const twin = await send('/tickets', { title: 'The lock', queueId: desk.id, body: 'It is stuck.' });
		await send('/tickets/' + twin.id + '/merge', { intoId: into.id });
		await send('/tickets', { title: 'The key', queueId: desk.id, body: 'It bent.' });`)

	p.openTicketTitled("The safe")

	if offered := p.actionsOffered("#ticket-actions"); !slices.Equal(offered,
		[]string{"Edit", "New article", "Lock", "Watch", "Print", "Edit links", "Merge", "Delete"}) || !p.visible("#form-article") {
		t.Errorf("an open ticket offers %q, and to write in it: %t", offered, p.visible("#form-article"))
	}

	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "The lock")

	if offered := p.actionsOffered("#ticket-actions"); !slices.Equal(offered, []string{"Watch", "Print", "Delete"}) || p.visible("#form-article") {
		t.Errorf("a merged ticket offers %q, and to write in it: %t; want nothing but to watch, print and delete it",
			offered, p.visible("#form-article"))
	}

	if said := p.text("#ticket-conversation .conversation-nothing"); said != "This ticket has no articles." || p.visible("#form-ticket-conversation") {
		t.Errorf("of what was written in it a merged ticket says %q, and offers to narrow it: %t", said, p.visible("#form-ticket-conversation"))
	}

	p.run("the ticket it went into", p.click(`#ticket-facts a[href="#tickets/1"]`))
	p.waitForText("#ticket-heading", "The safe")

	p.becomeWorker()
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "The lock")

	if facts := p.text("#ticket-facts"); !strings.Contains(facts, "a ticket you cannot open") || strings.Contains(facts, "The safe") {
		t.Errorf("to somebody who may not open the ticket it went into, a merged ticket says %q", facts)
	}

	p.openTicketTitled("The key")

	if offered := p.actionsOffered("#ticket-actions"); !slices.Contains(offered, "Edit") || slices.Contains(offered, "Delete") {
		t.Errorf("an agent whose roles delete no ticket is offered %q", offered)
	}
}

// What can be done with a ticket stands on one line. What the line has no room for waits
// behind a ⋯ at its end, the last of it first, does there what it does on the line, and
// comes out again once there is room.
func TestWhatATicketsLineHasNoRoomForWaitsBehindItsMenu(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.' });`)
	p.openTicketTitled("Alpha printer")

	type line struct {
		Lines, Past int
		On, Behind  []string
		Named       string
	}

	const measured = `(async () => {
		await new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(drawn)));
		const line = document.querySelector('#ticket-actions');
		const seen = [...line.querySelectorAll(':scope > button')].filter((button) => button.checkVisibility());
		return { Lines: new Set(seen.map((button) => Math.round(button.getBoundingClientRect().top))).size,
			Past: Math.round(Math.max(...seen.map((button) => button.getBoundingClientRect().right)) - line.getBoundingClientRect().right),
			On: seen.filter((button) => !button.matches('.row-more')).map((button) => button.id),
			Behind: [...line.querySelectorAll('.row-menu [data-for]')].map((button) => button.dataset.for),
			Named: line.querySelector('.row-more')?.getAttribute('aria-label') ?? '' };
	})()`

	all := p.actionIDs("#ticket-actions")
	phone := []chromedp.EmulateViewportOption{chromedp.EmulateMobile, chromedp.EmulateTouch}

	for _, window := range []struct {
		wide   int64
		how    []chromedp.EmulateViewportOption
		folded bool
	}{{1440, nil, false}, {700, nil, true}, {360, phone, true}, {1440, nil, false}} {
		p.run(fmt.Sprintf("a window of %d", window.wide), chromedp.EmulateViewport(window.wide, 800, window.how...))

		var seen line

		p.awaitJSON(measured, &seen)

		if seen.Lines != 1 || seen.Past > 0 {
			t.Errorf("at %d pixels what can be done stands on %d lines, the last %d pixels past their end", window.wide, seen.Lines, seen.Past)
		}

		if !slices.Equal(append(slices.Clone(seen.On), seen.Behind...), all) || (len(seen.Behind) > 0) != window.folded {
			t.Errorf("at %d pixels %q stands on the line and %q behind it; want all of %q in their order, some of it behind: %t",
				window.wide, seen.On, seen.Behind, all, window.folded)
		}

		if window.folded && !strings.Contains(seen.Named, "Alpha printer") {
			t.Errorf("at %d pixels the ⋯ is called %q; want it naming the ticket", window.wide, seen.Named)
		}
	}

	p.run("on a telephone", chromedp.EmulateViewport(360, 780, phone...))
	p.run("lock it from the menu", p.click("#ticket-lock"))
	p.waitForText(`#ticket-actions [data-for="ticket-lock"]`, "Unlock")
	p.waitEvaluates("the mark of what it does now",
		`document.querySelector('#ticket-actions [data-for="ticket-lock"] use').getAttribute('href')`, "#sign-unlock")
	p.waitEvaluates("where the focus is", `document.activeElement.className`, "row-more")

	if small := p.tooSmallToPress("#view-ticket"); len(small) > 0 {
		t.Errorf("too small for a finger: %s", strings.Join(small, ", "))
	}
}

// A ticket is read again whenever anything is saved, and the menu open over it then stays
// open, with the focus on the line it was on: what was pressed on the line just before took
// the menu away as its answer came in. One that says the same is not even drawn again, so
// that a press on its way arrives.
func TestAnOpenMenuOfATicketsLineOutlastsTheTicketReadAgain(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.' });`)
	p.openTicketTitled("Alpha printer")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.atRest()

	const (
		menu  = `document.querySelector('#ticket-actions > .row-menu')`
		reads = `[` + menu + `?.matches(':popover-open'), menuBefore.isConnected, document.activeElement.dataset.for,
			` + menu + `?.querySelector('[data-for="ticket-watch"]')?.textContent].join(' ')`
	)

	p.run("open the menu", p.click("#ticket-actions > .row-more"), chromedp.Evaluate(`(() => {
		window.menuBefore = `+menu+`;
		menuBefore.querySelector('[data-for="ticket-watch"]').focus();
	})()`, nil))
	p.waitEvaluates("the menu as it was opened", reads, "true true ticket-watch Watch")

	p.run("read the ticket again", chromedp.Evaluate(`readTheTicketAgain(1)`, nil, awaitPromise))
	p.waitEvaluates("the menu once the ticket was read again", reads, "true true ticket-watch Watch")

	p.run("read it again as it is watched", chromedp.Evaluate(`(async () => {
		await api('/tickets/1/watch', { method: 'PUT' });
		await readTheTicketAgain(1);
	})()`, nil, awaitPromise))
	p.waitEvaluates("the menu once the ticket was watched", reads, "true false ticket-watch Stop watching")
}

// actionIDs is every action a record's line offers, by its id and in order.
func (p *page) actionIDs(line string) []string {
	p.t.Helper()

	var ids []string

	p.evalJSON(fmt.Sprintf(`JSON.stringify([...document.querySelectorAll('%s > button:not(.row-more)')]
		.filter((button) => !button.hidden).map((button) => button.id))`, line), &ids)

	return ids
}

// Writing in a ticket and linking it are one press from its head, however far down what
// was written goes: the whole form comes into sight where the window has the room, down
// to the button that sends it, with the cursor in it.
func TestTheWayToWriteInATicketAndToLinkItIsInItsHead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a high window", chromedp.EmulateViewport(1440, 1100))
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'A line of it.\n'.repeat(200) });`)
	p.openTicketTitled("Alpha printer")

	const reached = `(() => {
		const focus = document.activeElement;
		const form = focus.closest('form');
		return [form?.id, focus.closest('[name]')?.getAttribute('name'),
			form?.getBoundingClientRect().top >= document.querySelector('#ticket-detail').getBoundingClientRect().bottom
				&& form.querySelector('[type=submit]').getBoundingClientRect().bottom <= innerHeight].join(' ');
	})()`

	p.run("write in it", p.click("#ticket-write"))
	p.waitEvaluates("where that leads", reached, "form-article body true")
	p.run("link it", p.click("#ticket-link"))
	p.waitEvaluates("where that leads", `[document.activeElement.closest('form')?.id, document.activeElement.name].join(' ')`,
		"form-ticket-link object")

	if !p.visible("#form-ticket-link") {
		t.Error("the form a ticket is linked with has the focus on a tab that is not shown")
	}
}

// The ticket to merge into is asked for in a window, which Cancel closes and empties.
// The ticket read again meanwhile - which it is whenever anything is saved - leaves the
// window and what was chosen in it alone.
func TestAMergeIsAskedForInAWindowTheTicketReadAgainLeavesAlone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)
	p.openTicketTitled("Alpha printer")

	const chosen = `document.querySelector('#form-ticket-merge').elements.intoId.selectedOptions[0].textContent.replace(/^\d+ /, '')`

	p.run("ask to merge it", p.click("#ticket-merge"), chromedp.WaitVisible(".form-popup #form-ticket-merge", chromedp.ByQuery))
	p.searchFor(`#form-ticket-merge [name="find"]`, "Beta")
	p.waitForText(`#form-ticket-merge [name="intoId"]`, "Beta screen")
	p.run("choose the one found", chromedp.Evaluate(`document.querySelector('#form-ticket-merge').elements.intoId.selectedIndex = 1`, nil))
	p.run("everything is read again", chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))

	if !p.visible(".form-popup #form-ticket-merge") {
		t.Fatal("the ticket read again closed the window its merge was being asked for in")
	}

	p.waitEvaluates("what is chosen", chosen, "Beta screen")
	p.run("think better of it", p.click("#ticket-merge-cancel"))
	p.waitGone("#form-ticket-merge")
	p.waitEvaluates("what is chosen once that was given up", chosen, "–")
}
