//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// Every list the server pages turns its pages with the pager every list has: how
// many rows a page holds, kept per account, which of how many are shown, and the
// steps between pages, each asking the server for its part. The tickets, the
// configuration items and the changes paged with buttons of their own - a
// previous, a next and a line of counts between them - which offered no page
// size and were told one by one to forget their page at a sign-out.
func TestTheTicketListPagesWithThePagerEveryListHas(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 26; i++) {
			await send('/tickets', { title: 'Ticket ' + i, queueId: desk.id, body: 'Number ' + i + '.' });
		}`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.pagesOnTheServer(t, "#table-tickets")
}

func TestTheConfigurationItemsPageWithThePagerEveryListHas(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
		const definition = (await api('/cmdb/classes/' + place.id + '/definitions')).items[0];
		const least = (attributes) => Object.fromEntries(attributes.filter((a) => a.countMin > 0).map((a) => [a.key,
			Array.from({ length: a.countMin }, () => (a.sub && a.sub.length ? { sub: least(a.sub) } : {}))]));
		const offered = async (list) => (await api('/general-catalog?class=' + list)).items.find((v) => v.valid).id;
		const deployment = await offered('ITSM::ConfigItem::DeploymentState');
		const incident = await offered('ITSM::Core::IncidentState');
		for (let i = 1; i <= 26; i++) {
			await send('/cmdb/items', { classId: place.id, name: 'Office ' + i,
				deploymentStateId: deployment, incidentStateId: incident, data: least(definition.attributes) });
		}`)

	p.run("open the assets", p.openScreen("assets"))
	p.pagesOnTheServer(t, "#table-configitem")
}

func TestTheChangesPageWithThePagerEveryListHas(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`for (let i = 1; i <= 26; i++) {
			await send('/changes', { title: 'Change ' + i });
		}`)

	p.run("open the changes", p.openScreen("changes"))
	p.pagesOnTheServer(t, "#table-itsmchange")
}

// make26 runs a script making twenty-six records through the API, one more
// than a page holds unless somebody chose otherwise, and reads every list again.
func (p *page) make26(script string) {
	p.t.Helper()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		`+script+`
		await refreshAll();
		return true;
	})()`, &made)
}

// pagesOnTheServer turns the pages of a list of twenty-six with the pager under
// its box: twenty-five, then the one left, then ten a page.
func (p *page) pagesOnTheServer(t *testing.T, table string) {
	t.Helper()

	nav := fmt.Sprintf(`.table-wrap:has(> %s) + .pager`, table)
	rows := table + ` tbody tr`

	p.waitShown(nav)
	p.waitForText(nav+` .pager-range`, "1–25 of 26")

	if got := p.count(rows); got != 25 {
		t.Errorf("%s shows %d rows on its first page, want 25", table, got)
	}

	p.run("go to the next page", p.click(nav+` [data-page="next"]`))
	p.waitForText(nav+` .pager-range`, "26–26 of 26")

	if got := p.count(rows); got != 1 {
		t.Errorf("%s shows %d rows on its second page, want the one left", table, got)
	}

	p.run("show ten a page", p.chooseOption(nav+` select.pager-size`, "10"))
	p.waitForText(nav+` .pager-page`, "Page 1 of 3")

	if got := p.count(rows); got != 10 {
		t.Errorf("%s shows %d rows at ten a page", table, got)
	}
}

// A list the server pages shows the answer to its newest search, whichever
// answer arrives last. A search the server answers slowly is overtaken by the
// one typed after it, and its answer, arriving afterwards, is dropped rather
// than drawn under the newer words. The administration log's search kept to
// that already; the tickets, the items and the changes drew whatever came back
// last.
func TestTheTicketListShowsItsNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.newestSearchWins(t, "#table-tickets", "#form-ticket-filter")
}

func TestTheConfigurationItemsShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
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
	p.newestSearchWins(t, "#table-configitem", "#form-configitem-filter")
}

func TestTheChangesShowTheirNewestSearch(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.make26(`await send('/changes', { title: 'Alpha swap' });
		await send('/changes', { title: 'Beta swap' });`)

	p.run("open the changes", p.openScreen("changes"))
	p.newestSearchWins(t, "#table-itsmchange", "#form-itsmchange-filter")
}

// newestSearchWins searches a list for Alpha, holds the server's answer back,
// searches for Beta, waits for Beta's answer to be drawn and only then lets
// Alpha's arrive.
func (p *page) newestSearchWins(t *testing.T, table, filter string) {
	t.Helper()

	p.waitForText(table+" tbody", "Beta")
	p.holdTheAnswerTo("q=Alpha")
	p.searchFor(filter, "Alpha")
	p.awaitTheHeldRequest()
	p.searchFor(filter, "Beta")

	var ready bool

	p.awaitJSON(fmt.Sprintf(`(async () => {
		const shows = () => document.querySelector('%s tbody').textContent;
		while (!shows().includes('Beta') || shows().includes('Alpha')) await new Promise((r) => setTimeout(r, 20));
		return true;
	})()`, table), &ready)

	p.answerTheHeldRequest()

	if shown := p.text(table + " tbody"); strings.Contains(shown, "Alpha") || !strings.Contains(shown, "Beta") {
		t.Errorf("searched for Alpha and then for Beta, and once Alpha's answer came last %s shows %q",
			table, shown)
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

	p.make26(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Alpha")
	p.holdTheAnswerTo("q=Alpha")
	p.searchFor("#form-ticket-filter", "Alpha")
	p.awaitTheHeldRequest()

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if shown := p.text("#table-tickets tbody"); strings.Contains(shown, "Alpha") {
		t.Errorf("the answer to a search made before the sign-out was drawn after it: the list holds %q", shown)
	}
}

// holdTheAnswerTo sends every request of the page whose address holds words at
// once, as the page would, and holds its answer back until
// answerTheHeldRequest: the server has answered, and the answer has not
// arrived yet.
func (p *page) holdTheAnswerTo(words string) {
	var ready bool

	p.awaitJSON(`(async () => {
		const real = api;
		let release;
		const held = new Promise((resolve) => { release = resolve; });

		window.heldAsked = false;
		window.heldAnswered = false;

		window.api = (path, options) => {
			if (!String(path).includes(`+jsString(words)+`)) return real(path, options);

			window.heldAsked = true;
			const answer = real(path, options);

			return held.then(() => answer).finally(() => { window.heldAnswered = true; });
		};

		window.answerHeld = async () => {
			release();
			while (!window.heldAnswered) await new Promise((resolve) => setTimeout(resolve, 20));
			await new Promise((resolve) => setTimeout(resolve, 200));
			return true;
		};

		return true;
	})()`, &ready)
}

// awaitTheHeldRequest waits until the request whose answer is held has gone.
func (p *page) awaitTheHeldRequest() {
	var asked bool

	p.awaitJSON(`(async () => { while (!window.heldAsked) await new Promise((r) => setTimeout(r, 20)); return true; })()`,
		&asked)
}

// answerTheHeldRequest lets the held answer arrive, and waits for whatever it
// sets off to be done.
func (p *page) answerTheHeldRequest() {
	var answered bool

	p.awaitJSON(`answerHeld()`, &answered)
}

// searchFor types words into a list's search, as typing would.
func (p *page) searchFor(filter, words string) {
	p.run("search for "+words, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const box = document.querySelector('%s').elements.q;
		box.value = %q;
		box.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, filter, words), nil))
}
