//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The form keeps what was begun in it with the ticket it was begun for, and a new
// ticket's apart from every correction, through going elsewhere and a reload. Its
// Cancel throws away what was begun for the one it holds and nothing else, and
// goes back to where the form was opened from.
func TestTheTicketFormKeepsWhatWasBegunForEachTicket(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)

	const title = `#form-ticket [name="title"]`

	holds := func(when, address, want string) {
		t.Helper()
		p.goToAddress(address)
		p.waitEvaluates("the form on "+address+" "+when, `location.hash + ' ' + document.querySelector('`+title+`').value`,
			"#"+address+" "+want)
	}
	begin := func(address, was, words string) {
		t.Helper()
		holds("before anything is begun", address, was)
		p.run("write in it", chromedp.SetValue(title, words, chromedp.ByQuery))
	}

	begin("tickets/new", "", "A third")
	begin("tickets/1/edit", "Alpha printer", "Alpha printer upstairs")
	holds("while Alpha's is begun", "tickets/2/edit", "Beta screen")
	holds("come back to", "tickets/1/edit", "Alpha printer upstairs")
	holds("come back to", "tickets/new", "A third")
	p.reload()
	holds("after a reload", "tickets/new", "A third")
	holds("after a reload", "tickets/1/edit", "Alpha printer upstairs")

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Alpha printer")
	p.correctTheTicket()
	p.run("give Alpha's up", p.click("#ticket-cancel"))
	p.waitEvaluates("where giving up leads", "document.querySelector('.view:not([hidden])').id + ' ' + location.hash", "view-ticket #tickets/1")
	holds("given up", "tickets/1/edit", "Alpha printer")
	holds("once Alpha's was given up", "tickets/new", "A third")

	p.run("look at the changes", p.openScreen("changes"))
	p.beginATicket()
	p.run("give the new one up", p.click("#ticket-cancel"))
	p.waitEvaluates("where giving up leads", "document.querySelector('.view:not([hidden])').id + ' ' + location.hash", "view-changes #changes")
	holds("given up", "tickets/new", "")
}

// A form that was sent is no place to come back to: the ticket stands in its
// place, and Back leads to where the form was opened from.
func TestBackFromASavedTicketDoesNotLeadIntoItsForm(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const stands = "document.querySelector('.view:not([hidden])').id + ' ' + location.hash"

	p.run("look at the changes", p.openScreen("changes"))
	p.beginATicket()
	p.run("open a ticket", chromedp.SetValue(`#form-ticket [name="title"]`, "Alpha printer", chromedp.ByQuery),
		writeFormatted(`#form-ticket [name="body"]`, "It jams."), p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Alpha printer")
	p.waitEvaluates("where opening a ticket leads", stands, "view-ticket #tickets/1")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", stands, "view-changes #changes")

	p.openTicketTitled("Alpha printer")
	p.correctTheTicket()
	p.run("correct it", chromedp.SetValue(`#form-ticket [name="title"]`, "Alpha printer upstairs", chromedp.ByQuery), p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Alpha printer upstairs")
	p.waitEvaluates("where a correction leads", stands, "view-ticket #tickets/1")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from the corrected ticket", stands, "view-tickets #tickets")
}

// A save answered once the reader went on to another ticket's correction leaves
// that one alone: it neither takes the screen, nor empties the form, nor lets the
// next thing read again write over what was typed.
func TestASaveAnsweredWhileAnotherTicketIsCorrectedLeavesItAlone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha printer', 'Beta screen']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)

	const title = `#form-ticket [name="title"]`

	for _, c := range []struct {
		save, from, held string
		fill             []chromedp.Action
	}{
		{"a correction", "tickets/1/edit", "PUT /tickets/1", []chromedp.Action{
			chromedp.SetValue(title, "Alpha printer upstairs", chromedp.ByQuery)}},
		{"a new ticket", "tickets/new", "POST /tickets", []chromedp.Action{
			chromedp.SetValue(title, "Gamma lamp", chromedp.ByQuery), writeFormatted(`#form-ticket [name="body"]`, "It is dark.")}},
	} {
		p.goToAddress(c.from)
		p.waitEvaluates("the form", `location.hash + ' ' + (document.querySelector('#view-ticket-form').hidden ? 'away' : 'shown')`, "#"+c.from+" shown")
		p.atRest()
		p.run("fill it in", c.fill...)
		p.holdTheAnswerTo(c.held)
		p.run("send "+c.save, p.click("#ticket-submit"))
		p.awaitTheHeldAnswer()

		p.goToAddress("tickets/2/edit")
		p.waitEvaluates("the ticket in the form", `document.querySelector('#form-ticket').elements.id.value`, "2")
		p.run("begin Beta's correction", chromedp.SetValue(title, "Beta screen flickers", chromedp.ByQuery))
		p.answerTheHeldRequest()
		p.atRest()

		var saved bool

		p.awaitJSON(`refreshAll().then(() => true)`, &saved)

		var form struct{ View, ID, Title, Submit string }

		p.evalJSON(`JSON.stringify({ view: document.querySelector('.view:not([hidden])').id, submit: document.querySelector('#ticket-submit').textContent,
			id: document.querySelector('#form-ticket').elements.id.value, title: document.querySelector('#form-ticket').elements.title.value })`, &form)

		if form.View != "view-ticket-form" || form.ID != "2" || form.Title != "Beta screen flickers" || form.Submit != "Save" {
			t.Errorf("%s was answered while Beta was being corrected, and left %+v; want Beta's correction as it was typed", c.save, form)
		}

		p.run("give Beta's up", p.click("#ticket-cancel"))
	}

	if got := strings.Join(strings.Fields(p.text("#toast")), " "); !strings.Contains(got, "Ticket opened") {
		t.Errorf("nothing said that the new ticket was opened: %q", got)
	}
}

// The way to a new ticket is offered to whoever may open one, and to nobody else -
// not by its address either. On a telephone it is a plus a finger can press, which
// goes on saying what it does.
func TestTheWayToANewTicketIsOfferedToWhoeverMayOpenOne(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, workerEmail, workerPassword, "Ticket Reader", "Agent User")

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	var plus struct {
		Width, Height float64
		Name, Words   string
	}

	p.evalJSON(`(() => {
		const link = document.querySelector('#ticket-create');
		const box = link.getBoundingClientRect();
		const word = link.querySelector('span').getBoundingClientRect();
		return JSON.stringify({ width: box.width, height: box.height, name: link.getAttribute('aria-label'), words: word.width + 'x' + word.height });
	})()`, &plus)

	if plus.Width != 44 || plus.Height != 44 || plus.Name != "Open a ticket" || plus.Words != "1x1" {
		t.Errorf("on a telephone the way to a new ticket is %+v; want 44 by 44, called Open a ticket, and without a word on it", plus)
	}

	p.beginATicket()
	p.run("sign out, on a wide screen", chromedp.EmulateViewport(1280, 900), pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.run("the tickets", p.openScreen("tickets"))

	if p.visible("#ticket-create") {
		t.Error("the way to a new ticket is offered to somebody who may open none")
	}

	p.goToAddress("tickets/new")
	p.waitEvaluates("where the address leads", "document.querySelector('.view:not([hidden])').id + ' ' + location.hash", "view-tickets #tickets")

	for _, view := range []string{"ticket", "ticket-form"} {
		if p.visible("#view-" + view) {
			t.Errorf("the screen %s is shown to somebody who may open no ticket", view)
		}
	}
}

// beginATicket brings up the form a ticket is opened with, by the way to one on
// the bar.
func (p *page) beginATicket() {
	p.t.Helper()

	p.run("begin a ticket", p.click("#ticket-create"), chromedp.WaitVisible("#form-ticket", chromedp.ByID))
	p.waitForValue(`#form-ticket [name="queueId"]`)
}

// correctTheTicket brings up the form holding the ticket that is open.
func (p *page) correctTheTicket() {
	p.t.Helper()

	p.run("correct the ticket", p.click("#ticket-edit"), chromedp.WaitVisible("#form-ticket", chromedp.ByID))
	p.waitForValue(`#form-ticket [name="id"]`)
}
