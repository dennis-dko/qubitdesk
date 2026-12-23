//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// request is one the page made: where, and whether it said it made it by itself.
type request struct {
	URL        string  `json:"url"`
	Background *string `json:"background"`
}

// itself says whether the request says the page made it by itself.
func (r request) itself() bool {
	return r.Background != nil && *r.Background == "1"
}

// recordWhatIsAsked keeps what the page asks from now on, for whatWasAsked.
func (p *page) recordWhatIsAsked() {
	p.t.Helper()

	p.run("record what is asked", chromedp.Evaluate(`(() => {
		window.asked = [];
		const real = window.fetch;
		window.fetch = (input, init) => {
			const url = typeof input === 'string' ? input : input.url;
			const headers = new Headers(init?.headers ?? {});
			window.asked.push({ url, background: headers.get('X-Background-Request') });
			return real(input, init);
		};
		return 1;
	})()`, nil))
}

// nobodyIsThere leaves the page as somebody who went away a while ago left it.
func (p *page) nobodyIsThere() {
	p.t.Helper()

	p.run("nobody is there", chromedp.Evaluate(`void (lastTouched = -Infinity)`, nil))
}

// whatWasAsked is what the page asked since it was asked last.
func (p *page) whatWasAsked() []request {
	p.t.Helper()

	var asked []request

	p.run("read what was asked", chromedp.Evaluate(`window.asked.splice(0)`, &asked))

	return asked
}

// What the page asks by itself says so, and what somebody asks for does not.
//
// The server counts every request as the session being used unless it is told
// the page made it on its own, so an unmarked check on a timer keeps a session
// open on a screen nobody is at - the one the idle timeout is for. The minute's
// check is asked for here directly rather than waited for.
func TestThePageMarksTheRequestsItMakesByItself(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.recordWhatIsAsked()

	p.run("ask what the minute asks", chromedp.Evaluate(`void askWhetherTheScreenIsStillTrue()`, nil))
	p.atRest()

	checks := p.whatWasAsked()
	if len(checks) < 2 {
		t.Fatalf("the minute's check asked %v, want the rights and the maintenance", checks)
	}

	for _, request := range checks {
		if !request.itself() {
			t.Errorf("the minute's check asked %s without saying the page asked it by itself", request.URL)
		}
	}

	p.nobodyIsThere()
	p.run("somebody comes back and opens a screen", p.openScreen("tickets"))
	p.atRest()

	asked := p.whatWasAsked()
	if len(asked) == 0 {
		t.Fatal("a screen was opened, and nothing was asked for it")
	}

	for _, request := range asked {
		if request.itself() {
			t.Errorf("a request asked for on purpose, %s, was marked as the page's own", request.URL)
		}
	}
}

// What the page asks because of something nobody on it did - the announcement
// stream coming back after it dropped, an administrator switching maintenance on
// or off - is the page's own too, and says so.
//
// A screen left open on a network that drops for a moment now and then came
// back each time asking which version it was talking to, and that question
// counted as somebody being there: the session never went idle on the screen the
// idle timeout is for.
func TestThePageMarksWhatItAsksWhenTheStreamTellsItSomething(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	// The stream's first opening is the page's own request for it; only a later
	// one is the stream coming back, so the first has to have happened.
	p.waitEvaluates("the stream is open", `String(announcements?.readyState)`, "1")

	p.recordWhatIsAsked()

	p.run("the stream comes back, and maintenance is announced", chromedp.Evaluate(`(() => {
		announcements.dispatchEvent(new Event('open'));
		applyAnnouncement({ kind: 'instance.maintenance' });
		return 1;
	})()`, nil))

	p.waitUntil("both questions are asked", `window.asked.some((r) => r.url.includes('/api/v1/branding'))
		&& window.asked.some((r) => r.url.includes('/api/v1/maintenance'))`)
	p.atRest()

	asked := p.whatWasAsked()

	for _, request := range asked {
		if !strings.Contains(request.URL, "/api/v1/branding") && !strings.Contains(request.URL, "/api/v1/maintenance") {
			continue
		}

		if !request.itself() {
			t.Errorf("asked %s without saying the page asked it by itself", request.URL)
		}
	}
}

// The tickets the page reads again because one of them changed, and a widget it
// asks again because its time has come, are read by the page itself as well: what
// a colleague does all day kept a session open on a list nobody was at.
func TestThePageMarksTheTicketsItReadsAgainByItself(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const search = await send('/me/ticket-searches', { name: 'Printers', query: 'q=printer' });
		await send('/me/dashboard-widgets', { searchId: search.id, kind: 'list', title: '', rows: 5, refreshSeconds: 60 });
		await send('/me/dashboard-widgets', { searchId: search.id, kind: 'chart', title: '', rows: 5, breakdown: 'state' });`)

	p.recordWhatIsAsked()

	itself := func(what string, asks ...string) {
		t.Helper()

		for _, ask := range asks {
			p.waitUntil(what+" asks "+ask, fmt.Sprintf(`window.asked.some(({ url }) => url.includes(%q))`, ask))
		}

		p.atRest()

		for _, request := range p.whatWasAsked() {
			if !request.itself() {
				t.Errorf("%s asked %s without saying the page asked it by itself", what, request.URL)
			}
		}
	}

	const nudge = `applyAnnouncement({ kind: 'tickets.changed' })`

	p.run("open the overview", p.openScreen("overview"))
	p.waitShown("#overview-widgets .widget")
	p.atRest()
	p.whatWasAsked()

	p.nobodyIsThere()
	p.run("a ticket changes", chromedp.Evaluate(nudge, nil))
	itself("the overview", "/tickets/overview", "/tickets/breakdown", "/tickets?")

	p.run("a widget's time comes", chromedp.Evaluate(`(() => {
		for (const widget of cache.widgets) widget.filledAt = 0;
		refreshDueWidgets();
	})()`, nil))
	itself("a widget", "/tickets?")

	p.run("open the tickets", p.openScreen("tickets"))
	p.atRest()
	p.whatWasAsked()

	p.nobodyIsThere()
	p.run("another ticket changes", chromedp.Evaluate(nudge, nil))
	itself("the list", "/tickets/queues", "/tickets?")

	p.pickTeam("Service Desk")
	p.atRest()

	if asked := p.whatWasAsked(); len(asked) == 0 || slices.ContainsFunc(asked, request.itself) {
		t.Errorf("a team was picked, which asked %v, want its tickets asked for on purpose", asked)
	}
}
