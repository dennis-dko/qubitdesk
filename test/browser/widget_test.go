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
