//go:build browser

package browser

import (
	"strings"
	"testing"
)

// Everything about the account leaves from My account as a ZIP, named in the
// reader's language, holding the account among its parts.
func TestEverythingAboutTheAccountLeavesFromMyAccount(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.showView("settings")
	p.showTabOf("#export-me")

	saved := p.takeDownloads()

	p.run("ask for everything", p.click("#export-me"))

	name, parts, _ := saved.archive()

	if !strings.HasPrefix(name, "everything-about-me-") {
		t.Errorf("the archive is called %q, want it to start with everything-about-me-", name)
	}

	for _, want := range []string{"about.json", "account.json", "api-tokens.json"} {
		if parts[want] == "" {
			t.Errorf("the archive holds nothing about the account as %s", want)
		}
	}
}
