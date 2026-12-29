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
	p.tellTheListNothing()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.newestSearchWins(t, "#table-tickets tbody", `#form-ticket-narrow [name="q"]`, p.searchFor)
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
		for (const name of ['Alpha office', 'Alpha shed', 'Beta office']) {
			await send('/cmdb/items', { classId: place.id, name,
				deploymentStateId: deployment, incidentStateId: incident, data: least(definition.attributes) });
		}`)

	p.run("open the assets", p.openScreen("assets"))
	p.newestSearchWins(t, "#table-asset tbody", assetSearch, p.submitSearch)
	p.waitEvaluates("how many the charts count", `document.querySelector('#asset-class-chart .chart-total').textContent`, "1 in 1 class")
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
	p.newestSearchWins(t, "#table-organisation tbody", organisationFilter, p.searchFor)
}

func TestTheCustomersShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/organisations', { name: 'Alpha Industries' });
		await send('/organisations', { name: 'Beta Works' });`)

	p.run("open the customers", p.openScreen("customers"))
	p.newestSearchWins(t, "#table-organisation tbody", customerSearch, p.submitSearch)
}

func TestTheContactsShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/contacts', { name: 'Alpha Ahrens' });
		await send('/contacts', { name: 'Beta Berg' });`)

	p.run("open the customers", p.openScreen("customers"))
	p.newestSearchWins(t, "#table-contact tbody", contactFilter, p.searchFor)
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
	p.searchFor(`#form-ticket-narrow [name="q"]`, "Alpha")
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
// each record described from fields it does not have - an asset as
// a change reads "00000001 undefined" - and linking one linked the record of
// the chosen kind that has its id. Another ticket opened finds the form naming an
// item, and a search for a change made in the one before then filled it; and a
// kind its reader may no longer search gives way to the next, which left what had
// been found of it on offer under the other's name.
func TestTheLinkFormOffersOnlyTheKindItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Gamma lamp', queueId: desk.id, body: 'It flickers.' });
		await send('/tickets', { title: 'Delta fan', queueId: desk.id, body: 'It hums.' });
		const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => (a.sub && a.sub.length ? { sub: least(a.sub) } : {}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		await send('/cmdb/items', { classId: place.id, name: 'Alpha office',
			deploymentStateId: await offered('ITSM::ConfigItem::DeploymentState'),
			incidentStateId: await offered('ITSM::Core::IncidentState'), data: least(definition.attributes) });
		await send('/changes', { title: 'Alpha swap' });`)

	p.openTicketTitled("Gamma lamp")
	p.run("its links", p.click("#ticket-link"), chromedp.WaitVisible("#form-ticket-link", chromedp.ByID))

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
	p.openTicketTitled("Delta fan")
	p.answerTheHeldRequest()

	if options := offered(); len(options) != 1 {
		t.Errorf("another ticket was opened while a change was searched for, and its form, naming an item, offers %q",
			options)
	}

	p.searchFor(`#form-ticket-link [name="find"]`, "Alpha")
	p.waitForText(choice, "Alpha office")
	p.run("the items are no longer this account's to read", chromedp.Evaluate(
		`me.permissions = me.permissions.filter((permission) => permission !== 'assets:read')`, nil))
	p.openTicketTitled("Delta fan")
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
	p.run("ask to merge it", p.click("#ticket-merge"), chromedp.WaitVisible("#form-ticket-merge", chromedp.ByID))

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
	p.run("think better of it", p.click("#ticket-merge-cancel"))
	p.openTicketTitled("Delta fan")
	p.run("ask to merge the other", p.click("#ticket-merge"), chromedp.WaitVisible("#form-ticket-merge", chromedp.ByID))
	p.answerTheHeldRequest()

	if offered := p.text(choice); strings.Contains(offered, "Alpha") {
		t.Errorf("a search made for one ticket was answered once another was open, and its merge offers %q", offered)
	}
}

// An asset's reference to another record offers what its newest
// search found: an older search answered last was drawn in place of the newer.
func TestAnItemsReferenceOffersWhatItsNewestSearchFound(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/contacts', { name: 'Alpha Ahrens' });
		await send('/contacts', { name: 'Beta Berg' });`)

	p.beginAnAsset("Computer")

	const owner = `#form-asset [data-key="OwnerContact"]`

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

// chooseKindToLink chooses the kind of record the ticket's link form searches.
func (p *page) chooseKindToLink(kind string) {
	p.run("look for "+kind, chromedp.Evaluate(`(() => {
		const kind = document.querySelector('#form-ticket-link').elements.object;
		kind.value = `+jsString(kind)+`;
		kind.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))
}

// holdTheAnswerTo sends every request of the page whose address holds words -
// with its method before it, as in "POST /tickets" - at once, as the page would,
// and holds its answer back until answerTheHeldRequest: the server has answered,
// and the answer has not arrived yet. A case may hold again once an answer has
// arrived; each hold keeps its own marks, because a request passing through an
// earlier hold is not the one the later hold waits for.
func (p *page) holdTheAnswerTo(words string) {
	p.hold(words, "real(path, options)")
}

// holdTheRequest holds such a request back itself, as a slow line does: the server has not heard of
// it yet, and what is read meanwhile is answered as though it had not been made.
func (p *page) holdTheRequest(words string) {
	p.hold(words, "held.then(() => real(path, options))")
}

// hold has the next request whose address holds words made by this script, and its answer wait for
// answerTheHeldRequest.
func (p *page) hold(words, made string) {
	var ready bool

	p.awaitJSON(`(async () => {
		const real = api;
		let release;
		const held = new Promise((resolve) => { release = resolve; });
		const hold = { asked: false, arrived: false, answered: false };

		window.api = (path, options) => {
			if (!((options?.method ?? 'GET') + ' ' + path).includes(`+jsString(words)+`)) return real(path, options);

			hold.asked = true;
			const answer = `+made+`;
			answer.then(() => { hold.arrived = true; }, () => { hold.arrived = true; });

			return held.then(() => answer).finally(() => { hold.answered = true; });
		};

		window.heldAsked = () => hold.asked;
		window.heldArrived = () => hold.arrived;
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

// awaitTheHeldAnswer waits until the server has answered the held request, so
// that letting the answer go hands it to the page at once rather than whenever
// the server is done: a case that lets it go together with something else
// otherwise races the server rather than the page.
func (p *page) awaitTheHeldAnswer() {
	var arrived bool

	p.awaitJSON(`(async () => { while (!window.heldArrived()) await new Promise((r) => setTimeout(r, 20)); return true; })()`,
		&arrived)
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
