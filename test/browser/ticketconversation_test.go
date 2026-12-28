//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// drawArticlesOfEveryKind draws six articles into the agent's open ticket: a customer's
// by mail and one from the portal, an agent's note, their mail that did not go out, a
// call by an account erased since, and what the application wrote.
const drawArticlesOfEveryKind = `drawTicketDetail(openTicketShown, [
	{ id: 21, sender: 'customer', channel: 'email', from: 'Mia Moss <mia@example.com>', to: 'desk@example.com', cc: 'lab@example.com',
		customerVisible: true, subject: 'Blue screen', body: 'It shows nothing.', createdAt: '2026-08-03T10:00:00Z',
		attachments: [{ id: 1, filename: 'photo 10.jpg', size: 9 }, { id: 2, filename: 'photo 9.jpg', size: 9 }] },
	{ id: 22, sender: 'agent', channel: 'note', authorId: 90, authorName: 'Ann Agent', minutes: 75, body: 'The lamp is worn.',
		createdAt: '2026-08-04T10:00:00Z' },
	{ id: 23, sender: 'agent', channel: 'phone', authorId: 91, customerVisible: true, subject: 'Called back',
		body: 'Another lamp is on its way.', createdAt: '2026-08-04T11:00:00Z' },
	{ id: 24, sender: 'agent', channel: 'email', authorId: 90, authorName: 'Ann Agent', customerVisible: true, to: 'mia@example.com',
		subject: 'Re: Blue screen', body: 'Does the new lamp fit?', createdAt: '2026-08-05T10:00:00Z',
		sending: { state: 'failed', bcc: 'audit@example.com', lastError: '550 no such user' } },
	{ id: 25, sender: 'system', channel: 'note', body: 'Nobody answered for a week.', createdAt: '2026-08-12T10:00:00Z' },
	{ id: 26, sender: 'customer', channel: 'web', authorId: 92, authorName: 'Dora Drake', customerVisible: true, unread: true,
		subject: 'Blue screen', body: 'It fits.', createdAt: '2026-08-13T10:00:00Z' },
], [])`

// openTicketWith opens a ticket of the administrator's, and another one beside it, and
// draws the articles given into it.
func (p *page) openTicketWith(articles string) {
	p.t.Helper()

	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Alpha screen', 'Beta printer']) await send('/tickets', { title, queueId: desk.id, body: 'It broke.' });`)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Alpha screen")
	p.atRest()
	p.run("draw the articles", chromedp.Evaluate(articles, nil))
}

// An article's heading says which of the ticket it is, what it is about and whom it is
// by, whether the customer sees it, how it came, that a mail did not go out and why, how
// many files came with it and the time noted with it - each sign in words as well, for
// who is over it and who hears it. Below it stands whom a mail went to. A note has a
// ground of its own, and the sign beside the card is the customer's or the service desk's.
func TestAnArticlesHeadingSaysWhoseItIsAndHowItCame(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith(drawArticlesOfEveryKind)

	var said []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#ticket-articles > li')].map((card) => {
		const drawn = (where) => where.querySelector('use').getAttribute('href').slice('#sign-'.length);
		const sign = (sign) => sign.matches('.unread-mark') ? sign.textContent
			: [drawn(sign), sign.querySelector('svg').dataset.tone, sign.querySelector('span[aria-hidden]')?.textContent,
				...new Set([sign.querySelector('.visually-hidden').textContent, sign.title].map((words) => '"' + words + '"'))].filter(Boolean).join(' ');

		return [
			drawn(card.querySelector('.article-side')) + ('tinted' in card.dataset ? ' on its own ground' : ''),
			card.querySelector('summary > strong').textContent,
			[...card.querySelectorAll('.article-came > span')].map(sign).join(', '),
			[...card.querySelectorAll('.article-by > span')].map((each) => each.textContent).join(', '),
			[...card.querySelectorAll('.ticket-facts > *')].map((each) => each.textContent).join(' '),
			card.querySelector('.article-came > time').dateTime,
		].filter(Boolean).join(' / ');
	}))`, &said)

	const seen = `people "Visible in the customer portal"`

	want := []string{
		`person / [#1] Blue screen / ` + seen + `, letter "email", clip 2 "Attached files: 2" "Download all attachments" / Mia Moss <mia@example.com> / ` +
			`To desk@example.com Cc lab@example.com / 2026-08-03T10:00:00Z`,
		`headset on its own ground / [#2] note / document "note" / Ann Agent, Time noted: 1 h 15 min / 2026-08-04T10:00:00Z`,
		`headset / [#3] Called back / ` + seen + `, phone "phone call" / #91 / 2026-08-04T11:00:00Z`,
		`headset / [#4] Re: Blue screen / ` + seen + `, letter "email", warning red "not sent: 550 no such user" / Ann Agent / ` +
			`To mia@example.com Bcc audit@example.com Sending not sent: 550 no such user / 2026-08-05T10:00:00Z`,
		`headset on its own ground / [#5] note / document "note" / the system / 2026-08-12T10:00:00Z`,
		`person / [#6] Blue screen / Unread, ` + seen + `, globe "customer portal" / Dora Drake / 2026-08-13T10:00:00Z`,
	}

	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Errorf("the articles are headed\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}

	p.waitEvaluates("what is said of an answer that could not be sent yet", `sendingWords({ state: 'waiting', lastError: '421 come back later' })`,
		"waiting to go out, the last try failed: 421 come back later")

	for _, step := range []struct {
		name string
		do   chromedp.Action
	}{
		{"the newest on top", p.click("#ticket-conversation [data-order]")},
		{"the ticket drawn again", chromedp.Evaluate(`drawTicketDetail(openTicketShown, articlesShown, [])`, nil)},
	} {
		p.run(step.name, step.do)

		if first := p.text("#ticket-articles summary > strong"); first != "[#6] Blue screen" {
			t.Errorf("with %s the first article is headed %q; want it to keep its number", step.name, first)
		}
	}
}

// A ticket opens on its first article, the others folded to their headings. A card stands
// as the reader left it when the ticket is read again, and what came meanwhile is folded,
// while what they have just written themselves is out. One press folds every card on show
// and, where none is out, opens them all, which the button says beforehand.
func TestATicketsArticlesFoldToTheirHeadings(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)
	p.colleagueWrites("Printer jams", "It still jams.")
	p.openTicketTitled("Printer jams")

	const (
		every  = "#ticket-conversation [data-fold]"
		cards  = ticketCards + ` + ' / ' + document.querySelector('` + every + `').textContent`
		second = "#ticket-articles > li:nth-child(2) summary"
	)

	p.waitEvaluates("the ticket as it opens", cards, "open, folded unread / Fold all")
	p.run("fold the first", p.click("#ticket-articles > li:first-child summary"))
	p.waitEvaluates("nothing out", cards, "folded, folded unread / Unfold all")
	p.run("open the second", p.click(second))
	p.waitEvaluates("the second out", cards, "folded, open / Fold all")

	p.colleagueWrites("Printer jams", "It jams for good.")

	var again bool

	p.awaitJSON(`refreshAll().then(() => true)`, &again)
	p.waitEvaluates("the ticket read again", cards, "folded, open, folded unread / Fold all")

	p.run("write in it", chromedp.SetValue(`#form-article [name="body"]`, "A new roller is in.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "A new roller is in.")
	p.waitEvaluates("what was written", cards, "folded, open, folded unread, open / Fold all")

	p.searchFor(`#form-ticket-conversation [name="text"]`, "roller")
	p.waitForText("#ticket-conversation .conversation-count", "(1 of 4)")
	p.run("fold what is on show", p.click(every))
	p.waitEvaluates("the one on show folded", cards, "folded, open, folded unread, folded / Unfold all")
	p.searchFor(`#form-ticket-conversation [name="text"]`, "")
	p.waitEvaluates("everything on show again", cards, "folded, open, folded unread, folded / Fold all")
	p.run("fold everything", p.click(every))
	p.waitEvaluates("everything folded", cards, "folded, folded, folded unread, folded / Unfold all")
	p.run("open everything", p.click(every))
	p.waitEvaluates("everything out", cards, "open, open, open, open / Fold all")
}

// The bar over a ticket's articles narrows them by words, wherever they stand - whom a
// mail went to, a blind copy among them, and the number of an article as well as what it
// says -, by the side they came from, to what the customer sees, to what is unread and
// to the days they are of. Both sides together are every article. What was asked is
// forgotten with the ticket, and once something was written in it, which would be hidden
// otherwise.
func TestAnAgentNarrowsWhatIsReadOfATicket(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith(drawArticlesOfEveryKind)

	shown := strings.NewReplacer("portal-thread", "ticket-articles", "portal-conversation", "ticket-conversation").Replace(conversationShown)
	ask := func(words string, ticks ...string) {
		t.Helper()

		names, err := json.Marshal(append([]string{}, ticks...))
		if err != nil {
			t.Fatal(err)
		}

		p.run("ask for "+words+" "+strings.Join(ticks, " "), chromedp.Evaluate(fmt.Sprintf(`(() => {
			const bar = document.querySelector('#form-ticket-conversation');
			bar.reset();
			bar.elements.text.value = %q;
			for (const name of %s) bar.elements[name].checked = true;
			bar.elements.text.dispatchEvent(new Event('input', { bubbles: true }));
		})()`, words, names), nil))
	}

	p.waitEvaluates("the conversation as it opens", shown, "21 22 23 24 25 26 (6)")

	for _, asked := range []struct {
		words string
		ticks []string
		left  string
	}{
		{"lamp", nil, "22 23 24 (3 of 6)"},
		{"SCREEN blue", nil, "21 24 26 (3 of 6)"},
		{"#4", nil, "24 (1 of 6)"},
		{"ann agent", nil, "22 24 (2 of 6)"},
		{"mia@example.com", nil, "21 24 (2 of 6)"},
		{"audit", nil, "24 (1 of 6)"},
		{"jpg", nil, "21 (1 of 6)"},
		{"", []string{"outside"}, "21 26 (2 of 6)"},
		{"", []string{"inside"}, "22 23 24 25 (4 of 6)"},
		{"", []string{"outside", "inside"}, "21 22 23 24 25 26 (6)"},
		{"", []string{"customer"}, "21 23 24 26 (4 of 6)"},
		{"", []string{"inside", "customer"}, "23 24 (2 of 6)"},
		{"", []string{"outside", "inside", "customer"}, "21 23 24 26 (4 of 6)"},
		{"", []string{"unread"}, "26 (1 of 6)"},
		{"lamp", []string{"outside"}, " (0 of 6) Nothing was found."},
	} {
		ask(asked.words, asked.ticks...)
		p.waitEvaluates(fmt.Sprintf("what is left for %q and %q", asked.words, asked.ticks), shown, asked.left)
	}

	day := func(name, typed string) chromedp.Action {
		return chromedp.SendKeys(fmt.Sprintf(`#form-ticket-conversation label:has([name=%q]) .date-shown`, name), typed, chromedp.ByQuery)
	}

	ask("")
	p.run("from the fifth of August", day("from", "08/05/2026"))
	p.waitEvaluates("what was written from that day on", shown, "24 25 26 (3 of 6)")
	p.run("to the twelfth", day("to", "08/12/2026"))
	p.waitEvaluates("what was written in that week", shown, "24 25 (2 of 6)")

	const held = `[...document.querySelector('#form-ticket-conversation').elements]
		.filter((field) => field.name && (field.type === 'checkbox' ? field.checked : field.value)).map((field) => field.name).join(' ')`

	p.waitEvaluates("what the bar holds", held, "from to")
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Beta printer")
	p.waitEvaluates("what the bar holds for the next ticket", held, "")

	ask("nothing like it", "outside")
	p.run("write in it", chromedp.SetValue(`#form-article [name="body"]`, "A new roller is in.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "A new roller is in.")
	p.waitEvaluates("the bar once something was written", held+` + document.querySelector('#ticket-conversation .conversation-count').textContent`, "(2)")
}

// The ring round the heading the keyboard is on stands clear of what the heading says and
// of the arrow at its end, and within its card. It was drawn through the first letters.
func TestTheRingOfAnArticlesHeadingStandsRoundItsWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith(drawArticlesOfEveryKind)
	p.run("unfold one of them", chromedp.Evaluate(`document.querySelector('[data-article="21"] details').open = true`, nil))

	for _, window := range []int64{1280, 360} {
		for _, article := range []string{"21", "22"} {
			var seen struct {
				Keyboard, Open     bool
				Before, After, Out float64
			}

			// A key first, so that the focus counts as the keyboard's.
			p.run("the heading of article "+article, chromedp.EmulateViewport(window, 900), chromedp.KeyEvent(kb.Tab),
				chromedp.Evaluate(`document.querySelector('[data-article="`+article+`"] summary').focus()`, nil))
			p.evalJSON(`JSON.stringify((() => {
				const heading = document.activeElement;
				const style = getComputedStyle(heading);
				const [before, after, offset, width] = [style.paddingLeft, style.paddingRight, style.outlineOffset, style.outlineWidth].map(parseFloat);
				const [ring, card] = [heading, heading.parentElement].map((part) => part.getBoundingClientRect());
				return { Keyboard: heading.matches('summary:focus-visible') && style.outlineStyle !== 'none', Open: heading.parentElement.open,
					Before: before + offset, After: after + offset,
					Out: offset + width + Math.max(card.left - ring.left, ring.right - card.right, card.top - ring.top) };
			})())`, &seen)

			if !seen.Keyboard || seen.Open != (article == "21") {
				t.Fatalf("the heading of article %s has the keyboard's ring: %t, and its card is open: %t", article, seen.Keyboard, seen.Open)
			}

			if seen.Before < 6 || seen.After < 6 || seen.Out > 0 {
				t.Errorf("in a window %d pixels wide the ring of article %s stands %g pixels before its words, %g behind its arrow and %g past its card",
					window, article, seen.Before, seen.After, seen.Out)
			}
		}
	}
}

// What a card ends with - its words, its files or its buttons - stands off the card's
// lower edge. The buttons stood on it.
func TestACardEndsBelowTheLastThingInIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith(drawArticlesOfEveryKind)

	var tight []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#ticket-articles details')].flatMap((card) => {
		card.open = true;

		const words = document.createRange();
		words.selectNodeContents(card.querySelector('.ticket-article-body'));

		const last = Math.max(...[words, ...card.querySelectorAll('button')].map((part) => part.getBoundingClientRect().bottom));
		const room = card.getBoundingClientRect().bottom - last;

		return room < 12 ? [card.querySelector('summary > strong').textContent + ': ' + Math.round(room)] : [];
	}))`, &tight)

	if len(tight) > 0 {
		t.Errorf("these cards end less than 12 pixels below what they hold: %q", tight)
	}
}

// On a telephone the bar over a ticket's articles is the search and what folds and turns
// them; what else it can ask for waits behind a button, or the first article would begin
// a screen further down. A heading is the subject, whom the article is by and how and
// when it came, one under the other, on a card as wide as the list. In a window the bar
// shows all it has, and what the card says of an article stands in two lines: when it
// came beside its subject, the time noted at the end of the line naming who wrote it.
func TestOnATelephoneATicketsArticlesAreReadInTheirWholeWidth(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith(strings.NewReplacer("'The lamp is worn.'", "'projector'.repeat(20)", "'Ann Agent', minutes", "'Maximiliane Schulze-Wagner', subject: 'projector'.repeat(20), minutes").
		Replace(drawArticlesOfEveryKind))

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page                              int
		List, Card, Sign, Subject, Came, By, Last place
	}

	const measured = `JSON.stringify((() => {
		const card = document.querySelector('#ticket-articles > li:nth-child(2)');
		const at = (part) => {
			const { left, right, top, bottom } = part.getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, List: at(card.parentElement),
			Card: at(card.querySelector('details')), Sign: at(card.querySelector('.article-side')), Subject: at(card.querySelector('summary > strong')),
			Came: at(card.querySelector('.article-came')), By: at(card.querySelector('.article-by')), Last: at(card.querySelector('.article-by').lastElementChild) };
	})())`

	const more, criteria = "#ticket-conversation [data-more]", `#ticket-conversation .switch:has([name="unread"])`

	p.evalJSON(measured, &seen)

	if p.visible(more) || !p.visible(criteria) {
		t.Errorf("in a window the bar offers more behind a button: %t, and shows what it can ask for: %t", p.visible(more), p.visible(criteria))
	}

	if seen.Sign.Right > seen.Card.Left || seen.Came.Top >= seen.Subject.Bottom || seen.Came.Left < seen.Subject.Right || seen.By.Top < seen.Subject.Bottom ||
		seen.Last.Right != seen.By.Right {
		t.Errorf("in a window the card, its sign, its subject, how it came, whom it is by and the time noted stand at %+v, %+v, %+v, %+v, %+v and %+v",
			seen.Card, seen.Sign, seen.Subject, seen.Came, seen.By, seen.Last)
	}

	p.run("on a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	if !p.visible(more) || p.visible(criteria) || p.attr(more, "aria-expanded") != "false" {
		t.Errorf("on a telephone the bar offers more behind a button: %t, and shows what it can ask for: %t", p.visible(more), p.visible(criteria))
	}

	p.run("more criteria", p.click(more))
	p.waitShown(criteria)

	if said := p.attr(more, "aria-expanded"); said != "true" {
		t.Errorf("with the criteria out their button says aria-expanded=%q", said)
	}

	p.run("open everything", chromedp.Evaluate(`for (const card of document.querySelectorAll('#ticket-articles details')) card.open = true`, nil))
	p.evalJSON(measured, &seen)

	if seen.Page > seen.Window || seen.Card.Left != seen.List.Left || seen.Card.Right != seen.List.Right || seen.Came.Right > seen.Card.Right {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, a card %+v in a list %+v, and how it came ends at %d",
			seen.Window, seen.Page, seen.Card, seen.List, seen.Came.Right)
	}

	if lines := []int{seen.Subject.Bottom, seen.By.Top, seen.By.Bottom, seen.Came.Top}; !slices.IsSorted(lines) {
		t.Errorf("on a telephone the subject ends at %d, whom the article is by stands from %d to %d and how it came from %d; want them one under the other",
			lines[0], lines[1], lines[2], lines[3])
	}

	if small := p.tooSmallToPress("#ticket-conversation"); len(small) > 0 {
		t.Errorf("on a telephone these are too small for a finger: %q", small)
	}

	p.saveShot(t, "ticketconversation-phone.png")
}
