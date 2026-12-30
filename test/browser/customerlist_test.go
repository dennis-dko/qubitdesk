//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

const (
	customerSearch     = `#form-customer-search [name="q"]`
	organisationFilter = `#form-organisation-filter [name="q"]`
	contactFilter      = `#form-contact-filter [name="q"]`
	onlyTheirs         = `#form-contact-filter .switch`
)

// theCustomers reads the customers' place: its address, and of the organisations and the contacts
// what stands over the list and who is in it.
const theCustomers = `(() => {
	const listed = (kind, column) => document.querySelector('#' + kind + '-card .list-said').textContent.trim() + ': '
		+ [...document.querySelectorAll('#table-' + kind + ' tbody [data-column="' + column + '"]')].map((cell) => cell.textContent).join(', ');

	return [location.hash, listed('organisation', 'name'), listed('contact', 'lastName')].join(' | ');
})()`

// tickOf ticks the row of a list that says some words, or unticks it, once nothing is on its way that would draw the list
// again: what is drawn again has no ticks.
func (p *page) tickOf(table, words string) {
	p.t.Helper()

	p.atRest()
	p.run("tick "+words, chromedp.Evaluate(`[...document.querySelectorAll('`+table+` tbody tr')]
		.find((row) => row.textContent.includes('`+words+`')).querySelector('.row-pick').click()`, nil))
}

// One search finds organisations and contacts: by the words they are called by, reached by and
// located by, a contact by its organisations as well. Each list says what it shows and how many that
// is, and is narrowed by a filter of its own beside it. All of that is in the address, so that a
// reload brings it back; what an address asks for that the place does not know is left out of it,
// and what the server refuses to look for is given up.
func TestOneSearchFindsTheCustomers(t *testing.T) {
	t.Parallel()

	const (
		everyOrganisation = "2 organisations: Harbour Logistics, Quay Works"
		everybody         = "#customers | " + everyOrganisation + " | 4 contacts: Administrator, Anders, Berg, Kim"
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	p.run("open the customers", p.openScreen("customers"))
	p.waitEvaluates("every customer there is", theCustomers, everybody)

	for _, words := range []struct{ typed, finds string }{
		{"quay", "#customers?q=quay | Search result · 2 organisations: Harbour Logistics, Quay Works | Search result · 2 contacts: Anders, Kim"},
		{"  quay   harbour ", "#customers?q=quay+++harbour | Search result · 1 organisation: Harbour Logistics | Search result · 1 contact: Anders"},
		{"ha*log", "#customers?q=ha*log | Search result · 1 organisation: Harbour Logistics | Search result · 2 contacts: Anders, Berg"},
		{"cranes", "#customers?q=cranes | Search result · 0 organisations:  | Search result · 1 contact: Anders"},
		{"k-100", "#customers?q=k-100 | Search result · 1 organisation: Harbour Logistics | Search result · 2 contacts: Anders, Berg"},
	} {
		p.submitSearch(customerSearch, words.typed)
		p.waitEvaluates("what is found by "+words.typed, theCustomers, words.finds)
	}

	p.waitEvaluates("what the browser's tab is called", "document.title", "Organisations: Search result – QubitDesk")

	p.searchFor(contactFilter, "quay")
	p.waitEvaluates("one of them", theCustomers,
		"#customers?q=k-100&contactFilter=quay | Search result · 1 organisation: Harbour Logistics | Search result · 1 contact: Anders")

	p.run("load the page again", chromedp.Reload())
	p.waitEvaluates("the same after a reload", theCustomers,
		"#customers?q=k-100&contactFilter=quay | Search result · 1 organisation: Harbour Logistics | Search result · 1 contact: Anders")

	if words, filter := p.value(customerSearch), p.value(contactFilter); words != "k-100" || filter != "quay" {
		t.Errorf("after a reload the search holds %q and the contacts' filter %q", words, filter)
	}

	p.run("empty the box", chromedp.Focus(customerSearch, chromedp.ByQuery), chromedp.Evaluate(`(() => {
		const box = document.activeElement;
		box.value = '';
		box.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, nil))
	p.waitEvaluates("every organisation again, and the contacts by their filter", theCustomers,
		"#customers?contactFilter=quay | "+everyOrganisation+" | 2 contacts: Anders, Kim")
	p.waitEvaluates("the tab of what nobody searched", "document.title", "Organisations – QubitDesk")

	p.goToAddress("customers?q=quay&owner=me&coupled=perhaps&organisationFilter=works")
	p.waitEvaluates("an address that asks for something else too", theCustomers,
		"#customers?q=quay&organisationFilter=works | Search result · 1 organisation: Quay Works | Search result · 2 contacts: Anders, Kim")

	// Both lists are refused, and which of them is answered first is not said: held to the contacts,
	// whose request names the words by another field.
	p.holdTheAnswerTo("/organisations?")
	p.goToAddress("customers?q=a+b+c+d+e+f+g+h+i+j+k&coupled=true")
	p.awaitTheHeldAnswer()
	p.atRest()
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Invalid field(s): Search")
	p.waitEvaluates("more words than are looked for", theCustomers, everybody)

	if words := p.value(customerSearch); words != "" {
		t.Errorf("words that are not looked for stay in the search: %q", words)
	}
}

// The contacts can be made to follow the organisations over them: those of every organisation listed
// there, and once some of these are ticked, theirs alone. The search and the organisations' filter then
// go by the organisations, and the contacts' own filter narrows whoever is left. A tick asks for the
// contacts alone, and an answer to the ticks before it is not drawn over theirs.
func TestTheContactsFollowTheOrganisations(t *testing.T) {
	t.Parallel()

	const (
		both  = "2 organisations: Harbour Logistics, Quay Works"
		clear = `.bulk-bar[data-for="table-organisation"] .bulk-clear`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	p.run("open the customers", p.openScreen("customers"))
	p.waitForText("#contact-card .list-said", "4 contacts")
	p.tickOf("#table-organisation", "Quay Works")
	p.atRest()
	p.waitEvaluates("a tick while the contacts are everybody's", theCustomers,
		"#customers | "+both+" | 4 contacts: Administrator, Anders, Berg, Kim")

	p.run("only theirs", p.click(onlyTheirs))
	p.waitEvaluates("the contacts of the one that is ticked", theCustomers,
		"#customers?coupled=true | "+both+" | At the organisations ticked · 2 contacts: Anders, Kim")

	p.recordWhatIsAsked()
	p.tickOf("#table-organisation", "Harbour Logistics")
	p.waitEvaluates("those of both", theCustomers,
		"#customers?coupled=true | "+both+" | At the organisations ticked · 3 contacts: Anders, Berg, Kim")
	p.atRest()

	if asked := p.whatWasAsked(); len(asked) != 1 || !strings.Contains(asked[0].URL, "/contacts?") {
		t.Errorf("ticking an organisation asked for %v, want its contacts once and nothing else", asked)
	}

	p.run("tick none", p.click(clear))
	p.waitEvaluates("those of every one listed", theCustomers,
		"#customers?coupled=true | "+both+" | At these organisations · 3 contacts: Anders, Berg, Kim")

	p.holdTheAnswerTo("/contacts?organisation=2")
	p.tickOf("#table-organisation", "Quay Works")
	p.awaitTheHeldRequest()
	p.tickOf("#table-organisation", "Quay Works")
	p.tickOf("#table-organisation", "Harbour Logistics")
	p.waitForText("#contact-card .list-said", "At the organisations ticked · 2 contacts")
	p.answerTheHeldRequest()
	p.waitEvaluates("those of the one ticked last", theCustomers,
		"#customers?coupled=true | "+both+" | At the organisations ticked · 2 contacts: Anders, Berg")

	p.submitSearch(customerSearch, "05017")
	p.waitEvaluates("the contacts of an organisation found by what is not said of them", theCustomers,
		"#customers?q=05017&coupled=true | Search result · 1 organisation: Harbour Logistics | At these organisations · 2 contacts: Anders, Berg")

	p.tickOf("#table-organisation", "Harbour Logistics")
	p.waitForText("#contact-card .list-said", "At the organisations ticked")
	p.submitSearch(customerSearch, "works")
	p.waitEvaluates("a search, which unticks them", theCustomers,
		"#customers?q=works&coupled=true | Search result · 1 organisation: Quay Works | At these organisations · 2 contacts: Anders, Kim")

	p.searchFor(organisationFilter, "nobody")
	p.waitEvaluates("a filter that leaves no organisation", theCustomers,
		"#customers?q=works&coupled=true&organisationFilter=nobody | Search result · 0 organisations:  | At these organisations · 0 contacts: ")
	p.searchFor(organisationFilter, "quay")
	p.searchFor(contactFilter, "kim")
	p.waitEvaluates("a filter for either", theCustomers,
		"#customers?q=works&coupled=true&organisationFilter=quay&contactFilter=kim | Search result · 1 organisation: Quay Works | At these organisations · 1 contact: Kim")

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.tap(onlyTheirs)
	p.waitEvaluates("everybody the search finds again", theCustomers,
		"#customers?q=works&organisationFilter=quay&contactFilter=kim | Search result · 1 organisation: Quay Works | Search result · 1 contact: Kim")
	p.tap(onlyTheirs)
	p.waitForText("#contact-card .list-said", "At these organisations · 1 contact")
	p.tap(`#table-organisation tbody .pick-hit`)
	p.waitForText("#contact-card .list-said", "At the organisations ticked · 1 contact")
	p.run("a wide window", chromedp.EmulateViewport(1600, 900))

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("what the lists hold for whoever signs in next", `[customersInTheAddress(), $('`+customerSearch+`').value, $('`+organisationFilter+`').value,
		$('`+contactFilter+`').value, $('#form-contact-filter').elements.coupled.checked, $('#contact-card .list-said').textContent.trim(),
		$('#table-contact tbody').rows.length].join('|')`, "||||false||0")
}

// The order either list is put into by its headings is in the address too, but for the one it opens in,
// and holds for the next search.
func TestTheOrderOfTheCustomersIsInTheirAddress(t *testing.T) {
	t.Parallel()

	heading := func(kind, column string) string {
		return `#table-` + kind + ` th[data-sort="` + column + `"] .sort-toggle`
	}

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	p.run("open the customers", p.openScreen("customers"))
	p.waitForText("#contact-card .list-said", "4 contacts")
	p.run("the names from the last letter on", p.click(heading("organisation", "name")))
	p.waitEvaluates("the last organisation first", theCustomers,
		"#customers?organisationSort=name&organisationOrder=desc | 2 organisations: Quay Works, Harbour Logistics | 4 contacts: Administrator, Anders, Berg, Kim")
	p.run("the contacts by their first names", p.click(heading("contact", "firstName")))
	p.waitEvaluates("whoever has none last", theCustomers, "#customers?organisationSort=name&organisationOrder=desc&contactSort=firstName"+
		" | 2 organisations: Quay Works, Harbour Logistics | 4 contacts: Anders, Berg, Administrator, Kim")

	p.run("load the page again", chromedp.Reload())
	p.waitEvaluates("the same after a reload", theCustomers, "#customers?organisationSort=name&organisationOrder=desc&contactSort=firstName"+
		" | 2 organisations: Quay Works, Harbour Logistics | 4 contacts: Anders, Berg, Administrator, Kim")

	p.run("the organisations as they open", p.click(heading("organisation", "name")))
	p.submitSearch(customerSearch, "quay")
	p.waitEvaluates("a search in the order chosen", theCustomers,
		"#customers?q=quay&contactSort=firstName | Search result · 2 organisations: Harbour Logistics, Quay Works | Search result · 2 contacts: Anders, Kim")

	p.goToAddress("customers?contactSort=shoes&contactOrder=desc")
	p.waitEvaluates("an order there is no heading for", theCustomers,
		"#customers | 2 organisations: Harbour Logistics, Quay Works | 4 contacts: Administrator, Anders, Berg, Kim")
}

// Either list is saved as a file, of whom it shows: the contacts of the organisations ticked, and those
// ticked themselves. Whoever only reads the customers ticks them for that alone.
func TestTheCustomersListedAreSavedAsAFile(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.becomeColleague("Customer Reader", "Agent User")

	saved := p.takeDownloads()
	next := func(called string) [][]string {
		t.Helper()

		name, content := saved.next(".csv")
		if !strings.HasPrefix(name, called+"-") {
			t.Errorf("the file is called %q, want it after %q", name, called)
		}

		return separated(t, content)
	}

	p.goToAddress("customers?coupled=true")
	p.waitForText("#contact-card .list-said", "At these organisations")
	p.tickOf("#table-organisation", "Harbour Logistics")
	p.waitForText("#contact-card .list-said", "At the organisations ticked · 2 contacts")
	p.waitEvaluates("what a ticked organisation is for", `[...document.querySelectorAll('.bulk-bar.shown [data-for-ticked]')]
		.filter((button) => button.checkVisibility()).map((button) => button.textContent).join()`, "CSV export")

	p.run("save those listed", p.click("#contact-card [data-csv]"))

	want := [][]string{
		{"First name", "Last name", "Email", "Organisation", "Customer portal", "Agent portal", "Phone", "Country", "City", "Street", "Validity"},
		{"Ann", "Anders", "ann@harbour.example", "Harbour Logistics", "", "", "+49 30 23125 001", "Germany", "Harbourtown", "Quay 2", "valid"},
		{"Bob", "Berg", "", "Harbour Logistics", "", "", "", "", "", "", "valid"},
	}
	if lines := next("Contacts overview"); !slices.EqualFunc(lines, want, slices.Equal) {
		t.Errorf("the contacts of the harbour are saved as %q, want %q", lines, want)
	}

	p.run("save the one ticked", p.click(`#organisation-card .bulk-bar.shown [data-for-ticked="csv"]`))

	want = [][]string{
		{"Customer no.", "Name", "Country", "City", "Street", "Validity"},
		{"K-100", "Harbour Logistics", "Germany", "Harbourtown", "Quay 1", "valid"},
	}
	if lines := next("Organisations overview"); !slices.EqualFunc(lines, want, slices.Equal) {
		t.Errorf("the organisation ticked is saved as %q, want %q", lines, want)
	}

	p.run("everybody again", p.click(onlyTheirs))
	p.waitForText("#contact-card .list-said", "contacts")
	p.searchFor(contactFilter, "colleague")
	p.waitForText("#contact-card .list-said", "1 contact")
	p.run("save an agent", p.click("#contact-card [data-csv]"))

	if lines := next("Contacts overview"); len(lines) != 2 || lines[1][5] != "yes" {
		t.Errorf("a contact who is an agent is saved as %q", lines)
	}
}

// The way out as a file stands at the end of a list's heading at every width: the list's filter goes to a
// line of its own first, and what the heading says of the list breaks before either gives way.
func TestTheWayToAFileStaysBesideItsHeading(t *testing.T) {
	t.Parallel()

	const heads = `(() => [...document.querySelectorAll('.view:not([hidden]) .card-head:has(> .list-narrow)')].map((head) => {
		const [title, filter, file] = ['h2', '.list-narrow', '[data-csv]'].map((part) => head.querySelector(part).getBoundingClientRect());
		const within = head.getBoundingClientRect();
		const beside = file.top < title.bottom && file.bottom > title.top && file.left >= title.right && Math.abs(file.right - within.right) < 1;
		const apart = filter.right <= file.left + 1 ? filter.left >= title.right : filter.top >= file.bottom;

		return beside && apart ? '' : head.closest('.card').id + ' at ' + innerWidth + ': the heading ' + JSON.stringify(title) + ', the filter '
			+ JSON.stringify(filter) + ', the file ' + JSON.stringify(file);
	}).filter(Boolean).join('\n'))()`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)

	for _, language := range []string{"en", "de"} {
		p.chooseLanguage(language)

		for _, address := range []string{"tickets?text=quay+harbour&unfinished=true", "customers?q=quay&coupled=true"} {
			p.run("a wide window", chromedp.EmulateViewport(1600, 900))
			p.goToAddress(address)
			p.waitShown(`.view:not([hidden]) .card-head:has(> .list-narrow)`)
			p.atRest()

			for _, width := range []int64{360, 480, 641, 760, 901, 1000, 1024, 1100, 1200, 1280, 1366, 1600} {
				p.run(fmt.Sprintf("%d pixels", width), chromedp.EmulateViewport(width, 900))
				p.drawn()

				var wrong string

				p.evalJSON(`JSON.stringify(`+heads+`)`, &wrong)

				if wrong != "" {
					t.Errorf("in %s: %s", language, wrong)
				}
			}
		}
	}
}
