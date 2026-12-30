//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A change is moved on as its states allow and given a work order, by which it
// is planned; the agent the work order is given to, who may only see changes,
// opens the same screen with nothing to change but the report, and reports.
func TestAChangeIsCarriedOutInWorkOrdersOnTheChangesScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.makeThroughTheAPI(`await send('/changes', { title: 'Replace the core switch' });`)

	const (
		state   = `document.querySelector('#change-facts dd')?.textContent ?? ''`
		planned = `[...document.querySelectorAll('#change-facts dt')].filter((name) => name.textContent === 'Planned')
			.map((name) => name.nextElementSibling.textContent).join()`
	)

	p.goToAddress("changes/1")
	p.waitEvaluates("the state of the change", state, "requested")
	p.waitEvaluates("when it is planned", planned, "")

	p.run("move it on", p.chooseOptionByText(`#form-change-move [name="stateId"]`, "pending approval"),
		p.click(`#form-change-move button[type="submit"]`))
	p.waitForText("#toast", "Change moved on")
	p.waitEvaluates("the state it was moved to", state, "pending approval")

	p.run("add a work order", p.click("#workorder-new"), chromedp.WaitVisible("#form-workorder", chromedp.ByID))
	p.run("plan it for the agent", p.chooseOptionByText(`#form-workorder [name="agentId"]`, "Erika"),
		chromedp.Evaluate(`(() => {
			const form = document.querySelector('#form-workorder');
			form.elements.title.value = 'Install the switch';
			form.elements.title.dispatchEvent(new Event('input', { bubbles: true }));
			setDateField(form.elements.plannedStartDay, '2026-12-01');
			form.elements.plannedStartTime.value = '08:00';
			setDateField(form.elements.plannedEndDay, '2026-12-01');
			form.elements.plannedEndTime.value = '12:00';
		})()`, nil), p.click("#workorder-submit"))
	p.waitForText("#toast", "Work order added")
	p.waitForText("#table-workorder tbody", "Install the switch")

	p.waitEvaluates("when the change is planned, once its one work order is", planned, "12/01/2026, 08:00 AM to 12/01/2026, 12:00 PM")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	// Nothing of the change stays in the document under the sign-in screen,
	// hidden or not, for whoever signs in next.
	if left := p.text("#view-change"); strings.Contains(left, "Replace the core switch") ||
		strings.Contains(left, "pending approval") || strings.Contains(left, "Install the switch") {
		t.Errorf("after the sign-out the change's screen still holds %q", left)
	}

	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("open the changes as the agent", p.click(`.tab[data-view="changes"]`),
		chromedp.WaitVisible("#itsmchange-card", chromedp.ByID))
	p.pressRowOf("#table-itsmchange", "Replace the core switch")
	p.waitForText("#change-heading", "Replace the core switch")
	p.run("open the work order", p.click(`#table-workorder tbody button.link`),
		chromedp.WaitVisible("#form-workorder", chromedp.ByID))

	var reader struct {
		Plan      bool     `json:"plan"`
		Report    bool     `json:"report"`
		Pressable []string `json:"pressable"`
	}

	p.evalJSON(`JSON.stringify({
		plan: document.querySelector('#workorder-plan').disabled,
		report: document.querySelector('#workorder-report').disabled,
		pressable: ['#change-actions', '#form-change-move', '#workorder-new', '#workorder-delete', '#workorder-submit']
			.filter((id) => document.querySelector(id).checkVisibility()),
	})`, &reader)

	if !reader.Plan || reader.Report || len(reader.Pressable) != 1 || reader.Pressable[0] != "#workorder-submit" {
		t.Errorf("the agent opens the work order as %+v; want the plan read only, the report open, "+
			"and only its own save to press", reader)
	}

	p.run("report on it", p.chooseOptionByText(`#form-workorder [name="stateId"]`, "accepted"),
		chromedp.Evaluate(`(() => {
			const form = document.querySelector('#form-workorder');
			form.elements.report.value = 'Racked and cabled.';
			form.elements.report.dispatchEvent(new Event('input', { bubbles: true }));
			form.elements.minutes.value = '45';
		})()`, nil), p.click("#workorder-submit"))
	p.waitForText("#toast", "Work order saved")
	p.waitForText("#table-workorder tbody", "45 minutes")
	p.waitForText("#table-workorder tbody", "accepted")
}
