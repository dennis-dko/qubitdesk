//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A list a search fills shows the answer to its newest search, whichever answer
// arrives last. A search the server answers slowly is overtaken by the one
// typed after it, and its answer, arriving afterwards, is dropped rather than
// drawn under the newer words. The administration log's search kept to that
// already; every other list drew whatever came back last.
func TestTheTicketListShowsItsNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.newestSearchWins(t, "#table-tickets tbody", `#form-ticket-filter [name="q"]`, p.searchFor)
}

func TestTheConfigurationItemsShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => (a.sub && a.sub.length ? { sub: least(a.sub) } : {}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		const deployment = await offered('ITSM::ConfigItem::DeploymentState');
		const incident = await offered('ITSM::Core::IncidentState');
		for (const name of ['Alpha office', 'Beta office']) {
			await send('/cmdb/items', { classId: place.id, name,
				deploymentStateId: deployment, incidentStateId: incident, data: least(definition.attributes) });
		}`)

	p.run("open the assets", p.openScreen("assets"))
	p.newestSearchWins(t, "#table-configitem tbody", `#form-configitem-filter [name="q"]`, p.searchFor)
}

func TestTheChangesShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/changes', { title: 'Alpha swap' });
		await send('/changes', { title: 'Beta swap' });`)

	p.run("open the changes", p.openScreen("changes"))
	p.newestSearchWins(t, "#table-itsmchange tbody", `#form-itsmchange-filter [name="q"]`, p.searchFor)
}

func TestTheOrganisationsShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/organisations', { name: 'Alpha Industries' });
		await send('/organisations', { name: 'Beta Works' });`)

	p.run("open the customers", p.openScreen("customers"))
	p.newestSearchWins(t, "#table-organisation tbody", `#form-organisation-filter [name="q"]`, p.searchFor)
}

func TestTheContactsShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/contacts', { name: 'Alpha Ahrens' });
		await send('/contacts', { name: 'Beta Berg' });`)

	p.run("open the customers", p.openScreen("customers"))
	p.newestSearchWins(t, "#table-contact tbody", `#form-contact-filter [name="q"]`, p.searchFor)
}

// The knowledge base searches once its search is sent rather than as it is
// typed, which makes two searches under way together rarer and no less wrong.
func TestTheKnowledgeBaseShowsItsNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const printers = await send('/faq/categories', { name: 'Printers' });
		for (const title of ['Alpha toner', 'Beta paper']) {
			await send('/faq/articles', { categoryId: printers.id, title, body: 'How to deal with it.' });
		}`)

	p.run("open the knowledge base", p.openScreen("faq"))
	p.newestSearchWins(t, "#table-faq tbody", `#form-faq-search [name="q"]`, p.submitSearch)
}

// What the knowledge base publishes is searched on the sign-in screen and in
// the portal, by one function for both.
func TestThePublishedKnowledgeBaseShowsItsNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const printers = await send('/faq/categories', { name: 'Printers' });
		for (const title of ['Alpha toner', 'Beta paper']) {
			await send('/faq/articles', { categoryId: printers.id, title, body: 'How to deal with it.', visibility: 'public' });
		}`)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.run("look something up", chromedp.WaitVisible("#login-faq-open", chromedp.ByID), p.click("#login-faq-open"),
		chromedp.WaitVisible("#public-faq", chromedp.ByID))
	p.newestSearchWins(t, "#public-faq-list", `#form-public-faq [name="q"]`, p.searchFor)
}

// newestSearchWins searches a list for Alpha, holds the server's answer back,
// searches for Beta, waits for Beta's answer to be drawn and only then lets
// Alpha's arrive. rows is what the list's rows stand in, box the list's search,
// and search asks it the way it is asked.
func (p *page) newestSearchWins(t *testing.T, rows, box string, search func(box, words string)) {
	t.Helper()

	p.waitForText(rows, "Beta")
	p.holdTheAnswerTo("q=Alpha")
	search(box, "Alpha")
	p.awaitTheHeldRequest()
	search(box, "Beta")

	var ready bool

	p.awaitJSON(fmt.Sprintf(`(async () => {
		const shows = () => document.querySelector('%s').textContent;
		while (!shows().includes('Beta') || shows().includes('Alpha')) await new Promise((r) => setTimeout(r, 20));
		return true;
	})()`, rows), &ready)

	p.answerTheHeldRequest()

	if shown := p.text(rows); strings.Contains(shown, "Alpha") || !strings.Contains(shown, "Beta") {
		t.Errorf("searched for Alpha and then for Beta, and once Alpha's answer came last %s shows %q",
			rows, shown)
	}
}

// A sign-out drops the answer of a list's search still on its way. The
// request went while somebody was signed in, so the server answered it, and
// its rows were drawn into the list the sign-out had just emptied - there for
// whoever signed in next, and in the page of somebody who never reaches the
// tickets at all.
func TestASignOutDropsTheAnswerOfASearchStillOnItsWay(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Alpha")
	p.holdTheAnswerTo("q=Alpha")
	p.searchFor(`#form-ticket-filter [name="q"]`, "Alpha")
	p.awaitTheHeldRequest()

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if shown := p.text("#table-tickets tbody"); strings.Contains(shown, "Alpha") {
		t.Errorf("the answer to a search made before the sign-out was drawn after it: the list holds %q", shown)
	}
}

// A link form offers records of the kind it names and nothing else. Choosing
// another kind left what was found of the first on offer until the new answer
// came, and an answer for the first arriving after it was drawn in its place,
// each record described from fields it does not have - a configuration item as
// a change reads "00000001 undefined" - and linking one linked the record of
// the chosen kind that has its id. Putting the ticket away puts the form back
// to naming an item, and a search for a change still on its way then filled it;
// and a kind its reader may no longer search gives way to the next, which left
// what had been found of it on offer under the other's name.
func TestTheLinkFormOffersOnlyTheKindItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Gamma lamp', queueId: desk.id, body: 'It flickers.' });
		const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => (a.sub && a.sub.length ? { sub: least(a.sub) } : {}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		await send('/cmdb/items', { classId: place.id, name: 'Alpha office',
			deploymentStateId: await offered('ITSM::ConfigItem::DeploymentState'),
			incidentStateId: await offered('ITSM::Core::IncidentState'), data: least(definition.attributes) });
		await send('/changes', { title: 'Alpha swap' });`)

	p.run("open the ticket", p.openScreen("tickets"), p.click(`#table-tickets tbody button.link`),
		chromedp.WaitVisible("#form-ticket-link", chromedp.ByID))

	const choice = `#form-ticket-link [name="record"]`

	offered := func() []string {
		var options []string

		p.evalJSON(`JSON.stringify([...document.querySelector('`+choice+`').options].map((option) => option.textContent))`,
			&options)

		return options
	}

	p.holdTheAnswerTo("/cmdb/items?q=Alpha")
	p.searchFor(`#form-ticket-link [name="find"]`, "Alpha")
	p.awaitTheHeldRequest()
	p.chooseKindToLink("change")
	p.waitForText(choice, "Alpha swap")
	p.answerTheHeldRequest()

	if options := offered(); len(options) != 2 || !strings.HasSuffix(options[1], " Alpha swap") {
		t.Errorf("a change is chosen, and once the search for an item was answered after it the form offers %q", options)
	}

	p.holdTheAnswerTo("/cmdb/items?q=Alpha")
	p.chooseKindToLink("configitem")
	p.awaitTheHeldRequest()

	if options := offered(); len(options) != 1 {
		t.Errorf("an item is chosen and its search not yet answered, and the form offers %q", options)
	}

	p.answerTheHeldRequest()
	p.waitForText(choice, "Alpha office")

	p.chooseKindToLink("change")
	p.waitForText(choice, "Alpha swap")
	p.holdTheAnswerTo("/changes?q=Alpha")
	p.searchFor(`#form-ticket-link [name="find"]`, "Alpha")
	p.awaitTheHeldRequest()
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if options := offered(); len(options) != 1 {
		t.Errorf("the ticket was put away while a change was searched for, and its form, naming an item again, offers %q",
			options)
	}

	p.run("open the ticket again", p.click(`#table-tickets tbody button.link`),
		chromedp.WaitVisible("#form-ticket-link", chromedp.ByID))
	p.searchFor(`#form-ticket-link [name="find"]`, "Alpha")
	p.waitForText(choice, "Alpha office")
	p.run("the items are no longer this account's to read", chromedp.Evaluate(
		`me.permissions = me.permissions.filter((permission) => permission !== 'assets:read')`, nil))
	p.run("open it once more", p.click(`#table-tickets tbody button.link`))
	p.waitEvaluates("a change offered in its place", `document.querySelector('#form-ticket-link').elements.object.value`,
		"change")

	if options := offered(); len(options) != 1 {
		t.Errorf("the form names a change in place of an item its reader may no longer search, and offers %q", options)
	}
}

// A ticket's merge offers what its newest search found, for the ticket open. An
// older search answered last was drawn in place of the newer one, and a search
// made for one ticket and answered once another was open filled the other's
// choice while its box stood empty.
func TestTheMergeOffersWhatItsNewestSearchFound(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Gamma lamp', 'Delta fan', 'Alpha printer', 'Beta screen']) {
			await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });
		}`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.openTicketTitled("Gamma lamp")

	const choice = `#form-ticket-merge [name="intoId"]`
	const box = `#form-ticket-merge [name="find"]`

	p.holdTheAnswerTo("q=Alpha")
	p.searchFor(box, "Alpha")
	p.awaitTheHeldRequest()
	p.searchFor(box, "Beta")
	p.waitForText(choice, "Beta screen")
	p.answerTheHeldRequest()

	if offered := p.text(choice); strings.Contains(offered, "Alpha") {
		t.Errorf("searched for Alpha and then for Beta, and once Alpha's answer came last the merge offers %q", offered)
	}

	p.holdTheAnswerTo("q=Alpha")
	p.searchFor(box, "Alpha")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Delta fan")
	p.answerTheHeldRequest()

	if offered := p.text(choice); strings.Contains(offered, "Alpha") {
		t.Errorf("a search made for one ticket was answered once another was open, and its merge offers %q", offered)
	}
}

// openTicketTitled opens the ticket of the list with the title given.
func (p *page) openTicketTitled(title string) {
	p.pressRowOf("#table-tickets", title)
	p.waitForText("#ticket-heading", title)
}

// pressRowOf presses the link in the row of a table that holds the words given,
// and leaves what it opens to come in its own time.
func (p *page) pressRowOf(table, words string) {
	p.waitForText(table+" tbody", words)
	p.run("press "+words, chromedp.Evaluate(`[...document.querySelectorAll('`+table+` tbody tr')]
		.find((row) => row.textContent.includes(`+jsString(words)+`)).querySelector('button.link').click()`, nil))
}

// The ticket opened last is the one shown. An open reads the ticket, and then
// its links, and an earlier open answered later drew itself over the later one:
// the ticket pressed first came back, or - its links arriving last - stood under
// the heading of the other with its own links and correction form, so that a
// link made or a correction saved went to a ticket nobody was looking at. An
// open answered once the ticket was put away opened it again, after a sign-out
// for whoever signed in next, and one that failed put away the ticket opened
// after it.
func TestTheTicketOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Alpha uint `json:"alpha"`
		Beta  uint `json:"beta"`
		Gone  uint `json:"gone"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const opened = async (title) => (await send('/tickets', { title, queueId: desk.id, body: 'It broke.' })).id;
		const made = { alpha: await opened('Alpha printer'), beta: await opened('Beta screen'), gone: await opened('Gamma lamp') };
		await refreshAll();
		return made;
	})()`, &made)

	type card struct{ Heading, Links, Form string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			heading: document.querySelector('#ticket-heading').textContent,
			links: document.querySelector('#ticket-links').dataset.record ?? '',
			form: document.querySelector('#form-ticket').elements.id.value,
		})`, &got)

		return got
	}
	holds := func(title string, id uint) bool {
		got := shown()

		return strings.Contains(got.Heading, title) && got.Links == fmt.Sprint(id) && got.Form == fmt.Sprint(id)
	}

	p.run("open the tickets", p.openScreen("tickets"))

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Beta screen")
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if p.visible("#ticket-detail") {
		t.Errorf("Alpha was pressed and the ticket put away before it came, and it opened all the same: %+v", shown())
	}

	p.openTicketTitled("Beta screen")
	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#ticket-detail") {
		t.Errorf("Alpha was put away before its links came, and they were drawn all the same: %+v", got)
	}

	p.lose(fmt.Sprintf("/tickets/%d", made.Gone))
	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d", made.Gone))
	p.pressRowOf("#table-tickets", "Gamma lamp")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Beta screen")
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Gamma, gone, was pressed and then Beta, and once Gamma's refusal came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Beta))
	p.pressRowOf("#table-tickets", "Beta screen")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Alpha printer")
	p.waitEvaluates("Alpha's links drawn", `document.querySelector('#ticket-links').dataset.record ?? ''`,
		fmt.Sprint(made.Alpha))
	p.answerTheHeldRequest()

	if !holds("Alpha printer", made.Alpha) {
		t.Errorf("Beta was pressed and then Alpha, and once Beta's links came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#ticket-detail") {
		t.Errorf("Alpha was pressed and the account signed out before its links came, and it was opened for "+
			"whoever signs in next: %+v", got)
	}
}

// A configuration item's reference to another record offers what its newest
// search found: an older search answered last was drawn in place of the newer.
func TestAnItemsReferenceOffersWhatItsNewestSearchFound(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/contacts', { name: 'Alpha Ahrens' });
		await send('/contacts', { name: 'Beta Berg' });`)

	p.run("open the assets", p.openScreen("assets"), chromedp.WaitVisible("#configitem-card", chromedp.ByID))
	p.run("add an item", p.click("#configitem-new"), chromedp.WaitVisible("#configitem-detail", chromedp.ByID))
	p.run("choose the computer", p.chooseOptionByText(`#form-configitem [name="classId"]`, "computer"),
		chromedp.WaitVisible(`#configitem-attributes [data-key="OwnerContact"]`, chromedp.ByQuery))

	const owner = `#configitem-attributes [data-key="OwnerContact"] .ci-choice`

	p.holdTheAnswerTo("q=Alpha")
	p.searchFor(owner+` input[type="search"]`, "Alpha")
	p.awaitTheHeldRequest()
	p.searchFor(owner+` input[type="search"]`, "Beta")
	p.waitForText(owner+" select", "Beta Berg")
	p.answerTheHeldRequest()

	if offered := p.text(owner + " select"); strings.Contains(offered, "Alpha") {
		t.Errorf("searched for Alpha and then for Beta, and once Alpha's answer came last the owner offers %q", offered)
	}
}

// The item opened last is the one shown, and a new item's fields are those of
// the class chosen last. An earlier open answered later drew itself over the
// later one, and one answered once the item was put away opened it again; a
// class chosen and then another drew the first one's fields under the second
// one's name once its definition or its lists came, and into a form put away.
func TestTheItemOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Alpha    uint `json:"alpha"`
		Beta     uint `json:"beta"`
		Gone     uint `json:"gone"`
		Software uint `json:"software"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const classes = (await api('/cmdb/classes')).items;
		const place = classes.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => (a.sub && a.sub.length ? { sub: least(a.sub) } : {}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		const deploymentStateId = await offered('ITSM::ConfigItem::DeploymentState');
		const incidentStateId = await offered('ITSM::Core::IncidentState');
		const item = async (name) => (await send('/cmdb/items', { classId: place.id, name, deploymentStateId,
			incidentStateId, data: least(definition.attributes) })).id;
		const made = { alpha: await item('Alpha office'), beta: await item('Beta office'),
			gone: await item('Gamma office'), software: classes.find((entry) => entry.name === 'software').id };
		await refreshAll();
		return made;
	})()`, &made)

	// Item is the one the versions under the form and "back to the newest" follow.
	type card struct{ Form, Name, Item string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			form: document.querySelector('#form-configitem').elements.id.value,
			name: document.querySelector('#form-configitem').elements.name.value,
			item: String(itemShown?.item?.id ?? ''),
		})`, &got)

		return got
	}
	beta := card{Form: fmt.Sprint(made.Beta), Name: "Beta office", Item: fmt.Sprint(made.Beta)}
	fields := func() string {
		var keys string

		p.evalJSON(`JSON.stringify([...document.querySelectorAll('#configitem-attributes [data-key]')]
			.map((field) => field.dataset.key).join(' '))`, &keys)

		return keys
	}

	p.run("open the assets", p.openScreen("assets"))

	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/items/%d/versions", made.Alpha))
	p.pressRowOf("#table-configitem", "Alpha office")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-configitem", "Beta office")
	p.waitEvaluates("Beta open", `document.querySelector('#form-configitem').elements.name.value`, "Beta office")
	p.answerTheHeldRequest()

	if got := shown(); got != beta {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the form holds %+v", got)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/items/%d/versions", made.Alpha))
	p.pressRowOf("#table-configitem", "Alpha office")
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#configitem-cancel"))
	p.answerTheHeldRequest()

	if p.visible("#configitem-detail") {
		t.Errorf("Alpha was pressed and put away before it came, and it opened all the same: %+v", shown())
	}

	p.lose(fmt.Sprintf("/cmdb/items/%d", made.Gone))
	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/items/%d", made.Gone))
	p.pressRowOf("#table-configitem", "Gamma office")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-configitem", "Beta office")
	p.waitEvaluates("Beta open", `document.querySelector('#form-configitem').elements.name.value`, "Beta office")
	p.answerTheHeldRequest()

	if got := shown(); got != beta || !p.visible("#configitem-detail") {
		t.Errorf("Gamma, gone, was pressed and then Beta, and once Gamma's refusal came last the form holds %+v", got)
	}

	p.run("add an item", p.click("#configitem-new"), chromedp.WaitVisible("#configitem-detail", chromedp.ByID))
	p.holdTheAnswerTo("Computer%3A%3AType")
	p.run("choose the computer", p.chooseOptionByText(`#form-configitem [name="classId"]`, "computer"))
	p.awaitTheHeldRequest()
	p.run("choose the location", p.chooseOptionByText(`#form-configitem [name="classId"]`, "location"),
		chromedp.WaitVisible(`#configitem-attributes [data-key="GLN"]`, chromedp.ByQuery))

	location := fields()

	p.answerTheHeldRequest()

	if got := fields(); got != location {
		t.Errorf("the computer was chosen and then the location, and once the computer's lists came last the "+
			"form holds the fields %q in place of %q", got, location)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/cmdb/classes/%d/definitions", made.Software))
	p.run("choose the software", p.chooseOptionByText(`#form-configitem [name="classId"]`, "software"))
	p.awaitTheHeldRequest()
	p.run("choose the location again", p.chooseOptionByText(`#form-configitem [name="classId"]`, "location"))
	p.answerTheHeldRequest()

	if got := fields(); got != location {
		t.Errorf("the software was chosen and then the location, and once the software's definition came last "+
			"the form holds the fields %q in place of %q", got, location)
	}

	p.holdTheAnswerTo("Hardware%3A%3AType")
	p.run("choose the hardware", p.chooseOptionByText(`#form-configitem [name="classId"]`, "hardware"))
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#configitem-cancel"))
	p.answerTheHeldRequest()

	if got := fields(); got != "" {
		t.Errorf("the hardware was chosen and the new item put away before its lists came, and the form holds "+
			"the fields %q", got)
	}
}

// The change opened last is the one shown, as the ticket and the item opened
// last are: an earlier open answered later drew itself over the later one, one
// answered once the change was put away or a new one begun opened it again, and
// one that failed put away the change opened after it.
func TestTheChangeOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Alpha uint `json:"alpha"`
		Beta  uint `json:"beta"`
		Gone  uint `json:"gone"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const change = async (title) => (await send('/changes', { title })).id;
		const made = { alpha: await change('Alpha swap'), beta: await change('Beta swap'), gone: await change('Gamma swap') };
		await refreshAll();
		return made;
	})()`, &made)

	// Change is the one the standing, the work orders and the moves follow.
	type card struct{ Form, Title, Change string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			form: document.querySelector('#form-itsmchange').elements.id.value,
			title: document.querySelector('#form-itsmchange').elements.title.value,
			change: String(itsmChangeShown?.id ?? ''),
		})`, &got)

		return got
	}
	beta := card{Form: fmt.Sprint(made.Beta), Title: "Beta swap", Change: fmt.Sprint(made.Beta)}
	betaOpen := func() {
		p.waitEvaluates("Beta open", `document.querySelector('#form-itsmchange').elements.title.value`, "Beta swap")
	}

	p.run("open the changes", p.openScreen("changes"))

	p.holdTheAnswerTo(fmt.Sprintf("/changes/%d/work-orders", made.Alpha))
	p.pressRowOf("#table-itsmchange", "Alpha swap")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-itsmchange", "Beta swap")
	betaOpen()
	p.answerTheHeldRequest()

	if got := shown(); got != beta {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the form holds %+v", got)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/changes/%d/work-orders", made.Alpha))
	p.pressRowOf("#table-itsmchange", "Alpha swap")
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#itsmchange-cancel"))
	p.answerTheHeldRequest()

	if p.visible("#itsmchange-detail") {
		t.Errorf("Alpha was pressed and put away before it came, and it opened all the same: %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/changes/%d/work-orders", made.Alpha))
	p.pressRowOf("#table-itsmchange", "Alpha swap")
	p.awaitTheHeldRequest()
	p.run("begin a new change", p.click("#itsmchange-new"))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) {
		t.Errorf("Alpha was pressed and a new change begun before it came, and the form holds %+v", got)
	}

	p.lose(fmt.Sprintf("/changes/%d", made.Gone))
	p.holdTheAnswerTo(fmt.Sprintf("/changes/%d", made.Gone))
	p.pressRowOf("#table-itsmchange", "Gamma swap")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-itsmchange", "Beta swap")
	betaOpen()
	p.answerTheHeldRequest()

	if got := shown(); got != beta || !p.visible("#itsmchange-detail") {
		t.Errorf("Gamma, gone, was pressed and then Beta, and once Gamma's refusal came last the form holds %+v", got)
	}
}

// lose deletes a record through the API and waits until it is gone, so that a
// request made after it is answered as for a record that is not there.
func (p *page) lose(path string) {
	var gone bool

	p.awaitJSON(`api(`+jsString(path)+`, { method: 'DELETE' }).then(() => true)`, &gone)
}

// chooseKindToLink chooses the kind of record the ticket's link form searches.
func (p *page) chooseKindToLink(kind string) {
	p.run("look for "+kind, chromedp.Evaluate(`(() => {
		const kind = document.querySelector('#form-ticket-link').elements.object;
		kind.value = `+jsString(kind)+`;
		kind.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))
}

// holdTheAnswerTo sends every request of the page whose address holds words at
// once, as the page would, and holds its answer back until
// answerTheHeldRequest: the server has answered, and the answer has not
// arrived yet. A case may hold again once an answer has arrived; each hold
// keeps its own marks, because a request passing through an earlier hold is
// not the one the later hold waits for.
func (p *page) holdTheAnswerTo(words string) {
	var ready bool

	p.awaitJSON(`(async () => {
		const real = api;
		let release;
		const held = new Promise((resolve) => { release = resolve; });
		const hold = { asked: false, answered: false };

		window.api = (path, options) => {
			if (!String(path).includes(`+jsString(words)+`)) return real(path, options);

			hold.asked = true;
			const answer = real(path, options);

			return held.then(() => answer).finally(() => { hold.answered = true; });
		};

		window.heldAsked = () => hold.asked;
		window.answerHeld = async () => {
			release();
			while (!hold.answered) await new Promise((resolve) => setTimeout(resolve, 20));
			await new Promise((resolve) => setTimeout(resolve, 200));
			return true;
		};

		return true;
	})()`, &ready)
}

// awaitTheHeldRequest waits until the request whose answer is held has gone.
func (p *page) awaitTheHeldRequest() {
	var asked bool

	p.awaitJSON(`(async () => { while (!window.heldAsked()) await new Promise((r) => setTimeout(r, 20)); return true; })()`,
		&asked)
}

// answerTheHeldRequest lets the held answer arrive, and waits for whatever it
// sets off to be done.
func (p *page) answerTheHeldRequest() {
	var answered bool

	p.awaitJSON(`answerHeld()`, &answered)
}

// searchFor types words into a search box, as typing would.
func (p *page) searchFor(box, words string) {
	p.run("search for "+words, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const box = document.querySelector('%s');
		box.value = %q;
		box.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, box, words), nil))
}

// submitSearch writes words into a search box and sends its form, for a search
// that waits to be sent rather than answering as it is typed.
func (p *page) submitSearch(box, words string) {
	p.run("search for "+words, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const box = document.querySelector('%s');
		box.value = %q;
		box.form.requestSubmit();
	})()`, box, words), nil))
}
