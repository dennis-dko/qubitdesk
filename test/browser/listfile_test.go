//go:build browser

package browser

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// separated reads a file of separated values, whose first sign says that it is UTF-8.
func separated(t *testing.T, content []byte) [][]string {
	t.Helper()

	said, marked := bytes.CutPrefix(content, []byte("\ufeff"))
	if !marked {
		t.Errorf("the file does not say that it is UTF-8: %q", content)
	}

	lines, err := csv.NewReader(bytes.NewReader(said)).ReadAll()
	if err != nil {
		t.Fatalf("the file cannot be read: %v\n%s", err, content)
	}

	return lines
}

// inAFile is a moment as a file says it, worked out by the browser rather than by the page.
const inAFile = `const inAFile = (iso) => new Date(iso).toLocaleString('sv-SE',
	{ timeZone: me.user.effectiveTimezone, dateStyle: 'short', timeStyle: 'short' });`

// A list of records is saved with every record it finds, on whichever page, in the order it was put
// into and under the headings of the screen. What a line says in short is said in full there - a team
// and a category with those they stand under, a sign in its words, a number behind the word for it - and
// a moment so that a spreadsheet can sort by it. The columns that only lead somewhere are left out.
func TestAListOfRecordsIsSavedWithEveryOneItFinds(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `
		const { id: queueId } = (await api('/queues')).items.find(({ name }) => name === 'Monitoring');
		const { id: organisationId } = await send('/organisations', { name: 'Harbour Logistics' });
		const { id: contactId } = await send('/contacts', { firstName: 'Ann', lastName: 'Anders', organisationId });
		const { id: above } = await send('/faq/categories', { name: 'Printers' });
		const { id: categoryId } = await send('/faq/categories', { name: 'Toner', parentId: above });

		const { id: dark } = await send('/tickets', { title: 'Screen', queueId, body: 'It stays dark.' });
		await send('/faq/articles', { categoryId, title: 'Screens', body: 'Ask us.' });
		await makeAPlace('Shed');
		await send('/changes', { title: 'Shed' });

		for (let i = 1; i <= 12; i += 1) {
			const name = 'Printer ' + String(i).padStart(2, '0');

			await send('/tickets', { title: name, queueId, body: 'It jams.', contactId });
			await send('/faq/articles', { categoryId, title: name, body: 'Open the tray.' });
			await makeAPlace(name);
			await send('/changes', { title: name, requestedAt: '2031-03-04T08:00:00Z' });
		}

		const change = (id, body) => api('/tickets/' + id, { method: 'PUT', body: JSON.stringify(body) });
		const { id: taken } = await send('/tickets', { title: 'Printer 13', queueId, body: 'Somebody is at it.' });

		await change(taken, { locked: true });
		await change(dark, { title: 'Screen dark' });`)

	saved := p.takeDownloads()

	for _, list := range []struct {
		place, card, search, sort, newest, called string
		headings, line                            []string
	}{
		{
			"tickets", "#ticket-list-card", `#form-ticket-narrow [name="q"]`, "title", `['/tickets', 'title', 'updatedAt']`, "Ticket overview",
			[]string{"Prio", "Unread articles", "Watched", "Ticket#", "Title", "State", "Lock", "Team", "Responsible", "Owner",
				"Organisation", "Changed", "Age"},
			[]string{"3 normal", "", "", "Ticket#{number}", "Printer 12", "new", "free", "Service Desk › Monitoring", "", "",
				"Harbour Logistics, Ann Anders", "{moment}", "{age}"},
		},
		{
			"assets", "#asset-list-card", assetSearch, "name", `['/cmdb/items', 'name', 'changedAt']`, "Asset overview",
			[]string{"A#", "Name", "Deployment state", "Incident state", "Class", "Changed", "Changed by"},
			[]string{"A#{number}", "Printer 12", "Expired", "Incident", "Location", "{moment}", "System Administrator"},
		},
		{
			"faq", "#faq-list-card", faqSearch, "title", `['/faq/articles', 'title', 'updatedAt']`, "FAQ overview",
			[]string{"FAQ#", "Title", "Language", "Who may read it", "Category", "Changed", "Changed by"},
			[]string{"FAQ#{number}", "Printer 12", "every language", "the staff alone", "Printers › Toner", "{moment}", "System Administrator"},
		},
		{
			"changes", "#change-list-card", changeSearch, "title", `['/changes', 'title', 'changedAt']`, "Change overview",
			[]string{"Change#", "Title", "State", "Priority", "Planned from", "Planned until", "Manager", "Builder", "Work orders",
				"Requested for", "Changed"},
			[]string{"Change#{number}", "Printer 12", "requested", "3 normal", "", "", "", "", "0", "2031-03-04 09:00", "{moment}"},
		},
	} {
		heading := list.card + ` th[data-sort="` + list.sort + `"] .sort-toggle`

		p.run("open the "+list.place, p.openScreen(list.place))
		p.waitShown(list.card)

		if list.place == "tickets" {
			p.run("the free ones", p.chooseOption(`#form-ticket-narrow [name="only"]`, "locked=false"))
		}

		p.submitSearch(list.search, "Printer")
		p.waitForText(list.card+" .pager-range", "1–12 of 12")
		p.run("ten a page", p.chooseOption(list.card+" .pager-size", "10"))
		p.run("the last by its name first", p.click(heading), p.click(heading))
		p.waitForText(list.card+" .pager-range", "1–10 of 12")
		p.run("save it", p.click(list.card+" [data-csv]"))

		name, content := saved.next(".csv")
		lines := separated(t, content)

		var last struct{ Today, Number, Moment, Age string }

		p.awaitJSON(`(async () => {
			`+inAFile+`
			const [path, named, changed] = `+list.newest+`;
			const it = (await api(path + '?q=Printer%2012')).items.find((one) => one[named] === 'Printer 12');

			return { Today: todayISO(), Number: it.number, Moment: inAFile(it[changed]), Age: it.createdAt ? fmtAge(it.createdAt) : '' };
		})()`, &last)

		if want := list.called + "-" + last.Today + ".csv"; name != want {
			t.Errorf("the file of the %s is called %q, want %q", list.place, name, want)
		}

		if !slices.Equal(lines[0], list.headings) {
			t.Errorf("the %s are saved under %q, want %q", list.place, lines[0], list.headings)
		}

		var names, want []string

		for i, line := range lines[1:] {
			names = append(names, line[slices.Index(list.line, "Printer 12")])
			want = append(want, fmt.Sprintf("Printer %02d", 12-i))
		}

		if len(names) != 12 || !slices.Equal(names, want) {
			t.Errorf("the file of the %s holds %q, want the twelve printers, the last first", list.place, names)
		}

		says := strings.NewReplacer("{number}", last.Number, "{moment}", last.Moment, "{age}", last.Age)
		if line := strings.Split(says.Replace(strings.Join(list.line, "|")), "|"); !slices.Equal(lines[1], line) {
			t.Errorf("the file of the %s says %q, want %q", list.place, lines[1], line)
		}
	}

	const shown = `[...document.querySelectorAll('#table-tickets tbody tr')].map((row) => $('[data-label="Title"]', row).textContent.trim())`

	// Its own order again rather than the one put into it above, which holds until another is asked for.
	p.goToAddress("tickets?sort=created")
	p.waitForText("#ticket-list-card .pager-range", "1–10 of 14")

	var opened []string

	p.evalJSON(`JSON.stringify(`+shown+`)`, &opened)
	p.run("save the list as it opens", p.click("#ticket-list-card [data-csv]"))

	_, content := saved.next(".csv")

	var titles, want []string

	for _, line := range separated(t, content)[1:] {
		titles = append(titles, line[4])
	}

	for i := 13; i > 0; i-- {
		want = append(want, fmt.Sprintf("Printer %02d", i))
	}

	want = append(want, "Screen dark")

	if !slices.Equal(titles, want) || !slices.Equal(opened, want[:10]) {
		t.Errorf("a list nobody put into an order shows %q and is saved as %q, want the newest first and the one changed last where it was: %q",
			opened, titles, want)
	}

	var read string

	p.awaitJSON(`(async () => {
		const { api: own } = window;
		const asked = [];

		// A record written between the first page and the second moves every other by one place.
		window.api = async (path) => {
			asked.push(path);

			const query = new URLSearchParams(path.split('?')[1]);
			const from = (query.get('page') - 1) * query.get('limit');
			const moved = from ? 1 : 0;

			return { totalCount: 450 + moved, items: Array.from({ length: Math.min(query.get('limit'), 450 + moved - from) },
				(_, i) => ({ id: from + i + 1 - moved })) };
		};

		try {
			const ids = await everyRowFound($('#table-tickets'), '/tickets', new URLSearchParams('sort=number'), ({ id }) => id);

			return [ids.length, ids.every((id, i) => id === i + 1), asked.length, asked[1]].join(' | ');
		} finally {
			window.api = own;
		}
	})()`, &read)

	if want := "450 | true | 3 | /tickets?sort=number&limit=200&page=2"; read != want {
		t.Errorf("450 records are read for a file as %q, want %q", read, want)
	}

	var late string

	p.evalJSON(`JSON.stringify(saidInAFile(TICKET_CELLS.title({ title: 'Screen dark', escalated: true })))`, &late)

	if late != "Screen dark" {
		t.Errorf("a ticket that is overdue is called %q in a file, want its title alone", late)
	}
}

// The rows that are ticked leave as a file of their own, from the bar that deletes them where they may
// be deleted: whoever only reads the articles is offered nothing else. What some of the ticked rows take
// and others do not says how many it is for, and what none of them takes is not offered. Where the window
// narrows to a telephone the bar keeps what it offers on one line within it, and the rest waits behind its end.
func TestTickedRowsAreSavedAsAFileOfTheirOwn(t *testing.T) {
	t.Parallel()

	const bar = "#faq-list-card .bulk-bar.shown"

	offered := whatTheTickedAreFor("#faq-list-card")

	box := func(title string) string {
		return `(() => [...document.querySelectorAll('#table-faq tbody tr')].find((row) => row.textContent.includes('` + title + `')).querySelector('.row-pick'))()`
	}

	p := openAFiledFAQ(t)
	p.waitForText("#table-faq tbody", "Paper jams")

	saved := p.takeDownloads()

	tick := func(titles ...string) {
		for _, title := range titles {
			p.tickOf("#table-faq", title)
		}
	}

	tick("Paper jams", "Connecting to the VPN")
	p.waitEvaluates("what two ticked articles are for", offered, "2 selected | Bulk action | CSV export | Delete selected")
	p.run("save them", p.click(bar+` [data-for-ticked="csv"]`))

	name, content := saved.next(".csv")
	if !strings.HasPrefix(name, "FAQ overview-") {
		t.Errorf("the file of the ticked articles is called %q", name)
	}

	var titles []string
	for _, line := range separated(t, content) {
		titles = append(titles, line[1])
	}

	if want := []string{"Title", "Connecting to the VPN", "Paper jams"}; !slices.Equal(titles, want) {
		t.Errorf("the file of the ticked articles holds %q, want %q", titles, want)
	}

	p.run("one of them cannot be deleted", chromedp.Evaluate(`(() => {
		const box = `+box("Paper jams")+`;
		box.picks.path = '';
		refreshBulkBar(box.closest('table'));
	})()`, nil))
	p.waitEvaluates("what one of them takes", offered, "2 selected | Bulk action | CSV export | Delete selected (1)")

	const asked = `.confirm-card .minus`

	rather := func(not string) {
		p.run(not, p.click(bar+` [data-for-ticked="delete"]`), chromedp.WaitVisible(asked, chromedp.ByQuery))

		if of := p.text(asked); of != "FAQ#00000003 – Connecting to the VPN" {
			t.Errorf("asked to delete two articles of which one can be, the question is about %q", of)
		}

		p.run("rather not", p.click(`.confirm-actions button:not(.danger)`), chromedp.WaitNotPresent(asked, chromedp.ByQuery))
	}

	rather("delete them")
	tick("Connecting to the VPN")
	p.waitEvaluates("what the other takes", offered, "1 selected | Duplicate | Bulk action | CSV export")

	const within = `(() => {
		const bar = document.querySelector('` + bar + `');
		const { left, right } = bar.getBoundingClientRect();
		const stands = [...bar.querySelectorAll('button')].filter((button) => button.checkVisibility()).map((button) => button.getBoundingClientRect());

		return [stands.length, stands.every((at) => at.left >= left && at.right <= right), new Set(stands.map((at) => at.top)).size,
			bar.querySelector('.row-menu')?.textContent].join(' | ');
	})()`

	tick("Connecting to the VPN")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitEvaluates("what the bar holds there", within, "3 | true | 2 | CSV exportDelete selected (1)")
	tick("Paper jams")
	p.waitEvaluates("what it holds once one is ticked no more", within, "3 | true | 2 | Bulk actionCSV exportDelete selected")
	rather("delete it from there")
	p.run("a wide window", chromedp.EmulateViewport(1600, 900))

	p.becomeColleague("FAQ Reader", "Agent User")
	p.run("open the FAQ", p.openScreen("faq"))
	p.waitForText("#table-faq tbody", "Paper jams")
	tick("Toner smudges")
	p.waitEvaluates("what an article is for to somebody who reads it", offered, "1 selected | CSV export")
}
