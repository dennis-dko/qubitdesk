//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// The sentences the page says for the ways a request can break.
const (
	unreachable = "The server could not be reached. Check the connection and try again."
	tooSlow     = "The server did not answer in time. Please try again."
	internal    = "The request could not be completed."
)

// answerSearches looks through the knowledge base once for every answer named - broken, gone,
// late, refused - and each time waits until the page has said what came of it. What it would
// wait a minute for is given up at once.
func (p *page) answerSearches(answers ...string) {
	p.t.Helper()

	p.run("answer the searches", chromedp.Evaluate(`(() => {
		if (window.answersSearches) return;
		window.answersSearches = true;

		const server = window.fetch;
		const later = window.setTimeout;
		const notice = toast;
		const said = (status, error) => Promise.resolve(new Response(JSON.stringify({ error }),
			{ status, headers: { 'Content-Type': 'application/json' } }));

		toast = (message, kind, detail) => {
			notice(message, kind, detail);
			if (kind === 'error') window.nextAnswer = null;
		};
		window.setTimeout = (then, after, ...rest) =>
			later(then, after === 60000 && window.nextAnswer === 'late' ? 50 : after, ...rest);
		window.fetch = (url, options) => {
			const next = String(url).includes('/faq/articles') ? window.nextAnswer : null;

			if (next === 'gone') return Promise.reject(new TypeError('Failed to fetch'));
			if (next === 'refused') return said(400, { message: 'No article is looked for like that.' });
			if (next === 'broken') return said(500, { message: 'The request could not be completed.', detail: 'the disk is full', ref: 'A7F3C2' });
			if (next === 'late') return new Promise((resolve, reject) => {
				options.signal.addEventListener('abort', () => reject(options.signal.reason));
			});

			return server(url, options);
		};
	})()`, nil))

	for _, answer := range answers {
		p.run("the next answer", chromedp.Evaluate("void (window.nextAnswer = "+jsString(answer)+")", nil))
		p.submitSearch(`#form-faq-search [name="q"]`, "paper")
		p.waitUntil("nothing was said of a search that was "+answer, "window.nextAnswer === null")
	}
}

// What broke on the page stays at the bell once the notice of it has faded, the newest first
// and the same again in place of the last one: a server that failed, that could not be
// reached or that did not answer in time - not what it refused, which is an answer. A line
// shows the whole of it in a window of its own.
func TestWhatBrokeOnThePageStaysAtTheBell(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.run("the knowledge base", p.openScreen("faq"))
	p.waitEvaluates("the bell while nothing broke", theBell, "Notifications: 2 | blue/blue | Tickets (2), New: Scanner*, New: Printer*")

	p.answerSearches("broken", "gone", "late", "refused")
	p.waitEvaluates("what broke", theBell, "Notifications: 5, Errors (3) | red/red | Errors (3), "+
		strings.Join([]string{tooSlow, unreachable, internal}, ", ")+" | Tickets (2), New: Scanner*, New: Printer*")
	p.waitEvaluates("what it says as it is pointed at", `document.querySelector('#told-open').title`, "Notifications, Errors (3)")

	p.answerSearches("broken")
	p.waitEvaluates("the same again, once and as the newest", theBell, "Notifications: 5, Errors (3) | red/red | Errors (3), "+
		strings.Join([]string{internal, tooSlow, unreachable}, ", ")+" | Tickets (2), New: Scanner*, New: Printer*")

	p.run("open what broke", p.click("#told-open"), p.click("#told-menu .told-own .told-line"),
		chromedp.WaitVisible(".message-card", chromedp.ByQuery))
	p.waitGone("#told-menu")
	p.waitEvaluates("the whole of it", `(() => {
		const window = document.querySelector('.message-card');
		const [when, said] = window.querySelector('p').textContent.split(' – ');
		return [document.getElementById(window.getAttribute('aria-labelledby')).textContent, /\d/.test(when) ? 'when' : when, said,
			window.querySelector('.refusal-text').textContent.replace(/\s+/g, ' ')].join(' | ');
	})()`, "Error | when | "+internal+" | the disk is full Reference: A7F3C2")
	p.saveShot(t, "bell-failure.png")

	p.run("put it away", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".message-card")
	p.waitEvaluates("the focus back on the bell", "document.activeElement.id", "told-open")

	p.run("more than the bell holds", chromedp.Evaluate(`void Array.from({ length: 25 },
		(_, at) => toastFailure(Object.assign(new Error('It broke ' + at + '.'), { status: 500 })))`, nil))
	p.waitEvaluates("the newest twenty of it", `(() => {
		const lines = [...document.querySelectorAll('#told-menu .told-own .told-subject')].map((line) => line.textContent);
		return [document.querySelector('#told-open').title, lines.at(0), lines.at(-1)].join(' | ');
	})()`, "Notifications, Errors (20) | It broke 24. | It broke 5.")
}

// A batch deletion the server failed over stays at the bell as well, with the first row it
// failed over and all that the server said about it.
func TestABatchDeletionThatBrokeStaysAtTheBell(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.makeTokens([]string{"held-by-a-lock"})

	p.run("have the deletion fail", chromedp.Evaluate(`(() => {
		const server = window.fetch;
		window.fetch = (url, options) => options?.method === 'DELETE'
			? Promise.resolve(new Response(JSON.stringify({ error: { message: 'It broke.', detail: 'the row is locked', ref: 'A7F3C2' } }),
				{ status: 500, headers: { 'Content-Type': 'application/json' } }))
			: server(url, options);
	})()`, nil))
	p.run("delete what is ticked", p.click(`#table-tokens thead .pick-all`),
		chromedp.WaitVisible(".bulk-bar.shown", chromedp.ByQuery), p.click(`.bulk-bar.shown button.danger`),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery), p.click(`.confirm-actions button.danger`))

	p.waitEvaluates("what stays at the bell", `(() => {
		const line = document.querySelector('#told-menu .told-own .told-line');
		return line && [document.querySelector('#told-open').title,
			...['.told-subject', '.told-text'].map((part) => line.querySelector(part).textContent.replace(/\s+/g, ' '))].join(' | ');
	})()`, `Notifications, Errors (1) | Tokens not deleted: 1 – Label "held-by-a-lock": It broke. | the row is locked Reference: A7F3C2`)
}

// What broke is taken off the bell one by one or all at once, which leaves the menu open and
// the keyboard where it was, and an account that signs in next finds nothing of it.
func TestWhatBrokeIsTakenOffTheBell(t *testing.T) {
	t.Parallel()

	const focused = `document.activeElement.dataset.failure ?? (document.activeElement.dataset.removes || document.activeElement.id)`

	p := open(t)
	p.readyToldAgent()
	p.run("the knowledge base", p.openScreen("faq"))
	p.answerSearches("broken", "gone", "late")
	p.waitEvaluates("three of them", `document.querySelector('#told-open').title`, "Notifications, Errors (3)")

	p.run("open the bell from the keyboard", chromedp.Focus("#told-open", chromedp.ByQuery), chromedp.KeyEvent(kb.ArrowDown))
	p.waitEvaluates("the line it opens on", `document.activeElement.matches('.told-line') ? `+focused+` : document.activeElement.outerHTML`, tooSlow)
	p.run("go on to the second one's cross", chromedp.KeyEvent(strings.Repeat(kb.ArrowDown, 3)))
	p.waitEvaluates("the cross with the focus", `[document.activeElement.getAttribute('aria-label'), document.activeElement.dataset.removes, `+focused+`].join(' | ')`,
		"Remove | one | "+unreachable)

	p.run("remove it", chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("what is left", theBell, "Notifications: 4, Errors (2) | red/red | Errors (2), "+tooSlow+", "+internal+
		" | Tickets (2), New: Scanner*, New: Printer*")
	p.waitShown("#told-menu")
	p.waitEvaluates("the cross that stands there now", focused, internal)

	p.run("remove that one", chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("the cross that is left", focused, tooSlow)

	p.answerSearches("broken")
	p.waitEvaluates("one more while the bell is open", theBell, "Notifications: 4, Errors (2) | red/red | Errors (2), "+internal+", "+tooSlow+
		" | Tickets (2), New: Scanner*, New: Printer*")
	p.waitEvaluates("the focus where it was", focused, tooSlow)

	p.run("remove the rest at once", p.click(`#told-menu [data-removes="all"]`))
	p.waitEvaluates("the bell once nothing broke", theBell, "Notifications: 2 | blue/blue | Tickets (2), New: Scanner*, New: Printer*")
	p.waitShown("#told-menu")
	p.run("close the bell", chromedp.KeyEvent(kb.Escape))

	p.answerSearches("gone")
	p.waitEvaluates("one more", `document.querySelector('#told-open').title`, "Notifications, Errors (1)")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("the bell while nobody is signed in", `String(document.querySelector('#told').hidden)`, "true")
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.waitEvaluates("the bell of whoever signs in next", theBell, "Notifications: 2 | blue/blue | Tickets (2), New: Scanner*, New: Printer*")
}

// Everybody of the staff has a bell, because something can break for whoever reads no
// tickets as well - with nothing asked about tickets - and the last failure taken off it
// leaves the keyboard on the bell. A customer has none, whatever breaks.
func TestTheStaffHasABellAndACustomerHasNone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, workerEmail, workerPassword, "Agent User", "FAQ Reader")
	p.becomeCustomer()

	p.run("a request that breaks", chromedp.Evaluate(`void toastFailure(Object.assign(new Error('It broke.'), { status: 500 }))`, nil))
	p.waitForText("#toast", "It broke.")
	p.waitGone("#told")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("the knowledge base", p.openScreen("faq"))
	p.waitShown("#told-open")
	p.waitEvaluates("the bell of whoever reads no tickets", toldAtTheBell, "Notifications: 0 | Nothing yet. | ")

	p.recordWhatIsAsked()
	p.answerSearches("broken")
	p.waitEvaluates("what broke", theBell, "Notifications: 1, Errors (1) | red/red | Errors (1), "+internal)
	p.run("ask again", chromedp.Evaluate("refreshAll()", nil, awaitPromise))

	for _, asked := range p.whatWasAsked() {
		if strings.Contains(asked.URL, "/me/notifications") {
			t.Errorf("%s was asked for an account that reads no tickets", asked.URL)
		}
	}

	p.run("remove it from the keyboard", chromedp.Focus("#told-open", chromedp.ByQuery),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("nothing left", toldAtTheBell, "Notifications: 0 | Nothing yet. | ")
	p.waitEvaluates("the focus", "document.activeElement.id", "told-open")
	p.run("put the words away", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#told-menu")
}

// On a telephone what broke stands in More's sheet with the rest, its crosses wide enough
// for a thumb, and the window it opens fits the screen over the sheet.
func TestOnATelephoneWhatBrokeFitsTheScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.run("the knowledge base", p.openScreen("faq"))
	p.answerSearches("broken", "gone")
	p.run("something with more to say than a screen holds", chromedp.Evaluate(`void toastFailure(Object.assign(new Error('It broke.'),
		{ status: 500, refusal: { detail: Array.from({ length: 60 }, (_, at) => 'line ' + at).join('\n') } }))`, nil))
	p.waitEvaluates("what broke", `document.querySelector('#told-open').title`, "Notifications, Errors (3)")

	p.run("a small telephone", chromedp.EmulateViewport(360, 600, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitShown("#dock-news")
	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#told-open")
	p.run("open the bell", chromedp.Evaluate(`void document.querySelector('#told-open').click()`, nil))
	p.waitShown("#told-menu")

	if small := p.tooSmallToPress("#told"); len(small) > 0 {
		t.Errorf("these are too small to press with a thumb: %v", small)
	}

	p.waitEvaluates("nothing wider than the menu", `(() => {
		const menu = document.querySelector('#told-menu');
		return menu.scrollWidth <= menu.clientWidth ? 'yes' : menu.scrollWidth + ' in ' + menu.clientWidth;
	})()`, "yes")
	p.saveShot(t, "bell-failure-phone.png")

	p.run("open what broke", chromedp.Evaluate(`void document.querySelector('#told-menu .told-own .told-line').click()`, nil),
		chromedp.WaitVisible(".message-card", chromedp.ByQuery))
	p.waitEvaluates("the window within the screen", `(() => {
		const card = document.querySelector('.message-card');
		const box = card.getBoundingClientRect();
		return box.left >= 8 && box.right <= innerWidth - 8 && box.top >= 8 && box.bottom <= innerHeight - 8
			&& card.scrollWidth <= card.clientWidth && card.scrollHeight > card.clientHeight ? 'yes'
			: [box.left, box.right, box.top, box.bottom, card.scrollWidth, card.clientWidth, card.scrollHeight, card.clientHeight].map(Math.round).join(' ');
	})()`, "yes")
	p.saveShot(t, "bell-failure-window-phone.png")

	p.run("put it away", chromedp.Click(".message-card [data-shut]", chromedp.ByQuery))
	p.waitGone(".message-card")
	p.waitEvaluates("the sheet still open, the focus on the bell", "document.activeElement.id", "told-open")

	p.run("open it again", chromedp.Evaluate(`void document.querySelector('#told-open').click()`, nil),
		chromedp.Evaluate(`void document.querySelector('#told-menu .told-own .told-line').click()`, nil),
		chromedp.WaitVisible(".message-card", chromedp.ByQuery), chromedp.KeyEvent(kb.Escape))
	p.waitGone(".message-card")
	p.waitEvaluates("Escape has put away the window alone", "document.activeElement.id", "told-open")
	p.waitShown("#told-open")
}
