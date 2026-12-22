//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// Every account hangs on a contact, and the contacts list says so: the
// administrator's own contact reads as an account of the staff's, its row
// offers no portal, and correcting it holds its name and address, which are
// the account's, while saying why.
func TestAnAccountsContactReadsAsTheStaffsOnTheContactsList(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the customers", p.click(`.tab[data-view="customers"]`),
		chromedp.WaitVisible("#table-contact", chromedp.ByID))
	p.waitForText("#table-contact tbody", harness.AdminEmail)

	var row struct {
		Text   string `json:"text"`
		Portal bool   `json:"portal"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const row = [...document.querySelectorAll('#table-contact tbody tr')]
			.find((tr) => tr.textContent.includes('`+harness.AdminEmail+`'));
		return { text: row.textContent, portal: Boolean(row.querySelector('[data-action^="portal-"]')) };
	})())`, &row)

	if row.Portal {
		t.Errorf("the administrator's contact offers the portal: %q", row.Text)
	}

	p.run("correct the administrator's contact", chromedp.Evaluate(`[...document.querySelectorAll('#table-contact tbody tr')]
		.find((tr) => tr.textContent.includes('`+harness.AdminEmail+`')).querySelector('[data-action="edit"]').click()`, nil))
	p.waitForValue(`#form-contact [name="id"]`)

	var held struct {
		Locked []bool `json:"locked"`
		Said   bool   `json:"said"`
	}

	p.evalJSON(`JSON.stringify({
		locked: ['firstName', 'lastName', 'email'].map((name) => document.querySelector('#form-contact').elements[name].readOnly),
		said: !document.querySelector('#contact-follows-account').hidden,
	})`, &held)

	if len(held.Locked) != 3 || !held.Locked[0] || !held.Locked[1] || !held.Locked[2] || !held.Said {
		t.Errorf("correcting the administrator's contact holds %v and says so: %v; want the name and address held",
			held.Locked, held.Said)
	}
}
