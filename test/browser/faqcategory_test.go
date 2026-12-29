//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The headings the articles are filed under are set up, so they stand under Settings:
// whoever keeps them and reads no article is led to them from there and adds one, and is
// offered no knowledge base, whose screen keeps to the articles.
func TestWhoKeepsTheCategoriesAloneIsLedToThemUnderSettings(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/faq/categories', { name: 'Printers' });
		await send('/roles', { name: 'librarian', permissions: ['faqcategories:write'] });`)
	p.run("open the knowledge base", p.openScreen("faq"))
	p.waitShown("#faq-list-card")

	if p.visible("#faq-category-card") {
		t.Error("the articles' screen shows how the categories are set up")
	}

	p.becomeColleague("librarian", "Agent User")

	if p.visible(`#tabs > .tab[data-view="faq"]`) {
		t.Error("somebody who may read no article is offered the place they are listed at")
	}

	p.run("open Settings from the menu", p.click("#who"),
		p.click(`#account-places .tab[data-view="administration"]`))
	p.waitShown("#faq-category-card")
	p.waitForText("#table-faq-category tbody", "Printers")

	p.run("add one under it", p.startCreating("faq-category"),
		chromedp.SetValue(`#form-faq-category [name="name"]`, "Toner", chromedp.ByQuery),
		p.chooseOptionByText(`#form-faq-category [name="parentId"]`, "Printers"),
		p.click("#faq-category-submit"))
	p.waitForText("#table-faq-category tbody", "Printers › Toner")
}
