//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A connection test's verdict is said in the language chosen after it.
//
// The verdict stays under its card for as long as the page does, and it was
// written once, in the language of the moment of the test: a language chosen on
// My account afterwards left "The connection works." under a German card. The
// directory preview beside it was drawn again on every change of language
// already, and says why in its own comment.
func TestAConnectionTestsVerdictFollowsTheLanguageChosenAfterIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")

	p.run("test the running connection", p.click("#datasource-test"))
	p.waitForText("#datasource-test-result", "It holds an installation of this version.")

	p.run("open My account", p.openFromTheAccount("settings"))
	p.showTabOf("#appearance-card")
	p.chooseLanguage("de")

	p.run("back to Settings", p.openFromTheAccount("admin"))
	p.showTabOf("#datasource-test-result")

	if said := p.text("#datasource-test-result"); said !=
		"Die Verbindung funktioniert. Sie enthält eine Installation dieser Version." {
		t.Errorf("after the change to German the verdict says %q", said)
	}
}
