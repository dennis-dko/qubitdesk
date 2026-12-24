//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

const (
	// portalAnswer is what a customer has begun to answer with, and portalStands
	// where they are: the screen, its address, what has the focus there and what
	// the browser's tab is called after.
	portalAnswer = `document.querySelector('#form-portal-answer [name="body"]').value`
	portalStands = `[document.querySelector('.view:not([hidden])')?.id, location.hash,
		document.activeElement.id || document.activeElement.hash, document.title.split(' – Ticket#')[0]].join(' ')`

	// conversationShown is what a conversation shows: the articles its bar leaves,
	// in their order, how many of them its heading says there are, and what it says
	// where there are none.
	conversationShown = `[...document.querySelectorAll('#portal-thread > li')].filter((card) => !card.hidden)
		.map((card) => card.dataset.article).join(' ') + ' ' + document.querySelector('#portal-conversation .conversation-count').textContent
		+ [...document.querySelectorAll('#portal-conversation .conversation-nothing:not([hidden])')].map((said) => ' ' + said.textContent).join('')`

	// conversationBar finds a control of the bar over a conversation by its name.
	conversationBar = `#form-portal-conversation [name="%s"]`
)

// A customer's ticket has a screen and an address of its own, as an agent's has:
// the browser's tab is called after it, a reload comes back to it, and Back and the
// screen's own way back lead to the list, on the link that was pressed. Asked for
// over the sign-in form, it opens once the customer has signed in. What names no
// ticket leads to the list, and so does a ticket this customer does not follow, of
// which nothing more is said than of one that never was.
func TestACustomersTicketHasAScreenAndAnAddressOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()
	p.waitForText("#table-portal tbody", "Alpha printer")

	address := p.portalAddressOf("Alpha printer")
	ticket := "view-portal-ticket #" + address + " portal-ticket-title Alpha printer"
	list := "view-portal #portal #" + address + " QubitDesk"

	p.pressRowOf("#table-portal", "Alpha printer")
	p.waitEvaluates("the ticket pressed", portalStands, ticket)
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", portalStands, list)
	p.run("forward", chromedp.Evaluate("history.forward()", nil))
	p.waitEvaluates("where Forward leads", portalStands, ticket)
	p.reload()
	p.waitEvaluates("where a reload comes back to", portalStands, ticket)
	p.run("back to his tickets", p.click("#portal-ticket-close"))
	p.waitEvaluates("where its own way back leads", portalStands, list)

	p.run("sign out on the list", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.goToAddress(address)
	p.signIn("carl@example.com", "a-customers-own-password")
	p.waitGone("#login-screen")
	p.waitEvaluates("where the address typed over the sign-in form leads", portalStands, ticket)
	p.settled()

	const place = "document.querySelector('.view:not([hidden])').id + ' ' + location.hash"

	for _, nowhere := range []string{"portal/nonsense", address + "/edit", "portal/404"} {
		p.goToAddress(nowhere)
		p.waitEvaluates("where #"+nowhere+" leads", place, "view-portal #portal")
	}

	p.waitForText("#toast", "not found")

	p.enterThePortalAs("dora@example.com")
	p.goToAddress(address)
	p.waitForText("#toast", "not found")
	p.waitEvaluates("where a colleague's ticket leads whoever does not follow it", place, "view-portal #portal")
}

// A ticket's screen says where the ticket stands, how urgent it is, whose it is and
// when it was opened, and of everything written in it whose words they are: the
// customer's own, a colleague's by name and the service desk's, whose agents are
// never named. What nobody gave a subject is headed by the way it came.
func TestACustomersTicketSaysWhereItStandsAndWhoseWordsAreWhose(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	beta := p.portalAddressOf("Beta screen", onlyMine)

	p.enterThePortalAs("dora@example.com")
	p.makeThroughTheAPI(`await send('/` + strings.Replace(beta, "portal/", "portal/tickets/", 1) + `/articles', { body: 'It flickers again.' });`)
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("carl@example.com", "a-customers-own-password")
	p.waitGone("#login-screen")
	p.settled()

	adminCall(t, adminSession(t, p), p.app.BaseURL(), http.MethodPost, strings.Replace(beta, "portal/", "/tickets/", 1)+"/articles",
		map[string]any{"body": "We bring another one.", "customerVisible": true, "channel": "phone"})

	p.goToAddress(beta)
	p.waitForText("#portal-ticket-title", "Beta screen")
	p.run("say that he sees it too", writeFormatted(`#form-portal-answer [name="body"]`, "<p>Mine as well.</p>"), p.click("#portal-answer-submit"))
	p.waitForText("#portal-thread", "Mine as well.")

	var said struct {
		Facts, Words            []string
		Number, Created, Reveal string
	}

	p.evalJSON(`JSON.stringify({
		Facts: [...document.querySelectorAll('#portal-ticket-facts > div')].map((fact) =>
			fact.querySelector('dt').textContent + ': ' + fact.querySelector('dd').textContent.trim()),
		Words: [...document.querySelectorAll('#portal-thread > li')].map((card) => ['tinted' in card.dataset ? 'desk' : 'customer',
			card.querySelector('.article-by').textContent, card.querySelector('strong').textContent,
			card.querySelector('.article-came > span').title, card.querySelector('.ticket-article-body').textContent].join(' / ')),
		Number: document.querySelector('#portal-ticket-number').textContent,
		Created: document.querySelector('#portal-ticket-created').textContent,
		Reveal: document.querySelector('#view-portal-ticket').textContent,
	})`, &said)

	if got, want := strings.Join(said.Facts, ", "), "Priority: 3 normal, State: new, Contact: Dora Drake"; got != want {
		t.Errorf("the ticket is said to stand at %q, want %q", got, want)
	}

	if !strings.HasPrefix(said.Number, "Ticket#2") || !strings.HasPrefix(said.Created, "Created ") || !strings.Contains(said.Created, ":") {
		t.Errorf("its number reads %q and when it was opened %q", said.Number, said.Created)
	}

	want := []string{
		"customer / Dora Drake / Beta screen / customer portal / It flickers again.",
		"desk / Service desk / phone call / phone call / We bring another one.",
		"customer / You / Beta screen / customer portal / Mine as well.",
	}
	if strings.Join(said.Words, "\n") != strings.Join(want, "\n") {
		t.Errorf("what was written reads\n%s\nwant\n%s", strings.Join(said.Words, "\n"), strings.Join(want, "\n"))
	}

	if strings.Contains(said.Reveal, "Administrator") {
		t.Errorf("the customer is told which agent wrote: %q", said.Reveal)
	}
}

// Where a ticket takes no answer, neither a button nor a form offers one and a
// sentence says why: finished, in a team that takes none then, or merged into
// another ticket, which is a press away. A ticket still open in the same team is
// answered as any other.
func TestATicketThatTakesNoAnswerOffersNone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	alpha, gamma := p.portalAddressOf("Alpha printer"), p.portalAddressOf("Gamma laptop")
	old := p.portalAddressOf("Old printer", onlyOpen)

	into, err := strconv.Atoi(strings.TrimPrefix(gamma, "portal/"))
	if err != nil {
		t.Fatalf("a ticket's address is %q: %v", gamma, err)
	}

	p.finishedTicketsAnswered("reject")
	adminCall(t, adminSession(t, p), p.app.BaseURL(), http.MethodPost, strings.Replace(alpha, "portal/", "/tickets/", 1)+"/merge",
		map[string]any{"intoId": into})

	// offered is the open ticket's title, whether its button and its form to answer
	// with are to be seen, and the sentence that is in their place.
	const offered = `[document.querySelector('#portal-ticket-title').textContent,
		...['#portal-ticket-answer', '#form-portal-answer'].map((id) => document.querySelector(id).checkVisibility()),
		document.querySelector('#portal-no-answer').innerText].join(' ')`

	p.goToAddress(old)
	p.waitEvaluates("a finished ticket", offered,
		"Old printer false false This ticket takes no more answers. If something is still open, open a new one.")
	p.goToAddress(alpha)
	p.waitEvaluates("a merged ticket", offered,
		"Alpha printer false false This ticket was merged into another one, where the conversation goes on.")

	if thread := p.text("#portal-conversation"); !strings.Contains(thread, "This ticket has no articles.") {
		t.Errorf("a merged ticket's conversation says %q", thread)
	}

	p.run("on to the ticket it went into", p.click("#portal-ticket-facts a.link"))
	p.waitEvaluates("the ticket it went into", offered, "Gamma laptop true true ")
	p.waitForText("#portal-thread", "Please try another cable.")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitForText("#portal-ticket-title", "Alpha printer")
}

// The bar over a conversation narrows it as it is filled in: by words, wherever they
// stand in an article, in whose it is or in the name of a file, by the days it was
// written on, and to the customer's own - and says how much is left of it. The order
// is turned beside them, and stays turned for the next ticket and after a reload,
// where the words do not.
func TestAConversationIsNarrowedAndTurned(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	alpha, gamma := p.portalAddressOf("Alpha printer"), p.portalAddressOf("Gamma laptop")

	p.goToAddress(alpha)
	p.waitForText("#portal-ticket-title", "Alpha printer")
	p.run("three days of it", chromedp.Evaluate(`drawPortalTicket(portalTicketShown, [
		{ id: 1, sender: 'customer', own: true, channel: 'web', subject: 'Blue screen', body: 'It shows nothing.',
			createdAt: '2026-08-03T10:00:00Z', attachments: [{ id: 1, filename: 'photo 10.jpg', size: 9 }, { id: 2, filename: 'photo 9.jpg', size: 9 }] },
		{ id: 2, sender: 'agent', channel: 'phone', subject: 'Called back', body: 'Another cable is on its way.', createdAt: '2026-08-04T10:00:00Z' },
		{ id: 3, sender: 'customer', authorName: 'Dora Drake', channel: 'web', subject: 'Blue screen', body: 'The cable did not help.',
			createdAt: '2026-08-05T10:00:00Z' },
	])`, nil))
	p.waitEvaluates("the conversation as it opens", conversationShown, "1 2 3 (3)")

	if files := p.text(`#portal-thread [data-article="1"] .file-marks`); strings.Index(files, "photo 9.jpg") > strings.Index(files, "photo 10.jpg") {
		t.Errorf("the files that came with an article stand as %q, want them by their names", files)
	}

	words, own := fmt.Sprintf(conversationBar, "text"), fmt.Sprintf(conversationBar, "own")

	for asked, left := range map[string]string{
		"cable":            "2 3 (2 of 3)",
		"HELP cable":       "3 (1 of 3)",
		"dora":             "3 (1 of 3)",
		"jpg":              "1 (1 of 3)",
		"did*help":         "3 (1 of 3)",
		"help*did":         " (0 of 3) Nothing was found.",
		"service desk way": "2 (1 of 3)",
	} {
		p.searchFor(words, asked)
		p.waitEvaluates("what is left of it for "+asked, conversationShown, left)
	}

	p.run("press Enter, which sends nothing", chromedp.SendKeys(words, "\r", chromedp.ByQuery))
	p.searchFor(words, "")
	p.waitEvaluates("the whole of it", conversationShown, "1 2 3 (3)")

	day := func(name, typed string) chromedp.Action {
		return chromedp.SendKeys(fmt.Sprintf(`#form-portal-conversation label:has([name=%q]) .date-shown`, name), typed, chromedp.ByQuery)
	}

	p.run("from the second day", day("from", "08/04/2026"))
	p.waitEvaluates("what was written from that day on", conversationShown, "2 3 (2 of 3)")
	p.run("to the second day", day("to", "08/04/2026"))
	p.waitEvaluates("what was written that day", conversationShown, "2 (1 of 3)")
	p.run("empty the bar", chromedp.Evaluate(`forgetConversation(document.querySelector('#portal-conversation'))`, nil))
	p.goToAddress(gamma)
	p.waitForText("#portal-ticket-title", "Gamma laptop")
	p.goToAddress(alpha)
	p.waitForText("#portal-thread", "Please try another cable.")
	p.run("write twice", chromedp.Evaluate(`(async () => {
		for (const body of ['The first.', 'The second.']) await api('/portal/tickets/' + portalTicketShown.id + '/articles',
			{ method: 'POST', body: JSON.stringify({ body }) });
		await openPortalTicket(portalTicketShown.id, { keepPlace: true });
	})()`, nil, awaitPromise))

	const written = `[...document.querySelectorAll('#portal-thread > li')].filter((card) => !card.hidden)
		.map((card) => card.querySelector('.ticket-article-body').textContent).join('|')
		+ ' ' + document.querySelector('#portal-conversation [data-order]').dataset.order`

	p.run("only his own", p.click(own))
	p.waitEvaluates("his own", written, "The first.|The second. oldest")
	p.run("turned round", p.click("#portal-conversation [data-order]"))
	p.waitEvaluates("his own, the newest first", written, "The second.|The first. newest")
	p.reload()
	p.waitEvaluates("everything after a reload", written, "The second.|The first.|Please try another cable. newest")
	p.run("only his own again", p.click(own))
	p.waitEvaluates("his own again", written, "The second.|The first. newest")
	p.goToAddress(gamma)
	p.waitEvaluates("the next ticket", `[document.querySelector('#portal-ticket-title').textContent,
		document.querySelector('`+own+`').checked, `+written+`, `+conversationShown+`].join(' ')`,
		"Gamma laptop false  newest  (0) This ticket has no articles.")
}

// What a customer has begun to answer stays with its ticket: it is there again when
// they come back to it and nowhere else, a reload included, and is gone once it was
// sent - then too when they had gone on to another ticket before the answer came,
// which keeps the screen and what was begun for it.
func TestAnAnswerBegunToATicketStaysWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	alpha, gamma := p.portalAddressOf("Alpha printer"), p.portalAddressOf("Gamma laptop")
	holds := func(address, want string) {
		t.Helper()
		p.goToAddress(address)
		p.waitEvaluates("the answer begun to "+address, "location.hash + ' ' + "+portalAnswer, "#"+address+" "+want)
	}
	begin := func(words string) {
		t.Helper()
		p.run("begin an answer", chromedp.SendKeys("#form-portal-answer .text-surface", words, chromedp.ByQuery))
	}

	holds(alpha, "")
	begin("About the printer")
	holds(gamma, "")
	begin("About the laptop")
	holds(alpha, "About the printer")
	p.reload()
	holds(gamma, "About the laptop")
	holds(alpha, "About the printer")

	p.holdTheAnswerTo("POST " + strings.Replace(alpha, "portal/", "/portal/tickets/", 1) + "/articles")
	p.run("send it", p.click("#portal-answer-submit"))
	p.awaitTheHeldRequest()
	holds(gamma, "About the laptop")
	p.answerTheHeldRequest()
	p.waitEvaluates("where the customer is once it was sent", "location.hash + ' ' + "+portalAnswer, "#"+gamma+" About the laptop")

	holds(alpha, "")
	p.waitForText("#portal-thread", "About the printer")

	p.goToAddress("portal")
	p.waitShown("#form-portal-ticket")
	p.holdTheAnswerTo("POST /portal/tickets")
	p.run("open another ticket", chromedp.SetValue(`#form-portal-ticket [name="title"]`, "The keyboard", chromedp.ByQuery),
		writeFormatted(`#form-portal-ticket [name="body"]`, "Keys are missing."), p.click("#portal-ticket-submit"))
	p.awaitTheHeldRequest()
	holds(gamma, "About the laptop")
	p.answerTheHeldRequest()
	p.waitEvaluates("where the customer is once it was opened", "location.hash + ' ' + "+portalAnswer, "#"+gamma+" About the laptop")
}

// An answer sent is read in what was written at once, whatever that had been
// narrowed to, and a card folded away stays so. In a team that opens a new ticket for
// an answer to a finished one, that ticket is what the customer is shown.
func TestAnAnswerSentIsReadWhereItLanded(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	alpha, old := p.portalAddressOf("Alpha printer"), p.portalAddressOf("Old printer", onlyOpen)
	answer := func(words string) {
		t.Helper()
		p.run("answer it", writeFormatted(`#form-portal-answer [name="body"]`, words), p.click("#portal-answer-submit"))
		p.waitForText("#portal-thread", words)
	}

	p.goToAddress(alpha)
	p.waitForText("#portal-thread", "Please try another cable.")
	p.run("fold the first away and look for something else", p.click("#portal-thread summary"))
	p.searchFor(fmt.Sprintf(conversationBar, "text"), "no such words")
	answer("Another cable did not help.")

	const cards = `[...document.querySelectorAll('#portal-thread > li')].map((card) =>
		[card.hidden, card.querySelector('details').open, card.querySelector('.ticket-article-body').textContent].join(' ')).join('|')`

	p.waitEvaluates("what was written", cards, "false false Please try another cable.|false true Another cable did not help.")

	p.finishedTicketsAnswered("new-ticket")
	p.goToAddress(old)
	p.waitForText("#portal-ticket-title", "Old printer")
	answer("It is broken again.")

	var now string

	p.evalJSON("JSON.stringify(location.hash)", &now)

	if now == "#"+old || !strings.HasPrefix(now, "#portal/") {
		t.Errorf("an answer to a finished ticket that opened a new one leaves the customer on %s", now)
	}
}

// finishedTicketsAnswered says, as the administrator, what an answer to a finished
// ticket of the Service Desk does.
func (p *page) finishedTicketsAnswered(followUp string) {
	p.t.Helper()

	agent := adminSession(p.t, p)

	var queues struct {
		Items []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}

	if err := json.Unmarshal(adminCall(p.t, agent, p.app.BaseURL(), http.MethodGet, "/queues", nil), &queues); err != nil {
		p.t.Fatal(err)
	}

	for _, queue := range queues.Items {
		if queue.Name == "Service Desk" {
			adminCall(p.t, agent, p.app.BaseURL(), http.MethodPut, fmt.Sprintf("/queues/%d", queue.ID), map[string]any{"followUp": followUp})
		}
	}
}

// portalAddressOf is the address of the customer's ticket called title, which their
// list says once the switches given are pressed.
func (p *page) portalAddressOf(title string, press ...string) string {
	p.t.Helper()

	for _, each := range press {
		p.run("press "+each, p.click(each))
	}

	p.waitForText("#table-portal tbody", title)

	var address string

	p.evalJSON(fmt.Sprintf(`JSON.stringify([...document.querySelectorAll('#table-portal tr.opens')]
		.find((row) => row.textContent.includes(%q)).querySelector('a.link').hash.slice(1))`, title), &address)

	return address
}
