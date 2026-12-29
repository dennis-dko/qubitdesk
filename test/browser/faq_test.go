//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A category of the knowledge base, made on its card under Settings, is refused its deletion while
// an article is filed under it.
func TestACategoryHoldingAnArticleIsNotDeleted(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("make a category", p.openScreen("faqsetup"), p.startCreating("faq-category"),
		chromedp.SetValue(`#form-faq-category [name="name"]`, "Printers", chromedp.ByQuery),
		p.click("#faq-category-submit"))
	p.waitForText("#table-faq-category tbody", "Printers")
	p.makeThroughTheAPI(`await send('/faq/articles', { title: 'Toner smudges', body: 'Shake the cartridge.',
		categoryId: cache.faqCategories.find(({ name }) => name === 'Printers').id });`)

	p.run("try to delete its category", chromedp.Evaluate(`[...document.querySelectorAll('#table-faq-category tbody tr')]
		.find((row) => row.textContent.includes('Printers')).querySelector('button.danger').click()`, nil),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
		p.click(`.confirm-actions button.danger`))
	p.waitForText("#toast", "are filed under")

	if !strings.Contains(p.text("#table-faq-category tbody"), "Printers") {
		t.Error("the category holding an article was deleted")
	}
}
