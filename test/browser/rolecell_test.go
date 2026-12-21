//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The roles in a user's row can be read, whole, and two accounts told apart.
//
// The row held a dropdown until an account came to hold several roles, and the
// dropdown took the width every field takes, all of its cell, so in German the
// two roles anybody is likely to compare both read "Benutze". The cell is text
// now, every role's title after the other, and what is asked is the same: that
// what it says is all there and not cut by its own column.
func TestTheRoleInAUsersRowCanBeRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.createAccount(t, "bo@example.com", "a-long-enough-password", "Ticket Agent")
	p.createAccount(t, "cleo@example.com", "a-long-enough-password", "Superuser")

	p.run("a desktop", chromedp.EmulateViewport(1600, 900))
	p.chooseLanguage("de")

	p.run("open the accounts", p.openScreen("users"),
		chromedp.WaitVisible("#table-users", chromedp.ByID),
		chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))

	var cells []struct {
		Email string `json:"email"`
		Roles string `json:"roles"`
		Cut   bool   `json:"cut"`
	}

	// The column is found by its heading, because a table whose rows can be
	// ticked carries a column for that in front.
	p.evalJSON(`JSON.stringify((() => {
		const heads = [...document.querySelectorAll('#table-users thead th')];
		const [mail, at] = ['field.email', 'field.roles'].map((key) => heads.findIndex((th) => th.dataset.i18n === key));

		return [...document.querySelectorAll('#table-users tbody tr')].map((row) => ({
			email: row.cells[mail].textContent.trim(),
			roles: row.cells[at].textContent.trim(),
			cut: row.cells[at].scrollWidth > row.cells[at].clientWidth + 1,
		}));
	})())`, &cells)

	var titles struct {
		Agent string `json:"agent"`
		Admin string `json:"admin"`
	}

	p.evalJSON(`JSON.stringify({ agent: roleTitle('Ticket Agent'), admin: roleTitle('Superuser') })`, &titles)

	want := map[string]string{"bo@example.com": titles.Agent, "cleo@example.com": titles.Admin}

	for _, cell := range cells {
		expected, listed := want[cell.Email]
		if !listed {
			continue
		}

		if cell.Roles != expected || cell.Cut {
			t.Errorf("%s's roles read %q, cut by their column: %v; want %q whole", cell.Email, cell.Roles, cell.Cut, expected)
		}

		delete(want, cell.Email)
	}

	if len(want) > 0 {
		t.Errorf("no row for %v among %+v", want, cells)
	}
}
