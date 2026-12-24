//go:build firefox

package firefox

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// What can be done with a ticket stands on one line in Firefox as well, the rest behind
// its ⋯. The page finds out by asking a box that does not scroll how wide what is in it
// is, and each browser answers that by a rule of its own.
func TestWhatATicketsLineHasNoRoomForWaitsBehindItsMenuInFirefox(t *testing.T) {
	const line = `document.querySelector('#ticket-actions')`

	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => {
		api('/queues').then(({ items }) => api('/tickets', { method: 'POST',
			body: JSON.stringify({ title: 'Alpha printer', queueId: items.find((queue) => queue.name === 'Service Desk').id, body: 'It broke.' }) }))
			.then((ticket) => { location.hash = '#tickets/' + ticket.id; });
		return true;
	})()`)
	b.waitFor(line+`.checkVisibility()`, "the ticket never opened")

	for _, card := range []struct {
		wide   string
		behind bool
	}{{"1000px", false}, {"420px", true}, {"1000px", false}} {
		b.eval(`(() => { document.querySelector('#ticket-detail').style.maxWidth = '` + card.wide + `'; return true; })()`)

		want := `=== 0`
		if card.behind {
			want = `> 0`
		}

		b.waitFor(line+`.querySelectorAll('.row-menu [data-for]').length `+want+` && `+line+`.scrollWidth <= `+line+`.clientWidth`,
			"in a card of "+card.wide+" the line of actions did not come to fit")
	}
}
