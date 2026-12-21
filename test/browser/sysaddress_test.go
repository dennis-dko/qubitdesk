//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A system address is set up on the communication screen with the queue it
// takes mail into, corrected there, chosen by a queue to send from - where the
// queue form shows it under its name - and is not deleted while the queue
// sends from it, the refusal saying so in the reader's words.
func TestASystemAddressIsSetUpAndChosenByAQueue(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.openScreen("communication"), p.startCreating("sysaddress"))
	p.run("set the address up",
		chromedp.SetValue(`#form-sysaddress [name="email"]`, "Support@Example.com", chromedp.ByQuery),
		chromedp.SetValue(`#form-sysaddress [name="displayName"]`, "Example Support", chromedp.ByQuery),
		p.chooseOptionByText(`#form-sysaddress [name="queueId"]`, "Service Desk"),
		p.click("#sysaddress-submit"))
	p.waitForText("#table-sysaddress tbody", "support@example.com")

	if row := p.text("#table-sysaddress tbody"); !strings.Contains(row, "Example Support") || !strings.Contains(row, "Service Desk") {
		t.Errorf("the addresses read %q; want it with its name and the queue it takes mail into", row)
	}

	p.run("correct it", p.click(`#table-sysaddress tbody [data-action="edit"]`),
		chromedp.WaitVisible("#sysaddress-cancel", chromedp.ByID),
		chromedp.SetValue(`#form-sysaddress [name="displayName"]`, "Example Help", chromedp.ByQuery),
		p.chooseOption(`#form-sysaddress [name="queueId"]`, ""),
		p.click("#sysaddress-submit"))
	p.waitForText("#table-sysaddress tbody", "Example Help")

	if row := p.text("#table-sysaddress tbody"); !strings.Contains(row, "the mailbox's team") {
		t.Errorf("the corrected address reads %q; want its mail left to the mailbox's team", row)
	}

	p.run("open the ticket setup", p.openScreen("ticketsetup"), chromedp.WaitVisible("#table-queue", chromedp.ByID))
	p.waitForText("#table-queue tbody", "Service Desk")
	p.pressInQueueRow("Service Desk", "button.link:not(.danger)")
	p.run("the form holds the desk", chromedp.WaitVisible("#queue-cancel", chromedp.ByID),
		p.chooseOptionByText(`#form-queue [name="systemAddressId"]`, "Example Help <support@example.com>"),
		p.click("#queue-submit"))
	p.waitGone("#queue-cancel")

	// The row is drawn again once the save has landed, and the form goes away
	// before that; pressed in between, it opens the desk as it was.
	p.settled()

	p.pressInQueueRow("Service Desk", "button.link:not(.danger)")
	p.run("the form holds the desk again", chromedp.WaitVisible("#queue-cancel", chromedp.ByID))

	var sender string

	p.run("read what it sends from", chromedp.Evaluate(`(() => {
		const choice = document.querySelector('#form-queue [name="systemAddressId"]');
		return choice.options[choice.selectedIndex].textContent;
	})()`, &sender))

	if sender != "Example Help <support@example.com>" {
		t.Errorf("the desk sends from %q; want the address it was given", sender)
	}

	p.run("let it go", p.click("#queue-cancel"))

	p.run("try to delete the address", p.openScreen("communication"),
		chromedp.WaitVisible("#table-sysaddress", chromedp.ByID),
		p.click(`#table-sysaddress tbody button.danger`),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
		p.click(".confirm-actions button.danger"))

	p.waitForText("#toast", `send from "support@example.com"`)
}
