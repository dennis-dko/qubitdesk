//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// teamsInSight reads the teams beside the ticket list as they are shown: each
// one's name, and its tickets still to do that are free and all of them.
const teamsInSight = `[...document.querySelectorAll('#ticket-teams .lane-pick')].filter((pick) => pick.checkVisibility())
	.map((pick) => pick.querySelector('.lane-name').textContent + ' ' +
		pick.querySelector('.lane-count > [aria-hidden]').textContent).join(', ')`

// teamMarked reads which team beside the ticket list is marked as the one it shows.
const teamMarked = `[...document.querySelectorAll('#ticket-teams [aria-current="true"] .lane-name')]
	.map((name) => name.textContent).join('|')`

// The teams stand beside the tickets as the tree they are, each with what is
// still to do in it: the free tickets, and all of them. A finished one counts in
// none, and what stands in a team below another is that team's alone. A team
// pressed lists what its numbers count and is marked as what the list shows, and
// a ticket opened elsewhere moves the numbers and joins the list by itself. The
// teams below one fold away, and are still folded away on the next visit.
func TestTheTeamsSayWhatStandsInThemAndListIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const printers = await send('/queues', { name: 'Printers', parentId: desk.id });
		const closed = (await api('/ticket-states')).items.find((state) => state.name === 'closed');
		const change = (ticket, body) => api('/tickets/' + ticket.id, { method: 'PUT', body: JSON.stringify(body) });
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.' });
		await change(await send('/tickets', { title: 'Screen dark', queueId: desk.id, body: 'It stays dark.' }),
			{ locked: true });
		await change(await send('/tickets', { title: 'Mouse gone', queueId: desk.id, body: 'It is gone.' }),
			{ stateId: closed.id });
		await send('/tickets', { title: 'Printer jams', queueId: printers.id, body: 'It jams.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the teams with what stands in them", teamsInSight,
		"My teams 0 | 0, All teams 2 | 3, Junk 0 | 0, Service Desk 1 | 2, Monitoring 0 | 0, Printers 1 | 1")
	p.waitForText("#ticket-list-said", "All teams · 3 tickets")

	p.pickTeam("Service Desk")
	p.waitEvaluates("what is to do at the desk itself", listedTitles, "Screen dark|Server down")
	p.waitForText("#ticket-list-said", "Service Desk · 2 tickets")
	p.waitEvaluates("the team marked", teamMarked, "Service Desk")

	p.pickTeam("Printers")
	p.waitEvaluates("what is to do in the team below it", listedTitles, "Printer jams")
	p.waitForText("#ticket-list-said", "Service Desk › Printers · 1 ticket")
	p.waitEvaluates("the other team marked", teamMarked, "Printers")

	var opened bool

	// Through the API and with nothing drawn afterwards, as a colleague opens one.
	p.awaitJSON(`(async () => {
		const printers = (await api('/queues')).items.find((queue) => queue.name === 'Printers');
		await api('/tickets', { method: 'POST',
			body: JSON.stringify({ title: 'Toner low', queueId: printers.id, body: 'It is low.' }) });
		return true;
	})()`, &opened)
	p.waitEvaluates("the ticket opened elsewhere listed", listedTitles, "Toner low|Printer jams")
	p.waitEvaluates("and counted", teamsInSight,
		"My teams 0 | 0, All teams 3 | 4, Junk 0 | 0, Service Desk 1 | 2, Monitoring 0 | 0, Printers 2 | 2")
	p.waitEvaluates("the team still marked once the teams were drawn anew", teamMarked, "Printers")

	const folded = "My teams 0 | 0, All teams 3 | 4, Junk 0 | 0, Service Desk 1 | 2"

	p.run("fold the teams below the desk away", p.click("#ticket-teams .lane-fold"))
	p.waitEvaluates("the desk alone", teamsInSight, folded)

	p.reload()
	p.settled()
	p.run("open the tickets again", p.openScreen("tickets"))
	p.waitEvaluates("the teams below still folded away", teamsInSight, folded)

	if open := p.attr("#ticket-teams .lane-fold", "aria-expanded"); open != "false" {
		t.Errorf("the teams below the desk are folded away, and their button says aria-expanded=%q", open)
	}
}

// Where more than one team has teams below it, the line of every team folds all
// of them away with one press and out again with the next, and says which of the
// two a press does. What was folded so is folded on the next visit as well, and a
// team folded out by hand is there to be folded away again. A team below one that is
// not shown stands at the top.
func TestTheTeamsBelowEveryTeamFoldAwayAtOnce(t *testing.T) {
	t.Parallel()

	const (
		every  = `#ticket-teams .lane-fold[data-fold="every"]`
		folded = "My teams 0 | 0, All teams 0 | 0, Junk 0 | 0, Service Desk 0 | 0"
		out    = folded + ", Monitoring 0 | 0, Printers 0 | 0, Plotters 0 | 0"
	)

	p := open(t)
	p.readyAdmin()
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the teams with one that has a team below it", teamsInSight, folded+", Monitoring 0 | 0")

	if p.count(every) != 0 {
		t.Error("with one team to fold there is a second button folding the same one")
	}

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const printers = await send('/queues', { name: 'Printers', parentId: desk.id });
		await send('/queues', { name: 'Plotters', parentId: printers.id });`)
	p.waitEvaluates("two of them with teams below", teamsInSight, out)
	p.waitEvaluates("the line the button for every team stands on", `document.querySelector('`+every+`').closest('li').querySelector('.lane-name').textContent`, "All teams")

	press := func(what, teams, said, expanded string) {
		t.Helper()

		p.run(what, p.click(every))
		p.waitEvaluates(what, teamsInSight, teams)

		if title, state := p.attr(every, "title"), p.attr(every, "aria-expanded"); title != said || state != expanded {
			t.Errorf("after %s its button says %q, aria-expanded %q; want %q, %q", what, title, state, said, expanded)
		}
	}

	press("fold every team away", folded, "Fold every team out", "false")

	p.reload()
	p.settled()
	p.run("open the tickets again", p.openScreen("tickets"))
	p.waitEvaluates("every team still folded away", teamsInSight, folded)

	p.run("fold the desk out by hand", p.click(`#ticket-teams .lane-fold:not([data-fold="every"])`))
	p.waitEvaluates("what is right below the desk", teamsInSight,
		folded+", Monitoring 0 | 0, Printers 0 | 0")
	p.awaitJSON(`loadTicketTeams().then(() => true)`, nil)
	p.waitEvaluates("the teams below the printers still folded away once the teams were drawn anew", teamsInSight,
		folded+", Monitoring 0 | 0, Printers 0 | 0")

	press("fold every team away again", folded, "Fold every team out", "false")
	press("fold every team out", out, "Fold every team away", "true")

	p.makeThroughTheAPI(`const printers = (await api('/queues')).items.find((queue) => queue.name === 'Printers');
		await api('/queues/' + printers.id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`)
	p.waitEvaluates("the team below one out of use", teamsInSight,
		"My teams 0 | 0, All teams 0 | 0, Junk 0 | 0, Plotters 0 | 0, Service Desk 0 | 0, Monitoring 0 | 0")
}

// The list opens on what is still to do in the agent's own teams, once they
// chose some as theirs, and on every team they reach until then - where the list
// of their own teams says how one becomes theirs rather than standing empty.
func TestTheTicketListOpensOnTheAgentsOwnTeams(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const team = async (name) => (await api('/queues')).items.find((queue) => queue.name === name).id;
		await send('/tickets', { title: 'Printer jams', queueId: await team('Service Desk'), body: 'It jams.' });
		await send('/tickets', { title: 'Win a prize', queueId: await team('Junk'), body: 'Press here.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#ticket-list-said", "All teams · 2 tickets")
	p.pickTeam("My teams")
	p.waitForText("#table-tickets tbody", "None of the teams is yours yet.")

	var chosen bool

	p.awaitJSON(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await api('/me/notification-choices', { method: 'PUT',
			body: JSON.stringify({ followed: [desk.id], switchedOff: [], mailOff: [] }) });
		return true;
	})()`, &chosen)

	p.reload()
	p.settled()
	p.run("open the tickets with a team of their own", p.openScreen("tickets"))
	p.waitForText("#ticket-list-said", "My teams · 1 ticket")
	p.waitEvaluates("the team's ticket", listedTitles, "Printer jams")

	if asked := p.value(`#form-ticket-filter [name="queue"]`); asked != "mine" {
		t.Errorf("the list opened on the agent's own teams, and the search says team %q", asked)
	}
}

// pickTeam presses a team beside the ticket list, or one of the two lists over
// the teams, by its name.
func (p *page) pickTeam(name string) {
	p.t.Helper()

	p.run("ask for the tickets of "+name, chromedp.Evaluate(`[...document.querySelectorAll('#ticket-teams .lane-pick')]
		.find((pick) => pick.querySelector('.lane-name').textContent === `+jsString(name)+`).click()`, nil))
}
