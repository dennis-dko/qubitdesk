//go:build browser

package browser

import "github.com/chromedp/chromedp"

// askForQueue asks, in a form's filter, for the tickets of the queue named:
// a first group of one condition, its field the queue, one of the queue chosen.
func (p *page) askForQueue(box, queue string) chromedp.Action {
	return chromedp.Evaluate(`(() => {
		const box = document.querySelector('`+box+`');
		box.querySelector('[data-filter-add-group]').click();
		const row = box.querySelector('.filter-condition:last-child');
		const field = row.querySelector('[data-filter-field]');
		field.value = 'queue';
		field.dispatchEvent(new Event('change', { bubbles: true }));
		const values = row.querySelector('[data-filter-value]');
		[...values.options].find((option) => option.textContent.includes('`+queue+`')).selected = true;
		values.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil)
}
