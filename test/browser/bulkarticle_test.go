//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Articles ticked in their list are changed at once as the customers are: filed elsewhere, shown to others, written for readers of
// every language, found by more words, offered no more. What each is called and says is its own and stays. A category retired
// meanwhile takes none of them, and what can be chosen is there however the screen was come to. Whoever only reads the articles is
// told so.
func TestArticlesTickedAreChangedAtOnce(t *testing.T) {
	t.Parallel()

	const (
		fields = "title categoryId visibility language keywords validity body"
		vpn    = "Connecting to the VPN | 4 | public | en |  | valid | Ask us."
	)

	p := openAFiledFAQ(t)
	p.waitForText("#table-faq tbody", "Paper jams")
	p.tickOf("#table-faq", "Paper jams")
	p.tickOf("#table-faq", "Toner smudges")
	p.changeTheTicked("#faq-list-card")
	p.waitEvaluates("where the bar leads", whereTheReaderIs, "bulk #faq/bulk?ids=2,1 | bulk-title | Bulk action: Articles – QubitDesk")
	p.waitEvaluates("what is chosen", theChosen("number title language visibility category"), "*00000002 | Toner smudges | Deutsch | "+
		"customers signed in, and the staff | Toner, *00000001 | Paper jams | every language | the staff alone | Printers")
	p.waitEvaluates("what can be changed of them", whatCanBeDone, "Category: Change to, Who may read it: Change to, Language: Change to, "+
		"Keywords: Change to/Add/Clear, Validity: Change to")

	p.makeThroughTheAPI(`await api('/faq/categories/3', { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)
	p.run("load the page again", chromedp.Reload())
	p.waitEvaluates("what a reload brings back", theChosen("title"), "*Toner smudges, *Paper jams")
	p.waitEvaluates("the headings then", `[...document.querySelectorAll('#table-bulk th')].map((heading) => heading.textContent).join()`,
		",FAQ#,Title,Language,Who may read it,Category,Changed,Changed by")
	p.sayOnABulkLine("#bulk-properties", "Category", "Change to", "Network")
	p.waitEvaluates("where they can be filed", `[...document.querySelectorAll('#bulk-properties .bulk-value option')].map((option) => option.textContent).join()`,
		"–,Misc,Network,Printers")
	p.sayOnABulkLine("#bulk-properties", "Who may read it", "Change to", "anybody")
	p.sayOnABulkLine("#bulk-properties", "Language", "Change to", "every language")
	p.sayOnABulkLine("#bulk-properties", "Keywords", "Add", "tray,cartridge")
	p.sayOnABulkLine("#bulk-properties", "Validity", "Change to", "invalid")
	p.chooseLanguage("de")
	p.waitEvaluates("the screen in German", theBulkPage, "Sammelaktion: Artikel | Kategorie › Ändern in › Network | Wer es lesen darf › Ändern in › jeder | "+
		"Sprache › Ändern in › jede Sprache | Schlagwörter › Ergänzen um › tray,cartridge | Gültigkeit › Ändern in › ungültig | Gewählt: 2 von 2 | ready")
	p.chooseLanguage("en")
	p.runTheBulkAction("Articles that are changed: 2")
	p.waitWhereItLeads("a bulk action nothing refused", "faq #faq", "Articles changed: 2")
	p.waitEvaluates("what the list says of them", articlesListed, "All categories · 1 article | #faq | Connecting to the VPN")

	if said, want := p.saysOnTheServer(fields, "/faq/articles/1", "/faq/articles/2", "/faq/articles/3"),
		"Paper jams | 4 | public |  | tray, cartridge | invalid | Open the tray., "+
			"Toner smudges | 4 | public |  | cartridge, tray | invalid | Ask us., "+vpn; said != want {
		t.Errorf("the articles say\n%q, want\n%q", said, want)
	}

	p.goToAddress("faq/bulk?ids=1,3")
	p.waitEvaluates("which of them is offered no more", `[...document.querySelectorAll('#table-bulk tbody tr')].map((row) =>
		row.querySelector('[data-column="title"]').textContent + (row.matches('.finished') ? ' in grey' : '')).join()`, "Paper jams in grey,Connecting to the VPN")

	p.becomeColleague("FAQ Reader", "Agent User")
	p.goToAddress("faq/bulk?ids=1,3")
	p.waitWhereItLeads("#faq/bulk?ids=1,3", "faq #faq", "You may read the articles, but not change them.")
}
