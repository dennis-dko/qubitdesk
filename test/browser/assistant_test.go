//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/interface/mcp"
)

// The token card says how an AI assistant connects: the address this installation
// answers the Model Context Protocol at, the header a token travels in, and Claude
// Code's command with both - written from the page's own address, so it is right
// wherever the installation runs, and from the route the server registers.
//
// Shown to whoever may read tickets, which is what the assistant's tools reach -
// the administrator, whose role reaches every queue, included - and not to a role
// that reads none, which would be told how to connect something every tool
// refuses. In the time recording this was cloned from it was the other way round
// for the built-in administrator, who has no time of their own there.
func TestTheTokenCardSaysHowAnAssistantConnects(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.showView("settings")
	p.showTabOf("#token-card")

	if !p.visible("#token-assistant") {
		t.Fatal("the administrator, whose role reads the tickets of every queue, is not told how to connect an assistant")
	}

	var origin string

	p.evalJSON(`JSON.stringify(location.origin)`, &origin)

	address := origin + mcp.Path

	if got := p.text("#token-assistant-address"); got != address {
		t.Errorf("the card names %q as the assistant's address, want %q", got, address)
	}

	if got := p.text("#token-assistant-header"); got != "Authorization: Bearer <token>" {
		t.Errorf("the card gives the header as %q", got)
	}

	command := p.text("#token-assistant-command")

	for _, part := range []string{"claude mcp add --transport http qubitdesk " + address, `--header "Authorization: Bearer <token>"`} {
		if !strings.Contains(command, part) {
			t.Errorf("Claude Code's command reads %q, want it to carry %q", command, part)
		}
	}

	if status := p.askThePage("POST", "/roles",
		`JSON.stringify({ name: 'Controller', description: 'Reads the statistics', permissions: ['reports:read'] })`); status != "201" {
		t.Fatalf("creating the role answered %s", status)
	}

	p.createAccount(t, "carla@example.com", "carla-password-1", "Controller")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("carla@example.com", "carla-password-1")
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.showView("settings")
	p.showTabOf("#token-card")

	if p.visible("#token-assistant") {
		t.Error("an account that reads no tickets is told how to connect an assistant every tool would refuse")
	}
}
