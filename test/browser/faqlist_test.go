//go:build browser

package browser

import (
	"slices"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// aFiledFAQ files four articles under three categories beside the one that ships, one of them
// below another: one says nothing of itself but what it has to, and the last is no longer offered.
const aFiledFAQ = `
	const printers = await send('/faq/categories', { name: 'Printers' });
	const toner = await send('/faq/categories', { name: 'Toner', parentId: printers.id, icon: { name: 'inbox', tone: 'blue' } });
	const network = await send('/faq/categories', { name: 'Network' });
	const write = (at, title, said) => send('/faq/articles', { categoryId: at.id, title, body: 'Ask us.', ...said });
	await write(printers, 'Paper jams', { body: 'Open the tray.' });
	await write(toner, 'Toner smudges', { keywords: 'cartridge', visibility: 'external', language: 'de' });
	await write(network, 'Connecting to the VPN', { visibility: 'public', language: 'en' });
	await write(toner, 'Old toner', { validity: 'invalid' });
`

const (
	// faqSearch is the box over the articles that looks for words.
	faqSearch = `#form-faq-search [name="q"]`

	faqPicks = "#faq-picks"
)

// besideTheArticles is what stands beside the list to be picked, with how many articles stand in each.
var besideTheArticles = besideTheList(faqPicks)

// articlesListed reads what the list of articles says it shows, its address with the category by
// its name, and the articles by theirs - or why there are none.
const articlesListed = `[document.querySelector('#faq-list-card .list-said > p').textContent,
	location.hash.replace(/category=(\d+)/, (said, id) => 'category=' + (cache.faqCategories.find((category) => category.id === Number(id))?.name ?? id)),
	[...document.querySelectorAll('#table-faq tbody tr')].map((row) => (row.querySelector('[data-column="title"]') ?? row).textContent).join(', '),
].join(' | ')`

// openAFiledFAQ opens the list over four articles, as the administrator.
func openAFiledFAQ(t *testing.T) *page {
	t.Helper()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aFiledFAQ)
	p.run("open the FAQ", p.openScreen("faq"))

	return p
}

// The list opens on every article still offered, the one changed last first. Beside it stand the
// categories as the tree they are, each with how many articles stand in it and in those below it;
// what is below one folds away, and is still folded away on the next visit. An article is told on
// one line, by the category it is filed under itself, whose place in the tree is said as the mouse
// rests there.
func TestTheArticlesStandUnderTheirCategories(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the FAQ", p.openScreen("faq"))
	p.waitEvaluates("a FAQ with nothing in it", articlesListed, "All categories · 0 articles | #faq | No articles.")
	p.waitEvaluates("what stands beside it", besideTheArticles, "*All categories 0 | Misc 0")

	p.makeThroughTheAPI(aFiledFAQ)

	const every = "All categories · 3 articles | #faq | Connecting to the VPN, Toner smudges, Paper jams"

	p.waitEvaluates("every article still offered", articlesListed, every)
	p.waitEvaluates("what stands beside it now", besideTheArticles, "*All categories 3 | Misc 0 | Network 1 | Printers 2 | Toner 1")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "FAQ: All categories – QubitDesk")

	var told struct {
		When, Filed    string
		Headings, Line []string
		Signs          int
	}

	p.awaitJSON(`(async () => {
		const table = document.querySelector('#table-faq');
		const line = [...table.tBodies[0].rows].find((row) => row.textContent.includes('Toner smudges'));
		const said = (row) => cellsOf(row).map((cell) => shownText(cell).trim());
		const filed = line.querySelector('[data-column="category"]');

		return { When: fmtRecently((await api('/faq/articles/2')).updatedAt), Headings: said(table.tHead.rows[0]), Line: said(line).slice(0, 7),
			Filed: filed.title, Signs: filed.querySelectorAll('.sign').length };
	})()`, &told)

	headings := []string{"FAQ#", "Title", "Language", "Who may read it", "Category", "Changed", "Changed by", "Action"}
	if !slices.Equal(told.Headings, headings) {
		t.Errorf("the articles are listed under %q, want %q", told.Headings, headings)
	}

	line := []string{"00000002", "Toner smudges", "Deutsch", "customers signed in, and the staff", "Toner", told.When, "System Administrator"}
	if !slices.Equal(told.Line, line) || told.Filed != "Printers › Toner" || told.Signs != 1 {
		t.Errorf("an article is told as %q, filed under %q with %d icons; want %q, under Printers › Toner with 1",
			told.Line, told.Filed, told.Signs, line)
	}

	const folded = "*All categories 3 | Misc 0 | Network 1 | Printers 2"

	if says := p.attr(faqPicks+" .lane-fold", "aria-label"); says != "The categories below Printers" {
		t.Errorf("what folds the categories below the printers away is called %q", says)
	}

	p.run("fold what is below the printers away", p.click(faqPicks+" .lane-fold"))
	p.waitEvaluates("the categories with one folded away", besideTheArticles, folded)
	p.reload()
	p.waitEvaluates("the articles, once the page was loaded again", articlesListed, every)
	p.waitEvaluates("the categories, one still folded away", besideTheArticles, folded)

	p.makeThroughTheAPI(`await send('/faq/categories', { name: 'Remote', parentId: cache.faqCategories.find(({ name }) => name === 'Network').id });`)
	p.waitEvaluates("a second one with others below it", besideTheArticles, "*All categories 3 | Misc 0 | Network 1 | Remote 0 | Printers 2")

	for _, says := range []string{"Fold every category away", "Fold every category out"} {
		if title := p.attr(faqPicks+` [data-fold="every"]`, "title"); title != says {
			t.Errorf("the button that folds all of them says %q, want %q", title, says)
		}

		p.run(says, p.click(faqPicks+` [data-fold="every"]`))
	}

	p.waitEvaluates("every one folded out", besideTheArticles, "*All categories 3 | Misc 0 | Network 1 | Remote 0 | Printers 2 | Toner 1")

	p.chooseLanguage("de")
	p.goToAddress("faq")
	p.waitEvaluates("the same in German", articlesListed, "Alle Kategorien · 3 Artikel | #faq | Connecting to the VPN, Toner smudges, Paper jams")
	p.waitEvaluates("the categories in German", besideTheArticles, "*Alle Kategorien 3 | Misc 0 | Network 1 | Remote 0 | Printers 2 | Toner 1")

	p.makeThroughTheAPI(`await api('/settings/sysconfig/FAQ::Hook', { method: 'PUT', body: JSON.stringify({ value: 'Known#' }) });`)
	p.waitEvaluates("the installation's own word over the numbers", `shownText(document.querySelector('#table-faq [data-hook]')).trim()`, "Known#")
}

// What is picked beside the list is what it shows, everything filed below it included: marked
// there, said over the list and on the browser's tab, and in the address, so that a reload and the
// way back from an article lead to the same list. An address may ask for whatever the listing
// knows; what it does not know is left out, and what it refuses opens the list as it always opens.
func TestArticlesAreListedByWhatIsPickedBesideThem(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)

	const printers = "Printers · 2 articles | #faq?category=Printers&valid=true | Toner smudges, Paper jams"

	p.pickBeside(faqPicks, "Printers")
	p.waitEvaluates("what is filed under the printers and below them", articlesListed, printers)
	p.waitEvaluates("the printers, marked", besideTheArticles, "All categories 3 | Misc 0 | Network 1 | *Printers 2 | Toner 1")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "FAQ: Printers – QubitDesk")

	p.pressRowOf("#table-faq", "Paper jams")
	p.waitForText("#faq-article-heading", "Paper jams")
	p.run("back to the list", p.click("#faq-article-close"))
	p.waitEvaluates("the printers, come back to", articlesListed, printers)
	p.reload()
	p.waitEvaluates("the printers, once the page was loaded again", articlesListed, printers)

	for _, pick := range []struct{ name, shows string }{
		{"Toner", "Printers › Toner · 1 article | #faq?category=Toner&valid=true | Toner smudges"},
		{"Misc", "Misc · 0 articles | #faq?category=Misc&valid=true | No articles."},
		{"All categories", "All categories · 3 articles | #faq | Connecting to the VPN, Toner smudges, Paper jams"},
	} {
		p.pickBeside(faqPicks, pick.name)
		p.waitEvaluates("what is filed under "+pick.name, articlesListed, pick.shows)
	}

	p.goToAddress("faq?category=2&colour=red")
	p.waitEvaluates("what is filed under the printers, still offered or not", articlesListed,
		"Search result · Printers · 3 articles | #faq?category=Printers | Old toner, Toner smudges, Paper jams")
	p.waitEvaluates("what stands paler, because it is no longer offered", `(() => {
		const pale = getComputedStyle(document.querySelector('#faq-list-card .list-said > p')).color;

		return [...document.querySelectorAll('#table-faq tbody tr')].filter((row) => getComputedStyle(row.querySelector('[data-column="number"]')).color === pale)
			.map((row) => row.querySelector('[data-column="title"]').textContent).join(', ');
	})()`, "Old toner")
	p.goToAddress("faq?category=99&valid=true")
	p.waitEvaluates("a category there is not", articlesListed, "Search result · 0 articles | #faq?category=99&valid=true | No articles.")
	p.waitEvaluates("nothing marked for what no line stands for", besideTheArticles, "All categories 3 | Misc 0 | Network 1 | Printers 2 | Toner 1")
	p.goToAddress("faq?category=nobody")
	p.waitForText("#toast", "ategory")
	p.waitEvaluates("the list as it opens, for an address it cannot answer", articlesListed,
		"All categories · 3 articles | #faq | Connecting to the VPN, Toner smudges, Paper jams")
}

// Words are looked for in the category that is picked and in those below it, which the list says
// and offers to widen, and otherwise in every one: in a title, a keyword, the text or a number, and
// for whoever writes the FAQ in an article no longer offered as well. Without words what was picked
// is back.
func TestAnArticleIsLookedForInTheCategoryPicked(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)
	p.pickBeside(faqPicks, "Printers")

	p.submitSearch(faqSearch, "toner")
	p.waitEvaluates("toner among the printers", articlesListed,
		"Search result · Printers · 2 articles | #faq?category=Printers&q=toner | Old toner, Toner smudges")
	p.waitEvaluates("where it was looked for", besideTheArticles, "All categories 3 | Misc 0 | Network 1 | *Printers 2 | Toner 1")
	p.searchFor(faqSearch, "")
	p.waitEvaluates("the printers again", articlesListed,
		"Printers · 2 articles | #faq?category=Printers&valid=true | Toner smudges, Paper jams")

	p.submitSearch(faqSearch, "vpn")
	p.waitEvaluates("the VPN among the printers", articlesListed,
		"Search result · Printers · 0 articles | #faq?category=Printers&q=vpn | No articles.")
	p.run("look in every category", p.click("#faq-list-card [data-wider]"))
	p.waitEvaluates("the VPN in every category", articlesListed, "Search result · 1 article | #faq?q=vpn | Connecting to the VPN")
	p.waitEvaluates("nothing marked for every category", besideTheArticles, "All categories 3 | Misc 0 | Network 1 | Printers 2 | Toner 1")
	p.waitGone("#faq-list-card [data-wider]")

	if on := p.whereFocusIs("#faq-list-title"); on != "#faq-list-title" {
		t.Errorf("once the button that was pressed is gone the focus is on %s, want it on the list's heading", on)
	}

	for words, found := range map[string]string{
		"FAQ#00000001": "Search result · 1 article | #faq?q=FAQ%2300000001 | Paper jams",
		"car*dge":      "Search result · 1 article | #faq?q=car*dge | Toner smudges",
		"TRAY open":    "Search result · 1 article | #faq?q=TRAY+open | Paper jams",
	} {
		p.submitSearch(faqSearch, words)
		p.waitEvaluates("what "+words+" finds", articlesListed, found)
		p.reload()
		p.waitEvaluates("the box, once the page was loaded again", `document.querySelector('`+faqSearch+`').value`, words)
	}

	p.searchFor(faqSearch, "")
	p.waitEvaluates("the list as it opens", articlesListed,
		"All categories · 3 articles | #faq | Connecting to the VPN, Toner smudges, Paper jams")
}

// The headings sort the list on the server, whatever it shows, and the address says so. An address
// that names a heading alone has the order the listing gives it: from the last to the first.
func TestTheArticlesAreSortedByTheirHeadings(t *testing.T) {
	t.Parallel()

	const (
		vpn, smudges, jams = "Connecting to the VPN", "Toner smudges", "Paper jams"
		every              = "All categories · 3 articles | #faq"
	)

	p := openAFiledFAQ(t)

	for _, by := range []struct{ column, rising, falling string }{
		{"number", jams + ", " + smudges + ", " + vpn, vpn + ", " + smudges + ", " + jams},
		{"title", vpn + ", " + jams + ", " + smudges, smudges + ", " + jams + ", " + vpn},
		// An article in every language comes last, whichever way round the languages are.
		{"language", smudges + ", " + vpn + ", " + jams, vpn + ", " + smudges + ", " + jams},
		{"visibility", jams + ", " + smudges + ", " + vpn, vpn + ", " + smudges + ", " + jams},
		{"category", vpn + ", " + jams + ", " + smudges, smudges + ", " + jams + ", " + vpn},
		{"changed", jams + ", " + smudges + ", " + vpn, vpn + ", " + smudges + ", " + jams},
		{"changedBy", vpn + ", " + smudges + ", " + jams, vpn + ", " + smudges + ", " + jams},
	} {
		heading := `#table-faq th[data-sort="` + by.column + `"] button`

		p.run("sort by the "+by.column, p.click(heading))
		p.waitEvaluates("sorted by the "+by.column, articlesListed, every+"?valid=true&sort="+by.column+"&order=asc | "+by.rising)
		p.run("turn that round", p.click(heading))
		p.waitEvaluates("turned round", articlesListed, every+"?valid=true&sort="+by.column+"&order=desc | "+by.falling)
		p.run("and out of that order", p.click(heading))
		p.waitEvaluates("in the order it opens in", articlesListed, every+" | "+vpn+", "+smudges+", "+jams)
	}

	p.goToAddress("faq?sort=title")
	p.waitEvaluates("everything there is, by its title", articlesListed,
		"Search result · 4 articles | #faq?sort=title&order=desc | "+smudges+", "+jams+", Old toner, "+vpn)
	p.waitEvaluates("the heading that stands for it", `document.querySelector('#table-faq th[aria-sort="descending"]')?.dataset.sort`, "title")
	p.run("out of that order", p.click(`#table-faq th[data-sort="title"] button`))
	p.waitEvaluates("everything there is, the one changed last first", articlesListed,
		"Search result · 4 articles | #faq?sort=changed | Old toner, "+vpn+", "+smudges+", "+jams)
	p.reload()
	p.waitEvaluates("the same, once the page was loaded again", articlesListed,
		"Search result · 4 articles | #faq?sort=changed&order=desc | Old toner, "+vpn+", "+smudges+", "+jams)
	p.goToAddress("faq?sort=title")
	p.waitEvaluates("by its title again", articlesListed,
		"Search result · 4 articles | #faq?sort=title&order=desc | "+smudges+", "+jams+", Old toner, "+vpn)
	p.pickBeside(faqPicks, "Printers")
	p.waitEvaluates("the order, whatever is picked", articlesListed,
		"Printers · 2 articles | #faq?category=Printers&valid=true&sort=title&order=desc | "+smudges+", "+jams)
}

// A press anywhere on an article's line opens it, but for one on its tick box or its menu, or beside
// either. Several ticked are deleted at once. What is deleted is gone from the list and from what
// is counted beside it, and so is what a colleague deleted, as soon as it is pressed.
func TestAnArticlesLineOpensItAndItsTickBoxDoesNot(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)

	const (
		line = `#table-faq tbody tr[data-record="1"]`
		sure = `.confirm-actions button.danger`
	)

	p.waitForText("#table-faq tbody", "Paper jams")
	p.run("press a line beside its title", p.click(line+` [data-column="visibility"]`))
	p.waitEvaluates("where that leads", screenAndAddress, "faq-article #faq/1")
	p.run("back to the list", p.click("#faq-article-close"))
	p.waitEvaluates("where that leads", screenAndAddress, "faq #faq")

	beside := func(what string) chromedp.Action {
		return chromedp.Evaluate(`document.querySelector('`+line+` `+what+`').click()`, nil)
	}

	p.run("open its menu, press beside what is in it, and close it", p.click(line+` .row-more`), chromedp.WaitVisible(line+` .row-menu`, chromedp.ByQuery),
		beside(".row-menu"), chromedp.KeyEvent(kb.Escape))
	p.run("tick it, and press beside the tick", p.click(line+` .row-pick`), beside(".pick"), p.click(`#table-faq tbody tr[data-record="2"] .row-pick`))
	p.waitForText("#faq-list-card .bulk-bar.shown", "2 selected")

	if at := p.currentView(); at != "faq" {
		t.Fatalf("a press on an article's tick or its menu led to %q", at)
	}

	p.run("delete them", p.click(`#faq-list-card .bulk-bar.shown button.danger`), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", "Articles deleted: 2")
	p.waitEvaluates("what is left", articlesListed, "All categories · 1 article | #faq | Connecting to the VPN")
	p.waitEvaluates("what is left beside it", besideTheArticles, "*All categories 1 | Misc 0 | Network 1 | Printers 0 | Toner 0")

	p.run("correct the last from its line", p.click(`#table-faq tbody [data-action="edit"]`))
	p.waitEvaluates("where that leads", screenAndAddress, "faq-article-form #faq/3/edit")
	p.run("rather not", p.click("#faq-article-cancel"))
	p.waitEvaluates("where giving up leads", screenAndAddress, "faq #faq")

	p.awaitJSON(`api('/faq/articles/3', { method: 'DELETE' })`, nil)
	p.pressRowOf("#table-faq", "Connecting to the VPN")
	p.waitForText("#toast", "not found")
	p.waitEvaluates("the list without it", articlesListed, "All categories · 0 articles | #faq | No articles.")
	p.waitEvaluates("beside it nothing either", besideTheArticles, "*All categories 0 | Misc 0 | Network 0 | Printers 0 | Toner 0")
}

// A category no longer offered stands beside the list for as long as an article that is offered
// stands in it, or a category that is below it does, so that neither loses its place in the tree.
func TestACategoryNoLongerOfferedStaysWhileSomethingIsInIt(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)

	retire := func(what, path, validity, leaves string) {
		t.Helper()

		p.makeThroughTheAPI(`await api('/faq/` + path + `', { method: 'PUT', body: JSON.stringify({ validity: '` + validity + `' }) });`)
		p.waitEvaluates(what, besideTheArticles, leaves)
	}

	const all = "*All categories 3 | Misc 0 | Network 1 | Printers 2 | Toner 1"

	retire("the printers no longer offered, with an article", "categories/2", "invalid", all)
	retire("and the toner, with one as well", "categories/3", "invalid-temporarily", all)
	retire("the toner without one", "articles/2", "invalid", "*All categories 2 | Misc 0 | Network 1 | Printers 1")
	retire("the printers without one", "articles/1", "invalid", "*All categories 1 | Misc 0 | Network 1")
	retire("the toner offered again", "categories/3", "valid", "*All categories 1 | Misc 0 | Network 1 | Printers 0 | Toner 0")
}

// What a colleague wrote meanwhile is there as the list is opened again, with the category they
// filed it under, which nothing on the page has read before.
func TestTheListReadsTheCategoriesAnewAsItIsOpened(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)
	p.waitForText("#table-faq tbody", "Paper jams")
	p.run("open something else", p.openScreen("overview"))
	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const scanners = await send('/faq/categories', { name: 'Scanners' });

		return send('/faq/articles', { categoryId: scanners.id, title: 'Scans are blank', body: 'Turn the page over.' });
	})()`, nil)
	p.run("open the FAQ again", p.openScreen("faq"))
	p.waitEvaluates("the article with the rest", articlesListed,
		"All categories · 4 articles | #faq | Scans are blank, Connecting to the VPN, Toner smudges, Paper jams")
	p.waitEvaluates("its category with the others", besideTheArticles,
		"*All categories 4 | Misc 0 | Network 1 | Printers 2 | Toner 1 | Scanners 1")
	p.waitEvaluates("what the article is filed under", `document.querySelector('#table-faq tbody [data-column="category"]').textContent`, "Scanners")
}

// Whoever reads the FAQ without writing it is offered nothing to do with an article - no column of
// actions, and a tick only for a file of the ones ticked - and finds none that is no longer offered.
// And whoever signs in next finds nothing of what was asked for before.
func TestWhoeverOnlyReadsTheFAQIsOfferedNothingToDoWithAnArticle(t *testing.T) {
	t.Parallel()

	p := openAFiledFAQ(t)
	p.pickBeside(faqPicks, "Printers")
	p.submitSearch(faqSearch, "toner")
	p.waitForText("#faq-list-card .list-said", "Search result · Printers · 2 articles")

	p.createAccount(t, workerEmail, workerPassword, "FAQ Reader", "Agent User")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("what is left of the FAQ", `[document.querySelector('`+faqSearch+`').value, ...['`+faqPicks+`', '.list-said > p', '#table-faq tbody']
		.map((part) => document.querySelector('#view-faq ' + part).textContent), document.querySelector('#view-faq [data-wider]').hidden].join('|')`, "||||true")

	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.run("open the FAQ", p.openScreen("faq"))
	p.waitEvaluates("what their list opens on", articlesListed,
		"All categories · 3 articles | #faq | Connecting to the VPN, Toner smudges, Paper jams")
	p.waitEvaluates("what stands beside it", besideTheArticles, "*All categories 3 | Misc 0 | Network 1 | Printers 2 | Toner 1")
	p.waitEvaluates("what the list has columns for", `[...document.querySelectorAll('#table-faq thead th')].filter((heading) => heading.checkVisibility())
		.map((heading) => heading.querySelector('.pick-all') ? 'tick' : shownText(heading).trim()).join(' | ')`,
		"tick | FAQ# | Title | Language | Who may read it | Category | Changed | Changed by")

	if offered := p.count("#table-faq tbody button"); offered != 0 {
		t.Errorf("%d things to do with an article are offered to whoever only reads them", offered)
	}

	p.submitSearch(faqSearch, "toner")
	p.waitEvaluates("what a reader finds", articlesListed, "Search result · 1 article | #faq?q=toner | Toner smudges")
}

// On a telephone the categories start folded away over the list, and fold away again once one was
// picked, its articles in sight. An article is read down there: its tick, its number and what can
// be done with it on a line, its title whole under them and the rest beneath, nothing past the edge
// and nothing too small for a finger.
func TestOnATelephoneAnArticleIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aFiledFAQ + `await write(toner, 'What to do when the printer on the second floor keeps asking for a toner it already has');`)
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the FAQ", chromedp.Evaluate(`switchView('faq')`, nil))
	p.waitForText("#table-faq tbody", "Paper jams")

	const unfolded = `String(document.querySelector('#faq-explorer').open)`

	p.waitEvaluates("the categories folded away", unfolded, "false")
	p.run("unfold them", p.click("#faq-explorer > summary"))

	if small := p.tooSmallToPress("#view-faq"); len(small) > 0 {
		t.Errorf("around the articles these are too small to press with a thumb: %v", small)
	}

	p.run("pick the printers from the keyboard", chromedp.Focus(faqPicks+` [data-asks^="category=2&"]`, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitForText("#faq-list-card .list-said", "Printers · 3 articles")
	p.waitEvaluates("folded away again", unfolded, "false")
	p.waitEvaluates("the list in sight", `(() => {
		const { top } = document.querySelector('#faq-list-card').getBoundingClientRect();
		return top >= 0 && top < innerHeight / 3 ? 'yes' : 'from ' + Math.round(top);
	})()`, "yes")

	if on := p.whereFocusIs("#faq-list-title"); on != "#faq-list-title" {
		t.Errorf("the focus is on %s; want it on the heading of the articles", on)
	}

	type cell struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, Table int
		Rows                     []map[string]cell
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-faq');
		const box = table.closest('.table-wrap');

		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, Table: box.scrollWidth,
			Rows: [...table.tBodies[0].rows].map((row) => Object.fromEntries([...row.cells].map((cell) => {
				const at = cell.getBoundingClientRect();

				return [cell.dataset.column ?? cell.className, { Left: Math.floor(at.left), Right: Math.ceil(at.right), Top: Math.round(at.top), Bottom: Math.round(at.bottom) }];
			}))) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.Table > seen.Box+1 {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and the list %d in a box of %d", seen.Window, seen.Page, seen.Table, seen.Box)
	}

	if len(seen.Rows) != 3 {
		t.Fatalf("%d articles are read down, want 3", len(seen.Rows))
	}

	for i, cells := range seen.Rows {
		tick, number, does, title, language := cells["pick"], cells["number"], cells["actions"], cells["title"], cells["language"]
		if tick.Right > number.Left || does.Left < number.Right || tick.Top >= number.Bottom || does.Top >= number.Bottom ||
			title.Top < number.Bottom || title.Right-title.Left < seen.Box*3/4 || language.Top < title.Bottom {
			t.Errorf("the tick, the number, the actions, the title and the language of article %d stand at %+v, %+v, %+v, %+v and %+v; want the "+
				"first three on a line and the others under it, each on its own", i+1, tick, number, does, title, language)
		}
	}

	p.saveShot(t, "faqlist-phone.png")
}
