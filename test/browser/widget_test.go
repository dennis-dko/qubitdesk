//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A widget is put on the overview from a saved search: a count of what it
// finds, and a chart of it by state, whose bars carry the states' names. A
// ticket opened afterwards raises the count on its own, while the overview is
// on screen and nobody reloads it, and a widget taken away is gone.
func TestAWidgetShowsWhatASavedSearchFindsAndFollowsIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'The printer jams.' });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'Paper is stuck.' });
		await send('/me/ticket-searches', { name: 'Still to do', query: 'unfinished=true' });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the overview", p.click(`#tabs .tab[data-view="overview"]`),
		chromedp.WaitVisible("#overview-widgets-card", chromedp.ByID))

	p.run("put a count up", p.startCreating("widget"),
		p.chooseOptionByText(`#form-widget [name="searchId"]`, "Still to do"),
		p.chooseOption(`#form-widget [name="kind"]`, "count"),
		p.click("#widget-submit"))
	p.waitEvaluates("the count of what the search finds", `(() => {
		const value = document.querySelector('#overview-widgets .widget .overview-value');
		return value ? value.textContent : '';
	})()`, "2")

	p.run("put a chart up", p.startCreating("widget"),
		p.chooseOptionByText(`#form-widget [name="searchId"]`, "Still to do"),
		p.chooseOption(`#form-widget [name="kind"]`, "chart"),
		p.chooseOption(`#form-widget [name="breakdown"]`, "state"),
		p.chooseOption(`#form-widget [name="refreshSeconds"]`, "60"),
		p.click("#widget-submit"))
	p.waitEvaluates("a bar for the new tickets", `(() => {
		const bar = document.querySelector('#overview-widgets .widget-bar');
		return bar ? bar.getAttribute('aria-label') : '';
	})()`, "new: 2")

	p.run("open a third ticket elsewhere", chromedp.Evaluate(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await fetch('/api/v1/tickets', {
			method: 'POST', credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': document.cookie.split(';').map((c) => c.trim())
				.find((c) => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '' },
			body: JSON.stringify({ title: 'Toner', queueId: desk.id, body: 'Toner is low.' }),
		});
		return true;
	})()`, nil, awaitPromise))
	p.waitEvaluates("the count raised without a reload", `(() => {
		const value = document.querySelector('#overview-widgets .widget .overview-value');
		return value ? value.textContent : '';
	})()`, "3")

	p.run("take the count away", p.click(`#overview-widgets .widget [data-action="delete"]`),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
		p.click(".confirm-actions button.danger"))
	p.waitEvaluates("one widget left", `String(document.querySelectorAll('#overview-widgets .widget').length)`, "1")

	if heading := p.text("#overview-widgets .widget h3"); !strings.Contains(heading, "Still to do") {
		t.Errorf("the chart left is headed %q; want its search's name", heading)
	}
}

// A bar of a chart opens the ticket list on the tickets it counts, whoever they
// are the tickets of: an agent by the name the bar carries, and nobody. The list
// could be asked for its reader's own alone once, and both opened every ticket
// the search behind the chart finds.
func TestABarOfAChartOpensTheTicketsItCounts(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const search = await send('/me/ticket-searches', { name: 'Still to do', query: 'unfinished=true' });
		await send('/me/dashboard-widgets', { searchId: search.id, kind: 'chart', breakdown: 'owner' });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.', ownerId: me.user.id });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'It is stuck.' });`)

	for _, bar := range []struct{ owner, ticket string }{
		{"nobody", "Paper stuck"},
		{"System Administrator", "Printer jams"},
	} {
		pressed := `#overview-widgets .widget-bar[aria-label="` + bar.owner + `: 1"]`

		p.run("open the overview", p.openScreen("overview"), chromedp.WaitVisible(pressed, chromedp.ByQuery))
		p.run("press the bar of "+bar.owner, p.click(pressed))
		p.waitShown("#table-tickets")
		p.waitEvaluates("the ticket the bar counts", listedTitles, bar.ticket)
		p.waitEvaluates("whose it is, in the search",
			`document.querySelector('#form-ticket-filter').elements.owner.selectedOptions[0].textContent`, bar.owner)
	}
}

// A ticket a widget lists is opened from there, and Back leads to the overview it
// was opened from. Its number used to fill the ticket's card behind the overview,
// where nobody saw that anything had happened.
func TestATicketInAWidgetIsOpenedFromTheOverview(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const search = await send('/me/ticket-searches', { name: 'Still to do', query: 'unfinished=true' });
		await send('/me/dashboard-widgets', { searchId: search.id, kind: 'list' });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	const listed = "#overview-widgets .widget-list .link"

	p.run("open the overview", p.openScreen("overview"), chromedp.WaitVisible(listed, chromedp.ByQuery))
	p.run("press the ticket's number", p.click(listed), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Printer jams")
	p.run("back", chromedp.Evaluate("history.back()", nil), chromedp.WaitVisible(listed, chromedp.ByQuery))
}

// An administrator offers the dashboard they arranged to the agents' role from
// the overview; an agent who has none of their own is then shown it, told it
// is their role's and offered nothing to change on it until they make it
// theirs - after which every widget carries its menu, and the way back to the
// role's dashboard is offered instead.
func TestTheAgentsStartWithTheDashboardTheirRoleIsOffered(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const search = await send('/me/ticket-searches', { name: 'Still to do', query: 'unfinished=true', shared: true });
		await send('/me/dashboard-widgets', { searchId: search.id, kind: 'count' });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the overview", p.click(`#tabs .tab[data-view="overview"]`),
		chromedp.WaitVisible("#form-widget-role", chromedp.ByID),
		p.chooseOptionByText(`#form-widget-role [name="roleId"]`, "Ticket Agent Base Permission"),
		p.click(`#form-widget-role button[type="submit"]`))
	p.waitForText("#toast", "The role starts its agents with this dashboard now.")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settleWelcome()

	p.run("open the overview", p.click(`#tabs .tab[data-view="overview"]`),
		chromedp.WaitVisible("#widget-inherited", chromedp.ByID))
	p.waitEvaluates("the role's count shown without a menu", `(() => {
		const widget = document.querySelector('#overview-widgets .widget');
		return widget ? String(Boolean(widget.querySelector('.row-more'))) : 'none';
	})()`, "false")

	p.run("make it mine", p.click("#widget-adopt"))
	p.waitEvaluates("the count carrying its menu", `(() => {
		const widget = document.querySelector('#overview-widgets .widget');
		return widget ? String(Boolean(widget.querySelector('.row-more'))) : 'none';
	})()`, "true")

	if p.visible("#widget-inherited") || p.visible("#widget-adopt") || !p.visible("#widget-reset") {
		t.Error("once the dashboard is hers, the overview still says it is the role's, or offers no way back")
	}
}
