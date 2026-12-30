//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// twoFAQArticles writes two articles into the knowledge base, filed under Printers: the first
// says everything of itself that one can and is formatted, the second what it has to.
const twoFAQArticles = `
	const printers = await send('/faq/categories', { name: 'Printers' });
	await send('/faq/articles', { categoryId: printers.id, title: 'Toner smudges', keywords: 'toner, smudge', visibility: 'external',
		language: 'de', bodyHtml: '<p>Shake the cartridge <strong>gently</strong>.</p>' });
	await send('/faq/articles', { categoryId: printers.id, title: 'Paper jams', body: 'Open the tray.' });
`

// inTheFAQForm is what the form of an article is headed with and holds, field by field in the
// order they stand in.
const inTheFAQForm = `(({ elements }) => [document.querySelector('#faq-article-form-title').textContent,
	...['title', 'categoryId', 'visibility', 'language', 'keywords', 'body', 'validity'].map((name) =>
		elements[name].selectedOptions?.[0]?.textContent ?? elements[name].value)].join(' | '))(document.querySelector('#form-faq-article'))`

// saidByTheFAQArticle is what the article that is open says, as the elements it is made of.
const saidByTheFAQArticle = `document.querySelector('#faq-article-body').innerHTML`

// writeInTheFAQForm writes one of the form's fields as typing would.
func (p *page) writeInTheFAQForm(field, words string) {
	p.t.Helper()

	p.searchFor(`#form-faq-article [name="`+field+`"]`, words)
}

// An article of the knowledge base is read on a screen of its own, which its link in the list
// leads to: what it is filed under, who may read it, when it was written and who changed it
// last, and what it says, formatted as it was. Its address and the browser's tab name it, so
// that a reload comes back to it, and its way back leads to its line in the list. While it is
// on screen it is read again whenever everything is.
func TestAnFAQArticleIsReadOnAScreenOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)
	p.run("open the knowledge base", p.openScreen("faq"))
	p.pressRowOf("#table-faq", "Toner smudges")

	const article = "faq-article #faq/1 | faq-article-heading | Toner smudges – FAQ#00000001 – QubitDesk"

	reads := func(when string) {
		t.Helper()

		p.waitEvaluates("the article "+when, whereTheReaderIs, article)

		if heading := p.text("#faq-article-heading"); heading != "FAQ#00000001 – Toner smudges" {
			t.Errorf("%s the article is headed %q", when, heading)
		}

		p.waitEvaluates("what it says "+when, saidByTheFAQArticle, "<p>Shake the cartridge <strong>gently</strong>.</p>")
	}

	reads("pressed in the list")

	var (
		moments struct{ Made, Changed string }
		facts   [][]string
	)

	p.evalJSON(`JSON.stringify({ made: fmtMoment(openFAQArticleShown.createdAt), changed: fmtMoment(openFAQArticleShown.updatedAt) })`, &moments)
	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", "#faq-article-facts"), &facts)

	if want := [][]string{
		{"Summary", "Category: Printers", "Who may read it: customers signed in, and the staff", "Language: Deutsch", "Keywords: toner, smudge", "Validity: valid"},
		{"Created and changed", "Created: " + moments.Made, "Changed: " + moments.Changed, "Changed by: System Administrator"},
	}; !slices.EqualFunc(facts, want, slices.Equal[[]string]) {
		t.Errorf("the article says of itself\n%q\nwant\n%q", facts, want)
	}

	p.reload()
	reads("after a reload")
	p.run("back to the list", p.click("#faq-article-close"))
	p.waitEvaluates("where that leads", whereTheReaderIs, "faq #faq | #faq/1 | FAQ: All categories – QubitDesk")

	p.pressRowOf("#table-faq", "Paper jams")
	p.waitForText("#faq-article-body", "Open the tray.")

	if says := p.text("#faq-article-facts"); !strings.Contains(says, "every language") || strings.Contains(says, "Keywords") {
		t.Errorf("an article in no language and with no keywords says of itself %q", says)
	}

	p.makeThroughTheAPI(`await api('/faq/articles/2', { method: 'PUT', body: JSON.stringify({ title: 'Paper jams again' }) });`)
	p.waitForText("#faq-article-heading", "Paper jams again")
}

// Every address the knowledge base writes can be typed, followed from elsewhere or come back to
// by a reload, and one that names nothing there is leads to the list.
func TestAnFAQArticlesAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)

	p.followEach([]addressed{
		{"faq/1", "faq-article #faq/1", "FAQ#00000001 – Toner smudges"},
		{"faq/1/edit", "faq-article-form #faq/1/edit", "FAQ (FAQ#00000001 – Toner smudges)"},
		{"faq/new", "faq-article-form #faq/new", "Write an article"},
		{"faq/1/copy", "faq-article-form #faq/1/copy", "Write an article"},
		{"faq/404", "faq #faq", ""},
		{"faq/404/edit", "faq #faq", ""},
		{"faq/404/copy", "faq #faq", ""},
		{"faq/1/nonsense", "faq #faq", ""},
		{"faq/nonsense", "faq #faq", ""},
	})

	p.goToAddress("faq/nonsense")
	p.waitForText("#toast", "There is nothing at this address.")

	p.run("take off what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.goToAddress("faq/404/copy")
	p.waitWhereItLeads("the form for one like none there is", "faq #faq", "knowledge base article with id 404 not found")
}

// An article is written in a form on a screen of its own, which the bar's plus leads to: in the
// reader's language and for the staff alone unless they say otherwise, and filed where they say.
// The same form corrects it, holding what it says, and sends what was changed and no more. Either
// gives its place to the article, so that Back leads past it.
func TestAnFAQArticleIsWrittenAndCorrectedInAFormOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/faq/categories', { name: 'Printers' });`)
	p.run("begin an article", p.openScreen("faq"), p.click("#create-here"), chromedp.WaitVisible("#form-faq-article", chromedp.ByID))
	p.waitEvaluates("the form", inTheFAQForm+` + ' | ' + document.activeElement.name + ' | ' + document.title`,
		"Write an article |  | – | the staff alone | English |  |  | valid | title | New FAQ article – QubitDesk")

	p.writeInTheFAQForm("title", "Toner smudges")
	p.writeInTheFAQForm("keywords", "toner")
	p.run("file it, and write it", p.chooseOptionByText(`#form-faq-article [name="categoryId"]`, "Printers"),
		writeFormatted(`#form-faq-article [name="body"]`, "<p>Shake the cartridge <strong>gently</strong>.</p>"), p.click("#faq-article-submit"))
	p.waitForText("#toast", "Article written")
	p.waitEvaluates("where that leads", screenAndAddress, "faq-article #faq/1")
	p.waitForText("#faq-article-body", "Shake the cartridge gently.")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "faq #faq")

	p.pressRowOf("#table-faq", "Toner smudges")
	p.waitForText("#faq-article-heading", "Toner smudges")
	p.run("correct it", p.click("#faq-article-edit"), chromedp.WaitVisible("#form-faq-article", chromedp.ByID))
	p.waitEvaluates("the form holding it", inTheFAQForm+` + ' | ' + document.title`, "FAQ (FAQ#00000001 – Toner smudges) | Toner smudges | Printers | "+
		"the staff alone | English | toner | Shake the cartridge gently. | valid | Toner smudges – FAQ#00000001 – QubitDesk")

	p.run("note what is sent", chromedp.Evaluate(`(() => {
		const real = api;
		window.sent = [];
		window.api = (path, options) => {
			if (options?.method === 'PUT') sent.push(Object.keys(JSON.parse(options.body)).sort().join(' '));

			return real(path, options);
		};
	})()`, nil))
	p.writeInTheFAQForm("title", "Toner smudges on paper")
	p.run("send it", p.click("#faq-article-submit"))
	p.waitForText("#faq-article-heading", "FAQ#00000001 – Toner smudges on paper")
	p.waitEvaluates("what was sent of it", "sent.join(', ')", "title version")
	p.waitEvaluates("what it says under another title", saidByTheFAQArticle, "<p>Shake the cartridge <strong>gently</strong>.</p>")

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from the corrected article", screenAndAddress, "faq #faq")
	p.waitForText("#table-faq tbody", "Toner smudges on paper")
}

// An article like another starts with what that one says, under a title of its own, and is offered whatever that one is by now.
// What was begun of it outlasts a reload, and the one it is like stays as it was. Where that one's category takes no article any
// more, another has to be chosen. An answer that comes once its reader has gone on draws nothing, and what was begun like an
// article outlasts the article.
func TestAnFAQArticleIsDuplicated(t *testing.T) {
	t.Parallel()

	const (
		says  = " | customers signed in, and the staff | Deutsch | toner, smudge | Shake the cartridge gently. | valid"
		facts = `[...document.querySelector('#faq-article-facts dl').querySelectorAll('dd')].map((fact) => fact.textContent).join(' | ')`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles + `
		await send('/faq/categories', { name: 'Network' });
		await api('/faq/articles/1', { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")
	p.run("one like it", p.click("#faq-article-copy"), chromedp.WaitVisible("#form-faq-article", chromedp.ByID))
	p.waitEvaluates("the form for one like it", inTheFAQForm+` + ' | ' + [location.hash, document.activeElement.name, document.title].join(' | ')`,
		"Write an article | Copy of Toner smudges | Printers"+says+" | #faq/1/copy | title | New FAQ article – QubitDesk")

	p.writeInTheFAQForm("title", "Toner smudges on cloth")
	p.reload()
	p.waitEvaluates("what was begun of it after a reload", inTheFAQForm, "Write an article | Toner smudges on cloth | Printers"+says)
	p.run("write it", p.click("#faq-article-submit"))
	p.waitForText("#toast", "Article written")
	p.waitEvaluates("where that leads", screenAndAddress, "faq-article #faq/3")
	p.waitEvaluates("what the new one says", saidByTheFAQArticle, "<p>Shake the cartridge <strong>gently</strong>.</p>")
	p.waitEvaluates("what the new one is", facts, "Printers"+strings.Replace(says, " | Shake the cartridge gently.", "", 1))

	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "FAQ#00000001 – Toner smudges")
	p.waitEvaluates("what the one it is like is", facts, "Printers | customers signed in, and the staff | Deutsch | toner, smudge | invalid")

	p.holdTheAnswerTo("/faq/articles/1")
	p.run("another like it", p.click("#faq-article-copy"))
	p.awaitTheHeldRequest()
	p.run("on to the changes", p.openScreen("changes"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress+` + document.querySelector('#toast').textContent`, "changes #changes")

	p.goToAddress("faq/2/copy")
	p.waitEvaluates("one like the other", `document.querySelector('#form-faq-article').elements.title.value`, "Copy of Paper jams")
	p.writeInTheFAQForm("title", "Jammed again")
	p.lose("/faq/articles/2")
	p.reload()
	p.waitEvaluates("what was begun like an article deleted since", inTheFAQForm,
		"Write an article | Jammed again | Printers | the staff alone | every language |  | Open the tray. | valid")

	p.makeThroughTheAPI(`await api('/faq/categories/' + cache.faqCategories.find(({ name }) => name === 'Printers').id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`)
	p.goToAddress("faq/1/copy")
	p.waitEvaluates("one like an article whose category takes none any more", inTheFAQForm, "Write an article | Copy of Toner smudges | –"+says)
}

// The article opened last is the one shown: an open answered later than the one after it draws
// itself over nothing, and one answered once the reader has gone to another screen does not take
// them back.
func TestTheFAQArticleOpenedLastIsTheOneShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)

	const (
		shown = `[` + screenAndAddress + `, document.querySelector('#faq-article-heading').textContent, ` + saidByTheFAQArticle + `].join(' | ')`
		jams  = "faq-article #faq/2 | FAQ#00000002 – Paper jams | Open the tray."
	)

	p.run("open the knowledge base", p.openScreen("faq"))
	p.holdTheAnswerTo("/faq/articles/1")
	p.pressRowOf("#table-faq", "Toner smudges")
	p.awaitTheHeldRequest()
	p.pressRowOf("#table-faq", "Paper jams")
	p.waitEvaluates("the one pressed after it", shown, jams)
	p.answerTheHeldRequest()
	p.waitEvaluates("the one pressed first, and answered last", shown, jams)

	p.run("back to the list", p.click("#faq-article-close"))
	p.holdTheAnswerTo("/faq/articles/1")
	p.pressRowOf("#table-faq", "Toner smudges")
	p.awaitTheHeldRequest()
	p.run("on to the changes", p.openScreen("changes"))
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("where somebody who went on stays", screenAndAddress, "changes #changes")
}

// What was begun in the article's form outlasts a reload and a look at something else, each for
// the article it was begun for, and Cancel gives it up and leads back.
func TestWhatWasBegunOfAnFAQArticleOutlastsAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)

	const title = `document.querySelector('#form-faq-article').elements.title.value`

	holds := func(address, heading, want string) {
		t.Helper()
		p.goToAddress(address)
		p.waitForText("#faq-article-form-title", heading)
		p.waitEvaluates("what the form on "+address+" holds", title, want)
	}

	holds("faq/new", "Write an article", "")
	p.writeInTheFAQForm("title", "A third")
	p.run("file it", p.chooseOptionByText(`#form-faq-article [name="categoryId"]`, "Printers"))
	p.goToAddress("faq")
	p.waitEvaluates("where somebody who looks something up goes", screenAndAddress, "faq #faq")
	holds("faq/new", "Write an article", "A third")
	holds("faq/1/edit", "Toner smudges", "Toner smudges")
	p.writeInTheFAQForm("title", "Toner smudges on paper")
	holds("faq/2/edit", "Paper jams", "Paper jams")
	holds("faq/new", "Write an article", "A third")
	p.reload()
	p.waitEvaluates("the new one after a reload", inTheFAQForm, "Write an article | A third | Printers | the staff alone | English |  |  | valid")
	holds("faq/1/edit", "Toner smudges", "Toner smudges on paper")

	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")
	p.run("correct it", p.click("#faq-article-edit"))
	p.waitEvaluates("the correction begun", title, "Toner smudges on paper")
	p.run("give it up", p.click("#faq-article-cancel"))
	p.waitEvaluates("where giving up leads", screenAndAddress, "faq-article #faq/1")
	holds("faq/1/edit", "Toner smudges", "Toner smudges")
	holds("faq/new", "Write an article", "A third")
}

// The form speaks the language chosen while it is begun, its heading and its choices, with
// everything filled in as it was - and one nothing was written in yet is for an article in the
// language its reader has chosen since.
func TestAnFAQArticlesFormSpeaksTheLanguageChosenWhileItIsBegun(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)
	p.goToAddress("faq/new")
	p.waitForText("#faq-article-form-title", "Write an article")
	p.goToAddress("faq")
	p.chooseLanguage("de")
	p.goToAddress("faq/new")
	p.waitEvaluates("the form nobody began, in German", inTheFAQForm, "Artikel schreiben |  | – | nur die Mitarbeiter | Deutsch |  |  | gültig")
	p.goToAddress("faq")
	p.chooseLanguage("en")
	p.goToAddress("faq/new")
	p.waitForText("#faq-article-form-title", "Write an article")
	p.writeInTheFAQForm("title", "A third")
	p.run("for anybody, in every language", p.chooseOption(`#form-faq-article [name="visibility"]`, "public"),
		p.chooseOption(`#form-faq-article [name="language"]`, ""))

	p.chooseLanguage("de")

	const german = "Artikel schreiben | A third | – | jeder | jede Sprache |  |  | gültig"

	p.waitEvaluates("the form in German, while it is not on screen", inTheFAQForm, german)
	p.goToAddress("faq/new")
	p.waitEvaluates("the form in German", inTheFAQForm, german)
}

// Whoever only reads the knowledge base is offered nothing that changes an article, and is told
// so where an address asks for that. Nor does the bar begin one where no category takes any.
func TestAnFAQArticleIsChangedByWhoeverWritesThem(t *testing.T) {
	t.Parallel()

	const (
		noCategory  = "There is no category you may file an article under."
		everyValid  = `for (const { id } of cache.faqCategories) await api('/faq/categories/' + id, { method: 'PUT', body: JSON.stringify({ valid: true }) });`
		noneIsValid = `for (const { id } of cache.faqCategories) await api('/faq/categories/' + id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles)
	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")

	if offers := p.actionsOffered("#faq-article-actions"); !slices.Equal(offers, []string{"Edit", "Duplicate", "Delete"}) {
		t.Errorf("whoever writes the articles is offered %q at one", offers)
	}

	p.waitEvaluates("what the bar begins", whatTheBarBegins, "FAQ article | New: FAQ article | #faq/new | "+everyRecord)
	p.makeThroughTheAPI(noneIsValid)
	p.goToAddress("faq")
	p.waitForText("#table-faq tbody", "Toner smudges")

	if menu := p.readRowMenu(`#table-faq tbody tr[data-record="1"]`); !slices.Equal(menu.Items, []string{"edit", "delete"}) {
		t.Errorf("with every category retired an article's line offers %q", menu.Items)
	}

	p.tickOf("#table-faq", "Toner smudges")
	p.waitEvaluates("what an article is for with every category retired", whatTheTickedAreFor("#faq-list-card"), "1 selected | Bulk action | CSV export | Delete selected")
	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")

	if offers := p.actionsOffered("#faq-article-actions"); !slices.Equal(offers, []string{"Edit", "Delete"}) {
		t.Errorf("with every category retired an article offers %q", offers)
	}

	p.waitEvaluates("what it begins with every category retired", whatTheBarBegins,
		"Ticket | New: Ticket | #tickets/new | "+strings.Replace(everyRecord, "FAQ article, ", "", 1))
	p.goToAddress("faq/new")
	p.waitWhereItLeads("the form with every category retired", "faq #faq", noCategory)
	p.goToAddress("faq/1/edit")
	p.waitEvaluates("one filed under a category since retired", inTheFAQForm,
		"FAQ (FAQ#00000001 – Toner smudges) | Toner smudges | Printers | customers signed in, and the staff | Deutsch | toner, smudge | Shake the cartridge gently. | valid")

	p.makeThroughTheAPI(everyValid)
	p.becomeColleague("FAQ Reader", "Agent User")
	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")

	if p.visible("#faq-article-actions") || p.visible("#create") {
		t.Error("whoever only reads the articles is offered to change one, or to write another")
	}

	p.goToAddress("faq/1/edit")
	p.waitWhereItLeads("the form that corrects it", "faq-article #faq/1", "You may read this article, but not change it.")
	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.goToAddress("faq/new")
	p.waitWhereItLeads("the form for another", "faq #faq", noCategory)
	p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
	p.goToAddress("faq/1/copy")
	p.waitWhereItLeads("the form for one like it", "faq #faq", noCategory)
}

// An article goes from its own screen, once that was asked, and the reader is led to the list it
// is gone from - unless they went on before the answer came, who stay where they went.
func TestAnFAQArticleIsDeletedFromItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoFAQArticles + `await send('/faq/articles', { categoryId: printers.id, title: 'Drivers', body: 'Ask us.' });`)

	const (
		sure   = `.confirm-actions button.danger`
		listed = `[...document.querySelectorAll('#table-faq tbody a')].map((title) => title.textContent).sort().join()`
	)

	p.goToAddress("faq/1")
	p.waitForText("#faq-article-heading", "Toner smudges")
	p.run("delete it", p.click("#faq-article-delete"), chromedp.WaitVisible(".confirm-card", chromedp.ByQuery))

	if asked := p.text(".confirm-card"); !strings.Contains(asked, "FAQ#00000001 – Toner smudges") {
		t.Errorf("deleting an article asks %q", asked)
	}

	p.run("rather not", p.click(`.confirm-actions button.secondary`))
	p.waitGone(".confirm-overlay")
	p.waitEvaluates("an article nobody deleted after all", screenAndAddress, "faq-article #faq/1")

	p.run("delete it after all", p.click("#faq-article-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.waitForText("#toast", "Article deleted")
	p.waitEvaluates("where that leads", screenAndAddress, "faq #faq")
	p.waitEvaluates("what is left in the list", listed, "Drivers,Paper jams")

	p.goToAddress("faq/2")
	p.waitForText("#faq-article-heading", "Paper jams")
	p.holdTheAnswerTo("DELETE /faq/articles/2")
	p.run("delete the next", p.click("#faq-article-delete"), chromedp.WaitVisible(sure, chromedp.ByQuery), p.click(sure))
	p.awaitTheHeldAnswer()
	p.goToAddress("faq/3")
	p.waitForText("#faq-article-heading", "Drivers")
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Article deleted")
	p.waitEvaluates("what is left after that", listed, "Drivers")
	p.waitEvaluates("where the reader stays", screenAndAddress, "faq-article #faq/3")
}

// On a telephone an article and its form fit: nothing on them is wider than the screen, whatever
// the article is called and whatever stands in its text, and whatever can be pressed is large
// enough for a finger.
func TestOnATelephoneAnFAQArticleIsReadAndWritten(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.NewReplacer("Toner smudges", "Toner smudges on the "+strings.Repeat("paper", 12),
		"<p>Shake", "<table><tbody><tr>"+strings.Repeat("<td>cartridge</td>", 9)+"</tr></tbody></table><p>"+strings.Repeat("smudge", 20)+" Shake").
		Replace(twoFAQArticles))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	for _, c := range []struct{ address, view, heading string }{
		{"faq/1", "#view-faq-article", "#faq-article-heading"},
		{"faq/1/edit", "#view-faq-article-form", "#faq-article-form-title"},
	} {
		p.goToAddress(c.address)
		p.waitForText(c.heading, "Toner smudges on the paper")
		p.waitEvaluates("how far #"+c.address+" is wider than the screen", `String(document.documentElement.scrollWidth - innerWidth)`, "0")

		if small := p.tooSmallToPress(c.view); len(small) > 0 {
			t.Errorf("on #%s these are too small for a finger: %q", c.address, small)
		}

		p.saveShot(t, strings.TrimPrefix(c.view, "#view-")+"-phone.png")
	}
}
