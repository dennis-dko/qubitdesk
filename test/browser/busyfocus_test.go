//go:build browser

package browser

import (
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// A button turned off while its request runs gives the focus back afterwards.
//
// A focused button that becomes disabled loses the focus to the page. Somebody
// who pressed "Check for updates" from the keyboard was afterwards nowhere, and
// the next Tab began again at the top of the page. The installer had the same
// fault, found first.

// focusAfterPressing presses a button from the keyboard and answers where the
// focus is once the button is back in service.
func (p *page) focusAfterPressing(button string) string {
	p.t.Helper()

	p.run("press "+button+" from the keyboard",
		chromedp.Focus(button, chromedp.ByQuery),
		chromedp.KeyEvent(kb.Enter))

	return p.focusOnceBack(button)
}

// focusOnceBack waits for a button to come back into service and answers where
// the focus is then.
func (p *page) focusOnceBack(button string) string {
	p.t.Helper()

	var back bool

	deadline := time.Now().Add(waitPatience)

	for time.Now().Before(deadline) {
		p.run("is "+button+" back", chromedp.Evaluate(
			`!document.querySelector('`+button+`').disabled`, &back))

		if back {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	if !back {
		p.t.Fatalf("%s never came back into service", button)
	}

	return p.whereFocusIs(button)
}

// whereFocusIs answers where the focus is: button itself while the element it
// selects holds it, and otherwise the id or the tag of whatever does.
func (p *page) whereFocusIs(button string) string {
	p.t.Helper()

	var focused string

	p.run("where is the focus", chromedp.Evaluate(`(() => {
		const focused = document.activeElement;
		if (focused && focused === document.querySelector('`+button+`')) return '`+button+`';
		return focused?.id ? '#' + focused.id : (focused?.tagName ?? '').toLowerCase();
	})()`, &focused))

	return focused
}

func TestCheckingForUpdatesGivesTheFocusBack(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.settleReleaseWatch()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="operation"]`),
		chromedp.WaitVisible("#update-check", chromedp.ByID))

	// An answer that takes a moment, as a feed on the other side of the world does.
	p.run("answer the check slowly", chromedp.Evaluate(`
		(() => {
			const server = api;
			api = (path, options) => path === '/settings/update/check'
				? new Promise((resolve) => setTimeout(() => resolve({ running: 'v1.0.0',
					latest: 'v1.0.0', newer: false, enabled: true, comparable: true,
					installable: true, available: true, restartable: true }), 300))
				: server(path, options);
			return 1;
		})()`, nil))

	if focused := p.focusAfterPressing("#update-check"); focused != "#update-check" {
		t.Errorf("after the check the focus is on %q rather than on the button that was "+
			"pressed", focused)
	}
}
