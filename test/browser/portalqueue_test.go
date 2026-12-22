//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Where the portal offers several queues, a customer opening a ticket is asked
// which one it is about; the choice is hidden until the portal's queues have
// said so, since it is no question where there is only one.
func TestThePortalAsksForAQueueWhereItOffersSeveral(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.awaitJSON(`api('/queues', { method: 'POST', body: JSON.stringify({ name: 'Facilities', portal: true }) })`, nil)
	p.becomeCustomer()

	p.run("open his tickets", p.click(`.tab[data-view="portal"]`),
		chromedp.WaitVisible("#form-portal-ticket", chromedp.ByID),
		chromedp.WaitVisible("#portal-queue-choice", chromedp.ByID))

	var offered int

	p.run("count the queues offered", chromedp.Evaluate(
		`[...document.querySelector('#form-portal-ticket [name="queueId"]').options].filter((o) => o.value).length`,
		&offered))

	if offered != 2 {
		t.Errorf("the portal offers %d queues to choose from, want the Service Desk and Facilities", offered)
	}
}
