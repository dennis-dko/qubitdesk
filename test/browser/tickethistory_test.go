//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// drawAHistoryOfEveryKind draws four articles into the agent's open ticket and an entry
// for each kind of thing that can have happened to it, the oldest first as the server
// hands them out: a minute apart, but for those written at one moment.
const drawAHistoryOfEveryKind = `(() => {
	const at = (minute) => '2026-08-03T10:' + String(minute).padStart(2, '0') + ':00Z';
	const waits = '2026-08-05T08:00:00Z';
	const by = (who, minute, event, oldValue, newValue) => ({ at: at(minute), event, oldValue, newValue, ...{
		mia: { actor: 'customer', actorName: '' }, dora: { actor: 'customer', actorId: 92, actorName: 'Dora Drake' },
		ann: { actor: 'agent', actorId: 90, actorName: 'Ann Agent' }, gone: { actor: 'agent', actorId: 91, actorName: '' },
		system: { actor: 'system', actorName: '' },
	}[who] });

	cache.dynamicFields.push({ object: 'ticket', name: 'OnSite', label: 'On site', type: 'checkbox', options: [] });
	drawTicketDetail(openTicketShown, [
		{ id: 21, sender: 'customer', channel: 'email', from: 'Mia Moss <mia@example.com>', subject: 'Blue screen', body: 'It shows nothing.',
			createdAt: at(0), attachments: [{ id: 1, filename: 'photo 9.jpg', size: 9 }] },
		{ id: 22, sender: 'system', channel: 'email', subject: 'Re: Blue screen', body: 'We are on it.', createdAt: at(0) },
		{ id: 23, sender: 'agent', channel: 'note', authorId: 90, authorName: 'Ann Agent', minutes: 75, body: 'The lamp is worn.', createdAt: at(12) },
		{ id: 24, sender: 'customer', channel: 'web', authorId: 92, authorName: 'Dora Drake', subject: 'The new lamp', body: 'It fits.', createdAt: at(14) },
	], [
		by('mia', 0, 'created', '', 'Blue screen'), by('system', 0, 'article', '', 'email'),
		by('ann', 1, 'title', 'Blue screen', 'Black screen'), by('ann', 2, 'queue', 'Service Desk', 'Monitoring'),
		by('ann', 4, 'priority', '3-normal', '2-high'), by('ann', 5, 'type', 'unclassified', 'incident'), by('ann', 6, 'owner', '', 'Ann Agent'),
		by('ann', 7, 'responsible', 'Ann Agent', ''), by('ann', 8, 'contact', '', 'Mia Moss'), by('ann', 9, 'organisation', 'Acme', ''),
		by('ann', 10, 'lock', 'false', 'true'), by('gone', 11, 'lock', 'true', 'false'),
		by('ann', 12, 'article', '', 'note'), by('ann', 12, 'time', '', '75'),
		by('gone', 13, 'article', '', 'phone'), by('dora', 14, 'article', '', 'web'), by('dora', 14, 'state', 'pending-reminder', 'new'),
		by('mia', 15, 'attachment', '', 'photo 9.jpg'), by('system', 16, 'pending', '', waits), by('ann', 17, 'sla', '', 'Gold'),
		by('ann', 18, 'merged', '2026080300000002', '2026080300000001'),
		by('ann', 19, 'field', 'Work Order: ', 'Work Order: Change the lamp: both'), by('ann', 20, 'field', 'Plan Begin: ' + waits, 'Plan Begin: '),
		by('ann', 21, 'field', 'On site: ', 'On site: 1'), by('ann', 22, 'field', 'Floor: 2', 'Floor: 3'),
	]);

	return JSON.stringify([...document.querySelectorAll('#table-ticket-history tbody tr')].map((row) =>
		[...row.cells].filter((cell) => cell.dataset.column !== 'created').map((cell) => cell.textContent).join(' | ').replaceAll(fmtMoment(waits), 'then')));
})()`

// A ticket's history is a list with the latest first: what was done, what it was about -
// what was added, or from what to what it went, in the words the screen has for each -,
// who did it and the article it tells of, which a file added later is found by as well, and
// a change made as an article was written is not. A field's change says its label as the
// reader is shown it, a day and a tick as they are written, and what is kept where no field
// is called that any more.
func TestTheHistorySaysWhatWasDoneInTheReadersWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")

	for _, reads := range []struct {
		language string
		want     []string
	}{
		{"en", []string{
			"Field changed | Floor: 2 → 3 | Ann Agent | ", "Field changed | On site: – → yes | Ann Agent | ",
			"Field changed | Plan Begin: then → – | Ann Agent | ", "Field changed | Work Order: – → Change the lamp: both | Ann Agent | ",
			"Merged | 2026080300000002 → 2026080300000001 | Ann Agent | ", "SLA changed | – → Gold | Ann Agent | ",
			"Pending time changed | not waiting → then | the system | ", "File attached | photo 9.jpg | – | #1",
			"State changed | pending reminder → new | Dora Drake | ",
			"Written in the customer portal | The new lamp | Dora Drake | #4", "Call taken down |  | #91 | ",
			"Time noted | 1 h 15 min | Ann Agent | #3", "Note written |  | Ann Agent | #3",
			"Unlocked |  | #91 | ", "Locked |  | Ann Agent | ",
			"Organisation changed | Acme → – | Ann Agent | ", "Contact changed | nobody → Mia Moss | Ann Agent | ",
			"Responsible changed | Ann Agent → nobody | Ann Agent | ", "Owner changed | nobody → Ann Agent | Ann Agent | ",
			"Type changed | unclassified → incident | Ann Agent | ", "Priority changed | 3 normal → 2 high | Ann Agent | ",
			"Team changed | Service Desk → Monitoring | Ann Agent | ",
			"Title changed | Blue screen → Black screen | Ann Agent | ",
			"Email written | Re: Blue screen | the system | #2", "Ticket created | Blue screen | Mia Moss | #1",
		}},
		{"de", []string{
			"Feld geändert | Floor: 2 → 3 | Ann Agent | ", "Feld geändert | On site: – → ja | Ann Agent | ",
			"Feld geändert | Plan Beginn: then → – | Ann Agent | ", "Feld geändert | Arbeitsanweisung: – → Change the lamp: both | Ann Agent | ",
			"Zusammengefasst | 2026080300000002 → 2026080300000001 | Ann Agent | ", "SLA geändert | – → Gold | Ann Agent | ",
			"Wartezeit geändert | wartet nicht → then | das System | ", "Datei angehängt | photo 9.jpg | – | #1",
			"Status geändert | warten zur Erinnerung → neu | Dora Drake | ",
			"Im Kundenportal geschrieben | The new lamp | Dora Drake | #4", "Anruf festgehalten |  | #91 | ",
			"Zeit erfasst | 1 Std. 15 Min. | Ann Agent | #3", "Notiz geschrieben |  | Ann Agent | #3",
			"Freigegeben |  | #91 | ", "Gesperrt |  | Ann Agent | ",
			"Organisation geändert | Acme → – | Ann Agent | ", "Kontakt geändert | niemand → Mia Moss | Ann Agent | ",
			"Verantwortlicher geändert | Ann Agent → niemand | Ann Agent | ", "Bearbeiter geändert | niemand → Ann Agent | Ann Agent | ",
			"Typ geändert | Unklassifiziert → Störung | Ann Agent | ", "Priorität geändert | 3 normal → 2 hoch | Ann Agent | ",
			"Team geändert | Service Desk → Monitoring | Ann Agent | ",
			"Titel geändert | Blue screen → Black screen | Ann Agent | ",
			"E-Mail geschrieben | Re: Blue screen | das System | #2", "Ticket erstellt | Blue screen | Mia Moss | #1",
		}},
	} {
		p.chooseLanguage(reads.language)

		var got []string

		p.evalJSON(drawAHistoryOfEveryKind, &got)

		if !slices.Equal(got, reads.want) {
			t.Errorf("in %q the history says\n%s\nwant\n%s", reads.language, strings.Join(got, "\n"), strings.Join(reads.want, "\n"))
		}
	}
}

// An entry about an article leads to it: its card is open, has the focus and stands clear
// of the ticket's head, although the conversation was folded away and its bar left the
// article out - which it takes back. The list is searched, narrowed to one kind of entry and
// sorted like any other of this length, and what was asked of it stays with its ticket.
func TestAnEntryOfTheHistoryLeadsToItsArticle(t *testing.T) {
	t.Parallel()

	const (
		drawTheHistory = `drawTicketDetail(openTicketShown, articlesShown, [
			{ at: '2026-08-03T10:00:00Z', actor: 'customer', actorName: '', event: 'created', oldValue: '', newValue: 'Blue screen' },
			...Array.from({ length: 11 }, (_, i) => ({ at: '2026-08-04T10:' + (10 + i) + ':00Z', actor: 'agent', actorName: 'Ann Agent', event: 'title',
				oldValue: 'Screen ' + i, newValue: 'Screen ' + (i + 1) })),
			{ at: '2026-08-13T10:00:00Z', actor: 'customer', actorName: 'Dora Drake', event: 'article', oldValue: '', newValue: 'web' },
		])`
		listed = `[...document.querySelectorAll('#table-ticket-history tbody tr')].length + ' ' +
			document.querySelector('#table-ticket-history td[data-column="action"]').textContent + ', asked for ' +
			[...document.querySelectorAll('#ticket-history .list-tools :is(input, select)')].map((field) => field.value).join('/') +
			', sorted by ' + document.querySelectorAll('#table-ticket-history [aria-sort]').length`
		read = `(() => {
			const card = document.querySelector('[data-article="26"]');
			const { top, bottom } = card.getBoundingClientRect();
			return [document.querySelector('#ticket-conversation').open, document.querySelector('#form-ticket-conversation').elements.text.value === '',
				document.querySelector('#ticket-conversation .conversation-count').textContent === '(6)', card.querySelector('details').open,
				document.activeElement === card.querySelector('summary'), 'unread' in card.dataset,
				top >= document.querySelector('#view-ticket .record-head').getBoundingClientRect().bottom, bottom <= innerHeight].join(' ');
		})()`
	)

	p := open(t)
	p.openTicketWith(drawArticlesOfEveryKind)
	p.run("draw what happened to it", chromedp.Evaluate(drawTheHistory, nil))
	p.showTabOf("#ticket-history")
	p.waitEvaluates("the history as it opens", listed, "13 Written in the customer portal, asked for /, sorted by 0")

	p.searchFor(`#form-ticket-conversation [name="text"]`, "lamp")
	p.waitForText("#ticket-conversation .conversation-count", "(3 of 6)")
	p.run("fold the conversation away, and to the article", p.click("#ticket-conversation > summary"),
		p.click(`#table-ticket-history [aria-label="Go to article #6"]`))
	p.waitEvaluates("the article the entry tells of", read, "true true true true true false true true")

	p.searchFor("#ticket-history .pager-query", "screen 1")
	p.waitEvaluates("what is found in it", listed, "4 Title changed, asked for screen 1/, sorted by 0")
	p.run("only what was renamed", p.chooseOption("#ticket-history .pager-choice", "Title changed"))
	p.searchFor("#ticket-history .pager-query", "")
	p.run("the earliest first", p.click(`#table-ticket-history [data-column="created"] .sort-toggle`))
	p.waitEvaluates("one kind of entry", listed, "11 Title changed, asked for /Title changed, sorted by 1")

	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Beta printer")
	p.atRest()
	p.run("as long a history for the next ticket", chromedp.Evaluate(drawTheHistory, nil))
	p.waitEvaluates("what is asked of the next ticket's", listed, "13 Written in the customer portal, asked for /, sorted by 0")
}

// A list leaves the page as a file for a spreadsheet: what its search and its filter
// leave, on every page and in the order it was put into, every value in quotes behind a
// sign that says it is UTF-8, between semicolons for a reader who writes a comma in a
// figure. A value a spreadsheet would work out as a formula arrives as text, and so do
// digits that are no figure, which it would change; a moment arrives as one it can sort by.
func TestAListIsSavedAsSeparatedValues(t *testing.T) {
	t.Parallel()

	const drawTheHistory = `drawTicketDetail(openTicketShown, articlesShown, Array.from({ length: 24 }, (_, i) => ({
		at: '2026-08-03T10:00:00Z', actor: 'agent', actorName: 'Jörg "Jo" Agent', event: i % 2 ? 'title' : 'lock',
		oldValue: i % 2 ? '=' + i : 'false', newValue: i % 2 ? 'Lampe' : 'true' })))`

	p := open(t)
	p.openTicketWith("null")

	var values []string

	p.evalJSON(`JSON.stringify(['=1+1', '@sum', '-a', '+a', '-1.5', '+49 511', 'a = b', 'say "yes"', '',
		'01067', '+4951112345', '2026122900000013', '1-2', '12E5', '0', '0,5', '10001', '1,234', '2026-12-29 21:33', '3 normal'].map(csvValue))`, &values)

	if want := []string{`"'=1+1"`, `"'@sum"`, `"'-a"`, `"'+a"`, `"-1.5"`, `"+49 511"`, `"a = b"`, `"say ""yes"""`, `""`,
		`"'01067"`, `"'+4951112345"`, `"'2026122900000013"`, `"'1-2"`, `"'12E5"`, `"0"`, `"0,5"`, `"10001"`, `"1,234"`,
		`"2026-12-29 21:33"`, `"3 normal"`}; !slices.Equal(values, want) {
		t.Errorf("values are written as %q, want %q", values, want)
	}

	saved := p.takeDownloads()

	for _, reads := range []struct{ language, ticket, name, renamed, head, between string }{
		{"en", "tickets/1", "History", "Title changed", `"Action","Comment","Created","Created by","Article"`, `","`},
		{"de", "tickets/2", "Historie", "Titel geändert", `"Aktion";"Kommentar";"Erstellt am";"Erstellt von";"Artikel"`, `";"`},
	} {
		p.chooseLanguage(reads.language)
		p.goToAddress(reads.ticket)
		p.waitShown("#ticket-detail")
		p.atRest()

		p.run("draw what happened to it", chromedp.Evaluate(drawTheHistory, nil))
		p.showTabOf("#ticket-history")
		p.run("the renamings, ten a page", p.chooseOption("#ticket-history .pager-choice", reads.renamed),
			p.chooseOption("#ticket-history .pager-size", "10"))

		const comment = `#table-ticket-history th[data-column="comment"]`

		for _, first := range []string{"10 =1 → Lampe", "10 =23 → Lampe"} {
			p.run("by what they were", p.click(comment+" .sort-toggle"))
			p.waitEvaluates("the first page", `document.querySelectorAll('#table-ticket-history tbody tr').length + ' ' +
				document.querySelector('#table-ticket-history td[data-column="comment"]').textContent`, first)
		}

		p.run("save it", p.click("#ticket-history [data-csv]"))

		name, content := saved.next(".csv")

		var said struct{ Name, At string }

		p.evalJSON(`JSON.stringify((() => {
			`+inAFile+`
			return { Name: openTicketShown.number + '-`+reads.name+`-' + todayISO() + '.csv', At: inAFile('2026-08-03T10:00:00Z') };
		})())`, &said)

		if name != said.Name {
			t.Errorf("in %q the file is called %q, want %q", reads.language, name, said.Name)
		}

		want := "\ufeff" + reads.head + "\r\n"
		for _, was := range []string{"23", "21", "19", "17", "15", "13", "11", "9", "7", "5", "3", "1"} {
			want += `"` + strings.Join([]string{reads.renamed, "'=" + was + " → Lampe", said.At, `Jörg ""Jo"" Agent`, ""}, reads.between) + "\"\r\n"
		}

		if string(content) != want {
			t.Errorf("in %q the file holds\n%s\nwant\n%s", reads.language, content, want)
		}
	}
}

// A file's name is one word however long it is, and breaks where its column ends: the list
// is as wide as its card and no wider, and its narrowest is not a letter to a line. A day and
// its time stand on one line in a wide window, and in a narrow one under each other, where the
// room is the words' beside them.
func TestALongFileNameLeavesTheHistoryInItsCard(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")
	p.showTabOf("#ticket-history")

	for _, window := range []struct {
		width int64
		lines int
		most  bool
	}{{1280, 1, false}, {700, 2, true}} {
		p.run("a window of another width", chromedp.EmulateViewport(window.width, 900))
		p.evalJSON(strings.Replace(drawAHistoryOfEveryKind, "'photo 9.jpg'", "'projector'.repeat(20)", 2), new([]string))
		p.atRest()

		var seen struct {
			Box, List, Comment, Widest, Lines, Least int
		}

		p.evalJSON(`JSON.stringify((() => {
			const table = document.querySelector('#table-ticket-history');
			const wide = (cell) => Math.round(cell.getBoundingClientRect().width);
			const cells = [...table.tBodies[0].rows[0].cells];
			const range = document.createRange();
			const comment = cells.find((cell) => cell.dataset.column === 'comment');
			range.selectNodeContents(cells.find((cell) => cell.dataset.column === 'created'));
			const seen = { Box: table.parentElement.clientWidth, List: table.parentElement.scrollWidth,
				Comment: wide(comment), Widest: Math.max(...cells.map(wide)), Lines: range.getClientRects().length };
			table.style.width = 'min-content';
			seen.Least = wide(comment);
			table.style.width = '';
			return seen;
		})())`, &seen)

		if seen.List > seen.Box || seen.Lines != window.lines || window.most && seen.Comment != seen.Widest || seen.Least < 120 {
			t.Errorf("in a window %d pixels wide the list takes %d of its card's %d, a day and its time %d line(s), want %d, and what "+
				"happened %d pixels where the widest column has %d, and %d at the least",
				window.width, seen.List, seen.Box, seen.Lines, window.lines, seen.Comment, seen.Widest, seen.Least)
		}
	}
}

// On a telephone what happened to a ticket is read down rather than across: what was done
// and, at the line's end, the way to its article, what it was about under it, however short
// it is, and then when and by whom - where the list ran three screens to the side and hid
// all of that.
func TestOnATelephoneATicketsHistoryIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.evalJSON(strings.Replace(drawAHistoryOfEveryKind, "'The new lamp'", "'projector'.repeat(20)", 1), new([]string))
	p.showTabOf("#ticket-history")

	var seen struct {
		Window, Page, Box, List, End, Beside    int
		Action, Article, Comment, Created, Whom struct{ Left, Right, Top, Bottom int }
		Before                                  string
	}

	p.evalJSON(`JSON.stringify((() => {
		const row = document.querySelector('#table-ticket-history [aria-label="Go to article #4"]').closest('tr');
		const box = document.querySelector('#table-ticket-history').parentElement;
		const at = (column, line = row) => {
			const { left, right, top, bottom } = line.querySelector('[data-column="' + column + '"]').getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		const beside = [...document.querySelectorAll('#table-ticket-history tbody tr')].filter((line) =>
			line.querySelector('[data-column="comment"]').textContent &&
			(at('comment', line).Top < at('action', line).Bottom || at('created', line).Top < at('comment', line).Bottom));
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, List: box.scrollWidth,
			End: Math.round(box.getBoundingClientRect().left) + box.clientWidth, Beside: beside.length, Action: at('action'), Article: at('article'), Comment: at('comment'), Created: at('created'), Whom: at('by'),
			Before: getComputedStyle(row.querySelector('[data-column="created"]'), '::before').content };
	})())`, &seen)

	if seen.Page > seen.Window || seen.List > seen.Box {
		t.Errorf("a window %d pixels wide holds a page of %d, and a list's box of %d a list of %d", seen.Window, seen.Page, seen.Box, seen.List)
	}

	if seen.Action.Bottom <= seen.Article.Top || seen.Article.Right < seen.End-1 || seen.Comment.Top < seen.Article.Bottom ||
		seen.Created.Top < seen.Comment.Bottom || seen.Whom.Left < seen.Created.Right || seen.Whom.Top != seen.Created.Top ||
		seen.Before != "none" || seen.Beside > 0 {
		t.Errorf("what was done, its article, what it was about, when and by whom stand at %+v, %+v, %+v, %+v and %+v in a list that ends at %d, "+
			"the day behind %q, and in %d lines something stands beside what it was about",
			seen.Action, seen.Article, seen.Comment, seen.Created, seen.Whom, seen.End, seen.Before, seen.Beside)
	}

	if small := p.tooSmallToPress("#ticket-history"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "tickethistory-phone.png")
}
