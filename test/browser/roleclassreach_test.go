//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A role's reach into the asset classes is chosen in its form, one class at a
// time, and shown in its row: a role made to read one class names that class,
// and opens again holding it read.
func TestARolesReachIntoTheAssetClassesIsChosenAndShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	p.run("open the roles", p.openScreen("roles"), chromedp.WaitVisible("#table-roles", chromedp.ByID))
	p.run("start a role", p.startCreating("role"),
		chromedp.WaitVisible(`#role-classes select[data-class]`, chromedp.ByQuery))

	var class string

	p.run("make a role reading the first class",
		chromedp.SetValue(`#form-role input[name="name"]`, "One class", chromedp.ByQuery),
		chromedp.Evaluate(`(() => {
			const choice = document.querySelector('#role-classes select[data-class]');
			choice.value = 'read';
			choice.dispatchEvent(new Event('change', { bubbles: true }));
			return choice.dataset.class;
		})()`, &class),
		chromedp.Evaluate(`document.querySelector('#permission-list input[value="assets:read"]').click()`, nil),
		p.click("#role-submit"))
	p.waitForText("#table-roles tbody", "One class")

	var shown struct {
		Row   string `json:"row"`
		Words string `json:"words"`
	}

	p.evalJSON(`JSON.stringify({
		row: [...document.querySelectorAll('#table-roles tbody tr')]
			.find((tr) => tr.textContent.includes('One class')).textContent,
		words: catalogValueTitle(ciClasses.find((entry) => String(entry.id) === '`+class+`').name),
	})`, &shown)

	if !strings.Contains(shown.Row, shown.Words) {
		t.Errorf("the role's row reads %q; want it to name the class %s", shown.Row, shown.Words)
	}

	var level string

	p.run("open it again", chromedp.Evaluate(`[...document.querySelectorAll('#table-roles tbody tr')]
		.find((tr) => tr.textContent.includes('One class')).querySelector('button.link').click()`, nil),
		chromedp.WaitVisible("#form-role", chromedp.ByID),
		chromedp.Value(`#role-classes select[data-class="`+class+`"]`, &level, chromedp.ByQuery))

	if level != "read" {
		t.Errorf("opened again, the role reaches its class as %q; want read", level)
	}
}
