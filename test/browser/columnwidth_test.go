//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// columnWidth is how wide a column of a table stands, against the measure its
// longest value asks for.
type columnWidth struct {
	Width  float64 `json:"width"`
	Wanted float64 `json:"wanted"`
	Value  string  `json:"value"`
}

// measureColumn reads the width of the column whose cells hold value, in the
// first table matching selector, and the width that value asks for: its length
// in the table's own characters, up to a readable measure of 32. Two frames
// after it is asked, because whether a table claims the room is decided when the
// box it scrolls in is laid out, which a table just shown has not been yet.
const measureColumn = `async (selector, value) => {
	await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
	const table = document.querySelector(selector);
	const cell = [...table.querySelectorAll('tbody td')].find((td) => td.textContent.trim() === value);
	const probe = document.createElement('span');
	probe.style.width = '1ch';
	probe.style.display = 'inline-block';
	cell.append(probe);
	const ch = probe.getBoundingClientRect().width;
	probe.remove();
	return { width: cell.getBoundingClientRect().width, wanted: Math.min(value.length, 32) * ch, value };
}`

// TestAColumnOfTextKeepsTheRoomItsWordsNeed holds a table's columns to the values
// they hold, as the maintainer asked on 2026-12-02: the check of a file of roles
// squeezed each role's description to its longest word, because twenty columns
// of yes and no beside it made the table wider than its window and every column
// fell back to its narrowest - and he asked for every table to size its columns
// by what they hold.
func TestAColumnOfTextKeepsTheRoomItsWordsNeed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	const description = "Reads the tickets of the queues it was given and answers them, and nothing else at all"

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "reviewer", Description: description, Granted: []string{"tickets:read"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	const card = `#view-roles .card:has(input[type="file"])`

	p.run("check the roles", p.openScreen("roles"),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitShown(card + " .import-overlay")
	p.waitForText(card+" .import-overlay table.import-preview tbody", "reviewer")

	var got columnWidth

	p.awaitJSON(`(`+measureColumn+`)('`+card+` .import-overlay table.import-preview', '`+description+`')`, &got)

	if got.Width < got.Wanted*0.9 {
		t.Errorf("the check stands the description in %.0f pixels, where its words ask for %.0f", got.Width, got.Wanted)
	}
}

// TestATableOnATelephoneGivesItsTextRoom holds the same of a screen's own table
// on a telephone, where every table is wider than the window.
func TestATableOnATelephoneGivesItsTextRoom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const description = "What the printers on every floor ask for, and what to do when they keep asking"

	var made bool

	p.awaitJSON(`(async () => {
		await api('/faq/categories', { method: 'POST', body: JSON.stringify({
			name: 'Printers', description: '`+description+`' }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the FAQ's categories", chromedp.Evaluate(`switchView('faqsetup')`, nil))
	p.waitForText("#table-faq-category tbody", "Printers")

	var got columnWidth

	p.awaitJSON(`(`+measureColumn+`)('#table-faq-category', '`+description+`')`, &got)

	if got.Width < got.Wanted*0.9 {
		t.Errorf("the knowledge base stands a category's description in %.0f pixels, where its words ask for %.0f", got.Width, got.Wanted)
	}
}

// TestATitleThatOpensItsRecordHasTheRoomOfItsWords holds the same of a title
// pressed to open what it names, in a window too narrow for its list: a knowledge
// base article's was a button, and a cell holding a control claimed nothing, so the
// title stood a word to a line. Each of its lines starts where the first does, as
// every other title's: a button centres its words.
func TestATitleThatOpensItsRecordHasTheRoomOfItsWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const title = "What to do when the printer on the second floor keeps asking for a toner it already has"

	var made bool

	p.awaitJSON(`(async () => {
		const printers = await api('/faq/categories', { method: 'POST', body: JSON.stringify({ name: 'Printers' }) });
		await api('/faq/articles', { method: 'POST', body: JSON.stringify({
			categoryId: printers.id, title: '`+title+`', body: 'Take the toner out and put it back.', visibility: 'internal' }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("a small window", chromedp.EmulateViewport(700, 844))
	p.run("open the knowledge base", chromedp.Evaluate(`switchView('faq')`, nil))
	p.waitForText("#table-faq tbody", "second floor")

	var got columnWidth

	p.awaitJSON(`(`+measureColumn+`)('#table-faq', '`+title+`')`, &got)

	if got.Width < got.Wanted*0.9 {
		t.Errorf("the knowledge base stands an article's title in %.0f pixels, where its words ask for %.0f", got.Width, got.Wanted)
	}

	var starts []int

	p.evalJSON(`JSON.stringify((() => {
		const words = document.createRange();
		words.selectNodeContents([...document.querySelectorAll('#table-faq td a')].find((title) => title.textContent.includes('second floor')));
		return [...words.getClientRects()].map((line) => Math.round(line.left));
	})())`, &starts)

	if len(starts) < 2 || slices.Min(starts) != slices.Max(starts) {
		t.Errorf("the lines of an article's title start at %v, want several, each where the first does", starts)
	}
}

// TestACellOfTwoLinesHasTheRoomOfTheLongerOne holds a column whose cells say one
// thing under another - the person a ticket is for, under their organisation - to
// the longer of the two lines. Read as one text the two asked for twice the room
// either needs, and pushed the columns after them past the edge.
func TestACellOfTwoLinesHasTheRoomOfTheLongerOne(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const harbour = await send('/organisations', { name: 'Harbour Logistics' });
		const contact = await send('/contacts', { firstName: 'Bernadette', lastName: 'Ahrens', organisationId: harbour.id });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.', contactId: contact.id });`)

	// A window too narrow for the list, which is what makes a column claim room.
	p.run("open the tickets", chromedp.EmulateViewport(1280, 900), p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Bernadette Ahrens")

	var got struct {
		Claiming            bool
		Cell, First, Second float64
	}

	p.awaitJSON(`(async () => {
		await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

		const cell = document.querySelector('#table-tickets td[data-column="organisation"]');
		const wide = (node) => {
			const words = document.createRange();
			words.selectNodeContents(node);
			return words.getBoundingClientRect().width;
		};

		return {
			Claiming: document.querySelector('#table-tickets').classList.contains('claiming'),
			Cell: cell.getBoundingClientRect().width, First: wide(cell.firstChild), Second: wide(cell.querySelector('.under')),
		};
	})()`, &got)

	if !got.Claiming {
		t.Fatal("the list fits its box in this window, so nothing in it claims room and this case measures nothing")
	}

	if longer := max(got.First, got.Second); got.Cell < longer || got.Cell > 1.5*longer {
		t.Errorf("a cell saying one thing under another stands %.0f pixels wide, over lines of %.0f and %.0f",
			got.Cell, got.First, got.Second)
	}
}

// TestAValueThatClaimsItsLengthStandsOnOneLine holds the room a column claims to its longest
// value and the padding around it. Claimed without the padding, a telephone number folded in a
// list that was scrolled sideways anyway.
func TestAValueThatClaimsItsLengthStandsOnOneLine(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/contacts', { firstName: 'Bernadette', lastName: 'Ahrens', email: 'bernadette.ahrens@harbour.example',
		phone: '+49 30 23125 101', street: 'Kaistraße 21', city: 'Musterhafen', country: 'Deutschland' });`)

	p.run("open the contacts", chromedp.EmulateViewport(1000, 900), p.openScreen("customers"))
	p.waitForText("#table-contact tbody", "23125")
	p.waitEvaluates("whether the list claims the room its values ask for",
		`String(document.querySelector('#table-contact').classList.contains('claiming'))`, "true")
	p.waitEvaluates("how many lines the telephone number takes", `(() => {
		const words = document.createRange();
		words.selectNodeContents([...document.querySelectorAll('#table-contact tbody td')].find((cell) => cell.textContent.includes('23125')));
		return String(new Set([...words.getClientRects()].map((line) => Math.round(line.top))).size);
	})()`, "1")
}

// TestAWordLongerThanItsColumnLeavesTheListAsWideAsItWas holds a list to the width it has
// without one. A column is no narrower than its longest word, so a title that is an address
// pushed every column after it past the edge, and the other titles lost the room their words
// ask for - in the ticket list, and in the knowledge base.
func TestAWordLongerThanItsColumnLeavesTheListAsWideAsItWas(t *testing.T) {
	t.Parallel()

	const ordinary = "What to do when the printer on the second floor keeps asking for a toner it already has"

	address := "https://intranet.example.com/" + strings.Repeat("reporting", 20)

	for _, list := range []struct {
		screen, table, make string
		width               int64
	}{
		{"tickets", "#table-tickets", `const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
			await send('/tickets', { title, queueId: desk.id, body: 'It keeps asking.' });`, 1280},
		{"faq", "#table-faq", `const misc = (await api('/faq/categories')).items[0];
			await send('/faq/articles', { categoryId: misc.id, title, body: 'Take it out and put it back.', visibility: 'internal' });`, 700},
	} {
		t.Run(list.screen, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.readyAdmin()
			p.run("a window its list is too wide for", chromedp.EmulateViewport(list.width, 844))

			measured := func(title string) (seen struct{ Box, List, Ordinary, Over float64 }) {
				p.makeThroughTheAPI(fmt.Sprintf("const title = '%s'; %s", title, list.make))
				p.run("open the list", chromedp.Evaluate(fmt.Sprintf("switchView('%s')", list.screen), nil))
				p.waitForText(list.table+" tbody", title)
				p.awaitJSON(fmt.Sprintf(`(async () => {
					await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

					const table = document.querySelector('%s');
					const cellOf = (said) => [...table.querySelectorAll('tbody td')].find((cell) => cell.textContent.trim() === said);
					const words = document.createRange();
					const cell = cellOf('%s');
					words.selectNodeContents(cell);

					return { Box: table.parentElement.clientWidth, List: table.parentElement.scrollWidth,
						Ordinary: cellOf('%s').getBoundingClientRect().width,
						Over: words.getBoundingClientRect().right - cell.getBoundingClientRect().right };
				})()`, list.table, title, ordinary), &seen)

				return seen
			}

			before, after := measured(ordinary), measured(address)

			if before.List <= before.Box {
				t.Fatalf("the list takes %.0f of its box's %.0f pixels, so nothing in it claims room and this case measures nothing", before.List, before.Box)
			}

			// A few pixels are the other record's own number, whose digits are not all as wide.
			if after.List > before.List+10 || after.Ordinary < before.Ordinary-1 || after.Over > 0 {
				t.Errorf("with a title of one word of %d letters the list takes %.0f pixels after %.0f, and an ordinary title %.0f after %.0f; "+
					"the word ends %.0f pixels past its cell", len(address), after.List, before.List, after.Ordinary, before.Ordinary, after.Over)
			}
		})
	}
}
