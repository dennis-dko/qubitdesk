//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A search saved from the ticket list with its switch on is shared: its owner
// can stop sharing it from where it is chosen, and another agent is offered it
// under its owner's name among the searches the other agents share - to run,
// with nothing offered to share or delete it.
func TestASearchSharedFromTheTicketListIsOfferedToTheOtherAgents(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.run("keep the search, shared", chromedp.SendKeys(`#form-ticket-saved [name="name"]`, "Open", chromedp.ByQuery),
		p.click(`#form-ticket-saved [name="shared"]`),
		p.click(`#form-ticket-saved button[type="submit"]`))
	p.waitForText("#toast", "Search saved.")
	p.waitEvaluates("the owner offered to stop sharing it", `document.querySelector('#ticket-saved-share').checkVisibility()
		? document.querySelector('#ticket-saved-share').textContent : ''`, "stop sharing it")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settleWelcome()

	// The searches the other agents share include Ticket Substitute, which an
	// installation shares in the built-in administrator's name from its first
	// day; what is asked here is that the one this case shared is offered too.
	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitEvaluates("the shared search offered under its owner's name", `(() => {
		const group = document.querySelector('#form-ticket-saved [name="saved"] optgroup');
		return group ? [...group.querySelectorAll('option')].map((option) => option.textContent)
			.filter((name) => !name.startsWith('Ticket Substitute ')).join('|') : '';
	})()`, "Open – System Administrator")

	var offered struct {
		Share  bool `json:"share"`
		Delete bool `json:"delete"`
	}

	p.run("choose it", chromedp.Evaluate(`(() => {
		const select = document.querySelector('#form-ticket-saved [name="saved"]');
		select.value = [...select.querySelectorAll('optgroup option')]
			.find((option) => option.textContent === 'Open – System Administrator').value;
		select.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))
	p.evalJSON(`JSON.stringify({
		share: document.querySelector('#ticket-saved-share').checkVisibility(),
		delete: document.querySelector('#ticket-saved-delete').checkVisibility(),
	})`, &offered)

	if offered.Share || offered.Delete {
		t.Errorf("another agent's shared search offers sharing %v and deleting %v; want neither",
			offered.Share, offered.Delete)
	}
}
