//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A role says where it is used, on its screen: the form offers the contexts in
// the reader's language, a role made for the customers says so in the table,
// and a shipped role is shown with the context it ships with and nothing to
// change about it.
func TestARoleSaysWhereItIsUsedOnItsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	p.run("open the roles", p.openScreen("roles"), chromedp.WaitVisible("#table-roles", chromedp.ByID))

	var offered []string

	p.run("start a role", p.startCreating("role"))
	p.evalJSON(`JSON.stringify([...document.querySelector('#form-role select[name="usageContext"]').options]
		.map((option) => option.textContent))`, &offered)

	if strings.Join(offered, ", ") != "Agent, Kunde, Agent und Kunde" {
		t.Errorf("the role form offers the contexts %q", offered)
	}

	p.run("make a role for the customers",
		chromedp.SetValue(`#form-role input[name="name"]`, "Portal plus", chromedp.ByQuery),
		p.chooseOption(`#form-role select[name="usageContext"]`, "customer"),
		chromedp.Evaluate(`document.querySelector('#permission-list input[value="portal:use"]').click()`, nil),
		p.click("#role-submit"))
	p.waitForText("#table-roles tbody", "Portal plus")

	var row string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#table-roles tbody tr')]
		.find((tr) => tr.textContent.includes('Portal plus')).textContent)`, &row)

	if !strings.Contains(row, "Kunde") {
		t.Errorf("the new role's row reads %q; want it used by the customers", row)
	}

	var shipped struct {
		Context  string `json:"context"`
		Disabled bool   `json:"disabled"`
	}

	p.awaitJSON(`(async () => {
		const customer = (await api('/roles')).items.find((role) => role.name === 'customer');
		document.querySelector('#table-roles tbody tr[data-record="' + customer.id + '"] button.link').click();
		const choice = document.querySelector('#form-role select[name="usageContext"]');
		return { context: choice.value, disabled: choice.disabled };
	})()`, &shipped)

	if shipped.Context != "customer" || !shipped.Disabled {
		t.Errorf("the shipped customer role opens used by %q, changeable: %v; want the customers' and fixed",
			shipped.Context, !shipped.Disabled)
	}
}
