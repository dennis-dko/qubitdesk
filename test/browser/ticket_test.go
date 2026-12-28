//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// A ticket is opened with the form the bar leads to, opens itself once it is
// there, and is worked where it is shown: corrected in that form, read as it was
// formatted, written in, locked - which makes the one who locked it its owner -
// and its history tells what happened.
func TestATicketIsOpenedAndWorkedOnTheScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.beginATicket()

	p.run("describe a ticket",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Printer jams on every page", chromedp.ByQuery),
		writeFormatted(`#form-ticket [name="body"]`, "<p>The printer on the <strong>second</strong> floor jams.</p>"),
		p.click("#ticket-submit"))

	p.run("the ticket opens", chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Printer jams on every page")
	p.waitForText("#ticket-articles", "The printer on the second floor jams.")

	if got := p.text("#ticket-articles .ticket-article-body strong"); got != "second" {
		t.Errorf("the ticket reads %q in bold; want what was formatted so as it was opened", got)
	}

	if p.visible("#form-ticket") {
		t.Error("the form the ticket was opened with still stands beside it")
	}

	p.correctTheTicket()

	if got := p.text("#ticket-form-title"); !strings.Contains(got, strings.Fields(p.text("#ticket-heading"))[0]) {
		t.Errorf("the form reads %q while it corrects the ticket; want it naming the ticket", got)
	}

	if p.visible(`#form-ticket [name="body"]`) {
		t.Error("the form offers the text a ticket is opened with while it corrects one")
	}

	p.run("leave it as it is", p.click("#ticket-cancel"), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))

	p.run("write in it",
		chromedp.SetValue(`#form-article [name="body"]`, "Replaced the roller.", chromedp.ByQuery),
		chromedp.SetValue(`#form-article [name="minutes"]`, "15", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "Replaced the roller.")
	p.waitForText("#ticket-facts", "15")

	p.run("lock it", p.click("#ticket-lock"))
	p.waitForText("#ticket-lock", "Unlock")

	if facts := p.text("#ticket-facts"); strings.Contains(facts, "nobody") && !strings.Contains(facts, "Admin") {
		t.Errorf("locking a ticket nobody owned left it without an owner: %q", facts)
	}

	p.showTabOf("#ticket-history")

	for _, want := range []string{"Ticket created", "Note written", "15 min", "Locked"} {
		p.waitForText("#table-ticket-history tbody", want)
	}

	p.run("back to the list", p.click("#ticket-close"))

	if p.visible("#ticket-detail") {
		t.Error("going back to the list left the ticket open")
	}

	p.waitForText("#table-tickets tbody", "Printer jams on every page")
}

// Deleting a ticket asks first and leads to the list the ticket is gone from,
// without a refusal: everything is read again after it, and a ticket still open
// then would be asked for and not found. A reader who has gone on to another
// ticket before the answer came stays there.
func TestADeletedTicketGivesWayToTheList(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen', 'Gamma lamp']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)

	p.openTicketTitled("Alpha printer")
	p.run("think better of deleting it", p.click("#ticket-delete"), p.click(".confirm-card button.secondary"))
	p.waitGone(".confirm-overlay")

	if view := p.shownView(); view != "ticket" {
		t.Errorf("answering no to the question left the screen %q", view)
	}

	p.run("delete it", p.click("#ticket-delete"), p.click(".confirm-card .confirm-proceed"))
	p.waitEvaluates("what is left, in the list", "location.hash + ' ' + "+listedTitles, "#tickets Gamma lamp|Beta screen")
	p.atRest()

	if p.count("#toast .toast-note.error") != 0 {
		t.Errorf("deleting a ticket was answered with %q", p.text("#toast"))
	}

	p.openTicketTitled("Beta screen")
	p.holdTheAnswerTo("DELETE /tickets/2")
	p.run("delete that one too", p.click("#ticket-delete"), p.click(".confirm-card .confirm-proceed"))
	p.awaitTheHeldAnswer()
	p.goToAddress("tickets/3")
	p.waitForText("#ticket-heading", "Gamma lamp")
	p.answerTheHeldRequest()
	p.atRest()

	if view, heading := p.shownView(), p.text("#ticket-heading"); view != "ticket" || !strings.Contains(heading, "Gamma lamp") {
		t.Errorf("a deletion answered once Gamma was open left the screen %q headed %q", view, heading)
	}
}

// A moment to wait for is typed as a day and a time in the reader's zone and sent
// as the moment it names, in winter and in summer alike - the zone moves its
// clocks, and the offset that is right in January is an hour wrong in July.
func TestAMomentToWaitForIsReadInTheReadersZone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var moments struct {
		Winter    string `json:"winter"`
		Summer    string `json:"summer"`
		BackDay   string `json:"backDay"`
		BackTime  string `json:"backTime"`
		NewYorker string `json:"newYorker"`
	}

	p.evalJSON(`JSON.stringify({
		winter: momentIn('2026-01-15', '09:00', 'Europe/Berlin'),
		summer: momentIn('2026-07-15', '09:00', 'Europe/Berlin'),
		backDay: dayAndTimeIn('2026-07-15T07:00:00.000Z', 'Europe/Berlin').day,
		backTime: dayAndTimeIn('2026-07-15T07:00:00.000Z', 'Europe/Berlin').time,
		newYorker: momentIn('2026-07-15', '09:00', 'America/New_York'),
	})`, &moments)

	for name, pair := range map[string][2]string{
		"nine in a Berlin winter":            {moments.Winter, "2026-01-15T08:00:00.000Z"},
		"nine in a Berlin summer":            {moments.Summer, "2026-07-15T07:00:00.000Z"},
		"nine in a New York summer":          {moments.NewYorker, "2026-07-15T13:00:00.000Z"},
		"seven UTC read in Berlin, the day":  {moments.BackDay, "2026-07-15"},
		"seven UTC read in Berlin, the time": {moments.BackTime, "09:00"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s came out as %q, want %q", name, pair[0], pair[1])
		}
	}
}

// A ticket the reader's roles do not let them change is shown and not offered
// for change: an agent opens a ticket of a queue the agents only read.
func TestATicketInAQueueOnlyReadIsShownAndNotOfferedForChange(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var opened bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const roles = await api('/roles');
		const agent = roles.items.find((role) => role.name === 'Ticket Agent Base Permission');
		const queue = await send('/queues', { name: 'Finance', access: [{ roleId: agent.id, level: 'read' }] });
		await send('/tickets', { title: 'An invoice', queueId: queue.id, body: 'Please pay.' });
		return true;
	})()`, &opened)

	p.becomeWorker()

	p.openTicketTitled("An invoice")

	if !strings.Contains(p.text("#ticket-articles"), "Please pay.") {
		t.Errorf("the agent cannot read what was written in a ticket of a queue they read: %q",
			p.text("#ticket-articles"))
	}

	if offered := p.actionsOffered("#ticket-actions"); !slices.Equal(offered, []string{"Watch", "Print"}) || p.visible("#form-article") {
		t.Errorf("a ticket of a queue the agents only read offers %q, and to write in it: %t; want nothing but to watch and to print it",
			offered, p.visible("#form-article"))
	}

	if offered := p.text("#ticket-articles .row"); offered != "Print" {
		t.Errorf("an article of a ticket only read offers %q; want nothing but to print it", offered)
	}

	// Its correction has an address all the same, which leads to the ticket.
	p.run("ask for its correction by the address", chromedp.Evaluate("location.hash += '/edit'", nil))
	p.waitEvaluates("where the address leads", `String(location.hash === '#tickets/' + openTicketShown.id)`, "true")

	if p.visible("#form-ticket") || !p.visible("#ticket-detail") {
		t.Error("the address of its correction opened the form on a ticket of a queue the agents only read")
	}
}

// A correction that has been saved leaves the form free to follow the ticket.
//
// The form is protected while somebody fills it in, so that nothing read again
// writes over their work - and the correction's save did not end that, so a saved
// form stayed protected. Locking the ticket next made the one who locked it its
// owner on the server and left the form saying nobody, and the next correction
// sent that nobody back: the owner the lock had just set was taken off again.
func TestASavedCorrectionLetsTheFormFollowTheTicket(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Ticket uint `json:"ticket"`
		Me     uint `json:"me"`
	}

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		const ticket = await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Scanner', queueId: queue.id, body: 'It scans blank pages.' }) });
		await refreshAll();
		return { ticket: ticket.id, me: me.user.id };
	})()`, &made)

	p.openTicketTitled("Scanner")
	p.correctTheTicket()

	p.run("correct its title",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Scanner scans blank pages", chromedp.ByQuery),
		p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Scanner scans blank pages")

	p.run("lock it", p.click("#ticket-lock"))
	p.waitForText("#ticket-lock", "Unlock")
	p.correctTheTicket()

	if owner := p.value(`#form-ticket [name="ownerId"]`); owner != fmt.Sprint(made.Me) {
		t.Errorf("after locking it made its locker, %d, the owner, the form says the ticket's owner is %q", made.Me, owner)
	}

	var priority string

	p.run("correct its priority", chromedp.Evaluate(`(() => {
		const select = document.querySelector('#form-ticket [name="priorityId"]');
		select.value = [...select.options].find((option) => option.value !== select.value).value;
		select.dispatchEvent(new Event('change', { bubbles: true }));
		return select.value;
	})()`, &priority), p.click("#ticket-submit"))

	var saved struct {
		PriorityID uint  `json:"priorityId"`
		OwnerID    *uint `json:"ownerId"`
	}

	for deadline := time.Now().Add(waitPatience); ; time.Sleep(300 * time.Millisecond) {
		p.awaitJSON(`api('/tickets/`+fmt.Sprint(made.Ticket)+`')`, &saved)

		if fmt.Sprint(saved.PriorityID) == priority || time.Now().After(deadline) {
			break
		}
	}

	if fmt.Sprint(saved.PriorityID) != priority {
		t.Fatalf("the corrected priority never reached the server: it reads %d, want %s", saved.PriorityID, priority)
	}

	if saved.OwnerID == nil || *saved.OwnerID != made.Me {
		t.Errorf("correcting the priority after locking left the owner %v, want %d", saved.OwnerID, made.Me)
	}
}

// A line the application wrote by itself names it as the one that did it, not
// an account: the scheduler closing a ticket whose wait is over writes its
// history as the system, which the API says as the actor "system" and the
// integration suite holds it to.
func TestTheHistoryNamesTheSystemForWhatItDidByItself(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var line string

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		const made = await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: queue.id, body: 'It jams.' }) });
		const [ticket, articles, history] = await Promise.all([
			api('/tickets/' + made.id), api('/tickets/' + made.id + '/articles'), api('/tickets/' + made.id + '/history'),
		]);
		drawTicketDetail(ticket, articles.items, [...history.items, {
			at: new Date().toISOString(), actor: 'system', actorId: null, actorName: '',
			event: 'state', oldValue: 'pending-auto-close', newValue: 'closed',
		}]);
		return document.querySelector('#table-ticket-history tbody tr').textContent;
	})()`, &line)

	if !strings.Contains(line, "the system") {
		t.Errorf("the scheduler's line reads %q; want it naming the system", line)
	}
}
