//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A text is shown as it was formatted wherever somebody reads it - among what
// the notifications told an agent, in the ticket, in the knowledge base, and by
// the customer in the portal - and a link in it opens beside the page rather
// than in its place. One nobody formatted is shown as it was typed.
func TestATextIsShownAsItWasFormatted(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.awaitJSON(`(async () => {
		const send = (path, body, method = 'POST') => api(path, { method, body: JSON.stringify(body) });
		const text = (word) => '<p>Try the <strong>' + word + '</strong>:</p><ul><li>open it</li><li>see the ' +
			'<a href="https://example.com/guide">guide</a></li></ul>';

		await send('/notification-definitions', { name: 'Opened', events: ['TicketCreate'], recipients: ['AgentWritePermissions'],
			messages: [{ language: 'en', subject: 'New: <QBD_TICKET_Title>', bodyHtml: text('desk') }] });

		const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
		await send('/contacts/' + carl.id + '/portal-access', { password: 'initial-password-1' }, 'PUT');

		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const ticket = await send('/tickets', { title: 'Printer', queueId: desk.id, bodyHtml: text('lid'), contactId: carl.id,
			customerVisible: true });
		await send('/tickets/' + ticket.id + '/articles', { body: '1 < 2\n  as typed', customerVisible: true });

		const { items: [misc] } = await api('/faq/categories');
		await send('/faq/articles', { categoryId: misc.id, title: 'Paper jam', bodyHtml: text('tray'), visibility: 'external' });

		return true;
	})()`, nil)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`), chromedp.WaitVisible("#told-card", chromedp.ByID))
	p.waitForText("#table-told tbody", "New: Printer")
	p.expectFormatted("#table-told .told-body", "desk")

	p.run("open the ticket", p.click(`#table-told td.actions button.link`), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-articles", "as typed")
	p.expectFormatted("#ticket-articles > li:first-child .ticket-article-body", "lid")

	if typed := p.shown("#ticket-articles > li:last-child .ticket-article-body"); typed.Formatted || typed.Spaces != "pre-wrap" ||
		typed.Words != "1 < 2\n  as typed" {
		t.Errorf("a text nobody formatted is shown as %+v; want it as it was typed", typed)
	}

	p.run("look something up", p.click(`.tab[data-view="faq"]`), chromedp.WaitVisible("#table-faq", chromedp.ByID))
	p.waitForText("#table-faq tbody", "Paper jam")
	p.run("read it", p.click(`#table-faq tbody button.link`), chromedp.WaitVisible("#faq-article", chromedp.ByID))
	p.expectFormatted("#faq-article-body", "tray")

	p.enterThePortalAs("carl@example.com")
	p.run("open his tickets", p.click(`.tab[data-view="portal"]`), chromedp.WaitVisible("#portal-faq-card", chromedp.ByID))
	p.waitForText("#portal-faq-list", "Paper jam")
	p.run("read what he can do himself", p.click(`#portal-faq-list button.link`),
		chromedp.WaitVisible("#portal-faq-article", chromedp.ByID))
	p.expectFormatted("#portal-faq-article-body", "tray")

	p.run("open his ticket", p.click(`#table-portal tbody td.text button.link`), chromedp.WaitVisible("#portal-ticket", chromedp.ByID))
	p.waitForText("#portal-thread", "as typed")
	p.expectFormatted("#portal-thread > li:first-child .ticket-article-body", "lid")
}

// shownText is what a text looks like where it is read.
type shownText struct {
	Words     string `json:"words"`
	Formatted bool   `json:"formatted"`
	Strong    string `json:"strong"`
	Bullets   string `json:"bullets"`
	Link      string `json:"link"`
	Spaces    string `json:"spaces"`
}

// shown reads the text an element shows.
func (p *page) shown(selector string) shownText {
	p.t.Helper()

	var read shownText

	p.evalJSON(`JSON.stringify(((text) => {
		const heavy = [...text.querySelectorAll('strong')].filter((node) => getComputedStyle(node).fontWeight >= 600);
		const bullets = [...text.querySelectorAll('ul > li')].filter((node) => getComputedStyle(node).display === 'list-item');
		const link = text.querySelector('a');

		return {
			words: text.textContent,
			formatted: text.classList.contains('prose'),
			strong: heavy.map((node) => node.textContent).join(),
			bullets: bullets.map((node) => getComputedStyle(node).listStyleType).join(' '),
			link: link ? [link.getAttribute('href'), link.target, link.rel].join(' ') : '',
			spaces: getComputedStyle(text).whiteSpace,
		};
	})(document.querySelector('`+selector+`')))`, &read)

	return read
}

// expectFormatted fails unless an element shows the text the case formatted
// around a word: the word in bold, two bullets and a link. The bullets are those of
// a list that stands in no other, although a ticket's articles are a list too.
func (p *page) expectFormatted(selector, word string) {
	p.t.Helper()

	want := shownText{
		Words: "Try the " + word + ":open itsee the guide", Formatted: true, Strong: word, Bullets: "disc disc",
		Link: "https://example.com/guide _blank noopener noreferrer", Spaces: "normal",
	}

	if got := p.shown(selector); got != want {
		p.t.Errorf("%s shows\n%+v\nwant\n%+v", selector, got, want)
	}
}
