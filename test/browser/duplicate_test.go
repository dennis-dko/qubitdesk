//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// whatTheTickedAreFor reads what the bar of a list says of the rows that are ticked and offers for them, by the card it stands in.
func whatTheTickedAreFor(card string) string {
	return `[...document.querySelectorAll('` + card + ` .bulk-bar.shown :is(.bulk-count, [data-for-ticked])')]
		.filter((part) => part.checkVisibility()).map((part) => part.textContent).join(' | ')`
}

// A record is begun like another from its list as from its own screen. The bar leads to the form filled with what the one ticked
// says, for as long as it is one, because the form holds no more than one, and where a line has a menu that leads there as well.
// Giving the form up leads back to the list.
func TestARecordIsDuplicatedFromItsList(t *testing.T) {
	t.Parallel()

	const (
		one = "1 selected | Duplicate | Bulk action | CSV export | Delete selected"
		two = "2 selected | Bulk action | CSV export | Delete selected"
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers + `await makeAnItem('computer', 'Web server');`)
	p.makeThroughTheAPI(aFiledFAQ)
	p.makeThroughTheAPI(twoChanges)

	for _, c := range []struct{ list, kind, card, table, name, another, form, holds string }{
		{"customers", "organisation", "#organisation-card", "#table-organisation", "Harbour Logistics", "Quay Works", "organisations/1", "Copy of Harbour Logistics"},
		{"customers", "contact", "#contact-card", "#table-contact", "Anders", "Berg", "contacts/2", "Ann"},
		{"assets", "asset", "#asset-list-card", "#table-asset", "Harbour laptop", "Web server", "assets/1", "Harbour laptop"},
		{"faq", "faq-article", "#faq-list-card", "#table-faq", "Toner smudges", "Paper jams", "faq/2", "Copy of Toner smudges"},
		{"changes", "change", "#change-list-card", "#table-change", "Renew the certificate", "Replace the core switch", "changes/2", "Copy of Renew the certificate"},
	} {
		leadsToTheForm := func(from string) {
			t.Helper()

			p.waitEvaluates("where "+from+" of "+c.name+" leads", `(`+screenAndAddress+`).split('?')[0] + ' | ' + document.activeElement.value`,
				c.kind+"-form #"+c.form+"/copy | "+c.holds)
			p.run("give it up", p.click("#"+c.kind+"-cancel"))
			p.waitEvaluates("where giving up one like "+c.name+" leads", screenAndAddress, c.list+" #"+c.list)
		}

		p.goToAddress(c.list)
		p.waitForText(c.table+" tbody", c.name)
		p.tickOf(c.table, c.name)
		p.waitEvaluates("what "+c.name+" is for", whatTheTickedAreFor(c.card), one)
		p.tickOf(c.table, c.another)
		p.waitEvaluates("what it is for beside "+c.another, whatTheTickedAreFor(c.card), two)
		p.tickOf(c.table, c.another)
		p.waitEvaluates("what it is for once it is the only one again", whatTheTickedAreFor(c.card), one)
		p.run("duplicate it", p.click(c.card+` .bulk-bar.shown [data-for-ticked="copy"]`))
		leadsToTheForm("the bar")

		if c.list == "assets" || c.list == "changes" {
			continue
		}

		_, id, _ := strings.Cut(c.form, "/")
		line := c.table + ` tbody tr[data-record="` + id + `"]`

		if menu := p.readRowMenu(line); strings.Join(menu.Items, " ") != "edit copy delete" || menu.Marked != len(menu.Items) {
			t.Errorf("the menu of %s holds %q, %d of them with a mark", c.name, menu.Items, menu.Marked)
		}

		p.run("duplicate it from its line", p.click(line+` [data-action="copy"]`))
		leadsToTheForm("the line")
	}

	p.chooseLanguage("de")
	p.goToAddress("faq")
	p.tickOf("#table-faq", "Toner smudges")
	p.waitEvaluates("what an article is for in German", whatTheTickedAreFor("#faq-list-card"),
		"1 ausgewählt | Duplizieren | Sammelaktion | CSV-Export | Ausgewählte löschen")
}

// What could not be kept is not begun: no asset like one of a class that takes no new one any more, or that the reader's roles
// do not maintain.
func TestNoAssetIsDuplicatedInAClassThatTakesNone(t *testing.T) {
	t.Parallel()

	const everything = "1 selected | Duplicate | Bulk action | CSV export | Delete selected"

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets + `
		await api('/general-catalog/' + classes.find((entry) => entry.name === 'hardware').id, { method: 'PUT', body: JSON.stringify({ valid: false }) });`)

	for _, reader := range []struct{ is, takes, takesNone, isFor string }{
		{"whoever keeps every class", "Erika laptop", "Printer", "1 selected | Bulk action | CSV export | Delete selected"},
		{"whoever keeps the places", "Harbour office", "Erika laptop", "1 selected | CSV export"},
	} {
		if reader.takes == "Harbour office" {
			p.becomeKeeperOfThePlaces()
		}

		p.goToAddress("assets?inUse=true")

		for name, isFor := range map[string]string{reader.takes: everything, reader.takesNone: reader.isFor} {
			p.waitForText("#table-asset tbody", name)
			p.tickOf("#table-asset", name)
			p.waitEvaluates("what "+name+" is for to "+reader.is, whatTheTickedAreFor("#asset-list-card"), isFor)
			p.run("tick it no more", p.click("#asset-list-card .bulk-clear"), chromedp.WaitNotVisible("#asset-list-card .bulk-bar", chromedp.ByQuery))
		}
	}
}
