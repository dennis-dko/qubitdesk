//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The overview counts the agent's own work, each queue's and the last two
// weeks', and every number leads somewhere: the day's tooltip says what its
// columns show, and a tile opens the ticket list searched for what it counts.
func TestTheOverviewCountsAnAgentsWorkAndOpensIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.', ownerId: me.user.id });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'Still stuck.' });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the overview", p.click(`.tab[data-view="overview"]`),
		chromedp.WaitVisible("#overview-tiles", chromedp.ByID))
	p.waitEvaluates("the agent's own tickets counted",
		`document.querySelector('.overview-tile[data-tile="owned"] .overview-value').textContent`, "1")
	p.waitForText("#table-overview-queues tbody", "Service Desk")

	// The Service Desk's own row, found by its name: Junk, which ships beside it,
	// sorts before it, and Monitoring's row under it carries its name too.
	var desk string

	p.awaitJSON(`[...document.querySelectorAll('#table-overview-queues tbody tr')]
		.find((row) => row.cells[0].textContent.trim() === 'Service Desk')?.textContent ?? ''`, &desk)

	if !strings.Contains(desk, "2") {
		t.Errorf("the desk's row reads %q; want its two new tickets", desk)
	}

	p.waitEvaluates("the columns drawn", `String(document.querySelectorAll('#overview-chart .chart-bar').length > 0)`,
		"true")

	// Read as it is shown: the two tickets just opened have the overview drawn again a
	// moment later, with nothing pointed at.
	var tip string

	p.run("look at today", chromedp.Evaluate(`(() => {
		document.querySelector('#overview-chart .chart-hit:last-of-type').dispatchEvent(new Event('focus'));
		const shown = document.querySelector('#overview-chart .chart-tip');
		return shown.hidden ? '' : shown.textContent;
	})()`, &tip))

	if !strings.Contains(tip, "2") || !strings.Contains(tip, "Opened") {
		t.Errorf("today's tooltip says %q; want the two tickets opened", tip)
	}

	p.run("bring the chart into view", chromedp.ScrollIntoView("#overview-days-card", chromedp.ByID))
	p.saveShot(t, "overview.png")

	p.run("open what is mine", p.click(`.overview-tile[data-tile="owned"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitEvaluates("the list narrowed to the agent's own",
		`String(document.querySelectorAll('#table-tickets tbody tr').length)`, "1")
	p.waitForText("#table-tickets tbody", "Printer jams")

	if owner := p.value(`#form-ticket-filter [name="owner"]`); owner != "me" {
		t.Errorf("the tile opened the ticket list on the agent's own tickets, and the search says owner %q", owner)
	}
}
