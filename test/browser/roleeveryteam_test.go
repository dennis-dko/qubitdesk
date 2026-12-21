//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A role's reach into every team is chosen in its form and shown in its row: a
// role made to read every team says so in the reader's words, and opens again
// holding that reach.
func TestARolesReachIntoEveryTeamIsChosenAndShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	p.run("open the roles", p.openScreen("roles"), chromedp.WaitVisible("#table-roles", chromedp.ByID))
	p.run("make a role reading every team", p.startCreating("role"),
		chromedp.SetValue(`#form-role input[name="name"]`, "Every team", chromedp.ByQuery),
		p.chooseOption(`#form-role select[name="allTeams"]`, "read"),
		chromedp.Evaluate(`document.querySelector('#permission-list input[value="tickets:read"]').click()`, nil),
		p.click("#role-submit"))
	p.waitForText("#table-roles tbody", "Every team")

	var shown struct {
		Row   string `json:"row"`
		Words string `json:"words"`
	}

	p.evalJSON(`JSON.stringify({
		row: [...document.querySelectorAll('#table-roles tbody tr')]
			.find((tr) => tr.textContent.includes('Every team')).textContent,
		words: accessName('read'),
	})`, &shown)

	if !strings.Contains(shown.Row, shown.Words) {
		t.Errorf("the role's row reads %q; want it to say it %s", shown.Row, shown.Words)
	}

	var reach string

	p.run("open it again", chromedp.Evaluate(`[...document.querySelectorAll('#table-roles tbody tr')]
		.find((tr) => tr.textContent.includes('Every team')).querySelector('button.link').click()`, nil),
		chromedp.WaitVisible("#form-role", chromedp.ByID),
		chromedp.Value(`#form-role select[name="allTeams"]`, &reach, chromedp.ByQuery))

	if reach != "read" {
		t.Errorf("opened again, the role reaches every team as %q; want read", reach)
	}
}
