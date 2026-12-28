//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The account's own places and the way out are behind the account's name at
// every width.
//
// They were three controls beside an account's name when they were folded away -
// the appearance, the language and the way out, the longest reading "Automatic
// (by time of day)" - and on a narrow screen they wrapped into two further lines
// of a bar that is at the top of every screen and stays there. Measured on a
// 390px screen: the bar came to 190px, a quarter of the window, on a screen
// whose navigation had already been folded away for the same reason. The
// appearance and the language have stood on My account's profile since
// 2026-12-04.
//
// What stays on a wide bar is the account's round, because that is the one thing
// there that answers a question somebody has without pressing anything, and
// pressing it opens the controls under it. On a telephone the round stands in
// More's place in the dock and the controls are at the foot of More's sheet -
// see TestOnAPhoneMoreOpensThePlacesAndTheAccountWhole.
func TestTheAccountControlsAreBehindTheNameAtEveryWidth(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	folding := []string{"#account-places", "#logout"}

	// Wide: behind the account's name, which opens them - since 2026-11-27, when
	// the bar became one line and three controls beside a name no longer fitted.
	p.run("a wide window", chromedp.EmulateViewport(1280, 900))

	for _, control := range folding {
		if p.visible(control) {
			t.Errorf("%s stands on the bar of a 1280px window rather than behind the account's name", control)
		}
	}

	p.run("open the account", p.click("#who"))

	for _, control := range folding {
		if !p.visible(control) {
			t.Errorf("%s is not behind the account's name on a 1280px window", control)
		}
	}

	p.run("close it again", chromedp.KeyEvent("\u001b"))

	if p.visible("#nav-toggle") {
		t.Error("a wide screen offers More for a bar that is already open")
	}

	// Narrow: in More's sheet, where the account's round stands in More's place in
	// the dock - variant A, the maintainer's choice on 2026-12-03 - so the bar
	// holds none of them and no round either.
	p.run("a telephone", chromedp.EmulateViewport(390, 760))
	p.waitEvaluates("the account's controls in More's sheet", `String(['#account-places', '#logout']
		.every((part) => document.querySelector('#sheet-account').contains(document.querySelector(part))))`, "true")

	for _, control := range folding {
		if p.visible(control) {
			t.Errorf("%s is on a 390px screen before More is pressed, where it does not fit", control)
		}
	}

	if p.visible("#who") || !p.visible("#dock-account") || p.attr("#dock-account", "data-initials") == "" {
		t.Error("on a telephone the account's round is not in More's place, or is still on the bar")
	}

	// Pressing More brings them within reach.
	p.run("open More", p.click("#nav-toggle"))

	for _, control := range folding {
		if !p.visible(control) {
			t.Errorf("%s cannot be reached from More on a telephone", control)
		}
	}

	// And opening it did not make the page draggable sideways, which is what the
	// navigation's own fold was about.
	var over float64

	p.evalJSON(`JSON.stringify(
		document.documentElement.scrollWidth - document.documentElement.clientWidth)`, &over)

	if over > 1 {
		t.Errorf("the open sheet is %.0fpx wider than the window", over)
	}

	// Each control says what it opens: the round on the bar its menu, and More the
	// sheet, which holds the account's controls on a telephone.
	if names := p.attr("#who", "aria-controls"); names != "topbar-controls" {
		t.Errorf("the name's aria-controls is %q, want topbar-controls", names)
	}

	if names := strings.Fields(p.attr("#nav-toggle", "aria-controls")); len(names) != 1 || names[0] != "tabs" {
		t.Errorf("More's aria-controls is %q, want only tabs", names)
	}

	// The way out works from in there, which is the whole point of it being in
	// there.
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if !p.visible("#form-login") {
		t.Error("signing out from More's sheet did not reach the sign-in screen")
	}
}

// On a telephone More opens one sheet with the places to go and the account -
// its name at the head, its own places and the way out at the foot - and every
// part of it is whole inside the window, scrolled to where it
// does not fit at once. Variant A, the maintainer's choice on 2026-12-03, after
// the two had been apart since 2026-11-30.
//
// Apart because one drawer had held both and cut the controls off: an account
// that administers has more places to go than any other, at 360 by 640 the
// drawer was too short for them and the three controls together, and the
// drawer, a nav, wrapped - its column broke and the controls stood in a second
// column past the drawer's edge, cut off at "Automatisch (nach" and "Abmelde",
// what the maintainer saw on his telephone. Whatever the sheet holds scrolls
// inside it now rather than wrapping out of it, which is what this holds while
// they share it again.
func TestOnAPhoneMoreOpensThePlacesAndTheAccountWhole(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// The account with the most places to go: one that administers, in German,
	// whose words are the longest.
	p.createAccount(t, "bothe@example.com", "both-jobs-password-1", "Superuser")
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("bothe@example.com", "both-jobs-password-1")
	p.waitGone("#login-screen")
	p.settleWelcome()
	p.chooseLanguage("de")

	controls := []string{`#account-places .tab[data-view="settings"]`, `#account-places .tab[data-view="administration"]`, "#logout"}

	for _, size := range []struct{ w, h int64 }{{360, 640}, {390, 844}, {412, 780}} {
		at := fmt.Sprintf("%dx%d", size.w, size.h)

		p.run("a telephone of "+at,
			chromedp.EmulateViewport(size.w, size.h, chromedp.EmulateMobile, chromedp.EmulateTouch),
			chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

		p.run("open the sheet", p.click("#nav-toggle"))

		var cut []string

		p.evalJSON(`JSON.stringify((() => {
			const drawer = document.querySelector('#tabs');
			const box = drawer.getBoundingClientRect();

			return [...drawer.children]
				.filter((part) => {
					const r = part.getBoundingClientRect();

					return r.width > 0 && (r.left < box.left - 1 || r.right > box.right + 1);
				})
				.map((part) => part.id || part.textContent.trim());
		})())`, &cut)

		if len(cut) > 0 {
			t.Errorf("%s: the open sheet cuts off %v at its edge", at, cut)
		}

		var whole []struct {
			Selector string `json:"selector"`
			Top      int    `json:"top"`
			Bottom   int    `json:"bottom"`
			Left     int    `json:"left"`
			Right    int    `json:"right"`
			Pressed  bool   `json:"pressed"`
		}

		// Each scrolled to inside the sheet, as a finger would, and then asked
		// whether it stands whole in the window and takes a press.
		p.evalJSON(fmt.Sprintf(`JSON.stringify(%s.map((selector) => {
			const control = document.querySelector(selector);
			control.scrollIntoView({ block: 'nearest' });

			const r = control.getBoundingClientRect();
			const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);

			return {
				selector,
				top: Math.round(r.top),
				bottom: Math.round(r.bottom),
				left: Math.round(r.left),
				right: Math.round(r.right),
				pressed: r.width > 0 && (hit === control || control.contains(hit)),
			};
		}))`, jsStrings(controls)), &whole)

		for _, c := range whole {
			if c.Top < 0 || c.Left < 0 || c.Bottom > int(size.h) || c.Right > int(size.w) || !c.Pressed {
				t.Errorf("%s: %s is not whole and pressable inside the window: %d..%d across, %d..%d down, pressed %v",
					at, c.Selector, c.Left, c.Right, c.Top, c.Bottom, c.Pressed)
			}
		}

		p.run("close the sheet", chromedp.KeyEvent("\u001b"))
	}
}

// The account is its initials in a circle, beside the title in the bar's first
// row on a telephone, and its name and role head the controls it opens - at
// every width.
//
// On a telephone the name and the role had a row of their own, because they did
// not fit beside the burger, the mark and the title: the bar was 125 pixels tall
// on every screen, where 65 hold everything. The maintainer chose the initials on
// 2026-12-01 from pictures of three ways to do it. A first name alone fitted at
// 390 pixels and broke the row again at 360, and a longer one would at any
// width; two letters fit whatever somebody is called. On a wide screen the name
// stayed written out until 2026-12-02, when the role in a German bar at 1,280
// pixels was cut to "Benu..." and the maintainer chose the round mark there too,
// with a picture of the account's own in place of the initials where there is
// one. The button still carries the whole name for a screen reader.
func TestTheAccountIsItsInitialsAndItsMenuNamesIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var status string

	p.run("create an account with a first and a last name", chromedp.Evaluate(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';
		const r = await fetch('/api/v1/users', {
			method: 'POST',
			credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
			body: JSON.stringify({ name: 'Erika Mustermann', email: 'erika@example.com', role: 'Ticket Agent',
				password: 'a-long-enough-password' }),
		});
		return String(r.status);
	})()`, &status, awaitPromise))

	if status != "200" && status != "201" {
		t.Fatalf("could not create the account: HTTP %s", status)
	}

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("erika@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()

	type account struct {
		Apart    float64 `json:"apart"`
		Width    float64 `json:"width"`
		Height   float64 `json:"height"`
		Right    float64 `json:"right"`
		Initials string  `json:"initials"`
		Drawn    string  `json:"drawn"`
		Said     string  `json:"said"`
	}

	read := func() account {
		var a account

		p.evalJSON(`JSON.stringify((() => {
			const box = (e) => e.getBoundingClientRect();
			const middle = (b) => (b.top + b.bottom) / 2;
			const who = document.querySelector('#who');

			return {
				apart: Math.abs(middle(box(who)) - middle(box(document.querySelector('#app-title')))),
				width: box(who).width,
				height: box(who).height,
				right: box(who).right,
				initials: who.dataset.initials ?? '',
				drawn: getComputedStyle(who, '::before').content,
				said: who.textContent,
			};
		})())`, &a)

		return a
	}

	drawsNothing := func(content string) bool { return content == "none" || content == "normal" }

	for _, width := range []int64{360, 390, 412} {
		at := fmt.Sprintf("%dpx", width)

		p.run("a telephone of "+at,
			chromedp.EmulateViewport(width, 780, chromedp.EmulateMobile, chromedp.EmulateTouch),
			chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

		// On a telephone the round stands in More's place in the dock - variant A,
		// the maintainer's choice on 2026-12-03 - and More, a place of the dock's
		// height, is what a finger presses.
		var a account

		p.evalJSON(`JSON.stringify((() => {
			const round = document.querySelector('#dock-account');
			const box = round.getBoundingClientRect();

			return {
				width: box.width,
				height: box.height,
				right: box.right,
				initials: round.dataset.initials ?? '',
				drawn: getComputedStyle(round, '::before').content,
				said: document.querySelector('#who').textContent,
			};
		})())`, &a)

		if a.Initials != "EM" || drawsNothing(a.Drawn) {
			t.Errorf("%s: the account's initials in More are %q and it draws %s, want EM drawn", at, a.Initials, a.Drawn)
		}

		if a.Width < 28 || a.Width-a.Height > 1 || a.Height-a.Width > 1 || a.Right > float64(width) {
			t.Errorf("%s: the account in More is %.0f by %.0f pixels and ends at %.0f, want a circle inside the window",
				at, a.Width, a.Height, a.Right)
		}

		if !strings.Contains(a.Said, "Erika Mustermann") {
			t.Errorf("%s: the round carries %q, and no longer the name for a screen reader", at, a.Said)
		}

		p.run("open More", p.click("#nav-toggle"))

		var head struct {
			Text  string `json:"text"`
			Shown bool   `json:"shown"`
			Above bool   `json:"above"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const head = document.querySelector('#account-head');
			if (!head) return { text: '', shown: false, above: false };

			const b = head.getBoundingClientRect();

			return {
				text: head.innerText,
				shown: b.height > 0,
				above: b.bottom <= document.querySelector('#logout').getBoundingClientRect().top,
			};
		})())`, &head)

		if !head.Shown || !head.Above || !strings.Contains(head.Text, "Erika Mustermann") || !strings.Contains(head.Text, "Agent") {
			t.Errorf("%s: the open account says %q above its controls (shown %v, above them %v), want the name and the role",
				at, head.Text, head.Shown, head.Above)
		}

		p.run("close the account", chromedp.KeyEvent("\u001b"))
	}

	p.run("a laptop", chromedp.EmulateViewport(1280, 800))

	if a := read(); a.Initials != "EM" || drawsNothing(a.Drawn) || a.Width < 44 ||
		a.Width-a.Height > 1 || a.Height-a.Width > 1 {
		t.Errorf("1280px: the account is %.0f by %.0f pixels and the bar draws %s, want EM in a circle",
			a.Width, a.Height, a.Drawn)
	}

	p.run("open the account", p.click("#who"))

	if head := p.text("#account-head"); !p.visible("#account-head") ||
		!strings.Contains(head, "Erika Mustermann") || !strings.Contains(head, "Agent") {
		t.Errorf("1280px: the open account says %q, want the name and the role", head)
	}
}

// jsStrings writes a list of strings as a script's array literal.
func jsStrings(list []string) string {
	quoted := make([]string, len(list))

	for i, s := range list {
		quoted[i] = fmt.Sprintf("%q", s)
	}

	return "[" + strings.Join(quoted, ", ") + "]"
}

// The open menu fits in the window and scrolls inside itself.
//
// On a telephone held sideways the menu holds more than the window does. When
// it unfolded inside the bar, the open bar was 601 pixels tall in 390, and the
// points at the bottom of the list lay below its edge: scrolling reached them
// only after the whole page had passed underneath, 1,382 pixels with nothing on
// screen moving, which is a menu that looks as if it ends at the edge. The
// drawer it opens as now ends at the window's edge, and what does not fit
// scrolls inside it.
func TestTheOpenMenuFitsTheWindowAndScrollsInIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	for _, size := range []struct{ w, h int64 }{{844, 390}, {568, 320}} {
		p.run(fmt.Sprintf("a %dx%d telephone held sideways", size.w, size.h),
			chromedp.EmulateViewport(size.w, size.h),
			chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

		p.run("open the menu", p.click("#nav-toggle"))

		var reading struct {
			Bottom  float64 `json:"bottom"`
			Window  float64 `json:"window"`
			Last    string  `json:"last"`
			Reached bool    `json:"reached"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const drawer = document.querySelector('#tabs');
			// What stands last in the sheet: the way out, at the foot of the account's
			// controls on a telephone since they share the sheet with the places.
			const last = [...drawer.querySelectorAll('.tab, select, button')].filter((node) => node.checkVisibility()).pop();

			// Scrolled the way a finger on the menu scrolls it: the drawer, not the page.
			drawer.scrollTop = drawer.scrollHeight;

			const r = last.getBoundingClientRect();
			const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);

			return {
				bottom: drawer.getBoundingClientRect().bottom,
				window: window.innerHeight,
				last: last.textContent.trim(),
				reached: r.bottom <= window.innerHeight && (hit === last || last.contains(hit)),
			};
		})())`, &reading)

		if reading.Bottom > reading.Window+1 {
			t.Errorf("at %dx%d the open menu ends at %.0fpx in a %.0fpx window", size.w, size.h, reading.Bottom, reading.Window)
		}

		if !reading.Reached {
			t.Errorf("at %dx%d the menu's last point, %q, cannot be scrolled into view inside the open menu",
				size.w, size.h, reading.Last)
		}

		p.run("close the menu", p.click("#nav-toggle"))
	}
}

// The open menu is a card standing on the dock, holding the places the dock does
// not, with the rest of the screen dimmed above it, and a press there closes it.
// It was a drawer at the left under the bar while a burger at the top opened it,
// asked for by the maintainer on 2026-11-27; since 2026-12-01 More in the dock
// opens it, from where the thumb already is. Before either, the menu unfolded
// the bar itself to the height of the window, so on a telephone it covered the
// screen and there was nowhere beside it to press.
func TestTheOpenMenuIsACardThatAPressBesideCloses(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	for _, height := range []int64{844, 640} {
		p.run("a telephone", chromedp.EmulateViewport(390, height))
		p.run("open the menu", p.click("#nav-toggle"))

		var card struct {
			Top       float64 `json:"top"`
			Bottom    float64 `json:"bottom"`
			Width     float64 `json:"width"`
			BarBottom float64 `json:"barBottom"`
			DockTop   float64 `json:"dockTop"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const box = document.querySelector('#tabs').getBoundingClientRect();

			return {
				top: box.top,
				bottom: box.bottom,
				width: window.innerWidth,
				barBottom: document.querySelector('header.topbar .topbar-row').getBoundingClientRect().bottom,
				dockTop: document.querySelector('#dock').getBoundingClientRect().top,
			};
		})())`, &card)

		if card.Top < card.BarBottom-1 || card.Bottom > card.DockTop+1 {
			t.Errorf("%d high: the open menu runs from %.0f to %.0f, want it between the bar (%.0f) and the dock (%.0f)",
				height, card.Top, card.Bottom, card.BarBottom, card.DockTop)
		}

		if card.Top-card.BarBottom < 47.5 {
			t.Errorf("%d high: the open menu leaves %.0fpx above it to press", height, card.Top-card.BarBottom)
		}

		p.run("press above it", chromedp.MouseClickXY(card.Width/2, card.BarBottom+24))

		if p.attr("#nav-toggle", "aria-expanded") != "false" {
			t.Fatalf("%d high: a press beside the open menu left it open", height)
		}
	}
}
