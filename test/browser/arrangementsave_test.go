//go:build browser

package browser

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// A tile moved again while the save of its last move is still on its way is kept
// on the account where it ended, not where it passed through.
//
// Every move is kept on the account as it is made, so that the telephone shows what
// was arranged at the desk. Sent side by side, the saves could land in either order
// and the account kept whichever came last; and a move back to an arrangement whose
// save was still on its way was not sent at all, because a write already on its
// way is not sent a second time - so a tile moved down, up and down again inside
// one answer stood second on the screen and first on the account. The first save's
// answer is held back here until the moves are made, which forces the order a slow
// connection leaves to chance.
func TestATileMovedWhileItsLastMoveIsOnItsWayIsKeptWhereItEnded(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the greeting", p.click("#app-title"),
		chromedp.WaitVisible("#glance-version", chromedp.ByID))
	p.waitShown("#glance-changes")
	p.run("customize the dashboard", p.click("#dashboard-edit"))

	// The first save reaches the server; its answer reaches the page once let
	// through.
	p.awaitJSON(`(() => {
		const real = window.fetch;
		let first = true;
		window.fetch = async (url, options) => {
			const answer = await real(url, options);
			if (first && options?.method === 'PUT' && String(url).endsWith('/me/dashboard')) {
				first = false;
				await new Promise((letThrough) => { window.letTheAnswerThrough = letThrough; });
			}
			return answer;
		};
		return true;
	})()`, nil)

	p.run("move the version down", chromedp.Focus("#tile-grip-version", chromedp.ByID),
		chromedp.KeyEvent(kb.ArrowDown))

	p.waitFor("the first move to be kept and its answer held", func() bool {
		var held bool

		p.awaitJSON(`typeof window.letTheAnswerThrough === 'function'`, &held)

		return held
	})

	p.run("move it back up, and down again", chromedp.KeyEvent(kb.ArrowUp), chromedp.KeyEvent(kb.ArrowDown))

	var shown string

	p.run("read the order on the screen", chromedp.Evaluate(`[...document.querySelectorAll('#dashboard > .tile')]
		.slice(0, 2).map((tile) => tile.dataset.tile).join(',')`, &shown))

	if shown != "backup,version" {
		t.Fatalf("after down, up and down on the version's handle the tiles stand %q", shown)
	}

	p.awaitJSON(`(window.letTheAnswerThrough(), true)`, nil)

	var kept string

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		p.awaitJSON(`(async () => (await api('/me')).user.dashboard.slice(0, 2).join(','))()`, &kept)

		if kept == shown {
			return
		}
	}

	t.Errorf("the screen shows the tiles as %q and the account keeps them as %q", shown, kept)
}
