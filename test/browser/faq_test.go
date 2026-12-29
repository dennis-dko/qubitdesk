//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The knowledge base is searched on its screen by the words of its articles, not those of their
// titles alone, each saying who may read it, and a category made on its card under Settings is
// refused its deletion while an article is filed under it.
func TestTheKnowledgeBaseIsFiledAndSearchedOnItsScreens(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("make a category", p.openScreen("faqsetup"), p.startCreating("faq-category"),
		chromedp.SetValue(`#form-faq-category [name="name"]`, "Printers", chromedp.ByQuery),
		p.click("#faq-category-submit"))
	p.waitForText("#table-faq-category tbody", "Printers")
	p.makeThroughTheAPI(`await send('/faq/articles', { title: 'Toner smudges', body: 'Shake the cartridge.', visibility: 'external',
		categoryId: cache.faqCategories.find(({ name }) => name === 'Printers').id });`)
	p.run("open the knowledge base", p.openScreen("faq"))

	for _, c := range []struct{ word, finds string }{
		{"CARTRIDGE", "customers signed in, and the staff"}, {"monitor", "Nothing found."}, {"toner", "Toner smudges"},
	} {
		p.submitSearch(`#form-faq-search [name="q"]`, c.word)
		p.waitForText("#table-faq tbody", c.finds)
	}

	p.run("try to delete its category", p.openScreen("faqsetup"), chromedp.Evaluate(`[...document.querySelectorAll('#table-faq-category tbody tr')]
		.find((row) => row.textContent.includes('Printers')).querySelector('button.danger').click()`, nil),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
		p.click(`.confirm-actions button.danger`))
	p.waitForText("#toast", "are filed under")

	if !strings.Contains(p.text("#table-faq-category tbody"), "Printers") {
		t.Error("the category holding an article was deleted")
	}
}
