//go:build browser

package browser

import (
	"fmt"
	"testing"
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

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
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

	p.makeThroughTheAPI(`const place = (await api('/cmdb/classes')).items.find((entry) => entry.name === 'location');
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
	p.pagesOnTheServer(t, "#table-asset")

	// What is asked for next begins at its own first page.
	const pager = `.table-wrap:has(> #table-asset) + .pager`

	p.run("turn the page", p.click(pager+` [data-page="next"]`))
	p.waitForText(pager+` .pager-page`, "Page 2 of 3")
	p.pickAssets("Location")
	p.waitForText("#asset-list-card .list-said", "Location · 26 assets")
	p.waitForText(pager+` .pager-page`, "Page 1 of 3")
}

func TestTheChangesPageWithThePagerEveryListHas(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`for (let i = 1; i <= 26; i++) {
			await send('/changes', { title: 'Change ' + i });
		}`)

	p.run("open the changes", p.openScreen("changes"))
	p.pagesOnTheServer(t, "#table-itsmchange")
}

// makeThroughTheAPI runs a script making records through the API, with send at
// hand for a POST, and reads every list again.
func (p *page) makeThroughTheAPI(script string) {
	p.t.Helper()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		`+script+`
		await refreshAll();
		return true;
	})()`, &made)
}

// pagesOnTheServer turns the pages of a list of twenty-six, one more than a page
// holds unless somebody chose otherwise, with the pager under its box:
// twenty-five, then the one left, then ten a page.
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
