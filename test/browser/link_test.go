//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// makeAPlace gives a script of makeThroughTheAPI the way to add a configuration item of a
// class - and a location for short - with as little said of it as its class allows and what
// say adds to that, to open a ticket in a team, and to link two records.
const makeAPlace = `
	const classes = (await api('/cmdb/classes')).items;
	const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
		Array.from({ length: a.countMin }, () => ({
			...(a.required && a.type === 'Date' ? { value: '2026-11-21' } : {}), ...(a.sub?.length ? { sub: least(a.sub) } : {}) }))]));
	const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
	const makeAnItem = async (kind, name, say = () => {}) => {
		const { id } = classes.find((entry) => entry.name === kind);
		const data = least((await api('/cmdb/classes/' + id + '/definitions')).items[0].attributes);
		say(data);
		return send('/cmdb/items', { classId: id, name, data,
			deploymentStateId: await offered('ITSM::ConfigItem::DeploymentState'),
			incidentStateId: await offered('ITSM::Core::IncidentState') });
	};
	const makeAPlace = (name) => makeAnItem('location', name);
	const openTicketCalled = async (title, team = 'Service Desk') => send('/tickets', { title, body: 'It broke.',
		queueId: (await api('/queues')).items.find((queue) => queue.name === team).id });
	const link = (sourceObject, source, type, targetObject, target) =>
		send('/links', { sourceObject, sourceId: source.id, targetObject, targetId: target.id, type });
`

// linksListed reads a list of links as it is shown: its headings, and what each line says,
// a sign by its words.
func (p *page) linksListed(section string) []string {
	p.t.Helper()

	var listed []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('`+section+` tr')].filter((row) => row.checkVisibility()).map((row) =>
		[...row.cells].filter((cell) => cell.checkVisibility()).map((cell) => shownText(cell).trim()).join(' | ')))`, &listed)

	return listed
}

// A ticket is linked to the item it concerns on the ticket's screen. The list says what
// each is to the other from either end, a link's name opens the other, and the link is
// undone there.
func TestATicketIsLinkedToAnItemOnItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `await openTicketCalled('Printer'); await makeAPlace('Head office');`)

	p.openTicketTitled("Printer")
	p.run("its links", p.click("#ticket-link"), chromedp.WaitVisible("#form-ticket-link", chromedp.ByID))
	p.waitForText("#table-ticket-link tbody", "Nothing linked yet.")

	p.searchFor(`#form-ticket-link [name="find"]`, "office")
	p.waitEvaluates("the office offered", `String(document.querySelector('#form-ticket-link [name="record"]').options.length)`, "2")
	p.run("link it", p.chooseOption(`#form-ticket-link [name="record"]`, "1"), p.chooseOption(`#form-ticket-link [name="type"]`, "DependsOn"),
		p.click(`#form-ticket-link button[type="submit"]`))
	p.waitForText("#ticket-tab-links", "Linked objects (1)")

	want := []string{"Type | Number | Name | Linked as | Action", "Configuration item | 00000001 | Head office | Required for | undo"}
	if got := p.linksListed("#ticket-links"); !slices.Equal(got, want) {
		t.Errorf("the ticket's links read %q, want %q", got, want)
	}

	p.run("open the office from the link", p.click(`#table-ticket-link [data-column="title"] > .link`),
		chromedp.WaitVisible("#configitem-detail", chromedp.ByID))
	p.waitForText("#table-configitem-link", "Printer")

	if got := p.linksListed("#configitem-links"); len(got) != 2 || !strings.HasSuffix(got[1], " | Printer | Depends on | undo") {
		t.Errorf("the office's links read %q, want the ticket, which depends on it", got)
	}

	p.run("undo it from the office", p.click(`#table-configitem-link [data-action="undo"]`))
	p.waitForText("#table-configitem-link tbody", "Nothing linked yet.")
}

// Each kind of record has its sign and each way of being linked its word, from both ends
// and in the reader's language, and a ticket is opened by its address. Who may only read
// an item is shown what it is linked with, but for a record they may not see - here a
// ticket of a team none of their roles reaches - and neither a way to undo a link nor the
// form that makes one.
func TestALinkSaysWhatTheOtherRecordIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const office = await makeAPlace('Head office');
		await link('configitem', office, 'ParentChild', 'configitem', await makeAPlace('Depot'));
		await link('configitem', office, 'Normal', 'change', await send('/changes', { title: 'Move the desks' }));
		await link('ticket', await openTicketCalled('Printer'), 'DependsOn', 'configitem', office);
		await link('ticket', await openTicketCalled('An offer for desks', 'Junk'), 'Normal', 'configitem', office);`)

	// The numbers of a ticket and of a change begin with the day.
	without := func(listed []string) []string {
		for i, line := range listed {
			parts := strings.Split(line, " | ")
			listed[i] = strings.Join(slices.Delete(parts, 1, 2), " | ")
		}

		return listed
	}

	read := func(name string, want ...string) {
		t.Helper()

		p.pressRowOf("#table-configitem", name)
		p.waitEvaluates("the links of "+name, `document.querySelector('#configitem-form-title').textContent + ' ' +
			document.querySelectorAll('#table-configitem-link tbody .sign').length`, want[0])

		if got := without(p.linksListed("#configitem-links")); !slices.Equal(got, want[1:]) {
			t.Errorf("the links of %q read %q, want %q", name, got, want[1:])
		}
	}

	p.run("open the assets", p.openScreen("assets"))
	read("Head office", "Item 00000001 4", "Type | Name | Linked as | Action", "Configuration item | Depot | Child | undo",
		"Change | Move the desks | Normal | undo", "Ticket | Printer | Depends on | undo", "Ticket | An offer for desks | Normal | undo")

	p.chooseLanguage("de")
	p.run("back to the assets", p.openScreen("assets"))
	read("Depot", "Item 00000002 1", "Typ | Name | Verknüpft als | Aktion", "Configuration Item | Head office | Eltern | aufheben")

	p.chooseLanguage("en")
	p.becomeWorker()
	p.run("open the assets as an agent", p.openScreen("assets"))
	read("Head office", "Item 00000001 3", "Type | Name | Linked as", "Configuration item | Depot | Child",
		"Change | Move the desks | Normal", "Ticket | Printer | Depends on")

	if p.visible("#form-configitem-link") {
		t.Error("an agent who may not change the item is offered the form that links another")
	}

	p.run("open the ticket from the item", p.click(`#table-configitem-link a.link`))
	p.waitForText("#ticket-heading", "Printer")
	p.waitEvaluates("the ticket's own address", `location.hash`, "#tickets/1")
}

// A long list of links is searched by the words a sign stands for and narrowed to one kind
// of record as to any other value, and what was asked of it stays with its record.
func TestALongListOfLinksIsNarrowedByItsSigns(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const [office, depot] = [await makeAPlace('Head office'), await makeAPlace('Depot')];
		for (let i = 1; i <= 7; i++) {
			const ticket = await openTicketCalled('Printer ' + i);
			for (const one of [office, depot]) await link('ticket', ticket, 'Normal', 'configitem', one);
		}
		for (let i = 1; i <= 4; i++) {
			const room = await makeAPlace('Room ' + i);
			for (const one of [office, depot]) await link('configitem', one, 'ParentChild', 'configitem', room);
		}`)

	const listed = `[...document.querySelectorAll('#table-configitem-link tbody tr')].length + ' ' +
		[...new Set([...document.querySelectorAll('#table-configitem-link tbody .sign-alone')].map((sign) => sign.title))].join('+') + ', asked for ' +
		[...document.querySelectorAll('#configitem-links .list-tools :is(input, select)')].map((field) => field.value).join('/')`

	p.run("open the assets", p.openScreen("assets"))
	p.pressRowOf("#table-configitem", "Head office")
	p.waitEvaluates("the office's links", listed, "11 Ticket+Configuration item, asked for /")

	p.run("the tickets alone", p.chooseOption("#configitem-links .pager-choice", "Ticket"))
	p.waitEvaluates("one kind of record", listed, "7 Ticket, asked for /Ticket")
	p.run("every kind again", p.chooseOption("#configitem-links .pager-choice", ""))
	p.searchFor("#configitem-links .pager-query", "configuration")
	p.waitEvaluates("what a sign's words find", listed, "4 Configuration item, asked for configuration/")

	p.pressRowOf("#table-configitem", "Depot")
	p.waitForText("#configitem-form-title", "Item 00000002")
	p.waitEvaluates("the depot's links", listed, "11 Ticket+Configuration item, asked for /")
}

// On a telephone a link is read down: its sign, its number and, at the line's end, the way
// to undo it, then the record's name, and under it what it is linked as. The form that
// links another stands clear of the last one.
func TestOnATelephoneARecordsLinksAreReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `await link('ticket', await openTicketCalled('Printer'), 'DependsOn', 'configitem',
		await makeAPlace('The office on the corner of the market square, second floor, ' + 'behindthestairs'.repeat(6)));`)
	p.openTicketTitled("Printer")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.showTabOf("#ticket-links")
	p.waitForText("#table-ticket-link", "The office")

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, List, Gap int
		Kind, Number, Undo, Name, As place
		Before                       string
	}

	p.evalJSON(`JSON.stringify((() => {
		const box = document.querySelector('#table-ticket-link').parentElement;
		const row = box.querySelector('tbody tr');
		const at = (column) => {
			const { left, right, top, bottom } = row.querySelector('[data-column="' + column + '"]').getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, List: box.scrollWidth,
			Gap: Math.round(document.querySelector('#form-ticket-link').getBoundingClientRect().top - box.getBoundingClientRect().bottom),
			Kind: at('kind'), Number: at('number'), Undo: at('undo'), Name: at('title'), As: at('as'),
			Before: getComputedStyle(row.querySelector('[data-column="as"]'), '::before').content };
	})())`, &seen)

	if seen.Page > seen.Window || seen.List > seen.Box || seen.Gap < 18 {
		t.Errorf("a window %d pixels wide holds a page of %d, a list's box of %d a list of %d, and the form stands %d pixels under it",
			seen.Window, seen.Page, seen.Box, seen.List, seen.Gap)
	}

	if across := []int{seen.Kind.Left, seen.Kind.Right, seen.Number.Left, seen.Number.Right, seen.Undo.Left}; !slices.IsSorted(across) ||
		seen.Undo.Right != seen.Name.Right || seen.Undo.Top >= seen.Number.Bottom || seen.Name.Top < seen.Undo.Bottom ||
		seen.As.Top < seen.Name.Bottom || seen.Before == "none" {
		t.Errorf("the sign, the number, the way to undo it, the name and what it is linked as stand at %+v, %+v, %+v, %+v and %+v, the last behind %q",
			seen.Kind, seen.Number, seen.Undo, seen.Name, seen.As, seen.Before)
	}

	if small := p.tooSmallToPress("#ticket-links"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "links-phone.png")
}

// What a link made or undone sets off belongs to the record it was pressed at: another one
// opened before the answer came keeps its own list and what was begun in its form. The
// first one's links were drawn into the second's screen, and whatever was linked there
// next was linked with the first.
func TestAnAnswerAboutALinkLeavesTheRecordOpenedSinceItsOwn(t *testing.T) {
	t.Parallel()

	const (
		find    = `#form-ticket-link [name="find"]`
		offered = `String(document.querySelector('#form-ticket-link [name="record"]').options.length)`
	)

	for _, change := range []struct {
		request string
		press   func(p *page)
	}{
		{"DELETE /links/", func(p *page) { p.run("undo it", p.click(`#table-ticket-link [data-action="undo"]`)) }},
		{"POST /links", func(p *page) {
			p.searchFor(find, "depot")
			p.waitEvaluates("the depot offered", offered, "2")
			p.run("link it", p.chooseOption(`#form-ticket-link [name="record"]`, "2"), p.click(`#form-ticket-link button[type="submit"]`))
		}},
	} {
		t.Run(change.request, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.readyAdmin()
			p.makeThroughTheAPI(makeAPlace + `const [office, depot] = [await makeAPlace('Head office'), await makeAPlace('Depot')];
				await link('ticket', await openTicketCalled('Alpha screen'), 'Normal', 'configitem', office);
				await link('ticket', await openTicketCalled('Beta printer'), 'Normal', 'configitem', depot);`)
			p.openTicketTitled("Alpha screen")
			p.showTabOf("#ticket-links")
			p.waitForText("#table-ticket-link tbody", "Head office")

			p.holdTheAnswerTo(change.request)
			change.press(p)
			p.awaitTheHeldAnswer()

			p.goToAddress("#tickets/2")
			p.waitForText("#ticket-heading", "Beta printer")
			p.showTabOf("#ticket-links")
			p.waitForText("#table-ticket-link tbody", "Depot")
			p.searchFor(find, "office")
			p.waitEvaluates("the office offered", offered, "2")
			p.answerTheHeldRequest()

			p.waitEvaluates("the second ticket's own links and what was begun beside them", `(() => {
				const section = document.querySelector('#ticket-links');
				const { find, record } = section.querySelector('form').elements;
				return [section.dataset.record, ...[...section.querySelectorAll('tbody .link:not([data-action])')].map((name) => name.textContent),
					find.value, record.options.length].join(' ');
			})()`, "2 Depot office 2")
		})
	}
}
