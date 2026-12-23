//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// barReading is whether any of the six things on the bar's row - the mark, the
// title, the places to go, the counters, the way to a new ticket and the
// account's name - lies over another, and how wide the page has become.
type barReading struct {
	Overlaps  []string `json:"overlaps"`
	PageWidth float64  `json:"pageWidth"`
	Screen    float64  `json:"screen"`
}

// readBar measures the bar once the page has drawn at its new width.
func (p *page) readBar() barReading {
	p.t.Helper()

	var reading barReading

	p.run("let the page draw", chromedp.Evaluate(
		`new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(() => drawn(true))))`,
		nil, awaitPromise))

	p.evalJSON(`JSON.stringify((() => {
		const visible = (node) => node && node.getBoundingClientRect().width > 0;
		const mark = [document.querySelector('#brand-logo'), document.querySelector('#brand-mark')].find(visible);

		const parts = {
			'the mark': mark,
			'the title': document.querySelector('#app-title'),
			'the places to go': document.querySelector('#tabs'),
			'the counters': document.querySelector('#ticket-counters'),
			'a new ticket': document.querySelector('#ticket-create'),
			'the name': document.querySelector('#who'),
		};

		const boxes = Object.entries(parts)
			.filter(([, node]) => visible(node))
			.map(([name, node]) => [name, node.getBoundingClientRect()]);

		const overlaps = [];

		for (let i = 0; i < boxes.length; i++) {
			for (let j = i + 1; j < boxes.length; j++) {
				const [a, first] = boxes[i];
				const [b, second] = boxes[j];

				const across = Math.min(first.right, second.right) - Math.max(first.left, second.left);
				const down = Math.min(first.bottom, second.bottom) - Math.max(first.top, second.top);

				if (across > 0.5 && down > 0.5) overlaps.push(a + ' and ' + b + ' by ' + Math.round(across) + 'px');
			}
		}

		return {
			overlaps,
			pageWidth: document.documentElement.scrollWidth,
			screen: document.documentElement.clientWidth,
		};
	})())`, &reading)

	return reading
}

// Nothing on the bar is drawn over anything else, at any width a desktop has.
//
// The bar is one line where the places to go fit beside the title and the
// account's name, and two where they do not, which fitTheBar decides. In
// between is where an overlap would show: the places to go running under the
// name before they are given a line of their own, or, on two lines, the name
// hanging out of its column over the title - which the bar before this one did
// from 901 to 1,280 pixels, the whole name inside the title's box at 1,100 in
// German. A telephone is not asked, because below 900 pixels the places to go
// are in the drawer.
func TestNothingOnTheBarIsDrawnOverAnythingElse(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, "bothe@example.com", "both-jobs-password-1", "Superuser")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	p.signIn("bothe@example.com", "both-jobs-password-1")
	p.waitGone("#login-screen")
	p.settleWelcome()

	widths := []int64{1440, 1366, 1280, 1200, 1100, 1024, 960, 901}

	measure := func(what string) {
		t.Helper()

		for _, language := range []string{"en", "de"} {
			p.run("a desktop", chromedp.EmulateViewport(1600, 900))
			p.chooseLanguage(language)

			for _, name := range []string{"", "Maximiliane Freifrau von und zu Beispielhausen"} {
				if name != "" {
					// A name and numbers the installation did not choose and cannot shorten.
					p.run("a long name and many tickets", chromedp.Evaluate(fmt.Sprintf(`(() => {
						document.querySelector('#who strong').textContent = %q;
						for (const count of document.querySelectorAll('#ticket-counters strong')) count.textContent = '1,284';
					})()`, name), nil))
				}

				for _, width := range widths {
					p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 800))

					bar := p.readBar()
					where := fmt.Sprintf("%s, %s, %dpx, name %q", what, language, width, name)

					for _, overlap := range bar.Overlaps {
						t.Errorf("%s: %s", where, overlap)
					}

					if bar.PageWidth > bar.Screen+0.5 {
						t.Errorf("%s: the page is %.0fpx wide on a %.0fpx screen", where, bar.PageWidth, bar.Screen)
					}
				}
			}
		}
	}

	measure("the placeholder mark")

	// A title of one long word, which cannot be folded at a space. It has to
	// give way inside the word rather than lie over what is beside it.
	const oneWord = "Kundendienstanfragenportal"

	retitle := func() {
		t.Helper()

		p.run("a title of one long word", chromedp.Evaluate(fmt.Sprintf(
			`document.querySelector('#app-title-text').textContent = %q`, oneWord), nil))
	}

	for _, language := range []string{"en", "de"} {
		p.run("a desktop", chromedp.EmulateViewport(1600, 900))
		p.chooseLanguage(language)
		retitle()

		for _, width := range widths {
			p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 800))

			bar := p.readBar()
			where := fmt.Sprintf("a title of one long word, %s, %dpx", language, width)

			for _, overlap := range bar.Overlaps {
				t.Errorf("%s: %s", where, overlap)
			}

			if bar.PageWidth > bar.Screen+0.5 {
				t.Errorf("%s: the page is %.0fpx wide on a %.0fpx screen", where, bar.PageWidth, bar.Screen)
			}
		}
	}

	// And with the widest thing the left end can hold: a logo five times as wide
	// as it is high, which the bar shows at its full 328 pixels where it can.
	p.run("a desktop", chromedp.EmulateViewport(1600, 900))
	p.storeBranding(t, wideLogo)
	p.reload()

	if !p.visible("#brand-logo") {
		t.Fatal("the logo that was stored is not on the bar")
	}

	measure("a wide logo")
}

// A long name takes no more of the bar than a short one: the account is its
// round mark at every width, whatever it is called, and the whole name and role
// stay in the button for a screen reader and in its tooltip.
//
// The account written out was allowed to wrap once, and stood as a column of
// words - six lines for a long name, and a bar 255 pixels tall; then it kept to
// one line at most 12em wide and was cut short, which in German at 1,280 pixels
// left the role at "Benu...". Since 2026-12-02 it is its initials or its picture
// in a circle, and the name and the role head the menu it opens.
func TestALongNameTakesNoMoreOfTheBar(t *testing.T) {
	t.Parallel()

	const long = "Maximiliane Freifrau von und zu Beispielhausen"

	p := open(t)
	p.readyAdmin()

	var status string

	p.run("create an account with a long name", chromedp.Evaluate(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';
		const r = await fetch('/api/v1/users', {
			method: 'POST',
			credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
			body: JSON.stringify({ name: '`+long+`', email: 'long@example.com', role: 'Superuser',
				password: 'a-long-enough-password' }),
		});
		return String(r.status);
	})()`, &status, awaitPromise))

	if status != "201" && status != "200" {
		t.Fatalf("could not create the account: HTTP %s", status)
	}

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	p.signIn("long@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()

	for _, language := range []string{"de", "en"} {
		p.run("a desktop", chromedp.EmulateViewport(1600, 900))
		p.chooseLanguage(language)

		for _, width := range []int64{1440, 1280, 1100, 1024, 960, 901} {
			p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 800))

			var who struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
				Said   string  `json:"said"`
				Title  string  `json:"title"`
			}

			p.evalJSON(`JSON.stringify((() => {
				const who = document.querySelector('#who');
				const box = who.getBoundingClientRect();

				return { width: box.width, height: box.height, said: who.textContent, title: who.title };
			})())`, &who)

			if who.Width > 45 || who.Height > 45 {
				t.Errorf("%s, %dpx: the account takes %.0f by %.0f pixels of the bar for %q, want its round mark",
					language, width, who.Width, who.Height, who.Said)
			}

			if !strings.Contains(who.Said, long) || who.Title != who.Said {
				t.Errorf("%s, %dpx: the button says %q with the tooltip %q, want the whole name in both",
					language, width, who.Said, who.Title)
			}
		}
	}
}

// Nothing on the bar that is pressed breaks its words over two lines.
//
// The account gives way where the bar is short of room - it is cut short, with
// the whole of it in its tooltip. The way out did not: allowed to shrink like the
// account, it shrank to its longest word, and from 932 to 1,366 pixels the
// administrator's bar ended in "Sign" with "out" under it - on a laptop's
// window, where the room was taken by the appearance picker's longest option.
// Asked of the built-in administrator, whose role is the longest of the names
// the bar holds, in both languages.
func TestNothingPressedOnTheBarBreaksItsWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, language := range []string{"en", "de"} {
		p.run("a desktop", chromedp.EmulateViewport(1600, 900))
		p.chooseLanguage(language)

		for _, width := range []int64{1440, 1366, 1280, 1100, 1024, 960, 901} {
			p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 800))

			var broken []string

			p.evalJSON(`(() => {
				const linesOf = `+linesOfWords+`;

				return JSON.stringify([...document.querySelectorAll('#topbar-controls button, #tabs .tab, .counter-all, .create-link')]
					.filter((control) => control.getBoundingClientRect().width > 0)
					.filter((control) => linesOf(control) > 1)
					.map((control) => control.textContent.trim()));
			})()`, &broken)

			for _, words := range broken {
				t.Errorf("%s, %dpx: %q runs to more than one line", language, width, words)
			}
		}
	}
}

// The menu the account opens names it whole: its name and its role, uncut, at a
// laptop's width and at a wide screen's.
//
// In the time recording this was cloned from, the bar cut the role short where it
// had no room - "Erika · Benutzer & Admini..." at 1,920 pixels until the bar was
// allowed 22em there, and "Benu..." in German at 1,280 pixels - which is why the
// bar shows the account's round mark since 2026-12-02 and the name and the role
// moved into the menu it opens. That is where they have to be whole now.
func TestTheMenuNamesTheAccountWhole(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, "erika@example.com", "a-long-enough-password", "Superuser")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("erika@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()
	p.chooseLanguage("de")

	var role string

	p.evalJSON(`JSON.stringify(roleTitle('Superuser'))`, &role)

	for _, width := range []int64{1280, 1920} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))
		p.run("open the account", p.click("#who"))
		p.waitShown("#account-head")

		var head struct {
			Cut  bool   `json:"cut"`
			Said string `json:"said"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const head = document.querySelector('#account-head');
			const cut = [...head.children].some((part) => part.scrollWidth > part.clientWidth + 1);

			return { cut, said: head.innerText };
		})())`, &head)

		if head.Cut || !strings.Contains(head.Said, "Erika") || !strings.Contains(head.Said, role) {
			t.Errorf("at %dpx the open account says %q (cut %v), want the name and %q whole", width, head.Said, head.Cut, role)
		}

		p.run("close the account", chromedp.KeyEvent("\u001b"))
	}
}
