//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A change is moved on as its states allow and given a work order, by which it
// is planned; the agent the work order is given to, who may only see changes,
// opens the same screen with nothing to do on it but to report on that work
// order, whose plan is read beside the report rather than asked for.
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

	p.run("add a work order", p.click("#change-new-workorder"), chromedp.WaitVisible("#form-workorder", chromedp.ByID))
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

	p.waitEvaluates("when the change is planned, once its one work order is", planned, "12/01/2026, 08:00 AM to 12:00 PM")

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
	p.waitEvaluates("what the agent can do on the change's screen", `[...document.querySelectorAll('#view-change :is(button, select, input)')]
		.filter((control) => control.checkVisibility() && !control.closest('thead, .record-head > .row:not(#change-actions)'))
		.map((control) => control.dataset.action ?? control.getAttribute('aria-label') ?? control.textContent).join(' | ')`,
		"Change information | Linked objects (0) | Select: 1 – Install the switch | edit | Work order 1 – Install the switch in full")
	p.run("report on the work order", p.click(`#table-workorder tbody [data-action="edit"]`),
		chromedp.WaitVisible("#form-workorder", chromedp.ByID))
	p.waitEvaluates("what is asked of the agent", `[...document.querySelector('#form-workorder').elements]
		.filter((field) => field.checkVisibility() && !field.matches(':disabled, fieldset, button, [type="date"]')).map((field) => field.name || field.getAttribute('aria-label')).join(' | ')`,
		"stateId | Actual start | actualStartTime | Actual end | actualEndTime | minutes | report")

	var plan [][]string

	p.evalJSON(strings.ReplaceAll(factsShown, "#ticket-facts", "#workorder-facts"), &plan)

	if want := [][]string{{"Plan", "Work order type: work order", "Planned: 12/01/2026, 08:00 AM to 12:00 PM"}}; !slices.EqualFunc(plan, want, slices.Equal[[]string]) {
		t.Errorf("the agent reads of the plan\n%q\nwant\n%q", plan, want)
	}

	p.run("report on it", p.chooseOptionByText(`#form-workorder [name="stateId"]`, "accepted"),
		chromedp.Evaluate(`(() => {
			const form = document.querySelector('#form-workorder');
			form.elements.report.value = 'Racked and cabled.';
			form.elements.report.dispatchEvent(new Event('input', { bubbles: true }));
			form.elements.minutes.value = '45';
		})()`, nil), p.click("#workorder-submit"))
	p.waitForText("#toast", "Work order saved")
	p.waitForText("#table-workorder tbody", "45 min")
	p.waitForText("#table-workorder tbody", "accepted")
}
