//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The setup wizard is shown on a first sign-in and has to be operable: it is
// the first thing an administrator meets.
func TestTheSetupWizardAppearsAndAdvances(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitGone("#login-screen")

	p.run("wait for the wizard", chromedp.WaitVisible("#setup-wizard", chromedp.ByID))

	if title := p.text("#setup-step-title"); title == "" {
		t.Error("the wizard should be showing a step")
	}

	// The database comes first, and it offers a way to settle it.
	if !p.visible("#setup-steps") {
		t.Error("the step trail should be visible")
	}

	progress := p.text("#setup-progress")
	if progress == "" {
		t.Error("the wizard should say where in it you are")
	}
}

// Finishing the wizard later is refused while a required step is outstanding,
// and the wizard says why rather than closing: closed, it would only come back,
// because dismissing settles the optional steps and nothing else.
//
// How many required steps are outstanding is the server's answer, which the
// page reads; it used to count them itself, with a copy of the server's rule.
func TestTheSetupWizardIsNotFinishedLaterWhileARequiredStepIsOutstanding(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitGone("#login-screen")

	p.run("wait for the wizard", chromedp.WaitVisible("#setup-wizard", chromedp.ByID))
	p.run("finish later", p.click("#setup-dismiss"))

	p.waitForText("#setup-error", "have to be settled first")

	if !p.visible("#setup-wizard") {
		t.Error("the wizard closed although the password and the timezone are still to settle")
	}
}
