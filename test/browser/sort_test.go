//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A heading of a data column sorts the table by that column, once ascending,
// once descending, and the third press gives the table back its own order.
func TestATableSortsByTheHeadingPressed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	// Three tokens whose names, expiry days and order of creation disagree.
	var made int

	p.awaitJSON(`(async () => {
		for (const [name, expiresInDays] of [['Kiwi', 10], ['apple', 40], ['Banana', 25]]) {
			await api('/me/tokens', { method: 'POST', body: JSON.stringify({ name, expiresInDays }) });
		}
		await loadTokens();
		return document.querySelectorAll('#table-tokens tbody tr').length;
	})()`, &made)

	if made != 3 {
		t.Fatalf("the token list holds %d rows after three were made", made)
	}

	p.run("open the tokens", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#table-tokens", chromedp.ByID))

	const names = `JSON.stringify([...document.querySelectorAll('#table-tokens tbody tr')]
		.map((row) => cellsOf(row)[0].textContent.trim().split(/\s/)[0]).join(','))`

	order := func() string {
		var out string

		p.evalJSON(names, &out)

		return out
	}

	heading := func(label string) string {
		return `#table-tokens thead th.sortable:nth-of-type(` + label + `) .sort-toggle`
	}

	original := order()

	// The label is the second heading after the tick box's column.
	byLabel := heading("2")

	p.run("sort by label", p.click(byLabel))
	p.waitEvaluates("ascending by label", names, `"apple,Banana,Kiwi"`)

	if got := p.attr(`#table-tokens thead th.sortable:nth-of-type(2)`, "aria-sort"); got != "ascending" {
		t.Errorf("the label heading says aria-sort=%q while sorted ascending", got)
	}

	if label := p.attr(byLabel, "aria-label"); label != "Sort by Label" {
		t.Errorf("the label heading's button is called %q, want Sort by Label", label)
	}

	p.run("sort by label the other way", p.click(byLabel))
	p.waitEvaluates("descending by label", names, `"Kiwi,Banana,apple"`)

	p.run("back to the list's own order", p.click(byLabel))

	if got := order(); got != original {
		t.Errorf("the third press left the order %q, want the list's own %q", got, original)
	}

	if got := p.attr(`#table-tokens thead th.sortable:nth-of-type(2)`, "aria-sort"); got != "" {
		t.Errorf("unsorted, the label heading still says aria-sort=%q", got)
	}

	// The expiry sorts by its day, after the label, the prefix and the day made.
	p.run("sort by expiry", p.click(heading("5")))
	p.waitEvaluates("ascending by expiry", names, `"Kiwi,Banana,apple"`)

	// Days sort as days, in the reader's convention: as text, 12/01/2025 would
	// follow 02/10/2026. Asked of the keys directly, because the tokens' days are
	// counted from today and fall either side of a new year only some of the time.
	const daysSorted = `(() => {
		const texts = ['2026-02-10', '2025-12-01', '2026-01-15'].map(fmtDate);
		const { keyOf, compare } = sortKeys(texts);
		return JSON.stringify(texts.map((text) => ({ text, key: keyOf(text) }))
			.sort((a, b) => compare(a.key, b.key)).map((entry) => entry.text).join(' | '));
	})()`

	var days string

	p.evalJSON(daysSorted, &days)

	if days != "12/01/2025 | 01/15/2026 | 02/10/2026" {
		t.Errorf("days sorted as %q", days)
	}

	// Figures sort as figures, signed and in the reader's own conventions, and a
	// dash comes last whichever way.
	var figures string

	p.evalJSON(`(() => {
		const texts = ['+0.25', '-4.00', '–', '10.00', '0.00'];
		const { keyOf, compare } = sortKeys(texts);
		return JSON.stringify(texts.map((text) => ({ text, key: keyOf(text) }))
			.sort((a, b) => (a.key === null) - (b.key === null) || (a.key === null ? 0 : compare(a.key, b.key)))
			.map((entry) => entry.text).join(' | '));
	})()`, &figures)

	if figures != "-4.00 | 0.00 | +0.25 | 10.00 | –" {
		t.Errorf("signed figures sorted as %q", figures)
	}

	// File sizes sort by what they weigh, whichever unit each is written in: as
	// text, a backup of 900 kB came after one of 12 MB.
	const sizesSorted = `(() => {
		const texts = [900 * 1024, 12 * 1024 * 1024, 150 * 1024, 1.5 * 1024 * 1024].map(fmtFileSize);
		const { keyOf, compare } = sortKeys(texts);
		return JSON.stringify(texts.map((text) => ({ text, key: keyOf(text) }))
			.sort((a, b) => compare(a.key, b.key)).map((entry) => entry.text).join(' | '));
	})()`

	var sizes string

	p.evalJSON(sizesSorted, &sizes)

	if sizes != "150 kB | 900 kB | 1.5 MB | 12 MB" {
		t.Errorf("file sizes sorted as %q", sizes)
	}

	p.chooseLanguage("de")

	p.evalJSON(sizesSorted, &sizes)

	if sizes != "150 kB | 900 kB | 1,5 MB | 12 MB" {
		t.Errorf("German file sizes sorted as %q", sizes)
	}

	p.evalJSON(daysSorted, &days)

	if days != "01.12.2025 | 15.01.2026 | 10.02.2026" {
		t.Errorf("German days sorted as %q", days)
	}

	var german string

	p.evalJSON(`(() => {
		const texts = ['1.234,50', '999,00', '12,00'];
		const { keyOf, compare } = sortKeys(texts);
		return JSON.stringify(texts.map((text) => ({ text, key: keyOf(text) }))
			.sort((a, b) => compare(a.key, b.key)).map((entry) => entry.text).join(' | '));
	})()`, &german)

	if german != "12,00 | 999,00 | 1.234,50" {
		t.Errorf("German figures sorted as %q", german)
	}
}

// The change log sorts on the server, so "oldest first" is the oldest of every
// page rather than of the page on screen.
func TestTheChangeLogSortsByTheMomentAcrossPages(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Twenty-six roles, each a change of its own, so that the oldest of them is
	// not on the first page of ten while the newest are first.
	var total int

	p.awaitJSON(`(async () => {
		for (let i = 0; i < 26; i++) {
			await api('/roles', { method: 'POST', body: JSON.stringify({
				name: 'seeded-' + String(i).padStart(2, '0'), description: 'Reads the tickets',
				permissions: ['tickets:read'],
			}) });
		}
		await loadAdminChanges();
		return (await api('/admin/changes?limit=1')).totalCount;
	})()`, &total)

	if total < 26 {
		t.Fatalf("the log counts %d changes after twenty-six were made", total)
	}

	const (
		nav    = `#changes-card .pager`
		byWhen = `#table-changes thead th[data-sort="at"] .sort-toggle`
		body   = `#table-changes tbody`
		first  = `#table-changes tbody tr:first-child`
	)

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="logs"]`),
		chromedp.WaitVisible("#changes-card", chromedp.ByID))
	p.waitShown(nav)
	p.run("show ten a page", p.chooseOption(nav+` select.pager-size`, "10"))
	p.waitForText(first, "seeded-25")

	if got := p.text(body); strings.Contains(got, "seeded-00") {
		t.Fatalf("newest first, the first page already holds the oldest role: %q", truncateText(got, 200))
	}

	p.run("sort by when", p.click(byWhen))
	p.waitForTextWithin(body, "seeded-00", waitPatience)

	if got := p.attr(`#table-changes thead th[data-sort="at"]`, "aria-sort"); got != "ascending" {
		t.Errorf("the heading of the moment says aria-sort=%q while sorted ascending", got)
	}

	p.run("the other way", p.click(byWhen))
	p.waitForTextWithin(first, "seeded-25", waitPatience)

	// A column the server cannot sort by offers no button.
	if got := p.count(`#table-changes thead th:not([data-sort]) .sort-toggle`); got != 0 {
		t.Errorf("%d headings offer to sort a list the server cannot sort by them", got)
	}
}

// The arrow of a heading stands right behind its last word, whether its column is wide, just
// holds the word or has it folded over two lines: at the end of a wide column it read as the next
// heading's. It stays within its column, because at the end of a list it would make the list wider
// than its card, and a press on it is one on the heading: it lay over the button that sorts.
func TestTheArrowOfAHeadingStandsBehindItsLastWord(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	const away = `[...document.querySelectorAll('.view:not([hidden]) th.sortable')].filter((th) => th.checkVisibility()).map((th) => {
		const word = document.createRange();
		word.selectNodeContents(th.firstChild);
		const last = [...word.getClientRects()].at(-1);
		const drawn = getComputedStyle(th, '::after');
		const box = th.getBoundingClientRect();
		const [x, y] = ['left', 'top'].map((side) => box[side] + parseFloat(drawn[side]) + parseFloat(drawn['margin-' + side]));
		const [left, top, over] = [x - last.right, y - last.top, x + parseFloat(drawn.width) - box.right].map(Math.round);
		const pressed = document.elementFromPoint(x + parseFloat(drawn.width) / 2, y + parseFloat(drawn.height) / 2);
		if (pressed?.matches('.sort-toggle')) window.arrowsPressed = (window.arrowsPressed ?? 0) + 1;

		return left >= 0 && left <= 6 && Math.abs(top) <= 6 && over <= 0 && pressed !== th ? ''
			: [th.firstChild.data.trim(), left, top, over, pressed === th ? 'takes the press' : ''].join(' ');
	}).filter(Boolean).join(' | ')`

	for _, width := range []int64{1920, 1000, 700} {
		p.run("a window", chromedp.EmulateViewport(width, 900))

		for _, view := range []string{"customers", "tickets"} {
			p.goToAddress(view)
			p.waitShown(".view:not([hidden]) th.sortable")
			p.drawn()

			var wrong string

			if p.run("where the arrows stand", chromedp.Evaluate(away, &wrong)); wrong != "" {
				t.Errorf("in a window %d pixels wide these headings of the %s have their arrow elsewhere than at their last word, "+
					"past their column or in the way of a press: %s", width, view, wrong)
			}
		}
	}

	var pressed int

	if p.evalJSON(`JSON.stringify(window.arrowsPressed ?? 0)`, &pressed); pressed < 30 {
		t.Errorf("only %d arrows were in sight to be pressed", pressed)
	}
}
