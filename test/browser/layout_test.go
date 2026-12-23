//go:build browser

package browser

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The bar is one line where it fits and two where it does not, and nothing on
// it lies on top of anything else.
//
// One line, as the design the maintainer chose on 2026-11-27 has it: the title
// at the left, the places to go beside it and the account at the right. Where
// the places to go do not fit there - an administrator's, on a laptop - they
// take a line of their own, centred under a centred title, which is what the
// bar always did. fitTheBar decides by measuring, so this asks the browser
// rather than a width.
func TestTheBarIsOneLineWhereItFitsAndTwoWhereItDoesNot(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, "both@example.com", "a-long-enough-password", "Superuser")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("both@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()

	type box struct {
		Left   float64 `json:"left"`
		Right  float64 `json:"right"`
		Top    float64 `json:"top"`
		Bottom float64 `json:"bottom"`
	}

	var bar struct {
		Bar      box    `json:"bar"`
		Title    box    `json:"title"`
		Tabs     box    `json:"tabs"`
		Who      box    `json:"who"`
		Rows     int    `json:"rows"`
		Overlaps string `json:"overlaps"`
	}

	read := func(where string) {
		t.Helper()

		p.awaitJSON(`(async () => {
			// Laid out again once the window has its new width.
			await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

			const rect = (selector) => {
				const r = document.querySelector(selector).getBoundingClientRect();

				return { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
			};

			const parts = [...document.querySelectorAll('.topbar-row > *')]
				.filter((part) => !part.hidden && part.getBoundingClientRect().width > 0)
				.map((part) => ({ name: part.id || part.className || part.tagName, box: part.getBoundingClientRect() }));
			const clashes = [];

			for (let i = 0; i < parts.length; i++) {
				for (let j = i + 1; j < parts.length; j++) {
					const a = parts[i].box;
					const b = parts[j].box;

					if (a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1) {
						clashes.push(parts[i].name + '/' + parts[j].name);
					}
				}
			}

			return {
				bar: rect('.topbar'),
				title: rect('#app-title'),
				tabs: rect('#tabs'),
				who: rect('#who'),
				rows: new Set([...document.querySelectorAll('#tabs .tab')].filter((tab) => !tab.hidden)
					.map((tab) => Math.round(tab.getBoundingClientRect().top))).size,
				overlaps: clashes.join(', '),
			};
		})()`, &bar)

		if bar.Overlaps != "" {
			t.Errorf("%s: these lie on top of each other on the bar: %s", where, bar.Overlaps)
		}
	}

	middle := func(b box) float64 { return (b.Left + b.Right) / 2 }
	height := func(b box) float64 { return (b.Top + b.Bottom) / 2 }

	// Wide: one line, the places to go between the title and the account.
	p.run("a wide window", chromedp.EmulateViewport(1600, 900))
	read("1600px")

	if bar.Rows != 1 {
		t.Errorf("1600px: the places to go are spread over %d lines", bar.Rows)
	}

	if bar.Tabs.Left < bar.Title.Right || bar.Tabs.Right > bar.Who.Left {
		t.Errorf("1600px: the places to go run from %.0f to %.0f, want them between the title (ending %.0f) and the account (starting %.0f)",
			bar.Tabs.Left, bar.Tabs.Right, bar.Title.Right, bar.Who.Left)
	}

	if math.Abs(height(bar.Tabs)-height(bar.Title)) > 4 || math.Abs(height(bar.Who)-height(bar.Title)) > 4 {
		t.Errorf("1600px: the title, the places to go and the account stand at %.0f, %.0f and %.0f, want one line",
			height(bar.Title), height(bar.Tabs), height(bar.Who))
	}

	// A laptop: an administrator's places beside the title and the account do not
	// fit, so they take a line of their own, centred, under a title in the middle.
	p.run("a laptop", chromedp.EmulateViewport(920, 800))
	read("920px")

	if bar.Tabs.Top < bar.Title.Bottom {
		t.Errorf("920px: the places to go start at %.0f, beside the title rather than under it (ending %.0f)",
			bar.Tabs.Top, bar.Title.Bottom)
	}

	barMiddle := middle(bar.Bar)

	if math.Abs(middle(bar.Tabs)-barMiddle) > 2 || math.Abs(middle(bar.Title)-barMiddle) > 2 {
		t.Errorf("920px: the places to go are centred at %.0f and the title at %.0f, and the bar at %.0f",
			middle(bar.Tabs), middle(bar.Title), barMiddle)
	}

	// A telephone, where the places to go are in the drawer: only the row is left.
	p.run("a telephone", chromedp.EmulateViewport(390, 760))
	read("390px")
}

// Nothing on any screen is wider than the screen.
//
// A page that can be dragged sideways on a telephone is the plainest failure of
// a responsive layout, and this one could be. The nine navigation points were a
// row that did not wrap, scrolling inside itself - except the bar was as wide as
// the row and the window scrolled in its place. Measured at 50px too wide on a
// 390px screen and 80px on a 360px one, on every screen in the application.
//
// What fixed it is that the row is not there below the breakpoint any more; see
// the case below.
func TestNothingIsWiderThanTheScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Every screen the administrator is offered, in both languages. That is the
	// claim above, and it is not what this case checked: it walked four screens as
	// an ordinary account, so the role editor was never measured - and its
	// permission ids ran 15px past a 320px screen on the CI runner's fonts, found
	// only because the guided tour stops there. Read off the tabs rather than
	// listed, so a screen added later is measured without anybody remembering to.
	var views []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('.tab[data-view]')]
		.map((tab) => tab.dataset.view))`, &views)

	if len(views) < 4 {
		t.Fatalf("the administrator is offered %d screens; the tabs are being read wrongly", len(views))
	}

	p.everyScreenFits(t, "the administrator", views)
	p.chooseLanguage("de")
	p.everyScreenFits(t, "the administrator, in German", views)

	p.becomeWorker()
	p.everyScreenFits(t, "an ordinary account", []string{"welcome", "settings"})
}

// everyScreenFits opens each screen at every width from a desktop down to the
// smallest telephone and reports the ones wider than the window, then goes back
// to a desktop, where the language picker is not folded away.
func (p *page) everyScreenFits(t *testing.T, who string, views []string) {
	t.Helper()

	for _, width := range []int64{1440, 1024, 820, 600, 480, 390, 360, 320} {
		p.run("resize", chromedp.EmulateViewport(width, 900))

		for _, view := range views {
			p.run("open "+view, chromedp.Evaluate(
				fmt.Sprintf("switchView(%q)", view), nil))

			var over float64

			p.evalJSON(`JSON.stringify(
				document.documentElement.scrollWidth - document.documentElement.clientWidth)`,
				&over)

			if over > 1 {
				t.Errorf("as %s, at %dpx the %s screen is %.0fpx wider than the window",
					who, width, view, over)
			}
		}
	}

	p.run("back to a desktop", chromedp.EmulateViewport(1280, 900))
}

// The navigation folds into one control on a screen too narrow to hold it.
//
// Nine points do not fit beside anything on a telephone. As a row that scrolled
// sideways they showed three and hid six, with nothing on screen to say the
// others were there.
func TestTheNavigationFoldsAwayOnASmallScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Wide: the points are on screen and there is nothing to open.
	p.run("a wide window", chromedp.EmulateViewport(1440, 900))

	if p.visible("#nav-toggle") {
		t.Error("a wide screen offers a way to open a navigation that is already open")
	}

	if !p.visible(`#tabs .tab[data-view="customers"]`) {
		t.Error("the points are not on screen at 1440px")
	}

	// Narrow: folded away, behind one control.
	p.run("a telephone", chromedp.EmulateViewport(390, 760))

	if !p.visible("#nav-toggle") {
		t.Fatal("a telephone has no way to reach the navigation")
	}

	if p.visible(`#tabs .tab[data-view="customers"]`) {
		t.Error("the points are still on screen on a telephone, where they do not fit")
	}

	// Opening shows all of them, as a list rather than a row that hides six.
	p.run("open the menu", p.click("#nav-toggle"))

	var shown struct {
		Count   int    `json:"count"`
		Rows    int    `json:"rows"`
		Says    string `json:"says"`
		Overrun bool   `json:"overrun"`
	}

	// Shown rather than not hidden: a place the dock holds is left out of More by
	// the stylesheet, and the administrator's dock holds three, which stood at
	// the top of the window as one line of three.
	p.evalJSON(`JSON.stringify((() => {
		const tabs = [...document.querySelectorAll('#tabs .tab')].filter((t) => t.checkVisibility());
		const tops = new Set(tabs.map((t) => Math.round(t.getBoundingClientRect().top)));
		const doc = document.documentElement;

		return {
			count: tabs.length,
			rows: tops.size,
			says: document.querySelector('#nav-toggle').getAttribute('aria-expanded'),
			overrun: doc.scrollWidth > doc.clientWidth + 1,
		};
	})())`, &shown)

	// However many this account may see - My account and Settings went behind
	// the round mark, and an agent has fewer places than an administrator. The
	// claim is about how they are laid out, not how many there are.
	if shown.Count < 2 {
		t.Fatalf("the menu holds %d points", shown.Count)
	}

	// One per line: a row that scrolls is what this replaced.
	if shown.Rows != shown.Count {
		t.Errorf("%d points share %d lines, so some of them are side by side",
			shown.Count, shown.Rows)
	}

	if shown.Says != "true" {
		t.Errorf("the control says aria-expanded=%q while the menu is open", shown.Says)
	}

	if shown.Overrun {
		t.Error("opening the menu made the page wider than the window")
	}

	// And it closes on the three things that mean "done": choosing a point,
	// Escape, and a press elsewhere.
	p.run("choose one", p.openFromTheAccount("settings"))

	if p.attr("#nav-toggle", "aria-expanded") != "false" {
		t.Error("choosing a point left the menu open over the screen it opened")
	}

	p.run("open again", p.click("#nav-toggle"))
	p.run("press escape", chromedp.KeyEvent("\u001b"))

	if p.attr("#nav-toggle", "aria-expanded") != "false" {
		t.Error("Escape did not close the menu")
	}

	p.run("open once more", p.click("#nav-toggle"))
	p.run("press elsewhere", chromedp.Evaluate(
		`document.querySelector('main').click()`, nil))

	if p.attr("#nav-toggle", "aria-expanded") != "false" {
		t.Error("a press outside the menu did not close it")
	}
}

// Everything you press on a telephone is big enough to press.
//
// A small screen is overwhelmingly a touch screen, where the thing being aimed
// with is about a centimetre across rather than a pixel. Measured on a 390px
// screen before this was fixed: the burger 36px tall, the appearance picker 37,
// a tab in the open menu 37, the fields 38, the button that reveals a password
// 26, and the one that dismisses a notice 18.
//
// Forty-four is the size a finger needs, and the number both platform
// guidelines settled on.
func TestEveryControlIsBigEnoughToPressOnAPhone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("a telephone", chromedp.EmulateViewport(390, 760))

	// With the navigation open, so its points are measured too.
	p.run("open the menu", p.click("#nav-toggle"))

	for _, view := range []string{"welcome", "users", "roles", "settings"} {
		p.run("open "+view, chromedp.Evaluate(
			fmt.Sprintf("switchView(%q)", view), nil))
		p.showANotice(view)

		if small := p.tooSmallToPress("body"); len(small) > 0 {
			t.Errorf("on the %s screen these are too small to press with a thumb: %v",
				view, small)
		}
	}

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	for address, shows := range map[string]string{
		"tickets": "#table-tickets .link", "tickets/1": "#ticket-close", "tickets/1/edit": "#ticket-cancel",
	} {
		p.goToAddress(address)
		p.waitShown(shows)

		if small := p.tooSmallToPress("main"); len(small) > 0 {
			t.Errorf("at #%s these are too small to press with a thumb: %v", address, small)
		}
	}

	// And the account's controls, at the foot of More's sheet on a telephone,
	// where the account's round stands in More's place.
	p.run("open the sheet with the account", chromedp.Evaluate(`showNavigationMenu(true)`, nil))
	p.waitShown("#logout")

	if small := p.tooSmallToPress("body"); len(small) > 0 {
		t.Errorf("with the account's controls in More's sheet these are too small to press with a thumb: %v", small)
	}
}

// showANotice puts a fresh notice on the screen, so that its cross is among what
// is measured. Otherwise it is measured only when a notice happens to be up -
// which is how its 18 pixels were once found, by chance.
func (p *page) showANotice(view string) {
	p.t.Helper()

	p.run("show a notice", chromedp.Evaluate(fmt.Sprintf(`toast(%q)`, "A notice on the "+view+" screen"), nil))
}

// tooSmallToPress answers what of the screen as it stands is shorter than a
// finger needs, within what the selector names and at most eight of them.
//
// What a thumb actually lands on, which is not always the element itself. A
// switch's checkbox is invisible and 22px; the thing being pressed is the label
// drawn around it. A checkbox in a table is small on purpose; what is pressed is
// the cell holding it, header cells included - the one that selects every row
// lives in a th. A file field is drawn by the browser and hardly restylable; its
// label is what can be given room. A summary is pressed to open what it heads.
//
// Measured once whatever is coming in has arrived: a notice comes in from 98 per
// cent of its size, and its 44-pixel cross measured on the way is 43 - a size no
// finger ever meets. One on its way out keeps its size and moves by part of a
// pixel, and Chrome then answers 43.99997 for the same cross where its top and
// its bottom lie on either side of a power of two, which is why a hundredth of a
// pixel is not a size too small.
func (p *page) tooSmallToPress(within string) []string {
	p.t.Helper()

	var small []string

	p.awaitJSON(`(async () => {
		await Promise.all(document.getAnimations()
			.filter((animation) => animation.animationName === 'toast-in')
			.map((animation) => animation.finished.catch(() => {})));

		return [...document.querySelector(`+jsString(within)+`)
			.querySelectorAll('button, a.link, .create-link, select, .tab, summary, input:not([type=hidden])')]
			.filter((el) => !el.hidden && el.offsetParent !== null)
			.map((el) => (['checkbox', 'radio', 'file'].includes(el.type)
				? (el.closest('label, td, th') ?? el)
				: el))
			.map((el) => {
				// What a finger can reach: the box, or the room drawn round it by
				// nothing - a fold's line gets its 44 pixels that way, so they take
				// no space from what stands around it.
				const box = el.getBoundingClientRect();
				const drawn = getComputedStyle(el, '::after');
				const reach = drawn.content !== 'none' && drawn.position === 'absolute'
					? Math.max(box.height, parseFloat(drawn.height) || 0)
					: box.height;

				return { el, height: box.height, reach };
			})
			.filter(({ height, reach }) => height > 0 && reach < 43.99)
			.map(({ el, reach }) => (el.id || el.className || el.tagName) + ':' + Math.round(reach))
			.filter((v, i, a) => a.indexOf(v) === i)
			.slice(0, 8);
	})()`, &small)

	return small
}

// The sign-in screen can be used on a short window.
//
// It is a fixed overlay that centres what it holds, which clips anything too
// tall at both ends - and nothing scrolls it back. The submit button is simply
// not there, on a screen where nothing looks wrong: the form is visible, one
// button short of the bottom.
//
// A laptop with a toolbar is enough to do it once the screen has a notice above
// the card and a mark above that. Which is how this was found: the shipped mark
// started standing in for an absent logo, and a sign-in on a short CI window
// stopped working.
//
// No sign-in needed - open(t) lands here, which is the state this is about.
//
// Asked of what can be pressed rather than of whether the screen overflows. It
// used to skip when the screen did not overflow, reading that as "it fits" - and
// once the card clipped its own contents (overflow: hidden, for the band's
// corners) the screen never overflowed again: the card shrank to the window and
// cut the submit button off inside itself. For three weeks this case skipped
// while nobody could sign in on a telephone held sideways.
func TestTheSignInScreenIsUsableOnAShortWindow(t *testing.T) {
	t.Parallel()

	p := open(t)

	// Shorter than the screen's own contents, so this asks about the property
	// rather than about one machine's idea of a window: a laptop with a toolbar,
	// three telephones held sideways, and the smallest held upright.
	for _, size := range []struct{ w, h int64 }{{1000, 320}, {667, 375}, {568, 320}, {844, 390}, {320, 568}} {
		p.run(fmt.Sprintf("a %dx%d window", size.w, size.h), chromedp.EmulateViewport(size.w, size.h),
			chromedp.Sleep(400*time.Millisecond))

		var missed []string

		p.run("press both ends", chromedp.Evaluate(`(async () => {
			const screen = document.querySelector('#login-screen');
			const settle = () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
			const missed = [];

			// What a person does when a form runs off the edge, at both ends of it.
			const reach = (selector) => {
				const el = document.querySelector(selector);
				if (!el || !el.checkVisibility()) return;

				const r = el.getBoundingClientRect();
				const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);

				if (!(hit === el || el.contains(hit))) missed.push(selector);
			};

			screen.scrollTop = 0;
			await settle();
			reach('#login-welcome');

			screen.scrollTop = screen.scrollHeight;
			await settle();
			reach('#form-login button[type="submit"]');
			reach('#login-passkey');

			screen.scrollTop = 0;

			return missed;
		})()`, &missed, awaitPromise))

		for _, selector := range missed {
			t.Errorf("in a %dx%d window %s cannot be reached on the sign-in screen, at whichever "+
				"end of it it is", size.w, size.h, selector)
		}
	}
}

// Switching tabs has to switch what is on screen. A tab that highlights but
// changes nothing is a broken application with a healthy API.
//
// Four of the built-in administrator's places, two on the bar and two behind
// the round mark. readyAdmin rather than the plain sign-in since 2026-12-07: on
// the documented password every place but My account is held back until it is
// replaced, so these tabs are not there before. Still not readyWorker - what
// this checks is that clicking a tab shows its panel, and a second account
// would only make it dearer.
func TestTabsSwitchTheVisiblePanel(t *testing.T) {
	t.Parallel()

	p := open(t)

	// Which also puts away the wizard and the walk through, overlays a tab click
	// lands on instead, and waits for the load to finish: signing in ends by
	// switching the view, and a tab clicked before that is switched away from.
	p.readyAdmin()
	p.settled()

	// Settings and two of its areas, and My account, all behind the account's
	// round mark.
	for _, view := range []struct {
		panel string
		reach chromedp.Action
	}{
		{"#view-roles", p.openScreen("roles")},
		{"#view-admin", p.openFromTheAccount("admin")},
		{"#view-settings", p.openFromTheAccount("settings")},
		{"#view-users", p.openScreen("users")},
	} {
		p.run("switch to "+view.panel, view.reach)

		// Waited for rather than slept through. This is a click and a class
		// change, so it is usually up within a frame - but "usually" is what a
		// fixed 150ms was betting on, and on a loaded runner it lost.
		p.waitShown(view.panel)
	}
}

// On a short window the bar scrolls away with the page; on any other it stays.
//
// The bar stays at the top of the window so the way to every screen is always
// there, and the stylesheet weighs every line of its height against that. On a
// telephone held sideways the weighing came out the other way: at 932x430 the
// wide layout's two rows took 216 of the window's 430 pixels on every screen, and
// what was left for the screen itself was two lines of a form. Below 500 pixels of
// height the bar now goes with the page, and the scroll padding and the notices
// stuck beneath it stop keeping room for a bar that has gone.
func TestOnAShortWindowTheBarScrollsAwayWithThePage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("open a long screen", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="signin"]`),
		chromedp.WaitVisible("#form-password", chromedp.ByID))

	for _, window := range []struct {
		w, h  int64
		stays bool
	}{{932, 430, false}, {844, 390, false}, {1280, 800, true}} {
		p.run(fmt.Sprintf("a %dx%d window", window.w, window.h),
			chromedp.EmulateViewport(window.w, window.h),
			chromedp.Evaluate(`window.scrollTo(0, 400)`, nil),
			chromedp.Sleep(200*time.Millisecond))

		var bar struct {
			Top     float64 `json:"top"`
			Bottom  float64 `json:"bottom"`
			Padding string  `json:"padding"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const r = document.querySelector('header.topbar').getBoundingClientRect();

			return { top: r.top, bottom: r.bottom, padding: getComputedStyle(document.documentElement).scrollPaddingTop };
		})())`, &bar)

		switch {
		case window.stays && bar.Top != 0:
			t.Errorf("at %dx%d the bar did not stay at the top of the window: it is at %.0fpx", window.w, window.h, bar.Top)
		case !window.stays && bar.Bottom > 0:
			t.Errorf("at %dx%d the bar stays over the page, %.0fpx of a %dpx window", window.w, window.h, bar.Bottom, window.h)
		case !window.stays && bar.Padding != "0px":
			t.Errorf("at %dx%d the page still keeps %s clear for a bar that has gone", window.w, window.h, bar.Padding)
		}

		p.run("back to the top", chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))
	}
}

// A tap on a telephone leaves no box behind. A browser on a touch screen tints
// what was tapped with a box of its own, blue in the Android app, over controls
// that already answer a press themselves. Asked for by the maintainer on
// 2026-11-27.
func TestATapLeavesNoBoxBehind(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a telephone", chromedp.EmulateViewport(390, 844))

	var tints map[string]string

	p.evalJSON(`JSON.stringify(Object.fromEntries(['#nav-toggle', '#app-title', '.tab', '#logout', 'main'].map((selector) => {
		const el = document.querySelector(selector);

		return [selector, el ? getComputedStyle(el).webkitTapHighlightColor : 'missing'];
	})))`, &tints)

	for selector, tint := range tints {
		if tint != "rgba(0, 0, 0, 0)" {
			t.Errorf("a tap on %s is marked with %s", selector, tint)
		}
	}
}
