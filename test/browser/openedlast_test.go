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
// the heading of the other with its own links and correction form, so that a
// link made or a correction saved went to a ticket nobody was looking at. An
// open answered once the ticket was put away opened it again, after a sign-out
// for whoever signed in next, and one that failed put away the ticket opened
// after it.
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

	type card struct{ Heading, Links, Form string }

	shown := func() card {
		var got card

		p.evalJSON(`JSON.stringify({
			heading: document.querySelector('#ticket-heading').textContent,
			links: document.querySelector('#ticket-links').dataset.record ?? '',
			form: document.querySelector('#form-ticket').elements.id.value,
		})`, &got)

		return got
	}
	holds := func(title string, id uint) bool {
		got := shown()

		return strings.Contains(got.Heading, title) && got.Links == fmt.Sprint(id) && got.Form == fmt.Sprint(id)
	}

	p.run("open the tickets", p.openScreen("tickets"))

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Beta screen")
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Alpha was pressed and then Beta, and once Alpha's answer came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d/articles", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if p.visible("#ticket-detail") {
		t.Errorf("Alpha was pressed and the ticket put away before it came, and it opened all the same: %+v", shown())
	}

	p.openTicketTitled("Beta screen")
	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("back to the list", p.click("#ticket-close"))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#ticket-detail") {
		t.Errorf("Alpha was put away before its links came, and they were drawn all the same: %+v", got)
	}

	p.lose(fmt.Sprintf("/tickets/%d", made.Gone))
	p.holdTheAnswerTo(fmt.Sprintf("/tickets/%d", made.Gone))
	p.pressRowOf("#table-tickets", "Gamma lamp")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Beta screen")
	p.answerTheHeldRequest()

	if !holds("Beta screen", made.Beta) {
		t.Errorf("Gamma, gone, was pressed and then Beta, and once Gamma's refusal came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Beta))
	p.pressRowOf("#table-tickets", "Beta screen")
	p.awaitTheHeldRequest()
	p.openTicketTitled("Alpha printer")
	p.waitEvaluates("Alpha's links drawn", `document.querySelector('#ticket-links').dataset.record ?? ''`,
		fmt.Sprint(made.Alpha))
	p.answerTheHeldRequest()

	if !holds("Alpha printer", made.Alpha) {
		t.Errorf("Beta was pressed and then Alpha, and once Beta's links came last the card holds %+v", shown())
	}

	p.holdTheAnswerTo(fmt.Sprintf("/links?object=ticket&record=%d", made.Alpha))
	p.pressRowOf("#table-tickets", "Alpha printer")
	p.awaitTheHeldRequest()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	if got := shown(); got != (card{}) || p.visible("#ticket-detail") {
		t.Errorf("Alpha was pressed and the account signed out before its links came, and it was opened for "+
			"whoever signs in next: %+v", got)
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

// openTicketTitled opens the ticket of the list with the title given.
func (p *page) openTicketTitled(title string) {
	p.pressRowOf("#table-tickets", title)
	p.waitForText("#ticket-heading", title)
}

// pressRowOf presses the link in the row of a table that holds the words given,
// and leaves what it opens to come in its own time.
func (p *page) pressRowOf(table, words string) {
	p.waitForText(table+" tbody", words)
	p.run("press "+words, chromedp.Evaluate(`[...document.querySelectorAll('`+table+` tbody tr')]
		.find((row) => row.textContent.includes(`+jsString(words)+`)).querySelector('button.link').click()`, nil))
}

// lose deletes a record through the API and waits until it is gone, so that a
// request made after it is answered as for a record that is not there.
func (p *page) lose(path string) {
	var gone bool

	p.awaitJSON(`api(`+jsString(path)+`, { method: 'DELETE' }).then(() => true)`, &gone)
}
