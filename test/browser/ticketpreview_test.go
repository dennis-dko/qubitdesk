//go:build browser

package browser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// previewsShown is what stands folded out in the ticket list, down the list: the
// title of the ticket it stands under, what is told of its first article, and
// what that says.
const previewsShown = `[...document.querySelectorAll('#table-tickets .fold-out')].map((preview) => [
	preview.previousElementSibling.querySelector('[data-column="title"]').textContent,
	...[...preview.querySelectorAll('dt')].map((word) => word.textContent + ' ' + word.nextElementSibling.textContent),
	preview.querySelector('.ticket-article-body').textContent,
].join(' / ')).join(' | ')`

// arrowsOut is which tickets' arrows say that their first article is folded out,
// by the ticket's id.
const arrowsOut = `[...document.querySelectorAll('#table-tickets [data-fold-out][aria-expanded="true"]')]
	.map((arrow) => arrow.dataset.foldOut).sort().join()`

// readTheList draws the ticket list anew, as it does whenever tickets change.
func (p *page) readTheList() {
	p.t.Helper()

	var read bool

	p.awaitJSON(`loadTicketPage().then(() => true)`, &read)
}

// The arrow at the end of a ticket's line folds out what the ticket began with,
// without opening it: who wrote it to whom and about what, and what it says. One
// is as good as unread afterwards, several are read side by side, and a list that
// draws itself anew leaves them where they are, scrolled as they were and with
// the keyboard where it was - for as long as it shows their tickets, and in the
// words of whatever language it is read in next.
func TestATicketsLineFoldsOutItsFirstArticle(t *testing.T) {
	t.Parallel()

	port := mailboxOnLoopback(t)

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const ticket = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.\n'.repeat(60) });
		await send('/tickets/' + ticket.id + '/articles', { body: 'It jams for good.' });
		const box = await send('/mail-accounts', { name: 'Support', host: '127.0.0.1', port: ` + strconv.Itoa(port) + `, security: 'none',
			username: 'desk@example.com', password: 'desk-password', queueId: desk.id, active: false });
		await send('/mail-accounts/' + box.id + '/read', {});`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("both tickets", listedTitles, "Scanner offline|Printer jams")
	p.tellTheListNothing()

	const (
		mail = "Scanner offline / From Carl <carl@example.com> / To desk@example.com / Subject Scanner offline / " +
			"The scanner on the second floor is offline."
		words = `document.querySelector('#table-tickets-1 .ticket-article-body')`
	)

	p.run("look at what came by mail", p.click(`[data-fold-out="2"]`))
	p.waitEvaluates("the mail under its ticket", previewsShown, mail)
	p.run("press on what it says", p.click(`#table-tickets-2 .ticket-article-body`))
	p.atRest()

	if p.visible("#ticket-detail") {
		t.Error("a press on what a ticket's first article says opened the ticket")
	}

	p.run("look at the other as well", p.click(`[data-fold-out="1"]`))
	p.waitEvaluates("both, each under its own ticket", previewsShown+`.replaceAll('It jams.\n', '')`,
		mail+" | Printer jams / From System Administrator / It jams.")
	p.waitEvaluates("their arrows", arrowsOut, "1,2")

	p.run("read on in it", chromedp.Evaluate(words+`.scrollTop = 90`, nil))
	p.readTheList()
	p.waitEvaluates("both after the list was drawn anew", previewsShown+`.replaceAll('It jams.\n', '')`,
		mail+" | Printer jams / From System Administrator / It jams.")
	p.waitEvaluates("where it was read on, and where the keyboard is",
		words+`.scrollTop + ' ' + document.activeElement.dataset.foldOut`, "90 1")
	p.run("go on from the arrow into what it says", chromedp.Evaluate(words+`.focus()`, nil))
	p.readTheList()
	p.waitEvaluates("where the keyboard is now", `String(document.activeElement === `+words+`)`, "true")
	p.waitEvaluates("what is unread of them", `[...document.querySelectorAll('#table-tickets .unread-mark')]
		.map((mark) => mark.textContent).join()`, "1")

	p.searchFor(`#form-ticket-narrow [name="q"]`, "Printer")
	p.waitEvaluates("the list narrowed to one", listedTitles, "Printer jams")
	p.waitEvaluates("the one still listed", arrowsOut, "1")
	p.searchFor(`#form-ticket-narrow [name="q"]`, "")
	p.waitEvaluates("both tickets again", listedTitles, "Scanner offline|Printer jams")
	p.waitEvaluates("the one that was listed all along", arrowsOut, "1")

	p.run("the mail instead of it", p.click(`[data-fold-out="2"]`), p.click(`[data-fold-out="1"]`))
	p.chooseLanguage("de")
	p.run("back to the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the mail, in the words of another language", previewsShown,
		strings.NewReplacer("From ", "Von ", "To ", "An ", "Subject ", "Betreff ").Replace(mail))
	p.waitEvaluates("its arrow alone", arrowsOut, "2")

	p.run("fold it away", p.click(`[data-fold-out="2"]`))
	p.waitEvaluates("nothing folded out", previewsShown+` + `+arrowsOut, "")
}

// An article still on its way is given up with a second press of the arrow, and
// one that cannot be read says so and leaves the arrow as it was; and whoever
// signs in next finds nothing folded out of what the last account read.
func TestAFirstArticleOnItsWayIsGivenUp(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("both tickets", listedTitles, "Server down|Printer jams")
	p.tellTheListNothing()

	const (
		arrow   = `[data-fold-out="1"]`
		jams    = "Printer jams / From System Administrator / It jams."
		allThat = previewsShown + ` + ' ' + ` + arrowsOut
	)

	p.holdTheAnswerTo("/tickets/1/articles")
	p.run("press the arrow", p.click(arrow))
	p.awaitTheHeldRequest()
	p.run("press it again", p.click(arrow))
	p.answerTheHeldRequest()
	p.waitEvaluates("what was given up", allThat, " ")

	p.holdTheAnswerTo("/tickets/1/articles")
	p.run("press the arrow", p.click(arrow))
	p.awaitTheHeldRequest()
	p.run("press it twice more", p.click(arrow), p.click(arrow))
	p.answerTheHeldRequest()
	p.waitEvaluates("what was asked for in the end", allThat, jams+" 1")

	p.lose("/tickets/2")
	p.run("look at a ticket that is gone", p.click(`[data-fold-out="2"]`))
	p.waitForText("#toast", "not found")
	p.waitEvaluates("what is folded out all the same", allThat, jams+" 1")

	p.holdTheAnswerTo("/tickets/2/articles")
	p.run("press the arrow of the one that is gone", p.click(`[data-fold-out="2"]`))
	p.awaitTheHeldRequest()
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.answerTheHeldRequest()

	var left string

	p.run("read what is left of it", chromedp.Evaluate(`outUnder('table-tickets').size + ' ' + `+previewsShown, &left))

	if left != "0 " {
		t.Errorf("somebody signed out with a first article folded out, and what is left of it is %q", left)
	}
}

// A ticket merged into another has given its articles to it, which its line says
// rather than folding out nothing.
func TestAMergedTicketsLineSaysItHasNoArticles(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const jams = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		const again = await send('/tickets', { title: 'Printer jams again', queueId: desk.id, body: 'It still jams.' });
		await send('/tickets/' + again.id + '/merge', { intoId: jams.id });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.submitSearch(ticketWords, "printer")
	p.waitEvaluates("both tickets", listedTitles, "Printer jams again|Printer jams")
	p.run("look at both", p.click(`[data-fold-out="2"]`), p.click(`[data-fold-out="1"]`))
	p.waitEvaluates("what each says", previewsShown,
		"Printer jams again / This ticket has no articles. | Printer jams / From System Administrator / It jams.")
}

// What a ticket's line folds out is read where the line is: beside each other
// where there is room, within the part of the list that is in sight where that is
// scrolled sideways, and under each other on a telephone, where the arrow ends
// the line of the ticket's number, whatever signs the ticket has. A long text
// scrolls in itself.
func TestAFirstArticleIsReadWhereItsTicketStands(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const { id } = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams. '.repeat(2000) });
		await api('/tickets/' + id + '/watch', { method: 'PUT' });`)

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Shown, Whole            int
		Box, Said, Text, Arrow, Number, Title place
	}

	measure := func(what string, prepare ...chromedp.Action) {
		p.run(what, prepare...)
		p.waitShown("#table-tickets-1 .ticket-article-body")
		p.settled()
		p.evalJSON(`JSON.stringify((() => {
			const at = (selector) => {
				const { left, right, top, bottom } = document.querySelector(selector).getBoundingClientRect();

				return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
			};
			const text = document.querySelector('#table-tickets-1 .ticket-article-body');

			return {
				Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth,
				Shown: text.clientHeight, Whole: text.scrollHeight,
				Box: at('.table-wrap:has(> #table-tickets)'), Said: at('#table-tickets-1 .ticket-facts'),
				Text: at('#table-tickets-1 .ticket-article-body'), Arrow: at('[data-fold-out="1"]'),
				Number: at('#table-tickets td[data-column="number"]'), Title: at('#table-tickets td[data-column="title"]'),
			};
		})())`, &seen)

		if seen.Page > seen.Window {
			t.Errorf("%s: the page is %d pixels wide in a window of %d", what, seen.Page, seen.Window)
		}

		for name, at := range map[string]place{"who wrote it": seen.Said, "what it says": seen.Text, "its arrow": seen.Arrow} {
			if at.Left < seen.Box.Left || at.Right > seen.Box.Right {
				t.Errorf("%s: %s stands from %d to %d in a list from %d to %d", what, name, at.Left, at.Right, seen.Box.Left, seen.Box.Right)
			}
		}

		if seen.Shown > 400 || seen.Whole <= seen.Shown {
			t.Errorf("%s: %d of the %d pixels of a long text are shown; want a part that scrolls", what, seen.Shown, seen.Whole)
		}
	}

	const sideways = `document.querySelector('.table-wrap:has(> #table-tickets)').scrollLeft = 10000`

	measure("a wide window", chromedp.EmulateViewport(1440, 900), p.openScreen("tickets"), p.click(`[data-fold-out="1"]`))

	if seen.Said.Right > seen.Text.Left || seen.Said.Top != seen.Text.Top {
		t.Errorf("who wrote it stands at %+v and what it says at %+v; want them side by side", seen.Said, seen.Text)
	}

	measure("a narrow window", chromedp.EmulateViewport(1040, 800))
	measure("a narrow window scrolled to its other end", chromedp.Evaluate(sideways, nil))
	measure("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	if seen.Said.Bottom > seen.Text.Top {
		t.Errorf("on a telephone who wrote it stands at %+v and what it says at %+v; want them under each other", seen.Said, seen.Text)
	}

	if seen.Arrow.Left < seen.Number.Right || seen.Arrow.Bottom > seen.Title.Top || seen.Arrow.Right-seen.Arrow.Left < 44 {
		t.Errorf("on a telephone the arrow stands at %+v, the number at %+v and the title at %+v; want the arrow at the end of "+
			"the number's line, wide enough for a finger", seen.Arrow, seen.Number, seen.Title)
	}
}

// What is folded out at the lower edge of a long list comes into sight, the list
// scrolled no further than that takes, so that the line it belongs to stays.
func TestAFirstArticleAtTheListsEdgeComesIntoSight(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 14; i++) {
			await send('/tickets', { title: 'Printer ' + i + ' jams', queueId: desk.id, body: 'It jams.\n'.repeat(5) });
		}`)

	p.run("open the tickets", chromedp.EmulateViewport(1440, 700), p.openScreen("tickets"))
	p.waitForRows("#table-tickets tbody tr", 14)
	p.tellTheListNothing()

	// Pressed from a script where it stands, because click brings what it presses
	// into the middle of the window first.
	p.run("a line at the edge", chromedp.Evaluate(`(() => {
		const arrow = document.querySelector('[data-fold-out="7"]');
		arrow.closest('tr').scrollIntoView({ block: 'end' });
		arrow.click();
	})()`, nil))
	p.waitEvaluates("where it stands", `(() => {
		const list = document.querySelector('.table-wrap:has(> #table-tickets)').getBoundingClientRect();
		const below = Math.min(list.bottom, innerHeight);
		const row = document.querySelector('#table-tickets-7');
		if (!row) return 'not yet';
		const line = row.previousElementSibling.getBoundingClientRect();
		// A cell of the headings, which stays: their row goes with the list.
		const heading = document.querySelector('#table-tickets th').getBoundingClientRect();
		return (row.getBoundingClientRect().bottom <= below + 1 ? 'in sight' : 'below the edge')
			+ (line.top >= heading.bottom - 1 ? ', its line too' : ', its line gone');
	})()`, "in sight, its line too")
}
