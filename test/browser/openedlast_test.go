//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The ticket opened last is the one shown. An open reads the ticket, and then
// its links, and an earlier open answered later drew itself over the later one:
// the ticket pressed first came back, or - its links arriving last - stood under
// the heading of the other with its own links, so that a link made went to a
// ticket nobody was looking at. An open answered once the reader had gone on to
// another screen opened the ticket over it, after a sign-out for whoever signed
// in next, and one that failed put away the ticket opened after it.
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

	type card struct{ Heading, Links string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			heading: document.querySelector('#ticket-heading').textContent,
			links: document.querySelector('#ticket-links').dataset.record ?? '',
		})`, &got)

		return got
	}
	holds := func(title string, id uint) bool {
		got := shown()

		return strings.Contains(got.Heading, title) && got.Links == fmt.Sprint(id) && p.shownView() == "ticket"
	}
	// There whole, its links with it, so that what is let go after it does come last.
	openWhole := func(title string, id uint) {
		t.Helper()

		p.openTicketTitled(title)
		p.waitEvaluates("the links of "+title+" drawn", `document.querySelector('#ticket-links').dataset.record ?? ''`,
			fmt.Sprint(id))
	}
	pressed := func(title string) {
		t.Helper()

		p.run("back to the tickets", p.openScreen("tickets"))
		p.pressRowOf("#table-tickets", title)
		p.awaitTheHeldRequest()
	}

	p.run("open the tickets", p.openScreen("tickets"))

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	pressed("Alpha printer")
	openWhole("Beta screen", made.Beta)
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	pressed("Alpha printer")
	p.run("on to the changes", p.openScreen("changes"))
	p.answerTheHeldRequest()

	if view := p.shownView(); view != "changes" {
		t.Errorf("Alpha was pressed and the reader went on to the changes before it came, and the screen shown is %q", view)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	pressed("Alpha printer")
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if view := p.shownView(); view != "tickets" {
		t.Errorf("Alpha was put away before its links came, and they brought up the screen %q", view)
	}

	p.lose(fmt.Sprintf("/tickets/%d", made.Gone))
	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d", made.Gone))
	pressed("Gamma lamp")
	openWhole("Beta screen", made.Beta)
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Gamma, gone, was pressed and then Beta, and once Gamma's refusal came last the card holds %+v", shown())
	}

	if p.visible(".toast-note.error") {
		t.Errorf("the reader has gone on to Beta, and Gamma's refusal is still said: %q", p.text(".toast-note.error"))
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Beta))
	pressed("Beta screen")
	openWhole("Alpha printer", made.Alpha)
	p.answerTheHeldRequest()

	if !holds("Alpha printer", made.Alpha) {
		t.Errorf("Beta was pressed and then Alpha, and once Beta's links came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	pressed("Alpha printer")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#ticket-detail") {
		t.Errorf("Alpha was pressed and the account signed out before its links came, and it was opened for "+
			"whoever signs in next: %+v", got)
	}
}

// A save answered once another ticket is open leaves that one shown. Locking,
// watching, writing in or correcting a ticket reads it again when the save is
// answered, and read it whatever had happened meanwhile: the ticket the save was
// about came back over the one the reader had gone on to - also while that one
// was still on its way, when the ticket the save was about was the one shown -
// and opened again once it had been put away. A correction ends on its ticket,
// and for a reader who has gone on it ends where they are.
func TestASaveAnsweredOnceAnotherTicketIsOpenLeavesThatOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var alpha int

	// Beta first, so that Alpha's path is no part of any of Beta's: the
	// request held is found by its path. Linked, so that Beta can be opened from
	// Alpha's own screen.
	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const beta = await send('/tickets', { title: 'Beta screen', queueId: desk.id, body: 'It flickers.' });
		const alpha = await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.' });
		await send('/links', { type: 'Normal',
			sourceObject: 'ticket', sourceId: alpha.id, targetObject: 'ticket', targetId: beta.id });
		await refreshAll();
		return alpha.id;
	})()`, &alpha)

	ticket := fmt.Sprintf("/tickets/%d", alpha)

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))

	held := func(save, path string, press ...chromedp.Action) {
		t.Helper()

		p.openTicketTitled("Alpha printer")
		p.holdTheAnswerTo(path)
		p.run(save, press...)
		p.awaitTheHeldRequest()
	}
	answered := func(save string) {
		t.Helper()

		p.openTicketTitled("Beta screen")
		p.answerTheHeldRequest()
		p.atRest()

		if got := p.text("#ticket-heading"); !strings.Contains(got, "Beta screen") || p.shownView() != "ticket" {
			t.Errorf("%s, answered once Beta was open, shows %q on the screen %q", save, got, p.shownView())
		}
	}

	for _, s := range []struct {
		save, path string
		press      []chromedp.Action
	}{
		{"lock Alpha", ticket, []chromedp.Action{p.click("#ticket-lock")}},
		{"watch Alpha", ticket + "/watch", []chromedp.Action{p.click("#ticket-watch")}},
		{"write in Alpha", ticket + "/articles", []chromedp.Action{
			chromedp.SetValue(`#form-article [name="body"]`, "Checked the cable.", chromedp.ByQuery),
			p.click(`#form-article button[type="submit"]`),
		}},
	} {
		held(s.save, s.path, s.press...)
		answered(s.save)
	}

	p.openTicketTitled("Alpha printer")
	p.correctTheTicket()
	p.holdTheAnswerTo(ticket)
	p.run("correct Alpha", chromedp.SetValue(`#form-ticket [name="title"]`, "Alpha printer upstairs", chromedp.ByQuery),
		p.click("#ticket-submit"))
	p.awaitTheHeldRequest()
	answered("correct Alpha")

	held("unlock Alpha", ticket, p.click("#ticket-tab-links"),
		chromedp.WaitVisible("#table-ticket-link a.link", chromedp.ByQuery), p.click("#ticket-lock"))
	p.awaitTheHeldAnswer()
	p.run("ask for Beta as the answer lands", chromedp.Evaluate(`(() => {
		document.querySelector('#table-ticket-link a.link').click();
		answerHeld();
		return true;
	})()`, nil))
	p.waitForText("#ticket-heading", "Beta screen")
	p.atRest()

	if got := p.text("#ticket-heading"); !strings.Contains(got, "Beta screen") {
		t.Errorf("unlock Alpha, answered once Beta was asked for, shows %q", got)
	}

	held("lock Alpha", ticket, p.click("#ticket-lock"))
	p.run("put Alpha away", p.click("#ticket-close"))
	p.answerTheHeldRequest()
	p.atRest()

	if view := p.shownView(); view != "tickets" {
		t.Errorf("a save answered once its ticket was put away left the screen %q, want the list", view)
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

// The knowledge base's article opened last is the one shown, as a ticket is:
// an earlier open answered later drew itself over the later one, and one
// answered once the article was put away opened it again.
func TestTheArticleOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Alpha uint `json:"alpha"`
		Beta  uint `json:"beta"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const printers = await send('/faq/categories', { name: 'Printers' });
		const article = async (title) => (await send('/faq/articles',
			{ categoryId: printers.id, title, body: 'How to deal with it.' })).id;
		const made = { alpha: await article('Alpha toner'), beta: await article('Beta paper') };
		await refreshAll();
		return made;
	})()`, &made)

	// Article is the one the edit beside the article opens.
	type card struct{ Title, Article string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			title: document.querySelector('#faq-article-title').textContent,
			article: String(faqArticleShown?.id ?? ''),
		})`, &got)

		return got
	}

	p.run("open the knowledge base", p.openScreen("faq"))

	p.holdTheAnswerTo(fmt.Sprintf("/faq/articles/%d", made.Alpha))
	p.pressRowOf("#table-faq", "Alpha toner")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-faq", "Beta paper")
	p.waitForText("#faq-article-title", "Beta paper")
	p.answerTheHeldRequest()

	if got := shown(); got != (card{Title: "Beta paper", Article: fmt.Sprint(made.Beta)}) {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the article shown is %+v", got)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/faq/articles/%d", made.Alpha))
	p.pressRowOf("#table-faq", "Alpha toner")
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#faq-article-close"))
	p.answerTheHeldRequest()

	if p.visible("#faq-article") {
		t.Errorf("Alpha was pressed and put away before it came, and it opened all the same: %+v", shown())
	}
}

// What the knowledge base publishes is read on the sign-in screen and in the
// portal by one function, and the article opened last there is the one shown.
func TestThePublishedArticleOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made struct {
		Alpha uint `json:"alpha"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const printers = await send('/faq/categories', { name: 'Printers' });
		const article = async (title) => (await send('/faq/articles',
			{ categoryId: printers.id, title, body: 'How to deal with ' + title + '.', visibility: 'public' })).id;
		const made = { alpha: await article('Alpha toner') };
		await article('Beta paper');
		return made;
	})()`, &made)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.run("look something up", chromedp.WaitVisible("#login-faq-open", chromedp.ByID), p.click("#login-faq-open"),
		chromedp.WaitVisible("#public-faq", chromedp.ByID))

	p.holdTheAnswerTo(fmt.Sprintf("/portal/faq/articles/%d", made.Alpha))
	p.pressLineOf("#public-faq-list", "Alpha toner")
	p.awaitTheHeldRequest()
	p.pressLineOf("#public-faq-list", "Beta paper")
	p.waitForText("#public-faq-article-title", "Beta paper")
	p.answerTheHeldRequest()

	if shown := p.text("#public-faq-article-body"); shown != "How to deal with Beta paper." {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the article reads %q", shown)
	}

	p.holdTheAnswerTo(fmt.Sprintf("/portal/faq/articles/%d", made.Alpha))
	p.pressLineOf("#public-faq-list", "Alpha toner")
	p.awaitTheHeldRequest()
	p.run("put it away", p.click("#public-faq-article-close"))
	p.answerTheHeldRequest()

	if p.visible("#public-faq-article") {
		t.Errorf("Alpha was pressed and put away before it came, and it opened all the same: %q",
			p.text("#public-faq-article-title"))
	}
}

// The portal's ticket opened last is the one shown, and nothing of one is left
// for whoever signs in next. An open answered after a sign-out drew the
// customer's ticket, and what was written in it, into the portal of the next
// account, open.
func TestThePortalTicketOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomer()

	var made struct {
		Alpha uint `json:"alpha"`
		Beta  uint `json:"beta"`
	}

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const ticket = async (title) => (await send('/portal/tickets', { title, body: 'It broke.' })).id;
		const made = { alpha: await ticket('Alpha printer'), beta: await ticket('Beta screen') };
		await refreshAll();
		return made;
	})()`, &made)

	// Ticket is the one an answer written below it goes to.
	type card struct{ Title, Ticket string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			title: document.querySelector('#portal-ticket-title').textContent,
			ticket: String(portalTicketShown?.id ?? ''),
		})`, &got)

		return got
	}

	p.run("open his tickets", p.click(`.tab[data-view="portal"]`), chromedp.WaitVisible("#table-portal", chromedp.ByID))

	p.holdTheAnswerTo(fmt.Sprintf("/portal/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-portal", "Alpha printer")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-portal", "Beta screen")
	p.waitForText("#portal-ticket-title", "Beta screen")
	p.answerTheHeldRequest()

	if got := shown(); got != (card{Title: "Beta screen", Ticket: fmt.Sprint(made.Beta)}) {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the ticket shown is %+v", got)
	}

	p.run("back to the list", p.click("#portal-ticket-close"))
	p.holdTheAnswerTo(fmt.Sprintf("/portal/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-portal", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("on to the start", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.answerTheHeldRequest()

	if view := p.shownView(); view != "welcome" {
		t.Errorf("Alpha was pressed and the customer went on to the start before it came, and the screen shown is %q", view)
	}

	p.run("back to his tickets", p.click(`.tab[data-view="portal"]`), chromedp.WaitVisible("#table-portal", chromedp.ByID))
	p.holdTheAnswerTo(fmt.Sprintf("/portal/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-portal", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#portal-ticket") {
		t.Errorf("Alpha was pressed and the customer signed out before it came, and it was opened for whoever "+
			"signs in next: %+v", got)
	}
}

// openTicketTitled opens the ticket of the list with the title given, from the
// list or from wherever else the page is.
func (p *page) openTicketTitled(title string) {
	p.t.Helper()

	if !p.visible("#table-tickets") {
		p.run("go to the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	}

	p.pressRowOf("#table-tickets", title)
	p.waitForText("#ticket-heading", title)
	p.run("the ticket is on screen", chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
}

// pressRowOf presses the link in the row of a table that holds the words given,
// and leaves what it opens to come in its own time.
func (p *page) pressRowOf(table, words string) {
	p.pressAmong(table+" tbody", table+" tbody tr", words)
}

// pressLineOf presses the link in the line of a list that holds the words given.
func (p *page) pressLineOf(list, words string) {
	p.pressAmong(list, list+" li", words)
}

// pressAmong waits for the words to be shown within a place and presses the
// link in the first of its entries that holds them.
func (p *page) pressAmong(within, entries, words string) {
	p.waitForText(within, words)
	p.run("press "+words, chromedp.Evaluate(`[...document.querySelectorAll('`+entries+`')]
		.find((entry) => entry.textContent.includes(`+jsString(words)+`)).querySelector(':is(a, button).link').click()`, nil))
}

// lose deletes a record through the API and waits until it is gone, so that a
// request made after it is answered as for a record that is not there.
func (p *page) lose(path string) {
	var gone bool

	p.awaitJSON(`api(`+jsString(path)+`, { method: 'DELETE' }).then(() => true)`, &gone)
}
