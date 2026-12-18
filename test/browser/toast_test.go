//go:build browser

package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// A notice sits at the foot of the window; the same news again takes its place,
// uncounted, rather than being stacked under it; it holds still while the
// pointer is over it and goes once the pointer leaves and its time is up; it
// goes at once when it is closed; and a press on its words reaches what it lies
// over.
func TestANoticeIsReplacedHeldAndSentAwayTheModernWay(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	var placed struct {
		Bottom float64 `json:"bottom"`
		Height float64 `json:"height"`
		Notes  int     `json:"notes"`
		Said   string  `json:"said"`
	}

	p.awaitJSON(`(async () => {
		toast('Saved', 'ok');
		toast('Saved', 'ok');
		toast('Saved', 'ok');
		const note = document.querySelector('#toast .toast-note');
		const box = note.getBoundingClientRect();
		return {
			bottom: box.bottom, height: window.innerHeight,
			notes: document.querySelectorAll('#toast .toast-note').length,
			said: note.textContent.trim(),
		};
	})()`, &placed)

	// Asked for by the maintainer on 2026-12-01: pressing "check for updates"
	// three times is one piece of news, not a count of three.
	if placed.Notes != 1 || placed.Said != "Saved" {
		t.Errorf("three notices of the same news made %d note(s) saying %q, want one saying only %q",
			placed.Notes, placed.Said, "Saved")
	}

	// Overwritten, not only renewed: the detail of the latest is the one shown.
	var detail string

	p.run("the same failure twice, with a different detail", chromedp.Evaluate(`(() => {
		document.querySelector('#toast').replaceChildren();
		toast('It failed', 'error', 'the first reason');
		toast('It failed', 'error', 'the second reason');
		return [...document.querySelectorAll('#toast .toast-note')].map((note) => note.querySelector('pre')?.textContent ?? '').join('|');
	})()`, &detail))

	if detail != "the second reason" {
		t.Errorf("the same failure twice left the notices' details as %q, want one notice with the second reason", detail)
	}

	p.run("clear them", chromedp.Evaluate(`document.querySelector('#toast').replaceChildren()`, nil))

	if gap := placed.Height - placed.Bottom; gap < 0 || gap > 40 {
		t.Errorf("the notice ends %.0fpx above the foot of the window, want it at the foot", gap)
	}

	// For looking at, in the light and in the dark.
	p.run("a notice of each kind", chromedp.Evaluate(`toast('The server could not be reached. Check the connection and try again.', 'error')`, nil),
		chromedp.Sleep(400*time.Millisecond))
	p.saveShot(t, "toast-light.png")
	p.run("dark", chromedp.Evaluate(`document.documentElement.dataset.theme = 'dark'`, nil))
	p.saveShot(t, "toast-dark.png")
	p.run("clear them", chromedp.Evaluate(`document.querySelector('#toast').replaceChildren()`, nil))

	// Held by a real pointer over it: "Held" stays for a little over four
	// seconds, so six with the pointer there is past its time.
	var middle struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(`JSON.stringify((() => {
		toast('Held', 'ok');
		const box = document.querySelector('#toast .toast-note').getBoundingClientRect();
		return { x: box.left + box.width / 2, y: box.top + box.height / 2 };
	})())`, &middle)

	p.run("the pointer onto the notice", chromedp.MouseEvent(input.MouseMoved, middle.X, middle.Y),
		chromedp.Sleep(6*time.Second))

	if p.count("#toast .toast-note") != 1 {
		t.Fatal("the notice left while the pointer was on it")
	}

	p.run("the pointer leaves", chromedp.MouseEvent(input.MouseMoved, 1, 1))
	p.waitGone("#toast .toast-note")

	// Gone at once, not after its time - which would come by itself within the
	// wait, and is what a check that waited for it could not tell apart.
	p.run("closed", chromedp.Evaluate(`toast('Closed', 'ok')`, nil), p.click("#toast .toast-close"),
		chromedp.Sleep(600*time.Millisecond))

	if p.count("#toast .toast-note") != 0 {
		t.Error("the closed notice is still up")
	}

	// The cross takes the press; the words do not, so whatever the notice lies
	// over - the footer, the last button of a form - is still pressed through it.
	var reached string

	p.run("put the pointer away", chromedp.MouseEvent(input.MouseMoved, 1, 1))
	p.evalJSON(`JSON.stringify((() => {
		toast('Over the page', 'ok');
		const words = document.querySelector('#toast .toast-text').getBoundingClientRect();
		const hit = document.elementFromPoint(words.left + words.width / 2, words.top + words.height / 2);
		return hit?.closest('#toast') ? 'the notice' : hit?.tagName ?? 'nothing';
	})())`, &reached)

	if reached == "the notice" {
		t.Error("a press on a notice's words is caught by the notice instead of what it lies over")
	}
}

// saveShot keeps a picture of the window beside the case, for a person to look at.
func (p *page) saveShot(t *testing.T, name string) {
	t.Helper()

	var shot []byte

	p.run("take "+name, chromedp.CaptureScreenshot(&shot))

	if err := os.WriteFile(filepath.Join(".", name), shot, 0o600); err != nil {
		t.Logf("could not keep %s: %v", name, err)
	}
}

// A notice wears the cards' glass.
//
// The maintainer's choice on 2026-12-01, of three drawn side by side: a state
// worth knowing is a card of glass floating under the bar with a narrow edge in
// the colour of its kind, and a toast is a card of glass whose time runs down as
// a line of the neon. The banners were an amber strip across the whole window,
// and the toasts white cards on a heavy shadow of their own.
func TestANoticeWearsTheCardsGlass(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	var look struct {
		Radius string  `json:"radius"`
		Blur   string  `json:"blur"`
		Edge   string  `json:"edge"`
		Warn   string  `json:"warn"`
		Gap    float64 `json:"gap"`
		Toast  string  `json:"toast"`
		Ground string  `json:"ground"`
		Timer  string  `json:"timer"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const banner = document.createElement('div');
		banner.className = 'banner';
		banner.textContent = 'A state worth knowing';
		document.querySelector('#standing-notices').append(banner);

		const warn = document.createElement('div');
		warn.className = 'banner banner-warn';
		warn.textContent = 'Maintenance';
		document.querySelector('#standing-notices').append(warn);

		toast('Saved', 'ok');
		const note = document.querySelector('#toast .toast-note');

		const style = getComputedStyle(banner);
		const result = {
			radius: style.borderTopLeftRadius,
			blur: style.backdropFilter,
			edge: getComputedStyle(banner, '::before').backgroundColor,
			warn: getComputedStyle(warn, '::before').backgroundColor,
			gap: banner.getBoundingClientRect().top - document.querySelector('.topbar').getBoundingClientRect().bottom,
			toast: getComputedStyle(note).backdropFilter,
			ground: getComputedStyle(note).backgroundColor,
			timer: getComputedStyle(note.querySelector('.toast-timer')).backgroundImage,
		};

		banner.remove();
		warn.remove();

		return result;
	})())`, &look)

	if look.Radius == "0px" || look.Blur == "none" || look.Gap < 4 {
		t.Errorf("a banner has corners of %s, backdrop %q and stands %.0fpx under the bar; want a card of glass floating under it",
			look.Radius, look.Blur, look.Gap)
	}

	if look.Edge != "rgb(214, 137, 16)" || look.Warn == look.Edge || look.Warn == "rgba(0, 0, 0, 0)" {
		t.Errorf("a banner's edge is %s and maintenance's %s; want amber for a state and a colour of its own for a warning",
			look.Edge, look.Warn)
	}

	if look.Toast == "none" || !strings.HasPrefix(look.Ground, "color(srgb") || !strings.Contains(look.Timer, "linear-gradient") {
		t.Errorf("a toast has backdrop %q on %s with its time as %q; want glass, and the time in the neon",
			look.Toast, look.Ground, look.Timer)
	}
}
